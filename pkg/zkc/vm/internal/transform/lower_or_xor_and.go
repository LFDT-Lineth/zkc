// Copyright Consensys Incorporated
//
// Licensed under the Apache License, Version 2.0 (the "License"); you may not use this file except in compliance with
// the License. You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software distributed under the License is distributed on
// an "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied. See the License for the
// specific language governing permissions and limitations under the License.
//
// SPDX-License-Identifier: Apache-2.0
package transform

import (
	"fmt"
	"slices"

	"github.com/LFDT-Lineth/zkc/pkg/util"
	util_math "github.com/LFDT-Lineth/zkc/pkg/util/math"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/bytecode"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/descriptor"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/transform/split"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/word"
)

// LowerOrXorAnd rewrites VM-level bitwise AND/OR/XOR bytecodes into either a
// static-table lookup (a memory read) or a CALL to a helper function, appending
// the helper / table modules to the returned program.  At most one table and
// one helper are built:
//
//   - The table "$bit_xoa_un" is the truth table of the widest operands n for
//     which it fits within the maximum static height.
//   - The helper "$bit_xoa_uN" serves every operation too wide for the table,
//     where N is the width of the widest operation in the program (which is at
//     most the register width of the target field).  It destructures its
//     operands into N / n chunks of n bits, each of which is read from the
//     table.
//
// An operation narrower than the module serving it is simply zero-extended,
// which is sound since AND/OR/XOR all map zero bits to zero bits.
//
// Unlike LowerBitwise (which handles NOT and SHL/SHR before splitting), this
// pass runs AFTER register splitting: SplitRegisters has already broken each
// wide AND/OR/XOR into limb-wide bitwise bytecodes (see split.Bitwise), so the
// helper built here operates at the (narrow) limb width.
//
// It must run before AddRangeConstraints (so the freshly introduced registers
// are range-checked) and the CALLs it introduces must subsequently be flattened.
func LowerOrXorAnd[W Word[W]](program descriptor.Program[W]) descriptor.Program[W] {
	var (
		out = slices.Clone(program.Modules())
		// maxStaticWidth is floor(log2(maxStaticHeight)); a bitwise table indexes
		// two w-bit operands, so it fits only when 2w <= maxStaticWidth.
		tableWidth = util_math.FloorLog2(program.MaxStaticHeight()) / 2
		// The helper is as wide as the widest operation and no wider than a
		// register, since every register it introduces must fit within one.
		helperWidth = min(program.Field().RegisterWidth, scanBitwiseWidth(out))
		helpers     = newBitwiseHelpers[W](uint(len(out)), tableWidth, helperWidth)
	)
	for i, mod := range out {
		if fn, ok := mod.(*Function[W]); ok {
			out[i] = lowerBitwiseFunction(fn, func(b Bytecode[W], alloc split.Allocator[W]) []Bytecode[W] {
				return lowerOrXorAndCode(b, alloc, helpers)
			})
		}
	}
	//
	return descriptor.NewProgram(program.IsTracing(), program.Field(),
		program.MaxStaticHeight(), append(out, helpers.modules()...)...)
}

// bitwiseOps enumerates the three operations served by a merged bitwise
// helper, in the (fixed) order of its result columns / output registers.
var bitwiseOps = []bytecode.Operation{bytecode.OP_AND, bytecode.OP_OR, bytecode.OP_XOR}

// bitwiseOpIndex returns the position of the given operation's result among a
// merged helper's outputs (see bitwiseOps).
func bitwiseOpIndex(op bytecode.Operation) int {
	return slices.Index(bitwiseOps, op)
}

// scanBitwiseWidth scans all functions for AND/OR/XOR bytecodes and returns the
// widest operand width amongst those which are not lowered directly (see
// lowerConstantBitwise).
func scanBitwiseWidth[W Word[W]](modules []descriptor.Module[W]) uint {
	var width uint
	//
	for _, mod := range modules {
		fn, ok := mod.(*Function[W])
		if !ok {
			continue
		}
		//
		for _, vec := range fn.Vectors() {
			for _, insn := range vec.Bytecodes {
				b, ok := insn.(*bytecode.Bitwise[W])
				//
				if ok && bitwiseOpIndex(b.Op) >= 0 && lowerConstantBitwise(b) == nil {
					width = max(width, bitwiseOperandWidth(b, fn.Registers()))
				}
			}
		}
	}
	//
	return width
}

// bitwiseHelpers is the registry of the AND/OR/XOR modules built by
// LowerOrXorAnd: a static truth table and a helper function destructuring wider
// operands into chunks which fit that table.  Both are constructed on first
// use, hence exist only if needed.  SHL/SHR use the separate shiftHelpers
// registry.
type bitwiseHelpers[W Word[W]] struct {
	baseID uint
	items  []descriptor.Module[W]
	// tableWidth is the operand width of the static truth table, or zero if
	// there is no table (i.e. the maximum static height admits none), in which
	// case the helper function operates on single bits instead.
	tableWidth uint
	// helperWidth is the operand width of the helper function.
	helperWidth uint
	// module identifiers of the table and helper (once constructed).
	table, helper util.Option[uint]
}

func newBitwiseHelpers[W Word[W]](baseID uint, tableWidth uint, helperWidth uint) *bitwiseHelpers[W] {
	// A single-bit table is never needed, since single-bit operations are
	// cheap arithmetic.
	if tableWidth < 2 {
		tableWidth = 0
	}
	//
	return &bitwiseHelpers[W]{baseID: baseID, tableWidth: tableWidth, helperWidth: helperWidth}
}

func (p *bitwiseHelpers[W]) modules() []descriptor.Module[W] {
	return p.items
}

func helperName(width uint) string {
	return fmt.Sprintf("$bit_xoa_u%d", width)
}

// invoke emits the bytecode applying AND/OR/XOR to a pair of operands of the
// given width: a memory read when they fit the static table, otherwise a call
// to the helper function.  The targets bind the per-operation results (in
// bitwiseOps order); unwanted results are marked DISCARD.
func (p *bitwiseHelpers[W]) invoke(width uint, sources []bytecode.RegisterId,
	targets []bytecode.RegisterId) Bytecode[W] {
	if width <= p.tableWidth {
		// Table read: the source operands are the (a, b) address lines and the
		// results are the (per-operation) data lines.
		return bytecode.NewMemRead[W](uint16(p.ensureTable()), sources, targets)
	}
	//
	util.Assert(width <= p.helperWidth, "unexpected bitwise operation of width %d", width)
	//
	return bytecode.CallFun[W](uint16(p.ensureHelper()), sources, targets)
}

// ensureTable returns the module id of the static truth table, creating it on
// first use.
func (p *bitwiseHelpers[W]) ensureTable() uint {
	if !p.table.HasValue() {
		p.table = util.Some(p.add(newBitwiseTable[W](p.tableWidth)))
	}
	//
	return p.table.Unwrap()
}

// ensureHelper returns the module id of the helper function, creating it on
// first use.
func (p *bitwiseHelpers[W]) ensureHelper() uint {
	if !p.helper.HasValue() {
		// NOTE: constructing the helper constructs the table it reads (if any),
		// which must therefore be added first (callees before callers).
		p.helper = util.Some(p.add(newBitwiseHelper(p)))
	}
	//
	return p.helper.Unwrap()
}

func (p *bitwiseHelpers[W]) add(module descriptor.Module[W]) uint {
	p.items = append(p.items, module)
	//
	return p.baseID + uint(len(p.items)) - 1
}

func lowerOrXorAndCode[W Word[W]](
	b Bytecode[W],
	registers split.Allocator[W],
	helpers *bitwiseHelpers[W],
) []Bytecode[W] {
	//
	bw, ok := b.(*bytecode.Bitwise[W])
	if !ok {
		return []Bytecode[W]{b}
	}
	//
	switch bw.Op {
	case bytecode.OP_AND, bytecode.OP_OR, bytecode.OP_XOR:
		return lowerBitwiseAndOrXor(bw, registers, helpers)
	default:
		return []Bytecode[W]{b}
	}
}

func lowerBitwiseAndOrXor[W Word[W]](
	b *bytecode.Bitwise[W],
	registers split.Allocator[W],
	helpers *bitwiseHelpers[W],
) []Bytecode[W] {
	if code := lowerConstantBitwise(b); code != nil {
		return code
	}
	// Determine bitwidth of bitwise operation
	p := bitwiseOperandWidth(b, registers.Registers())
	// Materialise a constant right operand into a register, since both the
	// unit-arithmetic and table paths below operate on registers only.

	// TODO: constant register, see: https://github.com/LFDT-Lineth/zkc/issues/1838
	right, pre := materialiseRight(b, registers)
	// Single-bit operations are cheap arithmetic (a&b = a*b, etc.);
	// inline them rather than calling a (static or not) table.
	if p == 1 {
		return append(pre, emitUnitBitwise(b.Op, registers, b.Target, b.Left, right)...)
	}
	// Both operands are now registers, so lowering only needs the operand
	// width p: a table read when p is small enough, otherwise a call to the
	// helper.
	targets := []bytecode.RegisterId{bytecode.DISCARD, bytecode.DISCARD, bytecode.DISCARD}
	targets[bitwiseOpIndex(b.Op)] = b.Target
	//
	return append(pre, helpers.invoke(p, []bytecode.RegisterId{b.Left, right}, targets))
}

// lowerConstantBitwise lowers an AND/OR/XOR whose right operand is a constant
// c for which no helper is needed, or returns nil if there is no such bypass.
// Specifically:
//   - c is operator's identity  (0b0.. for OR, 0b1.. for AND, 0b0.. for XOR)
//   - result is 0 (c = 0b0.. for AND)
//   - result is 0b1.. (c = 0b1.. for OR)
//   - c is behaving as a NOT (0b1.. for XOR)
func lowerConstantBitwise[W Word[W]](b *bytecode.Bitwise[W]) []Bytecode[W] {
	if !b.Right.IsConstant() {
		return nil
	}
	//
	var (
		zero W
		c    = b.Right.AsConstant()
		// mask is 2^w - 1 for the instruction's width w, computed within W
		// (rather than a Go integer) so that it is exact at any width.
		mask = zero.Not(uint(b.Bitwidth))
	)
	//
	switch {
	case resIsId(b.Op, c, mask):
		return []Bytecode[W]{bytecode.AddConst(b.Target, []bytecode.RegisterId{b.Left}, zero, b.Bitwidth)}
	case resultIsNull(b.Op, c):
		return []Bytecode[W]{bytecode.LoadConst(b.Target, zero, b.Bitwidth)}
	case resultIsMax(b.Op, c, mask):
		return []Bytecode[W]{bytecode.LoadConst(b.Target, mask, b.Bitwidth)}
	case resultIsNot(b.Op, c, mask):
		return []Bytecode[W]{bytecode.ConstSub(b.Target, []bytecode.RegisterId{b.Left}, mask, b.Bitwidth)}
	default:
		return nil
	}
}

// materialiseRight returns the right operand of a bitwise instruction as a
// register, loading a constant operand into a freshly allocated register of
// the instruction's width.  This is the single chokepoint through which
// constant operands are materialised, so that a future pass can deduplicate
// repeated constants here.
func materialiseRight[W Word[W]](b *bytecode.Bitwise[W], registers split.Allocator[W],
) (bytecode.RegisterId, []Bytecode[W]) {
	if !b.Right.IsConstant() {
		return b.Right.AsRegister(), nil
	}
	//
	reg := registers.Allocate("loxa", util.Some(uint(b.Bitwidth)))
	//
	return reg, []Bytecode[W]{bytecode.LoadConst(reg, b.Right.AsConstant(), b.Bitwidth)}
}

// bitwiseOperandWidth determines the operand width for a given AND/OR/XOR,
// being that of its widest operand.
func bitwiseOperandWidth[W word.Word[W]](b *bytecode.Bitwise[W], regs []Register[W]) uint {
	if b.Right.IsConstant() {
		// A constant is materialised at the instruction's width (see
		// materialiseRight).
		return max(maxBitwidthOf(regs, b.Left), uint(b.Bitwidth))
	}
	//
	return maxBitwidthOf(regs, b.Left, b.Right.AsRegister())
}

// emitUnitBitwise inlines a single-bit AND/OR/XOR of left and right into target,
// using the same overflow-free arithmetic identities as combineBit (a&b = a*b;
// a|b = a + (1-a)*b; a^b = a*(1-b) + (1-a)*b).  Temporaries are allocated in the
// enclosing function.
func emitUnitBitwise[W Word[W]](op bytecode.Operation, registers split.Allocator[W],
	target, left, right bytecode.RegisterId) []Bytecode[W] {
	var (
		zero  = word.Const64[W](0)
		one   = word.Const64[W](1)
		bit   = util.Some[uint](1)
		bit16 = util.Cast[uint16](bit.Unwrap())
	)
	//
	switch op {
	case bytecode.OP_AND:
		return []Bytecode[W]{bytecode.MulConst(target, []bytecode.RegisterId{left, right}, one, bit16)}
	case bytecode.OP_OR:
		oneReg := registers.Allocate("loxa", bit)
		na := registers.Allocate("loxa", bit)
		prod := registers.Allocate("loxa", bit)
		//
		return []Bytecode[W]{
			bytecode.LoadConst(oneReg, one, bit16),
			bytecode.SubConst(na, []bytecode.RegisterId{oneReg, left}, zero, bit16),
			bytecode.MulConst(prod, []bytecode.RegisterId{na, right}, one, bit16),
			bytecode.AddConst(target, []bytecode.RegisterId{left, prod}, zero, bit16),
		}
	case bytecode.OP_XOR:
		oneReg := registers.Allocate("loxa", bit)
		nb := registers.Allocate("loxa", bit)
		na := registers.Allocate("loxa", bit)
		l := registers.Allocate("loxa", bit)
		r := registers.Allocate("loxa", bit)
		//
		return []Bytecode[W]{
			bytecode.LoadConst(oneReg, one, bit16),
			bytecode.SubConst(nb, []bytecode.RegisterId{oneReg, right}, zero, bit16),
			bytecode.SubConst(na, []bytecode.RegisterId{oneReg, left}, zero, bit16),
			bytecode.MulConst(l, []bytecode.RegisterId{left, nb}, one, bit16),
			bytecode.MulConst(r, []bytecode.RegisterId{na, right}, one, bit16),
			bytecode.AddConst(target, []bytecode.RegisterId{l, r}, zero, bit16),
		}
	default:
		panic(fmt.Sprintf("unsupported unit bitwise operation: %d", op))
	}
}

// newBitwiseHelper builds the helper function for bitwise AND/OR/XOR.  This
// destructures each operand into chunks, applies every operation chunk-by-chunk
// and reassembles the results.  A chunk has the width of the static table from
// which it is read, though the most significant chunk is narrower when that
// does not divide the helper's width.  If there is no table, then chunks are
// instead single bits to which the operations are applied arithmetically.
func newBitwiseHelper[W Word[W]](helpers *bitwiseHelpers[W]) descriptor.Module[W] {
	var (
		b       = newBitwiseHelperBuilder[W](helpers.helperWidth)
		width   = util.Cast[uint16](b.width)
		widths  = descriptor.LimbWidths(max(helpers.tableWidth, 1), b.width)
		sources = make([][]bytecode.RegisterId, len(b.inputs))
		results = make([][]bytecode.RegisterId, len(bitwiseOps))
	)
	// Destructure each operand into its chunks (least significant first).
	for i, arg := range b.inputs {
		for j, w := range widths {
			sources[i] = append(sources[i], b.newComputed(fmt.Sprintf("arg%d_%d", i+1, j), w))
		}
		//
		b.emit(bytecode.AddVec[W](sources[i], []bytecode.RegisterId{arg}, width))
	}
	// Apply every operation to each chunk.
	for j, w := range widths {
		for i, res := range b.applyChunk(helpers, j, w, sources[0][j], sources[1][j]) {
			results[i] = append(results[i], res)
		}
	}
	// Reassemble the results.
	for i := range bitwiseOps {
		b.emit(bytecode.AssignV[W]([]bytecode.RegisterId{b.outputs[i]}, width, results[i]...))
	}

	b.emit(bytecode.NewRet[W]())

	return descriptor.NewFunction(helperName(b.width), b.regs(), descriptor.BYTECODE_FUNCTION, nil,
		[]BytecodeVector[W]{bytecode.NewVector(b.code...)})
}

// newBitwiseTable builds the (merged) static read-only truth table of the
// given width: a memory with two address lines (a, b) and one data line per
// operation, holding "a&b", "a|b" and "a^b" (in bitwiseOps order).
// The table enumerates every (a, b) pair,
// so it has 2^(2*width) rows; hence it is only built for a width where
// 2^(2*width) <= maxStaticHeight.
func newBitwiseTable[W Word[W]](width uint) descriptor.Module[W] {
	var (
		padding  W
		mask     = (uint64(1) << width) - 1
		rows     = uint64(1) << (2 * width)
		contents = make([]W, 0, rows*uint64(len(bitwiseOps)))
		regs     = []Register[W]{
			descriptor.NewInputRegister("a", util.Some(width), padding),
			descriptor.NewInputRegister("b", util.Some(width), padding),
			descriptor.NewOutputRegister("and", util.Some(width), padding),
			descriptor.NewOutputRegister("or", util.Some(width), padding),
			descriptor.NewOutputRegister("xor", util.Some(width), padding),
		}
	)
	//
	for row := uint64(0); row < rows; row++ {
		var (
			a = row >> width
			b = row & mask
			w W
		)
		//
		contents = append(contents, w.SetUint64(a&b), w.SetUint64(a|b), w.SetUint64(a^b))
	}
	//
	return descriptor.NewMemory(helperName(width), descriptor.PRIVATE_STATIC_MEMORY, util.None[uint](), regs, contents)
}

type bitwiseHelperBuilder[W Word[W]] struct {
	width   uint
	inputs  []bytecode.RegisterId
	outputs []bytecode.RegisterId
	base    []Register[W]
	code    []Bytecode[W]
	nextTmp uint
}

func newBitwiseHelperBuilder[W Word[W]](width uint) *bitwiseHelperBuilder[W] {
	var (
		padding W
		base    []Register[W]
		inputs  = []bytecode.RegisterId{0, 1}
		outputs = make([]bytecode.RegisterId, len(bitwiseOps))
	)

	for i := range inputs {
		base = append(base, descriptor.NewInputRegister(
			fmt.Sprintf("arg%d", i+1), util.Some(width), padding))
	}
	// One output per operation, in bitwiseOps order (immediately after the
	// inputs, matching how a call binds callee outputs).
	for i, op := range bitwiseOps {
		outputs[i] = bytecode.RegisterId(len(base))

		base = append(base, descriptor.NewOutputRegister(bitwiseOpName(op), util.Some(width), padding))
	}

	return &bitwiseHelperBuilder[W]{
		width:   width,
		inputs:  inputs,
		outputs: outputs,
		base:    base,
	}
}

func (p *bitwiseHelperBuilder[W]) regs() []Register[W] {
	return p.base
}

func (p *bitwiseHelperBuilder[W]) emit(insn Bytecode[W]) {
	p.code = append(p.code, insn)
}

// applyChunk emits the code applying every operation to the given chunk (of
// the given width) of the two operands, returning the results in bitwiseOps
// order.  The chunk is read from the static table or, if there is none, is a
// single bit to which the operations are applied arithmetically.
func (p *bitwiseHelperBuilder[W]) applyChunk(helpers *bitwiseHelpers[W], index int, width uint,
	lhs, rhs bytecode.RegisterId) []bytecode.RegisterId {
	var res = make([]bytecode.RegisterId, len(bitwiseOps))
	//
	if helpers.tableWidth == 0 {
		for i, op := range bitwiseOps {
			res[i] = p.combineBit(op, lhs, rhs)
		}
		//
		return res
	}
	//
	for i, op := range bitwiseOps {
		res[i] = p.newComputed(fmt.Sprintf("%s_%d", bitwiseOpName(op), index), width)
	}
	//
	p.emit(helpers.invoke(width, []bytecode.RegisterId{lhs, rhs}, res))
	//
	return res
}

// newBit allocates a fresh single-bit register.
func (p *bitwiseHelperBuilder[W]) newBit(prefix string) bytecode.RegisterId {
	return p.newComputed(prefix, 1)
}

func (p *bitwiseHelperBuilder[W]) newComputed(prefix string, width uint) bytecode.RegisterId {
	var padding W

	id := bytecode.RegisterId(len(p.base))
	name := fmt.Sprintf("%s_$%d", prefix, p.nextTmp)
	p.base = append(p.base, descriptor.NewComputedRegister(name, util.Some(width), padding))
	p.nextTmp++

	return id
}

// combineBit emits the code applying a given operation to a pair of single-bit
// registers, returning the (single-bit) register holding the result.
func (p *bitwiseHelperBuilder[W]) combineBit(op bytecode.Operation, lhs, rhs bytecode.RegisterId) bytecode.RegisterId {
	zero := word.Const64[W](0)
	one := word.Const64[W](1)
	bw16 := uint16(1)

	switch op {
	case bytecode.OP_AND:
		res := p.newBit("and")
		p.emit(bytecode.MulConst(res, []bytecode.RegisterId{lhs, rhs}, one, bw16))

		return res
	case bytecode.OP_OR:
		// a + (1-a)*b avoids the intermediate overflow of (a+b) when a=b=1
		oneReg := p.newBit("or_one")
		p.emit(bytecode.LoadConst(oneReg, one, bw16))

		na := p.newBit("or_na")
		p.emit(bytecode.SubConst(na, []bytecode.RegisterId{oneReg, lhs}, zero, bw16))

		prod := p.newBit("or_prod")
		p.emit(bytecode.MulConst(prod, []bytecode.RegisterId{na, rhs}, one, bw16))

		res := p.newBit("or")
		p.emit(bytecode.AddConst(res, []bytecode.RegisterId{lhs, prod}, zero, bw16))

		return res
	case bytecode.OP_XOR:
		// a*(1-b) + (1-a)*b avoids intermediate overflow when a=b=1
		oneReg := p.newBit("xor_one")
		p.emit(bytecode.LoadConst(oneReg, one, bw16))

		nb := p.newBit("xor_nb")
		p.emit(bytecode.SubConst(nb, []bytecode.RegisterId{oneReg, rhs}, zero, bw16))

		na := p.newBit("xor_na")
		p.emit(bytecode.SubConst(na, []bytecode.RegisterId{oneReg, lhs}, zero, bw16))

		l := p.newBit("xor_l")
		p.emit(bytecode.MulConst(l, []bytecode.RegisterId{lhs, nb}, one, bw16))

		r := p.newBit("xor_r")
		p.emit(bytecode.MulConst(r, []bytecode.RegisterId{na, rhs}, one, bw16))

		res := p.newBit("xor")
		p.emit(bytecode.AddConst(res, []bytecode.RegisterId{l, r}, zero, bw16))

		return res
	default:
		panic(fmt.Sprintf("unsupported bit combine opcode: %d", op))
	}
}

// resIsId reports whether constant c is the identity of op at the width whose
// all-ones value is mask.
func resIsId[W Word[W]](op bytecode.Operation, c, mask W) bool {
	switch op {
	case bytecode.OP_AND:
		return c.Cmp(mask) == 0
	case bytecode.OP_OR, bytecode.OP_XOR:
		return c.Cmp64(0) == 0
	default:
		panic(fmt.Sprintf("unsupported bit combine opcode: %d", op))
	}
}

// resultIsNull reports whether op with constant c always yields zero.
func resultIsNull[W Word[W]](op bytecode.Operation, c W) bool {
	switch op {
	case bytecode.OP_AND:
		return c.Cmp64(0) == 0
	case bytecode.OP_OR, bytecode.OP_XOR:
		return false
	default:
		panic(fmt.Sprintf("unsupported bit combine opcode: %d", op))
	}
}

// resultIsMax reports whether op with constant c always yields mask.
func resultIsMax[W Word[W]](op bytecode.Operation, c, mask W) bool {
	switch op {
	case bytecode.OP_OR:
		return c.Cmp(mask) == 0
	case bytecode.OP_AND, bytecode.OP_XOR:
		return false
	default:
		panic(fmt.Sprintf("unsupported bit combine opcode: %d", op))
	}
}

// resultIsNot reports whether op with constant c behaves as a bitwise NOT.
func resultIsNot[W Word[W]](op bytecode.Operation, c, mask W) bool {
	switch op {
	case bytecode.OP_XOR:
		return c.Cmp(mask) == 0
	case bytecode.OP_AND, bytecode.OP_OR:
		return false
	default:
		panic(fmt.Sprintf("unsupported bit combine opcode: %d", op))
	}
}

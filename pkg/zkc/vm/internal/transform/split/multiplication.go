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

package split

import (
	"fmt"
	"math/big"

	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/bytecode"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/descriptor"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/word"
)

// Multiplication splits a multiplication instruction "target = k · s0 · … · sn"
// into sum-of-products instructions, each of which fits
// within the bandwidth on its own.
//
// The approach is schoolbook long multiplication.  Each operand is cut into
// "pieces" and the target into "cells".
// A partial product aᵢ·bⱼ of two pieces sits at the bit
// offset given by the sum of their offsets, and is placed in the cell which
// contains that offset.  Each cell is then one instruction which sums its
// partial products along with the carry from the cell below, and writes its
// own bits and a carry into the cell above.  For two 16-bit registers cut into
// 8-bit pieces, with cells of 16 bits:
//
//	                        a₁     a₀
//	             ×          b₁     b₀
//	             ─────────────────────
//	                      a₀b₀
//	               a₁b₀
//	               a₀b₁
//	        a₁b₁
//	      ───────┬─────────────┬──────
//	      cell 1 │   cell 0    │
//
//	muladd c::cell₀ = a₀b₀ + 2⁸·a₁b₀ + 2⁸·a₀b₁
//	muladd    cell₁ = a₁b₁ + c
//
// A cell covering a whole target register is written into that register
// directly (this is the case for u16 multiplication in KOALABEAR_16 for example: input
// are cut in u8 pieces, and the target is a u16 register).
// Otherwise the cells of a register are concatenated.  The topmost
// cell has no carry, and partial products beyond the target are summed into
// instructions with a zero-width target.  Both reject a product which does not
// fit the target.
//
// The constant k is either folded into every partial product as a coefficient,
// or multiplied into the first operand beforehand (whichever needs fewer
// registers).  A product of more than two operands is a left fold: each
// intermediate product is computed in full, and its cells are the pieces used
// by the next step.
func Multiplication[W word.Word[W]](mapping LimbsMap[W], alloc Allocator[W], insn *bytecode.Arith[W],
) []Bytecode[W] {
	var (
		targetLimbs = applyLimbsMapReversed(mapping, insn.Target...)
		sourceLimbs = applyLimbsMapReversed(mapping, insn.Source...)
	)
	//
	if len(insn.Source) == 0 || insn.Constant.Cmp64(0) == 0 {
		// No source operands or a zero constant: the product is just the constant.
		return loadConstant(alloc, targetLimbs, insn.Constant)
	} else if len(targetLimbs) == len(insn.Target) && len(sourceLimbs) == len(insn.Source) &&
		descriptor.BitwidthOf(alloc, targetLimbs...).Unwrap() <= mapping.BandWidth() &&
		multiplicationFitsBandwidth(alloc, sourceLimbs, insn.Constant, mapping.BandWidth()) {
		// No register splitting needed: k * a * b and the target both fit within the bandwidth of the field.
		return []Bytecode[W]{bytecode.MulVecConst(targetLimbs, sourceLimbs, insn.Constant, insn.Bitwidth)}
	}
	//
	var (
		sources = make([][]RegisterId, len(insn.Source))
		shape   = mulShape{
			bandwidth:     mapping.BandWidth(),
			registerWidth: mapping.RegisterWidth(),
			staticWidth:   mapping.StaticWidth(),
			constant:      insn.Constant.BigInt(),
			target:        registerWidths(alloc, targetLimbs),
		}
	)
	//
	for i, s := range insn.Source {
		sources[i] = mapping.LimbIds(s)
		shape.operands = append(shape.operands, registerWidths(alloc, sources[i]))
	}
	//
	emitter := mulEmitter[W]{alloc: alloc, shape: shape, cuts: make(map[mulCut][]RegisterId),
		direct: make(map[RegisterId]bool)}
	//
	return emitter.emit(planMultiplication(shape), sources, targetLimbs)
}

// multiplicationFitsBandwidth determines whether the largest value this
// multiplication can produce fits within the machine bandwidth.  The exact
// unsigned upper bound is k * product(2^width(source)-1).
func multiplicationFitsBandwidth[W word.Word[W]](alloc Allocator[W], sources []RegisterId, constant W,
	bandwidth uint,
) bool {
	var maximum = new(big.Int).Set(constant.BigInt())
	//
	for _, source := range sources {
		width := alloc.Register(source).Bitwidth()
		// Native field registers do not have a finite declared bit width and
		// therefore cannot use the direct unsigned-multiplication path.
		if width.IsEmpty() {
			return false
		}
		//
		maximum.Mul(maximum, maxValue(width.Unwrap()))
		// Stop as soon as the result is already too wide.
		if uint(maximum.BitLen()) > bandwidth {
			return false
		}
	}
	//
	return true
}

// loadConstant assigns a constant across the target limbs.
func loadConstant[W word.Word[W]](alloc Allocator[W], targetLimbs []RegisterId, k W) []Bytecode[W] {
	var (
		insns []Bytecode[W]
		acc   = k
	)
	//
	for _, tl := range targetLimbs {
		var (
			tw    = alloc.Register(tl).Bitwidth().Unwrap()
			piece = acc.Slice(tw)
		)
		//
		acc = acc.Shr64(uint64(tw))
		//
		insns = append(insns, bytecode.AddVecConst([]RegisterId{tl}, nil, piece, util.Cast[uint16](tw)))
	}
	//
	return insns
}

func registerWidths[W word.Word[W]](alloc Allocator[W], regs []RegisterId) []uint {
	var widths = make([]uint, len(regs))
	//
	for i, reg := range regs {
		widths[i] = alloc.Register(reg).Bitwidth().Unwrap()
	}
	//
	return widths
}

// ============================================================================
// Emission
// ============================================================================

// mulValue is a value held across a sequence of registers, each occupying a
// given span of its bits.
type mulValue struct {
	regs  []RegisterId
	spans []mulSpan
}

// mulCut identifies a register cut into pieces of a given width.
type mulCut struct {
	reg   RegisterId
	width uint
}

// mulEmitter generates the instructions of a planned multiplication.
type mulEmitter[W word.Word[W]] struct {
	alloc Allocator[W]
	shape mulShape
	// pieces of each register cut so far, so that a register multiplied more
	// than once is cut only once.
	cuts map[mulCut][]RegisterId
	// registers read directly by a partial product (i.e. which were not cut).
	direct map[RegisterId]bool
	insns  []Bytecode[W]
}

func (p *mulEmitter[W]) emit(plan *mulPlan, sources [][]RegisterId, targets []RegisterId) []Bytecode[W] {
	var (
		acc   = p.cut(sources[0], plan.first)
		joins []Bytecode[W]
	)
	//
	for i, step := range plan.steps {
		var (
			cells   mulValue
			factors []mulOperand
		)
		//
		if step.operand >= 0 {
			factors = p.registerFactors(p.cut(sources[step.operand], step.width))
		} else {
			factors = p.constantFactors(step)
		}
		//
		if i+1 == len(plan.steps) {
			cells, joins = p.targetCells(step, targets)
		} else {
			cells = p.freshCells([]uint{step.total}, step.cell)
		}
		//
		p.multiply(step, acc, factors, cells)
		acc = cells
	}
	//
	return append(p.insns, joins...)
}

// cut a (little endian) sequence of registers into pieces of at most the given
// width.  A register which is already narrow enough is its own piece.
func (p *mulEmitter[W]) cut(limbs []RegisterId, width uint) mulValue {
	var (
		value  mulValue
		offset uint
	)
	//
	for _, limb := range limbs {
		var (
			limbWidth = p.alloc.Register(limb).Bitwidth().Unwrap()
			pieces    = []RegisterId{limb}
		)
		//
		if limbWidth > width {
			pieces = p.cutRegister(limb, limbWidth, width)
		} else {
			p.direct[limb] = true
		}
		//
		for _, piece := range pieces {
			var w = p.alloc.Register(piece).Bitwidth().Unwrap()
			//
			if w != 0 {
				value.regs = append(value.regs, piece)
				value.spans = append(value.spans, mulSpan{offset, w})
				offset += w
			}
		}
	}
	//
	return value
}

func (p *mulEmitter[W]) cutRegister(limb RegisterId, limbWidth uint, width uint) []RegisterId {
	var key = mulCut{limb, width}
	//
	if pieces, ok := p.cuts[key]; ok {
		return pieces
	}
	//
	var (
		pieces []RegisterId
		name   = p.alloc.Register(limb).Name()
	)
	// Name each piece as a limb of the register it is cut from.
	for i, span := range cutSpans([]uint{limbWidth}, width) {
		pieces = append(pieces, p.alloc.Allocate(fmt.Sprintf("%s'%d", name, i), util.Some(span.width)))
	}
	//
	p.insns = append(p.insns, bytecode.AddVec[W](pieces, []RegisterId{limb}, util.Cast[uint16](limbWidth)))
	p.cuts[key] = pieces
	//
	return pieces
}

// mulOperand is one factor of a partial product: either a register, or a
// constant (in which case the register is absent).
type mulOperand struct {
	reg      util.Option[RegisterId]
	offset   uint
	constant *big.Int
}

func (p *mulEmitter[W]) registerFactors(value mulValue) []mulOperand {
	var factors = make([]mulOperand, len(value.regs))
	//
	for i, reg := range value.regs {
		factors[i] = mulOperand{util.Some(reg), value.spans[i].offset, big.NewInt(1)}
	}
	//
	return factors
}

func (p *mulEmitter[W]) constantFactors(step mulStep) []mulOperand {
	var factors []mulOperand
	//
	for _, f := range constantFactors(step.coefficient, step.width) {
		factors = append(factors, mulOperand{util.None[RegisterId](), f.offset, f.maximum})
	}
	//
	return factors
}

// freshCells allocates a new register for every cell of an intermediate
// product.
func (p *mulEmitter[W]) freshCells(limbs []uint, width uint) mulValue {
	var value = mulValue{spans: cutSpans(limbs, width)}
	//
	for _, span := range value.spans {
		value.regs = append(value.regs, p.alloc.Allocate("m", util.Some(span.width)))
	}
	//
	return value
}

// targetCells determines the registers holding the cells of the final product.
// A cell covering a whole target limb is that limb, whilst the cells of any
// other limb are fresh registers which are subsequently concatenated into it.
func (p *mulEmitter[W]) targetCells(step mulStep, targets []RegisterId) (mulValue, []Bytecode[W]) {
	var (
		value  mulValue
		joins  []Bytecode[W]
		offset uint
	)
	//
	for _, limb := range targets {
		var (
			limbWidth = p.alloc.Register(limb).Bitwidth().Unwrap()
			spans     = cutSpans([]uint{limbWidth}, step.cell)
			regs      = []RegisterId{limb}
		)
		//
		// A target limb which is also read by a partial product cannot be
		// written until every partial product has been computed.
		if len(spans) > 1 || (len(spans) == 1 && p.direct[limb]) {
			regs = make([]RegisterId, len(spans))
			//
			for i, span := range spans {
				regs[i] = p.alloc.Allocate("m", util.Some(span.width))
			}
			//
			joins = append(joins, bytecode.AssignV[W]([]RegisterId{limb}, util.Cast[uint16](limbWidth), regs...))
		}
		//
		for i, span := range spans {
			value.regs = append(value.regs, regs[i])
			value.spans = append(value.spans, mulSpan{offset + span.offset, span.width})
		}
		//
		offset += limbWidth
	}
	//
	return value, joins
}

// multiply the accumulator by the given factors, writing the result into the
// given cells.
func (p *mulEmitter[W]) multiply(step mulStep, acc mulValue, factors []mulOperand, cells mulValue) {
	var (
		terms    = make([][]bytecode.MulAddTerm[W], len(cells.regs))
		overflow []bytecode.MulAddTerm[W]
		// largest value of each overflowing partial product
		maxima []*big.Int
		cell   = cellIndex(cells.spans, step.total)
		carry  = util.None[RegisterId]()
	)
	// Allocate partial products to cells.
	for i, a := range acc.regs {
		for _, b := range factors {
			var (
				offset  = acc.spans[i].offset + b.offset
				regs    = []RegisterId{a}
				maximum = maxValue(acc.spans[i].width)
				coeff   = new(big.Int).Set(b.constant)
			)
			//
			if b.reg.HasValue() {
				regs = append(regs, b.reg.Unwrap())
				maximum.Mul(maximum, maxValue(p.alloc.Register(b.reg.Unwrap()).Bitwidth().Unwrap()))
				coeff.Mul(coeff, step.coefficient)
			}
			//
			if offset >= step.total {
				// A partial product beyond the target must be zero, which
				// holds regardless of its (non-zero) coefficient.
				overflow = append(overflow, bytecode.MulAddTerm[W]{Coefficient: toWord[W](big.NewInt(1)), Factors: regs})
				maxima = append(maxima, maximum)
			} else {
				var c = cell[offset]
				//
				coeff.Lsh(coeff, offset-cells.spans[c].offset)
				terms[c] = append(terms[c], bytecode.MulAddTerm[W]{Coefficient: toWord[W](coeff), Factors: regs})
			}
		}
	}
	// Sum each cell, threading the carries.
	for i, reg := range cells.regs {
		var targets = []RegisterId{reg}
		// A merged cell was written by the cell below (as its carry).
		if step.merged[i] {
			util.Assert(len(terms[i]) == 0, "merged cell has partial products")
			continue
		}
		//
		if carry.HasValue() {
			terms[i] = append(terms[i], bytecode.MulAddTerm[W]{
				Coefficient: toWord[W](big.NewInt(1)), Factors: []RegisterId{carry.Unwrap()}})
			carry = util.None[RegisterId]()
		}
		//
		if width := step.carries[i]; width != 0 && step.merged[i+1] {
			// The cell above holds nothing but this carry, so write it there.
			targets = append(targets, cells.regs[i+1])
		} else if width != 0 {
			carry = util.Some(p.alloc.Allocate("c", util.Some(width)))
			targets = append(targets, carry.Unwrap())
		}
		//
		if len(terms[i]) == 0 {
			var zero W
			//
			p.insns = append(p.insns, bytecode.LoadConst(reg, zero, util.Cast[uint16](cells.spans[i].width)))
		} else {
			p.insns = append(p.insns, bytecode.NewMulAdd(targets, terms[i]))
		}
	}
	// Force the partial products beyond the target to zero, using as few
	// instructions as the bandwidth permits.
	for len(overflow) > 0 {
		var (
			n   = 0
			sum big.Int
		)
		//
		for n < len(overflow) && (n == 0 || fitsBandwidth(new(big.Int).Add(&sum, maxima[n]), p.shape.bandwidth)) {
			sum.Add(&sum, maxima[n])
			n++
		}
		// TODO: https://github.com/LFDT-Lineth/zkc/issues/2143 avoid allocating the zero register here.
		p.insns = append(p.insns, bytecode.NewMulAdd([]RegisterId{p.alloc.ZeroRegister()}, overflow[:n]))
		overflow, maxima = overflow[n:], maxima[n:]
	}
}

// cellIndex maps every bit offset below the given total to the cell which
// contains it.
func cellIndex(cells []mulSpan, total uint) []int {
	var index = make([]int, total)
	//
	for i, cell := range cells {
		for offset := cell.offset; offset < cell.offset+cell.width; offset++ {
			index[offset] = i
		}
	}
	//
	return index
}

func toWord[W word.Word[W]](value *big.Int) W {
	var w W
	//
	return w.SetBigInt(value)
}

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
	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/bytecode"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/descriptor"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/word"
)

// Bitwise splits a bitwise AND, OR or XOR instruction into one (or more)
// bitwise instructions of the same kind.  Unlike for e.g. addition, this does
// not require adding any carry lines.  For example, consider splitting this
// instruction (where all registers are u16):
//
// > x = y & z
//
// Suppose now that x, y and z are split into u8 registers (i.e. x=x1::x0, etc).
// Then, we end up with the following instructions:
//
// > x0 = y0 & z0
// > x1 = y1 & z1
//
// The same limb-wise decomposition applies to OR and XOR.  Thus, we can see
// that splitting bitwise operations is relatively straightforward.  A bitwise
// NOT is likewise split limb-wise, but at the width of the instruction.
func Bitwise[W word.Word[W]](mapping LimbsMap[W], alloc Allocator[W], insn *bytecode.Bitwise[W],
) []Bytecode[W] {
	if insn.Op == bytecode.OP_NOT {
		return bitwiseNot(mapping, alloc, insn)
	} else if insn.Right.IsConstant() {
		return bitwiseConst(mapping, alloc, insn)
	}
	//
	var (
		zero      W
		bytecodes []Bytecode[W]
		// LimbIds returns limbs least-significant first, which is exactly the
		// ordering we want since bitwise operations are limb-wise (i.e.
		// bit-position-aligned).
		targets = mapping.LimbIds(insn.Target)
		left    = mapping.LimbIds(insn.Left)
		right   = mapping.LimbIds(insn.Right.AsRegister())
		//
		n = max(len(targets), len(left), len(right))
	)
	//
	for i := range n {
		var (
			target RegisterId
			code   Bytecode[W]
		)
		//
		if i >= len(targets) {
			target = alloc.ZeroRegister()
		} else {
			target = targets[i]
		}
		//
		if i < len(left) && i < len(right) {
			code = newBitwiseBytecode(insn.Op, mapping, target, left[i], right[i])
		} else if i < len(left) {
			code = newBitwiseBytecode(insn.Op, mapping, target, left[i])
		} else if i < len(right) {
			code = newBitwiseBytecode(insn.Op, mapping, target, right[i])
		} else if i < len(targets) {
			code = bytecode.LoadConst(target, zero, util.Cast[uint16](mapping.Limb(target).Bitwidth().Unwrap()))
		} else {
			panic("unreachable")
		}
		//
		bytecodes = append(bytecodes, code)
	}
	//
	return bytecodes
}

func newBitwiseBytecode[W word.Word[W]](op bytecode.Operation, mapping LimbsMap[W], target RegisterId,
	sources ...RegisterId) Bytecode[W] {
	//
	var bitwidth uint
	// Determine operand bitwidth
	for _, src := range sources {
		bitwidth = max(bitwidth, mapping.Limb(src).Bitwidth().Unwrap())
	}
	//
	switch op {
	case bytecode.OP_AND:
		return newAndBytecode[W](bitwidth, target, sources...)
	case bytecode.OP_OR:
		return newOrBytecode[W](bitwidth, target, sources...)
	case bytecode.OP_XOR:
		return newXorBytecode[W](bitwidth, target, sources...)
	default:
		panic("unknown bitwise operator")
	}
}

func newAndBytecode[W word.Word[W]](bitwidth uint, target RegisterId, sources ...RegisterId) Bytecode[W] {
	var zero W
	//
	if len(sources) != 2 {
		return bytecode.LoadConst(target, zero, util.Cast[uint16](bitwidth))
	}
	//
	return bytecode.NewBitwise(bytecode.OP_AND, target, sources[0],
		bytecode.NewRegisterOperand[W](sources[1]), util.Cast[uint16](bitwidth))
}

func newOrBytecode[W word.Word[W]](bitwidth uint, target RegisterId, sources ...RegisterId) Bytecode[W] {
	if len(sources) != 2 {
		return bytecode.Assign[W](target, sources[0], util.Cast[uint16](bitwidth))
	}
	//
	return bytecode.NewBitwise(bytecode.OP_OR, target, sources[0],
		bytecode.NewRegisterOperand[W](sources[1]), util.Cast[uint16](bitwidth))
}

func newXorBytecode[W word.Word[W]](bitwidth uint, target RegisterId, sources ...RegisterId) Bytecode[W] {
	if len(sources) != 2 {
		// Surplus limb of the wider operand: the narrower operand contributes a
		// zero-extended limb, so "x ^ 0 = x" is the identity (an Assign), not a
		// complement.
		return bytecode.Assign[W](target, sources[0], util.Cast[uint16](bitwidth))
	}
	//
	return bytecode.NewBitwise(bytecode.OP_XOR, target, sources[0],
		bytecode.NewRegisterOperand[W](sources[1]), util.Cast[uint16](bitwidth))
}

func newNotBytecode[W word.Word[W]](bitwidth uint, target RegisterId, source RegisterId) Bytecode[W] {
	//
	return bytecode.NewBitwise(bytecode.OP_NOT, target, source,
		bytecode.NewRegisterOperand[W](source), util.Cast[uint16](bitwidth))
}

// bitwiseNot splits a bitwise NOT into one instruction per limb.  Unlike AND,
// OR and XOR, a complement does not map zero bits to zero bits, so the width at
// which it is taken matters.  That width is carried by the instruction itself,
// and need not match the width of either register involved.  For example,
// where x is u8 and y is u16, the following are not equivalent:
//
// > y = ~(x as u16)     which compiles to     y = ~x [u16]
// > y = (~x) as u16     which compiles to     y = ~x [u8]
//
// The first widens x and then complements it, so the (zero) high byte of x is
// complemented to ones.  The second complements x and then widens the result,
// so the high byte of y is zero.  Splitting y into u8 limbs (i.e. y = y1::y0)
// therefore gives, respectively:
//
// > y0 = ~x [u8]          > y0 = ~x [u8]
// > y1 = 0xff             > y1 = 0x00
//
// Conversely, a narrowed operand such as "~(y as u8)" occupies a register which
// is wider than the instruction.  In this case, only those limbs within the
// width of the instruction are complemented.
func bitwiseNot[W word.Word[W]](mapping LimbsMap[W], alloc Allocator[W], insn *bytecode.Bitwise[W],
) []Bytecode[W] {
	var (
		zero      W
		bytecodes []Bytecode[W]
		//
		targets = mapping.LimbIds(insn.Target)
		sources = mapping.LimbIds(insn.Left)
		// Widths of the limbs spanned by the instruction, which align with
		// those of the registers as all are split least-significant limb first.
		widths = descriptor.LimbWidths(mapping.RegisterWidth(), uint(insn.Bitwidth))
	)
	//
	for i := range max(len(targets), len(widths)) {
		var (
			target   RegisterId
			code     Bytecode[W]
			bwTarget uint16
		)
		// A result limb beyond the target must be zero (i.e. is an overflow
		// otherwise).
		if i >= len(targets) {
			target = alloc.ZeroRegister()
		} else {
			target = targets[i]
			bwTarget = util.Cast[uint16](mapping.Limb(target).Bitwidth().Unwrap())
		}
		//
		switch {
		case i >= len(widths):
			// Beyond the instruction's width, hence zero.
			code = bytecode.LoadConst(target, zero, bwTarget)
		case i < len(sources):
			code = newNotBytecode[W](widths[i], target, sources[i])
		default:
			// Source has no limb here (i.e. is zero extended), hence all ones.
			code = bytecode.LoadConst(target, zero.Not(widths[i]), bwTarget)
		}
		//
		bytecodes = append(bytecodes, code)
	}
	//
	return bytecodes
}

// bitwiseConst splits a bitwise AND, OR or XOR against a constant operand into
// one instruction per limb, mirroring the register case above: the constant is
// split at the same width as the register limbs (least-significant limb first,
// matching LimbIds), zero-extended as required.  Where the left operand has no
// limb at a given position, its (zero-extended) limb yields "0 op climb", which
// has no register to read and so is loaded directly — the analog of the
// one-source cases in newAndBytecode et al.
func bitwiseConst[W word.Word[W]](mapping LimbsMap[W], alloc Allocator[W], insn *bytecode.Bitwise[W],
) []Bytecode[W] {
	var (
		zero      W
		bytecodes []Bytecode[W]
		//
		targets = mapping.LimbIds(insn.Target)
		left    = mapping.LimbIds(insn.Left)
		climbs  = descriptor.SplitConstant(insn.Right.AsConstant(), mapping.RegisterWidth())
		//
		n = max(len(targets), len(left), len(climbs))
	)
	//
	for i := range n {
		var (
			target RegisterId
			code   Bytecode[W]
			// climb is zero when the constant has no limb at this position.
			climb    W
			bwTarget uint16
		)
		//
		if i >= len(targets) {
			target = alloc.ZeroRegister()
			bwTarget = 0
		} else {
			target = targets[i]
			bwTarget = util.Cast[uint16](mapping.Limb(target).Bitwidth().Unwrap())
		}
		//
		if i < len(climbs) {
			climb = climbs[i]
		}
		//
		switch {
		case i < len(left):
			bitwidth := max(mapping.Limb(left[i]).Bitwidth().Unwrap(), climb.BitLen())
			code = bytecode.NewBitwise(insn.Op, target, left[i],
				bytecode.NewConstantOperand(climb), util.Cast[uint16](bitwidth))
		case insn.Op == bytecode.OP_AND:
			code = bytecode.LoadConst(target, zero, bwTarget)
		default:
			// OR/XOR: 0 op climb == climb.
			code = bytecode.LoadConst(target, climb, bwTarget)
		}
		//
		bytecodes = append(bytecodes, code)
	}
	//
	return bytecodes
}

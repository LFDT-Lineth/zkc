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
package constraints

import (
	"fmt"
	"math/big"

	"github.com/LFDT-Lineth/zkc/pkg/schema/register"
	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/util/field"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/constraints/mirc"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/util/dfa"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm"
)

// InstructionTranslator encapsulates key information for translating an
// individual instruction (e.g. an assignment) into constraints.
type InstructionTranslator[W vm.Word[W], F field.Element[F]] struct {
	reader RegisterReader[F]
	writes dfa.Writes
}

// ReadRegister reads a given register whilst applying forwarding as needed
// depending on the given writes set.
func (p *InstructionTranslator[W, F]) ReadRegister(_rid vm.RegisterId) Expr[F] {
	var rid = register.NewId((uint(_rid)))
	return p.reader.ReadRegister(rid, p.writes.MaybeAssigned(_rid))
}

// WriteAndShiftRegisters constructs suitable accessors for the those registers
// written by a given microinstruction, and also shifts them (i.e. so they can
// be combined in a sum).  This activates forwarding for those registers for all
// states after this, and returns suitable expressions for the assignment.
func (p *InstructionTranslator[W, F]) WriteAndShiftRegisters(targets ...vm.RegisterId) []Expr[F] {
	lhs := make([]Expr[F], len(targets))
	offset := big.NewInt(1)
	// build up the lhs
	for i, _dst := range targets {
		var (
			dst       = register.NewId(uint(_dst))
			ith       = p.reader.Register(dst)
			ith_width = bitwidthOf(ith)
		)
		//
		lhs[i] = mirc.Variable[F](dst, ith_width, 0)
		//
		if i != 0 {
			lhs[i] = mirc.BigNumber[F](offset).Multiply(lhs[i])
		}
		// left shift offset by given register width.
		if !ith.IsNative() {
			offset.Lsh(offset, ith_width)
		} else if i != 0 || len(targets) != 1 {
			// NOTE: this should be unreachable, but is included as a safety
			// check.  Basically, when assigning a native register there should
			// only ever be exactly one target.
			panic(fmt.Sprintf("invalid native assignment (target %d/%d)", i, len(targets)))
		}
	}
	//
	return lhs
}

// ============================================================================
// Assignments
// ============================================================================

func (p *InstructionTranslator[W, F]) translateAdd(targets, sources []vm.RegisterId,
	constant W) Expr[F] {
	var (
		lhs           = p.WriteAndShiftRegisters(targets...)
		rhs []Expr[F] = make([]Expr[F], len(sources))
	)
	//
	for i := range len(sources) {
		rhs[i] = p.ReadRegister(sources[i])
	}
	// Optimise case where coeff == 0
	if constant.Cmp64(0) != 0 {
		rhs = append(rhs, mirc.BigNumber[F](constant.BigInt()))
	}
	//
	return mirc.Sum(lhs).Equals(mirc.Sum(rhs))
}

func (p *InstructionTranslator[W, F]) translateMul(targets, sources []vm.RegisterId,
	constant W) Expr[F] {
	var (
		lhs           = p.WriteAndShiftRegisters(targets...)
		rhs []Expr[F] = make([]Expr[F], len(sources))
	)
	//
	for i := range len(sources) {
		rhs[i] = p.ReadRegister(sources[i])
	}
	// Optimise case where coeff == 1
	if constant.Cmp64(1) != 0 {
		rhs = append(rhs, mirc.BigNumber[F](constant.BigInt()))
	}
	//
	return mirc.Sum(lhs).Equals(mirc.Product(rhs...))
}

// translateMulAdd translates a sum of products "targets = c₀·a₀·b₀ + … + cₙ·aₙ".
// Equality in the field implies equality over the integers only when neither
// side can reach the field modulus.  The splitting of multiplications is
// responsible for ensuring this, and it is checked here (regardless of whether
// bytecode validation is enabled) since the constraint is otherwise unsound.
func (p *InstructionTranslator[W, F]) translateMulAdd(code *vm.BytecodeMulAdd[W], enclosing vm.Module[W],
	bandwidth uint) Expr[F] {
	var (
		lhs = p.WriteAndShiftRegisters(code.Targets...)
		rhs = make([]Expr[F], len(code.Terms))
	)
	//
	checkMulAddBandwidth(code, enclosing, bandwidth)
	//
	for i, term := range code.Terms {
		var factors []Expr[F]
		// Optimise case where coeff == 1
		if term.Coefficient.Cmp64(1) != 0 {
			factors = append(factors, mirc.BigNumber[F](term.Coefficient.BigInt()))
		}
		//
		for _, f := range term.Factors {
			factors = append(factors, p.ReadRegister(f))
		}
		//
		rhs[i] = mirc.Product(factors...)
	}
	//
	return mirc.Sum(lhs).Equals(mirc.Sum(rhs))
}

// checkMulAddBandwidth is a asanity check. It panics if either side
// of a sum of products could exceed the given bandwidth.
func checkMulAddBandwidth[W vm.Word[W]](code *vm.BytecodeMulAdd[W], enclosing vm.Module[W], bandwidth uint) {
	var targets uint
	//
	for _, target := range code.Targets {
		var width = enclosing.Register(target).Bitwidth()
		//
		util.Assert(width.HasValue(), "sum of products assigns native register in %s", enclosing.Name())
		//
		targets += width.Unwrap()
	}
	//
	util.Assert(targets <= bandwidth, "sum of products target (u%d) exceeds field bandwidth (u%d) in %s",
		targets, bandwidth, enclosing.Name())
	//
	bits := code.Bitwidth(enclosing)
	//
	util.Assert(bits.HasValue(), "sum of products reads native register in %s", enclosing.Name())
	util.Assert(bits.Unwrap() <= bandwidth, "sum of products (u%d) exceeds field bandwidth (u%d) in %s",
		bits.Unwrap(), bandwidth, enclosing.Name())
}

// translateSub dispatches a subtraction. A subtract-with-borrow that carries a
// sign bit uses the signed form; any other subtraction uses the unsigned form.
func (p *InstructionTranslator[W, F]) translateSub(code *vm.BytecodeArith[W], enclosing vm.Module[W],
) Expr[F] {
	var (
		// Determine whether this is a subtract with borrow
		isSbb        = vm.IsSubtractWithBorrow(*code, enclosing)
		hasSignedBit = hasSignedBit(code.Target, enclosing)
	)
	//
	if isSbb && hasSignedBit {
		return p.translateSignedSub(code.Target, code.Source, code.Constant)
	} else if isSbb {
		panic("subtract with borrow bytecode missing sign bit")
	}
	//
	return p.translateUnsignedSub(code.Target, code.Source, code.Constant)
}

// translateCSub dispatches a constant subtraction. A subtract-with-borrow that
// carries a sign bit uses the signed form; any other subtraction uses the
// unsigned form.
func (p *InstructionTranslator[W, F]) translateCSub(code *vm.BytecodeArith[W], enclosing vm.Module[W],
) Expr[F] {
	var (
		// Determine whether this is a subtract with borrow
		isSbb        = vm.IsSubtractWithBorrow(*code, enclosing)
		hasSignedBit = hasSignedBit(code.Target, enclosing)
	)
	//
	if isSbb && hasSignedBit {
		return p.translateSignedCSub(code.Target, code.Source, code.Constant)
	} else if isSbb {
		panic("subtract with borrow bytecode missing sign bit")
	}
	//
	return p.translateUnsignedCSub(code.Target, code.Source, code.Constant)
}

func (p *InstructionTranslator[W, F]) translateUnsignedSub(targets, sources []vm.RegisterId,
	constant W) Expr[F] {
	var (
		minusOne = mirc.BigNumber[F](big.NewInt(-1))
		lhs      = p.WriteAndShiftRegisters(targets...)
		rhs      []Expr[F]
	)
	//
	for i := range len(sources) {
		if i == 0 {
			reg := p.reader.Register(register.NewId(uint(sources[i])))
			isZeroRegister := reg.WidthOrNative() == 0
			// Optimize case where the first source is a zero register
			// 0 - x0 - x1 - x2 - ... - xn - c
			if !isZeroRegister {
				rhs = append(rhs, p.ReadRegister(sources[i]))
			}
		} else {
			rhs = append(rhs, mirc.Product(minusOne, p.ReadRegister(sources[i])))
		}
	}
	// Optimise case where coeff == 0
	if constant.Cmp64(0) != 0 {
		var c = constant.BigInt()
		//
		rhs = append(rhs, mirc.BigNumber[F](c.Neg(c)))
	}
	//
	return mirc.Sum(lhs).Equals(mirc.Sum(rhs))
}

func (p *InstructionTranslator[W, F]) translateUnsignedCSub(targets, sources []vm.RegisterId,
	constant W) Expr[F] {
	var (
		minusOne           = mirc.BigNumber[F](big.NewInt(-1))
		lhs                = p.WriteAndShiftRegisters(targets...)
		rhs      []Expr[F] = make([]Expr[F], len(sources))
	)
	// Fill the rhs with the sources
	for i := range len(sources) {
		rhs[i] = mirc.Product(minusOne, p.ReadRegister(sources[i]))
	}
	// optimise case where constant == 0
	if constant.Cmp64(0) != 0 {
		// Case c - x0 - x1 - x2 - ... - xn
		// Add the constant to the rhs
		rhs = append(rhs, mirc.BigNumber[F](constant.BigInt()))
	}
	//
	return mirc.Sum(lhs).Equals(mirc.Sum(rhs))
}

func (p *InstructionTranslator[W, F]) translateSignedSub(targets, sources []vm.RegisterId,
	constant W) Expr[F] {
	var (
		minusOne           = mirc.BigNumber[F](big.NewInt(-1))
		lhs                = p.WriteAndShiftRegisters(targets...)
		rhs      []Expr[F] = make([]Expr[F], len(sources))
	)
	//
	for i := range len(sources) {
		if i == 0 {
			rhs[i] = p.ReadRegister(sources[i])
		} else {
			rhs[i] = mirc.Product(minusOne, p.ReadRegister(sources[i]))
		}
	}
	// Optimise case where coeff == 0
	if constant.Cmp64(0) != 0 {
		var c = constant.BigInt()
		//
		rhs = append(rhs, mirc.BigNumber[F](c.Neg(c)))
	}
	// Rebalance equation
	lhs, rhs = rebalanceSubtraction(lhs, rhs)
	// Done
	return mirc.Sum(lhs).Equals(mirc.Sum(rhs))
}

func (p *InstructionTranslator[W, F]) translateSignedCSub(targets, sources []vm.RegisterId,
	constant W) Expr[F] {
	var (
		minusOne           = mirc.BigNumber[F](big.NewInt(-1))
		lhs                = p.WriteAndShiftRegisters(targets...)
		rhs      []Expr[F] = make([]Expr[F], len(sources))
	)
	//
	// Fill the rhs with the sources
	for i := range len(sources) {
		rhs[i] = mirc.Product(minusOne, p.ReadRegister(sources[i]))
	}
	// optimise case where constant == 0
	if constant.Cmp64(0) != 0 {
		// Case c - x0 - x1 - x2 - ... - xn
		// Add the constant to the rhs
		rhs = append(rhs, mirc.BigNumber[F](constant.BigInt()))
	}
	// Rebalance equation
	lhs, rhs = rebalanceSubtraction(lhs, rhs)
	// Done
	return mirc.Sum(lhs).Equals(mirc.Sum(rhs))
}

// Consider an assignment b, X := Y - 1.  This should be translated into the
// constraint: X + 1 == Y + 256.b (assuming b is u1, and X/Y are u8).
func rebalanceSubtraction[F field.Element[F]](lhs []Expr[F], rhs []Expr[F]) ([]Expr[F], []Expr[F]) {
	var (
		n = len(lhs) - 1
		// Extract sign bit
		sign = lhs[n]
	)
	// Remove sign bit
	lhs = lhs[:n]
	// Move sign bit onto rhs
	rhs = append(rhs, sign)
	// Done
	return lhs, rhs
}

func (p *InstructionTranslator[W, F]) translateFieldAdd(target vm.RegisterId, sources []vm.RegisterId,
	constant W) Expr[F] {
	// NOTE: safe to reuse normal add translation here
	return p.translateAdd([]vm.RegisterId{target}, sources, constant)
}

func (p *InstructionTranslator[W, F]) translateFieldMul(target vm.RegisterId, sources []vm.RegisterId,
	constant W) Expr[F] {
	// NOTE: safe to reuse normal mul translation here
	return p.translateMul([]vm.RegisterId{target}, sources, constant)
}

func (p *InstructionTranslator[W, F]) translateFieldSub(target vm.RegisterId, sources []vm.RegisterId,
	constant W) Expr[F] {
	// NOTE: safe to reuse normal (unsigned) sub translation here
	return p.translateUnsignedSub([]vm.RegisterId{target}, sources, constant)
}

// translateConcat translates a concatenation assignment (BIT_CONCAT) which
// joins the source registers into the target register vector, weighting each
// source by 2^(bitwidth of the less-significant sources).  widths gives the bit
// width of each source register, least-significant first.
func (p *InstructionTranslator[W, F]) translateConcat(targets, sources []vm.RegisterId, widths []uint) Expr[F] {
	var (
		lhs           = p.WriteAndShiftRegisters(targets...)
		rhs []Expr[F] = make([]Expr[F], len(sources))
		acc           = big.NewInt(1)
	)
	//
	for i := range len(sources) {
		var coeff = mirc.BigNumber[F](acc)
		// Construct shifted term
		rhs[i] = mirc.Product(coeff, p.ReadRegister(sources[i]))
		// Shift the running weight left by this source's bit width (unless this
		// is the last source, in which case don't bother).  Note, for native
		// registers the last source will have a very large width, so we must
		// ignore it.
		if i+1 != len(sources) {
			acc = acc.Lsh(acc, widths[i])
		}
	}
	//
	return mirc.Sum(lhs).Equals(mirc.Sum(rhs))
}

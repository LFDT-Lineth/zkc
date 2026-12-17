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
	"slices"

	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/bytecode"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/descriptor"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/transform/split"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/word"
)

// LowerDivisions rewrites INT_DIV and INT_REM bytecodes into a non-deterministic
// hint followed by arithmetic validation (see expandDivMod for the emitted
// sequence and the rationale for its structure):
//
//	Hint{DIV_HINT, q, r, w, x, y}   // prover fills quotient, remainder and range witness
//	qy  = q * y
//	qyr = qy + r
//	0   = x - qyr            // written into a 0-width register: asserts x == q*y + r
//	rw1 = r + w + 1
//	0   = y - rw1            // written into a 0-width register: asserts y == r + w + 1
//
// A constant divisor c needs neither the hinted witness nor rw1 (see
// expandDivModConst):
//
//	Hint{DIV_HINT, q, r, x, c}      // prover fills quotient and remainder
//	qy  = q * c
//	qyr = qy + r
//	0   = x - qyr            // asserts x == q*c + r
//	w   = (c-1) - r          // asserts r < c
//
// NOTE: this transform must run before LowerComparisons.
func LowerDivisions[W Word[W]](program descriptor.Program[W]) descriptor.Program[W] {
	out := slices.Clone(program.Modules())

	for i, mod := range out {
		if fn, ok := mod.(*Function[W]); ok {
			out[i] = lowerDivisionFunction(fn)
		}
	}

	return descriptor.NewProgram(program.IsTracing(), program.Field(), program.MaxStaticHeight(), out...)
}

func lowerDivisionFunction[W Word[W]](fn *Function[W]) *Function[W] {
	var (
		vectors = fn.Vectors()
		nvecs   = make([]BytecodeVector[W], len(vectors))
		alloc   = split.NewAllocator(fn)
	)

	for i, vec := range vectors {
		nvecs[i] = vec.Map(func(_ uint, b Bytecode[W]) []Bytecode[W] {
			return lowerDivisionCode(b, alloc)
		})
	}

	return descriptor.NewFunction(fn.Name(), alloc.Registers(), fn.Kind(), fn.Effects(), nvecs)
}

// lowerDivisionCode replaces a DIVMOD bytecode with the hint+validation
// sequence (see expandDivMod, or expandDivModConst for a constant divisor).
// The hint produces both quotient and remainder, matching the bytecode's two
// targets exactly, so a source-level "/%" shares a single block for the pair.
func lowerDivisionCode[W Word[W]](b Bytecode[W], registers split.Allocator[W]) []Bytecode[W] {
	dr, ok := b.(*bytecode.DivMod[W])
	if !ok {
		return []Bytecode[W]{b}
	}
	//
	var (
		x  = dr.Dividend
		nX = registers.Register(x).Bitwidth().Unwrap()
	)
	// A constant divisor has a cheaper validation of its own.
	if dr.Divisor.IsConstant() {
		return expandDivModConst(dr.Quotient, dr.Remainder, x, dr.Divisor.AsConstant(), nX, registers)
	}
	//
	var (
		y  = dr.Divisor.AsRegister()
		nY = registers.Register(y).Bitwidth().Unwrap()
		w  = registers.Allocate("w", util.Some(nY))
	)
	//
	return expandDivMod(dr.Quotient, dr.Remainder, w, x, y, nX, nY, registers)
}

// expandDivModConst builds the hint+validation sequence for a division by the
// (non-zero) constant c, given the quotient q and remainder r registers.  It
// emits:
//
//	Hint{DIV_HINT, q, r, x, c}      // hint for quotient and remainder
//	qy  = q * c
//	qyr = qy + r
//	0   = x - qyr                   // asserts x == q*c + r
//	w   = (c-1) - r                 // asserts r <= c-1 (i.e. r < c)
//
// This differs from a register divisor in how the remainder is bounded, size of witness register,
// and the use of CSUB. 
//
// The divisor reaches the hint as a constant operand, which need not fit within
// a machine word, so no register is ever allocated for it.
func expandDivModConst[W Word[W]](q, r, x bytecode.RegisterId, c W, nX uint, registers split.Allocator[W],
) []Bytecode[W] {
	var (
		zero   = word.Const64[W](0)
		nC     = uint(c.BigInt().BitLen())
		cm1, _ = c.Sub64(1)
		qy     = registers.Allocate("qy", util.Some(nX))
		qyr    = registers.Allocate("qy_plus_r", util.Some(nX))
		w      = registers.Allocate("w", util.Some(nC))
		z      = registers.ZeroRegister()
		nX_bw  = util.Cast[uint16](nX)
		nC_bw  = util.Cast[uint16](nC)
	)
	//
	return []Bytecode[W]{
		bytecode.NewIntrinsic(bytecode.DIV_HINT,
			[]bytecode.RegisterVector{bytecode.NewRegisterVector(q), bytecode.NewRegisterVector(r)},
			[]bytecode.Operand[W]{bytecode.NewRegisterOperand[W](x), bytecode.NewConstantOperand(c)},
			util.None[uint16]()),
		bytecode.MulConst(qy, []bytecode.RegisterId{q}, c, nX_bw),
		// TODO: see https://github.com/LFDT-Lineth/zkc/issues/2420
		// once this is fixed, we can have r := x - qy directly.
		bytecode.AddConst(qyr, []bytecode.RegisterId{qy, r}, zero, nX_bw),
		bytecode.SubConst(z, []bytecode.RegisterId{x, qyr}, zero, nX_bw),
		bytecode.ConstSub(w, []bytecode.RegisterId{r}, cm1, nC_bw),
	}
}

// expandDivMod builds the shared hint+validation sequence for both INT_DIV and
// INT_REM by a register divisor y, given the (already allocated) quotient q,
// remainder r and range witness w registers.  It emits:
//
//	Hint{DIV_HINT, q, r, w, x, y}   // prover fills quotient, remainder and range witness
//	qy  = q * y
//	qyr = qy + r
//	0   = x - qyr                   // asserts x == q*y + r
//	rw1 = r + w + 1
//	0   = y - rw1                   // asserts y == r + w + 1 (i.e. r + w < y, so r < y)
//
// The validity checks are deliberately structured as two-operand differences
// asserted to be zero (x == qyr and y == rw1) rather than as a single
// three-operand subtraction (e.g. x - qy - r == 0).  A three-operand zero
// assertion cannot be split limb-wise without a borrow chain, and for wide
// operands that borrow grows past the field register width.  A two-operand zero
// assertion splits into independent per-limb equalities (see split.Subtraction),
// which needs no borrows.
func expandDivMod[W Word[W]](q, r, w, x, y bytecode.RegisterId, nX, nY uint,
	registers split.Allocator[W]) []Bytecode[W] {
	var (
		zero  = word.Const64[W](0)
		one   = word.Const64[W](1)
		qy    = registers.Allocate("qy", util.Some(nX))
		qyr   = registers.Allocate("qy_plus_r", util.Some(nX))
		rw1   = registers.Allocate("rw1", util.Some(nY))
		z     = registers.ZeroRegister()
		nX_bw = util.Cast[uint16](nX)
		nY_bw = util.Cast[uint16](nY)
	)
	//
	return []Bytecode[W]{
		bytecode.NewIntrinsic(bytecode.DIV_HINT,
			[]bytecode.RegisterVector{
				bytecode.NewRegisterVector(q), bytecode.NewRegisterVector(r), bytecode.NewRegisterVector(w),
			},
			[]bytecode.Operand[W]{bytecode.NewRegisterOperand[W](x), bytecode.NewRegisterOperand[W](y)},
			util.None[uint16]()),
		bytecode.MulConst(qy, []bytecode.RegisterId{q, y}, one, nX_bw),
		bytecode.AddConst(qyr, []bytecode.RegisterId{qy, r}, zero, nX_bw),
		bytecode.SubConst(z, []bytecode.RegisterId{x, qyr}, zero, nX_bw),
		bytecode.AddConst(rw1, []bytecode.RegisterId{r, w}, one, nY_bw),
		bytecode.SubConst(z, []bytecode.RegisterId{y, rw1}, zero, nY_bw),
	}
}

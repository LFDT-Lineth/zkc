// Copyright Consensys Incorporated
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
package descriptor

import (
	"math/big"

	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/array"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/bytecode"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/word"
)

// HasSignedBit reports whether the targets are wider than the operation
// and end in a u1 that did not come from register splitting.
//
// Example:
//
// b::w = (v as u17) - 1 with v u16 and b a u1
// b is the top bit of the unsigned result, not a sign bit.
//
// b::w = (v - 1) as u17 with v u16 and b a u1
// b is a sign bit.
func HasSignedBit[W word.Word[W]](mapping RegisterMap[W], opWidth uint16, targets ...RegisterId) bool {
	if len(targets) == 0 {
		return false
	}
	//
	lastTarget := mapping.Register(targets[len(targets)-1])
	// Check if the operation is widened to fit the targets
	isWidened := BitwidthOf(mapping, targets...).Unwrap() > uint(opWidth)
	//
	return lastTarget.Bitwidth().UnwrapOr(0) == 1 && isWidened && !lastTarget.IsSplitLimb()
}

// HasNativeRegisterId checks whether a given set of registers contains at least
// one native register.
func HasNativeRegisterId[W word.Word[W]](regs []RegisterId, mapping RegisterMap[W]) bool {
	return array.ContainsMatching(regs, func(rid RegisterId) bool {
		return mapping.Register(rid).IsNative()
	})
}

// HasNativeRegister checks whether a given set of registers contains at least
// one native register.
func HasNativeRegister[W word.Word[W]](regs []Register[W]) bool {
	return array.ContainsMatching(regs, func(reg Register[W]) bool {
		return reg.IsNative()
	})
}

// AreLimbsSorted is useful for determining whether or not the limbs in a given
// set of registers are ordered correctly.  Specifically, register limbs must be
// consecutive starting from the most-significant limb (e.g. "x'1, x'0, y" is
// OK, but "x'0, x'1, y" is not and neither is "x'0, y, x'1").  For now, this
// does accept e.g. "x'1,x'0,y,x'1,x'0".
func AreLimbsSorted[W word.Word[W]](limbs []Register[W]) bool {
	for i, limb := range limbs {
		var ith = limb.Name()
		// Check whether terminal split limb
		if id := ith.Index(); id.HasValue() {
			var (
				base = ith.Base()
				limb = id.Unwrap()
			)
			//
			if limb == 0 {
				continue
			} else if i+1 >= len(limbs) {
				return false
			} else if ip1 := limbs[i+1].Name(); ip1.Base() != base || ip1.Index().IsEmpty() {
				return false
			} else if nlimb := ip1.Index().Unwrap(); limb-1 != nlimb {
				return false
			}
			// Continue
		}
	}
	//
	return true
}

// CalculateAddBitwidth computes the minimal bitwidth required to hold the result
// of summing the given registers and constant.
//
// NOTE: none is returned when any source is a native (field-typed) register.
// Such a register has no fixed bitwidth — it can hold any field element up to
// the prime modulus — so the RHS has no finite width bound and could always
// overflow a fixed-width target.
func CalculateAddBitwidth[W word.Word[W]](sources []RegisterId, constant W, env RegisterMap[W]) util.Option[uint] {
	var (
		acc = func(lhs, rhs *big.Int) { lhs.Add(lhs, rhs) }
		max = CalculateMaximumValue(constant, sources, env, acc)
	)
	//
	return max.Map(func(val big.Int) uint { return uint(val.BitLen()) })
}

// CalculateSubBitwidth computes the minimal bitwidth required to hold the
// result of subtraction the first register from the sum of the remaining
// registers and constant.
//
// NOTE: none is returned when any source is a native (field-typed) register.
// Such a register has no fixed bitwidth — it can hold any field element up to
// the prime modulus — so the RHS has no finite width bound and could always
// overflow a fixed-width target.
func CalculateSubBitwidth[W word.Word[W]](sources []RegisterId, constant W, env RegisterMap[W]) util.Option[uint] {
	var (
		zero W
		acc  = func(lhs, rhs *big.Int) { lhs.Add(lhs, rhs) }
		lhs  = CalculateMaximumValue(zero, sources[:1], env, acc).Unwrap()
		rhs  = CalculateMaximumValue(constant, sources[1:], env, acc).Unwrap()
	)
	// Subtract one for rhs to account correctly for negative values.  This is
	// because negative values do not need to encode zero and, hence, can
	// account for one additional value.
	rhs.Sub(&rhs, big.NewInt(1))
	// Calculate bitwidth, including an additional bit for the sign
	return util.Some(1 + uint(max(lhs.BitLen(), rhs.BitLen())))
}

// CalculateCSubBitwidth computes the minimal bitwidth required to hold the
// result of subtracting every source register from the constant. bitwidth is
// the operation width carried on the arithmetic instruction. The constant is
// bounded by that width, just as a SUB minuend is bounded by its register
// width
func CalculateCSubBitwidth[W word.Word[W]](sources []RegisterId, constant W, bitwidth uint16,
	env RegisterMap[W]) util.Option[uint] {
	var (
		zero W
		acc  = func(lhs, rhs *big.Int) { lhs.Add(lhs, rhs) }
		lhs  = CalculateMaximumValue(constant, []RegisterId{}, env, acc).Unwrap()
		rhs  = CalculateMaximumValue(zero, sources, env, acc).Unwrap()
	)
	// Subtract one for rhs to account correctly for negative values.  This is
	// because negative values do not need to encode zero and, hence, can
	// account for one additional value.
	rhs.Sub(&rhs, big.NewInt(1))
	// The operation width stands in for the constant when the constant is
	// narrower
	return util.Some(1 + max(uint(bitwidth), uint(max(lhs.BitLen(), rhs.BitLen()))))
}

// CalculateMulBitwidth computes the minimal bitwidth required to hold the
// result of the product of the given registers and constant.
//
// NOTE: none is returned when any source is a native (field-typed) register.
// Such a register has no fixed bitwidth — it can hold any field element up to
// the prime modulus — so the RHS has no finite width bound and could always
// overflow a fixed-width target.
func CalculateMulBitwidth[W word.Word[W]](sources []RegisterId, constant W, env RegisterMap[W]) util.Option[uint] {
	var (
		acc = func(lhs, rhs *big.Int) { lhs.Mul(lhs, rhs) }
		max = CalculateMaximumValue(constant, sources, env, acc)
	)
	//
	return max.Map(func(val big.Int) uint { return uint(val.BitLen()) })
}

// CalculateMaximumValue computes the largest value which can be produced by the
// given set of registers and constant using the given accumulator function.
// Using this, its possible to determine the number of bits required to hold the
// resulting value.
//
// NOTE: none is returned when any source is a native (field-typed) register.
// Such a register has no fixed bitwidth — it can hold any field element up to
// the prime modulus — so the RHS has no finite width bound and could always
// overflow a fixed-width target.
func CalculateMaximumValue[W word.Word[W]](constant W, regs []RegisterId, regmap RegisterMap[W],
	acc func(*big.Int, *big.Int)) util.Option[big.Int] {
	//
	var maxVal big.Int
	// Initialise max value
	maxVal.Set(constant.BigInt())
	// Determine maximum expressible value
	for _, rod := range regs {
		var (
			v   = big.NewInt(1)
			reg = regmap.Register(rod)
		)
		// Check for native registers
		if reg.IsNative() {
			return util.None[big.Int]()
		}
		//
		v.Lsh(v, reg.Bitwidth().Unwrap())
		v.Sub(v, big.NewInt(1))
		// Accumulate maximum register value
		acc(&maxVal, v)
	}
	//
	return util.Some(maxVal)
}

// SplitConstant splits a given constant into a number of "limbs". For example,
// consider splitting the constant 0x7b2d into 8-bit limbs.  Then, this function
// returns the array [0x2d,0x7b].  Observe that the least significant limb is
// always returned first (i.e. at index zero in the resulting array).
func SplitConstant[W word.Word[W]](constant W, width uint) []W {
	var (
		acc   = constant
		limbs []W
	)
	//
	for i := 0; acc.Cmp64(0) != 0; i++ {
		// Extract bottom bits
		limbs = append(limbs, acc.Slice(width))
		// Shift down
		acc = acc.Shr64(uint64(width))
	}
	//
	return limbs
}

// SplitConstantReversed splits a given constant into a number of "limbs". For example,
// consider splitting the constant 0x7b2d into 8-bit limbs.  Then, this function
// returns the array [0x7b, 0x2d].  Observe that the most significant limb is
// always returned first (i.e. at index zero in the resulting array).
func SplitConstantReversed[W word.Word[W]](constant W, width uint) []W {
	var limbs = SplitConstant(constant, width)
	//
	array.ReverseInPlace(limbs)
	//
	return limbs
}

// SplitIntoLimbs splits a register into a number of limbs with the given maximum
// bitwidth.  For the resulting array, the least significant register is first.
// Since registers are always split to the maximum width as much as possible, it
// is only the most significant register which may (in some cases) have fewer
// bits than the maximum allowed.
func SplitIntoLimbs[W word.Word[W]](maxWidth uint, r Register[W]) []Register[W] {
	// We do not split native registers
	if r.Bitwidth().IsEmpty() {
		return []Register[W]{r}
	}
	// Non-native register can be split, so proceed.
	var bitwidth = r.Bitwidth().Unwrap()
	// Special case when register doesn't require splitting.  This is useful
	// because we want to retain the original register name exactly.
	if bitwidth <= maxWidth {
		return []Register[W]{r}
	}
	//
	var (
		kind     = r.Kind().AsSplitLimb()
		limbs    []Register[W]
		// Split padding value
		padding = SplitConstant(r.Padding(), maxWidth)
	)
	// Proceed with register splitting.
	for i := uint(0); bitwidth > 0; i++ {
		var (
			ith_width   = min(maxWidth, bitwidth)
			ith_name    = SplitRegisterName(r.Name().String(), i)
			ith_padding W
		)
		// Update padding (if applicable)
		if i < uint(len(padding)) {
			ith_padding = padding[i]
		}
		// Construct the limb.
		limbs = append(limbs, bytecode.NewRegister(kind, ith_name, util.Some(ith_width), ith_padding))
		//
		bitwidth -= ith_width
	}
	//
	return limbs
}

// LimbWidths determines the limb widths which would be determined for a
// register of the given size, assuming a maximum register width.  Observe that
// this does not support native registers.  For the resulting array, the least
// significant register is first. Since registers are always split to the
// maximum width as much as possible, it is only the most significant register
// which may (in some cases) have fewer bits than the maximum allowed.
func LimbWidths(maxWidth, registerWidth uint) []uint {
	var (
		bitwidth = registerWidth
		limbs    []uint
	)
	//
	for i := 0; bitwidth > 0; i++ {
		var ith_width = min(maxWidth, bitwidth)
		// construct limt
		limbs = append(limbs, ith_width)
		//
		bitwidth -= ith_width
	}
	// Done
	return limbs
}

// IsFinalLimbWithDedicatedSignBit reports whether targets describe the final
// limb of a (possibly split) CSUB whose result sign already occupies a
// dedicated trailing u1 target register.
//
// For a subtraction, every limb except the last has a u1 borrow appended to its
// targets, so its total target width exceeds the operation width; the final
// limb has no appended borrow, so its target width is no wider than the
// operation width (this also covers an unsplit, single instruction).
//
//	condition 1: the limb is final (targetWidth <= opWidth)
//
// The result's sign, when present, is materialised as a trailing u1 target on
// that final limb.
//
//	condition 2: the limb has a trailing u1 target (HasSignedBit)
//
// But that only holds when there is a magnitude limb in front of it; a lone u1
// target is a genuine value (e.g. the boolean selector "u1 = 1 - a - b" for
// switch-case selection), not a sign bit.
//
//	condition 3: len(targets) > 1
//
// The three conditions must therefore all hold. Callers use this to decide
// whether to count the sign bit when sizing the subtraction width.
func IsFinalLimbWithDedicatedSignBit[W word.Word[W]](env RegisterMap[W], targets []RegisterId, opWidth uint16) bool {
	if len(targets) == 0 {
		return false
	}
	//
	targetWidth := BitwidthOf(env, targets...).Unwrap()
	isLastLimb := targetWidth <= uint(opWidth)
	//
	return isLastLimb && HasSignedBit(env, opWidth, targets...) && len(targets) > 1
}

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
package interpreter

import (
	"fmt"
	"math/big"
	"slices"

	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/descriptor"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/interpreter/encoding"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/word"
)

// WideWord is an unsigned integer of arbitrary width, held as a little-endian
// sequence of 64-bit words (i.e. the first word is the least significant).
// This is used for operations over register vectors (e.g. wide shifts), where
// a value spans several registers and, hence, does not fit a machine word W.
// Observe the representation is independent of the machine word.
type WideWord struct {
	// Invariant: always at least one word.
	words []uint64
}

// LoadWideWord reads the next (base, len) operand as a wide word.  For a
// register vector, the lowest-indexed register holds the most-significant limb,
// so limbs are read least-significant first (highest index down to base) and
// placed at an increasing bit offset, spilling into the next word as the offset
// crosses a word boundary.  A bit cursor is used so the limb width need not
// divide 64.  The value of each limb must fit within 64 bits, which holds for
// any vector arising from register splitting (see word.Config).
func LoadWideWord[W word.Word[W]](regs []descriptor.Register[W], iter *encoding.Operands, pool, stack []W) WideWord {
	var (
		base, nbOfValues, isConst = iter.NextOperand()
		words                     []uint64
		cur                       uint64
		off                       uint
	)
	// A constant operand is a single value, though one which can span several
	// 64-bit words.
	if isConst && nbOfValues == 1 {
		for value := pool[base]; ; {
			words = append(words, value.Slice(64).Uint64())
			//
			if value = value.Shr64(64); value.Cmp64(0) == 0 {
				return WideWord{words}
			}
		}
	} else if isConst {
		// A constant wider than the machine word is a run of limbs, each as
		// wide as the word's bandwidth, most significant first (see
		// transform.ProgramToProgram).  Limbs are therefore read from the last
		// to the first, each contributing exactly bandwidth bits.
		var bandwidth = pool[base].Bandwidth()
		//
		for i := int(nbOfValues) - 1; i >= 0; i-- {
			var limb = pool[base+uint16(i)]
			//
			for remaining := bandwidth; remaining > 0; {
				var nbits = min(remaining, 64-off)
				//
				cur |= limb.Slice(nbits).Uint64() << off
				limb = limb.Shr64(uint64(nbits))
				off += nbits
				remaining -= nbits
				// The word is full: emit it.
				if off == 64 {
					words = append(words, cur)
					cur, off = 0, 0
				}
			}
		}
		// Flush any partial final word.
		if off > 0 {
			words = append(words, cur)
		}
		//
		return WideWord{words}
	}
	//
	for i := int(nbOfValues) - 1; i >= 0; i-- {
		var (
			reg = base + uint16(i)
			val = stack[reg].Uint64()
			// Bits which do not fit within the current word.  NOTE: shifting
			// by 64 (i.e. when off is zero) yields zero.
			carry = val >> (64 - off)
		)
		//
		cur |= val << off
		off += bitwidthOf(regs, reg)
		// The word is full: emit it and carry the overflow into the next.
		for off >= 64 {
			words = append(words, cur)
			cur, carry = carry, 0
			off -= 64
		}
	}
	// Flush any partial final word (and guarantee at least one word).
	if off > 0 || len(words) == 0 {
		words = append(words, cur)
	}
	//
	return WideWord{words}
}

// Store distributes the low bits of this wide word across the next (base, len)
// target register vector, returning that vector's total width.  The
// lowest-indexed register holds the most-significant limb, so limbs are written
// least-significant first (highest index down to base), reading each limb's
// bits at an increasing bit offset.  Any bits above the target width are
// dropped, hence the caller is responsible for checking the value fits (see
// FitsWithin).  Each limb must be at most 64 bits wide, which holds for any
// vector arising from register splitting (see word.Config).
func (p WideWord) Store[W word.Word[W]](regs []descriptor.Register[W], iter *encoding.Operands, stack []W) uint {
	var (
		base   = iter.Next()
		length = uint(iter.Next())
		zero   W
		off    uint
	)
	//
	for i := int(length) - 1; i >= 0; i-- {
		var (
			reg     = base + uint16(i)
			w       = bitwidthOf(regs, reg)
			wordIdx = off / 64
			bitIdx  = off % 64
			val     uint64
		)
		//
		if w > 64 {
			panic(fmt.Sprintf("target limb exceeds 64 bits (u%d)", w))
		}
		//
		if wordIdx < uint(len(p.words)) {
			val = p.words[wordIdx] >> bitIdx
			// Fold in bits from the next word when this limb straddles a word
			// boundary.
			if bitIdx+w > 64 && wordIdx+1 < uint(len(p.words)) {
				val |= p.words[wordIdx+1] << (64 - bitIdx)
			}
		}
		// NOTE: the mask is all ones when w is 64.
		stack[reg] = zero.SetUint64(val & (uint64(1)<<w - 1))
		off += w
	}
	//
	return off
}

// BigInt returns the value of this wide word as a big integer (e.g. for error
// reporting).
func (p WideWord) BigInt() *big.Int {
	var (
		value = new(big.Int)
		word  big.Int
	)
	//
	for _, w := range slices.Backward(p.words) {
		value.Lsh(value, 64)
		value.Or(value, word.SetUint64(w))
	}
	//
	return value
}

// FitsWithin determines whether this wide word fits within the given bitwidth
// (i.e. has no bit set at, or above, that width).
func (p WideWord) FitsWithin(bitwidth uint) bool {
	var last = bitwidth / 64
	//
	if last >= uint(len(p.words)) {
		return true
	} else if p.words[last]>>(bitwidth%64) != 0 {
		return false
	}
	//
	for _, w := range p.words[last+1:] {
		if w != 0 {
			return false
		}
	}
	//
	return true
}

// Min64 returns the smaller of this wide word and a given bound.  This allows
// (for example) a shift amount to be reduced to a single uint64, since a shift
// of at least some bound clears the result.
func (p WideWord) Min64(bound uint64) uint64 {
	// A set bit above the low word implies a value of at least 2^64 which,
	// therefore, exceeds the bound.
	for _, w := range p.words[1:] {
		if w != 0 {
			return bound
		}
	}
	//
	return min(p.words[0], bound)
}

// Shl shifts this wide word left by the given number of bits, returning the
// (possibly longer) result.  The bits shifted out of each word are carried into
// the next, so the value is never materialised in a single fixed-width
// accumulator and any width is handled.  A shift of zero bits degenerates to a
// whole-word offset.
func (p WideWord) Shl(n uint64) WideWord {
	var (
		whole = n / 64
		bits  = n % 64
		out   = make([]uint64, uint64(len(p.words))+whole+1)
		carry uint64
	)
	//
	for i, v := range p.words {
		out[uint64(i)+whole] = v<<bits | carry
		// NOTE: shifting by 64 (i.e. when bits is zero) yields zero.
		carry = v >> (64 - bits)
	}
	//
	out[uint64(len(p.words))+whole] = carry
	//
	return WideWord{out}
}

// Shr shifts this wide word right by the given number of bits.  Symmetric to
// Shl: the low bits of each next-more-significant word are folded into the top
// of the current word.
func (p WideWord) Shr(n uint64) WideWord {
	var (
		whole = n / 64
		bits  = n % 64
	)
	//
	if whole >= uint64(len(p.words)) {
		// Every bit is shifted out.
		return WideWord{[]uint64{0}}
	}
	//
	var out = make([]uint64, uint64(len(p.words))-whole)
	//
	for j := range out {
		var (
			src = uint64(j) + whole
			val = p.words[src] >> bits
		)
		// Fold in the low bits of the next word, which move into the top of this
		// one.  NOTE: shifting by 64 (i.e. when bits is zero) yields zero.
		if src+1 < uint64(len(p.words)) {
			val |= p.words[src+1] << (64 - bits)
		}
		//
		out[j] = val
	}
	//
	return WideWord{out}
}

// Slice returns the low bits of this wide word up to the given bitwidth (i.e.
// it discards every bit at, or above, that width).  NOTE: this reuses (and
// updates) the words of this wide word, which should not be used afterwards.
func (p WideWord) Slice(bitwidth uint) WideWord {
	var last = bitwidth / 64
	//
	if last < uint(len(p.words)) {
		p.words = p.words[:last+1]
		p.words[last] &= uint64(1)<<(bitwidth%64) - 1
	}
	//
	return p
}

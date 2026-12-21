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
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/array"
	"github.com/LFDT-Lineth/zkc/pkg/util/lazy"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/bytecode"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/descriptor"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/word"
)

// partSub "partial sub" represents a subtraction created during splitting which
// contributes towards the overall subtraction.
type partSub[W word.Word[W]] struct {
	targets  []RegisterId
	sources  []RegisterId
	constant W
	// bitwidth excludes any sign bit or appended borrow on arithmetic chunks.
	bitwidth uint16
}

// Subtraction splits a subtraction instruction into one (or more) subtraction
// instructions, potentially introducing one (or more) borrow lines at the same
// time.  For example, consider splitting this instruction (where both x and y
// are u16):
//
// > x = y - 1
//
// Suppose now that x (resp. y) is split into two u8 registers, x1 and x0 (resp.
// y1 and y0).  Then, we end up with the following instructions:
//
// > b::x0 = y0 - 1
// >    x1 = y1 - b
//
// Where b is a newly introduced (u1) borrow line.  The mechanism is identical
// to that of Addition: when a chunk's right-hand side produces more bits than
// its left-hand side can hold, a borrow register is allocated and spliced into
// the current chunk's LHS and the next chunk's RHS.
func Subtraction[W word.Word[W]](mapping LimbsMap[W], alloc Allocator[W], insn *bytecode.Arith[W],
) []Bytecode[W] {
	var pre []Bytecode[W]
	//
	if !requiresSplitting(mapping, insn) {
		return remapSubtraction(mapping, insn)
	} else if requiresBreakup(insn) {
		pre, insn, mapping = breakupSubtraction(mapping, alloc, insn)
	}
	//
	return append(pre, splitSubtraction(mapping, alloc, insn)...)
}

// Check whether this subtraction actually requires splitting or not.  This is
// important since, if it doesn't need splitting, then it doesn't need to be
// broken up.
// A subtraction requires splitting:
//   - when a source register must be split, because it maps to more than one limb;
//   - for a constant-subtraction (CSUB), when the immediate exceeds the register
//     width (the minuend is split into register-width limbs), or when the target
//     is wider than the bandwidth and so cannot be held in a single limb;
//   - for a plain subtraction, when the constant exceeds the register width and
//     the target is narrower than the bandwidth, or when the target is wider
//     than the bandwidth and so cannot be held in a single limb.
func requiresSplitting[W word.Word[W]](mapping LimbsMap[W], insn *bytecode.Arith[W]) bool {
	var bitwidth = descriptor.BitwidthOf(mapping, insn.Target...).Unwrap()
	//
	for _, source := range insn.Source {
		if len(mapping.LimbIds(source)) > 1 {
			return true
		}
	}
	// Check if the target width exceeds the bandwidth and cannot be held in a single limb.
	if bitwidth > mapping.BandWidth() {
		return true
	}
	// A CSUB immediate is the minuend, so it is split into register-width limbs
	// whenever it does not fit
	if insn.Op == bytecode.OP_CSUB {
		return !insn.Constant.FitsWithin(mapping.RegisterWidth())
	}
	// FIXME: there is a known bug here being addressed separately under #2342.
	// Specifically, subtraction should split when either the constant *or* the
	// bitwidth does not fit.  This change cannot be applied here, since it then
	// exposes problems related to the handling of wide constants.  In such
	// cases, we can have chunks with empty sources on which a borrow is then
	// (incorrectly) appended.
	return !insn.Constant.FitsWithin(mapping.RegisterWidth()) && bitwidth < mapping.BandWidth()
}

func requiresBreakup[W word.Word[W]](insn *bytecode.Arith[W]) bool {
	if insn.Op == bytecode.OP_CSUB {
		return len(insn.Source) >= 2
	}
	//
	var hasConstant = insn.Constant.Cmp64(0) != 0
	//
	return len(insn.Source) > 2 || (len(insn.Source) == 2 && hasConstant)
}

// Remap a subtraction which does not require real splitting.
func remapSubtraction[W word.Word[W]](mapping LimbsMap[W], insn *bytecode.Arith[W]) []Bytecode[W] {
	var (
		targets = applyLimbsMapReversed(mapping, insn.Target...)
		sources = applyLimbsMapReversed(mapping, insn.Source...)
	)
	//
	return []Bytecode[W]{
		bytecode.NewArith(insn.Op, targets, sources, insn.Constant, insn.Bitwidth),
	}
}

// Break up a subtraction with more than two operands into an addition, followed
// by a subtraction.  For example, consider the following:
//
// a = b - c - d
//
// Then this would be broken up into:
//
// t = c + d
// a = b - t
func breakupSubtraction[W word.Word[W]](mapping LimbsMap[W], alloc Allocator[W], insn *bytecode.Arith[W],
) ([]Bytecode[W], *bytecode.Arith[W], LimbsMap[W]) {
	var (
		zero     W
		bitwidth uint
		sub      *bytecode.Arith[W]
		tmpReg   RegisterId
		nmapping LimbsMap[W]
		pre      []Bytecode[W]
		fakeAdd  *bytecode.Arith[W]
	)
	if insn.Op == bytecode.OP_CSUB {
		// Determine bitwidth of temporary register
		bitwidth = descriptor.CalculateAddBitwidth(insn.Source, zero, mapping).Unwrap()
		// Create "fake" register to use for addition
		tmpReg, nmapping = allocateTemporary(bitwidth, mapping, alloc)
		// Sum the sources only
		fakeAdd = bytecode.NewArith(bytecode.OP_ADD, []bytecode.RegisterId{tmpReg}, insn.Source, zero,
			util.Cast[uint16](bitwidth))
		// Split the addition
		pre = Addition(nmapping, alloc, fakeAdd)
		// Use the original sources' range, which the temporary's width loses.
		// CalculateCSubBitwidth includes the sign bit, but the operation width excludes it.
		opWidth := descriptor.CalculateCSubBitwidth(insn.Source, insn.Constant, insn.Bitwidth, mapping).Unwrap() - 1
		// create new subtraction with the original operation width
		sub = bytecode.NewArith(bytecode.OP_CSUB, insn.Target, []bytecode.RegisterId{tmpReg}, insn.Constant,
			util.Cast[uint16](opWidth))
	} else {
		// Determine bitwidth of temporary register
		bitwidth = descriptor.CalculateAddBitwidth(insn.Source[1:], insn.Constant, mapping).Unwrap()
		// Create "fake" register to use for addition
		tmpReg, nmapping = allocateTemporary(bitwidth, mapping, alloc)
		// Create addition for splitting
		fakeAdd = bytecode.NewArith(bytecode.OP_ADD, []bytecode.RegisterId{tmpReg}, insn.Source[1:],
			insn.Constant, util.Cast[uint16](bitwidth))
		// Split the addition
		pre = Addition(nmapping, alloc, fakeAdd)
		// create new subtraction
		sub = bytecode.NewArith(bytecode.OP_SUB, insn.Target, []bytecode.RegisterId{insn.Source[0], tmpReg},
			zero, insn.Bitwidth)
	}
	//
	return pre, sub, nmapping
}

func splitSubtraction[W word.Word[W]](mapping LimbsMap[W], alloc Allocator[W], insn *bytecode.Arith[W],
) []Bytecode[W] {
	// NOTE: by breaking up subtractions, we guarantee here that there at most
	// two source limbs.
	util.Assert(len(insn.Source) <= 2, "internal failure")
	// Compare the full target width with the operation width before splitting.
	var (
		hasSignedBit    = descriptor.HasSignedBit(mapping, insn.Bitwidth, insn.Target...)
		chunks, context = initialiseSubChunks(mapping, alloc, insn.Target, insn.Source, insn.Constant, hasSignedBit)
	)
	// A zero assignment of the form "0 = a - b" (a zero-width target, two operands and
	// no constant) asserts a == b.  Split limb-wise, this is exactly asserting a_i == b_i
	// for every limb independently, which requires NO borrow chain — equal values have
	// equal limbs.  Threading borrows instead would be unsound-free but catastrophic for
	// width: a zero-width target cannot absorb any bits, so each limb's entire value is
	// forced into the borrow, and those borrows compound across limbs until they exceed
	// the field's register width (e.g. a u256 difference needs a u256-wide borrow).  So
	// for this case we leave the chunks as independent per-limb assertions.
	if !isZeroDifference(mapping, insn) {
		// Next, add borrow lines as needed
		chunks = insertSubBorrowLines(alloc, chunks, hasSignedBit)
	}
	// Handle CSUB case
	if insn.Op == bytecode.OP_CSUB {
		codes := array.Map(chunks, func(_ uint, chunk partSub[W]) Bytecode[W] {
			return csubAssignment(alloc, chunk)
		})
		//
		return append(codes, context...)
	}
	// Convert chunks into assignments
	return append(array.Map(chunks, subAssignment[W]), context...)
}

// isZeroDifference determines whether the given subtraction is a zero assignment of
// the form "0 = a - b": a zero-width target subtracting exactly two operands with no
// constant.  Such an assertion (a == b) decomposes into independent per-limb equalities
// and therefore needs no borrow chain (see Subtraction).
func isZeroDifference[W word.Word[W]](mapping LimbsMap[W], insn *bytecode.Arith[W]) bool {
	if len(insn.Source) != 2 || insn.Constant.Cmp64(0) != 0 {
		return false
	}
	//
	var width uint
	//
	for _, t := range insn.Target {
		width += mapping.Register(t).Bitwidth().Unwrap()
	}
	//
	return width == 0
}

// initialiseLineaChunks splits the source registers (and constant) into
// least-significant-first chunks, then assigns target limbs to each chunk
// according to the number of bits the corresponding RHS can produce.
func initialiseSubChunks[W word.Word[W]](mapping LimbsMap[W], alloc Allocator[W],
	targets, sources []RegisterId, constant W, hasSignedBit bool) ([]partSub[W], []Bytecode[W]) {
	//
	var (
		zero W
		// Extract register width
		regWidth = mapping.RegisterWidth()
		// Determine target limbs
		limbs = applyLimbsMapReversed(mapping, targets...)
		// Initialise register stack
		stack = RegisterStack[W]{limbs, alloc, nil}
		// Initialise limb "matrix"
		matrix = newLimbMatrix(sources, mapping)
		// Split the cosntant
		constants = descriptor.SplitConstant(constant, mapping.RegisterWidth())
		//
		nChunks, nConstants = len(matrix.chunks), len(constants)
		codes               []partSub[W]
	)
	// Initialise partial additions
	for i := range max(nChunks, nConstants) {
		var (
			lhs = stack.SelectExact(regWidth)
			rhs = lazy.IfDefault(i < nChunks, lazy.Read(i, matrix.chunks))
			c   = lazy.IfDefault(i < nConstants, lazy.Read(i, constants))
		)

		chunkBitwidth := chunkBitwidth(alloc, lhs)
		// Exclude the sign bit from the chunk width only in the chunk that consumes the last target limb.
		if stack.Size() == 0 && chunkBitwidth > 0 && hasSignedBit {
			chunkBitwidth--
		}
		//
		codes = append(codes, partSub[W]{lhs, mapSubRhs(rhs, alloc), c, chunkBitwidth})
	}
	// Handle overhangs.  This arises e.g. when assigning a small constant to a
	// wide target register.
	for stack.Size() > 0 {
		var limb = []RegisterId{stack.Pop()}
		//
		codes = append(codes, partSub[W]{limb, nil, zero, chunkBitwidth(alloc, limb)})
	}
	//
	return codes, stack.post
}

func mapSubRhs[W word.Word[W]](rhs []util.Option[RegisterId], alloc Allocator[W]) []RegisterId {
	var res []RegisterId
	//
	for i, rhs := range rhs {
		if i == 0 && rhs.IsEmpty() {
			// allocate zero line
			res = append(res, alloc.ZeroRegister())
		} else if rhs.HasValue() {
			res = append(res, rhs.Unwrap())
		}
	}
	//
	return res
}

// insertSubBorrowLines verifies that each subtraction chunk fits within its
// assigned target limbs, returning an updated chunk sequence.  When a chunk's
// RHS produces more bits than its LHS can hold, a borrow register is allocated
// and spliced into the current chunk's LHS and the next chunk's RHS.  The final
// chunk is skipped since its overflow represents the top bits with no successor
// to absorb it.
//
// If the final chunk holds only the sign bit, the preceding chunk writes its
// borrow directly to the sign register and the final chunk is removed for efficiency.
func insertSubBorrowLines[W word.Word[W]](alloc Allocator[W], chunks []partSub[W], hasSignedBit bool) []partSub[W] {
	//
	for i := range len(chunks) {
		// u1 borrow lines are always required for subtraction.
		if i+1 < len(chunks) {
			// For the last but one chunk, reuse the sign register as the final borrow
			// only if it occupies its own chunk.
			if i == len(chunks)-2 && hasSignedBit && isStandaloneBitChunk(chunks[i+1]) {
				chunks[i].targets = append(chunks[i].targets, chunks[i+1].targets[0])
				// Drop the last chunk, as it was combined into the previous chunk.
				return chunks[:i+1]
			}
			// Otherwise, allocate a new borrow line with name "b$N"
			var (
				borrow = alloc.Allocate("b", util.Some[uint](1))
			)
			// insert borrow line
			chunks[i].targets = append(chunks[i].targets, borrow)
			chunks[i+1].sources = append(chunks[i+1].sources, borrow)
		}
	}
	//
	return chunks
}

// subAssignment lowers a chunk back into a concrete unsigned vectorMinusConstant
// instruction.
func subAssignment[W word.Word[W]](_ uint, chunk partSub[W]) Bytecode[W] {
	var zero W
	// Check for non-subtraction case
	if len(chunk.sources) == 0 {
		return bytecode.LoadConstVec(chunk.targets, zero, chunk.bitwidth)
	}
	// Done
	return bytecode.SubVecConst(chunk.targets, chunk.sources, chunk.constant, chunk.bitwidth)
}

// csubAssignment lowers a constant subtraction chunk into bytecode.
func csubAssignment[W word.Word[W]](alloc Allocator[W], chunk partSub[W]) Bytecode[W] {
	var zero W
	// Check for non-subtraction case
	if len(chunk.sources) == 0 {
		return bytecode.LoadConstVec(chunk.targets, zero, chunk.bitwidth)
	}
	// If the target is only the sign bit, -sign = 0 - high - borrow, so sign = high + borrow.
	if isZeroMinuendSignChunk(alloc, chunk) {
		return bytecode.AddVec[W](chunk.targets, chunk.sources, 1)
	}
	// Done
	return bytecode.ConstSubVec(chunk.targets, chunk.sources, chunk.constant, chunk.bitwidth)
}

// isZeroMinuendSignChunk reports whether a CSUB chunk has a zero minuend
// and targets only the sign bit, with no magnitude bits.
func isZeroMinuendSignChunk[W word.Word[W]](alloc Allocator[W], chunk partSub[W]) bool {
	return chunk.bitwidth == 0 && len(chunk.targets) == 1 && chunk.constant.Cmp64(0) == 0 &&
		chunkBitwidth(alloc, chunk.targets) == 1
}

// isStandaloneBitChunk reports whether the chunk has a single one-bit target,
// no source registers and a zero constant.
func isStandaloneBitChunk[W word.Word[W]](chunk partSub[W]) bool {
	return chunk.bitwidth == 1 && len(chunk.targets) == 1 &&
		len(chunk.sources) == 0 && chunk.constant.Cmp64(0) == 0
}

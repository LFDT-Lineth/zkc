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
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/stack"
	"github.com/LFDT-Lineth/zkc/pkg/util/math"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/bytecode"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/descriptor"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/word"
)

// Naming used by generated range modules.
const (
	// RANGE_MODULE_PREFIX is the prefix of the name of every range module: the
	// range module for a width N is named "$range_uN".
	RANGE_MODULE_PREFIX = "$range_u"
)

var (
	// RANGE_VALUE_NAME is the name of the column of a range module holding the
	// values in range.  This is the lookup recipient, so callers wiring the
	// (deferred) lookups can rely on a single, uniform target name.
	RANGE_VALUE_NAME = descriptor.BaseRegisterName("value")
)

// RangeSplit records how a width too wide for a static range table is
// destructured into a low half and a high half, where Lo + Hi == width.
type RangeSplit struct {
	Lo, Hi uint
}

// RangeSplits determines, for a program to which AddRangeChecks has been
// applied, how each width too wide for a static range table is destructured
// into two halves.
func RangeSplits[W Word[W]](program descriptor.Program[W]) map[uint]RangeSplit {
	var (
		maxStaticWidth = math.FloorLog2(program.MaxStaticHeight())
		splits         = make(map[uint]RangeSplit)
	)
	//
	for w, split := range neededRangeWidths(program.Modules(), maxStaticWidth) {
		if w > maxStaticWidth {
			splits[w] = split
		}
	}
	//
	return splits
}

// AddRangeChecks adds, for every register width which is range-proved against
// a static table, the module "$range_un" holding that table: a static memory
// enumerating every valid value 0 .. 2^n - 1 in a single value column.  Such a
// table exists for widths n <= maxStaticWidth only.
func AddRangeChecks[W Word[W]](program descriptor.Program[W]) descriptor.Program[W] {
	var (
		modules = program.Modules()
		// maxStaticWidth is the largest X for which 2^X <= maxStaticHeight (the
		// max static table size), i.e. floor(log2(maxStaticHeigh)).
		// It represents the maximum register width for which a static table can be use to range-check it.
		maxStaticWidth = math.FloorLog2(program.MaxStaticHeight())
		// Generate the static range tables.
		extra = generateRangeModules(modules, maxStaticWidth)
	)
	// Reassemble the program with the original modules plus the range modules.
	return descriptor.NewProgram(program.IsTracing(), program.Field(),
		program.MaxStaticHeight(), append(slices.Clone(modules), extra...)...)
}

// generateRangeModules constructs the static range table of every width which
// needs one, in ascending width order (for deterministic output).
func generateRangeModules[W Word[W]](modules []descriptor.Module[W], maxStaticWidth uint) []descriptor.Module[W] {
	var (
		// Every width which is range-proved, mapped to its decomposition.
		splits = neededRangeWidths(modules, maxStaticWidth)
		// Freshly generated range modules.
		extra []descriptor.Module[W]
		// Widths covered by a static table.
		widths []uint
	)
	//
	for w := range splits {
		if w <= maxStaticWidth {
			widths = append(widths, w)
		}
	}
	//
	slices.Sort(widths)
	//
	for _, w := range widths {
		// Note, this could be optimized:
		// https://github.com/LFDT-Lineth/zkc/issues/1910
		// and https://github.com/LFDT-Lineth/zkc/issues/1911
		extra = append(extra, newStaticRangeTable[W](rangeModuleName(w), w))
	}

	return extra
}

// MAX_BITWIDTH_POLYNOMIAL_RANGE_CHECK is the largest bitwidth which is
// range-checked by a vanishing constraint, rather than by a lookup into a range
// module.  Specifically, a register r of width w at or below this is checked by
// the polynomial constraint r * (r - 1) * ... * (r - (2^w - 1)) == 0, whose
// degree (2^w) is what bounds this.
const MAX_BITWIDTH_POLYNOMIAL_RANGE_CHECK uint = 2

// neededRangeWidths computes the decomposition of every width which is
// range-proved by a lookup.
func neededRangeWidths[W Word[W]](modules []descriptor.Module[W], maxStaticWidth uint) map[uint]RangeSplit {
	var (
		// Worklist of bitwidths needing to be processed
		worklist = NewBitwidthSet(maxStaticWidth)
	)
	//
	for _, mod := range modules {
		switch mod := mod.(type) {
		case *Function[W]:
			// Seed from the PC register, which is added later while lowering to
			// mir (see translateFunction).
			if !mod.IsNative() && !mod.IsOneLine() {
				worklist.AddWidth(mod.PcWidth())
			}
			// Only seed output registers for native functions
			if mod.IsNative() {
				worklist.AddChecked(mod.Outputs()...)
				continue
			}
			// Seed from every checked register.
			worklist.AddChecked(mod.Registers()...)
			// Seed from every cast, which is range-checked against its own
			// (narrower) width rather than that of its target register.
			worklist.AddCasts(mod.Vectors()...)
		case *descriptor.Memory[W]:
			// Seed from every checked column of the memory's table. This include
			// registers of the memory (address, data, timestamp) and any other columns that are range-checked.
			for _, w := range memoryColumnWidths(mod) {
				worklist.AddWidth(w)
			}
		}
	}
	// Destructure each width wider than the static limit, pulling in its halves.
	return decomposeAll(worklist)
}

// memoryColumnWidths returns the width of every column of a given memory's
// table which is range-proved when generating constraints.
// Static memories have no range-checked columns, so return nil for them.
func memoryColumnWidths[W Word[W]](mem *descriptor.Memory[W]) []uint {
	var widths []uint
	//
	if mem.IsStatic() {
		return nil
	}
	//
	for _, reg := range mem.Registers() {
		if !reg.IsNative() {
			widths = append(widths, reg.Bitwidth().Unwrap())
		}
	}
	//
	return widths
}

func decomposeAll(worklist *BitwidthSet) map[uint]RangeSplit {
	// Final decompositions, keyed by width (one entry per dequeued width).
	var splits = make(map[uint]RangeSplit)
	//
	for worklist.Size() > 0 {
		var n = worklist.Pop()
		//
		if n <= worklist.MaxStaticWidth() {
			// Leaf width: handled by a static table, no decomposition.
			splits[n] = RangeSplit{}
		} else {
			lo, hi := decompose(n, worklist)
			splits[n] = RangeSplit{Lo: lo, Hi: hi}
			worklist.AddWidth(lo)
			worklist.AddWidth(hi)
		}
	}
	//
	return splits
}

// decompose chooses how to destructure a width n > maxStaticWidth into two halves summing to n
// The aim is to minimize:
// - the number of fresh range tables introduced, by reusing existing widths where possible.
// - the number of new registers introduced. Remember that 1 register is introduced by the prover for up to
// packedLookups (see --stats) lookups to different module.
// - lookup to non static tables, which creates more cells and raise the trace expansion time.
func decompose(n uint, bitwidths *BitwidthSet) (lo, hi uint) {
	// First: if n even, and n/2 has already been seen, then return (n/2, n/2). This creates 2 lookups to the same module,
	// so only one register is introduced by the prover. For n <= 2*maxStaticWidth, it creates lookups to static tables,
	// so no more cells introduced during trace expansion.
	if n%2 == 0 && bitwidths.Visited(n/2) {
		return n / 2, n / 2
	}

	var (
		preferedLo                 uint = uint(0)
		preferedLoNbOfStaticLookup uint = uint(0)
	)

	// Second: Try with only one lookup:
	for lo := MAX_BITWIDTH_POLYNOMIAL_RANGE_CHECK; lo >= 1; lo-- {
		if bitwidths.Visited(lo) && bitwidths.Visited(n-lo) {
			if preferedLo == 0 {
				// no match already found, select this one, we might find a better one later
				preferedLo = lo
				if n-lo <= bitwidths.MaxStaticWidth() {
					preferedLoNbOfStaticLookup = 1
				}
			} else {
				// We already have a previous match
				if (n-lo <= bitwidths.MaxStaticWidth()) || (preferedLoNbOfStaticLookup == 0) {
					// we found a better match, either:
					// - static table + smaller polynomial range-check
					// - previous match was recursive call, and this match is recursive or static call
					// + smaller polynomial range-check
					preferedLo = lo
					if n-lo <= bitwidths.MaxStaticWidth() {
						preferedLoNbOfStaticLookup = 1
					}
				}
			}
		}
	}

	if preferedLo != 0 {
		return preferedLo, n - preferedLo
	}

	// Third: tries to reuse an existing pair of required widths (n1, n2) with
	// n1 + n2 == n. We try to maximise lookups into static tables.
	// The smallest such preferedLo is chosen for determinism.

	for lo := MAX_BITWIDTH_POLYNOMIAL_RANGE_CHECK + 1; lo+lo <= n; lo++ {
		if bitwidths.Visited(lo) && bitwidths.Visited(n-lo) {
			if preferedLo == 0 {
				// no match already found, select this one, we might find a better one later
				preferedLo = lo
				if lo <= bitwidths.MaxStaticWidth() {
					preferedLoNbOfStaticLookup++
				}

				if n-lo <= bitwidths.MaxStaticWidth() {
					preferedLoNbOfStaticLookup++
				}
			} else {
				// already found a match, we try to find a better one: we prefer the one with the most static lookups
				var nbOfStaticLookup uint = 0
				if lo <= bitwidths.MaxStaticWidth() {
					nbOfStaticLookup++
				}

				if n-lo <= bitwidths.MaxStaticWidth() {
					nbOfStaticLookup++
				}

				if nbOfStaticLookup > preferedLoNbOfStaticLookup {
					preferedLo = lo
					preferedLoNbOfStaticLookup = nbOfStaticLookup
				}
			}
		}
		// if preferedLoNbOfStaticLookup == 2, we found the best possible match, we can stop searching
		if preferedLoNbOfStaticLookup == 2 {
			break
		}
	}

	if preferedLo != 0 {
		return preferedLo, n - preferedLo
	}

	// Lastly, if no decomposition with already existing module is found, it peels off the highest power of two below n,
	// leaving the (smaller) remainder as the low half.
	hi = highestPowerOfTwoBelow(n)
	lo = n - hi
	//
	return lo, hi
}

// highestPowerOfTwoBelow returns the largest power of two strictly less than n
// (assuming n > 1).
func highestPowerOfTwoBelow(n uint) uint {
	var p uint = 1
	//
	for p*2 < n {
		p *= 2
	}
	//
	return p
}

// newStaticRangeTable constructs a static table enumerating every valid value
// 0 .. 2^width - 1.  The table has an index (address) column and a value (data)
// column; the value column is the lookup recipient.
// TODO: some mini perf, see https://github.com/LFDT-Lineth/zkc/issues/1907
func newStaticRangeTable[W Word[W]](name string, width uint) descriptor.Module[W] {
	var (
		padding W
		// Number of valid values representable in this width.
		rows     = 1 << width
		contents = make([]W, rows)
		regs     = []Register[W]{
			descriptor.NewOutputRegister(RANGE_VALUE_NAME, util.Some(width), padding),
		}
	)
	// Enumerate 0 .. 2^width - 1.
	for i := range contents {
		var w W

		contents[i] = w.SetUint64(uint64(i))
	}
	//
	return descriptor.NewMemory(name, descriptor.PRIVATE_STATIC_MEMORY, regs, contents)
}

// rangeModuleName returns the canonical module name for the range module of a
// given width.
func rangeModuleName(w uint) string {
	return fmt.Sprintf("%s%d", RANGE_MODULE_PREFIX, w)
}

// BitwidthSet is a worklist data structure used to assist with decomposing
// bitwidths.
type BitwidthSet struct {
	stack.Worklist
	maxStaticWidth uint
}

// NewBitwidthSet constructs the initial set of bitwidths.
func NewBitwidthSet(maxStaticWidth uint) *BitwidthSet {
	var worklist stack.Worklist
	// We don't construct a module for range_uW when W is at most
	// MAX_BITWIDTH_POLYNOMIAL_RANGE_CHECK, since a register r of such width is
	// instead range-checked by the vanishing constraint
	// Product_{i=0}^{2^W - 1} (r - i) == 0. So these widths are always
	// considered "seen" and never queued for processing.
	for w := range MAX_BITWIDTH_POLYNOMIAL_RANGE_CHECK + 1 {
		worklist.Mark(w)
	}
	//
	return &BitwidthSet{worklist, maxStaticWidth}
}

// MaxStaticWidth returns the maximum permitted width for a static range check.
func (p *BitwidthSet) MaxStaticWidth() uint {
	return p.maxStaticWidth
}

// AddWidth adds a given bitwidth to this worklist
func (p *BitwidthSet) AddWidth(width uint) {
	p.Push(width)
}

// AddChecked adds the bitwidth of all checked registers to this worklist
func (p *BitwidthSet) AddChecked[W word.Word[W]](registers ...descriptor.Register[W]) {
	for _, reg := range registers {
		if reg.IsRangeChecked() {
			// NOTE: a native registers cannot be range checked, hence Unwrap()
			// here is safe.
			p.Push(reg.Bitwidth().Unwrap())
		}
	}
}

// AddCasts adds the bitwidth of every CheckCast occurring in the given vectors
// to this worklist.
func (p *BitwidthSet) AddCasts[W word.Word[W]](vectors ...BytecodeVector[W]) {
	for _, vec := range vectors {
		for _, code := range vec.Bytecodes {
			if cast, ok := code.(*bytecode.CheckCast[W]); ok {
				p.Push(uint(cast.Bitwidth))
			}
		}
	}
}

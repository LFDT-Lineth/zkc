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
package zkc

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/LFDT-Lineth/zkc/pkg/ir/air"
	"github.com/LFDT-Lineth/zkc/pkg/ir/term"
	"github.com/LFDT-Lineth/zkc/pkg/schema"
	"github.com/LFDT-Lineth/zkc/pkg/util/field"
	"github.com/LFDT-Lineth/zkc/pkg/util/termio"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/constraints"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm"
	xterm "golang.org/x/term"
)

// dnKey identifies one cell of the joint distribution of vanishing constraint
// degrees and the number of distinct cells they read.
type dnKey struct {
	degree, cells uint
}

// moduleStats captures the summary information gathered for a single module of
// the generated AIR schema.  Which fields are populated depends on the module
// kind: static modules report only their cell count; native modules report only
// their register count; all other modules report the full breakdown.
type moduleStats struct {
	name string
	// typ is the display module type: "function", "native", one of "RAM"/"ROM"/"WOM"
	// for memories, or "static".
	typ string
	// cells is the number of cells in a static reference table (rows ×
	// registers).  Only meaningful for static modules.
	cells uint
	// preSplit maps each register bitwidth (as declared in the bytecode program,
	// before register splitting) to the number of registers of that width.
	preSplit map[uint]uint
	// preNative is the number of native (field) registers, which have no
	// bitwidth and so are not counted in any preSplit width bucket.
	preNative uint
	// postRegs is the number of registers after splitting (i.e. in the AIR
	// schema).  For native modules this is the reported register count.
	postRegs uint
	// pcMax is the maximum program-counter value for a (non-native) function,
	// i.e. the number of bytecode lines (indices plus the halt value).  Zero for
	// modules without a program counter.
	pcMax uint
	// dn is a histogram of (degree, cells) pairs over the module's vanishing
	// constraints, i.e. the joint distribution behind the complexity measure.
	// The per-degree histogram used by the main table is its margin (see
	// degreeHistogram).
	dn map[dnKey]uint
	// lookups is the number of lookup constraints.
	lookups uint
	// lookupTargets counts the lookup constraints (whose source is this module)
	// by target module.  Only lookups into the same target module can be packed
	// into a single prover column.
	lookupTargets map[schema.ModuleId]uint
	// buses is the number of bus constraints.
	buses uint
	// complexity is a cost measure: each constraint weighted by the square of
	// its degree times the number of distinct columns it reads
	// (Σ nCols · degree²).
	complexity uint
}

// proverLookupColumns returns the number of prover columns needed for this
// module's lookups, given that up to packedLookups lookups into the same target
// module can be packed into a single column.
func (m moduleStats) proverLookupColumns(packedLookups uint) uint {
	var n uint
	//
	for _, count := range m.lookupTargets {
		n += (count + packedLookups - 1) / packedLookups
	}
	//
	return n
}

// isStatic reports whether this is a static reference table.
func (m moduleStats) isStatic() bool { return m.typ == "static" }

// isNative reports whether this is a native circuit.
func (m moduleStats) isNative() bool { return m.typ == "native" }

// isRegular reports whether this is a regular module (a function or memory),
// i.e. neither static nor native.  Regular modules report the full breakdown.
func (m moduleStats) isRegular() bool { return !m.isStatic() && !m.isNative() }

// bucket groups a range of keys (register widths or constraint degrees) into a
// single column of the stats table.  The range is inclusive.
type bucket struct {
	label  string
	lo, hi uint
}

// registerBuckets defines the (fixed) width buckets used for the pre-split
// register columns.  The first bucket's lo of 0 folds the trivial 0-bit
// (constant) registers into "u1".
var registerBuckets = []bucket{
	{"u1", 0, 1},
	{"u2-u16", 2, 16},
	{"u17-u32", 17, 32},
	{"u33-u64", 33, 64},
	{"u65+", 65, ^uint(0)},
}

// degreeBuckets defines the (fixed) degree buckets used for the constraint
// columns; degrees of 8 or more are aggregated into "d8+".
var degreeBuckets = []bucket{
	{"d1", 0, 1},
	{"d2", 2, 2},
	{"d3", 3, 3},
	{"d4", 4, 4},
	{"d5", 5, 5},
	{"d6", 6, 6},
	{"d7", 7, 7},
	{"d8+", 8, ^uint(0)},
}

// closeFinalBucket returns a copy of the given buckets in which the final,
// open-ended bucket's label is closed off with the actual maximum key present
// (e.g. "u65-u80" or "d8-d12").  When nothing reaches the final bucket its
// original ("+") label is kept.
func closeFinalBucket(buckets []bucket, prefix string, maxKey uint) []bucket {
	out := append([]bucket(nil), buckets...)
	last := &out[len(out)-1]
	//
	if maxKey >= last.lo {
		last.label = fmt.Sprintf("%s%d-%s%d", prefix, last.lo, prefix, maxKey)
	}
	//
	return out
}

// maxKey returns the largest key found across the histograms selected by sel
// over all modules (0 if none).
func maxKey(stats []moduleStats, sel func(moduleStats) map[uint]uint) uint {
	var m uint
	//
	for _, s := range stats {
		for k := range sel(s) {
			m = max(m, k)
		}
	}
	//
	return m
}

// degreeHistogram collapses the joint (degree, cells) distribution onto degrees
// alone, giving the number of vanishing constraints of each degree.
func (m moduleStats) degreeHistogram() map[uint]uint {
	hist := make(map[uint]uint, len(m.dn))
	//
	for k, c := range m.dn {
		hist[k.degree] += c
	}
	//
	return hist
}

// bucketCount sums the counts in hist whose key falls within bucket b.
func bucketCount(hist map[uint]uint, b bucket) uint {
	var n uint
	//
	for k, c := range hist {
		if k >= b.lo && k <= b.hi {
			n += c
		}
	}
	//
	return n
}

// stdoutIsTerminal reports whether stdout is a terminal.  The answer cannot
// change during a run, so it is resolved once rather than per formatted cell.
var stdoutIsTerminal = sync.OnceValue(func() bool {
	return xterm.IsTerminal(int(os.Stdout.Fd()))
})

// emphasise renders text in bold, but only when stdout is a terminal: piping
// the table into a file or pager should not litter it with escape codes.  The
// text is emboldened as a whole, so callers must pad it beforehand — padding
// afterwards would count the escape bytes towards the field width.
func emphasise(text string) string {
	if !stdoutIsTerminal() {
		return text
	}
	//
	return termio.BoldAnsiEscape().Build() + text + termio.ResetAnsiEscape().Build()
}

// Column widths of the degree / cell-count matrix: the row label, each degree
// column, and the row-total column.
const (
	dnLabelWidth = 6
	dnCellWidth  = 8
	dnTotalWidth = 10
)

// printDegreeCellMatrix prints the joint distribution of vanishing constraint
// degrees and cell counts across all modules, as two side-by-side tables: one
// column per degree d, one row per cell count n.  The left table gives the
// number of constraints of degree d reading n distinct cells; the right gives
// what share of the total complexity (Σ n·d²) those constraints account for,
// so the two together show where the cost actually sits rather than merely
// where the constraints are.
func printDegreeCellMatrix(stats []moduleStats) {
	var (
		counts  = make(map[dnKey]uint)
		cost    = make(map[dnKey]uint)
		degSeen = make(map[uint]bool)
		nSeen   = make(map[uint]bool)
	)
	//
	for _, m := range stats {
		for k, c := range m.dn {
			counts[k] += c
			degSeen[k.degree] = true
			nSeen[k.cells] = true
		}
	}
	// Each cell's complexity is determined by its count, so derive rather than
	// accumulate it separately.
	for k, c := range counts {
		cost[k] = k.cells * k.degree * k.degree * c
	}
	//
	var (
		degs  = slices.Sorted(maps.Keys(degSeen))
		cells = slices.Sorted(maps.Keys(nSeen))
		left  = renderDegreeCellTable("constraint count", degs, cells, counts, false)
		right = renderDegreeCellTable("share of total complexity (%)", degs, cells, cost, true)
	)
	//
	fmt.Println()
	fmt.Println("Vanishing constraints by degree (d) and distinct cells read (n):")
	//
	for i := range left {
		fmt.Printf("%s    %s\n", left[i], right[i])
	}
}

// renderDegreeCellTable lays out one (degree, cell count) table as a slice of
// lines.  Entries are taken from weights; when share is set each is reported as
// a percentage of the table's grand total rather than as a raw count.  Both
// tables share a layout so they line up when printed side by side.
func renderDegreeCellTable(title string, degs, cells []uint, weights map[dnKey]uint,
	share bool) []string {
	//
	var (
		lines    []string
		colTotal = make(map[uint]uint)
		grand    uint
		width    = dnLabelWidth + 2 + dnCellWidth*len(degs) + dnTotalWidth
	)
	// Grand total first, since the shares are relative to it.
	for _, w := range weights {
		grand += w
	}
	// Format one entry to the given width.  An absent (d,n) pair is left blank
	// so the shape of the distribution stands out.  In the share table, body
	// cells below one percent are elided too, and those at five percent or more
	// are emboldened; totals always show their value.  Padding happens before
	// emboldening, since escape bytes would otherwise count towards the width.
	entry := func(w uint, cellWidth int, elide bool) string {
		if w == 0 {
			return fmt.Sprintf("%*s", cellWidth, "")
		} else if !share {
			return fmt.Sprintf("%*d", cellWidth, w)
		}
		//
		pct := 100.0 * float64(w) / float64(max(grand, 1))
		//
		switch {
		case elide && pct < 1.0:
			return fmt.Sprintf("%*s", cellWidth, "_")
		case pct >= 5.0:
			return emphasise(fmt.Sprintf("%*.2f", cellWidth, pct))
		default:
			return fmt.Sprintf("%*.2f", cellWidth, pct)
		}
	}
	// A row of the table: a label, one entry per degree, and the row total.
	row := func(label string, cell func(d uint) uint, elide bool) string {
		var (
			line  = fmt.Sprintf("%*s |", dnLabelWidth, label)
			total uint
		)
		//
		for _, d := range degs {
			w := cell(d)
			total += w
			line += entry(w, dnCellWidth, elide)
		}
		//
		return line + entry(total, dnTotalWidth, false)
	}
	//
	header := fmt.Sprintf("%*s |", dnLabelWidth, "n\\d")
	//
	for _, d := range degs {
		header += fmt.Sprintf("%*d", dnCellWidth, d)
	}
	//
	header += fmt.Sprintf("%*s", dnTotalWidth, "total")
	lines = append(lines, fmt.Sprintf("%-*s", width, title), header, strings.Repeat("-", width))
	// One row per cell count, accumulating the column totals as we go.
	for _, n := range cells {
		lines = append(lines, row(fmt.Sprintf("%d", n), func(d uint) uint {
			w := weights[dnKey{d, n}]
			colTotal[d] += w
			//
			return w
		}, true))
	}
	// The totals row is just a row whose cells are the column totals.
	lines = append(lines, strings.Repeat("-", width),
		row("total", func(d uint) uint { return colTotal[d] }, false))
	//
	return lines
}

// PrintCompileStats prints summary statistics about the modules of a generated
// AIR schema, one row per module.  When matrix is set (-v), the degree / cell
// count distribution behind the complexity column is reported as well.  Register
// widths are gathered from preSplitIR, module types and program counters from
// tracingIR, and constraint degrees from the AIR schema.  The order argument determines how the
// modules are ordered (see orderModules), whilst packedLookups is the number of
// lookups the prover packs into a single column.
func PrintCompileStats[F field.Element[F], W vm.Word[W]](air schema.Schema[F], preSplitIR vm.Program[vm.Uint],
	tracingIR vm.Program[W], order string, packedLookups uint, matrix bool) {
	var (
		// Pre-split register histograms, keyed by module name.
		preSplit = indexBytecodeModules(preSplitIR)
		actual   = indexBytecodeModules(tracingIR)
		stats    []moduleStats
	)
	// Gather per-module statistics from the AIR schema.
	for iter := air.Modules(); iter.HasNext(); {
		stats = append(stats, summariseAirModule(iter.Next(), preSplit, actual))
	}
	//
	orderModules(stats, order)
	printAirModuleStats(stats, packedLookups)
	// The joint (degree, nCells) distribution behind the complexity column.
	if matrix {
		printDegreeCellMatrix(stats)
	}
}

// ValidStatsOrder reports whether order is a recognised --stats ordering key.
func ValidStatsOrder(order string) bool {
	switch order {
	case "name", "total", "complexity", "lookups":
		return true
	default:
		return false
	}
}

// orderModules reorders stats in place.  Modules are grouped primarily by type,
// in the order function, native, RAM, ROM, WOM, static.  Within each group they
// are ordered by the given key (name|total|complexity|lookups); static tables,
// for which those keys are not meaningful, are always ordered by cell count
// (largest first).
func orderModules(stats []moduleStats, order string) {
	sort.SliceStable(stats, func(i, j int) bool {
		a, b := stats[i], stats[j]
		// Primary: group by type.
		if ra, rb := typeRank(a.typ), typeRank(b.typ); ra != rb {
			return ra < rb
		}
		// Secondary: order within the group.
		if a.typ == "static" {
			return a.cells > b.cells
		}
		//
		return lessByOrder(a, b, order)
	})
}

// typeRank gives the ordering position of each module type: functions first,
// then native modules, then memories (RAM, ROM, WOM), then static tables, and
// finally mailboxes last.
func typeRank(typ string) int {
	switch typ {
	case "function":
		return 0
	case "native":
		return 1
	case "RAM":
		return 2
	case "ROM":
		return 3
	case "WOM":
		return 4
	case "static":
		return 5
	case "mailbox":
		return 6
	default:
		return 7
	}
}

// lessByOrder reports whether module a should sort before module b under the
// given ordering key.  Numeric keys sort largest first; unknown keys fall back
// to "total".
func lessByOrder(a, b moduleStats, order string) bool {
	switch order {
	case "name":
		return a.name < b.name
	case "complexity":
		return a.complexity > b.complexity
	case "lookups":
		return a.lookups > b.lookups
	default: // "total"
		return a.postRegs > b.postRegs
	}
}

// bytecodeModuleInfo captures the module metadata and register breakdown for a
// single module of a bytecode program.
type bytecodeModuleInfo struct {
	// typ is the module type: "function", "memory", "native" or "static".
	typ string
	// widths maps register bitwidth to the number of registers of that width.
	widths map[uint]uint
	// native is the number of native (field) registers, which have no bitwidth.
	native uint
	// pcMax is the maximum program-counter value for a (non-native) function.
	pcMax uint
}

// indexBytecodeModules builds, for each module in the bytecode program, its type
// and a histogram mapping register bitwidth to the number of registers of that
// width, plus a separate count of native (bitwidth-less) registers.
func indexBytecodeModules[W vm.Word[W]](ir vm.Program[W]) map[string]bytecodeModuleInfo {
	var info = make(map[string]bytecodeModuleInfo)
	//
	for _, m := range ir.Modules() {
		var entry = bytecodeModuleInfo{typ: moduleType(m), widths: make(map[uint]uint)}
		// The maximum program-counter value is the number of bytecode lines (line
		// indices plus the one-past-the-end halt value).  Only non-native
		// functions carry a program counter.
		fn, isFn := m.(*vm.Function[W])
		native := isFn && fn.IsNative()
		//
		if isFn && !native {
			entry.pcMax = uint(len(fn.Vectors()))
		}
		//
		for _, r := range m.Registers() {
			// A native function is backed by a native circuit, so only its
			// interface (input / output registers) is visible.
			if native && !r.IsInputOutput() {
				continue
			} else if bw := r.Bitwidth(); bw.HasValue() {
				entry.widths[bw.Unwrap()]++
			} else {
				entry.native++
			}
		}
		//
		info[m.Name()] = entry
	}
	//
	return info
}

// moduleType classifies a bytecode module: a "function" (possibly "native"), or
// a memory by kind ("static", "ROM" read-only, "WOM" write-once, "RAM"
// read-write).
func moduleType[W vm.Word[W]](m vm.Module[W]) string {
	switch m := m.(type) {
	case *vm.Function[W]:
		if m.IsNative() {
			return "native"
		}
		//
		return "function"
	case *vm.Memory[W]:
		switch {
		case m.IsStatic():
			return "static"
		case m.IsReadOnly():
			return "ROM"
		case m.IsWriteOnly():
			return "WOM"
		default:
			return "RAM"
		}
	default:
		return ""
	}
}

// isGenerated reports whether a module is compiler-generated (rather than
// user-defined).  Generated modules use a "$" name prefix (e.g. "$range_u8").
func isGenerated(name string) bool {
	return strings.HasPrefix(name, "$")
}

// summariseAirModule gathers the summary statistics for a single AIR module.
func summariseAirModule[F field.Element[F]](mod schema.Module[F],
	preSplit, actual map[string]bytecodeModuleInfo) moduleStats {
	//
	var stats = moduleStats{
		name:          mod.Name(),
		preSplit:      make(map[uint]uint),
		dn:            make(map[dnKey]uint),
		lookupTargets: make(map[schema.ModuleId]uint),
		pcMax:         actual[mod.Name()].pcMax,
	}
	//
	switch {
	case mod.IsStatic():
		// Static reference table: report only the number of cells.
		stats.typ = "static"
		stats.cells = uint(len(mod.StaticContents())) * mod.Width()
	case mod.IsNative():
		// Native circuit: report only its interface (input / output registers),
		// both before and after splitting.  Its internal registers and
		// constraints belong to the native circuit, so are not counted (nor are
		// they present in the AIR module).
		info := preSplit[mod.Name()]
		stats.typ = "native"
		stats.preSplit = info.widths
		stats.preNative = info.native
		stats.postRegs = mod.Width()
	default:
		// Regular module (function or memory): report the full breakdown.
		info, ok := actual[mod.Name()]
		stats.postRegs = mod.Width()
		// Generated helpers can differ between the pre-split and tracing programs.
		if ok {
			stats.typ = info.typ
		} else if strings.HasPrefix(mod.Name(), vm.RANGE_MODULE_PREFIX) {
			// Recursive range modules are computed during trace expansion.
			stats.typ = "function"
		} else if strings.HasPrefix(mod.Name(), constraints.MAILBOX_MODULE_PREFIX) {
			stats.typ = "mailbox"
		} else {
			panic(fmt.Sprintf("AIR module %s has no counterpart in the tracing program", mod.Name()))
		}
		// Pre-split register widths are only meaningful (and field-independent)
		// for user-defined modules.  Compiler-generated modules (e.g. the
		// recursive $range_* range modules) have no pre-split form and their
		// register widths depend on the field, so leave those columns blank.
		if !isGenerated(mod.Name()) {
			before := preSplit[mod.Name()]
			stats.preSplit = before.widths
			stats.preNative = before.native
		}
		//
		for iter := mod.Constraints(); iter.HasNext(); {
			switch c := iter.Next().(type) {
			case *air.VanishingConstraint[F]:
				degree := term.ComplexityOfTerm(c.Constraint.Term)
				nCells := numColumns(c)
				stats.dn[dnKey{degree, nCells}]++
				stats.complexity += nCells * degree * degree
			case *air.LookupConstraint[F]:
				stats.lookups++
				stats.lookupTargets[c.Targets[0].Module]++
			case *air.BusConstraint[F]:
				stats.buses++
			}
		}
	}
	//
	return stats
}

// numColumns returns the number of distinct columns read by a vanishing
// constraint, where a shifted access counts as a column of its own:
// - A     · (1 - A) = 0 → 1 cols
// - A[-1] · (1 - A) = 0 → 2 cols
// - A     · (1 - B) = 0 → 2 cols
func numColumns[F field.Element[F]](c *air.VanishingConstraint[F]) uint {
	// Row zero is an arbitrary base: shifts are relative to it, so the number of
	// distinct cells does not depend on the choice.
	return uint(len(*c.Constraint.RequiredCells(0, c.Context)))
}

// statsColumn describes a single column of the statistics table, including its
// two-row header and the per-module data cells.
type statsColumn struct {
	// group is the meta-header label spanning this column and its neighbours
	// (e.g. "Registers (pre splitting)"); empty for standalone columns.
	group string
	// top is the header shown on the first row for a standalone column (e.g.
	// "complexity"); empty for grouped columns.
	top string
	// sub is the header shown on the second row (e.g. "u16"); empty for
	// standalone columns whose label lives on the first row.
	sub string
	// cells holds the rendered contents, one per module row.
	cells []string
	// leftAlign left-justifies the column (used for the module name).
	leftAlign bool
	// maxAgg makes the per-type totals row report the maximum of this column
	// rather than the sum (used for PC_max).
	maxAgg bool
}

// printAirModuleStats renders the gathered per-module statistics as a single
// table with one row per module.  The register and constraint columns are
// grouped under "Registers" and "Constraints" meta-headers spanning their
// sub-columns; the remaining columns carry their label on the first header row.
// The prover column count assumes packedLookups lookups per column.
func printAirModuleStats(stats []moduleStats, packedLookups uint) {
	var cols []*statsColumn
	// Give the open-ended final buckets an upper bound reflecting the largest
	// register width / constraint degree actually present.
	maxWidth := maxKey(stats, func(m moduleStats) map[uint]uint { return m.preSplit })
	maxDegree := maxKey(stats, moduleStats.degreeHistogram)
	regBuckets := closeFinalBucket(registerBuckets, "u", maxWidth)
	degBuckets := closeFinalBucket(degreeBuckets, "d", maxDegree)
	// Module name and type (left-aligned).
	cols = append(cols, dataColumn(stats, "", "", "Module", true,
		func(m moduleStats) string { return m.name }))
	cols = append(cols, dataColumn(stats, "", "", "type", true,
		func(m moduleStats) string { return m.typ }))
	// Maximum program-counter value (functions only); totalled as a max, not sum.
	pcCol := dataColumn(stats, "", "PC_max", "", false,
		func(m moduleStats) string { return count(m.pcMax) })
	pcCol.maxAgg = true
	cols = append(cols, pcCol)
	// Registers (pre-splitting), bucketed by width, then native registers.
	for _, b := range regBuckets {
		b := b
		cols = append(cols, registerColumn(stats, "Registers (pre splitting)", b.label,
			func(m moduleStats) uint { return bucketCount(m.preSplit, b) }))
	}
	//
	cols = append(cols, registerColumn(stats, "Registers (pre splitting)", "native",
		func(m moduleStats) uint { return m.preNative }))
	// Total registers post-splitting, i.e. the number of limbs (regular and
	// native modules).
	cols = append(cols, dataColumn(stats, "", "Post", "Split", false,
		func(m moduleStats) string {
			if !m.isStatic() {
				return count(m.postRegs)
			}
			//
			return ""
		}))
	// Total columns as actually seen by the prover, i.e. the post-split column
	// count plus an extra column for every packedLookups lookup constraints
	// into the same target module.
	// TODO: add the bus columns as well
	// TODO: add the permutation argument columns
	cols = append(cols, dataColumn(stats, "", "Total", "Prover¹", false,
		func(m moduleStats) string {
			if !m.isStatic() {
				return count(m.postRegs + m.proverLookupColumns(packedLookups))
			}
			//
			return ""
		}))
	// Vanishing constraints bucketed by degree.  Note this is specifically the
	// vanishing-constraint breakdown; other AIR constraint kinds (range,
	// permutation, ...) are not counted here (lookups have their own column).
	for _, b := range degBuckets {
		b := b
		cols = append(cols, regularColumn(stats, "Vanishing constraints (by degree)", b.label,
			func(m moduleStats) uint { return bucketCount(m.degreeHistogram(), b) }))
	}
	// Lookups, complexity (regular modules only).
	cols = append(cols, dataColumn(stats, "", "lookups", "", false,
		func(m moduleStats) string {
			if m.isRegular() {
				return count(m.lookups)
			}
			//
			return ""
		}))
	// Buses (only shown once bus constraints exist).
	if slices.ContainsFunc(stats, func(m moduleStats) bool { return m.buses > 0 }) {
		cols = append(cols, dataColumn(stats, "", "buses", "", false,
			func(m moduleStats) string {
				if m.isRegular() {
					return count(m.buses)
				}
				//
				return ""
			}))
	}
	//
	cols = append(cols, dataColumn(stats, "", "complexity", "(= sum n.d^2)", false,
		func(m moduleStats) string {
			if m.isRegular() {
				return count(m.complexity)
			}
			//
			return ""
		}))
	// Cells (static modules only).
	cols = append(cols, dataColumn(stats, "", "cells", "(static tables)", false,
		func(m moduleStats) string {
			if m.isStatic() {
				return count(m.cells)
			}
			//
			return ""
		}))
	//
	renderStatsTable(cols, stats)
	fmt.Printf("¹: Number of split columns + 1 column every %d lookups into the same target module\n", packedLookups)
}

// regularColumn builds a grouped data column whose cells hold a (possibly zero)
// count derived from each module, blank for static/native modules.
func regularColumn(stats []moduleStats, group, sub string, get func(moduleStats) uint) *statsColumn {
	return dataColumn(stats, group, "", sub, false, func(m moduleStats) string {
		if !m.isRegular() {
			return ""
		}
		//
		return count(get(m))
	})
}

// registerColumn builds a register-count column, which is blank for static
// tables only: native modules report the registers of their interface.
func registerColumn(stats []moduleStats, group, sub string, get func(moduleStats) uint) *statsColumn {
	return dataColumn(stats, group, "", sub, false, func(m moduleStats) string {
		if m.isStatic() {
			return ""
		}
		//
		return count(get(m))
	})
}

// dataColumn builds a column, rendering each module's cell via get.
func dataColumn(stats []moduleStats, group, top, sub string, leftAlign bool,
	get func(moduleStats) string) *statsColumn {
	//
	var col = statsColumn{group: group, top: top, sub: sub, leftAlign: leftAlign}
	//
	for _, m := range stats {
		col.cells = append(col.cells, get(m))
	}
	//
	return &col
}

// renderStatsTable renders the assembled columns using a termio table: a
// meta-header row (with grouped labels spanning their sub-columns), a sub-header
// row, one totals row per module type, then one row per module, all delimited by
// horizontal rules.
func renderStatsTable(cols []*statsColumn, stats []moduleStats) {
	var (
		totals = typeTotals(cols, stats)
		ncols  = uint(len(cols))
		nrows  = uint(2 + len(totals) + len(stats))
		tbl    = termio.NewFormattedTable(ncols, nrows)
	)
	// Column alignment.
	for i, c := range cols {
		if c.leftAlign {
			tbl.SetLeftAlign(uint(i))
		}
	}
	// Sub-header row (row 1).
	for i, c := range cols {
		tbl.Set(uint(i), 1, termio.NewText(c.sub))
	}
	// Data region: per-type totals rows, then one row per module.
	row := uint(2)
	//
	for _, totalRow := range totals {
		for i := range cols {
			tbl.Set(uint(i), row, termio.NewText(totalRow[i]))
		}
		//
		row++
	}
	//
	for r := range stats {
		for i, c := range cols {
			tbl.Set(uint(i), row, termio.NewText(c.cells[r]))
		}
		//
		row++
	}
	// Meta-header row (row 0), set last so column widths are already known: group
	// labels span their members; standalone labels sit in their own column.
	for i := 0; i < len(cols); {
		if group := cols[i].group; group != "" {
			j := i
			for j < len(cols) && cols[j].group == group {
				j++
			}
			//
			tbl.SetSpan(uint(i), 0, uint(j-i), termio.NewText(group))
			i = j
		} else {
			tbl.Set(uint(i), 0, termio.NewText(cols[i].top))
			i++
		}
	}
	// Rules: top, after the header rows, after the totals, and at the bottom.
	tbl.SetRule(0)
	tbl.SetRule(2)
	tbl.SetRule(2 + uint(len(totals)))
	tbl.SetRule(nrows)
	//
	tbl.Print(AnsiEscapes)
}

// typeTotals computes one totals row per module type present, in type order,
// aggregating the numeric cells of each column over the modules of that type.
// Columns are summed, except those flagged maxAgg (e.g. PC_max) which report the
// maximum.  Each row is labelled "Total" in the module column and carries the
// type in the type column.
func typeTotals(cols []*statsColumn, stats []moduleStats) [][]string {
	var (
		order = []string{"function", "native", "RAM", "ROM", "WOM", "static", "mailbox"}
		rows  [][]string
	)
	//
	for _, typ := range order {
		// Skip types with no modules.
		if !containsType(stats, typ) {
			continue
		}
		//
		var typeCount uint

		for _, m := range stats {
			if m.typ == typ {
				typeCount++
			}
		}
		//
		row := make([]string, len(cols))
		row[0] = fmt.Sprintf("Total: %d", typeCount)
		row[1] = typ
		// Aggregate each remaining column over the modules of this type.
		for i := 2; i < len(cols); i++ {
			var agg uint
			//
			for r, m := range stats {
				if m.typ != typ {
					continue
				}
				//
				if n, err := strconv.Atoi(cols[i].cells[r]); err == nil {
					if cols[i].maxAgg {
						agg = max(agg, uint(n))
					} else {
						agg += uint(n)
					}
				}
			}
			//
			row[i] = count(agg)
		}
		//
		rows = append(rows, row)
	}
	//
	return rows
}

// containsType reports whether any module in stats has the given type.
func containsType(stats []moduleStats, typ string) bool {
	for _, m := range stats {
		if m.typ == typ {
			return true
		}
	}
	//
	return false
}

// count renders a count as text, showing an empty cell for a zero count so that
// the populated numbers stand out.
func count(n uint) string {
	if n == 0 {
		return ""
	}
	//
	return fmt.Sprintf("%d", n)
}

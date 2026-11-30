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

	"github.com/LFDT-Lineth/zkc/pkg/ir/mir"
	"github.com/LFDT-Lineth/zkc/pkg/schema"
	"github.com/LFDT-Lineth/zkc/pkg/schema/constraint/vanishing"
	"github.com/LFDT-Lineth/zkc/pkg/schema/register"
	"github.com/LFDT-Lineth/zkc/pkg/trace"
	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/array"
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/hash"
	"github.com/LFDT-Lineth/zkc/pkg/util/field"
	"github.com/LFDT-Lineth/zkc/pkg/util/source/sexp"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/constraints/mirc"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm"
)

// Names of the registers holding the two halves of a value in a recursive
// range module.
const (
	rangeLoName = "lo"
	rangeHiName = "hi"
)

// Registers of a recursive range module, in declaration order.
var (
	rangeValueId = register.NewId(0)
	rangeLoId    = register.NewId(1)
	rangeHiId    = register.NewId(2)
)

// rangeModule is the recursive range module "$range_uN" proving that values fit
// within a width N which is too wide for a static range table.  Each row holds
// a value along with its low and high halves, and is constrained such that
// value = lo + 2^k * hi (where k is the width of the low half).  The halves are
// range-proved in turn: against a static table when narrow enough, or against
// the recursive range module of their own width otherwise.  Hence, every value
// held in this module fits within N bits, and a column is range-proved by a
// lookup into the value column.
//
// Unlike the other modules of a schema, a recursive range module has no
// counterpart in the program and is not traced.  Instead, its rows are computed
// during trace expansion from the columns looked up in it (see
// rangeDecomposition).  It is nevertheless padded as any other module is, per
// the padding strategy in use.  This happens once it has been filled (see
// vm.TraceBuilder).  A padding row holds zero in every column, which is a valid
// decomposition provided zero is in range for both halves (see
// rangeDecomposition).
type rangeModule[F field.Element[F]] struct {
	id            schema.ModuleId
	table         *schema.Table[F]
	decomposition *rangeDecomposition[F]
}

// rangeModules manages the recursive range modules of a schema.  A module is
// constructed the first time a column of its width is range-proved, hence only
// those which are actually looked up exist.  They are identified consecutively
// (in order of construction), following on from the modules of the program.
type rangeModules[F field.Element[F]] struct {
	// splits determines how each width is destructured into two halves.
	splits map[uint]vm.RangeSplit
	// base is the identifier of the first recursive range module.
	base schema.ModuleId
	// modules constructed thus far, in order of their identifiers.
	modules []*rangeModule[F]
	// index of modules by width.
	widths map[uint]*rangeModule[F]
}

func newRangeModules[W vm.Word[W], F field.Element[F]](program vm.Program[W]) *rangeModules[F] {
	return &rangeModules[F]{
		splits: vm.RangeSplits(program),
		base:   uint(len(program.Modules())),
		widths: make(map[uint]*rangeModule[F]),
	}
}

// Tables returns the recursive range modules in order of their identifiers.
func (p *rangeModules[F]) Tables() []mir.Module[F] {
	var tables = make([]mir.Module[F], len(p.modules))
	//
	for i, m := range p.modules {
		tables[i] = m.table
	}
	//
	return tables
}

// rangeModule returns the recursive range module for a given width,
// constructing it (and, as necessary, those of its halves) on first use.
func (p *constraintTranslator[W, F]) rangeModule(width uint) *rangeModule[F] {
	var ranges = p.rangeModules
	//
	if m, ok := ranges.widths[width]; ok {
		return m
	}
	//
	split, ok := ranges.splits[width]
	// Sanity check this width was anticipated by AddRangeChecks.  Otherwise,
	// the static tables needed to range-prove its halves may not exist.
	util.Assert(ok, "missing range decomposition for width %d", width)
	//
	var (
		table   *schema.Table[F]
		padding F
		id      = ranges.base + uint(len(ranges.modules))
		value   = mirc.Variable[F](rangeValueId, width, 0)
		lo      = mirc.Variable[F](rangeLoId, split.Lo, 0)
		hi      = mirc.Variable[F](rangeHiId, split.Hi, 0)
		shift   = mirc.BigNumber[F](new(big.Int).Lsh(big.NewInt(1), split.Lo))
		// Computes the rows of this module from the columns looked up in it.
		decomposition = &rangeDecomposition[F]{
			loWidth: split.Lo,
			hiWidth: split.Hi,
			targets: []register.Ref{
				register.NewRef(id, rangeValueId), register.NewRef(id, rangeLoId), register.NewRef(id, rangeHiId)},
		}
		module = &rangeModule[F]{id, nil, decomposition}
	)
	// Neither an output, nor native, nor static.  As for the static range
	// tables, this is not flagged as synthetic: generated modules are
	// identified by the "$" prefix of their name instead.
	table = table.Init(fmt.Sprintf("%s%d", vm.RANGE_MODULE_PREFIX, width), false, false, false, false, false)
	table.AddRegisters(
		register.NewComputed(vm.RANGE_VALUE_NAME, width, padding),
		register.NewComputed(rangeLoName, split.Lo, padding),
		register.NewComputed(rangeHiName, split.Hi, padding),
	)
	// value = lo + 2^k * hi.  This cannot overflow the field, since a register
	// is never wider than the field's bandwidth.
	table.AddConstraints(vanishing.NewConstraint("decomposition", id, util.None[int](),
		value.Equals(lo.Add(hi.Multiply(shift))).AsLogical()))
	table.AddAssignments(decomposition)
	//
	module.table = table
	// Record this module before range-proving its halves, as that may
	// construct further modules.
	ranges.modules = append(ranges.modules, module)
	ranges.widths[width] = module
	// Range-prove the halves.  The value itself needs no range proof, since
	// that follows from the decomposition.
	p.addRangeProof(table, id, rangeLoId, split.Lo)
	p.addRangeProof(table, id, rangeHiId, split.Hi)
	//
	return module
}

// ============================================================================
// Range Decomposition Assignment
// ============================================================================

// rangeSource identifies a column whose values are looked up in a recursive
// range module, optionally restricted to those rows where a selector is on.
type rangeSource struct {
	column   register.Ref
	selector util.Option[register.Id]
}

// rangeDecomposition computes the rows of a recursive range module from the
// columns looked up in it.  Specifically, it produces one row for each distinct
// value held in a source column (on a row where the selector, if any, is on),
// consisting of that value along with its low and high halves.
//
// Values which do not fit within the width of the module are skipped.  Such a
// value has no valid decomposition, hence leaving it out ensures the lookup of
// the offending column fails.  This is how, for example, a failing cast is
// rejected.
//
// Zero is always included, whether or not a source column holds it.  This is
// because a recursive range module is padded after it is filled, and the
// halves of its padding rows (which are zero) are looked up in the range
// modules of the halves.  Those modules may have been filled already by then
// and, hence, must hold zero regardless.
type rangeDecomposition[F field.Element[F]] struct {
	// Widths of the low and high halves.
	loWidth, hiWidth uint
	// Source columns being decomposed.
	sources []rangeSource
	// Target registers, being the value followed by its low and high halves.
	targets []register.Ref
}

// AddSource adds a column whose values must be present in the range module.
func (p *rangeDecomposition[F]) AddSource(column register.Ref, selector util.Option[register.Id]) {
	p.sources = append(p.sources, rangeSource{column, selector})
}

// Compute implementation for the schema.Assignment interface.
func (p *rangeDecomposition[F]) Compute(tr trace.Shard[F], _ schema.Schema[F]) ([]array.Array[F], error) {
	var (
		rows = newRangeRows[F](p.loWidth, p.hiWidth)
		zero F
	)
	// Zero is always included (see above).
	rows.add(zero)
	//
	for _, src := range p.sources {
		var (
			mod      = tr.Module(src.column.Module())
			column   = mod.Column(src.column.Register().Unwrap())
			selector array.Array[F]
		)
		//
		if src.selector.HasValue() {
			selector = mod.Column(src.selector.Unwrap().Unwrap())
		}
		//
		for i := range column.Len() {
			if selector == nil || !selector.Get(i).IsZero() {
				rows.add(column.Get(i))
			}
		}
	}
	//
	return rows.build(), nil
}

// Bounds implementation for the schema.Assignment interface.
func (p *rangeDecomposition[F]) Bounds(_ schema.ModuleId) util.Bounds {
	return util.EMPTY_BOUND
}

// Validate implementation for the schema.Assignment interface.
func (p *rangeDecomposition[F]) Validate(_ schema.Schema[F]) {
}

// RegistersExpanded implementation for the schema.Assignment interface.
func (p *rangeDecomposition[F]) RegistersExpanded() []register.Ref {
	return nil
}

// RegistersRead implementation for the schema.Assignment interface.  This
// includes the selectors, which may themselves be computed.
func (p *rangeDecomposition[F]) RegistersRead() []register.Ref {
	var refs []register.Ref
	//
	for _, src := range p.sources {
		refs = append(refs, src.column)
		//
		if src.selector.HasValue() {
			refs = append(refs, register.NewRef(src.column.Module(), src.selector.Unwrap()))
		}
	}
	//
	return refs
}

// RegistersWritten implementation for the schema.Assignment interface.
func (p *rangeDecomposition[F]) RegistersWritten() []register.Ref {
	return p.targets
}

// Lisp implementation for the schema.Assignment interface.
func (p *rangeDecomposition[F]) Lisp(sc schema.Schema[F]) sexp.SExp {
	var (
		targets = sexp.EmptyList()
		sources = sexp.EmptyList()
		name    = func(ref register.Ref) sexp.SExp {
			var mod = sc.Module(ref.Module())
			return sexp.NewSymbol(mod.Register(ref.Register()).QualifiedName(mod))
		}
	)
	//
	for _, ref := range p.targets {
		targets.Append(name(ref))
	}
	//
	for _, src := range p.sources {
		if src.selector.HasValue() {
			var selector = register.NewRef(src.column.Module(), src.selector.Unwrap())
			sources.Append(sexp.NewList([]sexp.SExp{name(selector), name(src.column)}))
		} else {
			sources.Append(name(src.column))
		}
	}
	//
	return sexp.NewList([]sexp.SExp{sexp.NewSymbol("decompose"), targets, sources})
}

// ============================================================================
// Helpers
// ============================================================================

// rangeRows accumulates the rows of a recursive range module: one for each
// distinct value added which fits within the width of the module.
type rangeRows[F field.Element[F]] struct {
	loWidth, width uint
	// The three columns being built.
	values, los, his array.MutArray[F]
	// Values added thus far.  When values fit within 64 bits (the common case)
	// they are tracked as such, which is considerably cheaper.
	small map[uint64]struct{}
	large *hash.Set[F]
}

func newRangeRows[F field.Element[F]](loWidth, hiWidth uint) *rangeRows[F] {
	var (
		width = loWidth + hiWidth
		rows  = &rangeRows[F]{
			loWidth: loWidth,
			width:   width,
			values:  array.Alloc[F](width),
			los:     array.Alloc[F](loWidth),
			his:     array.Alloc[F](hiWidth),
		}
	)
	//
	if width <= 64 {
		rows.small = make(map[uint64]struct{})
	} else {
		rows.large = hash.NewSet[F](1024)
	}
	//
	return rows
}

// add a row for the given value, unless one exists already or the value does
// not fit within the width of the module.
func (p *rangeRows[F]) add(value F) {
	var lo, hi F
	//
	if !value.FitsWithin(p.width) {
		return
	} else if p.small != nil {
		var v = value.Uint64()
		//
		if _, ok := p.small[v]; ok {
			return
		}
		//
		p.small[v] = struct{}{}
		// NOTE: loWidth < width <= 64 here, hence the shifts are well defined.
		lo = field.Uint64[F](v & ((uint64(1) << p.loWidth) - 1))
		hi = field.Uint64[F](v >> p.loWidth)
	} else if p.large.Insert(value) {
		return
	} else {
		lo, hi = splitValue(value, p.loWidth)
	}
	//
	p.values = p.values.Append(value)
	p.los = p.los.Append(lo)
	p.his = p.his.Append(hi)
}

func (p *rangeRows[F]) build() []array.Array[F] {
	return []array.Array[F]{p.values.Build(), p.los.Build(), p.his.Build()}
}

// splitValue destructures a value of arbitrary width into its low half (the
// least significant loWidth bits) and its high half (the remaining bits).
func splitValue[F field.Element[F]](value F, loWidth uint) (lo, hi F) {
	var (
		v    = value.BigInt()
		mask = new(big.Int).Lsh(big.NewInt(1), loWidth)
	)
	//
	mask.Sub(mask, big.NewInt(1))
	//
	return field.BigInt[F](*new(big.Int).And(v, mask)), field.BigInt[F](*new(big.Int).Rsh(v, loWidth))
}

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
	"slices"
	"strings"

	"github.com/LFDT-Lineth/zkc/pkg/ir/mir"
	"github.com/LFDT-Lineth/zkc/pkg/schema"
	"github.com/LFDT-Lineth/zkc/pkg/schema/constraint"
	"github.com/LFDT-Lineth/zkc/pkg/schema/constraint/lookup"
	"github.com/LFDT-Lineth/zkc/pkg/schema/constraint/vanishing"
	"github.com/LFDT-Lineth/zkc/pkg/schema/register"
	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/util/field"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/constraints/mirc"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm"
)

// rangeModulePrefix and rangeValueName mirror the naming used by the VM-side
// range-module generator (pkg/zkc/vm/internal/transform).  That package is
// internal to pkg/zkc/vm and so cannot be imported here, hence the conventions
// are duplicated.
const (
	rangeModulePrefix = "$range_u"
	rangeValueName    = "value"
)

// rangeTable locates the static range-check table for a given register width:
// the id of the module enumerating every value 0 .. 2^n-1, together with the id
// of its "value" column (the lookup recipient).
type rangeTable struct {
	module schema.ModuleId
	value  register.Id
}

// indexRangeTables indexes, by register width, the static range-check tables
// present in the machine.  A static $range_un table fully enumerates the values
// of an n-bit register and is generated for exactly the widths
// n <= maxStaticWidth; wider registers are range-checked by a recursive range
// module (see rangeModule), so only the static tables are collected here.
func indexRangeTables[W vm.Word[W], F field.Element[F]](program vm.Program[W], maxStaticWidth uint,
) map[uint]rangeTable {
	//
	var tables = make(map[uint]rangeTable)
	//
	for id, m := range program.Modules() {
		// Only the fully-enumerated static tables serve as direct lookup targets;
		mem, ok := m.(*vm.Memory[W])
		if !ok || !mem.IsStatic() || !strings.HasPrefix(m.Name(), rangeModulePrefix) {
			continue
		}
		// The "value" column holds the enumerated values and is the lookup target.
		valId := m.HasRegister(rangeValueName)
		if valId.IsEmpty() {
			continue
		}
		// The value column is a word (non-native) register, so it has a bitwidth.
		if w := m.Register(valId.Unwrap()).Bitwidth().Unwrap(); w <= maxStaticWidth {
			tables[w] = rangeTable{schema.ModuleId(id), register.NewId(uint(valId.Unwrap()))}
		}
	}
	//
	return tables
}

// addRangeProofConstraints range-proves every register of the given module,
// i.e. asserts that its value fits within its declared bit width on every row
// (see addRangeProof).  Native (field-element) registers are not range-checked
// at all, and nor are those registers of a function which ReduceRangeChecks has
// determined to be in range by construction.
//
// Zero-width registers (e.g. the shared zero register used to pad lookups
// against wider memories / callees) are constrained to be exactly zero.  This
// is essential for soundness: such registers appear as ordinary columns in
// call and memory lookups, where they stand in for limbs that must be zero.
// Without this constraint, a prover could assign them arbitrary values and
// thereby bypass the implied range check on the narrower side of the lookup.
func (p *constraintTranslator[W, F]) addRangeProofConstraints(mod *schema.Table[F], ctx schema.ModuleId,
	regs ...vm.Register[W]) {
	// TODO: lots of perf possible here, see
	// https://github.com/LFDT-Lineth/zkc/issues/1907
	for i, reg := range mod.Registers() {
		if reg.IsNative() {
			// Native registers are obviously not range-checked.
			continue
		} else if i < len(regs) && !regs[i].IsRangeChecked() {
			// We have len(regs) <= len(mod.Registers()), where the diff is corset-added registers
			// ($ret, IS_PC, etc). We may skip only the first ones, but will always range-checked the later.
			continue
		}
		//
		p.addRangeProof(mod, ctx, register.NewId(uint(i)), reg.Width())
	}
}

// addRangeProof asserts that a given register of a given module fits within a
// given bit width on every row.  Three cases arise:
//
//   - width <= MAX_BITWIDTH_POLYNOMIAL_RANGE_CHECK: a vanishing constraint (see
//     smallRangeCheck).
//   - width <= maxStaticWidth: a lookup into the static $range_un table
//     enumerating every value of that width.
//   - width > maxStaticWidth: a lookup into the recursive $range_un module (see
//     rangeModule).
//
// In both lookups, the source is unfiltered: it ranges over every row, since
// each row holds a value which must be in range (padding rows hold zero).
func (p *constraintTranslator[W, F]) addRangeProof(mod *schema.Table[F], ctx schema.ModuleId,
	regId register.Id, width uint) {
	//
	var handle = fmt.Sprintf("range_u%d_%d", width, regId.Unwrap())
	//
	if width <= vm.MAX_BITWIDTH_POLYNOMIAL_RANGE_CHECK {
		r := mirc.Variable[F](regId, width, 0)
		mod.AddConstraints(vanishing.NewConstraint(handle, ctx, util.None[int](),
			smallRangeCheck(r, width).AsLogical()))
		//
		return
	}
	//
	p.addRangeLookup(mod, handle, constraint.UnfilteredVector(ctx, regId), width)
}

// addRangeLookup emits a lookup asserting that the (single) register of a given
// source vector fits within a given bit width, on those rows the vector
// selects.  The target is the value column of the range module for that width:
// a static table when the width is at most maxStaticWidth, and a recursive
// range module otherwise.  A static table holds every value of its width,
// whereas a recursive range module holds only the values looked up in it.
// Hence, in the latter case, the source is registered with the module so that
// its values are included when the trace is expanded.
func (p *constraintTranslator[W, F]) addRangeLookup(mod *schema.Table[F], handle string,
	source mir.LookupVector, width uint) {
	//
	var target mir.LookupVector
	//
	if width <= p.maxStaticWidth {
		table, ok := p.rangeTables[width]
		// a width <= maxStaticWidth must always have a static table.
		util.Assert(ok, "missing static range table for width %d", width)
		//
		target = constraint.UnfilteredVector(table.module, table.value)
	} else {
		module := p.rangeModule(width)
		module.decomposition.AddSource(register.NewRef(source.Module, source.Registers[0]), source.Selector)
		//
		target = constraint.UnfilteredVector(module.id, rangeValueId)
	}
	//
	mod.AddConstraints(lookup.NewConstraint[F](handle,
		[]mir.LookupVector{target}, []mir.LookupVector{source}))
}

// emitCastCheck lowers a cast "check r:uN" into a range check of r against N
// bits, which applies only on the rows where the cast executes (i.e. those
// where the given source selector is on).  Observe that N is strictly below the
// declared width of r, so the (unconditional) range proof of r does not imply
// this.  Three cases arise:
//
//   - N <= MAX_BITWIDTH_POLYNOMIAL_RANGE_CHECK: the vanishing constraint
//     "sel != 0 ==> poly_N(r) == 0" (see smallRangeCheck).
//   - N <= maxStaticWidth: a lookup of r (filtered by sel) into the static
//     $range_uN table.
//   - N > maxStaticWidth: a lookup of r (filtered by sel) into the recursive
//     $range_uN module (see rangeModule).  Only values fitting within N bits are
//     ever included in that module, hence the lookup fails for a failing cast.
//
// In all cases, r is read on the cast's row, where its column holds the value
// cast.  This is because r is never written at or after the cast on that row:
// where it would be (e.g. by the call in "x = f(x as u8)"), FlattenLookupAccess
// has already replaced it with a snapshot.
func (p *constraintTranslator[W, F]) emitCastCheck(mod *schema.Table[F], ctx schema.ModuleId, pc, cc uint,
	vec vm.BytecodeVector[W], cast *vm.BytecodeCheckCast[W], srcSelector register.Id) {
	var (
		width  = uint(cast.Bitwidth)
		regId  = register.NewId(uint(cast.Target))
		handle = fmt.Sprintf("cast_u%d_%d_%d_%d", width, ctx, pc, cc)
	)
	// Sanity check the column of r holds the value cast (see above).
	util.Assert(!isWrittenFrom(vec, cc, cast.Target),
		"cast target %d written at or after the cast on the same row", cast.Target)
	//
	if width <= vm.MAX_BITWIDTH_POLYNOMIAL_RANGE_CHECK {
		var (
			sel = mirc.Variable[F](srcSelector, 1, 0)
			r   = mirc.Variable[F](regId, mod.Registers()[regId.Unwrap()].Width(), 0)
		)
		//
		mod.AddConstraints(vanishing.NewConstraint(handle, ctx, util.None[int](),
			mirc.If(sel.NotEquals(mirc.Number[F](0)), smallRangeCheck(r, width)).AsLogical()))
		//
		return
	}
	// Source: the cast's target on the rows executing the cast.
	p.addRangeLookup(mod, handle, constraint.FilteredVector(ctx, srcSelector, regId), width)
}

// isWrittenFrom determines whether the given register may be written by the
// bytecode at offset "from" in the given vector, or by any bytecode on some path
// through it.
func isWrittenFrom[W vm.Word[W]](vec vm.BytecodeVector[W], from uint, reg vm.RegisterId) bool {
	var reaches = vec.ReachMap()
	//
	for j := from; j < uint(len(vec.Bytecodes)); j++ {
		var reachable = j == from || reaches.StateOf(j).ReachableFrom(from)
		//
		if reachable && slices.Contains(vec.Bytecodes[j].Definitions(), reg) {
			return true
		}
	}
	//
	return false
}

// smallRangeCheck constructs the vanishing constraint "r * (r - 1) * ... * (r -
// (2^width - 1)) == 0" asserting r fits within width bits, for a width of at most
// MAX_BITWIDTH_POLYNOMIAL_RANGE_CHECK (wider registers being range-checked by
// lookups instead).  For width 0 this is simply r == 0.
func smallRangeCheck[F field.Element[F]](r Expr[F], width uint) Expr[F] {
	util.Assert(width <= vm.MAX_BITWIDTH_POLYNOMIAL_RANGE_CHECK, "invalid width for small range check")
	//
	var factors = []Expr[F]{r}
	//
	for i := uint(1); i < 1<<width; i++ {
		factors = append(factors, r.Subtract(mirc.Number[F](i)))
	}
	//
	return mirc.Product(factors...).Equals(mirc.Number[F](0))
}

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

	"github.com/LFDT-Lineth/zkc/pkg/schema"
	"github.com/LFDT-Lineth/zkc/pkg/schema/constraint"
	"github.com/LFDT-Lineth/zkc/pkg/schema/constraint/vanishing"
	"github.com/LFDT-Lineth/zkc/pkg/schema/register"
	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/util/field"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/constraints/mirc"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm"
)

// rangeTable locates the static range-check table for a given register width:
// the id of the module enumerating every value 0 .. 2^n-1, together with the id
// of its "value" column (the lookup recipient).
type rangeTable struct {
	module schema.ModuleId
	value  register.Id
}

// emitRangeChecks range-proves registers of the given module.
// Proof for registers of a function which ReduceRangeChecks has
// determined to be in range by construction are not needed.
//
// Zero-width registers are constrained to be exactly zero.
// TODO: see https://github.com/LFDT-Lineth/zkc/issues/2000
func (p *constraintTranslator[W, F]) emitRangeChecks(mod *schema.Table[F], ctx schema.ModuleId,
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
		p.rangeChecks.addRangeProof(mod, ctx, register.NewId(uint(i)), reg.Width())
	}
}

// emitCastCheck lowers a cast "check r:uN" into a range check of r against N
// bits, which applies only on the rows where the cast executes (i.e. those
// where the given source selector is on).  Observe that N is strictly below the
// declared width of r, so the (unconditional) range proof of r does not imply
// this.  Three cases arise, similar to addRangeProof above:
//
//   - N <= MAX_BITWIDTH_POLYNOMIAL_RANGE_CHECK: the vanishing constraint
//     "sel != 0 ==> poly_N(r) == 0".
//   - N <= maxStaticWidth: a lookup of r (filtered by sel) into the static
//     $range_uN table.
//   - N > maxStaticWidth: a lookup of r (filtered by sel) into the recursive
//     $range_uN module.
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
	p.rangeChecks.addRangeLookup(mod, handle, constraint.FilteredVector(ctx, srcSelector, regId), width)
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

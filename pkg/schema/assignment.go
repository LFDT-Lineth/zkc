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
package schema

import (
	"math"

	"github.com/LFDT-Lineth/zkc/pkg/schema/register"
	"github.com/LFDT-Lineth/zkc/pkg/trace"
	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/array"
	"github.com/LFDT-Lineth/zkc/pkg/util/field"
	"github.com/LFDT-Lineth/zkc/pkg/util/source/sexp"
)

// Assignment represents an arbitrary computation which determines the values
// for one (or more) computed registers.  For any computed register, there
// should only ever be one assignment.  Likewise, every computed register should
// have an associated assignment.  A good example of an assignment is computed
// the multiplicative inverse of a column in order to implement a non-zero
// check.
type Assignment[F field.Element[F]] interface {
	// For the given module, determine any well-definedness bounds implied by
	// this assignment in  both the negative (left) or positive (right)
	// directions.  For example, consider an expression such as "(shift X -1)".
	// This is technically undefined for the first row of any trace and, by
	// association, any assignment evaluating this expression on that first row
	// is also undefined.
	Bounds(ModuleId) util.Bounds
	// Context identifies the target module for this assignment.
	Context() ModuleId
	// Compute computes the values of columns defined by this assignment. In
	// order for this computation to makes sense, all columns on which this
	// assignment depends must exist (e.g. are either inputs or have been
	// computed already).  Computed columns do not exist in the original trace,
	// but are added during trace expansion to form the final trace.  A return
	// flag is used to signal whether or not padding needs to be recalculated as
	// a result of this assignment.  There are two cases here: firstly, for
	// assignments on modules which already have filled columns (e.g. adding a
	// pseudo-inverse to an existing module), then no padding recalculation is
	// required; secondly, for modules which are fully (or initially) filled by
	// this assignment, then padding must be recalculated afterwards based on
	// the applicable padding strategy.
	Compute(trace.Shard[F], Schema[F]) ([]array.Array[F], bool, error)
	// Validate applies a number of internal consistency checks.  Whilst not
	// strictly necessary, these can highlight otherwise hidden problems as an
	// aid to debugging.
	Validate(Schema[F])
	// Returns the set of columns that this assignment depends upon.  That can
	// include both input columns, as well as other computed columns.
	RegistersRead() []register.Ref
	// Identifier registers assigned by this assignment.
	RegistersWritten() []register.Id
	// Lisp converts this schema element into a simple S-Expression, for example
	// so it can be printed.
	Lisp(Schema[F]) sexp.SExp
}

// AssignConstantColumns assigns out any constant column in the given shard an appropriate backing array.
func AssignConstantColumns[F field.Element[F]](schema Schema[F], shard trace.Shard[F]) trace.Shard[F] {
	var mapper = func(mid, cid uint, data array.Array[F]) array.Array[F] {
		// look for empty column
		if data == nil {
			var (
				trMod = shard.Module(mid)
				trCol = trMod.Descriptor().Columns[cid]
			)
			// Map column (if it exists, otherwise ignore)
			if mid, ok := schema.HasModule(trMod.Name()); ok {
				var scMod = schema.Module(mid)
				// Extract constant value
				if rid, ok := scMod.HasRegister(trCol.Name); ok {
					var (
						scCol = scMod.Register(rid)

						bitwidth = trCol.Bitwidth.UnwrapOr(math.MaxUint)
					)
					// Sanity check this is a constant register
					if scCol.IsConstant() {
						return array.NewConstantArray(trMod.Height(), bitwidth, scCol.Constant())
					}
				}
			}
		}
		//
		return data
	}
	//
	return trace.MapShard(shard, mapper)
}

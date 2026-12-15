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
package trace

import (
	"fmt"
	"slices"

	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/array"
	"github.com/LFDT-Lineth/zkc/pkg/util/field"
	"github.com/LFDT-Lineth/zkc/pkg/util/word"
)

// Convert a column of data holding words of a given bitwidth into an alternate
// word representation.  Observe that the bitwidth of the column data may exceed
// the given bitwidth but, if so, it is expected that every value within that
// column still fits the requested bitwidth parameter.
func Convert[W1 word.Word[W1], W2 word.Word[W2]](data array.Array[W1], bitwidth uint) array.MutArray[W2] {
	var column = array.Alloc[W2](bitwidth)
	//
	for row := range data.Len() {
		column = column.Append(word.Convert[W1, W2](data.Get(row)))
	}
	//
	return column
}

// FilterShard restricts a given trace to ensure that only modules for which
// the given predicate holds are retained.
func FilterShard[F field.Element[F]](shard Shard[F], predicate array.Predicate[uint]) Shard[F] {
	var modules = shard.Modules().Collect()
	// Restrict shard modules
	for i := range uint(len(modules)) {
		// Check whether module included by predicate
		if !predicate(i) {
			var ith = shard.Module(i)
			// Reset modules
			modules[i] = Module[F]{
				height:     0,
				descriptor: ith.descriptor,
				columns:    nil,
			}
		}
	}
	// Done
	return NewShard(modules)
}

// QualifiedColumnName returns the fully qualified name of a given column.
func QualifiedColumnName(module string, column string) string {
	if module == "" {
		return column
	}

	return fmt.Sprintf("%s.%s", module, column)
}

// MapShard constructs a copy of the given shard where every column is
// replaced by the result of applying a given function to it.
func MapShard[F field.Element[F]](shard Shard[F], f func(uint, uint, array.Array[F]) array.Array[F]) Shard[F] {
	var modules = slices.Clone(shard.modules)
	//
	for mid, mod := range modules {
		// Clone column array
		var columns = slices.Clone(mod.columns)
		// Assign clone
		modules[mid].columns = columns
		// Map column data
		for cid, data := range mod.columns {
			columns[cid] = f(uint(mid), uint(cid), data)
		}
	}
	//
	return NewShard(modules)
}

// Collect forces every shard of a lazy trace and combines them into a single
// (static) trace.
func Collect[F field.Element[F]](tr LazyTrace[F]) (util.Option[Trace[F]], []error) {
	var (
		shards = make([]Shard[F], tr.Len())
		// Collect all shards into the array
		errors = tr.Apply(func(id uint, shard Shard[F]) {
			shards[id] = shard
		})
	)
	//
	if len(errors) != 0 {
		return util.None[Trace[F]](), errors
	}
	//
	return util.Some(Trace[F](shards)), nil
}

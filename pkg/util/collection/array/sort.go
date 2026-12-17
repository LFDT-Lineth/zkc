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
package array

import (
	"fmt"
	"slices"

	"github.com/LFDT-Lineth/zkc/pkg/util/word"
)

// LexicographicSort performs an in-place lexicographic sort of the rows formed
// by the given arrays (i.e. columns), such that rows end up in ascending order.
// Rows are compared column-by-column, where the first array is the most
// significant.  The arrays must be distinct and have the same height, otherwise
// this will panic.
func LexicographicSort[F word.Word[F]](arrays ...MutArray[F]) {
	if len(arrays) == 0 {
		return
	}
	//
	var (
		n = arrays[0].Height()
		// perm[i] identifies the (original) row which belongs at row i.
		perm = make([]uint, n)
	)
	// Sanity check arrays
	for i, arr := range arrays {
		if arr.Height() != n {
			panic(fmt.Sprintf("array %d has incorrect height (%d vs %d)", i, arr.Height(), n))
		}
	}
	// Determine the sorting permutation
	for i := range perm {
		perm[i] = uint(i)
	}
	//
	slices.SortFunc(perm, func(i, j uint) int {
		for _, arr := range arrays {
			if c := arr.Get(i).Cmp(arr.Get(j)); c != 0 {
				return c
			}
		}
		//
		return 0
	})
	//
	applyPermutation(perm, arrays)
}

// Apply a given permutation in-place to the rows formed by the given arrays,
// where perm[i] identifies the (original) row which belongs at row i.  This
// works one cycle at a time, which avoids needing a copy of any column.
// Observe that the permutation is consumed by this (i.e. it is the identity
// permutation afterwards).
func applyPermutation[F any](perm []uint, arrays []MutArray[F]) {
	for i := range uint(len(perm)) {
		// Skip rows already in place.
		if perm[i] == i {
			continue
		}
		// Rotate this cycle within each column.
		for _, arr := range arrays {
			var (
				first = arr.Get(i)
				j     = i
			)
			//
			for k := perm[j]; k != i; j, k = k, perm[k] {
				arr.Set(j, arr.Get(k))
			}
			//
			arr.Set(j, first)
		}
		// Mark all rows in this cycle as being in place.
		for j := i; perm[j] != j; {
			j, perm[j] = perm[j], j
		}
	}
}

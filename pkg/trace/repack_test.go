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
package trace_test

import (
	"fmt"
	"math/big"
	"math/rand/v2"
	"testing"

	"github.com/LFDT-Lineth/zkc/pkg/trace"
	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/array"
	"github.com/LFDT-Lineth/zkc/pkg/util/field"
	"github.com/LFDT-Lineth/zkc/pkg/util/field/bls12_377"
	"github.com/LFDT-Lineth/zkc/pkg/util/field/goldilocks"
	"github.com/LFDT-Lineth/zkc/pkg/util/field/koalabear"
	"github.com/LFDT-Lineth/zkc/pkg/util/word"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm"
)

// Aligned columns (i.e. no repacking required).
func Test_Repack_01(t *testing.T) {
	check_Repack[vm.Uint128, koalabear.Element](t, []uint{16, 24}, []uint{16, 24})
}

// Splitting where target columns align with source columns.
func Test_Repack_02(t *testing.T) {
	check_Repack[vm.Uint128, koalabear.Element](t, []uint{64, 64}, []uint{16, 16, 16, 16, 16, 16, 16, 16})
}

// Splitting where target columns straddle source columns.
func Test_Repack_03(t *testing.T) {
	check_Repack[vm.Uint128, koalabear.Element](t, []uint{16, 64}, []uint{8, 24, 24, 24})
}

// Splitting into single bits.
func Test_Repack_04(t *testing.T) {
	check_Repack[vm.Uint128, koalabear.Element](t, []uint{5, 3}, []uint{1, 1, 1, 1, 1, 1, 1, 1})
}

// Merging source columns into wider target columns.
func Test_Repack_05(t *testing.T) {
	check_Repack[vm.Uint128, goldilocks.Element](t, []uint{8, 8, 8, 8, 8, 8}, []uint{16, 32})
}

// Mixed splitting and merging.
func Test_Repack_06(t *testing.T) {
	check_Repack[vm.Uint128, koalabear.Element](t, []uint{1, 7, 64, 13, 30}, []uint{25, 30, 30, 30})
}

// Zero-width source and target columns.
func Test_Repack_07(t *testing.T) {
	check_Repack[vm.Uint128, koalabear.Element](t, []uint{0, 16, 0, 8, 0}, []uint{4, 0, 20, 0})
}

// Empty source and target columns.
func Test_Repack_08(t *testing.T) {
	check_Repack[vm.Uint128, koalabear.Element](t, []uint{0}, []uint{0})
}

// Source column wider than 64bits.
func Test_Repack_09(t *testing.T) {
	check_Repack[vm.Uint, koalabear.Element](t, []uint{130}, []uint{10, 30, 30, 30, 30})
}

// Source columns wider than 64bits which straddle target columns.
func Test_Repack_10(t *testing.T) {
	check_Repack[vm.Uint, goldilocks.Element](t, []uint{70, 12, 100}, []uint{56, 63, 63})
}

// Source column wider than 64bits which is followed by a narrower column
// within the same target column.
func Test_Repack_11(t *testing.T) {
	check_Repack[vm.Uint128, koalabear.Element](t, []uint{100, 20}, []uint{30, 30, 30, 30})
}

// Target column wider than 64bits.
func Test_Repack_12(t *testing.T) {
	check_Repack[vm.Uint128, bls12_377.Element](t, []uint{64, 64, 64}, []uint{32, 160})
}

// Source and target columns wider than 64bits.
func Test_Repack_13(t *testing.T) {
	check_Repack[vm.Uint, bls12_377.Element](t, []uint{200, 56}, []uint{96, 160})
}

// Check that arbitrary values are repacked correctly, where "from" and "to"
// give the bitwidths of the source and target columns (most significant
// first).
func check_Repack[W word.Word[W], F field.Element[F]](t *testing.T, from, to []uint) {
	var (
		data    = genRandomColumnData[W](from)
		columns = trace.Repack[W, F](descriptorsOf(from), descriptorsOf(to), data)
	)
	//
	check_Rows(t, data, from, columns, to)
}

// Check that every row of the target columns holds the same value as the
// corresponding row of the source columns (see rowOf).
func check_Rows[W word.Word[W], F field.Element[F]](t *testing.T, source []array.Array[W], from []uint,
	target []array.MutArray[F], to []uint) {
	var rows = source[0].Len()
	//
	if len(target) != len(to) {
		t.Fatalf("incorrect number of columns (got %d, expected %d)", len(target), len(to))
	}
	//
	for i, column := range target {
		if column.Height() != rows {
			t.Fatalf("column %d: incorrect height (got %d, expected %d)", i, column.Height(), rows)
		}
	}
	//
	for row := range rows {
		var (
			expected = rowOf(source, from, row)
			actual   = rowOf(target, to, row)
		)
		//
		if actual.Cmp(expected) != 0 {
			t.Errorf("row %d: got 0x%s, expected 0x%s", row, actual.Text(16), expected.Text(16))
		}
	}
}

// Determine the value held in a given row of the given columns, which is
// obtained by concatenating the bits of each column (most significant first).
// Since repacking only changes how the bits of a row are divided into columns,
// it must preserve this value.
func rowOf[T word.Word[T], A interface{ Get(uint) T }](columns []A, bitwidths []uint, row uint) *big.Int {
	var value = new(big.Int)
	//
	for i, column := range columns {
		value.Lsh(value, bitwidths[i]).Add(value, column.Get(row).BigInt())
	}
	//
	return value
}

// Construct source columns of the given bitwidths, where the first row holds
// the largest value of each column and the remainder hold (deterministically
// generated) arbitrary values.
func genRandomColumnData[W word.Word[W]](bitwidths []uint) []array.Array[W] {
	var (
		// NOTE: fixed seed ensures test is deterministic.
		rng  = rand.New(rand.NewPCG(0x5eed, 0))
		word W
	)
	//
	return array.Map(bitwidths, func(_ uint, bitwidth uint) array.Array[W] {
		var (
			column = array.Alloc[W](bitwidth)
			bytes  = make([]byte, (bitwidth+7)/8)
		)
		//
		for row := range 9 {
			for i := range bytes {
				if row == 0 {
					bytes[i] = 0xff
				} else {
					bytes[i] = byte(rng.Uint32())
				}
			}
			// Clear excess bits of most significant byte
			if len(bytes) > 0 {
				bytes[0] &= byte(0xff) >> (uint(len(bytes))*8 - bitwidth)
			}
			//
			column = column.Append(word.SetBytes(bytes))
		}
		//
		return column.Build()
	})
}

func descriptorsOf(bitwidths []uint) []trace.ColumnDescriptor {
	return array.Map(bitwidths, func(i uint, bitwidth uint) trace.ColumnDescriptor {
		return trace.NewColumnDescriptor(fmt.Sprintf("c%d", i), util.Some(bitwidth))
	})
}

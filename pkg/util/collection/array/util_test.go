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
	"cmp"
	"math"
	"slices"
	"strconv"
	"testing"
)

// ============================================================================
// Compare / MergeSorted / ToString
// ============================================================================

func Test_Compare_01(t *testing.T) {
	check_Compare(t, []testInt{}, []testInt{}, 0)
	check_Compare(t, []testInt{1, 2, 3}, []testInt{1, 2, 3}, 0)
	check_Compare(t, []testInt{1, 2, 3}, []testInt{1, 2, 4}, -1)
	check_Compare(t, []testInt{1, 3, 1}, []testInt{1, 2, 4}, 1)
	// Shorter arrays are always below longer arrays
	check_Compare(t, []testInt{}, []testInt{1}, -1)
	check_Compare(t, []testInt{9}, []testInt{1, 1}, -1)
}

func Test_MergeSorted_01(t *testing.T) {
	check_MergeSorted(t, []testInt{}, []testInt{}, []testInt{})
	check_MergeSorted(t, []testInt{1, 2}, []testInt{}, []testInt{1, 2})
	check_MergeSorted(t, []testInt{}, []testInt{1, 2}, []testInt{1, 2})
	check_MergeSorted(t, []testInt{1, 2}, []testInt{3, 4}, []testInt{1, 2, 3, 4})
	check_MergeSorted(t, []testInt{3, 4}, []testInt{1, 2}, []testInt{1, 2, 3, 4})
	check_MergeSorted(t, []testInt{1, 3, 5, 6}, []testInt{2, 4}, []testInt{1, 2, 3, 4, 5, 6})
	check_MergeSorted(t, []testInt{1, 2, 2}, []testInt{2, 3}, []testInt{1, 2, 2, 2, 3})
}

func Test_ToString_01(t *testing.T) {
	checkEqual(t, ToString([]testInt{}), "[]")
	checkEqual(t, ToString([]testInt{1}), "[1]")
	checkEqual(t, ToString([]testInt{1, 2, 3}), "[1,2,3]")
}

// ============================================================================
// Construction
// ============================================================================

func Test_Expand_01(t *testing.T) {
	checkEqual(t, len(Expand([]int{}, 0)), 0)
	checkEqual(t, len(Expand([]int{}, 3)), 3)
	// Existing items are retained
	items := Expand([]int{1, 2}, 3)
	checkEqual(t, len(items), 5)
	checkArray(t, items[:2], []int{1, 2})
}

func Test_Fill_01(t *testing.T) {
	checkArray(t, Fill(0, 7), []int{})
	checkArray(t, Fill(3, 7), []int{7, 7, 7})
}

func Test_FrontPad_01(t *testing.T) {
	checkArray(t, FrontPad([]int{}, 2, 0), []int{0, 0})
	checkArray(t, FrontPad([]int{1, 2}, 4, 0), []int{0, 0, 1, 2})
	// No padding required
	checkArray(t, FrontPad([]int{1, 2}, 2, 0), []int{1, 2})
	checkArray(t, FrontPad([]int{1, 2}, 1, 0), []int{1, 2})
}

func Test_BackPad_01(t *testing.T) {
	checkArray(t, BackPad([]int{}, 2, 0), []int{0, 0})
	checkArray(t, BackPad([]int{1, 2}, 4, 0), []int{1, 2, 0, 0})
	// No padding required
	checkArray(t, BackPad([]int{1, 2}, 2, 0), []int{1, 2})
	checkArray(t, BackPad([]int{1, 2}, 1, 0), []int{1, 2})
}

func Test_Prepend_01(t *testing.T) {
	checkArray(t, Prepend(1, []int{}), []int{1})
	checkArray(t, Prepend(1, []int{2, 3}), []int{1, 2, 3})
}

func Test_Append_01(t *testing.T) {
	checkArray(t, Append([]int{}, 1), []int{1})
	checkArray(t, Append([]int{1, 2}, 3), []int{1, 2, 3})
}

// Unlike the built-in append(), spare capacity in the given slice is never
// used.  Hence, the results of appending onto the same slice are independent.
func Test_Append_02(t *testing.T) {
	items := make([]int, 2, 8)
	first := Append(items, 1)
	second := Append(items, 2)
	//
	checkArray(t, first, []int{0, 0, 1})
	checkArray(t, second, []int{0, 0, 2})
}

func Test_AppendAll_01(t *testing.T) {
	checkArray(t, AppendAll([]int{}), []int{})
	checkArray(t, AppendAll([]int{1, 2}), []int{1, 2})
	checkArray(t, AppendAll([]int{}, 1, 2), []int{1, 2})
	checkArray(t, AppendAll([]int{1, 2}, 3, 4), []int{1, 2, 3, 4})
}

func Test_AppendAll_02(t *testing.T) {
	items := make([]int, 2, 8)
	first := AppendAll(items, 1, 2)
	second := AppendAll(items, 3, 4)
	//
	checkArray(t, first, []int{0, 0, 1, 2})
	checkArray(t, second, []int{0, 0, 3, 4})
}

// ============================================================================
// Queries
// ============================================================================

func Test_CountUnique_01(t *testing.T) {
	checkEqual(t, CountUnique([]int{}), 0)
	checkEqual(t, CountUnique([]int{1}), 1)
	checkEqual(t, CountUnique([]int{2, 2, 2}), 1)
	checkEqual(t, CountUnique([]int{3, 1, 3, 2, 1}), 3)
}

func Test_CountMatching_01(t *testing.T) {
	checkEqual(t, CountMatching([]int{}, isEven), 0)
	checkEqual(t, CountMatching([]int{1, 3}, isEven), 0)
	checkEqual(t, CountMatching([]int{1, 2, 3, 4, 6}, isEven), 3)
}

func Test_FindMatching_01(t *testing.T) {
	checkEqual(t, FindMatching([]int{}, isEven), math.MaxUint)
	checkEqual(t, FindMatching([]int{1, 3}, isEven), math.MaxUint)
	checkEqual(t, FindMatching([]int{2, 3}, isEven), 0)
	// First match is reported
	checkEqual(t, FindMatching([]int{1, 3, 4, 6}, isEven), 2)
}

func Test_ContainsMatching_01(t *testing.T) {
	checkEqual(t, ContainsMatching([]int{}, isEven), false)
	checkEqual(t, ContainsMatching([]int{1, 3}, isEven), false)
	checkEqual(t, ContainsMatching([]int{1, 3, 4}, isEven), true)
}

func Test_Filter_01(t *testing.T) {
	checkArray(t, Filter([]int{}, isEven), []int{})
	checkArray(t, Filter([]int{1, 3}, isEven), []int{})
	checkArray(t, Filter([]int{2, 4}, isEven), []int{2, 4})
	checkArray(t, Filter([]int{1, 2, 3, 4, 6}, isEven), []int{2, 4, 6})
}

// ============================================================================
// Replace / Insert / Remove
// ============================================================================

func Test_ReplaceFirstOrPanic_01(t *testing.T) {
	items := []string{"a", "b", "a"}
	// Only the first match is replaced
	ReplaceFirstOrPanic(items, "a", "c")
	checkArray(t, items, []string{"c", "b", "a"})
}

func Test_ReplaceFirstOrPanic_02(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Errorf("expected panic replacing missing item")
		}
	}()
	//
	ReplaceFirstOrPanic([]string{"a", "b"}, "c", "d")
}

func Test_InsertAt_01(t *testing.T) {
	check_InsertAt(t, []int{}, 0, []int{9})
	check_InsertAt(t, []int{1, 2, 3}, 0, []int{9, 1, 2, 3})
	check_InsertAt(t, []int{1, 2, 3}, 1, []int{1, 9, 2, 3})
	check_InsertAt(t, []int{1, 2, 3}, 2, []int{1, 2, 9, 3})
	// Beyond bounds, item is appended
	check_InsertAt(t, []int{1, 2, 3}, 3, []int{1, 2, 3, 9})
	check_InsertAt(t, []int{1, 2, 3}, 5, []int{1, 2, 3, 9})
}

func Test_InsertAllAt_01(t *testing.T) {
	check_InsertAllAt(t, []int{}, 0, []int{8, 9})
	check_InsertAllAt(t, []int{1, 2, 3}, 0, []int{8, 9, 1, 2, 3})
	check_InsertAllAt(t, []int{1, 2, 3}, 1, []int{1, 8, 9, 2, 3})
	check_InsertAllAt(t, []int{1, 2, 3}, 2, []int{1, 2, 8, 9, 3})
	// Beyond bounds, items are appended
	check_InsertAllAt(t, []int{1, 2, 3}, 3, []int{1, 2, 3, 8, 9})
	check_InsertAllAt(t, []int{1, 2, 3}, 5, []int{1, 2, 3, 8, 9})
}

func Test_RemoveAt_01(t *testing.T) {
	check_RemoveAt(t, []int{1}, 0, []int{})
	check_RemoveAt(t, []int{1, 2, 3}, 0, []int{2, 3})
	check_RemoveAt(t, []int{1, 2, 3}, 1, []int{1, 3})
	check_RemoveAt(t, []int{1, 2, 3}, 2, []int{1, 2})
	// Beyond bounds, nothing is removed
	check_RemoveAt(t, []int{}, 0, []int{})
	check_RemoveAt(t, []int{1, 2, 3}, 3, []int{1, 2, 3})
}

func Test_RemoveMatchingIndexed_01(t *testing.T) {
	var (
		evenIndex = func(index int, _ int) bool { return index%2 == 0 }
		evenItem  = func(_ int, item int) bool { return item%2 == 0 }
	)
	//
	checkArray(t, RemoveMatchingIndexed([]int{}, evenIndex), []int{})
	checkArray(t, RemoveMatchingIndexed([]int{1}, evenIndex), []int{})
	checkArray(t, RemoveMatchingIndexed([]int{5, 6, 7, 8, 9}, evenIndex), []int{6, 8})
	checkArray(t, RemoveMatchingIndexed([]int{5, 6, 7, 8, 9}, evenItem), []int{5, 7, 9})
	checkArray(t, RemoveMatchingIndexed([]int{5, 7, 9}, evenItem), []int{5, 7, 9})
}

// ============================================================================
// Flatten / Map / Reduce
// ============================================================================

func Test_Flatten_01(t *testing.T) {
	// Expand even items into two halves, and drop zero entirely.
	halve := func(item int) []int {
		switch {
		case item == 0:
			return []int{}
		case item%2 == 0:
			return []int{item / 2, item / 2}
		default:
			return nil
		}
	}
	//
	checkArray(t, Flatten([]int{}, halve), []int{})
	checkArray(t, Flatten([]int{1, 3}, halve), []int{1, 3})
	checkArray(t, Flatten([]int{1, 4, 3}, halve), []int{1, 2, 2, 3})
	checkArray(t, Flatten([]int{0, 1, 0}, halve), []int{1})
	// Flattening is not recursive
	checkArray(t, Flatten([]int{8, 0, 5, 2}, halve), []int{4, 4, 5, 1, 1})
}

func Test_FlatMap_01(t *testing.T) {
	// Expand item n into n copies of its string
	repeat := func(n int) []string {
		return Fill(uint(n), strconv.Itoa(n))
	}
	//
	checkArray(t, FlatMap([]int{}, repeat), []string{})
	checkArray(t, FlatMap([]int{0, 0}, repeat), []string{})
	checkArray(t, FlatMap([]int{2, 0, 1, 3}, repeat), []string{"2", "2", "1", "3", "3", "3"})
}

func Test_Apply_01(t *testing.T) {
	var (
		indices []uint
		items   []string
	)
	//
	Apply([]string{"a", "b", "c"}, func(index uint, item string) {
		indices = append(indices, index)
		items = append(items, item)
	})
	//
	checkArray(t, indices, []uint{0, 1, 2})
	checkArray(t, items, []string{"a", "b", "c"})
}

func Test_Map_01(t *testing.T) {
	// Each item is mapped along with its index
	label := func(index uint, item string) string {
		return strconv.Itoa(int(index)) + item
	}
	//
	checkArray(t, Map([]string{}, label), []string{})
	checkArray(t, Map([]string{"a", "b", "c"}, label), []string{"0a", "1b", "2c"})
}

func Test_Reduce_01(t *testing.T) {
	sub := func(lhs int, rhs int) int { return lhs - rhs }
	//
	checkEqual(t, Reduce([]int{}, sub), 0)
	checkEqual(t, Reduce([]int{7}, sub), 7)
	// Reduction is applied from the left, i.e. (10 - 3) - 2
	checkEqual(t, Reduce([]int{10, 3, 2}, sub), 5)
}

func Test_MapReduce_01(t *testing.T) {
	var (
		length = func(_ uint, item string) int { return len(item) }
		sub    = func(lhs int, rhs int) int { return lhs - rhs }
	)
	//
	checkEqual(t, MapReduce([]string{}, length, sub), 0)
	checkEqual(t, MapReduce([]string{"abcd"}, length, sub), 4)
	checkEqual(t, MapReduce([]string{"abcd", "a", "ab"}, length, sub), 1)
}

// ===================================================================
// Test Helpers
// ===================================================================

// A simple integer which is both comparable and printable.
type testInt int

func (p testInt) Cmp(other testInt) int {
	return cmp.Compare(p, other)
}

func (p testInt) String() string {
	return strconv.Itoa(int(p))
}

func isEven(item int) bool {
	return item%2 == 0
}

func checkEqual[T comparable](t *testing.T, actual T, expected T) {
	t.Helper()
	//
	if actual != expected {
		t.Errorf("expected %v, got %v", expected, actual)
	}
}

// Check two arrays hold the same items, where no distinction is made between a
// nil array and an empty array.
func checkArray[T comparable](t *testing.T, actual []T, expected []T) {
	t.Helper()
	//
	if !slices.Equal(actual, expected) {
		t.Errorf("expected %v, got %v", expected, actual)
	}
}

func check_Compare(t *testing.T, lhs []testInt, rhs []testInt, expected int) {
	t.Helper()
	// Only the sign of a comparison is significant
	if actual := cmp.Compare(Compare(lhs, rhs), 0); actual != expected {
		t.Errorf("comparing %v with %v gave %d, expected %d", lhs, rhs, actual, expected)
	}
	// Comparison is antisymmetric
	if actual := cmp.Compare(Compare(rhs, lhs), 0); actual != -expected {
		t.Errorf("comparing %v with %v gave %d, expected %d", rhs, lhs, actual, -expected)
	}
}

func check_MergeSorted(t *testing.T, lhs []testInt, rhs []testInt, expected []testInt) {
	t.Helper()
	checkArray(t, MergeSorted(lhs, rhs), expected)
}

// Insert 9 at the given index, checking the original array is unchanged.
func check_InsertAt(t *testing.T, items []int, index uint, expected []int) {
	t.Helper()
	//
	original := slices.Clone(items)
	//
	checkArray(t, InsertAt(items, 9, index), expected)
	checkArray(t, items, original)
}

// Insert 8,9 at the given index, checking the original array is unchanged.
func check_InsertAllAt(t *testing.T, items []int, index uint, expected []int) {
	t.Helper()
	//
	original := slices.Clone(items)
	//
	checkArray(t, InsertAllAt(items, []int{8, 9}, index), expected)
	checkArray(t, items, original)
}

func check_RemoveAt(t *testing.T, items []int, index uint, expected []int) {
	t.Helper()
	//
	original := slices.Clone(items)
	//
	checkArray(t, RemoveAt(items, index), expected)
	checkArray(t, items, original)
}

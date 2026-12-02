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
package iter

import (
	"slices"
	"testing"
)

func Test_ArrayIterator_01(t *testing.T) {
	checkArrayIterator(t, []uint{})
}

func Test_ArrayIterator_02(t *testing.T) {
	checkArrayIterator(t, []uint{1})
}

func Test_ArrayIterator_03(t *testing.T) {
	checkArrayIterator(t, []uint{1, 2, 3, 2})
}

func Test_ReverseArrayIterator_01(t *testing.T) {
	checkReverseArrayIterator(t, []uint{}, []uint{})
}

func Test_ReverseArrayIterator_02(t *testing.T) {
	checkReverseArrayIterator(t, []uint{1}, []uint{1})
}

func Test_ReverseArrayIterator_03(t *testing.T) {
	checkReverseArrayIterator(t, []uint{1, 2, 3, 2}, []uint{2, 3, 2, 1})
}

func Test_AppendIterator_01(t *testing.T) {
	checkAppendIterator(t, []uint{}, []uint{}, []uint{})
}

func Test_AppendIterator_02(t *testing.T) {
	checkAppendIterator(t, []uint{1, 2}, []uint{}, []uint{1, 2})
}

func Test_AppendIterator_03(t *testing.T) {
	checkAppendIterator(t, []uint{}, []uint{1, 2}, []uint{1, 2})
}

func Test_AppendIterator_04(t *testing.T) {
	checkAppendIterator(t, []uint{1, 2}, []uint{3, 1}, []uint{1, 2, 3, 1})
}

func Test_CastIterator_01(t *testing.T) {
	checkCastIterator(t, []any{}, []uint{})
}

func Test_CastIterator_02(t *testing.T) {
	checkCastIterator(t, []any{uint(1), uint(2), uint(3), uint(2)}, []uint{1, 2, 3, 2})
}

func Test_FlattenIterator_01(t *testing.T) {
	checkFlattenIterator(t, [][]uint{}, []uint{})
}

func Test_FlattenIterator_02(t *testing.T) {
	checkFlattenIterator(t, [][]uint{{}, {}}, []uint{})
}

func Test_FlattenIterator_03(t *testing.T) {
	checkFlattenIterator(t, [][]uint{{1, 2}, {3}}, []uint{1, 2, 3})
}

func Test_FlattenIterator_04(t *testing.T) {
	checkFlattenIterator(t, [][]uint{{}, {1, 2}, {}, {}, {3, 1}, {}}, []uint{1, 2, 3, 1})
}

// ===================================================================
// Test Helpers
// ===================================================================

func checkArrayIterator(t *testing.T, items []uint) {
	checkIterator(t, func() Iterator[uint] {
		return NewArrayIterator(items)
	}, items)
}

func checkReverseArrayIterator(t *testing.T, items []uint, expected []uint) {
	checkIterator(t, func() Iterator[uint] {
		return NewReverseArrayIterator(items)
	}, expected)
}

func checkAppendIterator(t *testing.T, left []uint, right []uint, expected []uint) {
	checkIterator(t, func() Iterator[uint] {
		return NewAppendIterator(NewArrayIterator(left), NewArrayIterator(right))
	}, expected)
}

func checkCastIterator(t *testing.T, items []any, expected []uint) {
	checkIterator(t, func() Iterator[uint] {
		return NewCastIterator[any, uint](NewArrayIterator(items))
	}, expected)
}

func checkFlattenIterator(t *testing.T, groups [][]uint, expected []uint) {
	// NOTE: Nth is not implemented for the flatten iterator.
	checkIteratorExceptNth(t, func() Iterator[uint] {
		return NewFlattenIterator(NewArrayIterator(groups), NewArrayIterator[uint])
	}, expected)
}

// Check that every iterator produced by a given constructor yields exactly the
// expected sequence of items through each method of the Iterator interface.
func checkIterator[T comparable](t *testing.T, fresh func() Iterator[T], expected []T) {
	t.Helper()
	checkIteratorExceptNth(t, fresh, expected)
	//
	for n, item := range expected {
		if nth := fresh().Nth(uint(n)); nth != item {
			t.Errorf("Nth(%d): expected %v, got %v", n, item, nth)
		}
	}
}

func checkIteratorExceptNth[T comparable](t *testing.T, fresh func() Iterator[T], expected []T) {
	t.Helper()
	//
	for k := range len(expected) + 1 {
		iter := fresh()
		// Advance cursor to position k
		checkNext(t, iter, expected[:k])
		// Count reports the items remaining, without consuming them.
		if count := iter.Count(); count != uint(len(expected)-k) {
			t.Errorf("Count: expected %d items after %d, got %d", len(expected)-k, k, count)
		}
		// Collect yields the items remaining, and drains the iterator.
		collected := iter.Clone()
		if items := collected.Collect(); !slices.Equal(items, expected[k:]) {
			t.Errorf("Collect: expected %v after %d items, got %v", expected[k:], k, items)
		}

		checkRemaining(t, collected, nil)
		// Clone starts from the cursor, and is independent of the original.
		checkRemaining(t, iter.Clone(), expected[k:])
		checkRemaining(t, iter, expected[k:])
	}
	// Append
	checkRemaining(t, fresh().Append(NewArrayIterator(expected)), slices.Concat(expected, expected))
	// Find reports the first match
	for _, item := range expected {
		first := uint(slices.Index(expected, item))
		//
		index, ok := fresh().Find(func(i T) bool { return i == item })
		if !ok || index != first {
			t.Errorf("Find(%v): expected index %d, got %d (found=%t)", item, first, index, ok)
		}
	}
	//
	if index, ok := fresh().Find(func(T) bool { return false }); ok {
		t.Errorf("Find: unexpected match at index %d", index)
	}
}

// Check the next items of an iterator match those expected.
func checkNext[T comparable](t *testing.T, iter Iterator[T], expected []T) {
	t.Helper()
	//
	for i, item := range expected {
		if !iter.HasNext() {
			t.Fatalf("expected %v, got only %v", expected, expected[:i])
		} else if next := iter.Next(); next != item {
			t.Errorf("expected %v at index %d, got %v", item, i, next)
		}
	}
}

// Check the items remaining in an iterator are exactly those expected.
func checkRemaining[T comparable](t *testing.T, iter Iterator[T], expected []T) {
	t.Helper()
	checkNext(t, iter, expected)
	//
	if iter.HasNext() {
		t.Errorf("expected %d items, got more", len(expected))
	}
}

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
package hash

import (
	"slices"
	"testing"
)

func Test_Uint64Key_01(t *testing.T) {
	check_EqualKeys(t, NewUint64Key(0), NewUint64Key(0))
	check_EqualKeys(t, NewUint64Key(123), NewUint64Key(123))
	check_UnequalKeys(t, NewUint64Key(0), NewUint64Key(1))
	check_UnequalKeys(t, NewUint64Key(123), NewUint64Key(124))
}

func Test_BytesKey_01(t *testing.T) {
	check_EqualKeys(t, NewBytesKey(nil), NewBytesKey([]byte{}))
	check_EqualKeys(t, NewBytesKey([]byte{1, 2, 3}), NewBytesKey([]byte{1, 2, 3}))
	check_UnequalKeys(t, NewBytesKey([]byte{}), NewBytesKey([]byte{0}))
	check_UnequalKeys(t, NewBytesKey([]byte{1, 2}), NewBytesKey([]byte{1, 2, 3}))
	check_UnequalKeys(t, NewBytesKey([]byte{1, 2, 3}), NewBytesKey([]byte{1, 2, 4}))
	check_UnequalKeys(t, NewBytesKey([]byte{1, 2, 3}), NewBytesKey([]byte{3, 2, 1}))
}

func Test_ArrayKey_01(t *testing.T) {
	check_EqualKeys(t, newTestArray(), newTestArray())
	check_EqualKeys(t, newTestArray(1, 2, 3), newTestArray(1, 2, 3))
	check_UnequalKeys(t, newTestArray(), newTestArray(0))
	check_UnequalKeys(t, newTestArray(1, 2), newTestArray(1, 2, 3))
	check_UnequalKeys(t, newTestArray(1, 2, 3), newTestArray(1, 2, 4))
	check_UnequalKeys(t, newTestArray(1, 2, 3), newTestArray(3, 2, 1))
}

func Test_ArrayKey_02(t *testing.T) {
	elements := []Uint64Key{NewUint64Key(1), NewUint64Key(2)}
	//
	if actual := NewArray(elements).Elements(); !slices.Equal(actual, elements) {
		t.Errorf("expected elements %v, got %v", elements, actual)
	}
}

// ===================================================================
// Test Helpers
// ===================================================================

func newTestArray(values ...uint64) Array[Uint64Key] {
	elements := make([]Uint64Key, len(values))
	//
	for i, v := range values {
		elements[i] = NewUint64Key(v)
	}
	//
	return NewArray(elements)
}

// Equal keys must also have equal hashes, as otherwise they would not be
// identified by a Set or Map.
func check_EqualKeys[T Hasher[T]](t *testing.T, lhs T, rhs T) {
	t.Helper()
	//
	if !lhs.Equals(rhs) || !rhs.Equals(lhs) {
		t.Errorf("expected %v == %v", any(lhs), any(rhs))
	} else if lhs.Hash() != rhs.Hash() {
		t.Errorf("equal keys %v and %v have different hashes", any(lhs), any(rhs))
	}
}

func check_UnequalKeys[T Hasher[T]](t *testing.T, lhs T, rhs T) {
	t.Helper()
	//
	if lhs.Equals(rhs) || rhs.Equals(lhs) {
		t.Errorf("expected %v != %v", any(lhs), any(rhs))
	}
}

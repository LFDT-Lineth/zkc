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
package lazy

import (
	"testing"
)

func Test_Const_01(t *testing.T) {
	checkValue(t, Const(5)(), 5)
	checkValue(t, Const("abc")(), "abc")
}

// The array is read when the value is invoked, rather than when it is created.
func Test_Read_01(t *testing.T) {
	var (
		array = []int{1, 2, 3}
		value = Read(1, array)
	)
	//
	checkValue(t, value(), 2)
	//
	array[1] = 7
	//
	checkValue(t, value(), 7)
}

// An out-of-bounds read is harmless unless invoked.
func Test_Read_02(t *testing.T) {
	var (
		array = []int{1, 2, 3}
		value = Read(3, array)
	)
	//
	checkValue(t, IfDefault(false, value), 0)
	checkValue(t, IfElse(false, value, Const(4)), 4)
}

func Test_IfElse_01(t *testing.T) {
	checkValue(t, IfElse(true, Const(1), Const(2)), 1)
	checkValue(t, IfElse(false, Const(1), Const(2)), 2)
}

// Only the selected branch is evaluated.
func Test_IfElse_02(t *testing.T) {
	checkValue(t, IfElse(true, Const(1), unevaluated[int](t)), 1)
	checkValue(t, IfElse(false, unevaluated[int](t), Const(2)), 2)
}

func Test_IfDefault_01(t *testing.T) {
	checkValue(t, IfDefault(true, Const(1)), 1)
	checkValue(t, IfDefault(true, Const("abc")), "abc")
	// Otherwise, the default value is given without evaluating the branch.
	checkValue(t, IfDefault(false, unevaluated[int](t)), 0)
	checkValue(t, IfDefault(false, unevaluated[string](t)), "")
}

// ===================================================================
// Test Helpers
// ===================================================================

// Construct a lazy value which must never be invoked.
func unevaluated[T any](t *testing.T) Value[T] {
	return func() T {
		var empty T
		//
		t.Errorf("unexpected evaluation of lazy value")
		//
		return empty
	}
}

func checkValue[T comparable](t *testing.T, actual T, expected T) {
	t.Helper()
	//
	if actual != expected {
		t.Errorf("expected %v, got %v", expected, actual)
	}
}

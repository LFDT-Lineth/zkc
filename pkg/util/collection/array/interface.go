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
)

// Array provides a generice interface to an array of elements.  Typically, we
// are interested in arrays of field elements here.
type Array[T any] interface {
	fmt.Stringer
	// Return the number of bits required to store an element of this array.
	BitWidth() uint
	// Bytes returns (approximately) the number of bytes required to store the
	// data of this column.
	Bytes() uint
	// Get returns the element at the given index in this array.
	Get(uint) T
	// Returns the number of elements in this array.
	Len() uint
	// Pad returns a copy of this array padding with n zero values prepended.
	// The receiver is left unmodified.
	Pad(uint, T) Array[T]
}

// MutArray provides a generice interface to an array of elements.  Typically, we
// are interested in arrays of field elements here.
type MutArray[T any] interface {
	// Build the given array
	Build() Array[T]
	// Append new element onto the end of array producing an updated array.
	// This updates the array in place, and will panic if the given value is not
	// representable in the array.
	Append(T) MutArray[T]
	// Get returns the element at the given row in this array.
	Get(uint) T
	// Returns current height of array being built
	Height() uint
	// Set value at given row
	Set(uint, T)
}

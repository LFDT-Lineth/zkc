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
package word

// ByteWidth returns the least number of bytes required to store an element of
// the given width.
func ByteWidth(bitwidth uint) uint {
	var n = bitwidth / 8
	//
	if bitwidth%8 == 0 {
		return n
	}
	//
	return n + 1
}

// Convert a value in a given word format into a value in another word format.
// Observe that, if the given value does not fit into the target representation,
// then the outcome is undefined.
func Convert[W1 Word[W1], W2 Word[W2]](value W1) W2 {
	var element W2
	//
	if value.FitsWithin(64) {
		return element.SetUint64(value.Uint64())
	}
	//
	return element.SetBytes(value.Bytes())
}

// TrimLeadingZeros any leading zeros from this array
func TrimLeadingZeros(bytes []byte) []byte {
	// trim any leading zeros to ensure words are in a canonical form.
	for len(bytes) > 0 && bytes[0] == 0 {
		bytes = bytes[1:]
	}
	//
	return bytes
}

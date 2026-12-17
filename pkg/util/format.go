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
package util

import "fmt"

const (
	oneK = 1000
	oneM = oneK * oneK
	oneG = oneM * oneK
)

// HumanCount formats a (potentially large) count using K/M/G suffixes, matching
// the corset trace command's cell-count formatting.
func HumanCount[T uint64 | uint](total T) string {
	switch {
	case total > oneG:
		return fmt.Sprintf("%.01fG", float64(total)/oneG)
	case total > oneM:
		return fmt.Sprintf("%.01fM", float64(total)/oneM)
	case total > oneK:
		return fmt.Sprintf("%.01fK", float64(total)/oneK)
	default:
		return fmt.Sprintf("%d", total)
	}
}

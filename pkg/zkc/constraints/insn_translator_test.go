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

package constraints

import (
	"strings"
	"testing"

	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm"
)

// A sum of products is only sound as a field constraint when neither side can
// reach the field modulus.  These tests check that translation refuses any sum
// of products which could, rather than emitting an unsound constraint.

// bandwidth used throughout (that of the KoalaBear field).
const mulAddTestBandwidth = 30

func Test_ZkcUnit_MulAddBandwidth_Fits(t *testing.T) {
	// c:u14 :: z:u16 = x:u15 * y:u15 (30 bits either side)
	checkMulAddBandwidth(mulAdd([]uint{16, 14}, 1, 15, 15))
	// z:u16 = x:u8 * y:u8
	checkMulAddBandwidth(mulAdd([]uint{16}, 1, 8, 8))
}

func Test_ZkcUnit_MulAddBandwidth_ProductOverflows(t *testing.T) {
	// x:u16 * y:u15 can reach 31 bits.
	expectMulAddPanic(t, "sum of products (u31) exceeds field bandwidth (u30)", []uint{16, 14}, 1, 16, 15)
}

func Test_ZkcUnit_MulAddBandwidth_CoefficientOverflows(t *testing.T) {
	// 256 * x:u15 * y:u8 can reach 31 bits.
	expectMulAddPanic(t, "sum of products (u31) exceeds field bandwidth (u30)", []uint{16, 14}, 256, 15, 8)
}

func Test_ZkcUnit_MulAddBandwidth_TargetOverflows(t *testing.T) {
	// The sum fits, but a u16 register and a u15 carry together hold 31 bits.
	expectMulAddPanic(t, "sum of products target (u31) exceeds field bandwidth (u30)", []uint{16, 15}, 1, 8, 8)
}

// mulAdd constructs "targets = coefficient * x * y" within a function whose
// registers have the given widths, returning arguments for checkMulAddBandwidth.
func mulAdd(targets []uint, coefficient uint64, x, y uint) (*vm.BytecodeMulAdd[vm.Uint], vm.Module[vm.Uint], uint) {
	var (
		zero      vm.Uint
		registers = []vm.Register[vm.Uint]{
			vm.NewInputRegister("x", util.Some(x), zero),
			vm.NewInputRegister("y", util.Some(y), zero),
		}
		ids []vm.RegisterId
	)
	//
	for _, width := range targets {
		ids = append(ids, vm.RegisterId(len(registers)))
		registers = append(registers, vm.NewComputedRegister("t", util.Some(width), zero))
	}
	//
	code := &vm.BytecodeMulAdd[vm.Uint]{
		Targets: ids,
		Terms: []vm.BytecodeMulAddTerm[vm.Uint]{
			{Coefficient: vm.Const64[vm.Uint](coefficient), Factors: []vm.RegisterId{0, 1}},
		},
	}
	//
	return code, vm.NewBytecodeFunction("f", vm.DEFAULT_FUNCTION, registers, nil), mulAddTestBandwidth
}

func expectMulAddPanic(t *testing.T, message string, targets []uint, coefficient uint64, x, y uint) {
	t.Helper()
	//
	defer func() {
		if r := recover(); r == nil {
			t.Errorf("expected panic: %s", message)
		} else if msg, ok := r.(string); !ok || !strings.Contains(msg, message) {
			t.Errorf("unexpected panic: %v (expected: %s)", r, message)
		}
	}()
	//
	checkMulAddBandwidth(mulAdd(targets, coefficient, x, y))
}

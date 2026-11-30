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
	"math/big"
	"testing"

	"github.com/LFDT-Lineth/zkc/pkg/util/field"
	"github.com/LFDT-Lineth/zkc/pkg/util/field/bls12_377"
	"github.com/LFDT-Lineth/zkc/pkg/util/field/goldilocks"
)

// The rows of a recursive range module wider than 64 bits cannot (yet) be
// exercised end-to-end, since no field with registers that wide can be traced.
// Hence, they are checked directly here.
func Test_RangeRows_Wide(t *testing.T) {
	var (
		// 2^160 - 1, the largest value of the module's width.
		maxValue = new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 160), big.NewInt(1))
		// A value straddling the split, with bits set above bit 64 in both halves.
		mixed, _ = new(big.Int).SetString("123456789abcdef0fedcba98765432100f1e2d3c", 16)
		// 2^160, which does not fit.
		tooWide = new(big.Int).Lsh(big.NewInt(1), 160)
	)
	//
	checkRangeRows[bls12_377.Element](t, 96, 64,
		[]*big.Int{big.NewInt(0), mixed, maxValue, mixed, tooWide, big.NewInt(7), big.NewInt(0)},
		[]*big.Int{big.NewInt(0), mixed, maxValue, big.NewInt(7)})
}

func Test_RangeRows_Narrow(t *testing.T) {
	checkRangeRows[goldilocks.Element](t, 1, 31,
		[]*big.Int{big.NewInt(3), big.NewInt(0xffffffff), big.NewInt(3), big.NewInt(0x100000000), big.NewInt(0)},
		[]*big.Int{big.NewInt(3), big.NewInt(0xffffffff), big.NewInt(0)})
}

// checkRangeRows adds the given values to the rows of a range module, and
// checks that exactly the expected values are present (in order), each
// correctly destructured into halves of the given widths.
func checkRangeRows[F field.Element[F]](t *testing.T, loWidth, hiWidth uint, values, expected []*big.Int) {
	var rows = newRangeRows[F](loWidth, hiWidth)
	//
	for _, v := range values {
		rows.add(field.BigInt[F](*v))
	}
	//
	var cols = rows.build()
	//
	if cols[0].Len() != uint(len(expected)) {
		t.Fatalf("expected %d rows, got %d", len(expected), cols[0].Len())
	}
	//
	for i, v := range expected {
		var (
			value = cols[0].Get(uint(i)).BigInt()
			lo    = cols[1].Get(uint(i)).BigInt()
			hi    = cols[2].Get(uint(i)).BigInt()
			// lo + 2^loWidth * hi
			sum = new(big.Int).Add(lo, new(big.Int).Lsh(hi, loWidth))
		)
		//
		if value.Cmp(v) != 0 {
			t.Errorf("row %d: expected value 0x%s, got 0x%s", i, v.Text(16), value.Text(16))
		} else if sum.Cmp(value) != 0 {
			t.Errorf("row %d: halves 0x%s / 0x%s do not recompose to 0x%s", i, lo.Text(16), hi.Text(16), value.Text(16))
		} else if uint(lo.BitLen()) > loWidth || uint(hi.BitLen()) > hiWidth {
			t.Errorf("row %d: halves 0x%s / 0x%s exceed u%d / u%d", i, lo.Text(16), hi.Text(16), loWidth, hiWidth)
		}
	}
}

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

package gogen

import (
	"fmt"
	"math/big"

	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/bytecode"
)

// operand is a value read rendered as a Go uint64 expression, together with
// what the generator knows statically about its runtime value.  Bounds derive
// from the frame invariant that every register always satisfies its declared
// bit width (stores are checked), sharpened by the interval analysis.  Bounds
// drive whether arithmetic needs a lo/hi pair and whether a store-width check
// can be omitted.
type operand struct {
	expr string // uint64 Go expression
	// max is an inclusive upper bound on the runtime value.
	max *big.Int
	// val is the exact value when known at generation time, and nil otherwise.
	val *big.Int
}

// exact constructs an operand with a generation-time known value (< 2^64).
// The expression carries an explicit uint64 conversion: a bare literal in a
// short variable declaration (`lo, hi := 1, uint64(0)`) would type as int and
// break the bits.Add64/Sub64 chains it feeds.
func exact(v *big.Int) operand {
	return operand{expr: "uint64(" + v.String() + ")", max: v, val: v}
}

// isZero reports whether the operand is the constant zero.
func (o operand) isZero() bool { return o.val != nil && o.val.Sign() == 0 }

// operand renders a bytecode operand (register vector or constant vector) as
// one operand per element, most-significant element first — matching the limb
// order of both representations.  A constant vector may carry fewer limbs than
// the n elements the context compares against (e.g. the constant zero is an
// empty vector); it is then zero-extended at the front, mirroring the
// reference semantics (see bytecode.asBigInt).
func (g *generator[W]) operand(fn *descFunction[W], op bytecode.Operand[W], n uint) ([]operand, error) {
	if op.IsRegisterVector() {
		return g.registerOperands(fn, op.AsRegisters()), nil
	}
	//
	consts := op.AsConstants()
	if uint(len(consts)) > n {
		return nil, fmt.Errorf("gogen: constant operand has %d limbs, expected at most %d", len(consts), n)
	}

	out := make([]operand, n)
	pad := n - uint(len(consts))

	for i := range pad {
		out[i] = exact(big.NewInt(0))
	}

	for i, c := range consts {
		out[pad+uint(i)] = constOperand(c)
	}

	return out, nil
}

// registerOperand returns an operand reading a source register, bounded by the
// interval analysis (which never exceeds the declared width).  A zero bound
// means the register provably holds 0 — the value is then exact, which lets
// emitters drop dead terms.  Note that "const" (zero/one) registers read as
// plain frame values — the reference machine zero-initialises frames and never
// installs their nominal constant, so they are NOT folded to literals here
// (their interval does that, soundly, instead).
func (g *generator[W]) registerOperand(fn *descFunction[W], id regId) operand {
	bound := bigMin(g.iv.boundOf(id), widthMax(g.localRegWidth(fn, id)))

	op := operand{expr: reg(id), max: bound}
	if bound.Sign() == 0 {
		op.val = bound
	}

	return op
}

func (g *generator[W]) registerOperands(fn *descFunction[W], ids []regId) []operand {
	out := make([]operand, len(ids))

	for i, id := range ids {
		out[i] = g.registerOperand(fn, id)
	}

	return out
}

// allExact reports whether every operand has a generation-time known value.
func allExact(ops []operand) bool {
	for _, o := range ops {
		if o.val == nil {
			return false
		}
	}

	return true
}

func exprsOf(ops []operand) []string {
	out := make([]string, len(ops))
	for i, o := range ops {
		out[i] = o.expr
	}

	return out
}

// widthMax returns 2^w - 1, the largest value a w-bit register can hold.
func widthMax(w uint) *big.Int {
	max := new(big.Int).Lsh(big.NewInt(1), w)

	return max.Sub(max, big.NewInt(1))
}

// fits reports whether the bound stays within w bits (i.e. a width-w store of
// a value with this bound can never fail).
func fits(bound *big.Int, w uint) bool {
	return bound.BitLen() <= int(w)
}

// fitsU64 reports whether values with this bound fit the single-word
// representation (the pair representation covers anything up to 128 bits).
func fitsU64(bound *big.Int) bool { return bound.BitLen() <= 64 }

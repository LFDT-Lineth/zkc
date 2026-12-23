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

// fieldHelpers records which mod-P helpers the program references, so only
// those are emitted.
type fieldHelpers struct {
	add bool
	sub bool
	mul bool
}

func (f fieldHelpers) any() bool { return f.add || f.sub || f.mul }

// emitFieldOp emits the mod-P chains (executeFieldAdd/Sub/Mul) with the
// machine's prime modulus baked in as a constant.  The modulus fits 64 bits
// (see maxFieldWidth).
func (g *generator[W]) emitFieldOp(c *code, fn *descFunction[W], x *bytecode.FieldArith[W]) error {
	target := g.limbOf(fn, x.Target)
	w := target.width
	srcs := g.registerOperands(fn, x.Sources)

	konst := uintConst(x.Constant)

	pm1 := new(big.Int).Sub(g.modulus, big.NewInt(1)) // results are reduced: ≤ P-1

	var expr string

	// The mod-P helpers build on math/bits, so usesBits is set only where one is
	// actually emitted — the no-source add/mul paths store a constant directly.
	switch x.Op {
	case bytecode.OP_ADDMOD_P:
		// executeFieldAdd: val = constant; val = (val + src) mod P per source.
		// With no sources the (unreduced) constant is stored as-is.
		if len(srcs) == 0 {
			g.storeKnown(c, storeView{single: &target, total: w}, new(big.Int).SetUint64(konst))
			return nil
		}

		g.usesModP.add, g.usesBits = true, true
		expr = fmt.Sprintf("%d", konst)

		for _, s := range srcs {
			expr = fmt.Sprintf("addModP(%s, %s)", expr, s.expr)
		}
	case bytecode.OP_SUBMOD_P:
		// executeFieldSub: val = src0 - src1 - … (mod P), then always - constant
		// (mod P) — so the result is reduced even when the constant is zero.
		// With no sources the seed is the zero word.
		g.usesModP.sub, g.usesBits = true, true
		expr = "0"

		if len(srcs) > 0 {
			expr = srcs[0].expr
			for _, s := range srcs[1:] {
				expr = fmt.Sprintf("subModP(%s, %s)", expr, s.expr)
			}
		}

		expr = fmt.Sprintf("subModP(%s, %d)", expr, konst)
	case bytecode.OP_MULMOD_P:
		// executeFieldMul: val = constant; val = (val · src) mod P per source.
		// With no sources the (unreduced) constant is stored as-is.
		if len(srcs) == 0 {
			g.storeKnown(c, storeView{single: &target, total: w}, new(big.Int).SetUint64(konst))
			return nil
		}

		g.usesModP.mul, g.usesBits = true, true
		expr = fmt.Sprintf("%d", konst)

		for _, s := range srcs {
			expr = fmt.Sprintf("mulModP(%s, %s)", expr, s.expr)
		}
	default:
		return fmt.Errorf("gogen: unsupported field operation (%d)", x.Op)
	}

	g.assignSingle(c, target, operand{expr: expr, max: pm1})

	return nil
}

// emitUintToField assembles the uint sources into the native target — exactly a
// concatenation with a single native target — then reduces modulo P.  The
// reduction is elided when interval analysis proves the assembled value is
// already canonical (< P).
func (g *generator[W]) emitUintToField(c *code, fn *descFunction[W], x *bytecode.UintToField[W]) error {
	total := uint(0)

	for _, id := range x.Source {
		total += g.localRegWidth(fn, id)
	}

	if total > 64 {
		return fmt.Errorf("gogen: field-cast operand wider than 64 bits unsupported")
	}

	if err := g.emitConcat(c, fn, &bytecode.Cat[W]{Targets: []regId{x.Target}, Sources: x.Source}); err != nil {
		return err
	}
	// A uint-to-field cast is reduction modulo P.
	if g.iv.boundOf(x.Target).Cmp(g.modulus) >= 0 {
		c.linef("%s %%= %s", reg(x.Target), bigLit(g.modulus))
		g.iv.assign(x.Target, new(big.Int).Sub(g.modulus, big.NewInt(1)))
	}

	return nil
}

// emitFieldToUint distributes the native source across the uint targets — exactly
// a concatenation with a single native source.  The targets' range checks enforce
// that the (canonical) value fits.
func (g *generator[W]) emitFieldToUint(c *code, fn *descFunction[W], x *bytecode.FieldToUint[W]) error {
	return g.emitConcat(c, fn, &bytecode.Cat[W]{Targets: x.Target, Sources: []regId{x.Source}})
}

// emitModPHelpers writes the mod-P helpers (with the modulus baked in), each
// only when referenced.  Operands need not be pre-reduced: each helper reduces
// its inputs, matching word.Uint's AddMod/SubMod/MulMod (big.Int Mod yields a
// result in [0, P)).
func (g *generator[W]) emitModPHelpers(c *code) {
	if !g.usesModP.any() {
		return
	}

	c.commentf("===============================================================================")
	c.commentf("Field Arithmetic Helpers")
	c.commentf("===============================================================================")

	c.linef("const modP = %s // the machine's prime modulus", bigLit(g.modulus))
	c.line("")

	if g.usesModP.add {
		c.line("func addModP(a, b uint64) uint64 {")
		c.line("s, carry := bits.Add64(a%modP, b%modP, 0)")
		c.line("if carry != 0 || s >= modP {")
		c.line("s -= modP")
		c.line("}")
		c.line("return s")
		c.line("}")
		c.line("")
	}

	if g.usesModP.sub {
		c.line("func subModP(a, b uint64) uint64 {")
		c.line("d, borrow := bits.Sub64(a%modP, b%modP, 0)")
		c.line("if borrow != 0 {")
		c.line("d += modP")
		c.line("}")
		c.line("return d")
		c.line("}")
		c.line("")
	}

	if g.usesModP.mul {
		// The high product word is below modP (operands are reduced), which is
		// exactly bits.Div64's precondition.
		c.line("func mulModP(a, b uint64) uint64 {")
		c.line("hi, lo := bits.Mul64(a%modP, b%modP)")
		c.line("_, rem := bits.Div64(hi, lo, modP)")
		c.line("return rem")
		c.line("}")
		c.line("")
	}
}

// vectorWidth is the total bit width of a register vector.
func (g *generator[W]) vectorWidth(fn *descFunction[W], vec bytecode.RegisterVector) uint {
	var total uint

	for _, id := range vec.Registers() {
		total += g.localRegWidth(fn, id)
	}

	return total
}

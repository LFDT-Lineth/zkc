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
	"strings"

	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/bytecode"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/descriptor"
)

// Arithmetic is exact up to 128 bits (the widest supported machine word, see
// maxBandwidth) and the only failure point is the store, where the value must
// fit the target register(s).
// Every source and target register is a single uint64 (≤64 bits); the
// generator picks a representation per result from the static bound of its
// operands:
//
//   - bound < 2^64: a single uint64 Go expression;
//   - otherwise (up to 2^128): a lo/hi pair built with math/bits;
//   - beyond 2^128: a clean "unsupported" error.

// emitArith dispatches the ARITH operations (the vector-target instructions).
func (g *generator[W]) emitArith(c *code, fn *descFunction[W], x *bytecode.Arith[W]) error {
	store := g.buildStore(fn, x.Target)
	srcs := g.registerOperands(fn, x.Source)

	switch x.Op {
	case bytecode.OP_ADD:
		konst := constOperand(x.Constant)

		return g.emitAdd(c, srcs, konst, store)
	case bytecode.OP_SUB:
		if len(srcs) == 0 {
			return fmt.Errorf("gogen: SUB with no sources unsupported")
		}

		// The source-derived width in which the subtraction is performed: on
		// underflow the value wraps modulo 2^width, which is what places the
		// borrow bit of a subtract-with-borrow into the top target limb.  This
		// uses the declared register widths (not the interval-sharpened
		// bounds), exactly as the reference interpreter encodes it.
		wrap := descriptor.CalculateSubBitwidth(x.Source, x.Constant, fn).Unwrap()
		// All SUB encodings now widen arithmetic to the target width, matching
		// the unified interpreter semantics.
		wrap = max(wrap, store.total)

		return g.emitSub(c, srcs, x.Constant, store, wrap)
	case bytecode.OP_CSUB:
		konst := constOperand(x.Constant)

		wrap := descriptor.CalculateCSubBitwidth(x.Source, x.Constant, x.Bitwidth, fn).Unwrap()
		// Same widening as SUB: the arithmetic width is at least the target width.
		wrap = max(wrap, store.total)

		return g.emitCSub(c, srcs, konst, store, wrap)
	case bytecode.OP_MUL:
		return g.emitMul(c, srcs, x.Constant, store)
	default:
		return fmt.Errorf("gogen: unsupported arithmetic operation (%d)", x.Op)
	}
}

// emitAdd emits `target = const + Σ sources` (executeAdd: exact sum, then the
// store decides).  Constant-zero terms add nothing and are dropped.
func (g *generator[W]) emitAdd(c *code, srcs []operand, konst operand, store storeView) error {
	terms := []operand{}
	if !konst.isZero() {
		terms = append(terms, konst)
	}

	for _, s := range srcs {
		if !s.isZero() {
			terms = append(terms, s)
		}
	}
	// Exact operands fold at generation time (also covers the no-source case).
	if allExact(terms) {
		sum := big.NewInt(0)
		for _, t := range terms {
			sum.Add(sum, t.val)
		}

		g.storeKnown(c, store, sum)

		return nil
	}

	bound := big.NewInt(0)
	for _, t := range terms {
		bound.Add(bound, t.max)
	}

	if fitsU64(bound) {
		if len(terms) == 1 {
			g.storeValue(c, store, terms[0])
			return nil
		}

		g.storeValue(c, store, operand{expr: strings.Join(exprsOf(terms), " + "), max: bound})

		return nil
	}

	// A bound above 2^128 is fine as long as the target is ≤128 bits: the pair
	// accumulation computes the result modulo 2^128 and storePair applies the
	// target's own width check.  Only a target wider than the pair itself is
	// genuinely unrepresentable.
	if store.total > 128 {
		return fmt.Errorf("gogen: addition target wider than 128 bits (unsupported)")
	}
	// Pair accumulation: carries land in hi rather than trapping.
	g.usesBits = true

	c.block(func() {
		first, second := terms[0], terms[1]
		if len(terms) == 2 {
			c.linef("lo, hi := bits.Add64(%s, %s, 0)", first.expr, second.expr)
			g.storePair(c, store, bound)

			return
		}

		c.linef("lo, hi := %s, uint64(0)", first.expr)
		c.line("var c uint64")

		for _, t := range terms[1:] {
			c.linef("lo, c = bits.Add64(lo, %s, 0)", t.expr)
			c.line("hi += c")
		}

		g.storePair(c, store, bound)
	})

	return nil
}

// emitCSub emits `target = const - sources[0] - sources[1] - …`.
// The constant is the minuend, including when it is zero.
func (g *generator[W]) emitCSub(c *code, srcs []operand, konst operand, store storeView, wrap uint) error {
	var zero W
	// emitSub subtracts srcs[1:] and a non-zero trailing constant from srcs[0].
	// A zero trailing constant adds no further subtrahend, so this is
	// const - every source, wrapped modulo 2^wrap.
	return g.emitSub(c, append([]operand{konst}, srcs...), zero, store, wrap)
}

// emitSub emits `target = sources[0] - sources[1] - … - const`, matching
// executeSub_nm: the subtrahends and constant accumulate into a single value
// which is subtracted in one step, and a negative result wraps modulo 2^wrap
// (subtract-with-borrow) rather than trapping.  A wrapped value that exceeds
// the target's total width still fails at the store, exactly as StoreAcross
// does in the interpreter.
func (g *generator[W]) emitSub(c *code, srcs []operand, konst W, store storeView, wrap uint) error {
	minuend := srcs[0]

	// Subtracting a provable zero never underflows and changes nothing.
	subtrahends := make([]operand, 0, len(srcs)-1)
	for _, s := range srcs[1:] {
		if !s.isZero() {
			subtrahends = append(subtrahends, s)
		}
	}

	kVal := konst.BigInt()
	kZero := kVal.Sign() == 0

	if len(subtrahends) == 0 && kZero {
		g.storeValue(c, store, minuend)
		return nil
	}
	// The wrapped result occupies up to wrap bits, which must stay within the
	// pair representation.
	if wrap > 128 {
		return fmt.Errorf("gogen: subtraction wrap width %d exceeds 128 bits (unsupported)", wrap)
	}

	bound := widthMax(wrap)

	if minuend.val != nil && allExact(subtrahends) {
		val := new(big.Int).Set(minuend.val)
		for _, s := range subtrahends {
			val.Sub(val, s.val)
		}

		val.Sub(val, kVal)

		if val.Sign() < 0 {
			// Wrap modulo 2^wrap (subtract-with-borrow).
			val.Add(val, new(big.Int).Lsh(big.NewInt(1), wrap))
		}

		g.storeKnown(c, store, val)

		return nil
	}
	// The subtrahends accumulate before the subtraction, so their sum must be
	// representable as a pair.
	sumBound := new(big.Int).Set(kVal)
	for _, s := range subtrahends {
		sumBound.Add(sumBound, s.max)
	}

	if sumBound.BitLen() > 128 {
		return fmt.Errorf("gogen: subtraction subtrahend sum exceeds 128 bits (unsupported)")
	}

	g.usesBits = true

	if fitsU64(sumBound) && wrap <= 64 {
		terms := exprsOf(subtrahends)
		if !kZero {
			terms = append(terms, exact(kVal).expr)
		}
		// Narrow path: one Sub64, masking the wrapped value on borrow.
		c.block(func() {
			c.linef("v, borrow := bits.Sub64(%s, %s, 0)", minuend.expr, strings.Join(terms, " + "))
			c.line("if borrow != 0 {")
			c.linef("v &= 1<<%d - 1", wrap)
			c.line("}")

			g.storeNamed(c, store, operand{expr: "v", max: bound})
		})

		return nil
	}
	// Pair path: accumulate the subtrahends into a pair, subtract limb-wise,
	// and mask the pair down to wrap bits when the subtraction borrows.

	// NOTE: the constant of a subtraction can exceed the 64-bit register width
	// since, as a known issue (see #2342), register splitting does not split a
	// subtraction whose sources are unsplit and whose target spans the
	// bandwidth.  Hence, the constant is unpacked into its low and high limbs
	// (rather than asserted to fit a uint64).
	kLo, kHi := u128Limbs(konst)

	c.block(func() {
		if !kZero {
			c.linef("alo, ahi := %s, %s", u64Lit(kLo), u64Lit(kHi))

			if len(subtrahends) > 0 {
				c.line("var c uint64")

				for _, s := range subtrahends {
					c.linef("alo, c = bits.Add64(alo, %s, 0)", s.expr)
					c.line("ahi += c")
				}
			}
		} else {
			c.linef("alo, ahi := %s, uint64(0)", subtrahends[0].expr)

			if len(subtrahends) > 1 {
				c.line("var c uint64")

				for _, s := range subtrahends[1:] {
					c.linef("alo, c = bits.Add64(alo, %s, 0)", s.expr)
					c.line("ahi += c")
				}
			}
		}

		c.linef("lo, b := bits.Sub64(%s, alo, 0)", minuend.expr)
		c.line("hi, b := bits.Sub64(0, ahi, b)")

		if wrap < 128 {
			c.line("if b != 0 {")

			switch {
			case wrap < 64:
				c.linef("lo &= 1<<%d - 1", wrap)
				c.line("hi = 0")
			case wrap == 64:
				c.line("hi = 0")
			default:
				c.linef("hi &= 1<<%d - 1", wrap-64)
			}

			c.line("}")
		} else {
			c.line("_ = b")
		}

		g.storePair(c, store, bound)
	})

	return nil
}

// emitMul emits `target = const · Π sources` (executeMul: exact product, then
// the store decides).  The constant leads the factor list, matching the
// oracle's evaluation order, and is dropped when it is the identity.
func (g *generator[W]) emitMul(c *code, srcs []operand, konst W, store storeView) error {
	kVal := konst.BigInt()
	// A zero factor (or all-exact factors) folds at generation time.
	bound := new(big.Int).Set(kVal)
	exactVal := new(big.Int).Set(kVal)

	for _, f := range srcs {
		bound.Mul(bound, f.max)

		if exactVal != nil && f.val != nil {
			exactVal.Mul(exactVal, f.val)
		} else {
			exactVal = nil
		}
	}

	if bound.Sign() == 0 {
		exactVal = big.NewInt(0)
	}

	if exactVal != nil {
		g.storeKnown(c, store, exactVal)
		return nil
	}
	// Drop exact-one factors (multiplicative identity); zero factors were
	// handled above, so what remains are genuine runtime factors.
	regTerms := make([]operand, 0, len(srcs))
	for _, f := range srcs {
		if f.val == nil || f.val.Cmp(big.NewInt(1)) != 0 {
			regTerms = append(regTerms, f)
		}
	}

	kIsOne := kVal.Cmp(big.NewInt(1)) == 0
	if kIsOne && len(regTerms) == 1 {
		g.storeValue(c, store, operand{expr: regTerms[0].expr, max: bound})
		return nil
	}

	if fitsU64(bound) {
		// A bound below 2^64 forces the constant narrow as well.
		terms := regTerms
		if !kIsOne {
			terms = append([]operand{exact(kVal)}, regTerms...)
		}

		g.storeValue(c, store, operand{expr: strings.Join(exprsOf(terms), " * "), max: bound})

		return nil
	}

	// As with addition, a bound above 2^128 is fine when the target is ≤128
	// bits: the low 128 bits of the product are computed exactly (cross-term
	// carries into hi wrap modulo 2^64, which is correct for a 128-bit result)
	// and storePair applies the target's width check.  Only a wider target is
	// unrepresentable in the lo/hi pair.
	if store.total > 128 {
		return fmt.Errorf("gogen: multiplication target wider than 128 bits (unsupported)")
	}

	g.usesBits = true

	k := uintConst(konst)

	c.block(func() {
		var rest []operand
		// Seed the running pair with the first product.
		if kIsOne {
			c.linef("hi, lo := bits.Mul64(%s, %s)", regTerms[0].expr, regTerms[1].expr)
			rest = regTerms[2:]
		} else {
			c.linef("hi, lo := bits.Mul64(%s, %s)", u64Lit(k), regTerms[0].expr)

			rest = regTerms[1:]
		}

		for i, f := range rest {
			assign := "="
			if i == 0 {
				assign = ":="
			}

			c.linef("hi2, lo2 %s bits.Mul64(lo, %s)", assign, f.expr)
			c.linef("hi = hi*%s + hi2", f.expr)
			c.line("lo = lo2")
		}

		g.storePair(c, store, bound)
	})

	return nil
}

// emitMulAdd emits `targets = Σ (coefficient · Π registers)`.
//
// The sum is accumulated in a lo/hi pair of uint64s.
func (g *generator[W]) emitMulAdd(c *code, fn *descFunction[W], x *bytecode.MulAdd[W]) error {
	store := g.buildStore(fn, x.Targets)
	if store.total > 128 {
		return fmt.Errorf("gogen: sum of products target wider than 128 bits (unsupported)")
	}

	type mulAddTerm struct {
		coeff   W
		factors []operand
	}

	var (
		bound = big.NewInt(0)
		terms []mulAddTerm
	)

	for _, t := range x.Terms {
		srcs := g.registerOperands(fn, t.Factors)

		max := new(big.Int).Set(t.Coefficient.BigInt())
		for _, f := range srcs {
			max.Mul(max, f.max)
		}
		// A term with a zero factor contributes nothing.
		if max.Sign() != 0 {
			terms = append(terms, mulAddTerm{coeff: t.Coefficient, factors: srcs})

			bound.Add(bound, max)
		}
	}

	if !fits(bound, 128) {
		return fmt.Errorf("gogen: sum of products bound u%d exceeds 128 bits",
			bound.BitLen())
	}

	if len(terms) == 0 {
		g.storeKnown(c, store, big.NewInt(0))
		return nil
	}

	g.usesBits = true

	c.block(func() {
		c.line("var lo, hi uint64")

		for _, term := range terms {
			// NOTE: muladd coefficient's can exceed register width (unlike for
			// other bytecodes).
			kLo, kHi := u128Limbs(term.coeff)

			var rest []operand

			c.line("{")

			if kHi == 0 && kLo == 1 && len(term.factors) > 0 {
				c.linef("tl, th := %s, uint64(0)", term.factors[0].expr)
				rest = term.factors[1:]
			} else {
				c.linef("tl, th := %s, %s", u64Lit(kLo), u64Lit(kHi))

				rest = term.factors
			}

			for i, f := range rest {
				c.linef("p%dh, p%dl := bits.Mul64(tl, %s)", i, i, f.expr)
				c.linef("th = th*%s + p%dh", f.expr, i)
				c.linef("tl = p%dl", i)
			}

			c.line("var cy uint64")
			c.line("lo, cy = bits.Add64(lo, tl, 0)")
			c.line("hi += th + cy")
			c.line("}")
		}

		g.storePair(c, store, bound)
	})

	return nil
}

// emitDivMod emits DIV / REM / divmod (executeDiv/Rem): a zero divisor fails,
// otherwise each present target receives the plain Go quotient / remainder.
func (g *generator[W]) emitDivMod(c *code, fn *descFunction[W], x *bytecode.DivMod[W]) error {
	lhs := g.registerOperand(fn, x.Dividend)

	var rhs operand

	if x.Divisor.IsConstant() {
		rhs = constOperand(x.Divisor.AsConstant())
	} else {
		rhs = g.registerOperand(fn, x.Divisor.AsRegister())
	}

	switch {
	case rhs.isZero():
		c.linef("fail(%q) // divisor is the constant zero", "division by zero")
		return nil
	case rhs.val == nil:
		c.linef("if %s == 0 {", rhs.expr)
		c.line(`fail("division by zero")`)
		c.line("}")
	}

	quotient := g.limbOf(fn, x.Quotient)

	g.assignSingle(c, quotient, operand{expr: fmt.Sprintf("%s / %s", lhs.expr, rhs.expr), max: lhs.max})

	remainder := g.limbOf(fn, x.Remainder)

	// The remainder is below the divisor (and never above the dividend).
	bound := bigMin(lhs.max, new(big.Int).Sub(rhs.max, big.NewInt(1)))
	g.assignSingle(c, remainder, operand{expr: fmt.Sprintf("%s %% %s", lhs.expr, rhs.expr), max: bound})

	return nil
}

// emitConcat emits a CAT (`tn::…::t0 = sn::…::s0`): the sources pack into one
// value with sources[0] in the least-significant bits (executeCat), which is
// then stored across the (possibly multi-limb) target.  Widths are the
// declared register widths, and each source is known to fit its width.
func (g *generator[W]) emitConcat(c *code, fn *descFunction[W], x *bytecode.Cat[W]) error {
	store := g.buildStore(fn, x.Targets)

	srcs := make([]operand, len(x.Sources))
	widths := make([]uint, len(x.Sources))
	total := uint(0)

	for i, id := range x.Sources {
		o := g.registerOperand(fn, id)
		w := g.localRegWidth(fn, id)

		srcs[i] = o
		widths[i] = w
		total += w
	}
	// A single source moves across unchanged: storeValue distributes it, using
	// its interval bound (tighter than widthMax(total)).
	if len(srcs) == 1 {
		g.storeValue(c, store, srcs[0])
		return nil
	}

	bound := widthMax(total)

	if allExact(srcs) {
		val := big.NewInt(0)
		for i := len(srcs) - 1; i >= 0; i-- {
			val.Lsh(val, widths[i])
			val.Or(val, srcs[i].val)
		}

		g.storeKnown(c, store, val)

		return nil
	}

	if total <= 64 {
		// Single expression: fold sources MSB-first, sources[0] lowest.
		expr := srcs[len(srcs)-1].expr
		for i := len(srcs) - 2; i >= 0; i-- {
			expr = fmt.Sprintf("(%s<<%d | %s)", expr, widths[i], srcs[i].expr)
		}

		g.storeValue(c, store, operand{expr: expr, max: bound})

		return nil
	}

	if total > 128 {
		return fmt.Errorf("gogen: concatenation of %d bits exceeds 128 bits (unsupported)", total)
	}

	c.block(func() {
		last := srcs[len(srcs)-1]
		c.linef("lo, hi := %s, uint64(0)", last.expr)

		for i := len(srcs) - 2; i >= 0; i-- {
			w := widths[i]

			if w == 64 {
				c.line("hi = lo")
				c.linef("lo = %s", srcs[i].expr)
			} else {
				c.linef("hi = hi<<%d | lo>>%d", w, 64-w)
				c.linef("lo = lo<<%d | %s", w, srcs[i].expr)
			}
		}

		g.storePair(c, store, bound)
	})

	return nil
}

// ===========================================================================
// Stores (mirroring the interpreter's storeAcross)
// ===========================================================================

// limb identifies a target register and its bit width (always ≤ 64).
type limb struct {
	id    regId
	reg   string // Go local name, e.g. "r3"
	width uint
}

func (g *generator[W]) limbOf(rmap descriptor.RegisterMap[W], id regId) limb {
	return limb{id: id, reg: reg(id), width: g.localRegWidth(rmap, id)}
}

// storeView models a store target: exactly one of single / limbs is set.  A
// multi-register target receives the value distributed lowest-register-first
// (least significant limb first), per storeAcross.
type storeView struct {
	single *limb
	limbs  []limb
	total  uint // total bit width across all target registers
}

// buildStore translates a target register vector into a storeView.
func (g *generator[W]) buildStore(rmap descriptor.RegisterMap[W], regs []regId) storeView {
	if len(regs) == 1 {
		l := g.limbOf(rmap, regs[0])

		return storeView{single: &l, total: l.width}
	}

	limbs := make([]limb, len(regs))
	total := uint(0)

	for i, id := range regs {
		limbs[i] = g.limbOf(rmap, id)
		total += limbs[i].width
	}

	return storeView{limbs: limbs, total: total}
}

// storeValue is the store entry point for a narrow (≤64-bit) value: it
// dispatches on the value's form (exact / expression) and the target's shape.
func (g *generator[W]) storeValue(c *code, store storeView, op operand) {
	if op.val != nil {
		g.storeKnown(c, store, op.val)
		return
	}

	if store.single != nil {
		g.assignSingle(c, *store.single, op)
		return
	}

	c.block(func() {
		c.linef("v := %s", op.expr)
		g.storeNamed(c, store, operand{expr: "v", max: op.max})
	})
}

// assignSingle stores a uint64 value into a single register, width-checked.
func (g *generator[W]) assignSingle(c *code, l limb, op operand) {
	c.linef("%s = uint64(%s)", l.reg, op.expr)
	g.checkWidth(c, operand{expr: l.reg, max: op.max}, l.width)
	g.iv.assign(l.id, op.max)
}

// storeNamed distributes an already-named uint64 variable into the target.
// The variable is consumed (shifted) by a multi-register store.
func (g *generator[W]) storeNamed(c *code, store storeView, op operand) {
	if store.single != nil {
		g.assignSingle(c, *store.single, op)
		return
	}

	v := op.expr
	rest := new(big.Int).Set(op.max) // bound of the not-yet-distributed bits

	for i, l := range store.limbs {
		if l.width < 64 {
			c.linef("%s = %s & (1<<%d - 1)", l.reg, v, l.width)
		} else {
			c.linef("%s = %s", l.reg, v)
		}

		g.iv.assign(l.id, rest)
		rest.Rsh(rest, l.width)
		// The shift after the last limb only matters for the leftover check.
		if i < len(store.limbs)-1 || !fits(op.max, store.total) {
			c.linef("%s >>= %d", v, l.width)
		}
	}

	if !fits(op.max, store.total) {
		c.linef("if %s != 0 {", v)
		c.linef("fail(%q)", widthFailMsg(store.total))
		c.line("}")
	}
}

// storeKnown stores a generation-time known value: limbs become literals and
// the width check resolves statically.
func (g *generator[W]) storeKnown(c *code, store storeView, val *big.Int) {
	if store.single != nil {
		l := *store.single
		if !fits(val, l.width) {
			c.linef("fail(%q) // %s never fits u%d", widthFailMsg(l.width), bigLit(val), l.width)
			return
		}

		c.linef("%s = %s", l.reg, bigLit(val))
		g.iv.assign(l.id, val)

		return
	}

	rest := new(big.Int).Set(val)
	for _, l := range store.limbs {
		piece := slice(rest, l.width)
		c.linef("%s = %s", l.reg, bigLit(piece))
		g.iv.assign(l.id, piece)
		rest.Rsh(rest, l.width)
	}

	if rest.Sign() != 0 {
		c.linef("fail(%q) // constant value exceeds the target width", widthFailMsg(store.total))
	}
}

// storePair distributes a lo/hi pair (named exactly `lo` and `hi`, in scope)
// across the target, mirroring storeAcross over a 128-bit value.
func (g *generator[W]) storePair(c *code, store storeView, bound *big.Int) {
	checked := !fits(bound, store.total)

	if store.single != nil {
		l := *store.single
		w := l.width

		switch {
		case w == 64 && checked:
			c.line("if hi != 0 {")
			c.linef("fail(%q)", widthFailMsg(w))
			c.line("}")
		case w < 64:
			c.linef("if hi != 0 || lo >= 1<<%d {", w)
			c.linef("fail(%q)", widthFailMsg(w))
			c.line("}")
		}

		c.linef("%s = lo", l.reg)
		g.iv.assign(l.id, bound)

		return
	}

	rest := new(big.Int).Set(bound)

	for i, l := range store.limbs {
		last := i == len(store.limbs)-1

		if l.width < 64 {
			c.linef("%s = lo & (1<<%d - 1)", l.reg, l.width)
		} else {
			c.linef("%s = lo", l.reg)
		}

		g.iv.assign(l.id, rest)
		rest.Rsh(rest, l.width)

		if last && !checked {
			break
		}

		if l.width == 64 {
			c.line("lo, hi = hi, 0")
		} else {
			c.linef("lo = lo>>%d | hi<<%d", l.width, 64-l.width)
			c.linef("hi >>= %d", l.width)
		}
	}

	if checked {
		c.line("if lo|hi != 0 {")
		c.linef("fail(%q)", widthFailMsg(store.total))
		c.line("}")
	}
}

// slice returns the low w bits of v (a fresh value).
func slice(v *big.Int, w uint) *big.Int {
	mask := new(big.Int).Lsh(big.NewInt(1), w)
	mask.Sub(mask, big.NewInt(1))

	return mask.And(mask, v)
}

// bigLit renders a non-negative big integer as a Go literal (hex past 9 for
// readability).
func bigLit(v *big.Int) string {
	if v.BitLen() <= 3 {
		return v.String()
	}

	return "0x" + v.Text(16)
}

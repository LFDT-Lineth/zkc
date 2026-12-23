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
	"strings"

	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/bytecode"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/word"
)

// emitCall emits a Go call to the callee function: arguments are width-checked
// against the callee's input registers, and returns are width-checked against
// the caller's target registers.  Checks the bounds prove dead are omitted, so
// the common case is a plain Go call.  A self tail call is lowered as a jump
// back to the function entry instead, since Go performs no tail-call
// optimisation.
func (g *generator[W]) emitCall(c *code, fn *descFunction[W], x *bytecode.Call[W]) error {
	callee, ok := g.funcByID[uint(x.Target)]
	if !ok {
		return fmt.Errorf("gogen: CALL to non-function module id %d", x.Target)
	}

	calleeInputs := callee.Inputs()
	if len(x.Arguments) != len(calleeInputs) {
		return fmt.Errorf("gogen: CALL argument count mismatch (%d vs %d) for %q",
			len(x.Arguments), len(calleeInputs), callee.Name())
	}
	// A call may take FEWER returns than the callee has outputs: the return
	// copies happen per call.Returns entry, silently discarding trailing outputs.
	if len(x.Returns) > int(callee.NumOutputs()) {
		return fmt.Errorf("gogen: CALL return count mismatch (%d vs %d) for %q",
			len(x.Returns), callee.NumOutputs(), callee.Name())
	}

	args := g.registerOperands(fn, x.Arguments)
	// Argument width checks against the callee parameter widths.
	argExprs := make([]string, 0, len(args))

	for i, arg := range args {
		in := calleeInputs[i]
		// A native (field-element) parameter is a single uint64 passed as-is:
		// field values need no width check (cf. the interpreter, which copies
		// them raw into the callee frame).
		if !in.IsNative() {
			g.checkWidth(c, arg, in.Bitwidth().Unwrap())
		}

		argExprs = append(argExprs, arg.expr)
	}

	// A self tail call (call! to the enclosing function) becomes a jump back to
	// the entry label: parameters are rebound in one tuple assignment (every
	// right-hand side is evaluated before any store, so shuffles are safe) and
	// locals are re-zeroed by re-executing their declarations, mirroring the
	// interpreter's frame reuse (TAILCALL_n) — the native stack stays flat.
	// The width checks above keep the rebound parameters within their declared
	// widths, so the function-entry interval state already covers the back edge.
	if x.Never && callee == fn && !g.cur.isBoot {
		params := []string{}

		for i := range calleeInputs {
			l := g.limbOf(fn, regId(i))
			params = append(params, l.reg)
		}

		if len(params) > 0 {
			c.linef("%s = %s", strings.Join(params, ", "), strings.Join(argExprs, ", "))
		}

		c.line("goto entry")

		g.cur.tailLoop = true
		g.iv.endOfFlow()

		return nil
	}

	call := fmt.Sprintf("%s(%s)", goFuncName(callee), strings.Join(argExprs, ", "))
	if callee.NumOutputs() == 0 {
		c.line(call)
		return nil
	}
	// Map each taken return onto its caller target; trailing outputs are
	// discarded below.  The plain tuple assignment applies only when every
	// taken return needs no width check; anything else routes through
	// block-scoped temporaries and storeValue.  A discarded (DISCARD) return
	// binds nothing: it becomes a blank at its tuple position.
	type ret struct {
		target   limb
		outWidth uint
		bound    bool
	}

	rets := make([]ret, len(x.Returns))
	direct := true

	for i, target := range x.Returns {
		// A native (field-element) output is a single uint64 result.
		ow := localWidthOf(callee.Register(calleeOutput(callee, i)))

		if target == bytecode.DISCARD {
			rets[i] = ret{outWidth: ow}
			continue
		}

		l := g.limbOf(fn, target)
		rets[i] = ret{target: l, outWidth: ow, bound: true}
		// A surviving width check forces the temp path.
		if ow > l.width {
			direct = false
		}
	}
	// Discarded trailing outputs become blanks.
	discards := make([]string, int(callee.NumOutputs())-len(x.Returns))
	for i := range discards {
		discards[i] = "_"
	}

	if direct {
		targets := make([]string, 0, len(rets))

		for _, r := range rets {
			if !r.bound {
				targets = append(targets, "_")
				continue
			}

			targets = append(targets, r.target.reg)
			g.iv.assign(r.target.id, widthMax(r.outWidth))
		}

		c.linef("%s = %s", strings.Join(append(targets, discards...), ", "), call)

		return nil
	}

	c.block(func() {
		tmps := make([]string, 0, len(rets))
		vals := make([]operand, len(rets))

		for i, r := range rets {
			if !r.bound {
				tmps = append(tmps, "_")
				continue
			}

			lo := fmt.Sprintf("t%d", i)
			vals[i] = operand{expr: lo, max: widthMax(r.outWidth)}
			tmps = append(tmps, lo)
		}

		c.linef("%s := %s", strings.Join(append(tmps, discards...), ", "), call)

		for i, r := range rets {
			if !r.bound {
				continue
			}

			g.storeValue(c, storeView{single: &rets[i].target, total: r.target.width}, vals[i])
		}
	})

	return nil
}

// calleeOutput returns the register id of the callee's i-th output register
// (outputs follow inputs in the register file).
func calleeOutput[W word.Word[W]](callee *descFunction[W], i int) regId {
	return regId(callee.NumInputs() + uint(i))
}

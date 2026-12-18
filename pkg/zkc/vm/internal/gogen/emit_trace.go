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

	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/descriptor"
)

func (g *generator[W]) emitTracePoint(c *code, fn *descFunction[W]) error {
	var name = sanitize(fn.Name())
	//
	c.commentf("Tracepoint")
	//
	c.linef("tdata_%s = append(tdata_%s, trow_%s {", name, name, name)
	// Iterate all registers
	for i, r := range fn.Registers() {
		var (
			l, err = g.limbOf(fn, regId(i))
			dt     = g.dataTypeOf(r)
		)
		// Sanity check errors
		if err != nil {
			return err
		}
		//
		c.linef("%s(%s), // %s ", dt, l.lo(), r.Name().String())
	}
	//
	c.line("})")
	//
	return nil
}

func (g *generator[W]) emitTraceWriter(c *code) error {
	c.line("func writeTrace() {")
	// Emit data types
	for _, m := range g.program.Modules() {
		if f, ok := m.(*descFunction[W]); ok {
			if err := g.emitFunctionTraceWriter(c, f); err != nil {
				return err
			}
		}
	}
	//
	c.line("}")
	//
	return nil
}

func (g *generator[W]) emitFunctionTraceWriter(c *code, fn *descFunction[W]) error {
	var name = sanitize(fn.Name())
	c.linef("fmt.Printf(\"Function %s has %%d lines.\\n\", len(tdata_%s))", name, name)
	//
	return nil
}

func (g *generator[W]) emitTraceTypes(c *code) error {
	if !g.config.tracing {
		return nil
	}
	//
	c.commentf("===============================================================================")
	c.commentf("Tracing")
	c.commentf("===============================================================================")
	// Emit data types
	for _, m := range g.program.Modules() {
		if f, ok := m.(*descFunction[W]); ok {
			if err := g.emitFunctionTraceTypes(c, f); err != nil {
				return err
			}
		}
	}
	// Emit global variavbles
	for _, m := range g.program.Modules() {
		if f, ok := m.(*descFunction[W]); ok {
			g.emitFunctionTraceVars(c, f)
		}
	}
	//
	return nil
}

func (g *generator[W]) emitFunctionTraceTypes(c *code, fn *descFunction[W]) error {
	var name = sanitize(fn.Name())
	//
	c.linef("// trace row for function \"%s\"", fn.Name())
	c.linef("type trow_%s struct {", name)
	// Iterate all registers
	for i, r := range fn.Registers() {
		var (
			l, err = g.limbOf(fn, regId(i))
			dt     = g.dataTypeOf(r)
		)
		// Sanity check errors
		if err != nil {
			return err
		}
		//
		c.linef("%s %s // %s ", l.lo(), dt, r.Name().String())
	}
	//
	c.line("}")
	c.line("")
	//
	return nil
}

func (g *generator[W]) emitFunctionTraceVars(c *code, fn *descFunction[W]) {
	var name = sanitize(fn.Name())
	c.linef("// trace data for function \"%s\"", fn.Name())
	c.linef("var tdata_%s []trow_%s", name, name)
}

func (g *generator[W]) dataTypeOf(r descriptor.Register[W]) string {
	var (
		fieldWidth = g.program.Field().BitLen()
		bitwidth   = r.Bitwidth().UnwrapOr(fieldWidth)
	)
	// Determine appropriate go type
	switch {
	case bitwidth <= 8:
		return "uint8"
	case bitwidth <= 16:
		return "uint16"
	case bitwidth <= 32:
		return "uint32"
	case bitwidth <= 64:
		return "uint64"
	default:
		panic(fmt.Sprintf("unsupported bitwidth: u%d", bitwidth))
	}
}

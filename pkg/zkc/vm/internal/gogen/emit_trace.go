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
	if g.config.json {
		g.emitJsonTraceWriter(c)
	} else {
		g.emitBinaryTraceWriter(c)
	}
	//
	//
	return nil
}

func (g *generator[W]) emitJsonTraceWriter(c *code) {
	c.line("func writeTrace() {")
	c.linef("enc := map[string][]string{}")
	// Write out calls
	for _, m := range g.program.Modules() {
		if f, ok := m.(*descFunction[W]); ok {
			var name = sanitize(f.Name())
			c.linef("writeTrace_%s(enc)", name)
		}
	}
	//
	c.commentf("write JSON to stdout")
	c.line("if err := json.NewEncoder(os.Stdout).Encode(enc); err != nil {")
	c.line("exit(\"encode: %s\\n\", err)")
	c.line("}")
	c.line("}")
	// Write function specific writers
	for _, m := range g.program.Modules() {
		if f, ok := m.(*descFunction[W]); ok {
			g.emitJsonTraceModuleWriter(c, f)
		}
	}
}

func (g *generator[W]) emitJsonTraceModuleWriter(c *code, f *descFunction[W]) {
	var name = sanitize(f.Name())
	c.linef("func writeTrace_%s(enc map[string][]string) {", name)
	// Declare variables
	for i := range f.Registers() {
		c.linef("var r%d = make([]string,len(tdata_%s))", i, name)
	}
	//
	c.commentf("convert row values into strings")
	// Write out values
	c.linef("for i, row := range tdata_%s {", name)
	//
	for i := range f.Registers() {
		c.linef("r%d[i] = fmt.Sprintf(\"0x%%x\", row.r%d)", i, i)
	}
	//
	c.line("}")
	// Assign variables
	for i, r := range f.Registers() {
		c.linef("enc[\"%s.%s\"] = r%d", name, sanitize(r.Name().String()), i)
	}
	//
	c.line("}")
}

func (g *generator[W]) emitBinaryTraceWriter(c *code) {
	c.line("func writeTrace() {")
	// FIXME: for now, the binary trace writer simply emits line counts.
	for _, m := range g.program.Modules() {
		if f, ok := m.(*descFunction[W]); ok {
			var name = sanitize(f.Name())
			c.linef("fmt.Printf(\"Function %s has %%d lines.\\n\", len(tdata_%s))", name, name)
		}
	}
	//
	c.line("}")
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
	for _, mod := range g.program.Modules() {
		if f, ok := mod.(*descriptor.Function[W]); ok {
			if err := g.emitFunctionTraceType(c, f); err != nil {
				return err
			}
		} else if m, ok := mod.(*descriptor.Memory[W]); ok {
			if err := g.emitMemoryTraceType(c, m); err != nil {
				return err
			}
		}
	}
	// Emit global variavbles
	for _, mod := range g.program.Modules() {
		var modName string
		//
		if f, ok := mod.(*descriptor.Function[W]); ok {
			modName = f.Name()
		} else if m, ok := mod.(*descriptor.Memory[W]); ok {
			modName = m.Name()
		} else {
			continue
		}
		//
		var sanName = sanitize(modName)
		c.linef("// trace data for function \"%s\"", modName)
		c.linef("var tdata_%s []trow_%s", sanName, sanName)
	}
	//
	return nil
}

func (g *generator[W]) emitFunctionTraceType(c *code, fn *descFunction[W]) error {
	var name = sanitize(fn.Name())
	//
	c.linef("// trace row for function \"%s\"", fn.Name())
	c.linef("type trow_%s struct {", name)
	// Emit all register types
	if err := g.emitRegisterTraceTypes(c, fn); err != nil {
		return err
	}
	// Emit control lines?
	// Done
	c.line("}")
	c.line("")
	//
	return nil
}

func (g *generator[W]) emitMemoryTraceType(c *code, mem *descriptor.Memory[W]) error {
	var name = sanitize(mem.Name())
	//
	c.linef("// trace row for function \"%s\"", mem.Name())
	c.linef("type trow_%s struct {", name)
	// Emit stamps
	g.emitMemoryStampTypes(c, mem)
	// Emit address / data lines
	if err := g.emitRegisterTraceTypes(c, mem); err != nil {
		return err
	}
	// Emit control lines

	c.line("}")
	c.line("")
	//
	return nil
}

func (g *generator[W]) emitRegisterTraceTypes(c *code, rmap descriptor.RegisterMap[W]) error {
	// Iterate address and data lines
	for i, r := range rmap.Registers() {
		var (
			l, err = g.limbOf(rmap, regId(i))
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
	return nil
}

func (g *generator[W]) emitMemoryStampTypes(c *code, mem *descriptor.Memory[W]) {
	// var (
	// 	// Determine maximum register width for target field
	// 	maxWidth = g.program.Field().RegisterWidth
	// 	// Split registers accordingly
	// 	limbs = descriptor.LimbWidths(maxWidth, mem.StampWidth().Unwrap())
	// )
	// //
	panic("todo")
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

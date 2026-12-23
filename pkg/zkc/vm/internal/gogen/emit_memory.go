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

	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/bytecode"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/descriptor"
)

// Memories are shared across the call stack, so they live as package-level
// globals (matching the VM's shared memory banks); callees read/write them
// without threading slices through every signature.  Each process runs a
// single execution, so they simply start from their zero values.
func (g *generator[W]) emitMemoryDeclarations(c *code) {
	for i, mod := range g.program.Modules() {
		if _, ok := mod.(*descriptor.Memory[W]); ok {
			var info = g.memByID[uint(i)]
			g.emitMemoryTypeDeclaration(c, info)
		}
	}
	//
	for i, mod := range g.program.Modules() {
		if _, ok := mod.(*descriptor.Memory[W]); ok {
			var info = g.memByID[uint(i)]
			g.emitMemoryDeclaration(c, info)
		}
	}
}
func (g *generator[W]) emitMemoryTypeDeclaration(c *code, minfo memInfo[W]) {
	var (
		desc = minfo.geom
		name = sanitize(desc.Name())
	)
	//
	c.linef("type cell_%s struct {", name)
	// Data / stamp registers (excluding address lines)
	g.emitRegisterDecls(c, desc.NumInputs(), minfo.fields, &desc)
	//
	c.linef("}")
}

func (g *generator[W]) emitMemoryDeclaration(c *code, minfo memInfo[W]) {
	var (
		desc    = minfo.geom
		name    = sanitize(desc.Name())
		comment string
	)
	//
	switch minfo.role {
	case sromStatic:
		c.linef("// Static ROM %q.", minfo.name)
		c.linef("var %s = [...]cell_%s{", minfo.varName, name)
		g.emitStaticMemoryLiteral(c, minfo)
		c.line("}")
		//
		return
	case pagedScratch:
		c.linef("// Paged RAM %q.", minfo.name)
		c.linef("var %s [][]cell_%s", minfo.varName, name)
		//
		return
	case ramScratch:
		comment = "Scratch RAM"
	case romInput:
		comment = "Input ROM"
	case womOutput:
		comment = "Output WOM"
	default:
		panic(fmt.Sprintf("unknown memory role (%d)", minfo.role))
	}
	//
	c.linef("// %s %q.", comment, minfo.name)
	c.linef("var %s []cell_%s", minfo.varName, name)
}

func (g *generator[W]) emitStaticMemoryLiteral(c *code, minfo memInfo[W]) {
	var (
		dataOffset    = minfo.geom.NumInputs()
		dataRegisters = minfo.geom.DataRegisters()
		nLanes        = len(dataRegisters)
		contents      = minfo.contents
		nRows         = len(contents) / nLanes
	)
	// Following is an invariant of static ROMs
	util.Assert(len(contents)%nLanes == 0, "invalid static memory contents")
	//
	for i := range nRows {
		var builder strings.Builder
		// begin struct literal
		builder.WriteString("{")
		//
		for j := range dataRegisters {
			var (
				item = contents[(i*nLanes)+j]
				name = minfo.fields[uint(j)+dataOffset]
			)
			//
			fmt.Fprintf(&builder, "%s: 0x%x, ", name, item)
		}
		// end struct literal
		builder.WriteString("},")
		// Add address comment
		fmt.Fprintf(&builder, "// 0x%04x, ", i)
		//
		c.line(builder.String())
	}
}

func (g *generator[W]) emitMemoryDecoders(c *code) {
	for i, mod := range g.program.Modules() {
		if mem, ok := mod.(*descriptor.Memory[W]); ok {
			if mem.IsReadOnly() && !mem.IsStatic() {
				var info = g.memByID[uint(i)]
				g.emitMemoryDecoder(c, info)
			}
		}
	}
}

func (g *generator[W]) emitMemoryDecoder(c *code, minfo memInfo[W]) {
	var (
		fields = minfo.fields[minfo.geom.NumInputs():]
		name   = sanitize(minfo.name)
		width  uint
	)
	// Sum data widths
	for _, w := range minfo.dataWidths {
		width += w
	}
	//
	c.linef("func decode_%s(input string) {", name)
	c.line("var (")
	c.line("data, nbits = parseInput(input)")
	c.line("reader = bitArray{data,nbits,0}")
	c.linef("n,ok = reader.roundsOf(%d)", width)
	c.line(")")
	c.commentf("sanity check input")
	c.linef("if !ok { exit(\"decoding \\\"%s\\\" failed (partial row)\") }", minfo.name)
	c.commentf("pre-allocate contents")
	c.linef("%s = make([]cell_%s,n)", minfo.varName, name)
	c.commentf("read cells row-by-row")
	c.line("for i := range n {")
	c.linef("var cell cell_%s", name)
	//
	for i, reg := range minfo.geom.Outputs() {
		var (
			dt = g.dataTypeOf(reg)
			bw = g.bitWidthOf(reg)
		)
		//
		c.linef("cell.%s = %s(reader.read64(%d))", fields[i], dt, bw)
	}
	//
	c.linef("%s[i] = cell", minfo.varName)
	c.line("}")
	c.line("}")
	c.line("")
}

func (g *generator[W]) emitMemoryEncoders(c *code) {
	for i, mod := range g.program.Modules() {
		if mem, ok := mod.(*descriptor.Memory[W]); ok {
			if mem.IsWriteOnly() {
				var info = g.memByID[uint(i)]
				g.emitMemoryEncoder(c, info)
			}
		}
	}
}

func (g *generator[W]) emitMemoryEncoder(c *code, minfo memInfo[W]) {
	var (
		name    = sanitize(minfo.name)
		fields  = minfo.fields[minfo.geom.NumInputs():]
		rowBits uint
	)
	// Determine row-width (for now)
	for _, r := range minfo.geom.Outputs() {
		rowBits += g.bitWidthOf(r)
	}
	//
	c.linef("func encode_%s() ([]byte, uint) {", name)
	c.linef("var writer = bitArray{data: make([]byte, 0, ((len(%s)*%d)+7)/8)}", minfo.varName, rowBits)
	c.commentf("write cells row-by-row")
	c.linef("for _, cell := range %s {", minfo.varName)
	//
	for i, reg := range minfo.geom.Outputs() {
		var (
			bw = g.bitWidthOf(reg)
		)
		//
		c.linef("writer.append64(%d,uint64(cell.%s))", bw, fields[i])
	}
	//
	c.linef("}")
	c.line("return writer.data, writer.total")
	c.linef("}")
	c.line("")
}

// emitMemRead emits a read from a readable memory: decode the address, then
// load each data word into its target register (each load is a checked store
// against the TARGET register width).  What is known about the loaded value
// depends on the role:
//
//   - input ROM: untrusted (raw program input) — full uint64 range;
//   - static ROM: contents are baked, so the bound is their maximum;
//   - RAM: cells were width-checked against the data registers when written
//     (and unwritten cells read 0), so the data width bounds the value.
func (g *generator[W]) emitMemRead(c *code, fn *descFunction[W], insn *bytecode.ReadWrite[W]) error {
	var mi = g.memByID[uint(insn.Id)]

	start, err := g.addrExpr(fn, mi, insn.Address)
	if err != nil {
		return err
	}

	c.block(func() {
		var (
			// Determine offset for data registers
			dataOffset = mi.geom.NumInputs()
			// Determine offset for stamp registers
			stampOffset = mi.geom.NumInputOutputs()
		)
		// Handle memory specific issues
		varName := g.emitAccessPrologue(c, mi, start)
		//
		c.commentf("read memory location")
		// Read out the full row in one go
		c.linef("cell := %s[addr]", varName)
		c.commentf("assign target registers")
		// Construct data lines
		g.emitMemReadRegs(c, mi.fields[dataOffset:], insn.Data, fn, mi.geom.Outputs())
		// Update stamp lines (if applicable)
		if len(mi.geom.Stamps()) > 0 {
			c.commentf("update stamps")
			g.emitMemReadStamps(c, mi.fields[stampOffset:], mi.geom.Stamps(), fn, insn.Stamp)
			// Write back
			c.linef("%s[addr] = cell", varName)
		}
	})

	return nil
}

func (g *generator[W]) emitMemReadRegs(c *code, fields []string, targets []bytecode.RegisterId,
	tgtmap descriptor.RegisterMap[W], sources []descriptor.Register[W]) {
	// Construct data lines
	for j, src := range sources {
		var (
			// Determine source field
			source = fields[j]
			// Determine target register
			target = targets[j]
		)
		// Check for value discarded
		if target != bytecode.DISCARD {
			var (
				bound = widthMax(g.bitWidthOf(src))
				l     = g.limbOf(tgtmap, target)
				expr  = fmt.Sprintf("cell.%s", source)
			)
			// Construct assignment
			g.assignSingle(c, l, operand{expr: expr, max: bound})
		}
	}
}

func (g *generator[W]) emitMemReadStamps(c *code, fields []string, targets []descriptor.Register[W],
	srcmap descriptor.RegisterMap[W], sources []bytecode.RegisterId) {
	//
	for j, reg := range targets {
		var (
			// Determine target field
			field = fields[j]
			// Determine source register
			source = sources[j]
		)
		//
		c.linef("cell.%s = %s(%s)", field, g.dataTypeOf(reg), g.limbOf(srcmap, source).reg)
	}
}

// emitMemWrite emits a write to a writable memory: decode the address,
// width-check each value against the memory's data register, and store
// grow-on-write.  A write-once (WOM) output additionally requires that any
// cell already written holds the same value (as in WriteOnce.Write): a write
// which disagrees with an existing cell fails, whilst an agreeing rewrite is a
// no-op.
func (g *generator[W]) emitMemWrite(c *code, fn *descFunction[W], insn *bytecode.ReadWrite[W]) error {
	var (
		mi   = g.memByID[uint(insn.Id)]
		name = sanitize(mi.geom.Name())
	)

	start, err := g.addrExpr(fn, mi, insn.Address)
	if err != nil {
		return err
	}

	c.block(func() {
		var (
			// Determine offset for data registers
			dataOffset = mi.geom.NumInputs()
			// Determine offset for stamp registers
			stampOffset = mi.geom.NumInputOutputs()
		)
		// Begin struct literal
		c.linef("val := cell_%s{", name)
		// Construct data lines
		g.emitMemWriteRegs(c, mi.fields[dataOffset:], mi.geom.Outputs(), fn, insn.Data)
		// Include stamp lines (if applicable)
		if len(mi.geom.Stamps()) > 0 {
			g.emitMemWriteRegs(c, mi.fields[stampOffset:], mi.geom.Stamps(), fn, insn.Stamp)
		}
		// End struct literal
		c.line("}")
		// Handle memory specific issues
		varName := g.emitAccessPrologue(c, mi, start)
		c.commentf("write memory location")
		// Final assignment
		c.linef("%s[addr] = val", varName)
	})

	return nil
}

func (g *generator[W]) emitMemWriteRegs(c *code, fields []string, targets []descriptor.Register[W],
	srcmap descriptor.RegisterMap[W], sources []bytecode.RegisterId) {
	//
	for j, reg := range targets {
		var (
			// Determine target field
			target = fields[j]
			// Determine source register
			source = sources[j]
		)
		//
		c.linef("%s: %s(%s),", target, g.dataTypeOf(reg), g.limbOf(srcmap, source).reg)
	}
}

func (g *generator[W]) emitAccessPrologue(c *code, mi memInfo[W], start string) string {
	var name = sanitize(mi.name)
	//
	switch mi.role {
	case pagedScratch:
		c.line("var (")
		c.linef("addr = %s", start)
		c.linef("page []cell_%s", name)
		c.line(")")
		c.commentf("ensure capacity")

		c.linef("%s, page, addr = expandPage(%s, addr)", mi.varName, mi.varName)
		//
		return "page"
	case ramScratch:
		c.linef("var addr = %s", start)
		c.commentf("ensure capacity")
		c.linef("if addr >= uint64(len(%s)) {", mi.varName)
		c.linef("%s = expand(%s, addr+1)", mi.varName, mi.varName)
		c.line("}")
	case womOutput:
		c.linef("var addr = %s", start)
		c.commentf("write-once check")
		c.linef("if addr < uint64(len(%s)) {", mi.varName)
		c.linef("if val != %s[addr] {", mi.varName)
		c.linef("panic(womFailure{addr, \"%s\"})", mi.name)
		c.line("}")
		c.line("} else {")
		c.commentf("ensure capacity")
		c.linef("%s = expand(%s, addr+1)", mi.varName, mi.varName)
		c.line("}")
	default:
		c.linef("var addr = %s", start)
		c.commentf("out-of-bounds check")
		c.linef("if addr >= uint64(len(%s)) {", mi.varName)
		c.linef("panic(oobFailure{addr, \"%s\"})", mi.name)
		c.line("}")
	}
	//
	return mi.varName
}

// addrExpr mirrors the interpreter's decodeAddress: fold the address registers
// big-endian by their geometry widths (in uint64 arithmetic, as the oracle
// does), then multiply by the number of data lines.
func (g *generator[W]) addrExpr(fn *descFunction[W], mi memInfo[W], addr []regId) (string, error) {
	addrRegs := mi.geom.AddressRegisters()
	if len(addr) != len(addrRegs) {
		return "", fmt.Errorf("gogen: address lines mismatch (%d vs %d) for %q", len(addr), len(addrRegs), mi.name)
	}

	expr := "uint64(0)"

	for i, id := range addr {
		src := g.registerOperand(fn, id)

		if i == 0 {
			expr = src.expr
		} else {
			expr = fmt.Sprintf("(%s<<%d | %s)", expr, addrRegs[i].Bitwidth().Unwrap(), src.expr)
		}
	}
	// A constant-only address must still be typed uint64.
	if _, isLit := new(big.Int).SetString(expr, 0); isLit {
		expr = fmt.Sprintf("uint64(%s)", expr)
	}

	return expr, nil
}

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
	"errors"
	"fmt"

	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/descriptor"
)

func (g *generator[W]) emitShardingStrategyDecl(c *code, cfg Config) error {
	var strategy = cfg.CheckPointing.Unwrap()
	//
	switch st := strategy.(type) {
	case *descriptor.StaticShardingStrategy:
		var stepsForFirst, _ = st.Steps()
		//
		c.linef("// step counter for function \"%s\"", strategy.Pivot())
		c.linef("var step_%s uint64", sanitize(strategy.Pivot()))
		//
		c.linef("// checkpointing clock for function \"%s\"", st.Pivot())
		c.linef("var clk_%s uint64 = %d", sanitize(st.Pivot()), stepsForFirst)
	default:
		return errors.New("unknown sharding strategy")
	}
	//
	return nil
}

func (g *generator[W]) emitShardingStrategyTick(c *code, id uint, fn *descFunction[W], cfg Config) error {
	var strategy = cfg.CheckPointing.Unwrap()
	//
	switch st := strategy.(type) {
	case *descriptor.StaticShardingStrategy:
		g.emitStaticShardingStrategyTick(c, id, fn, *st)

		return nil
	default:
		return errors.New("unknown sharding strategy")
	}
}

func (g *generator[W]) emitStaticShardingStrategyTick(c *code, id uint, fn *descFunction[W],
	strategy descriptor.StaticShardingStrategy) {
	//
	var (
		clkVarName      = fmt.Sprintf("clk_%s", sanitize(strategy.Pivot()))
		stepVarName     = fmt.Sprintf("step_%s", sanitize(strategy.Pivot()))
		_, stepsForRest = strategy.Steps()
	)
	//
	c.commentf("decrement clock")
	c.linef("%s = %s - 1", clkVarName, clkVarName)
	c.commentf("increment step count")
	c.linef("%s = %s + 1", stepVarName, stepVarName)
	c.commentf("trigger checkpoint?")
	c.linef("if %s == 0 {", clkVarName)
	c.commentf("capture checkpoint")
	// The checkpoint records this function's arguments (including any
	// threaded stamps), packed from the parameters at the point of
	// capture.
	g.emitCheckpointArgs(c, fn)
	// The clock fires on (and is reset at) every ShardSteps-th entry.
	// Hence, that is exactly the number of entries since the previous
	// checkpoint (including this one), as counted by
	// BootAndCheckpoint.
	c.linef("writeCheckpoint(%d, args, %s)", id, stepVarName)
	c.commentf("reset clock")
	c.linef("%s = %d", clkVarName, stepsForRest)
	// Reset step counter
	c.commentf("reset step count")
	c.linef("%s = 0", stepVarName)
	c.linef("}")
	c.line("")
}

func (g *generator[W]) emitCheckpointWriters(c *code) {
	for i, mod := range g.program.Modules() {
		if mem, ok := mod.(*descriptor.Memory[W]); ok {
			if !mem.IsStatic() {
				var info = g.memByID[uint(i)]
				g.emitCheckpointWriter(c, info)
			}
		}
	}
}

func (g *generator[W]) emitCheckpointWriter(c *code, minfo memInfo[W]) {
	var (
		name       = sanitize(minfo.name)
		desc       = minfo.geom
		stampIndex = desc.NumInputOutputs()
	)
	//
	util.Assert(desc.NumStamps() <= 1, "multi-stamp rows unsupported")
	//
	c.linef("func checkpoint_%s(buf []byte) ([]byte) {", name)
	c.line("var stamp uint64")
	// Implement page count
	if desc.IsPaged() {
		// NOTE: paged memories always have stamps
		c.line("var nPages uint32")
		c.commentf("count non-empty pages")
		c.linef("for _, page := range %s {", minfo.varName)
		c.line("if page == nil { continue }")
		c.line("nPages++")
		c.commentf("scan stamps")
		c.line("for _, row := range page {")
		c.linef("stamp = max(stamp, uint64(row.%s))", minfo.fields[stampIndex])
		c.line("}")
		c.line("}")
	} else if desc.NumStamps() > 0 {
		c.commentf("scan stamps")
		c.linef("for _, row := range %s {", minfo.varName)
		c.linef("stamp = max(stamp, uint64(row.%s))", minfo.fields[stampIndex])
		c.line("}")
	}
	//
	c.commentf("module identifier")
	c.linef("buf = append16(buf, %d)", minfo.id)
	c.commentf("timestamp")
	c.line("buf = append64(buf, stamp)")
	c.commentf("page count")
	// Distinguish between paged and unpaged
	if !desc.IsPaged() {
		// Unpaged (easy)
		c.line("buf = append32(buf, 1)")
		g.emitCheckpointPageWriter(c, minfo, minfo.varName, "0")
	} else {
		// Paged (harder)
		c.line("buf = append32(buf, nPages)")
		c.commentf("page data")
		c.linef("for i, page := range %s {", minfo.varName)
		c.commentf("ignore empty pages")
		c.line("if page != nil {")
		g.emitCheckpointPageWriter(c, minfo, "page", "i")
		c.line("}")
		c.line("}")
	}
	//
	c.commentf("done")
	c.line("return buf")
	c.line("}")
	c.line("")
}

func (g *generator[W]) emitCheckpointPageWriter(c *code, minfo memInfo[W], varName, address string) {
	var (
		desc     = minfo.geom
		regs     = desc.Registers()
		rowWidth uint
	)
	// Determine row-width (for now)
	for _, r := range desc.Outputs() {
		rowWidth += g.byteWidthOf(r) >> 3
	}
	//
	c.commentf("page byte length")
	c.linef("n := uint64(len(%s)) * %d", varName, rowWidth)
	c.line(`if n > 0xFFFFFFFF { exit("checkpoint: page size exceeds 32bits (%d)\n", n) }`)
	c.commentf("reserve capacity")
	//
	if desc.NumStamps() > 0 {
		c.linef("buf = reserve(buf, 8+4+4+((%d+8)*len(%s)))", rowWidth, varName)
	} else {
		c.linef("buf = reserve(buf, 8+4+4+(%d*len(%s)))", rowWidth, varName)
	}
	//
	c.commentf("address")
	c.linef("buf = append64(buf, uint64(%s) * %d)", address, pagedPageSize)
	c.commentf("row byte count")
	c.line("buf = append32(buf, uint32(n))")
	c.commentf("row data")
	c.linef("for _, row := range %s {", varName)
	//
	for i := desc.NumInputs(); i < desc.NumInputOutputs(); i++ {
		var (
			ithName = minfo.fields[i]
			w       = g.byteWidthOf(regs[i])
		)
		//
		c.linef("buf = append%d(buf, row.%s)", w, ithName)
	}
	//
	c.linef("}")
	//
	if desc.NumStamps() == 0 {
		c.commentf("stamp count")
		c.line("buf = append32(buf, 0)")
	} else {
		var stampIndex = desc.NumInputOutputs()
		//
		c.commentf("stamp count")
		c.linef("buf = append32(buf, uint32(len(%s)))", varName)
		c.commentf("stamp data")
		c.linef("for _, row := range %s {", varName)
		c.linef("buf = append64(buf, uint64(row.%s))", minfo.fields[stampIndex])
		c.linef("}")
	}
}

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
		return g.emitStaticShardingStrategyTick(c, id, fn, *st)
	default:
		return errors.New("unknown sharding strategy")
	}
}

func (g *generator[W]) emitStaticShardingStrategyTick(c *code, id uint, fn *descFunction[W],
	strategy descriptor.StaticShardingStrategy) error {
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
	if err := g.emitCheckpointArgs(c, fn); err != nil {
		return err
	}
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
	//
	return nil
}

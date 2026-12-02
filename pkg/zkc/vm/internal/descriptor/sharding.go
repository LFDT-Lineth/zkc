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
package descriptor

import (
	"fmt"
	"math"

	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/word"
)

// CheckShardingStrategy checks that a given sharding strategy is valid for a
// given program, returning the module identifier of its shard function.  That
// is, the shard function must exist and be #[global], and each shard must
// contain at least one of its executions.
func CheckShardingStrategy[W word.Word[W]](pr Program[W], strategy ShardingStrategy) (uint16, error) {
	// Locate the function whose calls are to be checkpointed.
	fid, ok := pr.HasModule(strategy.Pivot())
	//
	if !ok {
		return math.MaxUint16, fmt.Errorf("unknown function \"%s\"", strategy.Pivot())
	}
	// A checkpoint records no call stack, so each shard restarts at an entry
	// to the shard function with no caller to return into.  This is only
	// sound for #[global] functions, which never return and whose calls
	// cross shards over the bus.  Any other function can yield an incomplete
	// trace (or failing call lookups), so refuse it up front.
	if f, ok := pr.Module(fid).(*Function[W]); !ok || !f.Kind().IsGlobal() {
		return fid, fmt.Errorf("cannot shard on \"%s\" (shard function must be #[global])", strategy.Pivot())
	}
	// All good
	return fid, nil
}

// ShardingStrategy is used to configure parallel tracing.
type ShardingStrategy interface {
	// Function around which sharding pivots.  That is, the function for which
	// checkpoints are made.
	Pivot() string
	// Returns a function which can be used to: (1) record an execution of the
	// pivot function occurred; (2) determine when a checkpoint should be made.
	Clock() func() bool
}

// StaticShardingStrategy provides for a simplistic form of sharding which uses
// fixed counters to determine when to shard.
type StaticShardingStrategy struct {
	// Function around which sharding pivots.  That is, the function for which
	// checkpoints are made.
	shardFunction string
	// Maximum executions of the given function to execute in the first shard.
	stepsForFirst uint64
	// Maximum executions of the given function to execute in each shard.
	stepsForRest uint64
}

// NewStaticShardingStrategy constructs a static sharding strategy.
func NewStaticShardingStrategy(fn string, first, rest uint64) *StaticShardingStrategy {
	util.Assert(first != 0, "first shard cannot have zero step count")
	util.Assert(rest != 0, "remaining shards cannot have zero step count")
	//
	return &StaticShardingStrategy{
		shardFunction: fn,
		stepsForFirst: first,
		stepsForRest:  rest,
	}
}

// Steps returns the step counters for the first and remaining shards.
func (p *StaticShardingStrategy) Steps() (first, rest uint64) {
	return p.stepsForFirst, p.stepsForRest
}

// Pivot implementation for ShardingStrategy interface.
func (p *StaticShardingStrategy) Pivot() string {
	return p.shardFunction
}

// Clock implementation for ShardingStrategy interface.
func (p *StaticShardingStrategy) Clock() func() bool {
	var counter = util.NewCounter(p.stepsForRest).WithCount(p.stepsForFirst)
	//
	return func() bool {
		return counter.Tick()
	}
}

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
	"github.com/LFDT-Lineth/zkc/pkg/util"
)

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

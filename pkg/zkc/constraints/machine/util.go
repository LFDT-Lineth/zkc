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
package machine

import (
	"fmt"
	"math"

	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm"
)

// MAILBOX_MODULE_PREFIX is the prefix of the name of every mailbox.
const MAILBOX_MODULE_PREFIX = "$mbox"

// ToMailboxName converts a given module name into its corresponding mailbox
// name.
func ToMailboxName(name string) string {
	return fmt.Sprintf("%s_%s", MAILBOX_MODULE_PREFIX, name)
}

func mapShardDescriptors[T any](shards []ShardDescriptor, fn func(uint, uint64, vm.CheckPoint) (T, error),
) ([]T, uint64, []error) {
	var (
		items  = make([]T, len(shards))
		errors []error
		steps  uint64
	)
	//
	for i, shard := range shards {
		var (
			shardSteps = shard.Steps
			err        error
		)
		//
		steps += shardSteps
		// Increment steps for all except first (and last) shard as
		// restoring at the exact point the breakpoint was triggered will
		// naturally trigger it again (i.e. we get an extra trigger).
		// Observe that the last shard can have MaxUint64 steps, which is
		// taken to mean "all remaining steps".
		if i != 0 && shardSteps != math.MaxUint64 {
			shardSteps++
		}
		// Apply mapping function
		items[i], err = fn(uint(i), shardSteps, shard.CheckPoint)
		// Accumulate errors
		if err != nil {
			errors = append(errors, err)
		}
	}
	//
	return items, steps, errors
}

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
package checkpoint

// CheckPoint represents a captured state of an executing machine, such that
// execution can be continued later from this position (sometimes also known as
// a "continuation").  As such, the checkpoint must include all information
// necessary to allow execution to continue.
//
// To reduce the size of a checkpoint, certain optimsiations of this information
// are permitted.  As such, implementations can manage this information in
// different ways (e.g. using compression, read-access lists, page-access lists,
// etc).  For example suppose that a machine, upon reaching the checkpoint, has
// 1GB of some RAM allocated.  A full checkpoint would include all of this data
// and, therefore, be at least 1GB in size.  Suppose, however, that executing
// the machine from this point onwards only requires accessing 1MB of data from
// that RAM.  Then, in fact, a valid implementation might only store that 1MB of
// information (e.g. to reduce network transport costs, or proof size, etc).
type CheckPoint struct {
	// Function being invoked (must be no-return)
	function uint16
	// Arguments to function being invoked.
	arguments []byte
	// Snapshot of all checkpointed memories.
	memory []Memory
}

// NewCheckPoint constructs a checkpoint from a snapshot of the call stack, data
// stack and memories of an executing machine.  The provided slices are
// retained by reference, so callers which intend to continue mutating the
// underlying storage (e.g. an interpreter's live stacks) should pass copies.
func NewCheckPoint(function uint16, args []byte, memory []Memory) CheckPoint {
	return CheckPoint{function, args, memory}
}

// Function returns the identifier of the executing function.
func (p CheckPoint) Function() uint16 {
	return p.function
}

// ArgumentBytes returns the bytes making up the function's arguments.
func (p CheckPoint) ArgumentBytes() []byte {
	return p.arguments
}

// Memories provides access to the state of memories internally.
func (p CheckPoint) Memories() []Memory {
	return p.memory
}

// ReplicateOutputs overwrites the checkpointed contents of every output memory
// with the (final) replicated output, so that each shard observes the complete
// output from the start.  The outputs must already be in checkpoint page format
// (see indexOutputs).
func (p CheckPoint) ReplicateOutputs(outputs [][]byte) {
	// Overwrite contents of output memories replicated output.
	for i, mem := range p.memory {
		var mid = mem.ModuleId()
		//
		if bytes := outputs[mid]; bytes != nil {
			page := NewPage(0, bytes)
			p.memory[i] = NewMemory(mid, 0, page)
		}
	}
}

// SteppedCheckPoint augments a given checkpoint with the number of steps
// executed from either the beginning of the program, or the last checkpoint.
type SteppedCheckPoint struct {
	CheckPoint
	//
	Steps uint64
}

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
package vm

import (
	"fmt"
	"math"
	"slices"

	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/bit"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/interpreter"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/interpreter/encoding"
)

// State collects together information recorded when executing a single vector
// instruction.
type State[W any] struct {
	// Fid identifies the executing function (module) which this state belongs to.
	fid uint16
	// Program Counter position.
	pc uint32
	// Terminal indicates this is a terminating state (i.e. whether or not the
	// next instruction to execute was a return).
	terminal bool
	// Values for each register in this state excluding the program counter
	// (since this is held above).
	frame []W
}

// NewState constructs a new state.
func NewState[W any](fid uint16, pc uint32, opcode uint32, frame []W) State[W] {
	return State[W]{fid, pc, isTerminalOpcode(opcode), frame}
}

// Fid returns the identifier of the function (module) this state belongs to.
func (p State[W]) Fid() uint16 {
	return p.fid
}

// Frame returns frame data stored in this state
func (p State[W]) Frame() []W {
	return p.frame
}

// Width returns with the width of this state.
func (p State[W]) Width() uint {
	return uint(len(p.frame))
}

// PC returns the value of program counter for this state.
func (p State[W]) PC() uint {
	return uint(p.pc)
}

// IsTerminal indicates whether or not this is a "terminal state" for the
// enclosing function.
func (p State[W]) IsTerminal() bool {
	return p.terminal
}

// isTerminalOpcode determines whether the given (encoded) opcode ends the
// enclosing function's frame, meaning the state recorded for it is a terminal
// state (i.e. $ret is set on its trace row).  This holds for returns and dones,
// and also for tail calls since these reuse the frame rather than returning to
// it.
func isTerminalOpcode(opcode uint32) bool {
	switch opcode {
	case encoding.RET, encoding.DONE,
		encoding.TAILCALL_2, encoding.TAILCALL_n,
		encoding.WIDE | encoding.WIDE_RET<<8,
		encoding.WIDE | encoding.WIDE_TAILCALL_n<<8:
		return true
	default:
		return false
	}
}

// BootAndDebug boots the given program on the given inputs and executes it to
// completion using the bytecode interpreter, invoking observer once for each
// executed trace line (bytecode vector) with the machine State at that point
// (see State, which carries the executing function id, program counter and
// register values).  This is the execution primitive underlying the `zkc debug`
// command: it uses the interpreter's breakpoint facility (enabled by running in
// tracing mode) so that a breakpoint fires as each vector completes.
func BootAndDebug[W Word[W]](program Program[W], in map[string]bit.Array, observer func(State[W])) []error {
	var (
		// Construct a tracing interpreter, which registers a breakpoint at the
		// terminal of every bytecode vector.
		bci     = interpreter.New(program, true)
		handler = func(opcode uint32, _ bool) bool {
			fid, pc, frame := bci.ExecutingState()
			// Clone the frame so the observer sees a stable snapshot which cannot be
			// mutated by subsequent execution.
			returning := opcode == encoding.RET || opcode == encoding.WIDE|encoding.WIDE_RET<<8
			//
			observer(State[W]{fid, pc, returning, slices.Clone(frame)})
			// don't interrupt interpeter
			return false
		}
		stats = util.NewPerfStats()
	)
	// Register a breakpoint handler which reports the executing state to the
	// observer.
	bci = bci.
		// Register breakpoint handler to capture executing function's state.
		WithBreakpointHandler(handler).
		// Register failure handler to ensure execution state is captured even
		// on a machine failure.
		WithFailureHandler(func() { handler(encoding.FAIL, false) })
	// Boot and execute to completion.
	_, _, steps, errs := BootAndExecute(program, bci, in, math.MaxUint)
	//
	stats.Log(fmt.Sprintf("Machine execution (%d steps)", steps))
	//
	return errs
}

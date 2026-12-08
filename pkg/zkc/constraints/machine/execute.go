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
	"errors"
	"fmt"
	"math"
	"os"

	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/bit"
	"github.com/LFDT-Lineth/zkc/pkg/util/lazy"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm"
)

// Executor is a one-stop shop for executing programs.
type Executor[W vm.Word[W]] struct {
	config           vm.ExecutionConfig
	executionProgram vm.Program[W]
	gogenProgram     lazy.Value[vm.Program[vm.Uint]]
}

// NewExecutor constructs an executor which can be used for execution with or
// without checkpointing.
func NewExecutor[W vm.Word[W]](config vm.ExecutionConfig,
	executionProgram vm.Program[W],
	gogenProgram lazy.Value[vm.Program[vm.Uint]]) Executor[W] {
	//
	return Executor[W]{
		config,
		executionProgram,
		gogenProgram,
	}
}

// BootAndExecute executes the given program to produce either a set of value
// outputs, or one or more errors.  If the result is "traceable" then the given
// inputs can be used to construct a trace (which should lead to a constraint
// failure).
func (p Executor[W]) BootAndExecute(inputs map[string]bit.Array,
) (outputs map[string]bit.Array, traceable bool, errs []error) {
	var (
		checkpointing = p.config.Checkpointing()
		gogen         = p.config.GoGen()
	)
	//
	switch {
	case gogen.HasValue() && checkpointing.HasValue():
		// TODO: drop gogen program and use execution program directly.  See
		// #2332
		// Fast-mode execution via gogen (with checkpointing)
		outputs, traceable, errs = checkpointWithGogen(p.gogenProgram(), inputs, checkpointing.Unwrap(), gogen.Unwrap())
	case gogen.HasValue():
		// Fast-mode execution via gogen
		outputs, traceable, errs = executeWithGogen(p.gogenProgram(), inputs, gogen.Unwrap())
	case checkpointing.HasValue():
		// Fast-mode execution via interpreter (with checkpointing)
		outputs, traceable, errs = checkpointWithInterpreter(p.executionProgram, inputs, checkpointing.Unwrap())
	default:
		// Fast-mode execution via interpreter
		var (
			bci   = vm.NewBytecodeInterpreter(p.executionProgram)
			stats = util.NewPerfStats()
			steps uint64
		)
		// Boot and execute fast machine
		outputs, traceable, steps, errs = vm.BootAndExecute(p.executionProgram, bci, inputs, math.MaxUint)
		//
		stats.Log(fmt.Sprintf("Machine execution (%d steps)", steps))
	}
	//
	return outputs, traceable, errs
}

// checkpointWithInterpreter boots a given program from a given set of inputs and
// checkpoints it according to a given strategy.  This produces some number of
// checkpoints, the final outputs, an indication as to whether this execution can
// be traced, and any errors arising.
func checkpointWithInterpreter[W vm.Word[W]](pr vm.Program[W], in map[string]bit.Array, strategy vm.CheckPointer,
) (output map[string]bit.Array, traceable bool, errors []error) {
	var (
		err           error
		bootId, funId uint16
		bootOK        bool
		steps         uint64
		stats         = util.NewPerfStats()
		// record how many checkpoints
		nCheckpoints uint
	)
	// Locate the function whose calls are to be checkpointed.
	if bootId, bootOK = pr.HasModule("main"); !bootOK {
		return nil, false, []error{fmt.Errorf("missing boot function \"main\"")}
	} else if funId, err = pr.BindGlobal(strategy.Pivot()); err != nil {
		return nil, false, []error{err}
	}
	// Register a breakpoint at both the boot and shard function's entry, and
	// build an interpreter around this.
	bci := vm.NewBytecodeInterpreter(pr.BreakPoint(bootId, 0).BreakPoint(funId, 0))
	// Write a checkpoint as a hex string, one per line.  The counter governs how
	// frequently this actually fires: it triggers every interval entries of fn.
	bci.WithBreakpointHandler(createCheckpointHandler(strategy, bci))
	// Run the program
	output, traceable, steps, errors = vm.BootAndExecute(pr, bci, in, math.MaxUint64)
	// Log stats
	stats.Log(fmt.Sprintf("Machine execution (%d steps, %d checkpoints)", steps, nCheckpoints))
	// Done
	return output, traceable, errors
}

func createCheckpointHandler[W vm.Word[W]](strategy vm.CheckPointer, bci *vm.Interpreter[W]) func(uint32, bool) bool {
	var (
		booting = true
		// record how many checkpoints
		nCheckpoints uint
		nShardSteps  uint64
		clocked      = strategy.Clock()
	)
	//
	return func(_ uint32, entry bool) bool {
		// Only record once every interval-th invocation of fn.
		if entry && (booting || clocked()) {
			// Apply next checkpoint
			strategy.CheckPoint(nShardSteps+1, bci.CheckPoint())
			// Increase count of checkpoints
			nCheckpoints++
			// Reset shard steps
			nShardSteps = 0
			// Booting only holds for first breakpoint
			booting = false
		} else if entry {
			// Count step towards current shard.
			nShardSteps++
		}
		// Don't interrupt
		return false
	}
}

// checkpointWithGogen executes the given program by generating native
// Go, compiling it, and running the resulting binary as a subprocess.  In this
// case, the generated Go code is instrumented to generate checkpoint dumps
// according to the given strategy, and these are then passed on to the
// checkpointing function.
func checkpointWithGogen(program vm.Program[vm.Uint], input map[string]bit.Array, cp vm.CheckPointer,
	executor *vm.GoGenManager) (map[string]bit.Array, bool, []error) {
	var (
		output       map[string]bit.Array
		binary       vm.GoGenBinary
		err          error
		nCheckPoints uint
	)
	// Compile program into gogen executable.
	binary, err = executor.Compile(program, vm.DEFAULT_GOGEN_CONFIG.WithCheckPointing(cp.ShardingStrategy))
	// Check for errors
	if err != nil {
		return nil, false, []error{err}
	}
	// Start timer
	var stats = util.NewPerfStats()
	// Run the compiled program, passing only the machine's declared inputs (the
	// generated harness rejects unknown keys).  Forward its debug/printf
	// output to our stderr so those statements are surfaced to the user.
	if output, nCheckPoints, err = binary.CheckPoint(input, cp.CheckPoint, os.Stderr); err != nil {
		return fromGoGenError(output, err)
	}
	// Log stats
	stats.Log(fmt.Sprintf("Machine execution (%d checkpoints)", nCheckPoints))
	// success
	return output, true, nil
}

// executeWithGogen executes the given program by generating native Go,
// compiling it, and running the resulting binary as a subprocess.
func executeWithGogen(program vm.Program[vm.Uint], input map[string]bit.Array, executor *vm.GoGenManager,
) (map[string]bit.Array, bool, []error) {
	var (
		output map[string]bit.Array
		binary vm.GoGenBinary
		err    error
	)
	// Compile program into gogen executable.
	binary, err = executor.Compile(program, vm.DEFAULT_GOGEN_CONFIG)
	// Check for errors
	if err != nil {
		return nil, false, []error{err}
	}
	// Start the time
	var stats = util.NewPerfStats()
	// Run the compiled program, passing only the machine's declared inputs (the
	// generated harness rejects unknown keys).  Forward its debug/printf
	// output to our stderr so those statements are surfaced to the user.
	if output, err = binary.Run(input, os.Stderr); err != nil {
		return fromGoGenError(output, err)
	}
	// Log stats
	stats.Log("Machine execution")
	// success
	return output, true, nil
}

// fromGoGenError converts a gogen machine failure into a generic vm failure
// (preserving its message) which, as for the interpreter, does not prevent
// tracing.  Any other error is returned unchanged, and prevents tracing.
func fromGoGenError(output map[string]bit.Array, err error) (map[string]bit.Array, bool, []error) {
	var mf *vm.GoGenFailure
	//
	if errors.As(err, &mf) {
		return output, true, []error{&vm.Failure{Message: mf.Message}}
	}
	//
	return output, false, []error{err}
}

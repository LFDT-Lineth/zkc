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

	"github.com/LFDT-Lineth/zkc/pkg/trace"
	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/array"
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/bit"
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/iter"
	"github.com/LFDT-Lineth/zkc/pkg/util/field"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/descriptor"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/interpreter"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/interpreter/encoding"
)

// Core provides a minimal interface for booting and executing a machine with a
// given set of inputs, and collecting the outputs afterwards.
type Core[W Word[W]] interface {
	// Boot this machine by starting the given function with the given inputs.  This
	// function assumes the given inputs are correctly formed, and will: (1) ingore
	// unknown inputs; (2) initialise empty memories when no input is given for
	// them.  Thus, it is recommended to perform sanity checking on input prior to
	// calling this function.
	Boot(fun string, input map[string][]W) error
	// Execute the machine for the given number of steps, returning the actual
	// number of steps executed and an error (if execution failed).
	Execute(steps uint64) (uint64, error)
	// Return raw contents of output memories.  Observe that, for a given output
	// memory, the returned array aliases the internal contents of that memory.
	Outputs() map[string][]W
	// Restore this machine from a given checkpoint.  This does not continue
	// executiong, but simply initialises the machine state to match the
	// checkpoint.
	Restore(CheckPoint)
}

// ProgramPoint identifies a specific bytecode instruction within a given
// bytecode program.  A key aspect is that it two dimensional to account for
// bytecode vectors: (1) it identifies the enclosing bytecode vector (macro)
// being executed; (2) it identifies the exact bytecode instruction (micro)
// within that being executed.
type ProgramPoint = descriptor.ProgramPoint

// ============================================================================
// Constructors
// ============================================================================

// BootAndExecute boots the given machine from the inputs, executes it in chunks
// of n steps at a time, and extracts any outputs arising.  Two kinds of error
// can arise during this: (i) a recognised machine failure which is expected
// under the right circumstances (e.g. executing a fail instruction); (ii) an
// internal machine failure which is not expected (and signals some kind of bug
// somewhere).  The traceable flag holds when the given execution can be traced
// (i.e. when no errors in the latter category arise).
func BootAndExecute[W Word[W], M Core[W]](pr Program[W], m M, input map[string]bit.Array, n uint64,
) (output map[string]bit.Array, traceable bool, errs []error) {
	//
	var (
		stats = util.NewPerfStats()
		steps uint64
	)
	//
	output, traceable, steps, errs = bootAndRun(pr, m, input, n)
	// Log stats (on success)
	if len(errs) == 0 {
		stats.Log(fmt.Sprintf("Machine execution (%d steps)", steps))
	}
	//
	return output, traceable, errs
}

// BootAndPreFlight boots the given machine from the inputs, executes it whilst
// recording the necessary preflight data, and finally extracts any outputs
// arising.  Two kinds of error can arise during this: (i) a recognised machine
// failure which is expected under the right circumstances (e.g. executing a
// fail instruction); (ii) an internal machine failure which is not expected
// (and signals some kind of bug somewhere).  The preflight data is always
// returned unless the latter holds.
func BootAndPreFlight[W Word[W], F field.Element[F]](pr Program[W], in map[string]bit.Array,
) (outputs map[string]bit.Array, data util.Option[trace.Shard[F]], errors []error) {
	var (
		steps     uint64
		stats     = util.NewPerfStats()
		traceable bool
	)
	// Construct recorded, and register appropriate breakpoints.
	recorder := NewPreFlightRecorder[W](pr)
	// Run the bytecode interpreter
	outputs, traceable, steps, errors = bootAndRun(recorder.Interpreter(), in, math.MaxUint64)
	// Calculate total number of interactions
	nInteractions := recorder.CountInteractions()
	// Log stats
	stats.Log(fmt.Sprintf("Machine execution (%d steps, %d interactions)", steps, nInteractions))
	//
	if traceable {
		// Convert preflight data into appropriate form.
		data = recorder.Convert[F]()
	}
	// Done
	return outputs, data, errors
}

// BootAndCheckpoint boots a given program from a given set of inputs and
// checkpoints it according to a given strategy.  This produces some number of
// checkpoints, the final outputs, an indication as to whether this execution can
// be traced, and any errors arising.
func BootAndCheckpoint[W Word[W]](pr Program[W], in map[string]bit.Array, strategy CheckPointer,
) (output map[string]bit.Array, traceable bool, errors []error) {
	var (
		err           error
		booting       = true
		bootId, funId uint16
		bootOK        bool
		steps         uint64
		stats         = util.NewPerfStats()
		// record how many checkpoints
		nCheckpoints uint
		nShardSteps  uint64
		clocked      = strategy.Clock()
	)
	// Locate the function whose calls are to be checkpointed.
	if bootId, bootOK = pr.HasModule("main"); !bootOK {
		return nil, false, []error{fmt.Errorf("missing boot function \"main\"")}
	} else if funId, err = descriptor.CheckShardingStrategy(pr, strategy.ShardingStrategy); err != nil {
		return nil, false, []error{err}
	}
	// Register a breakpoint at both the boot and shard function's entry, and
	// build an interpreter around this.
	bci := NewBytecodeInterpreter(pr.BreakPoint(bootId, 0).BreakPoint(funId, 0))
	// Write a checkpoint as a hex string, one per line.  The counter governs how
	// frequently this actually fires: it triggers every interval entries of fn.
	bci.WithBreakpointHandler(func(_ uint32, entry bool) bool {
		// Only record once every interval-th invocation of fn.
		if entry && (booting || clocked()) {
			// Apply next checkpoint
			strategy.checkpoint(nShardSteps+1, bci.CheckPoint())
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
	})
	// Run the program
	output, traceable, steps, errors = bootAndRun(pr, bci, in, math.MaxUint64)
	// Log stats
	stats.Log(fmt.Sprintf("Machine execution (%d steps, %d checkpoints)", steps, nCheckpoints))
	// Done
	return output, traceable, errors
}

// BootAndTrace boots a machine from the given inputs and traces according to
// the given strategy.  Two kinds of error can arise during this: (i) a
// recognised machine failure which is expected under the right circumstances
// (e.g. executing a fail instruction); (ii) an internal machine failure which
// is not expected (and signals some kind of bug somewhere).  A shard is
// returned when the given execution can be traced (i.e. when no errors in the
// latter category arise).
func BootAndTrace[W Word[W], F Element[F], T Tracer[W, F, T]](pr Program[W], input map[string]bit.Array,
) (trace util.Option[Shard[F]], output map[string]bit.Array, errs []error) {
	//
	var (
		traceable bool
		// constracter tracer
		tracer T
	)
	// Initialise the tracer
	tracer = tracer.Init(pr)
	// construct tracing interpreter
	bci := constructTracingInterpreter(pr, tracer)
	// Execute machine in chunks of 1K steps
	if output, traceable, errs = BootAndExecute(pr, bci, input, math.MaxUint); !traceable {
		return util.None[Shard[F]](), nil, errs
	}
	//
	var stats = util.NewPerfStats()
	// Apply post processing
	array.Apply(bci.ExtractMemory(), func(_ uint, p util.Pair[uint16, RuntimeMemory[W]]) {
		tracer.TraceMemory(p.Left, p.Right, pr.Field())
	})
	// Done
	stats.Log("Trace processing")
	// Success, build trace
	return util.Some(tracer.Build()), output, errs
}

// RestoreAndTraceFor restores a machine from the given checkpoint and traces
// according to the given strategy.  Two kinds of error can arise during this:
// (i) a recognised machine failure which is expected under the right
// circumstances (e.g. executing a fail instruction); (ii) an internal machine
// failure which is not expected (and signals some kind of bug somewhere).  The
// traceable flag holds when the given execution can be traced (i.e. when no
// errors in the latter category arise).
func RestoreAndTraceFor[W Word[W], F Element[F], T Tracer[W, F, T]](pr Program[W], cp CheckPoint,
	fn string, nsteps uint64) (steps uint64, trace util.Option[Shard[F]], errs []error) {
	//
	var (
		traceable bool
		// constracter tracer
		tracer T
	)
	// Initialise the tracer
	tracer = tracer.Init(pr)
	// construct tracing interpreter
	bci := constructTraceForInterpreter(pr, fn, nsteps, tracer)
	// Sanity check error arising construct the interpreter.
	if bci == nil {
		return 0, util.None[Shard[F]](), []error{
			fmt.Errorf("unknown function \"%s\"", fn),
		}
	}
	// Execute the given machine
	if steps, traceable, errs = RestoreAndExecute(bci, cp, math.MaxUint); !traceable {
		return steps, util.None[Shard[F]](), errs
	}
	// Apply post processing
	array.Apply(bci.ExtractMemory(), func(_ uint, p util.Pair[uint16, RuntimeMemory[W]]) {
		tracer.TraceMemory(p.Left, p.Right, pr.Field())
	})
	//
	return steps, util.Some(tracer.Build()), errs
}

// RestoreAndExecute restores the given machine from a checkpoint, and continues
// executing in chunks of n steps at a time.  Two kinds of error can arise
// during this: (i) a recognised machine failure which is expected under the
// right circumstances (e.g. executing a fail instruction); (ii) an internal
// machine failure which is not expected (and signals some kind of bug
// somewhere).  The traceable flag holds when the given execution can be traced
// (i.e. when no errors in the latter category arise).
func RestoreAndExecute[W Word[W], M Core[W]](m M, cp CheckPoint, n uint64,
) (steps uint64, traceable bool, errs []error) {
	//
	var (
		err error
	)
	// Restore machine state from checkpoint
	m.Restore(cp)
	// Execute until termination or interruption.
	if steps, err = ExecuteAll(m, n); err != nil {
		errs = append(errs, err)
		// Recognised failures don't prevent tracing.
		_, traceable = err.(*Failure)
	} else {
		// Success
		traceable = true
	}
	//
	return steps, traceable, errs
}

// ExecuteAll executes a given machine to completion in chunks of n steps,
// returning the number of steps executed and/or any error arising.
func ExecuteAll[W Word[W], M Core[W]](machine M, n uint64) (uint64, error) {
	var nsteps uint64
	//
	for {
		// Execute upto n steps
		m, err := machine.Execute(n)
		// update the tally
		nsteps += m
		// check for termination
		if err != nil || m < n {
			//
			return nsteps, err
		}
	}
}

// FilterInputs restricts the given set of (parsed) inputs to the program's
// declared input memories.
func FilterInputs[W Word[W], T any](p Program[W], input map[string]T) (map[string]T, []string) {
	var (
		inputs  = make(map[string]T)
		ignores []string
	)
	//
	for it := p.Inputs(); it.HasNext(); {
		in := it.Next()
		if bytes, ok := input[in.Name()]; ok {
			inputs[in.Name()] = bytes
		}
	}
	// Sanity check what was actually filtered out
	for k := range input {
		if _, ok := inputs[k]; !ok {
			ignores = append(ignores, k)
		}
	}
	//
	return inputs, ignores
}

// DecodeInputs decodes a given set of input bits appropriately into word
// arrays.  If there are unknown, missing or otherwise invalid inputs, then
// errors are returned.
func DecodeInputs[W Word[W]](program Program[W], input map[string]bit.Array) (map[string][]W, []error) {
	var (
		visited = make(map[string]bool)
		// scan input modules
		inputs, decErrs = decodeInput(program.Inputs(), input, visited, true)
		// validate inputs
		valErrs = validateInputOutput(input, visited, "input")
	)
	// Done
	return inputs, append(decErrs, valErrs...)
}

// DecodeOptionalInputs decodes a given set of input bits appropriately into
// word arrays.  If there are unknown or otherwise invalid inputs, then errors
// are returned.  However, unlike DecodeInputs, this will not return an error if
// one or more inputs are missing.
func DecodeOptionalInputs[W Word[W]](program Program[W], input map[string]bit.Array) (map[string][]W, []error) {
	var (
		visited = make(map[string]bool)
		// scan input modules
		inputs, decErrs = decodeInput(program.Inputs(), input, visited, false)
		// validate inputs
		valErrs = validateInputOutput(input, visited, "input")
	)
	// Done
	return inputs, append(decErrs, valErrs...)
}

// EncodeOutputs takes a set of outputs encodes it into bit arrays, or returns
// an error if an unknown or missing output is detected.
func EncodeOutputs[W Word[W]](program Program[W], data map[string][]W) (map[string]bit.Array, []error) {
	var (
		visited = make(map[string]bool)
		// scan output modules
		outputs, encErrs = encodeOutput(program.Outputs(), data, visited)
		// validate outputs
		valErrs = validateInputOutput(data, visited, "output")
	)
	// Done
	return outputs, append(encErrs, valErrs...)
}

// Decode a set of input assignments into word arrays, or return an error if a
// missing input is detected or an input which has an incomplete row.
func decodeInput[W Word[W]](iter iter.Iterator[Memory[W]], input map[string]bit.Array, visited map[string]bool,
	strict bool) (map[string][]W, []error) {
	var (
		inputs = make(map[string][]W)
		errs   []error
	)
	// scan input modules
	for iter.HasNext() {
		var (
			in   = iter.Next()
			name = in.Name()
		)
		// Record visited information
		visited[name] = true
		//
		if bytes, ok := input[name]; strict && !ok {
			errs = append(errs, fmt.Errorf("missing input \"%s\"", name))
		} else if ok && !BitsAligned(bytes, in) {
			errs = append(errs, fmt.Errorf("input \"%s\" has an incomplete row", name))
		} else if ok {
			inputs[name] = DecodeBits(bytes, in)
		}
	}
	//
	return inputs, errs
}

// Encode a set of output assignments into bit arrays, or return an error if a
// missing output is detected.
func encodeOutput[W Word[W]](iter iter.Iterator[Memory[W]], data map[string][]W, visited map[string]bool,
) (map[string]bit.Array, []error) {
	var (
		outputs = make(map[string]bit.Array)
		errs    []error
	)
	// scan output modules
	for iter.HasNext() {
		var (
			output = iter.Next()
			name   = output.Name()
		)
		// Record visited information
		visited[name] = true
		//
		if bytes, ok := data[name]; !ok {
			errs = append(errs, fmt.Errorf("missing output \"%s\"", name))
		} else {
			outputs[name] = EncodeBits(bytes, output)
		}
	}
	//
	return outputs, errs
}

func validateInputOutput[T any](data map[string]T, visited map[string]bool, msg string) (errs []error) {
	// sanity check for extraneous inputs/outputs
	for k := range data {
		if _, ok := visited[k]; !ok {
			errs = append(errs, fmt.Errorf("unknown %s \"%s\"", msg, k))
		}
	}
	//
	return errs
}

// ======================================================================================
// Helpers
// ======================================================================================

func bootAndRun[W Word[W], M Core[W]](pr Program[W], m M, in map[string]bit.Array, n uint64,
) (output map[string]bit.Array, traceable bool, steps uint64, errors []error) {
	var inputs map[string][]W
	// Decode inputs and boot machine
	if inputs, errors = DecodeInputs(pr, in); len(errors) != 0 {
		return nil, false, 0, errors
	} else if err := m.Boot("main", inputs); err != nil {
		return nil, false, 0, append(errors, err)
	} else if steps, err = ExecuteAll(m, n); err != nil {
		errors = append(errors, err)
		// Recognised failures don't prevent tracing.
		_, traceable = err.(*Failure)
	} else {
		// Encode outputs
		output, errors = EncodeOutputs(pr, m.Outputs())
		traceable = true
	}
	// Done
	return output, traceable, steps, errors
}

func constructTracingInterpreter[W Word[W], F Element[F], T Tracer[W, F, T]](pr Program[W], tracer T,
) *interpreter.Interpreter[W] {
	//
	var (
		bci = interpreter.New(pr, true).WithAccessLog()
		//
		handler = func(opcode uint32, _ bool) bool {
			// Extract state from the interpreter
			fid, pc, frame := interpreter.ExtractExecutingState(bci)
			// NOTE: don't clone the frame here (for now) since it is always
			// converted into a slice of field elements F.
			tracer.TraceFunctionLine(State[W]{fid, pc, isTerminalOpcode(opcode), frame})
			// don't interrupt
			return false
		}
	)
	// Register breakpoint handler to record all states generated during
	// tracing.
	bci = bci.
		// Register breakpoint handler to capture executing function's state.
		WithBreakpointHandler(handler).
		// Register failure handler to ensure failing traces can still be
		// checked against constraints (i.e. to ensure they are indeed
		// rejected).
		WithFailureHandler(func() { handler(encoding.FAIL, false) })
	//
	return bci
}

func constructTraceForInterpreter[W Word[W], F Element[F], T Tracer[W, F, T]](pr Program[W], fn string, nsteps uint64,
	tracer T) *interpreter.Interpreter[W] {
	var (
		funId uint16
		ok    bool
		clk   = util.NewCounter(nsteps)
	)
	// Locate function to be sharded.
	if funId, ok = pr.HasModule(fn); !ok {
		return nil
	}
	// Register breakpoint at start of target function.
	pr = pr.BreakPoint(funId, 0)
	// Construct interpreter with breakpoint
	var (
		// Check whether first instruction is also a vector terminator, as this
		// determines whether or not we should trace the line when the
		// breakpoint above triggers.
		entryIsTerminal = isEntryVectorTerminal(pr, funId)
		// Construct tracing interpreter
		bci = interpreter.New(pr, true).WithAccessLog()
		// Identify pc of break point in binary encoding
		bp, bp_ok = bci.Binary().AddressOf(funId)
		// Record the executing state as a trace row.
		traceLine = func(opcode uint32) {
			// Extract state from the interpreter
			fid, pc, frame := interpreter.ExtractExecutingState(bci)
			// NOTE: don't clone the frame here (for now) since it is always
			// converted into a slice of field elements F.
			tracer.TraceFunctionLine(State[W]{fid, pc, isTerminalOpcode(opcode), frame})
		}
		// Construct trace handler
		handler = func(opcode uint32, entry bool) bool {
			// Check whether break point for step count (or not).
			if bci.ProgramCounter() == bp.Offset {
				if entry && clk.Tick() {
					// interrupt when counter finished
					return true
				} else if !entryIsTerminal {
					return false
				}
			}
			// Extract state from the interpreter
			traceLine(opcode)
			// don't interrupt
			return false
		}
	)
	// Sanity check
	if !bp_ok {
		panic(fmt.Sprintf("missing breakpoint address for %s", fn))
	}
	// Register breakpoint handler to record all states generated during
	// tracing.
	bci = bci.
		// Register breakpoint handler to capture executing function's state.
		WithBreakpointHandler(handler).
		// Register failure handler to ensure failing traces can still be
		// checked against constraints (i.e. to ensure they are indeed
		// rejected).
<<<<<<< HEAD
		WithFailureHandler(func() { traceLine(encoding.FAIL) })
=======
		WithFailureHandler(func() { handler(encoding.FAIL, false) })
>>>>>>> cfd2f45a1 (fix: separate failure and breakpoint handlers)
	//
	return bci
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

// isEntryVectorTerminal checks whether the entry instruction of the given
// function is, in fact, also a "vector terminator".
func isEntryVectorTerminal[W Word[W]](program descriptor.Program[W], fid uint16) bool {
	var fn = program.Module(fid).(*descriptor.Function[W])
	//
	return interpreter.IsVectorTerminal(fn.Vectors()[0].Bytecodes[0])
}

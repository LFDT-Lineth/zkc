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

	"github.com/LFDT-Lineth/zkc/pkg/ir"
	"github.com/LFDT-Lineth/zkc/pkg/ir/air"
	"github.com/LFDT-Lineth/zkc/pkg/trace"
	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/array"
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/bit"
	"github.com/LFDT-Lineth/zkc/pkg/util/field"
	"github.com/LFDT-Lineth/zkc/pkg/util/lazy"
	tracer "github.com/LFDT-Lineth/zkc/pkg/zkc/constraints/trace"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm"
	log "github.com/sirupsen/logrus"
)

// Shard defines a component of a trace.
type Shard[F field.Element[F]] = trace.Shard[F]

// Element defines the type of field elements
type Element[F any] = field.Element[F]

// ShardDescriptor characterises a given shard as the combination of a
// checkpoint, plus the number of steps to execute from that checkpoint.
type ShardDescriptor struct {
	vm.CheckPoint
	// Steps counts the number of steps executed from the previous checkpoint (or)
	Steps uint64
}

// Tracer is a one-stop shop for building traces, including those required
// for preflight execution.
type Tracer[W vm.Word[W], F field.Element[F], E vm.Word[E]] struct {
	config           vm.TraceConfig
	executionProgram vm.Program[E]
	tracingProgram   vm.Program[W]
	gogenProgram     lazy.Value[vm.Program[vm.Uint]]
	constraints      air.Schema[F]
	builder          ir.TraceBuilder[F]
}

// NewTracer constructs a default trace builder which can be used for either
// tracing or preflight.
func NewTracer[W vm.Word[W], F Element[F], E vm.Word[E]](config vm.TraceConfig,
	executionProgram vm.Program[E],
	tracingProgram vm.Program[W],
	gogenProgram lazy.Value[vm.Program[vm.Uint]],
	constraints air.Schema[F]) Tracer[W, F, E] {
	//
	var builder = ir.NewTraceBuilder[F]().
		// NOTE: never use validation, as it hides constraint failures.
		WithValidation(false).
		WithParallelism(false).
		WithExpansion(true).
		WithPadding(config.PaddingStrategy())
	//
	return Tracer[W, F, E]{
		config,
		executionProgram,
		tracingProgram,
		gogenProgram,
		constraints,
		builder}
}

// BootAndTrace generates a suitable trace from the given inputs for the contraints
// embodied in this file.  This can return one (or more) errors if, for example,
// the input is malformed (e.g. is missing expected fields and/or contains
// unexpected fields).
func (p Tracer[W, F, E]) BootAndTrace(inputs map[string]bit.Array,
) (outputs map[string]bit.Array, tr util.Option[trace.LazyTrace[F]], errors []error) {
	// Check whether we have a sharding strategy
	if p.config.ShardingStrategy().IsEmpty() {
		return p.bootAndTraceUnsharded(inputs)
	}
	// apply sharding strategy
	outputs, shards, errors := p.bootAndShard(inputs)
	// Perform tracing in parallel (or sequentially)
	futures := p.traceCheckPoints(shards, vm.IndexOutputs(p.tracingProgram, outputs))
	// Done
	return outputs, util.Some(trace.NewLazyTrace(futures...)), errors
}

// unsharded BootAndTrace simply traces directly.
func (p Tracer[W, F, E]) bootAndTraceUnsharded(inputs map[string]bit.Array,
) (outputs map[string]bit.Array, tr util.Option[trace.LazyTrace[F]], errors []error) {
	var (
		shard util.Option[trace.Shard[F]]
	)
	// No strategy, therefore trace sequentially
	shard, outputs, errors = bootAndTrace[W, F](p.tracingProgram, inputs)
	// Sanity check whether can continue or not
	if shard.IsEmpty() {
		// No, have an unrecoverable error
		return outputs, util.None[trace.LazyTrace[F]](), errors
	}
	// Convert into a future
	future := func() (util.Option[trace.Shard[F]], []error) {
		// Perform trace expansion
		var shard, errs = p.builder.BuildShard(p.constraints, shard.Unwrap())
		// Repackage
		return util.Some(shard), errs
	}
	// Done
	return outputs, util.Some(trace.NewLazyTrace(future)), errors
}

func (p Tracer[W, F, E]) bootAndShard(inputs map[string]bit.Array,
) (outputs map[string]bit.Array, shards []ShardDescriptor, errors []error) {
	var (
		strategy = vm.NewCheckPointer(p.config.ShardingStrategy().Unwrap(),
			func(steps uint64, cp vm.CheckPoint) {
				var n = len(shards)
				// Update count for previous shard
				if n > 0 {
					shards[n-1].Steps = steps
				}
				// Construct shard with default number of steps
				shards = append(shards, ShardDescriptor{CheckPoint: cp, Steps: math.MaxUint64})
			})
		//
		traceable bool
	)
	// fast mode execution to generate checkpoints
	if gogen := p.config.GoGen(); gogen.HasValue() {
		// TODO: drop gogen program and use execution program directly.  See
		// #2332
		outputs, traceable, errors = checkpointWithGogen(p.gogenProgram(), inputs, strategy, gogen.Unwrap())
	} else {
		outputs, traceable, errors = checkpointWithInterpreter(p.executionProgram, inputs, strategy)
	}
	// Sanity check
	if !traceable {
		return outputs, nil, errors
	}
	// Done
	return outputs, shards, errors
}

func (p Tracer[W, F, E]) traceCheckPoints(shards []ShardDescriptor, outputs [][]byte,
) (jobs []trace.Future[F]) {
	var (
		shardFn = p.config.ShardingStrategy().Unwrap().Pivot()
		//
		futures, _, _ = mapShardDescriptors(shards,
			func(sid uint, steps uint64, cp vm.CheckPoint) (trace.Future[F], error) {
				return func() (util.Option[Shard[F]], []error) {
					// Replicate outputs
					cp.ReplicateOutputs(outputs)
					// Trace ith shard
					shardSteps, oshard, errs1 := restoreAndTrace[W, F](p.tracingProgram, cp, shardFn, steps)
					// Sanity check what happened
					if oshard.IsEmpty() {
						// Log failure
						log.Error("[SHARD ", sid, "] tracing failed (", shardSteps, " steps)")
						return util.None[Shard[F]](), errs1
					}
					// Perform trace expansion
					shard, errs2 := p.builder.BuildShard(p.constraints, oshard.Unwrap())
					// Log stats
					log.Debug("[SHARD ", sid, "] traced execution (", shardSteps, " steps)")
					// Done
					return util.Some(shard), append(errs1, errs2...)
				}, nil
			})
	)
	//
	return futures
}

// bootAndTrace boots a machine from the given inputs and traces according to
// the given strategy.  Two kinds of error can arise during this: (i) a
// recognised machine failure which is expected under the right circumstances
// (e.g. executing a fail instruction); (ii) an internal machine failure which
// is not expected (and signals some kind of bug somewhere).  A shard is
// returned when the given execution can be traced (i.e. when no errors in the
// latter category arise).
func bootAndTrace[W vm.Word[W], F Element[F]](pr vm.Program[W], input map[string]bit.Array,
) (trace util.Option[Shard[F]], output map[string]bit.Array, errs []error) {
	//
	var (
		steps     uint64
		traceable bool
		// Initialise tracer
		tracer = tracer.NewFullTracer[W, F](pr)
		//
		stats = util.NewPerfStats()
	)
	// construct tracing interpreter
	bci := constructTracingInterpreter(pr, tracer)
	// Execute machine in chunks of 1K steps
	if output, traceable, steps, errs = vm.BootAndExecute(pr, bci, input, math.MaxUint); !traceable {
		return util.None[Shard[F]](), nil, errs
	}
	//
	stats.Log(fmt.Sprintf("Machine execution (%d steps)", steps))
	// Apply post processing
	array.Apply(bci.ExtractMemory(), func(_ uint, p util.Pair[uint16, vm.RuntimeMemory[W]]) {
		tracer.TraceMemory(p.Left, p.Right, pr.Field())
	})
	// Done
	stats.Log("Trace processing")
	// Success, build trace
	return util.Some(tracer.Build()), output, errs
}

// restoreAndTrace restores a machine from the given checkpoint and traces
// according to the given strategy.  Two kinds of error can arise during this:
// (i) a recognised machine failure which is expected under the right
// circumstances (e.g. executing a fail instruction); (ii) an internal machine
// failure which is not expected (and signals some kind of bug somewhere).  The
// traceable flag holds when the given execution can be traced (i.e. when no
// errors in the latter category arise).
func restoreAndTrace[W vm.Word[W], F Element[F]](pr vm.Program[W], cp vm.CheckPoint,
	fn string, nsteps uint64) (steps uint64, trace util.Option[Shard[F]], errs []error) {
	//
	var (
		traceable bool
		// Intialise tracer
		tracer = tracer.NewFullTracer[W, F](pr)
	)
	// construct tracing interpreter
	bci := constructTraceForInterpreter(pr, fn, nsteps, tracer)
	// Sanity check error arising construct the interpreter.
	if bci == nil {
		return 0, util.None[Shard[F]](), []error{
			fmt.Errorf("unknown function \"%s\"", fn),
		}
	}
	// Execute the given machine
	if steps, traceable, errs = restoreAndExecute(bci, cp, math.MaxUint); !traceable {
		return steps, util.None[Shard[F]](), errs
	}
	// Apply post processing
	array.Apply(bci.ExtractMemory(), func(_ uint, p util.Pair[uint16, vm.RuntimeMemory[W]]) {
		tracer.TraceMemory(p.Left, p.Right, pr.Field())
	})
	//
	return steps, util.Some(tracer.Build()), errs
}

// restoreAndExecute restores the given machine from a checkpoint, and continues
// executing in chunks of n steps at a time.  Two kinds of error can arise
// during this: (i) a recognised machine failure which is expected under the
// right circumstances (e.g. executing a fail instruction); (ii) an internal
// machine failure which is not expected (and signals some kind of bug
// somewhere).  The traceable flag holds when the given execution can be traced
// (i.e. when no errors in the latter category arise).
func restoreAndExecute[W vm.Word[W], M vm.Core[W]](m M, cp vm.CheckPoint, n uint64,
) (steps uint64, traceable bool, errs []error) {
	//
	var (
		err error
	)
	// Restore machine state from checkpoint
	m.Restore(cp)
	// Execute until termination or interruption.
	if steps, err = vm.ExecuteAll(m, n); err != nil {
		errs = append(errs, err)
		// Recognised failures don't prevent tracing.
		_, traceable = err.(*vm.Failure)
	} else {
		// Success
		traceable = true
	}
	//
	return steps, traceable, errs
}

func constructTracingInterpreter[W vm.Word[W], F Element[F]](pr vm.Program[W], tracer tracer.FullTracer[W, F],
) *vm.Interpreter[W] {
	//
	var (
		bci = vm.NewTracingInterpreter(pr).WithAccessLog()
		//
		handler = func(opcode uint32, _ bool) bool {
			// Extract state from the interpreter
			fid, pc, frame := bci.ExecutingState()
			// NOTE: don't clone the frame here (for now) since it is always
			// converted into a slice of field elements F.
			tracer.TraceFunctionLine(vm.NewState[W](fid, pc, opcode, frame))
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
		WithFailureHandler(func() { handler(vm.ROP_FAIL, false) })
	//
	return bci
}

func constructTraceForInterpreter[W vm.Word[W], F Element[F]](pr vm.Program[W], fn string, nsteps uint64,
	tracer tracer.FullTracer[W, F]) *vm.Interpreter[W] {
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
		bci = vm.NewTracingInterpreter(pr).WithAccessLog()
		// Identify pc of break point in binary encoding
		bp, bp_ok = bci.Binary().AddressOf(funId)
		// Record the executing state as a trace row.
		traceLine = func(opcode uint32) {
			// Extract state from the interpreter
			fid, pc, frame := bci.ExecutingState()
			// NOTE: don't clone the frame here (for now) since it is always
			// converted into a slice of field elements F.
			tracer.TraceFunctionLine(vm.NewState[W](fid, pc, opcode, frame))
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
		WithFailureHandler(func() { traceLine(vm.ROP_FAIL) })
	//
	return bci
}

// isEntryVectorTerminal checks whether the entry instruction of the given
// function is, in fact, also a "vector terminator".
func isEntryVectorTerminal[W vm.Word[W]](program vm.Program[W], fid uint16) bool {
	var (
		fn = program.Module(fid).(*vm.Function[W])
		b  = fn.Vectors()[0].Bytecodes[0]
	)
	//
	switch b := b.(type) {
	case *vm.BytecodeJmp[W]:
		return true
	case *vm.BytecodeRet[W]:
		return true
	case *vm.BytecodeCall[W]:
		// A tail call terminates its vector (the frame is reused rather than
		// returned to), so its row must be recorded here.
		return b.Never
	default:
		return false
	}
}

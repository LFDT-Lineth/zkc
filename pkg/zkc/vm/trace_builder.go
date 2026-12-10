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
	"math"

	"github.com/LFDT-Lineth/zkc/pkg/ir"
	"github.com/LFDT-Lineth/zkc/pkg/ir/air"
	"github.com/LFDT-Lineth/zkc/pkg/schema/register"
	"github.com/LFDT-Lineth/zkc/pkg/trace"
	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/array"
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/bit"
	"github.com/LFDT-Lineth/zkc/pkg/util/field"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/checkpoint"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/descriptor"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/interpreter"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/word"
	log "github.com/sirupsen/logrus"
)

// Shard defines a component of a trace.
type Shard[F field.Element[F]] = trace.Shard[F]

// Element defines the type of field elements
type Element[F any] = field.Element[F]

// Tracer defines a generic mechanism for building a trace in real time as data
// is generated during tracing itself.
type Tracer[W Word[W], F Element[F], T any] interface {
	// Initialise tracer for the given program.
	Init(Program[W]) T
	// Append a line for the given function to the trace.
	TraceFunctionLine(line State[W])
	// Construct the trace for a given memory of some kind
	TraceMemory(mid uint16, m RuntimeMemory[W], cfg field.Config)
	// Build the final trace
	Build() trace.Shard[F]
}

// TraceBuilder provides a generic mechanism for tracing a given program, and
// abstracts the myriad different ways this can be done (e.g. sharding,
// parallelism, etc).
type TraceBuilder[W Word[W], F field.Element[F], T Tracer[W, F, T], E Word[E]] struct {
	config            TraceConfig
	builder           ir.TraceBuilder[F]
	executionProgram  Program[E]
	tracingProgram    Program[W]
	gogenProgram      Program[Uint]
	constraints       air.Schema[F]
	rawShardTransform func(trace.Shard[F]) (trace.Shard[F], error)
}

// NewTraceBuilder constructs a default tracer builder which, most likely,
// should be further configured before use.
func NewTraceBuilder[W Word[W], F Element[F], T Tracer[W, F, T], E Word[E]](config TraceConfig,
	executionProgram Program[E], tracingProgram Program[W], gogenProgram Program[Uint],
	constraints air.Schema[F]) TraceBuilder[W, F, T, E] {
	//
	builder := ir.NewTraceBuilder[F]().
		// NOTE: never use validation, as it hides constraint failures.
		WithValidation(false).
		WithParallelism(false).
		WithExpansion(true).
		WithPadding(config.PaddingStrategy())
		//
	return TraceBuilder[W, F, T, E]{config,
		builder,
		executionProgram,
		tracingProgram,
		gogenProgram,
		constraints,
		nil}
}

// WithRawShardTransform sets an optional transformation to apply to each raw
// traced shard before padding and constraint expansion.
func (p TraceBuilder[W, F, T, E]) WithRawShardTransform(
	transform func(trace.Shard[F]) (trace.Shard[F], error),
) TraceBuilder[W, F, T, E] {
	p.rawShardTransform = transform
	return p
}

// BootAndTrace generates a suitable trace from the given inputs for the contraints
// embodied in this file.  This can return one (or more) errors if, for example,
// the input is malformed (e.g. is missing expected fields and/or contains
// unexpected fields).
func (p TraceBuilder[W, F, T, E]) BootAndTrace(inputs map[string]bit.Array,
) (outputs map[string]bit.Array, tr util.Option[trace.LazyTrace[F]], errors []error) {
	// Check whether we have a sharding strategy
	if p.config.shardingStrategy.IsEmpty() {
		return p.bootAndTraceUnsharded(inputs)
	}
	// apply sharding strategy
	return p.bootAndTraceShards(inputs)
}

// unsharded BootAndTrace simply traces directly.
func (p TraceBuilder[W, F, T, E]) bootAndTraceUnsharded(inputs map[string]bit.Array,
) (outputs map[string]bit.Array, tr util.Option[trace.LazyTrace[F]], errors []error) {
	var (
		shard util.Option[trace.Shard[F]]
	)
	// No strategy, therefore trace sequentially
	shard, outputs, errors = BootAndTrace[W, F, T](p.tracingProgram, inputs)
	// Sanity check whether can continue or not
	if shard.IsEmpty() {
		// No, have an unrecoverable error
		return outputs, util.None[trace.LazyTrace[F]](), errors
	}
	// Convert into a future
	future := func() (util.Option[trace.Shard[F]], []error) {
		// Perform trace expansion
		var shard, errs = p.buildShard(shard.Unwrap())
		// Repackage
		return util.Some(shard), errs
	}
	// Done
	return outputs, util.Some(trace.NewLazyTrace(future)), errors
}

// Sharded BootAndTrace performs sharding according to the given sharding
// strategy.
func (p TraceBuilder[W, F, T, E]) bootAndTraceShards(inputs map[string]bit.Array,
) (outputs map[string]bit.Array, tr util.Option[trace.LazyTrace[F]], errors []error) {
	var (
		shards []ShardDescriptor
		//
		strategy = NewCheckPointer(p.config.shardingStrategy.Unwrap(), func(steps uint64, cp CheckPoint) {
			var n = len(shards)
			// Update count for previous shard
			if n > 0 {
				shards[n-1].Steps = steps
			}
			// Construct shard with default number of steps
			shards = append(shards, ShardDescriptor{CheckPoint: cp, Steps: math.MaxUint64})
		})
		//
		futures   []trace.Future[F]
		traceable bool
	)
	// fast mode execution to generate checkpoints
	if gogen := p.config.GoGen(); gogen.HasValue() {
		// TODO: drop gogen program and use execution program directly.  See
		// #2332
		outputs, traceable, errors = BootAndCheckpointWithGogen(p.gogenProgram, inputs, strategy, gogen.Unwrap())
	} else {
		outputs, traceable, errors = BootAndCheckpoint(p.executionProgram, inputs, strategy)
	}
	// Sanity check
	if !traceable {
		return outputs, util.None[trace.LazyTrace[F]](), errors
	}
	// Perform tracing in parallel (or sequentially)
	futures = p.traceCheckPoints(shards, indexOutputs(p.tracingProgram, outputs))
	// Done
	return outputs, util.Some(trace.NewLazyTrace(futures...)), errors
}

// buildShard expands a shard as produced by tracing into a complete shard for
// the constraints.  This happens in three steps:
//
//  1. The traced modules are padded, according to the padding strategy.
//  2. The trace is expanded, which fills every computed column.  This includes
//     those of the modules which are entirely computed (i.e. the recursive
//     range modules, which have no counterpart in the tracing program).  Since
//     the traced modules are already padded at this point, the values held in
//     their padding rows are accounted for.
//  3. The entirely computed modules are padded, according to the same strategy.
//     This cannot happen any earlier, since their height is only known once
//     they are filled.
func (p TraceBuilder[W, F, T, E]) buildShard(raw trace.Shard[F]) (trace.Shard[F], []error) {
	if p.rawShardTransform != nil {
		var err error
		if raw, err = p.rawShardTransform(raw); err != nil {
			return raw, []error{err}
		}
	}
	// Steps 1 and 2
	shard, errs := p.builder.BuildShard(p.constraints, raw)
	//
	if len(errs) > 0 {
		return shard, errs
	}
	// Step 3.  The modules of the constraints begin with those of the tracing
	// program, hence any which follow are entirely computed.
	return padModulesFrom(uint(len(p.tracingProgram.Modules())), p.constraints, shard, p.config.PaddingStrategy()), nil
}

// padModulesFrom pads every module of the given shard from a given index
// onwards, adding front padding up to the height determined by the padding
// strategy (exactly as is done for the traced modules prior to expansion).
func padModulesFrom[F Element[F]](first uint, schema air.Schema[F], shard trace.Shard[F],
	padding ir.PaddingStrategy) trace.Shard[F] {
	//
	var modules = shard.Modules().Collect()
	//
	for mid := first; mid < uint(len(modules)); mid++ {
		var (
			scMod  = schema.Module(mid)
			trMod  = modules[mid]
			height = trMod.Height()
			// The least height permitted is determined by the shifts used in
			// the module's constraints.
			front, back uint
		)
		//
		for iter := scMod.Constraints(); iter.HasNext(); {
			bounds := iter.Next().Bounds(mid)
			front, back = max(front, bounds.Start), max(back, bounds.End)
		}
		// Only pad when the module falls short of its target.
		if target := padding(max(front+back+1, height), 1); target > height {
			var columns = make([]array.Array[F], trMod.Width())
			//
			for i := range columns {
				reg := scMod.Register(register.NewId(uint(i)))
				columns[i] = trMod.Column(uint(i)).Pad(target-height, reg.Padding())
			}
			//
			modules[mid] = trace.NewModule(trMod.Descriptor(), columns...)
		}
	}
	//
	return trace.NewShard(modules)
}

func (p TraceBuilder[W, F, T, E]) traceCheckPoints(shards []ShardDescriptor, outputs [][]byte,
) (jobs []trace.Future[F]) {
	var (
		shardFn = p.config.shardingStrategy.Unwrap().Pivot()
		futures = make([]trace.Future[F], len(shards))
	)
	//
	for i, shard := range shards {
		// Construct ith tracing future
		futures[i] = func() (util.Option[Shard[F]], []error) {
			var shardSteps = shard.Steps
			// Increment steps for all except first (and last) shard as
			// restoring at the exact point the breakpoint was triggered will
			// naturally trigger it again (i.e. we get an extra trigger).
			// Observe that the last shard can have MaxUint64 steps, which is
			// taken to mean "all remaining steps".
			if i != 0 && shardSteps != math.MaxUint64 {
				shardSteps++
			}
			// Replicate outputs
			replicateOutputs(shard.CheckPoint, outputs)
			// Trace ith shard
			shardSteps, oshard, errs1 := RestoreAndTraceFor[W, F, T](p.tracingProgram, shard.CheckPoint, shardFn, shardSteps)
			// Sanity check what happened
			if oshard.IsEmpty() {
				// Log failure
				log.Error("[SHARD ", i, "] tracing failed (", shardSteps, " steps)")
				return util.None[Shard[F]](), errs1
			}
			// Perform trace expansion
			shard, errs2 := p.buildShard(oshard.Unwrap())
			// Log stats
			log.Debug("[SHARD ", i, "] traced execution (", shardSteps, " steps)")
			// Done
			return util.Some(shard), append(errs1, errs2...)
		}
	}
	//
	return futures
}

// replicateOutputs overwrites the checkpointed contents of every output memory
// with the (final) replicated output, so that each shard observes the complete
// output from the start.  The outputs must already be in checkpoint page
// format (see indexOutputs).
func replicateOutputs(cp CheckPoint, outputs [][]byte) {
	var memories = cp.Memories()
	// Overwrite contents of output memories replicated output.
	for i, mem := range memories {
		var mid = mem.ModuleId()
		//
		if bytes := outputs[mid]; bytes != nil {
			page := checkpoint.NewPage(0, bytes)
			memories[i] = checkpoint.NewMemory(mid, 0, page)
		}
	}
}

// indexOutputs converts the (byte-encoded) outputs obtained from the standard
// encoding into checkpoint page format, indexed by module identifier.  The two
// encodings differ: EncodeBits packs cells tightly by bitwidth, whereas
// checkpoint pages (see WriteOnce.Checkpoint / Pack) use a whole number of
// bytes per cell. Hence, the outputs are decoded back into words and repacked.
func indexOutputs[W word.Word[W]](p Program[W], outputs map[string]bit.Array) [][]byte {
	var indexed = make([][]byte, len(p.Modules()))

	for mid, m := range p.Modules() {
		if m, ok := m.(*descriptor.Memory[W]); ok && m.IsWriteOnly() {
			if bytes, ok := outputs[m.Name()]; ok {
				words := DecodeBits(bytes, *m)
				indexed[mid] = interpreter.Pack(p.Field(), m.DataRegisters(), words)
			}
		}
	}
	//
	return indexed
}

// ============================================================================
// Helpers
// ============================================================================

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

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

	"github.com/LFDT-Lineth/zkc/pkg/ir/builder"
	sc "github.com/LFDT-Lineth/zkc/pkg/schema"
	"github.com/LFDT-Lineth/zkc/pkg/trace"
	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/array"
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/bit"
	"github.com/LFDT-Lineth/zkc/pkg/util/field"
	tracer "github.com/LFDT-Lineth/zkc/pkg/zkc/constraints/trace"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm"
)

// BootAndPreflight generates a suitable trace from the given inputs for the
// contraints embodied in this file.  This can return one (or more) errors if,
// for example, the input is malformed (e.g. is missing expected fields and/or
// contains unexpected fields).
func (p Tracer[W, F, E]) BootAndPreflight(inputs map[string]bit.Array) (
	outputs map[string]bit.Array, tr util.Option[trace.Trace[F]], errors []error) {
	//
	var (
		steps     uint64
		traceable bool
		stats     = util.NewPerfStats()
		strategy  = p.config.ShardingStrategy()
		//
		recorder = newPreFlightRecorder(p.executionProgram, p.constraints)
		//
		handler = func(reset bool, bci *vm.Interpreter[E]) {
			var fid, _, frame = bci.ExecutingState()
			// Record bus send (from caller)
			recorder.recordInteraction(fid, true, frame)
			// Check for shard boundary
			if reset {
				recorder.finaliseShard()
			}
			// Record bus receive (to callee)
			recorder.recordInteraction(fid, false, frame)
		}
	)
	// Run preflight using the interpreter (for now)
	outputs, traceable, steps, errors = preflightWithInterpreter[E, F](p.executionProgram, inputs, strategy, handler)
	// Handle padding
	if traceable {
		var padded = array.Map(recorder.Finalise(), func(_ uint, shard trace.Shard[F]) trace.Shard[F] {
			return builder.PadPreflight(p.config.PaddingStrategy(), p.constraints, shard)
		})
		//
		tr = util.Some(trace.Trace[F](padded))
		// Log stats
		stats.Log(fmt.Sprintf("Preflight execution (%s steps, %d checkpoints, %s cells)",
			util.HumanCount(steps), len(padded), util.HumanCount(tr.Unwrap().CellCount())))
	}
	//
	return outputs, tr, errors
}

// Boot the given machine from the inputs, executes it whilst recording the
// necessary preflight data, and finally extracts any outputs arising.  Two
// kinds of error can arise during this: (i) a recognised machine failure which
// is expected under the right circumstances (e.g. executing a fail
// instruction); (ii) an internal machine failure which is not expected (and
// signals some kind of bug somewhere).  The preflight data is always returned
// unless the latter holds.
func preflightWithInterpreter[W vm.Word[W], F field.Element[F]](pr vm.Program[W], in map[string]bit.Array,
	sharding util.Option[vm.ShardingStrategy], handler func(bool, *vm.Interpreter[W]),
) (output map[string]bit.Array, traceable bool, steps uint64, errors []error) {
	// Locate the function whose calls are to be checkpointed.
	for i := range pr.Width() {
		var ith = pr.Module(uint16(i))
		if f, ok := ith.(*vm.Function[W]); ok && f.Kind().IsGlobal() {
			pr = pr.BreakPoint(uint16(i), 0)
		}
	}
	// Register a breakpoint at both the boot and shard function's entry, and
	// build an interpreter around this.
	bci := vm.NewBytecodeInterpreter(pr)
	// Write a checkpoint as a hex string, one per line.  The counter governs how
	// frequently this actually fires: it triggers every interval entries of fn.
	bci.WithBreakpointHandler(createPreflightHandler(sharding, bci, handler))
	// Run the program
	output, traceable, steps, errors = vm.BootAndExecute(pr, bci, in, math.MaxUint64)
	// Done
	return output, traceable, steps, errors
}

func createPreflightHandler[W vm.Word[W]](sharding util.Option[vm.ShardingStrategy], bci *vm.Interpreter[W],
	handler func(bool, *vm.Interpreter[W])) func(_ uint32, entry bool) bool {
	//
	if sharding.IsEmpty() {
		// Non sharding case
		return func(_ uint32, entry bool) bool {
			handler(false, bci)
			// never interrupt
			return false
		}
	}
	// Sharded case
	return createShardedPreflightHandler(sharding.Unwrap(), bci, handler)
}

func createShardedPreflightHandler[W vm.Word[W]](strategy vm.ShardingStrategy, bci *vm.Interpreter[W],
	handler func(bool, *vm.Interpreter[W])) func(_ uint32, entry bool) bool {
	// record how many checkpoints
	var clocked = strategy.Clock()
	//
	return func(_ uint32, entry bool) bool {
		// Determine reset line
		var reset = entry && clocked()
		// Trigger handler
		handler(reset, bci)
		// Don't interrupt
		return false
	}
}

// PreFlightRecorder is used for recording "preflight data".  More specifically,
// the set of all messages sent or received on any bus during execution of the
// entire program.  For example, when a global function is invoked its arguments
// correspond to a message which is both sent and received on the bus of global
// function (recall that global functions have no returns).  Other forms of
// interactions include those required for managing the various forms of
// supported read/write memory.
type PreFlightRecorder[W vm.Word[W], F field.Element[F]] struct {
	program vm.Program[W]
	// Schema provides low-level info
	schema sc.Schema[F]
	// Mapping of program modules to mailboxes
	mboxes []uint16
	// Accumulated preflight data
	data []trace.ModuleBuilder[W]
	// Scratch buffer for constructing rows (sized for the widest module).
	row []W
	//
	shards []trace.Shard[F]
}

// newPreFlightRecorder constructs a new preflight recorder from the given
// program.  This constructs an appropriate bytecode interpreter for executing
// the underlying program with breakpoints for each global function, thereby
// allowing their bus interactions to be recorded.
func newPreFlightRecorder[W vm.Word[W], F field.Element[F]](program vm.Program[W], schema sc.Schema[F],
) PreFlightRecorder[W, F] {
	var (
		modules = program.Modules()
		data    = make([]trace.ModuleBuilder[W], uint(len(modules)))
		width   uint
		mboxes  = make([]uint16, schema.Width())
	)
	// Configure breakpoints for all global functions (since only these have bus
	// interactions).
	for mid, m := range modules {
		if f, ok := m.(*vm.Function[W]); ok && f.Kind().IsGlobal() {
			var (
				fid            = util.Cast[uint16](mid)
				mboxId, mboxOk = schema.HasModule(ToMailboxName(f.Name()))
			)
			//
			util.Assert(mboxOk, "global function \"%s\" missing mailbox", f.Name())
			//
			data[fid] = *trace.InitModuleBuilder[W](toMailboxDescriptor(f))
			mboxes[fid] = util.Cast[uint16](mboxId)
			width = max(width, data[fid].Width())
		}
	}
	//
	return PreFlightRecorder[W, F]{program, schema, mboxes, data, make([]W, width), nil}
}

// Finalise recorded preflight data for the target field.
func (p *PreFlightRecorder[W, F]) Finalise() trace.Trace[F] {
	// Finalise last shard
	p.finaliseShard()
	// Done
	return trace.Trace[F](p.shards)
}

func (p *PreFlightRecorder[W, F]) finaliseShard() {
	var (
		field   = p.program.Field()
		modules = make([]trace.Module[F], p.schema.Width())
		tmp     F
	)
	// Sanity check
	util.Assert(field.Modulus().Cmp(tmp.Modulus()) == 0, "mismatched field element and config")
	//
	for i, m := range p.data {
		var mbox = p.mboxes[i]
		// Convert ith module
		modules[mbox] = convertModule[W, F](field, m.Build())
		// Reset module
		trace.ResetModuleBuilder(&p.data[i])
	}
	// append current shard
	p.shards = append(p.shards, trace.NewShard(modules))
}

// Record bus interaction for currently executing function.  Each row consists
// of the timestamps for the function's effects, followed by its arguments.
// This matches the signature of the function in the tracing program, where
// the stamps are threaded as additional inputs (see ThreadTimestamps).
func (p *PreFlightRecorder[W, F]) recordInteraction(fid uint16, call bool, frame []W) {
	var (
		zero  = vm.Const64[W](0)
		one   = vm.Const64[W](1)
		width = p.data[fid].Width()
		// Extract state from the interpreter
		row = p.row[:width]
		// send line
		send = width - 3
		// receive line
		recv = width - 2
		// return line
		ret = width - 1
	)
	// Copy everything upto send line
	copy(p.row, frame)
	// function call corresponds to send
	if call {
		row[send] = one
		row[recv] = zero
	} else {
		row[send] = zero
		row[recv] = one
	}
	// Return line always high in non-padding region
	row[ret] = one
	// Append data row
	p.data[fid].Append(row...)
}

// Construct the module descriptor for a given global function, consisting of
// a stamp column for each memory in its effects followed by its signature.
// This matches the layout of the function's inputs after timestamp threading.
func toMailboxDescriptor[W vm.Word[W]](f *vm.Function[W]) trace.ModuleDescriptor {
	var (
		u1 = util.Some[uint](1)
		//
		signatureWidth = f.NumInputOutputs()
		// mailbox name
		name = ToMailboxName(f.Name())
		// Convert registers which make up the signature of this function into
		// column descriptors.
		columns = array.Map(f.Registers()[:signatureWidth], func(_ uint, r vm.Register[W]) trace.ColumnDescriptor {
			return trace.NewColumnDescriptor(r.Name().String(), r.Bitwidth())
		})
	)
	//
	columns = append(columns, trace.NewColumnDescriptor(tracer.SEND_NAME, u1))
	columns = append(columns, trace.NewColumnDescriptor(tracer.RECV_NAME, u1))
	columns = append(columns, trace.NewColumnDescriptor(tracer.RET_NAME, u1))
	//
	return trace.NewModuleDescriptor(name, columns)
}

func convertModule[W vm.Word[W], F Element[F]](field field.Config, mod trace.Module[W]) trace.Module[F] {
	var (
		columns []trace.ColumnDescriptor
		data    []array.Array[F]
	)
	//
	for i, col := range mod.Descriptor().Columns {
		var (
			nCols = splitColumnDescriptor(field, col)
			nData = splitColumnData[W, F](nCols, mod.Column(uint(i)))
		)
		// Reverse in place so as to ensure that most-significant limb comes first.
		array.ReverseInPlace(nCols)
		array.ReverseInPlace(nData)
		//
		columns = append(columns, nCols...)
		data = append(data, nData...)
	}
	//
	return trace.NewModule(trace.NewModuleDescriptor(mod.Name(), columns), data...)
}

// Split given column descriptor into limb descriptors organised with the least
// significant limb coming first.
func splitColumnDescriptor(field field.Config, desc trace.ColumnDescriptor) []trace.ColumnDescriptor {
	var limbWidths []uint
	// Handle native field case first
	if desc.Bitwidth.IsEmpty() {
		return []trace.ColumnDescriptor{desc}
	}
	// Apply splitting algorithm
	limbWidths = vm.LimbWidths(field.RegisterWidth, desc.Bitwidth.Unwrap())
	// Reconstruct descriptors
	if len(limbWidths) <= 1 {
		// NOTE: to be consistent with register splitting elsewhere, naming of
		// limbs only uses the extended notation (e.g. "X'1") when there is more
		// than one limb.  This includes zero-width columns, which have no limbs.
		return []trace.ColumnDescriptor{desc}
	}
	//
	return array.Map(limbWidths, func(i uint, bitwidth uint) trace.ColumnDescriptor {
		var name = fmt.Sprintf("%s'%d", desc.Name, i)
		//
		return trace.NewColumnDescriptor(name, util.Some(bitwidth))
	})
}

// Split given data according to the given column descriptors (which are
// organised in with the least significant limb coming first).  A native column
// (i.e. one without a bitwidth) is never split, hence is converted directly.
func splitColumnData[W vm.Word[W], F Element[F]](cols []trace.ColumnDescriptor, data array.Array[W]) []array.Array[F] {
	var native = len(cols) == 1 && cols[0].Bitwidth.IsEmpty()
	// Determine whether native or non-native case.
	if native {
		return splitNativeColumnData[W, F](data)
	}
	//
	return splitFixedColumnData[W, F](cols, data)
}

// Convert native column data directly into a single column of field elements.
func splitNativeColumnData[W vm.Word[W], F Element[F]](data array.Array[W]) []array.Array[F] {
	var (
		limb = array.Alloc[F](math.MaxUint)
	)
	// Convert each row directly
	for row := range data.Len() {
		limb.Append(wordToElement[W, F](data.Get(row)))
	}
	//
	return []array.Array[F]{limb.Build()}
}

// Split fixed-width column data into limbs, with the least significant limb
// first.
func splitFixedColumnData[W vm.Word[W], F Element[F]](cols []trace.ColumnDescriptor, arr array.Array[W],
) []array.Array[F] {
	var (
		limbs  = make([]array.MutArray[F], len(cols))
		result = make([]array.Array[F], len(cols))
	)
	// Allocate limb arrays
	for i, col := range cols {
		limbs[i] = array.Alloc[F](col.Bitwidth.Unwrap())
	}
	// Convert over all data
	for row := range arr.Len() {
		var value = arr.Get(row)
		//
		for i, limb := range limbs {
			var width = cols[i].Bitwidth.Unwrap()
			limb.Append(wordToElement[W, F](value.Slice(width)))
			value = value.Shr64(uint64(width))
		}
	}
	// Finalise limb arrays
	for i, limb := range limbs {
		result[i] = limb.Build()
	}
	//
	return result
}

// Convert a word into a field element, assuming its value is below the field
// modulus.  Values which fit within 64 bits avoid the (allocating) byte
// conversion.
func wordToElement[W vm.Word[W], F Element[F]](value W) F {
	var element F
	//
	if value.FitsWithin(64) {
		return element.SetUint64(value.Uint64())
	}
	//
	return element.SetBytes(value.Bytes())
}

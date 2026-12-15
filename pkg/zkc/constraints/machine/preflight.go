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
	log "github.com/sirupsen/logrus"
)

// BootAndPreflight generates a suitable trace from the given inputs for the
// contraints embodied in this file.  This can return one (or more) errors if,
// for example, the input is malformed (e.g. is missing expected fields and/or
// contains unexpected fields).
func (p Tracer[W, F, E]) BootAndPreflight(inputs map[string]bit.Array) (
	outputs map[string]bit.Array, tr util.Option[trace.LazyTrace[F]], errors []error) {
	//
	var (
		shards  []ShardDescriptor
		futures []trace.Future[F]
	)
	// Determine whether sharding or not
	if p.config.ShardingStrategy().IsEmpty() {
		return p.bootAndPreflightUnsharded(inputs)
	}
	// apply sharding strategy
	if outputs, shards, errors = p.bootAndShard(inputs); shards == nil {
		return outputs, util.None[trace.LazyTrace[F]](), errors
	}
	// trace checkpoints
	futures = p.preflightCheckPoints(shards)
	// Done
	return outputs, util.Some(trace.NewLazyTrace(futures...)), errors
}

func (p Tracer[W, F, E]) bootAndPreflightUnsharded(inputs map[string]bit.Array,
) (outputs map[string]bit.Array, tr util.Option[trace.LazyTrace[F]], errors []error) {
	var (
		traceable bool
		recorder  = newPreFlightRecorder(p.executionProgram, p.constraints)
		pr        = p.executionProgram
	)
	// Apply breakpoints to intercept all global functions.
	for i := range pr.Width() {
		var ith = pr.Module(uint16(i))
		if f, ok := ith.(*vm.Function[E]); ok && f.Kind().IsGlobal() {
			pr = pr.BreakPoint(uint16(i), 0)
		}
	}
	// Build an interpreter around program with breakpoints.
	bci := vm.NewBytecodeInterpreter(pr)
	// Record bus interactions for every call to a global function.  Since there
	// is no sharding, each call is both sent and received within this trace.
	bci.WithBreakpointHandler(func(_ uint32, entry bool) bool {
		var fid, _, frame = bci.ExecutingState()
		//
		if entry {
			// Record bus send (from caller)
			recorder.recordInteraction(fid, true, frame)
			// Record bus receive (to callee)
			recorder.recordInteraction(fid, false, frame)
		}
		// Don't interrupt
		return false
	})
	// No strategy, therefore trace sequentially
	outputs, traceable, _, errors = vm.BootAndExecute(pr, bci, inputs, math.MaxUint64)
	// Sanity check whether can continue or not
	if !traceable {
		// No, have an unrecoverable error
		return outputs, util.None[trace.LazyTrace[F]](), errors
	}
	// Convert into a future
	future := func() (util.Option[trace.Shard[F]], []error) {
		// Get the shard
		var shard = recorder.finalise()
		// Perform trace expansion
		shard = builder.PadPreflight(p.config.PaddingStrategy(), p.constraints, shard)
		// Repackage
		return util.Some(shard), nil
	}
	// Done
	return outputs, util.Some(trace.NewLazyTrace(future)), errors
}

func (p Tracer[W, F, E]) preflightCheckPoints(shards []ShardDescriptor) (jobs []trace.Future[F]) {
	var (
		futures, _, _ = mapShardDescriptors(shards,
			func(sid uint, steps uint64, cp vm.CheckPoint) (trace.Future[F], error) {
				return func() (util.Option[Shard[F]], []error) {
					// Trace ith shard
					shardSteps, oshard, errs1 := p.restoreAndPreflight(sid, p.executionProgram, cp, steps)
					// Sanity check what happened
					if oshard.IsEmpty() {
						// Log failure
						log.Error("[SHARD ", sid, "] preflight failed (", shardSteps, " steps)")
						return util.None[Shard[F]](), errs1
					}
					// Pad preflight trace
					var shard = builder.PadPreflight(p.config.PaddingStrategy(), p.constraints, oshard.Unwrap())
					// Log stats
					log.Debug("[SHARD ", sid, "] preflight execution (", shardSteps, " steps)")
					// Done
					return util.Some(shard), errs1
				}, nil
			})
	)
	//
	return futures
}

func (p Tracer[W, F, E]) restoreAndPreflight(sid uint, pr vm.Program[E], cp vm.CheckPoint, nsteps uint64,
) (steps uint64, trace util.Option[Shard[F]], errs []error) {
	var (
		traceable        bool
		clk              = util.NewCounter(nsteps)
		recorder         = newPreFlightRecorder(p.executionProgram, p.constraints)
		pivotId, pivotOk = pr.HasModule(p.config.ShardingStrategy().Unwrap().Pivot())
		internal         = (sid == 0)
	)
	// Locate pivot function being sharded.
	if !pivotOk {
		return 0, util.None[Shard[F]](), []error{
			fmt.Errorf("unknown sharding pivot \"%s\"", p.config.ShardingStrategy().Unwrap().Pivot()),
		}
	}
	// Apply breakpoints to intercept all global functions.
	for i := range pr.Width() {
		var ith = pr.Module(uint16(i))
		if f, ok := ith.(*vm.Function[E]); ok && f.Kind().IsGlobal() {
			pr = pr.BreakPoint(uint16(i), 0)
		}
	}
	// Build an interpreter around program with breakpoints.
	bci := vm.NewBytecodeInterpreter(pr)
	// Record bus interactions where the clock governs how long tracing runs for
	// this shard.
	bci.WithBreakpointHandler(func(_ uint32, entry bool) bool {
		var fid, _, frame = bci.ExecutingState()
		//
		if entry {
			// Handle pivot versus non-pivot case
			if fid != pivotId {
				// Record bus send (from caller)
				recorder.recordInteraction(fid, true, frame)
				// Record bus receive (to callee)
				recorder.recordInteraction(fid, false, frame)
			} else {
				// Triggered pivot function
				if internal {
					// Record bus send (from caller)
					recorder.recordInteraction(fid, true, frame)
				}
				//
				if clk.Tick() {
					// Interrupt
					return true
				}
				// Record bus receive (to callee)
				recorder.recordInteraction(fid, false, frame)
				// Subsequent calls are internal to this shard
				internal = true
			}
		}
		// Don't interrupt
		return false
	})
	// Run the program
	steps, traceable, errs = restoreAndExecute(bci, cp, math.MaxUint64)
	//
	if !traceable {
		return steps, util.None[Shard[F]](), errs
	}
	// Done
	return steps, util.Some(recorder.finalise()), errs
}

// preFlightRecorder is used for recording "preflight data".  More specifically,
// the set of all messages sent or received on any bus during execution of the
// entire program.  For example, when a global function is invoked its arguments
// correspond to a message which is both sent and received on the bus of global
// function (recall that global functions have no returns).  Other forms of
// interactions include those required for managing the various forms of
// supported read/write memory.
type preFlightRecorder[W vm.Word[W], F field.Element[F]] struct {
	program vm.Program[W]
	// Schema provides low-level info
	schema sc.Schema[F]
	// Mapping of program modules to mailboxes
	mboxes []sc.ModuleId
	// Accumulated preflight data
	data []trace.ModuleBuilder[W]
	// Scratch buffer for constructing rows (sized for the widest module).
	row []W
}

// newPreFlightRecorder constructs a new preflight recorder from the given
// program.  This constructs an appropriate bytecode interpreter for executing
// the underlying program with breakpoints for each global function, thereby
// allowing their bus interactions to be recorded.
func newPreFlightRecorder[W vm.Word[W], F field.Element[F]](program vm.Program[W], schema sc.Schema[F],
) preFlightRecorder[W, F] {
	var (
		modules = program.Modules()
		data    = make([]trace.ModuleBuilder[W], uint(len(modules)))
		width   uint
		mboxes  = make([]sc.ModuleId, schema.Width())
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
			mboxes[fid] = mboxId
			width = max(width, data[fid].Width())
		}
	}
	//
	return preFlightRecorder[W, F]{program, schema, mboxes, data, make([]W, width)}
}

func (p *preFlightRecorder[W, F]) finalise() trace.Shard[F] {
	var (
		field   = p.program.Field()
		modules = make([]trace.Module[F], p.schema.Width())
		tmp     F
	)
	// Sanity check
	util.Assert(field.Modulus().Cmp(tmp.Modulus()) == 0, "mismatched field element and config")
	//
	for i, m := range p.data {
		var (
			mbox   = p.mboxes[i]
			module = p.program.Module(uint16(i))
		)
		// Only global functions have mailbox builders.
		if m.Width() == 0 {
			continue
		}
		// Convert ith module
		modules[mbox] = convertModule[W, F](field, module, m.Build())
	}
	// append current shard
	return trace.NewShard(modules)
}

// Record bus interaction for currently executing function.  Each row consists
// of the timestamps for the function's effects, followed by its arguments.
// This matches the signature of the function in the tracing program, where
// the stamps are threaded as additional inputs (see ThreadTimestamps).
func (p *preFlightRecorder[W, F]) recordInteraction(fid uint16, call bool, frame []W) {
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

func convertModule[W vm.Word[W], F Element[F]](field field.Config, prMod vm.Module[W], trMod trace.Module[W],
) trace.Module[F] {
	var (
		// column index for send line
		sendLine = trMod.Width() - 3
		// column index for recv line
		recvLine = trMod.Width() - 2
		// column index for return line
		retLine = trMod.Width() - 1
		//
		columns []trace.ColumnDescriptor
		data    []array.MutArray[F]
		// Build finalises a mutable array
		build = func(_ uint, arr array.MutArray[F]) array.Array[F] {
			return arr.Build()
		}
		// reconstruct source-level registers
		sourceRegs = reconstructSourceRegs(prMod)
		// index into trace columns
		offset uint
	)
	// Transcribe input / output registers
	for _, reg := range sourceRegs {
		var (
			nCols = splitSourceDescriptor(field, reg.name, reg.bitwidth)
			nData = splitColumnData[W, F](nCols, trMod.Columns(offset, offset+reg.nlimbs))
		)
		// Reverse in place so as to ensure that most-significant limb comes first.
		array.ReverseInPlace(nCols)
		array.ReverseInPlace(nData)
		//
		columns = append(columns, nCols...)
		data = append(data, nData...)
		//
		offset += reg.nlimbs
	}
	// Transcribe control lines
	for _, id := range []uint{sendLine, recvLine, retLine} {
		var col = trMod.Descriptor().Columns[id]
		//
		columns = append(columns, col)
		data = append(data, convertColumnData[W, F](trMod.Column(id), col.Bitwidth.Unwrap()))
	}
	// Sort module (for now)
	array.LexicographicSort(data...)
	//
	return trace.NewModule(trace.NewModuleDescriptor(trMod.Name(), columns), array.Map(data, build)...)
}

// Split given column descriptor into limb descriptors organised with the least
// significant limb coming first.
func splitSourceDescriptor(field field.Config, name string, bitwidth util.Option[uint]) []trace.ColumnDescriptor {
	var limbWidths []uint
	// Handle native field case first
	if bitwidth.IsEmpty() {
		return []trace.ColumnDescriptor{trace.NewColumnDescriptor(name, bitwidth)}
	}
	// Apply splitting algorithm
	limbWidths = vm.LimbWidths(field.RegisterWidth, bitwidth.Unwrap())
	// Reconstruct descriptors
	if len(limbWidths) <= 1 {
		// NOTE: to be consistent with register splitting elsewhere, naming of
		// limbs only uses the extended notation (e.g. "X'1") when there is more
		// than one limb.  This includes zero-width columns, which have no limbs.
		return []trace.ColumnDescriptor{trace.NewColumnDescriptor(name, bitwidth)}
	}
	//
	return array.Map(limbWidths, func(i uint, bitwidth uint) trace.ColumnDescriptor {
		var name = fmt.Sprintf("%s'%d", name, i)
		//
		return trace.NewColumnDescriptor(name, util.Some(bitwidth))
	})
}

// Split given data according to the given column descriptors (which are
// organised in with the least significant limb coming first).  A native column
// (i.e. one without a bitwidth) is never split, hence is converted directly.
func splitColumnData[W vm.Word[W], F Element[F]](cols []trace.ColumnDescriptor, data []array.Array[W],
) []array.MutArray[F] {
	var native = len(cols) == 1 && cols[0].Bitwidth.IsEmpty()
	// Determine whether native or non-native case.
	if native {
		return []array.MutArray[F]{convertColumnData[W, F](data[0], math.MaxUint)}
	}
	//
	return repackFixedColumnsData[W, F](cols, data)
}

// convertColumnData converts a column that does not need to be repacked.
func convertColumnData[W vm.Word[W], F Element[F]](data array.Array[W], width uint) array.MutArray[F] {
	var column = array.Alloc[F](width)
	//
	for row := range data.Len() {
		column = column.Append(wordToElement[W, F](data.Get(row)))
	}
	//
	return column
}

// Repack fixed-width columns from execution order (most significant first)
// into target field columns (least significant first). The two layouts cover
// the same bits but can have different boundaries.
func repackFixedColumnsData[W vm.Word[W], F Element[F]](cols []trace.ColumnDescriptor, arr []array.Array[W],
) []array.MutArray[F] {
	var (
		out = make([]array.MutArray[F], len(cols))
		p   = fixedColumnRepacker[W, F]{columns: arr, height: arr[0].Len()}
	)
	//
	for i, col := range cols {
		out[i] = p.repack(col.Bitwidth.Unwrap())
	}
	//
	return out
}

// fixedColumnRepacker consumes source bits from least to most significant.
// The last remaining column contains the next bit, at offset from its low end.
type fixedColumnRepacker[W vm.Word[W], F Element[F]] struct {
	columns []array.Array[W]
	height  uint
	offset  uint
	parts   []fixedColumnPart[W, F]
}

// repack builds a target column from the next width bits of each source row.
func (p *fixedColumnRepacker[W, F]) repack(width uint) array.MutArray[F] {
	if width == 0 {
		var zero F
		//
		return array.NewConstantArray(p.height, 0, zero)
	}
	// Aligned columns need neither bit extraction nor field arithmetic.
	first := p.take(width)
	if first.offset == 0 && first.width == width && first.column.BitWidth() == width {
		return convertColumnData[W, F](first.column, width)
	}
	// Determine once which source bits contribute to the rest of this column.
	parts := p.takeRest(first.width, width)
	//
	return buildFixedColumn(width, p.height, first, parts)
}

// take consumes up to width bits from one source column.
func (p *fixedColumnRepacker[W, F]) take(width uint) fixedColumnPart[W, F] {
	for {
		var (
			last   = len(p.columns) - 1
			column = p.columns[last]
			n      = min(width, column.BitWidth()-p.offset)
			part   = fixedColumnPart[W, F]{column: column, offset: p.offset, width: n}
		)
		// Advance past exhausted columns, including zero-width columns.
		p.offset += n
		if p.offset == column.BitWidth() {
			p.columns = p.columns[:last]
			p.offset = 0
		}
		//
		if n != 0 {
			return part
		}
	}
}

// takeRest plans the higher parts of a target column, reusing scratch storage.
func (p *fixedColumnRepacker[W, F]) takeRest(offset, width uint) []fixedColumnPart[W, F] {
	p.parts = p.parts[:0]
	for offset < width {
		part := p.take(width - offset)
		part.factor = field.TwoPowN[F](offset)
		p.parts = append(p.parts, part)
		offset += part.width
	}
	//
	return p.parts
}

type fixedColumnPart[W vm.Word[W], F Element[F]] struct {
	column array.Array[W]
	offset uint
	width  uint
	factor F
}

func (p fixedColumnPart[W, F]) element(row uint) F {
	return wordToElement[W, F](p.column.Get(row).Shr64(uint64(p.offset)).Slice(p.width))
}

func buildFixedColumn[W vm.Word[W], F Element[F]](width, height uint, first fixedColumnPart[W, F],
	parts []fixedColumnPart[W, F],
) array.MutArray[F] {
	var column = array.Alloc[F](width)
	// Each shifted part and their sum fit the target column's declared width.
	for row := range height {
		value := first.element(row)
		for _, p := range parts {
			value = value.Add(p.element(row).Mul(p.factor))
		}
		//
		column = column.Append(value)
	}
	//
	return column
}

// Reconstruct the mapping of source-level registers onto the actual registers
// of this module.  This is made possible by the module guarantee that all
// inputs/outputs are correctly ordered limbs.
func reconstructSourceRegs[W vm.Word[W]](mod vm.Module[W]) []sourceRegister {
	var (
		n = mod.NumInputs() + mod.NumOutputs()
		// Identify input / output registers only.
		limbs    = mod.Registers()[:n]
		regs     []sourceRegister
		bitwidth = uint(0)
		nlimbs   = uint(0)
	)
	//
	for _, limb := range limbs {
		var ith = limb.Name()
		// Check whether terminal split limb
		if id := ith.Index(); id.HasValue() && id.Unwrap() != 0 {
			// Non-terminating register limb (which, by definition, cannot be a
			// native register).
			bitwidth += limb.Bitwidth().Unwrap()
			nlimbs++
		} else if id.HasValue() {
			// Terminating register limb
			bitwidth += limb.Bitwidth().Unwrap()
			//
			regs = append(regs, sourceRegister{ith.Base(), util.Some(bitwidth), nlimbs + 1})
			// Reset
			bitwidth = 0
			nlimbs = 0
		} else {
			// Standalone (i.e. non-limb) register
			regs = append(regs, sourceRegister{ith.String(), limb.Bitwidth(), 1})
		}
	}
	//
	return regs
}

type sourceRegister struct {
	name     string
	bitwidth util.Option[uint]
	nlimbs   uint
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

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
package builder

import (
	sc "github.com/LFDT-Lineth/zkc/pkg/schema"
	"github.com/LFDT-Lineth/zkc/pkg/schema/register"
	"github.com/LFDT-Lineth/zkc/pkg/trace"
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/array"
	"github.com/LFDT-Lineth/zkc/pkg/util/field"
)

// Pad pads every (non-static) module in the given shard up to its target
// height, as determined by the padding strategy in the given config.  Static
// reference tables are left completely untouched, since their (fixed)
// contents are determined entirely by the schema and never need padding.
//
// Every non-static module is always detached from whatever trace alignModule
// aligned it from, even when no padding is actually required (i.e. when the
// computed front padding is zero): alignModule may have aliased its columns
// directly from the trace given to Align, and that trace can be shared with
// (and reused by) the caller, so the modules returned from here must never
// retain that aliasing.
func Pad[F field.Element[F]](config Config, schema sc.Schema[F], tr trace.Shard[F],
) (trace.Shard[F], []error) {
	var (
		mods          = tr.Modules().Collect()
		minimums      = make([]uint, schema.Width())
		columns, errs = flattenTrace(schema, trace.NewShard(mods))
		data          []array.Array[F]
		mapfn         = paddingMapFn(config, schema, mods, minimums)
	)
	// Determine the set of minimal trace sizes
	for i, m := range schema.Modules().Collect() {
		minimums[i] = determineMinimumTraceHeight(uint(i), m)
	}
	//
	if config.Parallel {
		data = array.ParallelMap(columns, mapfn)
	} else {
		data = array.Map(columns, mapfn)
	}
	// Rebuild modules
	mods = rebuildModules(mods, columns, data)
	// Construct new shard
	return trace.NewShard(mods), errs
}

// PadPreflight pads a given preflight trace to ensure it matches a given
// padding strategy.  There are some differences from padding a preflight trace
// versus general padding.  In particular, only non-empty modules should be
// padded --- all others should be left alone.
func PadPreflight[F field.Element[F]](padding PaddingStrategy, schema sc.Schema[F], tr trace.Shard[F]) trace.Shard[F] {
	var modules = tr.Modules().Collect()
	//
	for mid := range tr.Width() {
		var (
			trMod = tr.Module(mid)
			scMod = schema.Module(mid)
		)
		// Ignore empty modules to ensure no padding for such modules
		if !trMod.IsEmpty() {
			modules[mid] = padModule(padding, mid, scMod, trMod)
		}
	}
	//
	return trace.NewShard(modules)
}

// Pad a given module according to a given padding strategy.
func padModule[F field.Element[F]](strategy PaddingStrategy, mid uint, scMod sc.Module[F], trMod trace.Module[F],
) trace.Module[F] {
	var (
		minimum = determineMinimumTraceHeight(mid, scMod)
		data    = make([]array.Array[F], trMod.Width())
	)
	// Ensure minimum no smaller than trace height
	minimum = max(trMod.Height(), minimum)
	//
	for i := range trMod.Width() {
		var reg = scMod.Register(register.NewId(i))
		// Pad data
		data[i] = padColumn(strategy, minimum, reg, trMod.Column(i))
	}
	//
	return trace.NewModule(trMod.Descriptor(), data...)
}

// padForAssignment provides padding for assignments which request them.
func padForAssignment[F field.Element[F]](strategy PaddingStrategy, assignment sc.Assignment[F],
	schema sc.Schema[F], tr trace.Shard[F], data []array.Array[F]) {
	//
	var (
		trMod   = tr.Module(assignment.Context())
		scMod   = schema.Module(assignment.Context())
		minimum = determineMinimumTraceHeight(assignment.Context(), scMod)
		targets = assignment.RegistersWritten()
	)
	// Ensure minimum no smaller than trace height
	minimum = max(trMod.Height(), minimum)
	// Ensure minimum no smaller than generated data
	minimum = max(data[0].Len(), minimum)
	//
	for i := range data {
		var reg = scMod.Register(targets[i])
		//
		data[i] = padColumn(strategy, minimum, reg, data[i])
	}
}

// paddingMapFn constructs the per-column function used to pad a single column
// identified by its (module,column) pair, as produced by flattenTrace.
// Columns belonging to a static module, and columns which are not yet
// assigned (e.g. an unfilled computed column, prior to expansion), are passed
// through unchanged.
func paddingMapFn[F field.Element[F]](config Config, schema sc.Schema[F], mods []trace.Module[F],
	minimums []uint) func(uint, trace.ColumnRef) array.Array[F] {
	//
	return func(_ uint, p trace.ColumnRef) array.Array[F] {
		var (
			mid   = p.Module()
			cid   = p.Column()
			trCol = mods[mid].Column(cid.Unwrap())
			scMod = schema.Module(mid)
			scCol = scMod.Register(cid)
		)
		//
		if trCol == nil || scMod.IsStatic() {
			return trCol
		}
		//
		return padColumn(config.Padding, max(minimums[mid], mods[mid].Height()), scCol, trCol)
	}
}

// padColumn pads the data array for a given module according to the given
// padding strategy and given minimum height for that module.  Observe that the
// minimum cannot be smaller than the length of the data array itself.
func padColumn[F field.Element[F]](strategy PaddingStrategy, minimum uint, col register.Register[F],
	data array.Array[F]) array.Array[F] {
	//
	var (
		height = data.Len()
		// calculate target height, whilst ensuring minimum enforced.
		target = strategy(minimum, 1)
		front  uint
	)
	// Only pad when the column falls short of its target.
	if target > height {
		front = target - height
	}
	//
	return data.Pad(front, col.Padding())
}

// determineMinimumTraceHeight determines the minimum trace height for each
// module in the given schema.  The minimum height is determined by the "shift
// schedule".  Specifically, if the maximum negative shift is N and the maximum
// positive shift is M, then we must have N+M+1 minimum rows.  Thus, for a
// module with no shifted columns, the minimum height is 1.  Whilst for a module
// with -1 and +2 shifts, the minimum height is 4.
func determineMinimumTraceHeight[F field.Element[F]](mid uint, module sc.Module[F]) uint {
	var front, back uint
	// Iterate each constraint of each module
	for c := module.Constraints(); c.HasNext(); {
		bounds := c.Next().Bounds(mid)
		//
		front = max(front, bounds.Start)
		back = max(back, bounds.End)
	}
	// Calculate minimum trace size
	return front + back + 1
}

// rebuildModules regroups a flat array of (possibly padded) columns -- as
// produced by mapping over the (module,column) pairs from flattenTrace --
// back into their enclosing modules, using each module's original descriptor
// (which padding never changes).
func rebuildModules[F field.Element[F]](mods []trace.Module[F], columns []trace.ColumnRef,
	padded []array.Array[F]) []trace.Module[F] {
	var (
		result  = make([]trace.Module[F], len(mods))
		buffers = make([][]array.Array[F], len(mods))
	)
	// Regroup padded columns by their enclosing module.
	for i, p := range columns {
		var mid = p.Module()
		//
		if buffers[mid] == nil {
			buffers[mid] = make([]array.Array[F], mods[mid].Width())
		}
		//
		buffers[mid][p.Column().Unwrap()] = padded[i]
	}
	// Reconstruct each module using its original descriptor.
	for mid, mod := range mods {
		result[mid] = trace.NewModule(mod.Descriptor(), buffers[mid]...)
	}
	//
	return result
}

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
		mods = tr.Modules().Collect()
		// Determine the set of minimal trace sizes
		minimums      = determineMinimumTraceHeight(schema)
		columns, errs = flattenTrace(schema, trace.NewShard(mods))
		data          []array.Array[F]
		mapfn         = paddingMapFn(config, schema, mods, minimums)
	)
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
		return trCol.Pad(frontPadding(config, minimums[mid], mods[mid].Height()), scCol.Padding())
	}
}

// frontPadding determines how many rows of front padding a module of the given
// height requires, given the minimum height permitted for it.
func frontPadding(config Config, minimum, height uint) uint {
	// calculate taget height, whilst ensuring minimum enforced.
	var target = config.Padding(max(minimum, height), 1)
	// Only pad when the module falls short of its target.
	if target > height {
		return target - height
	}
	//
	return 0
}

// Determine the minimum trace height for each module in the given schema.  The
// minimum height is determined by the "shift schedule".  Specifically, if the
// maximum negative shift is N and the maximum positive shift is M, then we must
// have N+M+1 minimum rows.  Thus, for a module with no shifted columns, the
// minimum height is 1.  Whilst for a module with -1 and +2 shifts, the minimum
// height is 4.
func determineMinimumTraceHeight[F field.Element[F]](schema sc.Schema[F]) []uint {
	var (
		minimums = make([]uint, schema.Width())
	)
	// Iterate each module
	for i, m := range schema.Modules().Collect() {
		var (
			mid         = uint(i)
			front, back uint
		)
		// Iterate each constraint of each module
		for c := m.Constraints(); c.HasNext(); {
			bounds := c.Next().Bounds(mid)
			//
			front = max(front, bounds.Start)
			back = max(back, bounds.End)
		}
		// Calculate minimum trace size
		minimums[i] = front + back + 1
	}
	//
	return minimums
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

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
package trace

import (
	"math"
	"math/big"

	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/array"
	"github.com/LFDT-Lineth/zkc/pkg/util/field"
	"github.com/LFDT-Lineth/zkc/pkg/util/word"
)

// maxUint64 is used for truncating big integers to 64 bits.
var maxUint64 = new(big.Int).SetUint64(math.MaxUint64)

// Repack a given set of column data organised according to one set "from" of
// column descriptors into a different (but otherwise equivalent) organisation
// "to". This assumes the combined width of "from" matches that of "to", and
// that "data" matches "from".  Both "from" and "to" are organised with the most
// significant column first (i.e. matching the order in which the limbs of a
// register are laid out within a module), and the resulting columns match "to".
// For example, a u80 value held as columns u16,u64 can be repacked into columns
// u8,u24,u24,u24.  Finally, a native column (i.e. one without a bitwidth)
// cannot be subdivided and, hence, is simply converted.
func Repack[W word.Word[W], F field.Element[F]](from, to []ColumnDescriptor, data []array.Array[W],
) []array.MutArray[F] {
	var native = len(from) == 1 && from[0].Bitwidth.IsEmpty()
	// Sanity check
	util.Assert(len(from) == len(data), "mismatched column data (%d columns vs %d)", len(from), len(data))
	// Determine whether native or non-native case.
	if native {
		util.Assert(len(to) == 1 && to[0].Bitwidth.IsEmpty(), "cannot repack native column \"%s\"", from[0].Name)
		// FIXME: this is inefficient for small target fields which could fit in
		// a smaller array.
		return []array.MutArray[F]{Convert[W, F](data[0], math.MaxUint)}
	}
	//
	var (
		out                = make([]array.MutArray[F], len(to))
		fromWidths, fromBw = bitwidthsOf(from)
		toWidths, toBw     = bitwidthsOf(to)
		p                  = newRepacker[W, F](fromWidths, data)
	)
	// Sanity check
	util.Assert(fromBw == toBw, "cannot repack u%d as u%d", fromBw, toBw)
	// Build target columns starting from the least significant, as this is the
	// order in which source bits are consumed.
	for i := len(to); i > 0; i-- {
		out[i-1] = p.repack(toWidths[i-1])
	}
	//
	return out
}

// Determine the bitwidth of each column, along with their combined bitwidth.
// This will panic if any column is native since they have no bitwidth.
func bitwidthsOf(columns []ColumnDescriptor) (bitwidths []uint, total uint) {
	bitwidths = make([]uint, len(columns))
	//
	for i, c := range columns {
		util.Assert(c.Bitwidth.HasValue(), "cannot repack native column \"%s\"", c.Name)
		//
		bitwidths[i] = c.Bitwidth.Unwrap()
		total += bitwidths[i]
	}
	//
	return bitwidths, total
}

// repacker consumes bits from the source columns starting from the least
// significant.  The invariant is that the last remaining column (if any) always
// holds the next bit to consume, which is located at the given offset from its
// least significant bit.
type repacker[W word.Word[W], F field.Element[F]] struct {
	// Source columns yet to be fully consumed (most significant first).
	columns []array.Array[W]
	// Declared bitwidths of the source columns.
	widths []uint
	// Height of the source (and, hence, target) columns.
	height uint
	// Offset of next bit to consume within last remaining column.
	offset uint
}

func newRepacker[W word.Word[W], F field.Element[F]](widths []uint, columns []array.Array[W]) *repacker[W, F] {
	var p = &repacker[W, F]{columns: columns, widths: widths}
	//
	if len(columns) > 0 {
		p.height = columns[0].Len()
	}
	// Establish invariant
	p.advance()
	//
	return p
}

// repack builds a target column from the next width bits of each source row.
func (p *repacker[W, F]) repack(width uint) array.MutArray[F] {
	var last = len(p.columns) - 1
	//
	switch {
	case width == 0:
		var zero F
		// Zero-width columns consume nothing.
		return array.NewConstantArray(p.height, 0, zero)
	case p.offset == 0 && p.widths[last] == width:
		// Aligned columns need no bit extraction at all.
		var column = p.columns[last]
		//
		p.columns = p.columns[:last]
		p.advance()
		//
		return Convert[W, F](column, width)
	}
	// Identify source columns which overlap this target column, and consume
	// the relevant bits.
	var (
		first, wide = p.span(width)
		columns     = p.columns[first:]
		widths      = p.widths[first : last+1]
		offset      = p.offset
	)
	//
	p.consume(width)
	// Fast path requires that every source column involved fits a uint64.
	if width <= 64 && !wide {
		return repackSmallColumn[W, F](width, offset, p.height, widths, columns)
	}
	// General case
	return repackLargeColumn[W, F](width, offset, p.height, widths, columns)
}

// span identifies the first (i.e. most significant) source column which
// overlaps the next target column of the given width, and whether or not any
// of the overlapping source columns is wider than 64bits.  Observe that the
// last overlapping source column is always the last remaining column.
func (p *repacker[W, F]) span(width uint) (first int, wide bool) {
	first = len(p.columns) - 1
	wide = p.widths[first] > 64
	// Extend span until sufficient bits available
	for avail := p.widths[first] - p.offset; avail < width; avail += p.widths[first] {
		first--
		wide = wide || p.widths[first] > 64
	}
	//
	return first, wide
}

// consume the next width bits of the source columns.
func (p *repacker[W, F]) consume(width uint) {
	for width > 0 {
		var n = min(width, p.widths[len(p.columns)-1]-p.offset)
		//
		p.offset += n
		width -= n
		//
		p.advance()
	}
}

// advance past any source columns which are exhausted (including zero-width
// columns, which are exhausted by definition).
func (p *repacker[W, F]) advance() {
	for last := len(p.columns) - 1; last >= 0 && p.offset == p.widths[last]; last-- {
		p.columns = p.columns[:last]
		p.offset = 0
	}
}

// Build a target column of at most 64bits using only native arithmetic.  Here,
// "data" holds exactly those source columns which overlap the target column
// (most significant first) and "widths" their declared bitwidths, whilst
// "offset" identifies the position of the target column's least significant
// bit within the last (i.e. least significant) source column.  Thus, the last
// source column may extend below the target column and, likewise, the first may
// extend above it.  This requires that no source column exceeds 64bits.
func repackSmallColumn[W word.Word[W], F field.Element[F]](width, offset, height uint,
	widths []uint, data []array.Array[W]) array.MutArray[F] {
	var (
		column = array.Alloc[F](width)
		// Mask for discarding bits of first source column above the target.
		mask    = (uint64(1) << width) - 1
		element F
	)
	//
	for row := range height {
		var (
			value uint64
			// Position within target column of next source column.
			shift uint
			// Number of low bits to discard from next source column, which is
			// only non-zero for the last source column.
			skip = offset
		)
		// Accumulate source columns starting from the least significant.
		for i := len(data); i > 0; i-- {
			value |= (data[i-1].Get(row).Uint64() >> skip) << shift
			// Account for bits consumed
			shift += widths[i-1] - skip
			skip = 0
		}
		//
		column = column.Append(element.SetUint64(value & mask))
	}
	//
	return column
}

// Build a target column using field arithmetic.  This is the general case,
// which is required when the target column exceeds 64bits or when a source
// column does (i.e. since the latter requires the slower extraction path).
// As for repackSmallColumn, "data" holds exactly those source columns which
// overlap the target column (most significant first) and "widths" their
// declared bitwidths, whilst "offset" identifies the position of the target
// column's least significant bit within the last source column.  Each shifted
// part (and, hence, their sum) fits the target column's declared bitwidth and,
// hence, is below the field modulus.
func repackLargeColumn[W word.Word[W], F field.Element[F]](width, offset, height uint,
	widths []uint, data []array.Array[W]) array.MutArray[F] {
	var (
		column  = array.Alloc[F](width)
		parts   = repackPlan(width, offset, widths, data)
		factors = make([]F, len(parts))
		element F
	)
	// Precompute multiplier for each part
	for i, p := range parts {
		factors[i] = field.TwoPowN[F](p.shift)
	}
	//
	for row := range height {
		var value F
		//
		for i, p := range parts {
			value = value.Add(element.SetUint64(p.get(row)).Mul(factors[i]))
		}
		//
		column = column.Append(value)
	}
	//
	return column
}

// repackPlan determines which bits of which source columns make up a target
// column of the given width, where the parts are ordered starting from the
// least significant.  As for repackLargeColumn, "data" holds exactly those
// source columns which overlap the target column (most significant first) and
// "widths" their declared bitwidths, whilst "offset" identifies the position
// of the target column's least significant bit within the last source column.
func repackPlan[W word.Word[W]](width, offset uint, widths []uint, data []array.Array[W]) []repackPart[W] {
	var (
		parts = make([]repackPart[W], 0, len(data))
		// Identifies source column holding next bit
		last = len(data) - 1
	)
	//
	for shift := uint(0); shift < width; {
		// Skip source columns which are exhausted (including zero-width
		// columns, which are exhausted by definition).
		if offset == widths[last] {
			last--
			offset = 0
			//
			continue
		}
		// Determine how many bits can be taken from the source column, whilst
		// ensuring no part exceeds 64bits.
		var n = min(width-shift, widths[last]-offset, 64)
		//
		parts = append(parts, repackPart[W]{data[last], offset, shift, n, widths[last] > 64})
		// Consume bits
		offset += n
		shift += n
	}
	//
	return parts
}

// repackPart identifies a contiguous slice of (at most 64) bits within a
// source column, along with their position in the target column.
type repackPart[W word.Word[W]] struct {
	// Source column
	column array.Array[W]
	// Offset of the least significant bit within the source column.
	offset uint
	// Offset of the least significant bit within the target column.
	shift uint
	// Number of bits in this part, which is at most 64.
	width uint
	// Indicates source column is wider than 64bits.
	wide bool
}

// get the bits of this part in a given row of the source column.
func (p repackPart[W]) get(row uint) uint64 {
	var (
		value = p.column.Get(row)
		mask  = (uint64(1) << p.width) - 1
	)
	// Values of wide columns do not fit a uint64, hence must be shifted first.
	if p.wide {
		var bits big.Int
		//
		bits.Rsh(value.BigInt(), p.offset)
		//
		return bits.And(&bits, maxUint64).Uint64() & mask
	}
	//
	return (value.Uint64() >> p.offset) & mask
}

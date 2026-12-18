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
package gogen

import (
	"errors"
	"fmt"
	"strings"

	lword "github.com/LFDT-Lineth/zkc/pkg/util/word"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/descriptor"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/word"
)

func (g *generator[W]) emitShardingStrategyDecl(c *code, cfg Config) error {
	var strategy = cfg.sharding.Unwrap()
	//
	switch st := strategy.(type) {
	case *descriptor.StaticShardingStrategy:
		var stepsForFirst, _ = st.Steps()
		//
		c.linef("// step counter for function \"%s\"", strategy.Pivot())
		c.linef("var step_%s uint64", sanitize(strategy.Pivot()))
		//
		c.linef("// checkpointing clock for function \"%s\"", st.Pivot())
		c.linef("var clk_%s uint64 = %d", sanitize(st.Pivot()), stepsForFirst)
	default:
		return errors.New("unknown sharding strategy")
	}
	//
	return nil
}

func (g *generator[W]) emitShardingStrategyTick(c *code, id uint, fn *descFunction[W], cfg Config) error {
	var strategy = cfg.sharding.Unwrap()
	//
	switch st := strategy.(type) {
	case *descriptor.StaticShardingStrategy:
		return g.emitStaticShardingStrategyTick(c, id, fn, *st)
	default:
		return errors.New("unknown sharding strategy")
	}
}

func (g *generator[W]) emitStaticShardingStrategyTick(c *code, id uint, fn *descFunction[W],
	strategy descriptor.StaticShardingStrategy) error {
	//
	var (
		clkVarName      = fmt.Sprintf("clk_%s", sanitize(strategy.Pivot()))
		stepVarName     = fmt.Sprintf("step_%s", sanitize(strategy.Pivot()))
		_, stepsForRest = strategy.Steps()
	)
	//
	c.commentf("decrement clock")
	c.linef("%s = %s - 1", clkVarName, clkVarName)
	c.commentf("increment step count")
	c.linef("%s = %s + 1", stepVarName, stepVarName)
	c.commentf("trigger checkpoint?")
	c.linef("if %s == 0 {", clkVarName)
	c.commentf("capture checkpoint")
	// The checkpoint records this function's arguments (including any
	// threaded stamps), packed from the parameters at the point of
	// capture.
	if err := g.emitCheckpointArgs(c, fn); err != nil {
		return err
	}
	// The clock fires on (and is reset at) every ShardSteps-th entry.
	// Hence, that is exactly the number of entries since the previous
	// checkpoint (including this one), as counted by
	// BootAndCheckpoint.
	c.linef("writeCheckpoint(%d, args, %s)", id, stepVarName)
	c.commentf("reset clock")
	c.linef("%s = %d", clkVarName, stepsForRest)
	// Reset step counter
	c.commentf("reset step count")
	c.linef("%s = 0", stepVarName)
	c.linef("}")
	//
	return nil
}

// emitCheckpointWriter emits writeCheckpoint(fid, args, steps), which
// serialises the current machine state in the binary format decoded by
// checkpoint.SteppedCheckPoint.Unmarshal (see checkpoint/encoding.go) and
// writes it to stdout: as a checkpoint packet (see writePacket), or as a single
// JSON line of the form {"$":"0x…"} under the JSON interchange.  The caller
// supplies the identifier of the function being entered along with its
// arguments, already packed as per interpreter.Pack (see emitCheckpointArgs),
// and the number of entries to the shard function since the previous
// checkpoint (see BootAndCheckpoint).  As with interpreter.Checkpoint, every
// non-static memory is included in module order (Restore relies on this), with
// page contents packed likewise (a fixed number of bytes per cell).  The
// generated program tracks no clock per memory: the clock recorded for a memory
// is instead recovered as its largest row stamp (see maxStampInPage below).
//
// A checkpoint of a large memory runs to tens of megabytes, so the buffer is
// package-level and reused: after the first checkpoint, no allocation is made
// and (under the binary interchange) the payload is written in place.
func (g *generator[W]) emitCheckpointWriter(c *code) error {
	c.line("")
	c.commentf("buffer reused across checkpoints")
	c.line("var checkpointBuffer []byte")
	c.line("")
	c.line("func writeCheckpoint(fid uint16, args []byte, steps uint64) {")
	//
	if g.config.json {
		c.commentf("reset buffer")
		c.line("buf := checkpointBuffer[:0]")
	} else {
		c.commentf("reset buffer, reserving the packet header")
		c.linef("buf := append(checkpointBuffer[:0], %s)", packetHeaderLiteral(packetCheckpoint))
	}
	//
	c.commentf("function")
	c.line("buf = binary.BigEndian.AppendUint16(buf, fid)")
	c.commentf("arguments")
	c.line("buf = binary.BigEndian.AppendUint32(buf, uint32(len(args)))")
	c.line("buf = append(buf, args...)")
	//
	g.emitCheckpointWriterMemories(c)
	//
	c.commentf("steps since previous checkpoint")
	c.line("buf = binary.BigEndian.AppendUint64(buf, steps)")
	//
	if g.config.json {
		c.commentf("write JSON line to stdout")
		c.line(`if _, err := fmt.Fprintf(os.Stdout, "{\"$\":\"0x%s\"}\n", hex.EncodeToString(buf)); err != nil {`)
		c.line(`exit("checkpoint: %s\n", err)`)
		c.line("}")
	} else {
		c.commentf("write packet to stdout")
		c.line("writePacket(buf)")
	}
	//
	c.commentf("write back checkpoint buffer")
	c.line("checkpointBuffer = buf")
	c.line("}")
	//
	g.emitCheckpointWriterHelpers(c)
	//
	return nil
}

// emitCheckpointArgs emits a local "args" holding the input registers of the
// given (shard) function packed as checkpoint argument bytes, mirroring
// interpreter.Pack: each register big endian in cellByteWidth bytes.  As with
// interpreter.Checkpoint, this covers every input register, including any
// threaded stamp-in inputs (see ThreadTimestamps): Restore refills the whole
// input frame from these bytes and, hence, expects the stamps to be present.
func (g *generator[W]) emitCheckpointArgs(c *code, fn *descFunction[W]) error {
	var native = lword.ByteWidth(g.program.Field().BandWidth)
	//
	c.line("var args []byte")
	//
	for i := range fn.NumInputs() {
		var (
			r      = fn.Register(regId(i))
			n      = cellByteWidth(r, native)
			l, err = g.limbOf(fn, regId(i))
		)
		//
		if err != nil {
			return err
		}
		//
		c.commentf("argument %q", r.Name())
		// A wide (lo/hi pair) register packs big endian as the hi limb in the
		// leading n-8 bytes followed by the lo limb in the trailing 8.
		if l.width > 64 {
			c.linef("args = encodeCell(args, %s, %d)", l.hiName(), n-8)
			c.linef("args = encodeCell(args, %s, 8)", l.lo())
		} else {
			c.linef("args = encodeCell(args, %s, %d)", l.lo(), n)
		}
	}
	//
	return nil
}

// emitBootCheckpoint emits the initial checkpoint written by main() before
// execution begins, mirroring BootAndCheckpoint: it records the boot frame
// (main) after zero steps.  The trace builder relies on this being the first
// checkpoint, as the first shard is traced from boot.
func (g *generator[W]) emitBootCheckpoint(c *code) {
	var mid, _ = g.program.HasModule("main")
	//
	c.commentf("boot checkpoint (main has no arguments, hence nil)")
	c.linef("writeCheckpoint(%d, nil, 0)", mid)
}

func (g *generator[W]) emitCheckpointWriterMemories(c *code) {
	var (
		// Non-static memories, in module order.
		memories []memInfo[W]
	)
	// Extract memories
	for id := range g.program.Modules() {
		if info, ok := g.memByID[uint(id)]; ok && info.role != sromStatic {
			memories = append(memories, info)
		}
	}
	//
	c.commentf("%d memories", len(memories))
	c.linef("buf = binary.BigEndian.AppendUint32(buf, %d)", len(memories))
	//
	for _, m := range memories {
		widths := widthsLiteral(g.cellByteWidths(m))
		//
		c.commentf("memory %q", m.name)
		//
		switch m.role {
		case pagedScratch:
			rows := pagedPageSize / uint64(len(m.geom.DataRegisters()))
			c.linef("buf = encodePaged(buf, %d, %s, %d, %s)", m.id, m.varName, rows, widths)
		case ramScratch:
			c.linef("buf = encodeMemory(buf, %d, %s, %s)", m.id, m.varName, widths)
		default:
			c.linef("buf = encodeMemory(buf, %d, RamPage{%s, nil}, %s)", m.id, m.varName, widths)
		}
	}
}

func (g *generator[W]) emitCheckpointWriterHelpers(c *code) {
	c.commentf("===============================================================================")
	c.commentf("Checkpoint Encoders")
	c.commentf("===============================================================================")
	// encodeCell appends v big endian in exactly n bytes: the low n bytes of its
	// 8-byte encoding, preceded by zero padding when n exceeds 8 (wide or native
	// registers), in one append rather than one per byte.
	c.line("")
	c.line("func encodeCell(buf []byte, v uint64, n uint) []byte {")
	c.line("var tmp [8]byte")
	c.line("binary.BigEndian.PutUint64(tmp[:], v)")
	c.line("for ; n > 8; n-- {")
	c.line("buf = append(buf, 0)")
	c.line("}")
	c.line("return append(buf, tmp[8-n:]...)")
	c.line("}")
	c.line("")
	// pageBytes returns the encoded size of the given number of cells packed round
	// robin with the given widths (whole rows, plus a trailing partial row).
	c.line("func pageBytes(cells int, widths []uint) uint {")
	c.line("var row uint")
	c.line("for _, w := range widths {")
	c.line("row += w")
	c.line("}")
	c.line("n := uint(cells/len(widths)) * row")
	c.line("for _, w := range widths[:cells%len(widths)] {")
	c.line("n += w")
	c.line("}")
	c.line("return n")
	c.line("}")
	c.line("")
	// encodePage appends one checkpoint page: u64 address, u32 len(data), data
	// (cells packed big endian using widths[i % len(widths)] bytes for cell i),
	// u32 len(stamps) and the row stamps (one u64 per row; none for memories
	// which do not track timestamps, i.e. ROMs and WOMs).  The buffer is grown
	// once up front, so the per-cell appends never reallocate.
	c.line("func encodePage(buf []byte, address uint64, page RamPage, widths []uint) []byte {")
	c.line("n := pageBytes(len(page.data), widths)")
	c.line("buf = reserve(buf, 8+4+int(n)+4+8*len(page.stamps))")
	c.line("buf = binary.BigEndian.AppendUint64(buf, address)")
	c.line(`if n > math.MaxUint32 { exit("checkpoint: page size exceeds 32bits (%d)\n",n)}`)
	c.line("buf = binary.BigEndian.AppendUint32(buf, uint32(n))")
	c.line("for i, v := range page.data {")
	c.line("buf = encodeCell(buf, v, widths[i%len(widths)])")
	c.line("}")
	c.line("buf = binary.BigEndian.AppendUint32(buf, uint32(len(page.stamps)))")
	c.line("for _, v := range page.stamps {")
	c.line("buf = binary.BigEndian.AppendUint64(buf, v)")
	c.line("}")
	c.line("return buf")
	c.line("}")
	c.line("")
	// reserve ensures buf has capacity for n more bytes (a single, exact growth,
	// avoiding append's doubling and its intermediate copies).
	c.line("func reserve(buf []byte, n int) []byte {")
	c.line("if cap(buf)-len(buf) < n {")
	c.line("grown := make([]byte, len(buf), len(buf)+n)")
	c.line("copy(grown, buf)")
	c.line("return grown")
	c.line("}")
	c.line("return buf")
	c.line("}")
	c.line("")
	// encodeMemory appends one memory header (u16 module, u64 clock) followed by
	// a single page at address zero holding all cells (and row stamps, if any).
	c.line("func encodeMemory(buf []byte, mid uint16, page RamPage, widths []uint) []byte {")
	c.commentf("module identifier")
	c.line("buf = binary.BigEndian.AppendUint16(buf, mid)")
	c.commentf("timestamp")
	c.line("buf = binary.BigEndian.AppendUint64(buf, maxStampInPage(page))")
	c.commentf("page count")
	c.line("buf = binary.BigEndian.AppendUint32(buf, 1)")
	c.line("return encodePage(buf, 0, page, widths)")
	c.line("}")
	c.line("")
	//
	if len(g.prams) > 0 {
		// encodePaged is as encodeMemory, but with one page per allocated page of a
		// paged memory, addressed by its first row (rows is rows per page).
		c.line("func encodePaged(buf []byte, mid uint16, pages []RamPage," +
			"rowsPerPage uint64, widths []uint) []byte {")
		c.line("var n uint32")
		c.line("for _, p := range pages {")
		c.line("if p.data != nil {")
		c.line("n++")
		c.line("}")
		c.line("}")
		c.commentf("module identifier")
		c.line("buf = binary.BigEndian.AppendUint16(buf, mid)")
		c.commentf("timestamp")
		c.line("buf = binary.BigEndian.AppendUint64(buf, maxStampInPages(pages))")
		c.commentf("page count")
		c.line("buf = binary.BigEndian.AppendUint32(buf, n)")
		c.line("for i, p := range pages {")
		c.line("if p.data != nil {")
		c.line("buf = encodePage(buf, uint64(i)*rowsPerPage, p, widths)")
		c.line("}")
		c.line("}")
		c.line("return buf")
		c.line("}")
		c.line("")
		// maxStampInPages is as maxStampInPage, but across every page of a paged
		// memory.
		c.line("func maxStampInPages(pages []RamPage) uint64 {")
		c.line("var stamp uint64 = 0")
		c.commentf("Iterate every page")
		c.line("for _, page := range pages {")
		c.line("stamp = max(stamp,maxStampInPage(page))")
		c.line("}")
		c.line("return stamp")
		c.line("}")
		c.line("")
	}
	// maxStampInPage returns the largest row stamp of a page (zero when it has
	// none, i.e. for memories which keep no timestamps).
	c.line("func maxStampInPage(page RamPage) uint64 {")
	c.line("var stamp uint64 = 0")
	c.commentf("Iterate every stamp")
	c.line("for _, ith := range page.stamps {")
	c.line("stamp = max(stamp, ith)")
	c.line("}")
	c.line("return stamp")
	c.line("}")
	c.line("")
}

// cellByteWidth returns the number of bytes used to encode one cell of the
// given register in a checkpoint.  This mirrors interpreter.Pack: the
// register's bytewidth or, for native registers, that of the field's bandwidth
// (given here as native).
func cellByteWidth[W word.Word[W]](r descriptor.Register[W], native uint) uint {
	if r.IsNative() {
		return native
	}
	//
	return lword.ByteWidth(r.Bitwidth().Unwrap())
}

// widthsLiteral renders a Go []uint literal of data-line bit-widths.
func widthsLiteral(widths []uint) string {
	parts := make([]string, len(widths))
	for i, w := range widths {
		parts[i] = fmt.Sprintf("%d", w)
	}

	return "[]uint{" + strings.Join(parts, ", ") + "}"
}

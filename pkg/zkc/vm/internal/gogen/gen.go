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

// Package gogen compiles a ZkC bytecode program into native Go source: the
// "fast execution mode" alternative to interpreting the program.
//
// The generator consumes a program descriptor over any machine word W whose
// bandwidth does not exceed 128 bits (e.g. word.Uint128, as executed by the
// fast-mode interpreter), walking its bytecode vectors directly (see
// pkg/zkc/vm/internal/bytecode):
//
//   - Arithmetic is exact up to 128 bits (hence the bound on W): there is no
//     premature accumulator overflow.  All width enforcement happens at store
//     time, where a single register store checks the declared bit width and a
//     multi-register store distributes the value across the limbs (lowest
//     register = least significant) and fails only on bits beyond the total
//     width.  Explicit CHECKCAST bytecodes are emitted as the same width
//     checks (and, like store checks, are elided when the bound analysis proves
//     them dead).
//   - The generator picks a Go representation per result from a static bound
//     derived from register widths: plain uint64 when the bound fits 64 bits,
//     a lo/hi pair (math/bits) up to 128 bits, and a clean "unsupported" error
//     beyond that.  The same bounds prove most store-width checks dead, so
//     they are simply not emitted.
//   - Failures (width checks, underflow, division by zero, FAIL) panic with a
//     `failure` value recovered once by the harness, so generated functions
//     have plain value signatures with no error plumbing.
//   - The 2-D program counter (macro vector + micro code) becomes labelled Go:
//     skips and jumps are gotos between labelled positions.
//   - Functions become Go functions (the Go stack is the call stack); shared
//     memories become package-level globals.
//
// Every register is a single uint64 local: register splitting against the
// machine word caps integer registers at 64 bits, and the field modulus must
// itself fit 64 bits so that native field-element registers do too (the mod-P
// emitters reduce operands on use).  These limits are checked up front: a
// machine word whose bandwidth exceeds 128 bits or whose register width
// exceeds 64 bits, or a field whose modulus exceeds 64 bits (e.g. BLS12_377),
// is rejected with a descriptive error; callers treat these programs as out of
// scope, not failures.  Given those limits, every register reaching the
// generator is expected to fit 64 bits (this is asserted, see regWidth).
package gogen

import (
	"fmt"
	"go/format"
	"go/token"
	"math/big"
	"regexp"
	"slices"
	"strings"

	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/bytecode"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/descriptor"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/word"
)

// regId identifies a register within the enclosing function's frame.
type regId = bytecode.RegisterId

type descFunction[W word.Word[W]] = descriptor.Function[W]

// BytecodeVector is the body of a function: a slice of (vectorised) bytecode vectors.
type BytecodeVector[W word.Word[W]] = []bytecode.Vector[W]

type memRole int

const (
	romInput     memRole = iota // non-static read-only: loaded from the program inputs
	womOutput                   // write-once: forms the program outputs (grow-on-write)
	sromStatic                  // static read-only: fixed contents baked into the program
	ramScratch                  // read-write scratch: zero-initialised, grows on write
	pagedScratch                // paged read-write scratch (demand-allocated pages)
)

type memInfo[W word.Word[W]] struct {
	name string
	// id is the module identifier of this memory within the program.
	id      uint16
	varName string
	role    memRole
	geom    descriptor.Memory[W]
	// fields are the Go field names of the memory's cell struct, one per
	// register of the memory and indexed likewise (see cellFieldNames).
	fields []string
	// dataWidths are the bit-widths of the memory's data lines, in order; the
	// main harness bakes these in to pack/unpack the byte encoding shared with
	// `zkc exec` (see encodeBytes / decodeBytes).
	dataWidths []uint
	// contents holds the baked initial values of a static (SROM) memory; nil
	// for all other roles.
	contents []uint64
}

// pagedPageSize is the number of cells per page of a paged scratch memory in
// the generated program (mirroring interpreter.PAGE_SIZE).
const pagedPageSize uint64 = 1 << 20

// pos is a 2-D program-counter position: a macro vector index plus a micro code
// index within that vector.  It is the target of skips and jumps.
type pos struct {
	macro uint
	micro uint
}

// maxBandwidth is the widest machine word supported by the generator, since
// every runtime value is represented as (at most) a lo/hi pair of uint64s.
const maxBandwidth = 128

// maxRegisterWidth is the widest register width supported by the generator,
// which all operands are expected to fit within.
const maxRegisterWidth = 64

// maxFieldWidth is the widest field width supported by the generator.
const maxFieldWidth = 64

// Generate compiles a bytecode program into a self-contained Go source file.
// See the package documentation for the semantics contract and Config for the
// artefact shape.  The machine word W must have a bandwidth of at most 128
// bits, otherwise an error is returned.
func Generate[W word.Word[W]](program descriptor.Program[W], cfg Config) (src string, err error) {
	// Generate raw, unformatted source
	if src, err = generateRaw(program, cfg); err != nil {
		return src, err
	}
	// Format it
	return formatSource(src)
}

func generateRaw[W word.Word[W]](program descriptor.Program[W], cfg Config) (string, error) {
	var zero W
	// Sanity check the machine word fits the lo/hi pair representation.
	if zero.Bandwidth() > maxBandwidth {
		return "", fmt.Errorf("gogen: word %s exceeds maximum bandwidth of %d bits (unsupported)",
			zero.Config().Name, maxBandwidth)
	} else if zero.Config().RegisterWidth > maxRegisterWidth {
		return "", fmt.Errorf("gogen: word %s exceeds maximum register width of %d bits (unsupported)",
			zero.Config().Name, maxRegisterWidth)
	} else if program.Field().Modulus().BitLen() > maxFieldWidth {
		return "", fmt.Errorf("gogen: field %s exceeds maximum field width of %d bits (unsupported)",
			program.Field().Name, maxFieldWidth)
	}

	g := &generator[W]{
		config:   cfg,
		memByID:  map[uint]memInfo[W]{},
		funcByID: map[uint]*descFunction[W]{},
		program:  program,
		modulus:  program.Field().Modulus(),
		names:    map[string]bool{},
		helpers:  map[string]bool{},
	}
	mainID, hasMain := uint(0), false

	for id, m := range program.Modules() {
		switch mm := m.(type) {
		case *descriptor.Memory[W]:
			info, err := g.classifyMemory(mm)
			if err != nil {
				return "", err
			}

			info.id = uint16(id)
			g.memByID[uint(id)] = info

			switch info.role {
			case romInput:
				g.inputs = append(g.inputs, info)
			case womOutput:
				g.outputs = append(g.outputs, info)
			case sromStatic:
				g.sroms = append(g.sroms, info)
			case ramScratch:
				g.rams = append(g.rams, info)
			case pagedScratch:
				g.prams = append(g.prams, info)
			}
		case *descFunction[W]:
			g.funcByID[uint(id)] = mm
			if mm.Name() == "main" {
				mainID, hasMain = uint(id), true
			}
		default:
			return "", fmt.Errorf("gogen: unsupported module %q (%T)", m.Name(), m)
		}
	}

	if !hasMain {
		return "", fmt.Errorf("gogen: no 'main' function found")
	}
	// The harness encodes inputs/outputs as bytes (the format `zkc exec`
	// accepts), which a field-element data line has no fixed width for.
	// Non-main packages have no harness, so only main is affected.
	for _, info := range append(append([]memInfo[W]{}, g.inputs...), g.outputs...) {
		if hasNativeDataLine(info) {
			return "", fmt.Errorf("gogen: memory %q has a field-element data line, which"+
				" is currently unsupported", info.name)
		}
	}
	// Checkpointing requires a valid sharding strategy, and that every paged
	// memory's pages are row aligned, as checkpoint pages are addressed by row
	// (see emitCheckpointWriter).
	if g.config.CheckPointing.HasValue() {
		if _, err := program.BindGlobal(g.config.CheckPointing.Unwrap().Pivot()); err != nil {
			return "", err
		}
		//
		for _, info := range g.prams {
			if lanes := uint64(len(info.geom.DataRegisters())); pagedPageSize%lanes != 0 {
				return "", fmt.Errorf("gogen: paged memory %q has %d data lanes, which do not divide the page size %d",
					info.name, lanes, pagedPageSize)
			}
		}
	}
	// Only emit functions reachable from main (transitively via CALL); this keeps
	// generation scoped to the program actually being executed and avoids failing
	// on unrelated helper functions that use out-of-scope instructions.
	order := g.reachableFunctions(mainID)
	// Emit each function body first so helper/import requirements are known
	// before the imports.
	bodies := map[uint]*code{}

	for _, id := range order {
		fn := g.funcByID[id]

		var b code
		if err := g.emitFunction(&b, id, fn, cfg); err != nil {
			return "", err
		}

		bodies[id] = &b
	}
	// Assemble the full file.
	var file code
	g.emitFile(&file, order, bodies)
	//
	return file.String(), nil
}

type generator[W word.Word[W]] struct {
	config   Config
	memByID  map[uint]memInfo[W]
	inputs   []memInfo[W]
	outputs  []memInfo[W]
	sroms    []memInfo[W] // static read-only memories (baked contents)
	rams     []memInfo[W] // read-write scratch memories
	prams    []memInfo[W] // paged read-write scratch memories
	program  descriptor.Program[W]
	funcByID map[uint]*descFunction[W]
	modulus  *big.Int        // the machine's prime modulus (for mod-P ops)
	names    map[string]bool // sanitized identifiers already taken
	helpers  map[string]bool // optional generated helpers/import needs
	usesBits bool            // whether math/bits is referenced (decides the import)
	usesModP fieldHelpers    // which mod-P helpers are referenced
	cur      fnView          // the function currently being emitted (return shape)
	iv       *intervals      // bound analysis for the function being emitted
}

const (
	helperCatU64     = "catU64"
	helperChr        = "chr"
	helperDbgB       = "dbgB"
	helperDbgU       = "dbgU"
	helperDbgWriter  = "dbgw"
	helperDone       = "done"
	helperFmtSprintf = "fmt.Sprintf"
	helperShl128     = "shl128"
	helperWideInt    = "wideInt"
	helperWideShl    = "wideShl"
	helperWideShr    = "wideShr"
)

func (g *generator[W]) useHelper(name string) {
	g.helpers[name] = true
}

func (g *generator[W]) usesHelper(name string) bool {
	return g.helpers[name]
}

func cloneHelpers(src map[string]bool) map[string]bool {
	dst := make(map[string]bool, len(src))
	for name, used := range src {
		if used {
			dst[name] = true
		}
	}

	return dst
}

// fnView captures the parts of the function currently being emitted that the
// per-instruction emitters need: how to spell a RETURN.
type fnView struct {
	isBoot   bool     // the boot frame ('main'); its outputs are discarded
	outNames []string // output result names, limb-expanded (empty for boot)
	tailLoop bool     // body contains a self tail call, needing the entry label
}

// reachableFunctions returns the ids of the functions reachable from the entry
// (transitively via CALL), with the entry first and the rest in ascending id
// order for deterministic output.
func (g *generator[W]) reachableFunctions(entry uint) []uint {
	seen := map[uint]bool{entry: true}
	worklist := []uint{entry}

	var rest []uint

	for len(worklist) > 0 {
		id := worklist[0]
		worklist = worklist[1:]

		fn := g.funcByID[id]
		for _, vec := range fn.Vectors() {
			for _, insn := range vec.Bytecodes {
				// Both regular and unconditional (range-check) calls reach a callee.
				call, ok := insn.(*bytecode.Call[W])
				if !ok {
					continue
				}
				//
				callee := uint(call.Target)
				if !seen[callee] {
					seen[callee] = true
					worklist = append(worklist, callee)
					rest = append(rest, callee)
				}
			}
		}
	}

	slices.Sort(rest)

	return append([]uint{entry}, rest...)
}

// ===========================================================================
// code: a tiny line-oriented Go source buffer
// ===========================================================================

// code accumulates generated Go line by line.  It intentionally does NOT manage
// indentation — formatSource (gofmt) reformats the result — which keeps the
// generation logic free of whitespace bookkeeping.
type code struct{ b strings.Builder }

// line appends a single line of source.
func (c *code) line(s string) { c.b.WriteString(s); c.b.WriteByte('\n') }

// linef appends a single formatted line of source.
func (c *code) linef(format string, a ...any) { fmt.Fprintf(&c.b, format, a...); c.b.WriteByte('\n') }

// commentf appends a sanitized line comment.
func (c *code) commentf(format string, a ...any) {
	if text := commentText(fmt.Sprintf(format, a...)); text != "" {
		c.linef("// %s", text)
	}
}

// raw appends already-rendered source verbatim (no trailing newline added).
func (c *code) raw(s string) { c.b.WriteString(s) }

// block emits `{ <body> }`, scoping any temporaries the body declares (and
// letting a forward goto legally jump over the whole block).
func (c *code) block(body func()) {
	c.line("{")
	body()
	c.line("}")
}

func (c *code) String() string { return c.b.String() }

// ===========================================================================
// File scaffold
// ===========================================================================

// emitFile writes the package, imports, memory globals, every reachable
// function, the main harness and, finally, the conversion, termination,
// printf, memory and arithmetic helpers.
func (g *generator[W]) emitFile(c *code, order []uint, bodies map[uint]*code) {
	c.line("// Code generated by zkc gogen. DO NOT EDIT.")

	if g.config.Source != "" {
		c.linef("// Source: %s", g.config.Source)
	}

	c.line("package main")
	c.line("")
	g.emitImports(c)
	g.emitMemoryDeclarations(c)
	c.line("")

	for _, id := range order {
		c.raw(bodies[id].String())
	}
	// write out main() function
	g.emitMainHarness(c)
	//
	g.emitConversionHelpers(c)
	//
	emitTerminationHelpers(c, g.usesHelper(helperDone))
	//
	g.emitPrintfHelpers(c)
	//
	g.emitMemHelpers(c)
	g.emitShiftHelpers(c)
	g.emitWideIntHelper(c)
	g.emitModPHelpers(c)
}

func (g *generator[W]) emitImports(c *code) {
	deps := []string{}
	// Include dependencies required for main harness.
	deps = append(deps,
		`"bufio"`, `"encoding/hex"`, `"encoding/json"`, `"fmt"`, `"math/big"`, `"os"`, `"strconv"`, `"strings"`)
	// The binary interchange frames stdout into packets (see writePacket),
	// whilst the JSON interchange only encodes with encoding/binary when
	// checkpointing.
	if !g.config.Json {
		deps = append(deps, `"bytes"`, `"encoding/binary"`)
	} else if g.config.CheckPointing.HasValue() {
		deps = append(deps, `"encoding/binary"`)
	}
	//
	if g.usesBits {
		deps = append(deps, `"math/bits"`)
	}
	// expand / expandPages (backing WOM and RAM growth) use slices.Grow.
	if len(g.outputs) > 0 || len(g.rams) > 0 || len(g.prams) > 0 {
		deps = append(deps, `"slices"`)
	}

	// The harness dependencies alone guarantee several imports, so the block
	// form is always appropriate.
	slices.Sort(deps)
	c.line("import (")
	//
	for _, d := range deps {
		c.line(d)
	}
	//
	c.line(")")

	c.line("")
}

// emitMemHelpers writes the bounds-checked read, write-once, row-stamping and
// growth helpers backing the memories, each only when some memory of that
// kind exists (or, for RamPage, when checkpointing).
func (g *generator[W]) emitMemHelpers(c *code) {
	var (
		usesMemory      = len(g.sroms) > 0 || len(g.inputs) > 0 || len(g.outputs) > 0 || len(g.rams) > 0 || len(g.prams) > 0
		isCheckpointing = g.config.CheckPointing.HasValue()
	)
	//
	if usesMemory || isCheckpointing {
		c.commentf("===============================================================================")
		c.commentf("Memory Helpers")
		c.commentf("===============================================================================")

		// Out-of-bounds reads (of roms / sroms) panic with an oobFailure,
		// rather than calling fail with a formatted message: this keeps the
		// read helpers cheap enough to inline even into large functions
		// (where the inlining budget is much smaller), with the message only
		// being formatted by failureHandler.
		if len(g.sroms) > 0 || len(g.inputs) > 0 {
			c.line("")
			c.commentf("oobFailure signals an out-of-bounds read of a read-only memory.")
			c.line("type oobFailure struct { addr uint64; name string }")
		}
		// woms
		if len(g.outputs) > 0 {
			c.line("")
			c.commentf("womFailure signals a conflicting write to a write-once memory.")
			c.line("type womFailure struct { addr uint64; name string }")
		}
		// paged rams
		if len(g.prams) > 0 {
			c.line("")
			c.linef("const pageSize = %d", pagedPageSize)
		}
		//
		if len(g.prams) > 0 {
			c.commentf("ensure paged memory has allocated cell at given address")
			c.line("func expandPage[T any](data [][]T, addr uint64) ([][]T,[]T,uint64) {")
			c.line("var (")
			c.line("pageNum = addr / pageSize")
			c.line("pageAddr = addr % pageSize")
			c.line(")")
			c.commentf("ensure enough pages")
			c.line("if pageNum >= uint64(len(data)) {")
			c.line("data = expand(data, pageNum+1)")
			c.line("}")
			c.commentf("access page")
			c.line("page := data[pageNum]")
			c.commentf("ensure page has capacity pages")
			c.line("if page == nil {")
			c.line("page = make([]T, pageAddr+1, pageSize)")
			c.line("data[pageNum] = page")
			c.line("} else if pageAddr >= uint64(len(page)) {")
			c.line("page = expand(page, pageAddr+1)")
			c.line("data[pageNum] = page")
			c.line("}")
			c.commentf("Done")
			c.line("return data, page, pageAddr")
			c.line("}")
		}
		// helpers
		if len(g.outputs) > 0 || len(g.rams) > 0 || len(g.prams) > 0 {
			c.commentf("ensure a given slice has at least n elements")
			c.line("func expand[T any](data []T, n uint64) []T {")
			c.line("return slices.Grow(data, int(n)-len(data))[:n]")
			c.line("}")
		}
	}
}

// conversionHelpers are the static (machine-independent) helpers backing the
// main harness: a parser for the input encoding and the byte<->cell packing
// shared with `zkc exec`.
const conversionHelpers = `// parseInput decodes an input memory's encoding: a hex string ("0x…", with "_"
// separators allowed) or a decimal literal — the same encoding ParseJsonInputFile
// accepts, so a file feeding "zkc exec" feeds this program unchanged.
func parseInput(s string) ([]byte, uint) {
	s = strings.ReplaceAll(s, "_", "")
	switch {
	case strings.HasPrefix(s, "0x"):
		return parseExtendedHexString(s[2:])
	case s == "":
		return nil, 0
	default:
		var v big.Int
		if _, ok := v.SetString(s, 10); !ok {
			exit("malformed numeric literal: %s\n", s)
		}
		bytes := v.Bytes()
		return bytes, uint(len(bytes)) * 8
	}
}

// hexString renders nbits of data in the extended hex format (the inverse of
// parseExtendedHexString).
func hexString(data []byte, nbits uint) string {
	if tail := nbits % 8; tail != 0 {
		return fmt.Sprintf("0x%s~%d", hex.EncodeToString(data), tail)
	}
	return "0x" + hex.EncodeToString(data)
}

// parseExtendedHexString parses a hex in the extended format (i.e. where "~" is
// used to indicated masked trailing bits).
func parseExtendedHexString(s string) ([]byte, uint) {
	var (
		splits    = strings.Split(s, "~")
		data, err = hex.DecodeString(splits[0])
		nbits     = uint(len(data) * 8)
	)
	//
	if err != nil {
		exit("%s\n", err.Error())
	} else if len(splits) > 2 {
		exit("malformed extended hex string: %s\n", s)
	} else if len(splits) != 1 {
		var mask uint64
		// parse mask
		if mask, err = strconv.ParseUint(splits[1], 10, 3); err != nil {
			exit("%s\n", err.Error())
		} else if len(data) == 0 {
			exit("malformed extended hex string: %s\n", s)
		} else if mask > 7 || mask == 0 {
			exit("malformed extended hex string (invalid mask): %s\n", s)
		} else if rest := data[len(data)-1] << mask; rest != 0 {
			exit("malformed extended hex string (non-zero masked bits): %s\n", s)
		}
		//
		nbits = nbits - 8 + uint(mask)
	}
	//
	return data, nbits
}

// encodeBytes packs one value per data line into a tightly-packed big-endian
// bit stream, cycling through the line widths; a mirror of the VM's EncodeBits
// and the inverse of decodeBytes.
func encodeBytes(values []uint64, widths []uint) ([]byte, uint) {
	var totalBits uint
	for i := range values {
		totalBits += widths[i%len(widths)]
	}
	out := make([]byte, (totalBits+7)/8)
	var off uint
	for i, v := range values {
		w := widths[i%len(widths)]
		for j := uint(0); j < w; j++ {
			if (v>>(w-1-j))&1 != 0 {
				out[(off+j)/8] |= 1 << (7 - (off+j)%8)
			}
		}
		off += w
	}
	return out, totalBits
}

type bitArray struct {
	data []byte
	// total bits available
	total uint
	// bit offset
	offset uint
}

func (p *bitArray) roundsOf(round uint) (uint,bool) {
	return p.total / round, p.total % round == 0
}

func (p *bitArray) read64(bits uint) uint64 {
	var (
	   v uint64
	   offset = p.offset
	)
	//
	for i := uint(0); i < bits; i++ {
		bit := (p.data[(offset+i)/8] >> (7 - (offset+i)%8)) & 1
		v = v<<1 | uint64(bit)
	}
	//
	p.offset += bits
	//
	return v
}

// append64 appends the low bits of val, most significant first (the inverse of
// read64).  It writes a byte's worth at a time, and relies on data holding
// exactly the bytes needed for total bits with any spare trailing bits zero.
func (p *bitArray) append64(bits uint, val uint64) {
	for bits > 0 {
		// spare bits in the final byte
		spare := (8 - p.total%8) % 8
		//
		if spare == 0 {
			p.data = append(p.data, 0)
			spare = 8
		}
		// take the next (most significant) n bits
		n := min(spare, bits)
		chunk := byte(val>>(bits-n)) & (0xff >> (8 - n))
		//
		p.data[len(p.data)-1] |= chunk << (spare - n)
		p.total += n
		bits -= n
	}
}
`

func (g *generator[W]) emitConversionHelpers(c *code) {
	c.commentf("===============================================================================")
	c.commentf("Encoding / Decoding Helpers")
	c.commentf("===============================================================================")
	c.line("")
	c.raw(conversionHelpers)
	c.line("")
}

// emitMainHarness writes the package-main entry point.  It reads the inputs as
// JSON (one hex/decimal string per input memory, matching `zkc exec`), decodes
// each into its data-line cells, runs the program, and writes the outputs as
// JSON hex strings in the same encoding (either as a JSON line, or within an
// output packet of the binary interchange).  When checkpointing, checkpoints
// are written to stdout ahead of the outputs.  Exit 1 signals an execution
// error (a rejected trace — the reference error path); exit 2 signals an I/O
// problem.
func (g *generator[W]) emitMainHarness(c *code) {
	c.line("func main() {")
	c.commentf("handler for failures / early termination")
	c.line("defer failureHandler()")
	// Flush buffered printf output on the way out.
	if g.usesHelper(helperDbgWriter) {
		c.line("defer dbgw.Flush()")
	}
	//
	c.commentf("read input memories")
	c.line("readInputs()")
	//
	if g.config.CheckPointing.HasValue() {
		g.emitBootCheckpoint(c)
	}
	//
	c.commentf("execute zkc main function")
	c.line("zkc_main()")
	c.commentf("write output memories")
	c.line("writeOutputs()")
	c.line("}")
	//
	g.emitFailureHandler(c)
	g.emitInputReader(c)
	g.emitOutputWriter(c)
	//
	if g.config.CheckPointing.HasValue() {
		g.emitWriteCheckpoint(c)
	}
}

// emitFailureHandler emits the deferred handler which turns a ZkC failure into
// exit code 1 (the reference error path), having first reported its message
// (see reportFailure), and a DONE into normal, successful termination.  Memory
// failures (oobFailure / womFailure) carry their details unformatted, so their
// messages (which match the interpreter's) are formatted here.  Since a DONE
// unwinds via panic from arbitrarily deep in the call stack, output collection
// for that path happens here rather than in main.  recover() must be called
// directly by the deferred function (and not, for example, be evaluated as an
// argument at the defer statement) for the panic to be caught.
func (g *generator[W]) emitFailureHandler(c *code) {
	c.line("")
	c.line("func failureHandler() {")
	c.line("switch r := recover(); f := r.(type) {")
	c.line("case nil:")
	c.line("case failure:")
	c.line("reportFailure(string(f))")
	//
	if len(g.sroms) > 0 || len(g.inputs) > 0 {
		c.line("case oobFailure:")
		c.line(`reportFailure(fmt.Sprintf("address %x out-of-bounds for memory %s", f.addr, f.name))`)
	}
	//
	if len(g.outputs) > 0 {
		c.line("case womFailure:")
		c.line(`reportFailure(fmt.Sprintf("address %x already written for write-only memory %s", f.addr, f.name))`)
	}
	//
	if g.usesHelper(helperDone) {
		c.line("case doneSignal:")
		c.line("writeOutputs()")
	}
	//
	c.line("default:")
	c.line("panic(r)")
	c.line("}")
	c.line("}")
	// reportFailure
	c.line("")
	c.commentf("reportFailure reports a failure message and exits with code 1.")
	c.line("func reportFailure(msg string) {")
	//
	if g.config.Json {
		c.line(`fmt.Fprintln(os.Stderr, "exec error:", msg)`)
	} else {
		c.commentf("report failure message to parent")
		c.linef("writePacket(append([]byte{%s}, msg...))", packetHeaderLiteral(packetFailure))
	}
	//
	c.line("os.Exit(1)")
	c.line("}")
}

func (g *generator[W]) emitInputReader(c *code) {
	c.line("")
	c.line("func readInputs() {")
	c.line("var raw map[string]string")
	c.commentf("read JSON from stdin")
	c.line("if err := json.NewDecoder(bufio.NewReader(os.Stdin)).Decode(&raw); err != nil {")
	c.line(`exit("decode: %s\n", err)`)
	c.line("}")

	for _, m := range g.inputs {
		c.line("{")
		c.linef("rawInput, ok := raw[%q]", m.name)
		c.linef(`if !ok { exit("decode: missing input %%q\n", %q) }`, m.name)
		c.linef("decode_%s(rawInput)", sanitize(m.name))
		c.linef("delete(raw, %q)", m.name)
		c.line("}")
	}

	c.line("for name := range raw {")
	c.line(`exit("decode: unknown input %q\n", name)`)
	c.line("}")
	c.line("}")
	c.line("")
	// Write memory decoders
	g.emitMemoryDecoders(c)
}

// emitOutputWriter emits writeOutputs(), which writes the output memories to
// stdout as a JSON object of hex strings: as a line under the JSON interchange,
// otherwise as the payload of an output packet.  The packet is encoded directly
// behind its (reserved) header, so no copy of the payload is made.
func (g *generator[W]) emitOutputWriter(c *code) {
	c.line("")
	c.line("func writeOutputs() {")
	//
	c.line("enc := map[string]string{}")
	// write outputs
	for _, m := range g.outputs {
		c.linef(`enc[%q] = hexString(encode_%s())`, m.name, sanitize(m.name))
	}
	//
	if g.config.Json {
		c.commentf("write JSON line to stdout")
		c.line("if err := json.NewEncoder(os.Stdout).Encode(enc); err != nil {")
	} else {
		c.commentf("write JSON packet to stdout")
		c.linef("buf := bytes.NewBuffer([]byte{%s})", packetHeaderLiteral(packetOutput))
		c.line("if err := json.NewEncoder(buf).Encode(enc); err != nil {")
	}
	//
	c.line(`exit("encode: %s\n", err)`)
	c.line("}")
	//
	if !g.config.Json {
		c.line("writePacket(buf.Bytes())")
	}
	//
	c.line("}")
	c.line("")
	// Write memory encoders
	g.emitMemoryEncoders(c)
	//
	if !g.config.Json {
		g.emitPacketWriter(c)
	}
}

// emitPacketWriter emits writePacket(buf), which writes buf to stdout as one
// packet of the binary interchange (see readPackets): buf[0] holds the packet
// kind, the following four bytes are reserved for the payload length (filled in
// here) and the payload follows.  Reserving the header in the caller's buffer
// (see packetHeaderLiteral) means a packet is written with a single Write and
// without copying the payload.
func (g *generator[W]) emitPacketWriter(c *code) {
	c.line("")
	c.line("func writePacket(buf []byte) {")
	c.linef("n := len(buf) - %d", packetHeaderSize)
	c.commentf("payload length must fit the uint32 header")
	c.line("if uint64(n) > 0xFFFFFFFF {")
	c.line(`exit("packet: byte payload exceeds limit (%d)\n",n)`)
	c.line("}")
	c.line("binary.BigEndian.PutUint32(buf[1:], uint32(n))")
	c.line("if _, err := os.Stdout.Write(buf); err != nil {")
	c.line(`exit("packet: %s\n", err)`)
	c.line("}")
	c.line("}")
}

// packetHeaderLiteral returns the bytes of a packet header for the given kind,
// with a zero (i.e. not yet known) payload length, as a comma separated list
// suitable for a []byte literal or variadic append.
func packetHeaderLiteral(kind byte) string {
	return fmt.Sprintf("%d%s", kind, strings.Repeat(", 0", packetHeaderSize-1))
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
func (g *generator[W]) emitWriteCheckpoint(c *code) {
	c.line("")
	c.commentf("buffer reused across checkpoints")
	c.line("var checkpointBuffer []byte")
	c.line("")
	c.line("func writeCheckpoint(fid uint16, args []byte, steps uint64) {")
	//
	if g.config.Json {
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
	if g.config.Json {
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
	g.emitCheckpointWriters(c)
	g.emitCheckpointWriterHelpers(c)
}

// emitCheckpointArgs emits a local "args" holding the input registers of the
// given (shard) function packed as checkpoint argument bytes, mirroring
// interpreter.Pack: each register big endian in cellByteWidth bytes.  As with
// interpreter.Checkpoint, this covers every input register, including any
// threaded stamp-in inputs (see ThreadTimestamps): Restore refills the whole
// input frame from these bytes and, hence, expects the stamps to be present.
func (g *generator[W]) emitCheckpointArgs(c *code, fn *descFunction[W]) {
	c.line("var args []byte")
	//
	for i := range fn.NumInputs() {
		var (
			r = fn.Register(regId(i))
			l = g.limbOf(fn, regId(i))
		)
		//
		c.commentf("argument %q", r.Name())
		c.linef("args = append%d(args, %s(%s))", g.byteWidthOf(r), g.dataTypeOf(r), l.reg)
	}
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

func (g *generator[W]) emitCheckpointWriterHelpers(c *code) {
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
	//
	c.line("func append8(buf []byte, val uint8) []byte {")
	c.line("return append(buf,val)")
	c.line("}")
	c.line("")
	//
	c.line("func append16(buf []byte, val uint16) []byte {")
	c.line("return binary.BigEndian.AppendUint16(buf,val)")
	c.line("}")
	c.line("")
	//
	c.line("func append24(buf []byte, val uint32) []byte {")
	c.line("buf = append(buf,uint8(val>>16))")
	c.line("return binary.BigEndian.AppendUint16(buf,uint16(val))")
	c.line("}")
	c.line("")
	//
	c.line("func append32(buf []byte, val uint32) []byte {")
	c.line("return binary.BigEndian.AppendUint32(buf,val)")
	c.line("}")
	c.line("")
	//
	c.line("func append40(buf []byte, val uint64) []byte {")
	c.line("buf = append(buf,uint8(val>>32))")
	c.line("return binary.BigEndian.AppendUint32(buf,uint32(val))")
	c.line("}")
	c.line("")
	//
	c.line("func append48(buf []byte, val uint64) []byte {")
	c.line("buf = binary.BigEndian.AppendUint32(buf,uint32(val>>16))")
	c.line("return binary.BigEndian.AppendUint16(buf,uint16(val))")
	c.line("}")
	c.line("")
	//
	c.line("func append56(buf []byte, val uint64) []byte {")
	c.line("buf = binary.BigEndian.AppendUint32(buf,uint32(val>>24))")
	c.line("buf = binary.BigEndian.AppendUint16(buf,uint16(val>>8))")
	c.line("return append(buf,uint8(val))")
	c.line("}")
	c.line("")
	//
	c.line("func append64(buf []byte, val uint64) []byte {")
	c.line("return binary.BigEndian.AppendUint64(buf,val)")
	c.line("}")
	c.line("")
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
		var name = sanitize(m.name)
		//
		c.commentf("memory %q", m.name)
		//
		c.linef("buf = checkpoint_%s(buf)", name)
	}
}

// ===========================================================================
// Function emission
// ===========================================================================

// goFuncName returns the Go function name for a ZkC function.
func goFuncName[W word.Word[W]](fn *descFunction[W]) string { return "zkc_" + sanitize(fn.Name()) }

// emitFunction emits a complete Go function: signature, register locals, body.
// Input registers become parameters (named rN so the operand helpers address
// them unchanged) and output registers become plain results.  The boot frame
// ('main') has neither (the compiler rejects entry point parameters).  When
// checkpointing, the shard function is preceded by its checkpointing clock.
func (g *generator[W]) emitFunction(c *code, id uint, fn *descFunction[W], cfg Config) error {
	//
	if cfg.CheckPointing.HasValue() {
		var cp = cfg.CheckPointing.Unwrap()
		//
		if cp.Pivot() == fn.Name() {
			if err := g.emitShardingStrategyDecl(c, cfg); err != nil {
				return err
			}
		}
	}
	// NOTE: the boot function is guaranteed to have no arguments or returns.
	g.emitFunctionSignature(c, fn)
	//
	if err := g.emitFunctionBody(c, id, fn, cfg); err != nil {
		return err
	}
	//
	c.line("}")
	c.line("")
	//
	return nil
}

func (g *generator[W]) emitFunctionSignature(c *code, fn *descFunction[W]) {
	var (
		isBoot   = fn.Name() == "main"
		nInputs  = fn.NumInputs()
		nOutputs = fn.NumOutputs()
		outNames []string
		retType  string
		paramFmt []string
	)
	// Parameters
	for i := range nInputs {
		l := g.limbOf(fn, regId(i))
		paramFmt = append(paramFmt, fmt.Sprintf("%s uint64", l.reg))
	}
	// Returns
	for i := range nOutputs {
		l := g.limbOf(fn, regId(nInputs+i))
		outNames = append(outNames, l.reg)
	}
	//
	switch len(outNames) {
	case 0:
	case 1:
		retType = " uint64"
	default:
		retType = " (" + strings.TrimSuffix(strings.Repeat("uint64, ", len(outNames)), ", ") + ")"
	}
	//
	c.commentf("%s corresponds to ZkC function %q.", goFuncName(fn), fn.Name())
	c.linef("func %s(%s)%s {", goFuncName(fn), strings.Join(paramFmt, ", "), retType)
	//
	g.cur = fnView{isBoot: isBoot, outNames: outNames}
}

func (g *generator[W]) emitFunctionBody(c *code, id uint, fn *descFunction[W], cfg Config) error {
	var (
		regs = fn.Registers()
	)
	// Emit the body to a fixpoint: each pass replays the emitters (the
	// analysis transfer function) over the whole body; label states stabilise
	// within a few passes thanks to widening (see intervals).  The final
	// stable pass IS the emitted body.  Helper flags are reset per pass so
	// only the final pass decides them.
	var (
		body                             code
		savedBits, savedMP, savedHelpers = g.usesBits, g.usesModP, cloneHelpers(g.helpers)
	)

	g.iv = newIntervals(fn, g.config.NoIntervals)

	for pass := 0; ; pass++ {
		body = code{}
		g.usesBits, g.usesModP = savedBits, savedMP
		g.helpers = cloneHelpers(savedHelpers)
		g.iv.beginPass()

		if err := g.emitFunctionVectors(&body, id, fn); err != nil {
			return err
		}

		if g.iv.stable() {
			break
		}
		// Safety valve: an unexpected non-terminating fixpoint falls back to
		// width-derived bounds (the next pass is then trivially stable).
		if pass >= 8 {
			g.iv.disabled = true
		}
	}
	// The self-tail-call back edge lands BEFORE the local declarations, so each
	// iteration re-executes them and starts from a zeroed frame, exactly like
	// the interpreter's frame reuse.
	if g.cur.tailLoop {
		c.line("entry:")
	}
	//
	used, read := usedRegisters(body.String())
	// Variable declarations
	for i := fn.NumInputs(); i < uint(len(regs)); i++ {
		l := g.limbOf(fn, regId(i))
		if !used[l.reg] {
			continue
		}

		c.linef("var %s uint64 // %s", l.reg, regs[i].Name())
		// Go rejects a variable that is only ever assigned; a write-only
		// register (e.g. a dead destructure limb) needs a blank use.
		if !read[l.reg] {
			c.linef("_ = %s", l.reg)
		}
	}
	//
	if cfg.CheckPointing.HasValue() {
		if strategy := cfg.CheckPointing.Unwrap(); strategy.Pivot() == fn.Name() {
			if err := g.emitShardingStrategyTick(c, id, fn, cfg); err != nil {
				return err
			}
		}
	}

	//
	c.raw(body.String())
	//
	return nil
}

// usedRegisters scans generated code for register tokens (rN), so emitFunction
// only declares the locals the body actually uses — and, separately, which of
// them are ever READ (an emitted assignment always has the `rX[, rY…] = rhs`
// shape, so tokens left of a leading `=` are writes; everything else is a
// read).  Comments are excluded: they quote ZkC register
// names, which may themselves look like rN.
func usedRegisters(body string) (used, read map[string]bool) {
	used, read = map[string]bool{}, map[string]bool{}

	collect := func(s string, into map[string]bool) {
		for _, tok := range regRefPattern.FindAllString(s, -1) {
			into[tok] = true
		}
	}

	for line := range strings.SplitSeq(body, "\n") {
		if i := strings.Index(line, "//"); i >= 0 {
			line = line[:i]
		}

		if m := assignPattern.FindStringSubmatch(line); m != nil {
			collect(m[1], used) // assignment targets: used, not read
			collect(m[2], read) // right-hand side: reads
			collect(m[2], used)
		} else {
			collect(line, read)
			collect(line, used)
		}
	}

	return used, read
}

var (
	regRefPattern = regexp.MustCompile(`\br\d+\b`)
	// assignPattern matches the emitted assignment shape `rX[, rY…] = rhs`
	// (plain `=` only — the emitters never use register tokens with `:=` or
	// compound ops).
	assignPattern = regexp.MustCompile(`^\s*(r\d+(?:, r\d+)*) = (.*)$`)
)

// returnOk renders the `return` performed by a RETURN instruction: the boot
// frame discards its outputs, whereas a callee returns its output registers.
func (g *generator[W]) returnOk() string {
	if len(g.cur.outNames) == 0 {
		return "return"
	}

	return "return " + strings.Join(g.cur.outNames, ", ")
}

// ===========================================================================
// Instruction emission
// ===========================================================================

// emitFunctionVectors walks the (vectorised) code, emitting one block per micro-
// instruction in program order, preceded by a label wherever a skip or jump
// targets that position.  A final (unreachable for well-formed code) panic
// satisfies Go's terminating-statement requirement and models falling off the
// end of the function.
func (g *generator[W]) emitFunctionVectors(c *code, id uint, fn *descFunction[W]) error {
	mapping := g.program.EnvironmentOf(uint16(id))
	code := fn.Vectors()
	labels := collectLabels(code)

	for vi, vec := range code {
		n := uint(len(vec.Bytecodes))
		for ci, insn := range vec.Bytecodes {
			at := pos{uint(vi), uint(ci)}
			if labels[at] {
				c.linef("%s:", labelName(at))
				g.iv.atLabel(at)
			}

			c.commentf("[%d.%d] %s", vi, ci, insn.String(mapping))

			if err := g.emitInstruction(c, fn, insn, uint(vi), uint(ci), n); err != nil {
				return err
			}
		}
	}
	// Fall-off-the-end target: only a malformed (non-terminating) program reaches
	// it, but it also guarantees the Go function ends in a terminating statement.
	// When the last instruction already transfers control and nothing jumps past
	// the end, the panic would be unreachable (go vet objects) — omit it.
	end := pos{uint(len(code)), 0}
	if labels[end] {
		c.linef("%s:", labelName(end))
	}

	if labels[end] || !endsTerminated(code, id) {
		c.line(`panic(failure("machine fell off end of function"))`)
	}

	return nil
}

// endsTerminated reports whether the final instruction of the code (if any)
// unconditionally transfers control, i.e. execution cannot fall off the end.
// A self tail call counts: it is emitted as an unconditional goto.
func endsTerminated[W word.Word[W]](code BytecodeVector[W], id uint) bool {
	if len(code) == 0 {
		return false
	}

	last := code[len(code)-1].Bytecodes

	if len(last) == 0 {
		return false
	}

	switch b := last[len(last)-1].(type) {
	case *bytecode.Skip[W], *bytecode.Jmp[W],
		*bytecode.Ret[W], *bytecode.Fail[W]:
		return true
	case *bytecode.Call[W]:
		return b.Never && uint(b.Target) == id
	default:
		return false
	}
}

func (g *generator[W]) emitInstruction(c *code, fn *descFunction[W], insn bytecode.Bytecode[W],
	vi, ci, vecLen uint) error {
	switch x := insn.(type) {
	case *bytecode.Arith[W]:
		return g.emitArith(c, fn, x)
	case *bytecode.Bitwise[W]:
		return g.emitBitwise(c, fn, x)
	case *bytecode.MulAdd[W]:
		return g.emitMulAdd(c, fn, x)
	case *bytecode.Cat[W]:
		return g.emitConcat(c, fn, x)
	case *bytecode.CheckCast[W]:
		return g.emitCheckCast(c, fn, x)
	case *bytecode.DivMod[W]:
		return g.emitDivMod(c, fn, x)
	case *bytecode.FieldArith[W]:
		return g.emitFieldOp(c, fn, x)
	case *bytecode.UintToField[W]:
		return g.emitUintToField(c, fn, x)
	case *bytecode.FieldToUint[W]:
		return g.emitFieldToUint(c, fn, x)
	case *bytecode.Intrinsic[W]:
		return g.emitIntrinsic(c, fn, x)
	case *bytecode.Debug[W]:
		// DEBUG (printf) has no effect on program outputs; it writes to stderr.
		return g.emitDebug(c, fn, x)
	case *bytecode.ReadWrite[W]:
		// The unconditional flag on a call (range checks) and the checkpoint
		// flag affect only constraint lowering, which gogen does not perform;
		// likewise memory reads/writes execute identically whatever their kind.
		// The Stamp operand (see ThreadTimestamps) is NOT ignored, however:
		// unlike the interpreter, generated code keeps no clock per memory,
		// and instead stamps the accessed row of a read-write memory with
		// this operand (see emitAccessPrologue).
		if x.Write {
			return g.emitMemWrite(c, fn, x)
		}

		return g.emitMemRead(c, fn, x)
	case *bytecode.Call[W]:
		return g.emitCall(c, fn, x)
	case *bytecode.Skip[W]:
		target := skipTarget(vi, ci, uint(x.Skip), vecLen)
		c.linef("goto %s", labelName(target))
		g.iv.edgeTo(target)
		g.iv.endOfFlow()

		return nil
	case *bytecode.SkipIf[W]:
		cond, err := g.condExpr(fn, x)
		if err != nil {
			return err
		}

		target := skipTarget(vi, ci, uint(x.Skip), vecLen)

		c.linef("if %s {", cond)
		c.linef("goto %s", labelName(target))
		c.line("}")
		g.iv.edgeTo(target)

		return nil
	case *bytecode.Switch[W]:
		return g.emitMultiwaySkip(c, fn, x, vi, ci, vecLen)
	case *bytecode.Dispatch[W]:
		return g.emitDispatch(c, fn, x, vi, ci, vecLen)
	case *bytecode.Jmp[W]:
		target := pos{uint(x.Target), 0}
		c.linef("goto %s", labelName(target))
		g.iv.edgeTo(target)
		g.iv.endOfFlow()

		return nil
	case *bytecode.Ret[W]:
		if x.Done {
			g.useHelper(helperDone)
			c.line("done()")
		} else {
			c.line(g.returnOk())
		}

		g.iv.endOfFlow()

		return nil
	case *bytecode.Fail[W]:
		if err := g.emitFail(c, fn, x); err != nil {
			return err
		}

		g.iv.endOfFlow()

		return nil
	default:
		return fmt.Errorf("gogen: unsupported bytecode %T", insn)
	}
}

// ===========================================================================
// Misc helpers
// ===========================================================================

// reg returns the Go local name for a register id.
func reg(id regId) string { return fmt.Sprintf("r%d", id) }

// localWidthOf returns the width of a register as represented in generated code:
// its declared width, or 64 for a native (field-element) register, which is a
// single uint64 local.  A field value fits uint64 since the modulus does (see
// maxFieldWidth), but a value at rest need not be reduced mod P: the mod-P
// emitters (emit_field.go) reduce operands as they combine them, mirroring the
// interpreter, which reduces only inside field ops.
func localWidthOf[W word.Word[W]](r descriptor.Register[W]) uint {
	if r.IsNative() {
		return 64
	}

	return r.Bitwidth().Unwrap()
}

// localRegWidth returns the width of a function's register (see widthOf).  Register
// splitting caps every integer register at the machine word's register width
// and, hence, at 64 bits (see maxRegisterWidth).
func (g *generator[W]) localRegWidth(rmap descriptor.RegisterMap[W], id regId) uint {
	var (
		r = rmap.Register(id)
		w = localWidthOf(r)
	)

	util.Assert(w <= maxRegisterWidth, "register %q wider than %d bits (u%d)", r.Name(), maxRegisterWidth, w)

	return w
}

// uintConst converts a word constant into a uint64.  Every such constant is
// expected to fit: arithmetic immediates are split to the (≤64-bit) register
// width alongside the registers they combine with, switch case values match
// their (≤64-bit) source register, field constants are below the (≤64-bit)
// modulus, and static memory contents are either split to the register width
// or are field elements.
func uintConst[W word.Word[W]](w W) uint64 {
	util.Assert(w.FitsWithin(64), "constant 0x%s wider than 64 bits", w.Text(16))
	return w.Uint64()
}

// constOperand renders a ≤64-bit instruction immediate as an exact operand.
func constOperand[W word.Word[W]](w W) operand {
	util.Assert(w.FitsWithin(64), "constant 0x%s wider than 64 bits", w.Text(16))
	return exact(w.BigInt())
}

// u128Limbs splits a word constant into its low and high uint64 limbs.  The
// word is at most 128 bits wide (see maxBandwidth), so the high limb fits.
func u128Limbs[W word.Word[W]](w W) (lo, hi uint64) {
	return w.Slice(64).Uint64(), w.Shr64(64).Uint64()
}

// u64Lit renders a uint64 constant with an explicit uint64 conversion so short
// variable declarations never infer int.
func u64Lit(v uint64) string {
	if v <= 7 {
		return fmt.Sprintf("uint64(%d)", v)
	}

	return fmt.Sprintf("uint64(0x%x)", v)
}

// hasNativeDataLine reports whether a memory has a field-element (native) data
// line, which has no fixed bit-width and so cannot cross the JSON byte boundary
// the main harness uses.
func hasNativeDataLine[W word.Word[W]](info memInfo[W]) bool {
	for _, r := range info.geom.DataRegisters() {
		if r.IsNative() {
			return true
		}
	}

	return false
}

func (g *generator[W]) classifyMemory(m *descriptor.Memory[W]) (memInfo[W], error) {
	info := memInfo[W]{
		name:    m.Name(),
		varName: g.uniqueName("zkc_" + sanitize(m.Name())),
		geom:    *m,
		fields:  cellFieldNames(m.Registers()),
	}
	// All memory traffic moves through uint64 cells.  The registers are
	// concatenated into a fresh slice since appending to the address registers
	// would write into the (shared) program being compiled.
	for _, r := range slices.Concat(info.geom.AddressRegisters(), info.geom.DataRegisters()) {
		util.Assert(localWidthOf(r) <= maxRegisterWidth,
			"memory %q register %q wider than %d bits", m.Name(), r.Name(), maxRegisterWidth)
	}

	// Record data-line widths for the byte encoding the main harness shares
	// with `zkc exec`.  Native (field-element) lines have no fixed width, so
	// memories using them are scratch-only — the main harness rejects them as
	// input/output (see Generate).
	if !hasNativeDataLine(info) {
		for _, r := range info.geom.DataRegisters() {
			info.dataWidths = append(info.dataWidths, r.Bitwidth().Unwrap())
		}
	}

	switch {
	case m.IsStatic():
		// Static read-only: bake the fixed contents into the generated program.
		info.role = sromStatic

		info.contents = toU64s(m.StaticContents())
	case m.IsPaged():
		info.role = pagedScratch
	case m.IsReadOnly():
		info.role = romInput
	case m.IsWriteOnly():
		info.role = womOutput
	case m.IsReadWrite():
		info.role = ramScratch
	default:
		return info, fmt.Errorf("gogen: unsupported memory %q (%T)", m.Name(), m)
	}

	return info, nil
}

// toU64s converts SROM contents into plain uint64s for baking.
func toU64s[W word.Word[W]](words []W) []uint64 {
	out := make([]uint64, len(words))

	for i, w := range words {
		out[i] = uintConst(w)
	}

	return out
}

// uniqueName reserves a sanitized identifier, suffixing on collision (distinct
// ZkC names may sanitize to the same Go identifier).
func (g *generator[W]) uniqueName(name string) string {
	for i := 0; ; i++ {
		candidate := name
		if i > 0 {
			candidate = fmt.Sprintf("%s_%d", name, i)
		}

		if !g.names[candidate] {
			g.names[candidate] = true
			return candidate
		}
	}
}

// cellFieldNames returns the Go field name for each of a memory's registers
// within its cell struct: the sanitized register name, suffixed on collision
// (distinct ZkC names may sanitize to the same Go identifier).  A name which
// cannot be used as is gains a leading underscore: one which is not a Go
// identifier (empty, leading digit, keyword), the blank identifier, or one
// shaped like a register local ("r3"), which usedRegisters would mistake for a
// use of that local.
func cellFieldNames[W word.Word[W]](regs []descriptor.Register[W]) []string {
	var (
		names = make([]string, len(regs))
		taken = map[string]bool{}
	)

	for i, r := range regs {
		name := sanitize(r.Name().String())
		for !token.IsIdentifier(name) || name == "_" || regRefPattern.MatchString(name) {
			name = "_" + name
		}

		candidate := name
		for n := 1; taken[candidate]; n++ {
			candidate = fmt.Sprintf("%s_%d", name, n)
		}

		taken[candidate] = true
		names[i] = candidate
	}

	return names
}

func sanitize(name string) string {
	var b strings.Builder

	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteRune('_')
		}
	}

	return b.String()
}

func commentText(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// formatSource runs gofmt over generated source, surfacing a numbered listing on
// failure to make codegen bugs easy to locate.
func formatSource(src string) (string, error) {
	out, err := format.Source([]byte(src))
	if err != nil {
		return "", fmt.Errorf("gogen: generated source is invalid Go: %w\n%s", err, numberLines(src))
	}

	return string(out), nil
}

func numberLines(src string) string {
	var b strings.Builder
	for i, line := range strings.Split(src, "\n") {
		fmt.Fprintf(&b, "%4d\t%s\n", i+1, line)
	}

	return b.String()
}

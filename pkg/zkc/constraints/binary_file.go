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
package constraints

import (
	"bytes"
	"encoding/binary"
	"encoding/gob"
	"errors"
	"fmt"
	"math"

	"github.com/LFDT-Lineth/zkc/pkg/ir"
	"github.com/LFDT-Lineth/zkc/pkg/ir/air"
	"github.com/LFDT-Lineth/zkc/pkg/ir/mir"
	"github.com/LFDT-Lineth/zkc/pkg/schema"
	"github.com/LFDT-Lineth/zkc/pkg/schema/constraint/checker"
	"github.com/LFDT-Lineth/zkc/pkg/trace"
	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/bit"
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/typed"
	"github.com/LFDT-Lineth/zkc/pkg/util/field"
	tracer "github.com/LFDT-Lineth/zkc/pkg/zkc/constraints/trace"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm"
)

// BINFILE_MAJOR_VERSION is the major version of the binary file format.
// Regardless of version, the file always begins with the ZKBINARY identifier
// followed by a hand-rolled binary Header.  The encoding of everything after
// the header is determined by the major version.
const BINFILE_MAJOR_VERSION uint16 = 1

// BINFILE_MINOR_VERSION is the minor version of the binary file format.  Files
// produced by this implementation may not be readable by older versions.
//
// v0.1 added the per-memory timestamp width (issue #2069); v0.2 added the
// paged flag to MemoryKind. Recompile older binaries containing memories:
// their payloads do not record whether those memories were paged.  v0.3
// removed the (unused) stamp flag from register descriptors.  Recompile any
// older binary: its registers still carry that flag and no longer decode.
const BINFILE_MINOR_VERSION uint16 = 3

// ZKC_EXEC is used as the file identifier for binary file types.  This just
// helps us identify actual binary files from corrupted files.
var ZKC_EXEC [8]byte = [8]byte{'z', 'k', 'c', ' ', 'e', 'x', 'e', 'c'}

// Tracer defines the type used for building traces.
type Tracer[F field.Element[F], W vm.Word[W]] = tracer.Builder[W, F]

// BinaryFile provides two pieces of functionality: (i) a means for serialising
// and deserialising a set of AIR constraints; (ii) a means for generating a
// trace for those constraints from a given set of inputs.  Thus, we can write a
// set of constraints to a binary file (e.g. on disk) which can then be read
// back and used to generate a zero-knowledge proof.
//
// Only the raw program (along with the header and attributes) is serialised;
// everything derived from it (the tracing / execution programs and the MIR /
// AIR constraints) is compiled on demand and memoised in the caches below.
//
// NOTE: a BinaryFile is *not* safe for concurrent use.  Since the derived
// artifacts are computed lazily, even apparently read-only methods (e.g.
// AirConstraints, Check, Execute, Trace) mutate the caches.  Callers sharing a
// BinaryFile across goroutines must therefore either provide their own
// synchronisation, or force every artifact they need before handing it out.
type BinaryFile[F field.Element[F], W vm.Word[W]] struct {
	// Header holds the magic identifier, version numbers, and optional JSON
	// metadata for the file.
	header Header
	// Attributes carry supplementary information that is not required for
	// constraint checking but may be useful for tooling (e.g. source-column
	// mappings for debug output).
	attributes []Attribute
	// Program is the high-level representation of the "constraints".
	program vm.Program[vm.Uint]
	// transformation configuration manages how the bytecode program is lowered
	// into its final form (either for fast-mode execution, or tracing).
	transformConfig vm.TransformConfig
	// cache (fast mode) execution program
	cachedExecutionProgram util.Option[vm.Program[vm.Uint128]]
	// cache tracing program
	cachedTracingProgram util.Option[vm.Program[W]]
	// cache (fast mode) gogen execution program
	cachedGoGenProgram util.Option[vm.Program[vm.Uint]]
	// cached mir constraints
	cachedMirConstraints util.Option[mir.Schema[F]]
	// cached air constraints
	cachedAirConstraints util.Option[air.Schema[F]]
}

// NewBinaryFile constructs a BinaryFile, for the given (raw) program, with a
// header stamped at the current major/minor version.  Metadata is an optional
// JSON blob stored verbatim in the header (pass nil for none), whilst
// attributes carry supplementary information for tooling (again, pass nil for
// none).  The field type parameter F determines the field against which the
// program's field configuration is checked on deserialisation, and for which
// constraints are subsequently generated.  No pipeline stages are ignored when
// compiling the derived artifacts --- see WithTransformConfig for that.
func NewBinaryFile[F field.Element[F], W vm.Word[W]](metadata []byte, attributes []Attribute,
	program vm.Program[vm.Uint]) *BinaryFile[F, W] {
	//
	var word W
	// Sanity check the tracing word has sufficient bandwidth to hold elements
	// of the target field.  Otherwise, any attempt to trace or execute the
	// program would fail deep within the interpreter.
	if word.Bandwidth() < program.Field().BandWidth {
		panic(fmt.Sprintf("tracing word %s (u%d) has insufficient bandwidth for field %s (u%d)",
			word.Config().Name, word.Bandwidth(), program.Field().Name, program.Field().BandWidth))
	}
	//
	return &BinaryFile[F, W]{
		header:                 Header{ZKC_EXEC, BINFILE_MAJOR_VERSION, BINFILE_MINOR_VERSION, metadata},
		attributes:             attributes,
		program:                program,
		transformConfig:        vm.DEFAULT_TRANSFORMS,
		cachedExecutionProgram: util.None[vm.Program[vm.Uint128]](),
		cachedTracingProgram:   util.None[vm.Program[W]](),
		cachedGoGenProgram:     util.None[vm.Program[vm.Uint]](),
		cachedMirConstraints:   util.None[mir.Schema[F]](),
		cachedAirConstraints:   util.None[air.Schema[F]](),
	}
}

// WithTransformConfig allows the default transform configuration to be
// overridden (e.g. for specifying which pipeline stages to ignore, etc).  Since
// this changes how those artifacts are compiled, anything already cached
// against the previous transform config is discarded.  This returns the
// receiver, allowing it to be chained onto NewBinaryFile.
func (p *BinaryFile[F, W]) WithTransformConfig(config vm.TransformConfig) *BinaryFile[F, W] {
	p.transformConfig = config
	// Discard artifacts compiled under the previous set of ignores.
	p.clearCachedArtifacts()
	//
	return p
}

// Attributes returns the set of attributes embedded in this binary file.
func (p *BinaryFile[F, W]) Attributes() []Attribute {
	return p.attributes
}

// Header returns the binary file header, which contains the file version and
// optional metadata.
func (p *BinaryFile[F, W]) Header() Header {
	return p.header
}

// Field returns the field configuration for which this binary file is compiled.
// The primary purpose of this is to allow sanity check that the fields match
// between the client and what is embedded in this file.
func (p *BinaryFile[F, W]) Field() field.Config {
	return p.program.Field()
}

// MaxStaticHeight records the maximum height (i.e. number of rows) of static
// tables used when this binary was compiled.  It must be carried in the file so
// that constraints regenerated from it match those produced at compile time
// (the range constraints baked into the machine depend on this value).
func (p *BinaryFile[F, W]) MaxStaticHeight() uint {
	return p.program.MaxStaticHeight()
}

// RawProgram returns the raw bytecode program encoded in this file, which has
// not been lowered or subject to register splitting.  As such, it is not a
// suitable form for most use cases.
func (p *BinaryFile[F, W]) RawProgram() vm.Program[vm.Uint] {
	return p.program
}

// GoGenProgram returns a gogen-compatible version of the program encoded in
// this file, suitable for fast-mode execution.  This corresponds to the raw
// program after lowering and register splitting as appropriate for fast-mode
// execution.  This will be constructed by compiling it from the raw program
// upon first call, and subsequently cached.
func (p *BinaryFile[F, W]) GoGenProgram() vm.Program[vm.Uint] {
	// Check cache
	if !p.cachedGoGenProgram.HasValue() {
		var (
			stats = util.NewPerfStats()
			// Construct gogen execution program
			program = vm.TransformForGoGenExecution(p.program, p.transformConfig)
		)
		// Cache lowered program
		p.cachedGoGenProgram = util.Some(program)
		// Log stats
		stats.Log("Compiling gogen program")
	}
	//
	return p.cachedGoGenProgram.Unwrap()
}

// TracingProgram returns the program used for tracing.  This corresponds to the
// raw program after lowering and register splitting as appropriate for tracing.
// This will be constructed by compiling it from the raw program upon first
// call, and subsequently cached.
//
// NOTE: this mutates the cache and is therefore not safe for concurrent use.
func (p *BinaryFile[F, W]) TracingProgram() vm.Program[W] {
	// Check cache
	if !p.cachedTracingProgram.HasValue() {
		var (
			stats = util.NewPerfStats()
			// Lower bytecode program
			program = vm.TransformForTracing[vm.Uint, W](p.program, p.transformConfig)
		)
		// Cache lowered program
		p.cachedTracingProgram = util.Some(program)
		// Log stats
		stats.Log("Compiling tracing program")
	}
	//
	return p.cachedTracingProgram.Unwrap()
}

// ExecutionProgram returns the program used for (fast mode) execution.  This
// corresponds to the raw program after lowering and register splitting as
// appropriate for fast-mode execution.  This will be constructed by compiling
// it from the raw program upon first call, and subsequently cached.
//
// NOTE: this mutates the cache and is therefore not safe for concurrent use.
func (p *BinaryFile[F, W]) ExecutionProgram() vm.Program[vm.Uint128] {
	// Check cache
	if !p.cachedExecutionProgram.HasValue() {
		var (
			stats = util.NewPerfStats()
			// Lower bytecode program
			program = vm.TransformForExecution[vm.Uint, vm.Uint128](p.program, p.transformConfig)
		)
		// Cache lowered program
		p.cachedExecutionProgram = util.Some(program)
		// Log stats
		stats.Log("Compiling (fast mode) execution program")
	}
	//
	return p.cachedExecutionProgram.Unwrap()
}

// MirConstraints returns the mid-level (MIR) constraints generated from the
// program encoded in this file. The constraints are constructed by compiling
// them from the tracing program upon first call, and subsequently cached.
// Observe that the MIR constraints should only be used for debugging purposes,
// as they are not intended for sound constraint checking.
//
// NOTE: this mutates the cache and is therefore not safe for concurrent use.
func (p *BinaryFile[F, W]) MirConstraints() mir.Schema[F] {
	// Check cache
	if !p.cachedMirConstraints.HasValue() {
		var (
			stats  = util.NewPerfStats()
			tracer = p.TracingProgram()
		)
		// Generate + cache mid-level intermediate representation
		p.cachedMirConstraints = util.Some(GenerateMirConstraints[W, F](tracer))
		// Log stats
		stats.Log("Compiling MIR constraints")
	}
	//
	return p.cachedMirConstraints.Unwrap()
}

// AirConstraints returns the arithmetic (AIR) constraints encoded in this file.
// The constraints are constructed by compiling them from the tracing program
// upon first call, and subsequently cached.
//
// NOTE: this mutates the cache and is therefore not safe for concurrent use.
func (p *BinaryFile[F, W]) AirConstraints() air.Schema[F] {
	// Check cache
	if !p.cachedAirConstraints.HasValue() {
		var (
			stats  = util.NewPerfStats()
			tracer = p.TracingProgram()
		)
		// Generate + cache arithmetic intermediate representation
		p.cachedAirConstraints = util.Some(GenerateAirConstraints[W, F](tracer))
		// Log stats
		stats.Log("Compiling AIR constraints")
	}
	//
	return p.cachedAirConstraints.Unwrap()
}

// clearCachedArtifacts discards every artifact derived from the raw program,
// such that each is recompiled on the next call to its accessor.  This is
// necessary whenever something they were compiled against changes (i.e. the
// program itself, or the set of ignored pipeline stages).
func (p *BinaryFile[F, W]) clearCachedArtifacts() {
	p.cachedExecutionProgram = util.None[vm.Program[vm.Uint128]]()
	p.cachedTracingProgram = util.None[vm.Program[W]]()
	p.cachedGoGenProgram = util.None[vm.Program[vm.Uint]]()
	p.cachedMirConstraints = util.None[mir.Schema[F]]()
	p.cachedAirConstraints = util.None[air.Schema[F]]()
}

// Check a given trace against the AIR constraints embodied in this binary file,
// potentially producing one (or more) constraint failures and/or other kinds of
// error.  The latter covers a range of error, including I/O errors, machine
// failures (e.g. executing the fail instruction), and other internal failures.
func (p *BinaryFile[F, W]) Check(config vm.TraceConfig, trace trace.LazyTrace[F]) ([]schema.Failure[F], []error) {
	var (
		stats = util.NewPerfStats()
		// Construct constraint checker
		checker = checker.New(p.AirConstraints()).
			WithParallelism(config.Parallelism())
	)
	// Check constraints
	failures, errors := checker.CheckLazy(trace)
	// Log stats
	stats.Log("Constraint checking")
	//
	return failures, errors
}

// Execute executes the program embodied by these constraints in chunks of n
// steps at a time, producing any outputs arising.  Execution is faster than
// trace because it does not record any internal information about the trace ---
// it simply extracts the outputs at the end.
func (p *BinaryFile[F, W]) Execute(input map[string]bit.Array, config vm.ExecutionConfig,
) (output map[string]bit.Array, errs []error) {
	var checkpointing = config.Checkpointing()
	// TODO: currently, for gogen execution it compiles (and deletes) the gogen
	// binary every time, which is not optimal.  See #2331
	if gogen := config.GoGen(); gogen.HasValue() && checkpointing.HasValue() {
		// TODO: drop gogen program and use execution program directly.  See
		// #2332
		// Fast-mode execution via gogen
		output, _, errs = vm.BootAndCheckpointWithGogen(p.GoGenProgram(), input, checkpointing.Unwrap(), gogen.Unwrap())
	} else if gogen.HasValue() {
		// Fast-mode execution via gogen
		output, _, errs = vm.BootAndExecuteWithGogen(p.GoGenProgram(), input, gogen.Unwrap())
	} else if checkpointing.HasValue() {
		// Fast-mode execution via interpreter (with checkpointing)
		// Boot and execute fast machine
		output, _, errs = vm.BootAndCheckpoint(p.ExecutionProgram(), input, checkpointing.Unwrap())
	} else {
		// Fast-mode execution via interpreter
		var (
			program = p.ExecutionProgram()
			bci     = vm.NewBytecodeInterpreter(program)
		)
		// Boot and execute fast machine
		output, _, errs = vm.BootAndExecute(program, bci, input, math.MaxUint)
	}
	//
	return output, errs
}

// Trace generates a (lazy)) trace from the given inputs for the contraints
// embodied in this file.  Inputs are given as byte arrays which are decoded via
// vm.DecodeInputs() based on the register types of the corresponding memory.
// Observe that, since a lazy trace is returned, this function does not actually
// do any tracing.  Rather, tracing will happen on-demand as the lazy trace is
// consumed.
//
// There two distinct failures modes here which are distinguished by the option.
// If an unrecoverable error occurs, then None() is returned instead of a trace.
// However, if a recoverable error occurs, then both trace.HasValue() and
// len(errors) > 0 will hold at the same time.  An unrecoverable error indicates
// it was not possible to generate a trace at all (e.g. inputs are malformed, or
// some kind of internal failure arose during execution).  In contrast, a
// recoverable error indicates the machine executed correctly but reached a
// failure of some kind (e.g. it executed the fail instruction, or an arithmetic
// overflow arose, etc).  In this case, the trace is returned so it can be used
// (e.g. when testing to check that the constraints fail as they should, etc).
func (p *BinaryFile[F, W]) Trace(input map[string]bit.Array, cfg vm.TraceConfig,
) (output map[string]bit.Array, trace util.Option[trace.LazyTrace[F]], errors []error) {
	//
	var (
		// Initialise trace builder from configuration
		builder = vm.NewTraceBuilder[W, F, Tracer[F, W]](cfg,
			p.ExecutionProgram(), p.TracingProgram(), p.GoGenProgram(), p.AirConstraints())
	)
	// Execute machine
	return builder.BootAndTrace(input)
}

// TraceInputs is really a dedicated helper function which can be used to
// construct the trace for an input memory.  Since the contents of an input
// memory is known "a priori" to execution, it is possible to trace one without
// actually executing the program.  This can be useful, for example, when one
// wants to commit to the input, etc.
//
// NOTE: the result trace for the given module should identical to that returned
// (in each shard) from the primary Trace() function.  Thus, it includes the
// usual control lines required for a ROM along with padding, and whatever else
// would normally be in its trace.
func (p *BinaryFile[F, W]) TraceInputs(inputs map[string]bit.Array, cfg vm.TraceConfig) (trace.Shard[F], error) {
	var (
		errs    []error
		program = p.TracingProgram()
		// Construct high-level trace builder
		tracerBuilder tracer.Builder[W, F]
		// Construct low-level trace builder
		irTraceBuilder = ir.NewTraceBuilder[F]().
				WithValidation(false).
				WithParallelism(false).
				WithExpansion(true).
				WithPadding(cfg.PaddingStrategy())
		// Map for decoded inputs
		input map[string][]W
	)
	// Decode inputs and check everything makes sense.
	if input, errs = vm.DecodeOptionalInputs(program, inputs); len(errs) != 0 {
		return trace.Shard[F]{}, errors.Join(errs...)
	}
	// Initialise high-level trace builder
	tracerBuilder = tracerBuilder.Init(program)
	// Iterate decoded inputs and trace them.
	for name, contents := range input {
		var romId, _ = program.HasModule(name)
		// Extract read-only memory
		rom := program.Module(romId).(*vm.Memory[W])
		// Trace input memory
		tracerBuilder.TraceMemory(romId, vm.NewReadOnlyRuntimeMemory(*rom, contents...), program.Field())
	}
	// Finally, expand and pad traced inputs
	shard, errs := irTraceBuilder.BuildShard(p.AirConstraints(), tracerBuilder.Build())
	// Sanity check
	if len(errs) != 0 {
		return trace.Shard[F]{}, errors.Join(errs...)
	}
	// Filter out all modules unrelated to the original inputs, as trace
	// expansion can actually add various modules it thinks are necessary (e.g.
	// for range checks).
	shard = trace.FilterShard(shard, func(mid uint) bool {
		var _, ok = inputs[shard.Module(mid).Name()]
		// Done
		return ok
	})
	// Done
	return shard, nil
}

// ============================================================================
// Encoding / Decoding
// ============================================================================

// MarshalBinary converts the BinaryFile into a sequence of bytes.
func (p *BinaryFile[F, W]) MarshalBinary() ([]byte, error) {
	var (
		buffer     bytes.Buffer
		gobEncoder *gob.Encoder = gob.NewEncoder(&buffer)
	)
	// Bytes header
	headerBytes, err := p.header.MarshalBinary()
	//
	if err != nil {
		return nil, err
	}
	// Encode header
	buffer.Write(headerBytes)
	// Encode attributes
	if err := gobEncoder.Encode(p.attributes); err != nil {
		return nil, err
	}
	// Encode schema
	if err := gobEncoder.Encode(&p.program); err != nil {
		return nil, err
	}
	// Done
	return buffer.Bytes(), nil
}

// UnmarshalBinary initialises this BinaryFile from a given set of data bytes.
// This should match exactly the encoding above.
func (p *BinaryFile[F, W]) UnmarshalBinary(data []byte) error {
	var (
		err     error
		element F
		modulus = element.Modulus()
	)
	//
	buffer := bytes.NewBuffer(data)
	// Read header
	if err = p.header.UnmarshalBinary(buffer); err == nil && p.header.IsCompatible() {
		// Looks good, proceed.
		decoder := gob.NewDecoder(buffer)
		// Proceed to decoding any attributes.
		if err = decoder.Decode(&p.attributes); err == nil {
			if err = decoder.Decode(&p.program); err == nil {
				// Discard the ignores configured against the previous program,
				// since they are a property of how that program was to be
				// compiled (see WithIgnores).
				p.transformConfig = vm.DEFAULT_TRANSFORMS
				// Discard anything cached against the previous program, since
				// this file now describes a different one.
				p.clearCachedArtifacts()
				// extract modulus defined used for the compiling the given
				// constraints.
				var mod = p.program.Field().Modulus()
				// check for compatible field
				if modulus.Cmp(mod) != 0 {
					err = fmt.Errorf("incompatible prime field (0x%s versus 0x%s))", modulus.Text(16), mod.Text(16))
				}
			}
		}
	} else if err == nil {
		err = fmt.Errorf("incompatible binary file was v%d.%d, but expected v%d.%d)",
			p.header.MajorVersion, p.header.MinorVersion, BINFILE_MAJOR_VERSION, BINFILE_MINOR_VERSION)
	}
	//
	return err
}

// ============================================================================

// Header is the fixed-layout prefix of every binary file.  It is serialised
// using a hand-rolled big-endian encoding (not gob) so that the magic
// identifier and version numbers can be read without a full decode.
type Header struct {
	// Identifier is the 8-byte magic constant "zkbinary" that marks the file type.
	Identifier [8]byte
	// MajorVersion must match BINFILE_MAJOR_VERSION exactly for the file to be
	// considered compatible.
	MajorVersion uint16
	// MinorVersion must be ≤ BINFILE_MINOR_VERSION for the file to be
	// considered compatible.  Note this header check alone does not make an
	// older minor version decodable: the payload is assumed to be in the
	// current format (see BINFILE_MINOR_VERSION).
	MinorVersion uint16
	// MetaData is an optional JSON blob carrying key/value pairs (e.g. the
	// source file path, compiler version, or build timestamp).
	MetaData []byte
}

// IsBinaryFile checks whether the given data file begins with the expected
// "zkc exec" identifier.
func IsBinaryFile(data []byte) bool {
	var (
		zkc_exec [8]byte
		buffer   *bytes.Buffer = bytes.NewBuffer(data)
	)
	//
	if _, err := buffer.Read(zkc_exec[:]); err != nil {
		return false
	}
	// Check whether header identified
	return zkc_exec == ZKC_EXEC
}

// GetMetaData attempts to parse the metadata bytes as JSON which is then
// unmarshalled into a map.  This can fail if the embedded metadata bytes are
// not, in fact, JSON.  Observe that, if there are no metadata bytes, then nil
// will be returned.
func (p *Header) GetMetaData() (typed.Map, error) {
	// Check for empty metadata
	if len(p.MetaData) == 0 {
		return typed.NewMap(nil), nil
	}
	// Attempt to unmarshal metadata bytes
	return typed.FromJsonBytes(p.MetaData)
}

// SetMetaData attempts to set the metadata bytes for this header, using a JSON
// encoding of the given map.  If this fails, an error is returned and the
// metadata bytes are unaffected.
func (p *Header) SetMetaData(metadata typed.Map) error {
	bytes, err := metadata.ToJsonBytes()
	// Check for error
	if err != nil {
		return err
	}
	// success
	p.MetaData = bytes
	//
	return nil
}

// MarshalBinary converts the BinaryFile Header into a sequence of bytes.
// Observe that we don't use GobEncoding here to avoid being tied to that
// encoding scheme.
func (p *Header) MarshalBinary() ([]byte, error) {
	var (
		buffer     bytes.Buffer
		majorBytes [2]byte
		minorBytes [2]byte
		metaLength [4]byte
	)
	// Marshall version numbers
	binary.BigEndian.PutUint16(majorBytes[:], p.MajorVersion)
	binary.BigEndian.PutUint16(minorBytes[:], p.MinorVersion)
	binary.BigEndian.PutUint32(metaLength[:], uint32(len(p.MetaData)))
	// Write identifier
	buffer.Write(p.Identifier[:])
	// Write major version
	buffer.Write(majorBytes[:])
	// Write minor version
	buffer.Write(minorBytes[:])
	// Write metadata length
	buffer.Write(metaLength[:])
	// Write metadata itself
	buffer.Write(p.MetaData)
	// Done
	return buffer.Bytes(), nil
}

// UnmarshalBinary initialises this BinaryFile Header from a given set of data bytes.
// This should match exactly the encoding above.
func (p *Header) UnmarshalBinary(buffer *bytes.Buffer) error {
	var (
		majorBytes      [2]byte
		minorBytes      [2]byte
		metaLengthBytes [4]byte
	)
	// Read identifier
	if n, err := buffer.Read(p.Identifier[:]); err != nil {
		return err
	} else if n != 8 {
		return errors.New("malformed binary file")
	}
	// Read major version
	if n, err := buffer.Read(majorBytes[:]); err != nil {
		return err
	} else if n != len(majorBytes) {
		return errors.New("malformed binary file")
	}
	// Read minor version
	if n, err := buffer.Read(minorBytes[:]); err != nil {
		return err
	} else if n != len(minorBytes) {
		return errors.New("malformed binary file")
	}
	// Read metadata length
	if n, err := buffer.Read(metaLengthBytes[:]); err != nil {
		return err
	} else if n != len(metaLengthBytes) {
		return errors.New("malformed binary file")
	}
	// Make space for the metadata
	var (
		metaLength        = binary.BigEndian.Uint32(metaLengthBytes[:])
		metaBytes  []byte = make([]byte, metaLength)
	)
	// Read metadata itself
	if n, err := buffer.Read(metaBytes[:]); err != nil {
		return err
	} else if n != len(metaBytes) {
		return errors.New("malformed binary file")
	}
	// Finally assign everything over
	p.MajorVersion = binary.BigEndian.Uint16(majorBytes[:])
	p.MinorVersion = binary.BigEndian.Uint16(minorBytes[:])
	p.MetaData = metaBytes
	// Done
	return nil
}

// IsCompatible reports whether this header can be decoded by the current
// version of go-corset.  Compatibility requires the "zkbinary" magic
// identifier, an exact match on the major version, and a minor version no
// greater than the current minor version.
func (p *Header) IsCompatible() bool {
	//
	return p.Identifier == ZKC_EXEC &&
		p.MajorVersion == BINFILE_MAJOR_VERSION &&
		p.MinorVersion <= BINFILE_MINOR_VERSION
}

// ============================================================================

// Attribute is an extension point for storing arbitrary metadata alongside the
// compiled schema.  Typical uses include source-to-column mappings and
// debug/profiling annotations.  Attribute values must be gob-encodable.
type Attribute interface {
	// AttributeName returns the name of this attribute.
	AttributeName() string
}

// GetAttribute returns the first instance of a given attribute, or nil if none
// exists.
func GetAttribute[T Attribute, F field.Element[F], W vm.Word[W]](binf *BinaryFile[F, W]) (T, bool) {
	var empty T
	//
	for _, attr := range binf.attributes {
		if a, ok := attr.(T); ok {
			return a, true
		}
	}
	//
	return empty, false
}

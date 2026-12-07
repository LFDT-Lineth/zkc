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
	"fmt"
	"slices"

	"github.com/LFDT-Lineth/zkc/pkg/util/collection/array"
	"github.com/LFDT-Lineth/zkc/pkg/util/field"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/descriptor"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/transform"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/word"
)

// TransformConfig provides a generic structure for controlling pipeline
// transformations.
type TransformConfig = transform.Config

// DEFAULT_TRANSFORMS provides default configuration settings for the
// pipeline transformations.
var DEFAULT_TRANSFORMS = transform.DEFAULT_CONFIG

// MAX_BITWIDTH_POLYNOMIAL_RANGE_CHECK is the largest bitwidth which is
// range-checked by a vanishing (polynomial) constraint, rather than by a lookup
// into a range module.
const MAX_BITWIDTH_POLYNOMIAL_RANGE_CHECK = transform.MAX_BITWIDTH_POLYNOMIAL_RANGE_CHECK

// RANGE_MODULE_PREFIX is the prefix of the name of every range module: the
// range module for a width N is named "$range_uN".
const RANGE_MODULE_PREFIX = transform.RANGE_MODULE_PREFIX

// RANGE_VALUE_NAME is the name of the column of a range module holding the
// values in range, which is the recipient of range-proof lookups.
const RANGE_VALUE_NAME = transform.RANGE_VALUE_NAME

// RangeSplit records how a width too wide for a static range table is
// destructured into a low half and a high half (see RangeSplits).
type RangeSplit = transform.RangeSplit

// RangeSplits determines, for a program transformed for tracing, how each width
// too wide for a static range table is destructured into two halves in order
// to be range-proved.
func RangeSplits[W Word[W]](p Program[W]) map[uint]RangeSplit {
	return transform.RangeSplits(p)
}

// TransformForExecution applies a transformation pipeline suitable for (fast
// mode) execution, whilst applying the given transformation configuration (e.g.
// to ignore any pipeline stages requested for debugging, etc).  The target word
// W2 determines the size at which to split registers.
func TransformForExecution[W1 Word[W1], W2 Word[W2]](p Program[W1], config transform.Config) Program[W2] {
	// Use target word to determine config
	var targetWord W2
	// Done
	return transformForExecutionRaw[W1, W2](p, targetWord.Config(), config)
}

// TransformForGoGenExecution applies a transformation pipeline suitable for
// (fast mode) execution under gogen, whilst applying the given transformation
// configuration (e.g. to ignore any pipeline stages requested for debugging,
// etc).  Registers are split against WORD_UINT128, whilst the program stays in
// the Uint representation required by gogen.
func TransformForGoGenExecution(p Program[Uint], config transform.Config) Program[Uint] {
	// Done
	return transformForExecutionRaw[Uint, Uint](p, WORD_UINT128, config)
}

// transformForExecutionRaw applies a transformation pipeline suitable for (fast
// mode) execution, whilst applying the given transformation configuration (e.g.
// to ignore any pipeline stages requested for debugging, etc).  Here, the
// target word configuration determines the register width to split against,
// which is distinct from the word type W2 the program is finally concretized
// into.  Observe that W2 must be large enough to hold all values of the target
// word, otherwise this will panic.
func transformForExecutionRaw[W1 Word[W1], W2 Word[W2]](p Program[W1], word WordConfig,
	config transform.Config) Program[W2] {
	//
	var (
		w2 W2
		//
		pipeline = NewTransformationPipeline("(fast mode) execution",
			InlineFunctions[W1](),
			Vectorize[W1](),
			ThreadTimestamps[W1](),
			SplitRegisters[W1](word),
			AllocateRegisters[W1](),
		)
	)
	// Sanity check
	if word.BandWidth > w2.Bandwidth() {
		panic(fmt.Sprintf("%s does not fit within u%d", word.Name, w2.Bandwidth()))
	}
	// Apply pipeline transformations
	return pipeline.Apply[W2](p, config)
}

// TransformForTracing applies a transformation pipeline suitable for tracing,
// whilst applying the given transformation configuration (e.g. to ignore any
// pipeline stages requested for debugging, etc).
func TransformForTracing[W1 Word[W1], W2 Word[W2]](p Program[W1], config transform.Config) Program[W2] {
	var (
		pipeline = NewTransformationPipeline("tracing",
			InlineFunctions[W1](),
			LowerFieldCasts[W1](),
			LowerBitwise[W1](),
			LowerDivisions[W1](),
			LowerComparisons[W1](),
			Vectorize[W1](),
			ThreadTimestamps[W1](),
			FactorSkipConditions[W1](),
			LowerSwitch[W1](),
			SplitRegisters[W1](p.Field()),
			FactorLimbEqualities[W1](),
			LowerOrXorAnd[W1](),
			AllocateRegisters[W1](),
			FlattenLookupAccess[W1](),
			ReduceRangeChecks[W1](),
			AddRangeChecks[W1](),
		)
	)
	// Ensure program flagged for tracing
	p = descriptor.NewProgram(true, p.Field(), p.MaxStaticHeight(), p.Modules()...)
	// Apply pipeline transformations
	return pipeline.Apply[W2](p, config)
}

// Transform represents a single transformation in a transformation pipeline.
// Every transform is uniquely identified by its name, and can specify other
// transforms which must (or must not) run before it.
type Transform[W Word[W]] struct {
	// name of this transform
	name string
	// Precondition which must hold for this transformation to be valid.
	precondition func(pipeline, transform string, i, n int, seen map[string]bool)
	// Transforms is the function which actually implements the transformation.
	transformer func(Program[W]) Program[W]
}

// TransformationPipeline represents single pipeline of transformations which
// are applied in sequence to transform a program in one form into an equivalent
// program in another form.  Example transformations would include register
// splitting, register allocation, lowering divisions, etc.
type TransformationPipeline[W1 Word[W1]] struct {
	name string
	// config encapsulates necessary information for transforms
	//config transform.Config
	// transforms provides the list of transforms in the order they should be
	// applied.
	transforms []Transform[W1]
}

// NewTransformationPipeline validates and constructs a new pipeline from a
// given set of transforms.  This will panic if the dependency requirements are
// not met.
func NewTransformationPipeline[W1 Word[W1]](name string, transforms ...Transform[W1],
) TransformationPipeline[W1] {
	// See holds those transforms seen in the pipeline so far.
	var seen = make(map[string]bool)
	//
	for i, t := range transforms {
		// Check precondition
		t.precondition(name, t.name, i, len(transforms), seen)
		// Mark transform as visited
		seen[t.name] = true
	}
	// Done
	return TransformationPipeline[W1]{name, transforms}
}

// Ignore any requested pipeline stages
func (p TransformationPipeline[W1]) Ignore(ignores ...string) TransformationPipeline[W1] {
	for _, ignore := range ignores {
		var (
			pred = func(t Transform[W1]) bool {
				return t.name == ignore
			}
		)
		//
		if index := slices.IndexFunc(p.transforms, pred); index >= 0 {
			p.transforms = array.RemoveAt(p.transforms, uint(index))
		}
	}
	//
	return p
}

// Apply this transformation pipeline to a given program, producing a
// transformed (but otherwise equivalent) program.
func (p TransformationPipeline[W1]) Apply[W2 word.Word[W2]](program Program[W1], config transform.Config) Program[W2] {
	// Identify stages to be ignored
	p = p.Ignore(config.Ignores...)
	// Apply each transformation in turn.
	for _, t := range p.transforms {
		program = t.transformer(program)
	}
	// Concretize program for target word
	nProgram := transform.ProgramToProgram[W1, W2](program)
	// Validate program to catch any introduced corruption as early as possible.
	if config.Validation {
		if err := ValidateProgram(nProgram); err != nil {
			panic(err)
		}
	}
	//
	return nProgram
}

const (
	// ADD_RANGE_CHECKS handle
	ADD_RANGE_CHECKS = "add-range-checks"
	// ALLOCATE_REGISTERS handle
	ALLOCATE_REGISTERS = "allocate-registers"
	// FACTOR_LIMB_EQUALITIES handle
	FACTOR_LIMB_EQUALITIES = "factor-limb-equalities"
	// FACTOR_SKIP_CONDITIONS handle
	FACTOR_SKIP_CONDITIONS = "factor-skip-conditions"
	//FLATTERN_LOOKUP_ACCESSES handle
	FLATTERN_LOOKUP_ACCESSES = "flattern-lookup-accesses"
	// INLINE_FUNCTIONS handle
	INLINE_FUNCTIONS = "inline-functions"
	// LOWER_BITWISE handle
	LOWER_BITWISE = "lower-bitwise"
	// LOWER_COMPARISONS handle
	LOWER_COMPARISONS = "lower-comparisons"
	// LOWER_DIVISIONS handle
	LOWER_DIVISIONS = "lower-divisions"
	// LOWER_FIELDCASTS handle
	LOWER_FIELDCASTS = "lower-fieldcasts"
	// LOWER_ORXORAND handle
	LOWER_ORXORAND = "lower-orxorand"
	// LOWER_SWITCH handle
	LOWER_SWITCH = "lower-switch"
	// REDUCE_RANGE_CHECKS handle
	REDUCE_RANGE_CHECKS = "reduce-range-checks"
	// SPLIT_REGISTERS handle
	SPLIT_REGISTERS = "split-registers"
	// THREAD_TIMESTAMPS handle
	THREAD_TIMESTAMPS = "thread-timestamps"
	// VECTORIZE handle
	VECTORIZE = "vectorize"
)

// VALID_TRANSFORMS contains the complete set of valid transform handles.
var VALID_TRANSFORMS = []string{
	ADD_RANGE_CHECKS,
	ALLOCATE_REGISTERS,
	FACTOR_LIMB_EQUALITIES,
	FACTOR_SKIP_CONDITIONS,
	FLATTERN_LOOKUP_ACCESSES,
	INLINE_FUNCTIONS,
	LOWER_BITWISE,
	LOWER_COMPARISONS,
	LOWER_DIVISIONS,
	LOWER_FIELDCASTS,
	LOWER_ORXORAND,
	LOWER_SWITCH,
	REDUCE_RANGE_CHECKS,
	SPLIT_REGISTERS,
	THREAD_TIMESTAMPS,
	VECTORIZE,
}

// LowerBitwise rewrites VM-level bitwise bytecodes into CALLs to helper
// functions, returning the updated bytecode program (the helper function
// modules are appended to it).
//
// NOTE: this transform must be applied BEFORE vectorization and register
// splitting.
func LowerBitwise[W word.Word[W]]() Transform[W] {
	var (
		transformer  = transform.LowerBitwise[W]
		precondition = before(VECTORIZE, SPLIT_REGISTERS)
	)
	//
	return Transform[W]{LOWER_BITWISE, precondition, transformer}
}

// LowerOrXorAnd rewrites bitwise AND/OR/XOR bytecodes into either a static-table
// lookup (a memory read) or a CALL to a helper function, returning the updated
// bytecode program (the helper / table modules are appended to it).  A single
// truth table is built, being the widest whose 2^(2*width) rows fit within
// maxStaticHeight.  An operation which fits that table is realised as a table
// read; wider operations call a single helper, which destructures its operands
// into chunks that are each read from the table.
//
// NOTE: unlike LowerBitwise, this transform must be applied AFTER register
// splitting and BEFORE range-constraint generation.
func LowerOrXorAnd[W word.Word[W]]() Transform[W] {
	var (
		transformer  = transform.LowerOrXorAnd[W]
		precondition = and(after(SPLIT_REGISTERS), before(ADD_RANGE_CHECKS))
	)
	//
	return Transform[W]{LOWER_ORXORAND, precondition, transformer}
}

// LowerComparisons rewrites SkipIf bytecodes with LT/GT/LTEQ/GTEQ conditions
// into arithmetic-only sequences using biased subtraction and sign-bit extraction.
// EQ and NEQ conditions are left unchanged.
func LowerComparisons[W word.Word[W]]() Transform[W] {
	var transformer = transform.LowerComparisons[W]
	//
	return Transform[W]{LOWER_COMPARISONS, noPrecondition, transformer}
}

// LowerFieldCasts (𝔽↔uint) first: the canonicality check for 𝔽→uint is
// emitted as a high-level "value < P" comparison, which the comparison and
// register-splitting passes below then turn into a subtract-with- borrow chain.
// It must therefore run before LowerComparisons and SplitRegisters.
func LowerFieldCasts[W word.Word[W]]() Transform[W] {
	var (
		transformer = transform.LowerFieldCasts[W]
	)
	//
	return Transform[W]{LOWER_FIELDCASTS, noPrecondition, transformer}
}

// LowerDivisions rewrites INT_DIV and INT_REM bytecodes into a non-deterministic
// hint followed by arithmetic validation:
//
//	Hint{DIV_HINT, q, r, w, x, y}   // prover fills quotient, remainder and range witness
//	qy = q * y
//	z0 = x - qy - r          // written into a 0-width register: asserts == 0
//	z1 = y - r - w - 1       // written into a 0-width register: asserts == 0
//
// This is a bytecode-level transform, so it runs before the program is
// decompiled into a word machine.
//
// NOTE: This pass must run before LowerComparisons.
func LowerDivisions[W word.Word[W]]() Transform[W] {
	var (
		transformer = transform.LowerDivisions[W]
	)
	//
	return Transform[W]{LOWER_DIVISIONS, noPrecondition, transformer}
}

// LowerSwitch rewrites Switch (multiway skip) bytecodes into equivalent
// sequences of SkipIf bytecodes.  Each dispatch case becomes a constant load of
// the case's value into a fresh register, followed by a conditional (EQ) skip
// against the dispatch register targeting the case's original destination.
// Cases are tested in order, preserving the first-match-wins semantics of the
// multiway dispatch; when no case matches, control falls through exactly as
// before.
//
// NOTE: this transform must run before register splitting (which does not
// support Switch bytecodes) and after FactorSkipConditions (to avoid
// refactoring bit-select diamonds emitted when lowering switches).
func LowerSwitch[W word.Word[W]]() Transform[W] {
	var (
		transformer  = transform.LowerSwitch[W]
		precondition = and(before(SPLIT_REGISTERS), after(FACTOR_SKIP_CONDITIONS))
	)
	//
	return Transform[W]{LOWER_SWITCH, precondition, transformer}
}

// ThreadTimestamps threads a per-memory timestamp through every function which
// declares a read-write memory effect: each such function gains a stamp-in
// input and stamp-out output per accessed read-write memory, calls forward
// them, and every memory access carries a distinct timestamp in its Stamp
// operand (the k-th access executed carries stamp-in + k).  Constraint
// generation consumes these operands, as does generated Go code (gogen), which
// stamps each accessed row with them; the interpreter ignores them (its
// run-time memory maintains its own clock).  This is applied for (fast mode)
// execution as well as tracing so that both agree on the layout of a stack
// frame.  Applied after vectorisation — so a vector is genuinely one trace row
// and the canonical stamp register is written at most once per executed path
// through it — and before register splitting.
func ThreadTimestamps[W word.Word[W]]() Transform[W] {
	var (
		transformer  = transform.ThreadTimestamps[W]
		precondition = before(SPLIT_REGISTERS)
	)
	//
	return Transform[W]{THREAD_TIMESTAMPS, precondition, transformer}
}

// Vectorize merges as many bytecodes as possible into each (vector / trace-line)
// bytecode, subject to register-conflict (data hazard) constraints.
func Vectorize[W word.Word[W]]() Transform[W] {
	var (
		transformer = transform.Vectorize[W]
	)
	//
	return Transform[W]{VECTORIZE, noPrecondition, transformer}
}

// FlattenLookupAccess adjusts the program (where necessary) to enforce an
// invariant that call (or memory access) arguments, and cast targets, refer to
// registers on the current vector.  To do this the transform introduces
// temporary registers (as required) to hold them.  For example:
//
// > x = f(x)
// > y = f(x); x = x + 1
//
// Here, in "y = f(x)", the variable x refers its value on the previous row.
// Thus, the above is rewritten like so:
//
// > tmp = x; x = f(tmp)
// > tmp = x; y = f(tmp); x = x + 1
//
// The reason for enforcing this invariant is to prevent shifts from apperaring
// in lookup constraints (i.e. because lookup constraints do not support them).
//
// NOTE: this transform must run after allocate registers as the latter can
// otherwise break the above invariant.
func FlattenLookupAccess[W word.Word[W]]() Transform[W] {
	var (
		transformer  = transform.FlattenLookupAccess[W]
		precondition = after(SPLIT_REGISTERS, ALLOCATE_REGISTERS)
	)
	//
	return Transform[W]{FLATTERN_LOOKUP_ACCESSES, precondition, transformer}
}

// FactorSkipConditions rewrites equality SkipIf bytecodes (EQ/NEQ) so that the
// branch condition is materialised once into a fresh 1-bit register, rather
// than being replicated across each guarded write of the branch.
//
// NOTE: This transform must run after vectorisation and before register
// splitting.
func FactorSkipConditions[W word.Word[W]]() Transform[W] {
	var (
		transformer  = transform.FactorSkipConditions[W]
		precondition = and(after(VECTORIZE), before(SPLIT_REGISTERS))
	)
	//
	return Transform[W]{FACTOR_SKIP_CONDITIONS, precondition, transformer}
}

// FactorLimbEqualities rewrites equality SkipIf bytecodes (EQ/NEQ) comparing
// two multi-limb register vectors, materialising each limb inequality into its
// own fresh 1-bit register and testing the resulting bit vector against zero
// instead.  This bounds the degree of the comparison independently of the limb
// count (the bits being sign-definite, unlike the original limb differences).
//
// NOTE: This transform must run after register splitting and before range
// constraints are added.
func FactorLimbEqualities[W word.Word[W]]() Transform[W] {
	var (
		transformer  = transform.FactorLimbEqualities[W]
		precondition = and(after(SPLIT_REGISTERS), before(ADD_RANGE_CHECKS))
	)
	//
	return Transform[W]{FACTOR_LIMB_EQUALITIES, precondition, transformer}
}

// InlineFunctions returns an equivalent bytecode program in which every call to
// one of the named functions has been inlined at its call site, and the named
// function modules removed (module identifiers within Call / ReadWrite
// bytecodes are remapped accordingly).  Each call site is replaced by the
// callee's body operating on caller registers: inputs / outputs are aliased
// directly to the call's argument / return registers where provably equivalent;
// otherwise (e.g. for temporaries, or aliasing call sites such as "x = f(x)")
// fresh caller-local shadow registers are allocated, along with argument /
// return copies which preserve the dynamic width checks of a true call.
//
// NOTE: This transform must be applied before vectorisation, since it splits
// the vector enclosing a call at the call site.
func InlineFunctions[W word.Word[W]]() Transform[W] {
	var (
		transformer  = transform.InlineFunctions[W]
		precondition = before(VECTORIZE)
	)
	//
	return Transform[W]{INLINE_FUNCTIONS, precondition, transformer}
}

// SplitRegisters all modules to meet a given bandwidth and maximum register width.
// This will split all registers wider than the maximum permitted width into two
// or more "limbs" (i.e. subregisters which do not exceeded the permitted
// width). For example, consider a register "r" of width u32. Subdividing this
// register into registers of at most 8bits will result in four limbs: r'0, r'1,
// r'2 and r'3 where (by convention) r'0 is the least significant.
func SplitRegisters[W word.Word[W]](field field.Config) Transform[W] {
	var (
		transformer = func(p Program[W]) Program[W] {
			return transform.SplitRegisters[W](field, p)
		}
	)
	//
	return Transform[W]{SPLIT_REGISTERS, noPrecondition, transformer}
}

// AddRangeChecks adds the static range tables against which the registers of
// the program are range-proved: one precomputed table of all valid values for
// each register width which is small enough.  The lookups into these tables
// (and the range proofs of wider registers) are added when generating
// constraints.
func AddRangeChecks[W word.Word[W]]() Transform[W] {
	var (
		transformer = transform.AddRangeChecks[W]
	)
	//
	return Transform[W]{ADD_RANGE_CHECKS, noPrecondition, transformer}
}

// ReduceRangeChecks attempts to (safely) reduce the number of registers which
// require explicit range checks.  The reason for doing this is to reduce the
// number range check checks required at the constraints level, leading to
// improved performance.  This is a safety-critical step from an overall
// perspective, since it could lead to an under-constrained system.  The
// existing register bitwidth validation attempts to mitigate the risk here by
// (independently) triggering failures when a register has its range check
// eliminated incorrectly.
func ReduceRangeChecks[W word.Word[W]]() Transform[W] {
	var (
		transformer  = transform.ReduceRangeChecks[W]
		precondition = and(before(ADD_RANGE_CHECKS), after(ALLOCATE_REGISTERS))
	)
	//
	return Transform[W]{REDUCE_RANGE_CHECKS, precondition, transformer}
}

// AllocateRegisters attempts to reduce the number of registers allocated for
// each function by coalescing them where possible.  This transform should
// always run after register splitting in order to be most effective.  Also, the
// transform must (currently) run after lookup flattening because, otherwise, it
// can break the invariant enforced that call (or memory access) arguments refer
// to registers on the current row.
func AllocateRegisters[W word.Word[W]]() Transform[W] {
	var (
		transformer  = transform.AllocateRegisters[W]
		precondition = and(after(SPLIT_REGISTERS), before(FLATTERN_LOOKUP_ACCESSES))
	)
	//
	return Transform[W]{ALLOCATE_REGISTERS, precondition, transformer}
}

func after(deps ...string) func(string, string, int, int, map[string]bool) {
	return func(pipeline, name string, _ int, _ int, seen map[string]bool) {
		for _, dep := range deps {
			if _, ok := seen[dep]; !ok {
				panic(
					fmt.Sprintf("transformation \"%s\" must run after \"%s\" in pipeline \"%s\"", name, dep, pipeline))
			}
		}
	}
}

func before(deps ...string) func(string, string, int, int, map[string]bool) {
	return func(pipeline, name string, _ int, _ int, seen map[string]bool) {
		for _, dep := range deps {
			if _, ok := seen[dep]; ok {
				panic(
					fmt.Sprintf("transformation \"%s\" must run before \"%s\" in pipeline \"%s\"", name, dep, pipeline))
			}
		}
	}
}

func and(conds ...func(string, string, int, int, map[string]bool)) func(string, string, int, int, map[string]bool) {
	return func(pipeline, name string, i int, n int, seen map[string]bool) {
		for _, c := range conds {
			c(pipeline, name, i, n, seen)
		}
	}
}

func noPrecondition(_, _ string, _, _ int, _ map[string]bool) {
	// do nothing
}

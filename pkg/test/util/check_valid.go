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
package util

import (
	"errors"
	"fmt"
	"math/big"
	"sort"
	"strings"
	"testing"

	"github.com/LFDT-Lineth/zkc/pkg/ir"
	"github.com/LFDT-Lineth/zkc/pkg/schema/constraint"
	"github.com/LFDT-Lineth/zkc/pkg/trace"
	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/array"
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/bit"
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/hash"
	"github.com/LFDT-Lineth/zkc/pkg/util/field"
	"github.com/LFDT-Lineth/zkc/pkg/util/field/gf251"
	"github.com/LFDT-Lineth/zkc/pkg/util/field/gf8209"
	"github.com/LFDT-Lineth/zkc/pkg/util/field/goldilocks"
	"github.com/LFDT-Lineth/zkc/pkg/util/field/koalabear"
	"github.com/LFDT-Lineth/zkc/pkg/util/field/mamabear"
	"github.com/LFDT-Lineth/zkc/pkg/util/field/mamabear2"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/compiler/codegen"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/constraints"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm"
)

var (
	// GOGEN_MANAGER is the default gogen executor used for all tests.
	GOGEN_MANAGER = vm.NewGoGenManager()
	// MIN_SAMPLE_SIZE determines the least number of test cases for which
	// sampling is permitted.  Essentially, if sampling is enabled by there are
	// less than 10 test vectors, then it automatically causes a test failure.
	MIN_SAMPLE_SIZE = 10
	// DEFAULT_PADDING sets the default strategy to use
	DEFAULT_PADDING = util.NewPair("next-power-of-two-padding", ir.NextPowerOfTwoPadding)
	// ALL_FIELDS defines the set of all known fields for testing
	ALL_FIELDS = []field.Config{field.BLS12_377,
		field.GOLDILOCKS_32,
		field.MAMABEAR_32,
		field.MAMABEAR2_32,
		field.KOALABEAR_24,
		field.KOALABEAR_16,
		field.GF_8209,
		field.GF_251}
	// DEFAULT_FIELDS set default fields for testing
	DEFAULT_FIELDS = []field.Config{
		field.GOLDILOCKS_32,
		field.MAMABEAR_32,
		field.KOALABEAR_16,
		field.KOALABEAR_24,
		field.GF_8209}
	// DEFAULT_CONFIG sets a default testing configuration
	DEFAULT_CONFIG = TestConfig{
		fields:            DEFAULT_FIELDS,
		constraints:       true,
		gogen:             util.Some(GOGEN_MANAGER),
		verbose:           false,
		sampling:          util.None[float64](),
		maxStaticHeights:  []uint{codegen.DEFAULT_MAX_STATIC_HEIGHT},
		paddingStrategies: []util.Pair[string, ir.PaddingStrategy]{DEFAULT_PADDING},
	}
)

// CheckValid checks that a given source file compiles without any errors.
// nolint
func CheckValid(t *testing.T, zkcfile string, config TestConfig) {
	// Run in parallel with the other files under test.  Test generation
	// compiles the program (once per field / height) and builds the gogen
	// binary, none of which is parallelised internally.  Without this, that
	// work is serialised across every file in the suite.
	t.Parallel()
	// Check for each field requested
	for _, test := range config.GenerateTests(t, zkcfile) {
		t.Run(fmt.Sprintf("%s", test.Handle()), func(t *testing.T) {
			t.Parallel()
			//
			checkValidInternal(t, test)
		})
	}
}

func checkValidInternal(t *testing.T, test TestCase) {
	if err := validateTraceOverrideSharding(test); err != nil {
		t.Fatal(err)
	}

	var p = test.program
	// Check that serialization preserves the kind of every module.
	if test.marshal {
		p = marshallUnmarshallMachine(p, test.build.GetField())

		before, after := test.program.Modules(), p.Modules()
		if len(after) != len(before) {
			t.Fatalf("module count after binary round trip: got %d, want %d", len(after), len(before))
		}

		for i, mod := range before {
			got, want := moduleKind(t, after[i]), moduleKind(t, mod)
			if got != want {
				t.Fatalf("module %s kind after binary round trip: got %T%+v, want %T%+v", mod.Name(), got, got, want, want)
			}
		}
	}
	// Run (fast mode) execution test
	if test.fastMode && len(test.vector.overrides) == 0 {
		var (
			execConfig = vm.DEFAULT_EXECUTION_CONFIG
		)
		runExecutionTests(t, p, test.vector, execConfig)
		// Run gogen (if requested)
		if gogen := test.gogen; gogen.HasValue() {
			runExecutionTests(t, p, test.vector, execConfig.WithGoGen(gogen))
		}
	}
	// Run constraint check (if requested)
	if test.constraints {
		var (
			field = test.build.GetField()
			// Sequential tracing
			traceConfig = vm.DEFAULT_TRACE_CONFIG.WithPadding(test.padding.Right)
		)
		// Apply sharding (if applicable)
		if test.sharding.HasValue() {
			traceConfig = traceConfig.WithSharding(test.sharding.Unwrap())
		}
		// Run the test (without gogen)
		runConstraintTest(t, p, test.vector, field, traceConfig)
		// Run GoGen constraint test (if requested)
		if gogen := test.gogen; gogen.HasValue() {
			// Rerun test (with gogen)
			runConstraintTest(t, p, test.vector, field, traceConfig.WithGoGen(gogen))
		}
	}
}

func validateTraceOverrideSharding(test TestCase) error {
	if len(test.vector.overrides) > 0 && test.sharding.HasValue() {
		// TODO: Support shard-aware trace override locations.
		return fmt.Errorf("trace overrides cannot be used with sharding")
	}

	return nil
}

func moduleKind(t *testing.T, mod vm.Module[vm.Uint]) any {
	switch m := mod.(type) {
	case *vm.Function[vm.Uint]:
		return m.Kind()
	case *vm.Memory[vm.Uint]:
		return m.Kind()
	default:
		t.Helper()
		t.Fatalf("unknown module type %T", mod)

		return nil
	}
}

func runExecutionTests(t *testing.T, p vm.Program[vm.Uint], test TestVector, cfg vm.ExecutionConfig) {
	// Dispatch based on field config
	switch p.Field() {
	case field.GF_251:
		runExecutionTest[gf251.Element, vm.Uint32](t, p, test, cfg)
	case field.GF_8209:
		runExecutionTest[gf8209.Element, vm.Uint32](t, p, test, cfg)
	case field.KOALABEAR_16, field.KOALABEAR_24:
		runExecutionTest[koalabear.Element, vm.Uint32](t, p, test, cfg)
	case field.GOLDILOCKS_32:
		runExecutionTest[goldilocks.Element, vm.Uint64](t, p, test, cfg)
	case field.MAMABEAR_32:
		runExecutionTest[mamabear.Element, vm.Uint64](t, p, test, cfg)
	case field.MAMABEAR2_32:
		runExecutionTest[mamabear2.Element, vm.Uint64](t, p, test, cfg)
	case field.BLS12_377:
		//testConstraintsWithField[bls12_377.Element](t, p, test, paddingStrategy)
		panic("BLS12_377 not currently supported for execution")
	default:
		panic(fmt.Sprintf("unknown field configuration: %s", p.Field().Name))
	}
}

func runExecutionTest[F field.Element[F], W vm.Word[W]](t *testing.T, p vm.Program[vm.Uint], test TestVector,
	cfg vm.ExecutionConfig) {
	//
	var (
		// decode inputs / outputs
		inputs, _ = vm.FilterInputs(p, test.data)
		// construct binary file
		binf = constraints.NewBinaryFile[F, W](p)
		// Execute the test
		actuals, errs = binf.Execute(inputs, cfg)
		// Record whether test accepted or not.
		accepted = len(errs) == 0
	)
	// Fail automatically on any internal error arising during execution
	failIfNot[*vm.Failure](t, errs...)
	// Check what happened
	if accepted && test.expected {
		// Check outputs line up
		checkMatchingOutputs(t, p, actuals, test)
	}
	// Process what happened versus what was supposed to happen.
	if !accepted && test.expected {
		t.Errorf("test rejected incorrectly (%s:%d): %s", test.filename, test.line, errs)
	} else if accepted && !test.expected {
		//printTrace(tr)
		t.Errorf("test accepted incorrectly (%s:%d)", test.filename, test.line)
	}
}

func runConstraintTest(t *testing.T, p vm.Program[vm.Uint], test TestVector, f field.Config, traceCfg vm.TraceConfig) {
	// Dispatch based on field config
	switch f {
	case field.GF_251:
		testConstraintsWithField[gf251.Element, vm.Uint32](t, p, test, traceCfg)
	case field.GF_8209:
		testConstraintsWithField[gf8209.Element, vm.Uint32](t, p, test, traceCfg)
	case field.KOALABEAR_16, field.KOALABEAR_24:
		testConstraintsWithField[koalabear.Element, vm.Uint32](t, p, test, traceCfg)
	case field.GOLDILOCKS_32:
		testConstraintsWithField[goldilocks.Element, vm.Uint64](t, p, test, traceCfg)
	case field.MAMABEAR_32:
		testConstraintsWithField[mamabear.Element, vm.Uint64](t, p, test, traceCfg)
	case field.MAMABEAR2_32:
		testConstraintsWithField[mamabear2.Element, vm.Uint64](t, p, test, traceCfg)
	case field.BLS12_377:
		//testConstraintsWithField[bls12_377.Element](t, p, test, paddingStrategy)
		panic("BLS12_377 not currently supported for tracing")
	default:
		panic(fmt.Sprintf("unknown field configuration: %s", f.Name))
	}
}

func testConstraintsWithField[F field.Element[F], W vm.Word[W]](t *testing.T, p vm.Program[vm.Uint], test TestVector,
	traceCfg vm.TraceConfig) {
	//
	var (
		// construct binary file
		binf = constraints.NewBinaryFile[F, W](p)
		// decode inputs / outputs
		inputs, _ = vm.FilterInputs(p, test.data)
		// generate trace
		traceOutputs, tr, traceErrors = binf.TraceWithRawShardTransform(inputs, traceCfg,
			func(raw trace.Shard[F]) (trace.Shard[F], error) {
				return applyTraceOverrides(raw, test.overrides)
			})
	)
	// Check whether a trace was actually generated.
	if tr.IsEmpty() {
		failNow(t, traceErrors...)
	}
	// Check constraints
	failures, checkErrors := binf.Check(traceCfg, tr.Unwrap())
	// Fail automatically on any internal error arising during tracing
	failIfNot[*vm.Failure](t, traceErrors...)
	failIfNot[*vm.Failure](t, checkErrors...)
	// Fail automatically on any internal arising during constraint checking
	failIf[*constraint.InternalFailure[F]](t, failures...)
	// Determine whether trace accepted or not.
	traceAccepted := len(checkErrors) == 0 && len(traceErrors) == 0
	constraintsAccepted := len(failures) == 0
	// Process what happened versus what was supposed to happen.
	if test.expected && (!constraintsAccepted || !traceAccepted) {
		t.Errorf("Trace rejected incorrectly (%s:%d): %v %v %v", test.filename,
			test.line, failures, traceErrors, checkErrors)
	} else if !test.expected && len(test.overrides) > 0 {
		if !traceAccepted {
			t.Errorf("Corrupted trace expect a valid trace (%s:%d): %v %v %v", test.filename,
				test.line, failures, traceErrors, checkErrors)
		} else if constraintsAccepted {
			t.Errorf("Corrupted trace expect constraints to fail (%s:%d): %v %v",
				test.filename, test.line, traceErrors, checkErrors)
		}
	} else if !test.expected && (traceAccepted || constraintsAccepted) {
		t.Errorf("Trace accepted incorrectly (%s:%d)", test.filename, test.line)
	} else if test.expected {
		// Check matching outputs
		checkMatchingOutputs(t, p, traceOutputs, test)
	}
	// Run trace inputs check
	if len(traceErrors) == 0 {
		t.Run("trace-inputs", func(t *testing.T) {
			runTraceInputsTest(t, test, traceCfg, binf, inputs, tr.Unwrap())
		})
	}
	// Run checks on the shape of the trace
	if len(traceErrors) == 0 {
		t.Run("trace-shape", func(t *testing.T) {
			runTraceShapeTests(t, binf, test, traceCfg.PaddingStrategy(), tr.Unwrap())
		})
	}
}

func runTraceInputsTest[F field.Element[F], W vm.Word[W]](t *testing.T, test TestVector, traceCfg vm.TraceConfig,
	binf *constraints.BinaryFile[F, W], inputs map[string]bit.Array, tr trace.LazyTrace[F]) {
	var (
		tracedInputs, err = binf.TraceInputs(inputs, traceCfg)
		// Get first shard, since ROMs are replicated across all shards.
		maybeShard, errs = tr.Get(0)
	)
	// Handle errors
	if err != nil {
		t.Error(err)
		return
	} else if len(errs) != 0 {
		t.Error(errors.Join(errs...))
		return
	}
	// Restrict shard to ensure fair comparison of just those modules in the
	// original inputs map.
	var (
		filteredShard = constraints.FilterOnInputs(inputs, maybeShard.Unwrap())
	)
	// Finally, run the equality check
	checkShardsMatch(t, test, binf.TracingProgram(), tracedInputs, filteredShard)
}

func applyTraceOverrides[F field.Element[F]](
	shard trace.Shard[F],
	overrides []traceOverride,
) (trace.Shard[F], error) {
	if len(overrides) == 0 {
		return shard, nil
	}

	modules := shard.Modules().Collect()

	var element F

	modulus := element.Modulus()

	for _, ov := range overrides {
		var val big.Int
		if _, ok := val.SetString(ov.Value, 0); !ok {
			return shard, fmt.Errorf("invalid numeric literal %q in corrupt", ov.Value)
		}

		if val.Sign() < 0 {
			return shard, fmt.Errorf("corrupt value must be non-negative, got %q", ov.Value)
		}

		corrupted := false

		for mid := range modules {
			mod := modules[mid]
			if mod.Name() != ov.Module {
				continue
			}

			desc := mod.Descriptor()

			var targetCids []uint
			if cid, ok := desc.ColumnOf(ov.Column); ok {
				targetCids = []uint{cid}
			} else {
				for limb := uint(0); ; limb++ {
					cid, ok := desc.ColumnOf(fmt.Sprintf("%s'%d", ov.Column, limb))
					if !ok {
						break
					}

					targetCids = append(targetCids, cid)
				}

				if len(targetCids) == 0 {
					var names []string
					for _, c := range desc.Columns {
						names = append(names, fmt.Sprintf("%s(bw=%v)", c.Name, c.Bitwidth))
					}

					return shard, fmt.Errorf("module %q has columns [%s], none matching %q",
						ov.Module, strings.Join(names, ", "), ov.Column)
				}
			}

			columns := make([]array.Array[F], mod.Width())
			for c := range columns {
				columns[c] = mod.Column(uint(c))
			}

			remaining := new(big.Int).Set(&val)

			for idx, cid := range targetCids {
				oldCol := mod.Column(cid)
				if oldCol == nil {
					return shard, fmt.Errorf("column %q in module %q has no data",
						desc.Columns[cid].Name, ov.Module)
				}

				if ov.Row >= oldCol.Len() {
					return shard, fmt.Errorf("row %d out of bounds for %s.%s (height %d)",
						ov.Row, ov.Module, desc.Columns[cid].Name, oldCol.Len())
				}

				bw := oldCol.BitWidth()

				var limbVal big.Int

				if idx < len(targetCids)-1 {
					mask := new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), bw), big.NewInt(1))
					limbVal.And(remaining, mask)
					remaining.Rsh(remaining, bw)
				} else {
					limbVal.Set(remaining)
				}

				if limbVal.Cmp(modulus) >= 0 {
					return shard, fmt.Errorf("corrupt value %q produces limb %s for %s.%s, which is not representable in the field",
						ov.Value, &limbVal, ov.Module, desc.Columns[cid].Name)
				}

				values := make([]F, oldCol.Len())
				for r := uint(0); r < oldCol.Len(); r++ {
					values[r] = oldCol.Get(r)
				}

				values[ov.Row] = field.BigInt[F](limbVal)

				newBw := max(bw, uint(limbVal.BitLen()))
				columns[cid] = array.NewStaticArray[F](newBw, values...)
			}

			modules[mid] = trace.NewModule(desc, columns...)
			corrupted = true
		}

		if !corrupted {
			return shard, fmt.Errorf("could not find column %q (or %s'0...) in module %q",
				ov.Column, ov.Column, ov.Module)
		}
	}

	return trace.NewShard(modules), nil
}

// runTraceShapeTests checks properties of the generated trace which the
// constraints do not: that no function call is duplicated, and that every
// module is padded as the padding strategy requires.
func runTraceShapeTests[F field.Element[F], W vm.Word[W]](t *testing.T, binf *constraints.BinaryFile[F, W],
	test TestVector, padding ir.PaddingStrategy, tr trace.LazyTrace[F]) {
	//
	var (
		tp     = binf.TracingProgram()
		schema = binf.AirConstraints()
	)
	//
	errs := tr.Apply(func(_ uint, shard trace.Shard[F]) {
		for i, m := range tp.Modules() {
			if f, ok := m.(*vm.Function[W]); ok && f.IsCacheable() {
				runFunctionDedupTest(t, f, test, shard.Module(uint(i)))
			}
		}
		// NOTE: this includes modules which have no counterpart in the
		// program (e.g. recursive range modules).
		for i := range shard.Width() {
			if mod := shard.Module(i); !schema.Module(i).IsStatic() && !isPaddedHeight(mod.Height(), padding) {
				t.Errorf("Trace has incorrectly padded module (%s:%d:%s has %d rows)", test.filename, test.line,
					mod.Name(), mod.Height())
			}
		}
	})
	//
	if len(errs) != 0 {
		t.Errorf("Internal failure (%s:%d) %v", test.filename, test.line, errors.Join(errs...))
	}
}

// isPaddedHeight checks whether a module of the given height could have arisen
// from applying the given padding strategy.  That is, whether the strategy
// pads a module of some height (at most the given one) to exactly this height.
func isPaddedHeight(height uint, padding ir.PaddingStrategy) bool {
	// Find the least height which is padded to at least the given one.  This
	// is sound because padding strategies are monotonic.
	h := sort.Search(int(height)+1, func(h int) bool {
		return padding(uint(h), 1) >= height
	})
	//
	return h <= int(height) && padding(uint(h), 1) == height
}

// For a given function, check that every frame is for a unique set of
// arguments.
func runFunctionDedupTest[F field.Element[F], W vm.Word[W]](t *testing.T, fn *vm.Function[W], test TestVector,
	tr trace.Module[F]) {
	//
	var (
		instances = hash.NewSet[hash.Array[F]](128)
		// Lookup column for return line
		retLine, retOk = tr.Descriptor().ColumnOf("$ret")
	)
	//
	if !retOk {
		t.Errorf("Trace for function missing return line (%s:%d:%s)", test.filename, test.line, fn.Name())
		t.FailNow()
	}
	// Iterate all rows of the function
	for row := range tr.Height() {
		// Determine whether or not this is a characterising row.
		instance := determineFunctionInstance(row, retLine, fn, tr)
		// Add instance, checking whether it was already contained (or not).
		if instance != nil && instances.Insert(hash.NewArray(instance)) {
			// Yes, found a duplicate instance
			t.Errorf("Trace has duplicate function call (%s:%d:%s)", test.filename, test.line, fn.Name())
		}
	}
}

// Check outputs generated during the given execution match exactly those in the
// given test vector.
func checkMatchingOutputs(t *testing.T, p vm.Program[vm.Uint], actuals map[string]bit.Array, test TestVector) {
	// Sanity check correct outputs produced
	for iter := p.Outputs(); iter.HasNext(); {
		var output = iter.Next()
		// Check output
		if actual, ok := actuals[output.Name()]; !ok {
			t.Errorf("test (%s:%d) did not produce output (\"%s\")",
				test.filename, test.line, output.Name())
		} else if expected, ok := test.data[output.Name()]; !ok {
			t.Errorf("test (%s:%d) vector is missing output (\"%s\")",
				test.filename, test.line, output.Name())
		} else if !expected.Equals(actual) {
			t.Errorf("test (%s:%d) has incorrect output (expected 0x%s, actual 0x%s)",
				test.filename, test.line, expected.String(), actual.String())
		}
	}
	// Sanity check enough outputs produced
	if uint(len(actuals)) != p.Outputs().Count() {
		t.Errorf("test (%s:%d) has incorrect output (expected %d outputs, got %d)",
			test.filename, test.line, p.Outputs().Count(), len(actuals))
	}
}

// Check that two shards for the same program are identical.
func checkShardsMatch[F field.Element[F], W vm.Word[W]](t *testing.T, test TestVector, p vm.Program[W],
	lhs, rhs trace.Shard[F]) {
	for i, m := range p.Modules() {
		var mid = uint(i)
		checkModulesMatch(t, test, m, lhs.Module(mid), rhs.Module(mid))
	}
}

// Check that the relevant portions of the preflight module trace match those of the full trace exactly.
func checkModulesMatch[F field.Element[F], W vm.Word[W]](t *testing.T, test TestVector, m vm.Module[W],
	lhs, rhs trace.Module[F]) {
	// Sanity check heights
	if lhs.Height() != rhs.Height() {
		t.Errorf("test (%s:%d) mismatched height for module %s (was %d, expected %d)", test.filename, test.line,
			m.Name(), lhs.Height(), rhs.Height())
	} else if lhs.Width() != rhs.Width() {
		t.Errorf("test (%s:%d) mismatched width for module %s (was %d, expected %d)", test.filename, test.line,
			m.Name(), lhs.Width(), rhs.Width())
	} else if lhs.IsEmpty() || rhs.IsEmpty() {
		// Sanity check that both modules are empty, and hence, can be ignored.
		if lhs.IsEmpty() != rhs.IsEmpty() {
			t.Errorf("test (%s:%d) mismatched module emptiness %s", test.filename, test.line, m.Name())
		}
	} else {
		for i := range lhs.Width() {
			var (
				lhsColName = lhs.Descriptor().Columns[i].Name
				rhsColName = rhs.Descriptor().Columns[i].Name
			)
			//
			if lhsColName != rhsColName {
				t.Errorf("test (%s:%d) mismatched column %d for module %s (was %s, expected %s)", test.filename, test.line, i,
					m.Name(), lhsColName, rhsColName)
			} else {
				checkColumnsMatch(t, test, m, lhsColName, lhs.Column(i), rhs.Column(i))
			}
		}
	}
}

func checkColumnsMatch[F field.Element[F], W vm.Word[W]](t *testing.T, test TestVector, m vm.Module[W], column string,
	lhs, rhs array.Array[F]) {
	//
	if lhs != nil && rhs != nil {
		for i := range lhs.Len() {
			var (
				pth = lhs.Get(i)
				tth = rhs.Get(i)
			)
			//
			if pth.Cmp(tth) != 0 {
				t.Errorf("test (%s:%d) mismatched value for column %s in module %s (was 0x%s, expected 0x%s)",
					test.filename, test.line, column, m.Name(), pth.Text(16), tth.Text(16))
			}
		}
	} else if lhs != nil || rhs != nil {
		t.Errorf("test (%s:%d) mismatched assignment for column %s in module %s",
			test.filename, test.line, column, m.Name())
	}
}

// Determine the instance (i.e. input arguments) for this row.  For a padding
// row, this returns nil.  For a one-line function, it returns set of input
// arguments.  For a multi-line function, on the last row it returns the set of
// input arguments; otherwise it returns nil.   Put differently, it returns the
// set of inputs only when the return line is high.
func determineFunctionInstance[F field.Element[F], W vm.Word[W]](row, retLine uint, fn *vm.Function[W],
	tr trace.Module[F]) []F {
	// Check if return line is low
	if tr.Column(retLine).Get(row).Cmp64(0) == 0 {
		// yes, so this row does not characterise an instance of the function.
		return nil
	}
	// Allocate space for row
	var buffer = make([]F, fn.NumInputs())
	//
	for i := range fn.NumInputs() {
		buffer[i] = tr.Column(i).Get(row)
	}
	//
	return buffer
}

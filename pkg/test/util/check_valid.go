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
	"sort"
	"testing"

	"github.com/LFDT-Lineth/zkc/pkg/ir"
	"github.com/LFDT-Lineth/zkc/pkg/schema/constraint"
	"github.com/LFDT-Lineth/zkc/pkg/trace"
	trace_json "github.com/LFDT-Lineth/zkc/pkg/trace/json"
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
	if test.fastMode {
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
		runConstraintTest(t, p, test.vector, test.preflight, field, traceConfig)
		// Run GoGen constraint test (if requested)
		if gogen := test.gogen; gogen.HasValue() {
			// Rerun test (with gogen)
			runConstraintTest(t, p, test.vector, test.preflight, field, traceConfig.WithGoGen(gogen))
		}
	}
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

func runConstraintTest(t *testing.T, p vm.Program[vm.Uint], test TestVector, preflight bool, f field.Config,
	traceCfg vm.TraceConfig) {
	// Dispatch based on field config
	switch f {
	case field.GF_251:
		testConstraintsWithField[gf251.Element, vm.Uint32](t, p, test, preflight, traceCfg)
	case field.GF_8209:
		testConstraintsWithField[gf8209.Element, vm.Uint32](t, p, test, preflight, traceCfg)
	case field.KOALABEAR_16, field.KOALABEAR_24:
		testConstraintsWithField[koalabear.Element, vm.Uint32](t, p, test, preflight, traceCfg)
	case field.GOLDILOCKS_32:
		testConstraintsWithField[goldilocks.Element, vm.Uint64](t, p, test, preflight, traceCfg)
	case field.MAMABEAR_32:
		testConstraintsWithField[mamabear.Element, vm.Uint64](t, p, test, preflight, traceCfg)
	case field.MAMABEAR2_32:
		testConstraintsWithField[mamabear2.Element, vm.Uint64](t, p, test, preflight, traceCfg)
	case field.BLS12_377:
		//testConstraintsWithField[bls12_377.Element](t, p, test, paddingStrategy)
		panic("BLS12_377 not currently supported for tracing")
	default:
		panic(fmt.Sprintf("unknown field configuration: %s", f.Name))
	}
}

func testConstraintsWithField[F field.Element[F], W vm.Word[W]](t *testing.T, p vm.Program[vm.Uint], test TestVector,
	preflight bool, traceCfg vm.TraceConfig) {
	//
	var (
		// construct binary file
		binf = constraints.NewBinaryFile[F, W](p)
		// decode inputs / outputs
		inputs, _    = vm.FilterInputs(p, test.data)
		traceOutputs map[string]bit.Array
		tr           trace.LazyTrace[F]
		traceErrors  []error
	)
	if test.expandedTrace != "" {
		var err error

		tr, err = loadExpandedTrace(test, binf)
		if err != nil {
			t.Fatal(err)
		}
	} else {
		var maybeTrace util.Option[trace.LazyTrace[F]]

		traceOutputs, maybeTrace, traceErrors = binf.Trace(inputs, traceCfg)
		if maybeTrace.IsEmpty() {
			failNow(t, traceErrors...)
		}

		tr = maybeTrace.Unwrap()
	}
	// Check whether a trace was actually generated.
	if tr.Len() == 0 {
		failNow(t, traceErrors...)
	}
	// Check constraints
	failures, checkErrors := binf.Check(traceCfg, tr)
	// Fail automatically on any internal error arising during tracing
	failIfNot[*vm.Failure](t, traceErrors...)
	failIfNot[*vm.Failure](t, checkErrors...)
	// Fail automatically on any internal arising during constraint checking
	failIf[*constraint.InternalFailure[F]](t, failures...)
	// Determine whether trace accepted or not.
	traceAccepted := len(checkErrors) == 0 && len(traceErrors) == 0
	constraintsAccepted := len(failures) == 0
	// Process what happened versus what was supposed to happen.
	// A test with an expanded trace does not validate inputs and outputs,
	// and a rejects test with an expanded trace expects the trace to be valid
	if test.expected && (!constraintsAccepted || !traceAccepted) {
		t.Errorf("Trace rejected incorrectly (%s:%d): %v %v %v", test.filename,
			test.line, failures, traceErrors, checkErrors)
	} else if !test.expected && test.expandedTrace != "" {
		if !traceAccepted {
			t.Errorf("Expanded trace expect a valid trace (%s:%d): %v %v %v", test.filename,
				test.line, failures, traceErrors, checkErrors)
		} else if constraintsAccepted {
			t.Errorf("Expanded trace expect constraints to fail (%s:%d): %v %v",
				test.filename, test.line, traceErrors, checkErrors)
		}
	} else if !test.expected && (traceAccepted || constraintsAccepted) {
		t.Errorf("Trace accepted incorrectly (%s:%d)", test.filename, test.line)
	} else if test.expected && test.expandedTrace == "" {
		// Check matching outputs
		checkMatchingOutputs(t, p, traceOutputs, test)
	}
	// Run preflight check (if applicable)
	if preflight && test.expandedTrace == "" {
		t.Run("preflight", func(t *testing.T) {
			runPreFlightTest(t, test, binf, traceCfg, tr, inputs)
		})
	}
	// Run trace inputs check
	if len(traceErrors) == 0 && test.expandedTrace == "" {
		t.Run("trace-inputs", func(t *testing.T) {
			runTraceInputsTest(t, test, binf, traceCfg, tr, inputs)
		})
	}
	// Run checks on the shape of the trace
	if len(traceErrors) == 0 {
		t.Run("trace-shape", func(t *testing.T) {
			runTraceShapeTests(t, test, binf, traceCfg, tr)
		})
	}
}

func loadExpandedTrace[F field.Element[F], W vm.Word[W]](
	test TestVector, binf *constraints.BinaryFile[F, W],
) (trace.LazyTrace[F], error) {
	expanded, err := trace_json.FromBytes[F]([]byte(test.expandedTrace))
	if err != nil {
		return trace.LazyTrace[F]{}, fmt.Errorf("%s:%d: invalid expanded trace: %w", test.filename, test.line, err)
	} else if len(expanded) == 0 {
		return trace.LazyTrace[F]{}, fmt.Errorf("%s:%d: expanded trace is empty", test.filename, test.line)
	}

	aligned, errs := ir.NewTraceBuilder[F]().
		WithExpansion(false).
		WithValidation(false).
		Build(binf.AirConstraints(), expanded)
	if len(errs) != 0 {
		return trace.LazyTrace[F]{}, fmt.Errorf("%s:%d: invalid expanded trace: %w",
			test.filename, test.line, errors.Join(errs...))
	}

	futures := make([]trace.Future[F], len(aligned))
	for i, shard := range aligned {
		shard := shard
		futures[i] = func() (util.Option[trace.Shard[F]], []error) {
			return util.Some(shard), nil
		}
	}

	return trace.NewLazyTrace(futures...), nil
}

func runPreFlightTest[F field.Element[F], W vm.Word[W]](t *testing.T, test TestVector,
	binf *constraints.BinaryFile[F, W], traceCfg vm.TraceConfig, ltr trace.LazyTrace[F], inputs map[string]bit.Array) {
	//
	var (
		program                          = binf.RawProgram()
		out, optPreflight, errsPreFlight = binf.PreFlight(inputs, traceCfg)
		optTrace, errsTrace              = trace.Collect(ltr)
		errs                             = append(errsPreFlight, errsTrace...)
	)
	// Check successful run
	if len(errs) != 0 {
		failNow(t, errs...)
	} else if optPreflight.IsEmpty() {
		t.Errorf("Preflight missing data")
		return
	}
	//
	var (
		preflight, errsPreFlightC = trace.Collect(optPreflight.Unwrap())
		fullTrace                 = optTrace.Unwrap()
	)
	// Sanity check
	if len(errsPreFlightC) != 0 {
		failNow(t, errsPreFlightC...)
	}
	// Check matching outputs for preflight.
	checkMatchingOutputs(t, program, out, test)
	// Restrict shard to ensure fair comparison of just those modules in the
	// preflight trace.
	var filteredTrace = filterPreflightTrace(fullTrace)
	// Finally, run the equality check
	checkTracesMatch(t, test, binf.TracingProgram(), sortTrace(preflight.Unwrap()), sortTrace(filteredTrace))
}

// runTraceShapeTests checks properties of the generated trace which the
// constraints do not: that no function call is duplicated, and that every
// module is padded as the padding strategy requires.
func runTraceShapeTests[F field.Element[F], W vm.Word[W]](t *testing.T, test TestVector,
	binf *constraints.BinaryFile[F, W], traceCfg vm.TraceConfig, tr trace.LazyTrace[F]) {
	//
	var (
		tp      = binf.TracingProgram()
		schema  = binf.AirConstraints()
		padding = traceCfg.PaddingStrategy()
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

func runTraceInputsTest[F field.Element[F], W vm.Word[W]](t *testing.T, test TestVector,
	binf *constraints.BinaryFile[F, W], traceCfg vm.TraceConfig, tr trace.LazyTrace[F], inputs map[string]bit.Array) {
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
	checkShardsMatch(t, test, binf.TracingProgram(), 0, tracedInputs, filteredShard)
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

func checkTracesMatch[F field.Element[F], W vm.Word[W]](t *testing.T, test TestVector, p vm.Program[W],
	lhs, rhs trace.Trace[F]) {
	//
	if len(lhs) != len(rhs) {
		t.Errorf("test (%s:%d) mismatched number of shards in trace (was %d, expected %d)",
			test.filename, test.line, len(lhs), len(rhs))
	} else {
		for i := range len(lhs) {
			checkShardsMatch(t, test, p, uint(i), lhs[i], rhs[i])
		}
	}
}

// Check that two shards for the same program are identical.
func checkShardsMatch[F field.Element[F], W vm.Word[W]](t *testing.T, test TestVector, p vm.Program[W], sid uint,
	l, r trace.Shard[F]) {
	//
	for mid := range max(l.Width(), r.Width()) {
		var (
			mod      string
			lhs, rhs trace.Module[F]
		)
		// Initialise left-hand side
		if mid < l.Width() {
			lhs = l.Module(mid)
			mod = lhs.Name()
		}
		// Initialise right-hand side
		if mid < r.Width() {
			rhs = r.Module(mid)
			mod = rhs.Name()
		}
		// Sanity checks
		if lhs.Height() != rhs.Height() {
			t.Errorf("test (%s:%d) mismatched height for module \"%s\" in shard %d (was %d, expected %d)",
				test.filename, test.line, mod, sid, lhs.Height(), rhs.Height())
			//
			continue
		} else if lhs.IsEmpty() || rhs.IsEmpty() {
			// Empty modules
			if lhs.IsEmpty() != rhs.IsEmpty() {
				// Sanity check that both modules are empty, and hence, can be ignored.
				t.Errorf("test (%s:%d) mismatched module emptiness \"%s\" in sharsd %d",
					test.filename, test.line, mod, sid)
			}
			//
			continue
		} else if lhs.Width() != rhs.Width() {
			t.Errorf("test (%s:%d) mismatched width for module \"%s\" in shard %d (was %d, expected %d)",
				test.filename, test.line, mod, sid, lhs.Width(), rhs.Width())
			//
			continue
		}
		//
		if mid < p.Width() {
			mod = p.Module(uint16(mid)).Name()
			// Check name
			if lhs.Name() != mod {
				t.Errorf("test (%s:%d) misaligned module \"%s\" in shard %d (expected %s)",
					test.filename, test.line, lhs.Name(), sid, mod)
				//
				continue
			} else if rhs.Name() != mod {
				t.Errorf("test (%s:%d) misaligned module \"%s\" in shard %d (expected %s)",
					test.filename, test.line, rhs.Name(), sid, mod)
				//
				continue
			}
		} else if lhs.Name() != rhs.Name() {
			t.Errorf("test (%s:%d) misaligned modules \"%s\" and \"%s\" in shard %d",
				test.filename, test.line, lhs.Name(), rhs.Name(), sid)
			//
			continue
		}
		//
		checkModulesMatch(t, test, mod, sid, lhs, rhs)
	}
}

// Check that the relevant portions of the preflight module trace match those of the full trace exactly.
func checkModulesMatch[F field.Element[F]](t *testing.T, test TestVector, mod string,
	sid uint, lhs, rhs trace.Module[F]) {
	// Sanity check heights
	for i := range lhs.Width() {
		var (
			lhsColName = lhs.Descriptor().Columns[i].Name
			rhsColName = rhs.Descriptor().Columns[i].Name
		)
		//
		if lhsColName != rhsColName {
			t.Errorf("test (%s:%d) mismatched column %d for module %s in shard %d (was %s, expected %s)",
				test.filename, test.line, i, mod, sid, lhsColName, rhsColName)
		} else if !checkColumnsMatch(t, test, mod, lhsColName, lhs.Column(i), rhs.Column(i)) {
			return
		}
	}
}

func checkColumnsMatch[F field.Element[F]](t *testing.T, test TestVector, mod string, column string,
	lhs, rhs array.Array[F]) bool {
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
					test.filename, test.line, column, mod, pth.Text(16), tth.Text(16))
				// Early return
				return false
			}
		}
	} else if lhs != nil || rhs != nil {
		t.Errorf("test (%s:%d) mismatched assignment for column %s in module %s",
			test.filename, test.line, column, mod)
	}
	//
	return true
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

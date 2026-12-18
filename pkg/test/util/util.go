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
	"fmt"
	"maps"
	"slices"
	"testing"

	cmd_util "github.com/LFDT-Lineth/zkc/pkg/cmd/zkc"
	"github.com/LFDT-Lineth/zkc/pkg/trace"
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/array"
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/bit"
	"github.com/LFDT-Lineth/zkc/pkg/util/field"
	"github.com/LFDT-Lineth/zkc/pkg/util/field/bls12_377"
	"github.com/LFDT-Lineth/zkc/pkg/util/field/gf251"
	"github.com/LFDT-Lineth/zkc/pkg/util/field/gf8209"
	"github.com/LFDT-Lineth/zkc/pkg/util/field/goldilocks"
	"github.com/LFDT-Lineth/zkc/pkg/util/field/koalabear"
	"github.com/LFDT-Lineth/zkc/pkg/util/field/mamabear"
	"github.com/LFDT-Lineth/zkc/pkg/util/field/mamabear2"
	"github.com/LFDT-Lineth/zkc/pkg/util/source"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/compiler"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/compiler/ast"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/compiler/ast/decl"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/compiler/ast/symbol"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/compiler/codegen"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/constraints"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm"
)

// TestVector represents a line in a file
type TestVector struct {
	// name of enclosing file
	filename string
	// line in the file reprensented by this test
	line uint
	// indicates whether this test is expected to pass or fail.
	expected bool
	// raw data obtained from JSON
	data map[string]bit.Array
	// raw JSON of an already-expanded trace
	expandedTrace string
}

// CompileZkc compiles a single zkc source file under a given codegen
// configuration, potentially producing errors.  This includes the validation
// phase, the code generation phase and the AIR-level artifact validation
// (module reachability) performed by the zkc compile command.
func CompileZkc(config codegen.Config, srcfile source.File) []source.SyntaxError {
	program, srcmaps, errors := compiler.Compile(config.GetField(), config.GetMaxStaticHeight(), srcfile)
	if len(errors) == 0 {
		var vmProgram vm.Program[vm.Uint]
		//
		vmProgram, errors = ast.Compile(program, config)
		//
		if len(errors) == 0 {
			errors = checkZkcModuleReachability(program, srcmaps, vmProgram)
		}
	}
	//
	return errors
}

// checkZkcModuleReachability generates the AIR-level constraints of the given
// (successfully compiled) program and reports, as a syntax error, every module
// unreachable via lookups from the entry point "main".  The error is anchored
// on the offending declaration or, for a compiler-generated module (such as
// $range_uN) which has none, on the entry point itself.
func checkZkcModuleReachability(program ast.Program, srcmaps source.Maps[any],
	vmProgram vm.Program[vm.Uint]) []source.SyntaxError {
	// Dispatch based on field config
	switch vmProgram.Field() {
	case field.GF_251:
		return checkZkcModuleReachabilityFor[gf251.Element, vm.Uint32](program, srcmaps, vmProgram)
	case field.GF_8209:
		return checkZkcModuleReachabilityFor[gf8209.Element, vm.Uint32](program, srcmaps, vmProgram)
	case field.KOALABEAR_16, field.KOALABEAR_24:
		return checkZkcModuleReachabilityFor[koalabear.Element, vm.Uint32](program, srcmaps, vmProgram)
	case field.GOLDILOCKS_32:
		return checkZkcModuleReachabilityFor[goldilocks.Element, vm.Uint64](program, srcmaps, vmProgram)
	case field.MAMABEAR_32:
		return checkZkcModuleReachabilityFor[mamabear.Element, vm.Uint64](program, srcmaps, vmProgram)
	case field.MAMABEAR2_32:
		return checkZkcModuleReachabilityFor[mamabear2.Element, vm.Uint64](program, srcmaps, vmProgram)
	case field.BLS12_377:
		return checkZkcModuleReachabilityFor[bls12_377.Element, vm.Uint128](program, srcmaps, vmProgram)
	default:
		panic(fmt.Sprintf("unknown field configuration: %s", vmProgram.Field().Name))
	}
}

// checkZkcModuleReachabilityFor implements checkZkcModuleReachability for a
// given field element type F and tracing word W.
func checkZkcModuleReachabilityFor[F field.Element[F], W vm.Word[W]](program ast.Program,
	srcmaps source.Maps[any], vmProgram vm.Program[vm.Uint]) []source.SyntaxError {
	var (
		errors []source.SyntaxError
		binf   = constraints.NewBinaryFile[F, W](vmProgram)
	)
	//
	for _, name := range constraints.UnreachableModules(binf.AirConstraints()) {
		var (
			msg = fmt.Sprintf("module \"%s\" unreachable via lookups from entry point \"main\"", name)
			// Compiler-generated modules have no declaration of their own; report
			// them against the entry point.
			d = lookupModuleOrDefault(program, name, "main")
		)
		//
		errors = append(errors, srcmaps.SyntaxErrors(d, msg)...)
	}
	//
	return errors
}

func lookupModuleOrDefault(program ast.Program, name, def string) decl.Declaration[symbol.Resolved] {
	for _, d := range program.Components() {
		if d.Name() == name {
			return d
		}
	}
	//
	if def != "" {
		return lookupModuleOrDefault(program, def, "")
	}
	//
	panic(fmt.Sprintf("invalid module: %s", name))
}

func failNow(t *testing.T, errs ...error) {
	for _, err := range errs {
		t.Errorf("unexpected tracing failure: %v", err)
	}
	//
	t.FailNow()
}

func failIf[S, T any](t *testing.T, errs ...T) {
	var failNow bool
	//
	for _, err := range errs {
		var e = any(err)
		//
		if _, ok := e.(S); ok {
			t.Errorf("unexpected tracing failure: %v", err)

			failNow = true
		}
	}
	//
	if failNow {
		// Don't continue
		t.FailNow()
	}
}

func failIfNot[S, T any](t *testing.T, errs ...T) {
	var failNow bool
	//
	for _, err := range errs {
		var e = any(err)
		//
		if _, ok := e.(S); !ok {
			t.Errorf("unexpected test failure: %v", err)

			failNow = true
		}
	}
	//
	if failNow {
		// Don't continue
		t.FailNow()
	}
}

func compileTestProgram(testfile, ext string, cfg codegen.Config) (vm vm.Program[vm.Uint], err error) {
	var filename = fmt.Sprintf("%s/%s.%s", TestDir, testfile, ext)
	// Compile source file into Abstract Syntax Tree form.
	program := cmd_util.CompileSourceFiles(cfg.GetField(), cfg.GetMaxStaticHeight(), filename)
	// Compile program into boot machine
	vm, errs := ast.Compile(program, cfg)
	//
	if len(errs) > 0 {
		return vm, fmt.Errorf("error:%s:%v", filename, errs)
	}
	//
	return vm, nil
}

// Marshall / Unmarshall takes a machine and constructs a suitable BinaryFile
// for the given field configuration, and then marshalls it into a byte sequence
// and the unmarshalls this sequence back into a fresh machine.  The purpose of
// this is to ensure that the marshalling / unmarshalling process: (a) actually
// works; (b) does not change the machine internals in some subtle way.
func marshallUnmarshallMachine(m vm.Program[vm.Uint], f field.Config) vm.Program[vm.Uint] {
	switch f {
	case field.GF_251:
		return roundTripMachine[gf251.Element, vm.Uint32](m)
	case field.GF_8209:
		return roundTripMachine[gf8209.Element, vm.Uint32](m)
	case field.KOALABEAR_16, field.KOALABEAR_24:
		return roundTripMachine[koalabear.Element, vm.Uint32](m)
	case field.GOLDILOCKS_32:
		return roundTripMachine[goldilocks.Element, vm.Uint64](m)
	case field.MAMABEAR_32:
		return roundTripMachine[mamabear.Element, vm.Uint64](m)
	case field.MAMABEAR2_32:
		return roundTripMachine[mamabear2.Element, vm.Uint64](m)
	case field.BLS12_377:
		return roundTripMachine[bls12_377.Element, vm.Uint128](m)
	default:
		panic(fmt.Sprintf("unknown field configuration: %s", f.Name))
	}
}

func roundTripMachine[F field.Element[F], W vm.Word[W]](prog vm.Program[vm.Uint]) vm.Program[vm.Uint] {
	var (
		original = constraints.NewBinaryFile[F, W](prog)
		decoded  constraints.BinaryFile[F, W]
	)
	//
	data, err := original.MarshalBinary()
	if err != nil {
		panic(fmt.Sprintf("marshalling machine failed: %s", err))
	}
	//
	if err := decoded.UnmarshalBinary(data); err != nil {
		panic(fmt.Sprintf("unmarshalling machine failed: %s", err))
	}
	//
	return decoded.RawProgram()
}

func validTestVector(t *testing.T, prog vm.Program[vm.Uint], vector TestVector) bool {
	var n = prog.Inputs().Count() + prog.Outputs().Count()
	// Check inputs
	for iter := prog.Inputs(); iter.HasNext(); {
		var mem = iter.Next()
		//
		if _, ok := vector.data[mem.Name()]; !ok {
			t.Errorf("test (%s:%d) missing input %s", vector.filename, vector.line, mem.Name())
			return false
		}
	}
	// Check outputs
	for iter := prog.Outputs(); iter.HasNext(); {
		var mem = iter.Next()
		//
		if _, ok := vector.data[mem.Name()]; !ok {
			t.Errorf("test (%s:%d) missing output %s", vector.filename, vector.line, mem.Name())
			return false
		}
	}
	// Final check
	if n != uint(len(vector.data)) {
		var spurious = findSpuriousEntry(prog, vector)
		t.Errorf("test (%s:%d) has spurious input/output \"%s\"", vector.filename, vector.line, spurious)

		return false
	}
	//
	return true
}

func findSpuriousEntry(prog vm.Program[vm.Uint], vector TestVector) string {
	var clone = maps.Clone(vector.data)
	// Remove inputs
	for iter := prog.Inputs(); iter.HasNext(); {
		var mem = iter.Next()
		delete(clone, mem.Name())
	}
	// Remove outputs
	for iter := prog.Outputs(); iter.HasNext(); {
		var mem = iter.Next()
		delete(clone, mem.Name())
	}
	// Return first remaining entry
	for k := range clone {
		return k
	}
	// Should be unreachable since caller guarantees there is at least one
	// spurious entry.
	panic("unreachable")
}

// Check whether the given program contains at least one global function, as the
// preflight check only makes sense in such cases.
func preflightEnabled(p vm.Program[vm.Uint]) bool {
	for _, m := range p.Modules() {
		if m.IsFunction() {
			var f = m.(*vm.Function[vm.Uint])
			//
			if f.Kind().IsGlobal() {
				return true
			}
		}
	}
	//
	return false
}

// Filter a given trace to retain only those modules relevant for the preflight trace.
func filterPreflightTrace[F field.Element[F]](tr trace.Trace[F]) trace.Trace[F] {
	var shards = make([]trace.Shard[F], len(tr))
	//
	for i, shard := range tr {
		// Filter out everything which is not a mailbox
		shards[i] = trace.FilterShard(shard, func(mid uint) bool {
			return constraints.IsMailboxName(shard.Module(mid).Name())
		})
	}
	//
	return trace.Trace[F](shards)
}

// Sort the rows of every module in a given trace lexicographically (i.e. by
// column 0, then column 1, etc).  This puts traces into a canonical form, such
// that two traces whose modules hold the same rows (but in a different order)
// become identical.
func sortTrace[F field.Element[F]](tr trace.Trace[F]) trace.Trace[F] {
	var shards = make([]trace.Shard[F], len(tr))
	//
	for i, shard := range tr {
		var modules = shard.Modules().Collect()
		//
		for mid, mod := range modules {
			modules[mid] = sortModule(mod)
		}
		//
		shards[i] = trace.NewShard(modules)
	}
	//
	return trace.Trace[F](shards)
}

// Sort the rows of a given module lexicographically.  Modules without any rows
// (e.g. those which were filtered out) are returned as is.
func sortModule[F field.Element[F]](mod trace.Module[F]) trace.Module[F] {
	if mod.Height() == 0 {
		return mod
	}
	//
	var (
		width   = mod.Width()
		rows    = make([]uint, mod.Height())
		columns = make([]array.Array[F], width)
	)
	// Start from the identity permutation
	for i := range rows {
		rows[i] = uint(i)
	}
	// Sort row indices, rather than the rows themselves.
	slices.SortFunc(rows, func(l, r uint) int {
		for i := range width {
			// Unassigned columns do not affect the ordering
			if col := mod.Column(i); col != nil {
				if c := col.Get(l).Cmp(col.Get(r)); c != 0 {
					return c
				}
			}
		}
		//
		return 0
	})
	// Apply permutation to each (assigned) column
	for i := range width {
		if col := mod.Column(i); col != nil {
			var ncol = array.Alloc[F](col.BitWidth())
			//
			for _, row := range rows {
				ncol = ncol.Append(col.Get(row))
			}
			//
			columns[i] = ncol.Build()
		}
	}
	//
	return trace.NewModule(mod.Descriptor(), columns...)
}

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
package test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/LFDT-Lineth/zkc/pkg/util/field"
	"github.com/LFDT-Lineth/zkc/pkg/util/field/goldilocks"
	"github.com/LFDT-Lineth/zkc/pkg/util/source"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/compiler"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/compiler/ast"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/compiler/codegen"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/constraints"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm"
)

func TestZkcLoopWithBackEdgeIsNotOneLine(t *testing.T) {
	filename := filepath.Join("..", "..", "testdata", "zkc", "unit", "while_08.zkc")

	src, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}

	config := codegen.DEFAULT_CONFIG.Field(field.GOLDILOCKS_32)
	srcfile := source.NewSourceFile(filename, src)

	astProgram, _, errs := compiler.Compile(field.GOLDILOCKS_32, config.GetMaxStaticHeight(), *srcfile)
	if len(errs) != 0 {
		t.Fatalf("unexpected compilation errors: %v", errs)
	}

	program, errs := ast.Compile(astProgram, config)
	if len(errs) != 0 {
		t.Fatalf("unexpected code generation errors: %v", errs)
	}

	binf := constraints.NewBinaryFile[goldilocks.Element, vm.Uint64](nil, nil, program)
	tracingProgram := binf.TracingProgram()

	var main *vm.Function[vm.Uint64]

	for _, mod := range tracingProgram.Modules() {
		if mod.Name() == "main" {
			var ok bool

			main, ok = mod.(*vm.Function[vm.Uint64])
			if !ok {
				t.Fatalf("main has unexpected module type %T", mod)
			}

			break
		}
	}

	if main == nil {
		t.Fatal("main function not found")
	}

	if main.IsOneLine() {
		t.Fatal("function with a loop back-edge must not be classified as one-line")
	}

	_ = binf.AirConstraints()
}

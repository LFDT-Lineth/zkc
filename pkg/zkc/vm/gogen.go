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
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/gogen"
)

// GoGenConfig controls the shape of the Go source GoGenGenerate produces.
type GoGenConfig = gogen.Config

// GoGenBinary gives a handle to a compiled gogen binary executable.
type GoGenBinary = gogen.Binary

// GoGenManager manages compiled binaries efficiently allowing reuse.
type GoGenManager = gogen.Environment

// GoGenFailure captures the type of failure that can be produced from gogen
// execution.
type GoGenFailure = gogen.MachineFailure

// GoGenMachineFailure is used to indicate when a gogen binary leads to a
// machine failure, as opposed to any other kind of internal error.
var GoGenMachineFailure = gogen.ErrMachineFailure

// DEFAULT_GOGEN_CONFIG provides a default configuration config which is
// generally sufficient for small, self-contained tests.
var DEFAULT_GOGEN_CONFIG = gogen.DEFAULT_CONFIG

// NewGoGenManager initialises an empty executor.
func NewGoGenManager() *GoGenManager {
	return gogen.NewEnvironment()
}

// GoGenGenerate compiles a bytecode program into native Go source: the "fast
// execution mode" alternative to interpreting the program.  Where the bytecode
// interpreter builds a decode-dispatch loop, this emits plain Go the compiler
// can optimise — and it consumes a program over any machine word W with a
// bandwidth of at most 128 bits (otherwise an error is returned), and mirrors
// the semantics of the reference (i.e. bytecode) interpreter.
//
// The result is a standalone package main whose harness reads the input
// memories from stdin and writes the output memories (and any checkpoints) to
// stdout, so the artefact can be compiled and run as a subprocess (see
// GoGenCompile).
func GoGenGenerate[W Word[W]](program Program[W], cfg GoGenConfig) (string, error) {
	return gogen.Generate(program, cfg)
}

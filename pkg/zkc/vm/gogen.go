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
	"errors"
	"fmt"
	"os"

	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/bit"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/gogen"
)

// GoGenConfig controls the shape of the Go source GoGenGenerate produces.
type GoGenConfig = gogen.Config

// GoGenBinary gives a handle to a compiled gogen binary executable.
type GoGenBinary = gogen.Binary

// GoGenManager manages compiled binaries efficiently allowing reuse.
type GoGenManager = gogen.Environment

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

// BootAndExecuteWithGogen executes the given program by generating native Go,
// compiling it, and running the resulting binary as a subprocess.  As for
// GoGenGenerate, the machine word W must have a bandwidth of at most 128 bits.
func BootAndExecuteWithGogen[W Word[W]](program Program[W], input map[string]bit.Array, executor *gogen.Environment,
) (map[string]bit.Array, bool, []error) {
	var (
		output map[string]bit.Array
		binary gogen.Binary
		err    error
	)
	// Compile program into gogen executable.
	binary, err = executor.Compile(program, gogen.DEFAULT_CONFIG)
	// Check for errors
	if err != nil {
		return nil, false, []error{err}
	}
	// Start the time
	var stats = util.NewPerfStats()
	// Run the compiled program, passing only the machine's declared inputs (the
	// generated harness rejects unknown keys).  Forward its debug/printf
	// output to our stderr so those statements are surfaced to the user.
	if output, err = binary.Run(input, os.Stderr); err != nil {
		return fromGoGenError(output, err)
	}
	// Log stats
	stats.Log("Machine execution")
	// success
	return output, true, nil
}

// BootAndCheckpointWithGogen executes the given program by generating native
// Go, compiling it, and running the resulting binary as a subprocess.  In this
// case, the generated Go code is instrumented to generate checkpoint dumps
// according to the given strategy, and these are then passed on to the
// checkpointing function.  As for GoGenGenerate, the machine word W must have a
// bandwidth of at most 128 bits.
func BootAndCheckpointWithGogen[W Word[W]](program Program[W], input map[string]bit.Array, cp CheckPointer,
	executor *gogen.Environment) (map[string]bit.Array, bool, []error) {
	var (
		output       map[string]bit.Array
		binary       gogen.Binary
		err          error
		nCheckPoints uint
	)
	// Compile program into gogen executable.
	binary, err = executor.Compile(program, gogen.DEFAULT_CONFIG.WithCheckPointing(cp.ShardingStrategy))
	// Check for errors
	if err != nil {
		return nil, false, []error{err}
	}
	// Start timer
	var stats = util.NewPerfStats()
	// Run the compiled program, passing only the machine's declared inputs (the
	// generated harness rejects unknown keys).  Forward its debug/printf
	// output to our stderr so those statements are surfaced to the user.
	if output, nCheckPoints, err = binary.CheckPoint(input, cp.checkpoint, os.Stderr); err != nil {
		return fromGoGenError(output, err)
	}
	// Log stats
	stats.Log(fmt.Sprintf("Machine execution (%d checkpoints)", nCheckPoints))
	// success
	return output, true, nil
}

// fromGoGenError converts a gogen machine failure into a generic vm failure
// (preserving its message) which, as for the interpreter, does not prevent
// tracing.  Any other error is returned unchanged, and prevents tracing.
func fromGoGenError(output map[string]bit.Array, err error) (map[string]bit.Array, bool, []error) {
	var mf *gogen.MachineFailure
	//
	if errors.As(err, &mf) {
		return output, true, []error{&Failure{Message: mf.Message}}
	}
	//
	return output, false, []error{err}
}

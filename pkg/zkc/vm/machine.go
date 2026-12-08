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

	"github.com/LFDT-Lineth/zkc/pkg/util/collection/bit"
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/iter"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/checkpoint"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/descriptor"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/interpreter"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/word"
)

// Core provides a minimal interface for booting and executing a machine with a
// given set of inputs, and collecting the outputs afterwards.
type Core[W Word[W]] interface {
	// Boot this machine by starting the given function with the given inputs.  This
	// function assumes the given inputs are correctly formed, and will: (1) ingore
	// unknown inputs; (2) initialise empty memories when no input is given for
	// them.  Thus, it is recommended to perform sanity checking on input prior to
	// calling this function.
	Boot(fun string, input map[string][]W) error
	// Execute the machine for the given number of steps, returning the actual
	// number of steps executed and an error (if execution failed).
	Execute(steps uint64) (uint64, error)
	// Return raw contents of output memories.  Observe that, for a given output
	// memory, the returned array aliases the internal contents of that memory.
	Outputs() map[string][]W
	// Restore this machine from a given checkpoint.  This does not continue
	// executiong, but simply initialises the machine state to match the
	// checkpoint.
	Restore(checkpoint.CheckPoint)
}

// ============================================================================
// Constructors
// ============================================================================

// BootAndExecute boots the given machine from the inputs, executes it in chunks of
// n steps at a time, and extracts any outputs arising.  Two kinds of error can
// arise during this: (i) a recognised machine failure which is expected under
// the right circumstances (e.g. executing a fail instruction); (ii) an internal
// machine failure which is not expected (and signals some kind of bug
// somewhere).  The traceable flag holds when the given execution can be traced
// (i.e. when no errors in the latter category arise).
func BootAndExecute[W word.Word[W], M Core[W]](pr descriptor.Program[W], m M, in map[string]bit.Array, n uint64,
) (output map[string]bit.Array, traceable bool, steps uint64, errors []error) {
	var inputs map[string][]W
	// Decode inputs and boot machine
	if inputs, errors = DecodeInputs(pr, in); len(errors) != 0 {
		return nil, false, 0, errors
	} else if err := m.Boot("main", inputs); err != nil {
		return nil, false, 0, append(errors, err)
	} else if steps, err = ExecuteAll(m, n); err != nil {
		errors = append(errors, err)
		// Recognised failures don't prevent tracing.
		_, traceable = err.(*interpreter.Failure)
	} else {
		// Encode outputs
		output, errors = EncodeOutputs(pr, m.Outputs())
		traceable = true
	}
	// Done
	return output, traceable, steps, errors
}

// ExecuteAll executes a given machine to completion in chunks of n steps,
// returning the number of steps executed and/or any error arising.
func ExecuteAll[W Word[W], M Core[W]](machine M, n uint64) (uint64, error) {
	var nsteps uint64
	//
	for {
		// Execute upto n steps
		m, err := machine.Execute(n)
		// update the tally
		nsteps += m
		// check for termination
		if err != nil || m < n {
			//
			return nsteps, err
		}
	}
}

// ============================================================================
// Inputs / Outputs
// ============================================================================

// FilterInputs restricts the given set of (parsed) inputs to the program's
// declared input memories.
func FilterInputs[W Word[W], T any](p Program[W], input map[string]T) (map[string]T, []string) {
	var (
		inputs  = make(map[string]T)
		ignores []string
	)
	//
	for it := p.Inputs(); it.HasNext(); {
		in := it.Next()
		if bytes, ok := input[in.Name()]; ok {
			inputs[in.Name()] = bytes
		}
	}
	// Sanity check what was actually filtered out
	for k := range input {
		if _, ok := inputs[k]; !ok {
			ignores = append(ignores, k)
		}
	}
	//
	return inputs, ignores
}

// DecodeInputs decodes a given set of input bits appropriately into word
// arrays.  If there are unknown, missing or otherwise invalid inputs, then
// errors are returned.
func DecodeInputs[W Word[W]](program Program[W], input map[string]bit.Array) (map[string][]W, []error) {
	var (
		visited = make(map[string]bool)
		// scan input modules
		inputs, decErrs = DecodeInput(program.Inputs(), input, visited, true)
		// validate inputs
		valErrs = validateInputOutput(input, visited, "input")
	)
	// Done
	return inputs, append(decErrs, valErrs...)
}

// DecodeOptionalInputs decodes a given set of input bits appropriately into
// word arrays.  If there are unknown or otherwise invalid inputs, then errors
// are returned.  However, unlike DecodeInputs, this will not return an error if
// one or more inputs are missing.
func DecodeOptionalInputs[W Word[W]](program Program[W], input map[string]bit.Array) (map[string][]W, []error) {
	var (
		visited = make(map[string]bool)
		// scan input modules
		inputs, decErrs = DecodeInput(program.Inputs(), input, visited, false)
		// validate inputs
		valErrs = validateInputOutput(input, visited, "input")
	)
	// Done
	return inputs, append(decErrs, valErrs...)
}

// DecodeInput decodes a set of input assignments into word arrays, or return an
// error if a missing input is detected or an input which has an incomplete row.
func DecodeInput[W Word[W]](iter iter.Iterator[Memory[W]], input map[string]bit.Array, visited map[string]bool,
	strict bool) (map[string][]W, []error) {
	var (
		inputs = make(map[string][]W)
		errs   []error
	)
	// scan input modules
	for iter.HasNext() {
		var (
			in   = iter.Next()
			name = in.Name()
		)
		// Record visited information
		visited[name] = true
		//
		if bytes, ok := input[name]; strict && !ok {
			errs = append(errs, fmt.Errorf("missing input \"%s\"", name))
		} else if ok && !BitsAligned(bytes, in) {
			errs = append(errs, fmt.Errorf("input \"%s\" has an incomplete row", name))
		} else if ok {
			inputs[name] = DecodeBits(bytes, in)
		}
	}
	//
	return inputs, errs
}

// EncodeOutputs takes a set of outputs encodes it into bit arrays, or returns
// an error if an unknown or missing output is detected.
func EncodeOutputs[W Word[W]](program Program[W], data map[string][]W) (map[string]bit.Array, []error) {
	var (
		visited = make(map[string]bool)
		// scan output modules
		outputs, encErrs = encodeOutput(program.Outputs(), data, visited)
		// validate outputs
		valErrs = validateInputOutput(data, visited, "output")
	)
	// Done
	return outputs, append(encErrs, valErrs...)
}

// IndexOutputs converts the (byte-encoded) outputs obtained from the standard
// encoding into checkpoint page format, indexed by module identifier.  The two
// encodings differ: EncodeBits packs cells tightly by bitwidth, whereas
// checkpoint pages (see WriteOnce.Checkpoint / Pack) use a whole number of
// bytes per cell. Hence, the outputs are decoded back into words and repacked.
func IndexOutputs[W Word[W]](p Program[W], outputs map[string]bit.Array) [][]byte {
	var indexed = make([][]byte, len(p.Modules()))

	for mid, m := range p.Modules() {
		if m, ok := m.(*Memory[W]); ok && m.IsWriteOnly() {
			if bytes, ok := outputs[m.Name()]; ok {
				words := DecodeBits(bytes, *m)
				indexed[mid] = interpreter.Pack(p.Field(), m.DataRegisters(), words)
			}
		}
	}
	//
	return indexed
}

// Encode a set of output assignments into bit arrays, or return an error if a
// missing output is detected.
func encodeOutput[W Word[W]](iter iter.Iterator[Memory[W]], data map[string][]W, visited map[string]bool,
) (map[string]bit.Array, []error) {
	var (
		outputs = make(map[string]bit.Array)
		errs    []error
	)
	// scan output modules
	for iter.HasNext() {
		var (
			output = iter.Next()
			name   = output.Name()
		)
		// Record visited information
		visited[name] = true
		//
		if bytes, ok := data[name]; !ok {
			errs = append(errs, fmt.Errorf("missing output \"%s\"", name))
		} else {
			outputs[name] = EncodeBits(bytes, output)
		}
	}
	//
	return outputs, errs
}

// validateInputOutput sanity checjks that every key in the given map was visited.
func validateInputOutput[T any](data map[string]T, visited map[string]bool, msg string) (errs []error) {
	// sanity check for extraneous inputs/outputs
	for k := range data {
		if _, ok := visited[k]; !ok {
			errs = append(errs, fmt.Errorf("unknown %s \"%s\"", msg, k))
		}
	}
	//
	return errs
}

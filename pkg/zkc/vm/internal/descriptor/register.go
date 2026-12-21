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
package descriptor

import (
	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/bytecode"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/word"
)

// BitwidthOf returns the accumulated bitwidth of the given set of registers, or
// none if there exists a native register.
func BitwidthOf[W word.Word[W]](regmap RegisterMap[W], regs ...RegisterId) util.Option[uint] {
	var bitwidth uint
	//
	for _, r := range regs {
		bw := regmap.Register(r).Bitwidth()
		//
		if bw.IsEmpty() {
			return bw
		}
		//
		bitwidth += bw.Unwrap()
	}
	//
	return util.Some(bitwidth)
}

// BitwidthOfRegisters returns the accumulated bitwidth of the given set of
// registers, or none if there exists a native register.
func BitwidthOfRegisters[W word.Word[W]](regs ...Register[W]) util.Option[uint] {
	var bitwidth uint
	//
	for _, r := range regs {
		bw := r.Bitwidth()
		//
		if bw.IsEmpty() {
			return bw
		}
		//
		bitwidth += bw.Unwrap()
	}
	//
	return util.Some(bitwidth)
}

// RegisterMap provides a generic interface for entities which hold information
// about registers.
type RegisterMap[W word.Word[W]] = bytecode.RegisterMap[W]

// Register represents an individual register in a module that, eventually, will
// be mapped to one (or more) columns in the trace.  Likewise, a single register
// can end up being mapped across multiple columns as a result of register
// splitting  to ensure field agnosticity. Hence, why they are referred to as
// registers rather than columns --- they are similar, but not identical,
// concepts.
type Register[W word.Word[W]] = bytecode.Register[W]

// NewInputRegister constructs a new input register descriptor.
func NewInputRegister[W word.Word[W]](name RegisterName, bitwidth util.Option[uint], padding W) Register[W] {
	var checked = bitwidth.HasValue()
	return bytecode.NewRegister(bytecode.INPUT_REGISTER.WithRangeCheck(checked), name, bitwidth, padding)
}

// NewOutputRegister constructs a new output register descriptor.
func NewOutputRegister[W word.Word[W]](name RegisterName, bitwidth util.Option[uint], padding W) Register[W] {
	var checked = bitwidth.HasValue()
	return bytecode.NewRegister(bytecode.OUTPUT_REGISTER.WithRangeCheck(checked), name, bitwidth, padding)
}

// NewComputedRegister constructs a new computed (i.e. internal) register descriptor.
func NewComputedRegister[W word.Word[W]](name RegisterName, bitwidth util.Option[uint], padding W) Register[W] {
	var (
		kind = bytecode.COMPUTED_REGISTER.WithRangeCheck(bitwidth.HasValue())
	)
	//
	return bytecode.NewRegister(kind, name, bitwidth, padding)
}

// NewStampRegister constructs a new stamp register descriptor: a computed (i.e.
// internal) register holding the timestamp of a read-write memory.
// NOTE: this will panic if no bitwidth is given, since a stamp register cannot
// be native.
func NewStampRegister[W word.Word[W]](name RegisterName, bitwidth util.Option[uint], padding W) Register[W] {
	util.Assert(bitwidth.HasValue(), "stamp register \"%s\" cannot be native", name)
	//
	var kind = bytecode.COMPUTED_REGISTER.WithRangeCheck(true).AsStamp()
	//
	return bytecode.NewRegister(kind, name, bitwidth, padding)
}

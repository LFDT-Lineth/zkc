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
package bytecode

import (
	"bytes"
	"encoding/gob"
	"fmt"
	"math"
	"strings"

	"github.com/LFDT-Lineth/zkc/pkg/schema/register"
	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/util/field"
	lword "github.com/LFDT-Lineth/zkc/pkg/util/word"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/word"
)

// Type wraps a raw register type with additional meta-information (i.e. that is
// not required at the constraints level).
type Type struct {
	// underlying register type
	underlying register.Type
	// rangeChecked registers have dedicated checks to enforce their range (i.e.
	// bounds).
	rangeChecked bool
	// splitLimb marks registers produced by register splitting.
	splitLimb bool
}

var (
	// INPUT_REGISTER signals a register used for holding the input values of a
	// function.
	INPUT_REGISTER = Type{underlying: register.INPUT_REGISTER, rangeChecked: true}
	// OUTPUT_REGISTER signals a register used for holding the output values of
	// a function.
	OUTPUT_REGISTER = Type{underlying: register.OUTPUT_REGISTER, rangeChecked: true}
	// COMPUTED_REGISTER signals a register whose values are computed from one
	// (or more) assignments during trace expansion.
	COMPUTED_REGISTER = Type{underlying: register.COMPUTED_REGISTER, rangeChecked: true}
)

// AsSplitLimb returns a copy of the type marked as part of a wider register.
func (p Type) AsSplitLimb() Type {
	p.splitLimb = true
	//
	return p
}

// WithRangeCheck returns the given type with its checked status updated
// according to the given flag.  All other aspects of the type remain unchanged.
func (p Type) WithRangeCheck(checked bool) Type {
	p.rangeChecked = checked
	//
	return p
}

// Cmp implementation for Comparable interface
func (p Type) Cmp(other Type) int {
	return p.underlying.Cmp(other.underlying)
}

// RegisterName provides a structured register name which includes an optional
// limb identifier.  This allows to know which registers in a given module are
// limbs generated from wider source-level registers, and which are not (i.e.
// either source-level registers which did not require splitting, or those added
// after splitting, etc).  The primary purpose of the structured form is to
// enable the reconstruction of a "limb mapping" for a given module.
type RegisterName struct {
	// Source-level name of this register
	base string
	// Limb index of this register
	limb util.Option[uint]
}

// NewRegisterName constructs a register name from a base string and an optional
// limb identifier.
func NewRegisterName(base string, limb util.Option[uint]) RegisterName {
	// Sanity check base does not represent a split register name.
	util.Assert(!strings.Contains(base, "'"), "invalid register name \"%s\"", base)
	return RegisterName{base, limb}
}

// Base returns the base component of this register name.
func (p RegisterName) Base() string {
	return p.base
}

// IsSplit determines whether or not this name has a limb index or not.
func (p RegisterName) IsSplit() bool {
	return p.limb.HasValue()
}

// Index returns the optional limb identifier of this register name.
func (p RegisterName) Index() util.Option[uint] {
	return p.limb
}

func (p RegisterName) String() string {
	if p.limb.IsEmpty() {
		return p.base
	}
	//
	return fmt.Sprintf("%s'%d", p.base, p.limb.Unwrap())
}

// Register represents an individual register in a module that, eventually, will
// be mapped to one (or more) columns in the trace.  Likewise, a single register
// can end up being mapped across multiple columns as a result of register
// splitting  to ensure field agnosticity. Hence, why they are referred to as
// registers rather than columns --- they are similar, but not identical,
// concepts.
type Register[W word.Word[W]] struct {
	// Kind of register (input / output)
	kind Type
	// Given name of this register.
	name RegisterName
	// Bitwidth holds the bitwidth of word registers, otherwise is empty (for
	// field registers).
	bitwidth util.Option[uint]
	// Determines what value will be used to pad this register.
	padding W
}

// NewRegister constructs a new register descriptor.
func NewRegister[W word.Word[W]](kind Type, name RegisterName, bitwidth util.Option[uint], padding W,
) Register[W] {
	if bitwidth.HasValue() && bitwidth.Unwrap() == math.MaxUint {
		panic("invalid register bitwidth")
	} else if kind.rangeChecked && bitwidth.IsEmpty() {
		panic("native registers cannot be ranged checked")
	}
	//
	return Register[W]{kind, name, bitwidth, padding}
}

// Bitwidth determines the bitwidth of this register (if applicable).  Observe
// that native registers have no explicit bitwidth and, hence, this simply
// returns none in such cases.
func (p Register[W]) Bitwidth() util.Option[uint] {
	return p.bitwidth
}

// Bytewidth determines the number of bytes required to hold any value stored in
// this register (if applicable).  Observe that native registers have no
// explicit bytewidth and, hence, this simply returns none in such cases.
func (p Register[W]) Bytewidth() util.Option[uint] {
	if p.bitwidth.HasValue() {
		return util.Some(lword.ByteWidth(p.bitwidth.Unwrap()))
	}
	//
	return util.None[uint]()
}

// Kind returns the kind of this register (e.g. input, output, computed).
func (p Register[W]) Kind() Type {
	return p.kind
}

// IsInput determines whether or not this is an input register
func (p Register[W]) IsInput() bool {
	return p.kind.underlying == register.INPUT_REGISTER
}

// IsInputOutput determines whether or not this is an input or output register
func (p Register[W]) IsInputOutput() bool {
	return p.IsInput() || p.IsOutput()
}

// IsNative determines whether or not this is a native register
func (p Register[W]) IsNative() bool {
	return !p.bitwidth.HasValue()
}

// IsOutput determines whether or not this is an output register
func (p Register[W]) IsOutput() bool {
	return p.kind.underlying == register.OUTPUT_REGISTER
}

// IsComputed determines whether or not this is a computed register.  Observer
// that "zero" registers are included in this, since they are neither input nor
// output registers.
func (p Register[W]) IsComputed() bool {
	return p.kind.underlying == register.COMPUTED_REGISTER
}

// IsRangeChecked determines whether or not this register has a dedicated bounds
// check.  If so, then the bitwidth of this register is guaranteed regardless.
func (p Register[W]) IsRangeChecked() bool {
	return p.kind.rangeChecked
}

// IsSplitLimb reports whether this register was created by register splitting.
func (p Register[W]) IsSplitLimb() bool {
	return p.kind.splitLimb
}

// IsZeroWidth returns true for zero-width registers. Zero-width registers are registers
// that carry no data, so apparent reads and writes to a shared placeholder cannot
// conflict.
func (p Register[W]) IsZeroWidth() bool {
	width := p.Bitwidth()
	return width.HasValue() && width.Unwrap() == 0
}

// Name returns the  name of this register
func (p Register[W]) Name() RegisterName {
	return p.name
}

// Padding returns the padding for this register
func (p Register[W]) Padding() W {
	return p.padding
}

// ToRawRegister converts a register descriptor into a schema register
func (p Register[W]) ToRawRegister[F field.Element[F]]() register.Register[F] {
	var (
		bitwidth uint = math.MaxUint
		padding  F
	)
	// Determine bitwidth (if applicable)
	if !p.IsNative() {
		bitwidth = p.Bitwidth().Unwrap()
	}
	// Copy padding
	padding = padding.SetBytes(p.padding.BigInt().Bytes())
	//
	return register.New(p.kind.underlying, p.Name().String(), bitwidth, padding)
}

// ============================================================================
// Encoding / Decoding
// ============================================================================

// GobEncode writes the base name followed by the optional limb index.
func (p RegisterName) GobEncode() ([]byte, error) {
	var buffer bytes.Buffer

	gobEncoder := gob.NewEncoder(&buffer)
	if err := gobEncoder.Encode(p.base); err != nil {
		return nil, err
	}

	if err := gobEncoder.Encode(&p.limb); err != nil {
		return nil, err
	}

	return buffer.Bytes(), nil
}

// GobDecode reads a base name and optional limb index written by GobEncode.
func (p *RegisterName) GobDecode(data []byte) error {
	var name RegisterName

	gobDecoder := gob.NewDecoder(bytes.NewReader(data))
	if err := gobDecoder.Decode(&name.base); err != nil {
		return err
	}

	if err := gobDecoder.Decode(&name.limb); err != nil {
		return err
	}

	*p = name

	return nil
}

// GobEncode marshals this register descriptor.  All of the register's fields
// are unexported, so an explicit encoding is required (gob would otherwise skip
// them).
//
// nolint
func (p *Register[W]) GobEncode() ([]byte, error) {
	var buffer bytes.Buffer
	gobEncoder := gob.NewEncoder(&buffer)
	//
	if err := gobEncoder.Encode(p.kind.rangeChecked); err != nil {
		return nil, err
	}
	//
	if err := gobEncoder.Encode(p.kind.underlying); err != nil {
		return nil, err
	}
	//
	if err := gobEncoder.Encode(p.name); err != nil {
		return nil, err
	}
	//
	if err := gobEncoder.Encode(&p.bitwidth); err != nil {
		return nil, err
	}
	//
	if err := gobEncoder.Encode(&p.padding); err != nil {
		return nil, err
	}
	//
	if err := gobEncoder.Encode(p.kind.splitLimb); err != nil {
		return nil, err
	}
	//
	return buffer.Bytes(), nil
}

// nolint
func (p *Register[W]) GobDecode(data []byte) error {
	var (
		buffer     = bytes.NewBuffer(data)
		gobDecoder = gob.NewDecoder(buffer)
	)
	//
	if err := gobDecoder.Decode(&p.kind.rangeChecked); err != nil {
		return err
	}
	//
	if err := gobDecoder.Decode(&p.kind.underlying); err != nil {
		return err
	}
	//
	if err := gobDecoder.Decode(&p.name); err != nil {
		return err
	}
	//
	if err := gobDecoder.Decode(&p.bitwidth); err != nil {
		return err
	}
	//
	if err := gobDecoder.Decode(&p.padding); err != nil {
		return err
	}
	// Older register descriptors end after the padding.
	if buffer.Len() == 0 {
		p.kind.splitLimb = false
		return nil
	}
	//
	return gobDecoder.Decode(&p.kind.splitLimb)
}

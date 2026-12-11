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

package split

import (
	"fmt"
	"math"
	"slices"

	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/bytecode"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/descriptor"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/word"
)

// Bytecode is a useful alias
type Bytecode[W word.Word[W]] = bytecode.Bytecode[W]

// RegisterId provides a useful alias
type RegisterId = descriptor.RegisterId

// Allocator extends a register mapping with the ability to allocate new
// registers as necessary.  This is useful, for example,  in the context of
// register splitting for introducing new carry registers.
type Allocator[W word.Word[W]] interface {
	descriptor.RegisterMap[W]
	// Allocate a fresh register of the given width within the target module.
	// This is presumed to be a computed register, and automatically assigned a
	// unique name.  No assignment is included for the allocated register
	Allocate(prefix string, width util.Option[uint]) RegisterId
	// AllocateWide allocates a fresh register of the given width which may
	// exceed the maximum register width.  This is intended for carry lines,
	// which can be as wide as the bandwidth allows.
	AllocateWide(prefix string, width uint) RegisterId
	// AllocateNamed allocates a fresh (computed) register of the given width
	// bearing exactly the given name.  The caller is responsible for ensuring
	// the name is unique within the target module.
	AllocateNamed(name string, width util.Option[uint]) RegisterId
	// ZeroRegister returns an id for a so-called "zero" register.  That is, a
	// register which always holds zero.
	ZeroRegister() RegisterId
}

type registerAllocator[W word.Word[W]] struct {
	name string
	// max register width to permit for allocation
	maxRegisterWidth uint
	//
	registers []descriptor.Register[W]
}

// NewAllocator converts a mapping into a full allocator simply by wrapping the
// two fields.
func NewAllocator[W word.Word[W]](mapping descriptor.RegisterMap[W]) *registerAllocator[W] {
	var (
		registers = slices.Clone(mapping.Registers())
	)
	//
	return &registerAllocator[W]{mapping.Name(), math.MaxUint, registers}
}

// EnforceRegisterWidth enforces an upper bound of the size of allocated
// registers.  If an attempt is made to allocate a register larger than this
// bound, then a panic will arise.
func (p *registerAllocator[W]) EnforceRegisterWidth(width uint) *registerAllocator[W] {
	p.maxRegisterWidth = width
	return p
}

// Name implementation for the RegisterAllocator interface
func (p *registerAllocator[W]) Name() string {
	return p.name
}

// Allocate implementation for the RegisterAllocator interface.
func (p *registerAllocator[W]) Allocate(prefix string, width util.Option[uint]) RegisterId {
	var (
		// Determine index for new register
		index = uint(len(p.registers))
		// Determine unique name for new register
		name = fmt.Sprintf("%s$%d", prefix, index)
		// Default padding (for now)
		zero W
	)
	// Reuse any existing zero register.
	if width.HasValue() && width.Unwrap() == 0 {
		return p.ZeroRegister()
	}
	// Sanity check allocation width
	if width.HasValue() && width.Unwrap() > p.maxRegisterWidth {
		panic(fmt.Sprintf("register exceeds maximum width (%d > %d)", width.Unwrap(), p.maxRegisterWidth))
	}
	// Allocate a new computed register.
	p.registers = append(p.registers, descriptor.NewComputedRegister(name, width, zero))
	//
	return util.Cast[RegisterId](index)
}

// AllocateWide implementation for the RegisterAllocator interface.
func (p *registerAllocator[W]) AllocateWide(prefix string, width uint) RegisterId {
	return p.AllocateNamed(fmt.Sprintf("%s$%d", prefix, len(p.registers)), util.Some(width))
}

// AllocateNamed implementation for the RegisterAllocator interface
func (p *registerAllocator[W]) AllocateNamed(name string, width util.Option[uint]) RegisterId {
	var (
		index = uint(len(p.registers))
		zero  W
	)
	//
	util.Assert(!p.HasRegister(name).HasValue(), "%s", fmt.Sprintf("register \"%s\" already exists", name))
	// Allocate a new computed register.
	p.registers = append(p.registers, descriptor.NewComputedRegister(name, width, zero))
	//
	return util.Cast[RegisterId](index)
}

func (p *registerAllocator[W]) HasRegister(name string) util.Option[RegisterId] {
	for i, r := range p.registers {
		if r.Name() == name {
			return util.Some(util.Cast[RegisterId](uint(i)))
		}
	}
	//
	return util.None[RegisterId]()
}

func (p *registerAllocator[W]) Register(id RegisterId) descriptor.Register[W] {
	return p.registers[id]
}

func (p *registerAllocator[W]) Registers() []descriptor.Register[W] {
	return p.registers
}

func (p *registerAllocator[W]) Width() uint {
	return uint(len(p.registers))
}

func (p *registerAllocator[W]) ZeroRegister() RegisterId {
	// Check for any existing zero registers;
	for i, r := range p.registers {
		if r.IsZeroWidth() {
			return util.Cast[RegisterId](uint(i))
		}
	}
	// Allocate a new register.
	return p.AllocateNamed("$cst_0", util.Some[uint](0))
}

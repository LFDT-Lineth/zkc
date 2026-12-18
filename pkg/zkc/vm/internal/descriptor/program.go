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
	"bytes"
	"encoding/gob"
	"fmt"
	"math"

	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/array"
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/iter"
	"github.com/LFDT-Lineth/zkc/pkg/util/field"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/bytecode"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/word"
)

// Tags identifying the concrete kind of a module when encoding the (interface
// typed) modules of a program.
const (
	moduleFunctionTag uint8 = iota
	moduleMemoryTag
)

// ProgramPoint identifies a specific bytecode instruction within a given
// bytecode program.
type ProgramPoint struct {
	// Macro position identifies the enclosing vector instruction of this point.
	Macro uint
	// Micro position identifies the bytecode index within the enclosing vector.
	Micro uint
}

// Skip n micro instructions in this point
func (p ProgramPoint) Skip(n uint) ProgramPoint {
	return ProgramPoint{p.Macro, p.Micro + n + 1}
}

func (p ProgramPoint) String() string {
	return fmt.Sprintf("%02d.%02d", p.Macro, p.Micro)
}

// BreakPointLabel identifies a single instruction breakpoint by the enclosing
// function (Function) and the target vector within it (ProgramCounter).
type BreakPointLabel struct {
	// Function is the identifier of the enclosing function module.
	Function uint16
	// ProgramCounter identifies the vector within that function.
	ProgramCounter uint
}

// Program represents a bytecode program.  This representation is useful for
// transforming bytecode programs, generating code or constraints from bytecode
// programs and analysing bytecode programs.  However, it is not good for
// executing bytecode programs (and, for that, compiled programs are better).
type Program[W word.Word[W]] struct {
	// modules declared within this (uncompiled) program.
	modules []Module[W]
	// indicates whether or not this program is intended for tracing
	tracing bool
	// field configuration for the target prime field
	field field.Config
	// maximum permitted height of static reference tables.
	maxStaticHeight uint
	// breakpoints records the set of instruction locations at which a breakpoint
	// has been registered (see BreakPoint).  The compiler flags each such
	// instruction with the BREAKPOINT modifier bit.
	breakpoints map[BreakPointLabel]bool
}

// NewProgram creates a new program descriptor.
func NewProgram[W word.Word[W]](tracing bool, field field.Config, maxStaticHeight uint, modules ...Module[W],
) Program[W] {
	return Program[W]{modules, tracing, field, maxStaticHeight, nil}
}

// BindGlobal attempts to lookup the module identifier for a global function,
// returning an error if it cannot be found.
func (p Program[W]) BindGlobal(name string) (uint16, error) {
	// Locate the function whose calls are to be checkpointed.
	fid, ok := p.HasModule(name)
	//
	if !ok {
		return math.MaxUint16, fmt.Errorf("unknown function \"%s\"", name)
	}
	// A checkpoint records no call stack, so each shard restarts at an entry
	// to the shard function with no caller to return into.  This is only
	// sound for #[global] functions, which never return and whose calls
	// cross shards over the bus.  Any other function can yield an incomplete
	// trace (or failing call lookups), so refuse it up front.
	if f, ok := p.Module(fid).(*Function[W]); !ok || !f.Kind().IsGlobal() {
		return fid, fmt.Errorf("cannot shard on \"%s\" (shard function must be #[global])", name)
	}
	// All good
	return fid, nil
}

// BreakPoint returns a copy of this program in which a breakpoint has been
// registered against the vector at a given location within the given function.
// When execution reaches that vector, the breakpoint function registered with
// the interpreter is triggered immediately before it executes. Registering a
// breakpoint does not alter instruction offsets, so the returned program shares
// the symbol and chunk side-tables with the original.
func (p Program[W]) BreakPoint(fid uint16, pc uint) Program[W] {
	// Copy the existing set, adding the new breakpoint.
	var breakpoints = make(map[BreakPointLabel]bool, len(p.breakpoints)+1)
	//
	for bp := range p.breakpoints {
		breakpoints[bp] = true
	}
	//
	breakpoints[BreakPointLabel{fid, pc}] = true
	//
	return Program[W]{p.modules, p.tracing, p.field, p.maxStaticHeight, breakpoints}
}

// BreakPoints returns the set of instruction locations at which a breakpoint
// has been registered (see BreakPoint).
func (p Program[W]) BreakPoints() []BreakPointLabel {
	var breakpoints = make([]BreakPointLabel, 0, len(p.breakpoints))
	//
	for bp := range p.breakpoints {
		breakpoints = append(breakpoints, bp)
	}
	//
	return breakpoints
}

// EnvironmentOf returns an environment for the given module.  This is useful
// for working with bytecodes enclosed by that module, etc.
func (p Program[W]) EnvironmentOf(mid uint16) bytecode.Environment[W] {
	var (
		tmp       W
		bandwidth uint
	)
	// Determine valid bandwidth
	if p.tracing {
		bandwidth = p.field.BandWidth
	} else {
		bandwidth = tmp.Bandwidth()
	}
	//
	return &moduleEnvironment[W]{
		bandwidth,
		p.field,
		mid,
		p.modules,
	}
}

// IsTracing indicates whether or not this program is intended for tracing or
// fast-mode execution.
func (p Program[W]) IsTracing() bool {
	return p.tracing
}

// Field returns the field configuration for prime field associated with this
// program.
func (p Program[W]) Field() field.Config {
	return p.field
}

// MaxStaticHeight reports the maximum height (i.e. number of rows) of any static
// table used within this program.
func (p Program[W]) MaxStaticHeight() uint {
	return p.maxStaticHeight
}

// HasModule returns the identifier for the module with the given name, or returns
// false if no such module exists.
func (p Program[W]) HasModule(name string) (uint16, bool) {
	var mid = array.FindMatching(p.modules, func(m Module[W]) bool {
		return m.Name() == name
	})
	//
	return uint16(mid), mid <= math.MaxUint16
}

// Module returns the module corresponding to the given identifier (or panics if
// the identifier is invalid).
func (p Program[W]) Module(mid uint16) Module[W] {
	return p.modules[mid]
}

// Prune away all functions which cannot be reached from the entrypoint.
func (p *Program[W]) Prune() Program[W] {
	panic("todo")
}

// Modules returns an array of modules over which this
func (p *Program[W]) Modules() []Module[W] {
	return p.modules
}

// Width returns the number of modules in this program.
func (p *Program[W]) Width() uint {
	return uint(len(p.modules))
}

// Inputs returns the set of declared input memories
func (p *Program[W]) Inputs() iter.Iterator[Memory[W]] {
	var inputs []Memory[W]
	//
	for _, m := range p.modules {
		if m, ok := m.(*Memory[W]); ok && m.IsReadOnly() && !m.IsStatic() {
			inputs = append(inputs, *m)
		}
	}
	//
	return iter.NewArrayIterator(inputs)
}

// Outputs returns the set of declared output memories
func (p *Program[W]) Outputs() iter.Iterator[Memory[W]] {
	var outputs []Memory[W]
	//
	for _, m := range p.modules {
		if m, ok := m.(*Memory[W]); ok && m.IsWriteOnly() {
			outputs = append(outputs, *m)
		}
	}
	//
	return iter.NewArrayIterator(outputs)
}

// ============================================================================
// Encoding / Decoding
// ============================================================================

// GobEncode marshals this program.  Modules are held via the Module interface,
// so each is written with a leading tag identifying its concrete kind; the
// concrete types themselves define the encoding of their (unexported) fields.
//
// nolint
func (p *Program[W]) GobEncode() ([]byte, error) {
	var buffer bytes.Buffer
	gobEncoder := gob.NewEncoder(&buffer)
	// Number of modules.
	if err := gobEncoder.Encode(uint16(len(p.modules))); err != nil {
		return nil, err
	}
	// Encode field configuration
	if err := gobEncoder.Encode(p.field); err != nil {
		return nil, err
	}
	// Encode maximum static table height.  This must be carried in the file,
	// since the range / bitwise tables generated downstream depend on it.
	if err := gobEncoder.Encode(p.maxStaticHeight); err != nil {
		return nil, err
	}
	// Each module, prefixed with a tag identifying its concrete type.
	for _, m := range p.modules {
		switch m := m.(type) {
		case *Function[W]:
			if err := gobEncoder.Encode(moduleFunctionTag); err != nil {
				return nil, err
			}
			//
			if err := gobEncoder.Encode(m); err != nil {
				return nil, err
			}
		case *Memory[W]:
			if err := gobEncoder.Encode(moduleMemoryTag); err != nil {
				return nil, err
			}
			//
			if err := gobEncoder.Encode(m); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("cannot encode unknown module \"%s\"", m.Name())
		}
	}
	//
	return buffer.Bytes(), nil
}

// nolint
func (p *Program[W]) GobDecode(data []byte) error {
	var (
		buffer     = bytes.NewBuffer(data)
		gobDecoder = gob.NewDecoder(buffer)
		n          uint16
	)
	// Number of modules.
	if err := gobDecoder.Decode(&n); err != nil {
		return err
	}
	// Decode field config
	if err := gobDecoder.Decode(&p.field); err != nil {
		return err
	}
	// Decode maximum static table height.
	if err := gobDecoder.Decode(&p.maxStaticHeight); err != nil {
		return err
	}
	//
	modules := make([]Module[W], n)
	// Each module, dispatched on its leading tag.
	for i := uint16(0); i < n; i++ {
		var tag uint8
		//
		if err := gobDecoder.Decode(&tag); err != nil {
			return err
		}
		//
		switch tag {
		case moduleFunctionTag:
			var fn Function[W]
			//
			if err := gobDecoder.Decode(&fn); err != nil {
				return err
			}
			//
			modules[i] = &fn
		case moduleMemoryTag:
			var mem Memory[W]
			//
			if err := gobDecoder.Decode(&mem); err != nil {
				return err
			}
			//
			modules[i] = &mem
		default:
			return fmt.Errorf("cannot decode unknown module tag %d", tag)
		}
	}
	//
	p.modules = modules
	//
	return nil
}

// ============================================================================
// Module Environment
// ============================================================================

type moduleEnvironment[W word.Word[W]] struct {
	bandwidth uint
	field     field.Config
	module    uint16
	modules   []Module[W]
}

// Bandwidth returns the desired bandwidth for all instructions.
func (p moduleEnvironment[W]) Bandwidth() uint {
	return p.bandwidth
}

// Name returns the name of the enclosing function.
func (p moduleEnvironment[W]) Name() string {
	return p.modules[p.module].Name()
}

// Field returns the target field
func (p moduleEnvironment[W]) Field() field.Config {
	return p.field
}

// HasRegister checks whether a register with the given name exists and, if
// so, returns its register identifier.  Otherwise, it returns false.
func (p moduleEnvironment[W]) HasModule(name string) util.Option[ModuleId] {
	for i, r := range p.modules {
		if r.Name() == name {
			return util.Some(ModuleId(i))
		}
	}
	// Failed
	return util.None[ModuleId]()
}

// HasRegister checks whether a register with the given name exists and, if
// so, returns its register identifier.  Otherwise, it returns false.
func (p moduleEnvironment[W]) HasRegister(name RegisterName) util.Option[RegisterId] {
	return p.modules[p.module].HasRegister(name)
}

// Module returns information about the given module, or none when the module
// identifier is invalid or refers to a nil descriptor.
func (p moduleEnvironment[W]) Module(id ModuleId) util.Option[bytecode.ModuleInfo] {
	if uint(id) >= uint(len(p.modules)) {
		return util.None[bytecode.ModuleInfo]()
	}

	module := p.modules[id]
	switch module := module.(type) {
	case *Function[W]:
		if module == nil {
			return util.None[bytecode.ModuleInfo]()
		}
	case *Memory[W]:
		if module == nil {
			return util.None[bytecode.ModuleInfo]()
		}
	}

	return util.Some[bytecode.ModuleInfo](module)
}

// Register returns the ith register used in the enclosing module.
func (p moduleEnvironment[W]) Register(id RegisterId) Register[W] {
	return p.modules[p.module].Register(id)
}

// Registers returns the set of registers declared in the enclosing module.
func (p moduleEnvironment[W]) Registers() []Register[W] {
	return p.modules[p.module].Registers()
}

// Width returns the number of registers in the enclosing module.
func (p moduleEnvironment[W]) Width() uint {
	return p.modules[p.module].Width()
}

// ValueOf implementation for the bytecode.Environment interface.  A module
// environment describes a program's static structure and has no notion of a
// register's runtime value, so it always returns None.  Environments used
// within a concrete execution context (e.g. the debugger) override this to
// supply live register values.
func (p moduleEnvironment[W]) ValueOf(id RegisterId) util.Option[W] {
	return util.None[W]()
}

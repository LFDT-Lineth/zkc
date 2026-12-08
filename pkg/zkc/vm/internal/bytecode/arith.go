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
	"fmt"
	"strings"

	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/array"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/word"
)

// NewArith constructs a new arithmetic instruction computing
// "targets = sources[0] op sources[1] op ... op constant".
func NewArith[W word.Word[W]](op Operation, targets []RegisterId, sources []RegisterId, constant W,
	bitwidth uint16) *Arith[W] {
	util.Assert(len(targets) > 0, "missing target register(s)")
	util.Assert(len(sources) > 0 || op == OP_ADD, "missing source register(s)")
	//
	return &Arith[W]{op, constant, sources, targets, bitwidth}
}

// Arith (arithmetic) instruction encodes a wide range of related arithmetic
// operations (e.g. +,-,*) including various bitwise operations.
type Arith[W word.Word[W]] struct {
	Op       Operation
	Constant W
	Source   []RegisterId
	Target   []RegisterId
	// Bitwidth of operands
	Bitwidth uint16
}

// IsUnit returns true if this is a "unit" operation.  That is, an assignment of
// the form "x = y".
func (p *Arith[W]) IsUnit() bool {
	switch p.Op {
	case OP_ADD, OP_SUB:
		return len(p.Source) == 1 && p.Constant.Cmp64(0) == 0
	case OP_MUL:
		return len(p.Source) == 1 && p.Constant.Cmp64(1) == 0
	case OP_CSUB:
		return false
	}
	//
	panic("unknown arithmetic operator")
}

// Uses implementation for Bytecode interface.
func (p *Arith[W]) Uses() []RegisterId {
	return p.Source
}

// Definitions implementation for Bytecode interface.
func (p *Arith[W]) Definitions() []RegisterId {
	return p.Target
}

// Validate implementation for Bytecode interface.
func (p *Arith[W]) Validate(env Environment[W]) ([]error, bool) {
	errors, safe := validateOperands(env, p.Source, p.Target)
	//
	if safe {
		errors = append(errors, validateConcatBitwidth(env, p.Target)...)
	}
	//
	return errors, safe
}

func (p *Arith[W]) String(env Environment[W]) string {
	var (
		builder strings.Builder
		cz      = IsUnusedConstant(p.Op, p.Constant, p.Bitwidth)
		cstr    = fmt.Sprintf("0x%s", p.Constant.Text(16))
		prefix  string
	)
	//
	switch {
	case len(p.Source) == 0:
		prefix = "ldc"
	// A single source and an unused constant is a copy for addition and
	// subtraction (x + 0, x - 0).  For a constant subtraction the constant is
	// the minuend, so 0 - x remains a csub.
	case len(p.Source) == 1 && cz && p.Op != OP_CSUB:
		prefix = "mov"
	default:
		prefix = p.Op.Prefix()
	}
	// left hand side
	builder.WriteString(prefix)
	builder.WriteString(" ")
	builder.WriteString(RegistersToString(array.Reverse(p.Target), env, "::"))
	builder.WriteString(" = ")
	// right hand side
	if p.Op == OP_CSUB {
		builder.WriteString(cstr)
		builder.WriteString(p.Op.Symbol())
		builder.WriteString(RegistersToString(p.Source, env, p.Op.Symbol()))
	} else {
		builder.WriteString(RegistersToString(p.Source, env, p.Op.Symbol()))

		if len(p.Source) == 0 {
			builder.WriteString(cstr)
		} else if !cz {
			builder.WriteString(p.Op.Symbol())
			builder.WriteString(cstr)
		}
	}
	//
	return builder.String()
}

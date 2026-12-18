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
	"math/big"
	"strings"

	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/array"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/word"
)

// MulAddTerm is a single summand of a MulAdd instruction: a constant
// coefficient multiplied by one or two registers.
type MulAddTerm[W word.Word[W]] struct {
	// Coefficient is the constant factor of this term.  Observer that these
	// coefficients are permitted to exceed the given register width.
	Coefficient W
	// Factors are the (one or two) registers multiplied together.
	Factors []RegisterId
}

// MulAdd computes a sum of products and stores the result across its targets:
//
//	targets = c₀·a₀·b₀ + c₁·a₁·b₁ + … + cₙ·aₙ
//
// Each term is a constant coefficient multiplied by one or two registers.  The
// sum is exact (it never wraps), and is destructured across the targets with
// the least-significant target first.
// A sum which does not fit within the combined width of the targets is an error.
type MulAdd[W word.Word[W]] struct {
	// Targets receive the sum, least-significant first.
	Targets []RegisterId
	// Terms being summed.
	Terms []MulAddTerm[W]
}

// NewMulAdd constructs a sum-of-products instruction.
func NewMulAdd[W word.Word[W]](targets []RegisterId, terms []MulAddTerm[W]) *MulAdd[W] {
	util.Assert(len(targets) > 0, "missing target register(s)")
	util.Assert(len(terms) > 0, "missing term(s)")
	//
	for _, t := range terms {
		util.Assert(len(t.Factors) == 1 || len(t.Factors) == 2, "term requires one or two registers")
	}
	//
	return &MulAdd[W]{targets, terms}
}

// Uses implementation for Bytecode interface.
func (p *MulAdd[W]) Uses() []RegisterId {
	var uses []RegisterId
	//
	for _, t := range p.Terms {
		uses = append(uses, t.Factors...)
	}
	//
	return uses
}

// Definitions implementation for Bytecode interface.
func (p *MulAdd[W]) Definitions() []RegisterId {
	return p.Targets
}

// MaxValue returns the largest value this sum of products can produce, or none
// if any register involved is native (and, hence, has no bound).
func (p *MulAdd[W]) MaxValue(regs RegisterMap[W]) util.Option[big.Int] {
	var (
		sum big.Int
		one = big.NewInt(1)
	)
	//
	for _, t := range p.Terms {
		var val = new(big.Int).Set(t.Coefficient.BigInt())
		//
		for _, f := range t.Factors {
			var width = regs.Register(f).Bitwidth()
			//
			if width.IsEmpty() {
				return util.None[big.Int]()
			}
			//
			max := new(big.Int).Lsh(one, width.Unwrap())
			val.Mul(val, max.Sub(max, one))
		}
		//
		sum.Add(&sum, val)
	}
	//
	return util.Some(sum)
}

// SourceBitwidth returns the number of bits required to hold the largest value
// this sum of products can produce, or none if any register involved is
// native.  This is the counterpart of the CalculateAddBitwidth and
// CalculateMulBitwidth functions for arithmetic bytecodes (see
// descriptor/util.go).  It is unrelated to the Bitwidth field of other
// bytecodes (e.g. Arith), which records the width of their operands.
func (p *MulAdd[W]) SourceBitwidth(regs RegisterMap[W]) util.Option[uint] {
	return p.MaxValue(regs).Map(func(val big.Int) uint { return uint(val.BitLen()) })
}

// Validate implementation for Bytecode interface.
func (p *MulAdd[W]) Validate(env Environment[W]) ([]error, bool) {
	errors, safe := validateOperands(env, p.Uses(), p.Targets)
	//
	if !safe {
		return errors, false
	}
	// The sum is destructured across the targets by their widths, so none can
	// be a native register (which has no width).
	for _, target := range p.Targets {
		if env.Register(target).Bitwidth().IsEmpty() {
			return append(errors, fmt.Errorf("sum of products assigns native register")), safe
		}
	}
	//
	errors = append(errors, validateConcatBitwidth(env, p.Targets)...)
	// The sum must be exact, so its largest value must fit the bandwidth.
	if bits := p.SourceBitwidth(env); bits.IsEmpty() {
		errors = append(errors, fmt.Errorf("sum of products over native register"))
	} else if bits.Unwrap() > env.Bandwidth() {
		errors = append(errors, fmt.Errorf("sum of products (u%d) exceeds bandwidth", bits.Unwrap()))
	}
	//
	return errors, safe
}

func (p *MulAdd[W]) String(env Environment[W]) string {
	var builder strings.Builder
	//
	builder.WriteString("muladd ")
	builder.WriteString(RegistersToString(array.Reverse(p.Targets), env, "::"))
	builder.WriteString(" = ")
	//
	for i, t := range p.Terms {
		if i != 0 {
			builder.WriteString(" + ")
		}
		//
		if t.Coefficient.Cmp64(1) != 0 {
			fmt.Fprintf(&builder, "0x%s*", t.Coefficient.Text(16))
		}
		//
		builder.WriteString(RegistersToString(t.Factors, env, "*"))
	}
	//
	return builder.String()
}

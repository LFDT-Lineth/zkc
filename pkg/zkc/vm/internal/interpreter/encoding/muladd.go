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

package encoding

import (
	"math"

	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/bytecode"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/word"
)

// MULADD_NO_FACTOR marks the absent second register of a single-register term
// in a MULADD instruction.
const MULADD_NO_FACTOR uint16 = math.MaxUint16

// ============================================================================
// MULADD (sum of products) instruction.  Format of this instruction is:
//
//	31                                0
//
// +--------+--------+--------+--------+
// |      nterms     |  ntgt  | opcode |
// +-----------------+--------+--------+
// |       tgt1      |       tgt0      |
// +-----------------+-----------------+
// |       f0        |       cid       |
// +-----------------+-----------------+
// |       ...       |       f1        |
// +-----------------+-----------------+
//
// Here, ntgt gives the number of target registers and nterms the number of
// terms.  The targets follow (least-significant first), and then each term as
// a triple: the constant pool identifier of its coefficient (cid) followed by
// its two registers, where the second is MULADD_NO_FACTOR for a term over a
// single register.  All of these operands are u16 and packed two per word.
// Consequently, this instruction has no separate wide form.
// ============================================================================

// MulAdd encodes a sum-of-products bytecode.
func MulAdd[W word.Word[W]](p *bytecode.MulAdd[W], env Environment[W]) []uint32 {
	if len(p.Targets) > math.MaxUint8 {
		panic("too many targets for sum of products")
	} else if len(p.Terms) > math.MaxUint16 {
		panic("too many terms for sum of products")
	}
	//
	var shorts = RegsAsShorts(p.Targets)
	//
	for _, t := range p.Terms {
		var second = MULADD_NO_FACTOR
		//
		if len(t.Factors) == 2 {
			second = t.Factors[1]
		}
		//
		shorts = append(shorts, env.ConstantIndex(t.Coefficient), t.Factors[0], second)
	}
	//
	var codes = []uint32{uint32(len(p.Terms))<<16 | uint32(len(p.Targets))<<8 | MULADD}
	//
	return append(codes, PackShortsIntoCodes(shorts)...)
}

// DecodeMulAdd decodes a sum-of-products instruction, returning iterators over
// its target registers and its terms (three operands per term: coefficient
// pool identifier, then two registers) along with the instruction width.
func DecodeMulAdd(pc uint32, codes []uint32) (targets, terms Operands, n uint32) {
	var (
		ntargets = uint((codes[pc] >> 8) & 0xff)
		nterms   = uint(codes[pc] >> 16)
	)
	//
	targets = NewWideOperands(0, ntargets, codes[pc+1:])
	terms = NewWideOperands(ntargets, 3*nterms, codes[pc+1:])
	n = 1 + NumCodesPackedWide(ntargets+3*nterms)
	//
	return targets, terms, n
}

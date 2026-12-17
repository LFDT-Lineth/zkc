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
	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/bytecode"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/word"
)

// Shift splits a bitwise SHL or SHR instruction into a single WIDE_SHL /
// WIDE_SHR intrinsic operating over the limb vectors of its operands.  Unlike
// AND, OR and XOR — which are bit-position-aligned and therefore split limb-wise
// (see Bitwise) — a shift moves bits across limb boundaries and so cannot be
// decomposed into independent per-limb shifts.  Instead the (possibly
// multi-limb) value, shift amount and result are handed to the corresponding
// wide intrinsic, along with the bitwidth of the instruction.  For example,
// splitting
//
// > x = y << z [u16]      (all u16)
//
// into u8 limbs (x=x1::x0, etc.) yields
//
// > x1;x0 = wide_shl(y1;y0, z1;z0) [u16]
//
// where each operand is the limb vector of the original register (ordered
// most-significant limb first, matching ApplyLimbsMap).  The bitwidth is needed
// since it cannot be recovered from the limb vectors: the target can be
// narrower or wider than the result of the shift (e.g. "(y >> z) as u8" or "(y
// << z) as u32" above).  Thus, the intrinsic masks a left shift to the bitwidth
// and, in either direction, fails when the result does not fit the target —
// exactly as for the original instruction.
func Shift[W word.Word[W]](mapping LimbsMap[W], insn *bytecode.Bitwise[W]) []Bytecode[W] {
	var op bytecode.Operation
	//
	switch insn.Op {
	case bytecode.OP_SHL:
		op = bytecode.WIDE_SHL
	case bytecode.OP_SHR:
		op = bytecode.WIDE_SHR
	default:
		panic("expected shift operation")
	}
	//
	var (
		target = bytecode.NewRegisterVector(ApplyLimbsMap(mapping, insn.Target)...)
		value  = bytecode.NewRegisterVector(ApplyLimbsMap(mapping, insn.Left)...)
		amount = bytecode.NewRegisterVector(ApplyLimbsMap(mapping, insn.Right.AsRegister())...)
		// The original instruction suffices only when no operand is split and,
		// furthermore, its bitwidth fits within the (target) machine word.  The
		// latter can fail even when the former holds, since the bitwidth of the
		// instruction can exceed that of every operand (e.g. "((y as u256) <<
		// z) as u64" for some y:u64).
		unsplit = target.Len == 1 && value.Len == 1 && amount.Len == 1
		narrow  = uint(insn.Bitwidth) <= mapping.BandWidth()
	)
	// Check whether splitting actually required
	if unsplit && narrow {
		// No, splitting not technically required
		return []Bytecode[W]{bytecode.NewBitwise(insn.Op,
			target.Base, value.Base, bytecode.NewRegisterOperand[W](amount.Base), insn.Bitwidth)}
	}
	//
	return []Bytecode[W]{bytecode.NewIntrinsic[W](op,
		// Target operands
		[]bytecode.RegisterVector{target},
		// Source operands
		[]bytecode.Operand[W]{
			bytecode.NewRegisterVectorOperand[W](value),
			bytecode.NewRegisterVectorOperand[W](amount),
		},
		// Operand width
		util.Some(insn.Bitwidth))}
}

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
	"errors"
	"fmt"
	"strings"

	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/word"
)

// Intrinsic performs a built-in operation identified by Op, reading a variable
// number of arguments (Sources) and writing a variable number of returns
// (Targets), where each argument and return is a register vector.  The
// supported operations are:
//
//   - DIV_HINT, which reads exactly two arguments (dividend, divisor) and
//     writes either two returns (quotient, remainder) or three (quotient,
//     remainder, range witness) for a division hint (i.e. as produced by the
//     LowerDivisions transform).  Specifically, quotient = dividend / divisor,
//     remainder = dividend % divisor and witness = divisor - remainder - 1,
//     with correctness validated by subsequent arithmetic checks.  The witness
//     is omitted when those checks compute it themselves (as for a constant
//     divisor).  A zero divisor aborts execution with a division-by-zero
//     error.
//   - WIDE_SHL, which reads exactly two arguments (value, shift amount) and
//     writes exactly one return (result), computing result = (value << shift)
//     masked to the operand bitwidth (i.e. that of the original instruction,
//     which need not be that of either vector).  Execution aborts with a bit
//     overflow if the result does not fit within the target vector.  This
//     mirrors the Bitwise SHL instruction but operates over vectored
//     (multi-limb) operands.
//   - WIDE_SHR, which reads exactly two arguments (value, shift amount) and
//     writes exactly one return (result), computing result = value >> shift.
//     Execution aborts with a bit overflow if the result does not fit within
//     the target vector.  The value is known to fit within the operand
//     bitwidth (a narrowed operand is checked beforehand) and, hence, so does
//     the result.  This mirrors the Bitwise SHR instruction but operates over
//     vectored (multi-limb) operands.
//   - WIDE_DIVMOD, which reads exactly two arguments (dividend, divisor) and
//     writes exactly two returns (quotient, remainder), computing quotient =
//     dividend / divisor and remainder = dividend % divisor.  This mirrors the
//     DIVMOD instruction but operates over vectored (multi-limb) operands.  A
//     zero divisor aborts execution with a division-by-zero error.
type Intrinsic[W word.Word[W]] struct {
	// Op selects the intrinsic operation (e.g. DIV_HINT or WIDE_SHL).
	Op Operation
	// Targets receive the results (returns) written by this intrinsic.
	Targets []RegisterVector
	// Sources are the arguments read by this intrinsic, each either a register
	// vector or a (possibly multi-limb) constant.
	Sources []Operand[W]
	// Bitwidth of the original instruction's operands, which is required for
	// WIDE_SHL / WIDE_SHR and otherwise absent.  This cannot be recovered from
	// the vectors themselves, since an operand which is cast occupies a
	// register of a different width (see Bitwise).
	Bitwidth util.Option[uint16]
}

// NewIntrinsic constructs an intrinsic instruction performing the given operation
// op (e.g. DIV_HINT) which reads the given source (argument) operands and
// writes the given target (return) register vectors.
func NewIntrinsic[W word.Word[W]](op Operation, targets []RegisterVector, sources []Operand[W],
	bitwidth util.Option[uint16]) *Intrinsic[W] {
	// Check precondition
	switch op {
	case DIV_HINT, WIDE_DIVMOD:
		util.Assert(bitwidth.IsEmpty(), "intrinsic does not support operand bitwidth")
	case WIDE_SHL, WIDE_SHR:
		util.Assert(bitwidth.HasValue(), "intrinsic requires operand bitwidth")
	default:
		panic("unknown intrinsic operation")
	}
	//
	return &Intrinsic[W]{Op: op, Targets: targets, Sources: sources, Bitwidth: bitwidth}
}

// Uses implementation for Bytecode interface.
func (p *Intrinsic[W]) Uses() []RegisterId {
	var uses []RegisterId
	//
	for _, s := range p.Sources {
		if s.IsRegisterVector() {
			uses = append(uses, s.AsRegisters()...)
		}
	}
	//
	return uses
}

// Definitions implementation for Bytecode interface.
func (p *Intrinsic[W]) Definitions() []RegisterId {
	var defs []RegisterId
	//
	for _, t := range p.Targets {
		defs = append(defs, t.Registers()...)
	}
	//
	return defs
}

// Validate implementation for Bytecode interface.  This checks that the number
// of arguments and returns matches what the selected operation expects.
func (p *Intrinsic[W]) Validate(env Environment[W]) ([]error, bool) {
	var (
		extras     []error
		errs, safe = validateOperands(env, p.Uses(), p.Definitions())
	)
	// NOTE: Intrinsic does not need to validate its target/source vectors since
	// these are never actually translated as concatenations.
	//
	// A constant operand is a single value held as one or more limbs.  A value
	// wider than the machine word is a run of limbs, each as wide as the word's
	// bandwidth, with the most significant limb first.
	for _, s := range p.Sources {
		if s.IsConstant() && len(s.AsConstants()) == 0 {
			errs = append(errs, fmt.Errorf("empty constant operand"))
		}
	}
	// Bitwidth validation
	switch p.Op {
	case DIV_HINT, WIDE_DIVMOD:
		if p.Bitwidth.HasValue() {
			extras = append(extras, fmt.Errorf("unexpected bitwidth (found %d)", p.Bitwidth.Unwrap()))
		}
	case WIDE_SHL, WIDE_SHR:
		if p.Bitwidth.IsEmpty() {
			extras = append(extras, errors.New("expected bitwidth"))
		}
	default:
		// Ignore, caught below
	}
	// Operation-specific validation
	switch p.Op {
	case DIV_HINT:
		if len(p.Sources) != 2 {
			extras = append(extras, fmt.Errorf("div hint expects 2 arguments (found %d)", len(p.Sources)))
		}
		//
		if len(p.Targets) != 2 && len(p.Targets) != 3 {
			extras = append(extras, fmt.Errorf("div hint expects 2 or 3 returns (found %d)", len(p.Targets)))
		}
	case WIDE_SHL:
		if len(p.Sources) != 2 {
			extras = append(extras, fmt.Errorf("wide shl hint expects 2 arguments (found %d)", len(p.Sources)))
		}
		//
		if len(p.Targets) != 1 {
			extras = append(extras, fmt.Errorf("wide shl hint expects 1 return (found %d)", len(p.Targets)))
		}
	case WIDE_SHR:
		if len(p.Sources) != 2 {
			extras = append(extras, fmt.Errorf("wide shr hint expects 2 arguments (found %d)", len(p.Sources)))
		}
		//
		if len(p.Targets) != 1 {
			extras = append(extras, fmt.Errorf("wide shr hint expects 1 return (found %d)", len(p.Targets)))
		}
	case WIDE_DIVMOD:
		if len(p.Sources) != 2 {
			extras = append(extras, fmt.Errorf("wide divmod hint expects 2 arguments (found %d)", len(p.Sources)))
		}
		//
		if len(p.Targets) != 2 {
			extras = append(extras, fmt.Errorf("wide divmod hint expects 2 returns (found %d)", len(p.Targets)))
		}
	default:
		extras = append(extras, fmt.Errorf("unsupported hint operation (%d)", p.Op))
	}
	// Update safety information
	safe = safe && len(extras) == 0
	// Include extras
	return append(errs, extras...), safe
}

func (p *Intrinsic[W]) String(env Environment[W]) string {
	var (
		name    = intrinsicName(p.Op)
		targets = registerVectorsToString(p.Targets, env, ",")
		sources strings.Builder
	)
	//
	for i, s := range p.Sources {
		if i != 0 {
			sources.WriteString(", ")
		}
		//
		sources.WriteString(s.String(env))
	}
	//
	if p.Bitwidth.HasValue() {
		return fmt.Sprintf("%s = hint:%s(%s) [u%d]", targets, name, sources.String(), p.Bitwidth.Unwrap())
	}
	//
	return fmt.Sprintf("%s = hint:%s(%s)", targets, name, sources.String())
}

// intrinsicName returns a human-readable name for the given hint operation op.
// Currently only DIV_HINT, WIDE_SHL, WIDE_SHR and WIDE_DIVMOD are
// supported; any other operation panics.
func intrinsicName(op Operation) string {
	switch op {
	case DIV_HINT:
		return "divrem"
	case WIDE_SHL:
		return "shl"
	case WIDE_SHR:
		return "shr"
	case WIDE_DIVMOD:
		return "divmod"
	default:
		panic("unsupported operation")
	}
}

// registerVectorsToString formats a slice of register vectors, joining their individual
// representations with the given separator.
func registerVectorsToString[W word.Word[W]](vecs []RegisterVector, env Environment[W], separator string) string {
	var builder strings.Builder
	//
	for i, v := range vecs {
		if i != 0 {
			builder.WriteString(separator)
		}
		//
		builder.WriteString(RegisterVectorToString(v, env))
	}
	//
	return builder.String()
}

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
package codegen

import (
	"fmt"
	"slices"

	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/array"
	"github.com/LFDT-Lineth/zkc/pkg/util/field"
	"github.com/LFDT-Lineth/zkc/pkg/util/source"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/compiler/ast/data"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/compiler/ast/decl"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/compiler/ast/expr"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/compiler/ast/lval"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/compiler/ast/stmt"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/compiler/ast/symbol"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/compiler/ast/variable"
	zkc_util "github.com/LFDT-Lineth/zkc/pkg/zkc/util"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm"
)

// RegisterId is the register identifier used throughout codegen.  It is the
// bytecode-layer RegisterId, so compiled instructions need no register-type
// conversion.
type RegisterId = vm.RegisterId

// Operand represents either a register operand, or a constant operand.
type Operand[W vm.Word[W]] = vm.Operand[W]

// RegisterPacket represents sets of registers defining a single target operand (e.g. x,
// x::y, x::y::z).  Note that variables are stored in little endian form, hence
// [x,y] == y::x, etc.
type RegisterPacket []RegisterId

// StmtCompiler provides a working environment for compiling individual statements
// within a given function.  For example, it provides the ability to allocate
// new temporary registers as required.
type StmtCompiler struct {
	components  []Declaration
	variables   []VariableDescriptor
	registers   []vm.Register[vm.Uint]
	environment data.ResolvedEnvironment
	field       field.Config
	srcmaps     source.Maps[any]
	errors      []source.SyntaxError
	// verbose retains printf output (suppressed by default)
	verbose bool
}

// Compile a given statement at a give PC position under a given mapping from
// source-level declarations to bytecode module identifiers.
func (p *StmtCompiler) compileStatement(pc uint, mapping []uint, s Stmt) BytecodeVector {
	var insns []Bytecode
	//
	switch s := s.(type) {
	case *stmt.Assign[symbol.Resolved]:
		insns = p.compileAssignment(mapping, s.Targets, s.Source)
	case *stmt.IfGoto[symbol.Resolved]:
		return p.compileCondition(pc, s.Cond, mapping, s.Target)
	case *stmt.Dispatch[symbol.Resolved]:
		return p.compileDispatch(s, mapping)
	case *stmt.Goto[symbol.Resolved]:
		return vm.NewBytecodeVector(vm.Jump[vm.Uint](vm.Address(s.Target)))
	case *stmt.Fail[symbol.Resolved]:
		return p.compileFail(mapping, s.Chunks, s.Arguments)
	case *stmt.Printf[symbol.Resolved]:
		if p.verbose {
			insns = p.compilePrintf(mapping, s.Chunks, s.Arguments)
		}
	case *stmt.NeverCall[symbol.Resolved]:
		return p.compileNeverCall(mapping, s.Name, s.Args)
	case *stmt.Done[symbol.Resolved]:
		return vm.NewBytecodeVector(vm.Done[vm.Uint]())
	case *stmt.Return[symbol.Resolved]:
		return vm.NewBytecodeVector(vm.Return[vm.Uint]())
	default:
		panic("unknown statement encountered")
	}
	// Ensure vector is terminated.  Only assignments and printfs reach this
	// point, and neither ever ends in a Jmp / Ret / Fail, so the fall-through
	// into the following statement must be made explicit (as Vectorize requires,
	// and bytecode.Vector.Validate enforces).  Observe that pc+1 is always in
	// bounds, since the final statement of a function is always a return.
	insns = append(insns, vm.Jump[vm.Uint](vm.Address(pc+1)))
	// Done
	return vm.NewBytecodeVector(insns...)
}

func (p *StmtCompiler) compileAssignment(mapping []uint, lhs []LVal, rhs Expr) []Bytecode {
	var (
		insns, pre, post []Bytecode
		targets          []RegisterPacket
	)
	// Special case for memory writes
	if p.isMemoryWrite(lhs) {
		return p.compileMemoryWrite(mapping, lhs[0].(*lval.MemAccess[symbol.Resolved]), rhs)
	}
	// Consider right-hand side
	switch rhs := rhs.(type) {
	case *expr.TupleInitialiser[symbol.Resolved]:
		util.Assert(len(lhs) == len(rhs.Exprs), "misaligned assignment")
		//
		for i := range lhs {
			insns = append(insns, p.compileAssignment(mapping, lhs[i:i+1], rhs.Exprs[i])...)
		}
		//
		return insns
	default:
		targets, pre, post = p.mapLValsToRegisters(mapping, lhs)
		insns = p.compileRootExprs(rhs, mapping, targets...)
	}
	//
	return append(pre, append(insns, post...)...)
}

func (p *StmtCompiler) isMemoryWrite(lhs []LVal) bool {
	if len(lhs) == 1 {
		_, ok := lhs[0].(*lval.MemAccess[symbol.Resolved])
		//
		return ok
	}
	//
	return false
}

func (p *StmtCompiler) compileMemoryWrite(mapping []uint, lv *lval.MemAccess[symbol.Resolved], rhs Expr) []Bytecode {
	var (
		ext = p.components[lv.Name.Index].(*decl.ResolvedMemory)
		// extract memory id
		id = mapping[lv.Name.Index]
		//
		addressLines, pre = p.compileNonUniformArgs(mapping, lv.Args...)
		// Allocate data lines
		targets, post = p.compileMemoryWriteRhs(mapping, ext.Data, rhs)
		//
		insns = append(pre, post...)
	)
	// Sanity check
	util.Assert(ext.IsWriteable(), "unwritable memory \"%s\" encountered", ext.Name())
	// Emit the write bytecode.  The memory kind is resolved from the
	// environment at encode time.
	return append(insns, vm.MemWrite[vm.Uint](uint16(id), addressLines, targets))
}

func (p *StmtCompiler) compileMemoryWriteRhs(mapping []uint, lhs []variable.Descriptor[symbol.Resolved],
	rhs Expr) ([]vm.RegisterId, []Bytecode) {
	var (
		targets []vm.RegisterId
		insns   []Bytecode
	)
	//
	switch rhs := rhs.(type) {
	case *expr.TupleInitialiser[symbol.Resolved]:
		util.Assert(len(lhs) == len(rhs.Exprs), "misaligned assignment")
		//
		for i := range lhs {
			ith_regs, ith_insns := p.compileMemoryWriteRhs(mapping, lhs[i:i+1], rhs.Exprs[i])
			targets = append(targets, ith_regs...)
			insns = append(insns, ith_insns...)
		}
		//
	default:
		//
		if la, bs := p.asLocalAccess(rhs); la.HasValue() {
			return append(targets, la.Unwrap()), bs
		}
		// Allocate data lines
		targets = array.Map(lhs, func(_ uint, v VariableDescriptor) RegisterId {
			return p.allocate(data.BitWidthOf(v.DataType, p.environment))
		})
		//
		packets := array.Map(targets, func(_ uint, r RegisterId) RegisterPacket {
			return []RegisterId{r}
		})
		//
		insns = p.compileRootExprs(rhs, mapping, packets...)
	}
	//
	return targets, insns
}

// Map lvals down to their corresponding registers.  For example, consider the
// following:
//
// > struct tmp { x u32, y u32 }
// > ...
// > var t tmp
// > tmp = f(...)
//
// In this case, we want to "compile out" the struct, so we end up with this:
//
// > var tmp$x, tmp$y u32
// >
// > tmp$x, tmp$y = f(...)
//
// Here, we have compiled out variable tmp into two registers, one for each
// field.
func (p *StmtCompiler) mapLValsToRegisters(mapping []uint, lvals []LVal) ([]RegisterPacket, []Bytecode, []Bytecode) {
	var (
		regs                []RegisterPacket
		preInsns, postInsns []Bytecode
	)
	//
	for _, lv := range lvals {
		lvRegs, pre, post := p.mapLValToRegisters(mapping, lv)
		//
		regs = append(regs, lvRegs...)
		preInsns = append(preInsns, pre...)
		postInsns = append(postInsns, post...)
	}
	//
	return regs, preInsns, postInsns
}

func (p *StmtCompiler) mapLValToRegisters(mapping []uint, lv LVal) ([]RegisterPacket, []Bytecode, []Bytecode) {
	var packets []RegisterPacket
	//
	switch lv := lv.(type) {
	case *lval.Discard[symbol.Resolved]:
		// Map discard directly
		return append(packets, []vm.RegisterId{vm.DISCARD}), nil, nil
	case *lval.Variable[symbol.Resolved]:
		// Map variable ids into register ids
		var ids = array.Map(lv.Ids, func(_ uint, id variable.Id) vm.RegisterId {
			return util.Cast[RegisterId](id)
		})
		// reverse ids into little endian order
		return append(packets, array.Reverse(ids)), nil, nil
	case *lval.MemAccess[symbol.Resolved]:
		var (
			ext = p.components[lv.Name.Index].(*decl.ResolvedMemory)
			// Determine vm module identifier
			id = mapping[lv.Name.Index]
			// Allocate data lines
			dataLines = array.Map(ext.Data, func(_ uint, v VariableDescriptor) RegisterId {
				return p.allocate(data.BitWidthOf(v.DataType, p.environment))
			})
			// Map to packets
			packets = array.Map(dataLines, func(_ uint, r RegisterId) RegisterPacket {
				return []RegisterId{r}
			})
			//
			addressLines, pre = p.compileNonUniformArgs(mapping, lv.Args...)
		)
		// Sanity check
		util.Assert(ext.IsWriteable(), "unwritable memory \"%s\" encountered", ext.Name())
		// Emit the write bytecode.  The memory kind is resolved from the
		// environment at encode time; any outgoing cast checks on the data
		// lines are inserted later by the check-cast pass.
		return packets, pre, []Bytecode{vm.MemWrite[vm.Uint](uint16(id), addressLines, dataLines)}
	default:
		panic("unknown lval encountered")
	}
}

func (p *StmtCompiler) compilePrintf(mapping []uint, chunks []stmt.FormattedChunk, args []Expr,
) []Bytecode {
	nchunks, sources, insns := p.compileFormattedChunks(mapping, chunks, args)
	//
	return append(insns, vm.Debug[vm.Uint](nchunks, sources))
}

func (p *StmtCompiler) compileFail(mapping []uint, chunks []stmt.FormattedChunk, args []Expr,
) BytecodeVector {
	//
	nchunks, sources, insns := p.compileFormattedChunks(mapping, chunks, args)
	//
	insns = append(insns, vm.Fail[vm.Uint](nchunks, sources))
	//
	return vm.NewBytecodeVector(insns...)
}

func (p *StmtCompiler) compileNeverCall(mapping []uint, name symbol.Resolved, args []Expr) BytecodeVector {
	var (
		// Determine vm module identifier
		id = vm.ModuleId(mapping[name.Index])
	)
	// Compile arguments
	arguments, insns := p.compileNonUniformArgs(mapping, args...)
	// Append function call
	insns = append(insns, vm.NeverCall[vm.Uint](id, arguments, nil))
	// Done
	return vm.NewBytecodeVector(insns...)
}

// compileFormattedChunks compiles each argument expression into a temporary
// register and pairs it with the corresponding format chunk.  Chunks without a
// format directive are passed through unchanged with an unused argument
// register.  Returns the resulting chunk list together with the
// micro-instructions needed to evaluate the arguments.
func (p *StmtCompiler) compileFormattedChunks(mapping []uint, chunks []stmt.FormattedChunk, args []Expr,
) ([]vm.FormattedChunk, []vm.RegisterId, []Bytecode) {
	var (
		nchunks     []vm.FormattedChunk
		regs, insns = p.compileNonUniformArgs(mapping, args...)
		index       uint
	)
	//
	for _, chunk := range chunks {
		if chunk.Format.HasFormat() {
			nchunks = append(nchunks, vm.NewFormattedChunk(chunk.Text, chunk.Format))
			//
			index++
		} else {
			nchunks = append(nchunks, vm.NewFormattedChunk(chunk.Text, zkc_util.EMPTY_FORMAT))
		}
	}
	//
	return nchunks, regs, insns
}

func (p *StmtCompiler) compileCondition(pc uint, e Condition, mapping []uint, target uint,
) BytecodeVector {
	switch e := e.(type) {
	case *expr.Cmp[symbol.Resolved]:
		var (
			leftWidth     = data.BitWidthOf(e.Left.Type(), p.environment)
			rightWidth    = data.BitWidthOf(e.Right.Type(), p.environment)
			left, lInsns  = p.compileOperand(e.Left, leftWidth, mapping)
			right, rInsns = p.compileOperand(e.Right, rightWidth, mapping)
			op, l, r      = p.normaliseComparison(e, left, right)
		)
		//
		insns := append(lInsns, rInsns...)
		insns = append(insns, vm.SkipIf(vm.Cond(op), 1, l, r))
		insns = append(insns, vm.Jump[vm.Uint](vm.Address(pc+1)))
		insns = append(insns, vm.Jump[vm.Uint](vm.Address(target)))
		//
		return vm.NewBytecodeVector(insns...)
	default:
		panic("unknown condition encountered")
	}
}

func (p *StmtCompiler) normaliseComparison(e *expr.Cmp[symbol.Resolved], lhs, rhs Operand[vm.Uint],
) (expr.CmpOp, RegisterId, Operand[vm.Uint]) {
	//
	if lhs.IsConstant() && rhs.IsConstant() {
		// This should not be permitted
		p.errors = append(p.errors, p.srcmaps.SyntaxErrors(e, "cannot compare constants")...)
		// Dummy result (compilation aborts on the error reported above)
		return e.Operator, RegisterId(0), rhs
	} else if rhs.IsConstant() {
		// Easy case
		return e.Operator, lhs.AsRegister(), rhs
	}
	// Harder case --- flip comparator
	return e.Operator.Flip(), rhs.AsRegister(), lhs
}

// compileDispatch compiles a multiway dispatch into a single vector
// instruction.  The discriminant is evaluated into a register, then a
// MultiwaySkip selects between a jump table laid out immediately after it: the
// default jump (reached on no match) followed by one jump per branch.  Every
// label of branch i therefore skips by i+1 to land on that branch's jump.
func (p *StmtCompiler) compileDispatch(s *stmt.Dispatch[symbol.Resolved], mapping []uint) BytecodeVector {
	// Evaluate the discriminant into a single register.
	sources, insns := p.compileNonUniformArgs(mapping, s.Discriminant)
	source := sources[0]
	// Build the dispatch table from the (constant) case labels.
	var cases []vm.SwitchCase[vm.Uint]
	//
	for i, branch := range s.Branches {
		for _, label := range branch.Labels {
			value := p.evalConstant(label)
			// The multiway skip compares against a uint64 immediate.
			if !value.FitsWithin(64) {
				p.errors = append(p.errors,
					p.srcmaps.SyntaxErrors(label, "switch value too large for multiway dispatch")...)
				//
				continue
			}
			//
			cases = append(cases, vm.SwitchCase[vm.Uint]{
				Value: vm.Const64[vm.Uint](value.Uint64()), Skip: uint16(i + 1)})
		}
	}
	// Emit the dispatch followed by its jump table (default first).
	insns = append(insns, vm.Switch(source, cases))
	insns = append(insns, vm.Jump[vm.Uint](vm.Address(s.DefaultTarget)))
	//
	for _, branch := range s.Branches {
		insns = append(insns, vm.Jump[vm.Uint](vm.Address(branch.Target)))
	}
	//
	return vm.NewBytecodeVector(insns...)
}

func (p *StmtCompiler) compileRootExprs(e Expr, mapping []uint, targets ...RegisterPacket) []Bytecode {
	switch e := e.(type) {
	case *expr.DivMod[symbol.Resolved]:
		return destructMultiway(p, e, mapping, targets, p.compileDivMod)
	case *expr.ExternAccess[symbol.Resolved]:
		//
		switch ext := p.components[e.Name.Index].(type) {
		case *decl.ResolvedConstant:
			// fall through
		case *decl.ResolvedMemory:
			if !ext.IsReadable() {
				panic(fmt.Sprintf("unreadable memory \"%s\" encountered", e.Name.String()))
			}
			//
			return destructMultiway(p, e, mapping, targets, p.compileMemoryRead)
		case *decl.ResolvedFunction:
			// Calls to #[debug] functions are elided unless verbose mode is
			// enabled, exactly as printf statements are.  Such functions are
			// elided as well.  Note that they cannot return values or
			// write memories (enforced by validate.DebugFunctions).
			if !p.verbose && slices.Contains(ext.Annotations(), "debug") {
				return nil
			}
			//
			return destructMultiway(p, e, mapping, targets, p.compileFunctionCall)
		default:
			panic(fmt.Sprintf("unknown symbol \"%s\" encountered", e.Name.String()))
		}
	}
	// unit expression
	if len(targets) != 1 {
		panic(fmt.Sprintf("unit expression cannot have %d targets", len(targets)))
	}
	//
	return p.compileRootExpr(e, mapping, targets[0])
}

// A root expression is one which arises from a "concrete" target.  For example,
// "e" is a root expression in "x = e", and also "x = 1 + f(e)".  But, e is not
// a root expression in "x = 1 + e".
func (p *StmtCompiler) compileRootExpr(e Expr, mapping []uint, targets RegisterPacket) []Bytecode {
	var bitwidth = data.BitWidthOf(e.Type(), p.environment)
	//
	return p.compileExpr(e, bitwidth, mapping, targets)
}

func (p *StmtCompiler) compileExpr(e Expr, bitwidth util.Option[uint], mapping []uint, targets RegisterPacket,
) []Bytecode {
	//
	switch e := e.(type) {
	case *expr.Add[symbol.Resolved]:
		if p.isFieldOperation(targets) {
			return p.compileFieldAdd(e.Exprs, mapping, targets[0])
		} else {
			return p.compileIntAdd(e.Exprs, bitwidth.Unwrap(), mapping, targets)
		}
	case *expr.Cast[symbol.Resolved]:
		return p.compileCast(e, bitwidth, mapping, targets)
	case *expr.Concat[symbol.Resolved]:
		return p.compileConcat(e.Exprs, mapping, targets, bitwidth)
	case *expr.BitwiseAnd[symbol.Resolved]:
		return destructUnit(p, e.Exprs, bitwidth.Unwrap(), mapping, targets, p.compileBitwiseAnd)
	case *expr.Const[symbol.Resolved]:
		var c vm.Uint
		//
		if p.isFieldOperation(targets) {
			return p.compileFieldConst(c.SetBigInt(e.Constant()), mapping, targets[0])
		} else {
			return p.compileIntConst(c.SetBigInt(e.Constant()), mapping, targets, bitwidth.Unwrap())
		}
	case *expr.ExternAccess[symbol.Resolved]:
		//
		if _, ok := p.components[e.Name.Index].(*decl.ResolvedConstant); ok {
			return p.compileIntConst(p.evalConstant(e), mapping, targets, bitwidth.Unwrap())
		}
		// memory access or function call
		return p.compileRootExprs(e, mapping, targets)
	case *expr.LocalAccess[symbol.Resolved]:
		if p.isFieldOperation(targets) {
			return p.compileFieldAccess(e, mapping, targets[0])
		} else {
			return p.compileLocalAccess(e, mapping, targets, bitwidth)
		}
	case *expr.ArrayAccess[symbol.Resolved]:
		return p.compileArrayAccess(e, mapping, targets)
	case *expr.Mul[symbol.Resolved]:
		if p.isFieldOperation(targets) {
			return p.compileFieldMul(e.Exprs, mapping, targets[0])
		} else {
			return p.compileIntMul(e.Exprs, bitwidth.Unwrap(), mapping, targets)
		}
	case *expr.BitwiseNot[symbol.Resolved]:
		return destructUnit(p, e, bitwidth.Unwrap(), mapping, targets, p.compileBitwiseNot)
	case *expr.BitwiseOr[symbol.Resolved]:
		return destructUnit(p, e.Exprs, bitwidth.Unwrap(), mapping, targets, p.compileBitwiseOr)
	case *expr.Div[symbol.Resolved]:
		return destructUnit(p, e.Exprs, bitwidth.Unwrap(), mapping, targets, p.compileIntDiv)
	case *expr.Rem[symbol.Resolved]:
		return destructUnit(p, e.Exprs, bitwidth.Unwrap(), mapping, targets, p.compileIntRem)
	case *expr.Shl[symbol.Resolved]:
		return destructUnit(p, e.Exprs, bitwidth.Unwrap(), mapping, targets, p.compileBitwiseShl)
	case *expr.Shr[symbol.Resolved]:
		return destructUnit(p, e.Exprs, bitwidth.Unwrap(), mapping, targets, p.compileBitwiseShr)
	case *expr.Sub[symbol.Resolved]:
		if p.isFieldOperation(targets) {
			return p.compileFieldSub(e.Exprs, mapping, targets[0])
		} else {
			return p.compileIntSub(e.Exprs, bitwidth.Unwrap(), mapping, targets)
		}
	case *expr.Xor[symbol.Resolved]:
		return destructUnit(p, e.Exprs, bitwidth.Unwrap(), mapping, targets, p.compileBitwiseXor)
	case *expr.Ternary[symbol.Resolved]:
		return p.compileTernary(e, bitwidth, mapping, targets)
	default:
		panic("unknown expression encountered")
	}
}

// UnitTranslator is for unit instructions which cannot target a vector
// instruction.
type UnitTranslator[T any] = func(T, uint, []uint, RegisterId) []Bytecode

// MultiTranslator is for multi-way instructions which cannot target a vector
// instruction.
type MultiTranslator[T any] = func(T, []uint, []RegisterId) []Bytecode

// Wrap a translator for a unit instruction which cannot target vectors (for
// whatever reason).  Essentially, this allocates fresh registers as required to
// handle any destructs encountered.
func destructUnit[T any](p *StmtCompiler, args T, bitwidth uint, mapping []uint, targets []vm.RegisterId,
	fn UnitTranslator[T]) []Bytecode {
	// Check for non-vector situation
	if len(targets) == 1 {
		return fn(args, bitwidth, mapping, targets[0])
	}
	// Allocate temporary
	tmp := p.allocate(util.Some(bitwidth))
	// Translate expression
	insns := fn(args, bitwidth, mapping, tmp)
	// Cast bitwidth to uint16
	bw16 := util.Cast[uint16](bitwidth)
	// Generate destruct
	return append(insns, vm.AddVec[vm.Uint](targets, []RegisterId{tmp}, bw16))
}

func destructMultiway[T Expr](p *StmtCompiler, rhs T, mapping []uint, targets []RegisterPacket, fn MultiTranslator[T],
) []Bytecode {
	var (
		tmps = make([]RegisterId, len(targets))
		bws  = make([]util.Option[uint], len(targets))
	)
	//
	for i, v := range targets {
		// NOTE: a singleton target may be the DISCARD pseudo register, which
		// backs no actual register and hence has no bitwidth.
		if len(v) == 1 {
			tmps[i] = v[0]
		} else {
			// Allocate temporary
			bws[i] = p.bitwidthOf(v...)
			tmps[i] = p.allocate(bws[i])
		}
	}
	// Translate expression
	insns := fn(rhs, mapping, tmps)
	//  Generate destruct(s)
	for i, v := range targets {
		if len(v) != 1 {
			insns = append(insns, vm.AddVec[vm.Uint](v, []RegisterId{tmps[i]}, util.Cast[uint16](bws[i].Unwrap())))
		}
	}
	//
	return insns
}

// check whether this is a field operation, or not.
func (p *StmtCompiler) isFieldOperation(targets []vm.RegisterId) bool {
	for _, r := range targets {
		if p.registers[r].IsNative() {
			return true
		}
	}

	return false
}

func (p *StmtCompiler) compileTernary(e *expr.Ternary[symbol.Resolved], bitwidth util.Option[uint], mapping []uint,
	target []vm.RegisterId) []Bytecode {
	//
	var (
		cmp = e.Cond.(*expr.Cmp[symbol.Resolved])
		// Determine size of left+right operands
		leftWidth  = data.BitWidthOf(cmp.Left.Type(), p.environment)
		rightWidth = data.BitWidthOf(cmp.Right.Type(), p.environment)
		// Lazily compile both arms — their instructions are placed inside the
		// conditionally-skipped regions below, so only the taken arm runs.
		trueInsns  = p.compileExpr(e.IfTrue, bitwidth, mapping, target)
		falseInsns = p.compileExpr(e.IfFalse, bitwidth, mapping, target)
		// Evaluate condition operands (always runs).
		left, lInsns  = p.compileOperand(cmp.Left, leftWidth, mapping)
		right, rInsns = p.compileOperand(cmp.Right, rightWidth, mapping)
		op, l, r      = p.normaliseComparison(cmp, left, right)
	)
	//condRegs, condInsns := p.compileNonUniformArgs(mapping, cmp.Left, cmp.Right)
	// Selection sequence (counts are in bytecodes, since the arms are already
	// lowered):
	//   condInsns                                  always
	//   skip_if(cond, lhs, rhs, |falseInsns|+1)    if TRUE skip false arm + skip
	//   falseInsns                                 (skipped on TRUE)
	//   skip(|trueInsns|)                          jump past true arm
	//   trueInsns                                  (skipped on FALSE)
	insns := append(lInsns, rInsns...)
	insns = append(insns, vm.SkipIf(vm.Cond(op), uint16(len(falseInsns)+1), l, r))
	insns = append(insns, falseInsns...)
	insns = append(insns, vm.Skip[vm.Uint](uint16(len(trueInsns))))
	//
	return append(insns, trueInsns...)
}

func (p *StmtCompiler) compileCast(e *expr.Cast[symbol.Resolved], bitwidth util.Option[uint], mapping []uint,
	targets []vm.RegisterId) []Bytecode {
	var (
		e_bitwidth = data.BitWidthOf(e.Expr.Type(), p.environment)
	)
	//
	switch {
	case bitwidth.IsEmpty() && e_bitwidth.IsEmpty():
		// 𝔽 → 𝔽 (no-op cast): compile the source directly into the native target.
		return p.compileExpr(e.Expr, bitwidth, mapping, targets)
	case bitwidth.IsEmpty():
		// uint→𝔽: assemble the source limbs and reduce modulo P.
		source, insns := p.compileUniformArgs(e_bitwidth, mapping, e.Expr)
		return append(insns, vm.UintToField[vm.Uint](targets[0], source))
	case e_bitwidth.IsEmpty():
		// 𝔽→uint: extract the canonical representative into the target limbs.
		source, insns := p.compileUniformArgs(util.None[uint](), mapping, e.Expr)
		return append(insns, vm.FieldToUint[vm.Uint](targets, source[0]))
	case e_bitwidth.Unwrap() <= bitwidth.Unwrap():
		// uint upcast
		return p.compileExpr(e.Expr, e_bitwidth, mapping, targets)
	default:
		var (
			bytecodes = p.compileRootExpr(e.Expr, mapping, targets)
			casts     = p.checkCast(targets, bitwidth, e_bitwidth)
		)
		// uint downcast (of some kind).
		return append(bytecodes, casts...)
	}
}

func (p *StmtCompiler) compileIntConst(c vm.Uint, _ []uint, targets []vm.RegisterId, bitwidth uint,
) []Bytecode {
	//
	return []Bytecode{vm.AddVecConst(targets, nil, c, util.Cast[uint16](bitwidth))}
}

func (p *StmtCompiler) compileFieldConst(c vm.Uint, _ []uint, target RegisterId,
) []Bytecode {
	//
	return []Bytecode{vm.AddModP(target, nil, c)}
}

func (p *StmtCompiler) compileConcat(args []Expr, mapping []uint, targets []vm.RegisterId,
	bitwidth util.Option[uint]) []Bytecode {
	var nargs []Expr
	//
	nargs = append(nargs, args...)
	// Compile arguments
	sources, insns := p.compileNonUniformArgs(mapping, nargs...)
	// Reverse sources (as concatenation requires them in little endian order)
	sources = array.Reverse(sources)
	// Done
	return append(insns, vm.AssignV[vm.Uint](targets, util.Cast[uint16](bitwidth.Unwrap()), sources...))
}

func (p *StmtCompiler) compileIntAdd(args []Expr, bitwidth uint, mapping []uint, targets []vm.RegisterId) []Bytecode {
	//
	var (
		constant vm.Uint
		nargs    []Expr
		bw16     = util.Cast[uint16](bitwidth)
	)
	//
	for _, e := range args {
		var overflow bool
		//
		if c, ok := p.asConstant(e); ok {
			constant, overflow = constant.Add(c)
		} else {
			nargs = append(nargs, e)
		}
		// NOTE: this error should be caught and reported earlier in the
		// pipeline.
		if overflow || !constant.FitsWithin(bitwidth) {
			panic("arithmetic overflow")
		}
	}
	// Compile arguments
	sources, insns := p.compileUniformArgs(util.Some(bitwidth), mapping, nargs...)
	// Done
	return append(insns, vm.AddVecConst(targets, sources, constant, bw16))
}

func (p *StmtCompiler) compileFieldAdd(args []Expr, mapping []uint, target RegisterId) []Bytecode {
	//
	var (
		constant vm.Uint
		nargs    []Expr
		modulus  vm.Uint
	)
	//
	modulus = modulus.SetBigInt(p.field.Modulus())
	//
	for _, e := range args {
		if c, ok := p.asConstant(e); ok {
			constant = constant.AddMod(c, modulus)
		} else {
			nargs = append(nargs, e)
		}
	}
	// Compile arguments
	sources, insns := p.compileUniformArgs(util.None[uint](), mapping, nargs...)
	// Done
	return append(insns, vm.AddModP(target, sources, constant))
}

func (p *StmtCompiler) compileFunctionCall(e *expr.ExternAccess[symbol.Resolved], mapping []uint,
	returns []RegisterId) []Bytecode {
	var (
		// Determine vm module identifier
		id = vm.ModuleId(mapping[e.Name.Index])
	)
	// Compile arguments
	arguments, insns := p.compileNonUniformArgs(mapping, e.Args...)

	return append(insns, vm.Call[vm.Uint](id, arguments, returns))
}

func (p *StmtCompiler) compileLocalAccess(e *expr.LocalAccess[symbol.Resolved], _ []uint, target RegisterPacket,
	bitwidth util.Option[uint],
) []Bytecode {
	return []Bytecode{vm.AssignV[vm.Uint](target, util.Cast[uint16](bitwidth.Unwrap()), util.Cast[RegisterId](e.Variable))}
}

func (p *StmtCompiler) compileFieldAccess(e *expr.LocalAccess[symbol.Resolved], _ []uint, target RegisterId,
) []Bytecode {
	var (
		zero vm.Uint
		reg  = []RegisterId{util.Cast[RegisterId](e.Variable)}
	)
	// The source of a bare field access is always native (uint→𝔽 conversions go
	// through a field-cast; see compileCast), so this is a 𝔽→𝔽 copy.
	return []Bytecode{vm.AddModP(target, reg, zero)}
}

func (p *StmtCompiler) compileArrayAccess(e *expr.ArrayAccess[symbol.Resolved], mapping []uint, target RegisterPacket,
) []Bytecode {
	panic(fmt.Sprintf("unexpected ArrayAccess node reached codegen (variable %d)", e.Id))
}

func (p *StmtCompiler) compileMemoryRead(e *expr.ExternAccess[symbol.Resolved], mapping []uint,
	data []RegisterId) []Bytecode {
	// Determine vm module identifier
	id := util.Cast[uint16](mapping[e.Name.Index])
	// Compile arguments
	address, insns := p.compileNonUniformArgs(mapping, e.Args...)
	// Emit the read bytecode.  The memory kind is resolved from the environment
	// at encode time; any incoming cast checks on the data registers are inserted
	// later by the check-cast pass.
	return append(insns, vm.MemRead[vm.Uint](id, address, data))
}

func (p *StmtCompiler) compileIntMul(args []Expr, bitwidth uint, mapping []uint, target RegisterPacket,
) []Bytecode {
	//
	var (
		constant vm.Uint = vm.Const64[vm.Uint](1)
		nargs    []Expr
		// first constant factor which is zero (if any)
		zero Expr
	)
	//
	for _, e := range args {
		var carry vm.Uint
		//
		if c, ok := p.asConstant(e); ok {
			if zero == nil && c.Cmp64(0) == 0 {
				zero = e
			}
			//
			carry, constant = constant.Mul(c)
		} else {
			nargs = append(nargs, e)
		}
		// NOTE: this error should be caught and reported earlier in the
		// pipeline.
		if carry.Cmp64(0) != 0 || !constant.FitsWithin(bitwidth) {
			panic("arithmetic overflow")
		}
	}
	//
	p.checkMultiplicationByZero(zero, nargs)
	// Compile arguments
	sources, insns := p.compileUniformArgs(util.Some(bitwidth), mapping, nargs...)
	//
	return append(insns, vm.MulVec(target, sources, constant, util.Cast[uint16](bitwidth)))
}

// checkMultiplicationByZero rejects a product whose constant factor is zero
// (if any) when it has other operands.  Such a product is always zero, hence
// those operands would never be read.
func (p *StmtCompiler) checkMultiplicationByZero(zero Expr, operands []Expr) {
	if zero != nil && len(operands) > 0 {
		p.errors = append(p.errors, p.srcmaps.SyntaxErrors(zero, "multiplication by constant zero")...)
	}
}

func (p *StmtCompiler) compileFieldMul(args []Expr, mapping []uint, target RegisterId,
) []Bytecode {
	//
	var (
		constant vm.Uint = vm.Const64[vm.Uint](1)
		nargs    []Expr
		modulus  vm.Uint
		// first constant factor which is zero (if any)
		zero Expr
	)
	//
	modulus = modulus.SetBigInt(p.field.Modulus())
	//
	for _, e := range args {
		if c, ok := p.asConstant(e); ok {
			if zero == nil && c.Cmp64(0) == 0 {
				zero = e
			}
			//
			constant = constant.MulMod(c, modulus)
		} else {
			nargs = append(nargs, e)
		}
	}
	//
	p.checkMultiplicationByZero(zero, nargs)
	// Compile arguments
	sources, insns := p.compileUniformArgs(util.None[uint](), mapping, nargs...)
	// Done
	return append(insns, vm.MulModP(target, sources, constant))
}

func (p *StmtCompiler) compileIntDiv(args []Expr, bitwidth uint, mapping []uint, target RegisterId,
) []Bytecode {
	var bw = util.Some(bitwidth)
	// Compile the dividend upfront.  Division is strictly binary (the parser
	// rejects unbraced chains), so args holds exactly the dividend and divisor.
	value, insns := p.compileArg(args[0], bw, mapping)
	divisor, extra := p.compileOperand(args[1], bw, mapping)
	//
	insns = append(insns, extra...)
	//
	// The type checker bounds a constant divisor to the operand type, so only
	// the degenerate values need rejecting here.
	if divisor.IsConstant() {
		if divisor.AsConstant().Cmp64(0) == 0 {
			p.errors = append(p.errors, p.srcmaps.SyntaxErrors(args[1], "division by zero")...)
		} else if divisor.AsConstant().Cmp64(1) == 0 {
			p.errors = append(p.errors, p.srcmaps.SyntaxErrors(args[0], "division has no divisor")...)
		}
	}
	// The unwanted remainder goes into a fresh scratch register, sized to the
	// divisor (a remainder is always below it).
	remainder := p.allocate(divisorWidthOf(divisor, bitwidth))
	//
	return append(insns, vm.DivMod(target, remainder, value, divisor))
}

func (p *StmtCompiler) compileIntRem(args []Expr, bitwidth uint, mapping []uint, target RegisterId,
) []Bytecode {
	var bw = util.Some(bitwidth)
	// Compile the dividend upfront.  Remainder is strictly binary (the parser
	// rejects unbraced chains), so args holds exactly the dividend and divisor.
	value, insns := p.compileArg(args[0], bw, mapping)
	divisor, extra := p.compileOperand(args[1], bw, mapping)
	//
	insns = append(insns, extra...)
	//
	// The type checker bounds a constant divisor to the operand type, so only
	// a zero divisor needs rejecting here.
	if divisor.IsConstant() && divisor.AsConstant().Cmp64(0) == 0 {
		p.errors = append(p.errors, p.srcmaps.SyntaxErrors(args[1], "division by zero")...)
	}
	// The unwanted quotient goes into a fresh scratch register, sized to the
	// dividend (a quotient is never above it).
	quotient := p.allocate(util.Some(bitwidth))
	//
	return append(insns, vm.DivMod(quotient, target, value, divisor))
}

// divisorWidthOf returns the width required for a division's remainder: the
// bit length of a constant divisor (the remainder is strictly below it), or
// the full operand width for a register divisor.
func divisorWidthOf(divisor vm.Operand[vm.Uint], bitwidth uint) util.Option[uint] {
	if divisor.IsConstant() {
		return util.Some(uint(divisor.AsConstant().BigInt().BitLen()))
	}
	//
	return util.Some(bitwidth)
}

// compileDivMod compiles the combined division/remainder ("/%") expression
// into a single DivMod bytecode writing both the quotient (targets[0]) and the
// remainder (targets[1]).
func (p *StmtCompiler) compileDivMod(e *expr.DivMod[symbol.Resolved], mapping []uint, targets []RegisterId,
) []Bytecode {
	var bw = data.BitWidthOf(e.Exprs[0].Type(), p.environment)
	// Compile the dividend upfront.
	value, insns := p.compileArg(e.Exprs[0], bw, mapping)
	divisor, extra := p.compileOperand(e.Exprs[1], bw, mapping)
	//
	insns = append(insns, extra...)
	//
	// The type checker bounds a constant divisor to the operand type, so only
	// the degenerate values need rejecting here.
	if divisor.IsConstant() {
		if divisor.AsConstant().Cmp64(0) == 0 {
			p.errors = append(p.errors, p.srcmaps.SyntaxErrors(e.Exprs[1], "division by zero")...)
		} else if divisor.AsConstant().Cmp64(1) == 0 {
			p.errors = append(p.errors, p.srcmaps.SyntaxErrors(e.Exprs[0], "division has no divisor")...)
		}
	}
	//
	return append(insns, vm.DivMod(targets[0], targets[1], value, divisor))
}

func (p *StmtCompiler) compileBitwiseShl(args []Expr, bitwidth uint, mapping []uint, target RegisterId,
) []Bytecode {
	return p.compileBitwiseShift(vm.BitShl[vm.Uint], args, bitwidth, mapping, target)
}

func (p *StmtCompiler) compileBitwiseShr(args []Expr, bitwidth uint, mapping []uint, target RegisterId,
) []Bytecode {
	return p.compileBitwiseShift(vm.BitShr[vm.Uint], args, bitwidth, mapping, target)
}

// compileBitwiseShift chains shifts left-to-right: (((a << b) << c) << ...).
// The shifted value is compiled at the shift's own width, but each amount at
// its natural (declared) width: a narrow amount (e.g. a small constant or an
// "as uN" cast) then enters the barrel-shifter chain at the matching level
// rather than through the guard (see LowerBitwise).
func (p *StmtCompiler) compileBitwiseShift(
	shift func(RegisterId, RegisterId, RegisterId, uint16) Bytecode,
	args []Expr, bitwidth uint, mapping []uint, target RegisterId,
) []Bytecode {
	var bw = util.Some(bitwidth)
	//
	value, insns := p.compileArg(args[0], bw, mapping)
	//
	for i := 1; i < len(args); i++ {
		amount, extra := p.compileArg(args[i], data.BitWidthOf(args[i].Type(), p.environment), mapping)
		insns = append(insns, extra...)
		//
		tgt := target
		if i < len(args)-1 {
			tgt = p.allocate(bw)
		}
		//
		insns = append(insns, shift(tgt, value, amount, util.Cast[uint16](bitwidth)))
		value = tgt
	}
	//
	return insns
}

// compileIntSub handles 2 forms
// x0 - constant1 - constant2 ... - constantN
// eg: x - 255 - 3
// constant1 - x0 - constant2 ... - constantN
// eg: 255 - x - 3
func (p *StmtCompiler) compileIntSub(args []Expr, bitwidth uint, mapping []uint, target RegisterPacket,
) []Bytecode {
	//
	var bw = util.Some(bitwidth)
	// Fold all but first constants together
	trailingConstant, nargs := p.compileTrailingConstant(args, bitwidth)

	// Check "subtract from constant" case, eg: 255 - x - 3
	// first arg is a constant c0
	if c0, ok := p.asConstant(args[0]); ok {
		// check the sign of c0 - trailingConstant
		folded, underflow := c0.Sub(trailingConstant)
		// Note: at this stage, folded should fit bitwidth as checked by type checker
		if !underflow && folded.FitsWithin(bitwidth) {
			// if the result is positive, CSUB case with the folded constant
			// folded - x0 - x1 - x2 - ... - xn
			return p.compileCSub(folded, nargs, bw, mapping, target)
		} else {
			// if the result is negative, SUB case with register 0 and the folded constant
			// 0 - x0 - x1 - x2 - ... - xn - folded
			return p.compileSubWithRegZero(folded, nargs, bw, mapping, target)
		}
	}
	// first arg is a register
	// eg: x - 255 - 3
	// Compile arguments
	sources, insns := p.compileUniformArgs(bw, mapping, nargs...)
	// Done (subtraction never needs a cast check; cf. compileSub).
	return append(insns, vm.SubVec(target, sources, trailingConstant, util.Cast[uint16](bw.Unwrap())))
}

// compileTrailingConstant folds every constant after the first argument into a
// single constant. The first argument and every non-constant stay in nargs.
func (p *StmtCompiler) compileTrailingConstant(args []Expr, bitwidth uint) (vm.Uint, []Expr) {
	var (
		trailingConstant vm.Uint
		nargs            []Expr
	)
	//
	for i, e := range args {
		var overflow bool

		if c, ok := p.asConstant(e); ok && i > 0 {
			trailingConstant, overflow = trailingConstant.Add(c)
		} else {
			nargs = append(nargs, e)
		}
		// NOTE: this error should be caught and reported earlier in the
		// pipeline.
		if overflow || !trailingConstant.FitsWithin(bitwidth) {
			panic("arithmetic underflow")
		}
	}
	//
	return trailingConstant, nargs
}

// compileCSub compiles a positive constant subtraction: folded - x0 - x1 - ...
// When nothing remains to subtract, the folded constant is loaded directly.
func (p *StmtCompiler) compileCSub(folded vm.Uint, nargs []Expr, bw util.Option[uint], mapping []uint,
	target RegisterPacket,
) []Bytecode {
	var bw_uw = bw.Unwrap()
	// folded - x0 - x1 - x2 - ... - xn
	if len(nargs) == 1 {
		// 255 - 3, with nothing left to subtract: just load 252.
		return p.compileIntConst(folded, mapping, target, bw_uw)
	}

	sources, insns := p.compileUniformArgs(bw, mapping, nargs[1:]...)

	return append(insns, vm.ConstSub(target, sources, folded, util.Cast[uint16](bw_uw)))
}

// compileSubWithRegZero compiles a negative constant subtraction as
// 0 - x0 - x1 - ... - xn - folded. The leading source is a register of the
// operation width holding zero.
func (p *StmtCompiler) compileSubWithRegZero(folded vm.Uint, nargs []Expr, bw util.Option[uint], mapping []uint,
	target RegisterPacket,
) []Bytecode {
	var (
		zero           vm.Uint
		sources, insns = p.compileUniformArgs(bw, mapping, nargs[1:]...)
		// Add a register of the operation width holding zero as the leading source
		regZero = p.allocate(bw)
	)
	//
	insns = append(insns, vm.LoadConst(regZero, zero, util.Cast[uint16](bw.Unwrap())))
	sources = append([]vm.RegisterId{regZero}, sources...)
	positiveFolded, _ := zero.Sub(folded)

	return append(insns, vm.SubVec(target, sources, positiveFolded, util.Cast[uint16](bw.Unwrap())))
}

func (p *StmtCompiler) compileFieldSub(args []Expr, mapping []uint, target RegisterId) []Bytecode {
	//
	var (
		constant vm.Uint
		nargs    []Expr
		modulus  vm.Uint
	)
	//
	modulus = modulus.SetBigInt(p.field.Modulus())
	//
	for i, e := range args {
		if c, ok := p.asConstant(e); ok && i > 0 {
			constant = constant.AddMod(c, modulus)
		} else {
			nargs = append(nargs, e)
		}
	}
	// Compile arguments
	sources, insns := p.compileUniformArgs(util.None[uint](), mapping, nargs...)
	// Done
	return append(insns, vm.SubModP(target, sources, constant))
}

func (p *StmtCompiler) compileBitwiseAnd(args []Expr, bitwidth uint, mapping []uint, target RegisterId,
) []Bytecode {
	return p.compileBitwiseChain(vm.BitAnd[vm.Uint], BitwiseAnd[vm.Uint], args, bitwidth, mapping, target)
}

// compileBitwiseChain compiles an n-ary AND/OR/XOR chain, such as
// (((a & b) & c) & ...).  Since these operations are associative and
// commutative, all constant arguments are folded together (via fold) and
// absorbed as the constant operand of the final instruction — mirroring how
// constants are absorbed into the arithmetic instructions (cf. compileIntSub).
// Register arguments chain left-to-right.
func (p *StmtCompiler) compileBitwiseChain(
	op func(RegisterId, RegisterId, Operand[vm.Uint], uint16) Bytecode,
	fold func(...vm.Uint) vm.Uint,
	args []Expr, bitwidth uint, mapping []uint, target RegisterId,
) []Bytecode {
	var (
		bw       = util.Some(bitwidth)
		bw16     = util.Cast[uint16](bitwidth)
		constant vm.Uint
		hasConst bool
		nargs    []Expr
	)
	//
	for _, e := range args {
		if c, ok := p.asConstant(e); ok {
			if hasConst {
				constant = fold(constant, c)
			} else {
				constant, hasConst = c, true
			}
		} else {
			nargs = append(nargs, e)
		}
	}
	// Compile register arguments
	sources, insns := p.compileUniformArgs(bw, mapping, nargs...)
	// Degenerate case: every argument is constant.
	if len(sources) == 0 {
		return append(insns, vm.LoadConst(target, constant, bw16))
	}
	// Chain left-to-right; the final step lands in the target unless a
	// constant remains to be absorbed.
	value := sources[0]
	//
	for i := 1; i < len(sources); i++ {
		tgt := target
		if i < len(sources)-1 || hasConst {
			tgt = p.allocate(bw)
		}
		//
		insns = append(insns, op(tgt, value, vm.NewRegisterOperand[vm.Uint](sources[i]), bw16))
		value = tgt
	}
	//
	switch {
	case hasConst:
		insns = append(insns, op(target, value, vm.NewConstantOperand(constant), bw16))
	case len(sources) == 1:
		// Single register argument: a (self-operating) copy into the target.
		insns = append(insns, op(target, value, vm.NewRegisterOperand[vm.Uint](value), bw16))
	}
	//
	return insns
}

func (p *StmtCompiler) compileBitwiseNot(e *expr.BitwiseNot[symbol.Resolved], bitwidth uint, mapping []uint,
	target RegisterId) []Bytecode {
	//
	var bw = util.Some(bitwidth)
	//
	sources, insns := p.compileUniformArgs(bw, mapping, e.Expr)
	// NOT takes a single source; no cast (cf. compileNot).
	return append(insns, vm.BitNot[vm.Uint](target, sources[0], util.Cast[uint16](bitwidth)))
}

func (p *StmtCompiler) compileBitwiseOr(args []Expr, bitwidth uint, mapping []uint, target RegisterId,
) []Bytecode {
	return p.compileBitwiseChain(vm.BitOr[vm.Uint], BitwiseOr[vm.Uint], args, bitwidth, mapping, target)
}

func (p *StmtCompiler) compileBitwiseXor(args []Expr, bitwidth uint, mapping []uint, target RegisterId,
) []Bytecode {
	return p.compileBitwiseChain(vm.BitXor[vm.Uint], BitwiseXor[vm.Uint], args, bitwidth, mapping, target)
}

func (p *StmtCompiler) compileUniformArgs(bitwidth util.Option[uint], mapping []uint, exprs ...Expr,
) ([]RegisterId, []Bytecode) {
	//
	var (
		insns   []Bytecode
		targets = make([]RegisterId, len(exprs))
	)
	//
	for i, e := range exprs {
		target, extra := p.compileArg(e, bitwidth, mapping)
		targets[i] = target

		insns = append(insns, extra...)
	}
	//
	return targets, insns
}

func (p *StmtCompiler) compileNonUniformArgs(mapping []uint, exprs ...Expr) ([]RegisterId, []Bytecode) {
	var (
		insns   []Bytecode
		targets = make([]RegisterId, len(exprs))
	)
	//
	for i, e := range exprs {
		target, extra := p.compileArg(e, data.BitWidthOf(e.Type(), p.environment), mapping)
		targets[i] = target

		insns = append(insns, extra...)
	}
	//
	return targets, insns
}

func (p *StmtCompiler) compileArg(e Expr, bitwidth util.Option[uint], mapping []uint) (RegisterId, []Bytecode) {
	if r, pre := p.asLocalAccess(e); r.HasValue() {
		return r.Unwrap(), pre
	}
	//
	target := p.allocate(bitwidth)

	return target, p.compileExpr(e, bitwidth, mapping, []vm.RegisterId{target})
}

func (p *StmtCompiler) compileOperand(e Expr, bitwidth util.Option[uint], mapping []uint,
) (Operand[vm.Uint], []Bytecode) {
	//
	if c, ok := p.asConstant(e); ok {
		return vm.NewConstantOperand(c), nil
	}
	//
	target, bytecodes := p.compileArg(e, bitwidth, mapping)
	//
	return vm.NewRegisterOperand[vm.Uint](target), bytecodes
}

func (p *StmtCompiler) evalConstant(e Expr) vm.Uint {
	var (
		evaluator   = NewConstantEvaluator(p.field, p.environment, p.components...)
		res, errMsg = evaluator.Eval(e, false)
	)
	//
	if errMsg != "" {
		p.errors = append(p.errors, p.srcmaps.SyntaxErrors(e, errMsg)...)
	}
	//
	return res
}

func (p *StmtCompiler) allocate(bitwidth util.Option[uint]) RegisterId {
	// A zero-width register is the shared zero register. Reuse it so a module
	// does not end up with more than one.
	if bitwidth.HasValue() && bitwidth.Unwrap() == 0 {
		for i, r := range p.registers {
			if r.IsZeroWidth() {
				return util.Cast[RegisterId](uint(i))
			}
		}
	}

	var (
		n       = len(p.registers)
		name    = fmt.Sprintf("$%d", n)
		padding vm.Uint
	)
	//
	p.registers = append(p.registers, vm.NewComputedRegister(name, bitwidth, padding))
	//
	return util.Cast[RegisterId](uint(n))
}

// bitwidthOf returns the bit-width to use when folding compile-time
// constants into a target register.  For integer-typed targets this is the
// register's declared width; for field-typed (native) targets this is the
// configured field bandwidth, since field elements have no fixed bit-width
// and only need enough room to hold a representative.
func (p *StmtCompiler) bitwidthOf(targets ...vm.RegisterId) util.Option[uint] {
	var bitwidth uint
	//
	for _, r := range targets {
		ith := p.registers[r]
		//
		if ith.IsNative() && len(targets) == 1 {
			return util.None[uint]()
		} else if ith.IsNative() {
			panic("cannot destructure field elements")
		}
		//
		bitwidth += ith.Bitwidth().Unwrap()
	}
	//
	return util.Some(bitwidth)
}

func (p *StmtCompiler) asConstant(e Expr) (vm.Uint, bool) {
	var w vm.Uint
	//
	if c, ok := e.(*expr.Const[symbol.Resolved]); ok {
		return w.SetBigInt(c.Constant()), true
	} else if p.isConstantAccess(e) {
		return p.evalConstant(e), true
	}
	//
	return w, false
}

// asLocalAccess unwraps e to a bare local-variable access, peeling casts that
// do not cross the 𝔽/uint boundary.  A representation-changing cast is not
// transparent — it must materialise a field-cast instruction — so it blocks
// the peel.
func (p *StmtCompiler) asLocalAccess(e Expr) (util.Option[vm.RegisterId], []Bytecode) {
	if c, ok := e.(*expr.LocalAccess[symbol.Resolved]); ok {
		return util.Some(util.Cast[RegisterId](c.Variable)), nil
	} else if c, ok := e.(*expr.Cast[symbol.Resolved]); ok {
		var (
			outer = data.BitWidthOf(c.Type(), p.environment)
			inner = data.BitWidthOf(c.Expr.Type(), p.environment)
		)
		//
		if outer.IsEmpty() == inner.IsEmpty() {
			if o, bs := p.asLocalAccess(c.Expr); o.HasValue() {
				// Determine appropriate check casts
				casts := p.checkCast([]RegisterId{o.Unwrap()}, outer, inner)
				// Done
				return o, append(bs, casts...)
			}
		}
	}
	//
	return util.None[RegisterId](), nil
}

func (p *StmtCompiler) isConstantAccess(e Expr) bool {
	ne, ok := e.(*expr.ExternAccess[symbol.Resolved])
	//
	if !ok {
		return false
	}
	// Check whethe ris constant
	_, ok = p.components[ne.Name.Index].(*decl.ResolvedConstant)
	//
	return ok
}

// checkCast adds a checkcast instruction if the bitwidth of the right-hand side
// does not fit within the target register(s), resolving widths against the
// given register map.
func (p *StmtCompiler) checkCast(targets []RegisterId, lhs util.Option[uint], rhs util.Option[uint]) []Bytecode {
	var bytecodes []Bytecode
	// Add case if either: (i) the rhs has no specific bitwidth; or (2) the
	// bitwidth of the rhs overflows the lhs.
	if lhs.HasValue() && (rhs.IsEmpty() || lhs.Unwrap() < rhs.Unwrap()) {
		var bitwidth = lhs.Unwrap()
		//
		for _, target := range targets {
			var (
				declared_width = p.registers[target].Bitwidth().Unwrap()
				cast_width     = min(bitwidth, declared_width)
			)
			// Add cast for registers whose casted width is below its
			// declared width.
			if cast_width < declared_width {
				bytecodes = append(bytecodes, vm.CheckCast[vm.Uint](target, util.Cast[uint16](cast_width)))
			}
			// Decrease remaining bitwidth
			bitwidth -= cast_width
		}
	}
	//
	return bytecodes
}

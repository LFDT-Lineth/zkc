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
package constraints

import (
	"fmt"
	"strings"

	"github.com/LFDT-Lineth/zkc/pkg/ir/mir"
	"github.com/LFDT-Lineth/zkc/pkg/schema"
	sc "github.com/LFDT-Lineth/zkc/pkg/schema"
	"github.com/LFDT-Lineth/zkc/pkg/schema/constraint"
	"github.com/LFDT-Lineth/zkc/pkg/schema/constraint/bus"
	"github.com/LFDT-Lineth/zkc/pkg/schema/constraint/permutation"
	"github.com/LFDT-Lineth/zkc/pkg/schema/constraint/vanishing"
	"github.com/LFDT-Lineth/zkc/pkg/schema/register"
	"github.com/LFDT-Lineth/zkc/pkg/trace"
	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/array"
	"github.com/LFDT-Lineth/zkc/pkg/util/field"
	"github.com/LFDT-Lineth/zkc/pkg/util/source/sexp"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/constraints/machine"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/constraints/mirc"
	tracer "github.com/LFDT-Lineth/zkc/pkg/zkc/constraints/trace"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm"
)

// LOCAL_BUS_HANDLE_SUFFIX is the suffix of the handle of every local bus (i.e.
// the permutation connecting a mailbox with the call sites of its global
// function, and with that function itself).
const LOCAL_BUS_HANDLE_SUFFIX = "$local"

// IsMailboxName determines whether or not the given name identifies a mailbox.
func IsMailboxName(name string) bool {
	return strings.HasPrefix(name, machine.MAILBOX_MODULE_PREFIX)
}

// translateMailbox constructs a mailbox module for a given global function.  To
// call into this function, callers must send local bus messages into this
// mailbox which are then dispatched onto the global bus.  The layout for a
// mailbox is as follows, where the data lines correspond with the input/output
// registers of the given function:
//
// +----------------+------+------+-----+
// |  ~~~ DATA ~~~  | SEND | RECV | RET |
// +----------------+------+------+-----+
func (p *constraintTranslator[W, F]) translateMailbox(modules []mir.Module[F],
	calleeId schema.ModuleId, callee *vm.Function[W]) []mir.Module[F] {
	//
	var (
		mailboxId = uint(len(modules))
		mailbox   = p.createBusMailbox(mailboxId, callee)
	)
	//
	p.addLocalBus(mailboxId, mailbox, calleeId, callee)
	//
	mailbox.AddAssignments(newMailboxPostie[F](mailboxId, mailbox.Width(), p.localBuses[calleeId]))
	// Include mailbox module
	return append(modules, mailbox)
}

func (p *constraintTranslator[W, F]) createBusMailbox(id uint, callee *vm.Function[W]) mir.Module[F] {
	var (
		name    = machine.ToMailboxName(callee.Name())
		handle  = fmt.Sprintf("%s$global", callee.Name())
		mailbox mir.Module[F]
		//
		inputLines  = toComputedRegisters[W, F](callee.Inputs())
		outputLines = toComputedRegisters[W, F](callee.Outputs())
		// send lines are disabled in the padding region
		sendLine = register.NewComputed(tracer.SEND_NAME, 1, field.Zero[F]())
		// recv lines are disabled in the padding region
		recvLine = register.NewComputed(tracer.RECV_NAME, 1, field.Zero[F]())
		// ret lines determines the padding region
		retLine = register.NewComputed(tracer.RET_NAME, 1, field.Zero[F]())
		// determine line identifiers
		dataIds, sendId, recvId, retId = mailboxLineIds(callee.NumInputOutputs())
		// mirc constructors
		send_i = mirc.Variable[F](sendId, 1, 0)
		recv_i = mirc.Variable[F](recvId, 1, 0)
		ret_i  = mirc.Variable[F](retId, 1, 0)
		// ret_i == send_i + recv_i
		retSum = ret_i.Equals(send_i.Add(recv_i))
	)
	// Initialise mailbox module
	mailbox = mailbox.Init(name, false, false, false, false, false)
	// Initialise input/output registers in mailbox module to match exactly
	// those of the callee function.
	mailbox.AddRegisters(inputLines...)
	mailbox.AddRegisters(outputLines...)
	// Add send/receive lines
	mailbox.AddRegisters(sendLine, recvLine, retLine)
	// Ret line enabled for sending / receiving rows only
	mailbox.AddConstraints(vanishing.NewConstraint("retsum", id, util.None[int](), retSum.AsLogical()))
	// Add range constraints for send / receive lines
	mailbox.AddConstraints(vanishing.NewConstraint("send_u1", id, util.None[int](),
		smallRangeCheck(send_i, 1).AsLogical()))
	mailbox.AddConstraints(vanishing.NewConstraint("recv_u1", id, util.None[int](),
		smallRangeCheck(recv_i, 1).AsLogical()))
	// Add global bus for send / receive lines
	mailbox.AddConstraints(bus.NewConstraint[F](handle,
		[]constraint.Vector{constraint.FilteredVector(id, sendId, dataIds...)},
		[]constraint.Vector{constraint.FilteredVector(id, recvId, dataIds...)}))
	//
	return mailbox
}

// addLocalSendRec records a local send (or receive) vector for the mailbox of a
// given (global) callee.  The send / recv registers are constants identifying
// which kind of vector this is: a call site provides (1,0), whilst the callee
// itself provides (0,1).
func (p *constraintTranslator[W, F]) addLocalSendRec(from, to schema.ModuleId, selector register.Id, data []register.Id,
	send, recv register.Id) {
	//
	data = append(data, send) // send line
	data = append(data, recv) // recv line
	//
	p.localBuses[to] = append(p.localBuses[to], constraint.FilteredVector(from, selector, data...))
}

func (p *constraintTranslator[W, F]) addLocalBus(mailboxId uint, mailbox *schema.Table[F],
	calleeId schema.ModuleId, callee *vm.Function[W]) {
	var (
		handle = callee.Name() + LOCAL_BUS_HANDLE_SUFFIX
		// determine line identifiers
		mailboxVec = mailboxLineVector(mailboxId, callee.NumInputOutputs())
	)
	// Create the local bus constraint
	mailbox.AddConstraints(permutation.NewConstraint[F](
		handle,
		// Target active mailbox rows
		[]constraint.Vector{mailboxVec},
		// Include all registered local send / receive vectors
		p.localBuses[calleeId]))
}

func mailboxLineVector(mailboxId uint, nDataLines uint) constraint.Vector {
	var data, send, recv, ret = mailboxLineIds(nDataLines)
	//
	data = append(data, send)
	data = append(data, recv)
	//
	return constraint.FilteredVector(mailboxId, ret, data...)
}

func mailboxLineIds(nDataLines uint) (data []register.Id, send, recv, ret register.Id) {
	data = toRegisterIds(nDataLines)
	send = register.NewId(nDataLines)
	recv = register.NewId(nDataLines + 1)
	ret = register.NewId(nDataLines + 2)
	//
	return data, send, recv, ret
}

type mailboxPostie[F field.Element[F]] struct {
	// Mailbox identifier
	mailboxId sc.ModuleId
	// Source vectors for mailbox
	vectors []constraint.Vector
	// cache of register being read
	sources []register.Ref
	// cache of registers being written
	targets []register.Id
}

func newMailboxPostie[F field.Element[F]](mailboxId sc.ModuleId, width uint, vectors []constraint.Vector,
) *mailboxPostie[F] {
	var (
		sources []register.Ref
		targets []register.Id
	)
	// Initialise target column cache
	for i := range width {
		targets = append(targets, register.NewId(i))
	}
	// Initialise source column cache
	for _, v := range vectors {
		var ctx = v.Context()
		// Include selector (if applicable)
		if sel := v.Selector; sel.HasValue() {
			sources = append(sources, register.NewRef(ctx, sel.Unwrap()))
		}
		// Include all data lines
		for i := range v.Len() {
			sources = append(sources, register.NewRef(ctx, v.Ith(i)))
		}
	}
	// Done
	return &mailboxPostie[F]{
		mailboxId, vectors, sources, targets,
	}
}

// Bounds implementation for schema.Assignment interface
func (p *mailboxPostie[F]) Bounds(mid sc.ModuleId) util.Bounds {
	return util.EMPTY_BOUND
}

// Context implementation for schema.Assignment interface
func (p *mailboxPostie[F]) Context() sc.ModuleId {
	return p.mailboxId
}

// Compute implementation for schema.Assignment interface
func (p *mailboxPostie[F]) Compute(tr trace.Shard[F], schema sc.Schema[F],
) ([]array.Array[F], bool, error) {
	var (
		one     = field.One[F]()
		mailbox = schema.Module(p.mailboxId)
		// Construct mutable target arrays
		data = make([]array.MutArray[F], len(p.targets))
		// Build finalises a mutable array
		build = func(_ uint, arr array.MutArray[F]) array.Array[F] {
			return arr.Build()
		}
		// Determine return line offset
		retLine = uint(len(p.targets) - 1)
		// Number of rows posted into mailbox
		nRows uint
	)
	// NOTE: don't bother initialising return line yet.
	for i := range retLine {
		var (
			rid = register.NewId(i)
			reg = mailbox.Register(rid)
		)
		// Allocate array with suitable bitwidth
		data[i] = array.Alloc[F](reg.WidthOrNative())
	}
	//
	for _, v := range p.vectors {
		nRows += p.post(v, schema.Module(v.Context()), tr.Module(v.Context()), data)
	}
	// Finally, initialise return line with constant.
	data[retLine] = array.NewConstantArray(nRows, 1, one)
	// Sort module (for now)
	array.LexicographicSort(data...)
	// Build column data and request padding
	return array.Map(data, build), true, nil
}

// Validate implementation for schema.Assignment interface
func (p *mailboxPostie[F]) Validate(schema sc.Schema[F]) {

}

// RegistersRead implementation for the schema.Assignment interface.  This
// includes the selectors, which may themselves be computed.
func (p *mailboxPostie[F]) RegistersRead() []register.Ref {
	return p.sources
}

// RegistersWritten implementation for the schema.Assignment interface.
func (p *mailboxPostie[F]) RegistersWritten() []register.Id {
	return p.targets
}

// Lisp implementation for the schema.Assignment interface.
func (p *mailboxPostie[F]) Lisp(schema sc.Schema[F]) sexp.SExp {
	var sources []sexp.SExp
	//
	for _, v := range p.vectors {
		var (
			vec    []sexp.SExp
			module = schema.Module(v.Context())
		)
		//
		if v.Selector.HasValue() {
			var target = module.Register(v.Selector.Unwrap())
			//
			vec = append(vec, sexp.NewSymbol(target.QualifiedName(module)))
		} else {
			vec = append(vec, sexp.NewSymbol("_"))
		}
		//
		for i := range v.Len() {
			var target = module.Register(v.Ith(i))
			//
			vec = append(vec, sexp.NewSymbol(target.QualifiedName(module)))
		}
		//
		sources = append(sources, sexp.NewList(vec))
	}
	//
	return sexp.NewList(
		[]sexp.SExp{
			sexp.NewSymbol("postie"),
			sexp.NewList(sources),
		})
}

func (p *mailboxPostie[F]) post(source constraint.Vector, scMod schema.Module[F], trMod trace.Module[F],
	data []array.MutArray[F]) uint {
	//
	var (
		nRows uint
		cols  = normaliseColumns(source, scMod, trMod)
	)
	//
	if sel := source.Selector; sel.HasValue() {
		var selector = trMod.Column(sel.Unwrap().Unwrap())
		// Copy selected rows
		for row := range trMod.Height() {
			// Check selector
			if val := selector.Get(row); val.IsZero() {
				continue
			}
			// Continue with row
			for reg := range source.Len() {
				data[reg] = data[reg].Append(cols[reg].Get(row))
			}
			//
			nRows++
		}
	} else {
		// Copy all rows
		for row := range trMod.Height() {
			for reg := range source.Len() {
				data[reg] = data[reg].Append(cols[reg].Get(row))
			}
			//
			nRows++
		}
	}
	//
	return nRows
}

func normaliseColumns[F field.Element[F]](source constraint.Vector, scMod schema.Module[F], trMod trace.Module[F],
) []array.Array[F] {
	var cols = make([]array.Array[F], source.Len())
	//
	for reg := range source.Len() {
		var (
			rid   = source.Ith(reg)
			scCol = scMod.Register(rid)
		)
		// Sanity check for constant column
		if scCol.IsConstant() {
			cols[reg] = array.NewConstantArray(trMod.Height(), scCol.WidthOrNative(), scCol.Constant())
		} else {
			cols[reg] = trMod.Column(rid.Unwrap())
		}
	}
	//
	return cols
}

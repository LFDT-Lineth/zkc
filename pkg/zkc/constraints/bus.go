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

	"github.com/LFDT-Lineth/zkc/pkg/ir/mir"
	"github.com/LFDT-Lineth/zkc/pkg/schema"
	"github.com/LFDT-Lineth/zkc/pkg/schema/constraint"
	"github.com/LFDT-Lineth/zkc/pkg/schema/constraint/bus"
	"github.com/LFDT-Lineth/zkc/pkg/schema/constraint/permutation"
	"github.com/LFDT-Lineth/zkc/pkg/schema/constraint/vanishing"
	"github.com/LFDT-Lineth/zkc/pkg/schema/register"
	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/util/field"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/constraints/mirc"
	tracer "github.com/LFDT-Lineth/zkc/pkg/zkc/constraints/trace"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm"
)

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
	calleeId vm.ModuleId, callee *vm.Function[W]) []mir.Module[F] {
	//
	var (
		mailboxId = uint(len(modules))
		mailbox   = p.createBusMailbox(mailboxId, callee)
	)
	//
	p.addLocalBus(mailboxId, mailbox, calleeId, callee)
	// Include mailbox module
	return append(modules, mailbox)
}

func (p *constraintTranslator[W, F]) createBusMailbox(id uint, callee *vm.Function[W]) mir.Module[F] {
	var (
		name    = fmt.Sprintf("%s$mbox", callee.Name())
		handle  = fmt.Sprintf("%s$global", callee.Name())
		mailbox mir.Module[F]
		//
		inputLines  = toRegisters[W, F](callee.Inputs())
		outputLines = toRegisters[W, F](callee.Outputs())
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
	// Add global bus for send / receive lines
	mailbox.AddConstraints(bus.NewConstraint[F](handle,
		[]constraint.Vector{constraint.FilteredVector(id, recvId, dataIds...)},
		[]constraint.Vector{constraint.FilteredVector(id, sendId, dataIds...)}))
	//
	return mailbox
}

// addLocalSend records a send port for the bus of a given (global) callee.
func (p *constraintTranslator[W, F]) addLocalSendRec(from, to schema.ModuleId, selector register.Id, data []register.Id,
	send, recv register.Id) {
	//
	data = append(data, send) // send line
	data = append(data, recv) // recv line
	//
	p.localBuses[to] = append(p.localBuses[to], constraint.FilteredVector(from, selector, data...))
}

func (p *constraintTranslator[W, F]) addLocalBus(mailboxId uint, mailbox *schema.Table[F],
	calleeId vm.ModuleId, callee *vm.Function[W]) {
	var (
		handle = fmt.Sprintf("%s$local", callee.Name())
		// determine line identifiers
		mailboxVec = mailboxLineVector(mailboxId, callee.NumInputOutputs())
	)
	// Create the local bus constraint
	mailbox.AddConstraints(permutation.NewConstraint[F](
		handle,
		// Target active mailbox rows
		[]constraint.Vector{mailboxVec},
		// Include all registered local send / receive vectors
		p.localBuses[uint(calleeId)]))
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

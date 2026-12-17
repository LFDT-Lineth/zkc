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

	"github.com/LFDT-Lineth/zkc/pkg/ir/air"
	"github.com/LFDT-Lineth/zkc/pkg/ir/mir"
	"github.com/LFDT-Lineth/zkc/pkg/ir/term"
	sc "github.com/LFDT-Lineth/zkc/pkg/schema"
	"github.com/LFDT-Lineth/zkc/pkg/schema/constraint"
	"github.com/LFDT-Lineth/zkc/pkg/schema/constraint/bus"
	"github.com/LFDT-Lineth/zkc/pkg/schema/constraint/lookup"
	"github.com/LFDT-Lineth/zkc/pkg/schema/constraint/permutation"
	"github.com/LFDT-Lineth/zkc/pkg/schema/constraint/ranged"
	"github.com/LFDT-Lineth/zkc/pkg/schema/constraint/vanishing"
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/bit"
	"github.com/LFDT-Lineth/zkc/pkg/util/field"
)

// Validate the given schema by ensuring that every register in every module is referenced in at least one vanishing
// constraint.  If any such register is encountered, this should a suitable error which identifies the enclosing module
// and register.
func Validate[F field.Element[F]](schema sc.Schema[F]) (errs []error) {
	// Validate constraints (e.g. no dangling registers)
	errs = validateConstraints(schema)
	// Validate static tables (e.g. padded correctly)
	errs = append(errs, validateStaticTables(schema)...)
	// Validate every module is reached, via lookups, from the entry point.
	errs = append(errs, validateModuleReachability(schema)...)
	// Done
	return errs
}

func validateConstraints[F field.Element[F]](schema sc.Schema[F]) (errs []error) {
	var validated = make([]bit.Set, schema.Modules().Count())
	// Iterate each constraint, marking any registers it uses.
	for iter := schema.Constraints(); iter.HasNext(); {
		var c = iter.Next()
		validateConstraint(c, validated)
	}
	// Validate every register was marked
	for iter, mid := schema.Modules(), 0; iter.HasNext(); mid++ {
		var mod = iter.Next()
		// Static reference tables and native modules naturally have dangling
		// registers, and can be ignored.
		if mod.IsStatic() || mod.IsNative() {
			continue
		}
		// Check everything else.
		for i, r := range mod.Registers() {
			if !validated[mid].Contains(uint(i)) {
				err := fmt.Errorf("dangling register \"%s\" in module \"%s\"", r.Name(), mod.Name())
				//
				errs = append(errs, err)
			}
		}
	}
	//
	return errs
}

func validateConstraint[F field.Element[F]](c sc.Constraint[F], validations []bit.Set) {
	switch c := c.(type) {
	case *air.VanishingConstraint[F]:
		var regs = *c.Constraint.RequiredRegisters()
		validateConstraintRegisters(c.Context, validations, regs...)
	case *mir.VanishingConstraint[F]:
		validateVanishingConstraint(c, validations)
	case *lookup.Constraint[F]:
		validateConstraintVectors(c.Targets, validations)
		validateConstraintVectors(c.Sources, validations)
	case *bus.Constraint[F]:
		validateConstraintVectors(c.Sends, validations)
		validateConstraintVectors(c.Receives, validations)
	case *permutation.Constraint[F]:
		validateConstraintVectors(c.Left, validations)
		validateConstraintVectors(c.Right, validations)
	case *ranged.Constraint[F]:
		validateConstraintRegisters(c.Context, validations, c.Source.Unwrap())
	default:
		panic("unknown constraint encountered")
	}
}

func validateVanishingConstraint[F field.Element[F], T term.Testable[F]](c *vanishing.Constraint[F, T],
	validations []bit.Set) {
	//
	for _, rid := range *c.Constraint.RequiredRegisters() {
		validations[c.Context].Insert(rid)
	}
}

func validateConstraintRegisters(ctx sc.ModuleId, validations []bit.Set, regs ...uint) {
	for _, rid := range regs {
		validations[ctx].Insert(rid)
	}
}

func validateConstraintVectors(vs []constraint.Vector, validations []bit.Set) {
	for _, v := range vs {
		validateConstraintVector(v, validations)
	}
}

func validateConstraintVector(v constraint.Vector, validations []bit.Set) {
	if v.Selector.HasValue() {
		validations[v.Module].Insert(v.Selector.Unwrap().Unwrap())
	}
	//
	for _, rid := range v.Registers {
		validations[v.Context()].Insert(rid.Unwrap())
	}
}

// validateModuleReachability checks that every module is reached by some chain
// of lookups (or buses) originating in the entry point "main".
func validateModuleReachability[F field.Element[F]](schema sc.Schema[F]) (errs []error) {
	// TODO: https://github.com/LFDT-Lineth/zkc/issues/1869 parametrize "main" name
	for _, name := range UnreachableModules(schema) {
		errs = append(errs, fmt.Errorf("module \"%s\" unreachable via lookups from entry point \"main\"",
			name))
	}
	//
	return errs
}

// UnreachableModules returns the name of every module in the given schema which
// cannot be reached by any chain of lookups (or buses) originating in the entry
// point "main".  A lookup reaches a module when one of its target vectors sits
// in that module; it emanates from the modules its source vectors sit in.
// Likewise, a bus reaches the modules of its receive ports and emanates from
// those of its send ports.  Finally, a permutation which is the local bus of a
// mailbox is reached from the call sites of its global function and, in turn,
// reaches that function (see indexPermutationEdges); any other permutation
// reaches nothing.  When the schema has no "main" module there is no entry
// point, and every module is considered reachable.
func UnreachableModules[F field.Element[F]](schema sc.Schema[F]) (unreachable []string) {
	var (
		reached  = make([]bool, schema.Modules().Count())
		outgoing = make(map[sc.ModuleId][]sc.ModuleId)
		worklist []sc.ModuleId
	)
	// Seed the traversal with the entry point; without one, nothing to check.
	// TODO: https://github.com/LFDT-Lineth/zkc/issues/1869 parametrize "main" name
	for iter, mid := schema.Modules(), sc.ModuleId(0); iter.HasNext(); mid++ {
		if iter.Next().Name() == "main" {
			reached[mid] = true
			worklist = append(worklist, mid)
		}
	}
	// no entry point found
	if len(worklist) == 0 {
		return nil
	}
	// Index every lookup and bus by the modules it emanates from.
	for iter := schema.Constraints(); iter.HasNext(); {
		switch c := iter.Next().(type) {
		case *lookup.Constraint[F]:
			indexLookupEdges(c, outgoing)
		case *permutation.Constraint[F]:
			indexPermutationEdges(c, schema, outgoing)
		case *bus.Constraint[F]:
			indexBusEdges(c, outgoing)
		}
	}
	// Follow lookups and buses from reached modules until a fixpoint is hit.
	for len(worklist) > 0 {
		mid := worklist[len(worklist)-1]
		worklist = worklist[:len(worklist)-1]
		//
		for _, target := range outgoing[mid] {
			if !reached[target] {
				reached[target] = true
				worklist = append(worklist, target)
			}
		}
	}
	// Every module left unreached is unused, and reported.
	for iter, mid := schema.Modules(), 0; iter.HasNext(); mid++ {
		if mod := iter.Next(); !reached[mid] {
			unreachable = append(unreachable, mod.Name())
		}
	}
	//
	return unreachable
}

// indexLookupEdges records, for each source module of the given lookup, the
// target modules the lookup reaches.
func indexLookupEdges[F field.Element[F]](c *lookup.Constraint[F], outgoing map[sc.ModuleId][]sc.ModuleId) {
	for _, src := range c.Sources {
		for _, tgt := range c.Targets {
			outgoing[src.Context()] = append(outgoing[src.Context()], tgt.Context())
		}
	}
}

// indexPermutationEdges records the edges arising from the given permutation.
// Only the local bus of a mailbox gives rise to any (see translateMailbox), as
// identified by the suffix of its handle; any other permutation contributes no
// edges.  The left side of a local bus is the mailbox itself, whilst each
// vector on its right is either a call site sending into the mailbox or the
// callee receiving from it.  Thus, a call site reaches the mailbox and the
// mailbox reaches the callee, but not vice versa: a call into a (reachable)
// global function does not make the caller reachable.
func indexPermutationEdges[F field.Element[F]](c *permutation.Constraint[F], schema sc.Schema[F],
	outgoing map[sc.ModuleId][]sc.ModuleId) {
	// First, determine whether or not this permutation implements a "local bus".
	if strings.HasSuffix(c.Handle, LOCAL_BUS_HANDLE_SUFFIX) {
		// Yes, therefore, decode the direction of message sends.
		for _, left := range c.Left {
			for _, right := range c.Right {
				if isLocalBusSend(right, schema) {
					// right --> left
					outgoing[right.Context()] = append(outgoing[right.Context()], left.Context())
				} else {
					// left --> right
					outgoing[left.Context()] = append(outgoing[left.Context()], right.Context())
				}
			}
		}
	}
}

// isLocalBusSend determines whether a vector feeding the local bus of a mailbox
// is that of a call site (i.e. a send), as opposed to that of the callee (i.e.
// a receive).  Such vectors end with their send and recv lines, both of which
// are constant registers: a call site provides (1,0), whilst the callee
// provides (0,1) (see addLocalSendRec).
func isLocalBusSend[F field.Element[F]](v constraint.Vector, schema sc.Schema[F]) bool {
	var n = v.Len()
	// Sanity check there are send / recv lines
	if n < 2 {
		return false
	}
	//
	send := schema.Module(v.Context()).Register(v.Ith(n - 2))
	//
	return send.IsConstant() && send.Constant().IsOne()
}

// indexBusEdges records, for each module sending on the given bus, the modules
// receiving from it.
func indexBusEdges[F field.Element[F]](c *bus.Constraint[F], outgoing map[sc.ModuleId][]sc.ModuleId) {
	for _, send := range c.Sends {
		for _, receive := range c.Receives {
			outgoing[send.Context()] = append(outgoing[send.Context()], receive.Context())
		}
	}
}

// validateStaticTables validates that all static tables in the given schema have a power-of-two height.
func validateStaticTables[F field.Element[F]](schema sc.Schema[F]) []error {
	var errors []error

	for iter, mid := schema.Modules(), 0; iter.HasNext(); mid++ {
		var mod = iter.Next()
		if mod.IsStatic() {
			if n := uint(len(mod.StaticContents())); n == 0 || n&(n-1) != 0 {
				err := fmt.Errorf("height (%d) of static table \"%s\" not power-of-two", n, mod.Name())
				errors = append(errors, err)
			}
		}
	}

	return errors
}

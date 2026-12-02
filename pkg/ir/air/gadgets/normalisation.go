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
package gadgets

import (
	"fmt"
	"math"

	"github.com/LFDT-Lineth/zkc/pkg/ir/air"
	"github.com/LFDT-Lineth/zkc/pkg/ir/assignment"
	"github.com/LFDT-Lineth/zkc/pkg/ir/term"
	"github.com/LFDT-Lineth/zkc/pkg/schema/register"
	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/util/field"
	"github.com/LFDT-Lineth/zkc/pkg/util/source/sexp"
)

// Normalise constructs an expression representing the normalised value of e.
// That is, an expression which is 0 when e is 0, and 1 when e is non-zero.
// This is done by introducing a computed column to hold the (pseudo)
// multiplicative inverse of e.
func Normalise[F field.Element[F]](e air.Term[F], module air.ModuleBuilder[F]) air.Term[F] {
	// Construct pseudo multiplicative inverse of e.
	ie := applyPseudoInverseGadget(e, module)
	// Return e * e⁻¹.
	return term.Product(e, ie)
}

// applyPseudoInverseGadget constructs an expression representing the
// (pseudo) multiplicative inverse of another expression.  Since this cannot be computed
// directly using arithmetic constraints, it is done by adding a new computed
// column which holds the multiplicative inverse.  Constraints are also added to
// ensure it really holds the inverted value.
func applyPseudoInverseGadget[F field.Element[F]](e air.Term[F], module air.ModuleBuilder[F]) air.Term[F] {
	var (
		// Determine computed column name
		name = pseudoInverseLisp(e, true, module).String(false)
		// Look up column
		index, ok = module.HasRegister(name)
		// Indicate column has "field element width".
		bitwidth uint = math.MaxUint
		// Default padding
		zero F
	)
	// Add new column (if it does not already exist)
	if !ok {
		// Add computed register.
		index = module.NewRegister(register.NewComputed[F](name, bitwidth, zero))
		target := register.NewRef(module.Id(), index)
		// Add inverse assignment
		module.AddAssignment(assignment.NewPseudoInverse(target, e))
		// Construct proof of 1/e
		inv_e := term.FieldAccess[F, air.Term[F]](index, 0)
		// Construct e/e
		e_inv_e := term.Product[F, air.Term[F]](e, inv_e)
		// Construct 1 == e/e
		one_e_e := term.Subtract(term.Const64[F, air.Term[F]](1), e_inv_e)
		// Construct (e != 0) ==> (1 == e/e)
		e_implies_one_e_e := term.Product(e, one_e_e)
		l_name := fmt.Sprintf("%s <=", name)
		module.AddConstraint(air.NewVanishingConstraint(l_name, module.Id(), util.None[int](), e_implies_one_e_e))
	}
	// Done
	return term.FieldAccess[F, air.Term[F]](index, 0)
}

// Convert air term into a simple S-Expression, for example so it can be
// printed.
func pseudoInverseLisp[F field.Element[F]](e air.Term[F], global bool, mapping register.Map[F]) sexp.SExp {
	return sexp.NewList([]sexp.SExp{
		sexp.NewSymbol("inv"),
		e.Lisp(global, mapping),
	})
}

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
package gogen

import (
	"fmt"

	util_math "github.com/LFDT-Lineth/zkc/pkg/util/math"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm/internal/descriptor"
)

// emitRegisterDecls declares the registers of a module, from the given offset
// onwards, as struct fields with the given names (indexed as the registers).
func (g *generator[W]) emitRegisterDecls(c *code, offset uint, names []string, rmap descriptor.RegisterMap[W]) {
	var regs = rmap.Registers()
	// Iterate data and stamp lines
	for i := offset; i < rmap.Width(); i++ {
		var (
			r  = regs[i]
			dt = g.dataTypeOf(r)
		)
		//
		c.linef("%s %s // %s ", names[i], dt, r.Name().String())
	}
}

func (g *generator[W]) dataTypeOf(r descriptor.Register[W]) string {
	var (
		bitwidth = g.bitWidthOf(r)
		np2      = util_math.NextPowerOfTwo(bitwidth)
	)
	//
	return fmt.Sprintf("uint%d", max(8, np2))
}

func (g *generator[W]) bitWidthOf(r descriptor.Register[W]) uint {
	var (
		fieldWidth = g.program.Field().BitLen()
		bitwidth   = r.Bitwidth().UnwrapOr(fieldWidth)
	)
	//
	return bitwidth
}

// Return the bitwidth of a given register rounded up to the nearest whole byte.
// E.g. for a register of width 7, return 8, etc.
func (g *generator[W]) byteWidthOf(r descriptor.Register[W]) uint {
	var (
		bitwidth = g.bitWidthOf(r)
		nBytes   = (bitwidth + 7) / 8
	)
	// Round up to nearest byte
	return nBytes * 8
}

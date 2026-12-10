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
	"fmt"
	"math/big"
	"sync"

	"github.com/LFDT-Lineth/zkc/pkg/util/math"
)

// mulShape describes a multiplication "target = k · s0 · … · sn" in terms of
// the widths of the registers involved, which is all that determines how it is
// split.
type mulShape struct {
	// bandwidth is the largest number of bits any sum may occupy.
	bandwidth uint
	// registerWidth is the widest register which may hold data.
	registerWidth uint
	// staticWidth is the widest register which a static table can range check.
	staticWidth uint
	// constant is the constant k.
	constant *big.Int
	// operands gives the widths of the registers holding each operand, least
	// significant first.
	operands [][]uint
	// target gives the widths of the registers holding the target, least
	// significant first.
	target []uint
}

func (p mulShape) key() string {
	return fmt.Sprintf("%d/%d/%d/%s/%v/%v", p.bandwidth, p.registerWidth, p.staticWidth, p.constant.Text(16),
		p.operands, p.target)
}

// mulSpan identifies a contiguous range of bits within a value.
type mulSpan struct {
	offset, width uint
}

// mulPlan describes how a multiplication is split.
type mulPlan struct {
	// first is the width into which the registers of the first operand are cut.
	first uint
	// steps multiply further operands (or the constant) into the running
	// product, one at a time.
	steps []mulStep
}

// mulStep describes one step of a multiplication: the running product is
// multiplied by an operand (or by the constant) and written into cells.
type mulStep struct {
	// operand is the operand being multiplied in, or -1 for the constant.
	operand int
	// width is the width into which the registers of the operand (or the
	// constant) are cut.
	width uint
	// coefficient is the constant itself for a constant step and, otherwise,
	// a constant multiplied into every partial product.
	coefficient *big.Int
	// cell is the width into which the result is cut.
	cell uint
	// total is the number of bits in the result.
	total uint
	// carries gives the width of the carry out of each cell, or zero if it has
	// none.
	carries []uint
	// merged identifies each cell which holds nothing but the carry out of the
	// cell below.  Such a cell needs no instruction of its own: the cell below
	// writes its carry directly into it.
	merged []bool
}

// mulFactor is one piece of the operand of a step, as seen by the planner.
type mulFactor struct {
	offset uint
	// maximum is the largest value this piece contributes to a partial
	// product (i.e. including any coefficient).
	maximum *big.Int
}

// mulCost is the cost of a plan.  Costs are compared lexicographically.
type mulCost struct {
	// registers is the number of registers allocated.
	registers uint
	// wide is the number of those too wide for a static range table.
	wide uint
	// terms is the number of partial products.
	terms uint
}

func (p mulCost) add(o mulCost) mulCost {
	return mulCost{p.registers + o.registers, p.wide + o.wide, p.terms + o.terms}
}

func (p mulCost) less(o mulCost) bool {
	switch {
	case p.registers != o.registers:
		return p.registers < o.registers
	case p.wide != o.wide:
		return p.wide < o.wide
	default:
		return p.terms < o.terms
	}
}

// mulState is a partial plan, along with the pieces of its running product.
type mulState struct {
	spans []mulSpan
	cost  mulCost
	first uint
	steps []mulStep
}

// mulPlans caches the plan for each shape of multiplication, since the same
// shape typically arises many times within a program.
var mulPlans sync.Map

// planMultiplication determines how to split a multiplication of the given
// shape.  Each operand is cut into pieces and each result into cells, where
// every register is cut independently into parts of (at most) some width.
// Such a choice of widths is valid provided no sum can exceed the bandwidth
// when every piece holds its largest value.  Amongst the valid choices, that
// allocating the fewest registers is chosen (see mulCost).
//
// Only "balanced" widths are considered: for each number of parts a register
// can be cut into, the smallest width which achieves it.  These need not
// divide the register width (e.g. a 32-bit register cut in three has parts of
// 11, 11 and 10 bits).
func planMultiplication(shape mulShape) *mulPlan {
	var (
		key  = shape.key()
		best *mulState
	)
	//
	if plan, ok := mulPlans.Load(key); ok {
		return plan.(*mulPlan)
	}
	// The constant is either multiplied into the first operand beforehand, or
	// folded into the partial products of the first step as a coefficient.
	for _, constantStep := range []bool{false, true} {
		var (
			single = len(shape.operands) == 1
			unit   = shape.constant.Cmp(big.NewInt(1)) == 0
		)
		// A single operand has no other step to fold the constant into, whilst
		// multiplying by one is pointless when there is another step.
		if (single && !constantStep) || (!single && unit && constantStep) {
			continue
		}
		//
		if state := searchMultiplication(shape, constantStep); state != nil && (best == nil || state.cost.less(best.cost)) {
			best = state
		}
	}
	//
	if best == nil {
		panic(fmt.Sprintf("cannot split multiplication (operands %v, target %v) within a bandwidth of %d bits",
			shape.operands, shape.target, shape.bandwidth))
	}
	//
	plan := &mulPlan{best.first, best.steps}
	mulPlans.Store(key, plan)
	//
	return plan
}

// searchMultiplication finds the cheapest plan for a multiplication which
// either does, or does not, begin with a step multiplying by the constant.
// The steps are planned in order, retaining the cheapest partial plan for each
// width of cell the running product can be held in.
func searchMultiplication(shape mulShape, constantStep bool) *mulState {
	var (
		one         = big.NewInt(1)
		states      []*mulState
		accumulator = maxValue(math.Sum(shape.operands[0]...))
		steps       []mulStep
	)
	//
	if constantStep {
		steps = append(steps, mulStep{operand: -1, coefficient: shape.constant})
	}
	//
	for i := 1; i < len(shape.operands); i++ {
		var coefficient = one
		//
		if i == 1 && !constantStep {
			coefficient = shape.constant
		}
		//
		steps = append(steps, mulStep{operand: i, coefficient: coefficient})
	}
	// Initially, the running product is the first operand.
	for _, width := range candidateWidths(shape.operands[0], shape.registerWidth) {
		states = append(states, &mulState{
			spans: cutSpans(shape.operands[0], width),
			cost:  cutCost(shape.operands[0], width, shape.staticWidth),
			first: width,
		})
	}
	//
	for i, step := range steps {
		var (
			last   = i+1 == len(steps)
			limbs  = shape.target
			next   = make(map[uint]*mulState)
			order  []uint
			widths = []uint{0}
		)
		// Determine the largest value of the product.
		if step.operand >= 0 {
			accumulator.Mul(accumulator, maxValue(math.Sum(shape.operands[step.operand]...)))
			widths = candidateWidths(shape.operands[step.operand], shape.registerWidth)
		}
		//
		accumulator.Mul(accumulator, step.coefficient)
		// An intermediate product is held in full, whilst the final product is
		// held in the target.
		if !last {
			limbs = []uint{uint(accumulator.BitLen())}
		}
		//
		step.total = math.Sum(limbs...)
		//
		for _, state := range states {
			for _, width := range widths {
				for _, cell := range candidateWidths(limbs, shape.registerWidth) {
					var (
						nstep   = step
						factors []mulFactor
						cost    = state.cost
					)
					//
					nstep.cell = cell
					//
					if step.operand >= 0 {
						nstep.width = width
						factors = registerFactors(shape.operands[step.operand], width, step.coefficient)
						cost = cost.add(cutCost(shape.operands[step.operand], width, shape.staticWidth))
					} else {
						// The constant is cut on the same grid as the result.
						nstep.width = cell
						factors = constantFactors(step.coefficient, cell)
					}
					//
					var (
						cells           = cutSpans(limbs, cell)
						carries, merged = layoutCells(state.spans, factors, cells, step.total, shape)
						key             = cell
					)
					//
					if carries == nil {
						continue
					} else if last {
						key = 0
					}
					//
					nstep.carries, nstep.merged = carries, merged
					cost = cost.add(cellCost(limbs, cell, carries, merged, !last, shape.staticWidth))
					cost.terms += uint(len(state.spans) * len(factors))
					//
					if current, ok := next[key]; !ok || cost.less(current.cost) {
						if !ok {
							order = append(order, key)
						}
						//
						next[key] = &mulState{cells, cost, state.first,
							append(append([]mulStep{}, state.steps...), nstep)}
					}
				}
			}
		}
		//
		states = states[:0]
		//
		for _, key := range order {
			states = append(states, next[key])
		}
		// Subsequently, the running product is any value of the given width.
		accumulator = maxValue(step.total)
	}
	//
	if len(states) == 0 {
		return nil
	}
	//
	return states[0]
}

// layoutCells determines the carries required when multiplying the given
// pieces by the given factors and writing the result into the given cells.
// Each carry is given the narrowest width from a small set (so that carries
// share range checks) which can hold it.  A cell which has no partial products
// (and no carry out) is nothing but the carry out of the cell below, and is
// merged with it: that carry takes the width of the cell and is written
// directly into it.  This returns nil if some sum can exceed the bandwidth.
func layoutCells(pieces []mulSpan, factors []mulFactor, cells []mulSpan, total uint, shape mulShape,
) (carries []uint, merged []bool) {
	var (
		sums  = make([]big.Int, len(cells))
		index = cellIndex(cells, total)
		// largest value of the incoming carry
		carry big.Int
		// largest value permitted by the width of the incoming carry
		declared big.Int
	)
	// Sum the largest value of the partial products of each cell.
	for _, piece := range pieces {
		var maximum = maxValue(piece.width)
		//
		for _, factor := range factors {
			var (
				offset  = piece.offset + factor.offset
				product = new(big.Int).Mul(maximum, factor.maximum)
			)
			//
			if !fitsBandwidth(product, shape.bandwidth) {
				return nil, nil
			} else if offset < total {
				var cell = index[offset]
				//
				product.Lsh(product, offset-cells[cell].offset)
				sums[cell].Add(&sums[cell], product)
			}
		}
	}
	//
	carries, merged = make([]uint, len(cells)), make([]bool, len(cells))
	// Thread the carries.
	for i, cell := range cells {
		// A merged cell is the carry out of the cell below, hence has no sum.
		if merged[i] {
			continue
		} else if !fitsBandwidth(new(big.Int).Add(&sums[i], &declared), shape.bandwidth) {
			return nil, nil
		}
		//
		carry.Add(&carry, &sums[i])
		carry.Rsh(&carry, cell.width)
		declared.SetUint64(0)
		// The final cell has no carry out.
		if i+1 == len(cells) || carry.Sign() == 0 {
			carry.SetUint64(0)
			continue
		}
		// Merge with the cell above when it holds this carry and nothing else:
		// it has no partial products, it is wide enough for the carry (hence
		// has no carry out itself), and together the two fit the bandwidth.
		if next := cells[i+1].width; sums[i+1].Sign() == 0 && uint(carry.BitLen()) <= next &&
			cell.width+next <= shape.bandwidth {
			carries[i], merged[i+1] = next, true

			carry.SetUint64(0)
			//
			continue
		}
		//
		carries[i] = carryWidth(uint(carry.BitLen()), cell.width, &sums[i+1], shape)
		//
		if carries[i] == 0 {
			return nil, nil
		}
		//
		declared.Set(maxValue(carries[i]))
	}
	//
	return carries, merged
}

// carryWidth determines the width of a carry which needs at least the given
// number of bits.  The carry and its cell together cannot exceed the
// bandwidth, and nor can the sum (next) into which the carry flows.  This
// returns zero if no width will do.
func carryWidth(bits uint, cell uint, next *big.Int, shape mulShape) uint {
	if cell >= shape.bandwidth {
		return 0
	}
	//
	var limit = shape.bandwidth - cell
	//
	for _, width := range []uint{min(shape.staticWidth, limit), min(shape.registerWidth, limit), limit, bits} {
		if width >= bits && width <= limit &&
			fitsBandwidth(new(big.Int).Add(next, maxValue(width)), shape.bandwidth) {
			return width
		}
	}
	//
	return 0
}

// candidateWidths returns the widths into which registers of the given widths
// could usefully be cut, widest first.  For each number of parts the widest
// register can be cut into, this is the smallest width which achieves it.
func candidateWidths(limbs []uint, registerWidth uint) []uint {
	var (
		widest uint
		widths []uint
	)
	//
	for _, limb := range limbs {
		widest = max(widest, min(limb, registerWidth))
	}
	//
	for n := uint(1); n <= widest; n++ {
		var width = (widest + n - 1) / n
		//
		if len(widths) == 0 || widths[len(widths)-1] != width {
			widths = append(widths, width)
		}
	}
	// A value with no bits has nothing to cut.
	if len(widths) == 0 {
		widths = []uint{1}
	}
	//
	return widths
}

// cutSpans cuts registers of the given widths into parts of at most the given
// width, returning the span of each part within the overall value.
func cutSpans(limbs []uint, width uint) []mulSpan {
	var (
		spans  []mulSpan
		offset uint
	)
	//
	for _, limb := range limbs {
		for done := uint(0); done < limb; done += width {
			spans = append(spans, mulSpan{offset + done, min(width, limb-done)})
		}
		//
		offset += limb
	}
	//
	return spans
}

// cutCost determines the cost of cutting registers of the given widths into
// pieces of at most the given width.  A register which is narrow enough is its
// own piece, and costs nothing.
func cutCost(limbs []uint, width uint, staticWidth uint) mulCost {
	var cost mulCost
	//
	for _, limb := range limbs {
		if limb > width {
			cost = cost.add(spansCost(cutSpans([]uint{limb}, width), staticWidth))
		}
	}
	//
	return cost
}

// cellCost determines the cost of the cells and carries of a step.  The cells
// of an intermediate product are all fresh registers, whilst a cell of the
// final product which covers a whole target register is that register.  A
// carry written directly into the cell above (see layoutCells) is not a
// register in its own right.
func cellCost(limbs []uint, width uint, carries []uint, merged []bool, intermediate bool, staticWidth uint,
) mulCost {
	var cost mulCost
	//
	if intermediate {
		cost = spansCost(cutSpans(limbs, width), staticWidth)
	} else {
		cost = cutCost(limbs, width, staticWidth)
	}
	//
	for i, carry := range carries {
		if carry == 0 || merged[i+1] {
			continue
		}
		//
		cost.registers++
		//
		if carry > staticWidth {
			cost.wide++
		}
	}
	//
	return cost
}

func spansCost(spans []mulSpan, staticWidth uint) mulCost {
	var cost = mulCost{registers: uint(len(spans))}
	//
	for _, span := range spans {
		if span.width > staticWidth {
			cost.wide++
		}
	}
	//
	return cost
}

// registerFactors returns the pieces of an operand held in registers of the
// given widths, when each is cut into pieces of at most the given width.
func registerFactors(limbs []uint, width uint, coefficient *big.Int) []mulFactor {
	var factors []mulFactor
	//
	for _, span := range cutSpans(limbs, width) {
		var maximum = maxValue(span.width)
		//
		factors = append(factors, mulFactor{span.offset, maximum.Mul(maximum, coefficient)})
	}
	//
	return factors
}

// constantFactors cuts a constant into pieces of the given width, omitting any
// which are zero.
func constantFactors(constant *big.Int, width uint) []mulFactor {
	var (
		factors []mulFactor
		mask    = maxValue(width)
		rest    = new(big.Int).Set(constant)
	)
	//
	for offset := uint(0); rest.Sign() != 0; offset += width {
		if piece := new(big.Int).And(rest, mask); piece.Sign() != 0 {
			factors = append(factors, mulFactor{offset, piece})
		}
		//
		rest.Rsh(rest, width)
	}
	//
	return factors
}

// maxValue returns the largest value which fits within the given width.
func maxValue(width uint) *big.Int {
	var value = big.NewInt(1)
	//
	value.Lsh(value, width)
	//
	return value.Sub(value, big.NewInt(1))
}

func fitsBandwidth(value *big.Int, bandwidth uint) bool {
	return uint(value.BitLen()) <= bandwidth
}

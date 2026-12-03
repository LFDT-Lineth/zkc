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
package stack

import (
	"slices"
	"testing"
)

// Push / PushAll / Pop observe LIFO order.
func Test_Stack_01(t *testing.T) {
	stack := NewStack[uint]()
	//
	if !stack.IsEmpty() || stack.Len() != 0 {
		t.Errorf("new stack not empty (%d items)", stack.Len())
	}
	//
	stack.Push(1)
	stack.PushAll([]uint{2, 3})
	//
	if stack.IsEmpty() || stack.Len() != 3 {
		t.Errorf("expected 3 items, got %d", stack.Len())
	}
	//
	if items := stack.AsArray(); !slices.Equal(items, []uint{1, 2, 3}) {
		t.Errorf("expected [1 2 3], got %v", items)
	}
	//
	for _, expected := range []uint{3, 2, 1} {
		if item := stack.Pop(); item != expected {
			t.Errorf("expected %d, got %d", expected, item)
		}
	}
	//
	if !stack.IsEmpty() {
		t.Errorf("expected empty stack, got %v", stack.AsArray())
	}
}

// Peek / Top observe the stack without modifying its length.
func Test_Stack_02(t *testing.T) {
	stack := NewStack[uint]()
	stack.PushAll([]uint{1, 2, 3})
	//
	for offset, expected := range []uint{3, 2, 1} {
		if item := stack.Peek(uint(offset)); item != expected {
			t.Errorf("expected %d at offset %d, got %d", expected, offset, item)
		}
	}
	//
	if top := *stack.Top(); top != 3 {
		t.Errorf("expected 3 on top, got %d", top)
	}
	// Top provides a reference into the stack
	*stack.Top() = 4
	//
	if stack.Len() != 3 {
		t.Errorf("expected 3 items, got %d", stack.Len())
	}
	//
	if item := stack.Pop(); item != 4 {
		t.Errorf("expected 4, got %d", item)
	}
}

// Clear empties the stack, leaving it reusable.
func Test_Stack_03(t *testing.T) {
	stack := NewStack[uint]()
	stack.PushAll([]uint{1, 2, 3})
	stack.Clear()
	//
	if !stack.IsEmpty() {
		t.Errorf("expected empty stack, got %v", stack.AsArray())
	}
	//
	stack.Push(4)
	//
	if items := stack.AsArray(); !slices.Equal(items, []uint{4}) {
		t.Errorf("expected [4], got %v", items)
	}
}

// Out-of-bounds accesses panic.
func Test_Stack_04(t *testing.T) {
	stack := NewStack[uint]()
	//
	checkPanics(t, "Pop on empty stack", func() { stack.Pop() })
	checkPanics(t, "Top on empty stack", func() { stack.Top() })
	checkPanics(t, "Peek on empty stack", func() { stack.Peek(0) })
	//
	stack.Push(1)
	//
	checkPanics(t, "Peek beyond bottom of stack", func() { stack.Peek(1) })
}

// Worklist ignores items which have already been pushed or marked.
func Test_Worklist_01(t *testing.T) {
	var worklist Worklist
	//
	worklist.Push(1)
	worklist.Push(2)
	worklist.Push(1)
	//
	if worklist.Size() != 2 {
		t.Errorf("expected 2 items, got %d", worklist.Size())
	}
	//
	if item := worklist.Pop(); item != 2 {
		t.Errorf("expected 2, got %d", item)
	}
	// Popped items remain visited, hence cannot be pushed again.
	worklist.Push(2)
	// Marked items are visited without ever being on the worklist.
	worklist.Mark(3)
	worklist.Push(3)
	//
	if worklist.Size() != 1 {
		t.Errorf("expected 1 item, got %d", worklist.Size())
	}
	//
	for _, item := range []uint{1, 2, 3} {
		if !worklist.Visited(item) {
			t.Errorf("expected %d visited", item)
		}
	}
	//
	if worklist.Visited(4) {
		t.Errorf("unexpected visit of 4")
	}
	//
	if item := worklist.Pop(); item != 1 {
		t.Errorf("expected 1, got %d", item)
	}
	//
	if worklist.Size() != 0 {
		t.Errorf("expected empty worklist, got %d items", worklist.Size())
	}
}

// ===================================================================
// Test Helpers
// ===================================================================

func checkPanics(t *testing.T, name string, fn func()) {
	t.Helper()
	//
	defer func() {
		if recover() == nil {
			t.Errorf("%s: expected panic", name)
		}
	}()
	//
	fn()
}

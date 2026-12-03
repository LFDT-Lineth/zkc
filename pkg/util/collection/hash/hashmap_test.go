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
package hash

import (
	"testing"

	"github.com/LFDT-Lineth/zkc/pkg/util"
)

func Test_HashMap_01(t *testing.T) {
	items := []uint{1, 2, 3, 4, 3, 2, 1}
	check_HashMap(t, items)
}

func Test_HashMap_02(t *testing.T) {
	items := util.GenerateRandomUints(10, 32)
	check_HashMap(t, items)
}

func Test_HashMap_03(t *testing.T) {
	items := util.GenerateRandomUints(100, 32)
	check_HashMap(t, items)
}

func Test_HashMap_04(t *testing.T) {
	items := util.GenerateRandomUints(1000, 32)
	check_HashMap(t, items)
}

func Test_HashMap_05(t *testing.T) {
	items := util.GenerateRandomUints(100000, 32)
	check_HashMap(t, items)
}

// Colliding keys are held separately, and existing keys are overwritten.
func Test_HashMap_06(t *testing.T) {
	hmap := NewMap[testKey, uint](0)
	// Keys 0, 16 and 32 all collide
	for _, key := range []uint{0, 16, 32, 1} {
		if hmap.Insert(testKey{key}, key) {
			t.Errorf("unexpected key %d: %s", key, hmap.String())
		}
	}
	//
	if !hmap.Insert(testKey{16}, 99) {
		t.Errorf("missing key 16: %s", hmap.String())
	}
	//
	check_HashMapContents(t, hmap, map[uint]uint{0: 0, 16: 99, 32: 32, 1: 1})
	//
	if hmap.MaxBucket() != 3 {
		t.Errorf("expected largest bucket of 3 items, got %d: %s", hmap.MaxBucket(), hmap.String())
	}
	// Missing keys, both with (48) and without (2) a colliding key.
	for _, key := range []uint{48, 2} {
		if hmap.ContainsKey(testKey{key}) {
			t.Errorf("unexpected key %d: %s", key, hmap.String())
		} else if v, ok := hmap.Get(testKey{key}); ok {
			t.Errorf("unexpected item %d=>%d: %s", key, v, hmap.String())
		}
	}
}

func TestSlow_HashMap_08(t *testing.T) {
	items := util.GenerateRandomUints(100000, 64)
	check_HashMap(t, items)
}

func TestSlow_HashMap_09(t *testing.T) {
	items := util.GenerateRandomUints(100000, 128)
	check_HashMap(t, items)
}

// ===================================================================
// Test Helpers
// ===================================================================

func check_HashMap(t *testing.T, items []uint) {
	t.Parallel()
	//
	gmap := initGoMap(items)
	hmap := NewMap[testKey, uint](0)
	// Insert items
	for key, val := range gmap {
		hmap.Insert(testKey{key}, val)
	}
	//
	check_HashMapContents(t, hmap, gmap)
	// Rebuild the same map by counting occurrences using Update
	umap := NewMap[testKey, uint](0)
	seen := make(map[uint]bool)
	//
	for _, item := range items {
		if umap.Update(testKey{item}, func(n uint) uint { return n + 1 }, 1) != seen[item] {
			t.Errorf("incorrect update of key %d (seen=%t): %s", item, seen[item], umap.String())
		}

		seen[item] = true
	}
	//
	check_HashMapContents(t, umap, gmap)
}

// Check a given hash map holds exactly the key-value pairs of a given Go map.
func check_HashMapContents(t *testing.T, hmap *Map[testKey, uint], gmap map[uint]uint) {
	t.Helper()
	// Sanity check number of unique items
	if hmap.Size() != uint(len(gmap)) {
		t.Errorf("expected %d items, got %d: %s", len(gmap), hmap.Size(), hmap.String())
	}
	// Sanity check containership
	for key, val := range gmap {
		if !hmap.ContainsKey(testKey{key}) {
			t.Errorf("missing key %d: %s", key, hmap.String())
		} else if v, ok := hmap.Get(testKey{key}); !ok {
			t.Errorf("missing item %d=>%d: %s", key, val, hmap.String())
		} else if v != val {
			t.Errorf("expecting %d=>%d, got %d=>%d: %s", key, val, key, v, hmap.String())
		}
	}
	// Sanity check iteration, where collecting a clone leaves the original
	// iterator untouched.
	var (
		keyValues = hmap.KeyValues()
		pairs     = keyValues.Clone().Collect()
		seen      = make(map[uint]bool)
	)
	//
	if len(pairs) != len(gmap) {
		t.Errorf("expected %d key-value pairs, got %d: %s", len(gmap), len(pairs), hmap.String())
	}
	//
	for _, pair := range pairs {
		key := pair.Left.value
		//
		if val, ok := gmap[key]; !ok || val != pair.Right || seen[key] {
			t.Errorf("unexpected key-value pair %d=>%d: %s", key, pair.Right, hmap.String())
		}

		seen[key] = true
		//
		if !keyValues.HasNext() {
			t.Fatalf("iterator ended before %d=>%d: %s", key, pair.Right, hmap.String())
		} else if next := keyValues.Next(); next != pair {
			t.Errorf("expected next pair %d=>%d, got %d=>%d", key, pair.Right, next.Left.value, next.Right)
		}
	}
	//
	if keyValues.HasNext() {
		t.Errorf("expected %d key-value pairs, got more: %s", len(pairs), hmap.String())
	}
}

func initGoMap(items []uint) map[uint]uint {
	gmap := make(map[uint]uint)
	//
	for _, v := range items {
		if w, ok := gmap[v]; ok {
			gmap[v] = w + 1
		} else {
			gmap[v] = 1
		}
	}
	//
	return gmap
}

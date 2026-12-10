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
package util

import (
	"testing"

	"github.com/LFDT-Lineth/zkc/pkg/trace"
	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/array"
	"github.com/LFDT-Lineth/zkc/pkg/util/field/gf8209"
)

func TestApplyTraceOverridesValueRepresentability(t *testing.T) {
	tests := []struct {
		name        string
		value       string
		splitColumn bool
		wantErr     bool
	}{
		{
			name:    "negative value",
			value:   "-1",
			wantErr: true,
		},
		{
			name:    "value equal to field modulus",
			value:   "8209",
			wantErr: true,
		},
		{
			name:        "unrepresentable final limb",
			value:       "0x800000",
			splitColumn: true,
			wantErr:     true,
		},
		{
			name:        "representable out-of-width value",
			value:       "0x10000",
			splitColumn: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var (
				descriptor trace.ModuleDescriptor
				columns    []array.Array[gf8209.Element]
			)
			if test.splitColumn {
				descriptor = trace.NewModuleDescriptor("f", []trace.ColumnDescriptor{
					trace.NewColumnDescriptor("probe'0", util.Some[uint](8)),
					trace.NewColumnDescriptor("probe'1", util.Some[uint](8)),
				})
				columns = []array.Array[gf8209.Element]{
					array.NewStaticArray[gf8209.Element](8, gf8209.New(0)),
					array.NewStaticArray[gf8209.Element](8, gf8209.New(0)),
				}
			} else {
				descriptor = trace.NewModuleDescriptor("f", []trace.ColumnDescriptor{
					trace.NewColumnDescriptor("probe", util.Some[uint](16)),
				})
				columns = []array.Array[gf8209.Element]{
					array.NewStaticArray[gf8209.Element](16, gf8209.New(0)),
				}
			}

			shard := trace.NewShard([]trace.Module[gf8209.Element]{
				trace.NewModule(descriptor, columns...),
			})

			_, err := applyTraceOverrides(shard, []traceOverride{{
				Module: "f",
				Column: "probe",
				Row:    0,
				Value:  test.value,
			}})
			if (err != nil) != test.wantErr {
				t.Fatalf("got error %v, wantErr %t", err, test.wantErr)
			}
		})
	}
}

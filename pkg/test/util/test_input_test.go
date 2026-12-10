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

	coreutil "github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/bit"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm"
)

func TestParseJsonTestInputFileCorruptOverrides(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{
			name:  "valid override",
			input: `{"data":"0x0001","$corrupt":[{"module":"f","column":"probe","row":0,"value":"0x10000"}]}`,
		},
		{
			name:    "missing module",
			input:   `{"data":"0x0001","$corrupt":[{"column":"probe","row":0,"value":"0x10000"}]}`,
			wantErr: true,
		},
		{
			name:    "missing column",
			input:   `{"data":"0x0001","$corrupt":[{"module":"f","row":0,"value":"0x10000"}]}`,
			wantErr: true,
		},
		{
			name:    "missing row",
			input:   `{"data":"0x0001","$corrupt":[{"module":"f","column":"probe","value":"0x10000"}]}`,
			wantErr: true,
		},
		{
			name:    "null row",
			input:   `{"data":"0x0001","$corrupt":[{"module":"f","column":"probe","row":null,"value":"0x10000"}]}`,
			wantErr: true,
		},
		{
			name:    "missing value",
			input:   `{"data":"0x0001","$corrupt":[{"module":"f","column":"probe","row":0}]}`,
			wantErr: true,
		},
		{
			name:    "unknown field",
			input:   `{"data":"0x0001","$corrupt":[{"module":"f","column":"probe","row":0,"value":"0x10000","extra":true}]}`,
			wantErr: true,
		},
		{
			name:    "null overrides",
			input:   `{"data":"0x0001","$corrupt":null}`,
			wantErr: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			data, overrides, err := parseJsonTestInputFile([]byte(test.input))
			if test.wantErr {
				if err == nil {
					t.Fatal("expected an error")
				}

				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if got, want := len(overrides), 1; got != want {
				t.Fatalf("got %d overrides, want %d", got, want)
			}

			override := overrides[0]
			if override.Module != "f" || override.Column != "probe" || override.Row != 0 || override.Value != "0x10000" {
				t.Fatalf("unexpected override: %+v", override)
			}

			if got, want := data["data"], bit.NewArray([]byte{0x00, 0x01}, 16, bit.BigEndian); !got.Equals(want) {
				t.Fatalf("unexpected input data: got %v, want %v", got, want)
			}
		})
	}
}

func TestTraceOverrideShardingValidation(t *testing.T) {
	sharding := coreutil.Some(vm.NewStaticShardingStrategy("main", 1, 1))
	tests := []struct {
		name      string
		overrides []traceOverride
		sharding  coreutil.Option[vm.ShardingStrategy]
		wantErr   bool
	}{
		{
			name:      "override with sharding",
			overrides: []traceOverride{{Module: "f", Column: "probe", Row: 0, Value: "8"}},
			sharding:  sharding,
			wantErr:   true,
		},
		{
			name:      "override without sharding",
			overrides: []traceOverride{{Module: "f", Column: "probe", Row: 0, Value: "8"}},
		},
		{
			name:     "sharding without override",
			sharding: sharding,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := validateTraceOverrideSharding(TestCase{
				vector:   TestVector{overrides: test.overrides},
				sharding: test.sharding,
			})
			if (err != nil) != test.wantErr {
				t.Fatalf("got error %v, wantErr %t", err, test.wantErr)
			}
		})
	}
}

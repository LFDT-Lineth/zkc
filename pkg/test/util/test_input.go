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
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/LFDT-Lineth/zkc/pkg/util/collection/bit"
	zkc_util "github.com/LFDT-Lineth/zkc/pkg/zkc/util"
)

type traceOverride struct {
	Module string `json:"module"`
	Column string `json:"column"`
	Row    uint   `json:"row"`
	Value  string `json:"value"`
}

func parseJsonTestInputFile(input []byte) (map[string]bit.Array, []traceOverride, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(input, &raw); err != nil {
		return nil, nil, err
	}

	var overrides []traceOverride

	if corruptRaw, ok := raw["$corrupt"]; ok {
		var entries *[]json.RawMessage
		if err := json.Unmarshal(corruptRaw, &entries); err != nil {
			return nil, nil, fmt.Errorf("invalid $corrupt specification: %w", err)
		}

		if entries == nil {
			return nil, nil, fmt.Errorf("invalid $corrupt specification: expected an array")
		}

		overrides = make([]traceOverride, 0, len(*entries))
		for i, entry := range *entries {
			var rawOverride struct {
				Module *string `json:"module"`
				Column *string `json:"column"`
				Row    *uint   `json:"row"`
				Value  *string `json:"value"`
			}

			decoder := json.NewDecoder(bytes.NewReader(entry))
			decoder.DisallowUnknownFields()

			if err := decoder.Decode(&rawOverride); err != nil {
				return nil, nil, fmt.Errorf("invalid $corrupt specification: override %d: %w", i, err)
			}

			if rawOverride.Module == nil || strings.TrimSpace(*rawOverride.Module) == "" {
				return nil, nil, fmt.Errorf("invalid $corrupt specification: override %d is missing a non-empty module", i)
			}

			if rawOverride.Column == nil || strings.TrimSpace(*rawOverride.Column) == "" {
				return nil, nil, fmt.Errorf("invalid $corrupt specification: override %d is missing a non-empty column", i)
			}

			if rawOverride.Row == nil {
				return nil, nil, fmt.Errorf("invalid $corrupt specification: override %d is missing row", i)
			}

			if rawOverride.Value == nil || strings.TrimSpace(*rawOverride.Value) == "" {
				return nil, nil, fmt.Errorf("invalid $corrupt specification: override %d is missing a non-empty value", i)
			}

			overrides = append(overrides, traceOverride{
				Module: *rawOverride.Module,
				Column: *rawOverride.Column,
				Row:    *rawOverride.Row,
				Value:  *rawOverride.Value,
			})
		}

		delete(raw, "$corrupt")
	}

	cleaned, err := json.Marshal(raw)
	if err != nil {
		return nil, nil, err
	}

	data, err := zkc_util.ParseJsonInputFile(cleaned)

	return data, overrides, err
}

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
package test

import (
	"testing"

	"github.com/LFDT-Lineth/zkc/pkg/test/util"
	"github.com/LFDT-Lineth/zkc/pkg/util/field"
	"github.com/LFDT-Lineth/zkc/pkg/util/source"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/compiler/codegen"
)

// ===================================================================
// Basic Tests
// ===================================================================

func Test_ZkcInvalid_Basic_01(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_01")
}

func Test_ZkcInvalid_Basic_02(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_02")
}

func Test_ZkcInvalid_Basic_03(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_03")
}

func Test_ZkcInvalid_Basic_04(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_04")
}

func Test_ZkcInvalid_Basic_05(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_05")
}

func Test_ZkcInvalid_Basic_06(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_06")
}

func Test_ZkcInvalid_Basic_07(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_07")
}

func Test_ZkcInvalid_Basic_08(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_08")
}

func Test_ZkcInvalid_Basic_09(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_09")
}

func Test_ZkcInvalid_Basic_10(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_10")
}

func Test_ZkcInvalid_Basic_11(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_11")
}

func Test_ZkcInvalid_Basic_12(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_12")
}

func Test_ZkcInvalid_Basic_13(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_13")
}

func Test_ZkcInvalid_Basic_14(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_14")
}

func Test_ZkcInvalid_Basic_15(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_15")
}

func Test_ZkcInvalid_Basic_16(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_16")
}

func Test_ZkcInvalid_Basic_17(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_17")
}

func Test_ZkcInvalid_Basic_18(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_18")
}

func Test_ZkcInvalid_Basic_19(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_19")
}

func Test_ZkcInvalid_Basic_20(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_20")
}

func Test_ZkcInvalid_Basic_21(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_21")
}

func Test_ZkcInvalid_Basic_22(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_22")
}
func Test_ZkcInvalid_Basic_23(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_23")
}
func Test_ZkcInvalid_Basic_24(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_24")
}
func Test_ZkcInvalid_Basic_25(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_25")
}
func Test_ZkcInvalid_Basic_26(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_26")
}
func Test_ZkcInvalid_Basic_27(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_27")
}

func Test_ZkcInvalid_Basic_28(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_28")
}
func Test_ZkcInvalid_Basic_29(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_29")
}
func Test_ZkcInvalid_Basic_30(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_30")
}
func Test_ZkcInvalid_Basic_31(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_31")
}

func Test_ZkcInvalid_Basic_32(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_32")
}

func Test_ZkcInvalid_Basic_33(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_33")
}

func Test_ZkcInvalid_Basic_34(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_34")
}

func Test_ZkcInvalid_Basic_35(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_35")
}

func Test_ZkcInvalid_Basic_36(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_36")
}

func Test_ZkcInvalid_Basic_37(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_37")
}

func Test_ZkcInvalid_Basic_38(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_38")
}

func Test_ZkcInvalid_Basic_39(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_39")
}

func Test_ZkcInvalid_Basic_40(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_40")
}

func Test_ZkcInvalid_Basic_41(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_41")
}

func Test_ZkcInvalid_Basic_42(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_42")
}

func Test_ZkcInvalid_Basic_43(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_43")
}

func Test_ZkcInvalid_Basic_44(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_44")
}

func Test_ZkcInvalid_Basic_45(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/basic_45")
}

// ===================================================================
// Native Field Tests
// ===================================================================
func Test_ZkcInvalid_Field_01(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/field_01")
}

func Test_ZkcInvalid_Field_02(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/field_02")
}

func Test_ZkcInvalid_Field_03(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/field_03")
}

func Test_ZkcInvalid_Field_04(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/field_04")
}

func Test_ZkcInvalid_Field_05(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/field_05")
}

func Test_ZkcInvalid_Field_06(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/field_06")
}

// ===================================================================
// If Tests
// ===================================================================

func Test_ZkcInvalid_If_01(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/if_01")
}

func Test_ZkcInvalid_If_02(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/if_02")
}

func Test_ZkcInvalid_If_03(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/if_03")
}

func Test_ZkcInvalid_If_04(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/if_04")
}

// ===================================================================
// Switch tests
// ===================================================================

func Test_ZkcInvalid_Switch_01(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/switch_01")
}

func Test_ZkcInvalid_Switch_02(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/switch_02")
}

func Test_ZkcInvalid_Switch_03(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/switch_03")
}

func Test_ZkcInvalid_Switch_Duplicate_Label_01(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/switch_duplicate_label_01")
}

func Test_ZkcInvalid_Switch_Duplicate_Label_02(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/switch_duplicate_label_02")
}

func Test_ZkcInvalid_Switch_Duplicate_Label_03(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/switch_duplicate_label_03")
}

func Test_ZkcInvalid_Switch_Duplicate_Label_04(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/switch_duplicate_label_04")
}

func Test_ZkcInvalid_Switch_Duplicate_Label_05(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/switch_duplicate_label_05")
}

func Test_ZkcInvalid_Switch_Duplicate_Label_06(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/switch_duplicate_label_06")
}

func Test_ZkcInvalid_Switch_Incomplete_Return_01(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/switch_incomplete_return_01")
}

func Test_ZkcInvalid_Switch_Two_Defaults_01(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/switch_two_defaults_01")
}

func Test_ZkcInvalid_Switch_Two_Defaults_02(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/switch_two_defaults_02")
}

func Test_ZkcInvalid_Switch_Two_Defaults_03(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/switch_two_defaults_03")
}

func Test_ZkcInvalid_Switch_Invalid_Label(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/switch_invalid_label_01")
}

// ===================================================================
// Constant Tests
// ===================================================================

func Test_ZkcInvalid_Const_01(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/const_01")
}

func Test_ZkcInvalid_Const_02(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/const_02")
}

func Test_ZkcInvalid_Const_03(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/const_03")
}

func Test_ZkcInvalid_Const_04(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/const_04")
}

func Test_ZkcInvalid_Const_05(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/const_05")
}

func Test_ZkcInvalid_Const_06(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/const_06")
}
func Test_ZkcInvalid_Const_07(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/const_07")
}
func Test_ZkcInvalid_Const_08(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/const_08")
}
func Test_ZkcInvalid_Const_09(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/const_09")
}

// ===================================================================
// While Tests
// ===================================================================

func Test_ZkcInvalid_While_01(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/while_01")
}

func Test_ZkcInvalid_While_02(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/while_02")
}

func Test_ZkcInvalid_While_03(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/while_03")
}

// ===================================================================
// For Tests
// ===================================================================

func Test_ZkcInvalid_For_01(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/for_01")
}

func Test_ZkcInvalid_For_02(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/for_02")
}

func Test_ZkcInvalid_For_03(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/for_03")
}

// ===================================================================
// Fixed-size array Tests
// ===================================================================

func Test_ZkcInvalid_FixedArray_01(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/fixed_array_01")
}

func Test_ZkcInvalid_FixedArray_02(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/fixed_array_02")
}

func Test_ZkcInvalid_FixedArray_03(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/fixed_array_03")
}

func Test_ZkcInvalid_FixedArray_04(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/fixed_array_04")
}

func Test_ZkcInvalid_FixedArray_05(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/fixed_array_05")
}

func Test_ZkcInvalid_FixedArray_06(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/fixed_array_06")
}

func Test_ZkcInvalid_FixedArray_07(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/fixed_array_07")
}

func Test_ZkcInvalid_FixedArray_08(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/fixed_array_08")
}

func Test_ZkcInvalid_FixedArray_09(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/fixed_array_09")
}

func Test_ZkcInvalid_FixedArray_10(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/fixed_array_10")
}

func Test_ZkcInvalid_FixedArray_11(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/fixed_array_11")
}

func Test_ZkcInvalid_FixedArray_12(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/fixed_array_12")
}

func Test_ZkcInvalid_FixedArray_13(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/fixed_array_13")
}

func Test_ZkcInvalid_FixedArray_14(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/fixed_array_14")
}

func Test_ZkcInvalid_FixedArray_15(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/fixed_array_15")
}

func Test_ZkcInvalid_FixedArray_16(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/fixed_array_16")
}

func Test_ZkcInvalid_FixedArray_17(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/fixed_array_17")
}

// ===================================================================
// Break Tests
// ===================================================================

func Test_ZkcInvalid_Break_01(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/break_01")
}

func Test_ZkcInvalid_Break_02(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/break_02")
}

func Test_ZkcInvalid_Break_03(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/break_03")
}

func Test_ZkcInvalid_Break_04(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/break_04")
}

// ===================================================================
// Continue Tests
// ===================================================================

func Test_ZkcInvalid_Continue_01(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/continue_01")
}

func Test_ZkcInvalid_Continue_02(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/continue_02")
}

// ===================================================================
// Bitwise Tests
// ===================================================================

func Test_ZkcInvalid_Bitwise_01(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/bitwise_01")
}

func Test_ZkcInvalid_Bitwise_02(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/bitwise_02")
}

func Test_ZkcInvalid_Bitwise_03(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/bitwise_03")
}

func Test_ZkcInvalid_Bitwise_04(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/bitwise_04")
}

func Test_ZkcInvalid_Bitwise_05(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/bitwise_05")
}

func Test_ZkcInvalid_Bitwise_06(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/bitwise_06")
}

func Test_ZkcInvalid_Bitwise_07(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/bitwise_07")
}

func Test_ZkcInvalid_Bitwise_08(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/bitwise_08")
}

func Test_ZkcInvalid_Bitwise_09(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/bitwise_09")
}

func Test_ZkcInvalid_Bitwise_10(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/bitwise_10")
}

func Test_ZkcInvalid_Bitwise_11(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/bitwise_11")
}

// ===================================================================
// Shift Tests
// ===================================================================

func Test_ZkcInvalid_Shift_01(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/shift_01")
}

func Test_ZkcInvalid_Shift_02(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/shift_02")
}

func Test_ZkcInvalid_Shift_03(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/shift_03")
}

func Test_ZkcInvalid_Shift_04(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/shift_04")
}

func Test_ZkcInvalid_Shift_05(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/shift_05")
}

func Test_ZkcInvalid_Shift_06(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/shift_06")
}

func Test_ZkcInvalid_Shift_07(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/shift_07")
}

func Test_ZkcInvalid_Shift_08(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/shift_08")
}

// ===================================================================
// Memory Tests
// ===================================================================

func Test_ZkcInvalid_Memory_01(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/memory_01")
}

func Test_ZkcInvalid_Memory_02(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/memory_02")
}

func Test_ZkcInvalid_Memory_03(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/memory_03")
}

func Test_ZkcInvalid_Memory_04(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/memory_04")
}

func Test_ZkcInvalid_Memory_05(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/memory_05")
}

func Test_ZkcInvalid_Memory_06(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/memory_06")
}

func Test_ZkcInvalid_Memory_07(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/memory_07")
}

func Test_ZkcInvalid_Memory_08(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/memory_08")
}

func Test_ZkcInvalid_Memory_09(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/memory_09")
}

func Test_ZkcInvalid_Memory_10(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/memory_10")
}

func Test_ZkcInvalid_Memory_11(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/memory_11")
}

func Test_ZkcInvalid_Memory_12(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/memory_12")
}

func Test_ZkcInvalid_Memory_13(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/memory_13")
}
func Test_ZkcInvalid_Memory_14(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/memory_14")
}
func Test_ZkcInvalid_Memory_15(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/memory_15")
}
func Test_ZkcInvalid_Memory_16(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/memory_16")
}
func Test_ZkcInvalid_Memory_17(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/memory_17")
}
func Test_ZkcInvalid_Memory_18(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/memory_18")
}
func Test_ZkcInvalid_Memory_19(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/memory_19")
}
func Test_ZkcInvalid_Memory_20(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/memory_20")
}
func Test_ZkcInvalid_Memory_21(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/memory_21")
}

// ===================================================================
// Felt assignment Tests
// ===================================================================

func Test_ZkcInvalid_Felt_Assignment_01(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/felt_assignment_01")
}

// ===================================================================
// Felt static table Tests
// ===================================================================

func Test_ZkcInvalid_Felt_Static_Table_01(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/felt_static_table_01")
}
func Test_ZkcInvalid_Felt_Static_Table_02(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/felt_static_table_02")
}
func Test_ZkcInvalid_Felt_Static_Table_03(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/felt_static_table_03")
}
func Test_ZkcInvalid_Felt_Static_Table_04(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/felt_static_table_04")
}

// ===================================================================
// Static Tests
// ===================================================================

func Test_ZkcInvalid_Static_01(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/static_01")
}

func Test_ZkcInvalid_Static_02(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/static_02")
}

func Test_ZkcInvalid_Static_03(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/static_03")
}

func Test_ZkcInvalid_Static_04(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/static_04")
}

func Test_ZkcInvalid_Static_05(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/static_05")
}

func Test_ZkcInvalid_Static_06(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/static_06")
}

func Test_ZkcInvalid_Static_07(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/static_07")
}

func Test_ZkcInvalid_Static_08(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/static_08")
}

func Test_ZkcInvalid_Static_09(t *testing.T) {
	// A static table with more rows than the maximum static height is rejected.
	checkZkcInvalidWith(t, "zkc/invalid/static_09", codegen.DEFAULT_CONFIG.MaxStaticHeight(4))
}

func Test_ZkcInvalid_Static_10(t *testing.T) {
	// A static table whose row count fits the maximum static height, but whose
	// power-of-two padded height exceeds it, is also rejected (5 rows pad to 8,
	// which exceeds a maximum of 6).
	checkZkcInvalidWith(t, "zkc/invalid/static_10", codegen.DEFAULT_CONFIG.MaxStaticHeight(6))
}

// ===================================================================
// Call Tests
// ===================================================================

func Test_ZkcInvalid_Call_01(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/call_01")
}

func Test_ZkcInvalid_Call_02(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/call_02")
}

func Test_ZkcInvalid_Call_03(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/call_03")
}
func Test_ZkcInvalid_Call_04(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/call_04")
}

func Test_ZkcInvalid_Call_05(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/call_05")
}

func Test_ZkcInvalid_Call_06(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/call_06")
}

func Test_ZkcInvalid_Call_07(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/call_07")
}

func Test_ZkcInvalid_Call_08(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/call_08")
}

func Test_ZkcInvalid_Call_09(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/call_09")
}

func Test_ZkcInvalid_Call_10(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/call_10")
}

func Test_ZkcInvalid_Call_11(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/call_11")
}

func Test_ZkcInvalid_Call_12(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/call_12")
}

func Test_ZkcInvalid_Call_13(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/call_13")
}

func Test_ZkcInvalid_Call_14(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/call_14")
}

// ===================================================================
// Division Tests
// ===================================================================

func Test_ZkcInvalid_Div_01(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/div_01")
}

func Test_ZkcInvalid_Div_02(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/div_02")
}

func Test_ZkcInvalid_Div_03(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/div_03")
}

func Test_ZkcInvalid_Div_04(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/div_04")
}

func Test_ZkcInvalid_Div_05(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/div_05")
}

func Test_ZkcInvalid_Div_06(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/div_06")
}

func Test_ZkcInvalid_Div_07(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/div_07")
}

// division by 0
func Test_ZkcInvalid_Div_08(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/div_08")
}

// unbraced division chain (a / b / c)
func Test_ZkcInvalid_Div_09(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/div_09")
}

// ===================================================================
// Multiplication Tests
// ===================================================================

// multiplication by 0
func Test_ZkcInvalid_Mul_01(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/mul_01")
}

// multiplication by a constant which is 0
func Test_ZkcInvalid_Mul_02(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/mul_02")
}

// field multiplication by 0
func Test_ZkcInvalid_Mul_03(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/mul_03")
}

// ===================================================================
// Remainder Tests
// ===================================================================

func Test_ZkcInvalid_Rem_01(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/rem_01")
}

func Test_ZkcInvalid_Rem_02(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/rem_02")
}

func Test_ZkcInvalid_Rem_03(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/rem_03")
}

func Test_ZkcInvalid_Rem_04(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/rem_04")
}

func Test_ZkcInvalid_Rem_05(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/rem_05")
}

// unbraced remainder chain (a % b % c)
func Test_ZkcInvalid_Rem_06(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/rem_06")
}

// ===================================================================
// Combined Division / Remainder ("/%") Tests
// ===================================================================

// single target
func Test_ZkcInvalid_DivMod_01(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/divmod_01")
}

// divmod chain (a /% b /% c)
func Test_ZkcInvalid_DivMod_02(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/divmod_02")
}

// division by 0
func Test_ZkcInvalid_DivMod_03(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/divmod_03")
}

// too many targets
func Test_ZkcInvalid_DivMod_04(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/divmod_04")
}

// braced divmod chain ((a /% b) /% c): the pair is not a uint operand
func Test_ZkcInvalid_DivMod_05(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/divmod_05")
}

// mismatched target widths (q:u16, r:u32)
func Test_ZkcInvalid_DivMod_06(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/divmod_06")
}

// mismatched operand widths (a:u32 /% b:u16)
func Test_ZkcInvalid_DivMod_07(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/divmod_07")
}

// divmod by overflowing cst
func Test_ZkcInvalid_DivMod_08(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/divmod_08")
}

// const declared for q or r
func Test_ZkcInvalid_DivMod_09(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/divmod_09")
}

// const declared for q or r
func Test_ZkcInvalid_DivMod_10(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/divmod_10")
}

// variable declared for both operand and result
func Test_ZkcInvalid_DivMod_11(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/divmod_11")
}

// variable declared for both result
func Test_ZkcInvalid_DivMod_12(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/divmod_12")
}

// ===================================================================
// Cast Tests
// ===================================================================

func Test_ZkcInvalid_Cast_01(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/cast_01")
}

func Test_ZkcInvalid_Cast_02(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/cast_02")
}

func Test_ZkcInvalid_Cast_03(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/cast_03")
}

// ===================================================================
// Type Tests
// ===================================================================

func Test_ZkcInvalid_Type_01(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/type_01")
}

func Test_ZkcInvalid_Type_02(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/type_02")
}

func Test_ZkcInvalid_Type_03(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/type_03")
}

func Test_ZkcInvalid_Type_04(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/type_04")
}

func Test_ZkcInvalid_Type_05(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/type_05")
}

func Test_ZkcInvalid_Type_06(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/type_06")
}

func Test_ZkcInvalid_Type_07(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/type_07")
}

func Test_ZkcInvalid_Type_08(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/type_08")
}

func Test_ZkcInvalid_Type_09(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/type_09")
}

func Test_ZkcInvalid_Type_10(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/type_10")
}

// ===================================================================
// Printf Tests
// ===================================================================

func Test_ZkcInvalid_Printf_01(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/printf_01")
}

func Test_ZkcInvalid_Printf_02(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/printf_02")
}

func Test_ZkcInvalid_Printf_03(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/printf_03")
}

func Test_ZkcInvalid_Printf_04(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/printf_04")
}

func Test_ZkcInvalid_Printf_05(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/printf_05")
}

func Test_ZkcInvalid_Printf_06(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/printf_06")
}

func Test_ZkcInvalid_Printf_07(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/printf_07")
}

// ===================================================================
// Fail Tests
// ===================================================================

func Test_ZkcInvalid_Fail_01(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/fail_01")
}

func Test_ZkcInvalid_Fail_02(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/fail_02")
}

func Test_ZkcInvalid_Fail_03(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/fail_03")
}

func Test_ZkcInvalid_Fail_04(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/fail_04")
}

// ===================================================================
// Ternary Tests
// ===================================================================

func Test_ZkcInvalid_Ternary_01(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/ternary_01")
}

func Test_ZkcInvalid_Ternary_02(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/ternary_02")
}

func Test_ZkcInvalid_Ternary_03(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/ternary_03")
}

func Test_ZkcInvalid_Ternary_04(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/ternary_04")
}

// ===================================================================
// Debug Function Tests
// ===================================================================

func Test_ZkcInvalid_Debug_01(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/debug_01")
}

func Test_ZkcInvalid_Debug_02(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/debug_02")
}

func Test_ZkcInvalid_Debug_03(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/debug_03")
}

func Test_ZkcInvalid_Debug_04(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/debug_04")
}

func Test_ZkcInvalid_Debug_05(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/debug_05")
}

// ===================================================================
// Main (entry point) Tests
// ===================================================================

func Test_ZkcInvalid_Main_01(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/main_01")
}

// Inline Function Tests
// ===================================================================

func Test_ZkcInvalid_Inline_01(t *testing.T) {
	// #[inline] is only permitted on functions, not memory declarations.
	checkZkcInvalid(t, "zkc/invalid/inline_01")
}

func Test_ZkcInvalid_Inline_02(t *testing.T) {
	// #[inline] is only permitted on functions, not constant declarations.
	checkZkcInvalid(t, "zkc/invalid/inline_02")
}

func Test_ZkcInvalid_Inline_03(t *testing.T) {
	// The entry function "main" cannot be inlined.
	checkZkcInvalid(t, "zkc/invalid/inline_03")
}

func Test_ZkcInvalid_Inline_04(t *testing.T) {
	// Native functions have no body and, hence, cannot be inlined.
	checkZkcInvalid(t, "zkc/invalid/inline_04")
}

func Test_ZkcInvalid_Inline_05(t *testing.T) {
	// Self-recursive functions cannot be inlined.
	checkZkcInvalid(t, "zkc/invalid/inline_05")
}

func Test_ZkcInvalid_Inline_06(t *testing.T) {
	// Mutually recursive functions cannot be inlined.
	checkZkcInvalid(t, "zkc/invalid/inline_06")
}

func Test_ZkcInvalid_Inline_07(t *testing.T) {
	// Non-returning functions cannot be inlined.
	checkZkcInvalid(t, "zkc/invalid/inline_07")
}

func Test_ZkcInvalid_Unused_01(t *testing.T) {
	// A local variable which is never read or written is unused.
	checkZkcInvalid(t, "zkc/invalid/unused_01")
}

func Test_ZkcInvalid_Unused_02(t *testing.T) {
	// An unused local declared inside a (nested) block is still detected, and
	// the error is anchored on its declaration.
	checkZkcInvalid(t, "zkc/invalid/unused_02")
}

func Test_ZkcInvalid_Unused_03(t *testing.T) {
	// In a multi-variable declaration, an unused variable is reported even when
	// its siblings are used.
	checkZkcInvalid(t, "zkc/invalid/unused_03")
}

func Test_ZkcInvalid_Unused_04(t *testing.T) {
	// An unused local is detected in a non-entry function; the (used) parameter
	// and return are not flagged.
	checkZkcInvalid(t, "zkc/invalid/unused_04")
}

// ===================================================================
// Unreachable module from main
// ===================================================================

func Test_ZkcInvalid_Unreachable_01(t *testing.T) {
	// A declared memory which is never accessed is unreachable via lookups
	// from the entry point.
	checkZkcInvalid(t, "zkc/invalid/unreachable_01")
}

func Test_ZkcInvalid_Unreachable_02(t *testing.T) {
	// A function which is never called is unreachable via lookups from the
	// entry point.
	checkZkcInvalid(t, "zkc/invalid/unreachable_02")
}

func Test_ZkcInvalid_Unreachable_03(t *testing.T) {
	// Two functions calling each other (but never called from main) reach one
	// another, yet neither is reachable from the entry point.
	checkZkcInvalid(t, "zkc/invalid/unreachable_03")
}

func Test_ZkcInvalid_Unreachable_04(t *testing.T) {
	// unreachable RAM
	checkZkcInvalid(t, "zkc/invalid/unreachable_04")
}

// ===================================================================
// Partial call tests
// ===================================================================
func Test_ZkcInvalid_Partial_call_01(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/partial_call_01")
}

func Test_ZkcInvalid_Partial_call_02(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/partial_call_02")
}

func Test_ZkcInvalid_Partial_call_03(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/partial_call_03")
}

func Test_ZkcInvalid_Partial_call_04(t *testing.T) {
	checkZkcInvalid(t, "zkc/invalid/partial_call_04")
}

// ===================================================================
// Global Tests
// ===================================================================

func Test_ZkcInvalid_Global_01(t *testing.T) {
	// unreachable RAM
	checkZkcInvalid(t, "zkc/invalid/global_01")
}

func Test_ZkcInvalid_Global_02(t *testing.T) {
	// native global function
	checkZkcInvalid(t, "zkc/invalid/global_02")
}

func Test_ZkcInvalid_Global_03(t *testing.T) {
	// global function which is never called
	checkZkcInvalid(t, "zkc/invalid/global_03")
}

func Test_ZkcInvalid_Global_04(t *testing.T) {
	// zero-arity global function which is only called recursively
	checkZkcInvalid(t, "zkc/invalid/global_04")
}

func Test_ZkcInvalid_Global_05(t *testing.T) {
	// uncalled function which calls a (reachable) global function
	checkZkcInvalid(t, "zkc/invalid/global_05")
}

// ===================================================================
// Native Tests
// ===================================================================

func Test_ZkcInvalid_Native_01(t *testing.T) {
	// recursive native function
	checkZkcInvalid(t, "zkc/invalid/native_01")
}

func Test_ZkcInvalid_Native_02(t *testing.T) {
	// native function calling another function
	checkZkcInvalid(t, "zkc/invalid/native_02")
}

// ===================================================================
// Test Helpers
// ===================================================================

func checkZkcInvalid(t *testing.T, test string) {
	checkZkcInvalidWith(t, test, codegen.DEFAULT_CONFIG.Field(field.KOALABEAR_16))
}

func checkZkcInvalidWith(t *testing.T, test string, config codegen.Config) {
	var compiler = func(srcfile source.File) []source.SyntaxError {
		return util.CompileZkc(config, srcfile)
	}
	//
	util.CheckInvalid(t, test, "zkc", "//error", compiler)
}

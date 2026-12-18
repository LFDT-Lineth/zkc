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

	"github.com/LFDT-Lineth/zkc/pkg/ir"
	test_util "github.com/LFDT-Lineth/zkc/pkg/test/util"
	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/util/field"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/compiler/codegen"
)

// DEFAULT_UNIT_CONFIG provides a default configuration for unit tests.
var DEFAULT_UNIT_CONFIG = test_util.DEFAULT_CONFIG

// ===================================================================
// Basic Tests
// ===================================================================

func Test_ZkcUnit_Basic_01(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_01", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_02(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_02", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_03(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_03", DEFAULT_UNIT_CONFIG)
}
func Test_ZkcUnit_Basic_04(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_04", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_05(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_05", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_06(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_06", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_07(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_07", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_08(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_08", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_09(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_09", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_10(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_10", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_11(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_11", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_12(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_12", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_13(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_13", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_14(t *testing.T) {
	t.Skip("#2031 mismatched limbs")
	checkZkcUnit(t, "zkc/unit/basic_14", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_15(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_15", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_16(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_16", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_17(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_17", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_18(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_18", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_19(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_19", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_20(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_20", DEFAULT_UNIT_CONFIG)
}
func Test_ZkcUnit_Basic_21(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_21", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_22(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_22", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_23(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_23", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_24(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_24", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_25(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_25", DEFAULT_UNIT_CONFIG)
}
func Test_ZkcUnit_Basic_26(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_26", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_27(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_27", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_28(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_28", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_29(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_29", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_30(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_30", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_31(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_31", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_32(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_32", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_33(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_33", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_34(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_34", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_35(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_35", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_36(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_36", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_37(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_37", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_38(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_38", DEFAULT_UNIT_CONFIG)
}

// NOTE: this is a tricky test case.  Its not clear whether we want to support
// this test case or not.
//
// func Test_ZkcUnit_Basic_39(t *testing.T) {
// 	checkZkcUnit(t, "zkc/unit/basic_39", UNIT_CONFIG)
// }

func Test_ZkcUnit_Basic_40(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_40", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_41(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_41", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_42(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_42", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_43(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_43", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_44(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_44", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_45(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_45", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_46(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_46", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_47(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_47", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_48(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_48", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_49(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_49", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_50(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_50", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_51(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_51", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_52(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_52", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_53(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_53", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_54(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_54", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_55(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_55", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_56(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_56", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_57(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_57", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_58(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_58", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_59(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_59", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_60(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_60", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_61(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_61", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_62(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_62", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_63(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_63", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_64(t *testing.T) {
	// #2007: support implicit sign bit
	checkZkcUnit(t, "zkc/unit/basic_64", DEFAULT_UNIT_CONFIG.
		GoGen(false).Constraints(false))
}

func Test_ZkcUnit_Basic_65(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_65", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_66(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_66", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_67(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_67", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_68(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_68", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_69(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_69", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_70(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_70", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_71(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_71", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_72(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_72", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_74(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_74", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_75(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_75", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_76(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_76", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_77(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_77", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_78(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_78", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_79(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_79", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_80(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_80", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_81(t *testing.T) {
	// #2007: support implicit sign bit
	checkZkcUnit(t, "zkc/unit/basic_81", DEFAULT_UNIT_CONFIG.Sampling(0.05).Constraints(false))
}

func Test_ZkcUnit_Basic_82(t *testing.T) {
	// #2007: support implicit sign bit
	checkZkcUnit(t, "zkc/unit/basic_82", DEFAULT_UNIT_CONFIG.Constraints(false))
}

func Test_ZkcUnit_Basic_83(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_83", DEFAULT_UNIT_CONFIG.Sampling(0.01))
}

func Test_ZkcUnit_Basic_84(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_84", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_85(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_85", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_87(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_87", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_88(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_88", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_89(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_89", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_90(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_90", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_91(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_91", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_92(t *testing.T) {
	t.Skip("#2031 mismatched limbs")
	checkZkcUnit(t, "zkc/unit/basic_92", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_93(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_93", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_94(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_94", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_95(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_95", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_96(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_96", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_97(t *testing.T) {
	t.Skip("#2275 handling of wide shl/shr")
	checkZkcUnit(t, "zkc/unit/basic_97", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_98(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_98", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_99(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_99", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_100(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_100", DEFAULT_UNIT_CONFIG)
}
func Test_ZkcUnit_Basic_101(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_101", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_102(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_102", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_103(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_103", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_104(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_104", DEFAULT_UNIT_CONFIG)
}
func Test_ZkcUnit_Basic_105(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_105", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_106(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_106", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_107(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_107", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_108(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_108", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_109(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_109", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_110(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_110", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_111(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_111", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_112(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_112", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_113(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_113", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_114(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_114", DEFAULT_UNIT_CONFIG)
}

// Test CSUB cases
func Test_ZkcUnit_Basic_115(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_115", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_116(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_116", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_117(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_117", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_118(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_118", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_119(t *testing.T) {
	// see #2342
	checkZkcUnit(t, "zkc/unit/basic_119", DEFAULT_UNIT_CONFIG.
		GoGen(false).Constraints(false))
}

func Test_ZkcUnit_Basic_120(t *testing.T) {
	// see #2342
	checkZkcUnit(t, "zkc/unit/basic_120", DEFAULT_UNIT_CONFIG.
		GoGen(false).Constraints(false))
}

func Test_ZkcUnit_Basic_121(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_121", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_122(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_122", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_123(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/basic_123", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_124(t *testing.T) {
	// See #2342
	checkZkcUnit(t, "zkc/unit/basic_124", DEFAULT_UNIT_CONFIG.Constraints(false))
}

func Test_ZkcUnit_Basic_125(t *testing.T) {
	// See #2342
	checkZkcUnit(t, "zkc/unit/basic_125", DEFAULT_UNIT_CONFIG.Constraints(false))
}

func Test_ZkcUnit_Basic_126(t *testing.T) {
	t.Skip("#2347 subtraction ignores operand bitwidth")
	checkZkcUnit(t, "zkc/unit/basic_126", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_127(t *testing.T) {
	t.Skip("#2348 folding trailing constants for CSUB")
	checkZkcUnit(t, "zkc/unit/basic_127", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Basic_128(t *testing.T) {
	t.Skip("#2350 panic for large register")
	checkZkcUnit(t, "zkc/unit/basic_128", DEFAULT_UNIT_CONFIG.GoGen(false).Constraints(false))
}

func Test_ZkcUnit_Basic_129(t *testing.T) {
	t.Skip("#2342 wide-target CSUB loses the overflow bit during execution")
	checkZkcUnit(t, "zkc/unit/basic_129", DEFAULT_UNIT_CONFIG.GoGen(false).Constraints(false))
}

// End of CSUB cases

// ===================================================================
// If Tests
// ===================================================================

func Test_ZkcUnit_If_01(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/if_01", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_If_02(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/if_02", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_If_03(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/if_03", DEFAULT_UNIT_CONFIG)
}

// ===================================================================
// If-Else-If Tests
// ===================================================================

func Test_ZkcUnit_IfElse_01(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/ifelse_01", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_IfElse_02(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/ifelse_02", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_IfElse_03(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/ifelse_03", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_IfElse_04(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/ifelse_04", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_IfElse_05(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/ifelse_05", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_IfElse_06(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/ifelse_06", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_IfElse_07(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/ifelse_07", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_IfElse_08(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/ifelse_08", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_IfElse_09(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/ifelse_09", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_IfElse_10(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/ifelse_10", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_IfElse_11(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/ifelse_11", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_IfElse_12(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/ifelse_12", DEFAULT_UNIT_CONFIG)
}

// ===================================================================
// Constant Tests
// ===================================================================

func Test_ZkcUnit_Const_02(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/const_02", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Const_03(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/const_03", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Const_04(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/const_04", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Const_05(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/const_05", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Const_06(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/const_06", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Const_07(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/const_07", DEFAULT_UNIT_CONFIG)
}

// ===================================================================
// Fixed-size array Tests
// ===================================================================

func Test_ZkcUnit_FixedArray_01(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/fixed_array_01", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_FixedArray_02(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/fixed_array_02", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_FixedArray_03(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/fixed_array_03", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_FixedArray_04(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/fixed_array_04", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_FixedArray_05(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/fixed_array_05", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_FixedArray_06(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/fixed_array_06", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_FixedArray_07(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/fixed_array_07", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_FixedArray_08(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/fixed_array_08", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_FixedArray_09(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/fixed_array_09", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_FixedArray_10(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/fixed_array_10", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_FixedArray_11(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/fixed_array_11", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_FixedArray_12(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/fixed_array_12", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_FixedArray_13(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/fixed_array_13", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_FixedArray_14(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/fixed_array_14", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_FixedArray_15(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/fixed_array_15", DEFAULT_UNIT_CONFIG)
}

// Destructuring test, issue #1818
/*func Test_ZkcUnit_FixedArray_16(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/fixed_array_16", UNIT_CONFIG)
}*/

func Test_ZkcUnit_FixedArray_17(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/fixed_array_17", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_FixedArray_18(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/fixed_array_18", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_FixedArray_19(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/fixed_array_19", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_FixedArray_20(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/fixed_array_20", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_FixedArray_21(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/fixed_array_21", DEFAULT_UNIT_CONFIG)
}

// Issue #1820, cmp with extern access
// func Test_ZkcUnit_FixedArray_22(t *testing.T) {
// 	checkZkcUnit(t, "zkc/unit/fixed_array_22", UNIT_CONFIG)
// }

func Test_ZkcUnit_FixedArray_23(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/fixed_array_23", DEFAULT_UNIT_CONFIG)
}

// ===================================================================
// Type Tests
// ===================================================================

func Test_ZkcUnit_Type_01(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/type_01", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Type_02(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/type_02", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Type_03(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/type_03", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Type_04(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/type_04", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Type_05(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/type_05", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Type_06(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/type_06", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Type_07(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/type_07", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Type_08(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/type_08", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Type_09(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/type_09", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Type_10(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/type_10", DEFAULT_UNIT_CONFIG)
}

// ===================================================================
// Control Flow Tests
// ===================================================================

func Test_ZkcUnit_Cfg_01(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/cfg_01", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Cfg_02(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/cfg_02", DEFAULT_UNIT_CONFIG)
}

// ===================================================================
// Loop Tests
// ===================================================================

func Test_ZkcUnit_While_01(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/while_01", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_While_02(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/while_02", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_While_03(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/while_03", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_While_04(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/while_04", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_While_05(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/while_05", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_While_06(t *testing.T) {
	t.Skip("#2120 recursive multi-line functions")
	checkZkcUnit(t, "zkc/unit/while_06", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_While_07(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/while_07", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_While_08(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/while_08", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_For_01(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/for_01", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_For_02(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/for_02", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_For_03(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/for_03", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_For_04(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/for_04", DEFAULT_UNIT_CONFIG)
}

// ===================================================================
// Break Tests
// ===================================================================

func Test_ZkcUnit_Break_01(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/break_01", DEFAULT_UNIT_CONFIG)
}

// ===================================================================
// Continue Tests
// ===================================================================

func Test_ZkcUnit_Continue_01(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/continue_01", DEFAULT_UNIT_CONFIG)
}

// ===================================================================
// Bitwise Tests
// ===================================================================

func Test_ZkcUnit_Bitwise_01(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/bitwise_01", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Bitwise_02(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/bitwise_02", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Bitwise_03(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/bitwise_03", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Bitwise_04(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/bitwise_04", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Bitwise_05(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/bitwise_05", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Bitwise_06(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/bitwise_06", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Bitwise_07(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/bitwise_07", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Bitwise_08(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/bitwise_08", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Bitwise_09(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/bitwise_09", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Bitwise_10(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/bitwise_10", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Bitwise_11(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/bitwise_11", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Bitwise_12(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/bitwise_12", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Bitwise_13(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/bitwise_13", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/bitwise_14", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Bitwise_15(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/bitwise_15", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Bitwise_16(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/bitwise_16", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Bitwise_17(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/bitwise_17", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Bitwise_18(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/bitwise_18", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Bitwise_19(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/bitwise_19", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Bitwise_20(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/bitwise_20", DEFAULT_UNIT_CONFIG)
}

// This tests that AND/OR/XOR with unity/absorbing constants don't produce lookups and
// BIT/AND/XOR module
func Test_ZkcUnit_Bitwise_21(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/bitwise_21", DEFAULT_UNIT_CONFIG)
}

// This tests AND/OR/XOR on operands of odd (non-power-of-two) width, which on a
// 24bit field configuration (e.g. KOALABEAR_24) cannot be rounded up to a power
// of two without exceeding the register width.
func Test_ZkcUnit_Bitwise_22(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/bitwise_22", DEFAULT_UNIT_CONFIG)
}

// This tests AND/OR/XOR on operands of differing widths (u23 and u24) which
// share a single helper, into which the narrower operands are zero extended.
func Test_ZkcUnit_Bitwise_23(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/bitwise_23", DEFAULT_UNIT_CONFIG)
}

// This tests NOT on a cast operand, where the width of the operation differs
// from that of the register holding the operand.
func Test_ZkcUnit_Bitwise_24(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/bitwise_24", DEFAULT_UNIT_CONFIG)
}

// This tests NOT on cast operands at widths which span several limbs.
func Test_ZkcUnit_Bitwise_25(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/bitwise_25", DEFAULT_UNIT_CONFIG)
}

// This tests AND/OR/XOR on narrowed operands, where the width of the operation
// is below that of the registers holding its operands.
func Test_ZkcUnit_Bitwise_26(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/bitwise_26", DEFAULT_UNIT_CONFIG)
}

// This tests NOT on a norrowed u128 to u8 operand
func Test_ZkcUnit_Bitwise_27(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/bitwise_27", DEFAULT_UNIT_CONFIG)
}

// ===================================================================
// Shift Tests
// ===================================================================

func Test_ZkcUnit_Shift_01(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/shift_01", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Shift_02(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/shift_02", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Shift_03(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/shift_03", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Shift_04(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/shift_04", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Shift_05(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/shift_05", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Shift_06(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/shift_06", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Shift_07(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/shift_07", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Shift_08(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/shift_08", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Shift_09(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/shift_09", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Shift_10(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/shift_10", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Shift_11(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/shift_11", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Shift_12(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/shift_12", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Shift_13(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/shift_13", DEFAULT_UNIT_CONFIG)
}

// a mix of shr and shl with small & big shifted and shifting value
func Test_ZkcUnit_Shift_14(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/shift_14", DEFAULT_UNIT_CONFIG)
}

// shr into a target narrower than the value being shifted (with and without overflow)
func Test_ZkcUnit_Shift_15(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/shift_15", DEFAULT_UNIT_CONFIG)
}

// shl into a target narrower than the value being shifted (with overflow)
func Test_ZkcUnit_Shift_16(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/shift_16", DEFAULT_UNIT_CONFIG)
}

// shl into a target wider than the value being shifted
func Test_ZkcUnit_Shift_17(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/shift_17", DEFAULT_UNIT_CONFIG)
}

// shl whose width exceeds that of every operand (with overflow)
func Test_ZkcUnit_Shift_18(t *testing.T) {
	// #2242 "calls to functions with multiple returns can hide overflows".
	checkZkcUnit(t, "zkc/unit/shift_18", DEFAULT_UNIT_CONFIG.Constraints(false))
}

// shl whose width (u128) exceeds that of every operand (u64/u8) and the 64-bit
// register width, while still fitting within Uint128's bandwidth
func Test_ZkcUnit_Shift_19(t *testing.T) {
	// As for shift_18, tracing-mode execution only catches overflow into the
	// limb immediately above the target; hence only fast-mode execution is tested.
	checkZkcUnit(t, "zkc/unit/shift_19", DEFAULT_UNIT_CONFIG.Constraints(false))
}

// shl whose width (u96) exceeds that of every operand (u64/u8) and the 64-bit
// register width, while lying strictly below Uint128's bandwidth
func Test_ZkcUnit_Shift_20(t *testing.T) {
	// As for shift_18, only fast-mode execution is tested.
	checkZkcUnit(t, "zkc/unit/shift_20", DEFAULT_UNIT_CONFIG.Constraints(false))
}

// ===================================================================
// [#Native] Tests
// ===================================================================

func Test_ZkcUnit_Native_01(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/native_01", DEFAULT_UNIT_CONFIG)
}

// native that is supposed to be a MLI
func Test_ZkcUnit_Native_02(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/native_02", DEFAULT_UNIT_CONFIG)
}

// native that splits the input
func Test_ZkcUnit_Native_03(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/native_03", DEFAULT_UNIT_CONFIG)
}

// native with 2 inputs and outputs
func Test_ZkcUnit_Native_04(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/native_04", DEFAULT_UNIT_CONFIG)
}

// native with several return
func Test_ZkcUnit_Native_05(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/native_05", DEFAULT_UNIT_CONFIG)
}

// partial call to a native
func Test_ZkcUnit_Native_06(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/native_06", DEFAULT_UNIT_CONFIG)
}

// ===================================================================
// Write-Once Memory (WOM) Tests
// ===================================================================

func Test_ZkcUnit_WriteOnceMemory_01(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/wom_01", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_WriteOnceMemory_02(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/wom_02", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_WriteOnceMemory_03(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/wom_03", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_WriteOnceMemory_04(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/wom_04", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_WriteOnceMemory_05(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/wom_05", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_WriteOnceMemory_06(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/wom_06", DEFAULT_UNIT_CONFIG)
}

// ===================================================================
// Read-Write Memory (RAM) Tests
// ===================================================================

func Test_ZkcUnit_Ram_01(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/ram_01", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Ram_02(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/ram_02", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Ram_03(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/ram_03", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Ram_04(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/ram_04", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Ram_05(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/ram_05", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Ram_06(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/ram_06", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Ram_07(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/ram_07", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Ram_08(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/ram_08", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Ram_09(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/ram_09", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Ram_10(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/ram_10", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Ram_11(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/ram_11", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Ram_12(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/ram_12", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Ram_13(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/ram_13", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Ram_14(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/ram_14", DEFAULT_UNIT_CONFIG)
}

// ===================================================================
// Static Initialiser Tests
// ===================================================================

func Test_ZkcUnit_Static_01(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/static_01", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Static_02(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/static_02", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Static_03(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/static_03", DEFAULT_UNIT_CONFIG)
}

// ===================================================================
// Cast Tests
// ===================================================================

func Test_ZkcUnit_Cast_01(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/cast_01", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Cast_02(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/cast_02", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Cast_03(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/cast_03", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Cast_04(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/cast_04", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Cast_05(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/cast_05", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Cast_06(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/cast_06", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Cast_07(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/cast_07", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Cast_08(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/cast_08", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Cast_09(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/cast_09", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Cast_10(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/cast_10", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Cast_11(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/cast_11", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Cast_12(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/cast_12", DEFAULT_UNIT_CONFIG)
}

// like cast_12 but with a cast overflowing register splitting
func Test_ZkcUnit_Cast_13(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/cast_13", DEFAULT_UNIT_CONFIG)
}

// a wide cast which is the only constraint bounding its target
func Test_ZkcUnit_Cast_14(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/cast_14", DEFAULT_UNIT_CONFIG)
}

// ===================================================================
// Division Tests
// ===================================================================

func Test_ZkcUnit_Div_01(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/div_01", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Div_02(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/div_02", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Div_03(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/div_03", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Div_04(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/div_04", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Div_05(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/div_05", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Div_06(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/div_06", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Div_07(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/div_07", DEFAULT_UNIT_CONFIG)
}

// Division / Remainder with big int const
func Test_ZkcUnit_Div_08(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/div_08", DEFAULT_UNIT_CONFIG)
}

// Division / Remainder with a constant wider than a machine word
func Test_ZkcUnit_Div_09(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/div_09", DEFAULT_UNIT_CONFIG)
}

// ===================================================================
// Remainder Tests
// ===================================================================

func Test_ZkcUnit_Rem_01(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/rem_01", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Rem_02(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/rem_02", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Rem_03(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/rem_03", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Rem_04(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/rem_04", DEFAULT_UNIT_CONFIG)
}

// P-384 modular multiplication (u768 dividend, 384-bit constant divisor).
// GF_8209 is excluded as for Mul_02, since the u384 * u384 product cannot be
// split within its bandwidth (see https://github.com/LFDT-Lineth/zkc/issues/2407).
func Test_ZkcUnit_Rem_05(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/rem_05", DEFAULT_UNIT_CONFIG.Fields(
		field.GOLDILOCKS_32, field.MAMABEAR_32, field.KOALABEAR_16, field.KOALABEAR_24))
}

// ===================================================================
// Combined Division / Remainder ("/%") Tests
// ===================================================================

// register divisor
func Test_ZkcUnit_DivMod_01(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/divmod_01", DEFAULT_UNIT_CONFIG)
}

// constant divisor
func Test_ZkcUnit_DivMod_02(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/divmod_02", DEFAULT_UNIT_CONFIG)
}

// constant dividend
func Test_ZkcUnit_DivMod_03(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/divmod_03", DEFAULT_UNIT_CONFIG)
}

// constant divisor wider than a machine word
func Test_ZkcUnit_DivMod_04(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/divmod_04", DEFAULT_UNIT_CONFIG)
}

// ===================================================================
// Call Tests
// ===================================================================

func Test_ZkcUnit_Call_01(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/call_01", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Call_02(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/call_02", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Call_03(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/call_03", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Call_04(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/call_04", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Call_05(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/call_05", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Call_06(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/call_06", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Call_07(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/call_07", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Call_08(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/call_08", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Call_09(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/call_09", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Call_10(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/call_10", DEFAULT_UNIT_CONFIG)
}
func Test_ZkcUnit_Call_11(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/call_11", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Call_12(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/call_12", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Call_13(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/call_13", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Call_14(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/call_14", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Call_15(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/call_15", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Call_16(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/call_16", DEFAULT_UNIT_CONFIG)
}

// ===================================================================
// Ternary Tests
// ===================================================================

func Test_ZkcUnit_Ternary_01(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/ternary_01", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Ternary_02(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/ternary_02", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Ternary_03(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/ternary_03", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Ternary_04(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/ternary_04", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Ternary_05(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/ternary_05", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Ternary_06(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/ternary_06", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Ternary_07(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/ternary_07", DEFAULT_UNIT_CONFIG)
}

// ===================================================================
// Switch Tests
// ===================================================================

func Test_ZkcUnit_Switch_01(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/switch_01", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Switch_02(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/switch_02", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Switch_03(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/switch_03", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Switch_04(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/switch_04", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Switch_05(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/switch_05", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Switch_06(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/switch_06", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Switch_07(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/switch_07", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Switch_08(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/switch_08", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Switch_09(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/switch_09", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Switch_10(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/switch_10", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Switch_11(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/switch_11", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Switch_12(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/switch_12", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Switch_13(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/switch_13", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Switch_14(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/switch_14", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Switch_15(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/switch_15", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Switch_16(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/switch_16", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Switch_17(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/switch_17", DEFAULT_UNIT_CONFIG)
}

// Regression test: forces a wide multiway skip (SKIP_M with a constant pool
// base index exceeding u8) -- see pkg/zkc/vm/internal/interpreter/encoding/switch.go.
func Test_ZkcUnit_Switch_18(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/switch_18", DEFAULT_UNIT_CONFIG)
}

// EXPECTED TO FAIL: a switch with more than 255 cases requires the wide
// SKIP_M form (case count exceeding u8), but is currently unreachable
// end-to-end -- switch codegen merges every case's exit through a single
// vectorised arithmetic instruction, one operand per case, and
// encodeArith_vec (pkg/zkc/vm/internal/interpreter/encoding/arith.go) panics
// beyond 255 operands, independently of SKIP_M.  Remove this skip once that
// separate limit is widened and this test passes.
func Test_ZkcUnit_Switch_19(t *testing.T) {
	t.Skip("arith.go: encodeArith_vec panics beyond 255 vector operands, blocking >255-case switches")
	checkZkcUnit(t, "zkc/unit/switch_19", DEFAULT_UNIT_CONFIG)
}

// ===================================================================
// Printf Tests
// ===================================================================

func Test_ZkcUnit_Printf_01(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/printf_01", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Printf_02(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/printf_02", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Printf_03(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/printf_03", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Printf_04(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/printf_04", DEFAULT_UNIT_CONFIG)
}

// ===================================================================
// Debug Function Tests
// ===================================================================

func Test_ZkcUnit_Debug_01(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/debug_01", DEFAULT_UNIT_CONFIG.Verbose(true))
}

func Test_ZkcUnit_Debug_02(t *testing.T) {
	// Non-verbose mode elides the call to the #[debug] function, whose body
	// would otherwise fail.
	checkZkcUnit(t, "zkc/unit/debug_02", DEFAULT_UNIT_CONFIG.Verbose(false))
}

func Test_ZkcUnit_Debug_03(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/debug_03", DEFAULT_UNIT_CONFIG.Verbose(true))
}

func Test_ZkcUnit_Debug_04(t *testing.T) {
	// As Debug_03, but in verbose mode (all debug calls retained).
	checkZkcUnit(t, "zkc/unit/debug_03", DEFAULT_UNIT_CONFIG.Verbose(true))
}

// ===================================================================
// Inline Function Tests
// ===================================================================
//
// These mirror the Basic_XX tests which contain a function call, but mark the
// called function with the #[inline] annotation.  Hence, the called function
// is inlined at every call site (and removed), but each test must still
// behave identically to its Basic_XX counterpart.

func Test_ZkcUnit_Inline_08(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/inline_08", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Inline_09(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/inline_09", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Inline_10(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/inline_10", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Inline_25(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/inline_25", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Inline_28(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/inline_28", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Inline_33(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/inline_33", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Inline_34(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/inline_34", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Inline_35(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/inline_35", DEFAULT_UNIT_CONFIG)
}

// Inlining x = inc(x) copies a field register, which has no bitwidth.
func Test_ZkcUnit_Inline_36(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/inline_36", DEFAULT_UNIT_CONFIG)
}

// ===================================================================
// Include Tests
// ===================================================================

func Test_ZkcUnit_Include_01(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/include_01", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Include_02(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/include_02", DEFAULT_UNIT_CONFIG)
}

// ===================================================================
// Skip If (VM inst) Tests
// ===================================================================

func Test_ZkcUnit_SkipIf_01(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/skip_if_01", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_SkipIf_02(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/skip_if_02", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_SkipIf_03(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/skip_if_03", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_SkipIf_04(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/skip_if_04", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_SkipIf_05(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/skip_if_05", DEFAULT_UNIT_CONFIG)
}

// EXPECTED TO FAIL: a long non-foldable XOR chain inflates range-check codegen
// enough, under a small max-static-height, to overflow the u16 skip bound of
// the general SkipIf encoding -- see encodeSkipIf_rcv in
// pkg/zkc/vm/internal/interpreter/encoding/skip_if.go.  Remove this skip once
// a wider fallback form is implemented and this test passes.
func Test_ZkcUnit_SkipIf_06(t *testing.T) {
	t.Skip("skip_if.go: SkipIf skip distance exceeds u16 at small max-static-height")
	checkZkcUnit(t, "zkc/unit/skip_if_06", DEFAULT_UNIT_CONFIG)
}

// ===================================================================
// Padding Tests
// ===================================================================
// This test contains an OLI empty module for some execution
func Test_ZkcUnit_Padding_01(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/padding_01", DEFAULT_UNIT_CONFIG)
}

// This test contains an OLI empty module for some execution.
// For the empty module, "0" is an invalid input (leads to a fail)
func Test_ZkcUnit_Padding_02(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/padding_02", DEFAULT_UNIT_CONFIG)
}

// This test contains an OLI module doing a memory read
func Test_ZkcUnit_Padding_03(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/padding_03", DEFAULT_UNIT_CONFIG)
}

// This test contains an OLI module doing a memory write
func Test_ZkcUnit_Padding_04(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/padding_04", DEFAULT_UNIT_CONFIG)
}

// This test contains an OLI empty module doing a call in case of execution
func Test_ZkcUnit_Padding_05(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/padding_05", DEFAULT_UNIT_CONFIG)
}

// ===================================================================
// Range check Tests
// ===================================================================
// Range check a u16
func Test_ZkcUnit_RangeCheck_01(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/range_check_01", DEFAULT_UNIT_CONFIG)
}

// Range check a u64
func Test_ZkcUnit_RangeCheck_02(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/range_check_02", DEFAULT_UNIT_CONFIG)
}

// Range check a u17
func Test_ZkcUnit_RangeCheck_03(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/range_check_03", DEFAULT_UNIT_CONFIG)
}

// Range check a u31
func Test_ZkcUnit_RangeCheck_04(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/range_check_04", DEFAULT_UNIT_CONFIG)
}

// Range check a u5
func Test_ZkcUnit_RangeCheck_05(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/range_check_05", DEFAULT_UNIT_CONFIG)
}

// Range check a wide register holding one value in a function which is padded
func Test_ZkcUnit_RangeCheck_06(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/range_check_06", DEFAULT_UNIT_CONFIG)
}

// Range check wide registers whose range module is padded when nothing else is
func Test_ZkcUnit_RangeCheck_07(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/range_check_07", DEFAULT_UNIT_CONFIG)
}

// ===================================================================
// Partial call tests
// ===================================================================
// This test perform a partial call res, _ = f(x)
func Test_ZkcUnit_PartialCall_01(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/partial_call_01", DEFAULT_UNIT_CONFIG)
}

// This test perform a partial call _, res = f(x)
func Test_ZkcUnit_PartialCall_02(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/partial_call_02", DEFAULT_UNIT_CONFIG)
}

// This test perform a partial call _, res, _ = f(x)
func Test_ZkcUnit_PartialCall_03(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/partial_call_03", DEFAULT_UNIT_CONFIG)
}

// This test perform a partial call res, _, res = f(x)
func Test_ZkcUnit_PartialCall_04(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/partial_call_04", DEFAULT_UNIT_CONFIG)
}

// This test perform a partial static call res, _ = static(x)
func Test_ZkcUnit_PartialCall_05(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/partial_call_05", DEFAULT_UNIT_CONFIG)
}

// ===================================================================
// MUL / MULMOD check Tests
// ===================================================================
// u256 * u256
func Test_ZkcUnit_Mul_01(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/mul_01", DEFAULT_UNIT_CONFIG)
}

// u384 * u384.  GF_8209 is excluded since this cannot be split within its
// bandwidth (13 bits) using carries of at most its register width (8 bits).
// see https://github.com/LFDT-Lineth/zkc/issues/2407
func Test_ZkcUnit_Mul_02(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/mul_02", DEFAULT_UNIT_CONFIG.Fields(
		field.GOLDILOCKS_32, field.MAMABEAR_32, field.KOALABEAR_16, field.KOALABEAR_24))
}

// u13 * u13 (not split on the larger fields)
func Test_ZkcUnit_Mul_03(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/mul_03", DEFAULT_UNIT_CONFIG)
}

// constant * u256 * u256
func Test_ZkcUnit_Mul_04(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/mul_04", DEFAULT_UNIT_CONFIG)
}

// u256 * u256 * u256
func Test_ZkcUnit_Mul_05(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/mul_05", DEFAULT_UNIT_CONFIG)
}

// small constant * u256 * u256
func Test_ZkcUnit_Mul_06(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/mul_06", DEFAULT_UNIT_CONFIG)
}

// constant * u13 * u13 (not split on the larger fields)
func Test_ZkcUnit_Mul_07(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/mul_07", DEFAULT_UNIT_CONFIG)
}

// constant * u14 * u14 (registers not split on KoalaBear, but the constant
// makes the multiplication exceed the bandwidth)
func Test_ZkcUnit_Mul_08(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/mul_08", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Mul_09(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/mul_09", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Mul_10(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/mul_10", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Mul_11(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/mul_11", DEFAULT_UNIT_CONFIG)
}

func Test_ZkcUnit_Mul_12(t *testing.T) {
	checkZkcUnit(t, "zkc/unit/mul_12", DEFAULT_UNIT_CONFIG)
}

// ===================================================================
// Test Helpers
// ===================================================================

var STATIC_HEIGHTS = []uint{256, 4096, codegen.DEFAULT_MAX_STATIC_HEIGHT}

// ZKC_PADDING_STRATEGIES enumerates the padding strategies that every ZkC unit
// test is exercised against (see checkZkcUnit).
var ZKC_PADDING_STRATEGIES = []util.Pair[string, ir.PaddingStrategy]{
	util.NewPair("single-row-padding", ir.NaryRowPadding(1)),
	util.NewPair("double-row-padding", ir.NaryRowPadding(2)),
	util.NewPair("next-power-of-two-padding", ir.NextPowerOfTwoPadding),
}

// checkZkcUnit runs test for different combinations of:
// - STATIC_HEIGHTS
// - padding strategy
func checkZkcUnit(t *testing.T, test string, config test_util.TestConfig) {
	// Run with different padding strategies and max static heights.
	test_util.CheckValid(t, test, config.Padding(ZKC_PADDING_STRATEGIES).
		MaxStaticHeights(STATIC_HEIGHTS...))
}

package test

import (
	"math/big"
	"strings"
	"testing"

	"github.com/LFDT-Lineth/zkc/pkg/ir"
	"github.com/LFDT-Lineth/zkc/pkg/trace"
	"github.com/LFDT-Lineth/zkc/pkg/util"
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/array"
	"github.com/LFDT-Lineth/zkc/pkg/util/collection/bit"
	"github.com/LFDT-Lineth/zkc/pkg/util/field"
	"github.com/LFDT-Lineth/zkc/pkg/util/field/goldilocks"
	"github.com/LFDT-Lineth/zkc/pkg/util/source"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/compiler"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/compiler/ast"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/compiler/codegen"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/constraints"
	"github.com/LFDT-Lineth/zkc/pkg/zkc/vm"
)

func TestNativeOutputRangeCheck(t *testing.T) {
	src := `
pub input data(address:u16) -> (word:u16)

#[native]
fn f(x:u16) -> (y:u16) {
	y = x
}

fn main() {
	var x:u16 = data[0]
	var y:u16 = f(x)
	if (y == 0) {
		fail
	}
}
`
	// 1. Compile the source code
	srcfile := source.NewSourceFile("native_range.zkc", []byte(src))
	config := codegen.DEFAULT_CONFIG.
		Field(field.GOLDILOCKS_32).
		MaxStaticHeight(codegen.DEFAULT_MAX_STATIC_HEIGHT)

	astProg, _, errs := compiler.Compile(field.GOLDILOCKS_32, codegen.DEFAULT_MAX_STATIC_HEIGHT, *srcfile)
	if len(errs) > 0 {
		t.Fatalf("unexpected compilation errors: %v", errs)
	}

	prog, errs := ast.Compile(astProg, config)
	if len(errs) > 0 {
		t.Fatalf("unexpected code generation errors: %v", errs)
	}

	// 2. Generate the constraints
	binfile := constraints.NewBinaryFile[goldilocks.Element, vm.Uint64](nil, nil, prog)
	traceCfg := vm.DEFAULT_TRACE_CONFIG.WithPadding(ir.NaryRowPadding(1))

	// 3. Compute the (valid) trace, for data = 1 (and y = f(1) = 1)
	inputs := map[string]bit.Array{
		"data": bit.NewArray([]byte{0, 1}, 16, bit.BigEndian),
	}

	_, trOpt, traceErrs := binfile.Trace(inputs, traceCfg)
	if len(traceErrs) > 0 || trOpt.IsEmpty() {
		t.Fatalf("unexpected trace errors: %v", traceErrs)
	}

	tr := trOpt.Unwrap()

	// Ensure the trace is valid:
	if failures, checkErrs := binfile.Check(traceCfg, tr); len(failures) > 0 || len(checkErrs) > 0 {
		t.Fatalf("honest trace failed unexpectedly: failures=%v, errs=%v", failures, checkErrs)
	}

	// 4. Corrupt the output column "y" in the module "f" with 256 (in-bounds for u16)
	// and ensure the trace is still valid.
	tr = corruptTraceColumn(t, tr, "f", "y", 0, *big.NewInt(0x100))
	if failures, checkErrs := binfile.Check(traceCfg, tr); len(failures) > 0 || len(checkErrs) > 0 {
		t.Fatalf("valid trace should not fail: failures=%v, errs=%v", failures, checkErrs)
	}

	// 5. Corrupt the output column "y" in the module "f" with 65536 (out of bounds for u16)
	tr = corruptTraceColumn(t, tr, "f", "y", 0, *big.NewInt(0x10000))

	// 6. Ensure the trace fails
	failures, _ := binfile.Check(traceCfg, tr)
	if len(failures) == 0 {
		t.Fatalf("expected range constraint failure when native output y = 65536, but trace was accepted")
	}

	foundRangeFailure := false

	for _, f := range failures {
		if strings.Contains(f.Handle(), "range_u16") || strings.Contains(f.Message(), "range_u16") {
			foundRangeFailure = true
		}
	}

	if !foundRangeFailure {
		t.Fatalf("expected a range_u16 failure, got: %v", failures)
	}
}

func corruptTraceColumn(t *testing.T, tr trace.LazyTrace[goldilocks.Element],
	moduleName string, columnName string, row uint, value big.Int,
) trace.LazyTrace[goldilocks.Element] {
	t.Helper()

	corrupted := false

	futures := make([]trace.Future[goldilocks.Element], tr.Len())
	for i := uint(0); i < tr.Len(); i++ {
		shard, shardErrs := tr.Get(i)
		if len(shardErrs) > 0 {
			t.Fatalf("unexpected error loading trace shard %d: %v", i, shardErrs)
		}

		if shard.HasValue() {
			sh := shard.Unwrap()

			modules := sh.Modules().Collect()
			for mid := range modules {
				mod := modules[mid]
				if mod.Name() != moduleName {
					continue
				}

				if cid, ok := mod.Descriptor().ColumnOf(columnName); ok {
					oldCol := mod.Column(cid)
					if oldCol == nil {
						t.Fatalf("output column '%s' in native module '%s' has no data", columnName, moduleName)
					}

					if row >= oldCol.Len() {
						t.Fatalf("row %d is outside column '%s' in native module '%s' (height %d)",
							row, columnName, moduleName, oldCol.Len())
					}

					values := make([]goldilocks.Element, oldCol.Len())
					for colRow := uint(0); colRow < oldCol.Len(); colRow++ {
						values[colRow] = oldCol.Get(colRow)
					}

					values[row] = field.BigInt[goldilocks.Element](value)

					columns := make([]array.Array[goldilocks.Element], mod.Width())
					for column := range columns {
						columns[column] = mod.Column(uint(column))
					}

					columns[cid] = array.NewStaticArray[goldilocks.Element](oldCol.BitWidth(), values...)
					modules[mid] = trace.NewModule(mod.Descriptor(), columns...)
					corrupted = true
				}
			}

			shard = util.Some(trace.NewShard(modules))
		}

		captured := shard
		capturedErrs := shardErrs
		futures[i] = func() (util.Option[trace.Shard[goldilocks.Element]], []error) {
			return captured, capturedErrs
		}
	}

	if !corrupted {
		t.Fatalf("could not find column '%s' in native module '%s'", columnName, moduleName)
	}

	return trace.NewLazyTrace(futures...)
}

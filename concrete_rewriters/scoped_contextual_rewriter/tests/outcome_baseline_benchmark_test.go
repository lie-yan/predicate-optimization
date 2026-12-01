package scoped_contextual_rewriter_test

import (
	"testing"

	"github.com/lie-yan/predicate-optimization/concrete_rewriters/boolean_cleanup_rewriter"
	"github.com/lie-yan/predicate-optimization/concrete_rewriters/scoped_contextual_rewriter"
	"github.com/lie-yan/predicate-optimization/expressions"
	"github.com/lie-yan/predicate-optimization/expressions/utils"
	"github.com/lie-yan/predicate-optimization/foundation"
	"github.com/lie-yan/predicate-optimization/rewriter"
	testbed "github.com/lie-yan/predicate-optimization/testbed/functions"
	testbedvalues "github.com/lie-yan/predicate-optimization/testbed/values"
	"github.com/lie-yan/predicate-optimization/types"
)

var outcomeBenchmarkResult expressions.Expression

// BenchmarkScopedOutcomeBaseline measures optimizer work only. Construction and
// validation are outside timing; each iteration rewrites the original source.
// Inputs and names stay stable across both migration phases. Output shapes are
// checked by semantic tests, so enabling nullable reductions will not invalidate
// the benchmark or silently replace its original workload with a reduced tree.
func BenchmarkScopedOutcomeBaseline(b *testing.B) {
	provider := &contextualProvider{FunctionContext: must(testbed.NewStandardContext())}
	x := reference("x", must(types.NewIntType(types.Int64, foundation.NonNull)))
	nx := reference("nx", must(types.NewIntType(types.Int64, foundation.MayNull)))
	a := reference("a", must(types.NewBoolType(foundation.MayNull)))
	guard := membership(x, 1)
	workloads := []struct {
		name   string
		source expressions.Expression
	}{
		{"NonNullRedundant", logical(foundation.And, guard, membership(x, 1, 2))},
		{"NonNullNested", logical(foundation.And, guard, logical(foundation.Not, logical(foundation.And, a, membership(x, 1, 2))))},
		{"NullableRedundant", logical(foundation.And, membership(nx, 1), membership(nx, 1, 2))},
		{"NullableContradiction", logical(foundation.And, membership(nx, 1), membership(nx, 2))},
	}
	contextual := rewriter.NewExpressionTreeRewriter[struct{}](scoped_contextual_rewriter.NewScopedContextualRewriter(testbedvalues.ValueFactory{}, provider))
	cleanup := rewriter.NewExpressionTreeRewriter[struct{}](boolean_cleanup_rewriter.NewBooleanCleanupRewriter(testbedvalues.ValueFactory{}, provider))
	for _, workload := range workloads {
		if err := utils.ValidateForOptimization(workload.source); err != nil {
			b.Fatal(err)
		}
		for _, withCleanup := range []bool{false, true} {
			mode := "Contextual"
			if withCleanup {
				mode = "ContextualAndCleanup"
			}
			b.Run(workload.name+"/"+mode, func(b *testing.B) {
				before := expressions.PrettyPrint(workload.source)
				calls := provider.evaluations
				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					result, err := contextual.Rewrite(workload.source, struct{}{})
					if err != nil {
						b.Fatal(err)
					}
					if withCleanup {
						result, err = cleanup.Rewrite(result, struct{}{})
						if err != nil {
							b.Fatal(err)
						}
					}
					outcomeBenchmarkResult = result
				}
				b.StopTimer()
				if provider.evaluations != calls || expressions.PrettyPrint(workload.source) != before {
					b.Fatal("optimization evaluated expressions or mutated its source")
				}
				if outcomeBenchmarkResult == nil || !outcomeBenchmarkResult.Type().EqualsTo(workload.source.Type()) {
					b.Fatal("missing result or changed declared Type")
				}
			})
		}
	}
}

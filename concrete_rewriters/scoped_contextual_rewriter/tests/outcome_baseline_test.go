package scoped_contextual_rewriter_test

import (
	"testing"

	"github.com/lie-yan/predicate-optimization/expressions"

	"github.com/lie-yan/predicate-optimization/foundation"
	testbed "github.com/lie-yan/predicate-optimization/testbed/functions"
	testbedvalues "github.com/lie-yan/predicate-optimization/testbed/values"
	"github.com/lie-yan/predicate-optimization/types"
)

// Nullable reduction preserves the Phase A three-valued row expectations.
func TestOutcomeRefactorNullableConjunctBaseline(t *testing.T) {
	for _, contradiction := range []bool{false, true} {
		name := "redundant membership"
		if contradiction {
			name = "non-null contradiction"
		}
		t.Run(name, func(t *testing.T) {
			provider := &contextualProvider{FunctionContext: must(testbed.NewStandardContext())}
			x := reference("x", must(types.NewIntType(types.Int64, foundation.MayNull)))
			guard, target := membership(x, 1), membership(x, 1, 2)
			if contradiction {
				target = membership(x, 2)
			}
			source := logical(foundation.And, guard, target)
			var want expressions.Expression = guard
			if contradiction {
				want = source
			}
			stages := rewriteScalarFixture(t, provider, source, want)
			if contradiction && (stages[1] != source || stages[2] != source) {
				t.Fatal("nullable contradiction must preserve NULL inputs")
			}
			if !contradiction && !stages[1].EqualsTo(logical(foundation.And, guard, booleanLiteral(foundation.True, foundation.MayNull))) {
				t.Fatal("expected typed-True intermediate")
			}
			rows := []contextualRow{{{x, must(testbedvalues.NewNull(x.Type()))}}}
			truths := []foundation.TruthValue{foundation.Null}
			for _, n := range []int64{-1, 0, 1, 2, 3} {
				rows = append(rows, contextualRow{{x, integer(n, foundation.MayNull).Value()}})
				truths = append(truths, truthOf(!contradiction && n == 1))
			}
			assertScalarRows(t, provider, stages, rows, truths)
		})
	}
}

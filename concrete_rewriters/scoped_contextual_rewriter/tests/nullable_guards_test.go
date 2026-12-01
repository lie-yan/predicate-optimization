package scoped_contextual_rewriter_test

import (
	"testing"

	"github.com/lie-yan/predicate-optimization/expressions"
	"github.com/lie-yan/predicate-optimization/foundation"
	"github.com/lie-yan/predicate-optimization/interpreter"
	testbed "github.com/lie-yan/predicate-optimization/testbed/functions"
	testbedvalues "github.com/lie-yan/predicate-optimization/testbed/values"
	"github.com/lie-yan/predicate-optimization/types"
	valueinterfaces "github.com/lie-yan/predicate-optimization/values/interfaces"
)

func TestPublicNullableGuardReductionsAndIndependentDescent(t *testing.T) {
	provider := &contextualProvider{FunctionContext: must(testbed.NewStandardContext())}
	typ := must(types.NewIntType(types.Int64, foundation.MayNull))
	x := reference("x", typ)
	flag := reference("r", must(types.NewBoolType(foundation.MayNull)))
	narrow, broad := membership(x, 1), membership(x, 1, 2)
	tr := booleanLiteral(foundation.True, foundation.MayNull)
	one := comparison(provider, foundation.Equal, x, 1)
	nested := logical(foundation.Or, logical(foundation.And, one, one), flag)
	for _, tc := range []struct {
		name                       string
		source, intermediate, want expressions.Expression
	}{
		{"narrow guard first", logical(foundation.And, narrow, broad), logical(foundation.And, narrow, tr), narrow},
		{"narrow guard later", logical(foundation.And, broad, narrow), logical(foundation.And, tr, narrow), narrow},
		{"arbitrary retained R", logical(foundation.And, narrow, broad, flag), logical(foundation.And, narrow, tr, flag), logical(foundation.And, narrow, flag)},
		{"nested grouping", logical(foundation.And, logical(foundation.And, narrow, flag), broad), logical(foundation.And, logical(foundation.And, narrow, flag), tr), logical(foundation.And, narrow, flag)},
		{"declined owner permits independent descent", logical(foundation.And, broad, nested), logical(foundation.And, broad, logical(foundation.Or, logical(foundation.And, one, tr), flag)), logical(foundation.And, broad, logical(foundation.Or, one, flag))},
		{"nested NOT boundary", logical(foundation.And, narrow, logical(foundation.Not, logical(foundation.And, flag, broad))), nil, nil},
		{"nullable contradiction", logical(foundation.And, narrow, membership(x, 2)), nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.intermediate == nil {
				tc.intermediate = tc.source
				tc.want = tc.source
			}
			stages := rewriteScalarFixture(t, provider, tc.source, tc.want)
			if !stages[1].EqualsTo(tc.intermediate) {
				t.Fatalf("unexpected intermediate\n%s\nwant\n%s", expressions.PrettyPrint(stages[1]), expressions.PrettyPrint(tc.intermediate))
			}
			evaluator := interpreter.NewExpressionInterpreterWithFunctionContext(testbedvalues.ValueFactory{}, provider)
			values := []valueinterfaces.Value{must(testbedvalues.NewNull(typ))}
			for _, n := range []int64{-1, 0, 1, 2, 3} {
				values = append(values, integer(n, foundation.MayNull).Value())
			}
			for _, value := range values {
				for _, truth := range []foundation.TruthValue{foundation.False, foundation.True, foundation.Null} {
					row := contextualRow{{x, value}, {flag, booleanLiteral(truth, foundation.MayNull).Value()}}
					expected := must(evaluator.Evaluate(tc.source, row))
					for _, stage := range stages[1:] {
						if !expected.EqualsTo(must(evaluator.Evaluate(stage, row))) {
							t.Fatalf("result changed at x=%v R=%v", value, truth)
						}
					}
				}
			}
		})
	}
}

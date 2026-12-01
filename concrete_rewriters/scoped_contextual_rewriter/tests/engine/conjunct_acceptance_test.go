package engine_test

import (
	"errors"
	"testing"

	"github.com/lie-yan/predicate-optimization/concrete_rewriters/scoped_contextual_rewriter/internal/engine"
	"github.com/lie-yan/predicate-optimization/expressions"
	"github.com/lie-yan/predicate-optimization/foundation"
	"github.com/lie-yan/predicate-optimization/functions"
	functioninterfaces "github.com/lie-yan/predicate-optimization/functions/interfaces"
	"github.com/lie-yan/predicate-optimization/rewriter"
	testbedvalues "github.com/lie-yan/predicate-optimization/testbed/values"
	"github.com/lie-yan/predicate-optimization/types"
)

func TestNullableAcceptanceCompletionOwnershipAndNoProviderQueries(t *testing.T) {
	provider := membershipEligibilityProvider()
	rule := engine.New(testbedvalues.ValueFactory{}, provider)
	x := guardReference("x", must(types.NewIntType(types.Int64, foundation.MayNull)))
	guard := membershipExpression(x, guardInteger(1))
	target := guardComparison(provider, foundation.LessThan, x, 10)
	source := guardLogical(foundation.And, guard, target)
	a := nullableAttempt(t, rule, source, engine.OccurrencePath{0})
	other := requireAttempt(t, rule, source, a.Guard())
	tentative := must(a.RewriteConjuncts())
	complete := must(a.Rewrite())
	for _, result := range []engine.RewriteResult{tentative, engine.NewRewriteResult(complete.Expression(), complete.Steps()), must(other.Rewrite())} {
		candidate, err := a.Accept(result)
		if _, present := candidate.Get(); present || !errors.Is(err, rewriter.ErrInvalidReplacement) {
			t.Fatal("incomplete or foreign result accepted", err)
		}
	}
	// Publication reads saved evidence only, even when provider inspection would fail.
	provider.metadata = func(functioninterfaces.FunctionHandle) (*functions.FunctionMetadata, error) {
		t.Fatal("acceptance queried provider metadata")
		return nil, errors.New("unexpected metadata query")
	}
	provider.lookup = func(foundation.OperatorType, types.Type, types.Type) (functioninterfaces.FunctionHandle, error) {
		t.Fatal("acceptance resolved an invocation")
		return nil, errors.New("unexpected lookup")
	}
	before := expressions.PrettyPrint(source)
	steps := complete.Steps()
	steps[0].Path[0] = 99
	steps[0].After = guard
	path := steps[0].Certificate.Path()
	path[0] = 99
	candidate, present := must(a.Accept(complete)).Get()
	if !present || candidate != complete.Expression() || expressions.PrettyPrint(source) != before {
		t.Fatal("acceptance lost candidate or immutable ownership")
	}
	if _, err := other.Accept(complete); !errors.Is(err, rewriter.ErrInvalidReplacement) {
		t.Fatal("foreign owner accepted", err)
	}
}

func TestNullableAcceptanceDeclinesContradictionDespiteSelection(t *testing.T) {
	provider := membershipEligibilityProvider()
	rule := engine.New(testbedvalues.ValueFactory{}, provider)
	x := guardReference("x", must(types.NewIntType(types.Int64, foundation.MayNull)))
	guard := membershipExpression(x, guardInteger(1))
	source := guardLogical(foundation.And, guard, membershipExpression(x, guardInteger(2)))
	a := nullableAttempt(t, rule, source, engine.OccurrencePath{0})
	result := must(a.Rewrite())
	if result.Expression() != source || len(result.Steps()) != 0 {
		t.Fatal("contradiction was rewritten under nullable guard")
	}
	if _, present := must(a.Accept(result)).Get(); present {
		t.Fatal("unchanged result accepted as an improvement")
	}
	if len(must(rule.SelectGuards(source))) != 2 {
		t.Fatal("nullable guard selection lost candidates")
	}
}

package engine_test

import (
	"errors"
	"testing"

	"github.com/lie-yan/predicate-optimization/analysis/facts"
	"github.com/lie-yan/predicate-optimization/analysis/input_value_set"
	"github.com/lie-yan/predicate-optimization/analysis/scoped_reasoning"
	finite "github.com/lie-yan/predicate-optimization/analysis/value_set/equatable_value_set"

	"github.com/lie-yan/predicate-optimization/concrete_rewriters/scoped_contextual_rewriter/internal/engine"
	"github.com/lie-yan/predicate-optimization/expressions"
	expressioninterfaces "github.com/lie-yan/predicate-optimization/expressions/interfaces"
	"github.com/lie-yan/predicate-optimization/foundation"
	"github.com/lie-yan/predicate-optimization/functions"
	functioninterfaces "github.com/lie-yan/predicate-optimization/functions/interfaces"
	"github.com/lie-yan/predicate-optimization/interpreter"
	"github.com/lie-yan/predicate-optimization/rewriter"
	testbed "github.com/lie-yan/predicate-optimization/testbed/functions"
	testbedvalues "github.com/lie-yan/predicate-optimization/testbed/values"
	"github.com/lie-yan/predicate-optimization/types"
	valueinterfaces "github.com/lie-yan/predicate-optimization/values/interfaces"
)

type nullableTraversalEnvironment struct {
	x, flag *expressions.ReferenceExpression
	value   valueinterfaces.Value
	truth   foundation.TruthValue
}

func (e nullableTraversalEnvironment) Lookup(id expressioninterfaces.ColumnID) (foundation.Optional[valueinterfaces.Value], error) {
	if id.EqualsTo(e.x.ID()) {
		return foundation.Some(e.value), nil
	}
	if e.flag != nil && id.EqualsTo(e.flag.ID()) {
		return foundation.Some(cleanupLiteral(e.truth, foundation.MayNull).Value()), nil
	}
	return foundation.Optional[valueinterfaces.Value]{}, errors.New("unexpected nullable fixture column")
}

func nullableAttempt(t *testing.T, rule *engine.Engine, source *expressions.LogicalExpression, path engine.OccurrencePath) *engine.RewriteAttempt {
	t.Helper()
	guard := must(path.Resolve(source))
	summary, present := must(rule.Extractor().Extract(guard)).Summary().Get()
	if !present {
		t.Fatal("expected exact nullable guard")
	}
	return requireAttempt(t, rule, source, engine.GuardCandidate{Path: path, Expression: guard, Summary: summary})
}

func TestNullableConjunctTraversalSemantics(t *testing.T) {
	provider := &traversalContext{FunctionContext: must(testbed.NewStandardContext())}
	rule := engine.New(testbedvalues.ValueFactory{}, provider)
	typ := must(types.NewIntType(types.Int64, foundation.MayNull))
	x := guardReference("x", typ)
	flag := guardReference("r", must(types.NewBoolType(foundation.MayNull)))
	guard := membershipExpression(x, guardInteger(1), guardInteger(2))
	broad := membershipExpression(x, guardInteger(1), guardInteger(2), guardInteger(3))
	wholeNot := guardLogical(foundation.Not, guardComparison(provider, foundation.Equal, x, 3))
	wholeOr := guardLogical(foundation.Or, guardComparison(provider, foundation.Equal, x, 1), guardComparison(provider, foundation.Equal, x, 2))
	truth := cleanupLiteral(foundation.True, foundation.MayNull)
	for _, tc := range []struct {
		name         string
		source, want *expressions.LogicalExpression
		path         engine.OccurrencePath
		steps        int
	}{
		{"membership", guardLogical(foundation.And, guard, broad), guardLogical(foundation.And, guard, truth), engine.OccurrencePath{0}, 1},
		{"arbitrary R", guardLogical(foundation.And, guard, broad, flag), guardLogical(foundation.And, guard, truth, flag), engine.OccurrencePath{0}, 1},
		{"whole NOT", guardLogical(foundation.And, guard, wholeNot), guardLogical(foundation.And, guard, truth), engine.OccurrencePath{0}, 1},
		{"whole OR", guardLogical(foundation.And, guard, wholeOr), guardLogical(foundation.And, guard, truth), engine.OccurrencePath{0}, 1},
		{"nested grouping and multiple targets", guardLogical(foundation.And, guardLogical(foundation.And, guard, broad), guardLogical(foundation.And, wholeNot, flag, broad)), guardLogical(foundation.And, guardLogical(foundation.And, guard, truth), guardLogical(foundation.And, truth, flag, truth)), engine.OccurrencePath{0, 0}, 3},
		{"shared guard", guardLogical(foundation.And, guard, guard), guardLogical(foundation.And, guard, truth), engine.OccurrencePath{0}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := nullableAttempt(t, rule, tc.source, tc.path)
			before := expressions.PrettyPrint(tc.source)
			calls := provider.evaluations
			result := must(a.Rewrite())
			if provider.evaluations != calls || expressions.PrettyPrint(tc.source) != before {
				t.Fatal("optimization evaluated or mutated source")
			}
			if !result.Expression().EqualsTo(tc.want) || len(result.Steps()) != tc.steps {
				t.Fatalf("wrong tentative result: %s", expressions.PrettyPrint(result.Expression()))
			}
			assertTraversalEvidence(t, a, result)
			for _, step := range result.Steps() {
				if step.Kind != engine.NullableConjunctNeutralization || step.Certificate == nil || step.Certificate.Owner() != a || step.Certificate.Target() != step.Source || !step.Certificate.Path().EqualsTo(step.Path) || step.After.Type() != step.Source.Type() {
					t.Fatal("lost certificate, occurrence or exact Type")
				}
				if _, present := step.Conclusion.Get(); present {
					t.Fatal("nullable step used uniform substitution evidence")
				}
			}
			if accepted, present := must(a.Accept(result)).Get(); !present || accepted != result.Expression() {
				t.Fatal("complete nullable result was not accepted")
			}
			evaluator := interpreter.NewExpressionInterpreterWithFunctionContext(testbedvalues.ValueFactory{}, provider)
			values := []valueinterfaces.Value{must(testbedvalues.NewNull(typ))}
			for _, n := range []int64{-1, 0, 1, 2, 3, 4} {
				values = append(values, must(testbedvalues.NewInteger(typ, n)))
			}
			for _, value := range values {
				for _, r := range []foundation.TruthValue{foundation.False, foundation.True, foundation.Null} {
					env := nullableTraversalEnvironment{x: x, flag: flag, value: value, truth: r}
					original := must(evaluator.Evaluate(tc.source, env))
					rewritten := must(evaluator.Evaluate(result.Expression(), env))
					if !original.EqualsTo(rewritten) {
						t.Fatalf("three-valued result changed for %v, R=%v", value, r)
					}
				}
			}
		})
	}
}

func TestNullableConjunctTraversalStopsAtUnsafeContexts(t *testing.T) {
	provider := must(testbed.NewStandardContext())
	rule := engine.New(testbedvalues.ValueFactory{}, provider)
	x := guardReference("x", must(types.NewIntType(types.Int64, foundation.MayNull)))
	flag := guardReference("r", must(types.NewBoolType(foundation.MayNull)))
	guard := membershipExpression(x, guardInteger(1))
	broad := membershipExpression(x, guardInteger(1), guardInteger(2))
	callContext, handle := changedChildrenFunction([]types.Type{broad.Type()}, broad.Type(), func(args []valueinterfaces.Value) (valueinterfaces.Value, error) { return args[0], nil })
	call := must(expressions.NewCallExpression(callContext, handle, []expressions.Expression{broad}))
	for _, target := range []expressions.Expression{
		guardComparison(provider, foundation.Equal, x, 2),
		guardLogical(foundation.Not, guardLogical(foundation.And, flag, broad)),
		guardLogical(foundation.Or, flag, broad), call,
	} {
		source := guardLogical(foundation.And, guard, target, broad)
		a := nullableAttempt(t, rule, source, engine.OccurrencePath{0})
		result := must(a.RewriteConjuncts())
		if result.Expression().ChildAt(1) != target || len(result.Steps()) != 1 || !result.Steps()[0].Path.EqualsTo(engine.OccurrencePath{2}) {
			t.Fatal("unsafe target changed or safe sibling lost")
		}
		if target.ChildCount() > 0 {
			proof, err := a.ProveConjunct(target.ChildAt(0), engine.RewriteContext{Attempt: a, Path: engine.OccurrencePath{1, 0}})
			if _, present := proof.Get(); present || !errors.Is(err, rewriter.ErrInvalidReplacement) {
				t.Fatal("direct proof bypassed AND-only boundary", err)
			}
		}
	}
}

func TestNullableConjunctErrorsAndOmissionAdmission(t *testing.T) {
	for _, stage := range []string{"extraction", "omission error", "omission refusal"} {
		t.Run(stage, func(t *testing.T) {
			provider := membershipEligibilityProvider()
			rule := engine.New(testbedvalues.ValueFactory{}, provider)
			x := guardReference("x", must(types.NewIntType(types.Int64, foundation.MayNull)))
			guard := membershipExpression(x, guardInteger(1))
			first := membershipExpression(x, guardInteger(1), guardInteger(2))
			later := guardComparison(provider, foundation.LessThan, x, 10)
			source := guardLogical(foundation.And, guard, first, later)
			a := nullableAttempt(t, rule, source, engine.OccurrencePath{0})
			// First verify that progress precedes the later failure.
			if _, present := must(a.ProveConjunct(first, engine.RewriteContext{Attempt: a, Path: engine.OccurrencePath{1}})).Get(); !present {
				t.Fatal("first target should prove")
			}
			sentinel := errors.New("late nullable proof failure")
			targetQueries := 0
			// Vary inspection only to isolate failure/refusal handling; production providers are stable.
			provider.metadata = func(handle functioninterfaces.FunctionHandle) (*functions.FunctionMetadata, error) {
				if handle.EqualsTo(later.Handle()) {
					targetQueries++
					if stage == "extraction" || targetQueries == 2 && stage == "omission error" {
						return nil, sentinel
					}
					metadata, err := provider.FunctionContext.Metadata(handle)
					if targetQueries == 2 && stage == "omission refusal" {
						metadata = must(functions.NewFunctionMetadata(metadata.Signature(), metadata.DisplayName(), foundation.Optional[functions.BuiltInFunctionName]{}, foundation.Optional[foundation.OperatorType]{}, metadata.NullPolicies()))
					}
					return metadata, err
				}
				return provider.FunctionContext.Metadata(handle)
			}
			result, err := a.Rewrite()
			if stage == "omission refusal" {
				if err != nil || len(result.Steps()) != 1 || result.Expression().ChildAt(2) != later {
					t.Fatal("omission refusal lost sibling or rewrote target", err)
				}
			} else if !errors.Is(err, sentinel) || result.Expression() != nil || len(result.Steps()) != 0 {
				t.Fatal("error leaked partial tree/evidence", err)
			}
		})
	}
}

func TestNullableConjunctStepBindsCertificate(t *testing.T) {
	a, target, _, tr, nr := nullableCertificateFixture(t)
	context := engine.RewriteContext{Attempt: a, Path: engine.OccurrencePath{1}}
	certificate := must(a.NewConjunctCertificate(context, target, foundation.Some(tr), foundation.Some(nr)))
	truth := cleanupLiteral(foundation.True, foundation.MayNull)
	other := requireAttempt(t, a.Rule(), a.Source(), a.Guard())
	for _, tc := range []struct {
		name          string
		context       engine.RewriteContext
		source, after expressions.Expression
		certificate   *engine.ConjunctCertificate
	}{
		{"missing certificate", context, target, truth, nil},
		{"zero certificate", context, target, truth, &engine.ConjunctCertificate{}},
		{"other shared occurrence", engine.RewriteContext{Attempt: a, Path: engine.OccurrencePath{2}}, target, truth, certificate},
		{"foreign owner", engine.RewriteContext{Attempt: other, Path: engine.OccurrencePath{1}}, target, truth, certificate},
		{"stale source", context, a.Guard().Expression, truth, certificate},
		{"changed Type", context, target, cleanupLiteral(foundation.True, foundation.NonNull), certificate},
		{"wrong truth", context, target, cleanupLiteral(foundation.False, foundation.MayNull), certificate},
		{"not literal", context, target, target, certificate},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := a.NewConjunctStep(tc.context, tc.source, tc.after, tc.certificate); !errors.Is(err, rewriter.ErrInvalidReplacement) {
				t.Fatal("invalid conjunct step accepted", err)
			}
		})
	}
	step := must(a.NewConjunctStep(context, target, truth, certificate))
	context.Path[0] = 99
	if !step.Path.EqualsTo(engine.OccurrencePath{1}) {
		t.Fatal("step retained mutable caller path")
	}
	for _, bad := range []engine.RewriteContext{{Attempt: other, Path: engine.OccurrencePath{1}}, {Attempt: a, Path: engine.OccurrencePath{99}}, {Attempt: a, Path: engine.OccurrencePath{0}}} {
		proof, err := a.ProveConjunct(target, bad)
		if _, present := proof.Get(); present || !errors.Is(err, rewriter.ErrInvalidReplacement) {
			t.Fatal("bad proof association accepted", err)
		}
	}
}

func TestNullableConjunctPreservesNullCheckAndFailingR(t *testing.T) {
	provider := must(testbed.NewStandardContext())
	rule := engine.New(testbedvalues.ValueFactory{}, provider)
	typ := must(types.NewIntType(types.Int64, foundation.MayNull))
	boolean := must(types.NewBoolType(foundation.NonNull))
	x := guardReference("x", typ)
	guard := membershipExpression(x, guardInteger(1))
	broad := membershipExpression(x, guardInteger(1), guardInteger(2))
	metadata := eligibilityMetadata([]types.Type{typ}, boolean, foundation.Optional[foundation.OperatorType]{}, foundation.Optional[functions.BuiltInFunctionName]{}, []functions.NullPolicy{functions.PassNull})
	catalog := must(testbed.NewCatalog([]testbed.Definition{{Namespace: "fixture", Name: "is_not_null", Metadata: metadata}}))
	handle := catalog.Handles()[0]
	calls := 0
	context := must(testbed.NewContextWithEvaluators(catalog, []testbed.EvaluationBinding{{Handle: handle, Evaluate: func(args []valueinterfaces.Value) (valueinterfaces.Value, error) {
		calls++
		return testbedvalues.NewBool(boolean, !args[0].IsNull())
	}}}))
	nullCheck := must(expressions.NewCallExpression(context, handle, []expressions.Expression{x}))
	source := guardLogical(foundation.And, guard, nullCheck, broad)
	a := nullableAttempt(t, rule, source, engine.OccurrencePath{0})
	result := must(a.RewriteConjuncts())
	if calls != 0 || result.Expression().ChildAt(1) != nullCheck || len(result.Steps()) != 1 {
		t.Fatal("null check omitted or evaluated")
	}
	evaluator := interpreter.NewExpressionInterpreterWithFunctionContext(testbedvalues.ValueFactory{}, provider)
	env := nullableTraversalEnvironment{x: x, value: must(testbedvalues.NewNull(typ))}
	for _, expr := range []expressions.Expression{source, result.Expression()} {
		value := must(evaluator.Evaluate(expr, env))
		if value.IsNull() || value.(*testbedvalues.BoolValue).Bool() {
			t.Fatal("null-check FALSE at NULL input lost")
		}
	}
	// An unrelated retained computation must still fail, even when the guard is False.
	failure := errors.New("retained R failed")
	failingContext := must(testbed.NewContextWithEvaluators(catalog, []testbed.EvaluationBinding{{Handle: handle, Evaluate: func([]valueinterfaces.Value) (valueinterfaces.Value, error) { return nil, failure }}}))
	failing := must(expressions.NewCallExpression(failingContext, handle, []expressions.Expression{x}))
	source = guardLogical(foundation.And, guard, broad, failing)
	a = nullableAttempt(t, rule, source, engine.OccurrencePath{0})
	result = must(a.RewriteConjuncts())
	for _, expr := range []expressions.Expression{source, result.Expression()} {
		for _, value := range []valueinterfaces.Value{must(testbedvalues.NewInteger(typ, 1)), must(testbedvalues.NewInteger(typ, 3)), must(testbedvalues.NewNull(typ))} {
			if _, err := evaluator.Evaluate(expr, nullableTraversalEnvironment{x: x, value: value}); !errors.Is(err, failure) {
				t.Fatal("retained R failure suppressed", err)
			}
		}
	}
}

func TestConjunctProofChecksNonNullInputsInNullBranch(t *testing.T) {
	provider := must(testbed.NewStandardContext())
	rule := engine.New(testbedvalues.ValueFactory{}, provider)
	typ := must(types.NewIntType(types.Int64, foundation.NonNull))
	x := guardReference("x", typ)
	eq1 := membershipExpression(x, guardInteger(1))
	eq2 := membershipExpression(x, guardInteger(2))
	target := membershipExpression(x, guardInteger(1), guardInteger(3))
	for _, emptyNull := range []bool{false, true} {
		var guard expressions.Expression = guardLogical(foundation.Or, eq1, guardLogical(foundation.And, eq2, cleanupLiteral(foundation.Null, foundation.MayNull)))
		nullValues := []valueinterfaces.Value{guardInteger(2).Value()}
		if emptyNull {
			guard = guardLogical(foundation.Or, eq1, cleanupLiteral(foundation.False, foundation.MayNull))
			nullValues = nil
		}
		tr := must(finite.NewEquatableValueSet(testbedvalues.ValueFactory{}, typ, []valueinterfaces.Value{guardInteger(1).Value()}))
		nr := must(finite.NewEquatableValueSet(testbedvalues.ValueFactory{}, typ, nullValues))
		summary := must(facts.NewPredicateSummary(x, must(input_value_set.NewInputValueSet(typ, tr, false)), must(input_value_set.NewInputValueSet(typ, nr, false)), guard))
		source := guardLogical(foundation.And, guard, target)
		a := requireAttempt(t, rule, source, engine.GuardCandidate{Path: engine.OccurrencePath{0}, Expression: guard, Summary: summary})
		proof, present := must(a.ProveConjunct(target, engine.RewriteContext{Attempt: a, Path: engine.OccurrencePath{1}})).Get()
		if present != emptyNull {
			t.Fatal("non-False obligation ignored non-null NULL-producing inputs")
		}
		result := must(a.Rewrite())
		if _, accepted := must(a.Accept(result)).Get(); accepted != emptyNull {
			t.Fatal("acceptance disagrees with the NULL branch obligation")
		}
		if emptyNull {
			if proof.Steps()[0].Certificate.NullProof().Kind() != scoped_reasoning.Unreachable || proof.Expression().Type() != target.Type() {
				t.Fatal("empty NULL evidence or Bool! target Type lost")
			}
		} else if result.Expression() != source || len(result.Steps()) != 0 {
			t.Fatal("possible False on NULL branch accepted")
		}
		evaluator := interpreter.NewExpressionInterpreterWithFunctionContext(testbedvalues.ValueFactory{}, provider)
		for _, n := range []int64{0, 1, 2, 3} {
			env := changedChildrenEnvironment{value: guardInteger(n).Value()}
			if !must(evaluator.Evaluate(source, env)).EqualsTo(must(evaluator.Evaluate(result.Expression(), env))) {
				t.Fatal("generalized-guard semantics changed")
			}
		}
	}
}

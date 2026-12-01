package engine

import (
	"errors"
	"testing"

	"github.com/lie-yan/predicate-optimization/analysis/scoped_reasoning"
	"github.com/lie-yan/predicate-optimization/expressions"
	"github.com/lie-yan/predicate-optimization/foundation"
	"github.com/lie-yan/predicate-optimization/rewriter"
	ids "github.com/lie-yan/predicate-optimization/testbed/expressions"
	testfunctions "github.com/lie-yan/predicate-optimization/testbed/functions"
	testvalues "github.com/lie-yan/predicate-optimization/testbed/values"
	"github.com/lie-yan/predicate-optimization/types"
)

func acceptanceMust[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

// Construct an ordinary completed nullable result, then corrupt private state to
// exercise the publication boundary that public record accessors cannot mutate.
func nullableAcceptanceFixture(t *testing.T) (*RewriteAttempt, RewriteResult) {
	t.Helper()
	factory := testvalues.ValueFactory{}
	rule := New(factory, acceptanceMust(testfunctions.NewStandardContext()))
	typ := acceptanceMust(types.NewIntType(types.Int64, foundation.MayNull))
	x := acceptanceMust(expressions.NewReferenceExpression(acceptanceMust(ids.NewColumnID("t", "x")), typ, "x"))
	integer := acceptanceMust(types.NewIntType(types.Int64, foundation.NonNull))
	boolean := acceptanceMust(types.NewBoolType(foundation.MayNull))
	member := func(numbers ...int64) *expressions.SpecialFormExpression {
		args := []expressions.Expression{x}
		for _, n := range numbers {
			args = append(args, acceptanceMust(expressions.NewLiteralExpression(acceptanceMust(testvalues.NewInteger(integer, n)))))
		}
		return acceptanceMust(expressions.NewSpecialFormExpression(foundation.SpecialFormIn, boolean, args))
	}
	guard, target := member(1), member(1, 2)
	source := acceptanceMust(expressions.NewLogicalExpression(foundation.And, []expressions.Expression{guard, target}))
	summary, _ := acceptanceMust(rule.Extractor().Extract(guard)).Summary().Get()
	a, present := acceptanceMust(rule.NewAttempt(source, GuardCandidate{Path: OccurrencePath{0}, Expression: guard, Summary: summary})).Get()
	if !present {
		t.Fatal("fixture attempt declined")
	}
	return a, acceptanceMust(a.Rewrite())
}

func TestNullableAcceptanceRejectsCorruptCompletedEvidence(t *testing.T) {
	for _, tc := range []struct {
		name    string
		corrupt func(*RewriteAttempt, *RewriteResult)
	}{
		{"missing certificate", func(_ *RewriteAttempt, r *RewriteResult) { r.steps[0].Certificate = nil }},
		{"KnownTruth-only", func(_ *RewriteAttempt, r *RewriteResult) {
			r.steps[0].Kind = UniformTruthSubstitution
			r.steps[0].Conclusion = foundation.Some(r.steps[0].Certificate.trueProof)
			r.steps[0].Certificate = nil
		}},
		{"ambiguous evidence", func(_ *RewriteAttempt, r *RewriteResult) {
			r.steps[0].Conclusion = foundation.Some(r.steps[0].Certificate.trueProof)
		}},
		{"wrong NULL branch", func(_ *RewriteAttempt, r *RewriteResult) {
			r.steps[0].Certificate.nullProof = r.steps[0].Certificate.trueProof
		}},
		{"wrong True branch", func(_ *RewriteAttempt, r *RewriteResult) {
			r.steps[0].Certificate.trueProof = r.steps[0].Certificate.nullProof
		}},
		{"missing step", func(_ *RewriteAttempt, r *RewriteResult) { r.steps = nil }},
		{"duplicate step", func(_ *RewriteAttempt, r *RewriteResult) { r.steps = append(r.steps, r.steps[0]) }},
		{"foreign certificate", func(_ *RewriteAttempt, r *RewriteResult) {
			other, _ := nullableAcceptanceFixture(t)
			r.steps[0].Certificate.owner = other
		}},
		{"foreign result", func(_ *RewriteAttempt, r *RewriteResult) { other, _ := nullableAcceptanceFixture(t); r.owner = other }},
		{"stale certificate path", func(_ *RewriteAttempt, r *RewriteResult) { r.steps[0].Certificate.path = OccurrencePath{0} }},
		{"stale step path", func(_ *RewriteAttempt, r *RewriteResult) { r.steps[0].Path = OccurrencePath{1, 0} }},
		{"rebuilt before", func(a *RewriteAttempt, r *RewriteResult) { r.steps[0].Before = a.guard.Expression }},
		{"moved guard", func(_ *RewriteAttempt, r *RewriteResult) {
			r.expression = acceptanceMust(r.expression.WithChildren([]expressions.Expression{r.expression.ChildAt(1), r.expression.ChildAt(0)}))
		}},
		{"unchanged with stale evidence", func(a *RewriteAttempt, r *RewriteResult) { r.expression = a.source }},
		{"False replacement", func(_ *RewriteAttempt, r *RewriteResult) {
			literal := acceptanceMust(expressions.NewLiteralExpression(acceptanceMust(testvalues.NewBool(r.steps[0].After.Type().(*types.BoolType), false))))
			r.steps[0].After = literal
			r.expression = acceptanceMust(r.expression.WithChildren([]expressions.Expression{r.expression.ChildAt(0), literal}))
		}},
		{"changed result Type", func(_ *RewriteAttempt, r *RewriteResult) {
			r.expression = acceptanceMust(expressions.NewLiteralExpression(acceptanceMust(testvalues.NewBool(acceptanceMust(types.NewBoolType(foundation.NonNull)), true))))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, result := nullableAcceptanceFixture(t)
			tc.corrupt(a, &result)
			candidate, err := a.Accept(result)
			if _, present := candidate.Get(); present || !errors.Is(err, rewriter.ErrInvalidReplacement) {
				t.Fatal("corrupt completed result accepted", err)
			}
		})
	}
}

func TestNullableAcceptanceRejectsCorruptAttemptBranches(t *testing.T) {
	for _, corrupt := range []func(*RewriteAttempt){
		func(a *RewriteAttempt) { a.nullRestriction = foundation.Optional[scoped_reasoning.ScopedConclusion]{} },
		func(a *RewriteAttempt) { a.nullRestriction = foundation.Some(a.trueRestriction) },
		func(a *RewriteAttempt) { a.original = a.input },
		func(a *RewriteAttempt) {
			null, _ := a.nullRestriction.Get()
			a.input, _ = null.RestrictedDomain().Get()
		},
	} {
		a, result := nullableAcceptanceFixture(t)
		corrupt(a)
		candidate, err := a.Accept(result)
		if _, present := candidate.Get(); present || !errors.Is(err, rewriter.ErrInvalidReplacement) {
			t.Fatal("corrupt branch accepted", err)
		}
		rewritten, err := a.Rewrite()
		if rewritten.Expression() != nil || !errors.Is(err, rewriter.ErrInvalidReplacement) {
			t.Fatal("corrupt attempt completed", err)
		}
	}
}

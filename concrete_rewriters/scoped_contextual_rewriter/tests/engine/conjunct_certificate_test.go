package engine_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/lie-yan/predicate-optimization/analysis/input_value_set"
	finite "github.com/lie-yan/predicate-optimization/analysis/value_set/equatable_value_set"
	"github.com/lie-yan/predicate-optimization/interpreter"
	valueinterfaces "github.com/lie-yan/predicate-optimization/values/interfaces"

	"github.com/lie-yan/predicate-optimization/analysis/facts"
	"github.com/lie-yan/predicate-optimization/analysis/scoped_reasoning"
	"github.com/lie-yan/predicate-optimization/concrete_rewriters/scoped_contextual_rewriter/internal/engine"
	"github.com/lie-yan/predicate-optimization/expressions"
	"github.com/lie-yan/predicate-optimization/foundation"
	"github.com/lie-yan/predicate-optimization/rewriter"
	testbedvalues "github.com/lie-yan/predicate-optimization/testbed/values"
	"github.com/lie-yan/predicate-optimization/types"
)

func nullableCertificateFixture(t *testing.T) (*engine.RewriteAttempt, expressions.Expression, *facts.PredicateSummary, scoped_reasoning.ScopedConclusion, scoped_reasoning.ScopedConclusion) {
	t.Helper()
	rule := engine.New(testbedvalues.ValueFactory{}, membershipEligibilityProvider())
	x := guardReference("x", must(types.NewIntType(types.Int64, foundation.MayNull)))
	guard := membershipExpression(x, guardInteger(1))
	target := membershipExpression(x, guardInteger(1), guardInteger(2))
	source := guardLogical(foundation.And, guard, target, target)
	guardSummary, _ := must(rule.Extractor().Extract(guard)).Summary().Get()
	a := requireAttempt(t, rule, source, engine.GuardCandidate{Path: engine.OccurrencePath{0}, Expression: guard, Summary: guardSummary})
	targetSummary, _ := must(rule.Extractor().Extract(target)).Summary().Get()
	trueProof, _ := must(scoped_reasoning.ProveUniformTruth(targetSummary, a.Input())).Get()
	nullRestriction, _ := a.NullRestriction().Get()
	nullInput, _ := nullRestriction.RestrictedDomain().Get()
	nullProof, _ := must(scoped_reasoning.ProveNonFalse(targetSummary, nullInput)).Get()
	return a, target, targetSummary, trueProof, nullProof
}

func TestNullableAttemptBranchesAndCertificateOwnership(t *testing.T) {
	a, target, _, tr, nr := nullableCertificateFixture(t)
	if len(must(a.Rule().SelectGuards(a.Source()))) != 0 {
		t.Fatal("public selection admitted nullable guards")
	}
	original := a.OriginalInput()
	nullRestriction, present := a.NullRestriction().Get()
	if !present || original == a.Input() || a.TrueRestriction().InputDomain() != original || nullRestriction.InputDomain() != original || len(original.Assumptions()) != 0 {
		t.Fatal("branches were not derived independently from original inputs")
	}
	if !must(original.InputSet().IsUniversal()) || !original.InputSet().IncludesNull() {
		t.Fatal("original nullable universe lost")
	}
	for _, branch := range []struct {
		proof   scoped_reasoning.ScopedConclusion
		outcome foundation.TruthValue
	}{{a.TrueRestriction(), foundation.True}, {nullRestriction, foundation.Null}} {
		assumptions := branch.proof.Assumptions()
		if len(assumptions) != 1 || assumptions[0].Outcome() != branch.outcome || !assumptions[0].Premise().EqualsTo(a.Premise()) {
			t.Fatal("branch lost its exclusive outcome label")
		}
	}
	context := engine.RewriteContext{Attempt: a, Path: engine.OccurrencePath{1}}
	certificate := must(a.NewConjunctCertificate(context, target, foundation.Some(tr), foundation.Some(nr)))
	context.Path[0] = 99
	path := certificate.Path()
	path[0] = 99
	if certificate.Owner() != a || certificate.Target() != target || !certificate.Path().EqualsTo(engine.OccurrencePath{1}) || certificate.Kind() != engine.NullableConjunctNeutralization || certificate.TrueProof().InputDomain() != a.Input() || certificate.NullProof().InputDomain() != nr.InputDomain() {
		t.Fatal("certificate lost evidence or shared mutable path storage")
	}
	// The same object at another conjunct is a distinct, independently bound occurrence.
	second := must(a.NewConjunctCertificate(engine.RewriteContext{Attempt: a, Path: engine.OccurrencePath{2}}, target, foundation.Some(tr), foundation.Some(nr)))
	if certificate.Path().EqualsTo(second.Path()) {
		t.Fatal("shared target occurrences collapsed")
	}
	if _, err := a.Rewrite(); !errors.Is(err, rewriter.ErrInvalidReplacement) {
		t.Fatal("nullable Rewrite enabled", err)
	}
	if _, err := a.Visit(a.Source(), engine.RewriteContext{Attempt: a}); !errors.Is(err, rewriter.ErrInvalidReplacement) {
		t.Fatal("nullable Visit enabled", err)
	}
	if _, err := a.ProveLiteral(target, engine.RewriteContext{Attempt: a, Path: engine.OccurrencePath{1}}); !errors.Is(err, rewriter.ErrInvalidReplacement) {
		t.Fatal("nullable literal route enabled", err)
	}
	if _, err := a.NewStep(engine.RewriteContext{Attempt: a, Path: engine.OccurrencePath{1}}, target, target, target, foundation.Some(tr)); !errors.Is(err, rewriter.ErrInvalidReplacement) {
		t.Fatal("nullable ordinary step enabled", err)
	}
	if _, err := a.Accept(engine.NewRewriteResult(a.Source(), nil)); !errors.Is(err, rewriter.ErrInvalidReplacement) {
		t.Fatal("nullable publication enabled", err)
	}
}

func TestConjunctCertificateRejectsMismatchedEvidence(t *testing.T) {
	a, target, summary, tr, nr := nullableCertificateFixture(t)
	other := requireAttempt(t, a.Rule(), a.Source(), a.Guard())
	foreign, _ := must(scoped_reasoning.ProveUniformTruth(summary, other.Input())).Get()
	otherRestriction, _ := other.NullRestriction().Get()
	otherNull, _ := otherRestriction.RestrictedDomain().Get()
	foreignNull, _ := must(scoped_reasoning.ProveNonFalse(summary, otherNull)).Get()
	// Equal regions and labels still do not identify the original branch domain.
	copyDomain := must(scoped_reasoning.NewInputDomainWithAssumptions(a.Scope(), a.Input().Operand(), a.Input().InputSet(), a.Input().Assumptions()))
	copied, _ := must(scoped_reasoning.ProveUniformTruth(summary, copyDomain)).Get()
	absent := foundation.Optional[scoped_reasoning.ScopedConclusion]{}
	for _, tc := range []struct {
		name   string
		owner  *engine.RewriteAttempt
		path   engine.OccurrencePath
		source expressions.Expression
		tr, nr foundation.Optional[scoped_reasoning.ScopedConclusion]
	}{
		{"missing True", a, engine.OccurrencePath{1}, target, absent, foundation.Some(nr)},
		{"missing NULL", a, engine.OccurrencePath{1}, target, foundation.Some(tr), absent},
		{"swapped branches", a, engine.OccurrencePath{1}, target, foundation.Some(nr), foundation.Some(tr)},
		{"True as NULL", a, engine.OccurrencePath{1}, target, foundation.Some(tr), foundation.Some(tr)},
		{"foreign True", a, engine.OccurrencePath{1}, target, foundation.Some(foreign), foundation.Some(nr)},
		{"foreign NULL", a, engine.OccurrencePath{1}, target, foundation.Some(tr), foundation.Some(foreignNull)},
		{"copied domain", a, engine.OccurrencePath{1}, target, foundation.Some(copied), foundation.Some(nr)},
		{"foreign owner", other, engine.OccurrencePath{1}, target, foundation.Some(tr), foundation.Some(nr)},
		{"stale path", a, engine.OccurrencePath{99}, target, foundation.Some(tr), foundation.Some(nr)},
		{"stale source", a, engine.OccurrencePath{1}, a.Guard().Expression, foundation.Some(tr), foundation.Some(nr)},
		{"guard occurrence", a, engine.OccurrencePath{0}, a.Guard().Expression, foundation.Some(tr), foundation.Some(nr)},
		{"owner root", a, nil, a.Source(), foundation.Some(tr), foundation.Some(nr)},
		{"missing source", a, engine.OccurrencePath{1}, nil, foundation.Some(tr), foundation.Some(nr)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			certificate, err := a.NewConjunctCertificate(engine.RewriteContext{Attempt: tc.owner, Path: tc.path}, tc.source, tc.tr, tc.nr)
			if certificate != nil || !errors.Is(err, rewriter.ErrInvalidReplacement) {
				t.Fatal("malformed certificate accepted", err)
			}
		})
	}
}

func TestConjunctCertificateGeneralizedAndEmptyNullBranches(t *testing.T) {
	for _, emptyNull := range []bool{false, true} {
		t.Run(fmt.Sprint("emptyNull=", emptyNull), func(t *testing.T) {
			provider := membershipEligibilityProvider()
			rule := engine.New(testbedvalues.ValueFactory{}, provider)
			typ := must(types.NewIntType(types.Int64, foundation.NonNull))
			x := guardReference("x", typ)
			nullableBoolean := must(types.NewBoolType(foundation.MayNull))
			nullLiteral := must(expressions.NewLiteralExpression(must(testbedvalues.NewNull(nullableBoolean))))
			equal := membershipExpression(x, guardInteger(1))
			var guard expressions.Expression = guardLogical(foundation.Or, equal, nullLiteral)
			var target expressions.Expression = guardLogical(foundation.Or, membershipExpression(x, guardInteger(1), guardInteger(2)), nullLiteral)
			if emptyNull {
				// A nullable literal Type keeps Bool? although neither input produces NULL.
				falseLiteral := must(expressions.NewLiteralExpression(must(testbedvalues.NewBool(nullableBoolean, false))))
				guard = guardLogical(foundation.Or, equal, falseLiteral)
				target = membershipExpression(x, guardInteger(1), guardInteger(2))
			}
			source := guardLogical(foundation.And, guard, target)
			makeSummary := func(expr expressions.Expression, numbers ...int64) *facts.PredicateSummary {
				var values []valueinterfaces.Value
				for _, n := range numbers {
					values = append(values, guardInteger(n).Value())
				}
				tr := must(finite.NewEquatableValueSet(testbedvalues.ValueFactory{}, typ, values))
				nr := must(tr.Complement())
				if emptyNull {
					nr = must(finite.NewEquatableValueSet(testbedvalues.ValueFactory{}, typ, nil))
				}
				return must(facts.NewPredicateSummary(x, must(input_value_set.NewInputValueSet(typ, tr, false)), must(input_value_set.NewInputValueSet(typ, nr, false)), expr))
			}
			guardSummary := makeSummary(guard, 1)
			summary := makeSummary(target, 1, 2)
			a := requireAttempt(t, rule, source, engine.GuardCandidate{Path: engine.OccurrencePath{0}, Expression: guard, Summary: guardSummary})
			tr, _ := must(scoped_reasoning.ProveUniformTruth(summary, a.Input())).Get()
			restriction, _ := a.NullRestriction().Get()
			nr := restriction
			if emptyNull {
				if restriction.Kind() != scoped_reasoning.Unreachable {
					t.Fatal("empty NULL branch was not explicit")
				}
			} else {
				domain, present := restriction.RestrictedDomain().Get()
				if !present || domain.InputSet().IncludesNull() || !must(domain.InputSet().NonNullValues().Contains(guardInteger(2).Value())) {
					t.Fatal("non-null NULL-producing inputs lost")
				}
				if _, uniform := must(scoped_reasoning.ProveUniformTruth(summary, domain)).Get(); uniform {
					t.Fatal("expected varying True/NULL target on guard-NULL branch")
				}
				nr, _ = must(scoped_reasoning.ProveNonFalse(summary, domain)).Get()
			}
			provider.queries, provider.lookups = 0, 0
			certificate := must(a.NewConjunctCertificate(engine.RewriteContext{Attempt: a, Path: engine.OccurrencePath{1}}, target, foundation.Some(tr), foundation.Some(nr)))
			if certificate.NullProof().Kind() != nr.Kind() || provider.queries != 0 || provider.lookups != 0 {
				t.Fatal("certificate lost evidence or queried providers")
			}
			// Independently execute representative inputs covering every outcome partition.
			evaluator := interpreter.NewExpressionInterpreterWithFunctionContext(testbedvalues.ValueFactory{}, provider.FunctionContext)
			for _, n := range []int64{1, 2, 3} {
				input := guardInteger(n).Value()
				g := must(evaluator.Evaluate(guard, changedChildrenEnvironment{value: input}))
				p := must(evaluator.Evaluate(target, changedChildrenEnvironment{value: input}))
				if !g.IsNull() && g.(*testbedvalues.BoolValue).Bool() && (p.IsNull() || !p.(*testbedvalues.BoolValue).Bool()) {
					t.Fatal("True obligation disagrees with execution")
				}
				if g.IsNull() && !p.IsNull() && !p.(*testbedvalues.BoolValue).Bool() {
					t.Fatal("NULL obligation disagrees with execution")
				}
			}
		})
	}
}

func TestNullableAttemptAndCertificateRejectInvalidOccurrences(t *testing.T) {
	a, target, summary, _, _ := nullableCertificateFixture(t)
	for _, enclosing := range []expressions.Expression{
		guardLogical(foundation.Not, target),
		guardLogical(foundation.Or, target, target),
	} {
		source := guardLogical(foundation.And, a.Guard().Expression, enclosing)
		owner := requireAttempt(t, a.Rule(), source, a.Guard())
		tr, _ := must(scoped_reasoning.ProveUniformTruth(summary, owner.Input())).Get()
		restriction, _ := owner.NullRestriction().Get()
		domain, _ := restriction.RestrictedDomain().Get()
		nr, _ := must(scoped_reasoning.ProveNonFalse(summary, domain)).Get()
		if certificate, err := owner.NewConjunctCertificate(engine.RewriteContext{Attempt: owner, Path: engine.OccurrencePath{1, 0}}, target, foundation.Some(tr), foundation.Some(nr)); certificate != nil || !errors.Is(err, rewriter.ErrInvalidReplacement) {
			t.Fatal("certificate crossed non-AND context", err)
		}
	}
	for _, path := range []engine.OccurrencePath{nil, {99}, {1, 0}} {
		guard := a.Guard()
		guard.Path = path
		result, err := a.Rule().NewAttempt(a.Source(), guard)
		if _, present := result.Get(); present || !errors.Is(err, rewriter.ErrInvalidReplacement) {
			t.Fatal("malformed guard occurrence admitted", err)
		}
	}
	// Shared guard objects do not authorize neutralizing the retained occurrence.
	source := guardLogical(foundation.And, a.Guard().Expression, a.Guard().Expression)
	owner := requireAttempt(t, a.Rule(), source, a.Guard())
	tr, _ := must(scoped_reasoning.ProveUniformTruth(a.Guard().Summary, owner.Input())).Get()
	restriction, _ := owner.NullRestriction().Get()
	domain, _ := restriction.RestrictedDomain().Get()
	nr, _ := must(scoped_reasoning.ProveNonFalse(a.Guard().Summary, domain)).Get()
	if _, err := owner.NewConjunctCertificate(engine.RewriteContext{Attempt: owner, Path: engine.OccurrencePath{0}}, a.Guard().Expression, foundation.Some(tr), foundation.Some(nr)); !errors.Is(err, rewriter.ErrInvalidReplacement) {
		t.Fatal("retained shared guard neutralized", err)
	}
	must(owner.NewConjunctCertificate(engine.RewriteContext{Attempt: owner, Path: engine.OccurrencePath{1}}, a.Guard().Expression, foundation.Some(tr), foundation.Some(nr)))
}

func TestConjunctCertificateRejectsWrongOperandTypeAndTruth(t *testing.T) {
	a, target, summary, tr, nr := nullableCertificateFixture(t)
	context := engine.RewriteContext{Attempt: a, Path: engine.OccurrencePath{1}}
	for _, operand := range []*expressions.ReferenceExpression{
		guardReference("other", a.Input().Operand().Type()),
		guardReference("x", must(types.NewIntType(types.Int64, foundation.NonNull))),
	} {
		values := must(finite.NewEquatableValueSet(testbedvalues.ValueFactory{}, operand.Type(), []valueinterfaces.Value{guardInteger(1).Value()}))
		empty := must(finite.NewEquatableValueSet(testbedvalues.ValueFactory{}, operand.Type(), nil))
		region := must(input_value_set.NewInputValueSet(operand.Type(), values, false))
		wrong := must(facts.NewPredicateSummary(operand, region, must(input_value_set.NewInputValueSet(operand.Type(), empty, false)), target))
		domain := must(scoped_reasoning.NewInputDomainWithAssumptions(a.Scope(), operand, region, a.Input().Assumptions()))
		proof, _ := must(scoped_reasoning.ProveUniformTruth(wrong, domain)).Get()
		if certificate, err := a.NewConjunctCertificate(context, target, foundation.Some(proof), foundation.Some(nr)); certificate != nil || !errors.Is(err, rewriter.ErrInvalidReplacement) {
			t.Fatal("wrong operand/full Type accepted", err)
		}
	}
	// A changed result Type cannot reuse the original source's evidence.
	narrowed := membershipExpression(guardReference("x", must(types.NewIntType(types.Int64, foundation.NonNull))), guardInteger(1), guardInteger(2))
	if _, err := a.NewConjunctCertificate(context, narrowed, foundation.Some(tr), foundation.Some(nr)); !errors.Is(err, rewriter.ErrInvalidReplacement) {
		t.Fatal("changed target Type accepted", err)
	}
	// True and non-False evidence are distinct even on the same nonempty domain.
	nonFalse, _ := must(scoped_reasoning.ProveNonFalse(summary, a.Input())).Get()
	if _, err := a.NewConjunctCertificate(context, target, foundation.Some(nonFalse), foundation.Some(nr)); !errors.Is(err, rewriter.ErrInvalidReplacement) {
		t.Fatal("non-False substituted for True proof", err)
	}
	// A uniform False conclusion on the True branch cannot neutralize the conjunct.
	contrary := guardLogical(foundation.Not, target)
	source := guardLogical(foundation.And, a.Guard().Expression, contrary)
	owner := requireAttempt(t, a.Rule(), source, a.Guard())
	contrarySummary, _ := must(a.Rule().Extractor().Extract(contrary)).Summary().Get()
	falseProof, _ := must(scoped_reasoning.ProveUniformTruth(contrarySummary, owner.Input())).Get()
	restriction, _ := owner.NullRestriction().Get()
	nullInput, _ := restriction.RestrictedDomain().Get()
	nullProof, _ := must(scoped_reasoning.ProveNonFalse(contrarySummary, nullInput)).Get()
	if _, err := owner.NewConjunctCertificate(engine.RewriteContext{Attempt: owner, Path: engine.OccurrencePath{1}}, contrary, foundation.Some(falseProof), foundation.Some(nullProof)); !errors.Is(err, rewriter.ErrInvalidReplacement) {
		t.Fatal("False target neutralized", err)
	}
}

func TestNullableAttemptDeclinesUnreachableTrueBranch(t *testing.T) {
	a, target, _, _, _ := nullableCertificateFixture(t)
	guard := guardLogical(foundation.And, a.Guard().Expression, guardLogical(foundation.Not, a.Guard().Expression))
	source := guardLogical(foundation.And, guard, target)
	summary, _ := must(a.Rule().Extractor().Extract(guard)).Summary().Get()
	result, err := a.Rule().NewAttempt(source, engine.GuardCandidate{Path: engine.OccurrencePath{0}, Expression: guard, Summary: summary})
	if _, present := result.Get(); present || err != nil {
		t.Fatal("unreachable True branch admitted", err)
	}
}

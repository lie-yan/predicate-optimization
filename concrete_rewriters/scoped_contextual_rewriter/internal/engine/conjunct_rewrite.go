package engine

import (
	"fmt"

	"github.com/lie-yan/predicate-optimization/analysis/fact_extraction"
	"github.com/lie-yan/predicate-optimization/analysis/scoped_reasoning"
	"github.com/lie-yan/predicate-optimization/concrete_rewriters/internal/boolean_cleanup"
	"github.com/lie-yan/predicate-optimization/expressions"
	"github.com/lie-yan/predicate-optimization/foundation"
	"github.com/lie-yan/predicate-optimization/internal/assertions"
	"github.com/lie-yan/predicate-optimization/rewriter"
	"github.com/lie-yan/predicate-optimization/types"
)

// ProveConjunct attempts to neutralize a complete conjunct under a nullable guard.
// Both branch obligations and full-domain omission eligibility must hold. Absence
// declines the change; operational and association errors propagate without a result.
func (a *RewriteAttempt) ProveConjunct(source expressions.Expression, context RewriteContext) (foundation.Optional[RewriteResult], error) {
	absent := foundation.Optional[RewriteResult]{}
	if a == nil || a.original == nil || context.Attempt != a || assertions.IsNil(source) {
		return absent, invalidAcceptance("conjunct proof requires its original owner and source")
	}
	nullRestriction, nullable := a.nullRestriction.Get()
	if !nullable {
		return absent, invalidAcceptance("conjunct proof requires a nullable guard")
	}
	original, err := context.Path.Resolve(a.source)
	if err != nil {
		return absent, err
	}
	if original != source {
		return absent, invalidAcceptance("conjunct proof has a stale source")
	}
	if a.guard.Path.IsPrefixOf(context.Path) || context.Path.IsPrefixOf(a.guard.Path) {
		return absent, nil
	}
	// A direct proof request must not bypass the traversal's AND-only boundary.
	if err := checkConjunct(a.source, context.Path, source); err != nil {
		return absent, err
	}
	boolean, ok := source.Type().(*types.BoolType)
	if !ok {
		return absent, nil
	}
	analysis, err := a.rule.extractor.Extract(source)
	if err != nil {
		return absent, err
	}
	if analysis.Status() != fact_extraction.Exact {
		return absent, nil
	}
	summary, _ := analysis.Summary().Get()
	if !summary.Operand().EqualsTo(a.input.Operand()) {
		return absent, nil
	}
	trueEvidence, err := scoped_reasoning.ProveUniformTruth(summary, a.input)
	if err != nil {
		return absent, err
	}
	trueProof, present := trueEvidence.Get()
	if !present || trueProof.Kind() != scoped_reasoning.KnownTruth {
		return absent, nil
	}
	truth, known := trueProof.Truth().Get()
	if !known || truth != foundation.True {
		return absent, nil
	}
	nullEvidence := foundation.Some(nullRestriction)
	if nullRestriction.Kind() != scoped_reasoning.Unreachable {
		domain, _ := nullRestriction.RestrictedDomain().Get()
		nullEvidence, err = scoped_reasoning.ProveNonFalse(summary, domain)
		if err != nil {
			return absent, err
		}
		if _, present := nullEvidence.Get(); !present {
			return absent, nil
		}
	}
	certificate, err := a.NewConjunctCertificate(context, source, trueEvidence, nullEvidence)
	if err != nil {
		return absent, err
	}
	// Eligibility covers the source's complete declared domain, including guard=False
	// and guard=NULL, rather than only the branch where its result is known True.
	eligible, err := a.rule.cleanup.CanOmit(source)
	if err != nil {
		return absent, err
	}
	if !eligible {
		return absent, nil
	}
	literal, err := boolean_cleanup.TruthLiteral(a.rule.factory, boolean, foundation.True)
	if err != nil {
		return absent, err
	}
	step, err := a.NewConjunctStep(context, source, literal, certificate)
	if err != nil {
		return absent, err
	}
	return foundation.Some(RewriteResult{expression: literal, steps: []RewriteStep{step}}), nil
}

// NewConjunctStep binds a checked certificate to its original occurrence and an
// exact-Type True literal. The caller must first establish omission eligibility.
// This creates tentative evidence only; it cannot complete or publish a rewrite.
func (a *RewriteAttempt) NewConjunctStep(context RewriteContext, source, after expressions.Expression, certificate *ConjunctCertificate) (RewriteStep, error) {
	if a == nil || context.Attempt != a || certificate == nil || certificate.owner != a || certificate.target != source || !certificate.path.EqualsTo(context.Path) || assertions.IsNil(source) || assertions.IsNil(after) {
		return RewriteStep{}, invalidAcceptance("conjunct step disagrees with its certificate occurrence")
	}
	if err := checkConjunct(a.source, context.Path, source); err != nil {
		return RewriteStep{}, err
	}
	boolean, ok := source.Type().(*types.BoolType)
	if !ok || !source.Type().EqualsTo(after.Type()) {
		return RewriteStep{}, invalidAcceptance("conjunct replacement changed Type")
	}
	expected, err := boolean_cleanup.TruthLiteral(a.rule.factory, boolean, foundation.True)
	if err != nil {
		return RewriteStep{}, err
	}
	literal, ok := after.(*expressions.LiteralExpression)
	if !ok || !literal.EqualsTo(expected) {
		return RewriteStep{}, invalidAcceptance("conjunct replacement must be True")
	}
	return RewriteStep{Kind: NullableConjunctNeutralization, Path: context.Path.Clone(), Source: source, Before: source, After: after, Certificate: certificate}, nil
}

// RewriteConjuncts builds a tentative nullable region through AND ancestors only.
// It retains the guard and grouping, performs no neutral-literal cleanup, and does
// not mark the result complete. Nullable final acceptance remains disabled.
func (a *RewriteAttempt) RewriteConjuncts() (RewriteResult, error) {
	if a == nil || a.original == nil {
		return RewriteResult{}, invalidAcceptance("expected constructed nullable attempt")
	}
	if _, nullable := a.nullRestriction.Get(); !nullable {
		return RewriteResult{}, invalidAcceptance("conjunct traversal requires a nullable guard")
	}
	if err := a.checkRetainedGuard(a.source); err != nil {
		return RewriteResult{}, err
	}
	return a.visitConjunct(a.source, RewriteContext{Attempt: a})
}

// visitConjunct preserves stored order and discards all child evidence on rollback.
func (a *RewriteAttempt) visitConjunct(source expressions.Expression, context RewriteContext) (RewriteResult, error) {
	if a.guard.Path.IsPrefixOf(context.Path) {
		return RewriteResult{expression: source}, nil
	}
	if !context.Path.IsPrefixOf(a.guard.Path) {
		proof, err := a.ProveConjunct(source, context)
		if err != nil {
			return RewriteResult{}, err
		}
		if result, present := proof.Get(); present {
			return result, nil
		}
	}
	group, ok := source.(*expressions.LogicalExpression)
	if !ok || group.Operator() != foundation.And {
		// A declined whole NOT/OR/call must not expose its children to these assumptions.
		return RewriteResult{expression: source}, nil
	}
	proposed := make([]expressions.Expression, group.ChildCount())
	var steps []RewriteStep
	changed := false
	for i := range proposed {
		child := group.ChildAt(i)
		result, err := a.visitConjunct(child, context.Child(i))
		if err != nil {
			return RewriteResult{}, err
		}
		proposed[i] = result.expression
		changed = changed || result.expression != child
		if len(steps) == 0 {
			steps = result.steps
		} else {
			steps = append(steps, result.steps...)
		}
	}
	if !changed {
		return RewriteResult{expression: source}, nil
	}
	admitted, err := a.rule.cleanup.CanChangeChildren(source, proposed)
	if err != nil {
		return RewriteResult{}, err
	}
	if !admitted {
		return RewriteResult{expression: source}, nil
	}
	rebuilt, err := source.WithChildren(proposed)
	if err != nil {
		return RewriteResult{}, fmt.Errorf("%w: conjunct rebuild at %v: %w", rewriter.ErrInvalidReplacement, context.Path, err)
	}
	return RewriteResult{expression: rebuilt, steps: steps}, nil
}

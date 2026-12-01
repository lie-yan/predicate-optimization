package engine

import (
	"github.com/lie-yan/predicate-optimization/expressions"
	"github.com/lie-yan/predicate-optimization/foundation"
	"github.com/lie-yan/predicate-optimization/internal/assertions"
	valueinterfaces "github.com/lie-yan/predicate-optimization/values/interfaces"
)

// checkConjunctStep closes both branch obligations at the recorded occurrence.
// It reads retained evidence and literal payloads without constructing values,
// querying providers, repeating set operations or evaluating expressions.
func (a *RewriteAttempt) checkConjunctStep(step RewriteStep) error {
	certificate := step.Certificate
	if a == nil || step.Kind != NullableConjunctNeutralization || certificate == nil || certificate.owner != a || certificate.target != step.Source || !certificate.path.EqualsTo(step.Path) || assertions.IsNil(step.Source) || assertions.IsNil(step.After) || step.Before != step.Source {
		return invalidAcceptance("nullable step disagrees with its certificate or source")
	}
	if _, present := step.Conclusion.Get(); present {
		return invalidAcceptance("nullable step cannot use uniform substitution evidence")
	}
	if err := a.checkConjunctEvidence(RewriteContext{Attempt: a, Path: step.Path}, step.Source, foundation.Some(certificate.trueProof), foundation.Some(certificate.nullProof)); err != nil {
		return err
	}
	if !step.Source.Type().EqualsTo(step.After.Type()) {
		return invalidAcceptance("nullable step changed the full Type")
	}
	literal, ok := step.After.(*expressions.LiteralExpression)
	if !ok || literal.Value().IsNull() {
		return invalidAcceptance("nullable step must replace its conjunct with True")
	}
	boolean, ok := literal.Value().(valueinterfaces.BoolValue)
	if !ok || !boolean.Bool() {
		return invalidAcceptance("nullable step must replace its conjunct with True")
	}
	return nil
}

// checkNullableResult matches all changes to nonoverlapping checked steps in stored
// traversal order. Unchanged subtrees retain identity; changed ancestors remain AND
// with the original arity and Types. Missing, unused or overlapping evidence fails.
func (a *RewriteAttempt) checkNullableResult(result RewriteResult) error {
	next := 0
	var visit func(expressions.Expression, expressions.Expression, OccurrencePath) error
	visit = func(source, candidate expressions.Expression, path OccurrencePath) error {
		if assertions.IsNil(candidate) {
			return invalidAcceptance("missing nullable candidate subtree")
		}
		if next < len(result.steps) && result.steps[next].Path.EqualsTo(path) {
			step := result.steps[next]
			if step.Source != source || step.After != candidate {
				return invalidAcceptance("nullable step does not describe the candidate occurrence")
			}
			if err := a.checkConjunctStep(step); err != nil {
				return err
			}
			next++
			return nil
		}
		if source == candidate {
			return nil
		}
		before, beforeAND := source.(*expressions.LogicalExpression)
		after, afterAND := candidate.(*expressions.LogicalExpression)
		if !beforeAND || !afterAND || before.Operator() != foundation.And || after.Operator() != foundation.And || !before.Type().EqualsTo(after.Type()) || before.ChildCount() != after.ChildCount() {
			return invalidAcceptance("nullable candidate changed a subtree without conjunct evidence")
		}
		for i := 0; i < before.ChildCount(); i++ {
			if err := visit(before.ChildAt(i), after.ChildAt(i), path.Extended(i)); err != nil {
				return err
			}
		}
		return nil
	}
	if err := visit(a.source, result.expression, nil); err != nil {
		return err
	}
	if next != len(result.steps) {
		return invalidAcceptance("nullable candidate has unused or overlapping evidence")
	}
	return nil
}

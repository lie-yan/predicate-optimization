package scoped_reasoning

import (
	"fmt"

	"github.com/lie-yan/predicate-optimization/analysis/facts"
	"github.com/lie-yan/predicate-optimization/analysis/outcome_set"
	"github.com/lie-yan/predicate-optimization/analysis/value_set"
	"github.com/lie-yan/predicate-optimization/foundation"
)

// ProveTruth tests whether the full input region lies in one outcome region.
// Empty inputs yield Unreachable; uniform inputs yield KnownTruth, including NULL.
// Absence means no uniform result was proved. Conclusions retain all input premises
// without assuming the predicate true. Inputs must be constructed, immutable and
// describe the same operand/full Type; association and set-operation errors propagate.
func ProveTruth(summary *facts.PredicateSummary, input *InputDomain) (foundation.Optional[ScopedConclusion], error) {
	absent := foundation.Optional[ScopedConclusion]{}
	if err := checkOperand(summary, input); err != nil {
		return absent, err
	}
	conclusion := ScopedConclusion{summary: summary, input: input, premises: input.Premises()}
	region := input.InputSet()
	empty, err := region.IsEmpty()
	if err != nil {
		return absent, err
	}
	if empty {
		conclusion.kind = Unreachable
		return foundation.Some(conclusion), nil
	}
	// Empty inputs were handled first, so subset evidence proves a unique truth.
	for _, outcome := range []struct {
		set   *outcome_set.OutcomeSet
		truth foundation.TruthValue
	}{{summary.TrueOutcomeSet(), foundation.True}, {summary.NullOutcomeSet(), foundation.Null}} {
		subset, err := region.IsSubsetOf(outcome.set)
		if err != nil {
			return absent, err
		}
		if subset {
			conclusion.kind = KnownTruth
			conclusion.truth = foundation.Some(outcome.truth)
			return foundation.Some(conclusion), nil
		}
	}
	// False is the complement of both True and NULL, not merely of True.
	notFalse, err := summary.TrueOutcomeSet().Union(summary.NullOutcomeSet())
	if err != nil {
		return absent, err
	}
	falseSet, err := notFalse.Complement()
	if err != nil {
		return absent, err
	}
	subset, err := region.IsSubsetOf(falseSet)
	if err != nil {
		return absent, err
	}
	if !subset {
		return absent, nil
	}
	conclusion.kind = KnownTruth
	conclusion.truth = foundation.Some(foundation.False)
	return foundation.Some(conclusion), nil
}

// RestrictToTrue intersects the full input region with the predicate's True region.
// condition must identify a same-scope occurrence equal to the summary source;
// the caller binds it to the retained occurrence. Success yields RestrictedDomain
// or Unreachable, retaining input dependencies and condition even for empty or
// unchanged regions. Association and set-operation errors propagate. The result
// is conditional analysis, not rewrite authorization.
func RestrictToTrue(summary *facts.PredicateSummary, input *InputDomain, condition *Premise) (ScopedConclusion, error) {
	if err := checkOperand(summary, input); err != nil {
		return ScopedConclusion{}, err
	}
	condition.assertConstructed()
	if !input.Scope().EqualsTo(condition.Scope()) {
		return ScopedConclusion{}, fmt.Errorf("%w: condition premise belongs to another scope", value_set.ErrInvalidInput)
	}
	if !summary.Source().EqualsTo(condition.Expression()) {
		return ScopedConclusion{}, fmt.Errorf("%w: condition premise must match the summary source", value_set.ErrInvalidInput)
	}

	// Restriction keeps only true inputs; SQL false and null outcomes do not pass.
	possible, err := input.InputSet().Intersect(summary.TrueOutcomeSet())
	if err != nil {
		return ScopedConclusion{}, err
	}
	premises := append(input.Premises(), condition)
	restricted, err := newInputDomain(input.Scope(), input.Operand(), possible, premises)
	if err != nil {
		return ScopedConclusion{}, err
	}
	conclusion := ScopedConclusion{summary: summary, input: input, premises: restricted.Premises()}
	empty, err := possible.IsEmpty()
	if err != nil {
		return ScopedConclusion{}, err
	}
	// Even unreachability is conditional on retaining the source premise.
	if empty {
		conclusion.kind = Unreachable
	} else {
		conclusion.kind = RestrictedDomain
		conclusion.restricted = foundation.Some(restricted)
	}
	return conclusion, nil
}

// checkOperand requires the same column and full declared Type. Set compatibility
// alone cannot establish that two restrictions describe the same input.
func checkOperand(summary *facts.PredicateSummary, input *InputDomain) error {
	operand := summary.Operand() // Also asserts that the summary is constructed.
	input.assertConstructed()
	if !operand.Type().EqualsTo(input.Operand().Type()) {
		return fmt.Errorf("%w: summary and input operand Types differ", value_set.ErrIncompatibleTypes)
	}
	if !operand.EqualsTo(input.Operand()) {
		return fmt.Errorf("%w: summary and input operands differ", value_set.ErrInvalidInput)
	}
	return nil
}

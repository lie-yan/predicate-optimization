package scoped_reasoning

import (
	"fmt"

	"github.com/lie-yan/predicate-optimization/analysis/facts"
	"github.com/lie-yan/predicate-optimization/analysis/input_value_set"
	"github.com/lie-yan/predicate-optimization/analysis/value_set"
	"github.com/lie-yan/predicate-optimization/foundation"
)

// ProveUniformTruth tests whether the full input region lies in one outcome region.
// Empty inputs yield Unreachable; uniform inputs yield KnownTruth, including NULL.
// Absence means no uniform result was proved. Conclusions retain all input premises
// without assuming the predicate true. Inputs must be constructed, immutable and
// describe the same operand/full Type; association and set-operation errors propagate.
func ProveUniformTruth(summary *facts.PredicateSummary, input *InputDomain) (foundation.Optional[ScopedConclusion], error) {
	absent := foundation.Optional[ScopedConclusion]{}
	if err := checkOperand(summary, input); err != nil {
		return absent, err
	}
	conclusion := ScopedConclusion{summary: summary, input: input, assumptions: input.assumptions}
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
		set   *input_value_set.InputValueSet
		truth foundation.TruthValue
	}{{summary.TrueSet(), foundation.True}, {summary.NullSet(), foundation.Null}} {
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
	notFalse, err := summary.TrueSet().Union(summary.NullSet())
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

// ProveTrue proves D is contained in the predicate's True set.
// Empty inputs yield Unreachable; nonempty success yields KnownTruth(True).
// Absence means True was not proved. Conclusions retain the input dependencies.
// Association, emptiness and True-subset errors propagate; NULL and False regions
// are not queried. Use ProveUniformTruth when any uniform outcome is useful.
func ProveTrue(summary *facts.PredicateSummary, input *InputDomain) (foundation.Optional[ScopedConclusion], error) {
	absent := foundation.Optional[ScopedConclusion]{}
	if err := checkOperand(summary, input); err != nil {
		return absent, err
	}
	conclusion := ScopedConclusion{summary: summary, input: input, assumptions: input.assumptions}
	empty, err := input.InputSet().IsEmpty()
	if err != nil {
		return absent, err
	}
	if empty {
		conclusion.kind = Unreachable
		return foundation.Some(conclusion), nil
	}
	subset, err := input.InputSet().IsSubsetOf(summary.TrueSet())
	if err != nil || !subset {
		return absent, err
	}
	conclusion.kind = KnownTruth
	conclusion.truth = foundation.Some(foundation.True)
	return foundation.Some(conclusion), nil
}

// ProveNonFalse proves D is contained in T union N, equivalently D intersect F is empty.
// Empty inputs yield Unreachable; nonempty success yields KnownNonFalse without a
// uniform Truth payload. Absence means proof is unavailable. Conclusions retain the
// original summary, domain and labeled assumptions. Association and set errors propagate.
func ProveNonFalse(summary *facts.PredicateSummary, input *InputDomain) (foundation.Optional[ScopedConclusion], error) {
	absent := foundation.Optional[ScopedConclusion]{}
	if err := checkOperand(summary, input); err != nil {
		return absent, err
	}
	conclusion := ScopedConclusion{summary: summary, input: input, assumptions: input.assumptions}
	empty, err := input.InputSet().IsEmpty()
	if err != nil {
		return absent, err
	}
	if empty {
		conclusion.kind = Unreachable
		return foundation.Some(conclusion), nil
	}
	notFalse, err := summary.TrueSet().Union(summary.NullSet())
	if err != nil {
		return absent, err
	}
	subset, err := input.InputSet().IsSubsetOf(notFalse)
	if err != nil {
		return absent, err
	}
	if !subset {
		return absent, nil
	}
	conclusion.kind = KnownNonFalse
	return foundation.Some(conclusion), nil
}

// RestrictToOutcome intersects inputs with the exact region for the selected result.
// It retains inherited assumptions and adds this occurrence/outcome dependency, even
// when unreachable. Derive alternative outcomes independently from the original input.
// The condition must belong to the input scope and match the summary source.
// Invalid associations, conflicting assumptions and set-operation failures return errors.
func RestrictToOutcome(summary *facts.PredicateSummary, input *InputDomain, condition *Premise, outcome foundation.TruthValue) (ScopedConclusion, error) {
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

	assumption, err := NewOutcomeAssumption(condition, outcome)
	if err != nil {
		return ScopedConclusion{}, err
	}
	var selected *input_value_set.InputValueSet
	switch outcome {
	case foundation.True:
		selected = summary.TrueSet()
	case foundation.Null:
		selected = summary.NullSet()
	case foundation.False:
		selected, err = summary.TrueSet().Union(summary.NullSet())
		if err == nil {
			selected, err = selected.Complement()
		}
	}
	if err != nil {
		return ScopedConclusion{}, err
	}
	possible, err := input.InputSet().Intersect(selected)
	if err != nil {
		return ScopedConclusion{}, err
	}
	assumptions := append(input.Assumptions(), assumption)
	restricted, err := NewInputDomainWithAssumptions(input.Scope(), input.Operand(), possible, assumptions)
	if err != nil {
		return ScopedConclusion{}, err
	}
	conclusion := ScopedConclusion{summary: summary, input: input, assumptions: restricted.assumptions}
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

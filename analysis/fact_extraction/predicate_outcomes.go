package fact_extraction

import (
	"fmt"

	"github.com/lie-yan/predicate-optimization/analysis/facts"
	"github.com/lie-yan/predicate-optimization/analysis/outcome_set"
	"github.com/lie-yan/predicate-optimization/analysis/value_set"
	"github.com/lie-yan/predicate-optimization/expressions"
	"github.com/lie-yan/predicate-optimization/foundation"
)

// predicateOutcomes holds exact disjoint regions over one operand universe.
// Producers establish exactness; logical composition preserves it.
type predicateOutcomes struct {
	// Inputs producing True, including NULL when applicable.
	trueSet *outcome_set.OutcomeSet
	// Inputs producing NULL, potentially including non-null inputs.
	nullSet *outcome_set.OutcomeSet
}

// falseSet excludes both True and NULL inputs from the full universe.
func (p predicateOutcomes) falseSet() (*outcome_set.OutcomeSet, error) {
	notFalse, err := p.trueSet.Union(p.nullSet)
	if err != nil {
		return nil, err
	}
	return notFalse.Complement()
}

// negate exchanges True and False while retaining the NULL region.
func (p predicateOutcomes) negate() (predicateOutcomes, error) {
	falseSet, err := p.falseSet()
	if err != nil {
		return predicateOutcomes{}, err
	}
	return predicateOutcomes{falseSet, p.nullSet}, nil
}

// combine applies three-valued AND/OR to exact same-operand outcomes.
// NULL-producing inputs are excluded when the other operand absorbs the result.
func (p predicateOutcomes) combine(operator foundation.LogicalOperator, q predicateOutcomes) (predicateOutcomes, error) {
	var trueSet, pNeutral, qNeutral *outcome_set.OutcomeSet
	var err error
	switch operator {
	case foundation.And:
		trueSet, err = p.trueSet.Intersect(q.trueSet)
		pNeutral, qNeutral = p.trueSet, q.trueSet
	case foundation.Or:
		trueSet, err = p.trueSet.Union(q.trueSet)
		if err == nil {
			pNeutral, err = p.falseSet()
		}
		if err == nil {
			qNeutral, err = q.falseSet()
		}
	default:
		return predicateOutcomes{}, fmt.Errorf("%w: expected AND or OR outcome composition", value_set.ErrInvalidInput)
	}
	if err != nil {
		return predicateOutcomes{}, err
	}
	// AND: (N(p) ∩ (T(q) ∪ N(q))) ∪ (N(q) ∩ T(p)).
	// OR uses the same equation with False in place of True.
	qAllowsNull, err := qNeutral.Union(q.nullSet)
	if err != nil {
		return predicateOutcomes{}, err
	}
	leftNull, err := p.nullSet.Intersect(qAllowsNull)
	if err != nil {
		return predicateOutcomes{}, err
	}
	rightNull, err := q.nullSet.Intersect(pNeutral)
	if err != nil {
		return predicateOutcomes{}, err
	}
	nullSet, err := leftNull.Union(rightNull)
	if err != nil {
		return predicateOutcomes{}, err
	}
	return predicateOutcomes{trueSet, nullSet}, nil
}

// legacySummary bridges outcome algebra to the current restricted constructor.
// Non-null NULL outcomes cannot be discarded to fit the legacy representation.
// Remove this bridge when all consumers support generalized summary construction.
func (p predicateOutcomes) legacySummary(operand *expressions.ReferenceExpression, source expressions.Expression) (*facts.PredicateSummary, error) {
	if !p.trueSet.Type().EqualsTo(operand.Type()) || !p.nullSet.Type().EqualsTo(operand.Type()) {
		return nil, fmt.Errorf("%w: outcome sets must match the operand universe", value_set.ErrIncompatibleTypes)
	}
	disjoint, err := p.trueSet.IsDisjointFrom(p.nullSet)
	if err != nil {
		return nil, err
	}
	if !disjoint {
		return nil, fmt.Errorf("%w: overlapping True and NULL outcomes", value_set.ErrInvalidInput)
	}
	empty, err := p.nullSet.NonNullValues().IsEmpty()
	if err != nil {
		return nil, err
	}
	if !empty {
		return nil, fmt.Errorf("%w: non-null NULL outcomes require generalized summaries", value_set.ErrUnsupported)
	}
	nullTruth := foundation.Optional[foundation.TruthValue]{}
	if operand.Type().Nullability() == foundation.MayNull {
		truth := foundation.False
		if p.trueSet.IncludesNull() {
			truth = foundation.True
		} else if p.nullSet.IncludesNull() {
			truth = foundation.Null
		}
		nullTruth = foundation.Some(truth)
	}
	return facts.NewPredicateSummary(operand, p.trueSet.NonNullValues(), nullTruth, source)
}

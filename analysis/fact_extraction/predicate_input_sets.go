package fact_extraction

import (
	"fmt"

	"github.com/lie-yan/predicate-optimization/analysis/input_value_set"
	"github.com/lie-yan/predicate-optimization/analysis/value_set"
	"github.com/lie-yan/predicate-optimization/foundation"
)

// predicateInputSets holds exact disjoint regions over one operand universe.
// Producers establish exactness; logical composition preserves it.
type predicateInputSets struct {
	// Inputs producing True, including NULL when applicable.
	trueSet *input_value_set.InputValueSet
	// Inputs producing NULL, potentially including non-null inputs.
	nullSet *input_value_set.InputValueSet
}

// falseInputs excludes both True and NULL inputs from the full universe.
func (p predicateInputSets) falseInputs() (*input_value_set.InputValueSet, error) {
	notFalse, err := p.trueSet.Union(p.nullSet)
	if err != nil {
		return nil, err
	}
	return notFalse.Complement()
}

// negate exchanges True and False while retaining the NULL region.
func (p predicateInputSets) negate() (predicateInputSets, error) {
	falseSet, err := p.falseInputs()
	if err != nil {
		return predicateInputSets{}, err
	}
	return predicateInputSets{falseSet, p.nullSet}, nil
}

// combine applies three-valued AND/OR to exact same-operand outcomes.
// NULL-producing inputs are excluded when the other operand absorbs the result.
func (p predicateInputSets) combine(operator foundation.LogicalOperator, q predicateInputSets) (predicateInputSets, error) {
	var trueSet, pNeutral, qNeutral *input_value_set.InputValueSet
	var err error
	switch operator {
	case foundation.And:
		trueSet, err = p.trueSet.Intersect(q.trueSet)
		pNeutral, qNeutral = p.trueSet, q.trueSet
	case foundation.Or:
		trueSet, err = p.trueSet.Union(q.trueSet)
		if err == nil {
			pNeutral, err = p.falseInputs()
		}
		if err == nil {
			qNeutral, err = q.falseInputs()
		}
	default:
		return predicateInputSets{}, fmt.Errorf("%w: expected AND or OR outcome composition", value_set.ErrInvalidInput)
	}
	if err != nil {
		return predicateInputSets{}, err
	}
	// AND: (N(p) ∩ (T(q) ∪ N(q))) ∪ (N(q) ∩ T(p)).
	// OR uses the same equation with False in place of True.
	qAllowsNull, err := qNeutral.Union(q.nullSet)
	if err != nil {
		return predicateInputSets{}, err
	}
	leftNull, err := p.nullSet.Intersect(qAllowsNull)
	if err != nil {
		return predicateInputSets{}, err
	}
	rightNull, err := q.nullSet.Intersect(pNeutral)
	if err != nil {
		return predicateInputSets{}, err
	}
	nullSet, err := leftNull.Union(rightNull)
	if err != nil {
		return predicateInputSets{}, err
	}
	return predicateInputSets{trueSet, nullSet}, nil
}

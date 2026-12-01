// Package facts provides immutable predicate summaries shared by extraction,
// scoped reasoning and expression reconstruction.
package facts

import (
	"fmt"

	"github.com/lie-yan/predicate-optimization/analysis/input_value_set"
	"github.com/lie-yan/predicate-optimization/analysis/value_set"
	"github.com/lie-yan/predicate-optimization/expressions"
	"github.com/lie-yan/predicate-optimization/foundation"
	"github.com/lie-yan/predicate-optimization/internal/assertions"
	"github.com/lie-yan/predicate-optimization/types"
)

// PredicateSummary stores exact True and NULL input regions for one operand.
// Exactness is a producer obligation; construction checks representation only.
// Inputs are immutable and shared. The zero value is invalid.
type PredicateSummary struct {
	// operand identifies the referenced input whose values the summary constrains.
	operand *expressions.ReferenceExpression
	// trueSet contains all operand inputs producing True, including NULL when applicable.
	trueSet *input_value_set.InputValueSet
	// nullSet contains all operand inputs producing NULL, including non-null inputs.
	nullSet *input_value_set.InputValueSet
	// resultType preserves the source predicate's Boolean type, including its declared nullability.
	resultType *types.BoolType
	// source retains the original predicate expression described by this summary.
	source expressions.Expression
}

// NewPredicateSummary shares exact True and NULL input regions.
// Both must match the operand's full Type and be disjoint. A Bool! source requires
// an empty NULL region; Bool? may have one. Set errors propagate without a summary.
// Inputs must be constructed and immutable; semantic exactness belongs to the producer.
func NewPredicateSummary(operand *expressions.ReferenceExpression, trueSet, nullSet *input_value_set.InputValueSet, source expressions.Expression) (*PredicateSummary, error) {
	assertions.NotNilPointer(operand)
	assertions.NotNil(source)
	resultType, ok := source.Type().(*types.BoolType)
	if !ok {
		return nil, fmt.Errorf("%w: predicate summary source must have Boolean type", value_set.ErrInvalidInput)
	}
	if !operand.Type().EqualsTo(trueSet.Type()) || !operand.Type().EqualsTo(nullSet.Type()) {
		return nil, fmt.Errorf("%w: outcome sets must match the full operand Type", value_set.ErrIncompatibleTypes)
	}
	disjoint, err := trueSet.IsDisjointFrom(nullSet)
	if err != nil {
		return nil, err
	}
	if !disjoint {
		return nil, fmt.Errorf("%w: True and NULL outcome regions overlap", value_set.ErrInvalidInput)
	}
	if resultType.Nullability() == foundation.NonNull {
		empty, err := nullSet.IsEmpty()
		if err != nil {
			return nil, err
		}
		if !empty {
			return nil, fmt.Errorf("%w: non-nullable result requires an empty NULL region", value_set.ErrInvalidInput)
		}
	}
	return &PredicateSummary{operand: operand, trueSet: trueSet, nullSet: nullSet, resultType: resultType, source: source}, nil
}

// Operand returns the shared reference whose full domain the sets describe.
func (s *PredicateSummary) Operand() *expressions.ReferenceExpression {
	s.assertConstructed()
	return s.operand
}

// TrueSet returns the exact inputs for which the predicate is True.
func (s *PredicateSummary) TrueSet() *input_value_set.InputValueSet {
	s.assertConstructed()
	return s.trueSet
}

// NullSet returns the exact inputs for which the predicate is NULL.
func (s *PredicateSummary) NullSet() *input_value_set.InputValueSet {
	s.assertConstructed()
	return s.nullSet
}

// NullTruth derives the result at the NULL input; absent for non-nullable operands.
// This point query is useful for null-propagating reconstruction. It makes no
// claim about NULL results at non-null inputs; use NullSet for the full region.
func (s *PredicateSummary) NullTruth() foundation.Optional[foundation.TruthValue] {
	s.assertConstructed()
	if s.operand.Type().Nullability() == foundation.NonNull {
		return foundation.Optional[foundation.TruthValue]{}
	}
	if s.trueSet.IncludesNull() {
		return foundation.Some(foundation.True)
	}
	if s.nullSet.IncludesNull() {
		return foundation.Some(foundation.Null)
	}
	return foundation.Some(foundation.False)
}

// Type returns the original Boolean result Type, preserving conservative nullability.
func (s *PredicateSummary) Type() types.Type { s.assertConstructed(); return s.resultType }

// Source returns the original predicate described by the summary.
func (s *PredicateSummary) Source() expressions.Expression { s.assertConstructed(); return s.source }

func (s *PredicateSummary) assertConstructed() {
	if s == nil || s.operand == nil {
		panic("facts: expected constructed PredicateSummary")
	}
}

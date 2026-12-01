package fact_extraction

import (
	"github.com/lie-yan/predicate-optimization/analysis/facts"
	"github.com/lie-yan/predicate-optimization/analysis/internal/diagnostics"

	"github.com/lie-yan/predicate-optimization/analysis/input_value_set"
	finite "github.com/lie-yan/predicate-optimization/analysis/value_set/equatable_value_set"
	"github.com/lie-yan/predicate-optimization/expressions"
	"github.com/lie-yan/predicate-optimization/foundation"
	valueinterfaces "github.com/lie-yan/predicate-optimization/values/interfaces"
)

// extractLogical combines only exact summaries about the same reference and
// full Type. Boolean literals acquire that domain from a nonconstant child;
// unsupported or mixed-operand children prevent an exact parent summary.
func (e *ScalarExtractor) extractLogical(node *expressions.LogicalExpression) (*facts.PredicateSummary, error) {
	// Collect child summaries and literal truths before choosing a common operand domain.
	count := node.ChildCount()
	summaries := make([]*facts.PredicateSummary, count)
	truths := make([]foundation.TruthValue, count)
	var operand *expressions.ReferenceExpression
	unsupported := false
	for i := 0; i < count; i++ {
		child := node.ChildAt(i)
		// A known Boolean literal needs no extraction; its set is assigned after domain selection.
		if literal, ok := child.(*expressions.LiteralExpression); ok && !literal.Value().IsNull() {
			if literal.Value().(valueinterfaces.BoolValue).Bool() {
				truths[i] = foundation.True
			}
			continue
		}
		// Recursively analyze non-literals, retaining failures separately from unsupported children.
		result, err := e.Extract(child)
		if err != nil {
			return nil, err
		}
		summary, present := result.Summary().Get()
		if !present {
			unsupported = true
			continue
		}
		// Every exact child must constrain the same column identity and full Type.
		summaries[i] = summary
		if operand == nil {
			operand = summary.Operand()
		} else if !operand.EqualsTo(summary.Operand()) {
			unsupported = true
		}
	}
	// Inspect all children before rejecting the group: a decisive literal or an
	// unsupported sibling must not hide a later provider failure.
	if unsupported {
		return nil, diagnostics.LogicalUnsupported()
	}
	// Constants alone do not identify a value universe for a predicate summary.
	if operand == nil {
		return nil, diagnostics.ConstantOnly()
	}
	// Lift admitted non-null literals into the common operand universe.
	var combined predicateInputSets
	for i, summary := range summaries {
		var child predicateInputSets
		var err error
		if summary != nil {
			child = predicateInputSets{summary.TrueInputs(), summary.NullInputs()}
		} else {
			empty, createErr := finite.NewEquatableValueSet(e.factory, operand.Type(), nil)
			if createErr != nil {
				return nil, createErr
			}
			emptyOutcome, createErr := input_value_set.NewInputValueSet(operand.Type(), empty, false)
			if createErr != nil {
				return nil, createErr
			}
			child = predicateInputSets{emptyOutcome, emptyOutcome}
			if truths[i] == foundation.True {
				child.trueSet, err = emptyOutcome.Complement()
				if err != nil {
					return nil, err
				}
			}
		}
		if i == 0 {
			combined = child
			continue
		}
		combined, err = combined.combine(node.Operator(), child)
		if err != nil {
			return nil, err
		}
	}
	if node.Operator() == foundation.Not {
		var err error
		combined, err = combined.negate()
		if err != nil {
			return nil, err
		}
	}
	return facts.NewPredicateSummaryFromInputSets(operand, combined.trueSet, combined.nullSet, node)
}

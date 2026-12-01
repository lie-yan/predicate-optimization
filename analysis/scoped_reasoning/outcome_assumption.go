package scoped_reasoning

import (
	"fmt"

	"github.com/lie-yan/predicate-optimization/analysis/value_set"
	"github.com/lie-yan/predicate-optimization/foundation"
)

// OutcomeAssumption labels a retained occurrence with an assumed result.
// Registration alone proves nothing. Instances are immutable; the zero value is invalid.
type OutcomeAssumption struct {
	// premise identifies the retained occurrence and its scope.
	premise *Premise
	// outcome is the result assumed for this occurrence.
	outcome foundation.TruthValue
}

// NewOutcomeAssumption labels a constructed occurrence without proving it.
// Even an impossible outcome is representable; restriction determines reachability.
func NewOutcomeAssumption(premise *Premise, outcome foundation.TruthValue) (*OutcomeAssumption, error) {
	premise.assertConstructed()
	if outcome != foundation.True && outcome != foundation.False && outcome != foundation.Null {
		return nil, fmt.Errorf("%w: invalid assumed outcome", value_set.ErrInvalidInput)
	}
	return &OutcomeAssumption{premise: premise, outcome: outcome}, nil
}

// Premise returns the shared retained occurrence.
func (a *OutcomeAssumption) Premise() *Premise { a.assertConstructed(); return a.premise }

// Outcome returns the assumed result, not a proved truth.
func (a *OutcomeAssumption) Outcome() foundation.TruthValue { a.assertConstructed(); return a.outcome }

// Scope returns the occurrence's scope.
func (a *OutcomeAssumption) Scope() *Scope { return a.Premise().Scope() }

// EqualsTo compares occurrence identity and outcome together.
func (a *OutcomeAssumption) EqualsTo(other *OutcomeAssumption) bool {
	a.assertConstructed()
	other.assertConstructed()
	return a.premise.EqualsTo(other.premise) && a.outcome == other.outcome
}

func (a *OutcomeAssumption) assertConstructed() {
	if a == nil || a.premise == nil {
		panic("scoped_reasoning: expected constructed OutcomeAssumption")
	}
}

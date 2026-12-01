package scoped_reasoning

import (
	"fmt"

	"github.com/lie-yan/predicate-optimization/analysis/input_value_set"
	"github.com/lie-yan/predicate-optimization/analysis/value_set"
	"github.com/lie-yan/predicate-optimization/expressions"
	"github.com/lie-yan/predicate-optimization/foundation"
	"github.com/lie-yan/predicate-optimization/internal/assertions"
)

// InputDomain is an immutable input region with scoped dependencies.
// It may overapproximate runtime inputs and does not authorize rewriting.
// Use a domain constructor; methods require a constructed receiver.
type InputDomain struct {
	// Scope in which the restriction and its premises apply.
	scope *Scope
	// Shared reference retaining its full declared Type.
	operand *expressions.ReferenceExpression
	// Possible inputs, including NULL membership; Type matches operand.Type().
	inputSet *input_value_set.InputValueSet
	// Owned, deduplicated dependencies in first-occurrence order.
	assumptions []*OutcomeAssumption
}

// NewInputDomain is the True-only convenience constructor. Each supplied occurrence
// becomes an explicit True assumption; use NewInputDomainWithAssumptions for other outcomes.
func NewInputDomain(scope *Scope, operand *expressions.ReferenceExpression, region *input_value_set.InputValueSet, premises []*Premise) (*InputDomain, error) {
	assumptions := make([]*OutcomeAssumption, 0, len(premises))
	for _, premise := range premises {
		assumption, err := NewOutcomeAssumption(premise, foundation.True)
		if err != nil {
			return nil, err
		}
		assumptions = append(assumptions, assumption)
	}
	return NewInputDomainWithAssumptions(scope, operand, region, assumptions)
}

// NewInputDomainWithAssumptions shares a full input region and copies dependencies.
// The region must match the operand's full Type. Same-occurrence/same-outcome entries
// are deduplicated in first-occurrence order; conflicting outcomes are invalid.
// The caller establishes sound inputs and complete dependencies; construction proves nothing.
func NewInputDomainWithAssumptions(scope *Scope, operand *expressions.ReferenceExpression, region *input_value_set.InputValueSet, assumptions []*OutcomeAssumption) (*InputDomain, error) {
	scope.assertConstructed()
	assertions.NotNilPointer(operand)
	if !operand.Type().EqualsTo(region.Type()) {
		return nil, fmt.Errorf("%w: input region must match the full operand Type", value_set.ErrIncompatibleTypes)
	}
	owned := make([]*OutcomeAssumption, 0, len(assumptions))
	seen := make(map[*premiseIdentity]foundation.TruthValue, len(assumptions))
	for _, assumption := range assumptions {
		assumption.assertConstructed()
		if !scope.EqualsTo(assumption.Scope()) {
			return nil, fmt.Errorf("%w: assumption belongs to another scope", value_set.ErrInvalidInput)
		}
		identity := assumption.premise.identity
		if outcome, exists := seen[identity]; exists {
			if outcome != assumption.outcome {
				return nil, fmt.Errorf("%w: conflicting outcomes for one occurrence", value_set.ErrInvalidInput)
			}
			continue
		}
		seen[identity] = assumption.outcome
		owned = append(owned, assumption)
	}
	return &InputDomain{scope: scope, operand: operand, inputSet: region, assumptions: owned}, nil
}

// Scope returns the owner of this domain's assumptions.
func (d *InputDomain) Scope() *Scope { d.assertConstructed(); return d.scope }

// Operand returns the shared reference with its original full Type.
func (d *InputDomain) Operand() *expressions.ReferenceExpression {
	d.assertConstructed()
	return d.operand
}

// InputSet returns the shared full input region; it may overapproximate runtime inputs.
func (d *InputDomain) InputSet() *input_value_set.InputValueSet {
	d.assertConstructed()
	return d.inputSet
}

// AssumptionCount returns the number of dependencies in retained order.
func (d *InputDomain) AssumptionCount() int {
	d.assertConstructed()
	return len(d.assumptions)
}

// AssumptionAt returns a shared immutable dependency; an out-of-range index panics.
func (d *InputDomain) AssumptionAt(index int) *OutcomeAssumption {
	d.assertConstructed()
	return d.assumptions[index]
}

// Assumptions returns an owned slice sharing immutable labeled dependencies.
func (d *InputDomain) Assumptions() []*OutcomeAssumption {
	d.assertConstructed()
	return append([]*OutcomeAssumption(nil), d.assumptions...)
}

// assertConstructed rejects nil/zero domains; shared inputs remain trusted immutable values.
func (d *InputDomain) assertConstructed() {
	if d == nil || d.scope == nil {
		panic("scoped_reasoning: expected constructed InputDomain")
	}
}

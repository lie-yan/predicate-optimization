package scoped_reasoning

import (
	"fmt"

	"github.com/lie-yan/predicate-optimization/analysis/input_value_set"
	"github.com/lie-yan/predicate-optimization/analysis/value_set"
	"github.com/lie-yan/predicate-optimization/expressions"
	"github.com/lie-yan/predicate-optimization/internal/assertions"
)

// InputDomain is an immutable input region with scoped dependencies.
// It may overapproximate runtime inputs and does not authorize rewriting.
// Construct it with NewInputDomain; methods require a constructed receiver.
type InputDomain struct {
	// Scope in which the restriction and its premises apply.
	scope *Scope
	// Shared reference retaining its full declared Type.
	operand *expressions.ReferenceExpression
	// Possible inputs, including NULL membership; Type matches operand.Type().
	inputSet *input_value_set.InputValueSet
	// Owned, deduplicated dependencies in first-occurrence order.
	premises []*Premise
}

// NewInputDomain shares a full input region and copies same-scope dependencies.
// The region must match the operand's full Type; empty and null-only regions are valid.
// Premises are deduplicated by identity. The caller supplies sound inputs and all
// dependencies; construction checks representation without inferring facts.
func NewInputDomain(scope *Scope, operand *expressions.ReferenceExpression, region *input_value_set.InputValueSet, premises []*Premise) (*InputDomain, error) {
	scope.assertConstructed()
	assertions.NotNilPointer(operand)
	if !operand.Type().EqualsTo(region.Type()) {
		return nil, fmt.Errorf("%w: input region must match the full operand Type", value_set.ErrIncompatibleTypes)
	}
	owned := make([]*Premise, 0, len(premises))
	seen := make(map[*premiseIdentity]struct{}, len(premises))
	for _, premise := range premises {
		premise.assertConstructed()
		if !scope.EqualsTo(premise.Scope()) {
			return nil, fmt.Errorf("scoped_reasoning: premise belongs to another scope")
		}
		if _, exists := seen[premise.identity]; !exists {
			seen[premise.identity] = struct{}{}
			owned = append(owned, premise)
		}
	}
	return &InputDomain{scope: scope, operand: operand, inputSet: region, premises: owned}, nil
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

// Premises returns an owned slice sharing immutable occurrence tokens.
func (d *InputDomain) Premises() []*Premise {
	d.assertConstructed()
	return append([]*Premise(nil), d.premises...)
}

// assertConstructed rejects nil/zero domains; shared inputs remain trusted immutable values.
func (d *InputDomain) assertConstructed() {
	if d == nil || d.scope == nil {
		panic("scoped_reasoning: expected constructed InputDomain")
	}
}

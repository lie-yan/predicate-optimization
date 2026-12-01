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

// NewInputDomain converts legacy value/null inputs to a full InputValueSet.
// Values must match the operand's non-null Type; NULL requires a nullable operand.
// Empty and null-only regions are valid. Premises must share scope and are copied
// and deduplicated by identity. The caller supplies sound inputs and all dependencies.
// Nil/unconstructed inputs violate preconditions; inconsistent inputs return errors.
func NewInputDomain(scope *Scope, operand *expressions.ReferenceExpression, possibleValues value_set.ValueSet, nullPossible bool, premises []*Premise) (*InputDomain, error) {
	scope.assertConstructed()
	assertions.NotNilPointer(operand)
	assertions.NotNil(possibleValues)
	if possibleValues.Type().Nullability() != foundation.NonNull || !operand.Type().EqualsToIgnoringNullability(possibleValues.Type()) {
		return nil, fmt.Errorf("%w: input values must match the non-null operand domain", value_set.ErrIncompatibleTypes)
	}
	if nullPossible && operand.Type().Nullability() != foundation.MayNull {
		return nil, fmt.Errorf("scoped_reasoning: non-nullable operand cannot admit null input")
	}
	region, err := input_value_set.NewInputValueSet(operand.Type(), possibleValues, nullPossible)
	if err != nil {
		return nil, err
	}
	return newInputDomain(scope, operand, region, premises)
}

// newInputDomain shares region after checking its full Type against operand.
// It owns the premise slice and rejects foreign scopes without inferring facts.
func newInputDomain(scope *Scope, operand *expressions.ReferenceExpression, region *input_value_set.InputValueSet, premises []*Premise) (*InputDomain, error) {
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

// PossibleValues returns InputSet().NonNullValues() as a shared legacy view.
func (d *InputDomain) PossibleValues() value_set.ValueSet {
	d.assertConstructed()
	return d.inputSet.NonNullValues()
}

// NullPossible returns InputSet().IncludesNull() as a legacy view.
func (d *InputDomain) NullPossible() bool { d.assertConstructed(); return d.inputSet.IncludesNull() }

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

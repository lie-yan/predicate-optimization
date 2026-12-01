// Package input_value_set represents scalar input sets with explicit NULL membership.
// Sets carry no operand identity, scope or rewrite evidence.
package input_value_set

import (
	"fmt"

	"github.com/lie-yan/predicate-optimization/analysis/value_set"
	"github.com/lie-yan/predicate-optimization/foundation"
	"github.com/lie-yan/predicate-optimization/internal/assertions"
	"github.com/lie-yan/predicate-optimization/types"
)

// InputValueSet is an immutable region of a declared scalar universe.
// Construct it with NewInputValueSet; methods require constructed receivers/operands.
// Binary operations require equal full Types, including nullability.
// ValueSet errors propagate even when NULL membership determines a query result.
type InputValueSet struct {
	// Full universe Type; may admit NULL even when this set excludes it.
	typ types.Type
	// Region with the same Type except outer nullability is NonNull.
	nonNullValues value_set.ValueSet
	// Membership of the NULL input, not a predicate result.
	includesNull bool
}

// NewInputValueSet shares immutable inputs without inspecting set contents.
// It requires a Bool, Int, Float or VARCHAR universe, matching non-null values,
// and a nullable universe if includesNull is true. Violations wrap respectively
// ErrUnsupported, ErrIncompatibleTypes or ErrInvalidInput from value_set.
// Nil inputs follow the repository's assertion preconditions.
func NewInputValueSet(typ types.Type, nonNullValues value_set.ValueSet, includesNull bool) (*InputValueSet, error) {
	assertions.NotNil(typ)
	assertions.NotNil(nonNullValues)
	switch typ.(type) {
	case *types.BoolType, *types.IntType, *types.FloatType, *types.VarCharType:
	default:
		return nil, fmt.Errorf("%w: outcome universe must be scalar", value_set.ErrUnsupported)
	}
	if nonNullValues.Type().Nullability() != foundation.NonNull || !typ.EqualsToIgnoringNullability(nonNullValues.Type()) {
		return nil, fmt.Errorf("%w: outcome values must match the non-null universe", value_set.ErrIncompatibleTypes)
	}
	if includesNull && typ.Nullability() != foundation.MayNull {
		return nil, fmt.Errorf("%w: non-nullable outcome universe cannot include NULL", value_set.ErrInvalidInput)
	}
	return &InputValueSet{typ: typ, nonNullValues: nonNullValues, includesNull: includesNull}, nil
}

// Type returns the shared full declared universe Type, including nullability.
// NonNullValues().Type() instead describes only the non-null component.
func (s *InputValueSet) Type() types.Type { s.assertConstructed(); return s.typ }

// NonNullValues returns the shared immutable non-null region.
func (s *InputValueSet) NonNullValues() value_set.ValueSet {
	s.assertConstructed()
	return s.nonNullValues
}

// IncludesNull reports whether the NULL operand input belongs to this set.
func (s *InputValueSet) IncludesNull() bool { s.assertConstructed(); return s.includesNull }

// Union returns inputs belonging to either set.
func (s *InputValueSet) Union(other *InputValueSet) (*InputValueSet, error) {
	if err := s.checkCompatible(other); err != nil {
		return nil, err
	}
	values, err := s.nonNullValues.Union(other.nonNullValues)
	if err != nil {
		return nil, err
	}
	return NewInputValueSet(s.typ, values, s.includesNull || other.includesNull)
}

// Intersect returns inputs belonging to both sets.
func (s *InputValueSet) Intersect(other *InputValueSet) (*InputValueSet, error) {
	if err := s.checkCompatible(other); err != nil {
		return nil, err
	}
	values, err := s.nonNullValues.Intersect(other.nonNullValues)
	if err != nil {
		return nil, err
	}
	return NewInputValueSet(s.typ, values, s.includesNull && other.includesNull)
}

// Difference returns inputs in s but not other; this is complement relative to s.
func (s *InputValueSet) Difference(other *InputValueSet) (*InputValueSet, error) {
	if err := s.checkCompatible(other); err != nil {
		return nil, err
	}
	values, err := s.nonNullValues.Difference(other.nonNullValues)
	if err != nil {
		return nil, err
	}
	return NewInputValueSet(s.typ, values, s.includesNull && !other.includesNull)
}

// Complement returns inputs outside s in its declared universe.
// NULL membership flips only for nullable universes; use Difference for a restricted domain.
func (s *InputValueSet) Complement() (*InputValueSet, error) {
	s.assertConstructed()
	values, err := s.nonNullValues.Complement()
	if err != nil {
		return nil, err
	}
	return NewInputValueSet(s.typ, values, s.typ.Nullability() == foundation.MayNull && !s.includesNull)
}

// IsSubsetOf reports whether every input in s belongs to other, including NULL.
func (s *InputValueSet) IsSubsetOf(other *InputValueSet) (bool, error) {
	if err := s.checkCompatible(other); err != nil {
		return false, err
	}
	subset, err := s.nonNullValues.IsSubsetOf(other.nonNullValues)
	if err != nil {
		return false, err
	}
	return subset && (!s.includesNull || other.includesNull), nil
}

// IsDisjointFrom reports whether the sets share no input, including NULL.
func (s *InputValueSet) IsDisjointFrom(other *InputValueSet) (bool, error) {
	if err := s.checkCompatible(other); err != nil {
		return false, err
	}
	disjoint, err := s.nonNullValues.IsDisjointFrom(other.nonNullValues)
	if err != nil {
		return false, err
	}
	return disjoint && (!s.includesNull || !other.includesNull), nil
}

// EqualsTo compares mathematical regions, independently of representation.
func (s *InputValueSet) EqualsTo(other *InputValueSet) (bool, error) {
	if err := s.checkCompatible(other); err != nil {
		return false, err
	}
	equal, err := s.nonNullValues.EqualsTo(other.nonNullValues)
	if err != nil {
		return false, err
	}
	return equal && s.includesNull == other.includesNull, nil
}

// IsEmpty reports whether s contains no inputs; a null-only set is nonempty.
func (s *InputValueSet) IsEmpty() (bool, error) {
	s.assertConstructed()
	empty, err := s.nonNullValues.IsEmpty()
	if err != nil {
		return false, err
	}
	return empty && !s.includesNull, nil
}

// IsUniversal reports coverage of every input admitted by the declared Type.
func (s *InputValueSet) IsUniversal() (bool, error) {
	s.assertConstructed()
	universal, err := s.nonNullValues.IsUniversal()
	if err != nil {
		return false, err
	}
	return universal && (s.typ.Nullability() == foundation.NonNull || s.includesNull), nil
}

// checkCompatible validates construction and the full universe before set operations.
func (s *InputValueSet) checkCompatible(other *InputValueSet) error {
	s.assertConstructed()
	other.assertConstructed()
	if !s.typ.EqualsTo(other.typ) {
		return fmt.Errorf("%w: outcome universes must have equal full Types", value_set.ErrIncompatibleTypes)
	}
	return nil
}

// assertConstructed rejects nil/zero receivers; shared inputs remain trusted immutable values.
func (s *InputValueSet) assertConstructed() {
	if s == nil || s.typ == nil || s.nonNullValues == nil {
		panic("input_value_set: expected constructed InputValueSet")
	}
}

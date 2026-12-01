package input_value_set_test

import (
	"errors"
	"math"
	"testing"

	"github.com/lie-yan/predicate-optimization/analysis/input_value_set"
	"github.com/lie-yan/predicate-optimization/analysis/value_set"
	finite "github.com/lie-yan/predicate-optimization/analysis/value_set/equatable_value_set"
	"github.com/lie-yan/predicate-optimization/foundation"
	"github.com/lie-yan/predicate-optimization/internal/assertions"
	testbedvalues "github.com/lie-yan/predicate-optimization/testbed/values"
	"github.com/lie-yan/predicate-optimization/types"
	valueinterfaces "github.com/lie-yan/predicate-optimization/values/interfaces"
)

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// Bits independently encode membership of false, true and the NULL input.
func boolSet(typ types.Type, mask int, excluded bool) *input_value_set.InputValueSet {
	var values []valueinterfaces.Value
	for i, v := range []bool{false, true} {
		if (mask&(1<<i) != 0) != excluded {
			values = append(values, must(testbedvalues.NewBool(typ.(*types.BoolType), v)))
		}
	}
	var set value_set.ValueSet
	if excluded {
		set = must(finite.NewExcludedEquatableValueSet(testbedvalues.ValueFactory{}, typ, values))
	} else {
		set = must(finite.NewEquatableValueSet(testbedvalues.ValueFactory{}, typ, values))
	}
	return must(input_value_set.NewInputValueSet(typ, set, mask&4 != 0))
}

func checkMask(t *testing.T, set *input_value_set.InputValueSet, typ types.Type, want int) {
	t.Helper()
	if !set.Type().EqualsTo(typ) {
		t.Fatal("full universe Type changed")
	}
	got := 0
	for i, v := range []bool{false, true} {
		if must(set.NonNullValues().Contains(must(testbedvalues.NewBool(typ.(*types.BoolType), v)))) {
			got |= 1 << i
		}
	}
	if set.IncludesNull() {
		got |= 4
	}
	if got != want {
		t.Fatalf("membership mask = %03b, want %03b", got, want)
	}
	full := 3
	if typ.Nullability() == foundation.MayNull {
		full = 7
	}
	if must(set.IsEmpty()) != (want == 0) || must(set.IsUniversal()) != (want == full) {
		t.Fatal("empty/universal query disagrees with enumerated universe")
	}
}

func TestExhaustiveBooleanUniverseAlgebra(t *testing.T) {
	for _, n := range []foundation.Nullability{foundation.NonNull, foundation.MayNull} {
		typ := must(types.NewBoolType(n))
		full := 3
		if n == foundation.MayNull {
			full = 7
		}
		for _, excluded := range []bool{false, true} {
			for a := 0; a <= full; a++ {
				left := boolSet(typ, a, excluded)
				checkMask(t, must(left.Complement()), typ, full^a)
				for b := 0; b <= full; b++ {
					right := boolSet(typ, b, !excluded)
					checkMask(t, must(left.Union(right)), typ, a|b)
					checkMask(t, must(left.Intersect(right)), typ, a&b)
					checkMask(t, must(left.Difference(right)), typ, a&^b)
					if must(left.IsSubsetOf(right)) != (a&^b == 0) || must(left.IsDisjointFrom(right)) != (a&b == 0) || must(left.EqualsTo(right)) != (a == b) {
						t.Fatalf("query mismatch for masks %03b, %03b", a, b)
					}
					checkMask(t, left, typ, a)
					checkMask(t, right, typ, b)
				}
			}
		}
	}
}

func TestFloatExceptionalValuesAndMixedRepresentations(t *testing.T) {
	for _, width := range []types.FloatWidth{types.Float32, types.Float64} {
		typ := must(types.NewFloatType(width, foundation.MayNull))
		value := func(n float64) valueinterfaces.Value { return must(testbedvalues.NewFloat(typ, n)) }
		values := []valueinterfaces.Value{value(math.NaN()), value(math.Inf(1)), value(math.Copysign(0, -1))}
		finiteSet := must(finite.NewEquatableValueSet(testbedvalues.ValueFactory{}, typ, values))
		left := must(input_value_set.NewInputValueSet(typ, finiteSet, true))
		right := must(input_value_set.NewInputValueSet(typ, must(finiteSet.ToSortedRangeSet()), true))
		if left.Type() != typ || left.NonNullValues() != finiteSet || !must(left.EqualsTo(right)) {
			t.Fatal("immutable inputs or representation-independent equality lost")
		}
		complement := must(left.Complement())
		for _, sample := range []struct {
			input float64
			want  bool
		}{{math.NaN(), true}, {math.Inf(1), true}, {0, true}, {math.Inf(-1), false}, {1, false}} {
			if must(left.NonNullValues().Contains(value(sample.input))) != sample.want || must(complement.NonNullValues().Contains(value(sample.input))) == sample.want {
				t.Fatal("NaN, signed zero or infinity membership changed")
			}
		}
		if complement.IncludesNull() || !must(must(left.Union(complement)).IsUniversal()) || !must(must(left.Intersect(complement)).IsEmpty()) {
			t.Fatal("complement failed to partition full universe")
		}
		if !must(must(left.Intersect(right)).EqualsTo(left)) || !must(must(left.Difference(right)).IsEmpty()) {
			t.Fatal("mixed finite/range operations disagree")
		}
	}
}

type typedSet struct {
	value_set.ValueSet
	typ types.Type
}

func (s typedSet) Type() types.Type { return s.typ }

func TestConstructionAndFullTypeCompatibility(t *testing.T) {
	boolean := must(types.NewBoolType(foundation.NonNull))
	empty := must(finite.NewEquatableValueSet(testbedvalues.ValueFactory{}, boolean, nil))
	if _, err := input_value_set.NewInputValueSet(boolean, empty, true); !errors.Is(err, value_set.ErrInvalidInput) {
		t.Fatal("non-nullable universe admitted NULL")
	}
	if _, err := input_value_set.NewInputValueSet(boolean, typedSet{empty, must(boolean.WithNullability(foundation.MayNull))}, false); !errors.Is(err, value_set.ErrIncompatibleTypes) {
		t.Fatal("nullable underlying ValueSet Type admitted")
	}
	integer := must(types.NewIntType(types.Int64, foundation.NonNull))
	if _, err := input_value_set.NewInputValueSet(integer, empty, false); !errors.Is(err, value_set.ErrIncompatibleTypes) {
		t.Fatal("different non-null Type admitted")
	}
	array := must(types.NewArrayType(integer, foundation.NonNull))
	if _, err := input_value_set.NewInputValueSet(array, typedSet{empty, array}, false); !errors.Is(err, value_set.ErrUnsupported) {
		t.Fatal("composite universe admitted")
	}
	bound := uint64(8)
	for _, typ := range []types.Type{
		integer,
		must(types.NewIntType(types.Int32, foundation.MayNull)),
		must(types.NewVarCharType(&bound, foundation.MayNull)),
	} {
		values := must(finite.NewEquatableValueSet(testbedvalues.ValueFactory{}, typ, nil))
		set := must(input_value_set.NewInputValueSet(typ, values, false))
		if set.Type() != typ || set.NonNullValues() != values {
			t.Fatal("stored Type lost identity, width, bounds or universe nullability")
		}
		complement := must(set.Complement())
		if !complement.Type().EqualsTo(typ) || complement.IncludesNull() != (typ.Nullability() == foundation.MayNull) {
			t.Fatal("complement confused universe nullability with current NULL membership")
		}
	}
	for _, pair := range [][2]types.Type{
		{boolean, must(boolean.WithNullability(foundation.MayNull))},
		{integer, must(types.NewIntType(types.Int32, foundation.NonNull))},
		{must(types.NewVarCharType(nil, foundation.NonNull)), must(types.NewVarCharType(&bound, foundation.NonNull))},
	} {
		left := must(input_value_set.NewInputValueSet(pair[0], must(finite.NewEquatableValueSet(testbedvalues.ValueFactory{}, pair[0], nil)), false))
		right := must(input_value_set.NewInputValueSet(pair[1], must(finite.NewEquatableValueSet(testbedvalues.ValueFactory{}, pair[1], nil)), false))
		for _, op := range []func(*input_value_set.InputValueSet) (*input_value_set.InputValueSet, error){left.Union, left.Intersect, left.Difference} {
			if result, err := op(right); result != nil || !errors.Is(err, value_set.ErrIncompatibleTypes) {
				t.Fatal("binary operation accepted incompatible full Types")
			}
		}
		for _, query := range []func(*input_value_set.InputValueSet) (bool, error){left.EqualsTo, left.IsSubsetOf, left.IsDisjointFrom} {
			if result, err := query(right); result || !errors.Is(err, value_set.ErrIncompatibleTypes) {
				t.Fatal("binary query accepted incompatible full Types")
			}
		}
	}
}

type failingSet struct {
	value_set.ValueSet
	err error
}

func (s failingSet) Union(value_set.ValueSet) (value_set.ValueSet, error)      { return nil, s.err }
func (s failingSet) Intersect(value_set.ValueSet) (value_set.ValueSet, error)  { return nil, s.err }
func (s failingSet) Difference(value_set.ValueSet) (value_set.ValueSet, error) { return nil, s.err }
func (s failingSet) Complement() (value_set.ValueSet, error)                   { return nil, s.err }
func (s failingSet) IsSubsetOf(value_set.ValueSet) (bool, error)               { return false, s.err }
func (s failingSet) IsDisjointFrom(value_set.ValueSet) (bool, error)           { return false, s.err }
func (s failingSet) EqualsTo(value_set.ValueSet) (bool, error)                 { return false, s.err }
func (s failingSet) IsEmpty() (bool, error)                                    { return false, s.err }
func (s failingSet) IsUniversal() (bool, error)                                { return false, s.err }

func TestUnderlyingFailuresAreNotTruthValues(t *testing.T) {
	typ := must(types.NewBoolType(foundation.MayNull))
	empty := must(finite.NewEquatableValueSet(testbedvalues.ValueFactory{}, typ, nil))
	for _, failure := range []error{value_set.ErrUnsupported, errors.New("injected set failure")} {
		for _, includesNull := range []bool{false, true} {
			left := must(input_value_set.NewInputValueSet(typ, failingSet{empty, failure}, includesNull))
			for _, otherNull := range []bool{false, true} {
				right := must(input_value_set.NewInputValueSet(typ, empty, otherNull))
				for _, op := range []func(*input_value_set.InputValueSet) (*input_value_set.InputValueSet, error){left.Union, left.Intersect, left.Difference} {
					if result, err := op(right); result != nil || !errors.Is(err, failure) {
						t.Fatal("operation lost underlying error or returned partial set")
					}
				}
				for _, query := range []func(*input_value_set.InputValueSet) (bool, error){left.EqualsTo, left.IsSubsetOf, left.IsDisjointFrom} {
					if result, err := query(right); result || !errors.Is(err, failure) {
						t.Fatal("NULL membership hid a query failure")
					}
				}
			}
			if result, err := left.Complement(); result != nil || !errors.Is(err, failure) {
				t.Fatal("complement lost underlying failure")
			}
			for _, query := range []func() (bool, error){left.IsEmpty, left.IsUniversal} {
				if result, err := query(); result || !errors.Is(err, failure) {
					t.Fatal("unary query lost underlying failure")
				}
			}
		}
	}
}

func TestPreconditions(t *testing.T) {
	typ := must(types.NewBoolType(foundation.NonNull))
	valid := boolSet(typ, 0, false)
	var calls []func()
	for _, bad := range []*input_value_set.InputValueSet{nil, {}} {
		calls = append(calls,
			func() { bad.Type() }, func() { bad.NonNullValues() }, func() { bad.IncludesNull() },
			func() { _, _ = bad.Complement() }, func() { _, _ = bad.IsEmpty() }, func() { _, _ = bad.IsUniversal() },
		)
		for _, op := range []func(*input_value_set.InputValueSet) (*input_value_set.InputValueSet, error){valid.Union, valid.Intersect, valid.Difference} {
			calls = append(calls, func() { _, _ = op(bad) })
		}
		for _, query := range []func(*input_value_set.InputValueSet) (bool, error){valid.EqualsTo, valid.IsSubsetOf, valid.IsDisjointFrom} {
			calls = append(calls, func() { _, _ = query(bad) })
		}
	}
	if assertions.Enabled {
		calls = append(calls,
			func() { _, _ = input_value_set.NewInputValueSet(nil, valid.NonNullValues(), false) },
			func() { _, _ = input_value_set.NewInputValueSet((*types.BoolType)(nil), valid.NonNullValues(), false) },
			func() { _, _ = input_value_set.NewInputValueSet(typ, nil, false) },
			func() { _, _ = input_value_set.NewInputValueSet(typ, (*finite.EquatableValueSet)(nil), false) },
		)
	}
	for i, call := range calls {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("invalid call %d did not panic", i)
				}
			}()
			call()
		}()
	}
}

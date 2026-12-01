package facts_test

import (
	"errors"
	"testing"

	"github.com/lie-yan/predicate-optimization/analysis/facts"
	"github.com/lie-yan/predicate-optimization/analysis/input_value_set"
	"github.com/lie-yan/predicate-optimization/analysis/value_set"
	finite "github.com/lie-yan/predicate-optimization/analysis/value_set/equatable_value_set"
	"github.com/lie-yan/predicate-optimization/foundation"
	testbedvalues "github.com/lie-yan/predicate-optimization/testbed/values"
	"github.com/lie-yan/predicate-optimization/types"
	valueinterfaces "github.com/lie-yan/predicate-optimization/values/interfaces"
)

func TestGeneralizedSummaryContracts(t *testing.T) {
	typ := must(types.NewIntType(types.Int64, foundation.MayNull))
	ref := reference(typ, "t", "x")
	region := func(includeNull bool, numbers ...int64) *input_value_set.InputValueSet {
		var values []valueinterfaces.Value
		for _, n := range numbers {
			values = append(values, must(testbedvalues.NewInteger(typ, n)))
		}
		return must(input_value_set.NewInputValueSet(typ, must(finite.NewEquatableValueSet(testbedvalues.ValueFactory{}, typ, values)), includeNull))
	}
	tr, nr, empty := region(false, 1), region(true, 2), region(false)
	source := boolLiteral(foundation.MayNull, true)
	summary := must(facts.NewPredicateSummaryFromInputSets(ref, tr, nr, source))
	if summary.TrueInputs() != tr || summary.NullInputs() != nr || summary.Operand() != ref || summary.Source() != source || summary.Type() != source.Type() {
		t.Fatal("generalized construction lost immutable source/region associations")
	}
	if must(nr.NonNullValues().IsEmpty()) || summary.NullTruth() != foundation.Some(foundation.Null) {
		t.Fatal("NULL outcomes on non-null and NULL inputs lost")
	}
	for _, pair := range [][2]*input_value_set.InputValueSet{{tr, tr}, {region(true), region(true)}, {tr, nr}} {
		resultSource := source
		if pair[0] == tr && pair[1] == nr {
			resultSource = boolLiteral(foundation.NonNull, true)
		}
		if got, err := facts.NewPredicateSummaryFromInputSets(ref, pair[0], pair[1], resultSource); got != nil || !errors.Is(err, value_set.ErrInvalidInput) {
			t.Fatal("overlap or NULL under Bool! admitted", err)
		}
	}
	for _, n := range []foundation.Nullability{foundation.NonNull, foundation.MayNull} {
		resultSource := boolLiteral(n, false)
		got := must(facts.NewPredicateSummaryFromInputSets(ref, tr, empty, resultSource))
		if got.Type() != resultSource.Type() || !must(got.NullInputs().IsEmpty()) {
			t.Fatal("empty N changed conservative result nullability")
		}
	}
	nonNull := must(input_value_set.NewInputValueSet(must(typ.WithNullability(foundation.NonNull)), tr.NonNullValues(), false))
	for _, pair := range [][2]*input_value_set.InputValueSet{{nonNull, empty}, {tr, nonNull}} {
		if got, err := facts.NewPredicateSummaryFromInputSets(ref, pair[0], pair[1], source); got != nil || !errors.Is(err, value_set.ErrIncompatibleTypes) {
			t.Fatal("full universe mismatch admitted", err)
		}
	}
	if got, err := facts.NewPredicateSummaryFromInputSets(ref, tr, nr, ref); got != nil || !errors.Is(err, value_set.ErrInvalidInput) {
		t.Fatal("non-Boolean source admitted", err)
	}
	for _, bad := range []*input_value_set.InputValueSet{nil, {}} {
		expectAssertion(t, func() { _, _ = facts.NewPredicateSummaryFromInputSets(ref, bad, nr, source) })
		expectAssertion(t, func() { _, _ = facts.NewPredicateSummaryFromInputSets(ref, tr, bad, source) })
	}
}

// summarySetFault isolates exact-query failures from constructor Type checks.
type summarySetFault struct {
	value_set.ValueSet
	disjointError, emptyError error
}

func (s summarySetFault) IsDisjointFrom(value_set.ValueSet) (bool, error) {
	return true, s.disjointError
}

func (s summarySetFault) IsEmpty() (bool, error) { return true, s.emptyError }

func TestGeneralizedSummarySetFailures(t *testing.T) {
	typ := must(types.NewIntType(types.Int64, foundation.NonNull))
	ref := reference(typ, "t", "x")
	empty := must(finite.NewEquatableValueSet(testbedvalues.ValueFactory{}, typ, nil))
	for _, cause := range []error{value_set.ErrUnsupported, errors.New("outcome query failed")} {
		for _, disjoint := range []bool{false, true} {
			left, right := summarySetFault{ValueSet: empty}, summarySetFault{ValueSet: empty}
			if disjoint {
				left.disjointError = cause
			} else {
				right.emptyError = cause
			}
			tr := must(input_value_set.NewInputValueSet(typ, left, false))
			nr := must(input_value_set.NewInputValueSet(typ, right, false))
			if got, err := facts.NewPredicateSummaryFromInputSets(ref, tr, nr, boolLiteral(foundation.NonNull, false)); got != nil || !errors.Is(err, cause) {
				t.Fatal("outcome validation suppressed failure or returned partial summary", err)
			}
		}
	}
}

package facts_test

import (
	"errors"
	"testing"

	"github.com/lie-yan/predicate-optimization/analysis/facts"
	"github.com/lie-yan/predicate-optimization/analysis/value_set"
	finite "github.com/lie-yan/predicate-optimization/analysis/value_set/equatable_value_set"
	"github.com/lie-yan/predicate-optimization/foundation"
	testbedvalues "github.com/lie-yan/predicate-optimization/testbed/values"
	"github.com/lie-yan/predicate-optimization/types"
	valueinterfaces "github.com/lie-yan/predicate-optimization/values/interfaces"
)

func TestLegacySummaryOutcomeStorage(t *testing.T) {
	for _, nullability := range []foundation.Nullability{foundation.NonNull, foundation.MayNull} {
		typ := must(types.NewIntType(types.Int64, nullability))
		operand := reference(typ, "t", "x")
		one := must(testbedvalues.NewInteger(typ, 1))
		included := must(finite.NewEquatableValueSet(testbedvalues.ValueFactory{}, typ, []valueinterfaces.Value{one}))
		excluded := must(finite.NewExcludedEquatableValueSet(testbedvalues.ValueFactory{}, typ, []valueinterfaces.Value{one}))
		sets := []value_set.ValueSet{included, excluded, must(included.ToSortedRangeSet()), must(excluded.ToSortedRangeSet())}
		for index, set := range sets {
			for _, truth := range []foundation.TruthValue{foundation.False, foundation.True, foundation.Null} {
				nullTruth := foundation.Optional[foundation.TruthValue]{}
				if nullability == foundation.MayNull {
					nullTruth = foundation.Some(truth)
				}
				// Preserve conservative Bool? even when the NULL outcome set is empty.
				source := boolLiteral(foundation.MayNull, true)
				summary := must(facts.NewPredicateSummary(operand, set, nullTruth, source))
				tr, nr := summary.TrueOutcomeSet(), summary.NullOutcomeSet()
				if tr != summary.TrueOutcomeSet() || nr != summary.NullOutcomeSet() || tr.NonNullValues() != set || summary.TrueSet() != set {
					t.Fatal("outcome storage or legacy view lost immutable sharing")
				}
				if tr.Type() != typ || nr.Type() != typ || summary.Operand() != operand || summary.Source() != source || summary.Type() != source.Type() {
					t.Fatal("operand universe or source/result Type association changed")
				}
				if summary.NullTruth() != nullTruth || tr.IncludesNull() != (nullability == foundation.MayNull && truth == foundation.True) || nr.IncludesNull() != (nullability == foundation.MayNull && truth == foundation.Null) {
					t.Fatal("NULL-input truth did not round-trip through outcome membership")
				}
				if !must(nr.NonNullValues().IsEmpty()) || !must(tr.IsDisjointFrom(nr)) {
					t.Fatal("non-null NULL outcomes or overlapping regions admitted")
				}
				if must(nr.IsEmpty()) != (nullability == foundation.NonNull || truth != foundation.Null) {
					t.Fatal("empty and null-only regions confused")
				}
				for _, n := range []int64{0, 1, 2} {
					v := must(testbedvalues.NewInteger(typ, n))
					if must(tr.NonNullValues().Contains(v)) != ((n == 1) != (index%2 == 1)) {
						t.Fatal("non-null membership disagrees with native oracle")
					}
				}
			}
		}
	}
}

type differenceFailure struct {
	value_set.ValueSet
	cause error
}

func (s differenceFailure) Difference(value_set.ValueSet) (value_set.ValueSet, error) {
	return nil, s.cause
}

func TestLegacySummaryPropagatesOutcomeConstructionFailure(t *testing.T) {
	typ := must(types.NewIntType(types.Int64, foundation.NonNull))
	empty := must(finite.NewEquatableValueSet(testbedvalues.ValueFactory{}, typ, nil))
	for _, cause := range []error{value_set.ErrUnsupported, errors.New("empty-set construction failed")} {
		summary, err := facts.NewPredicateSummary(reference(typ, "t", "x"), differenceFailure{empty, cause}, foundation.Optional[foundation.TruthValue]{}, boolLiteral(foundation.NonNull, false))
		if summary != nil || !errors.Is(err, cause) {
			t.Fatal("constructor returned partial summary or suppressed set failure", err)
		}
	}
}

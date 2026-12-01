package facts_test

import (
	"testing"

	"github.com/lie-yan/predicate-optimization/analysis/facts"
	"github.com/lie-yan/predicate-optimization/analysis/input_value_set"
	"github.com/lie-yan/predicate-optimization/analysis/value_set"
	finite "github.com/lie-yan/predicate-optimization/analysis/value_set/equatable_value_set"
	sets "github.com/lie-yan/predicate-optimization/analysis/value_set/sorted_range_set"
	"github.com/lie-yan/predicate-optimization/expressions"
	"github.com/lie-yan/predicate-optimization/foundation"
	testbedvalues "github.com/lie-yan/predicate-optimization/testbed/values"
	"github.com/lie-yan/predicate-optimization/types"
	valueinterfaces "github.com/lie-yan/predicate-optimization/values/interfaces"
)

func boolLiteral(n foundation.Nullability, value bool) expressions.Expression {
	typ := must(types.NewBoolType(n))
	return must(expressions.NewLiteralExpression(must(testbedvalues.NewBool(typ, value))))
}

func TestPredicateSummarySharesInputsAndPreservesType(t *testing.T) {
	limit := uint64(8)
	for _, typ := range []types.Type{
		must(types.NewBoolType(foundation.NonNull)),
		must(types.NewIntType(types.Int8, foundation.NonNull)),
		must(types.NewIntType(types.Int64, foundation.NonNull)),
		must(types.NewFloatType(types.Float32, foundation.NonNull)),
		must(types.NewFloatType(types.Float64, foundation.NonNull)),
		must(types.NewVarCharType(&limit, foundation.NonNull)),
	} {
		t.Run(typ.String(), func(t *testing.T) {
			operand := reference(typ, "t", "x")
			set := must(finite.NewEquatableValueSet(testbedvalues.ValueFactory{}, typ, nil))
			// A conservatively nullable result Type is retained even though this
			// summary describes a false result on every admitted non-null input.
			source := boolLiteral(foundation.MayNull, false)
			trueInputs := must(input_value_set.NewInputValueSet(operand.Type(), set, false))
			nullInputs := must(input_value_set.NewInputValueSet(operand.Type(), must(set.Difference(set)), false))
			summary := must(facts.NewPredicateSummary(operand, trueInputs, nullInputs, source))
			if summary.Operand() != operand || summary.TrueSet().NonNullValues() != set || summary.Source() != source || summary.Type() != source.Type() {
				t.Fatal("immutable payload or original result Type lost")
			}
			if _, present := summary.NullTruth().Get(); present {
				t.Fatal("non-nullable operand acquired a null-input case")
			}
		})
	}
	// Summary depends on ValueSet, not on finite storage alone.
	typ := must(types.NewIntType(types.Int64, foundation.NonNull))
	ranges := must(sets.NewSortedRangeSet(testbedvalues.ValueFactory{}, typ, nil, false))
	trueInputs := must(input_value_set.NewInputValueSet(typ, ranges, false))
	nullInputs := must(input_value_set.NewInputValueSet(typ, must(ranges.Difference(ranges)), false))
	summary := must(facts.NewPredicateSummary(reference(typ, "t", "x"), trueInputs, nullInputs, boolLiteral(foundation.NonNull, false)))
	if summary.TrueSet().NonNullValues() != ranges {
		t.Fatal("range representation was replaced")
	}
}

func TestPredicateSummaryNullOutcomes(t *testing.T) {
	typ := must(types.NewBoolType(foundation.MayNull))
	ref := reference(typ, "t", "x")
	operand := ref
	empty := must(finite.NewEquatableValueSet(testbedvalues.ValueFactory{}, typ, nil))
	universal := must(empty.Complement())
	yes := must(finite.NewEquatableValueSet(testbedvalues.ValueFactory{}, typ, []valueinterfaces.Value{must(testbedvalues.NewBool(typ, true))}))
	for _, tc := range []struct {
		truth  foundation.TruthValue
		set    value_set.ValueSet
		source expressions.Expression
	}{
		{foundation.False, empty, boolLiteral(foundation.NonNull, false)},
		{foundation.True, universal, boolLiteral(foundation.NonNull, true)},
		{foundation.Null, yes, ref},
	} {
		trueInputs := must(input_value_set.NewInputValueSet(operand.Type(), tc.set, tc.truth == foundation.True))
		nullInputs := must(input_value_set.NewInputValueSet(operand.Type(), must(tc.set.Difference(tc.set)), tc.truth == foundation.Null))
		summary := must(facts.NewPredicateSummary(operand, trueInputs, nullInputs, tc.source))
		got, present := summary.NullTruth().Get()
		if !present || got != tc.truth || summary.Type() != tc.source.Type() {
			t.Fatal("null outcome or original result Type lost")
		}
	}
}

func TestPredicateSummaryPreconditions(t *testing.T) {
	for _, bad := range []*facts.PredicateSummary{nil, {}} {
		expectAssertion(t, func() { bad.Operand() })
		expectAssertion(t, func() { bad.TrueSet() })
		expectAssertion(t, func() { bad.NullSet() })
		expectAssertion(t, func() { bad.NullTruth() })
		expectAssertion(t, func() { bad.Type() })
		expectAssertion(t, func() { bad.Source() })
	}
}

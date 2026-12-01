package scoped_reasoning_test

import (
	"testing"

	"github.com/lie-yan/predicate-optimization/analysis/fact_extraction"
	"github.com/lie-yan/predicate-optimization/analysis/facts"
	"github.com/lie-yan/predicate-optimization/analysis/input_value_set"
	"github.com/lie-yan/predicate-optimization/analysis/reconstruction"
	"github.com/lie-yan/predicate-optimization/analysis/scoped_reasoning"
	finite "github.com/lie-yan/predicate-optimization/analysis/value_set/equatable_value_set"
	"github.com/lie-yan/predicate-optimization/expressions"
	"github.com/lie-yan/predicate-optimization/foundation"
	testfunctions "github.com/lie-yan/predicate-optimization/testbed/functions"
	testbedvalues "github.com/lie-yan/predicate-optimization/testbed/values"
	"github.com/lie-yan/predicate-optimization/types"
	valueinterfaces "github.com/lie-yan/predicate-optimization/values/interfaces"
)

// Construct exact summaries for executable NULL-literal expressions that remain
// unsupported by extraction. Query truth is checked against independent execution.
func TestGeneralizedInputSetsAcrossQueriesAndReconstruction(t *testing.T) {
	context := must(testfunctions.NewStandardContext())
	extractor := fact_extraction.NewScalarExtractor(testbedvalues.ValueFactory{}, context)
	reconstructor := reconstruction.NewScalarReconstructor(testbedvalues.ValueFactory{}, context)
	for _, nullable := range []foundation.Nullability{foundation.NonNull, foundation.MayNull} {
		typ := must(types.NewIntType(types.Int64, nullable))
		ref := reference(typ)
		one := must(testbedvalues.NewInteger(must(types.NewIntType(types.Int64, foundation.NonNull)), 1))
		eq := comparison(context, foundation.Equal, ref, literal(one))
		nullLiteral := literal(must(testbedvalues.NewNull(must(types.NewBoolType(foundation.MayNull)))))
		empty := must(finite.NewEquatableValueSet(testbedvalues.ValueFactory{}, typ, nil))
		oneSet := must(finite.NewEquatableValueSet(testbedvalues.ValueFactory{}, typ, []valueinterfaces.Value{one}))
		others := must(oneSet.Complement())
		emptyOutcome := must(input_value_set.NewInputValueSet(typ, empty, false))
		oneOutcome := must(input_value_set.NewInputValueSet(typ, oneSet, false))
		nullAtOne := must(input_value_set.NewInputValueSet(typ, oneSet, nullable == foundation.MayNull))
		nullAtOthers := must(input_value_set.NewInputValueSet(typ, others, nullable == foundation.MayNull))
		for _, tc := range []struct {
			source expressions.Expression
			tr, nr *input_value_set.InputValueSet
		}{
			{logical(foundation.Or, eq, nullLiteral), oneOutcome, nullAtOthers},
			{logical(foundation.And, eq, nullLiteral), emptyOutcome, nullAtOne},
		} {
			for _, negate := range []bool{false, true} {
				source, tr := tc.source, tc.tr
				if negate {
					source = logical(foundation.Not, source)
					tr = must(must(tr.Union(tc.nr)).Complement())
				}
				before := expressions.PrettyPrint(source)
				summary := must(facts.NewPredicateSummary(ref, tr, tc.nr, source))
				if must(extractor.Extract(source)).Status() != fact_extraction.Unsupported {
					t.Fatal("generalized storage widened extraction admission")
				}
				if candidate, err := reconstructor.Reconstruct(summary); err != nil {
					t.Fatal(err)
				} else if _, present := candidate.Get(); present {
					t.Fatal("legacy reconstruction discarded non-null NULL outcomes")
				}
				scope := scoped_reasoning.NewScope()
				premise := must(scope.RegisterPremise(source))
				for mask := 0; mask < 8; mask++ {
					if nullable == foundation.NonNull && mask&4 != 0 {
						continue
					}
					var inputs []valueinterfaces.Value
					for i, n := range []int64{1, 2} {
						if mask&(1<<i) != 0 {
							inputs = append(inputs, must(testbedvalues.NewInteger(typ, n)))
						}
					}
					values := must(finite.NewEquatableValueSet(testbedvalues.ValueFactory{}, typ, inputs))
					if mask&4 != 0 {
						inputs = append(inputs, must(testbedvalues.NewNull(typ)))
					}
					// Retain a sound inherited False label distinct from the analyzed predicate.
					dependency := must(scope.RegisterPremise(literal(must(testbedvalues.NewBool(must(types.NewBoolType(foundation.NonNull)), false)))))
					assumption := must(scoped_reasoning.NewOutcomeAssumption(dependency, foundation.False))
					domain := must(scoped_reasoning.NewInputDomainWithAssumptions(scope, ref, must(input_value_set.NewInputValueSet(ref.Type(), values, mask&4 != 0)), []*scoped_reasoning.OutcomeAssumption{assumption}))
					checkQueries(t, context, summary, domain, premise, inputs)
					checkOutcomeRestrictions(t, context, summary, domain, premise, inputs)
				}
				if expressions.PrettyPrint(source) != before {
					t.Fatal("analysis mutated generalized source")
				}
			}
		}
	}
}

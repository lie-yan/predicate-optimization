package scoped_reasoning_test

import (
	"errors"
	"testing"

	"github.com/lie-yan/predicate-optimization/analysis/facts"
	"github.com/lie-yan/predicate-optimization/analysis/input_value_set"
	"github.com/lie-yan/predicate-optimization/analysis/scoped_reasoning"
	"github.com/lie-yan/predicate-optimization/analysis/value_set"
	finite "github.com/lie-yan/predicate-optimization/analysis/value_set/equatable_value_set"
	"github.com/lie-yan/predicate-optimization/foundation"
	testfunctions "github.com/lie-yan/predicate-optimization/testbed/functions"
	testbedvalues "github.com/lie-yan/predicate-optimization/testbed/values"
	"github.com/lie-yan/predicate-optimization/types"
)

func TestNonFalseQueryErrorsAndEmptyDomain(t *testing.T) {
	context := must(testfunctions.NewStandardContext())
	typ := must(types.NewIntType(types.Int64, foundation.NonNull))
	ref := reference(typ)
	original := summaryOf(context, comparison(context, foundation.Equal, ref, literal(must(testbedvalues.NewInteger(typ, 1)))))
	empty := must(finite.NewEquatableValueSet(testbedvalues.ValueFactory{}, typ, nil))
	for _, cause := range []error{value_set.ErrUnsupported, errors.New("non-False set failure")} {
		trueValues := &derivationFailure{ValueSet: original.TrueSet().NonNullValues()}
		summary := must(facts.NewPredicateSummary(ref, must(input_value_set.NewInputValueSet(typ, trueValues, false)), original.NullSet(), original.Source()))
		for _, operation := range []string{"empty", "union", "subset"} {
			t.Run(operation+"/"+cause.Error(), func(t *testing.T) {
				values := &failingSet{ValueSet: original.TrueSet().NonNullValues()}
				trueValues.unionError = nil
				switch operation {
				case "empty":
					values.emptyError = cause
				case "union":
					trueValues.unionError = cause
				case "subset":
					values.subsetError = cause
				}
				domain := must(scoped_reasoning.NewInputDomain(scoped_reasoning.NewScope(), ref, must(input_value_set.NewInputValueSet(typ, values, false)), nil))
				proof, err := scoped_reasoning.ProveNonFalse(summary, domain)
				if _, present := proof.Get(); present || !errors.Is(err, cause) {
					t.Fatalf("set failure lost or partial proof published: %v", err)
				}
			})
		}
		// An empty domain is unreachable without deriving any outcome region.
		trueValues.unionError = cause
		domain := must(scoped_reasoning.NewInputDomain(scoped_reasoning.NewScope(), ref, must(input_value_set.NewInputValueSet(typ, empty, false)), nil))
		proof, present := must(scoped_reasoning.ProveNonFalse(summary, domain)).Get()
		if !present || proof.Kind() != scoped_reasoning.Unreachable {
			t.Fatal("empty input did not prove unreachability")
		}
	}
}

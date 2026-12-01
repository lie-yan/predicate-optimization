package reconstruction_test

import (
	"errors"
	"testing"

	"github.com/lie-yan/predicate-optimization/analysis/facts"
	"github.com/lie-yan/predicate-optimization/analysis/input_value_set"
	"github.com/lie-yan/predicate-optimization/analysis/reconstruction"
	"github.com/lie-yan/predicate-optimization/analysis/value_set"
	finite "github.com/lie-yan/predicate-optimization/analysis/value_set/equatable_value_set"
	"github.com/lie-yan/predicate-optimization/foundation"
	testfunctions "github.com/lie-yan/predicate-optimization/testbed/functions"
	testbedvalues "github.com/lie-yan/predicate-optimization/testbed/values"
	"github.com/lie-yan/predicate-optimization/types"
)

// emptyRegionFault represents an empty region with a failing emptiness query.
type emptyRegionFault struct {
	value_set.ValueSet
	cause error
}

func (s emptyRegionFault) IsDisjointFrom(value_set.ValueSet) (bool, error) { return true, nil }
func (s emptyRegionFault) IsEmpty() (bool, error)                          { return false, s.cause }

func TestReconstructionPropagatesNullRegionQueryFailure(t *testing.T) {
	typ := must(types.NewIntType(types.Int64, foundation.NonNull))
	empty := must(finite.NewEquatableValueSet(testbedvalues.ValueFactory{}, typ, nil))
	source := literal(must(testbedvalues.NewBool(must(types.NewBoolType(foundation.MayNull)), false)))
	context := must(testfunctions.NewStandardContext())
	reconstructor := reconstruction.NewScalarReconstructor(testbedvalues.ValueFactory{}, context)
	for _, cause := range []error{value_set.ErrUnsupported, errors.New("NULL-region query failed")} {
		region := must(input_value_set.NewInputValueSet(typ, emptyRegionFault{empty, cause}, false))
		// Bool? avoids a constructor emptiness check; disjointness of empty sets is known.
		summary := must(facts.NewPredicateSummaryFromInputSets(reference(typ), region, region, source))
		result, err := reconstructor.Reconstruct(summary)
		if _, present := result.Get(); present || !errors.Is(err, cause) {
			t.Fatal("reconstruction hid NULL-region failure or returned a candidate", err)
		}
	}
}

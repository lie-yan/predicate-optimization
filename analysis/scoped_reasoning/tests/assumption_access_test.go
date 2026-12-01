package scoped_reasoning_test

import (
	"testing"

	"github.com/lie-yan/predicate-optimization/analysis/scoped_reasoning"
	"github.com/lie-yan/predicate-optimization/foundation"
	testfunctions "github.com/lie-yan/predicate-optimization/testbed/functions"
	testbedvalues "github.com/lie-yan/predicate-optimization/testbed/values"
	"github.com/lie-yan/predicate-optimization/types"
)

// Domain and conclusion accessors preserve order without exposing slice storage.
func TestAssumptionAccessOwnershipAcrossBranches(t *testing.T) {
	context := must(testfunctions.NewStandardContext())
	typ := must(types.NewIntType(types.Int64, foundation.MayNull))
	ref := reference(typ)
	one := literal(must(testbedvalues.NewInteger(must(types.NewIntType(types.Int64, foundation.NonNull)), 1)))
	summary := summaryOf(context, comparison(context, foundation.Equal, ref, one))
	scope := scoped_reasoning.NewScope()
	first := must(scoped_reasoning.NewOutcomeAssumption(must(scope.RegisterPremise(summary.Source())), foundation.True))
	second := must(scoped_reasoning.NewOutcomeAssumption(must(scope.RegisterPremise(summary.Source())), foundation.True))
	// Deduplication leaves spare capacity; deriving siblings must not reuse it.
	dependencies := []*scoped_reasoning.OutcomeAssumption{first, second, first}
	input := must(scoped_reasoning.NewInputDomainWithAssumptions(scope, ref, summary.TrueSet(), dependencies))
	dependencies[0] = nil
	uniform, present := must(scoped_reasoning.ProveUniformTruth(summary, input)).Get()
	if !present {
		t.Fatal("missing uniform proof")
	}
	nonFalse, present := must(scoped_reasoning.ProveNonFalse(summary, input)).Get()
	if !present {
		t.Fatal("missing non-False proof")
	}
	premise := must(scope.RegisterPremise(summary.Source()))
	trueBranch := must(scoped_reasoning.RestrictToOutcome(summary, input, premise, foundation.True))
	nullBranch := must(scoped_reasoning.RestrictToOutcome(summary, input, premise, foundation.Null))
	restricted, present := trueBranch.RestrictedDomain().Get()
	if !present || nullBranch.Kind() != scoped_reasoning.Unreachable {
		t.Fatal("unexpected branch reachability")
	}
	type assumptions interface {
		AssumptionCount() int
		AssumptionAt(int) *scoped_reasoning.OutcomeAssumption
		Assumptions() []*scoped_reasoning.OutcomeAssumption
	}
	for _, tc := range []struct {
		name  string
		owner assumptions
		want  []*scoped_reasoning.OutcomeAssumption
	}{
		{"input", input, []*scoped_reasoning.OutcomeAssumption{first, second}},
		{"uniform", uniform, []*scoped_reasoning.OutcomeAssumption{first, second}},
		{"non-False", nonFalse, []*scoped_reasoning.OutcomeAssumption{first, second}},
		{"restricted domain", restricted, []*scoped_reasoning.OutcomeAssumption{first, second, must(scoped_reasoning.NewOutcomeAssumption(premise, foundation.True))}},
		{"True branch", trueBranch, []*scoped_reasoning.OutcomeAssumption{first, second, must(scoped_reasoning.NewOutcomeAssumption(premise, foundation.True))}},
		{"NULL branch", nullBranch, []*scoped_reasoning.OutcomeAssumption{first, second, must(scoped_reasoning.NewOutcomeAssumption(premise, foundation.Null))}},
		{"independent", must(scoped_reasoning.NewInputDomain(scope, ref, summary.TrueSet(), nil)), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			copied := tc.owner.Assumptions()
			if tc.owner.AssumptionCount() != len(tc.want) || len(copied) != len(tc.want) {
				t.Fatal("dependency count changed")
			}
			for i, want := range tc.want {
				got := tc.owner.AssumptionAt(i)
				if !got.EqualsTo(want) || got != copied[i] {
					t.Fatal("dependency identity, order or outcome changed")
				}
				copied[i] = nil
				if tc.owner.AssumptionAt(i) != got || tc.owner.Assumptions()[i] != got {
					t.Fatal("copy exposed internal dependency storage")
				}
			}
			expectAssertion(t, func() { tc.owner.AssumptionAt(-1) })
			expectAssertion(t, func() { tc.owner.AssumptionAt(tc.owner.AssumptionCount()) })
		})
	}
}

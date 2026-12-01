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
	testvalues "github.com/lie-yan/predicate-optimization/testbed/values"
	"github.com/lie-yan/predicate-optimization/types"
	valueinterfaces "github.com/lie-yan/predicate-optimization/values/interfaces"
)

func TestProveTrueOutcomesAndDependencies(t *testing.T) {
	context := must(testfunctions.NewStandardContext())
	typ := must(types.NewIntType(types.Int64, foundation.MayNull))
	ref := reference(typ)
	one := literal(must(testvalues.NewInteger(must(types.NewIntType(types.Int64, foundation.NonNull)), 1)))
	summary := summaryOf(context, comparison(context, foundation.Equal, ref, one))
	tautology := summaryOf(context, logical(foundation.Or, summary.Source(), literal(must(testvalues.NewBool(must(types.NewBoolType(foundation.NonNull)), true)))))
	scope := scoped_reasoning.NewScope()
	dependency := must(scoped_reasoning.NewOutcomeAssumption(must(scope.RegisterPremise(tautology.Source())), foundation.True))
	for _, predicate := range []*facts.PredicateSummary{summary, tautology} {
		for mask := 0; mask < 8; mask++ {
			var entries []valueinterfaces.Value
			for i := 0; i < 2; i++ {
				if mask&(1<<i) != 0 {
					entries = append(entries, must(testvalues.NewInteger(typ, int64(i+1))))
				}
			}
			values := must(finite.NewEquatableValueSet(testvalues.ValueFactory{}, typ, entries))
			region := must(input_value_set.NewInputValueSet(typ, values, mask&4 != 0))
			input := must(scoped_reasoning.NewInputDomainWithAssumptions(scope, ref, region, []*scoped_reasoning.OutcomeAssumption{dependency}))
			proof, present := must(scoped_reasoning.ProveTrue(predicate, input)).Get()
			want := mask == 0 || mask == 1 || predicate == tautology
			if present != want {
				t.Fatalf("mask %d: unexpected proof presence %t", mask, present)
			}
			if !present {
				continue
			}
			if proof.InputDomain() != input || proof.Summary() != predicate || proof.Scope() != scope || proof.AssumptionCount() != 1 || proof.AssumptionAt(0) != dependency {
				t.Fatal("proof lost its input association or dependency")
			}
			truth, known := proof.Truth().Get()
			if mask == 0 {
				if proof.Kind() != scoped_reasoning.Unreachable || known {
					t.Fatal("empty inputs produced a truth proof")
				}
			} else if proof.Kind() != scoped_reasoning.KnownTruth || !known || truth != foundation.True {
				t.Fatal("nonempty proof must establish True")
			}
			proof.Assumptions()[0] = nil
			if proof.AssumptionAt(0) != dependency || input.AssumptionAt(0) != dependency {
				t.Fatal("proof exposed shared dependency storage")
			}
		}
	}
}

func TestProveTrueQueriesOnlyRequiredRegions(t *testing.T) {
	context := must(testfunctions.NewStandardContext())
	typ := must(types.NewIntType(types.Int64, foundation.NonNull))
	ref := reference(typ)
	original := summaryOf(context, comparison(context, foundation.Equal, ref, literal(must(testvalues.NewInteger(typ, 1)))))
	for _, cause := range []error{value_set.ErrUnsupported, errors.New("True query set failure")} {
		trueValues := &derivationFailure{ValueSet: original.TrueSet().NonNullValues(), unionError: cause, complementError: cause}
		summary := must(facts.NewPredicateSummary(ref, must(input_value_set.NewInputValueSet(typ, trueValues, false)), original.NullSet(), original.Source()))
		for _, tc := range []struct {
			name      string
			values    *failingSet
			wantError bool
			wantCalls int
		}{
			{"empty failure", &failingSet{ValueSet: original.TrueSet().NonNullValues(), emptyError: cause}, true, 0},
			{"subset failure", &failingSet{ValueSet: original.TrueSet().NonNullValues(), subsetError: cause}, true, 1},
			{"empty skips subset", &failingSet{ValueSet: must(finite.NewEquatableValueSet(testvalues.ValueFactory{}, typ, nil)), subsetError: cause}, false, 0},
			{"False declines without derivation", &failingSet{ValueSet: must(finite.NewEquatableValueSet(testvalues.ValueFactory{}, typ, []valueinterfaces.Value{must(testvalues.NewInteger(typ, 2))})), subsetError: cause, subsetFailureAt: 2}, false, 1},
		} {
			t.Run(tc.name+"/"+cause.Error(), func(t *testing.T) {
				input := must(scoped_reasoning.NewInputDomain(scoped_reasoning.NewScope(), ref, must(input_value_set.NewInputValueSet(typ, tc.values, false)), nil))
				result, err := scoped_reasoning.ProveTrue(summary, input)
				proof, present := result.Get()
				if tc.wantError {
					if !errors.Is(err, cause) || present {
						t.Fatal("set error lost or partial proof returned", err)
					}
				} else if err != nil || (tc.wantCalls == 0 && (!present || proof.Kind() != scoped_reasoning.Unreachable)) || (tc.wantCalls == 1 && present) {
					t.Fatal("unexpected result from limited query", err)
				}
				if tc.values.subsetCalls != tc.wantCalls {
					t.Fatal("queried an unnecessary outcome")
				}
			})
		}
	}
}

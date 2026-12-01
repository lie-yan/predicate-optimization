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
	functioninterfaces "github.com/lie-yan/predicate-optimization/functions/interfaces"
	"github.com/lie-yan/predicate-optimization/interpreter"
	testfunctions "github.com/lie-yan/predicate-optimization/testbed/functions"
	testbedvalues "github.com/lie-yan/predicate-optimization/testbed/values"
	"github.com/lie-yan/predicate-optimization/types"
	valueinterfaces "github.com/lie-yan/predicate-optimization/values/interfaces"
)

// Each branch is derived from the original domain and checked against execution.
func checkOutcomeRestrictions(t *testing.T, context functioninterfaces.FunctionContext, summary *facts.PredicateSummary, input *scoped_reasoning.InputDomain, premise *scoped_reasoning.Premise, inputs []valueinterfaces.Value) {
	t.Helper()
	evaluator := interpreter.NewExpressionInterpreterWithFunctionContext(testbedvalues.ValueFactory{}, context)
	before := input.Assumptions()
	for _, outcome := range []foundation.TruthValue{foundation.True, foundation.False, foundation.Null} {
		result := must(scoped_reasoning.RestrictToOutcome(summary, input, premise, outcome))
		deps := result.Assumptions()
		if len(deps) != len(before)+1 || deps[len(before)].Premise() != premise || deps[len(before)].Outcome() != outcome {
			t.Fatal("restriction lost occurrence/outcome association")
		}
		for i, inherited := range before {
			if deps[i] != inherited {
				t.Fatal("inherited assumption changed")
			}
		}
		if result.InputDomain() != input || result.Summary() != summary || result.Scope() != input.Scope() {
			t.Fatal("restriction association changed")
		}
		domain, present := result.RestrictedDomain().Get()
		count := 0
		for _, v := range inputs {
			want := truthOf(must(evaluator.Evaluate(summary.Source(), scalarEnvironment{v}))) == outcome
			if want {
				count++
			}
			if present {
				actual := domain.InputSet().IncludesNull()
				if !v.IsNull() {
					actual = must(domain.InputSet().NonNullValues().Contains(v))
				}
				if actual != want {
					t.Fatal("outcome restriction disagrees with interpreter", outcome, v)
				}
			}
		}
		if (count > 0) != present {
			t.Fatal("wrong outcome reachability", outcome)
		}
		if !present {
			if result.Kind() != scoped_reasoning.Unreachable {
				t.Fatal("empty branch not unreachable")
			}
		} else {
			if result.Kind() != scoped_reasoning.RestrictedDomain || !must(domain.InputSet().IsSubsetOf(input.InputSet())) {
				t.Fatal("restriction expanded inputs")
			}
			proof, ok := must(scoped_reasoning.ProveUniformTruth(summary, domain)).Get()
			truth, known := proof.Truth().Get()
			if !ok || !known || truth != outcome || proof.InputDomain() != domain {
				t.Fatal("proof lost branch association")
			}
			for i, a := range domain.Assumptions() {
				if !a.EqualsTo(deps[i]) || !proof.Assumptions()[i].EqualsTo(a) {
					t.Fatal("proof lost branch label")
				}
			}
			// Requiring the same occurrence/outcome again is idempotent in dependencies.
			again := must(scoped_reasoning.RestrictToOutcome(summary, domain, premise, outcome))
			if len(again.Assumptions()) != len(deps) {
				t.Fatal("duplicate outcome assumption")
			}
		}
		deps[0] = nil
		if result.Assumptions()[0] == nil {
			t.Fatal("conclusion exposed owned dependencies")
		}
	}
	if len(input.Assumptions()) != len(before) {
		t.Fatal("alternative branches mutated original input")
	}
}

func TestOutcomeAssumptionIdentityOwnershipAndConflicts(t *testing.T) {
	scope := scoped_reasoning.NewScope()
	typ := must(types.NewBoolType(foundation.MayNull))
	ref := reference(typ)
	p := must(scope.RegisterPremise(ref))
	copyOfP := *p
	tr := must(scoped_reasoning.NewOutcomeAssumption(p, foundation.True))
	nr := must(scoped_reasoning.NewOutcomeAssumption(&copyOfP, foundation.Null))
	duplicate := must(scoped_reasoning.NewOutcomeAssumption(&copyOfP, foundation.True))
	other := must(scoped_reasoning.NewOutcomeAssumption(must(scope.RegisterPremise(ref)), foundation.True))
	if !tr.EqualsTo(duplicate) || tr.EqualsTo(nr) || tr.EqualsTo(other) || tr.Scope() != scope {
		t.Fatal("occurrence identity confused with outcome")
	}
	universe := must(input_value_set.NewInputValueSet(typ, must(finite.NewExcludedEquatableValueSet(testbedvalues.ValueFactory{}, typ, nil)), true))
	dependencies := []*scoped_reasoning.OutcomeAssumption{tr, duplicate, other}
	domain := must(scoped_reasoning.NewInputDomainWithAssumptions(scope, ref, universe, dependencies))
	dependencies[0] = nil
	got := domain.Assumptions()
	if len(got) != 2 || got[0] != tr || got[1] != other {
		t.Fatal("dependency order or deduplication changed")
	}
	got[0] = nil
	if domain.Assumptions()[0] != tr {
		t.Fatal("domain exposed owned dependencies")
	}
	foreign := must(scoped_reasoning.NewOutcomeAssumption(must(scoped_reasoning.NewScope().RegisterPremise(ref)), foundation.True))
	for _, deps := range [][]*scoped_reasoning.OutcomeAssumption{{tr, nr}, {foreign}} {
		if result, err := scoped_reasoning.NewInputDomainWithAssumptions(scope, ref, universe, deps); result != nil || !errors.Is(err, value_set.ErrInvalidInput) {
			t.Fatal("conflicting or foreign assumption admitted", err)
		}
	}
	if got, err := scoped_reasoning.NewOutcomeAssumption(p, foundation.TruthValue(255)); got != nil || !errors.Is(err, value_set.ErrInvalidInput) {
		t.Fatal("invalid outcome admitted", err)
	}
	expectAssertion(t, func() { _, _ = scoped_reasoning.NewOutcomeAssumption(nil, foundation.True) })
	expectAssertion(t, func() { _, _ = scoped_reasoning.NewOutcomeAssumption(&scoped_reasoning.Premise{}, foundation.True) })
	for _, bad := range []*scoped_reasoning.OutcomeAssumption{nil, {}} {
		expectAssertion(t, func() { bad.Premise() })
		expectAssertion(t, func() { bad.Outcome() })
		expectAssertion(t, func() { bad.Scope() })
		expectAssertion(t, func() { tr.EqualsTo(bad) })
		expectAssertion(t, func() {
			_, _ = scoped_reasoning.NewInputDomainWithAssumptions(scope, ref, universe, []*scoped_reasoning.OutcomeAssumption{bad})
		})
	}
}

func TestOutcomeRestrictionsPreserveInheritedLabels(t *testing.T) {
	context := must(testfunctions.NewStandardContext())
	for _, nullable := range []foundation.Nullability{foundation.NonNull, foundation.MayNull} {
		typ := must(types.NewIntType(types.Int64, nullable))
		ref := reference(typ)
		one := must(testbedvalues.NewInteger(typ, 1))
		two := must(testbedvalues.NewInteger(typ, 2))
		summary := summaryOf(context, comparison(context, foundation.Equal, ref, literal(must(testbedvalues.NewInteger(must(types.NewIntType(types.Int64, foundation.NonNull)), 1)))))
		scope := scoped_reasoning.NewScope()
		p := must(scope.RegisterPremise(summary.Source()))
		inherited := must(scoped_reasoning.NewOutcomeAssumption(must(scope.RegisterPremise(literal(must(testbedvalues.NewBool(must(types.NewBoolType(foundation.NonNull)), false))))), foundation.False))
		for mask := 0; mask < 8; mask++ {
			if nullable == foundation.NonNull && mask&4 != 0 {
				continue
			}
			var values []valueinterfaces.Value
			if mask&1 != 0 {
				values = append(values, one)
			}
			if mask&2 != 0 {
				values = append(values, two)
			}
			set := must(finite.NewEquatableValueSet(testbedvalues.ValueFactory{}, typ, values))
			if mask&4 != 0 {
				values = append(values, must(testbedvalues.NewNull(typ)))
			}
			region := must(input_value_set.NewInputValueSet(typ, set, mask&4 != 0))
			domain := must(scoped_reasoning.NewInputDomainWithAssumptions(scope, ref, region, []*scoped_reasoning.OutcomeAssumption{inherited}))
			checkOutcomeRestrictions(t, context, summary, domain, p, values)
			if _, err := scoped_reasoning.RestrictToOutcome(summary, domain, p, foundation.TruthValue(255)); !errors.Is(err, value_set.ErrInvalidInput) {
				t.Fatal("invalid restriction outcome", err)
			}
		}
	}
}

func TestOutcomeRestrictionErrorsAndConflictingBranches(t *testing.T) {
	context := must(testfunctions.NewStandardContext())
	typ := must(types.NewIntType(types.Int64, foundation.NonNull))
	ref := reference(typ)
	one := literal(must(testbedvalues.NewInteger(typ, 1)))
	summary := summaryOf(context, comparison(context, foundation.Equal, ref, one))
	scope := scoped_reasoning.NewScope()
	p := must(scope.RegisterPremise(summary.Source()))
	values := must(finite.NewExcludedEquatableValueSet(testbedvalues.ValueFactory{}, typ, nil))
	region := must(input_value_set.NewInputValueSet(typ, values, false))
	input := must(scoped_reasoning.NewInputDomain(scope, ref, region, nil))
	tr, _ := must(scoped_reasoning.RestrictToOutcome(summary, input, p, foundation.True)).RestrictedDomain().Get()
	for _, outcome := range []foundation.TruthValue{foundation.False, foundation.Null} {
		if _, err := scoped_reasoning.RestrictToOutcome(summary, tr, p, outcome); !errors.Is(err, value_set.ErrInvalidInput) {
			t.Fatal("alternative branches combined", err)
		}
	}
	foreign := must(scoped_reasoning.NewScope().RegisterPremise(summary.Source()))
	other := must(scope.RegisterPremise(logical(foundation.Not, summary.Source())))
	for _, outcome := range []foundation.TruthValue{foundation.True, foundation.False, foundation.Null} {
		for _, bad := range []*scoped_reasoning.Premise{foreign, other} {
			if _, err := scoped_reasoning.RestrictToOutcome(summary, input, bad, outcome); !errors.Is(err, value_set.ErrInvalidInput) {
				t.Fatal("invalid branch association", err)
			}
		}
		expectAssertion(t, func() { _, _ = scoped_reasoning.RestrictToOutcome(summary, input, nil, outcome) })
		for _, cause := range []error{value_set.ErrUnsupported, errors.New("restriction failure")} {
			for _, set := range []*failingSet{
				{ValueSet: values, intersectError: cause},
				{ValueSet: values, intersection: &failingSet{ValueSet: values, emptyError: cause}},
			} {
				failing := must(scoped_reasoning.NewInputDomain(scope, ref, must(input_value_set.NewInputValueSet(typ, set, false)), nil))
				if _, err := scoped_reasoning.RestrictToOutcome(summary, failing, p, outcome); !errors.Is(err, cause) {
					t.Fatal("restriction failure suppressed", outcome, err)
				}
			}
		}
	}
}

package fact_extraction

import (
	"errors"
	"testing"

	"github.com/lie-yan/predicate-optimization/analysis/facts"
	"github.com/lie-yan/predicate-optimization/analysis/input_value_set"
	"github.com/lie-yan/predicate-optimization/analysis/value_set"
	finite "github.com/lie-yan/predicate-optimization/analysis/value_set/equatable_value_set"
	"github.com/lie-yan/predicate-optimization/expressions"
	"github.com/lie-yan/predicate-optimization/foundation"
	ids "github.com/lie-yan/predicate-optimization/testbed/expressions"
	testbedvalues "github.com/lie-yan/predicate-optimization/testbed/values"
	"github.com/lie-yan/predicate-optimization/types"
	valueinterfaces "github.com/lie-yan/predicate-optimization/values/interfaces"
)

func requireInputSetResult[T any](t *testing.T, value T, err error) T {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	return value
}

// inputRegionsFixture independently assigns False/True/Null to false, true and NULL inputs.
func inputRegionsFixture(t *testing.T, typ *types.BoolType, code int) (predicateInputSets, []foundation.TruthValue) {
	t.Helper()
	count := 2
	if typ.Nullability() == foundation.MayNull {
		count = 3
	}
	truths := make([]foundation.TruthValue, count)
	for i := range truths {
		truths[i] = []foundation.TruthValue{foundation.False, foundation.True, foundation.Null}[code%3]
		code /= 3
	}
	makeSet := func(want foundation.TruthValue) *input_value_set.InputValueSet {
		var values []valueinterfaces.Value
		for i := 0; i < 2; i++ {
			if truths[i] == want {
				v, err := testbedvalues.NewBool(typ, i == 1)
				values = append(values, requireInputSetResult(t, v, err))
			}
		}
		finiteSet, err := finite.NewEquatableValueSet(testbedvalues.ValueFactory{}, typ, values)
		set := requireInputSetResult(t, finiteSet, err)
		result, err := input_value_set.NewInputValueSet(typ, set, count == 3 && truths[2] == want)
		return requireInputSetResult(t, result, err)
	}
	return predicateInputSets{makeSet(foundation.True), makeSet(foundation.Null)}, truths
}

func assertInputRegionTruths(t *testing.T, p predicateInputSets, typ *types.BoolType, want []foundation.TruthValue) {
	t.Helper()
	disjoint, err := p.trueSet.IsDisjointFrom(p.nullSet)
	if !requireInputSetResult(t, disjoint, err) {
		t.Fatal("composed outcomes overlap")
	}
	for i, truth := range want {
		for _, item := range []struct {
			set   *input_value_set.InputValueSet
			truth foundation.TruthValue
		}{{p.trueSet, foundation.True}, {p.nullSet, foundation.Null}} {
			contains := item.set.IncludesNull()
			if i < 2 {
				v, err := testbedvalues.NewBool(typ, i == 1)
				value := requireInputSetResult(t, v, err)
				member, err := item.set.NonNullValues().Contains(value)
				contains = requireInputSetResult(t, member, err)
			}
			if !item.set.Type().EqualsTo(typ) || contains != (truth == item.truth) {
				t.Fatalf("input %d: wrong region for truth %v", i, truth)
			}
		}
	}
}

func TestInputSetAlgebraExhaustiveTruthAssignments(t *testing.T) {
	for _, n := range []foundation.Nullability{foundation.NonNull, foundation.MayNull} {
		typ, err := types.NewBoolType(n)
		requireInputSetResult(t, typ, err)
		count := 9
		if n == foundation.MayNull {
			count = 27
		}
		for a := 0; a < count; a++ {
			p, pt := inputRegionsFixture(t, typ, a)
			negated, err := p.negate()
			negated = requireInputSetResult(t, negated, err)
			want := append([]foundation.TruthValue(nil), pt...)
			for i, truth := range want {
				switch truth {
				case foundation.True:
					want[i] = foundation.False
				case foundation.False:
					want[i] = foundation.True
				}
			}
			assertInputRegionTruths(t, negated, typ, want)
			for b := 0; b < count; b++ {
				q, qt := inputRegionsFixture(t, typ, b)
				for _, op := range []foundation.LogicalOperator{foundation.And, foundation.Or} {
					for i, left := range pt {
						right := qt[i]
						if op == foundation.And {
							want[i] = foundation.True
							if left == foundation.False || right == foundation.False {
								want[i] = foundation.False
							} else if left == foundation.Null || right == foundation.Null {
								want[i] = foundation.Null
							}
						} else {
							want[i] = foundation.False
							if left == foundation.True || right == foundation.True {
								want[i] = foundation.True
							} else if left == foundation.Null || right == foundation.Null {
								want[i] = foundation.Null
							}
						}
					}
					result, err := p.combine(op, q)
					assertInputRegionTruths(t, requireInputSetResult(t, result, err), typ, want)
					assertInputRegionTruths(t, p, typ, pt)
					assertInputRegionTruths(t, q, typ, qt)
				}
			}
		}
	}
}

func TestInputSetSummaryConstruction(t *testing.T) {
	typ, err := types.NewBoolType(foundation.MayNull)
	requireInputSetResult(t, typ, err)
	id, err := ids.NewColumnID("outcome", "x")
	column := requireInputSetResult(t, id, err)
	ref, err := expressions.NewReferenceExpression(column, typ, "x")
	requireInputSetResult(t, ref, err)
	// Code 2 assigns NULL to non-null false input; direct construction preserves it.
	p, _ := inputRegionsFixture(t, typ, 2)
	if summary, err := facts.NewPredicateSummaryFromInputSets(ref, p.trueSet, p.nullSet, ref); err != nil || summary.NullInputs() != p.nullSet {
		t.Fatal("generalized summary lost NULL outcomes", err)
	}
	// Code 13 assigns True to every input; using it for both regions overlaps.
	p, _ = inputRegionsFixture(t, typ, 13)
	if summary, err := facts.NewPredicateSummaryFromInputSets(ref, p.trueSet, p.trueSet, ref); summary != nil || !errors.Is(err, value_set.ErrInvalidInput) {
		t.Fatal("constructor admitted overlapping regions", err)
	}
	if _, err := p.combine(foundation.Not, p); !errors.Is(err, value_set.ErrInvalidInput) {
		t.Fatal("binary helper admitted NOT", err)
	}
}

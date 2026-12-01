package equatable_value_set_test

import (
	"math"
	"testing"

	"github.com/lie-yan/predicate-optimization/analysis/value_set"
	finite "github.com/lie-yan/predicate-optimization/analysis/value_set/equatable_value_set"
	"github.com/lie-yan/predicate-optimization/analysis/value_set/tests/internal/testutil"
	"github.com/lie-yan/predicate-optimization/foundation"
	testvalues "github.com/lie-yan/predicate-optimization/testbed/values"
	"github.com/lie-yan/predicate-optimization/types"
	valueinterfaces "github.com/lie-yan/predicate-optimization/values/interfaces"
	valuefixtures "github.com/lie-yan/predicate-optimization/values/interfaces/tests/testutil"
)

func TestEmptyOperationsPreserveMembershipAndOwnership(t *testing.T) {
	boolean := testutil.Must(types.NewBoolType(foundation.NonNull))
	integer := testutil.Must(types.NewIntType(types.Int64, foundation.NonNull))
	text := testutil.Must(types.NewVarCharType(nil, foundation.NonNull))
	floating := testutil.Must(types.NewFloatType(types.Float64, foundation.NonNull))
	for _, samples := range [][]valueinterfaces.Value{
		{testutil.Must(testvalues.NewBool(boolean, false)), testutil.Must(testvalues.NewBool(boolean, true))},
		{testutil.Must(testvalues.NewInteger(integer, 1)), testutil.Must(testvalues.NewInteger(integer, 2))},
		{testutil.Must(testvalues.NewVarChar(text, "a")), testutil.Must(testvalues.NewVarChar(text, "b"))},
		{testutil.Must(testvalues.NewFloat(floating, math.Copysign(0, -1))), testutil.Must(testvalues.NewFloat(floating, math.NaN())), testutil.Must(testvalues.NewFloat(floating, math.Inf(-1))), testutil.Must(testvalues.NewFloat(floating, math.Inf(1)))},
	} {
		t.Run(samples[0].Type().String(), func(t *testing.T) {
			factory := testvalues.ValueFactory{}
			input := append([]valueinterfaces.Value(nil), samples[:len(samples)-1]...)
			set := testutil.Must(finite.NewEquatableValueSet(factory, samples[0].Type(), input))
			snapshot := set.String()
			input[0] = nil
			if set.String() != snapshot {
				t.Fatal("constructor retained caller storage")
			}
			empty := testutil.Must(finite.NewEquatableValueSet(factory, set.Type(), nil))
			for _, excludedA := range []bool{false, true} {
				for _, excludedB := range []bool{false, true} {
					var a, b value_set.ValueSet = set, empty
					if excludedA {
						a = testutil.Must(a.Complement())
					}
					if excludedB {
						b = testutil.Must(b.Complement())
					}
					for _, pair := range [][2]value_set.ValueSet{{a, b}, {b, a}, {b, b}} {
						left, right := pair[0], pair[1]
						leftBefore, rightBefore := left.String(), right.String()
						for op, result := range []value_set.ValueSet{testutil.Must(left.Union(right)), testutil.Must(left.Intersect(right)), testutil.Must(left.Difference(right))} {
							for _, v := range samples {
								l, r := testutil.Must(left.Contains(v)), testutil.Must(right.Contains(v))
								want := []bool{l || r, l && r, l && !r}[op]
								if testutil.Must(result.Contains(v)) != want {
									t.Fatal("empty operation changed membership")
								}
							}
							before := result.String()
							entries := result.(value_set.FiniteValueSet).Values()
							if len(entries) > 0 {
								entries[0] = nil
							}
							// Later operations must not mutate shared entries, even with spare capacity.
							extra := testutil.Must(finite.NewEquatableValueSet(factory, set.Type(), samples[len(samples)-1:]))
							_ = testutil.Must(result.Union(extra))
							_ = testutil.Must(result.Intersect(extra))
							_ = testutil.Must(result.Difference(extra))
							if result.String() != before || left.String() != leftBefore || right.String() != rightBefore {
								t.Fatal("operation exposed or mutated shared entries")
							}
						}
					}
				}
			}
		})
	}
}

func TestEmptyOperationsRetainReceiverFactory(t *testing.T) {
	typ := testutil.Must(types.NewFloatType(types.Float64, foundation.NonNull))
	zero := testutil.Must(testvalues.NewFloat(typ, 0))
	negative := testutil.Must(testvalues.NewFloat(typ, math.Copysign(0, -1)))
	leftFactory := &valuefixtures.RecordingFactory{Delegate: testvalues.ValueFactory{}}
	rightFactory := &valuefixtures.RecordingFactory{Delegate: testvalues.ValueFactory{}}
	for _, leftEntries := range [][]valueinterfaces.Value{nil, {zero}} {
		for _, rightEntries := range [][]valueinterfaces.Value{nil, {zero}} {
			for _, excludedA := range []bool{false, true} {
				for _, excludedB := range []bool{false, true} {
					var a value_set.ValueSet = testutil.Must(finite.NewEquatableValueSet(leftFactory, typ, leftEntries))
					var b value_set.ValueSet = testutil.Must(finite.NewEquatableValueSet(rightFactory, typ, rightEntries))
					if excludedA {
						a = testutil.Must(a.Complement())
					}
					if excludedB {
						b = testutil.Must(b.Complement())
					}
					for _, result := range []value_set.ValueSet{testutil.Must(a.Union(b)), testutil.Must(a.Intersect(b)), testutil.Must(a.Difference(b))} {
						leftFactory.Requests, rightFactory.Requests = nil, nil
						testutil.Must(result.Contains(negative))
						if len(leftFactory.Requests) != 1 || len(rightFactory.Requests) != 0 {
							t.Fatal("empty operation lost receiver factory")
						}
					}
				}
			}
		}
	}
}

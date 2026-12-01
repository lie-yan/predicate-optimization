package scoped_contextual_rewriter_test

import (
	"math"
	"testing"

	"github.com/lie-yan/predicate-optimization/foundation"
	testbed "github.com/lie-yan/predicate-optimization/testbed/functions"
	testvalues "github.com/lie-yan/predicate-optimization/testbed/values"
	"github.com/lie-yan/predicate-optimization/types"
	valueinterfaces "github.com/lie-yan/predicate-optimization/values/interfaces"
)

func TestNullableScalarPhaseGate(t *testing.T) {
	for _, d := range scalarDomains() {
		t.Run(d.name, func(t *testing.T) {
			provider := &contextualProvider{FunctionContext: must(testbed.NewStandardContext())}
			x := reference("x", must(d.typ.WithNullability(foundation.MayNull)))
			cases := []scalarCase{{"membership", scalarMembership(x, d.low), scalarMembership(x, d.low, d.high), func(v valueinterfaces.Value) bool { return nativeEqual(v, d.low) }}}
			if _, boolean := d.typ.(*types.BoolType); !boolean {
				cases = append(cases, scalarCase{"range", scalarComparison(provider, foundation.LessThan, x, d.middle), scalarComparison(provider, foundation.LessThan, x, d.high), func(v valueinterfaces.Value) bool { return nativeLess(v, d.middle) }})
			}
			if floating, ok := d.typ.(*types.FloatType); ok {
				nan := must(testvalues.NewFloat(floating, math.NaN()))
				cases = append(cases,
					scalarCase{"signed zero", scalarMembership(x, d.middle), scalarMembership(x, d.middle, d.high), func(v valueinterfaces.Value) bool { return nativeEqual(v, d.middle) }},
					scalarCase{"NaN candidates", scalarMembership(x, nan, d.low), scalarMembership(x, nan, d.low, d.high), func(v valueinterfaces.Value) bool { return nativeEqual(v, d.low) }},
				)
			}
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					source := logical(foundation.And, tc.guard, tc.target)
					stages := rewriteScalarFixture(t, provider, source, tc.guard)
					if !stages[1].EqualsTo(logical(foundation.And, tc.guard, booleanLiteral(foundation.True, foundation.MayNull))) {
						t.Fatal("missing typed-True intermediate")
					}
					rows := []contextualRow{{{x, must(testvalues.NewNull(x.Type()))}}}
					truths := []foundation.TruthValue{foundation.Null}
					for _, v := range d.samples {
						rows = append(rows, contextualRow{{x, must(v.WithNullability(foundation.MayNull))}})
						truths = append(truths, truthOf(tc.expected(v)))
					}
					assertScalarRows(t, provider, stages, rows, truths)
					// Cleanup retires the old guard path; a later pass must establish a fresh one.
					later := logical(foundation.And, booleanLiteral(foundation.True, foundation.MayNull), stages[2], tc.target)
					laterStages := rewriteScalarFixture(t, provider, later, tc.guard)
					if !laterStages[1].EqualsTo(logical(foundation.And, booleanLiteral(foundation.True, foundation.MayNull), tc.guard, booleanLiteral(foundation.True, foundation.MayNull))) {
						t.Fatal("later pass reused the retired guard path")
					}
					assertScalarRows(t, provider, laterStages, rows, truths)
				})
			}
		})
	}
}

func TestNullableSharedOwnersAndPairedProviders(t *testing.T) {
	for _, d := range scalarDomains() {
		t.Run(d.name, func(t *testing.T) {
			membershipProvider := &contextualProvider{FunctionContext: must(testbed.NewStandardContext())}
			guardProvider := &contextualProvider{FunctionContext: must(testbed.NewStandardContext())}
			targetProvider := &contextualProvider{FunctionContext: must(testbed.NewStandardContext())}
			typ := must(d.typ.WithNullability(foundation.MayNull))
			x := reference("x", typ)
			alias := reference("x", typ)
			shared := scalarComparison(targetProvider, foundation.Equal, alias, d.low)
			low := scalarComparison(guardProvider, foundation.Equal, x, d.low)
			high := scalarComparison(guardProvider, foundation.Equal, x, d.high)
			contradiction := logical(foundation.And, high, shared)
			source := logical(foundation.Or, logical(foundation.And, low, shared), contradiction, shared)
			stages := rewriteScalarFixture(t, membershipProvider, source, nil)
			if !stages[1].EqualsTo(logical(foundation.Or, logical(foundation.And, low, booleanLiteral(foundation.True, foundation.MayNull)), contradiction, shared)) || stages[1].ChildAt(2) != shared {
				t.Fatal("nullable owner facts escaped their occurrence")
			}
			if guardProvider.evaluations != 0 || targetProvider.evaluations != 0 {
				t.Fatal("optimization evaluated paired providers")
			}
			rows := []contextualRow{{{x, must(testvalues.NewNull(typ))}}}
			truths := []foundation.TruthValue{foundation.Null}
			for _, v := range d.samples {
				rows = append(rows, contextualRow{{x, must(v.WithNullability(foundation.MayNull))}})
				truths = append(truths, truthOf(nativeEqual(v, d.low)))
			}
			assertScalarRows(t, membershipProvider, stages, rows, truths)
		})
	}
}

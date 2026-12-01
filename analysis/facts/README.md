# Predicate summaries

`PredicateSummary` stores exact True and NULL input regions in parallel through `OutcomeSet`. Both sets use the operand's full declared Type. The source predicate and its exact Boolean result Type are retained independently; a conservatively nullable result remains nullable even when its NULL region is empty.

`NewPredicateSummaryFromOutcomes(operand, trueSet, nullSet, source)` is the generalized constructor. It shares both exact outcome sets, checks matching full operand Types and disjointness, and requires an empty NULL region for a Bool! result. NULL results on non-null inputs are supported. Set-query failures return no partial summary; semantic exactness remains the producer's obligation.

The compatibility constructor still accepts the legacy representation:

```text
NewPredicateSummary(operand, nonNullTrueSet, nullTruth, source)

TrueOutcomeSet = (nonNullTrueSet, nullTruth == True)
NullOutcomeSet = (empty non-null set, nullTruth == Null)
```

`nullTruth` is present exactly for nullable operands. Construction checks matching Types and valid null-input truth, including rejection of NULL results under Bool!. The two outcome sets are disjoint by construction: the NULL region has no non-null members and their NULL-input membership bits are mutually exclusive. Semantic exactness remains the producer's obligation.

The empty non-null region is derived with self-difference, retaining the original set's representation/factory. Set-operation failures return no summary. Range self-difference uses an empty result directly, avoiding unnecessary boundary construction and factory calls.

## Accessors during migration

| Accessor | Meaning |
| --- | --- |
| `TrueOutcomeSet()` | Shared exact True region, including NULL input when it produces True. |
| `NullOutcomeSet()` | Shared exact NULL-result region; empty is known absence of NULL outcomes. |
| `TrueSet()` | Compatibility view of the True region's non-null component. |
| `NullTruth()` | Compatibility result at NULL input, derived from set membership; absent for non-nullable operands. |

There is no independently stored legacy TrueSet or NullTruth. Existing consumers continue to use these derived views until migrated. Only the legacy constructor is restricted to two-valued non-null results. Extraction now uses the generalized constructor directly without widening its admitted source forms. Scoped queries consume both regions; reconstruction declines non-null NULL regions before using legacy views. Nullable guard selection remains unchanged.

Tests cover all three null-input outcomes, absent null-input truth, included/excluded finite and range representations, full universe/result Types, immutable sharing, disjointness, conservative Bool? results and failure propagation. Generalized fixtures additionally cover non-null NULL outcomes, overlap, Bool! rejection and cross-component query/reconstruction behavior. Existing extraction, reconstruction and scoped-rewriter suites remain compatibility gates.

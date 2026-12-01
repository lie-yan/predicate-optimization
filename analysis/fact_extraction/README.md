# Scalar fact extraction

`ScalarExtractor` derives exact summaries of admitted comparisons and nonempty IN predicates over a single reference. Logical composition requires the same operand identity and full Type. Comparison calls retain their paired contexts; IN uses the supplied equality context. Extraction inspects metadata and sets without evaluating expressions.

## Parallel outcomes

Atomic extraction constructs True and NULL outcome sets. Admitted atoms propagate NULL from nullable operands and are two-valued on non-null inputs. Logical extraction composes both regions over the full operand universe:

| Operation | True region | NULL region |
| --- | --- | --- |
| NOT P | `U − (T(P) ∪ N(P))` | `N(P)` |
| P AND Q | `T(P) ∩ T(Q)` | `(N(P) ∩ (T(Q) ∪ N(Q))) ∪ (N(Q) ∩ T(P))` |
| P OR Q | `T(P) ∪ T(Q)` | `(N(P) ∩ (F(Q) ∪ N(Q))) ∪ (N(Q) ∩ F(P))` |

False regions exclude both True and NULL. Non-null Boolean literals are lifted into the operand universe as True everywhere or False everywhere. N-ary groups fold in stored order; NULL outcomes are no longer composed through a separate null-input truth table.

Private `predicateOutcomes` helpers operate on exact disjoint regions. They support generalized NULL regions for algebra testing, but do not widen extraction admission. The temporary `legacySummary` bridge checks matching operand Types, disjointness and an empty non-null component of N before deriving the legacy constructor arguments. It rejects generalized NULL regions rather than dropping them. This bridge is removed when generalized summary construction is enabled in A.6.

## Preserved boundaries

NULL candidates, NULL-literal composition, constant-only groups, unsupported calls and mixed-operand groups remain unsupported. A broader representation does not establish their extraction or evaluation contracts. Logical extraction inspects children before rejecting unsupported groups so a decisive literal or unsupported sibling cannot hide a later provider failure.

Exact results retain source, operand and declared result Type. Unsupported results retain source and diagnostics; operational errors propagate through the existing extraction error classification. Set-operation failures are never replaced by empty outcome regions.

Tests under `tests/` compare extracted semantics against independent interpretation across scalar types, NULL input and float exceptional values, and preserve source-form/provider boundaries. Same-package `predicate_outcomes_test.go` tests the private algebra over every assignment of three-valued results to Boolean inputs, including NULL results on non-null inputs, and verifies the bridge rejects unrepresentable or overlapping outcomes.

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

Private `predicateInputSets` helpers operate on exact disjoint regions. They support generalized NULL regions for algebra testing, but do not widen extraction admission. Atomic and logical producers call `NewPredicateSummary` directly. Its checked construction validates full Types, disjointness and result nullability. The `legacySummary` bridge has been removed.

## Preserved boundaries

NULL candidates, NULL-literal composition, constant-only groups, unsupported calls and mixed-operand groups remain unsupported. A broader representation does not establish their extraction or evaluation contracts. Logical extraction inspects children before rejecting unsupported groups so a decisive literal or unsupported sibling cannot hide a later provider failure.

Exact results retain source, operand and declared result Type. Unsupported results retain source and diagnostics; operational errors propagate through the existing extraction error classification. Set-operation failures are never replaced by empty outcome regions. The fixed unsupported-predicate-form error is shared without retaining source state; each result still preserves its own source, Type and unchanged reason.

Tests under `tests/` compare extracted semantics against independent interpretation across scalar types, NULL input and float exceptional values, and preserve source-form/provider boundaries. Same-package `predicate_input_sets_test.go` tests the private algebra over every assignment of three-valued results to Boolean inputs, including NULL results on non-null inputs, and verifies direct summary construction preserves generalized outcomes and rejects overlap.

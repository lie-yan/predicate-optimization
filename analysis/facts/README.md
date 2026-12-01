# Predicate summaries

`PredicateSummary` stores exact True and NULL input regions in parallel through `InputValueSet`. Both sets use the operand's full declared Type. The source predicate and its exact Boolean result Type are retained independently; a conservatively nullable result remains nullable even when its NULL region is empty.

`NewPredicateSummary(operand, trueSet, nullSet, source)` is the generalized constructor. It shares both exact outcome sets, checks matching full operand Types and disjointness, and requires an empty NULL region for a Bool! result. NULL results on non-null inputs are supported. Set-query failures return no partial summary; semantic exactness remains the producer's obligation.

## Accessors

| Accessor | Meaning |
| --- | --- |
| `TrueSet()` | Shared exact True region, including NULL input when it produces True. |
| `NullSet()` | Shared exact NULL-result region, including non-null inputs. |
| `NullTruth()` | Result at NULL input, derived from membership; absent for non-nullable operands. |

`NullTruth()` is retained for reconstruction's point query. It does not describe results at non-null inputs. Reconstruction first requires the non-null NULL region to be empty, then uses `TrueSet().NonNullValues()` and this point query. Scoped queries consume both full regions. False inputs are the complement of their union, never the complement of True alone.

All producers use the checked constructor above; the legacy constructor signature and non-null-only True accessor have been replaced. Extraction source forms and Bool! guard admission remain unchanged.

Tests cover all three null-input outcomes, absent null-input truth, included/excluded finite and range representations, full universe/result Types, immutable sharing, disjointness, conservative Bool? results and failure propagation. Generalized fixtures additionally cover non-null NULL outcomes, overlap, Bool! rejection and cross-component query/reconstruction behavior. Existing extraction, reconstruction and scoped-rewriter suites remain compatibility gates.

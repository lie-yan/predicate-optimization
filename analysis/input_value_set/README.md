# Scalar input value sets

`InputValueSet` represents a set of inputs in a full scalar Type's universe. In a predicate summary, the True and NULL sets are preimages of those predicate results; contextual domains can use the same type for possible inputs. It stores the immutable full universe Type, the non-null ValueSet and NULL-input membership. The full Type may be nullable while ValueSet.Type() is always non-nullable. Its accessors are:

- `Type()`: the shared full declared universe Type, including nullability.
- `NonNullValues()`: an existing immutable `value_set.ValueSet` with outer nullability removed.
- `IncludesNull()`: membership of the NULL operand input.

NULL membership is not a predicate truth value. For nullable x, the null-set of `x = 1` would contain only the NULL input; a predicate that returns NULL on non-null inputs could also include those values in `NonNullValues`. This package stores neither the predicate nor whether a set denotes its True, False or NULL outcomes.

## Construction and operations

Use `NewInputValueSet(typ, values, includesNull)`. Boolean, integer, float and VARCHAR universes are supported. The non-null set must have a matching Type, and a non-nullable universe cannot include NULL. The Type and ValueSet are shared under the existing immutability contracts. Universe nullability is distinct from NULL membership: complement of a nullable set that excludes NULL must include NULL. Zero values and nil receivers are invalid; nil constructor inputs follow the repository's assertion convention.

Union, intersection and difference combine non-null regions through `ValueSet` and combine NULL membership as OR, AND and `left && !right`. Complement uses the full declared universe: its NULL bit is `Type is nullable && !IncludesNull`. Use `domain.Difference(set)` when complementing relative to contextual inputs.

Subset, disjointness, equality, emptiness and universality account for both components. All binary operations require equal **full** Types, including nullability and scalar bounds/widths. A nullable universe with NULL excluded is not implicitly converted into a non-nullable universe.

Underlying operations execute even when NULL membership alone could determine a query's Boolean answer. Their errors propagate unchanged; failed exact analysis never becomes an empty region or a successful Boolean query. Construction errors use `value_set.ErrInvalidInput`, `ErrIncompatibleTypes` or `ErrUnsupported` as appropriate. No factory or provider is introduced: non-null operations retain the services owned by the wrapped ValueSet.

Set equality is mathematical membership, including the existing NaN and signed-zero conventions; it is not SQL equality. The wrapper supports finite and range representations through the existing ValueSet dispatch.

## Responsibility boundary

The wrapper has no reference identity, scope, premises or rewrite authorization. Future predicate summaries can use two instances for exact True and NULL regions. Contextual domains can use the same representation for possibly overapproximated inputs while retaining their own metadata and soundness obligations. Callers must establish same-operand identity before using set relations as predicate evidence.

Predicate summaries use this primitive for parallel True/NULL storage, and InputDomain uses it for contextual inputs. Extraction and scoped queries operate on full outcome regions. Generalized summary construction accepts both outcome regions directly; legacy reconstruction first excludes non-null NULL-producing inputs. Compatibility constructors/accessors remain for migration cleanup, and nullable guard admission remains later work.

Tests in `tests/` exhaust all Boolean-universe subsets, with and without NULL and with included/excluded storage. Additional fixtures cover full-Type mismatches, float exceptional values, mixed finite/range operations, immutable input sharing and injected failures in every underlying operation.

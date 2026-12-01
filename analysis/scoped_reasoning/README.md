# Scoped reasoning

Package `scoped_reasoning` records **where an assumption applies** and **which retained expression occurrence it depends on**. It supplies input domains, occurrence identities, and scoped proof and restriction queries over exact predicate summaries. The [contextual rewriter](../../concrete_rewriters/scoped_contextual_rewriter/README.md) applies these conclusions to expression trees.

The package comment and exported declarations provide Go API documentation. This README explains their relationships and intended use.

`NewInputDomainWithAssumptions(scope, operand, region, assumptions)` shares an `InputValueSet` matching the operand's full declared Type and copies labeled dependencies. `NewInputDomain(scope, operand, region, premises)` remains a True-only convenience: every supplied occurrence becomes an explicit True assumption. `InputSet()` exposes the complete contextual region. Neither constructor proves that its inputs or dependencies are sound.

`OutcomeAssumption` associates a registered `Premise` with True, False or Null. Construct one with `NewOutcomeAssumption(premise, outcome)`. Its equality includes both occurrence identity and outcome; registration alone asserts no result. Domains and conclusions expose owned slices through `Assumptions()`, whose immutable entries expose `Premise()`, `Outcome()` and `Scope()`. The former unlabeled `Premises()` view is removed, so consumers cannot silently discard branch labels.

Construction deduplicates the same occurrence/outcome in first-occurrence order, rejects conflicting outcomes for one occurrence and rejects foreign scopes. Equal expressions registered separately remain distinct occurrences. Nil/zero assumptions assert; invalid truth labels return `ErrInvalidInput`. Even a NULL assumption on a Bool! predicate is representable: its exact NULL restriction is unreachable.

`RestrictToOutcome(summary, input, condition, outcome)` selects T, N or F = U − (T ∪ N), intersects it with the full input region, and appends the labeled condition. Both reachable and unreachable conclusions retain inherited labels and the selected outcome. Errors from False-region derivation, intersection or emptiness propagate.

Derive alternative branches independently from the original domain:

```go
trueBranch, err := scoped.RestrictToOutcome(summary, original, occurrence, foundation.True)
// Handle err before using trueBranch.
nullBranch, err := scoped.RestrictToOutcome(summary, original, occurrence, foundation.Null)
// Handle err before using nullBranch.
```

Do not derive the NULL branch from the True restriction: their assumptions conflict. `ProveUniformTruth` retains exact outcome labels and the original domain association. The contextual engine uses guard=True evidence for ordinary substitutions and independent True/NULL branch evidence for nullable conjunct neutralization. In the True-only examples below, a dependency written as P means the explicit assumption P=True.

## Concepts and relationships

| Type | Meaning | Current responsibility |
| --- | --- | --- |
| `Scope` | Identity of one reasoning context | Separates assumptions and registers premise occurrences. |
| `Premise` | Identity of a retained Boolean expression occurrence | Records the expression and its scope. |
| `InputDomain` | Possible inputs under specified assumptions | Carries a full InputValueSet and premise dependencies. |
| `ScopedConclusion` | Evidence relative to an input domain | Records uniform truth, non-False evidence, a conditional restriction or unreachable inputs, with dependencies. |

```mermaid
flowchart BT
    D["<b>InputDomain</b><br/>Possible inputs and dependencies"]
    P["<b>Premise</b><br/>One retained occurrence"]
    E["<b>Expression</b><br/>Immutable Boolean expression"]
    S["<b>Scope</b><br/>Where assumptions apply"]

    D -->|depends on| P
    D -->|applies in| S
    P -->|identifies an occurrence of| E
    P -->|belongs to| S
```

## Scope: where a restriction applies

Consider this predicate, with **non-nullable integer `x`**:

```sql
x < 10 AND x < 20
```

For inputs where the first conjunct is true, `x` is below 10. Within that setting, `x < 20` must also be true.

A caller can create scope `S`, register the first conjunct as premise `P`, establish the corresponding value set and construct an input domain:

```text
Scope          = S
Operand        = x
InputSet       = integers below 10, excluding NULL
Premises       = [P]
```

The scope identifies the setting; the `InputDomain` contains the restriction. A scope alone contains no information about possible values or nullability.

Currently, scopes are independent identities. They have no parent relationship, automatic inheritance or association with a particular expression-tree path. The caller decides what each scope represents. An input domain retains its scope even when its premise list is empty.

## Premise: which occurrence supports a restriction

For the example above, the intended reasoning is:

```mermaid
flowchart BT
    P["<b>Premise P</b><br/>Retained occurrence: x &lt; 10"]
    D["<b>InputDomain in S</b><br/>x is below 10<br/>Depends on P"]
    Q["<b>Conditional conclusion</b><br/>x &lt; 20 is TRUE<br/>Depends on P"]
    R["<b>Whole-expression replacement</b><br/>Keep x &lt; 10"]

    P -->|caller establishes restriction| D
    D -->|ProveUniformTruth| Q
    Q -->|future rewrite reasoning| R
```

This supports simplifying the whole expression to `x < 10`. It does not establish that `x < 20` is globally true: `x = 30` disproves that. Keeping the dependency on `P` records the conditional nature of the conclusion. Deleting that premise would require another justification.

The package represents premises and input domains and exposes proof queries. The caller remains responsible for applying a conclusion while retaining its premises. For nullable operands, a whole-expression replacement must also preserve the result at NULL input; knowledge about passing rows alone does not establish that equivalence.

## ScopedConclusion: evidence with its assumptions

[scoped_conclusion.go](scoped_conclusion.go) introduces `ConclusionKind` and `ScopedConclusion`. A conclusion records what a query established, which predicate it examined, which input domain it used and which premises support the result. It preserves enough context for a later consumer to interpret the evidence.

```mermaid
flowchart BT
    C["<b>ScopedConclusion</b><br/>Immutable conditional evidence"]
    Q["<b>Summary()</b><br/>Exact predicate being analyzed"]
    D["<b>InputDomain()</b><br/>Original possible inputs"]
    P["<b>Assumptions()</b><br/>Dependencies of the conclusion"]
    K["<b>Kind()</b><br/>Selects the result variant"]
    T["<b>KnownTruth</b><br/>Truth() contains True, False or Null"]
    R["<b>RestrictedDomain</b><br/>RestrictedDomain() contains a new domain"]
    U["<b>Unreachable</b><br/>Neither optional payload is present"]

    C --> Q
    C --> D
    C --> P
    C --> K
    K --> T
    K --> NF["<b>KnownNonFalse</b><br/>True/NULL only; neither optional payload is present"]
    K --> R
    K --> U
```

| Kind | Meaning | `Truth()` | `RestrictedDomain()` |
| --- | --- | --- | --- |
| `KnownTruth` | The predicate has the same result for every possible input in the supplied domain. | Present, including for a known `foundation.Null`. | Absent. |
| `KnownNonFalse` | The nonempty input domain contains only True/NULL outcomes. | Absent. | Absent. |
| `RestrictedDomain` | The new domain contains the supplied possible inputs for the selected outcome. | Absent. | Present. |
| `Unreachable` | No input remains possible under the conclusion's dependencies. | Absent. | Absent. |

`InputDomain()` always returns the **original** input domain. The narrower output, when present, is returned by `RestrictedDomain()`. `Scope()` comes from the original input. `Summary()` retains the exact predicate summary, including its source expression and result Type.

The tagged struct has private fields and is created by the queries. Its zero value is invalid. The optional payloads distinguish an absent truth from `False`, which is the zero value of `TruthValue`. Premise slices are copied at the accessor boundary; immutable summaries, domains and tokens are shared.

## Scoped queries: proving versus restricting

The package functions in [queries.go](queries.go) consume an exact `facts.PredicateSummary` and an `InputDomain`. They require matching column identity and full declared Type, including nullability. Two sets over Int64 cannot be combined as facts about one input if one describes column `x` and the other describes column `y`.

| Query | Question answered | Dependencies |
| --- | --- | --- |
| `ProveTrue(summary, input)` | Is this predicate True over every possible input? | All input assumptions. |
| `ProveNonFalse(summary, input)` | Is False impossible over the possible inputs? | All input assumptions. |
| `ProveUniformTruth(summary, input)` | Does this predicate have a uniform result over the possible inputs? | All input premises. |
| `RestrictToOutcome(summary, input, condition, outcome)` | Which inputs remain for the selected result? | Inherited assumptions plus condition=outcome. |

`ProveTrue`, `ProveUniformTruth` and `ProveNonFalse` return `(foundation.Optional[ScopedConclusion], error)`; `RestrictToOutcome` returns `(ScopedConclusion, error)`. There are four distinct situations:

- A present `KnownTruth(Null)` means the predicate result is known to be SQL NULL.
- An absent conclusion with no error means the requested truth property was not proved over the supplied inputs.
- An `Unreachable` conclusion means no inputs remain possible under the dependencies.
- An error means the operation failed, including an unsupported exact set operation.

`RestrictToOutcome` returns a conclusion directly on success: `RestrictedDomain` or `Unreachable`. These functions use explicit arguments; they need no mutable fact registry or evaluation context.

### ProveUniformTruth: test whether every possible input agrees

Let `D = input.InputSet()`, `T = summary.TrueSet()` and `N = summary.NullSet()`. These regions include NULL-input membership. False inputs are `F = U − (T ∪ N)` in the operand's declared universe.

After checking operand identity and full Type, the query follows this order:

1. If D is empty, return Unreachable with the input premises.
2. If D is a subset of T, return KnownTruth(True).
3. If D is a subset of N, return KnownTruth(Null).
4. Derive F and test whether D is a subset of F; if so, return KnownTruth(False).
5. Otherwise return an absent conclusion.

Set-operation errors propagate immediately. The initial emptiness check prevents vacuous truth proofs, and False excludes both True and NULL outcomes. F is constructed only when the earlier checks do not prove a uniform result.

For `x < 20`, inputs `{1, 3}` prove True, `{30}` proves False, and `{1, 30}` has no uniform result. Inputs `{1, NULL}` likewise have no uniform result; `{NULL}` proves Null. An empty input region is Unreachable. NULL membership belongs to the contextual input set; the reference keeps its original nullable Type.

The proof shares the input domain’s immutable dependencies. It does not add the analyzed predicate as a premise, because it has established the outcome without assuming that predicate true. If the domain overapproximates actual inputs, an absent proof over that larger domain does not establish variation over the actual inputs.

### ProveTrue: prove only True

`ProveTrue` checks `D ⊆ T` after validating operand identity and full Type. Empty inputs yield `Unreachable`; nonempty success yields `KnownTruth(True)`. Otherwise it returns absence, including uniformly False/NULL and mixed domains. It retains the input domain and immutable labeled dependencies without adding a premise.

Only emptiness and the True-subset operation are queried, and their errors propagate. It does not inspect NULL or derive False regions. `ProveUniformTruth` retains its full outcome search and error contract for callers needing any uniform result. Nullable conjunct neutralization uses `ProveTrue` on the guard-True branch and `ProveNonFalse` on the guard-NULL branch.

### ProveNonFalse: exclude False without requiring uniform truth

`ProveNonFalse` checks `D ⊆ T ∪ N`, equivalently `D ∩ F = ∅`. After validating operand identity and full Type, it returns `Unreachable` for an empty domain, `KnownNonFalse` for a nonempty subset, or an absent conclusion when no proof is established. Emptiness, union and subset errors propagate without publishing evidence.

For `(x = 1) OR NULL` over `{1, 2}`, the results vary between True and NULL: `ProveUniformTruth` is absent but `ProveNonFalse` succeeds. Any possible False input prevents this certificate. Null-only inputs can also prove non-False.

The conclusion retains the original summary, input domain, scope and labeled assumptions, without adding a dependency on the analyzed predicate. Neither optional payload is present: `KnownNonFalse` does not authorize a literal replacement. The contextual engine combines this evidence on the guard-NULL branch with `KnownTruth(True)` on the guard-True branch for whole-conjunct neutralization.

### RestrictToOutcome with True: keep inputs where the condition passes

With `foundation.True` as the outcome argument, the condition premise supplies the additional assumption: this particular occurrence is required to be true. Before restricting inputs, the implementation checks that the premise belongs to the input scope and its expression is structurally equal to the summary source. Structural equality admits independently built copies; the caller remains responsible for associating the token with the actual retained occurrence.

With the same notation as above, the new domain is:

```text
InputSet = D intersect T
Premises = input.Premises followed by condition, deduplicated by identity
```

```mermaid
flowchart TB
    START["<b>RestrictToOutcome(True)</b><br/>Check operand, condition scope and source"]
    VALUES["<b>Intersect full outcome sets</b><br/>D intersect T, including NULL membership"]
    DEPS["<b>Retain dependencies</b><br/>Input premises plus condition occurrence"]
    DOMAIN["<b>Construct InputDomain</b><br/>Same scope and original operand"]
    EMPTY{"<b>No values and no NULL?</b>"}
    UNREACH["<b>Unreachable</b><br/>Keep all dependencies"]
    RESULT["<b>RestrictedDomain</b><br/>Keep new domain and all dependencies"]

    START --> VALUES --> DEPS --> DOMAIN --> EMPTY
    EMPTY -->|Yes| UNREACH
    EMPTY -->|No| RESULT
```

As with ProveUniformTruth, errors propagate rather than becoming a successful conclusion. For `x < 20`, starting with `{1, 30}` plus NULL produces `{1}` with NULL excluded: false and NULL predicate results do not pass. The reference still has its original nullable Type; the restriction is local to the domain.

NULL is not always removed. For `(x < 20) OR true`, the null-input result is True, so a previously possible NULL remains possible. For `(x < 20) AND false`, no input passes. These outcomes come from intersection with `summary.TrueSet()`, without evaluating expressions in the query.

The condition dependency remains even if the value set is unchanged or empty. In particular, Unreachable from a restriction does not mean the predicate was uniformly false: a null-only domain restricted by `x < 20` is also unreachable, although the predicate's result there is Null.

### Comparing the outcomes

For the null-propagating predicate `x < 20`:

| Possible inputs | ProveUniformTruth result | RestrictToOutcome(True) result |
| --- | --- | --- |
| `{1, 3}` | KnownTruth(True) | RestrictedDomain containing `{1, 3}` |
| `{30}` | KnownTruth(False) | Unreachable |
| `{1, 30}` | Absent | RestrictedDomain containing `{1}` |
| Only NULL | KnownTruth(Null) | Unreachable |
| `{1}` and NULL | Absent | RestrictedDomain containing `{1}`, with null excluded |
| No inputs | Unreachable | Unreachable |

The NULL rows assume nullable `x`. Every restriction result retains the condition premise, including the Unreachable results. Every proof result retains just the input dependencies.

### Combining restriction and proof

Suppose the input domain contains `{3, 12, 30}` and NULL, with existing dependencies `[P]`. Register occurrence `Q` of `x < 20` in the same scope. Restricting by Q gives `{3, 12}`, excludes NULL and carries dependencies `[P, Q]`.

Now analyze `x < 25` against that restricted domain:

```mermaid
flowchart BT
    D["<b>Original domain</b><br/>{3, 12, 30} and NULL<br/>Dependencies: P"]
    Q["<b>Condition occurrence Q</b><br/>x &lt; 20"]
    R["<b>RestrictToOutcome(True)</b><br/>{3, 12}, no NULL<br/>Dependencies: P, Q"]
    TARGET["<b>Target summary</b><br/>x &lt; 25"]
    PROOF["<b>ProveUniformTruth</b><br/>KnownTruth(True)<br/>Dependencies: P, Q"]

    D --> R
    Q --> R
    R --> PROOF
    TARGET --> PROOF
```

The second query establishes the target's truth under Q. It does not authorize deleting Q. The original domain includes 30 and NULL, where the target is not True. Applying this evidence to a whole expression still requires the later contextual rewriter to preserve the supporting premises and full three-valued semantics.

These processes are exercised by the [query tests](tests/queries_test.go), including interpreter comparisons, finite/range domains, null-only and empty inputs, retained dependencies and propagated errors.

## Occurrence identity and shared expressions

An immutable expression object `E` representing `x < 10` may appear twice:

```sql
(x < 10 AND a) OR (x < 10 AND b)
```

Both positions can point to the same `Expression` object. Retaining the left occurrence and retaining the right occurrence are nevertheless different obligations.

```mermaid
flowchart BT
    PL["<b>Premise P₁</b><br/>Left occurrence"]
    PR["<b>Premise P₂</b><br/>Right occurrence"]
    SL["<b>Scope S₁</b><br/>Left-branch reasoning"]
    SR["<b>Scope S₂</b><br/>Right-branch reasoning"]
    E["<b>Shared Expression E</b><br/>x &lt; 10"]

    PL -->|expression| E
    PR -->|expression| E
    PL -->|scope| SL
    PR -->|scope| SR
```

Each call to `RegisterPremise` creates a fresh identity, even for the same expression in the same scope. The following Go helper demonstrates this behavior. Its argument must be a constructed Boolean expression; the import alias is local to the example.

```go
package example

import (
	scoped "github.com/lie-yan/predicate-optimization/analysis/scoped_reasoning"
	"github.com/lie-yan/predicate-optimization/expressions"
)

func distinctOccurrences(expr expressions.Expression) (bool, error) {
	scope := scoped.NewScope()

	first, err := scope.RegisterPremise(expr)
	if err != nil {
		return false, err
	}
	second, err := scope.RegisterPremise(expr)
	if err != nil {
		return false, err
	}

	return !first.EqualsTo(second), nil // Always true after successful registration.
}
```

The caller associates registrations with actual occurrences; registration does not traverse the tree or discover their positions. When referring again to an already registered occurrence, reuse its token. Copying a `Scope` or `Premise` struct also preserves identity because the copy points to the same private identity record. Compare tokens through `EqualsTo`; comparing wrapper pointers would distinguish such copies.

## Scope ownership and identity implementation

Each `Scope` registers its own premise occurrences. `InputDomain` rejects premise dependencies from another scope; no separate context owner or fact registry is needed.

The private records in [premise.go](premise.go) and [scope.go](scope.go) make identity checks simple pointer comparisons. They avoid requiring expressions or caller-provided column IDs to be comparable Go map keys. The `marker byte` makes the scope identity allocation nonzero-sized: Go permits pointers to distinct zero-sized variables to compare equal.

Tokens are shared as immutable objects. Their identity is independent of expression equality and value-set compatibility. `InputDomain` copies its dependency slice, deduplicates entries by occurrence identity and outcome in first-occurrence order and returns a fresh slice from `Assumptions()`. Conclusions share these immutable internal slices. Both domains and conclusions provide `AssumptionCount()` and `AssumptionAt(index)` for ordered inspection without copying; indexed access panics outside the retained range.

## Construction contracts and proof responsibility

Use the constructors to obtain domains, `NewScope` to obtain scopes, and `RegisterPremise` to obtain premises. Their zero values are invalid. Required nil inputs and unconstructed tokens trigger assertions; incompatible non-nil inputs return errors. For example, registering a non-Boolean expression or using a premise from another scope returns an error.

Successful registration of `x < 10` does not prove it or derive a range automatically. The caller establishes the restriction, supplies its complete premise dependencies and retains the supporting occurrences when applying a conclusion. An empty dependency list can represent independently established inputs, but does not itself prove the supplied restriction. Callers must preserve scope and dependency validity; registration alone does not establish those proofs.

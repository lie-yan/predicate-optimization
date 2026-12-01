package engine

import (
	"github.com/lie-yan/predicate-optimization/analysis/scoped_reasoning"
	"github.com/lie-yan/predicate-optimization/expressions"
	"github.com/lie-yan/predicate-optimization/foundation"
	"github.com/lie-yan/predicate-optimization/internal/assertions"
	"github.com/lie-yan/predicate-optimization/types"
)

// DerivationKind distinguishes the obligations behind a local change.
// Its zero value is invalid.
type DerivationKind uint8

const (
	// UniformTruthSubstitution replaces a source with its proved constant result.
	UniformTruthSubstitution DerivationKind = iota + 1
	// UnconditionalCleanup applies a fixed logical identity.
	UnconditionalCleanup
	// NullableConjunctNeutralization requires both guard-outcome obligations.
	NullableConjunctNeutralization
)

// ConjunctCertificate binds both nullable-guard obligations to one target occurrence.
// It proves truth semantics only; omission eligibility and publication are separate.
// Construct through NewConjunctCertificate; fields and shared evidence are immutable.
type ConjunctCertificate struct {
	// owner binds the source snapshot, guard occurrence, original inputs and restrictions.
	owner *RewriteAttempt
	// path owns the target's AND-only occurrence path in the snapshot.
	path OccurrencePath
	// target is the exact source at path, retaining its full declared Type.
	target expressions.Expression
	// trueProof proves the target True throughout the guard-True domain.
	trueProof scoped_reasoning.ScopedConclusion
	// nullProof excludes target False on the NULL branch, or proves that branch unreachable.
	nullProof scoped_reasoning.ScopedConclusion
}

// NewConjunctCertificate checks supplied evidence without extraction or set queries.
// Both proofs must be present and constructed. An empty NULL branch requires its Unreachable
// restriction conclusion, not absent evidence. Malformed associations return
// ErrInvalidReplacement. No replacement or completed rewrite is produced.
func (a *RewriteAttempt) NewConjunctCertificate(context RewriteContext, target expressions.Expression, trueEvidence, nullEvidence foundation.Optional[scoped_reasoning.ScopedConclusion]) (*ConjunctCertificate, error) {
	if err := a.checkConjunctEvidence(context, target, trueEvidence, nullEvidence); err != nil {
		return nil, err
	}
	trueProof, _ := trueEvidence.Get()
	nullProof, _ := nullEvidence.Get()
	return &ConjunctCertificate{owner: a, path: context.Path.Clone(), target: target, trueProof: trueProof, nullProof: nullProof}, nil
}

// checkConjunctEvidence rechecks immutable proof associations without provider or set queries.
func (a *RewriteAttempt) checkConjunctEvidence(context RewriteContext, target expressions.Expression, trueEvidence, nullEvidence foundation.Optional[scoped_reasoning.ScopedConclusion]) error {
	if a == nil || context.Attempt != a || a.original == nil || assertions.IsNil(target) {
		return invalidAcceptance("certificate requires a constructed owner and target")
	}
	nullRestriction, nullable := a.nullRestriction.Get()
	if !nullable || a.guard.Expression.Type().Nullability() != foundation.MayNull {
		return invalidAcceptance("certificate requires a nullable guard")
	}
	if err := checkConjunct(a.source, context.Path, target); err != nil {
		return err
	}
	if a.guard.Path.IsPrefixOf(context.Path) || context.Path.IsPrefixOf(a.guard.Path) {
		return invalidAcceptance("certificate changes the protected guard occurrence")
	}
	if _, ok := target.Type().(*types.BoolType); !ok {
		return invalidAcceptance("certificate target must be Boolean")
	}
	trueProof, present := trueEvidence.Get()
	if !present {
		return invalidAcceptance("missing guard-True evidence")
	}
	if err := a.checkBranchProof(trueProof, target, a.input, foundation.True); err != nil {
		return err
	}
	truth, known := trueProof.Truth().Get()
	if trueProof.Kind() != scoped_reasoning.KnownTruth || !known || truth != foundation.True {
		return invalidAcceptance("guard-True evidence must prove target True")
	}
	nullProof, present := nullEvidence.Get()
	if !present {
		return invalidAcceptance("missing guard-NULL evidence")
	}
	if nullRestriction.Kind() == scoped_reasoning.Unreachable {
		if err := a.checkBranchDomain(nullProof, a.original, foundation.Null); err != nil {
			return err
		}
		if nullProof.Kind() != scoped_reasoning.Unreachable || nullProof.Summary() != a.guard.Summary {
			return invalidAcceptance("NULL evidence must prove this guard branch unreachable")
		}
	} else {
		nullInput, present := nullRestriction.RestrictedDomain().Get()
		if !present {
			return invalidAcceptance("missing guard-NULL domain")
		}
		if err := a.checkBranchDomain(nullProof, nullInput, foundation.Null); err != nil {
			return err
		}
		if nullProof.Kind() != scoped_reasoning.KnownNonFalse || nullProof.Summary() != trueProof.Summary() {
			return invalidAcceptance("NULL evidence must prove the same target non-False")
		}
	}
	return nil
}

// checkBranchProof binds the exact source, full operand and labeled domain.
// Source identity preserves the Type guaranteed by PredicateSummary construction.
func (a *RewriteAttempt) checkBranchProof(proof scoped_reasoning.ScopedConclusion, source expressions.Expression, domain *scoped_reasoning.InputDomain, outcome foundation.TruthValue) error {
	if proof.Summary().Source() != source || !proof.Summary().Operand().EqualsTo(a.original.Operand()) {
		return invalidAcceptance("certificate source or operand disagrees")
	}
	return a.checkBranchDomain(proof, domain, outcome)
}

// checkBranchDomain checks the alternative branch and its guard label. Exact
// domain identity preserves its validated scope; premise identity includes scope.
func (a *RewriteAttempt) checkBranchDomain(proof scoped_reasoning.ScopedConclusion, domain *scoped_reasoning.InputDomain, outcome foundation.TruthValue) error {
	if proof.InputDomain() != domain {
		return invalidAcceptance("certificate uses a different branch domain")
	}
	assumptions := proof.Assumptions()
	if len(assumptions) != 1 || !assumptions[0].Premise().EqualsTo(a.premise) || assumptions[0].Outcome() != outcome {
		return invalidAcceptance("certificate has foreign or wrong-outcome assumptions")
	}
	return nil
}

// checkConjunct resolves an occurrence using only AND ancestor edges.
func checkConjunct(source expressions.Expression, path OccurrencePath, target expressions.Expression) error {
	if len(path) == 0 {
		return invalidAcceptance("expected a conjunct below the owner")
	}
	current := source
	for _, index := range path {
		group, ok := current.(*expressions.LogicalExpression)
		if !ok || group.Operator() != foundation.And || index < 0 || index >= group.ChildCount() {
			return invalidAcceptance("conjunct path must follow valid AND edges")
		}
		current = group.ChildAt(index)
	}
	if current != target {
		return invalidAcceptance("conjunct source does not match its occurrence")
	}
	return nil
}

// Kind identifies the two-branch conjunct derivation.
func (c *ConjunctCertificate) Kind() DerivationKind { return NullableConjunctNeutralization }

// Owner retains the snapshot, guard and both branch restrictions.
func (c *ConjunctCertificate) Owner() *RewriteAttempt { return c.owner }

// Path returns an owned copy of the target occurrence path.
func (c *ConjunctCertificate) Path() OccurrencePath { return c.path.Clone() }

// Target returns the original complete conjunct.
func (c *ConjunctCertificate) Target() expressions.Expression { return c.target }

// TrueProof returns the target's uniform True evidence on the True branch.
func (c *ConjunctCertificate) TrueProof() scoped_reasoning.ScopedConclusion { return c.trueProof }

// NullProof returns non-False evidence or the guard's unreachable NULL restriction.
func (c *ConjunctCertificate) NullProof() scoped_reasoning.ScopedConclusion { return c.nullProof }

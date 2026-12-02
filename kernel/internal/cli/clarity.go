package cli

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/kamisrini/proofbound/kernel/internal/projections"
	"github.com/kamisrini/proofbound/kernel/internal/store"
)

// A spec's clarity is reviewed once per revision (docs/plans/clarity-carry-forward-spec.md,
// CLI-INV-111): a draft does not ask a requirement revision's clarity questions again when every one
// of the commit's target obligations in it already has a VERIFIABLE requirement review that `check`
// would count.

// clarityRecord is one counting requirement review a carried revision relies on.
type clarityRecord struct {
	Path     string `json:"path"`
	Reviewer string `json:"reviewer"`
}

// clarityCarried is a requirement revision the draft does not ask again, and why.
type clarityCarried struct {
	RequirementID  string `json:"requirement_id"`
	ArtifactSHA256 string `json:"artifact_sha256"`
	// DeclaredOwner is the revision's owner, kept so the owner checks (CLI-INV-20, C8) still see it
	// when its review is not asked (code review H1); taken from the ledger's draft, never the edited.
	DeclaredOwner string          `json:"declared_owner"`
	Records       []clarityRecord `json:"records"`
}

// carryKey names one carry computation: the commit, the base, the covered commits.
func carryKey(sha, base string, covers []string) string {
	return sha + "\x00" + base + "\x00" + strings.Join(covers, ",")
}

// clarityKey names a requirement revision.
func clarityKey(id, sha string) string { return id + "@" + sha }

// clarityCarry is the carry computation for commit sha judged from base, with the roles of sha and
// of every covered commit; nil when nothing is carried. A variable source so servers and seal share it.
type clarityCarry func(ctx context.Context, sha, base string, covers []string) (map[string][]clarityRecord, error)

// ledgerClarityCarry is clarityCarry over a ledger.
func ledgerClarityCarry(root string, ledger *store.Store) clarityCarry {
	return func(ctx context.Context, sha, base string, covers []string) (map[string][]clarityRecord, error) {
		return carriedClarity(ctx, root, ledger, sha, base, covers)
	}
}

// carriedClarity is CLI-INV-111: for each requirement revision sha targets, the counting VERIFIABLE
// requirement reviews that cover every one of its target obligations, judged as `check` judges rows
// (rowReason) and records (not deleted, rewritten or reverted in base..HEAD), from base, with the
// roles of sha and of every covered commit. A revision missing from the map is asked in full.
func carriedClarity(ctx context.Context, root string, ledger *store.Store, sha, base string, covers []string) (map[string][]clarityRecord, error) {
	return carriedClarityIn(ctx, root, ledger, sha, base, covers, nil, true)
}

// carriedClarityIn is carriedClarity with a signed range already read for base (nil: read it here)
// and the projections applied by the caller when project is false: the bench's compute prefetches
// every waiting commit's carry in its one store session (CLI-INV-101).
func carriedClarityIn(ctx context.Context, root string, ledger *store.Store, sha, base string, covers []string, s *signedRange, project bool) (map[string][]clarityRecord, error) {
	if ledger == nil || !sha40RE.MatchString(base) || base == sha || !isAncestor(ctx, root, base, sha) || !isAncestor(ctx, root, sha, "HEAD") {
		return nil, nil
	}
	if project {
		if err := applyProjection(ctx, projections.New(), ledger); err != nil {
			return nil, err
		}
	}
	targets, err := reviewTargets(ctx, ledger, sha)
	if err != nil || len(targets) == 0 {
		return nil, err
	}
	if s == nil {
		if s, err = newSignedRange(ctx, root, base); err != nil {
			return nil, err
		}
	}
	// Roles: sha's and, for a review of the whole change, every covered commit's (spec §2, H1).
	roles := map[string]string{}
	add := func(c string, ts []reviewTarget) {
		var owners []string
		for _, t := range ts {
			owners = append(owners, t.owners...)
		}
		for k, v := range s.commitRoles(ctx, c, owners) {
			if _, seen := roles[k]; !seen {
				roles[k] = v
			}
		}
	}
	add(sha, targets)
	for _, c := range covers {
		ts, err := reviewTargets(ctx, ledger, c)
		if err != nil {
			return nil, err
		}
		add(c, ts)
	}
	byRevision := map[string][]reviewTarget{}
	var order []string
	for _, t := range targets {
		k := clarityKey(t.requirementID, t.requirementSHA)
		if _, seen := byRevision[k]; !seen {
			order = append(order, k)
		}
		byRevision[k] = append(byRevision[k], t)
	}
	out := map[string][]clarityRecord{}
	for _, k := range order {
		if !s.revisionRecordsIntact(ctx, sha, k) {
			continue
		}
		var records []clarityRecord
		seen := map[string]bool{}
		all := true
		for _, t := range byRevision[k] {
			counted := false
			for _, r := range t.reviews {
				if s.rowReason(ctx, r, roles) == "" {
					counted = true
					if !seen[r.path] {
						seen[r.path] = true
						records = append(records, clarityRecord{Path: r.path, Reviewer: r.reviewer})
					}
					break
				}
			}
			all = all && counted
		}
		if all && len(records) > 0 {
			out[k] = records
		}
	}
	return out, nil
}

// revisionRecordsIntact is CLI-INV-98's history rules (2) and (3) for one revision's requirement
// reviews: none changed in base..HEAD was deleted, rewritten or reverted.
func (s *signedRange) revisionRecordsIntact(ctx context.Context, sha, revision string) bool {
	requirements := map[string]bool{revision: true}
	for _, c := range s.changed {
		about := false
		for _, oid := range c.blobs {
			about = about || recordAbout(c.path, s.blob(ctx, oid), sha, requirements)
		}
		if !about {
			continue
		}
		at := s.headEntry(ctx, c.path)
		if at == "" || !recordAbout(c.path, s.blob(ctx, at), sha, requirements) || c.reverted(at) {
			return false
		}
	}
	return true
}

// withClarityCarry drops the carried revisions' reviews from d and lists them, recording the base
// they were judged from (spec §2).
func withClarityCarry(d draftFile, base string, carried map[string][]clarityRecord) draftFile {
	d.ClarityBase, d.ClarityReviewed = base, nil
	if len(carried) == 0 {
		return d
	}
	kept := make([]draftReview, 0, len(d.Reviews))
	for _, r := range d.Reviews {
		k := clarityKey(r.Requirement.RecordID, r.Requirement.ArtifactSHA256)
		if recs, ok := carried[k]; ok {
			d.ClarityReviewed = append(d.ClarityReviewed, clarityCarried{RequirementID: r.Requirement.RecordID, ArtifactSHA256: r.Requirement.ArtifactSHA256, DeclaredOwner: r.DeclaredOwner, Records: recs})
			continue
		}
		kept = append(kept, r)
	}
	d.Reviews = kept
	return d
}

// clarityLine is the words the bench and `review draft` print for a carried revision.
func clarityLine(c clarityCarried) string {
	parts := make([]string, 0, len(c.Records))
	for _, r := range c.Records {
		parts = append(parts, printableUnit(r.Path)+", by "+printableUnit(r.Reviewer))
	}
	return fmt.Sprintf("Clarity of %s already reviewed (%s); not asked again.", printableUnit(c.RequirementID), strings.Join(parts, "; "))
}

// printClarity writes one clarity line per carried revision.
func printClarity(output io.Writer, d draftFile) error {
	for _, c := range d.ClarityReviewed {
		if _, err := fmt.Fprintln(output, clarityLine(c)); err != nil {
			return err
		}
	}
	return nil
}

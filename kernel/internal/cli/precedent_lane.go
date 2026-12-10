package cli

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/kamisrini/proofbound/kernel/internal/store"
)

// The fast-lane stand-in (P10 §4, CLI-INV-163..166): with precedents live at both B and S, an
// out-of-area hunk matching an area precedent, or a `not caught` part matching an untested one, no
// longer makes a unit ineligible. Law 9 holds: a precedent never stands in for its own signer's,
// its own decision's or its decision's authors' work.

// flPrecedentUse is one precedent a fast-lane unit used, as the FL record names it (§4.2).
type flPrecedentUse struct {
	ID     string `json:"id"`
	Digest string `json:"digest"`
	Kind   string `json:"kind"`
	Path   string `json:"path"`
	Lines  string `json:"lines"`
	// Use is the use index (r1 M4, r2 M2): this unit's position among the FL records naming the digest
	// whose seal holds, reachable from S, from 1.
	Use int `json:"use"`
	// For the verifier's prompt and the facts; never in the record.
	patterns, prefixes []string
	from               string
	changed            int
}

// key is the use without its index, for comparing a record's uses with recomputed ones.
func (u flPrecedentUse) key() string {
	return strings.Join([]string{u.ID, u.Digest, u.Kind, u.Path, u.Lines}, "\x00")
}

// sortUses orders uses by kind, path and lines: the order the FL record holds them in.
func sortUses(uses []flPrecedentUse) {
	sort.SliceStable(uses, func(i, j int) bool {
		a, b := uses[i], uses[j]
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		return a.Lines < b.Lines
	})
}

// flRecordPrecedents reads an FL record's `precedents` (nil when it names none or is unreadable).
func flRecordPrecedents(fields map[string]string) []flPrecedentUse {
	raw := fields["precedents"]
	if raw == "" {
		return nil
	}
	var out []flPrecedentUse
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&out) != nil {
		return nil
	}
	return out
}

// precJudge answers, for one unit at its pinned points, which standing precedent stands in for a
// question: the first, by id, that matches it and is usable.
type precJudge struct {
	env    *precEnv
	u      flUnit
	pts    flPoints
	sigs   map[string][2]string
	owners func(string) []string
	forced map[string]bool
	err    error
}

func newPrecJudge(ctx context.Context, env flEnv, u flUnit, pts flPoints) *precJudge {
	j := &precJudge{env: newPrecEnv(env.root, env.ledger), u: u, pts: pts, sigs: historySignatures(ctx, env.root, pts.S), owners: func(string) []string { return nil }, forced: map[string]bool{}}
	if env.ledger != nil {
		j.owners = ledgerOwners(ctx, env.ledger)
	}
	if u.Unit.covering() {
		// A hunk a covered review rejected is reconsidered, never precedent-admitted (r1 M3).
		j.forced, j.err = rejectedPaths(ctx, env.root, u.Unit.Base, u.Unit.Commit, u.Unit.Covers)
	}
	return j
}

// standIn is the precedent use for one question, or why none stands in ("" and nil when none matches).
func (j *precJudge) standIn(ctx context.Context, kind, file, lines string) (*flPrecedentUse, string) {
	root := j.env.root
	if j.forced[file] || j.err != nil {
		return nil, ""
	}
	q := precQuestion{Kind: kind, Path: file, Lines: lines}
	if kind == precedentUntested {
		q.Result = testsNotCaught
		q.Changed, _ = unitPartLines(ctx, root, j.u.Unit, file, lines)
	}
	first := ""
	for _, e := range readPrecedentsAt(ctx, root, j.pts.S) {
		if e.Problem != "" || !precedentMatches(e.P, q) {
			continue
		}
		why := j.usable(ctx, e.P)
		if why == "" {
			return &flPrecedentUse{ID: e.P.ID, Digest: e.P.Digest, Kind: kind, Path: file, Lines: lines, patterns: e.P.Paths, prefixes: e.P.Prefixes, from: e.P.From, changed: len(q.Changed)}, ""
		}
		if first == "" {
			first = "precedent " + e.P.ID + " does not stand in: " + why
		}
	}
	return nil, first
}

// usable is "" when p stands in for this unit: live at S and at B (r2 H3), the same digest at P, B
// and S (r1 M6: only used precedents are pinned), and Law 9 (r2 M4).
func (j *precJudge) usable(ctx context.Context, p precedent) string {
	if why := j.env.liveAt(ctx, p, j.pts.S); why != "" {
		return why
	}
	if j.pts.B != "" && j.pts.B != j.pts.S {
		if why := j.env.liveAt(ctx, p, j.pts.B); why != "" {
			return "at B (" + short(j.pts.B, 12) + "), " + why
		}
	}
	if e, ok := precedentAt(ctx, j.env.root, j.u.P, p.ID); !ok || e.P.Digest != p.Digest {
		return "it is not the same at P (" + short(j.u.P, 12) + "), the unit's parent: a precedent is pinned at P, B and S"
	}
	return precedentLaw9(ctx, j.env.root, j.sigs, j.u.Commits, j.owners, p)
}

// precedentLaw9 is r2 M4: "" when p may stand in for a unit of commits; never when its signer holds
// any of the unit's roles, its decision's commit is in the unit, or that commit's makers (author,
// co-authors, agents, signer) made the unit too. Spec owners count against the signer only: the
// same spec's owner owns both changes and is no author of either.
func precedentLaw9(ctx context.Context, root string, sigs map[string][2]string, commits []string, owners func(string) []string, p precedent) string {
	s := &signedRange{root: root, sigs: sigs}
	made := map[string]string{}
	for _, c := range commits {
		if c == p.From {
			return "its decision's commit " + short(c, 12) + " is part of this unit (Law 9)"
		}
		if role, ok := s.commitRoles(ctx, c, owners(c))[p.By]; ok {
			return fmt.Sprintf("its signer %s is %s of %s (Law 9)", p.By, rolePhrase(role), short(c, 12))
		}
		for k := range s.commitRoles(ctx, c, nil) {
			made[k] = c
		}
	}
	for k, role := range s.commitRoles(ctx, p.From, nil) {
		if c, ok := made[k]; ok {
			return fmt.Sprintf("its decision's commit %s was made by %s (%s), who also made %s (Law 9)", short(p.From, 12), k, role, short(c, 12))
		}
	}
	return ""
}

// precedentPriorUses counts the FL records whose seal holds at point (sealedUnits' rule, without the
// use-index check, which would recur), one per unit commit, that name digest (r2 M2): forged FL files
// never count. Memoized per point, digest and record.
func precedentPriorUses(ctx context.Context, root string, ledger *store.Store, point, digest string) int {
	return len(precedentUsesAt(ctx, root, ledger, point, digest))
}

// precedentUsesAt are the unit commits counted by precedentPriorUses, sorted.
func precedentUsesAt(ctx context.Context, root string, ledger *store.Store, point, digest string) []string {
	point = resolvedPoint(ctx, root, point)
	if point == "" {
		return nil
	}
	return precMemoGet(fmt.Sprintf("uses\x00%s\x00%s\x00%s\x00%p", root, point, digest, ledger), func() []string {
		s := &signedRange{root: root, head: point, headKeys: declaredKeys(ctx, root, point), ledger: ledger, noUseIndex: true}
		_, seals := s.sealedUnits(ctx)
		var out []string
		for _, x := range seals {
			if containsString(out, x) {
				continue
			}
			fields, _, err := flRecordAt(ctx, root, point, x)
			if err != nil {
				continue
			}
			for _, u := range flRecordPrecedents(fields) {
				if u.Digest == digest {
					out = append(out, x)
					break
				}
			}
		}
		sort.Strings(out)
		return out
	})
}

// precedentThreshold is §4.4's doubled share, in hundredths of a percent, capped at everything.
func precedentThreshold(percent int) int {
	return min(10000, percent*200)
}

// sealSelected is the spot-check rule with precedents (§4.4, CLI-INV-166): nil when the unit is a spot
// check, errNotSelected when it is not, another error when the sample does not verify. A unit naming
// a precedent at use index 1 or 2 is always one; any other precedent-admitted unit is one below twice
// the usual share; a unit naming none follows P9.
func sealSelected(fields map[string]string, pub ed25519.PublicKey, percent int) error {
	// P12 (§3.3, §4): a non-empty probation or a verifier_state other than normal can only add to it.
	return p12Selected(fields, pub, precedentSelected(fields, pub, percent))
}

func precedentSelected(fields map[string]string, pub ed25519.PublicKey, percent int) error {
	err := sampleSelectedFields(fields, pub, percent)
	uses := flRecordPrecedents(fields)
	if len(uses) == 0 || err != nil && !errors.Is(err, errNotSelected) {
		return err
	}
	for _, u := range uses {
		if u.Use >= 1 && u.Use <= 2 {
			return nil
		}
	}
	return sampleSelectedFieldsBP(fields, pub, precedentThreshold(percent))
}

// flDecisionProblem is CLI-INV-164's rule for one fl- accept in x's AREA or TESTS record: "" when its
// reason names a precedent, x's FL record names that precedent for this very hunk or part, and the
// precedent was live at S; otherwise why not.
func flDecisionProblem(ctx context.Context, env *precEnv, head, x, kind, file, lines, reason string) string {
	id, d12, ok := parsePrecedentReason(reason)
	if !ok {
		return "its reason names no precedent"
	}
	fields, sealedIn, err := flRecordAt(ctx, env.root, head, x)
	if err != nil {
		return err.Error()
	}
	var use *flPrecedentUse
	for _, u := range flRecordPrecedents(fields) {
		if u.ID == id && short(u.Digest, 12) == d12 && u.Kind == kind && u.Path == file && u.Lines == lines {
			use = &u
			break
		}
	}
	if use == nil {
		return "its fast-lane record does not name precedent " + id + " for " + printableUnit(file) + " " + lines
	}
	e, ok := precedentAt(ctx, env.root, sealedIn, id)
	if !ok || e.P.Digest != use.Digest {
		return "precedent " + id + "@" + d12 + " is not in the tree at its seal " + short(sealedIn, 12)
	}
	if why := env.liveAt(ctx, e.P, sealedIn); why != "" {
		return "precedent " + id + " was not live at its seal: " + why
	}
	return ""
}

// flAcceptFinding is the words of an fl- accept that does not count (CLI-INV-164).
const flAcceptFinding = "accepted by the fast lane without a live precedent"

// precedentFlags are, for each fast-lane unit at head whose FL record names a precedent no longer
// live at head, why (P10 §4.3: a revocation, dispute or expiry after S flags and never voids).
func precedentFlags(ctx context.Context, env *precEnv, head string, seals []laneSeal) map[string]string {
	out := map[string]string{}
	for _, s := range seals {
		for _, u := range flRecordPrecedents(s.fields) {
			e, ok := precedentAt(ctx, env.root, head, u.ID)
			why := ""
			switch {
			case !ok:
				why = "it is no longer in the tree"
			case e.P.Digest != u.Digest:
				why = "a newer version replaced the one it used"
			default:
				why = env.liveAt(ctx, e.P, head)
			}
			if why != "" {
				out[s.Commit] = "a precedent it used is no longer live: " + u.ID + ": " + why
				break
			}
		}
	}
	return out
}

// flPrecedentIDs are the precedent ids an FL record names, sorted and unique (the warranty's list,
// W-INV-17); nil when it names none.
func flPrecedentIDs(fields map[string]string) []string {
	var ids []string
	for _, u := range flRecordPrecedents(fields) {
		if !containsString(ids, u.ID) {
			ids = append(ids, u.ID)
		}
	}
	sort.Strings(ids)
	return ids
}

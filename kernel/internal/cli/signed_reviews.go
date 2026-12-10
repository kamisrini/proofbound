package cli

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"fmt"
	"os/exec"
	"sort"
	"strings"

	connectorreviews "github.com/kamisrini/proofbound/kernel/internal/connector/reviews"
	"github.com/kamisrini/proofbound/kernel/internal/store"
	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// The check counts only signed, independent reviews by keys declared at the base (CLI-INV-98,
// docs/plans/signed-reviews-spec.md §1 and §8, VD-warranted-needs-signed-reviews-m2oz8o). It runs
// after the readiness gate says PASS and never changes the gate.

const verdictsDir = "docs/verification/verdicts/"

// reviewRow is one ledger row the gate counts for a target: a SATISFIED obligation verdict (OV) or a
// VERIFIABLE requirement review (RR), with the path, digest and reviewer its event carries.
type reviewRow struct {
	kind, path, digest, reviewer string
}

// reviewTarget is one target obligation of a commit's change-intent revision, as the gate selects it.
type reviewTarget struct {
	requirementID, requirementSHA, obligationID string
	verdicts, reviews                           []reviewRow
	owners                                      []string
}

// reviewTargetsSQL selects the gate's targets for a commit (gates.go, evaluateIntentRule) with every
// row the gate would count for each, joined to its event for artifact_path, artifact_sha256 and
// declared_reviewer, and the declared owners of each target's requirement revision (spec §8 N4).
const reviewTargetsSQL = `WITH targets AS (SELECT ci.commit_sha,t.requirement_source,t.requirement_id,t.requirement_artifact_sha256,t.obligation_id,t.intent_source,t.intent_id,t.intent_artifact_sha256 FROM commit_intents_view ci JOIN intent_targets_view t ON t.intent_source='intent.'||ci.provider AND t.intent_id=ci.intent_id AND t.intent_artifact_sha256=ci.intent_artifact_sha256 WHERE ci.commit_sha=$1), numbered AS (SELECT row_number() OVER (ORDER BY requirement_source,requirement_id,requirement_artifact_sha256,obligation_id,intent_source,intent_id,intent_artifact_sha256) AS n, t.* FROM targets t)
SELECT t.n, t.requirement_id, t.requirement_artifact_sha256, t.obligation_id, '' AS kind, '' AS path, '' AS digest, '' AS reviewer FROM numbered t
UNION ALL
SELECT t.n, t.requirement_id, t.requirement_artifact_sha256, t.obligation_id, 'OV', COALESCE(e.payload->>'artifact_path',''), COALESCE(e.payload->>'artifact_sha256',''), COALESCE(e.payload->>'declared_reviewer','') FROM numbered t JOIN obligation_verdicts_view ov ON ov.commit_sha=t.commit_sha AND ov.intent_source=t.intent_source AND ov.intent_id=t.intent_id AND ov.intent_artifact_sha256=t.intent_artifact_sha256 AND ov.requirement_source=t.requirement_source AND ov.requirement_id=t.requirement_id AND ov.requirement_artifact_sha256=t.requirement_artifact_sha256 AND ov.obligation_id=t.obligation_id AND ov.outcome='SATISFIED' LEFT JOIN events e ON e.event_id::text=ov.event_id
UNION ALL
SELECT t.n, t.requirement_id, t.requirement_artifact_sha256, t.obligation_id, 'RR', COALESCE(e.payload->>'artifact_path',''), COALESCE(e.payload->>'artifact_sha256',''), COALESCE(e.payload->>'declared_reviewer','') FROM numbered t JOIN requirement_reviews_view rr ON rr.requirement_source=t.requirement_source AND rr.requirement_id=t.requirement_id AND rr.requirement_artifact_sha256=t.requirement_artifact_sha256 AND rr.obligation_id=t.obligation_id AND rr.outcome='VERIFIABLE' LEFT JOIN events e ON e.event_id::text=rr.event_id
UNION ALL
SELECT t.n, t.requirement_id, t.requirement_artifact_sha256, t.obligation_id, 'OWNER', '', '', COALESCE(e.payload->>'declared_owner','') FROM numbered t JOIN events e ON e.source=t.requirement_source AND e.kind='requirement.recorded' AND e.payload->>'requirement_id'=t.requirement_id AND e.payload->>'artifact_sha256'=t.requirement_artifact_sha256
ORDER BY 1, 5, 6, 8`

// reviewTargets runs reviewTargetsSQL. The projections must be current (the gate applies them).
func reviewTargets(ctx context.Context, ledger *store.Store, commit string) ([]reviewTarget, error) {
	var out []reviewTarget
	index := map[int64]int{}
	err := ledger.WithTx(ctx, func(ctx context.Context, tx *store.Tx) error {
		rows, err := tx.Query(ctx, reviewTargetsSQL, commit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var n int64
			var reqID, reqSHA, obligation, kind, path, digest, who string
			if err := rows.Scan(&n, &reqID, &reqSHA, &obligation, &kind, &path, &digest, &who); err != nil {
				return err
			}
			i, ok := index[n]
			if !ok {
				i = len(out)
				index[n] = i
				out = append(out, reviewTarget{requirementID: reqID, requirementSHA: reqSHA, obligationID: obligation})
			}
			t := &out[i]
			switch kind {
			case "OV":
				t.verdicts = append(t.verdicts, reviewRow{kind, path, digest, who})
			case "RR":
				t.reviews = append(t.reviews, reviewRow{kind, path, digest, who})
			case "OWNER":
				if who != "" {
					t.owners = append(t.owners, who)
				}
			}
		}
		return rows.Err()
	})
	return out, err
}

// signedRange is what CLI-INV-98 reads once for a range: the base and HEAD as SHAs, the keys declared
// at each, the verified signer of every commit, and every review record the range changed.
type signedRange struct {
	root, base, head   string
	baseKeys, headKeys map[string]ed25519.PublicKey
	sigs               map[string][2]string
	changed            []changedRecord
	// ledger, when set, lets a fast-lane verdict be judged (CLI-INV-153); fastLane memoizes that
	// judgment per commit and headSigned the verdicts at HEAD by signer.
	ledger     *store.Store
	fastLane   map[string]string
	headSigned map[string][]string
	// sealUnits and sealSeals are the seals that hold at HEAD, and sealInner each seal's judgment
	// without the range rule (code review H1), memoized.
	sealUnits map[string]bool
	sealSeals map[string]string
	sealInner map[string]string
	// lockJudged memoizes each lock verdict's judgment per commit and signer (P13 §4); lockLine is the
	// check's words for a commit a lock accepted; lockUnits and lockSeals the lock-accepted commits and
	// their seal commits at HEAD, which P9's range rule lets through (r2 M2).
	lockJudged map[string]string
	lockLine   map[string]string
	lockUnits  map[string]bool
	lockSeals  map[string]bool
	// noUseIndex judges seals without recomputing their precedents' use indexes (P10 §4.2): set only
	// where the use index itself counts the seals that hold, so the count never recurs.
	noUseIndex bool
}

// changedRecord is one path under docs/verification/verdicts/ that a commit in base..HEAD added,
// changed or deleted, read with --full-history so a merge (`-s ours`, or a conflict resolved back)
// cannot hide a change: every blob it had in the range (the base's included), and the blobs HEAD may
// not hold because the range moved past them.
type changedRecord struct {
	path  string
	blobs []string
	// superseded is every blob a commit in the range replaced with different content; discarded is
	// every blob a merge kept while dropping a different blob of that path made in the range on a
	// side whose history does not hold it.
	superseded, discarded map[string]bool
}

// reverted reports whether HEAD's blob at is one the range moved past: going back from a newer
// revision, or a merge that keeps one side's blob over a review made on the other, is a revert;
// deleting a record and adding the same bytes back is not.
func (c changedRecord) reverted(at string) bool { return c.superseded[at] || c.discarded[at] }

// recordChanges reads every change to a review record in base..head, merges included (review F2).
func recordChanges(ctx context.Context, root, base, head string) ([]changedRecord, error) {
	cmd := exec.CommandContext(ctx, "git", "-C", root, "log", "--full-history", "--no-merges", "--raw", "--no-abbrev", "--no-renames", "-z", "--format=C%H", base+".."+head, "--", verdictsDir)
	cmd.Env = repositoryGitEnv()
	raw, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("check: cannot list the review records changed in %s..HEAD: %v", base, err)
	}
	byPath := map[string]*changedRecord{}
	introduced := map[string][]string{} // path + NUL + blob -> the commits in the range that wrote it
	tokens := strings.Split(string(raw), "\x00")
	const zero = "0000000000000000000000000000000000000000"
	commit := ""
	for i := 0; i < len(tokens); i++ {
		tok := strings.TrimLeft(tokens[i], "\n")
		if sha, ok := strings.CutPrefix(tok, "C"); ok && len(sha) == 40 {
			commit = sha
			continue
		}
		if !strings.HasPrefix(tok, ":") || i+1 >= len(tokens) {
			continue
		}
		path := tokens[i+1]
		i++
		f := strings.Fields(tok)
		if len(f) < 5 || strings.HasSuffix(path, ".sig") {
			continue
		}
		c := byPath[path]
		if c == nil {
			c = &changedRecord{path: path, superseded: map[string]bool{}, discarded: map[string]bool{}}
			byPath[path] = c
		}
		for _, oid := range []string{f[2], f[3]} {
			if oid != zero && !slicesContains(c.blobs, oid) {
				c.blobs = append(c.blobs, oid)
			}
		}
		if f[2] != zero && f[3] != zero && f[2] != f[3] {
			c.superseded[f[2]] = true
		}
		if f[3] != zero {
			introduced[path+"\x00"+f[3]] = append(introduced[path+"\x00"+f[3]], commit)
		}
	}
	// A merge that keeps blob R while a parent holds a different blob Y written in the range by a
	// commit the kept side's history does not contain dropped that review: R is discarded-into.
	for _, m := range strings.Fields(gitOutput(ctx, root, "rev-list", "--merges", base+".."+head)) {
		parents := strings.Fields(gitOutput(ctx, root, "rev-list", "--parents", "-n", "1", m))
		if len(parents) < 3 {
			continue
		}
		parents = parents[1:]
		for path, c := range byPath {
			at := func(rev string) string {
				return strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "-q", rev+":"+path))
			}
			kept := at(m)
			if kept == "" {
				continue
			}
			var keepers []string
			blobs := map[string]string{}
			for _, p := range parents {
				blobs[p] = at(p)
				if blobs[p] == kept {
					keepers = append(keepers, p)
				}
			}
			if len(keepers) == 0 {
				continue // new content made by the merge itself
			}
			for _, p := range parents {
				y := blobs[p]
				if y == "" || y == kept {
					continue
				}
				for _, writer := range introduced[path+"\x00"+y] {
					held := false
					for _, k := range keepers {
						held = held || gitRunOK(ctx, root, "merge-base", "--is-ancestor", writer, k)
					}
					if !held {
						c.discarded[kept] = true
					}
				}
			}
		}
	}
	out := make([]changedRecord, 0, len(byPath))
	for _, c := range byPath {
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].path < out[j].path })
	return out, nil
}

// gitRunOK reports whether git exits 0.
func gitRunOK(ctx context.Context, root string, args ...string) bool {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", root}, args...)...)
	cmd.Env = repositoryGitEnv()
	return cmd.Run() == nil
}

func slicesContains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func newSignedRange(ctx context.Context, root, base string) (*signedRange, error) {
	head, err := resolveCommit(ctx, root, "HEAD")
	if err != nil {
		return nil, fmt.Errorf("check: cannot resolve HEAD: %v", err)
	}
	sigs, err := commitSignatures(ctx, root, base)
	if err != nil {
		return nil, err
	}
	s := &signedRange{root: root, base: base, head: head, baseKeys: declaredKeys(ctx, root, base), headKeys: declaredKeys(ctx, root, head), sigs: sigs}
	if s.changed, err = recordChanges(ctx, root, base, head); err != nil {
		return nil, err
	}
	return s, nil
}

// headEntry is the blob id at path in HEAD, "" when nothing is there or it is not a regular file.
func (s *signedRange) headEntry(ctx context.Context, path string) string {
	out := gitOutput(ctx, s.root, "ls-tree", "-z", "--full-tree", s.head, "--", path)
	meta, name, ok := strings.Cut(strings.TrimSuffix(out, "\x00"), "\t")
	f := strings.Fields(meta)
	if !ok || name != path || len(f) != 3 || f[1] != "blob" || (f[0] != "100644" && f[0] != "100755") {
		return ""
	}
	return f[2]
}

func (s *signedRange) blob(ctx context.Context, oid string) []byte {
	data, err := gitBytes(ctx, s.root, "cat-file", "blob", oid)
	if err != nil {
		return nil
	}
	return data
}

// commitRoles is who made commit x, by key name, for C8's rule extended to every co-author (spec
// §1 rule 4): its author, co-authors and agents, its verified signer, and the spec owners.
func (s *signedRange) commitRoles(ctx context.Context, x string, owners []string) map[string]string {
	f := strings.SplitN(gitOutput(ctx, s.root, "log", "-1", "--format=%an%x00%ae%x00%(trailers:key=Co-authored-by,valueonly,separator=%x01)", "--end-of-options", x), "\x00", 3)
	c := auditCommit{Commit: x, Signer: s.sigs[x][1]}
	var coauthors []string
	if len(f) == 3 {
		c.Author = strings.TrimSpace(f[0])
		if agentName(f[0] + " " + f[1]) {
			c.Agents = append(c.Agents, c.Author)
		}
		for _, co := range strings.Split(strings.TrimSpace(f[2]), "\x01") {
			name, _, _ := strings.Cut(strings.TrimSpace(co), "<")
			if name = strings.TrimSpace(name); name != "" {
				coauthors = append(coauthors, name)
				if agentName(co) {
					c.Agents = append(c.Agents, name)
				}
			}
		}
	}
	roles := independenceRoles(c, owners)
	for _, co := range coauthors {
		if k := pbwarranty.KeyName(co); k != "" {
			if _, seen := roles[k]; !seen {
				roles[k] = "a co-author"
			}
		}
	}
	delete(roles, "")
	return roles
}

// rolePhrase turns a C8 role into the reason's wording.
func rolePhrase(role string) string {
	switch role {
	case "its author":
		return "the author"
	case "its agent":
		return "an agent"
	case "its signer":
		return "the signer"
	}
	return role
}

// signedReviewsReason is CLI-INV-98 for one claiming commit x whose gate said PASS: "" when every
// target obligation keeps a counting SATISFIED verdict and a counting VERIFIABLE review, otherwise the
// one reason that names the first failing record, ending with the fix.
func (s *signedRange) signedReviewsReason(ctx context.Context, x string, targets []reviewTarget) string {
	// §8 N1: a review record about x deleted or reverted in this range blocks it, judged from git.
	requirements := map[string]bool{}
	for _, t := range targets {
		requirements[t.requirementID+"@"+t.requirementSHA] = true
	}
	var owners []string
	for _, t := range targets {
		owners = append(owners, t.owners...)
	}
	roles := s.commitRoles(ctx, x, owners)
	for _, c := range s.changed {
		// A path is about x when any blob it had in the range is (signed-reviews review F1): rewriting
		// a record into one about another commit, or into garbage, cannot take it out of the rule.
		about := false
		for _, oid := range c.blobs {
			about = about || recordAbout(c.path, s.blob(ctx, oid), x, requirements)
		}
		if !about {
			continue
		}
		at := s.headEntry(ctx, c.path)
		if at == "" {
			return "review record deleted in this range: " + c.path + "; restore it, or review the commit again"
		}
		data := s.blob(ctx, at)
		if !recordAbout(c.path, data, x, requirements) {
			return "review record rewritten in this range: " + c.path + " is no longer a review of this commit; restore it, or review the commit again"
		}
		if c.reverted(at) {
			return "review record reverted in this range: " + c.path + "; restore its latest revision, or review the commit again"
		}
		// A verdict about x changed in this range must itself be signed by its declared, independent
		// reviewer: a forged verdict blocks, never sits ignored beside a signed one (review F1).
		if v, err := connectorreviews.ParseObligationVerdict(c.path, data); err == nil {
			row := reviewRow{kind: "OV", path: c.path, digest: v.ArtifactSHA256, reviewer: v.DeclaredReviewer}
			if isVerifierKey(pbwarranty.KeyName(v.DeclaredReviewer)) {
				// An fl- verdict is judged by the fast-lane rules, never rowReason's (round 2 M-d); one a
				// person's verdict voids neither counts nor blocks. A lock verdict (P13 §4, r2 H1) is told
				// apart by its LOCK record at HEAD and judged by the lock's rules.
				if !s.fastLaneVoided(ctx, x) {
					judge := s.fastLaneRowReason
					if s.lockRouted(ctx, x) {
						judge = s.lockRowReason
					}
					if why := judge(ctx, x, row); why != "" {
						return why
					}
				}
				continue
			}
			if why := s.rowReason(ctx, row, roles); why != "" {
				return why
			}
		}
	}
	for _, t := range targets {
		for _, rows := range [][]reviewRow{t.verdicts, t.reviews} {
			first := ""
			counted := false
			for _, r := range rows {
				var why string
				if r.kind == "OV" && isVerifierKey(pbwarranty.KeyName(r.reviewer)) && s.lockRouted(ctx, x) {
					why = s.lockRowReason(ctx, x, r)
					if why == "" && s.fastLaneVoided(ctx, x) {
						why = "lock verdict voided: a person reviewed " + x[:12] + ", and a person's verdict always outranks a behavior lock"
					}
				} else if r.kind == "OV" && isVerifierKey(pbwarranty.KeyName(r.reviewer)) {
					why = s.fastLaneRowReason(ctx, x, r)
					if why == "" && s.fastLaneVoided(ctx, x) {
						why = "fast-lane verdict voided: a person reviewed " + x[:12] + ", and a person's verdict always outranks the fast lane"
					}
				} else {
					why = s.rowReason(ctx, r, roles)
				}
				if why == "" {
					counted = true
					break
				}
				if first == "" {
					first = why
				}
			}
			if !counted {
				if first == "" {
					first = "no signed review counts for " + t.requirementID + " " + t.obligationID + "; review the commit again"
				}
				return first
			}
		}
	}
	return ""
}

// recordAbout reports whether the review record at path is about x: an obligation verdict whose
// reviewed commit is x, or a requirement review of one of x's target requirement revisions.
func recordAbout(path string, data []byte, x string, requirements map[string]bool) bool {
	if data == nil {
		return false
	}
	if v, err := connectorreviews.ParseObligationVerdict(path, data); err == nil {
		return v.ReviewedCommit == x
	}
	if r, err := connectorreviews.ParseRequirementReview(path, data); err == nil {
		return requirements[r.Requirement.RecordID+"@"+r.Requirement.ArtifactSHA256]
	}
	return false
}

// rowReason is "" when the row counts (spec §1 rules 1, 3, 4), otherwise why it does not.
func (s *signedRange) rowReason(ctx context.Context, r reviewRow, roles map[string]string) string {
	file := printableUnit(r.path)
	oid := s.headEntry(ctx, r.path)
	data := s.blob(ctx, oid)
	if oid == "" || data == nil || connectorreviews.ArtifactSHA256(data) != r.digest {
		return "review record not at HEAD: " + file + "; commit the review records with the pull request"
	}
	sigOID := s.headEntry(ctx, r.path+".sig")
	if sigOID == "" {
		return "review not signed: " + file + "; seal it with the reviewer's key, declared before this pull request"
	}
	pub, err := pbwarranty.CheckArtifactSig(data, s.blob(ctx, sigOID))
	if err != nil {
		return "review signature does not verify: " + file + "; seal the review again"
	}
	name := pbwarranty.KeyName(r.reviewer)
	shown := printableUnit(r.reviewer)
	if isMachineKey(name) {
		// CLI-INV-148: fl- and ag- keys are a verifier's and an agent's, by name alone; neither is ever a
		// person's review, whatever the policy says.
		return "review by " + shown + ", a verifier or agent key (fl-/ag-), never counts as a person's review; a person must review it"
	}
	baseKey, headKey := s.baseKeys[name], s.headKeys[name]
	switch {
	case name == "" || baseKey == nil || (headKey != nil && !headKey.Equal(baseKey)):
		return "review key not declared at the base: " + shown + " (added or changed in this range; declare it in an earlier pull request)"
	case headKey == nil:
		return "review key missing at HEAD: " + shown + " (merge or rebase onto the base)"
	case !pub.Equal(headKey):
		return "review signature does not verify: " + file + " (not by " + shown + "'s declared key); seal it again with that key"
	}
	// C8 independence, by key name and, where the role holder has a declared key, by key (§8 N5).
	role, ok := roles[name]
	if !ok {
		holders := make([]string, 0, len(roles))
		for holder := range roles {
			holders = append(holders, holder)
		}
		sort.Strings(holders)
		for _, holder := range holders {
			if k := s.headKeys[holder]; k != nil && k.Equal(headKey) {
				role, ok = roles[holder], true
				break
			}
		}
	}
	if ok {
		fix := "a different reviewer must review it"
		if role == "a spec owner" {
			fix += ", or change the owners pattern in " + profilePath
		}
		return "review not independent: " + shown + " is " + rolePhrase(role) + " of this change; " + fix
	}
	// A key declared under more than one name never counts (as reviewersProven).
	for _, keys := range []map[string]ed25519.PublicKey{s.baseKeys, s.headKeys} {
		for other, k := range keys {
			if other != name && bytes.Equal(k, headKey) {
				return "review key shared by two names: " + shown + " and " + printableUnit(other) + " (give each reviewer their own key)"
			}
		}
	}
	return ""
}

// applySignedReviews turns every PASS line that fails CLI-INV-98 into BLOCKED with its reason.
func applySignedReviews(ctx context.Context, root string, ledger *store.Store, base string, lines []checkLine) error {
	var s *signedRange
	for i := range lines {
		l := &lines[i]
		if l.state != checkPass {
			continue
		}
		if s == nil {
			var err error
			if s, err = newSignedRange(ctx, root, base); err != nil {
				return err
			}
			s.ledger = ledger
		}
		targets, err := reviewTargets(ctx, ledger, l.commit)
		if err != nil {
			return err
		}
		if why := s.signedReviewsReason(ctx, l.commit, targets); why != "" {
			l.state, l.reason = checkBlocked, why
		} else if line := s.lockLine[l.commit]; line != "" && !s.fastLaneVoided(ctx, l.commit) {
			l.reason = line
		}
	}
	return nil
}

// exportBase is the base `warranty export` judges x's reviews against (reviews F3): --base when given
// (it must be an ancestor of x). Otherwise, while x is not yet merged into origin/HEAD, the
// merge-base of x with origin/HEAD, the pull request's base; once it is, the base the merge commit
// that brought x in (the oldest first-parent commit of origin/HEAD not reachable from x) merged from:
// the merge-base of its first parent with x. Only when x came in without a merge commit (squash,
// rebase, fast-forward) or there is no origin/HEAD is it x's first parent. "" for a root commit.
func exportBase(ctx context.Context, root, x, base string) (string, error) {
	if base != "" {
		sha, err := resolveCommit(ctx, root, base)
		if err != nil {
			return "", fmt.Errorf("warranty: --base: %v", err)
		}
		if sha == x || !gitRunOK(ctx, root, "merge-base", "--is-ancestor", sha, x) {
			return "", fmt.Errorf("warranty: --base %s is not an ancestor of %s", base, x[:12])
		}
		return sha, nil
	}
	sha40 := func(args ...string) string {
		out := strings.TrimSpace(gitOutput(ctx, root, args...))
		if len(out) != 40 {
			return ""
		}
		return out
	}
	if up, _ := defaultBranch(ctx, root); up != "" { // origin/HEAD, else origin/main or origin/master (CLI-INV-109)
		if !gitRunOK(ctx, root, "merge-base", "--is-ancestor", x, up) {
			if mb := sha40("merge-base", x, up); mb != "" {
				return mb, nil
			}
		} else if chain := strings.Fields(gitOutput(ctx, root, "rev-list", "--first-parent", x+".."+up)); len(chain) > 0 {
			// The oldest first-parent commit of origin/HEAD not reachable from x descends from x
			// (--ancestry-path does not combine with --first-parent in older git).
			m := chain[len(chain)-1]
			if parents := strings.Fields(gitOutput(ctx, root, "rev-list", "--parents", "-n", "1", m)); len(parents) >= 3 && gitRunOK(ctx, root, "merge-base", "--is-ancestor", x, m) && !gitRunOK(ctx, root, "merge-base", "--is-ancestor", x, parents[1]) {
				if mb := sha40("merge-base", parents[1], x); mb != "" && mb != x {
					return mb, nil
				}
			}
		}
	}
	return sha40("rev-parse", "--verify", "-q", x+"^1"), nil
}

// exportSignedReviewsReason is CLI-INV-98 for `warranty export` (W-INV-2 amended): the reason `check
// <base>` would BLOCK x for, "" when it would not. With no base (a root commit) no key can have been
// declared before x.
func exportSignedReviewsReason(ctx context.Context, root string, ledger *store.Store, x, base string) (string, error) {
	if base == "" {
		return "commit " + x[:12] + " has no parent, so no key can be declared before it", nil
	}
	s, err := newSignedRange(ctx, root, base)
	if err != nil {
		return "", err
	}
	s.ledger = ledger
	targets, err := reviewTargets(ctx, ledger, x)
	if err != nil {
		return "", err
	}
	return s.signedReviewsReason(ctx, x, targets), nil
}

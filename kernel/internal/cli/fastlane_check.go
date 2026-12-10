package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	connectorreviews "github.com/kamisrini/proofbound/kernel/internal/connector/reviews"
	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// What `check` counts from the fast lane (P9 §5, CLI-INV-153, CLI-INV-154): an fl- verdict counts only
// when its FL record verifies and names the unit, the records it digests are unchanged at HEAD, nothing
// but sealed units, seals and merges of the base came into the range, eligibility and independence hold
// at the pinned points the record holds, the lane was open at the seal, its sample signature verifies,
// and no other key has signed a verdict on the commit (a person's verdict always outranks it).

const askAPerson = "; ask a person to review it"

// headVerdictSigners is, for each reviewed commit, the key names that signed a verdict on it at HEAD:
// an OV record with a .sig that verifies by the reviewer's declared key.
func (s *signedRange) headVerdictSigners(ctx context.Context) map[string][]string {
	if s.headSigned != nil {
		return s.headSigned
	}
	s.headSigned = map[string][]string{}
	for _, p := range strings.Split(gitOutput(ctx, s.root, "ls-tree", "--name-only", s.head, "--", verdictsDir), "\n") {
		p = strings.TrimSpace(p)
		if !strings.HasPrefix(p, verdictsDir+"OV-") || !strings.HasSuffix(p, ".md") {
			continue
		}
		data := s.blob(ctx, s.headEntry(ctx, p))
		v, err := connectorreviews.ParseObligationVerdict(p, data)
		if err != nil {
			continue
		}
		sigOID := s.headEntry(ctx, p+".sig")
		if sigOID == "" {
			continue
		}
		pub, err := pbwarranty.CheckArtifactSig(data, s.blob(ctx, sigOID))
		name := pbwarranty.KeyName(v.DeclaredReviewer)
		if err != nil || s.headKeys[name] == nil || !s.headKeys[name].Equal(pub) {
			continue
		}
		s.headSigned[v.ReviewedCommit] = append(s.headSigned[v.ReviewedCommit], name)
	}
	return s.headSigned
}

// fastLaneVoided reports whether a non-fl- key has signed a verdict on x (§5): it voids the fast-lane
// verdict whatever its outcome and whichever came first; it then counts, or not, by the normal rules.
func (s *signedRange) fastLaneVoided(ctx context.Context, x string) bool {
	for _, name := range s.headVerdictSigners(ctx)[x] {
		if !isVerifierKey(name) {
			return true
		}
	}
	return false
}

// fastLaneRowReason is "" when the fl- verdict row counts: its bytes at HEAD with the row's digest,
// signed by the verifier's key declared at the base and at HEAD, then fastLaneReason.
func (s *signedRange) fastLaneRowReason(ctx context.Context, x string, r reviewRow) string {
	file := printableUnit(r.path)
	oid := s.headEntry(ctx, r.path)
	data := s.blob(ctx, oid)
	if oid == "" || data == nil || connectorreviews.ArtifactSHA256(data) != r.digest {
		return "review record not at HEAD: " + file + "; commit the review records with the pull request"
	}
	name := pbwarranty.KeyName(r.reviewer)
	sigOID := s.headEntry(ctx, r.path+".sig")
	if sigOID == "" {
		return "fast-lane verdict not signed: " + file + askAPerson
	}
	pub, err := pbwarranty.CheckArtifactSig(data, s.blob(ctx, sigOID))
	if err != nil || s.headKeys[name] == nil || !pub.Equal(s.headKeys[name]) {
		return "fast-lane verdict signature does not verify: " + file + askAPerson
	}
	if s.baseKeys[name] == nil || !s.baseKeys[name].Equal(s.headKeys[name]) {
		return "verifier key not declared at the base: " + printableUnit(name) + askAPerson
	}
	return s.fastLaneReason(ctx, x, name)
}

// fastLaneReason is CLI-INV-153 for commit x sealed by verifier, memoized per commit.
func (s *signedRange) fastLaneReason(ctx context.Context, x, verifier string) string {
	if s.fastLane == nil {
		s.fastLane = map[string]string{}
	}
	if why, ok := s.fastLane[x+"\x00"+verifier]; ok {
		return why
	}
	why := s.judgeFastLane(ctx, x, verifier)
	if why != "" {
		why = "fast-lane verdict does not count: " + why + askAPerson
	}
	s.fastLane[x+"\x00"+verifier] = why
	return why
}

// flRecordAt reads and verifies the FL record of x at head: its fields, and the commit that added it.
func flRecordAt(ctx context.Context, root, head, x string) (map[string]string, string, error) {
	rel := fastLaneRecordPath(x)
	data := headBlob(ctx, root, head, rel)
	if data == nil {
		return nil, "", fmt.Errorf("no fast-lane record %s at HEAD", rel)
	}
	fields, err := verifyRecord(data, fastLaneRecordSchema, declaredKeys(ctx, root, head))
	if err != nil {
		return nil, "", fmt.Errorf("%s does not verify: %v", rel, err)
	}
	if fields["commit"] != x {
		return nil, "", fmt.Errorf("%s names another unit", rel)
	}
	sealedIn := strings.TrimSpace(firstLine(gitOutput(ctx, root, "log", "--diff-filter=A", "--format=%H", head, "--", rel)))
	if len(sealedIn) != 40 {
		return nil, "", fmt.Errorf("the commit that added %s is not in HEAD's history", rel)
	}
	return fields, sealedIn, nil
}

// sealedUnits are, at head, the unit commits of every seal that itself holds, and the commit that
// sealed each (code review H1): its FL record verifies and is by an fl- key that is a verifier in the
// policy a person committed at its seal; its seal commit adds only records; and the unit's own judgment,
// everything but this range rule, is "". A record signed by any other declared key exempts nothing.
func (s *signedRange) sealedUnits(ctx context.Context) (map[string]bool, map[string]string) {
	if s.sealUnits != nil {
		return s.sealUnits, s.sealSeals
	}
	root := s.root
	units, seals := map[string]bool{}, map[string]string{}
	for _, p := range strings.Split(gitOutput(ctx, root, "ls-tree", "--name-only", s.head, "--", verdictsDir), "\n") {
		p = strings.TrimSpace(p)
		if !strings.HasPrefix(p, fastLaneRecordPrefix) {
			continue
		}
		x := strings.TrimSuffix(strings.TrimPrefix(p, fastLaneRecordPrefix), ".json")
		full := strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", x+"^{commit}"))
		if len(full) != 40 {
			continue
		}
		fields, sealedIn, err := flRecordAt(ctx, root, s.head, full)
		if err != nil {
			continue
		}
		by := fields["by"]
		if !isVerifierKey(by) {
			continue
		}
		if policy, found, err := fastLanePolicyAt(ctx, root, sealedIn); !found || err != nil || policy.verifier(by) == nil {
			continue
		}
		if !sealOnlyRecords(ctx, root, sealedIn, full) || s.judgeSeal(ctx, full, by, false) != "" {
			continue
		}
		var commits []string
		_ = json.Unmarshal([]byte(fields["commits"]), &commits)
		for _, c := range commits {
			units[c] = true
		}
		seals[sealedIn] = full
	}
	s.sealUnits, s.sealSeals = units, seals
	return units, seals
}

// sealOnlyRecords reports whether commit c (the seal's S) adds only review records and x's readiness
// gate, so the lane at S's first parent is the lane at S without its own seal. A merge is never a seal
// (code review H2: diff-tree prints nothing for a merge, whatever it holds).
func sealOnlyRecords(ctx context.Context, root, c, x string) bool {
	if isMerge(ctx, root, c) {
		return false
	}
	for _, p := range strings.Split(gitOutput(ctx, root, "diff-tree", "-r", "--no-commit-id", "--name-only", "--no-renames", "--root", "-z", c, "--"), "\x00") {
		if p != "" && !strings.HasPrefix(p, verdictsDir) && p != "gates/ready-"+x[:12]+".yaml" {
			return false
		}
	}
	return true
}

// cleanBaseMerge reports whether merge commit c merges the base and holds nothing else (code review
// H2): two parents, one of them an ancestor of base, one merge base, and c's tree exactly the tree git
// writes for the merge when every path resolves without a content merge. A merge whose sides both
// changed one file, or that adds anything of its own (an "evil merge"), is not one.
func cleanBaseMerge(ctx context.Context, root, c, base string) bool {
	f := strings.Fields(gitOutput(ctx, root, "rev-list", "--parents", "-n", "1", c))
	if len(f) != 3 || !isAncestor(ctx, root, f[1], base) && !isAncestor(ctx, root, f[2], base) {
		return false
	}
	return mergeTreeClean(ctx, root, c, f[1], f[2])
}

// mergeTreeClean reports whether c's tree is exactly the tree git writes for merging p1 and p2 when
// every path resolves without a content merge, with one merge base.
func mergeTreeClean(ctx context.Context, root, c, p1, p2 string) bool {
	bases := strings.Fields(gitOutput(ctx, root, "merge-base", "--all", p1, p2))
	if len(bases) != 1 {
		return false
	}
	dir, err := os.MkdirTemp("", "proofbound-merge-")
	if err != nil {
		return false
	}
	defer os.RemoveAll(dir)
	index := filepath.Join(dir, "index")
	withIndex := func(args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "git", append([]string{"-C", root}, args...)...)
		cmd.Env = append(repositoryGitEnv(), "GIT_INDEX_FILE="+index)
		out, err := cmd.Output()
		return strings.TrimSpace(string(out)), err
	}
	if _, err := withIndex("read-tree", "-m", "-i", "--aggressive", bases[0], p1, p2); err != nil {
		return false
	}
	if unmerged, err := withIndex("ls-files", "-u"); err != nil || unmerged != "" {
		return false
	}
	tree, err := withIndex("write-tree")
	return err == nil && tree != "" && tree == strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", c+"^{tree}"))
}

// judgeFastLane is fastLaneReason's rule, "" when the fl- verdict counts.
func (s *signedRange) judgeFastLane(ctx context.Context, x, verifier string) string {
	return s.judgeSeal(ctx, x, verifier, true)
}

// judgeSeal is the rule for x's seal by verifier; withRange adds "nothing came after the seal", which
// reads the other seals in the range (sealedUnits judges each of them without it, so it never recurs).
func (s *signedRange) judgeSeal(ctx context.Context, x, verifier string, withRange bool) string {
	if !withRange {
		if s.sealInner == nil {
			s.sealInner = map[string]string{}
		}
		key := x + "\x00" + verifier
		if why, ok := s.sealInner[key]; ok {
			return why
		}
		s.sealInner[key] = "being judged"
		why := s.historyJudged(ctx, x, verifier)
		s.sealInner[key] = why
		return why
	}
	return s.judgeSealOnce(ctx, x, verifier, true)
}

func (s *signedRange) judgeSealOnce(ctx context.Context, x, verifier string, withRange bool) string {
	if s.ledger == nil {
		return "no record to judge it from"
	}
	root := s.root
	fields, sealedIn, err := flRecordAt(ctx, root, s.head, x)
	if err != nil {
		return err.Error()
	}
	if fields["by"] != verifier {
		return fastLaneRecordPath(x) + " is by " + printableUnit(fields["by"]) + ", not " + printableUnit(verifier)
	}
	if !sealOnlyRecords(ctx, root, sealedIn, x) {
		return "the seal's commit " + short(sealedIn, 12) + " changes more than review records"
	}
	// The records it relied on, unchanged at HEAD; TESTS and AREA signed by the same fl- key (M-c).
	var records map[string]string
	if json.Unmarshal([]byte(fields["records"]), &records) != nil {
		return fastLaneRecordPath(x) + " lists its records unreadably"
	}
	for _, rel := range []string{testsRecordPath(x), areaRecordPath(x)} {
		if _, ok := records[rel]; !ok {
			return fastLaneRecordPath(x) + " does not cite " + rel
		}
	}
	for _, rel := range sortedKeys(records) {
		data := headBlob(ctx, root, s.head, rel)
		if data == nil || sha256Hex(data) != records[rel] {
			return "the record " + rel + " it relied on changed or is gone at HEAD"
		}
	}
	by, areaDecisions, err := readAreaRecord(ctx, root, x)
	if err != nil || by != verifier {
		return areaRecordPath(x) + " is not signed by " + verifier
	}
	tf, hunks, err := readTestsRecord(ctx, root, x)
	if err != nil || tf["by"] != verifier {
		return testsRecordPath(x) + " is not signed by " + verifier
	}
	// Nothing came after the seal (round 2 H-c): every commit of the range is a sealed unit's, a seal,
	// or a merge of the base.
	if withRange {
		// This seal's own unit and S are judged by the rest of this rule; every other commit must be
		// another seal's that holds, or a clean merge of the base.
		units, seals := s.sealedUnits(ctx)
		own := map[string]bool{sealedIn: true}
		var ownCommits []string
		_ = json.Unmarshal([]byte(fields["commits"]), &ownCommits)
		for _, c := range ownCommits {
			own[c] = true
		}
		for _, c := range strings.Fields(gitOutput(ctx, root, "rev-list", s.base+".."+s.head)) {
			if own[c] || units[c] || seals[c] != "" || s.lockAcceptedOrSeal(ctx, c) || cleanBaseMerge(ctx, root, c, s.base) {
				continue
			}
			if isMerge(ctx, root, c) {
				return "a merge after the fast-lane seal (" + short(c, 12) + ") is not a clean merge of the base"
			}
			return "commits after the fast-lane seal (" + short(c, 12) + ")"
		}
	}
	// The unit, and eligibility and independence at the pinned points the record holds.
	u := flUnitOf(ctx, root, oneCommitUnit(ctx, root, x))
	if cu, ok := auditUnits(ctx, root, s.head)[x]; ok {
		u = flUnitOf(ctx, root, cu)
	}
	var commits []string
	_ = json.Unmarshal([]byte(fields["commits"]), &commits)
	if strings.Join(commits, ",") != strings.Join(u.Commits, ",") || fields["from"] != u.P {
		return fastLaneRecordPath(x) + " does not name this unit"
	}
	b := fields["base"]
	if !sha40RE.MatchString(b) || len(strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", b+"^{commit}"))) != 40 {
		return "its base " + printableUnit(b) + " is not in this repository"
	}
	if k := declaredKeys(ctx, root, b)[verifier]; k == nil || !k.Equal(s.headKeys[verifier]) {
		return verifier + " was not declared with this key at B (" + short(b, 12) + ")"
	}
	tests := testsResult{Declared: true, Run: tf["run"], Baseline: tf["baseline"], Whole: tf["whole"], Hunks: hunks}
	lanePoint := strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", sealedIn+"^1"))
	env := flEnv{root: root, ledger: s.ledger, promises: ledgerPromises(root, s.ledger), tests: tests}
	e := fastLaneEligible(ctx, env, u, flPoints{P: u.P, B: b, S: sealedIn}, lanePoint)
	if e.Reason != "" {
		return "not eligible at its seal: " + e.Reason
	}
	u.Agents = unitAgents(ctx, root, e.Lanes, u)
	v := e.Policy.verifier(verifier)
	if v == nil {
		return verifier + " is not a verifier in the policy a person committed"
	}
	if why := fastLaneIndependence(ctx, root, e.Lanes, e.Policy, u, draftOwners(e.Draft), *v); why != "" {
		return "not independent: " + why
	}
	if fields["family"] != v.ModelFamily || verifierModelProblem(e.Policy, fields["model"], v.ModelFamily) != "" {
		return "its model " + printableUnit(fields["model"]) + " is not of the verifier's family " + v.ModelFamily
	}
	var agents []string
	_ = json.Unmarshal([]byte(fields["agents"]), &agents)
	if strings.Join(agents, ",") != strings.Join(u.Agents, ",") {
		return fastLaneRecordPath(x) + " names other agents"
	}
	// The spot-check sample: re-verified, never trusted (round 2 H-d).
	if err := sampleSelectedFields(fields, s.headKeys[verifier], e.Policy.SamplePercent); err != nil && !errors.Is(err, errNotSelected) {
		return err.Error()
	}
	// ...and signed over the unit's own claims (code review L1), so a sample cannot be chosen.
	if !samplesMatchDraft(fields, e.Draft) {
		return fastLaneRecordPath(x) + "'s sample is not signed over this unit's promises"
	}
	// P11 (r2 M7): the lane at check's base, which holds the default branch's records, must not be
	// paused or closed by production truth, so a failure attributed on the default branch stops the
	// agent's queued fast-lane PRs at their next check.
	if why := productionAtBase(withProdOwners(ctx, s.ledger), s.root, s.base, u.Agents); why != "" {
		return why
	}
	if why := s.p12SealProblem(ctx, x, fields, lanePoint, e, u); why != "" {
		return why
	}
	return s.judgePrecedents(ctx, x, fields, lanePoint, e, areaDecisions, hunks)
}

// judgePrecedents is P10 §4.2 and §4.3 for a seal (CLI-INV-164, CLI-INV-165): the FL record names
// exactly the precedents that stood in for this unit (eligibility read them from S's tree by digest
// and found them live at B and S), each at its recomputed use index, and every fl- accept in the AREA
// and TESTS records is one of them, for that very hunk or part, with its reason.
func (s *signedRange) judgePrecedents(ctx context.Context, x string, fields map[string]string, lanePoint string, e flEligibility, areaDecisions []areaDecision, hunks []testsHunk) string {
	rel := fastLaneRecordPath(x)
	named := flRecordPrecedents(fields)
	if fields["precedents"] != "" && named == nil {
		return rel + " lists its precedents unreadably"
	}
	if len(named) != len(e.Precedents) {
		return fmt.Sprintf("%s names %d precedent use(s), but %d stood in at its seal", rel, len(named), len(e.Precedents))
	}
	byKey := map[string]flPrecedentUse{}
	for i, u := range named {
		if u.key() != e.Precedents[i].key() {
			return rel + " names precedent " + printableUnit(u.ID) + " for " + printableUnit(u.Path) + " " + printableUnit(u.Lines) + ", which is not what stood in at its seal"
		}
		if !s.noUseIndex {
			if want := precedentPriorUses(ctx, s.root, s.ledger, lanePoint, u.Digest) + 1; u.Use != want {
				return fmt.Sprintf("%s names precedent %s at use %d, but its use index at the seal is %d", rel, u.ID, u.Use, want)
			}
		}
		byKey[u.Kind+"\x00"+u.Path+"\x00"+u.Lines] = u
	}
	accepted := func(kind, file, lines, reason string) bool {
		u, ok := byKey[kind+"\x00"+file+"\x00"+lines]
		return ok && reason == precedentReason(u.ID, u.Digest)
	}
	for _, d := range areaDecisions {
		if d.Decision == "accept" && !accepted(precedentArea, d.Path, d.Lines, d.Reason) {
			return areaRecordPath(x) + ": " + printableUnit(d.Path) + " " + d.Lines + " " + flAcceptFinding
		}
	}
	recorded := map[string]bool{}
	for _, d := range areaDecisions {
		if d.Decision == "accept" {
			recorded[precedentArea+"\x00"+d.Path+"\x00"+d.Lines] = true
		}
	}
	for _, h := range hunks {
		if h.Decision == "accept" && !accepted(precedentUntested, h.Path, h.Lines, h.Reason) {
			return testsRecordPath(x) + ": " + printableUnit(h.Path) + " " + h.Lines + " " + flAcceptFinding
		}
		if h.Decision == "accept" {
			recorded[precedentUntested+"\x00"+h.Path+"\x00"+h.Lines] = true
		}
	}
	for k, u := range byKey {
		if !recorded[k] {
			return fmt.Sprintf("the seal's records do not accept %s %s, which precedent %s stood in for", printableUnit(u.Path), u.Lines, u.ID)
		}
	}
	return ""
}

// samplesMatchDraft reports whether the FL record's samples name exactly the draft's change intents,
// each with its requirement#obligation ids, as the seal signs them.
func samplesMatchDraft(fields map[string]string, d draftFile) bool {
	var samples []flSample
	if json.Unmarshal([]byte(fields["samples"]), &samples) != nil || len(samples) != len(d.Verdicts) {
		return false
	}
	for i, v := range d.Verdicts {
		var ids []string
		for _, o := range v.Obligations {
			ids = append(ids, o.RequirementID+"#"+o.ObligationID)
		}
		sort.Strings(ids)
		got := append([]string{}, samples[i].Obligations...)
		sort.Strings(got)
		if samples[i].Intent != v.ChangeIntent.RecordID || strings.Join(got, "\n") != strings.Join(ids, "\n") {
			return false
		}
	}
	return true
}

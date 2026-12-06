package cli

import (
	"context"
	"crypto/ed25519"
	"strings"
	"testing"

	connectorintent "github.com/kamisrini/proofbound/kernel/internal/connector/intent"
	connectorreviews "github.com/kamisrini/proofbound/kernel/internal/connector/reviews"
	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// r3Verdict builds a sealed OV artifact as `review seal` writes it, with the given reasons' block.
func r3Verdict(t *testing.T, sha string, outcomes map[string]string, reasons map[string]string) (string, []byte, connectorreviews.ObligationVerdict) {
	t.Helper()
	ci, req := fixtureRefs("001-a")
	dv := draftVerdict{ChangeIntent: ci, Requirements: []connectorintent.Reference{req}}
	var obligations []connectorreviews.ObligationOutcome
	for _, id := range []string{"O-1", "O-2", "O-3"} {
		o, ok := outcomes[id]
		if !ok {
			continue
		}
		dv.Obligations = append(dv.Obligations, draftVerdictObligation{Source: req.Source, RequirementID: req.RecordID, ArtifactSHA256: req.ArtifactSHA256, ObligationID: id, Outcome: o, Reason: reasons[id]})
		obligations = append(obligations, connectorreviews.ObligationOutcome{Source: req.Source, RequirementID: req.RecordID, ArtifactSHA256: req.ArtifactSHA256, ObligationID: id, Outcome: o, EvidenceEventIDs: []string{}, EvidenceRefs: []string{connectorreviews.CommitEvidenceRef(sha)}})
	}
	why, err := verdictWhyBlock(dv, obligations)
	if err != nil {
		t.Fatal(err)
	}
	id := "OV-" + sha[:12] + "-1"
	path := verdictsDir + id + ".md"
	data, err := sealArtifact(path, func(digest string) any {
		return connectorreviews.ObligationVerdict{Schema: "proofbound.obligation-verdict.v2", VerdictID: id, Status: "NEEDS_WORK", DeclaredReviewer: "kamisrini", ReviewedCommit: sha, ChangeIntent: ci, Requirements: []connectorintent.Reference{req}, Obligations: obligations, Findings: []connectorreviews.Finding{}, ArtifactPath: path, ArtifactSHA256: digest}
	}, func(data []byte) error { _, err := connectorreviews.ParseObligationVerdict(path, data); return err }, sha, "kamisrini", why)
	if err != nil {
		t.Fatal(err)
	}
	v, err := connectorreviews.ParseObligationVerdict(path, data)
	if err != nil {
		t.Fatal(err)
	}
	return path, data, v
}

// CLI-INV-136: seal writes the reasons of Not kept and Inconclusive outcomes after the marker, in
// the verdict's order, and nothing when there is none; a reason that is not one clean line, holds the
// digest's needle, or could not name one obligation is refused.
func TestVerdictWhyBlockWritesAndRefuses(t *testing.T) {
	sha := strings.Repeat("c", 40)
	_, data, v := r3Verdict(t, sha, map[string]string{"O-1": "NOT_SATISFIED", "O-2": "INCONCLUSIVE", "O-3": "SATISFIED"},
		map[string]string{"O-1": "uses < where the spec says at most", "O-2": "could not run the app", "O-3": "kept, so not written"})
	want := "\n" + whyMarker + "\n- O-1 NOT_SATISFIED: uses < where the spec says at most\n- O-2 INCONCLUSIVE: could not run the app\n"
	if !strings.HasSuffix(string(data), want) {
		t.Fatalf("the verdict's text does not end with the reasons:\n%s", data)
	}
	got := verdictWhy(data, v)
	_, req := fixtureRefs("001-a")
	if got[whyKey(req.RecordID, req.ArtifactSHA256, "O-1")] != "uses < where the spec says at most" || got[whyKey(req.RecordID, req.ArtifactSHA256, "O-2")] != "could not run the app" || len(got) != 2 {
		t.Fatalf("verdictWhy = %v", got)
	}
	// No reason: today's bytes exactly.
	_, plain, _ := r3Verdict(t, sha, map[string]string{"O-1": "NOT_SATISFIED"}, nil)
	if strings.Contains(string(plain), whyMarker) || !strings.HasSuffix(string(plain), "written by `proofbound review seal`.\n") {
		t.Fatalf("a verdict with no reason changed:\n%s", plain)
	}
	ci, req2 := fixtureRefs("001-a")
	refuse := func(name string, dv draftVerdict, obs []connectorreviews.ObligationOutcome, want string) {
		t.Helper()
		if _, err := verdictWhyBlock(dv, obs); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want %q", name, err, want)
		}
	}
	one := func(reason string) (draftVerdict, []connectorreviews.ObligationOutcome) {
		return draftVerdict{ChangeIntent: ci, Obligations: []draftVerdictObligation{{Source: req2.Source, RequirementID: req2.RecordID, ArtifactSHA256: req2.ArtifactSHA256, ObligationID: "O-1", Outcome: "INCONCLUSIVE", Reason: reason}}},
			[]connectorreviews.ObligationOutcome{{Source: req2.Source, RequirementID: req2.RecordID, ArtifactSHA256: req2.ArtifactSHA256, ObligationID: "O-1", Outcome: "INCONCLUSIVE"}}
	}
	dv, obs := one("two\nlines")
	refuse("a newline", dv, obs, "O-1")
	dv, obs = one("bidi \u202e spoof")
	refuse("a bidi override", dv, obs, "O-1")
	dv, obs = one(`moves "artifact_sha256" window`)
	refuse("the digest's needle", dv, obs, "artifact_sha256")
	dv, obs = one("why")
	other := strings.Repeat("b", 64)
	dv.Obligations = append(dv.Obligations, draftVerdictObligation{Source: req2.Source, RequirementID: req2.RecordID, ArtifactSHA256: other, ObligationID: "O-1", Outcome: "INCONCLUSIVE"})
	obs = append(obs, connectorreviews.ObligationOutcome{Source: req2.Source, RequirementID: req2.RecordID, ArtifactSHA256: other, ObligationID: "O-1", Outcome: "INCONCLUSIVE"})
	refuse("one id under two revisions", dv, obs, "two revisions")
}

// CLI-INV-136: verdictWhy reads only lines after the marker, each matching an outcome the front
// matter records; fillWhy shows a reason only when the file's digest is the ledger's and its .sig
// verifies with the key HEAD declares for its reviewer.
func TestFillWhyNeedsTheSignature(t *testing.T) {
	ctx := context.Background()
	key := uiKey(t)
	root := taskRepo(t)
	uiWrite(t, root, ".proofbound/keys/kamisrini.pub", pbwarranty.PubLine(key.Public().(ed25519.PublicKey)))
	sha := uiCommit(t, root, "owner", "setup")
	path, data, v := r3Verdict(t, sha, map[string]string{"O-1": "INCONCLUSIVE"}, map[string]string{"O-1": "the app would not start"})
	_, req := fixtureRefs("001-a")
	promise := func() []promiseChange {
		return []promiseChange{{Change: "001-a", Promises: []promiseView{{ID: "O-1", State: promiseUnsure, verdictPath: path, verdictSHA: v.ArtifactSHA256, whyKey: whyKey(req.RecordID, req.ArtifactSHA256, "O-1")}}}}
	}
	uiWrite(t, root, path, string(data))
	uiCommit(t, root, "kamisrini", "unsigned review")
	unsigned := promise()
	fillWhy(ctx, root, "HEAD", unsigned)
	if unsigned[0].Promises[0].Why != "" {
		t.Fatalf("an unsigned review's reason was shown: %q", unsigned[0].Promises[0].Why)
	}
	uiWrite(t, root, path+".sig", pbwarranty.SignArtifact(data, key))
	uiCommit(t, root, "kamisrini", "signed review")
	signed := promise()
	fillWhy(ctx, root, "HEAD", signed)
	if signed[0].Promises[0].Why != "the app would not start" {
		t.Fatalf("a signed review's reason = %q", signed[0].Promises[0].Why)
	}
	// A body edited after signing (its digest recomputed) is not shown: the .sig no longer holds.
	// The forger recomputes the self-digest, so only the signature can catch it.
	forged := strings.Replace(string(data), "the app would not start", "the reviewer approves", 1)
	forged = strings.Replace(forged, v.ArtifactSHA256, strings.Repeat("0", 64), 1)
	forged = strings.Replace(forged, strings.Repeat("0", 64), connectorreviews.ArtifactSHA256([]byte(forged)), 1)
	fv, err := connectorreviews.ParseObligationVerdict(path, []byte(forged))
	if err != nil {
		t.Fatalf("the forged file does not parse: %v", err)
	}
	uiWrite(t, root, path, forged)
	uiCommit(t, root, "mallory", "edit the reason")
	edited := promise()
	edited[0].Promises[0].verdictSHA = fv.ArtifactSHA256 // the ledger would record the forged digest
	fillWhy(ctx, root, "HEAD", edited)
	if edited[0].Promises[0].Why != "" {
		t.Fatalf("an edited review's reason was shown: %q", edited[0].Promises[0].Why)
	}
	// verdictWhy ignores a line before the marker and a line whose outcome the front matter lacks.
	odd := strings.Replace(string(data), "- O-1 INCONCLUSIVE:", "- O-1 NOT_SATISFIED:", 1)
	if got := verdictWhy([]byte(odd), v); len(got) != 0 {
		t.Fatalf("a line whose outcome differs was read: %v", got)
	}
	early := strings.Replace(string(data), "\n"+whyMarker+"\n", "\n", 1)
	early = strings.Replace(early, "---\n{", "---\n"+whyMarker+"\n- O-1 INCONCLUSIVE: early\n{", 1)
	if got := verdictWhy([]byte(early), v); len(got) != 0 {
		t.Fatalf("a line before the front matter was read: %v", got)
	}
}

// CLI-INV-136: the reason survives the bench's decisions, a saved draft's merge, and is kept only on
// Not kept and Inconclusive.
func TestReasonSurvivesBenchAndMerge(t *testing.T) {
	ci, req := fixtureRefs("001-a")
	ob := func(id string) draftVerdictObligation {
		return draftVerdictObligation{Source: req.Source, RequirementID: req.RecordID, ArtifactSHA256: req.ArtifactSHA256, ObligationID: id}
	}
	d := draftFile{Commit: strings.Repeat("c", 40), Verdicts: []draftVerdict{{ChangeIntent: ci, Requirements: []connectorintent.Reference{req}, Obligations: []draftVerdictObligation{ob("O-1"), ob("O-2")}}}}
	got, err := applyDecisions(d, "kamisrini", []reviewDecision{
		{Part: "verdict", Group: 0, Index: 0, ObligationID: "O-1", Outcome: "INCONCLUSIVE", Finding: " could not run it "},
		{Part: "verdict", Group: 0, Index: 1, ObligationID: "O-2", Outcome: "SATISFIED", Finding: "dropped on Kept"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if r := got.Verdicts[0].Obligations[0].Reason; r != "could not run it" {
		t.Fatalf("reason = %q", r)
	}
	if r := got.Verdicts[0].Obligations[1].Reason; r != "" {
		t.Fatalf("a Kept promise kept a reason: %q", r)
	}
	if _, err := applyDecisions(d, "kamisrini", []reviewDecision{{Part: "verdict", Group: 0, Index: 0, ObligationID: "O-1", Outcome: "INCONCLUSIVE", Finding: "a\nb"}}); err == nil {
		t.Fatal("a two-line reason was accepted")
	}
	// Leftover text in the Why box of a Kept promise is dropped, never refused (code review L6).
	if _, err := applyDecisions(d, "kamisrini", []reviewDecision{{Part: "verdict", Group: 0, Index: 1, ObligationID: "O-2", Outcome: "SATISFIED", Finding: "a\nb"}}); err != nil {
		t.Fatalf("a Kept promise's leftover reason was refused: %v", err)
	}
	merged, err := mergeDecisions(d, got)
	if err != nil {
		t.Fatal(err)
	}
	if r := merged.Verdicts[0].Obligations[0].Reason; r != "could not run it" {
		t.Fatalf("merge lost the reason: %q", r)
	}
}

// CLI-INV-137: Changes lists every Not kept and Inconclusive promise with its reason, never "without
// marking a promise or line" when one is marked.
func TestNeedsWorkCausesListInconclusive(t *testing.T) {
	in := causeInput{Commit: strings.Repeat("c", 40), State: checkBlocked, Reason: "the reviewer recorded NEEDS_WORK (OV-cccccccccccc-1)", Status: "NEEDS_WORK",
		Promises: []promiseView{
			{ID: "O-1", State: promiseUnsure, Reviewer: "kamisrini", Why: "could not run the app"},
			{ID: "O-2", State: promiseNotKept, Reviewer: "kamisrini", Why: "uses <", Finding: "at most is vague"},
			{ID: "O-3", State: promiseProven, Reviewer: "kamisrini"},
		}}
	causes := changeCauses(in)
	var words []string
	for _, c := range causes {
		words = append(words, c.Words)
	}
	all := strings.Join(words, "\n")
	if strings.Contains(all, "without marking") {
		t.Fatalf("said nothing was marked:\n%s", all)
	}
	if len(causes) < 2 || causes[0].Kind != causeInconclusive || causes[0].Words != "Promise O-1 inconclusive: the reviewer could not confirm it: could not run the app (reviewed by kamisrini)." {
		t.Fatalf("first cause = %+v", causes[0])
	}
	if causes[1].Kind != causeNotKept || causes[1].Words != "Promise O-2 not kept: uses < (unclear: at most is vague) (reviewed by kamisrini)." {
		t.Fatalf("second cause = %+v", causes[1])
	}
	if c1Label(causes) != "Review asked for changes" {
		t.Fatalf("label = %q", c1Label(causes))
	}
}

// CLI-INV-138: the agent is told which promises were Inconclusive, and why.
func TestAgentNextInconclusive(t *testing.T) {
	sha := strings.Repeat("c", 40)
	rep := auditReport{Controls: []auditControl{{ID: "C1", Evidence: []auditEvidence{{Commit: sha, Text: checkBlocked + ": the reviewer recorded NEEDS_WORK"}}}}}
	promises := []promiseChange{{Change: "001-a", Promises: []promiseView{
		{ID: "O-1", State: promiseUnsure, Why: "could not run the app", Commits: []string{sha}},
		{ID: "O-2", State: promiseNotKept, Why: "uses <", Commits: []string{sha}},
	}}}
	ans := agentNext(rep, promises, "sdd:001-a")
	var sawUnsure, sawNotKept bool
	for _, s := range ans.Next {
		if s.Do == "fix_or_make_checkable" && s.Why == "O-1 was reviewed as inconclusive: the reviewer could not confirm it: could not run the app" {
			sawUnsure = true
		}
		if s.Do == "fix_code" && s.Why == "O-2 was reviewed as not kept: uses <" {
			sawNotKept = true
		}
	}
	if !sawUnsure || !sawNotKept {
		t.Fatalf("next = %+v", ans.Next)
	}
	if ans.Change == nil || ans.Change.Promises[0].Why != "could not run the app" {
		t.Fatalf("the answer's promise carries no why: %+v", ans.Change)
	}
}

// CLI-INV-139: a NO REVIEW commit covered by a whole-change review that does not pass says so, in
// place of "Not reviewed yet"; the change's step comes from the covering commit; Now and the agent
// offer no review of it.
func TestCoveredByFailingReview(t *testing.T) {
	early, c := strings.Repeat("a", 40), strings.Repeat("c", 40)
	note := "; FIXFWD-" + c[:12] + ".json fixes nothing forward: " + c[:12] + " itself does not pass"
	in := causeInput{Commit: early, State: checkNoReview, Reason: "no verdict" + note, CoverCommit: c[:12], CoverStatus: "NEEDS_WORK"}
	causes := changeCauses(in)
	if len(causes) != 1 || causes[0].Kind != causeCoveredNeedsWork || !strings.Contains(causes[0].Words, "which needs work") {
		t.Fatalf("causes = %+v", causes)
	}
	if c1Label(causes) != "Covered by a review that needs work" {
		t.Fatalf("label = %q", c1Label(causes))
	}
	in.CoverStatus = ""
	if got := changeCauses(in); got[0].Kind != causeCoveredNotPassing || !strings.Contains(got[0].Words, "does not pass yet") {
		t.Fatalf("not-passing words = %+v", got[0])
	}
	plain := changeCauses(causeInput{Commit: early, State: checkNoReview, Reason: "no verdict"})
	if plain[0].Kind != causeNoReview {
		t.Fatalf("an uncovered commit lost its no-review cause: %+v", plain)
	}
	// nextStep: the covering commit's fix step, not "Review this" for the covered one.
	in.CoverStatus = "NEEDS_WORK"
	commits := []stepCommit{
		{Commit: auditCommit{Commit: early, Author: "dev"}, State: checkNoReview, Causes: changeCauses(in)},
		{Commit: auditCommit{Commit: c, Author: "dev"}, State: checkBlocked, Causes: []blockCause{{Kind: causeInconclusive, Words: "Promise O-1 inconclusive"}}},
	}
	step := nextStep("001-a", commits, nil, []string{"owner"}, stepViewer{Name: "kamisrini", Usable: true}, stepPeriod{})
	if step.Action == "Review this" || !strings.HasPrefix(step.Words, "Fix it in a new commit") {
		t.Fatalf("step = %+v", step)
	}
	// The agent: no hand-off for the covered commit.
	rep := auditReport{Controls: []auditControl{{ID: "C1", Evidence: []auditEvidence{
		{Commit: early, Text: checkNoReview + ": no verdict" + note},
		{Commit: c, Text: checkBlocked + ": the reviewer recorded NEEDS_WORK"},
	}}}}
	ans := agentNext(rep, []promiseChange{{Change: "001-a", Promises: []promiseView{{ID: "O-1", State: promiseUnsure, Commits: []string{early, c}}}}}, "sdd:001-a")
	for _, b := range ans.Blocking {
		if b.Commit == early {
			t.Fatalf("the covered commit is a blocking review: %+v", ans.Blocking)
		}
	}
	for _, s := range ans.Next {
		if s.Do == "hand_off" {
			t.Fatalf("a hand-off for the covered commit: %+v", ans.Next)
		}
	}
	if got := coveredCommits(rep); got[early] != c[:12] || len(got) != 1 {
		t.Fatalf("coveredCommits = %v", got)
	}
}

// CLI-INV-139 (code review M1): a commit is covered only while every FIXFWD note on it is such a
// refusal and the covering commit itself is not PASS or FIXED FORWARD; the newest covering commit is
// named. A commit a later passing review left out needs its own review again, and the agent is never
// told "done" while it waits.
func TestCoveredCommitsWithdrawn(t *testing.T) {
	a, c, d := strings.Repeat("a", 40), strings.Repeat("c", 40), strings.Repeat("d", 40)
	refused := func(x string) string {
		return "; FIXFWD-" + x[:12] + ".json fixes nothing forward: " + x[:12] + " itself does not pass"
	}
	report := func(aText, cText, dText string) auditReport {
		return auditReport{Commits: []auditCommit{{Commit: a}, {Commit: c}, {Commit: d}}, Controls: []auditControl{{ID: "C1", Evidence: []auditEvidence{
			{Commit: a, Text: aText}, {Commit: c, Text: cText}, {Commit: d, Text: dText}}}}}
	}
	// Two failing whole-change reviews: the newest (d) is named.
	two := report(checkNoReview+": no verdict"+refused(c)+refused(d), checkNoReview+": no verdict"+refused(d), checkBlocked+": the reviewer recorded NEEDS_WORK")
	if got := coveredCommits(two); got[a] != d[:12] {
		t.Fatalf("newest covering commit = %v", got)
	}
	// D passed from a base after A, leaving it out; C is FIXED FORWARD: A needs its own review.
	left := report(checkNoReview+": no verdict"+refused(c)+"; FIXFWD-"+d[:12]+".json does not list it (its base "+strings.Repeat("e", 12)+" is not before it)",
		checkFixedForward+": fixed forward by "+d[:12]+" (review of the whole change)", checkPass+": sdd:001-a")
	if got := coveredCommits(left); len(got) != 0 {
		t.Fatalf("a commit a passing review left out is covered: %v", got)
	}
	// The covering commit fixed forward by a later review: the refusal note alone no longer covers.
	fixed := report(checkNoReview+": no verdict"+refused(c), checkFixedForward+": fixed forward by "+d[:12]+" (review of the whole change)", checkPass+": sdd:001-a")
	if got := coveredCommits(fixed); len(got) != 0 {
		t.Fatalf("covered by a commit since fixed forward: %v", got)
	}
	ans := agentNext(left, []promiseChange{{Change: "001-a", Promises: []promiseView{{ID: "O-1", State: promiseProven, Commits: []string{a, c, d}}}}}, "sdd:001-a")
	for _, s := range ans.Next {
		if s.Do == "done" {
			t.Fatalf("the agent is told done while %s waits for review: %+v", a[:12], ans.Next)
		}
	}
	if len(ans.Blocking) != 1 || ans.Blocking[0].Commit != a {
		t.Fatalf("blocking = %+v", ans.Blocking)
	}
}

// CLI-INV-139: the Review bench does not queue a commit covered by a whole-change review that does
// not pass; it lists it under "Needs a new commit" with a link to its change.
func TestBenchListsCoveredCommitApart(t *testing.T) {
	f := newFuncFixture(t)
	for i, e := range f.rep.Controls[0].Evidence {
		if e.Commit == f.nr {
			f.rep.Controls[0].Evidence[i].Text = "NO REVIEW: no verdict; FIXFWD-" + f.nw[:12] + ".json fixes nothing forward: " + f.nw[:12] + " itself does not pass"
		}
	}
	code, page := f.get(t, uiLink(f.base, "/review"))
	if code != 200 {
		t.Fatalf("bench: %d\n%s", code, page)
	}
	if strings.Contains(page, uiLinkHTML(f.base, "/review", "commit", f.nr)) {
		t.Fatal("the covered commit is offered for review")
	}
	i := strings.Index(page, "<h2>Needs a new commit</h2>")
	if i < 0 || !strings.Contains(page[i:], "<code>"+f.nr[:12]+"</code>") || !strings.Contains(page[i:], "Covered by the review of the whole change at "+f.nw[:12]) {
		t.Fatalf("no Needs a new commit entry:\n%s", page)
	}
}

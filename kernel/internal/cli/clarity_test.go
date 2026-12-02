package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	connectorintent "github.com/kamisrini/proofbound/kernel/internal/connector/intent"
)

// readDraftJSON reads sha's local draft.
func readDraftJSON(t *testing.T, root, sha string) draftFile {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(draftDir(root, sha), "draft.json"))
	if err != nil {
		t.Fatal(err)
	}
	var d draftFile
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	return d
}

// TestClarityAskedOncePerRevision is CLI-INV-111 end to end: A's review asks the spec's clarity and
// alice seals it VERIFIABLE; B, a later commit claiming the same unchanged spec, is not asked again,
// seals with verdicts only and passes `check`, and its spec owner may not seal it; a whole-change
// review covering W (by alice) carries nothing; a deleted record carries nothing; W, written by
// alice, is asked again (her review is not independent of W).
func TestClarityAskedOncePerRevision(t *testing.T) {
	ctx := context.Background()
	f, x := ffSmall(t)
	r := f.root
	fixtureWrite(t, r, "src/f.sh", []byte("keep\nL\nA\n"))
	a := ffCommit(t, r, "owner-a", "A\n\nIntent: sdd:001-export")
	ffSlots <- struct{}{}
	defer func() { <-ffSlots }()
	ledger := openFixtureLedger(t)
	defer func() { _ = ledger.Close() }()
	syncFixture(t, r, ledger)
	if out, err := ffDraft(t, r, ledger, a, "", ffDecide("alice", "SATISFIED", "accept")); err != nil {
		t.Fatalf("draft A: %v\n%s", err, out)
	}
	if d := readDraftJSON(t, r, a); len(d.Reviews) != 1 || len(d.ClarityReviewed) != 0 {
		t.Fatalf("A's draft must ask the clarity review: %d reviews, %d carried", len(d.Reviews), len(d.ClarityReviewed))
	}
	if out, err := f.ffSeal(t, ledger, a, "alice"); err != nil {
		t.Fatalf("seal A: %v\n%s", err, out)
	}
	ffCommit(t, r, "alice", "review A")

	fixtureWrite(t, r, "src/f.sh", []byte("keep\nL\nA\nB\n"))
	b := ffCommit(t, r, "owner-a", "B\n\nIntent: sdd:001-export")
	syncFixture(t, r, ledger)
	out, err := ffDraft(t, r, ledger, b, "", ffDecide("alice", "SATISFIED", "accept"))
	if err != nil {
		t.Fatalf("draft B: %v\n%s", err, out)
	}
	d := readDraftJSON(t, r, b)
	if len(d.Reviews) != 0 || len(d.ClarityReviewed) != 1 || d.ClarityBase == "" {
		t.Fatalf("B's draft: %d reviews, carried %+v, base %q; want the clarity review carried", len(d.Reviews), d.ClarityReviewed, d.ClarityBase)
	}
	if !strings.Contains(out, "already reviewed (docs/verification/verdicts/") || !strings.Contains(out, "by alice); not asked again.") {
		t.Fatalf("review draft does not say it:\n%s", out)
	}
	// The spec owner may not seal it, carried or not (code review H1).
	setReviewer := func(name string) {
		t.Helper()
		path := filepath.Join(draftDir(r, b), "draft.json")
		raw, _ := os.ReadFile(path)
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		m["declared_reviewer"] = name
		edited, _ := json.Marshal(m)
		if err := os.WriteFile(path, edited, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if owners := draftOwners(d); !containsString(owners, "project-owner") {
		t.Fatalf("a carried revision's owner is missing from the owners: %v", owners)
	}
	setReviewer("project-owner")
	if out, err := f.ffSeal(t, ledger, b, "alice"); err == nil || !strings.Contains(err.Error(), "declared owner") {
		t.Fatalf("the spec owner sealed a carried draft: %v\n%s", err, out)
	}
	setReviewer("alice")
	if out, err := f.ffSeal(t, ledger, b, "alice"); err != nil {
		t.Fatalf("seal B: %v\n%s", err, out)
	}
	if names := ffGit(t, r, "alice", "status", "--porcelain", "--", "docs/verification/verdicts/"); strings.Contains(names, "RR-") {
		t.Fatalf("B's seal wrote a requirement review again:\n%s", names)
	}
	ffCommit(t, r, "alice", "review B")
	syncFixture(t, r, ledger)
	var check bytes.Buffer
	_ = checkRange(ctx, r, ledger, x, false, false, &check)
	if !strings.Contains(check.String(), ffLine(b, "sdd:001-export", checkPass)) {
		t.Fatalf("check after B's carried review:\n%s", check.String())
	}

	// A review of the whole change: the earlier reviewer wrote a covered commit, so nothing carries
	// (spec §2, H1); without the covered commit's roles it would.
	fixtureWrite(t, r, "src/f.sh", []byte("keep\nL\nA\nB\nW\n"))
	w := ffCommit(t, r, "alice", "W\n\nIntent: sdd:001-export")
	fixtureWrite(t, r, "src/f.sh", []byte("keep\nL\nA\nB\nW\nL2\n"))
	l := ffCommit(t, r, "owner-a", "L\n\nIntent: sdd:001-export")
	syncFixture(t, r, ledger)
	if got, err := carriedClarity(ctx, r, ledger, l, x, nil); err != nil || len(got) != 1 {
		t.Fatalf("L alone: %v %v, want carried", got, err)
	}
	if got, err := carriedClarity(ctx, r, ledger, l, x, []string{w}); err != nil || len(got) != 0 {
		t.Fatalf("L covering W (by alice): %v %v, want asked", got, err)
	}
	// The earlier review's record deleted at HEAD: asked.
	rr := strings.TrimSpace(ffGit(t, r, "alice", "ls-files", "docs/verification/verdicts/"))
	for _, p := range strings.Fields(rr) {
		if strings.Contains(p, "/RR-") {
			ffGit(t, r, "alice", "rm", "-q", p)
		}
	}
	ffCommit(t, r, "alice", "drop the clarity review")
	syncFixture(t, r, ledger)
	if got, err := carriedClarity(ctx, r, ledger, l, x, nil); err != nil || len(got) != 0 {
		t.Fatalf("record deleted: %v %v, want asked", got, err)
	}
	ffGit(t, r, "alice", "revert", "--no-edit", "HEAD")
	syncFixture(t, r, ledger)

		// W by alice: her review of A is not independent of W, so W is asked in full.
	if got, err := carriedClarity(ctx, r, ledger, w, x, nil); err != nil || len(got) != 0 {
		t.Fatalf("W (by the earlier reviewer): %v %v, want asked", got, err)
	}
}

func clarityReq(id, sha string) connectorintent.Reference {
	return connectorintent.Reference{RecordKind: "requirement", Source: "intent.sdd", RecordID: id, ArtifactSHA256: sha, Relation: "reviews"}
}

// TestSealCarryIsAsymmetric is CLI-INV-111's seal rule (spec §2, M1, N3): a revision the draft asks
// is sealed as asked even when it carries; a revision the draft dropped is dropped only while it still
// carries; clarity_reviewed comes from the truth.
func TestSealCarryIsAsymmetric(t *testing.T) {
	r1, r2 := clarityReq("BR-one", "1111"), clarityReq("BR-two", "2222")
	review := func(ref connectorintent.Reference, outcome string) draftReview {
		return draftReview{Requirement: ref, Obligations: []draftReviewObligation{{ObligationID: "FR-001", Outcome: outcome}}}
	}
	truth := draftFile{Commit: strings.Repeat("c", 40), Reviews: []draftReview{review(r1, ""), review(r2, "")}, Verdicts: []draftVerdict{}}
	carried := map[string][]clarityRecord{clarityKey("BR-two", "2222"): {{Path: "docs/verification/verdicts/RR-x.md", Reviewer: "alice"}}}
	rec := carried[clarityKey("BR-two", "2222")]

	// The draft dropped BR-two and it still carries: sealed without it.
	edited := draftFile{Commit: truth.Commit, ClarityBase: strings.Repeat("b", 40), Reviews: []draftReview{review(r1, "VERIFIABLE")},
		ClarityReviewed: []clarityCarried{{RequirementID: "BR-two", ArtifactSHA256: "2222", Records: rec}}}
	got, err := mergeDecisions(carryAsked(truth, edited, carried), edited)
	if err != nil || len(got.Reviews) != 1 || got.Reviews[0].Requirement.RecordID != "BR-one" || len(got.ClarityReviewed) != 1 {
		t.Fatalf("dropped and still carried: %+v %v", got.Reviews, err)
	}
	// It no longer carries: refused, naming it.
	if _, err := mergeDecisions(carryAsked(truth, edited, nil), edited); err == nil || !strings.Contains(err.Error(), "earlier clarity review of BR-two no longer counts") {
		t.Fatalf("dropped, no longer carried: %v", err)
	}
	// The draft asks BR-two although it carries (made before HEAD moved): sealed as asked.
	asked := draftFile{Commit: truth.Commit, ClarityBase: edited.ClarityBase, Reviews: []draftReview{review(r1, "VERIFIABLE"), review(r2, "VERIFIABLE")}}
	if got, err := mergeDecisions(carryAsked(truth, asked, carried), asked); err != nil || len(got.Reviews) != 2 || len(got.ClarityReviewed) != 0 {
		t.Fatalf("asked although carried: %d reviews %v", len(got.Reviews), err)
	}
	// An edited draft claiming a carry the truth does not have changes nothing.
	forged := edited
	forged.ClarityReviewed = append(forged.ClarityReviewed, clarityCarried{RequirementID: "BR-one", ArtifactSHA256: "1111"})
	forged.Reviews = nil
	if _, err := mergeDecisions(carryAsked(truth, forged, carried), forged); err == nil {
		t.Fatal("a forged carry of BR-one sealed without its review")
	}
}

// TestBenchDecisionsBindTheirRequirement is spec §2 Bench (M3, N1).
func TestBenchDecisionsBindTheirRequirement(t *testing.T) {
	r1 := clarityReq("BR-one", "1111")
	d := draftFile{Commit: strings.Repeat("c", 40),
		Reviews:         []draftReview{{Requirement: r1, Obligations: []draftReviewObligation{{ObligationID: "FR-001"}}}},
		ClarityReviewed: []clarityCarried{{RequirementID: "BR-two", ArtifactSHA256: "2222"}}}
	// The page had BR-two first: group 1 now names BR-one, bound by requirement, not by position.
	got, err := applyDecisions(d, "alice", []reviewDecision{
		{Part: "review", Group: 0, Index: 0, ObligationID: "FR-001", Outcome: "AMBIGUOUS", RequirementID: "BR-two", RequirementSHA: "2222"},
		{Part: "review", Group: 1, Index: 0, ObligationID: "FR-001", Outcome: "VERIFIABLE", RequirementID: "BR-one", RequirementSHA: "1111"},
	})
	if err != nil || got.Reviews[0].Obligations[0].Outcome != "VERIFIABLE" {
		t.Fatalf("a carried revision's decision must be set aside and BR-one's kept: %+v %v", got.Reviews, err)
	}
	if _, err := applyDecisions(d, "alice", []reviewDecision{{Part: "review", Group: 0, Index: 0, ObligationID: "FR-001", Outcome: "VERIFIABLE", RequirementID: "BR-three", RequirementSHA: "3333"}}); err == nil || !strings.Contains(err.Error(), "reload") {
		t.Fatalf("a revision neither asked nor carried: %v", err)
	}
}

// TestBenchCarryNeverOpensAStoreForAStub: a view not from the store's compute (a test's stub has no
// prefetched carries) never calls the carry, which would start embedded Postgres on the default port
// that the gate's other packages use in parallel (the a030a1d gate's sdd failures).
func TestBenchCarryNeverOpensAStoreForAStub(t *testing.T) {
	s := &uiServer{root: t.TempDir()}
	s.carry = func(context.Context, string, string, []string) (map[string][]clarityRecord, error) {
		t.Fatal("the carry ran for a stubbed view")
		return nil, nil
	}
	d := draftFile{Commit: strings.Repeat("c", 40), Reviews: []draftReview{{}}}
	got, err := s.benchCarry(context.Background(), uiView{Report: auditReport{Base: strings.Repeat("b", 40)}}, reviewUnit{}, d)
	if err != nil || len(got.Reviews) != 1 {
		t.Fatalf("%+v %v", got, err)
	}
}

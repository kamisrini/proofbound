package cli

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kamisrini/proofbound/kernel/internal/connector/git/gitcmd"
	connectorintent "github.com/kamisrini/proofbound/kernel/internal/connector/intent"
	"github.com/kamisrini/proofbound/kernel/internal/connector/intent/sdd"
	"github.com/kamisrini/proofbound/kernel/internal/connector/reviews"
	"github.com/kamisrini/proofbound/kernel/internal/store"
	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// CLI-INV-209 (P17 code review): a declared signer who knows that check blocks a claim signs a warranty
// that leaves the reason out, calls the claim VALID in the index and signs the folder again. Each case
// first shows that the honest dossier is INTACT and calls the claim something else, and that the
// warranty alone verifies, so only the dossier's own check can refuse it.

// forgeClaim is dir with sha's index entry raised to VALID over a warranty of body.
func forgeClaim(t *testing.T, root, dir, sha string, body pbwarranty.Body, key ed25519.PrivateKey, by string) string {
	t.Helper()
	body.IssuedAt, body.Issuer = "2026-12-15T00:00:00Z", by
	data, err := pbwarranty.Sign(body, key)
	if err != nil {
		t.Fatal(err)
	}
	f, err := pbwarranty.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := verifyWarranty(context.Background(), f, root, ""); err != nil {
		t.Fatalf("calibration: the warranty alone must verify: %v", err)
	}
	return altered(t, dir, key, by, func(m map[string][]byte) {
		name, sum := "warranty-"+sha[:12]+".json", sha256.Sum256(data)
		m[name] = data
		editJSON(t, m, "index.json", func(ix map[string]any) {
			e := indexEntry(t, ix, sha)
			if e["state"] != checkBlocked {
				t.Fatalf("calibration: the honest entry is %v", e)
			}
			e["state"], e["file"], e["file_sha256"] = bundleValid, name, hex.EncodeToString(sum[:])
			delete(e, "reason")
		})
	}, nil)
}

// forgedBody is the warranty body of sha as export would build it, before anything is left out.
func forgedBody(t *testing.T, root string, ledger *store.Store, sha string) pbwarranty.Body {
	t.Helper()
	ctx := context.Background()
	body, err := warrantyBody(ctx, ledger, sha)
	if err != nil {
		t.Fatal(err)
	}
	body.Reviews = reviewsAtHead(ctx, root, body.Reviews)
	if body.ChangeName, err = claimedChange(ctx, root, sha); err != nil {
		t.Fatal(err)
	}
	return body
}

func acceptableOnly(vs []reviews.ObligationVerdict) []reviews.ObligationVerdict {
	var out []reviews.ObligationVerdict
	for _, v := range vs {
		if v.Status == "ACCEPTABLE" {
			out = append(out, v)
		}
	}
	return out
}

func mustVerifyDossier(t *testing.T, name, dir, repo string, code int, want string) {
	t.Helper()
	if out, got := dossierVerifyOut(t, dir, repo, ""); got != code || !strings.Contains(out, want) {
		t.Errorf("%s: exit %d, want %d with %q\n%s", name, got, code, want, out)
	}
}

func TestDossierLeftOutRejection(t *testing.T) {
	ffSlots <- struct{}{}
	defer func() { <-ffSlots }()
	f := newDossierFix(t)
	x := f.reviewed(t, "dev", "001-export", "src/f.sh", "alice")
	syncFixture(t, f.root, f.ledger)
	v := forgedBody(t, f.root, f.ledger, x).Verdicts[0]
	v.Obligations = append([]reviews.ObligationOutcome{}, v.Obligations...)
	path := verdictsDir + "OV-" + x[:12] + "-2.md"
	data, err := sealArtifact(path, func(d string) any {
		v.VerdictID, v.Status, v.DeclaredReviewer, v.ArtifactPath, v.ArtifactSHA256 = "OV-"+x[:12]+"-2", "NEEDS_WORK", "carol", path, d
		v.Obligations[0].Outcome = "NOT_SATISFIED"
		return v
	}, func(data []byte) error { _, err := reviews.ParseObligationVerdict(path, data); return err }, x, "carol")
	if err != nil {
		t.Fatal(err)
	}
	fixtureWrite(t, f.root, path, data)
	fixtureWrite(t, f.root, path+".sig", []byte(pbwarranty.SignArtifact(data, f.keys["carol"])))
	ffCommit(t, f.root, "carol", "carol rejects it")
	dir, _, _ := f.build(t, "owner-a", f.base, nil)
	mustVerifyDossier(t, "honest", dir, f.root, 0, "0 of 1 claims verified")
	body := forgedBody(t, f.root, f.ledger, x)
	if body.Verdicts = acceptableOnly(body.Verdicts); len(body.Verdicts) != 1 {
		t.Fatalf("calibration: %d acceptable verdicts", len(body.Verdicts))
	}
	mustVerifyDossier(t, "carol's rejection left out", forgeClaim(t, f.root, dir, x, body, f.keys["owner-a"], "owner-a"), f.root, 1, "by carol (NEEDS_WORK) rejects this commit")
}

func TestDossierAcceptanceRequired(t *testing.T) {
	ffSlots <- struct{}{}
	defer func() { <-ffSlots }()
	f := newDossierFix(t)
	f.newKey(t, "project-owner")
	fixtureWrite(t, f.root, pbwarranty.KeysDir+"/project-owner.pub", []byte(f.pub("project-owner")))
	fixtureWrite(t, f.root, acceptanceConfigPath, []byte(`{"specs":{"001-export":"required"}}`+"\n"))
	base := ffCommit(t, f.root, "owner-a", "require acceptance")
	x := f.reviewed(t, "dev", "001-export", "src/f.sh", "alice")
	dir, _, _ := f.build(t, "owner-a", base, nil)
	mustVerifyDossier(t, "honest, not accepted", dir, f.root, 0, "0 of 1 claims verified")
	mustVerifyDossier(t, "the missing acceptance left out", forgeClaim(t, f.root, dir, x, forgedBody(t, f.root, f.ledger, x), f.keys["owner-a"], "owner-a"), f.root, 1, "needs its spec owner's acceptance: acceptance missing")
	// Accepted by its owner, the same claim is verified.
	accSign(t, f.ffFixture, f.ledger, x, "001-export", "project-owner", func(accTarget) (string, string) { return accAccepted, "" })
	dir, out, code := f.build(t, "owner-a", base, nil)
	if code != 0 {
		t.Fatalf("accepted: exit %d\n%s", code, out)
	}
	mustVerifyDossier(t, "honest, accepted", dir, f.root, 0, "1 of 1 claims verified")
}

func TestDossierTwoClaims(t *testing.T) {
	ffSlots <- struct{}{}
	defer func() { <-ffSlots }()
	ctx := context.Background()
	f := newDossierFix(t)
	fixtureWrite(t, f.root, "src/f.sh", []byte("two\n"))
	x := ffCommit(t, f.root, "dev", "two in one\n\nIntent: sdd:001-export\nIntent: sdd:002-import")
	syncFixture(t, f.root, f.ledger)
	if out, err := ffDraft(t, f.root, f.ledger, x, "", ffDecide("alice", "SATISFIED", "accept")); err != nil {
		t.Fatalf("draft: %v\n%s", err, out)
	}
	if out, err := f.ffSeal(t, f.ledger, x, "alice"); err != nil {
		t.Fatalf("seal: %v\n%s", err, out)
	}
	git, err := gitcmd.New(f.root)
	if err != nil {
		t.Fatal(err)
	}
	reader, err := sdd.NewGitReader(git)
	if err != nil {
		t.Fatal(err)
	}
	provider, err := sdd.New(reader, time.Unix(1, 0).UTC())
	if err != nil {
		t.Fatal(err)
	}
	change, requirements, err := provider.StateRecords(ctx, x, "001-export")
	if err != nil {
		t.Fatal(err)
	}
	body := pbwarranty.Body{Schema: pbwarranty.Schema, Commit: x, ChangeName: "001-export", Requirements: []connectorintent.Requirement{}, Reviews: []reviews.RequirementReview{}, Verdicts: []reviews.ObligationVerdict{}}
	if err := json.Unmarshal(change.Payload, &body.ChangeIntent); err != nil {
		t.Fatal(err)
	}
	for _, q := range requirements {
		var r connectorintent.Requirement
		if err := json.Unmarshal(q.Payload, &r); err != nil {
			t.Fatal(err)
		}
		body.Requirements = append(body.Requirements, r)
	}
	files, _ := filepath.Glob(filepath.Join(f.root, verdictsDir, "*.md"))
	for _, p := range files { // alice reviewed only the first change
		rel := verdictsDir + filepath.Base(p)
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "002-import") {
			_, _ = os.Remove(p), os.Remove(p+".sig")
			continue
		}
		if v, err := reviews.ParseObligationVerdict(rel, data); err == nil {
			body.Verdicts = append(body.Verdicts, v)
		} else if r, err := reviews.ParseRequirementReview(rel, data); err == nil {
			body.Reviews = append(body.Reviews, r)
		}
	}
	ffCommit(t, f.root, "alice", "review the first change only")
	dir, _, _ := f.build(t, "owner-a", f.base, nil)
	mustVerifyDossier(t, "honest", dir, f.root, 0, "0 of 1 claims verified")
	mustVerifyDossier(t, "the second claim left out", forgeClaim(t, f.root, dir, x, body, f.keys["owner-a"], "owner-a"), f.root, 1, "not everything its commit claims")
}

// A machine's verdict: counted as one on the page and by verify, refused when its key came late, and
// no cover for a person's later rejection.
func TestDossierFastLane(t *testing.T) {
	ctx := context.Background()
	f := newFlowFix(t, 0)
	f.sealed(f.x)
	df := &dossierFix{ffFixture: &ffFixture{root: f.root, keyPaths: f.keyFile, keys: f.keys}, ledger: f.ledger}
	dir, _, _ := df.build(t, "alice", f.m0, nil)
	page, _ := os.ReadFile(filepath.Join(dir, dossierPageFile))
	if !strings.Contains(string(page), "1 of 1: 1 with a fast-lane verifier (a program, not a person)") {
		t.Errorf("the page does not say a program reviewed it:\n%.900s", page)
	}
	mustVerifyDossier(t, "fast lane", dir, f.root, 0, "1 warranty(ies) rest on a fast-lane")

	raw, err := os.ReadFile(filepath.Join(dir, "warranty-"+f.x[:12]+".json"))
	if err != nil {
		t.Fatal(err)
	}
	w, err := pbwarranty.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	sr, err := newSignedRange(ctx, f.root, f.m0)
	if err != nil {
		t.Fatal(err)
	}
	if machine, why := sr.warrantyReviewReason(ctx, w.Body); !machine || why != "" {
		t.Fatalf("control: %v %q", machine, why)
	}
	delete(sr.baseKeys, "fl-gpt")
	if _, why := sr.warrantyReviewReason(ctx, w.Body); !strings.Contains(why, "verifier key not declared at the base: fl-gpt") {
		t.Errorf("a verifier's key the range declared: %q", why)
	}

	f.review(f.x, "bob", "NOT_SATISFIED")
	dir, _, _ = df.build(t, "alice", f.m0, nil)
	mustVerifyDossier(t, "honest, rejected by bob", dir, f.root, 0, "0 of 1 claims verified")
	body := w.Body
	mustVerifyDossier(t, "bob's rejection left out", forgeClaim(t, f.root, dir, f.x, body, f.keys["alice"], "alice"), f.root, 1, "by bob (NEEDS_WORK) rejects this commit")
}

// The page, the control and verify agree that a behavior lock, not a person, accepted the change.
func TestDossierLock(t *testing.T) {
	lf := newLockFix(t, nil)
	x := lf.rewrite(lockFaithful)
	lf.sealLock(x)
	df := &dossierFix{ffFixture: &ffFixture{root: lf.root, keyPaths: lf.keyFile, keys: lf.keys}, ledger: lf.ledger}
	dir, _, _ := df.build(t, "alice", lf.m0, nil)
	page, _ := os.ReadFile(filepath.Join(dir, dossierPageFile))
	for _, want := range []string{"1 of 1: 1 with a behavior lock (no person read the code)", "| 1 by a behavior lock, 0 by a person,"} {
		if !strings.Contains(string(page), want) {
			t.Errorf("the page lacks %q", want)
		}
	}
	mustVerifyDossier(t, "lock", dir, lf.root, 0, "1 of 1 claims verified")
}

// CLI-INV-205, 208: a VALID claim not kept in production is no evidence; a fixed-forward one, which no
// control counted, takes nothing from the others.
func TestDossierBrokenClaims(t *testing.T) {
	a, b := strings.Repeat("1", 40), strings.Repeat("2", 40)
	rep := dossierReport(map[string]string{"C1": auditHeld, "C2": auditHeld, "C3": auditHeld}, map[string]int{"C1": 1, "C2": 1, "C3": 1})
	state := func(brokenState string) string {
		ix := bundleIndex{Entries: []bundleEntry{{Commit: a, State: checkNoReview}, {Commit: b, State: brokenState}}}
		if brokenState == bundleValid {
			ix.Entries = ix.Entries[1:]
		}
		d, err := dossierContent(rep, ix, nil, "ai-act", []dossierBroken{{Commit: b, Reason: "x"}})
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range d.Points {
			if p.Ref == "Art. 17(1)(c)" {
				return p.State
			}
		}
		return ""
	}
	if got := state(bundleValid); got != pointNone {
		t.Errorf("the only claim failed in production, and the point reads %q", got)
	}
	if got := state(checkFixedForward); got != pointEvidence {
		t.Errorf("a broken fixed-forward claim took another's evidence: %q", got)
	}
}

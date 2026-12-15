package cli

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// prodRecordIn writes one production record in f's repository, signed by signer, and commits it.
func (f *dossierFix) prodRecordIn(t *testing.T, signer string, args ...string) string {
	t.Helper()
	t.Setenv("PROOFBOUND_KEY", f.keyPaths[signer])
	a, ok := parseRecord(append([]string{"record"}, args...))
	if !ok {
		t.Fatalf("record %v does not parse", args)
	}
	var out bytes.Buffer
	if err := recordWrite(context.Background(), f.root, a, nil, &out); err != nil {
		t.Fatal(err)
	}
	ffCommit(t, f.root, signer, "record "+args[0])
	syncFixture(t, f.root, f.ledger)
	rel, _, _ := strings.Cut(strings.TrimPrefix(strings.SplitN(out.String(), "\n", 2)[0], "wrote "), ":")
	return strings.TrimSuffix(strings.TrimPrefix(rel, prodDir), ".json")
}

func (f *dossierFix) brokenInProd(t *testing.T, commit string) {
	t.Helper()
	oc := f.prodRecordIn(t, "carol", "outcome", "--kind", "incident", "--env", "production", "--deployed", commit, "--reason", "exports were empty")
	f.prodRecordIn(t, "carol", "attribution", oc, "--to", commit, "--reason", "its change broke the export")
}

func (f *dossierFix) bundled(t *testing.T) (bundleIndex, map[string][]byte) {
	t.Helper()
	t.Setenv("PROOFBOUND_KEY", f.keyPaths["owner-a"])
	ix, files, err := bundleCompute(context.Background(), f.root, f.ledger, f.base)
	if err != nil {
		t.Fatal(err)
	}
	return ix, files
}

func (f *dossierFix) checkStates(t *testing.T) map[string]checkLine {
	t.Helper()
	lines, err := classifiedRange(context.Background(), f.root, f.ledger, f.base)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]checkLine{}
	for _, l := range lines {
		out[l.commit] = l
	}
	return out
}

// TestProductionFixedForward: when the review that fixed an earlier commit forward is of a change that
// failed in production, check, the bundle, the bundle page and the dossier all say neither was kept
// (CLI-INV-173, code review of DEF-BUNDLE-PRODUCTION-001, H1).
func TestProductionFixedForward(t *testing.T) {
	f := newDossierFix(t)
	ctx := context.Background()
	fixtureWrite(t, f.root, "src/f.sh", []byte("keep\nL\nA\n"))
	a := ffCommit(t, f.root, "dev", "A\n\nIntent: sdd:001-export")
	fixtureWrite(t, f.root, "src/f.sh", []byte("keep\nL\nB\n"))
	b := ffCommit(t, f.root, "dev", "B\n\nIntent: sdd:001-export")
	syncFixture(t, f.root, f.ledger)
	if out, err := ffDraft(t, f.root, f.ledger, b, f.base, ffDecide("alice", "SATISFIED", "accept")); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if out, err := f.ffSeal(t, f.ledger, b, "alice"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	ffCommit(t, f.root, "alice", "review B")
	syncFixture(t, f.root, f.ledger)
	if ix, _ := f.bundled(t); bundleVerified(ix) != 2 {
		t.Fatalf("before the failure: %+v", ix.Entries)
	}
	f.brokenInProd(t, b)
	states := f.checkStates(t)
	for _, c := range []string{a, b} {
		if l := states[c]; l.state != checkBlocked || !strings.HasPrefix(l.reason, prodReasonPrefix) {
			t.Errorf("check on %s: %+v", c[:12], l)
		}
	}
	if why := states[a].reason; !strings.Contains(why, "fixed forward by "+b[:12]+", which was not kept: ") {
		t.Errorf("the covered commit's reason: %s", why)
	}
	ix, files := f.bundled(t)
	for _, e := range ix.Entries {
		if l := states[e.Commit]; e.State != l.state || e.Reason != l.reason || e.File != "" {
			t.Errorf("the bundle's entry %+v, and check says %+v", e, l)
		}
	}
	dir := t.TempDir()
	for name, data := range files {
		fixtureWrite(t, dir, name, data)
	}
	v, err := loadBundle(ctx, dir, "", f.root, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range v.Warranties {
		if w.Result == "ALTERED" {
			t.Errorf("an honest bundle reads altered: %+v", w)
		}
	}
	built, out, code := f.build(t, "owner-a", f.base, nil)
	if code != 3 || !strings.Contains(out, "0 of 2 claims verified") {
		t.Fatalf("build: exit %d\n%s", code, out)
	}
	fresh := filepath.Join(t.TempDir(), "fresh")
	ffGit(t, filepath.Dir(fresh), "owner-a", "clone", "-q", f.root, fresh)
	if out, code := dossierVerifyOut(t, built, fresh, ""); code != 0 || !strings.Contains(out, "2 reviewed claim(s) were not kept in production") {
		t.Fatalf("verify of an honest dossier: exit %d\n%s", code, out)
	}
}

// TestProductionFixReview: the review of a fix for a production failure is a review of that commit
// alone, in the bench and in `review draft` (with and without an earlier base): the failed commit
// passed its review, so a record covering it could never be warranted. Sealing it restores both (the
// same code review, H2).
func TestProductionFixReview(t *testing.T) {
	f := newDossierFix(t)
	ctx := context.Background()
	a := f.reviewed(t, "dev", "001-export", "src/a.sh", "alice")
	f.brokenInProd(t, a)
	fixtureWrite(t, f.root, "src/a.sh", []byte("fixed\n"))
	x := ffCommit(t, f.root, "dev", "fix\n\nIntent: sdd:001-export")
	syncFixture(t, f.root, f.ledger)

	rep, err := computeAudit(ctx, f.root, f.ledger, f.base)
	if err != nil {
		t.Fatal(err)
	}
	d := draftFile{Commit: x}
	if u, _, err := (&uiServer{root: f.root}).benchCoverage(ctx, uiView{Report: rep}, &d); err != nil || u.covering() || len(d.Covers) != 0 {
		t.Errorf("the bench would cover the failed commit: %+v %v", d.Covers, err)
	}
	if folds := queueFolds(ctx, f.root, rep); len(folds) != 0 {
		t.Errorf("the queue folds: %+v", folds)
	}
	if earlier, err := needsBase(ctx, f.root, f.ledger, x, a); err != nil || len(earlier) != 0 {
		t.Errorf("a base after the failed commit is refused: %v %v", earlier, err)
	}
	if out, err := ffDraft(t, f.root, f.ledger, x, f.base, ffDecide("alice", "SATISFIED", "accept")); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if out, err := f.ffSeal(t, f.ledger, x, "alice"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	ffCommit(t, f.root, "alice", "review the fix")
	syncFixture(t, f.root, f.ledger)
	for c, l := range f.checkStates(t) {
		if l.state != checkPass {
			t.Errorf("check on %s after the fix: %+v", c[:12], l)
		}
	}
	ix, _ := f.bundled(t)
	for _, e := range ix.Entries {
		if e.State != bundleValid {
			t.Errorf("the bundle after the fix: %+v", e)
		}
	}
}

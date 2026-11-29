package sdd_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// R3 slice 1 end to end (warranty SPEC W-INV-2, W-INV-5, W-INV-6): export is refused before the
// gate passes; after review it writes a warranty that verifies VALID against a fresh clone; a body
// re-signed by the declared key with a reworded obligation, an edited review artifact at HEAD, and
// a key removed at HEAD are each INVALID.
func TestWarrantyEndToEnd(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := &m3Tenant{t: t, root: t.TempDir()}
	gitIn(t, m.root, "init", "-q", "-b", "main")
	gitIn(t, m.root, "config", "user.name", "owner-a")
	m.mustRun("init", "speckit")
	if err := removeHooks(m.root); err != nil {
		t.Fatal(err)
	}
	m.write("specs/001-export/spec.md", "# Feature: Export\n\n- **FR-001**: System MUST export reports as CSV.\n- **SC-001**: An export of 10k rows completes in under 2 seconds.\n")
	m.write("specs/001-export/tasks.md", "- [ ] T001 Export CSV\n")
	m.declareReviewer() // the shared signed-review fixture: the reviewer's key is declared before x
	m.commit("specify 001-export")
	m.write("src/x", "one\n")
	x := m.commit("implement 001-export", "Intent: sdd:001-export")
	m.mustRun("keys", "init", "--name", "owner-a")
	gitIn(t, m.root, "add", "-A", "--", ".gitignore", ".proofbound/keys")
	m.commit("declare key")
	m.mustRun("sync", "all")
	m.mustRun("review", "draft", x)

	out := filepath.Join(t.TempDir(), "w.json")
	if code, msg := runCLI(t, m.root, "warranty", "export", x, "-o", out); code == 0 {
		t.Fatalf("export before review succeeded:\n%s", msg)
	}
	if _, err := os.Stat(out); err == nil {
		t.Fatal("a refused export wrote a file")
	}

	// MVP step 3 (A): the reviewer's own key is declared, so seal signs the review.
	m.review(x, "SATISFIED")
	m.commit("review x")
	m.mustRun("sync", "all")
	mustContain(t, m.mustRun("warranty", "export", x, "-o", out), "warranty ", "obligations=2")
	clone := filepath.Join(t.TempDir(), "clone")
	gitIn(t, filepath.Dir(clone), "clone", "-q", m.root, clone)
	verify := func(file, repo string) (int, string) {
		return runCLI(t, t.TempDir(), "warranty", "verify", file, "--repo", repo)
	}
	if code, msg := verify(out, clone); code != 0 || !strings.HasPrefix(msg, "VALID ") || !strings.Contains(msg, "reviewers=proofbound-reviewer:") {
		t.Fatalf("a fresh warranty did not verify: exit %d\n%s", code, msg)
	}

	// Re-signed by the declared key, with a reworded obligation: only the git re-derivation can
	// catch it (the signature and the rule both pass).
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	f, err := warranty.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	keyPath, _ := warranty.KeyPath()
	key, err := warranty.LoadKey(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	body := f.Body
	body.Requirements[0].Obligations[0].Statement = "System MUST export reports as CSV, eventually."
	forged, err := warranty.Sign(body, key)
	if err != nil {
		t.Fatal(err)
	}
	forgedPath := filepath.Join(t.TempDir(), "forged.json")
	if err := os.WriteFile(forgedPath, forged, 0o644); err != nil {
		t.Fatal(err)
	}
	if code, msg := verify(forgedPath, clone); code != 1 || !strings.Contains(msg, "requirements differ from the spec") {
		t.Fatalf("a re-signed reworded obligation: exit %d\n%s", code, msg)
	}

	// The evidence must stay in the repository: an edited review artifact at HEAD is INVALID.
	rr, _ := filepath.Glob(filepath.Join(clone, "docs", "verification", "verdicts", "RR-*.md"))
	if len(rr) != 1 {
		t.Fatalf("calibration: %d review artifacts", len(rr))
	}
	edited, _ := os.ReadFile(rr[0])
	if err := os.WriteFile(rr[0], []byte(strings.Replace(string(edited), "VERIFIABLE", "AMBIGUOUS", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, clone, "-c", "user.name=x", "-c", "user.email=x@example.invalid", "commit", "-qam", "edit review")
	if code, msg := verify(out, clone); code != 1 || !strings.Contains(msg, "artifact") {
		t.Fatalf("an edited review artifact: exit %d\n%s", code, msg)
	}
	gitIn(t, clone, "reset", "-q", "--hard", "HEAD~1")

	// The key must be declared at HEAD.
	gitIn(t, clone, "rm", "-q", "-r", ".proofbound/keys")
	gitIn(t, clone, "-c", "user.name=x", "-c", "user.email=x@example.invalid", "commit", "-qm", "drop key")
	if code, msg := verify(out, clone); code != 1 || !strings.Contains(msg, "key not declared") {
		t.Fatalf("a removed key: exit %d\n%s", code, msg)
	}
}

// MVP step 3 (B, CLI-INV-27), W-INV-2 amended by signed-reviews-spec §8 N2: an unsigned review no
// longer exports (the same reason `check` gives); once the review is signed it exports VALID, and
// `warranty cosign` is an extra signature on it: the exporter's key and a repeat are refused.
func TestWarrantyCosignEndToEnd(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("PROOFBOUND_KEY", "")
	m := &m3Tenant{t: t, root: t.TempDir()}
	gitIn(t, m.root, "init", "-q", "-b", "main")
	gitIn(t, m.root, "config", "user.name", "owner-a")
	m.mustRun("init", "speckit")
	if err := removeHooks(m.root); err != nil {
		t.Fatal(err)
	}
	m.write("specs/001-export/spec.md", "# Feature: Export\n\n- **FR-001**: System MUST export reports as CSV.\n")
	m.write("specs/001-export/tasks.md", "- [ ] T001 Export CSV\n")
	m.declareReviewer()
	m.commit("specify 001-export")
	m.write("src/x", "one\n")
	x := m.commit("implement 001-export", "Intent: sdd:001-export")
	m.mustRun("keys", "init", "--name", "owner-a")
	gitIn(t, m.root, "add", "-A", "--", ".gitignore", ".proofbound/keys")
	m.commit("declare key")
	m.mustRun("sync", "all")
	m.mustRun("review", "draft", x)
	m.review(x, "SATISFIED")
	// The review committed without its signatures: export refuses it, writing nothing.
	sigs, _ := filepath.Glob(filepath.Join(m.root, "docs", "verification", "verdicts", "*-"+x[:12]+"-1.md.sig"))
	if len(sigs) != 2 {
		t.Fatalf("calibration: %d review signatures", len(sigs))
	}
	kept := map[string][]byte{}
	for _, sig := range sigs {
		kept[sig], _ = os.ReadFile(sig)
		if err := os.Remove(sig); err != nil {
			t.Fatal(err)
		}
	}
	m.commit("review x, unsigned")
	m.mustRun("sync", "all")
	out := filepath.Join(t.TempDir(), "w.json")
	if code, msg := runCLI(t, m.root, "warranty", "export", x, "-o", out); code == 0 || !strings.Contains(msg, "warranty: review not signed: docs/verification/verdicts/") {
		t.Fatalf("an unsigned review exported: exit %d\n%s", code, msg)
	}
	if _, err := os.Stat(out); err == nil {
		t.Fatal("a refused export wrote a file")
	}
	for sig, data := range kept {
		m.write(strings.TrimPrefix(sig, m.root+string(filepath.Separator)), string(data))
	}
	m.commit("sign the review")
	m.mustRun("sync", "all")
	mustContain(t, m.mustRun("warranty", "export", x, "-o", out), "warranty ")
	if code, msg := runCLI(t, t.TempDir(), "warranty", "verify", out, "--repo", m.root); code != 0 || !strings.HasPrefix(msg, "VALID ") {
		t.Fatalf("a signed review: exit %d\n%s", code, msg)
	}
	// The exporter's own key is not a reviewer's.
	if code, msg := runCLI(t, m.root, "warranty", "cosign", out); code != 1 || !strings.Contains(msg, "not the declared key of a reviewer") {
		t.Fatalf("exporter cosign: exit %d\n%s", code, msg)
	}
	t.Setenv("PROOFBOUND_KEY", m.reviewerKey)
	cosigned := filepath.Join(t.TempDir(), "cosigned.json")
	mustContain(t, m.mustRun("warranty", "cosign", out, "-o", cosigned), "cosigned ", "reviewer=proofbound-reviewer", "now=VALID")
	clone := filepath.Join(t.TempDir(), "clone")
	gitIn(t, filepath.Dir(clone), "clone", "-q", m.root, clone)
	if code, msg := runCLI(t, t.TempDir(), "warranty", "verify", cosigned, "--repo", clone); code != 0 || !strings.Contains(msg, "reviewers=proofbound-reviewer:") {
		t.Fatalf("a cosigned warranty: exit %d\n%s", code, msg)
	}
	if code, msg := runCLI(t, m.root, "warranty", "cosign", cosigned); code != 1 || !strings.Contains(msg, "already cosigned") {
		t.Fatalf("repeat cosign: exit %d\n%s", code, msg)
	}
	before, _ := os.ReadFile(out)
	mustContain(t, m.mustRun("warranty", "cosign", out), "now=VALID") // in place
	after, _ := os.ReadFile(out)
	if string(before) == string(after) {
		t.Fatal("an in-place cosign left the file unchanged")
	}
}

// CLI-INV-64: a review sealed on a branch that was later abandoned stays in the local ledger, but a
// warranty cites only the requirement reviews committed at HEAD. The rejected first attempt's review
// must neither block the redo's export nor appear in its warranty.
func TestWarrantyIgnoresReviewsOffHead(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	m := &m3Tenant{t: t, root: t.TempDir()}
	gitIn(t, m.root, "init", "-q", "-b", "main")
	gitIn(t, m.root, "config", "user.name", "owner-a")
	m.mustRun("init", "speckit")
	if err := removeHooks(m.root); err != nil {
		t.Fatal(err)
	}
	m.mustRun("keys", "init", "--name", "owner-a")
	reviewerKey := filepath.Join(t.TempDir(), "reviewer-key")
	t.Setenv("PROOFBOUND_KEY", reviewerKey)
	m.mustRun("keys", "init", "--name", "proofbound-reviewer")
	t.Setenv("PROOFBOUND_KEY", "")
	gitIn(t, m.root, "add", "-A", "--", ".gitignore", ".proofbound/keys")
	m.write("specs/001-export/spec.md", "# Feature: Export\n\n- **FR-001**: System MUST export reports as CSV.\n")
	m.write("specs/001-export/tasks.md", "- [ ] T001 Export CSV\n")
	spec := m.commit("specify 001-export")
	seal := func(x, outcome string) {
		t.Setenv("PROOFBOUND_KEY", reviewerKey)
		defer t.Setenv("PROOFBOUND_KEY", "")
		m.mustRun("review", "draft", x)
		m.review(x, outcome)
	}

	// The first attempt is reviewed, found wanting, and abandoned.
	gitIn(t, m.root, "checkout", "-q", "-b", "first", spec)
	m.write("src/x", "one\n")
	first := m.commit("first attempt", "Intent: sdd:001-export")
	m.mustRun("sync", "all")
	seal(first, "NOT_SATISFIED")
	m.commit("review first")
	m.mustRun("sync", "all")

	// The redo starts again from the spec.
	gitIn(t, m.root, "checkout", "-q", "-b", "redo", spec)
	m.write("src/x", "two\n")
	redo := m.commit("redo", "Intent: sdd:001-export")
	m.mustRun("sync", "all")
	seal(redo, "SATISFIED")
	m.commit("review redo")
	m.mustRun("sync", "all")

	out := filepath.Join(t.TempDir(), "w.json")
	if code, msg := runCLI(t, m.root, "warranty", "export", redo, "-o", out); code != 0 {
		t.Fatalf("the redo did not export: exit %d\n%s", code, msg)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	f, err := warranty.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Body.Reviews) != 1 || !strings.Contains(f.Body.Reviews[0].ArtifactPath, redo[:12]) {
		t.Fatalf("the warranty cites reviews other than the redo's: %+v", f.Body.Reviews)
	}
	clone := filepath.Join(t.TempDir(), "clone")
	gitIn(t, filepath.Dir(clone), "clone", "-q", "-b", "redo", m.root, clone)
	if code, msg := runCLI(t, t.TempDir(), "warranty", "verify", out, "--repo", clone); code != 0 || !strings.HasPrefix(msg, "VALID ") {
		t.Fatalf("the redo's warranty did not verify: exit %d\n%s", code, msg)
	}
}

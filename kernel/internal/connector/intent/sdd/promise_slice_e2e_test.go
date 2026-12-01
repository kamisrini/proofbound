package sdd_test

import (
	"path/filepath"
	"strings"
	"testing"
)

// docs/plans/promise-unit-spec.md §5 end to end (VD-promise-unit-of-claim-68jqbw): a commit claiming
// a promise slice is reviewed on exactly the slice's promises, passes the check, and gets a warranty
// that verifies from a clone; the promises it did not claim are not asked and stay open.
func TestPromiseSliceEndToEnd(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("PROOFBOUND_KEY", "")
	m := &m3Tenant{t: t, root: t.TempDir()}
	gitIn(t, m.root, "init", "-q", "-b", "main")
	gitIn(t, m.root, "config", "user.name", "owner-a")
	m.mustRun("init", "speckit")
	if err := removeHooks(m.root); err != nil {
		t.Fatal(err)
	}
	m.write("specs/001-shop/spec.md", "# Feature: Shop\n\n- **FR-001**: The system MUST list the catalog.\n- **FR-002**: A buyer MUST be able to create a bid with a max\n  price in integer minor units.\n- **FR-020 (R1)**: A match MUST be exact.\n")
	m.write("specs/001-shop/tasks.md", "- [ ] T001 Catalog\n- [ ] T002 Bids\n- [ ] T003 Matching\n")
	m.write("specs/001-shop/promises/us1.txt", "# PR 2\nFR-001\nFR-002\n")
	m.mustRun("keys", "init", "--name", "owner-a")
	gitIn(t, m.root, "add", "-A", "--", ".gitignore", ".proofbound/keys")
	m.declareReviewer()
	base := m.commit("specify 001-shop and its slice us1; declare keys")
	m.write("src/x", "catalog and bids\n")
	x := m.commit("implement us1", "Intent: sdd:001-shop--us1")

	out := m.mustRun("sync", "all")
	if strings.Contains(out, "claim-skip") {
		t.Fatalf("the slice claim did not bind:\n%s", out)
	}
	mustContain(t, m.mustRun("report", "intent", "sdd:001-shop--us1"), "O-FR-001", "O-FR-002", "A buyer MUST be able to create a bid with a max price in integer minor units.")
	draft := m.mustRun("review", "draft", x)
	mustContain(t, draft, "O-FR-001: The system MUST list the catalog.", "O-FR-002: A buyer MUST be able to create a bid with a max price in integer minor units.")
	for _, line := range strings.Split(draft, "\n") {
		if strings.HasPrefix(line, "obligation ") && strings.Contains(line, "O-FR-020") {
			t.Fatalf("the review asks about a promise the slice did not claim:\n%s", draft)
		}
	}
	m.review(x, "SATISFIED")
	gitIn(t, m.root, "add", "-A", "-f", "--", "docs", "gates")
	m.commit("review us1")
	m.mustRun("sync", "all")

	code, check := runCLI(t, m.root, "check", base)
	if code != 0 {
		t.Fatalf("check exit %d:\n%s", code, check)
	}
	mustContain(t, check, "WARRANTED (1 of 1", x[:12]+" sdd:001-shop--us1 PASS", "2 of 2 obligations verified SATISFIED")

	file := filepath.Join(t.TempDir(), "warranty.json")
	mustContain(t, m.mustRun("warranty", "export", x, "-o", file), "obligations=2")
	clone := filepath.Join(t.TempDir(), "clone")
	gitIn(t, m.root, "clone", "-q", m.root, clone)
	if code, msg := runCLI(t, t.TempDir(), "warranty", "verify", file, "--repo", clone); code != 0 || !strings.HasPrefix(msg, "VALID ") || !strings.Contains(msg, "change=sdd:001-shop--us1") {
		t.Fatalf("verify: %d %s", code, msg)
	}
}

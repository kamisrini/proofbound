package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// r2Remote gives root an origin holding main, with no origin/HEAD (as `git init` + `git remote add`
// leaves it), and returns main's commit.
func r2Remote(t *testing.T, root string) string {
	t.Helper()
	remote := filepath.Join(t.TempDir(), "remote.git")
	uiGit(t, root, "init", "-q", "--bare", remote)
	uiGit(t, root, "remote", "add", "origin", remote)
	uiGit(t, root, "push", "-q", "origin", "main")
	return uiGit(t, root, "rev-parse", "main")
}

// TestDefaultBranchFallsBack is CLI-INV-109: origin/HEAD, else origin/main, else origin/master,
// else none; review draft's and warranty export's default bases follow it.
func TestDefaultBranchFallsBack(t *testing.T) {
	ctx := context.Background()
	root, base := ffRepo(t)
	if got, _ := defaultBranch(ctx, root); got != "" {
		t.Fatalf("no remote: default branch %q, want none", got)
	}
	r2Remote(t, root)
	if gitRunOK(ctx, root, "rev-parse", "--verify", "-q", "origin/HEAD") {
		t.Fatal("fixture: origin/HEAD exists; this test needs a repository without it")
	}
	if got, name := defaultBranch(ctx, root); got != base || name != "main" {
		t.Fatalf("no origin/HEAD: default branch %q %q, want origin/main %s", got, name, base[:12])
	}
	uiGit(t, root, "checkout", "-q", "-b", "agent")
	uiWrite(t, root, "src/cart/a.go", "a\nA\n")
	uiCommit(t, root, "owner", claim("A", "cart"))
	if got, err := draftBase(ctx, root, ""); err != nil || got != base {
		t.Fatalf("draft base %q (%v), want the merge base with origin/main %s", got, err, base[:12])
	}
	if got, err := exportBase(ctx, root, uiGit(t, root, "rev-parse", "HEAD"), ""); err != nil || got != base {
		t.Fatalf("export base %q (%v), want the merge base with origin/main %s", got, err, base[:12])
	}

	// origin/HEAD wins over origin/main when both resolve and differ.
	uiGit(t, root, "update-ref", "refs/remotes/origin/trunk", uiGit(t, root, "rev-parse", "HEAD"))
	uiGit(t, root, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/trunk")
	if got, name := defaultBranch(ctx, root); got != uiGit(t, root, "rev-parse", "HEAD") || name != "trunk" {
		t.Fatalf("origin/HEAD -> trunk: %q %q, want trunk's commit", got, name)
	}
	uiGit(t, root, "symbolic-ref", "-d", "refs/remotes/origin/HEAD")

	uiGit(t, root, "update-ref", "-d", "refs/remotes/origin/main")
	uiGit(t, root, "update-ref", "refs/remotes/origin/master", base)
	if got, name := defaultBranch(ctx, root); got != base || name != "master" {
		t.Fatalf("only origin/master: default branch %q %q, want %s", got, name, base[:12])
	}
	uiGit(t, root, "update-ref", "-d", "refs/remotes/origin/master")
	if got, _ := defaultBranch(ctx, root); got != "" {
		t.Fatalf("no default branch ref: %q, want none", got)
	}
}

// TestBranchArgumentUsesItsLastClaimingCommit is CLI-INV-108's resolution.
func TestBranchArgumentUsesItsLastClaimingCommit(t *testing.T) {
	ctx := context.Background()
	root, _ := ffRepo(t)
	r2Remote(t, root)
	uiGit(t, root, "checkout", "-q", "-b", "pr2")
	uiWrite(t, root, "src/cart/a.go", "a\nA\n")
	uiCommit(t, root, "owner", claim("code A", "cart"))
	uiWrite(t, root, "src/cart/a.go", "a\nB\n")
	b := uiCommit(t, root, "owner", claim("code B", "cart"))
	uiWrite(t, root, "openspec/changes/cart/tasks.md", "- [x] done\n")
	uiWrite(t, root, "notes/state.md", "done\n")
	tip := uiCommit(t, root, "owner", "docs: tick tasks")

	var out bytes.Buffer
	got, err := resolveClaimingCommit(ctx, root, "pr2", &out)
	if err != nil || got != b {
		t.Fatalf("branch pr2: %q (%v), want its last claiming commit %s", got, err, b[:12])
	}
	want := "note: pr2's last commit " + tip[:12] + " claims no change; using " + b[:12] + " code B, its last commit that does\n"
	if out.String() != want {
		t.Fatalf("note %q, want %q", out.String(), want)
	}
	for _, arg := range []string{tip, tip[:12], "pr2~0", "HEAD"} {
		out.Reset()
		if got, err := resolveClaimingCommit(ctx, root, arg, &out); err != nil || got != tip || out.Len() != 0 {
			t.Fatalf("%q is not a branch name, so it is used as given: %q %q (%v)", arg, got, out.String(), err)
		}
	}
	if got, _ := resolveClaimingCommit(ctx, root, "pr2~1", &out); got != b {
		t.Fatalf("pr2~1: %q, want %s", got, b[:12])
	}

	// A tag and a branch of the same name: git resolves the tag, which is used as given.
	mainSha := uiGit(t, root, "rev-parse", "main")
	uiGit(t, root, "tag", "both", mainSha)
	uiGit(t, root, "branch", "both", tip)
	out.Reset()
	if got, _ := resolveClaimingCommit(ctx, root, "both", &out); got != mainSha || out.Len() != 0 {
		t.Fatalf("tag and branch both: %q %q, want the tag's commit as given", got, out.String())
	}

	// A tip whose claim line is malformed is not walked past: today's error is the honest answer.
	uiGit(t, root, "checkout", "-q", "-b", "typo", tip)
	uiWrite(t, root, "src/cart/a.go", "a\nC\n")
	typo := uiCommit(t, root, "owner", "code C\n\nIntent: sdd:cart extra")
	out.Reset()
	if got, _ := resolveClaimingCommit(ctx, root, "typo", &out); got != typo || out.Len() != 0 {
		t.Fatalf("malformed claim at the tip: %q %q, want the tip %s", got, out.String(), typo[:12])
	}
	// A commit that changes code without a claim stops the walk.
	uiGit(t, root, "checkout", "-q", "-b", "uncovered", tip)
	uiWrite(t, root, "src/cart/a.go", "a\nD\n")
	uiCommit(t, root, "owner", "code D, unclaimed")
	uiWrite(t, root, "notes/state.md", "later\n")
	last := uiCommit(t, root, "owner", "docs: note")
	out.Reset()
	if got, _ := resolveClaimingCommit(ctx, root, "uncovered", &out); got != last || out.Len() != 0 {
		t.Fatalf("unclaimed code below the tip: %q %q, want the tip %s", got, out.String(), last[:12])
	}

	// A branch whose tip claims a change is used as today.
	uiGit(t, root, "checkout", "-q", "-b", "claims", b)
	out.Reset()
	if got, _ := resolveClaimingCommit(ctx, root, "claims", &out); got != b || out.Len() != 0 {
		t.Fatalf("branch whose tip claims: %q %q, want %s and no note", got, out.String(), b[:12])
	}
	// The walk stops at the default branch: a claiming commit already on main is not taken.
	uiGit(t, root, "checkout", "-q", "main")
	uiGit(t, root, "merge", "-q", "--ff-only", b)
	uiGit(t, root, "push", "-q", "origin", "main")
	uiGit(t, root, "checkout", "-q", "-b", "notes")
	uiWrite(t, root, "notes.md", "n\n")
	n := uiCommit(t, root, "owner", "docs: notes")
	out.Reset()
	if got, _ := resolveClaimingCommit(ctx, root, "notes", &out); got != n || out.Len() != 0 {
		t.Fatalf("branch with no claiming commit of its own: %q %q, want its tip %s and no note", got, out.String(), n[:12])
	}
}

// TestReviewDraftOfABranch is CLI-INV-108 through `review draft` with a ledger: a branch ending in
// a commit that ticks tasks.md drafts its code commit; the commit itself still binds no spec change.
func TestReviewDraftOfABranch(t *testing.T) {
	f, _ := ffSmall(t)
	r := f.root
	ffGit(t, r, "owner-a", "checkout", "-q", "-b", "pr2")
	fixtureWrite(t, r, "src/f.sh", []byte("keep\nL\nM\n"))
	code := ffCommit(t, r, "owner-a", "export\n\nIntent: sdd:001-export")
	fixtureWrite(t, r, "specs/001-export/tasks.md", []byte("- [x] T001 Export CSV\n"))
	tip := ffCommit(t, r, "owner-a", "Mark T001 done")

	ffSlots <- struct{}{}
	defer func() { <-ffSlots }()
	ledger := openFixtureLedger(t)
	defer func() { _ = ledger.Close() }()
	syncFixture(t, r, ledger)
	var out bytes.Buffer
	if err := reviewDraftBase(context.Background(), r, ledger, "pr2", "", &out); err != nil {
		t.Fatalf("review draft pr2: %v\n%s", err, out.String())
	}
	if !strings.HasPrefix(out.String(), "note: pr2's last commit "+tip[:12]+" claims no change; using "+code[:12]) {
		t.Fatalf("no note naming the code commit:\n%s", out.String())
	}
	if _, err := os.Stat(filepath.Join(draftDir(r, code), "draft.json")); err != nil {
		t.Fatalf("no draft for the code commit: %v", err)
	}
	// Positive control: the tip by its id is used as given, and binds no spec change.
	out.Reset()
	if err := reviewDraftBase(context.Background(), r, ledger, tip, "", &out); err == nil || !strings.Contains(err.Error(), "binds no spec change") {
		t.Fatalf("the tip by id: %v, want binds no spec change", err)
	}
}

// TestBenchDefaultBaseOnABranch is CLI-INV-110: on a branch ahead of the default branch the bench's
// period starts at the branch point; on the default branch, even with unpushed commits, it is
// today's rule; the page's view uses it.
func TestBenchDefaultBaseOnABranch(t *testing.T) {
	ctx := context.Background()
	root, _ := ffRepo(t)
	uiWrite(t, root, "README.md", "pr1\n")
	base := uiCommit(t, root, "owner", "pr 1 merged")
	if got, want := benchDefaultBase(ctx, root), defaultAuditBase(ctx, root); got != want {
		t.Fatalf("no remote: %q, want today's %q", got, want)
	}
	r2Remote(t, root)
	if got, want := benchDefaultBase(ctx, root), defaultAuditBase(ctx, root); got != want {
		t.Fatalf("on main: %q, want today's %q", got, want)
	}
	uiWrite(t, root, "README.md", "unpushed\n")
	uiCommit(t, root, "owner", "unpushed on main")
	if got, want := benchDefaultBase(ctx, root), defaultAuditBase(ctx, root); got != want {
		t.Fatalf("on main with an unpushed commit: %q, want today's %q", got, want)
	}
	uiGit(t, root, "reset", "-q", "--hard", base)
	uiGit(t, root, "checkout", "-q", "-b", "pr2")
	uiWrite(t, root, "src/cart/a.go", "a\nA\n")
	uiCommit(t, root, "owner", claim("A", "cart"))
	if got := benchDefaultBase(ctx, root); got != base {
		t.Fatalf("on a branch: %q, want the branch point %s", got, base[:12])
	}
	if defaultAuditBase(ctx, root) == base {
		t.Fatal("fixture: today's rule already gives the branch point, so this test proves nothing")
	}

	t.Setenv("PROOFBOUND_KEY", "")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	s := newUIServer(root, "", "", 4242)
	var asked string
	s.compute = func(ctx context.Context, b string) (ledgerView, string, error) {
		asked = b
		return ledgerView{}, "", nil
	}
	v, _, _ := s.viewLocked(ctx, "")
	if asked != base || v.BaseRef != base {
		t.Fatalf("the page computed from %q (BaseRef %q), want the branch point %s", asked, v.BaseRef, base[:12])
	}
}

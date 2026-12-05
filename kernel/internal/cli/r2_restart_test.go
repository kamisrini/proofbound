package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestAcceptanceSettingIsNotIgnored is R2-F20 (CLI-INV-121): a repository set up by an init older
// than acceptance gets the setting's .gitignore exception from `keys init`, which the spec owner runs
// before acceptance, so `git add .proofbound/acceptance.json` works; one without init's
// `.proofbound/*` line gets only the keys line.
func TestAcceptanceSettingIsNotIgnored(t *testing.T) {
	t.Setenv("PROOFBOUND_KEY", filepath.Join(t.TempDir(), "signing-key"))
	ctx := context.Background()
	ignored := func(dir, path string) bool {
		return exec.Command("git", "-C", dir, "check-ignore", "-q", path).Run() == nil
	}
	newRepo := func(gitignore string) string {
		dir := t.TempDir()
		if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
		if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(gitignore), 0o644); err != nil {
			t.Fatal(err)
		}
		return dir
	}

	// The .gitignore init wrote before acceptance existed.
	old := newRepo(".proofbound/*\n!.proofbound/sdd-profile.json\n!.proofbound/keys/\n!.proofbound/waivers/\n!.proofbound/tests.json\n!.proofbound/agent-review.json\n")
	if !ignored(old, acceptanceConfigPath) {
		t.Fatal("control: the old .gitignore does not ignore acceptance.json")
	}
	var out bytes.Buffer
	if err := keysInit(ctx, old, "owner", &out); err != nil {
		t.Fatal(err)
	}
	if ignored(old, acceptanceConfigPath) {
		t.Errorf("after keys init, acceptance.json is still ignored:\n%s", out.String())
	}
	for _, p := range []string{".proofbound/keys/owner.pub", ".proofbound/tests.json", agentConfigPath} {
		if ignored(old, p) {
			t.Errorf("%s is ignored", p)
		}
	}
	if !ignored(old, ".proofbound/db") || !ignored(old, ".proofbound/drafts/x/draft.json") {
		t.Error("keys init un-ignored Proofbound's local state")
	}
	got, _ := os.ReadFile(filepath.Join(old, ".gitignore"))
	seen := map[string]bool{}
	for _, l := range strings.Split(strings.TrimSpace(string(got)), "\n") {
		if seen[l] {
			t.Errorf("%q twice in .gitignore:\n%s", l, got)
		}
		seen[l] = true
	}

	// The owner's key declared already (an earlier round): keys init refuses, and still upgrades
	// .gitignore (code review M1).
	again := newRepo(".proofbound/*\n!.proofbound/keys/\n")
	if err := os.MkdirAll(filepath.Join(again, ".proofbound", "keys"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(again, ".proofbound", "keys", "owner.pub"), []byte("ed25519 aa\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := keysInit(ctx, again, "owner", &out); err == nil || !strings.Contains(err.Error(), "exists") {
		t.Fatalf("an existing key: %v", err)
	}
	if ignored(again, acceptanceConfigPath) {
		t.Errorf("with the key declared already, acceptance.json is still ignored:\n%s", out.String())
	}

	// No init: nothing under .proofbound/ is ignored, and only the keys line is added.
	plain := newRepo("node_modules\n")
	out.Reset()
	if err := keysInit(ctx, plain, "owner", &out); err != nil {
		t.Fatal(err)
	}
	if got, _ = os.ReadFile(filepath.Join(plain, ".gitignore")); string(got) != "node_modules\n\n!.proofbound/keys/\n" || strings.Contains(string(got), "acceptance") {
		t.Errorf("a repository without init's lines: %q", got)
	}
}

// TestBundleKeyHints is R2-F19 (CLI-INV-122): a bundle entry blocked because a key was not declared
// at the bundle's base keeps its reason (the rule stands); the bundle names, for each blocking key
// only, the first-parent commit that last declared, changed or removed it (a merge included), or that
// none declares it, and the newest such commit to bundle from when that would count them all.
func TestBundleKeyHints(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	git := func(args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(path, body string) {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, path)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, path), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	commit := func(path, body, msg string) string {
		write(path, body)
		git("add", "-A")
		git("commit", "-qm", msg)
		return git("rev-parse", "HEAD")
	}
	git("init", "-q", "-b", "main")
	base := commit("README.md", "x\n", "before Proofbound")
	first := commit(".proofbound/keys/ana.pub", "ed25519 aa\n", "declare ana's signing key")
	commit("src/a.sh", "echo\n", "code")
	// bob's key arrives through a merged pull request: the hint names the merge, on the first-parent line.
	git("checkout", "-qb", "keys")
	side := commit(".proofbound/keys/bob.pub", "ed25519 bb\n", "declare bob's key")
	git("checkout", "-q", "main")
	commit("src/c.sh", "echo\n", "parallel work on main")
	git("merge", "-q", "--no-ff", "-m", "merge the keys pull request", "keys")
	merge := git("rev-parse", "HEAD")
	changed := commit(".proofbound/keys/ana.pub", "ed25519 a2\n", "replace ana's key")
	unrelated := commit(".proofbound/keys/zed.pub", "ed25519 zz\n", "declare zed's key")
	gone := commit(".proofbound/keys/old.pub", "ed25519 oo\n", "declare old's key")
	git("rm", "-q", ".proofbound/keys/old.pub")
	git("commit", "-qm", "remove old's key")
	removed := git("rev-parse", "HEAD")
	head := commit("src/b.sh", "echo\n", "more code")
	_ = gone

	blocked := func(name string) bundleEntry {
		return bundleEntry{Commit: head, State: checkBlocked, Reason: "review key not declared at the base: " + name + " (added or changed in this range; declare it in an earlier pull request)"}
	}
	ix := bundleIndex{Base: base, Head: head, Entries: []bundleEntry{{Commit: head, State: checkPass}}}
	if got := bundleKeyHints(ctx, dir, ix); got != nil {
		t.Fatalf("hints with nothing blocked by a key: %v", got)
	}

	ix.Entries = append(ix.Entries, blocked("ana"), blocked("bob"), bundleEntry{Commit: head, State: checkBlocked, Reason: "acceptance key not declared at the base: ana (added or changed in this range; declare it in an earlier pull request)"})
	got := strings.Join(bundleKeyHints(ctx, dir, ix), "\n")
	for _, want := range []string{
		"note: ana's key was declared or changed in " + changed[:12] + " replace ana's key, after this bundle's base " + base[:12] + "; a key added in the range never counts",
		"note: bob's key was declared or changed in " + merge[:12] + " merge the keys pull request,",
		"note: bundle from " + changed[:12] + " or later to count these keys: `proofbound warranty bundle " + changed[:12] + "`",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("hints, want %q:\n%s", want, got)
		}
	}
	for _, bad := range []string{first[:12], side[:12], unrelated[:12], "zed", "old"} {
		if strings.Contains(got, bad) {
			t.Errorf("hints name %q (an older change, a side-branch commit, or a key that blocks nothing):\n%s", bad, got)
		}
	}
	if strings.Count(got, "note: ana's") != 1 || strings.Count(got, "\n")+1 != 3 {
		t.Errorf("want one line per blocking key and one to bundle from:\n%s", got)
	}

	// A key never declared, or removed, cannot be counted from a later base: no bundle-from line.
	for name, want := range map[string]string{
		"carol": "note: carol's key is not declared at this bundle's base " + base[:12] + ", and no commit in the range declares it",
		"old":   "note: old's key was removed in " + removed[:12] + " remove old's key: a removed key never counts",
	} {
		ix.Entries = []bundleEntry{blocked("ana"), blocked(name)}
		got := strings.Join(bundleKeyHints(ctx, dir, ix), "\n")
		if !strings.Contains(got, want) || strings.Contains(got, "bundle from") {
			t.Errorf("%s: want %q and no bundle-from line:\n%s", name, want, got)
		}
	}
}

// TestAcceptancePageStatusLines is R2-F22 and R2-F23 (CLI-INV-124), on the rendered page: the review
// line follows the counted verdicts (done, not every promise yet, still needed), and with no tests
// declared the tests line says so instead of "not recorded yet", which no review would change.
func TestAcceptancePageStatusLines(t *testing.T) {
	render := func(ps []acceptPromise, tests string) string {
		t.Helper()
		p := acceptPage{Change: "001-export", Level: accRequired, Reason: "acceptance missing", Promises: ps, Tests: tests, Review: acceptReviewLine(ps)}
		var buf bytes.Buffer
		if err := uiPage.ExecuteTemplate(&buf, "accept.html", p); err != nil {
			t.Fatal(err)
		}
		return buf.String()
	}
	kept := acceptPromise{ID: "FR-001", Reviewer: "Kept, signed by alice", kept: true}
	notYet := acceptPromise{ID: "FR-002", Reviewer: "No signed technical review marks it Kept yet."}
	for _, c := range []struct {
		name      string
		ps        []acceptPromise
		want, not string
	}{
		{"every promise Kept", []acceptPromise{kept, kept}, "The technical review is done: a reviewer signed every promise below as Kept.", "still needed"},
		{"some Kept", []acceptPromise{kept, notYet}, "it does not count every promise below as Kept yet", "is done"},
		{"none Kept", []acceptPromise{notYet}, "The technical review is separate and still needed.", "is done"},
	} {
		page := render(c.ps, "")
		if !strings.Contains(page, c.want) || strings.Contains(page, c.not) {
			t.Errorf("%s: want %q and not %q on the page", c.name, c.want, c.not)
		}
	}
	for _, c := range []struct {
		name               string
		recorded, declared bool
		baseline, want     string
		cfgErr             error
	}{
		{"a signed run", true, true, testsPass, "The project&#39;s tests pass on this change (the reviewer&#39;s signed run).", nil},
		{"no tests declared", false, false, "", "This project declares no tests (.proofbound/tests.json), so no test run is recorded for this change.", nil},
		{"declared, no run yet", false, true, "", "The project&#39;s tests&#39; result is not recorded yet (the technical review records it).", nil},
		{"declared but unreadable (review LOW-1)", false, true, "", "This project&#39;s .proofbound/tests.json cannot be read, so no review records a test run: bad schema", errors.New("bad schema")},
		{"a result this version does not read (review LOW-3)", true, true, "later", "The reviewer&#39;s signed test run has a result this version does not read (later).", nil},
	} {
		if page := render([]acceptPromise{kept}, acceptTestsLine(c.recorded, c.baseline, c.declared, c.cfgErr)); !strings.Contains(page, c.want) {
			t.Errorf("%s: the page lacks %q", c.name, c.want)
		}
	}
}

// TestAcceptancePageReviewNotCounted is CLI-INV-124 from the ledger (code review MED-1): a review
// that marks every promise Kept but does not count (here, by the commit's own author) never makes the
// page say the review is done; with tests declared, the tests line says no run is recorded until the
// review's signed run, then its result.
func TestAcceptancePageReviewNotCounted(t *testing.T) {
	ctx := context.Background()
	f, _ := ffSmall(t)
	r := f.root
	f.newKey(t, "project-owner")
	fixtureWrite(t, r, ".proofbound/keys/project-owner.pub", []byte(f.pub("project-owner")))
	fixtureWrite(t, r, acceptanceConfigPath, []byte(`{"specs":{"001-export":"required"}}`+"\n"))
	fixtureWrite(t, r, testsConfigPath, []byte(`{"schema":"proofbound.tests.v1","run":"true","paths":["tests/"]}`+"\n"))
	base := ffCommit(t, r, "owner-a", "require acceptance; declare the tests")
	fixtureWrite(t, r, "src/f.sh", []byte("keep\nL\nA\n"))
	a := ffCommit(t, r, "alice", "A\n\nIntent: sdd:001-export")
	ffSlots <- struct{}{}
	defer func() { <-ffSlots }()
	ledger := openFixtureLedger(t)
	defer func() { _ = ledger.Close() }()
	syncFixture(t, r, ledger)
	page := func() acceptPage {
		t.Helper()
		syncFixture(t, r, ledger)
		p, err := (&uiServer{root: r}).acceptDataWith(ctx, ledger, uiView{Report: auditReport{Base: base}}, "001-export")
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	if p := page(); p.Tests != "The project's tests' result is not recorded yet (the technical review records it)." {
		t.Errorf("tests declared, no run recorded: %q", p.Tests)
	}
	decide := func(d map[string]any) {
		ffDecide("alice", "SATISFIED", "accept")(d)
		if tests, ok := d["tests"].(map[string]any); ok {
			for _, h := range tests["hunks"].([]any) {
				h.(map[string]any)["decision"], h.(map[string]any)["reason"] = "accept", "a fixture"
			}
		}
	}
	if out, err := ffDraft(t, r, ledger, a, "", decide); err != nil {
		t.Fatalf("draft: %v\n%s", err, out)
	}
	if out, err := f.ffSeal(t, ledger, a, "alice"); err != nil {
		t.Fatalf("seal: %v\n%s", err, out)
	}
	ffCommit(t, r, "alice", "alice reviews her own commit")
	p := page()
	if len(p.Promises) == 0 || !strings.HasPrefix(p.Promises[0].Reviewer, "Marked Kept by alice, but it does not count yet") {
		t.Fatalf("control: alice's review of her own commit counts: %+v", p.Promises)
	}
	if p.Review != "The technical review is separate and still needed." {
		t.Errorf("a review that does not count: %q", p.Review)
	}
	if p.Tests != "The project's tests pass on this change (the reviewer's signed run)." {
		t.Errorf("after a signed run: %q", p.Tests)
	}
}

package cli

import (
	"bytes"
	"context"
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

	ix.Entries = append(ix.Entries, blocked("ana"), blocked("bob"), bundleEntry{Commit: head, State: checkBlocked, Reason: "acceptance key not declared at the base: ana"})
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

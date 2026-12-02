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

// TestBundleKeyHints is R2-F19 (CLI-INV-122): a bundle entry blocked because a key was declared inside
// the bundle's range keeps its reason (the rule stands), and the bundle names, per key changed in the
// range, the commit that last declared or changed it, to bundle from.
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
	commit := func(path, body, msg string) string {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, path)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, path), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		git("add", "-A")
		git("commit", "-qm", msg)
		return git("rev-parse", "HEAD")
	}
	git("init", "-q")
	base := commit("README.md", "x\n", "before Proofbound")
	first := commit(".proofbound/keys/ana.pub", "ed25519 aa\n", "declare ana's signing key")
	commit("src/a.sh", "echo\n", "code")
	changed := commit(".proofbound/keys/ana.pub", "ed25519 bb\n", "replace ana's key")
	owner := commit(".proofbound/keys/owner.pub", "ed25519 cc\n", "declare the owner's key")
	head := commit("src/b.sh", "echo\n", "more code")

	ix := bundleIndex{Base: base, Head: head, Entries: []bundleEntry{{Commit: head, State: checkPass}}}
	if got := bundleKeyHints(ctx, dir, ix); got != nil {
		t.Fatalf("hints with nothing blocked by a key: %v", got)
	}
	ix.Entries = append(ix.Entries, bundleEntry{Commit: head, State: checkBlocked, Reason: "review key not declared at the base: ana (added or changed in this range; declare it in an earlier pull request)"})
	got := strings.Join(bundleKeyHints(ctx, dir, ix), "\n")
	for _, want := range []string{
		"note: ana's key was declared or changed in " + changed[:12] + " replace ana's key, after this bundle's base " + base[:12] + "; a key added in the range never counts, so bundle from that commit or later: `proofbound warranty bundle " + changed[:12] + "`",
		"note: owner's key was declared or changed in " + owner[:12] + " declare the owner's key",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("hints, want %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, first[:12]) || strings.Count(got, "note: ana's") != 1 {
		t.Errorf("ana's key is named by an older commit, or twice:\n%s", got)
	}
	// An acceptance key gets the same hint.
	ix.Entries[1].Reason = "acceptance key not declared at the base"
	if got := bundleKeyHints(ctx, dir, ix); len(got) != 2 {
		t.Errorf("acceptance key: %v", got)
	}
}

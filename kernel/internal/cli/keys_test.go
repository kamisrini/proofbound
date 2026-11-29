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

// TestKeysInitReusesTheMachineKey proves CLI-INV-85: a second repository on the same machine declares the
// existing signing key (same .pub, key file untouched), and the refusals still hold.
func TestKeysInitReusesTheMachineKey(t *testing.T) {
	keyPath := filepath.Join(t.TempDir(), "cfg", "signing-key")
	t.Setenv("PROOFBOUND_KEY", keyPath)
	newRepo := func() string {
		dir := t.TempDir()
		if out, err := exec.Command("git", "init", "-q", dir).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
		return dir
	}
	ctx := context.Background()
	first, second := newRepo(), newRepo()

	var out bytes.Buffer
	if err := keysInit(ctx, first, "ana", &out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "reused") {
		t.Fatalf("a new key was reported as reused:\n%s", out.String())
	}
	keyBefore, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	pubFirst, err := os.ReadFile(filepath.Join(first, ".proofbound", "keys", "ana.pub"))
	if err != nil {
		t.Fatal(err)
	}

	out.Reset()
	if err := keysInit(ctx, second, "ana", &out); err != nil {
		t.Fatalf("the second repository was refused: %v", err)
	}
	if !strings.Contains(out.String(), "existing key from $PROOFBOUND_KEY, reused") {
		t.Fatalf("reuse not said:\n%s", out.String())
	}
	pubSecond, err := os.ReadFile(filepath.Join(second, ".proofbound", "keys", "ana.pub"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(pubFirst, pubSecond) {
		t.Fatalf("the second repository declared a different key:\n%s\n%s", pubFirst, pubSecond)
	}
	if keyAfter, _ := os.ReadFile(keyPath); !bytes.Equal(keyBefore, keyAfter) {
		t.Fatal("the existing signing key was replaced")
	}

	// Still refused, each for its own reason: an existing .pub in this repository, a symlinked key, a
	// key LoadKey would refuse, and a key inside a git work tree (review F1, F3).
	refused := func(why, want string, repo string) {
		t.Helper()
		err := keysInit(ctx, repo, "ana", &out)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%s: want an error containing %q, got %v", why, want, err)
		}
	}
	refused("an existing .pub", "exists", second)

	copyPath := filepath.Join(t.TempDir(), "copy")
	if err := os.WriteFile(copyPath, keyBefore, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(keyPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(copyPath, keyPath); err != nil {
		t.Fatal(err)
	}
	refused("a symlinked key", "not a regular file", newRepo())
	if err := os.Remove(keyPath); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, keyBefore, 0o644); err != nil {
		t.Fatal(err)
	}
	refused("a world-readable key", "mode 644", newRepo())

	inTree := newRepo()
	inTreeKey := filepath.Join(inTree, ".proofbound", "keys", "signing-key")
	if err := os.MkdirAll(filepath.Dir(inTreeKey), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(inTreeKey, keyBefore, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PROOFBOUND_KEY", inTreeKey)
	refused("a key inside a git work tree", "inside a git work tree", inTree)
	if _, err := os.Stat(filepath.Join(inTree, ".proofbound", "keys", "ana.pub")); err == nil {
		t.Fatal("a key inside a work tree was declared")
	}
}

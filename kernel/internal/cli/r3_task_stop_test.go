package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// CLI-INV-140: `task stop` says what it did: the task it stopped, that none was active, or that it
// removed a malformed task file.
func TestTaskStopSaysWhatItDid(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, ".proofbound", "task")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	stop := func() string {
		t.Helper()
		var out bytes.Buffer
		if err := runTask(root, "stop", "", &out); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	if got := stop(); got != "no task to stop\n" {
		t.Fatalf("stop with no task = %q", got)
	}
	if err := os.WriteFile(path, []byte("sdd:001-export\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := stop(); got != "stopped task sdd:001-export\n" {
		t.Fatalf("stop with a task = %q", got)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("stop left the task file: %v", err)
	}
	if err := os.WriteFile(path, []byte("sdd:a b\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := stop(); got != "stopped task (the task file was not a valid sdd:<change>)\n" {
		t.Fatalf("stop with a malformed task file = %q", got)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("stop left the malformed task file: %v", err)
	}
	// A task path that cannot be read is an error, and nothing is removed.
	if err := os.MkdirAll(filepath.Join(path, "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := runTask(root, "stop", "", &out); err == nil {
		t.Fatalf("stop on an unreadable task path succeeded: %q", out.String())
	}
	if _, err := os.Stat(filepath.Join(path, "x")); err != nil {
		t.Fatalf("stop removed an unreadable task path: %v", err)
	}
}

package cli

import (
	"os"
	"path/filepath"
	"testing"
)

// machineHome is the home folder before any test changes it.
var machineHome, _ = os.UserHomeDir()

// emptyHome gives the test a home folder of its own, holding nothing but a link to this machine's
// database download. Without the link every database test downloads its own 14 MB copy, which is slow
// and, run a few times over, makes the download server refuse (LESSON: 2026-12-30).
func emptyHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	const cache = ".embedded-postgres-go"
	if got, _ := filepath.Glob(filepath.Join(machineHome, cache, "*.txz")); machineHome != "" && len(got) > 0 {
		if err := os.Symlink(filepath.Join(machineHome, cache), filepath.Join(home, cache)); err != nil {
			t.Logf("no link to the database download (%v); it is downloaded again", err)
		}
	}
	t.Setenv("HOME", home)
	return home
}

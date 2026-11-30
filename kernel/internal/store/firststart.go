package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fergusstrange/embedded-postgres"
)

// The first-start lifecycle (INV-53, INV-54, INV-33; docs/plans/first-start-crash-spec.md).
//
// No event can reach a cluster before Open returns, and Open returns only after the identity
// marker is written. So a cluster Proofbound initialized that has no valid marker has never held
// an event. The sentinel <DataDir>.first-start is the signal that Proofbound initialized it: it
// is written before initdb runs and removed only after the marker is in place.

// embeddedVersion is the PostgreSQL major Open configures. It is pinned here, rather than taken
// from the library's default, so the INV-33 check compares against what is actually started.
const embeddedVersion = embeddedpostgres.V16

const identityMarkerName = ".proofbound-identity"

// firstStartStage is a test seam: nil in production. Open calls it at "started", "migrated"
// and "marked" so a test can kill a first start at an exact point.
var firstStartStage func(stage string)

func reachStage(stage string) {
	if firstStartStage != nil {
		firstStartStage(stage)
	}
}

// sentinelPath sits beside the data directory, like the lock and the log: inside it, the
// library's RemoveAll(dataPath) would take it.
func sentinelPath(dataDir string) string { return filepath.Clean(dataDir) + ".first-start" }

type markerState int

const (
	// markerAbsent: a missing file, an empty one, or a torn one whose content is a strict
	// prefix of a known marker.
	markerAbsent markerState = iota
	markerRecognized
	// markerOther: anything else; refused by embeddedIdentityFor, never removed.
	markerOther
)

func readMarker(dataDir string) (markerState, error) {
	data, err := os.ReadFile(filepath.Join(dataDir, identityMarkerName))
	if errors.Is(err, os.ErrNotExist) {
		return markerAbsent, nil
	}
	if err != nil {
		return markerOther, err
	}
	content := strings.TrimSpace(string(data))
	known := []string{proofboundEmbeddedIdentity.marker, legacyEmbeddedIdentity.marker}
	for _, m := range known {
		if content == m {
			return markerRecognized, nil
		}
	}
	for _, m := range known {
		if strings.HasPrefix(m, content) {
			return markerAbsent, nil
		}
	}
	return markerOther, nil
}

// pgVersionOlderThan reports whether <dataDir>/PG_VERSION exists with an mtime before t.
func pgVersionOlderThan(dataDir string, t time.Time) (bool, error) {
	info, err := os.Stat(filepath.Join(dataDir, "PG_VERSION"))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return info.ModTime().Before(t), nil
}

// recoverFirstStart is rule 3 (INV-53). Its first case is the only path in store that removes a
// data directory (INV-54): never one with a recognized marker, never one without a sentinel,
// never a cluster older than the sentinel.
func recoverFirstStart(ctx context.Context, cfg Config) error {
	sentinel, err := os.Stat(sentinelPath(cfg.DataDir))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !sentinel.Mode().IsRegular() {
		return fmt.Errorf("the first-start sentinel %s is not a regular file", sentinelPath(cfg.DataDir))
	}
	state, err := readMarker(cfg.DataDir)
	if err != nil {
		return err
	}
	older, err := pgVersionOlderThan(cfg.DataDir, sentinel.ModTime())
	if err != nil {
		return err
	}
	if state == markerAbsent && !older {
		// A first start that never finished. The sentinel is kept until the end of this Open,
		// so a RemoveAll that fails partway is retried by the next start.
		// Through a symlink, RemoveAll would take only the link and the orphan could not be
		// stopped (the lock is not beside the real directory), so nothing is removed.
		if info, err := os.Lstat(cfg.DataDir); err != nil {
			return err
		} else if info.Mode()&os.ModeSymlink != 0 {
			real, _ := filepath.EvalSymlinks(cfg.DataDir)
			return fmt.Errorf("%w: %s is a symbolic link to %s, left half-made by a proofbound stopped during its first start; it holds no events, but Open does not remove a directory through a link: remove %s and %s and run again", ErrConfig, cfg.DataDir, real, real, sentinelPath(cfg.DataDir))
		}
		if err = stopOrphan(ctx, cfg, proofboundEmbeddedIdentity); err != nil {
			return err
		}
		// Re-read: never remove a directory whose marker appeared meanwhile.
		if state, err = readMarker(cfg.DataDir); err != nil || state != markerAbsent {
			return err
		}
		if err = os.RemoveAll(cfg.DataDir); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(serverLog(cfg.DataDir), "proofbound: %s was left half-made by a proofbound stopped during its first start; it never held a ledger, so it was removed and initialized again\n", cfg.DataDir)
		return ensurePrivateDir(cfg.DataDir)
	}
	if state == markerRecognized {
		// Killed between the marker rename and the sentinel removal.
		return removeSentinel(cfg.DataDir)
	}
	return nil
}

func removeSentinel(dataDir string) error {
	if err := os.Remove(sentinelPath(dataDir)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// writeSentinelIfFirstStart is rule 1: the sentinel is written when PG_VERSION and the marker
// are both absent, which means the library is about to run initdb.
func writeSentinelIfFirstStart(dataDir string) error {
	for _, name := range []string{"PG_VERSION", identityMarkerName} {
		if _, err := os.Stat(filepath.Join(dataDir, name)); err == nil {
			return nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return os.WriteFile(sentinelPath(dataDir), []byte("proofbound first start\n"), 0o600)
}

// checkClusterVersion is rule 5 (INV-33): the library wipes a data directory whose PG_VERSION is
// missing or does not match the configured major, so both ledger-bearing cases are refused here.
func checkClusterVersion(dataDir string) error {
	data, err := os.ReadFile(filepath.Join(dataDir, "PG_VERSION"))
	if errors.Is(err, os.ErrNotExist) {
		state, err := readMarker(dataDir)
		if err != nil {
			return err
		}
		if state == markerRecognized {
			return fmt.Errorf("%w: %s has an identity marker but no PG_VERSION, so its cluster files are gone; refusing to start it (it would be wiped). Restore it from a backup, or report this; do not delete %s", ErrConfig, dataDir, dataDir)
		}
		return nil
	}
	if err != nil {
		return err
	}
	onDisk := strings.TrimSuffix(string(data), "\n")
	// The library's own rule (dataDirIsValid): the on-disk text must prefix the configured version.
	if !strings.HasPrefix(string(embeddedVersion), onDisk) {
		configured, _, _ := strings.Cut(string(embeddedVersion), ".")
		return fmt.Errorf("%w: %s was written by PostgreSQL %s, and this proofbound runs %s; refusing to start it (it would be wiped). Run the release that wrote it, or report this; do not delete %s", ErrConfig, dataDir, strings.TrimSpace(onDisk), configured, dataDir)
	}
	return nil
}

// stuckAdvice is rule 4: a cluster made before this fix that never finished its first start
// cannot be told apart from a legacy cluster, so it is not removed; Open says what to do.
func stuckAdvice(dataDir string, startErr error) error {
	state, _ := readMarker(dataDir)
	if state == markerRecognized || !strings.Contains(startErr.Error(), "timed out waiting for database to become available") {
		return nil
	}
	return fmt.Errorf("%w: embedded postgres (server log: %s): %s has no identity marker and did not answer as a ledger. If a proofbound was stopped during its first start, it holds no events: remove %s and run again. If it is a ledger from before 2026-09-10, keep it and report this (%v)", ErrMigrate, serverLogPath(dataDir), dataDir, dataDir, startErr)
}

// writeMarker writes the identity marker through a temp file and a rename, and only when it is
// absent or its trimmed content differs (no rename over an open file on every start).
func writeMarker(dataDir, marker string) error {
	path := filepath.Join(dataDir, identityMarkerName)
	if data, err := os.ReadFile(path); err == nil && strings.TrimSpace(string(data)) == marker {
		return nil
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(marker+"\n"), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

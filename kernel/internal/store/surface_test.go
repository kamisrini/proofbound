package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/kamisrini/proofbound/kernel/internal/core"
)

func TestSurface_NilAndClosedHandles(t *testing.T) {
	ctx := context.Background()
	if err := (*Store)(nil).usable(); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
	if err := (*Store)(nil).Close(); err != nil {
		t.Fatal(err)
	}
	if got := (*Store)(nil).Lock(); got != (LockInfo{}) {
		t.Fatalf("lock=%+v", got)
	}
	var noLockStore = &Store{}
	if got := noLockStore.Lock(); got != (LockInfo{}) {
		t.Fatalf("no-lock=%+v", got)
	}
	if _, _, err := (*Sync)(nil).Append(ctx, validSurfaceEvent(t)); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
	if (*Sync)(nil).Appended() != 0 {
		t.Fatal("nil sync count")
	}
	if err := (*Sync)(nil).Finish(ctx, nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := (*Tx)(nil).Exec(ctx, "SELECT 1"); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
	if _, err := (*Tx)(nil).Query(ctx, "SELECT 1"); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
	if _, err := (&Tx{}).Query(ctx, "SELECT 1"); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
	if err := (*Tx)(nil).QueryRow(ctx, "SELECT 1").Scan(); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
	if err := (&Tx{}).QueryRow(ctx, "SELECT 1").Scan(); !errors.Is(err, ErrClosed) {
		t.Fatal(err)
	}
	var rows *Rows
	if rows.Next() || !errors.Is(rows.Err(), ErrClosed) || !errors.Is(rows.Scan(), ErrClosed) {
		t.Fatal("nil rows")
	}
	emptyRows := &Rows{}
	if emptyRows.Next() || !errors.Is(emptyRows.Err(), ErrClosed) || !errors.Is(emptyRows.Scan(), ErrClosed) {
		t.Fatal("empty rows")
	}
	rows.Close()
	var noFile *ledgerLock
	if err := noFile.close(); err != nil {
		t.Fatal(err)
	}
	var row *Row
	if !errors.Is(row.Scan(), ErrClosed) {
		t.Fatal("nil row")
	}
}

func TestEmbeddedPort_DefaultAndExplicit(t *testing.T) {
	if got := embeddedPort(0); got != 55432 {
		t.Fatalf("default port=%d", got)
	}
	if got := embeddedPort(54321); got != 54321 {
		t.Fatalf("explicit port=%d", got)
	}
}

func TestEnsurePrivateDirCreatesPrivateDirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not expose POSIX directory mode bits")
	}
	dir := filepath.Join(t.TempDir(), "nested", "postgres")
	if err := ensurePrivateDir(dir); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o700 {
		t.Fatalf("permissions=%#o, want 0700", got)
	}
}

func TestEnsurePrivateDirReportsExistingFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ensurePrivateDir(file); err == nil {
		t.Fatal("existing file was accepted as a private directory")
	}
}

func TestEmbeddedIdentityUsesProofboundForNewAndLegacyOnlyForMovedData(t *testing.T) {
	newData := t.TempDir()
	identity, err := embeddedIdentityFor(newData)
	if err != nil || identity != proofboundEmbeddedIdentity {
		t.Fatalf("new identity=%+v error=%v", identity, err)
	}

	legacyData := t.TempDir()
	if err := os.WriteFile(filepath.Join(legacyData, "PG_VERSION"), []byte("16\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	identity, err = embeddedIdentityFor(legacyData)
	if err != nil || identity != legacyEmbeddedIdentity {
		t.Fatalf("legacy identity=%+v error=%v", identity, err)
	}

	if err := os.WriteFile(filepath.Join(legacyData, ".proofbound-identity"), []byte(proofboundEmbeddedIdentity.marker+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	identity, err = embeddedIdentityFor(legacyData)
	if err != nil || identity != proofboundEmbeddedIdentity {
		t.Fatalf("marked identity=%+v error=%v", identity, err)
	}

	if err := os.WriteFile(filepath.Join(legacyData, ".proofbound-identity"), []byte("unknown\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := embeddedIdentityFor(legacyData); err == nil {
		t.Fatal("malformed identity marker was accepted")
	}
}

func TestOpen_FailureRoutesReleaseTheLock(t *testing.T) {
	t.Run("embedded directory preparation", func(t *testing.T) {
		root := t.TempDir()
		dataFile := filepath.Join(root, "data-file")
		if err := os.WriteFile(dataFile, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		s, err := Open(context.Background(), Config{Root: root, DataDir: dataFile})
		if !errors.Is(err, ErrMigrate) || !strings.Contains(err.Error(), "prepare embedded postgres directory") || s != nil {
			t.Fatalf("store=%v error=%v", s, err)
		}
		assertLockAvailable(t, Config{Root: root, DataDir: dataFile})
	})

	t.Run("embedded identity marker", func(t *testing.T) {
		root := t.TempDir()
		data := filepath.Join(root, "data")
		if err := os.MkdirAll(data, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(data, ".proofbound-identity"), []byte("unknown\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		s, err := Open(context.Background(), Config{Root: root, DataDir: data})
		if !errors.Is(err, ErrMigrate) || !strings.Contains(err.Error(), "embedded identity") || s != nil {
			t.Fatalf("store=%v error=%v", s, err)
		}
		assertLockAvailable(t, Config{Root: root, DataDir: data})
	})

	t.Run("invalid database URL", func(t *testing.T) {
		root := t.TempDir()
		if s, err := Open(context.Background(), Config{Root: root, DatabaseURL: "://invalid"}); err == nil || s != nil {
			t.Fatalf("store=%v error=%v", s, err)
		}
		assertLockAvailable(t, Config{Root: root})
	})

	t.Run("ping failure", func(t *testing.T) {
		root := t.TempDir()
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if s, err := Open(ctx, Config{Root: root, DatabaseURL: "postgres://vera:vera@127.0.0.1:1/vera?sslmode=disable"}); err == nil || s != nil {
			t.Fatalf("store=%v error=%v", s, err)
		}
		assertLockAvailable(t, Config{Root: root})
	})

	t.Run("embedded start failure", func(t *testing.T) {
		root := t.TempDir()
		binariesFile := filepath.Join(root, "not-a-directory")
		if err := os.WriteFile(binariesFile, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		s, err := Open(context.Background(), Config{Root: root, BinariesDir: binariesFile})
		if !errors.Is(err, ErrMigrate) || !strings.Contains(err.Error(), "embedded postgres") || s != nil {
			t.Fatalf("store=%v error=%v", s, err)
		}
		assertLockAvailable(t, Config{Root: root, BinariesDir: binariesFile})
	})

	// INV-33: the library answers a PG_VERSION mismatch, or a missing one, by wiping the
	// directory; Open refuses both ledger-bearing cases first. The fixtures are real clusters.
	t.Run("a data directory written by another PostgreSQL major", func(t *testing.T) {
		if os.Getenv("DATABASE_URL") != "" {
			t.Skip("needs the embedded server")
		}
		root, port := t.TempDir(), freePort(t)
		data := filepath.Join(root, "db")
		openAppendClose(t, root, port)
		if err := os.WriteFile(filepath.Join(data, "PG_VERSION"), []byte("15\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		canary := writeCanary(t, data)
		s, err := Open(context.Background(), Config{Root: root, Port: port})
		if s != nil {
			_ = s.Close()
		}
		assertCanary(t, canary)
		want := data + " was written by PostgreSQL 15, and this proofbound runs 16; refusing to start it (it would be wiped). Run the release that wrote it, or report this; do not delete " + data
		if !errors.Is(err, ErrConfig) || !strings.Contains(err.Error(), want) || s != nil {
			t.Fatalf("store=%v error=%v", s, err)
		}
		assertLockAvailable(t, Config{Root: root})
	})

	t.Run("an identity marker with no PG_VERSION", func(t *testing.T) {
		if os.Getenv("DATABASE_URL") != "" {
			t.Skip("needs the embedded server")
		}
		root, port := t.TempDir(), freePort(t)
		data := filepath.Join(root, "db")
		openAppendClose(t, root, port)
		if err := os.Remove(filepath.Join(data, "PG_VERSION")); err != nil {
			t.Fatal(err)
		}
		canary := writeCanary(t, data)
		s, err := Open(context.Background(), Config{Root: root, Port: port})
		if s != nil {
			_ = s.Close()
		}
		assertCanary(t, canary)
		if !errors.Is(err, ErrConfig) || !strings.Contains(err.Error(), "has an identity marker but no PG_VERSION") || s != nil {
			t.Fatalf("store=%v error=%v", s, err)
		}
		assertLockAvailable(t, Config{Root: root})
	})
}

func assertLockAvailable(t *testing.T, cfg Config) {
	t.Helper()
	c, err := cfg.normalized()
	if err != nil {
		t.Fatal(err)
	}
	l, err := acquireLock(c)
	if err != nil {
		t.Fatalf("lock remained held: %v", err)
	}
	if err := l.close(); err != nil {
		t.Fatal(err)
	}
}

func TestConfig_DefaultsAndLockAssertion(t *testing.T) {
	c, err := (Config{Root: t.TempDir()}).normalized()
	if err != nil {
		t.Fatal(err)
	}
	if c.MaxConns != 4 || c.Now == nil || c.LockPath == "" {
		t.Fatalf("defaults=%+v", c)
	}
	if _, err := (Config{Root: t.TempDir(), LockPath: "/wrong"}).normalized(); !errors.Is(err, ErrConfig) {
		t.Fatal(err)
	}
	root := t.TempDir()
	data := filepath.Join(root, "data")
	run := filepath.Join(root, "run")
	bin := filepath.Join(root, "bin")
	c, err = (Config{Root: root, DataDir: data, RuntimeDir: run, BinariesDir: bin}).normalized()
	if err != nil {
		t.Fatal(err)
	}
	if c.DataDir != data || c.RuntimeDir != run || c.BinariesDir != bin {
		t.Fatalf("paths=%+v", c)
	}
}

func TestConfig_ReplayImportRequiresTwinRoot(t *testing.T) {
	if _, err := (Config{Root: t.TempDir(), AllowReplayImport: true}).normalized(); !errors.Is(err, ErrConfig) {
		t.Fatalf("expected guarded replay root error, got %v", err)
	}
	if _, err := (Config{Root: filepath.Join(t.TempDir(), "proofbound-twin-123"), AllowReplayImport: true}).normalized(); err != nil {
		t.Fatalf("expected temporary twin root to be accepted, got %v", err)
	}
}

func validSurfaceEvent(t *testing.T) core.Event { t.Helper(); return core.Event{} }

// INV-53 rules 1 and 7, INV-26: the sentinel fails closed, cannot be configured into the
// library's RemoveAll, and is never touched in DatabaseURL mode.
func TestOpen_FirstStartSentinelFailsClosed(t *testing.T) {
	if os.Getenv("DATABASE_URL") != "" {
		t.Skip("needs the embedded server")
	}
	ctx := context.Background()

	t.Run("an unwritable sentinel fails Open before Start", func(t *testing.T) {
		if runtime.GOOS == "windows" || os.Geteuid() == 0 {
			t.Skip("needs POSIX permissions enforced on this user")
		}
		root := t.TempDir()
		data := filepath.Join(root, "db")
		for _, dir := range []string{data, filepath.Join(root, "pgrun")} {
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(data+".lock", nil, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(root, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(root, 0o700) })
		s, err := Open(ctx, Config{Root: root, Port: freePort(t)})
		if !errors.Is(err, ErrMigrate) || !strings.Contains(err.Error(), "write the first-start sentinel") || s != nil {
			t.Fatalf("store=%v error=%v", s, err)
		}
		if _, err := os.Stat(filepath.Join(data, "PG_VERSION")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("initdb ran although the sentinel could not be written: %v", err)
		}
		assertLockAvailable(t, Config{Root: root})
	})

	t.Run("a RuntimeDir that is the sentinel path is refused", func(t *testing.T) {
		root := t.TempDir()
		data := filepath.Join(root, "db")
		s, err := Open(ctx, Config{Root: root, DataDir: data, RuntimeDir: data + ".first-start"})
		if !errors.Is(err, ErrConfig) || !strings.Contains(err.Error(), "first-start sentinel") || s != nil {
			t.Fatalf("store=%v error=%v", s, err)
		}
	})

	t.Run("a sentinel that is not a regular file fails Open and removes nothing", func(t *testing.T) {
		root := t.TempDir()
		data := filepath.Join(root, "db")
		if err := os.MkdirAll(sentinelPath(data), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(data, 0o700); err != nil {
			t.Fatal(err)
		}
		canary := writeCanary(t, data)
		s, err := Open(ctx, Config{Root: root, Port: freePort(t)})
		if s != nil {
			_ = s.Close()
		}
		assertCanary(t, canary)
		if !errors.Is(err, ErrMigrate) || !strings.Contains(err.Error(), "is not a regular file") {
			t.Fatalf("store=%v error=%v", s, err)
		}
		assertLockAvailable(t, Config{Root: root})
	})

	t.Run("a DatabaseURL Open leaves no sentinel", func(t *testing.T) {
		rootA, portA := t.TempDir(), freePort(t)
		a, err := Open(ctx, Config{Root: rootA, Port: portA})
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = a.Close() }()
		rootB := t.TempDir()
		url := fmt.Sprintf("postgres://proofbound:proofbound@127.0.0.1:%d/proofbound?sslmode=disable", portA)
		b, err := Open(ctx, Config{Root: rootB, DatabaseURL: url})
		if err != nil {
			t.Fatal(err)
		}
		if err = b.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(sentinelPath(filepath.Join(rootB, "db"))); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("DatabaseURL mode wrote a sentinel: %v", err)
		}
	})
}

// INV-27, INV-42: a RuntimeDir that is, or lies inside, the lock or the first-start sentinel is refused,
// because the library's RemoveAll(runtimePath) would take it on every start.
func TestOpen_RejectsUnsafeConfig(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "db")
	for name, cfg := range map[string]Config{
		"RuntimeDir IS the derived lock path":        {Root: root, DataDir: data, RuntimeDir: data + ".lock"},
		"RuntimeDir inside the first-start sentinel": {Root: root, DataDir: data, RuntimeDir: filepath.Join(data+".first-start", "run")},
		"LockPath that is not this DataDir's lock":   {Root: root, DataDir: data, LockPath: filepath.Join(root, "other.lock")},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := cfg.normalized(); !errors.Is(err, ErrConfig) {
				t.Fatalf("%+v was accepted: %v", cfg, err)
			}
		})
	}
}

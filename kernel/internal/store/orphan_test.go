package store

import (
	"bufio"
	"context"
	crand "crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/kamisrini/proofbound/kernel/internal/core"
)

const orphanChildEnv = "PROOFBOUND_STORE_ORPHAN_CHILD"

// TestOrphanChild is not a test: run as a child process by killedChild, it opens a Store, says
// so, and blocks until it is killed. With a stage in its spec (root|port|stage) it blocks inside
// Open at that first-start stage instead (the INV-53 fault seam), printing child-at-<stage>.
func TestOrphanChild(t *testing.T) {
	spec := os.Getenv(orphanChildEnv)
	if spec == "" {
		return // not running as the child: nothing to do
	}
	parts := strings.Split(spec, "|")
	root, portText := parts[0], parts[1]
	port, err := strconv.ParseUint(portText, 10, 16)
	if err != nil {
		t.Fatal(err)
	}
	if len(parts) > 2 && parts[2] != "" {
		want := parts[2]
		stage, action, _ := strings.Cut(want, "+")
		firstStartStage = func(at string) {
			if at != stage {
				return
			}
			switch action {
			case "drop":
				childExec(t, uint16(port), "postgres", `DROP DATABASE proofbound WITH (FORCE)`)
			case "event":
				e := firstStartEvent(t, "first-start-marked")
				childExec(t, uint16(port), "proofbound", `INSERT INTO events(event_id,source,native_id,kind,occurred_at,recorded_at,payload,content_sha,connector_version) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, e.ID.String(), e.Source, e.NativeID, e.Kind, e.OccurredAt, e.RecordedAt, e.Payload, e.ContentSHA, e.ConnectorVersion)
			}
			os.Stdout.WriteString("child-at-" + stage + "\n")
			time.Sleep(5 * time.Minute)
			os.Exit(1)
		}
	}
	s, err := Open(context.Background(), Config{Root: root, Port: uint16(port)})
	if err != nil {
		t.Fatalf("child open: %v", err)
	}
	_ = s
	os.Stdout.WriteString("child-ready\n")
	// A deadline, so a parent that dies before killing it does not leave it holding the store.
	time.Sleep(5 * time.Minute)
	os.Exit(1)
}

// childExec runs one statement on the child's own server, as its first-start identity.
func childExec(t *testing.T, port uint16, database, sql string, args ...any) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, fmt.Sprintf("postgres://proofbound:proofbound@127.0.0.1:%d/%s?sslmode=disable", port, database))
	if err != nil {
		t.Fatalf("child connect: %v", err)
	}
	defer func() { _ = conn.Close(context.Background()) }()
	if _, err = conn.Exec(ctx, sql, args...); err != nil {
		t.Fatalf("child exec: %v", err)
	}
}

func listening(port uint16) bool {
	c, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(int(port)), time.Second)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

// INV-28 (amended 2026-11-27).
func TestOpen_StopsAnOrphanOfThisDataDir(t *testing.T) {
	if os.Getenv("DATABASE_URL") != "" {
		t.Skip("needs the embedded server")
	}
	ctx := context.Background()

	t.Run("a killed process's server is stopped and the next Open serves", func(t *testing.T) {
		root, port := t.TempDir(), freePort(t)
		killedChild(t, root, port)
		s, err := Open(ctx, Config{Root: root, Port: port})
		if err != nil {
			t.Fatalf("Open after a killed run: %v", err)
		}
		if err = s.Close(); err != nil {
			t.Fatalf("close: %v", err)
		}
		if listening(port) {
			t.Fatal("after Close no server should remain on the port")
		}
		logText, _ := os.ReadFile(serverLogPath(filepath.Join(root, "db")))
		if !strings.Contains(string(logText), "stopping a server left running on this data directory") {
			t.Fatalf("the server log should say the orphan was stopped:\n%s", logText)
		}
	})

	// INV-28 with INV-53 rule 4. The child finished Open, so its sentinel was removed; deleting
	// the marker leaves a real Proofbound-initialized cluster with no marker and no sentinel,
	// which is what a first start killed before this fix left behind. Its files cannot be told
	// from a legacy cluster, so the orphan is stopped, nothing is removed, and Open says what to do.
	t.Run("an orphan with no identity marker is still stopped, and Open advises", func(t *testing.T) {
		root, port := t.TempDir(), freePort(t)
		killedChild(t, root, port)
		data := filepath.Join(root, "db")
		if _, err := os.Stat(sentinelPath(data)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("precondition: a finished Open leaves no sentinel: %v", err)
		}
		if err := os.Remove(filepath.Join(data, identityMarkerName)); err != nil {
			t.Fatal(err)
		}
		canary := writeCanary(t, data)
		s, err := Open(ctx, Config{Root: root, Port: port})
		if err == nil {
			_ = s.Close()
			t.Fatal("a cluster with no marker and no sentinel must not open")
		}
		assertStuckAdvice(t, err, data)
		logText, _ := os.ReadFile(serverLogPath(data))
		if !strings.Contains(string(logText), "stopping a server left running on this data directory") {
			t.Fatalf("the server log should say the orphan was stopped:\n%s", logText)
		}
		if listening(port) {
			t.Fatal("no server should remain on the port")
		}
		assertCanary(t, canary)
	})

	// The lock sits beside the path it was given, so a symlinked data directory is not
	// protected by the real directory's lock: a live server reached that way is never stopped.
	t.Run("a live server reached through a symlinked data directory is never stopped", func(t *testing.T) {
		rootA, portA := t.TempDir(), freePort(t)
		a, err := Open(ctx, Config{Root: rootA, Port: portA})
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = a.Close() }()
		rootB := t.TempDir()
		if err = os.Symlink(filepath.Join(rootA, "db"), filepath.Join(rootB, "db")); err != nil {
			t.Skipf("cannot create a symlink here: %v", err)
		}
		// B shares A's binaries, so a wrong decision to stop A would be carried out, not
		// fail for want of pg_ctl.
		if b, err := Open(ctx, Config{Root: rootB, Port: freePort(t), BinariesDir: filepath.Join(rootA, "pgbin")}); err == nil {
			_ = b.Close()
		}
		if !listening(portA) {
			t.Fatal("A's live server was stopped through a symlinked data directory")
		}
		if err = a.WithTx(ctx, func(context.Context, *Tx) error { return nil }); err != nil {
			t.Fatalf("A must still serve: %v", err)
		}
	})

	t.Run("a server for another data directory is never stopped", func(t *testing.T) {
		rootA, portA := t.TempDir(), freePort(t)
		a, err := Open(ctx, Config{Root: rootA, Port: portA})
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = a.Close() }()

		// B is an initialized ledger whose postmaster.pid (planted) names A's live server, as a
		// stale pid file can after its pid and port are reused.
		rootB, portB := t.TempDir(), freePort(t)
		b, err := Open(ctx, Config{Root: rootB, Port: portB})
		if err != nil {
			t.Fatal(err)
		}
		if err = b.Close(); err != nil {
			t.Fatal(err)
		}
		pid, err := os.ReadFile(filepath.Join(rootA, "db", "postmaster.pid"))
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(rootB, "db", "postmaster.pid"), pid, 0o600); err != nil {
			t.Fatal(err)
		}
		if b2, err := Open(ctx, Config{Root: rootB, Port: portB}); err == nil {
			_ = b2.Close()
		}
		if !listening(portA) {
			t.Fatal("A's server was stopped by B's Open: a server for another data directory must never be stopped")
		}
		if err = a.WithTx(ctx, func(context.Context, *Tx) error { return nil }); err != nil {
			t.Fatalf("A must still serve: %v", err)
		}
	})
}

// killedChild opens a Store on root in a child process and kills it mid-run: no Close, no
// deferred cleanup, exactly as SIGKILL or SIGPIPE leaves it. It fails unless the child's server
// is still listening afterwards, or the caller's test would prove nothing.
func killedChild(t *testing.T, root string, port uint16) {
	t.Helper()
	killedChildAt(t, root, port, "")
}

// killedChildAt is killedChild with the child stopped inside its first Open at a stage of the
// INV-53 fault seam ("started", "started+drop", "migrated", "marked", "marked+event"); "" lets
// the Open finish.
func killedChildAt(t *testing.T, root string, port uint16, stage string) {
	t.Helper()
	line := "child-ready"
	if stage != "" {
		base, _, _ := strings.Cut(stage, "+")
		line = "child-at-" + base
	}
	child := exec.Command(os.Args[0], "-test.run=^TestOrphanChild$", "-test.count=1")
	child.Env = append(os.Environ(), orphanChildEnv+"="+root+"|"+strconv.Itoa(int(port))+"|"+stage)
	out, err := child.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	child.Stderr = os.Stderr
	if err = child.Start(); err != nil {
		t.Fatal(err)
	}
	// Whatever the test does next, stop the server it leaves behind before TempDir is removed
	// (cleanups run last-registered first, and root's TempDir was registered before this).
	t.Cleanup(func() {
		_ = child.Process.Kill()
		_ = exec.Command(filepath.Join(root, "pgbin", "bin", "pg_ctl"), "stop", "-w", "-m", "immediate", "-D", filepath.Join(root, "db")).Run()
	})
	ready := make(chan bool, 1)
	go func() {
		sc := bufio.NewScanner(out)
		for sc.Scan() {
			if sc.Text() == line {
				ready <- true
				return
			}
		}
		ready <- false
	}()
	select {
	case ok := <-ready:
		if !ok {
			_ = child.Process.Kill()
			t.Fatal("child exited before opening its store")
		}
	case <-time.After(3 * time.Minute):
		_ = child.Process.Kill()
		t.Fatal("child did not open its store")
	}
	if err = child.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = child.Wait()
	if !listening(port) {
		t.Fatal("precondition: the killed child's server should still be listening")
	}
}

func freePort(t *testing.T) uint16 {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := uint16(l.Addr().(*net.TCPAddr).Port)
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	return port
}

// INV-53, INV-54: a first start killed at each stage of the fault seam is removed and redone by
// the next Open, and a cluster that may hold events never is.
func TestOpen_FinishesAKilledFirstStart(t *testing.T) {
	if os.Getenv("DATABASE_URL") != "" {
		t.Skip("needs the embedded server")
	}
	ctx := context.Background()

	recovered := []struct {
		name, stage string
		prepare     func(t *testing.T, data string)
	}{
		{"killed at started after dropping the ledger database", "started+drop", nil},
		{"killed at started", "started", nil},
		{"killed at migrated", "migrated", nil},
		{"a truncated marker plus a sentinel", "marked", func(t *testing.T, data string) { writeMarkerText(t, data, "") }},
		{"a torn marker plus a sentinel", "marked", func(t *testing.T, data string) { writeMarkerText(t, data, "proofbound-v") }},
	}
	for _, tc := range recovered {
		t.Run(tc.name, func(t *testing.T) {
			root, port := t.TempDir(), freePort(t)
			data := filepath.Join(root, "db")
			killedChildAt(t, root, port, tc.stage)
			if _, err := os.Stat(sentinelPath(data)); err != nil {
				t.Fatalf("precondition: the killed first start leaves its sentinel: %v", err)
			}
			if tc.prepare != nil {
				tc.prepare(t, data)
			}
			if state, err := readMarker(data); err != nil || state != markerAbsent {
				t.Fatalf("precondition: no recognized marker, got state=%v err=%v", state, err)
			}
			seq := openAppendClose(t, root, port)
			assertOneEventAt(t, root, port, seq)
			if _, err := os.Stat(sentinelPath(data)); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("the sentinel must be gone after a finished Open: %v", err)
			}
			logText, _ := os.ReadFile(serverLogPath(data))
			if !strings.Contains(string(logText), "was left half-made by a proofbound stopped during its first start; it never held a ledger, so it was removed and initialized again") {
				t.Fatalf("the server log should record the recovery:\n%s", logText)
			}
		})
	}

	// The kill came between the marker rename and the sentinel removal. Open returning is what
	// makes events possible, so a real cluster never holds one here; the child plants one anyway,
	// so that a wrong removal is visible as a lost event.
	t.Run("killed at marked keeps its event and removes the sentinel", func(t *testing.T) {
		root, port := t.TempDir(), freePort(t)
		data := filepath.Join(root, "db")
		killedChildAt(t, root, port, "marked+event")
		if _, err := os.Stat(sentinelPath(data)); err != nil {
			t.Fatalf("precondition: the sentinel is still there: %v", err)
		}
		if state, err := readMarker(data); err != nil || state != markerRecognized {
			t.Fatalf("precondition: the marker is in place, got state=%v err=%v", state, err)
		}
		assertOneEventAt(t, root, port, 1)
		if _, err := os.Stat(sentinelPath(data)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("the sentinel must be removed: %v", err)
		}
	})

	t.Run("a cluster older than a planted sentinel is never removed", func(t *testing.T) {
		root, port := t.TempDir(), freePort(t)
		data := filepath.Join(root, "db")
		seq := openAppendClose(t, root, port)
		if err := os.Remove(filepath.Join(data, identityMarkerName)); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(sentinelPath(data), []byte("stale\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		old := time.Now().Add(-time.Hour)
		if err := os.Chtimes(filepath.Join(data, "PG_VERSION"), old, old); err != nil {
			t.Fatal(err)
		}
		s, err := Open(ctx, Config{Root: root, Port: port})
		if err == nil {
			_ = s.Close()
			t.Fatal("an unmarked cluster older than the sentinel must not open as a fresh start")
		}
		assertStuckAdvice(t, err, data)
		writeMarkerText(t, data, proofboundEmbeddedIdentity.marker+"\n")
		assertOneEventAt(t, root, port, seq)
	})

	t.Run("an unknown marker plus a sentinel is refused and nothing is removed", func(t *testing.T) {
		root, port := t.TempDir(), freePort(t)
		data := filepath.Join(root, "db")
		killedChildAt(t, root, port, "marked")
		writeMarkerText(t, data, "unknown\n")
		canary := writeCanary(t, data)
		s, err := Open(ctx, Config{Root: root, Port: port})
		if err == nil {
			_ = s.Close()
			t.Fatal("an unknown marker must be refused")
		}
		if !errors.Is(err, ErrMigrate) || !strings.Contains(err.Error(), "unrecognized embedded identity marker") {
			t.Fatalf("want the unrecognized-marker refusal, got %v", err)
		}
		assertCanary(t, canary)
	})

	t.Run("a leftover marker temp file beside a valid marker is ignored", func(t *testing.T) {
		root, port := t.TempDir(), freePort(t)
		data := filepath.Join(root, "db")
		seq := openAppendClose(t, root, port)
		tmp := filepath.Join(data, identityMarkerName+".tmp")
		if err := os.WriteFile(tmp, []byte("garbage"), 0o600); err != nil {
			t.Fatal(err)
		}
		assertOneEventAt(t, root, port, seq)
		if got, err := os.ReadFile(filepath.Join(data, identityMarkerName)); err != nil || string(got) != proofboundEmbeddedIdentity.marker+"\n" {
			t.Fatalf("marker=%q err=%v", got, err)
		}
		// An unchanged marker is not rewritten, so the leftover is still there, untouched.
		// (The temp-file-plus-rename write itself has no kill test: a rename is atomic.)
		if got, err := os.ReadFile(tmp); err != nil || string(got) != "garbage" {
			t.Fatalf("the marker was rewritten although it was unchanged: tmp=%q err=%v", got, err)
		}
	})

	// A half-made cluster reached through a symlinked data directory: RemoveAll would take only
	// the link, so Open refuses, naming the real directory, and removes nothing.
	t.Run("a half-made cluster behind a symlinked data directory is refused, not removed", func(t *testing.T) {
		root, port := t.TempDir(), freePort(t)
		data := filepath.Join(root, "db")
		killedChildAt(t, root, port, "migrated")
		if err := exec.Command(filepath.Join(root, "pgbin", "bin", "pg_ctl"), "stop", "-w", "-m", "immediate", "-D", data).Run(); err != nil {
			t.Fatal(err)
		}
		real := filepath.Join(t.TempDir(), "moved-db")
		if err := os.Rename(data, real); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(real, data); err != nil {
			t.Skipf("cannot create a symlink here: %v", err)
		}
		s, err := Open(ctx, Config{Root: root, Port: port})
		if s != nil {
			_ = s.Close()
		}
		if !errors.Is(err, ErrConfig) || !strings.Contains(err.Error(), "is a symbolic link to "+real) {
			t.Fatalf("want the symlink refusal naming %s, got %v", real, err)
		}
		if info, err := os.Lstat(data); err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("the link was replaced: %v", err)
		}
		if _, err := os.Stat(filepath.Join(real, "PG_VERSION")); err != nil {
			t.Fatalf("the real directory was touched: %v", err)
		}
	})
}

func firstStartEvent(t *testing.T, nativeID string) core.Event {
	t.Helper()
	g, err := core.NewIDGenerator(core.IDGeneratorConfig{Entropy: crand.Reader, Now: time.Now})
	if err != nil {
		t.Fatal(err)
	}
	e, err := g.NewEvent(core.NewEventParams{Source: core.SourceGit, NativeID: nativeID, Kind: core.KindCommitRecorded, OccurredAt: time.Unix(99, 0), Payload: json.RawMessage(`{"sha":"a"}`), ConnectorVersion: "test"})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// openAppendClose opens root (which must serve), appends one event and closes it, returning the
// event's seq.
func openAppendClose(t *testing.T, root string, port uint16) int64 {
	t.Helper()
	ctx := context.Background()
	s, err := Open(ctx, Config{Root: root, Port: port})
	if err != nil {
		t.Fatalf("Open must serve: %v", err)
	}
	sy, err := s.BeginSync(ctx, "git")
	if err != nil {
		t.Fatal(err)
	}
	r, inserted, err := sy.Append(ctx, firstStartEvent(t, "first-start-"+strconv.FormatInt(time.Now().UnixNano(), 10)))
	if err != nil || !inserted {
		t.Fatalf("append: inserted=%v err=%v", inserted, err)
	}
	if err = sy.Finish(ctx, nil, nil); err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	return r.Seq
}

// assertOneEventAt re-opens root and requires exactly one event, at seq (INV-31).
func assertOneEventAt(t *testing.T, root string, port uint16, seq int64) {
	t.Helper()
	ctx := context.Background()
	s, err := Open(ctx, Config{Root: root, Port: port})
	if err != nil {
		t.Fatalf("re-open: %v", err)
	}
	defer func() { _ = s.Close() }()
	var got []int64
	if err = s.ReadEvents(ctx, Filter{}, func(r Record) error { got = append(got, r.Seq); return nil }); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != seq {
		t.Fatalf("want one event at seq %d, got %v", seq, got)
	}
}

func assertStuckAdvice(t *testing.T, err error, data string) {
	t.Helper()
	want := data + " has no identity marker and did not answer as a ledger. If a proofbound was stopped during its first start, it holds no events: remove " + data + " and run again. If it is a ledger from before 2026-09-10, keep it and report this"
	if !errors.Is(err, ErrMigrate) || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "server log: "+serverLogPath(data)) {
		t.Fatalf("want the stuck-cluster advice, got %v", err)
	}
}

func writeMarkerText(t *testing.T, data, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(data, identityMarkerName), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func writeCanary(t *testing.T, dir string) string {
	t.Helper()
	p := filepath.Join(dir, "canary")
	if err := os.WriteFile(p, []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func assertCanary(t *testing.T, p string) {
	t.Helper()
	if got, err := os.ReadFile(p); err != nil || string(got) != "keep me" {
		t.Fatalf("the data directory was emptied: canary=%q err=%v", got, err)
	}
}

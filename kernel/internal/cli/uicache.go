package cli

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"github.com/kamisrini/proofbound/kernel/internal/projections"
	"hash"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	connectorsessions "github.com/kamisrini/proofbound/kernel/internal/connector/sessions"
)

// One store session per request, and a cache of what that session computes (CLI-INV-101,
// docs/plans/ui-speed-bench-change-spec.md §1a).

// uiCacheMaxAge bounds an entry whatever its fingerprint: waivers expire, and the sessions connector
// skips files modified in the last 10 minutes, so a session can become readable with no file change.
const uiCacheMaxAge = 5 * time.Minute

// uiCache holds the compute's output per resolved base; gen moves on every clear, so a compute that
// started before a POST never stores its result after it.
type uiCache struct {
	mu      sync.Mutex
	gen     int
	entries map[string]uiCacheEntry
	// paths are each claiming commit's own paths, by commit SHA (P8 §1a): immutable, so never cleared.
	paths codeMemo
}

type uiCacheEntry struct {
	repo, db [sha256.Size]byte
	lv       ledgerView
	note     string
}

func (c *uiCache) clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.gen++
	c.entries = nil
}

// storeCompute is the UI's compute: one store session that syncs (`sync all`'s steps), computes the
// audit and the promises, and reads the ledger draft of every claiming commit whose C1 line is not
// PASS; then the queue's folds, from git only.
func (s *uiServer) storeCompute(ctx context.Context, base string) (ledgerView, string, error) {
	ledger, err := openStore(ctx, s.root, s.databaseURL)
	if err != nil {
		return ledgerView{}, "", err
	}
	ctx = withProdOwners(ctx, ledger) // P11 (review M1): spec owners on every production surface
	syncNote := ""
	// The compute goes on after a sync error, as it did; the note reads as `sync all`'s stderr did.
	if err := syncOnStore(ctx, s.root, ledger, commandSyncAll, io.Discard); err != nil {
		syncNote = printableUnit(strings.TrimSpace(fmt.Sprintf("proofbound: %v", err)))
	}
	var lv ledgerView
	lv.Report, err = computeAudit(ctx, s.root, ledger, base)
	if err == nil {
		var events []promiseEvent
		if events, err = readPromiseEvents(ctx, ledger); err == nil {
			lv.Promises = computePromises(events)
			fillWhy(ctx, s.root, lv.Report.Head, lv.Promises)
			// P8 (CLI-INV-141..142): each proven promise's code since its proof, at the report's head.
			fillCodeSinceMemo(ctx, s.root, lv.Report.Head, lv.Promises, &s.cache.paths)
		}
	}
	if err == nil {
		lv.drafts, lv.prefetched = map[string]draftFile{}, map[string]bool{}
		for _, sha := range notPassing(lv.Report) {
			lv.prefetched[sha] = true
			if d, derr := ledgerDraft(ctx, ledger, sha); derr == nil {
				lv.drafts[sha] = d
			}
		}
		// Each waiting commit's clarity carry, in this one session (CLI-INV-111, CLI-INV-101): from
		// the period's base, with the covers its queue fold would review. A carry that cannot be
		// judged is left out, and the bench then asks in full.
		lv.folds = queueFolds(ctx, s.root, lv.Report)
		lv.carries = map[string]map[string][]clarityRecord{}
		if base := lv.Report.Base; sha40RE.MatchString(base) && len(lv.drafts) > 0 {
			if applyProjection(ctx, projections.New(), ledger) == nil {
				if sr, serr := newSignedRange(ctx, s.root, base); serr == nil {
					for sha := range lv.drafts {
						covers := lv.folds[sha].Covers
						if c, cerr := carriedClarityIn(ctx, s.root, ledger, sha, base, covers, sr, false); cerr == nil {
							lv.carries[carryKey(sha, base, covers)] = c
						}
					}
				}
			}
		}
	}
	if err = errors.Join(err, closeStore(ledger)); err != nil {
		return lv, syncNote, err
	}
	if lv.folds == nil {
		lv.folds = queueFolds(ctx, s.root, lv.Report)
	}
	return lv, syncNote, nil
}

// notPassing are the claiming commits whose C1 line is not PASS, in the report's order.
func notPassing(rep auditReport) []string {
	var out []string
	for _, c := range rep.Controls {
		if c.ID != "C1" {
			continue
		}
		for _, e := range c.Evidence {
			if !strings.HasPrefix(e.Text, checkPass+":") && !containsString(out, e.Commit) {
				out = append(out, e.Commit)
			}
		}
	}
	return out
}

// cachedCompute serves compute's output from the cache while the fingerprint holds and the entry is
// at most uiCacheMaxAge old; an error result is never kept. With DATABASE_URL the ledger has no local
// files to fingerprint, so every call computes.
func (s *uiServer) cachedCompute(compute func(ctx context.Context, base string) (ledgerView, string, error)) func(ctx context.Context, base string) (ledgerView, string, error) {
	return func(ctx context.Context, base string) (ledgerView, string, error) {
		if s.databaseURL != "" {
			lv, note, err := compute(ctx, base)
			lv.at = s.now()
			return lv, note, err
		}
		repo := uiRepoFingerprint(ctx, s.root)
		s.cache.mu.Lock()
		e, ok := s.cache.entries[base]
		gen := s.cache.gen
		s.cache.mu.Unlock()
		if ok && e.repo == repo && e.db == uiDBFingerprint(s.root) && !s.now().After(e.lv.at.Add(uiCacheMaxAge)) {
			return e.lv.detached(), e.note, nil
		}
		at := s.now()
		lv, note, err := compute(ctx, base)
		lv.at = at
		if err != nil {
			return lv, note, err
		}
		db := uiDBFingerprint(s.root)
		s.cache.mu.Lock()
		defer s.cache.mu.Unlock()
		if s.cache.gen == gen {
			if s.cache.entries == nil {
				s.cache.entries = map[string]uiCacheEntry{}
			}
			s.cache.entries[base] = uiCacheEntry{repo: repo, db: db, lv: lv.detached(), note: note}
		}
		return lv, note, nil
	}
}

// detached copies the report's slices a request writes in place (attachOutcomes, withReviewProofs),
// so no request changes the cached entry or another request's view.
func (lv ledgerView) detached() ledgerView {
	if lv.Report.Exceptions != nil {
		lv.Report.Exceptions = append(make([]auditException, 0, len(lv.Report.Exceptions)), lv.Report.Exceptions...)
	}
	if lv.Report.Roles != nil {
		lv.Report.Roles = append(make([]auditRole, 0, len(lv.Report.Roles)), lv.Report.Roles...)
	}
	return lv
}

// uiRepoFingerprint is the part read before the compute: the repository (HEAD, every ref, the
// worktree's status), the local actor (git identity and signing key), the files under .proofbound/
// other than the database's own, and the agent session files the sessions connector reads.
func uiRepoFingerprint(ctx context.Context, root string) [sha256.Size]byte {
	h := sha256.New()
	part := func(name, value string) { fmt.Fprintf(h, "%s\x00%d\x00%s\x00", name, len(value), value) }
	part("head", gitOutput(ctx, root, "rev-parse", "HEAD"))
	part("refs", gitOutput(ctx, root, "for-each-ref", "--format=%(refname) %(objectname)"))
	part("status", gitOutput(ctx, root, "status", "--porcelain=v1", "-z", "--untracked-files=all"))
	part("user.name", gitOutput(ctx, root, "config", "--get", "user.name"))
	part("user.email", gitOutput(ctx, root, "config", "--get", "user.email"))
	// The acting key (CLI-INV-131): a switch is a different compute, so C3 is never another key's.
	if p, err := signingKeyPath(ctx); err == nil {
		part("key", p+"\x00"+statLine(p, p))
	}
	if k, ok := actingKeyOf(ctx); ok {
		part("acting", k.path+"\x00"+k.stale)
	}
	part("state", stateFiles(stateRoot(root)))
	if home, err := os.UserHomeDir(); err == nil {
		part("sessions", sessionFiles(connectorsessions.ProjectDir(home, root)))
	}
	return sum(h)
}

// uiDBFingerprint is the part read after the store is closed: the embedded database's control file
// and its write-ahead log segments (fixed size, so their mtimes are what moves).
func uiDBFingerprint(root string) [sha256.Size]byte {
	h := sha256.New()
	db := filepath.Join(stateRoot(root), "db")
	fmt.Fprintf(h, "pg_control\x00%s\x00", statLine("", filepath.Join(db, "global", "pg_control")))
	if entries, err := os.ReadDir(filepath.Join(db, "pg_wal")); err == nil {
		for _, e := range entries {
			if info, err := e.Info(); err == nil {
				fmt.Fprintf(h, "wal\x00%s\x00%d\x00", e.Name(), info.ModTime().UnixNano())
			}
		}
	}
	return sum(h)
}

func sum(h hash.Hash) [sha256.Size]byte {
	var out [sha256.Size]byte
	copy(out[:], h.Sum(nil))
	return out
}

// statLine is "<name> <size> <mtime>", or "" when the file is absent.
func statLine(name, p string) string {
	info, err := os.Stat(p)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%s %d %d", name, info.Size(), info.ModTime().UnixNano())
}

// stateFiles lists every file under .proofbound/ with its size and mtime, except the database's own.
func stateFiles(dir string) string {
	skip := map[string]bool{"db": true, "pgbin": true, "pgrun": true, "db.log": true, "db.lock": true}
	var b strings.Builder
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		if rel != "." && !strings.Contains(filepath.ToSlash(rel), "/") && skip[rel] {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() {
			b.WriteString(statLine(filepath.ToSlash(rel), p) + "\n")
		}
		return nil
	})
	return b.String()
}

// sessionFiles lists the top-level *.jsonl files of the agent sessions folder.
func sessionFiles(dir string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	var lines []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".jsonl") {
			lines = append(lines, statLine(e.Name(), filepath.Join(dir, e.Name())))
		}
	}
	sort.Strings(lines)
	return strings.Join(lines, "\n")
}

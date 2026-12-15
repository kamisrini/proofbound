package cli

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	connectorintent "github.com/kamisrini/proofbound/kernel/internal/connector/intent"
	connectorsessions "github.com/kamisrini/proofbound/kernel/internal/connector/sessions"
	"github.com/kamisrini/proofbound/kernel/internal/store"
	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// docs/plans/ui-speed-bench-change-spec.md §3: one store session per request and its cache
// (CLI-INV-101), the queue listing a change once (CLI-INV-102), and promise lines and lock files on
// the bench (CLI-INV-103).

// CLI-INV-101: a page load opens the store once, a covering-review bench page also opens it once,
// and a second identical GET opens it zero times (the real compute, through the openStore seam).
func TestUIOneStoreSession(t *testing.T) {
	ctx := context.Background()
	t.Setenv("HOME", t.TempDir())
	uiKey(t)
	r := taskRepo(t)
	if err := initKit(ctx, r, "speckit", "project-owner", io.Discard); err != nil {
		t.Fatal(err)
	}
	for _, hook := range []string{"commit-msg", "prepare-commit-msg"} {
		_ = os.Remove(filepath.Join(r, ".git", "hooks", hook))
	}
	uiWrite(t, r, "specs/001-x/spec.md", "# Feature: X\n\n- **FR-001**: System MUST export.\n")
	uiWrite(t, r, "specs/001-x/tasks.md", "- [ ] T001 Export\n")
	base := uiCommit(t, r, "owner", "specify 001-x")
	uiWrite(t, r, "src/a.sh", "a\n")
	w := uiCommit(t, r, "agent-a", "T001 skeleton\n\nIntent: sdd:001-x")
	uiWrite(t, r, "src/a.sh", "a\nb\n")
	l := uiCommit(t, r, "agent-a", "T002 export\n\nIntent: sdd:001-x")

	dbDir := t.TempDir()
	opens := 0
	old := openStore
	openStore = func(ctx context.Context, root, databaseURL string) (*store.Store, error) {
		opens++
		return store.Open(ctx, store.Config{Root: dbDir, Port: ephemeralPort(t)})
	}
	t.Cleanup(func() { openStore = old })

	s := newUIServer(r, "", base, 4242)
	get := func(path string) (int, string) {
		w := uiRequest(s, "GET", path, "127.0.0.1:4242", "", s.token, "")
		return w.Code, w.Body.String()
	}
	code, body := get("/review?commit=" + l)
	if code != http.StatusOK || !strings.Contains(body, "review of the whole change") || !strings.Contains(body, w[:12]) {
		t.Fatalf("the covering review of %s: %d\n%s", l[:12], code, body)
	}
	if opens != 1 {
		t.Errorf("a covering-review bench page opened the store %d times, want 1", opens)
	}
	if code, _ := get("/review?commit=" + l); code != http.StatusOK || opens != 1 {
		t.Errorf("a second identical GET opened the store %d more time(s) (%d)", opens-1, code)
	}
	if code, _ := get("/audit"); code != http.StatusOK || opens != 1 {
		t.Errorf("the Audit room after the bench opened the store %d more time(s) (%d)", opens-1, code)
	}
}

// cacheFixture is a server whose compute is the cache over a counting compute.
type cacheFixture struct {
	root  string
	s     *uiServer
	calls int
	err   error
	now   time.Time
}

func newCacheFixture(t *testing.T) *cacheFixture {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	uiKey(t)
	f := &cacheFixture{root: taskRepo(t), now: time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)}
	uiWrite(t, f.root, "README.md", "x\n")
	uiWrite(t, f.root, ".gitignore", ".proofbound/\n")
	first := uiCommit(t, f.root, "a", "one")
	uiWrite(t, f.root, "src/a.sh", "a\n")
	head := uiCommit(t, f.root, "a", "two")
	f.s = newUIServer(f.root, "", first, 4242)
	f.s.now = func() time.Time { return f.now }
	f.s.compute = f.s.cachedCompute(func(ctx context.Context, base string) (ledgerView, string, error) {
		f.calls++
		if f.err != nil {
			return ledgerView{}, "", f.err
		}
		return ledgerView{Report: auditReport{Schema: auditSchema, Base: base, Head: head, Exceptions: []auditException{}}}, "", nil
	})
	return f
}

func (f *cacheFixture) get(t *testing.T) {
	t.Helper()
	w := uiRequest(f.s, "GET", "/audit?format=json", "127.0.0.1:4242", "", f.s.token, "")
	if f.err == nil && w.Code != http.StatusOK {
		t.Fatalf("GET: %d %s", w.Code, w.Body.String())
	}
}

// CLI-INV-101: after a cached GET, each part of the fingerprint, a POST and the 5-minute cap make the
// next GET compute again; with nothing touched, it is served from the cache.
func TestUICacheInvalidation(t *testing.T) {
	later := func(p string) {
		at := time.Now().Add(time.Hour)
		_ = os.Chtimes(p, at, at)
	}
	parts := []struct {
		name  string
		touch func(t *testing.T, f *cacheFixture)
	}{
		{"nothing touched (neutral)", nil},
		{"a new commit", func(t *testing.T, f *cacheFixture) {
			// On a detached HEAD a commit moves no ref, so only HEAD itself tells.
			uiGit(t, f.root, "checkout", "-q", "--detach")
			f.get(t)
			if f.calls != 1 {
				t.Fatalf("detaching HEAD computed again: %d", f.calls)
			}
			uiCommit(t, f.root, "a", "three")
		}},
		{"a new tag", func(t *testing.T, f *cacheFixture) { uiGit(t, f.root, "tag", "v9") }},
		{"an untracked worktree file", func(t *testing.T, f *cacheFixture) { uiWrite(t, f.root, "notes/new.txt", "n\n") }},
		{"a new file under .proofbound/drafts", func(t *testing.T, f *cacheFixture) {
			uiWrite(t, f.root, ".proofbound/drafts/x/draft.json", "{}\n") // ignored: git status does not see it
		}},
		{"a touched pg_control", func(t *testing.T, f *cacheFixture) {
			later(filepath.Join(f.root, ".proofbound", "db", "global", "pg_control"))
		}},
		{"a new session file", func(t *testing.T, f *cacheFixture) {
			home, _ := os.UserHomeDir()
			uiWrite(t, connectorsessions.ProjectDir(home, f.root), "s2.jsonl", "{}\n")
		}},
		{"a replaced key file", func(t *testing.T, f *cacheFixture) {
			p, _ := pbwarranty.KeyPath()
			_ = os.Remove(p)
			if _, err := pbwarranty.InitKey(p); err != nil {
				t.Fatal(err)
			}
			later(p)
		}},
		{"a changed user.name", func(t *testing.T, f *cacheFixture) { uiGit(t, f.root, "config", "user.name", "someone-else") }},
		{"a POST", func(t *testing.T, f *cacheFixture) {
			uiRequest(f.s, "POST", "/act/preview", "127.0.0.1:4242", "http://127.0.0.1:4242", f.s.token, "not json")
		}},
		{"a clock 5 minutes and 1 second later", func(t *testing.T, f *cacheFixture) {
			f.now = f.now.Add(5*time.Minute + time.Second)
		}},
	}
	for _, p := range parts {
		t.Run(p.name, func(t *testing.T) {
			f := newCacheFixture(t)
			uiWrite(t, f.root, ".proofbound/db/global/pg_control", "control\n")
			home, _ := os.UserHomeDir()
			uiWrite(t, connectorsessions.ProjectDir(home, f.root), "s1.jsonl", "{}\n")
			f.get(t)
			f.get(t)
			if f.calls != 1 {
				t.Fatalf("an identical GET computed again: %d computes", f.calls)
			}
			if p.touch == nil {
				f.now = f.now.Add(5 * time.Minute) // at the cap, not past it
				f.get(t)
				if f.calls != 1 {
					t.Errorf("nothing touched, yet the GET computed again: %d computes", f.calls)
				}
				return
			}
			p.touch(t, f)
			f.get(t)
			if f.calls != 2 {
				t.Errorf("after %s the GET was served from the cache: %d computes", p.name, f.calls)
			}
		})
	}
}

// CLI-INV-101: a compute that fails (ErrLocked included) is not cached; with DATABASE_URL every GET
// computes.
func TestUICacheErrorsAndExternalDB(t *testing.T) {
	for _, err := range []error{errors.New("audit failed"), store.ErrLocked} {
		f := newCacheFixture(t)
		f.err = err
		if _, _, got := f.s.compute(context.Background(), "b"); !errors.Is(got, err) {
			t.Fatalf("the compute's error was lost: %v", got)
		}
		f.err = nil
		for i := 0; i < 2; i++ {
			if _, _, got := f.s.compute(context.Background(), "b"); got != nil {
				t.Fatal(got)
			}
		}
		if f.calls != 2 {
			t.Errorf("%v: %d computes, want the failed one, then one kept", err, f.calls)
		}
	}
	f := newCacheFixture(t)
	f.s.databaseURL = "postgres://example.invalid/ledger"
	for i := 0; i < 3; i++ {
		f.get(t)
	}
	if f.calls != 3 {
		t.Errorf("with DATABASE_URL: %d computes for 3 GETs", f.calls)
	}
}

// foldFixture: three waiting commits t1..t3 of sdd:x by agent-a (t3 optionally by someone else),
// with fake drafts owned by spec-owner, and the local actor "rev" declared.
type foldFixture struct {
	root, base string
	t          []string
	s          *uiServer
	rep        auditReport
}

func newFoldFixture(t *testing.T, authors []string, claims []string) *foldFixture {
	t.Helper()
	key := uiKey(t)
	f := &foldFixture{root: taskRepo(t)}
	uiWrite(t, f.root, ".proofbound/keys/rev.pub", pbwarranty.PubLine(key.Public().(ed25519.PublicKey)))
	f.base = uiCommit(t, f.root, "owner", "keys")
	f.rep = auditReport{Schema: auditSchema, Base: f.base, Exceptions: []auditException{}}
	c1 := auditControl{ID: "C1"}
	for i, author := range authors {
		// A claim written "PASS <claim>" is a commit `check` passes, and it changes t1's file.
		claim, pass := strings.CutPrefix(claims[i], "PASS ")
		file, state := fmt.Sprintf("src/t%d.sh", i+1), "NO REVIEW: no readiness gate"
		if pass {
			file, state = "src/t1.sh", "PASS: sdd:x"
		}
		uiWrite(t, f.root, file, fmt.Sprintf("t%d\n", i+1))
		sha := uiCommit(t, f.root, author, fmt.Sprintf("T00%d step %d\n\n%s", i+1, i+1, claim))
		f.t = append(f.t, sha)
		f.rep.Commits = append(f.rep.Commits, auditCommit{Commit: sha, Subject: fmt.Sprintf("T00%d step %d", i+1, i+1), Author: author, Class: classClaimed, Agents: []string{}})
		c1.Evidence = append(c1.Evidence, auditEvidence{Commit: sha, Text: state})
		// As computeAudit fills it: what a review of the whole change covers is read from here.
		word, reason, _ := strings.Cut(state, ": ")
		f.rep.reviewStates = append(f.rep.reviewStates, checkLine{commit: sha, state: word, reason: reason})
	}
	f.rep.Head = f.t[len(f.t)-1]
	f.rep.Controls = []auditControl{c1}
	f.s = newUIServer(f.root, "", f.base, 4242)
	f.s.compute = func(ctx context.Context, base string) (ledgerView, string, error) {
		return ledgerView{Report: f.rep}, "", nil
	}
	f.s.drafts = func(ctx context.Context, shas []string) (map[string]draftFile, error) {
		out := map[string]draftFile{}
		for _, sha := range shas {
			ci, req := fixtureRefs("x")
			out[sha] = draftFile{Commit: sha,
				Verdicts: []draftVerdict{{ChangeIntent: ci, Requirements: []connectorintent.Reference{req}, Obligations: []draftVerdictObligation{{ObligationID: "O-FR-001", Statement: "it exports"}}}},
				Reviews:  []draftReview{{Requirement: req, DeclaredOwner: "spec-owner", Obligations: []draftReviewObligation{{ObligationID: "O-FR-001", Statement: "it exports"}}}}}
		}
		return out, nil
	}
	return f
}

func (f *foldFixture) queue(t *testing.T) reviewPage {
	t.Helper()
	w := uiRequest(f.s, "GET", "/review?format=json", "127.0.0.1:4242", "", f.s.token, "")
	var p reviewPage
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &p) != nil {
		t.Fatalf("queue: %d %s", w.Code, w.Body.String())
	}
	return p
}

func queueShas(p reviewPage) []string {
	var out []string
	for _, it := range p.Queue {
		out = append(out, it.Commit.Commit)
	}
	return out
}

// CLI-INV-102: a change built in three task commits is listed once, under its latest commit, naming
// the other two; a two-claim commit stays listed; a person who may not review the latest commit, or
// the whole change, sees each commit listed; a folded commit opened directly says so and links.
func TestQueueFoldsAChange(t *testing.T) {
	x := "Intent: sdd:x"
	f := newFoldFixture(t, []string{"agent-a", "agent-a", "agent-a"}, []string{x, x, x})
	p := f.queue(t)
	if got := queueShas(p); len(got) != 1 || got[0] != f.t[2] {
		t.Fatalf("queue = %v, want only %s", got, f.t[2][:12])
	}
	if also := p.Queue[0].AlsoCovers; len(also) != 2 || also[0].Commit != f.t[0] || also[1].Commit != f.t[1] {
		t.Errorf("the entry covers %+v, want t1 and t2", also)
	}
	w := uiRequest(f.s, "GET", "/review", "127.0.0.1:4242", "", f.s.token, "")
	if body := w.Body.String(); !strings.Contains(body, "Reviews the whole change: also covers <code>"+f.t[0][:12]+"</code> T001 step 1, <code>"+f.t[1][:12]+"</code> T002 step 2") {
		t.Errorf("the queue entry does not name the folded commits:\n%s", body)
	}
	// Opening a folded commit still works, with the note and a link to the covering commit.
	w = uiRequest(f.s, "GET", "/review?commit="+f.t[0], "127.0.0.1:4242", "", f.s.token, "")
	link := uiLinkHTML(f.base, "/review", "commit", f.t[2])
	if body := w.Body.String(); w.Code != http.StatusOK || !strings.Contains(body, "This judges every promise of sdd:x against this commit alone. To review the whole change, open <a href=\""+link+"\"><code>"+f.t[2][:12]+"</code></a>.") {
		t.Errorf("opening a folded commit: %d\n%s", w.Code, body)
	}

	// Rule 1: a W claiming sdd:x and sdd:y stays listed.
	f = newFoldFixture(t, []string{"agent-a", "agent-a", "agent-a"}, []string{x, x + "\nIntent: sdd:y", x})
	if got := queueShas(f.queue(t)); len(got) != 2 || got[0] != f.t[1] || got[1] != f.t[2] {
		t.Errorf("with a two-claim commit the queue = %v, want t2 and t3", got)
	}
	// Rule 3: the person authored L, so L is not in their queue: t1 and t2 stay listed.
	f = newFoldFixture(t, []string{"agent-a", "agent-a", "rev"}, []string{x, x, x})
	if got := queueShas(f.queue(t)); len(got) != 2 || got[0] != f.t[0] || got[1] != f.t[1] {
		t.Errorf("a person who authored L sees %v, want t1 and t2", got)
	}
	// Rule 4: the person authored t1, so they may not review the whole change: t2 and t3 each listed.
	f = newFoldFixture(t, []string{"rev", "agent-a", "agent-a"}, []string{x, x, x})
	if got := queueShas(f.queue(t)); len(got) != 2 || got[0] != f.t[1] || got[1] != f.t[2] {
		t.Errorf("a person who may not review the whole change sees %v, want t2 and t3", got)
	}
	// A review of L could not start from the base (code review F1): a PASS commit of the change in
	// between changes t1's file, so the intervening rule refuses it; every waiting commit stays listed.
	f = newFoldFixture(t, []string{"agent-a", "agent-a", "agent-a", "agent-a"}, []string{x, "PASS " + x, x, x})
	if got := queueShas(f.queue(t)); len(got) != 3 || got[0] != f.t[0] || got[1] != f.t[2] || got[2] != f.t[3] {
		t.Errorf("with a review of L refused, the queue = %v, want t1, t3 and t4", got)
	}
}

// CLI-INV-101 (code review F2): a cached draft is never changed by a request: a saved local draft
// merged into one page is gone from the next once it is deleted.
func TestCachedDraftsStayLedgerDrafts(t *testing.T) {
	f := newFoldFixture(t, []string{"agent-a"}, []string{"Intent: sdd:x"})
	sha := f.t[0]
	ledgerDrafts, _ := f.s.drafts(context.Background(), []string{sha})
	f.s.compute = f.s.cachedCompute(func(ctx context.Context, base string) (ledgerView, string, error) {
		return ledgerView{Report: f.rep, drafts: ledgerDrafts, prefetched: map[string]bool{sha: true}}, "", nil
	})
	f.s.drafts = func(context.Context, []string) (map[string]draftFile, error) {
		return nil, errors.New("the store was opened for a prefetched draft")
	}
	saved := ledgerDrafts[sha].detached()
	saved.Verdicts[0].Obligations[0].Outcome = "NOT_SATISFIED"
	saved.Reviews[0].Obligations[0].Outcome, saved.Reviews[0].Obligations[0].Finding = "AMBIGUOUS", "unclear"
	raw, _ := json.Marshal(saved)
	uiWrite(t, f.root, ".proofbound/drafts/"+sha+"/draft.json", string(raw))
	page := func() string {
		w := uiRequest(f.s, "GET", "/review?commit="+sha, "127.0.0.1:4242", "", f.s.token, "")
		if w.Code != http.StatusOK {
			t.Fatalf("bench: %d %s", w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	if body := page(); !strings.Contains(body, `value="NOT_SATISFIED" checked`) || !strings.Contains(body, `value="AMBIGUOUS" checked`) {
		t.Fatalf("the saved draft was not loaded:\n%s", body)
	}
	if err := os.RemoveAll(filepath.Join(f.root, ".proofbound", "drafts", sha)); err != nil {
		t.Fatal(err)
	}
	if body := page(); strings.Contains(body, "\" checked>") || strings.Contains(body, `value="unclear"`) {
		t.Errorf("a deleted saved draft still shows: the cached ledger draft was changed:\n%s", body)
	}
}

// CLI-INV-103: a Spec Kit promise's card points at the added lines that name its key as a whole
// token, never in Markdown or the change's spec folder; another promise id shows nothing.
func TestPromiseLinesNameTheirKey(t *testing.T) {
	uiKey(t)
	root := taskRepo(t)
	base := uiCommit(t, root, "owner", "start")
	uiWrite(t, root, "specs/x/spec.md", "- **FR-001**: one\n- **FR-003**: three\n")
	uiWrite(t, root, "specs/x/tasks.md", "- [ ] T001\n")
	uiWrite(t, root, "specs/x/contracts/api.yaml", "# FR-001 in the spec folder\n")
	uiWrite(t, root, "README.md", "FR-001 in Markdown\n")
	uiWrite(t, root, "test/a.test.js", "it(\"FR-003 exports\", () => {});\nit(\"FR-003: again\", () => {});\n")
	uiWrite(t, root, "src/near.js", "// FR-0031 FR-003-a fr-003 xFR-004 FR-004_b\n")
	sha := uiCommit(t, root, "agent-a", "build x\n\nIntent: sdd:x")
	s := newUIServer(root, "", base, 4242)
	s.compute = func(ctx context.Context, b string) (ledgerView, string, error) {
		return ledgerView{Report: auditReport{Schema: auditSchema, Base: base, Head: sha, Commits: []auditCommit{{Commit: sha, Author: "agent-a", Class: classClaimed, Agents: []string{}}},
			Controls: []auditControl{{ID: "C1", Evidence: []auditEvidence{{Commit: sha, Text: "NO REVIEW: x"}}}}, Exceptions: []auditException{}}}, "", nil
	}
	s.drafts = func(ctx context.Context, shas []string) (map[string]draftFile, error) {
		obl := func(ids ...string) []draftVerdictObligation {
			var out []draftVerdictObligation
			for _, id := range ids {
				out = append(out, draftVerdictObligation{ObligationID: id, Statement: "s " + id})
			}
			return out
		}
		return map[string]draftFile{sha: {Commit: sha,
			Verdicts: []draftVerdict{{Obligations: obl("O-FR-003", "O-FR-001", "O-FR-004", "O-2-1")}},
			Reviews:  []draftReview{{DeclaredOwner: "spec-owner", Obligations: []draftReviewObligation{{ObligationID: "O-FR-003", Statement: "s O-FR-003"}}}}}}, nil
	}
	w := uiRequest(s, "GET", "/review?commit="+sha, "127.0.0.1:4242", "", s.token, "")
	body := w.Body.String()
	if w.Code != http.StatusOK {
		t.Fatalf("bench: %d\n%s", w.Code, body)
	}
	link := `<a href="#the-change" class="jump" data-jump-path="test/a.test.js" data-jump-line="1" data-jump-key="FR-003">Lines that name FR-003 (2)</a>`
	if n := strings.Count(body, link); n != 2 {
		t.Errorf("FR-003's link appears %d times, want once on each of its two cards:\n%s", n, body)
	}
	if n := strings.Count(body, `data-keys="FR-003"`); n != 2 {
		t.Errorf("%d lines carry FR-003, want 2", n)
	}
	for _, key := range []string{"FR-001", "FR-004"} {
		if !strings.Contains(body, "No line in this change names "+key) {
			t.Errorf("%s: no \"No line\" text", key)
		}
	}
	if strings.Contains(body, "names 2-1") || strings.Contains(body, "name O-2-1") {
		t.Error("an OpenSpec promise got a line text")
	}
	for in, key := range map[string]string{"FR-003 exports": "FR-003", "FR-0031": "FR-003", "FR-003-a": "FR-003", "fr-003": "FR-003", "xFR-004": "FR-004", "FR-004_b": "FR-004", "(FR-004)": "FR-004", "FR-004": "FR-004"} {
		want := in == "FR-003 exports" || in == "(FR-004)" || in == "FR-004"
		if got := namesKey(in, key); got != want {
			t.Errorf("namesKey(%q, %q) = %v, want %v", in, key, got, want)
		}
	}
}

// CLI-INV-103: a lock file is its header and one summary line with its flag counts, outside the
// 1,500-line view, and a jump into it lands on its header.
func TestLockFileSummarised(t *testing.T) {
	root := taskRepo(t)
	uiCommit(t, root, "owner", "start")
	var lock strings.Builder
	for i := 0; i < 2000; i++ {
		fmt.Fprintf(&lock, "\"dep-%d\": \"1.0.%d\",\n", i, i)
	}
	uiWrite(t, root, "package-lock.json", lock.String())
	uiWrite(t, root, "src/z.js", "const z = 1;\n")
	sha := uiCommit(t, root, "agent-a", "deps\n\nIntent: sdd:x")
	flags := lineFlags{}
	flags.add("package-lock.json", "lines 1-3", flagArea)
	flags.add("package-lock.json", "lines 10-14", flagTests)
	view, past := benchDiffUnit(context.Background(), root, oneCommitUnit(context.Background(), root, sha), flags)
	header, summary, z := -1, -1, -1
	for i, l := range view {
		switch {
		case l.Path == "package-lock.json" && l.Kind == "file" && l.Line == 0:
			header = i
		case l.Path == "package-lock.json":
			if summary != -1 || l.Kind != "lock" {
				t.Errorf("a second line of the lock file is shown: %+v", l)
			}
			summary = i
		case l.Path == "src/z.js" && l.Kind == "add":
			z = i
		}
		if strings.Contains(l.Text, "more lines; run") {
			t.Errorf("the lock file used the view's budget: %q", l.Text)
		}
	}
	if header < 0 || summary != header+1 {
		t.Fatalf("header %d, summary %d:\n%+v", header, summary, view[:min(len(view), 30)])
	}
	parent := uiGit(t, root, "rev-parse", sha+"^")
	if want := "2000 changed lines of a lock file, not shown (git diff " + parent[:12] + " " + sha[:12] + " -- package-lock.json); 3 outside the area, 5 not tested"; view[summary].Text != want {
		t.Errorf("summary = %q, want %q", view[summary].Text, want)
	}
	if z < 0 || len(past) != 0 {
		t.Errorf("src/z.js after the lock file is not in the view (%d), or flags listed past it: %v", z, past)
	}
	// A jump to a line of the lock file finds no line of its own and lands on the header (app.js).
	for i, l := range view {
		if l.Path == "package-lock.json" && l.Line == jumpLineOf("lines 1-3") && i != header {
			t.Errorf("a line of the lock file takes the jump: %+v", l)
		}
	}
	if lineID(view[header].Path, view[header].Line) == lineID(view[summary].Path, view[summary].Line) {
		t.Error("the summary shares the header's id")
	}
}

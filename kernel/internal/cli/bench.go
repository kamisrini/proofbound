package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// The Review bench's background job and reading aids (docs/plans/ui-reviewer-spec.md R1).

// benchJob is the one job a server runs at a time: the tests of a commit, or a seal (which runs them
// first). It lives on the server, not on a request: closing the tab does not stop it (§1.1, F6).
type benchJob struct {
	Kind    string         `json:"kind"` // "tests" or "seal"
	Commit  string         `json:"commit"`
	Running bool           `json:"running"`
	Lines   []string       `json:"lines"`
	Error   string         `json:"error,omitempty"`
	Result  map[string]any `json:"result,omitempty"`
}

type benchJobs struct {
	mu  sync.Mutex
	job *benchJob
	wg  sync.WaitGroup
}

var errJobRunning = errors.New("a test run or a seal is already running on this server; wait for it to finish")

// start begins fn as the server's job, refusing while another runs.
func (b *benchJobs) start(life context.Context, kind, commit string, fn func(ctx context.Context, say func(string)) (map[string]any, error)) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.job != nil && b.job.Running {
		return errJobRunning
	}
	job := &benchJob{Kind: kind, Commit: commit, Running: true, Lines: []string{}}
	b.job = job
	b.wg.Add(1)
	go func() {
		defer b.wg.Done()
		say := func(line string) {
			b.mu.Lock()
			job.Lines = append(job.Lines, printableText(line))
			b.mu.Unlock()
		}
		result, err := fn(life, say)
		b.mu.Lock()
		defer b.mu.Unlock()
		job.Running, job.Result = false, result
		if err != nil {
			job.Error = printableText(err.Error())
		}
	}()
	return nil
}

// snapshot is the current job for commit (any commit when commit is empty), copied.
func (b *benchJobs) snapshot(commit string) (benchJob, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.job == nil || commit != "" && b.job.Commit != commit {
		return benchJob{}, false
	}
	out := *b.job
	out.Lines = append([]string{}, b.job.Lines...)
	return out, true
}

// serveJob is GET /review/job?commit=: read-only (§1.1, F6).
func (s *uiServer) serveJob(w http.ResponseWriter, r *http.Request) {
	job, ok := s.jobs.snapshot(r.URL.Query().Get("commit"))
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"none": true})
		return
	}
	writeJSON(w, http.StatusOK, job)
}

// keepTestsDecisions copies the reviewer's decisions from old onto a fresh run, matched by path and
// lines; a hunk that is now caught needs none.
func keepTestsDecisions(fresh testsResult, old *testsResult) testsResult {
	if old == nil {
		return fresh
	}
	given := map[string]testsHunk{}
	for _, h := range old.Hunks {
		given[areaHunk{Path: h.Path, Lines: h.Lines}.key()] = h
	}
	for i := range fresh.Hunks {
		h := &fresh.Hunks[i]
		if h.Result == testsCaught {
			continue
		}
		if d, ok := given[areaHunk{Path: h.Path, Lines: h.Lines}.key()]; ok {
			h.Decision, h.Reason = d.Decision, d.Reason
		}
	}
	return fresh
}

// writeLocalDraft writes the bench's draft.json for sha.
func writeLocalDraft(root, sha string, d draftFile) error {
	body, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	dir := draftDir(root, sha)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".draft-*.json")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(append(body, '\n')); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	_ = os.Chmod(tmp.Name(), 0o644)
	return os.Rename(tmp.Name(), filepath.Join(dir, "draft.json"))
}

// --- the flags on the code (§1.3) ---

const (
	flagArea  = "outside the area"
	flagTests = "not tested"
	flagProv  = "no recorded agent edit"
)

// diffLine is one line of "The change", with the flags of an added line.
type diffLine struct {
	Text  string   `json:"text"`
	Kind  string   `json:"kind"` // "add", "del", "hunk", "file", ""
	Flags []string `json:"flags,omitempty"`
	// Path and Line place an added line (Line is its new line number) and a file's "+++" header
	// (Line 0), so a decision box can show its part in the code (§10.2).
	Path string `json:"path,omitempty"`
	Line int    `json:"line,omitempty"`
	// Keys are the Spec Kit promise keys an added line names (CLI-INV-103).
	Keys []string `json:"keys,omitempty"`
	// FoldOpen starts a folded run of lines with its summary and FoldClose ends one (CLI-INV-112);
	// Agent holds the agent reviewer's notes on this line (CLI-INV-114).
	FoldOpen  string   `json:"fold_open,omitempty"`
	FoldClose bool     `json:"fold_close,omitempty"`
	Agent     []string `json:"agent,omitempty"`
}

// lineSpan reads the hunk labels of the area and tests checks: "line 3", "lines 1-39", or a whole-file
// label ("file added"); removed lines and summaries carry no added line.
func lineSpan(label string) (lo, hi int, whole, ok bool) {
	switch label {
	case "file added", "file deleted", "binary file", "mode change", "whole file":
		return 0, 0, true, true
	}
	rest, found := strings.CutPrefix(label, "lines ")
	if !found {
		if rest, found = strings.CutPrefix(label, "line "); !found {
			return 0, 0, false, false
		}
	}
	a, b, has := strings.Cut(rest, "-")
	lo, err := strconv.Atoi(a)
	if err != nil {
		return 0, 0, false, false
	}
	hi = lo
	if has {
		if hi, err = strconv.Atoi(b); err != nil {
			return 0, 0, false, false
		}
	}
	return lo, hi, false, true
}

// diffGitPath reads the path of a "diff --git a/P b/P" line (renames are off, so both sides name the
// same path), quoted or not; "" when it cannot.
func diffGitPath(l string) string {
	rest := strings.TrimPrefix(l, "diff --git ")
	if strings.HasPrefix(rest, `"`) {
		q, err := strconv.QuotedPrefix(rest)
		if err != nil {
			return ""
		}
		a, err := strconv.Unquote(q)
		if err != nil {
			return ""
		}
		return strings.TrimPrefix(a, "a/")
	}
	if n := len(rest) - 5; n > 0 && n%2 == 0 && strings.HasPrefix(rest, "a/") {
		p := rest[2 : 2+n/2]
		if rest[2+n/2:] == " b/"+p {
			return p
		}
	}
	return ""
}

// testsSummary is the tests' run in one plain sentence, one per baseline and whole-change result,
// never claiming a run that did not happen (code review F2).
func testsSummary(t testsResult) string {
	switch t.Baseline {
	case testsFail:
		return "The tests fail on this change as it is, so nothing more was tried. The review will need work."
	case testsTimeout:
		return "The tests did not finish on this change (they ran out of time), so nothing more was tried. The review will need work."
	case testsUnreliable:
		return "The tests gave different results when run again on the same change, so none of their results can be trusted. The review will need work."
	case testsPass:
	default:
		return "The tests' result on this change is unknown (" + t.Baseline + ")."
	}
	if len(t.Hunks) == 0 {
		return "The tests pass on this change. It has no new code for them to check."
	}
	switch t.Whole {
	case testsCaught:
		return "The tests pass on this change. With all the new code removed, they fail, so they do test it."
	case testsNotCaught:
		return "The tests pass on this change, and they still pass with all the new code removed: they do not test this change. The review will need work."
	case testsUndoFailed:
		return "The tests pass on this change. Proofbound could not remove all the new code at once, so that check was not made."
	default:
		return "The tests pass on this change. Removing all the new code at once was not tried."
	}
}

// jumpLineOf is the new line a decision box's "Show in the code" goes to: the first line of its part,
// or 0 (the file's "+++" header) for a whole-file part (ui-reviewer-spec §10.2).
func jumpLineOf(label string) int {
	if lo, _, whole, ok := lineSpan(label); ok && !whole {
		return lo
	}
	return 0
}

// lineFlags maps path → new line number (0: every line) → flags.
type lineFlags map[string]map[int][]string

func (f lineFlags) add(path, label, flag string) {
	lo, hi, whole, ok := lineSpan(label)
	if !ok {
		return
	}
	if f[path] == nil {
		f[path] = map[int][]string{}
	}
	if whole {
		f[path][0] = appendOnce(f[path][0], flag)
		return
	}
	for n := lo; n <= hi && n-lo < 100000; n++ {
		f[path][n] = appendOnce(f[path][n], flag)
	}
}

func (f lineFlags) at(path string, n int) []string {
	var out []string
	for _, fl := range f[path][0] {
		out = appendOnce(out, fl)
	}
	for _, fl := range f[path][n] {
		out = appendOnce(out, fl)
	}
	return out
}

func appendOnce(list []string, s string) []string {
	if containsString(list, s) {
		return list
	}
	return append(list, s)
}

// benchFlags gathers the flags of a draft: area hunks, tests hunks not caught, lines no session wrote.
func benchFlags(d draftFile) lineFlags {
	f := lineFlags{}
	for _, a := range d.OutOfArea {
		f.add(a.Path, a.Lines, flagArea)
	}
	if d.Tests != nil {
		for _, h := range d.Tests.Hunks {
			if h.Result != testsCaught {
				f.add(h.Path, h.Lines, flagTests)
			}
		}
	}
	if d.Provenance != nil {
		for _, pf := range d.Provenance.Files {
			for _, n := range pf.Unrecorded {
				f.add(pf.Path, "line "+strconv.Itoa(n), flagProv)
			}
		}
	}
	return f
}

// benchDiff is the change a reviewer reads, line by line with flags; flagged added lines past the
// 1,500-line cut are listed instead (§1.3, F11).
func benchDiff(ctx context.Context, root, sha string, flags lineFlags) ([]diffLine, []string) {
	return benchDiffUnit(ctx, root, oneCommitUnit(ctx, root, sha), flags)
}

// benchDiffUnit is benchDiff over a review unit: a review of the whole change shows the diff from
// its base over the change's paths, the unit it judges (fix-forward-spec §1).
func benchDiffUnit(ctx context.Context, root string, u reviewUnit, flags lineFlags) ([]diffLine, []string) {
	sha := u.Commit
	// The reviewer's own git settings must not change what is parsed (code review F3).
	out := gitOutput(ctx, root, "-c", "core.quotePath=false", "show", "--stat", "--patch", "--no-color", "--no-ext-diff", "--no-renames", "--src-prefix=a/", "--dst-prefix=b/", "--format=commit %H%nAuthor: %an%nDate:   %ad%n%n    %s%n", "--end-of-options", sha)
	if u.covering() {
		head := fmt.Sprintf("review of the whole change: %s..%s over %d path(s), covering %s\n\n", u.Base[:12], sha[:12], len(u.Paths), shortJoin(u.Covers))
		out = head + gitOutput(ctx, root, append([]string{"-c", "core.quotePath=false"}, u.diff("diff", "--stat", "--patch", "--no-color", "--no-ext-diff", "--no-renames", "--src-prefix=a/", "--dst-prefix=b/")...)...)
	}
	lines := strings.Split(out, "\n")
	var view []diffLine
	var hidden []string
	file, n, inHunk := "", 0, false
	// A lock file is its "diff --git" line and one summary line, outside the 1,500-line view
	// (CLI-INV-103): lock is its path while its section is read, counted is the view's budget.
	lock, lockChanged, lockArea, lockTests, counted := "", 0, 0, 0, 0
	from := u.Base
	if !u.covering() {
		from = strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", sha+"^1"))
	}
	endLock := func() {
		if lock == "" {
			return
		}
		read := "git show " + short(sha, 12) + " -- " + lock
		if from != "" {
			read = "git diff " + short(from, 12) + " " + short(sha, 12) + " -- " + lock
		}
		text := fmt.Sprintf("%d changed lines of a lock file, not shown (%s)", lockChanged, printableUnit(read))
		var counts []string
		if lockArea > 0 {
			counts = append(counts, fmt.Sprintf("%d %s", lockArea, flagArea))
		}
		if lockTests > 0 {
			counts = append(counts, fmt.Sprintf("%d %s", lockTests, flagTests))
		}
		if len(counts) > 0 {
			text += "; " + strings.Join(counts, ", ")
		}
		// Line -1: the summary keeps the file's Path but never takes its header's id.
		view = append(view, diffLine{Text: text, Kind: "lock", Path: lock, Line: -1})
		lock, lockChanged, lockArea, lockTests = "", 0, 0, 0
	}
	for _, l := range lines {
		d := diffLine{Text: printableText(l)}
		if strings.HasPrefix(l, "diff --git ") {
			endLock()
			if p := diffGitPath(l); isLockFile(p) {
				lock, inHunk = p, false
				view = append(view, diffLine{Text: d.Text, Kind: "file", Path: p})
				continue
			}
		}
		if lock != "" {
			switch {
			case strings.HasPrefix(l, "@@ "):
				inHunk = true
				if f := strings.Fields(l); len(f) >= 3 {
					if start, _, ok := hunkRange(f[2], "+"); ok {
						n = start
					}
				}
			case inHunk && strings.HasPrefix(l, "+"):
				lockChanged++
				fl := flags.at(lock, n)
				if containsString(fl, flagArea) {
					lockArea++
				}
				if containsString(fl, flagTests) {
					lockTests++
				}
				n++
			case inHunk && strings.HasPrefix(l, "-"):
				lockChanged++
			case inHunk && strings.HasPrefix(l, " "):
				n++
			}
			continue
		}
		switch {
		case strings.HasPrefix(l, "diff --git "):
			file, inHunk = "", false
			// Every file's section starts here, even one with no "+++" line (binary, empty, mode
			// only, deleted): line 0 is where a whole-file part lands (code review F1).
			d.Kind, d.Path = "file", diffGitPath(l)
		case !inHunk && strings.HasPrefix(l, "+++ "):
			file = strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(l, "+++ "), "b/"), "\t")
			d.Kind = "file"
		case !inHunk && strings.HasPrefix(l, "--- "):
			d.Kind = "file"
		case strings.HasPrefix(l, "@@ "):
			inHunk = true
			if f := strings.Fields(l); len(f) >= 3 {
				if start, _, ok := hunkRange(f[2], "+"); ok {
					n = start
				}
			}
			d.Kind = "hunk"
		case inHunk && strings.HasPrefix(l, "+"):
			d.Kind, d.Flags, d.Path, d.Line = "add", flags.at(file, n), file, n
			n++
		case inHunk && strings.HasPrefix(l, "-"):
			d.Kind = "del"
		case inHunk && strings.HasPrefix(l, " "):
			n++
		}
		if counted < 1500 {
			view = append(view, d)
		} else if len(d.Flags) > 0 && len(hidden) < 200 {
			hidden = append(hidden, fmt.Sprintf("%s line %d: %s", printableUnit(file), n-1, strings.Join(d.Flags, ", ")))
		}
		counted++
	}
	endLock()
	if counted > 1500 {
		view = append(view, diffLine{Text: fmt.Sprintf("… %d more lines; run `git show %s` to read the rest", counted-1500, short(sha, 12))})
	}
	// A flagged path the patch never shows (binary, or not in it) is listed, never silently dropped.
	shown := map[string]bool{}
	for _, l := range lines {
		if p, ok := strings.CutPrefix(l, "+++ b/"); ok {
			shown[strings.TrimSuffix(p, "\t")] = true
		}
	}
	var paths []string
	for p := range flags {
		if !shown[p] {
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	for _, p := range paths {
		hidden = append(hidden, printableUnit(p)+": flagged, not shown in the patch")
	}
	return view, hidden
}

// lockFiles are the base names a review unit summarises instead of showing (CLI-INV-103).
var lockFiles = map[string]bool{"package-lock.json": true, "yarn.lock": true, "pnpm-lock.yaml": true, "go.sum": true, "Cargo.lock": true, "poetry.lock": true, "Gemfile.lock": true, "composer.lock": true}

func isLockFile(p string) bool { return p != "" && lockFiles[path.Base(p)] }

// promiseLines are the added lines of the view that name one Spec Kit promise's key (CLI-INV-103):
// display only, never judged or sealed.
type promiseLines struct {
	Key  string
	N    int
	Path string
	Line int
	// Tests are the lines in test files that name the key (CLI-INV-113), listed first on the card;
	// TestsGuessed says they were found by how the file is named, the project declaring no test paths.
	Tests        []lineRef
	TestsGuessed bool
}

// lineRef places one line of the view.
type lineRef struct {
	Path string
	Line int
}

// testFileGuessRE is CLI-INV-113's fallback for a project that declares no test paths: a path segment
// test, tests, __tests__ or spec, or a file named *_test.go, *.test.<ext>, *.spec.<ext> or test_*.
var testFileGuessRE = regexp.MustCompile(`(^|/)(tests?|__tests__|spec)/|(^|/)[^/]*_test\.go$|(^|/)[^/]*\.(test|spec)\.[A-Za-z0-9]+$|(^|/)test_[^/]*$`)

// isTestFile is whether p is a test file: one of the declared tests.json paths, or, with none
// declared, a file named like a test.
func isTestFile(p string, testPaths []string) bool {
	if len(testPaths) > 0 {
		for _, pat := range testPaths {
			if areaMatch(pat, p) {
				return true
			}
		}
		return false
	}
	return testFileGuessRE.MatchString(p)
}

// speckitPromiseRE is a Spec Kit promise id (the sdd connector's O-<key>, speckit.go).
var speckitPromiseRE = regexp.MustCompile(`^O-((?:FR|SC|NFR)-[0-9]+)$`)

// namesKey is whether key occurs in text as a whole token: case-sensitive, and the characters before
// and after it are not a letter, digit, '_' or '-'.
func namesKey(text, key string) bool {
	tokenChar := func(b byte) bool {
		return b == '_' || b == '-' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
	}
	for i := 0; ; {
		j := strings.Index(text[i:], key)
		if j < 0 {
			return false
		}
		at := i + j
		end := at + len(key)
		if (at == 0 || !tokenChar(text[at-1])) && (end == len(text) || !tokenChar(text[end])) {
			return true
		}
		i = at + 1
	}
}

// nameLines marks, on the view's added lines outside Markdown files and the change's spec folders,
// each Spec Kit promise key of the draft they name, and returns each such promise's lines by
// obligation id; any other promise id has no entry.
func nameLines(view []diffLine, d draftFile, specDirs []string, testPaths ...string) map[string]*promiseLines {
	out := map[string]*promiseLines{}
	var ids []string
	add := func(id string) {
		if m := speckitPromiseRE.FindStringSubmatch(id); m != nil && out[id] == nil {
			out[id] = &promiseLines{Key: m[1]}
			ids = append(ids, id)
		}
	}
	for _, v := range d.Verdicts {
		for _, o := range v.Obligations {
			add(o.ObligationID)
		}
	}
	for _, r := range d.Reviews {
		for _, o := range r.Obligations {
			add(o.ObligationID)
		}
	}
	for i := range view {
		l := &view[i]
		if l.Kind != "add" || l.Path == "" || strings.HasSuffix(l.Path, ".md") {
			continue
		}
		inSpec := false
		for _, dir := range specDirs {
			inSpec = inSpec || strings.HasPrefix(l.Path, dir+"/")
		}
		if inSpec {
			continue
		}
		for _, id := range ids {
			pl := out[id]
			if !namesKey(l.Text, pl.Key) {
				continue
			}
			l.Keys = append(l.Keys, pl.Key)
			if pl.N == 0 {
				pl.Path, pl.Line = l.Path, l.Line
			}
			pl.N++
			if isTestFile(l.Path, testPaths) {
				pl.Tests = append(pl.Tests, lineRef{Path: l.Path, Line: l.Line})
				pl.TestsGuessed = len(testPaths) == 0
			}
		}
	}
	return out
}

// specFolders are the folders of the changes sha claims, at sha: each directory holding a tasks.md
// named for the change (Spec Kit), and the folders C7 looks in.
func specFolders(ctx context.Context, root, sha string) []string {
	names := commitClaims(ctx, root, sha)
	if len(names) == 0 {
		return nil
	}
	var out []string
	for _, p := range strings.Split(gitOutput(ctx, root, "-c", "core.quotePath=false", "ls-tree", "-r", "--name-only", sha), "\n") {
		if path.Base(p) == "tasks.md" && containsString(names, path.Base(path.Dir(p))) && path.Dir(p) != "." {
			out = append(out, path.Dir(p))
		}
	}
	for _, name := range names {
		out = append(out, specDirsAt(ctx, root, sha, name)...)
	}
	return out
}

// waitingForReview is whether the period's readiness gate reads NO REVIEW for commit.
func waitingForReview(rep auditReport, commit string) bool {
	for _, c := range rep.Controls {
		if c.ID != "C1" {
			continue
		}
		for _, e := range c.Evidence {
			if e.Commit == commit && strings.HasPrefix(e.Text, checkNoReview+":") {
				return true
			}
		}
	}
	return false
}

// testsConfigProblem is why the tests file at the commit's parent is invalid, or "".
func testsConfigProblem(ctx context.Context, root, sha string) string {
	parent := strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", sha+"^1"))
	if _, found, err := readTestsConfig(ctx, root, parent); found && err != nil {
		return printableUnit(err.Error())
	}
	return ""
}

// --- the spec beside the promises (§1.4) ---

// specText is one file of the claimed spec, as the area check reads it.
type specText struct {
	Path string `json:"path"`
	Text string `json:"text"`
	// Changed: the commit under review edits this file too (code review F4); the text shown is the
	// one before it, which is what the area check enforces.
	Changed bool `json:"changed_by_commit,omitempty"`
}

// benchSpec reads the Markdown files and scope.paths beside each scope.paths the area check read,
// from the commit's first parent: the spec the commit was written against, which is also the area
// the check enforces. A spec folder with no scope.paths shows nothing here.
func benchSpec(ctx context.Context, root, sha string, area areaResult) []specText {
	parent := strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", sha+"^1"))
	if parent == "" {
		return nil
	}
	var out []specText
	for _, scope := range area.Files {
		dir := path.Dir(scope)
		names := strings.Split(strings.TrimSpace(gitOutput(ctx, root, "-c", "core.quotePath=false", "ls-tree", "--name-only", parent, "--", dir+"/")), "\n")
		for _, name := range names {
			if name == "" || !strings.HasSuffix(name, ".md") && name != scope || len(out) >= 8 {
				continue
			}
			raw, err := gitBytes(ctx, root, "show", parent+":"+name)
			if err != nil {
				continue
			}
			if len(raw) > 64<<10 {
				raw = append(raw[:64<<10], []byte("\n…")...)
			}
			t := specText{Path: name, Text: printableText(string(bytes.ToValidUTF8(raw, []byte("?"))))}
			if strings.TrimSpace(gitOutput(ctx, root, "diff", "--name-only", parent, sha, "--", name)) != "" {
				t.Changed = true
			}
			out = append(out, t)
		}
	}
	return out
}

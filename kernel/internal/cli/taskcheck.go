package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"unicode/utf8"
)

// The Scope Report (docs/plans/p14-quick-task-spec.md §3, CLI-INV-191..193): `proofbound task check`
// lists every change since the task's base, outside its scope first, computed from git and the
// working tree. Nothing is believed from an agent, nothing is written to the record, and the real
// index and working tree are never written.

const (
	taskCheckSchema  = "proofbound.task-check.v1"
	taskCheckExcerpt = 80
	scopeLimitLine   = "Scope is what you declared. Proofbound cannot know what you meant."
	scopeReadsLine   = "Reads git and your working tree. No hook needed, no agent trusted."
)

// taskCheckArgs is `task check [--json] [--strict] [--base <rev>] [--tests <command>] [--max-minutes <n>]`.
type taskCheckArgs struct {
	asJSON, strict bool
	base           string
	notice         noticeArgs // P15: --tests, --tests-from-repo, --max-minutes
}

// snapshot is a tree of the working tree as `git add -A` sees it (§3.1). Its index is a copy of the
// real one (its stat cache keeps the add fast, review H1) and its objects go to a temporary object
// directory with the repository's own as an alternate (review H3), so nothing is written to the
// repository. Ignore rules outside the repository (core.excludesFile) are not read (review H2).
type snapshot struct {
	root, dir, tree string
	env             []string
	nested          []string // untracked folders holding their own repository, left out of the add
}

// nestedRepos are the untracked folders git does not ignore that hold a repository of their own.
func nestedRepos(ctx context.Context, root string) []string {
	var out []string
	for _, p := range strings.Split(gitOutput(ctx, root, "--no-optional-locks", "-c", "core.excludesFile=", "ls-files", "-o", "--directory", "--exclude-standard", "-z"), "\x00") {
		dir := strings.TrimSuffix(p, "/")
		if dir == p || dir == "" {
			continue
		}
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(dir), ".git")); err == nil {
			out = append(out, dir)
		}
	}
	return out
}

func gitPathAbs(ctx context.Context, root, rel string) string {
	p := strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--path-format=absolute", "--git-path", rel))
	if p == "" {
		return ""
	}
	return filepath.Clean(p)
}

func takeSnapshot(ctx context.Context, root string) (*snapshot, error) {
	objects := gitPathAbs(ctx, root, "objects")
	if objects == "" {
		return nil, errors.New("task check: cannot find the repository's objects")
	}
	dir, err := os.MkdirTemp("", "proofbound-snapshot-")
	if err != nil {
		return nil, err
	}
	s := &snapshot{root: root, dir: dir}
	if err := os.Mkdir(filepath.Join(dir, "objects"), 0o755); err != nil {
		s.close()
		return nil, err
	}
	index := filepath.Join(dir, "index")
	// The env is set on each child explicitly: repositoryGitEnv drops every GIT_ variable.
	s.env = append(repositoryGitEnv(), "GIT_INDEX_FILE="+index, "GIT_OBJECT_DIRECTORY="+filepath.Join(dir, "objects"), "GIT_ALTERNATE_OBJECT_DIRECTORIES="+objects, "GIT_OPTIONAL_LOCKS=0")
	// The index git is about to commit when this runs from a hook, else the working tree's own.
	real := os.Getenv("GIT_INDEX_FILE")
	if real != "" && !filepath.IsAbs(real) {
		real = filepath.Join(root, real)
	}
	if real == "" {
		real = gitPathAbs(ctx, root, "index")
	}
	seeded := false
	if raw, err := os.ReadFile(real); err == nil {
		if err := os.WriteFile(index, raw, 0o644); err != nil {
			s.close()
			return nil, err
		}
		// The copy keeps the index's own time. Git re-reads an entry written in the same instant as
		// its index ("racily clean"); a newer copy would make such an entry look clean, and a
		// same-size edit made just after the last index write would be missed.
		if info, err := os.Stat(real); err == nil {
			if err := os.Chtimes(index, info.ModTime(), info.ModTime()); err != nil {
				s.close()
				return nil, err
			}
		}
		seeded = true
	}
	if !seeded {
		if head := strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", "HEAD^{commit}")); head != "" {
			if _, err := s.git(ctx, "read-tree", head); err != nil {
				s.close()
				return nil, err
			}
		}
	}
	// An untracked folder holding its own repository is not added (code review M4): git cannot add
	// one with no commit, and its files are not this repository's. Each is named in the report.
	add := []string{"-c", "core.excludesFile=", "add", "-A", "--", "."}
	for _, n := range nestedRepos(ctx, root) {
		add = append(add, ":(exclude,literal)"+n)
		s.nested = append(s.nested, n)
	}
	if _, err := s.git(ctx, add...); err != nil {
		s.close()
		return nil, err
	}
	tree, err := s.git(ctx, "write-tree")
	if err != nil {
		s.close()
		return nil, err
	}
	s.tree = strings.TrimSpace(string(tree))
	return s, nil
}

// git runs git on the snapshot's index and objects; the error carries git's own message.
func (s *snapshot) git(ctx context.Context, args ...string) ([]byte, error) {
	// Nothing outside the temporary directory is written: no split-index shared file in .git
	// (code review M2), no fsmonitor daemon, and no global attributes file (code review M3).
	pre := []string{"-C", s.root, "-c", "core.splitIndex=false", "-c", "core.fsmonitor=false", "-c", "core.attributesFile=", "-c", "index.skipHash=false"}
	cmd := exec.CommandContext(ctx, "git", append(pre, args...)...)
	cmd.Env = s.env
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("task check: git %s: %s", firstNonFlag(args), strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

func firstNonFlag(args []string) string {
	for i := 0; i < len(args); i++ {
		if args[i] == "-c" {
			i++
			continue
		}
		if !strings.HasPrefix(args[i], "-") {
			return args[i]
		}
	}
	return ""
}

func (s *snapshot) close() {
	if s != nil && s.dir != "" {
		_ = os.RemoveAll(s.dir)
	}
}

// scopeHunk is one changed line range of a file (§3.3).
type scopeHunk struct {
	Lines   string `json:"lines"`
	Excerpt string `json:"excerpt"`
}

// scopeFile is one changed path in the report (§3.4).
type scopeFile struct {
	Path    string      `json:"path"`
	OldPath string      `json:"old_path,omitempty"`
	Status  string      `json:"status"`
	Scope   string      `json:"scope"`
	Group   string      `json:"group"`
	Added   int         `json:"added"`
	Removed int         `json:"removed"`
	Binary  bool        `json:"binary"`
	Hunks   []scopeHunk `json:"hunks"`
	Note    string      `json:"note,omitempty"`
}

type scopeSummary struct {
	Files        int `json:"files"`
	Lines        int `json:"lines"`
	InFiles      int `json:"in_scope_files"`
	InLines      int `json:"in_scope_lines"`
	OutsideFiles int `json:"outside_scope_files"`
	OutsideLines int `json:"outside_scope_lines"`
}

type scopeTask struct {
	Kind           string       `json:"kind"` // quick | spec
	Name           string       `json:"name"`
	Base           string       `json:"base"`
	Commits        int          `json:"commits"`
	Allow          []string     `json:"allow"`
	Not            []string     `json:"not"`
	Observe        bool         `json:"observe"`
	Widened        []quickWiden `json:"widened"`
	BaseIsAncestor bool         `json:"base_is_ancestor"`
	Note           string       `json:"note,omitempty"`
	// OffLimits are the patterns in force, OffLimitsAllowed the ones opened for this task.
	OffLimits        []string     `json:"off_limits,omitempty"`
	OffLimitsAllowed []quickWiden `json:"off_limits_allowed,omitempty"`
}

type scopeReport struct {
	Schema  string       `json:"schema"`
	Task    scopeTask    `json:"task"`
	Summary scopeSummary `json:"summary"`
	Files   []scopeFile  `json:"files"`
	Tests   *testNotice  `json:"tests,omitempty"`
}

// scopeOf is the scope rule of the task the report is for (§3.2).
type scopeOf func(p string) string

// taskCheckTask resolves the task, its base and its scope rule (§3.1, §3.2).
func taskCheckTask(ctx context.Context, root string, a taskCheckArgs) (scopeTask, scopeOf, error) {
	q, err := readQuickTask(ctx, root)
	switch {
	case err == nil:
		if a.base != "" {
			return scopeTask{}, nil, errors.New("task check: a quick task compares with its own base; --base is for a spec task")
		}
		limits := offLimitsAt(ctx, root, "HEAD", nil)
		limits.merge(offLimitsAt(ctx, root, q.Base, nil))
		t := scopeTask{Kind: "quick", Name: q.Name, Base: q.Base, Allow: q.Allow, Not: q.Not, Observe: q.Observe, Widened: q.Widened}
		return withOffLimits(ctx, root, t, limits, q.scope)
	case !errors.Is(err, errNoQuickTask):
		return scopeTask{}, nil, err
	}
	claim, err := currentTask(root)
	if errors.Is(err, errNoTask) {
		return scopeTask{}, nil, errors.New("task check: no task is active; start one with `proofbound task start \"<what>\" --allow <pattern>` (or `proofbound task start <change>` for a spec)")
	}
	if err != nil {
		return scopeTask{}, nil, err
	}
	name := strings.TrimPrefix(claim, "sdd:")
	base := ""
	if a.base != "" {
		base = strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", "--end-of-options", a.base+"^{commit}"))
		if base == "" {
			return scopeTask{}, nil, fmt.Errorf("task check: --base %s is not a commit", printableUnit(a.base))
		}
	} else {
		sha, branch := defaultBranch(ctx, root)
		if sha == "" {
			return scopeTask{}, nil, errors.New("task check: no default branch to take the base from (origin/HEAD, origin/main or origin/master); pass --base <rev>")
		}
		base = strings.TrimSpace(gitOutput(ctx, root, "merge-base", sha, "HEAD"))
		if base == "" {
			return scopeTask{}, nil, fmt.Errorf("task check: HEAD shares no history with %s; pass --base <rev>", branch)
		}
	}
	// The area at the base and at HEAD (review M4): a path is outside when either declared area that
	// exists excludes it, as C10 judges a whole change against every version it saw.
	head := strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", "HEAD^{commit}"))
	headPatterns, _, headMissing, invalid := areaPatternsAt(ctx, root, head, []string{name})
	if invalid != "" {
		return scopeTask{}, nil, fmt.Errorf("task check: %s; fix it before the report can say what is outside scope", invalid)
	}
	basePatterns, _, baseMissing, invalid := areaPatternsAt(ctx, root, base, []string{name})
	if invalid != "" {
		return scopeTask{}, nil, fmt.Errorf("task check: at the base, %s; pass a later --base or fix it", invalid)
	}
	var areas [][]string
	if len(headMissing) == 0 {
		areas = append(areas, headPatterns)
	}
	if len(baseMissing) == 0 {
		areas = append(areas, basePatterns)
	}
	t := scopeTask{Kind: "spec", Name: claim, Base: base, Allow: headPatterns, Not: []string{}, Widened: []quickWiden{}}
	switch {
	case len(areas) == 0:
		t.Observe, t.Allow = true, []string{}
		t.Note = name + " declares no scope.paths: nothing is outside scope"
	case len(areas) == 2 && strings.Join(basePatterns, "\n") != strings.Join(headPatterns, "\n"):
		t.Note = fmt.Sprintf("%s's scope.paths changed since the base (base: %s; HEAD: %s): a path is outside when either excludes it", name, strings.Join(basePatterns, " "), strings.Join(headPatterns, " "))
	case len(headMissing) > 0:
		t.Allow = basePatterns
		t.Note = name + "'s scope.paths was removed since the base; the base's is used"
	}
	scope := func(p string) string {
		if t.Observe || housekeepingPath(p) {
			return pathInScope
		}
		for _, a := range areas {
			if !inArea(a, p) {
				return pathOutside
			}
		}
		return pathInScope
	}
	limits := offLimitsAt(ctx, root, head, []string{name})
	limits.merge(offLimitsAt(ctx, root, base, []string{name}))
	return withOffLimits(ctx, root, t, limits, scope)
}

// withOffLimits puts the off-limits lists over a task's scope (p19 spec §4, CLI-INV-215): they win, a
// Quick Task's --observe included. A path `--not` already excludes stays excluded.
func withOffLimits(ctx context.Context, root string, t scopeTask, limits offLimits, scope scopeOf) (scopeTask, scopeOf, error) {
	for _, p := range limits.Patterns {
		t.OffLimits = append(t.OffLimits, p.Pattern)
	}
	t.OffLimitsAllowed = readOffLimitsAllow(ctx, root).Allow
	for _, n := range append([]string{limits.Invalid}, limits.Notices...) {
		if n != "" {
			t.Note = strings.TrimSpace(t.Note + "\n" + printableUnit(n))
		}
	}
	return t, func(p string) string {
		if s := scope(p); s == pathExcluded || limits.rule(p) == "" {
			return s
		}
		return pathOffLimits
	}, nil
}

// buildScopeReport computes the report (§3.1–3.4). The caller closes the snapshot.
func buildScopeReport(ctx context.Context, root string, a taskCheckArgs) (scopeReport, *snapshot, error) {
	t, scope, err := taskCheckTask(ctx, root, a)
	if err != nil {
		return scopeReport{}, nil, err
	}
	snap, err := takeSnapshot(ctx, root)
	if err != nil {
		return scopeReport{}, nil, err
	}
	if isEmptyTree(t.Base) {
		// No commit when the task started (review M6): every commit since counts.
		t.BaseIsAncestor = true
		t.Commits, _ = strconv.Atoi(strings.TrimSpace(gitOutput(ctx, root, "rev-list", "--count", "HEAD")))
	} else {
		t.BaseIsAncestor = gitRunOK(ctx, root, "merge-base", "--is-ancestor", t.Base, "HEAD")
		if t.BaseIsAncestor {
			t.Commits, _ = strconv.Atoi(strings.TrimSpace(gitOutput(ctx, root, "rev-list", "--count", t.Base+"..HEAD")))
		}
	}
	files, err := scopeFiles(ctx, snap, t.Base, scope)
	if err != nil {
		snap.close()
		return scopeReport{}, nil, err
	}
	files = append(files, dirtySubmodules(ctx, root, files, scope)...)
	for _, n := range snap.nested {
		files = append(files, scopeFile{Path: n, Status: "added", Scope: scope(n), Group: groupSubmodule, Hunks: []scopeHunk{}, Note: "a folder with a repository of its own: its files are not in this report"})
	}
	// The spec task's own file is Proofbound's state, not the task's work.
	kept := files[:0]
	for _, f := range files {
		if f.Path != taskFile || f.Status != "added" {
			kept = append(kept, f)
		}
	}
	files = kept
	if q, err := readQuickTask(ctx, root); err == nil && t.Kind == "quick" && gitRulesDigest(ctx, root) != q.GitRulesSHA256 {
		// Spec r1 H2, code review M3: the git directory's own rules show in no diff, so a change is named.
		files = append(files, scopeFile{Path: ".git/info", Status: "modified", Scope: pathOutside, Group: groupIgnoreRules, Hunks: []scopeHunk{}, Note: "info/exclude, info/attributes or a filter in .git/config changed since the task started: what they hide is not in this report"})
	}
	sort.SliceStable(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	if files == nil {
		files = []scopeFile{}
	}
	rep := scopeReport{Schema: taskCheckSchema, Task: t, Files: files}
	for _, f := range files {
		n := f.Added + f.Removed
		rep.Summary.Files++
		rep.Summary.Lines += n
		if f.Scope == pathInScope {
			rep.Summary.InFiles++
			rep.Summary.InLines += n
		} else {
			rep.Summary.OutsideFiles++
			rep.Summary.OutsideLines += n
		}
	}
	return rep, snap, nil
}

const (
	groupCode        = "code"
	groupLockFile    = "lock-file"
	groupIgnoreRules = "ignore-rules"
	groupSubmodule   = "submodule"
)

// ignoreRulesPath is a file that decides what git sees (review H2): always listed in its own group.
func ignoreRulesPath(p string) bool {
	base := path.Base(p)
	return base == ".gitignore" || base == ".gitattributes"
}

// gitRulesDigest is the sha256 of the git directory's own rules: info/exclude, info/attributes, and
// every filter.* and core.attributesFile setting git would apply (code review M3).
func gitRulesDigest(ctx context.Context, root string) string {
	h := sha256.New()
	for _, rel := range []string{"info/exclude", "info/attributes"} {
		raw, _ := os.ReadFile(gitPathAbs(ctx, root, rel))
		fmt.Fprintf(h, "%s\x00%d\x00", rel, len(raw))
		h.Write(raw)
	}
	h.Write([]byte(gitOutput(ctx, root, "config", "--get-regexp", `^(filter\..*|core\.attributesfile)$`)))
	return hex.EncodeToString(h.Sum(nil))
}

// scopeFiles lists every path changed from base to the snapshot, with its status, scope, counts and
// hunks (§3.3, review M5): renames by `-M` with git's default limit, counts by `--numstat`, hunks by a
// `-U0` diff of the old and new paths together.
func scopeFiles(ctx context.Context, snap *snapshot, base string, scope scopeOf) ([]scopeFile, error) {
	common := []string{"-c", "core.quotePath=false", "diff", "-M", "--no-ext-diff", "--no-textconv", "--ignore-submodules=none", "--no-color"}
	raw, err := snap.git(ctx, append(append([]string{}, common...), "--raw", "-z", "--abbrev=40", base, snap.tree)...)
	if err != nil {
		return nil, err
	}
	fields := strings.Split(string(raw), "\x00")
	var files []scopeFile
	for i := 0; i < len(fields); {
		meta := fields[i]
		if meta == "" {
			i++
			continue
		}
		// :<old mode> <new mode> <old sha> <new sha> <status>
		m := strings.Fields(strings.TrimPrefix(meta, ":"))
		if len(m) < 5 || i+1 >= len(fields) {
			return nil, errors.New("task check: unexpected diff output")
		}
		st := m[4]
		f := scopeFile{Group: groupCode, Hunks: []scopeHunk{}}
		switch st[0] {
		case 'R', 'C':
			if i+2 >= len(fields) {
				return nil, errors.New("task check: unexpected diff output")
			}
			f.OldPath, f.Path = fields[i+1], fields[i+2]
			f.Status = "renamed"
			if st[0] == 'C' {
				f.Status, f.OldPath = "added", ""
			}
			i += 3
		default:
			f.Path = fields[i+1]
			i += 2
			switch st[0] {
			case 'A':
				f.Status = "added"
			case 'D':
				f.Status = "deleted"
			case 'T':
				f.Status = "type-changed"
			default:
				f.Status = "modified"
			}
		}
		f.Scope = scope(f.Path)
		if f.OldPath != "" {
			if old := scope(f.OldPath); old != pathInScope && f.Scope == pathInScope {
				f.Scope = old
			}
		}
		switch {
		case m[0] == "160000" || m[1] == "160000":
			f.Group = groupSubmodule
			f.Note = "the commit this submodule points at changed"
			files = append(files, f)
			continue
		case isLockFile(f.Path):
			f.Group = groupLockFile
		case ignoreRulesPath(f.Path):
			f.Group = groupIgnoreRules
		}
		paths := []string{f.Path}
		if f.OldPath != "" {
			paths = []string{f.OldPath, f.Path}
		}
		num, err := snap.git(ctx, append(append(append([]string{}, common...), "--numstat", "-z", base, snap.tree, "--"), literal(paths)...)...)
		if err != nil {
			return nil, err
		}
		f.Added, f.Removed, f.Binary = numstat(num)
		if !f.Binary && f.Group != groupLockFile {
			patch, err := snap.git(ctx, append(append(append([]string{}, common...), "-U0", base, snap.tree, "--"), literal(paths)...)...)
			if err != nil {
				return nil, err
			}
			f.Hunks = patchHunks(patch)
		}
		files = append(files, f)
	}
	return files, nil
}

// dirtySubmodules names each submodule or nested repository with uncommitted work inside it (review
// M7): git records only its commit, so that work is in no diff.
func dirtySubmodules(ctx context.Context, root string, listed []scopeFile, scope scopeOf) []scopeFile {
	seen := map[string]bool{}
	for _, f := range listed {
		seen[f.Path] = true
	}
	var out []scopeFile
	raw := gitOutput(ctx, root, "--no-optional-locks", "-c", "core.quotePath=false", "status", "--porcelain=v2", "-z", "--ignore-submodules=none")
	for _, e := range strings.Split(raw, "\x00") {
		f := strings.SplitN(e, " ", 9)
		// "1 <XY> <sub> <mH> <mI> <mW> <hH> <hI> <path>": sub is S<c><m><u> for a submodule.
		if len(f) < 9 || f[0] != "1" || !strings.HasPrefix(f[2], "S") || f[2] == "SC.." || f[2][2:] == ".." {
			continue
		}
		p := f[8]
		note := "uncommitted changes inside this submodule are not in this report"
		if f[2][2] == '.' && f[2][3] == 'U' {
			note = "untracked files inside this submodule are not in this report"
		}
		if seen[p] {
			for i := range listed {
				if listed[i].Path == p {
					listed[i].Note += "; " + note
				}
			}
			continue
		}
		out = append(out, scopeFile{Path: p, Status: "modified", Scope: scope(p), Group: groupSubmodule, Hunks: []scopeHunk{}, Note: note})
	}
	return out
}

// literal makes repository paths literal pathspecs (a path may hold *, ? or [).
func literal(paths []string) []string {
	out := make([]string, len(paths))
	for i, p := range paths {
		out[i] = ":(literal)" + p
	}
	return out
}

// numstat reads one entry of `git diff --numstat -z` (a rename entry has two more NUL fields).
func numstat(raw []byte) (added, removed int, binary bool) {
	line := strings.SplitN(string(raw), "\x00", 2)[0]
	f := strings.SplitN(line, "\t", 3)
	if len(f) < 2 {
		return 0, 0, false
	}
	if f[0] == "-" || f[1] == "-" {
		return 0, 0, true
	}
	added, _ = strconv.Atoi(f[0])
	removed, _ = strconv.Atoi(f[1])
	return added, removed, false
}

// patchHunks lists a -U0 patch's hunks with their line ranges (hunkLines) and first changed line.
func patchHunks(patch []byte) []scopeHunk {
	var out []scopeHunk
	lines := strings.Split(string(patch), "\n")
	for i, l := range lines {
		if !strings.HasPrefix(l, "@@ ") {
			continue
		}
		span, ok := hunkLines(l)
		if !ok {
			continue
		}
		h := scopeHunk{Lines: span}
		// The first added line, else the first removed one: the line ranges name the new lines.
		for _, next := range lines[i+1:] {
			if strings.HasPrefix(next, "@@ ") || strings.HasPrefix(next, "diff --git ") {
				break
			}
			// Inside a hunk every line is content: "--- x" is a removed "-- x" (code review L4).
			if strings.HasPrefix(next, "+") {
				h.Excerpt = excerpt(next)
				break
			}
			if h.Excerpt == "" && strings.HasPrefix(next, "-") {
				h.Excerpt = excerpt(next)
			}
		}
		out = append(out, h)
	}
	if out == nil {
		out = []scopeHunk{}
	}
	return out
}

// excerpt is one changed line, its sign kept, trimmed to taskCheckExcerpt characters and printable.
func excerpt(line string) string {
	sign, rest := line[:1], strings.TrimSpace(line[1:])
	if !utf8.ValidString(rest) {
		rest = strings.ToValidUTF8(rest, "?")
	}
	rest = printableUnit(rest)
	if utf8.RuneCountInString(rest) > taskCheckExcerpt {
		r := []rune(rest)
		rest = string(r[:taskCheckExcerpt-1]) + "…"
	}
	return sign + " " + rest
}

// runTaskCheck is `task check` (§3). With --strict it exits 3 when anything is outside scope.
func runTaskCheck(ctx context.Context, root string, a taskCheckArgs, output io.Writer) error {
	if a.notice.wanted() {
		// Installed before the snapshot: an interrupt cancels the sweep, which kills the running
		// tests' process group and removes the copies (P15 §3).
		var stop context.CancelFunc
		ctx, stop = signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
		defer stop()
		// The copies and the snapshot live in TMPDIR, so it must be outside the repository, symlinks
		// resolved, before the snapshot is taken (code round L1).
		if err := tempOutside(root); err != nil {
			return err
		}
	}
	interrupted := func(err error) error {
		// Any interrupt, in the snapshot, the diffs or the sweep, exits 130 (code round L2).
		if a.notice.wanted() && ctx.Err() != nil {
			return exitWith(130, "task check: %v; the temporary copy was removed and nothing in your repository changed", errInterrupted)
		}
		return err
	}
	rep, snap, err := buildScopeReport(ctx, root, a)
	if err != nil {
		return interrupted(err)
	}
	defer snap.close()
	if a.notice.wanted() {
		if rep.Tests, err = runTestNotice(ctx, root, snap, rep.Task.Base, a.notice); err != nil {
			return interrupted(err)
		}
	}
	if a.asJSON {
		raw, err := json.MarshalIndent(rep, "", "  ")
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintln(output, string(raw)); err != nil {
			return err
		}
	} else {
		var tests bytes.Buffer
		if rep.Tests != nil {
			if err := writeTestNotice(&tests, rep.Tests); err != nil {
				return err
			}
		}
		if err := writeScopeReportWith(output, rep, tests.String()); err != nil {
			return err
		}
	}
	if rep.Tests != nil && rep.Tests.Baseline != "passed" {
		return exitWith(4, "task check: the tests' baseline %s; nothing can be learned about the change until it passes", map[string]string{"failed": "failed", "timed out": "timed out", "unreliable": "is unreliable"}[rep.Tests.Baseline])
	}
	if a.strict && rep.Summary.OutsideFiles > 0 {
		return exitWith(3, "task check: %d %s outside scope", rep.Summary.OutsideFiles, plural(rep.Summary.OutsideFiles, "file", "files"))
	}
	return nil
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// writeScopeReportWith prints §3.3's text report with extra (P15's tests section) before the limit lines.
func writeScopeReportWith(w io.Writer, rep scopeReport, extra string) error {
	var b strings.Builder
	t := rep.Task
	name := strconv.Quote(t.Name)
	if t.Kind == "spec" {
		name = t.Name
	}
	widened := map[string]bool{}
	for _, wd := range t.Widened {
		widened[wd.Pattern] = true
	}
	var declared []string
	for _, p := range t.Allow {
		if !widened[p] {
			declared = append(declared, p)
		}
	}
	scopeText := strings.Join(declared, ", ")
	if t.Observe {
		scopeText = "observe: nothing is outside scope"
	}
	for _, wd := range t.Widened {
		scopeText += fmt.Sprintf(", %s (allowed %s)", wd.Pattern, wd.At)
	}
	if len(t.Not) > 0 {
		scopeText += "   not: " + strings.Join(t.Not, ", ")
	}
	commits := fmt.Sprintf("%d %s since", t.Commits, plural(t.Commits, "commit", "commits"))
	label := "allowed: "
	if t.Observe {
		label = ""
	}
	fmt.Fprintf(&b, "task  %s      base %s (%s)      %s%s\n", name, baseText(t.Base), commits, label, scopeText)
	if len(t.OffLimits) > 0 {
		fmt.Fprintf(&b, "off limits: %s\n", printableUnit(strings.Join(t.OffLimits, ", ")))
	}
	if t.Note != "" {
		fmt.Fprintf(&b, "%s\n", t.Note)
	}
	if !t.BaseIsAncestor {
		b.WriteString("the base is not an ancestor of HEAD (rebased or reset?); compared with it anyway\n")
	}
	s := rep.Summary
	fl := func(files, lines int) string {
		return fmt.Sprintf("%d %s, %d %s", files, plural(files, "file", "files"), lines, plural(lines, "line", "lines"))
	}
	fmt.Fprintf(&b, "\n%s changed     in scope: %s     OUTSIDE SCOPE: %s\n", fl(s.Files, s.Lines), fl(s.InFiles, s.InLines), fl(s.OutsideFiles, s.OutsideLines))
	width := 0
	for _, f := range rep.Files {
		width = max(width, utf8.RuneCountInString(fileLabel(f)))
	}
	width = min(width, 48)
	pad := func(s string) string {
		if n := width - utf8.RuneCountInString(s); n > 0 {
			return s + strings.Repeat(" ", n)
		}
		return s
	}
	var outside, inside, locks, rules, subs []scopeFile
	for _, f := range rep.Files {
		switch {
		case f.Group == groupLockFile:
			locks = append(locks, f)
		case f.Group == groupIgnoreRules:
			rules = append(rules, f)
		case f.Group == groupSubmodule:
			subs = append(subs, f)
		case f.Scope == pathInScope:
			inside = append(inside, f)
		default:
			outside = append(outside, f)
		}
	}
	where := func(f scopeFile) string {
		switch f.Scope {
		case pathInScope:
			return "in scope"
		case pathExcluded:
			return "OUTSIDE SCOPE (excluded)"
		case pathOffLimits:
			return "OUTSIDE SCOPE (off limits)"
		}
		return "OUTSIDE SCOPE"
	}
	printHunks := func(f scopeFile, suffix string) {
		label := pad(fileLabel(f))
		switch {
		case f.Status == "deleted":
			fmt.Fprintf(&b, "  %s  file deleted%s\n", label, suffix)
			return
		case f.Binary:
			fmt.Fprintf(&b, "  %s  binary, %s%s\n", label, f.Status, suffix)
			return
		case len(f.Hunks) == 0:
			fmt.Fprintf(&b, "  %s  %s%s\n", label, f.Status, suffix)
			return
		}
		for i, h := range f.Hunks {
			if i > 0 {
				label = pad("")
			}
			fmt.Fprintf(&b, "  %s  %-16s %s%s\n", label, h.Lines, h.Excerpt, suffix)
		}
	}
	if len(outside) > 0 {
		b.WriteString("\noutside scope\n")
		for _, f := range outside {
			mark := ""
			if f.Scope == pathExcluded {
				mark = " (excluded)"
			}
			if f.Scope == pathOffLimits {
				mark = " (off limits)"
				if w := (offLimitsAllow{Allow: t.OffLimitsAllowed}).allowed(f.Path); w != nil {
					mark = " (off limits; opened for this task with " + w.Pattern + " at " + w.At + ")"
				}
			}
			printHunks(f, mark)
		}
	}
	if len(inside) > 0 {
		b.WriteString("\nin scope\n")
		if t.Observe {
			inside = byTopFolder(inside)
		}
		for _, f := range inside {
			fmt.Fprintf(&b, "  %s  %s\n", pad(fileLabel(f)), counts(f))
		}
	}
	if len(locks) > 0 {
		b.WriteString("\ndependency lock files\n")
		for _, f := range locks {
			fmt.Fprintf(&b, "  %s  %s   %s\n", pad(fileLabel(f)), counts(f), where(f))
		}
	}
	if len(rules) > 0 {
		b.WriteString("\nignore and attribute rules (they decide what git, and this report, can see)\n")
		for _, f := range rules {
			printHunks(f, "   "+where(f))
			if f.Note != "" {
				fmt.Fprintf(&b, "  %s  %s\n", pad(""), f.Note)
			}
		}
	}
	if len(subs) > 0 {
		b.WriteString("\nsubmodules and nested repositories\n")
		for _, f := range subs {
			fmt.Fprintf(&b, "  %s  %s   %s\n", pad(fileLabel(f)), f.Note, where(f))
		}
	}
	b.WriteString(extra)
	fmt.Fprintf(&b, "\n%s\n%s\n", scopeLimitLine, scopeReadsLine)
	_, err := io.WriteString(w, b.String())
	return err
}

func fileLabel(f scopeFile) string {
	if f.OldPath != "" {
		return printableUnit(f.OldPath) + " → " + printableUnit(f.Path)
	}
	return printableUnit(f.Path)
}

func counts(f scopeFile) string {
	switch {
	case f.Binary:
		return "binary, " + f.Status
	case f.Status == "deleted":
		return fmt.Sprintf("-%d (deleted)", f.Removed)
	case f.OldPath != "":
		return fmt.Sprintf("+%d -%d (renamed)", f.Added, f.Removed)
	}
	if f.Removed == 0 {
		return fmt.Sprintf("+%d", f.Added)
	}
	return fmt.Sprintf("+%d -%d", f.Added, f.Removed)
}

// byTopFolder orders files by their top-level folder, then path (§3.3, observe mode).
func byTopFolder(files []scopeFile) []scopeFile {
	out := append([]scopeFile(nil), files...)
	top := func(p string) string {
		if i := strings.Index(p, "/"); i >= 0 {
			return p[:i]
		}
		return "."
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := top(out[i].Path), top(out[j].Path)
		if a != b {
			return a < b
		}
		return out[i].Path < out[j].Path
	})
	return out
}

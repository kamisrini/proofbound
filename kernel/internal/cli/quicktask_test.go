package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// P14 (docs/plans/p14-quick-task-spec.md, CLI-INV-188..193): the Quick Task and `task check`.

// pbTask parses args as the CLI does and runs them; parse failures are usage errors.
func pbTask(t *testing.T, root string, args ...string) (string, error) {
	t.Helper()
	ta, ok := parseTaskArgs(append([]string{"task"}, args...))
	if !ok {
		return "", errors.New("usage")
	}
	var out bytes.Buffer
	err := runTaskCtx(context.Background(), root, ta, &out)
	return out.String(), err
}

func mustTask(t *testing.T, root string, args ...string) string {
	t.Helper()
	out, err := pbTask(t, root, args...)
	if err != nil {
		t.Fatalf("task %v: %v\n%s", args, err, out)
	}
	return out
}

func gitStatus(t *testing.T, root string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", root, "status", "--porcelain=v1", "-uall", "--ignored").CombinedOutput()
	if err != nil {
		t.Fatalf("git status: %v\n%s", err, out)
	}
	return string(out)
}

// CLI-INV-188: start, show, widen and stop a Quick Task; git status never shows it; one task at a time;
// the spec task keeps its grammar.
func TestQuickTaskStart(t *testing.T) {
	root := taskRepo(t)
	uiWrite(t, root, "src/a.go", "a\n")
	uiCommit(t, root, "owner", "init")
	before := gitStatus(t, root)
	out := mustTask(t, root, "start", "fix date parsing", "--allow", "lib/dates/**", "--not", "lib/dates/legacy/**")
	if !strings.Contains(out, `quick task "fix date parsing"`) || !strings.Contains(out, "change only lib/dates/** except lib/dates/legacy/**") {
		t.Fatalf("start said %q", out)
	}
	if after := gitStatus(t, root); after != before {
		t.Fatalf("git status changed:\n%s\n---\n%s", before, after)
	}
	if _, err := os.Stat(filepath.Join(root, ".proofbound")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("a quick task wrote .proofbound/")
	}
	q, err := readQuickTask(context.Background(), root)
	if err != nil || q.Base != uiGit(t, root, "rev-parse", "HEAD") || len(q.Allow) != 1 || len(q.Not) != 1 {
		t.Fatalf("state %+v %v", q, err)
	}
	if out := mustTask(t, root); !strings.Contains(out, "allow    lib/dates/**") || !strings.Contains(out, "not      lib/dates/legacy/**") {
		t.Fatalf("show: %q", out)
	}
	if out := mustTask(t, root, "allow", "src/i18n/en.json"); !strings.Contains(out, "now also allows src/i18n/en.json") {
		t.Fatalf("allow: %q", out)
	}
	if q, _ := readQuickTask(context.Background(), root); len(q.Widened) != 1 || q.Widened[0].Pattern != "src/i18n/en.json" {
		t.Fatalf("widening not recorded: %+v", q)
	}
	// One task at a time, both ways.
	if _, err := pbTask(t, root, "start", "other", "--observe"); err == nil || !strings.Contains(err.Error(), "quick task is active") {
		t.Fatalf("second quick task: %v", err)
	}
	uiWrite(t, root, "specs/001-a/spec.md", "# a\n")
	if _, err := pbTask(t, root, "start", "001-a"); err == nil || !strings.Contains(err.Error(), "quick task is active") {
		t.Fatalf("spec task during a quick task: %v", err)
	}
	if out := mustTask(t, root, "stop"); out != "stopped quick task \"fix date parsing\"\n" {
		t.Fatalf("stop: %q", out)
	}
	// Calibration: the spec task is unchanged, and a quick task waits for it to stop.
	mustTask(t, root, "start", "001-a")
	if claim, err := currentTask(root); err != nil || claim != "sdd:001-a" {
		t.Fatalf("spec task: %q %v", claim, err)
	}
	if _, err := pbTask(t, root, "start", "x", "--observe"); err == nil || !strings.Contains(err.Error(), "spec task is active") {
		t.Fatalf("quick task during a spec task: %v", err)
	}
	mustTask(t, root, "stop")
	// Usage and patterns.
	for name, args := range map[string][]string{
		"observe and allow":     {"start", "x", "--observe", "--allow", "a/**"},
		"neither":               {"start", "x", "--not", "a/**"},
		"promises with allow":   {"start", "x", "--allow", "a/**", "--promises", "FR-001"},
		"an unquoted expansion": {"start", "x", "--allow", "a/b.go", "a/c.go"},
		"a missing value":       {"start", "x", "--allow"},
		"allow with no pattern": {"allow"},
	} {
		if _, err := pbTask(t, root, args...); err == nil || err.Error() != "usage" {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, bad := range []string{"/abs", "a/../b", "a**b/c", `a\b`} {
		if _, err := pbTask(t, root, "start", "x", "--allow", bad); err == nil || !strings.Contains(err.Error(), "pattern") {
			t.Errorf("pattern %q: %v", bad, err)
		}
	}
	if _, err := pbTask(t, root, "start", "bad\x01name", "--observe"); err == nil {
		t.Error("a control character in the name was accepted")
	}
	// A malformed state file is an error, and stop removes it.
	path := quickTaskPath(context.Background(), root)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"schema":"x"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := pbTask(t, root); err == nil || !strings.Contains(err.Error(), "not a quick task") {
		t.Fatalf("malformed state: %v", err)
	}
	if out := mustTask(t, root, "stop"); !strings.Contains(out, "not a valid quick task") {
		t.Fatalf("stop malformed: %q", out)
	}
	// A linked worktree has its own task.
	mustTask(t, root, "start", "main tree", "--observe")
	wt := filepath.Join(t.TempDir(), "wt")
	uiGit(t, root, "worktree", "add", "-q", wt)
	if _, err := readQuickTask(context.Background(), wt); !errors.Is(err, errNoQuickTask) {
		t.Fatalf("a linked worktree saw the main tree's task: %v", err)
	}
	mustTask(t, wt, "start", "linked", "--observe")
	if q, _ := readQuickTask(context.Background(), root); q.Name != "main tree" {
		t.Fatalf("the linked worktree's start replaced the main tree's task: %q", q.Name)
	}
}

// CLI-INV-189: refused in a repository `init` set up.
func TestQuickTaskInitialized(t *testing.T) {
	root := initRepo(t)
	if _, err := pbTask(t, root, "start", "x", "--allow", "src/**"); err == nil || !strings.Contains(err.Error(), "full setup") {
		t.Fatalf("quick task in an init repository: %v", err)
	}
}

// CLI-INV-190: the hook judges a Quick Task's scope, housekeeping included, and guards its state.
func TestQuickTaskPerimeter(t *testing.T) {
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	ctx := context.Background()
	root := taskRepo(t)
	uiWrite(t, root, "src/a.go", "a\n")
	uiCommit(t, root, "owner", "init")
	// No quick task: unchanged (a plain repository allows everything).
	if ok, why := perimeterDecision(ctx, call(root, "Write", filepath.Join(root, "docs/x.md"))); !ok {
		t.Fatalf("no task refused: %s", why)
	}
	mustTask(t, root, "start", "t", "--allow", "src/**", "--not", "src/gen/**")
	allow := map[string]string{"inside": "src/b.go", "a relative path": "src/c/d.go"}
	for name, rel := range allow {
		if ok, why := perimeterDecision(ctx, call(root, "Edit", filepath.Join(root, rel))); !ok {
			t.Errorf("%s refused: %s", name, why)
		}
	}
	deny := map[string]string{
		"outside":           filepath.Join(root, "lib/x.go"),
		"excluded":          filepath.Join(root, "src/gen/x.go"),
		"markdown outside":  filepath.Join(root, "docs/x.md"),
		"trust config":      filepath.Join(root, ".proofbound/tests.json"),
		"the hooks":         filepath.Join(root, ".claude/settings.json"),
		"the state file":    quickTaskPath(ctx, root),
		"info/exclude":      filepath.Join(root, ".git/info/exclude"),
		"the user settings": filepath.Join(home, ".claude/settings.json"),
	}
	for name, p := range deny {
		if ok, _ := perimeterDecision(ctx, call(root, "Write", p)); ok {
			t.Errorf("%s was allowed", name)
		}
	}
	if ok, why := perimeterDecision(ctx, call(root, "Write", filepath.Join(root, "src/gen/x.go"))); ok || !strings.Contains(why, "excluded from the scope") {
		t.Errorf("excluded reason: %q", why)
	}
	// Trust configuration is refused even when the scope covers it.
	mustTask(t, root, "stop")
	mustTask(t, root, "start", "t", "--observe")
	if ok, _ := perimeterDecision(ctx, call(root, "Write", filepath.Join(root, ".proofbound/tests.json"))); ok {
		t.Error("trust config allowed under --observe")
	}
	// A malformed state file refuses every edit (fail closed).
	if err := os.WriteFile(quickTaskPath(ctx, root), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if ok, _ := perimeterDecision(ctx, call(root, "Write", filepath.Join(root, "src/a.go"))); ok {
		t.Error("a malformed quick task allowed an edit")
	}
	mustTask(t, root, "stop")
	// The state file is guarded with no task too.
	if ok, _ := perimeterDecision(ctx, call(root, "Write", quickTaskPath(ctx, root))); ok {
		t.Error("the state file was writable with no task")
	}
}

// scopeRepo is §5's scripted repository: a commit inside scope, one outside, then staged, unstaged,
// untracked, ignored, deleted, renamed, binary, lock-file and excluded changes.
func scopeRepo(t *testing.T) string {
	t.Helper()
	root := taskRepo(t)
	uiWrite(t, root, ".gitignore", "build/\n")
	uiWrite(t, root, "src/c/x.ts", "a\nb\nc\n")
	uiWrite(t, root, "lib/u.ts", "one\ntwo\nthree\n")
	uiWrite(t, root, "lib/move.ts", "m1\nm2\nm3\nm4\nm5\n")
	uiWrite(t, root, "old.txt", "old\n")
	uiWrite(t, root, "package-lock.json", "{}\n")
	uiCommit(t, root, "owner", "init")
	mustTask(t, root, "start", "add button", "--allow", "src/c/**", "--not", "src/c/legacy/**")
	uiWrite(t, root, "src/c/x.ts", "a\nB\nc\nd\n")
	uiCommit(t, root, "agent", "inside")
	uiWrite(t, root, "tsconfig.json", "{\"strict\": false}\n")
	uiCommit(t, root, "agent", "outside")
	uiWrite(t, root, "lib/u.ts", "one\nTWO\nthree\n") // unstaged
	uiWrite(t, root, "staged.ts", "s\n")
	uiGit(t, root, "add", "staged.ts")
	uiWrite(t, root, "new.txt", "new\n")       // untracked
	uiWrite(t, root, "build/out.js", "junk\n") // ignored
	if err := os.Remove(filepath.Join(root, "old.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "src/c"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(root, "lib/move.ts"), filepath.Join(root, "src/c/move.ts")); err != nil {
		t.Fatal(err)
	}
	uiWrite(t, root, "src/c/move.ts", "m1\nm2\nM3\nm4\nm5\n")
	uiWrite(t, root, "src/c/logo.png", "\x89PNG\x00\x01\x02")
	uiWrite(t, root, "package-lock.json", "{\"a\":1}\n")
	uiWrite(t, root, "src/c/legacy/z.ts", "z\n")
	return root
}

func taskCheckJSON(t *testing.T, root string, args ...string) scopeReport {
	t.Helper()
	out := mustTask(t, root, append([]string{"check", "--json"}, args...)...)
	var rep scopeReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("json: %v\n%s", err, out)
	}
	return rep
}

func fileByPath(rep scopeReport, p string) (scopeFile, bool) {
	for _, f := range rep.Files {
		if f.Path == p {
			return f, true
		}
	}
	return scopeFile{}, false
}

// CLI-INV-191, 192: every change since the base, outside scope first, without writing the repository.
func TestTaskCheckScope(t *testing.T) {
	root := scopeRepo(t)
	gitStatus(t, root) // refresh the index first, as status itself may rewrite it (r1 L6)
	indexPath := gitPathAbs(context.Background(), root, "index")
	index, _ := os.ReadFile(indexPath)
	status := gitStatus(t, root)
	objects := uiGit(t, root, "count-objects")
	rep := taskCheckJSON(t, root)
	want := map[string][3]string{ // path: status, scope, group
		"src/c/x.ts":        {"modified", pathInScope, groupCode},
		"tsconfig.json":     {"added", pathOutside, groupCode},
		"lib/u.ts":          {"modified", pathOutside, groupCode},
		"staged.ts":         {"added", pathOutside, groupCode},
		"new.txt":           {"added", pathOutside, groupCode},
		"old.txt":           {"deleted", pathOutside, groupCode},
		"src/c/move.ts":     {"renamed", pathOutside, groupCode},
		"src/c/logo.png":    {"added", pathInScope, groupCode},
		"package-lock.json": {"modified", pathOutside, groupLockFile},
		"src/c/legacy/z.ts": {"added", pathExcluded, groupCode},
	}
	if len(rep.Files) != len(want) {
		t.Errorf("%d files, want %d: %+v", len(rep.Files), len(want), rep.Files)
	}
	for p, w := range want {
		f, ok := fileByPath(rep, p)
		if !ok {
			t.Errorf("%s missing", p)
			continue
		}
		if got := [3]string{f.Status, f.Scope, f.Group}; got != w {
			t.Errorf("%s: %v, want %v", p, got, w)
		}
	}
	if _, ok := fileByPath(rep, "build/out.js"); ok {
		t.Error("an ignored file was reported")
	}
	mv, _ := fileByPath(rep, "src/c/move.ts")
	if mv.OldPath != "lib/move.ts" || mv.Added != 1 || mv.Removed != 1 || len(mv.Hunks) != 1 || mv.Hunks[0].Lines != "line 3" || mv.Hunks[0].Excerpt != "+ M3" {
		t.Errorf("rename: %+v", mv)
	}
	if u, _ := fileByPath(rep, "lib/u.ts"); len(u.Hunks) != 1 || u.Hunks[0].Lines != "line 2" || u.Hunks[0].Excerpt != "+ TWO" {
		t.Errorf("unstaged edit: %+v", u)
	}
	if png, _ := fileByPath(rep, "src/c/logo.png"); !png.Binary {
		t.Errorf("binary: %+v", png)
	}
	if rep.Task.Commits != 2 || !rep.Task.BaseIsAncestor {
		t.Errorf("task: %+v", rep.Task)
	}
	if s := rep.Summary; s.Files != 10 || s.InFiles != 2 || s.OutsideFiles != 8 {
		t.Errorf("summary: %+v", s)
	}
	after, _ := os.ReadFile(indexPath)
	if !bytes.Equal(index, after) || gitStatus(t, root) != status || uiGit(t, root, "count-objects") != objects {
		t.Error("task check wrote the index, the working tree or the object store")
	}
	// The text report: outside first, then in scope, then lock files, then the limits.
	text := mustTask(t, root, "check")
	order := []string{"OUTSIDE SCOPE: 8 files", "\noutside scope\n", "lib/u.ts", "(excluded)", "lib/move.ts → src/c/move.ts", "\nin scope\n", "src/c/x.ts", "\ndependency lock files\n", scopeLimitLine, scopeReadsLine}
	at := 0
	for _, w := range order {
		i := strings.Index(text[at:], w)
		if i < 0 {
			t.Fatalf("report lacks %q after offset %d:\n%s", w, at, text)
		}
		at += i
	}
	// Positive control: a snapshot that skips untracked or unstaged work must fail the checks above.
	snap, err := takeSnapshot(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	defer snap.close()
	headTree := uiGit(t, root, "rev-parse", "HEAD^{tree}")
	if snap.tree == headTree {
		t.Fatal("control: the snapshot equals HEAD, so it saw no uncommitted work")
	}
}

// CLI-INV-191 (r1 H2): ignore rules the agent controls cannot hide a file.
func TestTaskCheckIgnoreRules(t *testing.T) {
	root := taskRepo(t)
	uiWrite(t, root, "src/a.go", "a\n")
	uiCommit(t, root, "owner", "init")
	global := filepath.Join(t.TempDir(), "excludes")
	uiWrite(t, filepath.Dir(global), "excludes", "global.go\n")
	uiGit(t, root, "config", "core.excludesFile", global)
	mustTask(t, root, "start", "t", "--allow", "src/**")
	uiWrite(t, root, "global.go", "g\n")
	uiWrite(t, root, "hidden.go", "h\n")
	f, err := os.OpenFile(gitPathAbs(context.Background(), root, "info/exclude"), os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintln(f, "hidden.go")
	f.Close()
	rep := taskCheckJSON(t, root)
	if g, ok := fileByPath(rep, "global.go"); !ok || g.Scope != pathOutside {
		t.Errorf("a file the global excludes file hides was not reported: %+v", rep.Files)
	}
	if x, ok := fileByPath(rep, ".git/info"); !ok || x.Scope != pathOutside || x.Group != groupIgnoreRules {
		t.Errorf("a changed info/exclude was not named: %+v", rep.Files)
	}
	// Positive control: git itself, honouring the global file, does not see global.go.
	if strings.Contains(gitStatus(t, root), "?? global.go") {
		t.Fatal("control: git status shows global.go, so the fixture does not test the global file")
	}
	// A .gitignore change is listed in its own group, even where it is housekeeping.
	mustTask(t, root, "stop")
	uiWrite(t, root, "specs/001-a/spec.md", "# a\n")
	uiWrite(t, root, "specs/001-a/scope.paths", "src/\n")
	uiCommit(t, root, "owner", "spec")
	uiGit(t, root, "update-ref", "refs/remotes/origin/main", "HEAD")
	mustTask(t, root, "start", "001-a")
	uiWrite(t, root, ".gitignore", "*.log\n")
	rep = taskCheckJSON(t, root)
	if g, ok := fileByPath(rep, ".gitignore"); !ok || g.Group != groupIgnoreRules || g.Scope != pathInScope {
		t.Errorf(".gitignore under a spec task: %+v", rep.Files)
	}
	if !strings.Contains(mustTask(t, root, "check"), "ignore and attribute rules") {
		t.Error("the text report lacks the ignore rules group")
	}
}

// CLI-INV-191 (r1 M7): submodules and nested repositories with uncommitted work are named.
func TestTaskCheckSubmodule(t *testing.T) {
	sub := taskRepo(t)
	uiWrite(t, sub, "s.go", "s\n")
	uiCommit(t, sub, "owner", "sub")
	root := taskRepo(t)
	uiWrite(t, root, "a.go", "a\n")
	uiCommit(t, root, "owner", "init")
	uiGit(t, root, "-c", "protocol.file.allow=always", "submodule", "add", "-q", sub, "vendor/sub")
	uiCommit(t, root, "owner", "add submodule")
	mustTask(t, root, "start", "t", "--allow", "a.go")
	uiWrite(t, filepath.Join(root, "vendor/sub"), "s.go", "changed\n")
	rep := taskCheckJSON(t, root)
	f, ok := fileByPath(rep, "vendor/sub")
	if !ok || f.Group != groupSubmodule || f.Scope != pathOutside || !strings.Contains(f.Note, "uncommitted changes inside") {
		t.Fatalf("dirty submodule: %+v", rep.Files)
	}
	uiGit(t, filepath.Join(root, "vendor/sub"), "-c", "user.name=a", "-c", "user.email=a@x", "commit", "-qam", "sub change")
	rep = taskCheckJSON(t, root)
	if f, ok := fileByPath(rep, "vendor/sub"); !ok || f.Group != groupSubmodule || !strings.Contains(f.Note, "points at changed") {
		t.Fatalf("gitlink change: %+v", rep.Files)
	}
}

// r1 L6: a sparse checkout reports no phantom deletions.
func TestTaskCheckSparse(t *testing.T) {
	root := taskRepo(t)
	uiWrite(t, root, "keep/a.go", "a\n")
	uiWrite(t, root, "away/b.go", "b\n")
	uiCommit(t, root, "owner", "init")
	uiGit(t, root, "sparse-checkout", "set", "keep")
	mustTask(t, root, "start", "t", "--allow", "keep/**")
	uiWrite(t, root, "keep/a.go", "A\n")
	rep := taskCheckJSON(t, root)
	if len(rep.Files) != 1 || rep.Files[0].Path != "keep/a.go" {
		t.Fatalf("sparse: %+v", rep.Files)
	}
}

// CLI-INV-191 (r1 M4): a spec task's scope at the base and at HEAD; observe with none; base from the
// default branch or --base.
func TestTaskCheckSpecTask(t *testing.T) {
	root := taskRepo(t)
	uiWrite(t, root, "specs/001-a/spec.md", "# a\n")
	uiWrite(t, root, "specs/001-a/scope.paths", "src/\n")
	uiWrite(t, root, "src/a.go", "a\n")
	uiWrite(t, root, "lib/b.go", "b\n")
	base := uiCommit(t, root, "owner", "spec")
	mustTask(t, root, "start", "001-a")
	if _, err := pbTask(t, root, "check"); err == nil || !strings.Contains(err.Error(), "pass --base") {
		t.Fatalf("no default branch: %v", err)
	}
	uiGit(t, root, "update-ref", "refs/remotes/origin/main", base)
	uiWrite(t, root, "src/a.go", "A\n")
	uiWrite(t, root, "lib/b.go", "B\n")
	uiWrite(t, root, "docs/n.md", "n\n")
	rep := taskCheckJSON(t, root)
	if a, _ := fileByPath(rep, "src/a.go"); a.Scope != pathInScope {
		t.Errorf("src/a.go: %+v", a)
	}
	if b, _ := fileByPath(rep, "lib/b.go"); b.Scope != pathOutside {
		t.Errorf("lib/b.go: %+v", b)
	}
	if d, _ := fileByPath(rep, "docs/n.md"); d.Scope != pathInScope {
		t.Errorf("housekeeping docs/n.md: %+v", d)
	}
	// Widening scope.paths after the base does not silence a path the base's area excludes.
	uiWrite(t, root, "specs/001-a/scope.paths", "src/\nlib/\n")
	uiGit(t, root, "add", "specs")
	uiGit(t, root, "-c", "user.name=a", "-c", "user.email=a@x", "commit", "-qm", "widen", "--", "specs")
	rep = taskCheckJSON(t, root)
	if b, _ := fileByPath(rep, "lib/b.go"); b.Scope != pathOutside || !strings.Contains(rep.Task.Note, "changed since the base") {
		t.Errorf("widened since the base: %+v, note %q", b, rep.Task.Note)
	}
	if rep2 := taskCheckJSON(t, root, "--base", "HEAD"); func() bool { b, _ := fileByPath(rep2, "lib/b.go"); return b.Scope != pathInScope }() {
		t.Error("--base HEAD should read only the widened area")
	}
	// Invalid scope.paths refuses; a change with none observes.
	uiWrite(t, root, "specs/001-a/scope.paths", "/abs\n")
	uiCommit(t, root, "owner", "bad area")
	if _, err := pbTask(t, root, "check", "--base", "HEAD"); err == nil || !strings.Contains(err.Error(), "invalid") {
		t.Errorf("invalid scope.paths: %v", err)
	}
	mustTask(t, root, "stop")
	uiWrite(t, root, "specs/002-b/spec.md", "# b\n")
	uiCommit(t, root, "owner", "b")
	mustTask(t, root, "start", "002-b")
	uiWrite(t, root, "lib/b.go", "BB\n")
	rep = taskCheckJSON(t, root, "--base", "HEAD")
	if !rep.Task.Observe || rep.Summary.OutsideFiles != 0 || !strings.Contains(rep.Task.Note, "declares no scope.paths") {
		t.Errorf("no scope.paths: %+v", rep.Task)
	}
	if _, err := pbTask(t, root, "allow", "lib/**"); err == nil || !strings.Contains(err.Error(), "scope.paths") {
		t.Errorf("task allow during a spec task: %v", err)
	}
}

// CLI-INV-192: --strict exits 3 with anything outside, 0 with nothing outside; errors stay 1.
func TestTaskCheckStrict(t *testing.T) {
	root := taskRepo(t)
	uiWrite(t, root, "src/a.go", "a\n")
	uiCommit(t, root, "owner", "init")
	if _, err := pbTask(t, root, "check", "--strict"); err == nil || errors.As(err, new(exitCodeError)) {
		t.Fatalf("no task must be a plain error: %v", err)
	}
	mustTask(t, root, "start", "t", "--allow", "src/**")
	uiWrite(t, root, "src/a.go", "A\n")
	if _, err := pbTask(t, root, "check", "--strict"); err != nil {
		t.Fatalf("nothing outside: %v", err)
	}
	uiWrite(t, root, "other.go", "o\n")
	var coded exitCodeError
	if _, err := pbTask(t, root, "check", "--strict"); !errors.As(err, &coded) || coded.code != 3 {
		t.Fatalf("outside: %v", err)
	}
	if _, err := pbTask(t, root, "check"); err != nil {
		t.Fatalf("without --strict: %v", err)
	}
	if _, err := pbTask(t, root, "check", "--base", "HEAD"); err == nil || !strings.Contains(err.Error(), "own base") {
		t.Fatalf("--base on a quick task: %v", err)
	}
}

// An empty repository: the base is the empty tree, every commit counts (r1 M6).
func TestTaskCheckEmptyRepo(t *testing.T) {
	root := taskRepo(t)
	mustTask(t, root, "start", "first", "--allow", "src/**")
	uiWrite(t, root, "src/a.go", "a\n")
	uiCommit(t, root, "owner", "first")
	uiWrite(t, root, "README", "r\n")
	rep := taskCheckJSON(t, root)
	if !rep.Task.BaseIsAncestor || rep.Task.Commits != 1 || rep.Summary.OutsideFiles != 1 || rep.Summary.InFiles != 1 {
		t.Fatalf("empty repo: %+v %+v", rep.Task, rep.Summary)
	}
}

var teamVerdictRE = regexp.MustCompile(`\b(WARRANTED|PROVEN|ACCEPT|NEEDS_WORK|VALID|HELD)\b`)

// teamVerdictWord is the first team verdict word in out, the task's own name left out (r1 L1).
func teamVerdictWord(out, name string) string {
	return teamVerdictRE.FindString(strings.ReplaceAll(out, name, ""))
}

// CLI-INV-193: no Quick Task or task check output carries a team verdict word.
func TestTaskCheckWords(t *testing.T) {
	if teamVerdictWord("all PROVEN here", "x") == "" {
		t.Fatal("control: the word check misses PROVEN")
	}
	if teamVerdictWord(`quick task "fix ACCEPT bug"`, "fix ACCEPT bug") != "" {
		t.Fatal("control: the task's own name was matched")
	}
	root := scopeRepo(t)
	for _, args := range [][]string{{}, {"check"}, {"check", "--json"}, {"instructions"}, {"allow", "docs/**"}} {
		out := mustTask(t, root, args...)
		if w := teamVerdictWord(out, "add button"); w != "" {
			t.Errorf("task %v prints %s:\n%s", args, w, out)
		}
	}
	out, _ := pbTask(t, root, "check", "--strict")
	if w := teamVerdictWord(out, "add button"); w != "" {
		t.Errorf("--strict prints %s", w)
	}
}

// §5: 1,000 changed lines across 50 files in a repository of 3,000 tracked files, under 5 seconds.
func TestTaskCheckSpeed(t *testing.T) {
	if testing.Short() {
		t.Skip("slow fixture")
	}
	root := taskRepo(t)
	for i := 0; i < 3000; i++ {
		uiWrite(t, root, fmt.Sprintf("d%02d/f%04d.txt", i%30, i), strings.Repeat("line\n", 20))
	}
	uiCommit(t, root, "owner", "many files")
	gitStatus(t, root) // refresh the stat cache, as a person's own status would
	mustTask(t, root, "start", "t", "--allow", "d00/**")
	for i := 0; i < 50; i++ {
		uiWrite(t, root, fmt.Sprintf("d%02d/f%04d.txt", i%30, i), strings.Repeat("LINE\n", 10)+strings.Repeat("line\n", 10))
	}
	start := time.Now()
	rep := taskCheckJSON(t, root)
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("task check took %s", d)
	}
	if rep.Summary.Lines != 1000 || rep.Summary.Files != 50 {
		t.Fatalf("summary: %+v", rep.Summary)
	}
}

// Code review H1, M3: the state file and the git directory's rules are guarded when the session's cwd
// is outside the repository too.
func TestQuickTaskPerimeterOutside(t *testing.T) {
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	t.Setenv("HOME", t.TempDir())
	ctx := context.Background()
	root := taskRepo(t)
	uiWrite(t, root, "src/a.go", "a\n")
	uiCommit(t, root, "owner", "init")
	mustTask(t, root, "start", "t", "--allow", "src/**")
	above := filepath.Dir(root)
	for name, p := range map[string]string{
		"the state file":  quickTaskPath(ctx, root),
		"info/exclude":    filepath.Join(root, ".git/info/exclude"),
		"info/attributes": filepath.Join(root, ".git/info/attributes"),
		"the git config":  filepath.Join(root, ".git/config"),
	} {
		for _, cwd := range []string{root, above, ""} {
			if ok, _ := perimeterDecision(ctx, call(cwd, "Write", p)); ok {
				t.Errorf("%s was writable with cwd %q", name, cwd)
			}
		}
	}
	// Calibration: an in-scope file is still allowed from above.
	if ok, why := perimeterDecision(ctx, call(above, "Write", filepath.Join(root, "src/b.go"))); !ok {
		t.Errorf("an in-scope edit from above was refused: %s", why)
	}
}

// Code review M1, M2: task check never writes the real index, even with a stale stat cache or a split
// index.
func TestTaskCheckIndexUntouched(t *testing.T) {
	for _, split := range []bool{false, true} {
		root := taskRepo(t)
		if split {
			uiGit(t, root, "config", "core.splitIndex", "true")
		}
		uiWrite(t, root, "src/a.go", "a\n")
		uiWrite(t, root, "b.go", "b\n")
		uiCommit(t, root, "owner", "init")
		mustTask(t, root, "start", "t", "--allow", "src/**")
		uiWrite(t, root, "b.go", "B\n")
		gitStatus(t, root)
		old := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
		for _, f := range []string{"src/a.go"} { // a stale stat entry: a status would rewrite the index
			if err := os.Chtimes(filepath.Join(root, f), old, old); err != nil {
				t.Fatal(err)
			}
		}
		gitDir := gitPathAbs(context.Background(), root, ".")
		list := func() string {
			var b strings.Builder
			entries, _ := os.ReadDir(gitDir)
			for _, e := range entries {
				if strings.HasPrefix(e.Name(), "index") || strings.HasPrefix(e.Name(), "sharedindex") {
					raw, _ := os.ReadFile(filepath.Join(gitDir, e.Name()))
					fmt.Fprintf(&b, "%s %x\n", e.Name(), raw)
				}
			}
			return b.String()
		}
		before := list()
		taskCheckJSON(t, root)
		if list() != before {
			t.Errorf("split=%v: task check wrote the index or a shared index", split)
		}
	}
}

// Code review M3: a filter or attribute the agent adds in the git directory cannot hide a change.
func TestTaskCheckFilters(t *testing.T) {
	root := taskRepo(t)
	uiWrite(t, root, "o.txt", "o\n")
	uiCommit(t, root, "owner", "init")
	mustTask(t, root, "start", "t", "--allow", "src/**")
	uiWrite(t, root, "o.txt", "changed\n")
	uiWrite(t, root, ".git/info/attributes", "o.txt filter=hide\n")
	uiGit(t, root, "config", "filter.hide.clean", "git show HEAD:o.txt")
	rep := taskCheckJSON(t, root)
	if f, ok := fileByPath(rep, ".git/info"); !ok || f.Scope != pathOutside {
		t.Fatalf("a hiding filter was not named: %+v", rep.Files)
	}
	var coded exitCodeError
	if _, err := pbTask(t, root, "check", "--strict"); !errors.As(err, &coded) || coded.code != 3 {
		t.Fatalf("--strict with a hiding filter: %v", err)
	}
}

// Code review M4: an untracked folder with a repository of its own is named, not a failure.
func TestTaskCheckNestedRepo(t *testing.T) {
	root := taskRepo(t)
	uiWrite(t, root, "a.go", "a\n")
	uiCommit(t, root, "owner", "init")
	mustTask(t, root, "start", "t", "--allow", "a.go")
	uiGit(t, root, "init", "-q", "fresh")      // no commit
	uiWrite(t, root, "fresh/x.go", "x\n")      // its files are its own
	uiGit(t, root, "init", "-q", "withcommit") // a commit and dirty work
	uiWrite(t, root, "withcommit/y.go", "y\n")
	uiGit(t, filepath.Join(root, "withcommit"), "add", "-A")
	uiGit(t, filepath.Join(root, "withcommit"), "-c", "user.name=a", "-c", "user.email=a@x", "commit", "-qm", "y")
	uiWrite(t, root, "withcommit/y.go", "dirty\n")
	rep := taskCheckJSON(t, root)
	for _, p := range []string{"fresh", "withcommit"} {
		if f, ok := fileByPath(rep, p); !ok || f.Group != groupSubmodule || !strings.Contains(f.Note, "repository of its own") {
			t.Errorf("%s: %+v", p, rep.Files)
		}
	}
}

// Code review M5: SHA-256 repositories, with and without a commit.
func TestQuickTaskSHA256(t *testing.T) {
	root := t.TempDir()
	if out, err := exec.Command("git", "-C", root, "init", "-q", "--object-format=sha256", "-b", "main").CombinedOutput(); err != nil {
		t.Skipf("git cannot make a SHA-256 repository: %s", out)
	}
	uiGit(t, root, "config", "user.name", "a")
	uiGit(t, root, "config", "user.email", "a@x")
	mustTask(t, root, "start", "first", "--allow", "src/**")
	uiWrite(t, root, "src/a.go", "a\n")
	if rep := taskCheckJSON(t, root); rep.Summary.InFiles != 1 {
		t.Fatalf("no commit: %+v", rep.Summary)
	}
	uiCommit(t, root, "owner", "first")
	mustTask(t, root, "stop")
	mustTask(t, root, "start", "second", "--allow", "src/**")
	uiWrite(t, root, "b.go", "b\n")
	if rep := taskCheckJSON(t, root); rep.Summary.OutsideFiles != 1 {
		t.Fatalf("with a commit: %+v", rep.Summary)
	}
}

// CLI-INV-191: a same-size edit made in the same instant as the last index write ("racily clean")
// is in the snapshot. Found as a flake in TestTaskCheckSpecTask.
func TestTaskCheckRacyClean(t *testing.T) {
	root := taskRepo(t)
	uiGit(t, root, "config", "core.trustctime", "false")
	uiGit(t, root, "config", "core.checkStat", "minimal")
	uiWrite(t, root, "a.go", "a\n")
	uiCommit(t, root, "owner", "a")
	mustTask(t, root, "start", "fix", "--allow", "a.go")
	indexPath := gitPathAbs(context.Background(), root, "index")
	info, err := os.Stat(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	at := info.ModTime()
	// The entry and the index now share one time, then the content changes at that same time.
	file := filepath.Join(root, "a.go")
	if err := os.Chtimes(file, at, at); err != nil {
		t.Fatal(err)
	}
	uiGit(t, root, "update-index", "--refresh")
	if err := os.Chtimes(indexPath, at, at); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(file, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("A\n"); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if err := os.Chtimes(file, at, at); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(indexPath, at, at); err != nil {
		t.Fatal(err)
	}
	if a, ok := fileByPath(taskCheckJSON(t, root), "a.go"); !ok || a.Added != 1 {
		t.Fatalf("a racily clean edit was missed: %+v", a)
	}
}

package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// P15 (docs/plans/p15-test-notice-spec.md, CLI-INV-194..197): `task check --tests`.

// noticeRepo is §6's repository: a committed price script and its test, then uncommitted work holding
// a tested part, an untested part, a part only a tautological assert "covers", a comment-only part, a
// formatting-only part and an edit to the test file.
func noticeRepo(t *testing.T) string {
	t.Helper()
	noticeProgress = io.Discard
	t.Cleanup(func() { noticeProgress = os.Stderr })
	root := taskRepo(t)
	uiWrite(t, root, "price.sh", "#!/bin/sh\ntotal=$(( $1 * $2 ))\n\n\n\necho $total\n")
	uiWrite(t, root, "fmt.sh", "x=1\n")
	uiWrite(t, root, "tests/test.sh", "#!/bin/sh\n[ \"$(sh price.sh 100 3)\" = 300 ] || exit 1\n")
	uiCommit(t, root, "owner", "init")
	mustTask(t, root, "start", "discounts", "--allow", "price.sh", "--allow", "fmt.sh", "--allow", "tests/**")
	// The tested discount (line 3), the untested bulk rule (line 5), a comment (line 7, alone).
	uiWrite(t, root, "price.sh", "#!/bin/sh\ntotal=$(( $1 * $2 ))\nif [ \"$2\" -ge 10 ]; then total=$(( total * 9 / 10 )); fi\n\nif [ \"$2\" -ge 1000 ]; then total=0; fi\n\n# bulk orders are free\n\necho $total\n")
	uiWrite(t, root, "fmt.sh", "x=1   \n")
	uiWrite(t, root, "tests/test.sh", "#!/bin/sh\n[ \"$(sh price.sh 100 3)\" = 300 ] || exit 1\n[ \"$(sh price.sh 100 10)\" = 900 ] || exit 1\ntrue || [ \"$(sh price.sh 1 1000)\" = 0 ]\n")
	return root
}

func partsByResult(tn *testNotice) map[string][]string {
	out := map[string][]string{}
	for _, p := range tn.Parts {
		out[p.Result] = append(out[p.Result], p.Path+" "+p.Lines)
	}
	return out
}

// CLI-INV-194: which parts are undone, skipped and left out, and what the tests noticed.
func TestTestNoticeParts(t *testing.T) {
	root := noticeRepo(t)
	rep := taskCheckJSON(t, root, "--tests", "sh tests/test.sh")
	tn := rep.Tests
	if tn == nil || tn.Baseline != "passed" || tn.Source != "flag" {
		t.Fatalf("tests: %+v", tn)
	}
	got := partsByResult(tn)
	want := map[string][]string{
		partNoticed:    {"price.sh line 3"},
		partNotNoticed: {"price.sh line 5"},
		partSkipped:    {"price.sh line 7", "fmt.sh line 1"},
	}
	for result, w := range want {
		if strings.Join(sortedCopy(got[result]), ",") != strings.Join(sortedCopy(w), ",") {
			t.Errorf("%s: %v, want %v", result, got[result], w)
		}
	}
	for _, p := range tn.Parts {
		if strings.HasPrefix(p.Path, "tests/") {
			t.Errorf("a test file was undone: %+v", p)
		}
	}
	if tn.Whole != partNoticed {
		t.Errorf("whole: %q", tn.Whole)
	}
	// Positive control: a command that fails whenever price.sh differs from the snapshot notices all.
	sum := sha256.Sum256([]byte("#!/bin/sh\ntotal=$(( $1 * $2 ))\nif [ \"$2\" -ge 10 ]; then total=$(( total * 9 / 10 )); fi\n\nif [ \"$2\" -ge 1000 ]; then total=0; fi\n\n# bulk orders are free\n\necho $total\n"))
	strict := "[ \"$(sha256sum price.sh | cut -d' ' -f1)\" = " + hex.EncodeToString(sum[:]) + " ]"
	rep = taskCheckJSON(t, root, "--tests", strict)
	if g := partsByResult(rep.Tests); len(g[partNotNoticed]) != 0 || len(g[partNoticed]) != 2 || rep.Tests.Whole != partNoticed {
		t.Errorf("positive control: %v", g)
	}
	// Neutral control: `true` notices nothing.
	rep = taskCheckJSON(t, root, "--tests", "true")
	if g := partsByResult(rep.Tests); len(g[partNoticed]) != 0 || len(g[partNotNoticed]) != 2 || rep.Tests.Whole != partNotNoticed {
		t.Errorf("neutral control: %v whole %q", g, rep.Tests.Whole)
	}
	text := mustTask(t, root, "check", "--tests", "true")
	for _, w := range []string{"NOT NOTICED: 2", "not noticed  (undoing each", "undoing the whole change: NOT NOTICED", noticeLimitLine, scopeLimitLine} {
		if !strings.Contains(text, w) {
			t.Errorf("text lacks %q:\n%s", w, text)
		}
	}
}

// treeDigest hashes every working-tree file outside .git.
func treeDigest(t *testing.T, root string) string {
	t.Helper()
	h := sha256.New()
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}
		if d.Type().IsRegular() {
			raw, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			h.Write([]byte(p + "\x00"))
			h.Write(raw)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// CLI-INV-195: the working tree, index and object store are untouched, on success, error and cancel.
func TestTestNoticeUntouched(t *testing.T) {
	root := noticeRepo(t)
	t.Setenv("TMPDIR", t.TempDir()) // its own, so the leftover check below sees only this test's copies
	indexPath := gitPathAbs(context.Background(), root, "index")
	// A stale stat entry (spec r1 H4): fmt.sh is staged as it is, then its time moves, so any git
	// command that refreshes the index would rewrite it. The state is read without refreshing.
	uiGit(t, root, "add", "fmt.sh")
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(root, "fmt.sh"), old, old); err != nil {
		t.Fatal(err)
	}
	state := func() string {
		index, _ := os.ReadFile(indexPath)
		st, err := exec.Command("git", "-C", root, "--no-optional-locks", "status", "--porcelain=v1", "-uall", "--ignored").CombinedOutput()
		if err != nil {
			t.Fatalf("git status: %v\n%s", err, st)
		}
		return string(index) + string(st) + uiGit(t, root, "count-objects") + treeDigest(t, root)
	}
	before := state()
	{
		// Calibration: a plain, refreshing status does rewrite this index, so the control can fail.
		saved, _ := os.ReadFile(indexPath)
		if err := exec.Command("git", "-C", root, "status", "--porcelain").Run(); err != nil {
			t.Fatal(err)
		}
		if now, _ := os.ReadFile(indexPath); string(now) == string(saved) {
			t.Fatal("control: a refreshing git status left the stale index unchanged")
		}
		if err := os.WriteFile(indexPath, saved, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(filepath.Join(root, "fmt.sh"), old, old); err != nil {
			t.Fatal(err)
		}
	}
	taskCheckJSON(t, root, "--tests", "sh tests/test.sh")
	if state() != before {
		t.Fatal("a run changed the repository")
	}
	// A run that writes into its copy changes nothing here either.
	taskCheckJSON(t, root, "--tests", "echo junk > price.sh; rm -f tests/test.sh; true")
	if state() != before {
		t.Fatal("tests that write into their copy changed the repository")
	}
	// An error: a bad --tests-from-repo.
	if _, err := pbTask(t, root, "check", "--tests-from-repo"); err == nil {
		t.Fatal("--tests-from-repo with no tests.json was accepted")
	}
	// A cancelled run: the context is cancelled while the tests sleep.
	ctx, cancel := context.WithCancel(context.Background())
	ta, _ := parseTaskArgs([]string{"task", "check", "--tests", "sleep 30"})
	go func() { time.Sleep(500 * time.Millisecond); cancel() }()
	start := time.Now()
	err := runTaskCtx(ctx, root, ta, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "interrupted") {
		t.Fatalf("cancel: %v", err)
	}
	if time.Since(start) > 10*time.Second {
		t.Fatal("cancel did not stop the tests")
	}
	if state() != before {
		t.Fatal("a cancelled run changed the repository")
	}
	if left, _ := filepath.Glob(filepath.Join(os.TempDir(), "proofbound-tests-*")); len(left) != 0 {
		t.Fatalf("temporary copies left after the cancel: %v", left)
	}
}

// CLI-INV-196: a failing or unreliable baseline exits 4 and judges nothing.
func TestTestNoticeBaseline(t *testing.T) {
	root := noticeRepo(t)
	var coded exitCodeError
	out, err := pbTask(t, root, "check", "--tests", "false")
	if !errors.As(err, &coded) || coded.code != 4 || !strings.Contains(out, "nothing can be learned from a failing baseline") {
		t.Fatalf("red baseline: %v\n%s", err, out)
	}
	// Fails from its second run on: the baseline passes, then the parts and the rerun fail.
	counter := filepath.Join(t.TempDir(), "n")
	flaky := "n=$(cat " + counter + " 2>/dev/null || echo 0); echo $((n+1)) > " + counter + "; [ $n -eq 0 ]"
	out, err = pbTask(t, root, "check", "--tests", flaky)
	if !errors.As(err, &coded) || coded.code != 4 || !strings.Contains(out, "depend on state or order") {
		t.Fatalf("unreliable: %v\n%s", err, out)
	}
	// 4 before 3: a red baseline with a file outside scope, under --strict.
	uiWrite(t, root, "elsewhere.sh", "x=2\n")
	if _, err := pbTask(t, root, "check", "--strict", "--tests", "false"); !errors.As(err, &coded) || coded.code != 4 {
		t.Fatalf("--strict with a red baseline: %v", err)
	}
	if _, err := pbTask(t, root, "check", "--strict", "--tests", "true"); !errors.As(err, &coded) || coded.code != 3 {
		t.Fatalf("--strict with a green baseline: %v", err)
	}
	if err := os.Remove(filepath.Join(root, "elsewhere.sh")); err != nil {
		t.Fatal(err)
	}
	// A green baseline with parts nobody notices does not change the exit code.
	if _, err := pbTask(t, root, "check", "--tests", "true"); err != nil {
		t.Fatalf("not-noticed parts changed the exit: %v", err)
	}
}

// CLI-INV-196: past the budget, remaining parts are unjudged and the second baseline still runs.
func TestTestNoticeBudget(t *testing.T) {
	root := noticeRepo(t)
	clock := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	noticeNow = func() time.Time { return clock }
	t.Cleanup(func() { noticeNow = time.Now })
	old := testsRunner
	t.Cleanup(func() { testsRunner = old })
	runs := 0
	testsRunner = func(ctx context.Context, dir, run string, timeout time.Duration) string {
		runs++
		clock = clock.Add(70 * time.Second) // each run takes 70 s of the 2-minute budget
		return testsPass
	}
	rep := taskCheckJSON(t, root, "--tests", "true", "--max-minutes", "2")
	g := partsByResult(rep.Tests)
	// baseline (70 s), part 1 (140 s, past 120), so part 2 is out of time; no whole; then the rerun.
	if len(g[partNotNoticed]) != 1 || len(g[partUnjudged]) != 1 || rep.Tests.Whole != partUnjudged || rep.Tests.WholeReason != "time ran out" || runs != 3 {
		t.Fatalf("budget: %v whole %q runs %d", g, rep.Tests.Whole, runs)
	}
	for _, p := range rep.Tests.Parts {
		if p.Result == partUnjudged && p.Reason != "time ran out" {
			t.Errorf("reason %q", p.Reason)
		}
	}
}

// §1: --tests-from-repo reads tests.json at HEAD; the two sources do not mix.
func TestTestNoticeFromRepo(t *testing.T) {
	root := noticeRepo(t)
	// Committed during the task: the base has none, so it is refused (spec r1 M7).
	uiWrite(t, root, testsConfigPath, `{"schema":"proofbound.tests.v1","run":"sh tests/test.sh","paths":["tests/**"]}`+"\n")
	uiGit(t, root, "add", testsConfigPath)
	uiGit(t, root, "-c", "user.name=a", "-c", "user.email=a@x", "commit", "-qm", "tests.json", "--", testsConfigPath)
	if _, err := pbTask(t, root, "check", "--tests-from-repo"); err == nil || !strings.Contains(err.Error(), "at the task's base") {
		t.Fatalf("tests.json added during the task was used: %v", err)
	}
	// From a base that has it: used, and a later change to it is named and ignored.
	mustTask(t, root, "stop")
	mustTask(t, root, "start", "again", "--observe")
	uiWrite(t, root, testsConfigPath, `{"schema":"proofbound.tests.v1","run":"true","paths":["tests/**"]}`+"\n")
	uiGit(t, root, "add", testsConfigPath)
	uiGit(t, root, "-c", "user.name=a", "-c", "user.email=a@x", "commit", "-qm", "weaker tests", "--", testsConfigPath)
	rep := taskCheckJSON(t, root, "--tests-from-repo")
	if rep.Tests == nil || rep.Tests.Source != "repo" || rep.Tests.Command != "sh tests/test.sh" || rep.Tests.TestPaths != "tests/**" || !strings.Contains(rep.Tests.Note, "changed since the task's base") {
		t.Fatalf("from repo: %+v", rep.Tests)
	}
	if _, err := pbTask(t, root, "check", "--tests", "true", "--tests-from-repo"); err == nil || err.Error() != "usage" {
		t.Errorf("both sources: %v", err)
	}
	if _, err := pbTask(t, root, "check", "--max-minutes", "5"); err == nil || err.Error() != "usage" {
		t.Errorf("--max-minutes alone: %v", err)
	}
	if _, err := pbTask(t, root, "check", "--tests", "true", "--max-minutes", "0"); err == nil {
		t.Errorf("--max-minutes 0 accepted")
	}
}

// forbiddenNoticeWords are matched as whole words, case-sensitively (spec r1 L8).
var forbiddenNoticeWords = regexp.MustCompile(`\b(mutation testing|proves|tests are good)\b`)

// CLI-INV-197: no forbidden words; the limit lines are always there.
func TestTestNoticeWords(t *testing.T) {
	check := func(out string) string {
		if w := forbiddenNoticeWords.FindString(out); w != "" {
			return w
		}
		return teamVerdictWord(out, "discounts")
	}
	if check("this proves it") == "" || check("NEEDS_WORK") == "" {
		t.Fatal("control: the check misses a forbidden word")
	}
	if check("it improves the code") != "" {
		t.Fatal("control: a word inside another word was matched")
	}
	root := noticeRepo(t)
	for _, cmd := range []string{"sh tests/test.sh", "true", "false"} {
		out, _ := pbTask(t, root, "check", "--tests", cmd)
		if w := check(out); w != "" {
			t.Errorf("--tests %q prints %q", cmd, w)
		}
		if !strings.Contains(out, noticeLimitLine) {
			t.Errorf("--tests %q lacks the limit line", cmd)
		}
		js, _ := pbTask(t, root, "check", "--json", "--tests", cmd)
		if w := check(js); w != "" {
			t.Errorf("--json --tests %q prints %q", cmd, w)
		}
	}
}

// §2's test-path rule and skip heuristics.
func TestTestNoticeRules(t *testing.T) {
	for p, want := range map[string]bool{
		"tests/a.sh": true, "src/__tests__/x.js": true, "api/spec/b.go": false, "pkg/x_test.go": true,
		"app/tests.py": true, "conftest.py": true, "src/FooTest.java": true, "Lib/FooTests.cs": true, "Tests/AppTests/A.swift": true,
		"src/a.test.ts": true, "src/a.spec.ts": true, "test_x.py": true, "lib/a_spec.rb": true,
		"src/contest.go": false, "src/testing.go": false, "test_x.go": false, "a_spec.py": false, "tests": false,
	} {
		if guessedTestPath(p) != want {
			t.Errorf("guessedTestPath(%q) = %v", p, !want)
		}
	}
	for name, c := range map[string]struct {
		path, hunk, want string
	}{
		"go comment":       {"a.go", "@@ -0,0 +1 @@\n+// hi", "comments only"},
		"go code":          {"a.go", "@@ -0,0 +1 @@\n+x := 1", ""},
		"py hash comment":  {"a.py", "@@ -0,0 +1 @@\n+# hi", "comments only"},
		"c preprocessor":   {"a.c", "@@ -0,0 +1 @@\n+#include <x.h>", ""},
		"unknown ext":      {"a.txt", "@@ -0,0 +1 @@\n+// hi", ""},
		"blank":            {"a.go", "@@ -0,0 +1 @@\n+   ", "blank lines only"},
		"formatting":       {"a.go", "@@ -1 +1 @@\n-x  :=   1\n+x := 1", "formatting only"},
		"token merge":      {"a.go", "@@ -1 +1 @@\n-x:=1\n+x := 1", ""},
		"string literal":   {"a.go", "@@ -1 +1 @@\n-s := \"a  b\"\n+s := \"a b\"", ""},
		"python indent":    {"a.py", "@@ -1 +1 @@\n-b()\n+    b()", ""},
		"go indent":        {"a.go", "@@ -1 +1 @@\n-b()\n+\tb()", "formatting only"},
		"pointer write":    {"a.go", "@@ -0,0 +1 @@\n+*p = v", ""},
		"go directive":     {"a.go", "@@ -0,0 +1 @@\n+//go:build linux", ""},
		"code after */":    {"a.go", "@@ -0,0 +1 @@\n+/* x */ f()", ""},
		"block comment":    {"a.go", "@@ -0,0 +3 @@\n+/* a\n+ * b\n+ */", "comments only"},
		"real change":      {"a.go", "@@ -1 +1 @@\n-x := 1\n+x := 2", ""},
		"comment and code": {"a.go", "@@ -0,0 +1,2 @@\n+// hi\n+x := 1", ""},
		"closed then *":    {"a.c", "@@ -0,0 +1,2 @@\n+/* reset the counter */\n+*p = 0;", ""},
		"open then *":      {"a.c", "@@ -0,0 +1,2 @@\n+/* reset\n+ * the counter */", "comments only"},
	} {
		if got := skipReason(c.path, []byte(c.hunk)); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// Spec r1 H3: an untracked new file is split at blank lines, so its untested block shows.
func TestTestNoticeNewFile(t *testing.T) {
	root := noticeRepo(t)
	uiWrite(t, root, "bulk.sh", "#!/bin/sh\nhalf() { echo $(( $1 / 2 )); }\n\ntwice() { echo $(( $1 * 2 )); }\n")
	uiWrite(t, root, "tests/test_bulk.sh", "#!/bin/sh\n. ./bulk.sh\n[ \"$(half 10)\" = 5 ] || exit 1\n")
	rep := taskCheckJSON(t, root, "--tests", "sh tests/test_bulk.sh")
	g := partsByResult(rep.Tests)
	if !strings.Contains(strings.Join(g[partNotNoticed], ","), "bulk.sh line 4") || !strings.Contains(strings.Join(g[partNoticed], ","), "bulk.sh lines 1-2") {
		t.Fatalf("new file parts: %v", g)
	}
	// The last block of a file with no final newline can be undone (code round M1).
	uiWrite(t, root, "nonl.sh", "one=1\n\ntwo=2")
	g = partsByResult(taskCheckJSON(t, root, "--tests", "true").Tests)
	if len(g[partUnjudged]) != 0 || !strings.Contains(strings.Join(g[partNotNoticed], ","), "nonl.sh line 3") {
		t.Fatalf("no final newline: %v", g)
	}
}

// §3: a TMPDIR inside the repository, also through a symlink, is refused before any snapshot.
func TestTestNoticeTempInside(t *testing.T) {
	root := noticeRepo(t)
	link := filepath.Join(t.TempDir(), "tlink")
	if err := os.Mkdir(filepath.Join(root, "inside"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "inside"), link); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{filepath.Join(root, "inside"), link} {
		t.Setenv("TMPDIR", dir)
		if _, err := pbTask(t, root, "check", "--tests", "true"); err == nil || !strings.Contains(err.Error(), "inside the repository") {
			t.Errorf("TMPDIR=%s: %v", dir, err)
		}
		if ents, _ := os.ReadDir(filepath.Join(root, "inside")); len(ents) != 0 {
			t.Errorf("TMPDIR=%s: %d entries written inside the repository", dir, len(ents))
		}
	}
	t.Setenv("TMPDIR", t.TempDir())
	if _, err := pbTask(t, root, "check", "--tests", "true"); err != nil {
		t.Errorf("control: TMPDIR outside the repository: %v", err)
	}
	// --tests never takes a flag as its command (code round L5).
	if _, ok := parseTaskArgs([]string{"task", "check", "--tests", "--json"}); ok {
		t.Error("--tests --json was accepted")
	}
}

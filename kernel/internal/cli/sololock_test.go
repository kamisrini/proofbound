package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Solo locks: docs/plans/p16-solo-lock-spec.md §10, CLI-INV-198..203.

const soloPrice = `#!/bin/sh
unit=$1
qty=$2
total=$(( unit * qty ))
discount=0
if [ "$qty" -ge 10 ]; then
  discount=10
fi
if [ "$qty" -ge 1000 ]; then
  discount=55
fi
total=$(( total * (100 - discount) / 100 ))
tax=$(( total / 20 ))
total=$(( total + tax ))
echo "total $total"
echo "discount $discount"
echo "tax $tax"
`

const soloTest = `#!/bin/sh
[ "$(sh src/price.sh 100 3 | head -1)" = "total 315" ] || exit 1
[ "$(sh src/price.sh 100 10 | head -1)" = "total 945" ] || exit 1
`

// pbSolo runs a solo-lock command, returning stdout, stderr and the error.
func pbSolo(t *testing.T, root string, args ...string) (string, string, error) {
	t.Helper()
	a, matched, ok := parseSoloLockArgs(append([]string{"lock"}, args...))
	if !matched || !ok {
		return "", "", errors.New("usage")
	}
	var out, errw bytes.Buffer
	soloProgressOut = &errw
	defer func() { soloProgressOut = os.Stderr }()
	err := runSoloLock(context.Background(), root, a, &out)
	return out.String(), errw.String(), err
}

func soloExit(err error) int {
	var coded exitCodeError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &coded):
		return coded.code
	}
	return 1
}

var soloAddArgs = []string{"--area", "src/**", "--checks", "tests/**", "--build", "sh -n src/price.sh", "--run", "sh tests/test.sh",
	"--case", "bulk=sh src/price.sh 100 1000", "--case", "small=sh src/price.sh 7 3", "--control-ext", ".sh", "--mutants", "10"}

// soloRepo is a committed pricing script with a committed solo lock on it.
func soloRepo(t *testing.T) string {
	t.Helper()
	root := taskRepo(t)
	uiWrite(t, root, "src/price.sh", soloPrice)
	uiWrite(t, root, "tests/test.sh", soloTest)
	uiWrite(t, root, "README.md", "# pricing\n")
	uiCommit(t, root, "owner", "pricing")
	out, errs, err := pbSolo(t, root, append([]string{"add", "pricing"}, soloAddArgs...)...)
	if err != nil {
		t.Fatalf("lock add: %v\n%s\n%s", err, out, errs)
	}
	uiCommit(t, root, "owner", "lock pricing")
	return root
}

func soloResult(t *testing.T, root string) soloCheck {
	t.Helper()
	a, _, _ := parseSoloLockArgs([]string{"lock", "check", "--json"})
	var out bytes.Buffer
	soloProgressOut = io.Discard
	defer func() { soloProgressOut = os.Stderr }()
	err := runSoloLock(context.Background(), root, a, &out)
	var rep soloReport
	if jerr := json.Unmarshal(out.Bytes(), &rep); jerr != nil || len(rep.Locks) != 1 {
		t.Fatalf("lock check --json: %v %v\n%s", err, jerr, out.String())
	}
	c := rep.Locks[0]
	want := 0
	switch c.Result {
	case soloChanged, soloEdited, soloWeak:
		want = 3
	}
	if soloExit(err) != want {
		t.Fatalf("%s: exit %d, want %d (%v)", c.Result, soloExit(err), want, err)
	}
	return c
}

// CLI-INV-198: the file's shape; P13's bounds through the shared code; no team fields.
func TestSoloLockFile(t *testing.T) {
	root := soloRepo(t)
	raw, _ := os.ReadFile(filepath.Join(root, ".proofbound/solo-locks/pricing.json"))
	if _, err := parseSoloLock(raw); err != nil {
		t.Fatalf("control: the recorded lock does not parse: %v", err)
	}
	for name, edit := range map[string][2]string{
		"promises":     {`"schema"`, `"promises": [], "schema"`},
		"verifiers":    {`"schema"`, `"verifiers": ["fl-ci"], "schema"`},
		"unknown":      {`"schema"`, `"nope": 1, "schema"`},
		"floor":        {`"mutants": 10`, `"mutants": 10, "floor_percent": 40`},
		"mutants":      {`"mutants": 10`, `"mutants": 5`},
		"no recorded":  {`"recorded"`, `"x_recorded"`},
		"p13 schema":   {soloLockSchema, lockSchema},
		"empty checks": {`"checks": [`, `"x": [`},
	} {
		bad := strings.Replace(string(raw), edit[0], edit[1], 1)
		if bad == string(raw) {
			t.Fatalf("%s: the edit did not apply", name)
		}
		if _, err := parseSoloLock([]byte(bad)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// run with no checks (the shared rule), and a lone build.
	if err := checkSoloFields(soloLockFile{Schema: soloLockSchema, Area: []string{"src/**"}, Build: "true", Run: "true"}); err == nil {
		t.Error("run without checks was accepted")
	}
	if err := checkSoloFields(soloLockFile{Schema: soloLockSchema, Area: []string{"src/**"}, Build: "true", Cases: []lockCase{{"a", "true"}}}); err != nil {
		t.Errorf("control: a cases-only lock was refused: %v", err)
	}
}

// CLI-INV-199: what lock add writes and refuses; nothing is written on a refusal.
func TestSoloLockAdd(t *testing.T) {
	root := taskRepo(t)
	uiWrite(t, root, "src/price.sh", soloPrice)
	uiWrite(t, root, "tests/test.sh", soloTest)
	uiCommit(t, root, "owner", "pricing")
	objects := uiGit(t, root, "count-objects")
	refuse := func(why string, args ...string) {
		t.Helper()
		out, errs, err := pbSolo(t, root, append([]string{"add", "pricing"}, args...)...)
		if err == nil {
			t.Fatalf("%s: accepted\n%s", why, out)
		}
		if _, statErr := os.Stat(filepath.Join(root, ".proofbound")); statErr == nil {
			t.Fatalf("%s: a refused add wrote files", why)
		}
		_ = errs
	}
	refuse("a case printing the time", "--area", "src/**", "--build", "true", "--case", "now=date +%N")
	refuse("checks matching no file", "--area", "src/**", "--checks", "nothing/**", "--build", "true", "--run", "true")
	refuse("a run that fails as it stands", "--area", "src/**", "--checks", "tests/**", "--build", "true", "--run", "false")
	refuse("too weak to tell", "--area", "src/**", "--checks", "tests/**", "--build", "sh -n src/price.sh", "--run", "true", "--control-ext", ".sh", "--mutants", "10")
	// A lock .gitignore would hide is refused, before anything is written (code round M2).
	uiWrite(t, root, ".gitignore", "*.out\n")
	refuse("an ignored case output", soloAddArgs...)
	if _, _, err := pbSolo(t, root, append([]string{"add", "pricing"}, soloAddArgs...)...); err == nil || !strings.Contains(err.Error(), "would be ignored by git") {
		t.Errorf("the ignored-output refusal does not say why: %v", err)
	}
	if err := os.Remove(filepath.Join(root, ".gitignore")); err != nil {
		t.Fatal(err)
	}
	out, errs, err := pbSolo(t, root, append([]string{"add", "pricing"}, soloAddArgs...)...)
	if err != nil || !strings.Contains(out, soloHeld) {
		t.Fatalf("lock add: %v\n%s\n%s", err, out, errs)
	}
	for _, line := range strings.Split(strings.TrimSpace(gitStatus(t, root)), "\n") {
		if !strings.HasPrefix(line, "?? .proofbound/solo-locks/") {
			t.Errorf("git status after lock add: %q", line)
		}
	}
	if uiGit(t, root, "count-objects") != objects {
		t.Error("lock add wrote to the object store")
	}
	dir, _ := soloRecordDir(context.Background(), root, "pricing")
	if ents, _ := os.ReadDir(dir); len(ents) != 1 {
		t.Errorf("the record of lock add: %d entries", len(ents))
	}
	if _, _, err := pbSolo(t, root, append([]string{"add", "pricing"}, soloAddArgs...)...); err == nil || !strings.Contains(err.Error(), "--again") {
		t.Errorf("a second add: %v", err)
	}
	// A test inside the area is named, since it is not frozen.
	uiWrite(t, root, "lib/x_test.go", "package lib\n")
	uiWrite(t, root, "lib/x.go", "package lib\n")
	if _, errs, _ := pbSolo(t, root, "add", "lib", "--area", "lib/**", "--build", "true", "--case", "a=echo a"); !strings.Contains(errs, "lib/x_test.go") {
		t.Errorf("no warning for a test inside the area: %s", errs)
	}
	// In an initialized repository the team path is named.
	init := taskRepo(t)
	uiWrite(t, init, profilePath, "{}\n")
	uiWrite(t, init, "src/price.sh", soloPrice)
	uiCommit(t, init, "owner", "init")
	if _, _, err := pbSolo(t, init, append([]string{"add", "pricing"}, soloAddArgs...)...); err == nil || !strings.Contains(err.Error(), "lock record") {
		t.Errorf("an initialized repository: %v", err)
	}
}

// CLI-INV-200, 201: the four results, on an uncommitted rewrite that adds an untracked area file.
func TestSoloLockResults(t *testing.T) {
	root := soloRepo(t)
	if c := soloResult(t, root); c.Result != soloHeld {
		t.Fatalf("control: the unchanged lock: %+v", c)
	}
	// A rewrite keeping every output: the arithmetic moved into a new, untracked helper file, so a
	// run that read the repository's objects instead of the snapshot's could not see it (r1 M1).
	uiWrite(t, root, "src/calc.sh", "discount_of() {\n  d=0\n  if [ \"$1\" -ge 10 ]; then\n    d=10\n  fi\n  if [ \"$1\" -ge 1000 ]; then\n    d=55\n  fi\n  echo $d\n}\ntax_of() {\n  echo $(( $1 * 5 / 100 ))\n}\n")
	uiWrite(t, root, "src/price.sh", "#!/bin/sh\n. src/calc.sh\nunit=$1\nqty=$2\ndiscount=$(discount_of $qty)\ntotal=$(( unit * qty * (100 - discount) / 100 ))\ntax=$(tax_of $total)\ntotal=$(( total + tax ))\necho \"total $total\"\necho \"discount $discount\"\necho \"tax $tax\"\n")
	if c := soloResult(t, root); c.Result != soloHeld || !strings.Contains(c.Reason, "matched") {
		t.Fatalf("a rewrite keeping every output: %+v", c)
	}
	uiGit(t, root, "checkout", "-q", "src/price.sh")
	os.Remove(filepath.Join(root, "src/calc.sh"))
	// A changed price.
	uiWrite(t, root, "src/price.sh", strings.Replace(soloPrice, "discount=55", "discount=50", 1))
	if c := soloResult(t, root); c.Result != soloChanged || !strings.Contains(c.Reason, "case bulk: line 1 differs") {
		t.Fatalf("a changed price: %+v", c)
	}
	uiGit(t, root, "checkout", "-q", "src/price.sh")
	// Code that keeps state between runs.
	state := filepath.Join(t.TempDir(), "n")
	uiWrite(t, root, "src/price.sh", strings.Replace(soloPrice, "unit=$1", "unit=$1\nn=$(cat "+state+" 2>/dev/null || echo 0); n=$((n+1)); echo $n > "+state+"\n[ $n -gt 4 ] && unit=$((unit+1))", 1))
	if c := soloResult(t, root); c.Result != soloChanged || !strings.Contains(c.Reason, "run again unchanged") {
		t.Fatalf("state between runs: %+v", c)
	}
	uiGit(t, root, "checkout", "-q", "src/price.sh")
	// Edited inputs: nothing runs. The sentinel proves it, and fires on the unedited lock (control).
	sentinel := filepath.Join(t.TempDir(), "ran")
	// A lock whose build carries a sentinel, recorded by lock add.
	root2 := taskRepo(t)
	uiWrite(t, root2, "src/price.sh", soloPrice)
	uiWrite(t, root2, "tests/test.sh", soloTest)
	uiWrite(t, root2, "README.md", "# pricing\n")
	uiCommit(t, root2, "owner", "pricing")
	args := append([]string{"add", "pricing"}, soloAddArgs...)
	for i, a := range args {
		if a == "sh -n src/price.sh" {
			args[i] = "touch " + sentinel + "; sh -n src/price.sh"
		}
	}
	if _, errs, err := pbSolo(t, root2, args...); err != nil {
		t.Fatalf("lock add with a sentinel: %v %s", err, errs)
	}
	uiCommit(t, root2, "owner", "lock")
	os.Remove(sentinel)
	if c := soloResult(t, root2); c.Result != soloHeld {
		t.Fatalf("sentinel lock: %+v", c)
	}
	if _, err := os.Stat(sentinel); err != nil {
		t.Fatal("control: the build sentinel did not fire on the unedited lock")
	}
	for name, edit := range map[string]func(){
		"a checks file": func() { uiWrite(t, root2, "tests/test.sh", soloTest+"true\n") },
		"an output":     func() { uiWrite(t, root2, ".proofbound/solo-locks/pricing/bulk.out", "exit 0\nx\n") },
		"the lock file": func() {
			b, _ := os.ReadFile(filepath.Join(root2, ".proofbound/solo-locks/pricing.json"))
			uiWrite(t, root2, ".proofbound/solo-locks/pricing.json", strings.Replace(string(b), `"mutants": 10`, `"mutants": 10, "floor_percent": 50`, 1))
		},
		"a new checks file": func() { uiWrite(t, root2, "tests/helper.sh", "true\n") },
	} {
		os.Remove(sentinel)
		edit()
		c := soloResult(t, root2)
		if c.Result != soloEdited {
			t.Errorf("%s: %+v", name, c)
		}
		if _, err := os.Stat(sentinel); err == nil {
			t.Errorf("%s: an edited lock was run", name)
		}
		uiGit(t, root2, "checkout", "-q", "--", ".")
		uiGit(t, root2, "clean", "-qfd", "tests")
	}
	// Neutral control: a file outside the area, the checks and the lock.
	uiWrite(t, root2, "README.md", "# pricing, edited\n")
	if c := soloResult(t, root2); c.Result != soloHeld {
		t.Errorf("an edit outside the lock: %+v", c)
	}
	uiGit(t, root2, "checkout", "-q", "README.md")
	// Code the tests do not exercise: too weak to tell.
	uiWrite(t, root, "src/price.sh", soloPrice+strings.Repeat("echo note >/dev/null\n", 9))
	if c := soloResult(t, root); c.Result != soloWeak || !strings.Contains(c.Reason, "below the floor") {
		t.Fatalf("unexercised code: %+v", c)
	}
}

// CLI-INV-199, 200: re-recording, its difference, the pre-commit hook, removal, branches.
func TestSoloLockReRecord(t *testing.T) {
	root := soloRepo(t)
	uiWrite(t, root, "src/price.sh", strings.Replace(soloPrice, "discount=55", "discount=50", 1))
	// A floor lowered by hand, then --again: both named.
	lockPath := filepath.Join(root, ".proofbound/solo-locks/pricing.json")
	raw, _ := os.ReadFile(lockPath)
	uiWrite(t, root, ".proofbound/solo-locks/pricing.json", strings.Replace(string(raw), `"mutants": 10`, `"mutants": 10, "floor_percent": 85`, 1))
	out, errs, err := pbSolo(t, root, "add", "pricing", "--again")
	if err != nil {
		t.Fatalf("--again: %v %s", err, errs)
	}
	for _, want := range []string{"the lock file was edited since your last commit", "floor_percent: 80 → 85", "recorded output of bulk: changed"} {
		if !strings.Contains(out, want) {
			t.Errorf("--again does not say %q:\n%s", want, out)
		}
	}
	c := soloResult(t, root)
	if c.Result != soloHeld || len(c.Notes) == 0 || !strings.Contains(c.Notes[0], "re-recorded since your last commit: floor_percent: 80 → 85") {
		t.Fatalf("a re-record before its commit: %+v", c)
	}
	// The commit goes through a pre-commit hook that runs lock check (spec r2 H-1).
	bin := filepath.Join(t.TempDir(), "pb")
	if out, err := exec.Command("go", "build", "-o", bin, "github.com/kamisrini/proofbound/kernel/cmd/proofbound").CombinedOutput(); err != nil {
		t.Skipf("cannot build the binary here: %v %s", err, out)
	}
	hook := filepath.Join(root, ".git/hooks/pre-commit")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\nexec "+bin+" lock check >/dev/null 2>&1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	uiGit(t, root, "add", "-A")
	if out, err := exec.Command("git", "-C", root, "-c", "user.name=owner", "-c", "user.email=owner@example.com", "commit", "-q", "-m", "bulk is 50%").CombinedOutput(); err != nil {
		t.Fatalf("the hook blocked the re-record's commit: %v %s", err, out)
	}
	if c := soloResult(t, root); c.Result != soloHeld || !strings.Contains(c.LastChanged, "bulk is 50%") {
		t.Fatalf("after the commit: %+v", c)
	}
	// Control: the same hook blocks a changed output.
	uiWrite(t, root, "src/price.sh", strings.Replace(soloPrice, "discount=55", "discount=40", 1))
	uiGit(t, root, "add", "-A")
	if err := exec.Command("git", "-C", root, "-c", "user.name=owner", "-c", "user.email=owner@example.com", "commit", "-q", "-m", "x").Run(); err == nil {
		t.Fatal("control: the hook let a changed output through")
	}
	os.Remove(hook)
	uiGit(t, root, "reset", "-q", "--hard")
	// Back to the older lock this clone recorded: held (the record is a set).
	uiGit(t, root, "checkout", "-q", "HEAD~1")
	if c := soloResult(t, root); c.Result != soloHeld {
		t.Fatalf("the older recorded lock: %+v", c)
	}
	uiGit(t, root, "checkout", "-q", "main")
	// Removal: a block, exit 0, until committed.
	if _, _, err := pbSolo(t, root, "remove", "pricing"); err != nil {
		t.Fatal(err)
	}
	if c := soloResult(t, root); c.Result != soloRemoved {
		t.Fatalf("removed: %+v", c)
	}
	dir, _ := soloRecordDir(context.Background(), root, "pricing")
	if ents, _ := os.ReadDir(dir); len(ents) == 0 {
		t.Error("lock remove dropped the record")
	}
}

// A lock in a repository with no commit yet: "new" and "not committed yet" (spec r2 M4).
func TestSoloLockNoCommit(t *testing.T) {
	root := taskRepo(t)
	uiWrite(t, root, "src/price.sh", soloPrice)
	uiWrite(t, root, "tests/test.sh", soloTest)
	if _, errs, err := pbSolo(t, root, append([]string{"add", "pricing"}, soloAddArgs...)...); err != nil {
		t.Fatalf("lock add: %v %s", err, errs)
	}
	c := soloResult(t, root)
	if c.Result != soloHeld || c.LastChanged != "last changed: not committed yet" || len(c.Notes) != 1 || c.Notes[0] != "new since your last commit" {
		t.Fatalf("no commit yet: %+v", c)
	}
	raw, _ := os.ReadFile(filepath.Join(root, ".proofbound/solo-locks/pricing.json"))
	if f, _ := parseSoloLock(raw); f.Recorded.Commit != "" {
		t.Errorf("recorded.commit with no HEAD: %q", f.Recorded.Commit)
	}
}

// CLI-INV-200 (spec r1 H2): worktrees share the record; a fresh clone must trust; a forged commit is caught.
func TestSoloLockClone(t *testing.T) {
	root := soloRepo(t)
	wt := filepath.Join(t.TempDir(), "wt")
	uiGit(t, root, "worktree", "add", "-q", wt, "-b", "wt")
	if c := soloResult(t, wt); c.Result != soloHeld {
		t.Fatalf("a linked worktree: %+v", c)
	}
	clone := filepath.Join(t.TempDir(), "clone")
	if out, err := exec.Command("git", "clone", "-q", root, clone).CombinedOutput(); err != nil {
		t.Fatalf("clone: %v %s", err, out)
	}
	c := soloResult(t, clone)
	if c.Result != soloEdited || !strings.Contains(c.Reason, "not recorded in this clone") || !strings.Contains(c.Hint, "lock trust") {
		t.Fatalf("a fresh clone: %+v", c)
	}
	out, _, err := pbSolo(t, clone, "trust", "pricing")
	if err != nil || !strings.Contains(out, "as written in the file") || !strings.Contains(out, "lock pricing") {
		t.Fatalf("lock trust: %v\n%s", err, out)
	}
	if c := soloResult(t, clone); c.Result != soloHeld {
		t.Fatalf("after lock trust: %+v", c)
	}
	// An edit, re-digested and committed where it was never recorded: tests edited.
	uiWrite(t, root, "tests/test.sh", "#!/bin/sh\ntrue\n")
	raw, _ := os.ReadFile(filepath.Join(root, ".proofbound/solo-locks/pricing.json"))
	f, _ := parseSoloLock(raw)
	f.Recorded.ChecksSHA256["tests/test.sh"] = sha256Hex([]byte("#!/bin/sh\ntrue\n"))
	forged, _ := json.MarshalIndent(f, "", "  ")
	uiWrite(t, root, ".proofbound/solo-locks/pricing.json", string(forged)+"\n")
	uiCommit(t, root, "agent", "tidy tests")
	if c := soloResult(t, root); c.Result != soloEdited || !strings.Contains(c.Reason, "not recorded in this clone") {
		t.Fatalf("a forged, committed lock: %+v", c)
	}
	// lock trust refuses an uncommitted lock.
	uiWrite(t, clone, ".proofbound/solo-locks/pricing.json", string(forged))
	if _, _, err := pbSolo(t, clone, "trust", "pricing"); err == nil {
		t.Error("lock trust accepted an uncommitted lock")
	}
}

// CLI-INV-201: lock check writes nothing; a cancel exits 130 and never reads changed.
func TestSoloLockUntouched(t *testing.T) {
	root := soloRepo(t)
	t.Setenv("TMPDIR", t.TempDir())
	indexPath := gitPathAbs(context.Background(), root, "index")
	state := func() string {
		index, _ := os.ReadFile(indexPath)
		st, _ := exec.Command("git", "-C", root, "--no-optional-locks", "status", "--porcelain=v1", "-uall", "--ignored").CombinedOutput()
		return string(index) + string(st) + uiGit(t, root, "count-objects") + treeDigest(t, root)
	}
	before := state()
	soloResult(t, root)
	if state() != before {
		t.Fatal("a held lock check changed the repository")
	}
	uiWrite(t, root, "src/price.sh", strings.Replace(soloPrice, "discount=55", "discount=50", 1))
	before = state()
	soloResult(t, root)
	if state() != before {
		t.Fatal("lock check changed the repository")
	}
	// Cancelled mid-run: the build sleeps.
	uiGit(t, root, "checkout", "-q", "src/price.sh")
	ctx, cancel := context.WithCancel(context.Background())
	a, _, _ := parseSoloLockArgs([]string{"lock", "check"})
	slow := strings.Replace(soloPrice, "unit=$1", "sleep 30\nunit=$1", 1)
	uiWrite(t, root, "src/price.sh", slow)
	before = state()
	go func() { time.Sleep(700 * time.Millisecond); cancel() }()
	var out, errw bytes.Buffer
	soloProgressOut = &errw
	err := runSoloLock(ctx, root, a, &out)
	soloProgressOut = os.Stderr
	if soloExit(err) != 130 || strings.Contains(out.String(), soloChanged) {
		t.Fatalf("cancel: exit %d %v\n%s", soloExit(err), err, out.String())
	}
	// Nor on stderr: an interrupted run is no result (code round M1).
	for _, w := range []string{soloChanged, soloWeak, soloEdited, "held"} {
		if strings.Contains(errw.String(), w) {
			t.Fatalf("a cancelled lock check printed %q on stderr:\n%s", w, errw.String())
		}
	}
	if state() != before {
		t.Fatal("a cancelled lock check changed the repository")
	}
	if left, _ := filepath.Glob(filepath.Join(os.TempDir(), "proofbound-*")); len(left) != 0 {
		t.Fatalf("temporary directories left: %v", left)
	}
}

// CLI-INV-202: no forbidden word on stdout or stderr, for every command and result.
func TestSoloLockWords(t *testing.T) {
	forbidden := regexp.MustCompile(`\b(HELD|FAIL|WEAK|WARRANTED|PROVEN|ACCEPT|NEEDS_WORK|VALID)\b`)
	if forbidden.FindString("lock x: HELD") == "" || forbidden.FindString("held (unverified)") != "" {
		t.Fatal("control: the matcher is wrong")
	}
	root := soloRepo(t)
	var all strings.Builder
	run := func(args ...string) {
		out, errs, _ := pbSolo(t, root, args...)
		all.WriteString(out + errs)
	}
	run("check")
	uiWrite(t, root, "src/price.sh", strings.Replace(soloPrice, "discount=55", "discount=50", 1))
	run("check")
	uiWrite(t, root, "src/price.sh", soloPrice+strings.Repeat("echo note >/dev/null\n", 9))
	run("check")
	uiGit(t, root, "checkout", "-q", "src/price.sh")
	uiWrite(t, root, "tests/test.sh", soloTest+"true\n")
	run("check")
	uiGit(t, root, "checkout", "-q", "tests/test.sh")
	run("list")
	run("promote", "pricing")
	run("add", "pricing", "--again")
	text := strings.ReplaceAll(all.String(), "pricing", "")
	if w := forbidden.FindString(text); w != "" {
		t.Fatalf("output prints %q:\n%s", w, text)
	}
	if !strings.Contains(all.String(), soloLimitLine1) {
		t.Error("the limit lines are missing")
	}
}

// CLI-INV-203: promote writes nothing and prints a P13 file that cannot count until filled in.
func TestSoloLockPromote(t *testing.T) {
	root := soloRepo(t)
	before := gitStatus(t, root)
	out, _, err := pbSolo(t, root, "promote", "pricing")
	if err != nil {
		t.Fatal(err)
	}
	if gitStatus(t, root) != before {
		t.Fatal("promote wrote something")
	}
	start, end := strings.Index(out, "{"), strings.Index(out, "\n}")
	if start < 0 || end < 0 {
		t.Fatalf("no lock file in:\n%s", out)
	}
	draft := out[start : end+2]
	if _, err := parseLockFile([]byte(draft)); err == nil {
		t.Fatal("the draft parses before its placeholders are filled in")
	}
	filled := strings.NewReplacer(`"BR-…"`, `"BR-pricing-ab12cd"`, `"O-…"`, `"O-1"`, `"fl-…"`, `"fl-ci"`).Replace(draft)
	if _, err := parseLockFile([]byte(filled)); err != nil {
		t.Fatalf("the filled-in draft does not parse: %v\n%s", err, filled)
	}
	for _, want := range []string{"git mv .proofbound/solo-locks/pricing/bulk.out .proofbound/locks/pricing/bulk.out", "proofbound lock record pricing", "fl- key, which you do not hold"} {
		if !strings.Contains(out, want) {
			t.Errorf("promote does not say %q", want)
		}
	}
	uiWrite(t, root, ".proofbound/locks/pricing.json", "{}\n")
	if _, _, err := pbSolo(t, root, "promote", "pricing"); err == nil {
		t.Error("promote over an existing P13 lock")
	}
}

// P16 §8: the hook refuses an agent's edit to a solo lock's files and its record, only once one exists.
func TestSoloLockPerimeter(t *testing.T) {
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	ctx := context.Background()
	plain := taskRepo(t)
	uiWrite(t, plain, "README.md", "x\n")
	uiCommit(t, plain, "owner", "init")
	if ok, why := perimeterDecision(ctx, call(plain, "Write", filepath.Join(plain, ".proofbound/solo-locks/x.json"))); !ok {
		t.Fatalf("control: no solo lock yet, refused: %s", why)
	}
	root := soloRepo(t)
	record, _ := soloRecordDir(ctx, root, "pricing")
	for name, p := range map[string]string{
		"the lock file": filepath.Join(root, ".proofbound/solo-locks/pricing.json"),
		"an output":     filepath.Join(root, ".proofbound/solo-locks/pricing/bulk.out"),
		"a new lock":    filepath.Join(root, ".proofbound/solo-locks/other.json"),
		"the record":    filepath.Join(record, "x.add.json"),
	} {
		for _, cwd := range []string{root, filepath.Dir(root)} {
			if ok, _ := perimeterDecision(ctx, call(cwd, "Write", p)); ok {
				t.Errorf("%s (cwd %s): allowed", name, cwd)
			}
		}
	}
	if ok, why := perimeterDecision(ctx, call(root, "Edit", filepath.Join(root, "src/price.sh"))); !ok {
		t.Errorf("neutral control: area code refused: %s", why)
	}
}

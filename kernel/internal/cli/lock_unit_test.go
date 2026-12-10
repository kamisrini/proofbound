package cli

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// P13 tests that need git and a shell but no record (spec §9). Every lock here is run for real; no test
// calls a model.

// lockUnit is a repository where alice committed src/a.sh, tests/run.sh and the lock "export" with
// its recorded case; nothing else.
type lockUnit struct {
	*laneFix
	ctx context.Context
}

var lockUnitSeed = bytes.Repeat([]byte{7}, ed25519.SignatureSize)

func unitLockJSON(tweak func(m map[string]any)) string {
	m := map[string]any{
		"schema":             lockSchema,
		"area":               []string{"src/**"},
		"checks":             []string{"tests/**"},
		"promises":           []map[string]string{{"requirement": "FR-001", "obligation": "O-FR-001"}},
		"build":              "sh -n src/a.sh",
		"run":                "sh tests/run.sh",
		"cases":              []map[string]string{{"name": "all", "run": "sh src/a.sh"}},
		"mutants":            30,
		"control_extensions": []string{".sh"},
		"verifiers":          []string{"fl-gpt"},
		"workflow":           ".github/workflows/proofbound-lock.yml",
		"timeout_seconds":    30,
	}
	if tweak != nil {
		tweak(m)
	}
	raw, _ := json.MarshalIndent(m, "", "  ")
	return string(raw) + "\n"
}

// newLockUnit commits files as alice, then the lock over them with its cases recorded.
func newLockUnit(t *testing.T, files map[string]string, tweak func(m map[string]any)) *lockUnit {
	t.Helper()
	u := &lockUnit{laneFix: newLaneFix(t, ""), ctx: context.Background()}
	uiWrite(t, u.root, ".github/workflows/proofbound-lock.yml", "name: proofbound lock\n")
	if files == nil {
		files = map[string]string{"src/a.sh": lockSource(20, "echo %d")}
	}
	if _, ok := files["tests/run.sh"]; !ok {
		files["tests/run.sh"] = "sh src/a.sh | grep -qx 1\n"
	}
	for p, body := range files {
		uiWrite(t, u.root, p, body)
	}
	u.commit(lanePersonA, "", "code and tests")
	uiWrite(t, u.root, lockFilePath("export"), unitLockJSON(tweak))
	if err := lockRecordCmd(u.ctx, u.root, lockArgs{verb: "record", name: "export"}, io.Discard); err != nil {
		t.Fatalf("lock record: %v", err)
	}
	u.commit(lanePersonA, "", "lock the export")
	return u
}

// agent commits files (a nil body deletes) as the agent.
func (u *lockUnit) agent(files map[string]*string) string {
	u.t.Helper()
	for p, body := range files {
		if body == nil {
			_ = os.Remove(filepath.Join(u.root, filepath.FromSlash(p)))
			continue
		}
		uiWrite(u.t, u.root, p, *body)
	}
	return u.commit(laneClaude, "ag-claude", "rewrite\n\nIntent: sdd:001-export")
}

func strp(s string) *string { return &s }

// lock is the lock "export" as it judges x.
func (u *lockUnit) lock(x string) lockState {
	u.t.Helper()
	l, ok := lockAt(u.ctx, u.root, uiGit(u.t, u.root, "rev-parse", x+"^1"), x, "export")
	if !ok {
		u.t.Fatalf("no lock export at %s^1", x[:12])
	}
	return l
}

// run runs the lock on x with seed.
func (u *lockUnit) run(x string, seed []byte) lockResult {
	u.t.Helper()
	res, err := runLock(u.ctx, u.root, x, u.lock(x), seed, func(string, ...any) {})
	if err != nil {
		u.t.Fatalf("runLock: %v", err)
	}
	return res
}

func TestLockFile(t *testing.T) {
	good := func(tweak func(m map[string]any)) []byte { return []byte(unitLockJSON(tweak)) }
	if f, err := parseLockFile(good(nil)); err != nil || f.FloorPercent != 80 || f.spotPercent() != 10 {
		t.Fatalf("the valid lock: %+v %v", f, err)
	}
	if f, err := parseLockFile(good(func(m map[string]any) { m["spot_check_percent"] = 0 })); err != nil || f.spotPercent() != 0 {
		t.Errorf("spot_check_percent 0 is kept: %v %d", err, f.spotPercent())
	}
	if f, err := parseLockFile(good(func(m map[string]any) { delete(m, "run") })); err != nil || f.Run != "" {
		t.Errorf("cases alone is a lock: %v", err)
	}
	bad := map[string]func(m map[string]any){
		"schema":        func(m map[string]any) { m["schema"] = "proofbound.lock.v2" },
		"no area":       func(m map[string]any) { m["area"] = []string{} },
		"absolute area": func(m map[string]any) { m["area"] = []string{"/src/**"} },
		"no promises":   func(m map[string]any) { m["promises"] = []map[string]string{} },
		"bad obligation": func(m map[string]any) {
			m["promises"] = []map[string]string{{"requirement": "FR-001", "obligation": "O 1"}}
		},
		"no run or cases": func(m map[string]any) { delete(m, "run"); delete(m, "cases") },
		"two-line build":  func(m map[string]any) { m["build"] = "a\nb" },
		"case name":       func(m map[string]any) { m["cases"] = []map[string]string{{"name": "All", "run": "x"}} },
		"duplicate case": func(m map[string]any) {
			m["cases"] = []map[string]string{{"name": "a", "run": "x"}, {"name": "a", "run": "y"}}
		},
		"mutants 9":      func(m map[string]any) { m["mutants"] = 9 },
		"mutants 101":    func(m map[string]any) { m["mutants"] = 101 },
		"floor 49":       func(m map[string]any) { m["floor_percent"] = 49 },
		"spot -1":        func(m map[string]any) { m["spot_check_percent"] = -1 },
		"spot 101":       func(m map[string]any) { m["spot_check_percent"] = 101 },
		"timeout":        func(m map[string]any) { m["timeout_seconds"] = testsMaxTimeout + 1 },
		"no verifiers":   func(m map[string]any) { m["verifiers"] = []string{} },
		"not an fl- key": func(m map[string]any) { m["verifiers"] = []string{"alice"} },
		"workflow":       func(m map[string]any) { m["workflow"] = "ci/lock.yml" },
		"extension":      func(m map[string]any) { m["control_extensions"] = []string{"sh"} },
		"adopt":          func(m map[string]any) { m["adopt"] = []map[string]string{{"path": "tests/x", "blob": "nope"}} },
		"unknown field":  func(m map[string]any) { m["power"] = 100 },
	}
	for name, tweak := range bad {
		if _, err := parseLockFile(good(tweak)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// checks take precedence over area (r2 M6): tests beside the code are allowed.
	f, _ := parseLockFile(good(func(m map[string]any) {
		m["area"], m["checks"] = []string{"pkg/**"}, []string{"pkg/**/*_test.go"}
	}))
	if !lockInArea(f, "pkg/a.go") || lockInArea(f, "pkg/a_test.go") || !lockInChecks(f, "pkg/a_test.go") {
		t.Errorf("checks do not take precedence over area")
	}
}

// TestLockFailClosed: an invalid person's version, a missing .out and an oversized .out are each
// invalid, accept nothing, and block acceptance in their area.
func TestLockFailClosed(t *testing.T) {
	cases := map[string]struct {
		edit func(u *lockUnit)
		want string
	}{
		"invalid file": {func(u *lockUnit) {
			uiWrite(t, u.root, lockFilePath("export"), unitLockJSON(func(m map[string]any) { m["mutants"] = 5 }))
		}, "mutants must be"},
		"missing out": {func(u *lockUnit) {
			uiWrite(t, u.root, lockFilePath("export"), unitLockJSON(func(m map[string]any) {
				m["cases"] = []map[string]string{{"name": "all", "run": "sh src/a.sh"}, {"name": "two", "run": "sh src/a.sh"}}
			}))
		}, "no recorded output"},
		"oversized out": {func(u *lockUnit) {
			uiWrite(t, u.root, lockOutPath("export", "all"), "exit 0\n"+strings.Repeat("x", lockMaxOut))
		}, "over 1 MiB"},
		"empty area": {func(u *lockUnit) {
			uiWrite(t, u.root, lockFilePath("export"), unitLockJSON(func(m map[string]any) { m["checks"] = []string{"tests/**", "src/**"} }))
		}, "is left in its area"},
		"trust input in area": {func(u *lockUnit) {
			uiWrite(t, u.root, lockFilePath("export"), unitLockJSON(func(m map[string]any) { m["area"] = []string{"src/**", ".github/**"} }))
		}, "a trust input"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			u := newLockUnit(t, nil, nil)
			c.edit(u)
			u.commit(lanePersonA, "", "a person's lock edit")
			x := u.agent(map[string]*string{"src/a.sh": strp(lockSource(20, "printf '%%s\\n' %d"))})
			l := u.lock(x)
			if !strings.Contains(l.Invalid, c.want) {
				t.Fatalf("invalid = %q, want %q", l.Invalid, c.want)
			}
			if res := u.run(x, lockUnitSeed); res.Result != lockFail || !strings.Contains(res.Reason, "invalid") {
				t.Errorf("an invalid lock ran: %+v", res)
			}
			if j := lockRulesGit(u.ctx, u.root, x, ""); j.Why == "" {
				t.Errorf("an invalid lock let the rules hold")
			} else if name != "empty area" && !strings.Contains(j.Why, "invalid") {
				t.Errorf("the rules do not say the lock is invalid: %s", j.Why)
			}
		})
	}
}

// TestLockTrustInput: the lock file and its frozen inputs are a person's (§1.2).
func TestLockTrustInput(t *testing.T) {
	t.Run("agent lock edit ignored", func(t *testing.T) {
		u := newLockUnit(t, nil, nil)
		uiWrite(t, u.root, lockFilePath("export"), unitLockJSON(func(m map[string]any) { m["floor_percent"] = 50 }))
		x := u.agent(map[string]*string{"src/a.sh": strp(lockSource(20, "printf '%%s\\n' %d"))})
		if l := u.lock(x); l.File.FloorPercent != 80 {
			t.Errorf("an agent's lock file was used: floor %d", l.File.FloorPercent)
		}
	})
	t.Run("laundering", func(t *testing.T) {
		for _, person := range []bool{false, true} {
			u := newLockUnit(t, nil, nil)
			before := u.lock(u.commit(lanePersonA, "", "nothing"))
			uiWrite(t, u.root, lockOutPath("export", "all"), "exit 0\nchanged\n")
			uiWrite(t, u.root, "tests/run.sh", "exit 0\n")
			if person {
				u.commit(lanePersonB, "", "a person changes the checks")
			} else {
				u.commit(laneClaude, "ag-claude", "an agent changes the checks")
			}
			uiWrite(t, u.root, lockFilePath("export"), unitLockJSON(func(m map[string]any) { m["floor_percent"] = 70 }))
			u.commit(lanePersonA, "", "a person changes only the floor")
			x := u.agent(map[string]*string{"src/a.sh": strp(lockSource(20, "printf '%%s\\n' %d"))})
			l := u.lock(x)
			for _, p := range []string{lockOutPath("export", "all"), "tests/run.sh"} {
				same := l.Frozen[p] == before.Frozen[p]
				if same == person {
					t.Errorf("person=%v: %s frozen at %s (before %s)", person, p, l.Frozen[p], before.Frozen[p])
				}
			}
			if !person && len(l.Ignored) != 2 {
				t.Errorf("the agent's edits are not listed as ignored: %v", l.Ignored)
			}
		}
	})
	t.Run("adoption", func(t *testing.T) {
		u := newLockUnit(t, nil, nil)
		x := u.agent(map[string]*string{"tests/extra.sh": strp("sh src/a.sh | grep -qx 2\n")})
		l := u.lock(u.commit(lanePersonA, "", "nothing"))
		if _, ok := l.Frozen["tests/extra.sh"]; ok || !containsString(l.NotPart, "tests/extra.sh") {
			t.Fatalf("an agent's test is part of the lock: frozen %v, not part %v", l.Frozen, l.NotPart)
		}
		var out bytes.Buffer
		if err := lockAdoptCmd(u.ctx, u.root, lockArgs{verb: "adopt", name: "export"}, &out); err != nil || !strings.Contains(out.String(), "adopt tests/extra.sh") {
			t.Fatalf("lock adopt: %v\n%s", err, out.String())
		}
		u.commit(lanePersonA, "", "adopt the agent's test")
		blob := strings.TrimSpace(uiGit(t, u.root, "rev-parse", x+":tests/extra.sh"))
		u.agent(map[string]*string{"tests/extra.sh": strp("exit 0\n")})
		y := u.agent(map[string]*string{"src/a.sh": strp(lockSource(20, "printf '%%s\\n' %d"))})
		l = u.lock(y)
		if l.Frozen["tests/extra.sh"] != blob {
			t.Errorf("the adopted test is not frozen at its adopted blob: %q want %q", l.Frozen["tests/extra.sh"], blob)
		}
		if len(l.NotPart) != 0 {
			t.Errorf("an adopted test is still listed as not part of the lock: %v", l.NotPart)
		}
	})
}

func TestLockRecord(t *testing.T) {
	u := newLockUnit(t, nil, nil)
	data, err := os.ReadFile(filepath.Join(u.root, filepath.FromSlash(lockOutPath("export", "all"))))
	if err != nil || string(data) != "exit 0\n"+lockSource(20, "%d") {
		t.Fatalf("recorded output: %q %v", data, err)
	}
	uiWrite(t, u.root, lockFilePath("export"), unitLockJSON(func(m map[string]any) {
		m["cases"] = []map[string]string{{"name": "noise", "run": "od -An -N8 -tx8 /dev/urandom"}}
	}))
	if err := lockRecordCmd(u.ctx, u.root, lockArgs{verb: "record", name: "export"}, io.Discard); err == nil || !strings.Contains(err.Error(), "different output on two runs") {
		t.Errorf("a case that differs between runs was recorded: %v", err)
	}
	uiWrite(t, u.root, lockFilePath("export"), unitLockJSON(func(m map[string]any) {
		m["cases"] = []map[string]string{{"name": "zone", "run": "date +%Z"}}
	}))
	var got [2]string
	for i, tz := range []string{"America/New_York", "Asia/Tokyo"} {
		t.Setenv("TZ", tz)
		if err := lockRecordCmd(u.ctx, u.root, lockArgs{verb: "record", name: "export"}, io.Discard); err != nil {
			t.Fatal(err)
		}
		raw, _ := os.ReadFile(filepath.Join(u.root, filepath.FromSlash(lockOutPath("export", "zone"))))
		got[i] = string(raw)
	}
	if got[0] != got[1] || got[0] != "exit 0\nUTC\n" {
		t.Errorf("the caller's time zone reached a case: %q %q", got[0], got[1])
	}
}

// TestLockFrozenInputs (r2 H4): the run uses the frozen checks, and nothing of .proofbound/.
func TestLockFrozenInputs(t *testing.T) {
	leak := "test ! -e .proofbound && test ! -e tests/extra.sh && sh tests/run.sh"
	faithful := strp(lockSource(20, "printf '%%s\\n' %d"))
	u := newLockUnit(t, nil, func(m map[string]any) { m["run"] = leak })
	x := u.agent(map[string]*string{"src/a.sh": faithful, "tests/run.sh": strp("exit 1\n"), "tests/extra.sh": strp("exit 1\n")})
	if res := u.run(x, lockUnitSeed); res.Result != lockHeld {
		t.Errorf("an agent's test edits reached the run (or .proofbound/ did): %+v", res)
	}
	y := u.agent(map[string]*string{"tests/run.sh": nil, "tests/extra.sh": nil, "src/a.sh": strp(lockSource(20, "echo %d"))})
	if res := u.run(y, lockUnitSeed); res.Result != lockHeld {
		t.Errorf("a deleted test was not restored: %+v", res)
	}
	// Positive control: a person's same test edit is used, and the run sees it.
	uiWrite(t, u.root, "tests/run.sh", "exit 1\n")
	u.commit(lanePersonB, "", "a person breaks the test")
	z := u.agent(map[string]*string{"src/a.sh": faithful})
	if res := u.run(z, lockUnitSeed); res.Result != lockFail || !strings.Contains(res.Reason, "run failed") {
		t.Errorf("a person's test edit did not reach the run: %+v", res)
	}
}

// TestLockHeld (r2 M9): 20 candidate lines, mutants 30, all drawn.
func TestLockHeld(t *testing.T) {
	u := newLockUnit(t, nil, nil)
	x := u.agent(map[string]*string{"src/a.sh": strp(lockSource(20, "printf '%%s\\n' %d"))})
	res := u.run(x, lockUnitSeed)
	if res.Result != lockHeld || res.Mutants.Caught+res.Mutants.NotCaught != 20 || res.Mutants.Caught < 17 {
		t.Errorf("a faithful rewrite: %+v", res)
	}
	changed := strings.Replace(lockSource(20, "echo %d"), "echo 5\n", "echo 50\n", 1)
	if res := u.run(u.agent(map[string]*string{"src/a.sh": &changed}), lockUnitSeed); res.Result != lockFail || !strings.Contains(res.Reason, "case all: line 5 differs") {
		t.Errorf("a behavior change: %+v", res)
	}
	// 8 lines no case observes: 28 candidates, all drawn, 20/28 = 71%: WEAK by power, not by count.
	weak := lockSource(20, "echo %d") + lockSource(8, "echo log %d >&2")
	res = u.run(u.agent(map[string]*string{"src/a.sh": &weak}), lockUnitSeed)
	if res.Result != lockWeak || !strings.Contains(res.Reason, "below the floor") || res.Mutants.Caught != 20 || res.Mutants.NotCaught != 8 {
		t.Errorf("unexercised lines: %+v", res)
	}
}

func TestLockMutants(t *testing.T) {
	dir := t.TempDir()
	uiWrite(t, dir, "a.sh", "}\necho 1\n  ;;\necho 2\n")
	uiWrite(t, dir, "bin.sh", "echo \x00 1\n")
	got := lockCandidates(dir, []string{"a.sh", "bin.sh"}, lockUnitSeed)
	if len(got) != 2 || got[0].path != "a.sh" || got[0].line+got[1].line != 6 {
		t.Errorf("candidates: %+v", got)
	}
	entries := []treeEntry{{"100644", "blob", "", "src/a.sh"}, {"120000", "blob", "", "src/link.sh"}, {"100644", "blob", "", "tests/t.sh"}}
	if files := lockAreaFiles(entries, lockState{File: lockFile{Area: []string{"src/**", "tests/**"}, Checks: []string{"tests/**"}}}); len(files) != 1 || files[0] != "src/a.sh" {
		t.Errorf("area files: %v", files)
	}
	// The order is fixed by the seed and differs with it.
	uiWrite(t, dir, "b.sh", lockSource(20, "echo %d"))
	order := func(seed []byte) string {
		var b strings.Builder
		for _, c := range lockCandidates(dir, []string{"b.sh"}, seed) {
			fmt.Fprintf(&b, "%d,", c.line)
		}
		return b.String()
	}
	first, again := order(lockUnitSeed), order(lockUnitSeed)
	if first != again || first == order(bytes.Repeat([]byte{8}, 64)) {
		t.Errorf("seed order is not fixed by the seed")
	}
	t.Run("per file", func(t *testing.T) {
		// 10 mutants over two files: at most 5 valid from a.sh, so b.sh's 2 leave 7: WEAK by count.
		u := newLockUnit(t, map[string]string{"src/a.sh": lockSource(20, "echo %d"), "src/b.sh": "echo b1\necho b2\n"}, func(m map[string]any) {
			m["mutants"] = 10
			m["cases"] = []map[string]string{{"name": "all", "run": "sh src/a.sh; sh src/b.sh"}}
		})
		res := u.run(u.agent(map[string]*string{"src/b.sh": strp("printf 'b1\\n'\necho b2\n")}), lockUnitSeed)
		if res.Mutants.Tried != 7 || res.Result != lockWeak || !strings.Contains(res.Reason, "too few valid mutants: 7") {
			t.Errorf("per-file cap: %+v", res)
		}
	})
	t.Run("invalid replaced up to 3x", func(t *testing.T) {
		// Every deletion breaks the build, a trailing newline does not: 30 tried, none valid.
		u := newLockUnit(t, map[string]string{"src/a.sh": lockSource(40, "echo %d")}, func(m map[string]any) {
			m["mutants"], m["build"] = 10, `[ "$(grep -c . src/a.sh)" -ge 40 ]`
		})
		res := u.run(u.agent(map[string]*string{"src/a.sh": strp(lockSource(40, "printf '%%s\\n' %d"))}), lockUnitSeed)
		if res.Mutants.Tried != 30 || res.Mutants.Invalid != 30 || res.Result != lockWeak || !strings.Contains(res.Reason, "too few valid mutants: 0") {
			t.Errorf("invalid mutants: %+v", res)
		}
	})
	t.Run("calibration", func(t *testing.T) {
		// Positive control: every line a case prints is caught. Neutral: a standard-error line is not.
		body := lockSource(10, "echo %d") + "echo note >&2\n"
		u := newLockUnit(t, map[string]string{"src/a.sh": body}, func(m map[string]any) { m["mutants"] = 11 })
		res := u.run(u.agent(map[string]*string{"src/a.sh": strp(body + "\n")}), lockUnitSeed)
		if res.Mutants.Caught != 10 || res.Mutants.NotCaught != 1 {
			t.Errorf("calibration: %+v", res)
		}
	})
}

func TestLockControls(t *testing.T) {
	// A guard that fails when its own file's remaining bytes change: every mutant but the guard's own
	// line is "caught", and so is a control.
	rest := lockSource(12, "echo %d")
	guarded := fmt.Sprintf("[ \"$(sed 1d src/a.sh | wc -c)\" -eq %d ] || exit 1\n", len(rest)) + rest
	t.Run("self-hash", func(t *testing.T) {
		u := newLockUnit(t, map[string]string{"src/a.sh": rest}, nil)
		res := u.run(u.agent(map[string]*string{"src/a.sh": &guarded}), lockUnitSeed)
		if res.Result != lockFail || res.Controls.Caught != 1 || !strings.Contains(res.Reason, "cannot change behavior") {
			t.Errorf("a self-hashing rewrite: %+v", res)
		}
	})
	t.Run("self-hash, controls off", func(t *testing.T) {
		// Positive control: with no control placed, the same rewrite reads past the floor.
		u := newLockUnit(t, map[string]string{"src/a.sh": rest}, func(m map[string]any) { m["control_extensions"] = []string{} })
		res := u.run(u.agent(map[string]*string{"src/a.sh": &guarded}), lockUnitSeed)
		if res.Result != lockWeak || !strings.Contains(res.Reason, "no control could be placed") || res.PowerPercent < 90 {
			t.Errorf("controls off: %+v", res)
		}
	})
	t.Run("formatter", func(t *testing.T) {
		u := newLockUnit(t, map[string]string{"src/a.sh": lockSource(20, "echo %d"), "src/fmt.sh": "echo fmt\n"}, func(m map[string]any) {
			m["build"] = `sh -n src/a.sh && [ "$(wc -l < src/fmt.sh)" -eq 1 ]`
		})
		res := u.run(u.agent(map[string]*string{"src/a.sh": strp(lockSource(20, "printf '%%s\\n' %d"))}), lockUnitSeed)
		if res.Controls.Tried != 2 || res.Controls.Invalid != 1 || res.Result != lockHeld {
			t.Errorf("a control that breaks the build: %+v", res)
		}
	})
	dir := t.TempDir()
	for _, p := range []string{"a.yaml", "b.go", "c.txt"} {
		uiWrite(t, dir, p, "x: 1\n")
	}
	if got := lockControlFiles(dir, []string{"a.yaml", "b.go", "c.txt"}, lockFile{ControlExtensions: []string{".yaml"}}, lockUnitSeed); len(got) != 1 || got[0] != "b.go" {
		t.Errorf("control files: %v", got)
	}
}

func TestLockSymlink(t *testing.T) {
	u := newLockUnit(t, nil, nil)
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(u.root, "src", "out")); err != nil {
		t.Fatal(err)
	}
	x := u.agent(map[string]*string{"src/a.sh": strp(lockSource(20, "printf '%%s\\n' %d"))})
	if res := u.run(x, lockUnitSeed); res.Result != lockFail || !strings.Contains(res.Reason, "symlink in a locked path: src/out") {
		t.Errorf("a symlinked area directory: %+v", res)
	}
	if left, _ := os.ReadDir(outside); len(left) != 0 {
		t.Errorf("a write landed outside the copy: %v", left)
	}
	if err := lockSafeWrite(t.TempDir(), "../escape", []byte("x"), 0o644); err == nil {
		t.Errorf("lockSafeWrite wrote outside its base")
	}
}

func TestLockUnreliable(t *testing.T) {
	mark := filepath.Join(t.TempDir(), "ran")
	u := newLockUnit(t, nil, func(m map[string]any) {
		m["run"] = "if [ -e " + mark + " ]; then exit 1; fi; touch " + mark
	})
	_ = os.Remove(mark)
	x := u.agent(map[string]*string{"src/a.sh": strp(lockSource(20, "printf '%%s\\n' %d"))})
	if res := u.run(x, lockUnitSeed); res.Result != lockFail || !strings.Contains(res.Reason, "unreliable") {
		t.Errorf("a flaky run: %+v", res)
	}
}

// TestLockSeedMessage (r1 H5, r2 H3): the seed binds the tree and the frozen digests; the sample
// binds what a code edit cannot change.
func TestLockSeedMessage(t *testing.T) {
	u := newLockUnit(t, nil, nil)
	x := u.agent(map[string]*string{"src/a.sh": strp(lockSource(20, "printf '%%s\\n' %d"))})
	y := u.agent(map[string]*string{"src/a.sh": strp(lockSource(20, "printf '%%s\\n'  %d"))})
	jx, jy := lockRulesGit(u.ctx, u.root, x, ""), lockRulesGit(u.ctx, u.root, y, "")
	if jx.Why != "" || jy.Why != "" || jx.Tree == jy.Tree {
		t.Fatalf("trees: %q %q (%s, %s)", jx.Tree, jy.Tree, jx.Why, jy.Why)
	}
	if bytes.Equal(lockSeedMessage(jx.Tree, jx.Locks), lockSeedMessage(jy.Tree, jy.Locks)) {
		t.Errorf("a whitespace edit does not change the seed message")
	}
	a := lockSampleMessage([]string{"ag-claude"}, []string{"FR-001#O-FR-001"}, []string{"export"}, 3)
	if !bytes.Equal(a, lockSampleMessage([]string{"ag-claude"}, []string{"FR-001#O-FR-001"}, []string{"export"}, 3)) {
		t.Errorf("the sample message is not a function of its inputs")
	}
	if bytes.Equal(a, lockSampleMessage([]string{"ag-claude"}, []string{"FR-001#O-FR-001", "FR-002#O-FR-002"}, []string{"export"}, 3)) {
		t.Errorf("the sample message ignores the obligation set")
	}
	if bytes.Equal(a, lockSampleMessage([]string{"ag-claude"}, []string{"FR-001#O-FR-001"}, []string{"export"}, 4)) {
		t.Errorf("the sample message does not change with each acceptance (code round M1)")
	}
}

// Code round M2: a frozen path laid over an export the agent shaped never writes through a symlink,
// whether the link is a parent component or the file itself. The outside directory stays untouched.
func TestLockSafeWriteSymlinks(t *testing.T) {
	base, outside := t.TempDir(), t.TempDir()
	victim := filepath.Join(outside, "victim")
	if err := os.WriteFile(victim, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(base, "tests")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, filepath.Join(base, "run.sh")); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"tests/victim", "run.sh"} {
		if err := lockSafeWrite(base, rel, []byte("frozen"), 0o644); err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
		info, err := os.Lstat(filepath.Join(base, rel))
		if err != nil || !info.Mode().IsRegular() {
			t.Errorf("%s is not a regular file inside the copy: %v %v", rel, info, err)
		}
	}
	if b, _ := os.ReadFile(victim); string(b) != "keep" {
		t.Errorf("lockSafeWrite wrote through a symlink: the outside file is now %q", b)
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 1 {
		t.Errorf("lockSafeWrite created files outside the copy: %v", entries)
	}
}

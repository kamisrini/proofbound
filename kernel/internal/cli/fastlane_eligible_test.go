package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// P9 §3 (CLI-INV-150): which changes may take the fast lane, on a git-only fixture whose ag-claude
// lane is open. Every case changes one thing from a change that is eligible up to the clarity step
// (which needs the record, proven end to end in fastlane_flow_test.go).

// eligFix is a lane fixture with a spec (an area), declared tests and an open ag-claude lane; P is
// where each case's change starts.
type eligFix struct {
	*laneFix
	p string
}

func newEligFix(t *testing.T) *eligFix {
	t.Helper()
	f := &eligFix{laneFix: newLaneFix(t, lanePolicy(2, 10))}
	uiWrite(t, f.root, testsConfigPath, flowTestsJSON+"\n")
	uiWrite(t, f.root, "specs/001-export/spec.md", "# Feature: Export\n\n- **FR-001**: The script MUST print each number.\n")
	uiWrite(t, f.root, "specs/001-export/"+areaFileName, "src/\ntests/\n")
	uiWrite(t, f.root, "specs/002-other/spec.md", "# Other\n\n- **FR-001**: Something.\n")
	uiWrite(t, f.root, "tests/run.sh", flowRunSh)
	uiWrite(t, f.root, "tests/c1.sh", "sh src/a.sh | grep -qx 1\n")
	uiWrite(t, f.root, "src/a.sh", "echo 1\n")
	uiWrite(t, f.root, "docs/old.md", "old\n")
	f.commit(lanePersonA, "", "spec, tests, area")
	f.opened()
	f.p = uiGit(t, f.root, "rev-parse", "HEAD")
	return f
}

// change starts from P on a fresh branch, lets edit change the tree, and commits as the agent.
func (f *eligFix) change(edit func(), claim, ident, signer string) string {
	f.t.Helper()
	f.n++
	uiGit(f.t, f.root, "checkout", "-q", "-B", fmt.Sprintf("case%d", f.n), f.p)
	edit()
	return f.commit(ident, signer, "a change\n\nIntent: sdd:"+claim)
}

// good is the eligible edit: one printed number and its check.
func (f *eligFix) good() {
	uiWrite(f.t, f.root, "src/a.sh", "echo 1\necho 2\n")
	uiWrite(f.t, f.root, "tests/c2.sh", "sh src/a.sh | grep -qx 2\n")
}

// eligible is the eligibility of x (P = B = x's parent, S = x) with its real sweep; tweak may change
// the sweep's outcome.
func (f *eligFix) eligible(x string, tweak func(*testsResult)) flEligibility {
	f.t.Helper()
	ctx := context.Background()
	u := flUnitOf(ctx, f.root, oneCommitUnit(ctx, f.root, x))
	tests, err := draftTestsUnit(ctx, f.root, u.Unit, nilWriter{})
	if err != nil {
		f.t.Fatal(err)
	}
	if tweak != nil {
		tweak(&tests)
	}
	return fastLaneEligible(ctx, flEnv{root: f.root, tests: tests}, u, flPoints{P: u.P, B: u.P, S: x}, x)
}

type nilWriter struct{}

func (nilWriter) Write(p []byte) (int, error) { return len(p), nil }

// reachedClarity is the neutral outcome: every condition before the clarity step held.
const reachedClarity = "no record to read the promises from"

// CLI-INV-150, §3.2: each condition fails alone and says why.
func TestEligibility(t *testing.T) {
	f := newEligFix(t)
	write := func(rel, body string) func() { return func() { f.good(); uiWrite(t, f.root, rel, body) } }
	cases := []struct {
		name          string
		edit          func()
		claim, ident  string
		signer        string
		tweak         func(*testsResult)
		want          string
		wantFactsGood bool
	}{
		{name: "eligible up to clarity (neutral control)", edit: f.good, want: reachedClarity, wantFactsGood: true},
		{name: "another agent's lane, not earned", edit: f.good, ident: laneCodex, signer: "ag-codex", want: "ag-codex's lane is not yet earned"},
		{name: "a person's commit", edit: f.good, ident: lanePersonA, signer: "", want: "not signed by a declared agent key"},
		{name: "an uncaught part", edit: write("src/a.sh", "echo untested\necho 1\necho 2\n"), want: "a part is"},
		{name: "the tests fail", edit: write("tests/c9.sh", "exit 1\n"), want: "the tests do not pass"},
		{name: "the whole change not caught", edit: f.good, tweak: func(r *testsResult) { r.Whole = "not caught" }, want: "did not catch the whole change"},
		{name: "a sweep of other parts", edit: f.good, tweak: func(r *testsResult) { r.Hunks[0].Lines = "9-9" }, want: "do not match the unit's"},
		{name: "a sweep of other tests", edit: f.good, tweak: func(r *testsResult) { r.Run = "true" }, want: "did not run the declared tests"},
		{name: "no code part", edit: func() { uiWrite(t, f.root, "tests/c9.sh", "sh src/a.sh | grep -qx 1\n") }, want: "no code part"},
		{name: "a line outside the area", edit: func() {
			f.good()
			uiWrite(t, f.root, "lib/b.sh", "echo 9\n")
			uiWrite(t, f.root, "tests/c9.sh", "sh lib/b.sh | grep -qx 9\n")
		}, want: "outside its area"},
		{name: "no area declared", edit: f.good, claim: "002-other", want: "declares no area"},
		{name: "a binary file", edit: write("tests/fixture.bin", "a\x00b\x00c"), want: "binary file"},
		{name: "a mode change", edit: func() {
			f.good()
			if err := os.Chmod(filepath.Join(f.root, "tests", "c1.sh"), 0o755); err != nil {
				t.Fatal(err)
			}
		}, want: "changes the mode"},
		{name: "a symlink", edit: func() {
			f.good()
			if err := os.Symlink("c1.sh", filepath.Join(f.root, "tests", "link.sh")); err != nil {
				t.Fatal(err)
			}
		}, want: "symlink"},
		{name: "a deletion", edit: func() {
			f.good()
			if err := os.Remove(filepath.Join(f.root, "docs", "old.md")); err != nil {
				t.Fatal(err)
			}
		}, want: "deletes docs/old.md"},
		{name: "a removed test line", edit: write("tests/c1.sh", "sh src/a.sh | grep -q 1\n"), want: "removes 1 line(s) from tests/c1.sh"},
		{name: "the 201st line", edit: func() {
			var b strings.Builder
			b.WriteString("echo 1\n")
			for i := 0; i < 200; i++ {
				b.WriteString("echo 2\n")
			}
			uiWrite(t, f.root, "src/a.sh", b.String())
			uiWrite(t, f.root, "tests/c2.sh", "sh src/a.sh | grep -qx 2\n")
		}, want: "changes 201 lines, over max_changed_lines 200"},
		{name: "200 lines (neutral control)", edit: func() {
			var b strings.Builder
			b.WriteString("echo 1\n")
			for i := 0; i < 199; i++ {
				b.WriteString("echo 2\n")
			}
			uiWrite(t, f.root, "src/a.sh", b.String())
			uiWrite(t, f.root, "tests/c2.sh", "sh src/a.sh | grep -qx 2\n")
		}, want: reachedClarity},
	}
	for _, c := range cases {
		claim, ident, signer := c.claim, c.ident, c.signer
		if claim == "" {
			claim = "001-export"
		}
		if ident == "" {
			ident, signer = laneClaude, "ag-claude"
		}
		x := f.change(c.edit, claim, ident, signer)
		e := f.eligible(x, c.tweak)
		if !strings.Contains(e.Reason, c.want) {
			t.Errorf("%s: %q, want %q", c.name, e.Reason, c.want)
		}
		if c.wantFactsGood && len(e.Facts) < 4 {
			t.Errorf("%s: facts %q", c.name, e.Facts)
		}
	}
}

// H1: every trust input, changed at B, at S, or last set by an agent, gives its reason; the area set
// by an agent is refused.
func TestEligibilityTrustInputs(t *testing.T) {
	ctx := context.Background()
	f := newEligFix(t)
	inputs := []string{".proofbound/tests.json", ".proofbound/fast-lane.json", pbKeysPath("carol"), ".github/workflows/proofbound-fast-lane.yml", "gates/g.yaml", ".claude/settings.json", "CLAUDE.md", "specs/001-export/" + areaFileName}
	body := func(rel string) string {
		raw, err := os.ReadFile(filepath.Join(f.root, filepath.FromSlash(rel)))
		if err != nil {
			return "new\n"
		}
		switch {
		case strings.HasSuffix(rel, ".json") && strings.Contains(rel, "tests"):
			return strings.Replace(string(raw), `"timeout_seconds":30`, `"timeout_seconds":31`, 1)
		case strings.HasSuffix(rel, "fast-lane.json"):
			return strings.Replace(string(raw), `"sample_percent":10`, `"sample_percent":11`, 1)
		case strings.HasSuffix(rel, ".pub"):
			return pubLineOf(f.laneFix, "alice")
		case strings.HasSuffix(rel, areaFileName):
			return string(raw) + "docs/\n"
		}
		return string(raw) + "more\n"
	}
	unit := func(x string) flUnit { return flUnitOf(ctx, f.root, oneCommitUnit(ctx, f.root, x)) }
	for _, rel := range inputs {
		x := f.change(f.good, "001-export", laneClaude, "ag-claude")
		if why := trustReason(ctx, f.root, unit(x), flPoints{P: f.p, B: f.p, S: x}); why != "" {
			t.Fatalf("calibration (%s): the good change: %s", rel, why)
		}
		// Changed at B: a person's commit on main after P.
		uiGit(t, f.root, "checkout", "-q", "-B", "main-b", f.p)
		uiWrite(t, f.root, rel, body(rel))
		b := f.commit(lanePersonA, "", "a person changes "+rel)
		if why := trustReason(ctx, f.root, unit(x), flPoints{P: f.p, B: b, S: x}); !strings.Contains(why, "trust input "+rel+" differs between P") || !strings.Contains(why, "and B") {
			t.Errorf("%s at B: %q", rel, why)
		}
		// Changed at S: a commit after the unit, before the seal.
		uiGit(t, f.root, "checkout", "-q", "-B", "after", x)
		uiWrite(t, f.root, rel, body(rel))
		s := f.commit(lanePersonA, "", "a person changes "+rel+" after the change")
		if why := trustReason(ctx, f.root, unit(x), flPoints{P: f.p, B: f.p, S: s}); !strings.Contains(why, "trust input "+rel+" differs between P") || !strings.Contains(why, "and S") {
			t.Errorf("%s at S: %q", rel, why)
		}
		// By an agent's version: the input's last change before P was an agent's.
		uiGit(t, f.root, "checkout", "-q", "-B", "agentset", f.p)
		uiWrite(t, f.root, rel, body(rel))
		ap := f.commit(laneClaude, "", "an agent changes "+rel)
		uiGit(t, f.root, "checkout", "-q", "-B", "agentcase", ap)
		f.good()
		y := f.commit(laneClaude, "ag-claude", "a change\n\nIntent: sdd:001-export")
		why := trustReason(ctx, f.root, unit(y), flPoints{P: ap, B: ap, S: y})
		want := "trust input " + rel + " at S is not a person's version"
		if strings.HasSuffix(rel, areaFileName) {
			want = "its area " + rel + " was last changed by " + ap[:12]
		}
		if !strings.Contains(why, want) {
			t.Errorf("%s by an agent: %q", rel, why)
		}
		// The change itself touching the input.
		z := f.change(func() { f.good(); uiWrite(t, f.root, rel, body(rel)) }, "001-export", laneClaude, "ag-claude")
		if why := trustReason(ctx, f.root, unit(z), flPoints{P: f.p, B: f.p, S: z}); !strings.Contains(why, rel) {
			t.Errorf("%s in the change: %q", rel, why)
		}
	}
	// A readiness gate a review adds is not a trust input (the seal adds one), but changing one is.
	x := f.change(f.good, "001-export", laneClaude, "ag-claude")
	uiGit(t, f.root, "checkout", "-q", "-B", "sealed", x)
	gate := "gates/ready-" + x[:12] + ".yaml"
	uiWrite(t, f.root, gate, "{}\n")
	s := f.commit(lanePersonA, "", "the seal's gate")
	if why := trustReason(ctx, f.root, unit(x), flPoints{P: f.p, B: f.p, S: s}); why != "" {
		t.Errorf("an added readiness gate (neutral control): %q", why)
	}
	uiWrite(t, f.root, gate, "{\"changed\":1}\n")
	s2 := f.commit(lanePersonA, "", "a changed readiness gate")
	if why := trustReason(ctx, f.root, unit(x), flPoints{P: f.p, B: f.p, S: s2}); !strings.Contains(why, gate) {
		t.Errorf("a changed readiness gate: %q", why)
	}
}

func pbKeysPath(name string) string { return ".proofbound/keys/" + name + ".pub" }

func pubLineOf(f *laneFix, name string) string {
	raw, err := os.ReadFile(filepath.Join(f.root, filepath.FromSlash(pbKeysPath(name))))
	if err != nil {
		f.t.Fatal(err)
	}
	return string(raw)
}

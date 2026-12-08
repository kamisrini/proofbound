package cli

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// P10 end to end (docs/plans/p10-precedent-ledger-spec.md): on P9's flow fixture, alice (a person)
// makes a change that logs outside its area with a line no test catches; bob accepts both; bob sets
// two standing precedents from it; then the agent's change that logs the same way is admitted to the
// fast lane with both named.

const (
	precLogSpec  = "# Feature: Log\n\n- **FR-001**: The script MUST print log-ok.\n"
	precPrefix   = `echo "debug:`
	precAreaID   = "area-log"
	precUntested = "untested-log"
)

type precFix struct {
	*flowFix
	from string // alice's change bob decided
}

// acceptAll accepts every out-of-area hunk and every part the tests did not catch, with reason.
func acceptAll(reason string) func(map[string]any) {
	return func(d map[string]any) {
		if oa, ok := d["out_of_area"].([]any); ok {
			for _, h := range oa {
				m := h.(map[string]any)
				m["decision"], m["reason"] = "accept", reason
			}
		}
		if ts, ok := d["tests"].(map[string]any); ok {
			if hs, ok := ts["hunks"].([]any); ok {
				for _, h := range hs {
					if m := h.(map[string]any); m["result"] != testsCaught {
						m["decision"], m["reason"] = "accept", reason
					}
				}
			}
		}
	}
}

// rejectArea rejects every out-of-area hunk (and accepts the untested parts).
func rejectArea(d map[string]any) {
	acceptAll("fine")(d)
	if oa, ok := d["out_of_area"].([]any); ok {
		for _, h := range oa {
			m := h.(map[string]any)
			m["decision"], m["reason"] = "reject", "no logging here"
		}
	}
}

// precSetup is the decided change on main: a log spec and helper, then alice's change logging in
// lib/log.sh (outside 002-log's area, caught by no test), reviewed by bob accepting both.
func precSetup(t *testing.T, f *flowFix) string {
	t.Helper()
	return precSetupBy(t, f, "bob")
}

// precSetupBy is precSetup with reviewer reviewing alice's change.
func precSetupBy(t *testing.T, f *flowFix, reviewer string) string {
	t.Helper()
	uiWrite(t, f.root, "specs/002-log/spec.md", precLogSpec)
	uiWrite(t, f.root, "specs/002-log/tasks.md", "- [ ] T001 log\n")
	uiWrite(t, f.root, "specs/002-log/"+areaFileName, "src/\ntests/\n")
	uiWrite(t, f.root, "lib/log.sh", "# log helpers\necho \"debug: start\"\n")
	f.commit(lanePersonA, "", "a log spec and helper")
	body, _ := os.ReadFile(filepath.Join(f.root, "src", "a.sh"))
	uiWrite(t, f.root, "src/a.sh", string(body)+"echo log-ok\n")
	uiWrite(t, f.root, "tests/clog.sh", "sh src/a.sh | grep -qx log-ok\n")
	appendFile(t, f.root, "lib/log.sh", precPrefix+" decided\"\n")
	from := f.commit(lanePersonA, "", "log the run\n\nIntent: sdd:002-log")
	f.reviewWith(from, reviewer, "SATISFIED", acceptAll("debug logging only, no behaviour"))
	return from
}

func appendFile(t *testing.T, root, rel, text string) {
	t.Helper()
	body, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	uiWrite(t, root, rel, string(body)+text)
}

// expiresIn is HEAD's date plus days.
func (f *flowFix) expiresIn(days int) string {
	d, _ := time.Parse("2006-01-02", commitDay(context.Background(), f.root, "HEAD"))
	return d.AddDate(0, 0, days).Format("2006-01-02")
}

// set runs `precedent set` as signer and returns its error and output.
func (f *flowFix) set(signer string, a precedentSetArgs) (string, error) {
	f.t.Helper()
	f.t.Setenv("PROOFBOUND_KEY", f.keyFile[signer])
	f.sync() // the record names the owners of the specs --from claims (as runPrecedentSet syncs)
	var out bytes.Buffer
	err := precedentSet(context.Background(), f.root, f.ledger, a, &out)
	return out.String(), err
}

func areaArgs(from string, expires string) precedentSetArgs {
	return precedentSetArgs{id: precAreaID, kind: precedentArea, from: from, paths: []string{"lib/log.sh"}, reason: "debug logging in lib/log.sh is settled", expires: expires}
}

func untestedArgs(from string, expires string) precedentSetArgs {
	return precedentSetArgs{id: precUntested, kind: precedentUntested, from: from, paths: []string{"lib/log.sh"}, prefixes: []string{precPrefix}, reason: "debug lines need no test", expires: expires}
}

// setBoth sets both precedents as bob and commits them.
func (f *flowFix) setBoth(from string) string {
	f.t.Helper()
	for _, a := range []precedentSetArgs{areaArgs(from, f.expiresIn(30)), untestedArgs(from, f.expiresIn(30))} {
		if out, err := f.set("bob", a); err != nil {
			f.t.Fatalf("precedent set %s: %v\n%s", a.id, err, out)
		}
	}
	return f.commit(lanePersonB, "", "bob sets two standing precedents")
}

// newPrecFix is the flow fixture with alice's decided change and (when set) both precedents on main
// before m0, and x the agent's change: a new caught line plus a debug line in lib/log.sh.
func newPrecFix(t *testing.T, pct int, set bool) *precFix {
	t.Helper()
	return newPrecFixWith(t, pct, set, nil)
}

// newPrecFixWith is newPrecFix with extra run on main after the precedents, before m0.
func newPrecFixWith(t *testing.T, pct int, set bool, extra func(f *flowFix, from string)) *precFix {
	t.Helper()
	p := &precFix{}
	f := newFlowFixWith(t, pct, func(f *flowFix) {
		p.from = precSetup(t, f)
		if set {
			f.setBoth(p.from)
		}
		if extra != nil {
			extra(f, p.from)
		}
	})
	p.flowFix = f
	uiGit(t, f.root, "reset", "-q", "--hard", "HEAD~1")
	f.lines--
	f.x = p.logChange(precPrefix + " agent\"")
	return p
}

// logChange is one agent change: a caught printed number, plus line appended to lib/log.sh.
func (p *precFix) logChange(line string) string {
	f := p.flowFix
	f.t.Helper()
	f.lines++
	n := f.lines
	appendFile(f.t, f.root, "src/a.sh", fmt.Sprintf("echo %d\n", n))
	uiWrite(f.t, f.root, fmt.Sprintf("tests/c%d.sh", n), fmt.Sprintf("sh src/a.sh | grep -qx %d\n", n))
	if line != "" {
		appendFile(f.t, f.root, "lib/log.sh", line+"\n")
	}
	return f.commit(laneClaude, "ag-claude", fmt.Sprintf("print %d\n\nIntent: sdd:001-export", n))
}

// eligible runs P9 eligibility on x at B=m0, S=x (the verify step's points), with the real sweep.
func (f *flowFix) eligible(x string) flEligibility {
	f.t.Helper()
	ctx := context.Background()
	f.sync()
	u := f.unit(x)
	env := f.env()
	tests, err := draftTestsUnit(ctx, f.root, u.Unit, io.Discard)
	if err != nil {
		f.t.Fatal(err)
	}
	env.tests = tests
	return fastLaneEligible(ctx, env, u, flPoints{P: u.P, B: f.m0, S: x}, x)
}

func wantEligible(t *testing.T, e flEligibility, label string) {
	t.Helper()
	if e.Reason != "" {
		t.Errorf("%s: want eligible, got: %s", label, e.Reason)
	}
}

func wantIneligible(t *testing.T, e flEligibility, why, label string) {
	t.Helper()
	if e.Reason == "" || !strings.Contains(e.Reason, why) {
		t.Errorf("%s: want ineligible with %q, got %q", label, why, e.Reason)
	}
}

func usedIDs(e flEligibility) string {
	var ids []string
	for _, u := range e.Precedents {
		ids = append(ids, u.ID)
	}
	return strings.Join(ids, ",")
}

// TestFastLaneAreaStandIn (CLI-INV-163): a matching out-of-area hunk is eligible; not matching,
// expired or disputed is not.
func TestFastLaneAreaStandIn(t *testing.T) {
	p := newPrecFix(t, 0, true)
	e := p.eligible(p.x)
	wantEligible(t, e, "matching")
	if got := usedIDs(e); got != precAreaID+","+precUntested {
		t.Errorf("used precedents %q", got)
	}
	if !strings.Contains(strings.Join(e.Facts, "\n"), "standing precedent "+precAreaID+"@") || !strings.Contains(strings.Join(e.Facts, "\n"), "applies to every change") {
		t.Errorf("the facts do not name the precedent and its reach: %q", e.Facts)
	}
	t.Run("not matching", func(t *testing.T) {
		c := p.own(t)
		uiGit(t, c.root, "reset", "-q", "--hard", "HEAD~1")
		uiWrite(t, c.root, "lib/other.sh", precPrefix+" other\"\n")
		uiWrite(t, c.root, "tests/cother.sh", "grep -q other lib/other.sh\n")
		pc := &precFix{flowFix: c.flowFix, from: p.from}
		y := pc.logChange("")
		wantIneligible(t, c.eligible(y), "lib/other.sh", "another file")
	})
	t.Run("expired", func(t *testing.T) {
		c := p.own(t)
		uiGit(t, c.root, "reset", "-q", "--hard", "HEAD~1")
		appendFile(t, c.root, "src/a.sh", "echo 4\n")
		uiWrite(t, c.root, "tests/c4.sh", "sh src/a.sh | grep -qx 4\n")
		appendFile(t, c.root, "lib/log.sh", precPrefix+" late\"\n")
		y := c.commitAt(40, laneClaude, "ag-claude", "print 4\n\nIntent: sdd:001-export")
		wantIneligible(t, c.eligible(y), "expired", "expired")
	})
	d := newPrecFixWith(t, 0, true, func(f *flowFix, from string) {
		rj := f.logCommit("carol <carol@example.com>", precPrefix+" carol\"", "001-export")
		f.reviewWith(rj, "bob", "SATISFIED", rejectArea)
	})
	// The area precedent is disputed (a same-kind reject of a matching hunk); the untested one on the
	// same path is not live either, since set's never-rejected-path check runs again at use (code
	// round M3), and the tests are judged first.
	wantIneligible(t, d.eligible(d.x), "a person's reject of a path is permanent", "rejected path")
	if why := d.live(d.x, precAreaID); !strings.Contains(why, "it is disputed: bob rejected lib/log.sh") {
		t.Errorf("disputed: %q", why)
	}
}

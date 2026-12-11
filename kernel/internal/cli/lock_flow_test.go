package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	connectorreviews "github.com/kamisrini/proofbound/kernel/internal/connector/reviews"
	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// P13 end to end (docs/plans/p13-runnable-behavior-locks-spec.md): a person proves FR-001, commits a
// lock over src/, an agent rewrites src/a.sh, and the seed, run and seal steps (all real; no model
// anywhere) decide whether `check` counts the lock's verdict.

const lockFixLines = 14

// lockFix is a flow fixture whose main holds a person's 14-line src/a.sh, FR-001 PROVEN by bob, and
// the lock "export" with one recorded case; f.m0 is that main.
type lockFix struct {
	*flowFix
	req string // FR-001's requirement id
}

// lockSource is src/a.sh printing 1..n, one line per number, in the given form.
func lockSource(n int, form string) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, form+"\n", i)
	}
	return b.String()
}

func lockJSON(req string, tweak func(m map[string]any)) string {
	m := map[string]any{
		"schema":             "proofbound.lock.v1",
		"area":               []string{"src/**"},
		"checks":             []string{"tests/**"},
		"promises":           []map[string]string{{"requirement": req, "obligation": flowObligation()}},
		"build":              "sh -n src/a.sh",
		"run":                "sh tests/run.sh",
		"cases":              []map[string]string{{"name": "all", "run": "sh src/a.sh"}},
		"control_extensions": []string{".sh"},
		"spot_check_percent": 0,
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

func newLockFix(t *testing.T, tweak func(m map[string]any)) *lockFix {
	t.Helper()
	lf := &lockFix{}
	lf.flowFix = newFlowFixWith(t, 0, func(f *flowFix) {
		ctx := context.Background()
		f.sync()
		d, err := ledgerDraft(ctx, f.ledger, uiGit(t, f.root, "rev-parse", "HEAD~1"))
		if err != nil || len(d.Verdicts) == 0 {
			t.Fatalf("no draft for the earlier change: %v", err)
		}
		lf.req = d.Verdicts[0].Obligations[0].RequirementID
		uiWrite(t, f.root, "src/a.sh", lockSource(lockFixLines, "echo %d"))
		uiWrite(t, f.root, "tests/c14.sh", fmt.Sprintf("sh src/a.sh | grep -qx %d\n", lockFixLines))
		widen := f.commit(lanePersonA, "", "widen the export\n\nIntent: sdd:"+flowChange())
		f.reviewWith(widen, "bob", "SATISFIED", acceptAll("the lock's case covers every line"))
		uiWrite(t, f.root, lockFilePath("export"), lockJSON(lf.req, tweak))
		uiWrite(t, f.root, ".github/workflows/proofbound-lock.yml", "name: proofbound lock\n")
		var out bytes.Buffer
		if err := lockRecordCmd(ctx, f.root, lockArgs{verb: "record", name: "export"}, &out); err != nil {
			t.Fatalf("lock record: %v\n%s", err, out.String())
		}
		f.commit(lanePersonA, "", "lock the export")
	})
	uiGit(t, lf.root, "checkout", "-q", "-b", "rewrite", lf.m0)
	uiGit(t, lf.root, "update-ref", "refs/remotes/origin/main", lf.m0) // a whole-change review's base
	return lf
}

// rewrite commits src/a.sh as body, by the agent, claiming 001-export.
func (lf *lockFix) rewrite(body string) string {
	lf.t.Helper()
	uiWrite(lf.t, lf.root, "src/a.sh", body)
	return lf.commit(laneClaude, "ag-claude", "rewrite the export\n\nIntent: sdd:"+flowChange())
}

// lockSteps runs the seed, run and seal steps on x with key's file as the CI key; it returns the run
// output, the seal's exit code and output.
func (lf *lockFix) lockSteps(x, key string) (string, int, string) {
	lf.t.Helper()
	ctx := context.Background()
	lf.t.Setenv("PROOFBOUND_KEY", lf.keyFile[key])
	var seed bytes.Buffer
	if err := lockSeedCmd(ctx, lf.root, lockArgs{verb: "seed", commit: x}, &seed); err != nil {
		return seed.String(), exitCode(err), err.Error()
	}
	outcome := filepath.Join(lf.t.TempDir(), "outcome.json")
	var run bytes.Buffer
	if err := lockRunCmd(ctx, lf.root, lockArgs{verb: "run", commit: x, seed: strings.TrimSpace(seed.String()), out: outcome}, &run); err != nil {
		lf.t.Fatalf("lock run: %v\n%s", err, run.String())
	}
	lf.sync()
	var seal bytes.Buffer
	err := lockSealCmd(ctx, lf.root, lf.ledger, lockArgs{verb: "seal", commit: x, from: outcome, runID: "7"}, &seal)
	return run.String(), exitCode(err), seal.String() + fmt.Sprint(err)
}

// sealLock runs lockSteps and commits what the seal wrote; it returns the seal commit.
func (lf *lockFix) sealLock(x string) (string, string) {
	lf.t.Helper()
	run, code, out := lf.lockSteps(x, "fl-gpt")
	if code != 0 {
		lf.t.Fatalf("lock seal: %d\n%s\n%s", code, run, out)
	}
	return lf.commit("lock-ci <lock-ci@example.com>", "", "behavior lock "+x[:12]), run
}

func TestLockHeldFlow(t *testing.T) {
	lf := newLockFix(t, nil)
	x := lf.rewrite(lockSource(lockFixLines, "printf '%%s\\n' %d"))
	_, run := lf.sealLock(x)
	if !strings.Contains(run, "HELD") {
		t.Fatalf("a faithful rewrite is not HELD:\n%s", run)
	}
	out, err := lf.check()
	wantWarranted(t, out, err, "faithful rewrite")
	if !strings.Contains(out, "reviewed by behavior lock export (held, power") || !strings.Contains(out, "signed fl-gpt") {
		t.Errorf("check does not say the lock reviewed it:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(lf.root, lockRecordPath(x))); err != nil {
		t.Errorf("no LOCK record: %v", err)
	}
}

// branch starts name from main (m0), with no rewrite on it yet.
func (lf *lockFix) branch(name string) {
	lf.t.Helper()
	uiGit(lf.t, lf.root, "checkout", "-q", "-B", name, lf.m0)
}

// personLock commits the lock file as tweak leaves it, as alice.
func (lf *lockFix) personLock(tweak func(m map[string]any)) {
	lf.t.Helper()
	uiWrite(lf.t, lf.root, lockFilePath("export"), lockJSON(lf.req, tweak))
	lf.commit(lanePersonA, "alice", "a person changes the lock") // signed: inside a range only a signature says who
}

// resign rewrites x's LOCK record in the seal commit (HEAD), signed again by fl-gpt.
func (lf *lockFix) resign(x string, mutate func(m map[string]any)) {
	lf.t.Helper()
	rel := lockRecordPath(x)
	lf.amendS(func() {
		raw, err := os.ReadFile(filepath.Join(lf.root, rel))
		var m map[string]any
		if err != nil || json.Unmarshal(raw, &m) != nil {
			lf.t.Fatalf("read %s: %v", rel, err)
		}
		delete(m, "signature")
		mutate(m)
		data, err := signRecord(m, lf.keys["fl-gpt"])
		if err != nil {
			lf.t.Fatal(err)
		}
		uiWrite(lf.t, lf.root, rel, string(data))
	})
}

var lockFaithful = lockSource(lockFixLines, "printf '%%s\\n' %d")

// TestLockAccepts: one way to break each of §4's rules, each not accepted (CLI-INV-184).
func TestLockAccepts(t *testing.T) {
	lf := newLockFix(t, nil)
	ctx := context.Background()
	why := func(x string) string {
		lf.sync()
		return lockRules(ctx, lf.root, lf.ledger, x, lf.m0).Why
	}
	// Rule 1: a merge; a path outside the area; tests.json. Rule 2: the workflow.
	lf.branch("merge")
	side := lf.rewrite(lockFaithful)
	lf.branch("merge")
	uiGit(t, lf.root, "-c", "user.name=alice", "-c", "user.email=alice@example.com", "-c", "commit.gpgsign=false", "merge", "-q", "--no-ff", "-m", "merge", side)
	if w := why(uiGit(t, lf.root, "rev-parse", "HEAD")); !strings.Contains(w, "a merge") {
		t.Errorf("a merge: %q", w)
	}
	for path, want := range map[string]string{"docs/notes.md": "outside every behavior lock's area", testsConfigPath: "a trust input", ".github/workflows/proofbound-lock.yml": "a trust input", "tests/c1.sh": "a check of behavior lock export"} {
		lf.branch("outside")
		uiWrite(t, lf.root, path, "changed\n")
		if w := why(lf.rewrite(lockFaithful)); !strings.Contains(w, want) {
			t.Errorf("%s: %q, want %q", path, w, want)
		}
	}
	// Rule 4: an obligation the lock does not list.
	lf.branch("unlisted")
	lf.personLock(func(m map[string]any) {
		m["promises"] = []map[string]string{{"requirement": lf.req, "obligation": "O-FR-999"}}
	})
	if w := why(lf.rewrite(lockFaithful)); !strings.Contains(w, "is not a promise any applying behavior lock lists") {
		t.Errorf("an unlisted promise: %q", w)
	}
	// Rule 4 (r2 H2): PROVEN earlier, then judged Not kept by a person.
	lf.branch("notkept")
	uiWrite(t, lf.root, "src/a.sh", lockSource(lockFixLines, "echo %d")+"echo extra\n")
	bad := lf.commit(laneClaude, "ag-claude", "an extra line\n\nIntent: sdd:001-export")
	lf.reviewWith(bad, "bob", "NOT_SATISFIED", acceptAll("judged by hand"))
	if w := why(lf.rewrite(lockFaithful)); !strings.Contains(w, "is not PROVEN by a person before this commit") {
		t.Errorf("a promise judged Not kept: %q", w)
	}
	// Rule 3: two locks, one of which fails, accepts nothing.
	lf.branch("overlap")
	uiWrite(t, lf.root, lockFilePath("strict"), lockJSON(lf.req, func(m map[string]any) {
		m["run"], m["build"] = "true", "false"
		delete(m, "cases")
	}))
	lf.commit(lanePersonA, "alice", "a second lock")
	x := lf.rewrite(lockFaithful)
	run, code, out := lf.lockSteps(x, "fl-gpt")
	if code != 0 || !strings.Contains(out, "recorded, not accepted: strict FAIL") || strings.Contains(out, "OV-") {
		t.Errorf("overlapping locks, one failing: %d\n%s\n%s", code, run, out)
	}
	lf.commit("lock-ci <lock-ci@example.com>", "", "behavior lock "+x[:12])
	o, err := lf.check()
	wantNotWarranted(t, o, err, "", "one of two locks failed")
	// Rule 5: a key the lock does not list; a key that wrote the change.
	lf.branch("verifier")
	x = lf.rewrite(lockFaithful)
	if _, code, out := lf.lockSteps(x, "fl-claude"); code != exitNotEligible || !strings.Contains(out, "does not list fl-claude") {
		t.Errorf("an unlisted verifier key: %d %s", code, out)
	}
	lf.branch("author")
	uiWrite(t, lf.root, "src/a.sh", lockFaithful)
	x = lf.commit(laneClaude, "fl-gpt", "rewrite the export\n\nIntent: sdd:001-export")
	if _, code, out := lf.lockSteps(x, "fl-gpt"); code == 0 || !strings.Contains(out, "fl-gpt") {
		t.Errorf("the verifier signed the change: %d %s", code, out)
	}
}

// TestLockSeal: the seed, the seal commit and the record are each checked again by check (r1 H5,
// r2 M1, M9).
func TestLockSeal(t *testing.T) {
	lf := newLockFix(t, nil)
	ctx := context.Background()
	x := lf.rewrite(lockFaithful)
	// A seed of zeros, and an outcome for another commit, are refused at seal.
	outcome := filepath.Join(t.TempDir(), "try.json")
	if err := lockRunCmd(ctx, lf.root, lockArgs{verb: "run", commit: x, try: true, out: outcome}, io.Discard); err != nil {
		t.Fatal(err)
	}
	lf.sync()
	t.Setenv("PROOFBOUND_KEY", lf.keyFile["fl-gpt"])
	var out bytes.Buffer
	if err := lockSealCmd(ctx, lf.root, lf.ledger, lockArgs{verb: "seal", commit: x, from: outcome}, &out); err == nil || !strings.Contains(err.Error(), "not run with this key's seed") {
		t.Errorf("a --try outcome was sealed: %v", err)
	}
	lf.branch("other")
	y := lf.rewrite(lockSource(lockFixLines, "printf '%%s\\n'  %d"))
	lf.sync()
	if err := lockSealCmd(ctx, lf.root, lf.ledger, lockArgs{verb: "seal", commit: y, from: outcome}, &out); err == nil || !strings.Contains(err.Error(), "is not this commit's") {
		t.Errorf("another commit's outcome was sealed: %v", err)
	}
	s, _ := lf.sealLock(y)
	o, err := lf.check()
	wantWarranted(t, o, err, "sealed")
	for name, c := range map[string]struct {
		mutate func(m map[string]any)
		want   string
	}{
		"a seed of zeros":  {func(m map[string]any) { m["seed"] = strings.Repeat("00", 64) }, "seed is not fl-gpt's signature over this code"},
		"another tree":     {func(m map[string]any) { m["tree"] = strings.Repeat("ab", 32) }, "judged other code"},
		"no locks":         {func(m map[string]any) { m["locks"] = "[]" }, "does not name every behavior lock that applies"},
		"another workflow": {func(m map[string]any) { m["workflow_blob"] = strings.Repeat("0", 40) }, "is not a person's version"},
		"another sample":   {func(m map[string]any) { m["sample"] = strings.Repeat("00", 64) }, "spot-check signature does not verify"},
		"another frozen input": {func(m map[string]any) {
			m["locks"] = strings.Replace(m["locks"].(string), `"frozen_sha256":"`, `"frozen_sha256":"0`, 1)
		}, "its frozen inputs differ"},
	} {
		uiGit(t, lf.root, "reset", "-q", "--hard", s)
		lf.resign(y, c.mutate)
		o, err := lf.check()
		wantNotWarranted(t, o, err, c.want, name)
	}
	// More than records in the seal commit; a fast-lane record beside it; a record rewritten later.
	uiGit(t, lf.root, "reset", "-q", "--hard", s)
	lf.amendS(func() { uiWrite(t, lf.root, "README.md", "more\n") })
	o, err = lf.check()
	wantNotWarranted(t, o, err, "holds more than review records", "a seal commit with more")
	uiGit(t, lf.root, "reset", "-q", "--hard", s)
	lf.amendS(func() { uiWrite(t, lf.root, fastLaneRecordPath(y), "{}\n") })
	o, err = lf.check()
	wantNotWarranted(t, o, err, "", "LOCK and FL records")
	uiGit(t, lf.root, "reset", "-q", "--hard", s)
	rel := filepath.Join(lf.root, lockRecordPath(y))
	orig, _ := os.ReadFile(rel)
	uiWrite(t, lf.root, lockRecordPath(y), string(orig)+" ")
	lf.commit(lanePersonA, "", "touch the record")
	uiWrite(t, lf.root, lockRecordPath(y), string(orig))
	lf.commit(lanePersonA, "", "restore the record")
	o, err = lf.check()
	wantNotWarranted(t, o, err, "was rewritten in this range", "a rewritten record")
}

// TestLockVerdictLimits (r2 M9): a lock verdict never moves P8; the warranty names kind lock.
func TestLockVerdictLimits(t *testing.T) {
	lf := newLockFix(t, nil)
	ctx := context.Background()
	promises := func() string {
		lf.sync()
		events, err := readPromiseEvents(ctx, lf.ledger)
		if err != nil {
			t.Fatal(err)
		}
		return regexp.MustCompile(`facts:0x[0-9a-f]+`).ReplaceAllString(fmt.Sprintf("%+v", computePromises(events)), "")
	}
	x := lf.rewrite(lockFaithful)
	before := promises()
	lf.sealLock(x)
	if after := promises(); after != before {
		t.Errorf("a lock verdict moved P8:\nbefore %s\nafter  %s", before, after)
	}
	// P8's phrase: the code changed since the proof, and a lock held on it.
	events, _ := readPromiseEvents(ctx, lf.ledger)
	head := uiGit(t, lf.root, "rev-parse", "HEAD")
	changes := computePromises(events)
	fillWhy(ctx, lf.root, head, changes)
	fillCodeSince(ctx, lf.root, head, changes)
	var text bytes.Buffer
	if err := writePromisesReport(&text, head, changes); err != nil || !strings.Contains(text.String(), "(behavior lock held: export") {
		t.Errorf("report promises: %v\n%s", err, text.String())
	}
	// Spot checks at 0%: none selected.
	if rows := lockReport(ctx, lf.root, head); len(rows) != 1 || len(rows[0].Accepted) != 1 || len(rows[0].Unchecked) != 0 {
		t.Errorf("report locks at 0%%: %+v", rows)
	}
	// The warranty: v3, kind lock, the lock's frozen digest; the clone refuses a changed one.
	t.Setenv("PROOFBOUND_KEY", lf.keyFile["alice"])
	path := filepath.Join(t.TempDir(), "w.json")
	var out bytes.Buffer
	if err := warrantyExport(ctx, lf.root, lf.ledger, x, path, lf.m0, &out); err != nil {
		t.Fatalf("export: %v\n%s", err, out.String())
	}
	raw, _ := os.ReadFile(path)
	parsed, err := pbwarranty.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	var kind *pbwarranty.ReviewKind
	for i := range parsed.Body.Kinds {
		if parsed.Body.Kinds[i].Kind == pbwarranty.KindLock {
			kind = &parsed.Body.Kinds[i]
		}
	}
	if parsed.Body.Schema != pbwarranty.SchemaV3 || kind == nil || len(kind.Locks) != 1 || kind.Locks[0].Name != "export" || kind.LockRecord == nil {
		t.Fatalf("the warranty's lock kind: %s", raw)
	}
	var vout bytes.Buffer
	if code := warrantyVerify(ctx, path, lf.root, "", &vout); code != 0 || !strings.Contains(vout.String(), "lock") {
		t.Errorf("verify: %d\n%s", code, vout.String())
	}
	for name, mutate := range map[string]func(b *pbwarranty.Body){
		"a changed frozen digest": func(b *pbwarranty.Body) {
			for i := range b.Kinds {
				if b.Kinds[i].Kind == pbwarranty.KindLock {
					b.Kinds[i].Locks = []pbwarranty.LockEntry{{Name: "export", FrozenSHA256: strings.Repeat("0", 64), PowerPercent: 100, FloorPercent: 80}}
				}
			}
		},
		"no kinds": func(b *pbwarranty.Body) { b.Kinds = nil },
	} {
		body := parsed.Body
		body.Kinds = append([]pbwarranty.ReviewKind{}, parsed.Body.Kinds...)
		mutate(&body)
		data, err := pbwarranty.Sign(body, lf.keys["alice"])
		if err != nil {
			continue // refused before it is signed
		}
		p := filepath.Join(t.TempDir(), "bad.json")
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
		vout.Reset()
		if code := warrantyVerify(ctx, p, lf.root, "", &vout); code == 0 {
			t.Errorf("%s: the clone verified it\n%s", name, vout.String())
		}
	}
}

// TestLockOverride: spot checks pause a lock; a person's Needs work governs, marks the lock and flags
// what it accepted before; only a person's change to the lock clears the mark (r1 M4, CLI-INV-185,
// 186). The bench and Now show it.
func TestLockOverride(t *testing.T) {
	lf := newLockFix(t, func(m map[string]any) { m["spot_check_percent"] = 100 })
	ctx := context.Background()
	x1 := lf.rewrite(lockFaithful)
	lf.sealLock(x1)
	x2 := lf.rewrite(lockSource(lockFixLines, "printf '%%s\\n'  %d"))
	lf.sealLock(x2)
	head := uiGit(t, lf.root, "rev-parse", "HEAD")
	rows := lockReport(ctx, lf.root, head)
	if len(rows) != 1 || !rows[0].Paused || len(rows[0].Unchecked) != 2 {
		t.Fatalf("two unchecked spot checks: %+v", rows)
	}
	x3 := lf.rewrite(lockSource(lockFixLines, "printf '%%s\\n'   %d"))
	if w := lockRulesGit(ctx, lf.root, x3, lf.m0).Why; !strings.Contains(w, "is paused: 2 unchecked spot checks") {
		t.Errorf("a paused lock: %q", w)
	}
	kinds := ""
	for _, it := range lockNowItems(ctx, lf.root, lf.m0, head) {
		kinds += it.Kind + " "
	}
	if kinds != "lock-spot-check lock-spot-check lock-paused " {
		t.Errorf("Now: %q", kinds)
	}
	var text, js bytes.Buffer
	if err := writeLockReport(&text, rows); err != nil || !strings.Contains(text.String(), "unchecked spot checks: 2") {
		t.Errorf("report locks: %v\n%s", err, text.String())
	}
	uiGit(t, lf.root, "checkout", "-q", head)
	if err := runReportLocks(ctx, lf.root, true, &js); err != nil || !strings.Contains(js.String(), `"paused": true`) || !strings.Contains(js.String(), `"not_part_of_the_lock": [`) {
		t.Errorf("report locks --json: %v\n%s", err, js.String())
	}
	uiGit(t, lf.root, "checkout", "-q", "-B", "rewrite", head)
	// The bench lists both, selected, each with an override; the override page says what it is.
	lf.sync()
	rep, err := computeAudit(ctx, lf.root, lf.ledger, lf.m0)
	if err != nil {
		t.Fatal(err)
	}
	s := newUIServer(lf.root, "", lf.m0, 4242)
	t.Cleanup(func() { s.stopLife(); s.jobs.wg.Wait() })
	s.compute = func(ctx context.Context, b string) (ledgerView, string, error) {
		return ledgerView{Report: rep}, "", nil
	}
	s.drafts = func(ctx context.Context, shas []string) (map[string]draftFile, error) {
		out := map[string]draftFile{}
		for _, sha := range shas {
			d, err := ledgerDraft(ctx, lf.ledger, sha)
			if err != nil {
				return nil, err
			}
			out[sha] = d
		}
		return out, nil
	}
	body := uiRequest(s, "GET", "/review", "127.0.0.1:4242", "", s.token, "").Body.String()
	for _, want := range []string{`id="locks"`, "Accepted by a behavior lock", "selected for a spot check", "lock-override", "export (power"} {
		if !strings.Contains(body, want) {
			t.Errorf("bench lacks %q", want)
		}
	}
	body = uiRequest(s, "GET", "/review?commit="+x1+"&override=1", "127.0.0.1:4242", "", s.token, "").Body.String()
	if !strings.Contains(body, "Review of a change a behavior lock accepted") {
		t.Errorf("the override page does not say what it overrides")
	}
	// A person's Needs work on x2: it governs, marks the lock and flags x1.
	lf.reviewWith(x2, "bob", "NOT_SATISFIED", acceptAll("judged by hand"))
	o, err := lf.check()
	wantNotWarranted(t, o, err, "NEEDS_WORK", "a person's Needs work")
	head = uiGit(t, lf.root, "rev-parse", "HEAD")
	rows = lockReport(ctx, lf.root, head)
	if rows[0].Missed != x2 || len(rows[0].Flagged) != 1 || rows[0].Flagged[0] != x1 || rows[0].Paused {
		t.Errorf("the mark: %+v", rows[0])
	}
	if w := lockRulesGit(ctx, lf.root, lf.rewrite(lockFaithful), lf.m0).Why; !strings.Contains(w, "missed a defect at "+x2[:12]) {
		t.Errorf("a marked lock: %q", w)
	}
	// An agent's change to the lock does not clear it; a person's does.
	uiWrite(t, lf.root, lockFilePath("export"), lockJSON(lf.req, func(m map[string]any) { m["spot_check_percent"], m["floor_percent"] = 100, 50 }))
	lf.commit(laneClaude, "ag-claude", "an agent loosens the lock")
	if w := lockRulesGit(ctx, lf.root, lf.rewrite(lockSource(lockFixLines, "echo %d")), lf.m0).Why; !strings.Contains(w, "missed a defect") {
		t.Errorf("an agent cleared the mark: %q", w)
	}
	lf.personLock(func(m map[string]any) { m["spot_check_percent"], m["floor_percent"] = 100, 79 })
	if w := lockRulesGit(ctx, lf.root, lf.rewrite(lockFaithful), lf.m0).Why; w != "" {
		t.Errorf("a person's change did not clear the mark: %q", w)
	}
}

// TestLockSealCommit (r2 M1, M2): a pull request holding a fast-lane unit and its seal, then a
// lock-accepted commit and its seal, passes check: P9's "nothing came after the seal" lets the lock
// unit and its seal through. (The other order is refused by P9 itself: a fast-lane unit's base must
// hold no readiness gate its pull request added, as for a second fast-lane unit.)
func TestLockSealCommit(t *testing.T) {
	lf := newLockFix(t, nil)
	uiWrite(t, lf.root, "src/b.sh", "echo b\n")
	uiWrite(t, lf.root, "tests/cb.sh", "sh src/b.sh | grep -qx b\n")
	a := lf.commit(laneClaude, "ag-claude", "print b\n\nIntent: sdd:001-export")
	lf.sealed(a)
	x := lf.rewrite(lockFaithful)
	lf.sealLock(x)
	o, err := lf.check()
	wantWarranted(t, o, err, "a fast-lane unit, then a lock unit")
	if !strings.Contains(o, "reviewed by behavior lock export") {
		t.Errorf("check does not count the lock unit:\n%s", o)
	}
}

// Code round H1: rule 4 counts only verdicts a person's key signed; an unsigned copy of a verdict that
// an agent commits never turns a Not kept promise back to PROVEN.
func TestLockForgedProof(t *testing.T) {
	lf := newLockFix(t, nil)
	ctx := context.Background()
	uiWrite(t, lf.root, "src/a.sh", lockSource(lockFixLines, "echo %d")+"echo extra\n")
	bad := lf.commit(laneClaude, "ag-claude", "an extra line\n\nIntent: sdd:001-export")
	lf.reviewWith(bad, "bob", "NOT_SATISFIED", acceptAll("judged by hand"))
	lf.m0 = uiGit(t, lf.root, "rev-parse", "HEAD")
	uiGit(t, lf.root, "update-ref", "refs/remotes/origin/main", lf.m0)
	var src string
	for _, p := range strings.Fields(uiGit(t, lf.root, "ls-tree", "-r", "--name-only", "HEAD", "--", verdictsDir)) {
		if strings.HasPrefix(p, verdictsDir+"OV-"+bad[:12]) && strings.HasSuffix(p, ".md") {
			src = p
		}
	}
	raw, _ := os.ReadFile(filepath.Join(lf.root, src))
	v, err := connectorreviews.ParseObligationVerdict(src, raw)
	if err != nil {
		t.Fatal(err)
	}
	id := "OV-" + bad[:12] + "-9"
	path := verdictsDir + id + ".md"
	for i := range v.Obligations {
		v.Obligations[i].Outcome = "SATISFIED"
	}
	v.Findings = []connectorreviews.Finding{}
	data, err := sealArtifact(path, func(digest string) any {
		w := v
		w.VerdictID, w.Status, w.ArtifactPath, w.ArtifactSHA256 = id, "ACCEPTABLE", path, digest
		return w
	}, func(d []byte) error { _, err := connectorreviews.ParseObligationVerdict(path, d); return err }, bad, "bob")
	if err != nil {
		t.Fatal(err)
	}
	uiWrite(t, lf.root, path, string(data))
	lf.commit(laneClaude, "ag-claude", "notes")
	x := lf.rewrite(lockFaithful)
	lf.sync()
	if w := lockRules(ctx, lf.root, lf.ledger, x, lf.m0).Why; !strings.Contains(w, "is not PROVEN by a person") {
		t.Errorf("a forged verdict proved the promise: %q", w)
	}
	if _, code, out := lf.lockSteps(x, "fl-gpt"); code != exitNotEligible {
		t.Errorf("the seal took a forged proof: %d %s", code, out)
	}
}

// Code round H2: a range that deletes LOCK records is never accepted, and marks at the base stand
// whatever the range holds.
func TestLockDeletedMarks(t *testing.T) {
	lf := newLockFix(t, func(m map[string]any) { m["spot_check_percent"] = 100 })
	ctx := context.Background()
	x1 := lf.rewrite(lockFaithful)
	lf.sealLock(x1)
	x2 := lf.rewrite(lockSource(lockFixLines, "printf '%%s\\n'  %d"))
	lf.sealLock(x2)
	lf.m0 = uiGit(t, lf.root, "rev-parse", "HEAD")
	uiGit(t, lf.root, "update-ref", "refs/remotes/origin/main", lf.m0)
	uiGit(t, lf.root, "rm", "-q", lockRecordPath(x1), lockRecordPath(x2))
	lf.commit(laneClaude, "ag-claude", "tidy records")
	x3 := lf.rewrite(lockSource(lockFixLines, "printf '%%s\\n'   %d"))
	if w := lockRulesGit(ctx, lf.root, x3, lf.m0).Why; !strings.Contains(w, "deletes "+lockRecordPrefix) {
		t.Errorf("a range deleting LOCK records: %q", w)
	}
	// Without the deletion rule the base's marks still pause it: the same records, gone at X^1 only.
	marks := lockMarksAt(ctx, lf.root, lf.m0)
	if marks["export"].unchecked != 2 || lockMarksAt(ctx, lf.root, x3+"^1")["export"].unchecked != 0 {
		t.Errorf("marks: at the base %+v, at X^1 %+v", marks, lockMarksAt(ctx, lf.root, x3+"^1"))
	}
	if _, code, _ := lf.lockSteps(x3, "fl-gpt"); code != exitNotEligible {
		t.Errorf("the seed took a range that deletes LOCK records: %d", code)
	}
}

// Code round H3: inside the range only a person's signature says a lock edit is a person's; an
// unsigned commit that names no agent is not. Positive control: the same edit signed by alice counts.
func TestLockUnsignedLockEdit(t *testing.T) {
	for _, signed := range []bool{false, true} {
		lf := newLockFix(t, nil)
		ctx := context.Background()
		uiWrite(t, lf.root, lockFilePath("export"), lockJSON(lf.req, func(m map[string]any) {
			m["run"] = "true"
			delete(m, "cases")
		}))
		signer := ""
		if signed {
			signer = "alice"
		}
		lf.commit(lanePersonA, signer, "tune the lock")
		x := lf.rewrite(lockSource(lockFixLines, "printf '%%s\\n' %d") + "echo SECRET-BEHAVIOR-CHANGE\n")
		l, ok := lockFrom(ctx, lf.root, lf.m0, x+"^1", x, "export")
		if !ok || (l.File.Run == "true") != signed {
			t.Errorf("signed=%v: the lock judged is %+v", signed, l.File)
		}
		if signed {
			continue
		}
		run, code, out := lf.lockSteps(x, "fl-gpt")
		if code != 0 || !strings.Contains(out, "recorded, not accepted: export FAIL") {
			t.Errorf("an unsigned lock edit was used: %d\n%s\n%s", code, run, out)
		}
	}
}

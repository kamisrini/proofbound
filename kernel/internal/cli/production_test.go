package cli

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// P11 contract tests (docs/plans/p11-production-truth-spec.md §11), on git-only fixtures: real
// SSH-signed agent commits, signed verdicts, and records written by the real `record` commands as
// each signer. Every one runs without the integration tag, so `make check` runs it.

const prodDeployer = "release-bot <bot@example.com>"

// prodPolicyJSON is a valid policy for production, with auto_attribute as given.
func prodPolicyJSON(auto bool) string {
	return fmt.Sprintf(`{"schema":"proofbound.outcomes.v1","environments":["production"],"auto_attribute":%v,"deployers":["release-bot[bot]"]}`+"\n", auto)
}

type prodFix struct {
	*laneFix
	keyFile map[string]string
}

// newProdFix is a lane fixture (ag-claude earns after 2) plus an ops- key, a key file for every
// declared key, and the outcome policy committed by a person.
func newProdFix(t *testing.T, policy string) *prodFix {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	f := &prodFix{laneFix: newLaneFix(t, lanePolicy(2, 0)), keyFile: map[string]string{}}
	ops := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{99}, 32))
	f.keys["ops-deploy"] = ops
	uiWrite(t, f.root, pbwarranty.KeysDir+"/ops-deploy.pub", pbwarranty.PubLine(ops.Public().(ed25519.PublicKey)))
	dir := t.TempDir()
	for name, k := range f.keys {
		p := filepath.Join(dir, name+"-key")
		if err := os.WriteFile(p, []byte(hex.EncodeToString(k.Seed())+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		f.keyFile[name] = p
	}
	if policy != "" {
		uiWrite(t, f.root, prodPolicyPath, policy)
	}
	f.commit(lanePersonA, "", "production policy")
	return f
}

// change is an agent commit by Claude, signed by ag-claude, claiming change, editing app/<file>.
func (f *prodFix) change(change, file string) string {
	f.t.Helper()
	f.n++
	appendFile(f.t, f.root, "app/"+file, fmt.Sprintf("line %d\n", f.n))
	return f.commit(laneClaude, "ag-claude", fmt.Sprintf("work %d\n\nIntent: sdd:%s", f.n, change))
}

// record runs `record` as signer and commits the record as ident; it returns the record's name.
func (f *prodFix) record(signer, ident string, args ...string) (string, error) {
	f.t.Helper()
	a, ok := parseRecord(append([]string{"record"}, args...))
	if !ok {
		f.t.Fatalf("record %v does not parse", args)
	}
	f.t.Setenv("PROOFBOUND_KEY", f.keyFile[signer])
	var out bytes.Buffer
	if err := recordWrite(context.Background(), f.root, a, nil, &out); err != nil {
		return "", err
	}
	f.commit(ident, "", "record "+a.kind)
	line := strings.SplitN(out.String(), "\n", 2)[0]
	rel, _, _ := strings.Cut(strings.TrimPrefix(line, "wrote "), ":")
	return strings.TrimSuffix(strings.TrimPrefix(rel, prodDir), ".json"), nil
}

func (f *prodFix) mustRecord(signer, ident string, args ...string) string {
	f.t.Helper()
	name, err := f.record(signer, ident, args...)
	if err != nil {
		f.t.Fatalf("record %v as %s: %v", args, signer, err)
	}
	return name
}

func (f *prodFix) deployed(c string) string {
	return f.mustRecord("ops-deploy", prodDeployer, "outcome", "--kind", "deployed", "--env", "production", "--deployed", c, "--deployer", "release-bot[bot]")
}

func (f *prodFix) failed(c string, extra ...string) string {
	return f.mustRecord("ops-deploy", prodDeployer, append([]string{"outcome", "--kind", "deploy_failed", "--env", "production", "--deployed", c, "--deployer", "release-bot[bot]"}, extra...)...)
}

func (f *prodFix) prod() *prodReport {
	f.t.Helper()
	return computeProductionAt(context.Background(), f.root, uiGit(f.t, f.root, "rev-parse", "HEAD"), nil)
}

func (r *prodReport) outcome(t *testing.T, name string) *prodOutcome {
	t.Helper()
	for _, o := range r.Outcomes {
		if o.Name == name {
			return o
		}
	}
	t.Fatalf("no outcome %s; ignored: %+v", name, r.Ignored)
	return nil
}

func suspectStatus(o *prodOutcome, c string) string {
	for _, s := range o.Suspects {
		if s.Commit == c {
			return s.Status
		}
	}
	return "not a suspect"
}

// shipped is the common start: A deployed fine, then B (both ag-claude's, both kept by bob) fails.
func (f *prodFix) shipped() (a, b, oc string) {
	a = f.change("pay", "pay.go")
	f.keep(a)
	f.deployed(a)
	b = f.change("pay", "pay.go")
	f.keep(b)
	oc = f.failed(b)
	return a, b, oc
}

// TestProductionCore: the range is G..D, B is the open suspect, an independent person's attribution
// breaks it, and a withdrawal restores it (CLI-INV-171).
func TestProductionCore(t *testing.T) {
	f := newProdFix(t, prodPolicyJSON(false))
	a, b, oc := f.shipped()
	rep := f.prod()
	o := rep.outcome(t, oc)
	if !o.Bad || o.Base != a || len(o.Suspects) != 1 || suspectStatus(o, b) != "open" || len(rep.openSuspects(b)) != 1 {
		t.Fatalf("outcome: %+v", o)
	}
	if suspectStatus(o, a) != "not a suspect" {
		t.Fatalf("the deployed base is never a suspect: %+v", o.Suspects)
	}
	at := f.mustRecord("carol", lanePersonA, "attribution", oc, "--to", b, "--reason", "the deploy broke on B's migration")
	rep = f.prod()
	o = rep.outcome(t, oc)
	if len(rep.liveOn(b)) != 1 || suspectStatus(o, b) != "attributed" || len(rep.openSuspects(b)) != 0 {
		t.Fatalf("after the attribution: %+v %+v", rep.Attributions, o.Suspects)
	}
	f.mustRecord("alice", lanePersonA, "withdrawal", at, "--reason", "it was the database, not B")
	rep = f.prod()
	if len(rep.liveOn(b)) != 0 || suspectStatus(rep.outcome(t, oc), b) != "open" {
		t.Fatalf("after the withdrawal: %+v", rep.Attributions)
	}
	// Re-attributing after a withdrawal is a new record (r1 M9): the nonce makes it distinct.
	f.mustRecord("carol", lanePersonA, "attribution", oc, "--to", b, "--reason", "the deploy broke on B's migration")
	if rep = f.prod(); len(rep.liveOn(b)) != 1 {
		t.Fatalf("a re-attribution after a withdrawal is live: %+v ignored %+v", rep.Attributions, rep.Ignored)
	}
}

// TestSignerRules: nobody judges their own work (Law 9): the reviewer of B may attribute but never
// dismiss or withdraw; agents, verifiers and ops- keys never judge (CLI-INV-170).
func TestSignerRules(t *testing.T) {
	f := newProdFix(t, prodPolicyJSON(false))
	_, b, oc := f.shipped()
	for _, tc := range []struct {
		signer string
		args   []string
		want   string
	}{
		{"bob", []string{"dismissal", oc, "--suspect", b, "--reason", "fine"}, "a reviewer of its promises"},
		{"ag-claude", []string{"attribution", oc, "--to", b, "--reason", "x"}, "not a person's key"},
		{"fl-gpt", []string{"dismissal", oc, "--all", "--reason", "x"}, "not a person's key"},
		{"ops-deploy", []string{"attribution", oc, "--to", b, "--reason", "x"}, "not a person's key"},
	} {
		if _, err := f.record(tc.signer, lanePersonA, tc.args...); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s %v: %v, want refusal containing %q", tc.signer, tc.args[0], err, tc.want)
		}
	}
	// The reviewer may attribute (it is not grading its own review to say the change failed).
	at := f.mustRecord("bob", lanePersonB, "attribution", oc, "--to", b, "--reason", "B failed")
	if _, err := f.record("bob", lanePersonB, "withdrawal", at, "--reason", "undo"); err == nil || !strings.Contains(err.Error(), "a reviewer of its promises") {
		t.Errorf("the reviewer withdrew an attribution on a change it reviewed: %v", err)
	}
	// An agent's commit that names nothing is ignored as a record signer (verified at landing).
	if _, err := f.record("ag-claude", laneClaude, "outcome", "--kind", "incident", "--env", "production", "--deployed", b); err == nil {
		t.Error("an agent's key recorded an outcome")
	}
}

func (f *prodFix) promises() []promiseChange {
	f.t.Helper()
	changes := []promiseChange{{Change: "pay", Promises: []promiseView{{ID: "O-1", State: promiseProven}, {ID: "O-2", State: promiseProven}}}}
	fillProduction(context.Background(), f.root, uiGit(f.t, f.root, "rev-parse", "HEAD"), changes)
	return changes
}

func (f *prodFix) checked(c string) checkLine {
	f.t.Helper()
	lines := []checkLine{{commit: c, state: checkPass}}
	applyProduction(context.Background(), f.root, lines, fixedForward{})
	return lines[0]
}

// TestProductionPromise: suspect label, NOT KEPT (production) with its field, the --promise subset,
// and a withdrawal restoring it (CLI-INV-172).
func TestProductionPromise(t *testing.T) {
	f := newProdFix(t, prodPolicyJSON(false))
	_, b, oc := f.shipped()
	p := f.promises()[0].Promises[0]
	if p.ShownState() != promiseSuspect || p.Suspect == nil || p.Suspect.Commit != b {
		t.Fatalf("suspect: %+v", p)
	}
	at := f.mustRecord("carol", lanePersonA, "attribution", oc, "--to", b, "--promise", "pay:O-1", "--reason", "O-1 broke")
	ps := f.promises()[0].Promises
	if ps[0].ShownState() != promiseNotKeptProduction || ps[0].Production == nil || ps[0].Production.Attribution != at || !strings.HasPrefix(ps[0].Why, prodReasonPrefix) {
		t.Fatalf("attributed O-1: %+v", ps[0])
	}
	if ps[1].State != promiseProven || ps[1].Suspect != nil {
		t.Fatalf("O-2 is neither named nor still suspected once the outcome is explained: %+v", ps[1])
	}
	f.mustRecord("alice", lanePersonA, "withdrawal", at, "--reason", "not B")
	if p := f.promises()[0].Promises[0]; p.State != promiseProven || p.Production != nil || p.ShownState() != promiseSuspect {
		t.Fatalf("after the withdrawal: %+v", p)
	}
}

// TestCheckProduction and TestFixedAfterTiming (r2 H1): the attributed commit is BLOCKED with the
// prefix; a fix reviewed before the attribution never clears it; one reviewed after it, touching the
// broken code, does; a fix outside the code that broke does not.
func TestCheckProduction(t *testing.T) {
	f := newProdFix(t, prodPolicyJSON(false))
	_, b, oc := f.shipped()
	if l := f.checked(b); l.state != checkPass {
		t.Fatalf("an open suspect never blocks: %+v", l)
	}
	early := f.change("pay", "pay.go")
	f.keep(early) // a review before the attribution never judged it as a fix
	at := f.mustRecord("carol", lanePersonA, "attribution", oc, "--to", b, "--reason", "B broke it")
	if l := f.checked(b); l.state != checkBlocked || !strings.HasPrefix(l.reason, prodReasonPrefix) {
		t.Fatalf("attributed: %+v", l)
	}
	elsewhere := f.change("pay", "other.go")
	f.keep(elsewhere)
	if l := f.checked(b); l.state != checkBlocked {
		t.Fatalf("a fix that does not touch the broken code cleared it: %+v", l)
	}
	if causes := changeCauses(causeInput{State: checkBlocked, Reason: f.checked(b).reason, Status: "ACCEPTABLE"}); len(causes) == 0 || causes[0].Kind != causeProduction {
		t.Fatalf("the cause under an ACCEPTABLE review: %+v", causes)
	}
	fix := f.change("pay", "pay.go")
	f.keep(fix)
	if l := f.checked(b); l.state != checkPass {
		t.Fatalf("a fix reviewed after the attribution, on the broken code, restores it: %+v", l)
	}
	if p := f.promises()[0].Promises[0]; p.State != promiseProven || !strings.Contains(p.FixedAfter, short(fix, 12)) {
		t.Fatalf("the promise after the fix: %+v", p)
	}
	_ = at
}

// TestLaneProduction (r1 H1, r2 M7): an open suspect pauses an open lane; the attribution closes it
// (event 6) and verdicts landed before the attribution never reopen it; a withdrawal removes it.
func TestLaneProduction(t *testing.T) {
	f := newProdFix(t, prodPolicyJSON(false))
	f.opened()
	_, b, oc := f.shipped()
	wantLane(t, f.lane("ag-claude"), lanePaused, "suspects "+short(b, 12))
	// Two more kept changes before anyone attributes: under P9's rule alone they would reopen it.
	f.keep(f.change("pay", "more.go"))
	f.keep(f.change("pay", "more.go"))
	at := f.mustRecord("carol", lanePersonA, "attribution", oc, "--to", b, "--reason", "B broke it")
	wantLane(t, f.lane("ag-claude"), laneClosed, "broke "+short(b, 12)+" in production")
	f.keep(f.change("pay", "late.go"))
	f.keep(f.change("pay", "late.go"))
	wantLane(t, f.lane("ag-claude"), laneOpen, "since it closed")
	f.mustRecord("alice", lanePersonA, "withdrawal", at, "--reason", "not B")
	// The outcome is unexplained again, so B is an open suspect again: paused, not closed.
	wantLane(t, f.lane("ag-claude"), lanePaused, "suspects "+short(b, 12))
	// A closed lane never reads paused (r2 M7): ag-codex never earned.
	if l := f.lane("ag-codex"); l.State != laneClosed {
		t.Fatalf("an unearned lane: %+v", l)
	}
}

// TestMapDeploymentStatus: the sample workflow's mapping (§7, r2 H2): success and failure map to
// deployed and deploy_failed; other states, creators outside `deployers` and unlisted environments
// record nothing.
func TestMapDeploymentStatus(t *testing.T) {
	script, err := filepath.Abs("../../../docs/releases/p11/map-deployment-status.sh")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	policy := filepath.Join(dir, "outcomes.json")
	if err := os.WriteFile(policy, []byte(prodPolicyJSON(false)), 0o644); err != nil {
		t.Fatal(err)
	}
	sha := strings.Repeat("ab", 20)
	run := func(state, dc, sc, env string) string {
		t.Helper()
		ev := filepath.Join(dir, "event.json")
		body := fmt.Sprintf(`{"deployment_status":{"state":%q,"creator":{"login":%q},"log_url":"https://example.invalid/7"},"deployment":{"id":7,"sha":%q,"environment":%q,"creator":{"login":%q}}}`, state, sc, sha, env, dc)
		if err := os.WriteFile(ev, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("bash", script, ev, policy)
		var out, errb bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &errb
		if err := cmd.Run(); err != nil {
			t.Fatalf("%s: %v %s", state, err, errb.String())
		}
		return strings.Join(strings.Fields(out.String()), " ")
	}
	bot := "release-bot[bot]"
	if got := run("success", bot, bot, "production"); got != "--kind deployed --env production --deployed "+sha+" --source github --source-id 7 --deployer "+bot+" --source-url https://example.invalid/7" {
		t.Errorf("success: %q", got)
	}
	if got := run("error", bot, bot, "production"); !strings.HasPrefix(got, "--kind deploy_failed ") {
		t.Errorf("error: %q", got)
	}
	for _, tc := range [][4]string{{"in_progress", bot, bot, "production"}, {"failure", "mallory", bot, "production"}, {"failure", bot, "mallory", "production"}, {"failure", bot, bot, "staging"}} {
		if got := run(tc[0], tc[1], tc[2], tc[3]); got != "" {
			t.Errorf("%v records %q, want nothing", tc, got)
		}
	}
	// A newline in the status URL would inject a flag (review L3): it records nothing.
	ev := filepath.Join(dir, "event.json")
	body := fmt.Sprintf(`{"deployment_status":{"state":"failure","creator":{"login":%q},"log_url":"https://x\n--blame\n%s"},"deployment":{"id":7,"sha":%q,"environment":"production","creator":{"login":%q}}}`, bot, sha, sha, bot)
	if err := os.WriteFile(ev, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("bash", script, ev, policy).Output(); err != nil || len(out) != 0 {
		t.Errorf("a newline in log_url records %q (%v), want nothing", out, err)
	}
}

// TestOutcomePolicy (r2 M2, CLI-INV-169): no person's policy ever means nothing applies, records alone
// included; an agent's edit of the policy is ignored; a record lands under the policy of its time, so
// dropping its environment later does not void it; a person removing the policy fails closed.
func TestOutcomePolicy(t *testing.T) {
	f := newProdFix(t, "")
	a := f.change("pay", "pay.go")
	f.keep(a)
	// A record written by hand with no policy: ignored, nothing applies.
	if _, err := f.record("ops-deploy", prodDeployer, "outcome", "--kind", "deploy_failed", "--env", "production", "--deployed", a, "--deployer", "release-bot[bot]"); err == nil || !strings.Contains(err.Error(), "production truth is off") {
		t.Fatalf("record outcome without a policy: %v", err)
	}
	if rep := f.prod(); rep.Active || f.checked(a).state != checkPass {
		t.Fatalf("no policy: %+v", rep)
	}
	// An agent's version never counts.
	uiWrite(t, f.root, prodPolicyPath, prodPolicyJSON(true))
	f.commit(laneClaude, "ag-claude", "turn on production truth")
	if rep := f.prod(); rep.Active {
		t.Fatalf("an agent's policy counted: %+v", rep)
	}
	// A person's version: on. A failure lands under it.
	uiWrite(t, f.root, prodPolicyPath, prodPolicyJSON(false))
	f.commit(lanePersonA, "", "production policy")
	f.deployed(a)
	b := f.change("pay", "pay.go")
	f.keep(b)
	oc := f.failed(b)
	// A person narrows the environments later: the landed record still counts.
	uiWrite(t, f.root, prodPolicyPath, strings.Replace(prodPolicyJSON(false), `["production"]`, `["staging"]`, 1))
	f.commit(lanePersonA, "", "only staging now")
	if rep := f.prod(); rep.FailClosed || suspectStatus(rep.outcome(t, oc), b) != "open" {
		t.Fatalf("a record landed under the old policy: %+v", rep)
	}
	// An invalid person's version fails closed.
	uiWrite(t, f.root, prodPolicyPath, `{"schema":"proofbound.outcomes.v1","environments":[],"unknown":1}`+"\n")
	f.commit(lanePersonA, "", "broken policy")
	if rep := f.prod(); !rep.FailClosed {
		t.Fatalf("an invalid policy did not fail closed: %+v", rep)
	}
	// Removed by a person: fails closed too, on check and on every lane.
	uiGit(t, f.root, "rm", "-q", prodPolicyPath)
	f.commit(lanePersonA, "", "remove the policy")
	rep := f.prod()
	if !rep.FailClosed || !strings.Contains(rep.Problem, "removed") {
		t.Fatalf("a removed policy: %+v", rep)
	}
	if l := f.checked(a); l.state != checkBlocked || !strings.HasPrefix(l.reason, prodReasonPrefix) {
		t.Fatalf("check with a removed policy: %+v", l)
	}
}

// TestOpsKeyRole: an ops- key never counts as a person (CLI-INV-169).
func TestOpsKeyRole(t *testing.T) {
	for _, k := range []string{"ops-deploy", "ag-claude", "fl-gpt"} {
		if !isMachineKey(k) {
			t.Errorf("%s is not a machine key", k)
		}
	}
	if isMachineKey("alice") || isOpsKey("operator") {
		t.Error("a person's key read as a machine key")
	}
}

package cli

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/kamisrini/proofbound/kernel/internal/store"
	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// P9 end to end (docs/plans/p9-fast-lane-spec.md §3..§6, §8): a Spec Kit repository whose agent key
// ag-claude earned its lane with two real person reviews, then a third change sealed by the fast lane
// with the real sweep, verify and seal steps (only the verifier's model is a stub), checked by
// `check` on a fresh ledger, exported and verified as a warranty, and shown on the Review bench.

const flowTestsJSON = `{"schema":"proofbound.tests.v1","run":"sh tests/run.sh","paths":["tests/"],"timeout_seconds":30}`

// flowRunSh runs every check; it also notes each run in $FL_MARKER when set (TestSealNeverRunsChange).
const flowRunSh = `if [ -n "$FL_MARKER" ]; then echo ran >> "$FL_MARKER"; fi
for f in tests/c*.sh; do sh "$f" || exit 1; done
`

func flowPolicy(pct int) string {
	return fmt.Sprintf(`{"schema":"proofbound.fast-lane.v1","verifiers":[{"key":"fl-gpt","model_family":"openai","command":["verifier-stub"]},{"key":"fl-claude","model_family":"anthropic","command":["verifier-stub"]}],"agents":[{"key":"ag-claude","model_family":"anthropic"},{"key":"ag-codex","model_family":"openai"}],"workflow":".github/workflows/proofbound-fast-lane.yml","earn_after":2,"sample_percent":%d}`+"\n", pct)
}

type flowFix struct {
	*laneFix
	keyFile map[string]string
	ledger  *store.Store
	m0, x   string
	lines   int
	// model, when set, is the Model: trailer of addLine's commits (P12).
	model string
}

// flowFixModel and flowFixRequired set newFlowFixWith's agent model and model checks (P12 tests;
// never parallel).
var (
	flowFixModel    string
	flowFixRequired bool
)

// flowFixKit is newFlowFixWith's spec tool: "" or "speckit" (the default), or "openspec" (the
// OpenSpec flow tests; never parallel). flowChange and flowObligation follow it.
var flowFixKit string

// flowChange is the change the flow fixture's spec defines, as commits claim it (sdd:<change>).
func flowChange() string {
	if flowFixKit == "openspec" {
		return "export"
	}
	return "001-export"
}

// flowObligation is the obligation id of the flow fixture's one promise.
func flowObligation() string {
	if flowFixKit == "openspec" {
		return "O-ADD-PRINT-NUMBERS"
	}
	return "O-FR-001"
}

var flowKeyNames = []string{"alice", "bob", "carol", "ag-claude", "ag-codex", "fl-gpt", "fl-claude", "fl-rogue", "stranger"}

// newFlowFix builds the repository up to the unsealed change x on branch feature.
func newFlowFix(t *testing.T, pct int) *flowFix {
	t.Helper()
	return newFlowFixWith(t, pct, nil)
}

// newFlowFixWith is newFlowFix with before run on main after the earning reviews, before m0 (P10's
// person decisions and precedents).
func newFlowFixWith(t *testing.T, pct int, before func(f *flowFix)) *flowFix {
	t.Helper()
	ctx := context.Background()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("FL_MARKER", "")
	f := &flowFix{laneFix: &laneFix{t: t, root: t.TempDir(), keys: map[string]ed25519.PrivateKey{}, ssh: map[string]string{}}, keyFile: map[string]string{}, model: flowFixModel}
	root := f.root
	uiGit(t, root, "init", "-q", "-b", "main")
	kit := flowFixKit
	if kit == "" {
		kit = "speckit"
	}
	if err := initKit(ctx, root, kit, "alice", io.Discard); err != nil {
		t.Fatal(err)
	}
	hooks, _ := filepath.Glob(filepath.Join(root, ".git", "hooks", "*"))
	for _, h := range hooks {
		_ = os.Remove(h)
	}
	dir := t.TempDir()
	for _, name := range flowKeyNames {
		path := filepath.Join(dir, name+"-key")
		if _, err := pbwarranty.InitKey(path); err != nil {
			t.Fatal(err)
		}
		key, err := pbwarranty.LoadKey(path)
		if err != nil {
			t.Fatal(err)
		}
		f.keys[name], f.keyFile[name] = key, path
		raw, err := openSSHPrivateKey(key, name)
		if err != nil {
			t.Fatal(err)
		}
		f.ssh[name] = path + ".ssh"
		if err := os.WriteFile(f.ssh[name], raw, 0o600); err != nil {
			t.Fatal(err)
		}
		if name != "stranger" {
			uiWrite(t, root, pbwarranty.KeysDir+"/"+name+".pub", pbwarranty.PubLine(key.Public().(ed25519.PublicKey)))
		}
	}
	uiWrite(t, root, ".github/workflows/proofbound-fast-lane.yml", "name: proofbound fast lane\n")
	policy := flowPolicy(pct)
	if flowFixRequired {
		policy = strings.Replace(policy, `"earn_after"`, `"model_required":true,"earn_after"`, 1)
	}
	uiWrite(t, root, fastLanePath, policy)
	uiWrite(t, root, testsConfigPath, flowTestsJSON+"\n")
	if kit == "openspec" {
		uiWrite(t, root, "openspec/changes/export/proposal.md", "## Why\nThe script prints numbers.\n")
		uiWrite(t, root, "openspec/changes/export/specs/export/spec.md", "## ADDED Requirements\n\n### Requirement: Print numbers\nThe script SHALL print each number it was asked to print.\n")
		uiWrite(t, root, "openspec/changes/export/tasks.md", "- [ ] print numbers\n")
		uiWrite(t, root, "openspec/changes/export/"+areaFileName, "src/\ntests/\n")
	} else {
		uiWrite(t, root, "specs/001-export/spec.md", "# Feature: Export\n\n- **FR-001**: The script MUST print each number it was asked to print.\n")
		uiWrite(t, root, "specs/001-export/tasks.md", "- [ ] T001 print numbers\n")
		uiWrite(t, root, "specs/001-export/"+areaFileName, "src/\ntests/\n")
	}
	uiWrite(t, root, "tests/run.sh", flowRunSh)
	uiWrite(t, root, "tests/c1.sh", "sh src/a.sh | grep -qx 1\n")
	uiWrite(t, root, "src/a.sh", "echo 1\n")
	f.commit(lanePersonA, "", "base: spec, tests, keys and the fast-lane policy")
	f.lines = 1
	f.ledger = openFixtureLedger(t)
	t.Cleanup(func() { _ = f.ledger.Close() })
	for i := 0; i < 2; i++ {
		a := f.addLine(laneClaude, "ag-claude")
		f.review(a, "bob", "SATISFIED")
	}
	if before != nil {
		before(f)
	}
	f.m0 = uiGit(t, root, "rev-parse", "HEAD")
	uiGit(t, root, "checkout", "-q", "-b", "feature")
	f.x = f.addLine(laneClaude, "ag-claude")
	return f
}

// addLine is one agent change: a new printed number and its check, claiming 001-export.
func (f *flowFix) addLine(ident, signer string) string {
	f.t.Helper()
	f.lines++
	n := f.lines
	body, _ := os.ReadFile(filepath.Join(f.root, "src", "a.sh"))
	uiWrite(f.t, f.root, "src/a.sh", string(body)+fmt.Sprintf("echo %d\n", n))
	uiWrite(f.t, f.root, fmt.Sprintf("tests/c%d.sh", n), fmt.Sprintf("sh src/a.sh | grep -qx %d\n", n))
	msg := fmt.Sprintf("print %d\n\nIntent: sdd:%s", n, flowChange())
	if f.model != "" {
		msg += "\nModel: " + f.model
	}
	return f.commit(ident, signer, msg)
}

func (f *flowFix) sync() {
	f.t.Helper()
	syncFixture(f.t, f.root, f.ledger)
}

// review seals a real review of x by reviewer (every promise outcome, clarity VERIFIABLE) and commits it.
func (f *flowFix) review(x, reviewer, outcome string) {
	f.t.Helper()
	f.reviewWith(x, reviewer, outcome, nil)
}

// reviewWith is review with decide editing the draft (its out_of_area and tests decisions) first.
func (f *flowFix) reviewWith(x, reviewer, outcome string, decide func(draft map[string]any)) {
	f.t.Helper()
	ctx := context.Background()
	f.sync()
	f.t.Setenv("PROOFBOUND_KEY", f.keyFile[reviewer])
	if err := reviewDraft(ctx, f.root, f.ledger, x, io.Discard); err != nil {
		f.t.Fatal(err)
	}
	dir := filepath.Join(f.root, ".proofbound", "drafts", x)
	raw, err := os.ReadFile(filepath.Join(dir, "draft.json"))
	if err != nil {
		f.t.Fatal(err)
	}
	var draft map[string]any
	if err := json.Unmarshal(raw, &draft); err != nil {
		f.t.Fatal(err)
	}
	draft["declared_reviewer"] = reviewer
	if rs, ok := draft["reviews"].([]any); ok {
		for _, r := range rs {
			for _, o := range r.(map[string]any)["obligations"].([]any) {
				o.(map[string]any)["outcome"] = "VERIFIABLE"
			}
		}
	}
	for _, v := range draft["verdicts"].([]any) {
		for _, o := range v.(map[string]any)["obligations"].([]any) {
			o.(map[string]any)["outcome"] = outcome
		}
	}
	if decide != nil {
		decide(draft)
	}
	edited, _ := json.Marshal(draft)
	if err := os.WriteFile(filepath.Join(dir, "draft.json"), edited, 0o644); err != nil {
		f.t.Fatal(err)
	}
	var out bytes.Buffer
	fresh := func(ctx context.Context, sha string) (draftFile, error) { return ledgerDraft(ctx, f.ledger, sha) }
	cover := func(ctx context.Context, base string) ([]checkLine, error) {
		return classifiedRange(ctx, f.root, f.ledger, base)
	}
	if err := reviewSealCarry(ctx, f.root, dir, nil, fresh, cover, ledgerClarityCarry(f.root, f.ledger), &out); err != nil {
		f.t.Fatalf("seal %s as %s: %v\n%s", x[:12], reviewer, err, out.String())
	}
	_ = os.RemoveAll(dir)
	f.commit(fmt.Sprintf("%s <%s@example.com>", reviewer, reviewer), "", "review "+x[:12])
}

func (f *flowFix) env() flEnv {
	return flEnv{root: f.root, ledger: f.ledger, promises: ledgerPromises(f.root, f.ledger)}
}

func (f *flowFix) unit(x string) flUnit {
	u, err := resolveFlUnit(context.Background(), f.root, x)
	if err != nil {
		f.t.Fatal(err)
	}
	return u
}

// stubVerifier replaces the verifier's model: reply builds its reply from the questions asked.
func stubVerifier(t *testing.T, reply func(keys, kinds []string) string) *int {
	t.Helper()
	old := agentRunner
	calls := 0
	agentRunner = func(ctx context.Context, argv []string, prompt string, timeout time.Duration) ([]byte, error) {
		calls++
		var keys, kinds []string
		for _, m := range regexp.MustCompile(`(?m)^- ([a-z]-[0-9-]+) \[([a-z]+)\]`).FindAllStringSubmatch(prompt, -1) {
			keys, kinds = append(keys, m[1]), append(kinds, m[2])
		}
		out := reply(keys, kinds)
		if out == "TIMEOUT" {
			return nil, errAgentRun{errors.New("the agent did not answer within the time limit")}
		}
		return []byte(out), nil
	}
	t.Cleanup(func() { agentRunner = old })
	return &calls
}

// keptReply answers every question Kept; tweak may change one answer, the overall view, the model or
// the session.
func keptReply(model, session string, tweak func(answers []map[string]any, top map[string]any)) func(keys, kinds []string) string {
	return func(keys, kinds []string) string {
		want := map[string]string{"promise": "SATISFIED", "requirement": "VERIFIABLE", "area": "accept", "tests": "accept"}
		var answers []map[string]any
		for i, k := range keys {
			answers = append(answers, map[string]any{"question": k, "outcome": want[kinds[i]], "reason": "the added line prints it and a check names it"})
		}
		top := map[string]any{"summary": "kept", "overall": "ready", "answers": answers}
		if tweak != nil {
			tweak(answers, top)
		}
		body, _ := json.Marshal(top)
		env := map[string]any{"type": "result", "subtype": "success", "result": string(body), "modelUsage": map[string]any{model: map[string]any{}}}
		if session != "" {
			env["session_id"] = session
		}
		raw, _ := json.Marshal(env)
		return string(raw)
	}
}

func exitCode(err error) int {
	var e exitCodeError
	if errors.As(err, &e) {
		return e.code
	}
	if err != nil {
		return 1
	}
	return 0
}

// sweep runs the sweep step on x and returns its outcome file.
func (f *flowFix) sweep(x string) string {
	f.t.Helper()
	path := filepath.Join(f.t.TempDir(), "sweep.json")
	if err := fastLaneSweep(context.Background(), f.root, f.unit(x), fastLaneArgs{sweepOut: path}, io.Discard); err != nil {
		f.t.Fatal(err)
	}
	return path
}

// verify runs the verify step; it returns the answers file, the exit code and the output.
func (f *flowFix) verify(x, sweep string) (string, int, string) {
	f.t.Helper()
	f.sync()
	path := filepath.Join(f.t.TempDir(), "answers.json")
	var out bytes.Buffer
	err := fastLaneVerify(context.Background(), f.env(), f.unit(x), fastLaneArgs{sweep: sweep, answersOut: path, base: f.m0, runID: "41"}, &out)
	return path, exitCode(err), out.String() + fmt.Sprint(err)
}

// sealStep runs the seal step with key's file as the job's key.
func (f *flowFix) sealStep(x, answers, key string) (int, string) {
	f.t.Helper()
	f.sync()
	f.t.Setenv("PROOFBOUND_KEY", f.keyFile[key])
	var out bytes.Buffer
	err := fastLaneSeal(context.Background(), f.env(), f.unit(x), fastLaneArgs{seal: answers, runID: "43"}, &out)
	return exitCode(err), out.String() + fmt.Sprint(err)
}

// sealed runs the three steps on x with a Kept stub and commits the seal (S); it returns S.
func (f *flowFix) sealed(x string) string {
	f.t.Helper()
	return f.sealedAs(x, "gpt-5")
}

// sealedAs is sealed with the verifier reporting model.
func (f *flowFix) sealedAs(x, model string) string {
	f.t.Helper()
	stubVerifier(f.t, keptReply(model, "", nil))
	answers, code, out := f.verify(x, f.sweep(x))
	if code != 0 {
		f.t.Fatalf("verify: %d\n%s", code, out)
	}
	if code, out := f.sealStep(x, answers, "fl-gpt"); code != 0 {
		f.t.Fatalf("seal: %d\n%s", code, out)
	}
	return f.commit("fast-lane <fast-lane@example.com>", "", "fast lane "+x[:12])
}

// clone is a fresh clone at HEAD for a case that changes history.
func (f *flowFix) clone(t *testing.T) *flowFix {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "clone")
	uiGit(t, filepath.Dir(dir), "clone", "-q", "--no-hardlinks", f.root, dir)
	uiGit(t, dir, "checkout", "-q", strings.TrimSpace(uiGit(t, f.root, "rev-parse", "--abbrev-ref", "HEAD")))
	uiGit(t, dir, "remote", "remove", "origin")
	for _, b := range strings.Fields(uiGit(t, f.root, "for-each-ref", "--format=%(refname:short)", "refs/heads/")) {
		if b != strings.TrimSpace(uiGit(t, f.root, "rev-parse", "--abbrev-ref", "HEAD")) {
			uiGit(t, dir, "branch", "-f", b, uiGit(t, f.root, "rev-parse", b))
		}
	}
	c := *f
	lf := *f.laneFix
	lf.root, lf.t = dir, t
	c.laneFix = &lf
	return &c
}

// check runs `check <m0>` on a fresh ledger.
func (f *flowFix) check() (string, error) {
	f.t.Helper()
	signedSlots <- struct{}{}
	defer func() { <-signedSlots }()
	ledger := openFixtureLedger(f.t)
	defer func() { _ = ledger.Close() }()
	syncFixture(f.t, f.root, ledger)
	var out bytes.Buffer
	err := checkRange(context.Background(), f.root, ledger, f.m0, false, false, &out)
	return out.String(), err
}

func wantWarranted(t *testing.T, out string, err error, label string) {
	t.Helper()
	if err != nil || !strings.Contains(out, "Proofbound: WARRANTED") {
		t.Errorf("%s: want WARRANTED, got %v\n%s", label, err, out)
	}
}

func wantNotWarranted(t *testing.T, out string, err error, reason, label string) {
	t.Helper()
	if err == nil || !strings.Contains(out, "NOT WARRANTED") || !strings.Contains(out, reason) {
		t.Errorf("%s: want NOT WARRANTED with %q, got %v\n%s", label, reason, err, out)
	}
}

// amendS rewrites the seal commit S (HEAD) after change runs on its tree.
func (f *flowFix) amendS(change func()) {
	f.t.Helper()
	change()
	uiGit(f.t, f.root, "add", "-A", "-f")
	uiGit(f.t, f.root, "-c", "user.name=fast-lane", "-c", "user.email=fast-lane@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "--no-verify", "--amend", "--no-edit", "--allow-empty")
}

// CLI-INV-151: only every answer Kept seals (exit 0); any other reply writes nothing and exits 3; not
// eligible exits 2; not independent exits 4.
func TestFastLaneSealsKeptOnly(t *testing.T) {
	f := newFlowFix(t, 0)
	sweep := f.sweep(f.x)
	sealed := func() bool {
		_, err := os.Stat(filepath.Join(f.root, filepath.FromSlash(fastLaneRecordPath(f.x))))
		return err == nil
	}
	for _, c := range []struct {
		name  string
		reply func(keys, kinds []string) string
		why   string
	}{
		{"not kept", keptReply("gpt-5", "", func(a []map[string]any, _ map[string]any) { a[0]["outcome"] = "NOT_SATISFIED" }), "not Kept"},
		{"inconclusive", keptReply("gpt-5", "", func(a []map[string]any, _ map[string]any) { a[0]["outcome"] = "INCONCLUSIVE" }), "not Kept"},
		{"bad output", func([]string, []string) string { return "I think it is fine." }, "did not answer with a JSON object"},
		{"a missing answer", keptReply("gpt-5", "", func(a []map[string]any, top map[string]any) { top["answers"] = a[:len(a)-1] }), "did not answer"},
		{"overall needs work", keptReply("gpt-5", "", func(_ []map[string]any, top map[string]any) { top["overall"] = "needs_work" }), "overall view is needs work"},
		{"a wrong-family model", keptReply("claude-opus-4", "", nil), "not of the declared family openai"},
		{"a timeout", func([]string, []string) string { return "TIMEOUT" }, "time limit"},
	} {
		stubVerifier(t, c.reply)
		answers, code, out := f.verify(f.x, sweep)
		if code != exitDeclined || !strings.Contains(out, c.why) || !strings.Contains(out, "nothing is signed") {
			t.Errorf("%s: exit %d\n%s", c.name, code, out)
		}
		// The declined answers never seal, even handed to the seal step.
		if code, out := f.sealStep(f.x, answers, "fl-gpt"); code != exitDeclined || sealed() {
			t.Errorf("%s: the seal step sealed a declined answer: %d\n%s", c.name, code, out)
		}
	}
	// Seen not all: a change longer than the verifier is shown.
	stubVerifier(t, keptReply("gpt-5", "", nil))
	answers, code, out := f.verify(f.x, sweep)
	if code != 0 {
		t.Fatalf("kept (neutral control): %d\n%s", code, out)
	}
	var ans flAnswers
	if err := readJSONStrict(answers, &ans); err != nil {
		t.Fatal(err)
	}
	ans.Seen = "the first 10 of 900 lines"
	partial := filepath.Join(t.TempDir(), "partial.json")
	if err := writeJSONFile(partial, ans); err != nil {
		t.Fatal(err)
	}
	if code, out := f.sealStep(f.x, partial, "fl-gpt"); code != exitDeclined || !strings.Contains(out, "read only") || sealed() {
		t.Errorf("seen not all: %d\n%s", code, out)
	}
	// Not independent: the seal job holds another verifier's key.
	if code, out := f.sealStep(f.x, answers, "fl-claude"); code == 0 || sealed() {
		t.Errorf("another key sealed: %d\n%s", code, out)
	}
	// All Kept seals, exit 0.
	if code, out := f.sealStep(f.x, answers, "fl-gpt"); code != 0 || !sealed() || !strings.Contains(out, "sealed by the fast lane") {
		t.Fatalf("kept: %d\n%s", code, out)
	}
	// Not eligible exits 2: an uncaught part.
	g := newFlowFix(t, 0)
	body, _ := os.ReadFile(filepath.Join(g.root, "src", "a.sh"))
	uiWrite(t, g.root, "src/a.sh", string(body)+"echo untested\n")
	y := g.commit(laneClaude, "ag-claude", "an untested line\n\nIntent: sdd:001-export")
	stubVerifier(t, keptReply("gpt-5", "", nil))
	if _, code, out := g.verify(y, g.sweep(y)); code != exitNotEligible || !strings.Contains(out, "goes to a person") {
		t.Errorf("not eligible: %d\n%s", code, out)
	}
	// Not eligible: the promise's words changed, so no clarity review counts for them (§3.2 item 4).
	uiGit(t, g.root, "checkout", "-q", "main")
	uiWrite(t, g.root, "specs/001-export/spec.md", "# Feature: Export\n\n- **FR-001**: The script MUST print every number it was asked to print, once.\n")
	g.m0 = g.commit(lanePersonA, "", "a person rewords FR-001")
	uiGit(t, g.root, "checkout", "-q", "-b", "reworded")
	w := g.addLine(laneClaude, "ag-claude")
	if _, code, out := g.verify(w, g.sweep(w)); code != exitNotEligible || !strings.Contains(out, "no counting clarity review") {
		t.Errorf("unclear words: %d\n%s", code, out)
	}
	// Not independent exits 4: the only verifiers are of the agent's family.
	h := newFlowFix(t, 0)
	uiGit(t, h.root, "checkout", "-q", "main")
	uiWrite(t, h.root, fastLanePath, `{"schema":"proofbound.fast-lane.v1","verifiers":[{"key":"fl-claude","model_family":"anthropic","command":["verifier-stub"]}],"agents":[{"key":"ag-claude","model_family":"anthropic"}],"workflow":".github/workflows/proofbound-fast-lane.yml","earn_after":2,"sample_percent":0}`+"\n")
	h.m0 = h.commit(lanePersonA, "", "only an anthropic verifier")
	uiGit(t, h.root, "checkout", "-q", "-b", "feature2")
	z := h.addLine(laneClaude, "ag-claude")
	if _, code, out := h.verify(z, h.sweep(z)); code != exitNotIndependent || !strings.Contains(out, "same model family") {
		t.Errorf("not independent: %d\n%s", code, out)
	}
}

// CLI-INV-152: the verifier is none of the unit's roles, of another family, and not its session.
func TestFastLaneIndependence(t *testing.T) {
	ctx := context.Background()
	f := newLaneFix(t, lanePolicy(2, 10))
	policy, _, err := fastLanePolicyAt(ctx, f.root, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	gpt := *policy.verifier("fl-gpt")
	one := func(x string, agents ...string) flUnit {
		u := flUnitOf(ctx, f.root, oneCommitUnit(ctx, f.root, x))
		u.Agents = agents
		return u
	}
	for _, c := range []struct {
		name, ident, signer, trailer string
		owners                       []string
		why                          string
	}{
		{"author", "fl-gpt <fl-gpt@example.com>", "", "", nil, "is the author"},
		{"co-author", lanePersonA, "", "\n\nCo-authored-by: fl-gpt <fl-gpt@example.com>", nil, "co-author"},
		{"signer", lanePersonA, "fl-gpt", "", nil, "signer"},
		{"owner", lanePersonA, "", "", []string{"fl-gpt"}, "owner"},
	} {
		f.n++
		uiWrite(t, f.root, fmt.Sprintf("src/i%d.txt", f.n), "x\n")
		x := f.commit(c.ident, c.signer, "change"+c.trailer)
		rep := f.lanes(nil)
		if why := fastLaneIndependence(ctx, f.root, rep, &policy, one(x), c.owners, gpt); !strings.Contains(why, c.why) {
			t.Errorf("%s: %q", c.name, why)
		}
	}
	x := f.agent(laneCodex, "ag-codex")
	if why := fastLaneIndependence(ctx, f.root, f.lanes(nil), &policy, one(x, "ag-codex"), nil, gpt); !strings.Contains(why, "same model family (openai)") {
		t.Errorf("same family: %q", why)
	}
	y := f.agent(laneClaude, "ag-claude")
	if why := fastLaneIndependence(ctx, f.root, f.lanes(nil), &policy, one(y, "ag-claude"), nil, gpt); why != "" {
		t.Errorf("independent (neutral control): %q", why)
	}
	// The agent's own name as a co-author on the verifier's key name ("agent" role).
	uiWrite(t, f.root, "src/agent.txt", "x\n")
	z := f.commit("fl-gpt-bot <x@example.com>", "", "change")
	if why := fastLaneIndependence(ctx, f.root, f.lanes(nil), &policy, one(z), nil, flVerifier{Key: "fl-gpt-bot", ModelFamily: "openai"}); why == "" {
		t.Error("the verifier as the change's agent/author passed")
	}
	// The same session: the seal step refuses a reply from a session that wrote the change.
	g := newFlowFix(t, 0)
	stubVerifier(t, keptReply("gpt-5", "sess-writer", nil))
	answers, code, out := g.verify(g.x, g.sweep(g.x))
	if code != 0 {
		t.Fatalf("verify: %d\n%s", code, out)
	}
	uiWrite(t, g.root, provRecordPath(g.x), fmt.Sprintf(`{"files":%q}`, `[{"path":"src/a.sh","sessions":[{"session":"sess-writer","lines":1}]}]`)+"\n")
	g.commit(lanePersonA, "", "provenance names the writer's session")
	if code, out := g.sealStep(g.x, answers, "fl-gpt"); code != exitNotIndependent || !strings.Contains(out, "session") {
		t.Errorf("same session: %d\n%s", code, out)
	}
}

// H4: the verify and seal steps never run the change's code: the declared test command notes each
// run in a marker file, and only the sweep writes it.
func TestSealNeverRunsChange(t *testing.T) {
	f := newFlowFix(t, 0)
	marker := filepath.Join(t.TempDir(), "ran")
	t.Setenv("FL_MARKER", marker)
	sweep := f.sweep(f.x)
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("calibration: the sweep did not run the tests: %v", err)
	}
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	// A hook the change could rely on, if any step checked out or committed: it would write the marker.
	uiWrite(t, f.root, ".git/hooks/post-checkout", "#!/bin/sh\necho hook >> "+marker+"\n")
	uiWrite(t, f.root, ".git/hooks/pre-commit", "#!/bin/sh\necho hook >> "+marker+"\n")
	_ = os.Chmod(filepath.Join(f.root, ".git", "hooks", "post-checkout"), 0o755)
	_ = os.Chmod(filepath.Join(f.root, ".git", "hooks", "pre-commit"), 0o755)
	stubVerifier(t, keptReply("gpt-5", "", nil))
	answers, code, out := f.verify(f.x, sweep)
	if code != 0 {
		t.Fatalf("verify: %d\n%s", code, out)
	}
	if code, out := f.sealStep(f.x, answers, "fl-gpt"); code != 0 {
		t.Fatalf("seal: %d\n%s", code, out)
	}
	if raw, err := os.ReadFile(marker); err == nil {
		t.Errorf("verify or seal ran the change's code: %q", raw)
	}
}

// M-c: a TESTS or AREA record for the unit committed ahead of the seal refuses it.
func TestSealWritesOwnRecords(t *testing.T) {
	f := newFlowFix(t, 0)
	sweep := f.sweep(f.x)
	stubVerifier(t, keptReply("gpt-5", "", nil))
	answers, code, out := f.verify(f.x, sweep)
	if code != 0 {
		t.Fatalf("verify: %d\n%s", code, out)
	}
	for _, rel := range []string{testsRecordPath(f.x), areaRecordPath(f.x)} {
		c := f.clone(t)
		uiWrite(t, c.root, rel, "{}\n")
		c.commit(laneClaude, "ag-claude", "the agent's own record")
		if code, out := c.sealStep(c.x, answers, "fl-gpt"); code != exitNotEligible || !strings.Contains(out, "already exists") {
			t.Errorf("%s: %d\n%s", rel, code, out)
		}
	}
}

// CLI-INV-153: what check counts.
func TestCheckCountsFastLane(t *testing.T) {
	f := newFlowFix(t, 0)
	s := f.sealed(f.x)
	out, err := f.check()
	wantWarranted(t, out, err, "everything in place (and the F1 loop does not block S, M-d)")

	t.Run("FL record missing", func(t *testing.T) {
		c := f.clone(t)
		c.amendS(func() { uiGit(t, c.root, "rm", "-q", fastLaneRecordPath(c.x)) })
		out, err := c.check()
		wantNotWarranted(t, out, err, "no fast-lane record", "missing")
	})
	t.Run("FL record forged", func(t *testing.T) {
		c := f.clone(t)
		c.amendS(func() {
			p := filepath.Join(c.root, filepath.FromSlash(fastLaneRecordPath(c.x)))
			raw, _ := os.ReadFile(p)
			uiWrite(t, c.root, fastLaneRecordPath(c.x), strings.Replace(string(raw), `"model":"gpt-5"`, `"model":"gpt-6"`, 1))
		})
		out, err := c.check()
		wantNotWarranted(t, out, err, "does not verify", "forged")
	})
	t.Run("a digested record changed", func(t *testing.T) {
		c := f.clone(t)
		c.amendS(func() {
			p := filepath.Join(c.root, filepath.FromSlash(testsRecordPath(c.x)))
			raw, _ := os.ReadFile(p)
			uiWrite(t, c.root, testsRecordPath(c.x), string(raw)+" ")
		})
		out, err := c.check()
		wantNotWarranted(t, out, err, "changed or is gone at HEAD", "digest")
	})
	t.Run("the key is not a verifier", func(t *testing.T) {
		c := f.clone(t)
		uiGit(t, c.root, "reset", "-q", "--hard", c.x)
		c.forgeSeal(c.x, "fl-rogue", "")
		out, err := c.check()
		wantNotWarranted(t, out, err, "not a verifier in the policy", "rogue key")
	})
	t.Run("the lane was closed at S", func(t *testing.T) {
		g := f.clone(t)
		uiGit(t, g.root, "reset", "-q", "--hard", g.x)
		uiGit(t, g.root, "checkout", "-q", "main")
		// carol's NEEDS_WORK on the second earning change lands on main; the branch merges main before
		// its seal, so the lane at S's parent is closed.
		a2 := strings.TrimSpace(uiGit(t, g.root, "log", "-1", "--format=%H", "--grep=^print 3$", "main"))
		ov := verdictsDir + "OV-" + a2[:12] + "-1.md"
		raw, err := os.ReadFile(filepath.Join(g.root, filepath.FromSlash(ov)))
		if err != nil {
			t.Fatal(err)
		}
		nw := rewrite(t, raw, `"status":"ACCEPTABLE"`, `"status":"NEEDS_WORK"`, `"declared_reviewer":"bob"`, `"declared_reviewer":"carol"`, "OV-"+a2[:12]+"-1", "OV-"+a2[:12]+"-7")
		rel := verdictsDir + "OV-" + a2[:12] + "-7.md"
		uiWrite(t, g.root, rel, string(nw))
		uiWrite(t, g.root, rel+".sig", pbwarranty.SignArtifact(nw, g.keys["carol"]))
		g.m0 = g.commit("carol <carol@example.com>", "", "carol: needs work")
		uiGit(t, g.root, "checkout", "-q", "feature")
		uiGit(t, g.root, "-c", "user.name=alice", "-c", "user.email=alice@example.com", "-c", "commit.gpgsign=false", "merge", "-q", "--no-ff", "--no-edit", "main")
		g.forgeSeal(g.x, "fl-gpt", g.x)
		out, err := g.check()
		wantNotWarranted(t, out, err, "lane is closed", "closed at S")
	})
	t.Run("still counts after a later person edit to tests.json on main", func(t *testing.T) {
		c := f.clone(t)
		uiGit(t, c.root, "checkout", "-q", "main")
		uiWrite(t, c.root, testsConfigPath, strings.Replace(flowTestsJSON, `"timeout_seconds":30`, `"timeout_seconds":60`, 1)+"\n")
		later := c.commit(lanePersonA, "", "a person changes tests.json later on main")
		uiGit(t, c.root, "checkout", "-q", "feature")
		uiGit(t, c.root, "-c", "user.name=alice", "-c", "user.email=alice@example.com", "-c", "commit.gpgsign=false", "merge", "-q", "--no-ff", "--no-edit", "main")
		c.m0 = later
		out, err := c.check()
		wantWarranted(t, out, err, "later person edit")
	})
	t.Run("an evil merge of the base after S", func(t *testing.T) {
		c := f.clone(t)
		uiGit(t, c.root, "checkout", "-q", "main")
		uiWrite(t, c.root, "docs/main.md", "main moves on\n")
		later := c.commit(lanePersonA, "", "main moves on")
		uiGit(t, c.root, "checkout", "-q", "feature")
		uiGit(t, c.root, "-c", "user.name=alice", "-c", "user.email=alice@example.com", "-c", "commit.gpgsign=false", "merge", "-q", "--no-ff", "--no-edit", "main")
		c.m0 = later
		out, err := c.check()
		wantWarranted(t, out, err, "a clean merge of the base (neutral control)")
		c.amendS(func() { uiWrite(t, c.root, "src/a.sh", "echo evil\n") })
		out, err = c.check()
		wantNotWarranted(t, out, err, "is not a clean merge of the base", "evil merge")
	})
	t.Run("an FL record signed by the agent's own key", func(t *testing.T) {
		c := f.clone(t)
		ctx := context.Background()
		fields, _, err := flRecordAt(ctx, c.root, "HEAD", c.x)
		if err != nil {
			t.Fatal(err)
		}
		uiWrite(t, c.root, "src/b.sh", "echo anything\n")
		e := c.commit(laneClaude, "ag-claude", "an unclaimed change")
		forged := map[string]any{}
		for k, v := range fields {
			if k != "signature" {
				forged[k] = v
			}
		}
		agent := c.keys["ag-claude"]
		forged["commit"], forged["commits"], forged["from"], forged["by"] = e, `["`+e+`"]`, strings.TrimSpace(uiGit(t, c.root, "rev-parse", e+"^1")), "ag-claude"
		forged["key"] = pbwarranty.Fingerprint(agent.Public().(ed25519.PublicKey))
		rec, err := signRecord(forged, agent)
		if err != nil {
			t.Fatal(err)
		}
		uiWrite(t, c.root, fastLaneRecordPath(e), string(rec))
		c.commit(laneClaude, "ag-claude", "its own fast-lane record")
		if _, _, err := flRecordAt(ctx, c.root, "HEAD", e); err != nil {
			t.Fatalf("calibration: the forged record does not verify: %v", err)
		}
		out, err := c.check()
		wantNotWarranted(t, out, err, "commits after the fast-lane seal", "ag-signed FL record")
	})
	t.Run("an unsealed commit after S", func(t *testing.T) {
		c := f.clone(t)
		uiWrite(t, c.root, "docs/note.md", "more\n")
		c.commit(lanePersonA, "", "a commit after the seal")
		out, err := c.check()
		wantNotWarranted(t, out, err, "commits after the fast-lane seal", "after S")
	})
	_ = s
}

// forgeSeal writes and commits x's fast-lane records as the seal would, signed by key, without the
// seal step's own checks; lanePoint, when set, is where the lane is judged (so a closed lane can be
// sealed for the test).
func (f *flowFix) forgeSeal(x, key, lanePoint string) string {
	f.t.Helper()
	ctx := context.Background()
	f.sync()
	u := f.unit(x)
	if lanePoint == "" {
		lanePoint = x
	}
	env := f.env()
	tests, err := draftTestsUnit(ctx, f.root, u.Unit, io.Discard)
	if err != nil {
		f.t.Fatal(err)
	}
	env.tests = tests
	e := fastLaneEligible(ctx, env, u, flPoints{P: u.P, B: f.m0, S: x}, lanePoint)
	if e.Reason != "" {
		f.t.Fatalf("calibration: not eligible: %s", e.Reason)
	}
	u.Agents = unitAgents(ctx, f.root, e.Lanes, u)
	v := flVerifier{Key: key, ModelFamily: "openai", Command: []string{"verifier-stub"}}
	ans := flAnswers{Sweep: flSweep{Tests: tests}, Verifier: key, Model: "gpt-5", Answer: agentReply{Summary: "kept", Overall: "ready", Answers: []agentItem{}}}
	wf := strings.TrimSpace(uiGit(f.t, f.root, "rev-parse", f.m0+":"+e.Policy.Workflow))
	files, order, err := fastLaneFiles(ctx, f.root, u, e, ans, v, f.keys[key], f.m0, wf, fastLaneArgs{})
	if err != nil {
		f.t.Fatal(err)
	}
	if err := writeAllNew(f.root, files, order); err != nil {
		f.t.Fatal(err)
	}
	return f.commit("fast-lane <fast-lane@example.com>", "", "fast lane "+x[:12])
}

// CLI-INV-148 (H2): fl- and ag- keys never count as a person's review, with or without the policy.
func TestKeyRolesByPrefix(t *testing.T) {
	f := newFlowFix(t, 0)
	f.sealed(f.x)
	t.Run("deleting fast-lane.json does not make an fl- verdict a person's", func(t *testing.T) {
		// A person deletes the policy on main and the branch merges main before its seal: every other
		// rule holds, so only the policy's absence can refuse the fl- verdict, and it is judged as a
		// fast-lane verdict (refused), never as a person's (which would count).
		g := f.clone(t)
		uiGit(t, g.root, "reset", "-q", "--hard", g.x)
		uiGit(t, g.root, "checkout", "-q", "main")
		uiGit(t, g.root, "rm", "-q", fastLanePath)
		later := g.commit(lanePersonA, "", "a person removes the fast-lane policy")
		uiGit(t, g.root, "checkout", "-q", "feature")
		uiGit(t, g.root, "-c", "user.name=alice", "-c", "user.email=alice@example.com", "-c", "commit.gpgsign=false", "merge", "-q", "--no-ff", "--no-edit", "main")
		g.forgeSeal(g.x, "fl-gpt", g.x)
		g.m0 = later
		out, err := g.check()
		wantNotWarranted(t, out, err, "the fast lane is off", "policy deleted")
	})
	t.Run("an ag- key's verdict on a person's commit", func(t *testing.T) {
		g := newFlowFix(t, 0)
		uiGit(t, g.root, "checkout", "-q", "main")
		y := g.addLine(lanePersonA, "")
		g.review(y, "ag-codex", "SATISFIED")
		out, err := g.check()
		wantNotWarranted(t, out, err, "never counts as a person's review", "ag- reviewer")
	})
}

// CLI-INV-153, 154: any non-fl- verdict on the commit voids the fast-lane verdict, in either order;
// the person's verdict then governs.
func TestNonVerifierVoids(t *testing.T) {
	f := newFlowFix(t, 0)
	f.sealed(f.x)
	voided := func(c *flowFix) bool {
		ctx := context.Background()
		head := uiGit(t, c.root, "rev-parse", "HEAD")
		s := &signedRange{root: c.root, head: head, headKeys: declaredKeys(ctx, c.root, head)}
		return s.fastLaneVoided(ctx, c.x)
	}
	if voided(f) {
		t.Fatal("calibration: voided with no person's verdict")
	}
	t.Run("a person's NEEDS_WORK after the seal", func(t *testing.T) {
		c := f.clone(t)
		c.review(c.x, "carol", "NOT_SATISFIED")
		if !voided(c) {
			t.Error("not voided")
		}
		out, err := c.check()
		wantNotWarranted(t, out, err, "NEEDS_WORK", "person after")
	})
	t.Run("a person's verdict committed before the seal", func(t *testing.T) {
		g := f.clone(t)
		x12 := g.x[:12]
		ov := verdictsDir + "OV-" + x12 + "-1.md"
		raw, err := os.ReadFile(filepath.Join(g.root, filepath.FromSlash(ov)))
		if err != nil {
			t.Fatal(err)
		}
		mine := rewrite(t, raw, `"declared_reviewer":"fl-gpt"`, `"declared_reviewer":"carol"`, "OV-"+x12+"-1", "OV-"+x12+"-9")
		uiGit(t, g.root, "reset", "-q", "--hard", g.x)
		rel := verdictsDir + "OV-" + x12 + "-9.md"
		uiWrite(t, g.root, rel, string(mine))
		uiWrite(t, g.root, rel+".sig", pbwarranty.SignArtifact(mine, g.keys["carol"]))
		g.commit("carol <carol@example.com>", "", "carol reviews first")
		g.forgeSeal(g.x, "fl-gpt", "")
		if !voided(g) {
			t.Error("not voided")
		}
		out, err := g.check()
		if strings.Contains(out, "fast-lane verdict does not count") {
			t.Errorf("a voided fast-lane verdict was judged: %v\n%s", err, out)
		}
	})
}

// CLI-INV-155, W-INV-16: export and verify name the kind; a v2 warranty still verifies.
func TestWarrantyV3Kind(t *testing.T) {
	f := newFlowFix(t, 0)
	f.sealed(f.x)
	ctx := context.Background()
	t.Setenv("PROOFBOUND_KEY", f.keyFile["alice"])
	f.sync()
	path := filepath.Join(t.TempDir(), "w.json")
	var out bytes.Buffer
	if err := warrantyExport(ctx, f.root, f.ledger, f.x, path, f.m0, &out); err != nil {
		t.Fatalf("export: %v\n%s", err, out.String())
	}
	raw, _ := os.ReadFile(path)
	flat := strings.Join(strings.Fields(string(raw)), "")
	if !strings.Contains(flat, pbwarranty.SchemaV3) || !strings.Contains(flat, `"kind":"fast-lane"`) || !strings.Contains(flat, `"verifier_key":"fl-gpt"`) {
		t.Errorf("the warranty does not name the kind:\n%s", raw)
	}
	var vout bytes.Buffer
	if code := warrantyVerify(ctx, path, f.root, "", &vout); code != 0 || !strings.Contains(vout.String(), "fast-lane") {
		t.Errorf("verify: %d\n%s", code, vout.String())
	}
	// An earning change, reviewed by a person, exported the same way.
	a := strings.TrimSpace(uiGit(t, f.root, "log", "-1", "--format=%H", "--grep=^print 2$"))
	path2 := filepath.Join(t.TempDir(), "w2.json")
	if err := warrantyExport(ctx, f.root, f.ledger, a, path2, a+"^1", &out); err != nil {
		t.Fatalf("export person: %v\n%s", err, out.String())
	}
	// A warranty of only a person's reviews stays v2 and verifies as before (no kinds printed).
	raw2, _ := os.ReadFile(path2)
	if flat := strings.Join(strings.Fields(string(raw2)), ""); !strings.Contains(flat, pbwarranty.SchemaV2) || strings.Contains(flat, `"kinds"`) {
		t.Errorf("a person-only warranty is not v2: %s", raw2)
	}
	vout.Reset()
	if code := warrantyVerify(ctx, path2, f.root, "", &vout); code != 0 || strings.Contains(vout.String(), "kinds=") {
		t.Errorf("verify v2: %d\n%s", code, vout.String())
	}
}

// CLI-INV-155, 154: the bench lists the fast-lane commit with its evidence and an override; the
// override page shows the verifier's answers, never chosen; a person's Not kept governs and closes
// the agent's lane.
func TestBenchFastLane(t *testing.T) {
	f := newFlowFix(t, 0)
	f.sealed(f.x)
	ctx := context.Background()
	f.sync()
	rep, err := computeAudit(ctx, f.root, f.ledger, f.m0)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Lanes == nil || len(laneSeals(rep.Lanes)) != 1 {
		t.Fatalf("lanes: %+v", rep.Lanes)
	}
	var c13 *auditControl
	for i := range rep.Controls {
		if rep.Controls[i].ID == fastLaneControlID {
			c13 = &rep.Controls[i]
		}
	}
	if c13 == nil || !strings.Contains(c13.Count, "1 by the fast lane") || !strings.Contains(fmt.Sprint(c13.Evidence), "lane ag-claude (anthropic): open") {
		t.Errorf("C13: %+v", c13)
	}
	tr := computeTrack(ctx, f.root, rep)
	var text bytes.Buffer
	if err := writeTrack(&text, tr); err != nil || !strings.Contains(text.String(), "ag-claude (anthropic): open") {
		t.Errorf("report agents: %v\n%s", err, text.String())
	}
	s := newUIServer(f.root, "", f.m0, 4242)
	t.Cleanup(func() { s.stopLife(); s.jobs.wg.Wait() })
	s.compute = func(ctx context.Context, b string) (ledgerView, string, error) {
		return ledgerView{Report: rep}, "", nil
	}
	s.drafts = func(ctx context.Context, shas []string) (map[string]draftFile, error) {
		out := map[string]draftFile{}
		for _, sha := range shas {
			d, err := ledgerDraft(ctx, f.ledger, sha)
			if err != nil {
				return nil, err
			}
			out[sha] = d
		}
		return out, nil
	}
	w := uiRequest(s, "GET", "/review", "127.0.0.1:4242", "", s.token, "")
	body := w.Body.String()
	for _, want := range []string{`id="fast-lane"`, "fl-gpt", "openai", "Override: review it yourself", "override=1", "every promise&#39;s words already have a counting clarity review"} {
		if !strings.Contains(body, want) {
			t.Errorf("bench lacks %q (%d)", want, w.Code)
		}
	}
	w = uiRequest(s, "GET", "/review?commit="+f.x+"&override=1", "127.0.0.1:4242", "", s.token, "")
	body = w.Body.String()
	for _, want := range []string{"Override of a fast-lane review", "the added line prints it and a check names it"} {
		if !strings.Contains(body, want) {
			t.Errorf("override page lacks %q (%d)", want, w.Code)
		}
	}
	if strings.Contains(body, `value="SATISFIED" checked`) {
		t.Error("the verifier's answer is pre-selected")
	}
	// The person's Not kept: sealed by the CLI as the bench would, it governs and closes the lane.
	f.review(f.x, "carol", "NOT_SATISFIED")
	for _, rel := range []string{testsRecordPath(f.x), areaRecordPath(f.x), "gates/ready-" + f.x[:12] + ".yaml"} {
		if n := uiGit(t, f.root, "log", "--format=%H", "--", rel); len(strings.Fields(n)) != 1 {
			t.Errorf("the override rewrote %s", rel)
		}
	}
	l := computeLanesAt(ctx, f.root, uiGit(t, f.root, "rev-parse", "HEAD"), nil).lane("ag-claude")
	wantLane(t, *l, laneClosed, "overrode the fast-lane review")
	out, err := f.check()
	wantNotWarranted(t, out, err, "NEEDS_WORK", "after the override")
}

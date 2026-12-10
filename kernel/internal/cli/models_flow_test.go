package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// P12 end to end (docs/plans/p12-model-change-awareness-spec.md §9 tests 4, 8, 9, 11, 12): the real
// verify and seal steps write probation and verifier_state under model checks, check recomputes and
// refuses forged or misplaced fields, and the warranty carries the declared models.

// newModelFlow is newFlowFix whose agent commits declare model, with model checks on when required.
func newModelFlow(t *testing.T, pct int, model string, required bool) *flowFix {
	t.Helper()
	flowFixModel, flowFixRequired = model, required
	t.Cleanup(func() { flowFixModel, flowFixRequired = "", false })
	return newFlowFix(t, pct)
}

// redoX replaces the unsealed change on feature by one declaring model.
func (f *flowFix) redoX(model string) {
	f.t.Helper()
	uiGit(f.t, f.root, "reset", "-q", "--hard", f.m0)
	f.lines--
	f.model = model
	f.x = f.addLine(laneClaude, "ag-claude")
}

// flFields are x's FL record fields at HEAD.
func (f *flowFix) flFields(x string) map[string]string {
	f.t.Helper()
	fields, _, err := flRecordAt(context.Background(), f.root, "HEAD", x)
	if err != nil {
		f.t.Fatal(err)
	}
	return fields
}

// resignFL rewrites x's FL record in the seal commit (HEAD) with edit applied, signed by fl-gpt.
func (f *flowFix) resignFL(x string, edit func(fields map[string]string)) {
	f.t.Helper()
	fields := f.flFields(x)
	delete(fields, "signature")
	edit(fields)
	anyFields := map[string]any{}
	for k, v := range fields {
		anyFields[k] = v
	}
	rec, err := signRecord(anyFields, f.keys["fl-gpt"])
	if err != nil {
		f.t.Fatal(err)
	}
	f.amendS(func() { uiWrite(f.t, f.root, fastLaneRecordPath(x), string(rec)) })
}

// CLI-INV-179: a new verifier is strict, so its seal is a spot check; check recomputes both fields.
func TestVerifierStates(t *testing.T) {
	f := newModelFlow(t, 0, "claude-opus-5-5", true)
	f.sealed(f.x)
	fields := f.flFields(f.x)
	if fields["probation"] != "[]" || fields["verifier_state"] != verifierStrict {
		t.Fatalf("fields: probation %q, verifier_state %q", fields["probation"], fields["verifier_state"])
	}
	l := f.lanes(nil).lane("ag-claude")
	if len(l.Seals) != 1 || !l.Seals[0].Selected {
		t.Errorf("a strict seal is a spot check at sample_percent 0: %+v", l.Seals)
	}
	out, err := f.check()
	wantWarranted(t, out, err, "calibration: the real seal")
	for name, edit := range map[string]func(map[string]string){
		"a forged verifier_state": func(m map[string]string) { m["verifier_state"] = verifierNormal },
		"no verifier_state":       func(m map[string]string) { delete(m, "verifier_state") },
		"no probation":            func(m map[string]string) { delete(m, "probation") },
	} {
		t.Run(name, func(t *testing.T) {
			c := f.clone(t)
			c.resignFL(c.x, edit)
			out, err := c.check()
			wantNotWarranted(t, out, err, "verifier_state", name)
		})
	}
	t.Run("neutral: the same fields re-signed", func(t *testing.T) {
		c := f.clone(t)
		c.resignFL(c.x, func(map[string]string) {})
		out, err := c.check()
		wantWarranted(t, out, err, "re-signed unchanged")
	})
	t.Run("an alias is declined in scope", func(t *testing.T) {
		g := newModelFlow(t, 0, "claude-opus-5-5", true)
		stubVerifier(t, keptReply("gpt-latest", "", nil))
		_, code, out := g.verify(g.x, g.sweep(g.x))
		if code != 3 || !strings.Contains(out, "alias") {
			t.Errorf("alias in scope: %d\n%s", code, out)
		}
	})
	t.Run("out of scope keeps P9's acceptance", func(t *testing.T) {
		g := newModelFlow(t, 0, "", false)
		stubVerifier(t, keptReply("gpt-latest", "", nil))
		if _, code, out := g.verify(g.x, g.sweep(g.x)); code != 0 {
			t.Errorf("alias out of scope: %d\n%s", code, out)
		}
	})
}

// CLI-INV-178: a unit carrying a pending ID writes it into probation and is a spot check at 0%;
// check refuses a forged field.
func TestProbationRecord(t *testing.T) {
	f := newModelFlow(t, 0, "claude-opus-5-5", true)
	f.redoX("claude-opus-5-6")
	f.sealed(f.x)
	fields := f.flFields(f.x)
	if fields["probation"] != `[{"agent":"ag-claude","ids":["claude-opus-5-6"]}]` {
		t.Fatalf("probation: %q", fields["probation"])
	}
	out, err := f.check()
	wantWarranted(t, out, err, "calibration: the real seal")
	// CLI-INV-180: the surfaces say it.
	ctx := context.Background()
	lanes := f.lanes(nil)
	seals := laneSeals(lanes)
	if len(seals) != 1 || !seals[0].Selected || spotCheckWhy(seals[0]) != " (new model: ag-claude on claude-opus-5-6)" {
		t.Errorf("Now's reason: %+v %q", seals, spotCheckWhy(seals[0]))
	}
	if ms, vs := benchModels(lanes, seals[0]); len(ms) != 1 || !strings.Contains(ms[0], "model claude-opus-5-6, declared") || !strings.Contains(vs, "new model") {
		t.Errorf("bench: %v %q", ms, vs)
	}
	if notes := declaredModelNotes(ctx, f.root, f.x); len(notes) != 1 || !strings.Contains(notes[0], "Declared model: claude-opus-5-6") {
		t.Errorf("review page: %v", notes)
	}
	head := strings.TrimSpace(uiGit(t, f.root, "rev-parse", "HEAD"))
	tr := trackReport{Schema: trackSchema, Base: f.m0, Head: head, Agents: []trackAgent{}, Sessions: []trackSession{}, Lanes: lanes.Lanes, Verifiers: verifierLines(ctx, f.root, f.ledger, "HEAD", lanes)}
	var text, js bytes.Buffer
	if err := writeTrack(&text, tr); err != nil {
		t.Fatal(err)
	}
	if err := writeTrackJSON(&js, tr); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text.String(), "pending: claude-opus-5-6 (0 of 2 changes)") || !strings.Contains(text.String(), "verifier fl-gpt (openai): model gpt-5") {
		t.Errorf("report agents:\n%s", text.String())
	}
	flat := strings.Join(strings.Fields(js.String()), "")
	if !strings.Contains(flat, `"pending":[{"id":"claude-opus-5-6","checks":0}]`) || !strings.Contains(flat, `"model_state":"known"`) || !strings.Contains(flat, `"verifier_state":"strict"`) {
		t.Errorf("report agents --json:\n%s", js.String())
	}
	c := f.clone(t)
	c.resignFL(c.x, func(m map[string]string) { m["probation"] = "[]" })
	out, err = c.check()
	wantNotWarranted(t, out, err, "probation", "a forged probation")
	// The PR was branched before checks landed on main: main clears claude-opus-5-6 meanwhile, and the
	// seal's field, computed at its own S^1, still verifies when the PR merges.
	g := f.clone(t)
	feature := strings.TrimSpace(uiGit(t, g.root, "rev-parse", "HEAD"))
	uiGit(t, g.root, "checkout", "-q", "main")
	for i := 0; i < 2; i++ {
		// Changes in files of their own, so the PR merges cleanly.
		uiWrite(t, g.root, fmt.Sprintf("src/m%d.sh", i), fmt.Sprintf("echo m%d\n", i))
		uiWrite(t, g.root, fmt.Sprintf("tests/cm%d.sh", i), fmt.Sprintf("sh src/m%d.sh | grep -qx m%d\n", i, i))
		c := g.commit(laneClaude, "ag-claude", fmt.Sprintf("m%d\n\nIntent: sdd:001-export\nModel: claude-opus-5-6", i))
		g.review(c, "bob", "SATISFIED")
	}
	if l := g.lanes(nil).lane("ag-claude"); len(l.Pending) != 0 {
		t.Fatalf("calibration: main did not clear claude-opus-5-6: %+v", l.Pending)
	}
	g.m0 = strings.TrimSpace(uiGit(t, g.root, "rev-parse", "HEAD"))
	uiGit(t, g.root, "-c", "user.name=alice", "-c", "user.email=alice@example.com", "-c", "commit.gpgsign=false", "merge", "-q", "--no-ff", "--no-edit", feature)
	out, err = g.check()
	wantWarranted(t, out, err, "a PR branched before the checks landed")
}

// CLI-INV-178 (r2 H1): out of scope a seal carries neither field, and one that does is refused; an
// FL record in the pre-P12 form still counts.
func TestOptInSeal(t *testing.T) {
	f := newModelFlow(t, 0, "", false)
	f.sealed(f.x)
	fields := f.flFields(f.x)
	if _, ok := fields["probation"]; ok {
		t.Fatalf("an out-of-scope seal wrote probation: %v", fields)
	}
	if _, ok := fields["verifier_state"]; ok {
		t.Fatalf("an out-of-scope seal wrote verifier_state: %v", fields)
	}
	out, err := f.check()
	wantWarranted(t, out, err, "the pre-P12 form")
	c := f.clone(t)
	c.resignFL(c.x, func(m map[string]string) { m["probation"] = "[]" })
	out, err = c.check()
	wantNotWarranted(t, out, err, "carries model fields", "an out-of-scope probation")
}

// W-INV-18: the warranty carries the covered agent commits' declared models and the verifier's
// model; a clone refuses a missing or differing entry.
func TestWarrantyModelsExport(t *testing.T) {
	f := newModelFlow(t, 0, "claude-opus-5-5", true)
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
	parsed, err := pbwarranty.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	b := parsed.Body
	if b.Schema != pbwarranty.SchemaV3 || len(b.Models) != 1 || b.Models[0].Commit != f.x || strings.Join(b.Models[0].IDs, ",") != "claude-opus-5-5" || b.Models[0].Family != "anthropic" {
		t.Fatalf("models: %+v", b.Models)
	}
	model := ""
	for _, k := range b.Kinds {
		model += k.Model
	}
	if model != "gpt-5" {
		t.Errorf("the fast-lane kind's model: %q", model)
	}
	var vout bytes.Buffer
	if code := warrantyVerify(ctx, path, f.root, "", &vout); code != 0 || !strings.Contains(vout.String(), "models="+f.x[:12]+":claude-opus-5-5(anthropic)/declared") || !strings.Contains(vout.String(), "model gpt-5") {
		t.Errorf("verify: %d\n%s", code, vout.String())
	}
	// A person-reviewed agent change that declares a model exports v3 with its model.
	a := strings.TrimSpace(uiGit(t, f.root, "log", "-1", "--format=%H", "--grep=^print 2$", "main"))
	path2 := filepath.Join(t.TempDir(), "w2.json")
	if err := warrantyExport(ctx, f.root, f.ledger, a, path2, a+"^1", &out); err != nil {
		t.Fatalf("export person: %v\n%s", err, out.String())
	}
	raw2, _ := os.ReadFile(path2)
	p2, err := pbwarranty.Parse(raw2)
	if err != nil || p2.Body.Schema != pbwarranty.SchemaV3 || len(p2.Body.Models) != 1 || p2.Body.Models[0].Commit != a {
		t.Errorf("a person-reviewed agent change: %v %+v", err, p2.Body.Models)
	}
	vout.Reset()
	if code := warrantyVerify(ctx, path2, f.root, "", &vout); code != 0 {
		t.Errorf("verify person: %d\n%s", code, vout.String())
	}
	// Re-signed with a missing or differing entry, or another verifier model: the clone refuses.
	for name, mutate := range map[string]func(*pbwarranty.Body){
		"a missing entry":   func(b *pbwarranty.Body) { b.Models = nil },
		"a differing entry": func(b *pbwarranty.Body) { b.Models[0].IDs = []string{"claude-opus-5-6"} },
		"another family":    func(b *pbwarranty.Body) { b.Models[0].Family = "openai" },
		"another model": func(b *pbwarranty.Body) {
			for i := range b.Kinds {
				if b.Kinds[i].Model != "" {
					b.Kinds[i].Model = "gpt-6"
				}
			}
		},
	} {
		body := parsed.Body
		body.Models = append([]pbwarranty.ModelEntry{}, parsed.Body.Models...)
		body.Kinds = append([]pbwarranty.ReviewKind{}, parsed.Body.Kinds...)
		mutate(&body)
		data, err := pbwarranty.Sign(body, f.keys["alice"])
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		p := filepath.Join(t.TempDir(), "bad.json")
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
		vout.Reset()
		if code := warrantyVerify(ctx, p, f.root, "", &vout); code != 1 {
			t.Errorf("%s: verify %d\n%s", name, code, vout.String())
		}
	}
	// Calibration: the same body re-signed unchanged verifies.
	data, _ := pbwarranty.Sign(parsed.Body, f.keys["alice"])
	p := filepath.Join(t.TempDir(), "same.json")
	_ = os.WriteFile(p, data, 0o644)
	vout.Reset()
	if code := warrantyVerify(ctx, p, f.root, "", &vout); code != 0 {
		t.Errorf("calibration: re-signed unchanged: %d\n%s", code, vout.String())
	}
	raw3, _ := json.Marshal(b.Models)
	_ = raw3
}

// r2 M8, CLI-INV-179: the verifier's seal history is judged once per seal, however many points look
// back; a new verifier is strict until earn_after agreeing person checks clear its ID, then normal.
func TestHistoryMode(t *testing.T) {
	f := newModelFlow(t, 0, "claude-opus-5-5", true)
	judged := map[string]int{}
	old := verifierHistoryJudged
	verifierHistoryJudged = func(x string) { judged[x]++ }
	t.Cleanup(func() { verifierHistoryJudged = old })
	merge := func() {
		uiGit(t, f.root, "checkout", "-q", "main")
		uiGit(t, f.root, "-c", "user.name=alice", "-c", "user.email=alice@example.com", "-c", "commit.gpgsign=false", "merge", "-q", "--no-ff", "--no-edit", "feature")
	}
	var states []string
	x := f.x
	seal := func(model string, i int) {
		if i > 0 {
			uiGit(t, f.root, "checkout", "-q", "-B", "feature")
			x = f.addLine(laneClaude, "ag-claude")
			f.m0 = strings.TrimSpace(uiGit(t, f.root, "rev-parse", x+"^1"))
		}
		f.sealedAs(x, model)
		states = append(states, f.flFields(x)["verifier_state"])
		merge()
		f.review(x, "carol", "SATISFIED") // a person's agreeing spot check
	}
	for i := 0; i < 4; i++ {
		seal("gpt-5", i)
	}
	seal("gpt-5.1", 4) // an ID switch after strict: probation, never normal
	// A person moves fl-gpt to google and back to openai: every earlier clearing is discarded (M1).
	policy := func(from, to string) {
		uiGit(t, f.root, "checkout", "-q", "main")
		raw, err := os.ReadFile(filepath.Join(f.root, fastLanePath))
		if err != nil {
			t.Fatal(err)
		}
		uiWrite(t, f.root, fastLanePath, strings.Replace(string(raw), `"key":"fl-gpt","model_family":"`+from+`"`, `"key":"fl-gpt","model_family":"`+to+`"`, 1))
		f.commit(lanePersonA, "", "fl-gpt is "+to)
	}
	policy("openai", "google")
	policy("google", "openai")
	seal("gpt-5", 5)
	if strings.Join(states, ",") != "strict,strict,normal,normal,probation:forced,strict" {
		t.Errorf("verifier states: %v", states)
	}
	for x, n := range judged {
		if n > 1 {
			t.Errorf("seal %s judged %d times in the history mode", x[:12], n)
		}
	}
	if len(judged) < 3 {
		t.Errorf("calibration: the history judged %d seals", len(judged))
	}
}

// CLI-INV-177, CLI-INV-179: a verifier of a family the repository declares seals.
func TestRepositoryFamilyVerifier(t *testing.T) {
	f := newModelFlow(t, 0, "claude-opus-5-5", true)
	raw, err := os.ReadFile(filepath.Join(f.root, fastLanePath))
	if err != nil {
		t.Fatal(err)
	}
	uiGit(t, f.root, "checkout", "-q", "main")
	p := strings.Replace(string(raw), `"key":"fl-gpt","model_family":"openai"`, `"key":"fl-gpt","model_family":"acme"`, 1)
	p = strings.Replace(p, `"earn_after"`, `"model_families":{"acme":["acme-coder"]},"earn_after"`, 1)
	uiWrite(t, f.root, fastLanePath, p)
	f.commit(lanePersonA, "", "fl-gpt is acme")
	f.m0 = strings.TrimSpace(uiGit(t, f.root, "rev-parse", "HEAD"))
	uiGit(t, f.root, "checkout", "-q", "-B", "feature")
	f.x = f.addLine(laneClaude, "ag-claude")
	stubVerifier(t, keptReply("acme-coder-2", "", nil))
	if _, code, out := f.verify(f.x, f.sweep(f.x)); code != 0 {
		t.Errorf("a repository-family verifier: %d\n%s", code, out)
	}
	stubVerifier(t, keptReply("gpt-5", "", nil))
	if _, code, _ := f.verify(f.x, f.sweep(f.x)); code != 3 {
		t.Errorf("calibration: a model of another family is declined: %d", code)
	}
}

// r2 M8, code round M2: the history mode's memo is shared across points only while everything the
// judgment reads at the point is the same; a record the seal relied on, changed later, is judged anew.
func TestHistoryMemoKey(t *testing.T) {
	f := newModelFlow(t, 0, "claude-opus-5-5", true)
	f.sealed(f.x)
	ctx := context.Background()
	f.sync()
	judge := func() string {
		head := strings.TrimSpace(uiGit(t, f.root, "rev-parse", "HEAD"))
		s := &signedRange{root: f.root, head: head, headKeys: declaredKeys(ctx, f.root, head), ledger: f.ledger, noUseIndex: true}
		return s.historyJudged(ctx, f.x, "fl-gpt")
	}
	if why := judge(); why != "" {
		t.Fatalf("calibration: the seal does not hold: %s", why)
	}
	uiWrite(t, f.root, "docs/verification/p12-unrelated.txt", "x\n")
	f.commit(lanePersonA, "", "an unrelated commit")
	if why := judge(); why != "" {
		t.Errorf("neutral: an unrelated commit changed the judgment: %s", why)
	}
	area := filepath.Join(f.root, filepath.FromSlash(areaRecordPath(f.x)))
	raw, err := os.ReadFile(area)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(area, append(raw, ' '), 0o644); err != nil {
		t.Fatal(err)
	}
	f.commit(lanePersonA, "", "a person rewrites the AREA record")
	if why := judge(); !strings.Contains(why, "changed or is gone") {
		t.Errorf("a changed record was judged from the memo: %q", why)
	}
}

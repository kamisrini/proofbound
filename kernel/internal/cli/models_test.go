package cli

import (
	"crypto/ed25519"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"testing"

	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// P12 (docs/plans/p12-model-change-awareness-spec.md §9 tests 1-3): the Model: trailer, its
// normalization, and the repository's family map. Each case pairs a firing control with a neutral one.

func modelMsg(trailers ...string) string {
	return "subject\n\nbody text\n\n" + strings.Join(trailers, "\n") + "\n"
}

// CLI-INV-176: the trailer is read from the final trailer block only.
func TestModelTrailer(t *testing.T) {
	tb := builtinModelTable()
	cases := []struct {
		name, body, state, family, ids string
	}{
		{"one ID", modelMsg("Model: claude-opus-5-5"), modelKnown, "anthropic", "claude-opus-5-5"},
		{"a router list", modelMsg("Model: claude-opus-5-5, claude-haiku-5-5"), modelKnown, "anthropic", "claude-haiku-5-5,claude-opus-5-5"},
		{"OpenRouter", modelMsg("Model: anthropic/claude-sonnet-5-5"), modelKnown, "anthropic", "anthropic/claude-sonnet-5-5"},
		{"Vertex", modelMsg("Model: claude-opus-5-5@20261101"), modelKnown, "anthropic", "claude-opus-5-5@20261101"},
		{"[1m]", modelMsg("Model: claude-opus-5-5[1m]"), modelKnown, "anthropic", "claude-opus-5-5[1m]"},
		{"uppercase is lowercased", modelMsg("Model: Claude-Opus-5-5"), modelKnown, "anthropic", "claude-opus-5-5"},
		{"with other trailers", modelMsg("Model: gpt-5", "Co-Authored-By: x <x@example.com>"), modelKnown, "openai", "gpt-5"},
		{"two trailers", modelMsg("Model: gpt-5", "Model: gpt-5"), modelUnknown, "", ""},
		{"a bad character", modelMsg("Model: gpt 5!"), modelUnknown, "", ""},
		{"none", modelMsg("Co-Authored-By: x <x@example.com>"), modelUnknown, "", ""},
		{"a Model: line in the body", "subject\n\nModel: gpt-5 was used here\nand more prose\n", modelUnknown, "", ""},
	}
	for _, c := range cases {
		m := declaredModel(c.body, tb)
		if m.State != c.state || m.Family != c.family || m.idList() != c.ids {
			t.Errorf("%s: %+v, want %s %s %s", c.name, m, c.state, c.family, c.ids)
		}
	}
	if _, _, cfg, att := modelTrailer(modelMsg("Model: gpt-5", "Model-Config: sha256:ab", "Model-Attestation: none")); cfg != "sha256:ab" || att != "none" {
		t.Errorf("config and attestation: %q %q", cfg, att)
	}
}

// CLI-INV-176: prefixes, the vendor segment, aliases by last part, the alias family, mixed families.
func TestModelNormalize(t *testing.T) {
	tb, err := buildModelTable(map[string][]string{"alias": {"my-router"}})
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct{ in, state, family string }{
		{"claude-opus-5-5", modelKnown, "anthropic"},
		{"claude.opus", modelKnown, "anthropic"},
		{"claudette", modelUnknown, ""}, // neutral: not a `-` or `.` continuation
		{"vendor/x/gpt-5", modelKnown, "openai"},
		{"o3", modelKnown, "openai"},
		{"o3-mini", modelKnown, "openai"},
		{"claude-sonnet-latest", modelUnknown, ""},
		{"gpt.latest", modelUnknown, ""},
		{"gemini@auto", modelUnknown, ""},
		{"gemini:default", modelUnknown, ""},
		{"gemini-2-preview", modelUnknown, ""},
		{"gemini-2-previewed", modelKnown, "google"}, // neutral: the last part is not an alias word
		{"my-router", modelUnknown, ""},
		{"claude-opus-5-5,gpt-5", modelUnknown, ""},
		{"llama-4", modelUnknown, ""},
	}
	for _, c := range cases {
		m := modelOf(c.in, tb, true)
		if m.State != c.state || m.Family != c.family {
			t.Errorf("%s: %+v, want %s %s", c.in, m, c.state, c.family)
		}
	}
	if m := modelOf("my-router", builtinModelTable(), true); m.State != modelUnknown || !strings.Contains(m.Why, "matches no model family") {
		t.Errorf("calibration: without the alias entry it is merely unmatched: %+v", m)
	}
	if m := modelOf("my-router", tb, true); !strings.Contains(m.Why, "alias") {
		t.Errorf("the alias entry: %+v", m)
	}
}

// CLI-INV-176: the repository's model_families.
func TestFamilyMap(t *testing.T) {
	tb, err := buildModelTable(map[string][]string{"bedrock-claude": {"anthropic.claude"}, "openai": {"gpt", "o3"}})
	if err != nil {
		t.Fatal(err)
	}
	if m := modelOf("anthropic.claude-opus-5-5", tb, true); m.Family != "bedrock-claude" {
		t.Errorf("an added family: %+v", m)
	}
	if m := modelOf("o4-mini", tb, true); m.State != modelUnknown {
		t.Errorf("replaced prefixes: o4 is no longer openai's: %+v", m)
	}
	if m := modelOf("gpt-5", tb, true); m.Family != "openai" {
		t.Errorf("replaced prefixes keep gpt: %+v", m)
	}
	if fam, _ := markerFamily("codex <codex@openai.com>"); fam != "openai" {
		t.Errorf("markers are kept: %q", fam)
	}
	for _, bad := range []map[string][]string{
		{"a": {"foo"}, "b": {"foo-bar"}}, // overlap
		{"mine": {"claude-opus"}},        // a built-in prefix moved to another family
		{"openai": {"claude-x"}},         // likewise, through a replaced family
		{"Bad": {"x"}},                   // a malformed family name
		{"x": {}},                        // an empty list
	} {
		if _, err := buildModelTable(bad); err == nil {
			t.Errorf("accepted %v", bad)
		}
	}
	if _, err := buildModelTable(map[string][]string{"alias": {"claude"}}); err != nil {
		t.Errorf("an alias equal to a built-in prefix is allowed: %v", err)
	}
	p := `{"schema":"proofbound.fast-lane.v1","verifiers":[{"key":"fl-gpt","model_family":"alias","command":["stub"]}],"agents":[],"workflow":".github/workflows/x.yml","earn_after":2,"sample_percent":10}`
	if _, err := parseFastLanePolicy([]byte(p)); err == nil || !strings.Contains(err.Error(), "alias") {
		t.Errorf("alias as a verifier's model_family: %v", err)
	}
	p2 := strings.Replace(p, `"alias"`, `"bedrock-claude"`, 1)
	if _, err := parseFastLanePolicy([]byte(p2)); err == nil || !strings.Contains(err.Error(), "bedrock-claude") {
		t.Errorf("an unknown family without model_families: %v", err)
	}
	p3 := strings.Replace(p2, `"earn_after"`, `"model_families":{"bedrock-claude":["anthropic.claude"]},"earn_after"`, 1)
	if _, err := parseFastLanePolicy([]byte(p3)); err != nil {
		t.Errorf("a declared family refused: %v", err)
	}
}

// modelPolicy is lanePolicy with model checks on.
func modelPolicy(earn, pct int) string {
	return strings.Replace(lanePolicy(earn, pct), `"earn_after"`, `"model_required":true,"earn_after"`, 1)
}

// agentModel is one change by ident signed by signer, declaring model ("" for no trailer).
func (f *laneFix) agentModel(ident, signer, model string) string {
	f.n++
	uiWrite(f.t, f.root, fmt.Sprintf("src/f%d.txt", f.n), fmt.Sprintf("%d\n", f.n))
	msg := fmt.Sprintf("change %d", f.n)
	if model != "" {
		msg += "\n\nModel: " + model
	}
	return f.commit(ident, signer, msg)
}

// policy commits a new fast-lane policy as a person.
func (f *laneFix) policy(p string) string {
	uiWrite(f.t, f.root, fastLanePath, p)
	return f.commit(lanePersonA, "", "policy")
}

// openedModel is an open ag-claude lane earned on two changes declaring model.
func (f *laneFix) openedModel(model string) {
	f.t.Helper()
	for i := 0; i < 2; i++ {
		f.keep(f.agentModel(laneClaude, "ag-claude", model))
	}
	if l := f.lane("ag-claude"); l.State != laneOpen {
		f.t.Fatalf("calibration: the lane did not open: %+v", l)
	}
}

// CLI-INV-177: event 7 closes the lane; only a known model of the declared family earns.
func TestLaneModelClose(t *testing.T) {
	t.Run("no Model: closes, and its review earns nothing", func(t *testing.T) {
		f := newLaneFix(t, modelPolicy(2, 10))
		f.openedModel("claude-opus-5-5")
		x := f.agentModel(laneClaude, "ag-claude", "claude-opus-5-5")
		wantLane(t, f.lane("ag-claude"), laneOpen, "") // neutral: a declared model changes nothing
		f.keep(x)
		y := f.agentModel(laneClaude, "ag-claude", "")
		wantLane(t, f.lane("ag-claude"), laneClosed, "declares no model")
		f.keep(y)
		wantLane(t, f.lane("ag-claude"), laneClosed, "0 so far")
		f.keep(f.agentModel(laneClaude, "ag-claude", "claude-opus-5-5"))
		f.keep(f.agentModel(laneClaude, "ag-claude", "claude-opus-5-5"))
		wantLane(t, f.lane("ag-claude"), laneOpen, "since it closed")
	})
	t.Run("another family closes", func(t *testing.T) {
		f := newLaneFix(t, modelPolicy(2, 10))
		f.openedModel("claude-opus-5-5")
		f.agentModel(laneClaude, "ag-claude", "gpt-5")
		wantLane(t, f.lane("ag-claude"), laneClosed, "not ag-claude's declared family anthropic")
	})
	t.Run("an alias closes", func(t *testing.T) {
		f := newLaneFix(t, modelPolicy(2, 10))
		f.openedModel("claude-opus-5-5")
		f.agentModel(laneClaude, "ag-claude", "claude-sonnet-latest")
		wantLane(t, f.lane("ag-claude"), laneClosed, "alias")
	})
	t.Run("a clean merge changes nothing; an evil one closes", func(t *testing.T) {
		f := newLaneFix(t, modelPolicy(2, 10))
		f.openedModel("claude-opus-5-5")
		uiGit(t, f.root, "checkout", "-q", "-b", "side", "HEAD~1")
		uiWrite(t, f.root, "side.txt", "side\n")
		f.commit(lanePersonB, "", "side")
		uiGit(t, f.root, "checkout", "-q", "main")
		sign := []string{"-c", "user.name=claude", "-c", "user.email=noreply@anthropic.com", "-c", "gpg.format=ssh", "-c", "user.signingkey=" + f.ssh["ag-claude"], "-c", "commit.gpgsign=true"}
		uiGit(t, f.root, append(sign, "merge", "-q", "--no-ff", "--no-edit", "side")...)
		wantLane(t, f.lane("ag-claude"), laneOpen, "")
		uiGit(t, f.root, "reset", "-q", "--hard", "HEAD^")
		uiGit(t, f.root, append(sign, "merge", "-q", "--no-ff", "--no-commit", "side")...)
		uiWrite(t, f.root, "evil.txt", "evil\n")
		uiGit(t, f.root, "add", "-A")
		uiGit(t, f.root, append(sign, "commit", "-q", "--no-verify", "-m", "merge side")...)
		wantLane(t, f.lane("ag-claude"), laneClosed, "declares no model")
	})
	t.Run("a revert without Model: closes", func(t *testing.T) {
		f := newLaneFix(t, modelPolicy(2, 10))
		f.openedModel("claude-opus-5-5")
		x := f.agentModel(laneClaude, "ag-claude", "claude-opus-5-5")
		uiGit(t, f.root, "-c", "user.name=claude", "-c", "user.email=noreply@anthropic.com", "-c", "gpg.format=ssh", "-c", "user.signingkey="+f.ssh["ag-claude"], "-c", "commit.gpgsign=true", "revert", "--no-edit", x)
		wantLane(t, f.lane("ag-claude"), laneClosed, "declares no model")
	})
	t.Run("an unsigned commit's trailer is never a lane's", func(t *testing.T) {
		f := newLaneFix(t, modelPolicy(2, 10))
		f.openedModel("claude-opus-5-5")
		f.agentModel(laneClaude, "", "gpt-5")
		if l := f.lane("ag-claude"); strings.Contains(l.Why, "declared family") || l.Model != "claude-opus-5-5" {
			t.Errorf("an unsigned commit counted: %+v", l)
		}
	})
	t.Run("Model-Config and Model-Attestation never change a lane", func(t *testing.T) {
		f := newLaneFix(t, modelPolicy(2, 10))
		f.openedModel("claude-opus-5-5")
		f.agentModel(laneClaude, "ag-claude", "claude-opus-5-5\nModel-Config: sha256:00\nModel-Attestation: nonsense")
		wantLane(t, f.lane("ag-claude"), laneOpen, "")
	})
}

// CLI-INV-176, CLI-INV-178: the opt-in point; legacy clearing only before it; off again is display.
func TestOptIn(t *testing.T) {
	f := newLaneFix(t, lanePolicy(2, 10))
	f.opened() // no Model: trailers before the opt-in: nothing closes
	f.keep(f.agentModel(laneClaude, "ag-claude", "claude-opus-5-5"))
	l := f.lane("ag-claude")
	wantLane(t, l, laneOpen, "")
	if l.ModelState != scopeBefore || !strings.Contains(laneModelWords(l), "before declarations") {
		t.Errorf("before the opt-in: %+v %q", l, laneModelWords(l))
	}
	on := f.policy(modelPolicy(2, 10))
	f.agentModel(laneClaude, "ag-claude", "claude-opus-5-5")
	l = f.lane("ag-claude")
	wantLane(t, l, laneOpen, "")
	if len(l.Pending) != 0 {
		t.Errorf("legacy clearing: claude-opus-5-5 was reviewed before the opt-in, so it is not pending: %+v", l.Pending)
	}
	off := f.policy(lanePolicy(2, 10))
	f.agentModel(laneClaude, "ag-claude", "")
	l = f.lane("ag-claude")
	wantLane(t, l, laneOpen, "")
	if w := laneModelWords(l); !strings.Contains(w, "off since "+off[:12]) {
		t.Errorf("off: %q", w)
	}
	// Reviewed while off, then on again: the new ID is not cleared by the off-time review.
	f.keep(f.agentModel(laneClaude, "ag-claude", "claude-opus-5-6"))
	f.policy(modelPolicy(2, 10))
	f.agentModel(laneClaude, "ag-claude", "claude-opus-5-6")
	l = f.lane("ag-claude")
	if len(l.Pending) != 1 || l.Pending[0].ID != "claude-opus-5-6" {
		t.Errorf("toggling cleared an ID: %+v", l.Pending)
	}
	f.agentModel(laneClaude, "ag-claude", "")
	wantLane(t, f.lane("ag-claude"), laneClosed, "declares no model")
	_ = on
}

// CLI-INV-177 (r1 M7): a person re-declares the key's family; the lane closes at that policy commit
// and the earlier seals are not flagged.
func TestFamilyRedeclare(t *testing.T) {
	f := newLaneFix(t, modelPolicy(2, 0))
	f.openedModel("claude-opus-5-5")
	x := f.agentModel(laneClaude, "ag-claude", "claude-opus-5-5")
	f.seal(x, "ag-claude")
	f.policy(strings.Replace(modelPolicy(2, 0), `{"key":"ag-claude","model_family":"anthropic"}`, `{"key":"ag-claude","model_family":"openai"}`, 1))
	f.agentModel(laneClaude, "ag-claude", "gpt-5")
	l := f.lane("ag-claude")
	wantLane(t, l, laneClosed, "re-declared ag-claude as openai")
	for _, s := range l.Seals {
		if s.Flagged {
			t.Errorf("an earlier seal was flagged: %+v", s)
		}
	}
	f.keep(f.agentModel(laneClaude, "ag-claude", "gpt-5"))
	f.keep(f.agentModel(laneClaude, "ag-claude", "gpt-5"))
	wantLane(t, f.lane("ag-claude"), laneOpen, "")
}

// CLI-INV-178: a new ID keeps the lane open and forces its unit until person checks on 2 distinct
// changes clear it.
func TestProbation(t *testing.T) {
	f := newLaneFix(t, modelPolicy(2, 0))
	f.openedModel("claude-opus-5-5")
	x := f.agentModel(laneClaude, "ag-claude", "claude-opus-5-6")
	l := f.lane("ag-claude")
	wantLane(t, l, laneOpen, "")
	if len(l.Pending) != 1 || l.Pending[0].ID != "claude-opus-5-6" || l.Pending[0].Checks != 0 {
		t.Fatalf("pending: %+v", l.Pending)
	}
	rep := f.lanes(nil)
	field := probationField(rep, flUnit{Commits: []string{x}, Agents: []string{"ag-claude"}})
	if field != `[{"agent":"ag-claude","ids":["claude-opus-5-6"]}]` || !probationForced(field) {
		t.Errorf("probation field: %s", field)
	}
	if err := p12Selected(map[string]string{"probation": field}, nil, errNotSelected); err != nil {
		t.Errorf("a non-empty probation is a spot check at sample_percent 0: %v", err)
	}
	if err := p12Selected(map[string]string{"probation": "[]", "verifier_state": verifierNormal}, nil, errNotSelected); !errors.Is(err, errNotSelected) {
		t.Errorf("neutral: an empty probation selects nothing: %v", err)
	}
	// An older cleared ID never forces a unit (alternating).
	y := f.agentModel(laneClaude, "ag-claude", "claude-opus-5-5")
	if fy := probationField(f.lanes(nil), flUnit{Commits: []string{y}, Agents: []string{"ag-claude"}}); fy != "[]" {
		t.Errorf("a cleared ID forced a unit (also: an abandoned pending ID): %s", fy)
	}
	// Two reviewers on one change count once; a second change clears.
	f.keep(x)
	f.verdict(x, "ACCEPTABLE", "carol", "carol")
	if l := f.lane("ag-claude"); len(l.Pending) != 1 || l.Pending[0].Checks != 1 {
		t.Errorf("two reviewers on one change: %+v", l.Pending)
	}
	f.keep(f.agentModel(laneClaude, "ag-claude", "claude-opus-5-6"))
	if l := f.lane("ag-claude"); len(l.Pending) != 0 {
		t.Errorf("not cleared after 2 changes: %+v", l.Pending)
	}
}

// CLI-INV-180: the lane's model words.
func TestModelWords(t *testing.T) {
	l := agentLane{Model: "claude-opus-5-5", ModelState: modelKnown, ModelSource: "declared", Pending: []pendingID{{ID: "claude-opus-5-6", Checks: 1}}}
	if w := laneModelWords(l); w != "model: claude-opus-5-5, declared; pending: claude-opus-5-6 (1 of 2 changes)" {
		t.Errorf("%q", w)
	}
	if w := spotCheckWhy(laneSeal{Probation: `[{"agent":"ag-claude","ids":["claude-opus-5-6"]}]`}); w != " (new model: ag-claude on claude-opus-5-6)" {
		t.Errorf("%q", w)
	}
	if w := spotCheckWhy(laneSeal{Probation: "[]", VerifierState: verifierStrict, Verifier: "fl-gpt"}); w != " (new verifier fl-gpt)" {
		t.Errorf("%q", w)
	}
	if w := spotCheckWhy(laneSeal{Probation: "[]", VerifierState: verifierNormal}); w != "" {
		t.Errorf("neutral: %q", w)
	}
}

// CLI-INV-179: the verifier's state from its cleared IDs and carries (§4), every branch.
func TestVerifierDecide(t *testing.T) {
	cl := map[string]bool{"gpt-5": true}
	cases := []struct {
		name    string
		cleared map[string]bool
		carry   map[string]int
		ids     []string
		pct     int
		want    string
	}{
		{"no cleared ID: strict", map[string]bool{}, nil, []string{"gpt-5"}, 10, verifierStrict},
		{"strict whatever it reports", map[string]bool{}, map[string]int{"gpt-5": 9}, []string{"gpt-5"}, 10, verifierStrict},
		{"cleared: normal", cl, nil, []string{"gpt-5"}, 10, verifierNormal},
		{"an ID switch at strict's end: probation, never normal", cl, nil, []string{"gpt-5.1"}, 10, verifierForced},
		{"carried once: still forced", cl, map[string]int{"gpt-5.1": 1}, []string{"gpt-5.1"}, 10, verifierForced},
		{"carried twice: the doubled threshold", cl, map[string]int{"gpt-5.1": 2}, []string{"gpt-5.1"}, 10, "probation:2000"},
		{"the threshold caps at everything", cl, map[string]int{"gpt-5.1": 2}, []string{"gpt-5.1"}, 60, "probation:10000"},
		{"sample_percent 0: forced throughout", cl, map[string]int{"gpt-5.1": 7}, []string{"gpt-5.1"}, 0, verifierForced},
		{"one uncleared ID of two", cl, map[string]int{"gpt-5.1": 3}, []string{"gpt-5", "gpt-5.1"}, 10, "probation:2000"},
	}
	for _, c := range cases {
		if got, _ := verifierDecide(c.cleared, c.carry, c.ids, c.pct); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

// CLI-INV-179: per-ID clearing by the latest earn_after checks.
func TestIDCleared(t *testing.T) {
	at := func(pos int, agrees bool) verifierCheck { return verifierCheck{landed: laneOrder{Pos: pos}, agrees: agrees} }
	cases := []struct {
		name string
		cs   []verifierCheck
		want bool
	}{
		{"two agreeing", []verifierCheck{at(1, true), at(2, true)}, true},
		{"one is not enough", []verifierCheck{at(1, true)}, false},
		{"a disagreement keeps it until two fresh agreeing ones", []verifierCheck{at(1, true), at(2, false), at(3, true)}, false},
		{"two fresh agreeing ones after it", []verifierCheck{at(1, true), at(2, false), at(3, true), at(4, true)}, true},
		{"order is by landing, not by list", []verifierCheck{at(4, false), at(1, true), at(2, true)}, false},
	}
	for _, c := range cases {
		if got := idCleared(c.cs, 2); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

// sealUnit commits an FL record by fl-gpt for a unit of commits (tip last) naming agents, with extra
// signed fields (P12's probation and verifier_state).
func (f *laneFix) sealUnit(commits, agents []string, extra map[string]string) string {
	f.t.Helper()
	key := f.keys["fl-gpt"]
	ids := []string{"REQ-lane#FR-001"}
	sig := ed25519.Sign(key, sampleMessage(agents, "CI-lane", ids))
	str := func(v any) string {
		raw, err := canonicalJSON(v)
		if err != nil {
			f.t.Fatal(err)
		}
		return string(raw)
	}
	x := commits[len(commits)-1]
	p := strings.TrimSpace(uiGit(f.t, f.root, "rev-parse", commits[0]+"^1"))
	fields := map[string]any{"schema": fastLaneRecordSchema, "commit": x, "commits": str(commits), "from": p, "base": p, "runs": str(map[string]string{}),
		"workflow": ".github/workflows/proofbound-fast-lane.yml", "workflow_blob": "", "by": "fl-gpt", "at": "2026-12-07T00:00:00Z", "family": "openai", "model": "gpt-5",
		"command": str([]string{"stub"}), "session": "", "records": str(map[string]string{}), "verdicts": str([]string{}), "answers": str(agentReply{Summary: "ok", Overall: "ready", Answers: []agentItem{}}),
		"agents": str(agents), "samples": str([]flSample{{Intent: "CI-lane", Obligations: ids, Signature: hex.EncodeToString(sig)}}), "facts": str([]string{"fact"}),
		"key": pbwarranty.Fingerprint(key.Public().(ed25519.PublicKey))}
	for k, v := range extra {
		fields[k] = v
	}
	rec, err := signRecord(fields, key)
	if err != nil {
		f.t.Fatal(err)
	}
	uiWrite(f.t, f.root, fastLaneRecordPath(x), string(rec))
	return f.commit(lanePersonA, "", "fast lane "+x[:12])
}

// CLI-INV-178: what counts as a person check that clears an agent's ID, and the forced spot checks.
func TestProbationChecks(t *testing.T) {
	t.Run("a co-author's check does not count", func(t *testing.T) {
		f := newLaneFix(t, modelPolicy(2, 0))
		f.openedModel("claude-opus-5-5")
		x := f.agentModel(laneClaude, "ag-claude", "claude-opus-5-6\nCo-authored-by: bob <bob@example.com>")
		f.keep(x) // bob co-authored it
		if l := f.lane("ag-claude"); len(l.Pending) != 1 || l.Pending[0].Checks != 0 {
			t.Errorf("a co-author's check counted: %+v", l.Pending)
		}
		f.verdict(x, "ACCEPTABLE", "carol", "carol")
		if l := f.lane("ag-claude"); len(l.Pending) != 1 || l.Pending[0].Checks != 1 {
			t.Errorf("calibration: an independent check did not count: %+v", l.Pending)
		}
	})
	t.Run("one verdict on a multi-commit unit counts once", func(t *testing.T) {
		f := newLaneFix(t, modelPolicy(2, 0))
		f.openedModel("claude-opus-5-5")
		a := f.agentModel(laneClaude, "ag-claude", "claude-opus-5-6")
		b := f.agentModel(laneClaude, "ag-claude", "claude-opus-5-6")
		f.sealUnit([]string{a, b}, []string{"ag-claude"}, nil)
		f.verdict(b, "ACCEPTABLE", "carol", "carol")
		if l := f.lane("ag-claude"); len(l.Pending) != 1 || l.Pending[0].Checks != 1 {
			t.Errorf("a unit's two commits counted twice: %+v", l.Pending)
		}
	})
	t.Run("two branches merged in either order end the same", func(t *testing.T) {
		pending := func(first, second string) []pendingID {
			f := newLaneFix(t, modelPolicy(2, 0))
			f.openedModel("claude-opus-5-5")
			start := strings.TrimSpace(uiGit(t, f.root, "rev-parse", "HEAD"))
			tips := map[string]string{}
			for _, br := range []string{"b6", "b7"} {
				uiGit(t, f.root, "checkout", "-q", "-b", br, start)
				x := f.agentModel(laneClaude, "ag-claude", "claude-opus-5-"+br[1:])
				tips[br] = f.keep(x)
			}
			uiGit(t, f.root, "checkout", "-q", "main")
			for _, br := range []string{first, second} {
				uiGit(t, f.root, "-c", "user.name=alice", "-c", "user.email=alice@example.com", "-c", "commit.gpgsign=false", "merge", "-q", "--no-ff", "--no-edit", tips[br])
			}
			return f.lane("ag-claude").Pending
		}
		one, two := pending("b6", "b7"), pending("b7", "b6")
		if fmt.Sprint(one) != fmt.Sprint(two) || len(one) != 2 || one[0].Checks != 1 {
			t.Errorf("merge order changed the result: %+v vs %+v", one, two)
		}
	})
	t.Run("two unchecked forced spot checks pause the lane", func(t *testing.T) {
		f := newLaneFix(t, modelPolicy(2, 0))
		f.openedModel("claude-opus-5-5")
		forced := map[string]string{"probation": `[{"agent":"ag-claude","ids":["claude-opus-5-6"]}]`, "verifier_state": verifierNormal}
		x1 := f.agentModel(laneClaude, "ag-claude", "claude-opus-5-6")
		f.sealUnit([]string{x1}, []string{"ag-claude"}, forced)
		wantLane(t, f.lane("ag-claude"), laneOpen, "")
		x2 := f.agentModel(laneClaude, "ag-claude", "claude-opus-5-6")
		f.sealUnit([]string{x2}, []string{"ag-claude"}, forced)
		wantLane(t, f.lane("ag-claude"), lanePaused, "2 spot checks")
		g := newLaneFix(t, modelPolicy(2, 0))
		g.openedModel("claude-opus-5-5")
		plain := map[string]string{"probation": "[]", "verifier_state": verifierNormal}
		for i := 0; i < 2; i++ {
			y := g.agentModel(laneClaude, "ag-claude", "claude-opus-5-5")
			g.sealUnit([]string{y}, []string{"ag-claude"}, plain)
		}
		wantLane(t, g.lane("ag-claude"), laneOpen, "") // neutral: unforced seals at 0% are no spot checks
	})
	t.Run("a later policy edit does not change a past seal's selection", func(t *testing.T) {
		f := newLaneFix(t, modelPolicy(2, 0))
		f.openedModel("claude-opus-5-5")
		x := f.agentModel(laneClaude, "ag-claude", "claude-opus-5-5")
		f.sealUnit([]string{x}, []string{"ag-claude"}, map[string]string{"probation": "[]", "verifier_state": verifierForced})
		before := f.lane("ag-claude").Seals[0].Selected
		f.policy(lanePolicy(2, 0)) // model checks off afterwards
		if after := f.lane("ag-claude").Seals[0].Selected; !before || !after {
			t.Errorf("selection: before %v, after %v", before, after)
		}
	})
}

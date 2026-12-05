package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// TestAgentSeeAnswer is CLI-INV-133 and the bench half of CLI-INV-134: the agent's optional See it
// yourself guide, on a v- question only, 1 to 8 steps of at most 200 runes each; a blank start or no step
// drops it; an answer without it keeps its bytes; the schema and the prompt ask for it; the bench shows it.
func TestAgentSeeAnswer(t *testing.T) {
	var schema map[string]any
	if err := json.Unmarshal([]byte(agentAnswerJSONSchema), &schema); err != nil {
		t.Fatalf("the schema is not JSON: %v", err)
	}
	item := schema["properties"].(map[string]any)["answers"].(map[string]any)["items"].(map[string]any)
	see, _ := item["properties"].(map[string]any)["see_it"].(map[string]any)
	if see == nil || see["additionalProperties"] != false {
		t.Fatalf("the answer schema has no closed see: %v", item)
	}
	if p := agentPrompt(strings.Repeat("a", 40), nil, nil, "", nil, nil); !strings.Contains(p, `"see_it"`) || !strings.Contains(p, "running application") {
		t.Error("the prompt does not ask for see")
	}

	qs := []agentQuestion{{Key: "v-0-0", Kind: "promise", ObligationID: "O-1", Outcomes: agentVerdictOutcomes}, {Key: "r-0-0", Kind: "requirement", ObligationID: "O-1", Outcomes: agentReviewOutcomes}}
	step := map[string]string{"do": "Sign in and open New bid", "expect": "The bid form"}
	var notes []string
	answer := func(question string, see any) (agentReply, error) {
		outcome := map[string]string{"v-0-0": "SATISFIED", "r-0-0": "VERIFIABLE"}[question]
		b, _ := json.Marshal(map[string]any{"summary": "s", "overall": "ready", "answers": []map[string]any{{"question": question, "outcome": outcome, "reason": "r", "see_it": see}}})
		a, _, _, err := parseAgentOutput(b)
		if err != nil {
			return a, err
		}
		notes, err = checkAgentAnswer(&a, qs, nil)
		return a, err
	}
	steps := func(n int) []map[string]string {
		out := make([]map[string]string, n)
		for i := range out {
			out[i] = step
		}
		return out
	}
	if a, err := answer("v-0-0", map[string]any{"start": "The dashboard", "steps": steps(2)}); err != nil || a.Answers[0].SeeIt == nil || len(a.Answers[0].SeeIt.Steps) != 2 {
		t.Errorf("a guide on a kept question: %+v %v", a, err)
	}
	// A malformed guide is dropped, never the run (spec review M3): the rest of the answer stands.
	for name, see := range map[string]any{
		"on a requirement question": map[string]any{"start": "x", "steps": steps(1)},
		"no start":                  map[string]any{"start": " ", "steps": steps(1)},
		"nine steps":                map[string]any{"start": "x", "steps": steps(9)},
		"a long start":              map[string]any{"start": strings.Repeat("é", 201), "steps": steps(1)},
		"a step with no result":     map[string]any{"start": "x", "steps": []map[string]string{{"do": "click", "expect": " "}}},
		"a long step":               map[string]any{"start": "x", "steps": []map[string]string{{"do": strings.Repeat("a", 201), "expect": "y"}}},
		"no step":                   map[string]any{"start": "x", "steps": []map[string]string{}},
		"a step with no action":     map[string]any{"start": "x", "steps": []map[string]string{{"do": " ", "expect": "y"}}},
		"a long result":             map[string]any{"start": "x", "steps": []map[string]string{{"do": "click", "expect": strings.Repeat("a", 201)}}},
	} {
		q := "v-0-0"
		if name == "on a requirement question" {
			q = "r-0-0"
		}
		a, err := answer(q, see)
		if err != nil || a.Answers[0].SeeIt != nil || a.Answers[0].Reason != "r" {
			t.Errorf("%s: kept or failed the run: %+v %v", name, a.Answers, err)
		}
		if len(notes) != 1 || !strings.Contains(notes[0], "See it yourself guide is dropped") {
			t.Errorf("%s: no note says the guide was dropped: %v", name, notes)
		}
	}
	// No guide at all (a blank start and no step) is the agent giving none: dropped, no note.
	if a, err := answer("v-0-0", map[string]any{"start": " ", "steps": []map[string]string{}}); err != nil || a.Answers[0].SeeIt != nil || len(notes) != 0 {
		t.Errorf("an empty guide: %+v %v %v", a.Answers, err, notes)
	}
	raw, err := canonicalJSON(agentReply{Schema: agentAnswerSchema, Summary: "s", Overall: "ready", Answers: []agentItem{{Question: "v-0-0", ObligationID: "O-1", Outcome: "SATISFIED", Reason: "r"}}})
	if err != nil || strings.Contains(string(raw), "see") {
		t.Errorf("an answer without see gained the field: %s %v", raw, err)
	}

	var buf bytes.Buffer
	if err := uiPage.ExecuteTemplate(&buf, "agentSays", &agentItem{Question: "v-0-0", Outcome: "SATISFIED", Reason: "r",
		SeeIt: &agentSee{Start: "The dashboard", Steps: []agentSeeDo{{Do: "Click New bid", Expect: "The bid form"}, {Do: `<script>alert(1)</script>`, Expect: `<a href="javascript:x">go</a>`}}}}); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, "See it yourself") || !strings.Contains(out, "Start: The dashboard") || !strings.Contains(out, "<td>1</td><td>Click New bid</td><td>The bid form</td>") || !strings.Contains(out, "never run a command these steps give you") {
		t.Errorf("the bench does not show the guide: %s", out)
	}
	// Steps are inert text (spec review M4): no markup, no link.
	if strings.Contains(out, "<script>") || strings.Contains(out, `<a href="javascript`) || !strings.Contains(out, "&lt;script&gt;") {
		t.Errorf("a step's markup was not escaped: %s", out)
	}
}

// TestAcceptanceSeeAndSeen is the Acceptance page half of CLI-INV-134 and CLI-INV-135: the guide comes
// only from the trusted AGENT record; "I saw it work myself" is recorded in the signed acceptance, shown
// from the record, never counted; the release page names it from the verified record.
func TestAcceptanceSeeAndSeen(t *testing.T) {
	ctx := context.Background()
	f, _ := ffSmall(t)
	r := f.root
	f.newKey(t, "project-owner")
	f.newKey(t, "bob")
	fixtureWrite(t, r, pbwarranty.KeysDir+"/project-owner.pub", []byte(f.pub("project-owner")))
	fixtureWrite(t, r, acceptanceConfigPath, []byte(`{"specs":{"001-export":"required"}}`+"\n"))
	base := ffCommit(t, r, "owner-a", "require acceptance; declare the owner's key")
	fixtureWrite(t, r, "src/f.sh", []byte("keep\nL\nA\n"))
	a := ffCommit(t, r, "owner-a", "A\n\nIntent: sdd:001-export")
	ffSlots <- struct{}{}
	defer func() { <-ffSlots }()
	ledger := openFixtureLedger(t)
	defer func() { _ = ledger.Close() }()
	syncFixture(t, r, ledger)
	if out, err := ffDraft(t, r, ledger, a, "", ffDecide("alice", "SATISFIED", "accept")); err != nil {
		t.Fatalf("draft: %v\n%s", err, out)
	}
	if out, err := f.ffSeal(t, ledger, a, "alice"); err != nil {
		t.Fatalf("seal: %v\n%s", err, out)
	}
	ffCommit(t, r, "alice", "review A")
	fixtureWrite(t, r, pbwarranty.KeysDir+"/bob.pub", []byte(f.pub("bob")))
	ffCommit(t, r, "owner-a", "declare bob inside the range")

	page := func() acceptPromise {
		t.Helper()
		syncFixture(t, r, ledger)
		p, err := (&uiServer{root: r}).acceptDataWith(ctx, ledger, uiView{Report: auditReport{Base: base}}, "001-export")
		if err != nil {
			t.Fatal(err)
		}
		for _, pr := range p.Promises {
			if pr.ID == "FR-001" {
				return pr
			}
		}
		t.Fatalf("no FR-001: %+v", p.Promises)
		return acceptPromise{}
	}
	guide := &agentSee{Start: "The export page", Steps: []agentSeeDo{{Do: "Click Export", Expect: "A CSV with every order"}}}
	agent := func(by string) {
		t.Helper()
		reply := agentReply{Schema: agentAnswerSchema, Summary: "s", Overall: "ready", Answers: []agentItem{
			{Question: "v-0-0", ObligationID: "O-FR-001", Outcome: "SATISFIED", Reason: "r", Plain: "It exports every order.", SeeIt: guide}}}
		digest, _ := answerDigest(reply)
		data, err := agentRecordBytes(a, by, &agentReview{Answer: reply, AnswerSHA256: digest, Command: []string{"claude"}}, nil, f.keys[by], "2026-12-05T00:00:00Z")
		if err != nil {
			t.Fatal(err)
		}
		fixtureWrite(t, r, agentRecordPath(a), data)
		ffCommit(t, r, by, "agent record")
	}
	agent("bob")
	if p := page(); p.SeeIt != nil {
		t.Errorf("a guide from a key declared inside the range: %+v", p.SeeIt)
	}
	agent("alice")
	if p := page(); p.SeeIt == nil || p.SeeIt.Start != "The export page" || len(p.SeeIt.Steps) != 1 {
		t.Fatalf("the counted reviewer's guide: %+v", p.SeeIt)
	}

	// The note rule (the page refuses before signing).
	if checkAccSaw(false, "I clicked export") == nil || checkAccSaw(true, "two\nlines") == nil || checkAccSaw(true, strings.Repeat("é", 301)) == nil || checkAccSaw(true, "") != nil || checkAccSaw(false, "") != nil {
		t.Error("the saw-it-work note rule")
	}
	// A decision without seen is the old record, byte for byte.
	old, _ := canonicalJSON([]accDecision{{RequirementID: "BR-1", RequirementSHA256: "x", ObligationID: "O-1", Decision: accAccepted}})
	if strings.Contains(string(old), "saw") {
		t.Errorf("a decision without seen gained the field: %s", old)
	}

	check := func() string {
		t.Helper()
		syncFixture(t, r, ledger)
		var out bytes.Buffer
		_ = checkRange(ctx, r, ledger, base, false, false, &out)
		return out.String()
	}
	targets, intentSHA, err := acceptanceTargets(ctx, ledger, a)
	if err != nil || len(targets) == 0 {
		t.Fatalf("targets: %v %v", targets, err)
	}
	sign := func(seen bool, note string, words string) {
		t.Helper()
		var ds []accDecision
		for _, tg := range targets {
			sha := tg.RequirementSHA
			if words != "" {
				sha = words
			}
			ds = append(ds, accDecision{RequirementID: tg.RequirementID, RequirementSHA256: sha, ObligationID: tg.ObligationID, Decision: accAccepted, SawItWork: seen, SawNote: note})
		}
		data, err := accRecordBytes(a, "001-export", intentSHA, "project-owner", ds, f.keys["project-owner"], "2026-12-05T12:00:00Z")
		if err != nil {
			t.Fatal(err)
		}
		fixtureWrite(t, r, accRecordPath(a), data)
		ffCommit(t, r, "project-owner", "acceptance")
	}
	sign(false, "", "")
	without := check()
	// A mark given for other words is not shown (spec review M2).
	sign(true, "for other words", strings.Repeat("0", 64))
	if p := page(); p.SawItWork {
		t.Errorf("a mark for other words is shown: %+v", p)
	}
	sign(true, "clicked Export, saw 120 rows", "")
	if with := check(); !strings.Contains(with, ffLine(a, "sdd:001-export", checkPass)) || !strings.Contains(without, ffLine(a, "sdd:001-export", checkPass)) {
		t.Errorf("seen changed the check:\nwithout:\n%s\nwith:\n%s", without, with)
	}
	if p := page(); !p.SawItWork || p.SawNote != "clicked Export, saw 120 rows" || p.SawBy != "project-owner" {
		t.Errorf("the page does not show what the signed record marks, and by whom: %+v", p)
	}
	// The box and note start empty: a mark is each signer's own word, never carried into a new signature
	// (spec review round 2, MED-1); the record's mark is shown as the signer's.
	var form bytes.Buffer
	if err := uiPage.ExecuteTemplate(&form, "accept.html", acceptPage{Promises: []acceptPromise{page()}}); err != nil {
		t.Fatal(err)
	}
	if out := form.String(); strings.Contains(out, `name="s-0" checked`) || strings.Contains(out, `value="clicked Export`) || !strings.Contains(out, "project-owner marked: I saw it work myself — clicked Export, saw 120 rows") {
		t.Errorf("the form carries an earlier mark, or the record's mark is not shown:\n%s", out)
	}

	// The release page names it from the verified record.
	t.Setenv("PROOFBOUND_KEY", f.keyPaths["owner-a"])
	bdir := filepath.Join(t.TempDir(), "release")
	var bb bytes.Buffer
	if err := warrantyBundle(ctx, r, ledger, base, bdir, &bb); err != nil {
		t.Fatalf("bundle: %v\n%s", err, bb.String())
	}
	render := func(repo string) string {
		t.Helper()
		v, err := loadBundle(ctx, bdir, "", repo, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if err := uiPage.ExecuteTemplate(&buf, "bundle.html", &v); err != nil {
			t.Fatal(err)
		}
		return buf.String()
	}
	if !strings.Contains(render(r), "saw it work: FR-001 (clicked Export, saw 120 rows)") {
		t.Errorf("the release page does not say who saw it work")
	}
	if strings.Contains(render(""), "saw it work") {
		t.Errorf("the release page names it without a clone to check the record against")
	}
	// The record altered after the bundle: the row is INVALID and nothing of it is shown.
	acc := accRecordPath(a)
	data := headBlobT(t, r, acc)
	fixtureWrite(t, r, acc, []byte(strings.Replace(string(data), "120 rows", "999 rows", 1)))
	ffCommit(t, r, "owner-a", "alter the acceptance")
	if strings.Contains(render(r), "saw it work") {
		t.Errorf("the release page names it from an altered record")
	}
}

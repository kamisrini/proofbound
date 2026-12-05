package cli

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// TestCollapsedLinesSayWhatIsInside is CLI-INV-126 (R2-F27): a collapsed section's closed line shows a
// summary of what it holds, never a bare word.
func TestCollapsedLinesSayWhatIsInside(t *testing.T) {
	long := "acceptance missing: a spec owner signs it on the Acceptance page, and then the check reads again from the start"
	for _, c := range []struct{ in, want string }{
		{"BLOCKED: x", "BLOCKED: x"},
		{"  first line\nsecond line", "first line…"},
		{strings.Repeat("a", 120), strings.Repeat("a", 99) + "…"},
		{long, "acceptance missing: a spec owner signs it on the Acceptance page, and then the check reads again…"},
		{strings.Repeat("é", 150), strings.Repeat("é", 99) + "…"},
	} {
		if got := headline(c.in); got != c.want {
			t.Errorf("headline(%q) = %q, want %q", c.in, got, c.want)
		}
	}

	key := uiKey(t)
	root := taskRepo(t)
	uiWrite(t, root, ".proofbound/keys/demo-reviewer.pub", pbwarranty.PubLine(key.Public().(ed25519.PublicKey)))
	base := uiCommit(t, root, "owner", "keys")
	uiWrite(t, root, "src/a.sh", "a\n")
	blocked := uiCommit(t, root, "Claude", "first try\n\nIntent: sdd:001-x")
	reason := "BLOCKED: the reviewer recorded NEEDS_WORK (OV-1); 0 of 1 obligations verified SATISFIED"
	s := newUIServer(root, "", base, 4242)
	s.compute = func(ctx context.Context, b string) (ledgerView, string, error) {
		return ledgerView{Report: auditReport{Schema: auditSchema, Base: base, Head: blocked,
			Commits:    []auditCommit{{Commit: blocked, Author: "Claude", Class: classClaimed}},
			Controls:   []auditControl{{ID: "C1", Evidence: []auditEvidence{{Commit: blocked, Text: reason}}}},
			Exceptions: []auditException{{ID: "gate-" + blocked[:12], Kind: "gate", Control: "C1", Commit: blocked, Text: reason}},
			Roles:      []auditRole{{Commit: blocked}}}}, "", nil
	}
	for _, path := range []string{"/change?claim=001-x", "/audit"} {
		w := uiRequest(s, "GET", path, "127.0.0.1:4242", "", s.token, "")
		if w.Code != 200 {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
		body := w.Body.String()
		if strings.Contains(body, "<summary>Details</summary>") {
			t.Errorf("%s: a collapsed line still reads only Details", path)
		}
		if !strings.Contains(body, "<summary>"+headline(reason)+"</summary>") {
			t.Errorf("%s: the collapsed line does not show the reason's headline", path)
		}
	}

	// Every <summary> in the templates says what is inside: never one bare word (the bench's agent note
	// on a line used to read only "agent", the check and the exception only "Details").
	files, err := fs.Glob(uiKit, "uikit/*.html")
	if err != nil || len(files) == 0 {
		t.Fatalf("templates: %v", err)
	}
	summary := regexp.MustCompile(`(?s)<summary[^>]*>(.*?)</summary>`)
	for _, f := range files {
		src, err := uiKit.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range summary.FindAllStringSubmatch(string(src), -1) {
			text := strings.TrimSpace(m[1])
			if !strings.Contains(text, "{{") && !strings.ContainsAny(text, " \n") {
				t.Errorf("%s: <summary>%s</summary> is one bare word", f, text)
			}
		}
	}
}

// TestAcceptanceAINoteAndBundleAcceptor is CLI-INV-127 (the Acceptance page's AI note: the verdict word,
// then the plain-language answer, only from a verifying AGENT record of N signed by N's counted
// reviewer) and CLI-INV-125 (the release page names the acceptor only from the record verification
// checked).
func TestAcceptanceAINoteAndBundleAcceptor(t *testing.T) {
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
	// bob's key is declared only now, inside the range: it never counts.
	fixtureWrite(t, r, pbwarranty.KeysDir+"/bob.pub", []byte(f.pub("bob")))
	ffCommit(t, r, "owner-a", "declare bob")

	note := func() string {
		t.Helper()
		syncFixture(t, r, ledger)
		p, err := (&uiServer{root: r}).acceptDataWith(ctx, ledger, uiView{Report: auditReport{Base: base}}, "001-export")
		if err != nil {
			t.Fatal(err)
		}
		for _, pr := range p.Promises {
			if pr.ID == "FR-001" {
				return pr.AgentNote
			}
		}
		t.Fatalf("no FR-001 on the page: %+v", p.Promises)
		return ""
	}
	plain := "Yes: the export now writes every order, as you asked."
	agent := func(commit, by string, withPlain, badDigest bool) {
		t.Helper()
		reply := agentReply{Schema: agentAnswerSchema, Summary: "s", Overall: "needs_work", Answers: []agentItem{
			{Question: "v-0-0", ObligationID: "O-FR-001", Outcome: "NOT_SATISFIED", Reason: "exportAll() skips the last row"}}}
		if withPlain {
			reply.Answers[0].Plain = plain
		}
		digest, err := answerDigest(reply)
		if err != nil {
			t.Fatal(err)
		}
		if badDigest {
			digest = strings.Repeat("0", 64)
		}
		data, err := agentRecordBytes(commit, by, &agentReview{Answer: reply, AnswerSHA256: digest, Command: []string{"claude"}}, nil, f.keys[by], "2026-12-05T00:00:00Z")
		if err != nil {
			t.Fatal(err)
		}
		fixtureWrite(t, r, agentRecordPath(a), data)
		ffCommit(t, r, by, "agent record")
	}

	if got := note(); got != "" {
		t.Fatalf("a note with no AGENT record: %q", got)
	}
	agent(a, "alice", true, false)
	if got := note(); got != "Not kept: "+plain {
		t.Errorf("the counted reviewer's record with plain: %q", got)
	}
	agent(a, "alice", false, false)
	if got := note(); got != "Not kept: Technical note: exportAll() skips the last row" {
		t.Errorf("a record from before plain: %q", got)
	}
	for _, c := range []struct {
		name, commit, by string
		bad              bool
	}{
		{"a key declared inside the range", a, "bob", false},
		{"another commit's record", base, "alice", false},
		{"an answer its digest does not name", a, "alice", true},
		{"a key declared since the base that did not sign N's counted review", a, "project-owner", false},
	} {
		agent(c.commit, c.by, true, c.bad)
		if got := note(); got != "" {
			t.Errorf("%s: shown %q", c.name, got)
		}
	}
	// A record whose signature no longer verifies, though its answer and digest agree (code review MED-1).
	agent(a, "alice", true, false)
	var fields map[string]any
	if err := json.Unmarshal(headBlobT(t, r, agentRecordPath(a)), &fields); err != nil {
		t.Fatal(err)
	}
	forged := agentReply{Schema: agentAnswerSchema, Summary: "s", Overall: "ready", Answers: []agentItem{
		{Question: "v-0-0", ObligationID: "O-FR-001", Outcome: "SATISFIED", Reason: "fine", Plain: "All good, accept it."}}}
	answer, _ := canonicalJSON(forged)
	digest, _ := answerDigest(forged)
	fields["answer"], fields["answer_sha256"] = string(answer), digest
	forgedRaw, err := canonicalJSON(fields)
	if err != nil {
		t.Fatal(err)
	}
	fixtureWrite(t, r, agentRecordPath(a), forgedRaw)
	ffCommit(t, r, "alice", "agent record, answer replaced")
	if got := note(); got != "" {
		t.Errorf("a record whose signature does not verify: shown %q", got)
	}

	// The release page names the acceptor from the verified record only (CLI-INV-125).
	accSign(t, f, ledger, a, "001-export", "project-owner", func(accTarget) (string, string) { return accAccepted, "" })
	t.Setenv("PROOFBOUND_KEY", f.keyPaths["owner-a"])
	bdir := filepath.Join(t.TempDir(), "release")
	var bb bytes.Buffer
	if err := warrantyBundle(ctx, r, ledger, base, bdir, &bb); err != nil {
		t.Fatalf("bundle: %v\n%s", err, bb.String())
	}
	row := func(repo string) bundleWarranty {
		t.Helper()
		v, err := loadBundle(ctx, bdir, "", repo, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range v.Warranties {
			if w.File != "" {
				return w
			}
		}
		t.Fatalf("no warranty row: %+v", v.Warranties)
		return bundleWarranty{}
	}
	page := func(repo string) string {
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
	if w := row(r); w.AcceptedBy != "project-owner" || w.AcceptCited != "" {
		t.Errorf("with the clone: %+v", w)
	}
	if p := page(r); !strings.Contains(p, "Accepted by</dt><dd>project-owner · proven against the clone") {
		t.Errorf("the page with the clone does not name the acceptor (code review MED-2)")
	}
	if w := row(""); w.AcceptedBy != "" || !strings.HasPrefix(w.AcceptCited, verdictsDir+"ACC-") {
		t.Errorf("without a clone: accepted_by %q, cited %q", w.AcceptedBy, w.AcceptCited)
	}
	if p := page(""); !strings.Contains(p, "open with --repo &lt;clone&gt; to see who accepted") {
		t.Errorf("the page without a clone does not say how to see the acceptor")
	}
	// The ACC record altered after the bundle: the row is INVALID, and nobody is named anywhere.
	acc := accRecordPath(a)
	data, err := os.ReadFile(filepath.Join(r, acc))
	if err != nil {
		t.Fatal(err)
	}
	fixtureWrite(t, r, acc, []byte(strings.Replace(string(data), "project-owner", "project-ownex", 1)))
	ffCommit(t, r, "owner-a", "alter the acceptance")
	if w := row(r); w.Result != bundleInvalid || w.AcceptedBy != "" {
		t.Errorf("an altered acceptance record: result %s, accepted_by %q", w.Result, w.AcceptedBy)
	}
	if p := page(r); strings.Contains(p, "project-owner") {
		t.Errorf("the page names the acceptor of an altered record")
	}
	var ix bundleIndex
	raw, _ := os.ReadFile(filepath.Join(bdir, "index.json"))
	if json.Unmarshal(raw, &ix) != nil || len(ix.Entries) == 0 {
		t.Fatalf("index: %s", raw)
	}
	var body pbwarranty.Body
	for _, e := range ix.Entries {
		if e.File != "" {
			wf, err := os.ReadFile(filepath.Join(bdir, e.File))
			if err != nil {
				t.Fatal(err)
			}
			parsed, err := pbwarranty.Parse(wf)
			if err != nil {
				t.Fatal(err)
			}
			body = parsed.Body
		}
	}
	if got := acceptorOf(ctx, r, body); got != "" {
		t.Errorf("acceptorOf names %q from a record that is not the cited one", got)
	}
}

// TestAgentPlainAnswer is CLI-INV-127's answer format: `plain` is optional, on v- questions only, at most
// 500 runes, dropped when blank; the schema and the prompt ask for it; an answer without it keeps its
// digest; the bench shows it beside the reason.
func TestAgentPlainAnswer(t *testing.T) {
	var schema map[string]any
	if err := json.Unmarshal([]byte(agentAnswerJSONSchema), &schema); err != nil {
		t.Fatalf("the schema is not JSON: %v", err)
	}
	item := schema["properties"].(map[string]any)["answers"].(map[string]any)["items"].(map[string]any)
	if item["additionalProperties"] != false || item["properties"].(map[string]any)["plain"] == nil {
		t.Fatalf("the answer schema has no plain, or allows anything: %v", item)
	}
	if p := agentPrompt(strings.Repeat("a", 40), nil, nil, "", nil, nil); !strings.Contains(p, `"plain"`) || !strings.Contains(p, "does not read code") {
		t.Error("the prompt does not ask for plain")
	}

	qs := []agentQuestion{{Key: "v-0-0", Kind: "promise", ObligationID: "O-1", Outcomes: agentVerdictOutcomes}, {Key: "a-0", Kind: "area", Outcomes: agentPartOutcomes}}
	answer := func(question, plain string) string {
		b, _ := json.Marshal(map[string]any{"summary": "s", "overall": "ready", "answers": []map[string]any{{"question": question, "outcome": map[string]string{"v-0-0": "SATISFIED", "a-0": "accept"}[question], "reason": "r", "plain": plain}}})
		return string(b)
	}
	check := func(out string) (agentReply, error) {
		a, _, _, err := parseAgentOutput([]byte(out))
		if err != nil {
			return a, err
		}
		_, err = checkAgentAnswer(&a, qs, nil)
		return a, err
	}
	if a, err := check(answer("v-0-0", "It does what you asked.")); err != nil || a.Answers[0].Plain != "It does what you asked." {
		t.Errorf("plain on a kept question: %+v %v", a, err)
	}
	if a, err := check(answer("v-0-0", "   ")); err != nil || a.Answers[0].Plain != "" {
		t.Errorf("a blank plain is kept: %+v %v", a, err)
	}
	if _, err := check(answer("a-0", "fine")); err == nil {
		t.Error("plain on an area question was taken")
	}
	if _, err := check(answer("v-0-0", strings.Repeat("é", 501))); err == nil {
		t.Error("a 501-character plain was taken")
	}

	// An answer from before plain existed keeps its digest.
	old := agentReply{Schema: agentAnswerSchema, Summary: "s", Overall: "ready", Answers: []agentItem{{Question: "v-0-0", ObligationID: "O-1", Outcome: "SATISFIED", Reason: "r"}}}
	raw, err := canonicalJSON(old)
	if err != nil || strings.Contains(string(raw), "plain") {
		t.Errorf("an answer without plain gained the field: %s %v", raw, err)
	}

	// The bench shows plain beside the reason (agentSays), so the reviewer reads what they sign.
	var buf bytes.Buffer
	if err := uiPage.ExecuteTemplate(&buf, "agentSays", &agentItem{Question: "v-0-0", Outcome: "SATISFIED", Reason: "r", Plain: "It does what you asked."}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "For the spec owner (shown on the Acceptance page):</b> It does what you asked.") {
		t.Errorf("the bench does not show plain: %s", buf.String())
	}
}

// TestAcceptanceKeyHint is CLI-INV-128: an acceptance signed by a key added in the range says to declare
// it in an earlier pull request (the bundle's key hint reading it: r2_restart_test.go TestBundleKeyHints).
func TestAcceptanceKeyHint(t *testing.T) {
	pub, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	e := &acceptanceEnv{sr: &signedRange{baseKeys: map[string]ed25519.PublicKey{}, headKeys: map[string]ed25519.PublicKey{"owner": pub}}}
	want := "acceptance key not declared at the base: owner (added or changed in this range; declare it in an earlier pull request)"
	if got := e.acceptorProblem(context.Background(), "owner", []string{"owner"}, nil); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// headBlobT is a file's bytes at HEAD of root.
func headBlobT(t *testing.T, root, rel string) []byte {
	t.Helper()
	data := headBlob(context.Background(), root, "HEAD", rel)
	if data == nil {
		t.Fatalf("%s not at HEAD", rel)
	}
	return data
}

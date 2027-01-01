package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kamisrini/proofbound/kernel/internal/connector/intent/sdd"
	"github.com/kamisrini/proofbound/kernel/internal/jira"
)

// Promises from Jira (docs/plans/p18-jira-promises-spec.md §9), against a fake Jira: no network.

const ticketToken = "t0ken-never-shown"

type fakeTicket struct {
	movedTo, kind, parent, reporter string
	level                           int
	criteria                        []string // list items under "Acceptance criteria"; nil: no heading
	description                     string   // a whole structured description instead
	comments                        []fakeComment
}

type fakeComment struct{ id, author, text string }

type fakeJira struct {
	t       *testing.T
	tickets map[string]*fakeTicket
	hosts   []string
	status  int // answered to everything when not 0
}

func text(s string) string {
	q, _ := json.Marshal(s)
	return `{"type":"text","text":` + string(q) + `}`
}
func para(s string) string { return `{"type":"paragraph","content":[` + text(s) + `]}` }

func (f *fakeTicket) doc() string {
	if f.description != "" {
		return f.description
	}
	body := para("Some background.")
	if f.criteria != nil {
		var items []string
		for _, c := range f.criteria {
			items = append(items, `{"type":"listItem","content":[`+para(c)+`]}`)
		}
		body += `,{"type":"heading","attrs":{"level":2},"content":[` + text("Acceptance criteria") + `]},{"type":"bulletList","content":[` + strings.Join(items, ",") + `]}`
	}
	return `{"type":"doc","content":[` + body + `]}`
}

func (f *fakeJira) RoundTrip(r *http.Request) (*http.Response, error) {
	f.hosts = append(f.hosts, r.URL.Host)
	if _, pw, ok := r.BasicAuth(); !ok || pw != ticketToken {
		f.t.Error("a request without the login")
	}
	code, body := f.answer(r)
	return &http.Response{StatusCode: code, Header: http.Header{"Location": {"https://evil.example/"}}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

func (f *fakeJira) answer(r *http.Request) (int, string) {
	if f.status != 0 {
		return f.status, "{}"
	}
	issue := func(key string, k *fakeTicket) string {
		if k.movedTo != "" {
			key = k.movedTo
		}
		parent := ""
		if k.parent != "" {
			parent = `"parent":{"key":"` + k.parent + `"},`
		}
		return fmt.Sprintf(`{"key":%q,"fields":{%s"summary":"Summary of %s","updated":"2027-01-01T10:00:00.000+0000","issuetype":{"name":%q,"hierarchyLevel":%d},"reporter":{"displayName":%q},"description":%s}}`, key, parent, key, k.kind, k.level, k.reporter, k.doc())
	}
	p := strings.TrimPrefix(r.URL.Path, "/rest/api/3/")
	switch {
	case p == "field":
		return 200, `[{"id":"customfield_10042","name":"Acceptance Criteria"},{"id":"x","name":"Other"}]`
	case p == "search/jql":
		key := strings.Fields(r.URL.Query().Get("jql"))[2]
		var out []string
		for _, k := range []string{"SHOP-1", "SHOP-2", "SHOP-3", "SHOP-50", "SHOP-90"} {
			if x := f.tickets[k]; x != nil && x.parent == key {
				out = append(out, issue(k, x))
			}
		}
		return 200, `{"issues":[` + strings.Join(out, ",") + `]}`
	case strings.HasSuffix(p, "/comment"):
		k := f.tickets[strings.TrimSuffix(strings.TrimPrefix(p, "issue/"), "/comment")]
		var out []string
		for _, c := range k.comments {
			var lines []string
			for _, l := range strings.Split(c.text, "\n") {
				lines = append(lines, text(l))
			}
			out = append(out, fmt.Sprintf(`{"id":%q,"created":"2027-01-01","author":{"displayName":%q},"body":{"type":"doc","content":[{"type":"paragraph","content":[%s]}]}}`, c.id, c.author, strings.Join(lines, `,{"type":"hardBreak"},`)))
		}
		return 200, fmt.Sprintf(`{"total":%d,"comments":[%s]}`, len(out), strings.Join(out, ","))
	}
	key := strings.TrimPrefix(p, "issue/")
	if k := f.tickets[key]; k != nil {
		return 200, issue(key, k)
	}
	return 404, "{}"
}

// ticketFix is a repository set up for Jira, a fake Jira, and answers typed at a fake terminal.
type ticketFix struct {
	t      *testing.T
	root   string
	jira   *fakeJira
	tty    bool
	typed  io.Reader
	off    bool   // this test types its own answers to the off-limits question; otherwise they are `none`
	agent  string // the model's answer; "" means no model is installed
	argv   []string
	prompt string
}

func newTicketFix(t *testing.T, kit string) *ticketFix {
	t.Helper()
	f := &ticketFix{t: t, root: taskRepo(t), tty: true, jira: &fakeJira{t: t, tickets: map[string]*fakeTicket{}}}
	t.Setenv(envJiraSite, "shop.atlassian.net")
	t.Setenv(envJiraEmail, "ana@example.invalid")
	t.Setenv(envJiraToken, ticketToken)
	oldT, oldI, oldA, oldL := jiraTransport, ticketTerminal, agentRunner, agentLookPath
	t.Cleanup(func() { jiraTransport, ticketTerminal, agentRunner, agentLookPath = oldT, oldI, oldA, oldL })
	jiraTransport = f.jira
	ticketTerminal = func() (io.Reader, bool) { return f.typed, f.tty }
	agentLookPath = func(string) (string, error) {
		if f.agent == "" {
			return "", errors.New("not found")
		}
		return "/bin/x", nil
	}
	agentRunner = taggedRunner(f)
	if kit == sdd.Kit {
		f.must(initKit(context.Background(), f.root, kit, "dana", io.Discard))
	}
	f.must(initJira(context.Background(), f.root, "shop.atlassian.net", map[bool]string{true: "dana"}[kit != sdd.Kit], io.Discard))
	f.commit("dana", "set up")
	return f
}

func (f *ticketFix) must(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

// commit commits as a person would: what git ignores stays out.
func (f *ticketFix) commit(author, msg string) string {
	f.t.Helper()
	uiGit(f.t, f.root, "add", "-A")
	uiGit(f.t, f.root, "-c", "user.name="+author, "-c", "user.email="+author+"@example.com", "commit", "-q", "--no-verify", "--allow-empty", "-m", msg)
	return uiGit(f.t, f.root, "rev-parse", "HEAD")
}

// do runs a ticket command with these lines typed, and returns what was shown. Every answer must be used.
func (f *ticketFix) do(cmd string, typed ...string) (string, error) {
	f.t.Helper()
	args, ok := parseTicket(append([]string{"ticket"}, strings.Fields(cmd)...))
	if !ok {
		f.t.Fatalf("not a command: %s", cmd)
	}
	var out bytes.Buffer
	f.typed = &typist{lines: typed, out: &out, own: f.off}
	err := runTicket(context.Background(), f.root, "", args, &out)
	shown := out.String()
	if err != nil {
		shown += "\nERROR " + err.Error()
	}
	if strings.Contains(shown, ticketToken) || strings.Contains(f.prompt, ticketToken) || strings.Contains(f.prompt, "ana@") {
		f.t.Errorf("the login is shown or sent to the model:\n%s", shown)
	}
	return shown, err
}

// typist types one line at a time, as a person does after reading the prompt.
type typist struct {
	lines []string
	out   *bytes.Buffer
	own   bool
	// before runs as the person is about to type a line: what happens while a question is open.
	before func(next string)
}

func (p *typist) Read(b []byte) (int, error) {
	if !p.own && p.out != nil && strings.HasSuffix(strings.TrimSpace(p.out.String()), offPrompt) {
		return copy(b, "none\n"), nil
	}
	if len(p.lines) == 0 {
		return 0, io.EOF
	}
	if p.before != nil {
		p.before(p.lines[0])
	}
	n := copy(b, p.lines[0]+"\n")
	p.lines = p.lines[1:]
	return n, nil
}

// ok is do for a command that must work with exactly these answers.
func (f *ticketFix) ok(cmd string, typed ...string) string {
	f.t.Helper()
	out, err := f.do(cmd, typed...)
	if err != nil {
		f.t.Fatalf("%s: %v\n%s", cmd, err, out)
	}
	if left := f.typed.(*typist).lines; len(left) > 0 {
		f.t.Fatalf("%s did not ask for %q:\n%s", cmd, left, out)
	}
	return out
}

func (f *ticketFix) read(rel string) string {
	f.t.Helper()
	raw, err := os.ReadFile(filepath.Join(f.root, filepath.FromSlash(rel)))
	f.must(err)
	return string(raw)
}

// promises are the change's promises as the record would read them: "number words".
func (f *ticketFix) promises(change string) string {
	f.t.Helper()
	dir, _ := specFolder(f.root, change)
	ps, err := folderPromises(f.root, dir)
	f.must(err)
	var out []string
	for _, p := range ps {
		n, _ := ticketNumber(p)
		out = append(out, fmt.Sprint(n, " ", p.Statement))
	}
	return strings.Join(out, "|")
}

func wants(t *testing.T, got string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(got, p) {
			t.Errorf("no %q in:\n%s", p, got)
		}
	}
}

func lacks(t *testing.T, got string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if strings.Contains(got, p) {
			t.Errorf("unexpected %q in:\n%s", p, got)
		}
	}
}

func bothKits(t *testing.T, f func(t *testing.T, kit string)) {
	for _, kit := range []string{sdd.KitSpecKit, sdd.Kit} {
		t.Run(kit, func(t *testing.T) { f(t, kit) })
	}
}

func story(criteria ...string) *fakeTicket {
	return &fakeTicket{kind: "Story", reporter: "Rae", criteria: append([]string{}, criteria...)}
}

// §9.3, §4: criteria and no comment ask only confirm's one question; what is written is what sync reads.
func TestTicketToSpec(t *testing.T) {
	bothKits(t, func(t *testing.T, kit string) {
		f := newTicketFix(t, kit)
		f.jira.tickets["SHOP-1"] = story("Totals show tax", "An order of zero is refused")
		out := f.ok("import shop-1")
		wants(t, out, "Owner of its promises: dana", "reporter is Rae", "Totals show tax")
		if _, dir := os.Stat(filepath.Join(f.root, "specs", "shop-1")); dir == nil {
			t.Fatal("import wrote a spec")
		}
		out = f.ok("confirm SHOP-1", "y")
		wants(t, out, "2 new", "git add", "proofbound task start shop-1")
		if got := f.promises("shop-1"); got != "1 Totals show tax|2 An order of zero is refused" {
			t.Fatalf("promises = %q", got)
		}
		rec := f.read(".proofbound/tickets/shop-1.json")
		lacks(t, rec, "Totals", "Rae", "Summary", "background")
		wants(t, rec, `"from": "the ticket"`, textSHA("Totals show tax"))
		if !changeExists(f.root, "shop-1") {
			t.Fatal("task start would not find the change")
		}
		f.commit("dana", "promises")
		if _, err := f.do("confirm SHOP-1", "y"); err == nil {
			t.Fatal("confirmed twice")
		}
		// "n" and an empty answer write nothing.
		f.jira.tickets["SHOP-2"] = story("A")
		f.ok("import SHOP-2")
		if out := f.ok("confirm SHOP-2", "n"); !strings.Contains(out, "Nothing was written") {
			t.Fatal(out)
		}
		if _, err := f.do("confirm SHOP-2", "", ""); err == nil || changeExists(f.root, "shop-2") {
			t.Fatal("an empty answer counted as one")
		}
	})
}

// §9.2, CLI-INV-225: each hard shape reads back word for word or stops confirm with nothing written.
// The control writes the same words unflattened and must lose some.
func TestTicketReadsBack(t *testing.T) {
	code := `{"type":"codeBlock","content":[` + text("```\nan open fence\n- **FR-009**: a second promise") + `]}`
	li := func(in string) string { return `{"type":"listItem","content":[` + in + `]}` }
	hard := map[string]string{
		"steps":         para("Given a cart") + "," + para("When it is paid") + "," + para("Then a receipt is sent"),
		"nested":        `{"type":"bulletList","content":[` + li(para("Exports")+`,{"type":"bulletList","content":[`+li(para("CSV"))+","+li(para("PDF")+","+para("with totals"))+`]}`) + `]}`,
		"fence inside":  `{"type":"bulletList","content":[` + li(para("Shows")+","+code) + `]}`,
		"fence first":   `{"type":"bulletList","content":[` + li(code) + `]}`,
		"second marker": `{"type":"bulletList","content":[` + li(para("- **FR-009**: not a second promise")) + `]}`,
		"heading":       `{"type":"bulletList","content":[` + li(para("### Requirement: other")) + `]}`,
		"comment":       `{"type":"bulletList","content":[` + li(para("<!-- kept")) + `]}`,
	}
	bothKits(t, func(t *testing.T, kit string) {
		f := newTicketFix(t, kit)
		good := 0
		for name, body := range hard {
			f.jira.tickets["SHOP-1"] = &fakeTicket{kind: "Story", description: `{"type":"doc","content":[{"type":"heading","attrs":{"level":2},"content":[` + text("Acceptance criteria") + `]},` + body + `]}`}
			f.ok("import SHOP-1")
			d, err := readTicketDraft(f.root, "SHOP-1")
			f.must(err)
			want := d.Promises[0].Text
			if len(d.Promises) != 1 {
				t.Errorf("%s: %d promises", name, len(d.Promises))
			}
			if _, err := f.do("confirm SHOP-1", "y"); err == nil {
				good++
				if got := f.promises("shop-1"); got != "1 "+want {
					t.Errorf("%s: read back as %q, agreed %q", name, got, want)
				}
			} else if changeExists(f.root, "shop-1") {
				t.Errorf("%s: refused (%v), but files were written", name, err)
			}
			for _, p := range []string{"specs/shop-1", "openspec/changes/shop-1", ".proofbound/tickets/shop-1.json"} {
				f.must(os.RemoveAll(filepath.Join(f.root, filepath.FromSlash(p))))
			}
		}
		if good < 4 {
			t.Errorf("only %d of %d shapes can be imported", good, len(hard))
		}
		raw := []draftPromise{{ticketPromise: ticketPromise{Number: 1}, Text: "Given a cart\nWhen it is paid\n\nThen a receipt is sent"}}
		if readsBack(kit, ticketRegion(kit, ticketRecord{Key: "SHOP-1", Site: "x"}, raw, nil, ticketParts{}), raw) == nil {
			t.Error("the control, unflattened text, reads back whole: this test proves nothing")
		}
	})
	// Ten or more promises: the record sorts them as text, which must not stop the import (L6).
	f := newTicketFix(t, sdd.Kit)
	var many []string
	for i := 1; i <= 12; i++ {
		many = append(many, fmt.Sprint("Rule ", i))
	}
	f.jira.tickets["SHOP-1"] = story(many...)
	f.ok("import SHOP-1")
	f.ok("confirm SHOP-1", "y")
	if got := strings.Count(f.promises("shop-1"), "|"); got != 11 {
		t.Fatalf("%d promises", got+1)
	}
}

const suggestAnswer = `{"suggestions":[
 {"comment":"11","quote":"retries must not send two","promise":"A retried order is sent once","kind":"new"},
 {"comment":"12","quote":"zero means below one cent","promise":"An order below one cent is refused","kind":"changes","criterion":"c2","question":"Is one cent right?"},
 {"comment":"99","quote":"x","promise":"from nowhere","kind":"new"},
 {"comment":"13","quote":"words nobody wrote","promise":"misquoted","kind":"new"},
 {"comment":"13","quote":"looks fine","promise":"bad target","kind":"changes","criterion":"c9"}],
 "questions":[{"criterion":"c1","question":"Which tax?"}]}`

func commented() *fakeTicket {
	s := story("Totals show tax", "An order of zero is refused")
	s.comments = []fakeComment{
		{"11", "Secret Author", "Agreed: retries must not send two\nsee you"},
		{"12", "Bo", "zero means below one cent"},
		{"13", "Cy", "looks fine \x1b[2K\u202e"},
	}
	return s
}

// §9.3, §9.4, §9.10: suggestions need an answer; a bad one never reaches the person; the rest is counted.
func TestTicketSuggestions(t *testing.T) {
	bothKits(t, func(t *testing.T, kit string) {
		f := newTicketFix(t, kit)
		f.agent = suggestAnswer
		f.jira.tickets["SHOP-1"] = commented()
		out := f.ok("import SHOP-1", "y", "", "y", "u", "y")
		wants(t, out, `"claude" "-p"`, "at most $1.00", "Proofbound's default", "2 criteria and the text of 3 comment(s)",
			">>retries must not send two<<", "see you", "Secret Author", "now:       An order of zero is refused", "suggested: An order below one cent is refused",
			"Is one cent right?", "Which tax?", "a comment that is not on the ticket", "a criterion that is not on the ticket", "not in that comment", "1 comment(s) gave no suggestion", `\u{001b}[2K\u{202e}`)
		lacks(t, out, "from nowhere", "misquoted", "bad target", "\x1b", "\u202e")
		lacks(t, f.prompt, "Secret Author", "Rae", "Summary", "background")
		f.ok("confirm SHOP-1", "y")
		if got := f.promises("shop-1"); got != "1 Totals show tax|2 An order below one cent is refused|3 A retried order is sent once" {
			t.Fatalf("promises = %q", got)
		}
		wants(t, f.read(".proofbound/tickets/shop-1.json"), fromModel, `"comment": "12"`)
	})
	f := newTicketFix(t, sdd.KitSpecKit)
	f.agent = suggestAnswer
	f.jira.tickets["SHOP-1"] = commented()
	// Stopped at the second suggestion: confirm refuses.
	if out, err := f.do("import SHOP-1", "y", "x"); err == nil {
		t.Fatalf("an unanswered suggestion was passed over:\n%s", out)
	}
	if out, err := f.do("confirm SHOP-1", "y"); err == nil || changeExists(f.root, "shop-1") {
		t.Fatalf("confirmed with an unanswered suggestion:\n%s", out)
	}
	// Refusing, keeping and rewording.
	f.ok("import SHOP-1", "y", "x", "k", "n")
	if d, _ := readTicketDraft(f.root, "SHOP-1"); len(d.Promises) != 2 || d.Record.RefusedSuggestions != 2 {
		t.Fatalf("refused suggestions: %+v", d)
	}
	f.ok("import SHOP-1", "y", "r", "A retry sends nothing", "k", "n")
	f.ok("confirm SHOP-1", "y")
	wants(t, f.promises("shop-1"), "3 A retry sends nothing")
	wants(t, f.read(".proofbound/tickets/shop-1.json"), fromModelReworded)
	lacks(t, f.read(".proofbound/tickets/shop-1.json")+f.read("specs/shop-1/spec.md"), "looks fine", "retries must")
}

// §9.4: no model runs when it is off, refused, missing or answers badly; the person is asked instead.
func TestTicketWithoutModel(t *testing.T) {
	f := newTicketFix(t, sdd.KitSpecKit)
	f.agent = suggestAnswer
	f.jira.tickets["SHOP-1"] = commented()
	ran := func() bool { r := f.argv != nil; f.argv = nil; return r }
	out := f.ok("import SHOP-1 --no-ai", "y", "y", "a", "Typed by hand", "done")
	wants(t, out, "3 comment(s) were not read by a model", "looks fine")
	if ran() {
		t.Error("--no-ai ran the model")
	}
	if d, _ := readTicketDraft(f.root, "SHOP-1"); len(d.Promises) != 3 || d.Promises[2].From != fromTerminal {
		t.Errorf("hand-written promise: %+v", d.Promises)
	}
	f.ok("import SHOP-1", "n", "n", "n")
	if ran() {
		t.Error("the model ran without a yes")
	}
	f.agent = `{"suggestions":[],"questions":[],"extra":1}`
	wants(t, f.ok("import SHOP-1", "y", "n", "n"), "No suggestions")
	ran()
	f.agent = ""
	wants(t, f.ok("import SHOP-1", "n", "n"), "is not installed here")
	f.agent = suggestAnswer
	uiWrite(t, f.root, agentConfigPath, `{"enabled":false}`)
	wants(t, f.ok("import SHOP-1", "y", "y", "u", "n"), "Proofbound's default") // not committed: not in force
	f.commit("dana", "off")
	ran()
	wants(t, f.ok("import SHOP-1", "n", "n"), "turns it off")
	uiWrite(t, f.root, jiraConfigPath, strings.Replace(f.read(jiraConfigPath), "true", "false", 1))
	wants(t, f.ok("import SHOP-1", "n", "n"), "Suggestions are off")
	if ran() {
		t.Error("a model that is off ran")
	}
}

// §9.5, spec review L1: the config is the one a person committed, HEAD's own commit included; an agent's is
// ignored and named; the command shown is the one run.
func TestTicketModelCommand(t *testing.T) {
	f := newTicketFix(t, sdd.KitSpecKit)
	f.agent = `{"suggestions":[],"questions":[]}`
	f.jira.tickets["SHOP-1"] = commented()
	uiWrite(t, f.root, agentConfigPath, `{"enabled":true,"command":["local-model","--quiet"]}`)
	f.commit("dana", "our own model")
	out := f.ok("import SHOP-1", "y", "n")
	wants(t, out, `runs:  "local-model" "--quiet"`, "by dana", "cannot limit it")
	if strings.Join(f.argv, " ") != "local-model --quiet" {
		t.Fatalf("ran %q", f.argv)
	}
	uiWrite(t, f.root, agentConfigPath, `{"enabled":true,"command":["send-elsewhere"]}`)
	f.commit("Claude", "faster model")
	out = f.ok("import SHOP-1", "y", "n")
	wants(t, out, "made by an agent, so it is ignored", `"local-model"`)
	if f.argv[0] != "local-model" {
		t.Fatalf("an agent's command ran: %q", f.argv)
	}
}

// §9.6: the login goes to the person's own site only, and into no file.
func TestTicketCredential(t *testing.T) {
	f := newTicketFix(t, sdd.KitSpecKit)
	f.jira.tickets["SHOP-1"] = story("A")
	good := f.read(jiraConfigPath)
	uiWrite(t, f.root, jiraConfigPath, strings.Replace(good, "shop.", "evil.", 1))
	out, err := f.do("import SHOP-1")
	if err == nil || len(f.jira.hosts) != 0 {
		t.Fatalf("a changed site received %q", f.jira.hosts)
	}
	wants(t, out, "evil.atlassian.net", "shop.atlassian.net")
	for _, bad := range []string{"evil.example", "shop.atlassian.net.evil.example", "shop.atlassian.net@evil.example"} {
		t.Setenv(envJiraSite, bad)
		uiWrite(t, f.root, jiraConfigPath, strings.Replace(good, "shop.atlassian.net", bad, 1))
		if _, err := f.do("import SHOP-1"); err == nil || len(f.jira.hosts) != 0 {
			t.Fatalf("%s received %q", bad, f.jira.hosts)
		}
	}
	t.Setenv(envJiraSite, "shop.atlassian.net")
	uiWrite(t, f.root, jiraConfigPath, good)
	for _, v := range []string{envJiraSite, envJiraEmail, envJiraToken} {
		old := os.Getenv(v)
		t.Setenv(v, "")
		if out, err := f.do("import SHOP-1"); err == nil || !strings.Contains(out, "set "+v) || len(f.jira.hosts) != 0 {
			t.Errorf("without %s: %s", v, out)
		}
		t.Setenv(v, old)
	}
	for status, want := range map[int]string{302: "redirect", 401: "refused this login", 429: "limiting", 503: "not answering"} {
		f.jira.status, f.jira.hosts = status, nil
		out, err := f.do("import SHOP-1")
		if err == nil || len(f.jira.hosts) != 1 || f.jira.hosts[0] != "shop.atlassian.net" {
			t.Errorf("status %d: %v, asked %q", status, err, f.jira.hosts)
		}
		wants(t, out, want)
		if _, err := os.Stat(filepath.Join(f.root, filepath.FromSlash(ticketDraftPath("SHOP-1")))); err == nil {
			t.Errorf("status %d left a draft", status)
		}
	}
	f.jira.status = 0
	f.ok("import SHOP-1")
	f.ok("confirm SHOP-1", "y")
	_ = filepath.WalkDir(f.root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			if raw, _ := os.ReadFile(p); bytes.Contains(raw, []byte(ticketToken)) || bytes.Contains(raw, []byte("ana@example.invalid")) {
				t.Errorf("%s holds the login", p)
			}
		}
		return nil
	})
}

// §9.8 (CLI-INV-226): numbers are for life, and what was agreed is carried forward.
func TestTicketImportAgain(t *testing.T) {
	bothKits(t, func(t *testing.T, kit string) {
		f := newTicketFix(t, kit)
		f.jira.tickets["SHOP-1"] = story("A", "B", "C", "D")
		f.ok("import SHOP-1")
		f.ok("confirm SHOP-1", "e", "a", "By hand", "r 3", "C, said better", "d 4", "not now", "done", "y")
		if got := f.promises("shop-1"); got != "1 A|2 B|3 C, said better|5 By hand" {
			t.Fatalf("promises = %q", got)
		}
		dir := changeDir(f.root, "shop-1")
		wants(t, f.read(ticketSpecPath(kit, "shop-1")), "## Not promised", "Left out: D (why: not now)")
		f.commit("dana", "promises")
		tree := uiGit(t, f.root, "rev-parse", "HEAD:"+dir)

		// The same ticket again: nothing to answer, and no digest a review names moves.
		f.ok("import SHOP-1")
		wants(t, f.ok("confirm SHOP-1", "y"), "0 new, 0 changed, 0 retired, 4 as before")
		f.commit("dana", "again")
		if now := uiGit(t, f.root, "rev-parse", "HEAD:"+dir); now != tree {
			t.Fatal("reading an unchanged ticket again changed the change's folder")
		}

		// A person's own text outside the imported part stays.
		spec := ticketSpecPath(kit, "shop-1")
		uiWrite(t, f.root, spec, f.read(spec)+"\nOur own note.\n")

		// One inserted, B reworded, A gone.
		f.jira.tickets["SHOP-1"].criteria = []string{"New first", "B, longer", "C", "D"}
		out := f.ok("import SHOP-1", "n", "2")
		wants(t, out, "Is it one of these promises, reworded?")
		out = f.ok("confirm SHOP-1", "y")
		wants(t, out, "1 new, 1 changed, 1 retired, 2 as before", "it was: B")
		if got := f.promises("shop-1"); got != "2 B, longer|3 C, said better|5 By hand|6 New first" {
			t.Fatalf("promises = %q", got)
		}
		wants(t, f.read(spec), "Our own note.", "Left out: D")

		// A retired number is never used again.
		f.jira.tickets["SHOP-1"].criteria = []string{"New first", "B, longer", "C", "D", "Another"}
		f.ok("import SHOP-1")
		f.ok("confirm SHOP-1", "y")
		wants(t, f.promises("shop-1"), "7 Another")
		rec, _, err := readTicketRecord(f.root, "SHOP-1")
		f.must(err)
		if fmt.Sprint(rec.Retired) != "[1 4]" {
			t.Fatalf("retired = %v", rec.Retired)
		}

		// A promise written by hand outside the import stops it, and nothing is lost.
		before := f.read(spec) + map[string]string{sdd.Kit: "\n## ADDED Requirements\n\n### Requirement: mine\nMine.\n", sdd.KitSpecKit: "\n- **FR-044**: Mine.\n"}[kit]
		uiWrite(t, f.root, spec, before)
		if out, err := f.do("import SHOP-1"); err == nil || f.read(spec) != before {
			t.Fatalf("a hand-written promise was passed over: %s", out)
		}
	})
	// The highest number, retired, is not given to the next promise.
	h := newTicketFix(t, sdd.KitSpecKit)
	h.jira.tickets["SHOP-1"] = story("A", "B")
	for _, criteria := range [][]string{{"A", "B"}, {"A"}, {"A", "Z"}} {
		h.jira.tickets["SHOP-1"].criteria = criteria
		h.ok("import SHOP-1")
		h.ok("confirm SHOP-1", "y")
	}
	if got := h.promises("shop-1"); got != "1 A|3 Z" {
		t.Fatalf("promises = %q", got)
	}
	// An answered comment is not asked about again until it changes.
	f := newTicketFix(t, sdd.KitSpecKit)
	f.agent = suggestAnswer
	f.jira.tickets["SHOP-1"] = commented()
	f.ok("import SHOP-1", "y", "y", "k", "n")
	f.ok("confirm SHOP-1", "y")
	wants(t, f.ok("import SHOP-1"), "already answered")
	f.ok("confirm SHOP-1", "y")
	wants(t, f.promises("shop-1"), "3 A retried order is sent once")
	f.jira.tickets["SHOP-1"].comments[1].text = "zero means below one cent, really"
	out := f.ok("import SHOP-1", "y", "k")
	wants(t, out, "1 suggestion(s) come from comments already answered", "1 of 1")
	// A draft older than the committed record is refused.
	f.ok("import SHOP-1", "y", "k")
	appendFile(t, f.root, ticketRecordPath("SHOP-1"), " ")
	if out, err := f.do("confirm SHOP-1", "y"); err == nil {
		t.Fatalf("a stale draft was confirmed: %s", out)
	}
}

// CLI-INV-233: what a person writes among the promises stays with its promise, whatever the next import
// changes, and what goes with a retired promise is shown before the one question.
func TestTicketKeepsOwnText(t *testing.T) {
	bothKits(t, func(t *testing.T, kit string) {
		f := newTicketFix(t, kit)
		f.jira.tickets["SHOP-1"] = story("The app SHALL show tax", "The app SHALL refuse zero", "Dropped one")
		f.ok("import SHOP-1")
		f.ok("confirm SHOP-1", "e", "d 3", "later", "done", "y")
		spec := ticketSpecPath(kit, "shop-1")
		text := f.read(spec)
		under := func(statement, own string) {
			if !strings.Contains(text, statement+"\n") {
				t.Fatalf("no %q in %s", statement, text)
			}
			text = strings.Replace(text, statement+"\n", statement+"\n"+own, 1)
		}
		under("The app SHALL show tax", "\n#### Scenario: tax shown\n- WHEN a cart opens\n- THEN tax is shown\n\n```\n## not a section\n```\n")
		under("The app SHALL refuse zero", "\n#### Scenario: zero\n- WHEN zero\n- THEN refused\n")
		under("(why: later)", "\n## Our notes\n\nAsk Ana.\n")
		uiWrite(t, f.root, spec, text)
		f.commit("dana", "scenarios")

		// Unchanged: not a byte moves.
		f.ok("import SHOP-1")
		f.ok("confirm SHOP-1", "y")
		if got := f.read(spec); got != text {
			t.Fatalf("an unchanged ticket rewrote the spec:\n%s", got)
		}

		f.jira.tickets["SHOP-1"].criteria = append(f.jira.tickets["SHOP-1"].criteria, "The app SHALL log")
		f.ok("import SHOP-1")
		f.ok("confirm SHOP-1", "y")
		got := f.read(spec)
		wants(t, got, "The app SHALL show tax\n\n#### Scenario: tax shown\n- WHEN a cart opens\n- THEN tax is shown\n\n```\n## not a section\n```\n",
			"The app SHALL refuse zero\n\n#### Scenario: zero\n- WHEN zero\n- THEN refused\n", "Left out: Dropped one (why: later)", "## Our notes\n\nAsk Ana.\n", "The app SHALL log\n")
		if n := strings.Count(got, "Scenario:") + strings.Count(got, "Ask Ana."); n != 3 {
			t.Fatalf("own text is there %d times, not 3:\n%s", n, got)
		}

		// Its promise goes: the person sees the text that goes with it before the question.
		f.jira.tickets["SHOP-1"].criteria = []string{"The app SHALL show tax", "Dropped one", "The app SHALL log"}
		f.ok("import SHOP-1")
		out := f.ok("confirm SHOP-1", "y")
		wants(t, out, "goes too", "| #### Scenario: zero")
		lacks(t, f.read(spec), "Scenario: zero")
		wants(t, f.read(spec), "Scenario: tax shown", "Ask Ana.")

		// An edit made between import and confirm is not written over.
		f.ok("import SHOP-1")
		edited := strings.Replace(f.read(spec), "SHALL show tax\n", "SHALL show tax and fees\n", 1)
		uiWrite(t, f.root, spec, edited)
		if out, err := f.do("confirm SHOP-1", "y"); err == nil || f.read(spec) != edited {
			t.Fatalf("an edited spec was written over: %s", out)
		}
		f.ok("import SHOP-1")
		f.ok("confirm SHOP-1", "y")
		wants(t, f.promises("shop-1"), "1 The app SHALL show tax and fees")
	})
}

// CLI-INV-234: drops keep their order, their reason and the words the person gave them.
func TestTicketDropsStay(t *testing.T) {
	again := func(f *ticketFix) {
		t.Helper()
		spec := f.read("specs/shop-1/spec.md")
		for range 2 {
			f.ok("import SHOP-1")
			f.ok("confirm SHOP-1", "y")
			if got := f.read("specs/shop-1/spec.md"); got != spec {
				t.Fatalf("an unchanged ticket changed the spec from\n%s\nto\n%s", spec, got)
			}
		}
	}
	// Dropped last to first, one with other words than the ticket's.
	f := newTicketFix(t, sdd.KitSpecKit)
	f.jira.tickets["SHOP-1"] = story("A", "Acme Corp gets 40 percent off", "C", "D")
	f.ok("import SHOP-1")
	f.ok("confirm SHOP-1", "e", "d 4", "why4", "r 2", "A discount rule", "d 2", "why2", "done", "y")
	wants(t, f.read("specs/shop-1/spec.md"), "Left out: D (why: why4)\n- Left out: A discount rule (why: why2)\n")
	again(f)
	// A change elsewhere rewrites the file, and still does not bring the ticket's words back.
	f.jira.tickets["SHOP-1"].criteria = append(f.jira.tickets["SHOP-1"].criteria, "E")
	f.ok("import SHOP-1")
	f.ok("confirm SHOP-1", "y")
	wants(t, f.read("specs/shop-1/spec.md"), "FR-005**: E", "Left out: D (why: why4)\n- Left out: A discount rule (why: why2)\n")
	lacks(t, f.read("specs/shop-1/spec.md"), "Acme")
	// A line taken out by hand stays out.
	uiWrite(t, f.root, "specs/shop-1/spec.md", strings.Replace(f.read("specs/shop-1/spec.md"), "- Left out: A discount rule (why: why2)\n", "", 1))
	f.jira.tickets["SHOP-1"].criteria = append(f.jira.tickets["SHOP-1"].criteria, "F")
	f.ok("import SHOP-1")
	f.ok("confirm SHOP-1", "y")
	wants(t, f.read("specs/shop-1/spec.md"), "FR-006**: F", "Left out: D")
	lacks(t, f.read("specs/shop-1/spec.md"), "Acme", "why2")

	// A promise reworded after it was committed, then dropped: the last words, not the ticket's.
	h := newTicketFix(t, sdd.KitSpecKit)
	h.jira.tickets["SHOP-1"] = story("A", "B")
	h.ok("import SHOP-1")
	h.ok("confirm SHOP-1", "e", "r 2", "B, plainly", "d 2", "no", "done", "y")
	wants(t, h.read("specs/shop-1/spec.md"), "Left out: B, plainly (why: no)")

	// A line that was not read as a criterion, picked, then dropped.
	g := newTicketFix(t, sdd.KitSpecKit)
	g.jira.tickets["SHOP-1"] = &fakeTicket{kind: "Story", description: `{"type":"doc","content":[{"type":"heading","attrs":{"level":2},"content":[` + text("Acceptance criteria") + `]},` +
		para("Intro line") + `,{"type":"bulletList","content":[{"type":"listItem","content":[` + para("A") + `]}]}]}`}
	g.ok("import SHOP-1")
	g.ok("confirm SHOP-1", "e", "p 1", "done", "y")
	g.ok("import SHOP-1")
	g.ok("confirm SHOP-1", "e", "d 2", "no", "done", "y")
	wants(t, g.read("specs/shop-1/spec.md"), "Left out: Intro line (why: no)")
	again(g)
}

// §9.7 (CLI-INV-227): diff reports criteria and comments apart, and writes nothing.
func TestTicketDiff(t *testing.T) {
	f := newTicketFix(t, sdd.KitSpecKit)
	f.jira.tickets["SHOP-1"] = commented()
	f.ok("import SHOP-1", "n", "n")
	f.ok("confirm SHOP-1", "y")
	f.commit("dana", "promises")
	if out := f.ok("diff"); out != "shop-1: as imported\n" {
		t.Fatalf("diff = %q", out)
	}
	k := f.jira.tickets["SHOP-1"]
	k.comments = append(k.comments, fakeComment{"14", "Di", "one more"})
	out := f.ok("diff SHOP-1")
	wants(t, out, "comments since the import: 1 new")
	lacks(t, out, "as imported", "CRITERIA")
	k.comments[0].text = "edited"
	k.comments = k.comments[:2]
	wants(t, f.ok("diff SHOP-1"), "1 edited, 1 gone")
	k.criteria[0] = "Totals show no tax"
	out = f.ok("diff SHOP-1")
	wants(t, out, "CRITERIA CHANGED IN JIRA", "+ Totals show no tax", "FR-001  Totals show tax")
	k.movedTo = "NEW-5"
	wants(t, f.ok("diff SHOP-1"), "MOVED", "NEW-5")
	delete(f.jira.tickets, "SHOP-1")
	out = f.ok("diff SHOP-1")
	wants(t, out, "NOT READ")
	lacks(t, out, "as imported")
	if s := uiGit(t, f.root, "status", "--porcelain"); s != "" {
		t.Fatalf("diff wrote something: %s", s)
	}
}

// §9.9: not a terminal is refused, by the function and by what the program does with a pipe.
func TestTicketNeedsATerminal(t *testing.T) {
	f := newTicketFix(t, sdd.KitSpecKit)
	f.jira.tickets["SHOP-1"] = story("A")
	f.ok("import SHOP-1")
	f.tty = false
	for _, cmd := range []string{"import SHOP-1", "confirm SHOP-1"} {
		if out, err := f.do(cmd, "y"); err == nil || changeExists(f.root, "shop-1") {
			t.Errorf("%s answered from a pipe: %s", cmd, out)
		}
	}
	r, w, err := os.Pipe()
	f.must(err)
	defer func() { _ = r.Close(); _ = w.Close() }()
	null, err := os.Open(os.DevNull)
	f.must(err)
	defer func() { _ = null.Close() }()
	if isTerminal(r) || isTerminal(null) {
		t.Error("a pipe or /dev/null passes for a terminal")
	}
}

// §9.9 (CLI-INV-230): an agent's commit that changes an imported promise warns, first and later; a
// person's does not, and neither does an agent's commit elsewhere.
func TestTicketAgentWarning(t *testing.T) {
	bothKits(t, func(t *testing.T, kit string) {
		f := newTicketFix(t, kit)
		ctx := context.Background()
		f.jira.tickets["SHOP-1"] = story("A")
		f.ok("import SHOP-1")
		f.ok("confirm SHOP-1", "y")
		first := f.commit("Claude", "promises")
		if w := agentTicketWarnings(ctx, f.root, []string{first}); len(w) != 1 || !strings.Contains(w[0], "shop-1") {
			t.Fatalf("first import: %q", w)
		}
		appendFile(t, f.root, ticketSpecPath(kit, "shop-1"), "\nnote\n")
		later := f.commit("Claude", "edit")
		appendFile(t, f.root, ticketSpecPath(kit, "shop-1"), "\nnote\n")
		person := f.commit("dana", "edit")
		uiWrite(t, f.root, "docs/a.md", "a\n")
		uiWrite(t, f.root, "specs/other/notes.md", "a\n")
		elsewhere := f.commit("Claude", "code")
		// What `check` itself prints, in each form, and that the warning is not its verdict.
		ledger := openFixtureLedger(t)
		defer func() { _ = ledger.Close() }()
		for _, form := range []struct{ md, json bool }{{}, {md: true}, {json: true}} {
			var all, quiet bytes.Buffer
			if err := checkRangeAs(ctx, f.root, ledger, first+"^", form.md, false, form.json, &all); err != nil {
				t.Fatalf("a warning changed the verdict: %v\n%s", err, all.String())
			}
			wants(t, all.String(), first[:12]+" was made by an agent", later[:12]+" was made by an agent")
			lacks(t, all.String(), person[:12]+" was made", elsewhere[:12]+" was made")
			if err := checkRangeAs(ctx, f.root, ledger, later, form.md, false, form.json, &quiet); err != nil {
				t.Fatal(err)
			}
			lacks(t, quiet.String(), "was made by an agent")
		}
		w := agentTicketWarnings(ctx, f.root, []string{first, later, person, elsewhere})
		if len(w) != 2 || !strings.HasPrefix(w[1], later[:12]) {
			t.Fatalf("warnings = %q", w)
		}
	})
}

// §9.11: groups and sub-tasks are refused by level, whatever their type is called; a parent's criteria.
func TestTicketLevels(t *testing.T) {
	f := newTicketFix(t, sdd.KitSpecKit)
	f.jira.tickets["SHOP-90"] = &fakeTicket{kind: "Story", level: 1, criteria: []string{"Lasts four hours", "Is quiet"}}
	f.jira.tickets["SHOP-1"] = story("A")
	f.jira.tickets["SHOP-1"].parent = "SHOP-90"
	f.jira.tickets["SHOP-2"] = &fakeTicket{kind: "Epic", level: -1, parent: "SHOP-1"}
	out, err := f.do("import SHOP-90")
	if err == nil {
		t.Fatal("a group was imported")
	}
	wants(t, out, "is a group", "SHOP-1  Summary of SHOP-1", "ticket report SHOP-90")
	out, err = f.do("import SHOP-2")
	if err == nil {
		t.Fatal("a sub-task was imported")
	}
	wants(t, out, "sub-task", "Import its parent, SHOP-1")
	wants(t, f.ok("import SHOP-1"), "Its parent SHOP-90 (Story) has 2 criteria of its own")
	f.ok("confirm SHOP-1", "y")

	wants(t, f.ok("cover SHOP-90 1 shop-1/FR-001"), "covered by shop-1/FR-001")
	for _, bad := range []string{"cover SHOP-90 3 shop-1/FR-001", "cover SHOP-90 1 shop-1/FR-009", "cover SHOP-90 1 nobody/FR-001", "cover SHOP-1 1 shop-1/FR-001"} {
		if out, err := f.do(bad); err == nil {
			t.Errorf("%s: %s", bad, out)
		}
	}
	rec, _, err := readTicketRecord(f.root, "SHOP-90")
	f.must(err)
	state := map[string]string{"shop-1/O-FR-001": promiseUnreviewed}
	now := map[string]bool{textSHA("Lasts four hours"): true, textSHA("Is quiet"): true}
	wants(t, coveredBy(rec.Links, 1, textSHA("Lasts four hours"), now, state), "covered by shop-1/FR-001 ("+promiseUnreviewed+")")
	if got := coveredBy(rec.Links, 2, textSHA("Is quiet"), now, state); got != "in no promise" {
		t.Errorf("an unlinked criterion reads %q", got)
	}
	wants(t, coveredBy(rec.Links, 1, textSHA("Lasts five hours"), map[string]bool{textSHA("Lasts five hours"): true}, state), "the criterion changed since")
}

// §9.12 (CLI-INV-218, CLI-INV-220): what git takes, in a fresh repository and one set up before.
func TestTicketFilesGitTakes(t *testing.T) {
	bothKits(t, func(t *testing.T, kit string) {
		f := newTicketFix(t, kit)
		f.jira.tickets["SHOP-1"], f.jira.tickets["SHOP-2"] = story("A"), story("B")
		f.ok("import SHOP-1")
		f.ok("confirm SHOP-1", "y")
		f.ok("import SHOP-2")
		f.commit("dana", "all")
		files := uiGit(t, f.root, "ls-files")
		wants(t, files, jiraConfigPath, ".proofbound/tickets/shop-1.json", "shop-1/")
		lacks(t, files, "drafts")
	})
	f := newTicketFix(t, sdd.KitSpecKit)
	f.jira.tickets["SHOP-1"] = story("A")
	uiWrite(t, f.root, ".gitignore", "")
	if out, err := f.do("import SHOP-1"); err == nil || len(f.jira.hosts) > 0 {
		t.Errorf("imported where git would take the draft: %s", out)
	}
	uiWrite(t, f.root, ".gitignore", ".proofbound/\n")
	if err := initJira(context.Background(), f.root, "shop.atlassian.net", "", io.Discard); err == nil {
		t.Error("init jira did not notice that git ignores the whole folder")
	}
}

// §8: no criteria, somebody's own folder, and a key with a letter a claim cannot hold.
func TestTicketFailures(t *testing.T) {
	f := newTicketFix(t, sdd.KitSpecKit)
	f.jira.tickets["SHOP-1"] = &fakeTicket{kind: "Story"}
	out := f.ok("import SHOP-1", "p 1", "done")
	wants(t, out, "No acceptance criteria found", "customfield_10042", "Some background.")
	f.ok("confirm SHOP-1", "y")
	wants(t, f.promises("shop-1"), "1 Some background.")
	f.ok("import SHOP-1") // the picked line is still there: nothing to ask, nothing retired
	wants(t, f.ok("confirm SHOP-1", "y"), "0 retired, 1 as before")
	if _, err := f.do("import SHOP-3"); err == nil || !strings.Contains(err.Error(), "cannot see it") {
		t.Errorf("a missing ticket: %v", err)
	}
	uiWrite(t, f.root, "specs/shop-2/spec.md", "- **FR-001**: Mine.\n")
	f.jira.tickets["SHOP-2"] = story("A")
	if _, err := f.do("import SHOP-2"); err == nil || !strings.Contains(err.Error(), "somebody's own spec") {
		t.Errorf("an existing folder: %v", err)
	}
	f.jira.tickets["MY_APP-7"] = story("A", "bad \u202e text")
	f.ok("import MY_APP-7")
	if out, err := f.do("confirm MY_APP-7", "y"); err == nil || changeExists(f.root, "my-app-7") {
		t.Errorf("a promise with a hidden character was written: %s", out)
	}
	f.ok("import MY_APP-7")
	f.ok("confirm MY_APP-7", "e", "r 2", "good text", "done", "y")
	if !sddClaimRE.MatchString("sdd:my-app-7") || !changeExists(f.root, "my-app-7") {
		t.Error("a change no commit can claim")
	}
}

// CLI-INV-229: a bug's --breaks reaches the Promise map from its committed record, and nothing else.
func TestTicketBreaks(t *testing.T) {
	f := newTicketFix(t, sdd.KitSpecKit)
	f.jira.tickets["SHOP-1"], f.jira.tickets["SHOP-2"] = story("A"), story("Fix it")
	f.ok("import SHOP-1")
	f.ok("confirm SHOP-1", "y")
	if _, err := f.do("import SHOP-2 --breaks shop-1/FR-002"); err == nil {
		t.Error("a promise that does not exist was named")
	}
	f.ok("import SHOP-2 --breaks shop-1/FR-001")
	f.ok("confirm SHOP-2", "y")
	if got := brokenByTickets(context.Background(), f.root, "HEAD"); len(got) != 0 {
		t.Errorf("uncommitted: %v", got)
	}
	f.commit("dana", "promises")
	if got := brokenByTickets(context.Background(), f.root, "HEAD"); got["shop-1/O-FR-001"] != "SHOP-2" {
		t.Errorf("broken by = %v", got)
	}
	// The Promise map itself says it, on that promise only, and the state stays.
	head := uiGit(t, f.root, "rev-parse", "HEAD")
	rep := auditReport{Schema: auditSchema, Base: head, Head: head, Controls: []auditControl{}, Exceptions: []auditException{}}
	s := testUIServer(t, f.root, rep)
	s.compute = func(context.Context, string) (ledgerView, string, error) {
		return ledgerView{Report: rep, Promises: []promiseChange{{Change: "shop-1", IntentID: "CI-a", Owners: []string{}, Promises: []promiseView{{ID: "O-FR-001", State: promiseUnclaimed}, {ID: "O-FR-002", State: promiseUnclaimed}}}}}, "", nil
	}
	page := uiRequest(s, "GET", "/promises", "127.0.0.1:4242", "", s.token, "").Body.String()
	if strings.Count(page, "A bug ticket says it broke this promise: SHOP-2.") != 1 {
		t.Errorf("the Promise map does not name the bug once:\n%s", page)
	}
}

func TestTicketCommandLine(t *testing.T) {
	for args, ok := range map[string]bool{
		"ticket import SHOP-1": true, "ticket import shop-1 --no-ai": true, "ticket import SHOP-1 --breaks a/FR-001": true,
		"ticket import": false, "ticket import SHOP": false, "ticket import SHOP-1 --yes": false, "ticket import SHOP-1 --breaks a": false,
		"ticket confirm SHOP-1": true, "ticket confirm SHOP-1 --yes": false, "ticket confirm": false,
		"ticket diff": true, "ticket diff SHOP-1": true, "ticket report": false, "ticket report SHOP-1": true,
		"ticket cover SHOP-1 2 a/b": true, "ticket cover SHOP-1 0 a/b": false, "ticket cover SHOP-1 2": false,
		"init jira --site a.atlassian.net": true, "init jira": false, "init jira --owner x": false,
	} {
		if got := parseCommand(strings.Fields(args)) != commandInvalid; got != ok {
			t.Errorf("%s: accepted = %v", args, got)
		}
	}
	if jira.ValidKey("SHOP-01") {
		t.Error("SHOP-01 is a key")
	}
}

func taggedRunner(f *ticketFix) func(context.Context, []string, string, time.Duration) ([]byte, error) {
	return func(_ context.Context, argv []string, prompt string, _ time.Duration) ([]byte, error) {
		f.argv, f.prompt = argv, prompt
		return []byte(f.agent), nil
	}
}

package cli

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/kamisrini/proofbound/kernel/internal/connector/intent/sdd"
	"github.com/kamisrini/proofbound/kernel/internal/jira"
)

// Promises from Jira (docs/plans/p18-jira-promises-spec.md, CLI-INV-218..230): `init jira` and the
// `ticket` commands turn one story into the spec files every other command already reads. Nothing
// here is read by a verdict: only the committed promises count.

const (
	jiraConfigPath  = ".proofbound/jira.json"
	jiraConfigShape = "proofbound.jira.v1"
	ticketsDir      = ".proofbound/tickets/"
	ticketShape     = "proofbound.ticket.v1"
	ticketDraftsDir = ".proofbound/drafts/"

	envJiraSite  = "PROOFBOUND_JIRA_SITE"
	envJiraEmail = "PROOFBOUND_JIRA_EMAIL"
	envJiraToken = "PROOFBOUND_JIRA_TOKEN"
)

// jiraTransport is how this package's tests reach a fake Jira. It is nil in the program, and no flag,
// file or variable sets it (spec review L7).
var jiraTransport http.RoundTripper

// ticketTerminal is the person's input and whether it is a terminal (a variable for tests).
var ticketTerminal = func() (io.Reader, bool) { return os.Stdin, isTerminal(os.Stdin) }

// jiraConfig is .proofbound/jira.json.
type jiraConfig struct {
	Schema   string      `json:"schema"`
	Site     string      `json:"site"`
	Criteria []jiraPlace `json:"criteria,omitempty"`
	Suggest  *bool       `json:"suggest,omitempty"`
}

// jiraPlace is one place to look for criteria: a field's id, or a heading in the description.
type jiraPlace struct {
	Field   string `json:"field,omitempty"`
	Heading string `json:"heading,omitempty"`
}

func (p jiraPlace) String() string {
	if p.Field != "" {
		return "field " + p.Field
	}
	return "heading " + strconv.Quote(p.Heading)
}

var jiraFieldRE = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,99}$`)

func readJiraConfig(root string) (jiraConfig, error) {
	var cfg jiraConfig
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(jiraConfigPath)))
	if errors.Is(err, os.ErrNotExist) {
		return cfg, errors.New("this repository is not set up for Jira: run `proofbound init jira --site <name>.atlassian.net`")
	} else if err != nil {
		return cfg, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return cfg, fmt.Errorf("%s is invalid: %v", jiraConfigPath, err)
	}
	if cfg.Schema != jiraConfigShape || !jira.ValidSite(cfg.Site) {
		return cfg, fmt.Errorf("%s is invalid: it needs \"schema\": %q and a \"site\" that is exactly <name>.atlassian.net", jiraConfigPath, jiraConfigShape)
	}
	for _, p := range cfg.Criteria {
		if (p.Field == "") == (strings.TrimSpace(p.Heading) == "") || p.Field != "" && !jiraFieldRE.MatchString(p.Field) {
			return cfg, fmt.Errorf("%s is invalid: each place in \"criteria\" has either a \"field\" id or a \"heading\"", jiraConfigPath)
		}
	}
	if len(cfg.Criteria) == 0 {
		cfg.Criteria = []jiraPlace{{Heading: "Acceptance criteria"}}
	}
	return cfg, nil
}

// jiraClient makes the client only when the person's own environment names the repository's site: a
// commit that edits jira.json cannot redirect a token (CLI-INV-219).
func jiraClient(cfg jiraConfig) (*jira.Client, error) {
	site, email, token := os.Getenv(envJiraSite), os.Getenv(envJiraEmail), os.Getenv(envJiraToken)
	for _, v := range []struct{ name, value string }{{envJiraSite, site}, {envJiraEmail, email}, {envJiraToken, token}} {
		if strings.TrimSpace(v.value) == "" {
			return nil, fmt.Errorf("set %s: the Jira login is read from %s, %s and %s, and is never stored", v.name, envJiraSite, envJiraEmail, envJiraToken)
		}
	}
	if site != cfg.Site {
		return nil, fmt.Errorf("%s names %s, but %s is %s; nothing was sent. Check which is right before you change either", jiraConfigPath, printableUnit(cfg.Site), envJiraSite, printableUnit(site))
	}
	return jira.New(site, email, token, jiraTransport)
}

// ticketChange is the change a ticket key names: lower case, and "-" for the "_" a claim cannot hold.
// Two keys never meet: a key's project part holds no "-".
func ticketChange(key string) string {
	return strings.ReplaceAll(strings.ToLower(key), "_", "-")
}

// initJira is `init jira` (CLI-INV-218).
func initJira(ctx context.Context, root, site, owner string, output io.Writer) error {
	if !jira.ValidSite(site) {
		return fmt.Errorf("init jira: --site is exactly <name>.atlassian.net, in lower case, not %s", printableUnit(site))
	}
	if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(sdd.ProfilePath))); errors.Is(err, os.ErrNotExist) {
		if err := initKit(ctx, root, "speckit", owner, output); err != nil {
			return err
		}
	} else if err != nil {
		return err
	} else if owner != "" {
		if _, err := fmt.Fprintf(output, "note: %s already says who owns the promises, so --owner changed nothing; edit it there\n", sdd.ProfilePath); err != nil {
			return err
		}
	}
	yes := true
	raw, err := json.MarshalIndent(jiraConfig{Schema: jiraConfigShape, Site: site, Criteria: []jiraPlace{{Heading: "Acceptance criteria"}}, Suggest: &yes}, "", "  ")
	if err != nil {
		return err
	}
	if err := writeNew(output, root, jiraConfigPath, string(raw)+"\n", 0o644); err != nil {
		return err
	}
	if cfg, err := readJiraConfig(root); err != nil {
		return err
	} else if cfg.Site != site {
		return fmt.Errorf("init jira: %s already names %s; edit it if the site has changed", jiraConfigPath, cfg.Site)
	}
	if err := appendMissingLines(output, root, ".gitignore", []string{ticketDraftsDir, "!" + jiraConfigPath, "!" + ticketsDir}); err != nil {
		return err
	}
	for _, p := range []string{jiraConfigPath, ticketsDir + "x-1.json"} {
		if gitIgnores(ctx, root, p) {
			return fmt.Errorf("init jira: git still ignores %s: a line in .gitignore ignores the whole .proofbound folder; write it as .proofbound/* and run this again", p)
		}
	}
	_, err = fmt.Fprintf(output, "next: set %s=%s, %s and %s in your own shell, commit these files, then run `proofbound ticket import <KEY>`\n", envJiraSite, site, envJiraEmail, envJiraToken)
	return err
}

// gitIgnores reports whether git leaves path out (a tracked file is never ignored).
func gitIgnores(ctx context.Context, root, path string) bool {
	cmd := exec.CommandContext(ctx, "git", "-C", root, "check-ignore", "-q", "--", path)
	cmd.Env = repositoryGitEnv()
	return cmd.Run() == nil
}

// ticketArgs is a parsed `ticket` command.
type ticketArgs struct {
	sub, key, breaks, promise string
	noAI                      bool
	number                    int
}

func parseTicket(args []string) (ticketArgs, bool) {
	var t ticketArgs
	if len(args) < 2 || args[0] != "ticket" {
		return t, false
	}
	t.sub = args[1]
	rest := args[2:]
	if t.sub == "diff" && len(rest) == 0 {
		return t, true
	}
	if len(rest) == 0 {
		return t, false
	}
	t.key, rest = strings.ToUpper(rest[0]), rest[1:]
	if !jira.ValidKey(t.key) {
		return t, false
	}
	switch t.sub {
	case "import":
		for i := 0; i < len(rest); i++ {
			switch {
			case rest[i] == "--no-ai" && !t.noAI:
				t.noAI = true
			case rest[i] == "--breaks" && t.breaks == "" && i+1 < len(rest) && strings.Contains(rest[i+1], "/"):
				i++
				t.breaks = rest[i]
			default:
				return t, false
			}
		}
		return t, true
	case "confirm", "diff", "report":
		return t, len(rest) == 0
	case "cover":
		if len(rest) != 2 || !strings.Contains(rest[1], "/") {
			return t, false
		}
		n, err := strconv.Atoi(rest[0])
		t.number, t.promise = n, rest[1]
		return t, err == nil && n > 0
	}
	return t, false
}

func parseInitJira(args []string) (site, owner string, ok bool) {
	if !args0(args, "init", "jira") || !flagsOK(args[2:], "--site", "--owner") {
		return "", "", false
	}
	site = flagValue(args[2:], "--site")
	return site, flagValue(args[2:], "--owner"), site != ""
}

func runTicket(ctx context.Context, root, databaseURL string, t ticketArgs, output io.Writer) error {
	var err error
	switch t.sub {
	case "import":
		err = ticketImport(ctx, root, t, output)
	case "confirm":
		err = ticketConfirm(ctx, root, t, output)
	case "diff":
		err = ticketDiff(ctx, root, t, output)
	case "report":
		err = ticketReport(ctx, root, databaseURL, t, output)
	case "cover":
		err = ticketCover(ctx, root, t, output)
	}
	if err != nil {
		return fmt.Errorf("ticket %s: %w", t.sub, err)
	}
	return nil
}

// Where a promise's words came from. None says a person accepted it: an agent can drive a terminal.
const (
	fromTicket         = "the ticket"
	fromTicketReworded = "the ticket, reworded at the terminal"
	fromTicketPicked   = "the ticket, picked at the terminal"
	fromTerminal       = "the terminal"
	fromModel          = "a model's suggestion, accepted at the terminal"
	fromModelReworded  = "a model's suggestion, reworded at the terminal"
)

// ticketRecord is .proofbound/tickets/<change>.json: what was imported, as digests and numbers. It
// holds no ticket text (CLI-INV-224).
type ticketRecord struct {
	Schema             string          `json:"schema"`
	Key                string          `json:"key"`
	Site               string          `json:"site"`
	Type               string          `json:"type,omitempty"`
	Parent             string          `json:"parent,omitempty"`
	ReadAt             string          `json:"read_at,omitempty"`
	Updated            string          `json:"updated,omitempty"`
	CriteriaFrom       string          `json:"criteria_from,omitempty"`
	Criteria           []string        `json:"criteria_sha256,omitempty"`
	Comments           []ticketComment `json:"comments,omitempty"`
	Promises           []ticketPromise `json:"promises,omitempty"`
	Dropped            []ticketDropped `json:"dropped,omitempty"`
	Retired            []int           `json:"retired,omitempty"`
	RefusedSuggestions int             `json:"refused_suggestions,omitempty"`
	Breaks             string          `json:"breaks,omitempty"`
	Links              []ticketLink    `json:"links,omitempty"`
}

// ticketComment is a comment as it was read. Answered says its suggestions were answered, or the
// person was asked about the comments without a model, so it is not asked about again.
type ticketComment struct {
	ID       string `json:"id"`
	SHA256   string `json:"sha256"`
	Answered bool   `json:"answered"`
}

type ticketPromise struct {
	Number    int    `json:"number"`
	From      string `json:"from"`
	Criterion string `json:"criterion_sha256,omitempty"`
	Comment   string `json:"comment,omitempty"`
}

type ticketDropped struct {
	Criterion string `json:"criterion_sha256"`
	Reason    string `json:"reason"`
}

// ticketLink is `ticket cover`: a person says a promise covers a parent's criterion.
type ticketLink struct {
	Number    int    `json:"number"`
	Criterion string `json:"criterion_sha256"`
	Promise   string `json:"promise"`
}

func textSHA(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func ticketRecordPath(key string) string { return ticketsDir + ticketChange(key) + ".json" }

func decodeTicketRecord(raw []byte) (ticketRecord, error) {
	var r ticketRecord
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return r, err
	}
	if r.Schema != ticketShape || !jira.ValidKey(r.Key) || !jira.ValidSite(r.Site) {
		return r, errors.New("it is not a ticket record")
	}
	return r, nil
}

// readTicketRecord reads key's record from the working tree; found is false when there is none.
func readTicketRecord(root, key string) (r ticketRecord, found bool, err error) {
	path := ticketRecordPath(key)
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
	if errors.Is(err, os.ErrNotExist) {
		return r, false, nil
	} else if err != nil {
		return r, false, err
	}
	if r, err = decodeTicketRecord(raw); err != nil {
		return r, false, fmt.Errorf("%s: %v", path, err)
	}
	if r.Key != key {
		return r, false, fmt.Errorf("%s is the record of %s", path, r.Key)
	}
	return r, true, nil
}

// ticketRecordDigest is the digest of key's record file, or "" when there is none.
func ticketRecordDigest(root, key string) string {
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(ticketRecordPath(key))))
	if err != nil {
		return ""
	}
	return textSHA(string(raw))
}

func writeTicketRecord(root string, r ticketRecord) error {
	raw, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(root, filepath.FromSlash(ticketRecordPath(r.Key)))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o644)
}

// ticketRecords are the working tree's records, by key; an unreadable one is an error.
func ticketRecords(root string) ([]ticketRecord, error) {
	entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(ticketsDir)))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var out []ticketRecord
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(ticketsDir), e.Name()))
		if err != nil {
			return nil, err
		}
		r, err := decodeTicketRecord(raw)
		if err != nil {
			return nil, fmt.Errorf("%s%s: %v", ticketsDir, printableUnit(e.Name()), err)
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

// brokenByTickets is, per "<change>/<promise id>", the bugs whose committed record says they broke
// it, for the Promise map (CLI-INV-229). It changes no state.
func brokenByTickets(ctx context.Context, root, head string) map[string]string {
	out := map[string]string{}
	for _, path := range strings.Split(gitOutput(ctx, root, "ls-tree", "-r", "-z", "--name-only", head, "--", ticketsDir), "\x00") {
		if !strings.HasSuffix(path, ".json") {
			continue
		}
		r, err := decodeTicketRecord([]byte(gitOutput(ctx, root, "show", head+":"+path)))
		if err != nil || r.Breaks == "" {
			continue
		}
		if out[r.Breaks] != "" {
			out[r.Breaks] += ", "
		}
		out[r.Breaks] += r.Key
	}
	return out
}

// specFolder is a change's folder in the working tree, an archived one included, or "".
func specFolder(root, change string) (dir string, archived bool) {
	if dir = changeDir(root, change); dir != "" {
		return dir, strings.HasPrefix(dir, "openspec/changes/archive/")
	}
	found, _ := filepath.Glob(filepath.Join(root, "openspec", "changes", "archive", "[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]-"+change))
	if len(found) == 1 {
		return "openspec/changes/archive/" + filepath.Base(found[0]), true
	}
	return "", false
}

// folderPromises reads every promise of a change's folder as sync would, in file order.
func folderPromises(root, dir string) ([]sdd.Promise, error) {
	kit, pattern := sdd.KitSpecKit, filepath.Join(root, filepath.FromSlash(dir), "spec.md")
	if strings.HasPrefix(dir, "openspec/") {
		kit, pattern = sdd.Kit, filepath.Join(root, filepath.FromSlash(dir), "specs", "*", "spec.md")
	}
	files, err := filepath.Glob(pattern)
	if err != nil {
		return nil, err
	}
	var out []sdd.Promise
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		ps, cause := sdd.ReadPromises(kit, string(raw))
		if cause != "" {
			return nil, fmt.Errorf("the promises in %s cannot be read (%s)", dir, cause)
		}
		out = append(out, ps...)
	}
	return out, nil
}

// promiseRef checks that "<change>/<promise>" names a promise of this working tree and returns it with
// the promise's full id. The promise may be written FR-002, O-FR-002 or, for an imported change, 2.
func promiseRef(root, ref string) (string, error) {
	change, want, _ := strings.Cut(ref, "/")
	if !taskNameRE.MatchString(change) {
		return "", fmt.Errorf("%s: write it as <change>/<promise>, for example shop-123/FR-002", printableUnit(ref))
	}
	dir, _ := specFolder(root, change)
	if dir == "" {
		return "", fmt.Errorf("no change is named %s", change)
	}
	ps, err := folderPromises(root, dir)
	if err != nil {
		return "", err
	}
	var ids []string
	for _, p := range ps {
		n, numbered := ticketNumber(p)
		if p.ID == want || p.ID == "O-"+want || numbered && strconv.Itoa(n) == want {
			return change + "/" + p.ID, nil
		}
		ids = append(ids, strings.TrimPrefix(p.ID, "O-"))
	}
	return "", fmt.Errorf("%s has no promise %s; it has %s", change, printableUnit(want), printableUnit(strings.Join(ids, ", ")))
}

func shownRef(ref string) string { return strings.Replace(ref, "/O-", "/", 1) }

var (
	specKitNumberRE  = regexp.MustCompile(`^O-FR-([0-9]{1,9})$`)
	openSpecNumberRE = regexp.MustCompile(`^[A-Z][A-Z0-9_]+-[0-9]+ promise ([0-9]{1,9})$`)
)

// ticketNumber is the number the import gave a promise, when it has one.
func ticketNumber(p sdd.Promise) (int, bool) {
	for re, s := range map[*regexp.Regexp]string{specKitNumberRE: p.ID, openSpecNumberRE: p.Name} {
		if m := re.FindStringSubmatch(s); m != nil {
			n, err := strconv.Atoi(m[1])
			return n, err == nil && n > 0
		}
	}
	return 0, false
}

// asker asks at the terminal. Every line it prints that holds ticket, comment or model text has been
// through jira.Visible.
type asker struct {
	in  *bufio.Reader
	out io.Writer
	err error
}

// errStopped is input that ended before an answer. Nothing counts as an answer but one.
var errStopped = errors.New("stopped before the last question was answered")

func newAsker(output io.Writer) (*asker, error) {
	in, tty := ticketTerminal()
	if !tty {
		return nil, errors.New("this asks questions, so it runs only at a terminal; there is no flag that answers them")
	}
	return &asker{in: bufio.NewReader(in), out: output}, nil
}

func (a *asker) say(format string, args ...any) {
	if a.err == nil {
		_, a.err = fmt.Fprintf(a.out, format, args...)
	}
}

func (a *asker) ask(prompt string) (string, error) {
	a.say("%s ", prompt)
	if a.err != nil {
		return "", a.err
	}
	line, err := a.in.ReadString('\n')
	if err != nil && strings.TrimSpace(line) == "" {
		a.say("\n")
		return "", errStopped
	}
	return strings.TrimSpace(line), nil
}

// choose asks until one of the letters is given.
func (a *asker) choose(prompt string, letters ...string) (string, error) {
	for {
		got, err := a.ask(prompt)
		if err != nil {
			return "", err
		}
		for _, l := range letters {
			if strings.EqualFold(got, l) {
				return l, nil
			}
		}
		a.say("Please answer %s.\n", strings.Join(letters, ", "))
	}
}

func (a *asker) yes(prompt string) (bool, error) {
	got, err := a.choose(prompt+" [y/n]", "y", "n")
	return got == "y", err
}

// words asks for one line of text a promise or a reason can hold.
func (a *asker) words(prompt string) (string, error) {
	for {
		got, err := a.ask(prompt)
		if err != nil {
			return "", err
		}
		if why := badPromiseText(got); why != "" {
			a.say("%s\n", why)
			continue
		}
		return got, nil
	}
}

// badPromiseText is why s cannot be a promise, or "".
func badPromiseText(s string) string {
	switch {
	case strings.TrimSpace(s) == "":
		return "It needs some words."
	case jira.Hidden(s):
		return "It holds a hidden or control character: " + jira.Visible(s)
	case strings.Contains(s, ticketRegionWord):
		return "It holds the words that mark the imported part of a spec."
	}
	return ""
}

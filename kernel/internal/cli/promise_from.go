package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/kamisrini/proofbound/kernel/internal/connector/intent/sdd"
	"github.com/kamisrini/proofbound/kernel/internal/jira"
)

// Promises from a ticket the agent read (docs/plans/p21-promises-through-the-agent-spec.md,
// CLI-INV-244..249). The agent writes a draft, a person agrees with `proofbound promise --from`. Nothing
// here has seen the ticket, and nothing here says it has.

const (
	agentDraftSuffix = ".promises"
	promisedFromFile = "promised-from.txt"
	promisedFromHead = "# Where the words of a promise are said to come from: a ticket and the promise's number.\n# Proofbound has not read these tickets.\n"
	agentDraftMost   = 50
	agentDraftBytes  = 64 << 10
)

var (
	// A name, not an address: no dot, slash or colon, so no site's name gets into git.
	fromTicketRE   = regexp.MustCompile(`^#?[A-Za-z0-9][A-Za-z0-9_-]{0,98}$`)
	agentDraftRE   = regexp.MustCompile(`^\.proofbound/drafts/#?[A-Za-z0-9][A-Za-z0-9_-]{0,98}\.promises$`)
	promisedFromRE = regexp.MustCompile(`(?m)^(#?[A-Za-z0-9][A-Za-z0-9_-]{0,98}) ([1-9][0-9]{0,8})[ \t]*\r?$`)
	leftOutRE      = regexp.MustCompile(`(?i)^left out:[ \t]*`)
)

// agentDraft is a draft as it was read, once.
type agentDraft struct {
	file     string
	raw      []byte
	promises []string
	leftOut  []string
}

func agentDraftPath(ticket string) string { return ticketDraftsDir + ticket + agentDraftSuffix }

// agentDraftFile reports whether rel is a draft of promises an agent may write while a task is active
// (CLI-INV-248): git ignores it, and it counts only after a person's yes. A link is never one: rel is
// already resolved, so one that is left points at what does not exist yet, and a write would create that.
func agentDraftFile(root, rel string) bool {
	if !agentDraftRE.MatchString(rel) {
		return false
	}
	for _, p := range []string{".proofbound", strings.TrimSuffix(ticketDraftsDir, "/"), rel} {
		if info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(p))); err == nil && info.Mode()&os.ModeSymlink != 0 || err != nil && !errors.Is(err, os.ErrNotExist) {
			return false
		}
	}
	return true
}

// readAgentDraft reads the draft for ticket: every line that is not empty is a promise or is left out.
func readAgentDraft(ctx context.Context, root, ticket string) (*agentDraft, error) {
	file := agentDraftPath(ticket)
	var info os.FileInfo
	for _, p := range []string{".proofbound", strings.TrimSuffix(ticketDraftsDir, "/"), file} {
		var err error
		info, err = os.Lstat(filepath.Join(root, filepath.FromSlash(p)))
		switch {
		case errors.Is(err, os.ErrNotExist):
			return nil, fmt.Errorf("there is no draft %s: ask the agent to read %s and write it there, one promise on a line, or give the sentences here", file, ticket)
		case err != nil:
			return nil, err
		case info.Mode()&os.ModeSymlink != 0:
			return nil, fmt.Errorf("%s is a symbolic link; the draft must be a file of its own", p)
		}
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a file", file)
	}
	if info.Size() > agentDraftBytes {
		return nil, fmt.Errorf("%s is larger than %d KB", file, agentDraftBytes>>10)
	}
	if !gitIgnores(ctx, root, file) {
		return nil, fmt.Errorf("git does not ignore %s, so a draft could be committed: add the line %s to .gitignore, or take the file out of git", file, ticketDraftsDir)
	}
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
	if err != nil {
		return nil, err
	}
	if !utf8.Valid(raw) {
		return nil, fmt.Errorf("%s is not UTF-8 text", file)
	}
	d := &agentDraft{file: file, raw: raw}
	for i, line := range strings.Split(strings.TrimPrefix(string(raw), "\ufeff"), "\n") {
		line = strings.TrimSpace(strings.ReplaceAll(strings.TrimSuffix(line, "\r"), "\t", " "))
		if line == "" {
			continue
		}
		if at := leftOutRE.FindStringIndex(line); at != nil {
			d.leftOut = append(d.leftOut, line[at[1]:])
			continue
		}
		if why := badSentence(line); why != "" {
			return nil, fmt.Errorf("line %d of %s: %s", i+1, file, why)
		}
		d.promises = append(d.promises, line)
	}
	if len(d.promises) == 0 {
		return nil, fmt.Errorf("%s holds no promise: one on a line", file)
	}
	if len(d.promises) > agentDraftMost || len(d.leftOut) > agentDraftMost {
		return nil, fmt.Errorf("%s holds %d promises and %d left out; %d of each is the most, and a story that large is better split", file, len(d.promises), len(d.leftOut), agentDraftMost)
	}
	return d, nil
}

// readFrom checks --from and, when no sentence was given, reads the draft into p (the only time).
func (p *promiseArgs) readFrom(ctx context.Context, root string) error {
	if p.from == "" {
		return nil
	}
	if !fromTicketRE.MatchString(p.from) {
		return fmt.Errorf("--from %s: give the ticket's name, not its address: letters, digits, _ and -, for example SHOP-123 or '#42'", jira.Visible(p.from))
	}
	if len(p.sentences) > 0 {
		return nil
	}
	d, err := readAgentDraft(ctx, root, p.from)
	if err != nil {
		return err
	}
	p.draft, p.sentences = d, append([]string{}, d.promises...)
	return nil
}

// readyFor says why the command would fail for the person it is printed for, or nil: an agent can still
// correct its draft or the command, the person only loses time.
func (p promiseArgs) readyFor(ctx context.Context, root string) error {
	kit, profile, err := promiseKit(ctx, root)
	if err != nil {
		return err
	}
	if p.add != "" {
		if _, err := readAddable(ctx, root, kit, p.add); err != nil {
			return err
		}
		return promisedFromKept(ctx, root, p.add)
	}
	name, err := p.newName()
	if err != nil {
		return err
	}
	return p.badNewChange(ctx, root, name, profile, kit)
}

// promisedFromKept refuses where git ignores the record of an existing change.
func promisedFromKept(ctx context.Context, root, name string) error {
	dir, _ := specFolder(root, name)
	return notIgnored(ctx, root, dir+"/"+promisedFromFile)
}

// sayFrom is the notice, before the first question (CLI-INV-245).
func (a *asker) sayFrom(root string, p promiseArgs) {
	if p.from == "" {
		return
	}
	if p.draft != nil {
		a.say("\nThese words are from a draft, %s. An agent may have written it.\n", p.draft.file)
	} else {
		a.say("\nThese words are said to come from %s.\n", p.from)
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(agentDraftPath(p.from)))); err == nil {
			a.say("There is a draft too, %s. It was not read, and stays.\n", agentDraftPath(p.from))
		}
	}
	a.say("Proofbound has not read %s. Open the ticket and compare before you say yes.\n", p.from)
	for _, s := range p.sentences {
		a.say("  %s\n", jira.Visible(s))
	}
	if p.draft != nil && len(p.draft.leftOut) > 0 {
		a.say("Left out, the draft says:\n")
		for _, s := range p.draft.leftOut {
			a.say("  %s\n", jira.Visible(s))
		}
	}
}

func (a *asker) sayFromAgain(p promiseArgs) {
	if p.from != "" {
		a.say("Said to come from %s, which Proofbound has not read.\n", p.from)
	}
}

// fromName is the change's name for a ticket, or "".
func fromName(ticket string) string {
	name := strings.ToLower(ticket)
	if !promiseNameRE.MatchString(name) || len(name) < 2 {
		return ""
	}
	return name
}

// subject ends with the ticket, where a tracker that links commits by key finds it.
func (p promiseArgs) subject(s string) string {
	if p.from != "" {
		s += " (" + p.from + ")"
	}
	return s
}

// promisedFrom is the change's promised-from.txt with promises first to first+n-1 said to come from ticket.
func promisedFrom(old, ticket string, first, n int) string {
	if old == "" {
		old = promisedFromHead
	} else if !strings.HasSuffix(old, "\n") {
		old += "\n"
	}
	for i := 0; i < n; i++ {
		old += ticket + " " + strconv.Itoa(first+i) + "\n"
	}
	return old
}

// dropDraft removes the draft once its promises are committed, unless it now holds something else.
func (a *asker) dropDraft(root string, d *agentDraft) error {
	if d == nil {
		return nil
	}
	path := filepath.Join(root, filepath.FromSlash(d.file))
	now, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !bytes.Equal(now, d.raw) {
		a.say("%s changed while you were answering, so it stays. What was committed is what you were shown.\n", d.file)
		return nil
	}
	return os.Remove(path)
}

// addSentence and dropSentence change the list at the question: comparing with a ticket is where a
// missing or an extra promise is found.
func addSentence(a *asker, sentences []string) ([]string, error) {
	for {
		got, err := a.ask("The promise:")
		if err != nil {
			return nil, err
		}
		if why := badSentence(got); why != "" {
			a.say("%s\n", why)
			continue
		}
		return append(sentences, got), nil
	}
}

func dropSentence(a *asker, sentences []string) ([]string, error) {
	if len(sentences) == 1 {
		a.say("It is the only one. Answer n to make nothing.\n")
		return sentences, nil
	}
	n, err := whichSentence(a, sentences)
	if err != nil {
		return nil, err
	}
	return append(append([]string{}, sentences[:n-1]...), sentences[n:]...), nil
}

// fromSaid is one line for each ticket the change's promises are said to come from, as the files stand
// at rev. What is not a ticket and a promise of the spec is left out (CLI-INV-247).
func fromSaid(ctx context.Context, root, rev string, names []string) []string {
	var out []string
	for _, name := range names {
		if c, _, ok := sdd.SplitSlice(name); ok {
			name = c
		}
		dirs := specDirsAt(ctx, root, rev, name)
		if len(dirs) == 0 {
			continue
		}
		dir := dirs[0]
		raw, err := gitBytes(ctx, root, "show", rev+":"+dir+"/"+promisedFromFile)
		if err != nil {
			continue
		}
		kit, spec := sdd.KitSpecKit, dir+"/spec.md"
		if strings.HasPrefix(dir, "openspec/") {
			kit, spec = sdd.Kit, dir+"/specs/"+name+"/spec.md"
		}
		text, err := gitBytes(ctx, root, "show", rev+":"+spec)
		if err != nil {
			continue
		}
		have := map[string]bool{}
		ps, _ := sdd.ReadPromises(kit, string(text))
		for _, p := range ps {
			have[p.Name] = true
		}
		var tickets []string
		of := map[string][]string{}
		for _, m := range promisedFromRE.FindAllStringSubmatch(string(raw), -1) {
			n, _ := strconv.Atoi(m[2])
			label := newPromises(kit, name, n, []string{""})[0].name
			if !have[label] || containsString(of[m[1]], label) {
				continue
			}
			if of[m[1]] == nil {
				tickets = append(tickets, m[1])
			}
			of[m[1]] = append(of[m[1]], label)
		}
		for _, t := range tickets {
			verb := " are"
			if len(of[t]) == 1 {
				verb = " is"
			}
			who := ""
			if len(names) > 1 {
				who = name + ": "
			}
			out = append(out, who+strings.Join(of[t], ", ")+verb+" said to come from "+t+"; Proofbound has not read it")
		}
	}
	return out
}

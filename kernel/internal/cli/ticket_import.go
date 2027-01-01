package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/kamisrini/proofbound/kernel/internal/connector/intent/sdd"
	"github.com/kamisrini/proofbound/kernel/internal/jira"
)

const ticketDraftShape = "proofbound.ticket-draft.v1"

// ticketDraft is an import that is not confirmed yet. It holds ticket text, so it lives where git does
// not look (CLI-INV-220).
type ticketDraft struct {
	Schema     string         `json:"schema"`
	Base       string         `json:"base"`                // the digest of the record the import started from
	SpecBase   string         `json:"spec_base,omitempty"` // and of the spec file it read
	Record     ticketRecord   `json:"record"`              // what confirm will commit, but for the promises
	Promises   []draftPromise `json:"promises"`
	Dropped    []draftDropped `json:"dropped,omitempty"`
	RetiredNow []draftPromise `json:"retired_now,omitempty"`
	NotRead    []string       `json:"not_read,omitempty"`
	Next       int            `json:"next"`
	Unanswered int            `json:"unanswered"` // suggestions with no answer: confirm refuses
}

type draftPromise struct {
	ticketPromise
	Text string `json:"text"`
	// Was is the wording committed before, when this import changes it; New says the number is new.
	Was string `json:"was,omitempty"`
	New bool   `json:"new,omitempty"`
}

type draftDropped struct {
	ticketDropped
	Text string `json:"text"`
}

func ticketDraftPath(key string) string {
	return ticketDraftsDir + "ticket-" + ticketChange(key) + ".json"
}

func (d *ticketDraft) save(root string) error {
	raw, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(root, filepath.FromSlash(ticketDraftPath(d.Record.Key)))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o600)
}

func (d *ticketDraft) at(n int) int {
	for i := range d.Promises {
		if d.Promises[i].Number == n {
			return i
		}
	}
	return -1
}

func (d *ticketDraft) add(text, from, criterion, comment string) {
	d.Promises = append(d.Promises, draftPromise{ticketPromise: ticketPromise{Number: d.Next, From: from, Criterion: criterion, Comment: comment}, Text: text, New: true})
	d.Next++
}

// reword gives promise i other words, keeping what it replaced.
func (d *ticketDraft) reword(i int, text, from, comment string) {
	p := &d.Promises[i]
	if !p.New && p.Was == "" && p.Text != text {
		p.Was = p.Text
	}
	if p.Was == text {
		p.Was = ""
	}
	p.Text, p.From = text, from
	if comment != "" {
		p.Comment = comment
	}
}

// ticketKit is the repository's kit, from its profile.
func ticketKit(root string) (kit string, profile []byte, err error) {
	profile, err = os.ReadFile(filepath.Join(root, filepath.FromSlash(sdd.ProfilePath)))
	if err != nil {
		return "", nil, fmt.Errorf("%s cannot be read: run `proofbound init jira` first", sdd.ProfilePath)
	}
	kit, at, ok := sdd.KitOf(profile)
	switch {
	case !ok:
		return "", nil, fmt.Errorf("%s is invalid", sdd.ProfilePath)
	case kit == sdd.Kit && at != "openspec/changes", kit == sdd.KitSpecKit && at != "specs":
		return "", nil, fmt.Errorf("%s keeps changes in %s; the import writes only to openspec/changes or specs", sdd.ProfilePath, printableUnit(at))
	}
	return kit, profile, nil
}

// ticketSpecPath is the spec file the import writes for change.
func ticketSpecPath(kit, change string) string {
	if kit == sdd.Kit {
		return "openspec/changes/" + change + "/specs/" + change + "/spec.md"
	}
	return "specs/" + change + "/spec.md"
}

// promiseLabel is how a promise of an imported change is named on screen.
func promiseLabel(kit string, n int) string {
	if kit == sdd.Kit {
		return fmt.Sprintf("promise %d", n)
	}
	return fmt.Sprintf("FR-%03d", n)
}

// earlierImport is what an import before this one left: its record, today's wording by number, and
// what a person wrote in the imported part of the spec.
type earlierImport struct {
	record ticketRecord
	words  map[int]string
	parts  ticketParts
}

// readEarlier reads it, and refuses a folder the import did not write (spec §8).
func readEarlier(root, kit, key string) (earlierImport, error) {
	e := earlierImport{words: map[int]string{}}
	rec, found, err := readTicketRecord(root, key)
	if err != nil {
		return e, err
	}
	change := ticketChange(key)
	dir, archived := specFolder(root, change)
	imported := found && (len(rec.Promises) > 0 || len(rec.Retired) > 0)
	switch {
	case dir != "" && !imported:
		return e, fmt.Errorf("%s exists and no ticket record explains it: it is somebody's own spec, so it is left alone", dir)
	case archived:
		return e, fmt.Errorf("%s is archived, so its promises are settled; write a new ticket for a new promise", dir)
	case dir != "" && strings.HasPrefix(dir, "openspec/") != (kit == sdd.Kit):
		return e, fmt.Errorf("%s was imported for the other kind of spec; the profile now says %s", dir, kit)
	}
	e.record = rec
	if dir == "" {
		return e, nil
	}
	known := map[int]bool{}
	for _, p := range rec.Promises {
		known[p.Number] = true
	}
	ps, err := folderPromises(root, dir)
	if err != nil {
		return e, err
	}
	for _, p := range ps {
		n, ok := ticketNumber(p)
		if !ok || !known[n] {
			return e, fmt.Errorf("%s holds %s, which no import wrote; move it to a change of its own, or add it again with [a] at `proofbound ticket confirm`", dir, printableUnit(p.Name))
		}
		e.words[n] = p.Statement
	}
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(ticketSpecPath(kit, change))))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return e, err
	}
	e.parts = splitTicketRegion(kit, string(raw), rec.Dropped)
	return e, nil
}

// jiraSays puts Jira's refusal in words a person can act on.
func jiraSays(what string, err error) error {
	if errors.Is(err, jira.ErrLogin) {
		return fmt.Errorf("%s: %w; check %s and %s", what, err, envJiraEmail, envJiraToken)
	}
	return fmt.Errorf("%s: %w", what, err)
}

func criteriaFields(cfg jiraConfig) []string {
	var out []string
	for _, p := range cfg.Criteria {
		if p.Field != "" {
			out = append(out, p.Field)
		}
	}
	return out
}

// ticketCriteria reads a ticket's criteria from the first configured place that holds any text.
func ticketCriteria(cfg jiraConfig, is jira.Issue) (jira.Criteria, string) {
	for _, p := range cfg.Criteria {
		var d jira.Doc
		if p.Field != "" {
			d = jira.Parse(is.Fields[p.Field])
		} else {
			d, _ = is.Description.Section(p.Heading)
		}
		if !d.Empty() {
			return d.Criteria(), p.String()
		}
	}
	return jira.Criteria{}, ""
}

// fromDescription is where lines came from when no configured place held criteria.
const fromDescription = "no criteria found; the description's lines"

// importCriteria is ticketCriteria, or the description's lines for the person to pick from.
func importCriteria(cfg jiraConfig, is jira.Issue) (jira.Criteria, string) {
	c, from := ticketCriteria(cfg, is)
	if from != "" {
		return c, from
	}
	all := is.Description.Criteria()
	for _, i := range all.Items {
		c.NotRead = append(c.NotRead, i.Text)
	}
	c.NotRead = append(c.NotRead, all.NotRead...)
	return c, fromDescription
}

// criteriaDigests are the digests of every line of the criteria, read as one or not.
func criteriaDigests(c jira.Criteria) []string {
	out := []string{}
	for _, i := range c.Items {
		out = append(out, textSHA(i.Text))
	}
	for _, l := range c.NotRead {
		out = append(out, textSHA(l))
	}
	return out
}

func ticketImport(ctx context.Context, root string, t ticketArgs, output io.Writer) error {
	a, err := newAsker(output)
	if err != nil {
		return err
	}
	cfg, err := readJiraConfig(root)
	if err != nil {
		return err
	}
	if p := ticketDraftPath(t.key); !gitIgnores(ctx, root, p) {
		return fmt.Errorf("git does not ignore %s, where the ticket's words are kept until you confirm; add the line %s to .gitignore", p, ticketDraftsDir)
	}
	kit, profile, err := ticketKit(root)
	if err != nil {
		return err
	}
	earlier, err := readEarlier(root, kit, t.key)
	if err != nil {
		return err
	}
	breaks := earlier.record.Breaks
	if t.breaks != "" {
		if breaks, err = promiseRef(root, t.breaks); err != nil {
			return fmt.Errorf("--breaks: %w", err)
		}
	}
	client, err := jiraClient(cfg)
	if err != nil {
		return err
	}

	// Everything is read before anything is asked or kept: a failure leaves no half draft.
	is, err := client.Issue(ctx, t.key, criteriaFields(cfg)...)
	if err != nil {
		return jiraSays(t.key, err)
	}
	if is.Key != t.key {
		return fmt.Errorf("%s has moved: it is now %s; import that", t.key, is.Key)
	}
	if is.Level != 0 {
		return wrongLevel(ctx, client, is)
	}
	comments, total, err := client.Comments(ctx, t.key)
	if err != nil {
		return jiraSays(t.key+"'s comments", err)
	}
	criteria, from := importCriteria(cfg, is)
	parents := parentCriteria(ctx, client, cfg, is)

	change := ticketChange(t.key)
	a.say("%s (%s) on %s, last changed %s\n", is.Key, jira.Visible(is.Type), cfg.Site, jira.Visible(is.Updated))
	owner, _ := sdd.OwnerOf(profile, ticketSpecPath(kit, change))
	a.say("Owner of its promises: %s (from %s).", jira.Visible(owner), sdd.ProfilePath)
	if is.Reporter != "" && is.Reporter != owner {
		a.say(" The ticket's reporter is %s; Proofbound does not use that unless you write it there.", jira.Visible(is.Reporter))
	}
	a.say("\n")
	for _, line := range parents {
		a.say("%s\n", line)
	}

	d := &ticketDraft{Schema: ticketDraftShape, Base: fileSHA(root, ticketRecordPath(t.key)), SpecBase: fileSHA(root, ticketSpecPath(kit, change)), NotRead: criteria.NotRead, Record: ticketRecord{
		Schema: ticketShape, Key: t.key, Site: cfg.Site, Type: is.Type, Parent: is.Parent,
		ReadAt: time.Now().UTC().Format(time.RFC3339), Updated: is.Updated, CriteriaFrom: from,
		Criteria: criteriaDigests(criteria), Breaks: breaks, Links: earlier.record.Links, RefusedSuggestions: earlier.record.RefusedSuggestions,
	}}
	if err := matchCriteria(a, kit, d, criteria, earlier); err != nil {
		return err
	}
	for _, i := range criteria.Items {
		for _, u := range i.Unread {
			a.say("\nNot read: a part of kind %s inside %q. Look at the ticket: the promise may be missing something.\n", jira.Visible(u), jira.Visible(i.Text))
		}
	}
	if len(d.Promises) > 0 {
		a.say("\nPromises so far:\n")
		sayPromises(a, kit, d)
	}
	if len(criteria.Items) == 0 {
		noCriteria(ctx, a, client, cfg, from)
	}
	sayNotRead(a, d)

	answered := map[string]bool{}
	for _, c := range earlier.record.Comments {
		if c.Answered {
			answered[c.ID+" "+c.SHA256] = true
		}
	}
	var fresh []jira.Comment
	for _, c := range comments {
		sha := textSHA(c.Text)
		was := answered[c.ID+" "+sha]
		d.Record.Comments = append(d.Record.Comments, ticketComment{ID: c.ID, SHA256: sha, Answered: was})
		if !was {
			fresh = append(fresh, c)
		}
	}
	err = askAboutComments(ctx, root, a, kit, cfg, t.noAI, d, comments, fresh, total)
	if err == nil && len(d.Promises) == 0 {
		a.say("\nThis ticket has no promise yet. Write at least one.\n")
		err = editPromises(a, kit, d)
		if err == nil && len(d.Promises) == 0 {
			err = errStopped
		}
	}
	if a.err != nil {
		return a.err
	}
	if errors.Is(err, errStopped) {
		d.Unanswered = max(d.Unanswered, 1)
	}
	if serr := d.save(root); serr != nil {
		return serr
	}
	if errors.Is(err, errStopped) {
		return fmt.Errorf("%w; nothing was agreed. Run `proofbound ticket import %s` again", err, t.key)
	} else if err != nil {
		return err
	}
	a.say("\n%d promise(s) ready; nothing is in the spec yet.\nnext: proofbound ticket confirm %s   # shows the list; there you can also add, reword or drop one\n", len(d.Promises), t.key)
	return a.err
}

// wrongLevel refuses a group or a sub-task, by its level, and names what to import instead.
func wrongLevel(ctx context.Context, client *jira.Client, is jira.Issue) error {
	kind := jira.Visible(is.Type)
	if is.Level < 0 {
		return fmt.Errorf("%s is a sub-task (%s): it says how work is done, not what is promised. Import its parent, %s", is.Key, kind, orWords(is.Parent, "which Jira did not name"))
	}
	kids, err := client.Children(ctx, is.Key)
	if err != nil {
		return fmt.Errorf("%s is a group (%s), not one change; import its stories (they could not be listed: %v)", is.Key, kind, err)
	}
	var lines []string
	for _, k := range kids {
		lines = append(lines, "  "+k.Key+"  "+jira.Visible(k.Summary))
	}
	if len(lines) == 0 {
		lines = []string{"  (Jira lists none under it)"}
	}
	return fmt.Errorf("%s is a group (%s), not one change; import one of these instead:\n%s\nIts own criteria are listed by `proofbound ticket report %s`", is.Key, kind, strings.Join(lines, "\n"), is.Key)
}

func orWords(s, or string) string {
	if s == "" {
		return or
	}
	return s
}

// parentCriteria says which levels above have criteria of their own (spec §6).
func parentCriteria(ctx context.Context, client *jira.Client, cfg jiraConfig, is jira.Issue) []string {
	var out []string
	seen := map[string]bool{is.Key: true}
	for key := is.Parent; key != "" && !seen[key] && len(seen) < 10; {
		seen[key] = true
		p, err := client.Issue(ctx, key, criteriaFields(cfg)...)
		if err != nil {
			return append(out, fmt.Sprintf("Its parent %s could not be read (%v), so its criteria are not counted here.", key, err))
		}
		if c, _ := ticketCriteria(cfg, p); len(c.Items)+len(c.NotRead) > 0 {
			out = append(out, fmt.Sprintf("Its parent %s (%s) has %d criteria of its own. They are not promises of this story: `proofbound ticket report %s` lists them.", key, jira.Visible(p.Type), len(c.Items)+len(c.NotRead), key))
		}
		key = p.Parent
	}
	return out
}

// matchCriteria turns the criteria into promises (spec §3), and on a later import keeps every number
// for life (spec §5, CLI-INV-226).
func matchCriteria(a *asker, kit string, d *ticketDraft, c jira.Criteria, earlier earlierImport) error {
	rec := earlier.record
	d.Record.Retired = append([]int{}, rec.Retired...)
	for _, n := range rec.Retired {
		d.Next = max(d.Next, n)
	}
	var old []draftPromise
	for _, p := range rec.Promises {
		d.Next = max(d.Next, p.Number)
		if words, ok := earlier.words[p.Number]; ok {
			old = append(old, draftPromise{ticketPromise: p, Text: words})
		} else {
			d.Record.Retired = append(d.Record.Retired, p.Number) // its line is gone from the spec
		}
	}
	d.Next++
	taken := map[int]bool{}
	take := func(sha string) bool {
		for i, p := range old {
			if !taken[i] && p.Criterion == sha {
				taken[i] = true
				d.Promises = append(d.Promises, p)
				return true
			}
		}
		return false
	}
	// A dropped criterion stays dropped, in the order and the words the spec has: a person may have
	// reworded it to keep the ticket's own words out of git.
	stays := make([]bool, len(rec.Dropped))
	wasDropped := func(sha string) bool {
		for i, x := range rec.Dropped {
			if !stays[i] && x.Criterion == sha {
				stays[i] = true
				return true
			}
		}
		return false
	}
	var news []string
	for _, item := range c.Items {
		if sha := textSHA(item.Text); !take(sha) && !wasDropped(sha) {
			news = append(news, item.Text)
		}
	}
	for _, l := range c.NotRead {
		if sha := textSHA(l); !take(sha) {
			wasDropped(sha)
		}
	}
	for i, x := range rec.Dropped {
		if stays[i] {
			text := ""
			if i < len(earlier.parts.dropped) {
				text = earlier.parts.dropped[i]
			}
			d.Dropped = append(d.Dropped, draftDropped{ticketDropped: x, Text: text})
		}
	}
	for _, text := range news {
		var open []int // earlier promises whose criterion is gone or changed
		for i, p := range old {
			if !taken[i] && p.Criterion != "" {
				open = append(open, i)
			}
		}
		if len(open) == 0 {
			d.add(text, fromTicket, textSHA(text), "")
			continue
		}
		a.say("\nNew or changed in the ticket's criteria:\n  %s\nIs it one of these promises, reworded?\n", jira.Visible(text))
		letters := []string{}
		for _, i := range open {
			a.say("  %s  %s\n", promiseLabel(kit, old[i].Number), jira.Visible(old[i].Text))
			letters = append(letters, strconv.Itoa(old[i].Number))
		}
		got, err := a.choose(fmt.Sprintf("[%s] that promise, reworded   [n] a new promise", strings.Join(letters, "/")), append(letters, "n")...)
		if err != nil {
			return fmt.Errorf("%w; nothing was kept", err)
		}
		if got == "n" {
			d.add(text, fromTicket, textSHA(text), "")
			continue
		}
		for _, i := range open {
			if strconv.Itoa(old[i].Number) == got {
				taken[i] = true
				d.Promises = append(d.Promises, old[i])
				k := len(d.Promises) - 1
				d.reword(k, text, fromTicket, "")
				d.Promises[k].Criterion = textSHA(text)
			}
		}
	}
	for i, p := range old {
		switch {
		case taken[i]:
		case p.Criterion == "": // from a comment or written by hand: carried forward
			d.Promises = append(d.Promises, p)
		default:
			d.RetiredNow = append(d.RetiredNow, p)
			d.Record.Retired = append(d.Record.Retired, p.Number)
		}
	}
	sort.SliceStable(d.Promises, func(i, j int) bool { return d.Promises[i].Number < d.Promises[j].Number })
	return nil
}

// noCriteria says where it looked, and which field may hold them; nothing is invented.
func noCriteria(ctx context.Context, a *asker, client *jira.Client, cfg jiraConfig, from string) {
	if from != fromDescription {
		a.say("\nThe criteria (%s) hold no list, clause or Given/When/Then that is read as one, so none of their lines is a promise by itself.\n", jira.Visible(from))
		return
	}
	var places []string
	for _, p := range cfg.Criteria {
		places = append(places, p.String())
	}
	a.say("\nNo acceptance criteria found (looked in: %s).\n", jira.Visible(strings.Join(places, ", ")))
	if fields, err := client.FieldNames(ctx); err == nil {
		for _, f := range fields {
			if name := strings.ToLower(f.Name); strings.Contains(name, "acceptance") || strings.Contains(name, "criteria") {
				a.say("This site has a field named %q. To read it, add {\"field\": %q} to \"criteria\" in %s.\n", jira.Visible(f.Name), jira.Visible(f.ID), jiraConfigPath)
			}
		}
	}
}

func sayPromises(a *asker, kit string, d *ticketDraft) {
	for _, p := range d.Promises {
		note := ""
		switch {
		case p.Was != "":
			note = "   (changed; it was: " + jira.Visible(p.Was) + ")"
		case p.From != fromTicket:
			note = "   (from " + p.From + ")"
		}
		a.say("  %s  %s%s\n", promiseLabel(kit, p.Number), jira.Visible(p.Text), note)
	}
}

func sayNotRead(a *asker, d *ticketDraft) {
	if len(d.NotRead) == 0 {
		return
	}
	a.say("\nNot read as a criterion:\n")
	for i, l := range d.NotRead {
		a.say("  %d: %s\n", i+1, jira.Visible(l))
	}
	a.say("A list under a bold title, such as \"Out of scope\", is never read as criteria. If one is a promise, pick it with [p] at `ticket confirm`.\n")
}

// editPromises lets the person add, reword, drop or pick until they are done.
func editPromises(a *asker, kit string, d *ticketDraft) error {
	for {
		got, err := a.ask("[a] add   [r N] reword   [d N] drop   [p N] pick a line that was not read   [l] list   [done]")
		if err != nil {
			return err
		}
		cmd, arg, _ := strings.Cut(strings.ToLower(got), " ")
		n, _ := strconv.Atoi(strings.TrimSpace(arg))
		i := d.at(n)
		switch {
		case cmd == "done":
			return nil
		case cmd == "l":
			sayPromises(a, kit, d)
			sayNotRead(a, d)
		case cmd == "a":
			text, err := a.words("The promise, on one line:")
			if err != nil {
				return err
			}
			d.add(text, fromTerminal, "", "")
		case cmd == "p" && n >= 1 && n <= len(d.NotRead):
			line := d.NotRead[n-1]
			if why := badPromiseText(line); why != "" {
				a.say("%s\n", why)
				continue
			}
			for j, x := range d.Dropped {
				if x.Criterion == textSHA(line) { // picked again after it was dropped
					d.Dropped = append(d.Dropped[:j], d.Dropped[j+1:]...)
					break
				}
			}
			d.add(line, fromTicketPicked, textSHA(line), "")
			a.say("Added: %s\n", jira.Visible(line))
		case cmd == "r" && i >= 0:
			a.say("Now: %s\n", jira.Visible(d.Promises[i].Text))
			text, err := a.words("New wording:")
			if err != nil {
				return err
			}
			d.reword(i, text, rewordedFrom(d.Promises[i].From), "")
		case cmd == "d" && i >= 0:
			p := d.Promises[i]
			if p.Criterion != "" {
				reason, err := a.words("This came from the ticket's criteria. Why is it not promised?")
				if err != nil {
					return err
				}
				d.Dropped = append(d.Dropped, draftDropped{ticketDropped: ticketDropped{Criterion: p.Criterion, Reason: reason}, Text: p.Text})
			}
			d.Promises = append(d.Promises[:i], d.Promises[i+1:]...)
			d.Record.Retired = append(d.Record.Retired, p.Number)
			if !p.New {
				d.RetiredNow = append(d.RetiredNow, p)
			}
			a.say("Dropped %s.\n", promiseLabel(kit, p.Number))
		default:
			a.say("That is not one of the choices, or there is no such number.\n")
		}
	}
}

func rewordedFrom(from string) string {
	switch from {
	case fromModel, fromModelReworded:
		return fromModelReworded
	case fromTerminal:
		return fromTerminal
	}
	return fromTicketReworded
}

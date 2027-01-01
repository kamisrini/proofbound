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
	"strings"

	"github.com/kamisrini/proofbound/kernel/internal/connector/intent/sdd"
	"github.com/kamisrini/proofbound/kernel/internal/jira"
)

// The imported part of a spec file stands between two comment lines; what a person writes outside
// them is kept when the ticket is imported again.
const (
	ticketRegionWord  = "proofbound:ticket:"
	ticketRegionBegin = "<!-- " + ticketRegionWord + "begin -->"
	ticketRegionEnd   = "<!-- " + ticketRegionWord + "end -->"
)

// ticketRegion renders the promises as kit's spec lines, then what was not promised. It holds no
// date, so importing an unchanged ticket again changes no digest (CLI-INV-226).
func ticketRegion(kit string, rec ticketRecord, promises []draftPromise, dropped []draftDropped) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\nPromises agreed from %s (https://%s/browse/%s). `proofbound ticket confirm` writes this part.\n\n", ticketRegionBegin, rec.Key, rec.Site, rec.Key)
	if kit == sdd.Kit {
		b.WriteString("## ADDED Requirements\n")
		for _, p := range promises {
			fmt.Fprintf(&b, "\n### Requirement: %s promise %d\n%s\n", rec.Key, p.Number, p.Text)
		}
	} else {
		b.WriteString("## Requirements\n\n")
		for _, p := range promises {
			fmt.Fprintf(&b, "- **FR-%03d**: %s\n", p.Number, p.Text)
		}
	}
	if len(dropped) > 0 {
		b.WriteString("\n## Not promised\n\n")
		for _, x := range dropped {
			fmt.Fprintf(&b, "- Left out: %s (why: %s)\n", x.Text, x.Reason)
		}
	}
	b.WriteString(ticketRegionEnd + "\n")
	return b.String()
}

// ticketSpec puts the region into the spec file as it stands (old is "" for a new one).
func ticketSpec(key, old, region string) (string, error) {
	if old == "" {
		return "# " + key + "\n\n" + region, nil
	}
	old = strings.ReplaceAll(old, "\r\n", "\n")
	begin, end := strings.Index(old, ticketRegionBegin), strings.Index(old, ticketRegionEnd+"\n")
	if strings.Count(old, ticketRegionBegin) != 1 || strings.Count(old, ticketRegionEnd) != 1 || end < begin || begin < 0 {
		return "", fmt.Errorf("the spec no longer has the two lines that mark its imported part (%s and %s); put them back around the promises", ticketRegionBegin, ticketRegionEnd)
	}
	return old[:begin] + region + old[end+len(ticketRegionEnd)+1:], nil
}

// readsBack checks, with the reader sync uses, that spec holds exactly these promises: same numbers,
// same words, none besides (CLI-INV-225). They are compared by number: the record sorts OpenSpec ids
// as text, where promise 10 comes before promise 2 (spec review L6).
func readsBack(kit, spec string, promises []draftPromise) error {
	got, cause := sdd.ReadPromises(kit, spec)
	words := map[int]string{}
	for _, p := range got {
		if n, ok := ticketNumber(p); ok {
			words[n] = p.Statement
		}
	}
	for _, p := range promises {
		if words[p.Number] != p.Text {
			if cause != "" {
				cause = " (" + cause + ")"
			}
			return fmt.Errorf("%s would not be read back as you agreed it%s; reword it: %s", promiseLabel(kit, p.Number), cause, jira.Visible(p.Text))
		}
	}
	if cause != "" {
		return fmt.Errorf("the spec would not be read (%s)", cause)
	}
	if len(got) != len(promises) {
		return errors.New("the spec holds a promise outside its imported part; move it to a change of its own, or add it here with [a]")
	}
	return nil
}

func readTicketDraft(root, key string) (*ticketDraft, error) {
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(ticketDraftPath(key))))
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("nothing to confirm: run `proofbound ticket import %s` first", key)
	} else if err != nil {
		return nil, err
	}
	var d ticketDraft
	if err := json.Unmarshal(raw, &d); err != nil || d.Schema != ticketDraftShape || d.Record.Key != key || d.Record.Schema != ticketShape || !jira.ValidSite(d.Record.Site) {
		return nil, fmt.Errorf("the draft of %s cannot be read; import it again", key)
	}
	return &d, nil
}

// checkTicketDraft refuses a draft no import could have left: it is only a file.
func checkTicketDraft(kit string, d *ticketDraft) error {
	if d.Unanswered > 0 {
		return fmt.Errorf("%d question(s) about the comments have no answer; run `proofbound ticket import %s` again", d.Unanswered, d.Record.Key)
	}
	if len(d.Promises) == 0 {
		return errors.New("there is no promise to write; import the ticket again, or add one with [e]")
	}
	used := map[int]bool{}
	for _, n := range d.Record.Retired {
		used[n] = true
	}
	for _, p := range d.Promises {
		if p.Number < 1 || p.Number >= d.Next || used[p.Number] {
			return fmt.Errorf("%s has a number that is not free; import the ticket again", promiseLabel(kit, p.Number))
		}
		used[p.Number] = true
		if why := badPromiseText(p.Text); why != "" {
			return fmt.Errorf("%s cannot be written yet. %s Reword it", promiseLabel(kit, p.Number), why)
		}
		switch p.From {
		case fromTicket, fromTicketReworded, fromTicketPicked, fromTerminal, fromModel, fromModelReworded:
		default:
			return fmt.Errorf("%s does not say where its words came from; import the ticket again", promiseLabel(kit, p.Number))
		}
	}
	for _, x := range d.Dropped {
		if badPromiseText(x.Text) != "" || badPromiseText(x.Reason) != "" {
			return errors.New("a dropped criterion, or its reason, holds a character that cannot be written; drop it again with another reason")
		}
	}
	return nil
}

// ticketConfirm shows the whole list again, so an edit made to the draft in between is seen, asks
// once, and writes (CLI-INV-225).
func ticketConfirm(_ context.Context, root string, t ticketArgs, output io.Writer) error {
	a, err := newAsker(output)
	if err != nil {
		return err
	}
	kit, _, err := ticketKit(root)
	if err != nil {
		return err
	}
	d, err := readTicketDraft(root, t.key)
	if err != nil {
		return err
	}
	if _, err := readEarlier(root, kit, t.key); err != nil {
		return err
	}
	if cfg, err := readJiraConfig(root); err != nil {
		return err
	} else if cfg.Site != d.Record.Site {
		return fmt.Errorf("the draft came from %s, and the project now uses %s; import the ticket again", d.Record.Site, cfg.Site)
	}
	if d.Base != ticketRecordDigest(root, t.key) {
		return fmt.Errorf("%s changed since this draft was made; import the ticket again", ticketRecordPath(t.key))
	}
	if d.Unanswered > 0 {
		return checkTicketDraft(kit, d)
	}
	for {
		sayConfirm(a, kit, d)
		got, err := a.choose(fmt.Sprintf("Write these %d promise(s)? [y] yes   [n] no   [e] change the list", len(d.Promises)), "y", "n", "e")
		if err != nil {
			return fmt.Errorf("%w; nothing was written", err)
		}
		if got == "n" {
			a.say("Nothing was written. The draft is kept.\n")
			return a.err
		}
		if got == "e" {
			if err := editPromises(a, kit, d); err != nil && !errors.Is(err, errStopped) {
				return err
			}
			if err := d.save(root); err != nil {
				return err
			}
			continue
		}
		break
	}
	if a.err != nil {
		return a.err
	}
	if err := checkTicketDraft(kit, d); err != nil {
		return fmt.Errorf("%w; nothing was written", err)
	}
	files, err := ticketFiles(root, kit, d)
	if err != nil {
		return fmt.Errorf("%w; nothing was written", err)
	}
	for _, f := range files {
		path := filepath.Join(root, filepath.FromSlash(f.path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(f.text), 0o644); err != nil {
			return err
		}
		a.say("wrote %s\n", f.path)
	}
	d.Record.Promises = nil
	for _, p := range d.Promises {
		d.Record.Promises = append(d.Record.Promises, p.ticketPromise)
	}
	d.Record.Dropped = nil
	for _, x := range d.Dropped {
		d.Record.Dropped = append(d.Record.Dropped, x.ticketDropped)
	}
	sort.Ints(d.Record.Retired)
	if err := writeTicketRecord(root, d.Record); err != nil {
		return err
	}
	a.say("wrote %s\n", ticketRecordPath(t.key))
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(ticketDraftPath(t.key)))); err != nil {
		return err
	}
	change := ticketChange(t.key)
	a.say("\nYou agree to these promises by committing them, before the code:\n  git add %s %s %s\n  git commit -m \"Promises from %s\"\nthen: proofbound task start %s\n", changeDir(root, change), ticketRecordPath(t.key), jiraConfigPath, t.key, change)
	return a.err
}

// sayConfirm prints what is added, changed, retired and unchanged, then the whole list.
func sayConfirm(a *asker, kit string, d *ticketDraft) {
	added, changed := 0, 0
	for _, p := range d.Promises {
		switch {
		case p.New:
			added++
		case p.Was != "":
			changed++
		}
	}
	a.say("\n%s, read %s: %d new, %d changed, %d retired, %d as before\n", d.Record.Key, jira.Visible(d.Record.ReadAt), added, changed, len(d.RetiredNow), len(d.Promises)-added-changed)
	sayPromises(a, kit, d)
	for _, p := range d.RetiredNow {
		a.say("  retired: %s  %s (its number is never used again)\n", promiseLabel(kit, p.Number), jira.Visible(p.Text))
	}
	for _, x := range d.Dropped {
		a.say("  not promised: %s (why: %s)\n", jira.Visible(x.Text), jira.Visible(x.Reason))
	}
	if len(d.NotRead) > 0 {
		a.say("  (%d line(s) of the ticket were not read as a criterion: [e] then [l] lists them)\n", len(d.NotRead))
	}
}

type ticketFile struct{ path, text string }

// ticketFiles are the change's files as confirm will write them, already read back.
func ticketFiles(root, kit string, d *ticketDraft) ([]ticketFile, error) {
	change := ticketChange(d.Record.Key)
	promises := append([]draftPromise{}, d.Promises...)
	sort.SliceStable(promises, func(i, j int) bool { return promises[i].Number < promises[j].Number })
	specPath := ticketSpecPath(kit, change)
	old, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(specPath)))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	spec, err := ticketSpec(d.Record.Key, string(old), ticketRegion(kit, d.Record, promises, d.Dropped))
	if err != nil {
		return nil, err
	}
	if err := readsBack(kit, spec, promises); err != nil {
		return nil, err
	}
	out := []ticketFile{{specPath, spec}}
	url := "https://" + d.Record.Site + "/browse/" + d.Record.Key
	other := ticketFile{"specs/" + change + "/tasks.md", "# Tasks\n\n- [ ] " + d.Record.Key + " (" + url + ")\n"}
	if kit == sdd.Kit {
		other = ticketFile{"openspec/changes/" + change + "/proposal.md", "## Why\n\nAgreed in " + d.Record.Key + " (" + url + ").\n\n## What Changes\n\n- The promises in specs/" + change + "/spec.md\n"}
	}
	if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(other.path))); errors.Is(err, os.ErrNotExist) {
		out = append(out, other)
	}
	return out, nil
}

package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/kamisrini/proofbound/kernel/internal/jira"
)

// ticketDiff compares tickets with what was imported (spec §5, CLI-INV-227). It changes nothing, and
// `check` never does this: what a ticket says today is no evidence.
func ticketDiff(ctx context.Context, root string, t ticketArgs, output io.Writer) error {
	cfg, err := readJiraConfig(root)
	if err != nil {
		return err
	}
	var recs []ticketRecord
	if t.key != "" {
		rec, found, err := readTicketRecord(root, t.key)
		if err != nil {
			return err
		}
		if !found || len(rec.Promises) == 0 {
			return fmt.Errorf("%s was never imported here", t.key)
		}
		recs = []ticketRecord{rec}
	} else {
		all, err := ticketRecords(root)
		if err != nil {
			return err
		}
		for _, r := range all {
			if len(r.Promises) > 0 {
				recs = append(recs, r)
			}
		}
		if len(recs) == 0 {
			_, err := fmt.Fprintln(output, "no ticket was imported here")
			return err
		}
	}
	client, err := jiraClient(cfg)
	if err != nil {
		return err
	}
	for _, rec := range recs {
		if rec.Site != cfg.Site {
			if _, err := fmt.Fprintf(output, "%s: imported from %s, which is not this project's site now; not read\n", ticketChange(rec.Key), rec.Site); err != nil {
				return err
			}
			continue
		}
		if err := diffTicket(ctx, root, client, cfg, rec, output); err != nil {
			return err
		}
	}
	return nil
}

func diffTicket(ctx context.Context, root string, client *jira.Client, cfg jiraConfig, rec ticketRecord, w io.Writer) error {
	name := ticketChange(rec.Key)
	var b strings.Builder
	defer func() { _, _ = io.WriteString(w, b.String()) }()
	is, err := client.Issue(ctx, rec.Key, criteriaFields(cfg)...)
	switch {
	case errors.Is(err, jira.ErrNotFound):
		fmt.Fprintf(&b, "%s: NOT READ: %s is not found, or this login cannot see it. Its promises are unchanged.\n", name, rec.Key)
		return nil
	case err != nil:
		return jiraSays(rec.Key, err)
	case is.Key != rec.Key:
		fmt.Fprintf(&b, "%s: MOVED: %s is now %s. Its promises are unchanged.\n", name, rec.Key, is.Key)
		return nil
	}
	comments, total, err := client.Comments(ctx, rec.Key)
	if err != nil {
		return jiraSays(rec.Key+"'s comments", err)
	}
	criteria, _ := importCriteria(cfg, is)
	same := true
	if !sameWords(rec.Criteria, criteriaDigests(criteria)) {
		same = false
		fmt.Fprintf(&b, "%s: CRITERIA CHANGED IN JIRA\n  the ticket now says:\n", name)
		before := map[string]bool{}
		for _, c := range rec.Criteria {
			before[c] = true
		}
		line := func(text, note string) {
			mark := "  "
			if !before[textSHA(text)] {
				mark = "+ "
			}
			fmt.Fprintf(&b, "    %s%s%s\n", mark, jira.Visible(text), note)
		}
		for _, i := range criteria.Items {
			line(i.Text, "")
		}
		for _, l := range criteria.NotRead {
			line(l, "   (not read as a criterion)")
		}
		if len(criteria.Items)+len(criteria.NotRead) == 0 {
			b.WriteString("    (nothing)\n")
		}
		b.WriteString("  the promises agreed here:\n")
		dir, _ := specFolder(root, name)
		ps, perr := folderPromises(root, dir)
		if dir == "" || perr != nil {
			b.WriteString("    (the spec cannot be read)\n")
		}
		for _, p := range ps {
			fmt.Fprintf(&b, "      %s  %s\n", strings.TrimPrefix(p.ID, "O-"), jira.Visible(p.Statement))
		}
		b.WriteString("  \"+\" marks what was not there at the import. The ticket's old words were not kept, so they cannot be shown.\n")
	}
	then := map[string]string{}
	for _, c := range rec.Comments {
		then[c.ID] = c.SHA256
	}
	added, edited := 0, 0
	for _, c := range comments {
		sha, known := then[c.ID]
		switch {
		case !known:
			added++
		case sha != textSHA(c.Text):
			edited++
		}
		delete(then, c.ID)
	}
	gone := len(then)
	unread := total - len(comments)
	if added+edited+gone+unread > 0 {
		same = false
		var parts []string
		for _, x := range []struct {
			n    int
			word string
		}{{added, "new"}, {edited, "edited"}, {gone, "gone"}, {unread, "that could not be read"}} {
			if x.n > 0 {
				parts = append(parts, fmt.Sprintf("%d %s", x.n, x.word))
			}
		}
		fmt.Fprintf(&b, "%s: comments since the import: %s\n", name, strings.Join(parts, ", "))
	}
	if same {
		fmt.Fprintf(&b, "%s: as imported\n", name)
		return nil
	}
	fmt.Fprintf(&b, "  The promises are unchanged until you agree to new ones: proofbound ticket import %s\n", rec.Key)
	return nil
}

// sameWords compares two lists of digests, order ignored: moving a criterion changes no promise.
func sameWords(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	n := map[string]int{}
	for _, x := range a {
		n[x]++
	}
	for _, x := range b {
		if n[x]--; n[x] < 0 {
			return false
		}
	}
	return true
}

// epicLevel is one group with criteria of its own.
type epicLevel struct {
	issue    jira.Issue
	criteria jira.Criteria
	from     string
}

// readEpic walks an epic down to its stories.
func readEpic(ctx context.Context, client *jira.Client, cfg jiraConfig, key string) (levels []epicLevel, stories []jira.Issue, err error) {
	queue, seen := []string{key}, map[string]bool{key: true}
	for len(queue) > 0 {
		k := queue[0]
		queue = queue[1:]
		is, err := client.Issue(ctx, k, criteriaFields(cfg)...)
		if err != nil {
			return nil, nil, jiraSays(k, err)
		}
		if is.Level <= 0 {
			return nil, nil, fmt.Errorf("%s is not an epic or another group (%s); `proofbound ticket import %s` imports it", k, jira.Visible(is.Type), k)
		}
		c, from := ticketCriteria(cfg, is)
		levels = append(levels, epicLevel{is, c, from})
		kids, err := client.Children(ctx, is.Key)
		if err != nil {
			return nil, nil, jiraSays("the tickets under "+k, err)
		}
		for _, kid := range kids {
			switch {
			case seen[kid.Key]:
			case kid.Level > 0:
				queue = append(queue, kid.Key)
			case kid.Level == 0:
				stories = append(stories, kid)
			}
			seen[kid.Key] = true
		}
	}
	return levels, stories, nil
}

// ticketReport is an epic's stories with their promises today, and its own criteria with what a person
// said covers each (spec §6, CLI-INV-228).
func ticketReport(ctx context.Context, root, databaseURL string, t ticketArgs, output io.Writer) error {
	cfg, err := readJiraConfig(root)
	if err != nil {
		return err
	}
	client, err := jiraClient(cfg)
	if err != nil {
		return err
	}
	levels, stories, err := readEpic(ctx, client, cfg, t.key)
	if err != nil {
		return err
	}
	_, changes, err := promisesAtHead(ctx, root, databaseURL, output)
	if err != nil {
		return err
	}
	byName := map[string]promiseChange{}
	state := map[string]string{}
	for _, c := range changes {
		byName[c.Change] = c
		for _, p := range c.Promises {
			state[c.Change+"/"+p.ID] = p.ShownState()
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s (%s): %d stories. This is a list, not a warranty.\n", t.key, jira.Visible(levels[0].issue.Type), len(stories))
	for _, s := range stories {
		name := ticketChange(s.Key)
		fmt.Fprintf(&b, "\n%s  %s\n", name, jira.Visible(s.Summary))
		rec, found, err := readTicketRecord(root, s.Key)
		if err != nil {
			return err
		}
		c, recorded := byName[name]
		switch {
		case !found || len(rec.Promises) == 0:
			b.WriteString("  never imported\n")
		case !recorded:
			b.WriteString("  imported, but its promises are not committed yet\n")
		default:
			for _, p := range c.Promises {
				fmt.Fprintf(&b, "  %s  %s  %s\n", printableUnit(strings.TrimPrefix(p.ID, "O-")), p.ShownState(), jira.Visible(p.Statement))
			}
		}
	}
	for _, l := range levels {
		k := l.issue.Key
		if l.from == "" {
			fmt.Fprintf(&b, "\n%s (%s) has no criteria of its own.\n", k, jira.Visible(l.issue.Type))
			continue
		}
		rec, _, err := readTicketRecord(root, k)
		if err != nil {
			return err
		}
		fmt.Fprintf(&b, "\n%s (%s), its own criteria:\n", k, jira.Visible(l.issue.Type))
		now := map[string]bool{}
		for _, i := range l.criteria.Items {
			now[textSHA(i.Text)] = true
		}
		for n, i := range l.criteria.Items {
			fmt.Fprintf(&b, "  %d. %s\n     %s\n", n+1, jira.Visible(i.Text), coveredBy(rec.Links, n+1, textSHA(i.Text), now, state))
		}
		for _, line := range l.criteria.NotRead {
			fmt.Fprintf(&b, "  not read as a criterion: %s\n", jira.Visible(line))
		}
	}
	fmt.Fprintf(&b, "\nTo say that a promise covers a criterion: proofbound ticket cover <KEY> <number> <change>/<promise>\n")
	_, err = io.WriteString(output, b.String())
	return err
}

// coveredBy is what a person linked to a criterion, found by its words; a link whose words are gone
// stays with its number and says so.
func coveredBy(links []ticketLink, number int, sha string, now map[string]bool, state map[string]string) string {
	var out []string
	for _, l := range links {
		st := orWords(state[l.Promise], "no such promise in the record")
		switch {
		case l.Criterion == sha:
			out = append(out, fmt.Sprintf("covered by %s (%s)", printableUnit(shownRef(l.Promise)), st))
		case l.Number == number && !now[l.Criterion]:
			out = append(out, fmt.Sprintf("was linked to %s (%s); the criterion changed since", printableUnit(shownRef(l.Promise)), st))
		}
	}
	if len(out) == 0 {
		return "in no promise"
	}
	return strings.Join(out, "; ")
}

// ticketCover records that a person says a promise covers a parent's criterion.
func ticketCover(ctx context.Context, root string, t ticketArgs, output io.Writer) error {
	cfg, err := readJiraConfig(root)
	if err != nil {
		return err
	}
	ref, err := promiseRef(root, t.promise)
	if err != nil {
		return err
	}
	client, err := jiraClient(cfg)
	if err != nil {
		return err
	}
	is, err := client.Issue(ctx, t.key, criteriaFields(cfg)...)
	if err != nil {
		return jiraSays(t.key, err)
	}
	if is.Level <= 0 || is.Key != t.key {
		return fmt.Errorf("%s is not an epic or another group: a story's own criteria are its promises", is.Key)
	}
	c, _ := ticketCriteria(cfg, is)
	if t.number > len(c.Items) {
		return fmt.Errorf("%s has %d criteria; there is no number %d", t.key, len(c.Items), t.number)
	}
	rec, found, err := readTicketRecord(root, t.key)
	if err != nil {
		return err
	}
	if !found {
		rec = ticketRecord{Schema: ticketShape, Key: t.key, Site: cfg.Site, Type: is.Type}
	}
	text := c.Items[t.number-1].Text
	link := ticketLink{Number: t.number, Criterion: textSHA(text), Promise: ref}
	now := map[string]bool{}
	for _, i := range c.Items {
		now[textSHA(i.Text)] = true
	}
	kept := []ticketLink{}
	for _, l := range rec.Links {
		// The new link replaces itself, and one at this number whose words are gone.
		if l.Promise == ref && l.Criterion == link.Criterion || l.Number == t.number && !now[l.Criterion] {
			continue
		}
		kept = append(kept, l)
	}
	rec.Links = append(kept, link)
	if err := writeTicketRecord(root, rec); err != nil {
		return err
	}
	_, err = fmt.Fprintf(output, "%s %d is covered by %s, you say:\n  %s\nwrote %s; commit it to share it\n", t.key, t.number, shownRef(ref), jira.Visible(text), ticketRecordPath(t.key))
	return err
}

// agentTicketWarnings names the commits of a range that say an agent made them and that change an
// imported change's promises or a ticket record (CLI-INV-230). A warning: it never changes a verdict.
func agentTicketWarnings(ctx context.Context, root string, commits []string) []string {
	folders := map[string]bool{}
	for _, p := range strings.Split(gitOutput(ctx, root, "ls-tree", "-r", "-z", "--name-only", "HEAD", "--", ticketsDir), "\x00") {
		addTicketFolder(folders, p)
	}
	type touched struct {
		sha   string
		paths []string
	}
	var all []touched
	for _, sha := range commits {
		paths := strings.Split(gitOutput(ctx, root, "diff-tree", "-r", "-c", "--root", "--no-commit-id", "--name-only", "-z", sha), "\x00")
		for _, p := range paths {
			addTicketFolder(folders, p) // a record a later commit removed still names its folder
		}
		all = append(all, touched{sha, paths})
	}
	if len(folders) == 0 {
		return nil
	}
	var out []string
	for _, t := range all {
		names, seen := []string{}, map[string]bool{}
		for _, p := range t.paths {
			name := ticketOf(p)
			if name == "" || !folders[name] || seen[name] {
				continue
			}
			seen[name] = true
			names = append(names, name)
		}
		if len(names) > 0 && commitHasAgent(ctx, root, t.sha) {
			out = append(out, fmt.Sprintf("%s was made by an agent and changes promises imported from Jira (%s): check that a person agreed to them", short(t.sha, 12), printableUnit(strings.Join(names, ", "))))
		}
	}
	return out
}

func addTicketFolder(folders map[string]bool, path string) {
	if name, ok := strings.CutPrefix(path, ticketsDir); ok && strings.HasSuffix(name, ".json") && !strings.Contains(name, "/") {
		folders[strings.TrimSuffix(name, ".json")] = true
	}
}

// ticketOf is the change whose folder or ticket record holds path, or "".
func ticketOf(path string) string {
	if name, ok := strings.CutPrefix(path, ticketsDir); ok {
		return strings.TrimSuffix(name, ".json")
	}
	for _, dir := range []string{"specs/", "openspec/changes/archive/", "openspec/changes/"} {
		if rest, ok := strings.CutPrefix(path, dir); ok {
			name, _, inside := strings.Cut(rest, "/")
			if dir == "openspec/changes/archive/" && len(name) > 11 {
				name = name[11:] // its date
			}
			if inside {
				return name
			}
		}
	}
	return ""
}

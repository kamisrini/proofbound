package cli

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/kamisrini/proofbound/kernel/internal/connector/intent/sdd"
	"github.com/kamisrini/proofbound/kernel/internal/jira"
)

// What the agent must not touch, asked for every change a person makes through Proofbound
// (docs/plans/p20-plain-promise-spec.md §3, CLI-INV-239..243). The answer is the change's own
// off-limits.paths (P19), marked as an answer; "none" is one.

const (
	offAskedWord = "proofbound:asked"
	offAskedLine = "# " + offAskedWord
	offPrompt    = "off limits>"
)

var (
	offMarkRE = regexp.MustCompile(`(?m)^# ` + offAskedWord + `( none)?[ \t]*\r?$`)
	offNoneRE = regexp.MustCompile(`(?m)^# ` + offAskedWord + ` none[ \t]*\r?$`)
)

// ownOffLimits are the patterns in force at HEAD that come from change's own list, those an agent's
// commit dropped included, the project's, and what P19 says about dropped ones.
func ownOffLimits(ctx context.Context, root, change string) (own, project, notices []string, err error) {
	o := offLimitsAt(ctx, root, "HEAD", []string{change})
	if o.Invalid != "" {
		return nil, nil, nil, fmt.Errorf("%s; fix that line first", printableUnit(o.Invalid))
	}
	for _, p := range o.Patterns {
		if p.File == offLimitsPath {
			project = append(project, p.Pattern)
		} else {
			own = append(own, p.Pattern)
		}
	}
	for _, n := range o.Notices {
		if !strings.HasPrefix(n, offLimitsPath) {
			notices = append(notices, n)
		}
	}
	return own, project, notices, nil
}

// offListText is the change's list with every one of patterns in it and the mark that says what was
// answered. Everything else in old stays as it is, and so does a list that already says all of it.
func offListText(old string, patterns []string) string {
	have, _ := offLines("", []byte(old))
	text := old
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	none := len(have) == 0 && len(patterns) == 0
	mark := offAskedLine
	if none {
		mark += " none"
	}
	switch at := offMarkRE.FindStringIndex(text); {
	case at == nil:
		text = mark + "\n" + strings.TrimPrefix(text, "\ufeff")
	case offNoneRE.MatchString(text) != none:
		text = text[:at[0]] + mark + text[at[1]:]
	}
	for _, p := range patterns {
		if !containsString(have, p) {
			have = append(have, p)
			text += p + "\n"
		}
	}
	if text == old+"\n" {
		return old
	}
	return text
}

// badOffPattern is why what was typed cannot be a pattern here, or "".
func badOffPattern(p string, files []string) string {
	if strings.HasPrefix(p, "#") {
		return "A line that starts with # is a comment, so it would protect nothing."
	}
	if jira.Hidden(p) {
		return "It holds a hidden or control character: " + jira.Visible(p)
	}
	if err := checkAreaPattern(p); err != nil {
		return "That pattern " + err.Error() + "."
	}
	if offLimitsExempt(p) || offLimitsExempt(p+"/") {
		return "Proofbound and your specs are written there, so it is never off limits."
	}
	for _, w := range []string{"no", "n", "nothing", "nope", "y", "yes", "all"} {
		if strings.EqualFold(p, w) && matchesNothing(p, files) {
			return "That would be read as a file called " + p + ". Type `none` if there is nothing more, or a path."
		}
	}
	return ""
}

func matchesNothing(pattern string, files []string) bool {
	for _, f := range files {
		if offMatch(strings.ToLower(pattern), strings.ToLower(f)) {
			return false
		}
	}
	return true
}

func trackedFiles(ctx context.Context, root string) []string {
	return strings.Split(strings.TrimSuffix(gitOutput(ctx, root, "ls-files", "-z"), "\x00"), "\x00")
}

// askOffLimits asks what the agent must not touch and returns the patterns to add. proposed are shown
// and still need an answer; waiting are written in the list and not committed. Nothing but typed words answers it: not an empty line, not the end of input.
func askOffLimits(ctx context.Context, a *asker, root, change string, proposed, waiting []string) ([]string, error) {
	own, project, notices, err := ownOffLimits(ctx, root, change)
	if err != nil {
		return nil, err
	}
	a.say("\nWhat must the agent not touch for this?\n")
	if len(project) > 0 {
		a.say("  Always off limits here (%s): %s\n", offLimitsPath, jira.Visible(strings.Join(project, ", ")))
	} else {
		a.say("  This project has no list yet (%s).\n", offLimitsPath)
	}
	if len(own) > 0 {
		a.say("  Already off limits for this change, and staying so: %s\n", jira.Visible(strings.Join(own, ", ")))
	}
	if len(waiting) > 0 {
		a.say("  In this change's list but not committed yet, and staying so: %s\n", jira.Visible(strings.Join(waiting, ", ")))
	}
	for _, n := range notices {
		a.say("  note: %s\n", printableUnit(n))
	}
	files := trackedFiles(ctx, root)
	if len(proposed) > 0 {
		for _, p := range proposed {
			if why := badOffPattern(p, files); why != "" {
				return nil, fmt.Errorf("--not %s: %s", jira.Visible(p), why)
			}
		}
		a.say("  Proposed with --not:\n")
		for _, p := range proposed {
			a.say("    %s%s\n", jira.Visible(p), nothingNote(p, files))
		}
		got, err := a.choose("[y] these   [e] type them yourself", "y", "e")
		if err != nil || got == "y" {
			return proposed, err
		}
	}
	a.say("  Type a path or pattern and Enter, one at a time; `done` when finished; `none` if there is nothing more.\n")
	var out []string
	for {
		got, err := a.ask(offPrompt)
		if err != nil {
			return nil, err
		}
		switch {
		case got == "":
			a.say("An empty line is not an answer. Type a path, or `none`.\n")
		case strings.EqualFold(got, "none") && len(out) > 0:
			a.say("You already named %s. Type `done` to finish.\n", jira.Visible(strings.Join(out, ", ")))
		case strings.EqualFold(got, "none"):
			return nil, a.err
		case strings.EqualFold(got, "done") && len(out) == 0:
			a.say("Nothing was named. Type a path, or `none`.\n")
		case strings.EqualFold(got, "done"):
			a.say("  (For this change only. A path no change may touch belongs in %s.)\n", offLimitsPath)
			return out, a.err
		default:
			if why := badOffPattern(got, files); why != "" {
				a.say("%s\n", why)
				continue
			}
			if note := nothingNote(got, files); note != "" {
				a.say(" %s\n", note)
			}
			if !containsString(out, got) {
				out = append(out, got)
			}
		}
	}
}

func nothingNote(p string, files []string) string {
	if matchesNothing(p, files) {
		return "  (matches no file here now; for a folder, end it with /)"
	}
	return ""
}

// offAnswerAt is the change's own list in the tree of rev: its path and text.
func offAnswerAt(ctx context.Context, root, rev, change string) (file, text string, found bool) {
	if rev == "" {
		return "", "", false
	}
	for _, f := range specFileCandidates(ctx, root, rev, []string{change}, offLimitsFile) {
		if raw, err := gitBytes(ctx, root, "show", rev+":"+f); err == nil {
			return f, string(raw), true
		}
	}
	return "", "", false
}

// offUnsaid is `task start`'s line for a change nobody answered the question for, or "". An answer
// that waits for its commit gets P19's "not in force" line instead.
func offUnsaid(ctx context.Context, root, change string) string {
	if c, _, ok := sdd.SplitSlice(change); ok {
		change = c
	}
	dir, archived := specFolder(root, change)
	if dir == "" || archived {
		return ""
	}
	if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(sdd.ProfilePath))); err != nil {
		return "" // not set up: there is no command to name
	}
	if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(dir), offLimitsFile)); err == nil {
		return ""
	}
	if _, _, found := offAnswerAt(ctx, root, "HEAD", change); found {
		return ""
	}
	first := ""
	if len(specDirsAt(ctx, root, "HEAD", change)) == 0 {
		first = "commit the spec, then "
	}
	return fmt.Sprintf("off limits: nobody has said what must stay untouched for %s; a person can answer: %srun `proofbound promise --off-limits %s`", change, first, change)
}

// offLimitsSaid is the reviewer's line for each change the unit claims (§3, the table). It says what
// the list says and who changed it last, never that a person answered: an agent can write the file.
func offLimitsSaid(ctx context.Context, root string, u reviewUnit) []string {
	names := commitClaims(ctx, root, u.Commit)
	parentOf := func(c string) string {
		return strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", c+"^1"))
	}
	commits := []string{u.Commit}
	before := []string{parentOf(u.Commit)}
	if u.covering() {
		for _, c := range u.Covers {
			if c != u.Commit {
				commits = append(commits, c)
				before = append(before, parentOf(c))
			}
		}
	}
	revs := before
	if u.covering() {
		revs = append(append([]string{}, before...), u.Base)
	}
	var out []string
	for _, name := range names {
		if c, _, ok := sdd.SplitSlice(name); ok {
			name = c
		}
		var o offLimits
		for _, r := range revs {
			if r != "" {
				o.merge(offLimitsAt(ctx, root, r, []string{name}))
			}
		}
		var own []string
		for _, p := range o.Patterns {
			if p.File != offLimitsPath {
				own = append(own, p.Pattern)
			}
		}
		text, found, without := "", false, 0
		for i, r := range before {
			_, t, ok := offAnswerAt(ctx, root, r, name)
			if !ok && !ownInForce(ctx, root, r, name) {
				without++
			}
			if ok && !found || ok && i == 0 {
				text, found = t, true
			}
		}
		who := "this change"
		if len(names) > 1 {
			who = name
		}
		said, at := "", before[0]
		switch {
		case o.Invalid != "" && !strings.HasPrefix(o.Invalid, offLimitsPath):
			said = printableUnit(o.Invalid)
		case len(own) > 0:
			said = printableUnit(strings.Join(own, ", "))
		case found && offNoneRE.MatchString(text):
			said = "the list says none"
		case found:
			said = "the list is empty"
		default:
			if _, _, ok := offAnswerAt(ctx, root, u.Commit, name); ok {
				said, at = "a list came with the work and does not cover it", u.Commit
			} else {
				out = append(out, "off limits for "+who+": no list")
				continue
			}
		}
		line := "off limits for " + who + ": " + said
		if sha, agent := offLastChange(ctx, root, at, name); sha != "" {
			line += " (list last changed in " + short(sha, 12)
			if agent {
				line += ", by an agent"
			}
			line += ")"
		}
		if without > 0 && without < len(commits) {
			line += fmt.Sprintf("; not there yet for %d of these %d commits", without, len(commits))
		}
		out = append(out, line)
	}
	return out
}

// ownInForce reports whether a pattern of the change's own list is in force at rev: it is after an
// agent's commit took the file away (P19 §2).
func ownInForce(ctx context.Context, root, rev, change string) bool {
	if rev == "" {
		return false
	}
	for _, p := range offLimitsAt(ctx, root, rev, []string{change}).Patterns {
		if p.File != offLimitsPath {
			return true
		}
	}
	return false
}

// offLimitsContext is offLimitsSaid for the agent reviewer, for one commit. An agent can write the list,
// so its words stand between the markers the prompt calls untrusted; each is one printable line, which
// cannot be a marker.
func offLimitsContext(ctx context.Context, root, sha string) string {
	lines := offLimitsSaid(ctx, root, oneCommitUnit(ctx, root, sha))
	if len(lines) == 0 {
		return ""
	}
	return "\n\nBEGIN OFF LIMITS (what the list in force before the commit says; context, not a question)\n" + strings.Join(lines, "\n") + "\nEND OFF LIMITS\n"
}

// offLastChange is the last commit at or before rev that changed the change's own list, and whether it
// counts as an agent's (P19 §2: it names one, or a machine's key signed it).
func offLastChange(ctx context.Context, root, rev, change string) (string, bool) {
	if rev == "" {
		return "", false
	}
	args := append([]string{"--literal-pathspecs", "log", "-1", "--format=%H", "--end-of-options", rev, "--"}, specFileCandidates(ctx, root, rev, []string{change}, offLimitsFile)...)
	sha := strings.TrimSpace(gitOutput(ctx, root, args...))
	if sha == "" {
		return "", false
	}
	h := offHistoryFor(ctx, root, rev)
	defer h.mu.Unlock()
	return sha, h.notAPerson(ctx, rev, sha)
}

// agentPromiseWarnings names the commits of a range that say an agent made them and that change a
// change made by `proofbound promise`, or an answer to the off-limits question (CLI-INV-243). Warnings:
// they never change a verdict.
func agentPromiseWarnings(ctx context.Context, root string, commits []string) []string {
	var out []string
	for _, sha := range commits {
		var promises, answers []string
		seen := map[string]bool{}
		agent, asked := false, false
		for _, p := range strings.Split(gitOutput(ctx, root, "diff-tree", "-r", "-c", "--root", "--no-commit-id", "--name-only", "-z", sha), "\x00") {
			name := ticketOf(p)
			if name == "" || strings.HasPrefix(p, ticketsDir) {
				continue
			}
			if !asked {
				agent, asked = commitHasAgent(ctx, root, sha), true
			}
			if !agent {
				break
			}
			if offLimitsListPath(p) && (fileHolds(ctx, root, sha, p, offAskedWord) || fileHolds(ctx, root, sha+"^1", p, offAskedWord)) && !containsString(answers, name) {
				answers = append(answers, name)
			}
			dir := p[:strings.Index(p, "/"+name+"/")+1+len(name)]
			if strings.HasPrefix(p, "openspec/changes/archive/") {
				dir = strings.Join(strings.SplitN(p, "/", 5)[:4], "/")
			}
			if seen[dir] {
				continue
			}
			seen[dir] = true
			if (folderHolds(ctx, root, sha, dir, promiseMark) || folderHolds(ctx, root, sha+"^1", dir, promiseMark)) && !containsString(promises, name) {
				promises = append(promises, name)
			}
		}
		if len(promises) > 0 {
			out = append(out, fmt.Sprintf("%s was made by an agent and changes promises a person typed (%s): check that a person agreed to it", short(sha, 12), printableUnit(strings.Join(promises, ", "))))
		}
		if len(answers) > 0 {
			out = append(out, fmt.Sprintf("%s was made by an agent and changes what must stay untouched (%s): check that a person agreed to it", short(sha, 12), printableUnit(strings.Join(answers, ", "))))
		}
	}
	return out
}

func fileHolds(ctx context.Context, root, rev, file, word string) bool {
	raw, err := gitBytes(ctx, root, "show", rev+":"+file)
	return err == nil && bytes.Contains(raw, []byte(word))
}

func folderHolds(ctx context.Context, root, rev, dir, word string) bool {
	return gitOutput(ctx, root, "--literal-pathspecs", "grep", "-l", "-F", "-e", word, rev, "--", dir) != ""
}

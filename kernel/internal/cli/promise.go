package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/kamisrini/proofbound/kernel/internal/connector/intent/sdd"
	"github.com/kamisrini/proofbound/kernel/internal/jira"
)

// A promise in plain words (docs/plans/p20-plain-promise-spec.md, CLI-INV-235..243): a sentence becomes
// an ordinary change in the repository's own format, agreed at a terminal and committed before the code.

// promiseMark is the line in a spec this command wrote.
const (
	promiseWord = "proofbound:promise"
	promiseMark = "<!-- " + promiseWord + " -->"
)

var (
	// A name a commit can claim (the git connector's `^sdd:[a-z0-9][a-z0-9-]{1,99}$`), with no "--".
	promiseNameRE    = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	promiseKitRE     = regexp.MustCompile(`(?m)^- \*\*FR-([0-9]{1,9})\b`)
	promiseOpenRE    = regexp.MustCompile(`(?m)^### Requirement: .* promise ([0-9]{1,9})[ \t]*\r?$`)
	openSpecDeltaRE  = regexp.MustCompile(`(?i)^##[ \t]+(added|modified|removed|renamed)[ \t]+requirements\b`)
	errPromiseListed = "%s exists already: to add a promise to it, `proofbound promise --add %s \"<sentence>\"`; for a new change, give another --name"
)

type promiseArgs struct {
	sentences []string
	name      string // --name
	add       string // --add <change>
	offLimits string // --off-limits <change>
	allow     []string
	not       []string
	from      string      // --from <ticket>
	draft     *agentDraft // read for --from, when no sentence was given
}

func parsePromise(args []string) (promiseArgs, bool) {
	var p promiseArgs
	if len(args) < 2 || args[0] != "promise" {
		return p, false
	}
	for i := 1; i < len(args); i++ {
		if !strings.HasPrefix(args[i], "--") {
			p.sentences = append(p.sentences, args[i])
			continue
		}
		if i+1 >= len(args) || args[i+1] == "" {
			return p, false
		}
		flag, v := args[i], args[i+1]
		i++
		one := map[string]*string{"--name": &p.name, "--add": &p.add, "--off-limits": &p.offLimits, "--from": &p.from}[flag]
		switch {
		case one != nil && *one == "":
			*one = v
		case flag == "--allow":
			p.allow = append(p.allow, v)
		case flag == "--not":
			p.not = append(p.not, v)
		default:
			return p, false
		}
	}
	switch {
	case p.offLimits != "":
		return p, len(p.sentences) == 0 && p.name == "" && p.add == "" && p.from == "" && len(p.allow) == 0
	case p.add != "":
		return p, (len(p.sentences) > 0 || p.from != "") && p.name == "" && len(p.allow) == 0
	}
	return p, len(p.sentences) > 0 || p.from != ""
}

// commandLine is the command as a person can paste it into a shell.
func (p promiseArgs) commandLine() string {
	words := []string{"proofbound", "promise"}
	flag := func(name string, values ...string) {
		for _, v := range values {
			if v != "" {
				words = append(words, name, shellQuote(v))
			}
		}
	}
	flag("--off-limits", p.offLimits)
	flag("--from", p.from)
	flag("--add", p.add)
	if p.draft == nil {
		for _, s := range p.sentences {
			words = append(words, shellQuote(s))
		}
	}
	flag("--name", p.name)
	flag("--allow", p.allow...)
	flag("--not", p.not...)
	return strings.Join(words, " ")
}

var lineBreaksRE = regexp.MustCompile(`[ \t]*[\r\n]+[ \t]*`)

func onOneLine(s string) string {
	return lineBreaksRE.ReplaceAllString(strings.TrimSpace(s), " ")
}

func badSentence(s string) string {
	if strings.Contains(s, promiseWord) {
		return "It holds the words that mark a spec this command wrote."
	}
	return badPromiseText(s)
}

func runPromise(ctx context.Context, root string, p promiseArgs, output io.Writer) error {
	err := makePromise(ctx, root, p, output)
	if err != nil {
		return fmt.Errorf("promise: %w", err)
	}
	return nil
}

func makePromise(ctx context.Context, root string, p promiseArgs, output io.Writer) error {
	for i, s := range p.sentences {
		p.sentences[i] = onOneLine(s)
		if why := badSentence(p.sentences[i]); why != "" {
			return fmt.Errorf("%s %s", why, jira.Visible(s))
		}
	}
	for _, v := range append(append([]string{}, p.allow...), p.not...) {
		if jira.Hidden(v) {
			return fmt.Errorf("a pattern holds a hidden or control character: %s", jira.Visible(v))
		}
		if err := checkAreaPattern(v); err != nil {
			return fmt.Errorf("the pattern %s %v", jira.Visible(v), err)
		}
	}
	for _, v := range p.allow {
		if strings.HasPrefix(strings.TrimSpace(v), "#") {
			return fmt.Errorf("--allow %s: a line that starts with # is a comment in scope.paths", jira.Visible(v))
		}
	}
	if err := p.readFrom(ctx, root); err != nil {
		return fmt.Errorf("%w. Nothing was written", err)
	}
	a, err := newAsker(output)
	if err != nil {
		if p.draft != nil {
			if err := p.readyFor(ctx, root); err != nil {
				return fmt.Errorf("%w. Nothing was written", err)
			}
			if _, err := fmt.Fprintf(output, "%s can be read: %d promise(s), %d left out.\n", p.draft.file, len(p.draft.promises), len(p.draft.leftOut)); err != nil {
				return err
			}
		}
		return fmt.Errorf("a person answers this at a terminal, and no flag does. Nothing was written. Ask the person to run it in their own terminal:\n  %s", jira.Visible(p.commandLine()))
	}
	kit, profile, err := promiseKit(ctx, root)
	if err != nil {
		return err
	}
	if err := promiseBranch(ctx, root); err != nil {
		return err
	}
	seen := promiseSeen(ctx, root)
	switch {
	case p.offLimits != "":
		return promiseOffLimits(ctx, root, a, p, seen)
	case p.add != "":
		return promiseAdd(ctx, root, a, kit, p, seen)
	}
	return promiseNew(ctx, root, a, kit, profile, p, seen)
}

// promiseKit is the kit of the committed profile: one that is only in the working tree is not read by
// any check yet.
func promiseKit(ctx context.Context, root string) (string, []byte, error) {
	raw, err := gitBytes(ctx, root, "show", "HEAD:"+sdd.ProfilePath)
	if err != nil {
		return "", nil, errors.New("this repository is not set up yet: run `proofbound init speckit --owner <name>` (or `init openspec`), and commit what it writes")
	}
	kit, at, ok := sdd.KitOf(raw)
	switch {
	case !ok:
		return "", nil, fmt.Errorf("%s is invalid", sdd.ProfilePath)
	case kit == sdd.Kit && at != "openspec/changes", kit == sdd.KitSpecKit && at != "specs":
		return "", nil, fmt.Errorf("%s keeps changes in %s; this writes only to openspec/changes or specs, where it would never be read", sdd.ProfilePath, printableUnit(at))
	}
	return kit, raw, nil
}

// promiseBranch refuses where a commit of a few files cannot be made or would be lost.
func promiseBranch(ctx context.Context, root string) error {
	for _, s := range []struct{ file, what string }{{"MERGE_HEAD", "merge"}, {"rebase-merge", "rebase"}, {"rebase-apply", "rebase"}, {"CHERRY_PICK_HEAD", "cherry-pick"}, {"REVERT_HEAD", "revert"}} {
		if p := gitPathAbs(ctx, root, s.file); p != "" {
			if _, err := os.Lstat(p); err == nil {
				return fmt.Errorf("a %s is in progress; finish it first", s.what)
			}
		}
	}
	if strings.TrimSpace(gitOutput(ctx, root, "symbolic-ref", "-q", "HEAD")) == "" {
		return errors.New("no branch is checked out (a detached HEAD); switch to a branch first")
	}
	return nil
}

// seenAt is the branch and commit every check and question of one run is about.
type seenAt struct{ branch, head string }

func promiseSeen(ctx context.Context, root string) seenAt {
	return seenAt{strings.TrimSpace(gitOutput(ctx, root, "symbolic-ref", "-q", "HEAD")), strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "HEAD"))}
}

// stillSeen refuses when what the person was shown is no longer so: a question can stay open for minutes
// while an agent works in the same tree. Work elsewhere, committed or not, does not matter (CLI-INV-237).
func (s seenAt) stillSeen(ctx context.Context, root, dir, clean string) error {
	const again = "; run the command again to see it as it is now"
	if err := promiseBranch(ctx, root); err != nil {
		return err
	}
	now := promiseSeen(ctx, root)
	if now.branch != s.branch {
		return errors.New("another branch was checked out while you were answering" + again)
	}
	if now.head != s.head {
		if _, err := gitBytes(ctx, root, "merge-base", "--is-ancestor", s.head, now.head); err != nil {
			return errors.New("the branch was rewritten while you were answering" + again)
		}
		log, err := gitBytes(ctx, root, "--literal-pathspecs", "log", "--full-history", "-m", "--format=%H", s.head+".."+now.head, "--", dir, sdd.ProfilePath, offLimitsPath)
		if err != nil {
			return err
		}
		if shas := strings.Fields(string(log)); len(shas) > 0 {
			return fmt.Errorf("the commit %s changed %s, or a list it depends on, while you were answering%s", short(shas[0], 12), dir, again)
		}
	}
	if changed := uncommitted(ctx, root, clean); len(changed) > 0 {
		return fmt.Errorf("%s changed while you were answering%s", printableUnit(strings.Join(shortList(changed, 5), ", ")), again)
	}
	return nil
}

// noOtherTask refuses when a task other than change's is active.
func noOtherTask(ctx context.Context, root, change string) (active bool, err error) {
	if _, err := readQuickTask(ctx, root); err == nil {
		return false, errors.New("a quick task is active; run `proofbound task stop` first")
	} else if !errors.Is(err, errNoQuickTask) {
		return false, err
	}
	claim, err := currentTask(root)
	switch {
	case errors.Is(err, errNoTask):
		return false, nil
	case err != nil:
		return false, err
	}
	name := strings.TrimPrefix(claim, "sdd:")
	if c, _, ok := sdd.SplitSlice(name); ok {
		name = c
	}
	if name != change {
		return false, fmt.Errorf("the task %s is active; run `proofbound task stop` first", claim)
	}
	return true, nil
}

// promiseName is the change's name from the first five words, or "".
func promiseName(sentence string) string {
	words := strings.Fields(sentence)
	if len(words) > 5 {
		words = words[:5]
	}
	var b strings.Builder
	for _, r := range strings.ToLower(strings.Join(words, " ")) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		} else if s := b.String(); s != "" && !strings.HasSuffix(s, "-") {
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-")
}

// badChangeName is why name cannot be used, or nil (§2, the name; CLI-INV-236).
func badChangeName(ctx context.Context, root, name string, profile []byte, kit string) error {
	if !promiseNameRE.MatchString(name) || len(name) < 2 || len(name) > 100 || name == "archive" {
		would := promiseName(name)
		if len(would) < 2 || len(would) > 100 || would == "archive" {
			would = "bulk-discount"
		}
		return fmt.Errorf("%q cannot name a change a commit claims: use a to z, 0 to 9 and single hyphens, 2 to 100 characters, and not `archive`; for example %s", printableUnit(name), would)
	}
	if dir, _ := specFolder(root, name); dir != "" {
		return fmt.Errorf(errPromiseListed, dir, name)
	}
	if dirs := specDirsAt(ctx, root, "HEAD", name); len(dirs) > 0 {
		return fmt.Errorf(errPromiseListed, dirs[0], name)
	}
	dir := promiseDir(kit, name)
	if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(dir))); err == nil {
		return fmt.Errorf("%s exists and is not a folder", dir)
	}
	if who := sdd.Uncovered(profile, dir, ticketSpecPath(kit, name)); who != "" {
		return fmt.Errorf("%s names no %s for %s, so a change there could never be warranted; add a rule for it and commit", sdd.ProfilePath, who, dir)
	}
	return notIgnored(ctx, root, ticketSpecPath(kit, name))
}

// notIgnored refuses a file git ignores before anything is asked or written.
func notIgnored(ctx context.Context, root, file string) error {
	if !gitIgnores(ctx, root, file) {
		return nil
	}
	rule := strings.TrimSpace(gitOutput(ctx, root, "check-ignore", "-v", "--no-index", "--", file))
	return fmt.Errorf("git ignores %s, so the promise could not be committed (%s)", file, printableUnit(rule))
}

// badNewChange is badChangeName, and why one of the other files would not be committed.
func (p promiseArgs) badNewChange(ctx context.Context, root, name string, profile []byte, kit string) error {
	if err := badChangeName(ctx, root, name, profile, kit); err != nil {
		return err
	}
	files := promiseFiles(kit, name, nil, p.allow, nil)
	if p.from != "" {
		files = append(files, ticketFile{path: promiseDir(kit, name) + "/" + promisedFromFile})
	}
	for _, f := range files {
		if err := notIgnored(ctx, root, f.path); err != nil {
			return err
		}
	}
	return nil
}

// newName is the new change's name: as given, from the ticket, or from the first promise.
func (p promiseArgs) newName() (string, error) {
	switch {
	case p.name != "":
		return p.name, nil
	case p.from != "":
		if name := fromName(p.from); name != "" {
			return name, nil
		}
		return "", fmt.Errorf("%s gives no name for the change; add --name, for example --name bulk-discount", p.from)
	}
	if name := promiseName(p.sentences[0]); len(name) >= 2 {
		return name, nil
	}
	return "", errors.New("these words give no name for the change; add --name, for example --name bulk-discount")
}

func promiseDir(kit, name string) string {
	if kit == sdd.Kit {
		return "openspec/changes/" + name
	}
	return "specs/" + name
}

// promiseRead is a promise as the spec's reader must give it back.
type promiseRead struct{ id, name, text string }

func newPromises(kit, change string, first int, sentences []string) []promiseRead {
	var out []promiseRead
	for i, s := range sentences {
		p := promiseRead{name: fmt.Sprintf("FR-%03d", first+i), text: s}
		p.id = "O-" + p.name
		if kit == sdd.Kit {
			p.id, p.name = "", fmt.Sprintf("%s promise %d", change, first+i)
		}
		out = append(out, p)
	}
	return out
}

func promiseBlock(kit string, ps []promiseRead) string {
	var b strings.Builder
	for i, p := range ps {
		if kit == sdd.Kit {
			if i > 0 {
				b.WriteString("\n")
			}
			fmt.Fprintf(&b, "### Requirement: %s\n%s\n", p.name, p.text)
		} else {
			fmt.Fprintf(&b, "- **%s**: %s\n", p.name, p.text)
		}
	}
	return b.String()
}

// promisesRead checks, with the reader sync uses, that spec holds exactly want, in this order
// (CLI-INV-235). An OpenSpec promise must be an added requirement.
func promisesRead(kit, spec string, want []promiseRead) error {
	got, cause := sdd.ReadPromises(kit, spec)
	for i, p := range want {
		if i >= len(got) || got[i].Name != p.name || got[i].Statement != p.text || p.id != "" && got[i].ID != p.id || kit == sdd.Kit && !strings.HasPrefix(got[i].ID, "O-ADD-") {
			if cause != "" {
				cause = " (" + cause + ")"
			}
			return fmt.Errorf("%s would not be read back as you wrote it%s; word it another way: %s", p.name, cause, jira.Visible(p.text))
		}
	}
	if cause != "" {
		return fmt.Errorf("the spec would not be read (%s)", cause)
	}
	if len(got) != len(want) {
		return errors.New("the spec would hold a promise nobody typed; word it another way")
	}
	return nil
}

func (a *asker) sayPatterns(what string, ps []string, none string) {
	if len(ps) == 0 {
		a.say("%s: %s\n", what, none)
		return
	}
	a.say("%s: %s\n", what, jira.Visible(strings.Join(ps, ", ")))
}

func promiseNew(ctx context.Context, root string, a *asker, kit string, profile []byte, p promiseArgs, seen seenAt) error {
	name, err := p.newName()
	if err != nil {
		return err
	}
	if err := p.badNewChange(ctx, root, name, profile, kit); err != nil {
		return err
	}
	if _, err := noOtherTask(ctx, root, ""); err != nil {
		return err
	}
	a.sayFrom(root, p)
	off, err := askOffLimits(ctx, a, root, name, p.not, nil)
	if err != nil {
		return fmt.Errorf("%w; nothing was written", err)
	}
	for {
		// A change of this name may have been here before: what no person lifted is still in force, and a list
		// without it would lift it (CLI-INV-240). Read again after a rename.
		own, project, _, err := ownOffLimits(ctx, root, name)
		if err != nil {
			return fmt.Errorf("%w; nothing was written", err)
		}
		must := append([]string{}, own...)
		for _, o := range off {
			if !containsString(must, o) {
				must = append(must, o)
			}
		}
		want := newPromises(kit, name, 1, p.sentences)
		files := promiseFiles(kit, name, want, p.allow, must)
		if p.from != "" {
			files = append(files, ticketFile{promiseDir(kit, name) + "/" + promisedFromFile, promisedFrom("", p.from, 1, len(want))})
		}
		a.say("\nNew change: %s\n", name)
		for _, w := range want {
			a.say("  %s  %s\n", w.name, jira.Visible(w.text))
		}
		a.sayPatterns("May change", p.allow, "anything not off limits")
		a.sayPatterns("Must not touch", must, "nothing more than the project's list")
		if len(own) > 0 {
			a.sayPatterns("  of these, kept from an earlier change of this name", own, "")
		}
		if len(project) > 0 {
			a.sayPatterns("  and the project's list", project, "")
		}
		sayOverlap(ctx, root, a, p.allow, append(append([]string{}, must...), project...))
		sayBegun(ctx, root, a)
		a.say("Will write and commit:\n")
		for _, f := range files {
			a.say("  %s\n", f.path)
		}
		a.sayFromAgain(p)
		more, letters := p.fromChoices("y", "n", "e", "r", "o")
		got, err := a.choose("\nMake "+map[bool]string{true: "this promise", false: "these promises"}[len(want) == 1]+"? [y] yes   [n] no   [e] change the words"+more+"   [r] rename the change   [o] change what is off limits", letters...)
		if err != nil {
			return fmt.Errorf("%w; nothing was written", err)
		}
		switch got {
		case "n":
			a.say("Nothing was written.\n")
			return a.err
		case "e":
			if err := editSentences(a, p.sentences); err != nil {
				return fmt.Errorf("%w; nothing was written", err)
			}
			continue
		case "a", "d":
			if p.sentences, err = changeList(a, got, p.sentences); err != nil {
				return fmt.Errorf("%w; nothing was written", err)
			}
			continue
		case "r":
			to, err := a.ask("New name:")
			if err != nil {
				return fmt.Errorf("%w; nothing was written", err)
			}
			if err := p.badNewChange(ctx, root, to, profile, kit); err != nil {
				a.say("%s\n", err)
				continue
			}
			name = to
			continue
		case "o":
			if off, err = askOffLimits(ctx, a, root, name, nil, nil); err != nil {
				return fmt.Errorf("%w; nothing was written", err)
			}
			continue
		}
		if err := promisesRead(kit, files[0].text, want); err != nil {
			a.say("%s\n", err)
			continue
		}
		if err := seen.stillSeen(ctx, root, promiseDir(kit, name), promiseDir(kit, name)); err != nil {
			return fmt.Errorf("%w; nothing was written", err)
		}
		if err := p.badNewChange(ctx, root, name, profile, kit); err != nil {
			return fmt.Errorf("while you were answering: %w; nothing was written", err)
		}
		if err := commitPromise(ctx, root, a, p.subject("Promise: "+name), want, files, "proofbound task start "+name); err != nil {
			return err
		}
		if err := a.dropDraft(root, p.draft); err != nil {
			return err
		}
		if err := runTaskCtx(ctx, root, taskArgs{sub: "start", name: name}, a.out); err != nil {
			return err
		}
		a.say("When the code is done, someone other than its author reviews it: proofbound review draft <commit>\n")
		return a.err
	}
}

// fromChoices are the further answers with --from: add one, drop one.
func (p promiseArgs) fromChoices(letters ...string) (string, []string) {
	if p.from == "" {
		return "", letters
	}
	return "   [a] add one   [d] drop one", append(letters, "a", "d")
}

func changeList(a *asker, how string, sentences []string) ([]string, error) {
	if how == "a" {
		return addSentence(a, sentences)
	}
	return dropSentence(a, sentences)
}

// whichSentence asks for the place of one in the list, counted from 1.
func whichSentence(a *asker, sentences []string) (int, error) {
	for len(sentences) > 1 {
		got, err := a.ask(fmt.Sprintf("Which one, 1 to %d?", len(sentences)))
		if err != nil {
			return 0, err
		}
		if n, err := strconv.Atoi(got); err == nil && n >= 1 && n <= len(sentences) {
			return n, nil
		}
		a.say("Please give its number, counted from the top.\n")
	}
	return 1, nil
}

func editSentences(a *asker, sentences []string) error {
	n, err := whichSentence(a, sentences)
	if err != nil {
		return err
	}
	for {
		got, err := a.ask("New words:")
		if err != nil {
			return err
		}
		if why := badSentence(got); why != "" {
			a.say("%s\n", why)
			continue
		}
		sentences[n-1] = got
		return nil
	}
}

// promiseFiles are a new change's files, the spec first.
func promiseFiles(kit, name string, want []promiseRead, allow, off []string) []ticketFile {
	dir := promiseDir(kit, name) + "/"
	var files []ticketFile
	if kit == sdd.Kit {
		files = append(files,
			ticketFile{ticketSpecPath(kit, name), promiseMark + "\n\n## ADDED Requirements\n\n" + promiseBlock(kit, want)},
			ticketFile{dir + "proposal.md", "## Why\n\nAgreed with `proofbound promise`.\n\n## What Changes\n\n- The promises in specs/" + name + "/spec.md\n"})
	} else {
		files = append(files,
			ticketFile{ticketSpecPath(kit, name), "# " + name + "\n\n" + promiseMark + "\n\n## Requirements\n\n" + promiseBlock(kit, want)},
			ticketFile{dir + "tasks.md", "# Tasks\n\n- [ ] " + name + "\n"})
	}
	if len(allow) > 0 {
		files = append(files, ticketFile{dir + areaFileName, strings.Join(allow, "\n") + "\n"})
	}
	return append(files, ticketFile{dir + offLimitsFile, offListText("", off)})
}

// sayOverlap names the files --allow opens and an off-limits pattern closes.
func sayOverlap(ctx context.Context, root string, a *asker, allow, off []string) {
	var o offLimits
	for _, p := range off {
		o.add("", p)
	}
	var both []string
	for _, f := range trackedFiles(ctx, root) {
		if f != "" && len(allow) > 0 && inArea(allow, f) && o.pattern(f) != "" {
			both = append(both, f)
		}
	}
	for _, p := range allow {
		if containsString(off, p) && !containsString(both, p) {
			both = append(both, p)
		}
	}
	if len(both) > 0 {
		a.say("On both lists, and off limits wins: %s\n", printableUnit(strings.Join(shortList(both, 5), ", ")))
	}
}

// sayBegun says when code was already changed: the promise comes before its commit, not before the work.
func sayBegun(ctx context.Context, root string, a *asker) {
	var code []string
	for _, f := range uncommitted(ctx, root) {
		if !housekeepingPath(f) {
			code = append(code, f)
		}
	}
	if len(code) > 0 {
		a.say("Work has already begun: %s. The promise will come before its commit, but not before the work.\n", printableUnit(strings.Join(shortList(code, 5), ", ")))
	}
}

// uncommitted are the paths that differ from HEAD, staged, unstaged or untracked; under limits them.
func uncommitted(ctx context.Context, root string, under ...string) []string {
	args := append([]string{"--literal-pathspecs", "status", "--porcelain=v1", "-z", "-uall", "--no-renames", "--"}, under...)
	var out []string
	for _, e := range strings.Split(gitOutput(ctx, root, args...), "\x00") {
		if len(e) > 3 {
			out = append(out, e[3:])
		}
	}
	return out
}

// commitPromise writes files, commits them and nothing else, and checks that the commit holds what was
// agreed (CLI-INV-237). next is what to run when a person finishes by hand, or "".
func commitPromise(ctx context.Context, root string, a *asker, subject string, want []promiseRead, files []ticketFile, next string) error {
	if a.err != nil {
		return a.err
	}
	var paths, quoted []string
	for _, f := range files {
		path := filepath.Join(root, filepath.FromSlash(f.path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(f.text), 0o644); err != nil {
			return err
		}
		paths = append(paths, f.path)
		quoted = append(quoted, shellQuote(f.path))
	}
	message := subject
	if len(want) > 0 {
		message += "\n"
		for _, w := range want {
			message += "\n" + w.name + ": " + w.text
		}
	}
	byHand := "  git add -- " + strings.Join(quoted, " ") + "\n  git commit -m " + shellQuote(subject) + " -- " + strings.Join(quoted, " ")
	if next != "" {
		byHand += "\n  " + next
	}
	was := strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "HEAD"))
	err := gitShown(ctx, root, a.out, append([]string{"--literal-pathspecs", "add", "--"}, paths...)...)
	if err == nil {
		err = gitShown(ctx, root, a.out, append([]string{"--literal-pathspecs", "commit", "-q", "--only", "-m", message, "--"}, paths...)...)
	}
	now := strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "HEAD"))
	if err != nil && now == was {
		// They were clean or absent before, so this puts the index back: a later commit by someone else
		// must not pick them up.
		_ = gitShown(ctx, root, io.Discard, append([]string{"--literal-pathspecs", "reset", "-q", "--"}, paths...)...)
		return fmt.Errorf("git did not make the commit (%v). The files are written and no task was started. When the cause is fixed, finish by hand:\n%s", err, byHand)
	}
	var wrong []string
	for _, f := range files {
		raw, err := gitBytes(ctx, root, "show", now+":"+f.path)
		if same := bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n")); err != nil || !bytes.Equal(same, bytes.ReplaceAll([]byte(f.text), []byte("\r\n"), []byte("\n"))) {
			wrong = append(wrong, fmt.Sprintf("%s\n  agreed:\n%s  committed:\n%s", f.path, indented(f.text), indented(string(raw))))
		}
	}
	for _, p := range strings.Split(gitOutput(ctx, root, "diff-tree", "-r", "--no-commit-id", "--name-only", "--no-renames", "-z", was, now), "\x00") {
		if p != "" && !containsString(paths, p) {
			wrong = append(wrong, printableUnit(p)+": in the commit, and not part of what you agreed")
		}
	}
	if len(wrong) > 0 {
		undo := "git reset --soft " + short(was, 12)
		return fmt.Errorf("the commit %s is not what you agreed to; a git hook may have changed it. No task was started. Keep it and run the task yourself, or undo it with `%s`.\n%s", short(now, 12), undo, strings.Join(wrong, "\n"))
	}
	a.say("committed %s: %s\n", short(now, 12), subject)
	return a.err
}

func indented(s string) string {
	var b strings.Builder
	for _, l := range strings.Split(strings.TrimRight(s, "\n"), "\n") {
		b.WriteString("    | " + jira.Visible(l) + "\n")
	}
	return b.String()
}

// gitShown runs git as the person would: their identity, hooks and signing, at their terminal.
func gitShown(ctx context.Context, root string, output io.Writer, args ...string) error {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", root}, args...)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, output, output
	return cmd.Run()
}

// addable is a change `promise --add` may add to, as it stands at HEAD.
type addable struct {
	dir, file, old string
	have           []sdd.Promise
}

func readAddable(ctx context.Context, root, kit, name string) (c addable, err error) {
	dir, archived := specFolder(root, name)
	file := ticketSpecPath(kit, name)
	switch _, imported, _ := readTicketRecord(root, strings.ToUpper(name)); {
	case !promiseNameRE.MatchString(name) || dir == "":
		return c, fmt.Errorf("there is no change %q; without --add this makes a new one", printableUnit(name))
	case archived:
		return c, fmt.Errorf("%s is archived, so its promises are settled; make a new change", dir)
	case imported:
		return c, fmt.Errorf("%s was imported from Jira, which keeps its own numbers: run `proofbound ticket import %s` and add the promise with [e] at confirm", dir, strings.ToUpper(name))
	}
	if changed := uncommitted(ctx, root, dir); len(changed) > 0 {
		return c, fmt.Errorf("these files of %s differ from the last commit, and adding a promise would commit what you have not been shown: %s. Commit or undo them first", name, printableUnit(strings.Join(shortList(changed, 5), ", ")))
	}
	raw, err := gitBytes(ctx, root, "show", "HEAD:"+file)
	old := string(raw)
	if err != nil || !strings.Contains(old, promiseMark) || !onlyAdded(ctx, root, kit, name, old) {
		return c, fmt.Errorf("%s was not made by this command, so its promises are kept in its own files: add the promise there, as its format asks, and commit it", dir)
	}
	have, cause := sdd.ReadPromises(kit, old)
	if cause != "" {
		return c, fmt.Errorf("the promises in %s cannot be read (%s); fix it first", file, cause)
	}
	return addable{dir, file, old, have}, nil
}

// promiseAdd is `promise --add` (CLI-INV-238).
func promiseAdd(ctx context.Context, root string, a *asker, kit string, p promiseArgs, seen seenAt) error {
	name := p.add
	c, err := readAddable(ctx, root, kit, name)
	if err != nil {
		return err
	}
	dir, file, old, have := c.dir, c.file, c.old, c.have
	if p.from != "" {
		if err := promisedFromKept(ctx, root, name); err != nil {
			return err
		}
	}
	active, err := noOtherTask(ctx, root, name)
	if err != nil {
		return err
	}
	a.sayFrom(root, p)
	if p.from != "" {
		var fresh []string
		for _, s := range p.sentences {
			known := ""
			for _, h := range have {
				if h.Statement == s {
					known = h.Name
				}
			}
			if known == "" {
				fresh = append(fresh, s)
				continue
			}
			a.say("Already promised, and not added again: %s\n", known)
		}
		if p.sentences = fresh; len(fresh) == 0 {
			a.say("Nothing new to add. Nothing was written.\n")
			return a.err
		}
	}
	off, err := askOffLimits(ctx, a, root, name, p.not, nil)
	if err != nil {
		return fmt.Errorf("%w; nothing was written", err)
	}
	var want []promiseRead
	for _, h := range have {
		want = append(want, promiseRead{h.ID, h.Name, h.Statement})
	}
	next := nextPromise(ctx, root, kit, file, old)
	for {
		added := newPromises(kit, name, next, p.sentences)
		spec := strings.TrimSuffix(old, "\n") + "\n"
		if kit == sdd.Kit {
			spec += "\n"
		}
		spec += promiseBlock(kit, added)
		files := []ticketFile{{file, spec}}
		list, now, text, err := offListNow(ctx, root, name, dir, off)
		if err != nil {
			return err
		}
		if text != now {
			files = append(files, ticketFile{list, text})
		}
		if p.from != "" {
			at := dir + "/" + promisedFromFile
			had, _ := gitBytes(ctx, root, "show", "HEAD:"+at)
			files = append(files, ticketFile{at, promisedFrom(string(had), p.from, next, len(added))})
		}
		a.say("\nChange: %s\n", name)
		for _, w := range want {
			a.say("  %s  %s\n", w.name, jira.Visible(w.text))
		}
		for _, w := range added {
			a.say("  new: %s  %s\n", w.name, jira.Visible(w.text))
		}
		all, _ := offLines("", []byte(text))
		a.sayPatterns("Must not touch", all, "nothing more than the project's list")
		sayBegun(ctx, root, a)
		a.say("A review made before this no longer covers the change.\nWill write and commit:\n")
		for _, f := range files {
			a.say("  %s\n", f.path)
		}
		a.sayFromAgain(p)
		more, letters := p.fromChoices("y", "n", "e")
		got, err := a.choose("\nAdd "+map[bool]string{true: "it", false: "them"}[len(added) == 1]+"? [y] yes   [n] no   [e] change the new words"+more, letters...)
		if err != nil {
			return fmt.Errorf("%w; nothing was written", err)
		}
		switch got {
		case "n":
			a.say("Nothing was written.\n")
			return a.err
		case "e":
			if err := editSentences(a, p.sentences); err != nil {
				return fmt.Errorf("%w; nothing was written", err)
			}
			continue
		case "a", "d":
			if p.sentences, err = changeList(a, got, p.sentences); err != nil {
				return fmt.Errorf("%w; nothing was written", err)
			}
			continue
		}
		if err := promisesRead(kit, spec, append(append([]promiseRead{}, want...), added...)); err != nil {
			a.say("%s\n", err)
			continue
		}
		start := "proofbound task start " + name
		if active {
			start = ""
		}
		if err := seen.stillSeen(ctx, root, dir, dir); err != nil {
			return fmt.Errorf("%w; nothing was written", err)
		}
		if err := commitPromise(ctx, root, a, p.subject("Promise added: "+name), added, files, start); err != nil {
			return err
		}
		if err := a.dropDraft(root, p.draft); err != nil {
			return err
		}
		if active {
			return a.err // its task goes on, and with it a yes given for an off-limits file
		}
		return runTaskCtx(ctx, root, taskArgs{sub: "start", name: name}, a.out)
	}
}

// onlyAdded reports whether an OpenSpec change is one file with one section, the ADDED one this command
// wrote: anywhere else an appended promise could become a removal.
func onlyAdded(ctx context.Context, root, kit, name, spec string) bool {
	if kit != sdd.Kit {
		return true
	}
	for _, f := range strings.Split(gitOutput(ctx, root, "ls-tree", "-r", "-z", "--name-only", "HEAD", "--", "openspec/changes/"+name+"/specs"), "\x00") {
		if f != "" && f != ticketSpecPath(kit, name) && strings.HasSuffix(f, ".md") {
			return false
		}
	}
	lines := strings.Split(strings.ReplaceAll(spec, "\r\n", "\n"), "\n")
	fenced := sdd.Fenced(lines)
	sections := 0
	for i, l := range lines {
		if fenced[i] || !strings.HasPrefix(l, "## ") {
			continue
		}
		m := openSpecDeltaRE.FindStringSubmatch(l)
		if m == nil || !strings.EqualFold(m[1], "added") {
			return false
		}
		sections++
	}
	return sections == 1
}

// nextPromise is one above the highest number the spec ever had in this branch's history, or has now.
func nextPromise(ctx context.Context, root, kit, file, now string) int {
	re := promiseKitRE
	if kit == sdd.Kit {
		re = promiseOpenRE
	}
	high := 0
	read := func(text string) {
		for _, m := range re.FindAllStringSubmatch(text, -1) {
			if n, err := strconv.Atoi(m[1]); err == nil && n > high {
				high = n
			}
		}
	}
	read(now)
	for _, sha := range strings.Fields(gitOutput(ctx, root, "--literal-pathspecs", "log", "--full-history", "--format=%H", "HEAD", "--", file)) {
		read(gitOutput(ctx, root, "show", sha+":"+file))
	}
	return high + 1
}

// offListNow is the change's list file, its text at HEAD ("" for none) and its text with every pattern in force and
// more in it: a pattern an agent's commit dropped goes back in, or the person's commit would remove it.
func offListNow(ctx context.Context, root, name, dir string, more []string) (file, now, text string, err error) {
	own, _, _, err := ownOffLimits(ctx, root, name)
	if err != nil {
		return "", "", "", err
	}
	file, now, found := offAnswerAt(ctx, root, "HEAD", name)
	if !found || !strings.HasPrefix(file, dir+"/") {
		file, now = dir+"/"+offLimitsFile, ""
	}
	return file, now, offListText(now, append(own, more...)), nil
}

// promiseOffLimits is `promise --off-limits` (CLI-INV-241).
func promiseOffLimits(ctx context.Context, root string, a *asker, p promiseArgs, seen seenAt) error {
	name := p.offLimits
	if !taskNameRE.MatchString(name) || strings.Contains(name, sdd.SliceSep) {
		return fmt.Errorf("%q is not a change's name", printableUnit(name))
	}
	dir, archived := specFolder(root, name)
	switch {
	case dir == "":
		return fmt.Errorf("there is no change %q (openspec/changes/%s/ or specs/%s/)", name, name, name)
	case archived:
		return fmt.Errorf("%s is archived: its work is done", dir)
	}
	if err := specCommitted(ctx, root, dir); err != nil {
		return err
	}
	if changed := uncommitted(ctx, root, dir+"/"+offLimitsFile); len(changed) > 0 {
		return fmt.Errorf("%s differs from the last commit, and this would commit what you have not been shown; commit or undo it first", printableUnit(changed[0]))
	}
	if gitIgnores(ctx, root, dir+"/"+offLimitsFile) {
		return fmt.Errorf("git ignores %s/%s, so the answer would never be committed", dir, offLimitsFile)
	}
	claimed := 0
	for _, sha := range strings.Fields(gitOutput(ctx, root, "log", "--format=%H", "-F", "--grep=Intent: sdd:"+name, "HEAD")) {
		for _, c := range commitClaims(ctx, root, sha) {
			if base, _, ok := sdd.SplitSlice(c); ok {
				c = base
			}
			if c == name {
				claimed++
				break
			}
		}
	}
	off, err := askOffLimits(ctx, a, root, name, p.not, nil)
	if err != nil {
		return fmt.Errorf("%w; nothing was written", err)
	}
	file, now, text, err := offListNow(ctx, root, name, dir, off)
	if err != nil {
		return err
	}
	if text == now {
		a.say("That is already on record in %s. Nothing to commit.\n", file)
		return a.err
	}
	all, _ := offLines("", []byte(text))
	a.say("\nChange: %s\n", name)
	a.sayPatterns("Must not touch", all, "nothing more than the project's list")
	if claimed > 0 {
		a.say("%d commit(s) already claim this change. The answer does not apply to them, only to what comes after.\n", claimed)
	}
	a.say("A review made before this no longer covers the change.\nWill write and commit:\n  %s\n", file)
	got, err := a.choose("\nSave it? [y] yes   [n] no", "y", "n")
	if err != nil {
		return fmt.Errorf("%w; nothing was written", err)
	}
	if got == "n" {
		a.say("Nothing was written.\n")
		return a.err
	}
	if err := seen.stillSeen(ctx, root, dir, dir+"/"+offLimitsFile); err != nil {
		return fmt.Errorf("%w; nothing was written", err)
	}
	return commitPromise(ctx, root, a, "Off limits for "+name, nil, []ticketFile{{file, text}}, "")
}

// specCommitted refuses a change whose promises are not in the last commit: the answer alone would put
// its folder in git, and a spec written with its code would then look agreed before it (control C7).
func specCommitted(ctx context.Context, root, dir string) error {
	kit := sdd.KitSpecKit
	if strings.HasPrefix(dir, "openspec/") {
		kit = sdd.Kit
	}
	count := 0
	for _, f := range strings.Split(gitOutput(ctx, root, "ls-tree", "-r", "-z", "--name-only", "HEAD", "--", dir), "\x00") {
		rest := strings.TrimPrefix(f, dir+"/")
		parts := strings.Split(rest, "/")
		isSpec := rest == "spec.md"
		if kit == sdd.Kit {
			isSpec = len(parts) == 3 && parts[0] == "specs" && parts[2] == "spec.md"
		}
		if !isSpec {
			continue
		}
		raw, err := gitBytes(ctx, root, "show", "HEAD:"+f)
		if err != nil {
			return err
		}
		ps, cause := sdd.ReadPromises(kit, string(raw))
		if cause != "" {
			return fmt.Errorf("the promises in %s cannot be read (%s); fix and commit the spec first", printableUnit(f), cause)
		}
		count += len(ps)
	}
	if count == 0 {
		return fmt.Errorf("the last commit holds no promise in %s: commit the spec first, then answer this", dir)
	}
	return nil
}

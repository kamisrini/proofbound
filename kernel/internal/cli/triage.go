package cli

import (
	"context"
	"fmt"
	"path"
	"sort"
	"strconv"
	"strings"
)

// Review triage (docs/plans/review-triage-spec.md, CLI-INV-112..115): the bench keeps git's order and
// hunks; it lists first what nothing vouches for, folds in place what the tests caught, says which
// tests name each promise, pins the agent's findings to its lines, and warns on a large change.

// triageEntry is one part the reviewer should read first, with why and where it is.
type triageEntry struct {
	Path  string `json:"path"`
	Lines string `json:"lines"`
	Why   string `json:"why"`
	Jump  int    `json:"jump"`
	// NotShown is how to read a part the page's view does not reach (CLI-INV-112).
	NotShown string `json:"not_shown,omitempty"`
}

// benchTriage is the "Read these first" list and the page's note on how the change was sorted.
type benchTriage struct {
	First   []triageEntry `json:"first"`
	Note    string        `json:"note,omitempty"`
	Trusted bool          `json:"trusted"`
	// Size is the unit's lines of code (CLI-INV-115) and SizeWarn its warning, "" under the limit.
	Size     int    `json:"size"`
	SizeWarn string `json:"size_warn,omitempty"`
}

// triageSizeLimit is CLI-INV-115's threshold.
const triageSizeLimit = 400

// trustedRun is CLI-INV-112's trustworthy run: the tests ran, their baseline passed, and undoing the
// whole change was not "not caught" ("undo failed", or nothing to undo, still counts).
func trustedRun(t *testsResult) bool {
	return t != nil && t.Declared && t.Baseline == testsPass && t.Whole != testsNotCaught
}

// unitChanges is every path the unit changes, with git's status letter, from its base (or the
// commit's first parent) to the commit; renames off.
func unitChanges(ctx context.Context, root string, u reviewUnit) (from string, files map[string]string, order []string) {
	from = u.Base
	if !u.covering() {
		from = strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", u.Commit+"^1"))
	}
	files = map[string]string{}
	args := []string{"-c", "core.quotePath=false", "diff", "--name-status", "--no-renames", "-z"}
	if from == "" {
		args = []string{"-c", "core.quotePath=false", "diff-tree", "--root", "--name-status", "--no-renames", "-r", "-z", "--no-commit-id", u.Commit}
	} else {
		args = append(args, from, u.Commit)
	}
	if u.covering() && len(u.Paths) > 0 {
		args = append(append(args, "--"), u.Paths...)
	}
	f := strings.Split(gitOutput(ctx, root, args...), "\x00")
	for i := 0; i+1 < len(f); i += 2 {
		status, p := strings.TrimSpace(f[i]), f[i+1]
		if p == "" || status == "" {
			continue
		}
		if _, seen := files[p]; !seen {
			order = append(order, p)
		}
		files[p] = status[:1]
	}
	return from, files, order
}

// alwaysFirst is why a path is read first whatever the tests say (spec §1), "" when it is not.
func alwaysFirst(p string, testPaths []string, specDirs []string) string {
	switch {
	case agentInstructionPath(p):
		return "an agent's instructions (code, CLI-INV-83)"
	case p == claudeSettingsPath:
		return "the agent hooks' settings"
	case p == ".github/workflows/proofbound.yml":
		return "the pull-request check's workflow"
	case p == testsConfigPath:
		return "the test command and test paths Proofbound runs"
	case strings.HasPrefix(p, "gates/"), strings.HasPrefix(p, ".proofbound/"):
		return "Proofbound's own settings"
	case path.Base(p) == "scope.paths":
		return "the spec's area"
	}
	if isTestFile(p, testPaths) {
		if len(testPaths) == 0 {
			return "looks like a test file: what the tests check"
		}
		return "a test file: what the tests check"
	}
	for _, dir := range specDirs {
		if strings.HasPrefix(p, dir+"/") {
			return "the claimed spec itself changes"
		}
	}
	return ""
}

// triageFirst builds CLI-INV-112's list for the unit.
func triageFirst(ctx context.Context, root string, u reviewUnit, d draftFile, specDirs []string) benchTriage {
	var t benchTriage
	from, files, order := unitChanges(ctx, root, u)
	parent := strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", u.Commit+"^1"))
	var testPaths []string
	if cfg, found, err := readTestsConfig(ctx, root, parent); found && err == nil {
		testPaths = cfg.Paths
	}
	patterns, _, missing, invalid := areaPatternsAt(ctx, root, parent, commitClaims(ctx, root, u.Commit))
	areaKnown := invalid == "" && len(missing) == 0 && len(patterns) > 0
	limits := offLimitsAt(ctx, root, parent, commitClaims(ctx, root, u.Commit))
	if u.covering() {
		limits.merge(offLimitsAt(ctx, root, u.Base, commitClaims(ctx, root, u.Commit)))
	}
	seen := map[string]int{}
	add := func(e triageEntry) {
		k := e.Path + "\x00" + e.Lines
		if i, ok := seen[k]; ok {
			if !strings.Contains(t.First[i].Why, e.Why) {
				t.First[i].Why += "; " + e.Why
			}
			return
		}
		seen[k] = len(t.First)
		t.First = append(t.First, e)
	}
	t.Trusted = trustedRun(d.Tests)
	switch {
	case d.Tests == nil || !d.Tests.Declared:
		t.Note = "No tests are declared, so the change is not sorted by what they catch: read every part."
	case d.Tests.Baseline == "":
		t.Note = "Run the tests to sort the change by what they catch."
	case !t.Trusted:
		t.Note = "The tests' run cannot be trusted here (" + testsSummary(*d.Tests) + "), so nothing is folded: read every part."
	default:
		t.Note = "Caught means removing this part made the test command fail (failing to build counts): the tests notice it, not that they check what the promise says. Read the tests named under each promise."
	}
	notTried := false
	for _, p := range order {
		if why := alwaysFirst(p, testPaths, specDirs); why != "" {
			add(triageEntry{Path: p, Lines: "whole file", Why: why})
		}
		if rule := limits.rule(p); rule != "" {
			add(triageEntry{Path: p, Lines: "whole file", Why: rule})
		} else if areaKnown && !housekeepingPath(p) && !inArea(patterns, p) {
			add(triageEntry{Path: p, Lines: "whole file", Why: "outside the spec's area"})
		}
		if !t.Trusted && !housekeepingPath(p) && !isLockFile(p) {
			why := "not sorted by tests"
			if files[p] == "D" {
				why += " (file deleted)"
			}
			add(triageEntry{Path: p, Lines: "whole file", Why: why})
		}
	}
	if t.Trusted {
		for _, h := range d.Tests.Hunks {
			switch h.Result {
			case testsCaught:
				continue
			case testsNotCaught:
				add(triageEntry{Path: h.Path, Lines: h.Lines, Why: "no test caught it"})
			case testsNotRun:
				notTried = true
				add(triageEntry{Path: h.Path, Lines: h.Lines, Why: "not tried"})
			default:
				add(triageEntry{Path: h.Path, Lines: h.Lines, Why: "could not be checked (" + h.Result + ")"})
			}
		}
	}
	if notTried {
		t.Note += " Parts past the 20th were not tried."
	}
	for i := range t.First {
		t.First[i].Jump = jumpLineOf(t.First[i].Lines)
	}
	_ = from
	t.Size = unitCodeSize(ctx, root, u)
	if t.Size > triageSizeLimit {
		t.SizeWarn = sizeWarning(t.Size)
	}
	return t
}

// sizeWarning is CLI-INV-115's words.
func sizeWarning(n int) string {
	return fmt.Sprintf("This change is %d lines of code. Large reviews are easier to get wrong: consider claiming fewer promises per pull request (promise slices).", n)
}

// unitCodeSize is CLI-INV-115's N: added plus deleted lines (`git diff --numstat`) over the unit, not
// counting housekeeping paths, lock files or binary files.
func unitCodeSize(ctx context.Context, root string, u reviewUnit) int {
	from, _, _ := unitChanges(ctx, root, u)
	var args []string
	if from == "" {
		args = []string{"-c", "core.quotePath=false", "diff-tree", "--root", "--numstat", "--no-renames", "-r", "-z", "--no-commit-id", u.Commit}
	} else {
		args = []string{"-c", "core.quotePath=false", "diff", "--numstat", "--no-renames", "-z", from, u.Commit}
	}
	if u.covering() && len(u.Paths) > 0 {
		args = append(append(args, "--"), u.Paths...)
	}
	n := 0
	for _, rec := range strings.Split(gitOutput(ctx, root, args...), "\x00") {
		f := strings.SplitN(strings.TrimLeft(rec, "\n"), "\t", 3)
		if len(f) < 3 || f[2] == "" || housekeepingPath(f[2]) || isLockFile(f[2]) {
			continue
		}
		add, err1 := strconv.Atoi(f[0])
		del, err2 := strconv.Atoi(f[1])
		if err1 != nil || err2 != nil {
			continue // binary: "-"
		}
		n += add + del
	}
	return n
}

// markNotShown fills NotShown for each entry whose file the view does not reach.
func markNotShown(t *benchTriage, view []diffLine, u reviewUnit, from string) {
	shown := map[string]bool{}
	for _, l := range view {
		if l.Path != "" {
			shown[l.Path] = true
			shown[l.Path+"\x00"+strconv.Itoa(l.Line)] = true
		}
	}
	for i := range t.First {
		e := t.First[i]
		// A part is shown when its own first line is in the view (code review M1); a whole-file or
		// removed-only part when its file is.
		if (e.Jump > 0 && shown[e.Path+"\x00"+strconv.Itoa(e.Jump)]) || (e.Jump <= 0 && shown[e.Path]) {
			continue
		}
		read := "git show " + short(u.Commit, 12) + " -- " + t.First[i].Path
		if from != "" {
			read = "git diff " + short(from, 12) + " " + short(u.Commit, 12) + " -- " + t.First[i].Path
		}
		t.First[i].NotShown = printableUnit(read)
	}
}

// foldView folds in place (CLI-INV-112) under a trustworthy run: each hunk of a code file holding at
// least one tests part and no flagged line (a part no test caught is flagged), in a file with no
// whole-file or removed-only entry, under "Caught by the tests"; each hunk of a housekeeping file with
// no entry under "Specs, docs and Proofbound files". Every line stays in the view; agent notes and unrecorded
// lines inside are counted in the fold's summary.
func foldView(view []diffLine, t benchTriage, d draftFile) []diffLine {
	if !t.Trusted || d.Tests == nil {
		return view
	}
	// A file with a whole-file entry, or a removed-only part no test caught (it has no added line to
	// flag), folds nothing; other entries are parts, each flagged on its own lines.
	listed := map[string]bool{}
	for _, e := range t.First {
		if _, _, whole, ok := lineSpan(e.Lines); whole || !ok {
			listed[e.Path] = true
		}
	}
	parts := map[string][][2]int{}
	for _, h := range d.Tests.Hunks {
		if lo, hi, whole, ok := lineSpan(h.Lines); ok && !whole {
			parts[h.Path] = append(parts[h.Path], [2]int{lo, hi})
		}
	}
	type span struct {
		start, end int // view indexes, end exclusive
		kind, path string
	}
	var spans []span
	i := 0
	for i < len(view) {
		l := view[i]
		if l.Kind != "hunk" {
			i++
			continue
		}
		// The hunk's file: the nearest "+++" header above it.
		file := ""
		for k := i - 1; k >= 0; k-- {
			if view[k].Kind == "file" && strings.HasPrefix(view[k].Text, "+++ ") {
				file = strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(view[k].Text, "+++ "), "b/"), "\t")
				break
			}
			if view[k].Kind == "file" && strings.HasPrefix(view[k].Text, "diff --git ") {
				break
			}
		}
		j := i + 1
		for j < len(view) && view[j].Kind != "hunk" && view[j].Kind != "file" && view[j].Kind != "lock" && !strings.HasPrefix(view[j].Text, "… ") {
			j++
		}
		if file == "" || listed[file] {
			i = j
			continue
		}
		if housekeepingPath(file) {
			spans = append(spans, span{i, j, "docs", file})
			i = j
			continue
		}
		lo, hi := 1<<31-1, -1
		flagged := false
		for k := i + 1; k < j; k++ {
			if view[k].Kind == "add" {
				lo, hi = min(lo, view[k].Line), max(hi, view[k].Line)
				flagged = flagged || containsString(view[k].Flags, flagTests) || containsString(view[k].Flags, flagArea)
			}
		}
		covered := false
		for _, p := range parts[file] {
			if p[1] >= lo && p[0] <= hi {
				covered = true
			}
		}
		if covered && !flagged {
			spans = append(spans, span{i, j, "caught", file})
		}
		i = j
	}
	for _, s := range spans {
		lines, prov, agent := 0, 0, 0
		for k := s.start; k < s.end; k++ {
			if view[k].Kind == "add" || view[k].Kind == "del" {
				lines++
			}
			if containsString(view[k].Flags, flagProv) {
				prov++
			}
			agent += len(view[k].Agent)
		}
		title := "Caught by the tests"
		if s.kind == "docs" {
			title = "Specs, docs and Proofbound files: " + printableUnit(path.Base(s.path))
		}
		summary := fmt.Sprintf("%s (%d changed lines", title, lines)
		var inside []string
		if prov > 0 {
			inside = append(inside, fmt.Sprintf("%d with no recorded agent edit", prov))
		}
		if agent > 0 {
			inside = append(inside, fmt.Sprintf("%d agent finding(s)", agent))
		}
		if len(inside) > 0 {
			summary += "; inside: " + strings.Join(inside, ", ")
		}
		view[s.start].FoldOpen = summary + ")"
		view[s.end-1].FoldClose = true
	}
	return view
}

// agentLineNotes pins the agent reviewer's cited lines to the view (CLI-INV-114): each cited added
// line carries every question that cites it, with the agent's outcome and reason.
func agentLineNotes(view []diffLine, d draftFile) {
	if d.Agent == nil {
		return
	}
	at := map[string][]string{}
	var keys []string
	for _, a := range d.Agent.Answer.Answers {
		for _, l := range a.Lines {
			k := l.Path + "\x00" + strconv.Itoa(l.Line)
			if _, seen := at[k]; !seen {
				keys = append(keys, k)
			}
			at[k] = append(at[k], printableUnit(fmt.Sprintf("%s: %s, %s", agentQuestionName(a.Question), agentWord(a.Outcome), a.Reason)))
		}
	}
	sort.Strings(keys)
	for i := range view {
		if view[i].Kind != "add" {
			continue
		}
		if notes, ok := at[view[i].Path+"\x00"+strconv.Itoa(view[i].Line)]; ok {
			view[i].Agent = notes
			view[i].Flags = appendOnce(view[i].Flags, "agent")
		}
	}
}

// agentQuestionName names a question key (v-g-i, r-g-i, a-i, t-i) for a line note.
func agentQuestionName(q string) string {
	switch {
	case strings.HasPrefix(q, "v-"):
		return "Kept? (" + q + ")"
	case strings.HasPrefix(q, "r-"):
		return "Clear? (" + q + ")"
	case strings.HasPrefix(q, "a-"):
		return "Outside the area (" + q + ")"
	case strings.HasPrefix(q, "t-"):
		return "Untested part (" + q + ")"
	}
	return q
}

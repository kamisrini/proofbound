package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// The Test Notice (docs/plans/p15-test-notice-spec.md, CLI-INV-194..197): `task check --tests` undoes
// each hunk of the working-tree change in a throwaway copy, runs the person's own tests, and lists the
// parts no test noticed. It is C11's sweep (tests.go) over the P14 snapshot. It proves nothing and is
// never evidence.

const (
	noticeDefaultMinutes = 10
	noticeMaxMinutes     = 120
	noticeDefaultTimeout = 300
	noticeLimitLine      = "A noticed part can still hide a bug. This shows what your tests ignore, not that the rest is right."

	partNoticed    = "noticed"
	partNotNoticed = "not noticed"
	partUnjudged   = "could not judge"
	partSkipped    = "skipped"
)

// testPathRule is §2's rule for --tests, printed with the report.
const testPathRule = "a test, tests, Tests, __tests__ or testdata folder, or a name like *_test.*, *.test.*, *.spec.*, *_spec.rb, test_*.py, tests.py, conftest.py, *Test.java, *Test.kt, *Tests.cs"

// noticeArgs are task check's P15 flags.
type noticeArgs struct {
	command    string // --tests
	fromRepo   bool   // --tests-from-repo
	maxMinutes int    // --max-minutes (0: default)
}

func (n noticeArgs) wanted() bool { return n.command != "" || n.fromRepo }

// noticePart is one part in the report (§4).
type noticePart struct {
	Path    string `json:"path"`
	Lines   string `json:"lines"`
	Excerpt string `json:"excerpt"`
	Kind    string `json:"kind,omitempty"` // added | removed | changed (not for skipped parts)
	Result  string `json:"result"`
	Reason  string `json:"reason,omitempty"`
}

// testNotice is the report's tests section (§4).
type testNotice struct {
	Command         string       `json:"command"`
	Source          string       `json:"source"` // flag | repo
	TestPaths       string       `json:"test_paths"`
	Note            string       `json:"note,omitempty"`
	Baseline        string       `json:"baseline"` // passed | failed | timed out | unreliable
	BaselineSeconds int          `json:"baseline_seconds"`
	Whole           string       `json:"whole"` // noticed | not noticed | could not judge | not run
	WholeReason     string       `json:"whole_reason,omitempty"`
	Noticed         int          `json:"noticed"`
	NotNoticed      int          `json:"not_noticed"`
	Unjudged        int          `json:"could_not_judge"`
	Skipped         int          `json:"skipped"`
	Parts           []noticePart `json:"parts"`
}

// noticeProgress receives the progress lines (a variable so tests silence it).
var noticeProgress io.Writer = os.Stderr

// noticeNow is the clock the budget reads (a variable so tests can fix it).
var noticeNow = time.Now

// noticeConfig is the test command and test-path rule (§1). --tests-from-repo reads tests.json at the
// task's base, not at HEAD, which an agent's commits during the task could have changed (spec r1 M7).
func noticeConfig(ctx context.Context, root, base string, n noticeArgs) (testsConfig, func(string) bool, string, string, error) {
	if n.fromRepo {
		cfg, found, err := readTestsConfig(ctx, root, base)
		switch {
		case !found:
			return cfg, nil, "", "", fmt.Errorf("task check: --tests-from-repo: no %s at the task's base %s; give the command with --tests '<command>'", testsConfigPath, baseText(base))
		case err != nil:
			return cfg, nil, "", "", fmt.Errorf("task check: --tests-from-repo: %v", err)
		}
		rule := strings.Join(cfg.Paths, ", ")
		if rule == "" {
			rule = "none declared"
		}
		note := ""
		head := strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", "HEAD^{commit}"))
		if now, ok, _ := readTestsConfig(ctx, root, head); ok && (now.Run != cfg.Run || now.TimeoutSeconds != cfg.TimeoutSeconds || strings.Join(now.Paths, "\x00") != strings.Join(cfg.Paths, "\x00")) {
			note = testsConfigPath + " changed since the task's base; the base's is used"
		}
		return cfg, func(p string) bool { return inArea(cfg.Paths, p) }, rule, note, nil
	}
	cfg := testsConfig{Schema: testsConfigSchema, Run: n.command, TimeoutSeconds: noticeDefaultTimeout}
	return cfg, guessedTestPath, testPathRule, "", nil
}

// guessedTestPath is §2's rule for --tests (case-sensitive).
func guessedTestPath(p string) bool {
	segs := strings.Split(p, "/")
	for _, s := range segs[:len(segs)-1] {
		switch s {
		case "test", "tests", "Tests", "__tests__", "testdata":
			return true
		}
	}
	base := segs[len(segs)-1]
	ext := path.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	switch {
	case strings.HasSuffix(stem, "_test"), strings.HasSuffix(stem, ".test"), strings.HasSuffix(stem, ".spec"):
		return true
	case strings.HasSuffix(stem, "_spec") && ext == ".rb":
		return true
	case ext == ".py" && (strings.HasPrefix(base, "test_") || base == "tests.py" || base == "conftest.py"):
		return true
	case (ext == ".java" || ext == ".kt") && strings.HasSuffix(stem, "Test"):
		return true
	case ext == ".cs" && strings.HasSuffix(stem, "Tests"):
		return true
	}
	return false
}

// commentMarkers are §2's comment markers by extension; an extension not here is never comment-skipped.
// A bare "*" counts only inside a hunk that opens a block comment (spec r1 M2).
func commentMarkers(p string) []string {
	switch path.Ext(p) {
	case ".go", ".js", ".mjs", ".cjs", ".ts", ".tsx", ".jsx", ".java", ".kt", ".c", ".h", ".cc", ".cpp", ".hpp", ".cs", ".rs", ".swift", ".scala", ".php":
		return []string{"//", "/*"}
	case ".py", ".rb", ".sh", ".bash", ".yaml", ".yml", ".toml":
		return []string{"#"}
	case ".sql", ".lua":
		return []string{"--"}
	}
	return nil
}

// directivePrefixes look like comments but change a build or a tool's behavior: never skipped.
var directivePrefixes = []string{"//go:", "// +build", "// #cgo", "//export", "//line", "//nolint", "#!", "# -*-", "# type:", "# noqa", "# pragma", "# frozen_string_literal", "# encoding", "# coding", "/* eslint", "// eslint", "// @ts-", "/* @ts-", "/// <reference", "// prettier-ignore", "# shellcheck"}

// indentSignificant are the extensions where leading whitespace is code (spec r1 H5).
func indentSignificant(p string) bool {
	switch path.Ext(p) {
	case ".py", ".yaml", ".yml", ".hs", ".nim", ".coffee", ".pug", ".sass", ".fs":
		return true
	}
	return path.Base(p) == "Makefile" || path.Ext(p) == ".mk"
}

// skipReason says why a hunk is skipped (§2), or "".
func skipReason(p string, hunk []byte) string {
	var removed, added []string
	for _, l := range strings.Split(string(hunk), "\n")[1:] {
		switch {
		case strings.HasPrefix(l, "-"):
			removed = append(removed, l[1:])
		case strings.HasPrefix(l, "+"):
			added = append(added, l[1:])
		}
	}
	all := append(append([]string{}, removed...), added...)
	if len(all) == 0 {
		return ""
	}
	blank := true
	for _, l := range all {
		if strings.TrimSpace(l) != "" {
			blank = false
		}
	}
	if blank {
		return "blank lines only"
	}
	if formattingOnly(p, removed, added) {
		return "formatting only"
	}
	markers := commentMarkers(p)
	if len(markers) == 0 {
		return ""
	}
	// open: a block comment opened on an earlier line is still unclosed, so a line starting "*" is
	// inside it (code round M2: "/* x */" then "*p = 0;" is code).
	open := false
	for _, l := range all {
		t := strings.TrimSpace(l)
		inside := open
		if i := strings.LastIndex(t, "/*"); i >= 0 {
			open = !strings.Contains(t[i:], "*/")
		} else if strings.Contains(t, "*/") {
			open = false
		}
		if t == "" {
			continue
		}
		for _, d := range directivePrefixes {
			if strings.HasPrefix(t, d) {
				return ""
			}
		}
		hit := false
		for _, m := range markers {
			if strings.HasPrefix(t, m) {
				hit = true
			}
		}
		if inside && strings.HasPrefix(t, "*") {
			hit = true
		}
		// Code after a closing block comment on the same line is code: "/* x */ f();".
		if i := strings.Index(t, "*/"); hit && i >= 0 && strings.TrimSpace(t[i+2:]) != "" {
			hit = false
		}
		if !hit {
			return ""
		}
	}
	return "comments only"
}

// formattingOnly: the same number of lines, each equal once runs of whitespace are one space, no
// line with a quote, and leading indentation unchanged where it is code (spec r1 H5).
func formattingOnly(p string, removed, added []string) bool {
	if len(removed) == 0 || len(removed) != len(added) {
		return false
	}
	squash := func(l string) string { return strings.Join(strings.Fields(l), " ") }
	lead := func(l string) string { return l[:len(l)-len(strings.TrimLeft(l, " \t"))] }
	for i := range removed {
		r, a := removed[i], added[i]
		if strings.ContainsAny(r+a, "\"'`") && r != a {
			return false
		}
		if squash(r) != squash(a) || indentSignificant(p) && lead(r) != lead(a) {
			return false
		}
	}
	return true
}

// Part kinds (§4): what undoing it does to the file.
const (
	kindChanged = "changed" // removes added lines and restores removed ones
	kindAdded   = "added"   // removes added lines
	kindRemoved = "removed" // restores removed lines (or a deleted file)
)

type noticeUnit struct {
	testsUnit
	kind, excerpt string
}

// noticeUnits are the parts of the diff from base to the snapshot (§2): the units to undo, the
// skipped parts, and the patch that undoes every unit. A hunk that only adds lines is split at blank
// lines, so a new file or a new function is several parts, not one (spec r1 H3).
func noticeUnits(ctx context.Context, snap *snapshot, base string, isTest func(string) bool) ([]noticeUnit, []noticePart, []byte, error) {
	common := []string{"-c", "core.quotePath=false", "diff", "-M", "--no-ext-diff", "--no-textconv", "--ignore-submodules=none", "--no-color"}
	raw, err := snap.git(ctx, append(append([]string{}, common...), "--raw", "-z", "--abbrev=40", base, snap.tree)...)
	if err != nil {
		return nil, nil, nil, err
	}
	var units []noticeUnit
	var skipped []noticePart
	var whole bytes.Buffer
	fields := strings.Split(string(raw), "\x00")
	for i := 0; i < len(fields); {
		meta := fields[i]
		if meta == "" {
			i++
			continue
		}
		m := strings.Fields(strings.TrimPrefix(meta, ":"))
		if len(m) < 5 || i+1 >= len(fields) {
			return nil, nil, nil, errors.New("task check: unexpected diff output")
		}
		paths := []string{fields[i+1]}
		i += 2
		if m[4][0] == 'R' || m[4][0] == 'C' {
			if i >= len(fields) {
				return nil, nil, nil, errors.New("task check: unexpected diff output")
			}
			paths = append(paths, fields[i])
			i++
		}
		p := paths[len(paths)-1]
		// Left out (§2): housekeeping, agent instructions, tests, dependency lock files (spec r1 M5),
		// submodule pointers and Proofbound's own task file.
		if m[0] == "160000" || m[1] == "160000" || p == taskFile || isLockFile(p) {
			continue
		}
		skipPath := func(q string) bool { return housekeepingPath(q) || agentInstructionPath(q) || isTest(q) }
		if skipPath(p) || len(paths) == 2 && skipPath(paths[0]) {
			continue
		}
		full, err := snap.git(ctx, append(append(append([]string{}, common...), "-U0", "--binary", base, snap.tree, "--"), literal(paths)...)...)
		if err != nil {
			return nil, nil, nil, err
		}
		whole.Write(full)
		_, hunks := splitHunks(full)
		if len(hunks) == 0 || bytes.Contains(full, []byte("GIT binary patch")) {
			kind := kindChanged
			if m[4][0] == 'D' {
				kind = kindRemoved
			}
			units = append(units, noticeUnit{testsUnit{Path: p, Lines: wholeFileLabel(full), patch: full}, kind, ""})
			continue
		}
		// One header for every part of this file: the file as it is in the copy.
		header := []byte(fmt.Sprintf("diff --git a/%s b/%s\n--- a/%s\n+++ b/%s\n", p, p, p, p))
		if m[4][0] == 'D' {
			units = append(units, noticeUnit{testsUnit{Path: p, Lines: "file deleted", patch: full}, kindRemoved, ""})
			continue
		}
		for _, h := range hunks {
			for _, part := range splitAddOnly(h) {
				lines, ok := hunkLines(string(bytes.SplitN(part.hunk, []byte("\n"), 2)[0]))
				if !ok {
					return nil, nil, nil, fmt.Errorf("task check: unreadable hunk header in %s", printableUnit(p))
				}
				if why := skipReason(p, part.hunk); why != "" {
					skipped = append(skipped, noticePart{Path: p, Lines: lines, Excerpt: hunkExcerpt(part.hunk), Result: partSkipped, Reason: why})
					continue
				}
				units = append(units, noticeUnit{testsUnit{Path: p, Lines: lines, patch: append(append([]byte{}, header...), part.hunk...)}, part.kind, hunkExcerpt(part.hunk)})
			}
		}
	}
	return units, skipped, whole.Bytes(), nil
}

type hunkPart struct {
	hunk []byte
	kind string
}

// splitAddOnly splits a -U0 hunk that only adds lines into its blocks between blank lines, each with
// its own header, so each block can be undone alone. Other hunks are one part.
func splitAddOnly(h []byte) []hunkPart {
	lines := strings.Split(strings.TrimSuffix(string(h), "\n"), "\n")
	f := strings.Fields(lines[0])
	if len(f) < 3 {
		return []hunkPart{{h, kindChanged}}
	}
	_, oldCount, ok1 := hunkRange(f[1], "-")
	newStart, newCount, ok2 := hunkRange(f[2], "+")
	if !ok1 || !ok2 {
		return []hunkPart{{h, kindChanged}}
	}
	switch {
	case newCount == 0:
		return []hunkPart{{h, kindRemoved}}
	case oldCount > 0:
		return []hunkPart{{h, kindChanged}}
	}
	body := lines[1:]
	var out []hunkPart
	for i := 0; i < len(body); {
		if strings.TrimSpace(strings.TrimPrefix(body[i], "+")) == "" || !strings.HasPrefix(body[i], "+") {
			i++
			continue
		}
		j := i
		for j < len(body) && strings.HasPrefix(body[j], "+") && strings.TrimSpace(body[j][1:]) != "" {
			j++
		}
		// Reverse-applied with zero context, only the new side's position and lines matter; the old
		// side names the line the block follows once it is removed.
		start := newStart + i
		header := fmt.Sprintf("@@ -%d,0 +%d,%d @@", start-1, start, j-i)
		block := body[i:j]
		// The last block of a file with no final newline carries git's marker (code round M1).
		if j < len(body) && strings.HasPrefix(body[j], "\\") {
			block = append(append([]string{}, block...), body[j])
			j++
		}
		out = append(out, hunkPart{[]byte(header + "\n" + strings.Join(block, "\n") + "\n"), kindAdded})
		i = j
	}
	if len(out) == 0 {
		return []hunkPart{{h, kindAdded}}
	}
	return out
}

func hunkExcerpt(h []byte) string {
	hs := patchHunks(h)
	if len(hs) == 0 {
		return ""
	}
	return hs[0].Excerpt
}

// errInterrupted: the person stopped the sweep (§3); task check exits 130.
var errInterrupted = errors.New("interrupted")

// tempOutside refuses a TMPDIR inside the repository (§3), comparing paths with symlinks resolved.
func tempOutside(root string) error {
	resolve := func(p string) string {
		if abs, err := filepath.Abs(p); err == nil {
			p = abs
		}
		if real, err := filepath.EvalSymlinks(p); err == nil {
			p = real
		}
		return p
	}
	tmp, top := resolve(os.TempDir()), resolve(root)
	if rel, err := filepath.Rel(top, tmp); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("task check: the temporary directory %s is inside the repository; set TMPDIR to a folder outside it", os.TempDir())
	}
	return nil
}

// runTestNotice runs the sweep over the snapshot and builds the section (§3, §4).
func runTestNotice(ctx context.Context, root string, snap *snapshot, base string, n noticeArgs) (*testNotice, error) {
	cfg, isTest, rule, cfgNote, err := noticeConfig(ctx, root, base, n)
	if err != nil {
		return nil, err
	}
	nunits, skipped, whole, err := noticeUnits(ctx, snap, base, isTest)
	if err != nil {
		return nil, err
	}
	units := make([]testsUnit, len(nunits))
	for i, u := range nunits {
		units[i] = u.testsUnit
	}
	// The copy is the snapshot's index checked out: every tracked and untracked file git does not
	// ignore, with export-ignore not applied (spec r1 M4).
	export := func(dir string) error {
		_, err := snap.git(ctx, "checkout-index", "-a", "-f", "--prefix="+dir+string(filepath.Separator))
		return err
	}
	minutes := n.maxMinutes
	if minutes == 0 {
		minutes = noticeDefaultMinutes
	}
	start := noticeNow()
	opts := sweepOpts{deadline: start.Add(time.Duration(minutes) * time.Minute), now: noticeNow}
	runs, total, firstSeconds := 0, len(units)+3, 0
	tell := func(format string, a ...any) {
		if runs == 0 {
			firstSeconds = int(noticeNow().Sub(start).Round(time.Second) / time.Second)
		}
		runs++
		fmt.Fprintf(noticeProgress, "tests: run %d of about %d, %s\n", runs, total, noticeNow().Sub(start).Round(time.Second))
	}
	var res testsResult
	if err := sweepExport(ctx, export, cfg, units, whole, []string{"--unidiff-zero"}, &res, tell, opts); err != nil {
		return nil, err
	}
	tn := &testNotice{Command: cfg.Run, Source: "flag", TestPaths: rule, Note: cfgNote, BaselineSeconds: firstSeconds, Parts: []noticePart{}}
	if n.fromRepo {
		tn.Source = "repo"
	}
	switch res.Baseline {
	case testsPass:
		tn.Baseline = "passed"
	case testsTimeout:
		tn.Baseline = "timed out"
	case testsUnreliable:
		tn.Baseline = "unreliable"
	default:
		tn.Baseline = "failed"
	}
	for i, h := range res.Hunks {
		p := noticePart{Path: h.Path, Lines: h.Lines, Excerpt: nunits[i].excerpt, Kind: nunits[i].kind}
		p.Result, p.Reason = noticeResult(res.Baseline, h.Result)
		tn.Parts = append(tn.Parts, p)
	}
	tn.Parts = append(tn.Parts, skipped...)
	for _, p := range tn.Parts {
		switch p.Result {
		case partNoticed:
			tn.Noticed++
		case partNotNoticed:
			tn.NotNoticed++
		case partUnjudged:
			tn.Unjudged++
		case partSkipped:
			tn.Skipped++
		}
	}
	switch {
	case res.Baseline != testsPass:
		tn.Whole = "not run"
	case res.Whole == testsCaught:
		tn.Whole = partNoticed
	case res.Whole == testsNotCaught:
		tn.Whole = partNotNoticed
	case res.Whole == testsUndoFailed:
		tn.Whole, tn.WholeReason = partUnjudged, "the undo did not apply cleanly"
	case res.Whole == testsOutOfTime:
		tn.Whole, tn.WholeReason = partUnjudged, "time ran out"
	default:
		tn.Whole = "not run"
	}
	return tn, nil
}

// noticeResult is §4's mapping from the sweep's result to a part's.
func noticeResult(baseline, result string) (string, string) {
	switch {
	case baseline == testsUnreliable:
		return partUnjudged, "the tests failed when run again unchanged: they depend on state or order"
	case baseline != testsPass:
		return partUnjudged, "not run: the baseline did not pass"
	case result == testsCaught:
		return partNoticed, "" // a run that timed out with the part undone counts here too, as in C11
	case result == testsNotCaught:
		return partNotNoticed, ""
	case result == testsOutOfTime:
		return partUnjudged, "time ran out"
	case result == testsUndoFailed:
		return partUnjudged, "the undo did not apply cleanly"
	}
	return partUnjudged, "not run"
}

// writeTestNotice prints §4's section.
func writeTestNotice(w io.Writer, tn *testNotice) error {
	var b strings.Builder
	baseline := tn.Baseline
	if baseline == "passed" {
		baseline = fmt.Sprintf("passed (%d s)", tn.BaselineSeconds)
	}
	fmt.Fprintf(&b, "\ntests  %s        baseline: %s        runs your own command on this machine, in a temporary copy\n", printableUnit(tn.Command), baseline)
	if tn.Note != "" {
		fmt.Fprintf(&b, "%s\n", tn.Note)
	}
	switch tn.Baseline {
	case "failed":
		b.WriteString("nothing can be learned from a failing baseline. The copy holds your tracked files and the untracked files git does not ignore (no node_modules, .venv or .env): fix the tests or the command, then run this again\n")
	case "timed out":
		b.WriteString("the baseline run timed out, so nothing can be learned; fix the tests or the command, then run this again\n")
	case "unreliable":
		b.WriteString("the tests passed, then failed when run again unchanged: they depend on state or order, so no part can be judged\n")
	}
	total := len(tn.Parts)
	fmt.Fprintf(&b, "\n%d %s changed      noticed by a test: %d      NOT NOTICED: %d      could not judge: %d      skipped: %d\n\n",
		total, plural(total, "part", "parts"), tn.Noticed, tn.NotNoticed, tn.Unjudged, tn.Skipped)
	width := 0
	for _, p := range tn.Parts {
		if p.Result != partNoticed {
			width = max(width, len([]rune(printableUnit(p.Path))))
		}
	}
	width = min(width, 48)
	group := func(title, result string, withReason bool, keep func(noticePart) bool) {
		first := true
		for _, p := range tn.Parts {
			if p.Result != result || !keep(p) {
				continue
			}
			if first {
				b.WriteString(title + "\n")
				first = false
			}
			name := printableUnit(p.Path)
			if pad := width - len([]rune(name)); pad > 0 {
				name += strings.Repeat(" ", pad)
			}
			tail := p.Excerpt
			if withReason {
				tail = p.Reason
			}
			fmt.Fprintf(&b, "  %s  %-16s %s\n", name, p.Lines, tail)
		}
	}
	all := func(noticePart) bool { return true }
	group("not noticed  (undoing each of these left every test passing)", partNotNoticed, false, func(p noticePart) bool { return p.Kind != kindRemoved })
	group("not noticed, removed lines  (restoring each of these left every test passing)", partNotNoticed, false, func(p noticePart) bool { return p.Kind == kindRemoved })
	group("could not judge", partUnjudged, true, all)
	group("skipped", partSkipped, true, all)
	switch tn.Whole {
	case partNoticed:
		b.WriteString("undoing the whole change: noticed\n")
	case partNotNoticed:
		b.WriteString("undoing the whole change: NOT NOTICED (your tests pass without this change)\n")
	case partUnjudged:
		fmt.Fprintf(&b, "undoing the whole change: could not judge (%s)\n", tn.WholeReason)
	}
	fmt.Fprintf(&b, "\n%s\nComments and formatting are recognised by their look; test files are not undone (test paths: %s).\n", noticeLimitLine, tn.TestPaths)
	_, err := io.WriteString(w, b.String())
	return err
}

package cli

import (
	"context"
	"strings"
	"testing"
)

func numbered(n int, mark map[int]string) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		if m, ok := mark[i]; ok {
			b.WriteString(m + "\n")
			continue
		}
		b.WriteString("line\n")
	}
	return b.String()
}

// triageRepo: on top of ffRepo's base, a.go and c.go have 30 lines; X (claiming sdd:cart) changes
// a.go at lines 2 and 28 (two hunks), c.go at line 5, pricing.sh (outside the area), the change's own
// folder and a doc.
func triageRepo(t *testing.T) (root, x string) {
	t.Helper()
	root, _ = ffRepo(t)
	uiWrite(t, root, "src/cart/a.go", numbered(30, nil))
	uiWrite(t, root, "src/cart/c.go", numbered(30, nil))
	uiWrite(t, root, "src/cart/m.go", numbered(30, nil))
	uiWrite(t, root, testsConfigPath, `{"schema":"proofbound.tests.v1","run":"true","paths":["tests/"]}`+"\n")
	uiCommit(t, root, "owner", "thirty lines")
	uiWrite(t, root, "src/cart/a.go", numbered(30, map[int]string{2: "A2", 28: "A28"}))
	uiWrite(t, root, "src/cart/c.go", numbered(30, map[int]string{5: "C5"}))
	uiWrite(t, root, "src/pricing.sh", "p1\np2\nP3\n")
	uiWrite(t, root, "openspec/changes/cart/notes.md", "# notes\n")
	uiWrite(t, root, "docs/guide.md", "# guide\n")
	uiWrite(t, root, "src/cart/m.go", numbered(30, map[int]string{10: "M10", 13: "M13"}))
	uiWrite(t, root, "tests/cart_check.sh", "check\n")
	uiWrite(t, root, "AGENTS.md", "be careful\n")
	uiWrite(t, root, claudeSettingsPath, "{}\n")
	uiGit(t, root, "rm", "-q", "src/old.sh")
	return root, uiCommit(t, root, "owner", claim("X", "cart"))
}

func triageDraft(x, baseline, whole string) draftFile {
	return draftFile{Commit: x, Tests: &testsResult{Declared: true, Run: "make test", Baseline: baseline, Whole: whole, Hunks: []testsHunk{
		{Path: "src/cart/a.go", Lines: "line 2", Result: testsCaught},
		{Path: "src/cart/a.go", Lines: "line 28", Result: testsNotCaught},
		{Path: "src/cart/c.go", Lines: "line 5", Result: testsCaught},
		{Path: "src/pricing.sh", Lines: "line 3", Result: testsCaught},
		{Path: "src/cart/m.go", Lines: "line 10", Result: testsCaught},
		{Path: "src/cart/m.go", Lines: "line 13", Result: testsNotCaught},
		{Path: "src/old.sh", Lines: "file deleted", Result: testsNotRun},
	}}}
}

func foldAt(view []diffLine, path string, line int) string {
	open := ""
	for _, l := range view {
		if l.FoldOpen != "" {
			open = l.FoldOpen
		}
		if l.Kind == "add" && l.Path == path && l.Line == line {
			return open
		}
		if l.FoldClose {
			open = ""
		}
	}
	return "missing"
}

// TestReviewTriage is CLI-INV-112: what is read first, what folds in place, and nothing folds under a
// run that cannot be trusted.
func TestReviewTriage(t *testing.T) {
	ctx := context.Background()
	root, x := triageRepo(t)
	u := oneCommitUnit(ctx, root, x)
	specDirs := specFolders(ctx, root, x)
	d := triageDraft(x, testsPass, testsCaught)
	tri := triageFirst(ctx, root, u, d, specDirs)
	got := map[string]string{}
	for _, e := range tri.First {
		got[e.Path+" "+e.Lines] = e.Why
	}
	for k, want := range map[string]string{
		"src/cart/a.go line 28":                     "no test caught it",
		"src/pricing.sh whole file":                 "outside the spec's area",
		"openspec/changes/cart/notes.md whole file": "the claimed spec itself changes",
		"src/cart/m.go line 13":                     "no test caught it",
		"tests/cart_check.sh whole file":            "a test file: what the tests check",
		"AGENTS.md whole file":                      "an agent's instructions (code, CLI-INV-83)",
		claudeSettingsPath + " whole file":          "the agent hooks' settings",
		"src/old.sh file deleted":                   "not tried",
	} {
		if !strings.HasPrefix(got[k], want) {
			t.Errorf("read first %q: %q, want %q (all: %v)", k, got[k], want, got)
		}
	}
	for _, k := range []string{"src/cart/a.go line 2", "src/cart/c.go line 5", "docs/guide.md whole file"} {
		if _, ok := got[k]; ok {
			t.Errorf("%q is listed, but nothing says to read it first", k)
		}
	}
	if !strings.Contains(tri.Note, "Parts past the 20th were not tried.") {
		t.Errorf("a part not tried, and the note does not say so: %q", tri.Note)
	}
	view, _ := benchDiffUnit(ctx, root, u, benchFlags(d))
	n := len(view)
	view = foldView(view, tri, d)
	if len(view) != n {
		t.Fatalf("folding changed the view's lines: %d, was %d", len(view), n)
	}
	if f := foldAt(view, "src/cart/c.go", 5); !strings.HasPrefix(f, "Caught by the tests (") {
		t.Errorf("c.go's caught hunk: %q, want folded", f)
	}
	if f := foldAt(view, "src/cart/a.go", 2); !strings.HasPrefix(f, "Caught by the tests (") {
		t.Errorf("a.go's caught hunk: %q, want folded", f)
	}
	if f := foldAt(view, "src/cart/a.go", 28); f != "" {
		t.Errorf("a.go's not-caught hunk is folded: %q", f)
	}
	// One hunk holding a caught and a not-caught part stays open (code review M3).
	if f := foldAt(view, "src/cart/m.go", 10); f != "" {
		t.Errorf("a mixed hunk is folded: %q", f)
	}
	if f := foldAt(view, "src/pricing.sh", 3); f != "" {
		t.Errorf("a file outside the area is folded: %q", f)
	}
	if f := foldAt(view, "docs/guide.md", 1); !strings.HasPrefix(f, "Specs, docs and Proofbound files") {
		t.Errorf("the doc: %q, want folded as docs", f)
	}
	if f := foldAt(view, "openspec/changes/cart/notes.md", 1); f != "" {
		t.Errorf("the claimed spec's own edit is folded: %q", f)
	}
	opens, closes := 0, 0
	for _, l := range view {
		if l.FoldOpen != "" {
			opens++
		}
		if l.FoldClose {
			closes++
		}
	}
	if opens != closes || opens == 0 {
		t.Fatalf("folds open %d, close %d", opens, closes)
	}

	// A run that cannot be trusted folds nothing and lists every code file.
	for _, bad := range []draftFile{triageDraft(x, testsUnreliable, testsCaught), triageDraft(x, testsPass, testsNotCaught)} {
		tri := triageFirst(ctx, root, u, bad, specDirs)
		view, _ := benchDiffUnit(ctx, root, u, benchFlags(bad))
		for _, l := range foldView(view, tri, bad) {
			if l.FoldOpen != "" {
				t.Fatalf("baseline %s, whole %s: folded %q", bad.Tests.Baseline, bad.Tests.Whole, l.FoldOpen)
			}
		}
		listed := map[string]bool{}
		for _, e := range tri.First {
			listed[e.Path] = true
		}
		if !listed["src/cart/c.go"] || !strings.Contains(tri.Note, "cannot be trusted") {
			t.Fatalf("an untrusted run: %v %q", tri.First, tri.Note)
		}
	}
}

// TestTestsThatNameAPromise is CLI-INV-113.
func TestTestsThatNameAPromise(t *testing.T) {
	d := draftFile{Verdicts: []draftVerdict{{Obligations: []draftVerdictObligation{{ObligationID: "O-FR-002"}}}}}
	view := []diffLine{
		{Kind: "add", Path: "src/latest.go", Line: 4, Text: "+// keeps FR-002"},
		{Kind: "add", Path: "tests/unit/bids.test.ts", Line: 9, Text: "+it('FR-002 rejects a zero price', () => {"},
		{Kind: "add", Path: "src/attestation.go", Line: 1, Text: "+// FR-002"},
	}
	pl := nameLines(view, d, nil)["O-FR-002"]
	if pl == nil || len(pl.Tests) != 1 || pl.Tests[0].Path != "tests/unit/bids.test.ts" || !pl.TestsGuessed || pl.N != 3 {
		t.Fatalf("guessed: %+v", pl)
	}
	pl = nameLines(view, d, nil, "src/")["O-FR-002"]
	if pl == nil || len(pl.Tests) != 2 || pl.TestsGuessed {
		t.Fatalf("declared test paths win over the guess: %+v", pl)
	}
}

// TestAgentNotesOnLines is CLI-INV-114.
func TestAgentNotesOnLines(t *testing.T) {
	view := []diffLine{{Kind: "add", Path: "src/a.go", Line: 2}, {Kind: "add", Path: "src/a.go", Line: 3}}
	d := draftFile{Agent: &agentReview{Answer: agentReply{Answers: []agentItem{
		{Question: "v-0-0", Outcome: "NOT_SATISFIED", Reason: "not checked", Lines: []agentLine{{Path: "src/a.go", Line: 2}}},
		{Question: "t-0", Outcome: "reject", Reason: "untested", Lines: []agentLine{{Path: "src/a.go", Line: 2}}},
	}}}}
	agentLineNotes(view, d)
	if len(view[0].Agent) != 2 || !containsString(view[0].Flags, "agent") || !strings.Contains(view[0].Agent[0], "Kept? (v-0-0): Not kept, not checked") {
		t.Fatalf("cited line: %+v", view[0])
	}
	if len(view[1].Agent) != 0 || len(view[1].Flags) != 0 {
		t.Fatalf("an uncited line has a note: %+v", view[1])
	}
}

// TestSizeWarning is CLI-INV-115: N counts code only; 400 is quiet, 401 warns.
func TestSizeWarning(t *testing.T) {
	ctx := context.Background()
	root, _ := ffRepo(t)
	uiWrite(t, root, "src/cart/big.go", numbered(400, nil))
	uiWrite(t, root, "docs/huge.md", numbered(1000, nil))
	uiWrite(t, root, "src/cart/go.sum", numbered(900, nil))
	at400 := uiCommit(t, root, "owner", claim("400", "cart"))
	if n := unitCodeSize(ctx, root, oneCommitUnit(ctx, root, at400)); n != 400 {
		t.Fatalf("N = %d, want 400 (docs and the lock file not counted)", n)
	}
	uiWrite(t, root, "src/cart/one.go", "x\n")
	at1 := uiCommit(t, root, "owner", claim("1", "cart"))
	if n := unitCodeSize(ctx, root, oneCommitUnit(ctx, root, at1)); n != 1 {
		t.Fatalf("N = %d, want 1", n)
	}
	tri := triageFirst(ctx, root, oneCommitUnit(ctx, root, at400), draftFile{Commit: at400}, nil)
	if tri.Size != 400 || tri.SizeWarn != "" {
		t.Fatalf("400 lines warned: %+v", tri)
	}
	uiWrite(t, root, "src/cart/big2.go", numbered(401, nil))
	at401 := uiCommit(t, root, "owner", claim("401", "cart"))
	tri = triageFirst(ctx, root, oneCommitUnit(ctx, root, at401), draftFile{Commit: at401}, nil)
	if tri.Size != 401 || !strings.Contains(tri.SizeWarn, "Large reviews are easier to get wrong") {
		t.Fatalf("over 400 lines: %+v", tri)
	}
}

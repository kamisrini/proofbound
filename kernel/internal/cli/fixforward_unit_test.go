package cli

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// The review of the whole change, git only (CLI-INV-95, fix-forward-spec §1, §6, §11 N2, N3, N7):
// what the unit judges, with no database.

// ffRepo is a repository whose change sdd:cart declares the area src/cart/ at the base, with a
// pricing file outside it, and returns its root and base.
func ffRepo(t *testing.T) (string, string) {
	t.Helper()
	root := taskRepo(t)
	uiWrite(t, root, "openspec/changes/cart/proposal.md", "# cart\n")
	uiWrite(t, root, "openspec/changes/cart/scope.paths", "src/cart/\n")
	uiWrite(t, root, "src/cart/a.go", "a\n")
	uiWrite(t, root, "src/pricing.sh", "p1\np2\np3\n")
	uiWrite(t, root, "src/tool.sh", "tool\n")
	uiWrite(t, root, "src/gone.go", "gone\n")
	uiWrite(t, root, "src/old.sh", "old\n")
	return root, uiCommit(t, root, "owner", "base")
}

func claim(msg, change string) string { return msg + "\n\nIntent: sdd:" + change }

func hunkSet(area areaResult) map[string]bool {
	out := map[string]bool{}
	for _, h := range area.Hunks {
		out[h.Path+" "+h.Lines] = true
	}
	return out
}

func mustUnit(t *testing.T, root, base, c string, covers ...string) reviewUnit {
	t.Helper()
	u, err := coveringUnit(context.Background(), root, base, c, covers)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func mustArea(t *testing.T, root string, u reviewUnit) areaResult {
	t.Helper()
	area, err := unitArea(context.Background(), root, u)
	if err != nil {
		t.Fatal(err)
	}
	return area
}

// TestCoveringUnitKeepsTheRejectedLine is §6 "the rejected line survives" (F1-F3): a later change's
// whitespace or token edit of A's line, a move within the file, and every line-less change stay in
// the unit with today's labels; a rename is a delete plus an add.
func TestCoveringUnitKeepsTheRejectedLine(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name  string
		y     string // what Y, another change's commit, does to A's line
		wants []string
	}{
		{"untouched", "", []string{"src/pricing.sh line 3"}},
		{"whitespace by another change", "p1\np2\n  rate=2  \n", []string{"src/pricing.sh line 3"}},
		{"one token by another change", "p1\np2\nrate=3\n", []string{"src/pricing.sh line 3"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			root, base := ffRepo(t)
			uiWrite(t, root, "src/cart/a.go", "a\ntotals\n")
			uiWrite(t, root, "src/pricing.sh", "p1\np2\nrate=2\n")
			a := uiCommit(t, root, "owner", claim("add totals", "cart"))
			if c.y != "" {
				uiWrite(t, root, "src/pricing.sh", c.y)
				uiCommit(t, root, "other", claim("reformat", "billing"))
			}
			uiWrite(t, root, "src/cart/a.go", "a\ntotals fixed\n")
			b := uiCommit(t, root, "owner", claim("fix totals", "cart"))
			got := hunkSet(mustArea(t, root, mustUnit(t, root, base, b, a)))
			for _, w := range c.wants {
				if !got[w] {
					t.Fatalf("the covering unit lost %q: %v", w, got)
				}
			}
			// The fix's own diff never holds it: a review of only the fix's diff covers nothing.
			if one := hunkSet(mustArea(t, root, oneCommitUnit(ctx, root, b))); len(one) != 0 {
				t.Fatalf("calibration: B's own diff has out-of-area hunks %v", one)
			}
		})
	}
	t.Run("a move within the file, and line-less changes with today's labels", func(t *testing.T) {
		root, base := ffRepo(t)
		uiWrite(t, root, "src/pricing.sh", "p3\np1\np2\n") // A moves line 3 to the top
		if err := os.Chmod(filepath.Join(root, "src/tool.sh"), 0o755); err != nil {
			t.Fatal(err)
		}
		uiWrite(t, root, "src/logo.bin", "\x00\x01\x02binary")
		if err := os.Remove(filepath.Join(root, "src/gone.go")); err != nil {
			t.Fatal(err)
		}
		uiGit(t, root, "mv", "src/old.sh", "src/new.sh")
		uiGit(t, root, "add", "-A")
		uiGit(t, root, "update-index", "--add", "--cacheinfo", "160000,"+base+",vendor/sub")
		uiGit(t, root, "-c", "user.name=owner", "-c", "user.email=owner@example.com", "commit", "-q", "--no-verify", "-m", claim("many things", "cart"))
		a := uiGit(t, root, "rev-parse", "HEAD")
		uiWrite(t, root, "src/cart/a.go", "a\nfix\n")
		// Staged by path: `add -A` would stage the gitlink's missing folder as a deletion.
		uiGit(t, root, "add", "src/cart/a.go")
		uiGit(t, root, "-c", "user.name=owner", "-c", "user.email=owner@example.com", "commit", "-q", "--no-verify", "-m", claim("fix", "cart"))
		b := uiGit(t, root, "rev-parse", "HEAD")
		got := hunkSet(mustArea(t, root, mustUnit(t, root, base, b, a)))
		for _, w := range []string{"src/tool.sh mode change", "src/logo.bin binary file", "src/gone.go file deleted", "src/old.sh file deleted", "src/new.sh line 1", "vendor/sub line 1"} {
			if !got[w] {
				t.Errorf("missing %q in %v", w, got)
			}
		}
		moved := false
		for k := range got {
			moved = moved || strings.HasPrefix(k, "src/pricing.sh ")
		}
		if !moved {
			t.Errorf("a line moved within the file is not flagged: %v", got)
		}
	})
}

// TestCoveringUnitClosesOverMoves is §11 N2: another change renames the file holding A's rejected
// line; the unit follows it into the new path.
func TestCoveringUnitClosesOverMoves(t *testing.T) {
	root, base := ffRepo(t)
	uiWrite(t, root, "src/f.sh", "rejected=1\n")
	a := uiCommit(t, root, "owner", claim("add f", "cart"))
	uiGit(t, root, "mv", "src/f.sh", "src/g.sh")
	uiCommit(t, root, "other", claim("rename f", "billing"))
	uiWrite(t, root, "src/cart/a.go", "a\nfix\n")
	b := uiCommit(t, root, "owner", claim("fix", "cart"))
	u := mustUnit(t, root, base, b, a)
	if !containsString(u.Paths, "src/g.sh") {
		t.Fatalf("P did not close over the move: %v", u.Paths)
	}
	if got := hunkSet(mustArea(t, root, u)); !got["src/g.sh line 1"] {
		t.Fatalf("the rejected line in g is not flagged: %v", got)
	}
	// Calibration: without the closure the unit misses it.
	open := u
	open.Paths = []string{"src/cart/a.go", "src/f.sh"}
	if got := hunkSet(mustArea(t, root, open)); got["src/g.sh line 1"] {
		t.Fatal("calibration: the unclosed unit already holds g")
	}
}

// TestCoveringAreaNeverUnrejects is §11 N3: a covered commit that widens scope.paths still has its
// line judged against the area before it, and a hunk in a file a covered commit's record rejected
// always needs a decision, whatever the area says.
func TestCoveringAreaNeverUnrejects(t *testing.T) {
	t.Run("a covered commit widens the area", func(t *testing.T) {
		root, base := ffRepo(t)
		uiWrite(t, root, "openspec/changes/cart/scope.paths", "src/cart/\nsrc/pricing.sh\n")
		uiWrite(t, root, "src/pricing.sh", "p1\np2\nrate=2\n")
		a := uiCommit(t, root, "owner", claim("widen and change pricing", "cart"))
		uiWrite(t, root, "src/cart/a.go", "a\nfix\n")
		b := uiCommit(t, root, "owner", claim("fix", "cart"))
		area := mustArea(t, root, mustUnit(t, root, base, b, a))
		if !hunkSet(area)["src/pricing.sh line 3"] {
			t.Fatalf("the widened area un-rejected the line: %v", hunkSet(area))
		}
		if len(area.Warnings) == 0 || !strings.Contains(area.Warnings[0], "+src/pricing.sh") {
			t.Fatalf("no warning that the area changed: %q", area.Warnings)
		}
	})
	t.Run("a rejected hunk in a covered commit's record", func(t *testing.T) {
		root, _ := ffRepo(t)
		uiWrite(t, root, "openspec/changes/cart/scope.paths", "src/cart/\nsrc/pricing.sh\n")
		base := uiCommit(t, root, "owner", "the area holds pricing.sh from the base on")
		uiWrite(t, root, "src/pricing.sh", "p1\np2\nrate=2\n")
		a := uiCommit(t, root, "owner", claim("change pricing", "cart"))
		uiWrite(t, root, "src/cart/a.go", "a\nfix\n")
		b := uiCommit(t, root, "owner", claim("fix", "cart"))
		if got := hunkSet(mustArea(t, root, mustUnit(t, root, base, b, a))); len(got) != 0 {
			t.Fatalf("calibration: in-area hunks listed %v", got)
		}
		hunks, _ := canonicalJSON([]areaDecision{{Path: "src/pricing.sh", Lines: "line 3", Decision: "reject"}})
		rec, _ := canonicalJSON(map[string]string{"schema": areaSchema, "commit": a, "by": "alice", "key": "", "at": "x", "hunks": string(hunks)})
		uiWrite(t, root, areaRecordPath(a), string(rec)+"\n")
		uiCommit(t, root, "alice", "a's review")
		if got := hunkSet(mustArea(t, root, mustUnit(t, root, base, b, a))); !got["src/pricing.sh line 3"] {
			t.Fatalf("a hunk over a rejected one needs no decision: %v", got)
		}
	})
}

// TestCoveringUnitShowsOtherChanges is §6 interleaving: another change's in-area edit to a file in P
// is in the unit (the tests undo it), marked with its commit, and needs no decision.
func TestCoveringUnitShowsOtherChanges(t *testing.T) {
	ctx := context.Background()
	root, base := ffRepo(t)
	uiWrite(t, root, "src/cart/a.go", "a\nfrom A\n")
	a := uiCommit(t, root, "owner", claim("A", "cart"))
	uiWrite(t, root, "src/cart/a.go", "a\nfrom A\nfrom Y\n")
	y := uiCommit(t, root, "other", claim("Y", "billing"))
	uiWrite(t, root, "src/cart/b.go", "b\n")
	b := uiCommit(t, root, "owner", claim("B", "cart"))
	u := mustUnit(t, root, base, b, a)
	if area := mustArea(t, root, u); len(area.Hunks) != 0 {
		t.Fatalf("an in-area hunk needs a decision: %v", area.Hunks)
	}
	units, _, err := unitTestsUnits(ctx, root, u, testsConfig{Run: "true"})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, x := range units {
		found = found || x.Path == "src/cart/a.go" && x.Lines == "lines 2-3"
	}
	if !found {
		t.Fatalf("Y's edit is not in the unit: %+v", units)
	}
	marks := touchedBy(ctx, root, u, []areaHunk{{Path: "src/cart/a.go", Lines: "lines 2-3"}})
	if by := marks["src/cart/a.go lines 2-3"]; !containsString(by, y[:12]) || !containsString(by, a[:12]) {
		t.Fatalf("the hunk is not marked with Y and A: %v", marks)
	}
}

// TestCoveredSetFollowsAncestry is §6 order: X's commits on two parallel branches; only C's ancestors
// are covered, whatever the list order (positive calibration control: drop the ancestry filter).
func TestCoveredSetFollowsAncestry(t *testing.T) {
	ctx := context.Background()
	root, base := ffRepo(t)
	uiWrite(t, root, "src/cart/a.go", "a\nA\n")
	a := uiCommit(t, root, "owner", claim("A", "cart"))
	uiGit(t, root, "checkout", "-q", "-b", "side", base)
	uiWrite(t, root, "src/cart/s.go", "side\n")
	side := uiCommit(t, root, "owner", claim("side", "cart"))
	uiGit(t, root, "checkout", "-q", "main")
	uiWrite(t, root, "src/cart/a.go", "a\nA fixed\n")
	b := uiCommit(t, root, "owner", claim("B", "cart"))
	uiGit(t, root, "-c", "user.name=owner", "-c", "user.email=owner@example.com", "merge", "-q", "--no-ff", "--no-edit", "side", "-m", claim("merge side", "cart"))
	merge := uiGit(t, root, "rev-parse", "HEAD")
	lines := []checkLine{{commit: side, state: checkBlocked}, {commit: merge, state: checkBlocked}, {commit: a, state: checkBlocked}, {commit: b, state: checkPass}}
	if got := coveredSet(ctx, root, b, "cart", lines); strings.Join(got, ",") != a {
		t.Fatalf("covered set %v, want only %s", got, a[:12])
	}
	// A merge never covers (spec §7).
	if coveringChange(ctx, root, merge) != "" {
		t.Fatal("a merge may cover")
	}
	// A PASS commit is never covered.
	lines[2].state = checkPass
	if got := coveredSet(ctx, root, b, "cart", lines); len(got) != 0 {
		t.Fatalf("a PASS commit is covered: %v", got)
	}
}

// TestCoveringBaseIsValidated is §11 N1 for the git rule: the base must be an ancestor of C, of
// every covered commit and of HEAD.
func TestCoveringBaseIsValidated(t *testing.T) {
	ctx := context.Background()
	root, base := ffRepo(t)
	uiWrite(t, root, "src/cart/a.go", "a\nA\n")
	a := uiCommit(t, root, "owner", claim("A", "cart"))
	mid := uiCommit(t, root, "owner", "between")
	b := uiCommit(t, root, "owner", claim("B", "cart"))
	uiGit(t, root, "checkout", "-q", "-b", "side", base)
	uiWrite(t, root, "side.txt", "side\n")
	uiCommit(t, root, "owner", "side")
	uiGit(t, root, "-c", "user.name=owner", "-c", "user.email=owner@example.com", "cherry-pick", a)
	pick := uiGit(t, root, "rev-parse", "HEAD")
	uiGit(t, root, "checkout", "-q", "main")
	head := uiGit(t, root, "rev-parse", "HEAD")
	if why := baseProblem(ctx, root, base, b, head, []string{a}); why != "" {
		t.Fatalf("a good base refused: %s", why)
	}
	if why := baseProblem(ctx, root, pick, b, head, []string{a}); !strings.Contains(why, "is not an ancestor of "+b[:12]) {
		t.Fatalf("a cherry-pick on a side branch as the base: %q", why)
	}
	if why := baseProblem(ctx, root, mid, b, head, []string{a}); !strings.Contains(why, "is not an ancestor of "+a[:12]) {
		t.Fatalf("a base after A: %q", why)
	}
}

// TestCoveringHunkCap is §11 N7: hunks of a review of the whole change are never collapsed; over the
// cap the draft refuses and names it.
func TestCoveringHunkCap(t *testing.T) {
	root, base := ffRepo(t)
	var body strings.Builder
	for i := 0; i < 120; i++ {
		body.WriteString("x\nkeep\n")
	}
	uiWrite(t, root, "src/many.sh", body.String())
	uiCommit(t, root, "owner", "many lines")
	base2 := uiGit(t, root, "rev-parse", "HEAD")
	_ = base
	edited := strings.ReplaceAll(body.String(), "x\n", "y\n")
	uiWrite(t, root, "src/many.sh", edited)
	a := uiCommit(t, root, "owner", claim("touch every other line", "cart"))
	uiWrite(t, root, "src/cart/a.go", "a\nfix\n")
	b := uiCommit(t, root, "owner", claim("fix", "cart"))
	// 120 hunks in one file: never "and N more" (the one-commit review keeps its cap of 50).
	area := mustArea(t, root, mustUnit(t, root, base2, b, a))
	if len(area.Hunks) != 120 || strings.Contains(area.Hunks[len(area.Hunks)-1].Lines, "more") {
		t.Fatalf("hunks were collapsed: %d, last %q", len(area.Hunks), area.Hunks[len(area.Hunks)-1].Lines)
	}
	if one := mustArea(t, root, oneCommitUnit(context.Background(), root, a)); len(one.Hunks) != areaMaxPerFile+1 {
		t.Fatalf("calibration: the one-commit cap changed: %d", len(one.Hunks))
	}
	uiWrite(t, root, "src/more.sh", body.String())
	uiCommit(t, root, "owner", "more lines")
	base3 := uiGit(t, root, "rev-parse", "HEAD")
	uiWrite(t, root, "src/more.sh", edited)
	uiWrite(t, root, "src/many.sh", body.String())
	a2 := uiCommit(t, root, "owner", claim("240 hunks", "cart"))
	uiWrite(t, root, "src/cart/a.go", "a\nfix2\n")
	b2 := uiCommit(t, root, "owner", claim("fix", "cart"))
	_, err := unitArea(context.Background(), root, mustUnit(t, root, base3, b2, a2))
	if err == nil || !strings.Contains(err.Error(), "over the cap of 200") {
		t.Fatalf("over the cap: %v", err)
	}
}

// TestFixfwdRecordSortsCovers is the neutral calibration control (§6, §11 N7): the commits fed in
// before covers is sorted are reordered, and the signed bytes are the same.
func TestFixfwdRecordSortsCovers(t *testing.T) {
	_, key, _ := ed25519.GenerateKey(bytes.NewReader(bytes.Repeat([]byte{7}, 64)))
	one, two := strings.Repeat("a", 40), strings.Repeat("b", 40)
	u := reviewUnit{Commit: strings.Repeat("c", 40), Base: strings.Repeat("d", 40), Covers: []string{one, two}}
	first, err := fixfwdRecordBytes(u, "cart", "alice", nil, map[string]string{"x": "y"}, key, "2026-11-29T00:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	u.Covers = []string{two, one}
	second, err := fixfwdRecordBytes(u, "cart", "alice", nil, map[string]string{"x": "y"}, key, "2026-11-29T00:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Fatalf("the order of covers changed the record:\n%s\n%s", first, second)
	}
	keys := map[string]ed25519.PublicKey{"alice": key.Public().(ed25519.PublicKey)}
	fields, err := verifyRecord(first, fixfwdSchema, keys)
	if err != nil || fields["covers"] != `["`+one+`","`+two+`"]` {
		t.Fatalf("record: %v %v", fields, err)
	}
	if _, err := fixfwdRecordBytes(u, "cart", "alice", nil, nil, nil, "x"); err == nil {
		t.Fatal("an unsigned FIXFWD record was built")
	}
}

// TestOneCommitUnitIsToday is the kept-behaviour half of §6: a one-commit unit diffs the commit
// against its parent over every path, and its records are v1 with no from or covers.
func TestOneCommitUnitIsToday(t *testing.T) {
	ctx := context.Background()
	root, _ := ffRepo(t)
	uiWrite(t, root, "src/pricing.sh", "p1\np2\nrate=2\n")
	a := uiCommit(t, root, "owner", claim("A", "cart"))
	u := oneCommitUnit(ctx, root, a)
	if u.covering() || u.Paths != nil || strings.Join(u.diff("diff"), " ") != "diff "+uiGit(t, root, "rev-parse", a+"^1")+" "+a+" --" {
		t.Fatalf("one-commit unit: %+v %v", u, u.diff("diff"))
	}
	_, key, _ := ed25519.GenerateKey(bytes.NewReader(bytes.Repeat([]byte{9}, 64)))
	for name, data := range map[string]func(reviewUnit) ([]byte, error){
		"area":  func(u reviewUnit) ([]byte, error) { return unitAreaRecordBytes(u, "alice", nil, key, "t") },
		"tests": func(u reviewUnit) ([]byte, error) { return unitTestsRecordBytes(u, "alice", testsResult{}, key, "t") },
		"prov":  func(u reviewUnit) ([]byte, error) { return unitProvRecordBytes(u, "alice", provResult{}, key, "t") },
	} {
		got, err := data(u)
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]string
		if err := json.Unmarshal(got, &fields); err != nil || strings.HasSuffix(fields["schema"], ".v2") || fields["from"] != "" || fields["covers"] != "" {
			t.Fatalf("%s: a one-commit record is not v1: %s", name, got)
		}
		cover := u
		cover.Base, cover.Covers = a, []string{a}
		v2, _ := data(cover)
		if !strings.Contains(string(v2), `"from":"`+a+`"`) || !strings.Contains(string(v2), ".v2") {
			t.Fatalf("%s: a covering record is not v2: %s", name, v2)
		}
	}
}

// TestAgentNextFixForward is CLI-INV-48 amended: a BLOCKED commit gives fix_code then
// hand_off_for_re_review; a FIXED FORWARD commit gives no step and is listed as fixed forward.
func TestAgentNextFixForward(t *testing.T) {
	promises := computePromises(promiseFixture(t))
	claim := strings.Repeat("c", 40)
	ev := func(text string) auditReport {
		return auditReport{Head: strings.Repeat("h", 40), Controls: []auditControl{{ID: "C1", Evidence: []auditEvidence{{Commit: claim, Text: text}}}}}
	}
	dos := func(ans agentAnswer) string {
		var out []string
		for _, n := range ans.Next {
			if n.Do == "fix_code" || n.Do == "hand_off_for_re_review" {
				out = append(out, n.Do)
			}
		}
		return strings.Join(out, ",")
	}
	blocked := agentNext(ev("BLOCKED: the reviewer recorded NEEDS_WORK (OV-c-1)"), promises, "sdd:001-x")
	if got := dos(blocked); !strings.HasPrefix(got, "fix_code,hand_off_for_re_review") {
		t.Fatalf("BLOCKED: %s", got)
	}
	fixed := agentNext(ev(checkFixedForward+": fixed forward by "+strings.Repeat("d", 12)+" (review of the whole change)"), promises, "sdd:001-x")
	for _, n := range fixed.Next {
		if n.Do == "fix_code" && strings.Contains(n.Why, claim[:12]) {
			t.Fatalf("a fixed-forward commit asks for a fix: %+v", fixed.Next)
		}
	}
	if len(fixed.FixedForward) != 1 || fixed.FixedForward[0] != claim {
		t.Fatalf("fixed_forward = %v", fixed.FixedForward)
	}
}

// TestBenchCoverReviewer is the bench half of §6's independence case: the author of a covered
// commit, or an agent named on it, may not review the whole change on the bench.
func TestBenchCoverReviewer(t *testing.T) {
	a := strings.Repeat("a", 40)
	v := uiView{Actor: actor{Name: "owner-a"}, Report: auditReport{Commits: []auditCommit{{Commit: a, Author: "owner-a", Agents: []string{"Claude"}}}}}
	u := reviewUnit{Commit: strings.Repeat("b", 40), Base: strings.Repeat("0", 40), Covers: []string{a}}
	if err := coverReviewerFor(v, u, nil); err == nil || !strings.Contains(err.Error(), "for "+a[:12]) {
		t.Fatalf("A's author: %v", err)
	}
	v.Actor.Name = "claude"
	if err := coverReviewerFor(v, u, nil); err == nil {
		t.Fatal("an agent named on A reviews the whole change")
	}
	v.Actor.Name = "alice"
	if err := coverReviewerFor(v, u, map[string]draftFile{a: {Reviews: []draftReview{{DeclaredOwner: "alice"}}}}); err == nil {
		t.Fatal("A's spec owner reviews the whole change")
	}
	if err := coverReviewerFor(v, u, nil); err != nil {
		t.Fatalf("an independent reviewer refused: %v", err)
	}
	if err := coverReviewerFor(v, reviewUnit{Commit: u.Commit}, nil); err != nil {
		t.Fatalf("a one-commit review: %v", err)
	}
}

// TestDraftBaseIgnoresTheUpstream is code review F2: a pushed branch's upstream holds the branch's
// own commits, so the default base is the merge base with origin/HEAD, never with the upstream.
func TestDraftBaseIgnoresTheUpstream(t *testing.T) {
	ctx := context.Background()
	root, base := ffRepo(t)
	remote := filepath.Join(t.TempDir(), "remote.git")
	uiGit(t, root, "init", "-q", "--bare", remote)
	uiGit(t, root, "remote", "add", "origin", remote)
	uiGit(t, root, "push", "-q", "origin", "main")
	uiGit(t, root, "remote", "set-head", "origin", "main")
	uiGit(t, root, "checkout", "-q", "-b", "agent")
	uiWrite(t, root, "src/cart/a.go", "a\nA\n")
	uiCommit(t, root, "owner", claim("A", "cart"))
	uiGit(t, root, "push", "-q", "-u", "origin", "agent")
	uiWrite(t, root, "src/cart/a.go", "a\nB\n")
	uiCommit(t, root, "owner", claim("B", "cart"))
	got, err := draftBase(ctx, root, "")
	if err != nil || got != base {
		t.Fatalf("default base %q (%v), want the merge base with origin/HEAD %s", got, err, base[:12])
	}
}

// TestRejectionsSurviveTheirRecords is code review F5: a hunk in a file a covered commit's review
// rejected needs a decision even after that record is deleted or flipped to accept, and after the
// file is renamed.
func TestRejectionsSurviveTheirRecords(t *testing.T) {
	setup := func(t *testing.T) (root, base, a string, rec func(decision string) string) {
		root, _ = ffRepo(t)
		uiWrite(t, root, "openspec/changes/cart/scope.paths", "src/cart/\nsrc/pricing.sh\nsrc/price.sh\n")
		base = uiCommit(t, root, "owner", "pricing.sh is in the area")
		uiWrite(t, root, "src/pricing.sh", "p1\np2\nrate=2\n")
		a = uiCommit(t, root, "owner", claim("change pricing", "cart"))
		rec = func(decision string) string {
			hunks, _ := canonicalJSON([]areaDecision{{Path: "src/pricing.sh", Lines: "line 3", Decision: decision, Reason: "r"}})
			raw, _ := canonicalJSON(map[string]string{"schema": areaSchema, "commit": a, "by": "alice", "key": "", "at": "x", "hunks": string(hunks)})
			return string(raw) + "\n"
		}
		uiWrite(t, root, areaRecordPath(a), rec("reject"))
		uiCommit(t, root, "alice", "a's review")
		return root, base, a, rec
	}
	flagged := func(t *testing.T, root, base, b, a, path string) {
		t.Helper()
		area := mustArea(t, root, mustUnit(t, root, base, b, a))
		for _, h := range area.Hunks {
			if h.Path == path {
				return
			}
		}
		t.Fatalf("%s needs no decision any more: %v", path, hunkSet(area))
	}
	t.Run("the record deleted", func(t *testing.T) {
		root, base, a, _ := setup(t)
		uiGit(t, root, "rm", "-q", areaRecordPath(a))
		uiCommit(t, root, "owner", "drop the review")
		uiWrite(t, root, "src/cart/a.go", "a\nfix\n")
		b := uiCommit(t, root, "owner", claim("fix", "cart"))
		flagged(t, root, base, b, a, "src/pricing.sh")
	})
	t.Run("the reject flipped to accept", func(t *testing.T) {
		root, base, a, rec := setup(t)
		uiWrite(t, root, areaRecordPath(a), rec("accept"))
		uiCommit(t, root, "owner", "flip the review")
		uiWrite(t, root, "src/cart/a.go", "a\nfix\n")
		b := uiCommit(t, root, "owner", claim("fix", "cart"))
		flagged(t, root, base, b, a, "src/pricing.sh")
	})
	t.Run("the file renamed", func(t *testing.T) {
		root, base, a, _ := setup(t)
		uiGit(t, root, "mv", "src/pricing.sh", "src/price.sh")
		uiCommit(t, root, "other", claim("rename", "billing"))
		uiWrite(t, root, "src/cart/a.go", "a\nfix\n")
		b := uiCommit(t, root, "owner", claim("fix", "cart"))
		flagged(t, root, base, b, a, "src/price.sh")
	})
}

// TestRewordedPromiseIsListed is code review F6: a requirement reworded since a covered commit (a new
// id) is listed as changed, to decide; full ids are compared.
func TestRewordedPromiseIsListed(t *testing.T) {
	verdict := func(req string) draftFile {
		return draftFile{Verdicts: []draftVerdict{{Obligations: []draftVerdictObligation{{RequirementID: req, ObligationID: "O-FR-001"}}}}}
	}
	a := strings.Repeat("a", 40)
	fresh := func(context.Context, string) (draftFile, error) { return verdict("BR-001-export-aaaaaa"), nil }
	got := droppedPromises(context.Background(), verdict("BR-001-export-bbbbbb"), []string{a}, fresh)
	if len(got) != 1 || !got[0].Changed || got[0].Requirement != "BR-001-export-aaaaaa" {
		t.Fatalf("a reworded promise: %+v", got)
	}
	if same := droppedPromises(context.Background(), verdict("BR-001-export-aaaaaa"), []string{a}, fresh); len(same) != 0 {
		t.Fatalf("calibration: an unchanged promise is listed: %+v", same)
	}
}

// TestFixedForwardNeedsEveryChange is CLI-INV-97's multi-claim rule: a commit that also claims Y is
// fixed forward only when a valid record for Y lists it too.
func TestFixedForwardNeedsEveryChange(t *testing.T) {
	a := strings.Repeat("a", 40)
	ff := fixedForward{by: map[string]map[string]fixfwdRecord{a: {"x": {commit: strings.Repeat("c", 40)}}}}
	if _, ok := ff.records(a, []string{"sdd:x", "sdd:y"}); ok {
		t.Fatal("a commit of x and y is fixed forward by x's record alone")
	}
	if _, ok := ff.records(a, []string{"sdd:x"}); !ok {
		t.Fatal("calibration: x's record does not fix a commit of x")
	}
}

// TestBundleFixerMustBeValid is code review F4: on the bundle page, as in bundleVerified, only a
// VALID warranty fixes an entry forward; an UNREVIEWED fixer leaves it ALTERED.
func TestBundleFixerMustBeValid(t *testing.T) {
	a := strings.Repeat("a", 40)
	file := "warranty-" + strings.Repeat("c", 12) + ".json"
	entries := []bundleEntry{{Commit: a, State: checkFixedForward, FixedBy: []string{file}}, {Commit: strings.Repeat("c", 40), State: bundleUnreviewed, File: file, Covers: []string{a}}}
	for _, c := range []struct{ fixer, want string }{{bundleUnreviewed, bundleAltered}, {bundleSignatureOnly, bundleAltered}, {bundleValid, bundleFixedForward}} {
		v := bundleView{Warranties: []bundleWarranty{{InIndex: true, IndexState: checkFixedForward, Commit: a}, {File: file, InIndex: true, Result: c.fixer, Covers: []string{a}}}}
		fixedForwardRows(&v, entries)
		if v.Warranties[0].Result != c.want {
			t.Errorf("a %s fixer: %s (%s)", c.fixer, v.Warranties[0].Result, v.Warranties[0].Problem)
		}
	}
	ix := bundleIndex{Entries: entries}
	if bundleVerified(ix) != 0 {
		t.Fatal("an UNREVIEWED fixer counts")
	}
}

// TestV2WarrantyBrowserProof is code review F3: the browser check of a v2 warranty uses the body's
// schema as the domain tag, so its signature verifies there.
func TestV2WarrantyBrowserProof(t *testing.T) {
	_, key, _ := ed25519.GenerateKey(bytes.NewReader(bytes.Repeat([]byte{3}, 64)))
	body := pbwarranty.Body{Schema: pbwarranty.SchemaV2, Commit: strings.Repeat("c", 40), Records: []pbwarranty.RecordRef{{Path: "docs/verification/verdicts/AREA-x.json", SHA256: strings.Repeat("d", 64)}}}
	data, err := pbwarranty.Sign(body, key)
	if err != nil {
		t.Fatal(err)
	}
	f, err := pbwarranty.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	pub := key.Public().(ed25519.PublicKey)
	proof, ok := warrantyProof("w.json", data, pub, f.Signature.Sig)
	if !ok {
		t.Fatal("no proof")
	}
	msg, _ := base64.StdEncoding.DecodeString(proof.Bytes64)
	sig, _ := hex.DecodeString(strings.Fields(proof.Sig)[2])
	if proof.Tag != pbwarranty.SchemaV2+"\n" || !ed25519.Verify(pub, append([]byte(proof.Tag), msg...), sig) {
		t.Fatalf("the browser proof of a v2 warranty does not verify (tag %q)", proof.Tag)
	}
}

// TestInterveningRuleFailsClosed is code review M1 (Law 3): when git cannot list the commits between
// the base and C, the rule refuses rather than reading the silence as "no intervening commit".
func TestInterveningRuleFailsClosed(t *testing.T) {
	ctx := context.Background()
	root, base := ffRepo(t)
	uiWrite(t, root, "src/cart/a.go", "a\nA\n")
	a := uiCommit(t, root, "owner", claim("A", "cart"))
	uiWrite(t, root, "src/cart/a.go", "a\nB\n")
	b := uiCommit(t, root, "owner", claim("B", "cart"))
	if why := interveningProblem(ctx, root, base, b, []string{a}); why != "" {
		t.Fatalf("calibration: a clean unit refused: %s", why)
	}
	if why := interveningProblem(ctx, root, strings.Repeat("deadbeef", 5), b, []string{a}); !strings.Contains(why, "cannot list the commits") {
		t.Fatalf("a base git cannot read: %q", why)
	}
}

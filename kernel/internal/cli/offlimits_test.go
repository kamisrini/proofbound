package cli

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// offRepo is a repository with a change `cart`, a person's project list of src/payments/** and
// docs/legal/**, and files inside and outside it. area is cart's scope.paths ("" for none).
func offRepo(t *testing.T, area string) string {
	t.Helper()
	t.Setenv("CLAUDECODE", "")
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	root := taskRepo(t)
	uiWrite(t, root, "openspec/changes/cart/proposal.md", "# cart\n")
	if area != "" {
		uiWrite(t, root, "openspec/changes/cart/scope.paths", area)
	}
	uiWrite(t, root, "src/payments/pay.go", "pay\n")
	uiWrite(t, root, "src/cart/a.go", "a\n")
	uiWrite(t, root, "docs/legal/terms.md", "terms\n")
	uiWrite(t, root, offLimitsPath, "# ours\nsrc/payments/**\ndocs/legal/**\n")
	uiCommit(t, root, "owner", "start")
	return root
}

func offArea(t *testing.T, root, sha string) areaResult {
	t.Helper()
	res, err := commitArea(context.Background(), root, sha)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// offPaths is each entry's path, "!" before an off-limits one.
func offPaths(res areaResult) string {
	var out []string
	for _, h := range res.Hunks {
		mark := ""
		if h.Off != "" {
			mark = "!"
		}
		out = append(out, mark+h.Path)
	}
	return strings.Join(out, " ")
}

// touch changes files and commits them as author, claiming cart when claim is set.
func touch(t *testing.T, root, author string, claim bool, files ...string) string {
	t.Helper()
	for _, f := range files {
		appendFile(t, root, f, "more\n")
	}
	msg := "change"
	if claim {
		msg += "\n\nIntent: sdd:cart"
	}
	return uiCommit(t, root, author, msg)
}

// CLI-INV-211: which files are outside, for each pair of lists (§3), and the exempt folders.
func TestOffLimitsWhichFiles(t *testing.T) {
	all := []string{"src/payments/pay.go", "src/cart/a.go", "docs/legal/terms.md", "docs/other.md", "lib/x.go"}
	for _, c := range []struct{ name, area, list, want string }{
		{"neither", "", "", ""},
		{"scope.paths only", "src/\n", "", "lib/x.go"},
		{"off limits only", "", "src/payments/**\ndocs/legal/**\n", "!docs/legal/terms.md !src/payments/pay.go"},
		{"both, off limits wins", "src/\n", "src/payments/**\n", "!src/payments/pay.go lib/x.go"},
		{"a byte-order mark", "", "\ufeffsrc/payments/**\n", "!src/payments/pay.go"},
		{"a trailing slash", "", "src/payments/\n", "!src/payments/pay.go"},
		{"letter case", "", "SRC/Payments/**\n", "!src/payments/pay.go"},
		{"nothing matched", "", "db/**\n", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := offRepo(t, c.area)
			uiWrite(t, root, offLimitsPath, c.list)
			uiCommit(t, root, "owner", "list")
			res := offArea(t, root, touch(t, root, "claude", true, all...))
			if got := offPaths(res); got != c.want {
				t.Errorf("outside = %q, want %q", got, c.want)
			}
			if res.Declared != (c.area != "") || res.judged() != (c.area != "" || strings.Contains(c.want, "!")) {
				t.Errorf("declared %v, judged %v", res.Declared, res.judged())
			}
		})
	}
	t.Run("Proofbound's own folders under **", func(t *testing.T) {
		root := offRepo(t, "")
		uiWrite(t, root, offLimitsPath, "**\n")
		uiCommit(t, root, "owner", "list")
		sha := touch(t, root, "claude", true, "gates/g.yaml", "docs/verification/v.md", "docs/warranties/w.md", "specs/a/spec.md", "openspec/changes/cart/x.md", ".proofbound/tests.json", "README.md")
		if got := offPaths(offArea(t, root, sha)); got != "!README.md" {
			t.Errorf("outside = %q", got)
		}
	})
	t.Run("a submodule at a folder pattern", func(t *testing.T) {
		root := offRepo(t, "src/\n")
		uiWrite(t, root, offLimitsPath, "vendored/pay/\nsrc/pay/\n")
		base := uiCommit(t, root, "owner", "list")
		uiGit(t, root, "update-index", "--add", "--cacheinfo", "160000,"+base+",src/pay")
		uiGit(t, root, "-c", "user.name=claude", "commit", "-q", "-m", "bump\n\nIntent: sdd:cart")
		if got := offPaths(offArea(t, root, uiGit(t, root, "rev-parse", "HEAD"))); got != "!src/pay" {
			t.Errorf("a new submodule pointer: %q", got)
		}
	})
	t.Run("the list before the commit", func(t *testing.T) {
		root := offRepo(t, "")
		uiWrite(t, root, offLimitsPath, "")
		if got := offPaths(offArea(t, root, touch(t, root, "owner", true, "src/payments/pay.go"))); got != "!src/payments/pay.go" {
			t.Errorf("a commit that empties the list with its change: %q", got)
		}
	})
}

// CLI-INV-210: only a person's own later commit removes a pattern, whoever added it.
func TestOffLimitsWhoRemoves(t *testing.T) {
	const pay = "src/payments/pay.go"
	named := func(t *testing.T, root string) areaResult {
		t.Helper()
		return offArea(t, root, touch(t, root, "claude", true, pay))
	}
	write := func(t *testing.T, root, who, rel, body string) {
		t.Helper()
		if body == "" {
			if err := os.Remove(filepath.Join(root, rel)); err != nil {
				t.Fatal(err)
			}
		} else {
			uiWrite(t, root, rel, body)
		}
		uiCommit(t, root, who, "list")
	}
	const specList = "openspec/changes/cart/" + offLimitsFile
	for _, c := range []struct {
		name   string
		steps  [][3]string // who, file, new content ("" deletes)
		still  bool
		notice bool
	}{
		{"an agent shortens a person's list", [][3]string{{"claude", offLimitsPath, "docs/legal/**\n"}}, true, true},
		{"an agent deletes a person's list", [][3]string{{"claude", offLimitsPath, ""}}, true, true},
		{"a person shortens it", [][3]string{{"owner", offLimitsPath, "docs/legal/**\n"}}, false, false},
		{"a person deletes it", [][3]string{{"owner", offLimitsPath, ""}}, false, false},
		{"an agent removes, then a person writes it without", [][3]string{{"claude", offLimitsPath, "docs/legal/**\n"}, {"owner", offLimitsPath, "docs/legal/**\nx/**\n"}}, false, false},
		{"an agent adds, another removes", [][3]string{{"owner", offLimitsPath, "x/**\n"}, {"claude", offLimitsPath, "x/**\nsrc/payments/**\n"}, {"claude", offLimitsPath, "x/**\n"}}, true, true},
		{"an agent adds, a person removes", [][3]string{{"owner", offLimitsPath, "x/**\n"}, {"claude", offLimitsPath, "x/**\nsrc/payments/**\n"}, {"owner", offLimitsPath, "x/**\n"}}, false, false},
		{"a spec's own list, all by agents", [][3]string{{"owner", offLimitsPath, ""}, {"claude", specList, "src/payments/**\n"}, {"claude", specList, ""}}, true, true},
		{"a spec's own list, removed by a person", [][3]string{{"owner", offLimitsPath, ""}, {"claude", specList, "src/payments/**\n"}, {"owner", specList, ""}}, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := offRepo(t, "")
			for _, s := range c.steps {
				write(t, root, s[0], s[1], s[2])
			}
			res := named(t, root)
			if got := offPaths(res) == "!"+pay; got != c.still {
				t.Errorf("still off limits = %v, want %v (%q)", got, c.still, offPaths(res))
			}
			if got := strings.Contains(strings.Join(res.Limits.Notices, "\n"), "src/payments/**"); got != c.notice {
				t.Errorf("notice = %q, want one: %v", res.Limits.Notices, c.notice)
			}
		})
	}
	for _, who := range []string{"claude", "owner"} { // a person's merge is not a decision about the list
		root := offRepo(t, "")
		write(t, root, "owner", offLimitsPath, "db/**\n")
		uiGit(t, root, "checkout", "-q", "-b", "agent")
		touch(t, root, "claude", false, "lib/x.go")
		uiGit(t, root, "checkout", "-q", "main")
		write(t, root, "owner", offLimitsPath, "db/**\nsrc/payments/**\n")
		uiGit(t, root, "checkout", "-q", "agent")
		uiGit(t, root, "merge", "-q", "--no-commit", "--no-ff", "main")
		uiWrite(t, root, offLimitsPath, "db/**\n")
		uiCommit(t, root, who, "merge main")
		if got := offPaths(named(t, root)); got != "!"+pay {
			t.Errorf("a merge by %s dropped a person's pattern: %q", who, got)
		}
	}
	t.Run("a removal on main is not undone by merging an older branch", func(t *testing.T) {
		root := offRepo(t, "")
		uiGit(t, root, "checkout", "-q", "-b", "agent")
		touch(t, root, "claude", false, "lib/x.go")
		uiGit(t, root, "checkout", "-q", "main")
		write(t, root, "owner", offLimitsPath, "docs/legal/**\n")
		uiGit(t, root, "-c", "user.name=claude", "merge", "-q", "--no-ff", "-m", "merge", "agent")
		if got := offPaths(named(t, root)); got != "" {
			t.Errorf("a person's removal came back: %q", got)
		}
	})
	t.Run("an archived spec folder keeps its list", func(t *testing.T) {
		root := offRepo(t, "")
		write(t, root, "owner", offLimitsPath, "")
		write(t, root, "owner", specList, "src/payments/**\n")
		if err := os.MkdirAll(filepath.Join(root, "openspec/changes/archive"), 0o755); err != nil {
			t.Fatal(err)
		}
		uiGit(t, root, "mv", "openspec/changes/cart", "openspec/changes/archive/2026-12-30-cart")
		uiCommit(t, root, "claude", "archive")
		if got := offPaths(named(t, root)); got != "!"+pay {
			t.Errorf("after archiving: %q", got)
		}
	})
}

// CLI-INV-210: a commit an ag- key signed is not a person's, though it names no agent.
func TestOffLimitsAgentKeySigned(t *testing.T) {
	f := newPrecFixWith(t, 0, true, func(f *flowFix, _ string) {
		uiWrite(f.t, f.root, offLimitsPath, "lib/log.sh\n")
		f.commit(lanePersonA, "alice", "off limits")
	})
	// CLI-INV-216: a standing precedent never stands in for an off-limits file.
	wantIneligible(t, f.eligible(f.x), "an off-limits file always goes to a person", "a live precedent")
	uiWrite(t, f.root, offLimitsPath, "nothing/**\n")
	f.commit(lanePersonA, "ag-claude", "shorten") // a person's name, an agent's key
	if o := offLimitsAt(context.Background(), f.root, "HEAD", nil); o.pattern("lib/log.sh") == "" {
		t.Errorf("an ag- signed commit removed a pattern: %+v", o)
	}
	// A retired key is still an agent's, and a machine without ssh-keygen reads the same history.
	if err := os.Remove(filepath.Join(f.root, ".proofbound/keys/ag-claude.pub")); err != nil {
		t.Fatal(err)
	}
	f.commit(lanePersonA, "alice", "retire the agent's key")
	still := func(when string) {
		t.Helper()
		if o := offLimitsAt(context.Background(), f.root, "HEAD", nil); o.pattern("lib/log.sh") == "" || len(o.Notices) != 1 {
			t.Errorf("%s: an ag- signed commit removed a pattern: %+v", when, o)
		}
	}
	still("key retired")
	path := os.Getenv("PATH")
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	if err := os.Symlink(git, filepath.Join(bin, "git")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	still("no ssh-keygen")
	t.Setenv("PATH", path)
	uiWrite(t, f.root, offLimitsPath, "other/**\n")
	f.commit(lanePersonA, "alice", "shorten")
	if o := offLimitsAt(context.Background(), f.root, "HEAD", nil); o.pattern("lib/log.sh") != "" {
		t.Errorf("a person's signed commit did not remove it: %+v", o)
	}
}

// CLI-INV-210: what the notice says to do works, and one shared reading of the history gives every
// commit the answer its own reading gives.
func TestOffLimitsNoticeAndSharedHistory(t *testing.T) {
	ctx := context.Background()
	root := offRepo(t, "")
	list := func(who, body string) {
		t.Helper()
		uiWrite(t, root, offLimitsPath, body)
		uiCommit(t, root, who, "list")
	}
	list("claude", "docs/legal/**\n")
	uiGit(t, root, "checkout", "-q", "-b", "side", "HEAD~1")
	touch(t, root, "claude", false, "docs/other.md")
	list("owner", "src/payments/**\nside/**\n")
	uiGit(t, root, "checkout", "-q", "main")
	touch(t, root, "claude", false, "docs/other2.md")
	o := offLimitsAt(ctx, root, "HEAD", nil)
	if len(o.Notices) != 1 || !strings.Contains(o.Notices[0], "a comment line will do") {
		t.Fatalf("notice: %q", o.Notices)
	}
	list("owner", "docs/legal/**\n# payments is open now\n")
	if o := offLimitsAt(ctx, root, "HEAD", nil); o.pattern("src/payments/pay.go") != "" || len(o.Notices) != 0 {
		t.Errorf("a person did what the notice says and the pattern stayed: %+v", o)
	}
	if err := os.Remove(filepath.Join(root, offLimitsPath)); err != nil {
		t.Fatal(err)
	}
	uiCommit(t, root, "claude", "delete")
	list("owner", "# nothing is off limits\n")
	if o := offLimitsAt(ctx, root, "HEAD", nil); o.any() {
		t.Errorf("recreated with a comment only: %+v", o)
	}
	uiGit(t, root, "merge", "-q", "--no-ff", "-X", "ours", "-m", "merge side", "side")
	if o := offLimitsAt(ctx, root, "HEAD", nil); o.pattern("side/x") == "" {
		t.Fatalf("the merge dropped the side branch's pattern: %+v", o)
	}
	touch(t, root, "claude", false, "docs/other3.md") // so the merge is not the tip
	head := uiGit(t, root, "rev-parse", "HEAD")
	shared := withOffHistory(ctx, root, head)
	revs := strings.Fields(uiGit(t, root, "rev-list", "HEAD"))
	for _, rev := range revs {
		if a, b := offLimitsAt(shared, root, rev, nil), offLimitsAt(ctx, root, rev, nil); !reflect.DeepEqual(a, b) {
			t.Errorf("%s: shared %+v, own %+v", rev, a, b)
		}
	}
	h := shared.Value(offHistoryKey{}).(*offHistory)
	if len(revs) < 9 || len(h.touches) != 1 || len(h.parents) != len(revs) {
		t.Errorf("%d commits asked about: %d walks, %d in the graph", len(revs), len(h.touches), len(h.parents))
	}
}

// CLI-INV-210: check walks the history for the lists once, however many commits it asks about.
func TestOffLimitsCheckWalksOnce(t *testing.T) {
	root := offRepo(t, "")
	base := uiGit(t, root, "rev-parse", "HEAD")
	for i := 0; i < 5; i++ {
		touch(t, root, "claude", false, "docs/legal/terms.md")
	}
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	log := filepath.Join(bin, "log")
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte("#!/bin/sh\necho \"$*\" | tr '\\n' ' ' >>'"+log+"'\necho >>'"+log+"'\nexec '"+git+"' \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	got, err := uncoveredCommits(context.Background(), root, base, nil)
	raw, _ := os.ReadFile(log)
	if n := strings.Count(string(raw), "--full-history"); err != nil || len(got) != 5 || n != 1 {
		t.Errorf("%d uncovered, %d walks of the history (want 5 and 1): %v", len(got), n, err)
	}
}

// CLI-INV-210: a bad line puts every file off limits, stays sealable, and frees nothing.
func TestOffLimitsInvalid(t *testing.T) {
	ctx := context.Background()
	root := offRepo(t, "")
	uiWrite(t, root, offLimitsPath, "/abs\n")
	uiCommit(t, root, "claude", "break it")
	res := offArea(t, root, touch(t, root, "claude", true, "src/cart/a.go", "docs/other.md"))
	if offPaths(res) != "!docs/other.md !src/cart/a.go" || res.Invalid != "" || !strings.Contains(res.Hunks[0].Off, "line 1") {
		t.Fatalf("invalid list: %q %+v", offPaths(res), res)
	}
	var ds []areaDecision
	for _, h := range res.Hunks {
		ds = append(ds, areaDecision{Path: h.Path, Lines: h.Lines, Decision: "accept", Reason: "fine", Rule: h.Off})
	}
	if out, _, err := decideArea(res, ds); err != nil || out[0].Rule != "" {
		t.Errorf("not sealable, or the rule reached the record: %+v %v", out, err)
	}
	if _, _, err := decideArea(res, nil); err == nil {
		t.Error("sealed undecided")
	}
	// The person's valid pattern still holds for docs; another doc needs no claim.
	o := offLimitsAt(ctx, root, "HEAD", nil)
	if !needsClaim(o, "docs/legal/terms.md") || needsClaim(o, "docs/other.md") {
		t.Errorf("claims under an invalid list: %+v", o)
	}
	uiWrite(t, root, offLimitsPath, "src/payments/**\ndocs/legal/**\n")
	uiCommit(t, root, "claude", "repair")
	if o := offLimitsAt(ctx, root, "HEAD", nil); o.Invalid != "" {
		t.Errorf("an agent's own bad line outlived its repair: %+v", o)
	}
	uiWrite(t, root, offLimitsPath, "../x\n")
	uiCommit(t, root, "owner", "a person's typo")
	uiWrite(t, root, offLimitsPath, "x\n")
	uiCommit(t, root, "claude", "drop the bad line")
	if o := offLimitsAt(ctx, root, "HEAD", nil); o.Invalid == "" {
		t.Error("an agent dropped a person's bad line without a person")
	}
}

// CLI-INV-211: a review of the whole change counts every pattern in force before any of its commits.
func TestOffLimitsWholeChange(t *testing.T) {
	root := offRepo(t, "")
	base := uiGit(t, root, "rev-parse", "HEAD")
	first := touch(t, root, "claude", true, "src/payments/pay.go", "lib/x.go", "src/cart/a.go")
	uiWrite(t, root, offLimitsPath, "docs/legal/**\nlib/**\n") // removes payments, adds lib
	uiCommit(t, root, "owner", "list")
	last := touch(t, root, "claude", true, "src/cart/a.go")
	u := mustUnit(t, root, base, last, first)
	res, err := unitArea(context.Background(), root, u)
	if err != nil || offPaths(res) != "!lib/x.go !src/payments/pay.go" {
		t.Fatalf("whole change: %q %v", offPaths(res), err)
	}
	if got := offPaths(offArea(t, root, last)); got != "" {
		t.Errorf("one commit (neutral control): %q", got)
	}
}

// CLI-INV-211: an off-limits file is always named, whatever else a change holds.
func TestOffLimitsCap(t *testing.T) {
	root := offRepo(t, "src/cart/\n")
	for i := 0; i < areaMaxTotal+20; i++ {
		uiWrite(t, root, fmt.Sprintf("a/f%03d.go", i), "x\n")
	}
	res := offArea(t, root, touch(t, root, "claude", true, "src/payments/pay.go"))
	if len(res.Hunks) != areaMaxTotal || res.Hunks[0].Path != "src/payments/pay.go" || res.Hunks[areaMaxTotal-1].Path != "" {
		t.Errorf("%d entries, first %+v, last %+v", len(res.Hunks), res.Hunks[0], res.Hunks[len(res.Hunks)-1])
	}
	// Over the cap in off-limits files alone: one entry a file.
	line := strings.Repeat("a\nb\n", 60)
	var names []string
	for i := 0; i < 5; i++ {
		names = append(names, fmt.Sprintf("src/payments/p%d.go", i))
		uiWrite(t, root, names[i], line)
	}
	uiCommit(t, root, "owner", "files")
	for _, n := range names {
		uiWrite(t, root, n, strings.ReplaceAll(line, "a", "c"))
	}
	res = offArea(t, root, touch(t, root, "claude", true))
	if len(res.Hunks) != 5 || res.Hunks[4].Path != names[4] || res.Hunks[4].Lines != "60 changed places" {
		t.Errorf("folded: %+v", res.Hunks)
	}
}

// CLI-INV-213: a doc under an off-limits pattern needs a claim, in check and in the commit hooks.
func TestOffLimitsDocNeedsAClaim(t *testing.T) {
	ctx := context.Background()
	root := offRepo(t, "")
	base := uiGit(t, root, "rev-parse", "HEAD")
	touch(t, root, "claude", false, "docs/other.md")
	if got, err := uncoveredCommits(ctx, root, base, nil); err != nil || len(got) != 0 {
		t.Fatalf("an unlisted doc (neutral control): %+v %v", got, err)
	}
	sha := touch(t, root, "claude", false, "docs/legal/terms.md")
	if got, err := uncoveredCommits(ctx, root, base, nil); err != nil || len(got) != 1 || got[0].commit != sha {
		t.Errorf("an unclaimed off-limits doc: %+v %v", got, err)
	}
	stage(t, root, "docs/other.md")
	if code, err := stagedCode(ctx, root); err != nil || len(code) != 0 {
		t.Errorf("staged, unlisted: %v %v", code, err)
	}
	stage(t, root, "docs/legal/terms.md")
	if code, err := stagedCode(ctx, root); err != nil || !reflect.DeepEqual(code, []string{"docs/legal/terms.md"}) {
		t.Errorf("staged, listed: %v %v", code, err)
	}
}

// CLI-INV-212: C10 judges an off-limits line with no scope.paths; C6 lists a change to a list.
func TestOffLimitsAudit(t *testing.T) {
	ctx := context.Background()
	key := uiKey(t)
	setup := func(t *testing.T) (string, string, string) {
		root := offRepo(t, "")
		uiWrite(t, root, ".proofbound/keys/rita.pub", pbwarranty.PubLine(key.Public().(ed25519.PublicKey)))
		for _, name := range []string{"fl-ci", "ag-claude", "ag-bot", "ops-ci"} {
			uiWrite(t, root, ".proofbound/keys/"+name+".pub", pbwarranty.PubLine(key.Public().(ed25519.PublicKey)))
		}
		base := uiCommit(t, root, "owner", "keys")
		return root, base, touch(t, root, "claude", true, "src/payments/pay.go")
	}
	for _, c := range []struct {
		name, by string
		sign     bool
		author   string
		want     string // in the exception; "" for held
	}{
		{"no record", "", false, "claude", "no reviewer decided them"},
		{"unsigned", "rita", false, "claude", "does not verify"},
		{"signed by the author", "rita", true, "rita", "not independent"},
		{"signed by a fast lane key", "fl-ci", true, "claude", "always goes to a person"},
		{"signed by an agent's key", "ag-claude", true, "claude", "never counts as a person's decision"},
		{"signed by another agent's key", "ag-bot", true, "claude", "never counts as a person's decision"},
		{"signed by a deploy key", "ops-ci", true, "claude", "never counts as a person's decision"},
		{"signed and independent", "rita", true, "claude", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			root, base, claim := setup(t)
			if c.by != "" {
				var k ed25519.PrivateKey
				if c.sign {
					k = key
				}
				data, err := areaRecordBytes(claim, c.by, []areaDecision{{Path: "src/payments/pay.go", Lines: "line 2", Decision: "accept", Reason: "asked for"}}, k, "2026-12-30T00:00:00Z")
				if err != nil {
					t.Fatal(err)
				}
				uiWrite(t, root, areaRecordPath(claim), string(data))
				uiCommit(t, root, "rita", "review")
			}
			rep := auditReport{Head: uiGit(t, root, "rev-parse", "HEAD"), Commits: []auditCommit{{Commit: claim, Class: classClaimed, Author: c.author, Subject: "x"}}, Roles: []auditRole{}}
			var ex []string
			ctl, err := areaControl(ctx, root, base, &rep, func(_, _, _, text string) { ex = append(ex, text) })
			if err != nil {
				t.Fatal(err)
			}
			if c.want == "" && (ctl.State != auditHeld || len(ex) != 0) || c.want != "" && (len(ex) != 1 || !strings.Contains(ex[0], c.want)) {
				t.Errorf("state %s, exceptions %q, want %q", ctl.State, ex, c.want)
			}
		})
	}
	root, _, _ := setup(t)
	for _, rel := range []string{offLimitsPath, "openspec/changes/cart/" + offLimitsFile} {
		uiWrite(t, root, rel, "zz/**\n")
		if got, err := trustPaths(ctx, root, uiCommit(t, root, "owner", "list")); err != nil || !reflect.DeepEqual(got, []string{rel}) {
			t.Errorf("C6 on %s: %v %v", rel, got, err)
		}
	}
}

// CLI-INV-214: the hook refuses an off-limits file; a yes opens it for that task only.
func TestOffLimitsHook(t *testing.T) {
	ctx := context.Background()
	edit := func(root, rel string) (bool, string) {
		return perimeterDecision(ctx, call(root, "Edit", filepath.Join(root, filepath.FromSlash(rel))))
	}
	for _, area := range []string{"", "src/\n"} {
		root := offRepo(t, area)
		uiWrite(t, root, profilePath, "{}\n")
		uiCommit(t, root, "owner", "setup")
		if ok, why := edit(root, "docs/legal/terms.md"); ok || !strings.Contains(why, "no task is active") {
			t.Errorf("no task, an off-limits doc: %v %s", ok, why)
		}
		if ok, why := edit(root, "docs/other.md"); !ok {
			t.Errorf("no task, another doc (neutral control): %s", why)
		}
		mustTask(t, root, "start", "cart")
		for _, rel := range []string{"src/payments/pay.go", "docs/legal/terms.md", "SRC/payments/new.go"} {
			if ok, why := edit(root, rel); ok || !strings.Contains(why, "off limits") || strings.Contains(why, "--off-limits") {
				t.Errorf("%s: allowed %v, %s", rel, ok, why)
			}
		}
		for _, rel := range []string{"src/cart/a.go", "docs/other.md"} {
			if ok, why := edit(root, rel); !ok {
				t.Errorf("%s (neutral control): %s", rel, why)
			}
		}
		if ok, _ := edit(root, "openspec/changes/cart/"+offLimitsFile); ok {
			t.Error("an agent may write the spec's own list")
		}
		t.Setenv("CLAUDECODE", "1")
		if _, err := pbTask(t, root, "allow", "--off-limits", "src/payments/**"); err == nil {
			t.Error("a yes was taken from inside the agent's shell")
		}
		t.Setenv("CLAUDECODE", "")
		mustTask(t, root, "allow", "--off-limits", "src/payments/**")
		if ok, why := edit(root, "src/payments/pay.go"); !ok {
			t.Errorf("after a yes: %s", why)
		}
		if ok, _ := edit(root, "docs/legal/terms.md"); ok {
			t.Error("a yes opened another file")
		}
		if ok, _ := perimeterDecision(ctx, call(root, "Write", gitPathAbs(ctx, root, offLimitsAllowRel))); ok {
			t.Error("an agent may write the yes itself")
		}
		if got := offPaths(offArea(t, root, touch(t, root, "claude", true, "src/payments/pay.go"))); got != "!src/payments/pay.go" {
			t.Errorf("a yes hid the lines from the review: %q", got)
		}
		// The yes names its task: a task file changed by hand does not carry it over.
		uiWrite(t, root, taskFile, "sdd:other\n")
		if ok, _ := edit(root, "src/payments/pay.go"); ok {
			t.Error("a yes served another task")
		}
		uiWrite(t, root, taskFile, "sdd:cart\n")
		mustTask(t, root, "stop")
		mustTask(t, root, "start", "cart")
		if ok, _ := edit(root, "src/payments/pay.go"); ok {
			t.Error("a yes outlived its task")
		}
	}
	root := offRepo(t, "")
	uiWrite(t, root, offLimitsPath, "/abs\n")
	uiCommit(t, root, "owner", "typo")
	mustTask(t, root, "start", "cart")
	if ok, why := edit(root, "src/cart/a.go"); ok || !strings.Contains(why, "is invalid") {
		t.Errorf("an invalid list: %v %s", ok, why)
	}
	if _, err := pbTask(t, offRepo(t, ""), "allow", "--off-limits", "x/**"); err == nil {
		t.Error("a yes with no task")
	}
}

// CLI-INV-215: a Quick Task and task check apply the project list, --observe included.
func TestOffLimitsQuickTask(t *testing.T) {
	ctx := context.Background()
	for _, mode := range [][]string{{"--observe"}, {"--allow", "src/**"}} {
		root := offRepo(t, "")
		mustTask(t, root, append([]string{"start", "add export"}, mode...)...)
		appendFile(t, root, "src/payments/pay.go", "x\n")
		appendFile(t, root, "src/cart/a.go", "x\n")
		if ok, why := perimeterDecision(ctx, call(root, "Edit", filepath.Join(root, "src/payments/pay.go"))); ok || !strings.Contains(why, "off limits") {
			t.Errorf("%v hook: %v %s", mode, ok, why)
		}
		if ok, why := perimeterDecision(ctx, call(root, "Edit", filepath.Join(root, "src/cart/a.go"))); !ok {
			t.Errorf("%v hook (neutral control): %s", mode, why)
		}
		mustTask(t, root, "allow", "--off-limits", "src/payments/**")
		if ok, why := perimeterDecision(ctx, call(root, "Edit", filepath.Join(root, "src/payments/pay.go"))); !ok {
			t.Errorf("%v after a yes: %s", mode, why)
		}
		rep := taskCheckJSON(t, root)
		if f, _ := fileByPath(rep, "src/payments/pay.go"); f.Scope != pathOffLimits {
			t.Errorf("%v: payments is %q", mode, f.Scope)
		}
		if f, _ := fileByPath(rep, "src/cart/a.go"); f.Scope != pathInScope {
			t.Errorf("%v: cart is %q", mode, f.Scope)
		}
		if out := mustTask(t, root, "check"); !strings.Contains(out, "off limits; opened for this task with src/payments/**") || strings.Contains(out, "a person allowed") {
			t.Errorf("%v report:\n%s", mode, out)
		}
		if out := mustTask(t, root, "instructions"); !strings.Contains(out, "Do not change: src/payments/**, docs/legal/**") {
			t.Errorf("%v instructions:\n%s", mode, out)
		}
	}
	root := offRepo(t, "")
	base := uiGit(t, root, "rev-parse", "HEAD")
	mustTask(t, root, "start", "cart")
	touch(t, root, "claude", true, "docs/legal/terms.md", "docs/other.md")
	rep := taskCheckJSON(t, root, "--base", base)
	if f, _ := fileByPath(rep, "docs/legal/terms.md"); f.Scope != pathOffLimits {
		t.Errorf("spec task: %q", f.Scope)
	}
	if f, _ := fileByPath(rep, "docs/other.md"); f.Scope != pathInScope {
		t.Errorf("spec task (neutral control): %q", f.Scope)
	}
}

// CLI-INV-211: the bench's "read first" names an off-limits file and its pattern, and no other.
func TestOffLimitsReadFirst(t *testing.T) {
	ctx := context.Background()
	root := offRepo(t, "")
	sha := touch(t, root, "claude", true, "src/payments/pay.go", "src/cart/a.go")
	got := triageFirst(ctx, root, reviewUnit{Commit: sha}, draftFile{Commit: sha}, nil)
	var off []string
	for _, e := range got.First {
		if strings.Contains(e.Why, "off limits (src/payments/**)") {
			off = append(off, e.Path)
		}
	}
	if !reflect.DeepEqual(off, []string{"src/payments/pay.go"}) {
		t.Errorf("read first: %+v", got.First)
	}
}

// CLI-INV-216: a behavior lock whose area holds the file does not accept a change to it.
func TestOffLimitsLock(t *testing.T) {
	for _, c := range []struct{ list, want string }{{"src/a.sh\n", "always goes to a person"}, {"other/**\n", ""}} {
		u := newLockUnit(t, nil, nil)
		uiWrite(t, u.root, offLimitsPath, c.list)
		u.commit(lanePersonA, "", "list")
		x := u.agent(map[string]*string{"src/a.sh": strp(lockSource(20, "printf '%%s\\n' %d"))})
		if j := lockRulesGit(u.ctx, u.root, x, ""); c.want == "" && j.Why != "" || !strings.Contains(j.Why, c.want) {
			t.Errorf("%q: %q, want %q", c.list, j.Why, c.want)
		}
	}
}

// CLI-INV-217: init lets git take the list, an older repository is repaired, and a list that is not
// in force is said out loud.
func TestOffLimitsInForce(t *testing.T) {
	ctx := context.Background()
	t.Setenv("CLAUDECODE", "")
	t.Setenv("PROOFBOUND_KEY", filepath.Join(t.TempDir(), "k"))
	root := taskRepo(t)
	var out bytes.Buffer
	if err := initKit(ctx, root, "openspec", "ana", &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "tip: list what no change may touch") {
		t.Errorf("init says nothing of the list:\n%s", out.String())
	}
	uiWrite(t, root, "openspec/changes/cart/proposal.md", "# cart\n")
	uiWrite(t, root, offLimitsPath, "src/**\n")
	tracked := func() bool {
		uiGit(t, root, "add", "-A")
		return strings.Contains(uiGit(t, root, "ls-files"), offLimitsPath)
	}
	if got := mustTask(t, root, "start", "cart"); !strings.Contains(got, "only a committed list counts") {
		t.Errorf("not in force, not said: %s", got)
	}
	if !tracked() {
		t.Fatal("git add -A left the list out")
	}
	uiGit(t, root, "commit", "-q", "--no-verify", "-m", "setup")
	mustTask(t, root, "stop")
	if got := mustTask(t, root, "start", "cart"); strings.Contains(got, "in force") {
		t.Errorf("in force, still warned: %s", got)
	}
	// A repository set up before this list: its .gitignore holds every older exception but not this one.
	uiGit(t, root, "rm", "-q", "--cached", offLimitsPath)
	raw, err := os.ReadFile(filepath.Join(root, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	uiWrite(t, root, ".gitignore", strings.ReplaceAll(string(raw), "!"+offLimitsPath+"\n", ""))
	uiGit(t, root, "add", ".gitignore")
	uiGit(t, root, "commit", "-q", "--no-verify", "-m", "older")
	mustTask(t, root, "stop")
	if got := mustTask(t, root, "start", "cart"); !strings.Contains(got, "git ignores it") {
		t.Errorf("ignored, not said: %s", got)
	}
	if tracked() {
		t.Fatal("the older .gitignore did not ignore it (control)")
	}
	if err := keysInit(ctx, root, "ana", &out); err != nil {
		t.Fatal(err)
	}
	if !tracked() {
		t.Error("keys init did not repair .gitignore")
	}
}

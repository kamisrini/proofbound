package cli

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// P10 contract tests (docs/plans/p10-precedent-ledger-spec.md §6). Every one runs without the
// integration tag, so `make check` runs it.

// own is a clone with its own ledger, synced.
func (p *precFix) own(t *testing.T) *precFix {
	t.Helper()
	c := p.clone(t)
	c.ledger = openFixtureLedger(t)
	t.Cleanup(func() { _ = c.ledger.Close() })
	c.sync() // the record grows with history, as it does in use (spec revisions in order)
	return &precFix{flowFix: c, from: p.from}
}

// resign is a record's fields changed by mutate and signed again by key under name.
func resign(t *testing.T, data []byte, name string, key ed25519.PrivateKey, mutate func(m map[string]any)) []byte {
	t.Helper()
	m := map[string]any{}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	delete(m, "signature")
	m["by"], m["key"] = name, pbwarranty.Fingerprint(key.Public().(ed25519.PublicKey))
	if mutate != nil {
		mutate(m)
	}
	out, err := signRecord(m, key)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func (f *flowFix) read(rel string) []byte {
	f.t.Helper()
	data, err := os.ReadFile(filepath.Join(f.root, filepath.FromSlash(rel)))
	if err != nil {
		f.t.Fatal(err)
	}
	return data
}

// at is the precedent id at rev, verified.
func (f *flowFix) at(rev, id string) precedent {
	f.t.Helper()
	e, ok := precedentAt(context.Background(), f.root, resolvedPoint(context.Background(), f.root, rev), id)
	if !ok || e.Problem != "" {
		f.t.Fatalf("precedent %s at %s: %v %s", id, rev, ok, e.Problem)
	}
	return e.P
}

// live is "" when id is live at rev, else why (a fresh judge with the fixture's record).
func (f *flowFix) live(rev, id string) string {
	f.t.Helper()
	f.sync()
	x := resolvedPoint(context.Background(), f.root, rev)
	return newPrecEnv(f.root, f.ledger).liveAt(context.Background(), f.at(x, id), x)
}

// logCommit is a person's change appending line to lib/log.sh, claiming spec.
func (f *flowFix) logCommit(ident, line, spec string) string {
	f.t.Helper()
	appendFile(f.t, f.root, "lib/log.sh", line+"\n")
	return f.commit(ident, "", "log more\n\nIntent: sdd:"+spec)
}

// datedCommit is an empty commit by a person dated days after HEAD's date.
func (f *flowFix) datedCommit(days int, msg string) string {
	f.t.Helper()
	return f.commitAt(days, lanePersonA, "", msg)
}

// commitAt is laneFix.commit with the author and committer dates days after HEAD's date (uiGit
// drops GIT_ variables, so this runs git itself).
func (f *flowFix) commitAt(days int, ident, signer, msg string) string {
	f.t.Helper()
	d, _ := time.Parse("2006-01-02", commitDay(context.Background(), f.root, "HEAD"))
	when := d.AddDate(0, 0, days).Add(12 * time.Hour).Format(time.RFC3339)
	name, email, _ := strings.Cut(strings.TrimSuffix(ident, ">"), " <")
	args := []string{"-C", f.root, "-c", "user.name=" + name, "-c", "user.email=" + email}
	if signer != "" {
		args = append(args, "-c", "gpg.format=ssh", "-c", "user.signingkey="+f.ssh[signer], "-c", "commit.gpgsign=true")
	} else {
		args = append(args, "-c", "commit.gpgsign=false")
	}
	uiGit(f.t, f.root, "add", "-A", "-f")
	cmd := exec.Command("git", append(args, "commit", "-q", "--no-verify", "--allow-empty", "-m", msg)...)
	cmd.Env = append(repositoryGitEnv(), "GIT_COMMITTER_DATE="+when, "GIT_AUTHOR_DATE="+when)
	if out, err := cmd.CombinedOutput(); err != nil {
		f.t.Fatalf("git commit: %v\n%s", err, out)
	}
	return uiGit(f.t, f.root, "rev-parse", "HEAD")
}

// writePrecedentRecord signs p as signer by hand, past every check of `precedent set`, and writes it.
func writePrecedentRecord(t *testing.T, f *flowFix, p precedent, signer string) {
	t.Helper()
	p.By = signer
	if p.FromRecord.Path == "" {
		p.FromRecord = recordRef{Path: areaRecordPath(p.From), Digest: sha256Hex(f.read(areaRecordPath(p.From)))}
	}
	fields, err := precedentRecordFields(p)
	if err != nil {
		t.Fatal(err)
	}
	fields["key"] = pbwarranty.Fingerprint(f.keys[signer].Public().(ed25519.PublicKey))
	data, err := signRecord(fields, f.keys[signer])
	if err != nil {
		t.Fatal(err)
	}
	uiWrite(t, f.root, precedentPath(p.ID), string(data))
}

func wantRefused(t *testing.T, out string, err error, why, label string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), why) {
		t.Errorf("%s: want a refusal with %q, got %v\n%s", label, why, err, out)
	}
}

// TestRememberedDecisions (CLI-INV-159): person accepts and rejects are remembered, across deletions;
// ag-, fl- and unverifiable records are not; an empty reason reads "(no reason given)".
func TestRememberedDecisions(t *testing.T) {
	p := newPrecFix(t, 0, false)
	f := p.flowFix
	ctx := context.Background()
	uiGit(t, f.root, "checkout", "-q", "main")
	// carol logs more; bob rejects the hunk outside the area.
	c := f.logCommit("carol <carol@example.com>", precPrefix+" carol\"", "002-log")
	f.reviewWith(c, "bob", "SATISFIED", rejectArea)
	area := f.read(areaRecordPath(p.from))
	forge := func(name, suffix string, key ed25519.PrivateKey, mutate func(m map[string]any)) {
		uiWrite(t, f.root, verdictsDir+"AREA-"+p.from[:12]+"-"+suffix+".json", string(resign(t, area, name, key, mutate)))
	}
	forge("ag-codex", "ag", f.keys["ag-codex"], func(m map[string]any) {
		m["hunks"] = strings.Replace(m["hunks"].(string), "debug logging only", "agent says", 1)
	})
	forge("fl-claude", "fl", f.keys["fl-claude"], func(m map[string]any) {
		m["hunks"] = strings.Replace(m["hunks"].(string), "debug logging only", "verifier says", 1)
	})
	forge("carol", "empty", f.keys["carol"], func(m map[string]any) {
		var hs []areaDecision
		_ = json.Unmarshal([]byte(m["hunks"].(string)), &hs)
		for i := range hs {
			hs[i].Reason = ""
		}
		raw, _ := json.Marshal(hs)
		m["hunks"] = string(raw)
	})
	bad := resign(t, area, "carol", f.keys["carol"], nil)
	uiWrite(t, f.root, verdictsDir+"AREA-"+p.from[:12]+"-bad.json", strings.Replace(string(bad), "debug logging only", "tampered after signing", 1))
	f.commit(lanePersonA, "", "records of every kind")
	// bob's accept is deleted from HEAD; it is still remembered.
	uiGit(t, f.root, "rm", "-q", areaRecordPath(p.from))
	head := f.commit(lanePersonA, "", "a record deleted")
	got := rememberedDecisions(ctx, f.root, head)
	find := func(by, decision, reason string) bool {
		for _, r := range got {
			if r.By == by && r.Decision == decision && r.Path == "lib/log.sh" && strings.Contains(r.Reason, reason) {
				return true
			}
		}
		return false
	}
	if !find("bob", "accept", "debug logging only") {
		t.Errorf("bob's deleted accept is not remembered: %+v", got)
	}
	if !find("bob", "reject", "no logging here") {
		t.Errorf("bob's reject is not remembered: %+v", got)
	}
	if find("ag-codex", "accept", "") || find("fl-claude", "accept", "") {
		t.Errorf("an agent's or a verifier's decision is remembered: %+v", got)
	}
	if find("carol", "accept", "tampered") {
		t.Errorf("an unverifiable record is remembered: %+v", got)
	}
	if !find("carol", "accept", noReasonGiven) {
		t.Errorf("an empty reason does not read %q: %+v", noReasonGiven, got)
	}
	for _, r := range got {
		if r.Kind == precedentUntested && r.By == "bob" && r.Result != testsNotCaught {
			t.Errorf("an untested decision lacks its result: %+v", r)
		}
	}
}

// TestPrecedentSet (CLI-INV-159): every set-time check refuses, a record is written that verifies, and
// nothing is ever deleted.
func TestPrecedentSet(t *testing.T) {
	p := newPrecFix(t, 0, false)
	f := p.flowFix
	uiGit(t, f.root, "checkout", "-q", "main")
	exp := f.expiresIn(30)
	a := func(mut func(a *precedentSetArgs)) precedentSetArgs {
		x := areaArgs(p.from, exp)
		if mut != nil {
			mut(&x)
		}
		return x
	}
	u := func(mut func(a *precedentSetArgs)) precedentSetArgs {
		x := untestedArgs(p.from, exp)
		if mut != nil {
			mut(&x)
		}
		return x
	}
	earning := strings.TrimSpace(uiGit(t, f.root, "log", "-1", "--format=%H", "--grep=^print 2$"))
	for _, c := range []struct {
		name, signer string
		args         precedentSetArgs
		why          string
	}{
		{"an agent's key", "ag-claude", a(nil), "only a person sets a precedent"},
		{"a verifier's key", "fl-gpt", a(nil), "only a person sets a precedent"},
		{"a --from with no decision", "bob", a(func(x *precedentSetArgs) { x.from = earning }), "holds no person's accept of kind area"},
		{"a --from that is no commit", "bob", a(func(x *precedentSetArgs) { x.from = "nope" }), "not a commit reachable from HEAD"},
		{"a second pattern matching no decided path", "bob", a(func(x *precedentSetArgs) { x.paths = append(x.paths, "lib/other.sh") }), `"lib/other.sh" matches no path a person accepted`},
		{"*.go at the root", "bob", a(func(x *precedentSetArgs) { x.paths = []string{"*.go"} }), "at the root"},
		{"**", "bob", a(func(x *precedentSetArgs) { x.paths = []string{"lib/**"} }), "uses **"},
		{"* alone", "bob", a(func(x *precedentSetArgs) { x.paths = []string{"*"} }), "at the root"},
		{"a directory *", "bob", a(func(x *precedentSetArgs) { x.paths = []string{"*/log.sh"} }), "in a directory segment"},
		{"a housekeeping path", "bob", a(func(x *precedentSetArgs) { x.paths = []string{"lib/*.md"} }), "housekeeping"},
		{"a trust input", "bob", a(func(x *precedentSetArgs) { x.paths = []string{".github/workflows/ci.yml"} }), "trust input"},
		{"untested with no prefix", "bob", u(func(x *precedentSetArgs) { x.prefixes = nil }), "needs at least one --line-prefix"},
		{"a prefix a decided line does not start with", "bob", u(func(x *precedentSetArgs) { x.prefixes = []string{`echo "info:`} }), "starts with none of the prefixes"},
		{"a prefix too short", "bob", u(func(x *precedentSetArgs) { x.prefixes = []string{"ec"} }), "shorter than 3"},
		{"more than 90 days", "bob", a(func(x *precedentSetArgs) { x.expires = f.expiresIn(91) }), "more than 90 days"},
		{"an expiry in the past", "bob", a(func(x *precedentSetArgs) { x.expires = f.expiresIn(-1) }), "is not after HEAD's date"},
	} {
		out, err := f.set(c.signer, c.args)
		wantRefused(t, out, err, c.why, c.name)
	}
	if _, err := os.Stat(filepath.Join(f.root, ".proofbound", "precedents")); err == nil {
		t.Fatal("a refused precedent wrote something")
	}

	t.Run("not independent, NEEDS_WORK, not caught and a rejected path", func(t *testing.T) {
		c := p.own(t)
		g := c.flowFix
		uiGit(t, g.root, "checkout", "-q", "main")
		// alice's own accept of her own change (forged: a seal would refuse it).
		appendFile(t, g.root, "lib/log.sh", precPrefix+" mine\"\n")
		mine := g.commit(lanePersonA, "", "log mine (claims nothing)")
		uiWrite(t, g.root, verdictsDir+"AREA-"+mine[:12]+".json", string(resign(t, g.read(areaRecordPath(p.from)), "alice", g.keys["alice"], func(m map[string]any) { m["commit"] = mine })))
		g.commit(lanePersonA, "", "alice accepts her own")
		out, err := g.set("bob", areaArgs(mine, exp))
		wantRefused(t, out, err, "is not independent", "not independent")
		// a TESTS accept whose part was not "not caught".
		appendFile(t, g.root, "lib/log.sh", precPrefix+" not run\"\n")
		notRun := g.commit(lanePersonA, "", "log not run (claims nothing)")
		uiWrite(t, g.root, verdictsDir+"TESTS-"+notRun[:12]+".json", string(resign(t, g.read(testsRecordPath(p.from)), "carol", g.keys["carol"], func(m map[string]any) {
			m["commit"] = notRun
			m["hunks"] = strings.ReplaceAll(m["hunks"].(string), `"result":"not caught"`, `"result":"not run"`)
		})))
		g.commit(lanePersonA, "", "carol accepts a part not run")
		out, err = g.set("bob", untestedArgs(notRun, exp))
		wantRefused(t, out, err, `not "not caught"`, "not caught")
		// a change whose latest counting verdict is NEEDS_WORK.
		nw := g.logCommit(lanePersonA, precPrefix+" needs work\"", "002-log")
		g.reviewWith(nw, "bob", "NOT_SATISFIED", acceptAll("logging"))
		out, err = g.set("bob", areaArgs(nw, exp))
		wantRefused(t, out, err, "latest counting verdict NEEDS_WORK", "needs work")
		// a person's reject of the decided path anywhere in history refuses it for good.
		out, err = g.set("bob", areaArgs(p.from, exp))
		if err != nil {
			t.Fatalf("calibration (neutral): %v\n%s", err, out)
		}
		_ = os.RemoveAll(filepath.Join(g.root, ".proofbound", "precedents"))
		rj := g.logCommit("carol <carol@example.com>", precPrefix+" rejected\"", "001-export")
		g.reviewWith(rj, "bob", "SATISFIED", rejectArea)
		out, err = g.set("bob", areaArgs(p.from, exp))
		wantRefused(t, out, err, "a person's reject of a path is permanent", "rejected path")
	})

	// Written, verifying; never deleted.
	out, err := f.set("bob", a(nil))
	if err != nil {
		t.Fatalf("set: %v\n%s", err, out)
	}
	if !strings.Contains(out, "applies to every change") || !strings.Contains(out, "set from "+p.from[:12]) {
		t.Errorf("the reach is not said:\n%s", out)
	}
	rel := precedentPath(precAreaID)
	data := f.read(rel)
	fields, err := verifyRecord(data, precedentSchema, declaredKeys(context.Background(), f.root, "HEAD"))
	if err != nil || fields["by"] != "bob" || fields["id"] != precAreaID || fields["from"] != p.from {
		t.Fatalf("the record does not verify: %v %v", err, fields)
	}
	if _, err := f.set("bob", u(nil)); err != nil {
		t.Fatalf("set untested: %v", err)
	}
	f.commit(lanePersonB, "", "precedents")
	if pr := f.at("HEAD", precUntested); len(pr.FromHunks) == 0 || pr.FromRecord.Digest == "" || pr.Created == "" {
		t.Errorf("the untested precedent lacks its decision: %+v", pr)
	}
	var rout bytes.Buffer
	t.Setenv("PROOFBOUND_KEY", f.keyFile["bob"])
	if err := precedentRevoke(context.Background(), f.root, precAreaID, "too broad", &rout); err != nil {
		t.Fatal(err)
	}
	revoked := revocationPath(precAreaID, sha256Hex(data))
	f.commit(lanePersonB, "", "revoked")
	if out, err := f.set("bob", a(func(x *precedentSetArgs) { x.reason = "narrower now" })); err != nil {
		t.Fatalf("set again: %v\n%s", err, out)
	}
	for _, rel := range []string{rel, revoked} {
		if _, err := os.Stat(filepath.Join(f.root, filepath.FromSlash(rel))); err != nil {
			t.Errorf("%s was deleted", rel)
		}
	}
	if err := precedentRevoke(context.Background(), f.root, precAreaID, "again", &rout); err != nil {
		t.Errorf("revoking the new digest: %v", err)
	}
	if err := precedentRevoke(context.Background(), f.root, precAreaID, "again", &rout); err == nil || !strings.Contains(err.Error(), "already revoked") {
		t.Errorf("a second revocation of one digest: %v", err)
	}
}

// TestPrecedentSetSpecOwner (CLI-INV-159, code round M2): an accept by an owner of a spec --from
// claims is not independent (as C10 reads it), so it cannot seed a precedent; nor can it be used,
// since liveAt runs the set-time checks again.
func TestPrecedentSetSpecOwner(t *testing.T) {
	var from string
	f := newFlowFixWith(t, 0, func(f *flowFix) {
		// bob owns 002-log's spec, from before alice's change. carol reviews it (the review command
		// refuses an owner), and the AREA and TESTS records carry bob's accepts instead (forged: an
		// owner's signed accept, which only C10 and the precedent rules can refuse).
		profile := strings.Replace(string(f.read(".proofbound/sdd-profile.json")), `"owners":   [ `, `"owners":   [ { "pattern": "specs/002-log/**", "owner": "bob" }, `, 1)
		uiWrite(t, f.root, ".proofbound/sdd-profile.json", profile)
		f.commit(lanePersonA, "", "bob owns the log spec")
		from = precSetupBy(t, f, "carol")
		for _, rel := range []string{areaRecordPath(from), testsRecordPath(from)} {
			uiWrite(t, f.root, rel, string(resign(t, f.read(rel), "bob", f.keys["bob"], nil)))
		}
		uiGit(t, f.root, "add", "-A", "-f")
		uiGit(t, f.root, "-c", "user.name=carol", "-c", "user.email=carol@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "--no-verify", "--amend", "--no-edit")
	})
	if rs := rememberedDecisions(context.Background(), f.root, "HEAD"); len(rs) == 0 || rs[len(rs)-1].By != "bob" {
		t.Fatalf("calibration: bob's accept is not remembered: %+v", rs)
	}
	uiGit(t, f.root, "checkout", "-q", "main")
	out, err := f.set("carol", areaArgs(from, f.expiresIn(30)))
	wantRefused(t, out, err, "bob is a spec owner of "+from[:12], "a spec owner's accept")
	// A hand-signed record (set never would sign it) is not live either.
	writePrecedentRecord(t, f, precedent{ID: precAreaID, Kind: precedentArea, Paths: []string{"lib/log.sh"}, From: from, Reason: "forged past set", Expires: f.expiresIn(30)}, "carol")
	head := f.commit("carol <carol@example.com>", "", "a precedent set never signed")
	if why := f.live(head, precAreaID); !strings.Contains(why, "bob is a spec owner of "+from[:12]) {
		t.Errorf("a spec owner's accept stands in at use: %q", why)
	}
}

// TestPrecedentMatch (CLI-INV-160): narrow patterns, the changed-line prefix rule on + and - lines
// after the marker, and the questions that never match.
func TestPrecedentMatch(t *testing.T) {
	area := precedent{Kind: precedentArea, Paths: []string{"lib/log.sh", "internal/log/*.go"}}
	un := precedent{Kind: precedentUntested, Paths: []string{"lib/log.sh"}, Prefixes: []string{precPrefix, "// "}}
	for _, c := range []struct {
		name string
		p    precedent
		q    precQuestion
		want bool
	}{
		{"an exact path", area, precQuestion{Kind: precedentArea, Path: "lib/log.sh"}, true},
		{"a last-segment *", area, precQuestion{Kind: precedentArea, Path: "internal/log/x.go"}, true},
		{"a different directory", area, precQuestion{Kind: precedentArea, Path: "internal/log/sub/x.go"}, false},
		{"a different directory, exact", area, precQuestion{Kind: precedentArea, Path: "src/log.sh"}, false},
		{"another kind", area, precQuestion{Kind: precedentUntested, Path: "lib/log.sh", Result: testsNotCaught, Changed: []string{`+echo "debug: x"`}}, false},
		{"every line a prefix line", un, precQuestion{Kind: precedentUntested, Path: "lib/log.sh", Result: testsNotCaught, Changed: []string{`+echo "debug: x"`, `+  // why`}}, true},
		{"one line outside the prefixes", un, precQuestion{Kind: precedentUntested, Path: "lib/log.sh", Result: testsNotCaught, Changed: []string{`+echo "debug: x"`, `+rm -rf /tmp/x`}}, false},
		{"a removed prefix line", un, precQuestion{Kind: precedentUntested, Path: "lib/log.sh", Result: testsNotCaught, Changed: []string{`-echo "debug: old"`}}, true},
		{"a removal-only part of a non-prefix line", un, precQuestion{Kind: precedentUntested, Path: "lib/log.sh", Result: testsNotCaught, Changed: []string{`-if [ -z "$x" ]; then exit 1; fi`}}, false},
		{"no changed lines", un, precQuestion{Kind: precedentUntested, Path: "lib/log.sh", Result: testsNotCaught}, false},
		{"not run", un, precQuestion{Kind: precedentUntested, Path: "lib/log.sh", Result: testsNotRun, Changed: []string{`+echo "debug: x"`}}, false},
		{"undo failed", un, precQuestion{Kind: precedentUntested, Path: "lib/log.sh", Result: testsUndoFailed, Changed: []string{`+echo "debug: x"`}}, false},
		{"a forced (Reconsidered) hunk", area, precQuestion{Kind: precedentArea, Path: "lib/log.sh", Forced: true}, false},
		{"a forced untested part", un, precQuestion{Kind: precedentUntested, Path: "lib/log.sh", Result: testsNotCaught, Changed: []string{`+echo "debug: x"`}, Forced: true}, false},
	} {
		if got := precedentMatches(c.p, c.q); got != c.want {
			t.Errorf("%s: matched %v, want %v", c.name, got, c.want)
		}
	}
	// "- " is never matched by the marker itself: the prefix is tested on the text after it.
	dash := precedent{Kind: precedentUntested, Paths: []string{"lib/log.sh"}, Prefixes: []string{"- x"}}
	if precedentMatches(dash, precQuestion{Kind: precedentUntested, Path: "lib/log.sh", Result: testsNotCaught, Changed: []string{"- xyz"}}) {
		t.Error(`a removed line matched "- x" through its own marker`)
	}
	if !precedentMatches(dash, precQuestion{Kind: precedentUntested, Path: "lib/log.sh", Result: testsNotCaught, Changed: []string{"+- xyz"}}) {
		t.Error(`an added "- xyz" line did not match "- x" (neutral control)`)
	}
	// Changed lines come from a -U0 hunk: + and - lines, never the header or "\ No newline".
	got := changedLines([]byte("@@ -1 +1,2 @@\n-echo \"debug: a\"\n+echo \"debug: b\"\n+fi\n\\ No newline at end of file\n"))
	if strings.Join(got, "|") != `-echo "debug: a"|+echo "debug: b"|+fi` {
		t.Errorf("changed lines: %q", got)
	}
	if linesMatchPrefixes(got, un.Prefixes) {
		t.Error("a hunk with a non-prefix line matched")
	}
	// Patterns: allowed and refused shapes (§2.1).
	for _, ok := range []string{"go.sum", "config/loader.go", "internal/log/*.go"} {
		if err := checkPrecedentPattern(ok); err != nil {
			t.Errorf("%s refused: %v", ok, err)
		}
	}
	for _, bad := range []string{"*.go", "**", "*", "a/*/b.go", "../x", "/etc/x", "", "a/b*c*.go"} {
		if checkPrecedentPattern(bad) == nil {
			t.Errorf("%q allowed", bad)
		}
	}
}

// TestPrecedentLive (CLI-INV-160): expired, revoked, from not an ancestor, a promise not PROVEN, a
// NOT_SATISFIED verdict later followed by a spec edit, and a revert each make it not live; "PROVEN,
// code changed since" is still live.
func TestPrecedentLive(t *testing.T) {
	p := newPrecFix(t, 0, true)
	f := p.flowFix
	if why := f.live(f.m0, precAreaID); why != "" {
		t.Fatalf("calibration: not live at m0: %s", why)
	}
	if why := f.live(f.x, precUntested); why != "" {
		t.Fatalf("calibration: not live at x: %s", why)
	}
	t.Run("PROVEN, code changed since", func(t *testing.T) {
		c := p.own(t)
		uiGit(t, c.root, "checkout", "-q", "main")
		appendFile(t, c.root, "src/a.sh", "# a comment\n")
		head := c.commit(lanePersonA, "", "a person edits the proven code")
		if why := c.live(head, precAreaID); why != "" {
			t.Errorf("code changed since: not live: %s", why)
		}
		_, shown := newPrecEnv(c.root, c.ledger).promiseAt(context.Background(), head, p.from)
		if shown != promiseCodeChanged {
			t.Errorf("shown %q, want %q", shown, promiseCodeChanged)
		}
	})
	t.Run("expired", func(t *testing.T) {
		c := p.own(t)
		head := c.datedCommit(31, "a month later")
		if why := c.live(head, precAreaID); !strings.Contains(why, "expired") {
			t.Errorf("expired: %q", why)
		}
	})
	t.Run("a hand-signed over-broad record", func(t *testing.T) {
		// code round M3: set refuses this; liveAt runs set's checks again at every point.
		c := p.own(t)
		uiGit(t, c.root, "checkout", "-q", "main")
		writePrecedentRecord(t, c.flowFix, precedent{ID: "broad", Kind: precedentArea, Paths: []string{"src/*.go"}, From: p.from, Reason: "anything in src", Expires: c.expiresIn(30)}, "bob")
		writePrecedentRecord(t, c.flowFix, precedent{ID: "broad-prefix", Kind: precedentUntested, Paths: []string{"lib/log.sh"}, Prefixes: []string{"echo"}, From: p.from, Reason: "any echo", Expires: c.expiresIn(30)}, "bob")
		writePrecedentRecord(t, c.flowFix, precedent{ID: "narrow", Kind: precedentUntested, Paths: []string{"lib/log.sh"}, Prefixes: []string{`echo "info:`}, From: p.from, Reason: "a prefix no decided line has", Expires: c.expiresIn(30)}, "bob")
		head := c.commit(lanePersonB, "", "precedents set never signed")
		if why := c.live(head, "broad"); !strings.Contains(why, `"src/*.go" matches no path a person accepted`) {
			t.Errorf("a pattern reaching no decided path is live: %q", why)
		}
		if why := c.live(head, "narrow"); !strings.Contains(why, "starts with none of the prefixes") {
			t.Errorf("a prefix no decided line starts with is live: %q", why)
		}
		if why := c.live(head, "broad-prefix"); why != "" {
			t.Errorf("calibration (neutral): a hand-signed record set would sign is not live: %s", why)
		}
	})
	t.Run("expires more than 90 days after the commit that added it", func(t *testing.T) {
		c := p.own(t)
		uiGit(t, c.root, "checkout", "-q", "main")
		writePrecedentRecord(t, c.flowFix, precedent{ID: "long", Kind: precedentArea, Paths: []string{"lib/log.sh"}, From: p.from, Reason: "too long", Expires: c.expiresIn(95)}, "bob")
		head := c.commit(lanePersonB, "", "a precedent past the cap")
		if why := c.live(head, "long"); !strings.Contains(why, "more than 90 days from the commit that added it") {
			t.Errorf("past the cap: %q", why)
		}
		writePrecedentRecord(t, c.flowFix, precedent{ID: "long", Kind: precedentArea, Paths: []string{"lib/log.sh"}, From: p.from, Reason: "within", Expires: c.expiresIn(90)}, "bob")
		head = c.commit(lanePersonB, "", "within the cap")
		if why := c.live(head, "long"); why != "" {
			t.Errorf("calibration (neutral): 90 days is not live: %s", why)
		}
	})
	t.Run("revoked", func(t *testing.T) {
		c := p.own(t)
		t.Setenv("PROOFBOUND_KEY", c.keyFile["carol"])
		if err := precedentRevoke(context.Background(), c.root, precAreaID, "wrong", io.Discard); err != nil {
			t.Fatal(err)
		}
		head := c.commit("carol <carol@example.com>", "", "revoke")
		if why := c.live(head, precAreaID); !strings.Contains(why, "revoked") {
			t.Errorf("revoked: %q", why)
		}
		if why := c.live(head, precUntested); why != "" {
			t.Errorf("revoking one precedent killed another: %s", why)
		}
	})
	t.Run("from not an ancestor", func(t *testing.T) {
		c := p.own(t)
		uiGit(t, c.root, "checkout", "-q", "-b", "side", p.from+"^")
		uiGit(t, c.root, "checkout", "main", "--", ".proofbound/precedents")
		head := c.commit(lanePersonA, "", "the precedents without their decision")
		if why := c.live(head, precAreaID); !strings.Contains(why, "is not in this history") {
			t.Errorf("not an ancestor: %q", why)
		}
	})
	t.Run("a promise INCONCLUSIVE", func(t *testing.T) {
		c := p.own(t)
		uiGit(t, c.root, "checkout", "-q", "main")
		more := c.logCommit("carol <carol@example.com>", precPrefix+" more\"", "002-log")
		c.reviewWith(more, "bob", "INCONCLUSIVE", acceptAll("logging"))
		if why := c.live("HEAD", precAreaID); !strings.Contains(why, "its promise no longer holds") || strings.Contains(why, "NOT_SATISFIED") {
			t.Errorf("inconclusive: %q", why)
		}
	})
	t.Run("a promise NOT REVIEWED", func(t *testing.T) {
		c := p.own(t)
		uiGit(t, c.root, "checkout", "-q", "main")
		uiWrite(t, c.root, "specs/002-log/spec.md", "# Feature: Log\n\n- **FR-001**: The script MUST print log-ok, once.\n")
		c.commit(lanePersonA, "", "the promise is reworded; nobody reviewed the new words")
		appendFile(t, c.root, "src/a.sh", "echo log-done\n")
		c.commit(lanePersonA, "", "claims it\n\nIntent: sdd:002-log")
		if why := c.live("HEAD", precAreaID); !strings.Contains(why, "its promise no longer holds") {
			t.Errorf("not reviewed: %q", why)
		}
	})
	t.Run("NOT_SATISFIED, then a spec edit", func(t *testing.T) {
		c := p.own(t)
		uiGit(t, c.root, "checkout", "-q", "main")
		more := c.logCommit("carol <carol@example.com>", precPrefix+" more\"", "002-log")
		c.reviewWith(more, "bob", "NOT_SATISFIED", acceptAll("logging"))
		uiWrite(t, c.root, "specs/002-log/spec.md", "# Feature: Log\n\n- **FR-001**: The script MUST print log-ok once.\n")
		c.commit(lanePersonA, "", "the spec is edited after the NOT_SATISFIED")
		if why := c.live("HEAD", precAreaID); !strings.Contains(why, "NOT_SATISFIED") {
			t.Errorf("NOT_SATISFIED ever: %q", why)
		}
	})
	t.Run("a revert", func(t *testing.T) {
		c := p.own(t)
		uiGit(t, c.root, "checkout", "-q", "main")
		uiGit(t, c.root, "-c", "user.name=alice", "-c", "user.email=alice@example.com", "-c", "commit.gpgsign=false", "revert", "--no-edit", p.from)
		if why := c.live("HEAD", precAreaID); !strings.Contains(why, "reverts") {
			t.Errorf("revert: %q", why)
		}
	})
}

// TestPrecedentDisputed (CLI-INV-160, 166): a person's reject of a matching hunk, or a disagreeing
// override, disputes; a new digest clears only an override's dispute; a reject is permanent; deleting
// a revocation revives nothing.
func TestPrecedentDisputed(t *testing.T) {
	p := newPrecFix(t, 0, true)
	f := p.flowFix
	t.Run("a person's reject of a matching hunk", func(t *testing.T) {
		c := p.own(t)
		uiGit(t, c.root, "checkout", "-q", "main")
		rj := c.logCommit("carol <carol@example.com>", precPrefix+" carol\"", "001-export")
		c.reviewWith(rj, "bob", "SATISFIED", rejectArea)
		if why := c.live("HEAD", precAreaID); !strings.Contains(why, "it is disputed: bob rejected lib/log.sh") {
			t.Errorf("reject: %q", why)
		}
		// Permanent: re-signing is refused, and a forged new digest stays disputed.
		out, err := c.set("bob", func() precedentSetArgs { a := areaArgs(p.from, c.expiresIn(30)); a.reason = "again"; return a }())
		wantRefused(t, out, err, "permanent", "re-sign after a reject")
		old := c.read(precedentPath(precAreaID))
		uiWrite(t, c.root, precedentPath(precAreaID), string(resign(t, old, "bob", c.keys["bob"], func(m map[string]any) { m["reason"] = "forged anew" })))
		c.commit(lanePersonB, "", "a new digest")
		if why := c.live("HEAD", precAreaID); !strings.Contains(why, "disputed") {
			t.Errorf("a new digest cleared a reject's dispute: %q", why)
		}
	})
	t.Run("an override that disagrees; a new digest clears it", func(t *testing.T) {
		c := p.own(t)
		c.sealed(c.x)
		before := c.at("HEAD", precAreaID)
		c.reviewWith(c.x, "carol", "NOT_SATISFIED", acceptAll("logging"))
		if why := c.live("HEAD", precAreaID); !strings.Contains(why, "disagreed") {
			t.Errorf("override: %q", why)
		}
		if why := c.live("HEAD", precUntested); !strings.Contains(why, "disagreed") {
			t.Errorf("override, untested: %q", why)
		}
		uiGit(t, c.root, "checkout", "-q", "main")
		uiGit(t, c.root, "-c", "user.name=alice", "-c", "user.email=alice@example.com", "-c", "commit.gpgsign=false", "merge", "-q", "--no-ff", "--no-edit", "feature")
		a := areaArgs(p.from, c.expiresIn(30))
		a.reason = "narrower: debug lines only"
		if out, err := c.set("bob", a); err != nil {
			t.Fatalf("re-sign: %v\n%s", err, out)
		}
		head := c.commit(lanePersonB, "", "a new digest")
		after := c.at(head, precAreaID)
		if after.Digest == before.Digest {
			t.Fatal("calibration: the digest did not change")
		}
		if why := c.live(head, precAreaID); why != "" {
			t.Errorf("the new digest is still disputed: %s", why)
		}
		if d := precedentDispute(context.Background(), c.root, head, before); !strings.Contains(d, "disagreed") {
			t.Errorf("the old digest is no longer disputed: %q", d)
		}
	})
	t.Run("deleting a revocation revives nothing", func(t *testing.T) {
		c := p.own(t)
		t.Setenv("PROOFBOUND_KEY", c.keyFile["bob"])
		if err := precedentRevoke(context.Background(), c.root, precAreaID, "wrong", io.Discard); err != nil {
			t.Fatal(err)
		}
		c.commit(lanePersonB, "", "revoke")
		uiGit(t, c.root, "rm", "-q", revocationPath(precAreaID, c.at("HEAD", precAreaID).Digest))
		head := c.commit(lanePersonB, "", "the revocation deleted")
		if why := c.live(head, precAreaID); !strings.Contains(why, "revoked") {
			t.Errorf("deleted revocation: %q", why)
		}
	})
	_ = f
}

// TestFastLaneAreaStandIn (CLI-INV-163) is in precedent_flow_test.go with the fixture.

// TestFastLaneUntestedStandIn (CLI-INV-163): a matching not-caught part is eligible; not when every
// part is precedent-covered, when the whole-change undo is not caught, or over 20 covered lines.
func TestFastLaneUntestedStandIn(t *testing.T) {
	p := newPrecFix(t, 0, true)
	f := p.flowFix
	e := f.eligible(f.x)
	wantEligible(t, e, "a matching not-caught part")
	found := false
	for _, u := range e.Precedents {
		found = found || u.ID == precUntested && u.Kind == precedentUntested && u.Path == "lib/log.sh"
	}
	if !found {
		t.Errorf("the untested precedent is not used: %+v", e.Precedents)
	}
	t.Run("every part covered", func(t *testing.T) {
		c := p.own(t)
		uiGit(t, c.root, "reset", "-q", "--hard", "HEAD~1")
		appendFile(t, c.root, "lib/log.sh", precPrefix+" only\"\n")
		y := c.commit(laneClaude, "ag-claude", "only logging\n\nIntent: sdd:001-export")
		e := c.eligible(y)
		if e.Reason == "" {
			t.Error("every part covered: eligible")
		}
		// The rule itself, with the whole-change undo said to be caught (P9 refuses first otherwise).
		ctx := context.Background()
		u := c.unit(y)
		env := c.env()
		tests, err := draftTestsUnit(ctx, c.root, u.Unit, io.Discard)
		if err != nil {
			t.Fatal(err)
		}
		tests.Whole = testsCaught
		env.tests = tests
		wantIneligible(t, fastLaneEligible(ctx, env, u, flPoints{P: u.P, B: c.m0, S: y}, y), "covered by a precedent", "every part covered, whole caught")
	})
	t.Run("the whole-change undo not caught", func(t *testing.T) {
		ctx := context.Background()
		f.sync()
		u := f.unit(f.x)
		env := f.env()
		tests, err := draftTestsUnit(ctx, f.root, u.Unit, io.Discard)
		if err != nil {
			t.Fatal(err)
		}
		tests.Whole = testsNotCaught
		env.tests = tests
		e := fastLaneEligible(ctx, env, u, flPoints{P: u.P, B: f.m0, S: f.x}, f.x)
		if e.Reason == "" {
			t.Error("eligible with the whole-change undo not caught")
		}
	})
	t.Run("over 20 covered lines", func(t *testing.T) {
		c := p.own(t)
		uiGit(t, c.root, "reset", "-q", "--hard", "HEAD~1")
		var many strings.Builder
		for i := 0; i < 21; i++ {
			fmt.Fprintf(&many, "%s %d\"", precPrefix, i)
			if i < 20 {
				many.WriteString("\n")
			}
		}
		pc := &precFix{flowFix: c.flowFix, from: p.from}
		y := pc.logChange(many.String())
		wantIneligible(t, c.eligible(y), "over the 20", "21 covered lines")
	})
	t.Run("a non-prefix line", func(t *testing.T) {
		c := p.own(t)
		uiGit(t, c.root, "reset", "-q", "--hard", "HEAD~1")
		pc := &precFix{flowFix: c.flowFix, from: p.from}
		y := pc.logChange(precPrefix + " x\"\nrm -f /tmp/proofbound-x")
		wantIneligible(t, c.eligible(y), "lib/log.sh", "a non-prefix line")
	})
}

// TestPrecedentLaw9 (CLI-INV-163): a precedent signed by a unit's role, whose from is in the unit, or
// whose from's makers made the unit, does not stand in.
func TestPrecedentLaw9(t *testing.T) {
	p := newPrecFix(t, 0, true)
	f := p.flowFix
	ctx := context.Background()
	sigs := historySignatures(ctx, f.root, f.x)
	none := func(string) []string { return nil }
	pr := f.at(f.x, precAreaID)
	if why := precedentLaw9(ctx, f.root, sigs, []string{f.x}, none, pr); why != "" {
		t.Fatalf("calibration: the agent's unit is refused: %s", why)
	}
	// Signed by one of the unit's roles: bob co-wrote the agent's change.
	uiGit(t, f.root, "checkout", "-q", "-b", "law9", f.m0)
	appendFile(t, f.root, "lib/log.sh", precPrefix+" pair\"\n")
	appendFile(t, f.root, "src/a.sh", "echo 77\n") // a caught part, so the tests reach the precedent
	uiWrite(t, f.root, "tests/c77.sh", "sh src/a.sh | grep -qx 77\n")
	coBob := f.commit(laneClaude, "ag-claude", "with bob\n\nIntent: sdd:001-export\nCo-authored-by: bob <bob@example.com>")
	sigs = historySignatures(ctx, f.root, coBob)
	if why := precedentLaw9(ctx, f.root, sigs, []string{coBob}, none, pr); !strings.Contains(why, "its signer bob is") {
		t.Errorf("signer holds a role: %q", why)
	}
	// from is in the unit.
	if why := precedentLaw9(ctx, f.root, sigs, []string{p.from}, none, pr); !strings.Contains(why, "is part of this unit") {
		t.Errorf("from in the unit: %q", why)
	}
	// from's maker (alice) made the unit too.
	appendFile(t, f.root, "lib/log.sh", precPrefix+" alice\"\n")
	byAlice := f.commit(laneClaude, "ag-claude", "with alice\n\nIntent: sdd:001-export\n\nCo-authored-by: alice <alice@example.com>")
	sigs = historySignatures(ctx, f.root, byAlice)
	if why := precedentLaw9(ctx, f.root, sigs, []string{byAlice}, none, pr); !strings.Contains(why, "who also made") {
		t.Errorf("from's roles overlap: %q", why)
	}
	// Through eligibility: the co-written change is refused, and for Law 9 (code round L6).
	e := f.eligible(coBob)
	if !strings.Contains(e.Reason, "does not stand in: its signer bob is") || !strings.Contains(e.Reason, "(Law 9)") || usedIDs(e) != "" {
		t.Errorf("a precedent stood in for its own signer's work, or was refused for another reason: %q %+v", e.Reason, e.Precedents)
	}
}

// TestPrecedentLiveAtBase (CLI-INV-163, r2 H3): a precedent revoked on main after the pull request
// branched makes the unit ineligible, and check refuses a unit sealed with it.
func TestPrecedentLiveAtBase(t *testing.T) {
	p := newPrecFix(t, 0, true)
	f := p.flowFix
	ctx := context.Background()
	uiGit(t, f.root, "checkout", "-q", "main")
	t.Setenv("PROOFBOUND_KEY", f.keyFile["bob"])
	if err := precedentRevoke(ctx, f.root, precAreaID, "too broad after all", io.Discard); err != nil {
		t.Fatal(err)
	}
	m1 := f.commit(lanePersonB, "", "bob revokes on main")
	uiGit(t, f.root, "checkout", "-q", "feature")
	f.sync()
	u := f.unit(f.x)
	env := f.env()
	tests, err := draftTestsUnit(ctx, f.root, u.Unit, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	env.tests = tests
	atM0 := fastLaneEligible(ctx, env, u, flPoints{P: u.P, B: f.m0, S: f.x}, f.x)
	if atM0.Reason != "" {
		t.Fatalf("calibration: not eligible against m0: %s", atM0.Reason)
	}
	e := fastLaneEligible(ctx, env, u, flPoints{P: u.P, B: m1, S: f.x}, f.x)
	if e.Reason == "" || !strings.Contains(e.Reason, "at B ("+m1[:12]+")") || !strings.Contains(e.Reason, "revoked") {
		t.Errorf("revoked at B: %q", e.Reason)
	}
	// A seal that claims B = m1 (forged past the seal step's own check) does not count.
	u.Agents = unitAgents(ctx, f.root, atM0.Lanes, u)
	v := flVerifier{Key: "fl-gpt", ModelFamily: "openai", Command: []string{"verifier-stub"}}
	ans := flAnswers{Sweep: flSweep{Tests: tests}, Verifier: "fl-gpt", Model: "gpt-5", Answer: agentReply{Summary: "kept", Overall: "ready", Answers: []agentItem{}}}
	wf := strings.TrimSpace(uiGit(t, f.root, "rev-parse", m1+":"+atM0.Policy.Workflow))
	for i := range atM0.Precedents {
		atM0.Precedents[i].Use = i + 1
	}
	files, order, err := fastLaneFiles(ctx, f.root, u, atM0, ans, v, f.keys["fl-gpt"], m1, wf, fastLaneArgs{})
	if err != nil {
		t.Fatal(err)
	}
	if err := writeAllNew(f.root, files, order); err != nil {
		t.Fatal(err)
	}
	f.commit("fast-lane <fast-lane@example.com>", "", "fast lane "+f.x[:12])
	out, err := f.check()
	wantNotWarranted(t, out, err, "revoked", "sealed against a base where it was revoked")
}

// TestPrecedentPinning (CLI-INV-163, r1 M6): touching .proofbound/precedents/ in the unit or B..S is
// ineligible; an unrelated precedent set on main between P and B is not; a used precedent whose
// digest differs between P, B and S is.
func TestPrecedentPinning(t *testing.T) {
	p := newPrecFix(t, 0, true)
	f := p.flowFix
	ctx := context.Background()
	elig := func(c *flowFix, x, b, s string) flEligibility {
		c.sync()
		u := c.unit(x)
		env := c.env()
		tests, err := draftTestsUnit(ctx, c.root, u.Unit, io.Discard)
		if err != nil {
			t.Fatal(err)
		}
		env.tests = tests
		return fastLaneEligible(ctx, env, u, flPoints{P: u.P, B: b, S: s}, s)
	}
	t.Run("the unit touches the precedents", func(t *testing.T) {
		c := p.own(t)
		uiGit(t, c.root, "reset", "-q", "--hard", "HEAD~1")
		uiWrite(t, c.root, precedentsDir+"mine.json", "{}\n")
		pc := &precFix{flowFix: c.flowFix, from: p.from}
		y := pc.logChange(precPrefix + " y\"")
		wantIneligible(t, elig(c.flowFix, y, c.m0, y), ".proofbound/precedents", "unit touches")
	})
	t.Run("B..S touches the precedents", func(t *testing.T) {
		c := p.own(t)
		a := areaArgs(p.from, c.expiresIn(30))
		a.id = "area-log-two"
		if out, err := c.set("bob", a); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		s := c.commit(lanePersonB, "", "a precedent on the branch after x")
		wantIneligible(t, elig(c.flowFix, c.x, c.m0, s), ".proofbound/precedents", "B..S touches")
	})
	t.Run("an unrelated precedent on main between P and B", func(t *testing.T) {
		c := p.own(t)
		uiGit(t, c.root, "checkout", "-q", "main")
		a := areaArgs(p.from, c.expiresIn(30))
		a.id = "area-log-zz"
		if out, err := c.set("bob", a); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		m1 := c.commit(lanePersonB, "", "another precedent on main")
		uiGit(t, c.root, "checkout", "-q", "feature")
		// The pull request is not updated: B is main's head, S the branch.
		e := elig(c.flowFix, c.x, m1, c.x)
		wantEligible(t, e, "unrelated precedent")
		if strings.Contains(usedIDs(e), "area-log-zz") {
			t.Errorf("the unrelated precedent was used: %s", usedIDs(e))
		}
	})
	t.Run("a used precedent's digest differs", func(t *testing.T) {
		c := p.own(t)
		uiGit(t, c.root, "checkout", "-q", "main")
		a := areaArgs(p.from, c.expiresIn(30))
		a.reason = "re-signed on main"
		if out, err := c.set("bob", a); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		m1 := c.commit(lanePersonB, "", "area-log re-signed on main")
		uiGit(t, c.root, "checkout", "-q", "feature")
		e := elig(c.flowFix, c.x, m1, c.x)
		wantIneligible(t, e, "another version of it", "digest differs at B")
	})
	_ = f
}

// TestSealWritesPrecedentDecisions (CLI-INV-164): the records carry `precedent <id>@<digest12>` accepts,
// C10 and C11 accept them, and an fl- accept naming no live precedent is a finding.
func TestSealWritesPrecedentDecisions(t *testing.T) {
	p := newPrecFix(t, 0, true)
	f := p.flowFix
	ctx := context.Background()
	f.sealed(f.x)
	area := f.at("HEAD", precAreaID)
	un := f.at("HEAD", precUntested)
	for _, c := range []struct{ rel, want string }{
		{areaRecordPath(f.x), precedentReason(precAreaID, area.Digest)},
		{testsRecordPath(f.x), precedentReason(precUntested, un.Digest)},
	} {
		if raw := string(f.read(c.rel)); !strings.Contains(raw, c.want) {
			t.Errorf("%s lacks %q:\n%s", c.rel, c.want, raw)
		}
	}
	fields, _, err := flRecordAt(ctx, f.root, "HEAD", f.x)
	if err != nil {
		t.Fatal(err)
	}
	uses := flRecordPrecedents(fields)
	if len(uses) != 2 || uses[0].ID != precAreaID || uses[0].Use != 1 || uses[1].ID != precUntested || uses[1].Digest != un.Digest {
		t.Errorf("the FL record's precedents: %+v", uses)
	}
	f.sync()
	rep, err := computeAudit(ctx, f.root, f.ledger, f.m0)
	if err != nil {
		t.Fatal(err)
	}
	for _, ex := range rep.Exceptions {
		if ex.Commit == f.x && ex.Control != fastLaneControlID { // C13: use 1 is a spot check
			t.Errorf("an exception on the precedent-admitted unit: %+v", ex)
		}
	}
	if tr := rep.track[f.x]; tr == nil || tr.AreaAccepted != 1 || tr.TestsAccepted != 1 {
		t.Errorf("C10 and C11 did not accept the precedent accepts: %+v", tr)
	}
	// A seal's accept is never a decision to set a precedent from (r2 M3).
	uiGit(t, f.root, "checkout", "-q", "feature")
	out, err := f.set("bob", areaArgs(f.x, f.expiresIn(30)))
	wantRefused(t, out, err, "holds no person's accept", "an fl- accept as --from")

	t.Run("an fl- accept with no named precedent", func(t *testing.T) {
		c := p.own(t)
		c.amendS(func() {
			rel := fastLaneRecordPath(c.x)
			uiWrite(t, c.root, rel, string(resign(t, c.read(rel), "fl-gpt", c.keys["fl-gpt"], func(m map[string]any) { delete(m, "precedents") })))
		})
		c.sync()
		rep, err := computeAudit(ctx, c.root, c.ledger, c.m0)
		if err != nil {
			t.Fatal(err)
		}
		for _, ctl := range []string{"C10", "C11"} {
			hit := false
			for _, ex := range rep.Exceptions {
				hit = hit || ex.Commit == c.x && ex.Control == ctl && strings.Contains(ex.Text, flAcceptFinding)
			}
			if !hit {
				t.Errorf("%s: no finding for an fl- accept without a precedent: %+v", ctl, rep.Exceptions)
			}
		}
		out, err := c.check()
		wantNotWarranted(t, out, err, "precedent", "check")
	})
}

// TestCheckPrecedentNamed (CLI-INV-165): check counts a precedent-admitted unit; stops when a named
// precedent was not live at S or did not match; reads by digest from S's tree; a revocation after S
// flags and does not void.
func TestCheckPrecedentNamed(t *testing.T) {
	p := newPrecFix(t, 0, true)
	f := p.flowFix
	f.sealed(f.x)
	out, err := f.check()
	wantWarranted(t, out, err, "precedent-admitted")
	forgeUses := func(c *precFix, mutate func(us []map[string]any)) {
		c.amendS(func() {
			rel := fastLaneRecordPath(c.x)
			uiWrite(t, c.root, rel, string(resign(t, c.read(rel), "fl-gpt", c.keys["fl-gpt"], func(m map[string]any) {
				var us []map[string]any
				_ = json.Unmarshal([]byte(m["precedents"].(string)), &us)
				mutate(us)
				raw, _ := json.Marshal(us)
				m["precedents"] = string(raw)
			})))
		})
	}
	t.Run("a named digest that is not S's", func(t *testing.T) {
		c := p.own(t)
		forgeUses(c, func(us []map[string]any) { us[0]["digest"] = strings.Repeat("ab", 32) })
		out, err := c.check()
		wantNotWarranted(t, out, err, "precedent", "wrong digest")
	})
	t.Run("a named use that did not match", func(t *testing.T) {
		c := p.own(t)
		forgeUses(c, func(us []map[string]any) { us[0]["lines"] = "line 99" })
		out, err := c.check()
		wantNotWarranted(t, out, err, "precedent", "no match")
	})
	t.Run("FL, AREA and TESTS consistently naming a precedent for a hunk it does not match", func(t *testing.T) {
		// code round M4(a): every record agrees and every fl- accept's reason names a live precedent,
		// so flDecisionProblem finds nothing; only the recomputed uses show lib/other.sh is outside
		// area-log's patterns. (TESTS feeds eligibility, so its use is kept: forging it fails earlier.)
		c := p.own(t)
		c.amendS(func() {
			areaRel := areaRecordPath(c.x)
			area := resign(t, c.read(areaRel), "fl-gpt", c.keys["fl-gpt"], func(m map[string]any) {
				m["hunks"] = strings.ReplaceAll(m["hunks"].(string), `"path":"lib/log.sh"`, `"path":"lib/other.sh"`)
			})
			if !strings.Contains(string(area), "lib/other.sh") {
				t.Fatal("calibration: the AREA record names no lib/log.sh hunk to move")
			}
			uiWrite(t, c.root, areaRel, string(area))
			rel := fastLaneRecordPath(c.x)
			uiWrite(t, c.root, rel, string(resign(t, c.read(rel), "fl-gpt", c.keys["fl-gpt"], func(m map[string]any) {
				var us []map[string]any
				_ = json.Unmarshal([]byte(m["precedents"].(string)), &us)
				for _, u := range us {
					if u["kind"] == precedentArea {
						u["path"] = "lib/other.sh"
					}
				}
				raw, _ := json.Marshal(us)
				m["precedents"] = string(raw)
				records := map[string]string{}
				_ = json.Unmarshal([]byte(m["records"].(string)), &records)
				records[areaRel] = sha256Hex(area)
				raw, _ = canonicalJSON(records)
				m["records"] = string(raw)
			})))
		})
		out, err := c.check()
		wantNotWarranted(t, out, err, "names precedent "+precAreaID+" for lib/other.sh", "three-record forgery")
		if !strings.Contains(out, "which is not what stood in at its seal") {
			t.Errorf("three-record forgery: not judgePrecedents' finding:\n%s", out)
		}
	})
	t.Run("a forged use index", func(t *testing.T) {
		// code round M4(b): use 3 would skip the spot checks of uses 1 and 2.
		c := p.own(t)
		forgeUses(c, func(us []map[string]any) {
			for _, u := range us {
				u["use"] = 3
			}
		})
		out, err := c.check()
		wantNotWarranted(t, out, err, "at use 3, but its use index at the seal is 1", "forged use index")
	})
	t.Run("deleting the precedent file later", func(t *testing.T) {
		c := p.own(t)
		uiGit(t, c.root, "checkout", "-q", "main")
		uiGit(t, c.root, "rm", "-q", precedentPath(precAreaID))
		later := c.commit(lanePersonB, "", "the precedent file deleted on main")
		uiGit(t, c.root, "checkout", "-q", "feature")
		uiGit(t, c.root, "-c", "user.name=alice", "-c", "user.email=alice@example.com", "-c", "commit.gpgsign=false", "merge", "-q", "--no-ff", "--no-edit", "main")
		c.m0 = later
		out, err := c.check()
		wantWarranted(t, out, err, "read by digest from S")
	})
	t.Run("a spec edit after S adding an unreviewed obligation does not void", func(t *testing.T) {
		// r1 code round M1: the record's latest revision of 002-log is the edit (sync meets it last),
		// but S's tree holds the reviewed one, and the promise is judged at S by S's revisions.
		c := p.own(t)
		s := strings.TrimSpace(uiGit(t, c.root, "rev-parse", "HEAD"))
		uiGit(t, c.root, "checkout", "-q", "main")
		uiWrite(t, c.root, "specs/002-log/spec.md", precLogSpec+"- **FR-002**: The script MUST print log-end.\n")
		later := c.commit(lanePersonA, "", "a new obligation nobody has reviewed")
		uiGit(t, c.root, "checkout", "-q", "feature")
		uiGit(t, c.root, "-c", "user.name=alice", "-c", "user.email=alice@example.com", "-c", "commit.gpgsign=false", "merge", "-q", "--no-ff", "--no-edit", "main")
		c.m0 = later
		out, err := c.check()
		wantWarranted(t, out, err, "spec edit after S")
		if why := c.live(s, precAreaID); why != "" {
			t.Errorf("not live at S after a later spec edit: %s", why)
		}
		if why := c.live(later, precAreaID); !strings.Contains(why, "its promise no longer holds") {
			t.Errorf("at the edit itself the new obligation is not reviewed, yet: %q", why)
		}
	})
	t.Run("a revocation after S flags and does not void", func(t *testing.T) {
		c := p.own(t)
		uiGit(t, c.root, "checkout", "-q", "main")
		t.Setenv("PROOFBOUND_KEY", c.keyFile["bob"])
		if err := precedentRevoke(context.Background(), c.root, precAreaID, "too broad", io.Discard); err != nil {
			t.Fatal(err)
		}
		later := c.commit(lanePersonB, "", "revoked after S")
		uiGit(t, c.root, "checkout", "-q", "feature")
		uiGit(t, c.root, "-c", "user.name=alice", "-c", "user.email=alice@example.com", "-c", "commit.gpgsign=false", "merge", "-q", "--no-ff", "--no-edit", "main")
		c.m0 = later
		out, err := c.check()
		wantWarranted(t, out, err, "revoked after S")
		c.sync()
		rep, err := computeAudit(context.Background(), c.root, c.ledger, later)
		if err != nil {
			t.Fatal(err)
		}
		flagged := false
		for _, ctl := range rep.Controls {
			for _, e := range ctl.Evidence {
				flagged = flagged || ctl.ID == fastLaneControlID && e.Commit == c.x && strings.Contains(e.Text, "flagged, not voided") && strings.Contains(e.Text, "revoked")
			}
		}
		if !flagged {
			t.Errorf("the revocation after S is not flagged in C13: %+v", rep.Controls)
		}
	})
}

// TestPrecedentSpotChecks (CLI-INV-166, r1 M4, r2 M2): use indexes 1 and 2 are spot checks at
// sample_percent 0, parallel units count from their own S, forged FL records never raise the index,
// and the doubled threshold is capped.
func TestPrecedentSpotChecks(t *testing.T) {
	if precedentThreshold(10) != 2000 || precedentThreshold(60) != 10000 || precedentThreshold(0) != 0 {
		t.Errorf("thresholds: %d %d %d", precedentThreshold(10), precedentThreshold(60), precedentThreshold(0))
	}
	p := newPrecFix(t, 0, true)
	f := p.flowFix
	ctx := context.Background()
	useOf := func(c *flowFix, x string) int {
		fields, _, err := flRecordAt(ctx, c.root, "HEAD", x)
		if err != nil {
			t.Fatal(err)
		}
		us := flRecordPrecedents(fields)
		if len(us) == 0 {
			t.Fatalf("no precedent named for %s", x[:12])
		}
		return us[0].Use
	}
	selected := func(c *flowFix, x string) bool {
		c.sync()
		for _, s := range laneSeals(computeLanes(ctx, c.root, "HEAD", ledgerPromises(c.root, c.ledger))) {
			if s.Commit == x {
				return s.Selected
			}
		}
		t.Fatalf("no seal for %s", x[:12])
		return false
	}
	f.sealed(f.x)
	if useOf(f, f.x) != 1 || !selected(f, f.x) {
		t.Errorf("use 1: index %d, selected %v", useOf(f, f.x), selected(f, f.x))
	}
	// Two parallel units from m0 each count from their own S.
	c := p.own(t)
	uiGit(t, c.root, "checkout", "-q", "-b", "parallel", c.m0)
	pc := &precFix{flowFix: c.flowFix, from: p.from}
	y := pc.logChange(precPrefix + " parallel\"")
	c.sealed(y)
	if useOf(c.flowFix, y) != 1 {
		t.Errorf("a parallel unit's index is %d, want 1", useOf(c.flowFix, y))
	}
	// A forged FL record naming the digest does not raise the index. Each unit lands on main before
	// the next is written, as merged pull requests do.
	land := func(branch string) {
		uiGit(t, f.root, "checkout", "-q", "main")
		uiGit(t, f.root, "merge", "-q", "--ff-only", "feature")
		f.m0 = strings.TrimSpace(uiGit(t, f.root, "rev-parse", "HEAD"))
		uiGit(t, f.root, "checkout", "-q", "-B", "feature")
		_ = branch
	}
	pf := &precFix{flowFix: f, from: p.from}
	forged := map[string]any{"schema": fastLaneRecordSchema, "commit": strings.Repeat("e", 40), "precedents": fmt.Sprintf(`[{"id":%q,"digest":%q,"kind":"area","path":"lib/log.sh","lines":"line 9","use":1}]`, precAreaID, f.at("HEAD", precAreaID).Digest)}
	raw, _ := signRecord(forged, f.keys["fl-rogue"])
	uiWrite(t, f.root, fastLaneRecordPrefix+"eeeeeeeeeeee.json", string(raw))
	f.commit("rogue <rogue@example.com>", "", "a forged FL record")
	land("feature")
	z2 := pf.logChange(precPrefix + " after the forgery\"")
	f.sealed(z2)
	if got := useOf(f, z2); got != 2 || !selected(f, z2) {
		t.Errorf("after a forged record: index %d (want 2), selected %v", got, selected(f, z2))
	}
	// Two unchecked spot checks pause the lane (P9): a person checks the first, and agrees.
	f.reviewWith(f.x, "carol", "SATISFIED", acceptAll("checked: a debug line"))
	land("feature")
	z3 := pf.logChange(precPrefix + " third\"")
	f.sealed(z3)
	if got := useOf(f, z3); got != 3 || selected(f, z3) {
		t.Errorf("use 3 at sample_percent 0: index %d, selected %v", got, selected(f, z3))
	}
}

// TestReportPrecedents (CLI-INV-162): text and --json list standing precedents, remembered decisions
// and waivers; Now lists a disputed precedent and one within 7 days of expiry.
func TestReportPrecedents(t *testing.T) {
	p := newPrecFix(t, 0, true)
	f := p.flowFix
	ctx := context.Background()
	f.sealed(f.x)
	t.Setenv("PROOFBOUND_KEY", f.keyFile["bob"])
	if err := waiverSign(ctx, f.root, "vendor-x", []string{"vendor/"}, "vendored code", f.expiresIn(20), time.Now(), io.Discard); err != nil {
		t.Fatal(err)
	}
	f.commit(lanePersonB, "", "a waiver")
	f.sync()
	head := strings.TrimSpace(uiGit(t, f.root, "rev-parse", "HEAD"))
	rep := computePrecedentsReport(ctx, f.root, f.ledger, head)
	if len(rep.Standing) != 2 || !rep.Standing[0].Live || len(rep.Standing[0].Uses) != 1 || rep.Standing[0].Uses[0] != f.x {
		t.Errorf("standing: %+v", rep.Standing)
	}
	grouped := false
	for _, g := range rep.Remembered {
		grouped = grouped || g.Path == "lib/log.sh" && g.Kind == precedentArea && g.Decision == "accept" && g.Count == 1 && g.Newest.By == "bob"
	}
	if !grouped {
		t.Errorf("remembered: %+v", rep.Remembered)
	}
	if len(rep.Waivers) != 1 || !rep.Waivers[0].Valid || rep.Waivers[0].ID != "vendor-x" {
		t.Errorf("waivers: %+v", rep.Waivers)
	}
	var text bytes.Buffer
	if err := writePrecedentsReport(&text, rep); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Standing precedents (2)", precAreaID + "@", "LIVE", "applies to every change", "uses: 1 fast-lane unit(s): " + f.x[:12], "Remembered decisions", "lib/log.sh  area  accept x1", "Waivers (1)", "vendor-x  valid at HEAD"} {
		if !strings.Contains(text.String(), want) {
			t.Errorf("text lacks %q:\n%s", want, text.String())
		}
	}
	raw, _ := json.Marshal(rep)
	var back map[string]any
	if json.Unmarshal(raw, &back) != nil || back["standing"] == nil || back["remembered"] == nil || back["waivers"] == nil {
		t.Errorf("json: %s", raw)
	}
	if a, ok := parseReportPrecedents([]string{"report", "precedents", "--json"}); !a || !ok {
		t.Error("--json does not parse")
	}
	if parseCommand([]string{"report", "precedents", "--yaml"}) != commandInvalid || parseCommand([]string{"report", "precedents"}) != commandReportPrecedents {
		t.Error("report precedents does not dispatch")
	}
	// Now: within 7 days of expiry, then disputed.
	c := p.own(t)
	soon := c.datedCommit(24, "three weeks later")
	env := newPrecEnv(c.root, c.ledger)
	c.sync()
	items := precedentNowItems(ctx, env, c.m0, soon)
	if len(items) != 2 || !strings.Contains(items[0].Title, "expires on") {
		t.Errorf("Now, soon: %+v", items)
	}
	uiGit(t, c.root, "checkout", "-q", "main")
	rj := c.logCommit("carol <carol@example.com>", precPrefix+" carol\"", "001-export")
	c.reviewWith(rj, "bob", "SATISFIED", rejectArea)
	c.sync()
	items = precedentNowItems(ctx, newPrecEnv(c.root, c.ledger), c.m0, "HEAD")
	disputed := false
	for _, it := range items {
		disputed = disputed || strings.Contains(it.Title, precAreaID+" is disputed")
	}
	if !disputed {
		t.Errorf("Now, disputed: %+v", items)
	}
}

// TestWarrantyPrecedentIDs (CLI-INV-165, W-INV-17): the v3 fast-lane entry lists the precedent ids and
// verify prints them; a warranty naming others does not verify against the clone.
func TestWarrantyPrecedentIDs(t *testing.T) {
	p := newPrecFix(t, 0, true)
	f := p.flowFix
	ctx := context.Background()
	f.sealed(f.x)
	t.Setenv("PROOFBOUND_KEY", f.keyFile["alice"])
	f.sync()
	path := filepath.Join(t.TempDir(), "w.json")
	var out bytes.Buffer
	if err := warrantyExport(ctx, f.root, f.ledger, f.x, path, f.m0, &out); err != nil {
		t.Fatalf("export: %v\n%s", err, out.String())
	}
	raw, _ := os.ReadFile(path)
	flat := strings.Join(strings.Fields(string(raw)), "")
	if !strings.Contains(flat, `"precedents":["`+precAreaID+`","`+precUntested+`"]`) {
		t.Errorf("the warranty does not list the precedents:\n%s", raw)
	}
	var vout bytes.Buffer
	if code := warrantyVerify(ctx, path, f.root, "", &vout); code != 0 || !strings.Contains(vout.String(), "precedents "+precAreaID+" "+precUntested) {
		t.Errorf("verify: %d\n%s", code, vout.String())
	}
	if p := warrantyKindsProblem(ctx, f.root, func() pbwarranty.Body {
		w, err := pbwarranty.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		for i := range w.Body.Kinds {
			if w.Body.Kinds[i].Kind == pbwarranty.KindFastLane {
				w.Body.Kinds[i].Precedents = []string{precAreaID}
			}
		}
		return w.Body
	}()); !strings.Contains(p, "does not name the precedents") {
		t.Errorf("a warranty listing other precedents: %q", p)
	}
}

// TestBenchShowsPrecedents (CLI-INV-161, 167): the bench and review draft mark "decided before" with at
// most 3 remembered decisions plus a count, show every matching standing precedent with its reach,
// pre-select nothing, offer "Make this a standing precedent", and seal without a decision refuses.
func TestBenchShowsPrecedents(t *testing.T) {
	p := newPrecFixWith(t, 0, true, func(f *flowFix, from string) {
		// Four more people's accepts on lib/log.sh: the bench shows three and "and 2 more".
		area := f.read(areaRecordPath(from))
		for i, who := range []string{"carol", "alice", "carol", "alice"} {
			uiWrite(t, f.root, fmt.Sprintf("%sAREA-%s-%d.json", verdictsDir, from[:12], i), string(resign(t, area, who, f.keys[who], func(m map[string]any) {
				m["hunks"] = strings.Replace(m["hunks"].(string), "debug logging only", fmt.Sprintf("decision %d", i), 1)
			})))
		}
		f.commit(lanePersonA, "", "more decisions on the same path")
	})
	f := p.flowFix
	ctx := context.Background()
	f.sync()
	t.Setenv("PROOFBOUND_KEY", f.keyFile["carol"])
	var draftOut bytes.Buffer
	if err := reviewDraft(ctx, f.root, f.ledger, f.x, &draftOut); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"decided before: outside the area lib/log.sh", "and 2 more", "standing precedent " + precAreaID, "applies to every change", "nothing is pre-selected"} {
		if !strings.Contains(draftOut.String(), want) {
			t.Errorf("review draft lacks %q:\n%s", want, draftOut.String())
		}
	}
	dir := filepath.Join(f.root, ".proofbound", "drafts", f.x)
	draftRaw, _ := os.ReadFile(filepath.Join(dir, "draft.json"))
	if strings.Contains(string(draftRaw), `"decision": "accept"`) {
		t.Error("the draft pre-selects a decision")
	}
	var sealOut bytes.Buffer
	fresh := func(ctx context.Context, sha string) (draftFile, error) { return ledgerDraft(ctx, f.ledger, sha) }
	cover := func(ctx context.Context, base string) ([]checkLine, error) {
		return classifiedRange(ctx, f.root, f.ledger, base)
	}
	if err := reviewSealCarry(ctx, f.root, dir, nil, fresh, cover, ledgerClarityCarry(f.root, f.ledger), &sealOut); err == nil {
		t.Error("seal without a decision did not refuse")
	}
	_ = os.RemoveAll(dir)
	// The agent reviewer gets the same matches as context.
	d, err := ledgerDraft(ctx, f.ledger, f.x)
	if err != nil {
		t.Fatal(err)
	}
	if d, _, err = withArea(ctx, f.root, d); err != nil {
		t.Fatal(err)
	}
	head := strings.TrimSpace(uiGit(t, f.root, "rev-parse", "HEAD"))
	if c := agentDecidedContext(ctx, newPrecEnv(f.root, f.ledger), head, d); !strings.Contains(c, "DECIDED BEFORE") || !strings.Contains(c, "a-0: accept by") || !strings.Contains(c, precAreaID) {
		t.Errorf("agent context:\n%s", c)
	}
	// The bench.
	rep, err := computeAudit(ctx, f.root, f.ledger, f.m0)
	if err != nil {
		t.Fatal(err)
	}
	s := newUIServer(f.root, "", f.m0, 4242)
	t.Cleanup(func() { s.stopLife(); s.jobs.wg.Wait() })
	promises := ledgerPromises(f.root, f.ledger)(ctx, head)
	s.compute = func(ctx context.Context, b string) (ledgerView, string, error) {
		return ledgerView{Report: rep, Promises: promises}, "", nil
	}
	s.drafts = func(ctx context.Context, shas []string) (map[string]draftFile, error) {
		out := map[string]draftFile{}
		for _, sha := range shas {
			d, err := ledgerDraft(ctx, f.ledger, sha)
			if err != nil {
				return nil, err
			}
			out[sha] = d
		}
		return out, nil
	}
	w := uiRequest(s, "GET", "/review?commit="+f.x, "127.0.0.1:4242", "", s.token, "")
	body := w.Body.String()
	for _, want := range []string{"decided before", "Decided before", "and 2 more", "standing precedent <code>" + precAreaID, "applies to every change", "Make this a standing precedent", "proofbound precedent set"} {
		if !strings.Contains(body, want) {
			t.Errorf("bench lacks %q (%d)", want, w.Code)
		}
	}
	if strings.Count(body, "<li><strong>accept</strong> by") != 3 {
		t.Errorf("the bench shows %d remembered decisions on a question, want 3", strings.Count(body, "<li><strong>accept</strong> by"))
	}
	if strings.Contains(body, `value="accept" checked`) {
		t.Error("the bench pre-selects an accept")
	}
	// "Make this a standing precedent" on a reviewed accept prints the command, never signs.
	offers := precedentOffers(ctx, f.root, head, p.from)
	cmds := ""
	for _, o := range offers {
		cmds += o.Command + "\n"
	}
	for _, want := range []string{"proofbound precedent set area-log-sh --kind area --from " + p.from[:12] + " --path 'lib/log.sh'", "--kind untested", `--line-prefix 'echo "debug:'`, "--expires "} {
		if !strings.Contains(cmds, want) {
			t.Errorf("offers lack %q:\n%s", want, cmds)
		}
	}
	if _, err := os.Stat(filepath.Join(f.root, filepath.FromSlash(precedentPath("area-log-sh")))); err == nil {
		t.Error("an offer signed a precedent")
	}
}

// TestVerifierPromptNoReasons (CLI-INV-161, r1 L4): the fast-lane verifier's prompt carries precedent
// ids, kinds, patterns and prefixes, and no reviewer's reasons.
func TestVerifierPromptNoReasons(t *testing.T) {
	p := newPrecFix(t, 0, true)
	f := p.flowFix
	var prompt string
	old := agentRunner
	agentRunner = func(ctx context.Context, argv []string, pr string, timeout time.Duration) ([]byte, error) {
		prompt = pr
		return old(ctx, argv, pr, timeout)
	}
	t.Cleanup(func() { agentRunner = old })
	inner := stubVerifier(t, keptReply("gpt-5", "", nil))
	_ = inner
	stubbed := agentRunner
	agentRunner = func(ctx context.Context, argv []string, pr string, timeout time.Duration) ([]byte, error) {
		prompt = pr
		return stubbed(ctx, argv, pr, timeout)
	}
	if _, code, out := f.verify(f.x, f.sweep(f.x)); code != 0 {
		t.Fatalf("verify: %d\n%s", code, out)
	}
	for _, want := range []string{"STANDING PRECEDENTS", "precedent " + precAreaID, "kind area", "lib/log.sh", precUntested, `\"debug:`} {
		if !strings.Contains(prompt, want) && !strings.Contains(prompt, strings.ReplaceAll(want, `\"`, `"`)) {
			t.Errorf("the prompt lacks %q", want)
		}
	}
	for _, reason := range []string{"debug logging only, no behaviour", "debug logging in lib/log.sh is settled", "debug lines need no test"} {
		if strings.Contains(prompt, reason) {
			t.Errorf("the prompt carries a reviewer's reason %q", reason)
		}
	}
}

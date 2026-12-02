package cli

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kamisrini/proofbound/kernel/internal/store"
	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// CLI-INV-95..97 and W-INV-14 with a ledger (docs/plans/fix-forward-spec.md §6, §11, §12): the demo's
// case, forgery, base validation, independence, a narrower base, dropped promises, the Audit room,
// the bundle and the warranty. Every check runs on a fresh clone with a fresh ledger (CLI-INV-31);
// ffSlots caps how many hold an embedded database at once, so the other packages keep theirs.

var ffSlots = make(chan struct{}, 2)

// ffFixture: root0 specifies 001-export with no keys; base declares them; on the feature branch A
// (owner-a with an agent co-author) adds the totals row and changes pricing.sh outside the area, and
// alice seals it NEEDS_WORK; Y, another change, is reviewed PASS by bob; the profile's owner changes;
// B (dev-b) removes the pricing line and edits tasks.md, and alice seals the review of the whole
// change from base, which covers A.
type ffFixture struct {
	root, root0, base, a, y, b string
	keyPaths                   map[string]string
	keys                       map[string]ed25519.PrivateKey
	aFiles                     map[string][]byte // A's sealed records, as committed
}

func ffGit(t *testing.T, dir, author string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	email := author + "@example.invalid"
	if author == "Claude" {
		email = "noreply@anthropic.com"
	}
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME="+author, "GIT_AUTHOR_EMAIL="+email, "GIT_COMMITTER_NAME="+author, "GIT_COMMITTER_EMAIL="+email)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func ffCommit(t *testing.T, dir, author, msg string) string {
	t.Helper()
	ffGit(t, dir, author, "add", "-A", "-f", "--", ".", ":(exclude).proofbound/drafts", ":(exclude).proofbound/pgdata", ":(exclude).proofbound/ledger")
	ffGit(t, dir, author, "commit", "-q", "--no-verify", "--allow-empty", "-m", msg)
	return ffGit(t, dir, author, "rev-parse", "HEAD")
}

const ffSpec = "# Feature: Export\n\n- **FR-001**: System MUST export reports as CSV.\n- **SC-001**: An export of 10k rows completes in under 2 seconds.\n"

func (f *ffFixture) newKey(t *testing.T, name string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), name+"-key")
	if _, err := pbwarranty.InitKey(path); err != nil {
		t.Fatal(err)
	}
	key, err := pbwarranty.LoadKey(path)
	if err != nil {
		t.Fatal(err)
	}
	f.keyPaths[name], f.keys[name] = path, key
}

func (f *ffFixture) pub(name string) string {
	return pbwarranty.PubLine(f.keys[name].Public().(ed25519.PublicKey))
}

// ffDecide fills a draft: reviews VERIFIABLE, verdicts outcome, every out-of-area hunk area.
func ffDecide(reviewer, outcome, area string) func(map[string]any) {
	return func(d map[string]any) {
		d["declared_reviewer"] = reviewer
		for _, r := range d["reviews"].([]any) {
			for _, o := range r.(map[string]any)["obligations"].([]any) {
				o.(map[string]any)["outcome"] = "VERIFIABLE"
			}
		}
		for _, v := range d["verdicts"].([]any) {
			for _, o := range v.(map[string]any)["obligations"].([]any) {
				o.(map[string]any)["outcome"] = outcome
			}
		}
		if list, ok := d["out_of_area"].([]any); ok {
			for _, h := range list {
				h.(map[string]any)["decision"] = area
				h.(map[string]any)["reason"] = "decided by the test"
			}
		}
		if list, ok := d["dropped"].([]any); ok && area == "accept" {
			for _, h := range list {
				h.(map[string]any)["decision"], h.(map[string]any)["reason"] = "accept", "reworded on purpose"
			}
		}
	}
}

// ffDraft runs `review draft <sha> [--base]` and applies edit to draft.json; it returns the output.
func ffDraft(t *testing.T, root string, ledger *store.Store, sha, base string, edit func(map[string]any)) (string, error) {
	t.Helper()
	var out bytes.Buffer
	if err := reviewDraftBase(context.Background(), root, ledger, sha, base, &out); err != nil {
		return out.String(), err
	}
	path := filepath.Join(draftDir(root, sha), "draft.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var d map[string]any
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	edit(d)
	edited, _ := json.Marshal(d)
	if err := os.WriteFile(path, edited, 0o644); err != nil {
		t.Fatal(err)
	}
	return out.String(), nil
}

// ffSeal seals sha's draft with signer's key, as `review seal` does (re-deriving the covered set).
func (f *ffFixture) ffSeal(t *testing.T, ledger *store.Store, sha, signer string) (string, error) {
	t.Helper()
	t.Setenv("PROOFBOUND_KEY", f.keyPaths[signer])
	ctx := context.Background()
	fresh := func(ctx context.Context, c string) (draftFile, error) { return ledgerDraft(ctx, ledger, c) }
	cover := func(ctx context.Context, base string) ([]checkLine, error) {
		return classifiedRange(ctx, f.root, ledger, base)
	}
	var out bytes.Buffer
	err := reviewSealCarry(ctx, f.root, draftDir(f.root, sha), nil, fresh, cover, ledgerClarityCarry(f.root, ledger), &out)
	return out.String(), err
}

func newFFFixture(t *testing.T) *ffFixture {
	t.Helper()
	ctx := context.Background()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	f := &ffFixture{root: t.TempDir(), keyPaths: map[string]string{}, keys: map[string]ed25519.PrivateKey{}}
	r := f.root
	ffGit(t, r, "owner-a", "init", "-q", "-b", "main")
	ffGit(t, r, "owner-a", "config", "user.name", "owner-a")
	ffGit(t, r, "owner-a", "config", "user.email", "owner-a@example.invalid")
	if err := initKit(ctx, r, "speckit", "project-owner", io.Discard); err != nil {
		t.Fatal(err)
	}
	for _, hook := range []string{"commit-msg", "prepare-commit-msg"} {
		_ = os.Remove(filepath.Join(r, ".git", "hooks", hook))
	}
	fixtureWrite(t, r, "specs/001-export/spec.md", []byte(ffSpec))
	fixtureWrite(t, r, "specs/001-export/tasks.md", []byte("- [ ] T001 Export CSV\n"))
	fixtureWrite(t, r, "specs/001-export/scope.paths", []byte("src/report.sh\n"))
	fixtureWrite(t, r, "specs/002-other/spec.md", []byte("# Feature: Other\n\n- **FR-001**: System MUST log exports.\n"))
	fixtureWrite(t, r, "specs/002-other/tasks.md", []byte("- [ ] T001 Log\n"))
	fixtureWrite(t, r, "specs/002-other/scope.paths", []byte("src/other.sh\n"))
	fixtureWrite(t, r, "src/report.sh", []byte("header\n"))
	fixtureWrite(t, r, "src/pricing.sh", []byte("p1\np2\np3\n"))
	f.root0 = ffCommit(t, r, "owner-a", "specify 001-export and 002-other")
	for _, name := range []string{"alice", "bob", "owner-a", "project-owner", "claude", "dev-b", "mallory"} {
		f.newKey(t, name)
	}
	for _, name := range []string{"alice", "bob", "owner-a", "project-owner", "claude", "dev-b"} {
		fixtureWrite(t, r, pbwarranty.KeysDir+"/"+name+".pub", []byte(f.pub(name)))
	}
	f.base = ffCommit(t, r, "owner-a", "declare the reviewers' keys")
	ffGit(t, r, "owner-a", "checkout", "-q", "-b", "feature")
	fixtureWrite(t, r, "src/report.sh", []byte("header\ntotals\n"))
	fixtureWrite(t, r, "src/pricing.sh", []byte("p1\np2\nrate=2\n"))
	f.a = ffCommit(t, r, "owner-a", "add the totals row\n\nCo-Authored-By: Claude <noreply@anthropic.com>\nIntent: sdd:001-export")

	ledger := openFixtureLedger(t)
	defer func() { _ = ledger.Close() }()
	syncFixture(t, r, ledger)
	if _, err := ffDraft(t, r, ledger, f.a, "", ffDecide("alice", "SATISFIED", "reject")); err != nil {
		t.Fatal(err)
	}
	if out, err := f.ffSeal(t, ledger, f.a, "alice"); err != nil {
		t.Fatalf("seal A: %v\n%s", err, out)
	}
	ffCommit(t, r, "alice", "review "+f.a[:12])
	f.aFiles = map[string][]byte{}
	for _, p := range strings.Fields(ffGit(t, r, "alice", "ls-tree", "-r", "--name-only", "HEAD", "--", verdictsDir, "gates")) {
		if strings.Contains(p, f.a[:12]) {
			f.aFiles[p] = []byte(ffGit(t, r, "alice", "show", "HEAD:"+p) + "\n")
			data, _ := exec.Command("git", "-C", r, "show", "HEAD:"+p).Output()
			f.aFiles[p] = data
		}
	}
	if !strings.Contains(string(f.aFiles[verdictsDir+"OV-"+f.a[:12]+"-1.md"]), `"status":"NEEDS_WORK"`) {
		t.Fatalf("A is not NEEDS_WORK: %v", f.aFiles)
	}

	fixtureWrite(t, r, "src/other.sh", []byte("log\n"))
	fixtureWrite(t, r, "src/extra.sh", []byte("outside, accepted\n"))
	f.y = ffCommit(t, r, "owner-a", "log exports\n\nIntent: sdd:002-other")
	syncFixture(t, r, ledger)
	if _, err := ffDraft(t, r, ledger, f.y, "", ffDecide("bob", "SATISFIED", "accept")); err != nil {
		t.Fatal(err)
	}
	if out, err := f.ffSeal(t, ledger, f.y, "bob"); err != nil {
		t.Fatalf("seal Y: %v\n%s", err, out)
	}
	ffCommit(t, r, "bob", "review "+f.y[:12])
	// The owner changes, so B's revision differs from A's (revision drift) and its owner is not A's.
	profile, _ := os.ReadFile(filepath.Join(r, profilePath))
	fixtureWrite(t, r, profilePath, bytes.Replace(profile, []byte(`"owner": "project-owner"`), []byte(`"owner": "dev-owner"`), 1))
	ffCommit(t, r, "owner-a", "the spec owner changes")
	fixtureWrite(t, r, "src/pricing.sh", []byte("p1\np2\np3\n"))
	fixtureWrite(t, r, "specs/001-export/tasks.md", []byte("- [x] T001 Export CSV\n"))
	f.b = ffCommit(t, r, "dev-b", "remove the pricing change\n\nIntent: sdd:001-export")
	syncFixture(t, r, ledger)

	// §6 base (F6): no upstream and no origin/HEAD, so the draft refuses and asks for --base.
	if out, err := ffDraft(t, r, ledger, f.b, "", nil); err == nil || !strings.Contains(err.Error(), "pass --base <ref>") || !strings.Contains(err.Error(), f.a[:12]) {
		t.Fatalf("draft with no base: %v\n%s", err, out)
	}
	out, err := ffDraft(t, r, ledger, f.b, f.base, ffDecide("alice", "SATISFIED", "accept"))
	if err != nil {
		t.Fatalf("draft B: %v\n%s", err, out)
	}
	if !strings.Contains(out, "review of the whole change sdd:001-export from "+f.base[:12]+": it covers "+f.a[:12]) {
		t.Fatalf("draft B is not a review of the whole change:\n%s", out)
	}
	path := filepath.Join(draftDir(r, f.b), "draft.json")
	good, _ := os.ReadFile(path)
	edit := func(change func(map[string]any)) {
		var d map[string]any
		_ = json.Unmarshal(good, &d)
		change(d)
		raw, _ := json.Marshal(d)
		_ = os.WriteFile(path, raw, 0o644)
	}
	// The draft's covered set differs at seal: refused.
	edit(func(d map[string]any) { d["covers"] = []any{f.y} })
	if out, err := f.ffSeal(t, ledger, f.b, "alice"); err == nil || !strings.Contains(err.Error(), "not ["+f.y[:12]+"] as in the draft") {
		t.Fatalf("seal with another covered set: %v\n%s", err, out)
	}
	// Independence (§11 N5): A's author, an agent named on A, and a spec owner of A's revision.
	for _, c := range []struct{ who, why string }{
		{"owner-a", "owner-a is the author of " + f.a[:12]},
		{"claude", "claude is an agent of " + f.a[:12]},
		{"project-owner", "project-owner is a spec owner of " + f.a[:12]},
	} {
		edit(func(d map[string]any) { d["declared_reviewer"] = c.who })
		if out, err := f.ffSeal(t, ledger, f.b, c.who); err == nil || !strings.Contains(err.Error(), c.why) {
			t.Fatalf("seal by %s: %v\n%s", c.who, err, out)
		}
	}
	edit(func(map[string]any) {})
	out, err = f.ffSeal(t, ledger, f.b, "alice")
	if err != nil || !strings.Contains(out, "wrote "+fixfwdRecordPath(f.b)) {
		t.Fatalf("seal B: %v\n%s", err, out)
	}
	ffCommit(t, r, "alice", "review "+f.b[:12])
	t.Setenv("PROOFBOUND_KEY", f.keyPaths["owner-a"]) // the exporter, never a reviewer
	return f
}

func (f *ffFixture) clone(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "clone")
	ffGit(t, filepath.Dir(dir), "owner-a", "clone", "-q", "--branch", "feature", f.root, dir)
	ffGit(t, dir, "owner-a", "branch", "main", "origin/main")
	ffGit(t, dir, "owner-a", "remote", "set-head", "origin", "main")
	return dir
}

// ffCheck is `check <base>` on dir with a fresh ledger; fn, when given, runs on the same ledger.
func ffCheck(t *testing.T, dir, base string, fn func(ledger *store.Store)) (string, error) {
	t.Helper()
	ffSlots <- struct{}{}
	defer func() { <-ffSlots }()
	ledger := openFixtureLedger(t)
	defer func() { _ = ledger.Close() }()
	syncFixture(t, dir, ledger)
	var out bytes.Buffer
	err := checkRange(context.Background(), dir, ledger, base, false, false, &out)
	if fn != nil {
		fn(ledger)
	}
	return out.String(), err
}

func ffLine(sha, claims, state string) string {
	return "  " + sha[:12] + " " + claims + " " + state + "  "
}

// reforge rewrites B's FIXFWD record (and, so that the rest still matches, B's v2 unit records) with
// change applied, re-signing the unit records by alice and the FIXFWD record by signer: a record
// every other check accepts.
func (f *ffFixture) reforge(t *testing.T, dir, signer string, change func(fields map[string]any)) {
	t.Helper()
	f.reforgeRecords(t, dir, signer, change, nil)
}

// reforgeRecords is reforge that also edits the record digests before the FIXFWD record is signed.
func (f *ffFixture) reforgeRecords(t *testing.T, dir, signer string, change func(fields map[string]any), recs func(map[string]string)) {
	t.Helper()
	ctx := context.Background()
	strFields := func(data []byte) map[string]any {
		var m map[string]any
		if err := json.Unmarshal(data, &m); err != nil {
			t.Fatal(err)
		}
		delete(m, "signature")
		return m
	}
	fixfwd := strFields(headBlob(ctx, dir, "HEAD", fixfwdRecordPath(f.b)))
	change(fixfwd)
	digests := map[string]string{}
	var records map[string]string
	_ = json.Unmarshal([]byte(fixfwd["records"].(string)), &records)
	for p := range records {
		data := headBlob(ctx, dir, "HEAD", p)
		if strings.HasSuffix(p, ".json") {
			m := strFields(data)
			m["from"], m["covers"] = fixfwd["base"], fixfwd["covers"]
			signed, err := signRecord(m, f.keys["alice"])
			if err != nil {
				t.Fatal(err)
			}
			fixtureWrite(t, dir, p, signed)
			data = signed
		}
		digests[p] = sha256Hex(data)
	}
	if recs != nil {
		recs(digests)
	}
	raw, _ := canonicalJSON(digests)
	fixfwd["records"] = string(raw)
	fixfwd["key"] = pbwarranty.Fingerprint(f.keys[signer].Public().(ed25519.PublicKey))
	signed, err := signRecord(fixfwd, f.keys[signer])
	if err != nil {
		t.Fatal(err)
	}
	fixtureWrite(t, dir, fixfwdRecordPath(f.b), signed)
}

func coversJSON(shas ...string) string {
	raw, _ := canonicalJSON(shas)
	return string(raw)
}

// TestFixForwardCheck is CLI-INV-97 end to end: the review of the whole change fixes A forward on a
// fresh clone, and every forgery, a bad base and a narrower base leave A BLOCKED, saying why.
func TestFixForwardCheck(t *testing.T) {
	f := newFFFixture(t)
	a, b := f.a, f.b
	blockedA := func(t *testing.T, out string, err error, reason string) {
		t.Helper()
		if err == nil || !strings.Contains(out, ffLine(a, "sdd:001-export", "BLOCKED")) || !strings.Contains(out, reason) {
			t.Fatalf("want A BLOCKED with %q:\n%s", reason, out)
		}
	}

	t.Run("fresh clone: A FIXED FORWARD, WARRANTED, the bundle and the warranty", func(t *testing.T) {
		t.Parallel()
		dir := f.clone(t)
		out, err := ffCheck(t, dir, f.base, func(ledger *store.Store) {
			ctx := context.Background()
			// A's records are still at HEAD, byte-identical.
			for p, data := range f.aFiles {
				if got := headBlob(ctx, dir, "HEAD", p); !bytes.Equal(got, data) {
					t.Fatalf("%s changed", p)
				}
			}
			// The Audit room: A's C1 and C10 exceptions are closed "fixed forward", none is open (§11 N4).
			rep, err := computeAudit(ctx, dir, ledger, f.base)
			if err != nil {
				t.Fatal(err)
			}
			attachOutcomes(ctx, dir, &rep)
			closedA := 0
			for _, e := range rep.Exceptions {
				if (e.Commit == a || e.Commit == b) && (e.Outcome == nil || !e.Outcome.Verified) {
					t.Errorf("open exception %s: %s", e.ID, e.Text)
				}
				if e.Commit == a && e.Outcome != nil && e.Outcome.Outcome == outcomeFixedForward && e.Outcome.FixedBy == b {
					closedA++
				}
			}
			if closedA < 2 {
				t.Errorf("A's C1 and C10 exceptions are not closed as fixed forward: %+v", rep.Exceptions)
			}
			// The bundle: A is FIXED FORWARD by B's warranty, which lists it; the bundle is VALID.
			ix, files, err := bundleCompute(ctx, dir, ledger, f.base)
			if err != nil {
				t.Fatal(err)
			}
			if bundleVerified(ix) != len(ix.Entries) || len(ix.Entries) != 3 {
				t.Fatalf("bundle not VALID: %+v", ix.Entries)
			}
			var entryA bundleEntry
			for _, e := range ix.Entries {
				if e.Commit == a {
					entryA = e
				}
			}
			if entryA.State != checkFixedForward || entryA.File != "" || strings.Join(entryA.FixedBy, ",") != "warranty-"+b[:12]+".json" {
				t.Fatalf("A's entry: %+v", entryA)
			}
			if !strings.Contains(bundleBadge(ix), "#4c1") || !strings.Contains(bundleBadge(ix), "3 of 3 claims verified") {
				t.Fatalf("badge: %s", bundleBadge(ix))
			}
			// The bundle folder verifies: A is FIXED FORWARD by a checked warranty (spec §4).
			folder := t.TempDir()
			for name, data := range files {
				fixtureWrite(t, folder, name, data)
			}
			v, err := loadBundle(ctx, folder, "", dir, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range v.Warranties {
				if w.Commit == a && w.Result != bundleFixedForward || w.Commit == b && w.Result != bundleValid {
					t.Fatalf("bundle page: %+v", v.Warranties)
				}
			}
			// An index claiming FIXED FORWARD for a commit B's warranty lacks is refused (ALTERED).
			var ixY bundleIndex
			_ = json.Unmarshal(files["index.json"], &ixY)
			for i := range ixY.Entries {
				if ixY.Entries[i].Commit == f.y {
					ixY.Entries[i] = bundleEntry{Commit: f.y, Claims: "sdd:002-other", State: checkFixedForward, FixedBy: []string{"warranty-" + b[:12] + ".json"}, Reason: "by warranty-" + b[:12] + ".json"}
				}
			}
			forged, _ := json.Marshal(ixY)
			fixtureWrite(t, folder, "index.json", forged)
			if v, err := loadBundle(ctx, folder, "", dir, time.Now()); err != nil {
				t.Fatal(err)
			} else {
				forgedRows := 0
				for _, w := range v.Warranties {
					if w.Commit == f.y && w.InIndex {
						forgedRows++
						if w.Result != bundleAltered || !strings.Contains(w.Problem, "does not list it") {
							t.Fatalf("a forged FIXED FORWARD entry: %+v", w)
						}
					}
				}
				if forgedRows != 1 {
					t.Fatalf("the forged entry is not shown: %+v", v.Warranties)
				}
			}
			// The warranty: v2 with covers, its FIXFWD record and the AREA/PROV records; it verifies.
			wfile := files["warranty-"+b[:12]+".json"]
			parsed, err := pbwarranty.Parse(wfile)
			if err != nil {
				t.Fatal(err)
			}
			body := parsed.Body
			if body.Schema != pbwarranty.SchemaV2 || strings.Join(body.Covers, ",") != a || body.FixFwdRecord == nil || body.FixFwdRecord.Path != fixfwdRecordPath(b) {
				t.Fatalf("warranty body: %+v", body)
			}
			if _, err := verifyWarranty(ctx, parsed, dir, ""); err != nil {
				t.Fatalf("v2 warranty: %v", err)
			}
			// A v2 body listing a commit its FIXFWD record does not: INVALID.
			body.Covers = []string{a, f.y}
			if a > f.y {
				body.Covers = []string{f.y, a}
			}
			resigned, err := pbwarranty.Sign(body, f.keys["owner-a"])
			if err != nil {
				t.Fatal(err)
			}
			again, _ := pbwarranty.Parse(resigned)
			if _, err := verifyWarranty(ctx, again, dir, ""); err == nil || !strings.Contains(err.Error(), "covers differ from its FIXFWD record") {
				t.Fatalf("a v2 body with an extra covered commit: %v", err)
			}
			// §12: Y's one-commit review wrote an AREA record; its warranty cites it and verifies VALID,
			// and is INVALID once the record changes at HEAD, or is deleted.
			yWarranty, err := pbwarranty.Parse(files["warranty-"+f.y[:12]+".json"])
			if err != nil {
				t.Fatal(err)
			}
			if yWarranty.Body.Schema != pbwarranty.SchemaV2 || len(yWarranty.Body.Records) != 1 || yWarranty.Body.Records[0].Path != areaRecordPath(f.y) || yWarranty.Body.Covers != nil {
				t.Fatalf("Y's warranty does not cite its AREA record: %+v", yWarranty.Body.Records)
			}
			if _, err := verifyWarranty(ctx, yWarranty, dir, ""); err != nil {
				t.Fatalf("Y's v2 warranty: %v", err)
			}
			area := headBlob(ctx, dir, "HEAD", areaRecordPath(f.y))
			var m map[string]any
			_ = json.Unmarshal(area, &m)
			delete(m, "signature")
			m["at"] = "2026-01-01T00:00:00Z"
			changed, _ := signRecord(m, f.keys["bob"])
			fixtureWrite(t, dir, areaRecordPath(f.y), changed)
			ffCommit(t, dir, "bob", "the area record changed")
			if _, err := verifyWarranty(ctx, yWarranty, dir, ""); err == nil || !strings.Contains(err.Error(), "cited record "+areaRecordPath(f.y)+" differs at HEAD") {
				t.Fatalf("an AREA record changed at HEAD: %v", err)
			}
			ffGit(t, dir, "bob", "rm", "-q", areaRecordPath(f.y))
			ffCommit(t, dir, "bob", "the area record deleted")
			if _, err := verifyWarranty(ctx, yWarranty, dir, ""); err == nil || !strings.Contains(err.Error(), "is not at HEAD") {
				t.Fatalf("an AREA record deleted at HEAD: %v", err)
			}
		})
		if err != nil || !strings.Contains(out, "Proofbound: WARRANTED (3 of 3 claiming commits verified, 1 fixed forward)") ||
			!strings.Contains(out, ffLine(a, "sdd:001-export", checkFixedForward)+"fixed forward by "+b[:12]+" (review of the whole change)") {
			t.Fatalf("check: %v\n%s", err, out)
		}
		// The markdown output says so too (on a clone before the §12 records were changed).
		mdOut, _ := ffCheckMarkdown(t, f.clone(t), f.base)
		if !strings.Contains(mdOut, "| `"+a[:12]+"` | `sdd:001-export` | **FIXED FORWARD** |") {
			t.Fatalf("markdown:\n%s", mdOut)
		}
	})

	t.Run("a v2 record with no FIXFWD record is an Audit room exception", func(t *testing.T) {
		t.Parallel()
		dir := f.clone(t)
		ffGit(t, dir, "owner-a", "rm", "-q", fixfwdRecordPath(b))
		ffCommit(t, dir, "owner-a", "drop the FIXFWD record")
		_, _ = ffCheck(t, dir, f.base, func(ledger *store.Store) {
			rep, err := computeAudit(context.Background(), dir, ledger, f.base)
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range rep.Exceptions {
				if e.Commit == b && e.Control == "C12" && strings.Contains(e.Text, "judges a whole change, but no FIXFWD record at HEAD names it") {
					return
				}
			}
			t.Fatalf("no C12 exception for B's v2 record: %+v", rep.Exceptions)
		})
	})

	cases := []struct {
		name, reason string
		mutate       func(t *testing.T, dir string)
	}{
		{"a FIXFWD whose key is not declared at its base", "fixes nothing forward: it does not verify against the keys declared at its base " + f.root0[:12], func(t *testing.T, dir string) {
			f.reforge(t, dir, "alice", func(m map[string]any) { m["base"] = f.root0 })
		}},
		{"a FIXFWD signed by a key added inside the range", "fixes nothing forward: it does not verify against the keys declared at its base " + f.base[:12] + ": key ", func(t *testing.T, dir string) {
			fixtureWrite(t, dir, pbwarranty.KeysDir+"/alice.pub", []byte(f.pub("mallory")))
			f.reforge(t, dir, "mallory", func(map[string]any) {})
		}},
		{"by is not C's verdict reviewer", "fixes nothing forward: it is signed by bob, not by " + b[:12] + "'s reviewer", func(t *testing.T, dir string) {
			f.reforge(t, dir, "bob", func(m map[string]any) { m["by"] = "bob" })
		}},
		{"it lists a commit of another change", "does not claim sdd:001-export", func(t *testing.T, dir string) {
			f.reforge(t, dir, "alice", func(m map[string]any) { m["covers"] = coversJSON(sortedPair(a, f.y)...) })
		}},
		{"a tampered covers", "fixes nothing forward: it does not verify against the keys declared at its base " + f.base[:12] + ": signature does not verify", func(t *testing.T, dir string) {
			data := headBlob(context.Background(), dir, "HEAD", fixfwdRecordPath(f.b))
			fixtureWrite(t, dir, fixfwdRecordPath(f.b), bytes.Replace(data, []byte(`"covers":"[\"`+a), []byte(`"covers":"[\"`+strings.Repeat("0", 40)+`\",\"`+a), 1))
		}},
		{"a records digest that does not match", "fixes nothing forward: its record digest for " + provRecordPath(b) + " does not match the file at HEAD", func(t *testing.T, dir string) {
			data := headBlob(context.Background(), dir, "HEAD", provRecordPath(f.b))
			var m map[string]any
			_ = json.Unmarshal(data, &m)
			delete(m, "signature")
			m["at"] = "2026-01-01T00:00:00Z"
			signed, _ := signRecord(m, f.keys["alice"])
			fixtureWrite(t, dir, provRecordPath(f.b), signed)
		}},
		{"a FIXFWD planted by an agent", "fixes nothing forward: it does not verify against the keys declared at its base", func(t *testing.T, dir string) {
			f.reforge(t, dir, "claude", func(map[string]any) {}) // by alice, signed by the agent's key
		}},
		{"a planted non-ancestor base (a cherry-pick of A on a side branch)", "is not an ancestor of " + b[:12], func(t *testing.T, dir string) {
			ffGit(t, dir, "owner-a", "checkout", "-q", "-b", "side", f.base)
			fixtureWrite(t, dir, "side.txt", []byte("side\n"))
			ffCommit(t, dir, "owner-a", "side")
			ffGit(t, dir, "owner-a", "cherry-pick", a)
			pick := ffGit(t, dir, "owner-a", "rev-parse", "HEAD")
			ffGit(t, dir, "owner-a", "checkout", "-q", "feature")
			f.reforge(t, dir, "alice", func(m map[string]any) { m["base"] = pick })
		}},
		{"a base after A", "is not an ancestor of " + a[:12], func(t *testing.T, dir string) {
			f.reforge(t, dir, "alice", func(m map[string]any) { m["base"] = f.y })
		}},
		{"C itself does not pass", "fixes nothing forward: " + b[:12] + " itself does not pass", func(t *testing.T, dir string) {
			ffGit(t, dir, "owner-a", "rm", "-q", verdictsDir+"OV-"+b[:12]+"-1.md.sig")
		}},
		{"records that leave out C's PROV record", "fixes nothing forward: its records do not cite " + provRecordPath(b), func(t *testing.T, dir string) {
			f.reforgeRecords(t, dir, "alice", func(map[string]any) {}, func(m map[string]string) { delete(m, provRecordPath(b)) })
		}},
		{"records that cite another commit's record", "which is not a record of " + b[:12], func(t *testing.T, dir string) {
			other := verdictsDir + "OV-" + f.y[:12] + "-1.md"
			f.reforgeRecords(t, dir, "alice", func(map[string]any) {}, func(m map[string]string) {
				m[other] = sha256Hex(headBlob(context.Background(), dir, "HEAD", other))
			})
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := f.clone(t)
			c.mutate(t, dir)
			ffCommit(t, dir, "owner-a", "the case: "+c.name)
			out, err := ffCheck(t, dir, f.base, nil)
			blockedA(t, out, err, c.reason)
		})
	}
}

func sortedPair(x, y string) []string {
	if x < y {
		return []string{x, y}
	}
	return []string{y, x}
}

func ffCheckMarkdown(t *testing.T, dir, base string) (string, error) {
	t.Helper()
	ffSlots <- struct{}{}
	defer func() { <-ffSlots }()
	ledger := openFixtureLedger(t)
	defer func() { _ = ledger.Close() }()
	syncFixture(t, dir, ledger)
	var out bytes.Buffer
	err := checkRange(context.Background(), dir, ledger, base, true, false, &out)
	return out.String(), err
}

// TestFixForwardNarrowBaseAndDrops: a FIXFWD made from a narrower base leaves the unlisted commit
// blocking, named (review F6); a promise dropped since a covered commit is listed and, undecided,
// makes the review NEEDS_WORK (spec §1, review F7).
func TestFixForwardNarrowBaseAndDrops(t *testing.T) {
	ctx := context.Background()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	f := &ffFixture{root: t.TempDir(), keyPaths: map[string]string{}, keys: map[string]ed25519.PrivateKey{}}
	r := f.root
	ffGit(t, r, "owner-a", "init", "-q", "-b", "main")
	ffGit(t, r, "owner-a", "config", "user.name", "owner-a")
	if err := initKit(ctx, r, "speckit", "project-owner", io.Discard); err != nil {
		t.Fatal(err)
	}
	for _, hook := range []string{"commit-msg", "prepare-commit-msg"} {
		_ = os.Remove(filepath.Join(r, ".git", "hooks", hook))
	}
	fixtureWrite(t, r, "specs/001-export/spec.md", []byte(ffSpec))
	fixtureWrite(t, r, "specs/001-export/tasks.md", []byte("- [ ] T001 Export CSV\n"))
	f.newKey(t, "alice")
	fixtureWrite(t, r, pbwarranty.KeysDir+"/alice.pub", []byte(f.pub("alice")))
	base := ffCommit(t, r, "owner-a", "specify")
	fixtureWrite(t, r, "src/one", []byte("1\n"))
	a1 := ffCommit(t, r, "owner-a", "one\n\nIntent: sdd:001-export")
	fixtureWrite(t, r, "src/two", []byte("2\n"))
	a2 := ffCommit(t, r, "owner-a", "two\n\nIntent: sdd:001-export")
	// B drops SC-001, which A1 and A2 promised.
	fixtureWrite(t, r, "specs/001-export/spec.md", []byte("# Feature: Export\n\n- **FR-001**: System MUST export reports as CSV.\n"))
	fixtureWrite(t, r, "src/three", []byte("3\n"))
	b := ffCommit(t, r, "owner-a", "three\n\nIntent: sdd:001-export")
	ffSlots <- struct{}{}
	defer func() { <-ffSlots }()
	ledger := openFixtureLedger(t)
	defer func() { _ = ledger.Close() }()
	syncFixture(t, r, ledger)
	// Code review F2: a base that leaves A1 out is refused, naming it.
	if out, err := ffDraft(t, r, ledger, b, a1, nil); err == nil || !strings.Contains(err.Error(), a1[:12]) || !strings.Contains(err.Error(), "are not after the base "+a1[:12]) {
		t.Fatalf("a base that leaves A1 out: %v\n%s", err, out)
	}
	out, err := ffDraft(t, r, ledger, b, base, func(d map[string]any) {
		ffDecide("alice", "SATISFIED", "accept")(d)
		for _, dp := range d["dropped"].([]any) {
			dp.(map[string]any)["decision"] = "" // undecided first
		}
	})
	if err != nil {
		t.Fatalf("draft: %v\n%s", err, out)
	}
	// FR-001 is reworded with SC-001 gone (code review F6), so it is listed as changed; SC-001 as dropped.
	if !strings.Contains(out, "it covers "+a1[:12]+", "+a2[:12]) && !strings.Contains(out, "it covers "+a2[:12]+", "+a1[:12]) || !strings.Contains(out, "dropped since "+a2[:12]+": ") || !strings.Contains(out, "O-SC-001") || !strings.Contains(out, "changed since "+a2[:12]+": ") {
		t.Fatalf("the draft does not cover A1 and A2, or lists no drop:\n%s", out)
	}
	sealed, err := f.ffSeal(t, ledger, b, "alice")
	if err != nil {
		t.Fatalf("seal: %v\n%s", err, sealed)
	}
	ov, _ := os.ReadFile(filepath.Join(r, verdictsDir+"OV-"+b[:12]+"-1.md"))
	if !strings.Contains(string(ov), `"status":"NEEDS_WORK"`) {
		t.Fatalf("an undecided drop did not make the review NEEDS_WORK:\n%s", ov)
	}
	// Nothing was committed: remove what the seal wrote, accept the drop as intended, seal again.
	for _, line := range strings.Split(sealed, "\n") {
		if rel, ok := strings.CutPrefix(line, "wrote "); ok {
			_ = os.Remove(filepath.Join(r, filepath.FromSlash(rel)))
		}
	}
	path := filepath.Join(draftDir(r, b), "draft.json")
	raw, _ := os.ReadFile(path)
	var d map[string]any
	_ = json.Unmarshal(raw, &d)
	for _, dp := range d["dropped"].([]any) {
		dp.(map[string]any)["decision"], dp.(map[string]any)["reason"] = "accept", "the export speed goal moved to a later spec"
	}
	raw, _ = json.Marshal(d)
	_ = os.WriteFile(path, raw, 0o644)
	if out, err := f.ffSeal(t, ledger, b, "alice"); err != nil {
		t.Fatalf("seal: %v\n%s", err, out)
	}
	ffCommit(t, r, "alice", "review "+b[:12])
	// A FIXFWD record from a narrower base (A1, covering only A2), signed and consistent.
	f.b = b
	f.reforge(t, r, "alice", func(m map[string]any) { m["base"], m["covers"] = a1, coversJSON(a2) })
	ffCommit(t, r, "alice", "a narrower FIXFWD record")
	syncFixture(t, r, ledger)
	var check bytes.Buffer
	_ = checkRange(ctx, r, ledger, base, false, false, &check)
	if !strings.Contains(check.String(), ffLine(a2, "sdd:001-export", checkFixedForward)) ||
		!strings.Contains(check.String(), ffLine(a1, "sdd:001-export", "NO REVIEW")) ||
		!strings.Contains(check.String(), "FIXFWD-"+b[:12]+".json does not list it (its base "+a1[:12]+" is not before it)") {
		t.Fatalf("check:\n%s", check.String())
	}
	// Code review M2: a record whose covers leave out a commit of the change in its range that did not
	// pass (here A1, from the base) fixes nothing: check recomputes the covered set.
	f.reforge(t, r, "alice", func(m map[string]any) { m["base"] = base })
	ffCommit(t, r, "alice", "a FIXFWD record that leaves A1 out")
	syncFixture(t, r, ledger)
	check.Reset()
	_ = checkRange(ctx, r, ledger, base, false, false, &check)
	if strings.Contains(check.String(), ffLine(a2, "sdd:001-export", checkFixedForward)) || !strings.Contains(check.String(), "it covers ["+a2[:12]+"], but the commits of sdd:001-export in its range that did not pass are [") {
		t.Fatalf("a record that leaves A1 out:\n%s", check.String())
	}
	// The FIXFWD record lists the accepted drop.
	rec := headBlob(ctx, r, "HEAD", fixfwdRecordPath(b))
	if !strings.Contains(string(rec), `\"obligation\":\"O-SC-001\"`) {
		t.Fatalf("the FIXFWD record does not list the drop: %s", rec)
	}
}

// ffSmall is a speckit repository with 001-export (FR-001 only), src/f.sh holding the line L, and the
// keys of alice and owner-a declared at x, its first commit.
func ffSmall(t *testing.T) (*ffFixture, string) {
	t.Helper()
	ctx := context.Background()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	f := &ffFixture{root: t.TempDir(), keyPaths: map[string]string{}, keys: map[string]ed25519.PrivateKey{}}
	r := f.root
	ffGit(t, r, "owner-a", "init", "-q", "-b", "main")
	ffGit(t, r, "owner-a", "config", "user.name", "owner-a")
	if err := initKit(ctx, r, "speckit", "project-owner", io.Discard); err != nil {
		t.Fatal(err)
	}
	for _, hook := range []string{"commit-msg", "prepare-commit-msg"} {
		_ = os.Remove(filepath.Join(r, ".git", "hooks", hook))
	}
	fixtureWrite(t, r, "specs/001-export/spec.md", []byte("# Feature: Export\n\n- **FR-001**: System MUST export reports as CSV.\n"))
	fixtureWrite(t, r, "specs/001-export/tasks.md", []byte("- [ ] T001 Export CSV\n"))
	fixtureWrite(t, r, "src/f.sh", []byte("keep\nL\n"))
	for _, name := range []string{"alice", "owner-a"} {
		f.newKey(t, name)
		fixtureWrite(t, r, pbwarranty.KeysDir+"/"+name+".pub", []byte(f.pub(name)))
	}
	return f, ffCommit(t, r, "owner-a", "specify; declare the keys")
}

// ffSealRound seals sha's covering draft from base with the intervening-commit rule switched off,
// as a dishonest seal could: what `check` and `warranty verify` must then refuse on their own.
func (f *ffFixture) ffSealRound(t *testing.T, ledger *store.Store, sha, base string) {
	t.Helper()
	saved := interveningRule
	interveningRule = func(context.Context, string, string, string, []string) string { return "" }
	defer func() { interveningRule = saved }()
	if out, err := ffDraft(t, f.root, ledger, sha, base, ffDecide("alice", "SATISFIED", "accept")); err != nil {
		t.Fatalf("draft round the rule: %v\n%s", err, out)
	}
	if out, err := f.ffSeal(t, ledger, sha, "alice"); err != nil {
		t.Fatalf("seal round the rule: %v\n%s", err, out)
	}
}

// ffBlockedEverywhere asserts that A is not fixed forward by check from each base, and that B's
// warranty is refused by export's own verification, both naming the intervening commit.
func (f *ffFixture) ffBlockedEverywhere(t *testing.T, ledger *store.Store, a, b, culprit string, bases ...string) {
	t.Helper()
	ctx := context.Background()
	why := culprit[:12] + ", not a commit this review covers, changed src/f.sh"
	for _, base := range bases {
		var out bytes.Buffer
		_ = checkRange(ctx, f.root, ledger, base, false, false, &out)
		if strings.Contains(out.String(), ffLine(a, "sdd:001-export", checkFixedForward)) || !strings.Contains(out.String(), why) {
			t.Fatalf("check from %s:\n%s", base[:12], out.String())
		}
	}
	t.Setenv("PROOFBOUND_KEY", f.keyPaths["owner-a"])
	var w bytes.Buffer
	err := warrantyExport(ctx, f.root, ledger, b, filepath.Join(t.TempDir(), "w.json"), bases[0], &w)
	if err == nil || !strings.Contains(err.Error(), why) {
		t.Fatalf("export of B: %v", err)
	}
}

// TestFixForwardOlderBaseHidesNothing is code review F1/H1: D deletes L; A adds L back; a review of
// the whole change from X, before D, sees no change to L. A commit between the base and C that is not
// covered and touches the unit's files makes the record fix nothing, from any check base, and verify
// and draft refuse it too.
func TestFixForwardOlderBaseHidesNothing(t *testing.T) {
	f, x := ffSmall(t)
	r := f.root
	fixtureWrite(t, r, "src/f.sh", []byte("keep\n"))
	d := ffCommit(t, r, "owner-a", "D: remove L")
	fixtureWrite(t, r, "src/f.sh", []byte("keep\nL\n"))
	a := ffCommit(t, r, "owner-a", "A: L again\n\nIntent: sdd:001-export")
	fixtureWrite(t, r, "src/g.sh", []byte("g\n"))
	b := ffCommit(t, r, "owner-a", "B\n\nIntent: sdd:001-export")
	ffSlots <- struct{}{}
	defer func() { <-ffSlots }()
	ledger := openFixtureLedger(t)
	defer func() { _ = ledger.Close() }()
	syncFixture(t, r, ledger)
	if out, err := ffDraft(t, r, ledger, b, x, nil); err == nil || !strings.Contains(err.Error(), d[:12]+", not a commit this review covers, changed src/f.sh") {
		t.Fatalf("draft from X: %v\n%s", err, out)
	}
	f.ffSealRound(t, ledger, b, x)
	ffCommit(t, r, "alice", "review B from X")
	syncFixture(t, r, ledger)
	f.ffBlockedEverywhere(t, ledger, a, b, d, d, x)
	// Code review L1: warranty verify's own check of a v2 body names the culprit, not only export.
	body, err := warrantyBody(context.Background(), ledger, b)
	if err != nil {
		t.Fatal(err)
	}
	if err := warrantyV2Fields(context.Background(), r, b, &body); err != nil {
		t.Fatal(err)
	}
	if why := warrantyV2Problem(context.Background(), r, body); !strings.Contains(why, d[:12]+", not a commit this review covers, changed src/f.sh") {
		t.Fatalf("warrantyV2Problem: %q", why)
	}
}

// TestFixForwardMayNotListAPassingCommit is code review M2: B, a passing commit of the change, removes
// L; A adds L back; a record that lists B too would skip B's edit in the intervening-commit rule.
// check recomputes the covered set and refuses a PASS commit listed; verify refuses one that passes
// on its own signed review.
func TestFixForwardMayNotListAPassingCommit(t *testing.T) {
	ctx := context.Background()
	f, x := ffSmall(t)
	r := f.root
	fixtureWrite(t, r, "src/f.sh", []byte("keep\n"))
	bPass := ffCommit(t, r, "owner-a", "B0: remove L\n\nIntent: sdd:001-export")
	ffSlots <- struct{}{}
	defer func() { <-ffSlots }()
	ledger := openFixtureLedger(t)
	defer func() { _ = ledger.Close() }()
	syncFixture(t, r, ledger)
	if out, err := ffDraft(t, r, ledger, bPass, "", ffDecide("alice", "SATISFIED", "accept")); err != nil {
		t.Fatalf("draft B0: %v\n%s", err, out)
	}
	if out, err := f.ffSeal(t, ledger, bPass, "alice"); err != nil {
		t.Fatalf("seal B0: %v\n%s", err, out)
	}
	ffCommit(t, r, "alice", "review B0")
	fixtureWrite(t, r, "src/f.sh", []byte("keep\nL\n"))
	a := ffCommit(t, r, "owner-a", "A: L again\n\nIntent: sdd:001-export")
	fixtureWrite(t, r, "src/g.sh", []byte("g\n"))
	c := ffCommit(t, r, "owner-a", "C\n\nIntent: sdd:001-export")
	syncFixture(t, r, ledger)
	f.ffSealRound(t, ledger, c, x) // covers A only: honest, but B0 intervenes
	ffCommit(t, r, "alice", "review C")
	f.b = c
	f.reforge(t, r, "alice", func(m map[string]any) { m["covers"] = coversJSON(sortedPair(a, bPass)...) })
	ffCommit(t, r, "alice", "a FIXFWD record that lists B0 too")
	syncFixture(t, r, ledger)
	var out bytes.Buffer
	_ = checkRange(ctx, r, ledger, x, false, false, &out)
	if strings.Contains(out.String(), ffLine(a, "sdd:001-export", checkFixedForward)) || !strings.Contains(out.String(), "fixes nothing forward: "+bPass[:12]+" passes on its own review") {
		t.Fatalf("check:\n%s", out.String())
	}
	body, err := warrantyBody(ctx, ledger, c)
	if err != nil {
		t.Fatal(err)
	}
	if err := warrantyV2Fields(ctx, r, c, &body); err != nil {
		t.Fatal(err)
	}
	if why := warrantyV2Problem(ctx, r, body); !strings.Contains(why, bPass[:12]+" passes on its own review") {
		t.Fatalf("warrantyV2Problem: %q", why)
	}
	t.Setenv("PROOFBOUND_KEY", f.keyPaths["owner-a"])
	var w bytes.Buffer
	if err := warrantyExport(ctx, r, ledger, c, filepath.Join(t.TempDir(), "w.json"), x, &w); err == nil || !strings.Contains(err.Error(), "passes on its own review") {
		t.Fatalf("export: %v", err)
	}
}

// TestFixForwardMergedMainHidesNothing is code review H1 (b): the branch forks at X with A0, merges
// main, which holds D (removing L), then A adds L back and C fixes the change. D, and the merge
// compared with its first parent, touch the unit's files: refused by draft, check and verify.
func TestFixForwardMergedMainHidesNothing(t *testing.T) {
	f, x := ffSmall(t)
	r := f.root
	ffGit(t, r, "owner-a", "checkout", "-q", "-b", "agent")
	fixtureWrite(t, r, "src/a0.sh", []byte("a0\n"))
	ffCommit(t, r, "owner-a", "A0\n\nIntent: sdd:001-export")
	ffGit(t, r, "owner-a", "checkout", "-q", "main")
	fixtureWrite(t, r, "src/f.sh", []byte("keep\n"))
	d := ffCommit(t, r, "owner-a", "D: remove L")
	ffGit(t, r, "owner-a", "checkout", "-q", "agent")
	ffGit(t, r, "owner-a", "merge", "-q", "--no-ff", "--no-edit", "main")
	merge := ffGit(t, r, "owner-a", "rev-parse", "HEAD")
	fixtureWrite(t, r, "src/f.sh", []byte("keep\nL\n"))
	a := ffCommit(t, r, "owner-a", "A: L again\n\nIntent: sdd:001-export")
	fixtureWrite(t, r, "src/g.sh", []byte("g\n"))
	b := ffCommit(t, r, "owner-a", "C\n\nIntent: sdd:001-export")
	ffSlots <- struct{}{}
	defer func() { <-ffSlots }()
	ledger := openFixtureLedger(t)
	defer func() { _ = ledger.Close() }()
	syncFixture(t, r, ledger)
	if out, err := ffDraft(t, r, ledger, b, x, nil); err == nil || !strings.Contains(err.Error(), "changed src/f.sh") {
		t.Fatalf("draft from X: %v\n%s", err, out)
	}
	f.ffSealRound(t, ledger, b, x)
	ffCommit(t, r, "alice", "review C from X")
	syncFixture(t, r, ledger)
	_ = d // D also touches f.sh; the merge, newer, is named first
	f.ffBlockedEverywhere(t, ledger, a, b, merge, x)
}

// TestFixForwardMergedMainUntouched is the code review M1 regression: a branch that merged main,
// where main touched nothing of the change's files, is fixed forward from its fork and checked from
// the merge base with main; and a release bundle from a base between the record's base and the
// covered commits is complete.
func TestFixForwardMergedMainUntouched(t *testing.T) {
	ctx := context.Background()
	f, x := ffSmall(t)
	r := f.root
	ffGit(t, r, "owner-a", "checkout", "-q", "-b", "agent")
	fixtureWrite(t, r, "docs/notes.md", []byte("a release tag goes here\n"))
	tag := ffCommit(t, r, "owner-a", "notes")
	fixtureWrite(t, r, "src/f.sh", []byte("keep\nL\nA0\n"))
	a0 := ffCommit(t, r, "owner-a", "A0\n\nIntent: sdd:001-export")
	ffGit(t, r, "owner-a", "checkout", "-q", "main")
	fixtureWrite(t, r, "src/elsewhere.sh", []byte("e\n"))
	mainTip := ffCommit(t, r, "owner-a", "main: unrelated")
	ffGit(t, r, "owner-a", "checkout", "-q", "agent")
	ffGit(t, r, "owner-a", "merge", "-q", "--no-ff", "--no-edit", "main")
	fixtureWrite(t, r, "src/f.sh", []byte("keep\nL\nA0 fixed\n"))
	b := ffCommit(t, r, "owner-a", "C\n\nIntent: sdd:001-export")
	ffSlots <- struct{}{}
	defer func() { <-ffSlots }()
	ledger := openFixtureLedger(t)
	defer func() { _ = ledger.Close() }()
	syncFixture(t, r, ledger)
	if out, err := ffDraft(t, r, ledger, b, x, ffDecide("alice", "SATISFIED", "accept")); err != nil {
		t.Fatalf("draft from the fork: %v\n%s", err, out)
	}
	if out, err := f.ffSeal(t, ledger, b, "alice"); err != nil {
		t.Fatalf("seal: %v\n%s", err, out)
	}
	ffCommit(t, r, "alice", "review C")
	syncFixture(t, r, ledger)
	// From the merge base with main, from the fork, and from a tag between the fork and A0 (main's
	// own unrelated code is UNCOVERED there, which says nothing about A0).
	for _, base := range []string{mainTip, x, tag} {
		var out bytes.Buffer
		_ = checkRange(ctx, r, ledger, base, false, false, &out)
		if !strings.Contains(out.String(), ffLine(a0, "sdd:001-export", checkFixedForward)) || !strings.Contains(out.String(), ffLine(b, "sdd:001-export", checkPass)) {
			t.Fatalf("check from %s:\n%s", base[:12], out.String())
		}
	}
	t.Setenv("PROOFBOUND_KEY", f.keyPaths["owner-a"])
	ix, _, err := bundleCompute(ctx, r, ledger, tag)
	if err != nil || bundleVerified(ix) != len(ix.Entries) || len(ix.Entries) != 2 {
		t.Fatalf("a release bundle from %s: %v %+v", tag[:12], err, ix.Entries)
	}
}

// TestFixForwardIndependenceAtCheck is CLI-INV-97's own independence rule (code review F8): a FIXFWD
// record signed by a reviewer who wrote a covered commit fixes nothing, even when seal was got round.
func TestFixForwardIndependenceAtCheck(t *testing.T) {
	ctx := context.Background()
	f, base := ffSmall(t)
	r := f.root
	fixtureWrite(t, r, "src/f.sh", []byte("keep\nL\nalice's line\n"))
	a := ffCommit(t, r, "alice", "A, by alice\n\nIntent: sdd:001-export")
	fixtureWrite(t, r, "src/g.sh", []byte("g\n"))
	b := ffCommit(t, r, "owner-a", "B\n\nIntent: sdd:001-export")
	ffSlots <- struct{}{}
	defer func() { <-ffSlots }()
	ledger := openFixtureLedger(t)
	defer func() { _ = ledger.Close() }()
	syncFixture(t, r, ledger)
	if out, err := ffDraft(t, r, ledger, b, base, ffDecide("alice", "SATISFIED", "accept")); err != nil {
		t.Fatalf("draft: %v\n%s", err, out)
	}
	if out, err := f.ffSeal(t, ledger, b, "alice"); err == nil || !strings.Contains(err.Error(), "alice is the author of "+a[:12]) {
		t.Fatalf("seal by A's author: %v\n%s", err, out)
	}
	saved := sealIndependence
	sealIndependence = func(context.Context, string, map[string][2]string, map[string]ed25519.PublicKey, string, string, []string) string {
		return ""
	}
	out, err := f.ffSeal(t, ledger, b, "alice")
	sealIndependence = saved
	if err != nil {
		t.Fatalf("seal round the rule: %v\n%s", err, out)
	}
	ffCommit(t, r, "alice", "review B")
	syncFixture(t, r, ledger)
	var check bytes.Buffer
	_ = checkRange(ctx, r, ledger, base, false, false, &check)
	if !strings.Contains(check.String(), ffLine(b, "sdd:001-export", checkPass)) || !strings.Contains(check.String(), ffLine(a, "sdd:001-export", "NO REVIEW")) ||
		!strings.Contains(check.String(), "fixes nothing forward: the review is not independent: alice is the author of "+a[:12]) {
		t.Fatalf("check:\n%s", check.String())
	}
}

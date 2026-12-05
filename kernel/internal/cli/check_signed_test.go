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
	"regexp"
	"strings"
	"testing"

	connectorreviews "github.com/kamisrini/proofbound/kernel/internal/connector/reviews"
	"github.com/kamisrini/proofbound/kernel/internal/gates"
	"github.com/kamisrini/proofbound/kernel/internal/store"
	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// CLI-INV-98 (docs/plans/signed-reviews-spec.md §1, §5 and §8): after the gate says PASS, `check`
// counts only the rows the gate counted whose bytes are at HEAD, signed by the reviewer's key
// declared with the same public key at the base and at HEAD, by a reviewer independent of the
// change; a review record about the commit deleted or reverted in the range blocks it. Every case
// runs on a fresh clone with a fresh ledger, as the pull-request Action does (CLI-INV-31). Each
// store opens on an ephemeral port (ledger_view_test.go), so this package never contends for the
// embedded database's default port.

// signedFixture is the shared fixture (spec §5): the reviewers' keys are declared in the base
// commit, then the claiming commit x is reviewed with `review seal`, signed by alice.
type signedFixture struct {
	root, base, x, short string
	keyPaths             map[string]string
	keys                 map[string]ed25519.PrivateKey
	rr, ov               string            // the sealed record paths
	sealed               map[string][]byte // every sealed file, by path
}

// fixtureGit runs git in dir as the given author.
func fixtureGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=owner-a", "GIT_AUTHOR_EMAIL=owner-a@example.invalid", "GIT_COMMITTER_NAME=owner-a", "GIT_COMMITTER_EMAIL=owner-a@example.invalid")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func fixtureWrite(t *testing.T, root, rel string, data []byte) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// openFixtureLedger opens a fresh embedded ledger on an ephemeral port. Picking a free port and then
// starting the server on it races with every other process doing the same under parallel load, so a
// start that finds the port taken is retried on a new port, a bounded number of times.
func openFixtureLedger(t *testing.T) *store.Store {
	t.Helper()
	var err error
	for attempt := 0; attempt < 5; attempt++ {
		var ledger *store.Store
		ledger, err = store.Open(context.Background(), store.Config{Root: t.TempDir(), Port: ephemeralPort(t), DatabaseURL: os.Getenv("DATABASE_URL")})
		if err == nil {
			return ledger
		}
		if !portTaken(err) {
			break
		}
	}
	t.Fatal(err)
	return nil
}

// portTaken reports whether a store failed to start because its port was taken, including the race
// where another process binds the ephemeral port between the pick and pg_ctl's start (reported as
// "could not start postgres"). Each retry uses a fresh directory and a fresh port.
func portTaken(err error) bool {
	msg := err.Error()
	return strings.Contains(msg, "already listening on port") || strings.Contains(msg, "address already in use") ||
		strings.Contains(msg, "could not start postgres")
}

// syncFixture is `sync all`'s steps that a review needs: specs, git, reviews.
func syncFixture(t *testing.T, root string, ledger *store.Store) {
	t.Helper()
	ctx := context.Background()
	ids, err := newIDs()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := syncIntentOnStore(ctx, root, "all", ledger, ids); err != nil {
		t.Fatal(err)
	}
	if _, err := syncIntentOnStore(ctx, root, "sdd", ledger, ids); err != nil {
		t.Fatal(err)
	}
	if _, err := syncGit(ctx, root, ledger, ids); err != nil {
		t.Fatal(err)
	}
	if _, err := syncReviewsOnStore(ctx, root, ledger, ids); err != nil {
		t.Fatal(err)
	}
}

// declareFixtureKey creates a key outside any repository; declared names are also committed.
func (f *signedFixture) newKey(t *testing.T, name string) {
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

func (f *signedFixture) pubLine(name string) []byte {
	return []byte(pbwarranty.PubLine(f.keys[name].Public().(ed25519.PublicKey)))
}

func newSignedFixture(t *testing.T) *signedFixture {
	t.Helper()
	ctx := context.Background()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	f := &signedFixture{root: t.TempDir(), keyPaths: map[string]string{}, keys: map[string]ed25519.PrivateKey{}}
	fixtureGit(t, f.root, "init", "-q", "-b", "main")
	fixtureGit(t, f.root, "config", "user.name", "owner-a")
	fixtureGit(t, f.root, "config", "user.email", "owner-a@example.invalid")
	if err := initKit(ctx, f.root, "speckit", "project-owner", io.Discard); err != nil {
		t.Fatal(err)
	}
	for _, hook := range []string{"commit-msg", "prepare-commit-msg"} {
		if err := os.Remove(filepath.Join(f.root, ".git", "hooks", hook)); err != nil {
			t.Fatal(err)
		}
	}
	fixtureWrite(t, f.root, "specs/001-export/spec.md", []byte("# Feature: Export\n\n- **FR-001**: System MUST export reports as CSV.\n- **SC-001**: An export of 10k rows completes in under 2 seconds.\n"))
	fixtureWrite(t, f.root, "specs/001-export/tasks.md", []byte("- [ ] T001 Export CSV\n"))
	// The reviewers' keys are declared at the base; mallory's never is.
	for _, name := range []string{"alice", "owner-a", "project-owner", "mallory", "alice-new", "bob", "carol", "claude", "exporter"} {
		f.newKey(t, name)
	}
	for _, name := range []string{"alice", "owner-a", "project-owner", "bob", "carol", "claude", "exporter"} {
		fixtureWrite(t, f.root, pbwarranty.KeysDir+"/"+name+".pub", f.pubLine(name))
	}
	// olivia is declared with owner-a's key: the author under another name (review F4).
	f.keyPaths["olivia"], f.keys["olivia"] = f.keyPaths["owner-a"], f.keys["owner-a"]
	fixtureWrite(t, f.root, pbwarranty.KeysDir+"/olivia.pub", f.pubLine("owner-a"))
	fixtureGit(t, f.root, "add", "-A")
	fixtureGit(t, f.root, "commit", "-q", "-m", "specify 001-export; declare the reviewers' keys")
	f.base = fixtureGit(t, f.root, "rev-parse", "HEAD")
	fixtureGit(t, f.root, "checkout", "-q", "-b", "feature")
	fixtureWrite(t, f.root, "src/x", []byte("x\n"))
	fixtureGit(t, f.root, "add", "-A")
	fixtureGit(t, f.root, "commit", "-q", "-m", "implement 001-export\n\nIntent: sdd:001-export")
	f.x = fixtureGit(t, f.root, "rev-parse", "HEAD")
	f.short = f.x[:12]

	ledger := openFixtureLedger(t)
	defer func() { _ = ledger.Close() }()
	syncFixture(t, f.root, ledger)
	// Query agreement (§8 N4) before any review: no row, every target counted.
	assertTargetsAgree(t, ledger, f.x)
	t.Setenv("PROOFBOUND_KEY", f.keyPaths["alice"])
	if err := reviewDraft(ctx, f.root, ledger, f.x, io.Discard); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(f.root, ".proofbound", "drafts", f.x)
	raw, err := os.ReadFile(filepath.Join(dir, "draft.json"))
	if err != nil {
		t.Fatal(err)
	}
	var draft map[string]any
	if err := json.Unmarshal(raw, &draft); err != nil {
		t.Fatal(err)
	}
	draft["declared_reviewer"] = "alice"
	for _, r := range draft["reviews"].([]any) {
		for _, o := range r.(map[string]any)["obligations"].([]any) {
			o.(map[string]any)["outcome"] = "VERIFIABLE"
		}
	}
	for _, v := range draft["verdicts"].([]any) {
		for _, o := range v.(map[string]any)["obligations"].([]any) {
			o.(map[string]any)["outcome"] = "SATISFIED"
		}
	}
	edited, err := json.Marshal(draft)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "draft.json"), edited, 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	fresh := func(ctx context.Context, sha string) (draftFile, error) { return ledgerDraft(ctx, ledger, sha) }
	if err := reviewSeal(ctx, f.root, dir, fresh, &out); err != nil || !strings.Contains(out.String(), "signed as alice") {
		t.Fatalf("seal: %v\n%s", err, out.String())
	}
	// From here on the local key is the exporter's, never a reviewer, and declared under one name (a
	// warranty's issuer is its key's one declared name, CLI-INV-129; owner-a's key is also olivia's): the
	// cases run in parallel, so none of them sets the environment.
	t.Setenv("PROOFBOUND_KEY", f.keyPaths["exporter"])
	fixtureGit(t, f.root, "add", "-A")
	fixtureGit(t, f.root, "commit", "-q", "-m", "review "+f.short)
	f.rr = verdictsDir + "RR-" + f.short + "-1.md"
	f.ov = verdictsDir + "OV-" + f.short + "-1.md"
	f.sealed = map[string][]byte{}
	for _, rel := range []string{f.rr, f.rr + ".sig", f.ov, f.ov + ".sig", "gates/ready-" + f.short + ".yaml"} {
		data, err := os.ReadFile(filepath.Join(f.root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("seal did not write %s: %v", rel, err)
		}
		f.sealed[rel] = data
	}
	return f
}

// clone is a fresh clone of the reviewed fixture on its feature branch, with a local main.
func (f *signedFixture) clone(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "clone")
	fixtureGit(t, filepath.Dir(dir), "clone", "-q", "--branch", "feature", f.root, dir)
	fixtureGit(t, dir, "branch", "main", "origin/main")
	// As on a real pull request, origin/HEAD is the default branch, not the feature branch.
	fixtureGit(t, dir, "remote", "set-head", "origin", "main")
	fixtureGit(t, dir, "config", "user.name", "owner-a")
	fixtureGit(t, dir, "config", "user.email", "owner-a@example.invalid")
	return dir
}

func commitAll(t *testing.T, dir, msg string) {
	t.Helper()
	fixtureGit(t, dir, "add", "-A")
	fixtureGit(t, dir, "commit", "-q", "--allow-empty", "-m", msg)
}

// rewrite replaces old/new pairs in a sealed record and recomputes its self-digest, so the result is
// a record the connector accepts (a hand-written record, §8 N7).
func rewrite(t *testing.T, data []byte, pairs ...string) []byte {
	t.Helper()
	s := string(data)
	for i := 0; i+1 < len(pairs); i += 2 {
		if !strings.Contains(s, pairs[i]) {
			t.Fatalf("calibration: the record lacks %q", pairs[i])
		}
		s = strings.ReplaceAll(s, pairs[i], pairs[i+1])
	}
	needle := `"artifact_sha256":"`
	i := strings.LastIndex(s, needle) + len(needle)
	out := []byte(s)
	copy(out[i:i+64], connectorreviews.ArtifactSHA256(out))
	return out
}

func (f *signedFixture) sign(name string, data []byte) []byte {
	return []byte(pbwarranty.SignArtifact(data, f.keys[name]))
}

// checkResult is one fresh-ledger run of `check <base>` and `warranty export x` on dir.
type checkResult struct {
	out    string
	err    error
	export error
}

// signedSlots caps how many cases hold an embedded database at once, so the parallel cases leave
// room for the other packages' embedded databases in a full `go test ./...`.
var signedSlots = make(chan struct{}, 2)

// claimOf is the newest commit in dir claiming sdd:001-export: x, or the case's rebuilt claim.
func claimOf(t *testing.T, dir string) string {
	t.Helper()
	return fixtureGit(t, dir, "log", "-1", "--format=%H", "--grep=^Intent: sdd:001-export$")
}

func (f *signedFixture) check(t *testing.T, dir, base string) checkResult {
	t.Helper()
	signedSlots <- struct{}{}
	defer func() { <-signedSlots }()
	ctx := context.Background()
	x := claimOf(t, dir)
	ledger := openFixtureLedger(t)
	defer func() { _ = ledger.Close() }()
	syncFixture(t, dir, ledger)
	var out bytes.Buffer
	err := checkRange(ctx, dir, ledger, base, false, false, &out)
	// The query-agreement test (§8 N4) runs on every gate fixture: check's targets-and-rows query
	// and the gate select the same targets, and the same satisfied and reviewed counts.
	assertTargetsAgree(t, ledger, x)
	// W-INV-2 amended: export refuses what check blocks, with the same reason. The exporter is
	// owner-a (the fixture's local key), never a reviewer.
	var exported bytes.Buffer
	exportErr := warrantyExport(ctx, dir, ledger, x, filepath.Join(t.TempDir(), "w.json"), "", &exported)
	return checkResult{out: out.String(), err: err, export: exportErr}
}

var readinessCountsRE = regexp.MustCompile(`(\d+) of (\d+) obligations verified SATISFIED; (\d+) of (\d+) requirement reviews VERIFIABLE`)

// assertTargetsAgree fails when reviewTargets and the gate disagree on the target set (§8 N4).
func assertTargetsAgree(t *testing.T, ledger *store.Store, x string) {
	t.Helper()
	ctx := context.Background()
	result, err := gates.Evaluate(ctx, ledger, gates.Definition{Schema: "proofbound.gate.v1", ID: "ready-" + x[:12], Description: "agreement", Expires: "2099-01-01", Mode: "canary", Rule: "intent-delivery-readiness", ScopeCommit: x})
	if err != nil {
		t.Fatal(err)
	}
	targets, err := reviewTargets(ctx, ledger, x)
	if err != nil {
		t.Fatal(err)
	}
	satisfied, reviewed := 0, 0
	for _, tg := range targets {
		if len(tg.verdicts) > 0 {
			satisfied++
		}
		if len(tg.reviews) > 0 {
			reviewed++
		}
	}
	m := readinessCountsRE.FindStringSubmatch(result.Reason)
	want := fmt.Sprintf("%d of %d obligations verified SATISFIED; %d of %d requirement reviews VERIFIABLE", satisfied, len(targets), reviewed, len(targets))
	if m == nil || m[0] != want || len(targets) == 0 {
		t.Fatalf("query disagreement: the gate says %q, check's query %q", result.Reason, want)
	}
}

func wantPass(t *testing.T, r checkResult, label string) {
	t.Helper()
	if r.err != nil || !strings.Contains(r.out, "Proofbound: WARRANTED (1 of 1 claiming commits verified)") || !strings.Contains(r.out, " PASS ") {
		t.Fatalf("%s: want WARRANTED and PASS: %v\n%s", label, r.err, r.out)
	}
	if r.export != nil {
		t.Fatalf("%s: export refused a commit check passes: %v", label, r.export)
	}
}

func wantBlocked(t *testing.T, r checkResult, x, reason string) {
	t.Helper()
	line := "  " + x[:12] + " sdd:001-export BLOCKED  " + reason
	if r.err == nil || !strings.Contains(r.out, "Proofbound: NOT WARRANTED (0 of 1 claiming commits verified)") || !strings.Contains(r.out, line) {
		t.Fatalf("want BLOCKED with %q:\n%s", reason, r.out)
	}
	if r.export == nil || !strings.Contains(r.export.Error(), reason) {
		t.Fatalf("export: want a refusal with %q, got %v", reason, r.export)
	}
}

// TestCheckCountsOnlySignedIndependentReviews is CLI-INV-98's every case (spec §5, §8).
func TestCheckCountsOnlySignedIndependentReviews(t *testing.T) {
	f := newSignedFixture(t)
	x := f.x

	t.Run("PASS: sealed and signed by alice, declared at the base; a branch name as the base", func(t *testing.T) {
		t.Parallel()
		dir := f.clone(t)
		wantPass(t, f.check(t, dir, f.base), "check <base sha>")
		wantPass(t, f.check(t, dir, "main"), "check main")
		if r := f.check(t, dir, "HEAD"); r.err != nil || !strings.Contains(r.out, "Proofbound: NO CLAIMS") {
			t.Fatalf("check HEAD: %v\n%s", r.err, r.out)
		}
	})
	t.Run("neutral control: an unrelated signed RR for another requirement survives", func(t *testing.T) {
		t.Parallel()
		dir := f.clone(t)
		other := verdictsDir + "RR-unrelated-1.md"
		var req struct {
			Requirement struct {
				ArtifactSHA256 string `json:"artifact_sha256"`
			} `json:"requirement"`
		}
		front := strings.SplitN(string(f.sealed[f.rr]), "\n", 3)[1]
		if err := json.Unmarshal([]byte(front), &req); err != nil {
			t.Fatal(err)
		}
		rec := rewrite(t, f.sealed[f.rr], f.rr, other, "RR-"+f.short+"-1", "RR-unrelated-1", req.Requirement.ArtifactSHA256, strings.Repeat("f", 64))
		fixtureWrite(t, dir, other, rec)
		fixtureWrite(t, dir, other+".sig", f.sign("alice", rec))
		commitAll(t, dir, "an unrelated review")
		wantPass(t, f.check(t, dir, f.base), "neutral control")
	})

	cases := []struct {
		name, reason string
		mutate       func(t *testing.T, dir string)
	}{
		{"the OV's .sig deleted", "review not signed: " + f.ov + "; seal it with the reviewer's key", func(t *testing.T, dir string) {
			fixtureGit(t, dir, "rm", "-q", f.ov+".sig")
		}},
		{"the OV's .sig by another key", "review signature does not verify: " + f.ov + " (not by alice's declared key)", func(t *testing.T, dir string) {
			fixtureWrite(t, dir, f.ov+".sig", f.sign("mallory", f.sealed[f.ov]))
		}},
		{"one byte changed after signing", "review signature does not verify: " + f.ov + "; seal the review again", func(t *testing.T, dir string) {
			fixtureWrite(t, dir, f.ov, rewrite(t, f.sealed[f.ov], "written by `proofbound review seal`", "written by `proofbound review seal`!"))
		}},
		{"the RR unsigned while the OV is signed", "review not signed: " + f.rr + ";", func(t *testing.T, dir string) {
			fixtureGit(t, dir, "rm", "-q", f.rr+".sig")
		}},
		{"mallory's key added inside the range", "review key not declared at the base: mallory (added or changed in this range; declare it in an earlier pull request)", func(t *testing.T, dir string) {
			fixtureWrite(t, dir, pbwarranty.KeysDir+"/mallory.pub", f.pubLine("mallory"))
			for _, rel := range []string{f.rr, f.ov} {
				rec := rewrite(t, f.sealed[rel], `"declared_reviewer":"alice"`, `"declared_reviewer":"mallory"`)
				fixtureWrite(t, dir, rel, rec)
				fixtureWrite(t, dir, rel+".sig", f.sign("mallory", rec))
			}
		}},
		{"alice's key replaced inside the range", "review key not declared at the base: alice (added or changed in this range", func(t *testing.T, dir string) {
			fixtureWrite(t, dir, pbwarranty.KeysDir+"/alice.pub", f.pubLine("alice-new"))
			for _, rel := range []string{f.rr, f.ov} {
				fixtureWrite(t, dir, rel+".sig", f.sign("alice-new", f.sealed[rel]))
			}
		}},
		{"alice's key at the base but deleted at HEAD", "review key missing at HEAD: alice (merge or rebase onto the base)", func(t *testing.T, dir string) {
			fixtureGit(t, dir, "rm", "-q", pbwarranty.KeysDir+"/alice.pub")
		}},
		{"an unsigned SATISFIED verdict under a non-OV- name", "review not signed: " + verdictsDir + "approval-" + f.short + ".md", func(t *testing.T, dir string) {
			// The pull request is rebuilt without the sealed review commit, so nothing is deleted in
			// the range: a signed RR, the gate, and the verdict under another name, never signed.
			fixtureGit(t, dir, "reset", "-q", "--hard", x)
			for _, rel := range []string{f.rr, f.rr + ".sig", "gates/ready-" + f.short + ".yaml"} {
				fixtureWrite(t, dir, rel, f.sealed[rel])
			}
			name := verdictsDir + "approval-" + f.short + ".md"
			fixtureWrite(t, dir, name, rewrite(t, f.sealed[f.ov], f.ov, name))
		}},
		{"a verdict file deleted at HEAD", "review record deleted in this range: " + verdictsDir + "OV-" + f.short + "-2.md", func(t *testing.T, dir string) {
			second := rewrite(t, f.sealed[f.ov], "OV-"+f.short+"-1", "OV-"+f.short+"-2", `"status":"ACCEPTABLE"`, `"status":"NEEDS_WORK"`, `"outcome":"SATISFIED"`, `"outcome":"NOT_SATISFIED"`)
			fixtureWrite(t, dir, verdictsDir+"OV-"+f.short+"-2.md", second)
			fixtureWrite(t, dir, verdictsDir+"OV-"+f.short+"-2.md.sig", f.sign("alice", second))
			commitAll(t, dir, "a second reviewer finds a problem")
			fixtureGit(t, dir, "rm", "-q", verdictsDir+"OV-"+f.short+"-2.md", verdictsDir+"OV-"+f.short+"-2.md.sig")
		}},
		{"a verdict file reverted to an older signed revision", "review record reverted in this range: " + f.ov, func(t *testing.T, dir string) {
			worse := rewrite(t, f.sealed[f.ov], `"status":"ACCEPTABLE"`, `"status":"NEEDS_WORK"`, `"outcome":"SATISFIED"`, `"outcome":"NOT_SATISFIED"`)
			fixtureWrite(t, dir, f.ov, worse)
			fixtureWrite(t, dir, f.ov+".sig", f.sign("alice", worse))
			commitAll(t, dir, "alice revises her verdict: NEEDS_WORK")
			fixtureWrite(t, dir, f.ov, f.sealed[f.ov])
			fixtureWrite(t, dir, f.ov+".sig", f.sealed[f.ov+".sig"])
		}},
		{"self-review by a case variant of the spec owner", "review not independent: Project-Owner is a spec owner of this change; a different reviewer must review it, or change the owners pattern in .proofbound/sdd-profile.json", func(t *testing.T, dir string) {
			for _, rel := range []string{f.rr, f.ov} {
				rec := rewrite(t, f.sealed[rel], `"declared_reviewer":"alice"`, `"declared_reviewer":"Project-Owner"`)
				fixtureWrite(t, dir, rel, rec)
				fixtureWrite(t, dir, rel+".sig", f.sign("project-owner", rec))
			}
		}},
		{"two names sharing one key", "review key shared by two names: alice and dave (give each reviewer their own key)", func(t *testing.T, dir string) {
			fixtureWrite(t, dir, pbwarranty.KeysDir+"/dave.pub", f.pubLine("alice"))
		}},
		{"an OV by the commit's author", "review not independent: owner-a is the author of this change; a different reviewer must review it", func(t *testing.T, dir string) {
			for _, rel := range []string{f.rr, f.ov} {
				rec := rewrite(t, f.sealed[rel], `"declared_reviewer":"alice"`, `"declared_reviewer":"owner-a"`)
				fixtureWrite(t, dir, rel, rec)
				fixtureWrite(t, dir, rel+".sig", f.sign("owner-a", rec))
			}
		}},
		{"an OV by the author under another name with the author's key", "review not independent: olivia is the author of this change; a different reviewer must review it", func(t *testing.T, dir string) {
			f.reviewAs(t, dir, x, "olivia")
		}},
		{"a reviewer who is a Co-authored-by of the change", "review not independent: carol is a co-author of this change; a different reviewer must review it", func(t *testing.T, dir string) {
			f.reviewAs(t, dir, f.rebuild(t, dir, "Co-authored-by: Carol <carol@example.invalid>", nil), "carol")
		}},
		{"a reviewer who is an agent named on the change", "review not independent: claude is an agent of this change; a different reviewer must review it", func(t *testing.T, dir string) {
			f.reviewAs(t, dir, f.rebuild(t, dir, "Co-Authored-By: Claude <noreply@anthropic.com>", nil), "claude")
		}},
		{"attack A: bob's later NEEDS_WORK edited to ACCEPTABLE, its .sig kept", "review signature does not verify: " + verdictsDir + "OV-" + f.short + "-2.md; seal the review again", func(t *testing.T, dir string) {
			f.forgeSecondVerdict(t, dir, true, false)
		}},
		{"attack A: bob's later NEEDS_WORK edited to ACCEPTABLE, its .sig dropped", "review not signed: " + verdictsDir + "OV-" + f.short + "-2.md", func(t *testing.T, dir string) {
			f.forgeSecondVerdict(t, dir, false, false)
		}},
		{"attack B: bob's NEEDS_WORK rewritten into a verdict about another commit", "review record rewritten in this range: " + verdictsDir + "OV-" + f.short + "-2.md is no longer a review of this commit", func(t *testing.T, dir string) {
			f.forgeSecondVerdict(t, dir, false, true)
		}},
		{"a sock-puppet key added in the pull request before the claim (export judged from the PR base)", "review key not declared at the base: mallory (added or changed in this range", func(t *testing.T, dir string) {
			x2 := f.rebuild(t, dir, "", func() {
				fixtureWrite(t, dir, pbwarranty.KeysDir+"/mallory.pub", f.pubLine("mallory"))
				commitAll(t, dir, "declare mallory, inside the pull request")
			})
			f.reviewAs(t, dir, x2, "mallory")
			// x2's first parent declares mallory: only the pull request's base tells them apart.
			if got, err := exportBase(context.Background(), dir, x2, ""); err != nil || got != f.base {
				t.Fatalf("export base %s (%v), want the merge-base with the upstream %s", got, err, f.base)
			}
		}},
		{"the upstream branch behind the claim, with the key added at the upstream tip", "review key not declared at the base: mallory (added or changed in this range", func(t *testing.T, dir string) {
			var tip string
			x2 := f.rebuild(t, dir, "", func() {
				fixtureWrite(t, dir, pbwarranty.KeysDir+"/mallory.pub", f.pubLine("mallory"))
				commitAll(t, dir, "declare mallory, pushed to the feature branch")
				tip = fixtureGit(t, dir, "rev-parse", "HEAD")
				fixtureGit(t, dir, "update-ref", "refs/remotes/origin/feature", tip)
			})
			f.reviewAs(t, dir, x2, "mallory")
			if got, err := exportBase(context.Background(), dir, x2, ""); err != nil || got != f.base {
				t.Fatalf("export base %s (%v), want the pull request's base %s, not the upstream tip %s", got, err, f.base, tip)
			}
		}},
		{"a pull request merged with a merge commit, a sock-puppet key added in it before the claim", "review key not declared at the base: mallory (added or changed in this range", func(t *testing.T, dir string) {
			x2 := f.rebuild(t, dir, "", func() {
				fixtureWrite(t, dir, pbwarranty.KeysDir+"/mallory.pub", f.pubLine("mallory"))
				commitAll(t, dir, "declare mallory, inside the pull request")
			})
			f.reviewAs(t, dir, x2, "mallory")
			commitAll(t, dir, "mallory reviews")
			fixtureGit(t, dir, "checkout", "-q", "main")
			fixtureGit(t, dir, "merge", "-q", "--no-ff", "--no-edit", "feature")
			fixtureGit(t, dir, "update-ref", "refs/remotes/origin/main", fixtureGit(t, dir, "rev-parse", "HEAD"))
			if got, err := exportBase(context.Background(), dir, x2, ""); err != nil || got != f.base {
				t.Fatalf("export base after the merge %s (%v), want the merged pull request's base %s", got, err, f.base)
			}
		}},
		{"an evil merge rewrites bob's signed NEEDS_WORK to ACCEPTABLE", "review signature does not verify: " + verdictsDir + "OV-" + f.short + "-2.md; seal the review again", func(t *testing.T, dir string) {
			second := verdictsDir + "OV-" + f.short + "-2.md"
			worse := rewrite(t, f.sealed[f.ov], "OV-"+f.short+"-1", "OV-"+f.short+"-2", `"declared_reviewer":"alice"`, `"declared_reviewer":"bob"`, `"status":"ACCEPTABLE"`, `"status":"NEEDS_WORK"`, `"outcome":"SATISFIED"`, `"outcome":"NOT_SATISFIED"`)
			fixtureGit(t, dir, "checkout", "-q", "-b", "side")
			fixtureWrite(t, dir, "docs/side.md", []byte("side\n"))
			commitAll(t, dir, "an unrelated side branch")
			fixtureGit(t, dir, "checkout", "-q", "feature")
			fixtureWrite(t, dir, second, worse)
			fixtureWrite(t, dir, second+".sig", f.sign("bob", worse))
			commitAll(t, dir, "bob finds a problem")
			fixtureGit(t, dir, "merge", "-q", "--no-commit", "--no-ff", "side")
			fixtureWrite(t, dir, second, rewrite(t, worse, `"status":"NEEDS_WORK"`, `"status":"ACCEPTABLE"`, `"outcome":"NOT_SATISFIED"`, `"outcome":"SATISFIED"`))
			fixtureGit(t, dir, "add", "-A")
			fixtureGit(t, dir, "commit", "-q", "--no-edit")
			if p := strings.Fields(fixtureGit(t, dir, "rev-list", "--parents", "-n", "1", "HEAD")); len(p) != 3 {
				t.Fatalf("calibration: HEAD is not a merge: %v", p)
			}
		}},
	}
	for _, c := range cases {
		t.Run("BLOCKED: "+c.name, func(t *testing.T) {
			t.Parallel()
			dir := f.clone(t)
			c.mutate(t, dir)
			commitAll(t, dir, c.name)
			wantBlocked(t, f.check(t, dir, f.base), claimOf(t, dir), c.reason)
		})
	}
}

// rebuild makes the pull request again from the base: pre (when given) commits first, then the
// claiming commit, its message ending with trailer (when given) and the claim. It returns the claim.
func (f *signedFixture) rebuild(t *testing.T, dir, trailer string, pre func()) string {
	t.Helper()
	fixtureGit(t, dir, "reset", "-q", "--hard", f.base)
	if pre != nil {
		pre()
	}
	fixtureWrite(t, dir, "src/x", []byte("x\n"))
	msg := "implement 001-export\n\n"
	if trailer != "" {
		msg += trailer + "\n"
	}
	fixtureGit(t, dir, "add", "-A")
	fixtureGit(t, dir, "commit", "-q", "-m", msg+"Intent: sdd:001-export")
	return fixtureGit(t, dir, "rev-parse", "HEAD")
}

// reviewAs writes the sealed review of x again, by hand, as name and signed by name's key, with x's
// readiness gate (§8 N7: seal would refuse these reviewers).
func (f *signedFixture) reviewAs(t *testing.T, dir, x, name string) {
	t.Helper()
	for _, rel := range []string{f.rr, f.ov} {
		pairs := []string{`"declared_reviewer":"alice"`, `"declared_reviewer":"` + name + `"`}
		if x != f.x {
			pairs = append(pairs, f.x, x)
		}
		rec := rewrite(t, f.sealed[rel], pairs...)
		fixtureWrite(t, dir, rel, rec)
		fixtureWrite(t, dir, rel+".sig", f.sign(name, rec))
	}
	if x != f.x {
		fixtureWrite(t, dir, "gates/ready-"+x[:12]+".yaml", []byte(fmt.Sprintf(`{"schema":"proofbound.gate.v1","id":"ready-%s","description":"readiness of commit %s","expires":"2099-01-01","mode":"canary","rule":"intent-delivery-readiness","scope_commit":"%s"}`+"\n", x[:12], x[:12], x)))
	}
}

// forgeSecondVerdict is review F1's setup: alice's signed ACCEPTABLE stands, then bob (declared at
// the base) records a signed NEEDS_WORK in a second verdict; the author then edits bob's verdict to
// ACCEPTABLE (keeping or dropping its .sig), or, with elsewhere, rewrites it into a valid verdict
// about another commit.
func (f *signedFixture) forgeSecondVerdict(t *testing.T, dir string, keepSig, elsewhere bool) {
	t.Helper()
	second := verdictsDir + "OV-" + f.short + "-2.md"
	worse := rewrite(t, f.sealed[f.ov], "OV-"+f.short+"-1", "OV-"+f.short+"-2", `"declared_reviewer":"alice"`, `"declared_reviewer":"bob"`, `"status":"ACCEPTABLE"`, `"status":"NEEDS_WORK"`, `"outcome":"SATISFIED"`, `"outcome":"NOT_SATISFIED"`)
	fixtureWrite(t, dir, second, worse)
	fixtureWrite(t, dir, second+".sig", f.sign("bob", worse))
	commitAll(t, dir, "bob finds a problem")
	var forged []byte
	if elsewhere {
		forged = rewrite(t, worse, f.x, f.base)
	} else {
		forged = rewrite(t, worse, `"status":"NEEDS_WORK"`, `"status":"ACCEPTABLE"`, `"outcome":"NOT_SATISFIED"`, `"outcome":"SATISFIED"`)
	}
	fixtureWrite(t, dir, second, forged)
	if !keepSig {
		fixtureGit(t, dir, "rm", "-q", second+".sig")
	}
}

// `warranty export` takes an optional --base (review F3).
func TestParseWarrantyExportBase(t *testing.T) {
	for in, want := range map[string]command{
		"warranty export abc":                         commandWarrantyExport,
		"warranty export abc --base main":             commandWarrantyExport,
		"warranty export abc --base main -o w.json":   commandWarrantyExport,
		"warranty export abc --base":                  commandInvalid,
		"warranty export abc --base main --base main": commandInvalid,
	} {
		if got := parseCommand(strings.Fields(in)); got != want {
			t.Errorf("%q: %v, want %v", in, got, want)
		}
	}
}

// §8 N1's revert rule, from real git histories (review F2): going back from a newer revision is a
// revert, so is a merge that keeps one side's record over a review made on the other (`-s ours`, or a
// conflict resolved back); deleting a record and adding the same bytes back is not, and neither is a
// merge that takes the newer revision.
func TestRecordChangesSeesRevertsAndMerges(t *testing.T) {
	ctx := context.Background()
	const rec = verdictsDir + "OV-r-1.md"
	for _, c := range []struct {
		name string
		do   func(t *testing.T, dir string, put func(string), commit func(string))
		want bool
	}{
		{"a newer revision", func(t *testing.T, dir string, put func(string), commit func(string)) {
			put("v2")
			commit("v2")
		}, false},
		{"back to the older revision", func(t *testing.T, dir string, put func(string), commit func(string)) {
			put("v2")
			commit("v2")
			put("v1")
			commit("back")
		}, true},
		{"deleted and added back unchanged", func(t *testing.T, dir string, put func(string), commit func(string)) {
			fixtureGit(t, dir, "rm", "-q", rec)
			commit("rm")
			put("v1")
			commit("again")
		}, false},
		{"merge -s ours of a branch that revised it", func(t *testing.T, dir string, put func(string), commit func(string)) {
			fixtureGit(t, dir, "checkout", "-q", "-b", "side")
			put("v2")
			commit("v2 on a side branch")
			fixtureGit(t, dir, "checkout", "-q", "main")
			fixtureGit(t, dir, "merge", "-q", "-s", "ours", "--no-edit", "side")
		}, true},
		{"a conflict resolved back to the base's revision", func(t *testing.T, dir string, put func(string), commit func(string)) {
			fixtureGit(t, dir, "checkout", "-q", "-b", "side")
			put("v2")
			commit("v2 on a side branch")
			fixtureGit(t, dir, "checkout", "-q", "main")
			put("v3")
			commit("v3 on main")
			cmd := exec.Command("git", "merge", "-q", "--no-edit", "side")
			cmd.Dir = dir
			_ = cmd.Run() // conflicts
			put("v1")
			commit("resolved back")
		}, true},
		{"a merge that takes the newer revision", func(t *testing.T, dir string, put func(string), commit func(string)) {
			fixtureGit(t, dir, "checkout", "-q", "-b", "side")
			put("v2")
			commit("v2 on a side branch")
			fixtureGit(t, dir, "checkout", "-q", "main")
			fixtureWrite(t, dir, "other", []byte("x\n"))
			commit("unrelated")
			fixtureGit(t, dir, "merge", "-q", "--no-edit", "side")
		}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			fixtureGit(t, dir, "init", "-q", "-b", "main")
			put := func(v string) { fixtureWrite(t, dir, rec, []byte(v+"\n")) }
			commit := func(msg string) { commitAll(t, dir, msg) }
			put("v1")
			commit("v1")
			base := fixtureGit(t, dir, "rev-parse", "HEAD")
			c.do(t, dir, put, commit)
			changed, err := recordChanges(ctx, dir, base, fixtureGit(t, dir, "rev-parse", "HEAD"))
			if err != nil {
				t.Fatal(err)
			}
			at := fixtureGit(t, dir, "rev-parse", "HEAD:"+rec)
			if len(changed) != 1 || changed[0].path != rec {
				t.Fatalf("changed records: %+v", changed)
			}
			if got := changed[0].reverted(at); got != c.want {
				t.Fatalf("reverted=%t, want %t (%+v)", got, c.want, changed[0])
			}
		})
	}
}

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kamisrini/proofbound/kernel/internal/connector/git/gitcmd"
	"github.com/kamisrini/proofbound/kernel/internal/core"
	"github.com/kamisrini/proofbound/kernel/internal/projections"
	"github.com/kamisrini/proofbound/kernel/internal/store"
	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// P-INV-36 end to end (docs/plans/report-week-spec.md §4): `report week` on a Spec Kit tenant whose
// reviews are sealed v2 verdicts. The real `review draft` and `review seal` run on real commits, and
// the ledger is synced after each step, as `sync all` would be run between them: X, its NEEDS_WORK
// review R1, the fix Y, its passing review R2. The report exits 0, lists no findings (a sealed verdict
// carries none) and one red chain: NW, then the commits Y and R2, then the ACCEPTABLE verdict A.
// With NW unsigned (no key declared until R1), the review sections are the same (decision D1: the
// report lists what was recorded, signed or not).
func TestReportWeekReadsSealedV2Verdicts(t *testing.T) {
	signed := reportWeekRun(t, true)
	unsigned := reportWeekRun(t, false)
	if signed != unsigned {
		t.Errorf("the report differs when the reviews are unsigned:\nsigned:\n%s\nunsigned:\n%s", signed, unsigned)
	}
}

// reportWeekRun runs the scenario and returns the report's review sections with every event id and
// seq replaced by its name, after asserting the exact chain line.
func reportWeekRun(t *testing.T, signed bool) string {
	t.Helper()
	ctx := context.Background()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := t.TempDir()
	ffGit(t, root, "owner-a", "init", "-q", "-b", "main")
	ffGit(t, root, "owner-a", "config", "user.name", "owner-a")
	ffGit(t, root, "owner-a", "config", "user.email", "owner-a@example.invalid")
	if err := initKit(ctx, root, "speckit", "project-owner", io.Discard); err != nil {
		t.Fatal(err)
	}
	for _, hook := range []string{"commit-msg", "prepare-commit-msg"} {
		_ = os.Remove(filepath.Join(root, ".git", "hooks", hook))
	}
	fixtureWrite(t, root, "specs/001-a/spec.md", []byte("# Feature: A\n\n- **FR-001**: System MUST print a greeting.\n"))
	fixtureWrite(t, root, "specs/001-a/tasks.md", []byte("- [ ] T001 Greet\n"))
	fixtureWrite(t, root, "specs/001-a/scope.paths", []byte("src/a.sh\n"))
	fixtureWrite(t, root, "src/a.sh", []byte("echo\n"))
	keyPath := filepath.Join(t.TempDir(), "alice-key")
	t.Setenv("PROOFBOUND_KEY", keyPath)
	pub, err := pbwarranty.InitKey(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	declare := func() { fixtureWrite(t, root, pbwarranty.KeysDir+"/alice.pub", []byte(pbwarranty.PubLine(pub))) }
	if signed {
		declare()
	}
	base := ffCommit(t, root, "owner-a", "specify 001-a")

	ledger := openFixtureLedger(t)
	defer func() { _ = ledger.Close() }()
	seal := func(sha string, wantSigned bool) {
		t.Helper()
		fresh := func(ctx context.Context, c string) (draftFile, error) { return ledgerDraft(ctx, ledger, c) }
		cover := func(ctx context.Context, b string) ([]checkLine, error) { return classifiedRange(ctx, root, ledger, b) }
		var out bytes.Buffer
		if err := reviewSealCarry(ctx, root, draftDir(root, sha), nil, fresh, cover, ledgerClarityCarry(root, ledger), &out); err != nil {
			t.Fatalf("seal %s: %v\n%s", sha[:12], err, out.String())
		}
		if strings.Contains(out.String(), "unsigned:") == wantSigned {
			t.Fatalf("seal %s: signed=%t wanted %t:\n%s", sha[:12], !wantSigned, wantSigned, out.String())
		}
	}

	// 1. X claims sdd:001-a.
	fixtureWrite(t, root, "src/a.sh", []byte("echo hello\n"))
	x := ffCommit(t, root, "owner-a", "greet\n\nIntent: sdd:001-a")
	syncFixture(t, root, ledger)
	// 2. Its review: the promise is not kept, so the verdict NW is NEEDS_WORK; committed as R1.
	if out, err := ffDraft(t, root, ledger, x, "", ffDecide("alice", "NOT_SATISFIED", "accept")); err != nil {
		t.Fatalf("draft X: %v\n%s", err, out)
	}
	seal(x, signed)
	if !signed {
		declare() // a review of the whole change must be signed, so the key is declared with R1
	}
	r1 := ffCommit(t, root, "alice", "review "+x[:12])
	syncFixture(t, root, ledger)
	// 3. The fix Y claims the same spec.
	fixtureWrite(t, root, "src/a.sh", []byte("echo hello, world\n"))
	y := ffCommit(t, root, "owner-a", "greet properly\n\nIntent: sdd:001-a")
	syncFixture(t, root, ledger)
	// 4. Its review passes: the verdict A is ACCEPTABLE (a review of the whole change from base, since
	// X did not pass); committed as R2.
	if out, err := ffDraft(t, root, ledger, y, base, ffDecide("alice", "SATISFIED", "accept")); err != nil {
		t.Fatalf("draft Y: %v\n%s", err, out)
	}
	seal(y, true)
	r2 := ffCommit(t, root, "alice", "review "+y[:12])
	syncFixture(t, root, ledger)

	// 5. `report week`, as the command runs it.
	repo, err := gitcmd.New(root)
	if err != nil {
		t.Fatal(err)
	}
	reachable, err := repo.Reachable(ctx)
	if err != nil {
		t.Fatal(err)
	}
	projector := projections.New()
	if err := applyProjection(ctx, projector, ledger); err != nil {
		t.Fatal(err)
	}
	var report bytes.Buffer
	if err := projector.ReportWeek(ctx, ledger, time.Now(), reachable, &report); err != nil {
		t.Fatalf("report week: %v", err)
	}

	// The ids and seqs come from the ledger, by commit SHA and by verdict.
	type proof struct {
		id  string
		seq int64
	}
	commits, verdicts := map[string]proof{}, map[string]proof{}
	if err := ledger.ReadEvents(ctx, store.Filter{}, func(r store.Record) error {
		switch {
		case r.Event.Source == core.SourceGit && r.Event.Kind == core.KindCommitRecorded:
			if _, ok := commits[r.Event.NativeID]; !ok {
				commits[r.Event.NativeID] = proof{r.Event.ID.String(), r.Seq}
			}
		case r.Event.Source == core.SourceReviews && r.Event.Kind == core.KindReviewVerdict:
			var v struct {
				Schema         string `json:"schema"`
				VerdictID      string `json:"verdict_id"`
				Status         string `json:"status"`
				ReviewedCommit string `json:"reviewed_commit"`
			}
			if err := json.Unmarshal(r.Event.Payload, &v); err != nil {
				return err
			}
			if v.Schema != "proofbound.obligation-verdict.v2" || v.VerdictID != r.Event.NativeID {
				return fmt.Errorf("verdict event %s: %+v", r.Event.ID, v)
			}
			verdicts[v.ReviewedCommit+" "+v.Status] = proof{r.Event.ID.String(), r.Seq}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	nw, okNW := verdicts[x+" NEEDS_WORK"]
	a, okA := verdicts[y+" ACCEPTABLE"]
	yEvent, okY := commits[y]
	r2Event, okR2 := commits[r2]
	if !okNW || !okA || !okY || !okR2 || len(verdicts) != 2 {
		t.Fatalf("ledger: verdicts %v, commits %v", verdicts, commits)
	}
	if _, ok := commits[r1]; !ok {
		t.Fatalf("R1 %s is not in the ledger", r1[:12])
	}
	text := report.String()
	chain := fmt.Sprintf("- red_proof=%s red_seq=%d changes=%s,%s next_verdict_proof=%s next_verdict_seq=%d\n", nw.id, nw.seq, yEvent.id, r2Event.id, a.id, a.seq)
	want := "reviews count=0\nred_verdict_chains count=1\n" + chain
	if !strings.HasSuffix(text, want) {
		t.Fatalf("report week (signed=%t) does not end with\n%s\ngot:\n%s", signed, want, text)
	}
	section := text[strings.Index(text, "reviews count="):]
	for name, p := range map[string]proof{"NW": nw, "A": a, "Y": yEvent, "R2": r2Event} {
		section = strings.ReplaceAll(section, p.id, "<"+name+">")
	}
	section = strings.Replace(section, fmt.Sprintf("red_seq=%d ", nw.seq), "red_seq=<NW seq> ", 1)
	section = strings.Replace(section, fmt.Sprintf("next_verdict_seq=%d\n", a.seq), "next_verdict_seq=<A seq>\n", 1)
	return section
}

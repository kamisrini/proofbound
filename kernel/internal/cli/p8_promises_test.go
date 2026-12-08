package cli

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	connectorgit "github.com/kamisrini/proofbound/kernel/internal/connector/git"
	connectorintent "github.com/kamisrini/proofbound/kernel/internal/connector/intent"
	connectorreviews "github.com/kamisrini/proofbound/kernel/internal/connector/reviews"
	"github.com/kamisrini/proofbound/kernel/internal/core"
	"github.com/kamisrini/proofbound/kernel/internal/store"
	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// Living promises (docs/plans/p8-living-promises-spec.md §5; CLI-INV-141..147). Most cases build a
// real git history and the ledger's events by hand with the real commit ids, then run the pure
// promise rule and the git post-pass, so each case can place every verdict and claim exactly.

type p8Fixture struct {
	t      *testing.T
	root   string
	events []promiseEvent
	seq    int64
}

func newP8(t *testing.T) *p8Fixture {
	t.Helper()
	return &p8Fixture{t: t, root: taskRepo(t)}
}

func p8Digest(c string) string { return strings.Repeat(c, 64) }

// commit writes files (an empty body deletes the file) and commits them as dev.
func (f *p8Fixture) commit(msg string, files map[string]string) string {
	f.t.Helper()
	for rel, body := range files {
		if body == "" {
			if err := os.Remove(filepath.Join(f.root, filepath.FromSlash(rel))); err != nil {
				f.t.Fatal(err)
			}
			continue
		}
		uiWrite(f.t, f.root, rel, body)
	}
	return uiCommit(f.t, f.root, "dev", msg)
}

func (f *p8Fixture) add(source core.Source, kind core.Kind, v any) {
	f.seq++
	f.events = append(f.events, ev(f.t, f.seq, source, kind, v))
}

// record puts a commit in the ledger, claiming intents.
func (f *p8Fixture) record(sha string, intents ...string) {
	c := connectorgit.Commit{SHA: sha}
	for _, i := range intents {
		c.IntentRefs = append(c.IntentRefs, connectorgit.IntentRef{Provider: "sdd", RecordID: i})
	}
	f.add(core.SourceGit, core.KindCommitRecorded, c)
}

// req records a requirement revision: id, digest, then obligation id and words pairs.
func (f *p8Fixture) req(id, digest string, pairs ...string) {
	r := connectorintent.Requirement{RequirementID: id, DeclaredOwner: "spec-owner", ArtifactSHA256: digest}
	for i := 0; i+1 < len(pairs); i += 2 {
		r.Obligations = append(r.Obligations, connectorintent.Obligation{ID: pairs[i], Statement: pairs[i+1]})
	}
	f.add(core.SourceIntentSDD, core.KindRequirement, r)
}

// intent records a change intent at path targeting the obligations of one requirement revision.
func (f *p8Fixture) intent(id, path, reqID, digest string, oids ...string) {
	f.add(core.SourceIntentSDD, core.KindChangeIntent, connectorintent.ChangeIntent{IntentID: id, ArtifactPath: path,
		Targets: []connectorintent.Reference{{Source: "intent.sdd", RecordID: reqID, ArtifactSHA256: digest, ObligationIDs: oids}}})
}

// verdict records a v2 verdict of intent on commit: obligation id and outcome pairs.
func (f *p8Fixture) verdict(intent, commit, status, reqID, digest string, pairs ...string) {
	v := connectorreviews.ObligationVerdict{Schema: "proofbound.obligation-verdict.v2", Status: status, DeclaredReviewer: "alice", ReviewedCommit: commit, ChangeIntent: connectorintent.Reference{RecordID: intent}}
	for i := 0; i+1 < len(pairs); i += 2 {
		v.Obligations = append(v.Obligations, connectorreviews.ObligationOutcome{Source: "intent.sdd", RequirementID: reqID, ArtifactSHA256: digest, ObligationID: pairs[i], Outcome: pairs[i+1]})
	}
	f.add(core.SourceReviews, core.KindReviewVerdict, v)
}

func (f *p8Fixture) compute() []promiseChange {
	f.t.Helper()
	ch := computePromises(append([]promiseEvent{}, f.events...))
	fillCodeSince(context.Background(), f.root, "", ch)
	return ch
}

func p8Find(t *testing.T, ch []promiseChange, change, id string) promiseView {
	t.Helper()
	for _, pc := range ch {
		if pc.Change != change {
			continue
		}
		for _, p := range pc.Promises {
			if p.ID == id {
				return p
			}
		}
	}
	t.Fatalf("no promise %s/%s in %+v", change, id, ch)
	return promiseView{}
}

// p8Proven: a base, then A claims CI-a (spec specs/001-a, O-1 and O-2) and changes src/a.go, and its
// review finds both promises kept.
func p8Proven(t *testing.T) (f *p8Fixture, base, a string) {
	t.Helper()
	f = newP8(t)
	base = f.commit("start", map[string]string{"src/a.go": "a1\n", "src/b.go": "b1\n", "specs/001-a/spec.md": "# a\n"})
	f.record(base)
	f.req("REQ-a", p8Digest("1"), "O-1", "one", "O-2", "two")
	f.intent("CI-a", "specs/001-a", "REQ-a", p8Digest("1"), "O-1", "O-2")
	a = f.commit("change a", map[string]string{"src/a.go": "a2\n"})
	f.record(a, "CI-a")
	f.verdict("CI-a", a, "ACCEPTABLE", "REQ-a", p8Digest("1"), "O-1", "SATISFIED", "O-2", "SATISFIED")
	return f, base, a
}

func equalStrings(a, b []string) bool {
	return strings.Join(a, "\x00") == strings.Join(b, "\x00") && len(a) == len(b)
}

// CLI-INV-142: an unclaimed commit changes a proven file: the signal, with that commit, `claims
// nothing`, and the file; the second promise proven at the same R says it shares the code.
func TestCodeSinceChanged(t *testing.T) {
	f, _, a := p8Proven(t)
	if p := p8Find(t, f.compute(), "001-a", "O-1"); p.CodeSinceProof != nil {
		t.Fatalf("a signal before any later change: %+v", p.CodeSinceProof)
	}
	u := f.commit("tidy totals", map[string]string{"src/a.go": "a3\n"})
	f.record(u)
	ch := f.compute()
	p := p8Find(t, ch, "001-a", "O-1")
	cs := p.CodeSinceProof
	if cs == nil || !cs.Changed || cs.ProvedAt != a || cs.Intent != "CI-a" || !equalStrings(cs.ChangedFiles, []string{"src/a.go"}) {
		t.Fatalf("signal = %+v", cs)
	}
	if len(cs.Since) != 1 || cs.Since[0].Commit != u || cs.Since[0].Subject != "tidy totals" || !equalStrings(cs.Since[0].Relations, []string{"claims nothing"}) {
		t.Fatalf("since = %+v", cs.Since)
	}
	if p.State != promiseProven || p.ShownState() != promiseCodeChanged {
		t.Errorf("state %q shown %q: the state must stay PROVEN, the label must change", p.State, p.ShownState())
	}
	if o2 := p8Find(t, ch, "001-a", "O-2").CodeSinceProof; o2 == nil || o2.SameAs != "O-1" || o2.ProvedAt != a {
		t.Errorf("O-2 = %+v, want the same code as O-1", o2)
	}
}

// A change and its exact restore leave nothing: content decides, not history.
func TestCodeSinceRestored(t *testing.T) {
	f, _, _ := p8Proven(t)
	f.record(f.commit("try", map[string]string{"src/a.go": "a3\n"}))
	f.record(f.commit("undo the try", map[string]string{"src/a.go": "a2\n"}))
	if cs := p8Find(t, f.compute(), "001-a", "O-1").CodeSinceProof; cs != nil {
		t.Fatalf("a restored file still signals: %+v", cs)
	}
}

// Decision 1: the proven code is what the change changed, not its area.
func TestCodeSinceOtherAreaFile(t *testing.T) {
	f, _, _ := p8Proven(t)
	f.record(f.commit("elsewhere", map[string]string{"src/c.go": "new\n", "src/b.go": "b2\n"}))
	if cs := p8Find(t, f.compute(), "001-a", "O-1").CodeSinceProof; cs != nil {
		t.Fatalf("a file the change never touched signals: %+v", cs)
	}
}

// Review H1: a change that touched only excluded paths has empty proven code: no comparison, so no
// whole-tree diff can make an unrelated commit signal.
func TestCodeSinceEmptyProvenCode(t *testing.T) {
	f := newP8(t)
	f.record(f.commit("start", map[string]string{"src/b.go": "b1\n"}))
	f.req("REQ-a", p8Digest("1"), "O-1", "one")
	f.intent("CI-a", "specs/001-a", "REQ-a", p8Digest("1"), "O-1")
	a := f.commit("spec and config only", map[string]string{"specs/001-a/spec.md": "# a\n", ".proofbound/tests.json": "{}\n", "docs/verification/verdicts/x.md": "x\n", "gates/g.yaml": "g\n"})
	f.record(a, "CI-a")
	f.verdict("CI-a", a, "ACCEPTABLE", "REQ-a", p8Digest("1"), "O-1", "SATISFIED")
	f.record(f.commit("unrelated", map[string]string{"src/b.go": "b2\n", "specs/001-a/spec.md": "# a, edited\n"}))
	if cs := p8Find(t, f.compute(), "001-a", "O-1").CodeSinceProof; cs != nil {
		t.Fatalf("empty proven code signalled: %+v", cs)
	}
}

// Review H2: R is chosen by history, never by the order reviews were ingested.
func TestCodeSinceOutOfOrderReviews(t *testing.T) {
	f := newP8(t)
	f.record(f.commit("start", map[string]string{"src/a.go": "a1\n", "src/b.go": "b1\n"}))
	f.req("REQ-a", p8Digest("1"), "O-1", "one")
	f.intent("CI-a", "specs/001-a", "REQ-a", p8Digest("1"), "O-1")
	a := f.commit("A", map[string]string{"src/a.go": "a2\n"})
	f.record(a, "CI-a")
	b := f.commit("B", map[string]string{"src/b.go": "b2\n"})
	f.record(b, "CI-a")
	f.verdict("CI-a", b, "ACCEPTABLE", "REQ-a", p8Digest("1"), "O-1", "SATISFIED")
	f.verdict("CI-a", a, "ACCEPTABLE", "REQ-a", p8Digest("1"), "O-1", "SATISFIED") // ingested last
	l := f.commit("later", map[string]string{"src/b.go": "b3\n"})
	f.record(l)
	cs := p8Find(t, f.compute(), "001-a", "O-1").CodeSinceProof
	if cs == nil || cs.ProvedAt != b || !equalStrings(cs.ChangedFiles, []string{"src/b.go"}) {
		t.Fatalf("R must be B, the newest by ancestry: %+v", cs)
	}
	if len(cs.Since) != 1 || cs.Since[0].Commit != l {
		t.Fatalf("since = %+v", cs.Since)
	}
	for _, c := range cs.Since {
		for _, r := range c.Relations {
			if strings.Contains(r, "not reviewed") && (c.Commit == a || c.Commit == b) {
				t.Errorf("a reviewed commit is called unreviewed: %+v", c)
			}
		}
	}
}

// A later claiming commit with no verdict reads `claims this change, not reviewed`; its own SATISFIED
// verdict moves R to it and clears the signal.
func TestCodeSinceClaimedNotReviewed(t *testing.T) {
	f, _, a := p8Proven(t)
	c := f.commit("more", map[string]string{"src/a.go": "a3\n"})
	f.record(c, "CI-a")
	cs := p8Find(t, f.compute(), "001-a", "O-1").CodeSinceProof
	if cs == nil || cs.ProvedAt != a || len(cs.Since) != 1 || cs.Since[0].Commit != c || !equalStrings(cs.Since[0].Relations, []string{"claims this change, not reviewed"}) {
		t.Fatalf("signal = %+v", cs)
	}
	f.verdict("CI-a", c, "ACCEPTABLE", "REQ-a", p8Digest("1"), "O-1", "SATISFIED", "O-2", "SATISFIED")
	if cs := p8Find(t, f.compute(), "001-a", "O-1").CodeSinceProof; cs != nil {
		t.Fatalf("R did not move to the reviewed commit: %+v", cs)
	}
}

// CLI-INV-142 (code review MED-1): a commit since that claims this change and another, reviewed only
// for the other, reads "not reviewed" for this change, and names the other change.
func TestCodeSinceOtherChangeVerdict(t *testing.T) {
	f, _, a := p8Proven(t)
	f.req("REQ-b", p8Digest("2"), "O-1", "b one")
	f.intent("CI-b", "specs/002-b", "REQ-b", p8Digest("2"), "O-1")
	c := f.commit("both", map[string]string{"src/a.go": "a3\n"})
	f.record(c, "CI-a", "CI-b")
	f.verdict("CI-b", c, "ACCEPTABLE", "REQ-b", p8Digest("2"), "O-1", "SATISFIED")
	cs := p8Find(t, f.compute(), "001-a", "O-1").CodeSinceProof
	if cs == nil || cs.ProvedAt != a || len(cs.Since) != 1 {
		t.Fatalf("signal = %+v", cs)
	}
	if got := cs.Since[0].Relations; !equalStrings(got, []string{"claims this change, not reviewed", "claims 002-b"}) {
		t.Errorf("relations = %v", got)
	}
}

// `git revert R` writes the revert line in the body: `reverts <R12>`; a deleted path counts.
func TestCodeSinceRevert(t *testing.T) {
	f := newP8(t)
	f.record(f.commit("start", map[string]string{"src/a.go": "a1\n"}))
	f.req("REQ-a", p8Digest("1"), "O-1", "one")
	f.intent("CI-a", "specs/001-a", "REQ-a", p8Digest("1"), "O-1")
	a := f.commit("change a", map[string]string{"src/a.go": "a2\n", "src/new.go": "n\n"})
	f.record(a, "CI-a")
	f.verdict("CI-a", a, "ACCEPTABLE", "REQ-a", p8Digest("1"), "O-1", "SATISFIED")
	uiGit(t, f.root, "-c", "user.name=dev", "-c", "user.email=dev@example.com", "revert", "--no-edit", a)
	r := uiGit(t, f.root, "rev-parse", "HEAD")
	f.record(r)
	cs := p8Find(t, f.compute(), "001-a", "O-1").CodeSinceProof
	if cs == nil || !equalStrings(cs.ChangedFiles, []string{"src/a.go", "src/new.go"}) || len(cs.Since) != 1 {
		t.Fatalf("signal = %+v", cs)
	}
	if got := cs.Since[0].Relations; !equalStrings(got, []string{"claims nothing", "reverts " + a[:12]}) {
		t.Errorf("relations = %v", got)
	}
}

// Round 2: X's SATISFIED verdict superseded by NOT_SATISFIED makes X no proof commit; W, its ancestor,
// SATISFIED later, is R. Never X.
func TestCodeSinceSupersededVerdict(t *testing.T) {
	f := newP8(t)
	f.record(f.commit("start", map[string]string{"src/w.go": "w1\n"}))
	f.req("REQ-a", p8Digest("1"), "O-1", "one")
	f.intent("CI-a", "specs/001-a", "REQ-a", p8Digest("1"), "O-1")
	w := f.commit("W", map[string]string{"src/w.go": "w2\n"})
	f.record(w, "CI-a")
	x := f.commit("X", map[string]string{"src/w.go": "w3\n", "src/x.go": "x\n"})
	f.record(x, "CI-a")
	f.verdict("CI-a", x, "ACCEPTABLE", "REQ-a", p8Digest("1"), "O-1", "SATISFIED")
	f.verdict("CI-a", x, "NEEDS_WORK", "REQ-a", p8Digest("1"), "O-1", "NOT_SATISFIED")
	f.verdict("CI-a", w, "ACCEPTABLE", "REQ-a", p8Digest("1"), "O-1", "SATISFIED")
	p := p8Find(t, f.compute(), "001-a", "O-1")
	cs := p.CodeSinceProof
	if p.State != promiseProven || cs == nil || cs.ProvedAt != w || !equalStrings(cs.ChangedFiles, []string{"src/w.go"}) {
		t.Fatalf("R must be W: %s %+v", p.State, cs)
	}
	if len(cs.Since) != 1 || cs.Since[0].Commit != x || !equalStrings(cs.Since[0].Relations, []string{"claims this change, reviewed: NEEDS_WORK"}) {
		t.Errorf("since = %+v", cs.Since)
	}
}

// One proof commit missing from the object store is dropped with the note; all missing is the shown
// outcome proof_commit_missing, never an error.
func TestCodeSinceSomeProofMissing(t *testing.T) {
	f, _, a := p8Proven(t)
	ghost := strings.Repeat("d", 40)
	f.verdict("CI-a", ghost, "ACCEPTABLE", "REQ-a", p8Digest("1"), "O-1", "SATISFIED", "O-2", "SATISFIED")
	f.record(f.commit("tidy", map[string]string{"src/a.go": "a3\n"}))
	cs := p8Find(t, f.compute(), "001-a", "O-1").CodeSinceProof
	if cs == nil || cs.ProvedAt != a || !containsString(cs.Notes, noteSomeMissing) {
		t.Fatalf("signal = %+v", cs)
	}

	g := newP8(t)
	g.record(g.commit("start", map[string]string{"src/a.go": "a1\n"}))
	g.req("REQ-a", p8Digest("1"), "O-1", "one")
	g.intent("CI-a", "specs/001-a", "REQ-a", p8Digest("1"), "O-1")
	g.verdict("CI-a", ghost, "ACCEPTABLE", "REQ-a", p8Digest("1"), "O-1", "SATISFIED")
	p := p8Find(t, g.compute(), "001-a", "O-1")
	if cs := p.CodeSinceProof; p.State != promiseProven || cs == nil || !cs.ProofCommitMissing || cs.Changed || p.ShownState() != promiseProven {
		t.Fatalf("all missing: %s %+v", p.State, cs)
	}
}

// A commit since that the ledger lacks reads `not in the record`, never `claims nothing`.
func TestCodeSinceNotInRecord(t *testing.T) {
	f, _, _ := p8Proven(t)
	u := f.commit("not synced yet", map[string]string{"src/a.go": "a3\n"})
	cs := p8Find(t, f.compute(), "001-a", "O-1").CodeSinceProof
	if cs == nil || len(cs.Since) != 1 || cs.Since[0].Commit != u || !equalStrings(cs.Since[0].Relations, []string{"not in the record"}) {
		t.Fatalf("signal = %+v", cs)
	}
}

// A claiming merge contributes no paths; a claiming root commit counts its files against the empty
// tree; a claiming commit that is not an ancestor of R is left out.
func TestCodeSinceMergeAndRoot(t *testing.T) {
	f := newP8(t)
	f.req("REQ-a", p8Digest("1"), "O-1", "one")
	f.intent("CI-a", "specs/001-a", "REQ-a", p8Digest("1"), "O-1")
	c0 := f.commit("root", map[string]string{"src/root.go": "r1\n"})
	f.record(c0, "CI-a")
	uiGit(t, f.root, "checkout", "-q", "-b", "side", c0)
	f.record(f.commit("side", map[string]string{"src/side.go": "s1\n"}))
	uiGit(t, f.root, "checkout", "-q", "main")
	f.record(f.commit("main work", map[string]string{"src/m.go": "m1\n"}))
	uiGit(t, f.root, "-c", "user.name=dev", "-c", "user.email=dev@example.com", "merge", "--no-ff", "-q", "-m", "merge side\n\nIntent: sdd:001-a", "side")
	mg := uiGit(t, f.root, "rev-parse", "HEAD")
	f.record(mg, "CI-a")
	f.verdict("CI-a", mg, "ACCEPTABLE", "REQ-a", p8Digest("1"), "O-1", "SATISFIED")
	// NA claims the change but is not an ancestor of R; merged after R, its file differs at HEAD.
	uiGit(t, f.root, "checkout", "-q", "-b", "na", c0)
	na := f.commit("na", map[string]string{"src/na.go": "n1\n"})
	f.record(na, "CI-a")
	uiGit(t, f.root, "checkout", "-q", "main")
	uiGit(t, f.root, "-c", "user.name=dev", "-c", "user.email=dev@example.com", "merge", "--no-ff", "-q", "-m", "merge na", "na")
	f.record(uiGit(t, f.root, "rev-parse", "HEAD"))
	f.record(f.commit("edit side", map[string]string{"src/side.go": "s2\n"}))
	if cs := p8Find(t, f.compute(), "001-a", "O-1").CodeSinceProof; cs != nil {
		t.Fatalf("the merge's or a non-ancestor's paths counted: %+v", cs)
	}
	u := f.commit("edit root", map[string]string{"src/root.go": "r2\n"})
	f.record(u)
	cs := p8Find(t, f.compute(), "001-a", "O-1").CodeSinceProof
	if cs == nil || cs.ProvedAt != mg || !equalStrings(cs.ChangedFiles, []string{"src/root.go"}) || len(cs.Since) != 1 || cs.Since[0].Commit != u {
		t.Fatalf("the root commit's file did not count: %+v", cs)
	}
}

// The same-words earlier-revision path carries its own R and intent.
func TestCodeSinceSameWords(t *testing.T) {
	f, _, a := p8Proven(t)
	// The spec is edited: a new revision with the same words; the change targets it.
	f.req("REQ-a", p8Digest("2"), "O-1", "one", "O-2", "two")
	f.intent("CI-a", "specs/001-a", "REQ-a", p8Digest("2"), "O-1", "O-2")
	f.record(f.commit("tidy", map[string]string{"src/a.go": "a3\n"}))
	ch := f.compute()
	p := p8Find(t, ch, "001-a", "O-1")
	if p.State != promiseProven || p.CodeSinceProof == nil || p.CodeSinceProof.ProvedAt != a || p.CodeSinceProof.Intent != "CI-a" {
		t.Fatalf("same words: %s %+v", p.State, p.CodeSinceProof)
	}
	if o2 := p8Find(t, ch, "001-a", "O-2").CodeSinceProof; o2 == nil || o2.SameAs != "O-1" {
		t.Errorf("O-2 = %+v", o2)
	}
	// Other words: CHANGED AFTER PROOF, and no code signal (review already says it is not proven).
	f.req("REQ-a", p8Digest("3"), "O-1", "one, reworded", "O-2", "two")
	f.intent("CI-a", "specs/001-a", "REQ-a", p8Digest("3"), "O-1", "O-2")
	if p := p8Find(t, f.compute(), "001-a", "O-1"); p.State != promiseStale || p.CodeSinceProof != nil {
		t.Errorf("reworded: %s %+v", p.State, p.CodeSinceProof)
	}
}

// The Via path carries the slice's intent and R; the parent's row and the slice's give one Now item;
// a commit claiming the slice is `claims this change` on the parent's row.
func TestCodeSinceSlice(t *testing.T) {
	f := newP8(t)
	f.record(f.commit("start", map[string]string{"src/a.go": "a1\n"}))
	f.req("REQ-a", p8Digest("1"), "O-1", "one", "O-2", "two")
	f.intent("CI-p", "specs/001-a", "REQ-a", p8Digest("1"), "O-1", "O-2")
	f.intent("CI-s", "specs/001-a/promises/s1.txt", "REQ-a", p8Digest("1"), "O-1")
	a := f.commit("slice work", map[string]string{"src/a.go": "a2\n"})
	f.record(a, "CI-s")
	f.verdict("CI-s", a, "ACCEPTABLE", "REQ-a", p8Digest("1"), "O-1", "SATISFIED")
	c := f.commit("more slice work", map[string]string{"src/a.go": "a3\n"})
	f.record(c, "CI-s")
	ch := f.compute()
	parent := p8Find(t, ch, "001-a", "O-1")
	slice := p8Find(t, ch, "001-a--s1", "O-1")
	for _, p := range []promiseView{parent, slice} {
		if cs := p.CodeSinceProof; cs == nil || cs.Intent != "CI-s" || cs.ProvedAt != a || len(cs.Since) != 1 || !equalStrings(cs.Since[0].Relations, []string{"claims this change, not reviewed"}) {
			t.Fatalf("%+v: %+v", p, cs)
		}
	}
	if parent.Via != "s1" {
		t.Errorf("parent row Via = %q", parent.Via)
	}
	n := 0
	for _, it := range nowItems(auditReport{}, ch, nil, nil) {
		if it.Kind == "code-changed" {
			n++
			if !strings.HasPrefix(it.Title, "001-a--s1:") {
				t.Errorf("item named %q, want the proving slice", it.Title)
			}
		}
	}
	if n != 1 {
		t.Errorf("%d code-changed items for one (intent, R), want 1", n)
	}
}

// A fix-forward proof includes its covering unit's paths, recovered as the Audit room recovers it;
// with no verifiable record at HEAD the one-commit unit stands in, said.
func TestCodeSinceCovering(t *testing.T) {
	ctx := context.Background()
	ff := newFFFixture(t)
	fixtureWrite(t, ff.root, "src/report.sh", []byte("header\ntotals, tidied\n"))
	u := ffCommit(t, ff.root, "owner-a", "tidy the report")
	ledger := openFixtureLedger(t)
	defer func() { _ = ledger.Close() }()
	syncFixture(t, ff.root, ledger)
	events, err := readPromiseEvents(ctx, ledger)
	if err != nil {
		t.Fatal(err)
	}
	compute := func() []promiseChange {
		ch := computePromises(append([]promiseEvent{}, events...))
		// Only B claims the change here: A's file reaches the proven code only through B's unit.
		for _, pc := range ch {
			if pc.Change == "001-export" && pc.facts != nil {
				var keep []string
				for _, c := range pc.facts.claims[pc.IntentID] {
					if c != ff.a {
						keep = append(keep, c)
					}
				}
				pc.facts.claims[pc.IntentID] = keep
			}
		}
		fillCodeSince(ctx, ff.root, "", ch)
		return ch
	}
	proven := func(ch []promiseChange) *promiseView {
		for _, pc := range ch {
			for i, p := range pc.Promises {
				if pc.Change == "001-export" && p.State == promiseProven {
					return &pc.Promises[i]
				}
			}
		}
		t.Fatalf("no proven promise of 001-export: %+v", ch)
		return nil
	}
	p := proven(compute())
	cs := p.CodeSinceProof
	if cs == nil || cs.ProvedAt != ff.b || !containsString(cs.ChangedFiles, "src/report.sh") || len(cs.Since) != 1 || cs.Since[0].Commit != u {
		t.Fatalf("the covering unit's path did not count: %+v", cs)
	}
	if containsString(cs.Notes, noteNotCovering) {
		t.Errorf("a recoverable unit is said not recoverable: %v", cs.Notes)
	}
	// With no verifiable FIXFWD record for R at HEAD, R's own commit stands in, and the output says so.
	old := codeUnits
	t.Cleanup(func() { codeUnits = old })
	codeUnits = func(context.Context, string, string) map[string]reviewUnit { return map[string]reviewUnit{} }
	if cs := proven(compute()).CodeSinceProof; cs != nil {
		t.Fatalf("without the unit, src/report.sh is not proven code, so no signal: %+v", cs)
	}
	// Change one of B's own files (code review MED-2), so the signal is there and the note must be.
	fixtureWrite(t, ff.root, "src/pricing.sh", []byte("p1\np2\np3, tidied\n"))
	ffCommit(t, ff.root, "owner-a", "tidy pricing")
	cs = proven(compute()).CodeSinceProof
	if cs == nil || !containsString(cs.ChangedFiles, "src/pricing.sh") || containsString(cs.ChangedFiles, "src/report.sh") || !containsString(cs.Notes, noteNotCovering) {
		t.Fatalf("without the unit: %+v", cs)
	}
}

// R not in HEAD's history: the content still compares (proof_not_in_history, no since); a squash that
// leaves the same content gives no signal.
func TestCodeSinceNotInHistory(t *testing.T) {
	f := newP8(t)
	f.record(f.commit("start", map[string]string{"src/a.go": "a1\n"}))
	f.req("REQ-a", p8Digest("1"), "O-1", "one")
	f.intent("CI-a", "specs/001-a", "REQ-a", p8Digest("1"), "O-1")
	uiGit(t, f.root, "checkout", "-q", "-b", "feat")
	a := f.commit("change a", map[string]string{"src/a.go": "a2\n"})
	f.record(a, "CI-a")
	f.verdict("CI-a", a, "ACCEPTABLE", "REQ-a", p8Digest("1"), "O-1", "SATISFIED")
	uiGit(t, f.root, "checkout", "-q", "main")
	cs := p8Find(t, f.compute(), "001-a", "O-1").CodeSinceProof
	if cs == nil || !cs.Changed || !cs.ProofNotInHistory || len(cs.Since) != 0 || cs.ProvedAt != a {
		t.Fatalf("not in history: %+v", cs)
	}
	uiGit(t, f.root, "merge", "--squash", "-q", "feat")
	f.record(f.commit("squash feat", nil))
	if cs := p8Find(t, f.compute(), "001-a", "O-1").CodeSinceProof; cs != nil {
		t.Fatalf("a squash with the reviewed content signals: %+v", cs)
	}
}

// R gone from the object store (a squash-merged branch, then garbage collection): a shown outcome, the
// compute not failed.
func TestCodeSinceCommitMissing(t *testing.T) {
	f := newP8(t)
	f.record(f.commit("start", map[string]string{"src/a.go": "a1\n"}))
	f.req("REQ-a", p8Digest("1"), "O-1", "one")
	f.intent("CI-a", "specs/001-a", "REQ-a", p8Digest("1"), "O-1")
	uiGit(t, f.root, "checkout", "-q", "-b", "gone")
	a := f.commit("change a", map[string]string{"src/a.go": "a2\n"})
	f.record(a, "CI-a")
	f.verdict("CI-a", a, "ACCEPTABLE", "REQ-a", p8Digest("1"), "O-1", "SATISFIED")
	uiGit(t, f.root, "checkout", "-q", "main")
	uiGit(t, f.root, "branch", "-D", "gone")
	uiGit(t, f.root, "reflog", "expire", "--expire=now", "--all")
	uiGit(t, f.root, "gc", "-q", "--prune=now")
	if exec.Command("git", "-C", f.root, "cat-file", "-e", a+"^{commit}").Run() == nil {
		t.Fatal("calibration: the commit is still in the store")
	}
	ch := f.compute()
	p := p8Find(t, ch, "001-a", "O-1")
	if cs := p.CodeSinceProof; p.State != promiseProven || cs == nil || !cs.ProofCommitMissing || cs.Changed {
		t.Fatalf("missing: %s %+v", p.State, cs)
	}
	var out bytes.Buffer
	if err := writePromisesReport(&out, strings.Repeat("0", 40), ch); err != nil || !strings.Contains(out.String(), wordsMissing) {
		t.Errorf("the report does not say so: %v\n%s", err, out.String())
	}
}

// No git command takes a pathspec: a path holding `*` and `[` is matched literally.
func TestCodeSinceLiteralPaths(t *testing.T) {
	f := newP8(t)
	f.record(f.commit("start", map[string]string{"src/aXb.go": "x1\n"}))
	f.req("REQ-a", p8Digest("1"), "O-1", "one")
	f.intent("CI-a", "specs/001-a", "REQ-a", p8Digest("1"), "O-1")
	odd := "src/a*[b].go"
	a := f.commit("odd name", map[string]string{odd: "o1\n"})
	f.record(a, "CI-a")
	f.verdict("CI-a", a, "ACCEPTABLE", "REQ-a", p8Digest("1"), "O-1", "SATISFIED")
	f.record(f.commit("a glob would match this", map[string]string{"src/aXb.go": "x2\n"}))
	if cs := p8Find(t, f.compute(), "001-a", "O-1").CodeSinceProof; cs != nil {
		t.Fatalf("a path was read as a glob: %+v", cs)
	}
	f.record(f.commit("the odd file", map[string]string{odd: "o2\n"}))
	if cs := p8Find(t, f.compute(), "001-a", "O-1").CodeSinceProof; cs == nil || !equalStrings(cs.ChangedFiles, []string{odd}) {
		t.Fatalf("the literal path: %+v", cs)
	}
}

// Review M3: docs stay in the proven code (a README or API promise can break).
func TestCodeSinceDocsKept(t *testing.T) {
	f := newP8(t)
	f.record(f.commit("start", map[string]string{"docs/api.md": "v1\n"}))
	f.req("REQ-a", p8Digest("1"), "O-1", "one")
	f.intent("CI-a", "specs/001-a", "REQ-a", p8Digest("1"), "O-1")
	a := f.commit("document the API", map[string]string{"docs/api.md": "v2\n"})
	f.record(a, "CI-a")
	f.verdict("CI-a", a, "ACCEPTABLE", "REQ-a", p8Digest("1"), "O-1", "SATISFIED")
	f.record(f.commit("docs edit", map[string]string{"docs/api.md": "v3\n"}))
	if cs := p8Find(t, f.compute(), "001-a", "O-1").CodeSinceProof; cs == nil || !equalStrings(cs.ChangedFiles, []string{"docs/api.md"}) {
		t.Fatalf("a proven doc did not count: %+v", cs)
	}
}

// p8OpenStore points the CLI's store at an ephemeral port for this test (never 55432).
func p8OpenStore(t *testing.T) {
	t.Helper()
	port := ephemeralPort(t)
	old := openStore
	t.Cleanup(func() { openStore = old })
	openStore = func(ctx context.Context, root, databaseURL string) (*store.Store, error) {
		return store.Open(ctx, store.Config{Root: stateRoot(root), Port: port, DatabaseURL: databaseURL})
	}
}

// CLI-INV-144: the time rail runs the post-pass in its checkout, at the moment's head.
func TestCodeSinceTimeRail(t *testing.T) {
	if os.Getenv("DATABASE_URL") != "" {
		t.Skip("the time rail needs the embedded database")
	}
	ctx := context.Background()
	f := newSignedFixture(t)
	p8OpenStore(t)
	fixtureWrite(t, f.root, "src/x", []byte("rewritten\n"))
	commitAll(t, f.root, "rewrite x")
	u := fixtureGit(t, f.root, "rev-parse", "HEAD")
	fixtureWrite(t, f.root, "src/x", []byte("x\n"))
	commitAll(t, f.root, "restore x")
	head := fixtureGit(t, f.root, "rev-parse", "HEAD")
	signal := func(at string) *codeSinceProof {
		t.Helper()
		lv, note, err := asOfCompute(ctx, f.root, "", f.base, at)
		if err != nil {
			t.Fatalf("as of %s: %v (%s)", at[:12], err, note)
		}
		return p8Find(t, lv.Promises, "001-export", "O-FR-001").CodeSinceProof
	}
	cs := signal(u)
	if cs == nil || !cs.Changed || cs.ProvedAt != f.x || len(cs.Since) != 1 || cs.Since[0].Commit != u {
		t.Fatalf("at the moment: %+v", cs)
	}
	if cs := signal(head); cs != nil {
		t.Fatalf("at the restoring head: %+v", cs)
	}
}

// p8Promise is a PROVEN promise with the code signal, for the readers of §3.5.
func p8Promise(id, commit string) promiseView {
	r := strings.Repeat("9", 40)
	return promiseView{ID: id, State: promiseProven, Reviewer: "alice", Commits: []string{commit},
		CodeSinceProof: &codeSinceProof{Changed: true, ProvedAt: r, Intent: "CI-a", ChangedFiles: []string{"src/a.go"}, Since: []sinceCommit{{Commit: strings.Repeat("7", 40), Subject: "tidy", Relations: []string{"claims nothing"}}}}}
}

// CLI-INV-144: an agent whose promises are all proven, one with the signal, is told to re-check and
// then hand off for a re-review, never "done".
func TestAgentNextCodeChanged(t *testing.T) {
	c := strings.Repeat("c", 40)
	rep := auditReport{Head: strings.Repeat("h", 40), Controls: []auditControl{{ID: "C1", Evidence: []auditEvidence{{Commit: c, Text: "PASS: sdd:001-a"}}}}}
	plain := p8Promise("O-2", c)
	plain.CodeSinceProof = nil
	promises := []promiseChange{{Change: "001-a", Promises: []promiseView{p8Promise("O-1", c), plain}}}
	next := agentNext(rep, promises, "sdd:001-a").Next
	if len(next) != 1 || next[0].Do != "recheck_then_re_review" || next[0].Command != "proofbound report promises --recheck 001-a" || !strings.Contains(next[0].Why, "O-1") {
		t.Fatalf("next = %+v", next)
	}
	promises[0].Promises[0].CodeSinceProof = nil
	if next := agentNext(rep, promises, "sdd:001-a").Next; len(next) != 1 || next[0].Do != "done" {
		t.Fatalf("control, no signal: %+v", next)
	}
}

// CLI-INV-144: the person's next step names the same re-check.
func TestPersonStepCodeChanged(t *testing.T) {
	c := strings.Repeat("c", 40)
	commits := []stepCommit{{Commit: auditCommit{Commit: c}, State: checkPass}}
	step := nextStep("001-a", commits, []promiseView{p8Promise("O-1", c)}, nil, stepViewer{}, stepPeriod{Base: strings.Repeat("b", 40)})
	if step.Command != "proofbound report promises --recheck 001-a" || !strings.Contains(step.Words, "re-check") || !strings.Contains(step.Link, "p-001-a-O-1") {
		t.Fatalf("step = %+v", step)
	}
	plain := p8Promise("O-1", c)
	plain.CodeSinceProof = nil
	if step := nextStep("001-a", commits, []promiseView{plain}, nil, stepViewer{}, stepPeriod{Base: strings.Repeat("b", 40)}); strings.Contains(step.Command, "--recheck") {
		t.Fatalf("control, no signal: %+v", step)
	}
}

// CLI-INV-144: why a commit is blocked is judged on the state only; the code signal is never a cause.
func TestCausesIgnoreCodeSignal(t *testing.T) {
	c := strings.Repeat("c", 40)
	for _, status := range []string{"ACCEPTABLE", "NEEDS_WORK"} {
		with := causeInput{Commit: c, State: checkBlocked, Reason: "obligation not satisfied", Status: status, Promises: []promiseView{p8Promise("O-1", c), {ID: "O-2", State: promiseUnclaimed}}}
		without := with
		plain := p8Promise("O-1", c)
		plain.CodeSinceProof = nil
		without.Promises = []promiseView{plain, {ID: "O-2", State: promiseUnclaimed}}
		got, want := changeCauses(with), changeCauses(without)
		if len(got) != len(want) {
			t.Fatalf("%s: %+v vs %+v", status, got, want)
		}
		for i := range got {
			if got[i].Kind != want[i].Kind || got[i].Words != want[i].Words || got[i].Command != want[i].Command || strings.Contains(strings.ToLower(got[i].Words), "code changed") {
				t.Errorf("%s: cause %+v, want %+v", status, got[i], want[i])
			}
		}
	}
}

// CLI-INV-144: the Promise map shows the label with its own class, and the fields.
func TestStateClassCodeChanged(t *testing.T) {
	root := taskRepo(t)
	uiCommit(t, root, "a", "start")
	head := uiCommit(t, root, "a", "next")
	s := testUIServer(t, root, auditReport{Schema: auditSchema, Base: head, Head: head, Controls: []auditControl{}, Exceptions: []auditException{}})
	c := strings.Repeat("c", 40)
	rep := auditReport{Schema: auditSchema, Base: head, Head: head, Controls: []auditControl{}, Exceptions: []auditException{}}
	s.compute = func(ctx context.Context, base string) (ledgerView, string, error) {
		return ledgerView{Report: rep, Promises: []promiseChange{{Change: "001-a", IntentID: "CI-a", Owners: []string{}, Promises: []promiseView{p8Promise("O-1", c)}}}}, "", nil
	}
	page := uiRequest(s, "GET", "/promises", "127.0.0.1:4242", "", s.token, "").Body.String()
	if !strings.Contains(page, `<span class="tag tag-codechanged">PROVEN, code changed since</span>`) {
		t.Fatalf("the label has no class of its own:\n%s", page)
	}
	for _, want := range []string{"src/a.go", "claims nothing", "proofbound report promises --recheck 001-a", "tidy"} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %q", want)
		}
	}
}

// CLI-INV-144: "Kept, but the change is blocked" stays for a PROVEN promise, signal or not.
func TestPromiseNotesKeepKept(t *testing.T) {
	c := strings.Repeat("c", 40)
	v := uiView{Report: auditReport{Base: strings.Repeat("b", 40)}, States: map[string]commitStateView{c: {State: checkBlocked, Causes: []blockCause{{Words: "Review asked for changes."}}}}}
	notes := promiseNotes(v, []promiseChange{{Change: "001-a", Promises: []promiseView{p8Promise("O-1", c)}}})
	if n := notes["001-a/O-1"]; !strings.HasPrefix(n.Blocked, "Kept, but the change is blocked") {
		t.Fatalf("notes = %+v", notes)
	}
}

// CLI-INV-144: Now lists one code-changed item per (intent, R), with the re-check command.
func TestNowCodeChanged(t *testing.T) {
	c := strings.Repeat("c", 40)
	shared := p8Promise("O-1", c)
	shared.Via = "s1"
	shared.CodeSinceProof.Intent = "CI-s"
	own := p8Promise("O-2", c)
	own.CodeSinceProof = &codeSinceProof{Changed: true, ProvedAt: strings.Repeat("8", 40), Intent: "CI-p", ChangedFiles: []string{"src/b.go"}, ProofNotInHistory: true}
	same := p8Promise("O-3", c)
	same.CodeSinceProof = &codeSinceProof{Changed: true, ProvedAt: own.CodeSinceProof.ProvedAt, Intent: "CI-p", SameAs: "O-2"}
	sliceRow := p8Promise("O-1", c)
	sliceRow.CodeSinceProof = shared.CodeSinceProof
	changes := []promiseChange{
		{Change: "001-a", IntentID: "CI-p", Promises: []promiseView{shared, own, same}},
		{Change: "001-a--s1", IntentID: "CI-s", Promises: []promiseView{sliceRow}},
	}
	base := strings.Repeat("b", 40)
	var items []nowItem
	for _, it := range nowItems(auditReport{Base: base}, changes, nil, nil) {
		if it.Kind == "code-changed" {
			items = append(items, it)
		}
	}
	if len(items) != 2 {
		t.Fatalf("items = %+v, want one per (intent, R)", items)
	}
	if it := items[0]; it.Command != "proofbound report promises --recheck 001-a" || it.Link != uiLink(base, "/promises", "#", "p-001-a-O-1") || !strings.Contains(it.Why, strings.Repeat("7", 12)) || !strings.Contains(it.Why, "claims nothing") {
		t.Errorf("first item = %+v", it)
	}
	if it := items[1]; !strings.Contains(it.Why, wordsNotInHistory) {
		t.Errorf("second item = %+v", it)
	}
}

// p8ReportRepo is the signed fixture with an unclaimed commit that rewrites the reviewed file, run
// through the real CLI with the store on an ephemeral port.
func p8ReportRepo(t *testing.T) (*signedFixture, string, string) {
	t.Helper()
	if os.Getenv("DATABASE_URL") != "" {
		t.Skip("needs a fresh embedded ledger")
	}
	f := newSignedFixture(t)
	p8OpenStore(t)
	fixtureWrite(t, f.root, "src/x", []byte("rewritten\n"))
	commitAll(t, f.root, "rewrite x")
	u := fixtureGit(t, f.root, "rev-parse", "HEAD")
	old := workingDirectory
	t.Cleanup(func() { workingDirectory = old })
	workingDirectory = func() (string, error) { return f.root, nil }
	return f, u, u
}

// CLI-INV-143: `report promises` syncs, prints every promise with the signal, says it reads HEAD's
// committed tree, and exits 0 whatever it finds.
func TestReportPromisesText(t *testing.T) {
	for _, c := range []struct {
		args []string
		want command
	}{
		{[]string{"report", "promises"}, commandReportPromises},
		{[]string{"report", "promises", "--json"}, commandReportPromises},
		{[]string{"report", "promises", "--recheck", "001-a"}, commandReportPromises},
		{[]string{"report", "promises", "--recheck"}, commandInvalid},
		{[]string{"report", "promises", "--recheck", "-x"}, commandInvalid},
		{[]string{"report", "promises", "extra"}, commandInvalid},
	} {
		if got := parseCommand(c.args); got != c.want {
			t.Errorf("%v = %v, want %v", c.args, got, c.want)
		}
	}
	if !strings.Contains(usage, "proofbound report promises [--json]") || !strings.Contains(usage, "proofbound report promises --recheck <change>") {
		t.Error("the usage text lacks report promises")
	}
	f, u, head := p8ReportRepo(t)
	var out, errb bytes.Buffer
	if code := run(context.Background(), []string{"report", "promises"}, &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s\n%s", code, errb.String(), out.String())
	}
	got := out.String()
	for _, want := range []string{
		"promises at " + head[:12] + " (committed tree; uncommitted edits not counted): 1 changes, 2 promises",
		"PROVEN 2 (2 with code changed since)",
		"O-FR-001  PROVEN, code changed since   proved at " + f.x[:12] + " by alice",
		"changed: src/x",
		"since:   " + u[:12] + " \"rewrite x\" (claims nothing)",
		"next:    proofbound report promises --recheck 001-export",
		"O-SC-001  PROVEN, code changed since   (same code as O-FR-001)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the report lacks %q:\n%s", want, got)
		}
	}
	// A re-check of a change without a TESTS record runs nothing, and says so.
	out.Reset()
	if code := run(context.Background(), []string{"report", "promises", "--recheck", "001-export"}, &out, &errb); code != 0 || !strings.Contains(out.String(), "no TESTS record") || !strings.Contains(out.String(), "nothing runs") {
		t.Errorf("recheck: exit %d\n%s%s", code, out.String(), errb.String())
	}
}

// CLI-INV-143: --json prints the promiseChange list with code_since_proof on each affected promise.
func TestReportPromisesJSON(t *testing.T) {
	f, u, _ := p8ReportRepo(t)
	var out, errb bytes.Buffer
	if code := run(context.Background(), []string{"report", "promises", "--json"}, &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	var got []struct {
		Change   string `json:"change"`
		Promises []struct {
			ID    string          `json:"id"`
			State string          `json:"state"`
			Code  *codeSinceProof `json:"code_since_proof"`
		} `json:"promises"`
	}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out.String())
	}
	if len(got) != 1 || len(got[0].Promises) != 2 {
		t.Fatalf("got %+v", got)
	}
	p := got[0].Promises[0]
	if p.State != promiseProven || p.Code == nil || !p.Code.Changed || p.Code.ProvedAt != f.x || len(p.Code.Since) != 1 || p.Code.Since[0].Commit != u || !equalStrings(p.Code.Since[0].Relations, []string{"claims nothing"}) {
		t.Fatalf("FR-001 = %+v %+v", p, p.Code)
	}
}

// p8RecheckRepo: the base declares tests and the reviewer's key; P adds src/c.sh; A claims CI-a and
// changes src/a.sh at lines 2 and 8 (one part with context) and 18 (another), with a test that
// checks all three; its review is SATISFIED with a signed TESTS record.
func p8RecheckRepo(t *testing.T) (f *p8Fixture, c0, a string) {
	t.Helper()
	key := uiKey(t)
	f = newP8(t)
	lines := make([]string, 20)
	for i := range lines {
		lines[i] = "echo L" + string(rune('A'+i))
	}
	c0 = f.commit("start", map[string]string{
		"src/a.sh":                 strings.Join(lines, "\n") + "\n",
		testsConfigPath:            testsJSON + "\n",
		".proofbound/keys/rev.pub": pbwarranty.PubLine(key.Public().(ed25519.PublicKey)),
	})
	f.record(c0)
	f.record(f.commit("add c", map[string]string{"src/c.sh": "echo c\n"}))
	f.req("REQ-a", p8Digest("1"), "O-1", "one")
	f.intent("CI-a", "specs/001-a", "REQ-a", p8Digest("1"), "O-1")
	lines[1], lines[7], lines[17] = "echo TWO", "echo EIGHT", "echo EIGHTEEN"
	a = f.commit("change a", map[string]string{
		"src/a.sh":   strings.Join(lines, "\n") + "\n",
		"tests/t.sh": "out=$(sh src/a.sh); for w in TWO EIGHT EIGHTEEN; do printf '%s\\n' \"$out\" | grep -qx \"$w\" || exit 1; done\n",
	})
	f.record(a, "CI-a")
	f.verdict("CI-a", a, "ACCEPTABLE", "REQ-a", p8Digest("1"), "O-1", "SATISFIED")
	data, err := testsRecordBytes(a, "rev", testsResult{Declared: true, Run: "sh tests/t.sh", Baseline: testsPass, Whole: testsCaught, Hunks: []testsHunk{}}, key, "2026-12-07T00:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	f.record(f.commit("review a", map[string]string{testsRecordPath(a): string(data)}))
	return f, c0, a
}

// p8Recheck runs the re-check of change at HEAD, counting test runs.
func p8Recheck(t *testing.T, f *p8Fixture, change string) (string, int) {
	t.Helper()
	ran := 0
	old := testsRunner
	t.Cleanup(func() { testsRunner = old })
	testsRunner = func(ctx context.Context, dir, run string, timeout time.Duration) string {
		ran++
		return old(ctx, dir, run, timeout)
	}
	ctx := context.Background()
	head := uiGit(t, f.root, "rev-parse", "HEAD")
	ch := f.compute()
	var out bytes.Buffer
	if err := recheckPromises(ctx, f.root, head, ch, change, &out); err != nil {
		t.Fatalf("recheck: %v\n%s", err, out.String())
	}
	testsRunner = old
	return out.String(), ran
}

func p8Lines(n int, edit map[int]string, insertAfter int, inserted []string) string {
	var lines []string
	for i := 0; i < n; i++ {
		l := "echo L" + string(rune('A'+i))
		switch i + 1 {
		case 2:
			l = "echo TWO"
		case 8:
			l = "echo EIGHT"
		case 18:
			l = "echo EIGHTEEN"
		}
		if e, ok := edit[i+1]; ok {
			l = e
		}
		lines = append(lines, l)
		if i+1 == insertAfter {
			lines = append(lines, inserted...)
		}
	}
	return strings.Join(lines, "\n") + "\n"
}

// CLI-INV-145: the re-check runs the proof's own sweep at HEAD with -U3 parts applied without
// --unidiff-zero, and says plainly when it cannot.
func TestRecheck(t *testing.T) {
	weak := "out=$(sh src/a.sh); for w in TWO EIGHT; do printf '%s\\n' \"$out\" | grep -qx \"$w\" || exit 1; done\n"
	t.Run("still caught, no longer caught, offset, stale context, failing baseline", func(t *testing.T) {
		f, _, a := p8RecheckRepo(t)
		f.record(f.commit("tidy line 13", map[string]string{"src/a.sh": p8Lines(20, map[int]string{13: "echo thirteen"}, 0, nil)}))
		out, ran := p8Recheck(t, f, "001-a")
		for _, want := range []string{"proof " + a[:12] + " of CI-a, for O-1", "unit: the one commit " + a[:12], "baseline at HEAD: pass",
			"src/a.sh lines 1-11: still caught", "src/a.sh lines 15-20: still caught", "the whole change undone: still caught", "this runs HEAD's code"} {
			if !strings.Contains(out, want) {
				t.Errorf("lacks %q:\n%s", want, out)
			}
		}
		// Two hunks within six lines (2 and 8) are one part: two parts, not three.
		if n := strings.Count(out, "src/a.sh lines "); n != 2 {
			t.Errorf("%d parts, want 2:\n%s", n, out)
		}
		if ran != 5 { // baseline, two parts, the whole change, the baseline again
			t.Errorf("%d runs, want 5", ran)
		}
		// A weakened test: the part it no longer checks is no longer caught.
		f.record(f.commit("weaken the test", map[string]string{"tests/t.sh": weak}))
		out, _ = p8Recheck(t, f, "001-a")
		if !strings.Contains(out, "src/a.sh lines 15-20: no longer caught") || !strings.Contains(out, "src/a.sh lines 1-11: still caught") {
			t.Errorf("weakened:\n%s", out)
		}
		// Lines inserted far above a hunk: it applies at an offset and runs.
		f.record(f.commit("insert above", map[string]string{"src/a.sh": p8Lines(20, map[int]string{13: "echo thirteen"}, 13, []string{"echo i1", "echo i2", "echo i3"})}))
		out, _ = p8Recheck(t, f, "001-a")
		if !strings.Contains(out, "src/a.sh lines 15-20: no longer caught") {
			t.Errorf("offset:\n%s", out)
		}
		// An edit inside a hunk's context after R: cannot undo at HEAD, never applied at a stale line.
		f.record(f.commit("edit near 18", map[string]string{"src/a.sh": p8Lines(20, map[int]string{13: "echo thirteen", 16: "echo sixteen"}, 13, []string{"echo i1", "echo i2", "echo i3"})}))
		out, _ = p8Recheck(t, f, "001-a")
		if !strings.Contains(out, "src/a.sh lines 15-20: cannot undo at HEAD (the code has changed here)") || !strings.Contains(out, "src/a.sh lines 1-11: still caught") {
			t.Errorf("stale context:\n%s", out)
		}
		// A failing baseline at HEAD: printed plainly, and no part runs.
		f.record(f.commit("break the tests", map[string]string{"tests/t.sh": "exit 1\n"}))
		out, ran = p8Recheck(t, f, "001-a")
		if !strings.Contains(out, "baseline at HEAD: fail") || strings.Contains(out, "src/a.sh lines") || ran != 1 {
			t.Errorf("failing baseline (%d runs):\n%s", ran, out)
		}
	})
	t.Run("a covering unit", func(t *testing.T) {
		f, c0, a := p8RecheckRepo(t)
		f.record(f.commit("tidy line 13", map[string]string{"src/a.sh": p8Lines(20, map[int]string{13: "echo thirteen"}, 0, nil)}))
		u, err := coveringUnit(context.Background(), f.root, c0, a, nil)
		if err != nil {
			t.Fatal(err)
		}
		u.Paths = append(u.Paths, "src/c.sh")
		old := codeUnits
		t.Cleanup(func() { codeUnits = old })
		codeUnits = func(context.Context, string, string) map[string]reviewUnit { return map[string]reviewUnit{a: u} }
		out, _ := p8Recheck(t, f, "001-a")
		if !strings.Contains(out, "unit: the whole change from "+c0[:12]+" to "+a[:12]) || !strings.Contains(out, "src/c.sh line 1: no longer caught") || !strings.Contains(out, "src/a.sh lines 1-11: still caught") {
			t.Errorf("covering:\n%s", out)
		}
	})
	t.Run("nothing runs", func(t *testing.T) {
		f, _, _ := p8RecheckRepo(t)
		// Nothing changed since the proof.
		if out, ran := p8Recheck(t, f, "001-a"); !strings.Contains(out, "nothing to re-check") || ran != 0 {
			t.Errorf("no signal (%d runs):\n%s", ran, out)
		}
		// No TESTS record.
		f.req("REQ-b", p8Digest("2"), "O-1", "one")
		f.intent("CI-b", "specs/002-b", "REQ-b", p8Digest("2"), "O-1")
		b := f.commit("change b", map[string]string{"src/b.sh": "echo b\n"})
		f.record(b, "CI-b")
		f.verdict("CI-b", b, "ACCEPTABLE", "REQ-b", p8Digest("2"), "O-1", "SATISFIED")
		f.record(f.commit("edit b", map[string]string{"src/b.sh": "echo B\n"}))
		if out, ran := p8Recheck(t, f, "002-b"); !strings.Contains(out, "no TESTS record for "+b[:12]) || !strings.Contains(out, "nothing runs") || ran != 0 {
			t.Errorf("no TESTS record (%d runs):\n%s", ran, out)
		}
		// A missing R.
		f.req("REQ-c", p8Digest("3"), "O-1", "one")
		f.intent("CI-c", "specs/003-c", "REQ-c", p8Digest("3"), "O-1")
		f.verdict("CI-c", strings.Repeat("d", 40), "ACCEPTABLE", "REQ-c", p8Digest("3"), "O-1", "SATISFIED")
		if out, ran := p8Recheck(t, f, "003-c"); !strings.Contains(out, "not in this repository") || !strings.Contains(out, "nothing runs") || ran != 0 {
			t.Errorf("missing R (%d runs):\n%s", ran, out)
		}
		// An R not in HEAD's history.
		f.req("REQ-d", p8Digest("4"), "O-1", "one")
		f.intent("CI-d", "specs/004-d", "REQ-d", p8Digest("4"), "O-1")
		uiGit(t, f.root, "checkout", "-q", "-b", "side")
		d := f.commit("change d", map[string]string{"src/d.sh": "echo d\n"})
		f.record(d, "CI-d")
		f.verdict("CI-d", d, "ACCEPTABLE", "REQ-d", p8Digest("4"), "O-1", "SATISFIED")
		uiGit(t, f.root, "checkout", "-q", "main")
		if out, ran := p8Recheck(t, f, "004-d"); !strings.Contains(out, "not in HEAD's history") || !strings.Contains(out, "nothing runs") || ran != 0 {
			t.Errorf("R not in history (%d runs):\n%s", ran, out)
		}
		// An unknown change is an error.
		var out bytes.Buffer
		if err := recheckPromises(context.Background(), f.root, uiGit(t, f.root, "rev-parse", "HEAD"), f.compute(), "999-none", &out); err == nil {
			t.Error("an unknown change was re-checked")
		}
	})
}

// CLI-INV-146: a claiming commit's paths are read once and kept by SHA across computes (the UI
// server's memo), and promises proven at the same (intent, R) share one result.
func TestCodeSinceCostShared(t *testing.T) {
	ctx := context.Background()
	f, _, a := p8Proven(t)
	memo := &codeMemo{}
	ch := computePromises(append([]promiseEvent{}, f.events...))
	fillCodeSinceMemo(ctx, f.root, "", ch, memo)
	if got, ok := memo.get(a); !ok || !equalStrings(got, []string{"src/a.go"}) {
		t.Fatalf("memo = %v %v", got, ok)
	}
	// A later compute reads A's paths from the memo, not from git: planted paths prove it.
	memo.put(a, []string{"src/b.go"})
	f.record(f.commit("edit b", map[string]string{"src/b.go": "b2\n"}))
	ch = computePromises(append([]promiseEvent{}, f.events...))
	fillCodeSinceMemo(ctx, f.root, "", ch, memo)
	o1, o2 := p8Find(t, ch, "001-a", "O-1").CodeSinceProof, p8Find(t, ch, "001-a", "O-2").CodeSinceProof
	if o1 == nil || !equalStrings(o1.ChangedFiles, []string{"src/b.go"}) {
		t.Fatalf("the memo was not used: %+v", o1)
	}
	if o2 == nil || o2.SameAs != "O-1" {
		t.Fatalf("O-2 = %+v", o2)
	}
}

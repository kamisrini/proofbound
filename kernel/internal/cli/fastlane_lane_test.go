package cli

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	connectorintent "github.com/kamisrini/proofbound/kernel/internal/connector/intent"
	connectorreviews "github.com/kamisrini/proofbound/kernel/internal/connector/reviews"
	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// P9 (docs/plans/p9-fast-lane-spec.md §1, §2, §8): the policy, key roles and an agent's lane, on
// git-only fixtures. Every agent commit below is signed with a real SSH signature by its key, checked
// by git against the keys the repository declares.

const (
	laneClaude  = "Claude <noreply@anthropic.com>"
	laneCodex   = "codex <codex@openai.com>"
	laneCursor  = "Cursor Agent <cursor@cursor.sh>"
	lanePersonA = "alice <alice@example.com>"
	lanePersonB = "bob <bob@example.com>"
)

// lanePolicy is a valid policy: two agents, one verifier.
func lanePolicy(earn, pct int) string {
	return fmt.Sprintf(`{"schema":"proofbound.fast-lane.v1","verifiers":[{"key":"fl-gpt","model_family":"openai","command":["stub"]},{"key":"fl-gemini","model_family":"google","command":["stub2"]}],"agents":[{"key":"ag-claude","model_family":"anthropic"},{"key":"ag-codex","model_family":"openai"}],"workflow":".github/workflows/proofbound-fast-lane.yml","earn_after":%d,"sample_percent":%d}`+"\n", earn, pct)
}

type laneFix struct {
	t    *testing.T
	root string
	keys map[string]ed25519.PrivateKey
	ssh  map[string]string
	n    int
}

// laneKeyNames are the fixture's keys; "stranger" is never declared.
var laneKeyNames = []string{"alice", "bob", "carol", "ag-claude", "ag-codex", "fl-gpt", "fl-gemini", "stranger"}

func newLaneFix(t *testing.T, policy string) *laneFix {
	t.Helper()
	f := &laneFix{t: t, root: t.TempDir(), keys: map[string]ed25519.PrivateKey{}, ssh: map[string]string{}}
	uiGit(t, f.root, "init", "-q", "-b", "main")
	dir := t.TempDir()
	for i, name := range laneKeyNames {
		k := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{byte(60 + i)}, 32))
		f.keys[name] = k
		raw, err := openSSHPrivateKey(k, name)
		if err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		f.ssh[name] = p
		if name != "stranger" {
			uiWrite(t, f.root, pbwarranty.KeysDir+"/"+name+".pub", pbwarranty.PubLine(k.Public().(ed25519.PublicKey)))
		}
	}
	uiWrite(t, f.root, ".github/workflows/proofbound-fast-lane.yml", "name: fast lane\n")
	if policy != "" {
		uiWrite(t, f.root, fastLanePath, policy)
	}
	f.commit(lanePersonA, "", "base")
	return f
}

// commit commits everything as ident ("Name <email>"), SSH-signed by signer's key when set.
func (f *laneFix) commit(ident, signer, msg string) string {
	f.t.Helper()
	name, email, _ := strings.Cut(strings.TrimSuffix(ident, ">"), " <")
	args := []string{"-c", "user.name=" + name, "-c", "user.email=" + email}
	if signer != "" {
		args = append(args, "-c", "gpg.format=ssh", "-c", "user.signingkey="+f.ssh[signer], "-c", "commit.gpgsign=true")
	} else {
		args = append(args, "-c", "commit.gpgsign=false")
	}
	uiGit(f.t, f.root, "add", "-A", "-f")
	uiGit(f.t, f.root, append(args, "commit", "-q", "--no-verify", "--allow-empty", "-m", msg)...)
	return uiGit(f.t, f.root, "rev-parse", "HEAD")
}

// agent is one change by ident, signed by signer.
func (f *laneFix) agent(ident, signer string) string {
	f.n++
	uiWrite(f.t, f.root, fmt.Sprintf("src/f%d.txt", f.n), fmt.Sprintf("%d\n", f.n))
	return f.commit(ident, signer, fmt.Sprintf("change %d", f.n))
}

// laneVerdictBytes is a valid v2 verdict on reviewed by reviewer.
func laneVerdictBytes(t *testing.T, path, reviewed, status, reviewer string) []byte {
	t.Helper()
	outcome := "SATISFIED"
	if status != "ACCEPTABLE" {
		outcome = "NOT_SATISFIED"
	}
	digest := strings.Repeat("b", 64)
	id := strings.TrimSuffix(filepath.Base(path), ".md")
	data, err := sealArtifact(path, func(d string) any {
		return connectorreviews.ObligationVerdict{Schema: "proofbound.obligation-verdict.v2", VerdictID: id, Status: status, DeclaredReviewer: reviewer, ReviewedCommit: reviewed,
			ChangeIntent: connectorintent.Reference{RecordKind: "change_intent", Source: "intent.sdd", RecordID: "CI-lane", ArtifactSHA256: strings.Repeat("a", 64), Relation: "evaluates"},
			Requirements: []connectorintent.Reference{{RecordKind: "requirement", Source: "intent.sdd", RecordID: "REQ-lane", ArtifactSHA256: digest, Relation: "evaluates"}},
			Obligations:  []connectorreviews.ObligationOutcome{{Source: "intent.sdd", RequirementID: "REQ-lane", ArtifactSHA256: digest, ObligationID: "FR-001", Outcome: outcome, EvidenceEventIDs: []string{}, EvidenceRefs: []string{connectorreviews.CommitEvidenceRef(reviewed)}}},
			Findings:     []connectorreviews.Finding{}, ArtifactPath: path, ArtifactSHA256: d}
	}, func(data []byte) error { _, err := connectorreviews.ParseObligationVerdict(path, data); return err }, reviewed, reviewer)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// verdict commits a verdict on reviewed by reviewer, its .sig by signer ("" for none), as a person.
func (f *laneFix) verdict(reviewed, status, reviewer, signer string) string {
	f.t.Helper()
	f.n++
	path := fmt.Sprintf("%sOV-%s-%d.md", verdictsDir, reviewed[:12], f.n)
	data := laneVerdictBytes(f.t, path, reviewed, status, reviewer)
	uiWrite(f.t, f.root, path, string(data))
	if signer != "" {
		uiWrite(f.t, f.root, path+".sig", pbwarranty.SignArtifact(data, f.keys[signer]))
	}
	return f.commit(lanePersonB, "", "review "+reviewed[:12])
}

// keep is a signed ACCEPTABLE review by bob.
func (f *laneFix) keep(reviewed string) string {
	return f.verdict(reviewed, "ACCEPTABLE", "bob", "bob")
}

// seal commits an FL record for x by fl-gpt naming agents, with a real sample signature.
func (f *laneFix) seal(x string, agents ...string) string {
	f.t.Helper()
	key := f.keys["fl-gpt"]
	ids := []string{"REQ-lane#FR-001"}
	sig := ed25519.Sign(key, sampleMessage(agents, "CI-lane", ids))
	str := func(v any) string {
		raw, err := canonicalJSON(v)
		if err != nil {
			f.t.Fatal(err)
		}
		return string(raw)
	}
	p := strings.TrimSpace(uiGit(f.t, f.root, "rev-parse", x+"^1"))
	fields := map[string]any{"schema": fastLaneRecordSchema, "commit": x, "commits": str([]string{x}), "from": p, "base": p, "runs": str(map[string]string{}),
		"workflow": ".github/workflows/proofbound-fast-lane.yml", "workflow_blob": "", "by": "fl-gpt", "at": "2026-12-07T00:00:00Z", "family": "openai", "model": "gpt-5",
		"command": str([]string{"stub"}), "session": "", "records": str(map[string]string{}), "verdicts": str([]string{}), "answers": str(agentReply{Summary: "ok", Overall: "ready", Answers: []agentItem{}}),
		"agents": str(agents), "samples": str([]flSample{{Intent: "CI-lane", Obligations: ids, Signature: hex.EncodeToString(sig)}}), "facts": str([]string{"fact"}),
		"key": pbwarranty.Fingerprint(key.Public().(ed25519.PublicKey))}
	rec, err := signRecord(fields, key)
	if err != nil {
		f.t.Fatal(err)
	}
	uiWrite(f.t, f.root, fastLaneRecordPath(x), string(rec))
	return f.commit(lanePersonA, "", "fast lane "+x[:12])
}

func (f *laneFix) lanes(promises promisesAt) *laneReport {
	f.t.Helper()
	head := uiGit(f.t, f.root, "rev-parse", "HEAD")
	return computeLanesAt(context.Background(), f.root, head, promises)
}

func (f *laneFix) lane(key string) agentLane {
	f.t.Helper()
	rep := f.lanes(nil)
	l := rep.lane(key)
	if l == nil {
		f.t.Fatalf("no lane %s: %+v", key, rep)
	}
	return *l
}

// opened is an open ag-claude lane: two agent changes, each kept by bob.
func (f *laneFix) opened() {
	f.t.Helper()
	for i := 0; i < 2; i++ {
		f.keep(f.agent(laneClaude, "ag-claude"))
	}
	if l := f.lane("ag-claude"); l.State != laneOpen {
		f.t.Fatalf("calibration: the lane did not open: %+v", l)
	}
}

func wantLane(t *testing.T, l agentLane, state, why string) {
	t.Helper()
	if l.State != state || !strings.Contains(l.Why, why) {
		t.Errorf("lane %s: %s %q, want %s containing %q", l.Key, l.State, l.Why, state, why)
	}
}

// CLI-INV-148: off without the file; invalid closes every lane; an agent's version is ignored; an
// unknown family is refused.
func TestFastLanePolicy(t *testing.T) {
	ctx := context.Background()
	t.Run("off without the file", func(t *testing.T) {
		f := newLaneFix(t, "")
		if rep := f.lanes(nil); !rep.Off || len(rep.Lanes) != 0 {
			t.Errorf("no policy: %+v", rep)
		}
	})
	t.Run("invalid closes every lane", func(t *testing.T) {
		f := newLaneFix(t, `{"schema":"proofbound.fast-lane.v1","verifiers":[]}`+"\n")
		rep := f.lanes(nil)
		if rep.Off || !strings.Contains(rep.Problem, "lists no verifier") {
			t.Errorf("invalid policy: %+v", rep)
		}
	})
	t.Run("an agent's version is ignored", func(t *testing.T) {
		f := newLaneFix(t, lanePolicy(2, 10))
		uiWrite(t, f.root, fastLanePath, lanePolicy(5, 10))
		f.commit(laneClaude, "", "agent edits the policy (unsigned, named)")
		p, found, err := fastLanePolicyAt(ctx, f.root, "HEAD")
		if !found || err != nil || p.EarnAfter != 2 {
			t.Errorf("an agent-named edit counted: %+v %v %v", p, found, err)
		}
		uiWrite(t, f.root, fastLanePath, lanePolicy(7, 10))
		f.commit(lanePersonA, "ag-claude", "an ag- signed edit with no marker")
		if p, _, _ := fastLanePolicyAt(ctx, f.root, "HEAD"); p.EarnAfter != 2 {
			t.Errorf("an ag-signed edit counted: %d", p.EarnAfter)
		}
		uiWrite(t, f.root, fastLanePath, lanePolicy(3, 10))
		f.commit(lanePersonA, "", "a person's edit")
		if p, _, _ := fastLanePolicyAt(ctx, f.root, "HEAD"); p.EarnAfter != 3 {
			t.Errorf("a person's edit did not count (neutral control): %d", p.EarnAfter)
		}
	})
	t.Run("refusals", func(t *testing.T) {
		for _, c := range []struct{ name, raw, want string }{
			{"unknown family", strings.Replace(lanePolicy(2, 10), `"model_family":"google"`, `"model_family":"acme"`, 1), "unknown model_family"},
			{"verifier without fl-", strings.Replace(lanePolicy(2, 10), `"key":"fl-gpt"`, `"key":"gpt"`, 1), "must be a key name starting"},
			{"agent without ag-", strings.Replace(lanePolicy(2, 10), `"key":"ag-codex"`, `"key":"codex"`, 1), "must be a key name starting"},
			{"earn_after 1", lanePolicy(1, 10), "earn_after"},
			{"sample 101", lanePolicy(2, 101), "sample_percent"},
			{"lines 1001", strings.Replace(lanePolicy(2, 10), `"earn_after"`, `"max_changed_lines":1001,"earn_after"`, 1), "max_changed_lines"},
			{"unknown field", strings.Replace(lanePolicy(2, 10), `"earn_after"`, `"auto_merge":true,"earn_after"`, 1), "unknown field"},
			{"workflow elsewhere", strings.Replace(lanePolicy(2, 10), ".github/workflows/proofbound-fast-lane.yml", "ci.yml", 1), "workflow"},
		} {
			if _, err := parseFastLanePolicy([]byte(c.raw)); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("%s: %v", c.name, err)
			}
		}
		if p, err := parseFastLanePolicy([]byte(lanePolicy(2, 0))); err != nil || p.SamplePercent != 0 || p.MaxLines != fastLaneDefaultLines {
			t.Errorf("a valid policy (neutral control): %+v %v", p, err)
		}
	})
}

// CLI-INV-156: the model-family table.
func TestModelFamilies(t *testing.T) {
	for model, want := range map[string]string{"claude-opus-4": "anthropic", "gpt-5": "openai", "o3-mini": "openai", "gemini-2.5-pro": "google", "llama-3": "", "claude-x, gpt-5": "", "": ""} {
		if got := modelFamilyOf(model); got != want {
			t.Errorf("%q: %q, want %q", model, got, want)
		}
	}
	for ident, want := range map[string]string{laneClaude: "anthropic", laneCodex: "openai", "Gemini <gemini@google.com>": "google"} {
		if got, ok := markerFamily(ident); !ok || got != want {
			t.Errorf("%q: %q %v", ident, got, ok)
		}
	}
	if fam, ok := markerFamily(laneCursor); !ok || fam != "" {
		t.Errorf("cursor is an agent with no family: %q %v", fam, ok)
	}
}

// CLI-INV-149 (H3): earning needs the ag- key's signature and an agent marker.
func TestLaneAgentBySignature(t *testing.T) {
	ctx := context.Background()
	f := newLaneFix(t, lanePolicy(2, 10))
	for _, c := range []struct{ name, ident, signer, why string }{
		{"unsigned agent commit", laneClaude, "", "not signed by a declared agent key"},
		{"person-signed agent commit", laneClaude, "alice", "not an agent key the policy lists"},
		{"ag-signed, no agent named", lanePersonA, "ag-claude", "names no coding agent"},
		{"undeclared key", laneClaude, "stranger", "not signed by a declared agent key"},
	} {
		x := f.agent(c.ident, c.signer)
		f.keep(x)
		f.keep(x)
		if k, why := laneOfCommit(ctx, f.root, f.lanes(nil), x); k != "" || !strings.Contains(why, c.why) {
			t.Errorf("%s: %q %q", c.name, k, why)
		}
	}
	if l := f.lane("ag-claude"); l.State != laneClosed || l.Kept != 0 {
		t.Errorf("no such commit earns: %+v", l)
	}
	x := f.agent(laneClaude, "ag-claude")
	if k, _ := laneOfCommit(ctx, f.root, f.lanes(nil), x); k != "ag-claude" {
		t.Errorf("signed and named (neutral control): %q", k)
	}
}

// CLI-INV-149: the lane opens on the latest earn_after counting person verdicts, all ACCEPTABLE.
func TestLaneOpens(t *testing.T) {
	f := newLaneFix(t, lanePolicy(2, 10))
	f.keep(f.agent(laneClaude, "ag-claude"))
	wantLane(t, f.lane("ag-claude"), laneClosed, "not yet earned: 1 of 2")
	a := f.agent(laneClaude, "ag-claude")
	f.verdict(a, "ACCEPTABLE", "claude", "") // an agent's own name, unsigned: never earns
	wantLane(t, f.lane("ag-claude"), laneClosed, "not yet earned: 1 of 2")
	f.keep(a)
	wantLane(t, f.lane("ag-claude"), laneOpen, "the last 2 person reviews")
	wantLane(t, f.lane("ag-codex"), laneClosed, "not yet earned: 0 of 2")
}

// CLI-INV-149: each of the five closing events closes the lane.
func TestLaneCloses(t *testing.T) {
	t.Run("a person's NEEDS_WORK", func(t *testing.T) {
		f := newLaneFix(t, lanePolicy(2, 10))
		f.opened()
		f.verdict(f.agent(laneClaude, "ag-claude"), "NEEDS_WORK", "bob", "bob")
		wantLane(t, f.lane("ag-claude"), laneClosed, "is NEEDS_WORK")
	})
	t.Run("a rejection", func(t *testing.T) {
		f := newLaneFix(t, lanePolicy(2, 10))
		f.opened()
		x := f.agent(laneClaude, "ag-claude")
		fields := map[string]any{"schema": areaSchema, "commit": x, "by": "bob", "key": pbwarranty.Fingerprint(f.keys["bob"].Public().(ed25519.PublicKey)), "at": "2026-12-07T00:00:00Z",
			"hunks": `[{"path":"src/x","lines":"1-1","decision":"reject","reason":"outside"}]`}
		rec, err := signRecord(fields, f.keys["bob"])
		if err != nil {
			t.Fatal(err)
		}
		uiWrite(t, f.root, areaRecordPath(x), string(rec))
		f.commit(lanePersonB, "", "area")
		wantLane(t, f.lane("ag-claude"), laneClosed, "rejected a line outside its area")
	})
	t.Run("a disagreeing override", func(t *testing.T) {
		f := newLaneFix(t, lanePolicy(2, 0))
		f.opened()
		x := f.agent(laneClaude, "ag-claude")
		f.seal(x, "ag-claude")
		f.verdict(x, "NEEDS_WORK", "carol", "carol")
		wantLane(t, f.lane("ag-claude"), laneClosed, "overrode the fast-lane review")
	})
	t.Run("a disagreeing spot check", func(t *testing.T) {
		f := newLaneFix(t, lanePolicy(2, 100))
		f.opened()
		x := f.agent(laneClaude, "ag-claude")
		f.seal(x, "ag-claude")
		f.verdict(x, "NEEDS_WORK", "carol", "carol")
		wantLane(t, f.lane("ag-claude"), laneClosed, "a spot check by carol disagreed")
	})
	t.Run("code changed since, through its own unclaimed commit", func(t *testing.T) {
		f := newLaneFix(t, lanePolicy(2, 10))
		f.opened()
		proved := f.agent(laneClaude, "ag-claude")
		f.keep(proved)
		later := f.agent(laneClaude, "ag-claude")
		other := f.agent(laneCodex, "ag-codex")
		promises := func(points ...string) promisesAt {
			return func(context.Context, string) []promiseChange {
				var since []sinceCommit
				for _, c := range points {
					since = append(since, sinceCommit{Commit: c, Relations: []string{"claims nothing"}})
				}
				return []promiseChange{{Change: "001-a", Promises: []promiseView{{ID: "FR-001", State: promiseProven, CodeSinceProof: &codeSinceProof{Changed: true, ProvedAt: proved, Since: since}}}}}
			}
		}
		if l := f.lanes(promises(other)).lane("ag-claude"); l.State != laneOpen {
			t.Errorf("another agent's commit closed it (neutral control): %+v", l)
		}
		wantLane(t, *f.lanes(promises(later)).lane("ag-claude"), laneClosed, "claiming nothing")
	})
	t.Run("another party's revert", func(t *testing.T) {
		f := newLaneFix(t, lanePolicy(2, 10))
		f.opened()
		x := f.agent(laneClaude, "ag-claude")
		uiGit(t, f.root, "-c", "user.name=claude", "-c", "user.email=noreply@anthropic.com", "-c", "gpg.format=ssh", "-c", "user.signingkey="+f.ssh["ag-claude"], "-c", "commit.gpgsign=true", "revert", "--no-edit", x)
		if l := f.lane("ag-claude"); l.State != laneOpen {
			t.Errorf("its own revert closed it (neutral control): %+v", l)
		}
		uiGit(t, f.root, "reset", "-q", "--hard", "HEAD^")
		uiGit(t, f.root, "-c", "user.name=alice", "-c", "user.email=alice@example.com", "-c", "commit.gpgsign=false", "revert", "--no-edit", x)
		wantLane(t, f.lane("ag-claude"), laneClosed, "reverts "+x[:12])
	})
}

// CLI-INV-149: two unchecked spot checks pause an open lane; a person's check resumes it.
func TestLanePaused(t *testing.T) {
	f := newLaneFix(t, lanePolicy(2, 100))
	f.opened()
	x1 := f.agent(laneClaude, "ag-claude")
	f.seal(x1, "ag-claude")
	wantLane(t, f.lane("ag-claude"), laneOpen, "")
	x2 := f.agent(laneClaude, "ag-claude")
	f.seal(x2, "ag-claude")
	wantLane(t, f.lane("ag-claude"), lanePaused, "2 spot checks")
	f.verdict(x1, "ACCEPTABLE", "carol", "carol")
	l := f.lane("ag-claude")
	wantLane(t, l, laneOpen, "")
	if l.SpotChecked != 1 || l.Unchecked != 1 || l.FastLane != 2 {
		t.Errorf("counts: %+v", l)
	}
}

// CLI-INV-149: a closed lane reopens only on fresh verdicts.
func TestLaneReopens(t *testing.T) {
	f := newLaneFix(t, lanePolicy(2, 10))
	f.opened()
	f.verdict(f.agent(laneClaude, "ag-claude"), "NEEDS_WORK", "bob", "bob")
	wantLane(t, f.lane("ag-claude"), laneClosed, "0 so far")
	f.keep(f.agent(laneClaude, "ag-claude"))
	wantLane(t, f.lane("ag-claude"), laneClosed, "1 so far")
	f.keep(f.agent(laneClaude, "ag-claude"))
	wantLane(t, f.lane("ag-claude"), laneOpen, "since it closed")
}

// H5: a NEEDS_WORK verdict committed on a side branch and deleted before the merge still closes the
// lane: the branch's net effect on the verdicts is nothing, so only --full-history sees it.
func TestLaneHistoryDeletedVerdict(t *testing.T) {
	f := newLaneFix(t, lanePolicy(2, 10))
	f.opened()
	x := f.agent(laneClaude, "ag-claude")
	uiGit(t, f.root, "checkout", "-q", "-b", "side")
	f.verdict(x, "NEEDS_WORK", "bob", "bob")
	uiGit(t, f.root, "rm", "-q", "-r", verdictsDir+"OV-"+x[:12]+"-*")
	f.commit(lanePersonB, "", "drop the review")
	uiGit(t, f.root, "checkout", "-q", "main")
	uiWrite(t, f.root, "README.md", "main moves on\n")
	f.commit(lanePersonA, "", "main moves on, so the merge is a real merge")
	uiGit(t, f.root, "-c", "user.name=bob", "-c", "user.email=bob@example.com", "-c", "commit.gpgsign=false", "merge", "-q", "--no-ff", "--no-edit", "side")
	if out := uiGit(t, f.root, "ls-files", verdictsDir+"OV-"+x[:12]+"-*"); out != "" {
		t.Fatalf("calibration: the deleted verdict is at HEAD: %s", out)
	}
	wantLane(t, f.lane("ag-claude"), laneClosed, "is NEEDS_WORK")
}

// M6: an older ACCEPTABLE verdict ingested after a newer NEEDS_WORK does not reopen the lane.
func TestLaneOrderConsecutive(t *testing.T) {
	f := newLaneFix(t, lanePolicy(2, 10))
	a1 := f.agent(laneClaude, "ag-claude")
	a2 := f.agent(laneClaude, "ag-claude")
	a3 := f.agent(laneClaude, "ag-claude")
	f.keep(a1)
	f.verdict(a3, "NEEDS_WORK", "bob", "bob")
	f.keep(a2)
	wantLane(t, f.lane("ag-claude"), laneClosed, "is NEEDS_WORK")
	f.keep(f.agent(laneClaude, "ag-claude"))
	f.keep(f.agent(laneClaude, "ag-claude"))
	wantLane(t, f.lane("ag-claude"), laneOpen, "since it closed") // fresh verdicts do (neutral control)
}

// Code review H3: a closing event is dated by when it comes into history too. A late NEEDS_WORK on an
// older agent commit closes a lane whose newer commits were kept before it landed; two fresh kept
// reviews reopen it (neutral control).
func TestLaneLateEvent(t *testing.T) {
	f := newLaneFix(t, lanePolicy(2, 10))
	a0 := f.agent(laneClaude, "ag-claude")
	a1 := f.agent(laneClaude, "ag-claude")
	a2 := f.agent(laneClaude, "ag-claude")
	f.keep(a1)
	f.keep(a2)
	wantLane(t, f.lane("ag-claude"), laneOpen, "were kept")
	f.verdict(a0, "NEEDS_WORK", "bob", "bob")
	wantLane(t, f.lane("ag-claude"), laneClosed, "is NEEDS_WORK")
	f.keep(f.agent(laneClaude, "ag-claude"))
	f.keep(f.agent(laneClaude, "ag-claude"))
	wantLane(t, f.lane("ag-claude"), laneOpen, "since it closed")
}

// Code review M2: a spec owner's ACCEPTABLE never earns a lane, as rowReason never counts it; another
// owner leaves bob's reviews earning (neutral control).
func TestLaneSpecOwnerNeverEarns(t *testing.T) {
	f := newLaneFix(t, lanePolicy(2, 10))
	f.keep(f.agent(laneClaude, "ag-claude"))
	f.keep(f.agent(laneClaude, "ag-claude"))
	head := uiGit(t, f.root, "rev-parse", "HEAD")
	owned := computeLanesAt(context.Background(), f.root, head, nil, func(string) []string { return []string{"bob"} })
	wantLane(t, *owned.lane("ag-claude"), laneClosed, "not yet earned: 0 of 2")
	other := computeLanesAt(context.Background(), f.root, head, nil, func(string) []string { return []string{"carol"} })
	wantLane(t, *other.lane("ag-claude"), laneOpen, "were kept")
}

// H-b: a person's NEEDS_WORK on an unsigned agent-named commit closes its family's lanes; a marker
// with no family closes every lane; an ag-signed commit with no marker still closes its own lane.
func TestLaneClosedByUnattributed(t *testing.T) {
	open2 := func(t *testing.T) *laneFix {
		f := newLaneFix(t, lanePolicy(2, 10))
		f.opened()
		f.keep(f.agent(laneCodex, "ag-codex"))
		f.keep(f.agent(laneCodex, "ag-codex"))
		return f
	}
	t.Run("claude-named, unsigned", func(t *testing.T) {
		f := open2(t)
		f.verdict(f.agent(laneClaude, ""), "NEEDS_WORK", "bob", "bob")
		wantLane(t, f.lane("ag-claude"), laneClosed, "NEEDS_WORK")
		wantLane(t, f.lane("ag-codex"), laneOpen, "")
	})
	t.Run("cursor-named, unsigned", func(t *testing.T) {
		f := open2(t)
		f.verdict(f.agent(laneCursor, ""), "NEEDS_WORK", "bob", "bob")
		wantLane(t, f.lane("ag-claude"), laneClosed, "NEEDS_WORK")
		wantLane(t, f.lane("ag-codex"), laneClosed, "NEEDS_WORK")
	})
	t.Run("ag-signed, no marker", func(t *testing.T) {
		f := open2(t)
		f.verdict(f.agent(lanePersonA, "ag-codex"), "NEEDS_WORK", "bob", "bob")
		wantLane(t, f.lane("ag-codex"), laneClosed, "NEEDS_WORK")
		wantLane(t, f.lane("ag-claude"), laneOpen, "")
	})
	t.Run("a person's own commit", func(t *testing.T) {
		f := open2(t)
		f.verdict(f.agent(lanePersonA, ""), "NEEDS_WORK", "bob", "bob")
		wantLane(t, f.lane("ag-claude"), laneOpen, "")
		wantLane(t, f.lane("ag-codex"), laneOpen, "")
	})
}

// M-b: a deleted verdict with a valid .sig counts either way; an unverifiable NEEDS_WORK closes; an
// unverifiable ACCEPTABLE never earns.
func TestHistoricalVerdictVerify(t *testing.T) {
	t.Run("deleted, signed, ACCEPTABLE earns", func(t *testing.T) {
		f := newLaneFix(t, lanePolicy(2, 10))
		a := f.agent(laneClaude, "ag-claude")
		f.keep(a)
		uiGit(t, f.root, "rm", "-q", "-r", verdictsDir)
		f.commit(lanePersonB, "", "drop")
		f.keep(f.agent(laneClaude, "ag-claude"))
		wantLane(t, f.lane("ag-claude"), laneOpen, "")
	})
	t.Run("unverifiable ACCEPTABLE never earns", func(t *testing.T) {
		f := newLaneFix(t, lanePolicy(2, 10))
		f.verdict(f.agent(laneClaude, "ag-claude"), "ACCEPTABLE", "bob", "")
		f.verdict(f.agent(laneClaude, "ag-claude"), "ACCEPTABLE", "bob", "carol")
		f.verdict(f.agent(laneClaude, "ag-claude"), "ACCEPTABLE", "mallory", "stranger")
		wantLane(t, f.lane("ag-claude"), laneClosed, "0 of 2")
	})
	t.Run("unverifiable NEEDS_WORK closes", func(t *testing.T) {
		f := newLaneFix(t, lanePolicy(2, 10))
		f.opened()
		f.verdict(f.agent(laneClaude, "ag-claude"), "NEEDS_WORK", "bob", "")
		wantLane(t, f.lane("ag-claude"), laneClosed, "cannot be checked")
	})
	t.Run("deleted, signed, NEEDS_WORK closes", func(t *testing.T) {
		f := newLaneFix(t, lanePolicy(2, 10))
		f.opened()
		f.verdict(f.agent(laneClaude, "ag-claude"), "NEEDS_WORK", "bob", "bob")
		uiGit(t, f.root, "rm", "-q", "-r", verdictsDir)
		f.commit(lanePersonB, "", "drop")
		wantLane(t, f.lane("ag-claude"), laneClosed, "NEEDS_WORK")
	})
}

// M-f: an ag-signed trust-input edit with no marker is not a person's version.
func TestPersonVersionSkipsAgentSigned(t *testing.T) {
	ctx := context.Background()
	f := newLaneFix(t, lanePolicy(2, 10))
	uiWrite(t, f.root, testsConfigPath, `{"schema":"proofbound.tests.v1","run":"true","paths":["tests/"]}`+"\n")
	person := f.commit(lanePersonA, "", "a person declares tests")
	uiWrite(t, f.root, testsConfigPath, `{"schema":"proofbound.tests.v1","run":"false","paths":["tests/"]}`+"\n")
	agent := f.commit(lanePersonA, "ag-claude", "no marker, signed by an agent key")
	raw, found, setter := fastLanePersonVersionAt(ctx, f.root, "HEAD", testsConfigPath)
	if !found || !strings.Contains(string(raw), `"run":"true"`) || setter != agent {
		t.Errorf("person version: %q %v %s", raw, found, setter)
	}
	uiWrite(t, f.root, testsConfigPath, `{"schema":"proofbound.tests.v1","run":"false","paths":["tests/"]}`+"\n")
	f.commit(lanePersonA, "fl-gpt", "signed by a verifier key")
	if raw, _, _ := fastLanePersonVersionAt(ctx, f.root, "HEAD", testsConfigPath); !strings.Contains(string(raw), `"run":"true"`) {
		t.Errorf("an fl-signed edit counted: %q", raw)
	}
	uiWrite(t, f.root, testsConfigPath, `{"schema":"proofbound.tests.v1","run":"make","paths":["tests/"]}`+"\n")
	f.commit(lanePersonA, "alice", "a person signs it")
	if raw, _, _ := fastLanePersonVersionAt(ctx, f.root, "HEAD", testsConfigPath); !strings.Contains(string(raw), `"run":"make"`) {
		t.Errorf("a person's signed edit did not count (neutral control): %q", raw)
	}
	_ = person
}

// M2: a closing event after S flags each of the agent's fast-lane verdicts since the lane opened.
func TestClosedLaterFlags(t *testing.T) {
	f := newLaneFix(t, lanePolicy(2, 0))
	f.opened()
	x := f.agent(laneClaude, "ag-claude")
	f.seal(x, "ag-claude")
	for _, s := range f.lanes(nil).lane("ag-claude").Seals {
		if s.Flagged {
			t.Fatalf("flagged before any closing event: %+v", s)
		}
	}
	f.verdict(f.agent(laneClaude, "ag-claude"), "NEEDS_WORK", "bob", "bob")
	l := f.lanes(nil).lane("ag-claude")
	if len(l.Seals) != 1 || !l.Seals[0].Flagged || l.Seals[0].Commit != x {
		t.Errorf("not flagged: %+v", l.Seals)
	}
	bench := fastLaneBench(context.Background(), f.root, f.lanes(nil), func(p string, kv ...string) string { return p + "?" + strings.Join(kv, "&") })
	if len(bench) != 1 || !strings.Contains(bench[0].Flag, "sealed by a lane since closed") || bench[0].Override == "" {
		t.Errorf("bench: %+v", bench)
	}
}

// M1, H-d: the selection is the verifier's deterministic signature over the work, never a commit id.
func TestSpotCheckSample(t *testing.T) {
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{9}, 32))
	pub := key.Public().(ed25519.PublicKey)
	selected := 0
	for i := 0; i < 1000; i++ {
		if sampleSelected(ed25519.Sign(key, sampleMessage([]string{"ag-claude"}, fmt.Sprintf("CI-%04d", i), []string{"REQ#FR-001"})), 10) {
			selected++
		}
	}
	if selected < 70 || selected > 130 {
		t.Errorf("10%% selected %d of 1000", selected)
	}
	sig := ed25519.Sign(key, sampleMessage([]string{"ag-claude"}, "CI-x", []string{"R#2", "R#1"}))
	if again := ed25519.Sign(key, sampleMessage([]string{"ag-claude"}, "CI-x", []string{"R#1", "R#2"})); !bytes.Equal(sig, again) {
		t.Error("the same work selected differently")
	}
	for i := 0; i < 50; i++ {
		s := ed25519.Sign(key, sampleMessage([]string{"ag-claude"}, fmt.Sprintf("CI-%d", i), nil))
		if sampleSelected(s, 0) || !sampleSelected(s, 100) {
			t.Errorf("0%% or 100%% wrong for %d", i)
		}
	}
	fields := func(sig []byte) map[string]string {
		return map[string]string{"agents": `["ag-claude"]`, "samples": fmt.Sprintf(`[{"intent":"CI-x","obligations":["R#1","R#2"],"signature":"%x"}]`, sig)}
	}
	if err := sampleSelectedFields(fields(sig), pub, 100); err != nil {
		t.Errorf("a valid sample at 100: %v", err)
	}
	if err := sampleSelectedFields(fields(sig), pub, 0); err != errNotSelected {
		t.Errorf("a valid sample at 0: %v", err)
	}
	forged := append([]byte{}, sig...)
	forged[0] ^= 0xff
	if err := sampleSelectedFields(fields(forged), pub, 100); err == nil || !strings.Contains(err.Error(), "does not verify") {
		t.Errorf("a forged sample: %v", err)
	}
	// Amending the unit's commits (H-d): the commit id is not in the message, so a lane fixture whose
	// agent commit is amended gets the same selection.
	f := newLaneFix(t, lanePolicy(2, 37))
	x := f.agent(laneClaude, "ag-claude")
	f.seal(x, "ag-claude")
	before := f.lanes(nil).lane("ag-claude").Seals[0].Selected
	uiGit(t, f.root, "reset", "-q", "--hard", x+"^")
	uiWrite(t, f.root, "src/amended.txt", "a\n")
	y := f.commit(laneClaude, "ag-claude", "change, amended")
	f.seal(y, "ag-claude")
	if after := f.lanes(nil).lane("ag-claude").Seals[0].Selected; after != before {
		t.Errorf("amending changed the selection: %v then %v", before, after)
	}
}

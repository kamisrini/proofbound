package projections

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	connectorintent "github.com/kamisrini/proofbound/kernel/internal/connector/intent"
	connectorreviews "github.com/kamisrini/proofbound/kernel/internal/connector/reviews"
	"github.com/kamisrini/proofbound/kernel/internal/core"
	"github.com/kamisrini/proofbound/kernel/internal/store"
)

func TestRenderWeekReport_ProofAndSupersededFixture(t *testing.T) {
	var output bytes.Buffer
	report := weekReport{
		commits:  []commitReportRow{{sha: "deadbeef", subject: "old", files: 2, decisions: []string{"VD-example-abc123"}, eventID: "01ARZ3NDEKTSV4RRFFQ69G5FAV", superseded: true}},
		checks:   []checkReportRow{{runID: "check-1", exitCode: 0, durationMS: 42, eventID: "01ARZ3NDEKTSV4RRFFQ69G5FAW"}},
		sessions: []sessionReportRow{{sessionID: "session-1", messages: 3, tools: 4, files: 1, coverage: 0.75, eventID: "01ARZ3NDEKTSV4RRFFQ69G5FAX"}},
	}
	start := time.Date(2026, 8, 19, 0, 0, 0, 0, time.UTC)
	if err := renderWeekReport(&output, start, start.Add(7*24*time.Hour), report); err != nil {
		t.Fatal(err)
	}
	text := output.String()
	for _, want := range []string{
		"commits count=1",
		"checks count=1",
		"sessions count=1",
		"deadbeef old [superseded] files=2 decisions=VD-example-abc123 proof=01ARZ3NDEKTSV4RRFFQ69G5FAV",
		"check-1 pass duration_ms=42 proof=01ARZ3NDEKTSV4RRFFQ69G5FAW",
		"session-1 messages=3 tool_calls=4 files_written=1 coverage=0.750 proof=01ARZ3NDEKTSV4RRFFQ69G5FAX",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("report missing %q:\n%s", want, text)
		}
	}
}

func TestRenderGitHubReport_StatesMissingFailedAndStaleExplicitly(t *testing.T) {
	now := time.Date(2026, 8, 26, 12, 0, 0, 0, time.UTC)
	rows := []githubReportRow{
		{repository: "github/docs", commitSHA: "a", freshness: now.Add(-48 * time.Hour), deployments: []string{"production:observed"}, deployed: true, proofs: []string{"deploy-proof/2"}},
		{repository: "github/docs", commitSHA: "b", freshness: now.Add(-time.Hour), workflows: []string{"CI:failed"}, tested: true, proofs: []string{"workflow-proof/1"}},
		{repository: "github/docs", commitSHA: "c", freshness: now.Add(-time.Hour), proofs: []string{"commit-proof/3"}},
	}
	var output bytes.Buffer
	if err := renderGitHubReport(&output, now, rows); err != nil {
		t.Fatal(err)
	}
	text := output.String()
	for _, want := range []string{
		"github_deliveries count=3",
		"commit=a tested=missing deployed=production:observed freshness=stale proof=deploy-proof/2",
		"commit=b tested=CI:failed deployed=missing freshness=fresh proof=workflow-proof/1",
		"commit=c tested=missing deployed=missing freshness=fresh proof=commit-proof/3",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("report missing %q:\n%s", want, text)
		}
	}
}

func TestWorkflowState(t *testing.T) {
	for _, tc := range []struct {
		status, conclusion, want string
	}{
		{"completed", "success", "passed"},
		{"completed", "failure", "failed"},
		{"in_progress", "", "running"},
	} {
		if got := workflowState(tc.status, tc.conclusion); got != tc.want {
			t.Errorf("workflowState(%q,%q)=%q want %q", tc.status, tc.conclusion, got, tc.want)
		}
	}
}

// v2VerdictFixture is a v2 obligation verdict with the real field set, as `review seal` writes it.
func v2VerdictFixture() connectorreviews.ObligationVerdict {
	commit := strings.Repeat("a", 40)
	req := connectorintent.Reference{RecordKind: "requirement", Source: "intent.sdd", RecordID: "BR-greet-abcdef", ArtifactSHA256: strings.Repeat("b", 64), Relation: "evaluates"}
	return connectorreviews.ObligationVerdict{
		Schema: "proofbound.obligation-verdict.v2", VerdictID: "OV-aaaaaaaaaaaa-1", Status: "NEEDS_WORK", DeclaredReviewer: "alice", ReviewedCommit: commit,
		ChangeIntent: connectorintent.Reference{RecordKind: "change_intent", Source: "intent.sdd", RecordID: "CI-greet-abcdef", ArtifactSHA256: strings.Repeat("c", 64), Relation: "evaluates"},
		Requirements: []connectorintent.Reference{req},
		Obligations: []connectorreviews.ObligationOutcome{{Source: "intent.sdd", RequirementID: req.RecordID, ArtifactSHA256: req.ArtifactSHA256, ObligationID: "O-A", Outcome: "NOT_SATISFIED",
			EvidenceEventIDs: []string{}, EvidenceRefs: []string{connectorreviews.CommitEvidenceRef(commit)}}},
		Findings:     []connectorreviews.Finding{},
		ArtifactPath: "docs/verification/verdicts/OV-aaaaaaaaaaaa-1.md", ArtifactSHA256: strings.Repeat("e", 64),
	}
}

func reviewTestEvent(t *testing.T, nativeID string, payload any) core.Event {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	return core.Event{Source: core.SourceReviews, Kind: core.KindReviewVerdict, NativeID: nativeID, Payload: raw}
}

func v1VerdictFixture(status string) reviewPayload {
	v := reviewPayload{Schema: "vera.verdict.v1", VerdictID: "verdict-1", Status: status, ReviewedCommit: strings.Repeat("d", 40), Findings: []reviewFinding{}, ArtifactPath: "docs/verification/verdicts/v.md", ArtifactSHA: strings.Repeat("f", 64)}
	if status == "NEEDS_WORK" {
		v.Findings = []reviewFinding{{FindingID: "F1", Severity: "HIGH"}}
	}
	return v
}

// reduceEnvelope runs reduceObligationVerdict with no database (a nil transaction): every check
// checkV2Envelope holds comes before the first query, so an envelope violation returns its own error,
// and a verdict that passes the envelope reaches the absent database, which is reported as such.
func reduceEnvelope(v connectorreviews.ObligationVerdict, nativeID string) (err error) {
	reached := errors.New("passed the envelope and reached the database")
	defer func() {
		if recover() != nil {
			err = reached
		}
	}()
	e := core.Event{Source: core.SourceReviews, Kind: core.KindReviewVerdict, NativeID: nativeID}
	err = reduceObligationVerdict(context.Background(), nil, store.Record{Seq: 7, Event: e}, v)
	if err != nil && strings.Contains(err.Error(), "store is closed") {
		return reached
	}
	return err
}

// P-INV-36: verdictMarker reads v1 and v2 verdicts by their schema.
func TestVerdictMarker(t *testing.T) {
	for _, status := range []string{"ACCEPTABLE", "NEEDS_WORK"} {
		v1 := v1VerdictFixture(status)
		got, commit, err := verdictMarker(reviewTestEvent(t, v1.VerdictID, v1))
		if err != nil || got != status || commit != v1.ReviewedCommit {
			t.Errorf("v1 %s: %q %q %v", status, got, commit, err)
		}
		v2 := v2VerdictFixture()
		v2.Status = status
		if status == "ACCEPTABLE" {
			v2.Obligations[0].Outcome = "SATISFIED"
		}
		got, commit, err = verdictMarker(reviewTestEvent(t, v2.VerdictID, v2))
		if err != nil || got != status || commit != v2.ReviewedCommit {
			t.Errorf("v2 %s: %q %q %v", status, got, commit, err)
		}
	}
	// v2 is decoded strictly, as the reducer decodes it: an unknown field is an error.
	raw, _ := json.Marshal(v2VerdictFixture())
	extra := core.Event{Source: core.SourceReviews, Kind: core.KindReviewVerdict, NativeID: "OV-aaaaaaaaaaaa-1", Payload: append(raw[:len(raw)-1:len(raw)-1], []byte(`,"signed":true}`)...)}
	if _, _, err := verdictMarker(extra); err == nil || !strings.Contains(err.Error(), `unknown field "signed"`) {
		t.Errorf("v2 with an unknown field: %v", err)
	}
	// Any other schema fails closed, naming it (P-INV-10).
	if _, _, err := verdictMarker(reviewTestEvent(t, "x", map[string]any{"schema": "proofbound.obligation-verdict.v9"})); err == nil || !strings.Contains(err.Error(), `unknown schema "proofbound.obligation-verdict.v9"`) {
		t.Errorf("unknown schema: %v", err)
	}
}

// P-INV-36 and P-INV-10: one case per database-free check, through both callers of checkV2Envelope,
// with the reducer's error texts unchanged. verdictMarker dispatches on the schema before the
// envelope, so a wrong v2 schema reaches it as an unknown schema.
func TestCheckV2EnvelopeBothCallers(t *testing.T) {
	const (
		envelope = "invalid v2 verdict envelope"
		source   = "v2 verdict change intent source is invalid"
		outcome  = "v2 verdict outcome is invalid"
		accepted = "ACCEPTABLE v2 verdict contains non-satisfied outcome"
	)
	for _, tc := range []struct {
		name, want, markerWant string
		mutate                 func(*connectorreviews.ObligationVerdict)
	}{
		{"schema", envelope, `unknown schema "proofbound.obligation-verdict.v1"`, func(v *connectorreviews.ObligationVerdict) { v.Schema = "proofbound.obligation-verdict.v1" }},
		{"verdict id is not the native id", envelope, "", func(v *connectorreviews.ObligationVerdict) { v.VerdictID = "OV-other-1" }},
		{"reviewed commit", envelope, "", func(v *connectorreviews.ObligationVerdict) { v.ReviewedCommit = "not-a-commit" }},
		{"status", envelope, "", func(v *connectorreviews.ObligationVerdict) { v.Status = "MAYBE" }},
		{"reviewer", envelope, "", func(v *connectorreviews.ObligationVerdict) { v.DeclaredReviewer = "" }},
		{"artifact digest", envelope, "", func(v *connectorreviews.ObligationVerdict) { v.ArtifactSHA256 = "not-a-digest" }},
		{"change intent source", source, "", func(v *connectorreviews.ObligationVerdict) { v.ChangeIntent.Source = "sdd" }},
		{"outcome", outcome, "", func(v *connectorreviews.ObligationVerdict) { v.Obligations[0].Outcome = "MAYBE" }},
		{"acceptable with a non-satisfied outcome", accepted, "", func(v *connectorreviews.ObligationVerdict) { v.Status = "ACCEPTABLE" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := v2VerdictFixture()
			nativeID := v.VerdictID
			tc.mutate(&v)
			if err := reduceEnvelope(v, nativeID); err == nil || err.Error() != tc.want {
				t.Errorf("reducer: %v, want %q", err, tc.want)
			}
			markerWant := tc.markerWant
			if markerWant == "" {
				markerWant = tc.want
			}
			if _, _, err := verdictMarker(reviewTestEvent(t, nativeID, v)); err == nil || !strings.Contains(err.Error(), markerWant) {
				t.Errorf("verdictMarker: %v, want %q", err, markerWant)
			}
		})
	}
	// The unmutated fixture passes the envelope in both callers.
	v := v2VerdictFixture()
	if err := reduceEnvelope(v, v.VerdictID); err == nil || !strings.Contains(err.Error(), "reached the database") {
		t.Errorf("a valid verdict did not pass the reducer's envelope: %v", err)
	}
	if _, _, err := verdictMarker(reviewTestEvent(t, v.VerdictID, v)); err != nil {
		t.Errorf("a valid verdict did not pass verdictMarker: %v", err)
	}
}

// P-INV-36 rule 3, the neutral control: a v1-only ledger (one NEEDS_WORK, one commit, one ACCEPTABLE)
// renders the bytes captured before v2 verdicts were read.
func TestRedVerdictChains_V1Golden(t *testing.T) {
	start := time.Date(2026, 8, 19, 0, 0, 0, 0, time.UTC)
	end := start.Add(7 * 24 * time.Hour)
	at := start.Add(time.Hour)
	id := func(s string) core.EventID {
		e, err := core.ParseEventID(s)
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	nw, ok := v1VerdictFixture("NEEDS_WORK"), v1VerdictFixture("ACCEPTABLE")
	ok.VerdictID = "verdict-2"
	commit, _ := json.Marshal(map[string]any{"sha": strings.Repeat("e", 40), "subject": "fix"})
	records := []store.Record{
		{Seq: 11, Event: reviewTestEvent(t, nw.VerdictID, nw)},
		{Seq: 12, Event: core.Event{Source: core.SourceGit, Kind: core.KindCommitRecorded, NativeID: strings.Repeat("e", 40), Payload: commit}},
		{Seq: 13, Event: reviewTestEvent(t, ok.VerdictID, ok)},
	}
	for i, s := range []string{"01ARZ3NDEKTSV4RRFFQ69G5FB1", "01ARZ3NDEKTSV4RRFFQ69G5FB2", "01ARZ3NDEKTSV4RRFFQ69G5FB3"} {
		records[i].Event.ID, records[i].Event.OccurredAt = id(s), at
	}
	var markers []chainMarker
	for _, r := range records {
		var err error
		if markers, err = appendChainMarker(markers, r, start, end); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	if err := renderWeekReport(&out, start, end, weekReport{chains: redVerdictChains(markers)}); err != nil {
		t.Fatal(err)
	}
	// Captured from the v1-only reader before verdictMarker existed.
	const golden = "week 2026-08-19 to 2026-08-26\n" +
		"commits count=0\n" +
		"checks count=0\n" +
		"sessions count=0\n" +
		"reviews count=0\n" +
		"red_verdict_chains count=1\n" +
		"- red_proof=01ARZ3NDEKTSV4RRFFQ69G5FB1 red_seq=11 changes=01ARZ3NDEKTSV4RRFFQ69G5FB2 next_verdict_proof=01ARZ3NDEKTSV4RRFFQ69G5FB3 next_verdict_seq=13\n"
	if out.String() != golden {
		t.Errorf("v1 output moved:\n%q\nwant\n%q", out.String(), golden)
	}
}

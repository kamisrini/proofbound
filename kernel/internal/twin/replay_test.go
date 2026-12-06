package twin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kamisrini/proofbound/kernel/internal/core"
	"github.com/kamisrini/proofbound/kernel/internal/projections"
	"github.com/kamisrini/proofbound/kernel/internal/store"
)

func TestReplayBoundsAndOrdersStream(t *testing.T) {
	s := testStore(t)
	appendEvent(t, s, 1)
	appendEvent(t, s, 2)
	before := eventSeqs(t, s)
	baseline := projections.Snapshot{Tables: map[string][]string{"x": {"base"}}}
	var got []int64
	result, err := Replay(context.Background(), s, Request{ThroughSeq: 1, Candidate: []Candidate{{Seq: 3, Event: event(3)}}}, baseline, func(_ context.Context, records []store.Record) (projections.Snapshot, error) {
		for _, r := range records {
			got = append(got, r.Seq)
		}
		return baseline, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Verdict != VerdictPreserved || len(got) != 2 || got[0] != 1 || got[1] != 3 {
		t.Fatalf("got result=%+v stream=%v", result, got)
	}
	if after := eventSeqs(t, s); !reflect.DeepEqual(before, after) {
		t.Fatalf("replay changed production ledger: before=%v after=%v", before, after)
	}
}

func TestReplayIsDeterministic(t *testing.T) {
	s := testStore(t)
	appendEvent(t, s, 1)
	b := projections.Snapshot{Tables: map[string][]string{"x": {"base"}}}
	project := func(_ context.Context, _ []store.Record) (projections.Snapshot, error) { return b, nil }
	a, err := Replay(context.Background(), s, Request{ThroughSeq: 1}, b, project)
	if err != nil {
		t.Fatal(err)
	}
	c, err := Replay(context.Background(), s, Request{ThroughSeq: 1}, b, project)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, c) {
		t.Fatalf("not deterministic: %+v vs %+v", a, c)
	}
	if a.Proof.Schema != "vera.replay.v1" || a.Proof.SourceDigest == "" || a.Proof.BaselineSnapshotDigest == "" {
		t.Fatalf("missing replay proof: %+v", a.Proof)
	}
}

func TestReplayProofBindsPayloadBytes(t *testing.T) {
	s := testStore(t)
	a := event(1)
	b := a
	b.Payload = json.RawMessage(`{"seq":2}`)
	resultA, err := Replay(context.Background(), s, Request{ThroughSeq: 0, Candidate: []Candidate{{Seq: 1, Event: a}}}, projections.Snapshot{}, func(context.Context, []store.Record) (projections.Snapshot, error) {
		return projections.Snapshot{}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	resultB, err := Replay(context.Background(), s, Request{ThroughSeq: 0, Candidate: []Candidate{{Seq: 1, Event: b}}}, projections.Snapshot{}, func(context.Context, []store.Record) (projections.Snapshot, error) {
		return projections.Snapshot{}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if resultA.Proof.CandidateDigest == resultB.Proof.CandidateDigest {
		t.Fatalf("payload mutation did not change proof: %q", resultA.Proof.CandidateDigest)
	}
}

func TestReplayProofCoversEveryRegisteredEventPair(t *testing.T) {
	pairs := []struct {
		source core.Source
		kind   core.Kind
	}{
		{core.SourceGit, core.KindCommitRecorded},
		{core.SourceChecks, core.KindCheckRun},
		{core.SourceSessions, core.KindSessionObserved},
		{core.SourceReviews, core.KindReviewVerdict},
		{core.SourceReviews, core.KindRequirementReview},
		{core.SourceGitHub, core.KindGitHubWorkflow},
		{core.SourceGitHub, core.KindGitHubDeployment},
		{core.SourceIntentRecords, core.KindBusinessDecision},
		{core.SourceIntentRecords, core.KindRequirement},
		{core.SourceIntentRecords, core.KindChangeIntent},
		{core.SourceIntentSpecdir, core.KindBusinessDecision},
		{core.SourceIntentSpecdir, core.KindRequirement},
		{core.SourceIntentSpecdir, core.KindChangeIntent},
		{core.SourceIntentSDD, core.KindRequirement},
		{core.SourceIntentSDD, core.KindChangeIntent},
	}
	candidates := make([]Candidate, 0, len(pairs))
	for i, pair := range pairs {
		payload := json.RawMessage(fmt.Sprintf(`{"pair":%d}`, i))
		digest := sha256.Sum256(payload)
		candidates = append(candidates, Candidate{Seq: int64(i + 1), Event: core.Event{
			ID: core.EventID{byte(i + 1)}, Source: pair.source, NativeID: fmt.Sprintf("pair-%d", i),
			Kind: pair.kind, OccurredAt: time.Unix(int64(i+1), 0), RecordedAt: time.Unix(int64(i+1), 0),
			Payload: payload, ContentSHA: hex.EncodeToString(digest[:]), ConnectorVersion: "route-proof/1",
		}})
	}
	var seen []string
	result, err := Replay(context.Background(), testStore(t), Request{ThroughSeq: 0, Candidate: candidates}, projections.Snapshot{}, func(_ context.Context, records []store.Record) (projections.Snapshot, error) {
		for _, record := range records {
			seen = append(seen, string(record.Event.Source)+"/"+string(record.Event.Kind))
		}
		return projections.Snapshot{}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(seen) != len(pairs) || result.CandidateEvents != len(pairs) || result.Proof.Schema != "vera.replay.v1" || result.Proof.CandidateDigest == "" {
		t.Fatalf("seen=%v result=%+v", seen, result)
	}
}

func TestReplayDetectsChangedProjection(t *testing.T) {
	s := testStore(t)
	baseline := projections.Snapshot{Tables: map[string][]string{"x": {"base"}}}
	result, err := Replay(context.Background(), s, Request{ThroughSeq: 0}, baseline, func(_ context.Context, _ []store.Record) (projections.Snapshot, error) {
		return projections.Snapshot{Tables: map[string][]string{"x": {"candidate"}}}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Verdict != VerdictChanged {
		t.Fatalf("got verdict %q", result.Verdict)
	}
}

func TestReplayRejectsInvalidCandidate(t *testing.T) {
	s := testStore(t)
	_, err := Replay(context.Background(), s, Request{ThroughSeq: 2, Candidate: []Candidate{{Seq: 2, Event: event(2)}}}, projections.Snapshot{}, func(context.Context, []store.Record) (projections.Snapshot, error) {
		return projections.Snapshot{}, nil
	})
	if err == nil {
		t.Fatal("expected sequence validation error")
	}
}

func TestReplayRejectsEveryInvalidRequestShape(t *testing.T) {
	project := func(context.Context, []store.Record) (projections.Snapshot, error) {
		return projections.Snapshot{}, nil
	}
	for name, req := range map[string]Request{
		"nil store":        {ThroughSeq: 0},
		"negative through": {ThroughSeq: -1},
	} {
		t.Run(name, func(t *testing.T) {
			requestStore := &store.Store{}
			if name == "nil store" {
				requestStore = nil
			}
			if _, err := Replay(context.Background(), requestStore, req, projections.Snapshot{}, project); err == nil || !strings.Contains(err.Error(), "invalid replay request") {
				t.Fatal("expected invalid replay request")
			}
		})
	}
	if _, err := Replay(context.Background(), &store.Store{}, Request{ThroughSeq: 0}, projections.Snapshot{}, nil); err == nil || !strings.Contains(err.Error(), "invalid replay request") {
		t.Fatal("expected nil projector to be rejected")
	}
}

func TestReplayFailsClosedOnProjectorError(t *testing.T) {
	s := testStore(t)
	want := errors.New("boom")
	_, err := Replay(context.Background(), s, Request{ThroughSeq: 0}, projections.Snapshot{}, func(context.Context, []store.Record) (projections.Snapshot, error) {
		return projections.Snapshot{}, want
	})
	if err == nil || !errors.Is(err, want) {
		t.Fatalf("got %v", err)
	}
}

func TestReplayRecordsFailsClosedOnProjectorAndComparisonErrors(t *testing.T) {
	baseline := projections.Snapshot{Tables: map[string][]string{"x": {"base"}}}
	want := errors.New("projector failed")
	if _, err := replayRecords(context.Background(), Request{}, nil, baseline, func(context.Context, []store.Record) (projections.Snapshot, error) {
		return projections.Snapshot{}, want
	}); err == nil || !errors.Is(err, want) {
		t.Fatalf("projector error=%v", err)
	}
	result, err := replayRecords(context.Background(), Request{}, nil, baseline, func(context.Context, []store.Record) (projections.Snapshot, error) {
		return projections.Snapshot{Tables: map[string][]string{"x": {"changed"}}}, nil
	})
	if err != nil || result.Verdict != VerdictChanged {
		t.Fatalf("comparison result=%+v error=%v", result, err)
	}
}

func TestReplayIsolatedProjectsCandidateAndPreservesSource(t *testing.T) {
	s := testStore(t)
	result, err := ReplayIsolated(context.Background(), s, Request{ThroughSeq: 0, Candidate: []Candidate{{Seq: 10, Event: githubDeploymentEvent(10)}}}, emptySnapshot())
	if err != nil {
		t.Fatal(err)
	}
	if result.Verdict != VerdictChanged || result.CandidateEvents != 1 || len(result.SequenceMap) != 1 || result.SequenceMap[0].Effective != 10 {
		t.Fatalf("unexpected result: %+v", result)
	}
	if got := eventSeqs(t, s); len(got) != 0 {
		t.Fatalf("source ledger changed: %v", got)
	}
}

func TestReplayIsolatedSupportsMultipleGappedCandidates(t *testing.T) {
	s := testStore(t)
	result, err := ReplayIsolated(context.Background(), s, Request{ThroughSeq: 0, Candidate: []Candidate{
		{Seq: 10, Event: githubDeploymentEvent(10)}, {Seq: 20, Event: githubDeploymentEvent(20)},
	}}, emptySnapshot())
	if err != nil {
		t.Fatal(err)
	}
	if result.CandidateEvents != 2 || len(result.SequenceMap) != 2 || result.SequenceMap[1].Effective != 20 || len(result.Candidate.Tables["github_delivery_view"]) != 2 {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestReplayIsolatedRejectsCanceledContext(t *testing.T) {
	s := testStore(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ReplayIsolated(ctx, s, Request{ThroughSeq: 0}, emptySnapshot()); err == nil {
		t.Fatal("expected canceled replay to fail closed")
	}
}

func TestReplayIsolatedRejectsEveryInvalidRequestShape(t *testing.T) {
	for name, testCase := range map[string]struct {
		store *store.Store
		req   Request
	}{
		"nil store":        {store: nil, req: Request{ThroughSeq: 0}},
		"negative through": {store: &store.Store{}, req: Request{ThroughSeq: -1}},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ReplayIsolated(context.Background(), testCase.store, testCase.req, projections.Snapshot{}); err == nil || !strings.Contains(err.Error(), "invalid replay request") {
				t.Fatal("expected invalid isolated replay request")
			}
		})
	}
}

func TestReplayRejectsInvalidCandidateEvent(t *testing.T) {
	_, err := Replay(context.Background(), &store.Store{}, Request{ThroughSeq: 0, Candidate: []Candidate{{Seq: 1}}}, projections.Snapshot{}, func(context.Context, []store.Record) (projections.Snapshot, error) {
		return projections.Snapshot{}, nil
	})
	if err == nil {
		t.Fatal("expected invalid candidate event")
	}
}

func TestReplayIsolatedFailsClosedOnProjectionError(t *testing.T) {
	s := testStore(t)
	var root string
	originalMake := makeTempTwinRoot
	originalRemove := removeTempTwinRoot
	originalClose := closeTwinStore
	closed := false
	makeTempTwinRoot = func() (string, error) {
		var err error
		root, err = originalMake()
		return root, err
	}
	removeTempTwinRoot = originalRemove
	closeTwinStore = func(s *store.Store) error {
		closed = true
		return originalClose(s)
	}
	t.Cleanup(func() {
		makeTempTwinRoot = originalMake
		removeTempTwinRoot = originalRemove
		closeTwinStore = originalClose
	})
	bad := githubDeploymentEvent(30)
	bad.Payload = json.RawMessage(`{"repository":"github/docs"}`)
	h := sha256.Sum256(bad.Payload)
	bad.ContentSHA = hex.EncodeToString(h[:])
	if _, err := ReplayIsolated(context.Background(), s, Request{ThroughSeq: 0, Candidate: []Candidate{{Seq: 10, Event: bad}}}, emptySnapshot()); err == nil {
		t.Fatal("expected projection failure")
	}
	if got := eventSeqs(t, s); len(got) != 0 {
		t.Fatalf("source ledger changed: %v", got)
	}
	if root == "" {
		t.Fatal("temporary root was not created")
	}
	if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temporary root remains: %v", err)
	}
	if !closed {
		t.Fatal("temporary store was not closed")
	}
}

func TestReplayRejectsDecreasingCandidates(t *testing.T) {
	s := testStore(t)
	_, err := Replay(context.Background(), s, Request{ThroughSeq: 1, Candidate: []Candidate{{Seq: 3, Event: event(3)}, {Seq: 3, Event: event(4)}}}, projections.Snapshot{}, func(context.Context, []store.Record) (projections.Snapshot, error) {
		return projections.Snapshot{}, nil
	})
	if err == nil {
		t.Fatal("expected candidate ordering error")
	}
}

func event(seq int64) core.Event {
	p := json.RawMessage(`{"seq":1}`)
	h := sha256.Sum256(p)
	return core.Event{ID: core.EventID{byte(seq)}, Source: core.SourceGit, NativeID: "n-" + strconv.FormatInt(seq, 10), Kind: core.KindCheckRun, OccurredAt: time.Unix(seq, 0), RecordedAt: time.Unix(seq, 0), Payload: p, ContentSHA: hex.EncodeToString(h[:]), ConnectorVersion: "test"}
}

func githubDeploymentEvent(id int) core.Event {
	p := json.RawMessage(fmt.Sprintf(`{"repository":"github/docs","deployment_id":%d,"environment":"preview","sha":"077df53b0a1887aa6e941814e384fba00bceae8b","url":"https://example.test/deploy/%d","created_at":"2026-08-26T00:00:00Z","updated_at":"2026-08-26T00:01:00Z"}`, id, id))
	h := sha256.Sum256(p)
	return core.Event{ID: core.EventID{byte(id)}, Source: core.SourceGitHub, NativeID: fmt.Sprintf("deployment-%d", id), Kind: core.KindGitHubDeployment, OccurredAt: time.Unix(1, 0), RecordedAt: time.Unix(1, 0), Payload: p, ContentSHA: hex.EncodeToString(h[:]), ConnectorVersion: "test"}
}

func emptySnapshot() projections.Snapshot {
	return projections.Snapshot{Tables: map[string][]string{"commits_view": {}, "checks_view": {}, "sessions_view": {}, "reviews_view": {}, "github_delivery_view": {}}}
}

func testStore(t *testing.T) *store.Store {
	t.Helper()
	// A port the OS hands out now, not a fixed one: a fixed port inside the ephemeral range can be held
	// as a source port by another package's connection for the whole gate run, and every test here then
	// skipped (DEF-EMBEDDED-PORT-EPHEMERAL-001, CI-twin-test-free-port-fi9zdi).
	port, err := temporaryPort()
	if err != nil {
		t.Fatal(err)
	}
	config := store.Config{Root: t.TempDir(), Port: port, DatabaseURL: os.Getenv("DATABASE_URL")}
	s, err := store.Open(context.Background(), config)
	if err != nil {
		t.Skipf("embedded postgres unavailable: %v", err)
	}
	if config.DatabaseURL != "" {
		if err := s.WithTx(context.Background(), func(ctx context.Context, tx *store.Tx) error {
			_, err := tx.Exec(ctx, "TRUNCATE TABLE events, sync_runs RESTART IDENTITY CASCADE")
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}
func appendEvent(t *testing.T, s *store.Store, seq int64) {
	t.Helper()
	sy, err := s.BeginSync(context.Background(), "test")
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = sy.Append(context.Background(), event(seq))
	if err != nil {
		t.Fatal(err)
	}
	if err := sy.Finish(context.Background(), nil, nil); err != nil {
		t.Fatal(err)
	}
}

func eventSeqs(t *testing.T, s *store.Store) []int64 {
	t.Helper()
	var seqs []int64
	if err := s.ReadEvents(context.Background(), store.Filter{}, func(r store.Record) error { seqs = append(seqs, r.Seq); return nil }); err != nil {
		t.Fatal(err)
	}
	return seqs
}

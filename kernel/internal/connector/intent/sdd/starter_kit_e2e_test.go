package sdd_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	connectorreviews "github.com/kamisrini/proofbound/kernel/internal/connector/reviews"
	"github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// R2 starter kit, CLI-INV-19 end to end (docs/plans/R2-starter-kit-spec.md): on a tenant that ran
// `review draft` -> decide -> `review seal` -> commit -> sync, the reviewed commit's own readiness
// gate is PASS when every outcome is SATISFIED/VERIFIABLE by a non-owner, and BLOCKED with any other
// outcome. Runs through cli.Run on the embedded store (this package owns the default port).
func TestStarterKitReviewFlow(t *testing.T) {
	for _, c := range []struct{ outcome, state string }{{"SATISFIED", "PASS"}, {"INCONCLUSIVE", "BLOCKED"}} {
		t.Run(c.outcome, func(t *testing.T) {
			m := newM3Tenant(t)
			x := m.commit("add auth", "Intent: sdd:add-auth")
			m.mustRun("sync", "intent", "sdd")
			m.mustRun("sync", "git")
			mustContain(t, m.mustRun("review", "draft", x), "SHALL authenticate users", "draft ")

			m.review(x, c.outcome)
			m.commit("review " + x[:12])
			m.mustRun("sync", "git")
			m.mustRun("sync", "reviews")
			m.expectStates(map[string]string{"ready-" + x[:12]: c.state})
			canary := m.mustRun("gates", "canary")
			if c.state == "PASS" && !strings.Contains(canary, `reason="1 of 1 obligations verified SATISFIED; 1 of 1 requirement reviews VERIFIABLE"`) {
				t.Fatal("PASS without its counts")
			}
			// The gates commands stay the raw gate and say so (signed-reviews-spec §2).
			mustContain(t, canary, "gate only; `proofbound check` also requires signed, independent reviews\n")
		})
	}
}

// review drafts, decides every outcome (reviews VERIFIABLE, obligations as given) as a non-owner,
// and seals: the reviewer workflow of the starter kit, through cli.Run.
func (m *m3Tenant) review(x, outcome string) {
	t := m.t
	t.Helper()
	dir := filepath.Join(m.root, ".proofbound", "drafts", x)
	path := filepath.Join(dir, "draft.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var draft map[string]any
	if err := json.Unmarshal(raw, &draft); err != nil {
		t.Fatal(err)
	}
	draft["declared_reviewer"] = "proofbound-reviewer"
	for _, r := range draft["reviews"].([]any) {
		for _, o := range r.(map[string]any)["obligations"].([]any) {
			o.(map[string]any)["outcome"] = "VERIFIABLE"
		}
	}
	for _, v := range draft["verdicts"].([]any) {
		for _, o := range v.(map[string]any)["obligations"].([]any) {
			o.(map[string]any)["outcome"] = outcome
		}
	}
	edited, err := json.Marshal(draft)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, edited, 0o644); err != nil {
		t.Fatal(err)
	}
	if m.reviewerKey != "" {
		old, had := os.LookupEnv("PROOFBOUND_KEY")
		os.Setenv("PROOFBOUND_KEY", m.reviewerKey)
		defer func() {
			if had {
				os.Setenv("PROOFBOUND_KEY", old)
			} else {
				os.Unsetenv("PROOFBOUND_KEY")
			}
		}()
	}
	mustContain(t, m.mustRun("review", "seal", dir), "wrote ")
}

// declareReviewer is the shared signed-review fixture (signed-reviews-spec §5, CLI-INV-98): it gives
// the reviewer proofbound-reviewer a key outside the repository and stages its declaration, so the
// caller's next commit, the pull request's base, declares it; review then seals signed with it.
func (m *m3Tenant) declareReviewer() {
	m.t.Helper()
	path := filepath.Join(m.t.TempDir(), "reviewer-key")
	pub, err := warranty.InitKey(path)
	if err != nil {
		m.t.Fatal(err)
	}
	m.write(".proofbound/keys/proofbound-reviewer.pub", warranty.PubLine(pub))
	gitIn(m.t, m.root, "add", "-f", "--", ".proofbound/keys/proofbound-reviewer.pub")
	m.reviewerKey = path
}

// handWritten is a sealed record with old/new pairs replaced and its self-digest recomputed: a record
// the reviews connector accepts but seal would not write (signed-reviews-spec §8 N7).
func handWritten(t *testing.T, data []byte, pairs ...string) []byte {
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

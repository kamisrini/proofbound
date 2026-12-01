package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	connectorintent "github.com/kamisrini/proofbound/kernel/internal/connector/intent"
	connectorreviews "github.com/kamisrini/proofbound/kernel/internal/connector/reviews"
	"github.com/kamisrini/proofbound/kernel/internal/core"
)

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// CLI-INV-104 (promise-unit-spec.md §3): `task start <change> --promises <ids> --as <slice>` writes
// the slice's list, checks each id against the spec, and starts the slice's task; a spec with a
// promise-shaped line Proofbound cannot read is refused with its line numbers.
func TestTaskStartPromiseSlice(t *testing.T) {
	root := taskRepo(t)
	writeFile(t, root, "specs/001-shop/spec.md", "- **FR-001**: Catalog.\n- **FR-002**: Bids.\n- **FR-020 (R1)**: Exact match.\n")
	var out bytes.Buffer
	run := func(args ...string) error {
		ta, ok := parseTaskArgs(append([]string{"task", "start"}, args...))
		if !ok {
			return os.ErrInvalid
		}
		out.Reset()
		return runTaskArgs(root, ta, &out)
	}
	if err := run("001-shop", "--promises", "FR-002,FR-099", "--as", "us1"); err == nil || !strings.Contains(err.Error(), "declares no promise FR-099") {
		t.Fatalf("an unknown promise was accepted: %v", err)
	}
	if err := run("001-shop", "--promises", "FR-001", "--as", "US1"); err == nil || !strings.Contains(err.Error(), "not a slice name") {
		t.Fatalf("a bad slice name was accepted: %v", err)
	}
	if err := run("001-shop", "--as", "us1", "--promises", "FR-001, FR-020"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "wrote specs/001-shop/promises/us1.txt (2 promises): commit it before the code") || !strings.Contains(out.String(), "task sdd:001-shop--us1") {
		t.Fatalf("output:\n%s", out.String())
	}
	if claim, err := currentTask(root); err != nil || claim != "sdd:001-shop--us1" {
		t.Fatalf("task = %q %v", claim, err)
	}
	list, err := os.ReadFile(filepath.Join(root, "specs/001-shop/promises/us1.txt"))
	if err != nil || !strings.HasSuffix(string(list), "FR-001\nFR-020\n") {
		t.Fatalf("slice file %q %v", list, err)
	}
	// Starting it again by name, or with the same list, works; a different list for the same name does not.
	if err := run("001-shop--us1"); err != nil {
		t.Fatal(err)
	}
	if err := run("001-shop", "--promises", "FR-020,FR-001", "--as", "us1"); err != nil {
		t.Fatalf("the same list again: %v", err)
	}
	if err := run("001-shop", "--promises", "FR-002", "--as", "us1"); err == nil || !strings.Contains(err.Error(), "already lists other promises") {
		t.Fatalf("a different list overwrote the slice: %v", err)
	}
	if err := run("001-shop--us9"); err == nil || !strings.Contains(err.Error(), "no slice \"us9\"") {
		t.Fatalf("a missing slice: %v", err)
	}
	// A promise-shaped line that cannot be read stops every task start on that change, by line number.
	writeFile(t, root, "specs/001-shop/spec.md", "- **FR-001**: Catalog.\n- **FR-2a**: Broken.\n")
	if err := run("001-shop"); err == nil || !strings.Contains(err.Error(), "spec.md line 2 looks like a promise") {
		t.Fatalf("an unreadable promise line was not named: %v", err)
	}
	for _, bad := range [][]string{{"task", "start", "x", "--promises", "FR-1"}, {"task", "start", "x", "--promises", "FR-1", "--promises", "FR-2"}, {"task", "start", "x", "--as", "a", "--other", "b"}} {
		if _, ok := parseTaskArgs(bad); ok {
			t.Errorf("parsed %v", bad)
		}
	}
}

// promise-unit-spec.md §3: a slice resolves to its change's folder for scope and spec lookups, and a
// slice's change intent (its artifact path is the list) is named <change>--<slice>.
func TestSliceNamesAndFolders(t *testing.T) {
	for path, want := range map[string]string{
		"specs/001-shop":                                          "001-shop",
		"specs/001-shop/promises/us1.txt":                         "001-shop--us1",
		"openspec/changes/cart/promises/first.txt":                "cart--first",
		"openspec/changes/archive/2026-01-02-cart/promises/a.txt": "cart--a",
		"specs/001-shop/promises/notes.md":                        "notes.md",
	} {
		if got := changeName(path); got != want {
			t.Errorf("changeName(%q) = %q, want %q", path, got, want)
		}
	}
	got := areaCandidates(t.Context(), "", "", []string{"001-shop--us1"})
	if strings.Join(got, " ") != "openspec/changes/001-shop/scope.paths openspec/changes/archive/001-shop/scope.paths specs/001-shop/scope.paths" {
		t.Fatalf("areaCandidates of a slice: %v", got)
	}
}

// CLI-INV-45 amended (promise-unit-spec.md §4): a slice's review shows on its change's row, marked
// with the slice; it still never shows on another change's row.
func TestPromiseCoverageThroughSlices(t *testing.T) {
	sha := strings.Repeat("1", 64)
	req := connectorintent.Requirement{RequirementID: "REQ-shop", ArtifactSHA256: sha, Obligations: []connectorintent.Obligation{{ID: "O-FR-001", Statement: "one"}, {ID: "O-FR-002", Statement: "two"}, {ID: "O-FR-003", Statement: "three"}}}
	ci := func(id, path string, obls ...string) connectorintent.ChangeIntent {
		return connectorintent.ChangeIntent{IntentID: id, ArtifactPath: path, Targets: []connectorintent.Reference{{Source: "intent.sdd", RecordID: "REQ-shop", ArtifactSHA256: sha, ObligationIDs: obls}}}
	}
	verdict := func(intentID string, outcomes map[string]string) connectorreviews.ObligationVerdict {
		v := connectorreviews.ObligationVerdict{Schema: "proofbound.obligation-verdict.v2", DeclaredReviewer: "rev", ChangeIntent: connectorintent.Reference{RecordID: intentID}}
		for _, id := range []string{"O-FR-001", "O-FR-002", "O-FR-003"} {
			if o, ok := outcomes[id]; ok {
				v.Obligations = append(v.Obligations, connectorreviews.ObligationOutcome{Source: "intent.sdd", RequirementID: "REQ-shop", ArtifactSHA256: sha, ObligationID: id, Outcome: o})
			}
		}
		return v
	}
	events := []promiseEvent{
		ev(t, 1, core.SourceIntentSDD, core.KindRequirement, req),
		ev(t, 2, core.SourceIntentSDD, core.KindChangeIntent, ci("CI-001-shop-aaaaaa", "specs/001-shop", "O-FR-001", "O-FR-002", "O-FR-003")),
		ev(t, 3, core.SourceIntentSDD, core.KindChangeIntent, ci("CI-001-shop--us1-bbbbbb", "specs/001-shop/promises/us1.txt", "O-FR-001", "O-FR-002")),
		ev(t, 4, core.SourceIntentSDD, core.KindChangeIntent, ci("CI-002-other-cccccc", "specs/002-other", "O-FR-003")),
		ev(t, 5, core.SourceReviews, core.KindReviewVerdict, verdict("CI-001-shop--us1-bbbbbb", map[string]string{"O-FR-001": "SATISFIED", "O-FR-002": "NOT_SATISFIED"})),
		ev(t, 6, core.SourceReviews, core.KindReviewVerdict, verdict("CI-002-other-cccccc", map[string]string{"O-FR-003": "SATISFIED"})),
	}
	rows := map[string]map[string]promiseView{}
	for _, c := range computePromises(events) {
		rows[c.Change] = map[string]promiseView{}
		for _, p := range c.Promises {
			rows[c.Change][p.ID] = p
		}
	}
	whole := rows["001-shop"]
	if p := whole["O-FR-001"]; p.State != promiseProven || p.Via != "us1" || p.Reviewer != "rev" {
		t.Errorf("FR-001 on the change = %+v", p)
	}
	if p := whole["O-FR-002"]; p.State != promiseNotKept || p.Via != "us1" {
		t.Errorf("FR-002 on the change = %+v", p)
	}
	if p := whole["O-FR-003"]; p.State != promiseUnclaimed || p.Via != "" {
		t.Errorf("another change's proof showed on this change: %+v", p)
	}
	if p := rows["001-shop--us1"]["O-FR-001"]; p.State != promiseProven || p.Via != "" {
		t.Errorf("the slice's own row = %+v", p)
	}
}

// CLI-INV-107, review M1: C7 counts a slice's spec as on record first only when the slice's list was
// in the claiming commit's parent, not merely its change's folder.
func TestSliceListMustPrecedeTheCode(t *testing.T) {
	root := taskRepo(t)
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	writeFile(t, root, "specs/001-shop/spec.md", "- **FR-001**: One.\n")
	git("add", "-A")
	git("commit", "-qm", "spec")
	writeFile(t, root, "specs/001-shop/promises/us1.txt", "FR-001\n")
	writeFile(t, root, "src/a", "a\n")
	git("add", "-A")
	git("commit", "-qm", "list and code together")
	together := git("rev-parse", "HEAD")
	writeFile(t, root, "src/b", "b\n")
	git("add", "-A")
	git("commit", "-qm", "code after the list")
	after := git("rev-parse", "HEAD")
	ctx := t.Context()
	if specInParent(ctx, root, together, "001-shop--us1") {
		t.Error("a slice list committed with its code counted as on record first")
	}
	if !specInParent(ctx, root, together, "001-shop") {
		t.Error("calibration: the change's own folder was in the parent")
	}
	if !specInParent(ctx, root, after, "001-shop--us1") {
		t.Error("a slice list committed before the code did not count")
	}
}

// Review M3 and L7: coverage survives a spec edit as the slice's own row does (same words stay
// proven, changed words read CHANGED AFTER PROOF), the latest of two slices' decisions wins, and a
// change is a slice by its list's path, never by a name that merely contains "--".
func TestSliceCoverageAfterEditsAndAcrossSlices(t *testing.T) {
	sha := func(c string) string { return strings.Repeat(c, 64) }
	req := func(s, one string) connectorintent.Requirement {
		return connectorintent.Requirement{RequirementID: "REQ-shop", ArtifactSHA256: s, Obligations: []connectorintent.Obligation{{ID: "O-FR-001", Statement: one}, {ID: "O-FR-002", Statement: "two"}, {ID: "O-FR-003", Statement: "three"}}}
	}
	ci := func(id, path, s string, obls ...string) connectorintent.ChangeIntent {
		return connectorintent.ChangeIntent{IntentID: id, ArtifactPath: path, Targets: []connectorintent.Reference{{Source: "intent.sdd", RecordID: "REQ-shop", ArtifactSHA256: s, ObligationIDs: obls}}}
	}
	verdict := func(intentID, s string, outcomes map[string]string) connectorreviews.ObligationVerdict {
		v := connectorreviews.ObligationVerdict{Schema: "proofbound.obligation-verdict.v2", DeclaredReviewer: "rev", ChangeIntent: connectorintent.Reference{RecordID: intentID}}
		for _, id := range []string{"O-FR-001", "O-FR-002", "O-FR-003"} {
			if o, ok := outcomes[id]; ok {
				v.Obligations = append(v.Obligations, connectorreviews.ObligationOutcome{Source: "intent.sdd", RequirementID: "REQ-shop", ArtifactSHA256: s, ObligationID: id, Outcome: o})
			}
		}
		return v
	}
	events := []promiseEvent{
		ev(t, 1, core.SourceIntentSDD, core.KindRequirement, req(sha("1"), "one")),
		ev(t, 2, core.SourceIntentSDD, core.KindChangeIntent, ci("CI-shop", "specs/001-shop", sha("1"), "O-FR-001", "O-FR-002", "O-FR-003")),
		ev(t, 3, core.SourceIntentSDD, core.KindChangeIntent, ci("CI-us1", "specs/001-shop/promises/us1.txt", sha("1"), "O-FR-001", "O-FR-002")),
		ev(t, 4, core.SourceIntentSDD, core.KindChangeIntent, ci("CI-us2", "specs/001-shop/promises/us2.txt", sha("1"), "O-FR-002")),
		ev(t, 5, core.SourceReviews, core.KindReviewVerdict, verdict("CI-us1", sha("1"), map[string]string{"O-FR-001": "SATISFIED", "O-FR-002": "SATISFIED"})),
		ev(t, 6, core.SourceReviews, core.KindReviewVerdict, verdict("CI-us2", sha("1"), map[string]string{"O-FR-002": "NOT_SATISFIED"})),
		// A look-alike: a change folder whose name contains "--" (the connector refuses it as
		// name-reserved; here it reaches the page anyway) must not count as a slice of 001-shop.
		ev(t, 7, core.SourceIntentSDD, core.KindChangeIntent, ci("CI-evil", "specs/001-shop--evil", sha("1"), "O-FR-003")),
		ev(t, 8, core.SourceReviews, core.KindReviewVerdict, verdict("CI-evil", sha("1"), map[string]string{"O-FR-003": "SATISFIED"})),
		// The spec is edited: FR-001's words change, FR-002's do not. Every intent gets a new revision.
		ev(t, 9, core.SourceIntentSDD, core.KindRequirement, req(sha("2"), "one, reworded")),
		ev(t, 10, core.SourceIntentSDD, core.KindChangeIntent, ci("CI-shop", "specs/001-shop", sha("2"), "O-FR-001", "O-FR-002", "O-FR-003")),
		ev(t, 11, core.SourceIntentSDD, core.KindChangeIntent, ci("CI-us1", "specs/001-shop/promises/us1.txt", sha("2"), "O-FR-001", "O-FR-002")),
		ev(t, 12, core.SourceIntentSDD, core.KindChangeIntent, ci("CI-us2", "specs/001-shop/promises/us2.txt", sha("2"), "O-FR-002")),
	}
	rows := map[string]map[string]promiseView{}
	for _, c := range computePromises(events) {
		rows[c.Change] = map[string]promiseView{}
		for _, p := range c.Promises {
			rows[c.Change][p.ID] = p
		}
	}
	whole := rows["001-shop"]
	if p := whole["O-FR-001"]; p.State != promiseStale || p.Via != "us1" {
		t.Errorf("FR-001, reworded after us1 proved it = %+v", p)
	}
	if p := whole["O-FR-002"]; p.State != promiseNotKept || p.Via != "us2" {
		t.Errorf("FR-002: the latest slice decision (us2 NOT KEPT) must win = %+v", p)
	}
	if p := whole["O-FR-003"]; p.State != promiseUnclaimed || p.Via != "" {
		t.Errorf("a look-alike change's verdict showed on 001-shop: %+v", p)
	}
}

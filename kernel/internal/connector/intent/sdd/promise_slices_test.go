package sdd

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/kamisrini/proofbound/kernel/internal/connector/intent"
	"github.com/kamisrini/proofbound/kernel/internal/core"
)

// docs/plans/promise-unit-spec.md §2 (SDD-INV-69 amended, SDD-INV-76): promise lines are read
// strictly and whole.
func TestSpecKitPromiseLinesAreReadWholeAndStrictly(t *testing.T) {
	spec := strings.Join([]string{
		"## Requirements",
		"- **FR-001**: One line.",
		"- **FR-002**: A buyer MUST be able to create a bid with: perfume,",
		"  size and max price (integer",
		"  minor units).",
		"",
		"- **FR-020 (R1)**: Perfume and size MUST match exactly.",
		"- **SC-001:** Colon inside the bold.",
		"* **NFR-001**: Star bullet.",
		"- **FR-003**: Stops at the next promise,",
		"- **FR-004**: not swallowing it.",
		"",
	}, "\n")
	obls, cause, unit := parseSpecKit(spec)
	if cause != "" || !unit {
		t.Fatalf("cause %q unit %v", cause, unit)
	}
	got := map[string]string{}
	for _, o := range obls {
		got[o.ID] = o.Statement
	}
	want := map[string]string{
		"O-FR-001":  "One line.",
		"O-FR-002":  "A buyer MUST be able to create a bid with: perfume, size and max price (integer minor units).",
		"O-FR-020":  "(R1) Perfume and size MUST match exactly.",
		"O-SC-001":  "Colon inside the bold.",
		"O-NFR-001": "Star bullet.",
		"O-FR-003":  "Stops at the next promise,",
		"O-FR-004":  "not swallowing it.",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("obligations:\n got %v\nwant %v", got, want)
	}
	if ids, c := SpecKitPromiseIDs(spec); c != "" || strings.Join(ids, ",") != "O-FR-001,O-FR-002,O-FR-020,O-SC-001,O-NFR-001,O-FR-003,O-FR-004" {
		t.Fatalf("SpecKitPromiseIDs %v %q", ids, c)
	}

	// A promise-shaped line that is not read is named, never dropped.
	for _, bad := range []string{"- **FR-1a**: Not an id.", "- **fr-001**: Lower case.", "  - **FR-005**: Indented bullet.", "- **FR-006 [R2]**: Other brackets."} {
		text := "- **FR-001**: Fine.\n" + bad + "\n"
		if _, cause, unit := parseSpecKit(text); cause != "promise-unparsed" || !unit {
			t.Fatalf("%q: cause %q unit %v", bad, cause, unit)
		}
		if lines := SpecKitUnparsed(text); len(lines) != 1 || lines[0] != 2 {
			t.Fatalf("%q: unparsed lines %v", bad, lines)
		}
	}
	// Bold words that merely start with FR, SC or NFR are not promise-shaped (review L3).
	if _, cause, _ := parseSpecKit("- **FR-001**: Fine.\n- **SC Account**: a key entity.\n- **Fr**ench locale.\n- **NFR**s are below.\n"); cause != "" {
		t.Fatalf("a bold word was judged a promise: %q", cause)
	}
	// Prose that mentions an id is not promise-shaped; fenced examples stay out.
	if _, cause, _ := parseSpecKit("- **FR-001**: Fine.\nSee FR-001 above.\n```\n- **FR-9x**: example\n```\n"); cause != "" {
		t.Fatalf("prose or a fenced example was judged: %q", cause)
	}
}

func targetsOf(t *testing.T, rev *intent.Revision) []string {
	t.Helper()
	var ci intent.ChangeIntent
	if err := decodePayload(rev.Payload, &ci); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, tg := range ci.Targets {
		out = append(out, tg.ObligationIDs...)
	}
	return out
}

// docs/plans/promise-unit-spec.md §1 (SDD-INV-73..75): each promises/<slice>.txt is its own change
// targeting exactly its promises; the whole change is unchanged; every defect is a named cause.
func TestPromiseSlicesAreChangesOfTheirPromises(t *testing.T) {
	s := newSynth(t)
	s.write(ProfilePath, specKitProfile)
	s.write("specs/001-shop/spec.md", "- **FR-001**: Catalog.\n- **FR-002**: Bids.\n- **FR-003**: Own bids only.\n- **FR-020 (R1)**: Exact match.\n")
	s.write("specs/001-shop/tasks.md", "- [ ] T001\n")
	s.write("specs/001-shop/promises/us1.txt", "# PR 2: accounts and bids\nFR-002\nO-FR-003\n\n")
	s.write("specs/001-shop/promises/bad-id.txt", "FR-002\nFR-099\n")
	s.write("specs/001-shop/promises/dup.txt", "FR-002\nO-FR-002\n")
	s.write("specs/001-shop/promises/empty.txt", "# nothing yet\n")
	s.write("specs/001-shop/promises/junk.txt", "FR-002 and more\n")
	s.write("specs/001-shop/promises/Upper.txt", "FR-002\n")
	s.write("specs/001-shop/promises/notes.md", "not a slice\n")
	s.write("specs/002-broken/spec.md", "- **FR-001**: One.\n- **FR-001**: Again.\n")
	s.write("specs/002-broken/tasks.md", "- [ ] T001\n")
	s.write("specs/002-broken/promises/a.txt", "FR-001\n")
	sha := s.commit("slices")
	p := s.provider()
	st := stateAt(t, p, sha)

	us1 := st.changes["001-shop--us1"]
	if us1 == nil || us1.skip != "" || us1.rev == nil {
		t.Fatalf("slice us1: %+v", us1)
	}
	if got := strings.Join(targetsOf(t, us1.rev), ","); got != "O-FR-002,O-FR-003" {
		t.Fatalf("slice targets %s", got)
	}
	if us1.rev.ArtifactPath != "specs/001-shop/promises/us1.txt" {
		t.Fatalf("slice artifact path %q", us1.rev.ArtifactPath)
	}
	whole := st.changes["001-shop"]
	if whole == nil || whole.rev == nil || strings.Join(targetsOf(t, whole.rev), ",") != "O-FR-001,O-FR-002,O-FR-003,O-FR-020" {
		t.Fatalf("the whole change changed: %+v", whole)
	}
	skips := map[string]string{}
	for _, k := range st.skips {
		skips[k.unit] = k.cause
	}
	want := map[string]string{
		"change 001-shop--bad-id": "slice-unknown-promise",
		"change 001-shop--dup":    "slice-duplicate-promise",
		"change 001-shop--empty":  "slice-empty",
		"change 001-shop--junk":   "slice-unparsed-line",
		"change 001-shop--Upper":  "slice-bad-name",
		"change 002-broken--a":    "cascade",
	}
	for unit, cause := range want {
		if skips[unit] != cause {
			t.Errorf("%s: cause %q, want %q (all: %v)", unit, skips[unit], cause, skips)
		}
	}
	if _, ok := st.changes["001-shop--notes"]; ok {
		t.Error("a .md file in promises/ became a slice")
	}

	ctx := context.Background()
	rev, err := p.Resolve(ctx, sha, "001-shop--us1")
	if err != nil || rev.Kind != core.KindChangeIntent || rev.NativeID != us1.rev.NativeID {
		t.Fatalf("Resolve slice: %+v %v", rev, err)
	}
	if state, err := p.StateRevision(ctx, sha, "001-shop--us1"); err != nil || state.ArtifactSHA256 != rev.ArtifactSHA256 {
		t.Fatalf("StateRevision disagrees: %+v %v", state, err)
	}
	if _, err := p.Resolve(ctx, sha, "001-shop--bad-id"); err == nil {
		t.Fatal("a slice with an unknown promise resolved")
	}
	if c, sl, ok := SplitSlice("001-shop--us1"); !ok || c != "001-shop" || sl != "us1" {
		t.Fatalf("SplitSlice %q %q %v", c, sl, ok)
	}
	for _, n := range []string{"001-shop", "--us1", "001-shop--", "001-shop--Us1", "001-shop--a--b"} {
		if _, _, ok := SplitSlice(n); ok {
			t.Errorf("SplitSlice(%q) took it as a slice", n)
		}
	}
}

// The same mechanism for OpenSpec: a slice of a change targets the listed delta obligations.
func TestPromiseSlicesOpenSpec(t *testing.T) {
	s := newSynth(t)
	s.write(ProfilePath, testProfile)
	s.write("openspec/changes/cart/specs/core/spec.md", addedDelta("Alpha", "A.")+"\n### Requirement: Beta\nB.\n")
	s.write("openspec/changes/cart/promises/first.txt", "O-ADD-ALPHA\n")
	sha := s.commit("openspec slice")
	st := stateAt(t, s.provider(), sha)
	first := st.changes["cart--first"]
	if first == nil || first.rev == nil {
		t.Fatalf("openspec slice: %+v skips %s", first, fmtSkipsOf(st))
	}
	if got := strings.Join(targetsOf(t, first.rev), ","); got != "O-ADD-ALPHA" {
		t.Fatalf("openspec slice targets %s", got)
	}
	if got := strings.Join(targetsOf(t, st.changes["cart"].rev), ","); got != "O-ADD-ALPHA,O-ADD-BETA" {
		t.Fatalf("openspec whole change %s", got)
	}
}

func fmtSkipsOf(st *stateResult) string {
	var out []string
	for _, k := range st.skips {
		out = append(out, k.unit+"|"+k.cause)
	}
	return strings.Join(out, " ")
}

// Review M2: a change or feature whose own name contains "--" is name-reserved in both kits and
// never shadows the slice of that name, whatever the map order.
func TestSliceNamesAreReserved(t *testing.T) {
	s := newSynth(t)
	s.write(ProfilePath, specKitProfile)
	s.write("specs/001-shop/spec.md", "- **FR-001**: One.\n")
	s.write("specs/001-shop/tasks.md", "- [ ] T001\n")
	s.write("specs/001-shop/promises/us1.txt", "FR-001\n")
	s.write("specs/001-shop--us1/spec.md", "- **FR-001**: Impostor.\n")
	s.write("specs/001-shop--us1/tasks.md", "- [ ] T001\n")
	st := stateAt(t, s.provider(), s.commit("speckit look-alike"))
	if got := st.changes["001-shop--us1"]; got == nil || got.rev == nil || got.rev.ArtifactPath != "specs/001-shop/promises/us1.txt" {
		t.Fatalf("Spec Kit: the slice was shadowed: %+v (%s)", got, fmtSkipsOf(st))
	}
	if !strings.Contains(fmtSkipsOf(st), "change 001-shop--us1|name-reserved") {
		t.Fatalf("Spec Kit: no name-reserved skip: %s", fmtSkipsOf(st))
	}
	for i := 0; i < 20; i++ { // map order varies run to run
		o := newSynth(t)
		o.write(ProfilePath, testProfile)
		o.write("openspec/changes/cart/specs/core/spec.md", addedDelta("Alpha", "A."))
		o.write("openspec/changes/cart/promises/first.txt", "O-ADD-ALPHA\n")
		o.write("openspec/changes/cart--first/specs/core/spec.md", addedDelta("Beta", "B."))
		ost := stateAt(t, o.provider(), o.commit("openspec look-alike"))
		got := ost.changes["cart--first"]
		if got == nil || got.rev == nil || got.rev.ArtifactPath != "openspec/changes/cart/promises/first.txt" || !strings.Contains(fmtSkipsOf(ost), "change cart--first|name-reserved") {
			t.Fatalf("OpenSpec run %d: %+v (%s)", i, got, fmtSkipsOf(ost))
		}
		n := 0
		for _, r := range ost.revisions {
			if r.Kind == core.KindChangeIntent && strings.Contains(r.ArtifactPath, "cart--first") {
				n++
			}
		}
		if n != 0 {
			t.Fatalf("OpenSpec run %d: the reserved name still emitted a change intent", i)
		}
	}
}

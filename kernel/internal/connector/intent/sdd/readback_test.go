package sdd

import (
	"testing"

	"github.com/kamisrini/proofbound/kernel/internal/core"
)

// SDD-INV-77: what a writer reads back is what sync records, on both kits, causes included.
func TestReadPromisesIsWhatSyncReads(t *testing.T) {
	for kit, c := range map[string]struct{ profile, path, text, bad string }{
		KitSpecKit: {specKitProfile, "specs/001-a/spec.md", "- **FR-002**: Two\n  wrapped.\n- **FR-001**: One.\n```\n- **FR-003**: fenced\n```\n", "- **FR-1a**: x\n"},
		Kit:        {testProfile, "openspec/changes/a/specs/a/spec.md", "## ADDED Requirements\n\n### Requirement: Beta\nTwo.\nmore\n\n### Requirement: Alpha\nOne.\n## Other\n### Requirement: No\nx\n", "## ADDED Requirements\n\n### Requirement: A\n1\n### Requirement: a\n2\n"},
	} {
		s := newSynth(t)
		s.write(ProfilePath, c.profile)
		s.write(c.path, c.text)
		_, want := promiseOf(t, stateAt(t, s.provider(), s.commit("one")), core.KindRequirement)
		got, cause := ReadPromises(kit, c.text)
		if cause != "" || len(got) != 2 || len(want) != 2 {
			t.Fatalf("%s: %v (%s), sync reads %v", kit, got, cause, want)
		}
		for _, p := range got {
			if want[p.ID] != p.Statement || p.Name == "" {
				t.Errorf("%s: %+v, sync reads %q", kit, p, want[p.ID])
			}
		}
		if got[0].Statement[:3] != "Two" {
			t.Errorf("%s: not in file order: %v", kit, got)
		}
		if _, cause := ReadPromises(kit, c.bad); cause == "" {
			t.Errorf("%s: a file sync skips was read", kit)
		}
		if k, root, ok := KitOf([]byte(c.profile)); !ok || k != kit || root == "" {
			t.Errorf("KitOf = %q %q %v", k, root, ok)
		}
	}
	if _, _, ok := KitOf([]byte(`{"kit":"openspec"}`)); ok {
		t.Error("an invalid profile has a kit")
	}
}

// SDD-INV-78: the rule whose absence would skip a change, named before it is written.
func TestUncovered(t *testing.T) {
	prof := func(owners, sponsors string) []byte {
		return []byte(`{"schema":"proofbound.sdd-profile.v1","kit":"speckit","requirements":{"paths":["specs/*/spec.md"]},"changes":{"mode":"feature-sibling","root":"specs","sibling":"tasks.md","status":"accepted"},"owners":[{"pattern":"` + owners + `","owner":"dana"}],"sponsors":[{"pattern":"` + sponsors + `","sponsor":"dana"}]}`)
	}
	for _, c := range []struct {
		raw  []byte
		want string
	}{{prof("specs/**", "specs/**"), ""}, {prof("specs/b/**", "specs/**"), "owner"}, {prof("specs/**", "specs/b/**"), "sponsor"}, {[]byte("{}"), "owner"}} {
		if got := Uncovered(c.raw, "specs/a", "specs/a/spec.md"); got != c.want {
			t.Errorf("%s: %q, want %q", c.raw, got, c.want)
		}
	}
}

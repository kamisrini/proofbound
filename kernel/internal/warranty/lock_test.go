package warranty

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// W-INV-19 (docs/plans/p13-runnable-behavior-locks-spec.md §5): a `lock` kind names its fl- key, its
// LOCK record's digest and each lock it held with, by frozen digest, power and floor; v1 and v2 refuse
// it; it carries nothing of a fast-lane kind.
func TestWarrantyLockKind(t *testing.T) {
	lock := func() Body {
		b := sampleBody()
		b.Schema = SchemaV3
		b.Reviews[0].ArtifactPath = "docs/verification/verdicts/RR-1.md"
		b.Verdicts[0].ArtifactPath = "docs/verification/verdicts/OV-0123456789ab-lock-1.md"
		b.Verdicts[0].DeclaredReviewer = "fl-ci"
		b.Kinds = []ReviewKind{
			{Artifact: "docs/verification/verdicts/OV-0123456789ab-lock-1.md", Kind: KindLock, VerifierKey: "fl-ci",
				LockRecord: &RecordRef{Path: "docs/verification/verdicts/LOCK-0123456789ab.json", SHA256: strings.Repeat("e", 64)},
				Locks:      []LockEntry{{Name: "billing", FrozenSHA256: strings.Repeat("a", 64), PowerPercent: 92, FloorPercent: 80}, {Name: "export", FrozenSHA256: strings.Repeat("b", 64), PowerPercent: 80, FloorPercent: 80}}},
			{Artifact: "docs/verification/verdicts/RR-1.md", Kind: KindPerson},
		}
		return b
	}
	f := signParse(t, lock())
	if err := Verify(context.Background(), f, "", ""); !errors.Is(err, ErrUnverified) {
		t.Fatalf("a good lock kind: %v", err)
	}
	if KindOf(f.Body, "docs/verification/verdicts/OV-0123456789ab-lock-1.md", "fl-ci") != KindLock {
		t.Error("KindOf does not read the lock kind")
	}
	for name, mutate := range map[string]func(*Body){
		"a v2 body":               func(b *Body) { b.Schema = SchemaV2 },
		"a v1 body":               func(b *Body) { b.Schema = Schema },
		"a v2 body with no kinds": func(b *Body) { b.Schema, b.Kinds = SchemaV2, nil },
		"another verifier key":    func(b *Body) { b.Kinds[0].VerifierKey = "fl-other" },
		"a family":                func(b *Body) { b.Kinds[0].Family = "openai" },
		"an FL record": func(b *Body) {
			b.Kinds[0].FLRecord = &RecordRef{Path: "docs/verification/verdicts/FL-x.json", SHA256: strings.Repeat("e", 64)}
		},
		"a model":                    func(b *Body) { b.Kinds[0].Model = "gpt-5" },
		"no LOCK record":             func(b *Body) { b.Kinds[0].LockRecord = nil },
		"another record path":        func(b *Body) { b.Kinds[0].LockRecord.Path = "docs/verification/verdicts/FL-x.json" },
		"a record with no digest":    func(b *Body) { b.Kinds[0].LockRecord.SHA256 = "x" },
		"no locks":                   func(b *Body) { b.Kinds[0].Locks = nil },
		"locks not sorted":           func(b *Body) { b.Kinds[0].Locks[0], b.Kinds[0].Locks[1] = b.Kinds[0].Locks[1], b.Kinds[0].Locks[0] },
		"a bad lock name":            func(b *Body) { b.Kinds[0].Locks[0].Name = "Billing" },
		"a frozen digest unreadable": func(b *Body) { b.Kinds[0].Locks[0].FrozenSHA256 = "x" },
		"power below its floor":      func(b *Body) { b.Kinds[0].Locks[0].PowerPercent = 79 },
		"a floor below 50":           func(b *Body) { b.Kinds[0].Locks[0].FloorPercent, b.Kinds[0].Locks[0].PowerPercent = 40, 45 },
		"a lock kind for a person":   func(b *Body) { b.Verdicts[0].DeclaredReviewer = "reviewer" },
		"lock fields on a person":    func(b *Body) { b.Kinds[1].Locks = b.Kinds[0].Locks },
		"a fast-lane kind with locks": func(b *Body) {
			b.Kinds[0].Kind, b.Kinds[0].Family = KindFastLane, "openai"
			b.Kinds[0].FLRecord = &RecordRef{Path: "docs/verification/verdicts/FL-x.json", SHA256: strings.Repeat("e", 64)}
		},
	} {
		b := lock()
		mutate(&b)
		if _, err := Sign(b, testKey(t)); err == nil {
			t.Errorf("%s: signed", name)
		}
	}
}

package warranty

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// W-INV-17 (docs/plans/p10-precedent-ledger-spec.md §4.3): a v3 fast-lane kind may list the standing
// precedents its unit used, as sorted unique ids; a person's kind never lists any; a body without
// them signs exactly as before.
func TestWarrantyKindPrecedents(t *testing.T) {
	digest := strings.Repeat("e", 64)
	v3 := func() Body {
		b := sampleBody()
		b.Schema = SchemaV3
		b.Reviews[0].ArtifactPath = "docs/verification/verdicts/RR-1.md"
		b.Verdicts[0].ArtifactPath = "docs/verification/verdicts/OV-1.md"
		b.Verdicts[0].DeclaredReviewer = "fl-gpt"
		b.Kinds = []ReviewKind{
			{Artifact: "docs/verification/verdicts/OV-1.md", Kind: KindFastLane, VerifierKey: "fl-gpt", Family: "openai", FLRecord: &RecordRef{Path: "docs/verification/verdicts/FL-x.json", SHA256: digest}, Precedents: []string{"area-log", "untested-log"}},
			{Artifact: "docs/verification/verdicts/RR-1.md", Kind: KindPerson},
		}
		return b
	}
	raw := mustSign(t, v3())
	if !strings.Contains(strings.Join(strings.Fields(string(raw)), ""), `"precedents":["area-log","untested-log"]`) {
		t.Errorf("the ids are not in the body:\n%s", raw)
	}
	f, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := Verify(context.Background(), f, "", ""); !errors.Is(err, ErrUnverified) {
		t.Fatalf("a v3 body with precedents: %v", err)
	}
	if got := f.Body.Kinds[0].Precedents; len(got) != 2 || got[1] != "untested-log" {
		t.Errorf("parsed precedents: %v", got)
	}
	none := v3()
	none.Kinds[0].Precedents = nil
	if raw := mustSign(t, none); strings.Contains(string(raw), "precedents") {
		t.Errorf("a body without precedents names them:\n%s", raw)
	}
	for name, mutate := range map[string]func(*Body){
		"precedents on a person's kind": func(b *Body) { b.Kinds[1].Precedents = []string{"area-log"} },
		"an empty list":                 func(b *Body) { b.Kinds[0].Precedents = []string{} },
		"not sorted":                    func(b *Body) { b.Kinds[0].Precedents = []string{"untested-log", "area-log"} },
		"a duplicate":                   func(b *Body) { b.Kinds[0].Precedents = []string{"area-log", "area-log"} },
		"not an id":                     func(b *Body) { b.Kinds[0].Precedents = []string{"Area Log"} },
	} {
		b := v3()
		mutate(&b)
		if _, err := Sign(b, testKey(t)); err == nil {
			t.Errorf("%s: signed", name)
		}
	}
}

package warranty

import (
	"strings"
	"testing"
)

// W-INV-18 (docs/plans/p12-model-change-awareness-spec.md §5): a v3 body may carry the covered agent
// commits' declared models and a fast-lane kind's reported model; v1 and v2 never carry them; a body
// without them signs exactly as before.
func TestWarrantyModels(t *testing.T) {
	c1, c2 := strings.Repeat("1", 40), strings.Repeat("2", 40)
	v3 := func() Body {
		b := sampleBody()
		b.Schema = SchemaV3
		b.Reviews[0].ArtifactPath = "docs/verification/verdicts/RR-1.md"
		b.Verdicts[0].ArtifactPath = "docs/verification/verdicts/OV-1.md"
		b.Verdicts[0].DeclaredReviewer = "fl-gpt"
		b.Kinds = []ReviewKind{
			{Artifact: "docs/verification/verdicts/OV-1.md", Kind: KindFastLane, VerifierKey: "fl-gpt", Family: "openai", FLRecord: &RecordRef{Path: "docs/verification/verdicts/FL-x.json", SHA256: strings.Repeat("e", 64)}, Model: "gpt-5"},
			{Artifact: "docs/verification/verdicts/RR-1.md", Kind: KindPerson},
		}
		b.Models = []ModelEntry{{Commit: c1, IDs: []string{"claude-opus-5-5"}, Family: "anthropic", Source: ModelSourceDeclared}, {Commit: c2, IDs: []string{"x-1"}, Family: "", Source: ModelSourceDeclared}}
		return b
	}
	raw := mustSign(t, v3())
	flat := strings.Join(strings.Fields(string(raw)), "")
	if !strings.Contains(flat, `"models":[{"commit":"`+c1) || !strings.Contains(flat, `"model":"gpt-5"`) {
		t.Errorf("the models are not in the body:\n%s", raw)
	}
	f, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Body.Models) != 2 || f.Body.Kinds[0].Model != "gpt-5" {
		t.Errorf("parsed: %+v", f.Body.Models)
	}
	none := v3()
	none.Models, none.Kinds[0].Model = nil, ""
	if raw := mustSign(t, none); strings.Contains(string(raw), "model") {
		t.Errorf("a body without models names them:\n%s", raw)
	}
	for name, mutate := range map[string]func(*Body){
		"an empty list":            func(b *Body) { b.Models = []ModelEntry{} },
		"not sorted":               func(b *Body) { b.Models[0], b.Models[1] = b.Models[1], b.Models[0] },
		"a duplicate":              func(b *Body) { b.Models[1].Commit = c1 },
		"no IDs":                   func(b *Body) { b.Models[0].IDs = nil },
		"nine IDs":                 func(b *Body) { b.Models[0].IDs = strings.Split("a,b,c,d,e,f,g,h,i", ",") },
		"a bad ID":                 func(b *Body) { b.Models[0].IDs = []string{"Bad ID"} },
		"a bad family":             func(b *Body) { b.Models[0].Family = "An Family" },
		"another source":           func(b *Body) { b.Models[0].Source = "attested" },
		"a model on a person kind": func(b *Body) { b.Kinds[1].Model = "gpt-5" },
		"an unprintable model":     func(b *Body) { b.Kinds[0].Model = "gpt\n5" },
		"a v2 body with models": func(b *Body) {
			b.Schema, b.Kinds, b.Verdicts[0].DeclaredReviewer = SchemaV2, nil, sampleBody().Verdicts[0].DeclaredReviewer
		},
	} {
		b := v3()
		mutate(&b)
		if _, err := Sign(b, testKey(t)); err == nil {
			t.Errorf("%s: signed", name)
		}
	}
	// Calibration: the v2 mutation fails for its models, not its shape.
	b := v3()
	b.Schema, b.Kinds, b.Verdicts[0].DeclaredReviewer, b.Models = SchemaV2, nil, sampleBody().Verdicts[0].DeclaredReviewer, nil
	if _, err := Sign(b, testKey(t)); err != nil {
		t.Errorf("calibration: the v2 body without models: %v", err)
	}
}

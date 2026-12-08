package warranty

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"
)

// W-INV-16 (docs/plans/p9-fast-lane-spec.md §6): the v3 body names each cited review's kind, person or
// fast-lane; a fast-lane kind carries the verifier key (its reviewer's fl- name), its family and the FL
// record's digest; v3 is the domain tag; v1 and v2 bodies still sign and verify as before.
func TestWarrantyV3Shape(t *testing.T) {
	digest := strings.Repeat("e", 64)
	v3 := func() Body {
		b := sampleBody()
		b.Schema = SchemaV3
		b.Reviews[0].ArtifactPath = "docs/verification/verdicts/RR-1.md"
		b.Verdicts[0].ArtifactPath = "docs/verification/verdicts/OV-1.md"
		b.Verdicts[0].DeclaredReviewer = "fl-gpt"
		b.Kinds = []ReviewKind{
			{Artifact: "docs/verification/verdicts/OV-1.md", Kind: KindFastLane, VerifierKey: "fl-gpt", Family: "openai", FLRecord: &RecordRef{Path: "docs/verification/verdicts/FL-x.json", SHA256: digest}},
			{Artifact: "docs/verification/verdicts/RR-1.md", Kind: KindPerson},
		}
		return b
	}
	f := signParse(t, v3())
	if err := Verify(context.Background(), f, "", ""); !errors.Is(err, ErrUnverified) {
		t.Fatalf("a good v3 body: %v", err)
	}
	if KindOf(f.Body, "docs/verification/verdicts/OV-1.md", "fl-gpt") != KindFastLane || KindOf(f.Body, "docs/verification/verdicts/RR-1.md", "reviewer") != KindPerson {
		t.Error("KindOf does not read the kinds")
	}
	for name, mutate := range map[string]func(*Body){
		"a v2 body with kinds":                 func(b *Body) { b.Schema = SchemaV2 },
		"a v1 body with kinds":                 func(b *Body) { b.Schema = Schema },
		"a v3 body with no kinds":              func(b *Body) { b.Kinds = nil },
		"a fast-lane kind for a person's name": func(b *Body) { b.Verdicts[0].DeclaredReviewer = "reviewer" },
		"a person kind for an fl- name":        func(b *Body) { b.Kinds[0] = ReviewKind{Artifact: b.Kinds[0].Artifact, Kind: KindPerson} },
		"a person kind for an ag- name":        func(b *Body) { b.Reviews[0].DeclaredReviewer = "ag-claude" },
		"another verifier key":                 func(b *Body) { b.Kinds[0].VerifierKey = "fl-other" },
		"no family":                            func(b *Body) { b.Kinds[0].Family = "" },
		"no FL record":                         func(b *Body) { b.Kinds[0].FLRecord = nil },
		"an FL record with no digest":          func(b *Body) { b.Kinds[0].FLRecord.SHA256 = "x" },
		"kinds not sorted":                     func(b *Body) { b.Kinds[0], b.Kinds[1] = b.Kinds[1], b.Kinds[0] },
		"a kind for an artifact not cited":     func(b *Body) { b.Kinds[1].Artifact = "docs/verification/verdicts/RR-9.md" },
		"an unknown kind":                      func(b *Body) { b.Kinds[1].Kind = "robot" },
	} {
		b := v3()
		mutate(&b)
		if _, err := Sign(b, testKey(t)); err == nil {
			t.Errorf("%s: signed", name)
		}
	}
	// The domain tag: a v3 signature does not verify the body read as v2.
	parsed, err := Parse(mustSign(t, v3()))
	if err != nil {
		t.Fatal(err)
	}
	parsed.Body.Schema = SchemaV2
	if err := (File{Body: parsed.Body, Signature: parsed.Signature, canonical: parsed.canonical}).CheckSignature(); err == nil {
		t.Fatal("the v3 signature verifies under the v2 tag")
	}
	// Code review M1: a v1 or v2 body citing an fl- or ag- reviewer is refused, so a signer cannot
	// hide that no person read it by choosing the older schema.
	for name, mutate := range map[string]func(*Body){
		"a v2 body citing an fl- verdict": func(b *Body) { b.Schema, b.Kinds = SchemaV2, nil },
		"a v1 body citing an fl- verdict": func(b *Body) { b.Schema, b.Kinds = Schema, nil },
		"a v2 body citing an ag- review": func(b *Body) {
			b.Schema, b.Kinds, b.Verdicts[0].DeclaredReviewer, b.Reviews[0].DeclaredReviewer = SchemaV2, nil, "reviewer", "ag-claude"
		},
	} {
		b := v3()
		mutate(&b)
		if _, err := Sign(b, testKey(t)); err == nil {
			t.Errorf("%s: signed", name)
		}
	}
	// And a v2 file edited to name an fl- reviewer is refused when read, before any signature check.
	forged := regexp.MustCompile(`("declared_reviewer":\s*)"reviewer"`).ReplaceAllString(string(mustSign(t, sampleBody())), `$1"fl-gpt"`)
	if !strings.Contains(forged, `"fl-gpt"`) {
		t.Fatal("the forgery did not apply")
	}
	if _, err := Parse([]byte(forged)); err == nil || !strings.Contains(err.Error(), "verifier's or an agent's") {
		t.Errorf("a v1 file naming an fl- reviewer: %v", err)
	}
	// v1 and v2 are unchanged (neutral control): they sign, and name every review a person's.
	v1 := signParse(t, sampleBody())
	if KindOf(v1.Body, "x", "reviewer") != KindPerson || len(v1.Body.Kinds) != 0 {
		t.Error("v1 changed")
	}
}

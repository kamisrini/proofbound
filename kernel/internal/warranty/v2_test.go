package warranty

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"errors"
	"strings"
	"testing"
)

// W-INV-14 (docs/plans/fix-forward-spec.md §4, §12): the v2 body's shape. A v1 body carries no v2
// field and signs exactly as before; a v2 body's covers are sorted unique commits that come with a
// FIXFWD record, its dropped promises name covered commits, and its records are sorted with digests;
// the schema is the domain tag, so a v1 signature never verifies a v2 body.
func TestWarrantyV2Shape(t *testing.T) {
	digest := strings.Repeat("d", 64)
	one, two := strings.Repeat("1", 40), strings.Repeat("2", 40)
	v2 := func() Body {
		b := sampleBody()
		b.Schema = SchemaV2
		b.Covers = []string{one, two}
		b.Dropped = []Dropped{{Commit: one, Requirement: "BR-x", Obligation: "O-C"}}
		b.FixFwdRecord = &RecordRef{Path: "docs/verification/verdicts/FIXFWD-x.json", SHA256: digest}
		b.Records = []RecordRef{{Path: "docs/verification/verdicts/AREA-x.json", SHA256: digest}, {Path: "docs/verification/verdicts/FIXFWD-x.json", SHA256: digest}}
		return b
	}
	f := signParse(t, v2())
	if err := Verify(context.Background(), f, "", ""); !errors.Is(err, ErrUnverified) {
		t.Fatalf("a good v2 body: %v", err)
	}
	if r := PageCheck(mustSign(t, v2()), Fingerprint(testKey(t).Public().(ed25519.PublicKey))); r.State != "SIGNATURE ONLY" || len(r.Covers) != 2 || len(r.Dropped) != 1 || len(r.Records) != 2 {
		t.Fatalf("the verify page lists covers, dropped and records: %+v", r)
	}
	// Code review F11: a file that does not check out lists nothing.
	tampered := bytes.Replace(mustSign(t, v2()), []byte(`"add-x"`), []byte(`"add-y"`), 1)
	if r := PageCheck(tampered, Fingerprint(testKey(t).Public().(ed25519.PublicKey))); r.State != "INVALID" || r.Covers != nil || r.Dropped != nil || r.Records != nil {
		t.Fatalf("an INVALID file's lists are shown: %+v", r)
	}
	// v1 is unchanged: no v2 field, and its bytes sign under the v1 tag as before.
	v1 := signParse(t, sampleBody())
	if v1.Body.Schema != Schema || !bytes.HasPrefix(signedBytes(v1.Body.Schema, v1.canonical), []byte(Schema+"\n")) {
		t.Fatal("v1 changed")
	}
	for name, mutate := range map[string]func(*Body){
		"a v1 body with covers":          func(b *Body) { b.Schema = Schema },
		"unsorted covers":                func(b *Body) { b.Covers = []string{two, one} },
		"covers with no FIXFWD record":   func(b *Body) { b.FixFwdRecord = nil },
		"a drop of a commit not covered": func(b *Body) { b.Dropped[0].Commit = strings.Repeat("3", 40) },
		"records not sorted":             func(b *Body) { b.Records[0], b.Records[1] = b.Records[1], b.Records[0] },
		"a record with no digest":        func(b *Body) { b.Records[0].SHA256 = "x" },
		"an unknown schema":              func(b *Body) { b.Schema = "proofbound.warranty.v9" },
	} {
		b := v2()
		mutate(&b)
		if _, err := Sign(b, testKey(t)); err == nil {
			t.Errorf("%s: signed", name)
		}
	}
	// A v1 signature over the same canonical bytes does not verify the v2 body (domain tag).
	data := mustSign(t, v2())
	parsed, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	parsed.Body.Schema = Schema
	if err := (File{Body: parsed.Body, Signature: parsed.Signature, canonical: parsed.canonical}).CheckSignature(); err == nil {
		t.Fatal("the v2 signature verifies under the v1 tag")
	}
}

func mustSign(t *testing.T, b Body) []byte {
	t.Helper()
	data, err := Sign(b, testKey(t))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

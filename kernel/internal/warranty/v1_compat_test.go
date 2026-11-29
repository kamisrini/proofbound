package warranty

import (
	"context"
	"errors"
	"os"
	"testing"
)

// TestV1WarrantyFrom7dfd57eStillVerifies is W-INV-14's v1 half against real bytes (code review F9):
// testdata/v1-warranty-7dfd57e.json was exported by the binary built at commit 7dfd57e, before v2;
// the new code parses it as v1, checks its signature and rule, and lists nothing a v2 body adds.
func TestV1WarrantyFrom7dfd57eStillVerifies(t *testing.T) {
	data, err := os.ReadFile("testdata/v1-warranty-7dfd57e.json")
	if err != nil {
		t.Fatal(err)
	}
	f, err := Parse(data)
	if err != nil {
		t.Fatalf("a v1 warranty no longer parses: %v", err)
	}
	if f.Body.Schema != Schema || f.Body.Covers != nil || f.Body.Records != nil {
		t.Fatalf("not a v1 body: %+v", f.Body)
	}
	pub, err := f.PublicKey()
	if err != nil {
		t.Fatal(err)
	}
	if err := Verify(context.Background(), f, "", Fingerprint(pub)); !errors.Is(err, ErrUnverified) {
		t.Fatalf("a v1 warranty fails its signature or rule: %v", err)
	}
	if r := PageCheck(data, Fingerprint(pub)); r.State != "SIGNATURE ONLY" || r.Covers != nil || r.Records != nil {
		t.Fatalf("verify page: %+v", r)
	}
}

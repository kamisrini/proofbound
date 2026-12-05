package warranty

import (
	"context"
	"crypto/ed25519"
	"os/exec"
	"testing"
)

// TestIssuerConfirmed is W-INV-15: the issuer is confirmed exactly when the clone declares the signing
// key under KeyName(issuer) at HEAD (one of its names, when it has several); otherwise unconfirmed.
func TestIssuerConfirmed(t *testing.T) {
	root := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", root, "-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	x := &fixture{t: t, root: root}
	git("init", "-q", "-b", "main")
	pub := testKey(t).Public().(ed25519.PublicKey)
	x.write(KeysDir+"/owner.pub", PubLine(pub))
	x.write(KeysDir+"/other.pub", PubLine(ed25519.NewKeyFromSeed(append(make([]byte, 31), 9)).Public().(ed25519.PublicKey)))
	git("add", "-A")
	git("commit", "-qm", "keys")
	ctx := context.Background()
	for issuer, want := range map[string]bool{"owner": true, "Owner": true, "other": false, "nobody": false, "": false} {
		b := sampleBody()
		b.Issuer = issuer
		if got := IssuerConfirmed(ctx, root, signParse(t, b)); got != want {
			t.Errorf("issuer %q: confirmed %v, want %v", issuer, got, want)
		}
	}
	// The same key under a second name: still confirmed under either.
	x.write(KeysDir+"/owner-alias.pub", PubLine(pub))
	git("add", "-A")
	git("commit", "-qm", "alias")
	for _, issuer := range []string{"owner", "owner-alias"} {
		b := sampleBody()
		b.Issuer = issuer
		if !IssuerConfirmed(ctx, root, signParse(t, b)) {
			t.Errorf("issuer %q under one of the key's names: unconfirmed", issuer)
		}
	}
	if IssuerConfirmed(ctx, "", signParse(t, sampleBody())) {
		t.Error("confirmed without a clone")
	}
}

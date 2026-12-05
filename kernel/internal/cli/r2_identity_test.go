package cli

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// identityKey writes a fresh signing key file (mode 0600) and returns its path and key.
func identityKey(t *testing.T) (string, ed25519.PrivateKey) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "signing-key")
	if _, err := pbwarranty.InitKey(path); err != nil {
		t.Fatal(err)
	}
	key, err := pbwarranty.LoadKey(path)
	if err != nil {
		t.Fatal(err)
	}
	return path, key
}

// TestActingKeySwitch is CLI-INV-130 and CLI-INV-131 in the browser: `ui --key` offers each declared key
// with its roles, the switch makes the page act as the chosen key (its name everywhere, its signature on
// every act), a stale choice is read-only, an act from a page rendered for another key is refused, and
// with no --key nothing changes.
func TestActingKeySwitch(t *testing.T) {
	ana := uiKey(t) // the machine's key (PROOFBOUND_KEY unset, default location)
	bobPath, bob := identityKey(t)
	strayPath, _ := identityKey(t) // declared nowhere
	loosePath, _ := identityKey(t)
	if err := os.Chmod(loosePath, 0o644); err != nil { // LoadKey refuses it
		t.Fatal(err)
	}
	root := taskRepo(t)
	uiWrite(t, root, ".proofbound/keys/ana.pub", pbwarranty.PubLine(ana.Public().(ed25519.PublicKey)))
	uiWrite(t, root, ".proofbound/keys/bob.pub", pbwarranty.PubLine(bob.Public().(ed25519.PublicKey)))
	base := uiCommit(t, root, "owner", "keys")
	uiWrite(t, root, "src/a.sh", "a\n")
	work := uiCommit(t, root, "Claude", "work\n\nIntent: sdd:001-x")

	s := newUIServer(root, "", base, 4242)
	s.keyPaths = []string{bobPath, strayPath, loosePath, bobPath}
	s.compute = func(ctx context.Context, b string) (ledgerView, string, error) {
		return ledgerView{Report: auditReport{Schema: auditSchema, Base: base, Head: work,
			Commits:  []auditCommit{{Commit: work, Author: "Claude", Class: classClaimed}},
			Controls: []auditControl{{ID: "C1", Evidence: []auditEvidence{{Commit: work, Text: "NO REVIEW: x"}}}}},
			Promises: []promiseChange{{Change: "001-x", Owners: []string{"ana"}}}}, "", nil
	}
	choice := ""
	req := func(method, path, header, body string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Host = "127.0.0.1:4242"
		r.AddCookie(&http.Cookie{Name: s.cookieName(), Value: s.token})
		if choice != "" {
			r.AddCookie(&http.Cookie{Name: s.actorCookie(), Value: choice})
		}
		if method == http.MethodPost {
			r.Header.Set("Origin", "http://127.0.0.1:4242")
			r.Header.Set(actorHeader, header)
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	view := func() uiView {
		t.Helper()
		w := req("GET", "/audit?format=json", "", "")
		var v uiView
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &v) != nil {
			t.Fatalf("view: %d %s", w.Code, w.Body.String())
		}
		return v
	}
	anaFpr := pbwarranty.Fingerprint(ana.Public().(ed25519.PublicKey))
	bobFpr := pbwarranty.Fingerprint(bob.Public().(ed25519.PublicKey))

	v := view()
	if len(v.Keys) != 2 || v.Keys[0].Name != "ana" || v.Keys[1].Name != "bob" || v.ActingFingerprint != anaFpr || v.Actor.Name != "ana" {
		t.Fatalf("offered (one bob, no stray or loose key; ana acting first): %+v acting %s actor %+v", v.Keys, v.ActingFingerprint, v.Actor)
	}
	if !strings.Contains(v.Keys[0].Roles, "spec owner of 001-x") || !strings.Contains(v.Keys[1].Roles, "may review 001-x") || v.OneMachine == "" {
		t.Errorf("roles: %+v, notice %q", v.Keys, v.OneMachine)
	}
	// The key files not offered are said on the page (code review M2).
	if notes := strings.Join(v.KeyNotices, "\n"); !strings.Contains(notes, "not declared in this repository") || !strings.Contains(notes, loosePath) {
		t.Errorf("notices: %q", notes)
	}
	// A switch to a key that is not offered is refused.
	if w := req("POST", "/act/actor", anaFpr, `{"fingerprint":"`+strings.Repeat("f", 16)+`"}`); w.Code != http.StatusUnprocessableEntity {
		t.Errorf("a switch to a key not offered: %d", w.Code)
	}
	// An act must say who it acts as.
	if w := req("POST", "/act/actor", "", `{"fingerprint":"`+bobFpr+`"}`); w.Code != http.StatusConflict {
		t.Errorf("an act without the page's key: %d", w.Code)
	}
	w := req("POST", "/act/actor", anaFpr, `{"fingerprint":"`+bobFpr+`"}`)
	if w.Code != 200 {
		t.Fatalf("switch: %d %s", w.Code, w.Body.String())
	}
	for _, c := range w.Result().Cookies() {
		if c.Name == s.actorCookie() {
			if !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
				t.Errorf("the choice's cookie: %+v", c)
			}
			choice = c.Value
		}
	}
	if v = view(); v.Actor.Name != "bob" || v.ActingFingerprint != bobFpr {
		t.Fatalf("after the switch: %+v", v.Actor)
	}
	// A page rendered for ana, in another tab, may not act now.
	if w := req("POST", "/act/review-draft", anaFpr, `{}`); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "you switched to bob in another tab") {
		t.Errorf("an act from a page rendered for ana: %d %s", w.Code, w.Body.String())
	}
	// The acting key signs (CLI-INV-131): the server's signing path is bob's for this request.
	r := httptest.NewRequest("GET", "/", nil)
	r.AddCookie(&http.Cookie{Name: s.actorCookie(), Value: choice})
	keys, _ := s.offeredKeys(context.Background())
	if p, err := signingKeyPath(withActingKey(context.Background(), s.chooseKey(r, keys))); err != nil || p != bobPath {
		t.Errorf("signing path after the switch: %q %v", p, err)
	}
	// A choice that is no longer offered: read-only, never another key.
	choice = strings.Repeat("0", 16)
	if v = view(); v.Actor.Name != "" || v.ReadOnly == nil || !strings.Contains(v.ReadOnly.Problem, "no longer offered") {
		t.Errorf("a stale choice: actor %+v box %+v", v.Actor, v.ReadOnly)
	}
	// Without --key the page is as before: no list, no header needed.
	choice = ""
	s.keyPaths = nil
	if v = view(); len(v.Keys) != 0 || v.ActingFingerprint != "" || v.Actor.Name != "ana" {
		t.Errorf("without --key: %+v %+v", v.Keys, v.Actor)
	}
	if w := req("POST", "/act/actor", "", `{"fingerprint":"`+bobFpr+`"}`); w.Code != http.StatusNotFound {
		t.Errorf("a switch with one key: %d", w.Code)
	}
	// Background jobs (tests, agent, seal) run with the request's acting key (code review H1).
	jr := httptest.NewRequest("POST", "/act/review-seal", nil)
	jr = jr.WithContext(withActingKey(jr.Context(), actingKey{path: bobPath}))
	s.life = context.Background()
	if p, err := signingKeyPath(s.jobContext(jr)); err != nil || p != bobPath {
		t.Errorf("a job's signing key: %q %v", p, err)
	}
	// A stale choice signs with nothing, never another key (code review M1).
	if _, err := signingKeyPath(withActingKey(context.Background(), actingKey{stale: "gone"})); err == nil {
		t.Error("a stale choice fell back to a key")
	}

	for in, ok := range map[string]bool{"ui --key a --key b": true, "ui --bundle x --key a": false, "ui --key": false} {
		if got, valid := parseUI(strings.Fields(in)); valid != ok || (ok && len(got.keys) != 2) {
			t.Errorf("%q: %+v %v", in, got, valid)
		}
	}
}

// TestCacheKeyHasTheActingKey is CLI-INV-131's cache rule: two acting keys are two computes, so C3 is
// never served for another key.
func TestCacheKeyHasTheActingKey(t *testing.T) {
	uiKey(t)
	root := taskRepo(t)
	uiCommit(t, root, "a", "one")
	a, _ := identityKey(t)
	b, _ := identityKey(t)
	ctx := context.Background()
	if uiRepoFingerprint(withActingKey(ctx, actingKey{path: a}), root) == uiRepoFingerprint(withActingKey(ctx, actingKey{path: b}), root) {
		t.Error("two acting keys share a cache key")
	}
}

// TestPageCommitsAsSigner is CLI-INV-132: a commit the page makes is attributed to the acting key's name
// (whatever user.name, author.name or committer.name say), with the configured e-mail only when its local
// part is that name, and keeps a signature only when the clone signs with the acting key.
func TestPageCommitsAsSigner(t *testing.T) {
	ana := uiKey(t)
	root := taskRepo(t)
	uiWrite(t, root, ".proofbound/keys/ana.pub", pbwarranty.PubLine(ana.Public().(ed25519.PublicKey)))
	uiCommit(t, root, "owner", "keys")
	uiGit(t, root, "config", "user.name", "scentbid-dev")
	uiGit(t, root, "config", "user.email", "scentbid-dev@example.invalid")
	uiGit(t, root, "config", "author.name", "someone-else")
	uiGit(t, root, "config", "committer.name", "someone-else")
	ctx := context.Background()
	commit := func(rel string) (string, string) {
		t.Helper()
		ok, note, err := writeAndCommit(ctx, root, rel, []byte("x\n"), "proofbound: test")
		if err != nil || !ok {
			t.Fatalf("commit: %v %v", ok, err)
		}
		return uiGit(t, root, "log", "-1", "--format=%an <%ae>|%cn <%ce>"), note
	}
	if who, note := commit("r1.json"); who != "ana <ana@users.proofbound.invalid>|ana <ana@users.proofbound.invalid>" || note != "committed" {
		t.Errorf("a clone whose identity is the writer's: %q %q", who, note)
	}
	uiGit(t, root, "config", "user.email", "Ana@example.com")
	if who, _ := commit("r2.json"); who != "ana <Ana@example.com>|ana <Ana@example.com>" {
		t.Errorf("the configured e-mail when its local part is the name: %q", who)
	}
	// Signing with another key: the page's commit is unsigned, and says so.
	uiGit(t, root, "config", "commit.gpgsign", "true")
	uiGit(t, root, "config", "gpg.format", "ssh")
	_, other := identityKey(t)
	otherSSH, err := openSSHPrivateKey(other, "other")
	if err != nil {
		t.Fatal(err)
	}
	otherPath := filepath.Join(t.TempDir(), "other-git-ssh")
	if err := os.WriteFile(otherPath, otherSSH, 0o600); err != nil {
		t.Fatal(err)
	}
	uiGit(t, root, "config", "user.signingkey", otherPath)
	if _, note := commit("r3.json"); note != "committed unsigned: this clone signs commits with another key" {
		t.Errorf("another signing key: %q", note)
	}
	if sig := uiGit(t, root, "log", "-1", "--format=%G?"); sig != "N" {
		t.Errorf("the page's commit carries a signature: %q", sig)
	}
	uiGit(t, root, "config", "--unset", "user.signingkey")
	uiGit(t, root, "config", "--unset", "gpg.format")
	uiGit(t, root, "config", "--unset", "commit.gpgsign")
	// Signing with the acting key (as `keys git-sign` sets it): still signed (neutral control).
	if err := keysGitSign(ctx, root, &strings.Builder{}); err != nil {
		t.Skipf("keys git-sign unavailable here: %v", err)
	}
	if _, note := commit("r4.json"); note != "committed" {
		t.Errorf("the acting key signs: %q", note)
	}
	if sig := uiGit(t, root, "log", "-1", "--format=%G?"); sig == "N" {
		t.Error("a commit signed by the acting key lost its signature")
	}
}

// TestIssuerIsTheKeysName is CLI-INV-129 and W-INV-15: a warranty's issuer is the name its signing key
// is declared under (never git's user.name), a key under two names is refused, a verify line says
// whether the clone confirms the issuer, and the browser's acting key signs and names the warranty.
func TestIssuerIsTheKeysName(t *testing.T) {
	ctx := context.Background()
	f, _ := ffSmall(t)
	r := f.root
	f.newKey(t, "issuer-b")
	fixtureWrite(t, r, pbwarranty.KeysDir+"/issuer-b.pub", []byte(f.pub("issuer-b")))
	base := ffCommit(t, r, "owner-a", "declare issuer-b")
	fixtureWrite(t, r, "src/f.sh", []byte("keep\nL\nA\n"))
	a := ffCommit(t, r, "owner-a", "A\n\nIntent: sdd:001-export")
	ffSlots <- struct{}{}
	defer func() { <-ffSlots }()
	ledger := openFixtureLedger(t)
	defer func() { _ = ledger.Close() }()
	syncFixture(t, r, ledger)
	if out, err := ffDraft(t, r, ledger, a, "", ffDecide("alice", "SATISFIED", "accept")); err != nil {
		t.Fatalf("draft: %v\n%s", err, out)
	}
	if out, err := f.ffSeal(t, ledger, a, "alice"); err != nil {
		t.Fatalf("seal: %v\n%s", err, out)
	}
	ffCommit(t, r, "alice", "review A")
	syncFixture(t, r, ledger)
	ffGit(t, r, "owner-a", "config", "user.name", "not-the-issuer")

	t.Setenv("PROOFBOUND_KEY", f.keyPaths["owner-a"])
	export := func(ctx context.Context) (pbwarranty.File, string) {
		t.Helper()
		path := filepath.Join(t.TempDir(), "w.json")
		var out strings.Builder
		if err := warrantyExport(ctx, r, ledger, a, path, base, &out); err != nil {
			t.Fatalf("export: %v\n%s", err, out.String())
		}
		data, _ := os.ReadFile(path)
		file, err := pbwarranty.Parse(data)
		if err != nil {
			t.Fatal(err)
		}
		return file, path
	}
	file, path := export(ctx)
	if file.Body.Issuer != "owner-a" {
		t.Errorf("issuer %q, want owner-a (not git's user.name)", file.Body.Issuer)
	}
	var v strings.Builder
	if code := warrantyVerify(ctx, path, r, "", &v); code != 0 || !strings.HasSuffix(strings.TrimSpace(v.String()), " issuer=owner-a") {
		t.Errorf("verify (%d): %s", code, v.String())
	}
	// A body whose issuer is a git name the clone does not declare for its key: unconfirmed, still VALID.
	file.Body.Issuer = "not-the-issuer"
	if pbwarranty.IssuerConfirmed(ctx, r, file) {
		t.Error("an issuer the clone does not declare for the key was confirmed")
	}
	// The browser's acting key signs and names the warranty (CLI-INV-131).
	if fb, _ := export(withActingKey(ctx, actingKey{path: f.keyPaths["issuer-b"]})); fb.Body.Issuer != "issuer-b" {
		t.Errorf("the acting key's warranty names %q", fb.Body.Issuer)
	} else if pub, _ := fb.PublicKey(); pbwarranty.Fingerprint(pub) != pbwarranty.Fingerprint(f.keys["issuer-b"].Public().(ed25519.PublicKey)) {
		t.Error("the acting key's warranty is signed by another key")
	}
	// A key declared under two names is refused.
	fixtureWrite(t, r, pbwarranty.KeysDir+"/owner-alias.pub", []byte(f.pub("owner-a")))
	ffCommit(t, r, "owner-a", "a second name for owner-a's key")
	syncFixture(t, r, ledger)
	var x strings.Builder
	if err := warrantyExport(ctx, r, ledger, a, filepath.Join(t.TempDir(), "w2.json"), base, &x); err == nil || !strings.Contains(err.Error(), "declared under more than one name") {
		t.Errorf("a key under two names: %v", err)
	}
}

// TestOneMachineNotice is CLI-INV-130's notice: only when one change has two different roles among the
// page's keys (code review M3); two keys that may both only review it are no conflict.
func TestOneMachineNotice(t *testing.T) {
	review := offeredKey{Name: "carol", changes: map[string]string{"001-x": "review"}}
	review2 := offeredKey{Name: "dave", changes: map[string]string{"001-x": "review"}}
	owner := offeredKey{Name: "ana", changes: map[string]string{"001-x": "owner"}}
	writer := offeredKey{Name: "bob", changes: map[string]string{"001-x": "writer"}}
	if got := oneMachine(uiView{}, []offeredKey{review, review2}); got != "" {
		t.Errorf("two reviewers: %q", got)
	}
	for _, pair := range [][]offeredKey{{owner, review}, {writer, review}, {owner, writer}} {
		if got := oneMachine(uiView{}, pair); !strings.Contains(got, "anything signed here is signed at one machine") {
			t.Errorf("%s and %s: no notice", pair[0].Name, pair[1].Name)
		}
	}
}

// TestOnlyAKeyFileIsUsable is CLI-INV-130's first acting key: with no machine key, the first offered
// --key acts.
func TestOnlyAKeyFileIsUsable(t *testing.T) {
	t.Setenv("PROOFBOUND_KEY", "")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir()) // no machine key there
	bobPath, bob := identityKey(t)
	root := taskRepo(t)
	uiWrite(t, root, ".proofbound/keys/bob.pub", pbwarranty.PubLine(bob.Public().(ed25519.PublicKey)))
	uiCommit(t, root, "owner", "keys")
	s := newUIServer(root, "", "", 4242)
	s.keyPaths = []string{bobPath}
	keys, skipped := s.offeredKeys(context.Background())
	if len(keys) != 1 || keys[0].Name != "bob" || len(skipped) != 0 {
		t.Fatalf("offered %+v, skipped %v (an absent machine key is not a notice)", keys, skipped)
	}
	if k := s.chooseKey(httptest.NewRequest("GET", "/", nil), keys); k.path != bobPath {
		t.Errorf("the acting key: %q", k.path)
	}
}

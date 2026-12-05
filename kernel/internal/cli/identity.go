package cli

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"

	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// The acting key (docs/plans/r2-identity-from-key-spec.md, CLI-INV-130/131): the browser chooses, per
// request, which of the person's keys it acts with, and every signature and every check that names the
// viewer uses that key. The terminal never sets one, so its commands keep reading KeyPath().

type actingKeyCtx struct{}

// actingKey is the browser's choice for one request: a key file, or why the choice cannot be used
// (stale: the chosen key is no longer offered), in which case the page is read-only.
type actingKey struct {
	path  string
	stale string
	// offered is CLI-INV-130's list for this request, kept for the page's "Acting as" list; skipped
	// says why the other key files are not offered (code review M2).
	offered []offeredKey
	skipped []string
}

func withActingKey(ctx context.Context, k actingKey) context.Context {
	return context.WithValue(ctx, actingKeyCtx{}, k)
}

func actingKeyOf(ctx context.Context) (actingKey, bool) {
	k, ok := ctx.Value(actingKeyCtx{}).(actingKey)
	return k, ok
}

// signingKeyPath is the key a signature made under ctx uses: the browser's acting key, else the
// machine's key (PROOFBOUND_KEY or the default location).
func signingKeyPath(ctx context.Context) (string, error) {
	if k, ok := actingKeyOf(ctx); ok && k.stale != "" {
		return "", errors.New(k.stale) // never another key (code review M1)
	} else if ok && k.path != "" {
		return k.path, nil
	}
	return pbwarranty.KeyPath()
}

// loadSigningKey loads signingKeyPath's key with LoadKey's checks.
func loadSigningKey(ctx context.Context) (ed25519.PrivateKey, error) {
	path, err := signingKeyPath(ctx)
	if err != nil {
		return nil, err
	}
	return pbwarranty.LoadKey(path)
}

// namesOfKey is every name rev declares pub under, sorted.
func namesOfKey(ctx context.Context, root, rev string, pub ed25519.PublicKey) []string {
	var names []string
	for name, declared := range declaredKeys(ctx, root, rev) {
		if declared.Equal(pub) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

// issuerOf is CLI-INV-129: a warranty's issuer is the one name HEAD declares its signing key under.
// None leaves it empty (verification then refuses the undeclared key, W-INV-6); several are refused
// (W-INV-2), with the browser's words.
func issuerOf(ctx context.Context, root string, key ed25519.PrivateKey) (string, error) {
	pub := key.Public().(ed25519.PublicKey)
	names := namesOfKey(ctx, root, "HEAD", pub)
	if len(names) > 1 {
		return "", fmt.Errorf("your key %s is declared under more than one name (%s); keep one", pbwarranty.Fingerprint(pub), strings.Join(names, ", "))
	}
	if len(names) == 0 {
		return "", nil
	}
	return names[0], nil
}

// offeredKey is one key the page may act with (CLI-INV-130): declared under exactly one name at HEAD.
type offeredKey struct {
	Name        string `json:"name"`
	Fingerprint string `json:"fingerprint"`
	Roles       string `json:"roles,omitempty"`
	Acting      bool   `json:"acting"`
	path        string
	changes     map[string]string // change -> its role ("owner", "writer", "review"), for oneMachine
}

// offeredKeys is CLI-INV-130's list, worked out on every request: the machine's key, then each --key
// in the order given, each loaded with LoadKey's checks, de-duplicated by fingerprint, offered only when
// HEAD declares it under exactly one name. skipped says why the others are not offered.
func (s *uiServer) offeredKeys(ctx context.Context) (keys []offeredKey, skipped []string) {
	var paths []string
	if p, err := pbwarranty.KeyPath(); err == nil {
		paths = append(paths, p)
	}
	paths = append(paths, s.keyPaths...)
	seen := map[string]bool{}
	declared := declaredKeys(ctx, s.root, "HEAD") // once per request (code review L5)
	for i, p := range paths {
		key, err := pbwarranty.LoadKey(p)
		if err != nil {
			// The machine's own key may simply be absent; any other failure is said (code review M2).
			if _, statErr := os.Stat(p); i > 0 || !errors.Is(statErr, os.ErrNotExist) {
				skipped = append(skipped, printableUnit(p)+": "+printableUnit(err.Error()))
			}
			continue
		}
		pub := key.Public().(ed25519.PublicKey)
		fpr := pbwarranty.Fingerprint(pub)
		if seen[fpr] {
			continue
		}
		seen[fpr] = true
		var names []string
		for name, k := range declared {
			if k.Equal(pub) {
				names = append(names, name)
			}
		}
		sort.Strings(names)
		switch len(names) {
		case 1:
			keys = append(keys, offeredKey{Name: names[0], Fingerprint: fpr, path: p})
		case 0:
			skipped = append(skipped, printableUnit(p)+": key "+fpr+" is not declared in this repository")
		default:
			skipped = append(skipped, printableUnit(p)+": key "+fpr+" is declared under more than one name ("+strings.Join(names, ", ")+")")
		}
	}
	return keys, skipped
}

// actorCookie names the cookie that keeps the choice, per port like the token's.
func (s *uiServer) actorCookie() string { return s.cookieName() + "-actor" }

// chooseKey is the acting key for a request (CLI-INV-130): the cookie's choice when it is offered, a
// stale choice (read-only) when it is not; with no choice, the machine's key when offered, else the
// first offered --key.
func (s *uiServer) chooseKey(r *http.Request, keys []offeredKey) actingKey {
	if c, err := r.Cookie(s.actorCookie()); err == nil && c.Value != "" {
		for _, k := range keys {
			if constantEqual(c.Value, k.Fingerprint) {
				return actingKey{path: k.path}
			}
		}
		return actingKey{stale: "the key you chose, " + printableUnit(c.Value) + ", is no longer offered: choose again"}
	}
	if len(keys) == 0 {
		return actingKey{}
	}
	return actingKey{path: keys[0].path}
}

// keyRoles is a name's roles for the period (CLI-INV-130): the changes whose spec it owns, the changes it
// wrote a claiming commit of (C8's roles), and the changes it may review.
func keyRoles(v uiView, name string) (string, map[string]string) {
	owners := map[string][]string{}
	for _, pc := range v.Promises {
		owners[pc.Change] = pc.Owners
	}
	var owns, wrote, review []string
	changes := map[string][]auditCommit{}
	var order []string
	for _, c := range v.Report.Commits {
		if c.Class != classClaimed {
			continue
		}
		ch := v.States[c.Commit].Change
		if ch == "" {
			continue
		}
		if _, ok := changes[ch]; !ok {
			order = append(order, ch)
		}
		changes[ch] = append(changes[ch], c)
	}
	for _, ch := range order {
		if containsString(keyNames(owners[ch]), pbwarranty.KeyName(name)) {
			owns = append(owns, ch)
			continue
		}
		may := true
		for _, c := range changes[ch] {
			if ok, _ := eligible(name, c, nil); !ok {
				may = false
			}
		}
		if may {
			review = append(review, ch)
		} else {
			wrote = append(wrote, ch)
		}
	}
	held := map[string]string{}
	for _, ch := range owns {
		held[ch] = "owner"
	}
	for _, ch := range wrote {
		held[ch] = "writer"
	}
	for _, ch := range review {
		held[ch] = "review"
	}
	var parts []string
	if len(owns) > 0 {
		parts = append(parts, "spec owner of "+strings.Join(owns, ", "))
	}
	if len(wrote) > 0 {
		parts = append(parts, "writer of "+strings.Join(wrote, ", "))
	}
	if len(review) > 0 {
		parts = append(parts, "may review "+strings.Join(review, ", "))
	}
	if len(parts) == 0 {
		return "no change in this period", held
	}
	return strings.Join(parts, "; "), held
}

// oneMachine is CLI-INV-130's notice: the offered keys hold more than one role of the same change.
func oneMachine(v uiView, keys []offeredKey) string {
	if len(keys) < 2 {
		return ""
	}
	// Only when one change has two different roles among the keys (owner and writer, owner and
	// reviewer, writer and reviewer): two keys that may both only review are no conflict (code review M3).
	roles := map[string]map[string]bool{}
	for _, k := range keys {
		for ch, role := range k.changes {
			if roles[ch] == nil {
				roles[ch] = map[string]bool{}
			}
			roles[ch][role] = true
		}
	}
	for _, r := range roles {
		if len(r) > 1 {
			return oneMachineWords(keys)
		}
	}
	return ""
}

// oneMachineWords is the notice itself, the same in the terminal and on the page.
func oneMachineWords(keys []offeredKey) string {
	var names []string
	for _, k := range keys {
		names = append(names, k.Name)
	}
	return "this page holds the keys of " + strings.Join(names, ", ") + ": anything signed here is signed at one machine"
}

// jobContext is the context a background job (tests, agent, seal) runs under: the server's life, with
// the request's acting key, so a seal after a switch signs and commits as the acting key (code review H1).
func (s *uiServer) jobContext(r *http.Request) context.Context {
	if k, ok := actingKeyOf(r.Context()); ok {
		return withActingKey(s.life, k)
	}
	return s.life
}

// actorHeader carries, on every act, the fingerprint of the key the page was rendered with.
const actorHeader = "X-Proofbound-Actor"

// serveActor is POST /act/actor (CLI-INV-130): choose which offered key the page acts with.
func (s *uiServer) serveActor(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Fingerprint string `json:"fingerprint"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "malformed request"})
		return
	}
	if len(s.keyPaths) == 0 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "this page acts with one key: start it with --key to offer more"})
		return
	}
	k, _ := actingKeyOf(r.Context())
	for _, o := range k.offered {
		if constantEqual(req.Fingerprint, o.Fingerprint) {
			http.SetCookie(w, &http.Cookie{Name: s.actorCookie(), Value: o.Fingerprint, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
			writeJSON(w, http.StatusOK, map[string]string{"acting": o.Name, "fingerprint": o.Fingerprint})
			return
		}
	}
	writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "that key is not offered on this page"})
}

// pageCommitArgs is CLI-INV-132: the `-c` options a commit the page makes runs with, so it is
// attributed to the person whose key signed (the acting key), whatever the clone's git identity is, and
// carries a commit signature only when the clone signs with that same key. note says when it is made
// unsigned. With no usable key, nothing is set (the commit is the clone's, as before).
func pageCommitArgs(ctx context.Context, root string) (args []string, note string) {
	a := localActor(ctx, root)
	if a.key == nil || a.Name == "" {
		return nil, ""
	}
	name := a.Name
	email := strings.TrimSpace(gitOutput(ctx, root, "config", "--get", "user.email"))
	if local, _, ok := strings.Cut(email, "@"); !ok || pbwarranty.KeyName(local) != pbwarranty.KeyName(name) {
		email = name + "@users.proofbound.invalid"
	}
	for _, k := range []string{"user", "author", "committer"} {
		args = append(args, "-c", k+".name="+name, "-c", k+".email="+email)
	}
	if strings.TrimSpace(gitOutput(ctx, root, "config", "--type=bool", "--get", "commit.gpgsign")) == "true" && !clonesSignsWith(ctx, root, a.key) {
		args = append(args, "-c", "commit.gpgsign=false")
		note = "committed unsigned: this clone signs commits with another key"
	}
	return args, note
}

// clonesSignsWith is whether the clone's commit signing key is key: SSH signing with a key file that
// holds it (as `keys git-sign` writes).
func clonesSignsWith(ctx context.Context, root string, key ed25519.PrivateKey) bool {
	if strings.TrimSpace(gitOutput(ctx, root, "config", "--get", "gpg.format")) != "ssh" {
		return false
	}
	path := strings.TrimSpace(gitOutput(ctx, root, "config", "--get", "user.signingkey"))
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		if home, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(home, rest)
		}
	}
	if path == "" {
		return false
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	data, err := os.ReadFile(path)
	return err == nil && sameOpenSSHKey(data, key)
}

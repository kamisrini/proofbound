package cli

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"path"
	"strings"
	"sync"

	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// offHistory answers the off-limits questions about one tip's history and remembers what it read. A
// command that asks about many commits of one range shares one (withOffHistory), so its cost is one walk
// of the history, not one for each commit. Everything kept is about immutable commits.
type offHistory struct {
	root, tip string
	mu        sync.Mutex
	order     []string // every commit at or before tip, parents first
	parents   map[string][]string
	touches   map[string]*offTouches // by the paths asked about
	lists     map[string]offListAt   // by commit:file
	agents    map[string]bool        // names a coding agent
	signers   map[string]string      // the ed25519 key in the commit's SSH signature, or ""
}

type offListAt struct {
	patterns []string
	invalid  string
}

type offCommit struct {
	sha   string
	merge bool
	files map[string]string // path changed: the blob it became ("" when deleted)
}

// offTouches is every commit that changed one of some paths, newest first.
type offTouches struct {
	commits []offCommit
	at      map[string][]uint64 // for each commit of the history: which of commits are at or before it
}

type offHistoryKey struct{}

// withOffHistory makes every off-limits question about a commit in head's history share one reading.
func withOffHistory(ctx context.Context, root, head string) context.Context {
	if h, ok := ctx.Value(offHistoryKey{}).(*offHistory); ok && h.root == root && h.tip == head {
		return ctx
	}
	return context.WithValue(ctx, offHistoryKey{}, newOffHistory(root, head))
}

func newOffHistory(root, tip string) *offHistory {
	return &offHistory{root: root, tip: tip, touches: map[string]*offTouches{}, lists: map[string]offListAt{}, agents: map[string]bool{}, signers: map[string]string{}}
}

// offHistoryFor is the shared history when it holds rev, else one of rev's own. It returns locked.
func offHistoryFor(ctx context.Context, root, rev string) *offHistory {
	if h, ok := ctx.Value(offHistoryKey{}).(*offHistory); ok && h.root == root {
		h.mu.Lock()
		if h.tip == rev {
			return h
		}
		h.load(ctx)
		if _, ok := h.parents[rev]; ok {
			return h
		}
		h.mu.Unlock()
	}
	h := newOffHistory(root, rev)
	h.mu.Lock()
	return h
}

// load reads the commit graph, once.
func (h *offHistory) load(ctx context.Context) {
	if h.parents != nil {
		return
	}
	h.parents = map[string][]string{}
	for _, line := range strings.Split(gitOutput(ctx, h.root, "rev-list", "--topo-order", "--parents", "--end-of-options", h.tip), "\n") {
		if f := strings.Fields(line); len(f) > 0 {
			h.order = append(h.order, f[0])
			h.parents[f[0]] = f[1:]
		}
	}
	for i, j := 0, len(h.order)-1; i < j; i, j = i+1, j-1 {
		h.order[i], h.order[j] = h.order[j], h.order[i]
	}
}

// touching is every commit in the history that changed one of paths. The full history: git's default
// walk would skip a person's version a merge left out.
func (h *offHistory) touching(ctx context.Context, paths []string) *offTouches {
	key := strings.Join(paths, "\x00")
	if t := h.touches[key]; t != nil {
		return t
	}
	t := &offTouches{}
	args := append([]string{"--literal-pathspecs", "-c", "core.quotePath=false", "-c", "log.showRoot=true", "-c", "log.follow=false", "log", "--full-history", "--topo-order", "-m", "--raw", "--no-abbrev", "--no-renames", "--format=%x00%H %P", "--end-of-options", h.tip, "--"}, paths...)
	index := map[string]int{}
	for _, rec := range strings.Split(gitOutput(ctx, h.root, args...), "\x00") {
		lines := strings.Split(rec, "\n")
		// -m repeats a merge once for each parent, and may add " (from <parent>)".
		f := strings.Fields(lines[0])
		if len(f) == 0 {
			continue
		}
		i, ok := index[f[0]]
		if !ok {
			i = len(t.commits)
			index[f[0]] = i
			t.commits = append(t.commits, offCommit{sha: f[0], merge: len(f) > 2, files: map[string]string{}})
		}
		for _, l := range lines[1:] {
			meta, p, ok := strings.Cut(l, "\t")
			if m := strings.Fields(meta); ok && len(m) == 5 {
				blob := m[3]
				if m[4] == "D" {
					blob = ""
				}
				t.commits[i].files[p] = blob
			}
		}
	}
	h.touches[key] = t
	return t
}

// reach is which of t's commits are at or before each commit of the history.
func (h *offHistory) reach(ctx context.Context, t *offTouches) map[string][]uint64 {
	if t.at != nil {
		return t.at
	}
	h.load(ctx)
	index := map[string]int{}
	for i, c := range t.commits {
		index[c.sha] = i
	}
	t.at = make(map[string][]uint64, len(h.order))
	for _, sha := range h.order {
		var bits []uint64
		own := false // a set shared with a parent is never written to
		for _, p := range h.parents[sha] {
			from := t.at[p]
			switch {
			case bits == nil:
				bits = from
			case from != nil:
				if !own {
					bits, own = append([]uint64(nil), bits...), true
				}
				for i := range from {
					bits[i] |= from[i]
				}
			}
		}
		if i, ok := index[sha]; ok {
			next := make([]uint64, (len(t.commits)+63)/64)
			copy(next, bits)
			next[i/64] |= 1 << (i % 64)
			bits = next
		}
		t.at[sha] = bits
	}
	return t.at
}

// atOrBefore reports whether t's commit i is rev or an ancestor of it.
func (h *offHistory) atOrBefore(ctx context.Context, t *offTouches, i int, rev string) bool {
	if rev == h.tip {
		return true
	}
	bits := h.reach(ctx, t)[rev]
	return bits != nil && bits[i/64]&(1<<(i%64)) != 0
}

// list reads file at a commit.
func (h *offHistory) list(ctx context.Context, sha, file string) offListAt {
	key := sha + ":" + file
	l, ok := h.lists[key]
	if !ok {
		if raw, err := gitBytes(ctx, h.root, "show", key); err == nil { // else it is not there
			l.patterns, l.invalid = offLines(file, raw)
		}
		h.lists[key] = l
	}
	return l
}

// notAPerson is the fast lane's rule for one commit (notAPersonCommit): it names a coding agent, or its
// signature holds a key that was ever declared as a machine's (ag-, fl-, ops-) by rev. The key is read
// from the signature itself, so a retired key still counts and no machine needs ssh-keygen to see it;
// a forged signature only makes the commit count as an agent's.
func (h *offHistory) notAPerson(ctx context.Context, rev, sha string) bool {
	named, ok := h.agents[sha]
	if !ok {
		named = commitHasAgent(ctx, h.root, sha)
		h.agents[sha] = named
	}
	if named {
		return true
	}
	signer, ok := h.signers[sha]
	if !ok {
		raw, _ := gitBytes(ctx, h.root, "cat-file", "commit", sha)
		signer = sshSignatureKey(raw)
		h.signers[sha] = signer
	}
	if signer == "" {
		return false
	}
	t := h.touching(ctx, []string{pbwarranty.KeysDir})
	for i, c := range t.commits {
		for p, blob := range c.files {
			name, ok := strings.CutSuffix(path.Base(p), ".pub")
			if !ok || blob == "" || path.Dir(p) != pbwarranty.KeysDir || !isMachineKey(name) || !h.atOrBefore(ctx, t, i, rev) {
				continue
			}
			if raw, err := gitBytes(ctx, h.root, "cat-file", "blob", blob); err == nil && string(parsePubLine(raw)) == signer {
				return true
			}
		}
	}
	return false
}

// parsePubLine reads a declared key file: exactly one PubLine, or nil.
func parsePubLine(raw []byte) ed25519.PublicKey {
	hexKey, ok := strings.CutPrefix(string(raw), "ed25519 ")
	hexKey, ok2 := strings.CutSuffix(hexKey, "\n")
	pub, err := hex.DecodeString(hexKey)
	if !ok || !ok2 || err != nil || len(pub) != ed25519.PublicKeySize || hex.EncodeToString(pub) != hexKey {
		return nil
	}
	return pub
}

// sshSignatureKey is the ed25519 key a commit object's SSH signature says made it, or "". It is not a
// check of the signature.
func sshSignatureKey(commit []byte) string {
	head, _, _ := bytes.Cut(commit, []byte("\n\n"))
	var b64 strings.Builder
	in := false
	for _, line := range strings.Split(string(head), "\n") {
		if !strings.HasPrefix(line, " ") {
			in = strings.HasPrefix(line, "gpgsig")
			continue
		}
		if in && !strings.HasPrefix(line, " -----") {
			b64.WriteString(strings.TrimSpace(line))
		}
	}
	blob, err := base64.StdEncoding.DecodeString(b64.String())
	if err != nil {
		return ""
	}
	// SSHSIG, a version, then the public key: "ssh-ed25519" and 32 bytes, each with its length.
	prefix := []byte("SSHSIG\x00\x00\x00\x01\x00\x00\x00\x33\x00\x00\x00\x0bssh-ed25519\x00\x00\x00\x20")
	rest, ok := bytes.CutPrefix(blob, prefix)
	if !ok || len(rest) < ed25519.PublicKeySize {
		return ""
	}
	return string(rest[:ed25519.PublicKeySize])
}

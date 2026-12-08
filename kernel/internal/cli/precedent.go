package cli

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/kamisrini/proofbound/kernel/internal/connector/git/gitcmd"
	connectorintent "github.com/kamisrini/proofbound/kernel/internal/connector/intent"
	intentsdd "github.com/kamisrini/proofbound/kernel/internal/connector/intent/sdd"
	connectorreviews "github.com/kamisrini/proofbound/kernel/internal/connector/reviews"
	"github.com/kamisrini/proofbound/kernel/internal/core"
	"github.com/kamisrini/proofbound/kernel/internal/store"
)

// The precedent ledger (docs/plans/p10-precedent-ledger-spec.md, VD-p10-precedent-ledger-2026-12-08,
// CLI-INV-159..168). A remembered decision is a person's signed per-hunk accept or reject in an AREA or
// TESTS record, read across history: it only informs. A standing precedent is a person's explicit,
// signed, expiring statement that a kind of review question is settled: it informs the Review bench
// and, in the fast lane, may stand in for the rule it answered. This file holds what every part
// reads: the records, the patterns, matching, and whether a precedent is live at a point.

const (
	precedentSchema       = "proofbound.precedent.v1"
	precedentRevokeSchema = "proofbound.precedent-revocation.v1"
	precedentsDir         = ".proofbound/precedents/"
	precedentArea         = "area"
	precedentUntested     = "untested"
	// precedentMaxCovered is how many changed lines of one unit untested precedents may cover (r1 H2).
	precedentMaxCovered = 20
	// precedentMinPrefix is a line prefix's least length, in bytes.
	precedentMinPrefix = 3
	// precedentSoonDays is when Now starts saying a standing precedent expires.
	precedentSoonDays = 7
	// precedentShown is how many remembered decisions a question shows before "and N more".
	precedentShown = 3
	noReasonGiven  = "(no reason given)"
	precedentReach = "applies to every change"
)

func precedentPath(id string) string { return precedentsDir + id + ".json" }

// revocationPath is where a revocation of digest lives, beside the record (§1.2).
func revocationPath(id, digest string) string {
	return precedentsDir + id + ".revoked-" + short(digest, 12) + ".json"
}

// precedentReason is the reason an fl- seal writes for a hunk or part a precedent stood in for.
func precedentReason(id, digest string) string { return "precedent " + id + "@" + short(digest, 12) }

// parsePrecedentReason reads precedentReason's form: the id and the digest's first 12 characters.
func parsePrecedentReason(reason string) (id, digest12 string, ok bool) {
	rest, ok := strings.CutPrefix(reason, "precedent ")
	if !ok {
		return "", "", false
	}
	id, digest12, ok = strings.Cut(rest, "@")
	return id, digest12, ok && waiverIDRE.MatchString(id) && len(digest12) == 12
}

// recordRef cites one record by path and the sha256 of its bytes.
type recordRef struct {
	Path   string `json:"path"`
	Digest string `json:"digest"`
}

// precedent is one standing precedent record (proofbound.precedent.v1), with what its file and the
// history at the point it was read add: its digest, the commit that added that digest and its date.
type precedent struct {
	ID         string     `json:"id"`
	Kind       string     `json:"kind"`
	Paths      []string   `json:"paths"`
	Prefixes   []string   `json:"line_prefixes"`
	From       string     `json:"from"`
	FromRecord recordRef  `json:"from_record"`
	FromHunks  []areaHunk `json:"from_hunks"`
	Reason     string     `json:"reason"`
	By         string     `json:"by"`
	Expires    string     `json:"expires"`
	Digest     string     `json:"digest"`
	File       string     `json:"file"`
	// Added is the commit that added this digest at the point it was read, Created its committer date
	// (r1 L3: the local clock is never trusted).
	Added   string `json:"added_in,omitempty"`
	Created string `json:"created,omitempty"`
}

// checkPrecedentPattern is §2.1: an exact repository path, or a path with at least one directory
// segment whose last segment holds exactly one `*`.
func checkPrecedentPattern(p string) error {
	switch {
	case p == "":
		return errors.New("is empty")
	case strings.HasPrefix(p, "/"):
		return errors.New("is absolute")
	case strings.HasSuffix(p, "/"):
		return errors.New("names a directory, not a file")
	case strings.Contains(p, "**"):
		return errors.New("uses **; a precedent's pattern is narrow")
	}
	if err := checkAreaPattern(p); err != nil {
		return err
	}
	n := strings.Count(p, "*")
	if n == 0 {
		return nil
	}
	dir, last := path.Split(p)
	switch {
	case n > 1:
		return errors.New("holds more than one *")
	case dir == "":
		return errors.New("puts a * at the root; name a directory first")
	case !strings.Contains(last, "*"):
		return errors.New("puts a * in a directory segment; only the last segment may hold one")
	}
	return nil
}

// precedentPatternMatch matches literally, in Go (§2.1): an exact pattern is the path; a pattern with
// a `*` matches a path in the same directory whose name fits the last segment.
func precedentPatternMatch(pattern, file string) bool {
	if !strings.Contains(pattern, "*") {
		return pattern == file
	}
	pd, pl := path.Split(pattern)
	fd, fl := path.Split(file)
	return pd == fd && matchStar(pl, fl)
}

func anyPatternMatch(patterns []string, file string) bool {
	for _, p := range patterns {
		if precedentPatternMatch(p, file) {
			return true
		}
	}
	return false
}

// protectedNames are file names housekeepingPath or agentInstructionPath treat specially wherever
// they sit, so a `*` segment that can name one reaches a path never asked about or never eligible.
var protectedNames = []string{"claude.md", "claude.local.md", "agents.md", "gemini.md", ".cursorrules", ".gitignore", "copilot-instructions.md"}

// patternReachesProtected is set-time check 4 (r2 H1): why pattern can match a housekeeping path or a
// trust input, "" when it cannot.
func patternReachesProtected(p string) string {
	if !strings.Contains(p, "*") {
		switch {
		case housekeepingPath(p):
			return "is a housekeeping path, which is never asked about"
		case trustPath(p, nil):
			return "is a trust input, which the fast lane never admits"
		}
		return ""
	}
	dir, last := path.Split(p)
	probe := dir + "x"
	switch {
	case housekeepingPath(probe):
		return "reaches housekeeping paths, which are never asked about"
	case trustPath(probe, nil):
		return "reaches trust inputs, which the fast lane never admits"
	}
	pre, suf, _ := strings.Cut(strings.ToLower(last), "*")
	for _, end := range []string{".md", ".markdown"} {
		if strings.HasSuffix(suf, end) || strings.HasSuffix(end, suf) {
			return "can match a " + end + " file, which is housekeeping"
		}
	}
	for _, name := range protectedNames {
		if strings.HasPrefix(name, pre) && strings.HasSuffix(name, suf) && len(name) >= len(pre)+len(suf) {
			return "can match " + name + ", which is never asked about or never eligible"
		}
	}
	return ""
}

// checkLinePrefix is a prefix's shape: at least precedentMinPrefix bytes, not whitespace alone, one line.
func checkLinePrefix(p string) error {
	switch {
	case len(p) < precedentMinPrefix:
		return fmt.Errorf("is shorter than %d characters", precedentMinPrefix)
	case strings.TrimSpace(p) == "":
		return errors.New("is whitespace alone")
	case strings.ContainsAny(p, "\n\r\x00"):
		return errors.New("is more than one line")
	}
	return nil
}

// changedLines are a part's changed lines (r2 H2): every `+` and every `-` line of its -U0 hunk, with
// their marker, the `@@` header and `\ No newline` lines left out.
func changedLines(hunk []byte) []string {
	var out []string
	for i, l := range strings.Split(string(hunk), "\n") {
		if i == 0 && strings.HasPrefix(l, "@@") {
			continue
		}
		if strings.HasPrefix(l, "+") || strings.HasPrefix(l, "-") {
			out = append(out, l)
		}
	}
	return out
}

// linesMatchPrefixes is the prefix rule (§2.2): every changed line, tested on its text after the
// one-character marker and leading whitespace, starts with one of the prefixes; no lines never match.
func linesMatchPrefixes(lines, prefixes []string) bool {
	if len(lines) == 0 || len(prefixes) == 0 {
		return false
	}
	for _, l := range lines {
		if len(l) == 0 {
			return false
		}
		text := strings.TrimLeft(l[1:], " \t")
		if !hasAnyPrefix(text, prefixes) {
			return false
		}
	}
	return true
}

func hasAnyPrefix(s string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// unitPartLines rebuilds one part's changed lines from its unit's -U0 diff (r2 H2): the hunk of path
// whose label is lines. ok is false when no hunk has that label.
func unitPartLines(ctx context.Context, root string, u reviewUnit, file, lines string) ([]string, bool) {
	raw, err := gitBytes(ctx, root, "--literal-pathspecs", "diff", "-U0", "--no-renames", "--no-ext-diff", "--no-color", u.From, u.Commit, "--", file)
	if err != nil {
		return nil, false
	}
	_, hunks := splitHunks(raw)
	for _, h := range hunks {
		if label, ok := hunkLines(firstLine(string(h))); ok && label == lines {
			return changedLines(h), true
		}
	}
	return nil, false
}

// precQuestion is one area or untested question, as matching sees it (§2.2).
type precQuestion struct {
	Kind, Path, Lines string
	// Result is the part's sweep result (untested only); Changed its changed lines.
	Result  string
	Changed []string
	// Forced is a hunk the draft must reconsider because a covered review rejected it (r1 M3).
	Forced bool
}

// precedentMatches is §2.2 for a standing precedent.
func precedentMatches(p precedent, q precQuestion) bool {
	if q.Forced || p.Kind != q.Kind || !anyPatternMatch(p.Paths, q.Path) {
		return false
	}
	if p.Kind == precedentUntested {
		return q.Result == testsNotCaught && linesMatchPrefixes(q.Changed, p.Prefixes)
	}
	return true
}

// rememberedMatches is §2.2 for a remembered decision: its own exact path, no prefix test.
func rememberedMatches(r rememberedDecision, q precQuestion) bool {
	return !q.Forced && r.Kind == q.Kind && r.Path == q.Path
}

// precedentFieldNames are the record's fields (recordFields), in one place.
func precedentRecordFields(p precedent) (map[string]any, error) {
	str := func(v any) (string, error) {
		raw, err := canonicalJSON(v)
		return string(raw), err
	}
	paths, err := str(p.Paths)
	if err != nil {
		return nil, err
	}
	prefixes := p.Prefixes
	if prefixes == nil {
		prefixes = []string{}
	}
	pre, err := str(prefixes)
	if err != nil {
		return nil, err
	}
	rec, err := str(p.FromRecord)
	if err != nil {
		return nil, err
	}
	hunks, err := str(p.FromHunks)
	if err != nil {
		return nil, err
	}
	return map[string]any{"schema": precedentSchema, "id": p.ID, "kind": p.Kind, "paths": paths, "line_prefixes": pre, "from": p.From,
		"from_record": rec, "from_hunks": hunks, "reason": p.Reason, "by": p.By, "expires": p.Expires}, nil
}

// parsePrecedentFields reads a verified record's fields into a precedent, checking every rule a
// record must hold whoever wrote it: its kind, narrow patterns, prefixes, a commit id and a date.
func parsePrecedentFields(fields map[string]string) (precedent, error) {
	p := precedent{ID: fields["id"], Kind: fields["kind"], From: fields["from"], Reason: printableUnit(fields["reason"]), By: fields["by"], Expires: fields["expires"]}
	strict := func(raw string, v any) error {
		dec := json.NewDecoder(strings.NewReader(raw))
		dec.DisallowUnknownFields()
		return dec.Decode(v)
	}
	if err := strict(fields["paths"], &p.Paths); err != nil || len(p.Paths) == 0 {
		return p, errors.New("its paths are unreadable")
	}
	if err := strict(fields["line_prefixes"], &p.Prefixes); err != nil {
		return p, errors.New("its line prefixes are unreadable")
	}
	if err := strict(fields["from_record"], &p.FromRecord); err != nil {
		return p, errors.New("its from_record is unreadable")
	}
	if err := strict(fields["from_hunks"], &p.FromHunks); err != nil {
		return p, errors.New("its from_hunks are unreadable")
	}
	switch {
	case !waiverIDRE.MatchString(p.ID) || len(p.ID) > 64:
		return p, errors.New("its id is not a precedent id")
	case p.Kind != precedentArea && p.Kind != precedentUntested:
		return p, fmt.Errorf("its kind %q is neither area nor untested", printableUnit(p.Kind))
	case !sha40RE.MatchString(p.From):
		return p, errors.New("its from is not a commit id")
	case p.Kind == precedentUntested && len(p.Prefixes) == 0:
		return p, errors.New("an untested precedent names no line prefix")
	case p.Kind == precedentArea && len(p.Prefixes) > 0:
		return p, errors.New("an area precedent names line prefixes")
	}
	for _, pat := range p.Paths {
		if err := checkPrecedentPattern(pat); err != nil {
			return p, fmt.Errorf("its pattern %q %v", printableUnit(pat), err)
		}
		if why := patternReachesProtected(pat); why != "" {
			return p, fmt.Errorf("its pattern %q %s", printableUnit(pat), why)
		}
	}
	for _, pre := range p.Prefixes {
		if err := checkLinePrefix(pre); err != nil {
			return p, fmt.Errorf("its line prefix %q %v", printableUnit(pre), err)
		}
	}
	if d, err := time.Parse("2006-01-02", p.Expires); err != nil || d.Format("2006-01-02") != p.Expires {
		return p, errors.New("its expiry is not a date")
	}
	return p, nil
}

// precedentEntry is one precedent file at a point: the precedent, and why it does not count there
// ("" when it verifies with a person's key declared at the point).
type precedentEntry struct {
	P       precedent
	Problem string
}

// precMemo memoizes what reads only git, per repository and commit: history never changes under a
// commit id.
var precMemo = struct {
	sync.Mutex
	m map[string]any
}{m: map[string]any{}}

func precMemoGet[T any](key string, compute func() T) T {
	precMemo.Lock()
	if v, ok := precMemo.m[key]; ok {
		precMemo.Unlock()
		return v.(T)
	}
	precMemo.Unlock()
	v := compute()
	precMemo.Lock()
	if len(precMemo.m) > 4096 {
		precMemo.m = map[string]any{}
	}
	precMemo.m[key] = v
	precMemo.Unlock()
	return v
}

// resolvedPoint is rev as a commit id ("" when it is none).
func resolvedPoint(ctx context.Context, root, rev string) string {
	if sha40RE.MatchString(rev) {
		return rev
	}
	sha, err := resolveCommit(ctx, root, rev)
	if err != nil {
		return ""
	}
	return sha
}

// readPrecedentsAt is every precedent file in x's tree, sorted by id, each verified against x's keys.
func readPrecedentsAt(ctx context.Context, root, x string) []precedentEntry {
	x = resolvedPoint(ctx, root, x)
	if x == "" {
		return nil
	}
	return precMemoGet("prec\x00"+root+"\x00"+x, func() []precedentEntry {
		var out []precedentEntry
		var keys map[string]ed25519.PublicKey
		for _, rel := range strings.Split(gitOutput(ctx, root, "ls-tree", "--name-only", x, "--", precedentsDir), "\n") {
			rel = strings.TrimSpace(rel)
			id, ok := strings.CutSuffix(strings.TrimPrefix(rel, precedentsDir), ".json")
			if !ok || !strings.HasPrefix(rel, precedentsDir) || !waiverIDRE.MatchString(id) {
				continue
			}
			oid := strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", x+":"+rel))
			data, err := gitBytes(ctx, root, "cat-file", "blob", oid)
			if err != nil {
				continue
			}
			if keys == nil {
				keys = declaredKeys(ctx, root, x)
			}
			e := precedentEntry{P: precedent{ID: id, Digest: sha256Hex(data), File: rel}}
			fields, err := verifyRecord(data, precedentSchema, keys)
			switch {
			case err != nil:
				e.Problem = "it does not verify with a key declared here: " + err.Error()
			case isMachineKey(fields["by"]):
				e.Problem = "it is signed by " + fields["by"] + ", a verifier's or an agent's key, never a person's"
			case fields["id"] != id:
				e.Problem = "its id does not match its file name"
			default:
				p, perr := parsePrecedentFields(fields)
				p.Digest, p.File = e.P.Digest, rel
				e.P = p
				if perr != nil {
					e.Problem = perr.Error()
				}
			}
			e.P.Added = addedIn(ctx, root, x, rel, oid)
			e.P.Created = commitDay(ctx, root, e.P.Added)
			out = append(out, e)
		}
		sort.Slice(out, func(i, j int) bool { return out[i].P.ID < out[j].P.ID })
		return out
	})
}

// precedentAt is the precedent with id in x's tree that verifies, and whether it is there.
func precedentAt(ctx context.Context, root, x, id string) (precedentEntry, bool) {
	for _, e := range readPrecedentsAt(ctx, root, x) {
		if e.P.ID == id {
			return e, true
		}
	}
	return precedentEntry{}, false
}

// addedIn is the commit, in x's history, that brought blob oid to rel ("" when none is found).
func addedIn(ctx context.Context, root, x, rel, oid string) string {
	for _, c := range strings.Fields(gitOutput(ctx, root, "--literal-pathspecs", "log", "--format=%H", "--end-of-options", x, "--", rel)) {
		if strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", c+":"+rel)) != oid {
			continue
		}
		if strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", c+"^1:"+rel)) != oid {
			return c
		}
	}
	return ""
}

// dirHistory is every blob ever committed under dir in a commit reachable from x, oldest first (the
// same reading as recordHistory, for another directory).
func dirHistory(ctx context.Context, root, x, dir string) []histRecord {
	raw, err := gitBytes(ctx, root, "log", "--full-history", "--reverse", "--no-merges", "--raw", "--no-abbrev", "--no-renames", "-z", "--format=C%H", x, "--", dir)
	if err != nil {
		return nil
	}
	return parseRawHistory(raw)
}

// precRevocation is one verifying revocation ever committed: the digest it kills, who and where.
type precRevocation struct {
	ID     string `json:"id"`
	Digest string `json:"digest"`
	Reason string `json:"reason"`
	By     string `json:"by"`
	Commit string `json:"commit"`
}

// precedentRevocations are the digests a verifying revocation ever committed in x's history kills
// (§1.2, r2 M1): deleting the revocation file later revives nothing. A revocation is checked against
// the keys declared at its commit or that commit's parent (revoking only ever kills).
func precedentRevocations(ctx context.Context, root, x string) map[string]precRevocation {
	x = resolvedPoint(ctx, root, x)
	if x == "" {
		return nil
	}
	return precMemoGet("revoked\x00"+root+"\x00"+x, func() map[string]precRevocation {
		out := map[string]precRevocation{}
		for _, h := range dirHistory(ctx, root, x, precedentsDir) {
			if !strings.Contains(path.Base(h.path), ".revoked-") {
				continue
			}
			data, err := gitBytes(ctx, root, "cat-file", "blob", h.blob)
			if err != nil {
				continue
			}
			keys := declaredKeys(ctx, root, h.commit)
			if parent := strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", h.commit+"^1")); len(parent) == 40 {
				for n, k := range declaredKeys(ctx, root, parent) {
					if _, ok := keys[n]; !ok {
						keys[n] = k
					}
				}
			}
			fields, err := verifyRecord(data, precedentRevokeSchema, keys)
			if err != nil || !hex64RE.MatchString(fields["digest"]) {
				continue
			}
			if _, seen := out[fields["digest"]]; !seen {
				out[fields["digest"]] = precRevocation{ID: fields["id"], Digest: fields["digest"], Reason: printableUnit(fields["reason"]), By: fields["by"], Commit: h.commit}
			}
		}
		return out
	})
}

// rememberedDecision is one person's per-hunk decision in an AREA or TESTS record (§1.1).
type rememberedDecision struct {
	Kind     string `json:"kind"` // area or untested
	Commit   string `json:"commit"`
	Path     string `json:"path"`
	Lines    string `json:"lines"`
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
	Result   string `json:"result,omitempty"`
	By       string `json:"by"`
	Record   string `json:"record"`
	Digest   string `json:"record_sha256"`
	In       string `json:"committed_in"`
	Date     string `json:"date"`
	// From and Covers are a review of the whole change's unit (v2 records), for rebuilding its parts.
	From   string `json:"from,omitempty"`
	Covers string `json:"covers,omitempty"`
	order  int
}

// unit is the review unit the decision's record judged.
func (r rememberedDecision) unit(ctx context.Context, root string) reviewUnit {
	if r.From != "" {
		var covers []string
		_ = json.Unmarshal([]byte(r.Covers), &covers)
		if u, err := coveringUnit(ctx, root, r.From, r.Commit, covers); err == nil {
			return u
		}
	}
	return oneCommitUnit(ctx, root, r.Commit)
}

// rememberedDecisions are every remembered decision in x's history, oldest first: each per-hunk
// accept or reject of an AREA or TESTS record blob ever committed (--full-history, so deleting a
// record erases nothing) that verifies with a key declared at its commit's first parent and was signed
// by a person's key (never fl- or ag-).
func rememberedDecisions(ctx context.Context, root, x string) []rememberedDecision {
	x = resolvedPoint(ctx, root, x)
	if x == "" {
		return nil
	}
	return precMemoGet("remembered\x00"+root+"\x00"+x, func() []rememberedDecision {
		var out []rememberedDecision
		seen := map[string]bool{}
		keysCache := map[string]map[string]ed25519.PublicKey{}
		for i, h := range precHistory(ctx, root, x) {
			base := strings.TrimPrefix(h.path, verdictsDir)
			kind := ""
			switch {
			case strings.HasPrefix(base, "AREA-") && strings.HasSuffix(base, ".json"):
				kind = precedentArea
			case strings.HasPrefix(base, "TESTS-") && strings.HasSuffix(base, ".json"):
				kind = precedentUntested
			default:
				continue
			}
			data, err := gitBytes(ctx, root, "cat-file", "blob", h.blob)
			if err != nil {
				continue
			}
			schema := recordSchema(data)
			if kind == precedentArea && schema != areaSchema && schema != areaSchemaV2 || kind == precedentUntested && schema != testsSchema && schema != testsSchemaV2 {
				continue
			}
			parent := strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", h.commit+"^1"))
			if len(parent) != 40 {
				continue
			}
			if keysCache[parent] == nil {
				keysCache[parent] = declaredKeys(ctx, root, parent)
			}
			fields, err := verifyRecord(data, schema, keysCache[parent])
			if err != nil || isMachineKey(fields["by"]) || !sha40RE.MatchString(fields["commit"]) {
				continue
			}
			base0 := rememberedDecision{Kind: kind, Commit: fields["commit"], By: fields["by"], Record: h.path, Digest: sha256Hex(data), In: h.commit, Date: commitDay(ctx, root, h.commit), From: fields["from"], Covers: fields["covers"], order: i}
			add := func(p, lines, decision, reason, result string) {
				if decision != "accept" && decision != "reject" {
					return
				}
				r := base0
				r.Path, r.Lines, r.Decision, r.Reason, r.Result = p, lines, decision, printableUnit(strings.TrimSpace(reason)), result
				if r.Reason == "" {
					r.Reason = noReasonGiven
				}
				k := strings.Join([]string{r.Kind, r.Commit, r.Path, r.Lines, r.Decision, r.By, r.Reason}, "\x00")
				if seen[k] {
					return
				}
				seen[k] = true
				out = append(out, r)
			}
			if kind == precedentArea {
				var ds []areaDecision
				_ = json.Unmarshal([]byte(fields["hunks"]), &ds)
				for _, d := range ds {
					add(d.Path, d.Lines, d.Decision, d.Reason, "")
				}
				continue
			}
			var hs []testsHunk
			_ = json.Unmarshal([]byte(fields["hunks"]), &hs)
			for _, hk := range hs {
				add(hk.Path, hk.Lines, hk.Decision, hk.Reason, hk.Result)
			}
		}
		return out
	})
}

// precEnv is what a precedent's life reads besides git: the record, for its promise (§2.4), and,
// for HEAD, the promises the caller already computed (the UI's view).
type precEnv struct {
	root   string
	ledger *store.Store
	head   string
	// headPromises are the promises at head, used for that point instead of the record.
	headPromises []promiseChange
	events       []promiseEvent
	eventsErr    error
	eventsRead   bool
	live         map[string]string
	// specs reads spec revisions from git at a point (built on first use).
	specs   *intentsdd.Provider
	specsAx map[string]specRevisions
}

func newPrecEnv(root string, ledger *store.Store) *precEnv {
	return &precEnv{root: root, ledger: ledger, live: map[string]string{}}
}

// withHead makes env answer head's promises from promises (a view already computed from the record).
func (env *precEnv) withHead(head string, promises []promiseChange) *precEnv {
	env.head, env.headPromises = head, promises
	return env
}

// liveAt is §2.3: "" when p (by its digest) is live at x, else why it is not.
func (env *precEnv) liveAt(ctx context.Context, p precedent, x string) string {
	x = resolvedPoint(ctx, env.root, x)
	if x == "" {
		return "the point it is judged at is not a commit"
	}
	k := x + "\x00" + p.Digest
	if why, ok := env.live[k]; ok {
		return why
	}
	why := env.judgeLive(ctx, p, x)
	env.live[k] = why
	return why
}

func (env *precEnv) judgeLive(ctx context.Context, p precedent, x string) string {
	root := env.root
	e, ok := precedentAt(ctx, root, x, p.ID)
	switch {
	case !ok:
		return "it is not in the tree at " + short(x, 12)
	case e.P.Digest != p.Digest:
		return fmt.Sprintf("another version of it (%s) is in the tree at %s", short(e.P.Digest, 12), short(x, 12))
	case e.Problem != "":
		return e.Problem
	}
	p = e.P
	day := commitDay(ctx, root, x)
	if day == "" || day >= p.Expires {
		return "it expired on " + p.Expires
	}
	start, err := time.Parse("2006-01-02", p.Created)
	switch {
	case err != nil:
		// Fail closed (code round L1): an undatable add cannot be held to the 90-day cap.
		return "the commit that added it cannot be found or dated in this history"
	case p.Expires > start.AddDate(0, 0, waiverMaxDays).Format("2006-01-02"):
		return fmt.Sprintf("it lasts more than %d days from the commit that added it", waiverMaxDays)
	}
	if r, revoked := precedentRevocations(ctx, root, x)[p.Digest]; revoked {
		return fmt.Sprintf("it was revoked by %s in %s: %s", printableUnit(r.By), short(r.Commit, 12), r.Reason)
	}
	if !isAncestor(ctx, root, p.From, x) {
		return "its decision's commit " + short(p.From, 12) + " is not in this history"
	}
	if d := precedentDispute(ctx, root, x, p); d != "" {
		return "it is disputed: " + d
	}
	// The set-time checks 2, 3 and 5, again at x (code round M3): a record signed past `precedent
	// set` (by hand) that names an accept that does not qualify, a pattern reaching no decided path,
	// or a prefix a decided line lacks is never live. The owners are read from the record when there
	// is one (the fast lane and check always have it).
	var owners []string
	if env.ledger != nil {
		owners = ledgerOwners(ctx, env.ledger)(p.From)
	}
	if _, err := precedentFromDecisions(ctx, root, x, p.From, precedentSetArgs{id: p.ID, kind: p.Kind, paths: p.Paths, prefixes: p.Prefixes, reason: p.Reason, expires: p.Expires}, owners); err != nil {
		return "its decision does not hold it: " + err.Error()
	}
	if why, _ := env.promiseAt(ctx, x, p.From); why != "" {
		return "its promise no longer holds: " + why
	}
	return ""
}

// precedentDispute is §2.5: why p's digest is disputed at x ("" when it is not). A person's verified
// reject of a hunk p would match, anywhere in x's history, disputes it for good (r2 M5: re-signing
// never clears it); a person's disagreeing verdict on a fast-lane unit whose FL record names this very
// digest disputes this digest only, so only a new digest clears it.
func precedentDispute(ctx context.Context, root, x string, p precedent) string {
	return precMemoGet("dispute\x00"+root+"\x00"+x+"\x00"+p.Digest+"\x00"+p.Kind+"\x00"+strings.Join(p.Paths, "\n")+"\x00"+strings.Join(p.Prefixes, "\n"), func() string {
		for _, r := range rememberedDecisions(ctx, root, x) {
			if r.Decision != "reject" || r.Kind != p.Kind || !anyPatternMatch(p.Paths, r.Path) {
				continue
			}
			if p.Kind == precedentUntested {
				if r.Result != "" && r.Result != testsNotCaught {
					continue
				}
				// The part's text, rebuilt from its record's unit; when it cannot be rebuilt the
				// reject still disputes (the safe direction).
				if lines, ok := unitPartLines(ctx, root, r.unit(ctx, root), r.Path, r.Lines); ok && !linesMatchPrefixes(lines, p.Prefixes) {
					continue
				}
			}
			return fmt.Sprintf("%s rejected %s %s in %s", printableUnit(r.By), printableUnit(r.Path), r.Lines, short(r.Commit, 12))
		}
		for _, d := range flDisagreements(ctx, root, x) {
			if d.digest == p.Digest {
				return d.words
			}
		}
		return ""
	})
}

type flDisagreement struct{ digest, words string }

// flDisagreements are, at x, each digest named by an FL record ever committed whose unit a person's
// verdict judged other than ACCEPTABLE (an override or a spot check that disagreed, §2.5, §4.4).
func flDisagreements(ctx context.Context, root, x string) []flDisagreement {
	return precMemoGet("fldis\x00"+root+"\x00"+x, func() []flDisagreement {
		named := map[string][]string{} // unit commit -> digests its FL records name
		hist := precHistory(ctx, root, x)
		for _, h := range hist {
			if !strings.HasPrefix(h.path, fastLaneRecordPrefix) || !strings.HasSuffix(h.path, ".json") {
				continue
			}
			data, err := gitBytes(ctx, root, "cat-file", "blob", h.blob)
			if err != nil {
				continue
			}
			var fields map[string]any
			if json.Unmarshal(data, &fields) != nil {
				continue
			}
			c, _ := fields["commit"].(string)
			for _, u := range flRecordPrecedents(map[string]string{"precedents": fmt.Sprint(fields["precedents"])}) {
				if !containsString(named[c], u.Digest) {
					named[c] = append(named[c], u.Digest)
				}
			}
		}
		if len(named) == 0 {
			return nil
		}
		keysCache := map[string]map[string]ed25519.PublicKey{}
		keysAt := func(rev string) map[string]ed25519.PublicKey {
			if k, ok := keysCache[rev]; ok {
				return k
			}
			keysCache[rev] = declaredKeys(ctx, root, rev)
			return keysCache[rev]
		}
		var out []flDisagreement
		for _, h := range hist {
			base := strings.TrimPrefix(h.path, verdictsDir)
			if !strings.HasPrefix(base, "OV-") || !strings.HasSuffix(base, ".md") {
				continue
			}
			v, verified, ok := verdictAt(ctx, root, h, keysAt)
			if !ok || v.Status == "ACCEPTABLE" || len(named[v.ReviewedCommit]) == 0 {
				continue
			}
			if name := keyNameOf(v.DeclaredReviewer); verified && isMachineKey(name) || !verified {
				continue // a person's verdict that verifies (§2.5: a person's override or spot check)
			}
			for _, d := range named[v.ReviewedCommit] {
				out = append(out, flDisagreement{digest: d, words: fmt.Sprintf("%s's review of fast-lane unit %s disagreed (%s)", printableUnit(v.DeclaredReviewer), short(v.ReviewedCommit, 12), v.Status)})
			}
		}
		return out
	})
}

// readEvents reads the record's promise events once per env.
func (env *precEnv) readEvents(ctx context.Context) ([]promiseEvent, error) {
	if !env.eventsRead {
		env.eventsRead = true
		if env.ledger != nil {
			env.events, env.eventsErr = readPromiseEvents(ctx, env.ledger)
		}
	}
	return env.events, env.eventsErr
}

// promiseAt is §2.4 at x for the change from claims: "" when every promise of it reads PROVEN
// ("PROVEN, code changed since" counts, and shown says so), no NOT_SATISFIED verdict was ever recorded
// for its intent in x's history, and no commit in x's history reverts from.
func (env *precEnv) promiseAt(ctx context.Context, x, from string) (why, shown string) {
	root := env.root
	changes, err := env.promisesAt(ctx, x)
	if err != nil {
		return err.Error(), ""
	}
	var mine []promiseChange
	for _, pc := range changes {
		if pc.facts != nil && containsString(pc.facts.claimedBy[from], pc.IntentID) {
			mine = append(mine, pc)
		}
	}
	if len(mine) == 0 {
		return "its decision's commit " + short(from, 12) + " claims no promise in the record", ""
	}
	intents := map[string]string{}
	for _, pc := range mine {
		intents[pc.IntentID] = pc.Change
	}
	// NOT_SATISFIED ever (r1 M2): any revision, anywhere in x's history; editing the spec revives nothing.
	for _, h := range precHistory(ctx, root, x) {
		base := strings.TrimPrefix(h.path, verdictsDir)
		if !strings.HasPrefix(base, "OV-") || !strings.HasSuffix(base, ".md") {
			continue
		}
		v, ok := notSatisfiedVerdict(ctx, root, h)
		if !ok {
			continue
		}
		if change, mineToo := intents[v.ChangeIntent.RecordID]; mineToo {
			return fmt.Sprintf("a NOT_SATISFIED verdict was recorded for %s (%s, by %s)", printableUnit(change), h.path, printableUnit(v.DeclaredReviewer)), ""
		}
	}
	// No commit reverts from (P8's reverts relation: git's revert line in the body).
	for _, rec := range strings.Split(gitOutput(ctx, root, "log", "--grep=This reverts commit", "--format=%H%x00%B%x1e", x), "\x1e") {
		f := strings.SplitN(strings.TrimLeft(rec, "\n"), "\x00", 2)
		if len(f) != 2 || len(f[0]) != 40 {
			continue
		}
		for _, m := range revertRE.FindAllStringSubmatch(f[1], -1) {
			if t := strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", m[1]+"^{commit}")); t == from {
				return fmt.Sprintf("%s reverts %s", short(f[0], 12), short(from, 12)), ""
			}
		}
	}
	shown = promiseProven
	for _, pc := range mine {
		for _, p := range pc.Promises {
			if p.State != promiseProven {
				return fmt.Sprintf("%s %s reads %s", printableUnit(pc.Change), printableUnit(p.ID), p.State), ""
			}
			if codeChanged(p) {
				shown = promiseCodeChanged
			}
		}
	}
	return "", shown
}

// notSatisfiedVerdict reads a verdict blob and reports whether any obligation in it is NOT_SATISFIED.
func notSatisfiedVerdict(ctx context.Context, root string, h histRecord) (connectorreviews.ObligationVerdict, bool) {
	return precMemoGet("ns\x00"+root+"\x00"+h.blob, func() nsResult {
		data, err := gitBytes(ctx, root, "cat-file", "blob", h.blob)
		if err != nil {
			return nsResult{}
		}
		v, err := connectorreviews.ParseObligationVerdict(h.path, data)
		if err != nil {
			return nsResult{}
		}
		for _, o := range v.Obligations {
			if o.Outcome == "NOT_SATISFIED" {
				return nsResult{v: v, ok: true}
			}
		}
		return nsResult{}
	}).get()
}

type nsResult struct {
	v  connectorreviews.ObligationVerdict
	ok bool
}

func (r nsResult) get() (connectorreviews.ObligationVerdict, bool) { return r.v, r.ok }

// promisesAt is the promise rule at x: the caller's view at its head, otherwise the record's events
// with only the verdicts whose file is in x's history and the commits reachable from x.
func (env *precEnv) promisesAt(ctx context.Context, x string) ([]promiseChange, error) {
	if env.headPromises != nil && x == env.head {
		return env.headPromises, nil
	}
	if env.ledger == nil {
		return nil, errors.New("there is no record to read its promise from")
	}
	events, err := env.readEvents(ctx)
	if err != nil {
		return nil, fmt.Errorf("the record cannot be read: %v", err)
	}
	paths := map[string]bool{}
	for _, h := range precHistory(ctx, env.root, x) {
		paths[h.path] = true
	}
	reach := map[string]bool{}
	for _, c := range strings.Fields(gitOutput(ctx, env.root, "rev-list", x)) {
		reach[c] = true
	}
	at, err := env.specsAt(ctx, x, events)
	if err != nil {
		return nil, err
	}
	var kept []promiseEvent
	for _, ev := range events {
		if promiseEventAt(ev, paths, reach, at) {
			kept = append(kept, ev)
		}
	}
	changes := computePromises(kept)
	fillCodeSince(ctx, env.root, x, changes)
	return changes, nil
}

// specRevisions are the spec revisions in one point's tree: each change intent's revision digest by
// intent id, and the (source, requirement id, digest) of the requirements those revisions target.
type specRevisions struct {
	changes      map[string]string
	requirements map[string]bool
}

// specsAt reads, from git at x, the revision of every change intent the record knows and the
// requirement revisions it targets (r1 code round M1). The record holds every revision ever seen, in
// the order sync first met them, so its latest is not x's: a spec edited after x must not change the
// promise a precedent is judged by at x. A change absent at x keeps none of its revisions.
func (env *precEnv) specsAt(ctx context.Context, x string, events []promiseEvent) (specRevisions, error) {
	if at, ok := env.specsAx[x]; ok {
		return at, nil
	}
	at := specRevisions{changes: map[string]string{}, requirements: map[string]bool{}}
	names := map[string]string{}
	for _, ev := range events {
		if ev.kind != core.KindChangeIntent {
			continue
		}
		var ci connectorintent.ChangeIntent
		if json.Unmarshal(ev.payload, &ci) == nil && ci.IntentID != "" {
			names[ci.IntentID] = changeName(ci.ArtifactPath)
		}
	}
	if len(names) == 0 {
		return at, nil
	}
	if env.specs == nil {
		repo, err := gitcmd.New(env.root)
		if err != nil {
			return at, fmt.Errorf("the specs cannot be read: %v", err)
		}
		reader, err := intentsdd.NewGitReader(repo)
		if err != nil {
			return at, fmt.Errorf("the specs cannot be read: %v", err)
		}
		if env.specs, err = intentsdd.New(reader, time.Now()); err != nil {
			return at, fmt.Errorf("the specs cannot be read: %v", err)
		}
	}
	for id, name := range names {
		rev, reqs, err := env.specs.StateRecords(ctx, x, name)
		if err != nil {
			continue // absent or unmappable at x: no revision of it is x's
		}
		var ci connectorintent.ChangeIntent
		if json.Unmarshal(rev.Payload, &ci) != nil || ci.IntentID != id {
			continue
		}
		at.changes[id] = rev.ArtifactSHA256
		for _, r := range reqs {
			at.requirements[string(r.Source)+"\x00"+r.NativeID+"\x00"+r.ArtifactSHA256] = true
		}
	}
	if env.specsAx == nil {
		env.specsAx = map[string]specRevisions{}
	}
	env.specsAx[x] = at
	return at, nil
}

// promiseEventAt keeps a verdict only when its file is in the point's history, a commit only when it
// is reachable from the point, and a change intent or an sdd requirement only when it is the revision
// in the point's tree (at); other providers' requirements are kept (no sdd change targets them).
func promiseEventAt(ev promiseEvent, paths, reach map[string]bool, at specRevisions) bool {
	var probe struct {
		ArtifactPath   string `json:"artifact_path"`
		SHA            string `json:"sha"`
		IntentID       string `json:"intent_id"`
		RequirementID  string `json:"requirement_id"`
		ArtifactSHA256 string `json:"artifact_sha256"`
	}
	if json.Unmarshal(ev.payload, &probe) != nil {
		return false
	}
	switch {
	case ev.kind == core.KindReviewVerdict:
		return paths[probe.ArtifactPath]
	case ev.source == core.SourceGit && ev.kind == core.KindCommitRecorded:
		return reach[probe.SHA]
	case ev.kind == core.KindChangeIntent:
		return probe.IntentID != "" && at.changes[probe.IntentID] == probe.ArtifactSHA256
	case ev.kind == core.KindRequirement && ev.source == core.SourceIntentSDD:
		return at.requirements[string(ev.source)+"\x00"+probe.RequirementID+"\x00"+probe.ArtifactSHA256]
	}
	return true
}

// precHistory is recordHistory memoized per point (the precedent rules read it several times).
func precHistory(ctx context.Context, root, x string) []histRecord {
	return precMemoGet("hist\x00"+root+"\x00"+strings.Join(laneHistoryArgs(x), " "), func() []histRecord {
		return recordHistory(ctx, root, x)
	})
}

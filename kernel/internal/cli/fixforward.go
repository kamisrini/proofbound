package cli

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"

	connectorreviews "github.com/kamisrini/proofbound/kernel/internal/connector/reviews"
	"github.com/kamisrini/proofbound/kernel/internal/store"
	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// Fixing a NEEDS_WORK change forward (docs/plans/fix-forward-spec.md, VD-needs-work-fix-forward-kkb4sf,
// CLI-INV-95..97): a review of commit C that judges the whole change from a base covers the change's
// earlier commits that did not pass, and `check` counts them FIXED FORWARD only through a signed
// FIXFWD record it re-checks itself. A change with one commit is reviewed exactly as before.

const (
	checkFixedForward  = "FIXED FORWARD"
	fixfwdSchema       = "proofbound.fix-forward.v1"
	fixfwdRecordPrefix = verdictsDir + "FIXFWD-"
	areaSchemaV2       = "proofbound.area-review.v2"
	testsSchemaV2      = "proofbound.tests-review.v2"
	provSchemaV2       = "proofbound.provenance.v2"
	// emptyUnitPath is a pathspec no tree holds, for a covering unit with no path (never all paths).
	emptyUnitPath = ".git/proofbound-empty-unit"
)

func fixfwdRecordPath(sha string) string { return fixfwdRecordPrefix + sha[:12] + ".json" }

// reviewUnit is what a review judges (spec §1): `git diff --no-renames <From> <Commit> -- <Paths>`.
// A one-commit review starts at the commit's first parent and takes every path; a covering review
// starts at its base and takes the change's paths, closed over moves (§11 N2).
type reviewUnit struct {
	Commit string
	From   string
	// Base and Covers are set only for a covering review: the base it judges from and the commits
	// it covers, sorted.
	Base   string
	Covers []string
	Paths  []string
}

func (u reviewUnit) covering() bool { return u.Base != "" }

// key names the unit, so a test run made for one unit is never sealed for another.
func (u reviewUnit) key() string {
	return u.Commit + "\x00" + u.Base + "\x00" + strings.Join(u.Covers, ",")
}

// diff is a git command over the unit: args, then From, Commit and the unit's pathspec. A covering
// unit's paths are literal, and an empty one matches nothing.
func (u reviewUnit) diff(args ...string) []string {
	out := []string{}
	if u.covering() {
		out = append(out, "--literal-pathspecs")
	}
	out = append(out, args...)
	out = append(out, u.From, u.Commit, "--")
	if u.covering() {
		if len(u.Paths) == 0 {
			return append(out, emptyUnitPath)
		}
		out = append(out, u.Paths...)
	}
	return out
}

// oneCommitUnit is today's unit: the commit against its first parent (the empty tree for a root).
func oneCommitUnit(ctx context.Context, root, sha string) reviewUnit {
	from := strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", sha+"^1"))
	if len(from) != 40 {
		from = emptyTree
	}
	return reviewUnit{Commit: sha, From: from}
}

// coveringUnit is the unit of a review of sha that covers covers from base (spec §1, §11 N2).
func coveringUnit(ctx context.Context, root, base, sha string, covers []string) (reviewUnit, error) {
	sorted := append([]string{}, covers...)
	sort.Strings(sorted)
	u := reviewUnit{Commit: sha, From: base, Base: base, Covers: sorted}
	paths, err := unitPaths(ctx, root, base, sha, sorted)
	if err != nil {
		return u, err
	}
	u.Paths = paths
	return u, nil
}

// commitChange is one path a commit changed against its first parent, and whether it removed lines.
type commitChange struct {
	path, status string
	removes      bool
}

// commitChanges lists what sha changed against its first parent (the empty tree for a root), with
// no rename detection: a move is a delete plus an add.
func commitChanges(ctx context.Context, root, sha string) ([]commitChange, error) {
	from := oneCommitUnit(ctx, root, sha).From
	status, err := gitBytes(ctx, root, "diff", "--no-renames", "--no-ext-diff", "--ignore-submodules=none", "--name-status", "-z", from, sha, "--")
	if err != nil {
		return nil, fmt.Errorf("fix forward: cannot list the paths of %s", short(sha, 12))
	}
	numstat, err := gitBytes(ctx, root, "diff", "--no-renames", "--no-ext-diff", "--ignore-submodules=none", "--numstat", "-z", from, sha, "--")
	if err != nil {
		return nil, fmt.Errorf("fix forward: cannot count the lines of %s", short(sha, 12))
	}
	removes := map[string]bool{}
	for _, rec := range strings.Split(string(numstat), "\x00") {
		f := strings.SplitN(rec, "\t", 3)
		if len(f) == 3 && f[1] != "0" {
			removes[f[2]] = true // "-" (binary) counts as removing
		}
	}
	var out []commitChange
	parts := strings.Split(string(status), "\x00")
	for i := 0; i+1 < len(parts); i += 2 {
		if parts[i] == "" {
			break
		}
		out = append(out, commitChange{path: parts[i+1], status: parts[i], removes: removes[parts[i+1]] || parts[i] == "D"})
	}
	return out, nil
}

// unitPaths is P (§11 N2): every path sha or a covered commit touched; then, until it stops growing,
// every path added or changed by a commit in base..sha that deletes a path in P or removes lines from
// one, so a file another change moved or split stays in the unit.
func unitPaths(ctx context.Context, root, base, sha string, covers []string) ([]string, error) {
	in := map[string]bool{}
	for _, c := range append([]string{sha}, covers...) {
		changes, err := commitChanges(ctx, root, c)
		if err != nil {
			return nil, err
		}
		for _, ch := range changes {
			in[ch.path] = true
		}
	}
	if err := closeOverMoves(ctx, root, base, sha, in); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(in))
	for p := range in {
		out = append(out, p)
	}
	sort.Strings(out)
	return out, nil
}

// closeOverMoves grows in until it stops growing (§11 N2): any commit in base..sha that deletes a
// path in it, or removes lines from one, adds every path it adds or changes.
func closeOverMoves(ctx context.Context, root, base, sha string, in map[string]bool) error {
	var all [][]commitChange
	for _, m := range strings.Fields(gitOutput(ctx, root, "rev-list", base+".."+sha, "--")) {
		changes, err := commitChanges(ctx, root, m)
		if err != nil {
			return err
		}
		all = append(all, changes)
	}
	for grew := true; grew; {
		grew = false
		for _, changes := range all {
			moves := false
			for _, ch := range changes {
				moves = moves || (in[ch.path] && ch.removes)
			}
			if !moves {
				continue
			}
			for _, ch := range changes {
				if ch.status != "D" && !in[ch.path] {
					in[ch.path], grew = true, true
				}
			}
		}
	}
	return nil
}

// isAncestor reports whether a is an ancestor of (or equal to) b.
func isAncestor(ctx context.Context, root, a, b string) bool {
	return gitRunOK(ctx, root, "merge-base", "--is-ancestor", a, b)
}

func isMerge(ctx context.Context, root, sha string) bool {
	return len(strings.Fields(gitOutput(ctx, root, "rev-list", "--parents", "-n", "1", sha))) > 2
}

// coveringChange is the one change a commit may cover for: its only exact claim, never from a merge
// (spec §7), "" otherwise.
func coveringChange(ctx context.Context, root, sha string) string {
	names, malformed := claimLines(gitOutput(ctx, root, "log", "-1", "--format=%B", sha))
	if len(names) != 1 || len(malformed) > 0 || isMerge(ctx, root, sha) {
		return ""
	}
	name := strings.TrimPrefix(names[0], "sdd:")
	if !taskNameRE.MatchString(name) {
		return ""
	}
	return name
}

// coveredSet is C's covered set (spec §1): every other claiming commit of change in lines (the range's
// claims with their check states) that is an ancestor of C (by ancestry, never list order), is not a
// merge, claims change exactly, and is not PASS. The result is sorted.
func coveredSet(ctx context.Context, root, c, change string, lines []checkLine) []string {
	var out []string
	if change == "" {
		return nil
	}
	for _, l := range lines {
		if l.commit == c || l.state == checkPass || l.malformed != "" {
			continue
		}
		names, malformed := claimLines(gitOutput(ctx, root, "log", "-1", "--format=%B", l.commit))
		if len(malformed) > 0 || !containsString(names, "sdd:"+change) || isMerge(ctx, root, l.commit) {
			continue
		}
		if !isAncestor(ctx, root, l.commit, c) {
			continue
		}
		out = append(out, l.commit)
	}
	sort.Strings(out)
	return out
}

// draftBase is the base of a covering review: --base when given, else the merge base of HEAD with
// the default branch (CLI-INV-109); "" when none resolves (spec §1 amended by code review F2).
func draftBase(ctx context.Context, root, flag string) (string, error) {
	if flag != "" {
		sha, err := resolveCommit(ctx, root, flag)
		if err != nil {
			return "", fmt.Errorf("review draft: --base: %v", err)
		}
		return sha, nil
	}
	// The default branch only (as exportBase): a pushed branch's upstream holds the branch's own
	// commits, so its merge base would leave them out of the covered set (code review F2).
	if sha, _ := defaultBranch(ctx, root); sha != "" {
		if mb := strings.TrimSpace(gitOutput(ctx, root, "merge-base", "HEAD", sha)); len(mb) == 40 {
			return mb, nil
		}
	}
	return "", nil
}

// defaultBranchRefs are read in order by defaultBranch (CLI-INV-109): a repository made with
// `git init` and `git remote add` has no origin/HEAD.
var defaultBranchRefs = []string{"origin/HEAD", "origin/main", "origin/master"}

// defaultBranch is the commit of the first of defaultBranchRefs that resolves and the local branch
// name it stands for (origin/HEAD's target, else main or master); "", "" when none does
// (CLI-INV-109).
func defaultBranch(ctx context.Context, root string) (sha, name string) {
	for _, ref := range defaultBranchRefs {
		if sha := strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "-q", ref+"^{commit}")); len(sha) == 40 {
			name := strings.TrimPrefix(ref, "origin/")
			if ref == "origin/HEAD" {
				name = strings.TrimPrefix(strings.TrimSpace(gitOutput(ctx, root, "symbolic-ref", "-q", "--short", "refs/remotes/origin/HEAD")), "origin/")
			}
			return sha, name
		}
	}
	return "", ""
}

// baseProblem is §11 N1 for a covering review's base: "" when base is an ancestor of C, of every
// covered commit and of head, else why not.
func baseProblem(ctx context.Context, root, base, c, head string, covers []string) string {
	if !sha40RE.MatchString(base) || base == c || !isAncestor(ctx, root, base, c) {
		return "its base " + short(base, 12) + " is not an ancestor of " + short(c, 12)
	}
	if head != "" && !isAncestor(ctx, root, base, head) {
		return "its base " + short(base, 12) + " is not reachable from HEAD"
	}
	for _, a := range covers {
		if a == base || !isAncestor(ctx, root, base, a) {
			return "its base " + short(base, 12) + " is not an ancestor of " + short(a, 12)
		}
	}
	return ""
}

// droppedPromise is one promise of a covered commit's change-intent revision that C's revision does
// not hold; the reviewer accepts each drop (with a reason) or the review is NEEDS_WORK (spec §1).
type droppedPromise struct {
	Commit      string `json:"commit"`
	Requirement string `json:"requirement"`
	Obligation  string `json:"obligation"`
	Decision    string `json:"decision"`
	Reason      string `json:"reason"`
	// Changed: C's revision still holds this requirement, reworded (a new id); decide it like a drop.
	Changed bool `json:"changed,omitempty"`
}

func (d droppedPromise) key() string {
	return d.Commit + "\x00" + d.Requirement + "\x00" + d.Obligation
}

// droppedPromises lists, for each covered commit bound to a revision, every (requirement,
// obligation) its verdict draft names that C's does not, by full requirement id, in covered-commit
// order (code review F6: a reworded requirement gets a new id and is listed as changed, never
// matched away by a shortened id). Changed marks one whose requirement C still holds under a new id.
func droppedPromises(ctx context.Context, truth draftFile, covers []string, fresh func(context.Context, string) (draftFile, error)) []droppedPromise {
	kept, slugs := map[string]bool{}, map[string]bool{}
	for _, v := range truth.Verdicts {
		for _, o := range v.Obligations {
			kept[o.RequirementID+"\x00"+o.ObligationID] = true
			slugs[requirementSlug(o.RequirementID)+"\x00"+o.ObligationID] = true
		}
	}
	var out []droppedPromise
	for _, a := range covers {
		d, err := fresh(ctx, a)
		if err != nil {
			continue // not bound to a revision (UNBOUND): nothing it promised can be dropped
		}
		seen := map[string]bool{}
		for _, v := range d.Verdicts {
			for _, o := range v.Obligations {
				k := o.RequirementID + "\x00" + o.ObligationID
				if kept[k] || seen[k] {
					continue
				}
				seen[k] = true
				out = append(out, droppedPromise{Commit: a, Requirement: o.RequirementID, Obligation: o.ObligationID,
					Changed: slugs[requirementSlug(o.RequirementID)+"\x00"+o.ObligationID]})
			}
		}
	}
	return out
}

// requirementSlug is an sdd requirement id without its content suffix (BR-<key>-<suffix>), used only
// to say a listed promise was reworded rather than removed; never to match one away.
func requirementSlug(id string) string {
	if i := strings.LastIndex(id, "-"); i > 0 {
		return id[:i]
	}
	return id
}

// decideDropped matches the reviewer's decisions to the dropped promises git and the ledger list:
// a drop counts as intended only when accepted with a one-line reason; any other drop makes the
// review NEEDS_WORK (spec §1).
func decideDropped(truth, edited []droppedPromise) ([]droppedPromise, bool) {
	given := map[string]droppedPromise{}
	for _, d := range edited {
		given[d.key()] = d
	}
	needsWork := false
	out := []droppedPromise{}
	for _, d := range truth {
		g := given[d.key()]
		d.Decision, d.Reason = g.Decision, strings.TrimSpace(g.Reason)
		if d.Decision != "accept" || checkReason(d.Reason) != nil {
			needsWork = true
		}
		out = append(out, d)
	}
	return out, needsWork
}

// writersOf is who made sha, by name, e-mail local part and verified signer (CLI-INV-57's writer
// rule), read from git (never from a PROV record, §11 N5).
func writersOf(ctx context.Context, root, sha, signer string) waiverSubject {
	f := strings.SplitN(gitOutput(ctx, root, "log", "-1", "--format=%an%x00%ae%x00%(trailers:key=Co-authored-by,valueonly,separator=%x01)", "--end-of-options", sha), "\x00", 3)
	if len(f) != 3 {
		return newWaiverSubject("", "", nil, signer)
	}
	var coauthors []string
	for _, co := range strings.Split(strings.TrimSpace(f[2]), "\x01") {
		if co = strings.TrimSpace(co); co != "" {
			coauthors = append(coauthors, co)
		}
	}
	return newWaiverSubject(f[0], f[1], coauthors, signer)
}

// coverIndependence is the covering review's independence rule (spec §1 table, §11 N5) for one
// commit: C8's rule (author, agents, verified signer, every spec owner of its revision, and the
// co-authors CLI-INV-98 adds), by key name and by declared key, plus CLI-INV-57's e-mail local part
// and other-name clauses. "" when independent.
func coverIndependence(ctx context.Context, root string, sigs map[string][2]string, keys map[string]ed25519.PublicKey, reviewer, commit string, owners []string) string {
	s := &signedRange{root: root, sigs: sigs}
	roles := s.commitRoles(ctx, commit, owners)
	name := pbwarranty.KeyName(reviewer)
	pub := keys[name]
	if role, ok := roles[name]; ok {
		return reviewer + " is " + rolePhrase(role) + " of " + short(commit, 12)
	}
	holders := make([]string, 0, len(roles))
	for holder := range roles {
		holders = append(holders, holder)
	}
	sort.Strings(holders)
	for _, holder := range holders {
		if k := keys[holder]; k != nil && pub != nil && k.Equal(pub) {
			return reviewer + "'s key is also declared as " + holder + ", " + rolePhrase(roles[holder]) + " of " + short(commit, 12)
		}
	}
	if ok, why := writersOf(ctx, root, commit, sigs[commit][1]).independent(reviewer, pub, keys); !ok {
		return strings.TrimPrefix(why, "signer ") + " of " + short(commit, 12)
	}
	return ""
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// fixfwdRecordBytes builds the signed FIXFWD record (CLI-INV-96): every field a string, the lists as
// canonical JSON, covers sorted whatever order they came in, signed like the area record.
func fixfwdRecordBytes(u reviewUnit, change, by string, dropped []droppedPromise, records map[string]string, key ed25519.PrivateKey, at string) ([]byte, error) {
	if key == nil {
		return nil, errors.New("seal: a review of the whole change must be signed by the reviewer's declared key")
	}
	covers := append([]string{}, u.Covers...)
	sort.Strings(covers)
	coversJSON, err := canonicalJSON(covers)
	if err != nil {
		return nil, err
	}
	refs := []pbwarranty.Dropped{}
	for _, d := range dropped {
		refs = append(refs, pbwarranty.Dropped{Commit: d.Commit, Requirement: d.Requirement, Obligation: d.Obligation})
	}
	sort.Slice(refs, func(i, j int) bool {
		return refs[i].Commit+"\x00"+refs[i].Requirement+"\x00"+refs[i].Obligation < refs[j].Commit+"\x00"+refs[j].Requirement+"\x00"+refs[j].Obligation
	})
	droppedJSON, err := canonicalJSON(refs)
	if err != nil {
		return nil, err
	}
	recordsJSON, err := canonicalJSON(records)
	if err != nil {
		return nil, err
	}
	fields := map[string]any{"schema": fixfwdSchema, "commit": u.Commit, "change": change, "base": u.Base, "covers": string(coversJSON),
		"dropped": string(droppedJSON), "records": string(recordsJSON), "by": by, "at": at, "key": pbwarranty.Fingerprint(key.Public().(ed25519.PublicKey))}
	return signRecord(fields, key)
}

// unitFields are the `from` and `covers` a v2 AREA, TESTS or PROV record states.
func unitFields(u reviewUnit) (string, string, error) {
	covers, err := canonicalJSON(append([]string{}, u.Covers...))
	return u.Base, string(covers), err
}

// recordSchema is the schema a record's bytes claim, unverified ("" when unreadable).
func recordSchema(data []byte) string {
	var head struct {
		Schema string `json:"schema"`
	}
	if json.Unmarshal(data, &head) != nil {
		return ""
	}
	return head.Schema
}

// fixfwdRecord is a parsed FIXFWD record.
type fixfwdRecord struct {
	path, commit, change, base, by, at string
	covers                             []string
	dropped                            []pbwarranty.Dropped
	records                            map[string]string
	raw                                []byte
}

// parseFixfwd reads a FIXFWD record's fields without verifying it.
func parseFixfwd(path string, data []byte) (fixfwdRecord, error) {
	r := fixfwdRecord{path: path, raw: data}
	var fields map[string]string
	if err := json.Unmarshal(data, &fields); err != nil {
		return r, errors.New("not a record")
	}
	r.commit, r.change, r.base, r.by, r.at = fields["commit"], fields["change"], fields["base"], fields["by"], fields["at"]
	if fields["schema"] != fixfwdSchema || !sha40RE.MatchString(r.commit) || path != fixfwdRecordPath(r.commit) {
		return r, errors.New("not a FIXFWD record for the commit its name gives")
	}
	strict := func(s string, v any) error {
		dec := json.NewDecoder(strings.NewReader(s))
		dec.DisallowUnknownFields()
		return dec.Decode(v)
	}
	if strict(fields["covers"], &r.covers) != nil || strict(fields["dropped"], &r.dropped) != nil || strict(fields["records"], &r.records) != nil {
		return r, errors.New("unreadable covers, dropped or records")
	}
	seen := map[string]bool{}
	for _, a := range r.covers {
		if !sha40RE.MatchString(a) || seen[a] {
			return r, errors.New("covers is not a list of distinct commits")
		}
		seen[a] = true
	}
	if len(r.covers) == 0 {
		return r, errors.New("it covers no commit")
	}
	sort.Strings(r.covers) // compared as a set (§11 N6)
	return r, nil
}

// fixfwdEnv is what judging a FIXFWD record needs, from `check` (with the ledger) or from `warranty
// verify --repo` (git only): the same rule either way (spec §2, §4).
type fixfwdEnv struct {
	root, head string
	sigs       map[string][2]string
	// inRange reports whether a commit is one of the claiming commits of the range being judged.
	inRange func(commit string) bool
	// owners are the spec owners of a commit's revision.
	owners func(commit string) []string
	// reviewer is the declared reviewer of C's verdicts; pass is whether C itself passes.
	reviewer func(c string) string
	pass     func(c string) bool
	// state is `check`'s state of a claiming commit of the range ("" outside it); nil for `warranty
	// verify`, which has no ledger and judges a covered commit's own signed review instead.
	state func(commit string) string
	// lines are check's claims, to recompute the covered set (code review M2); nil for verify.
	lines []checkLine
}

// headBlob is the bytes at path in head, nil when absent or not a regular file.
func headBlob(ctx context.Context, root, head, path string) []byte {
	s := &signedRange{root: root, head: head}
	oid := s.headEntry(ctx, path)
	if oid == "" {
		return nil
	}
	return s.blob(ctx, oid)
}

// verifyFixfwd is CLI-INV-97's record-level rule: "" when the record at HEAD may fix anything
// forward, else why it fixes nothing.
func (e *fixfwdEnv) verifyFixfwd(ctx context.Context, r fixfwdRecord) string {
	c := r.commit
	if !isAncestor(ctx, e.root, c, e.head) {
		return short(c, 12) + " is not in HEAD's history"
	}
	// The key-at-base rule (CLI-INV-57's, §11 N6): the key declared for `by` at the record's base,
	// with the same public key at C and at HEAD.
	baseKeys := declaredKeys(ctx, e.root, r.base)
	if _, err := verifyRecord(r.raw, fixfwdSchema, baseKeys); err != nil {
		return "it does not verify against the keys declared at its base " + short(r.base, 12) + ": " + err.Error()
	}
	name := pbwarranty.KeyName(r.by)
	for _, rev := range []string{c, e.head} {
		if k := declaredKeys(ctx, e.root, rev)[name]; k == nil || !k.Equal(baseKeys[name]) {
			return "the key of " + printableUnit(r.by) + " is not the same at its base, at " + short(c, 12) + " and at HEAD"
		}
	}
	if why := baseProblem(ctx, e.root, r.base, c, e.head, r.covers); why != "" {
		return why
	}
	// No other commit in base..C touched the unit's files (code review H1): one could hide a line.
	if why := interveningRule(ctx, e.root, r.base, c, r.covers); why != "" {
		return why
	}
	if rv := e.reviewer(c); rv == "" || pbwarranty.KeyName(rv) != name {
		return "it is signed by " + printableUnit(r.by) + ", not by " + short(c, 12) + "'s reviewer"
	}
	if coveringChange(ctx, e.root, c) != r.change {
		return short(c, 12) + " does not claim exactly sdd:" + printableUnit(r.change)
	}
	if why := e.recordsProblem(ctx, r); why != "" {
		return why
	}
	if !e.pass(c) {
		return short(c, 12) + " itself does not pass"
	}
	return ""
}

// recordsProblem checks `records` (§2, §11 N6): exactly C's OV, PROV and, when present at HEAD, AREA
// and TESTS records, each with the digest of its bytes at HEAD, the unit records stating the same
// `from` and `covers`.
func (e *fixfwdEnv) recordsProblem(ctx context.Context, r fixfwdRecord) string {
	short12 := r.commit[:12]
	want := map[string]bool{}
	for _, p := range strings.Split(gitOutput(ctx, e.root, "ls-tree", "--name-only", e.head, "--", verdictsDir), "\n") {
		p = strings.TrimSpace(p)
		base := strings.TrimPrefix(p, verdictsDir)
		switch {
		case strings.HasPrefix(base, "OV-"+short12+"-") && strings.HasSuffix(base, ".md"):
			want[p] = true
		case base == "AREA-"+short12+".json", base == "TESTS-"+short12+".json", base == "PROV-"+short12+".json":
			want[p] = true
		}
	}
	want[provRecordPath(r.commit)] = true
	for p := range want {
		if _, ok := r.records[p]; !ok {
			return "its records do not cite " + p
		}
	}
	_, covers, _ := unitFields(reviewUnit{Covers: r.covers})
	for p, digest := range r.records {
		if !want[p] {
			return "its records cite " + printableUnit(p) + ", which is not a record of " + short12
		}
		data := headBlob(ctx, e.root, e.head, p)
		if data == nil || sha256Hex(data) != digest {
			return "its record digest for " + p + " does not match the file at HEAD"
		}
		if strings.HasSuffix(p, ".json") {
			var fields map[string]string
			if json.Unmarshal(data, &fields) != nil || fields["from"] != r.base || fields["covers"] != covers || fields["commit"] != r.commit {
				return p + " does not state the same base and covered commits"
			}
		}
	}
	return ""
}

// coversProblem is code review M2 for check: the record's covers must be exactly the claiming commits
// of its change in base..C (within the range) that check finds not PASS; "" for verify (no lines).
func (e *fixfwdEnv) coversProblem(ctx context.Context, r fixfwdRecord) string {
	if e.lines == nil {
		return ""
	}
	var inBase []checkLine
	for _, l := range e.lines {
		if l.commit != r.base && isAncestor(ctx, e.root, r.base, l.commit) {
			inBase = append(inBase, l)
		}
	}
	if got := coveredSet(ctx, e.root, r.commit, r.change, inBase); strings.Join(got, ",") != strings.Join(r.covers, ",") {
		return "it covers [" + shortJoin(r.covers) + "], but the commits of sdd:" + printableUnit(r.change) + " in its range that did not pass are [" + shortJoin(got) + "]"
	}
	return ""
}

// coveredProblem is CLI-INV-97's per-commit rule for a covered commit a: "" when the record may fix
// it forward.
func (e *fixfwdEnv) coveredProblem(ctx context.Context, r fixfwdRecord, a string) string {
	switch {
	case !e.inRange(a):
		return short(a, 12) + " is not a claiming commit of the range"
	case a == r.commit || !isAncestor(ctx, e.root, a, r.commit):
		return short(a, 12) + " is not an ancestor of " + short(r.commit, 12)
	case isMerge(ctx, e.root, a):
		return short(a, 12) + " is a merge"
	}
	names, malformed := claimLines(gitOutput(ctx, e.root, "log", "-1", "--format=%B", a))
	if len(malformed) > 0 || !containsString(names, "sdd:"+r.change) {
		return short(a, 12) + " does not claim sdd:" + printableUnit(r.change)
	}
	if why := coverIndependence(ctx, e.root, e.sigs, declaredKeys(ctx, e.root, e.head), r.by, a, e.owners(a)); why != "" {
		return "the review is not independent: " + why
	}
	// A commit that passes on its own is never covered (code review M2): its edits would be skipped
	// by the intervening-commit rule while it judged none of them.
	if e.state != nil && e.state(a) == checkPass || e.state == nil && ownSignedPass(ctx, e.root, e.head, a) {
		return short(a, 12) + " passes on its own review, so a review of the whole change may not list it"
	}
	return ""
}

// ownSignedPass reports, with no ledger, whether commit a passes on its own review: it has verdicts at
// HEAD, every one ACCEPTABLE, each signed (its .sig verifying) by its declared reviewer's key at HEAD.
func ownSignedPass(ctx context.Context, root, head, a string) bool {
	keys := declaredKeys(ctx, root, head)
	found := false
	for _, p := range strings.Split(gitOutput(ctx, root, "ls-tree", "--name-only", head, "--", verdictsDir), "\n") {
		p = strings.TrimSpace(p)
		if !strings.HasPrefix(p, verdictsDir+"OV-"+a[:12]+"-") || !strings.HasSuffix(p, ".md") {
			continue
		}
		data := headBlob(ctx, root, head, p)
		v, err := connectorreviews.ParseObligationVerdict(p, data)
		if err != nil || v.ReviewedCommit != a {
			continue
		}
		if v.Status != "ACCEPTABLE" {
			return false
		}
		pub, err := pbwarranty.CheckArtifactSig(data, headBlob(ctx, root, head, p+".sig"))
		if k := keys[pbwarranty.KeyName(v.DeclaredReviewer)]; err != nil || k == nil || !k.Equal(pub) {
			return false
		}
		found = true
	}
	return found
}

// fixedForward is the one function that decides FIXED FORWARD (CLI-INV-97), for `check`, the Audit
// room's closing of exceptions and the bundle: for each claiming commit, the records that validly
// fix it forward (by change), and for the others what each record that names it said.
type fixedForward struct {
	by    map[string]map[string]fixfwdRecord // commit -> change -> record
	notes map[string][]string
	valid []fixfwdRecord
}

func (e *fixfwdEnv) judgeAll(ctx context.Context) fixedForward {
	ff := fixedForward{by: map[string]map[string]fixfwdRecord{}, notes: map[string][]string{}}
	var paths []string
	for _, p := range strings.Split(gitOutput(ctx, e.root, "ls-tree", "--name-only", e.head, "--", verdictsDir), "\n") {
		if p = strings.TrimSpace(p); strings.HasPrefix(p, fixfwdRecordPrefix) && strings.HasSuffix(p, ".json") {
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	for _, p := range paths {
		data := headBlob(ctx, e.root, e.head, p)
		r, err := parseFixfwd(p, data)
		name := strings.TrimPrefix(p, verdictsDir)
		if err != nil {
			continue // names nothing it could fix
		}
		if why := e.verifyFixfwd(ctx, r); why != "" {
			for _, a := range r.covers {
				ff.notes[a] = append(ff.notes[a], name+" fixes nothing forward: "+why)
			}
			continue
		}
		// The record is one signed claim: if any commit it lists may not be fixed forward by it (another
		// change's, outside the range, not an ancestor, a merge, or a review not independent of it), it
		// fixes nothing (spec §6: each of these leaves A BLOCKED).
		bad := ""
		for _, a := range r.covers {
			if why := e.coveredProblem(ctx, r, a); why != "" {
				bad = why
				break
			}
		}
		if bad == "" {
			bad = e.coversProblem(ctx, r) // after the per-commit reasons, which name the commit
		}
		if bad != "" {
			for _, a := range r.covers {
				ff.notes[a] = append(ff.notes[a], name+" fixes nothing forward: "+bad)
			}
			continue
		}
		ff.valid = append(ff.valid, r)
		for _, a := range r.covers {
			if ff.by[a] == nil {
				ff.by[a] = map[string]fixfwdRecord{}
			}
			if _, ok := ff.by[a][r.change]; !ok {
				ff.by[a][r.change] = r
			}
		}
	}
	return ff
}

// state is FIXED FORWARD for commit a with claims names when every change it claims has a valid
// record listing it (spec §2: a commit that also claims Y needs a valid FIXFWD for Y too).
func (ff fixedForward) records(a string, names []string) ([]fixfwdRecord, bool) {
	if len(names) == 0 {
		return nil, false
	}
	var out []fixfwdRecord
	for _, n := range names {
		r, ok := ff.by[a][strings.TrimPrefix(n, "sdd:")]
		if !ok {
			return nil, false
		}
		out = append(out, r)
	}
	return out, true
}

// leftOut names each valid record for one of a's changes, made by a commit descending from a, that
// does not list it (a narrower base, review F6).
func (ff fixedForward) leftOut(ctx context.Context, root, a string, names []string) []string {
	var out []string
	for _, r := range ff.valid {
		if !containsString(names, "sdd:"+r.change) || containsString(r.covers, a) || !isAncestor(ctx, root, a, r.commit) || a == r.commit {
			continue
		}
		out = append(out, strings.TrimPrefix(r.path, verdictsDir)+" does not list it (its base "+short(r.base, 12)+" is not before it)")
	}
	return out
}

// fixedForwardReason is the FIXED FORWARD reason (spec §2).
func fixedForwardReason(recs []fixfwdRecord, was checkLine) string {
	var by []string
	for _, r := range recs {
		if s := r.commit[:12]; !containsString(by, s) {
			by = append(by, s)
		}
	}
	reason := "fixed forward by " + strings.Join(by, ", ") + " (review of the whole change)"
	if was.state == checkUnbound {
		reason += "; it was UNBOUND: " + was.reason
	}
	return reason
}

// checkFixfwdEnv is the env `check` judges with: the range's claims, the ledger's owners and C's
// state as `check` computed it.
// interveningProblem is the one rule a review of the whole change and its FIXFWD record obey (code
// review H1, fix-forward-spec §11 N1 amended): no commit in base..C other than C and its covered
// commits may touch a path of the unit that is not housekeeping; a merge is compared with its first
// parent and any change counts. Otherwise another change's edit (a line removed and added back by a
// covered commit, or brought in by a merge) could hide what the unit judges. "" when none does.
func interveningProblem(ctx context.Context, root, base, c string, covers []string) string {
	u, err := coveringUnit(ctx, root, base, c, covers)
	if err != nil {
		return "the unit cannot be read: " + err.Error()
	}
	var paths []string
	for _, p := range u.Paths {
		if !housekeepingPath(p) {
			paths = append(paths, p)
		}
	}
	if len(paths) == 0 {
		return ""
	}
	inP := map[string]bool{}
	for _, p := range paths {
		inP[p] = true
	}
	skip := map[string]bool{c: true}
	for _, a := range covers {
		skip[a] = true
	}
	// Fail closed (Law 3): a git error is a refusal, never "no intervening commit"; the diff takes no
	// pathspec, so no size of P can overflow the command line, and is intersected with P here.
	list, err := gitBytes(ctx, root, "rev-list", base+".."+c, "--")
	if err != nil {
		return "cannot list the commits between the base " + short(base, 12) + " and " + short(c, 12)
	}
	for _, m := range strings.Fields(string(list)) {
		if skip[m] {
			continue
		}
		from := oneCommitUnit(ctx, root, m).From
		names, err := gitBytes(ctx, root, "diff", "--no-renames", "--no-ext-diff", "--ignore-submodules=none", "--name-only", "-z", from, m, "--")
		if err != nil {
			return "cannot read what " + short(m, 12) + " changed"
		}
		for _, p := range strings.Split(string(names), "\x00") {
			if inP[p] {
				return short(m, 12) + ", not a commit this review covers, changed " + printableUnit(p) + " between the base " + short(base, 12) + " and " + short(c, 12) + "; review each commit on its own, or base the review after that change"
			}
		}
	}
	return ""
}

// interveningRule is interveningProblem; a variable only so a test can seal what an honest seal
// refuses, and prove `check` and `warranty verify` refuse it on their own.
var interveningRule = interveningProblem

func checkFixfwdEnv(ctx context.Context, root, base string, lines []checkLine, owners func(string) []string) (*fixfwdEnv, error) {
	head, err := resolveCommit(ctx, root, "HEAD")
	if err != nil {
		return nil, err
	}
	sigs, err := commitSignatures(ctx, root, base)
	if err != nil {
		return nil, err
	}
	state := map[string]string{}
	for _, l := range lines {
		state[l.commit] = l.state
	}
	return &fixfwdEnv{root: root, head: head, sigs: sigs,
		inRange: func(c string) bool { _, ok := state[c]; return ok },
		owners:  owners,
		reviewer: func(c string) string {
			return verdictReviewerAtHead(ctx, root, head, c)
		},
		pass:  func(c string) bool { return state[c] == checkPass },
		state: func(c string) string { return state[c] },
		lines: lines,
	}, nil
}

// verdictReviewerAtHead is the declared reviewer of C's verdicts at HEAD ("" when none or when they
// disagree).
func verdictReviewerAtHead(ctx context.Context, root, head, c string) string {
	reviewer := ""
	for _, p := range strings.Split(gitOutput(ctx, root, "ls-tree", "--name-only", head, "--", verdictsDir), "\n") {
		p = strings.TrimSpace(p)
		if !strings.HasPrefix(p, verdictsDir+"OV-"+c[:12]+"-") || !strings.HasSuffix(p, ".md") {
			continue
		}
		v, err := connectorreviews.ParseObligationVerdict(p, headBlob(ctx, root, head, p))
		if err != nil || v.ReviewedCommit != c {
			continue
		}
		if reviewer != "" && pbwarranty.KeyName(reviewer) != pbwarranty.KeyName(v.DeclaredReviewer) {
			return ""
		}
		reviewer = v.DeclaredReviewer
	}
	return reviewer
}

// hasFixfwdRecords reports whether HEAD holds any FIXFWD record (else nothing can be fixed forward,
// and `check` runs exactly as before).
func hasFixfwdRecords(ctx context.Context, root string) bool {
	for _, p := range strings.Split(gitOutput(ctx, root, "ls-tree", "--name-only", "HEAD", "--", verdictsDir), "\n") {
		if strings.HasPrefix(strings.TrimSpace(p), fixfwdRecordPrefix) {
			return true
		}
	}
	return false
}

// ledgerOwners are the spec owners of a commit's bound revision, from the ledger.
func ledgerOwners(ctx context.Context, ledger *store.Store) func(string) []string {
	return func(c string) []string {
		targets, err := reviewTargets(ctx, ledger, c)
		if err != nil {
			return nil
		}
		var owners []string
		for _, t := range targets {
			owners = append(owners, t.owners...)
		}
		return owners
	}
}

// applyFixedForward gives each non-PASS claiming commit that a valid FIXFWD record covers the state
// FIXED FORWARD (CLI-INV-97), and says, for the others a record names or leaves out, why not.
func applyFixedForward(ctx context.Context, root string, ledger *store.Store, base string, lines []checkLine) (fixedForward, error) {
	if !hasFixfwdRecords(ctx, root) {
		return fixedForward{}, nil
	}
	env, err := checkFixfwdEnv(ctx, root, base, lines, ledgerOwners(ctx, ledger))
	if err != nil {
		return fixedForward{}, err
	}
	ff := env.judgeAll(ctx)
	for i := range lines {
		l := &lines[i]
		if l.state == checkPass {
			continue
		}
		names, malformed := claimLines(gitOutput(ctx, root, "log", "-1", "--format=%B", l.commit))
		if len(malformed) == 0 {
			if recs, ok := ff.records(l.commit, names); ok {
				l.reason, l.state = fixedForwardReason(recs, *l), checkFixedForward
				continue
			}
		}
		notes := append(append([]string{}, ff.notes[l.commit]...), ff.leftOut(ctx, root, l.commit, names)...)
		for _, n := range notes {
			l.reason += "; " + n
		}
	}
	return ff, nil
}

// reviewCoverage is what makes a review of C one of the whole change (CLI-INV-95): from base and the
// range's claims, C's covered set and, when it is not empty, the covering unit and the dropped
// promises; otherwise the one-commit unit.
func reviewCoverage(ctx context.Context, root, sha, base string, lines []checkLine, truth draftFile, fresh func(context.Context, string) (draftFile, error)) (reviewUnit, string, []droppedPromise, error) {
	change := coveringChange(ctx, root, sha)
	covers := coveredSet(ctx, root, sha, change, lines)
	if len(covers) == 0 {
		return oneCommitUnit(ctx, root, sha), "", nil, nil
	}
	if why := baseProblem(ctx, root, base, sha, "", covers); why != "" {
		return reviewUnit{}, "", nil, fmt.Errorf("a review of the whole change cannot start there: %s; pass --base <ref> with an earlier base", why)
	}
	u, err := coveringUnit(ctx, root, base, sha, covers)
	if err != nil {
		return reviewUnit{}, "", nil, err
	}
	if why := interveningRule(ctx, root, base, sha, covers); why != "" {
		return reviewUnit{}, "", nil, fmt.Errorf("a review of the whole change cannot start there: %s", why)
	}
	return u, change, droppedPromises(ctx, truth, covers, fresh), nil
}

// needsBase names the commits of C's change that are ancestors of C but not in base..C (all its
// ancestors when base is ""), and that are neither PASS nor FIXED FORWARD by their reviews (reviewedRange),
// computed from the oldest one's first parent (code review F2, F7): such a commit would otherwise be
// left out of the review silently.
func needsBase(ctx context.Context, root string, ledger *store.Store, sha, base string) ([]string, error) {
	change := coveringChange(ctx, root, sha)
	if change == "" {
		return nil, nil
	}
	var outside []string
	for _, rec := range strings.Split(gitOutput(ctx, root, "log", "--no-merges", "--format=%H%x00%B%x1e", sha+"^@", "--"), "\x1e") {
		a, msg, ok := strings.Cut(strings.TrimLeft(rec, "\n"), "\x00")
		if !ok || !sha40RE.MatchString(a) || (base != "" && !isAncestor(ctx, root, a, base)) {
			continue
		}
		names, malformed := claimLines(msg)
		if len(malformed) == 0 && containsString(names, "sdd:"+change) {
			outside = append(outside, a) // newest first
		}
	}
	if len(outside) == 0 {
		return nil, nil
	}
	from := strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", outside[len(outside)-1]+"^1"))
	state := map[string]string{}
	if len(from) == 40 {
		lines, err := reviewedRange(ctx, root, ledger, from)
		if err != nil {
			return nil, err
		}
		for _, l := range lines {
			state[l.commit] = l.state
		}
	} else {
		// The oldest is a root commit: no range holds it and no review can cover it, so its gate
		// state stands (a review of the whole change could never start before it).
		var lines []checkLine
		for _, a := range outside {
			lines = append(lines, checkLine{commit: a})
		}
		if err := classifyClaims(ctx, root, ledger, lines); err != nil {
			return nil, err
		}
		// Its reviews count as check counts them, with the keys the root commit itself declares.
		if err := applySignedReviews(ctx, root, ledger, outside[len(outside)-1], lines); err != nil {
			return nil, err
		}
		for _, l := range lines {
			state[l.commit] = l.state
		}
	}
	var out []string
	for _, a := range outside {
		if st := state[a]; st != checkPass && st != checkFixedForward {
			out = append(out, a[:12])
		}
	}
	return out, nil
}

// draftCoverage resolves a draft's base and covered set (CLI-INV-95). With no base to take and an
// earlier commit of the change that did not pass, it refuses and asks for --base (review F6).
func draftCoverage(ctx context.Context, root string, ledger *store.Store, sha, baseFlag string, truth draftFile, cover coverSource, fresh func(context.Context, string) (draftFile, error)) (reviewUnit, string, []droppedPromise, error) {
	base, err := draftBase(ctx, root, baseFlag)
	if err != nil {
		return reviewUnit{}, "", nil, err
	}
	earlier, err := needsBase(ctx, root, ledger, sha, base)
	if err != nil {
		return reviewUnit{}, "", nil, err
	}
	switch {
	case len(earlier) > 0 && base == "":
		return reviewUnit{}, "", nil, fmt.Errorf("review draft: earlier commits of this change did not pass (%s), so this is a review of the whole change, which needs its base: there is no origin/HEAD, origin/main or origin/master to take it from; pass --base <ref>", strings.Join(earlier, ", "))
	case len(earlier) > 0:
		return reviewUnit{}, "", nil, fmt.Errorf("review draft: earlier commits of this change did not pass (%s) and are not after the base %s, so the review would leave them out; pass --base <ref> with an earlier base", strings.Join(earlier, ", "), short(base, 12))
	case base == "":
		return oneCommitUnit(ctx, root, sha), "", nil, nil
	}
	if base == sha || !isAncestor(ctx, root, base, sha) {
		return reviewUnit{}, "", nil, fmt.Errorf("review draft: the base %s is not an ancestor of %s; pass --base <ref>", short(base, 12), sha[:12])
	}
	lines, err := cover(ctx, base)
	if err != nil {
		return reviewUnit{}, "", nil, err
	}
	u, change, dropped, err := reviewCoverage(ctx, root, sha, base, lines, truth, fresh)
	if err != nil {
		return reviewUnit{}, "", nil, fmt.Errorf("review draft: %v", err)
	}
	return u, change, dropped, nil
}

// sealIndependence is the independence rule seal applies; a variable only so a test can seal what an
// honest seal refuses, and prove `check` refuses it on its own (code review F8).
var sealIndependence = coverIndependence

// sealCoverage re-derives a draft's covered set at seal (CLI-INV-95): it refuses when it differs from
// the draft's, or when the reviewer is not independent of C and every covered commit; it returns the
// unit, the change, the dropped promises with the reviewer's decisions, and whether any drop was not
// accepted.
func sealCoverage(ctx context.Context, root, reviewer string, edited, truth draftFile, cover coverSource, fresh func(context.Context, string) (draftFile, error)) (reviewUnit, string, []droppedPromise, bool, error) {
	sha := truth.Commit
	if edited.Base == "" {
		if len(edited.Covers) > 0 || len(edited.Dropped) > 0 {
			return reviewUnit{}, "", nil, false, errors.New("seal: draft.json covers commits but has no base; delete the draft and run `proofbound review draft` again")
		}
		return oneCommitUnit(ctx, root, sha), "", nil, false, nil
	}
	if cover == nil || !sha40RE.MatchString(edited.Base) {
		return reviewUnit{}, "", nil, false, errors.New("seal: this draft is a review of the whole change; seal it with `proofbound review seal`")
	}
	if edited.Base == sha || !isAncestor(ctx, root, edited.Base, sha) {
		return reviewUnit{}, "", nil, false, fmt.Errorf("seal: the draft's base %s is not an ancestor of %s; nothing written", short(edited.Base, 12), sha[:12])
	}
	lines, err := cover(ctx, edited.Base)
	if err != nil {
		return reviewUnit{}, "", nil, false, err
	}
	u, change, dropped, err := reviewCoverage(ctx, root, sha, edited.Base, lines, truth, fresh)
	if err != nil {
		return reviewUnit{}, "", nil, false, fmt.Errorf("seal: %v", err)
	}
	given := append([]string{}, edited.Covers...)
	sort.Strings(given)
	if strings.Join(given, ",") != strings.Join(u.Covers, ",") {
		return reviewUnit{}, "", nil, false, fmt.Errorf("seal: the commits this review of the whole change covers are now [%s], not [%s] as in the draft; delete the draft and run `proofbound review draft` again; nothing written", shortJoin(u.Covers), shortJoin(given))
	}
	sigs, err := commitSignatures(ctx, root, edited.Base)
	if err != nil {
		return reviewUnit{}, "", nil, false, err
	}
	keys := declaredKeys(ctx, root, "HEAD")
	for _, c := range append([]string{sha}, u.Covers...) {
		d := truth
		if c != sha {
			d, _ = fresh(ctx, c)
		}
		if why := sealIndependence(ctx, root, sigs, keys, reviewer, c, draftOwners(d)); why != "" {
			return reviewUnit{}, "", nil, false, fmt.Errorf("seal: a review of the whole change must be independent of every commit it covers: %s; a different reviewer must review it; nothing written", why)
		}
	}
	decided, needsWork := decideDropped(dropped, edited.Dropped)
	return u, change, decided, needsWork, nil
}

func shortJoin(shas []string) string {
	var out []string
	for _, s := range shas {
		out = append(out, short(s, 12))
	}
	return strings.Join(out, ", ")
}

// withUnitArea adds a unit's out-of-area list to a ledger draft (draft and the Review bench).
func withUnitArea(ctx context.Context, root string, d draftFile, u reviewUnit) (draftFile, areaResult, error) {
	area, err := unitArea(ctx, root, u)
	if err != nil {
		return d, area, err
	}
	d.OutOfArea = areaDraft(area)
	return d, area, nil
}

// touchedBy marks each out-of-area hunk of a covering unit with the commits in base..C that last
// touched it (`git log -L`, display only: it never changes what is judged, spec §1).
func touchedBy(ctx context.Context, root string, u reviewUnit, hunks []areaHunk) map[string][]string {
	out := map[string][]string{}
	for _, h := range hunks {
		var raw string
		if lo, hi, whole, ok := lineSpan(h.Lines); ok && !whole {
			raw = gitOutput(ctx, root, "log", "--format=%H", "-s", fmt.Sprintf("-L%d,%d:%s", lo, hi, h.Path), u.Base+".."+u.Commit)
		} else {
			raw = gitOutput(ctx, root, "--literal-pathspecs", "log", "--format=%H", u.Base+".."+u.Commit, "--", h.Path)
		}
		var by []string
		for _, sha := range strings.Fields(raw) {
			if sha40RE.MatchString(sha) && !containsString(by, sha[:12]) {
				by = append(by, sha[:12])
			}
		}
		if len(by) > 0 {
			out[h.Path+" "+h.Lines] = by
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func p2(w io.Writer, format string, a ...any) error {
	_, err := fmt.Fprintf(w, format, a...)
	return err
}

// writeCoverLines prints what makes a draft a review of the whole change.
func writeCoverLines(w io.Writer, u reviewUnit, change string, dropped []droppedPromise, area areaResult) error {
	p := func(format string, a ...any) error { _, err := fmt.Fprintf(w, format, a...); return err }
	if err := p("review of the whole change sdd:%s from %s: it covers %s, which did not pass; it judges `git diff --no-renames %s %s` over the change's paths\n", change, u.Base[:12], shortJoin(u.Covers), u.Base[:12], u.Commit[:12]); err != nil {
		return err
	}
	for _, d := range dropped {
		what := "dropped"
		if d.Changed {
			what = "changed"
		}
		if err := p("%s since %s: %s %s; decide\n", what, d.Commit[:12], printableUnit(d.Requirement), printableUnit(d.Obligation)); err != nil {
			return err
		}
	}
	if len(dropped) > 0 {
		if err := p("decide each in dropped: \"accept\" with a reason if it was dropped on purpose; any other drop makes the review NEEDS_WORK\n"); err != nil {
			return err
		}
	}
	for _, p := range area.Reconsidered {
		if err := p2(w, "area: %s is inside the area, but holds (or took over, in a move) a part an earlier review of this change rejected, so its hunks below need a decision again\n", printableUnit(p)); err != nil {
			return err
		}
	}
	for _, warning := range area.Warnings {
		if err := p("area: warning: %s\n", printableUnit(warning)); err != nil {
			return err
		}
	}
	return nil
}

// writeAreaLinesMarked is writeAreaLines with each hunk's last-touching commits, when known.
func writeAreaLinesMarked(w io.Writer, area areaResult, touched map[string][]string) error {
	if len(touched) == 0 {
		return writeAreaLines(w, area)
	}
	marked := area
	marked.Hunks = nil
	for _, h := range area.Hunks {
		if by := touched[h.Path+" "+h.Lines]; len(by) > 0 {
			h.Lines += " (last touched by " + strings.Join(by, ", ") + ")"
		}
		marked.Hunks = append(marked.Hunks, h)
	}
	return writeAreaLines(w, marked)
}

// auditUnits are the covering units the Audit room recomputes C10, C11 and C12 over (§11 N4): for
// each FIXFWD record at HEAD that verifies against HEAD's keys and whose base passes §11 N1, the
// diff from its base. Every other claiming commit keeps its one-commit unit.
func auditUnits(ctx context.Context, root, head string) map[string]reviewUnit {
	out := map[string]reviewUnit{}
	keys := declaredKeys(ctx, root, head)
	for _, p := range strings.Split(gitOutput(ctx, root, "ls-tree", "--name-only", head, "--", verdictsDir), "\n") {
		p = strings.TrimSpace(p)
		if !strings.HasPrefix(p, fixfwdRecordPrefix) {
			continue
		}
		r, err := parseFixfwd(p, headBlob(ctx, root, head, p))
		if err != nil {
			continue
		}
		if _, err := verifyRecord(r.raw, fixfwdSchema, keys); err != nil || baseProblem(ctx, root, r.base, r.commit, head, r.covers) != "" {
			continue
		}
		if u, err := coveringUnit(ctx, root, r.base, r.commit, r.covers); err == nil {
			out[r.commit] = u
		}
	}
	return out
}

// unitFor is the unit a control recomputes a claiming commit over.
func (rep *auditReport) unitFor(ctx context.Context, root, sha string) reviewUnit {
	if u, ok := rep.units[sha]; ok {
		return u
	}
	return oneCommitUnit(ctx, root, sha)
}

// unitRecordProblem is "" when a unit record states the unit the control recomputed: a v2 record's
// from and covers are its FIXFWD record's, and a v1 record belongs to a one-commit unit.
func unitRecordProblem(u reviewUnit, fields map[string]string, what string) string {
	_, covers, _ := unitFields(u)
	switch {
	case u.covering() && (fields["from"] != u.Base || fields["covers"] != covers):
		return "the " + what + " record does not judge the unit its FIXFWD record names"
	case !u.covering() && (fields["from"] != "" || fields["covers"] != ""):
		return "the " + what + " record judges a whole change, but no FIXFWD record at HEAD names it"
	}
	return ""
}

// closeFixedForward closes every C1, C10, C11 and C12 exception of a FIXED FORWARD commit as "fixed
// forward by <C12>", through the same records `check` judged with (spec §3, §11 N4), never through a
// person-recorded `fixed_by` (CLI-INV-39).
func closeFixedForward(rep *auditReport, lines []checkLine, ff fixedForward) {
	fixed := map[string][]fixfwdRecord{}
	for _, l := range lines {
		if l.state != checkFixedForward {
			continue
		}
		for _, byChange := range ff.by[l.commit] {
			fixed[l.commit] = append(fixed[l.commit], byChange)
		}
	}
	for i := range rep.Exceptions {
		e := &rep.Exceptions[i]
		recs := fixed[e.Commit]
		if len(recs) == 0 {
			continue
		}
		switch e.Control {
		case "C1", "C10", "C11", "C12":
		default:
			continue
		}
		sort.Slice(recs, func(a, b int) bool { return recs[a].path < recs[b].path })
		r := recs[0]
		var reviews []string
		for p := range r.records {
			if strings.HasPrefix(strings.TrimPrefix(p, verdictsDir), "OV-") {
				reviews = append(reviews, p)
			}
		}
		sort.Strings(reviews)
		e.Outcome = &outcomeView{Outcome: outcomeFixedForward, FixedBy: r.commit, By: printableUnit(r.by), At: r.at, Verified: true, Path: r.path,
			Reason: "the review of the whole change " + strings.Join(reviews, ", ") + " passed and covers this commit; its own review records stay as they were"}
	}
	rep.Headline = auditHeadline(*rep)
}

// outcomeFixedForward is the closed state of an exception a review of the whole change fixed.
const outcomeFixedForward = "fixed forward"

// warrantyV2Fields gives a warranty body the v2 fields (W-INV-14, spec §4 and §12): the AREA and
// TESTS records of its commit's review at HEAD, and, for a review of the whole change, its PROV and
// FIXFWD records, the commits it covers and the promises it dropped. A body with none stays v1.
func warrantyV2Fields(ctx context.Context, root, sha string, b *pbwarranty.Body) error {
	head, err := resolveCommit(ctx, root, "HEAD")
	if err != nil {
		return err
	}
	cite := func(rel string) bool {
		data := headBlob(ctx, root, head, rel)
		if data == nil {
			return false
		}
		b.Records = append(b.Records, pbwarranty.RecordRef{Path: rel, SHA256: sha256Hex(data)})
		return true
	}
	cite(areaRecordPath(sha))
	cite(testsRecordPath(sha))
	if data := headBlob(ctx, root, head, fixfwdRecordPath(sha)); data != nil {
		r, err := parseFixfwd(fixfwdRecordPath(sha), data)
		if err != nil {
			return fmt.Errorf("warranty: %s: %v", fixfwdRecordPath(sha), err)
		}
		cite(provRecordPath(sha))
		cite(fixfwdRecordPath(sha))
		b.Covers, b.Dropped = r.covers, r.dropped
		if len(b.Dropped) == 0 {
			b.Dropped = nil
		}
		b.FixFwdRecord = &pbwarranty.RecordRef{Path: r.path, SHA256: sha256Hex(data)}
	}
	if len(b.Records) == 0 && b.FixFwdRecord == nil {
		b.Records = nil
		return nil
	}
	sort.Slice(b.Records, func(i, j int) bool { return b.Records[i].Path < b.Records[j].Path })
	b.Schema = pbwarranty.SchemaV2
	return nil
}

// recordSchemas are the schemas a cited record may have, by its file name prefix.
var recordSchemas = map[string][]string{
	"AREA-":   {areaSchema, areaSchemaV2},
	"TESTS-":  {testsSchema, testsSchemaV2},
	"PROV-":   {provSchema, provSchemaV2},
	"FIXFWD-": {fixfwdSchema},
	"ACC-":    {accSchema},
}

// citedRecordProblem is §12's check of one cited record: at HEAD with its digest, verifying by its own
// signature rule against the keys HEAD declares, and naming the warranted commit.
func citedRecordProblem(ctx context.Context, repo, head, commit string, ref pbwarranty.RecordRef) string {
	data := headBlob(ctx, repo, head, ref.Path)
	if data == nil {
		return "cited record " + printableUnit(ref.Path) + " is not at HEAD"
	}
	if sha256Hex(data) != ref.SHA256 {
		return "cited record " + ref.Path + " differs at HEAD"
	}
	var allowed []string
	for prefix, schemas := range recordSchemas {
		if strings.HasPrefix(ref.Path, verdictsDir+prefix) && ref.Path == verdictsDir+prefix+commit[:12]+".json" {
			allowed = schemas
		}
	}
	schema := recordSchema(data)
	if !containsString(allowed, schema) {
		return "cited record " + ref.Path + " is not a record of " + commit[:12]
	}
	fields, err := verifyRecord(data, schema, declaredKeys(ctx, repo, head))
	if err != nil {
		return "cited record " + ref.Path + " does not verify: " + err.Error()
	}
	if fields["commit"] != commit {
		return "cited record " + ref.Path + " names another commit"
	}
	return ""
}

// warrantyV2Problem is what `warranty verify --repo` adds for a v2 body (W-INV-14): every cited
// record checks out, the body's covers and dropped are its FIXFWD record's, and §2's FIXED FORWARD
// rule holds again for each covered commit at the clone's HEAD (C itself is proven by checks 1-9).
func warrantyV2Problem(ctx context.Context, repo string, b pbwarranty.Body) string {
	head, err := resolveCommit(ctx, repo, "HEAD")
	if err != nil {
		return "clone has no HEAD commit"
	}
	for _, ref := range b.Records {
		if why := citedRecordProblem(ctx, repo, head, b.Commit, ref); why != "" {
			return why
		}
		if strings.HasPrefix(ref.Path, verdictsDir+"ACC-") {
			if why := citedAcceptanceProblem(headBlob(ctx, repo, head, ref.Path), b); why != "" {
				return why
			}
		}
	}
	if b.FixFwdRecord == nil {
		return ""
	}
	if why := citedRecordProblem(ctx, repo, head, b.Commit, *b.FixFwdRecord); why != "" {
		return why
	}
	r, err := parseFixfwd(b.FixFwdRecord.Path, headBlob(ctx, repo, head, b.FixFwdRecord.Path))
	if err != nil {
		return "the FIXFWD record: " + err.Error()
	}
	dropped := r.dropped
	if len(dropped) == 0 {
		dropped = nil
	}
	if strings.Join(r.covers, ",") != strings.Join(b.Covers, ",") {
		return "the warranty's covers differ from its FIXFWD record"
	}
	if fmt.Sprint(dropped) != fmt.Sprint(b.Dropped) {
		return "the warranty's dropped promises differ from its FIXFWD record"
	}
	// C's reviewer by check's own rule (verdictReviewerAtHead), never by the body alone.
	reviewer := verdictReviewerAtHead(ctx, repo, head, b.Commit)
	sigs, err := commitSignatures(ctx, repo, r.base)
	if err != nil {
		return err.Error()
	}
	env := &fixfwdEnv{root: repo, head: head, sigs: sigs,
		inRange: func(a string) bool {
			return a != r.base && isAncestor(ctx, repo, r.base, a) && isAncestor(ctx, repo, a, head)
		},
		owners: func(a string) []string {
			owners, _ := pbwarranty.SpecOwners(ctx, repo, a, r.change)
			return owners
		},
		reviewer: func(string) string { return reviewer },
		pass:     func(c string) bool { return c == b.Commit },
	}
	if why := env.verifyFixfwd(ctx, r); why != "" {
		return "the FIXFWD record fixes nothing forward: " + why
	}
	for _, a := range r.covers {
		if why := env.coveredProblem(ctx, r, a); why != "" {
			return "the FIXFWD record does not fix " + short(a, 12) + " forward: " + why
		}
	}
	return ""
}

// verifyWarranty is the warranty package's check plus, with a repository, W-INV-14's checks of a v2
// body; any of them failing is INVALID, which wins over UNREVIEWED.
func verifyWarranty(ctx context.Context, f pbwarranty.File, repo, trustKey string) ([]pbwarranty.ProvenReviewer, error) {
	proven, err := pbwarranty.VerifyReport(ctx, f, repo, trustKey)
	if repo == "" || (f.Body.Schema != pbwarranty.SchemaV2 && f.Body.Schema != pbwarranty.SchemaV3) || (err != nil && !errors.Is(err, pbwarranty.ErrUnreviewed)) {
		return proven, err
	}
	if why := warrantyV2Problem(ctx, repo, f.Body); why != "" {
		return nil, errors.New(why)
	}
	if why := warrantyKindsProblem(ctx, repo, f.Body); why != "" {
		return nil, errors.New(why)
	}
	return proven, err
}

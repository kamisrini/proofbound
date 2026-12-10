package cli

import (
	"context"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	intentsdd "github.com/kamisrini/proofbound/kernel/internal/connector/intent/sdd"
)

// Living promises (docs/plans/p8-living-promises-spec.md, CLI-INV-141..146): a PROVEN promise is
// watched after its proof. fillCodeSince is a post-pass with git access over computePromises' pure
// output, like fillWhy: it picks each promise's proof commit R, the code that proof covered, and
// whether that code's content differs at HEAD's committed tree. Nothing in the record changes.

const (
	codeSinceMaxFiles   = 20
	codeSinceMaxCommits = 10
)

// codeSinceProof is a PROVEN promise's code signal (CLI-INV-142).
type codeSinceProof struct {
	// Changed: some proven path's content differs between R and HEAD's committed tree.
	Changed bool `json:"changed"`
	// ProvedAt is R, the proof commit compared with ("" when every proof commit is missing).
	ProvedAt string `json:"proved_at,omitempty"`
	// Intent is the change intent the proof came from (the slice's when decided Via one).
	Intent       string        `json:"intent"`
	ChangedFiles []string      `json:"changed_files,omitempty"`
	MoreFiles    int           `json:"more_files,omitempty"`
	Since        []sinceCommit `json:"since,omitempty"`
	MoreSince    int           `json:"more_since,omitempty"`
	// ProofNotInHistory: R exists but is not an ancestor of HEAD; Since is then empty.
	ProofNotInHistory bool `json:"proof_not_in_history,omitempty"`
	// ProofCommitMissing: no proof commit is in the object store; no comparison was possible.
	ProofCommitMissing bool `json:"proof_commit_missing,omitempty"`
	// SameAs names the first promise of the same change proved by the same intent at the same R: its
	// proven code is the same, so a change marks both (decision 2).
	SameAs string   `json:"same_as,omitempty"`
	Notes  []string `json:"notes,omitempty"`
	// LockHeld names the behavior locks that accepted every commit in Since (P13 §5): the code changed
	// only in rewrites a lock judged, shown as "(behavior lock held)". Display only; never counted.
	LockHeld []string `json:"lock_held,omitempty"`
}

// sinceCommit is one commit of R..HEAD that changed a differing proven path, with every relation
// that applies (CLI-INV-142).
type sinceCommit struct {
	Commit    string   `json:"commit"`
	Subject   string   `json:"subject"`
	Relations []string `json:"relations"`
}

// Words of the shown outcomes and notes (the report, the page and Now use the same).
const (
	noteDiverged      = "several proofs on diverged history; compared with "
	noteSomeMissing   = "an earlier proof's commit is missing"
	noteNotCovering   = "covering review not recoverable at HEAD"
	wordsNotInHistory = "the proof's commit is not in this branch's history; its code has changed"
	wordsMissing      = "the proof's commit is not in this repository (for example a squash-merged branch, then garbage collection): no comparison is possible"
)

// excludedFromProof is what is not the code a reviewer judged (CLI-INV-141): spec folders, whose
// words CHANGED AFTER PROOF tracks, and trust configuration. Everything else counts.
func excludedFromProof(path string) bool {
	for _, dir := range []string{"openspec/", "specs/", ".proofbound/", "gates/", "docs/verification/verdicts/"} {
		if strings.HasPrefix(path, dir) {
			return true
		}
	}
	return path == claudeSettingsPath || path == ".github/workflows/proofbound.yml"
}

// codeUnits is auditUnits: the covering units the Audit room recovers at HEAD, read once per pass.
// A variable so a test can hand the re-check a covering unit without a full fix-forward review.
var codeUnits = auditUnits

// codeMemo keeps each commit's own changed paths by commit SHA (immutable), shared across promises
// and computes (the UI server keeps one; §1a). nil memoizes for one call only.
type codeMemo struct {
	mu    sync.Mutex
	paths map[string][]string
}

func (m *codeMemo) get(sha string) ([]string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.paths[sha]
	return p, ok
}

func (m *codeMemo) put(sha string, paths []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.paths == nil {
		m.paths = map[string][]string{}
	}
	m.paths[sha] = paths
}

// fillCodeSince sets CodeSinceProof on every PROVEN promise that carries the signal (CLI-INV-141,
// CLI-INV-142), at head's committed tree (root's HEAD when ""). It never fails the compute: what
// cannot be compared is a shown outcome or no signal.
func fillCodeSince(ctx context.Context, root, head string, changes []promiseChange) {
	fillCodeSinceMemo(ctx, root, head, changes, nil)
}

// codeRun is one fillCodeSince pass: its git reads, each done once.
type codeRun struct {
	ctx        context.Context
	root, head string
	memo       *codeMemo
	exists     map[string]bool
	ancestors  map[string]map[string]bool
	diffs      map[string]map[string]bool
	inHistory  map[string]bool
	logs       map[string][]logCommit
	units      map[string]reviewUnit
	unitsRead  bool
	newest     map[string][2]string
	results    map[string]*codeSinceProof
	computed   map[string]bool
}

// logCommit is one commit of `git log R..HEAD` with the paths it changed.
type logCommit struct {
	sha, subject, body string
	paths              []string
}

func fillCodeSinceMemo(ctx context.Context, root, head string, changes []promiseChange, memo *codeMemo) {
	if head == "" {
		head = "HEAD"
	}
	head = strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", "--end-of-options", head+"^{commit}"))
	if len(head) != 40 {
		return
	}
	// P11 (CLI-INV-172): the production post-pass runs after this one, at the same point, wherever
	// promises are shown.
	defer fillProduction(ctx, root, head, changes)
	if memo == nil {
		memo = &codeMemo{}
	}
	r := &codeRun{ctx: ctx, root: root, head: head, memo: memo, ancestors: map[string]map[string]bool{}, diffs: map[string]map[string]bool{},
		inHistory: map[string]bool{}, logs: map[string][]logCommit{}, newest: map[string][2]string{}, results: map[string]*codeSinceProof{}, computed: map[string]bool{}}
	// Which proof commits are in the object store: one batch read for the whole pass.
	var all []string
	for _, pc := range changes {
		for _, p := range pc.Promises {
			if p.State == promiseProven {
				all = append(all, p.proofCommits...)
			}
		}
	}
	r.exists = commitsPresent(ctx, root, all)
	defer fillLockHeld(ctx, root, head, changes)
	for i := range changes {
		pc := &changes[i]
		if pc.facts == nil {
			continue
		}
		first := map[string]string{} // intent + R -> the first promise id of this change with it
		for j := range pc.Promises {
			p := &pc.Promises[j]
			p.CodeSinceProof = nil
			if p.State != promiseProven || len(p.proofCommits) == 0 || p.proofIntent == "" {
				continue
			}
			var present []string
			for _, c := range p.proofCommits {
				if r.exists[c] {
					present = append(present, c)
				}
			}
			var notes []string
			if len(present) < len(p.proofCommits) {
				notes = append(notes, noteSomeMissing)
			}
			if len(present) == 0 {
				p.CodeSinceProof = &codeSinceProof{Intent: p.proofIntent, ProofCommitMissing: true, Notes: []string{wordsMissing}}
				continue
			}
			R, note := r.newestOf(present)
			if note != "" {
				notes = append([]string{note}, notes...)
			}
			key := p.proofIntent + "\x00" + R
			res := r.signal(pc.facts, p.proofIntent, pc.IntentID, pc.Change, R)
			if res == nil {
				continue
			}
			cp := *res
			cp.Notes = append(append([]string{}, notes...), res.Notes...)
			if id, ok := first[key]; ok {
				cp.SameAs = id
			} else {
				first[key] = p.ID
			}
			p.CodeSinceProof = &cp
		}
	}
}

// commitsPresent reports which of shas name a commit in root's object store (one batch read).
func commitsPresent(ctx context.Context, root string, shas []string) map[string]bool {
	out := map[string]bool{}
	var uniq []string
	for _, s := range shas {
		if _, seen := out[s]; !seen && sha40RE.MatchString(s) {
			out[s] = false
			uniq = append(uniq, s)
		}
	}
	if len(uniq) == 0 {
		return out
	}
	var in strings.Builder
	for _, s := range uniq {
		in.WriteString(s + "^{commit}\n")
	}
	raw, err := gitBytesInput(ctx, root, in.String(), "cat-file", "--batch-check=%(objectname) %(objecttype)")
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(raw), "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && f[1] == "commit" {
			if _, asked := out[f[0]]; asked {
				out[f[0]] = true
			}
		}
	}
	return out
}

// newestOf is R (CLI-INV-141): the one proof commit every other is an ancestor of; when there is no
// single one (proofs on diverged branches), the one with the latest committer date, said in the
// note. Ingestion order never matters.
func (r *codeRun) newestOf(present []string) (string, string) {
	sorted := append([]string{}, present...)
	sort.Strings(sorted)
	k := strings.Join(sorted, ",")
	if v, ok := r.newest[k]; ok {
		return v[0], v[1]
	}
	R, note := sorted[0], ""
	if len(sorted) > 1 {
		heads := strings.Fields(gitOutput(r.ctx, r.root, append([]string{"merge-base", "--independent"}, sorted...)...))
		switch {
		case len(heads) == 1:
			R = heads[0]
		case len(heads) > 1:
			best, bestAt := "", int64(-1)
			for _, line := range strings.Split(gitOutput(r.ctx, r.root, append([]string{"log", "--no-walk=unsorted", "--format=%H %ct"}, heads...)...), "\n") {
				f := strings.Fields(line)
				if len(f) != 2 {
					continue
				}
				at, err := strconv.ParseInt(f[1], 10, 64)
				if err != nil {
					continue
				}
				if at > bestAt || at == bestAt && f[0] > best {
					best, bestAt = f[0], at
				}
			}
			if best != "" {
				R, note = best, noteDiverged+short(best, 12)
			}
		}
	}
	r.newest[k] = [2]string{R, note}
	return R, note
}

// pathsOf is a claiming commit's own paths (commitChanges: no renames, the empty tree for a root); a
// merge contributes none, as CLI-INV-33 treats merges.
func (r *codeRun) pathsOf(sha string) []string {
	if p, ok := r.memo.get(sha); ok {
		return p
	}
	var out []string
	if !isMerge(r.ctx, r.root, sha) {
		changes, err := commitChanges(r.ctx, r.root, sha)
		if err != nil {
			return nil // not memoized: a read that failed is tried again next time
		}
		for _, ch := range changes {
			out = append(out, ch.path)
		}
	}
	if out == nil {
		out = []string{}
	}
	r.memo.put(sha, out)
	return out
}

// ancestorsOf is R and every ancestor of it (one rev-list per R).
func (r *codeRun) ancestorsOf(R string) map[string]bool {
	if a, ok := r.ancestors[R]; ok {
		return a
	}
	a := map[string]bool{}
	for _, s := range strings.Fields(gitOutput(r.ctx, r.root, "rev-list", R, "--")) {
		a[s] = true
	}
	r.ancestors[R] = a
	return a
}

// differs is every path whose content differs between R and HEAD's committed tree, read with no
// pathspec (round 2 H2): the proven set is matched in Go, so an empty set can never become a
// whole-tree diff and no path is ever read as a glob.
func (r *codeRun) differs(R string) map[string]bool {
	if d, ok := r.diffs[R]; ok {
		return d
	}
	d := map[string]bool{}
	raw, err := gitBytes(r.ctx, r.root, "diff", "--name-only", "-z", "--no-renames", "--no-ext-diff", "--ignore-submodules=none", R, r.head)
	if err == nil {
		for _, p := range strings.Split(string(raw), "\x00") {
			if p != "" {
				d[p] = true
			}
		}
	}
	r.diffs[R] = d
	return d
}

// provenCode is the union of CLI-INV-141: the intent's claiming commits that are R or its
// ancestors, plus R's covering unit when auditUnits recovers one at HEAD, minus the exclusions.
func (r *codeRun) provenCode(f *promiseFacts, intent, R string) (map[string]bool, []string) {
	var notes []string
	in := map[string]bool{}
	anc := r.ancestorsOf(R)
	for _, c := range f.claims[intent] {
		if anc[c] {
			for _, p := range r.pathsOf(c) {
				in[p] = true
			}
		}
	}
	if !r.unitsRead {
		r.units, r.unitsRead = codeUnits(r.ctx, r.root, r.head), true
	}
	if u, ok := r.units[R]; ok {
		for _, p := range u.Paths {
			in[p] = true
		}
	} else if _, err := gitBytes(r.ctx, r.root, "cat-file", "-e", r.head+":"+fixfwdRecordPath(R)); err == nil {
		// A FIXFWD record names R but does not verify at HEAD: R's own commit stands in for it.
		notes = append(notes, noteNotCovering)
		for _, p := range r.pathsOf(R) {
			in[p] = true
		}
	}
	for p := range in {
		if excludedFromProof(p) {
			delete(in, p)
		}
	}
	return in, notes
}

// signal is the code signal of (intent, R), computed once per pass (one content diff per distinct
// (intent, R), one log per changed proof; nothing per promise, CLI-INV-146). nil: no signal.
func (r *codeRun) signal(f *promiseFacts, intent, rowIntent, rowChange, R string) *codeSinceProof {
	// The relations depend on the row (which change "this change" is), so the key includes it.
	key := intent + "\x00" + R + "\x00" + rowIntent
	if r.computed[key] {
		return r.results[key]
	}
	r.computed[key] = true
	proven, notes := r.provenCode(f, intent, R)
	if len(proven) == 0 {
		return nil // empty proven code: no comparison runs (review H1)
	}
	diff := r.differs(R)
	var changed []string
	for p := range proven {
		if diff[p] {
			changed = append(changed, p)
		}
	}
	if len(changed) == 0 {
		return nil
	}
	sort.Strings(changed)
	res := &codeSinceProof{Changed: true, ProvedAt: R, Intent: intent, Notes: notes}
	res.ChangedFiles = changed
	if len(changed) > codeSinceMaxFiles {
		res.ChangedFiles, res.MoreFiles = append([]string{}, changed[:codeSinceMaxFiles]...), len(changed)-codeSinceMaxFiles
	}
	inHistory, ok := r.inHistory[R]
	if !ok {
		inHistory = isAncestor(r.ctx, r.root, R, r.head)
		r.inHistory[R] = inHistory
	}
	if !inHistory {
		res.ProofNotInHistory = true
		r.results[key] = res
		return res
	}
	want := map[string]bool{}
	for _, p := range changed {
		want[p] = true
	}
	var since []sinceCommit
	for _, c := range r.logSince(R) {
		touches := false
		for _, p := range c.paths {
			touches = touches || want[p]
		}
		if touches {
			since = append(since, sinceCommit{Commit: c.sha, Subject: printableUnit(c.subject), Relations: relations(f, c, intent, rowIntent, rowChange, R)})
		}
	}
	if len(since) > codeSinceMaxCommits {
		res.MoreSince = len(since) - codeSinceMaxCommits
		since = since[:codeSinceMaxCommits]
	}
	res.Since = since
	r.results[key] = res
	return res
}

// logMark starts each commit of logSince's output; a commit message cannot hold a NUL.
const logMark = "\x00\x01pb-commit\x01"

// logSince is R..HEAD, newest first, with each commit's paths: no renames, and with --cc a merge
// lists only the paths it resolved differently from all its parents. No pathspec (CLI-INV-142).
func (r *codeRun) logSince(R string) []logCommit {
	if l, ok := r.logs[R]; ok {
		return l
	}
	var out []logCommit
	raw, err := gitBytes(r.ctx, r.root, "log", "-z", "--no-renames", "--cc", "--name-only", "--format="+"%x00%x01pb-commit%x01%H%x00%s%x00%b%x00", R+".."+r.head, "--")
	if err == nil {
		for _, rec := range strings.Split("\x00"+string(raw), logMark)[1:] {
			f := strings.SplitN(rec, "\x00", 4)
			if len(f) < 3 {
				continue
			}
			c := logCommit{sha: f[0], subject: f[1], body: f[2]}
			if len(f) == 4 {
				for _, p := range strings.Split(f[3], "\x00") {
					p = strings.TrimLeft(p, "\n")
					if p != "" {
						c.paths = append(c.paths, p)
					}
				}
			}
			out = append(out, c)
		}
	}
	r.logs[R] = out
	return out
}

var revertRE = regexp.MustCompile(`(?m)^This reverts commit ([0-9a-f]{7,40})\.`)

// relations are every relation of a commit since the proof (CLI-INV-142, review L3).
func relations(f *promiseFacts, c logCommit, intent, rowIntent, rowChange, R string) []string {
	var out []string
	claimed, recorded := f.claimedBy[c.sha]
	var mine []string // the claimed intents that are this change (review MED-1: only their verdicts count)
	var others []string
	for _, i := range claimed {
		name := f.names[i]
		if name == "" {
			name = i
		}
		switch {
		case i == intent || i == rowIntent || strings.HasPrefix(name, rowChange+intentsdd.SliceSep):
			mine = append(mine, i)
		default:
			if !containsString(others, name) {
				others = append(others, name)
			}
		}
	}
	if len(mine) > 0 {
		st := f.status[intent+"\x00"+c.sha]
		for _, i := range mine {
			if st == "" {
				st = f.status[i+"\x00"+c.sha]
			}
		}
		if st != "" {
			out = append(out, "claims this change, reviewed: "+printableUnit(st))
		} else {
			out = append(out, "claims this change, not reviewed")
		}
	}
	for _, o := range others {
		out = append(out, "claims "+printableUnit(o))
	}
	switch {
	case !recorded:
		out = append(out, "not in the record")
	case len(claimed) == 0:
		out = append(out, "claims nothing")
	}
	// Reverts are read from the message body: git writes "This reverts commit <sha>." there.
	for _, m := range revertRE.FindAllStringSubmatch(c.body, -1) {
		for _, target := range append([]string{R}, f.claims[intent]...) {
			if strings.HasPrefix(target, m[1]) {
				w := "reverts " + short(target, 12)
				if !containsString(out, w) {
					out = append(out, w)
				}
				break
			}
		}
	}
	return out
}

// codeChanged reports whether p carries the "code changed since" signal.
func codeChanged(p promiseView) bool {
	return p.State == promiseProven && p.CodeSinceProof != nil && p.CodeSinceProof.Changed
}

// RelationWords are the relations as one phrase (a relation may hold a comma).
func (c sinceCommit) RelationWords() string { return strings.Join(c.Relations, "; ") }

// sinceWords is one since commit in the words the report, the page and Now use.
func sinceWords(c sinceCommit) string {
	return short(c.Commit, 12) + " \"" + c.Subject + "\" (" + c.RelationWords() + ")"
}

// recheckCommand is the re-check a person or the change's own agent runs (§4).
func recheckCommand(change string) string {
	return "proofbound report promises --recheck " + change
}

// gitBytesInput is gitBytes with stdin.
func gitBytesInput(ctx context.Context, root, input string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", root}, args...)...)
	cmd.Env = repositoryGitEnv()
	cmd.Stdin = strings.NewReader(input)
	return cmd.Output()
}

// fillLockHeld marks each code-changed promise whose every Since commit has a LOCK record at head with
// every lock HELD and its lock verdicts there (P13 §5): "PROVEN, code changed since (behavior lock
// held)". Display only, so it reads the records without judging them again.
func fillLockHeld(ctx context.Context, root, head string, changes []promiseChange) {
	held := map[string][]string{}
	for _, r := range lockRecordsAt(ctx, root, head) {
		if !r.allHeld() || headBlob(ctx, root, head, verdictsDir+"OV-"+r.commit[:12]+"-lock-1.md") == nil {
			continue
		}
		for _, l := range r.locks {
			held[r.commit] = append(held[r.commit], l.Name)
		}
	}
	if len(held) == 0 {
		return
	}
	for i := range changes {
		for j := range changes[i].Promises {
			cs := changes[i].Promises[j].CodeSinceProof
			if cs == nil || !cs.Changed || len(cs.Since) == 0 || cs.MoreSince > 0 {
				continue
			}
			names := map[string]bool{}
			all := true
			for _, c := range cs.Since {
				all = all && len(held[c.Commit]) > 0
				for _, n := range held[c.Commit] {
					names[n] = true
				}
			}
			if all {
				cs.LockHeld = sortedKeys(names)
			}
		}
	}
}

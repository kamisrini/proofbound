package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Runnable behavior locks (docs/plans/p13-runnable-behavior-locks-spec.md, CLI-INV-181..187): a person
// commits `.proofbound/locks/<name>.json`, Proofbound runs it against a rewrite and, in CI, an fl- key
// signs the outcome. A lock never writes code and nothing here calls a model.

const (
	lockDir            = ".proofbound/locks/"
	lockSchema         = "proofbound.lock.v1"
	lockReviewSchema   = "proofbound.lock-review.v1"
	lockOutcomeSchema  = "proofbound.lock-outcome.v1"
	lockRecordPrefix   = "docs/verification/verdicts/LOCK-"
	lockSeedTag        = "proofbound.lock.seed.v1"
	lockSampleTag      = "proofbound.lock.sample.v1"
	lockMaxOut         = 1 << 20
	lockMaxCases       = 32
	lockMinValid       = 10
	lockMaxControls    = 6
	lockPerFileMutants = 5

	lockHeld = "HELD"
	lockFail = "FAIL"
	lockWeak = "WEAK"
)

var (
	lockNameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)
	lockExtRE  = regexp.MustCompile(`^\.[a-z0-9]{1,8}$`)
	// lockVerdictIDRE names a lock verdict (§4): OV-<sha12>-lock-<n>, so the ledger alone tells a lock
	// verdict from any other and P8 can leave it out of every proof (r2 H2).
	lockVerdictIDRE   = regexp.MustCompile(`^OV-[0-9a-f]{12}-lock-[0-9]+$`)
	lockRequirementRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
	lockObligationRE  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	lockBlobRE        = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

// lockControlExtensions are the source languages where one more trailing newline never matters (§3.2).
var lockControlExtensions = strings.Fields(".go .py .js .mjs .cjs .ts .tsx .jsx .rs .java .kt .c .h .cc .cpp .hpp .cs .rb .php .swift .scala")

func lockRecordPath(sha string) string  { return lockRecordPrefix + sha[:12] + ".json" }
func lockFilePath(name string) string   { return lockDir + name + ".json" }
func lockOutPath(name, c string) string { return lockDir + name + "/" + c + ".out" }

type lockCase struct {
	Name string `json:"name"`
	Run  string `json:"run"`
}

type lockPromise struct {
	Requirement string `json:"requirement"`
	Obligation  string `json:"obligation"`
}

type lockAdopt struct {
	Path string `json:"path"`
	Blob string `json:"blob"`
}

// lockFile is the person's `.proofbound/locks/<name>.json` (§1). Zero numbers take their defaults;
// spot_check_percent keeps an explicit 0.
type lockFile struct {
	Schema            string        `json:"schema"`
	Area              []string      `json:"area"`
	Checks            []string      `json:"checks,omitempty"`
	Promises          []lockPromise `json:"promises"`
	Build             string        `json:"build"`
	Run               string        `json:"run,omitempty"`
	Cases             []lockCase    `json:"cases,omitempty"`
	Mutants           int           `json:"mutants,omitempty"`
	FloorPercent      int           `json:"floor_percent,omitempty"`
	SpotCheckPercent  *int          `json:"spot_check_percent,omitempty"`
	ControlExtensions []string      `json:"control_extensions,omitempty"`
	Adopt             []lockAdopt   `json:"adopt,omitempty"`
	Verifiers         []string      `json:"verifiers"`
	Workflow          string        `json:"workflow"`
	TimeoutSeconds    int           `json:"timeout_seconds,omitempty"`
}

func (f lockFile) spotPercent() int {
	if f.SpotCheckPercent == nil {
		return 10
	}
	return *f.SpotCheckPercent
}

func oneLine(s string) bool { return strings.TrimSpace(s) != "" && !strings.ContainsAny(s, "\n\r\x00") }

// parseLockFile is §1's shape: unknown fields refused, every bound checked, defaults filled in.
func parseLockFile(raw []byte) (lockFile, error) {
	var f lockFile
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return f, fmt.Errorf("not a lock file: %v", err)
	}
	bad := func(format string, a ...any) (lockFile, error) { return f, fmt.Errorf(format, a...) }
	switch {
	case f.Schema != lockSchema:
		return bad("schema must be %q", lockSchema)
	case len(f.Area) == 0:
		return bad("area must name at least one pattern")
	case len(f.Promises) == 0:
		return bad("promises must name at least one requirement obligation")
	}
	if err := checkLockCore(f); err != nil {
		return f, err
	}
	switch {
	case f.SpotCheckPercent != nil && (*f.SpotCheckPercent < 0 || *f.SpotCheckPercent > 100):
		return bad("spot_check_percent must be 0..100")
	case len(f.Verifiers) == 0:
		return bad("verifiers must name at least one fl- key")
	case checkAreaPattern(f.Workflow) != nil || !strings.HasPrefix(f.Workflow, ".github/workflows/"):
		return bad("workflow must be a path under .github/workflows/")
	}
	for _, p := range f.Promises {
		if !lockRequirementRE.MatchString(p.Requirement) || !lockObligationRE.MatchString(p.Obligation) {
			return bad("promise {%q, %q} is not a requirement id and an obligation id", p.Requirement, p.Obligation)
		}
	}
	for _, v := range f.Verifiers {
		if !isVerifierKey(v) || !keyNameFileRE.MatchString(v) {
			return bad("verifier %q is not an fl- key name", v)
		}
	}
	for _, a := range f.Adopt {
		if checkAreaPattern(a.Path) != nil || !lockBlobRE.MatchString(a.Blob) {
			return bad("adopt entry %q is not a path with a blob id", a.Path)
		}
	}
	lockDefaults(&f)
	return f, nil
}

// checkLockCore checks the fields a P13 lock and a P16 solo lock share, with the same bounds and
// messages (p16 spec §1): area, checks, build, run, cases, mutants, floor, controls, timeout.
func checkLockCore(f lockFile) error {
	switch {
	case len(f.Area) == 0:
		return errors.New("area must name at least one pattern")
	case !oneLine(f.Build):
		return errors.New("build must be one non-empty line")
	case f.Run != "" && !oneLine(f.Run):
		return errors.New("run must be one line")
	case f.Run == "" && len(f.Cases) == 0:
		return errors.New("a lock needs run, cases, or both")
	case len(f.Cases) > lockMaxCases:
		return fmt.Errorf("at most %d cases", lockMaxCases)
	case f.Mutants != 0 && (f.Mutants < 10 || f.Mutants > 100):
		return errors.New("mutants must be 10..100")
	case f.FloorPercent != 0 && (f.FloorPercent < 50 || f.FloorPercent > 100):
		return errors.New("floor_percent must be 50..100")
	case f.TimeoutSeconds < 0 || f.TimeoutSeconds > testsMaxTimeout:
		return fmt.Errorf("timeout_seconds must be 1..%d", testsMaxTimeout)
	}
	for _, p := range append(append([]string{}, f.Area...), f.Checks...) {
		if err := checkAreaPattern(p); err != nil {
			return fmt.Errorf("pattern %q %v", p, err)
		}
	}
	seen := map[string]bool{}
	for _, c := range f.Cases {
		if !lockNameRE.MatchString(c.Name) || seen[c.Name] {
			return fmt.Errorf("case name %q is not a unique name of [a-z0-9-]", c.Name)
		}
		seen[c.Name] = true
		if !oneLine(c.Run) {
			return fmt.Errorf("case %s: run must be one non-empty line", c.Name)
		}
	}
	for _, e := range f.ControlExtensions {
		if !lockExtRE.MatchString(e) {
			return fmt.Errorf("control extension %q is not .[a-z0-9]{1,8}", e)
		}
	}
	return nil
}

// lockDefaults fills the shared fields' defaults (§1).
func lockDefaults(f *lockFile) {
	if f.Mutants == 0 {
		f.Mutants = 30
	}
	if f.FloorPercent == 0 {
		f.FloorPercent = 80
	}
	if f.TimeoutSeconds == 0 {
		f.TimeoutSeconds = 300
	}
}

// lockState is one lock as it judges a commit X, read at X^1 path by path (§1.2).
type lockState struct {
	Name    string
	File    lockFile
	Blob    string // the lock file's person blob
	Commit  string // the person's commit that set it (L, shown to people)
	Invalid string // why the lock is invalid at X; "" when valid
	// Frozen is the frozen set: path -> blob id; FrozenSHA binds the lock file and it.
	Frozen    map[string]string
	FrozenSHA string
	// Ignored lists agent edits to frozen inputs; NotPart the checks paths no person wrote or adopted.
	Ignored []string
	NotPart []string
}

// inArea is the lock's area after the precedence rule (r2 M6): a path matching checks never is.
func (l lockState) inArea(p string) bool { return lockInArea(l.File, p) }

func lockInArea(f lockFile, p string) bool {
	if lockInChecks(f, p) {
		return false
	}
	for _, a := range f.Area {
		if areaMatch(a, p) {
			return true
		}
	}
	return false
}

func lockInChecks(f lockFile, p string) bool {
	for _, c := range f.Checks {
		if areaMatch(c, p) {
			return true
		}
	}
	return false
}

// lockMemo memoizes the frozen-set walk per (X^1, lock file blob) (§1.2, r2 M7).
var lockMemo = struct {
	sync.Mutex
	m map[string]lockState
}{m: map[string]lockState{}}

// lockNamesAt are the lock names any commit reachable from rev wrote a lock file for.
func lockNamesAt(ctx context.Context, root, rev string) []string {
	seen := map[string]bool{}
	for _, p := range strings.Split(gitOutput(ctx, root, "log", "--format=", "--name-only", "--no-renames", "--end-of-options", rev, "--", lockDir), "\n") {
		p = strings.TrimSpace(p)
		rest, ok := strings.CutPrefix(p, lockDir)
		if !ok || strings.Contains(rest, "/") {
			continue
		}
		if name, ok := strings.CutSuffix(rest, ".json"); ok && lockNameRE.MatchString(name) {
			seen[name] = true
		}
	}
	return sortedKeys(seen)
}

// lockTrust says whose commits count as a person's for a lock judged against base (code round H3):
// a commit that names no agent and that no ag- or fl- key signed, and that is at or before base or
// signed by a person key declared at base. Inside base..rev the author line is the pull request's to
// write, so only a person's signature counts there. A zero lockTrust (base "") trusts the whole
// history: reports and a person's own working tree.
type lockTrust struct {
	base    string
	inRange map[string][2]string // every commit in base..rev, its signature checked with base's keys
}

func newLockTrust(ctx context.Context, root, base, rev string) lockTrust {
	if base == "" {
		return lockTrust{}
	}
	t := lockTrust{base: base, inRange: map[string][2]string{}}
	sigs, err := signaturesAt(ctx, root, base, []string{base + ".." + rev})
	if err == nil {
		t.inRange = sigs
	}
	// Fail closed: a commit of the range whose signature could not be read counts as no person's.
	for _, c := range strings.Fields(gitOutput(ctx, root, "rev-list", base+".."+rev)) {
		if _, ok := t.inRange[c]; !ok {
			t.inRange[c] = [2]string{sigOther, ""}
		}
	}
	return t
}

func (t lockTrust) person(ctx context.Context, root string, sigs map[string][2]string, c string) bool {
	if notAPersonCommit(ctx, root, sigs, c) {
		return false
	}
	if s, in := t.inRange[c]; in {
		return s[0] == sigVerified && !isMachineKey(s[1])
	}
	return true
}

// versionAt is path as a person last committed it at or before rev (found false when none, or when a
// person deleted it).
func (t lockTrust) versionAt(ctx context.Context, root, rev, path string) ([]byte, bool) {
	sigs := historySignatures(ctx, root, rev)
	for _, c := range strings.Fields(gitOutput(ctx, root, "--literal-pathspecs", "log", "--format=%H", "--end-of-options", rev, "--", path)) {
		if !t.person(ctx, root, sigs, c) {
			continue
		}
		data, err := gitBytes(ctx, root, "show", c+":"+path)
		if err != nil {
			return nil, false
		}
		return data, true
	}
	return nil, false
}

// blobAt is the blob id of versionAt ("" when none).
func (t lockTrust) blobAt(ctx context.Context, root, rev, path string) string {
	sigs := historySignatures(ctx, root, rev)
	for _, c := range strings.Fields(gitOutput(ctx, root, "--literal-pathspecs", "log", "--format=%H", "--end-of-options", rev, "--", path)) {
		if t.person(ctx, root, sigs, c) {
			return strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", c+":"+path))
		}
	}
	return ""
}

// locksAt are the locks with a person's version at rev, each judged for commit x ("" x: no x-bound
// rule), trusting the whole history. A name whose lock file no person ever committed is no lock.
func locksAt(ctx context.Context, root, rev, x string) []lockState {
	return locksFrom(ctx, root, "", rev, x)
}

// locksFrom is locksAt judged against base (lockTrust).
func locksFrom(ctx context.Context, root, base, rev, x string) []lockState {
	var out []lockState
	for _, name := range lockNamesAt(ctx, root, rev) {
		if l, ok := lockFrom(ctx, root, base, rev, x, name); ok {
			out = append(out, l)
		}
	}
	return out
}

// lockAt reads lock name at rev path by path, trusting the whole history; ok is false when no
// person's version exists.
func lockAt(ctx context.Context, root, rev, x, name string) (lockState, bool) {
	return lockFrom(ctx, root, "", rev, x, name)
}

// lockFrom is lockAt judged against base: inside base..rev only a person's signed commit sets a
// version (lockTrust).
func lockFrom(ctx context.Context, root, base, rev, x, name string) (lockState, bool) {
	t := newLockTrust(ctx, root, base, rev)
	raw, found := t.versionAt(ctx, root, rev, lockFilePath(name))
	if !found {
		return lockState{}, false
	}
	blob := blobID(ctx, root, raw)
	key := root + "\x00" + base + "\x00" + rev + "\x00" + name + "\x00" + blob
	lockMemo.Lock()
	l, hit := lockMemo.m[key]
	lockMemo.Unlock()
	if !hit {
		l = lockReadFrozen(ctx, root, t, rev, name, raw, blob)
		lockMemo.Lock()
		if len(lockMemo.m) > 512 {
			lockMemo.m = map[string]lockState{}
		}
		lockMemo.m[key] = l
		lockMemo.Unlock()
	}
	// The x-bound rules (§1, r2 L1): decided on files at rev and at x.
	if l.Invalid == "" {
		l.Invalid = lockFilesProblem(ctx, root, l, rev, x)
	}
	return l, true
}

// lockReadFrozen is the memoized half of lockAt: the file's validity and the frozen set.
func lockReadFrozen(ctx context.Context, root string, t lockTrust, rev, name string, raw []byte, blob string) lockState {
	l := lockState{Name: name, Blob: blob, Frozen: map[string]string{}}
	l.Commit = lockPersonCommit(ctx, root, t, rev, lockFilePath(name))
	f, err := parseLockFile(raw)
	l.File = f // an invalid lock still blocks by its area, when its patterns parse (§1.2)
	if err != nil {
		l.Invalid = err.Error()
		l.FrozenSHA = lockFrozenSHA(blob, nil)
		return l
	}
	frozen, ignored, notPart := lockFrozenSet(ctx, root, t, rev, name, f)
	l.Frozen, l.Ignored, l.NotPart = frozen, ignored, notPart
	l.FrozenSHA = lockFrozenSHA(blob, frozen)
	for _, c := range f.Cases {
		ob, ok := frozen[lockOutPath(name, c.Name)]
		if !ok {
			l.Invalid = "case " + c.Name + " has no recorded output " + lockOutPath(name, c.Name) + "; run `proofbound lock record " + name + "`"
			return l
		}
		data, _ := gitBytes(ctx, root, "cat-file", "blob", ob)
		if _, _, err := parseLockOut(data); err != nil {
			l.Invalid = lockOutPath(name, c.Name) + ": " + err.Error()
			return l
		}
	}
	return l
}

// lockPersonCommit is the person's commit that last set path at rev ("" when none).
func lockPersonCommit(ctx context.Context, root string, t lockTrust, rev, path string) string {
	sigs := historySignatures(ctx, root, rev)
	for _, c := range strings.Fields(gitOutput(ctx, root, "--literal-pathspecs", "log", "--format=%H", "--end-of-options", rev, "--", path)) {
		if t.person(ctx, root, sigs, c) {
			return c
		}
	}
	return ""
}

// lockFilesProblem is §1's file-decided validity at rev and x: a non-empty area after precedence, and
// no area file a trust path.
func lockFilesProblem(ctx context.Context, root string, l lockState, rev, x string) string {
	any := false
	for _, at := range []string{rev, x} {
		if at == "" {
			continue
		}
		for _, p := range lsFiles(ctx, root, at) {
			if !l.inArea(p) {
				continue
			}
			if trustPath(p, nil) {
				return "its area holds " + printableUnit(p) + ", a trust input"
			}
			if at == rev {
				any = true
			}
		}
	}
	if !any {
		return "no file at " + short(rev, 12) + " is left in its area once checks are taken out"
	}
	return ""
}

// lsFiles lists every path in rev's tree.
func lsFiles(ctx context.Context, root, rev string) []string {
	var out []string
	for _, p := range strings.Split(gitOutput(ctx, root, "ls-tree", "-r", "--name-only", "-z", rev), "\x00") {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// lockPathspecs are the literal directory prefixes of the lock's folder and checks patterns: the
// pathspecs one `git log` walks (r2 M7); areaMatch then filters exactly.
func lockPathspecs(name string, f lockFile) []string {
	specs := map[string]bool{lockDir + name + "/": true}
	for _, c := range f.Checks {
		var lit []string
		for _, seg := range strings.Split(c, "/") {
			if strings.ContainsAny(seg, "*?[") {
				break
			}
			lit = append(lit, seg)
		}
		if len(lit) == 0 {
			return []string{"."}
		}
		specs[strings.Join(lit, "/")] = true
	}
	return sortedKeys(specs)
}

// lockFrozenSet is §1.2's walk: every path under the lock's folder or matching checks in rev's
// history, at its person's version or the blob the person's lock adopts; ignored lists paths whose
// newest change came from a non-person commit; notPart the checks paths at rev no person wrote or
// adopted.
func lockFrozenSet(ctx context.Context, root string, t lockTrust, rev, name string, f lockFile) (frozen map[string]string, ignored, notPart []string) {
	frozen = map[string]string{}
	sigs := historySignatures(ctx, root, rev)
	adopted := map[string]string{}
	for _, a := range f.Adopt {
		adopted[a.Path] = a.Blob
	}
	lockCommit := lockPersonCommit(ctx, root, t, rev, lockFilePath(name))
	under := func(p string) bool {
		rest, ok := strings.CutPrefix(p, lockDir+name+"/")
		return ok && rest != "" || lockInChecks(f, p)
	}
	args := append([]string{"--literal-pathspecs", "log", "--format=%x00%H", "--raw", "--no-renames", "--no-abbrev", "--end-of-options", rev, "--"}, lockPathspecs(name, f)...)
	type touch struct{ commit, blob string }
	history := map[string][]touch{} // path -> touches, newest first
	commit := ""
	person := map[string]bool{}
	for _, line := range strings.Split(gitOutput(ctx, root, args...), "\n") {
		switch {
		case strings.HasPrefix(line, "\x00"):
			commit = strings.TrimSpace(line[1:])
			if _, seen := person[commit]; !seen {
				person[commit] = t.person(ctx, root, sigs, commit)
			}
		case strings.HasPrefix(line, ":"):
			meta, path, ok := strings.Cut(line, "\t")
			if !ok || !under(path) {
				continue
			}
			fields := strings.Fields(meta)
			if len(fields) < 5 {
				continue
			}
			blob := fields[3]
			if strings.Trim(blob, "0") == "" || strings.HasPrefix(fields[4], "D") {
				blob = "" // deleted
			}
			history[path] = append(history[path], touch{commit, blob})
		}
	}
	for path, touches := range history {
		if len(touches) > 0 && !person[touches[0].commit] {
			ignored = append(ignored, path+" at "+short(touches[0].commit, 12))
		}
		chosen, personCommit := "", ""
		for _, t := range touches {
			if person[t.commit] {
				chosen, personCommit = t.blob, t.commit
				break
			}
		}
		if blob, ok := adopted[path]; ok && (personCommit == "" || lockCommit != "" && lockCommit != personCommit && isAncestor(ctx, root, personCommit, lockCommit)) {
			chosen = blob
		}
		if chosen != "" {
			frozen[path] = chosen
		}
	}
	for _, p := range lsFiles(ctx, root, rev) {
		if lockInChecks(f, p) {
			if _, ok := frozen[p]; !ok {
				notPart = append(notPart, p)
			}
		}
	}
	sort.Strings(ignored)
	sort.Strings(notPart)
	return frozen, ignored, notPart
}

// lockFrozenSHA binds the lock file's blob and the sorted (path, blob) pairs, NUL after each (§1.2).
func lockFrozenSHA(lockBlob string, frozen map[string]string) string {
	h := sha256.New()
	h.Write([]byte(lockBlob + "\x00"))
	for _, p := range sortedKeys(frozen) {
		h.Write([]byte(p + "\x00" + frozen[p] + "\x00"))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// parseLockOut splits a recorded output: "exit N" on the first line, then the exact standard output.
func parseLockOut(data []byte) (int, []byte, error) {
	if len(data) > lockMaxOut {
		return 0, nil, errors.New("over 1 MiB")
	}
	first, rest, ok := bytes.Cut(data, []byte("\n"))
	if !ok {
		return 0, nil, errors.New("no `exit N` first line")
	}
	n, found := strings.CutPrefix(string(first), "exit ")
	code, err := strconv.Atoi(n)
	if !found || err != nil || code < 0 || code > 255 || strconv.Itoa(code) != n {
		return 0, nil, errors.New("no `exit N` first line")
	}
	return code, rest, nil
}

// lockOutBytes is the recorded form of one case's result.
func lockOutBytes(code int, stdout []byte) []byte {
	return append([]byte(fmt.Sprintf("exit %d\n", code)), stdout...)
}

// changedPaths are the paths x changes against its first parent (its root tree for a root commit).
func changedPaths(ctx context.Context, root, x string) []string {
	var out []string
	for _, p := range strings.Split(gitOutput(ctx, root, "diff-tree", "-r", "--no-commit-id", "--name-only", "--no-renames", "--root", "-z", x, "--"), "\x00") {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// applyingLocks are the locks at X^1 whose area holds a path x changes (§4 rule 3), sorted by name.
func applyingLocks(locks []lockState, changed []string) []lockState {
	var out []lockState
	for _, l := range locks {
		for _, p := range changed {
			if l.Invalid == "" && l.inArea(p) || l.Invalid != "" && lockInAreaLoose(l, p) {
				out = append(out, l)
				break
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// lockInAreaLoose is an invalid lock's area for blocking (§1.2): its patterns when they parse, else
// nothing can be said and the lock blocks nothing by area.
func lockInAreaLoose(l lockState, p string) bool {
	return len(l.File.Area) > 0 && lockInArea(l.File, p)
}

// lockTreeDigest is §3's tree: SHA-256 over the sorted (path, mode, blob) of every file at x in the
// area of an applying lock, NUL after each field.
func lockTreeDigest(ctx context.Context, root, x string, locks []lockState) string {
	h := sha256.New()
	for _, e := range lsTreeEntries(ctx, root, x) {
		in := false
		for _, l := range locks {
			in = in || l.inArea(e.path)
		}
		if in {
			h.Write([]byte(e.path + "\x00" + e.mode + "\x00" + e.blob + "\x00"))
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

type treeEntry struct{ mode, kind, blob, path string }

// lsTreeEntries is `git ls-tree -r` of rev, sorted by path (git's own order).
func lsTreeEntries(ctx context.Context, root, rev string) []treeEntry {
	var out []treeEntry
	for _, line := range strings.Split(gitOutput(ctx, root, "ls-tree", "-r", "-z", "--full-tree", rev), "\x00") {
		meta, path, ok := strings.Cut(line, "\t")
		f := strings.Fields(meta)
		if !ok || len(f) != 3 {
			continue
		}
		out = append(out, treeEntry{f[0], f[1], f[2], path})
	}
	return out
}

// lockSeedMessage is what the seed job signs (§4.1 step 1): the tag, the tree and each applying
// lock's name and frozen digest, NUL-separated, never a commit id.
func lockSeedMessage(tree string, locks []lockState) []byte {
	var b strings.Builder
	b.WriteString(lockSeedTag + "\x00" + tree + "\x00")
	for _, l := range locks {
		b.WriteString(l.Name + "\x00" + l.FrozenSHA + "\x00")
	}
	return []byte(b.String())
}

// lockSampleMessage is what the seal signs to select spot checks (r2 H3): inputs a code edit cannot
// re-roll: the agent keys, the sorted target obligations, the lock names, and how many LOCK records
// for these locks stand at X^1, so each acceptance draws afresh (code round M1). A range that deletes
// a LOCK record is never accepted, so the count cannot be wound back.
func lockSampleMessage(agents, targets, locks []string, accepted int) []byte {
	a := append([]string{}, agents...)
	t := append([]string{}, targets...)
	n := append([]string{}, locks...)
	sort.Strings(a)
	sort.Strings(t)
	sort.Strings(n)
	return []byte(lockSampleTag + "\n" + strings.Join(a, ",") + "\n" + strings.Join(t, "\n") + "\n" + strings.Join(n, ",") + "\n" + strconv.Itoa(accepted))
}

// isLockVerdict reports whether a verdict is a lock verdict by its id and its fl- reviewer (§4).
func isLockVerdict(verdictID, reviewer string) bool {
	return lockVerdictIDRE.MatchString(verdictID) && isVerifierKey(keyNameOf(reviewer))
}

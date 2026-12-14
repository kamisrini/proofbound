package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"
)

// Running a lock (spec §2, §3, CLI-INV-183). The code under test runs in a fresh copy of x's tree with
// .proofbound/ removed and the frozen set laid over it; nothing here calls a model.

type lockCounts struct {
	Tried     int `json:"tried"`
	Invalid   int `json:"invalid"`
	Caught    int `json:"caught"`
	NotCaught int `json:"not_caught,omitempty"`
}

// lockResult is one lock's result in an outcome and a LOCK record (§4.1).
type lockResult struct {
	Name         string     `json:"name"`
	LockCommit   string     `json:"lock_commit"`
	FrozenSHA256 string     `json:"frozen_sha256"`
	Result       string     `json:"result"`
	Reason       string     `json:"reason"`
	Controls     lockCounts `json:"controls"`
	Mutants      lockCounts `json:"mutants"`
	PowerPercent int        `json:"power_percent"`
	FloorPercent int        `json:"floor_percent"`
	// Kind and Detail say what decided the result, for callers that word it themselves (P16 §4); they
	// are never part of an outcome or a record.
	Kind   string `json:"-"`
	Detail string `json:"-"`
}

// lockRunSource is where a run's code and recorded outputs come from (p16 spec §4): P13 reads a commit
// and its frozen set, P16 a working-tree snapshot through its own object store.
type lockRunSource interface {
	entries() []treeEntry              // every file's path and mode, git's order
	export(dir string) error           // the files to run, .proofbound/ removed, into an empty dir
	recorded(c string) ([]byte, error) // case c's recorded output, exit line included
}

// lockProgress hears a run's events; P13 and P16 word them differently (p16 spec §4, r1 H3).
type lockProgress interface {
	estimate(l lockState, runs, builds, controls, mutants int)
	baselines(l lockState)
	result(l lockState, r lockResult)
}

// p13Source is P13's source: x's tree with the frozen set laid over (§2 there).
type p13Source struct {
	ctx     context.Context
	root, x string
	l       lockState
}

func (s p13Source) entries() []treeEntry    { return lsTreeEntries(s.ctx, s.root, s.x) }
func (s p13Source) export(dir string) error { return lockPrepare(s.ctx, s.root, s.x, s.l, dir) }
func (s p13Source) recorded(c string) ([]byte, error) {
	data, err := gitBytes(s.ctx, s.root, "cat-file", "blob", s.l.Frozen[lockOutPath(s.l.Name, c)])
	if err != nil {
		return nil, fmt.Errorf("lock %s: the recorded output of %s cannot be read", s.l.Name, c)
	}
	return data, nil
}

// tellProgress words a run as P13 always has.
type tellProgress struct{ tell func(string, ...any) }

func (p tellProgress) estimate(l lockState, runs, builds, controls, mutants int) {
	p.tell("lock %s: about %d test runs and up to %d builds (2 baseline runs, up to %d controls, up to %d mutants)", l.Name, runs, builds, controls, mutants)
}
func (p tellProgress) baselines(l lockState) {
	p.tell("lock %s: the tests pass on the code as committed, twice", l.Name)
}
func (p tellProgress) result(l lockState, r lockResult) {
	if r.Result == lockFail {
		p.tell("lock %s: FAIL: %s", l.Name, r.Reason)
		return
	}
	valid := r.Mutants.Caught + r.Mutants.NotCaught
	p.tell("lock %s: %s: power %d/%d = %d%% (floor %d%%), %d of %d controls placed and none caught%s", l.Name, r.Result, r.Mutants.Caught, valid, r.PowerPercent, r.FloorPercent, r.Controls.Tried-r.Controls.Invalid, r.Controls.Tried, suffixReason(r.Reason))
}

// lockOutcome is what the unprivileged run job uploads (§4.1 step 2), bound to x, the seed and tree.
type lockOutcome struct {
	Schema string       `json:"schema"`
	Commit string       `json:"commit"`
	Tree   string       `json:"tree"`
	Seed   string       `json:"seed"`
	Locks  []lockResult `json:"locks"`
}

// lockExecResult is one command's run.
type lockExecResult struct {
	status string // testsPass, testsFail or testsTimeout; "overflow" when stdout passed 1 MiB
	code   int
	stdout []byte
}

// lockEnv is testsEnv with §1.1's fixed variables: TZ, LC_ALL and LANG; HOME and caches stay (r2 M5).
func lockEnv(dir string) []string {
	var env []string
	for _, kv := range testsEnv(dir) {
		if !strings.HasPrefix(kv, "TZ=") && !strings.HasPrefix(kv, "LC_ALL=") && !strings.HasPrefix(kv, "LANG=") {
			env = append(env, kv)
		}
	}
	return append(env, "TZ=UTC", "LC_ALL=C", "LANG=C")
}

type lockOutBuffer struct {
	bytes.Buffer
	over bool
}

func (b *lockOutBuffer) Write(p []byte) (int, error) {
	if b.Len()+len(p) > lockMaxOut {
		b.over = true
		room := lockMaxOut - b.Len()
		if room > 0 {
			b.Buffer.Write(p[:room])
		}
		return len(p), nil
	}
	return b.Buffer.Write(p)
}

// lockExec runs one line in dir with lockEnv, a timeout and a group kill. It is a variable so tests
// can count runs.
var lockExec = func(ctx context.Context, dir, line string, timeout time.Duration) lockExecResult {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", "-c", line)
	cmd.Dir = dir
	cmd.Env = lockEnv(dir)
	var out lockOutBuffer
	cmd.Stdout, cmd.Stderr = &out, io.Discard
	cmd.WaitDelay = 2 * time.Second
	killGroupOnCancel(cmd)
	err := cmd.Run()
	r := lockExecResult{stdout: out.Bytes()}
	var exit *exec.ExitError
	switch {
	case ctx.Err() == context.DeadlineExceeded:
		r.status = testsTimeout
	case out.over:
		r.status = "overflow"
	case err == nil:
		r.status, r.code = testsPass, 0
	case errors.As(err, &exit):
		r.status, r.code = testsFail, exit.ExitCode()
	default:
		r.status, r.code = testsFail, -1
	}
	return r
}

// lockRunner holds one lock's run over x: the pristine tree (x with the overlay) and the expected
// outputs read from git.
type lockRunner struct {
	ctx      context.Context
	l        lockState
	pristine string
	work     string
	timeout  time.Duration
	expected map[string][]byte // case name -> recorded output (exit line included)
}

// lockSafeWrite writes data at rel under base, replacing any symlinked path component rather than
// writing through it (r1 H9).
func lockSafeWrite(base, rel string, data []byte, perm os.FileMode) error {
	parts := strings.Split(filepath.ToSlash(rel), "/")
	for _, part := range parts {
		if part == "" || part == "." || part == ".." {
			return fmt.Errorf("lock: %s is not a path inside the copy", printableUnit(rel))
		}
	}
	cur := base
	for _, part := range parts[:len(parts)-1] {
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		switch {
		case err == nil && info.Mode()&os.ModeSymlink != 0:
			if err := os.Remove(cur); err != nil {
				return err
			}
			if err := os.Mkdir(cur, 0o755); err != nil {
				return err
			}
		case err == nil && !info.IsDir():
			if err := os.Remove(cur); err != nil {
				return err
			}
			if err := os.Mkdir(cur, 0o755); err != nil {
				return err
			}
		case errors.Is(err, os.ErrNotExist):
			if err := os.Mkdir(cur, 0o755); err != nil {
				return err
			}
		case err != nil:
			return err
		}
	}
	target := filepath.Join(base, filepath.FromSlash(rel))
	if info, err := os.Lstat(target); err == nil && (info.Mode()&os.ModeSymlink != 0 || info.IsDir()) {
		if err := os.RemoveAll(target); err != nil {
			return err
		}
	}
	return os.WriteFile(target, data, perm)
}

// lockSymlinkProblem is §2 step 2: a symlink at a locked path, or at a parent of one, fails the run.
func lockSymlinkProblem(entries []treeEntry, f lockFile) string {
	for _, e := range entries {
		if e.mode != "120000" {
			continue
		}
		// The symlink itself matched, or anything below it would be.
		if lockInArea(f, e.path) || lockInChecks(f, e.path) || lockInArea(f, e.path+"/x") || lockInChecks(f, e.path+"/x") {
			return "symlink in a locked path: " + printableUnit(e.path)
		}
	}
	return ""
}

// lockPrepare exports x, removes .proofbound/ and lays the frozen set outside .proofbound/ over it
// (§2 step 1, r2 H4): the .out files never enter the run tree.
func lockPrepare(ctx context.Context, root, x string, l lockState, dir string) error {
	archive, err := gitBytes(ctx, root, "archive", "--format=tar", x)
	if err != nil {
		return fmt.Errorf("lock: cannot export %s", short(x, 12))
	}
	if err := extractTar(archive, dir); err != nil {
		return fmt.Errorf("lock: cannot export %s: %v", short(x, 12), err)
	}
	if err := os.RemoveAll(filepath.Join(dir, ".proofbound")); err != nil {
		return err
	}
	for _, p := range lsFiles(ctx, root, x) {
		if _, frozen := l.Frozen[p]; lockInChecks(l.File, p) && !frozen {
			if err := os.RemoveAll(filepath.Join(dir, filepath.FromSlash(p))); err != nil {
				return err
			}
		}
	}
	for _, p := range sortedKeys(l.Frozen) {
		if strings.HasPrefix(p, ".proofbound/") {
			continue
		}
		data, err := gitBytes(ctx, root, "cat-file", "blob", l.Frozen[p])
		if err != nil {
			return fmt.Errorf("lock: frozen input %s is not in this repository", printableUnit(p))
		}
		if err := lockSafeWrite(dir, p, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func (r *lockRunner) fresh() error {
	if err := os.RemoveAll(r.work); err != nil {
		return err
	}
	return copyTree(r.pristine, r.work)
}

func (r *lockRunner) build() bool {
	return lockExec(r.ctx, r.work, r.l.File.Build, r.timeout).status == testsPass
}

// tests runs `run` and every case in the work tree, stopping at the first failure, and says what
// differed first.
func (r *lockRunner) tests() (bool, string) {
	if r.l.File.Run != "" {
		switch got := lockExec(r.ctx, r.work, r.l.File.Run, r.timeout); got.status {
		case testsPass:
		case testsTimeout:
			return false, "run timed out"
		default:
			return false, fmt.Sprintf("run failed (exit %d)", got.code)
		}
	}
	for _, c := range r.l.File.Cases {
		got := lockExec(r.ctx, r.work, c.Run, r.timeout)
		switch got.status {
		case testsTimeout:
			return false, "case " + c.Name + " timed out"
		case "overflow":
			return false, "case " + c.Name + ": standard output over 1 MiB"
		}
		code, want, _ := parseLockOut(r.expected[c.Name])
		if got.code != code {
			return false, fmt.Sprintf("case %s: exit %d, recorded exit %d", c.Name, got.code, code)
		}
		if !bytes.Equal(got.stdout, want) {
			return false, "case " + c.Name + ": " + firstDifference(got.stdout, want)
		}
	}
	return true, ""
}

// firstDifference names the first line where got and want differ (1-based).
func firstDifference(got, want []byte) string {
	g, w := bytes.Split(got, []byte("\n")), bytes.Split(want, []byte("\n"))
	for i := 0; i < len(g) || i < len(w); i++ {
		var gl, wl []byte
		if i < len(g) {
			gl = g[i]
		}
		if i < len(w) {
			wl = w[i]
		}
		if !bytes.Equal(gl, wl) || i >= len(g) || i >= len(w) {
			return fmt.Sprintf("line %d differs: got %q, recorded %q", i+1, printableUnit(string(gl)), printableUnit(string(wl)))
		}
	}
	return "output differs"
}

// lockFileOK is a candidate file for mutants or controls: regular, in the area, not binary.
func lockFileOK(dir, p string) ([]byte, bool) {
	info, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(p)))
	if err != nil || !info.Mode().IsRegular() {
		return nil, false
	}
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(p)))
	if err != nil {
		return nil, false
	}
	head := data
	if len(head) > 8192 {
		head = head[:8192]
	}
	return data, !bytes.Contains(head, []byte{0})
}

// lockAreaFiles are x's regular files in the lock's area with no symlinked parent (§3.1).
func lockAreaFiles(entries []treeEntry, l lockState) []string {
	var out []string
	for _, e := range entries {
		if (e.mode == "100644" || e.mode == "100755") && l.inArea(e.path) {
			out = append(out, e.path)
		}
	}
	return out
}

type lockCandidate struct {
	path  string
	line  int // 1-based
	order [32]byte
}

func lockOrderKey(seed []byte, path string, line int) [32]byte {
	var n [8]byte
	binary.BigEndian.PutUint64(n[:], uint64(line))
	h := sha256.New()
	h.Write(seed)
	h.Write([]byte(path + "\x00"))
	h.Write(n[:])
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}

func hasAlnum(line []byte) bool {
	for _, r := range string(line) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

// lockCandidates are the mutant candidates in seed order (§3.1): lines with a letter or digit in
// regular, non-binary area files.
func lockCandidates(pristine string, files []string, seed []byte) []lockCandidate {
	var out []lockCandidate
	for _, p := range files {
		data, ok := lockFileOK(pristine, p)
		if !ok {
			continue
		}
		for i, line := range bytes.SplitAfter(data, []byte("\n")) {
			if hasAlnum(line) {
				out = append(out, lockCandidate{path: p, line: i + 1, order: lockOrderKey(seed, p, i+1)})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return bytes.Compare(out[i].order[:], out[j].order[:]) < 0 })
	return out
}

// deleteLine removes line n (1-based) of data, with its newline.
func deleteLine(data []byte, n int) []byte {
	lines := bytes.SplitAfter(data, []byte("\n"))
	if n < 1 || n > len(lines) {
		return data
	}
	return bytes.Join(append(append([][]byte{}, lines[:n-1]...), lines[n:]...), nil)
}

// lockControlFiles are the area files that may carry a control (§3.2), in seed order.
func lockControlFiles(pristine string, files []string, f lockFile, seed []byte) []string {
	allowed := map[string]bool{}
	for _, e := range append(append([]string{}, lockControlExtensions...), f.ControlExtensions...) {
		allowed[e] = true
	}
	type keyed struct {
		path  string
		order [32]byte
	}
	var out []keyed
	for _, p := range files {
		// YAML is never drawn, even when control_extensions names it (§3.2).
		if ext := strings.ToLower(filepath.Ext(p)); !allowed[ext] || ext == ".yaml" || ext == ".yml" {
			continue
		}
		if _, ok := lockFileOK(pristine, p); ok {
			out = append(out, keyed{p, lockOrderKey(append(append([]byte{}, seed...), "control"...), p, 0)})
		}
	}
	sort.Slice(out, func(i, j int) bool { return bytes.Compare(out[i].order[:], out[j].order[:]) < 0 })
	paths := make([]string, len(out))
	for i, k := range out {
		paths[i] = k.path
	}
	return paths
}

// runLock is `lock run` for one lock over x (§2, §3): HELD, FAIL or WEAK with its counts and reason.
func runLock(ctx context.Context, root, x string, l lockState, seed []byte, tell func(string, ...any)) (lockResult, error) {
	return runLockFrom(ctx, p13Source{ctx, root, x, l}, l, seed, tellProgress{tell})
}

// runLockFrom is the run itself (§2, §3), over any source; with P13's source and progress it is
// runLock exactly.
func runLockFrom(ctx context.Context, src lockRunSource, l lockState, seed []byte, progress lockProgress) (lockResult, error) {
	res := lockResult{Name: l.Name, LockCommit: l.Commit, FrozenSHA256: l.FrozenSHA, FloorPercent: l.File.FloorPercent}
	fail := func(kind, why, detail string) (lockResult, error) {
		res.Result, res.Reason, res.Kind, res.Detail = lockFail, why, kind, detail
		progress.result(l, res)
		return res, nil
	}
	if l.Invalid != "" {
		return fail("invalid", "the lock is invalid: "+l.Invalid, l.Invalid)
	}
	entries := src.entries()
	if why := lockSymlinkProblem(entries, l.File); why != "" {
		return fail("symlink", why, why)
	}
	dir, err := os.MkdirTemp("", "proofbound-lock-")
	if err != nil {
		return res, err
	}
	defer os.RemoveAll(dir)
	r := &lockRunner{ctx: ctx, l: l, pristine: filepath.Join(dir, "files"), work: filepath.Join(dir, "run"), timeout: time.Duration(l.File.TimeoutSeconds) * time.Second, expected: map[string][]byte{}}
	if err := os.Mkdir(r.pristine, 0o755); err != nil {
		return res, err
	}
	if err := src.export(r.pristine); err != nil {
		return res, err
	}
	for _, c := range l.File.Cases {
		data, err := src.recorded(c.Name)
		if err != nil {
			return res, err
		}
		r.expected[c.Name] = data
	}
	files := lockAreaFiles(entries, l)
	candidates := lockCandidates(r.pristine, files, seed)
	controls := lockControlFiles(r.pristine, files, l.File, seed)
	tries := min(len(candidates), 3*l.File.Mutants)
	progress.estimate(l, 2+min(len(controls), lockMaxControls)+min(len(candidates), l.File.Mutants), 1+min(len(controls), lockMaxControls)+tries, lockMaxControls, tries)
	// Baseline, then the second unchanged run (§2 steps 3 and 4).
	if err := r.fresh(); err != nil {
		return res, err
	}
	if !r.build() {
		return fail("build", "build fails on the code as committed", "")
	}
	if ok, why := r.tests(); !ok {
		return fail("tests", why, why)
	}
	if err := r.fresh(); err != nil {
		return res, err
	}
	if ok, why := r.tests(); !ok {
		return fail("unreliable", "unreliable: the tests passed, then failed run again unchanged ("+why+")", why)
	}
	progress.baselines(l)
	// Controls (§3.2): every valid one must survive.
	for _, p := range controls {
		if res.Controls.Tried-res.Controls.Invalid >= lockMaxControls {
			break
		}
		if err := r.fresh(); err != nil {
			return res, err
		}
		data, _ := lockFileOK(r.work, p)
		if err := lockSafeWrite(r.work, p, append(data, '\n'), 0o644); err != nil {
			return res, err
		}
		res.Controls.Tried++
		if !r.build() {
			res.Controls.Invalid++
			continue
		}
		if ok, why := r.tests(); !ok {
			res.Controls.Caught++
			return fail("control", "the tests notice changes that cannot change behavior (a newline appended to "+printableUnit(p)+": "+why+"); the lock cannot judge this code", p)
		}
	}
	// Mutants (§3.1).
	// At most 5 valid mutants per file so one large file cannot fill the sample, but never fewer than the
	// sample spread over the area's files: a lock over one file must be able to reach its mutants. An
	// invalid mutant does not count against its file, so it is always redrawn (built note).
	perFileCap := lockPerFileMutants
	if len(files) > 0 {
		perFileCap = max(perFileCap, (l.File.Mutants+len(files)-1)/len(files))
	}
	perFile := map[string]int{}
	for _, c := range candidates {
		if res.Mutants.Tried-res.Mutants.Invalid >= l.File.Mutants || res.Mutants.Tried >= 3*l.File.Mutants {
			break
		}
		if perFile[c.path] >= perFileCap {
			continue
		}
		if err := r.fresh(); err != nil {
			return res, err
		}
		data, _ := lockFileOK(r.work, c.path)
		if err := lockSafeWrite(r.work, c.path, deleteLine(data, c.line), 0o644); err != nil {
			return res, err
		}
		res.Mutants.Tried++
		if !r.build() {
			res.Mutants.Invalid++
			continue
		}
		perFile[c.path]++
		if ok, _ := r.tests(); ok {
			res.Mutants.NotCaught++
		} else {
			res.Mutants.Caught++
		}
	}
	valid := res.Mutants.Caught + res.Mutants.NotCaught
	if valid > 0 {
		res.PowerPercent = res.Mutants.Caught * 100 / valid
	}
	switch {
	case res.Controls.Tried == res.Controls.Invalid:
		res.Result, res.Reason, res.Kind = lockWeak, "no control could be placed (no area file on the control list, or every control broke the build)", "weak-no-control"
	case valid < lockMinValid:
		res.Result, res.Reason, res.Kind = lockWeak, fmt.Sprintf("too few valid mutants: %d (at least %d)", valid, lockMinValid), "weak-few"
	case res.PowerPercent < l.File.FloorPercent:
		res.Result, res.Reason, res.Kind = lockWeak, fmt.Sprintf("power %d/%d = %d%% is below the floor %d%%", res.Mutants.Caught, valid, res.PowerPercent, l.File.FloorPercent), "weak-power"
	default:
		res.Result, res.Kind = lockHeld, "held"
	}
	progress.result(l, res)
	return res, nil
}

// lockResultProblem is "" unless a HELD result contradicts its own counts (code round H4, defence in
// depth): a run that held placed a control and none was caught, tried at most 3 × mutants, has at
// least 10 valid mutants and its power, computed again, at or above the lock's floor.
func lockResultProblem(r lockResult, f lockFile) string {
	if r.Result != lockHeld {
		return ""
	}
	valid := r.Mutants.Caught + r.Mutants.NotCaught
	switch {
	case r.Controls.Caught != 0 || r.Controls.Tried-r.Controls.Invalid < 1 || r.Controls.Tried-r.Controls.Invalid > lockMaxControls || r.Controls.Invalid < 0:
		return "is HELD with controls that do not hold"
	case r.Mutants.Invalid < 0 || r.Mutants.Tried != valid+r.Mutants.Invalid || r.Mutants.Tried > 3*f.Mutants || valid > f.Mutants || valid < lockMinValid:
		return "is HELD with mutant counts that do not add up"
	case r.PowerPercent != r.Mutants.Caught*100/valid || r.PowerPercent < f.FloorPercent || r.FloorPercent != f.FloorPercent:
		return "is HELD with a power that is not its counts' or is below its floor"
	}
	return ""
}

func suffixReason(why string) string {
	if why == "" {
		return ""
	}
	return "; " + why
}

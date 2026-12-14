package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Solo locks (docs/plans/p16-solo-lock-spec.md, CLI-INV-198..203): one person pins an area's behavior
// as recorded outputs, with no spec, key or reviewer, and later learns whether a change kept it. A
// solo lock runs on P13's runner (runLockFrom) over the P14 working-tree snapshot. It is never
// evidence: nothing here writes to the record, and nothing prints P13's words.

const (
	soloLockDir     = ".proofbound/solo-locks/"
	soloLockSchema  = "proofbound.solo-lock.v1"
	soloCheckSchema = "proofbound.solo-lock-check.v1"
	soloSeedTag     = "proofbound.solo-lock.seed.v1"

	soloHeld       = "held (unverified)"
	soloChanged    = "changed"
	soloEdited     = "tests edited"
	soloWeak       = "too weak to tell"
	soloRemoved    = "removed"
	soloCouldNot   = "could not run"
	soloLimitLine1 = "A solo lock is unverified: it checks your own recorded outputs on this machine, and nobody else has run it."
	soloLimitLine2 = "It counts toward a warranty only after a verifier who did not make it seals it (proofbound lock promote <name>)."

	soloRecordAdd   = "add"
	soloRecordTrust = "trust"
)

func soloLockPath(name string) string   { return soloLockDir + name + ".json" }
func soloOutDir(name string) string     { return soloLockDir + name + "/" }
func soloOutPath(name, c string) string { return soloOutDir(name) + c + ".out" }

// soloStrength is the run at `lock add` (§1).
type soloStrength struct {
	Result         string `json:"result"`
	Reason         string `json:"reason"`
	PowerPercent   int    `json:"power_percent"`
	Caught         int    `json:"caught"`
	Valid          int    `json:"valid"`
	ControlsPlaced int    `json:"controls_placed"`
}

// soloRecorded is what `lock add` saw (§1).
type soloRecorded struct {
	At            string            `json:"at"`
	Commit        string            `json:"commit"`
	ChecksSHA256  map[string]string `json:"checks_sha256"`
	OutputsSHA256 map[string]string `json:"outputs_sha256"`
	Strength      soloStrength      `json:"strength"`
}

// soloLockFile is `.proofbound/solo-locks/<name>.json` (§1): P13's own fields with their meaning and
// bounds, no team fields, and what `lock add` recorded.
type soloLockFile struct {
	Schema            string        `json:"schema"`
	Area              []string      `json:"area"`
	Checks            []string      `json:"checks,omitempty"`
	Build             string        `json:"build"`
	Run               string        `json:"run,omitempty"`
	Cases             []lockCase    `json:"cases,omitempty"`
	Mutants           int           `json:"mutants,omitempty"`
	FloorPercent      int           `json:"floor_percent,omitempty"`
	ControlExtensions []string      `json:"control_extensions,omitempty"`
	TimeoutSeconds    int           `json:"timeout_seconds,omitempty"`
	Recorded          *soloRecorded `json:"recorded"`
}

// core is the lock as P13's runner reads it, defaults filled in.
func (f soloLockFile) core() lockFile {
	l := lockFile{Schema: lockSchema, Area: f.Area, Checks: f.Checks, Build: f.Build, Run: f.Run, Cases: f.Cases,
		Mutants: f.Mutants, FloorPercent: f.FloorPercent, ControlExtensions: f.ControlExtensions, TimeoutSeconds: f.TimeoutSeconds}
	lockDefaults(&l)
	return l
}

// checkSoloFields is §1's rule for the lock's own fields: P13's checkLockCore, and run needs checks.
func checkSoloFields(f soloLockFile) error {
	if err := checkLockCore(f.core()); err != nil {
		return err
	}
	if f.Run != "" && len(f.Checks) == 0 {
		return errors.New("run needs checks: name the test files with --checks, so they are frozen")
	}
	return nil
}

// parseSoloLock is §1's shape: unknown fields (P13's team fields included) refused, P13's bounds.
func parseSoloLock(raw []byte) (soloLockFile, error) {
	var f soloLockFile
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return f, fmt.Errorf("not a solo lock file: %v", err)
	}
	if dec.More() {
		return f, errors.New("not a solo lock file: more than one JSON value")
	}
	switch {
	case f.Schema != soloLockSchema:
		return f, fmt.Errorf("schema must be %q", soloLockSchema)
	case f.Recorded == nil:
		return f, errors.New("recorded is missing: a solo lock is made by proofbound lock add")
	}
	if err := checkSoloFields(f); err != nil {
		return f, err
	}
	r := f.Recorded
	if _, err := time.Parse(time.RFC3339, r.At); err != nil {
		return f, errors.New("recorded.at is not an RFC 3339 time")
	}
	if r.Commit != "" && !shaRE.MatchString(r.Commit) {
		return f, errors.New("recorded.commit is not a commit id")
	}
	for p, d := range r.ChecksSHA256 {
		if !sha256HexRE.MatchString(d) || checkAreaPattern(p) != nil {
			return f, fmt.Errorf("recorded.checks_sha256 entry %q is not a path and a SHA-256", p)
		}
	}
	seen := map[string]bool{}
	for _, c := range f.Cases {
		seen[c.Name] = true
		if !sha256HexRE.MatchString(r.OutputsSHA256[c.Name]) {
			return f, fmt.Errorf("recorded.outputs_sha256 has no SHA-256 for case %s", c.Name)
		}
	}
	for c := range r.OutputsSHA256 {
		if !seen[c] {
			return f, fmt.Errorf("recorded.outputs_sha256 names %s, which is not a case", c)
		}
	}
	return f, nil
}

// --- this clone's record of lock add (§1) ---

func soloRecordDir(ctx context.Context, root, name string) (string, error) {
	common := strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--path-format=absolute", "--git-common-dir"))
	if common == "" {
		return "", errors.New("lock: cannot find the repository's git directory")
	}
	return filepath.Join(filepath.Clean(common), "proofbound", "solo-locks", name), nil
}

// soloRecordKind says whether this clone's lock add wrote raw, or lock trust accepted it ("" if not).
func soloRecordKind(ctx context.Context, root, name string, raw []byte) string {
	dir, err := soloRecordDir(ctx, root, name)
	if err != nil {
		return ""
	}
	sum := sha256Hex(raw)
	for _, kind := range []string{soloRecordAdd, soloRecordTrust} {
		if data, err := os.ReadFile(filepath.Join(dir, sum+"."+kind+".json")); err == nil && bytes.Equal(data, raw) {
			return kind
		}
	}
	return ""
}

func soloRecordWrite(ctx context.Context, root, name string, raw []byte, kind string) error {
	dir, err := soloRecordDir(ctx, root, name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(dir, sha256Hex(raw)+"."+kind+".json"), raw, 0o644)
}

// soloRecordNewest is the newest entry of this clone's record for name, and its time.
func soloRecordNewest(ctx context.Context, root, name string) ([]byte, time.Time, bool) {
	dir, err := soloRecordDir(ctx, root, name)
	if err != nil {
		return nil, time.Time{}, false
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, time.Time{}, false
	}
	var best string
	var at time.Time
	for _, e := range ents {
		info, err := e.Info()
		if err != nil || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		if best == "" || info.ModTime().After(at) {
			best, at = e.Name(), info.ModTime()
		}
	}
	if best == "" {
		return nil, time.Time{}, false
	}
	data, err := os.ReadFile(filepath.Join(dir, best))
	return data, at, err == nil
}

// writeFileAtomic writes through a temporary name beside the file and renames it (§2 step 5).
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".proofbound-tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Chmod(name, perm); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

// --- the snapshot as a lock's source (§4) ---

func parseLsTree(raw string) []treeEntry {
	var out []treeEntry
	for _, line := range strings.Split(raw, "\x00") {
		meta, path, ok := strings.Cut(line, "\t")
		f := strings.Fields(meta)
		if !ok || len(f) != 3 {
			continue
		}
		out = append(out, treeEntry{f[0], f[1], f[2], path})
	}
	return out
}

// soloView is one snapshot read for solo locks: its entries, by path.
type soloView struct {
	ctx    context.Context
	snap   *snapshot
	list   []treeEntry
	byPath map[string]treeEntry
}

func newSoloView(ctx context.Context, snap *snapshot) (*soloView, error) {
	raw, err := snap.git(ctx, "ls-tree", "-r", "-z", "--full-tree", snap.tree)
	if err != nil {
		return nil, err
	}
	v := &soloView{ctx: ctx, snap: snap, list: parseLsTree(string(raw)), byPath: map[string]treeEntry{}}
	for _, e := range v.list {
		v.byPath[e.path] = e
	}
	return v, nil
}

func (v *soloView) blob(path string) ([]byte, bool, error) {
	e, ok := v.byPath[path]
	if !ok {
		return nil, false, nil
	}
	data, err := v.snap.git(v.ctx, "cat-file", "blob", e.blob)
	return data, true, err
}

// lockNames are the solo lock names whose lock file is in the snapshot (and the invalid ones).
func (v *soloView) lockNames() []string {
	var out []string
	for _, e := range v.list {
		rest, ok := strings.CutPrefix(e.path, soloLockDir)
		if ok && !strings.Contains(rest, "/") && strings.HasSuffix(rest, ".json") {
			out = append(out, strings.TrimSuffix(rest, ".json"))
		}
	}
	return out
}

// checksDigests are the snapshot's files matching the lock's checks, by the SHA-256 of their blob.
func (v *soloView) checksDigests(f lockFile) (map[string]string, error) {
	out := map[string]string{}
	for _, e := range v.list {
		if e.kind != "blob" || !lockInChecks(f, e.path) || strings.HasPrefix(e.path, ".proofbound/") {
			continue
		}
		data, _, err := v.blob(e.path)
		if err != nil {
			return nil, err
		}
		out[e.path] = sha256Hex(data)
	}
	return out, nil
}

// areaDigest is lockTreeDigest's formula over the snapshot's entries for one lock (§4, r1 L1).
func (v *soloView) areaDigest(f lockFile) string {
	h := sha256.New()
	for _, e := range v.list {
		if lockInArea(f, e.path) {
			h.Write([]byte(e.path + "\x00" + e.mode + "\x00" + e.blob + "\x00"))
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (v *soloView) seed(f lockFile) []byte {
	s := sha256.Sum256([]byte(soloSeedTag + "\x00" + v.areaDigest(f)))
	return s[:]
}

// soloSource is the snapshot as P13's runner reads a source (§4).
type soloSource struct {
	v    *soloView
	outs map[string][]byte
}

func (s soloSource) entries() []treeEntry { return s.v.list }
func (s soloSource) export(dir string) error {
	if _, err := s.v.snap.git(s.v.ctx, "checkout-index", "-a", "-f", "--prefix="+dir+string(filepath.Separator)); err != nil {
		return fmt.Errorf("lock: cannot export the working tree: %v", err)
	}
	return os.RemoveAll(filepath.Join(dir, ".proofbound"))
}
func (s soloSource) recorded(c string) ([]byte, error) {
	data, ok := s.outs[c]
	if !ok {
		return nil, fmt.Errorf("lock: case %s has no recorded output", c)
	}
	return data, nil
}

// soloProgress words a run's events for P16 (§4): never P13's words.
type soloProgress struct {
	ctx context.Context
	w   io.Writer
}

var soloProgressOut io.Writer = os.Stderr

func (p soloProgress) estimate(l lockState, runs, builds, _, _ int) {
	fmt.Fprintf(p.w, "lock %s: about %d test runs and up to %d builds\n", l.Name, runs, builds)
}
func (p soloProgress) baselines(l lockState) {
	fmt.Fprintf(p.w, "lock %s: the tests pass on the code as it stands, twice\n", l.Name)
}
func (p soloProgress) result(l lockState, r lockResult) {
	if p.ctx.Err() != nil {
		return // an interrupted run is never a result (§2, code round M1)
	}
	word, why := soloWordOf(r)
	fmt.Fprintf(p.w, "lock %s: %s%s\n", l.Name, word, suffixReason(why))
}

// soloWordOf is §4's mapping from P13's result to P16's words.
func soloWordOf(r lockResult) (string, string) {
	valid := r.Mutants.Caught + r.Mutants.NotCaught
	switch {
	case r.Result == lockHeld:
		return soloHeld, fmt.Sprintf("every recorded output matched; power %d/%d = %d%% (floor %d%%), %d %s placed, none noticed",
			r.Mutants.Caught, valid, r.PowerPercent, r.FloorPercent, r.Controls.Tried-r.Controls.Invalid, plural(r.Controls.Tried-r.Controls.Invalid, "control", "controls"))
	case r.Result == lockWeak:
		return soloWeak, r.Reason
	}
	switch r.Kind {
	case "build":
		return soloChanged, "the build fails"
	case "unreliable":
		return soloChanged, "the tests passed once, then failed run again unchanged (" + r.Detail + ")"
	case "control":
		return soloChanged, "the code notices a trailing newline in " + printableUnit(r.Detail)
	case "invalid":
		return soloEdited, r.Detail
	}
	return soloChanged, r.Detail
}

// --- arguments ---

type soloArgs struct {
	verb, name               string
	names                    []string
	area, checks, controlExt []string
	build, run               string
	cases                    []lockCase
	mutants, floor, timeout  int
	again, asJSON            bool
}

// parseSoloLockArgs reads §2's verbs. matched is false for any other `lock` verb (P13's).
func parseSoloLockArgs(args []string) (a soloArgs, matched, ok bool) {
	if len(args) < 2 || args[0] != "lock" {
		return a, false, false
	}
	switch args[1] {
	case "add", "trust", "check", "list", "remove", "promote":
	default:
		return a, false, false
	}
	a.verb = args[1]
	rest := args[2:]
	if a.verb != "check" && a.verb != "list" {
		if len(rest) == 0 || !lockNameRE.MatchString(rest[0]) {
			return a, true, false
		}
		a.name, rest = rest[0], rest[1:]
	}
	value := func(i int) (string, bool) {
		if i+1 >= len(rest) || strings.HasPrefix(rest[i+1], "-") || strings.TrimSpace(rest[i+1]) == "" {
			return "", false
		}
		return rest[i+1], true
	}
	number := func(i int) (int, bool) {
		v, ok := value(i)
		if !ok {
			return 0, false
		}
		n, err := strconv.Atoi(v)
		return n, err == nil && n > 0
	}
	for i := 0; i < len(rest); i++ {
		flag := rest[i]
		switch {
		case a.verb == "check" && !strings.HasPrefix(flag, "-"):
			if !lockNameRE.MatchString(flag) {
				return a, true, false
			}
			a.names = append(a.names, flag)
			continue
		case flag == "--json" && (a.verb == "check" || a.verb == "list"):
			a.asJSON = true
			continue
		case flag == "--again" && a.verb == "add":
			a.again = true
			continue
		case a.verb != "add":
			return a, true, false
		}
		var v string
		var n int
		var good bool
		switch flag {
		case "--area", "--checks", "--build", "--run", "--case", "--control-ext":
			v, good = value(i)
		case "--mutants", "--floor", "--timeout":
			n, good = number(i)
		}
		if !good {
			return a, true, false
		}
		i++
		switch flag {
		case "--area":
			a.area = append(a.area, v)
		case "--checks":
			a.checks = append(a.checks, v)
		case "--control-ext":
			a.controlExt = append(a.controlExt, v)
		case "--build":
			if a.build != "" {
				return a, true, false
			}
			a.build = v
		case "--run":
			if a.run != "" {
				return a, true, false
			}
			a.run = v
		case "--case":
			name, cmd, found := strings.Cut(v, "=")
			if !found {
				return a, true, false
			}
			a.cases = append(a.cases, lockCase{Name: name, Run: cmd})
		case "--mutants":
			a.mutants = n
		case "--floor":
			a.floor = n
		case "--timeout":
			a.timeout = n
		}
	}
	if a.again && (len(a.area)+len(a.checks)+len(a.controlExt)+len(a.cases) > 0 || a.build != "" || a.run != "" || a.mutants+a.floor+a.timeout > 0) {
		return a, true, false // --again takes the lock's own fields
	}
	if a.verb == "add" && !a.again && (len(a.area) == 0 || a.build == "") {
		return a, true, false
	}
	return a, true, true
}

// --- commands ---

func runSoloLock(ctx context.Context, root string, a soloArgs, output io.Writer) error {
	switch a.verb {
	case "add":
		return soloAdd(ctx, root, a, output)
	case "check":
		return soloCheckCmd(ctx, root, a, output)
	case "trust":
		return soloTrust(ctx, root, a.name, output)
	case "list":
		return soloList(ctx, root, a.asJSON, output)
	case "remove":
		return soloRemove(root, a.name, output)
	case "promote":
		return soloPromote(ctx, root, a.name, output)
	}
	return fmt.Errorf("lock: unknown verb %s", a.verb)
}

func soloInterrupted(err error) error {
	return exitWith(130, "lock: %v; the temporary copies were removed and nothing was written", errInterrupted)
}

// soloHeadBlob is path's content at HEAD; false when there is no HEAD or no such file.
func soloHeadBlob(ctx context.Context, root, path string) ([]byte, bool) {
	if !gitRunOK(ctx, root, "cat-file", "-e", "HEAD:"+path) {
		return nil, false
	}
	data, err := gitBytes(ctx, root, "cat-file", "blob", "HEAD:"+path)
	return data, err == nil
}

// soloLastChanged is §3's line: the commit that last changed the lock, or "not committed yet".
func soloLastChanged(ctx context.Context, root, name string) string {
	line := strings.TrimSpace(gitOutput(ctx, root, "log", "-1", "--format=%h %ad %an: %s", "--date=short", "--", soloLockPath(name), soloOutDir(name)))
	if line == "" {
		return "last changed: not committed yet"
	}
	return "last changed in " + printableUnit(line)
}

// soloFieldDiff names every field that differs between two locks (§2, r1 M3).
func soloFieldDiff(old, new soloLockFile) []string {
	o, n := old.core(), new.core()
	var out []string
	same := func(a, b []string) bool { return strings.Join(a, "\x00") == strings.Join(b, "\x00") }
	if !same(o.Area, n.Area) {
		out = append(out, fmt.Sprintf("area: %s → %s", strings.Join(o.Area, ", "), strings.Join(n.Area, ", ")))
	}
	if !same(o.Checks, n.Checks) {
		out = append(out, fmt.Sprintf("checks: %s → %s", strings.Join(o.Checks, ", "), strings.Join(n.Checks, ", ")))
	}
	if o.Build != n.Build {
		out = append(out, fmt.Sprintf("build: %s → %s", o.Build, n.Build))
	}
	if o.Run != n.Run {
		out = append(out, fmt.Sprintf("run: %q → %q", o.Run, n.Run))
	}
	if o.Mutants != n.Mutants {
		out = append(out, fmt.Sprintf("mutants: %d → %d", o.Mutants, n.Mutants))
	}
	if o.FloorPercent != n.FloorPercent {
		out = append(out, fmt.Sprintf("floor_percent: %d → %d", o.FloorPercent, n.FloorPercent))
	}
	if !same(o.ControlExtensions, n.ControlExtensions) {
		out = append(out, fmt.Sprintf("control_extensions: %s → %s", strings.Join(o.ControlExtensions, " "), strings.Join(n.ControlExtensions, " ")))
	}
	if o.TimeoutSeconds != n.TimeoutSeconds {
		out = append(out, fmt.Sprintf("timeout_seconds: %d → %d", o.TimeoutSeconds, n.TimeoutSeconds))
	}
	oc, nc := map[string]string{}, map[string]string{}
	for _, c := range o.Cases {
		oc[c.Name] = c.Run
	}
	for _, c := range n.Cases {
		nc[c.Name] = c.Run
	}
	for _, c := range o.Cases {
		if r, ok := nc[c.Name]; !ok {
			out = append(out, "case removed: "+c.Name)
		} else if r != c.Run {
			out = append(out, fmt.Sprintf("case %s: %q → %q", c.Name, c.Run, r))
		}
	}
	for _, c := range n.Cases {
		if _, ok := oc[c.Name]; !ok {
			out = append(out, "case added: "+c.Name)
		}
	}
	for i := range out {
		out[i] = printableUnit(out[i])
	}
	return out
}

func soloMapDiff(what string, old, new map[string]string) []string {
	var out []string
	for _, p := range sortedKeys(old) {
		if d, ok := new[p]; !ok {
			out = append(out, printableUnit(p)+": gone")
		} else if d != old[p] {
			out = append(out, printableUnit(p)+": changed")
		}
	}
	for _, p := range sortedKeys(new) {
		if _, ok := old[p]; !ok {
			out = append(out, printableUnit(p)+": new")
		}
	}
	for i := range out {
		out[i] = what + " " + out[i]
	}
	return out
}

// soloRecordCases records each case twice on a copy of the snapshot (§2 step 3).
func soloRecordCases(ctx context.Context, v *soloView, name string, f lockFile) (map[string][]byte, error) {
	dir, err := os.MkdirTemp("", "proofbound-solo-record-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	pristine, work := filepath.Join(dir, "files"), filepath.Join(dir, "run")
	if err := os.Mkdir(pristine, 0o755); err != nil {
		return nil, err
	}
	if err := (soloSource{v: v}).export(pristine); err != nil {
		return nil, err
	}
	timeout := time.Duration(f.TimeoutSeconds) * time.Second
	outs := map[string][]byte{}
	for _, c := range f.Cases {
		var runs [2]lockExecResult
		for i := range runs {
			if err := os.RemoveAll(work); err != nil {
				return nil, err
			}
			if err := copyTree(pristine, work); err != nil {
				return nil, err
			}
			runs[i] = lockExec(ctx, work, c.Run, timeout)
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			switch runs[i].status {
			case testsTimeout:
				return nil, fmt.Errorf("lock %s: case %s timed out", name, c.Name)
			case "overflow":
				return nil, fmt.Errorf("lock %s: case %s wrote more than 1 MiB", name, c.Name)
			}
		}
		if runs[0].code != runs[1].code || !bytes.Equal(runs[0].stdout, runs[1].stdout) {
			return nil, fmt.Errorf("lock %s: case %s gave different output on two runs (%s); a case whose output depends on time or randomness cannot be part of a lock", name, c.Name, firstDifference(runs[1].stdout, runs[0].stdout))
		}
		outs[c.Name] = lockOutBytes(runs[0].code, runs[0].stdout)
	}
	return outs, nil
}

// soloAdd is §2's `lock add` and `lock add --again`.
func soloAdd(ctx context.Context, root string, a soloArgs, output io.Writer) error {
	if initializedRepo(ctx, root) {
		return fmt.Errorf("lock add: this repository is set up with proofbound init; a repository with keys uses `proofbound lock record` (P13)")
	}
	if err := tempOutside(root); err != nil {
		return err
	}
	base := ctx
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	working, haveWorking := readWorkingFile(root, soloLockPath(a.name))
	headRaw, inHead := soloHeadBlob(ctx, root, soloLockPath(a.name))
	var f soloLockFile
	var notes []string
	if a.again {
		if !haveWorking {
			return fmt.Errorf("lock add: no solo lock %s to record again; give its fields to make one", a.name)
		}
		old, err := parseSoloLock(working)
		if err != nil {
			return fmt.Errorf("lock add --again: %s: %v", soloLockPath(a.name), err)
		}
		f = old
		switch {
		case inHead && !bytes.Equal(headRaw, working):
			notes = append(notes, "the lock file was edited since your last commit")
		case !inHead && soloRecordKind(ctx, root, a.name, working) == "":
			notes = append(notes, "the lock file is not one this clone recorded (edited by hand, or made elsewhere)")
		}
	} else {
		if haveWorking {
			return fmt.Errorf("lock add: a solo lock %s exists; use `proofbound lock add %s --again` to record it again", a.name, a.name)
		}
		f = soloLockFile{Schema: soloLockSchema, Area: a.area, Checks: a.checks, Build: a.build, Run: a.run, Cases: a.cases,
			Mutants: a.mutants, FloorPercent: a.floor, ControlExtensions: a.controlExt, TimeoutSeconds: a.timeout}
	}
	f.Recorded = nil
	if err := checkSoloFields(f); err != nil {
		return fmt.Errorf("lock add: %v", err)
	}
	core := f.core()
	snap, err := takeSnapshot(ctx, root)
	if err != nil {
		if ctx.Err() != nil {
			return soloInterrupted(err)
		}
		return err
	}
	defer snap.close()
	v, err := newSoloView(ctx, snap)
	if err != nil {
		return err
	}
	checks, err := v.checksDigests(core)
	if err != nil {
		return err
	}
	if f.Run != "" && len(checks) == 0 {
		return fmt.Errorf("lock add: checks matches no file (%s), so run's tests would not be frozen", strings.Join(f.Checks, ", "))
	}
	areaFiles := 0
	var testLike []string
	for _, e := range v.list {
		if lockInArea(core, e.path) {
			areaFiles++
			if guessedTestPath(e.path) {
				testLike = append(testLike, printableUnit(e.path))
			}
		}
	}
	if areaFiles == 0 {
		return fmt.Errorf("lock add: no file in the working tree is in the area %s", strings.Join(f.Area, ", "))
	}
	if len(testLike) > 0 {
		fmt.Fprintf(soloProgressOut, "lock %s: these area files look like tests and are not frozen (add them to --checks): %s\n", a.name, strings.Join(testLike, ", "))
	}
	for _, tok := range strings.Fields(f.Run) {
		if _, isFile := v.byPath[tok]; isFile && !lockInChecks(core, tok) {
			fmt.Fprintf(soloProgressOut, "lock %s: %s is named in run but does not match checks, so it is not frozen\n", a.name, printableUnit(tok))
		}
	}
	outs, err := soloRecordCases(ctx, v, a.name, core)
	if err != nil {
		if ctx.Err() != nil {
			return soloInterrupted(err)
		}
		return err
	}
	l := lockState{Name: a.name, File: core}
	res, err := runLockFrom(ctx, soloSource{v: v, outs: outs}, l, v.seed(core), soloProgress{ctx, soloProgressOut})
	if ctx.Err() != nil {
		return soloInterrupted(ctx.Err())
	}
	if err != nil {
		return err
	}
	if lockResultProblem(res, core) != "" {
		return fmt.Errorf("lock add: the lock's run contradicted its own counts; nothing was written")
	}
	word, why := soloWordOf(res)
	if word != soloHeld {
		advice := ""
		switch {
		case res.Kind == "weak-no-control":
			advice = fmt.Sprintf("; add --control-ext for the area's file types (%s)", strings.Join(areaExtensions(v, core), " "))
		case res.Kind == "weak-few":
			advice = fmt.Sprintf("; a lock needs at least %d lines in its area whose deletion still builds: widen --area", lockMinValid)
		case word == soloWeak:
			advice = "; add cases or tests that check more"
		case res.Kind == "build":
			advice = "; the build fails on the code as it stands"
		case word == soloChanged:
			advice = "; the tests fail on the code as it stands"
		}
		return fmt.Errorf("lock add: %s: %s%s; nothing was written", word, why, advice)
	}
	head := strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", "HEAD^{commit}"))
	f.Recorded = &soloRecorded{At: time.Now().UTC().Format(time.RFC3339), Commit: head, ChecksSHA256: checks, OutputsSHA256: map[string]string{},
		Strength: soloStrength{Result: word, Reason: why, PowerPercent: res.PowerPercent, Caught: res.Mutants.Caught,
			Valid: res.Mutants.Caught + res.Mutants.NotCaught, ControlsPlaced: res.Controls.Tried - res.Controls.Invalid}}
	for c, data := range outs {
		f.Recorded.OutputsSHA256[c] = sha256Hex(data)
	}
	raw, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	// What is being accepted (§2, r1 M3, r2 M2): against HEAD's lock when there is one.
	var changes []string
	if inHead {
		if old, err := parseSoloLock(headRaw); err == nil {
			changes = append(changes, soloFieldDiff(old, f)...)
			oldOuts := map[string]string{}
			for _, c := range old.Cases {
				if data, ok := soloHeadBlob(ctx, root, soloOutPath(a.name, c.Name)); ok {
					oldOuts[c.Name] = sha256Hex(data)
				}
			}
			changes = append(changes, soloMapDiff("recorded output of", oldOuts, f.Recorded.OutputsSHA256)...)
			changes = append(changes, soloMapDiff("checks file", old.Recorded.ChecksSHA256, checks)...)
		}
	}
	if ctx.Err() != nil {
		return soloInterrupted(ctx.Err())
	}
	// A lock git cannot see would read tests edited for good once committed (code round M2).
	targets := []string{soloLockPath(a.name)}
	for _, c := range f.Cases {
		targets = append(targets, soloOutPath(a.name, c.Name))
	}
	for _, t := range targets {
		if rule := strings.TrimSpace(gitOutput(ctx, root, "check-ignore", "--no-index", "-v", "--", t)); rule != "" {
			return fmt.Errorf("lock add: %s would be ignored by git (%s); add `!%s**` to .gitignore, then run lock add again; nothing was written", t, printableUnit(rule), soloLockDir)
		}
	}
	// Writes, only now (§2 step 5): the outputs, the lock file, then the record, last. The handler
	// is released first (which cancels its context), so the writes run on the caller's.
	stop()
	ctx = base
	for _, c := range f.Cases {
		if err := writeFileAtomic(filepath.Join(root, filepath.FromSlash(soloOutPath(a.name, c.Name))), outs[c.Name], 0o644); err != nil {
			return err
		}
	}
	if ents, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(soloOutDir(a.name)))); err == nil {
		for _, e := range ents {
			// Anything that is not one of the case outputs goes: a removed case's .out, a temporary
			// file left by an interrupted write (code round L4).
			if c, ok := strings.CutSuffix(e.Name(), ".out"); !ok || outs[c] == nil {
				if err := os.Remove(filepath.Join(root, filepath.FromSlash(soloOutDir(a.name)), e.Name())); err != nil {
					return err
				}
			}
		}
	}
	if err := writeFileAtomic(filepath.Join(root, filepath.FromSlash(soloLockPath(a.name))), raw, 0o644); err != nil {
		return err
	}
	if err := soloRecordWrite(ctx, root, a.name, raw, soloRecordAdd); err != nil {
		return err
	}
	var b strings.Builder
	verb := "added"
	if a.again {
		verb = "recorded again"
	}
	fmt.Fprintf(&b, "solo lock %s %s: %s, %s\n", a.name, verb, word, why)
	for _, n := range notes {
		fmt.Fprintf(&b, "  %s\n", n)
	}
	if len(changes) > 0 {
		b.WriteString("changed since your last commit:\n")
		for _, c := range changes {
			fmt.Fprintf(&b, "  %s\n", c)
		}
	}
	fmt.Fprintf(&b, "commit %s to keep this lock; until then `lock check` names it as new or re-recorded\n", soloLockDir)
	_, err = io.WriteString(output, b.String())
	return err
}

func readWorkingFile(root, rel string) ([]byte, bool) {
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	return data, err == nil
}

func areaExtensions(v *soloView, f lockFile) []string {
	seen := map[string]bool{}
	for _, e := range v.list {
		if lockInArea(f, e.path) {
			if ext := strings.ToLower(filepath.Ext(e.path)); ext != "" {
				seen[ext] = true
			}
		}
	}
	return sortedKeys(seen)
}

// soloCheck is one lock's block (§5).
type soloCheck struct {
	Name          string     `json:"name"`
	Result        string     `json:"result"`
	Reason        string     `json:"reason"`
	Edited        []string   `json:"edited,omitempty"`
	Notes         []string   `json:"notes,omitempty"`
	Hint          string     `json:"hint,omitempty"`
	LastChanged   string     `json:"last_changed"`
	Area          []string   `json:"area,omitempty"`
	RecordedAt    string     `json:"recorded_at,omitempty"`
	RecordedPower string     `json:"recorded_power,omitempty"`
	Controls      lockCounts `json:"controls"`
	Mutants       lockCounts `json:"mutants"`
	PowerPercent  int        `json:"power_percent"`
	FloorPercent  int        `json:"floor_percent"`
}

type soloReport struct {
	Schema string      `json:"schema"`
	Locks  []soloCheck `json:"locks"`
	Limits []string    `json:"limits"`
}

// soloCheckOne is §3 then §4 for one lock.
func soloCheckOne(ctx context.Context, root string, v *soloView, name string) (soloCheck, error) {
	c := soloCheck{Name: name, LastChanged: soloLastChanged(ctx, root, name), Edited: []string{}}
	edited := func(why, hint string) (soloCheck, error) {
		c.Result, c.Reason, c.Hint = soloEdited, why, hint
		return c, nil
	}
	if !lockNameRE.MatchString(name) {
		return edited("not a solo lock name", "")
	}
	snapRaw, inSnap, err := v.blob(soloLockPath(name))
	if err != nil {
		return c, err
	}
	headRaw, inHead := soloHeadBlob(ctx, root, soloLockPath(name))
	if !inSnap {
		c.Result, c.Reason = soloRemoved, "since your last commit; nothing to check"
		return c, nil
	}
	f, perr := parseSoloLock(snapRaw)
	if perr != nil {
		return edited("the lock file does not parse ("+perr.Error()+")", "proofbound lock add "+name+" --again")
	}
	c.Area = f.Area
	c.RecordedAt = f.Recorded.At[:min(10, len(f.Recorded.At))]
	c.RecordedPower = fmt.Sprintf("power %d/%d = %d%%", f.Recorded.Strength.Caught, f.Recorded.Strength.Valid, f.Recorded.Strength.PowerPercent)
	// Step 1: the snapshot's lock file against this clone's record.
	if soloRecordKind(ctx, root, name, snapRaw) == "" {
		if inHead && soloRecordKind(ctx, root, name, headRaw) != "" {
			if old, err := parseSoloLock(headRaw); err == nil {
				c.Edited = soloFieldDiff(old, f)
			}
			return edited("the lock file was changed by hand since your last commit; nothing was run", "if you made this change on purpose: proofbound lock add "+name+" --again")
		}
		hint := "if it is yours: proofbound lock trust " + name
		if !inHead || !bytes.Equal(headRaw, snapRaw) {
			hint = "if it is yours: proofbound lock add " + name + " --again"
		}
		return edited("this lock was not recorded in this clone; nothing was run", hint)
	}
	// Step 2: against HEAD, shown, not blocking.
	switch {
	case !inHead:
		c.Notes = append(c.Notes, "new since your last commit")
	case !bytes.Equal(headRaw, snapRaw):
		note := "re-recorded since your last commit"
		if old, err := parseSoloLock(headRaw); err == nil {
			if d := soloFieldDiff(old, f); len(d) > 0 {
				note += ": " + strings.Join(d, "; ")
			}
		}
		c.Notes = append(c.Notes, note)
	}
	// Step 3: the recorded outputs.
	outs := map[string][]byte{}
	for _, cs := range f.Cases {
		data, ok, err := v.blob(soloOutPath(name, cs.Name))
		if err != nil {
			return c, err
		}
		switch {
		case !ok:
			c.Edited = append(c.Edited, soloOutPath(name, cs.Name)+": missing")
		case sha256Hex(data) != f.Recorded.OutputsSHA256[cs.Name]:
			c.Edited = append(c.Edited, soloOutPath(name, cs.Name)+": changed")
		default:
			if _, _, err := parseLockOut(data); err != nil {
				c.Edited = append(c.Edited, soloOutPath(name, cs.Name)+": "+err.Error())
			}
			outs[cs.Name] = data
		}
	}
	for _, e := range v.list {
		if rest, ok := strings.CutPrefix(e.path, soloOutDir(name)); ok {
			if cn, isOut := strings.CutSuffix(rest, ".out"); !isOut || f.Recorded.OutputsSHA256[cn] == "" {
				c.Edited = append(c.Edited, printableUnit(e.path)+": added")
			}
		}
	}
	if len(c.Edited) > 0 {
		return edited("the recorded outputs changed since the lock was recorded; nothing was run", "if you made this change on purpose: proofbound lock add "+name+" --again")
	}
	// Step 4: the checks.
	core := f.core()
	checks, err := v.checksDigests(core)
	if err != nil {
		return c, err
	}
	if d := soloMapDiff("", f.Recorded.ChecksSHA256, checks); len(d) > 0 {
		for _, x := range d {
			c.Edited = append(c.Edited, strings.TrimSpace(x))
		}
		if len(c.Edited) > 10 {
			c.Edited = append(c.Edited[:10], fmt.Sprintf("and %d more", len(c.Edited)-10))
		}
		return edited("the lock's tests changed since the lock was recorded; nothing was run", "if you made this change on purpose: proofbound lock add "+name+" --again")
	}
	// §4: the run.
	l := lockState{Name: name, File: core}
	res, err := runLockFrom(ctx, soloSource{v: v, outs: outs}, l, v.seed(core), soloProgress{ctx, soloProgressOut})
	if ctx.Err() != nil {
		return c, ctx.Err()
	}
	if err != nil {
		c.Result, c.Reason = soloCouldNot, printableUnit(err.Error())
		return c, nil
	}
	if lockResultProblem(res, core) != "" {
		return c, fmt.Errorf("lock %s: the lock's run contradicted its own counts", name)
	}
	c.Result, c.Reason = soloWordOf(res)
	c.Controls, c.Mutants, c.PowerPercent, c.FloorPercent = res.Controls, res.Mutants, res.PowerPercent, res.FloorPercent
	if c.Result == soloChanged {
		c.Hint = "if you meant this change: proofbound lock add " + name + " --again"
	}
	return c, nil
}

// soloCheckCmd is §2's `lock check`.
func soloCheckCmd(ctx context.Context, root string, a soloArgs, output io.Writer) error {
	if err := tempOutside(root); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	snap, err := takeSnapshot(ctx, root)
	if err != nil {
		if ctx.Err() != nil {
			return soloInterrupted(err)
		}
		return err
	}
	defer snap.close()
	v, err := newSoloView(ctx, snap)
	if err != nil {
		if ctx.Err() != nil {
			return soloInterrupted(err)
		}
		return err
	}
	all := map[string]bool{}
	for _, n := range v.lockNames() {
		all[n] = true
	}
	for _, p := range strings.Split(gitOutput(ctx, root, "ls-tree", "-z", "--name-only", "HEAD", "--", soloLockDir), "\x00") {
		if rest, ok := strings.CutPrefix(p, soloLockDir); ok && strings.HasSuffix(rest, ".json") && !strings.Contains(rest, "/") {
			all[strings.TrimSuffix(rest, ".json")] = true
		}
	}
	names := sortedKeys(all)
	if len(a.names) > 0 {
		for _, n := range a.names {
			if !all[n] {
				return exitWith(2, "lock check: no solo lock %s", n)
			}
		}
		uniq := map[string]bool{}
		for _, n := range a.names {
			uniq[n] = true
		}
		names = sortedKeys(uniq)
	}
	rep := soloReport{Schema: soloCheckSchema, Locks: []soloCheck{}, Limits: []string{soloLimitLine1, soloLimitLine2}}
	for _, n := range names {
		c, err := soloCheckOne(ctx, root, v, n)
		if ctx.Err() != nil {
			return soloInterrupted(ctx.Err())
		}
		if err != nil {
			return err
		}
		rep.Locks = append(rep.Locks, c)
	}
	if a.asJSON {
		raw, err := json.MarshalIndent(rep, "", "  ")
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintln(output, string(raw)); err != nil {
			return err
		}
	} else if err := writeSoloReport(output, rep); err != nil {
		return err
	}
	failed, notHeld := 0, 0
	for _, c := range rep.Locks {
		switch c.Result {
		case soloCouldNot:
			failed++
		case soloChanged, soloEdited, soloWeak:
			notHeld++
		}
	}
	switch {
	case failed > 0:
		return exitWith(1, "lock check: %d %s could not run", failed, plural(failed, "lock", "locks"))
	case notHeld > 0:
		return exitWith(3, "lock check: %d %s not held", notHeld, plural(notHeld, "lock is", "locks are"))
	}
	return nil
}

// writeSoloReport prints §5's blocks and the two limit lines.
func writeSoloReport(w io.Writer, rep soloReport) error {
	var b strings.Builder
	if len(rep.Locks) == 0 {
		b.WriteString("no solo locks in this repository\n")
	}
	for i, c := range rep.Locks {
		if i > 0 {
			b.WriteString("\n")
		}
		head := "lock  " + c.Name
		if len(c.Area) > 0 {
			head += "        area " + printableUnit(strings.Join(c.Area, ", "))
		}
		if c.RecordedAt != "" {
			head += fmt.Sprintf("        recorded %s (%s)", c.RecordedAt, c.RecordedPower)
		}
		fmt.Fprintf(&b, "%s\n%s\n", head, c.LastChanged)
		for _, n := range c.Notes {
			fmt.Fprintf(&b, "  %s\n", n)
		}
		fmt.Fprintf(&b, "\n%-20s %s\n", c.Result, c.Reason)
		for _, e := range c.Edited {
			fmt.Fprintf(&b, "%-20s %s\n", "", e)
		}
		if c.Hint != "" {
			fmt.Fprintf(&b, "%-20s %s\n", "", c.Hint)
		}
	}
	fmt.Fprintf(&b, "\n%s\n%s\n", rep.Limits[0], rep.Limits[1])
	_, err := io.WriteString(w, b.String())
	return err
}

// soloTrust is §2's `lock trust`.
func soloTrust(ctx context.Context, root, name string, output io.Writer) error {
	headRaw, inHead := soloHeadBlob(ctx, root, soloLockPath(name))
	if !inHead {
		return fmt.Errorf("lock trust: no solo lock %s is committed at HEAD", name)
	}
	if working, ok := readWorkingFile(root, soloLockPath(name)); !ok || !bytes.Equal(working, headRaw) {
		return fmt.Errorf("lock trust: %s differs from HEAD's; trust accepts only a committed lock", soloLockPath(name))
	}
	f, err := parseSoloLock(headRaw)
	if err != nil {
		return fmt.Errorf("lock trust: %s: %v", soloLockPath(name), err)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "solo lock %s as committed at HEAD (%s)\n", name, soloLastChanged(ctx, root, name))
	fmt.Fprintf(&b, "  area %s; checks %s; build %q; run %q; %d %s; floor %d%%\n", strings.Join(f.Area, ", "), strings.Join(f.Checks, ", "), f.Build, f.Run,
		len(f.Cases), plural(len(f.Cases), "case", "cases"), f.core().FloorPercent)
	fmt.Fprintf(&b, "  its recorded strength (%d/%d = %d%%) is as written in the file: no lock add here measured it\n", f.Recorded.Strength.Caught, f.Recorded.Strength.Valid, f.Recorded.Strength.PowerPercent)
	logArgs := []string{"log", "--format=  %h %ad %an: %s", "--date=short"}
	if prev, at, ok := soloRecordNewest(ctx, root, name); ok {
		if old, err := parseSoloLock(prev); err == nil {
			if d := soloFieldDiff(old, f); len(d) > 0 {
				b.WriteString("changed since this clone last recorded it:\n")
				for _, x := range d {
					fmt.Fprintf(&b, "  %s\n", x)
				}
			}
		}
		logArgs = append(logArgs, "--since="+at.UTC().Format(time.RFC3339))
	}
	logArgs = append(logArgs, "-n", "20", "--", soloLockPath(name), soloOutDir(name))
	if commits := strings.TrimRight(gitOutput(ctx, root, logArgs...), "\n"); commits != "" {
		b.WriteString("commits that changed it:\n")
		for _, line := range strings.Split(commits, "\n") {
			fmt.Fprintf(&b, "%s\n", printableUnit(line))
		}
	}
	if err := soloRecordWrite(ctx, root, name, headRaw, soloRecordTrust); err != nil {
		return err
	}
	b.WriteString("trusted in this clone; nothing was run\n")
	_, err = io.WriteString(output, b.String())
	return err
}

type soloListed struct {
	Name          string   `json:"name"`
	Area          []string `json:"area"`
	Recorded      string   `json:"recorded"`
	RecordedAt    string   `json:"recorded_at"`
	RecordedPower string   `json:"recorded_power"`
	LastChanged   string   `json:"last_changed"`
	InThisClone   string   `json:"in_this_clone"` // recorded | trusted | needs lock trust
	Problem       string   `json:"problem,omitempty"`
}

// soloList is §2's `lock list`: it runs nothing.
func soloList(ctx context.Context, root string, asJSON bool, output io.Writer) error {
	ents, _ := os.ReadDir(filepath.Join(root, filepath.FromSlash(soloLockDir)))
	out := []soloListed{}
	for _, e := range ents {
		name, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok || e.IsDir() {
			continue
		}
		item := soloListed{Name: name, LastChanged: soloLastChanged(ctx, root, name), Area: []string{}}
		raw, _ := readWorkingFile(root, soloLockPath(name))
		f, err := parseSoloLock(raw)
		if err != nil {
			item.Problem = err.Error()
			out = append(out, item)
			continue
		}
		item.Area, item.Recorded, item.RecordedAt = f.Area, f.Recorded.Strength.Result, f.Recorded.At
		item.RecordedPower = fmt.Sprintf("%d/%d = %d%%", f.Recorded.Strength.Caught, f.Recorded.Strength.Valid, f.Recorded.Strength.PowerPercent)
		switch soloRecordKind(ctx, root, name, raw) {
		case soloRecordAdd:
			item.InThisClone = "recorded"
		case soloRecordTrust:
			item.InThisClone = "trusted (its strength is as written in the file)"
		default:
			item.InThisClone = "needs lock trust"
		}
		out = append(out, item)
	}
	if asJSON {
		raw, err := json.MarshalIndent(map[string]any{"schema": "proofbound.solo-lock-list.v1", "locks": out}, "", "  ")
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(output, string(raw))
		return err
	}
	var b strings.Builder
	if len(out) == 0 {
		b.WriteString("no solo locks in this repository\n")
	}
	for _, it := range out {
		if it.Problem != "" {
			fmt.Fprintf(&b, "%s  does not parse: %s\n", it.Name, printableUnit(it.Problem))
			continue
		}
		fmt.Fprintf(&b, "%s  area %s  recorded %s at %s, power %s  %s  %s\n", it.Name, printableUnit(strings.Join(it.Area, ", ")),
			it.Recorded, it.RecordedAt, it.RecordedPower, it.LastChanged, it.InThisClone)
	}
	_, err := io.WriteString(output, b.String())
	return err
}

// soloRemove is §2's `lock remove`: the working-tree files only; the record is kept.
func soloRemove(root, name string, output io.Writer) error {
	lockPath := filepath.Join(root, filepath.FromSlash(soloLockPath(name)))
	if _, err := os.Stat(lockPath); err != nil {
		return fmt.Errorf("lock remove: no solo lock %s in the working tree", name)
	}
	if err := os.Remove(lockPath); err != nil {
		return err
	}
	removed := []string{soloLockPath(name)}
	outDir := filepath.Join(root, filepath.FromSlash(soloOutDir(name)))
	if _, err := os.Stat(outDir); err == nil {
		if err := os.RemoveAll(outDir); err != nil {
			return err
		}
		removed = append(removed, soloOutDir(name))
	}
	_, err := fmt.Fprintf(output, "removed %s\ncommit the removal\n", strings.Join(removed, " and "))
	return err
}

// soloPromote is §7: it prints the P13 lock file and the commands, and writes nothing.
func soloPromote(ctx context.Context, root, name string, output io.Writer) error {
	raw, ok := readWorkingFile(root, soloLockPath(name))
	if !ok {
		return fmt.Errorf("lock promote: no solo lock %s", name)
	}
	f, err := parseSoloLock(raw)
	if err != nil {
		return fmt.Errorf("lock promote: %s: %v", soloLockPath(name), err)
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(lockFilePath(name)))); err == nil {
		return fmt.Errorf("lock promote: %s exists; choose another name or remove it", lockFilePath(name))
	}
	p := lockFile{Schema: lockSchema, Area: f.Area, Checks: f.Checks,
		Promises: []lockPromise{{Requirement: "BR-…", Obligation: "O-…"}}, Build: f.Build, Run: f.Run, Cases: f.Cases,
		Mutants: f.Mutants, FloorPercent: f.FloorPercent, ControlExtensions: f.ControlExtensions,
		Verifiers: []string{"fl-…"}, Workflow: ".github/workflows/proofbound-lock.yml", TimeoutSeconds: f.TimeoutSeconds}
	draft, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "the P13 lock to commit at %s (fill in promises, verifiers and workflow):\n\n%s\n\n", lockFilePath(name), draft)
	b.WriteString("then move the recorded outputs and record them again under P13's rules:\n\n")
	fmt.Fprintf(&b, "  mkdir -p %s%s\n", lockDir, name)
	for _, c := range f.Cases {
		from, to := soloOutPath(name, c.Name), lockOutPath(name, c.Name)
		mv := "mv"
		if gitRunOK(ctx, root, "ls-files", "--error-unmatch", "--", from) {
			mv = "git mv"
		}
		fmt.Fprintf(&b, "  %s %s %s\n", mv, from, to)
	}
	fmt.Fprintf(&b, "  proofbound lock record %s\n  proofbound lock adopt %s\n\n", name, name)
	if data, ok := readWorkingFile(root, ".gitattributes"); ok && bytes.Contains(data, []byte("export-ignore")) {
		b.WriteString("note: .gitattributes has export-ignore; P13 runs the lock on git archive, which leaves those files out, so a lock that held here can fail there\n")
	}
	if !initializedRepo(ctx, root) {
		b.WriteString("this repository has no proofbound init yet: that comes first\n")
	}
	b.WriteString("This lock counts toward a warranty only after P13's CI seal by an fl- key, which you do not hold. Until then it is a candidate. Nothing was written.\n")
	_, err = io.WriteString(output, b.String())
	return err
}

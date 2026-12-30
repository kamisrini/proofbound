package cli

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	connectorintent "github.com/kamisrini/proofbound/kernel/internal/connector/intent"
	connectorreviews "github.com/kamisrini/proofbound/kernel/internal/connector/reviews"
	"github.com/kamisrini/proofbound/kernel/internal/core"
	"github.com/kamisrini/proofbound/kernel/internal/store"
	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// The lock commands (spec §1.1, §1.2, §2, §4.1) and the acceptance rules they share with check (§4).

// lockTarget is one target obligation of x's claim, keyed as the gate keys it.
type lockTarget struct {
	intent, requirement, requirementSHA, obligation string
}

func (t lockTarget) key() string { return t.requirement + "@" + t.requirementSHA + "#" + t.obligation }

// lockJudgement is §4's rules 1–4 for x, worked out from git and the record.
type lockJudgement struct {
	X, Parent string
	Changed   []string
	Locks     []lockState // the applying locks, sorted by name
	Tree      string
	Base      string // the base the lock was judged against (lockTrust); "" trusts all history
	Accepted  int    // LOCK records at X^1 for the applying locks, verified by the base's keys (M1)
	Targets   []lockTarget
	draft     draftFile
	Why       string // "" when rules 1–4 hold
}

// lockRulesGit is rules 1–3 and the marks (§4, §4.2, §4.3), from git alone: the seed job needs no
// record. base is the check's base (in CI the default branch): inside base..X^1 only a person's
// signed commit sets a lock input (code round H3); marks and pauses are those at X^1 and at base
// together, so nothing the range deletes or adds can hide one (H2); and a range that deletes a LOCK
// record is never accepted. base "" trusts the whole history (tests, and a clone's verification).
func lockRulesGit(ctx context.Context, root, x, base string) lockJudgement {
	j := lockJudgement{X: x, Base: base}
	if isMerge(ctx, root, x) {
		j.Why = "a merge is never accepted by a behavior lock"
		return j
	}
	parent := strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", x+"^1^{commit}"))
	if len(parent) != 40 {
		j.Why = "a root commit is never accepted by a behavior lock"
		return j
	}
	j.Parent = parent
	locks := locksFrom(ctx, root, base, parent, x)
	j.Changed = changedPaths(ctx, root, x)
	if len(j.Changed) == 0 {
		j.Why = "it changes nothing"
		return j
	}
	limits := offLimitsAt(ctx, root, parent, commitClaims(ctx, root, x))
	if base != "" {
		limits.merge(offLimitsAt(ctx, root, base, commitClaims(ctx, root, x)))
	}
	for _, p := range j.Changed {
		if rule := limits.rule(p); rule != "" {
			j.Why = "it changes " + printableUnit(p) + ", " + printableUnit(rule) + "; an off-limits file always goes to a person"
			return j
		}
		in := false
		for _, l := range locks {
			in = in || l.Invalid == "" && l.inArea(p) || l.Invalid != "" && lockInAreaLoose(l, p)
		}
		if trustPath(p, nil) {
			j.Why = "it changes " + printableUnit(p) + ", a trust input; what judges a change is a person's to change"
			return j
		}
		for _, l := range locks {
			if lockInChecks(l.File, p) {
				j.Why = "it changes " + printableUnit(p) + ", a check of behavior lock " + l.Name
				return j
			}
		}
		if !in {
			j.Why = "it changes " + printableUnit(p) + ", outside every behavior lock's area"
			return j
		}
	}
	j.Locks = applyingLocks(locks, j.Changed)
	for _, l := range j.Locks {
		if l.Invalid != "" {
			j.Why = "behavior lock " + l.Name + " invalid: " + l.Invalid
			return j
		}
	}
	if base != "" {
		for _, p := range strings.Split(gitOutput(ctx, root, "log", "--diff-filter=D", "--no-renames", "--format=", "--name-only", base+".."+parent, "--", verdictsDir), "\n") {
			if strings.HasPrefix(strings.TrimSpace(p), lockRecordPrefix) {
				j.Why = "a commit before it in this range deletes " + printableUnit(strings.TrimSpace(p)) + "; a LOCK record is written once"
				return j
			}
		}
	}
	marks := lockMarksFrom(ctx, root, base, parent)
	if base != "" {
		for name, m := range lockMarksAt(ctx, root, base) {
			got := marks[name]
			if got.missed == "" {
				got.missed = m.missed
			}
			got.unchecked = max(got.unchecked, m.unchecked)
			marks[name] = got
		}
	}
	for _, l := range j.Locks {
		if m := marks[l.Name]; m.why() != "" {
			j.Why = "behavior lock " + l.Name + " " + m.why()
			return j
		}
	}
	j.Tree = lockTreeDigest(ctx, root, x, j.Locks)
	keysAt := base
	if keysAt == "" {
		keysAt = parent
	}
	names := map[string]bool{}
	for _, l := range j.Locks {
		names[l.Name] = true
	}
	for _, r := range lockRecordsKeyed(ctx, root, parent, keysAt) {
		for _, lr := range r.locks {
			if names[lr.Name] {
				j.Accepted++
				break
			}
		}
	}
	return j
}

// lockRules is lockRulesGit plus rule 4 from the record: only listed promises, each PROVEN at X^1
// without lock verdicts (r2 H2, M8).
func lockRules(ctx context.Context, root string, ledger *store.Store, x, base string) lockJudgement {
	j := lockRulesGit(ctx, root, x, base)
	if j.Why != "" {
		return j
	}
	if ledger == nil {
		j.Why = "no record to read its promises from"
		return j
	}
	d, err := ledgerDraft(ctx, ledger, x)
	if err != nil {
		j.Why = "its promises cannot be read: " + err.Error()
		return j
	}
	j.draft = d
	for _, v := range d.Verdicts {
		for _, o := range v.Obligations {
			j.Targets = append(j.Targets, lockTarget{intent: v.ChangeIntent.RecordID, requirement: o.RequirementID, requirementSHA: o.ArtifactSHA256, obligation: o.ObligationID})
		}
	}
	if len(j.Targets) == 0 {
		j.Why = "it claims no promise"
		return j
	}
	listed := map[string]bool{}
	for _, l := range j.Locks {
		for _, p := range l.File.Promises {
			listed[p.Requirement+"#"+p.Obligation] = true
		}
	}
	proven, err := lockProvenAt(ctx, root, ledger, j.Parent, base)
	if err != nil {
		j.Why = "the promises' states cannot be read: " + err.Error()
		return j
	}
	for _, t := range j.Targets {
		if !listed[t.requirement+"#"+t.obligation] {
			j.Why = t.requirement + " " + t.obligation + " is not a promise any applying behavior lock lists"
			return j
		}
		if !proven[t.intent+"\x00"+t.requirement+"\x00"+t.obligation] {
			j.Why = t.requirement + " " + t.obligation + " is not PROVEN by a person before this commit; a lock carries a proof forward and never makes one"
			return j
		}
	}
	return j
}

// lockProvenAt is P8's state at point with every lock verdict left out (computePromises does), only
// verdicts on commits at or before point, and only verdicts whose file at point is signed by a person
// key declared at base (code round H1: the record holds any verdict file a branch commits, signed or
// not): intent, requirement and obligation of each PROVEN promise.
func lockProvenAt(ctx context.Context, root string, ledger *store.Store, point, base string) (map[string]bool, error) {
	events, err := readPromiseEvents(ctx, ledger)
	if err != nil {
		return nil, err
	}
	keysAt := base
	if keysAt == "" {
		keysAt = point
	}
	signed := signedPersonVerdicts(ctx, root, point, keysAt)
	before := map[string]bool{}
	var kept []promiseEvent
	for _, ev := range events {
		if ev.kind == core.KindReviewVerdict {
			var v connectorreviews.ObligationVerdict
			if json.Unmarshal(ev.payload, &v) != nil || signed[v.ArtifactPath] == "" || signed[v.ArtifactPath] != v.ArtifactSHA256 {
				continue
			}
			c := v.ReviewedCommit
			if _, ok := before[c]; !ok {
				before[c] = c != "" && isAncestor(ctx, root, c, point)
			}
			if !before[c] {
				continue
			}
		}
		kept = append(kept, ev)
	}
	out := map[string]bool{}
	for _, pc := range computePromises(kept) {
		for _, p := range pc.Promises {
			if p.State == promiseProven {
				out[pc.IntentID+"\x00"+p.requirement+"\x00"+p.ID] = true
			}
		}
	}
	return out, nil
}

// lockMark is one lock's marks at a point (§4.2, §4.3).
type lockMark struct {
	missed    string // the commit a person found a defect in, while the mark stands
	unchecked int    // selected spot checks no person has reviewed
}

func (m lockMark) why() string {
	switch {
	case m.missed != "":
		return "missed a defect at " + short(m.missed, 12) + "; a person changes the lock before it accepts again"
	case m.unchecked >= 2:
		return fmt.Sprintf("is paused: %d unchecked spot checks; a person reviews them before it accepts again", m.unchecked)
	}
	return ""
}

// lockRecordAt is a LOCK record at point, verified against point's keys.
type lockRecordAt struct {
	path, commit, by, sealedIn string
	fields                     map[string]string
	locks                      []lockResult
}

func (r lockRecordAt) allHeld() bool {
	for _, l := range r.locks {
		if l.Result != lockHeld {
			return false
		}
	}
	return len(r.locks) > 0
}

// lockRecordsAt are the LOCK records at point that verify by point's keys.
func lockRecordsAt(ctx context.Context, root, point string) []lockRecordAt {
	return lockRecordsKeyed(ctx, root, point, point)
}

// lockRecordsKeyed are the LOCK records at point that verify by the keys declared at keysAt.
func lockRecordsKeyed(ctx context.Context, root, point, keysAt string) []lockRecordAt {
	keys := declaredKeys(ctx, root, keysAt)
	var out []lockRecordAt
	for _, p := range strings.Split(gitOutput(ctx, root, "ls-tree", "--name-only", point, "--", verdictsDir), "\n") {
		p = strings.TrimSpace(p)
		if !strings.HasPrefix(p, lockRecordPrefix) || !strings.HasSuffix(p, ".json") {
			continue
		}
		data := headBlob(ctx, root, point, p)
		fields, err := verifyRecord(data, lockReviewSchema, keys)
		if err != nil || !sha40RE.MatchString(fields["commit"]) || lockRecordPath(fields["commit"]) != p {
			continue
		}
		r := lockRecordAt{path: p, commit: fields["commit"], by: fields["by"], fields: fields}
		if json.Unmarshal([]byte(fields["locks"]), &r.locks) != nil {
			continue
		}
		r.sealedIn = strings.TrimSpace(firstLine(gitOutput(ctx, root, "log", "--diff-filter=A", "--format=%H", point, "--", p)))
		out = append(out, r)
	}
	return out
}

// personVerdictsAt are, per reviewed commit, the person-signed verdicts at point: status and the
// commit that added each.
func personVerdictsAt(ctx context.Context, root, point string) map[string][][2]string {
	keys := declaredKeys(ctx, root, point)
	out := map[string][][2]string{}
	for _, p := range strings.Split(gitOutput(ctx, root, "ls-tree", "--name-only", point, "--", verdictsDir), "\n") {
		p = strings.TrimSpace(p)
		if !strings.HasPrefix(p, verdictsDir+"OV-") || !strings.HasSuffix(p, ".md") {
			continue
		}
		data := headBlob(ctx, root, point, p)
		v, err := connectorreviews.ParseObligationVerdict(p, data)
		if err != nil {
			continue
		}
		name := pbwarranty.KeyName(v.DeclaredReviewer)
		pub, err := pbwarranty.CheckArtifactSig(data, headBlob(ctx, root, point, p+".sig"))
		if err != nil || isMachineKey(name) || keys[name] == nil || !keys[name].Equal(pub) {
			continue
		}
		added := strings.TrimSpace(firstLine(gitOutput(ctx, root, "log", "--diff-filter=A", "--format=%H", point, "--", p)))
		out[v.ReviewedCommit] = append(out[v.ReviewedCommit], [2]string{v.Status, added})
	}
	return out
}

// signedPersonVerdicts are the verdict files at point (path -> SHA-256) whose .sig verifies by a
// person key declared at keysAt with the same key at point.
func signedPersonVerdicts(ctx context.Context, root, point, keysAt string) map[string]string {
	keys, here := declaredKeys(ctx, root, keysAt), declaredKeys(ctx, root, point)
	out := map[string]string{}
	for _, p := range strings.Split(gitOutput(ctx, root, "ls-tree", "--name-only", point, "--", verdictsDir), "\n") {
		p = strings.TrimSpace(p)
		if !strings.HasPrefix(p, verdictsDir+"OV-") || !strings.HasSuffix(p, ".md") {
			continue
		}
		data := headBlob(ctx, root, point, p)
		v, err := connectorreviews.ParseObligationVerdict(p, data)
		if err != nil {
			continue
		}
		name := pbwarranty.KeyName(v.DeclaredReviewer)
		pub, err := pbwarranty.CheckArtifactSig(data, headBlob(ctx, root, point, p+".sig"))
		if err != nil || isMachineKey(name) || keys[name] == nil || !keys[name].Equal(pub) || here[name] == nil || !here[name].Equal(pub) {
			continue
		}
		out[p] = connectorreviews.ArtifactSHA256(data)
	}
	return out
}

// lockMarksAt are every lock's marks at point (§4.2, §4.3): "missed a defect" from a person's
// NEEDS_WORK on a commit with a HELD record, cleared by a person's lock commit descending from the
// verdict's commit; and the unchecked spot checks among the HELD records at point.
func lockMarksAt(ctx context.Context, root, point string) map[string]lockMark {
	return lockMarksFrom(ctx, root, "", point)
}

// lockMarksFrom is lockMarksAt with a mark cleared only by a person's commit lockTrust counts for base.
func lockMarksFrom(ctx context.Context, root, base, point string) map[string]lockMark {
	out := map[string]lockMark{}
	records := lockRecordsAt(ctx, root, point)
	if len(records) == 0 {
		return out
	}
	people := personVerdictsAt(ctx, root, point)
	keys := declaredKeys(ctx, root, point)
	for _, r := range records {
		if !r.allHeld() {
			continue
		}
		for _, v := range people[r.commit] {
			if v[0] != "NEEDS_WORK" {
				continue
			}
			for _, lr := range r.locks {
				if lockMarkCleared(ctx, root, base, point, lr.Name, v[1]) {
					continue
				}
				m := out[lr.Name]
				m.missed = r.commit
				out[lr.Name] = m
			}
		}
		if len(people[r.commit]) > 0 {
			continue
		}
		sig, err := hex.DecodeString(r.fields["sample"])
		if err != nil || keys[r.by] == nil {
			continue
		}
		for _, lr := range r.locks {
			l, ok := lockAt(ctx, root, point, "", lr.Name)
			if ok && sampleSelected(sig, l.File.spotPercent()) {
				m := out[lr.Name]
				m.unchecked++
				out[lr.Name] = m
			}
		}
	}
	return out
}

// lockMarkCleared reports whether a person committed to the lock's file or frozen set at or before
// point in a commit descending from v (§4.2).
func lockMarkCleared(ctx context.Context, root, base, point, name, v string) bool {
	if v == "" {
		return false
	}
	l, ok := lockFrom(ctx, root, base, point, "", name)
	if !ok {
		return false
	}
	t := newLockTrust(ctx, root, base, point)
	paths := append([]string{lockFilePath(name)}, sortedKeys(l.Frozen)...)
	for _, p := range paths {
		if c := lockPersonCommit(ctx, root, t, point, p); c != "" && c != v && isAncestor(ctx, root, v, c) {
			return true
		}
	}
	return false
}

// lockSpotSelected reports whether a HELD record selects its commit for a spot check (§4.3).
func lockSpotSelected(ctx context.Context, root, point string, r lockRecordAt) bool {
	sig, err := hex.DecodeString(r.fields["sample"])
	if err != nil {
		return false
	}
	for _, lr := range r.locks {
		if l, ok := lockAt(ctx, root, point, "", lr.Name); ok && sampleSelected(sig, l.File.spotPercent()) {
			return true
		}
	}
	return false
}

// lockAgents are the ag- keys that signed x, by point's keys.
func lockAgents(ctx context.Context, root, point, x string) []string {
	if name := machineSigned(historySignatures(ctx, root, point), x); isAgentKey(name) {
		return []string{name}
	}
	return []string{}
}

// lockWorkflow is the one workflow every applying lock names, or why there is none.
func lockWorkflow(locks []lockState) (string, error) {
	wf := ""
	for _, l := range locks {
		if wf != "" && l.File.Workflow != wf {
			return "", fmt.Errorf("behavior locks %s name different workflows; one CI job seals a commit", strings.Join(lockNames(locks), ", "))
		}
		wf = l.File.Workflow
	}
	return wf, nil
}

func lockNames(locks []lockState) []string {
	var out []string
	for _, l := range locks {
		out = append(out, l.Name)
	}
	return out
}

// --- the commands -------------------------------------------------------------------------------

type lockArgs struct {
	verb, name, commit, seed, seedFrom, out, from, runID, base string
	try, asJSON                                                bool
}

// lockBaseOf is the base a seed, run or seal judges against (code round H2, H3): --base, else the
// default branch (origin/HEAD, origin/main, origin/master). The seed and seal refuse without one.
func lockBaseOf(ctx context.Context, root string, a lockArgs, required bool) (string, error) {
	if a.base != "" {
		return resolveCommit(ctx, root, a.base)
	}
	if sha, _ := defaultBranch(ctx, root); sha != "" {
		return sha, nil
	}
	if required {
		return "", fmt.Errorf("lock: no default branch to judge against (origin/HEAD, origin/main or origin/master); pass --base <the default branch>")
	}
	return "", nil
}

// parseLockArgs accepts the lock commands:
//
//	lock record <name> [--commit <rev>]
//	lock adopt <name>
//	lock seed --commit <rev> [--base <rev>]
//	lock run [<name>] --commit <rev> (--seed <hex> | --seed-from <record> | --try) [--json] [--out <file>] [--base <rev>]
//	lock seal --commit <rev> --from <outcome> [--run-id <id>] [--base <rev>]
func parseLockArgs(args []string) (lockArgs, bool) {
	if len(args) < 2 || args[0] != "lock" {
		return lockArgs{}, false
	}
	a := lockArgs{verb: args[1]}
	rest := args[2:]
	if len(rest) > 0 && !strings.HasPrefix(rest[0], "-") {
		a.name, rest = rest[0], rest[1:]
		if !lockNameRE.MatchString(a.name) {
			return a, false
		}
	}
	var pairs []string
	for _, r := range rest {
		switch r {
		case "--try":
			if a.try {
				return a, false
			}
			a.try = true
		case "--json":
			if a.asJSON {
				return a, false
			}
			a.asJSON = true
		default:
			pairs = append(pairs, r)
		}
	}
	if !flagsOK(pairs, "--commit", "--seed", "--seed-from", "--out", "--from", "--run-id", "--base") {
		return a, false
	}
	a.base = flagValue(pairs, "--base")
	a.commit, a.seed, a.seedFrom, a.out, a.from, a.runID = flagValue(pairs, "--commit"), flagValue(pairs, "--seed"), flagValue(pairs, "--seed-from"), flagValue(pairs, "--out"), flagValue(pairs, "--from"), flagValue(pairs, "--run-id")
	only := func(allowed ...string) bool {
		set := map[string]bool{}
		for _, f := range allowed {
			set[f] = true
		}
		for i := 0; i < len(pairs); i += 2 {
			if !set[pairs[i]] {
				return false
			}
		}
		return true
	}
	switch a.verb {
	case "record":
		return a, a.name != "" && !a.try && !a.asJSON && only("--commit")
	case "adopt":
		return a, a.name != "" && !a.try && !a.asJSON && only()
	case "seed":
		return a, a.name == "" && a.commit != "" && !a.try && !a.asJSON && only("--commit", "--base")
	case "run":
		n := 0
		for _, s := range []bool{a.seed != "", a.seedFrom != "", a.try} {
			if s {
				n++
			}
		}
		return a, a.commit != "" && n == 1 && only("--commit", "--seed", "--seed-from", "--out", "--base")
	case "seal":
		return a, a.name == "" && a.commit != "" && a.from != "" && !a.try && !a.asJSON && only("--commit", "--from", "--run-id", "--base")
	}
	return a, false
}

func runLockCommand(ctx context.Context, root, databaseURL string, a lockArgs, sync func() error, output io.Writer) (resultErr error) {
	switch a.verb {
	case "record":
		return lockRecordCmd(ctx, root, a, output)
	case "adopt":
		return lockAdoptCmd(ctx, root, a, output)
	case "seed":
		return lockSeedCmd(ctx, root, a, output)
	case "run":
		return lockRunCmd(ctx, root, a, output)
	}
	if err := sync(); err != nil {
		if _, werr := fmt.Fprintf(output, "note: sync failed, so the record may be behind git: %s\n", printableUnit(err.Error())); werr != nil {
			return werr
		}
	}
	ledger, err := openStore(ctx, root, databaseURL)
	if err != nil {
		return err
	}
	defer func() { resultErr = errors.Join(resultErr, closeStore(ledger)) }()
	return lockSealCmd(ctx, root, ledger, a, output)
}

// workingLockFile reads the lock file in the working tree: `record` and `adopt` help a person write
// one before committing it.
func workingLockFile(root, name string) (lockFile, map[string]any, error) {
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(lockFilePath(name))))
	if err != nil {
		return lockFile{}, nil, fmt.Errorf("lock %s: no %s in the working tree", name, lockFilePath(name))
	}
	f, err := parseLockFile(raw)
	if err != nil {
		return f, nil, fmt.Errorf("lock %s: %v", name, err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return f, nil, err
	}
	return f, m, nil
}

// lockRecordCmd runs each case twice on the commit and writes the .out files (§1.1).
func lockRecordCmd(ctx context.Context, root string, a lockArgs, output io.Writer) error {
	f, _, err := workingLockFile(root, a.name)
	if err != nil {
		return err
	}
	if len(f.Cases) == 0 {
		return fmt.Errorf("lock %s has no cases to record", a.name)
	}
	rev := a.commit
	if rev == "" {
		rev = "HEAD"
	}
	c, err := resolveCommit(ctx, root, rev)
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "proofbound-lock-record-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	archive, err := gitBytes(ctx, root, "archive", "--format=tar", c)
	if err != nil {
		return fmt.Errorf("lock: cannot export %s", short(c, 12))
	}
	pristine := filepath.Join(dir, "files")
	if err := extractTar(archive, pristine); err != nil {
		return err
	}
	if err := os.RemoveAll(filepath.Join(pristine, ".proofbound")); err != nil {
		return err
	}
	work := filepath.Join(dir, "run")
	timeout := time.Duration(f.TimeoutSeconds) * time.Second
	for _, cs := range f.Cases {
		var runs [2]lockExecResult
		for i := range runs {
			if err := os.RemoveAll(work); err != nil {
				return err
			}
			if err := copyTree(pristine, work); err != nil {
				return err
			}
			runs[i] = lockExec(ctx, work, cs.Run, timeout)
			switch runs[i].status {
			case testsTimeout:
				return fmt.Errorf("lock %s: case %s timed out", a.name, cs.Name)
			case "overflow":
				return fmt.Errorf("lock %s: case %s wrote more than 1 MiB", a.name, cs.Name)
			}
		}
		if runs[0].code != runs[1].code || string(runs[0].stdout) != string(runs[1].stdout) {
			return fmt.Errorf("lock %s: case %s gave different output on two runs (%s); a case whose output depends on time or randomness cannot be part of a lock", a.name, cs.Name, firstDifference(runs[1].stdout, runs[0].stdout))
		}
		rel := lockOutPath(a.name, cs.Name)
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, lockOutBytes(runs[0].code, runs[0].stdout), 0o644); err != nil {
			return err
		}
		if _, err := fmt.Fprintf(output, "recorded %s: exit %d, %d bytes (the same on two runs)\n", rel, runs[0].code, len(runs[0].stdout)); err != nil {
			return err
		}
	}
	_, err = fmt.Fprintf(output, "review the recorded outputs, then commit them with %s\n", lockFilePath(a.name))
	return err
}

// lockAdoptCmd writes the checks paths no person wrote into the lock file's adopt field (§1.2).
func lockAdoptCmd(ctx context.Context, root string, a lockArgs, output io.Writer) error {
	f, m, err := workingLockFile(root, a.name)
	if err != nil {
		return err
	}
	head, err := resolveCommit(ctx, root, "HEAD")
	if err != nil {
		return err
	}
	_, _, notPart := lockFrozenSet(ctx, root, lockTrust{}, head, a.name, f)
	have := map[string]bool{}
	for _, ad := range f.Adopt {
		have[ad.Path] = true
	}
	adopt := append([]lockAdopt{}, f.Adopt...)
	for _, p := range notPart {
		if have[p] {
			continue
		}
		blob := strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", head+":"+p))
		if len(blob) != 40 {
			continue
		}
		adopt = append(adopt, lockAdopt{Path: p, Blob: blob})
		if _, err := fmt.Fprintf(output, "adopt %s at %s\n", printableUnit(p), blob[:12]); err != nil {
			return err
		}
	}
	if len(adopt) == len(f.Adopt) {
		_, err := fmt.Fprintf(output, "nothing to adopt: every check of %s is a person's or already adopted\n", a.name)
		return err
	}
	sort.Slice(adopt, func(i, j int) bool { return adopt[i].Path < adopt[j].Path })
	m["adopt"] = adopt
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(lockFilePath(a.name))), append(raw, '\n'), 0o644); err != nil {
		return err
	}
	_, err = fmt.Fprintf(output, "review %s, then commit it: the adopted tests become part of the lock\n", lockFilePath(a.name))
	return err
}

// lockSigner is the declared key this machine signs with at rev, which must be an fl- key.
func lockSigner(ctx context.Context, root, rev string) (string, ed25519.PrivateKey, error) {
	key, err := loadSigningKey(ctx)
	if err != nil {
		return "", nil, fmt.Errorf("lock: the fl- key cannot be loaded: %v", err)
	}
	pub := key.Public().(ed25519.PublicKey)
	for name, k := range declaredKeys(ctx, root, rev) {
		if k.Equal(pub) {
			if !isVerifierKey(name) {
				return "", nil, fmt.Errorf("lock: this machine's key is %s, not an fl- key; only a CI verifier key signs a lock", name)
			}
			return name, key, nil
		}
	}
	return "", nil, fmt.Errorf("lock: this machine's key %s is not declared at %s", pbwarranty.Fingerprint(pub), short(rev, 12))
}

// lockSeedCmd is the seed job (§4.1 step 1): rules 1–3 from git, then the signature over the tree.
func lockSeedCmd(ctx context.Context, root string, a lockArgs, output io.Writer) error {
	x, err := resolveCommit(ctx, root, a.commit)
	if err != nil {
		return err
	}
	base, err := lockBaseOf(ctx, root, a, true)
	if err != nil {
		return err
	}
	j := lockRulesGit(ctx, root, x, base)
	if j.Why != "" {
		return exitWith(exitNotEligible, "lock: %s is not eligible: %s", short(x, 12), j.Why)
	}
	name, key, err := lockSigner(ctx, root, j.Parent)
	if err != nil {
		return err
	}
	for _, l := range j.Locks {
		if !containsString(l.File.Verifiers, name) {
			return exitWith(exitNotEligible, "lock: behavior lock %s does not list %s as a verifier", l.Name, name)
		}
	}
	_, err = fmt.Fprintln(output, hex.EncodeToString(ed25519.Sign(key, lockSeedMessage(j.Tree, j.Locks))))
	return err
}

// lockSeedOf turns --seed, --seed-from or --try into the seed bytes.
func lockSeedOf(ctx context.Context, root string, a lockArgs) ([]byte, error) {
	switch {
	case a.try:
		return make([]byte, ed25519.SignatureSize), nil
	case a.seedFrom != "":
		data, err := os.ReadFile(a.seedFrom)
		if err != nil {
			data = headBlob(ctx, root, "HEAD", a.seedFrom)
		}
		var fields map[string]string
		if data == nil || json.Unmarshal(data, &fields) != nil {
			return nil, fmt.Errorf("lock: %s is not a LOCK record", a.seedFrom)
		}
		a.seed = fields["seed"]
	}
	seed, err := hex.DecodeString(a.seed)
	if err != nil || len(seed) != ed25519.SignatureSize {
		return nil, errors.New("lock: the seed is not a hex Ed25519 signature")
	}
	return seed, nil
}

// lockRunCmd is `lock run` (§2): every applying lock, or the named one, with the seed.
func lockRunCmd(ctx context.Context, root string, a lockArgs, output io.Writer) error {
	x, err := resolveCommit(ctx, root, a.commit)
	if err != nil {
		return err
	}
	seed, err := lockSeedOf(ctx, root, a)
	if err != nil {
		return err
	}
	tell := func(format string, args ...any) {
		if !a.asJSON {
			fmt.Fprintf(output, format+"\n", args...)
		}
	}
	if a.try {
		tell("lock: --try uses a seed of zeros; such a run can never be sealed")
	}
	base, err := lockBaseOf(ctx, root, a, false)
	if err != nil {
		return err
	}
	j := lockRulesGit(ctx, root, x, base)
	locks := j.Locks
	if a.name != "" || j.Why != "" {
		if j.Why != "" {
			tell("note: %s cannot be accepted by a lock: %s", short(x, 12), j.Why)
		}
		locks = nil
		if j.Parent != "" {
			for _, l := range locksFrom(ctx, root, base, j.Parent, x) {
				if a.name == "" && len(applyingLocks([]lockState{l}, j.Changed)) > 0 || l.Name == a.name {
					locks = append(locks, l)
				}
			}
		}
	}
	if len(locks) == 0 {
		return fmt.Errorf("lock: no behavior lock applies to %s", short(x, 12))
	}
	o := lockOutcome{Schema: lockOutcomeSchema, Commit: x, Tree: lockTreeDigest(ctx, root, x, locks), Seed: hex.EncodeToString(seed)}
	held := true
	for _, l := range locks {
		for _, line := range l.Ignored {
			tell("lock %s: agent edit to a frozen input ignored: %s", l.Name, printableUnit(line))
		}
		for _, p := range l.NotPart {
			tell("lock %s: not part of the lock: %s (agent-written; adopt it or commit it)", l.Name, printableUnit(p))
		}
		res, err := runLock(ctx, root, x, l, seed, tell)
		if err != nil {
			return err
		}
		held = held && res.Result == lockHeld
		o.Locks = append(o.Locks, res)
	}
	if a.out != "" {
		if err := writeJSONFile(a.out, o); err != nil {
			return err
		}
		tell("wrote %s", a.out)
	}
	if a.asJSON {
		raw, err := json.MarshalIndent(o, "", "  ")
		if err != nil {
			return err
		}
		if _, err := output.Write(append(raw, '\n')); err != nil {
			return err
		}
	}
	if !held && a.out == "" {
		return exitWith(1, "lock: not held")
	}
	return nil
}

// lockSealCmd is the seal job (§4.1 step 3): main's binary recomputes everything but the outcome, then
// signs the LOCK record and, when every lock held, one ACCEPTABLE verdict per intent and the gate.
func lockSealCmd(ctx context.Context, root string, ledger *store.Store, a lockArgs, output io.Writer) error {
	x, err := resolveCommit(ctx, root, a.commit)
	if err != nil {
		return err
	}
	head, err := resolveCommit(ctx, root, "HEAD")
	if err != nil {
		return err
	}
	base, err := lockBaseOf(ctx, root, a, true)
	if err != nil {
		return err
	}
	j := lockRules(ctx, root, ledger, x, base)
	if j.Why != "" {
		return exitWith(exitNotEligible, "lock: %s is not eligible: %s", short(x, 12), j.Why)
	}
	var o lockOutcome
	if err := readJSONStrict(a.from, &o); err != nil {
		return err
	}
	if o.Schema != lockOutcomeSchema || o.Commit != x || o.Tree != j.Tree || len(o.Locks) != len(j.Locks) {
		return fmt.Errorf("lock: the outcome %s is not this commit's: its commit, tree or locks differ", a.from)
	}
	for i, l := range j.Locks {
		r := o.Locks[i]
		if r.Name != l.Name || r.FrozenSHA256 != l.FrozenSHA || r.LockCommit != l.Commit || r.FloorPercent != l.File.FloorPercent {
			return fmt.Errorf("lock: the outcome's lock %s is not the lock at %s", printableUnit(r.Name), short(j.Parent, 12))
		}
		if r.Result != lockHeld && r.Result != lockFail && r.Result != lockWeak {
			return fmt.Errorf("lock: the outcome's result %q is not HELD, FAIL or WEAK", printableUnit(r.Result))
		}
		if why := lockResultProblem(r, l.File); why != "" {
			return fmt.Errorf("lock: the outcome's lock %s %s", l.Name, why)
		}
	}
	name, key, err := lockSigner(ctx, root, head)
	if err != nil {
		return err
	}
	if k := declaredKeys(ctx, root, j.Parent)[name]; k == nil || !k.Equal(key.Public().(ed25519.PublicKey)) {
		return fmt.Errorf("lock: %s is not declared with this key at %s", name, short(j.Parent, 12))
	}
	for _, l := range j.Locks {
		if !containsString(l.File.Verifiers, name) {
			return exitWith(exitNotEligible, "lock: behavior lock %s does not list %s as a verifier", l.Name, name)
		}
	}
	seed := ed25519.Sign(key, lockSeedMessage(j.Tree, j.Locks))
	if hex.EncodeToString(seed) != o.Seed {
		return fmt.Errorf("lock: the outcome was not run with this key's seed for %s", short(x, 12))
	}
	wf, err := lockWorkflow(j.Locks)
	if err != nil {
		return err
	}
	wfBlob := newLockTrust(ctx, root, base, j.Parent).blobAt(ctx, root, j.Parent, wf)
	if wfBlob == "" {
		return exitWith(exitNotEligible, "lock: the workflow %s has no person's version at %s", wf, short(j.Parent, 12))
	}
	if roles := (&signedRange{root: root, sigs: historySignatures(ctx, root, head)}).commitRoles(ctx, x, draftOwners(j.draft)); roles[name] != "" {
		return exitWith(exitNotIndependent, "lock: not independent: %s is %s of %s", name, roles[name], short(x, 12))
	}
	short12 := x[:12]
	files := map[string][]byte{}
	var order []string
	add := func(rel string, data []byte) {
		files[rel] = data
		order = append(order, rel)
	}
	for _, rel := range []string{lockRecordPath(x), "gates/ready-" + short12 + ".yaml"} {
		if headBlob(ctx, root, head, rel) != nil {
			return exitWith(exitNotEligible, "lock: %s already exists; a LOCK record is written once, and a new attempt is a new commit", rel)
		}
	}
	held := true
	for _, r := range o.Locks {
		held = held && r.Result == lockHeld
	}
	at := time.Now().UTC().Format(time.RFC3339)
	var targets []string
	for _, t := range j.Targets {
		targets = append(targets, t.key())
	}
	sample := ed25519.Sign(key, lockSampleMessage(lockAgents(ctx, root, head, x), targets, lockNames(j.Locks), j.Accepted))
	locksJSON, err := canonicalJSON(o.Locks)
	if err != nil {
		return err
	}
	runs, err := canonicalJSON(map[string]string{"seal": runID(a.runID)})
	if err != nil {
		return err
	}
	rec, err := signRecord(map[string]any{"schema": lockReviewSchema, "commit": x, "tree": j.Tree, "seed": o.Seed, "sample": hex.EncodeToString(sample), "locks": string(locksJSON), "runs": string(runs), "workflow": wf, "workflow_blob": wfBlob, "by": name, "at": at, "key": pbwarranty.Fingerprint(key.Public().(ed25519.PublicKey))}, key)
	if err != nil {
		return err
	}
	add(lockRecordPath(x), rec)
	if held {
		for i, verdict := range j.draft.Verdicts {
			obligations := []connectorreviews.ObligationOutcome{}
			for _, ob := range verdict.Obligations {
				evidence := append([]string{}, ob.EvidenceRefs...)
				sort.Strings(evidence)
				obligations = append(obligations, connectorreviews.ObligationOutcome{Source: ob.Source, RequirementID: ob.RequirementID, ArtifactSHA256: ob.ArtifactSHA256, ObligationID: ob.ObligationID, Outcome: "SATISFIED", EvidenceEventIDs: []string{}, EvidenceRefs: evidence})
			}
			sort.Slice(obligations, func(a, b int) bool { return outcomeKey(obligations[a]) < outcomeKey(obligations[b]) })
			requirements := append([]connectorintent.Reference{}, verdict.Requirements...)
			sort.Slice(requirements, func(a, b int) bool { return referenceSortKey(requirements[a]) < referenceSortKey(requirements[b]) })
			id := fmt.Sprintf("OV-%s-lock-%d", short12, i+1)
			path := verdictsDir + id + ".md"
			if headBlob(ctx, root, head, path) != nil {
				return exitWith(exitNotEligible, "lock: %s already exists", path)
			}
			data, err := sealArtifact(path, func(digest string) any {
				return connectorreviews.ObligationVerdict{Schema: "proofbound.obligation-verdict.v2", VerdictID: id, Status: "ACCEPTABLE", DeclaredReviewer: name, ReviewedCommit: x, ChangeIntent: verdict.ChangeIntent, Requirements: requirements, Obligations: obligations, Findings: []connectorreviews.Finding{}, ArtifactPath: path, ArtifactSHA256: digest}
			}, func(data []byte) error { _, err := connectorreviews.ParseObligationVerdict(path, data); return err }, x, name,
				"Accepted by behavior lock "+strings.Join(lockNames(j.Locks), ", ")+" (P13): every lock held on this commit; "+lockRecordPath(x)+" holds the run. A lock carries an earlier person's proof forward and never proves anything new. A person may override it on the Review bench.\n")
			if err != nil {
				return err
			}
			add(path, data)
			add(path+".sig", []byte(pbwarranty.SignArtifact(data, key)))
		}
		add("gates/ready-"+short12+".yaml", []byte(fmt.Sprintf(`{"schema":"proofbound.gate.v1","id":"ready-%s","description":"readiness of commit %s","expires":"2099-01-01","mode":"canary","rule":"intent-delivery-readiness","scope_commit":"%s"}`+"\n", short12, short12, x)))
	}
	if err := writeAllNew(root, files, order); err != nil {
		return err
	}
	for _, rel := range order {
		if _, err := fmt.Fprintf(output, "wrote %s\n", rel); err != nil {
			return err
		}
	}
	if !held {
		var why []string
		for _, r := range o.Locks {
			if r.Result != lockHeld {
				why = append(why, r.Name+" "+r.Result+": "+r.Reason)
			}
		}
		_, err = fmt.Fprintf(output, "recorded, not accepted: %s; commit the record (it is written once)\n", strings.Join(why, "; "))
		return err
	}
	_, err = fmt.Fprintf(output, "accepted by behavior lock %s: %s signed as %s; commit these records with the pull request\n", strings.Join(lockNames(j.Locks), ", "), short12, name)
	return err
}

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/kamisrini/proofbound/kernel/internal/store"
)

// Which changes may take the fast lane (P9 §3, CLI-INV-150). Every condition is a fact the
// repository and its records hold, recomputed here, never the verifier's word; the reason a unit is
// not eligible is one sentence.

// flUnit is what one fast-lane review judges: a claiming commit, or a fix-forward unit as auditUnits
// recovers it, with its commits oldest first, P (the oldest commit's parent) and its agents' keys.
type flUnit struct {
	Unit    reviewUnit
	Tip     string
	Commits []string
	P       string
	Agents  []string
}

// resolveFlUnit is the unit of commit arg at HEAD.
func resolveFlUnit(ctx context.Context, root, arg string) (flUnit, error) {
	sha, err := resolveCommit(ctx, root, arg)
	if err != nil {
		return flUnit{}, err
	}
	u := oneCommitUnit(ctx, root, sha)
	if cu, ok := auditUnits(ctx, root, "HEAD")[sha]; ok {
		u = cu
	}
	return flUnitOf(ctx, root, u), nil
}

// flUnitOf fills a unit's commits (oldest first, by topological order) and P.
func flUnitOf(ctx context.Context, root string, u reviewUnit) flUnit {
	f := flUnit{Unit: u, Tip: u.Commit, Commits: []string{u.Commit}}
	if u.covering() {
		f.Commits = append(append([]string{}, u.Covers...), u.Commit)
		order := map[string]int{}
		for i, c := range strings.Fields(gitOutput(ctx, root, "rev-list", "--reverse", "--topo-order", u.Commit)) {
			order[c] = i
		}
		sort.SliceStable(f.Commits, func(i, j int) bool { return order[f.Commits[i]] < order[f.Commits[j]] })
	}
	f.P = strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", f.Commits[0]+"^1"))
	return f
}

// flEligibility is one eligibility judgment: the reason ("" when eligible), the facts that held, and
// what the verify and seal steps build on.
type flEligibility struct {
	Reason string
	Facts  []string
	Lines  int
	Draft  draftFile
	Area   areaResult
	Policy *fastLanePolicy
	Lanes  *laneReport
	Tests  testsResult
	// Precedents are the standing precedents that stood in for a question (P10 §4.1), sorted by kind,
	// path and lines; their use index is set by the seal.
	Precedents []flPrecedentUse
	// Point and ledger are where the lanes were computed (S^1) and the store they read, for P12's
	// verifier_state.
	Point  string
	ledger *store.Store
}

// flPoints are the pinned points of §3.1: P (the unit's oldest commit's parent), B (the base the CI
// job ran against) and S (the commit that adds the FL record; at seal time, HEAD).
type flPoints struct{ P, B, S string }

// readyGateRE names the readiness gates reviews add: never a trust change when added (as C6).
var readyGateRE = regexp.MustCompile(`^gates/ready-[0-9a-f]{12}\.yaml$`)

// trustPath reports whether path is a trust input (§3.1): everything under .proofbound/, the CI
// workflows and gates/ (but a readiness gate a review adds), .claude/, every agent-instruction file
// (CLI-INV-83), and the change's declared area files.
func trustPath(path string, area map[string]bool) bool {
	switch {
	case readyGateRE.MatchString(path):
		return false
	case strings.HasPrefix(path, ".proofbound/"), strings.HasPrefix(path, ".github/workflows/"), strings.HasPrefix(path, "gates/"), strings.HasPrefix(path, ".claude/"):
		return true
	}
	return agentInstructionPath(path) || area[path]
}

// trustInputs maps every trust input at rev to its blob (mode and id), plus the readiness gates
// present there (whose later change or deletion is a trust change).
func trustInputs(ctx context.Context, root, rev string, area map[string]bool) (inputs, ready map[string]string) {
	inputs, ready = map[string]string{}, map[string]string{}
	for _, rec := range strings.Split(gitOutput(ctx, root, "ls-tree", "-r", "-z", "--full-tree", rev), "\x00") {
		meta, path, ok := strings.Cut(rec, "\t")
		f := strings.Fields(meta)
		if !ok || len(f) != 3 {
			continue
		}
		switch {
		case readyGateRE.MatchString(path):
			ready[path] = f[0] + " " + f[2]
		case strings.HasPrefix(path, precedentsDir):
			// P10 §4.1 (r2 L4): dropped from the P/B/S comparison and the person's-version check; only
			// the precedents a unit uses are pinned, by digest, and commitsTouching still refuses any
			// unit or B..S commit that touches the directory.
		case trustPath(path, area):
			inputs[path] = f[0] + " " + f[2]
		}
	}
	return inputs, ready
}

// trustDiff is the first trust input that differs between two maps ("" when identical); a path
// absent from both is identical (DEF-P9-SPEC-LOWS-001 L3).
func trustDiff(a, b map[string]string) string {
	for _, p := range sortedKeys(a) {
		if b[p] != a[p] {
			return p
		}
	}
	for _, p := range sortedKeys(b) {
		if _, ok := a[p]; !ok {
			return p
		}
	}
	return ""
}

// fastLanePersonBlobAt is the blob of path in a person's version at rev ("" when none: a person
// deleted it or none committed one) and the newest non-person commit passed over.
func fastLanePersonBlobAt(ctx context.Context, root, rev, path string) (blob, setter string) {
	sigs := historySignatures(ctx, root, rev)
	for _, c := range strings.Fields(gitOutput(ctx, root, "--literal-pathspecs", "log", "--format=%H", "--end-of-options", rev, "--", path)) {
		if notAPersonCommit(ctx, root, sigs, c) {
			if setter == "" {
				setter = c
			}
			continue
		}
		return strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", c+":"+path)), setter
	}
	return "", setter
}

// commitsTouching is the first commit of shas that changes a trust input, with the path.
func commitsTouching(ctx context.Context, root string, shas []string, area map[string]bool) (string, string) {
	for _, c := range shas {
		raw := gitOutput(ctx, root, "diff-tree", "-r", "-m", "--first-parent", "--no-commit-id", "--name-status", "--no-renames", "--root", "-z", c, "--")
		parts := strings.Split(raw, "\x00")
		for i := 0; i+1 < len(parts); i += 2 {
			status, path := parts[i], parts[i+1]
			if trustPath(path, area) || (readyGateRE.MatchString(path) && status != "A") {
				return c, path
			}
		}
	}
	return "", ""
}

// trustReason is §3.1 for a unit: "" when every trust input is byte-identical at P, B and S, is a
// person's version at S, the area was set by a person, and no commit of the unit or of B..S touches
// a trust input.
func trustReason(ctx context.Context, root string, u flUnit, pts flPoints) string {
	area := map[string]bool{}
	files := areaCandidates(ctx, root, pts.P, commitClaims(ctx, root, u.Tip))
	for _, f := range files {
		area[f] = true
	}
	// The area-setter guard, by the fast-lane rule (round 2 M-f): a person set it, not an agent.
	sigs := historySignatures(ctx, root, pts.S)
	for _, f := range files {
		last := strings.TrimSpace(gitOutput(ctx, root, "--literal-pathspecs", "log", "-1", "--format=%H", "--end-of-options", pts.S, "--", f))
		if len(last) == 40 && notAPersonCommit(ctx, root, sigs, last) {
			return fmt.Sprintf("its area %s was last changed by %s, a commit made by an agent; a person sets the area", f, short(last, 12))
		}
	}
	atP, readyP := trustInputs(ctx, root, pts.P, area)
	for _, pt := range []struct{ name, rev string }{{"B", pts.B}, {"S", pts.S}} {
		at, ready := trustInputs(ctx, root, pt.rev, area)
		if p := trustDiff(atP, at); p != "" {
			return fmt.Sprintf("trust input %s differs between P (%s) and %s (%s)", p, short(pts.P, 12), pt.name, short(pt.rev, 12))
		}
		for _, g := range sortedKeys(readyP) {
			if ready[g] != readyP[g] {
				return fmt.Sprintf("trust input %s differs between P (%s) and %s (%s)", g, short(pts.P, 12), pt.name, short(pt.rev, 12))
			}
		}
	}
	for _, p := range sortedKeys(atP) {
		blob, setter := fastLanePersonBlobAt(ctx, root, pts.S, p)
		_, want, _ := strings.Cut(atP[p], " ")
		if blob != want {
			who := "no person committed it"
			if setter != "" {
				who = "it was last changed by " + short(setter, 12) + ", a commit an agent made or an ag-/fl- key signed"
			}
			return fmt.Sprintf("trust input %s at S is not a person's version (%s)", p, who)
		}
	}
	var shas []string
	shas = append(shas, u.Commits...)
	if pts.B != "" {
		for _, c := range strings.Fields(gitOutput(ctx, root, "rev-list", "--reverse", pts.B+".."+pts.S)) {
			if !containsString(shas, c) {
				shas = append(shas, c)
			}
		}
	}
	if c, p := commitsTouching(ctx, root, shas, area); c != "" {
		return fmt.Sprintf("commit %s changes trust input %s", short(c, 12), p)
	}
	return ""
}

// laneOfCommit is the ag- key that makes commit c an agent's for the fast lane: signed by a key the
// policy lists as an agent, and naming a coding agent (CLI-INV-149). "" otherwise, with why.
func laneOfCommit(ctx context.Context, root string, rep *laneReport, c string) (string, string) {
	sig := rep.sigs[c]
	switch {
	case sig[0] != sigVerified:
		return "", fmt.Sprintf("commit %s is not signed by a declared agent key (%s)", short(c, 12), sig[0])
	case !isAgentKey(sig[1]) || rep.lane(sig[1]) == nil:
		return "", fmt.Sprintf("commit %s is signed by %s, which is not an agent key the policy lists", short(c, 12), sig[1])
	case !commitHasAgent(ctx, root, c):
		return "", fmt.Sprintf("commit %s is signed by %s but names no coding agent", short(c, 12), sig[1])
	}
	return sig[1], ""
}

// flEnv is what an eligibility judgment reads besides git.
type flEnv struct {
	root     string
	ledger   *store.Store
	promises promisesAt
	// tests is the sweep's outcome (verify, seal) or the TESTS record's (check).
	tests testsResult
}

// owners are the record's spec owners for the lanes' earning rule (code review M2); none without one.
func (env flEnv) owners(ctx context.Context) []ownersOf {
	if env.ledger == nil {
		return nil
	}
	return []ownersOf{ownersOf(ledgerOwners(ctx, env.ledger))}
}

// fastLaneEligible is §3 for unit u at the pinned points: the lanes (computed at the lane point, S's
// first parent once S exists, else S), the trust inputs, and the evidence of §3.2.
func fastLaneEligible(ctx context.Context, env flEnv, u flUnit, pts flPoints, lanePoint string) flEligibility {
	root := env.root
	e := flEligibility{Tests: env.tests}
	fail := func(format string, a ...any) flEligibility {
		e.Reason = fmt.Sprintf(format, a...)
		return e
	}
	if len(u.P) != 40 {
		return fail("the unit's oldest commit has no parent")
	}
	policy, found, err := fastLanePolicyAt(ctx, root, pts.S)
	switch {
	case !found:
		return fail("the fast lane is off: no person committed %s", fastLanePath)
	case err != nil:
		return fail("every lane is closed: %v", err)
	}
	e.Policy = &policy
	e.Lanes = computeLanes(ctx, root, lanePoint, env.promises, env.owners(ctx)...)
	e.Point, e.ledger = lanePoint, env.ledger
	agents := map[string]bool{}
	for _, c := range u.Commits {
		k, why := laneOfCommit(ctx, root, e.Lanes, c)
		if k == "" {
			return fail("%s; it goes to a person", why)
		}
		agents[k] = true
	}
	u.Agents = sortedKeys(agents)
	for _, k := range u.Agents {
		l := e.Lanes.lane(k)
		if l.State != laneOpen {
			return fail("%s's lane is %s", k, l.Why)
		}
		e.Facts = append(e.Facts, fmt.Sprintf("%s's lane is open (%d kept person reviews)", k, l.Kept))
	}
	if why := trustReason(ctx, root, u, pts); why != "" {
		return fail("%s", why)
	}
	e.Facts = append(e.Facts, "every trust input is a person's version, the same at P, B and S")
	// 1. Tests can fail (C11), every part caught.
	cfg, foundCfg, cfgErr := readTestsConfig(ctx, root, u.P)
	switch {
	case !foundCfg:
		return fail("%s does not exist at P (%s): C11 cannot run", testsConfigPath, short(u.P, 12))
	case cfgErr != nil:
		return fail("%v", cfgErr)
	}
	units, _, err := unitTestsUnits(ctx, root, u.Unit, cfg)
	if err != nil {
		return fail("%v", err)
	}
	t := env.tests
	pj := newPrecJudge(ctx, env, u, pts)
	switch {
	case !t.Declared || t.Invalid != "" || t.Run != cfg.Run:
		return fail("the sweep did not run the declared tests (%s)", printableUnit(cfg.Run))
	case t.Baseline != testsPass:
		return fail("the tests do not pass at the unit (%s)", t.Baseline)
	case len(units) == 0:
		return fail("the change has no code part for the tests to check")
	case len(units) > testsMaxHunks:
		return fail("the change has %d code parts, over the %d the sweep undoes one by one", len(units), testsMaxHunks)
	case t.Whole != testsCaught:
		return fail("the tests did not catch the whole change undone (%s)", t.Whole)
	case len(t.Hunks) != len(units):
		return fail("the sweep's parts do not match the unit's (%d, not %d)", len(t.Hunks), len(units))
	}
	coveredParts, coveredLines, caughtOther := 0, 0, false
	var uses []flPrecedentUse
	for i, h := range t.Hunks {
		if h.Path != units[i].Path || h.Lines != units[i].Lines {
			return fail("the sweep's parts do not match the unit's (%s %s)", printableUnit(h.Path), h.Lines)
		}
		if h.Result == testsCaught {
			caughtOther = true
			continue
		}
		// P10 §4.1 item 2: a `not caught` part a live untested precedent covers no longer fails;
		// `not run`, `undo failed` and a part past the 20th never match.
		why := ""
		if h.Result == testsNotCaught && i < testsMaxHunks {
			use, w := pj.standIn(ctx, precedentUntested, h.Path, h.Lines)
			if use != nil {
				uses = append(uses, *use)
				coveredParts++
				coveredLines += use.changed
				continue
			}
			why = w
		}
		if why != "" {
			return fail("a part is %s by the tests: %s %s; %s", h.Result, printableUnit(h.Path), h.Lines, why)
		}
		return fail("a part is %s by the tests: %s %s", h.Result, printableUnit(h.Path), h.Lines)
	}
	switch {
	case coveredParts > 0 && !caughtOther:
		return fail("every part the tests do not catch is covered by a precedent, and no other part is caught: at least one part not covered by a precedent must be caught")
	case coveredLines > precedentMaxCovered:
		return fail("untested precedents cover %d changed lines of this unit, over the %d a unit may have covered", coveredLines, precedentMaxCovered)
	}
	if coveredParts > 0 {
		e.Facts = append(e.Facts, fmt.Sprintf("the tests catch the whole change undone and each of %d part(s); %d part(s) (%d changed lines) are covered by standing precedents", len(units)-coveredParts, coveredParts, coveredLines))
	} else {
		e.Facts = append(e.Facts, fmt.Sprintf("the tests catch each of %d part(s) and the whole change undone", len(units)))
	}
	// 2. Inside its area (C10).
	area, err := unitArea(ctx, root, u.Unit)
	if err != nil {
		return fail("%v", err)
	}
	e.Area = area
	switch {
	case area.Invalid != "":
		return fail("%s", area.Invalid)
	case area.offHunks() > 0:
		return fail("it changes %s, %s; an off-limits file always goes to a person", printableUnit(area.Hunks[0].Path), printableUnit(area.Hunks[0].Off))
	case !area.Declared:
		return fail("its spec declares no area (%s)", areaFileName)
	}
	// P10 §4.1 item 1: an out-of-area hunk a live area precedent covers no longer fails.
	var outside []areaHunk
	areaWhy := ""
	areaCovered := 0
	for _, h := range area.Hunks {
		if use, why := pj.standIn(ctx, precedentArea, h.Path, h.Lines); use != nil {
			uses = append(uses, *use)
			areaCovered++
			continue
		} else if areaWhy == "" {
			areaWhy = why
		}
		outside = append(outside, h)
	}
	if len(outside) > 0 {
		if areaWhy != "" {
			return fail("it changes %d line range(s) outside its area, first %s %s; %s", len(outside), printableUnit(outside[0].Path), outside[0].Lines, areaWhy)
		}
		return fail("it changes %d line range(s) outside its area, first %s %s", len(outside), printableUnit(outside[0].Path), outside[0].Lines)
	}
	if areaCovered > 0 {
		e.Facts = append(e.Facts, fmt.Sprintf("every line is inside its area but %d line range(s) covered by standing precedents", areaCovered))
	} else {
		e.Facts = append(e.Facts, "every line is inside its area")
	}
	sortUses(uses)
	for _, use := range uses {
		e.Facts = append(e.Facts, fmt.Sprintf("standing precedent %s (%s) stands in for %s %s; it %s, set from %s", precedentReason(use.ID, use.Digest)[len("precedent "):], use.Kind, printableUnit(use.Path), use.Lines, precedentReach, short(use.from, 12)))
	}
	e.Precedents = uses
	// 3. Small and plain.
	if why := plainReason(ctx, root, u, cfg, policy.MaxLines, &e.Lines); why != "" {
		return fail("%s", why)
	}
	e.Facts = append(e.Facts, fmt.Sprintf("%d changed lines (at most %d), no binary, mode change, symlink, submodule, deletion or removed test line", e.Lines, policy.MaxLines))
	// 4. Every promise is clear (a counting VERIFIABLE review, a person's or carried).
	if env.ledger == nil {
		return fail("no record to read the promises from")
	}
	d, err := ledgerDraft(ctx, env.ledger, u.Tip)
	if err != nil {
		return fail("%v", err)
	}
	var covers []string
	if u.Unit.covering() {
		covers = u.Unit.Covers
	}
	carried, err := carriedClarity(ctx, root, env.ledger, u.Tip, u.P, covers)
	if err != nil {
		return fail("the clarity reviews cannot be checked: %v", err)
	}
	d = withClarityCarry(d, u.P, carried)
	if len(d.Reviews) > 0 {
		return fail("the words of %s have no counting clarity review; a person reviews them first (the verifier never judges clarity)", printableUnit(d.Reviews[0].Requirement.RecordID))
	}
	d.OutOfArea = areaDraft(area)
	tests := t
	d.Tests = &tests
	e.Draft = d
	e.Facts = append(e.Facts, "every promise's words already have a counting clarity review")
	return e
}

// plainReason is §3.2 item 3: lines are added plus removed from `git diff --numstat --no-renames P
// <tip>`, tests included, at most max; no binary, mode change, symlink, submodule or deleted file; no
// removed line outside the code parts the sweep covered (tests may grow, never shrink).
func plainReason(ctx context.Context, root string, u flUnit, cfg testsConfig, max int, lines *int) string {
	raw := gitOutput(ctx, root, "diff", "--raw", "--no-abbrev", "--no-renames", "-z", u.P, u.Tip, "--")
	parts := strings.Split(raw, "\x00")
	for i := 0; i+1 < len(parts); i += 2 {
		meta, path := strings.TrimLeft(parts[i], "\n"), parts[i+1]
		f := strings.Fields(strings.TrimPrefix(meta, ":"))
		if len(f) < 5 {
			continue
		}
		oldMode, newMode, status := f[0], f[1], f[4]
		switch {
		case strings.HasPrefix(status, "D"):
			return "it deletes " + printableUnit(path)
		case newMode == "120000" || oldMode == "120000":
			return "it changes a symlink, " + printableUnit(path)
		case newMode == "160000" || oldMode == "160000":
			return "it changes a submodule, " + printableUnit(path)
		case oldMode != "000000" && oldMode != newMode:
			return "it changes the mode of " + printableUnit(path)
		}
	}
	total := 0
	for _, rec := range strings.Split(gitOutput(ctx, root, "diff", "--numstat", "--no-renames", "-z", u.P, u.Tip, "--"), "\x00") {
		f := strings.SplitN(strings.TrimLeft(rec, "\n"), "\t", 3)
		if len(f) != 3 {
			continue
		}
		if f[0] == "-" || f[1] == "-" {
			return "it changes a binary file, " + printableUnit(f[2])
		}
		add, _ := strconv.Atoi(f[0])
		del, _ := strconv.Atoi(f[1])
		total += add + del
		if del > 0 && (housekeepingPath(f[2]) || agentInstructionPath(f[2]) || inArea(cfg.Paths, f[2])) {
			return fmt.Sprintf("it removes %d line(s) from %s, which the sweep does not cover (tests may grow, never shrink, in the fast lane)", del, printableUnit(f[2]))
		}
	}
	*lines = total
	if total > max {
		return fmt.Sprintf("it changes %d lines, over max_changed_lines %d", total, max)
	}
	return ""
}

// fastLaneIndependence is §4.2's rule (CLI-INV-152): the verifier key is none of the unit's roles,
// its family differs from every unit agent's declared family. The session rule is checked on the reply.
func fastLaneIndependence(ctx context.Context, root string, rep *laneReport, policy *fastLanePolicy, u flUnit, owners []string, verifier flVerifier) string {
	for _, c := range u.Commits {
		roles := (&signedRange{root: root, sigs: rep.sigs}).commitRoles(ctx, c, owners)
		if role, ok := roles[verifier.Key]; ok {
			return fmt.Sprintf("the verifier %s is %s of %s", verifier.Key, rolePhrase(role), short(c, 12))
		}
	}
	for _, a := range u.Agents {
		if fam := policy.agentFamily(a); fam == verifier.ModelFamily {
			return fmt.Sprintf("the verifier %s is of the same model family (%s) as the agent %s", verifier.Key, fam, a)
		}
	}
	return ""
}

// unitSessions are the agent session ids the unit's provenance names: its PROV record at HEAD, when
// present (read as data, whoever signed it), and the session logs this machine holds.
func unitSessions(ctx context.Context, root string, u flUnit) map[string]bool {
	out := map[string]bool{}
	if prov, err := unitProvenance(ctx, root, u.Unit, false); err == nil {
		for _, f := range prov.Files {
			for _, s := range f.Sessions {
				out[s.Session] = true
			}
		}
	}
	if data := headBlob(ctx, root, "HEAD", provRecordPath(u.Tip)); data != nil {
		var fields map[string]any
		if json.Unmarshal(data, &fields) == nil {
			if files, ok := fields["files"].(string); ok {
				var fs []provFile
				if json.Unmarshal([]byte(files), &fs) == nil {
					for _, f := range fs {
						for _, s := range f.Sessions {
							out[s.Session] = true
						}
					}
				}
			}
		}
	}
	return out
}

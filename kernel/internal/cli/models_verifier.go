package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/kamisrini/proofbound/kernel/internal/store"
)

// The verifier side of P12 (§4, CLI-INV-179): a seal's verifier_state, computed at its S^1 from the
// verifier's earlier counting seals there (judged in the history mode, so never recursively), and the
// selection the signed field forces.

const (
	verifierStrict  = "strict"
	verifierForced  = "probation:forced"
	verifierNormal  = "normal"
	probationPrefix = "probation:"
)

type verifierStateResult struct {
	state   string
	cleared []string
}

var verifierStateMemo = struct {
	sync.Mutex
	m map[string]verifierStateResult
}{m: map[string]verifierStateResult{}}

// verifierStateAt is the verifier_state of a new seal by verifier reporting ids, at point (its S^1),
// under policy (the person's version there). Per ID, a verifier's ID is cleared when the latest
// earn_after independent person checks of its in-scope seals carrying it, under its current family,
// all agree; seals before the first opt-in clear their IDs (legacy). No cleared ID: strict. An
// uncleared ID: probation, forced for the first 2 seals carrying it or while sample_percent is 0,
// else at the doubled threshold. Otherwise normal.
func verifierStateAt(ctx context.Context, root string, ledger *store.Store, point, verifier string, ids []string, policy *fastLanePolicy) string {
	st, _ := verifierStateCleared(ctx, root, ledger, point, verifier, ids, policy)
	return st
}

// verifierStateCleared is verifierStateAt with the verifier's cleared IDs, sorted.
func verifierStateCleared(ctx context.Context, root string, ledger *store.Store, point, verifier string, ids []string, policy *fastLanePolicy) (string, []string) {
	v := policy.verifier(verifier)
	if v == nil {
		return verifierStrict, nil
	}
	key := fmt.Sprintf("%s\x00%s\x00%s\x00%s\x00%s\x00%d\x00%d\x00%p", root, point, verifier, strings.Join(ids, ","), v.ModelFamily, policy.EarnAfter, policy.SamplePercent, ledger)
	verifierStateMemo.Lock()
	if r, ok := verifierStateMemo.m[key]; ok {
		verifierStateMemo.Unlock()
		return r.state, r.cleared
	}
	verifierStateMemo.Unlock()
	st, cleared := verifierStateCompute(ctx, root, ledger, point, verifier, ids, policy, v.ModelFamily)
	verifierStateMemo.Lock()
	if len(verifierStateMemo.m) > 1024 {
		verifierStateMemo.m = map[string]verifierStateResult{}
	}
	verifierStateMemo.m[key] = verifierStateResult{st, cleared}
	verifierStateMemo.Unlock()
	return st, cleared
}

// verifierHistoryJudged counts the seals the history judges, for the linear-cost test (§9 test 12).
var verifierHistoryJudged = func(string) {}

func verifierStateCompute(ctx context.Context, root string, ledger *store.Store, point, verifier string, ids []string, policy *fastLanePolicy, family string) (string, []string) {
	// The history mode (r2 M8): earlier seals are judged without recomputing their own use indexes,
	// probation or verifier_state.
	s := &signedRange{root: root, head: point, headKeys: declaredKeys(ctx, root, point), ledger: ledger, noUseIndex: true}
	_, seals := s.sealedUnits(ctx)
	lanes := computeLanes(ctx, root, point, nil)
	scope := lanes.scope
	if scope == nil {
		scope = newModelScope(ctx, root, point, historySignatures(ctx, root, point), historyPositions(ctx, root, point))
	}
	cleared := map[string]bool{}
	checks := map[string][]verifierCheck{}
	carry := map[string]int{}
	// A person's change of the family discards every earlier clearing (code round M1): only seals that
	// landed in the newest run declaring this family count, so B and back to A starts strict again.
	runStart := -1
	if since := scope.verifierFamilySince(verifier, family); since != "" {
		if o, ok := scope.pos[since]; ok {
			runStart = o.Pos
		}
	}
	for _, sealedIn := range sortedKeys(seals) {
		x := seals[sealedIn]
		fields, _, err := flRecordAt(ctx, root, point, x)
		if err != nil || fields["by"] != verifier || fields["family"] != family {
			continue
		}
		if o, ok := scope.pos[sealedIn]; !ok || o.Pos < runStart {
			continue
		}
		sids := verifierModelIDs(fields["model"])
		switch scope.sealScope(sealedIn) {
		case scopeBefore:
			for _, id := range sids {
				cleared[id] = true
			}
		case scopeIn:
			for _, id := range sids {
				carry[id]++
				for _, pv := range lanes.indep[x] {
					checks[id] = append(checks[id], verifierCheck{landed: pv.Landed, agrees: pv.Status == "ACCEPTABLE"})
				}
			}
		}
	}
	for id, cs := range checks {
		if idCleared(cs, policy.EarnAfter) {
			cleared[id] = true
		}
	}
	return verifierDecide(cleared, carry, ids, policy.SamplePercent)
}

// verifierCheck is one independent person check of a verifier's seal: when it landed and whether it
// agreed.
type verifierCheck struct {
	landed laneOrder
	agrees bool
}

// idCleared is §4's per-ID clearing: the latest earnAfter checks all agree, so one disagreement keeps
// the ID until earnAfter fresh agreeing checks land after it.
func idCleared(cs []verifierCheck, earnAfter int) bool {
	cs = append([]verifierCheck{}, cs...)
	sort.SliceStable(cs, func(i, j int) bool { return cs[j].landed.after(cs[i].landed) })
	if earnAfter < 1 || len(cs) < earnAfter {
		return false
	}
	for _, c := range cs[len(cs)-earnAfter:] {
		if !c.agrees {
			return false
		}
	}
	return true
}

// verifierDecide is §4's state for a seal reporting ids: strict with no cleared ID; normal when every
// ID is cleared; else probation, forced while an uncleared ID is carried by fewer than 2 earlier
// in-scope seals or while samplePercent is 0, otherwise at the doubled threshold.
func verifierDecide(cleared map[string]bool, carry map[string]int, ids []string, samplePercent int) (string, []string) {
	if len(cleared) == 0 {
		return verifierStrict, nil
	}
	clearedIDs := sortedKeys(cleared)
	forced, uncleared := false, false
	for _, id := range ids {
		if !cleared[id] {
			uncleared = true
			forced = forced || carry[id] < modelClears
		}
	}
	switch {
	case !uncleared:
		return verifierNormal, clearedIDs
	case forced || samplePercent == 0:
		return verifierForced, clearedIDs
	}
	return probationPrefix + strconv.Itoa(precedentThreshold(samplePercent)), clearedIDs
}

// verifierLine is one verifier's model standing at a point for `report agents` (CLI-INV-180): its
// latest seal's model, the state a seal reporting that model would get, and its cleared IDs.
type verifierLine struct {
	Key     string   `json:"key"`
	Family  string   `json:"family"`
	Model   string   `json:"model,omitempty"`
	State   string   `json:"verifier_state"`
	Cleared []string `json:"cleared"`
}

// verifierLines are the policy's verifiers at point under model checks; nil when they are off.
func verifierLines(ctx context.Context, root string, ledger *store.Store, point string, lanes *laneReport) []verifierLine {
	policy, found, err := fastLanePolicyAt(ctx, root, point)
	if !found || err != nil || !policy.ModelRequired {
		return nil
	}
	latest := map[string]laneSeal{}
	for _, s := range laneSeals(lanes) {
		if o, ok := latest[s.Verifier]; !ok || s.order.after(o.order) {
			latest[s.Verifier] = s
		}
	}
	out := []verifierLine{}
	for _, v := range policy.Verifiers {
		model := latest[v.Key].Model
		st, cleared := verifierStateCleared(ctx, root, ledger, point, v.Key, verifierModelIDs(model), &policy)
		if cleared == nil {
			cleared = []string{}
		}
		out = append(out, verifierLine{Key: v.Key, Family: v.ModelFamily, Model: model, State: st, Cleared: cleared})
	}
	return out
}

// verifierModelProblem is the reply and seal rule for a verifier's reported model (§1.4): in scope,
// a known model of its declared family through the policy's table (an alias or an unmatched ID is a
// decline); out of scope, P9's rule exactly.
func verifierModelProblem(p *fastLanePolicy, model, family string) string {
	if p != nil && p.ModelRequired {
		m := modelOf(model, p.modelTable(), false)
		switch {
		case m.State != modelKnown:
			return fmt.Sprintf("it reported model %q, which %s", printableUnit(model), strings.TrimPrefix(m.Why, "declares "))
		case m.Family != family:
			return fmt.Sprintf("it reported model %q, which is not of the declared family %s", printableUnit(model), family)
		}
		return ""
	}
	if modelFamilyOf(model) != family {
		return fmt.Sprintf("it reported model %q, which is not of the declared family %s", printableUnit(model), family)
	}
	return ""
}

// p12SealProblem is §3.3's and §4's rule for one seal at check (CLI-INV-178, CLI-INV-179): out of
// scope it carries neither field; in scope both are present and, unless judging in the history mode,
// equal what its S^1 gives.
func (s *signedRange) p12SealProblem(ctx context.Context, x string, fields map[string]string, lanePoint string, e flEligibility, u flUnit) string {
	rel := fastLaneRecordPath(x)
	_, hasP := fields["probation"]
	_, hasV := fields["verifier_state"]
	if !e.Policy.ModelRequired {
		if hasP || hasV {
			return rel + " carries model fields, but model checks were off at its seal"
		}
		return ""
	}
	if !hasP || !hasV {
		return rel + " lacks its probation or verifier_state, which model checks require at its seal"
	}
	if s.noUseIndex {
		return ""
	}
	if want := probationField(e.Lanes, u); fields["probation"] != want {
		return fmt.Sprintf("%s says probation %s, but at its seal it is %s", rel, printableUnit(fields["probation"]), want)
	}
	want := verifierStateAt(ctx, s.root, s.ledger, lanePoint, fields["by"], verifierModelIDs(fields["model"]), e.Policy)
	if fields["verifier_state"] != want {
		return fmt.Sprintf("%s says verifier_state %s, but at its seal it is %s", rel, printableUnit(fields["verifier_state"]), want)
	}
	return ""
}

// p12Selected is the selection P12's signed fields force (§3.3, §4): nil when forced or selected at
// the written threshold, errNotSelected when they select nothing, another error when the sample does
// not verify.
func p12Selected(fields map[string]string, pub []byte, base error) error {
	if base == nil || !errors.Is(base, errNotSelected) {
		return base
	}
	if probationForced(fields["probation"]) {
		return nil
	}
	vs := fields["verifier_state"]
	switch {
	case vs == verifierStrict || vs == verifierForced:
		return nil
	case strings.HasPrefix(vs, probationPrefix):
		bp, err := strconv.Atoi(strings.TrimPrefix(vs, probationPrefix))
		if err != nil || bp < 0 || bp > 10000 {
			return fmt.Errorf("the fast-lane record's verifier_state %q is unreadable", printableUnit(vs))
		}
		return sampleSelectedFieldsBP(fields, pub, bp)
	}
	return base
}

// laneModelWords is a lane's model line (§5): its declared model and pending IDs, or why the model
// is not checked; "" when the lane has no model history.
func laneModelWords(l agentLane) string {
	switch l.ModelState {
	case "":
		return ""
	case scopeBefore:
		return "model: before declarations (model checks not yet on)"
	case scopeOff:
		return "model: model checks off since " + short(l.ModelOffAt, 12)
	}
	w := "model: " + printableUnit(l.Model)
	if l.Model == "" {
		w = "model: none declared"
	}
	if l.ModelState == modelUnknown {
		w += ", unknown"
	} else if l.ModelSource != "" {
		w += ", " + l.ModelSource
	}
	var ps []string
	for _, p := range l.Pending {
		ps = append(ps, fmt.Sprintf("%s (%d of %d changes)", p.ID, p.Checks, modelClears))
	}
	if len(ps) > 0 {
		w += "; pending: " + strings.Join(ps, ", ")
	}
	return w
}

// verifierWords is a verifier line's state in words (§5).
func verifierWords(v verifierLine) string {
	w := "model " + printableUnit(v.Model)
	if v.Model == "" {
		w = "no seal yet"
	}
	switch {
	case v.State == verifierStrict:
		w += "; strict: every seal is a spot check until a model ID is cleared"
	case v.State == verifierForced:
		w += "; probation: its seals are spot checks"
	case strings.HasPrefix(v.State, probationPrefix):
		w += "; probation: spot checks at twice the share"
	default:
		w += "; normal"
	}
	if len(v.Cleared) > 0 {
		w += "; cleared: " + strings.Join(v.Cleared, ", ")
	}
	return w
}

// spotCheckWhy is Now's reason for a spot check P12 forced (§5): " (new model: <agent> on <id>)"
// for a probation field, " (new verifier <key>)" for a strict seal; "" otherwise.
func spotCheckWhy(s laneSeal) string {
	var ps []flProbation
	if json.Unmarshal([]byte(s.Probation), &ps) == nil && len(ps) > 0 && len(ps[0].IDs) > 0 {
		return " (new model: " + printableUnit(ps[0].Agent) + " on " + printableUnit(ps[0].IDs[0]) + ")"
	}
	if s.VerifierState == verifierStrict {
		return " (new verifier " + printableUnit(s.Verifier) + ")"
	}
	return ""
}

// prefixed is w after sep, or "" when w is.
func prefixed(sep, w string) string {
	if w == "" {
		return ""
	}
	return sep + w
}

// benchModels are a fast-lane unit's bench words (§5): each agent commit's declared model, and the
// seal's verifier state in words ("" out of scope).
func benchModels(rep *laneReport, s laneSeal) ([]string, string) {
	var out []string
	for _, c := range s.Commits {
		if e := rep.models[c]; e != nil && e.Info.Raw != "" {
			out = append(out, fmt.Sprintf("%s %s: model %s, declared", printableUnit(e.Key), short(c, 12), printableUnit(e.Info.Raw)))
		}
	}
	vs := ""
	switch {
	case s.VerifierState == verifierStrict:
		vs = "strict (new verifier)"
	case s.VerifierState == verifierForced || strings.HasPrefix(s.VerifierState, probationPrefix):
		vs = "on probation (new model)"
	case s.VerifierState == verifierNormal:
		vs = "normal"
	}
	if w := spotCheckWhy(s); w != "" && s.Selected {
		vs += "; spot check" + w
	}
	return out, vs
}

// declaredModelNotes are the person review page's model lines for a commit (§5): its Model:,
// Model-Config: and Model-Attestation: trailers, said to be declared and not checked by Proofbound.
func declaredModelNotes(ctx context.Context, root, sha string) []string {
	value, n, config, attestation := modelTrailer(gitOutput(ctx, root, "log", "-1", "--format=%B", "--end-of-options", sha))
	var out []string
	if n > 0 {
		out = append(out, "Declared model: "+printableUnit(value)+" (from the commit's Model: trailer; a declaration, not a check)")
	}
	if config != "" {
		out = append(out, "Model-Config: "+printableUnit(config)+" (recorded only)")
	}
	if attestation != "" {
		out = append(out, "Model-Attestation: "+printableUnit(attestation)+" (recorded only)")
	}
	return out
}

// historyMemo holds history-mode judgments across points (r2 M8, §6). A seal judged without the
// range rule, its use indexes, probation or verifier_state reads, at the judging point, only: the FL
// record's bytes and the commit that added it (sealedIn), the bytes of every record it cites, the
// verifier's declared key, and the unit FIXFWD records make of it. historyKey holds all of them
// (code round M2), so a point where any differs is judged afresh.
var historyMemo = struct {
	sync.Mutex
	m map[string]string
}{m: map[string]string{}}

func (s *signedRange) historyKey(ctx context.Context, x, verifier string) string {
	rel := fastLaneRecordPath(x)
	data := headBlob(ctx, s.root, s.head, rel)
	var b strings.Builder
	fmt.Fprintf(&b, "%s\x00%s\x00%s\x00%s\x00%p\x00%s", s.root, x, verifier, s.base, s.ledger, sha256Hex(data))
	if k := s.headKeys[verifier]; k != nil {
		fmt.Fprintf(&b, "\x00%x", []byte(k))
	}
	b.WriteString("\x00" + strings.TrimSpace(firstLine(gitOutput(ctx, s.root, "log", "--diff-filter=A", "--format=%H", s.head, "--", rel))))
	var rec struct {
		Records string `json:"records"`
	}
	var records map[string]string
	if json.Unmarshal(data, &rec) == nil && json.Unmarshal([]byte(rec.Records), &records) == nil {
		for _, r := range sortedKeys(records) {
			b.WriteString("\x00" + r + "=" + sha256Hex(headBlob(ctx, s.root, s.head, r)))
		}
	}
	if cu, ok := auditUnits(ctx, s.root, s.head)[x]; ok {
		raw, _ := json.Marshal(cu)
		b.WriteString("\x00unit=" + string(raw))
	}
	return b.String()
}

// historyJudged is judgeSealOnce without the range rule, memoized across points in the history mode.
func (s *signedRange) historyJudged(ctx context.Context, x, verifier string) string {
	if !s.noUseIndex {
		return s.judgeSealOnce(ctx, x, verifier, false)
	}
	key := s.historyKey(ctx, x, verifier)
	historyMemo.Lock()
	if why, ok := historyMemo.m[key]; ok {
		historyMemo.Unlock()
		return why
	}
	historyMemo.Unlock()
	verifierHistoryJudged(x)
	why := s.judgeSealOnce(ctx, x, verifier, false)
	historyMemo.Lock()
	if len(historyMemo.m) > 4096 {
		historyMemo.m = map[string]string{}
	}
	historyMemo.m[key] = why
	historyMemo.Unlock()
	return why
}

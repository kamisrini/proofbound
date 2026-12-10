package cli

import (
	"context"
	"crypto/ed25519"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"

	connectorreviews "github.com/kamisrini/proofbound/kernel/internal/connector/reviews"
	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// An agent's lane (P9 §2, CLI-INV-149): computed from the repository at a point, never stored, so
// nobody can set it. A lane belongs to an ag- key the policy lists; it opens on the latest earn_after
// counting person verdicts on that agent's commits being kept, closes on any of five events, pauses at
// two unchecked spot checks, and reopens only on fresh verdicts.

const (
	laneOpen   = "open"
	lanePaused = "paused"
	laneClosed = "closed"
)

// Closing event kinds (§2's five, plus a rejected line or part, which is event 1's).
const (
	closeNeedsWork = "needs-work"
	closeOverride  = "override"
	closeSpotCheck = "spot-check"
	closeCodeSince = "code-changed"
	closeRevert    = "revert"
	// closeProduction is P11's closing event 6: a live attribution on one of the agent's commits.
	closeProduction = "production"
	// closeModel is P12's closing event 7: an in-scope commit declares an unknown or foreign model.
	closeModel = "model"
)

// laneOrder orders reviews and events (round 1 M6): by the position, in first-parent history, of the
// commit the review judges (or the event concerns), ties broken by when it first appeared.
type laneOrder struct{ Pos, Seq int }

func (a laneOrder) after(b laneOrder) bool { return a.Pos > b.Pos || a.Pos == b.Pos && a.Seq > b.Seq }

// laneEvent is one closing event, named in the reason and dated by the commit that brought it in.
type laneEvent struct {
	Kind    string    `json:"kind"`
	Commit  string    `json:"commit"`  // the commit that brought it into history
	Subject string    `json:"subject"` // the agent's commit it is about
	Words   string    `json:"words"`
	Order   laneOrder `json:"-"`
	// Landed is the order of the commit that brought it in: what "after the seal" compares (§5).
	Landed laneOrder `json:"-"`
	// noFlag marks a person's re-declaration of the key's family (P12 §3.1): it resets the lane but
	// never flags earlier seals.
	noFlag bool
}

// laneVerdict is one counting person verdict on one of the agent's commits (the earning rule).
type laneVerdict struct {
	Reviewed, Status, Reviewer, Path, Dated string
	Order                                   laneOrder
	// Landed is the order of the commit that brought the verdict in (code review H3).
	Landed laneOrder
}

// laneSeal is one fast-lane seal of the agent's commits, from an FL record at the point.
type laneSeal struct {
	Commit   string   `json:"commit"`
	Commits  []string `json:"commits"`
	S        string   `json:"sealed_in"`
	Verifier string   `json:"verifier"`
	Family   string   `json:"family"`
	Model    string   `json:"model"`
	Selected bool     `json:"spot_check"`
	Checked  bool     `json:"checked"`
	Agreed   bool     `json:"agreed"`
	Flagged  bool     `json:"sealed_by_a_lane_since_closed"`
	Path     string   `json:"record"`
	Agents   []string `json:"agents"`
	// VerifierState is the seal's P12 verifier_state field, "" out of scope (CLI-INV-179).
	VerifierState string `json:"verifier_state,omitempty"`
	// Probation is the seal's P12 probation field (the agents' pending IDs), "" out of scope.
	Probation string `json:"probation,omitempty"`
	order     laneOrder
	fields        map[string]string
}

// agentLane is one agent key's lane at a point.
type agentLane struct {
	Key    string `json:"key"`
	Family string `json:"family"`
	State  string `json:"state"`
	Why    string `json:"why"`
	Since  string `json:"since,omitempty"`
	// Kept counts the kept person verdicts in the current run toward earn_after, Need is earn_after.
	Kept        int         `json:"kept"`
	Need        int         `json:"need"`
	FastLane    int         `json:"fast_lane"`
	Overridden  int         `json:"overridden"`
	SpotChecked int         `json:"spot_checked"`
	Unchecked   int         `json:"unchecked_spot_checks"`
	Events      []laneEvent `json:"closing_events"`
	Seals       []laneSeal  `json:"seals"`
	earning     []laneVerdict
	// prodPause is why open suspects in production pause the lane (P11 §5), "" when none do.
	prodPause string
	// P12 (CLI-INV-178, CLI-INV-180): the latest declared model of its commits, its state (known,
	// unknown, or the scope before or off), its source, and the IDs pending person checks.
	Model       string      `json:"model,omitempty"`
	ModelState  string      `json:"model_state,omitempty"`
	ModelSource string      `json:"model_source,omitempty"`
	ModelOffAt  string      `json:"model_checks_off_since,omitempty"`
	Pending     []pendingID `json:"pending,omitempty"`
	cleared     map[string]bool
}

// pendingID is an agent's model ID not yet cleared, with the distinct changes checked so far.
type pendingID struct {
	ID     string `json:"id"`
	Checks int    `json:"checks"`
}

// modelEntry is one commit of an agent key's model history (P12 §1.2).
type modelEntry struct {
	Commit, Key, Scope  string
	Info                modelInfo
	Clean               bool // a clean merge: no model of its own
	Config, Attestation string
}

// laneReport is every lane at one point.
type laneReport struct {
	Point   string      `json:"point"`
	Off     bool        `json:"off"`
	Problem string      `json:"problem,omitempty"`
	Lanes   []agentLane `json:"lanes"`
	policy  *fastLanePolicy
	sigs    map[string][2]string
	pos     map[string]laneOrder
	// person maps a commit to the verified person verdicts on it (for checked spot checks).
	person map[string][]laneVerdict
	// P12: each agent commit's declared model, the scope at the point, and the independent person
	// verdicts (P9's earning rule, any status) on each reviewed commit.
	models map[string]*modelEntry
	scope  *modelScope
	indep  map[string][]laneVerdict
}

// lane is the lane of key at the report's point, nil when the policy lists no such agent.
func (r *laneReport) lane(key string) *agentLane {
	for i := range r.Lanes {
		if r.Lanes[i].Key == key {
			return &r.Lanes[i]
		}
	}
	return nil
}

// promisesAt gives the P8 promises at a point, for closing event 4 (nil skips it).
type promisesAt func(ctx context.Context, point string) []promiseChange

var laneMemo = struct {
	sync.Mutex
	m map[string]*laneReport
}{m: map[string]*laneReport{}}

// ownersOf is the spec owners of a commit's bound requirement revisions, from the record
// (ledgerOwners): a spec owner's verdict never earns a lane, as rowReason never counts it.
type ownersOf func(commit string) []string

// computeLanes is every lane at point X (a commit), memoized per (repository, point): the lane is
// pure in X, except closing event 4, which reads the record through promises, and the spec owners,
// read through owners when given (without a record nobody is known to own a spec).
func computeLanes(ctx context.Context, root, point string, promises promisesAt, owners ...ownersOf) *laneReport {
	x, err := resolveCommit(ctx, root, point)
	if err != nil {
		return &laneReport{Point: point, Problem: "cannot resolve " + printableUnit(point)}
	}
	key := root + "\x00" + x + "\x00" + fmt.Sprint(promises != nil, len(owners) > 0)
	laneMemo.Lock()
	if r, ok := laneMemo.m[key]; ok {
		laneMemo.Unlock()
		return r
	}
	laneMemo.Unlock()
	r := computeLanesAt(ctx, root, x, promises, owners...)
	laneMemo.Lock()
	if len(laneMemo.m) > 256 {
		laneMemo.m = map[string]*laneReport{}
	}
	laneMemo.m[key] = r
	laneMemo.Unlock()
	return r
}

// historyPositions maps every commit reachable from x to its laneOrder: the index of the first-parent
// commit that brought it in, and its index in topological order.
func historyPositions(ctx context.Context, root, x string) map[string]laneOrder {
	out := map[string]laneOrder{}
	for i, c := range strings.Fields(gitOutput(ctx, root, "rev-list", "--reverse", "--topo-order", x)) {
		out[c] = laneOrder{Pos: -1, Seq: i}
	}
	for i, m := range strings.Fields(gitOutput(ctx, root, "rev-list", "--first-parent", "--reverse", x)) {
		o := out[m]
		o.Pos = i
		out[m] = o
		parents := strings.Fields(gitOutput(ctx, root, "rev-list", "--parents", "-n", "1", m))
		if len(parents) < 3 {
			continue
		}
		for _, c := range strings.Fields(gitOutput(ctx, root, "rev-list", m, "^"+parents[1])) {
			if o := out[c]; o.Pos < 0 {
				o.Pos = i
				out[c] = o
			}
		}
	}
	return out
}

// histRecord is one review record blob a commit reachable from the point added or changed.
type histRecord struct {
	commit, path, blob string
}

// recordHistory lists every review record blob ever committed in a commit reachable from x, oldest
// first, including blobs later deleted or rewritten (round 1 H5): --full-history keeps a side branch
// whose net effect on the directory is nothing, such as a verdict committed and then deleted.
func recordHistory(ctx context.Context, root, x string) []histRecord {
	raw, err := gitBytes(ctx, root, laneHistoryArgs(x)...)
	if err != nil {
		return nil
	}
	return parseRawHistory(raw)
}

// parseRawHistory reads `git log --raw -z --format=C%H` output: every blob added or changed, once per
// path and blob, with the commit that brought it (P10 reads .proofbound/precedents/ the same way).
func parseRawHistory(raw []byte) []histRecord {
	const zero = "0000000000000000000000000000000000000000"
	var out []histRecord
	seen := map[string]bool{}
	tokens := strings.Split(string(raw), "\x00")
	commit := ""
	for i := 0; i < len(tokens); i++ {
		tok := strings.TrimLeft(tokens[i], "\n")
		if sha, ok := strings.CutPrefix(tok, "C"); ok && len(sha) == 40 {
			commit = sha
			continue
		}
		if !strings.HasPrefix(tok, ":") || i+1 >= len(tokens) {
			continue
		}
		path := tokens[i+1]
		i++
		f := strings.Fields(tok)
		if len(f) < 5 || f[3] == zero || strings.HasSuffix(path, ".sig") || seen[path+"\x00"+f[3]] {
			continue
		}
		seen[path+"\x00"+f[3]] = true
		out = append(out, histRecord{commit: commit, path: path, blob: f[3]})
	}
	return out
}

// laneHistoryArgs is the git log that recordHistory reads (a variable for the calibration control
// that drops --full-history).
var laneHistoryArgs = func(x string) []string {
	return []string{"log", "--full-history", "--reverse", "--no-merges", "--raw", "--no-abbrev", "--no-renames", "-z", "--format=C%H", x, "--", verdictsDir}
}

// laneRoles is who made commit c, by key name: its author, co-authors, agents, verified signer and
// the spec owners given (code review M2).
func laneRoles(ctx context.Context, root string, sigs map[string][2]string, c string, owners []string) map[string]string {
	s := &signedRange{root: root, sigs: sigs}
	return s.commitRoles(ctx, c, owners)
}

// verdictAt reads and verifies one historical verdict blob (round 2 M-b): paired with its .sig from
// the same commit, its key checked as declared at that commit's first parent. verified is false for a
// missing, malformed or foreign signature.
func verdictAt(ctx context.Context, root string, h histRecord, keysAt func(string) map[string]ed25519.PublicKey) (v connectorreviews.ObligationVerdict, verified, ok bool) {
	data, err := gitBytes(ctx, root, "cat-file", "blob", h.blob)
	if err != nil {
		return v, false, false
	}
	v, err = connectorreviews.ParseObligationVerdict(h.path, data)
	if err != nil {
		return v, false, false
	}
	sig, err := gitBytes(ctx, root, "show", h.commit+":"+h.path+".sig")
	if err != nil {
		return v, false, true
	}
	pub, err := pbwarranty.CheckArtifactSig(data, sig)
	if err != nil {
		return v, false, true
	}
	parent := strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", h.commit+"^1"))
	if len(parent) != 40 {
		return v, false, true
	}
	declared := keysAt(parent)[keyNameOf(v.DeclaredReviewer)]
	return v, declared != nil && declared.Equal(pub), true
}

// recordRejects reads a historical AREA- or TESTS- record blob: the commit it judges, its signer, and
// whether it rejects any line or part. verified is checked against the keys at its commit's parent.
func recordRejects(ctx context.Context, root string, h histRecord, keysAt func(string) map[string]ed25519.PublicKey) (commit, by string, rejects, verified bool) {
	data, err := gitBytes(ctx, root, "cat-file", "blob", h.blob)
	if err != nil {
		return "", "", false, false
	}
	var fields map[string]any
	if json.Unmarshal(data, &fields) != nil {
		return "", "", false, false
	}
	commit, _ = fields["commit"].(string)
	by, _ = fields["by"].(string)
	hunks, _ := fields["hunks"].(string)
	var decisions []struct {
		Decision string `json:"decision"`
	}
	_ = json.Unmarshal([]byte(hunks), &decisions)
	for _, d := range decisions {
		rejects = rejects || d.Decision == "reject"
	}
	if parent := strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", h.commit+"^1")); len(parent) == 40 {
		_, err := verifyRecord(data, recordSchema(data), keysAt(parent))
		verified = err == nil
	}
	return commit, by, rejects, verified
}

// computeLanesAt is computeLanes without the memo.
func computeLanesAt(ctx context.Context, root, x string, promises promisesAt, owners ...ownersOf) *laneReport {
	rep := &laneReport{Point: x, Lanes: []agentLane{}, person: map[string][]laneVerdict{}, models: map[string]*modelEntry{}, indep: map[string][]laneVerdict{}}
	policy, found, err := fastLanePolicyAt(ctx, root, x)
	switch {
	case !found:
		rep.Off = true
		return rep
	case err != nil:
		// An invalid file closes every lane, and says why (CLI-INV-148).
		rep.Problem = err.Error()
		return rep
	}
	rep.policy = &policy
	rep.sigs = historySignatures(ctx, root, x)
	rep.pos = historyPositions(ctx, root, x)
	keysCache := map[string]map[string]ed25519.PublicKey{}
	keysAt := func(rev string) map[string]ed25519.PublicKey {
		if k, ok := keysCache[rev]; ok {
			return k
		}
		keysCache[rev] = declaredKeys(ctx, root, rev)
		return keysCache[rev]
	}
	lanes := map[string]*agentLane{}
	for _, a := range policy.Agents {
		rep.Lanes = append(rep.Lanes, agentLane{Key: a.Key, Family: a.ModelFamily, Need: policy.EarnAfter, Events: []laneEvent{}, Seals: []laneSeal{}})
	}
	sort.Slice(rep.Lanes, func(i, j int) bool { return rep.Lanes[i].Key < rep.Lanes[j].Key })
	for i := range rep.Lanes {
		lanes[rep.Lanes[i].Key] = &rep.Lanes[i]
	}
	subject := func(c string) string {
		return printableUnit(strings.TrimSpace(gitOutput(ctx, root, "log", "-1", "--format=%s", c)))
	}
	// closingLanes are the lanes a closing event on commit c reaches (round 2 H-b): the ag- key that
	// signed it; else, for an agent-named commit that is unsigned or signed by an undeclared key, every
	// lane of its marker's family, or every lane when the marker has none.
	closingLanes := func(c string) []*agentLane {
		if k := rep.sigs[c]; k[0] == sigVerified {
			if l := lanes[k[1]]; l != nil {
				return []*agentLane{l}
			}
			return nil
		}
		if !commitHasAgent(ctx, root, c) {
			return nil
		}
		fams := map[string]bool{}
		every := false
		out := gitOutput(ctx, root, "log", "-1", "--format=%an %ae%x00%(trailers:key=Co-authored-by,valueonly,separator=%x01)", c)
		author, cos, _ := strings.Cut(out, "\x00")
		for _, ident := range append([]string{author}, strings.Split(cos, "\x01")...) {
			if fam, named := markerFamily(ident); named {
				if fam == "" {
					every = true
				}
				fams[fam] = true
			}
		}
		var hit []*agentLane
		for i := range rep.Lanes {
			if every || fams[rep.Lanes[i].Family] {
				hit = append(hit, &rep.Lanes[i])
			}
		}
		return hit
	}
	// earningLane is the lane commit c earns for: signed by the listed ag- key and naming an agent.
	earningLane := func(c string) *agentLane {
		if k := rep.sigs[c]; k[0] == sigVerified && commitHasAgent(ctx, root, c) {
			return lanes[k[1]]
		}
		return nil
	}
	closeLanes := func(ls []*agentLane, e laneEvent) {
		for _, l := range ls {
			l.Events = append(l.Events, e)
		}
	}
	// P12 (§1.2): every agent key's model history, with each commit's scope at X.
	table := policy.modelTable()
	if len(lanes) > 0 {
		rep.scope = newModelScope(ctx, root, x, rep.sigs, rep.pos)
		for _, rec := range strings.Split(gitOutput(ctx, root, "log", "--format=%H%x00%P%x00%B%x1e", x), "\x1e") {
			f := strings.SplitN(strings.TrimLeft(rec, "\n"), "\x00", 3)
			if len(f) != 3 || len(f[0]) != 40 {
				continue
			}
			k := rep.sigs[f[0]]
			if k[0] != sigVerified || lanes[k[1]] == nil {
				continue
			}
			e := &modelEntry{Commit: f[0], Key: k[1], Scope: rep.scope.commitScope(f[0]), Info: declaredModel(f[2], table)}
			_, _, e.Config, e.Attestation = modelTrailer(f[2])
			if len(strings.Fields(f[1])) > 1 && cleanMerge(ctx, root, f[0]) {
				e.Clean = true
			}
			rep.models[f[0]] = e
		}
	}
	modelRelevant := func(r string) bool { return rep.models[r] != nil }
	modelEarns := func(r string, l *agentLane) bool {
		e := rep.models[r]
		if e == nil || e.Scope != scopeIn {
			return true
		}
		return !e.Clean && e.Info.State == modelKnown && e.Info.Family == l.Family
	}
	// The fast-lane seals at the point, so a person's verdict on one is an override or a spot check.
	seals := pointSeals(ctx, root, x, policy, keysAt(x))
	sealed := map[string]*laneSeal{}
	for i := range seals {
		seals[i].order = rep.pos[seals[i].S]
		sealed[seals[i].Commit] = &seals[i]
	}
	for _, h := range recordHistory(ctx, root, x) {
		base := strings.TrimPrefix(h.path, verdictsDir)
		order := rep.pos[h.commit]
		switch {
		case strings.HasPrefix(base, "OV-") && strings.HasSuffix(base, ".md"):
			v, verified, ok := verdictAt(ctx, root, h, keysAt)
			if !ok {
				continue
			}
			name := keyNameOf(v.DeclaredReviewer)
			if verified && isMachineKey(name) {
				continue // a verifier's or an agent's verdict is never a person's
			}
			r := v.ReviewedCommit
			o, reachable := rep.pos[r]
			if !reachable {
				continue
			}
			o.Seq = order.Seq
			lv := laneVerdict{Reviewed: r, Status: v.Status, Reviewer: name, Path: h.path, Dated: h.commit, Order: o, Landed: order}
			if verified {
				rep.person[r] = append(rep.person[r], lv)
			}
			if v.Status != "ACCEPTABLE" {
				// Closing (round 1 M2): any declared person's key, independent or not; an unverifiable
				// NEEDS_WORK still closes (round 2 M-b).
				kind, words := closeNeedsWork, fmt.Sprintf("a person's review of %s is NEEDS_WORK (%s)", short(r, 12), printableUnit(v.DeclaredReviewer))
				if s := sealed[r]; s != nil {
					kind, words = closeOverride, fmt.Sprintf("%s overrode the fast-lane review of %s: not kept", printableUnit(v.DeclaredReviewer), short(r, 12))
					if s.Selected {
						kind, words = closeSpotCheck, fmt.Sprintf("a spot check by %s disagreed with the fast-lane review of %s", printableUnit(v.DeclaredReviewer), short(r, 12))
					}
				}
				if !verified {
					words += ", a review whose signature cannot be checked"
				}
				closeLanes(closingLanes(r), laneEvent{Kind: kind, Commit: h.commit, Subject: r, Words: words, Order: o, Landed: order})
			}
			// Earning (round 1 M2): a verified person's key declared at the record's parent, independent
			// of the commit, on one of the agent's commits; an unverifiable ACCEPTABLE never earns. P12
			// (§3.2): an in-scope commit earns only with a known model of the key's declared family.
			l := earningLane(r)
			if verified && (l != nil || sealed[r] != nil || modelRelevant(r)) {
				var specOwners []string
				for _, of := range owners {
					specOwners = append(specOwners, of(r)...)
				}
				if _, wrote := laneRoles(ctx, root, rep.sigs, r, specOwners)[name]; !wrote {
					rep.indep[r] = append(rep.indep[r], lv)
					if l != nil && modelEarns(r, l) {
						l.earning = append(l.earning, lv)
					}
				}
			}
		case (strings.HasPrefix(base, "AREA-") || strings.HasPrefix(base, "TESTS-")) && strings.HasSuffix(base, ".json"):
			c, by, rejects, verified := recordRejects(ctx, root, h, keysAt)
			if !rejects || !sha40RE.MatchString(c) || (verified && isMachineKey(by)) {
				continue
			}
			o, reachable := rep.pos[c]
			if !reachable {
				continue
			}
			o.Seq = order.Seq
			what := "a line outside its area"
			if strings.HasPrefix(base, "TESTS-") {
				what = "a part no test checks"
			}
			closeLanes(closingLanes(c), laneEvent{Kind: closeNeedsWork, Commit: h.commit, Subject: c, Words: fmt.Sprintf("%s rejected %s in %s", printableUnit(by), what, short(c, 12)), Order: o, Landed: order})
		}
	}
	// Event 5: another party's revert (round 1 M7), read from git's "This reverts commit <sha>.".
	for _, rec := range strings.Split(gitOutput(ctx, root, "log", "--grep=This reverts commit", "--format=%H%x00%B%x1e", x), "\x1e") {
		f := strings.SplitN(strings.TrimLeft(rec, "\n"), "\x00", 2)
		if len(f) != 2 || len(f[0]) != 40 {
			continue
		}
		rv := f[0]
		for _, m := range revertRE.FindAllStringSubmatch(f[1], -1) {
			target := strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", m[1]+"^{commit}"))
			if len(target) != 40 {
				continue
			}
			if notAPersonCommit(ctx, root, rep.sigs, rv) && len(rep.person[rv]) == 0 {
				continue
			}
			var hit []*agentLane
			for _, l := range closingLanes(target) {
				if rep.sigs[rv] != [2]string{sigVerified, l.Key} {
					hit = append(hit, l)
				}
			}
			closeLanes(hit, laneEvent{Kind: closeRevert, Commit: rv, Subject: target, Words: fmt.Sprintf("%s reverts %s", short(rv, 12), short(target, 12)), Order: rep.pos[rv], Landed: rep.pos[rv]})
		}
	}
	// Event 4: a promise proven on the agent's commit reads PROVEN, code changed since, through a
	// commit by the same agent key that claims nothing (round 1 M7).
	if promises != nil {
		for _, pc := range promises(ctx, x) {
			for _, p := range pc.Promises {
				cs := p.CodeSinceProof
				if !codeChanged(p) || cs == nil || cs.ProvedAt == "" {
					continue
				}
				proved := rep.sigs[cs.ProvedAt]
				if proved[0] != sigVerified || lanes[proved[1]] == nil {
					continue
				}
				for _, sc := range cs.Since {
					if rep.sigs[sc.Commit] == proved && containsString(sc.Relations, "claims nothing") {
						closeLanes([]*agentLane{lanes[proved[1]]}, laneEvent{Kind: closeCodeSince, Commit: sc.Commit, Subject: cs.ProvedAt,
							Words: fmt.Sprintf("%s changed code promise %s proved at %s, claiming nothing", short(sc.Commit, 12), printableUnit(p.ID), short(cs.ProvedAt, 12)), Order: rep.pos[sc.Commit], Landed: rep.pos[sc.Commit]})
					}
				}
			}
		}
	}
	// P11 (§5, CLI-INV-173): open suspects pause, live attributions close (event 6), dated at the
	// attribution's landing for Order and Landed alike (r1 H1), so verdicts landed before it never
	// reopen the lane; reached through closingLanes, so unsigned agent-named work counts too (r1 M7).
	var prodOwners ownersOf
	if len(owners) > 0 {
		prodOwners = owners[0]
	}
	if prod := computeProduction(ctx, root, x, prodOwners); prod.Active {
		if prod.FailClosed {
			for i := range rep.Lanes {
				rep.Lanes[i].prodPause = "the outcome policy is invalid or removed (" + prod.Problem + ")"
			}
		}
		for _, o := range prod.Outcomes {
			for _, s := range o.Suspects {
				if s.Status != "open" {
					continue
				}
				for _, l := range closingLanes(s.Commit) {
					if l.prodPause == "" {
						l.prodPause = fmt.Sprintf("%s in %s at %s (%s) suspects %s; a person attributes or dismisses it", o.Kind, o.Environment, short(o.Deployed, 12), o.Name, short(s.Commit, 12))
					}
				}
			}
		}
		for _, a := range prod.Attributions {
			at := rep.pos[a.Landed]
			closeLanes(closingLanes(a.To), laneEvent{Kind: closeProduction, Commit: a.Landed, Subject: a.To, Words: fmt.Sprintf("%s broke %s in production (%s)", a.out.Kind, short(a.To, 12), a.Name), Order: at, Landed: at})
		}
	}
	// P12 event 7 (§3.1) and the agent's cleared and pending IDs (§3.3).
	rep.modelLanes(ctx, root, lanes, sealed)
	// The seals: counted, checked, flagged.
	for i := range seals {
		s := &seals[i]
		pv := rep.person[s.Commit]
		s.Checked = len(pv) > 0
		s.Agreed = s.Checked
		for _, v := range pv {
			s.Agreed = s.Agreed && v.Status == "ACCEPTABLE"
		}
		for _, k := range s.Agents {
			l := lanes[k]
			if l == nil {
				continue
			}
			l.FastLane++
			if s.Checked && !s.Agreed {
				l.Overridden++
			}
			// An agreeing override counts as a spot check that agreed (CLI-INV-154).
			if s.Checked && (s.Selected || s.Agreed) {
				l.SpotChecked++
			}
			if s.Selected && !s.Checked {
				l.Unchecked++
			}
		}
	}
	for i := range rep.Lanes {
		l := &rep.Lanes[i]
		sort.SliceStable(l.Events, func(a, b int) bool { return l.Events[b].Order.after(l.Events[a].Order) })
		sort.SliceStable(l.earning, func(a, b int) bool { return l.earning[b].Order.after(l.earning[a].Order) })
		for _, s := range seals {
			if !containsString(s.Agents, l.Key) {
				continue
			}
			for _, e := range l.Events {
				// After merge (round 1 M2): a closing event that lands after S flags, never voids; a
				// person's re-declaration of the family never flags (P12 §3.1).
				if !e.noFlag && e.Landed.after(s.order) {
					s.Flagged = true
				}
			}
			l.Seals = append(l.Seals, s)
		}
		sort.SliceStable(l.Seals, func(a, b int) bool { return l.Seals[a].order.after(l.Seals[b].order) })
		decideLane(l, policy.EarnAfter, subject)
	}
	return rep
}

// decideLane sets a lane's state from its sorted earning verdicts and closing events: open when the
// latest earn_after earning verdicts are all ACCEPTABLE and every one of them is newer than every
// closing event, both in the reviewed commit's position and in when it came into history (code review
// H3: a late NEEDS_WORK on an older commit still closes); paused while open with two or more
// unchecked spot checks; closed otherwise.
func decideLane(l *agentLane, need int, subject func(string) string) {
	var latest *laneEvent
	for i := range l.Events {
		if e := &l.Events[i]; latest == nil || e.Landed.after(latest.Landed) || e.Landed == latest.Landed && e.Order.after(latest.Order) {
			latest = e
		}
	}
	since := func(v laneVerdict) bool {
		for _, e := range l.Events {
			if !v.Order.after(e.Order) || !v.Landed.after(e.Landed) {
				return false
			}
		}
		return true
	}
	run := 0
	for i := len(l.earning) - 1; i >= 0 && run < need; i-- {
		v := l.earning[i]
		if v.Status != "ACCEPTABLE" || !since(v) {
			break
		}
		run++
	}
	l.Kept = run
	switch {
	case run >= need:
		newest := l.earning[len(l.earning)-1]
		l.State, l.Since = laneOpen, newest.Dated
		l.Why = fmt.Sprintf("open: the last %d person reviews of its commits were kept", need)
		if latest != nil {
			l.Why += " since it closed (" + latest.Words + ")"
		}
		if l.Unchecked >= fastLanePauseAt {
			l.State = lanePaused
			l.Why = fmt.Sprintf("paused: %d spot checks of its fast-lane reviews are unchecked; a person checks them on the Review bench", l.Unchecked)
		}
		// P11: pause stays a refinement of open; a closed or unearned lane never reads paused (r2 M7).
		if l.prodPause != "" {
			l.State = lanePaused
			l.Why = "paused: " + l.prodPause
		}
	case latest != nil:
		l.State, l.Since = laneClosed, latest.Commit
		l.Why = fmt.Sprintf("closed: %s (%s %q); it reopens after %d fresh kept person reviews (%d so far)", latest.Words, short(latest.Commit, 12), subject(latest.Commit), need, run)
	default:
		l.State = laneClosed
		l.Why = fmt.Sprintf("not yet earned: %d of %d kept person reviews of its commits", run, need)
	}
}

// pointSeals are the fast-lane seals at x: every FL record in x's tree that verifies against x's keys,
// with the commit that added it (S) and whether its sample selects it for a spot check.
func pointSeals(ctx context.Context, root, x string, policy fastLanePolicy, keys map[string]ed25519.PublicKey) []laneSeal {
	var out []laneSeal
	for _, p := range strings.Split(gitOutput(ctx, root, "ls-tree", "--name-only", x, "--", verdictsDir), "\n") {
		p = strings.TrimSpace(p)
		if !strings.HasPrefix(p, fastLaneRecordPrefix) || !strings.HasSuffix(p, ".json") {
			continue
		}
		data := headBlob(ctx, root, x, p)
		fields, err := verifyRecord(data, fastLaneRecordSchema, keys)
		if err != nil || !isVerifierKey(fields["by"]) || fastLaneRecordPath(fields["commit"]) != p {
			continue
		}
		s := laneSeal{Commit: fields["commit"], Verifier: fields["by"], Family: fields["family"], Model: fields["model"], Path: p, fields: fields, VerifierState: fields["verifier_state"], Probation: fields["probation"]}
		_ = json.Unmarshal([]byte(fields["commits"]), &s.Commits)
		_ = json.Unmarshal([]byte(fields["agents"]), &s.Agents)
		s.S = strings.TrimSpace(firstLine(gitOutput(ctx, root, "log", "--diff-filter=A", "--format=%H", x, "--", p)))
		s.Selected = sealSelected(fields, keys[fields["by"]], policy.SamplePercent) == nil
		out = append(out, s)
	}
	return out
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}

// sampleMessage is what the verifier signs to select spot checks (round 2 H-d): the tag, the agent
// keys, the intent id and the sorted obligation ids, never a commit id the author could re-roll.
func sampleMessage(agents []string, intent string, obligations []string) []byte {
	a := append([]string{}, agents...)
	sort.Strings(a)
	o := append([]string{}, obligations...)
	sort.Strings(o)
	return []byte(fastLaneSampleTag + "\n" + strings.Join(a, ",") + "\n" + intent + "\n" + strings.Join(o, "\n"))
}

// sampleSelected is the selection rule: the signature's first four bytes, big-endian, mod 10000,
// below sample_percent × 100.
func sampleSelected(sig []byte, percent int) bool { return sampleSelectedBP(sig, percent*100) }

// sampleSelectedBP is sampleSelected with the threshold in hundredths of a percent (P10 §4.4 doubles it).
func sampleSelectedBP(sig []byte, threshold int) bool {
	if len(sig) < 4 {
		return false
	}
	return int(binary.BigEndian.Uint32(sig[:4])%10000) < threshold
}

// flSample is one intent's sample signature in an FL record.
type flSample struct {
	Intent      string   `json:"intent"`
	Obligations []string `json:"obligations"`
	Signature   string   `json:"signature"`
}

// errNotSelected is sampleSelectedFields' answer for a verifying sample that selects nothing.
var errNotSelected = fmt.Errorf("not selected")

// sampleSelectedFields re-verifies an FL record's sample signatures with the verifier's key: nil when
// they verify and one selects the unit, errNotSelected when they verify and none does, otherwise why
// they do not verify.
func sampleSelectedFields(fields map[string]string, pub ed25519.PublicKey, percent int) error {
	return sampleSelectedFieldsBP(fields, pub, percent*100)
}

// sampleSelectedFieldsBP is sampleSelectedFields with the threshold in hundredths of a percent.
func sampleSelectedFieldsBP(fields map[string]string, pub ed25519.PublicKey, threshold int) error {
	var samples []flSample
	var agents []string
	if json.Unmarshal([]byte(fields["samples"]), &samples) != nil || json.Unmarshal([]byte(fields["agents"]), &agents) != nil || len(samples) == 0 || pub == nil {
		return fmt.Errorf("the fast-lane record's sample is unreadable")
	}
	selected := false
	for _, s := range samples {
		sig, err := hex.DecodeString(s.Signature)
		if err != nil || len(sig) != ed25519.SignatureSize || !ed25519.Verify(pub, sampleMessage(agents, s.Intent, s.Obligations), sig) {
			return fmt.Errorf("the fast-lane record's sample signature does not verify")
		}
		selected = selected || sampleSelectedBP(sig, threshold)
	}
	if !selected {
		return errNotSelected
	}
	return nil
}

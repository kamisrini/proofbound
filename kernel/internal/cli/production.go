package cli

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/kamisrini/proofbound/kernel/internal/store"
)

// Production truth (P11, docs/plans/p11-production-truth-spec.md, CLI-INV-169..175): signed outcome
// records on the default branch (a deploy, a failed deploy, a rollback, an incident), the suspects a
// bad outcome could have come from, a person's attribution that breaks the responsible change's
// promises and closes its agent's lane, and overrides in both directions. Everything is computed at a
// point X from X's history, never stored, never from a deploy system's API.
//
// Built: the records live in .proofbound/production/, not .proofbound/outcomes/ as the spec says,
// because .proofbound/outcomes/ already holds the Audit room's exception outcomes (acts.go
// outcomesDir); the policy keeps its name, .proofbound/outcomes.json.

const (
	prodPolicyPath   = ".proofbound/outcomes.json"
	prodPolicySchema = "proofbound.outcomes.v1"
	prodDir          = ".proofbound/production/"

	prodOutcomeSchema     = "proofbound.outcome.v1"
	prodAttributionSchema = "proofbound.attribution.v1"
	prodDismissalSchema   = "proofbound.dismissal.v1"
	prodWithdrawalSchema  = "proofbound.withdrawal.v1"

	// opsKeyPrefix names an outcome key (CLI-INV-169): it signs outcome records and nothing else.
	opsKeyPrefix = "ops-"

	prodDeployed     = "deployed"
	prodDeployFailed = "deploy_failed"
	prodRolledBack   = "rolled_back"
	prodIncident     = "incident"

	// promiseSuspect is the label of a PROVEN promise whose change has an open suspect (§4.4).
	promiseSuspect = "PROVEN, suspect in production"
	// promiseNotKeptProduction is the shown state of a promise an attribution broke (§4.4).
	promiseNotKeptProduction = "NOT KEPT (production)"
	// prodReasonPrefix is check's fixed reason prefix for a live attribution (§4.5).
	prodReasonPrefix = "not kept in production:"
)

// isOpsKey reads the outcome-key role from the name alone, as fl- and ag- are read (CLI-INV-169).
func isOpsKey(name string) bool { return strings.HasPrefix(name, opsKeyPrefix) }

var (
	prodEnvRE    = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,62}$`)
	prodPrefixRE = map[string]string{prodOutcomeSchema: "OC", prodAttributionSchema: "AT", prodDismissalSchema: "DM", prodWithdrawalSchema: "WD"}
	prodNameRE   = regexp.MustCompile(`^(OC|AT|DM|WD)-([0-9a-f]{12})\.json$`)
	prodPromRE   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*(--[a-z0-9][a-z0-9-]*)?:O-[A-Z0-9][A-Z0-9-]{0,31}$`)
)

// prodPolicy is .proofbound/outcomes.json (CLI-INV-169), a trust input read only from a person's version.
type prodPolicy struct {
	Schema        string   `json:"schema"`
	Environments  []string `json:"environments"`
	AutoAttribute bool     `json:"auto_attribute"`
	Deployers     []string `json:"deployers"`
}

func (p prodPolicy) lists(env string) bool { return containsString(p.Environments, env) }

func parseProdPolicy(raw []byte) (prodPolicy, error) {
	var p prodPolicy
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return p, fmt.Errorf("%s is invalid: %v", prodPolicyPath, err)
	}
	if dec.More() {
		return p, fmt.Errorf("%s is invalid: trailing data", prodPolicyPath)
	}
	bad := func(format string, a ...any) (prodPolicy, error) {
		return p, fmt.Errorf("%s is invalid: "+format, append([]any{prodPolicyPath}, a...)...)
	}
	if p.Schema != prodPolicySchema {
		return bad("schema must be %q", prodPolicySchema)
	}
	if len(p.Environments) == 0 {
		return bad("it lists no environment")
	}
	seen := map[string]bool{}
	for _, e := range p.Environments {
		if !prodEnvRE.MatchString(e) || seen[e] {
			return bad("environment %q must match %s and appear once", printableUnit(e), prodEnvRE)
		}
		seen[e] = true
	}
	if len(p.Deployers) == 0 {
		return bad("it lists no deployer: the sample workflow records deployments only from those listed")
	}
	for _, d := range p.Deployers {
		if strings.TrimSpace(d) == "" || d != printableUnit(d) || len(d) > 100 {
			return bad("deployer %q is not a GitHub login or app slug", printableUnit(d))
		}
	}
	return p, nil
}

// prodRecord is one record blob as it landed in X's history (§2).
type prodRecord struct {
	Schema string            `json:"schema"`
	Name   string            `json:"name"` // OC-<digest12> and so on
	Path   string            `json:"path"`
	Digest string            `json:"digest"` // sha256 of the record file's bytes
	By     string            `json:"by"`
	Landed string            `json:"landed"` // L: the first-parent commit that brought it in
	Pos    int               `json:"-"`      // L's first-parent index
	Seq    int               `json:"-"`      // order within L: by file name
	Counts bool              `json:"counts"`
	Why    string            `json:"why,omitempty"` // why it does not count
	fields map[string]string // the verified fields
	parent string            // L^1
	policy *prodPolicy       // the person's policy at L^1
}

func (r *prodRecord) f(k string) string { return r.fields[k] }

func (r *prodRecord) before(o *prodRecord) bool {
	return r.Pos < o.Pos || r.Pos == o.Pos && r.Seq < o.Seq
}

// prodSuspect is one suspect of a bad outcome (§4.1).
type prodSuspect struct {
	Commit  string   `json:"commit"`
	Subject string   `json:"subject"`
	Changes []string `json:"changes,omitempty"`
	Agent   string   `json:"agent,omitempty"` // the ag- key that signed it, when one did
	Status  string   `json:"status"`          // open, dismissed, attributed, cleared-elsewhere
	By      string   `json:"by,omitempty"`    // who cleared it
	Note    string   `json:"note,omitempty"`  // why an attribution or dismissal could not clear it
}

// prodAttribution is a live attribution (§4.2), from an AT record or automatic (§4.3).
type prodAttribution struct {
	Name      string   `json:"name"` // AT-…, or the outcome's OC-… when automatic
	Digest    string   `json:"digest"`
	Outcome   string   `json:"outcome"` // the outcome's name
	To        string   `json:"to"`
	Promises  []string `json:"promises,omitempty"`
	By        string   `json:"by"`
	Reason    string   `json:"reason"`
	Automatic bool     `json:"automatic,omitempty"`
	Outside   bool     `json:"outside_range,omitempty"`
	Landed    string   `json:"landed"`
	Changes   []string `json:"changes,omitempty"` // the changes `to` claims
	Pos       int      `json:"-"`
	Seq       int      `json:"-"`
	out       *prodOutcome
}

// prodOutcome is one counting outcome, with its suspects when it is bad.
type prodOutcome struct {
	Name        string            `json:"name"`
	Digest      string            `json:"digest"`
	Kind        string            `json:"kind"`
	Environment string            `json:"environment"`
	Deployed    string            `json:"deployed"`
	Blame       string            `json:"blame,omitempty"`
	Promises    []string          `json:"promises,omitempty"`
	Source      map[string]string `json:"source,omitempty"`
	Reason      string            `json:"reason,omitempty"`
	By          string            `json:"by"`
	Landed      string            `json:"landed"`
	Bad         bool              `json:"bad"`
	Base        string            `json:"base,omitempty"`
	NoBase      bool              `json:"no_base,omitempty"`
	RangeSize   int               `json:"range_size,omitempty"`
	Suspects    []prodSuspect     `json:"suspects,omitempty"`
	Unclaimed   []string          `json:"unclaimed_code,omitempty"`
	Attribution *prodAttribution  `json:"attribution,omitempty"`
	rec         *prodRecord
	inRange     map[string]bool
}

// prodReport is production truth at one point X.
type prodReport struct {
	Point string `json:"point"`
	// Active: a person's policy exists or once existed in X's history; otherwise nothing applies and
	// every output is P10's (§0).
	Active bool `json:"active"`
	// FailClosed: the person's policy at X is invalid, or once existed and is now absent (§1, r2 M2).
	FailClosed   bool               `json:"fail_closed,omitempty"`
	Problem      string             `json:"problem,omitempty"`
	Policy       *prodPolicy        `json:"policy,omitempty"`
	Outcomes     []*prodOutcome     `json:"outcomes"`
	Attributions []*prodAttribution `json:"attributions"`
	Records      []*prodRecord      `json:"records"`
	Ignored      []*prodRecord      `json:"ignored"`
	// fixed maps attribution name + "\x00" + change to the commit F that fixed it after the failure.
	fixed map[string]string
	open  map[string][]*prodOutcome // suspect commit -> the outcomes it is open in
	sigs  map[string][2]string
	// roles is who may not judge a commit (§3), with verdicts landed up to a first-parent index.
	roles func(c string, reviewers bool, upto int) map[string]string
	// last is X's first-parent index: a record written now lands after it.
	last int
}

// openSuspects are the outcomes in which c is an open suspect.
func (r *prodReport) openSuspects(c string) []*prodOutcome {
	if r == nil {
		return nil
	}
	return r.open[c]
}

// liveOn are the live attributions whose `to` is c.
func (r *prodReport) liveOn(c string) []*prodAttribution {
	if r == nil {
		return nil
	}
	var out []*prodAttribution
	for _, a := range r.Attributions {
		if a.To == c {
			out = append(out, a)
		}
	}
	return out
}

// fixedAfter is the commit that fixed change after attribution a broke it, "" when none did (§4.4).
func (r *prodReport) fixedAfter(a *prodAttribution, change string) string {
	if r == nil {
		return ""
	}
	return r.fixed[a.Name+"\x00"+change]
}

// names reports whether attribution a breaks change's promise id (empty list: every promise of every
// change `to` claims).
func (a *prodAttribution) names(change, id string) bool {
	if len(a.Promises) == 0 {
		return true
	}
	return containsString(a.Promises, change+":"+id)
}

var prodMemo = struct {
	sync.Mutex
	m map[string]*prodReport
}{m: map[string]*prodReport{}}

// computeProduction is production truth at point, memoized per (repository, point, owners known):
// records live in history, so the point pins them (r1 M3). owners gives spec owners when known.
func computeProduction(ctx context.Context, root, point string, owners ownersOf) *prodReport {
	if owners == nil {
		owners = prodOwnersFrom(ctx)
	}
	x, err := resolveCommit(ctx, root, point)
	if err != nil {
		return &prodReport{Point: point}
	}
	key := root + "\x00" + x + "\x00" + fmt.Sprint(owners != nil)
	prodMemo.Lock()
	if r, ok := prodMemo.m[key]; ok {
		prodMemo.Unlock()
		return r
	}
	prodMemo.Unlock()
	r := computeProductionAt(ctx, root, x, owners)
	prodMemo.Lock()
	if len(prodMemo.m) > 256 {
		prodMemo.m = map[string]*prodReport{}
	}
	prodMemo.m[key] = r
	prodMemo.Unlock()
	return r
}

// prodPolicyVersions finds the person's policy at a first-parent commit, once per commit (r2 M8: the
// per-point signatures are read once for X, never per record).
type prodPolicyVersions struct {
	ctx  context.Context
	root string
	sigs map[string][2]string
	memo map[string]*prodPolicyAt
}

type prodPolicyAt struct {
	policy  *prodPolicy
	err     error
	existed bool // a person's version exists at or before the commit
}

func (v *prodPolicyVersions) at(rev string) *prodPolicyAt {
	if p, ok := v.memo[rev]; ok {
		return p
	}
	res := &prodPolicyAt{}
	for _, c := range strings.Fields(gitOutput(v.ctx, v.root, "--literal-pathspecs", "log", "--format=%H", "--end-of-options", rev, "--", prodPolicyPath)) {
		if notAPersonCommit(v.ctx, v.root, v.sigs, c) {
			continue
		}
		res.existed = true
		data, err := gitBytes(v.ctx, v.root, "show", c+":"+prodPolicyPath)
		if err != nil {
			break // a person deleted it
		}
		p, err := parseProdPolicy(data)
		if err != nil {
			res.err = err
		} else {
			res.policy = &p
		}
		break
	}
	v.memo[rev] = res
	return res
}

// prodVerdict is one person verdict in X's history, for the reviewer roles and the fix rule.
type prodVerdict struct {
	reviewed, status, reviewer string
	pos                        int
}

func computeProductionAt(ctx context.Context, root, x string, owners ownersOf) *prodReport {
	rep := &prodReport{Point: x, Outcomes: []*prodOutcome{}, Attributions: []*prodAttribution{}, Records: []*prodRecord{}, Ignored: []*prodRecord{}, fixed: map[string]string{}, open: map[string][]*prodOutcome{}}
	rep.sigs = historySignatures(ctx, root, x)
	versions := &prodPolicyVersions{ctx: ctx, root: root, sigs: rep.sigs, memo: map[string]*prodPolicyAt{}}
	now := versions.at(x)
	if !now.existed {
		return rep // no person's policy ever: records alone never trigger anything (r2 M2)
	}
	rep.Active = true
	switch {
	case now.err != nil:
		rep.FailClosed, rep.Problem = true, now.err.Error()
	case now.policy == nil:
		rep.FailClosed, rep.Problem = true, prodPolicyPath+" was removed after a person committed it"
	default:
		rep.Policy = now.policy
	}
	fp := strings.Fields(gitOutput(ctx, root, "rev-list", "--first-parent", "--reverse", x))
	fpIndex := make(map[string]int, len(fp))
	for i, c := range fp {
		fpIndex[c] = i
	}
	// landing is the first-parent index of the commit that brought c in (r2 M3): c itself when it is
	// on the chain, else the first chain commit c is an ancestor of (binary search: ancestry grows
	// along the chain).
	landing := func(c string) int {
		if i, ok := fpIndex[c]; ok {
			return i
		}
		lo, hi := 0, len(fp)-1
		if hi < 0 || !isAncestor(ctx, root, c, fp[hi]) {
			return -1
		}
		for lo < hi {
			mid := (lo + hi) / 2
			if isAncestor(ctx, root, c, fp[mid]) {
				hi = mid
			} else {
				lo = mid + 1
			}
		}
		return lo
	}
	keysCache := map[string]map[string]ed25519.PublicKey{}
	keysAt := func(rev string) map[string]ed25519.PublicKey {
		if k, ok := keysCache[rev]; ok {
			return k
		}
		keysCache[rev] = declaredKeys(ctx, root, rev)
		return keysCache[rev]
	}
	// 1. Every record blob ever added under .proofbound/production/, each counted once, at its
	// earliest landing (r2 M3), verified with the keys at L^1.
	raw, _ := gitBytes(ctx, root, "log", "--full-history", "--reverse", "--no-merges", "--raw", "--no-abbrev", "--no-renames", "-z", "--format=C%H", x, "--", prodDir)
	type seen struct {
		h   histRecord
		pos int
	}
	earliest := map[string]seen{}
	var order []string
	for _, h := range parseRawHistory(raw) {
		pos := landing(h.commit)
		if pos < 0 {
			continue
		}
		if s, ok := earliest[h.blob]; ok {
			if pos < s.pos || pos == s.pos && h.path < s.h.path {
				earliest[h.blob] = seen{h, pos}
			}
			continue
		}
		earliest[h.blob] = seen{h, pos}
		order = append(order, h.blob)
	}
	var recs []*prodRecord
	for _, blob := range order {
		s := earliest[blob]
		r := &prodRecord{Path: s.h.path, Pos: s.pos, Landed: fp[s.pos]}
		if s.pos > 0 {
			r.parent = fp[s.pos-1]
		}
		recs = append(recs, r)
		data, err := gitBytes(ctx, root, "cat-file", "blob", blob)
		if err != nil {
			r.Why = "unreadable"
			continue
		}
		r.Digest = sha256Hex(data)
		r.Schema = recordSchema(data)
		base := path.Base(s.h.path)
		m := prodNameRE.FindStringSubmatch(base)
		if path.Dir(s.h.path)+"/" != prodDir || m == nil || prodPrefixRE[r.Schema] != m[1] {
			r.Why = "not a production record's name"
			continue
		}
		r.Name = strings.TrimSuffix(base, ".json")
		if d12 := prodBodyDigest12(data); d12 != m[2] {
			r.Why = "its name does not match its body (" + d12 + ")"
			continue
		}
		if r.parent == "" {
			r.Why = "it landed in the repository's first commit, with no keys before it"
			continue
		}
		fields, err := verifyRecord(data, r.Schema, keysAt(r.parent))
		if err != nil {
			r.Why = "does not verify: " + err.Error()
			continue
		}
		r.fields, r.By = fields, fields["by"]
		pa := versions.at(r.parent)
		if pa.policy == nil {
			r.Why = "no valid policy a person committed when it landed"
			continue
		}
		r.policy = pa.policy
		r.Counts = true
	}
	sort.SliceStable(recs, func(i, j int) bool {
		if recs[i].Pos != recs[j].Pos {
			return recs[i].Pos < recs[j].Pos
		}
		return recs[i].Path < recs[j].Path
	})
	for i, r := range recs {
		r.Seq = i
		if r.Counts {
			rep.Records = append(rep.Records, r)
		} else {
			rep.Ignored = append(rep.Ignored, r)
		}
	}
	// 2. The person verdicts in X's history: the reviewer roles (r1 M12) and the fix rule (r2 H1).
	var verdicts []prodVerdict
	for _, h := range recordHistory(ctx, root, x) {
		base := strings.TrimPrefix(h.path, verdictsDir)
		if !strings.HasPrefix(base, "OV-") || !strings.HasSuffix(base, ".md") {
			continue
		}
		v, verified, ok := verdictAt(ctx, root, h, keysAt)
		name := keyNameOf(v.DeclaredReviewer)
		if !ok || !verified || isMachineKey(name) || isOpsKey(name) {
			continue
		}
		verdicts = append(verdicts, prodVerdict{reviewed: v.ReviewedCommit, status: v.Status, reviewer: name, pos: landing(h.commit)})
	}
	claimsMemo := map[string][]string{}
	claims := func(c string) []string {
		if v, ok := claimsMemo[c]; ok {
			return v
		}
		claimsMemo[c] = commitClaims(ctx, root, c)
		return claimsMemo[c]
	}
	// roles is who may not judge commit c (§3): its makers (commitRoles, with spec owners when known);
	// with reviewers, also every person who reviewed a commit claiming one of c's changes, in a
	// verdict landed at or before position upto (judged at the record's L^1, r2 M6).
	roles := func(c string, reviewers bool, upto int) map[string]string {
		var specOwners []string
		if owners != nil {
			specOwners = owners(c)
		}
		out := laneRoles(ctx, root, rep.sigs, c, specOwners)
		if !reviewers {
			return out
		}
		mine := claims(c)
		for _, v := range verdicts {
			if v.pos > upto || v.pos < 0 {
				continue
			}
			if v.reviewed == c || overlaps(claims(v.reviewed), mine) {
				if _, ok := out[v.reviewer]; !ok {
					out[v.reviewer] = "a reviewer of its promises"
				}
			}
		}
		return out
	}
	rep.roles, rep.last = roles, len(fp)-1
	inHistory := func(c string) bool { return len(c) == 40 && landing(c) >= 0 }
	resolve := func(s string) string {
		if !sha40RE.MatchString(s) {
			return ""
		}
		return s
	}
	codeCommit := func(c string) bool {
		changes, err := commitChanges(ctx, root, c)
		if err != nil {
			return false
		}
		for _, ch := range changes {
			if !housekeepingPath(ch.path) {
				return true
			}
		}
		return false
	}
	// 3. Outcomes.
	byDigest := map[string]*prodOutcome{}
	for _, r := range rep.Records {
		if r.Schema != prodOutcomeSchema {
			continue
		}
		kind, env, d := r.f("kind"), r.f("environment"), resolve(r.f("deployed"))
		switch {
		case kind != prodDeployed && kind != prodDeployFailed && kind != prodRolledBack && kind != prodIncident:
			r.Counts, r.Why = false, "unknown kind "+printableUnit(kind)
		case !r.policy.lists(env):
			r.Counts, r.Why = false, "environment "+printableUnit(env)+" was not listed when it landed"
		case !isOpsKey(r.By) && isMachineKey(r.By):
			r.Counts, r.Why = false, "signed by "+r.By+", an agent's or a verifier's key"
		case d == "" || !inHistory(d):
			r.Counts, r.Why = false, "deployed commit not in this history"
		}
		if !r.Counts {
			rep.Ignored = append(rep.Ignored, r)
			continue
		}
		o := &prodOutcome{Name: r.Name, Digest: r.Digest, Kind: kind, Environment: env, Deployed: d, Blame: resolve(r.f("blame")), Reason: r.f("reason"), By: r.By, Landed: r.Landed, rec: r}
		_ = json.Unmarshal([]byte(r.f("promises")), &o.Promises)
		_ = json.Unmarshal([]byte(r.f("source")), &o.Source)
		o.Bad = kind != prodDeployed
		rep.Outcomes = append(rep.Outcomes, o)
		byDigest[r.Digest] = o
	}
	// Bad outcomes: base, range and suspects (§4.1).
	for _, o := range rep.Outcomes {
		if !o.Bad {
			continue
		}
		d := o.Deployed
		failedBefore := map[string]bool{}
		for _, b := range rep.Outcomes {
			if b.Bad && b.Environment == o.Environment && b.rec.before(o.rec) {
				failedBefore[b.Deployed] = true
			}
		}
		var base *prodOutcome
		for _, g := range rep.Outcomes {
			if g.Bad || g.Environment != o.Environment || !g.rec.before(o.rec) || g.Deployed == d || !isAncestor(ctx, root, g.Deployed, d) || failedBefore[g.Deployed] {
				continue
			}
			if !isOpsKey(g.By) {
				// A person's deploy record never shrinks a range around their own work or review (r2 M5).
				mine := false
				// G itself too (review M4): a person cannot name their own commit as the base.
				for _, c := range append(strings.Fields(gitOutput(ctx, root, "rev-list", g.Deployed+".."+d)), g.Deployed) {
					if _, ok := roles(c, true, g.rec.Pos-1)[g.By]; ok {
						mine = true
						break
					}
				}
				if mine {
					continue
				}
			}
			if base == nil || base.rec.before(g.rec) {
				base = g
			}
		}
		var rng []string
		switch {
		case base != nil:
			o.Base = base.Deployed
			rng = strings.Fields(gitOutput(ctx, root, "rev-list", base.Deployed+".."+d))
		case len(strings.Fields(gitOutput(ctx, root, "rev-list", "--parents", "-n", "1", d))) > 2:
			o.NoBase = true
			rng = strings.Fields(gitOutput(ctx, root, "rev-list", d+"^1.."+d))
		default:
			o.NoBase = true
			rng = []string{d}
		}
		o.RangeSize = len(rng)
		o.inRange = map[string]bool{}
		for i := len(rng) - 1; i >= 0; i-- {
			c := rng[i]
			o.inRange[c] = true
			cl := claims(c)
			k := rep.sigs[c]
			agentSigned := k[0] == sigVerified && isAgentKey(k[1])
			code := codeCommit(c)
			if len(cl) == 0 && (!code || !agentSigned && !commitHasAgent(ctx, root, c)) {
				if code {
					o.Unclaimed = append(o.Unclaimed, c)
				}
				continue
			}
			s := prodSuspect{Commit: c, Subject: printableUnit(strings.TrimSpace(gitOutput(ctx, root, "log", "-1", "--format=%s", c))), Changes: cl, Status: "open"}
			if agentSigned {
				s.Agent = k[1]
			}
			o.Suspects = append(o.Suspects, s)
		}
	}
	// 4. Attributions, dismissals and withdrawals.
	withdrawn := map[string][]*prodRecord{}
	for _, r := range rep.Records {
		if r.Counts && r.Schema == prodWithdrawalSchema {
			withdrawn[r.f("target")] = append(withdrawn[r.f("target")], r)
		}
	}
	// The signer rule for withdrawals is judged against the attributed commit's roles at the
	// withdrawal's own landing; a withdrawal that fails it counts for nothing.
	validWithdrawal := func(digest, to string) bool {
		for _, w := range withdrawn[digest] {
			if isMachineKey(w.By) || isOpsKey(w.By) {
				continue
			}
			if _, held := roles(to, true, w.Pos-1)[w.By]; !held {
				return true
			}
		}
		return false
	}
	ignore := func(r *prodRecord, why string) {
		r.Counts, r.Why = false, why
		rep.Ignored = append(rep.Ignored, r)
	}
	for _, r := range rep.Records {
		if !r.Counts || r.Schema != prodAttributionSchema {
			continue
		}
		o := byDigest[r.f("outcome")]
		to := resolve(r.f("to"))
		switch {
		case o == nil || !o.Bad:
			ignore(r, "its outcome is not a counting bad outcome here")
			continue
		case to == "" || !inHistory(to) || !isAncestor(ctx, root, to, o.Deployed):
			ignore(r, "its commit is not in this history, or not at or before the deployed commit")
			continue
		case isMachineKey(r.By) || isOpsKey(r.By):
			ignore(r, "signed by "+r.By+"; only a person attributes")
			continue
		}
		if role, held := roles(to, false, r.Pos-1)[r.By]; held {
			ignore(r, fmt.Sprintf("%s is %s of %s; nobody attributes their own work", r.By, rolePhrase(role), short(to, 12)))
			continue
		}
		if r.f("outside_range") != "true" && !o.inRange[to] {
			ignore(r, short(to, 12)+" is outside the outcome's range and the record does not say --outside-range")
			continue
		}
		if validWithdrawal(r.Digest, to) {
			continue
		}
		a := &prodAttribution{Name: r.Name, Digest: r.Digest, Outcome: o.Name, To: to, By: r.By, Reason: r.f("reason"), Outside: r.f("outside_range") == "true", Landed: r.Landed, Pos: r.Pos, Seq: r.Seq, out: o}
		_ = json.Unmarshal([]byte(r.f("promises")), &a.Promises)
		rep.Attributions = append(rep.Attributions, a)
	}
	// Automatic attribution (§4.3).
	for _, o := range rep.Outcomes {
		if !o.Bad || o.Blame == "" || len(o.Suspects) != 1 || o.Suspects[0].Commit != o.Blame {
			continue
		}
		r := o.rec
		switch {
		case isOpsKey(o.By):
			if !r.policy.AutoAttribute {
				continue
			}
		default:
			if _, held := roles(o.Blame, true, r.Pos-1)[o.By]; held {
				continue
			}
			// G..L^1, not G..D (review M2): the person chose D, so work landed after D counts too.
			span := map[string]bool{}
			for c := range o.inRange {
				span[c] = true
			}
			from := o.Deployed
			if o.Base != "" {
				from = o.Base
			}
			for _, c := range strings.Fields(gitOutput(ctx, root, "rev-list", from+".."+o.Landed+"^1")) {
				span[c] = true
			}
			mine := false
			for c := range span {
				if _, ok := roles(c, true, r.Pos-1)[o.By]; ok {
					mine = true
					break
				}
			}
			if mine {
				continue
			}
		}
		if validWithdrawal(o.Digest, o.Blame) {
			continue
		}
		rep.Attributions = append(rep.Attributions, &prodAttribution{Name: o.Name, Digest: o.Digest, Outcome: o.Name, To: o.Blame, Promises: o.Promises, By: o.By, Reason: firstNonEmpty(o.Reason, "the outcome named this commit"), Automatic: true, Landed: o.Landed, Pos: r.Pos, Seq: r.Seq, out: o})
	}
	sort.SliceStable(rep.Attributions, func(i, j int) bool {
		a, b := rep.Attributions[i], rep.Attributions[j]
		return a.Pos < b.Pos || a.Pos == b.Pos && a.Seq < b.Seq
	})
	for _, a := range rep.Attributions {
		a.Changes = claims(a.To)
		if a.out.Attribution == nil {
			a.out.Attribution = a
		}
	}
	// Clearing suspects (§4.1, r1 H5): a dismissal, or a live attribution of the same outcome, clears
	// only the suspects in which its signer holds no role (reviewers included, at its landing).
	for _, r := range rep.Records {
		if !r.Counts || r.Schema != prodDismissalSchema {
			continue
		}
		o := byDigest[r.f("outcome")]
		if o == nil || !o.Bad || isMachineKey(r.By) || isOpsKey(r.By) {
			ignore(r, "its outcome is not a counting bad outcome here, or it is not a person's")
			continue
		}
		for i := range o.Suspects {
			s := &o.Suspects[i]
			if s.Status != "open" || r.f("all") != "true" && s.Commit != r.f("suspect") {
				continue
			}
			if role, held := roles(s.Commit, true, r.Pos-1)[r.By]; held {
				s.Note = fmt.Sprintf("%s could not dismiss it: %s is %s", r.By, r.By, rolePhrase(role))
				continue
			}
			s.Status, s.By = "dismissed", r.By
		}
	}
	for _, a := range rep.Attributions {
		o := a.out
		for i := range o.Suspects {
			s := &o.Suspects[i]
			if s.Status != "open" {
				continue
			}
			if s.Commit == a.To {
				s.Status, s.By = "attributed", a.By
				continue
			}
			if role, held := roles(s.Commit, true, a.Pos-1)[a.By]; held {
				s.Note = fmt.Sprintf("the attribution by %s cannot clear it: %s is %s", a.By, a.By, rolePhrase(role))
				continue
			}
			s.Status, s.By = "cleared-elsewhere", a.By
		}
	}
	for _, o := range rep.Outcomes {
		for _, s := range o.Suspects {
			if s.Status == "open" {
				rep.open[s.Commit] = append(rep.open[s.Commit], o)
			}
		}
	}
	// 5. Fixed after a failure (§4.4, r2 H1): per attribution and change, a commit F claiming the
	// change, with C a strict ancestor of F, F not at or before D, a person's ACCEPTABLE verdict on F
	// landed after the attribution, and F touching a path C changed (the code that broke).
	for _, a := range rep.Attributions {
		broken := map[string]bool{}
		if ch, err := commitChanges(ctx, root, a.To); err == nil {
			for _, c := range ch {
				broken[c.path] = true
			}
		}
		for _, change := range claims(a.To) {
			for _, v := range verdicts {
				f := v.reviewed
				if v.status != "ACCEPTABLE" || v.pos <= a.Pos || f == a.To || !containsString(claims(f), change) {
					continue
				}
				if !isAncestor(ctx, root, a.To, f) || isAncestor(ctx, root, f, a.out.Deployed) {
					continue
				}
				if _, made := roles(f, false, v.pos)[v.reviewer]; made {
					continue
				}
				touches := false
				if ch, err := commitChanges(ctx, root, f); err == nil {
					for _, c := range ch {
						touches = touches || broken[c.path]
					}
				}
				if touches {
					rep.fixed[a.Name+"\x00"+change] = f
					break
				}
			}
		}
	}
	return rep
}

// prodBodyDigest12 is the first 12 hex characters of the sha256 of the record's unsigned canonical
// body, which names the file (§3).
func prodBodyDigest12(data []byte) string {
	var raw map[string]any
	if json.Unmarshal(data, &raw) != nil {
		return ""
	}
	delete(raw, "signature")
	body, err := canonicalJSON(raw)
	if err != nil {
		return ""
	}
	return sha256Hex(body)[:12]
}

func overlaps(a, b []string) bool {
	for _, x := range a {
		if containsString(b, x) {
			return true
		}
	}
	return false
}

func firstNonEmpty(s ...string) string {
	for _, v := range s {
		if v != "" {
			return v
		}
	}
	return ""
}

// prodWords is how an attribution reads in a reason: "<kind> in <env> at <D12> (<OC12>), attributed
// by <name>: <reason>".
func (a *prodAttribution) words() string {
	who := "attributed by " + a.By
	if a.Automatic {
		who = "named by the outcome, signed by " + a.By
	}
	return fmt.Sprintf("%s in %s at %s (%s), %s: %s", a.out.Kind, a.out.Environment, short(a.out.Deployed, 12), a.out.Name, who, printableUnit(a.Reason))
}

// prodPromise is a promise's production field (§4.4): what broke it, or the suspicion on it.
type prodPromise struct {
	Kind        string `json:"kind"`
	Environment string `json:"environment"`
	Deployed    string `json:"deployed"`
	Outcome     string `json:"outcome"`
	Landed      string `json:"landed"`
	By          string `json:"by,omitempty"`
	Reason      string `json:"reason,omitempty"`
	Attribution string `json:"attribution,omitempty"`
	Digest      string `json:"digest,omitempty"`
	Commit      string `json:"commit"` // the attributed commit, or the open suspect
}

// fillProduction is the production post-pass (§4.4, CLI-INV-172), run after fillCodeSince at the same
// point, so every site that shows promises reads the records of its own point (r1 M4): a live
// attribution makes the promises it names NOT KEPT (production) unless a fix proven after the
// failure restores them; an open suspect labels a PROVEN promise. Spec owners are refused at write
// time by the record commands; counting judges makers, signers and reviewers from git alone, the
// same on every surface.
func fillProduction(ctx context.Context, root, head string, changes []promiseChange) {
	rep := computeProduction(ctx, root, head, nil)
	if !rep.Active || len(rep.Attributions) == 0 && len(rep.open) == 0 {
		return
	}
	for i := range changes {
		pc := &changes[i]
		for j := range pc.Promises {
			p := &pc.Promises[j]
			for _, a := range rep.Attributions {
				if !containsString(a.Changes, pc.Change) || !a.names(pc.Change, p.ID) {
					continue
				}
				view := &prodPromise{Kind: a.out.Kind, Environment: a.out.Environment, Deployed: a.out.Deployed, Outcome: a.out.Name, Landed: a.Landed, By: a.By, Reason: a.Reason, Attribution: a.Name, Digest: a.Digest, Commit: a.To}
				if f := rep.fixedAfter(a, pc.Change); f != "" && p.State == promiseProven {
					p.FixedAfter = fmt.Sprintf("fixed after a production failure (%s) by %s", a.out.Name, short(f, 12))
					continue
				}
				if p.Production == nil {
					p.Production = view
					p.State = promiseNotKept
					p.Why = prodReasonPrefix + " " + a.words()
				}
			}
			if p.State != promiseProven || p.Production != nil {
				continue
			}
			for _, o := range rep.Outcomes {
				for _, s := range o.Suspects {
					if s.Status == "open" && containsString(s.Changes, pc.Change) && p.Suspect == nil {
						p.Suspect = &prodPromise{Kind: o.Kind, Environment: o.Environment, Deployed: o.Deployed, Outcome: o.Name, Landed: o.Landed, Commit: s.Commit}
					}
				}
			}
		}
	}
}

// applyProduction is P11's block in check (§4.5, CLI-INV-173): a PASS or FIXED FORWARD claiming
// commit with a live attribution becomes BLOCKED with the fixed prefix `not kept in production:`,
// unless a fix proven after the failure restored every change the attribution names. A FIXED FORWARD
// commit stands on the review of the commit that fixed it, so it is BLOCKED with that one. With the
// policy failing closed, every passing claiming commit is BLOCKED with the same prefix (r2 M2).
// Records are read at HEAD, the point check judges. classifiedRange runs it for check; bundleCompute
// and computeAudit, which start from classifiedRangeFF, run it themselves. `warranty export` judges at
// the commit (productionExportReason).
func applyProduction(ctx context.Context, root string, lines []checkLine, ff fixedForward) {
	rep := computeProduction(ctx, root, "HEAD", nil)
	for i := range lines {
		l := &lines[i]
		if l.state != checkPass && l.state != checkFixedForward {
			continue
		}
		if why := rep.blockReason(l.commit); why != "" {
			l.state, l.reason = checkBlocked, why
		}
	}
	for i := range lines {
		l := &lines[i]
		if l.state != checkFixedForward {
			continue
		}
		for _, ch := range sortedKeys(ff.by[l.commit]) {
			fixer := ff.by[l.commit][ch].commit
			if why := rep.blockReason(fixer); why != "" {
				l.state = checkBlocked
				l.reason = prodReasonPrefix + " fixed forward by " + short(fixer, 12) + ", which was not kept:" + strings.TrimPrefix(why, prodReasonPrefix)
				break
			}
		}
	}
}

// blockReason is check's production BLOCK reason for commit sha (CLI-INV-173), or "" when production
// truth does not block it: the policy fails closed, or a live attribution breaks it and no fix after
// it restores every change it names.
func (rep *prodReport) blockReason(sha string) string {
	if !rep.Active {
		return ""
	}
	if rep.FailClosed {
		return prodReasonPrefix + " the outcome policy is invalid or removed (" + rep.Problem + "); every passing commit waits until a person fixes it"
	}
	for _, a := range rep.liveOn(sha) {
		restored := len(a.Changes) > 0
		for _, ch := range a.Changes {
			restored = restored && rep.fixedAfter(a, ch) != ""
		}
		if !restored {
			return prodReasonPrefix + " " + a.words()
		}
	}
	return ""
}

// prodOwnersKey carries spec owners to every production surface that holds the ledger (review M1):
// check, warranty export, the fast-lane check, the UI's compute and the audit. Owners are known only
// from the ledger; a surface without one (`report promises`) reads git alone and relies on the
// write-time refusal (CLI-INV-170).
type prodOwnersKey struct{}

func withProdOwners(ctx context.Context, ledger *store.Store) context.Context {
	if ledger == nil {
		return ctx
	}
	return context.WithValue(ctx, prodOwnersKey{}, ownersOf(ledgerOwners(ctx, ledger)))
}

func prodOwnersFrom(ctx context.Context) ownersOf {
	o, _ := ctx.Value(prodOwnersKey{}).(ownersOf)
	return o
}

// productionExportReason is why `warranty export X` refuses commit sha: check's production BLOCK,
// with records read at X itself (§4.5, review H1).
func productionExportReason(ctx context.Context, root, sha string) string {
	return computeProduction(ctx, root, sha, nil).blockReason(sha)
}

// productionAtBase is why a fast-lane verdict stops counting because of production truth at check's
// base (§5, r2 M7): one of its agents' lanes there is paused by suspects, or closed by event 6.
func productionAtBase(ctx context.Context, root, base string, agents []string) string {
	if !computeProduction(ctx, root, base, nil).Active {
		return ""
	}
	lanes := computeLanes(ctx, root, base, nil)
	for _, k := range agents {
		l := lanes.lane(k)
		if l == nil {
			continue
		}
		if l.prodPause != "" {
			return k + "'s lane at the base is paused: " + l.prodPause + "; ask a person to review it"
		}
		for _, e := range l.Events {
			if e.Kind == closeProduction && l.State == laneClosed {
				return k + "'s lane at the base is closed: " + e.Words + "; ask a person to review it"
			}
		}
	}
	return ""
}

// benchProduction is one entry of the Review bench's Production section (§6).
type benchProduction struct {
	Title       string                `json:"title"`
	Attribution string                `json:"attribution,omitempty"`
	Lines       []benchProductionLine `json:"lines"`
}

type benchProductionLine struct {
	Commit   string   `json:"commit"`
	Subject  string   `json:"subject"`
	Status   string   `json:"status"`
	Commands []string `json:"commands,omitempty"`
}

// productionBench lists, at head, every bad outcome with an open suspect and every live attribution,
// newest first, with the `record` commands a person runs with their own key (it never signs).
func productionBench(ctx context.Context, root, head string) []benchProduction {
	rep := computeProduction(ctx, root, head, nil)
	if !rep.Active {
		return nil
	}
	var out []benchProduction
	for i := len(rep.Outcomes) - 1; i >= 0; i-- {
		o := rep.Outcomes[i]
		if !o.Bad {
			continue
		}
		e := benchProduction{Title: fmt.Sprintf("%s in %s at %s (%s)", o.Kind, o.Environment, short(o.Deployed, 12), o.Name)}
		open := false
		for _, s := range o.Suspects {
			l := benchProductionLine{Commit: s.Commit, Subject: s.Subject, Status: s.Status}
			if s.Status == "open" {
				open = true
				l.Status = "open suspect"
				l.Commands = []string{
					fmt.Sprintf("proofbound record attribution %s --to %s --reason \"…\" --commit", o.Name, short(s.Commit, 12)),
					fmt.Sprintf("proofbound record dismissal %s --suspect %s --reason \"…\" --commit", o.Name, short(s.Commit, 12)),
				}
			}
			if s.Note != "" {
				l.Status += " (" + s.Note + ")"
			}
			e.Lines = append(e.Lines, l)
		}
		if a := o.Attribution; a != nil {
			e.Attribution = "Attributed: " + a.words() + ". Withdraw: proofbound record withdrawal " + a.Name + " --reason \"…\" --commit"
		}
		if open || o.Attribution != nil {
			out = append(out, e)
		}
	}
	return out
}

// productionNowItems are Now's production items at head (§6): one per bad outcome with open suspects,
// and one when the policy fails closed. A promise NOT KEPT (production) is already a NOT KEPT item.
func productionNowItems(ctx context.Context, root, base, head string) []nowItem {
	rep := computeProduction(ctx, root, head, nil)
	if !rep.Active {
		return nil
	}
	var items []nowItem
	if rep.FailClosed {
		items = append(items, nowItem{Kind: "production", Title: "The outcome policy is invalid or removed",
			Why: rep.Problem + ": every agent lane is paused and every passing change is blocked until a person fixes " + prodPolicyPath + ".", Command: "proofbound report outcomes", Link: uiLink(base, "/review", "#", "production")})
	}
	for i := len(rep.Outcomes) - 1; i >= 0; i-- {
		o := rep.Outcomes[i]
		n := 0
		for _, s := range o.Suspects {
			if s.Status == "open" {
				n++
			}
		}
		if n == 0 {
			continue
		}
		items = append(items, nowItem{Kind: "production", Title: fmt.Sprintf("%s in %s at %s: %d open suspects", o.Kind, o.Environment, short(o.Deployed, 12), n),
			Why:     "A person who did not work on a suspect attributes the outcome or dismisses it; until then, its agents' lanes are paused.",
			Command: "proofbound report outcomes", Link: uiLink(base, "/review", "#", "production"), Commit: o.Deployed})
	}
	return items
}

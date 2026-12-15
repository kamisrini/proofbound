package cli

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"

	intentsdd "github.com/kamisrini/proofbound/kernel/internal/connector/intent/sdd"
	"github.com/kamisrini/proofbound/kernel/internal/projections"
	"github.com/kamisrini/proofbound/kernel/internal/store"
	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// Business acceptance (docs/plans/business-acceptance-spec.md, VD-business-acceptance-signoff-z4n8rr,
// CLI-INV-116..120): a spec owner signs, per change, whether the change did what they asked.

const (
	acceptanceConfigPath = ".proofbound/acceptance.json"
	accSchema            = "proofbound.acceptance-record.v1"
	accMaxComment        = 300

	accAccepted      = "ACCEPTED"
	accNotWhatIMeant = "NOT_WHAT_I_MEANT"
	accCantTell      = "CANT_TELL"

	accOff      = "off"
	accOptional = "optional"
	accRequired = "required"
)

// accRecordPath is where a change's acceptance at its newest commit n lives.
func accRecordPath(n string) string { return verdictsDir + "ACC-" + n[:12] + ".json" }

// accDecision is one promise's decision in an ACC record.
type accDecision struct {
	RequirementID     string `json:"requirement_id"`
	RequirementSHA256 string `json:"requirement_sha256"`
	ObligationID      string `json:"obligation_id"`
	Decision          string `json:"decision"`
	Comment           string `json:"comment"`
	// SawItWork and SawNote are the spec owner's "I saw it work myself" (VD-see-it-yourself-vqbw6s,
	// CLI-INV-135): recorded, never counted; omitted when not marked, so older records keep their bytes.
	SawItWork bool   `json:"saw_it_work,omitempty"`
	SawNote   string `json:"saw_note,omitempty"`
}

// acceptanceConfig is .proofbound/acceptance.json.
type acceptanceConfig struct {
	Default string            `json:"default"`
	Specs   map[string]string `json:"specs"`
}

func accLevelValid(v string) bool { return v == accOff || v == accOptional || v == accRequired }

func accRank(v string) int {
	switch v {
	case accRequired:
		return 2
	case accOptional:
		return 1
	}
	return 0
}

// parseAcceptanceConfig reads the setting strictly (CLI-INV-116).
func parseAcceptanceConfig(raw []byte) (acceptanceConfig, error) {
	var cfg acceptanceConfig
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil || dec.More() {
		return cfg, fmt.Errorf("%s is not valid JSON of the expected shape", acceptanceConfigPath)
	}
	if cfg.Default == "" {
		cfg.Default = accOff
	}
	if !accLevelValid(cfg.Default) {
		return cfg, fmt.Errorf("%s: default must be off, optional or required", acceptanceConfigPath)
	}
	for k, v := range cfg.Specs {
		switch {
		case k == "" || strings.Contains(k, intentsdd.SliceSep):
			return cfg, fmt.Errorf("%s: %q is not a change name (a slice is set through its change)", acceptanceConfigPath, printableUnit(k))
		case !accLevelValid(v):
			return cfg, fmt.Errorf("%s: %q must be off, optional or required", acceptanceConfigPath, printableUnit(k))
		}
	}
	return cfg, nil
}

// level is the setting's value for a claimed change name (a slice takes its change's value).
func (c acceptanceConfig) level(change string) string {
	base, _, _ := strings.Cut(change, intentsdd.SliceSep)
	if v, ok := c.Specs[base]; ok {
		return v
	}
	return c.Default
}

// personVersionAt is path as a person last committed it at or before rev: versions written, changed or
// deleted by a commit that names a coding agent are skipped (as agentSettings). found is false when
// no person committed one or a person deleted it; skipped says an agent's version was passed over.
func personVersionAt(ctx context.Context, root, rev, path string) (raw []byte, found, skipped bool) {
	for _, c := range strings.Fields(gitOutput(ctx, root, "--literal-pathspecs", "log", "--format=%H", "--end-of-options", rev, "--", path)) {
		if commitHasAgent(ctx, root, c) {
			skipped = true
			continue
		}
		data, err := gitBytes(ctx, root, "show", c+":"+path)
		if err != nil {
			return nil, false, skipped
		}
		return data, true, skipped
	}
	return nil, false, skipped
}

// acceptanceSettingAt is the setting at rev: absent is the default (off for every change).
func acceptanceSettingAt(ctx context.Context, root, rev string) (acceptanceConfig, error) {
	raw, found, _ := personVersionAt(ctx, root, rev, acceptanceConfigPath)
	if !found {
		return acceptanceConfig{Default: accOff}, nil
	}
	return parseAcceptanceConfig(raw)
}

// acceptanceLevel is CLI-INV-116's value for change over base..head: read at both, the stricter
// applies; invalid at head fails closed (problem); invalid at the base and valid at head, head's
// value alone (a pull request may repair a broken file).
func acceptanceLevel(ctx context.Context, root, base, head, change string) (level, problem string) {
	hc, herr := acceptanceSettingAt(ctx, root, head)
	if herr != nil {
		return accRequired, "acceptance setting invalid: " + herr.Error()
	}
	if base == "" {
		return hc.level(change), ""
	}
	bc, berr := acceptanceSettingAt(ctx, root, base)
	if berr != nil {
		return hc.level(change), ""
	}
	b, h := bc.level(change), hc.level(change)
	if accRank(b) > accRank(h) {
		return b, ""
	}
	return h, ""
}

// accTarget is one promise a commit claims, with its requirement's spec path and owner.
type accTarget struct {
	RequirementID, RequirementSHA, ObligationID, Statement, Path, Owner string
}

// acceptanceTargets are the promises commit n claims, from the ledger (projections applied).
func acceptanceTargets(ctx context.Context, ledger *store.Store, n string) ([]accTarget, string, error) {
	var out []accTarget
	intentSHA := ""
	err := ledger.WithTx(ctx, func(ctx context.Context, tx *store.Tx) error {
		rows, err := tx.Query(ctx, `SELECT t.requirement_id, t.requirement_artifact_sha256, t.obligation_id, COALESCE(o.statement,''), COALESCE((SELECT e.payload->>'artifact_path' FROM events e WHERE e.kind='requirement.recorded' AND e.payload->>'requirement_id'=t.requirement_id AND e.payload->>'artifact_sha256'=t.requirement_artifact_sha256 LIMIT 1),''), COALESCE((SELECT e.payload->>'declared_owner' FROM events e WHERE e.kind='requirement.recorded' AND e.payload->>'requirement_id'=t.requirement_id AND e.payload->>'artifact_sha256'=t.requirement_artifact_sha256 LIMIT 1),''), ci.intent_artifact_sha256 FROM commit_intents_view ci JOIN intent_targets_view t ON t.intent_source='intent.'||ci.provider AND t.intent_id=ci.intent_id AND t.intent_artifact_sha256=ci.intent_artifact_sha256 LEFT JOIN requirement_obligations_view o ON o.source=t.requirement_source AND o.requirement_id=t.requirement_id AND o.artifact_sha256=t.requirement_artifact_sha256 AND o.obligation_id=t.obligation_id WHERE ci.commit_sha=$1 ORDER BY t.requirement_id, t.obligation_id`, n)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var t accTarget
			var ci string
			if err := rows.Scan(&t.RequirementID, &t.RequirementSHA, &t.ObligationID, &t.Statement, &t.Path, &t.Owner, &ci); err != nil {
				return err
			}
			if intentSHA == "" {
				intentSHA = ci
			} else if intentSHA != ci {
				intentSHA = "several"
			}
			out = append(out, t)
		}
		return rows.Err()
	})
	return out, intentSHA, err
}

// changeGroups are the range's claiming lines grouped by the one change each claims.
func changeGroups(ctx context.Context, root string, lines []checkLine) (map[string][]int, []string) {
	groups := map[string][]int{}
	var order []string
	for i, l := range lines {
		if l.malformed != "" {
			continue
		}
		names, _ := claimLines(gitOutput(ctx, root, "log", "-1", "--format=%B", l.commit))
		if len(names) != 1 {
			continue
		}
		ch := strings.TrimPrefix(names[0], "sdd:")
		if _, seen := groups[ch]; !seen {
			order = append(order, ch)
		}
		groups[ch] = append(groups[ch], i)
	}
	return groups, order
}

// newestOf is CLI-INV-118's N: the claiming commit every other one of the group is an ancestor of,
// "" when there is none (two branches claiming the change were merged).
func newestOf(ctx context.Context, root string, lines []checkLine, group []int) string {
	for _, i := range group {
		c := lines[i].commit
		all := true
		for _, j := range group {
			if j != i && !isAncestor(ctx, root, lines[j].commit, c) {
				all = false
				break
			}
		}
		if all {
			return c
		}
	}
	return ""
}

// acceptanceEnv is what judging acceptances over one range reads once.
type acceptanceEnv struct {
	root, base, head string
	ledger           *store.Store
	sr               *signedRange
	// targetsOf, when set, gives a commit's promises and its change intent's digest instead of the
	// ledger: from its signed warranty, for a reader who has no ledger (CLI-INV-209).
	targetsOf func(n string) ([]accTarget, string)
}

func newAcceptanceEnv(ctx context.Context, root string, ledger *store.Store, base string) (*acceptanceEnv, error) {
	head, err := resolveCommit(ctx, root, "HEAD")
	if err != nil {
		return nil, err
	}
	sr, err := newSignedRange(ctx, root, base)
	if err != nil {
		return nil, err
	}
	return &acceptanceEnv{root: root, base: base, head: head, ledger: ledger, sr: sr}, nil
}

// baseOwners is CLI-INV-117's owner set: for each of the targets' spec paths, the owner the profile maps
// it to at the base, which must equal HEAD's and the requirement revision's own (a profile edited and
// restored inside the range binds a revision with another owner: code review H1); changed is true
// otherwise, or with no profile at the base.
func (e *acceptanceEnv) baseOwners(ctx context.Context, targets []accTarget) (owners []string, changed bool) {
	baseRaw := headBlob(ctx, e.root, e.base, intentsdd.ProfilePath)
	headRaw := headBlob(ctx, e.root, e.head, intentsdd.ProfilePath)
	if baseRaw == nil || headRaw == nil {
		return nil, true
	}
	for _, t := range targets {
		b, bok := intentsdd.OwnerOf(baseRaw, t.Path)
		h, hok := intentsdd.OwnerOf(headRaw, t.Path)
		if !bok || !hok || b != h || t.Owner != b {
			return nil, true
		}
		if !containsString(owners, b) {
			owners = append(owners, b)
		}
	}
	return owners, false
}

// acceptorProblem is CLI-INV-117's key and independence rules for an acceptor by and its key at HEAD
// ("" when they hold), shared by check and the Acceptance page (code review M2).
func (e *acceptanceEnv) acceptorProblem(ctx context.Context, by string, owners, members []string) string {
	headKey := e.sr.headKeys[by]
	if headKey == nil {
		return "acceptance key missing at HEAD"
	}
	if baseKey := e.sr.baseKeys[by]; baseKey == nil || !baseKey.Equal(headKey) {
		return "acceptance key not declared at the base: " + printableUnit(by) + " (added or changed in this range; declare it in an earlier pull request)"
	}
	for _, keys := range []map[string]ed25519.PublicKey{e.sr.baseKeys, e.sr.headKeys} {
		for other, k := range keys {
			if other != by && bytes.Equal(k, headKey) {
				return "acceptance key shared by two names"
			}
		}
	}
	if !containsString(keyNames(owners), by) {
		return "acceptance not by a spec owner"
	}
	for _, c := range members {
		roles := e.sr.commitRoles(ctx, c, nil)
		role, ok := roles[by]
		if !ok {
			for holder, r := range roles {
				if k := e.sr.headKeys[holder]; k != nil && k.Equal(headKey) {
					role, ok = r, true
				}
			}
		}
		if ok {
			return "acceptance not independent: " + printableUnit(by) + " is " + rolePhrase(role) + " of this change"
		}
	}
	return ""
}

// acceptanceReason is CLI-INV-118's table for change, its claiming commits members (all of the
// group) and its newest commit n: "" when n's ACC record accepts every promise n claims.
func (e *acceptanceEnv) acceptanceReason(ctx context.Context, change, n string, members []string) (string, []accDecision, string) {
	if n == "" {
		return "acceptance needs one newest commit of the change: claim it in a commit after the merge", nil, ""
	}
	var targets []accTarget
	var intentSHA string
	var err error
	if e.targetsOf != nil {
		targets, intentSHA = e.targetsOf(n)
	} else {
		targets, intentSHA, err = acceptanceTargets(ctx, e.ledger, n)
	}
	if err != nil || len(targets) == 0 {
		return "acceptance missing: a spec owner signs it on the Acceptance page", nil, ""
	}
	owners, changed := e.baseOwners(ctx, targets)
	if changed {
		return "acceptance owner changed in this range", nil, ""
	}
	path := accRecordPath(n)
	for _, c := range e.sr.changed {
		if c.path != path {
			continue
		}
		at := e.sr.headEntry(ctx, c.path)
		if at == "" {
			return "acceptance deleted in this range", nil, ""
		}
		if c.reverted(at) {
			return "acceptance reverted in this range", nil, ""
		}
	}
	oid := e.sr.headEntry(ctx, path)
	data := e.sr.blob(ctx, oid)
	if oid == "" || data == nil {
		return "acceptance missing: a spec owner signs it on the Acceptance page", nil, ""
	}
	fields, err := verifyRecord(data, accSchema, e.sr.headKeys)
	if err != nil {
		switch {
		case strings.Contains(err.Error(), "malformed signature"):
			return "acceptance not signed", nil, ""
		case strings.Contains(err.Error(), "has no key declared"):
			return "acceptance key missing at HEAD", nil, ""
		}
		return "acceptance signature does not verify", nil, ""
	}
	if fields["commit"] != n || fields["change"] != change || fields["change_intent_sha256"] != intentSHA {
		return "acceptance is of another commit", nil, ""
	}
	by := fields["by"]
	if why := e.acceptorProblem(ctx, by, owners, members); why != "" {
		return why, nil, by
	}
	var decisions []accDecision
	if err := json.Unmarshal([]byte(fields["decisions"]), &decisions); err != nil {
		return "acceptance signature does not verify", nil, by
	}
	byKey := map[string]accDecision{}
	for _, d := range decisions {
		byKey[d.RequirementID+"\x00"+d.ObligationID] = d
	}
	for _, t := range targets {
		d, ok := byKey[t.RequirementID+"\x00"+t.ObligationID]
		id := strings.TrimPrefix(t.ObligationID, "O-")
		switch {
		case !ok:
			return "acceptance does not cover " + id, decisions, by
		case d.RequirementSHA256 != t.RequirementSHA:
			return "acceptance is of other words for " + id, decisions, by
		case d.Decision == accNotWhatIMeant:
			return "not accepted: " + id + " Not what I meant: " + printableUnit(d.Comment), decisions, by
		case d.Decision == accCantTell:
			return "not accepted: " + id + " Can't tell: " + printableUnit(d.Comment), decisions, by
		case d.Decision != accAccepted:
			return "acceptance signature does not verify", decisions, by
		}
	}
	return "", decisions, by
}

// applyAcceptance is CLI-INV-119 for check, the Audit room and the bundle: after the review rules and
// FIXED FORWARD, every passing claiming commit of a `required` change whose newest commit's acceptance
// fails is BLOCKED with the reason. classifiedRangeFF never applies it, so a commit blocked only for
// acceptance still counts as passing its review for CLI-INV-95/97.
func applyAcceptance(ctx context.Context, root string, ledger *store.Store, base string, lines []checkLine) error {
	if len(lines) == 0 {
		return nil
	}
	// Never fail open on a base given by name (code review H2).
	if !sha40RE.MatchString(base) {
		sha, err := resolveCommit(ctx, root, base)
		if err != nil {
			return fmt.Errorf("acceptance: base %q: %v", printableUnit(base), err)
		}
		base = sha
	}
	head, err := resolveCommit(ctx, root, "HEAD")
	if err != nil {
		return err
	}
	// No setting anywhere in the history at base or HEAD: nothing to judge (code review L1).
	if gitOutput(ctx, root, "--literal-pathspecs", "log", "-1", "--format=%H", "--end-of-options", head, "--", acceptanceConfigPath) == "" &&
		gitOutput(ctx, root, "--literal-pathspecs", "log", "-1", "--format=%H", "--end-of-options", base, "--", acceptanceConfigPath) == "" {
		return nil
	}
	groups, order := changeGroups(ctx, root, lines)
	var env *acceptanceEnv
	for _, ch := range order {
		level, problem := acceptanceLevel(ctx, root, base, head, ch)
		if level != accRequired {
			continue
		}
		reason := problem
		if reason == "" {
			if env == nil {
				if err := applyProjection(ctx, projections.New(), ledger); err != nil {
					return err
				}
				if env, err = newAcceptanceEnv(ctx, root, ledger, base); err != nil {
					return err
				}
			}
			var members []string
			for _, i := range groups[ch] {
				members = append(members, lines[i].commit)
			}
			reason, _, _ = env.acceptanceReason(ctx, ch, newestOf(ctx, root, lines, groups[ch]), members)
		}
		if reason == "" {
			continue
		}
		for _, i := range groups[ch] {
			if lines[i].state == checkPass || lines[i].state == checkFixedForward {
				lines[i].state, lines[i].reason = checkBlocked, reason
			}
		}
	}
	return nil
}

// acceptanceState is a change's acceptance over base..HEAD for the page, export and the warranty: its
// level, its newest commit, the reason ("" when every promise is accepted), the decisions and the
// acceptor.
type acceptanceState struct {
	Change, Level, N, Reason, By string
	Decisions                    []accDecision
	Members                      []string
}

// acceptanceFor computes acceptanceState, remembered per repository state, base and change (code
// review M3: export, the warranty and the page ask the same question more than once).
func acceptanceFor(ctx context.Context, root string, ledger *store.Store, base, change string) (acceptanceState, error) {
	key := fmt.Sprintf("%s\x00%x\x00%s\x00%s", root, uiRepoFingerprint(ctx, root), base, change)
	accMemoMu.Lock()
	st, ok := accMemo[key]
	accMemoMu.Unlock()
	if ok {
		return st, nil
	}
	st, err := acceptanceCompute(ctx, root, ledger, base, change)
	if err == nil {
		accMemoMu.Lock()
		if len(accMemo) > 64 {
			accMemo = map[string]acceptanceState{}
		}
		accMemo[key] = st
		accMemoMu.Unlock()
	}
	return st, err
}

var (
	accMemoMu sync.Mutex
	accMemo   = map[string]acceptanceState{}
)

func acceptanceCompute(ctx context.Context, root string, ledger *store.Store, base, change string) (acceptanceState, error) {
	st := acceptanceState{Change: change}
	lines, err := classifiedRange(ctx, root, ledger, base)
	if err != nil {
		return st, err
	}
	head, err := resolveCommit(ctx, root, "HEAD")
	if err != nil {
		return st, err
	}
	level, problem := acceptanceLevel(ctx, root, base, head, change)
	st.Level = level
	groups, _ := changeGroups(ctx, root, lines)
	group := groups[change]
	if len(group) == 0 {
		return st, errors.New("no commit in this range claims sdd:" + printableUnit(change))
	}
	for _, i := range group {
		st.Members = append(st.Members, lines[i].commit)
	}
	st.N = newestOf(ctx, root, lines, group)
	if problem != "" {
		st.Reason = problem
		return st, nil
	}
	if err := applyProjection(ctx, projections.New(), ledger); err != nil {
		return st, err
	}
	env, err := newAcceptanceEnv(ctx, root, ledger, base)
	if err != nil {
		return st, err
	}
	st.Reason, st.Decisions, st.By = env.acceptanceReason(ctx, change, st.N, st.Members)
	return st, nil
}

// accRecordBytes builds and signs an ACC record (CLI-INV-118).
func accRecordBytes(n, change, intentSHA, by string, decisions []accDecision, key ed25519.PrivateKey, at string) ([]byte, error) {
	sort.Slice(decisions, func(i, j int) bool {
		return decisions[i].RequirementID+"\x00"+decisions[i].ObligationID < decisions[j].RequirementID+"\x00"+decisions[j].ObligationID
	})
	ds, err := canonicalJSON(decisions)
	if err != nil {
		return nil, err
	}
	pub := key.Public().(ed25519.PublicKey)
	return signRecord(map[string]any{"schema": accSchema, "commit": n, "change": change, "change_intent_sha256": intentSHA,
		"by": by, "key": pbwarranty.Fingerprint(pub), "at": at, "decisions": string(ds)}, key)
}

// checkAccComment is CLI-INV-118's comment rule.
func checkAccComment(decision, comment string) error {
	switch decision {
	case accAccepted:
	case accNotWhatIMeant, accCantTell:
		if strings.TrimSpace(comment) == "" {
			return errors.New("say what you meant, or what would let you tell, in the comment")
		}
	default:
		return errors.New("each promise needs a decision: Accepted, Not what I meant, or Can't tell")
	}
	if len([]rune(comment)) > accMaxComment || strings.ContainsAny(comment, "\n\r\x00") {
		return fmt.Errorf("a comment is one line of at most %d characters", accMaxComment)
	}
	return nil
}

// checkAccSaw is CLI-INV-135's note rule: a note only with "I saw it work myself", one line of at most
// accMaxComment characters.
func checkAccSaw(seen bool, note string) error {
	if strings.TrimSpace(note) != "" && !seen {
		return errors.New(`a note on what you saw needs "I saw it work myself" ticked`)
	}
	if len([]rune(note)) > accMaxComment || strings.ContainsAny(note, "\n\r\x00") {
		return fmt.Errorf("a note on what you saw is one line of at most %d characters", accMaxComment)
	}
	return nil
}

// changeOfCommit is the one change commit sha claims, "" when it claims none or several.
func changeOfCommit(ctx context.Context, root, sha string) string {
	names, malformed := claimLines(gitOutput(ctx, root, "log", "-1", "--format=%B", sha))
	if len(names) != 1 || len(malformed) > 0 {
		return ""
	}
	return strings.TrimPrefix(names[0], "sdd:")
}

// exportAcceptanceReason is CLI-INV-119 for `warranty export`: check's acceptance reason for sha's
// change over base..HEAD when it is `required`, else "".
func exportAcceptanceReason(ctx context.Context, root string, ledger *store.Store, sha, base string) (string, error) {
	change := changeOfCommit(ctx, root, sha)
	if change == "" {
		return "", nil
	}
	head, err := resolveCommit(ctx, root, "HEAD")
	if err != nil {
		return "", err
	}
	if level, problem := acceptanceLevel(ctx, root, base, head, change); problem != "" {
		return problem, nil
	} else if level != accRequired {
		return "", nil
	}
	st, err := acceptanceFor(ctx, root, ledger, base, change)
	if err != nil {
		return "", err
	}
	return st.Reason, nil
}

// citeAcceptance is CLI-INV-120: N's own warranty cites N's ACC record when the change is optional or
// required and every promise is accepted; any other warranty, or a failing acceptance, cites none.
func citeAcceptance(ctx context.Context, root string, ledger *store.Store, base, sha string, b *pbwarranty.Body) error {
	change := changeOfCommit(ctx, root, sha)
	if change == "" || headBlob(ctx, root, "HEAD", accRecordPath(sha)) == nil {
		return nil
	}
	st, err := acceptanceFor(ctx, root, ledger, base, change)
	if err != nil || st.Level == accOff || st.N != sha || st.Reason != "" {
		return nil // never fails the warranty: an acceptance that does not hold is simply not cited
	}
	data := headBlob(ctx, root, "HEAD", accRecordPath(sha))
	b.Records = append(b.Records, pbwarranty.RecordRef{Path: accRecordPath(sha), SHA256: sha256Hex(data)})
	sort.Slice(b.Records, func(i, j int) bool { return b.Records[i].Path < b.Records[j].Path })
	b.Schema = pbwarranty.SchemaV2
	return nil
}

// citedAcceptanceProblem is CLI-INV-120 for `warranty verify --repo`: a cited ACC record (already
// checked as a cited record) is signed by an owner of a requirement the body targets, and accepts
// every promise the body's change intent targets. Independence is enforced by check and export.
func citedAcceptanceProblem(data []byte, b pbwarranty.Body) string {
	var f struct {
		By        string `json:"by"`
		Change    string `json:"change"`
		Intent    string `json:"change_intent_sha256"`
		Decisions string `json:"decisions"`
	}
	if json.Unmarshal(data, &f) != nil {
		return "the cited acceptance cannot be read"
	}
	owner := false
	for _, r := range b.Requirements {
		owner = owner || pbwarranty.KeyName(r.DeclaredOwner) == f.By
	}
	if !owner {
		return "the cited acceptance is not by a spec owner"
	}
	if f.Change != b.ChangeName || f.Intent != b.ChangeIntent.ArtifactSHA256 {
		return "the cited acceptance is of another change"
	}
	var ds []accDecision
	if json.Unmarshal([]byte(f.Decisions), &ds) != nil {
		return "the cited acceptance cannot be read"
	}
	got := map[string]accDecision{}
	for _, d := range ds {
		got[d.RequirementID+"\x00"+d.ObligationID] = d
	}
	for _, t := range b.ChangeIntent.Targets {
		for _, id := range t.ObligationIDs {
			d, ok := got[t.RecordID+"\x00"+id]
			if !ok || d.Decision != accAccepted || d.RequirementSHA256 != t.ArtifactSHA256 {
				return "the cited acceptance does not accept " + strings.TrimPrefix(id, "O-")
			}
		}
	}
	return ""
}

// acceptedBy is " accepted_by=<name>" for `warranty verify`'s VALID line when the body cites an
// acceptance (CLI-INV-120; verify has already checked it), "" otherwise, so other lines are unchanged.
func acceptedBy(ctx context.Context, repo string, b pbwarranty.Body) string {
	if by := acceptorOf(ctx, repo, b); by != "" {
		return " accepted_by=" + printableUnit(by)
	}
	return ""
}

// acceptorOf is the raw name in the ACC record b cites, read at repo's HEAD ("" when none); the
// bundle's index.json stores it unescaped, as it stores reviewers (code review L3).
func acceptorOf(ctx context.Context, repo string, b pbwarranty.Body) string {
	for _, ref := range b.Records {
		if strings.HasPrefix(ref.Path, verdictsDir+"ACC-") && repo != "" {
			return acceptorAtDigest(ctx, repo, ref)
		}
	}
	return ""
}

// acceptorAtDigest is the `by` of a cited ACC record read at HEAD, only when its bytes are the ones the
// warranty cites (closing LOW-4 of DEF-R2-RESTART-LOWS-001, CLI-INV-125); otherwise nobody.
func acceptorAtDigest(ctx context.Context, repo string, ref pbwarranty.RecordRef) string {
	by, _ := acceptanceAtDigest(ctx, repo, ref)
	return by
}

// acceptanceAtDigest is acceptorAtDigest's record read once: its acceptor and the promises the owner
// marked "I saw it work myself", each "<id>" or "<id> (<note>)" (CLI-INV-135); nothing at another digest.
// targets, when given, keeps only the marks of those obligation ids (code review LOW-6).
func acceptanceAtDigest(ctx context.Context, repo string, ref pbwarranty.RecordRef, targets ...string) (string, []string) {
	data := headBlob(ctx, repo, "HEAD", ref.Path)
	if data == nil {
		return "", nil
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != ref.SHA256 {
		return "", nil
	}
	var f struct {
		By        string `json:"by"`
		Decisions string `json:"decisions"`
	}
	if json.Unmarshal(data, &f) != nil {
		return "", nil
	}
	var ds []accDecision
	_ = json.Unmarshal([]byte(f.Decisions), &ds)
	var seen []string
	for _, d := range ds {
		if len(targets) > 0 && !containsString(targets, d.ObligationID) {
			continue
		}
		if d.SawItWork {
			id := printableUnit(strings.TrimPrefix(d.ObligationID, "O-"))
			if note := strings.TrimSpace(d.SawNote); note != "" {
				id += " (" + printableUnit(note) + ")"
			}
			seen = append(seen, id)
		}
	}
	return printableUnit(f.By), seen
}

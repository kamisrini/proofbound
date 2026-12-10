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
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	connectorintent "github.com/kamisrini/proofbound/kernel/internal/connector/intent"
	connectorreviews "github.com/kamisrini/proofbound/kernel/internal/connector/reviews"
	"github.com/kamisrini/proofbound/kernel/internal/store"
	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// `proofbound review fast-lane` (P9 §4, CLI-INV-151, CLI-INV-152, CLI-INV-157): three steps, for
// three CI jobs on fresh runners.
//   --sweep-out <file>   the sweep job: runs C11 over the unit (the change's own code; sandbox it).
//   --sweep <file> --answers-out <file> [--base <rev>]   the verify job: eligibility, independence,
//                        the verifier's command on the draft's questions. Never runs the change.
//   --seal <file>        the seal job: re-derives everything and, only when every promise is Kept,
//                        signs with the fl- key. Never runs the change, nor a model.
// Exit codes: 0 sealed (or the step's file written), 1 an error, 2 not eligible, 3 declined (any reply
// but every promise Kept), 4 not independent.

const (
	exitNotEligible    = 2
	exitDeclined       = 3
	exitNotIndependent = 4
)

// exitCodeError makes run exit with code after printing the error.
type exitCodeError struct {
	code int
	err  error
}

func (e exitCodeError) Error() string { return e.err.Error() }
func (e exitCodeError) Unwrap() error { return e.err }

func exitWith(code int, format string, a ...any) error {
	return exitCodeError{code: code, err: fmt.Errorf(format, a...)}
}

// fastLaneArgs is a parsed `review fast-lane` command line.
type fastLaneArgs struct {
	unit, sweepOut, sweep, answersOut, seal, base, runID string
}

// parseFastLaneArgs accepts exactly one of the three modes.
func parseFastLaneArgs(args []string) (fastLaneArgs, bool) {
	if len(args) < 3 || args[0] != "review" || args[1] != "fast-lane" || args[2] == "" || strings.HasPrefix(args[2], "-") || !flagsOK(args[3:], "--sweep-out", "--sweep", "--answers-out", "--seal", "--base", "--run-id") {
		return fastLaneArgs{}, false
	}
	rest := args[3:]
	a := fastLaneArgs{unit: args[2], sweepOut: flagValue(rest, "--sweep-out"), sweep: flagValue(rest, "--sweep"), answersOut: flagValue(rest, "--answers-out"), seal: flagValue(rest, "--seal"), base: flagValue(rest, "--base"), runID: flagValue(rest, "--run-id")}
	switch {
	case a.sweepOut != "":
		return a, a.sweep == "" && a.answersOut == "" && a.seal == "" && a.base == ""
	case a.answersOut != "":
		return a, a.sweep != "" && a.seal == ""
	case a.seal != "":
		return a, a.sweep == "" && a.base == ""
	}
	return a, false
}

// flSweep is the sweep job's outcome, bound to the unit's commit ids.
type flSweep struct {
	Schema  string      `json:"schema"`
	Commit  string      `json:"commit"`
	Commits []string    `json:"commits"`
	From    string      `json:"from"`
	Run     string      `json:"run,omitempty"`
	Tests   testsResult `json:"tests"`
}

// flAnswers is the verify job's outcome: the sweep it used, the base it ran against and the
// verifier's checked reply, bound to the unit's commit ids. Outcome is "kept" or "declined".
type flAnswers struct {
	Schema       string     `json:"schema"`
	Commit       string     `json:"commit"`
	Commits      []string   `json:"commits"`
	From         string     `json:"from"`
	Base         string     `json:"base"`
	Sweep        flSweep    `json:"sweep"`
	Verifier     string     `json:"verifier"`
	Family       string     `json:"family"`
	Command      []string   `json:"command"`
	Model        string     `json:"model"`
	Session      string     `json:"session,omitempty"`
	Seen         string     `json:"seen"`
	PromptSHA256 string     `json:"prompt_sha256"`
	Answer       agentReply `json:"answer"`
	Run          string     `json:"run,omitempty"`
	Outcome      string     `json:"outcome"`
	Why          string     `json:"why,omitempty"`
	At           string     `json:"at"`
}

func runID(flag string) string {
	if flag != "" {
		return flag
	}
	return os.Getenv("GITHUB_RUN_ID")
}

// readJSONStrict reads path into v, refusing unknown fields.
func readJSONStrict(path string, v any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("%s: %v", path, err)
	}
	return nil
}

func writeJSONFile(path string, v any) error {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o644)
}

// bound checks a step file names exactly the unit's commits.
func bound(u flUnit, commit, from string, commits []string) error {
	if commit != u.Tip || from != u.P || strings.Join(commits, ",") != strings.Join(u.Commits, ",") {
		return fmt.Errorf("it is bound to other commits (%s from %s), not this unit (%s from %s)", short(commit, 12), short(from, 12), short(u.Tip, 12), short(u.P, 12))
	}
	return nil
}

// reviewFastLane runs one step. sync is `proofbound sync all`, run before the record is read.
func reviewFastLane(ctx context.Context, root, databaseURL string, a fastLaneArgs, sync func() error, output io.Writer) (resultErr error) {
	u, err := resolveFlUnit(ctx, root, a.unit)
	if err != nil {
		return err
	}
	if a.sweepOut != "" {
		return fastLaneSweep(ctx, root, u, a, output)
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
	env := flEnv{root: root, ledger: ledger, promises: ledgerPromises(root, ledger)}
	if a.answersOut != "" {
		return fastLaneVerify(ctx, env, u, a, output)
	}
	return fastLaneSeal(ctx, env, u, a, output)
}

// fastLaneSweep is the sweep job: C11 over the unit. It runs the change's own code, so CI runs it in
// an unprivileged job inside a nested sandbox, and the outcome is taken on trust (§4.1, §11).
func fastLaneSweep(ctx context.Context, root string, u flUnit, a fastLaneArgs, output io.Writer) error {
	tests, err := draftTestsUnit(ctx, root, u.Unit, output)
	if err != nil {
		return err
	}
	if err := writeTestsLines(output, tests); err != nil {
		return err
	}
	out := flSweep{Schema: fastLaneSweepSchema, Commit: u.Tip, Commits: u.Commits, From: u.P, Run: runID(a.runID), Tests: tests}
	if err := writeJSONFile(a.sweepOut, out); err != nil {
		return err
	}
	_, err = fmt.Fprintf(output, "wrote %s (the sweep's outcome for %s)\n", a.sweepOut, short(u.Tip, 12))
	return err
}

// readSweep reads and binds a sweep outcome.
func readSweep(path string, u flUnit) (flSweep, error) {
	var s flSweep
	if err := readJSONStrict(path, &s); err != nil {
		return s, err
	}
	if s.Schema != fastLaneSweepSchema {
		return s, fmt.Errorf("%s is not a fast-lane sweep outcome", path)
	}
	if err := bound(u, s.Commit, s.From, s.Commits); err != nil {
		return s, fmt.Errorf("the sweep outcome %s: %v", path, err)
	}
	return s, nil
}

// notEligible prints why and exits 2: "goes to a person".
func notEligible(output io.Writer, why string) error {
	if _, err := fmt.Fprintf(output, "not eligible: %s\nthe change goes to a person: review it on the Review bench, or with `proofbound review draft`\n", printableUnit(why)); err != nil {
		return err
	}
	return exitWith(exitNotEligible, "fast lane: not eligible: %s", printableUnit(why))
}

// chooseVerifier is the first verifier, in the policy's order, independent of the unit; the first
// refusal when none is.
func chooseVerifier(ctx context.Context, env flEnv, e flEligibility, u flUnit) (flVerifier, string) {
	first := ""
	for _, v := range e.Policy.Verifiers {
		why := fastLaneIndependence(ctx, env.root, e.Lanes, e.Policy, u, draftOwners(e.Draft), v)
		if why == "" {
			return v, ""
		}
		if first == "" {
			first = why
		}
	}
	return flVerifier{}, first
}

// replySession is the session id of a Claude-Code-style result envelope ("" otherwise).
func replySession(out []byte) string {
	var env struct {
		Type    string `json:"type"`
		Session string `json:"session_id"`
	}
	if json.Unmarshal(bytes.TrimSpace(out), &env) != nil || env.Type != "result" {
		return ""
	}
	return printableUnit(env.Session)
}

// keptReason is §4.2's reply rule (round 1 M4, M5): "" when every question is answered (none missing,
// none extra) with its Kept answer, overall ready, Seen all, and a model of the declared family.
func keptReason(a flAnswers, qs []agentQuestion, verifier flVerifier, p *fastLanePolicy) string {
	answered := map[string]agentItem{}
	for _, it := range a.Answer.Answers {
		answered[it.Question] = it
	}
	want := map[string]string{"promise": "SATISFIED", "requirement": "VERIFIABLE", "area": "accept", "tests": "accept"}
	for _, q := range qs {
		it, ok := answered[q.Key]
		if !ok {
			return "it did not answer " + q.Key
		}
		if it.Outcome != want[q.Kind] {
			return fmt.Sprintf("it answered %s %s, not %s", q.Key, agentWord(it.Outcome), agentWord(want[q.Kind]))
		}
	}
	switch {
	case len(answered) != len(qs) || len(a.Answer.Answers) != len(qs):
		return "it answered a question that is not asked"
	case a.Answer.Overall != "ready":
		return "its overall view is " + strings.ReplaceAll(a.Answer.Overall, "_", " ")
	case a.Seen != "all":
		return "it read only " + a.Seen + " of the change"
	}
	return verifierModelProblem(p, a.Model, verifier.ModelFamily)
}

// verifierAsk runs the verifier's command on the draft's questions, the diff as untrusted data.
func verifierAsk(ctx context.Context, root string, u flUnit, d draftFile, area areaResult, verifier flVerifier, uses []flPrecedentUse) (flAnswers, []agentQuestion, error) {
	qs := agentQuestions(d)
	lines, _ := benchDiffUnit(ctx, root, u.Unit, benchFlags(d))
	diff, seen := agentDiffText(lines)
	prompt := agentPrompt(u.Tip, qs, benchSpec(ctx, root, u.Tip, area), diff, d.Provenance, d.Tests)
	prompt = strings.Replace(prompt, "You are the first reviewer of one commit, before a person reviews it. The person decides every answer; you advise.",
		"You are an independent verifier of one change an AI agent wrote. Answer each question only from the evidence; a person may check your answers.", 1)
	prompt += verifierPrecedentText(d, uses)
	sum := sha256.Sum256([]byte(prompt))
	ans := flAnswers{Verifier: verifier.Key, Family: verifier.ModelFamily, Command: append([]string{}, verifier.Command...), Seen: seen, PromptSHA256: hex.EncodeToString(sum[:])}
	out, err := agentRunner(ctx, verifier.Command, prompt, time.Duration(agentDefaultTimeout)*time.Second)
	if err != nil {
		return ans, qs, err
	}
	answer, model, _, err := parseAgentOutput(out)
	if err != nil {
		return ans, qs, err
	}
	ans.Model, ans.Session = printableUnit(model), replySession(out)
	if _, err := checkAgentAnswer(&answer, qs, changeAddedLines(lines)); err != nil {
		return ans, qs, err
	}
	ans.Answer = answer
	return ans, qs, nil
}

// fastLaneVerify is the verify job (§4.1 step 2): eligibility with the sweep outcome, independence,
// then the verifier's command. It writes the answers file in every outcome but "not eligible".
func fastLaneVerify(ctx context.Context, env flEnv, u flUnit, a fastLaneArgs, output io.Writer) error {
	root := env.root
	sweep, err := readSweep(a.sweep, u)
	if err != nil {
		return err
	}
	b, err := draftBase(ctx, root, a.base)
	if err != nil {
		return err
	}
	if b == "" {
		b = u.P
	}
	head, err := resolveCommit(ctx, root, "HEAD")
	if err != nil {
		return err
	}
	env.tests = sweep.Tests
	e := fastLaneEligible(ctx, env, u, flPoints{P: u.P, B: b, S: head}, head)
	if e.Reason != "" {
		return notEligible(output, e.Reason)
	}
	for _, f := range e.Facts {
		if _, err := fmt.Fprintf(output, "eligible: %s\n", f); err != nil {
			return err
		}
	}
	u.Agents = unitAgents(ctx, root, e.Lanes, u)
	verifier, why := chooseVerifier(ctx, env, e, u)
	if why != "" {
		return exitWith(exitNotIndependent, "fast lane: not independent: %s", why)
	}
	if prov, err := unitProvenance(ctx, root, u.Unit, false); err == nil {
		e.Draft.Provenance = &prov
	}
	if _, err := fmt.Fprintf(output, "verifier: %s (%s) answers %d question(s) on the change, read from git objects\n", verifier.Key, verifier.ModelFamily, len(agentQuestions(e.Draft))); err != nil {
		return err
	}
	ans, qs, runErr := verifierAsk(ctx, root, u, e.Draft, e.Area, verifier, e.Precedents)
	ans.Schema, ans.Commit, ans.Commits, ans.From, ans.Base, ans.Sweep, ans.Run = fastLaneAnswersSchema, u.Tip, u.Commits, u.P, b, sweep, runID(a.runID)
	ans.At = time.Now().UTC().Format(time.RFC3339)
	ans.Outcome = "kept"
	switch {
	case runErr != nil:
		ans.Outcome, ans.Why = "declined", printableUnit(runErr.Error())
	case ans.Session != "" && unitSessions(ctx, root, u)[ans.Session]:
		return exitWith(exitNotIndependent, "fast lane: not independent: the verifier's session %s wrote the change", short(ans.Session, 12))
	default:
		if why := keptReason(ans, qs, verifier, e.Policy); why != "" {
			ans.Outcome, ans.Why = "declined", why
		}
	}
	if err := writeJSONFile(a.answersOut, ans); err != nil {
		return err
	}
	if err := printAnswers(output, ans, e.Draft); err != nil {
		return err
	}
	if ans.Outcome != "kept" {
		// Now says the fast lane declined and why (§4.2 step 5): a local note beside the draft.
		dir := draftDir(root, u.Tip)
		if err := os.MkdirAll(dir, 0o755); err == nil {
			_ = writeJSONFile(filepath.Join(dir, "fast-lane.json"), ans)
		}
		return declined(output, ans.Why)
	}
	_, err = fmt.Fprintf(output, "wrote %s: every promise Kept; the seal step signs it\n", a.answersOut)
	return err
}

// declined prints and exits 3: the fast lane never seals "not kept", and never blocks.
func declined(output io.Writer, why string) error {
	if _, err := fmt.Fprintf(output, "declined: %s\nnothing is signed; the change goes to a person\n", printableUnit(why)); err != nil {
		return err
	}
	return exitWith(exitDeclined, "fast lane: declined: %s", printableUnit(why))
}

func printAnswers(output io.Writer, ans flAnswers, d draftFile) error {
	if ans.Answer.Summary != "" {
		if _, err := fmt.Fprintf(output, "verifier summary: %s\n", printableUnit(ans.Answer.Summary)); err != nil {
			return err
		}
	}
	for _, it := range ans.Answer.Answers {
		_, what := personAnswer(d, it.Question)
		if _, err := fmt.Fprintf(output, "%s: the verifier says %s: %s\n", what, agentWord(it.Outcome), printableUnit(it.Reason)); err != nil {
			return err
		}
	}
	return nil
}

// unitAgents are the unit's agent keys, sorted.
func unitAgents(ctx context.Context, root string, rep *laneReport, u flUnit) []string {
	set := map[string]bool{}
	for _, c := range u.Commits {
		if k, _ := laneOfCommit(ctx, root, rep, c); k != "" {
			set[k] = true
		}
	}
	return sortedKeys(set)
}

// fastLaneSeal is the seal job (§4.1 step 3, §4.2 step 4): main's binary, the fl- key only, nothing
// of the change run. It re-derives eligibility, lane and independence, takes the sweep outcome and
// the answers on trust (each bound to the commit ids), and signs only "every promise Kept".
func fastLaneSeal(ctx context.Context, env flEnv, u flUnit, a fastLaneArgs, output io.Writer) error {
	root := env.root
	var ans flAnswers
	if err := readJSONStrict(a.seal, &ans); err != nil {
		return err
	}
	if ans.Schema != fastLaneAnswersSchema {
		return fmt.Errorf("%s is not a fast-lane answers file", a.seal)
	}
	if err := bound(u, ans.Commit, ans.From, ans.Commits); err != nil {
		return fmt.Errorf("the answers %s: %v", a.seal, err)
	}
	if err := bound(u, ans.Sweep.Commit, ans.Sweep.From, ans.Sweep.Commits); err != nil || ans.Sweep.Schema != fastLaneSweepSchema {
		return fmt.Errorf("the sweep outcome in %s is not this unit's", a.seal)
	}
	b, err := resolveCommit(ctx, root, ans.Base)
	if err != nil || !sha40RE.MatchString(ans.Base) {
		return fmt.Errorf("the answers' base %s is not a commit here", printableUnit(ans.Base))
	}
	head, err := resolveCommit(ctx, root, "HEAD")
	if err != nil {
		return err
	}
	env.tests = ans.Sweep.Tests
	e := fastLaneEligible(ctx, env, u, flPoints{P: u.P, B: b, S: head}, head)
	if e.Reason != "" {
		return notEligible(output, e.Reason)
	}
	u.Agents = unitAgents(ctx, root, e.Lanes, u)
	// The seal writes the unit's TESTS and AREA records itself (round 2 M-c): an agent cannot commit
	// its own ahead of CI.
	for _, rel := range []string{testsRecordPath(u.Tip), areaRecordPath(u.Tip), fastLaneRecordPath(u.Tip)} {
		if headBlob(ctx, root, head, rel) != nil {
			return notEligible(output, rel+" already exists for this unit; the seal writes the unit's records itself")
		}
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel))); err == nil {
			return notEligible(output, rel+" already exists in the working tree; the seal writes the unit's records itself")
		}
	}
	// Custody, recorded (§4.1): the workflow's blob at B is the person's version the policy names.
	wfAtB := strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", b+":"+e.Policy.Workflow))
	wfPerson, _ := fastLanePersonBlobAt(ctx, root, head, e.Policy.Workflow)
	if wfAtB == "" || wfAtB != wfPerson {
		return notEligible(output, "the workflow "+e.Policy.Workflow+" at B is not a person's version on main")
	}
	verifier := e.Policy.verifier(ans.Verifier)
	if verifier == nil {
		return fmt.Errorf("the answers name %s, which the policy does not list as a verifier", printableUnit(ans.Verifier))
	}
	if why := fastLaneIndependence(ctx, root, e.Lanes, e.Policy, u, draftOwners(e.Draft), *verifier); why != "" {
		return exitWith(exitNotIndependent, "fast lane: not independent: %s", why)
	}
	if ans.Session != "" && unitSessions(ctx, root, u)[ans.Session] {
		return exitWith(exitNotIndependent, "fast lane: not independent: the verifier's session %s wrote the change", short(ans.Session, 12))
	}
	// The reply, checked again against the questions as this step derives them.
	qs := agentQuestions(e.Draft)
	if ans.Outcome != "kept" {
		return declined(output, "the verify step declined: "+ans.Why)
	}
	checked := ans.Answer
	lines, _ := benchDiffUnit(ctx, root, u.Unit, benchFlags(e.Draft))
	if _, err := checkAgentAnswer(&checked, qs, changeAddedLines(lines)); err != nil {
		return declined(output, err.Error())
	}
	if why := keptReason(ans, qs, *verifier, e.Policy); why != "" {
		return declined(output, why)
	}
	key, err := loadSigningKey(ctx)
	if err != nil {
		return fmt.Errorf("seal: the fl- key cannot be loaded: %v", err)
	}
	pub := key.Public().(ed25519.PublicKey)
	if k := declaredKeys(ctx, root, head)[verifier.Key]; k == nil || !k.Equal(pub) {
		return fmt.Errorf("seal: this job's key %s is not the key declared for %s at HEAD", pbwarranty.Fingerprint(pub), verifier.Key)
	}
	if k := declaredKeys(ctx, root, b)[verifier.Key]; k == nil || !k.Equal(pub) {
		return fmt.Errorf("seal: %s is not declared with this key at B (%s)", verifier.Key, short(b, 12))
	}
	// Each precedent's use index (P10 §4.2, r2 M2): its place among the FL records naming its digest
	// whose seal holds, reachable from this seal.
	for i := range e.Precedents {
		e.Precedents[i].Use = precedentPriorUses(ctx, root, env.ledger, head, e.Precedents[i].Digest) + 1
	}
	files, order, err := fastLaneFiles(ctx, root, u, e, ans, *verifier, key, b, wfAtB, a)
	if err != nil {
		return err
	}
	if err := writeAllNew(root, files, order); err != nil {
		return err
	}
	for _, rel := range order {
		if _, err := fmt.Fprintf(output, "wrote %s\n", rel); err != nil {
			return err
		}
	}
	_, err = fmt.Fprintf(output, "sealed by the fast lane: %s signed as %s (key %s); commit these records with the pull request\n", short(u.Tip, 12), verifier.Key, pbwarranty.Fingerprint(pub))
	return err
}

// fastLaneFiles builds every file the seal writes: TESTS, AREA, each ACCEPTABLE verdict and its .sig,
// the readiness gate, and the FL record binding them.
func fastLaneFiles(ctx context.Context, root string, u flUnit, e flEligibility, ans flAnswers, verifier flVerifier, key ed25519.PrivateKey, b, wfBlob string, a fastLaneArgs) (map[string][]byte, []string, error) {
	files := map[string][]byte{}
	var order []string
	add := func(rel string, data []byte) {
		files[rel] = data
		order = append(order, rel)
	}
	at := time.Now().UTC().Format(time.RFC3339)
	short12 := u.Tip[:12]
	tests := ans.Sweep.Tests
	// P10 §4.2 (r1 H3): each hunk or part a precedent stood in for is recorded as the seal's accept,
	// naming the precedent and its digest.
	stood := map[string]flPrecedentUse{}
	for _, use := range e.Precedents {
		stood[use.Kind+"\x00"+use.Path+"\x00"+use.Lines] = use
	}
	tests.Hunks = append([]testsHunk{}, tests.Hunks...)
	for i, h := range tests.Hunks {
		if use, ok := stood[precedentUntested+"\x00"+h.Path+"\x00"+h.Lines]; ok {
			tests.Hunks[i].Decision, tests.Hunks[i].Reason = "accept", precedentReason(use.ID, use.Digest)
		}
	}
	areaDecisions := []areaDecision{}
	for _, h := range e.Area.Hunks {
		if use, ok := stood[precedentArea+"\x00"+h.Path+"\x00"+h.Lines]; ok {
			areaDecisions = append(areaDecisions, areaDecision{Path: h.Path, Lines: h.Lines, Decision: "accept", Reason: precedentReason(use.ID, use.Digest)})
		}
	}
	data, err := unitTestsRecordBytes(u.Unit, verifier.Key, tests, key, at)
	if err != nil {
		return nil, nil, err
	}
	add(testsRecordPath(u.Tip), data)
	if data, err = unitAreaRecordBytes(u.Unit, verifier.Key, areaDecisions, key, at); err != nil {
		return nil, nil, err
	}
	add(areaRecordPath(u.Tip), data)
	var verdicts []string
	var samples []flSample
	for i, verdict := range e.Draft.Verdicts {
		obligations := []connectorreviews.ObligationOutcome{}
		var ids []string
		for _, o := range verdict.Obligations {
			evidence := append([]string{}, o.EvidenceRefs...)
			sort.Strings(evidence)
			obligations = append(obligations, connectorreviews.ObligationOutcome{Source: o.Source, RequirementID: o.RequirementID, ArtifactSHA256: o.ArtifactSHA256, ObligationID: o.ObligationID, Outcome: "SATISFIED", EvidenceEventIDs: []string{}, EvidenceRefs: evidence})
			ids = append(ids, o.RequirementID+"#"+o.ObligationID)
		}
		sort.Slice(obligations, func(a, b int) bool { return outcomeKey(obligations[a]) < outcomeKey(obligations[b]) })
		requirements := append([]connectorintent.Reference{}, verdict.Requirements...)
		sort.Slice(requirements, func(a, b int) bool { return referenceSortKey(requirements[a]) < referenceSortKey(requirements[b]) })
		id := fmt.Sprintf("OV-%s-%d", short12, i+1)
		path := verdictsDir + id + ".md"
		data, err := sealArtifact(path, func(digest string) any {
			return connectorreviews.ObligationVerdict{Schema: "proofbound.obligation-verdict.v2", VerdictID: id, Status: "ACCEPTABLE", DeclaredReviewer: verifier.Key, ReviewedCommit: u.Tip, ChangeIntent: verdict.ChangeIntent, Requirements: requirements, Obligations: obligations, Findings: []connectorreviews.Finding{}, ArtifactPath: path, ArtifactSHA256: digest}
		}, func(data []byte) error { _, err := connectorreviews.ParseObligationVerdict(path, data); return err }, u.Tip, verifier.Key,
			"Sealed by the fast lane (P9): the verifier "+verifier.Key+" ("+verifier.ModelFamily+") answered every promise Kept; "+fastLaneRecordPath(u.Tip)+" holds its evidence and answers. A person may override it on the Review bench.\n")
		if err != nil {
			return nil, nil, err
		}
		add(path, data)
		add(path+".sig", []byte(pbwarranty.SignArtifact(data, key)))
		verdicts = append(verdicts, path)
		sig := ed25519.Sign(key, sampleMessage(u.Agents, verdict.ChangeIntent.RecordID, ids))
		sort.Strings(ids)
		samples = append(samples, flSample{Intent: verdict.ChangeIntent.RecordID, Obligations: ids, Signature: hex.EncodeToString(sig)})
	}
	add("gates/ready-"+short12+".yaml", []byte(fmt.Sprintf(`{"schema":"proofbound.gate.v1","id":"ready-%s","description":"readiness of commit %s","expires":"2099-01-01","mode":"canary","rule":"intent-delivery-readiness","scope_commit":"%s"}`+"\n", short12, short12, u.Tip)))
	records := map[string]string{testsRecordPath(u.Tip): sha256Hex(files[testsRecordPath(u.Tip)]), areaRecordPath(u.Tip): sha256Hex(files[areaRecordPath(u.Tip)])}
	if prov := headBlob(ctx, root, "HEAD", provRecordPath(u.Tip)); prov != nil {
		records[provRecordPath(u.Tip)] = sha256Hex(prov)
	}
	runs := map[string]string{"sweep": ans.Sweep.Run, "verify": ans.Run, "seal": runID(a.runID)}
	str := func(v any) string {
		raw, err2 := canonicalJSON(v)
		if err2 != nil {
			err = err2
		}
		return string(raw)
	}
	fields := map[string]any{"schema": fastLaneRecordSchema, "commit": u.Tip, "commits": str(u.Commits), "from": u.P, "base": b, "runs": str(runs),
		"workflow": e.Policy.Workflow, "workflow_blob": wfBlob, "by": verifier.Key, "at": at, "family": verifier.ModelFamily, "model": ans.Model,
		"command": str(verifier.Command), "session": ans.Session, "records": str(records), "verdicts": str(verdicts), "answers": str(ans.Answer),
		"agents": str(u.Agents), "samples": str(samples), "facts": str(e.Facts), "key": pbwarranty.Fingerprint(key.Public().(ed25519.PublicKey))}
	if len(e.Precedents) > 0 {
		// Only a unit a precedent stood in for names any, so a P9 record keeps its form byte for byte.
		fields["precedents"] = str(e.Precedents)
	}
	if e.Policy.ModelRequired {
		// P12 (§3.3, §4): only a seal under model checks carries these, so an older record keeps its form.
		fields["probation"] = probationField(e.Lanes, u)
		fields["verifier_state"] = verifierStateAt(ctx, root, e.ledger, e.Point, verifier.Key, verifierModelIDs(ans.Model), e.Policy)
	}
	if err != nil {
		return nil, nil, err
	}
	rec, err := signRecord(fields, key)
	if err != nil {
		return nil, nil, err
	}
	add(fastLaneRecordPath(u.Tip), rec)
	return files, order, nil
}

// writeAllNew writes every file or none: nothing is followed or overwritten (O_EXCL).
func writeAllNew(root string, files map[string][]byte, order []string) error {
	var written []string
	undo := func(err error) error {
		for _, p := range written {
			_ = os.Remove(p)
		}
		return err
	}
	for _, rel := range order {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return undo(err)
		}
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			return undo(err)
		}
		written = append(written, path)
		if _, err := f.Write(files[rel]); err != nil {
			return undo(errors.Join(err, f.Close()))
		}
		if err := f.Close(); err != nil {
			return undo(err)
		}
	}
	return nil
}

// ledgerPromises is the P8 promises at a point from the record, for closing event 4.
func ledgerPromises(root string, ledger *store.Store) promisesAt {
	return func(ctx context.Context, point string) []promiseChange {
		events, err := readPromiseEvents(ctx, ledger)
		if err != nil {
			return nil
		}
		changes := computePromises(events)
		fillCodeSince(ctx, root, point, changes)
		return changes
	}
}

// verifierPrecedentText tells the fast-lane verifier, per question, which standing precedent covers
// it: its id, kind, patterns and prefixes only, never an earlier reviewer's reason (P10 §3, r1 L4), so
// people's past words do not bias it toward Kept.
func verifierPrecedentText(d draftFile, uses []flPrecedentUse) string {
	if len(uses) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\nSTANDING PRECEDENTS (a person signed that this kind of question is settled for these paths; judge the change yourself all the same):\n")
	key := func(use flPrecedentUse) string {
		if use.Kind == precedentArea {
			for i, a := range d.OutOfArea {
				if a.Path == use.Path && a.Lines == use.Lines {
					return fmt.Sprintf("a-%d", i)
				}
			}
		} else if d.Tests != nil {
			for i, h := range d.Tests.Hunks {
				if h.Path == use.Path && h.Lines == use.Lines {
					return fmt.Sprintf("t-%d", i)
				}
			}
		}
		return use.Path + " " + use.Lines
	}
	for _, use := range uses {
		fmt.Fprintf(&b, "- %s is covered by precedent %s (kind %s; patterns: %s", key(use), use.ID, use.Kind, strings.Join(use.patterns, ", "))
		if len(use.prefixes) > 0 {
			fmt.Fprintf(&b, "; line prefixes: %s", strings.Join(quoteAll(use.prefixes), ", "))
		}
		b.WriteString(")\n")
	}
	return b.String()
}

func quoteAll(in []string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = fmt.Sprintf("%q", s)
	}
	return out
}

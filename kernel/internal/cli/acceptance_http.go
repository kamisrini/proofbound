package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/kamisrini/proofbound/kernel/internal/projections"
	"github.com/kamisrini/proofbound/kernel/internal/store"
)

// The Acceptance page (docs/plans/business-acceptance-spec.md §3, CLI-INV-118): a spec owner decides,
// per promise of a change's newest commit and with no diff, whether the change did what they asked.

// acceptPromise is one promise on the page with what the owner can weigh.
type acceptPromise struct {
	RequirementID  string           `json:"requirement_id"`
	RequirementSHA string           `json:"requirement_sha256"`
	ObligationID   string           `json:"obligation_id"`
	ID             string           `json:"id"`
	Statement      string           `json:"statement"`
	Tests          []acceptTestLine `json:"tests"`
	Reviewer       string           `json:"reviewer"`
	AgentNote      string           `json:"agent_note,omitempty"`
	// SeeIt is the agent's See it yourself guide, from the same trusted record as AgentNote (CLI-INV-134).
	SeeIt    *agentSee `json:"see_it,omitempty"`
	Decision string    `json:"decision,omitempty"`
	Comment  string    `json:"comment,omitempty"`
	// SawItWork and SawNote are what the signed ACC record at HEAD says the owner marked (CLI-INV-135).
	SawItWork bool   `json:"saw_it_work,omitempty"`
	SawNote   string `json:"saw_note,omitempty"`
	SawBy     string `json:"saw_by,omitempty"`
	// kept: a counted verdict marks it Kept (CLI-INV-118), for the page's review line (CLI-INV-124).
	kept bool
}

// acceptTestLine is a quoted test line that names the promise.
type acceptTestLine struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Text string `json:"text"`
}

// acceptPage is the page's data.
type acceptPage struct {
	V        uiView          `json:"-"`
	Change   string          `json:"change"`
	Level    string          `json:"level"`
	N        string          `json:"commit"`
	Reason   string          `json:"reason"`
	By       string          `json:"accepted_by,omitempty"`
	Tests    string          `json:"tests"`
	Review   string          `json:"review"`
	Promises []acceptPromise `json:"promises"`
	// Refusal says why the local key may not sign (not an owner, a writer of the change).
	Refusal string   `json:"refusal,omitempty"`
	Owners  []string `json:"owners"`
}

func (s *uiServer) acceptData(ctx context.Context, v uiView, change string) (acceptPage, error) {
	ledger, err := openStore(ctx, s.root, s.databaseURL)
	if err != nil {
		return acceptPage{V: v, Change: change, Promises: []acceptPromise{}}, err
	}
	defer func() { _ = closeStore(ledger) }()
	return s.acceptDataWith(ctx, ledger, v, change)
}

// acceptDataWith is acceptData over an open ledger (tests hand it their fixture's).
func (s *uiServer) acceptDataWith(ctx context.Context, ledger *store.Store, v uiView, change string) (acceptPage, error) {
	p := acceptPage{V: v, Change: change, Promises: []acceptPromise{}}
	base := v.Report.Base
	st, err := acceptanceFor(ctx, s.root, ledger, base, change)
	if err != nil {
		return p, err
	}
	p.Level, p.N, p.Reason, p.By = st.Level, st.N, st.Reason, st.By
	if st.Level == accOff {
		return p, fmt.Errorf("acceptance is off for %s: a person turns it on in %s", printableUnit(change), acceptanceConfigPath)
	}
	if st.N == "" {
		return p, errors.New(st.Reason)
	}
	targets, _, err := acceptanceTargets(ctx, ledger, st.N)
	if err != nil {
		return p, err
	}
	// The tests that name each promise, over the whole change from the base (CLI-INV-113).
	paths := strings.Fields(gitOutput(ctx, s.root, "-c", "core.quotePath=false", "diff", "--name-only", "--no-renames", base, st.N))
	unit := reviewUnit{Commit: st.N, Base: base, Covers: st.Members, Paths: paths}
	view, _ := benchDiffUnit(ctx, s.root, unit, lineFlags{})
	var verdicts []draftVerdictObligation
	for _, t := range targets {
		verdicts = append(verdicts, draftVerdictObligation{ObligationID: t.ObligationID})
	}
	parent := strings.TrimSpace(gitOutput(ctx, s.root, "rev-parse", "--verify", "--quiet", st.N+"^1"))
	var testPaths []string
	cfg, testsDeclared, cfgErr := readTestsConfig(ctx, s.root, parent)
	if testsDeclared && cfgErr == nil {
		testPaths = cfg.Paths
	}
	named := nameLines(view, draftFile{Verdicts: []draftVerdict{{Obligations: verdicts}}}, specFolders(ctx, s.root, st.N), testPaths...)
	text := map[string]string{}
	for _, l := range view {
		if l.Kind == "add" {
			text[l.Path+"\x00"+fmt.Sprint(l.Line)] = strings.TrimPrefix(l.Text, "+")
		}
	}
	// The project's tests on this change: the review's signed TESTS record, never a single test.
	baseline, recorded := "", false
	if data := headBlob(ctx, s.root, "HEAD", testsRecordPath(st.N)); data != nil {
		var rec struct{ Baseline string }
		if json.Unmarshal(data, &rec) == nil {
			baseline, recorded = rec.Baseline, true
		}
	}
	p.Tests = acceptTestsLine(recorded, baseline, testsDeclared, cfgErr)
	if err := applyProjection(ctx, projections.New(), ledger); err != nil {
		return p, err
	}
	env, err := newAcceptanceEnv(ctx, s.root, ledger, base)
	if err != nil {
		return p, err
	}
	// What the reviewer decided: only verdict rows check counts (rowReason), else said plainly
	// (code review M1).
	reviewed := map[string]string{}
	kept := map[string]bool{}
	counted := map[string]bool{} // reviewers whose signed review of N counts (CLI-INV-98)
	if ts, err := reviewTargets(ctx, ledger, st.N); err == nil {
		var owners []string
		for _, t := range ts {
			owners = append(owners, t.owners...)
		}
		roles := env.sr.commitRoles(ctx, st.N, owners)
		for _, t := range ts {
			k := t.requirementID + "\x00" + t.obligationID
			for _, r := range t.verdicts {
				// Every reviewer whose review counts may have signed the AGENT record (code review LOW-1);
				// the page names the first.
				if why := env.sr.rowReason(ctx, r, roles); why == "" {
					counted[r.reviewer] = true
					if !kept[k] {
						reviewed[k] = "Kept, signed by " + printableUnit(r.reviewer)
						kept[k] = true
					}
				} else if reviewed[k] == "" {
					reviewed[k] = "Marked Kept by " + printableUnit(r.reviewer) + ", but it does not count yet: " + why
				}
			}
		}
	}
	// What the agent reviewer said: the AGENT record of N, only when it verifies, is of N, and is
	// signed by a reviewer whose review of N counts (CLI-INV-127), so neither a key added in the range nor
	// another commit's record can put words on this page. The verdict word comes first.
	agent, see := acceptAgentNotes(ctx, s.root, st.N, counted)
	decided := map[string]accDecision{}
	for _, d := range st.Decisions {
		decided[d.RequirementID+"\x00"+d.ObligationID] = d
	}
	for _, t := range targets {
		ap := acceptPromise{RequirementID: t.RequirementID, RequirementSHA: t.RequirementSHA, ObligationID: t.ObligationID,
			ID: strings.TrimPrefix(t.ObligationID, "O-"), Statement: t.Statement, Tests: []acceptTestLine{}, AgentNote: agent[t.ObligationID], SeeIt: see[t.ObligationID]}
		if pl := named[t.ObligationID]; pl != nil {
			for _, ref := range pl.Tests {
				ap.Tests = append(ap.Tests, acceptTestLine{Path: ref.Path, Line: ref.Line, Text: printableUnit(text[ref.Path+"\x00"+fmt.Sprint(ref.Line)])})
			}
		}
		if words, ok := reviewed[t.RequirementID+"\x00"+t.ObligationID]; ok {
			ap.Reviewer, ap.kept = words, kept[t.RequirementID+"\x00"+t.ObligationID]
		} else {
			ap.Reviewer = "No signed technical review marks it Kept yet."
		}
		if d, ok := decided[t.RequirementID+"\x00"+t.ObligationID]; ok {
			ap.Decision, ap.Comment = d.Decision, d.Comment
			// Shown only from a record that verified for N (its signer is known) and only for the words
			// it was given for (spec review M1, M2).
			if st.By != "" && d.RequirementSHA256 == t.RequirementSHA {
				ap.SawItWork, ap.SawNote, ap.SawBy = d.SawItWork, printableUnit(d.SawNote), printableUnit(st.By)
			}
		}
		p.Promises = append(p.Promises, ap)
		if !containsString(p.Owners, t.Owner) {
			p.Owners = append(p.Owners, t.Owner)
		}
	}
	p.Review = acceptReviewLine(p.Promises)
	owners, changed := env.baseOwners(ctx, targets)
	switch {
	case v.Actor.Problem != "":
		p.Refusal = v.Actor.Problem
	case changed:
		p.Refusal = "The spec's owner changed in this pull request, so no one can accept it here: change the owner in its own pull request first."
	default:
		// check's own rules for the local key (CLI-INV-117, code review M2).
		switch why := env.acceptorProblem(ctx, v.Actor.Name, owners, st.Members); {
		case why == "":
		case why == "acceptance not by a spec owner":
			p.Refusal = "Your key is named " + printableUnit(v.Actor.Name) + "; this spec's owner is " + printableUnit(strings.Join(owners, ", ")) + ". Only an owner of the spec accepts it."
		case strings.HasPrefix(why, "acceptance not independent: "):
			p.Refusal = "You wrote, co-wrote or signed a commit of this change, so you cannot accept it: someone else who owns this spec must."
		default:
			p.Refusal = "Your acceptance would not count: " + why + "."
		}
	}
	return p, nil
}

func (s *uiServer) serveAccept(w http.ResponseWriter, r *http.Request) {
	if !s.acquire(r.Context()) {
		s.renderError(w, r, http.StatusServiceUnavailable, errLedgerBusy)
		return
	}
	defer s.release()
	v, status, err := s.viewLocked(r.Context(), r.URL.Query().Get("base"))
	if err != nil {
		s.renderError(w, r, status, err)
		return
	}
	p, err := s.acceptData(r.Context(), v, r.URL.Query().Get("change"))
	if err != nil {
		s.renderError(w, r, http.StatusUnprocessableEntity, err)
		return
	}
	s.renderPage(w, r, "accept.html", p, p)
}

// acceptRequest is the page's POST: the change and one decision per promise.
type acceptRequest struct {
	Base      string        `json:"base"`
	Change    string        `json:"change"`
	Decisions []accDecision `json:"decisions"`
}

// serveAcceptAct is POST /act/accept-sign: it checks every promise is decided by an eligible owner,
// writes and signs ACC-<N12>.json in the working tree, and says how to commit it (the person commits,
// as the bench's seal: round 1 M6).
func (s *uiServer) serveAcceptAct(w http.ResponseWriter, r *http.Request) {
	var req acceptRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || req.Change == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "malformed request"})
		return
	}
	if !s.acquire(r.Context()) {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": errLedgerBusy.Error()})
		return
	}
	defer s.release()
	v, status, err := s.viewLocked(r.Context(), req.Base)
	if err != nil {
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	p, err := s.acceptData(r.Context(), v, req.Change)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
		return
	}
	if p.Refusal != "" {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": p.Refusal})
		return
	}
	got := map[string]accDecision{}
	for _, d := range req.Decisions {
		got[d.RequirementID+"\x00"+d.ObligationID] = d
	}
	var out []accDecision
	for _, pr := range p.Promises {
		d, ok := got[pr.RequirementID+"\x00"+pr.ObligationID]
		if !ok {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "decide " + pr.ID + " first"})
			return
		}
		if d.RequirementSHA256 != pr.RequirementSHA {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "the words of " + pr.ID + " changed; reload the page"})
			return
		}
		if err := checkAccComment(d.Decision, d.Comment); err != nil {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": pr.ID + ": " + err.Error()})
			return
		}
		d.SawNote = strings.TrimSpace(d.SawNote) // a blank note is no note (spec review M5)
		if err := checkAccSaw(d.SawItWork, d.SawNote); err != nil {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": pr.ID + ": " + err.Error()})
			return
		}
		out = append(out, d)
	}
	if len(got) != len(out) {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "a decision names no promise of this change; reload the page"})
		return
	}
	ledger, err := openStore(r.Context(), s.root, s.databaseURL)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	_, intentSHA, terr := acceptanceTargets(r.Context(), ledger, p.N)
	_ = closeStore(ledger)
	if terr != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": terr.Error()})
		return
	}
	data, err := accRecordBytes(p.N, p.Change, intentSHA, v.Actor.Name, out, v.Actor.key, time.Now().UTC().Format(time.RFC3339))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	rel := accRecordPath(p.N)
	if err := os.MkdirAll(filepath.Join(s.root, filepath.Dir(rel)), 0o755); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if err := os.WriteFile(filepath.Join(s.root, rel), data, 0o644); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"acceptor": v.Actor.Name + " (key " + v.Actor.Fingerprint + ")", "files": []string{rel},
		"commit_message": "acceptance " + p.N[:12],
		"next":           "Commit " + rel + " with the message above on the pull request's branch and push it (git add " + rel + " && git commit -m \"acceptance " + p.N[:12] + "\" && git push)."})
}

// acceptReviewLine is CLI-INV-124's review line: where the technical review stands, from each
// promise's counted verdict, so the page never says a finished review is still needed (R2-F22).
func acceptReviewLine(ps []acceptPromise) string {
	n := 0
	for _, p := range ps {
		if p.kept {
			n++
		}
	}
	switch {
	case n > 0 && n == len(ps):
		return "The technical review is done: a reviewer signed every promise below as Kept."
	case n > 0:
		return "The technical review is separate, and it does not count every promise below as Kept yet: see each promise."
	default:
		return "The technical review is separate and still needed."
	}
}

// acceptTestsLine is CLI-INV-124's tests line: the signed TESTS record's baseline, else that the
// project declares no tests (no review will record a run, R2-F23), else that none is recorded yet.
func acceptTestsLine(recorded bool, baseline string, declared bool, cfgErr error) string {
	switch {
	case recorded:
		if words, ok := map[string]string{testsPass: "The project's tests pass on this change (the reviewer's signed run).", testsFail: "The project's tests fail on this change.", testsUnreliable: "The project's tests gave different results on the same change: they can't be trusted here."}[baseline]; ok {
			return words
		}
		return "The reviewer's signed test run has a result this version does not read (" + printableUnit(baseline) + ")."
	case !declared:
		return "This project declares no tests (" + testsConfigPath + "), so no test run is recorded for this change."
	case cfgErr != nil:
		return "This project's " + testsConfigPath + " cannot be read, so no review records a test run: " + printableUnit(cfgErr.Error())
	default:
		return "The project's tests' result is not recorded yet (the technical review records it)."
	}
}

// acceptAgentNotes is CLI-INV-127's AI note per obligation, from N's AGENT record at HEAD: used only
// when its signature verifies with the keys declared at HEAD, its answer is the one its digest names,
// its commit is n and its signer is one of the counted reviewers of n. Each note is the agent's verdict
// word, then its plain-language answer, or (an answer from before plain existed) its technical reason.
func acceptAgentNotes(ctx context.Context, root, n string, counted map[string]bool) (map[string]string, map[string]*agentSee) {
	notes, guides := map[string]string{}, map[string]*agentSee{}
	data := headBlob(ctx, root, "HEAD", agentRecordPath(n))
	if data == nil {
		return notes, guides
	}
	fields, err := verifyRecord(data, agentRecordSchema, declaredKeys(ctx, root, "HEAD"))
	if err != nil || fields["commit"] != n || !counted[fields["by"]] {
		return notes, guides
	}
	sum := sha256.Sum256([]byte(fields["answer"]))
	if hex.EncodeToString(sum[:]) != fields["answer_sha256"] {
		return notes, guides
	}
	var reply agentReply
	if json.Unmarshal([]byte(fields["answer"]), &reply) != nil {
		return notes, guides
	}
	for _, a := range reply.Answers {
		if !strings.HasPrefix(a.Question, "v-") || a.ObligationID == "" {
			continue
		}
		// The guide from the same trusted record (CLI-INV-134), checked again as the bench checks it.
		if it := a; checkAgentSee(&it) == "" && it.SeeIt != nil {
			guides[a.ObligationID] = it.SeeIt
		}
		if plain := strings.TrimSpace(a.Plain); plain != "" {
			notes[a.ObligationID] = agentWord(a.Outcome) + ": " + printableUnit(plain)
		} else {
			notes[a.ObligationID] = agentWord(a.Outcome) + ": Technical note: " + printableUnit(a.Reason)
		}
	}
	return notes, guides
}

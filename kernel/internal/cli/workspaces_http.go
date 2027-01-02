package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// HTTP handlers of the U2 workspaces (CLI-INV-45..49).

// renderPage writes one workspace as HTML, or its JSON twin.
func (s *uiServer) renderPage(w http.ResponseWriter, r *http.Request, name string, page any, twin any) {
	if wantsJSON(r) {
		writeJSON(w, http.StatusOK, twin)
		return
	}
	var buf bytes.Buffer
	if err := uiPage.ExecuteTemplate(&buf, name, page); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(buf.Bytes())
}

func (s *uiServer) renderError(w http.ResponseWriter, r *http.Request, status int, err error) {
	if wantsJSON(r) || r.Method == http.MethodPost || strings.HasPrefix(r.URL.Path, "/agent/") {
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = uiPage.ExecuteTemplate(w, "error", map[string]string{"Message": err.Error()})
}

// nowPage is the developer's home (O-1).
type nowPage struct {
	V         uiView         `json:"-"`
	Head      string         `json:"as_of_head"`
	Items     []nowItem      `json:"items"`
	Worktrees []worktreeTask `json:"worktrees"`
	Commits   []auditCommit  `json:"commits"`
}

func (s *uiServer) serveNow(w http.ResponseWriter, r *http.Request) {
	v, status, err := s.view(r.Context(), r.URL.Query().Get("base"))
	if err != nil {
		s.renderError(w, r, status, err)
		return
	}
	s.withSteps(r.Context(), &v)
	p := nowPage{V: v, Head: v.Report.Head, Items: nowItems(v.Report, v.Promises, v.States, v.Steps), Worktrees: worktreeTasks(r.Context(), s.root), Commits: v.Report.Commits}
	p.Items = append(p.Items, fastLaneDeclines(s.root, v.Report.Base, waitingCommits(v.Report))...)
	p.Items = append(p.Items, lockNowItems(r.Context(), s.root, v.Report.Base, v.Report.Head)...)
	if p.Worktrees == nil {
		p.Worktrees = []worktreeTask{}
	}
	s.renderPage(w, r, "now.html", p, p)
}

// promisesPage is the spec owner's map (O-3).
type promisesPage struct {
	V       uiView          `json:"-"`
	Head    string          `json:"as_of_head"`
	Changes []promiseChange `json:"changes"`
	Counts  map[string]int  `json:"counts"`
	// Notes are per "<change>/<promise id>": a kept promise of a blocked change, and where its review
	// is (CLI-INV-88, CLI-INV-86).
	Notes map[string]promiseNote `json:"notes"`
}

// promiseNote is what the Promise map adds beside a promise.
type promiseNote struct {
	Blocked string `json:"blocked,omitempty"`
	Change  string `json:"change_link,omitempty"`
	Review  string `json:"review_link,omitempty"`
	// BrokenBy are the bug tickets that name this promise (`ticket import --breaks`); it is no state.
	BrokenBy string `json:"broken_by,omitempty"`
}

// promiseNotes are the Promise map's notes: a PROVEN promise whose claiming commit does not pass says
// so with 1b's first cause, and each promise links to its latest reviewed claiming commit.
func promiseNotes(v uiView, changes []promiseChange) map[string]promiseNote {
	out := map[string]promiseNote{}
	for _, pc := range changes {
		for _, p := range pc.Promises {
			var n promiseNote
			for _, c := range p.Commits {
				st, ok := v.States[c]
				if !ok {
					continue
				}
				if st.Status != "" {
					n.Review = uiLink(v.Report.Base, "/review", "commit", c)
				}
				if p.State == promiseProven && n.Blocked == "" && st.State != checkPass && st.State != checkFixedForward {
					n.Blocked = "Kept, but the change is blocked"
					if len(st.Causes) > 0 {
						n.Blocked += ": " + st.Causes[0].Words
					}
					n.Change = uiLink(v.Report.Base, "/change", "claim", pc.Change, "#", commitAnchor(c))
				}
			}
			if n != (promiseNote{}) {
				out[pc.Change+"/"+p.ID] = n
			}
		}
	}
	return out
}

func (s *uiServer) servePromises(w http.ResponseWriter, r *http.Request) {
	v, status, err := s.view(r.Context(), r.URL.Query().Get("base"))
	if err != nil {
		s.renderError(w, r, status, err)
		return
	}
	p := promisesPage{V: v, Head: v.Report.Head, Changes: append([]promiseChange{}, v.Promises...), Counts: map[string]int{}}
	// The map shows the covering commit's state, and lists what it fixed forward (spec §3).
	for _, c := range v.Report.Controls {
		if c.ID != "C1" {
			continue
		}
		for _, e := range c.Evidence {
			if !strings.HasPrefix(e.Text, checkFixedForward+":") {
				continue
			}
			for i := range p.Changes {
				if containsString(changeCommits(p.Changes[i]), e.Commit) {
					p.Changes[i].FixedForward = append(p.Changes[i].FixedForward, e.Commit)
				}
			}
		}
	}
	for _, c := range v.Promises {
		for _, pr := range c.Promises {
			p.Counts[pr.State]++
			if pr.Unclear != "" {
				p.Counts["UNCLEAR"]++
			}
		}
	}
	p.Notes = promiseNotes(v, p.Changes)
	for ref, keys := range brokenByTickets(r.Context(), s.root, v.Report.Head) {
		n := p.Notes[ref]
		n.BrokenBy = keys
		p.Notes[ref] = n
	}
	s.renderPage(w, r, "promises.html", p, p)
}

// benchItem is one commit in the review queue.
type benchItem struct {
	Commit   auditCommit `json:"commit"`
	Promises int         `json:"promises"`
	// OutOfArea and Tests say what needs a decision (ui-reviewer-spec §1.5).
	OutOfArea int    `json:"out_of_area"`
	Tests     string `json:"tests,omitempty"`
	// AlsoCovers are the waiting commits of the same change a review of this one covers, folded
	// under it in the queue (CLI-INV-102).
	AlsoCovers []auditCommit `json:"also_covers,omitempty"`
}

// foldedNote is the note on a folded commit opened directly (CLI-INV-102).
type foldedNote struct {
	Change   string `json:"change"`
	Covering string `json:"covering"`
	Link     string `json:"link"`
}

// benchNote is a reviewed commit the gate blocks (§1.9), or the result of a seal (§1.8).
type benchNote struct {
	Commit auditCommit `json:"commit"`
	Text   string      `json:"text"`
	Pass   bool        `json:"pass"`
	Change string      `json:"change,omitempty"`
}

// reviewPage is the review bench (O-2): the queue, or one commit.
type reviewPage struct {
	V       uiView       `json:"-"`
	Head    string       `json:"as_of_head"`
	Queue   []benchItem  `json:"queue"`
	Hidden  []string     `json:"hidden"`
	Commit  *auditCommit `json:"commit,omitempty"`
	Draft   *draftFile   `json:"draft,omitempty"`
	Saved   bool         `json:"saved_draft"`
	Refusal string       `json:"refusal,omitempty"`
	// Area says whether the commit's spec declares an area (change-area-spec.md §3).
	Area string `json:"area,omitempty"`
	// Covers says when the review is one of the whole change, and what it covers (CLI-INV-95).
	Covers string `json:"covers,omitempty"`
	// Declared is the commit's declared model, Model-Config and attestation, as its trailers say
	// (P12 §5); shown, never an answer.
	Declared []string `json:"declared_model,omitempty"`
	// Triage is the review triage: what to read first, how the change was sorted, its size
	// (CLI-INV-112..115).
	Triage *benchTriage `json:"triage,omitempty"`
	// Clarity says which requirement revisions are not asked again, and why (CLI-INV-111).
	Clarity []string `json:"clarity,omitempty"`
	// ui-reviewer-spec R1: who signs, the tests, the spec, the flagged change, the needs-work list,
	// the result of a seal, and a job still running for this commit.
	Signer        string      `json:"signer,omitempty"`
	TestsDeclared bool        `json:"tests_declared"`
	TestsInvalid  string      `json:"tests_invalid,omitempty"`
	Spec          []specText  `json:"spec,omitempty"`
	Lines         []diffLine  `json:"-"`
	FlaggedPast   []string    `json:"flagged_past_cut,omitempty"`
	ProvError     string      `json:"provenance_error,omitempty"`
	NeedsWork     []benchNote `json:"needs_work"`
	// NeedsCommit are the commits a whole-change review covers that does not pass (CLI-INV-139): out
	// of the queue, with their cause's words and a link to their change.
	NeedsCommit []benchNote `json:"needs_commit,omitempty"`
	Sealed      *benchNote  `json:"sealed,omitempty"`
	Job         *benchJob   `json:"job,omitempty"`
	// agent-reviewer-spec §1: whether this page may ask the agent (AgentWhy says why not, always
	// shown since VD-agent-reviewer-on-by-default-d6238a), and its answer by question key.
	AgentOn  bool         `json:"agent_on"`
	AgentCmd agentCommand `json:"-"`
	AgentWhy string       `json:"agent_why,omitempty"`
	// AgentNote says the project's file was ignored (an agent's commit last changed it).
	AgentNote string               `json:"agent_note,omitempty"`
	Agent     *agentReview         `json:"agent,omitempty"`
	AgentBy   map[string]agentItem `json:"-"`
	// Decided is "decided before" per area and untested question (CLI-INV-161), keyed as AgentBy.
	Decided map[string]*decidedBefore `json:"decided_before,omitempty"`
	// Offers are "Make this a standing precedent" on a reviewed commit's accepts (CLI-INV-167).
	Offers []precedentOffer `json:"precedent_offers,omitempty"`
	// Reviewed lists every reviewed claiming commit of the period, passed or needs work, and View is
	// one of them opened read-only from HEAD's records (CLI-INV-91).
	Reviewed []reviewedItem `json:"reviewed"`
	// Folded is set when the open commit is listed under a later one's review (CLI-INV-102); Named
	// are the lines that name each Spec Kit promise, by obligation id (CLI-INV-103).
	Folded *foldedNote              `json:"folded,omitempty"`
	Named  map[string]*promiseLines `json:"-"`
	View   *reviewedView            `json:"reviewed_commit,omitempty"`
	// FastLane is the bench's "Fast lane" section, newest first, and Override the fast-lane seal the
	// open commit overrides (P9 §5, §6).
	FastLane []benchFastLane `json:"fast_lane,omitempty"`
	Override *laneSeal       `json:"override,omitempty"`
	// Locks is the bench's "Accepted by a behavior lock" section, and LockOverride set when the
	// open commit is one of them, opened for a person's review (P13 §6).
	Locks        []benchLock `json:"locks,omitempty"`
	LockOverride bool        `json:"lock_override,omitempty"`
	// Production is the bench's "Production" section (P11 §6): bad outcomes with open suspects and
	// live attributions, each with the exact command a person runs with their own key.
	Production []benchProduction `json:"production,omitempty"`
}

// reviewedItem is one entry of the bench's Reviewed list.
type reviewedItem struct {
	Commit auditCommit `json:"commit"`
	Status string      `json:"status"`
	State  string      `json:"state"`
	Label  string      `json:"label,omitempty"`
	Link   string      `json:"link"`
}

func (s *uiServer) serveReview(w http.ResponseWriter, r *http.Request) {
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
	waiting := waitingCommits(v.Report)
	var shas []string
	for sha := range waiting {
		shas = append(shas, sha)
	}
	// P9 §5: a fast-lane commit no person has reviewed opens for an override, like a waiting one.
	var override *laneSeal
	lockOverride := false
	if sha := r.URL.Query().Get("commit"); sha != "" && r.URL.Query().Get("override") == "1" && !waiting[sha] {
		if override = overrideSeal(v.Report.Lanes, sha); override != nil {
			shas = append(shas, sha)
		} else if lockOverride = lockOverridable(r.Context(), s.root, v.Report.Head, sha); lockOverride {
			shas = append(shas, sha)
		}
	}
	drafts, err := s.draftsOf(r.Context(), v, shas)
	if err != nil {
		s.renderError(w, r, http.StatusInternalServerError, err)
		return
	}
	p := reviewPage{V: v, Head: v.Report.Head, Queue: []benchItem{}, Hidden: []string{}, NeedsWork: []benchNote{}, Reviewed: []reviewedItem{}}
	p.FastLane = fastLaneBench(r.Context(), s.root, v.Report.Lanes, v.Link)
	p.Locks, p.LockOverride = lockBench(r.Context(), s.root, v.Report.Head, v.Link), lockOverride
	p.Production = v.Report.prodBench
	if p.Production == nil {
		p.Production = productionBench(r.Context(), s.root, v.Report.Head)
	}
	for i := range p.FastLane {
		// P10 §4.3: a precedent it used is no longer live; flagged, never voided.
		if why := v.Report.precFlags[p.FastLane[i].Seal.Commit]; why != "" {
			p.FastLane[i].Flag = strings.TrimPrefix(p.FastLane[i].Flag+"; "+why, "; ")
		}
	}
	if v.Actor.Fingerprint != "" && v.Actor.Problem == "" {
		p.Signer = v.Actor.Name + " (key " + v.Actor.Fingerprint + ")"
	}
	gateText := map[string]string{}
	for _, c := range v.Report.Controls {
		if c.ID == "C1" {
			for _, e := range c.Evidence {
				gateText[e.Commit] = e.Text
			}
		}
	}
	for _, c := range v.Report.Commits {
		if t := gateText[c.Commit]; strings.HasPrefix(t, checkBlocked+":") && strings.Contains(t, "NEEDS_WORK") {
			p.NeedsWork = append(p.NeedsWork, benchNote{Commit: c, Text: t})
		}
		if st, ok := v.States[c.Commit]; ok && st.Status != "" && !waiting[c.Commit] {
			p.Reviewed = append(p.Reviewed, reviewedItem{Commit: c, Status: st.Status, State: st.State, Label: st.Label, Link: v.Link("/review", "commit", c.Commit)})
		} else if t := gateText[c.Commit]; strings.HasPrefix(t, checkBlocked+":") && strings.Contains(t, "NEEDS_WORK") {
			// The gate counted a NEEDS_WORK review whose record HEAD does not hold readably: listed, not opened.
			p.Reviewed = append(p.Reviewed, reviewedItem{Commit: c, Status: "NEEDS_WORK", State: checkBlocked, Label: printableUnit(t)})
		}
		if sealed := r.URL.Query().Get("sealed"); sealed != "" && sealed == c.Commit && gateText[c.Commit] != "" {
			p.Sealed = &benchNote{Commit: c, Text: gateText[c.Commit], Pass: strings.HasPrefix(gateText[c.Commit], checkPass+":")}
		}
	}
	// CLI-INV-139: a commit a whole-change review covers that does not pass is never offered; it is
	// listed under "Needs a new commit" until a new commit of its change waits for review.
	covered := coveredCommits(v.Report)
	hasNew := map[string]bool{}
	for _, c := range v.Report.Commits {
		if _, cov := covered[c.Commit]; waiting[c.Commit] && !cov {
			hasNew[v.States[c.Commit].Change] = true
		}
	}
	for _, c := range v.Report.Commits {
		if _, cov := covered[c.Commit]; cov {
			st := v.States[c.Commit]
			if !hasNew[st.Change] {
				note := benchNote{Commit: c, Change: st.Change, Text: "Covered by a review of the whole change that does not pass: fix it in a new commit."}
				if len(st.Causes) > 0 {
					note.Text = st.Causes[0].Words
				}
				p.NeedsCommit = append(p.NeedsCommit, note)
			}
			continue
		}
		d, ok := drafts[c.Commit]
		if !waiting[c.Commit] || !ok {
			continue
		}
		if v.Actor.Name != "" {
			if ok, why := eligible(v.Actor.Name, c, draftOwners(d)); !ok {
				p.Hidden = append(p.Hidden, short(c.Commit, 12)+": "+why)
				continue
			}
		}
		n := 0
		for _, vd := range d.Verdicts {
			n += len(vd.Obligations)
		}
		item := benchItem{Commit: c, Promises: n}
		if area, err := commitArea(r.Context(), s.root, c.Commit); err == nil {
			item.OutOfArea = len(area.Hunks)
		}
		if testsDeclared(r.Context(), s.root, c.Commit) {
			item.Tests = "tests not run yet"
			if local, has := localDraft(s.root, c.Commit); has && local.Tests != nil && local.Tests.Declared {
				missed := 0
				for _, h := range local.Tests.Hunks {
					if h.Result != testsCaught {
						missed++
					}
				}
				item.Tests = fmt.Sprintf("tests run: %d part(s) untested", missed)
				if local.Tests.Baseline != testsPass {
					item.Tests = "tests run: they do not pass reliably"
				} else if missed == 0 {
					item.Tests = "tests run: every part tested"
				}
			}
		}
		p.Queue = append(p.Queue, item)
	}
	under, err := s.foldQueue(r.Context(), v, &p)
	if err != nil {
		s.renderError(w, r, http.StatusInternalServerError, err)
		return
	}
	if sha := r.URL.Query().Get("commit"); sha != "" {
		var found *auditCommit
		for i := range v.Report.Commits {
			if v.Report.Commits[i].Commit == sha {
				found = &v.Report.Commits[i]
			}
		}
		d, ok := drafts[sha]
		// A reviewed commit opens read-only, from the records at HEAD; never its local draft (CLI-INV-91).
		if st, reviewed := v.States[sha]; found != nil && !waiting[sha] && override == nil && !lockOverride && reviewed && st.Status != "" {
			statements := map[string]string{}
			for _, pc := range v.Promises {
				if pc.Change == st.Change {
					for _, pr := range pc.Promises {
						statements[pr.ID] = pr.Statement
					}
				}
			}
			view, err := buildReviewed(r.Context(), s.root, v.Report, *found, st.State, statements)
			if err != nil {
				s.renderError(w, r, http.StatusInternalServerError, err)
				return
			}
			if view != nil {
				p.View = view
				p.Offers = precedentOffers(r.Context(), s.root, v.Report.Head, sha)
				s.renderPage(w, r, "review.html", p, p)
				return
			}
		}
		if found == nil || !ok {
			s.renderError(w, r, http.StatusNotFound, fmt.Errorf("commit %s is not waiting for review in this period", printableUnit(short(sha, 12))))
			return
		}
		unit, coverDrafts, err := s.benchCoverage(r.Context(), v, &d)
		if err != nil {
			s.renderError(w, r, http.StatusUnprocessableEntity, err)
			return
		}
		d, area, err := withUnitArea(r.Context(), s.root, d, unit)
		if err != nil {
			s.renderError(w, r, http.StatusInternalServerError, err)
			return
		}
		if unit.covering() {
			d.Touched = touchedBy(r.Context(), s.root, unit, area.Hunks)
		}
		if d, err = s.benchCarry(r.Context(), v, unit, d); err != nil {
			s.renderError(w, r, http.StatusInternalServerError, err)
			return
		}
		for _, c := range d.ClarityReviewed {
			p.Clarity = append(p.Clarity, clarityLine(c))
		}
		p.Area = areaNote(area)
		for _, l := range offLimitsSaid(r.Context(), s.root, unit) {
			p.Area = strings.TrimSpace(p.Area + " " + strings.ToUpper(l[:1]) + l[1:] + ".")
		}
		for _, l := range fromSaid(r.Context(), s.root, unit.Commit, commitClaims(r.Context(), s.root, unit.Commit)) {
			p.Area = strings.TrimSpace(p.Area + " " + l + ".")
		}
		p.Covers = coverNote(unit, area)
		p.Declared = declaredModelNotes(r.Context(), s.root, sha)
		if saved, has := localDraft(s.root, sha); has {
			if merged, err := mergeDecisions(d, saved); err == nil {
				d, p.Saved = merged, true
			}
		}
		p.TestsDeclared = testsDeclared(r.Context(), s.root, sha)
		p.TestsInvalid = testsConfigProblem(r.Context(), s.root, sha)
		if prov, err := unitProvenance(r.Context(), s.root, unit, false); err == nil {
			d.Provenance = &prov
		} else {
			p.ProvError = printableUnit(err.Error())
		}
		p.Commit, p.Draft = found, &d
		p.Decided = decidedFor(r.Context(), newPrecEnv(s.root, nil).withHead(v.Report.Head, v.Promises), v.Report.Head, unit, d)
		if l, ok := under[sha]; ok {
			p.Folded = &foldedNote{Change: "sdd:" + v.folds[l].Change, Covering: short(l, 12), Link: v.Link("/review", "commit", l)}
		}
		if err := reviewerFor(v.Actor, *found, d); err != nil {
			p.Refusal = err.Error()
		} else if err := coverReviewerFor(v, unit, coverDrafts); err != nil {
			p.Refusal = err.Error()
		}
		p.Spec = benchSpec(r.Context(), s.root, sha, area)
		p.Lines, p.FlaggedPast = benchDiffUnit(r.Context(), s.root, unit, benchFlags(d))
		specDirs := specFolders(r.Context(), s.root, sha)
		var testPaths []string
		if cfg, found, err := readTestsConfig(r.Context(), s.root, strings.TrimSpace(gitOutput(r.Context(), s.root, "rev-parse", "--verify", "--quiet", sha+"^1"))); found && err == nil {
			testPaths = cfg.Paths
		}
		p.Named = nameLines(p.Lines, d, specDirs, testPaths...)
		if job, ok := s.jobs.snapshot(sha); ok {
			p.Job = &job
		}
		// On by default; the page always says why when it cannot run (VD-agent-reviewer-on-by-default-d6238a).
		if why := agentProblem(r.Context(), s.root, sha, s.agentReview); why == "" {
			p.AgentOn = true
			cfg, ignored, _ := agentSettings(r.Context(), s.root, sha)
			p.AgentCmd = describeAgentCommand(r.Context(), s.root, sha, cfg)
			p.AgentNote = ignored
		} else {
			p.AgentWhy = why
		}
		// An answer is shown only while it still fits the questions (spec §1.6). An override shows the
		// fast-lane verifier's answers instead, never pre-selected and never recorded (P9 §5).
		if override != nil {
			p.Override = override
			p.AgentOn, p.AgentWhy = false, "not asked on an override: the fast-lane verifier's answers sit beside each question instead"
			if rv, by := overrideAgent(*override); rv != nil {
				p.Agent, p.AgentBy = rv, by
			}
		} else if d.Agent != nil && checkDraftAgent(d.Agent, d) == nil {
			p.Agent, p.AgentBy = d.Agent, map[string]agentItem{}
			for _, it := range d.Agent.Answer.Answers {
				p.AgentBy[it.Question] = it
			}
			agentLineNotes(p.Lines, d) // CLI-INV-114
		}
		// Review triage (CLI-INV-112, 115): read these first, caught code folded in place.
		tri := triageFirst(r.Context(), s.root, unit, d, specDirs)
		from, _, _ := unitChanges(r.Context(), s.root, unit)
		markNotShown(&tri, p.Lines, unit, from)
		p.Lines = foldView(p.Lines, tri, d)
		p.Triage = &tri
	}
	s.renderPage(w, r, "review.html", p, p)
}

// printableText keeps newlines and tabs but replaces other control characters.
func printableText(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || r >= 0x20 && r != 0x7f {
			return r
		}
		return '?'
	}, s)
}

// reviewDecision is one choice from the bench, addressed by its place in the ledger draft and
// checked against the obligation id there.
type reviewDecision struct {
	Part         string `json:"part"` // "review" or "verdict"
	Group        int    `json:"group"`
	Index        int    `json:"index"`
	ObligationID string `json:"obligation_id"`
	// RequirementID and RequirementSHA bind a review decision to its requirement revision
	// (CLI-INV-111): a decision for a revision the draft now carries is set aside, one for a revision
	// neither asked nor carried is refused.
	RequirementID  string `json:"requirement_id,omitempty"`
	RequirementSHA string `json:"requirement_sha256,omitempty"`
	Outcome        string `json:"outcome"`
	Finding        string `json:"finding,omitempty"`
	// Path and Lines address an out-of-area entry (part "area"); Outcome is accept or reject and
	// Finding the reason.
	Path  string `json:"path,omitempty"`
	Lines string `json:"lines,omitempty"`
}

type reviewRequest struct {
	Base      string           `json:"base"`
	Commit    string           `json:"commit"`
	Decisions []reviewDecision `json:"decisions"`
	// Confirm is the second click that runs a command the project configured instead of the default
	// agent, after the page showed it (agent-reviewer code review F1).
	Confirm bool `json:"confirm,omitempty"`
}

// benchCarry is CLI-INV-111 on the bench: judged from the review's base (the covering unit's, else the
// period's) with the roles of the commit and every commit the review covers.
func (s *uiServer) benchCarry(ctx context.Context, v uiView, unit reviewUnit, d draftFile) (draftFile, error) {
	if s.carry == nil {
		return d, nil
	}
	base := v.Report.Base
	if unit.covering() {
		base = unit.Base
	}
	if !sha40RE.MatchString(base) {
		if sha, err := resolveCommit(ctx, s.root, base); err == nil {
			base = sha
		}
	}
	if c, ok := v.carries[carryKey(d.Commit, base, unit.Covers)]; ok {
		return withClarityCarry(d, base, c), nil // prefetched in the compute's one store session
	}
	// A view not from the store's compute (a test's stub) carries nothing, so it never opens a store
	// of its own (the gate's packages run in parallel on one embedded-Postgres port).
	if v.carries == nil {
		return d, nil
	}
	key := fmt.Sprintf("%x\x00%s\x00%s\x00%s", uiRepoFingerprint(ctx, s.root), d.Commit, base, strings.Join(unit.Covers, ","))
	s.carryMu.Lock()
	carried, ok := s.carryMemo[key]
	s.carryMu.Unlock()
	if !ok {
		var err error
		if carried, err = s.carry(ctx, d.Commit, base, unit.Covers); err != nil {
			return d, nil // asked in full, as before (code review L1); seal stays strict
		}
		s.carryMu.Lock()
		if s.carryMemo == nil || len(s.carryMemo) > 256 {
			s.carryMemo = map[string]map[string][]clarityRecord{}
		}
		s.carryMemo[key] = carried
		s.carryMu.Unlock()
	}
	return withClarityCarry(d, base, carried), nil
}

// applyDecisions copies the bench's choices onto the ledger draft and names the reviewer.
func applyDecisions(d draftFile, reviewer string, decisions []reviewDecision) (draftFile, error) {
	if d.Tests != nil {
		t := *d.Tests
		t.Hunks = append([]testsHunk{}, t.Hunks...)
		d.Tests = &t
	}
	for _, dec := range decisions {
		switch dec.Part {
		case "review":
			if dec.RequirementID != "" || dec.RequirementSHA != "" {
				g := -1
				for i, r := range d.Reviews {
					if r.Requirement.RecordID == dec.RequirementID && r.Requirement.ArtifactSHA256 == dec.RequirementSHA {
						g = i
					}
				}
				if g < 0 {
					carried := false
					for _, c := range d.ClarityReviewed {
						carried = carried || (c.RequirementID == dec.RequirementID && c.ArtifactSHA256 == dec.RequirementSHA)
					}
					if carried {
						continue // already reviewed and counting: set aside, the other answers stand
					}
					return d, errors.New("the page is out of date; reload it")
				}
				dec.Group = g
			}
			if dec.Group < 0 || dec.Group >= len(d.Reviews) || dec.Index < 0 || dec.Index >= len(d.Reviews[dec.Group].Obligations) {
				return d, errors.New("a decision names no obligation of this commit")
			}
			o := &d.Reviews[dec.Group].Obligations[dec.Index]
			if o.ObligationID != dec.ObligationID {
				return d, errors.New("the commit's promises changed; reload the page")
			}
			if err := checkReasonOrEmpty(dec.Finding); err != nil {
				return d, err
			}
			o.Outcome, o.Finding = dec.Outcome, dec.Finding
		case "verdict":
			if dec.Group < 0 || dec.Group >= len(d.Verdicts) || dec.Index < 0 || dec.Index >= len(d.Verdicts[dec.Group].Obligations) {
				return d, errors.New("a decision names no obligation of this commit")
			}
			o := &d.Verdicts[dec.Group].Obligations[dec.Index]
			if o.ObligationID != dec.ObligationID {
				return d, errors.New("the commit's promises changed; reload the page")
			}
			// The reviewer's reason is kept, and checked, only on Not kept and Inconclusive (CLI-INV-136);
			// a refused reason changes nothing.
			reason := ""
			if dec.Outcome == "NOT_SATISFIED" || dec.Outcome == "INCONCLUSIVE" {
				if err := checkReasonOrEmpty(dec.Finding); err != nil {
					return d, err
				}
				reason = strings.TrimSpace(dec.Finding)
			}
			o.Outcome, o.Reason = dec.Outcome, reason
		case "area":
			if dec.Index < 0 || dec.Index >= len(d.OutOfArea) {
				return d, errors.New("a decision names no line range of this commit")
			}
			a := &d.OutOfArea[dec.Index]
			if a.Path != dec.Path || a.Lines != dec.Lines {
				return d, errors.New("the commit's lines outside its area changed; reload the page")
			}
			if err := checkReasonOrEmpty(dec.Finding); err != nil {
				return d, err
			}
			a.Decision, a.Reason = dec.Outcome, dec.Finding
		case "dropped":
			if dec.Index < 0 || dec.Index >= len(d.Dropped) {
				return d, errors.New("a decision names no dropped promise of this change")
			}
			dp := &d.Dropped[dec.Index]
			if dp.Requirement+" "+dp.Obligation != dec.Path+" "+dec.Lines {
				return d, errors.New("the change's dropped promises changed; reload the page")
			}
			if err := checkReasonOrEmpty(dec.Finding); err != nil {
				return d, err
			}
			dp.Decision, dp.Reason = dec.Outcome, dec.Finding
		case "tests":
			if d.Tests == nil || dec.Index < 0 || dec.Index >= len(d.Tests.Hunks) {
				return d, errors.New("a decision names no tested part of this commit; run the tests first")
			}
			h := &d.Tests.Hunks[dec.Index]
			if h.Path != dec.Path || h.Lines != dec.Lines {
				return d, errors.New("the commit's test results changed; reload the page")
			}
			if h.Result == testsCaught {
				return d, errors.New("a part the tests caught needs no decision")
			}
			if err := checkReasonOrEmpty(dec.Finding); err != nil {
				return d, err
			}
			h.Decision, h.Reason = dec.Outcome, dec.Finding
		default:
			return d, errors.New("a decision has no part")
		}
	}
	d.DeclaredReviewer = reviewer
	return d, nil
}

func checkReasonOrEmpty(s string) error {
	if s == "" {
		return nil
	}
	return checkReason(s)
}

// undecided lists the obligations without a valid outcome; seal would refuse them.
func undecided(d draftFile, testsDeclared bool) []string {
	var out []string
	for _, r := range d.Reviews {
		for _, o := range r.Obligations {
			switch o.Outcome {
			case "VERIFIABLE", "AMBIGUOUS", "UNTESTABLE", "CONTRADICTORY":
			default:
				out = append(out, "is "+o.ObligationID+" clear enough to verify?")
			}
		}
	}
	for _, v := range d.Verdicts {
		for _, o := range v.Obligations {
			switch o.Outcome {
			case "SATISFIED", "NOT_SATISFIED", "INCONCLUSIVE":
			default:
				out = append(out, "does the code keep "+o.ObligationID+"?")
			}
		}
	}
	for _, a := range d.OutOfArea {
		switch {
		case a.Decision == "reject", a.Decision == "accept" && checkReason(a.Reason) == nil:
		case a.Decision == "accept":
			out = append(out, "why accept "+printableUnit(a.Path)+" "+a.Lines+"?")
		default:
			out = append(out, "accept or reject "+printableUnit(a.Path)+" "+a.Lines+" (outside the area)?")
		}
	}
	if testsDeclared {
		switch t := d.Tests; {
		case t == nil || !t.Declared:
			out = append(out, "run the tests first")
		case t.Invalid != "":
			out = append(out, "fix "+testsConfigPath+": "+printableUnit(t.Invalid))
		default:
			for _, h := range t.Hunks {
				switch {
				case h.Result == testsCaught, h.Decision == "reject", h.Decision == "accept" && checkReason(h.Reason) == nil:
				case h.Decision == "accept":
					out = append(out, "why accept "+printableUnit(h.Path)+" "+h.Lines+"?")
				default:
					out = append(out, "accept or reject "+printableUnit(h.Path)+" "+h.Lines+" (no test checks it)?")
				}
			}
		}
	}
	return out
}

// serveReviewAct handles draft (save the local draft), preview (what sealing writes), tests (run the
// declared tests in the background) and seal (in the background when tests are declared: they run
// first, with no lock held; ui-reviewer-spec §1.1).
func (s *uiServer) serveReviewAct(w http.ResponseWriter, r *http.Request, act string) {
	var req reviewRequest
	// Up to areaMaxTotal out-of-area decisions with 500-character reasons (review F4).
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, uiMaxReviewBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || !sha40RE.MatchString(req.Commit) {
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
	var commit *auditCommit
	for i := range v.Report.Commits {
		if v.Report.Commits[i].Commit == req.Commit && v.Report.Commits[i].Class == classClaimed {
			commit = &v.Report.Commits[i]
		}
	}
	if commit == nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "that commit does not claim a spec in this period"})
		return
	}
	// Only a commit waiting for review: a reviewed one's code is never run, nor its draft overwritten,
	// from the bench (code review F2). A fast-lane commit no person has reviewed may be overridden
	// (P9 §5); asking the agent reviewer is not part of an override.
	overriding := !waitingForReview(v.Report, req.Commit) && act != "agent" &&
		(overrideSeal(v.Report.Lanes, req.Commit) != nil || lockOverridable(r.Context(), s.root, v.Report.Head, req.Commit))
	if !waitingForReview(v.Report, req.Commit) && !overriding {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "that commit is not waiting for review"})
		return
	}
	drafts, err := s.drafts(r.Context(), []string{req.Commit})
	truth, ok := drafts[req.Commit]
	if err != nil || !ok {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "the record holds no review draft for that commit"})
		return
	}
	unit, coverDrafts, err := s.benchCoverage(r.Context(), v, &truth)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
		return
	}
	if truth, _, err = withUnitArea(r.Context(), s.root, truth, unit); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if truth, err = s.benchCarry(r.Context(), v, unit, truth); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if err := reviewerFor(v.Actor, *commit, truth); err != nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
		return
	}
	// A review of the whole change must be independent of every commit it covers (CLI-INV-95).
	if err := coverReviewerFor(v, unit, coverDrafts); err != nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
		return
	}
	// The test run is never in the record: it is carried from the local draft, and the request only
	// decides its hunks (review F1).
	declared := testsDeclared(r.Context(), s.root, req.Commit)
	if local, has := localDraft(s.root, req.Commit); has && local.Commit == req.Commit {
		truth.Tests = local.Tests
		truth.Agent = local.Agent
	}
	edited, err := applyDecisions(truth, v.Actor.Name, req.Decisions)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
		return
	}
	dir := draftDir(s.root, req.Commit)
	short12 := req.Commit[:12]
	switch act {
	case "draft":
		if err := writeLocalDraft(s.root, req.Commit, edited); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"saved": filepath.ToSlash(filepath.Join(".proofbound", "drafts", req.Commit, "draft.json"))})
	case "preview":
		if missing := undecided(edited, declared); len(missing) > 0 {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "decide every promise first", "missing": missing})
			return
		}
		var files []string
		for i := range edited.Reviews {
			files = append(files, fmt.Sprintf("docs/verification/verdicts/RR-%s-%d.md (+ .sig)", short12, i+1))
		}
		for i := range edited.Verdicts {
			files = append(files, fmt.Sprintf("docs/verification/verdicts/OV-%s-%d.md (+ .sig)", short12, i+1))
		}
		if len(edited.OutOfArea) > 0 {
			files = append(files, areaRecordPath(req.Commit)+" (signed)")
		}
		if declared {
			files = append(files, testsRecordPath(req.Commit)+" (signed)")
		}
		files = append(files, provRecordPath(req.Commit)+" (signed)")
		if unit.covering() {
			files = append(files, fixfwdRecordPath(req.Commit)+" (signed: the commits this review of the whole change covers)")
		}
		warnings := sealWarnings(edited)
		// A draft is one per commit, so it may hold decisions saved under another of this page's keys;
		// sealing signs them as the acting reviewer (CLI-INV-130).
		if local, has := localDraft(s.root, req.Commit); has && local.DeclaredReviewer != "" && local.DeclaredReviewer != v.Actor.Name {
			warnings = append(warnings, "these decisions were saved as "+printableUnit(local.DeclaredReviewer)+"; sealing signs them as "+printableUnit(v.Actor.Name))
		}
		switch err := checkDraftAgent(edited.Agent, edited); {
		case edited.Agent == nil:
		case errors.Is(err, errAgentStale):
			warnings = append(warnings, "the agent's answer no longer fits these questions (the tests ran again?): it will not be recorded; ask the agent again to record one")
		case err != nil:
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
			return
		default:
			files = append(files, agentRecordPath(req.Commit)+" (signed: the agent's answer and where you differ)")
			for _, d := range agentDifferences(edited) {
				warnings = append(warnings, "you differ from the agent: "+d)
			}
		}
		files = append(files, "gates/ready-"+short12+".yaml")
		writeJSON(w, http.StatusOK, map[string]any{"reviewer": v.Actor.Name + " (key " + v.Actor.Fingerprint + ")", "files": files, "commit_message": "review " + short12, "warnings": warnings})
	case "agent":
		// On by default, run only on this click (VD-agent-reviewer-on-by-default-d6238a).
		if why := agentProblem(r.Context(), s.root, req.Commit, s.agentReview); why != "" {
			// 404 while the page was started with --no-agent-review; 422 when it is on but refused.
			status := http.StatusNotFound
			if s.agentReview {
				status = http.StatusUnprocessableEntity
			}
			writeJSON(w, status, map[string]string{"error": why})
			return
		}
		cfg, _, _ := agentSettings(r.Context(), s.root, req.Commit)
		if cmd := describeAgentCommand(r.Context(), s.root, req.Commit, cfg); !cmd.Default && !req.Confirm {
			writeJSON(w, http.StatusConflict, map[string]any{"error": "this runs a command the project configured, not Claude Code; read it on the page and confirm", "command": cmd.Argv, "set_by": cmd.SetBy})
			return
		}
		if err := writeLocalDraft(s.root, req.Commit, edited); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		sha := req.Commit
		asked := edited
		if prov, err := commitProvenance(r.Context(), s.root, sha); err == nil {
			asked.Provenance = &prov
		}
		asked.decidedCtx = agentDecidedContext(r.Context(), newPrecEnv(s.root, nil).withHead(v.Report.Head, v.Promises), v.Report.Head, asked)
		err := s.jobs.start(s.jobContext(r), "agent", sha, func(ctx context.Context, say func(string)) (map[string]any, error) {
			rv, err := agentReviewCommit(ctx, s.root, asked, cfg, say)
			if err != nil {
				return nil, err
			}
			select {
			case s.gate <- struct{}{}:
				defer s.release()
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			d := edited
			if local, has := localDraft(s.root, sha); has && local.Commit == sha {
				d = local
			}
			// An answer to questions that changed meanwhile (a new test run) is not kept.
			if err := checkDraftAgent(rv, d); err != nil {
				return nil, errors.New("the questions changed while the agent answered (the tests ran again?); ask the agent again")
			}
			d.Agent = rv
			if err := writeLocalDraft(s.root, sha, d); err != nil {
				return nil, err
			}
			return map[string]any{"saved": true}, nil
		})
		if err != nil {
			writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]any{"job": "agent"})
	case "tests":
		if !declared {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "this project declares no tests (" + testsConfigPath + ")"})
			return
		}
		if why := testsConfigProblem(r.Context(), s.root, req.Commit); why != "" {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": why})
			return
		}
		if err := writeLocalDraft(s.root, req.Commit, edited); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		sha := req.Commit
		err := s.jobs.start(s.jobContext(r), "tests", sha, func(ctx context.Context, say func(string)) (map[string]any, error) {
			res, err := s.runTests(ctx, unit, say)
			if err != nil {
				return nil, err
			}
			// The merge and write take the request gate, so a Save cannot land in between (F7).
			select {
			case s.gate <- struct{}{}:
				defer s.release()
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			d := edited
			if local, has := localDraft(s.root, sha); has && local.Commit == sha {
				d = local
			}
			kept := keepTestsDecisions(res, d.Tests)
			d.Tests = &kept
			if err := writeLocalDraft(s.root, sha, d); err != nil {
				return nil, err
			}
			return map[string]any{"saved": true}, nil
		})
		if err != nil {
			writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]any{"job": "tests"})
	case "seal":
		if missing := undecided(edited, declared); len(missing) > 0 {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "decide every promise first", "missing": missing})
			return
		}
		if err := writeLocalDraft(s.root, req.Commit, edited); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if !declared {
			result, err := s.sealAndCommit(r.Context(), req.Commit, dir, nil)
			if err != nil {
				writeJSON(w, sealStatus(err), map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, result)
			return
		}
		// The decisions submitted with this click are sealed, even if the draft is saved again
		// meanwhile: they are copied to a folder of the job's own.
		snapshot, err := os.MkdirTemp("", "proofbound-seal-")
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		body, _ := json.MarshalIndent(edited, "", "  ")
		if err := os.WriteFile(filepath.Join(snapshot, "draft.json"), append(body, '\n'), 0o644); err != nil {
			_ = os.RemoveAll(snapshot)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		sha := req.Commit
		err = s.jobs.start(s.jobContext(r), "seal", sha, func(ctx context.Context, say func(string)) (map[string]any, error) {
			defer os.RemoveAll(snapshot)
			say("tests: running them again before sealing (a seal never trusts an earlier run)")
			res, err := s.runTests(ctx, unit, say)
			if err != nil {
				return nil, err
			}
			ran := &sealTestsRun{Commit: sha, Result: res}
			if unit.covering() {
				ran.Unit = unit.key()
			}
			return s.sealAndCommit(ctx, sha, snapshot, ran)
		})
		if err != nil {
			_ = os.RemoveAll(snapshot)
			writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]any{"job": "seal"})
	}
}

// errCommitRefused marks a seal whose files git would not commit (409).
type errCommitRefused struct{ error }

func sealStatus(err error) int {
	var refused errCommitRefused
	if errors.As(err, &refused) {
		return http.StatusConflict
	}
	return http.StatusUnprocessableEntity
}

// sealAndCommit seals dir and commits exactly the written files. Without ran (no tests declared) it is
// called under the request lock; with ran it takes the lock itself, after the tests.
func (s *uiServer) sealAndCommit(ctx context.Context, sha, dir string, ran *sealTestsRun) (map[string]any, error) {
	if ran != nil {
		select {
		case s.gate <- struct{}{}:
			defer s.release()
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	// Once sealing starts it finishes, even if the server is stopping: a half-made commit would leave
	// staged files behind (code review F8).
	ctx = context.WithoutCancel(ctx)
	var out bytes.Buffer
	if err := s.seal(ctx, dir, ran, &out); err != nil {
		return nil, err
	}
	var written []string
	for _, line := range strings.Split(out.String(), "\n") {
		if rel, ok := strings.CutPrefix(line, "wrote "); ok {
			written = append(written, rel)
		}
	}
	committed, note, err := commitPaths(ctx, s.root, written, "review "+sha[:12])
	if err != nil {
		return nil, errCommitRefused{err}
	}
	return map[string]any{"committed": committed, "note": note, "files": written, "seal": printableText(out.String())}, nil
}

// sealWarnings says, before sealing, what will make the review NEEDS_WORK whatever the promises say.
func sealWarnings(d draftFile) []string {
	var out []string
	for _, dp := range d.Dropped {
		if dp.Decision != "accept" || checkReason(dp.Reason) != nil {
			out = append(out, "you have not accepted dropping "+printableUnit(dp.Requirement)+" "+printableUnit(dp.Obligation)+" (promised by "+short(dp.Commit, 12)+"): the review will be NEEDS_WORK")
		}
	}
	for _, a := range d.OutOfArea {
		if a.Decision == "reject" {
			out = append(out, "you reject "+printableUnit(a.Path)+" "+a.Lines+" (outside the area): the review will be NEEDS_WORK")
		}
	}
	if t := d.Tests; t != nil && t.Declared {
		switch {
		case t.Baseline == testsUnreliable:
			out = append(out, "the tests passed, then failed run again unchanged: the review will be NEEDS_WORK")
		case t.Baseline != "" && t.Baseline != testsPass:
			out = append(out, "the tests do not pass at this commit ("+t.Baseline+"): the review will be NEEDS_WORK")
		case len(t.Hunks) > 0 && t.Whole != testsCaught:
			out = append(out, "the tests did not catch the whole change undone: the review will be NEEDS_WORK")
		}
		for _, h := range t.Hunks {
			if h.Result != testsCaught && h.Decision == "reject" {
				out = append(out, "you reject "+printableUnit(h.Path)+" "+h.Lines+" (no test checks it): the review will be NEEDS_WORK")
			}
		}
	}
	return out
}

// commitPaths commits exactly these new paths; on a git failure they are unstaged and removed, so a
// retry starts clean (as writeAndCommit does for one record).
func commitPaths(ctx context.Context, root string, rels []string, message string) (bool, string, error) {
	if len(rels) == 0 {
		return false, "", errors.New("the seal wrote nothing")
	}
	undo := func(out string) (bool, string, error) {
		_, _ = gitRun(ctx, root, append([]string{"rm", "-q", "--cached", "--ignore-unmatch", "--"}, rels...)...)
		for _, rel := range rels {
			_ = os.Remove(filepath.Join(root, filepath.FromSlash(rel)))
		}
		return false, "", fmt.Errorf("not recorded: git could not commit %s: %s", message, out)
	}
	if out, err := gitRun(ctx, root, append([]string{"add", "-f", "--"}, rels...)...); err != nil {
		return undo(out)
	}
	who, unsigned := pageCommitArgs(ctx, root) // the signer's identity (CLI-INV-132)
	if out, err := gitRun(ctx, root, append(append(who, "commit", "-q", "-m", message, "--"), rels...)...); err != nil {
		return undo(out)
	}
	if unsigned != "" {
		return true, unsigned, nil
	}
	return true, "committed", nil
}

func (s *uiServer) serveAgentDoc(w http.ResponseWriter, r *http.Request) {
	v, status, err := s.view(r.Context(), r.URL.Query().Get("base"))
	if err != nil {
		s.renderError(w, r, status, err)
		return
	}
	task, _ := currentTask(s.root)
	ans := agentNext(v.Report, v.Promises, task)
	raw, _ := json.MarshalIndent(ans, "", "  ")
	s.renderPage(w, r, "agent.html", map[string]any{"V": v, "Task": task, "Example": string(raw)}, ans)
}

func (s *uiServer) serveAgentNext(w http.ResponseWriter, r *http.Request) {
	v, status, err := s.view(r.Context(), r.URL.Query().Get("base"))
	if err != nil {
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	task := r.URL.Query().Get("task")
	if task == "" {
		task, _ = currentTask(s.root)
	} else if name, ok := strings.CutPrefix(task, "sdd:"); !ok || !taskNameRE.MatchString(name) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "task must be sdd:<change>"})
		return
	}
	writeJSON(w, http.StatusOK, agentNext(v.Report, v.Promises, task))
}

// benchCoverage makes the bench's review of sha one of the whole change when its covered set, from
// the period's base and the period's review states, is not empty (CLI-INV-95), exactly as `review
// draft --base <period base>` would; it sets the draft's base, covers and dropped promises and
// returns the unit with the covered commits' ledger drafts.
func (s *uiServer) benchCoverage(ctx context.Context, v uiView, d *draftFile) (reviewUnit, map[string]draftFile, error) {
	lines := v.Report.reviewStates
	change := coveringChange(ctx, s.root, d.Commit)
	covers := coveredSet(ctx, s.root, d.Commit, change, lines)
	if len(covers) == 0 {
		return oneCommitUnit(ctx, s.root, d.Commit), nil, nil
	}
	drafts, err := s.draftsOf(ctx, v, covers)
	if err != nil {
		return reviewUnit{}, nil, err
	}
	fresh := func(_ context.Context, sha string) (draftFile, error) {
		if dd, ok := drafts[sha]; ok {
			return dd, nil
		}
		return draftFile{}, errors.New("not bound")
	}
	u, _, dropped, err := reviewCoverage(ctx, s.root, d.Commit, v.Report.Base, lines, *d, fresh)
	if err != nil {
		return reviewUnit{}, nil, err
	}
	d.Base, d.Covers, d.Dropped = u.Base, u.Covers, dropped
	return u, drafts, nil
}

// coverNote is the bench's one line about a review of the whole change.
func coverNote(u reviewUnit, area areaResult) string {
	if !u.covering() {
		return ""
	}
	note := fmt.Sprintf("This is a review of the whole change from %s: earlier commits %s did not pass, so you judge everything the change did since the base, not only this commit. If you pass it, they count as fixed forward.", short(u.Base, 12), shortJoin(u.Covers))
	for _, p := range area.Reconsidered {
		note += " " + printableUnit(p) + " is inside the area, but holds (or took over, in a move) a part an earlier review of this change rejected: decide its hunks again."
	}
	for _, w := range area.Warnings {
		note += " Warning: " + printableUnit(w) + "."
	}
	return note
}

// coverReviewerFor checks that the local actor may review every commit a review of the whole change
// covers, by C8's rule with each covered commit's owners (CLI-INV-95).
func coverReviewerFor(v uiView, u reviewUnit, drafts map[string]draftFile) error {
	for _, c := range u.Covers {
		for _, cm := range v.Report.Commits {
			if cm.Commit != c {
				continue
			}
			if ok, why := eligible(v.Actor.Name, cm, draftOwners(drafts[c])); !ok {
				return fmt.Errorf("you may not review this change as a whole: for %s, %s", short(c, 12), why)
			}
		}
	}
	return nil
}

// draftsOf serves the ledger drafts of shas from the request's compute and opens the store only for a
// sha it did not read (CLI-INV-101).
func (s *uiServer) draftsOf(ctx context.Context, v uiView, shas []string) (map[string]draftFile, error) {
	out := map[string]draftFile{}
	var missing []string
	for _, sha := range shas {
		if !v.prefetched[sha] {
			missing = append(missing, sha)
		} else if d, ok := v.drafts[sha]; ok {
			out[sha] = d.detached()
		}
	}
	if len(missing) == 0 {
		return out, nil
	}
	more, err := s.drafts(ctx, missing)
	if err != nil {
		return nil, err
	}
	for sha, d := range more {
		out[sha] = d
	}
	return out, nil
}

// detached copies the parts of a cached draft a request writes in place (mergeDecisions writes each
// obligation's outcome and finding; benchCoverage sets the covering fields), so no request changes
// the cache (CLI-INV-101).
func (d draftFile) detached() draftFile {
	d.Reviews = cloneSlice(d.Reviews)
	for i := range d.Reviews {
		d.Reviews[i].Obligations = cloneSlice(d.Reviews[i].Obligations)
	}
	d.Verdicts = cloneSlice(d.Verdicts)
	for i := range d.Verdicts {
		d.Verdicts[i].Obligations = cloneSlice(d.Verdicts[i].Obligations)
		for j := range d.Verdicts[i].Obligations {
			d.Verdicts[i].Obligations[j].EvidenceRefs = cloneSlice(d.Verdicts[i].Obligations[j].EvidenceRefs)
		}
	}
	d.OutOfArea, d.Covers, d.Dropped = cloneSlice(d.OutOfArea), cloneSlice(d.Covers), cloneSlice(d.Dropped)
	return d
}

// cloneSlice copies a slice, keeping nil nil and empty empty (the JSON twin tells them apart).
func cloneSlice[T any](xs []T) []T {
	if xs == nil {
		return nil
	}
	return append(make([]T, 0, len(xs)), xs...)
}

// queueFold is one change's latest waiting commit, with the covered set a review of it would have
// (CLI-INV-95) and the waiting commits that fold under it when this person may review the whole.
type queueFold struct {
	Change string
	Covers []string
	Folded []string
}

// queueFolds reads, from git once per compute, CLI-INV-102's rules 1 and 2: for each change, its
// latest waiting commit L (in the period's order) that claims exactly that change and is not a merge,
// and the other such waiting commits in L's covered set. Keyed by L; never nil.
func queueFolds(ctx context.Context, root string, rep auditReport) map[string]queueFold {
	out := map[string]queueFold{}
	lines := rep.reviewStates
	waiting := map[string]bool{}
	for _, c := range rep.Controls {
		if c.ID != "C1" {
			continue
		}
		for _, e := range c.Evidence {
			if state, _, _ := strings.Cut(e.Text, ": "); state == checkNoReview {
				waiting[e.Commit] = true
			}
		}
	}
	byChange, latest := map[string][]string{}, map[string]string{}
	covered := coveredCommits(rep)
	for _, c := range rep.Commits {
		if !waiting[c.Commit] {
			continue
		}
		// Rule 1: exactly one claim, an exact sdd:<change>, and not a merge (coveringChange).
		if ch := coveringChange(ctx, root, c.Commit); ch != "" {
			byChange[ch] = append(byChange[ch], c.Commit)
			// A covered commit folds under a later one but never heads a fold (CLI-INV-139).
			if _, cov := covered[c.Commit]; !cov {
				latest[ch] = c.Commit
			}
		}
	}
	for ch, l := range latest {
		if len(byChange[ch]) < 2 {
			continue
		}
		covers := coveredSet(ctx, root, l, ch, lines)
		// A bench page for L must be able to start the review of the whole change from the period's
		// base (reviewCoverage): otherwise folding would leave the change with no openable entry.
		if baseProblem(ctx, root, rep.Base, l, "", covers) != "" || interveningRule(ctx, root, rep.Base, l, covers) != "" {
			continue
		}
		f := queueFold{Change: ch, Covers: covers}
		for _, w := range byChange[ch] {
			// Rule 2: W is in the covered set of a review of L.
			if w != l && containsString(covers, w) {
				f.Folded = append(f.Folded, w)
			}
		}
		if len(f.Folded) > 0 {
			out[l] = f
		}
	}
	return out
}

// foldQueue lists a change once (CLI-INV-102): a waiting commit W folds under L when the compute's
// rules 1-2 hold, L is itself in this person's queue (rule 3), and this person may review L's whole
// change (rule 4, coverReviewerFor); otherwise W stays listed. It returns each folded W's L.
func (s *uiServer) foldQueue(ctx context.Context, v uiView, p *reviewPage) (map[string]string, error) {
	under := map[string]string{}
	at := map[string]int{}
	for i, it := range p.Queue {
		at[it.Commit.Commit] = i
	}
	for l, f := range v.folds {
		li, listed := at[l]
		if !listed {
			continue
		}
		drafts, err := s.draftsOf(ctx, v, f.Covers)
		if err != nil {
			return nil, err
		}
		if v.Actor.Name != "" && coverReviewerFor(v, reviewUnit{Commit: l, Covers: f.Covers}, drafts) != nil {
			continue
		}
		for _, w := range f.Folded {
			if wi, ok := at[w]; ok {
				under[w] = l
				p.Queue[li].AlsoCovers = append(p.Queue[li].AlsoCovers, p.Queue[wi].Commit)
			}
		}
	}
	if len(under) == 0 {
		return under, nil
	}
	queue := p.Queue[:0]
	for _, it := range p.Queue {
		if _, folded := under[it.Commit.Commit]; !folded {
			queue = append(queue, it)
		}
	}
	p.Queue = queue
	return under, nil
}

// waitingCommits are the commits the period's readiness gate reads NO REVIEW for.
func waitingCommits(rep auditReport) map[string]bool {
	waiting := map[string]bool{}
	for _, c := range rep.Controls {
		if c.ID == "C1" {
			for _, e := range c.Evidence {
				if strings.HasPrefix(e.Text, checkNoReview+":") {
					waiting[e.Commit] = true
				}
			}
		}
	}
	return waiting
}

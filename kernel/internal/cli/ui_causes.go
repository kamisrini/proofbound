package cli

import (
	"context"
	"regexp"
	"strings"
)

// Why a blocked change is blocked, in plain words (docs/plans/ui-functional-spec.md 1b and 1c,
// CLI-INV-87, CLI-INV-88). One function decides the causes from the inputs `check` and the audit already
// trust: the commit's C1 line state, the verdict status at HEAD, the change's promises, the AREA and
// TESTS records. The gate's own reason text is never read: only `check`'s CLI-INV-98 reasons (which
// replace a PASS) and the FIXFWD notes `check` appends to a line that did not pass.

// Cause kinds. A kind is what the page marks (data-cause) and what the C1 label follows.
const (
	causeNoReview     = "no-review"
	causeInconclusive = "inconclusive"
	// causeCoveredNeedsWork: a NO REVIEW commit a whole-change review covers that does not pass
	// (CLI-INV-139); it replaces causeNoReview.
	causeCoveredNeedsWork  = "covered-needs-work"
	causeCoveredNotPassing = "covered-not-passing"
	causeUnbound           = "unbound"
	causeUnseen            = "not-in-record"
	causeMalformed         = "malformed-claim"
	causeIncomplete        = "review-incomplete"
	causeNotKept           = "promise-not-kept"
	causeAreaRejected      = "area-rejected"
	causeTestsRejected     = "uncaught-rejected"
	causeTestsBaseline     = "tests-do-not-pass"
	causeTestsUnreliable   = "tests-unreliable"
	causeTestsWhole        = "whole-change-not-caught"
	causeUnreadable        = "status-unreadable"
	causeNeedsWork         = "needs-work-unmarked"
	// causeProduction: a live attribution broke the change in production (P11 §4.5, r2 M1).
	causeProduction = "not-kept-in-production"
	causeUnsigned          = "review-unsigned"
	causeBadSignature      = "review-bad-signature"
	causeKeyNotAtBase      = "key-not-at-base"
	causeKeyMissing        = "key-missing-at-head"
	causeKeyShared         = "key-shared"
	causeNotIndependent    = "review-not-independent"
	causeRecordNotAtHead   = "record-not-at-head"
	causeRecordDeleted     = "record-deleted"
	causeRecordRewritten   = "record-rewritten"
	causeRecordReverted    = "record-reverted"
	causeNoSignedReview    = "no-signed-review"
	causeFFIntervening     = "fixfwd-intervening"
	causeFFBase            = "fixfwd-base"
	causeFFSignature       = "fixfwd-signature"
	causeFFSigner          = "fixfwd-signer"
	causeFFRecords         = "fixfwd-records"
	causeFFCovers          = "fixfwd-covers"
	causeFFIndependence    = "fixfwd-not-independent"
	causeFFOther           = "fixfwd-refused"
	causeFFLeftOut         = "fixfwd-left-out"
	causeFixedForward      = "fixed-forward"
	// Business acceptance (CLI-INV-119): a required change's spec owner has not accepted it.
	causeAccWaiting  = "acceptance-waiting"
	causeAccNotMeant = "acceptance-not-what-i-meant"
	causeAccCantTell = "acceptance-cant-tell"
	causeAccProblem  = "acceptance-problem"
)

// acceptanceKinds are the acceptance causes (CLI-INV-87 amended), for nextStep's "Accept this".
var acceptanceKinds = map[string]bool{causeAccWaiting: true, causeAccNotMeant: true, causeAccCantTell: true, causeAccProblem: true}

// acceptanceCause is the plain words of a CLI-INV-118 reason, "" kind when reason is not one.
func acceptanceCause(reason string) blockCause {
	switch {
	case strings.HasPrefix(reason, "acceptance missing"):
		return blockCause{Kind: causeAccWaiting, Words: "Waiting for the spec owner's acceptance: an owner of the spec opens the Acceptance page and signs whether this is what they asked for."}
	case strings.HasPrefix(reason, "not accepted: ") && strings.Contains(reason, " Not what I meant: "):
		return blockCause{Kind: causeAccNotMeant, Words: "The spec owner says this is not what they meant (" + strings.TrimPrefix(reason, "not accepted: ") + "): fix it in a new commit claiming this spec, or reword the promise."}
	case strings.HasPrefix(reason, "not accepted: ") && strings.Contains(reason, " Can't tell: "):
		return blockCause{Kind: causeAccCantTell, Words: "The spec owner can't tell whether this is what they asked for (" + strings.TrimPrefix(reason, "not accepted: ") + "): give them what they need, then they sign again."}
	case strings.HasPrefix(reason, "acceptance "):
		return blockCause{Kind: causeAccProblem, Words: "The spec owner's acceptance does not count: " + reason + "."}
	}
	return blockCause{}
}

// blockCause is one line of "Why it's blocked".
type blockCause struct {
	Kind  string `json:"kind"`
	Words string `json:"words"`
	// Path and Lines place a line-level cause; Line is the first new line, for Show the line.
	Path    string `json:"path,omitempty"`
	Lines   string `json:"lines,omitempty"`
	Line    int    `json:"line,omitempty"`
	Command string `json:"command,omitempty"`
	// Excerpt is the code at a line-level cause, as the bench renders it (page only).
	Excerpt []diffLine `json:"-"`
}

// causeInput is what changeCauses reads for one claiming commit.
type causeInput struct {
	Commit string
	// State and Reason are the commit's C1 line, as `check` wrote it.
	State, Reason string
	// Status is reviewStatus at HEAD: ACCEPTABLE, NEEDS_WORK, "" when no verdict is readable.
	Status string
	// Promises are the change's, from computePromises.
	Promises []promiseView
	// Area and Tests are the commit's AREA and TESTS records at HEAD, when they verify.
	AreaBy  string
	Area    []areaDecision
	TestsBy string
	Tests   *testsResult
	// LinesNotRead: the AREA and TESTS records were not read (a past moment of the Audit room).
	LinesNotRead bool
	// CoverCommit and CoverStatus: for a NO REVIEW commit covered by a whole-change review that does
	// not pass, the newest covering commit's 12-character prefix and its review status at the head
	// (CLI-INV-139), filled by commitStates before changeCauses runs.
	CoverCommit, CoverStatus string
}

// signedReasons are `check`'s CLI-INV-98 reasons, by their fixed prefix (signed_reviews.go).
var signedReasons = []struct{ prefix, kind string }{
	{"review not signed: ", causeUnsigned},
	{"review signature does not verify: ", causeBadSignature},
	{"review key not declared at the base: ", causeKeyNotAtBase},
	{"review key missing at HEAD: ", causeKeyMissing},
	{"review key shared by two names: ", causeKeyShared},
	{"review not independent: ", causeNotIndependent},
	{"review record not at HEAD: ", causeRecordNotAtHead},
	{"review record deleted in this range: ", causeRecordDeleted},
	{"review record rewritten in this range: ", causeRecordRewritten},
	{"review record reverted in this range: ", causeRecordReverted},
	{"no signed review counts for ", causeNoSignedReview},
}

var fixfwdNoteRE = regexp.MustCompile(`^(FIXFWD-[0-9a-f]{12}\.json) (fixes nothing forward: |does not list it \(its base ([0-9a-f]{12}) is not before it\))`)

// splitFixfwdNotes separates the FIXFWD notes `check` appends ("; FIXFWD-…") from the reason before them.
func splitFixfwdNotes(reason string) (string, []string) {
	i := strings.Index(reason, "; FIXFWD-")
	if i < 0 {
		return reason, nil
	}
	var notes []string
	for _, n := range strings.Split(reason[i+2:], "; FIXFWD-") {
		if !strings.HasPrefix(n, "FIXFWD-") {
			n = "FIXFWD-" + n
		}
		notes = append(notes, n)
	}
	return reason[:i], notes
}

// upTo is s up to the first of the stops, trimmed.
func upTo(s string, stops ...string) string {
	for _, stop := range stops {
		if i := strings.Index(s, stop); i >= 0 {
			s = s[:i]
		}
	}
	return strings.TrimSpace(s)
}

// signedCause is the plain words of one CLI-INV-98 reason.
func signedCause(kind, rest string) blockCause {
	c := blockCause{Kind: kind}
	switch kind {
	case causeUnsigned:
		c.Words = "The review of this change isn't signed: " + upTo(rest, ";") + " has no signature. The reviewer seals it with their declared key."
	case causeBadSignature:
		c.Words = "The review's signature does not verify: " + upTo(rest, ";", " (") + ". The reviewer seals it again with their declared key."
	case causeKeyNotAtBase:
		c.Words = upTo(rest, " (") + "'s key was added or changed in this pull request, so their review doesn't count yet: merge the key first, then review again."
	case causeKeyMissing:
		c.Words = upTo(rest, " (") + "'s key is not declared at HEAD, so their review doesn't count: merge or rebase onto the base, then check again."
	case causeKeyShared:
		c.Words = "One key is declared under two names (" + upTo(rest, " (") + "), so the review doesn't count: give each reviewer their own key."
	case causeNotIndependent:
		c.Words = upTo(rest, ";") + ", so their review doesn't count: someone else reviews it."
	case causeRecordNotAtHead:
		c.Words = "The review record " + upTo(rest, ";") + " is not committed at HEAD as it was reviewed: commit the review records with the pull request."
	case causeRecordDeleted:
		c.Words = "A review of this change was deleted in this pull request: " + upTo(rest, ";") + ". Restore it, or review again."
	case causeRecordRewritten:
		c.Words = "A review of this change was rewritten in this pull request: " + upTo(rest, " is no longer", ";") + " is no longer a review of this commit. Restore it, or review again."
	case causeRecordReverted:
		c.Words = "A review of this change was reverted in this pull request: " + upTo(rest, ";") + ". Restore its latest revision, or review again."
	case causeNoSignedReview:
		c.Words = "No signed review counts for " + upTo(rest, ";") + ": review the commit again."
	}
	return c
}

// fixfwdCause is the plain words of one FIXFWD note.
func fixfwdCause(note string) blockCause {
	m := fixfwdNoteRE.FindStringSubmatch(note)
	if m == nil {
		return blockCause{Kind: causeFFOther, Words: "A review of the whole change was refused: " + note}
	}
	file := m[1]
	if m[3] != "" {
		return blockCause{Kind: causeFFLeftOut, Words: file + " fixes this change forward but does not cover this commit: its base " + m[3] + " is after it. Review the whole change again from an earlier base."}
	}
	why := strings.TrimPrefix(note, m[0])
	lead := "Not fixed forward: " + file + " was refused"
	switch {
	case strings.Contains(why, ", not a commit this review covers, changed "):
		return blockCause{Kind: causeFFIntervening, Words: lead + " because another commit changed the change's files in between: " + why + "."}
	case strings.HasPrefix(why, "its base "):
		return blockCause{Kind: causeFFBase, Words: lead + " because of its base: " + why + ". Review the whole change again from the pull request's base."}
	case strings.HasPrefix(why, "it does not verify"), strings.Contains(why, "is not the same at its base"):
		return blockCause{Kind: causeFFSignature, Words: lead + " because its signature does not hold: " + why + "."}
	case strings.HasPrefix(why, "it is signed by "):
		return blockCause{Kind: causeFFSigner, Words: lead + " because it is not signed by the reviewer of the fix: " + why + "."}
	case strings.HasPrefix(why, "its records ") || strings.HasPrefix(why, "its record digest"):
		return blockCause{Kind: causeFFRecords, Words: lead + " because its records differ from the review's: " + why + ". Seal the review again."}
	case strings.HasPrefix(why, "it covers ["):
		return blockCause{Kind: causeFFCovers, Words: lead + " because it lists the wrong commits: " + why + "."}
	case strings.HasPrefix(why, "the review is not independent"):
		return blockCause{Kind: causeFFIndependence, Words: lead + " because " + why + ": someone who wrote none of the change reviews it."}
	}
	return blockCause{Kind: causeFFOther, Words: lead + ": " + why + "."}
}

// changeCauses decides why one claiming commit is not passing, one cause per line, in a fixed order.
func changeCauses(in causeInput) []blockCause {
	reason, notes := splitFixfwdNotes(in.Reason)
	var out []blockCause
	switch in.State {
	case checkPass:
		return nil
	case checkFixedForward:
		by := upTo(strings.TrimPrefix(reason, "fixed forward by "), " (")
		return []blockCause{{Kind: causeFixedForward, Words: "Fixed forward: the review of the whole change in " + by + " passed and covers this commit."}}
	case checkNoReview:
		if in.CoverCommit != "" {
			// CLI-INV-139 (commitStates decides it with coveredCommits): in place of "Not reviewed
			// yet", and its covering notes dropped.
			_, notes = coveringNotes(notes)
			c := in.CoverCommit
			if in.CoverStatus == "NEEDS_WORK" {
				out = append(out, blockCause{Kind: causeCoveredNeedsWork, Words: "Covered by the review of the whole change at " + c + ", which needs work: a later review of the whole change that passes fixes this commit forward."})
			} else {
				out = append(out, blockCause{Kind: causeCoveredNotPassing, Words: "Covered by the review of the whole change at " + c + ", which does not pass yet: see " + c + "."})
			}
			break
		}
		out = append(out, blockCause{Kind: causeNoReview, Words: "Not reviewed yet: someone who didn't write it reviews it in the Review bench."})
	case checkUnbound:
		switch {
		case strings.HasPrefix(reason, "malformed claim "):
			out = append(out, blockCause{Kind: causeMalformed, Words: "The claim line is malformed: end the commit message with exactly `Intent: sdd:<name>`.", Command: "git commit --amend"})
		case strings.HasPrefix(reason, "commit not in the ledger"):
			out = append(out, blockCause{Kind: causeUnseen, Words: "Not in the record yet: it appears after the next sync (reload this page).", Command: "proofbound sync all"})
		default:
			out = append(out, blockCause{Kind: causeUnbound, Words: "The claim did not bind to a committed spec: check that the spec folder is committed and the claim is spelled right; `proofbound sync git` says why.", Command: "proofbound sync git"})
		}
	case checkBlocked:
		// P11 (r2 M1): its own cause, before acceptance, so no review status ever hides it.
		if rest, ok := strings.CutPrefix(reason, prodReasonPrefix); ok {
			out = append(out, blockCause{Kind: causeProduction, Words: "Not kept in production:" + rest + ". A person reviews a fix made after the failure; `proofbound report outcomes` shows the outcome.", Command: "proofbound report outcomes"})
			break
		}
		if c := acceptanceCause(reason); c.Kind != "" {
			out = append(out, c)
			break
		}
		for _, s := range signedReasons {
			if rest, ok := strings.CutPrefix(reason, s.prefix); ok {
				out = append(out, signedCause(s.kind, rest))
				break
			}
		}
		if len(out) > 0 {
			break
		}
		switch in.Status {
		case "NEEDS_WORK":
			out = append(out, needsWorkCauses(in)...)
			switch {
			case len(out) > 0:
			case in.LinesNotRead:
				out = append(out, blockCause{Kind: causeNeedsWork, Words: "The reviewer recorded NEEDS_WORK; at a past moment the line-level records are read only for now: open the review."})
			default:
				out = append(out, blockCause{Kind: causeNeedsWork, Words: "The reviewer recorded NEEDS_WORK without marking a promise or line: open the review."})
			}
		case "ACCEPTABLE":
			var short []string
			for _, p := range in.Promises {
				if p.State != promiseProven {
					short = append(short, p.ID+" "+strings.ToLower(p.State))
				}
			}
			words := "Not every promise is proven yet: open Details for what the readiness gate counted."
			if len(short) > 0 {
				words = "Not every promise is proven yet: " + strings.Join(short, ", ") + "."
			}
			out = append(out, blockCause{Kind: causeIncomplete, Words: words})
		default:
			out = append(out, blockCause{Kind: causeUnreadable, Words: "The review record's status can't be read: re-seal the review."})
		}
	default:
		out = append(out, blockCause{Kind: causeUnreadable, Words: "The check's state for this commit can't be read: re-run the check."})
	}
	for _, n := range notes {
		out = append(out, fixfwdCause(n))
	}
	return out
}

// needsWorkCauses are the promises and lines a NEEDS_WORK review marked.
func needsWorkCauses(in causeInput) []blockCause {
	var out []blockCause
	// Every promise the review left Not kept or Inconclusive, with the reviewer's reason (CLI-INV-137).
	for _, p := range in.Promises {
		var w, kind string
		switch p.State {
		case promiseNotKept:
			w, kind = "Promise "+p.ID+" not kept", causeNotKept
			if p.Why != "" {
				w += ": " + p.Why
			}
			if p.Finding != "" {
				w += " (unclear: " + p.Finding + ")"
			}
		case promiseUnsure:
			w, kind = "Promise "+p.ID+" inconclusive: the reviewer could not confirm it", causeInconclusive
			if p.Why != "" {
				w += ": " + p.Why
			}
		default:
			continue
		}
		if p.Reviewer != "" {
			w += " (reviewed by " + p.Reviewer + ")"
		}
		out = append(out, blockCause{Kind: kind, Words: w + "."})
	}
	by := func(name string) string {
		if name == "" {
			return "the reviewer"
		}
		return name
	}
	for _, d := range in.Area {
		if d.Decision != "reject" {
			continue
		}
		why := "no reason given"
		if strings.TrimSpace(d.Reason) != "" {
			why = d.Reason
		}
		out = append(out, blockCause{Kind: causeAreaRejected, Path: d.Path, Lines: d.Lines, Line: jumpLineOf(d.Lines),
			Words: "Changed outside its spec's area: `" + printableUnit(d.Path) + "` " + d.Lines + ", rejected by " + by(in.AreaBy) + " (" + printableUnit(why) + ")."})
	}
	if t := in.Tests; t != nil {
		run := "`" + printableUnit(t.Run) + "`"
		switch {
		case t.Baseline == testsUnreliable:
			out = append(out, blockCause{Kind: causeTestsUnreliable, Command: t.Run, Words: "The tests gave different results when run again on the same change, so none of their results count: " + run + "."})
		case t.Baseline != "" && t.Baseline != testsPass:
			out = append(out, blockCause{Kind: causeTestsBaseline, Command: t.Run, Words: "The tests do not pass at this commit (" + t.Baseline + "): " + run + "."})
		case len(t.Hunks) > 0 && t.Whole != testsCaught:
			out = append(out, blockCause{Kind: causeTestsWhole, Command: t.Run, Words: "The tests still pass with the whole change undone, so they do not test it: " + run + "."})
		}
		for _, h := range t.Hunks {
			if h.Result == testsCaught || h.Decision != "reject" {
				continue
			}
			out = append(out, blockCause{Kind: causeTestsRejected, Path: h.Path, Lines: h.Lines, Line: jumpLineOf(h.Lines),
				Words: "No test catches `" + printableUnit(h.Path) + "` " + h.Lines + ", rejected by " + by(in.TestsBy) + "."})
		}
	}
	return out
}

// c1Labels are the C1 exception titles by the first cause's kind (CLI-INV-88).
var c1Labels = map[string]string{
	causeNoReview:          "Not reviewed yet",
	causeCoveredNeedsWork:  "Covered by a review that needs work",
	causeCoveredNotPassing: "Covered by a review that does not pass yet",
	causeUnbound:           "Claim not bound to a committed spec",
	causeUnseen:            "Not in the record yet",
	causeMalformed:         "Claim line malformed",
	causeIncomplete:        "Review incomplete",
	causeNotKept:           "Review asked for changes",
	causeInconclusive:      "Review asked for changes",
	causeAreaRejected:      "Review asked for changes",
	causeTestsRejected:     "Review asked for changes",
	causeTestsBaseline:     "Review asked for changes",
	causeTestsUnreliable:   "Review asked for changes",
	causeTestsWhole:        "Review asked for changes",
	causeNeedsWork:         "Review asked for changes",
	causeProduction:        "Not kept in production",
	causeUnreadable:        "Review status unreadable",
	causeUnsigned:          "Review not signed",
	causeBadSignature:      "Review signature does not verify",
	causeKeyNotAtBase:      "Reviewer's key not declared before this change",
	causeKeyMissing:        "Reviewer's key not declared at HEAD",
	causeKeyShared:         "Reviewer's key shared by two names",
	causeNotIndependent:    "Review not independent",
	causeRecordNotAtHead:   "Review record not committed",
	causeRecordDeleted:     "Review record deleted",
	causeRecordRewritten:   "Review record rewritten",
	causeRecordReverted:    "Review record reverted",
	causeNoSignedReview:    "No signed review counts",
	causeFixedForward:      "Fixed forward",
	causeAccWaiting:        "Waiting for the spec owner's acceptance",
	causeAccNotMeant:       "Not what the owner meant",
	causeAccCantTell:       "The owner can't tell",
	causeAccProblem:        "Acceptance does not count",
}

// c1Label is the C1 exception's title: it follows the first cause ("Unreviewed change" is retired).
func c1Label(causes []blockCause) string {
	if len(causes) > 0 {
		if l, ok := c1Labels[causes[0].Kind]; ok {
			return l
		}
	}
	return "Review status unreadable"
}

// commitStateView is one claiming commit's C1 state with its causes and label (page only), its change,
// and the status of its verdicts at HEAD ("" when it has none, so it cannot be opened as reviewed).
type commitStateView struct {
	State  string       `json:"state"`
	Reason string       `json:"reason"`
	Causes []blockCause `json:"causes"`
	Label  string       `json:"label,omitempty"`
	Change string       `json:"change"`
	Status string       `json:"review_status,omitempty"`
}

// c1Lines are the C1 lines of the report by commit: state and reason.
func c1Lines(rep auditReport) map[string][2]string {
	out := map[string][2]string{}
	for _, c := range rep.Controls {
		if c.ID != "C1" {
			continue
		}
		for _, e := range c.Evidence {
			state, reason, _ := strings.Cut(e.Text, ": ")
			out[e.Commit] = [2]string{state, reason}
		}
	}
	return out
}

// promisesOf finds the change a commit claims among the promises (its first claim with promises).
func promisesOf(names []string, promises []promiseChange) (string, []promiseView) {
	for _, n := range names {
		n = strings.TrimPrefix(n, "sdd:")
		for _, pc := range promises {
			if pc.Change == n {
				return n, pc.Promises
			}
		}
	}
	if len(names) > 0 {
		return strings.TrimPrefix(names[0], "sdd:"), nil
	}
	return "", nil
}

// recordInputs reads a commit's verdict status, AREA and TESTS records at HEAD (only verified records).
func recordInputs(ctx context.Context, root, head, sha string, verdicts []string) causeInput {
	in := causeInput{Commit: sha}
	in.Status, _ = reviewStatus(ctx, root, head, sha, verdicts)
	if fields, decisions, err := readAreaRecordFields(ctx, root, sha); err == nil {
		in.AreaBy, in.Area = fields["by"], decisions
	}
	if fields, hunks, err := readTestsRecord(ctx, root, sha); err == nil {
		in.TestsBy = fields["by"]
		in.Tests = &testsResult{Declared: true, Run: fields["run"], Baseline: fields["baseline"], Whole: fields["whole"], Hunks: hunks}
	}
	return in
}

// commitStates computes the C1 state, causes and label of every claiming commit of the report.
func commitStates(ctx context.Context, root string, rep auditReport, promises []promiseChange, read func(ctx context.Context, sha string, verdicts []string) causeInput) map[string]commitStateView {
	out := map[string]commitStateView{}
	lines := c1Lines(rep)
	if len(lines) == 0 {
		return out
	}
	verdicts := strings.Split(strings.TrimSpace(gitOutput(ctx, root, "ls-tree", "-r", "--name-only", "HEAD", "--", verdictsDir)), "\n")
	// Read every commit's inputs first: a covered commit names its covering commit's status, and that
	// commit usually comes after it (CLI-INV-139).
	ins, byPrefix := map[string]causeInput{}, map[string]string{}
	for _, c := range rep.Commits {
		if _, ok := lines[c.Commit]; ok {
			ins[c.Commit] = read(ctx, c.Commit, verdicts)
		}
		byPrefix[short(c.Commit, 12)] = c.Commit
	}
	covered := coveredCommits(rep)
	for _, c := range rep.Commits {
		line, ok := lines[c.Commit]
		if !ok {
			continue
		}
		change, ps := promisesOf(commitClaims(ctx, root, c.Commit), promises)
		in := ins[c.Commit]
		in.Commit, in.State, in.Reason, in.Promises = c.Commit, line[0], line[1], ps
		if c12, ok := covered[c.Commit]; ok {
			in.CoverCommit = c12
			if full, ok := byPrefix[c12]; ok {
				in.CoverStatus = ins[full].Status
			}
		}
		causes := changeCauses(in)
		sv := commitStateView{State: line[0], Reason: line[1], Causes: causes, Change: change, Status: in.Status}
		if line[0] != checkPass {
			sv.Label = c1Label(causes)
		}
		out[c.Commit] = sv
	}
	return out
}

// withExcerpts gives each line-level cause its code, as the bench renders the change (page only).
func (s *uiServer) withExcerpts(ctx context.Context, v *uiView) {
	for sha, sv := range v.States {
		need := false
		for _, c := range sv.Causes {
			need = need || c.Path != ""
		}
		if !need {
			continue
		}
		lines, _ := benchDiffUnit(ctx, s.root, v.Report.unitFor(ctx, s.root, sha), lineFlags{})
		for i := range sv.Causes {
			c := &sv.Causes[i]
			if c.Path == "" {
				continue
			}
			lo, hi, whole, ok := lineSpan(c.Lines)
			for _, l := range lines {
				if l.Kind != "add" || l.Path != c.Path || !ok || (!whole && (l.Line < lo || l.Line > hi)) {
					continue
				}
				if len(c.Excerpt) < 8 {
					c.Excerpt = append(c.Excerpt, l)
				}
			}
		}
		v.States[sha] = sv
	}
}

// textSeg is a piece of plain words: Code when it was between backticks.
type textSeg struct {
	Text string
	Code bool
}

// codeSegs splits words on backtick pairs, so a page shows `x` as <code>x</code>; each piece stays
// text the template escapes (code review F2). An unpaired backtick stays as it is.
func codeSegs(s string) []textSeg {
	var out []textSeg
	for {
		i := strings.Index(s, "`")
		if i < 0 {
			break
		}
		j := strings.Index(s[i+1:], "`")
		if j < 0 {
			break
		}
		if i > 0 {
			out = append(out, textSeg{Text: s[:i]})
		}
		out = append(out, textSeg{Text: s[i+1 : i+1+j], Code: true})
		s = s[i+2+j:]
	}
	if s != "" {
		out = append(out, textSeg{Text: s})
	}
	return out
}

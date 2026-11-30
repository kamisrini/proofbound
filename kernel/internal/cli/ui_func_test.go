package cli

import (
	"context"
	"crypto/ed25519"
	"html"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	connectorintent "github.com/kamisrini/proofbound/kernel/internal/connector/intent"
	connectorreviews "github.com/kamisrini/proofbound/kernel/internal/connector/reviews"
	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
)

// Shared helpers of docs/plans/ui-functional-spec.md §4: the fixture with one change in each state,
// the crawler (1a) and the cause fixtures (1b).

// funcFixture is a repository whose period has one claiming commit in each `check` state, the review
// records of the reviewed ones committed, and a hand-built report of it (the ledger is not opened).
type funcFixture struct {
	root, first, base                string
	nr, nw, rec1, ps, rec2, e1, e2   string
	ub, uc, spec                     string
	key                              ed25519.PrivateKey
	rep                              auditReport
	promises                         []promiseChange
	s                                *uiServer
	host                             string
}

// fixtureRefs are the change intent and requirement a fixture verdict names.
func fixtureRefs(change string) (connectorintent.Reference, connectorintent.Reference) {
	digest := strings.Repeat("a", 64)
	return connectorintent.Reference{RecordKind: "change_intent", Source: "intent.sdd", RecordID: "CI-" + change + "-aaaaaa", ArtifactSHA256: digest, Relation: "evaluates"},
		connectorintent.Reference{RecordKind: "requirement", Source: "intent.sdd", RecordID: "REQ-" + change + "-aaaaaa", ArtifactSHA256: digest, Relation: "evaluates"}
}

// fixtureVerdict writes OV-<sha12>-1.md and its .sig as `review seal` would, signed with key.
func fixtureVerdict(t *testing.T, root, sha, change, status, reviewer string, key ed25519.PrivateKey, outcomes map[string]string) {
	t.Helper()
	ci, req := fixtureRefs(change)
	var obligations []connectorreviews.ObligationOutcome
	for _, id := range []string{"O-1", "O-2", "O-3"} {
		if o, ok := outcomes[id]; ok {
			obligations = append(obligations, connectorreviews.ObligationOutcome{Source: req.Source, RequirementID: req.RecordID, ArtifactSHA256: req.ArtifactSHA256, ObligationID: id, Outcome: o, EvidenceEventIDs: []string{}, EvidenceRefs: []string{connectorreviews.CommitEvidenceRef(sha)}})
		}
	}
	id := "OV-" + sha[:12] + "-1"
	path := verdictsDir + id + ".md"
	data, err := sealArtifact(path, func(digest string) any {
		return connectorreviews.ObligationVerdict{Schema: "proofbound.obligation-verdict.v2", VerdictID: id, Status: status, DeclaredReviewer: reviewer, ReviewedCommit: sha, ChangeIntent: ci, Requirements: []connectorintent.Reference{req}, Obligations: obligations, Findings: []connectorreviews.Finding{}, ArtifactPath: path, ArtifactSHA256: digest}
	}, func(data []byte) error { _, err := connectorreviews.ParseObligationVerdict(path, data); return err }, sha, reviewer)
	if err != nil {
		t.Fatal(err)
	}
	uiWrite(t, root, path, string(data))
	uiWrite(t, root, path+".sig", pbwarranty.SignArtifact(data, key))
}

func newFuncFixture(t *testing.T) *funcFixture {
	t.Helper()
	f := &funcFixture{key: uiKey(t), host: "127.0.0.1:4242"}
	root := taskRepo(t)
	f.root = root
	uiWrite(t, root, "README.md", "x\n")
	f.first = uiCommit(t, root, "owner", "start")
	uiWrite(t, root, ".proofbound/keys/demo-reviewer.pub", pbwarranty.PubLine(f.key.Public().(ed25519.PublicKey)))
	f.base = uiCommit(t, root, "owner", "declare the reviewer's key")
	for _, c := range []string{"001-a", "002-b", "003-c", "004-d", "005-e"} {
		uiWrite(t, root, "specs/"+c+"/spec.md", "# "+c+"\n")
	}
	f.spec = uiCommit(t, root, "owner", "specs")
	uiWrite(t, root, "src/a.sh", "a\n")
	f.nr = uiCommit(t, root, "Claude", "an agent change waiting\n\nIntent: sdd:001-a")
	uiWrite(t, root, "src/b.sh", "b\n")
	uiWrite(t, root, "src/pricing.sh", "price=1\nprice=2\n")
	f.nw = uiCommit(t, root, "Claude", "an agent change outside its area\n\nIntent: sdd:002-b")
	fixtureVerdict(t, root, f.nw, "002-b", "NEEDS_WORK", "demo-reviewer", f.key, map[string]string{"O-1": "SATISFIED"})
	area, err := areaRecordBytes(f.nw, "demo-reviewer", []areaDecision{{Path: "src/pricing.sh", Lines: "lines 1-2", Decision: "reject"}}, f.key, "2026-11-29T10:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	uiWrite(t, root, areaRecordPath(f.nw), string(area))
	f.rec1 = uiCommit(t, root, "demo-reviewer", "review "+f.nw[:12])
	uiWrite(t, root, "src/c.sh", "c\n")
	f.ps = uiCommit(t, root, "Claude", "an agent change that passes\n\nIntent: sdd:003-c")
	fixtureVerdict(t, root, f.ps, "003-c", "ACCEPTABLE", "demo-reviewer", f.key, map[string]string{"O-1": "SATISFIED"})
	f.rec2 = uiCommit(t, root, "demo-reviewer", "review "+f.ps[:12])
	uiWrite(t, root, "src/e.sh", "e1\n")
	f.e1 = uiCommit(t, root, "Claude", "first try\n\nIntent: sdd:005-e")
	uiWrite(t, root, "src/e.sh", "e2\n")
	f.e2 = uiCommit(t, root, "Claude", "the fix\n\nIntent: sdd:005-e")
	uiWrite(t, root, "src/d.sh", "d\n")
	f.ub = uiCommit(t, root, "Claude", "a claim that did not bind\n\nIntent: sdd:004-d")
	uiWrite(t, root, "src/x.sh", "x\n")
	f.uc = uiCommit(t, root, "person", "code with no spec")

	commit := func(sha, subject, class, author string, agents ...string) auditCommit {
		if agents == nil {
			agents = []string{}
		}
		return auditCommit{Commit: sha, Subject: subject, Class: class, Author: author, Date: "2026-11-29", Agents: agents, Signature: "unsigned"}
	}
	f.rep = auditReport{Schema: auditSchema, Base: f.base, Head: f.uc, Headline: "Proofbound: NOT WARRANTED",
		Commits: []auditCommit{
			commit(f.spec, "specs", classHousekeeping, "owner"),
			commit(f.nr, "an agent change waiting", classClaimed, "Claude", "Claude"),
			commit(f.nw, "an agent change outside its area", classClaimed, "Claude", "Claude"),
			commit(f.rec1, "review "+f.nw[:12], classHousekeeping, "demo-reviewer"),
			commit(f.ps, "an agent change that passes", classClaimed, "Claude", "Claude"),
			commit(f.rec2, "review "+f.ps[:12], classHousekeeping, "demo-reviewer"),
			commit(f.e1, "first try", classClaimed, "Claude", "Claude"),
			commit(f.e2, "the fix", classClaimed, "Claude", "Claude"),
			commit(f.ub, "a claim that did not bind", classClaimed, "Claude", "Claude"),
			commit(f.uc, "code with no spec", classUncovered, "person"),
		},
		Controls: []auditControl{
			{ID: "C1", Question: controlQuestions["C1"], State: auditExcepted, Count: "2 of 6 passed", Basis: "b", Command: "proofbound check " + f.base[:12], Evidence: []auditEvidence{
				{Commit: f.nr, Text: "NO REVIEW: no readiness gate gates/ready-" + f.nr[:12] + ".yaml; a reviewer runs `proofbound review draft " + f.nr[:12] + "`"},
				{Commit: f.nw, Text: "BLOCKED: the reviewer recorded NEEDS_WORK (OV-" + f.nw[:12] + "-1); 1 of 1 obligations verified SATISFIED"},
				{Commit: f.ps, Text: "PASS: sdd:003-c"},
				{Commit: f.e1, Text: "FIXED FORWARD: fixed forward by " + f.e2[:12] + " (review of the whole change)"},
				{Commit: f.e2, Text: "PASS: sdd:005-e"},
				{Commit: f.ub, Text: "UNBOUND: the claim did not bind to a committed spec (see `proofbound sync git` output)"},
			}},
			{ID: "C2", Question: controlQuestions["C2"], State: auditExcepted, Count: "1", Basis: "b", Command: "c", Evidence: []auditEvidence{{Commit: f.uc, Text: "claims no spec but changes src/x.sh"}}},
		},
		Exceptions: []auditException{
			{ID: "gate-" + f.nr[:12], Kind: "gate", Control: "C1", Commit: f.nr, Text: `"an agent change waiting" claims sdd:001-a but is NO REVIEW: no readiness gate`},
			{ID: "gate-" + f.nw[:12], Kind: "gate", Control: "C1", Commit: f.nw, Text: `"an agent change outside its area" claims sdd:002-b but is BLOCKED: the reviewer recorded NEEDS_WORK`},
			{ID: "gate-" + f.e1[:12], Kind: "gate", Control: "C1", Commit: f.e1, Text: `"first try" claims sdd:005-e but is FIXED FORWARD`, Outcome: &outcomeView{Outcome: outcomeFixedForward, FixedBy: f.e2, By: "demo-reviewer", Verified: true, Path: fixfwdRecordPath(f.e2)}},
			{ID: "gate-" + f.ub[:12], Kind: "gate", Control: "C1", Commit: f.ub, Text: `"a claim that did not bind" claims sdd:004-d but is UNBOUND`},
			{ID: "uncovered-" + f.uc[:12], Kind: "uncovered", Control: "C2", Commit: f.uc, Text: `"code with no spec" changed code with no spec claim: src/x.sh`},
			{ID: "area-" + f.nw[:12], Kind: "area", Control: "C10", Commit: f.nw, Text: `"an agent change outside its area": src/pricing.sh lines 1-2 rejected`},
		},
		Roles: []auditRole{{Commit: f.nw, Author: "Claude", Agents: []string{"Claude"}, Reviewers: []string{"demo-reviewer"}, Owners: []string{"spec-owner"}, Independent: true}},
	}
	promise := func(change, state string, commits ...string) promiseChange {
		return promiseChange{Change: change, IntentID: "CI-" + change + "-aaaaaa", Owners: []string{"spec-owner"}, Promises: []promiseView{{ID: "O-1", Statement: "the " + change + " promise", State: state, Commits: commits}}}
	}
	f.promises = []promiseChange{promise("001-a", promiseUnreviewed, f.nr), promise("002-b", promiseProven, f.nw), promise("003-c", promiseProven, f.ps), promise("004-d", promiseUnclaimed), promise("005-e", promiseProven, f.e1, f.e2)}
	f.s = newUIServer(root, "", f.first, 4242)
	f.s.compute = func(ctx context.Context, base string) (ledgerView, string, error) {
		return ledgerView{Report: f.rep, Promises: f.promises}, "", nil
	}
	f.s.asOf = func(ctx context.Context, base, at string) (ledgerView, string, error) {
		then := f.rep
		then.Head = at
		then.Commits = nil
		for _, c := range f.rep.Commits {
			then.Commits = append(then.Commits, c)
			if c.Commit == at {
				break
			}
		}
		return ledgerView{Report: then, Promises: f.promises}, "", nil
	}
	f.s.drafts = func(ctx context.Context, shas []string) (map[string]draftFile, error) {
		out := map[string]draftFile{}
		for _, sha := range shas {
			if sha == f.nr {
				ci, req := fixtureRefs("001-a")
				out[sha] = draftFile{Commit: sha, Verdicts: []draftVerdict{{ChangeIntent: ci, Requirements: []connectorintent.Reference{req}, Obligations: []draftVerdictObligation{{Source: req.Source, RequirementID: req.RecordID, ArtifactSHA256: req.ArtifactSHA256, ObligationID: "O-1", Statement: "the 001-a promise"}}}}}
			}
		}
		return out, nil
	}
	return f
}

func (f *funcFixture) get(t *testing.T, path string) (int, string) {
	t.Helper()
	w := uiRequest(f.s, "GET", path, f.host, "", f.s.token, "")
	return w.Code, w.Body.String()
}

var (
	tagRE  = regexp.MustCompile(`<(?:a|link)\b[^>]*>`)
	hrefRE = regexp.MustCompile(`\bhref="([^"]*)"`)
	idRE   = regexp.MustCompile(`\bid="([^"]*)"`)
)

// crawl follows every href from start and reports every broken rule of CLI-INV-86.
func (f *funcFixture) crawl(t *testing.T, start string) (pages int) {
	t.Helper()
	external := map[string]bool{frameworkDocURL: true}
	crawlable := map[string]bool{"/audit": true, "/now": true, "/change": true, "/review": true, "/promises": true, "/agent": true}
	bodies := map[string]string{}
	fetch := func(u string) (int, string) {
		if b, ok := bodies[u]; ok {
			return 200, b
		}
		code, body := f.get(t, u)
		if code == 200 {
			bodies[u] = body
		}
		return code, body
	}
	queue := []string{start}
	seen := map[string]bool{start: true}
	for len(queue) > 0 && pages < 300 {
		from := queue[0]
		queue = queue[1:]
		code, body := fetch(from)
		if code != 200 {
			t.Errorf("%s: %d", from, code)
			continue
		}
		pages++
		fromURL, _ := url.Parse(from)
		ids := map[string]bool{}
		for _, m := range idRE.FindAllStringSubmatch(body, -1) {
			ids[html.UnescapeString(m[1])] = true
		}
		for _, tag := range tagRE.FindAllString(body, -1) {
			m := hrefRE.FindStringSubmatch(tag)
			if m == nil {
				continue
			}
			href := html.UnescapeString(m[1])
			switch {
			case strings.HasPrefix(href, "#"):
				if !ids[href[1:]] {
					t.Errorf("%s: same-page fragment %s has no id", from, href)
				}
				continue
			case strings.HasPrefix(href, "http:") || strings.HasPrefix(href, "https:") || strings.HasPrefix(href, "//"):
				if !external[href] {
					t.Errorf("%s: external link not on the list: %s", from, href)
				}
				continue
			}
			if strings.Contains(href, "k=") {
				t.Errorf("%s: a link carries the token: %s", from, href)
			}
			u, err := url.Parse(href)
			if err != nil || !strings.HasPrefix(u.Path, "/") {
				t.Errorf("%s: not an internal path: %q", from, href)
				continue
			}
			if !strings.HasPrefix(u.Path, "/static/") && u.Query().Get("base") != f.base {
				t.Errorf("%s: link without the period's base: %s", from, href)
			}
			if fromURL.Path == "/audit" && fromURL.Query().Get("asof") != "" && u.Path == "/audit" && u.Query().Get("asof") == "" && !strings.Contains(tag, "to-now") {
				t.Errorf("%s: a link between audit views drops asof: %s", from, href)
			}
			target := u.Path
			if u.RawQuery != "" {
				target += "?" + u.RawQuery
			}
			tcode, tbody := fetch(target)
			if tcode != 200 {
				t.Errorf("%s: link %s answers %d", from, href, tcode)
				continue
			}
			if u.Fragment != "" && !strings.Contains(tbody, `id="`+u.Fragment+`"`) {
				t.Errorf("%s: link %s: no id %q on the target page", from, href, u.Fragment)
			}
			if crawlable[u.Path] && !seen[target] {
				seen[target] = true
				queue = append(queue, target)
			}
		}
	}
	return pages
}

// CLI-INV-86: every link of every page, from a non-default base and from a past moment.
func TestUILinksCrawl(t *testing.T) {
	f := newFuncFixture(t)
	if n := f.crawl(t, uiLink(f.base, "/audit")); n < 12 {
		t.Errorf("the crawl reached only %d pages", n)
	}
	if n := f.crawl(t, uiLink(f.base, "/audit", "asof", f.ps)); n < 2 {
		t.Errorf("the as-of crawl reached only %d pages", n)
	}
	// What the rules guard: the helper carries base and never the token, and the page says so.
	if got := uiLink("b", "/x", "k", "secret", "base", "other", "q", "a b", "#", "f"); got != "/x?base=b&q=a+b#f" {
		t.Errorf("uiLink = %s", got)
	}
	_, body := f.get(t, uiLink(f.base, "/audit", "asof", f.ps))
	if !strings.Contains(body, "(other pages are shown as of now)") {
		t.Error("an as-of audit does not say its links to other pages show now")
	}
}

// causeFixture is one cause of CLI-INV-87: the C1 line (the gate's own words kept apart, for the
// neutral control), the records, and the causes it must name.
type causeFixture struct {
	name, state, gate, rest string
	in                      causeInput
	want                    []string
}

func causeFixtures() []causeFixture {
	ps := func(states ...string) []promiseView {
		var out []promiseView
		for i, s := range states {
			out = append(out, promiseView{ID: "O-" + string(rune('1'+i)), State: s, Reviewer: "demo-reviewer"})
		}
		return out
	}
	nw := causeInput{Status: "NEEDS_WORK", Promises: ps(promiseProven)}
	gate := "the reviewer recorded NEEDS_WORK (OV-x-1); 1 of 1 obligations verified SATISFIED"
	with := func(in causeInput, edit func(*causeInput)) causeInput { edit(&in); return in }
	ff := func(why string) string { return "; FIXFWD-0123456789ab.json fixes nothing forward: " + why }
	return []causeFixture{
		{name: "no review", state: checkNoReview, rest: "no readiness gate gates/ready-x.yaml; a reviewer runs `proofbound review draft x`", want: []string{causeNoReview}},
		{name: "unbound, seen", state: checkUnbound, rest: "the claim did not bind to a committed spec (see `proofbound sync git` output)", want: []string{causeUnbound}},
		{name: "unbound, unseen", state: checkUnbound, rest: "commit not in the ledger; run `proofbound sync all`", want: []string{causeUnseen}},
		{name: "malformed claim", state: checkUnbound, rest: `malformed claim "intent: sdd:x"; write exactly ` + "`Intent: sdd:<name>`", want: []string{causeMalformed}},
		{name: "review incomplete", state: checkBlocked, gate: "0 of 1 obligations verified SATISFIED", in: causeInput{Status: "ACCEPTABLE", Promises: ps(promiseProven, promiseUnreviewed)}, want: []string{causeIncomplete}},
		{name: "promise not kept", state: checkBlocked, gate: gate, in: causeInput{Status: "NEEDS_WORK", Promises: ps(promiseNotKept)}, want: []string{causeNotKept}},
		{name: "out-of-area line rejected", state: checkBlocked, gate: gate, in: with(nw, func(c *causeInput) {
			c.AreaBy, c.Area = "demo-reviewer", []areaDecision{{Path: "src/pricing.sh", Lines: "line 3", Decision: "reject"}, {Path: "src/ok.sh", Lines: "line 1", Decision: "accept", Reason: "needed"}}
		}), want: []string{causeAreaRejected}},
		{name: "uncaught part rejected", state: checkBlocked, gate: gate, in: with(nw, func(c *causeInput) {
			c.TestsBy, c.Tests = "demo-reviewer", &testsResult{Run: "make test", Baseline: testsPass, Whole: testsCaught, Hunks: []testsHunk{{Path: "src/pricing.sh", Lines: "line 3", Result: testsNotCaught, Decision: "reject"}, {Path: "src/a.sh", Lines: "line 1", Result: testsCaught}}}
		}), want: []string{causeTestsRejected}},
		{name: "tests do not pass", state: checkBlocked, gate: gate, in: with(nw, func(c *causeInput) { c.Tests = &testsResult{Run: "make test", Baseline: testsFail} }), want: []string{causeTestsBaseline}},
		{name: "tests unreliable", state: checkBlocked, gate: gate, in: with(nw, func(c *causeInput) { c.Tests = &testsResult{Run: "make test", Baseline: testsUnreliable} }), want: []string{causeTestsUnreliable}},
		{name: "whole change not caught", state: checkBlocked, gate: gate, in: with(nw, func(c *causeInput) {
			c.Tests = &testsResult{Run: "make test", Baseline: testsPass, Whole: testsNotCaught, Hunks: []testsHunk{{Path: "a", Lines: "line 1", Result: testsCaught}}}
		}), want: []string{causeTestsWhole}},
		{name: "status unreadable", state: checkBlocked, gate: gate, in: causeInput{Status: "", Promises: ps(promiseProven)}, want: []string{causeUnreadable}},
		{name: "needs work, nothing marked", state: checkBlocked, gate: gate, in: nw, want: []string{causeNeedsWork}},
		{name: "review not signed", state: checkBlocked, rest: "review not signed: docs/verification/verdicts/OV-x-1.md; seal it with the reviewer's key, declared before this pull request", in: causeInput{Status: "ACCEPTABLE"}, want: []string{causeUnsigned}},
		{name: "signature does not verify", state: checkBlocked, rest: "review signature does not verify: docs/verification/verdicts/OV-x-1.md; seal the review again", in: causeInput{Status: "ACCEPTABLE"}, want: []string{causeBadSignature}},
		{name: "key not at base", state: checkBlocked, rest: "review key not declared at the base: demo-reviewer (added or changed in this range; declare it in an earlier pull request)", in: causeInput{Status: "ACCEPTABLE"}, want: []string{causeKeyNotAtBase}},
		{name: "key missing at HEAD", state: checkBlocked, rest: "review key missing at HEAD: demo-reviewer (merge or rebase onto the base)", in: causeInput{Status: "ACCEPTABLE"}, want: []string{causeKeyMissing}},
		{name: "key shared", state: checkBlocked, rest: "review key shared by two names: demo-reviewer and other (give each reviewer their own key)", in: causeInput{Status: "ACCEPTABLE"}, want: []string{causeKeyShared}},
		{name: "not independent", state: checkBlocked, rest: "review not independent: demo-reviewer is the author of this change; a different reviewer must review it", in: causeInput{Status: "ACCEPTABLE"}, want: []string{causeNotIndependent}},
		{name: "record not at HEAD", state: checkBlocked, rest: "review record not at HEAD: docs/verification/verdicts/OV-x-1.md; commit the review records with the pull request", in: causeInput{Status: "ACCEPTABLE"}, want: []string{causeRecordNotAtHead}},
		{name: "record deleted", state: checkBlocked, rest: "review record deleted in this range: docs/verification/verdicts/OV-x-1.md; restore it, or review the commit again", in: causeInput{Status: "ACCEPTABLE"}, want: []string{causeRecordDeleted}},
		{name: "record rewritten", state: checkBlocked, rest: "review record rewritten in this range: docs/verification/verdicts/OV-x-1.md is no longer a review of this commit; restore it, or review the commit again", in: causeInput{Status: "ACCEPTABLE"}, want: []string{causeRecordRewritten}},
		{name: "record reverted", state: checkBlocked, rest: "review record reverted in this range: docs/verification/verdicts/OV-x-1.md; restore its latest revision, or review the commit again", in: causeInput{Status: "ACCEPTABLE"}, want: []string{causeRecordReverted}},
		{name: "no signed review counts", state: checkBlocked, rest: "no signed review counts for REQ-x O-1; review the commit again", in: causeInput{Status: "ACCEPTABLE"}, want: []string{causeNoSignedReview}},
		{name: "fixfwd: intervening commit", state: checkBlocked, gate: gate, rest: ff("abcdef012345, not a commit this review covers, changed src/a.sh between the base 111111111111 and 222222222222; review each commit on its own, or base the review after that change"), in: nw, want: []string{causeNeedsWork, causeFFIntervening}},
		{name: "fixfwd: base", state: checkNoReview, rest: "no readiness gate" + ff("its base 111111111111 is not an ancestor of 222222222222"), want: []string{causeNoReview, causeFFBase}},
		{name: "fixfwd: signature", state: checkBlocked, gate: gate, rest: ff("it does not verify against the keys declared at its base 111111111111: bad signature"), in: nw, want: []string{causeNeedsWork, causeFFSignature}},
		{name: "fixfwd: signer", state: checkBlocked, gate: gate, rest: ff("it is signed by other, not by 222222222222's reviewer"), in: nw, want: []string{causeNeedsWork, causeFFSigner}},
		{name: "fixfwd: records", state: checkBlocked, gate: gate, rest: ff("its records do not cite docs/verification/verdicts/PROV-x.json"), in: nw, want: []string{causeNeedsWork, causeFFRecords}},
		{name: "fixfwd: covers", state: checkBlocked, gate: gate, rest: ff("it covers [a], but the commits of sdd:x in its range that did not pass are [a, b]"), in: nw, want: []string{causeNeedsWork, causeFFCovers}},
		{name: "fixfwd: not independent", state: checkBlocked, gate: gate, rest: ff("the review is not independent: you are its author"), in: nw, want: []string{causeNeedsWork, causeFFIndependence}},
		{name: "fixfwd: base after it", state: checkBlocked, gate: gate, rest: "; FIXFWD-0123456789ab.json does not list it (its base 333333333333 is not before it)", in: nw, want: []string{causeNeedsWork, causeFFLeftOut}},
		{name: "fixed forward", state: checkFixedForward, rest: "fixed forward by 0123456789ab (review of the whole change)", want: []string{causeFixedForward}},
	}
}

func causeKinds(cs []blockCause) []string {
	var out []string
	for _, c := range cs {
		out = append(out, c.Kind)
	}
	return out
}

var dataCauseRE = regexp.MustCompile(`data-cause="([^"]*)"`)

// CLI-INV-87: each cause, by itself, on the Changes page and the Audit room's C1 exception; changing
// the gate's reason text changes no cause.
func TestChangeCauses(t *testing.T) {
	root := taskRepo(t)
	base := uiCommit(t, root, "owner", "start")
	uiWrite(t, root, "src/pricing.sh", "a\nb\nc\n")
	sha := uiCommit(t, root, "Claude", "change\n\nIntent: sdd:001-x")
	for _, fx := range causeFixtures() {
		t.Run(fx.name, func(t *testing.T) {
			in := fx.in
			in.State, in.Reason = fx.state, fx.gate+fx.rest
			got := changeCauses(in)
			if strings.Join(causeKinds(got), ",") != strings.Join(fx.want, ",") {
				t.Fatalf("causes = %v, want %v", causeKinds(got), fx.want)
			}
			for _, c := range got {
				if c.Words == "" || strings.Contains(c.Words, fx.gate) && fx.gate != "" {
					t.Errorf("%s: words %q (empty, or the gate's text)", c.Kind, c.Words)
				}
			}
			// Neutral control: the gate's own words are never read.
			if fx.gate != "" {
				in.Reason = "some other gate words; with a semicolon" + fx.rest
				if again := changeCauses(in); strings.Join(causeKinds(again), ",") != strings.Join(fx.want, ",") || again[0].Words != got[0].Words {
					t.Errorf("rewording the gate's reason changed the causes: %v", causeKinds(again))
				}
			}
			// The pages: the Changes page and the Audit room each name exactly these causes.
			s := newUIServer(root, "", base, 4242)
			text := fx.state + ": " + fx.gate + fx.rest
			s.compute = func(ctx context.Context, b string) (ledgerView, string, error) {
				return ledgerView{Promises: []promiseChange{{Change: "001-x", Promises: fx.in.Promises}}, Report: auditReport{Schema: auditSchema, Base: base, Head: sha,
					Commits:    []auditCommit{{Commit: sha, Class: classClaimed, Author: "Claude", Agents: []string{}}},
					Controls:   []auditControl{{ID: "C1", Evidence: []auditEvidence{{Commit: sha, Text: text}}}},
					Exceptions: []auditException{{ID: "gate-" + sha[:12], Kind: "gate", Control: "C1", Commit: sha, Text: "x"}}}}, "", nil
			}
			s.records = func(ctx context.Context, c string, _ []string) causeInput { return fx.in }
			for _, page := range []string{"/change?claim=001-x", "/audit"} {
				w := uiRequest(s, "GET", page, "127.0.0.1:4242", "", s.token, "")
				if w.Code != 200 {
					t.Fatalf("%s: %d %s", page, w.Code, w.Body.String())
				}
				var kinds []string
				for _, m := range dataCauseRE.FindAllStringSubmatch(w.Body.String(), -1) {
					kinds = append(kinds, m[1])
				}
				if strings.Join(kinds, ",") != strings.Join(fx.want, ",") {
					t.Errorf("%s names %v, want %v", page, kinds, fx.want)
				}
			}
		})
	}
}

// CLI-INV-88: the C1 exception's title follows its cause, over every C1 state and reason; the Promise
// map says when a kept promise's change is blocked.
func TestC1Labels(t *testing.T) {
	want := map[string]string{
		"no review": "Not reviewed yet", "unbound, seen": "Claim not bound to a committed spec", "unbound, unseen": "Not in the record yet",
		"malformed claim": "Claim line malformed", "review incomplete": "Review incomplete", "promise not kept": "Review asked for changes",
		"out-of-area line rejected": "Review asked for changes", "uncaught part rejected": "Review asked for changes", "tests do not pass": "Review asked for changes",
		"tests unreliable": "Review asked for changes", "whole change not caught": "Review asked for changes", "status unreadable": "Review status unreadable",
		"needs work, nothing marked": "Review asked for changes", "review not signed": "Review not signed", "signature does not verify": "Review signature does not verify",
		"key not at base": "Reviewer's key not declared before this change", "key missing at HEAD": "Reviewer's key not declared at HEAD", "key shared": "Reviewer's key shared by two names",
		"not independent": "Review not independent", "record not at HEAD": "Review record not committed", "record deleted": "Review record deleted",
		"record rewritten": "Review record rewritten", "record reverted": "Review record reverted", "no signed review counts": "No signed review counts",
		"fixfwd: intervening commit": "Review asked for changes", "fixfwd: base": "Not reviewed yet", "fixfwd: signature": "Review asked for changes",
		"fixfwd: signer": "Review asked for changes", "fixfwd: records": "Review asked for changes", "fixfwd: covers": "Review asked for changes",
		"fixfwd: not independent": "Review asked for changes", "fixfwd: base after it": "Review asked for changes", "fixed forward": "Fixed forward",
	}
	for _, fx := range causeFixtures() {
		in := fx.in
		in.State, in.Reason = fx.state, fx.gate+fx.rest
		if got := c1Label(changeCauses(in)); got != want[fx.name] || got == "Unreviewed change" {
			t.Errorf("%s: label %q, want %q", fx.name, got, want[fx.name])
		}
	}
	f := newFuncFixture(t)
	_, body := f.get(t, uiLink(f.base, "/audit"))
	for _, l := range []string{"Not reviewed yet", "Review asked for changes", "Claim not bound to a committed spec"} {
		if !strings.Contains(body, l) {
			t.Errorf("the Audit room does not title a C1 exception %q", l)
		}
	}
	if strings.Contains(body, "Unreviewed change") {
		t.Error(`the retired "Unreviewed change" label is shown`)
	}
	_, body = f.get(t, uiLink(f.base, "/promises"))
	if !strings.Contains(body, "Kept, but the change is blocked: Changed outside its spec&#39;s area: <code>src/pricing.sh</code> lines 1-2") {
		t.Errorf("the Promise map does not note the kept promise of a blocked change:\n%s", body)
	}
	if strings.Count(body, "Kept, but the change is blocked") != 1 {
		t.Error("a kept promise of a passing or fixed-forward change is noted as blocked")
	}
}

// CLI-INV-89: one next step per change, by state and viewer.
func TestNextStep(t *testing.T) {
	author := auditCommit{Commit: strings.Repeat("a", 40), Author: "agent-a", Agents: []string{}}
	owners := []string{"spec-owner"}
	viewers := map[string]stepViewer{"reviewer": {Name: "demo-reviewer", Usable: true}, "author": {Name: "agent-a", Usable: true}, "owner": {Name: "spec-owner", Usable: true}}
	c := func(state string, kinds ...string) []stepCommit {
		var causes []blockCause
		for _, k := range kinds {
			causes = append(causes, blockCause{Kind: k, Words: "cause " + k + ".", Command: "cmd-" + k})
		}
		label := ""
		if len(kinds) > 0 {
			label = "label " + kinds[0]
		}
		return []stepCommit{{Commit: author, State: state, Causes: causes, Label: label}}
	}
	p := func(edit func(*promiseView)) []promiseView {
		pv := promiseView{ID: "O-1", State: promiseProven}
		edit(&pv)
		return []promiseView{pv}
	}
	none := func(*promiseView) {}
	rows := []struct {
		name     string
		commits  []stepCommit
		promises []promiseView
		period   stepPeriod
		mayIssue bool
		want     map[string]string // viewer -> words prefix; "*" for every viewer
		action   map[string]string
		command  string
	}{
		{"no commit", nil, p(none), stepPeriod{}, false, map[string]string{"*": "Start the task"}, nil, "proofbound task start x"},
		{"unbound", c(checkUnbound, causeUnbound), p(none), stepPeriod{}, false, map[string]string{"*": "cause unbound."}, nil, "proofbound sync git"},
		{"no review", c(checkNoReview, causeNoReview), p(none), stepPeriod{}, false, map[string]string{"reviewer": "Review it", "author": "Waiting for a reviewer", "owner": "Waiting for a reviewer"}, map[string]string{"reviewer": "Review this"}, ""},
		{"needs work", c(checkBlocked, causeAreaRejected), p(none), stepPeriod{}, false, map[string]string{"*": "Fix it in a new commit claiming this spec; its review of the whole change covers this one."}, nil, "proofbound task start x"},
		{"incomplete", c(checkBlocked, causeIncomplete), p(none), stepPeriod{}, false, map[string]string{"*": "label review-incomplete"}, nil, "cmd-review-incomplete"},
		{"unreadable", c(checkBlocked, causeUnreadable), p(none), stepPeriod{}, false, map[string]string{"*": "label status-unreadable"}, nil, "cmd-status-unreadable"},
		{"unsigned", c(checkBlocked, causeUnsigned), p(none), stepPeriod{}, false, map[string]string{"*": "label review-unsigned"}, nil, "cmd-review-unsigned"},
		{"not kept", c(checkPass), p(func(pv *promiseView) { pv.State = promiseNotKept }), stepPeriod{}, false, map[string]string{"*": "Author: fix the code so O-1 is kept"}, nil, "proofbound task start x"},
		{"unclear", c(checkPass), p(func(pv *promiseView) { pv.Unclear = "AMBIGUOUS" }), stepPeriod{}, false, map[string]string{"*": "Spec owner: reword O-1"}, nil, ""},
		{"changed after proof", c(checkPass), p(func(pv *promiseView) { pv.State = promiseStale }), stepPeriod{}, false, map[string]string{"*": "The words of O-1 changed after its review"}, nil, ""},
		{"passed, not warranted", c(checkPass), p(none), stepPeriod{Blockers: []string{"abc (Review asked for changes)", "def (code without a spec)"}}, true, map[string]string{"*": "Passed its check. The release waits on: abc (Review asked for changes); def (code without a spec)"}, nil, ""},
		{"warranted, may issue", c(checkFixedForward, causeFixedForward), p(none), stepPeriod{}, true, map[string]string{"*": "Issue the period's warranty"}, map[string]string{"*": "Issue the warranty"}, ""},
		{"warranted, may not issue", c(checkPass), p(none), stepPeriod{}, false, map[string]string{"*": "Warranted; a key that reviewed none"}, nil, ""},
		{"warranted and issued", c(checkPass), p(none), stepPeriod{Issued: "docs/warranties/abc"}, true, map[string]string{"*": "Warranted, and issued in docs/warranties/abc"}, nil, ""},
	}
	for _, row := range rows {
		for name, viewer := range viewers {
			viewer.MayIssue = row.mayIssue
			got := nextStep("x", row.commits, row.promises, owners, viewer, row.period)
			want, ok := row.want[name]
			if !ok {
				want = row.want["*"]
			}
			action, ok := row.action[name]
			if !ok {
				action = row.action["*"]
			}
			if !strings.HasPrefix(got.Words, want) || got.Action != action || got.Command != row.command {
				t.Errorf("%s, %s: %+v, want words %q, action %q, command %q", row.name, name, got, want, action, row.command)
			}
			if strings.Contains(got.Command, "proofbound check") || strings.Contains(got.Link, "k=") {
				t.Errorf("%s, %s: %+v", row.name, name, got)
			}
		}
	}
	// The Changes page offers a spec owner no review (it passes the owners; change.go once passed none).
	f := newFuncFixture(t)
	f.promises[0].Owners = []string{"demo-reviewer"}
	_, body := f.get(t, uiLink(f.base, "/change", "claim", "001-a"))
	if strings.Contains(body, ">Review this<") || !strings.Contains(body, "Waiting for a reviewer who didn&#39;t write it or own the spec") {
		t.Errorf("a spec owner was offered Review this")
	}
}

// CLI-INV-89 neutral control: /agent/next's output is byte-identical for every TestAgentNext fixture.
func TestAgentNextUnchanged(t *testing.T) {
	promises := computePromises(promiseFixture(t))
	claim := strings.Repeat("c", 40)
	rep := auditReport{Head: strings.Repeat("h", 40), Controls: []auditControl{{ID: "C1", Evidence: []auditEvidence{{Commit: claim, Text: "NO REVIEW: no readiness gate"}, {Commit: strings.Repeat("z", 40), Text: "PASS: other"}}}}}
	blockedRep := auditReport{Head: rep.Head, Controls: []auditControl{{ID: "C1", Evidence: []auditEvidence{{Commit: claim, Text: "BLOCKED: the reviewer recorded NEEDS_WORK (OV-c-1); 1 of 1 obligations verified SATISFIED"}}}}}
	want := map[string]string{"no review": agentNextGolden[0], "blocked": agentNextGolden[1], "no task": agentNextGolden[2], "unknown": agentNextGolden[3]}
	got := map[string]agentAnswer{"no review": agentNext(rep, promises, "sdd:001-x"), "blocked": agentNext(blockedRep, promises, "sdd:001-x"), "no task": agentNext(rep, promises, ""), "unknown": agentNext(rep, promises, "sdd:999-none")}
	for name, ans := range got {
		if h := goldenHash(t, ans); h != want[name] {
			t.Errorf("%s: /agent/next changed: %s", name, h)
		}
	}
}

// CLI-INV-91: a reviewed commit opens read-only from HEAD's records, never a local draft.
func TestReviewedView(t *testing.T) {
	f := newFuncFixture(t)
	// A local draft with other decisions is ignored.
	uiWrite(t, f.root, ".proofbound/drafts/"+f.nw+"/draft.json", `{"commit":"`+f.nw+`","declared_reviewer":"x","reviews":[],"verdicts":[],"out_of_area":[{"path":"src/pricing.sh","lines":"lines 1-2","decision":"accept","reason":"draft says fine"}]}`)
	code, body := f.get(t, uiLink(f.base, "/review", "commit", f.nw))
	if code != 200 {
		t.Fatalf("the reviewed commit: %d %s", code, body)
	}
	for _, want := range []string{"Reviewed <code>" + f.nw[:12], "Needs work", "OV-" + f.nw[:12] + "-1.md", "sealed by <strong>demo-reviewer</strong>", "Signature verifies", "SATISFIED", "the 002-b promise", "reject", "outside the area: rejected", `id="` + lineID("src/pricing.sh", 1) + `"`} {
		if !strings.Contains(body, want) {
			t.Errorf("the view lacks %q", want)
		}
	}
	for _, no := range []string{"draft says fine", "data-act=", "bench-form"} {
		if strings.Contains(body, no) {
			t.Errorf("the view shows %q (a draft or an action)", no)
		}
	}
	// The POST endpoints still refuse it.
	for _, act := range []string{"draft", "preview", "tests", "seal", "agent"} {
		w := uiRequest(f.s, "POST", "/act/review-"+act, f.host, "http://"+f.host, f.s.token, `{"base":"`+f.base+`","commit":"`+f.nw+`","decisions":[]}`)
		if w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), "not waiting for review") {
			t.Errorf("%s on a reviewed commit: %d %s", act, w.Code, w.Body.String())
		}
	}
	// A passed review is listed, and a commit with no review still answers 404.
	_, queue := f.get(t, uiLink(f.base, "/review"))
	if !strings.Contains(queue, "<h2>Reviewed</h2>") || !strings.Contains(queue, uiLinkHTML(f.base, "/review", "commit", f.ps)) || !strings.Contains(queue, "passed review") {
		t.Error("the passed review is not in the Reviewed list")
	}
	if code, _ := f.get(t, uiLink(f.base, "/review", "commit", f.e1)); code != http.StatusNotFound {
		t.Errorf("a commit with no review opened: %d", code)
	}
}

func uiLinkHTML(base, path string, pairs ...string) string {
	return strings.ReplaceAll(uiLink(base, path, pairs...), "&", "&amp;")
}

// CLI-INV-93: wide tables scroll inside their card, and each time-rail point says what happened.
func TestUILayout(t *testing.T) {
	f := newFuncFixture(t)
	tableRE := regexp.MustCompile(`(?s)<table\b[^>]*>.*?</table>`)
	thRE := regexp.MustCompile(`<th[\s>]`)
	for _, page := range []string{"/audit", "/now", "/change", "/promises", "/agent", "/review"} {
		_, body := f.get(t, uiLink(f.base, page))
		for _, loc := range tableRE.FindAllStringIndex(body, -1) {
			table := body[loc[0]:loc[1]]
			head := table
			if i := strings.Index(table, "</thead>"); i >= 0 {
				head = table[:i]
			}
			cols := len(thRE.FindAllString(head, -1))
			if cols <= 5 {
				continue
			}
			before := strings.TrimRight(body[:loc[0]], " \n\t")
			if !strings.HasSuffix(before, `<div class="tablewrap">`) {
				t.Errorf("%s: a %d-column table is not in the scroll container: …%s", page, cols, before[max(0, len(before)-80):])
			}
		}
	}
	_, body := f.get(t, uiLink(f.base, "/audit"))
	words := map[string]string{f.spec: "spec written", f.nr: "agent change", f.rec1: "review signed: needs work", f.rec2: "review signed: passed", f.uc: "change without a spec"}
	pointRE := regexp.MustCompile(`asof=([0-9a-f]{40})"[^>]*>.*?<span class="rail-words">([^<]*)</span>`)
	points := 0
	for _, m := range pointRE.FindAllStringSubmatch(body, -1) {
		points++
		if strings.TrimSpace(m[2]) == "" {
			t.Errorf("rail point %s has no words", m[1][:12])
		}
		if w, ok := words[m[1]]; ok && !strings.Contains(m[2], w) {
			t.Errorf("rail point %s says %q, want %q", m[1][:12], m[2], w)
		}
	}
	if points != len(f.rep.Commits) {
		t.Errorf("%d rail points with words, want %d", points, len(f.rep.Commits))
	}
}

// CLI-INV-94: /state moves with a commit, not with the worktree; it is guarded like every GET, never
// takes the request lock, and does not exist in bundle mode.
func TestUIState(t *testing.T) {
	f := newFuncFixture(t)
	read := func() string {
		w := uiRequest(f.s, "GET", "/state", f.host, "", f.s.token, "")
		if w.Code != 200 {
			t.Fatalf("/state: %d", w.Code)
		}
		return w.Body.String()
	}
	before := read()
	uiWrite(t, f.root, "docs/verification/verdicts/OV-"+f.nr[:12]+"-1.md", "worktree only\n")
	if read() != before {
		t.Error("/state moved for a worktree file")
	}
	uiCommit(t, f.root, "demo-reviewer", "a record lands")
	if read() == before {
		t.Error("/state did not move after a commit")
	}
	for name, w := range map[string]int{
		"no cookie":    uiRequest(f.s, "GET", "/state", f.host, "", "", "").Code,
		"wrong token":  uiRequest(f.s, "GET", "/state", f.host, "", "00", "").Code,
		"wrong bearer": uiRequestWith(f.s, "GET", "/state", "Bearer 00").Code,
		"foreign host": uiRequest(f.s, "GET", "/state", "evil.test:4242", "", f.s.token, "").Code,
	} {
		if w == 200 {
			t.Errorf("/state answered with %s", name)
		}
	}
	if w := uiRequestWith(f.s, "GET", "/state", "Bearer "+f.s.agentToken); w.Code != 200 {
		t.Errorf("the agent's bearer: %d", w.Code)
	}
	// It never takes the request lock: a holder does not block it.
	f.s.gate <- struct{}{}
	f.s.wait = 0
	if w := uiRequest(f.s, "GET", "/state", f.host, "", f.s.token, ""); w.Code != 200 {
		t.Errorf("/state waited for the lock: %d", w.Code)
	}
	f.s.release()
	f.s.wait = time.Minute
	// Bundle mode serves no /state and no page polls it.
	b := newUIServer(f.root, "", "", 4242)
	b.bundle = &bundleView{}
	if w := uiRequest(b, "GET", "/state", f.host, "", b.token, ""); w.Code != http.StatusNotFound {
		t.Errorf("bundle mode served /state: %d", w.Code)
	}
	_, page := f.get(t, uiLink(f.base, "/now"))
	_, bench := f.get(t, uiLink(f.base, "/review"))
	if !strings.Contains(page, "data-poll=") || strings.Contains(bench, "data-poll=") {
		t.Error("Now does not poll, or the Review bench does")
	}
	bundlePage, _ := os.ReadFile(filepath.Join("uikit", "bundle.html"))
	if strings.Contains(string(bundlePage), "data-poll") {
		t.Error("the bundle page polls")
	}
}

// Code review F1, F2, F5, F7: the Changes page names blockers by label, never pastes the C1 text;
// backticked words render as code; the step does not link back to its own page; a past moment says
// its line-level records are not read.
func TestUIWords(t *testing.T) {
	f := newFuncFixture(t)
	_, list := f.get(t, uiLink(f.base, "/change"))
	for _, raw := range []string{"NEEDS_WORK (", "NO REVIEW:"} {
		if strings.Contains(list, raw) {
			t.Errorf("/change pastes the raw C1 text %q", raw)
		}
	}
	if want := "Passed its check. The release waits on: " + f.nr[:12] + " (Not reviewed yet); " + f.nw[:12] + " (Review asked for changes)"; !strings.Contains(list, want) {
		t.Errorf("/change does not name the blockers by label: want %q", want)
	}
	_, one := f.get(t, uiLink(f.base, "/change", "claim", "002-b"))
	causes := one[strings.Index(one, `<ul class="causes">`):]
	causes = causes[:strings.Index(causes, "</ul>")]
	if !strings.Contains(causes, "<code>src/pricing.sh</code>") || strings.Contains(causes, "`") {
		t.Errorf("backticked words are not code: %s", causes)
	}
	next := one[strings.Index(one, `<p class="next">`):]
	next = next[:strings.Index(next, "</p>")]
	if strings.Contains(next, ">Open<") || !strings.Contains(next, "Fix it in a new commit") {
		t.Errorf("the step links back to its own page, or repeats the cause: %s", next)
	}
	in := causeInput{State: checkBlocked, Reason: "x", Status: "NEEDS_WORK", LinesNotRead: true}
	if got := changeCauses(in); len(got) != 1 || !strings.Contains(got[0].Words, "line-level records are read only for now") {
		t.Errorf("a past moment's NEEDS_WORK: %+v", got)
	}
}

// Code review F6: each export route answers with its file, named after the range or the moment.
func TestUIExportRoutes(t *testing.T) {
	f := newFuncFixture(t)
	for _, c := range []struct{ path, name string }{
		{uiLink(f.base, "/export/controls.csv"), "proofbound-controls-" + f.base[:12] + "-" + f.uc[:12] + ".csv"},
		{uiLink(f.base, "/export/exceptions.csv"), "proofbound-exceptions-" + f.base[:12] + "-" + f.uc[:12] + ".csv"},
		{uiLink(f.base, "/export/evidence.zip"), "proofbound-evidence-" + f.base[:12] + "-" + f.uc[:12] + ".zip"},
		{uiLink(f.base, "/export/evidence.zip", "asof", f.ps), "proofbound-evidence-" + f.base[:12] + "-" + f.ps[:12] + ".zip"},
	} {
		w := uiRequest(f.s, "GET", c.path, f.host, "", f.s.token, "")
		if w.Code != 200 || w.Header().Get("Content-Disposition") != `attachment; filename="`+c.name+`"` {
			t.Errorf("%s: %d %q", c.path, w.Code, w.Header().Get("Content-Disposition"))
		}
	}
	if w := uiRequest(f.s, "GET", uiLink(f.base, "/export/controls.csv", "asof", strings.Repeat("0", 40)), f.host, "", f.s.token, ""); w.Code != http.StatusBadRequest {
		t.Errorf("a bad asof: %d", w.Code)
	}
}

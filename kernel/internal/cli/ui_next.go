package cli

import (
	"crypto/sha256"
	"encoding/hex"
	pbwarranty "github.com/kamisrini/proofbound/kernel/internal/warranty"
	"net/url"
	"strconv"
	"strings"
)

// Links (docs/plans/ui-functional-spec.md 1a, CLI-INV-86) and one next step per change (1d,
// CLI-INV-89).

// uiLink builds every internal link: a path on this server with the period's base, then the given
// query pairs in order, and a "#fragment" when a key is "#". It never carries the token (k).
func uiLink(base, path string, pairs ...string) string {
	q := []string{}
	if base != "" {
		q = append(q, "base="+url.QueryEscape(base))
	}
	frag := ""
	for i := 0; i+1 < len(pairs); i += 2 {
		switch pairs[i] {
		case "#":
			frag = "#" + pairs[i+1]
		case "k", "base":
			// never the token; the base is the period's, set above
		default:
			q = append(q, url.QueryEscape(pairs[i])+"="+url.QueryEscape(pairs[i+1]))
		}
	}
	out := path
	if len(q) > 0 {
		out += "?" + strings.Join(q, "&")
	}
	return out + frag
}

// lineID is the anchor of a line of the change on the bench and the reviewed-commit view: the
// path's hash (paths may hold any character) and the new line number (0: the file's header).
func lineID(path string, line int) string {
	sum := sha256.Sum256([]byte(path))
	return "L" + hex.EncodeToString(sum[:6]) + "-" + strconv.Itoa(line)
}

// commitAnchor is the id of a commit's row on Now and its step on the Change page.
func commitAnchor(sha string) string { return "c-" + sha }

// personStep is a person's one next step for a change (CLI-INV-89): the words, the exact command
// when there is one, and where it is done. Action is the button: "Review this" or "Issue the
// warranty" (BR-audit-room-ui O-7), else empty.
type personStep struct {
	Words   string `json:"words"`
	Action  string `json:"action,omitempty"`
	Link    string `json:"link,omitempty"`
	Command string `json:"command,omitempty"`
}

// stepCommit is one claiming commit of the change with its `check` state and 1b's causes.
type stepCommit struct {
	Commit auditCommit
	State  string
	Causes []blockCause
	// Label is the commit's CLI-INV-88 title.
	Label string
}

// stepViewer is who looks at the page: the local key's name when it is usable.
type stepViewer struct {
	Name   string
	Usable bool
	// MayIssue: a usable key that reviewed none of the period's changes, and a WARRANTED period.
	MayIssue bool
}

// stepPeriod is what the warranty rows need: the base for links, why the period is not WARRANTED,
// and the issued folder of the change's last commit, if any.
type stepPeriod struct {
	Base     string
	Blockers []string
	Issued   string
}

// needsWorkKinds are the causes of a NEEDS_WORK review.
var needsWorkKinds = map[string]bool{causeNotKept: true, causeInconclusive: true, causeAreaRejected: true, causeTestsRejected: true, causeTestsBaseline: true, causeTestsUnreliable: true, causeTestsWhole: true, causeNeedsWork: true}

// nextStep is the person's next step for change (rows in the spec's order; the first that applies).
// owners are the change's spec owners (the requirement owners a ledger draft names).
func nextStep(change string, commits []stepCommit, promises []promiseView, owners []string, viewer stepViewer, period stepPeriod) personStep {
	link := func(path string, pairs ...string) string { return uiLink(period.Base, path, pairs...) }
	changeLink := link("/change", "claim", change)
	if len(commits) == 0 {
		return personStep{Words: "Start the task", Command: "proofbound task start " + change}
	}
	first := func(c stepCommit) blockCause {
		if len(c.Causes) > 0 {
			return c.Causes[0]
		}
		return blockCause{Words: c.State}
	}
	for _, c := range commits {
		if c.State == checkUnbound {
			cause := first(c)
			cmd := "proofbound sync git"
			if cause.Kind == causeMalformed {
				cmd = cause.Command
			}
			return personStep{Words: cause.Words, Command: cmd, Link: changeLink + "#" + commitAnchor(c.Commit.Commit)}
		}
	}
	for _, c := range commits {
		// A commit covered by a whole-change review that does not pass is not offered for review
		// (CLI-INV-139): the change's step comes from the covering commit.
		if k := first(c).Kind; c.State != checkNoReview || k == causeCoveredNeedsWork || k == causeCoveredNotPassing {
			continue
		}
		if ok, _ := eligible(viewer.Name, c.Commit, owners); viewer.Usable && ok {
			return personStep{Words: "Review it in the Review bench", Action: "Review this", Link: link("/review", "commit", c.Commit.Commit)}
		}
		return personStep{Words: "Waiting for a reviewer who didn't write it or own the spec", Link: link("/review")}
	}
	for _, c := range commits {
		if c.State != checkBlocked {
			continue
		}
		cause := first(c)
		// Business acceptance (CLI-INV-89 amended): a spec owner is offered the Acceptance page.
		if acceptanceKinds[cause.Kind] {
			if cause.Kind != causeAccProblem && viewer.Usable && containsString(keyNames(owners), viewer.Name) {
				return personStep{Words: "Accept this: say whether it is what you asked for", Action: "Accept this", Link: link("/accept", "change", change)}
			}
			return personStep{Words: c.Label, Link: link("/accept", "change", change)}
		}
		// P11 (CLI-INV-173, r2 M1): its own row, before NEEDS_WORK's; an earlier review never covers it.
		if cause.Kind == causeProduction {
			return personStep{Words: "Fix it in a new commit claiming this spec; a person reviews the fix after the failure.",
				Command: "proofbound task start " + change, Link: changeLink + "#" + commitAnchor(c.Commit.Commit)}
		}
		// The cause is shown beside the step; the step is only the action (code review F3).
		if needsWorkKinds[cause.Kind] {
			return personStep{Words: "Fix it in a new commit claiming this spec; its review of the whole change covers this one.",
				Command: "proofbound task start " + change, Link: changeLink + "#" + commitAnchor(c.Commit.Commit)}
		}
		words := c.Label
		if words == "" {
			words = cause.Words
		}
		return personStep{Words: words, Command: cause.Command, Link: changeLink + "#" + commitAnchor(c.Commit.Commit)}
	}
	for _, p := range promises {
		if p.State == promiseNotKept {
			return personStep{Words: "Author: fix the code so " + p.ID + " is kept", Command: "proofbound task start " + change, Link: link("/promises", "#", "p-"+change+"-"+p.ID)}
		}
	}
	for _, p := range promises {
		if p.Unclear != "" {
			return personStep{Words: "Spec owner: reword " + p.ID + ", then ask for a re-review", Link: link("/promises", "#", "p-"+change+"-"+p.ID)}
		}
	}
	for _, p := range promises {
		if p.State == promiseStale {
			return personStep{Words: "The words of " + p.ID + " changed after its review: a reviewer reviews it again", Link: link("/review")}
		}
	}
	for _, p := range promises {
		if codeChanged(p) {
			// P8 (CLI-INV-144): the same re-check step as the agent's.
			return personStep{Words: "The code " + p.ID + " was proven on changed after its review: re-check the tests, then ask a reviewer to review it again", Command: recheckCommand(change), Link: link("/promises", "#", "p-"+change+"-"+p.ID)}
		}
	}
	if len(period.Blockers) > 0 {
		return personStep{Words: "Passed its check. The release waits on: " + strings.Join(period.Blockers, "; "), Link: link("/audit", "#", "exc")}
	}
	if period.Issued == "" && viewer.MayIssue {
		return personStep{Words: "Issue the period's warranty", Action: "Issue the warranty", Link: link("/audit", "#", "issue")}
	}
	if period.Issued != "" {
		return personStep{Words: "Warranted, and issued in " + period.Issued}
	}
	return personStep{Words: "Warranted; a key that reviewed none of the period's changes issues the warranty"}
}

// uncoveredStep is the next step for code without a spec in the period.
func uncoveredStep(base string) personStep {
	return personStep{Words: "Claim a spec or record a waiver", Command: "proofbound task start <change>   # or: proofbound waiver sign <id> --path <pattern> --reason <text> --expires <YYYY-MM-DD>", Link: uiLink(base, "/audit", "#", "exc")}
}

// keyNames are the key names of owners (pbwarranty.KeyName).
func keyNames(owners []string) []string {
	out := make([]string, 0, len(owners))
	for _, o := range owners {
		out = append(out, pbwarranty.KeyName(o))
	}
	return out
}

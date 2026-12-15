package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/kamisrini/proofbound/kernel/internal/store"
)

// Visibility of the fast lane (P9 §6, CLI-INV-155): the Review bench's "Fast lane" section and its
// override, the spot checks on Now, the Audit room's control row and `report agents`' lanes. Nothing
// here decides what counts: that is check's (fastlane_check.go); this only shows it.

// fastLaneControlID is the Audit room's fast-lane row. It is shown only where a fast-lane policy or
// record exists, so the twelve controls of a repository without the fast lane are unchanged.
const fastLaneControlID = "C13"

const fastLaneQuestion = "Reviews are counted by kind (a person's, the fast lane's, overridden, spot-checked), and every agent key's lane is listed."

// fastLaneInUse reports whether rev holds a fast-lane policy file or an FL record.
func fastLaneInUse(ctx context.Context, root, rev string) bool {
	if headBlob(ctx, root, rev, fastLanePath) != nil {
		return true
	}
	for _, p := range strings.Split(gitOutput(ctx, root, "ls-tree", "--name-only", rev, "--", verdictsDir), "\n") {
		if strings.HasPrefix(strings.TrimSpace(p), fastLaneRecordPrefix) {
			return true
		}
	}
	return false
}

// benchFastLane is one fast-lane commit on the Review bench.
type benchFastLane struct {
	Seal    laneSeal    `json:"seal"`
	Subject string      `json:"subject"`
	Facts   []string    `json:"facts"`
	Answers []agentItem `json:"answers"`
	Summary string      `json:"summary,omitempty"`
	// Flag is "sealed by a lane since closed" (§5), with the closing event's words.
	Flag string `json:"flag,omitempty"`
	// Person is "overridden" (a person's verdict disagreed), "agreed" (a person's verdict agreed: a
	// spot check) or "" (no person has reviewed it).
	Person string `json:"person,omitempty"`
	// Override opens the commit on the bench to review it yourself; set while no person has.
	Override string `json:"override,omitempty"`
	// Models are the unit's agent commits' declared models and the verifier's state (P12 §5).
	Models   []string `json:"models,omitempty"`
	Verifier string   `json:"verifier_state,omitempty"`
}

// laneSeals are every seal in rep once (a unit with two agents is in both lanes), newest first.
func laneSeals(rep *laneReport) []laneSeal {
	if rep == nil {
		return nil
	}
	seen := map[string]int{}
	var out []laneSeal
	for _, l := range rep.Lanes {
		for _, s := range l.Seals {
			if i, ok := seen[s.Commit]; ok {
				out[i].Flagged = out[i].Flagged || s.Flagged
				continue
			}
			seen[s.Commit] = len(out)
			out = append(out, s)
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].order.after(out[b].order) })
	return out
}

// fastLaneBench is the bench's section: every fast-lane commit at the report's point, newest first.
func fastLaneBench(ctx context.Context, root string, rep *laneReport, link func(string, ...string) string) []benchFastLane {
	var out []benchFastLane
	for _, s := range laneSeals(rep) {
		b := benchFastLane{Seal: s, Subject: printableUnit(firstLine(gitOutput(ctx, root, "log", "-1", "--format=%s", "--end-of-options", s.Commit)))}
		b.Models, b.Verifier = benchModels(rep, s)
		_ = json.Unmarshal([]byte(s.fields["facts"]), &b.Facts)
		var reply agentReply
		if json.Unmarshal([]byte(s.fields["answers"]), &reply) == nil {
			b.Answers, b.Summary = reply.Answers, reply.Summary
		}
		if s.Flagged {
			b.Flag = "sealed by a lane since closed"
			for _, l := range rep.Lanes {
				for _, a := range s.Agents {
					if l.Key == a && l.State == laneClosed {
						b.Flag += ": " + l.Why
					}
				}
			}
		}
		switch {
		case s.Checked && s.Agreed:
			b.Person = "agreed"
		case s.Checked:
			b.Person = "overridden"
		default:
			b.Override = link("/review", "commit", s.Commit, "override", "1")
		}
		out = append(out, b)
	}
	return out
}

// overrideSeal is the seal of sha a person may override on the bench: a fast-lane seal at HEAD that
// no person has reviewed yet; nil otherwise.
func overrideSeal(rep *laneReport, sha string) *laneSeal {
	for _, s := range laneSeals(rep) {
		if s.Commit == sha && !s.Checked {
			return &s
		}
	}
	return nil
}

// overrideAgent shows the verifier's answers beside each question, as the agent reviewer's are
// (§5): never pre-selected, and never recorded by the person's seal.
func overrideAgent(s laneSeal) (*agentReview, map[string]agentItem) {
	var reply agentReply
	if json.Unmarshal([]byte(s.fields["answers"]), &reply) != nil {
		return nil, nil
	}
	var command []string
	_ = json.Unmarshal([]byte(s.fields["command"]), &command)
	if len(command) == 0 {
		command = []string{s.Verifier}
	}
	rv := &agentReview{Answer: reply, Command: command, Model: s.Model, Seen: "all",
		Notes: []string{"These are the fast-lane verifier " + s.Verifier + "'s answers (" + s.Family + "), from its signed record " + s.Path + ". Your review governs: if you answer any promise differently, the agent's lane closes."}}
	by := map[string]agentItem{}
	for _, it := range reply.Answers {
		by[it.Question] = it
	}
	return rv, by
}

// fastLaneNowItems are Now's fast-lane items (§6, §7): one per selected, unchecked spot check, and
// one grouped line for the rest.
func fastLaneNowItems(rep auditReport) []nowItem {
	var items []nowItem
	quiet := 0
	for _, s := range laneSeals(rep.Lanes) {
		switch {
		case s.Selected && !s.Checked:
			items = append(items, nowItem{Kind: "spot-check", Commit: s.Commit, Title: "Spot-check this fast-lane review" + spotCheckWhy(s),
				Why:     "The fast lane's verifier " + s.Verifier + " (" + s.Family + ") sealed it and no person has read it; its sample selected it. Two unchecked spot checks pause the agent's lane.",
				Command: "proofbound ui (Review bench: Override: review it yourself)", Link: uiLink(rep.Base, "/review", "commit", s.Commit, "override", "1")})
		case !s.Checked:
			quiet++
		}
	}
	if quiet > 0 {
		items = append(items, nowItem{Kind: "fast-lane", Title: fmt.Sprintf("%d fast-lane review(s) no person has read", quiet),
			Why: "Each was sealed by a verifier key, not a person. They are listed on the Review bench, where you can review any yourself.", Command: "proofbound ui", Link: uiLink(rep.Base, "/review", "#", "fast-lane")})
	}
	return items
}

// fastLaneDeclines are the local declines a verify step left (`.proofbound/drafts/<sha>/fast-lane.json`):
// each says the change goes to a person, and why.
func fastLaneDeclines(root, base string, waiting map[string]bool) []nowItem {
	var items []nowItem
	matches, _ := filepath.Glob(filepath.Join(root, ".proofbound", "drafts", "*", "fast-lane.json"))
	sort.Strings(matches)
	for _, m := range matches {
		sha := filepath.Base(filepath.Dir(m))
		if !sha40RE.MatchString(sha) || !waiting[sha] {
			continue
		}
		var a flAnswers
		if readJSONStrict(m, &a) != nil || a.Outcome != "declined" {
			continue
		}
		items = append(items, nowItem{Kind: "fast-lane-declined", Commit: sha, Title: "The fast lane declined this change: it goes to a person",
			Why: printableUnit(a.Why), Command: "proofbound review draft " + short(sha, 12), Link: uiLink(base, "/review", "commit", sha)})
	}
	return items
}

// fastLaneAuditControl is control C13 (§6): reviews counted by kind and every agent key's lane, with an
// unchecked spot check of a commit in the range as an open exception.
func fastLaneAuditControl(rep *auditReport, lockAccepted map[string]bool, except func(kind, control, commit, text string)) auditControl {
	c := auditControl{ID: fastLaneControlID, Question: fastLaneQuestion, Command: "proofbound report agents " + rep.Base[:12] + " --json",
		Basis: "A verifier key (fl-) may seal a small, fully tested change by an agent key (ag-) whose lane is open: its last person reviews were all kept and nothing has closed it since. A person's verdict on the same commit always governs. Spot checks are chosen by the verifier's deterministic signature over the work, and each one no person has checked is an exception; two pause the lane. A fast-lane review is the verifier's, not a person's: the warranty names its kind."}
	inRange := map[string]auditCommit{}
	for _, cm := range rep.Commits {
		inRange[cm.Commit] = cm
	}
	sealed := map[string]laneSeal{}
	for _, s := range laneSeals(rep.Lanes) {
		sealed[s.Commit] = s
	}
	person, fast, overridden, spot, locked, open := 0, 0, 0, 0, 0, 0
	for _, ctl := range rep.Controls {
		if ctl.ID != "C1" {
			continue
		}
		for _, e := range ctl.Evidence {
			if !strings.HasPrefix(e.Text, checkPass+":") {
				continue
			}
			if _, ok := sealed[e.Commit]; ok {
				continue
			}
			if lockAccepted[e.Commit] {
				locked++ // no person read the code (P17 code review M3)
				continue
			}
			person++
		}
	}
	for _, s := range sealed {
		cm, ok := inRange[s.Commit]
		if !ok {
			continue
		}
		switch {
		case s.Checked && s.Agreed:
			spot++
		case s.Checked:
			overridden++
		default:
			fast++
		}
		if why := rep.precFlags[s.Commit]; why != "" {
			c.Evidence = append(c.Evidence, auditEvidence{Commit: s.Commit, Text: fmt.Sprintf("%q: flagged, not voided: %s", cm.Subject, printableUnit(why))})
		}
		if s.Selected && !s.Checked {
			open++
			text := fmt.Sprintf("%q: selected for a spot check of its fast-lane review by %s; no person has checked it", cm.Subject, s.Verifier)
			c.Evidence = append(c.Evidence, auditEvidence{Commit: s.Commit, Text: text})
			except("spotcheck", fastLaneControlID, s.Commit, text)
		}
	}
	lanes := 0
	if rep.Lanes != nil {
		if rep.Lanes.Problem != "" {
			c.Evidence = append(c.Evidence, auditEvidence{Text: "every lane is closed: " + printableUnit(rep.Lanes.Problem)})
		}
		for _, l := range rep.Lanes.Lanes {
			lanes++
			c.Evidence = append(c.Evidence, auditEvidence{Text: fmt.Sprintf("lane %s (%s): %s — %s%s; %d fast-lane, %d overridden, %d spot-checked, %d unchecked%s", printableUnit(l.Key), l.Family, l.State, printableUnit(l.Why), laneSinceWords(l.Since), l.FastLane, l.Overridden, l.SpotChecked, l.Unchecked, prefixed("; ", laneModelWords(l)))})
		}
	}
	c.Count = fmt.Sprintf("%d by a person, %d by the fast lane, %d overridden, %d spot-checked; %d lane(s)", person, fast, overridden, spot, lanes)
	if locked > 0 {
		c.Count = fmt.Sprintf("%d by a behavior lock, ", locked) + c.Count
	}
	c.State = auditListed
	if open > 0 {
		c.State = auditExcepted
	}
	return c
}

func laneSinceWords(since string) string {
	if since == "" {
		return ""
	}
	return " (since " + short(since, 12) + ")"
}

// auditLanes is the lane report the Audit room, Now, the bench and `report agents` show: every lane
// at HEAD, nil when the repository does not use the fast lane.
func auditLanes(ctx context.Context, root string, ledger *store.Store, head string) *laneReport {
	if !fastLaneInUse(ctx, root, head) {
		return nil
	}
	if ledger == nil {
		return computeLanes(ctx, root, head, nil)
	}
	return computeLanes(ctx, root, head, ledgerPromises(root, ledger), ownersOf(ledgerOwners(ctx, ledger)))
}

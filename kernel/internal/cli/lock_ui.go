package cli

import (
	"context"
	"fmt"
)

// Behavior locks on the Review bench and on Now (P13 spec §6, CLI-INV-186).

// benchLock is one commit a behavior lock accepted, as the bench lists it.
type benchLock struct {
	Commit   string   `json:"commit"`
	Subject  string   `json:"subject"`
	Locks    []string `json:"locks"`
	By       string   `json:"verifier"`
	Selected bool     `json:"selected_for_spot_check"`
	Person   string   `json:"person,omitempty"`
	Flag     string   `json:"flag,omitempty"`
	Override string   `json:"override,omitempty"`
}

// lockBench lists, newest first, the commits at head that every applying lock held, with what a
// person has done about each and, while none has, the link to review it yourself.
func lockBench(ctx context.Context, root, head string, link func(string, ...string) string) []benchLock {
	records := lockRecordsAt(ctx, root, head)
	if len(records) == 0 {
		return nil
	}
	people := personVerdictsAt(ctx, root, head)
	flagged := map[string]string{}
	for _, row := range lockReport(ctx, root, head) {
		for _, c := range row.Flagged {
			flagged[c] = "accepted by lock " + row.Name + " before it missed a defect at " + short(row.Missed, 12)
		}
	}
	var out []benchLock
	for i := len(records) - 1; i >= 0; i-- {
		r := records[i]
		if !r.allHeld() {
			continue
		}
		b := benchLock{Commit: r.commit, By: r.by, Flag: flagged[r.commit],
			Subject:  printableUnit(firstLine(gitOutput(ctx, root, "log", "-1", "--format=%s", "--end-of-options", r.commit))),
			Selected: lockSpotSelected(ctx, root, head, r)}
		for _, l := range r.locks {
			b.Locks = append(b.Locks, fmt.Sprintf("%s (power %d%%)", l.Name, l.PowerPercent))
		}
		switch vs := people[r.commit]; {
		case len(vs) == 0:
			b.Override = link("/review", "commit", r.commit, "override", "1")
		case vs[len(vs)-1][0] == "NEEDS_WORK":
			b.Person = "overridden"
		default:
			b.Person = "agreed"
		}
		out = append(out, b)
	}
	return out
}

// lockOverridable reports whether sha is a commit every applying lock held at head and no person
// has reviewed: the bench opens it for a person's review, like a fast-lane override.
func lockOverridable(ctx context.Context, root, head, sha string) bool {
	if !sha40RE.MatchString(sha) {
		return false
	}
	for _, r := range lockRecordsAt(ctx, root, head) {
		if r.commit == sha && r.allHeld() {
			return len(personVerdictsAt(ctx, root, head)[sha]) == 0
		}
	}
	return false
}

// lockNowItems are Now's lock items at head: each selected spot check no person has read, and each
// lock that missed a defect or is paused.
func lockNowItems(ctx context.Context, root, base, head string) []nowItem {
	var items []nowItem
	seen := map[string]bool{}
	for _, row := range lockReport(ctx, root, head) {
		for _, c := range row.Unchecked {
			if seen[c] {
				continue
			}
			seen[c] = true
			items = append(items, nowItem{Kind: "lock-spot-check", Commit: c, Title: "Spot-check this change a behavior lock accepted",
				Why:     "Lock " + row.Name + " held and no person has read the change; its sample selected it. Two unchecked spot checks pause the lock.",
				Command: "proofbound ui (Review bench: Override: review it yourself)", Link: uiLink(base, "/review", "commit", c, "override", "1")})
		}
		var why string
		switch {
		case row.Missed != "":
			why = "It accepted a change a person later found a defect in (" + short(row.Missed, 12) + "). It accepts nothing until a person changes the lock file or a frozen check."
		case row.Paused:
			why = fmt.Sprintf("%d of its accepted changes were selected for a spot check and no person has read them. It accepts nothing until a person reviews them.", len(row.Unchecked))
		default:
			continue
		}
		items = append(items, nowItem{Kind: "lock-paused", Title: "Behavior lock " + row.Name + " is not accepting changes",
			Why: why, Command: "proofbound report locks", Link: uiLink(base, "/review", "#", "locks")})
	}
	return items
}

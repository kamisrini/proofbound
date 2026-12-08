package cli

import (
	"context"
	"fmt"
	"io"
	"strings"
)

// "Decided before" on the Review bench and in `review draft` (P10 §3, CLI-INV-161), the agent
// reviewer's context, and "Make this a standing precedent" (CLI-INV-167). All of it informs a person:
// nothing here pre-selects, decides or signs anything.

// decidedRemembered is one remembered decision shown beside a question.
type decidedRemembered struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
	By       string `json:"by"`
	Date     string `json:"date"`
	Commit   string `json:"commit"`
	Lines    string `json:"lines"`
	// Promise is whether the decided change's promise holds at HEAD, in words.
	Promise string `json:"promise"`
	// Command is "Make this a standing precedent" for an accept (CLI-INV-167), printed, never run.
	Command string `json:"command,omitempty"`
}

// decidedStanding is one matching standing precedent, live or not.
type decidedStanding struct {
	ID       string   `json:"id"`
	Kind     string   `json:"kind"`
	Patterns []string `json:"paths"`
	Prefixes []string `json:"line_prefixes,omitempty"`
	Expires  string   `json:"expires"`
	Reach    string   `json:"reach"`
	Live     bool     `json:"live"`
	Why      string   `json:"why_not_live,omitempty"`
}

// decidedBefore is what was decided before about one question.
type decidedBefore struct {
	Remembered []decidedRemembered `json:"remembered"`
	More       int                 `json:"more"`
	Standing   []decidedStanding   `json:"standing"`
}

// decidedFor is "decided before" for every area and untested question of a draft, keyed as the agent
// reviewer keys them ("a-<i>", "t-<i>"); a question nothing was decided about has no entry.
func decidedFor(ctx context.Context, env *precEnv, head string, u reviewUnit, d draftFile) map[string]*decidedBefore {
	root := env.root
	out := map[string]*decidedBefore{}
	if strings.TrimSpace(gitOutput(ctx, root, "ls-tree", "--name-only", head, "--", precedentsDir)) == "" && len(rememberedDecisions(ctx, root, head)) == 0 {
		return out
	}
	forced := map[string]bool{}
	if u.covering() {
		forced, _ = rejectedPaths(ctx, root, u.Base, u.Commit, u.Covers)
	}
	headDay := commitDay(ctx, root, head)
	ask := func(key string, q precQuestion) {
		q.Forced = forced[q.Path]
		if q.Forced {
			return
		}
		db := &decidedBefore{Remembered: []decidedRemembered{}, Standing: []decidedStanding{}}
		all := rememberedDecisions(ctx, root, head)
		// Newest first: the history is oldest first.
		for i := len(all) - 1; i >= 0; i-- {
			r := all[i]
			if r.Commit == u.Commit || containsString(u.Covers, r.Commit) || !rememberedMatches(r, q) {
				continue
			}
			if len(db.Remembered) == precedentShown {
				db.More++
				continue
			}
			promise := "its promise holds"
			if why, shown := env.promiseAt(ctx, head, r.Commit); why != "" {
				promise = "its promise does not hold: " + why
			} else if shown == promiseCodeChanged {
				promise = "its promise holds (PROVEN, code changed since)"
			}
			db.Remembered = append(db.Remembered, decidedRemembered{Decision: r.Decision, Reason: r.Reason, By: printableUnit(r.By), Date: r.Date, Commit: r.Commit, Lines: r.Lines, Promise: promise, Command: precedentCommand(ctx, root, headDay, r)})
		}
		for _, e := range readPrecedentsAt(ctx, root, head) {
			if e.Problem != "" || !precedentMatches(e.P, q) {
				continue
			}
			why := env.liveAt(ctx, e.P, head)
			db.Standing = append(db.Standing, decidedStanding{ID: e.P.ID, Kind: e.P.Kind, Patterns: e.P.Paths, Prefixes: e.P.Prefixes, Expires: e.P.Expires, Reach: precedentReach, Live: why == "", Why: why})
		}
		if len(db.Remembered) > 0 || len(db.Standing) > 0 {
			out[key] = db
		}
	}
	for i, a := range d.OutOfArea {
		ask(fmt.Sprintf("a-%d", i), precQuestion{Kind: precedentArea, Path: a.Path, Lines: a.Lines})
	}
	if d.Tests != nil {
		for i, h := range d.Tests.Hunks {
			if h.Result == testsCaught {
				continue
			}
			lines, _ := unitPartLines(ctx, root, u, h.Path, h.Lines)
			ask(fmt.Sprintf("t-%d", i), precQuestion{Kind: precedentUntested, Path: h.Path, Lines: h.Lines, Result: h.Result, Changed: lines})
		}
	}
	return out
}

// decidedWords is one question's "decided before" as plain lines (review draft, the agent's context).
func decidedWords(db *decidedBefore) []string {
	var out []string
	for _, r := range db.Remembered {
		out = append(out, fmt.Sprintf("%s by %s on %s in %s (%s): %q; %s", r.Decision, r.By, r.Date, short(r.Commit, 12), r.Lines, r.Reason, r.Promise))
	}
	if db.More > 0 {
		out = append(out, fmt.Sprintf("and %d more", db.More))
	}
	for _, s := range db.Standing {
		state := "live"
		if !s.Live {
			state = "not live: " + s.Why
		}
		pre := ""
		if len(s.Prefixes) > 0 {
			pre = "; line prefixes " + strings.Join(quoteAll(s.Prefixes), ", ")
		}
		out = append(out, fmt.Sprintf("standing precedent %s (%s; paths %s%s; expires %s; %s): %s", s.ID, s.Kind, strings.Join(s.Patterns, ", "), pre, s.Expires, s.Reach, state))
	}
	return out
}

// writeDecidedLines prints "decided before" for the draft's questions (review draft, CLI-INV-161).
func writeDecidedLines(w io.Writer, d draftFile, decided map[string]*decidedBefore) error {
	p := func(key, what string) error {
		db := decided[key]
		if db == nil {
			return nil
		}
		if _, err := fmt.Fprintf(w, "decided before: %s (nothing is pre-selected: decide it yourself)\n", what); err != nil {
			return err
		}
		for _, l := range decidedWords(db) {
			if _, err := fmt.Fprintf(w, "  %s\n", printableUnit(l)); err != nil {
				return err
			}
		}
		return nil
	}
	for i, a := range d.OutOfArea {
		if err := p(fmt.Sprintf("a-%d", i), "outside the area "+printableUnit(a.Path)+" "+a.Lines); err != nil {
			return err
		}
	}
	if d.Tests != nil {
		for i, h := range d.Tests.Hunks {
			if err := p(fmt.Sprintf("t-%d", i), "no test checks "+printableUnit(h.Path)+" "+h.Lines); err != nil {
				return err
			}
		}
	}
	return nil
}

// decidedContext is the agent reviewer's context (CLI-INV-161): the same matches, as advice to the
// person; empty when nothing was decided before.
func decidedContext(decided map[string]*decidedBefore, keys []string) string {
	var b strings.Builder
	for _, k := range keys {
		db := decided[k]
		if db == nil {
			continue
		}
		if b.Len() == 0 {
			b.WriteString("\nDECIDED BEFORE (earlier decisions by people on the same questions; context only, they decide nothing here):\n")
		}
		for _, l := range decidedWords(db) {
			fmt.Fprintf(&b, "- %s: %s\n", k, printableUnit(l))
		}
	}
	return b.String()
}

// precedentOffer is "Make this a standing precedent" on a reviewed commit's accepted decision.
type precedentOffer struct {
	Kind    string `json:"kind"`
	Path    string `json:"path"`
	Lines   string `json:"lines"`
	By      string `json:"by"`
	Command string `json:"command"`
}

// precedentOffers are the offers for a reviewed commit (CLI-INV-167): one per person's accept in its
// records at head, the untested ones only for a part the tests did not catch.
func precedentOffers(ctx context.Context, root, head, sha string) []precedentOffer {
	var out []precedentOffer
	headDay := commitDay(ctx, root, head)
	for _, r := range rememberedDecisions(ctx, root, head) {
		if r.Commit != sha || r.Decision != "accept" || r.Kind == precedentUntested && r.Result != testsNotCaught {
			continue
		}
		out = append(out, precedentOffer{Kind: r.Kind, Path: r.Path, Lines: r.Lines, By: printableUnit(r.By), Command: precedentCommand(ctx, root, headDay, r)})
	}
	return out
}

// draftUnit is the review unit a draft asks about: its whole change when it covers earlier commits.
func draftUnit(ctx context.Context, root string, d draftFile) reviewUnit {
	if sha40RE.MatchString(d.Base) && len(d.Covers) > 0 {
		if u, err := coveringUnit(ctx, root, d.Base, d.Commit, d.Covers); err == nil {
			return u
		}
	}
	return oneCommitUnit(ctx, root, d.Commit)
}

// agentDecidedContext is decidedContext for a draft's agent questions.
func agentDecidedContext(ctx context.Context, env *precEnv, head string, d draftFile) string {
	decided := decidedFor(ctx, env, head, draftUnit(ctx, env.root, d), d)
	var keys []string
	for _, q := range agentQuestions(d) {
		keys = append(keys, q.Key)
	}
	return decidedContext(decided, keys)
}

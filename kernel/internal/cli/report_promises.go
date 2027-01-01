package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
)

// `proofbound report promises [--json]` and `report promises --recheck <change>`
// (docs/plans/p8-living-promises-spec.md §3.1 and §4, CLI-INV-143 and CLI-INV-145).

// parseReportPromises reads `report promises [--json]` or `report promises --recheck <change>`.
func parseReportPromises(args []string) (asJSON bool, recheck string, ok bool) {
	if len(args) < 2 || args[0] != "report" || args[1] != "promises" {
		return false, "", false
	}
	switch rest := args[2:]; {
	case len(rest) == 0:
		return false, "", true
	case len(rest) == 1 && rest[0] == "--json":
		return true, "", true
	case len(rest) == 2 && rest[0] == "--recheck" && rest[1] != "" && !strings.HasPrefix(rest[1], "-"):
		return false, rest[1], true
	}
	return false, "", false
}

// runReportPromises syncs first, as `report agents` does (a failed sync is a printed note, not
// fatal), computes the promise rule and the code post-pass at HEAD, then prints the report or runs
// the re-check. The report exits 0 whatever it finds: it is a report, not a gate.
func runReportPromises(ctx context.Context, root, databaseURL string, args []string, output io.Writer) error {
	asJSON, recheck, _ := parseReportPromises(args)
	note := output
	if asJSON {
		// With --json the note goes nowhere a JSON reader would parse; the report itself is complete.
		note = io.Discard
	}
	head, changes, err := promisesAtHead(ctx, root, databaseURL, note)
	if err != nil {
		return err
	}
	switch {
	case recheck != "":
		return recheckPromises(ctx, root, head, changes, recheck, output)
	case asJSON:
		enc := json.NewEncoder(output)
		enc.SetIndent("", "  ")
		return enc.Encode(changes)
	}
	return writePromisesReport(output, head, changes)
}

// promisesAtHead syncs, then computes every promise of the record at HEAD, with why and the code signal.
// A failed sync is a line on note, not an error.
func promisesAtHead(ctx context.Context, root, databaseURL string, note io.Writer) (head string, changes []promiseChange, resultErr error) {
	var syncErr bytes.Buffer
	if code := run(ctx, []string{"sync", "all"}, io.Discard, &syncErr); code != 0 {
		if _, err := fmt.Fprintf(note, "note: sync failed, so the record may be behind git: %s\n", printableUnit(strings.TrimSpace(syncErr.String()))); err != nil {
			return "", nil, err
		}
	}
	ledger, err := openStore(ctx, root, databaseURL)
	if err != nil {
		return "", nil, err
	}
	defer func() { resultErr = errors.Join(resultErr, closeStore(ledger)) }()
	events, err := readPromiseEvents(ctx, ledger)
	if err != nil {
		return "", nil, err
	}
	head = strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", "HEAD^{commit}"))
	if head == "" {
		return "", nil, errors.New("the repository has no commit yet")
	}
	changes = computePromises(events)
	fillWhy(ctx, root, head, changes)
	fillCodeSince(ctx, root, head, changes)
	return head, changes, nil
}

// promiseStateOrder is the order the count line lists the states in.
var promiseStateOrder = []string{promiseProven, promiseStale, promiseNotKept, promiseUnsure, promiseUnreviewed, promiseUnclaimed}

// writePromisesReport prints every change's promises with the code signal (CLI-INV-143).
func writePromisesReport(w io.Writer, head string, changes []promiseChange) error {
	var b strings.Builder
	counts, n, codeChangedN := map[string]int{}, 0, 0
	for _, pc := range changes {
		for _, p := range pc.Promises {
			counts[p.State]++
			n++
			if codeChanged(p) {
				codeChangedN++
			}
		}
	}
	fmt.Fprintf(&b, "promises at %s (committed tree; uncommitted edits not counted): %d changes, %d promises\n", short(head, 12), len(changes), n)
	var parts []string
	for _, st := range promiseStateOrder {
		part := fmt.Sprintf("%s %d", st, counts[st])
		if st == promiseProven {
			part += fmt.Sprintf(" (%d with code changed since)", codeChangedN)
		}
		parts = append(parts, part)
	}
	fmt.Fprintf(&b, "  %s\n", strings.Join(parts, " · "))
	for _, pc := range changes {
		fmt.Fprintf(&b, "\n%s\n", printableUnit(pc.Change))
		width := 6
		for _, p := range pc.Promises {
			if len(p.ID) > width {
				width = len(p.ID)
			}
		}
		indent := strings.Repeat(" ", width+4)
		for _, p := range pc.Promises {
			id := printableUnit(p.ID)
			cs := p.CodeSinceProof
			line := fmt.Sprintf("  %-*s  %s", width, id, p.ShownState())
			if cs != nil && len(cs.LockHeld) > 0 && p.ShownState() == promiseCodeChanged {
				line += " (behavior lock held: " + printableUnit(strings.Join(cs.LockHeld, ", ")) + ")"
			}
			switch {
			case cs != nil && cs.SameAs != "":
				line += "   (same code as " + printableUnit(cs.SameAs) + ")"
			case cs != nil && cs.ProvedAt != "":
				line += "   proved at " + short(cs.ProvedAt, 12)
				if p.Reviewer != "" {
					line += " by " + p.Reviewer
				}
			case p.Reviewer != "":
				line += "   by " + p.Reviewer
			}
			if p.Via != "" {
				line += " (slice " + printableUnit(p.Via) + ")"
			}
			fmt.Fprintln(&b, line)
			if cs == nil || cs.SameAs != "" {
				continue
			}
			if cs.ProofCommitMissing {
				fmt.Fprintf(&b, "%s%s\n", indent, wordsMissing)
			}
			if len(cs.ChangedFiles) > 0 {
				files := strings.Join(printableList(cs.ChangedFiles), ", ")
				if cs.MoreFiles > 0 {
					files += fmt.Sprintf(" and %d more", cs.MoreFiles)
				}
				fmt.Fprintf(&b, "%schanged: %s\n", indent, files)
			}
			if cs.ProofNotInHistory {
				fmt.Fprintf(&b, "%s%s\n", indent, wordsNotInHistory)
			}
			for i, c := range cs.Since {
				label := "since:   "
				if i > 0 {
					label = "         "
				}
				fmt.Fprintf(&b, "%s%s%s\n", indent, label, sinceWords(c))
			}
			if cs.MoreSince > 0 {
				fmt.Fprintf(&b, "%s         and %d more\n", indent, cs.MoreSince)
			}
			for _, note := range cs.Notes {
				if note != wordsMissing {
					fmt.Fprintf(&b, "%snote:    %s\n", indent, note)
				}
			}
			if cs.Changed {
				fmt.Fprintf(&b, "%snext:    %s\n", indent, recheckCommand(pc.Change))
			}
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func printableList(xs []string) []string {
	out := make([]string, len(xs))
	for i, x := range xs {
		out[i] = printableUnit(x)
	}
	return out
}

// recheckTarget is one distinct (intent, R) of a change's promises with the code signal.
type recheckTarget struct {
	intent, R string
	missing   bool
	notInHist bool
	promises  []string
}

// recheckPromises runs the proof's own sweep at HEAD once per distinct (proofIntent, R) among the
// change's promises with the code signal (CLI-INV-145). It writes nothing, signs nothing and changes
// no state. Only this explicit CLI command runs it; the UI never does.
func recheckPromises(ctx context.Context, root, head string, changes []promiseChange, name string, w io.Writer) error {
	var pc *promiseChange
	for i := range changes {
		if changes[i].Change == name {
			pc = &changes[i]
		}
	}
	if pc == nil {
		return fmt.Errorf("report promises: no change named %s is in the record (run `proofbound report promises` to list them)", printableUnit(name))
	}
	var targets []*recheckTarget
	byKey := map[string]*recheckTarget{}
	for _, p := range pc.Promises {
		cs := p.CodeSinceProof
		if p.State != promiseProven || cs == nil {
			continue
		}
		k := cs.Intent + "\x00" + cs.ProvedAt
		t, ok := byKey[k]
		if !ok {
			t = &recheckTarget{intent: cs.Intent, R: cs.ProvedAt, missing: cs.ProofCommitMissing, notInHist: cs.ProofNotInHistory}
			byKey[k] = t
			targets = append(targets, t)
		}
		t.promises = append(t.promises, printableUnit(p.ID))
	}
	p := func(format string, a ...any) error { _, err := fmt.Fprintf(w, format, a...); return err }
	if len(targets) == 0 {
		return p("nothing to re-check: no proven promise of %s has code changed since its proof; nothing runs\n", printableUnit(name))
	}
	sort.SliceStable(targets, func(i, j int) bool { return targets[i].R < targets[j].R })
	if err := p("re-check of %s at %s (HEAD's committed tree). It writes nothing, signs nothing and changes no state.\n", printableUnit(name), short(head, 12)); err != nil {
		return err
	}
	var units map[string]reviewUnit
	for _, t := range targets {
		owner := printableUnit(t.intent)
		if t.R == "" {
			if err := p("\n%s for %s: %s; nothing runs\n", owner, strings.Join(t.promises, ", "), wordsMissing); err != nil {
				return err
			}
			continue
		}
		if err := p("\nproof %s of %s, for %s\n", short(t.R, 12), owner, strings.Join(t.promises, ", ")); err != nil {
			return err
		}
		switch {
		case t.missing:
			if err := p("  %s; nothing runs\n", wordsMissing); err != nil {
				return err
			}
			continue
		case t.notInHist || !isAncestor(ctx, root, t.R, head):
			if err := p("  the proof's commit is not in HEAD's history: its tests cannot be undone here; nothing runs\n"); err != nil {
				return err
			}
			continue
		}
		if _, _, err := readTestsRecord(ctx, root, t.R); err != nil {
			why := "no TESTS record for " + short(t.R, 12) + ": its review ran no tests to repeat"
			if !errors.Is(err, errNoTestsRecord) {
				why = printableUnit(err.Error())
			}
			if err := p("  %s; nothing runs\n", why); err != nil {
				return err
			}
			continue
		}
		if units == nil {
			units = codeUnits(ctx, root, head)
		}
		unit, covering := units[t.R]
		if !covering {
			unit = oneCommitUnit(ctx, root, t.R)
		}
		parent := strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", t.R+"^1"))
		cfg, found, err := readTestsConfig(ctx, root, parent)
		switch {
		case !found:
			if err := p("  no %s at %s's first parent; nothing runs\n", testsConfigPath, short(t.R, 12)); err != nil {
				return err
			}
			continue
		case err != nil:
			if err := p("  %s; nothing runs\n", printableUnit(err.Error())); err != nil {
				return err
			}
			continue
		}
		unitWords := "the one commit " + short(t.R, 12)
		if covering {
			unitWords = "the whole change from " + short(unit.Base, 12) + " to " + short(t.R, 12) + " (its covering review, recovered at HEAD)"
		} else if _, err := gitBytes(ctx, root, "cat-file", "-e", head+":"+fixfwdRecordPath(t.R)); err == nil {
			unitWords += " (" + noteNotCovering + ")"
		}
		if err := p("  unit: %s\n  tests: `%s`, declared in %s's first parent: the command that proved it\n  this runs HEAD's code, which may not have been reviewed; run it only where you would run that code\n  parts are the hunks of the unit with 3 lines of context, labelled by their lines at %s; hunks within six lines of each other are one part, so parts may group what the review listed apart\n",
			unitWords, printableUnit(cfg.Run), short(t.R, 12), short(t.R, 12)); err != nil {
			return err
		}
		res, err := recheckUnit(ctx, root, head, unit, cfg)
		if err != nil {
			return err
		}
		if err := writeRecheckLines(w, res); err != nil {
			return err
		}
	}
	return nil
}

// recheckUnit is the re-check's sweep (CLI-INV-145): R's unit as -U3 patches, applied without
// --unidiff-zero to HEAD's exported tree, under C11's limits.
func recheckUnit(ctx context.Context, root, head string, u reviewUnit, cfg testsConfig) (testsResult, error) {
	res := testsResult{Declared: true, Run: cfg.Run, Hunks: []testsHunk{}}
	units, whole, err := unitTestsUnitsContext(ctx, root, u, cfg, 3)
	if err != nil {
		return res, err
	}
	err = runSweep(ctx, root, head, cfg, units, whole, nil, &res, func(string, ...any) {})
	return res, err
}

// recheckWord is a part's result in the re-check's words.
func recheckWord(result string) string {
	switch result {
	case testsCaught:
		return "still caught"
	case testsNotCaught:
		return "no longer caught"
	case testsUndoFailed:
		return "cannot undo at HEAD (the code has changed here)"
	}
	return "not run"
}

// writeRecheckLines prints the baseline, each part and the whole change.
func writeRecheckLines(w io.Writer, res testsResult) error {
	p := func(format string, a ...any) error { _, err := fmt.Fprintf(w, format, a...); return err }
	switch res.Baseline {
	case testsPass:
		if err := p("  baseline at HEAD: pass\n"); err != nil {
			return err
		}
	case testsUnreliable:
		if err := p("  baseline at HEAD: passed, then failed when run again unchanged after the undo runs: the results are unreliable\n"); err != nil {
			return err
		}
	default:
		return p("  baseline at HEAD: %s: the proof's command does not pass at HEAD; no part runs\n", res.Baseline)
	}
	if len(res.Hunks) == 0 {
		return p("  the unit changes no code outside the test paths: nothing to undo\n")
	}
	for _, h := range res.Hunks {
		why := recheckWord(h.Result)
		if h.Result == testsNotRun {
			why = "not run (over the " + fmt.Sprint(testsMaxHunks) + "-part limit, or not undoable part by part)"
		}
		if err := p("  %s %s: %s\n", printableUnit(h.Path), h.Lines, why); err != nil {
			return err
		}
	}
	whole := map[string]string{testsCaught: "still caught", testsNotCaught: "no longer caught", testsUndoFailed: "cannot undo at HEAD", testsNotRun: "not run"}[res.Whole]
	return p("  the whole change undone: %s\n", whole)
}

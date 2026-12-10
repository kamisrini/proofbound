package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
)

// `proofbound report locks [--json]` (spec §5, CLI-INV-187): every behavior lock at HEAD, its
// validity, its last result, its spot checks and its marks. It reads git only and runs nothing.

type lockReportLast struct {
	Commit       string `json:"commit"`
	Result       string `json:"result"`
	Reason       string `json:"reason,omitempty"`
	PowerPercent int    `json:"power_percent"`
	Caught       int    `json:"caught"`
	Valid        int    `json:"valid"`
	By           string `json:"by"`
	At           string `json:"at"`
}

type lockReportRow struct {
	Name       string          `json:"name"`
	Commit     string          `json:"commit"`
	Area       []string        `json:"area"`
	Checks     []string        `json:"checks"`
	Promises   []lockPromise   `json:"promises"`
	Build      string          `json:"build"`
	Floor      int             `json:"floor_percent"`
	SpotCheck  int             `json:"spot_check_percent"`
	Invalid    string          `json:"invalid,omitempty"`
	Ignored    []string        `json:"agent_edits_ignored"`
	NotPart    []string        `json:"not_part_of_the_lock"`
	Last       *lockReportLast `json:"last,omitempty"`
	Accepted   []string        `json:"accepted"`
	Unchecked  []string        `json:"unchecked_spot_checks"`
	Missed     string          `json:"missed_a_defect_at,omitempty"`
	Flagged    []string        `json:"accepted_before_a_missed_defect,omitempty"`
	Paused     bool            `json:"paused"`
	FrozenSHA  string          `json:"frozen_sha256"`
	Verifiers  []string        `json:"verifiers"`
	Workflow   string          `json:"workflow"`
	CasesCount int             `json:"cases"`
}

// lockReport builds the rows at head.
func lockReport(ctx context.Context, root, head string) []lockReportRow {
	records := lockRecordsAt(ctx, root, head)
	sort.Slice(records, func(i, j int) bool { return records[i].fields["at"] < records[j].fields["at"] })
	people := personVerdictsAt(ctx, root, head)
	marks := lockMarksAt(ctx, root, head)
	var rows []lockReportRow
	for _, l := range locksAt(ctx, root, head, "") {
		row := lockReportRow{Name: l.Name, Commit: l.Commit, Area: l.File.Area, Checks: l.File.Checks, Promises: l.File.Promises, Build: l.File.Build, Floor: l.File.FloorPercent, SpotCheck: l.File.spotPercent(),
			Invalid: l.Invalid, Ignored: nonNil(l.Ignored), NotPart: nonNil(l.NotPart), Accepted: []string{}, Unchecked: []string{}, FrozenSHA: l.FrozenSHA, Verifiers: l.File.Verifiers, Workflow: l.File.Workflow, CasesCount: len(l.File.Cases)}
		for _, r := range records {
			for _, lr := range r.locks {
				if lr.Name != l.Name {
					continue
				}
				valid := lr.Mutants.Caught + lr.Mutants.NotCaught
				row.Last = &lockReportLast{Commit: r.commit, Result: lr.Result, Reason: lr.Reason, PowerPercent: lr.PowerPercent, Caught: lr.Mutants.Caught, Valid: valid, By: r.by, At: r.fields["at"]}
				if r.allHeld() {
					row.Accepted = append(row.Accepted, r.commit)
					if len(people[r.commit]) == 0 && lockSpotSelected(ctx, root, head, r) {
						row.Unchecked = append(row.Unchecked, r.commit)
					}
				}
			}
		}
		m := marks[l.Name]
		row.Missed, row.Paused = m.missed, m.unchecked >= 2
		if m.missed != "" {
			for _, c := range row.Accepted {
				if c != m.missed && isAncestor(ctx, root, c, m.missed) {
					row.Flagged = append(row.Flagged, c)
				}
			}
		}
		rows = append(rows, row)
	}
	return rows
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func runReportLocks(ctx context.Context, root string, asJSON bool, w io.Writer) error {
	head, err := resolveCommit(ctx, root, "HEAD")
	if err != nil {
		return err
	}
	rows := lockReport(ctx, root, head)
	if asJSON {
		if rows == nil {
			rows = []lockReportRow{}
		}
		raw, err := json.MarshalIndent(map[string]any{"head": head, "locks": rows}, "", "  ")
		if err != nil {
			return err
		}
		_, err = w.Write(append(raw, '\n'))
		return err
	}
	return writeLockReport(w, rows)
}

func writeLockReport(w io.Writer, rows []lockReportRow) error {
	var b strings.Builder
	if len(rows) == 0 {
		b.WriteString("No behavior locks: a person commits .proofbound/locks/<name>.json to add one.\n")
	}
	for _, r := range rows {
		state := "valid"
		if r.Invalid != "" {
			state = "INVALID: " + printableUnit(r.Invalid)
		}
		fmt.Fprintf(&b, "%s  %s  (set by a person at %s)\n", r.Name, state, short(r.Commit, 12))
		fmt.Fprintf(&b, "  area: %s; checks: %s\n", printableUnit(strings.Join(r.Area, ", ")), printableUnit(strings.Join(r.Checks, ", ")))
		var ps []string
		for _, p := range r.Promises {
			ps = append(ps, p.Requirement+" "+p.Obligation)
		}
		fmt.Fprintf(&b, "  carries: %s\n", printableUnit(strings.Join(ps, ", ")))
		fmt.Fprintf(&b, "  build: %s   (it must fail on code that does not compile, or broken mutants count as caught)\n", printableUnit(r.Build))
		fmt.Fprintf(&b, "  floor %d%%, %d case(s), spot checks %d%%, signed by %s\n", r.Floor, r.CasesCount, r.SpotCheck, printableUnit(strings.Join(r.Verifiers, ", ")))
		for _, p := range r.Ignored {
			fmt.Fprintf(&b, "  agent edit to a frozen input ignored: %s\n", printableUnit(p))
		}
		for _, p := range r.NotPart {
			fmt.Fprintf(&b, "  not part of the lock: %s (agent-written; `proofbound lock adopt %s`, or commit it yourself)\n", printableUnit(p), r.Name)
		}
		if r.Last == nil {
			b.WriteString("  no LOCK record yet\n")
		} else {
			fmt.Fprintf(&b, "  last: %s on %s, power %d/%d = %d%%%s\n", r.Last.Result, short(r.Last.Commit, 12), r.Last.Caught, r.Last.Valid, r.Last.PowerPercent, suffixReason(printableUnit(r.Last.Reason)))
		}
		fmt.Fprintf(&b, "  accepted %d commit(s); unchecked spot checks: %d\n", len(r.Accepted), len(r.Unchecked))
		for _, c := range r.Unchecked {
			fmt.Fprintf(&b, "    spot check: behavior lock %s accepted %s\n", r.Name, short(c, 12))
		}
		if r.Missed != "" {
			fmt.Fprintf(&b, "  missed a defect at %s: it accepts nothing until a person changes the lock\n", short(r.Missed, 12))
			for _, c := range r.Flagged {
				fmt.Fprintf(&b, "    accepted by a lock that later missed a defect: %s\n", short(c, 12))
			}
		}
		if r.Paused {
			b.WriteString("  PAUSED: 2 unchecked spot checks; a person reviews them before it accepts again\n")
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}

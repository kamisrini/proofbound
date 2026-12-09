package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// `proofbound report outcomes [--json]` (P11 §6, CLI-INV-174): every outcome at HEAD, per environment,
// newest landing first, with each bad outcome's base, range, suspects and attribution, and the exact
// next command; every attribution, dismissal and withdrawal; and what was ignored, with why. It exits 0
// whatever it finds.

func parseReportOutcomes(args []string) (asJSON, ok bool) {
	switch {
	case len(args) == 2:
		return false, true
	case len(args) == 3 && args[2] == "--json":
		return true, true
	}
	return false, false
}

func runReportOutcomes(ctx context.Context, root, databaseURL string, asJSON bool, output io.Writer) (resultErr error) {
	var syncErr bytes.Buffer
	if code := run(ctx, []string{"sync", "all"}, io.Discard, &syncErr); code != 0 && !asJSON {
		if _, err := fmt.Fprintf(output, "note: sync failed, so spec owners may be unknown: %s\n", printableUnit(strings.TrimSpace(syncErr.String()))); err != nil {
			return err
		}
	}
	ledger, err := openStore(ctx, root, databaseURL)
	if err != nil {
		return err
	}
	defer func() { resultErr = errors.Join(resultErr, closeStore(ledger)) }()
	head := strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", "HEAD^{commit}"))
	if head == "" {
		return errors.New("report outcomes: the repository has no commit yet")
	}
	rep := computeProductionAt(ctx, root, head, ownersOf(ledgerOwners(ctx, ledger)))
	if asJSON {
		enc := json.NewEncoder(output)
		enc.SetIndent("", "  ")
		return enc.Encode(struct {
			Schema string `json:"schema"`
			*prodReport
		}{"proofbound.report-outcomes.v1", rep})
	}
	return writeOutcomesReport(output, rep)
}

func writeOutcomesReport(output io.Writer, rep *prodReport) error {
	var b strings.Builder
	p := func(format string, a ...any) { fmt.Fprintf(&b, format+"\n", a...) }
	p("outcomes at %s", short(rep.Point, 12))
	switch {
	case !rep.Active:
		p("production truth is off: no person committed %s", prodPolicyPath)
		_, err := io.WriteString(output, b.String())
		return err
	case rep.FailClosed:
		p("FAIL CLOSED: %s; every lane is paused and check is NOT WARRANTED until a person fixes it", rep.Problem)
	default:
		p("environments: %s; deployers: %s; auto_attribute: %v", strings.Join(rep.Policy.Environments, ", "), strings.Join(rep.Policy.Deployers, ", "), rep.Policy.AutoAttribute)
	}
	var envs []string
	for _, o := range rep.Outcomes {
		if !containsString(envs, o.Environment) {
			envs = append(envs, o.Environment)
		}
	}
	if len(rep.Outcomes) == 0 {
		p("no outcome recorded")
	}
	for _, env := range envs {
		p("")
		p("%s:", env)
		for i := len(rep.Outcomes) - 1; i >= 0; i-- {
			o := rep.Outcomes[i]
			if o.Environment != env {
				continue
			}
			src := ""
			if o.Source["system"] != "" {
				src = fmt.Sprintf(", %s %s", o.Source["system"], o.Source["id"])
			}
			p("  %s %s at %s (landed in %s, by %s%s)", o.Name, o.Kind, short(o.Deployed, 12), short(o.Landed, 12), o.By, src)
			if o.Reason != "" {
				p("    why: %s", printableUnit(o.Reason))
			}
			if !o.Bad {
				continue
			}
			if o.NoBase {
				p("    no earlier deploy of %s recorded; only these are suspected (%d commits)", env, o.RangeSize)
			} else {
				p("    range: %s..%s (%d commits)", short(o.Base, 12), short(o.Deployed, 12), o.RangeSize)
			}
			if o.Blame != "" && (o.Attribution == nil || !o.Attribution.Automatic) {
				p("    the reporter believes %s caused it (attributes nothing by itself)", short(o.Blame, 12))
			}
			if len(o.Suspects) == 0 {
				p("    no suspect: no commit in the range claims a change or is an agent's code")
			}
			for _, s := range o.Suspects {
				who := strings.Join(s.Changes, ", ")
				if who == "" {
					who = "unclaimed agent code"
				}
				if s.Agent != "" {
					who += ", " + s.Agent
				}
				status := s.Status
				if s.By != "" {
					status += " by " + s.By
				}
				p("    suspect %s %q (%s): %s", short(s.Commit, 12), s.Subject, who, status)
				if s.Note != "" {
					p("      %s", s.Note)
				}
			}
			for _, c := range o.Unclaimed {
				p("    unclaimed code in the range: %s", short(c, 12))
			}
			if a := o.Attribution; a != nil {
				p("    attributed: %s", a.words())
			} else {
				p("    not attributed")
			}
			open := false
			for _, s := range o.Suspects {
				open = open || s.Status == "open"
			}
			if open {
				for _, s := range o.Suspects {
					if s.Status == "open" {
						p("    next: proofbound record attribution %s --to %s --reason \"…\" --commit", o.Name, short(s.Commit, 12))
						p("      or: proofbound record dismissal %s --suspect %s --reason \"…\" --commit", o.Name, short(s.Commit, 12))
					}
				}
				p("      or: proofbound record dismissal %s --all --reason \"not a code cause: …\" --commit", o.Name)
			}
		}
	}
	if len(rep.Attributions) > 0 {
		p("")
		p("live attributions:")
		for _, a := range rep.Attributions {
			p("  %s on %s: %s", a.Name, short(a.To, 12), a.words())
			p("    withdraw: proofbound record withdrawal %s --reason \"…\" --commit", a.Name)
		}
	}
	var others []*prodRecord
	for _, r := range rep.Records {
		if r.Counts && (r.Schema == prodDismissalSchema || r.Schema == prodWithdrawalSchema) {
			others = append(others, r)
		}
	}
	if len(others) > 0 {
		p("")
		p("dismissals and withdrawals:")
		for _, r := range others {
			p("  %s by %s (landed in %s): %s", r.Name, r.By, short(r.Landed, 12), printableUnit(r.f("reason")))
		}
	}
	if len(rep.Ignored) > 0 {
		p("")
		p("ignored:")
		for _, r := range rep.Ignored {
			p("  %s: %s", printableUnit(r.Path), r.Why)
		}
	}
	_, err := io.WriteString(output, b.String())
	return err
}

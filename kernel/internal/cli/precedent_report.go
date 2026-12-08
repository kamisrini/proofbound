package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/kamisrini/proofbound/kernel/internal/store"
)

// `proofbound report precedents [--json]` and Now's precedent items (P10 §3, CLI-INV-162).

func parseReportPrecedents(args []string) (asJSON, ok bool) {
	switch {
	case len(args) == 2 && args[0] == "report" && args[1] == "precedents":
		return false, true
	case len(args) == 3 && args[0] == "report" && args[1] == "precedents" && args[2] == "--json":
		return true, true
	}
	return false, false
}

// standingView is one standing precedent in HEAD's tree, with its life at HEAD.
type standingView struct {
	precedent
	Live     bool     `json:"live"`
	Why      string   `json:"why_not_live,omitempty"`
	Disputed string   `json:"disputed,omitempty"`
	Promise  string   `json:"promise,omitempty"`
	Uses     []string `json:"uses"`
	Problem  string   `json:"problem,omitempty"`
}

// rememberedGroup is the remembered decisions on one path, of one kind and one decision.
type rememberedGroup struct {
	Path     string             `json:"path"`
	Kind     string             `json:"kind"`
	Decision string             `json:"decision"`
	Count    int                `json:"count"`
	Newest   rememberedDecision `json:"newest"`
}

// waiverView is one waiver in HEAD's tree with its own validity (CLI-INV-56): verified against HEAD's
// keys, dated, and unexpired by HEAD's date. A waiver's independence is judged per commit, not here.
type waiverView struct {
	ID      string   `json:"id"`
	Paths   []string `json:"paths"`
	By      string   `json:"by"`
	Reason  string   `json:"reason"`
	Expires string   `json:"expires"`
	Valid   bool     `json:"valid"`
	Why     string   `json:"why_not_valid,omitempty"`
}

type precedentsReport struct {
	Schema     string            `json:"schema"`
	Head       string            `json:"head"`
	Standing   []standingView    `json:"standing"`
	Remembered []rememberedGroup `json:"remembered"`
	Waivers    []waiverView      `json:"waivers"`
}

func runReportPrecedents(ctx context.Context, root, databaseURL string, args []string, output io.Writer) (resultErr error) {
	asJSON, _ := parseReportPrecedents(args)
	var syncErr bytes.Buffer
	if code := run(ctx, []string{"sync", "all"}, io.Discard, &syncErr); code != 0 && !asJSON {
		if _, err := fmt.Fprintf(output, "note: sync failed, so the record may be behind git: %s\n", printableUnit(strings.TrimSpace(syncErr.String()))); err != nil {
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
		return errors.New("report precedents: the repository has no commit yet")
	}
	rep := computePrecedentsReport(ctx, root, ledger, head)
	if asJSON {
		enc := json.NewEncoder(output)
		enc.SetIndent("", "  ")
		return enc.Encode(rep)
	}
	return writePrecedentsReport(output, rep)
}

func computePrecedentsReport(ctx context.Context, root string, ledger *store.Store, head string) precedentsReport {
	env := newPrecEnv(root, ledger)
	rep := precedentsReport{Schema: "proofbound.report-precedents.v1", Head: head, Standing: []standingView{}, Remembered: []rememberedGroup{}, Waivers: []waiverView{}}
	for _, e := range readPrecedentsAt(ctx, root, head) {
		v := standingView{precedent: e.P, Problem: e.Problem, Uses: []string{}}
		if e.Problem != "" {
			v.Why = e.Problem
		} else {
			v.Why = env.liveAt(ctx, e.P, head)
			v.Live = v.Why == ""
			v.Disputed = precedentDispute(ctx, root, head, e.P)
			if v.Live {
				_, v.Promise = env.promiseAt(ctx, head, e.P.From)
			}
			if u := precedentUsesAt(ctx, root, ledger, head, e.P.Digest); u != nil {
				v.Uses = u
			}
		}
		rep.Standing = append(rep.Standing, v)
	}
	groups := map[string]*rememberedGroup{}
	var keys []string
	for _, r := range rememberedDecisions(ctx, root, head) {
		k := r.Path + "\x00" + r.Kind + "\x00" + r.Decision
		g := groups[k]
		if g == nil {
			g = &rememberedGroup{Path: r.Path, Kind: r.Kind, Decision: r.Decision, Newest: r}
			groups[k] = g
			keys = append(keys, k)
		}
		g.Count++
		g.Newest = r // oldest first: the last one seen is the newest
	}
	sort.Strings(keys)
	for _, k := range keys {
		rep.Remembered = append(rep.Remembered, *groups[k])
	}
	rep.Waivers = waiverViews(ctx, root, head)
	return rep
}

// waiverViews lists the waivers in head's tree, each judged against head (CLI-INV-56's own rules).
func waiverViews(ctx context.Context, root, head string) []waiverView {
	out := []waiverView{}
	keys := declaredKeys(ctx, root, head)
	headDay := commitDay(ctx, root, head)
	for _, p := range strings.Split(strings.TrimSpace(gitOutput(ctx, root, "ls-tree", "--name-only", head, "--", waiversDir+"/")), "\n") {
		id, ok := strings.CutSuffix(path.Base(p), ".json")
		if !ok || p == waiverPolicyPath || path.Dir(p) != waiversDir {
			continue
		}
		v := waiverView{ID: id, Paths: []string{}}
		raw, err := gitBytes(ctx, root, "show", head+":"+p)
		if err != nil {
			continue
		}
		fields, err := verifyRecord(raw, waiverSchema, keys)
		switch {
		case err != nil:
			v.Why = "does not verify against a key declared at HEAD: " + err.Error()
		case fields["id"] != id:
			v.Why = "its id does not match its file name"
		default:
			v.By, v.Reason, v.Expires = fields["by"], printableUnit(fields["reason"]), fields["expires"]
			if pats, perr := parseArea([]byte(fields["paths"])); perr == nil {
				v.Paths = pats
			}
			if _, derr := waiverDates(fields["at"], fields["expires"]); derr != nil {
				v.Why = derr.Error()
			} else if fields["expires"] < headDay {
				v.Why = "it expired on " + fields["expires"]
			}
		}
		v.Valid = v.Why == ""
		out = append(out, v)
	}
	return out
}

func writePrecedentsReport(w io.Writer, rep precedentsReport) error {
	var b strings.Builder
	fmt.Fprintf(&b, "Precedents at %s\n\nStanding precedents (%d)\n", short(rep.Head, 12), len(rep.Standing))
	if len(rep.Standing) == 0 {
		b.WriteString("  none: `proofbound precedent set` writes one from a decision a person made\n")
	}
	for _, v := range rep.Standing {
		state := "LIVE"
		if !v.Live {
			state = "NOT LIVE: " + v.Why
		}
		fmt.Fprintf(&b, "  %s@%s  %s  %s\n", v.ID, short(v.Digest, 12), v.Kind, state)
		if v.Problem != "" {
			continue
		}
		fmt.Fprintf(&b, "    paths: %s\n", strings.Join(v.Paths, ", "))
		if len(v.Prefixes) > 0 {
			fmt.Fprintf(&b, "    line prefixes: %s\n", strings.Join(quoteAll(v.Prefixes), ", "))
		}
		fmt.Fprintf(&b, "    set by %s from %s, reason: %s\n", printableUnit(v.By), short(v.From, 12), printableUnit(v.Reason))
		fmt.Fprintf(&b, "    created %s, expires %s; it %s\n", v.Created, v.Expires, precedentReach)
		if v.Promise == promiseCodeChanged {
			b.WriteString("    its promise: PROVEN, code changed since\n")
		}
		if v.Disputed != "" {
			fmt.Fprintf(&b, "    disputed: %s\n", v.Disputed)
		}
		if len(v.Uses) == 0 {
			b.WriteString("    uses: none yet (its first two uses are always spot-checked)\n")
		} else {
			us := make([]string, len(v.Uses))
			for i, u := range v.Uses {
				us[i] = short(u, 12)
			}
			fmt.Fprintf(&b, "    uses: %d fast-lane unit(s): %s\n", len(v.Uses), strings.Join(us, ", "))
		}
	}
	fmt.Fprintf(&b, "\nRemembered decisions (%d group(s); they inform a person and never count)\n", len(rep.Remembered))
	for _, g := range rep.Remembered {
		n := g.Newest
		fmt.Fprintf(&b, "  %s  %s  %s x%d; newest: %s by %s in %s (%s): %s\n", printableUnit(g.Path), g.Kind, g.Decision, g.Count, n.Lines, printableUnit(n.By), short(n.Commit, 12), n.Date, printableUnit(n.Reason))
	}
	fmt.Fprintf(&b, "\nWaivers (%d)\n", len(rep.Waivers))
	for _, v := range rep.Waivers {
		state := "valid at HEAD"
		if !v.Valid {
			state = "NOT VALID: " + v.Why
		}
		fmt.Fprintf(&b, "  %s  %s  paths %s, by %s, expires %s\n", v.ID, state, strings.Join(v.Paths, ", "), printableUnit(v.By), v.Expires)
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// precedentNowItems are Now's precedent items at head (CLI-INV-162): every disputed precedent, and
// every live one within precedentSoonDays of its expiry.
func precedentNowItems(ctx context.Context, env *precEnv, base, head string) []nowItem {
	root := env.root
	var items []nowItem
	headDay, err := time.Parse("2006-01-02", commitDay(ctx, root, head))
	if err != nil {
		return nil
	}
	for _, e := range readPrecedentsAt(ctx, root, head) {
		if e.Problem != "" {
			continue
		}
		p := e.P
		if d := precedentDispute(ctx, root, head, p); d != "" {
			items = append(items, nowItem{Kind: "precedent", Title: "Standing precedent " + p.ID + " is disputed",
				Why:     "It no longer stands in for anyone: " + d + ". Revoke it, or sign a narrower one if the dispute was an override.",
				Command: "proofbound precedent revoke " + p.ID + " --reason '...'", Link: uiLink(base, "/audit")})
			continue
		}
		if env.liveAt(ctx, p, head) != "" {
			continue
		}
		if end, err := time.Parse("2006-01-02", p.Expires); err == nil && !end.After(headDay.AddDate(0, 0, precedentSoonDays)) {
			items = append(items, nowItem{Kind: "precedent", Title: "Standing precedent " + p.ID + " expires on " + p.Expires,
				Why:     "After that, its kind of question goes back to a person. Renew it with `precedent set` if the decision still holds.",
				Command: "proofbound report precedents", Link: uiLink(base, "/audit")})
		}
	}
	return items
}

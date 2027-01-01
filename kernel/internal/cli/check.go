package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	connectorgit "github.com/kamisrini/proofbound/kernel/internal/connector/git"
	"github.com/kamisrini/proofbound/kernel/internal/core"
	"github.com/kamisrini/proofbound/kernel/internal/gates"
	"github.com/kamisrini/proofbound/kernel/internal/store"
)

// The pull-request check (MVP step 2, docs/plans/mvp-2-pr-check-spec.md, CLI-INV-26/27).

const (
	checkPass     = "PASS"
	checkBlocked  = "BLOCKED"
	checkNoReview = "NO REVIEW"
	checkUnbound  = "UNBOUND"
	// checkUncovered is a commit that claims no spec but changes a path outside housekeepingPath
	// (CLI-INV-33): it makes the pull request NOT WARRANTED whatever the claiming commits say.
	checkUncovered = "UNCOVERED"
)

type checkLine struct {
	commit, claims, state, reason, malformed string
	// waivers are the waivers that cover a WAIVED commit (CLI-INV-57).
	waivers []waiverUse
}

// errNotWarranted makes `check` exit 1 after it has printed its report.
var errNotWarranted = errors.New("check: not warranted")

// parseCheck accepts `check <base> [--markdown] [--require-claims]`, each flag at most once.
func parseCheck(args []string) (base string, markdown, requireClaims, ok bool) {
	if len(args) < 2 || args[0] != "check" || args[1] == "" || strings.HasPrefix(args[1], "-") {
		return "", false, false, false
	}
	for _, flag := range args[2:] {
		switch {
		case flag == "--markdown" && !markdown:
			markdown = true
		case flag == "--require-claims" && !requireClaims:
			requireClaims = true
		default:
			return "", false, false, false
		}
	}
	return args[1], markdown, requireClaims, true
}

// checkRange reports, for every commit in base..HEAD that claims an sdd change, whether its
// readiness gate is PASS, using only reads: git, the gate files at HEAD, and the ledger (CHK-1..3).
func checkRange(ctx context.Context, root string, ledger *store.Store, base string, markdown, requireClaims bool, output io.Writer) error {
	return checkRangeAs(ctx, root, ledger, base, markdown, requireClaims, false, output)
}

// checkJSON is `check --json` (P9 §7): the headline, each commit's state and reason, and the fast
// lane's lanes at HEAD, for a fleet supervisor. The exit code is check's.
type checkJSON struct {
	Schema    string          `json:"schema"`
	Headline  string          `json:"headline"`
	Warranted bool            `json:"warranted"`
	Commits   []checkJSONLine `json:"commits"`
	Lanes     *laneReport     `json:"lanes,omitempty"`
	// Warnings change no verdict (CLI-INV-230).
	Warnings []string `json:"warnings,omitempty"`
}

type checkJSONLine struct {
	Commit string `json:"commit"`
	Claims string `json:"claims,omitempty"`
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
}

// checkJSONFlag removes one --json from args, saying whether it was there.
func checkJSONFlag(args []string) ([]string, bool) {
	for i, a := range args {
		if i >= 2 && a == "--json" {
			return append(append([]string{}, args[:i]...), args[i+1:]...), true
		}
	}
	return args, false
}

func checkRangeAs(ctx context.Context, root string, ledger *store.Store, base string, markdown, requireClaims, asJSON bool, output io.Writer) error {
	// The base is resolved to one SHA, once, for the range, the keys and every rule (CLI-INV-98).
	baseSHA := base
	if sha, err := resolveCommit(ctx, root, base); err == nil {
		baseSHA = sha
	}
	lines, err := classifiedRange(ctx, root, ledger, baseSHA)
	if err != nil {
		return err
	}
	// Business acceptance, after the review rules and FIXED FORWARD (CLI-INV-119).
	if err := applyAcceptance(ctx, root, ledger, baseSHA, lines); err != nil {
		return err
	}
	listed, err := uncoveredCommits(ctx, root, baseSHA, lines)
	if err != nil {
		return err
	}
	var uncovered []checkLine
	waived := 0
	for _, l := range listed {
		if l.state == checkWaived {
			waived++
		} else {
			uncovered = append(uncovered, l)
		}
	}
	passed, fixed := 0, 0
	for _, l := range lines {
		switch l.state {
		case checkPass:
			passed++
		case checkFixedForward:
			// A commit fixed forward counts as verified, and the headline says so (CLI-INV-26 amended).
			passed++
			fixed++
		}
	}
	verified := func(n int) string {
		if fixed == 0 {
			return fmt.Sprintf("%d of %d claiming commits verified", passed, n)
		}
		return fmt.Sprintf("%d of %d claiming commits verified, %d fixed forward", passed, n, fixed)
	}
	var headline string
	warranted := false
	switch {
	case len(uncovered) > 0 && len(lines) == 0:
		headline = fmt.Sprintf("Proofbound: NOT WARRANTED (no commit claims a spec; %s)", uncoveredPhrase(len(uncovered)))
	case len(uncovered) > 0:
		headline = fmt.Sprintf("Proofbound: NOT WARRANTED (%s; %s)", verified(len(lines)), uncoveredPhrase(len(uncovered)))
	case len(lines) == 0:
		headline = fmt.Sprintf("Proofbound: NO CLAIMS (no commit in %s..HEAD claims a spec)", base)
		warranted = !requireClaims
	case passed == len(lines):
		headline = fmt.Sprintf("Proofbound: WARRANTED (%s)", verified(len(lines)))
		warranted = true
	default:
		headline = fmt.Sprintf("Proofbound: NOT WARRANTED (%s)", verified(len(lines)))
	}
	if waived > 0 {
		// Every waived commit is named in the headline, whatever else it says (CLI-INV-58).
		headline = strings.TrimSuffix(headline, ")") + "; " + waivedPhrase(waived) + ")"
	}
	claimed := len(lines)
	lines = append(lines, listed...)
	var drift bytes.Buffer
	if claimed > 0 {
		if err := reportDrift(ctx, root, ledger, &drift); err != nil {
			return err
		}
	}
	var warnings []string
	if commits, err := commitsInRange(ctx, root, baseSHA); err == nil {
		warnings = append(agentTicketWarnings(ctx, root, commits), agentPromiseWarnings(ctx, root, commits)...)
	}
	switch {
	case asJSON:
		out := checkJSON{Warnings: warnings, Schema: "proofbound.check.v1", Headline: headline, Warranted: warranted, Commits: []checkJSONLine{}, Lanes: auditLanes(ctx, root, ledger, "HEAD")}
		for _, l := range lines {
			out.Commits = append(out.Commits, checkJSONLine{Commit: l.commit, Claims: l.claims, State: l.state, Reason: l.reason})
		}
		var raw []byte
		if raw, err = json.MarshalIndent(out, "", "  "); err == nil {
			_, err = fmt.Fprintln(output, string(raw))
		}
	case markdown:
		err = writeCheckMarkdown(output, headline, lines, drift.String())
		for _, w := range warnings {
			if err == nil {
				_, err = fmt.Fprintf(output, "\n**Warning:** %s\n", mdCell(w))
			}
		}
	default:
		err = writeCheckPlain(output, headline, lines, drift.String())
		for _, w := range warnings {
			if err == nil {
				_, err = fmt.Fprintf(output, "Warning: %s\n", w)
			}
		}
	}
	if err != nil {
		return err
	}
	if !warranted {
		return errNotWarranted
	}
	return nil
}

// classifiedRange is every claiming commit in base..HEAD with its CLI-INV-26 state, oldest first: a
// gate PASS stays PASS only when its reviews are signed and independent (CLI-INV-98).
func classifiedRange(ctx context.Context, root string, ledger *store.Store, base string) ([]checkLine, error) {
	lines, ff, err := classifiedRangeFF(ctx, root, ledger, base)
	if err == nil {
		// P11 (CLI-INV-173): after FIXED FORWARD, never inside classifiedRangeFF (r2 M1).
		applyProduction(withProdOwners(ctx, ledger), root, lines, ff)
	}
	return lines, err
}

// reviewedRange is the claims' states by their reviews alone: what decides the covered set of a review
// of the whole change (CLI-INV-95). A commit that passed its review and is blocked only for production
// or acceptance is not covered: CLI-INV-97 refuses a record that lists it.
func reviewedRange(ctx context.Context, root string, ledger *store.Store, base string) ([]checkLine, error) {
	lines, _, err := classifiedRangeFF(ctx, root, ledger, base)
	return lines, err
}

// classifiedRangeFF is classifiedRange with the FIXFWD records it judged (CLI-INV-97).
func classifiedRangeFF(ctx context.Context, root string, ledger *store.Store, base string) ([]checkLine, fixedForward, error) {
	var ff fixedForward
	if sha, err := resolveCommit(ctx, root, base); err == nil {
		base = sha
	}
	shas, err := commitsInRange(ctx, root, base)
	if err != nil {
		return nil, ff, err
	}
	var lines []checkLine
	for _, sha := range shas {
		names, malformed := claimLines(gitOutput(ctx, root, "log", "-1", "--format=%B", sha))
		if len(names)+len(malformed) > 0 {
			lines = append(lines, checkLine{commit: sha, claims: strings.Join(append(names, malformed...), ","), malformed: strings.Join(malformed, ", ")})
		}
	}
	if len(lines) > 0 {
		if err := classifyClaims(ctx, root, ledger, lines); err != nil {
			return nil, ff, err
		}
		if err := applySignedReviews(ctx, root, ledger, base, lines); err != nil {
			return nil, ff, err
		}
	}
	// A claim that does not have the exact form never counts: the commit is UNBOUND, so a typo fails
	// the pull request instead of hiding it as NO CLAIMS (review mvp-2-pr-check-review-20261120 F1).
	for i := range lines {
		if lines[i].malformed != "" {
			lines[i].state = checkUnbound
			lines[i].reason = fmt.Sprintf("malformed claim %s; write exactly `Intent: sdd:<name>` as the message's last line", lines[i].malformed)
		}
	}
	// A commit a valid review of the whole change covers is FIXED FORWARD (CLI-INV-97).
	if len(lines) > 0 {
		if ff, err = applyFixedForward(ctx, root, ledger, base, lines); err != nil {
			return nil, ff, err
		}
	}
	return lines, ff, nil
}

var claimLikeRE = regexp.MustCompile(`(?i)^\s*intent\s*:\s*sdd\s*:`)

// claimLines returns a message's exact `Intent: sdd:<name>` claims as `sdd:<name>`, and, quoted, every
// other line that looks like an sdd claim (any case or spacing, an empty name).
func claimLines(msg string) (names, malformed []string) {
	for _, line := range strings.Split(msg, "\n") {
		t := strings.TrimSpace(line)
		if v, ok := strings.CutPrefix(t, "Intent: sdd:"); ok && v != "" && v == strings.TrimSpace(v) && !strings.ContainsAny(v, " \t") {
			names = append(names, "sdd:"+v)
		} else if claimLikeRE.MatchString(t) {
			malformed = append(malformed, strconv.Quote(t))
		}
	}
	return names, malformed
}

func uncoveredPhrase(n int) string {
	if n == 1 {
		return "1 commit changes code without claiming a spec"
	}
	return fmt.Sprintf("%d commits change code without claiming a spec", n)
}

// uncoveredCommits is every commit in base..HEAD that claims no spec (no claim and no claim-like
// line, so not in claims) yet changes a path that housekeepingPath does not exempt, oldest first
// (CLI-INV-33). A commit's paths are its combined diff against all its parents (`--cc`), so a clean
// merge changes nothing of its own; renames count as a delete plus an add, so both paths are judged.
func uncoveredCommits(ctx context.Context, root, base string, claims []checkLine) ([]checkLine, error) {
	shas, err := commitsInRange(ctx, root, base)
	if err != nil {
		return nil, err
	}
	claiming := map[string]bool{}
	for _, l := range claims {
		claiming[l.commit] = true
	}
	var out []checkLine
	// Who made each commit, read only when a commit needs a waiver (CLI-INV-57): its author and every
	// co-author, and its verified signer (read once for the range).
	var sigs map[string][2]string
	subject := func(sha string) (waiverSubject, error) {
		if sigs == nil {
			var err error
			if sigs, err = commitSignatures(ctx, root, base); err != nil {
				return waiverSubject{}, err
			}
		}
		f := strings.SplitN(gitOutput(ctx, root, "log", "-1", "--format=%an%x00%ae%x00%(trailers:key=Co-authored-by,valueonly,separator=%x01)", "--end-of-options", sha), "\x00", 3)
		if len(f) != 3 {
			return waiverSubject{}, fmt.Errorf("check: cannot read who made %s", sha)
		}
		var coauthors []string
		for _, co := range strings.Split(strings.TrimSpace(f[2]), "\x01") {
			if co = strings.TrimSpace(co); co != "" {
				coauthors = append(coauthors, co)
			}
		}
		who := newWaiverSubject(f[0], f[1], coauthors, sigs[sha][1])
		who.signed = sigs[sha][0] == sigVerified
		return who, nil
	}
	if head := strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", "HEAD")); head != "" {
		ctx = withOffHistory(ctx, root, head) // one walk for the whole range
	}
	for _, sha := range shas {
		if claiming[sha] {
			continue
		}
		cmd := exec.CommandContext(ctx, "git", "-C", root, "diff-tree", "-r", "--cc", "--no-commit-id", "--name-only", "--no-renames", "--root", "-z", sha, "--")
		cmd.Env = repositoryGitEnv()
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		raw, err := cmd.Output()
		if err != nil {
			return nil, fmt.Errorf("check: cannot list the paths of %s: %s", sha, strings.TrimSpace(stderr.String()))
		}
		var code []string
		needs := claimList(ctx, root, sha+"^1") // an off-limits doc needs a claim too (CLI-INV-213)
		for _, p := range strings.Split(string(raw), "\x00") {
			if p != "" && needs(p) {
				code = append(code, p)
			}
		}
		code = withoutSetupFiles(code, func() bool { return setupCommit(ctx, root, sha) })
		if len(code) == 0 {
			continue
		}
		var notes []string
		if strings.TrimSpace(gitOutput(ctx, root, "ls-tree", "--name-only", sha+"^1", "--", waiversDir+"/")) != "" {
			who, err := subject(sha)
			if err != nil {
				return nil, err
			}
			uses, unwaived, why := waiversFor(ctx, root, base, sha, code, who)
			if len(uses) > 0 {
				out = append(out, checkLine{commit: sha, claims: "-", state: checkWaived, reason: waivedReason(uses), waivers: uses})
				continue
			}
			code, notes = unwaived, why
		}
		shown := code
		if len(shown) > 3 {
			shown = shown[:3]
		}
		reason := "claims no spec but changes " + strings.Join(shown, ", ")
		if len(code) > len(shown) {
			reason += fmt.Sprintf(" (+%d more)", len(code)-len(shown))
		}
		reason += "; run `proofbound task start <change>` before committing code, or end the message with `Intent: sdd:<change>`"
		if len(notes) > 0 {
			reason += "; " + strings.Join(notes, "; ")
		}
		out = append(out, checkLine{commit: sha, claims: "-", state: checkUncovered, reason: reason})
	}
	return out, nil
}

// housekeepingPath reports whether a commit may change path without claiming a spec (CLI-INV-33): the
// specs themselves, gates, Proofbound's own files and review records, documentation, and the files
// `init` writes. Everything else is code. The pull-request workflow is exempt because the check cannot
// guard its own workflow: GitHub runs the copy on the pull request's branch.
func housekeepingPath(path string) bool {
	if agentInstructionPath(path) {
		return false // CLI-INV-83: what steers an agent is code, whatever its folder or suffix
	}
	for _, dir := range []string{"openspec/", "specs/", "gates/", ".proofbound/", "docs/"} {
		if strings.HasPrefix(path, dir) {
			return true
		}
	}
	switch path {
	case ".gitignore", ".github/workflows/proofbound.yml", claudeSettingsPath:
		return true
	}
	lower := strings.ToLower(path)
	return strings.HasSuffix(lower, ".md") || strings.HasSuffix(lower, ".markdown")
}

// agentInstructionPath reports whether path is a file a coding agent reads as its instructions or
// configuration (CLI-INV-83), compared without regard to letter case: CLAUDE.md, CLAUDE.local.md,
// AGENTS.md or GEMINI.md in any folder, anything under a .claude/ or .cursor/ folder at any depth,
// .cursorrules, .github/copilot-instructions.md, or anything under .github/instructions/, except the
// root hook settings (claudeSettingsPath), which stay housekeeping: CLI-INV-69 guards them from the
// agent and C6 lists every change.
func agentInstructionPath(path string) bool {
	lower := strings.ToLower(path)
	if lower == claudeSettingsPath {
		return false
	}
	switch lower[strings.LastIndex(lower, "/")+1:] {
	case "claude.md", "claude.local.md", "agents.md", "gemini.md":
		return true
	}
	switch lower {
	case ".cursorrules", ".github/copilot-instructions.md":
		return true
	}
	for _, dir := range []string{".claude/", ".cursor/"} {
		if strings.HasPrefix(lower, dir) || strings.Contains(lower, "/"+dir) {
			return true
		}
	}
	return strings.HasPrefix(lower, ".github/instructions/")
}

// profilePath is the file `init` creates; the commit adding it is the setup commit (CLI-INV-83).
const profilePath = ".proofbound/sdd-profile.json"

// setupCommit reports whether sha adds the profile against its first parent (a merge never does:
// diff-tree prints nothing for a merge without -m, -c or --cc) and no earlier commit ever touched it,
// so deleting and re-adding the profile never makes a second setup commit (review F5).
func setupCommit(ctx context.Context, root, sha string) bool {
	if strings.TrimSpace(gitOutput(ctx, root, "diff-tree", "-r", "--no-commit-id", "--name-only", "--no-renames", "--diff-filter=A", "--root", sha, "--", profilePath)) == "" {
		return false
	}
	return !profileHistory(ctx, root, sha+"^")
}

// profileHistory reports whether any commit reachable from rev touched the profile ("" when rev does
// not exist, as before the first commit or for a root commit's parent).
func profileHistory(ctx context.Context, root, rev string) bool {
	return strings.TrimSpace(gitOutput(ctx, root, "rev-list", "-1", rev, "--", profilePath)) != ""
}

func commitsInRange(ctx context.Context, root, base string) ([]string, error) {
	cmd := exec.CommandContext(ctx, "git", "-C", root, "rev-list", "--reverse", base+"..HEAD", "--")
	cmd.Env = repositoryGitEnv()
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("check: cannot list %s..HEAD: %s", base, strings.TrimSpace(stderr.String()))
	}
	return strings.Fields(string(out)), nil
}

// classifyClaims sets each line's state: UNBOUND unless the ledger holds the commit with a bound
// sdd ref; else NO REVIEW without its readiness gate at HEAD; else the gate's PASS or BLOCKED.
func classifyClaims(ctx context.Context, root string, ledger *store.Store, lines []checkLine) error {
	want := map[string]bool{}
	for _, l := range lines {
		want[l.commit] = true
	}
	seen, bound := map[string]bool{}, map[string]bool{}
	err := ledger.ReadEvents(ctx, store.Filter{Source: core.SourceGit, Kind: core.KindCommitRecorded}, func(record store.Record) error {
		if !want[record.Event.NativeID] {
			return nil
		}
		var commit connectorgit.Commit
		if err := json.Unmarshal(record.Event.Payload, &commit); err != nil {
			return err
		}
		seen[record.Event.NativeID] = true
		for _, ref := range commit.IntentRefs {
			bound[record.Event.NativeID] = bound[record.Event.NativeID] || ref.Provider == "sdd"
		}
		return nil
	})
	if err != nil {
		return err
	}
	definitions, err := gates.LoadDir(filepath.Join(root, "gates"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for i := range lines {
		l := &lines[i]
		short := l.commit[:12]
		if !bound[l.commit] {
			l.state = checkUnbound
			if seen[l.commit] {
				l.reason = "the claim did not bind to a committed spec (see `proofbound sync git` output)"
			} else {
				l.reason = "commit not in the ledger; run `proofbound sync all`"
			}
			continue
		}
		var gate *gates.Definition
		for j := range definitions {
			d := &definitions[j]
			if d.ID == "ready-"+short && d.Rule == "intent-delivery-readiness" && d.ScopeCommit == l.commit {
				gate = d
			}
		}
		if gate == nil {
			l.state = checkNoReview
			l.reason = fmt.Sprintf("no readiness gate gates/ready-%s.yaml; a reviewer runs `proofbound review draft %s`", short, short)
			continue
		}
		result, err := gates.Evaluate(ctx, ledger, *gate)
		if err != nil {
			return err
		}
		if result.State == gates.StatePass {
			l.state = checkPass
		} else {
			l.state = checkBlocked
		}
		l.reason = result.Reason
		if l.reason == "" {
			l.reason = "gate state " + string(result.State)
		}
	}
	return nil
}

func writeCheckPlain(w io.Writer, headline string, lines []checkLine, drift string) error {
	var b strings.Builder
	b.WriteString(headline + "\n")
	for _, l := range lines {
		fmt.Fprintf(&b, "  %s %s %s  %s\n", l.commit[:12], l.claims, l.state, printableUnit(l.reason))
	}
	if drift != "" {
		b.WriteString("Drift:\n")
		for _, line := range strings.Split(strings.TrimRight(drift, "\n"), "\n") {
			b.WriteString("  " + line + "\n")
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func writeCheckMarkdown(w io.Writer, headline string, lines []checkLine, drift string) error {
	cell := mdCell
	var b strings.Builder
	b.WriteString("### " + headline + "\n\n")
	if len(lines) > 0 {
		b.WriteString("| Commit | Claims | State | Why |\n|---|---|---|---|\n")
		for _, l := range lines {
			fmt.Fprintf(&b, "| `%s` | `%s` | **%s** | %s |\n", l.commit[:12], cell(l.claims), l.state, cell(l.reason))
		}
	}
	if drift != "" {
		b.WriteString("\n<details><summary>Promise drift</summary>\n\n```\n" + strings.ReplaceAll(drift, "```", "'''") + "```\n</details>\n")
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// mdCell escapes untrusted text (commit messages, gate reasons, artifact fields) for one Markdown table
// cell: no pipe, newline or backtick can break the table or open a code span (CLI-INV-26, CLI-INV-28).
func mdCell(s string) string {
	return strings.NewReplacer("|", `\|`, "\n", " ", "`", "'").Replace(printableUnit(s))
}

// withoutSetupFiles drops the agent instruction files from code when they belong to the setup commit,
// asking setup only when code holds one (CLI-INV-83).
func withoutSetupFiles(code []string, setup func() bool) []string {
	agent := false
	for _, p := range code {
		agent = agent || agentInstructionPath(p)
	}
	if !agent || !setup() {
		return code
	}
	var kept []string
	for _, p := range code {
		if !agentInstructionPath(p) {
			kept = append(kept, p)
		}
	}
	return kept
}

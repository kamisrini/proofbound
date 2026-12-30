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
	"strings"
	"time"
)

// Off-limits paths (docs/plans/p19-off-limits-paths-spec.md, CLI-INV-210..): files no change may touch
// without a person's decision, listed once for the project and, when a spec wants more, in its folder.

const (
	offLimitsFile     = "off-limits.paths"
	offLimitsPath     = ".proofbound/" + offLimitsFile
	offLimitsAllowRel = "proofbound/off-limits-allow.json" // under `git rev-parse --git-path`
	offLimitsSchema   = "proofbound.off-limits-allow.v1"
	pathOffLimits     = "off-limits"
)

// offPattern is one pattern in force and the file that holds it.
type offPattern struct{ Pattern, File string }

// offLimits is what is off limits at a commit (§2).
type offLimits struct {
	Patterns []offPattern
	Invalid  string   // the list has a bad line: then everything is off limits
	Notices  []string // what a list no longer holds and no person removed
}

func (o offLimits) any() bool { return len(o.Patterns) > 0 || o.Invalid != "" }

// offLimitsExempt are the folders Proofbound's own reviews, warranties and specs are written in: never
// off limits, whatever a pattern says (§1).
func offLimitsExempt(p string) bool {
	for _, dir := range []string{".proofbound/", "gates/", "docs/verification/", "docs/warranties/", "openspec/", "specs/"} {
		if strings.HasPrefix(p, dir) {
			return true
		}
	}
	return false
}

// pattern is the pattern in force that matches p, without regard to letter case, or "".
func (o offLimits) pattern(p string) string {
	if offLimitsExempt(p) {
		return ""
	}
	lower := strings.ToLower(p)
	for _, pat := range o.Patterns {
		if areaMatch(strings.ToLower(pat.Pattern), lower) {
			return pat.Pattern
		}
	}
	return ""
}

// rule says why p is off limits, or "": the pattern, or that a list is invalid (then every file is).
func (o offLimits) rule(p string) string {
	if pat := o.pattern(p); pat != "" {
		return "off limits (" + pat + ")"
	}
	if o.Invalid != "" && !offLimitsExempt(p) {
		return "off limits (" + o.Invalid + ")"
	}
	return ""
}

// offLines reads a list line by line: the patterns of its valid lines, and why the file is invalid. A
// bad line never drops the others (CLI-INV-210).
func offLines(file string, raw []byte) (patterns []string, invalid string) {
	if _, err := parseArea(raw); err != nil {
		invalid = fmt.Sprintf("%s is invalid: %v", file, err)
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if ps, err := parseArea([]byte(line)); err == nil {
			patterns = append(patterns, ps...)
		}
	}
	return patterns, invalid
}

func (o *offLimits) add(file, pattern string) {
	for _, have := range o.Patterns {
		if have.Pattern == pattern {
			return
		}
	}
	o.Patterns = append(o.Patterns, offPattern{Pattern: pattern, File: file})
}

// merge adds what is in force at another revision.
func (o *offLimits) merge(b offLimits) {
	if o.Invalid == "" {
		o.Invalid = b.Invalid
	}
	for _, p := range b.Patterns {
		o.add(p.File, p.Pattern)
	}
	for _, n := range b.Notices {
		if !containsString(o.Notices, n) {
			o.Notices = append(o.Notices, n)
		}
	}
}

// offLimitsAt is what is off limits at rev for a change claiming names (§2). A pattern counts when the
// list at rev holds it, or when any earlier version held it and no person's own later commit wrote the
// list without it. So neither an agent's commit nor a merge ever removes one, whoever added it.
func offLimitsAt(ctx context.Context, root, rev string, names []string) offLimits {
	var o offLimits
	if rev = strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", "--end-of-options", rev+"^{commit}")); rev == "" {
		return o
	}
	files := append([]string{offLimitsPath}, specFileCandidates(ctx, root, rev, names, offLimitsFile)...)
	// One call for the usual case: no list was ever committed.
	if len(offLimitsHistory(ctx, root, rev, files...)) == 0 {
		return o
	}
	for _, f := range files {
		offLimitsFileAt(ctx, root, rev, f, &o)
	}
	return o
}

// offLimitsHistory is every commit at or before rev that changed files, newest first, each with whether
// it is a merge. The full history: git's default walk would skip a person's version a merge left out.
func offLimitsHistory(ctx context.Context, root, rev string, files ...string) []offCommit {
	var out []offCommit
	args := append([]string{"--literal-pathspecs", "log", "--full-history", "--topo-order", "--format=%H %P", "--end-of-options", rev, "--"}, files...)
	for _, line := range strings.Split(gitOutput(ctx, root, args...), "\n") {
		if f := strings.Fields(line); len(f) > 0 {
			out = append(out, offCommit{sha: f[0], merge: len(f) > 2})
		}
	}
	return out
}

type offCommit struct {
	sha   string
	merge bool
}

func offLimitsFileAt(ctx context.Context, root, rev, file string, o *offLimits) {
	commits := offLimitsHistory(ctx, root, rev, file)
	if len(commits) == 0 {
		return
	}
	read := func(sha string) (patterns []string, invalid string) {
		raw, err := gitBytes(ctx, root, "show", sha+":"+file)
		if err != nil {
			return nil, "" // deleted there
		}
		return offLines(file, raw)
	}
	now, invalid := read(rev)
	if o.Invalid == "" {
		o.Invalid = invalid
	}
	for _, p := range now {
		o.add(file, p)
	}
	type person struct {
		has    map[string]bool
		before map[string]bool
	}
	var people []person
	var dropped []string
	for _, c := range commits {
		patterns, bad := read(c.sha)
		// A pattern this version held is gone only when a person's later version lacks it.
		covered := false
		for _, p := range patterns {
			gone := false
			for _, who := range people {
				gone = gone || who.before[c.sha] && !who.has[p]
			}
			if !gone && !containsString(now, p) && !containsString(dropped, p) {
				dropped = append(dropped, p)
			}
		}
		for _, who := range people {
			covered = covered || who.before[c.sha]
		}
		isPerson := !c.merge && !offLimitsNotAPerson(ctx, root, rev, c.sha)
		if bad != "" && isPerson && !covered && o.Invalid == "" {
			o.Invalid = bad // a person's bad line is a person's to fix
		}
		if isPerson && !covered {
			who := person{has: map[string]bool{}, before: map[string]bool{}}
			for _, p := range patterns {
				who.has[p] = true
			}
			for _, b := range offLimitsHistory(ctx, root, c.sha, file) {
				if b.sha != c.sha {
					who.before[b.sha] = true
				}
			}
			people = append(people, who)
		}
	}
	for _, p := range dropped {
		o.add(file, p)
	}
	if len(dropped) > 0 {
		o.Notices = append(o.Notices, fmt.Sprintf("%s no longer lists %s, but no person's own commit removed it (last change: %s), so it stays off limits; to remove it, a person commits the list without it", file, strings.Join(dropped, " "), short(commits[0].sha, 12)))
	}
}

// offLimitsNotAPerson is the fast lane's rule for one commit (notAPersonCommit), checking only that
// commit's signature: it names a coding agent, or an ag- or fl- key declared at rev signed it.
func offLimitsNotAPerson(ctx context.Context, root, rev, c string) bool {
	if commitHasAgent(ctx, root, c) {
		return true
	}
	sigs, err := signaturesAt(ctx, root, rev, []string{"--no-walk", c})
	return err == nil && machineSigned(sigs, c) != ""
}

// needsClaim reports whether a commit may not change p without a claim: code (CLI-INV-33), or a file a
// project pattern puts off limits, docs included (§3). A bad line elsewhere in the list puts no other doc
// under a claim, and frees none a valid pattern covers.
func needsClaim(o offLimits, p string) bool { return !housekeepingPath(p) || o.pattern(p) != "" }

// claimList is the project's list as needsClaim reads it, read once and only when a path would
// otherwise be exempt.
func claimList(ctx context.Context, root, rev string) func(p string) bool {
	var o offLimits
	read := false
	return func(p string) bool {
		if !housekeepingPath(p) {
			return true
		}
		if offLimitsExempt(p) {
			return false
		}
		if !read {
			o, read = offLimitsAt(ctx, root, rev, nil), true
		}
		return needsClaim(o, p)
	}
}

// offLimitsListPath is a list file: the project's, or one in a spec's folder.
func offLimitsListPath(p string) bool {
	lower := strings.ToLower(p)
	if lower == offLimitsPath {
		return true
	}
	return strings.HasSuffix(lower, "/"+offLimitsFile) && (strings.HasPrefix(lower, "openspec/changes/") || strings.HasPrefix(lower, "specs/"))
}

// offLimitsNotInForce says, one line per list, that a list in the working tree is not the one at HEAD,
// so it is not in force (§4), and how to get git to take it when git ignores it.
func offLimitsNotInForce(ctx context.Context, root string, names []string) []string {
	var out []string
	for _, f := range append([]string{offLimitsPath}, specFileCandidates(ctx, root, "HEAD", names, offLimitsFile)...) {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(f)))
		if err != nil {
			continue
		}
		at, err := gitBytes(ctx, root, "show", "HEAD:"+f)
		if err == nil && bytes.Equal(bytes.ReplaceAll(at, []byte("\r\n"), []byte("\n")), bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n"))) {
			continue
		}
		line := f + " is not in force as it is now: only a committed list counts, so commit it"
		if exec.CommandContext(ctx, "git", "-C", root, "check-ignore", "-q", "--", f).Run() == nil {
			line = f + " is not in force: git ignores it. Add the line `!" + f + "` to .gitignore, then commit both"
		}
		out = append(out, line)
	}
	return out
}

func writeNotInForce(ctx context.Context, root string, names []string, w io.Writer) error {
	for _, l := range offLimitsNotInForce(ctx, root, names) {
		if _, err := fmt.Fprintln(w, "warning: "+printableUnit(l)); err != nil {
			return err
		}
	}
	return nil
}

// offLimitsAllow is a person's yes for the active task (`task allow --off-limits`, §4). It opens the
// Claude Code hook and nothing else.
type offLimitsAllow struct {
	Schema string       `json:"schema"`
	Task   string       `json:"task"`
	Allow  []quickWiden `json:"allow"`
}

// activeTaskID names the active task, so a yes given for one never serves another; "" with none.
func activeTaskID(ctx context.Context, root string) string {
	if q, err := readQuickTask(ctx, root); err == nil {
		return "quick:" + q.StartedAt + ":" + q.Name
	}
	if claim, err := currentTask(root); err == nil {
		return claim
	}
	return ""
}

func readOffLimitsAllow(ctx context.Context, root string) offLimitsAllow {
	none := offLimitsAllow{Schema: offLimitsSchema}
	id := activeTaskID(ctx, root)
	path := gitPathAbs(ctx, root, offLimitsAllowRel)
	if id == "" || path == "" {
		return none
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return none
	}
	var a offLimitsAllow
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&a) != nil || a.Schema != offLimitsSchema || a.Task != id {
		return none
	}
	for _, w := range a.Allow {
		if checkAreaPattern(w.Pattern) != nil {
			return none
		}
	}
	return a
}

// allowed is the person's pattern that opens p for the active task, or nil.
func (a offLimitsAllow) allowed(p string) *quickWiden {
	for i, w := range a.Allow {
		if areaMatch(strings.ToLower(w.Pattern), strings.ToLower(p)) {
			return &a.Allow[i]
		}
	}
	return nil
}

// clearOffLimitsAllow ends every yes: a task started or stopped.
func clearOffLimitsAllow(ctx context.Context, root string) error {
	path := gitPathAbs(ctx, root, offLimitsAllowRel)
	if path == "" {
		return nil
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// allowOffLimits is `task allow --off-limits <pattern>`.
func allowOffLimits(ctx context.Context, root, pattern string) (string, error) {
	// Claude Code sets this in every shell it runs: a yes is a person's to give (guidance; an agent that
	// clears the variable is still named by the review and by task check).
	if os.Getenv("CLAUDECODE") != "" {
		return "", errors.New("task: opening an off-limits file is a person's decision; run this yourself in your own terminal, not through the agent")
	}
	id := activeTaskID(ctx, root)
	if id == "" {
		return "", errors.New("task: no task is active; a yes for an off-limits file is given for one task")
	}
	if err := checkAreaPattern(pattern); err != nil {
		return "", fmt.Errorf("task: pattern %q %v", pattern, err)
	}
	a := readOffLimitsAllow(ctx, root)
	a.Task = id
	a.Allow = append(a.Allow, quickWiden{Pattern: pattern, At: quickNow().Format(time.RFC3339)})
	raw, err := json.MarshalIndent(a, "", "  ")
	if err != nil {
		return "", err
	}
	path := gitPathAbs(ctx, root, offLimitsAllowRel)
	if path == "" {
		return "", errors.New("task: cannot find the git directory")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, append(raw, '\n'), 0o644); err != nil {
		return "", err
	}
	return fmt.Sprintf("off-limits files matching %s may be edited until this task stops. A reviewer still decides every changed line in them.\n", pattern), nil
}

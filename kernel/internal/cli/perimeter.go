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
	"runtime"
	"sort"
	"strconv"
	"strings"
)

// The write-time perimeter (docs/plans/write-perimeter-spec.md, CLI-INV-69): a Claude Code PreToolUse
// hook that refuses an agent's Edit, Write, MultiEdit or NotebookEdit of a file outside the area the
// active task's spec declares. It is guidance at the moment of writing, not a trust boundary: the
// agent controls its own environment, and C10 still judges every committed line.

// hookStdin is where the Claude Code hooks read their JSON when set (tests); otherwise os.Stdin, read
// when the hook runs so a caller that swaps os.Stdin is honoured.
var hookStdin io.Reader

func hookInput() io.Reader {
	if hookStdin != nil {
		return hookStdin
	}
	return os.Stdin
}

type toolCall struct {
	Cwd       string `json:"cwd"`
	ToolName  string `json:"tool_name"`
	ToolInput struct {
		FilePath     string `json:"file_path"`
		NotebookPath string `json:"notebook_path"`
	} `json:"tool_input"`
}

// perimeterDecision says whether the call may proceed; when it may not, why, in words for the agent.
// Everything it cannot judge (no repository, no area declared, a path outside the repository, a tool
// that writes no file, no task in a repository `init` has not set up) is allowed: C10 judges the
// commit later. With no task in a set-up repository, a code edit is refused (CLI-INV-99).
func perimeterDecision(ctx context.Context, raw []byte) (bool, string) {
	var call toolCall
	if err := json.Unmarshal(raw, &call); err != nil {
		return true, ""
	}
	target := call.ToolInput.FilePath
	if call.ToolName == "NotebookEdit" {
		target = call.ToolInput.NotebookPath
	}
	switch call.ToolName {
	case "Edit", "Write", "MultiEdit", "NotebookEdit":
	default:
		return true, ""
	}
	// The guard on the agent's own work runs first, before every allow below (hook-guard spec §1.4).
	if why, refused := guardRefusal(ctx, call.Cwd, target); refused {
		return false, why
	}
	// The repository is the one holding the file, not the session's cwd (review F2): a session started
	// above the repository, or after a `cd`, must still be judged, and a nested repository by its own.
	root, rel, ok := fileRepo(ctx, call.Cwd, target)
	if !ok {
		return true, ""
	}
	// CLI-INV-190: a Quick Task's own scope, housekeeping included (p14-quick-task-spec.md §2).
	if q, qerr := readQuickTask(ctx, root); !errors.Is(qerr, errNoQuickTask) {
		if qerr != nil {
			return false, "proofbound: " + qerr.Error()
		}
		if trustConfigPath(rel) {
			return false, fmt.Sprintf("proofbound: %s is Proofbound's trust configuration. An agent may not change it while a task is active. Ask the person running the task to change it.", rel)
		}
		if sc := q.scope(rel); sc != pathInScope {
			why := "outside"
			if sc == pathExcluded {
				why = "excluded from"
			}
			return false, fmt.Sprintf("proofbound: %s is %s the scope of the quick task %q (%s). Do not edit it for this task. If the task truly needs it, stop and say which file and why; the person can widen the task with `proofbound task allow <pattern>`.", rel, why, q.Name, q.patternsText())
		}
		if rule := offLimitsAt(ctx, root, "HEAD", nil).rule(rel); rule != "" && readOffLimitsAllow(ctx, root).allowed(rel) == nil {
			return false, offLimitsRefusal(rel, rule)
		}
		return true, ""
	}
	if trustConfigPath(rel) {
		// CLI-INV-84: whatever the area says, and whatever the task file holds (fail closed).
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(taskFile))); !errors.Is(err, os.ErrNotExist) {
			return false, fmt.Sprintf("proofbound: %s is Proofbound's trust configuration (keys, waivers, declared tests, the agent reviewer, gates, the pull-request check). An agent may not change it while a task is active. Ask the person running the task to change it.", rel)
		}
		return true, ""
	}
	claim, err := currentTask(root)
	if err == nil && offLimitsListPath(rel) {
		return false, fmt.Sprintf("proofbound: %s says what is off limits. An agent may not change it while a task is active. Ask the person running the task to change it.", rel)
	}
	var names []string
	if err == nil {
		names = []string{strings.TrimPrefix(claim, "sdd:")}
	}
	limits := offLimitsAt(ctx, root, "HEAD", names)
	if !needsClaim(limits, rel) {
		return true, ""
	}
	if errors.Is(err, errNoTask) {
		// CLI-INV-99: no task, no code edit, in a repository `init` set up, unless the commit hook would
		// let the file through without a claim too (agent-native-intent-spec §1.1).
		if !initializedRepo(ctx, root) || ignoredPath(ctx, root, rel) || waivedPath(ctx, root, rel) {
			return true, ""
		}
		return false, "proofbound: no task is active. " + taskHint(root, "edit again")
	}
	if err != nil {
		// CLI-INV-34: a task file that is not one well-formed claim is an error, never no task.
		return false, "proofbound: " + err.Error()
	}
	if rule := limits.rule(rel); rule != "" {
		if readOffLimitsAllow(ctx, root).allowed(rel) != nil {
			return true, "" // a person's yes for this task (CLI-INV-214); the review still decides the lines
		}
		return false, offLimitsRefusal(rel, rule)
	}
	name := strings.TrimPrefix(claim, "sdd:")
	var files, patterns []string
	for _, dir := range specDirsAt(ctx, root, "HEAD", name) {
		file := dir + "/" + areaFileName
		data, err := gitBytes(ctx, root, "show", "HEAD:"+file)
		if err != nil {
			continue
		}
		ps, err := parseArea(data)
		if err != nil {
			// An invalid area allows nothing, as in C10 (fail closed).
			return false, fmt.Sprintf("proofbound: %s is invalid (%v), so no code edit for %s can be checked against its area. Ask the spec owner to fix it, or stop.", file, err, claim)
		}
		files = append(files, file)
		patterns = append(patterns, ps...)
	}
	if len(files) == 0 || inArea(patterns, rel) {
		return true, ""
	}
	return false, fmt.Sprintf("proofbound: %s is outside the area the spec for %s allows (%s: %s). Do not edit it for this task. If the change truly needs it, stop and ask the spec owner to widen %s and commit that first; otherwise the reviewer must accept or reject every line outside the area (control C10).",
		rel, claim, strings.Join(files, ", "), strings.Join(patterns, " "), areaFileName)
}

func offLimitsRefusal(rel, rule string) string {
	return fmt.Sprintf("proofbound: %s is %s: no change touches it without a person's decision. Do not edit it. If the task truly needs it, stop and say which file and why; only they can open it for this task, and every changed line in it is still named when the work is checked.", rel, rule)
}

// trustConfigPath is Proofbound's own trust configuration in a repository (CLI-INV-84), compared
// without regard to letter case: everything under .proofbound/ and gates/, and the pull-request check.
// A draft of promises is none (CLI-INV-248): git ignores it, and it counts only after a person's yes.
func trustConfigPath(rel string) bool {
	if agentDraftRE.MatchString(rel) {
		return false
	}
	lower := strings.ToLower(rel)
	return strings.HasPrefix(lower, ".proofbound/") || strings.HasPrefix(lower, "gates/") || lower == ".github/workflows/proofbound.yml"
}

// guardFiles hold the guard on an agent's own work: the hooks (and disableAllHooks) and the active
// task. While a task file exists, or in a repository `init` set up, an agent's file tool may not change
// them (docs/plans/hook-guard-spec.md, CLI-INV-99).
var guardFiles = []string{".claude/settings.json", ".claude/settings.local.json", taskFile}

// guardRefusal is the reason to refuse an edit of a guard file while a task file exists, whatever it
// holds (fail closed), at the root of one of the repositories below. The bases are the root of the
// repository holding the edited file, the root a guard-file path as given names, the session's cwd,
// Claude Code's project directory (CLAUDE_PROJECT_DIR: settings load from where the session started,
// while cwd follows a later cd; code review F1) and the roots holding those two. A path matches by
// name, without regard to letter case, as given or with symlinks resolved, or is the same file as an
// existing guard file, which also catches other names Windows has for one file (code review F2).
func guardRefusal(ctx context.Context, cwd, target string) (string, bool) {
	if target == "" {
		return "", false
	}
	if !filepath.IsAbs(target) {
		if !filepath.IsAbs(cwd) {
			return "", false
		}
		target = filepath.Join(cwd, target)
	}
	given := filepath.Clean(target)
	resolved := resolvePath(given)
	// resolvePath cannot follow a link whose target does not exist yet, and a Write through it creates
	// that target: follow such a chain by hand.
	for hops := 0; hops < 8; hops++ {
		dest, err := os.Readlink(resolved)
		if err != nil {
			break
		}
		if !filepath.IsAbs(dest) {
			dest = filepath.Join(filepath.Dir(resolved), dest)
		}
		resolved = resolvePath(dest)
	}
	top := func(dir string) string {
		return strings.TrimSpace(gitOutput(ctx, existingAncestor(dir), "rev-parse", "--show-toplevel"))
	}
	same := func(a, b string) bool {
		return a != "" && b != "" && strings.EqualFold(resolvePath(filepath.Clean(a)), resolvePath(filepath.Clean(b)))
	}
	var bases, repos []string
	add := func(dir string, repo bool) {
		if dir == "" || !filepath.IsAbs(dir) {
			return
		}
		bases = append(bases, dir)
		if repo {
			repos = append(repos, dir)
		}
	}
	add(top(resolved), true)
	for _, dir := range []string{cwd, os.Getenv("CLAUDE_PROJECT_DIR")} {
		if filepath.IsAbs(dir) {
			add(dir, false)
			add(top(dir), true)
		}
	}
	// nameBase is the folder p names as holding guard file g, or "".
	nameBase := func(p, g string) string {
		slashed := filepath.ToSlash(p)
		if runtime.GOOS == "windows" {
			slashed = windowsName(slashed)
		}
		if len(slashed) <= len(g) || slashed[len(slashed)-len(g)-1] != '/' || !strings.EqualFold(slashed[len(slashed)-len(g):], g) {
			return ""
		}
		return filepath.FromSlash(slashed[:len(slashed)-len(g)-1])
	}
	for _, p := range []string{given, resolved} {
		for _, g := range guardFiles {
			if b := nameBase(p, g); b != "" {
				if t := top(b); same(b, t) {
					add(t, true)
				}
			}
		}
	}
	info, statErr := os.Stat(given)
	hit := ""
	for _, g := range guardFiles {
		for _, b := range bases {
			if same(nameBase(given, g), b) || same(nameBase(resolved, g), b) {
				hit = g
			} else if statErr == nil {
				if gi, err := os.Stat(filepath.Join(b, filepath.FromSlash(g))); err == nil && os.SameFile(info, gi) {
					hit = g
				}
			}
			if hit != "" {
				break
			}
		}
		if hit != "" {
			break
		}
	}
	// CLI-INV-190: the Quick Task's state file, wherever its git directory is, is never an agent's to
	// write, whether or not a task is active.
	// A path inside a git directory has no work tree, so the repositories above cannot name it: ask git
	// from the path itself, which works inside .git and .git/worktrees/<name>/ (code review H1).
	gitRepos := append([]string{}, repos...)
	for _, p := range []string{resolved, given} {
		if d := existingAncestor(p); d != "" && strings.TrimSpace(gitOutput(ctx, d, "rev-parse", "--is-inside-git-dir")) == "true" {
			gitRepos = append(gitRepos, d)
		}
	}
	for _, repo := range gitRepos {
		if q := quickTaskPath(ctx, repo); same(given, q) || same(resolved, q) {
			return "proofbound: " + q + " holds the quick task, and an agent's file tool may not write it. Ask the person running the task (`proofbound task start`, `task allow`, `task stop`).", true
		}
		if a := gitPathAbs(ctx, repo, offLimitsAllowRel); same(given, a) || same(resolved, a) {
			return "proofbound: " + a + " holds what a person allowed for this task, and an agent's file tool may not write it. Ask the person running the task.", true
		}
		// P16 §8: while a repository has a solo lock, its files and this clone's record of lock add
		// change only through `proofbound lock add`, whether or not a task is active.
		if why := soloLockGuard(ctx, repo, given, resolved); why != "" {
			return why, true
		}
		_, qerr := readQuickTask(ctx, repo)
		if errors.Is(qerr, errNoQuickTask) {
			continue
		}
		// While a Quick Task is active: the git directory's ignore rules (task check reads them) and the
		// user's own Claude Code settings, where `task instructions` puts the hook (review M1, M3).
		guarded := []string{gitPathAbs(ctx, repo, "info/exclude"), gitPathAbs(ctx, repo, "info/attributes"), gitPathAbs(ctx, repo, "config")}
		if wt := gitPathAbs(ctx, repo, "config.worktree"); wt != "" {
			guarded = append(guarded, wt)
		}
		if home, err := os.UserHomeDir(); err == nil {
			guarded = append(guarded, filepath.Join(home, ".claude", "settings.json"))
		}
		if dir := os.Getenv("CLAUDE_CONFIG_DIR"); filepath.IsAbs(dir) {
			guarded = append(guarded, filepath.Join(dir, "settings.json"))
		}
		for _, g := range guarded {
			if g != "" && (same(given, g) || same(resolved, g)) {
				return "proofbound: " + g + " holds the guard on this agent's work while a quick task is active (its ignore rules or its hooks). An agent may not change it. Ask the person running the task to change it.", true
			}
		}
	}
	if hit == "" {
		return "", false
	}
	for _, repo := range repos {
		if q, err := readQuickTask(ctx, repo); !errors.Is(err, errNoQuickTask) {
			name := "(unreadable)"
			if err == nil {
				name = strconv.Quote(q.Name)
			}
			return fmt.Sprintf("proofbound: %s holds the guard on this agent's work (the hooks, or the active quick task %s). An agent may not change it while a task is active. Ask the person running the task to change it.", hit, name), true
		}
	}
	for _, repo := range repos {
		raw, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(taskFile)))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		claim := "(unreadable)"
		if err == nil {
			if first := strings.TrimSpace(strings.SplitN(string(raw), "\n", 2)[0]); first != "" {
				claim = first
			}
		}
		return fmt.Sprintf("proofbound: %s holds the guard on this agent's work (the hooks, or the active task %s). An agent may not change it while a task is active. Ask the person running the task to change it.", hit, claim), true
	}
	// CLI-INV-99: in a repository `init` set up, the guard holds with no task too (agent-native-intent
	// spec §1.2); a base that is not set up keeps the rule above.
	for _, repo := range repos {
		if !initializedRepo(ctx, repo) {
			continue
		}
		if hit == taskFile {
			return "proofbound: " + taskFile + " holds the active task, and an agent's file tool may not write it. Run `proofbound task start <change>` (it checks the spec folder).", true
		}
		return "proofbound: " + hit + " holds this agent's hooks. Edit this file yourself in an editor; an agent's file tool may not.", true
	}
	return "", false
}

// initializedRepo reports whether `init` set root up: its profile is committed at HEAD (CLI-INV-99).
func initializedRepo(ctx context.Context, root string) bool {
	return strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", "HEAD:"+profilePath)) != ""
}

// ignoredPath reports whether git ignores rel (never a tracked file), counted only while no
// .gitignore at any depth is added, changed or untracked (git's clean filter, so line endings
// core.autocrlf rewrites do not count), so an agent's own uncommitted ignore rule opens nothing; a
// global excludes file never counts, nor does a name holding a pathspec pattern character
// (CLI-INV-99, code review F2, F3).
func ignoredPath(ctx context.Context, root, rel string) bool {
	status := exec.CommandContext(ctx, "git", "-C", root, "status", "--porcelain", "-uall", "--", ":(glob)**/.gitignore")
	status.Env = repositoryGitEnv()
	out, err := status.Output()
	if err != nil || len(bytes.TrimSpace(out)) > 0 {
		return false
	}
	// check-ignore reads its paths as pathspecs and supports no literal magic: a name holding a
	// pattern character is never exempted (fail closed).
	if strings.ContainsAny(rel, "*?[\\:") {
		return false
	}
	cmd := exec.CommandContext(ctx, "git", "-C", root, "-c", "core.excludesFile=", "check-ignore", "-q", "--", rel)
	cmd.Env = repositoryGitEnv()
	return cmd.Run() == nil
}

// waivedPath reports whether waivers at HEAD cover rel today for the configured author, as the
// commit-msg hook matches them (stagedWaived). The message's co-authors, unknown here, could only
// narrow that; the commit is judged again by the hook and by `check` (CLI-INV-99).
func waivedPath(ctx context.Context, root, rel string) bool {
	uses, _ := stagedWaived(ctx, root, "", []string{rel})
	return len(uses) > 0
}

// taskHint says which task to start (CLI-INV-100): the changes `task start` accepts, minus the
// archive, read from the working tree, named only when the name is one `task start` takes. again is
// what to do after starting it ("edit again", "commit again").
func taskHint(root, again string) string {
	seen := map[string]bool{}
	var names []string
	for _, dir := range []string{"openspec/changes", "specs"} {
		entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(dir)))
		if err != nil {
			continue
		}
		for _, e := range entries {
			n := e.Name()
			if (dir == "openspec/changes" && n == "archive") || !taskNameRE.MatchString(n) || seen[n] {
				continue
			}
			if info, err := os.Stat(filepath.Join(root, filepath.FromSlash(dir), n)); err == nil && info.IsDir() {
				seen[n] = true
				names = append(names, n)
			}
		}
	}
	sort.Strings(names)
	switch {
	case len(names) == 1:
		return fmt.Sprintf("Run `proofbound task start %s`, then %s; commits that change code then claim it for you.", names[0], again)
	case len(names) > 1:
		shown := names
		more := ""
		if len(shown) > 5 {
			shown, more = shown[:5], fmt.Sprintf(" (+%d more)", len(names)-5)
		}
		return fmt.Sprintf("Changes with a spec: %s%s. Ask the person which change this work is for, then run `proofbound task start <name>`, then %s.", strings.Join(shown, ", "), more, again)
	}
	return "No change has a spec yet. Ask the person to run `proofbound promise \"<what must be true>\"` in their own terminal, or write the spec first (openspec/changes/<name>/ or specs/<name>/), then `proofbound task start <name>`, then " + again + "."
}

// windowsName drops what Win32 ignores at the end of a name: an alternate data stream (`:$DATA`) and
// trailing dots and spaces, so `settings.json.` or `settings.json::$DATA` names settings.json.
func windowsName(slashed string) string {
	dir, name := "", slashed
	if i := strings.LastIndex(slashed, "/"); i >= 0 {
		dir, name = slashed[:i+1], slashed[i+1:]
	}
	if i := strings.Index(name, ":"); i >= 0 {
		name = name[:i]
	}
	return dir + strings.TrimRight(name, ". ")
}

// resolvePath follows symlinks through the nearest existing ancestor and appends the rest, so a link
// cannot place a file, even in a directory not created yet, outside the comparison (review F6).
func resolvePath(p string) string {
	p = filepath.Clean(p)
	rest := ""
	for dir := p; ; dir = filepath.Dir(dir) {
		if r, err := filepath.EvalSymlinks(dir); err == nil {
			return filepath.Join(r, rest)
		}
		if parent := filepath.Dir(dir); parent == dir {
			return p
		}
		rest = filepath.Join(filepath.Base(dir), rest)
	}
}

// existingAncestor is p, or its nearest ancestor that exists as a directory.
func existingAncestor(p string) string {
	for dir := p; ; dir = filepath.Dir(dir) {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir
		}
		if filepath.Dir(dir) == dir {
			return dir
		}
	}
}

// runPerimeterHook is `proofbound hook pre-tool-use`. It always exits 0 and refuses with Claude
// Code's PreToolUse JSON on stdout (permissionDecision "deny"), never with exit 2: exit 2 is also what
// an older proofbound returns for an unknown command and what a crash returns, and either must not
// block every edit (review F1). The installed command adds `|| true` for the same reason.
func runPerimeterHook(ctx context.Context, stdout io.Writer) int {
	raw, err := io.ReadAll(io.LimitReader(hookInput(), 1<<20))
	if err != nil {
		return 0
	}
	ok, why := perimeterDecision(ctx, raw)
	if ok {
		return 0
	}
	out, err := json.Marshal(map[string]any{"hookSpecificOutput": map[string]string{"hookEventName": "PreToolUse", "permissionDecision": "deny", "permissionDecisionReason": why}})
	if err == nil {
		_, _ = fmt.Fprintln(stdout, string(out))
	}
	return 0
}

// claudeSettingsPath holds the agent hook: housekeeping (no claim needed) and listed by C6.
const claudeSettingsPath = ".claude/settings.json"

// claudeSettings is the .claude/settings.json `init` writes when there is none: the PreToolUse
// perimeter hook and the PostToolUse hook that records each edit (CLI-INV-70).
const claudeSettings = `{
  "hooks": {
    "PreToolUse": [
      {
        "matcher": "Edit|Write|MultiEdit|NotebookEdit",
        "hooks": [ { "type": "command", "command": "proofbound hook pre-tool-use || true" } ]
      }
    ],
    "PostToolUse": [
      {
        "matcher": "Edit|Write|MultiEdit",
        "hooks": [ { "type": "command", "command": "proofbound hook post-tool-use || true" } ]
      }
    ]
  }
}
`

// writeClaudeSettings writes .claude/settings.json, or, when one exists without the hook, says how to
// add it (init never edits a file it did not create).
func writeClaudeSettings(output io.Writer, root string) error {
	path := filepath.Join(root, ".claude", "settings.json")
	existing, err := os.ReadFile(path)
	if err == nil {
		// Each hook is checked on its own, so a file an older init wrote says what to add (provenance
		// spec §1.5, review F2).
		var missing []string
		if !strings.Contains(string(existing), "proofbound hook pre-tool-use") {
			missing = append(missing, `"PreToolUse": [ { "matcher": "Edit|Write|MultiEdit|NotebookEdit", "hooks": [ { "type": "command", "command": "proofbound hook pre-tool-use || true" } ] } ]`)
		}
		if !strings.Contains(string(existing), "proofbound hook post-tool-use") {
			missing = append(missing, `"PostToolUse": [ { "matcher": "Edit|Write|MultiEdit", "hooks": [ { "type": "command", "command": "proofbound hook post-tool-use || true" } ] } ]`)
		}
		if len(missing) == 0 {
			_, err = fmt.Fprintf(output, "exists %s\n", path)
			return err
		}
		_, err = fmt.Fprintf(output, "exists %s without a Proofbound hook; add each entry below to the array of the same name inside its \"hooks\" object (append to the array when it already exists; never add a second key of the same name):\n  %s\n", path, strings.Join(missing, ",\n  "))
		return err
	}
	return writeNew(output, root, ".claude/settings.json", claudeSettings, 0o644)
}

// soloLockGuard refuses a path under a repository's solo-lock folder or its record (P16 §8), while
// the repository has a solo lock; "" otherwise.
func soloLockGuard(ctx context.Context, repo string, paths ...string) string {
	work := filepath.Join(repo, filepath.FromSlash(soloLockDir))
	record, _ := soloRecordDir(ctx, repo, "")
	has := false
	for _, d := range []string{work, record} {
		if ents, err := os.ReadDir(d); err == nil && len(ents) > 0 {
			has = true
		}
	}
	if !has {
		return ""
	}
	under := func(p, dir string) bool {
		if dir == "" {
			return false
		}
		// Case-folded, as same() is, for case-insensitive file systems (code round L5).
		d, q := strings.ToLower(resolvePath(filepath.Clean(dir))), strings.ToLower(resolvePath(filepath.Clean(p)))
		rel, err := filepath.Rel(d, q)
		return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	}
	for _, p := range paths {
		for _, d := range []string{work, record} {
			if under(p, d) {
				return "proofbound: " + p + " is part of a solo lock; a solo lock's files change only through `proofbound lock add` (ask the person who made the lock)."
			}
		}
	}
	return ""
}

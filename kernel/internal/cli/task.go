package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/kamisrini/proofbound/kernel/internal/connector/git/gitcmd"
	"github.com/kamisrini/proofbound/kernel/internal/connector/intent/sdd"
)

// Agent-native intent binding (CLI-INV-34..36, CI-mvp-agent-intent-…): an agent names the change it is
// working on once, with `proofbound task start <change>`, and the git hooks `init` installs stamp the
// claim on every commit that changes code. Nothing here is a trust boundary — an agent controls its own
// hooks — so the pull-request check (CLI-INV-33) stays the place where an unclaimed code commit fails.

const taskFile = ".proofbound/task"

// sddClaimRE is the git connector's claim grammar (connector.go sddValueRE, git INV-31).
var sddClaimRE = regexp.MustCompile(`^sdd:[a-z0-9][a-z0-9-]{1,99}$`)

var (
	taskNameRE   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
	trailerRE    = regexp.MustCompile(`^([A-Za-z0-9-]+): (.+)$`) // the kernel's trailer grammar (gitcmd)
	errNoTask    = errors.New("no task")
	errHookBlock = errors.New("commit refused")
)

func parseTask(args []string) (sub, name string, ok bool) {
	ta, ok := parseTaskArgs(args)
	return ta.sub, ta.name, ok
}

// taskArgs is a parsed `task` command. promises and slice are set only by
// `task start <change> --promises <ids> --as <slice>` (CLI-INV-106, promise-unit-spec.md §3).
type taskArgs struct {
	sub, name, promises, slice string
	// A Quick Task (p14-quick-task-spec.md §1.1): set by --allow, --not or --observe.
	allow, not []string
	observe    bool
	quick      bool
	pattern    string // `task allow [--off-limits] <pattern>`
	offLimits  bool
	check      taskCheckArgs // `task check`
}

func parseTaskArgs(args []string) (taskArgs, bool) {
	if ta, ok, handled := parseQuickTaskArgs(args); handled {
		return ta, ok
	}
	switch {
	case len(args) == 1 && args[0] == "task":
		return taskArgs{sub: "show"}, true
	case len(args) == 2 && args[0] == "task" && args[1] == "stop":
		return taskArgs{sub: "stop"}, true
	case len(args) == 3 && args[0] == "task" && args[1] == "start" && args[2] != "":
		return taskArgs{sub: "start", name: args[2]}, true
	case len(args) == 7 && args[0] == "task" && args[1] == "start" && args[2] != "":
		ta := taskArgs{sub: "start", name: args[2]}
		for i := 3; i < 7; i += 2 {
			switch {
			case args[i] == "--promises" && ta.promises == "" && args[i+1] != "":
				ta.promises = args[i+1]
			case args[i] == "--as" && ta.slice == "" && args[i+1] != "":
				ta.slice = args[i+1]
			default:
				return taskArgs{}, false
			}
		}
		return ta, true
	}
	return taskArgs{}, false
}

// startSlice writes (or checks) <change folder>/promises/<slice>.txt for `task start <change>
// --promises <ids> --as <slice>` and returns the slice's change name. Every id must be a promise the
// change's spec declares (checked here for Spec Kit; the sdd connector checks every kit).
func startSlice(root, change, list, slice string, output io.Writer) (string, error) {
	if !sdd.ValidSliceName(slice) {
		return "", fmt.Errorf("task: %q is not a slice name (lower-case letters, digits and single hyphens, for example us1)", slice)
	}
	if strings.Contains(change, sdd.SliceSep) {
		return "", fmt.Errorf("task: %q is not a change: \"--\" names a promise slice; give the change's own folder name", change)
	}
	if claim := "sdd:" + change + sdd.SliceSep + slice; !sddClaimRE.MatchString(claim) {
		return "", fmt.Errorf("task: the claim %q would not bind (a claim is lower-case letters, digits and hyphens, at most 100 after sdd:); use a shorter --as name", claim)
	}
	dir := changeDir(root, change)
	if dir == "" {
		return "", fmt.Errorf("task: no change %q: write the spec first (openspec/changes/%s/ or specs/%s/), then start the task", change, change, change)
	}
	var ids []string
	for _, raw := range strings.Split(list, ",") {
		if id := strings.TrimSpace(raw); id != "" {
			ids = append(ids, id)
		}
	}
	content := "# Promises this piece of work delivers; written by `proofbound task start`. One id per line.\n" + strings.Join(ids, "\n") + "\n"
	want, cause := sdd.ParsePromiseList(content)
	if cause != "" {
		return "", fmt.Errorf("task: --promises %q: %s (give promise ids such as FR-001,FR-002)", list, cause)
	}
	if spec, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(dir), "spec.md")); err == nil && strings.HasPrefix(dir, "specs/") {
		have, _ := sdd.SpecKitPromiseIDs(string(spec))
		known := map[string]bool{}
		for _, id := range have {
			known[id] = true
		}
		for _, id := range want {
			if !known[id] {
				return "", fmt.Errorf("task: %s/spec.md declares no promise %s (it declares %s)", dir, strings.TrimPrefix(id, "O-"), strings.Join(trimO(have), ", "))
			}
		}
	}
	rel := dir + "/" + sdd.PromisesDir + "/" + slice + ".txt"
	path := filepath.Join(root, filepath.FromSlash(rel))
	if existing, err := os.ReadFile(path); err == nil {
		got, c := sdd.ParsePromiseList(string(existing))
		if c != "" || strings.Join(sortedCopy(got), ",") != strings.Join(sortedCopy(want), ",") {
			return "", fmt.Errorf("task: %s already lists other promises; edit it, or choose another --as name", rel)
		}
	} else {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			return "", err
		}
		noun := "promises"
		if len(want) == 1 {
			noun = "promise"
		}
		if _, err := fmt.Fprintf(output, "wrote %s (%d %s): commit it before the code, for example `git add %s && git commit -m \"promises: %s\"`\n", rel, len(want), noun, rel, slice); err != nil {
			return "", err
		}
	}
	return change + sdd.SliceSep + slice, nil
}

func trimO(ids []string) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = strings.TrimPrefix(id, "O-")
	}
	return out
}

func sortedCopy(in []string) []string {
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}

// changeDir is the working-tree folder of change name (a slice resolves to its change's folder), or "".
func changeDir(root, name string) string {
	if c, _, ok := sdd.SplitSlice(name); ok {
		name = c
	}
	for _, dir := range []string{"openspec/changes/" + name, "specs/" + name, "openspec/changes/archive/" + name} {
		if info, err := os.Stat(filepath.Join(root, filepath.FromSlash(dir))); err == nil && info.IsDir() {
			return dir
		}
	}
	return ""
}

// unparsedPromises names the promise-shaped lines a Spec Kit change's spec.md has that Proofbound
// does not read, so `task start` refuses before any work starts (promise-unit-spec.md §2).
func unparsedPromises(root, name string) error {
	dir := changeDir(root, name)
	if !strings.HasPrefix(dir, "specs/") {
		return nil
	}
	spec, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(dir), "spec.md"))
	if err != nil {
		return nil
	}
	lines := sdd.SpecKitUnparsed(string(spec))
	if len(lines) == 0 {
		return nil
	}
	nums := make([]string, len(lines))
	for i, n := range lines {
		nums[i] = fmt.Sprint(n)
	}
	return fmt.Errorf("task: %s/spec.md line %s looks like a promise but is not one Proofbound can read; write it as `- **FR-001**: The system MUST …` (an optional label goes inside the bold: `**FR-020 (R1)**`), then start the task", dir, strings.Join(nums, ", "))
}

// parseHook accepts `hook commit-msg <file>` and `hook prepare-commit-msg <file> [<source> [<sha>]]`,
// the arguments git passes to those hooks.
func parseHook(args []string) (hook, file, source string, ok bool) {
	if len(args) == 2 && args[0] == "hook" && args[1] == "pre-tool-use" {
		return args[1], "", "", true // Claude Code's PreToolUse hook (CLI-INV-69); its input is stdin
	}
	if len(args) == 2 && args[0] == "hook" && args[1] == "post-tool-use" {
		return args[1], "", "", true // Claude Code's PostToolUse hook (CLI-INV-70); its input is stdin
	}
	if len(args) < 3 || args[0] != "hook" || args[2] == "" {
		return "", "", "", false
	}
	switch {
	case args[1] == "commit-msg" && len(args) == 3:
		return args[1], args[2], "", true
	case args[1] == "prepare-commit-msg" && len(args) <= 5:
		if len(args) >= 4 {
			source = args[3]
		}
		return args[1], args[2], source, true
	}
	return "", "", "", false
}

func runTask(root, sub, name string, output io.Writer) error {
	return runTaskArgs(root, taskArgs{sub: sub, name: name}, output)
}

func runTaskArgs(root string, ta taskArgs, output io.Writer) error {
	return runTaskCtx(context.Background(), root, ta, output)
}

// runTaskCtx runs every `task` command: the spec task (CLI-INV-34..36) and the Quick Task with its
// report (p14-quick-task-spec.md, CLI-INV-188..193).
func runTaskCtx(ctx context.Context, root string, ta taskArgs, output io.Writer) error {
	sub, name := ta.sub, ta.name
	// A yes for an off-limits file ends with its task (p19 spec §4).
	if sub == "start" || sub == "stop" {
		if err := clearOffLimitsAllow(ctx, root); err != nil {
			return err
		}
	}
	path := filepath.Join(root, filepath.FromSlash(taskFile))
	switch {
	case sub == "start" && ta.quick:
		return startQuickTask(ctx, root, ta, output)
	case sub == "allow" && ta.offLimits:
		text, err := allowOffLimits(ctx, root, ta.pattern)
		if err == nil {
			_, err = io.WriteString(output, text)
		}
		return err
	case sub == "allow":
		return allowQuickTask(ctx, root, ta.pattern, output)
	case sub == "instructions":
		return taskInstructions(ctx, root, output)
	case sub == "check":
		return runTaskCheck(ctx, root, ta.check, output)
	case sub == "stop":
		if stopped, err := stopQuickTask(ctx, root, output); stopped || err != nil {
			return err
		}
	case sub == "show":
		switch q, err := readQuickTask(ctx, root); {
		case err == nil:
			return showQuickTask(q, output)
		case !errors.Is(err, errNoQuickTask):
			return err
		}
	case sub == "start":
		switch _, err := readQuickTask(ctx, root); {
		case err == nil:
			return errors.New("task: a quick task is active; run `proofbound task stop` first")
		case !errors.Is(err, errNoQuickTask):
			return err
		}
	}
	switch sub {
	case "start":
		if !taskNameRE.MatchString(name) {
			return fmt.Errorf("task: %q is not a change name (the folder name under openspec/changes/ or specs/)", name)
		}
		// Named before anything is written (a slice list included), so nothing is left behind.
		if err := unparsedPromises(root, name); err != nil {
			return err
		}
		if ta.promises != "" {
			slice, err := startSlice(root, name, ta.promises, ta.slice, output)
			if err != nil {
				return err
			}
			name = slice
		}
		if _, _, ok := sdd.SplitSlice(name); !ok && strings.Contains(name, sdd.SliceSep) {
			return fmt.Errorf("task: %q: \"--\" is reserved for promise slices (<change>--<slice>, the slice in lower-case letters, digits and single hyphens)", name)
		}
		if c, slice, ok := sdd.SplitSlice(name); ok && !changeExists(root, name) {
			return fmt.Errorf("task: no slice %q of change %q: list its promises first (proofbound task start %s --promises FR-001,FR-002 --as %s)", slice, c, c, slice)
		}
		if !changeExists(root, name) {
			return fmt.Errorf("task: no change %q: write the spec first (openspec/changes/%s/ or specs/%s/), then start the task", name, name, name)
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte("sdd:"+name+"\n"), 0o644); err != nil {
			return err
		}
		_, err := fmt.Fprintf(output, "task sdd:%s: commits that change code now end with `Intent: sdd:%s`; `proofbound task stop` when done\n", name, name)
		if err != nil {
			return err
		}
		if line := offUnsaid(ctx, root, name); line != "" {
			if _, err := fmt.Fprintln(output, line); err != nil {
				return err
			}
		}
		for _, line := range fromSaid(ctx, root, "HEAD", []string{name}) {
			if _, err := fmt.Fprintln(output, line); err != nil {
				return err
			}
		}
		return writeNotInForce(ctx, root, []string{name}, output)
	case "stop":
		// Say what it did (CLI-INV-140): which task stopped, that none was active, or that a malformed
		// task file (never "no task", CLI-INV-34) was removed.
		// A path that cannot be read is an error and nothing is removed; only well-read contents that
		// are not one sdd:<change> count as malformed.
		if _, err := os.ReadFile(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		claim, readErr := currentTask(root)
		if errors.Is(readErr, errNoTask) {
			_, err := fmt.Fprintln(output, "no task to stop")
			return err
		}
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if readErr != nil {
			_, err := fmt.Fprintln(output, "stopped task (the task file was not a valid sdd:<change>)")
			return err
		}
		_, err := fmt.Fprintf(output, "stopped task %s\n", claim)
		return err
	default:
		claim, err := currentTask(root)
		if errors.Is(err, errNoTask) {
			_, err = fmt.Fprintln(output, "no task")
			return err
		}
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(output, "task %s\n", claim)
		return err
	}
}

func changeExists(root, name string) bool {
	if c, slice, ok := sdd.SplitSlice(name); ok {
		dir := changeDir(root, c)
		if dir == "" {
			return false
		}
		info, err := os.Stat(filepath.Join(root, filepath.FromSlash(dir), sdd.PromisesDir, slice+".txt"))
		return err == nil && info.Mode().IsRegular()
	}
	for _, dir := range []string{"openspec/changes/" + name, "openspec/changes/archive/" + name, "specs/" + name} {
		if info, err := os.Stat(filepath.Join(root, filepath.FromSlash(dir))); err == nil && info.IsDir() {
			return true
		}
	}
	return false
}

// currentTask is the active claim (`sdd:<name>`), or errNoTask. A task file that does not hold exactly
// one well-formed claim is an error, never silently ignored.
func currentTask(root string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(taskFile)))
	if errors.Is(err, os.ErrNotExist) {
		return "", errNoTask
	}
	if err != nil {
		return "", err
	}
	claim := strings.TrimSpace(string(raw))
	name, ok := strings.CutPrefix(claim, "sdd:")
	if !ok || !taskNameRE.MatchString(name) {
		return "", fmt.Errorf("task: %s holds %q, not sdd:<change>; run `proofbound task start <change>` or `proofbound task stop`", taskFile, claim)
	}
	return claim, nil
}

// stagedCode is every staged path (index against HEAD, or against the empty tree before the first
// commit) that housekeepingPath does not exempt.
func stagedCode(ctx context.Context, root string) ([]string, error) {
	raw, err := stagedDiff(ctx, root)
	if err != nil {
		return nil, err
	}
	var code []string
	needs := claimList(ctx, root, "HEAD") // an off-limits doc needs a claim too (CLI-INV-213)
	for _, p := range strings.Split(string(raw), "\x00") {
		if p != "" && needs(p) {
			code = append(code, p)
		}
	}
	// The setup commit may carry the agent instruction files init writes (CLI-INV-83).
	return withoutSetupFiles(code, func() bool {
		added, err := stagedDiff(ctx, root, "--diff-filter=A", "--", profilePath)
		return err == nil && strings.Trim(string(added), "\x00") != "" && !profileHistory(ctx, root, "HEAD")
	}), nil
}

// stagedDiff lists the staged paths (index against HEAD, or against the empty tree before the first
// commit), NUL-separated; extra holds more `git diff` options and, after "--", paths.
func stagedDiff(ctx context.Context, root string, extra ...string) ([]byte, error) {
	args := []string{"-C", root, "diff", "--cached", "--name-only", "--no-renames", "-z"}
	var paths []string
	for i, a := range extra {
		if a == "--" {
			paths = extra[i:]
			break
		}
		args = append(args, a)
	}
	if gitOutput(ctx, root, "rev-parse", "--verify", "-q", "HEAD") == "" {
		args = append(args, "4b825dc642cb6eb9a060e54bf8d69288fbee4904") // the empty tree
	}
	args = append(args, paths...)
	cmd := exec.CommandContext(ctx, "git", args...)
	// git runs hooks with GIT_INDEX_FILE naming the index it is about to commit (a temporary one for
	// `commit -a` and `commit <path>`); dropping it, as repositoryGitEnv does, reads the wrong index.
	cmd.Env = repositoryGitEnv()
	if index := os.Getenv("GIT_INDEX_FILE"); index != "" {
		cmd.Env = append(cmd.Env, "GIT_INDEX_FILE="+index)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	raw, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("hook: cannot list staged paths: %s", strings.TrimSpace(stderr.String()))
	}
	return raw, nil
}

func inMerge(ctx context.Context, root string) bool {
	path := strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--git-path", "MERGE_HEAD"))
	if path == "" {
		return false
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	_, err := os.Stat(path)
	return err == nil
}

// runHook is the body of both hooks `init` installs (CLI-INV-35, CLI-INV-36).
//   - prepare-commit-msg: with an active task, a message that claims nothing, and staged code, it adds
//     `Intent: sdd:<name>` to the message's final trailer block. Housekeeping-only commits (reviews,
//     keys, specs, docs) are never stamped, so a reviewer working beside an active task does not claim it.
//   - commit-msg: refuses a malformed claim, and a commit that stages code but claims no spec. Merges
//     pass (the pull-request check judges a merge by its own combined diff).
func runHook(ctx context.Context, root, hook, file, source string, output io.Writer) error {
	raw, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	msg := string(raw)
	names, malformed := claimLines(msg)
	if hook == "prepare-commit-msg" {
		if len(names)+len(malformed) > 0 || source == "merge" || source == "squash" || inMerge(ctx, root) {
			return nil
		}
		claim, err := currentTask(root)
		if errors.Is(err, errNoTask) {
			return nil
		}
		if err != nil {
			return err
		}
		code, err := stagedCode(ctx, root)
		if err != nil || len(code) == 0 {
			return err
		}
		return os.WriteFile(file, []byte(withTrailer(msg, "Intent: "+claim)), 0o644)
	}
	if len(malformed) > 0 {
		fmt.Fprintf(output, "proofbound: malformed claim %s; write exactly `Intent: sdd:<change>` as the message's last line\n", strings.Join(malformed, ", "))
		return errHookBlock
	}
	if inMerge(ctx, root) {
		return nil
	}
	if len(names) > 0 {
		// The kernel binds only claims in the message's final trailer block; refuse one it would skip,
		// so the commit does not read as claimed here and UNBOUND in the pull-request check.
		if bound := gitcmd.IntentTrailers(uncommented(msg)); len(bound) == 0 {
			fmt.Fprintf(output, "proofbound: the claim is not in the message's final trailer block; put `Intent: sdd:<change>` on the last line, after a blank line\n")
			return errHookBlock
		}
		return nil
	}
	code, err := stagedCode(ctx, root)
	if err != nil {
		return err
	}
	if len(code) == 0 {
		return nil
	}
	uses, notes := stagedWaived(ctx, root, uncommented(msg), code)
	if len(uses) > 0 {
		fmt.Fprintf(output, "proofbound: no spec claimed; %s\n", waivedReason(uses))
		return nil
	}
	shown := code
	if len(shown) > 3 {
		shown = shown[:3]
	}
	fmt.Fprintf(output, "proofbound: this commit changes code (%s) but claims no spec.\n  %s\n  Specs, docs, gates, review records and other Markdown need no claim; a coding agent's instructions (CLAUDE.md, AGENTS.md, .claude/) do.\n", strings.Join(shown, ", "), taskHint(root, "commit again"))
	for _, n := range notes {
		fmt.Fprintf(output, "  %s\n", n)
	}
	if strings.Contains(strings.Join(notes, " "), "waives only commits signed") {
		fmt.Fprintf(output, "  Run `proofbound keys git-sign` so your commits are signed with your declared key, then commit again.\n")
	}
	return errHookBlock
}

// withTrailer adds line to msg's final trailer block in the kernel's grammar (a last paragraph of
// `Key: value` lines after a blank line), or starts one. Trailing comment lines (`#`, as git's editor
// template writes them) stay after it, so git's cleanup leaves the trailer last.
func withTrailer(msg, line string) string {
	lines := strings.Split(strings.TrimRight(msg, "\n"), "\n")
	end := len(lines)
	for end > 0 && (strings.HasPrefix(lines[end-1], "#") || strings.TrimSpace(lines[end-1]) == "") {
		end--
	}
	body, tail := lines[:end], lines[end:]
	start := len(body)
	for start > 0 && trailerRE.MatchString(body[start-1]) {
		start--
	}
	var out []string
	if len(body) == 0 {
		// The editor flow: leave line 1 for the subject and a blank line before the trailer.
		out = []string{"", "", line}
	} else if start < len(body) && start > 0 && body[start-1] == "" && start > 1 {
		out = append(append(out, body...), line)
	} else {
		out = append(append(out, body...), "", line)
	}
	if len(body) == 0 && len(tail) > 0 {
		return strings.Join(append(out, trimLeadingBlank(tail)...), "\n") + "\n"
	}
	if len(tail) > 0 {
		out = append(append(out, ""), trimLeadingBlank(tail)...)
	}
	return strings.Join(out, "\n") + "\n"
}

// uncommented drops `#` comment lines, as git's default cleanup does after the commit-msg hook runs.
func uncommented(msg string) string {
	var kept []string
	for _, line := range strings.Split(msg, "\n") {
		if !strings.HasPrefix(line, "#") {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n")
}

func trimLeadingBlank(lines []string) []string {
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	return lines
}

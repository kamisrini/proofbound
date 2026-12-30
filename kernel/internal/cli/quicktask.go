package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// The Quick Task (docs/plans/p14-quick-task-spec.md §1, CLI-INV-188..190): a task with no spec, named
// with the paths it may touch, kept under the git directory so `git status` never shows it. It is a
// working aid for one person, never evidence: nothing here reads or writes the record.

const (
	quickTaskRel    = "proofbound/quick-task.json" // under `git rev-parse --git-path`
	quickTaskSchema = "proofbound.quick-task.v1"
	quickNameMax    = 200
)

// quickTask is the state file's shape (§1.2).
type quickTask struct {
	Schema    string       `json:"schema"`
	Name      string       `json:"name"`
	Allow     []string     `json:"allow"`
	Not       []string     `json:"not"`
	Observe   bool         `json:"observe"`
	Base      string       `json:"base"`
	StartedAt string       `json:"started_at"`
	Widened   []quickWiden `json:"widened"`
	// GitRulesSHA256 digests the git directory's own rules at start: info/exclude, info/attributes
	// and the filter configuration (spec r1 H2, code review M3).
	GitRulesSHA256 string `json:"git_rules_sha256"`
}

type quickWiden struct {
	Pattern string `json:"pattern"`
	At      string `json:"at"`
}

// quickTaskPath is the state file of root's working tree (per worktree), "" when git cannot say.
func quickTaskPath(ctx context.Context, root string) string {
	return gitPathAbs(ctx, root, quickTaskRel)
}

// errNoQuickTask: no Quick Task is active.
var errNoQuickTask = errors.New("no quick task")

// readQuickTask is the active Quick Task, errNoQuickTask, or an error naming why the file is not one.
func readQuickTask(ctx context.Context, root string) (quickTask, error) {
	path := quickTaskPath(ctx, root)
	if path == "" {
		return quickTask{}, errors.New("task: cannot find the git directory")
	}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return quickTask{}, errNoQuickTask
	}
	if err != nil {
		return quickTask{}, err
	}
	var q quickTask
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&q); err != nil {
		return q, fmt.Errorf("task: %s is not a quick task (%v); run `proofbound task stop`", path, err)
	}
	if why := q.problem(); why != "" {
		return q, fmt.Errorf("task: %s is not a quick task (%s); run `proofbound task stop`", path, why)
	}
	return q, nil
}

// problem is "" when q is in §1.2's grammar.
func (q quickTask) problem() string {
	switch {
	case q.Schema != quickTaskSchema:
		return "schema must be " + quickTaskSchema
	case quickNameProblem(q.Name) != "":
		return "name " + quickNameProblem(q.Name)
	case q.Observe && len(q.Allow) > 0:
		return "observe with allow patterns"
	case !q.Observe && len(q.Allow) == 0:
		return "no allow pattern and not observe"
	case !shaRE.MatchString(q.Base):
		return "base is not a full commit id"
	case !sha256HexRE.MatchString(q.GitRulesSHA256):
		return "git_rules_sha256 is not a sha256"
	}
	if _, err := time.Parse(time.RFC3339, q.StartedAt); err != nil {
		return "started_at is not RFC 3339"
	}
	for _, p := range append(append([]string{}, q.Allow...), q.Not...) {
		if err := checkAreaPattern(p); err != nil {
			return fmt.Sprintf("pattern %q %v", p, err)
		}
	}
	for _, w := range q.Widened {
		if _, err := time.Parse(time.RFC3339, w.At); err != nil || checkAreaPattern(w.Pattern) != nil {
			return "a widening is not a pattern with a time"
		}
	}
	return ""
}

var (
	shaRE       = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`) // SHA-1 or SHA-256 objects (code review M5)
	sha256HexRE = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// quickNameProblem is "" for a name §1.1 accepts.
func quickNameProblem(name string) string {
	switch {
	case name == "" || utf8.RuneCountInString(name) > quickNameMax:
		return fmt.Sprintf("must be 1..%d characters", quickNameMax)
	case !utf8.ValidString(name):
		return "is not UTF-8"
	case strings.HasPrefix(name, "-"):
		return "may not start with -"
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return "holds a control character"
		}
	}
	return ""
}

// scope says whether p is in, outside or excluded from the Quick Task's scope (§1.1).
func (q quickTask) scope(p string) string {
	if inArea(q.Not, p) {
		return pathExcluded
	}
	if q.Observe || inArea(q.Allow, p) {
		return pathInScope
	}
	return pathOutside
}

const (
	pathInScope  = "in"
	pathOutside  = "outside"
	pathExcluded = "excluded"
)

// patternsText is the scope in words: "lib/dates/** except lib/dates/legacy/**".
func (q quickTask) patternsText() string {
	s := strings.Join(q.Allow, ", ")
	if q.Observe {
		s = "observe: nothing is outside scope"
	}
	if len(q.Not) > 0 {
		s += " except " + strings.Join(q.Not, ", ")
	}
	return s
}

func writeQuickTask(ctx context.Context, root string, q quickTask) error {
	path := quickTaskPath(ctx, root)
	if path == "" {
		return errors.New("task: cannot find the git directory")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(q, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// quickNow is the clock (a variable so tests can fix it).
var quickNow = func() time.Time { return time.Now().UTC() }

// startQuickTask is `task start "<what>" --allow … | --observe [--not …]` (§1.1–1.4, CLI-INV-188, 189).
func startQuickTask(ctx context.Context, root string, ta taskArgs, output io.Writer) error {
	if why := quickNameProblem(ta.name); why != "" {
		return fmt.Errorf("task: the task name %s", why)
	}
	for _, p := range append(append([]string{}, ta.allow...), ta.not...) {
		if err := checkAreaPattern(p); err != nil {
			return fmt.Errorf("task: pattern %q %v", p, err)
		}
	}
	if initializedRepo(ctx, root) {
		return errors.New("task: this repository uses Proofbound's full setup, where commits need a spec claim; start a spec task (proofbound task start <change>). task check works with it")
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(taskFile))); !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("task: a spec task is active (%s); run `proofbound task stop` first", taskFile)
	}
	switch _, err := readQuickTask(ctx, root); {
	case err == nil:
		return errors.New("task: a quick task is active; run `proofbound task stop` first")
	case !errors.Is(err, errNoQuickTask):
		return err
	}
	base := strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", "HEAD^{commit}"))
	if base == "" {
		base = emptyTreeOf(ctx, root)
	}
	q := quickTask{Schema: quickTaskSchema, Name: ta.name, Allow: ta.allow, Not: ta.not, Observe: ta.observe, Base: base, StartedAt: quickNow().Format(time.RFC3339), Widened: []quickWiden{}, GitRulesSHA256: gitRulesDigest(ctx, root)}
	if q.Allow == nil {
		q.Allow = []string{}
	}
	if q.Not == nil {
		q.Not = []string{}
	}
	if err := writeQuickTask(ctx, root, q); err != nil {
		return err
	}
	verb := "change only " + q.patternsText()
	if q.Observe {
		verb = q.patternsText()
	}
	_, err := fmt.Fprintf(output, "quick task %q (base %s): %s\nrun `proofbound task check` before you commit; `proofbound task instructions` for a paragraph to give your agent\n", q.Name, baseText(q.Base), verb)
	if err != nil {
		return err
	}
	return writeNotInForce(ctx, root, nil, output)
}

// The empty tree stands for "no commit yet" as a base, in SHA-1 and SHA-256 repositories.
const emptyTreeSHA256 = "6ef19b41225c5369f1c104d45d8d85efa9b057b53b14b4b9b939dd74decc5321"

func isEmptyTree(base string) bool { return base == emptyTree || base == emptyTreeSHA256 }

// emptyTreeOf is the repository's empty tree id (its object format decides which).
func emptyTreeOf(ctx context.Context, root string) string {
	if strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--show-object-format")) == "sha256" {
		return emptyTreeSHA256
	}
	return emptyTree
}

func baseText(base string) string {
	if isEmptyTree(base) {
		return "no commit yet"
	}
	return short(base, 12)
}

// allowQuickTask is `task allow <pattern>` (§1.5).
func allowQuickTask(ctx context.Context, root, pattern string, output io.Writer) error {
	q, err := readQuickTask(ctx, root)
	if errors.Is(err, errNoQuickTask) {
		if _, serr := currentTask(root); serr == nil {
			return errors.New("task: a spec task's scope is its scope.paths: widen the change's scope.paths and commit it")
		}
		return errors.New("task: no quick task is active; start one with `proofbound task start \"<what>\" --allow <pattern>`")
	}
	if err != nil {
		return err
	}
	if q.Observe {
		return errors.New("task: this quick task observes, so nothing is outside scope already")
	}
	if err := checkAreaPattern(pattern); err != nil {
		return fmt.Errorf("task: pattern %q %v", pattern, err)
	}
	for _, p := range q.Allow {
		if p == pattern {
			_, err := fmt.Fprintf(output, "quick task %q already allows %s\n", q.Name, pattern)
			return err
		}
	}
	at := quickNow().Format(time.RFC3339)
	q.Allow = append(q.Allow, pattern)
	q.Widened = append(q.Widened, quickWiden{Pattern: pattern, At: at})
	if err := writeQuickTask(ctx, root, q); err != nil {
		return err
	}
	_, err = fmt.Fprintf(output, "quick task %q now also allows %s (widened %s)\n", q.Name, pattern, at)
	return err
}

// showQuickTask prints the active Quick Task for `task` (§1.3).
func showQuickTask(q quickTask, output io.Writer) error {
	if _, err := fmt.Fprintf(output, "quick task %q\n  base     %s\n  started  %s\n", q.Name, baseText(q.Base), q.StartedAt); err != nil {
		return err
	}
	if q.Observe {
		if _, err := fmt.Fprintln(output, "  observe  nothing is outside scope"); err != nil {
			return err
		}
	} else if _, err := fmt.Fprintf(output, "  allow    %s\n", strings.Join(q.Allow, " ")); err != nil {
		return err
	}
	if len(q.Not) > 0 {
		if _, err := fmt.Fprintf(output, "  not      %s\n", strings.Join(q.Not, " ")); err != nil {
			return err
		}
	}
	for _, w := range q.Widened {
		if _, err := fmt.Fprintf(output, "  widened  %s at %s\n", w.Pattern, w.At); err != nil {
			return err
		}
	}
	return nil
}

// stopQuickTask removes the state file, naming the task, or saying it was not a valid one (§1.2).
func stopQuickTask(ctx context.Context, root string, output io.Writer) (bool, error) {
	path := quickTaskPath(ctx, root)
	if path == "" {
		return false, nil
	}
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	q, readErr := readQuickTask(ctx, root)
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return true, err
	}
	if readErr != nil {
		_, err := fmt.Fprintln(output, "stopped quick task (its file was not a valid quick task)")
		return true, err
	}
	_, err := fmt.Fprintf(output, "stopped quick task %q\n", q.Name)
	return true, err
}

// taskInstructions is `task instructions` (§1.6): a paragraph for the agent, and the Claude Code hook.
func taskInstructions(ctx context.Context, root string, output io.Writer) error {
	var allow, not string
	var names []string
	q, err := readQuickTask(ctx, root)
	switch {
	case err == nil:
		allow, not = strings.Join(q.Allow, ", "), strings.Join(q.Not, ", ")
		if q.Observe {
			allow = "any path"
		}
	case errors.Is(err, errNoQuickTask):
		claim, serr := currentTask(root)
		if serr != nil {
			return errors.New("task: no task is active; start one with `proofbound task start \"<what>\" --allow <pattern>`")
		}
		names = []string{strings.TrimPrefix(claim, "sdd:")}
		head := strings.TrimSpace(gitOutput(ctx, root, "rev-parse", "--verify", "--quiet", "HEAD^{commit}"))
		patterns, _, _, invalid := areaPatternsAt(ctx, root, head, []string{strings.TrimPrefix(claim, "sdd:")})
		if invalid != "" {
			return fmt.Errorf("task: %s", invalid)
		}
		allow = strings.Join(patterns, ", ")
		if allow == "" {
			allow = "any path (the change declares no scope.paths)"
		}
	default:
		return err
	}
	for _, p := range offLimitsAt(ctx, root, "HEAD", names).Patterns {
		if not != "" {
			not += ", "
		}
		not += p.Pattern
	}
	text := "Change only these paths: " + allow + "."
	if not != "" {
		text += " Do not change: " + not + "."
	}
	text += " If the task needs a change anywhere else, stop and say which file and why, instead of changing it."
	_, err = fmt.Fprintf(output, "For your agent (paste into its prompt or rules file):\n\n  %s\n\nFor Claude Code, this hook refuses edits outside those paths. Add it to the \"hooks\" object of\n~/.claude/settings.json (your own settings, so the repository is not changed):\n\n  \"PreToolUse\": [ { \"matcher\": \"Edit|Write|MultiEdit|NotebookEdit\", \"hooks\": [ { \"type\": \"command\", \"command\": \"proofbound hook pre-tool-use || true\" } ] } ]\n", text)
	return err
}

// parseQuickTaskArgs parses the P14 forms of `task` (§1.1, §3). handled is false for every other form,
// which parseTaskArgs then parses as before, so `task start <change>` keeps its exact grammar.
func parseQuickTaskArgs(args []string) (ta taskArgs, ok, handled bool) {
	if len(args) < 2 || args[0] != "task" {
		return ta, false, false
	}
	switch args[1] {
	case "allow":
		if argAt(args, 2) == "--off-limits" {
			return taskArgs{sub: "allow", offLimits: true, pattern: argAt(args, 3)}, len(args) == 4 && args[3] != "" && !strings.HasPrefix(args[3], "-"), true
		}
		return taskArgs{sub: "allow", pattern: argAt(args, 2)}, len(args) == 3 && args[2] != "", true
	case "instructions":
		return taskArgs{sub: "instructions"}, len(args) == 2, true
	case "check":
		ta = taskArgs{sub: "check"}
		rest := args[2:]
		for i := 0; i < len(rest); i++ {
			switch rest[i] {
			case "--json":
				if ta.check.asJSON {
					return ta, false, true
				}
				ta.check.asJSON = true
			case "--strict":
				if ta.check.strict {
					return ta, false, true
				}
				ta.check.strict = true
			case "--base":
				if ta.check.base != "" || i+1 >= len(rest) || rest[i+1] == "" || strings.HasPrefix(rest[i+1], "-") {
					return ta, false, true
				}
				ta.check.base = rest[i+1]
				i++
			case "--tests":
				if ta.check.notice.command != "" || i+1 >= len(rest) || strings.TrimSpace(rest[i+1]) == "" || strings.HasPrefix(rest[i+1], "-") || strings.ContainsAny(rest[i+1], "\n\r\x00") {
					return ta, false, true
				}
				ta.check.notice.command = rest[i+1]
				i++
			case "--tests-from-repo":
				if ta.check.notice.fromRepo {
					return ta, false, true
				}
				ta.check.notice.fromRepo = true
			case "--max-minutes":
				n, err := strconv.Atoi(argAt(rest, i+1))
				if ta.check.notice.maxMinutes != 0 || err != nil || n < 1 || n > noticeMaxMinutes {
					return ta, false, true
				}
				ta.check.notice.maxMinutes = n
				i++
			default:
				return ta, false, true
			}
		}
		n := ta.check.notice
		if n.command != "" && n.fromRepo || n.maxMinutes != 0 && !n.wanted() {
			return ta, false, true // one test source; --max-minutes only with one
		}
		return ta, true, true
	case "start":
	default:
		return ta, false, false
	}
	quick := false
	for _, a := range args[3:] {
		if a == "--allow" || a == "--not" || a == "--observe" {
			quick = true
		}
	}
	if !quick || len(args) < 4 || args[2] == "" || strings.HasPrefix(args[2], "-") {
		return ta, false, quick
	}
	ta = taskArgs{sub: "start", name: args[2], quick: true}
	rest := args[3:]
	for i := 0; i < len(rest); i++ {
		switch rest[i] {
		case "--observe":
			if ta.observe {
				return ta, false, true
			}
			ta.observe = true
		case "--allow", "--not":
			if i+1 >= len(rest) || rest[i+1] == "" || strings.HasPrefix(rest[i+1], "--") {
				return ta, false, true
			}
			if rest[i] == "--allow" {
				ta.allow = append(ta.allow, rest[i+1])
			} else {
				ta.not = append(ta.not, rest[i+1])
			}
			i++
		default:
			return ta, false, true // --promises, --as or anything else does not mix with a Quick Task
		}
	}
	if ta.observe == (len(ta.allow) > 0) {
		return ta, false, true // exactly one of --observe and --allow
	}
	return ta, true, true
}

func argAt(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return ""
}

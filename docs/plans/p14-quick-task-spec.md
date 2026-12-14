# Spec: Quick Task and Scope Report (P14)

**Status:** draft 2, 2026-12-14.
- **Round 1** (non-author) returned NEEDS_WORK: 3 HIGH, 7 MED and 6 LOW. Every HIGH and MED finding is
  folded in here (marked "r1"), as are LOWs L1, L2, L3, L5 and L6. L4 (excerpts of untracked secrets)
  is recorded in `DEF-P14-SPEC-LOWS-001`.
- **Code round** (non-author) returned NEEDS_WORK: 1 HIGH, 5 MED and 8 LOW. Every HIGH and MED finding
  is fixed and folded in here (marked "cr"), as are LOWs L1–L5 and L8. L6 (case-insensitive file
  systems) and L7 (a stronger snapshot calibration) are recorded in `DEF-P14-CODE-LOWS-001`.
Decision: `VD-p14-solo-path-2026-12-14`. Intent: `CI-solo-path-3zvmci` (implements
`BR-solo-path-r7qibj` O-1). DoD: [ROADMAP.md](../../ROADMAP.md) "P14 — Quick Task and Scope Report".
**Contract rows (proposed):** CLI-INV-188..193 in [the CLI spec](../../kernel/internal/cli/SPEC.md).

**Builds on:**
- the declared change area: the `scope.paths` grammar, `areaMatch` and `pathHunks` in
  `kernel/internal/cli/area.go` ([change-area-spec.md](change-area-spec.md), CLI-INV-52..55);
- the write-time perimeter: the PreToolUse hook in `kernel/internal/cli/perimeter.go`
  ([write-perimeter-spec.md](write-perimeter-spec.md), CLI-INV-69, CLI-INV-99);
- agent-native intent: `task start <change>`, `.proofbound/task` and the git hooks
  ([agent-native-intent-spec.md](agent-native-intent-spec.md), CLI-INV-34..36, CLI-INV-140).

## 0. The problem and the boundary

"The agent edited files I never asked it to" is the most common complaint about coding agents.
Proofbound already answers it, at review, for a claimed commit in a repository with the full setup.
P14 gives the same answer to one person in any git repository, before they commit.

**What P14 is not:**
- **Not evidence.** Nothing here writes to the record, reads a database, mints a verdict or a key, or
  changes what `check`, review, seal or a warranty accepts.
- **Not a trust boundary.** An agent controls its own environment, so the fence is guidance. The
  report is computed from git and the working tree, which is why it needs no agent's cooperation.
- **Not a judge of intent.** "Scope is what you declared. Proofbound cannot know what you meant."

## 1. Quick Task

### 1.1 Commands

```
proofbound task start "<what>" --allow <pattern> [--allow <pattern>…] [--not <pattern>…]
proofbound task start "<what>" --observe [--not <pattern>…]
proofbound task allow <pattern>          # widen the scope of the active Quick Task
proofbound task                          # show the active task (Quick Task or spec task)
proofbound task instructions             # a paragraph to paste into an agent's prompt or rules file
proofbound task stop
```

- **Which `task start` is which.** A `task start` with at least one `--allow`, `--not` or
  `--observe` starts a Quick Task. Without them, `task start <change>` (with or without
  `--promises … --as …`) is the spec task, unchanged. `--observe` and `--allow` together are a usage
  error, and so is mixing either with `--promises` or `--as`.
- **The name** is free text: 1..200 characters, valid UTF-8, no control character, not starting with
  `-`. It is shown, never parsed.
- **Patterns** use the `scope.paths` grammar (`checkAreaPattern`, `areaMatch`): `*` within one
  segment, `**` as a whole segment, a trailing `/` for everything under a directory, relative to the
  repository root. An invalid pattern refuses the start and names the pattern and the reason.
- **A path is in scope** when it matches an `--allow` pattern (or any path, under `--observe`) and
  matches no `--not` pattern. A path matching a `--not` pattern is **excluded**: outside scope, and
  marked as excluded.
- **No init, spec, keys or database.** Only git is needed.

### 1.2 State

- The Quick Task lives in **`<git dir>/proofbound/quick-task.json`**, at the absolute path
  `git rev-parse --path-format=absolute --git-path proofbound/quick-task.json` (r1 L2). That path is per working tree (a linked
  worktree has its own) and never appears in `git status`.
- It holds, as JSON (`schema: proofbound.quick-task.v1`): the name, the allow and not patterns, the
  observe flag, the base commit (the full SHA of `HEAD` at start, or the empty tree in a repository
  with no commit yet), the start time, each widening as `{pattern, at}`, and the sha256 of the git
  directory's own rules at start (`git_rules_sha256`: `info/exclude`, `info/attributes` and every
  `filter.*` and `core.attributesFile` setting; r1 H2, cr M3). The base is a full object id, SHA-1 or
  SHA-256, and a repository with no commit records its own format's empty tree (cr M5). All times are
  UTC RFC 3339.
- A file that cannot be parsed, or holds a field out of this grammar, is an error for every command
  except `task stop`, which removes it and says so (as CLI-INV-140 does for `.proofbound/task`).
  It is never silently ignored. The hook refuses every edit while the file is malformed, failing
  closed as CLI-INV-34 does (r1 L2).
- **Quoting.** An unquoted `--allow lib/**` may be expanded by the shell into several words. A
  positional word after the name is a usage error, and the usage text quotes every pattern (r1 L3).

### 1.3 One task at a time

- A Quick Task cannot start while one is active (`task stop` first), or while `.proofbound/task`
  exists.
- A spec task cannot start while a Quick Task is active. This is the only change to the spec-based
  `task start`. Its message says to run `task stop` first.
- `task stop` stops whichever task is active and names it.
- `task` shows whichever is active, with the Quick Task's patterns, base, start time and widenings.

### 1.4 Repositories with the full setup

In a repository `init` set up (its profile committed at `HEAD`, `initializedRepo`), `task start`
with Quick Task flags is refused:

`this repository uses Proofbound's full setup, where commits need a spec claim; start a spec task (proofbound task start <change>). task check works with it.`

The commit hook would refuse the Quick Task's commits anyway, and the full setup's area is
`scope.paths`.

### 1.5 Widening

`task allow <pattern>` adds an allow pattern to the active Quick Task with the time. In observe
mode it is refused, because everything is already in scope. During a spec task it is refused with:
"widen the change's scope.paths and commit it". It never removes or narrows a pattern. To narrow,
stop and start again.

### 1.6 What start prints

```
quick task "fix date parsing" (base 4f2a9c1): change only lib/dates/** except lib/dates/legacy/**
run `proofbound task check` before you commit; `proofbound task instructions` for a paragraph to give your agent
```

`task instructions` prints, for the active task (Quick Task or spec task):
- one paragraph for the agent: "Change only these paths: … Do not change: … If the task needs a
  change anywhere else, stop and say which file and why, instead of changing it.";
- for Claude Code, the hook entry that refuses such edits (the PreToolUse entry `init` writes),
  with a note that it can go in the user's own `~/.claude/settings.json`, so the repository is left
  untouched.

## 2. The fence (perimeter hook)

**Order (r1 M2):** the guard (`guardRefusal`), then `fileRepo`, then the Quick Task rule below, then
the existing rules unchanged. While a Quick Task is active in the file's repository:
- an Edit, Write, MultiEdit or NotebookEdit of a path outside the Quick Task's scope is refused, and
  the reason names the path, the task and its patterns, and says to stop and ask instead;
- **no housekeeping exemption.** Docs and Markdown are judged like any file, because a person who
  declared paths meant them;
- a trust-configuration path (`trustConfigPath`: `.proofbound/`, `gates/`, the pull-request check) is
  refused even when `--allow` or `--observe` covers it (r1 M2);
- an active Quick Task counts as "a task is active" for the guard on `.claude/settings.json` and
  `.claude/settings.local.json` (r1 M2);
- **the guard also covers, compared by absolute path:** the Quick Task's own state file, whether or
  not a task is active (r1 M1, including a linked worktree's `<common>/worktrees/<name>/` path); and,
  while a Quick Task is active, the git directory's `info/exclude`, `info/attributes`, `config` and
  `config.worktree` (r1 H2, cr M3) and the user's own `~/.claude/settings.json` and
  `$CLAUDE_CONFIG_DIR/settings.json`, where `task instructions` puts the hook (r1 M3). A path inside a
  git directory has no work tree, so its repository is found by asking git from the path itself;
  that holds when the session's working directory is outside the repository (cr H1).

With no Quick Task active, the hook behaves exactly as today. The hook stays optional.

## 3. Scope Report: `proofbound task check`

```
proofbound task check [--json] [--strict] [--base <rev>]
```

### 3.1 What it compares

- **The base.**
  - For a Quick Task, its recorded base. `--base` is refused.
  - For a spec task, `--base <rev>` when given, else the merge-base of `HEAD` with the default
    branch (`defaultBranch`: origin/HEAD, origin/main, origin/master), else refused with "no
    default branch to take the base from; pass --base <rev>".
  - With no task active, refused with how to start one.
- **The current state.** A snapshot tree of the working tree, built in a temporary directory:
  - **the index** is a byte copy of the real one (`GIT_INDEX_FILE` when set, as in a git hook, else
    `--git-path index`), so its stat cache keeps `add` fast (r1 H1: 17 s seeded from `HEAD` against
    0.05 s copied on this repository). Only when there is no index is it seeded with `read-tree HEAD`;
  - **objects** go to a temporary object directory (`GIT_OBJECT_DIRECTORY`), with the repository's
    own as `GIT_ALTERNATE_OBJECT_DIRECTORIES` (r1 H3). **Nothing is written to the repository**;
  - the variables are set on each child process explicitly, because the repository's git helpers
    drop every `GIT_*` variable (r1 H3);
  - `git -c core.excludesFile= add -A` then `git write-tree`. A global excludes file is never read
    (r1 H2), as `ignoredPath` already does, nor a global attributes file (cr M3);
  - the copied index keeps the real index's modification time, so an entry git would re-read as
    "racily clean" is re-read in the copy too (a same-size edit just after the last index write is
    not missed; found as a test flake in the P15 round, `TestTaskCheckRacyClean`);
  - every snapshot command runs with `core.splitIndex=false` and `core.fsmonitor=false` and
    `GIT_OPTIONAL_LOCKS=0`, so no shared index file is written into `.git` (cr M2). Every other git
    command `task check` runs on the repository that could refresh the index, such as `status`,
    runs with `--no-optional-locks` (cr M1);
  - an untracked folder that holds a repository of its own is left out of the add (git cannot add one
    with no commit) and listed in the submodule group as "a folder with a repository of its own: its
    files are not in this report" (cr M4);
  - the repository's own clean filters still run, as they do for `git add`. A Git LFS clean filter may
    write its object into `.git/lfs/objects`: that is the one write outside the temporary directory,
    and it is git's own cache.

  The snapshot covers commits made since the base, staged and unstaged edits, deletions, and
  untracked files the repository's own ignore rules do not ignore. The real index, the working tree
  and the object store are never written, and `git status` does not change.
- **Ignore rules (r1 H2).** What git ignores is not in the snapshot, so the rules themselves are
  always shown:
  - every changed `.gitignore` or `.gitattributes` is listed in its own group with its hunks,
    whatever its scope (housekeeping or not);
  - for a Quick Task, a change to the git directory's own rules since start (`git_rules_sha256`) is
    listed as `.git/info`, outside scope, with the note that what they hide is not in the report.
- **Submodules and nested repositories (r1 M7).** A gitlink change is listed in its own group as
  "the commit this submodule points at changed". A submodule or nested repository with uncommitted
  work (from `git status --porcelain=v2`) is listed with "uncommitted changes inside this submodule
  are not in this report". Each is counted by the scope of its path.
- **Empty repository (r1 M6).** With the empty tree as base, every commit counts
  (`rev-list --count HEAD`) and the base counts as an ancestor.
- **The diff** is base against snapshot, with rename detection (`-M`). The report says how many
  commits lie between the base and `HEAD`. When the base is not an ancestor of `HEAD`, it adds:
  "the base is not an ancestor of HEAD (rebased or reset?); compared with it anyway".

### 3.2 Scope of each change

- A **modified, added or type-changed** path is in scope when the path is in scope.
- A **deleted** path is in scope when the path is in scope.
- A **renamed** path is in scope only when both its old and its new path are in scope. Otherwise it
  is outside, named as `old → new`. Moving a file from outside scope is a change outside scope.
- **Spec task:** the scope is the claimed change's `scope.paths` **at the base and at `HEAD`**, read
  with `areaPatternsAt`. A path is outside when either declared version excludes it, as C10 judges a
  whole change against every version it saw (r1 M4). When the two differ, a note names both.
  Housekeeping paths (`housekeepingPath`) are in scope, as they are for the perimeter and C10. A
  change with no `scope.paths` at either is reported in observe mode with the line "<change> declares
  no scope.paths: nothing is outside scope". An invalid `scope.paths` refuses the report with its
  reason, never an empty or full scope. Every commit in merge-base..HEAD is judged against this
  change's scope, including commits that claim another change: that is intended, because the report
  is about the working tree, not about per-commit claims (r1 L5).
- **Diff options (r1 M5):** every diff runs with `-c core.quotePath=false`, `-M` (git's default rename
  limit: above it, a rename reads as a deletion plus an addition, and both are listed), `--no-ext-diff`,
  `--no-textconv`, `--ignore-submodules=none` and `--no-color`. Statuses come from `--raw -z` (the
  modes tell a gitlink apart), counts from `--numstat -z` of the old and new paths together, and hunks
  from `-U0` of the old and new paths together. So a rename with an edit shows its edited lines, not
  a whole-file addition.

### 3.3 Output, in this order

1. A header line: the task (quoted name or `sdd:<change>`), the base (12 characters), the commits
   since the base, and the patterns.
2. A summary line (cr L3):
   `<n> files, <l> lines changed     in scope: <a> files, <b> lines     OUTSIDE SCOPE: <c> files, <d> lines`
   where lines are added plus removed. A binary file counts as a file, not as lines.
3. **outside scope.** Each file in path order: its status, its line ranges (`hunkLines` of a `-U0`
   diff, as the area control lists them), and one excerpt per hunk (the first changed line,
   trimmed to 80 characters). Excluded paths are marked `(excluded)`. Deletions read
   `file deleted`, renames `<old> → <new>`, binary files `binary` (cr L3). Inside a hunk every line is
   content, so a removed `-- comment` is an excerpt, not a header (cr L4).
4. **in scope.** Each file with its added and removed counts only.
5. **dependency lock files** (the review's `lockFiles` list, by base name). Each is listed here
   with its counts and its scope, never hunk by hunk. A lock file outside scope still counts toward
   OUTSIDE SCOPE.
6. **ignore and attribute rules** (§3.1), with hunks and scope.
7. **submodules and nested repositories** (§3.1), with the note and scope.
8. The limits:
   `Scope is what you declared. Proofbound cannot know what you meant.`
   `Reads git and your working tree. No hook needed, no agent trusted.`

Under observe mode, section 3 is empty and the header says `observe: nothing is outside scope`;
files are grouped by top-level folder in section 4. Widenings are shown on the header line as
`<pattern> (allowed <time>)`.

There are no caps: every outside-scope hunk is listed. The report is for the person before commit,
not a review page.

### 3.4 `--json`

One object, `schema: proofbound.task-check.v1`, carrying:
- `task` (`kind` quick|spec, `name`, `base`, `commits`, `allow`, `not`, `observe`, `widened`,
  `base_is_ancestor`);
- `summary` (the six numbers);
- `files`, never null, each with `path`, `old_path` (renames only), `status`
  (added|modified|deleted|renamed|type-changed), `scope` (in|outside|excluded), `group`
  (code|lock-file|ignore-rules|submodule), `added`, `removed`, `binary`, `hunks` (each with `lines` and
  `excerpt`) and `note` when there is one (cr L1, L2).

Later fields are additive: a reader of `proofbound.task-check.v1` ignores fields it does not know
(P15 adds `tests`).

It lists every file and every hunk behind each number, including those in scope.

### 3.5 Exit codes

- `0`: the report was printed.
- `3`: with `--strict`, when anything is outside scope (excluded paths included), after printing
  the report.
- `1`: an error.
- `2`: a usage error.

`3` is the one exit a pre-commit hook or CI step acts on. It is kept apart from an error, as the
bundle's incomplete exit (3) is.

### 3.6 Words

No output of `task check` or the Quick Task prints a team verdict word: WARRANTED, PROVEN, ACCEPT,
NEEDS_WORK, VALID, HELD. The words are matched as whole words, case-sensitively. The task's own name
and the repository's content (paths and excerpts), which the user writes, are left out of the match
(r1 L1, cr L5). A test enforces this on every
fixture's output.

## 4. Invariants (proposed CLI-INV rows)

- **CLI-INV-188 (§1.1–1.3, 1.5):** `task start "<what>"` with `--allow`, `--not` or `--observe`
  records a Quick Task (name, patterns, observe, base, start time) in
  `<git dir>/proofbound/quick-task.json`. It needs no init, spec, key or database, and leaves
  `git status` unchanged. Patterns use the `scope.paths` grammar, and an invalid one refuses the
  start. At most one task (Quick Task or spec task) is active per working tree. `task allow` widens
  with a time and never narrows. `task` and `task stop` name the active task. `task start <change>`
  without Quick Task flags is unchanged, except that it refuses while a Quick Task is active.
- **CLI-INV-189 (§1.4):** in a repository `init` set up, a Quick Task is refused and the spec task
  named.
- **CLI-INV-190 (§2):** while a Quick Task is active, the PreToolUse hook refuses an agent's file
  edit outside its scope, housekeeping included, and any trust-configuration path. It also guards
  the hooks' settings files (the repository's and the user's own) and `info/exclude`. The Quick
  Task's state file is guarded always. With no Quick Task active, the hook is unchanged.
- **CLI-INV-191 (§3.1, 3.2):** `task check` compares the task's base with a snapshot of the working
  tree, built from a copy of the index into a temporary object directory and covering commits,
  staged, unstaged, deleted and untracked non-ignored paths. It never writes the real index, the
  working tree or the object store, and it never reads a global excludes file. Changed ignore and
  attribute rules, a changed `info/exclude` and submodules with uncommitted work are always named. A
  rename is in scope only when both its paths are. A spec task's scope is its `scope.paths` at the
  base and at `HEAD` (outside when either excludes), with housekeeping in scope.
- **CLI-INV-192 (§3.3–3.5):** the report lists outside-scope files first, with line ranges and
  excerpts, then in-scope counts, then dependency lock files, then the two limit lines. `--json`
  lists every file and hunk. `--strict` exits 3 when anything is outside scope.
- **CLI-INV-193 (§3.6):** no Quick Task or `task check` output contains a team verdict word.

## 5. Tests (derived from §4)

All tests build their repositories in temporary directories with git and need no database.
- `TestQuickTaskStart`: start, show and stop; `git status --porcelain` is byte-identical before and
  after; invalid patterns; usage errors; a second start is refused; a spec start is refused while a
  Quick Task is active, and a Quick Task is refused while `.proofbound/task` exists; a malformed
  state file; a linked worktree has its own task. **Calibration:** a plain `task start <change>`
  still writes `.proofbound/task` (the existing task tests pass unchanged).
- `TestQuickTaskInitialized`: refused in an `init` repository.
- `TestQuickTaskPerimeter`: outside edit refused, inside allowed, `--not` refused, a Markdown file
  outside refused, the state file guarded; with no Quick Task the existing perimeter tests pass
  unchanged.
- `TestTaskCheckIgnoreRules`: a new file hidden by `info/exclude` surfaces as a changed
  `.git/info/exclude`; a global excludes file is not read (the file shows); a `.gitignore` change is
  listed under a spec task where it is housekeeping. **Positive control:** with `core.excludesFile`
  honoured, the global case must fail.
- `TestTaskCheckSubmodule`: a submodule with uncommitted work and a gitlink change are named.
- `TestTaskCheckNestedRepo`: untracked folders with their own repository, with and without a commit,
  are named, and the report does not fail (cr M4).
- `TestTaskCheckIndexUntouched`: with a stale stat entry, and with `core.splitIndex`, the index and
  shared index files are byte-identical after `task check` (cr M1, M2).
- `TestTaskCheckFilters`: a filter added in `.git/info/attributes` and `.git/config` that hides a
  change is named, and `--strict` still exits 3 (cr M3).
- `TestQuickTaskPerimeterOutside`: the state file and the git directory's rules are refused with the
  working directory in, above and unset (cr H1).
- `TestQuickTaskSHA256`: a SHA-256 repository, with and without a commit (cr M5).
- `TestTaskCheckSparse`: a sparse checkout reports no phantom deletions (r1 L6).
- `TestTaskCheckScope`: a scripted repository with a commit inside scope, a commit outside it,
  a staged edit, an unstaged edit, an untracked file, an ignored file (absent from the report), a
  deletion, a rename from outside into scope, a binary file, a `package-lock.json` change, and an
  excluded path. It asserts the exact files, statuses, scopes and line ranges in `--json`, and that
  the index file's bytes (copied after a `git status` refresh, r1 L6), `git status` and
  `git count-objects` are unchanged. **Positive control:** dropping the
  untracked or the unstaged change from the snapshot must fail it.
- `TestTaskCheckSpecTask`: the same edits under a spec task with `scope.paths`, and with none
  (observe line); a `scope.paths` widened since the base still reports a path the base's excludes; an invalid `scope.paths` refuses; the base comes from origin/main, from `--base`,
  and is refused with neither.
- `TestTaskCheckStrict`: exit 3 with anything outside, 0 with nothing outside, 1 on an error.
- `TestTaskCheckWords`: no fixture's output, text or JSON, contains a team verdict word.
  **Positive control:** the check fails on a string that does.
- `TestTaskCheckSpeed`: a 1,000-line change across 50 files, in a repository with 3,000 tracked
  files, reports in under 5 seconds (r1 H1).

## 6. Payoff (Law 11)

`docs/releases/p14/demo-quick-task.sh [workdir]` builds the binary (or uses `PROOFBOUND_BIN`) and
runs three repositories: one with Spec Kit, one with OpenSpec, and one with neither. None is set up
with `init`.

In the plain one:
- `task start` with `--allow`;
- a scripted "agent" edits inside and outside scope, commits once and leaves the rest uncommitted;
- `task check` prints the report;
- `task check --strict` exits 3;
- `git status` is unchanged by Proofbound.

In each spec repository:
- a spec task with `scope.paths` and the same edits;
- a Quick Task in the same repository after `task stop`.

The script prints DEMO PASSED. `docs/releases/p14/README.md` shows the commands and real output.

## 7. Non-goals

- Hunk-level scope, function-level scope, or scope by meaning.
- Changing `scope.paths`, C10, review or seal.
- Installing the hook from `task start`. `task instructions` prints the entry, and the person adds it.
- A team setting that requires Quick Tasks.

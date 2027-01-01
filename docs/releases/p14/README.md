# Quick Task and Scope Report (P14)

[Docs home](../../README.md) · [All features](../r3/README.md#3-what-you-can-do)

"The agent edited files I never asked it to" is the most common complaint about coding agents. P14
answers it in any git repository, for one person, with no setup: name the task and the paths it may
touch, let any agent work, and before you commit, `proofbound task check` lists every line changed
outside those paths.

There is no spec, `init`, key or database, and nothing leaves your machine. The report is computed
from git and your working tree, so it works whatever agent you use and does not depend on the agent
telling the truth. It is a working aid, not a review or a warranty.

## Try it

```bash
bash docs/releases/p14/demo-quick-task.sh
```

The demo makes three throwaway repositories under `$HOME/projects/p14-quick-task-demo`: a plain one, a
Spec Kit one and an OpenSpec one. It ends with `DEMO PASSED`.

## Start a task

Quote every pattern, so your shell does not expand it:

```bash
proofbound task start "add copy-to-clipboard button" --allow 'src/components/**' --allow 'src/styles/button.css'
```

```text
quick task "add copy-to-clipboard button" (base dba9ca86232e): change only src/components/**, src/styles/button.css
run `proofbound task check` before you commit; `proofbound task instructions` for a paragraph to give your agent
```

- **`--allow '<pattern>'`** names a path the task may change. Patterns are the ones `scope.paths`
  uses: `*` within a folder, `**` for any depth, and a trailing `/` for everything under a folder.
- **`--not '<pattern>'`** excludes a path even inside an allowed one.
- **`--observe`** (instead of `--allow`) declares no scope: the report only lists what changed.

The task is stored under `.git/`, so `git status` does not change. Each working tree (including a
`git worktree`) has its own task. In a repository set up with `proofbound init`, use the spec task
(`proofbound task start <change>`) instead; `task check` works with it.

## Tell your agent

```bash
proofbound task instructions
```

This prints a paragraph to paste into your agent's prompt or rules file ("Change only these paths:
… If the task needs a change anywhere else, stop and say which file and why"). For Claude Code, it
also prints the hook entry that refuses an edit outside the paths. Put that entry in your own
`~/.claude/settings.json`, so the repository is not changed. The hook is optional: the report needs
none.

## See what changed

```bash
proofbound task check
```

```text
task  "add copy-to-clipboard button"      base dba9ca86232e (1 commit since)      allowed: src/components/**, src/styles/button.css

7 files, 14 lines changed     in scope: 2 files, 6 lines     OUTSIDE SCOPE: 5 files, 8 lines

outside scope
  NOTES.txt → src/components/NOTES.txt  renamed
  src/debug.ts                          line 1           + export const DEBUG = true
  src/utils/format.ts                   line 2           + return d.toLocaleDateString()
  tsconfig.json                         line 2           + "strict": false

in scope
  src/components/CopyButton.tsx         +3 -2
  src/styles/button.css                 +1

dependency lock files
  package-lock.json                     +2 -1   OUTSIDE SCOPE

Scope is what you declared. Proofbound cannot know what you meant.
Reads git and your working tree. No hook needed, no agent trusted.
```

- It compares the commit you started from with everything since: commits, staged and unstaged
  edits, and new files that git does not ignore.
- **Outside scope comes first**, each hunk with its lines and one changed line.
- A file moved from outside the paths into them is outside scope, because the old path changed too.
- **Dependency lock files**, **ignore rules** (`.gitignore`, `.gitattributes` and `.git/info/exclude`,
  which decide what git can see) and **submodules** with uncommitted work each get their own section.
- `--json` gives every file and hunk behind each number.
- `--strict` exits 3 when anything is outside scope, for a pre-commit hook or a CI step.

Commands that change the task:
- `proofbound task allow '<pattern>'` widens the task on purpose. The report shows when.
- `proofbound task stop` ends the task.

## In a Spec Kit or OpenSpec repository

During a spec task (`proofbound task start <change>`), `task check` reads the change's own
`scope.paths`, at the base and at your latest commit. A path either version excludes is outside
scope. Give the base with `--base <branch>`, or let Proofbound take it from `origin/main`:

```bash
proofbound task start 001-copy-button
proofbound task check --base main
```

## What it is not

- It is not a review, a verdict or a warranty, and it writes nothing to Proofbound's record. The
  full setup ([quick start](../../quickstart.md)) is where independent review and warranties live.
- It does not know what you meant, only what you declared.
- The hook is guidance, not a lock: an agent with a shell can still change any file. The report
  catches that, because it reads the working tree rather than trusting the agent.

## Reference

The contract is [p14-quick-task-spec.md](../../plans/p14-quick-task-spec.md) (CLI-INV-188..193 in
[the CLI spec](../../../kernel/internal/cli/SPEC.md)). The decision is `VD-p14-solo-path-2026-12-14`.

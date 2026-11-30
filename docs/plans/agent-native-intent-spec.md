# Spec: an agent is told which change to start, at its first code edit

**Status:** draft 1, 2026-11-29, **not built**. Takes up part of `DEF-AGENT-NATIVE-INTENT-001` (the row
stays OPEN for options 1 and 4).
**Owner context:** the owner put this item in the v0.3.2 launch scope on 2026-11-29 ("yes to all").
**Review budget (Law 11):** at most 2 non-author spec rounds, 1 code round.
**Package:** `kernel/internal/cli` (rows in its `SPEC.md`, §6).

## 0. What is already true, and the gap

**Already built:**
- `task start <change>` refuses a change with no spec folder and writes `.proofbound/task`
  (CLI-INV-34, `task.go:68-87`).
- `prepare-commit-msg` adds `Intent: <task claim>` to any commit that stages code while a task is
  active (CLI-INV-35, `task.go:209-225`). The agent never types the trailer.
- `commit-msg` refuses unclaimed code (CLI-INV-36, `task.go:249-269`). `PROOFBOUND_NO_INTENT` is
  already retired: neither hook reads it (CLI-INV-36), and neither the AGENTS.md block nor the hook
  scripts mention it.
- With a task active, the Claude Code PreToolUse hook refuses edits outside the change's
  `scope.paths` (CLI-INV-69, `perimeter.go:43-104`). It also refuses edits to the hook settings and
  the task file (`perimeter.go:113-122`), and to trust configuration (CLI-INV-84, `perimeter.go:67-72`).

**The gap: binding still starts from prose.** With **no** task active, the hook allows every edit
(`perimeter.go:77-80`: `currentTask` fails, so it returns allow). The only thing that tells an agent to
run `task start` is the AGENTS.md block (`starterkit/agents-block.md:7-11`, appended by `init` at
`starter.go:96`).

An agent that skips it writes the whole change and learns at `git commit`. Even then, the refusal says
`task start <change>` without naming which change (`task.go:259`). Also, with no task, a file tool can
write `.proofbound/task` directly with any name: the guard applies only while a task exists
(`perimeter.go:122`), which skips `task start`'s spec-folder check.

## 1. The rule

1. **CLI-INV-99: no task, no code edit (Claude Code).** In `perimeterDecision`, where today
   `currentTask` returning `errNoTask` allows the edit, it is refused when all of these hold:
   - the tool is Edit, Write, MultiEdit or NotebookEdit;
   - the target's repository (found as today, `fileRepo`) has `.proofbound/sdd-profile.json` at HEAD
     (`profilePath`, `check.go:357`), so only initialized repositories are affected;
   - the path is not housekeeping (`housekeepingPath`) and not trust configuration.

   Agent instruction files are code (CLI-INV-83), so they are refused too. The reason is built by
   §1.3. A malformed task file is an error, never an allow: today it allows (`perimeter.go:78`), and
   CLI-INV-34 says such a file is never treated as no task.
2. **The task file goes through `task start` only.** A file-tool Edit or Write of `.proofbound/task` is
   refused whether or not a task exists, with the reason "run `proofbound task start <change>` (it
   checks the spec folder)". This extends the guard at `perimeter.go:113`; the rest of CLI-INV-69's
   guard is unchanged.
3. **One hint, shared (CLI-INV-100).** `taskHint(root)` lists the change folders in the working tree,
   as `changeExists` reads them (`task.go:106`): `openspec/changes/<n>/` (not `archive`) and
   `specs/<n>/`, sorted.
   - **one:** `proofbound: no task is active. Run \`proofbound task start <n>\`, then edit again;
     commits that change code then claim it for you.`
   - **several:** the first 5 names (`+N more`), then `Ask the person which change this work is for,
     then run \`proofbound task start <name>\`.`
   - **none:** `No change has a spec yet. Write it first (openspec/changes/<name>/ or specs/<name>/),
     then \`proofbound task start <name>\`.`

   The `commit-msg` refusal (`task.go:259`) prints the same hint in place of `<change>`.
4. **Words.** `agents-block.md` gains one line: "With Claude Code, an edit before `task start` is
   refused and says which task to start." `init`'s settings file (`perimeter.go:291-309`) is unchanged:
   the existing PreToolUse entry already routes these tools.

## 2. Enforced vs advisory, per agent (stated honestly)

| Agent | At edit time | At commit time | At the pull request |
|---|---|---|---|
| Claude Code (init wrote `.claude/settings.json`) | §1 refuses file-tool edits. **Advisory:** Bash writes (`sed -i`, heredocs) never reach the hook, the user can edit settings, and the command ends `\|\| true` | git hooks stamp and refuse. **Advisory:** `--no-verify` | **Enforced:** `check` lists UNCOVERED and NOT WARRANTED (CLI-INV-33) |
| Cursor, Codex CLI (local git) | AGENTS.md prose only | git hooks, advisory as above | Enforced, as above |
| Copilot coding agent (GitHub-hosted) | AGENTS.md prose only | none: `.git/hooks` isn't in its clone | Enforced, as above |
| Existing tenant whose `.claude/settings.json` predates the hook | none until added: `init` prints the line to add (`perimeter.go:311-333`) | git hooks if installed | Enforced |

The only trust boundary is the server-side check. Everything in the agent's environment is guidance
and early feedback, as the deferral row's principle says.

## 3. What this is not (non-goals for launch)

- No derived hunk-to-spec coverage: option 1 stays with `DEF-CHECK-UNCLAIMED-CODE-001`.
- No spec-first approval workflow (option 4).
- No session ingest of the task, no SessionStart or MCP hook, no auto-start of a task (D2).
- No Cursor or Codex hook integration, and no Bash-tool judging.
- No change to `check`, the trailer grammar or the git hook scripts.

## 4. Tests (`perimeter_test.go`, `task_test.go`, untagged)

- **Refused:** no task and Write `src/a.sh` in an initialized repository with one spec, `001-a`. The
  reason contains `proofbound task start 001-a`.
- **Several changes:** with 7, the reason lists 5 and `+2 more` and says to ask. With none, it says to
  write the spec first.
- **Allowed with no task:**
  - `specs/001-a/spec.md`, `docs/x.md`, a review draft under `.proofbound/drafts/`;
  - a file in a repository with no `sdd-profile.json` at HEAD;
  - a nested non-initialized repository's file.
- **Agent instruction file:** `CLAUDE.md` with no task is refused (CLI-INV-83).
- **Task file:** Write `.proofbound/task` with no task is refused; `task start 001-a` then succeeds.
- **Malformed task file:** an edit is refused with CLI-INV-34's error.
- **commit-msg:** an unclaimed code commit prints the one-change hint.
- **Unchanged:** every existing `TestPerimeter*` case with a task active.

**Calibration:**
- positive control (must fail): restore `return true, ""` on `errNoTask`, and the refused case fails;
- positive control (must fail): drop the profile-at-HEAD condition, and the non-initialized case
  fails;
- neutral control (must survive): a task active with no `scope.paths` and an edit anywhere in code is
  still allowed (CLI-INV-69's "no area" allow).

**Demo:** `DEMO-AGENT*.md` and `docs/releases/r3/agent-demo.sh` gain the refused-then-start step only if
their printed output changes. Run their blocks before acceptance.

## 5. Contract rows (`kernel/internal/cli/SPEC.md`)

- **New:** CLI-INV-99 (§1.1, §1.2) and CLI-INV-100 (§1.3, shared by the hook and `commit-msg`).
- **Amended:**
  - CLI-INV-69: "no task" no longer allows a code edit in an initialized repository; the task-file
    guard is unconditional;
  - CLI-INV-36: the refusal names the change.
- **Unchanged, stated:** CLI-INV-33, 34, 35, 70, 83, 84.

## 6. Decisions (defaults marked)

- **D1, deny or ask with no task?** **Default: deny.** Claude Code's `"ask"` would let the person
  approve one edit, but an approval binds nothing, and the commit is refused later anyway.
- **D2, auto-start when exactly one change exists?** **Default: no.** The hook would then assert the
  scope on the agent's behalf. One named command keeps the choice explicit and costs the agent one
  step.
- **D3, a SessionStart hook that prints the active task and the changes?** **Default: not for
  launch.** `init` writes settings only when absent, so existing tenants wouldn't get it, and §1
  already speaks at the first edit.
- **D4, where changes are listed from?** **Default: the working tree, as `task start` reads them.** A
  spec written but not yet committed can be started. The area check still reads HEAD (CLI-INV-69).
- **D5, the deferral row.** **Default: keep OPEN**, and record the §1 slice in its text with this CI's
  ID. Options 1 and 4 still need a VD.
- **D6, release.** **Default: fold into v0.3.2.**

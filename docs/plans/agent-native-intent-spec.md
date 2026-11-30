# Spec: an agent is told which change to start, at its first code edit

**Status:** draft 3, 2026-11-29, accepted for build (Law 11 budget spent: round 2 found 0 MED, fixed
here without a third round).
Takes up part of `DEF-AGENT-NATIVE-INTENT-001` (the row stays OPEN for options 1 and 4).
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
write `.proofbound/task` directly with any name, and can edit `.claude/settings.json` to remove the
hook. The guard on `guardFiles` (`perimeter.go:113`) applies only while a task file exists, and
`.claude/settings.json` is housekeeping.

## 1. The rule

1. **CLI-INV-99: no task, no code edit (Claude Code).** In `perimeterDecision`, where today
   `currentTask` returning `errNoTask` allows the edit, it is refused when all of these hold:
   - the tool is Edit, Write, MultiEdit or NotebookEdit;
   - the target's repository (found as today, `fileRepo`) has `.proofbound/sdd-profile.json` at HEAD
     (`profilePath`, `check.go:357`), so only initialized repositories are affected;
   - the path is not housekeeping (`housekeepingPath`) and not trust configuration (F6: trust
     configuration stays open with no task, because the reviewer edits `.proofbound/drafts/` with
     file tools; C6 lists every change to it, `audit.go:326`);
   - **the commit hook would not refuse it either** (F2):
     - **the path isn't ignored by git:** `git check-ignore -q -- <rel>`, which never reports a
       tracked file, says not ignored.
       - An ignored file is staged only by `git add -f`, and then `commit-msg` judges it like any
         other code.
       - The exemption is skipped while `.gitignore` differs from HEAD
         (`git diff --quiet HEAD -- .gitignore` fails). Otherwise an agent's own uncommitted ignore
         rule would open the path;
     - **the path isn't covered by a waiver at HEAD:** matched as `stagedWaived` (`waiver.go:444`)
       matches it, for this one path and today's date.
       - A waiver counts when its signer is independent of the configured author, as the commit
         hook's independence check decides (`waiverSubject`, `waiver.go:144-150`: not the author by
         name, e-mail local part or declared key). The message's co-authors are unknown at edit time
         and could only remove waivers from that set.
       - Matching more than the eventual commit is safe, because `commit-msg` and `check` judge the
         commit again.

   Agent instruction files are code (CLI-INV-83), so they are refused too, `.claude/agents/*.md`
   included. The reason is built by §1.3. A malformed task file is an error, never an allow: today it
   allows (`perimeter.go:78`), and CLI-INV-34 says such a file is never treated as no task.
2. **The guard on the agent's own work holds with no task (F1).** In a repository with
   `sdd-profile.json` at HEAD, a file-tool Edit or Write of any `guardFiles` entry is refused whether
   or not a task exists:
   - `.claude/settings.json`, `.claude/settings.local.json`: "proofbound: <file> holds this agent's
     hooks. Edit this file yourself in an editor; an agent's file tool may not.";
   - `.proofbound/task`: "run `proofbound task start <change>` (it checks the spec folder)".

   Today's matching is kept: case, symlinks, Windows forms (CLI-INV-69 as amended). So are the bases
   it already checks (F5): the edited file's repository, a root the path names, and the repository of
   the cwd or `CLAUDE_PROJECT_DIR`. Each base counts only when that repository is initialized; a base
   that isn't keeps today's rule (refuse only while its task file exists).

   This is **advisory** (§2). `specs/<anything>/` is housekeeping, so an agent can create an empty
   spec folder and run `task start` itself. The rule stops a hand-written task name and silent
   hook removal, not a self-chosen scope (F3). The scope is the reviewer's to check.
3. **One hint, shared (CLI-INV-100).** `taskHint(root)` lists the set `changeExists` accepts
   (`task.go:106-113`), minus the archive, read from the working tree:
   - the folders `openspec/changes/<n>/` (not `archive` itself) and `specs/<n>/`;
   - names that fail `taskNameRE` are dropped;
   - sorted.

   Archived changes are never suggested, though `task start` still accepts them.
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
| Any agent, rule 2 (task file and settings guard) | **Advisory:** an empty spec folder plus `task start` gives any scope; Bash can write the files | — | the claimed change is reviewed (C10) |
| Any agent, trust configuration with no task (`.proofbound/`, `gates/`, the workflow) | **Open by choice (F6):** the reviewer edits drafts there | housekeeping, no claim | C6 lists every change |

The settings guard refuses when any repository of the session (the edited file's, the cwd's or the
project directory's) is initialized, so a nested uninitialized repository's settings are refused too;
and in an initialized repository a person cannot approve a settings edit through Claude Code's
permission prompt (the hook's deny overrides it, and update-config fails): edit the file in an editor.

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
- **Settings (F1):** with no task, Edit `.claude/settings.json` and Write `.claude/settings.local.json`
  are refused in an initialized repository, and allowed in one with no profile at HEAD.
- **Not blocked where the commit hook allows (F2):**
  - an ignored `build/out.js` is allowed;
  - a tracked file under an ignored folder is refused;
  - a path covered by a waiver at HEAD for the configured author is allowed;
  - an expired waiver doesn't count, and the edit is refused.
- **Tool and path forms (F7):**
  - a relative `file_path` resolved against the input's cwd;
  - MultiEdit, and NotebookEdit's `notebook_path`;
  - `.claude/agents/x.md` is refused;
  - an initialized repository with no HEAD (no commits) is allowed, because no profile is at HEAD;
  - unparseable JSON input is allowed, as today.
- **Hint set:**
  - an archived `openspec/changes/archive/2026-01-01-x/` isn't listed;
  - a folder `specs/has space/` isn't listed (it fails `taskNameRE`).
- **Gitignore while changed:** an agent's uncommitted `.gitignore` line ignoring `src/a.sh` doesn't
  exempt it (refused). After that line is committed at HEAD, an untracked `src/gen.sh` it ignores is
  allowed.
- **Malformed task file:** an edit is refused with CLI-INV-34's error.
- **commit-msg:** an unclaimed code commit prints the one-change hint.
- **Unchanged:** every existing `TestPerimeter*` case with a task active.

**Calibration:**
- positive control (must fail): restore `return true, ""` on `errNoTask`, and the refused case fails;
- positive control (must fail): drop the profile-at-HEAD condition, and the non-initialized case
  fails;
- positive control (must fail): keep the `guardFiles` guard task-only, and the settings case fails;
- positive control (must fail): drop the check-ignore exemption, and the ignored-file case fails;
- positive control (must fail): drop the waiver exemption, and the waiver-covered case fails;
- positive control (must fail): treat a malformed task file as no task, and the malformed-task case
  fails, because it now shows the hint instead of CLI-INV-34's error;
- positive control (must fail): drop the `.gitignore`-differs condition, and the uncommitted-ignore
  case is allowed;
- neutral control (must survive): a task active with no `scope.paths` and an edit anywhere in code is
  still allowed (CLI-INV-69's "no area" allow).

**Demo:** `DEMO-AGENT*.md` and `docs/releases/r3/agent-demo.sh` gain the refused-then-start step only if
their printed output changes. Run their blocks before acceptance.

## 5. Contract rows (`kernel/internal/cli/SPEC.md`)

- **New:** CLI-INV-99 (§1.1, §1.2) and CLI-INV-100 (§1.3, shared by the hook and `commit-msg`).
- **Amended:**
  - CLI-INV-69: "no task" no longer allows a code edit in an initialized repository; the guard on
    every `guardFiles` entry holds without a task in an initialized repository;
  - CLI-INV-84: trust configuration is open with no task, "except `.proofbound/task` (CLI-INV-99)";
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
- **D7, trust configuration with no task (F6).** **Default: open.** Refusing `.proofbound/` with no
  task would block the reviewer's draft edits, and `gates/` and keys are written by CLI commands, not
  file tools. C6 lists every change. The one exception is `.proofbound/task`, refused with no task by
  rule 2. CLI-INV-84 is amended to say "except `.proofbound/task` (CLI-INV-99)".

## Review and amendments

**Round 1 (non-author, 2026-11-29): NEEDS_WORK, 3 MED and 4 LOW, all fixed in draft 2.**

| ID | Sev | Finding | Handled |
|---|---|---|---|
| F1 | MED | with no task, the agent can edit `.claude/settings.json` | the `guardFiles` guard holds without a task in initialized repositories (rule 2); tests |
| F2 | MED | the hook blocks paths the commit hook allows | check-ignore and waiver exemptions (rule 1); tests |
| F3 | MED | rule 2's justification overclaims | rule 2 is stated as advisory (rule 2, §2 table) |
| F4 | LOW | the hint and `changeExists` disagree on archive | the hint matches `changeExists` exactly (rule 3) |
| F5 | LOW | `guardRefusal`'s several bases | kept and scoped: each counts only when initialized (rule 2) |
| F6 | LOW | trust configuration with no task | kept open and justified (rule 1, §2 table, D7) |
| F7 | LOW | missing path and tool tests | added (§4) |

**Round 2 (non-author, 2026-11-29, the last): ACCEPT with LOWs, all fixed here (text only) without a
third round.**

| ID | Sev | Finding | Handled |
|---|---|---|---|
| — | LOW | the settings refusal's words | "Edit this file yourself in an editor; an agent's file tool may not." (rule 2) |
| N1 | LOW | the gitignore exemption is open to an uncommitted `.gitignore` | skipped while `.gitignore` differs from HEAD; test and control |
| N2 | LOW | "never staged" is wrong (`git add -f`) | reworded (rule 1) |
| N3 | LOW | waiver matching narrower than the commit hook | a waiver counts when its signer is independent of the configured author, by `waiverSubject`'s check (name, e-mail local part, declared key); co-authors could only narrow it |
| N4 | LOW | hint vs `changeExists` | `changeExists` minus the archive, names filtered by `taskNameRE`; tests |
| N5 | LOW | CLI-INV-84 contradicts rule 2 | CLI-INV-84 amended ("except `.proofbound/task`"); D7 says so |
| N6 | LOW | missing controls | positive controls for the waiver exemption and the malformed-task refusal |

## Build notes (2026-11-30, `CI-agent-native-intent-dsiqur`)

- Every hint wording ends `then edit again` in the hook and `then commit again` in `commit-msg`
  (CLI-INV-100).
- A malformed task file refuses a code edit in every repository, not only initialized ones (CLI-INV-34).
- The waiver exemption checks the signer's independence of the configured author only: the message's
  co-authors are unknown at edit time, and they could only narrow what a waiver covers.
- Code review (2026-11-30): the `.gitignore` exemption applies only while
  `git status --porcelain -- ':(glob)**/.gitignore'` is empty (no added, changed or untracked
  `.gitignore` at any depth; git's clean filter, so `core.autocrlf` line endings do not count), and
  `check-ignore` runs with `core.excludesFile` emptied and literal pathspecs.

# VD-p14-solo-path-2026-12-14: P14 to P16 are the solo path (Quick Task and Scope Report, Test Notice, Solo Lock: Proofbound with no spec, keys or reviewer, never as evidence)

**Status:** Accepted
**Date:** 2026-12-14

**Context:** Everything Proofbound does today starts after the full setup: a spec folder (Spec Kit or
OpenSpec), `init`, keys, and a reviewer. The parts that already work for every agent, because they
read git rather than trust the agent, are reachable only there:
- the lines a change makes outside its declared area (`scope.paths`, control C10);
- the edit-time fence (the PreToolUse hook, CLI-INV-69);
- the hunk-undo sweep (C11, `kernel/internal/cli/tests.go`);
- the P13 behavior lock.

Vision-2028 §"three shared diseases" names adoption asymmetry, where the benefits come later and
elsewhere while the costs come now and fall on the person adopting, as one of the three diseases
that killed earlier tools in this space. A proposal from outside the project
(2026-12-14) offered four features that make these parts reachable by one developer in any
repository. The owner asked for an assessment against the product goals, accepted the recommended
reworked versions, and said "lets build all" (2026-12-14).

The forcing question: **how can Proofbound be useful to one person with no setup, without the solo
path weakening the warranty?** A solo run has no verifier, and vision Law 2 says "no actor grades its
own work".

**Decision:** The owner chose the recommended shape on 2026-12-14. Three phases, each ending in one
command a person runs on a real repository (Law 11):

1. **P14: Quick Task and Scope Report.**
   - `proofbound task start "<what>" --allow <pattern> [--not <pattern>]` names a task and its paths
     in any git repository, with no spec, `init` or keys.
   - `proofbound task check [--json] [--strict]` lists everything changed since the task's base
     commit, outside scope first. That covers commits made during the task, staged and unstaged
     edits, and untracked files.
   - The task's state lives under the git directory, so `git status` never shows it.
   - `task check` also works during a spec task, reading that change's `scope.paths`.
   - The spec-based `task start <change>` is unchanged.
2. **P15: Test Notice.** `task check --tests '<command>'` adds the parts of the change whose undoing
   no test notices. It is the C11 hunk-undo engine run on a snapshot of the working tree, in a
   throwaway copy, and never touches the working tree. It is never called mutation testing and
   never a proof.
3. **P16: Solo Lock.** One person can lock an area and later learn whether a change kept its
   behavior. Recorded outputs are the core of the lock. Frozen tests are one input, never the model.
   The spec decides how a solo lock relates to the P13 lock file, and records it as an amendment to
   this decision before any code.

Rules that hold across all three:
- **Never evidence.** Nothing on the solo path writes to the record, mints a verdict, or prints a
  team verdict word (WARRANTED, PROVEN, HELD in the P13 sense, and so on). A solo lock found in a
  repository that later adopts the full setup is a **candidate**: it counts toward a warranty only
  after a verifier who did not make it re-runs and seals it through the existing path (vision-2028
  §"Separation of powers").
- **Read, don't trust.** Every result is computed from git and the working tree. No agent's report
  is believed, and no hook is required. The hook is optional guidance, as it is today.
- **No model call** and nothing leaves the machine.
- **Each output prints its limit**, for example "Scope is what you declared. Proofbound cannot know
  what you meant."

Rejected:
- **Leave the solo path out and keep Proofbound team-only.** That keeps the adoption-asymmetry
  disease, and it hides the part that already works for every agent.
- **Honour a solo lock as evidence when a repository adopts the full setup** (the outside
  proposal's wording). That is the builder grading its own work, which a builder-class signature
  cannot do (vision-2028 §"Separation of powers").
- **A separate `task tests` command that remembers the test command.** That would be a second home
  for what `.proofbound/tests.json` already holds (Law 2). `--tests` takes it on the command line,
  and P15 reads `tests.json` when it exists.
- **Test Notice as its own headline feature.** Free diff-scoped mutation tools exist, so it is a flag
  on `task check`.

**Consequences:** One developer gets a useful result in seconds on any repository: what the agent
changed outside the declared paths, which parts no test notices, and whether locked behavior held.
That path leads to the full setup, where the same files and patterns carry over.

The accepted costs:
- **A second, unverified kind of result.** Its words must stay clearly apart from warranty words, or
  the solo path undercuts the paid promise. Tests check that no team verdict word is printed.
- **File-path scope is shaped by today's agents.** By 2028 the question is mostly behavior, not
  files. P16 is the step aimed at that problem; P14 is the starting point.
- **More surface to keep working:** the CLI gains `task check`, Quick Task state and the solo lock
  commands.

**Revisit when:** a solo result is mistaken for evidence anywhere (a doc, a demo, a user report);
or P16's lock model would need a second lock format beside P13's; or a real repository shows the
working-tree snapshot missing a kind of change (submodules, sparse checkouts, LFS).

**Amended 2026-12-14 (P16 lock model, before its spec):** a solo lock is **its own file beside the
P13 lock**, never a P13 lock with fields left empty:
- **Where:** `.proofbound/solo-locks/<name>.json` (`schema: proofbound.solo-lock.v1`), with its
  recorded outputs in `.proofbound/solo-locks/<name>/<case>.out`. Both use P13's case-output format.
  An invalid P13 lock blocks `check` across its area, and `check`, the warranty and the Review bench
  read only `.proofbound/locks/`. Keeping the solo lock in its own folder means it can never change
  what a team's gate accepts, and it needs no promise, verifier or workflow.
- **What it holds:** the P13 lock file's own fields with their P13 meaning and bounds (`area`,
  `checks`, `build`, `run`, `cases`, `mutants`, `floor_percent`, `control_extensions`,
  `timeout_seconds`), plus what was recorded at `lock add`: the sha256 of every checks file and every
  `.out` file, and the measured strength. The core is the recorded outputs. The checks files are
  frozen by digest only.
- **Shared rules:** the same runner as P13 runs it (the build, the run, the cases compared exactly,
  controls and one-line-deletion mutants, power against the floor), on the P14 working-tree
  snapshot. Its words are P13's in lower case with "unverified", for example "held (unverified)",
  and a solo lock never prints P13's HELD.
- **Promotion:** `lock promote <name>` writes nothing. It prints the P13 lock file the person would
  commit, with `promises`, `verifiers` and `workflow` to fill in, and the commands that move the
  recorded outputs. The lock counts toward a warranty only after P13's CI seal by an `fl-` key, which
  the person who made the solo lock does not hold.

Rejected: reusing `.proofbound/locks/` with empty promises (an invalid P13 lock blocks the team's
gate, and the empty fields would weaken `parseLockFile`); a separate runner (two sets of rules to
keep in step, Law 2 in spirit).

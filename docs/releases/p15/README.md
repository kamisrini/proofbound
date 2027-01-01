# Test Notice (P15)

[Docs home](../../README.md) · [All features](../r3/README.md#3-what-you-can-do)

Agents write the code and its tests together, and such tests often pass whatever the code does. P15
shows one person, before they commit, which parts of the change no test notices:
`proofbound task check --tests '<command>'` undoes each part of the change in a throwaway copy, runs
your own tests, and lists the parts whose undoing left every test passing.

It is a flag on the P14 [Quick Task and Scope Report](../p14/README.md), so it needs no spec, `init`,
key or database, and it also works during a Spec Kit or OpenSpec spec task. Your working tree, index
and git objects are never written. It is a working aid. It is not proof that your tests are good,
and it is not a review or a warranty.

## Try it

```bash
bash docs/releases/p15/demo-test-notice.sh
```

The demo makes three throwaway repositories under `$HOME/projects/p15-test-notice-demo`: a plain one, a
Spec Kit one and an OpenSpec one. It needs only git and `sh`, and ends with `DEMO PASSED`.

## Run it

Start a task as in P14, let the agent work, then:

```bash
proofbound task check --tests 'sh tests/test_price.sh'
```

```text
tests  sh tests/test_price.sh        baseline: passed (0 s)        runs your own command on this machine, in a temporary copy

3 parts changed      noticed by a test: 1      NOT NOTICED: 1      could not judge: 0      skipped: 1

not noticed  (undoing each of these left every test passing)
  price.sh  line 7           + if [ "$2" -ge 1000 ]; then total=$(( total / 2 )); fi
skipped
  price.sh  line 9           comments only
undoing the whole change: noticed

A noticed part can still hide a bug. This shows what your tests ignore, not that the rest is right.
Comments and formatting are recognised by their look; test files are not undone (test paths: …).
```

The Scope Report comes first, as in P14; the tests section follows it.

- **The parts** are the change since the task's base: commits and uncommitted work. A run of added
  lines is split at blank lines, so a new function with a tested and an untested branch is two
  parts.
- **Not undone:** test files, dependency lock files, housekeeping files and agent instructions.
  **Skipped:** parts that change only comments, blank lines or formatting.
- **Removed lines** that no test notices are listed apart: restoring old code rarely breaks a test.
- **The whole change** is undone once too. If every test still passes, your tests do not notice the
  change at all.
- **The copy** holds your tracked files and the untracked files git does not ignore. So
  `node_modules`, `.venv` and `.env` are not in it. A test command that needs them fails its
  baseline.

## Options

- **`--tests-from-repo`** takes the command and the test paths from `.proofbound/tests.json` at the
  task's base (C11's file), instead of `--tests`. It says so if the file changed since then.
- **`--max-minutes <n>`** (1 to 120, default 10) is the time budget. Parts left when it runs out read
  *could not judge (time ran out)*. The run in progress and one last check still finish.
- **`--json`** adds a `tests` object to the report.

Exit codes:

| Code | Meaning |
|---|---|
| 0 | the report was printed. Parts no test notices never change the exit code |
| 3 | `--strict` and something is outside scope |
| 4 | the tests failed, timed out, or were unreliable (passed, then failed unchanged), so nothing can be learned. Takes precedence over 3 |
| 130 | interrupted. The temporary copy is removed, no report is printed, and nothing in your repository changed |

## What it is not

- **Not mutation testing.** It undoes the change's own parts and nothing else.
- **A noticed part can still hide a bug.** It shows what your tests ignore. It does not show that
  the rest is right.
- **Not evidence.** Nothing is written to Proofbound's record. At review, C11 runs the same sweep on
  the committed change.
- **It runs your own command on your machine.** The command runs in a temporary copy, but it can
  still write wherever its own paths reach.

## Reference

The contract is [p15-test-notice-spec.md](../../plans/p15-test-notice-spec.md) (CLI-INV-194..197 in
[the CLI spec](../../../kernel/internal/cli/SPEC.md)). The decision is `VD-p14-solo-path-2026-12-14`.
The sweep is the one C11 runs at review ([tests-can-fail-spec.md](../../plans/tests-can-fail-spec.md)).

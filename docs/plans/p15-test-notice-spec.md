# Spec: Test Notice (P15)

**Status:** draft 2, 2026-12-14. Round 1 (non-author) returned NEEDS_WORK: 5 HIGH, 8 MED, 10 LOW.
Every HIGH and MED finding and LOWs L1–L4 and L6–L10 are folded in below, marked "r1". L5 is folded in
as CLI-INV-195's scope. Nothing is deferred.
- **Code round** (non-author) returned NEEDS_WORK: no HIGH, 2 MED and 9 LOW. Both MED findings and
  LOWs L1, L2, L5, L7 and most of L9 are fixed and folded in here (marked "cr"); L3 is documented in
  §3. L4, L6, L8 and the rest of L9 are recorded in `DEF-P15-CODE-LOWS-001`.
Decision: `VD-p14-solo-path-2026-12-14`. Intent: `CI-solo-path-3zvmci` (implements
`BR-solo-path-r7qibj` O-2). DoD: [ROADMAP.md](../../ROADMAP.md) "P15 — Test Notice".
**Contract rows (proposed):** CLI-INV-194..197 in [the CLI spec](../../kernel/internal/cli/SPEC.md).

**Builds on:**
- the Scope Report (P14, [p14-quick-task-spec.md](p14-quick-task-spec.md)): the task, its base and the
  working-tree snapshot;
- the hunk-undo sweep of C11 ([tests-can-fail-spec.md](tests-can-fail-spec.md), CLI-INV-66..68,
  `kernel/internal/cli/tests.go`): the throwaway copy with no `.git`, the cleaned environment
  (`testsEnv`), the baseline run, one run per undone hunk, the whole-change undo and the second
  baseline that detects unreliable tests.

## 0. The problem and the boundary

Agents write the code and its tests together, and such tests often pass whatever the code does. C11
already measures this at review. P15 gives the same measure to one person before commit, on the
task's whole change: the commits made since the task's base and the uncommitted work (r1 L7).

**What P15 is not:**
- **Not mutation testing,** and never called that: it undoes the change's own hunks, one at a time,
  and nothing else. Free tools that do diff-scoped mutation testing exist, so this is a flag on
  `task check`, not a headline feature.
- **Not proof.** A part a test notices can still hide a bug. The words "mutation testing", "proves"
  and "tests are good" appear in no output of P15, matched as whole words, case-sensitively, so
  "improves" is not a match (r1 L8).
- **Not evidence.** Nothing is written to the record, and no TESTS record is made.

## 1. Command

```
proofbound task check --tests '<command>' [--max-minutes <n>] [--json] [--strict]
proofbound task check --tests-from-repo [--max-minutes <n>] …
```

- **`--tests '<command>'`** is the test command: one non-empty line not starting with `-` (so
  `--tests --json` is a usage error, cr L5), run with `sh -c` in the copy, as C11 runs
  `tests.json`'s `run`.
- **`--tests-from-repo`** takes `run`, `paths` and `timeout_seconds` from `.proofbound/tests.json` at
  **the task's base** (`readTestsConfig` with the base's full object id), not at `HEAD`: an agent's
  commits during the task could have changed `run` or widened `paths`, and C11 reads the parent for
  the same reason (r1 M7). When `HEAD`'s differs (`run`, `paths` or `timeout_seconds`, cr L7), the tests section says "tests.json changed since
  the task's base; the base's is used". It is refused when there is none at the base, and an invalid
  one refuses with its reason. P15 never writes `tests.json`: a second home for the test command
  would break Law 2. `--tests` and `--tests-from-repo` together are a usage error. With `--tests`,
  `tests.json` is not read at all, and the test-path rule of §2 applies.
- **`--max-minutes <n>`** (1..120, default 10) is the sweep's time budget. It is a usage error
  without `--tests` or `--tests-from-repo` (r1 L9). Each single run is also bounded by
  `timeout_seconds` from `tests.json`, or 300 seconds with `--tests`.
- `--strict` keeps P14's meaning (exit 3 when anything is outside scope). It says nothing about the
  tests.

## 2. What is undone

**The parts** come from the diff from the task's base to the snapshot (P14 §3.1). Every git command
here runs with the snapshot's environment (`snapshot.git`: its index and its object directory, with
the repository's objects as alternates), because the snapshot's tree exists only there (r1 H1). The
diff is `-M -U0 --binary --no-ext-diff --no-textconv --ignore-submodules=none`, read file by file
(`noticeUnits`):
- **a hunk that changes lines** (removes some, adds some) is one part, kind *changed*;
- **a hunk that only removes lines** is one part, kind *removed*; a deleted file is one part,
  `file deleted`, kind *removed*;
- **a hunk that only adds lines** is split at its blank lines into blocks, each its own part, kind
  *added*, with its own synthesized header (`@@ -(s-1),0 +s,n @@`) under a per-file header. A new
  file, or a new function with a tested and an untested branch, is then several parts, not one
  (r1 H3). The last block of a file with no final newline keeps git's `\ No newline at end of file`
  marker, so it can be undone too (cr M1). Every part is undone with `git apply -R --unidiff-zero`;
- **a rename** is paired by `-M`: only its content change is a part, never a deleted old file and a
  new one (r1 M6);
- **binary and mode-only parts** (`wholeFileLabel`) are undone as one part, as in C11.

These are left out:
- housekeeping and agent-instruction paths, as C11 leaves them out, and Proofbound's own
  `.proofbound/task` file;
- submodule pointers (gitlinks);
- **dependency lock files** (P14 `isLockFile`): hundreds of `-U0` hunks that no test notices one by
  one, which would spend the budget before any code part (r1 M5). Generated and vendored files are
  not recognised and are swept like any file; the report's skipped and not-noticed groups show them;
- **test paths:** `tests.json`'s `paths` with `--tests-from-repo`. With `--tests`, a path is a test
  path when (case-sensitive, r1 L3):
  - a folder in it is `test`, `tests`, `Tests`, `__tests__` or `testdata` (not `spec`, which names
    real packages such as `api/spec/`); or
  - its base name's stem ends in `_test`, `.test` or `.spec` (`a_test.go`, `b.test.ts`), or it is
    `*_spec.rb`, `test_*.py`, `tests.py`, `conftest.py`, `*Test.java`, `*Test.kt` or `*Tests.cs`.

  The report prints that rule. A rename whose old or new path is a test path is left out;
- **parts that change only comments, blank lines or formatting** are counted as *skipped*, not run:
  - **blank-only:** every removed and added line is blank;
  - **formatting-only** (r1 H5): as many lines removed as added, compared line by line; each pair is
    equal once runs of whitespace are one space; no line of the pair holds a quote (`"`, `'` or a
    backtick) unless the two are identical; and, for an extension where indentation is code (`.py
    .yaml .yml .hs .nim .coffee .pug .sass .fs`, `Makefile`, `*.mk`), the leading whitespace is
    unchanged;
  - **comment-only** (r1 M2): every changed line, trimmed, is blank or starts with a comment marker
    for the file's extension: `//` or `/*` for `.go .js .mjs .cjs .ts .tsx .jsx .java .kt .c .h .cc
    .cpp .hpp .cs .rs .swift .scala .php`; `#` for `.py .rb .sh .bash .yaml .yml .toml`; `--` for
    `.sql .lua`. A line starting `*` counts only while a `/*` opened on an earlier line of the part
    is still unclosed (so `*p = v` is code, also after a one-line `/* x */`, cr M2). A line with code after its `*/` is code. A line starting with a directive is never a
    comment: `//go:`, `// +build`, `// #cgo`, `//export`, `//line`, `//nolint`, `#!`, `# -*-`,
    `# type:`, `# noqa`, `# pragma`, `# frozen_string_literal`, `# encoding`, `# coding`,
    `/* eslint`, `// eslint`, `// @ts-`, `/* @ts-`, `/// <reference`, `// prettier-ignore`,
    `# shellcheck`. A file with any other extension is never comment-skipped.

  The heuristic is lexical, so a part that is code but looks like a comment is skipped. The report
  says so in its limit line.

There is **no 20-part cap** (C11's `testsMaxHunks`): the time budget bounds the sweep instead.

## 3. How it runs

- **Never in the working tree.** The copy is the snapshot's index checked out
  (`git checkout-index -a -f --prefix=<tmp>/`, with the snapshot's environment) into a temporary
  directory, with no `.git`. It holds every tracked file and every untracked file git does not
  ignore, as they are in the working tree; `export-ignore` and `export-subst` do not apply, as they
  would with `git archive` (r1 M4). Ignored files (`node_modules`, `.venv`, `.env`) are not in it,
  and Git LFS files are what the snapshot holds. Every run gets a fresh copy, as in C11.
- **The temporary directory must be outside the repository.** When `TMPDIR` points inside it,
  symlinks resolved, `task check --tests` refuses before it takes the snapshot: "the temporary
  directory … is inside the repository; set TMPDIR to a folder outside it" (r1 L4, cr L1).
- **The repository's own filters run.** As P14's snapshot runs the clean filters, the checkout runs
  the smudge filters (`filter.*.smudge`, `process`), from the repository. A Git LFS smudge may fetch
  into `.git/lfs`; that is git's cache, the one write outside the temporary directory (cr L3).
- **Interrupts** (r1 H2). `task check` installs its SIGINT and SIGTERM handler
  (`signal.NotifyContext`) before it takes the snapshot. An interrupt cancels the context, which
  kills the running test command's process group (`Setpgid`, so a terminal's Ctrl-C reaches it only
  through proofbound). The sweep checks `ctx.Err()` before and after every run: a cancelled run is
  never a result, so a killed run can never read *noticed*. The temporary directories are removed,
  no report is printed, and `task check` exits **130**, whether the interrupt came during the
  snapshot, the diffs or the sweep (cr L2), with "interrupted; the temporary copy was
  removed and nothing in your repository changed". A `kill -9` of proofbound cannot touch the
  working tree, the index or the object store, but it leaves the temporary directory and the test
  command's process group, which has its own group id, behind.
- **Order** (C11's, from `runSweep`): the baseline, each part undone in path and line order, the whole
  change undone, then the baseline again.
- **A failing baseline** stops the sweep: nothing can be learned from red tests. `task check` prints
  the Scope Report, then the tests line with `baseline: failed` and "nothing can be learned from a
  failing baseline. The copy holds your tracked files and the untracked files git does not ignore
  (no node_modules, .venv or .env): fix the tests or the command, then run this again". Every part
  reads *could not judge (not run: the baseline did not pass)*. It exits **4**. A baseline that
  times out reads `baseline: timed out`, "the baseline run timed out, so nothing can be learned",
  and exits **4** too (r1 M8). The sweep's runner knows pass, fail and timeout only, so no exit
  status is printed.
- **An unreliable baseline** (passes first, fails when run again unchanged) prints every part as
  *could not judge*, with "the tests failed when run again unchanged: they depend on state or order",
  and exits **4**.
- **Time** (r1 H2, L2). The budget is a wall-clock check between runs, never a context deadline (a
  deadline would turn the running part into a timeout, which C11 counts as noticed). Before each
  part's run the sweep reads the clock (`sweepOpts.now`, which tests replace). Once the budget has
  run out, every remaining part is *could not judge (time ran out)*, the whole-change undo is not
  run and reads *could not judge (time ran out)*, and the second baseline still runs (its result is
  needed to trust the rest). So the wall time can exceed the budget by the run in progress plus the
  second baseline, each up to the single-run limit. A first baseline that alone exceeds the budget
  still counts; then no part runs.
- **Progress** goes to standard error after each run (`tests: run 3 of about 9, 1m40s`), whatever
  the output format: standard output holds only the report (r1 L1).
- **It runs the user's own code,** on the user's machine. The tests section says so.

**The shared sweep** (r1 M1). C11's `runSweep` body becomes `sweepExport(ctx, export, cfg, units,
whole, applyFlags, res, tell, sweepOpts)`, and `runSweep` calls it with C11's values. What differs
between the two callers is all in its parameters:

| | C11, P8 re-check, P13 (`runSweep`) | P15 (`runTestNotice`) |
|---|---|---|
| export | `git archive <commit>` with the repository's environment | `checkout-index` on the snapshot |
| units | `unitTestsUnits`: per hunk, 20-part cap (`testsMaxHunks`), tests by `inArea(cfg.Paths)` | `noticeUnits`: §2's parts, no cap, tests by §2's rule |
| apply flags | none | `--unidiff-zero` (split parts have no context) |
| deadline (`sweepOpts`) | none (zero value) | start + `--max-minutes` |
| progress (`tell`) | C11's lines | P15's counter |

With the zero `sweepOpts` the sweep behaves exactly as before, and the cancel check of §3 applies to
both (a cancelled C11 run returns an error instead of a wrong "caught"). The calibration is C11's own
tests (`tests_test.go`, including the 20-part cap), the P8 re-check's (`p8_promises_test.go`) and
P13's, unchanged and passing.

## 4. Output

After the Scope Report's sections, before its limit lines:

```
tests  pytest -q        baseline: passed (41 s)        runs your own command on this machine, in a temporary copy

7 parts changed      noticed by a test: 4      NOT NOTICED: 2      could not judge: 1      skipped: 0

not noticed  (undoing each of these left every test passing)
  src/components/CopyButton.tsx  lines 30-38     + if (!navigator.clipboard) { fallbackCopy(text) }
could not judge
  src/components/CopyButton.tsx  lines 52-55     time ran out
undoing the whole change: noticed

A noticed part can still hide a bug. This shows what your tests ignore, not that the rest is right.
Comments and formatting are recognised by their look; test files are not undone (test paths: <rule>).
```

- Parts are listed by their result, in four groups: `not noticed` (parts of kind added or changed),
  `not noticed, removed lines  (restoring each of these left every test passing)` (kind removed:
  restoring old code rarely breaks a test, so these are read apart, r1 M6), `could not judge` and
  `skipped`, each with its reason. Noticed parts are counted, never listed.
- Paths, excerpts and the echoed command are printed through P14's `excerpt` and `printableUnit`, so
  a control character in them cannot reach the terminal (r1 L6).
- The whole-change line reads `noticed`, `NOT NOTICED (your tests pass without this change)`, or
  `could not judge (<reason>)`. It is absent when the baseline did not pass.
- `--json` adds a `tests` object to `proofbound.task-check.v1`. The addition is additive (P14 §3.5: a
  reader ignores fields it does not know), so the schema name is unchanged (r1 L6). It holds
  `command`, `source` (flag | repo), `test_paths`, `note`, `baseline` (passed | failed | timed out |
  unreliable), `baseline_seconds`, `whole` (noticed | not noticed | could not judge | not run),
  `whole_reason`, the four counts, and every part with `path`, `lines`, `excerpt`, `kind` (added |
  removed | changed; not for skipped parts), `result` and `reason`.

**Result mapping** (r1 M3), from the sweep's result for a part to the report's:

| Baseline | Sweep result | Report | Reason |
|---|---|---|---|
| unreliable | any | could not judge | the tests failed when run again unchanged: they depend on state or order |
| failed or timed out | any | could not judge | not run: the baseline did not pass |
| passed | caught (a test failed) | noticed | — |
| passed | timeout with the part undone | noticed | (as in C11: the change made the tests hang) |
| passed | not caught | not noticed | — |
| passed | out of time | could not judge | time ran out |
| passed | undo failed | could not judge | the undo did not apply cleanly |
| — | (skipped by §2) | skipped | blank lines only, formatting only, or comments only |

The whole change maps the same way.

**Exit codes** (P14's, plus two):
- `0`: the report was printed;
- `3`: `--strict` with anything outside scope, checked after the tests;
- `4`: a failing, timed-out or unreliable baseline. It takes precedence over 3: with both, the exit
  is 4 and the report still shows what is outside scope (r1 M8);
- `130`: interrupted (§3), with no report;
- `1`: an error;
- `2`: a usage error.

Not-noticed parts never change the exit code. P15 is information, not a gate.

## 5. Invariants (proposed CLI-INV rows)

- **CLI-INV-194 (§1, §2):** `task check --tests '<cmd>'` (or `--tests-from-repo`, read from
  `tests.json` at the task's base) undoes each part of the diff from the task's base to the
  working-tree snapshot: a hunk, or a blank-line block of a hunk that only adds lines. It leaves out
  housekeeping, agent-instruction, test and lock-file paths, and counts comment-only, blank-only and
  formatting-only parts as skipped. There is no part cap.
- **CLI-INV-195 (§3):** every run is in a fresh temporary copy of the snapshot outside the
  repository. Nothing P15 itself writes is in the working tree, the index or the object store, on
  success, on error or on interrupt; the person's test command can write wherever its own paths
  reach (r1 L5). With the zero `sweepOpts`, the shared sweep is C11's unchanged.
- **CLI-INV-196 (§3, §4):** a failing, timed-out or unreliable baseline exits 4, before 3. An
  interrupt exits 130 with no report, and a cancelled run is never a result. When the time budget
  runs out, the remaining parts and the whole change read *could not judge (time ran out)*.
  Not-noticed parts never change the exit code.
- **CLI-INV-197 (§0, §4):** the tests section never prints "mutation testing", "proves", "tests are
  good" or a team verdict word (whole words, case-sensitive), and always prints its two limit
  lines.

## 6. Tests (derived from §5)

- `TestTestNoticeParts`: a scripted repository with uncommitted work holds:
  - one part a test checks (noticed);
  - one untested part (not noticed);
  - one test that cannot fail (a tautological assert: its code part not noticed);
  - a comment-only part and a formatting-only part (skipped);
  - an edit to a test file (not undone).

  The new code is an untracked new file with a tested and an untested branch, separated by a blank
  line, so the split of §2 is what makes the untested branch its own part (r1 H3). It asserts
  exactly those results. **Positive control:** a test command that fails whenever the code differs
  from the snapshot must make every part that is run noticed, and the whole change noticed.
  **Neutral control:** `true` as the command must make every part that is run not noticed, and the
  whole change not noticed (r1 L10). Skipped parts and test paths are not run in either.
- `TestTestNoticeUntouched`: the index bytes, `git status`, `git count-objects` and a hash of every
  working-tree file are equal before and after a run, an erroring run and a cancelled run, with a
  stale stat entry in the index before each (the positive control for `--no-optional-locks`, r1 H4).
  The cancel happens mid-sweep through the context, with a test command that sleeps; it must return
  the interrupt, not a report.
- `TestTestNoticeBaseline`: a failing baseline exits 4 and runs no part. A flaky command (fails on
  its second run) reads unreliable and exits 4. With `--strict` and a file outside scope, a failing
  baseline still exits 4.
- `TestTestNoticeBudget`: with `noticeNow` replaced by a fake clock that each run advances, parts
  after the deadline and the whole change read *could not judge (time ran out)*, and the second
  baseline still runs.
- `TestTestNoticeFromRepo`: `--tests-from-repo` uses `tests.json`'s `run` and `paths` at the task's
  base, and notes a change made since; with none it is refused; `--tests` with `--tests-from-repo`,
  and `--max-minutes` alone, are usage errors.
- `TestTestNoticeRules`: the skip and test-path rules of §2, each with a case that must be skipped
  and one that must not (`*p = v`, `/* x */ f();`, `//go:build`, a Python re-indent, a string
  literal's spaces, `api/spec/x.go`, `conftest.py`).
- `TestTestNoticeNewFile`: a new file's blocks are separate parts, each undone alone.
- `TestTestNoticeWords`: no output contains the forbidden words. **Positive control:** the check
  fails on a string that does; "improves" does not.
- The C11, P8 re-check and P13 tests pass unchanged (the shared sweep's calibration).

## 7. Payoff (Law 11)

`docs/releases/p15/demo-test-notice.sh [workdir]` runs a small repository (shell or Go, whatever the
runner has) with a Quick Task:
- an "agent" adds a feature in a new file with a real test, an untested branch and a test that
  asserts nothing;
- `task check --tests '<cmd>'` lists the untested branch and the tautology's code as not noticed;
- a red baseline exits 4;
- `git status` and the working tree are unchanged;
- it prints DEMO PASSED, on a plain, a Spec Kit and an OpenSpec repository.

## 8. Non-goals

- Mutating anything other than the change's own hunks.
- Remembering a test command outside `tests.json`.
- Running tests remotely, in parallel, or in a sandbox stronger than C11's copy.
- Making not-noticed parts a gate.

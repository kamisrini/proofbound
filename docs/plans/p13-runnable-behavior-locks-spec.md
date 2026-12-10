# Spec: runnable behavior locks (P13)

**Status:** draft 1, 2026-12-10, for non-author review round 1 (Law 11: at most two spec rounds).

Decision: `VD-p13-runnable-behavior-locks-2026-12-10` (option A: Proofbound runs the lock and judges
the rewrite, the client's own agents do the rewriting, no model call in tests or runtime). DoD:
[ROADMAP.md](../../ROADMAP.md) "P13 — Runnable behavior locks". Intent: `CI-runnable-behavior-locks-915n5x`.
**Contract rows (proposed):** CLI-INV-181..186 and W-INV-19. Builds on:
- tests that can fail, i.e. the hunk-undo sweep (`kernel/internal/cli/tests.go`, CLI-INV-66..68);
- the earned fast lane: protected CI keys, the override, the bench ([p9-fast-lane-spec.md](p9-fast-lane-spec.md));
- living promises: "PROVEN, code changed since" ([p8-living-promises-spec.md](p8-living-promises-spec.md));
- person-committed trust inputs (`fastLanePersonVersionAt`, `kernel/internal/cli/fastlane.go`).

## 0. The problem

**In 2028** agents rewrite whole modules overnight: dependency upgrades, language migrations,
performance rewrites. A rewrite of 3,000 lines that changes nothing a user can observe is the most
valuable kind of agent work, and the kind a line-by-line review handles worst. Either the reviewer
skims, and the signature is a rubber stamp, or the rewrite waits for days and agents stop doing it.

The vision's answer (vision-2028 §"behavior lock") is that what must stay true is pinned in a form a
machine runs. Code may be replaced freely between locks. A rewrite is accepted when the lock still
passes, and an intended change of behavior is a person's change to the lock, never to the code.

**Two failures a lock must not have:**
1. **A weak lock waves anything through.** A lock whose tests barely touch the code passes every
   rewrite, including broken ones. So a lock is a judge only when it is shown to catch broken versions
   of the very code it is judging: its **detector power**, measured on the rewrite (§3).
2. **The rewrite weakens its own judge.** The agent controls the rewrite's files. If it could edit
   the lock's tests or recorded outputs, the lock would judge nothing. So everything the lock runs
   comes from a person's commit, not from the rewrite (§1, §2).

**What a lock never does:** write or repair code, or call a model. The client's agents produce
rewrites with their own tools and tokens. Proofbound's tests, demo and runtime make no model call
(the decision's rule 3); a test that needs one is a defect.

**Threat model.** As P9 (§0 there): the author agent may be adversarial. It controls the rewrite's
files and commit message. It does not control main's person-committed files, a person's key or the
CI job's key. Residual risks are in §8.

## 1. The lock file (CLI-INV-181)

A lock is `.proofbound/locks/<name>.json`, `<name>` matching `[a-z0-9][a-z0-9-]{0,62}`. It is a
**trust input**: read at a commit `X` as the person's version at `X^1` with `fastLanePersonVersionAt`,
so a version committed by an agent-named or machine-signed commit is skipped, exactly as P11's
outcome policy is read. Unknown fields are refused.

```json
{
  "schema": "proofbound.lock.v1",
  "area": ["src/billing/**"],
  "checks": ["tests/billing/**"],
  "build": "go build ./...",
  "run": "go test ./tests/billing/...",
  "cases": [
    {"name": "invoice-totals", "run": "go run ./cmd/billing totals testdata/invoices.csv"}
  ],
  "mutants": 30,
  "floor_percent": 80,
  "timeout_seconds": 300
}
```

- `area`: the code the lock governs, as area patterns (`checkAreaPattern`), non-empty. A rewrite is
  judged by this lock only for files in its area (§4).
- `checks`: the paths the lock's tests and fixtures live at, area patterns, possibly empty. They must
  not overlap `area`: a file both governed and governing is refused.
- `build`: one line, run before every mutant (§3) to tell a broken build from a caught behavior.
  Required. It should fail on code that does not compile or parse (`go build ./...`,
  `tsc --noEmit`, `python -m compileall -q src`). The docs say so; Proofbound cannot check it.
- `run`: the lock's test command, one line. It must exit 0. Optional when `cases` is non-empty.
- `cases`: up to 32 named commands, `name` as `<name>` above, each one line. A case passes when its
  exit status and its standard output are byte-identical to the recorded ones (§1.1); standard error
  is ignored. Cases are what make a lock **language-neutral**: a migration from one language to
  another can keep `cases` unchanged where unit tests cannot be kept. At least one of `run` and
  `cases` is required.
- `mutants`: how many mutants to try, 10..100, default 30.
- `floor_percent`: the detector-power floor, 50..100, default 80.
- `timeout_seconds`: per command, as `tests.json`'s (1..3600, default 300).

### 1.1 Recorded outputs

Each case's expected result is `.proofbound/locks/<name>/<case>.out`, holding the exit status on its
first line (`exit 0`) and then the exact standard output, at most 1 MiB. It is part of the lock: read
from the same person's commit as the lock file, never from the judged commit.

`proofbound lock record <name> [--commit C]` runs each case on `C` (default HEAD) and writes the `.out`
files for a person to review and commit. It runs the cases twice and refuses when the two runs differ
(a case whose output depends on time or randomness can never be a lock). It writes files only; it
commits nothing.

### 1.2 The lock's commit

For a judged commit `X`, the **lock's commit** `L` is the person's commit that last changed
`.proofbound/locks/<name>.json` or anything under `.proofbound/locks/<name>/`, as of `X^1`. The frozen
inputs of a run at `X` are, all at `L`: the lock file, its `.out` files, and every file under `checks`.

## 2. Running a lock (CLI-INV-182)

`proofbound lock run <name> [--commit X]` judges `X` (default HEAD). It reuses the sweep's machinery
(`runSweep`: an exported tree with no `.git`, a fresh copy per run, `testsEnv`, a group kill on timeout):

1. Export `X`'s tree, then **overlay the frozen inputs from `L`**: every path under `checks` is
   replaced by `L`'s version, and a path under `checks` that exists at `X` but not at `L` is removed.
   So the rewrite cannot change, add or delete a test the lock runs.
2. Run `build`, then `run`, then each case. Any failure, timeout or difference is **FAIL**, naming the
   first thing that differed (for a case: the first differing line of its output).
3. Run `run` and the cases a second time, unchanged. A different result is **unreliable**: the run is
   FAIL with that reason, as the sweep's `testsUnreliable` is.
4. Measure detector power on `X` (§3). Below `floor_percent`, or too few valid mutants, is **WEAK**.

The result is one of **HELD** (everything passed and power met the floor), **FAIL** or **WEAK**. Only
HELD can stand for a review (§4). A lock with no person's version at `X^1` is "no lock", never a pass.

`lock run` prints a person-readable result and writes nothing. `lock run --json` prints the record
body of §4.1, unsigned.

## 3. Detector power: catching broken versions of the code being judged (CLI-INV-183)

The existing floor (CLI-INV-66..68) undoes each hunk of one change. A lock judges a whole area, so it
needs mutants of the code **as it stands at `X`**, the rewrite, not the code the lock was written for.
This is the point: a rewrite that adds code paths the lock never exercises lowers its own power and
cannot be HELD.

**The mutant.** One mutant deletes one line of a file in `area` at `X`. A line is a candidate when it
contains at least one letter or digit, so lines that are only braces, brackets or blank are skipped.
Deleting a line is language-agnostic and needs no parser; it is the same family of change as a hunk
undo.

**Which lines.** Candidates are ordered by `sha256(lock file bytes at L || X || path || line number)`
and the first `mutants` are taken, at most 5 per file so one large file cannot fill the sample. The
order is fixed by its inputs, so anyone can reproduce a run.

**What counts.** Each mutant runs on a fresh copy with the frozen inputs:
- `build` fails: **invalid**, not counted (it broke the syntax, not the behavior).
- `build` passes and `run` or a case fails or times out: **caught**.
- everything passes: **not caught**.

**Power** is caught / (caught + not caught), shown as both the fraction and the percent. It is WEAK
when the valid count is below 10 (too few to judge: a lock is never HELD by absence of evidence) or
below `floor_percent`. A line whose deletion changes nothing observable (a log line, a cache) counts
as not caught. That makes power a conservative, lower-bound measure, and the docs tell users to keep
such lines outside `area` or to accept the lower number.

**Cost.** One run costs `2 + valid_mutants` executions of the tests, plus one `build` each. With the
default 30 mutants that is about 32 test runs. `lock run` prints the count before it starts. There is
no model in this loop; its cost is CPU time on the client's own runner.

## 4. When a held lock counts as the review (CLI-INV-184)

A HELD lock stands for the review of a commit only when **all** of these hold:
1. Every code file `X` changes (the same files `testsUnits` counts: not housekeeping, not test paths)
   is inside the `area` of a lock that is HELD at `X`. A commit that also changes anything else gets
   a normal review; the lock results are shown to its reviewer as evidence.
2. `X` changes nothing under any of those locks' `checks` and nothing under `.proofbound/locks/`.
   Changing what judges you is a change of behavior, and goes to a person.
3. Every promise `X` claims is already PROVEN at `X^1` (P8's states). **A lock carries a promise's
   state forward; it never proves anything new.** A commit claiming a promise not yet proven needs a
   promise review as today.
4. A signed lock record for `X` (§4.1) exists, is HELD, and its inputs match the repository: the same
   `X`, the same `L` and the same digests of the frozen inputs, recomputed by `check`.
5. The record is signed by a key that is not the commit's author or co-author key, and is not an
   `ag-` key. It may be a person's key or an `fl-` key; the docs recommend the protected CI job of P9
   §4.1, which needs no model for this.

`check` never runs the lock: it reads the signed record and checks its inputs (rule 4). The run is
reproducible with `proofbound lock run <name> --commit X`.

### 4.1 The lock record

`proofbound lock seal <commit> --key <name>` runs every lock whose area holds a code file of the
commit (as `lock run`), then writes and signs
`docs/verification/verdicts/LOCK-<sha12>.json`, schema `proofbound.lock-review.v1`, one record per
commit:

```json
{
  "schema": "proofbound.lock-review.v1",
  "commit": "<40 hex>",
  "locks": [
    {
      "name": "billing",
      "lock_commit": "<40 hex>",
      "frozen_sha256": "<64 hex: digest of the lock file, its .out files and checks at L>",
      "result": "HELD",
      "reason": "",
      "mutants": {"tried": 30, "invalid": 2, "caught": 25, "not_caught": 3},
      "power_percent": 89,
      "floor_percent": 80
    }
  ]
}
```

It is signed and verified as `TESTS-` records are (`signRecord` and `verifyRecord`: flat fields, with
`locks` carried as one canonical-JSON string field, and `by`, `at` and `key` as there). It is read at
HEAD against HEAD's declared keys, as `readTestsRecord` reads its record. `check` counts it where it
counts signed reviews today (`signedReviewsReason` in `signed_reviews.go`): a commit meeting §4's
rules has its claimed targets satisfied by the lock record instead of a requirement review. The spec
round should confirm that this is the right seam.

### 4.2 A person always governs

- The Review bench lists every lock-accepted commit under **Accepted by a behavior lock**, each with
  its locks, their power and **Override: review it yourself**, as P9's fast-lane section does.
- A person's review of the same commit governs. A NEEDS_WORK review of a lock-accepted commit means
  the lock missed a defect: `report locks` marks that lock **missed a defect at `<sha>`**. It stays
  marked until a person changes the lock, and while it is marked it cannot stand for a review.
- A lock review never earns, closes or pauses an agent's fast lane. Lanes are earned from people's
  reviews (P9), and a lock is not one.

## 5. Where it shows (CLI-INV-185, CLI-INV-186, W-INV-19)

- **`check`:** a lock-accepted commit reads `REVIEWED by behavior lock billing (held, power 25/28 = 89% ≥ 80%)`.
  A commit whose lock record is FAIL or WEAK, or whose inputs do not match, is not reviewed by it and
  says why in one line.
- **Living promises (P8):** a PROVEN promise whose proven code changed only in lock-accepted commits
  reads **PROVEN, code changed since (behavior lock held)**, naming the locks. The state vocabulary
  does not change.
- **`proofbound report locks [--json]`:** each lock at HEAD with its area, its lock commit, its last
  record's result and power, and "missed a defect" marks.
- **Review bench and Audit room:** the section of §4.2; the Audit room's commit evidence shows the
  lock record.
- **Warranty (W-INV-19):** a v3 body gains the review kind `lock`, naming the lock record with its
  digest and, per lock, its name, lock commit, power and floor. A `lock` kind never names a verifier
  model. Clone verification (`warranty verify --repo`) recomputes the inputs as `check` does and
  refuses on any mismatch.

## 6. Built for 2028 volume

- A rewrite is judged in time proportional to the test suite × mutants, not to its size in lines, and
  needs no person unless it changes behavior or the lock is weak.
- Mutants are capped per lock and per file. `check` reads records and never runs tests, so a fleet's
  CI pays for each run once.
- Locks compose: a module with several locks is accepted when every changed file is under a HELD one.

## 7. Not in P13

- Producing or repairing code (options B and C of the decision). `proofbound regenerate` stays a
  possible later phase on the client's own key.
- Mutation operators beyond line deletion (operator swaps, constant changes). Line deletion is the
  floor; richer operators can raise power estimates later without changing the record's shape.
- Recorded production traces as lock cases (vision's third lock layer). Cases today are commands with
  recorded output; P11's production records could feed them later.
- The P7 internal lock (`kernel/internal/twin`) stays as it is; P13 does not migrate it.

## 8. Residual risks (documented, not fixed)

- **The rewrite's own code runs the lock** (as P9 §4.1). Code that detects it is under test, or
  prints hard-coded expected outputs, can fool `run` and `cases`. Power on the rewrite limits this:
  code whose logic is gone has few lines whose deletion the cases notice, unless the hard-coding is
  itself spread over many lines. A person's override and the "missed a defect" mark are the backstop.
- **Line deletion is not full mutation testing**, as the existing floor's basis text says: a lock can
  catch every deleted line and still miss a subtle wrong constant. Power is a lower bound on
  weakness, not a proof of strength.
- **The `build` command is the user's.** `true` as `build` makes syntax-breaking mutants count as
  caught and inflates power. The docs say so, and `report locks` prints each lock's `build`.
- **Deterministic sampling is predictable.** An author who knows the sample could keep sampled lines
  well covered and the rest not. At 2028 volume a per-run random seed would make records
  unreproducible; this is accepted for P13 and revisited if a gamed lock is ever seen.

## 9. Tests (planned; each must fail with its fix removed)

All tests use committed fixtures and the existing test helpers. **None calls a model** (decision rule 3).
- `TestLockFile`: schema, name and pattern rules, `checks` overlapping `area` refused, at least one of
  `run` and `cases`, bounds on `mutants`, `floor_percent` and `timeout_seconds`, unknown fields refused.
- `TestLockTrustInput`: a lock changed in an agent-named or machine-signed commit is ignored; the
  person's version at `X^1` is used; no person's version means "no lock".
- `TestLockRecord`: `lock record` writes `.out` files; a case with different output on two runs is
  refused.
- `TestLockFrozenInputs`: a rewrite that edits, adds or deletes a file under `checks`, or edits a
  `.out` file, is judged with `L`'s versions; the edit does not change the result.
- `TestLockHeld`: fixture repository with a small module, its lock and three rewrites:
  - a faithful rewrite (different code, same behavior) is HELD;
  - a behavior-changing rewrite is FAIL, naming the case and the first differing line;
  - a rewrite that adds an unexercised code path is WEAK.
- `TestLockMutants`: candidate selection skips punctuation-only lines, is capped per file, is
  identical across runs with the same inputs and differs when `X` differs; a mutant breaking `build`
  is invalid; fewer than 10 valid is WEAK. Calibration controls (Law 9): deleting a line every case
  depends on must be caught (positive control); deleting a comment-like line with letters must not
  be caught (neutral control).
- `TestLockUnreliable`: a `run` that passes once and then fails makes the result FAIL as unreliable.
- `TestLockAccepts`: each of §4's five rules, one fixture per rule failing it, is not accepted;
  all five holding is accepted.
- `TestLockOverride`: a person's NEEDS_WORK on a lock-accepted commit governs and marks the lock;
  the marked lock no longer accepts; a person's change to the lock clears the mark.
- `TestLockSurfaces`: `check`'s line, `report locks [--json]`, the P8 phrase, the bench section.
- `TestWarrantyLockKind` (warranty package): the `lock` kind's shape; v1 and v2 refuse it; clone
  verification refuses a changed frozen digest.

## 10. Payoff (Law 11)

`docs/releases/p13/demo-behavior-lock.sh` on a real repository it creates under
`$HOME/projects/p13-lock-demo`:
1. A person writes a small billing module with tests and one case, commits the lock and records its
   outputs.
2. An agent commit rewrites the module (committed fixture code, written by hand, no model) with the
   same behavior. `lock seal` records HELD and `check` shows it reviewed by the lock.
3. An agent rewrite that rounds differently fails, naming the invoice line that changed.
4. An agent rewrite that edits the lock's test to match its new behavior is still judged by the
   person's test, and fails.
5. A lock with no cases and a test that asserts nothing is WEAK, and `check` refuses to accept by it.
6. A person changes the lock to the new rounding, and the same rewrite is now HELD.
It prints DEMO PASSED.

## 11. Contract rows (proposed)

| Row | Statement |
|---|---|
| CLI-INV-181 | The lock file `.proofbound/locks/<name>.json` (§1): schema, fields and bounds; a trust input read as the person's version at `X^1`; recorded outputs under `.proofbound/locks/<name>/` from the same commit; `lock record` refuses a case whose output differs between two runs |
| CLI-INV-182 | `lock run` (§2): frozen inputs from `L` overlay the judged tree; build, run, cases, a second run; HELD, FAIL or WEAK with the first difference; no person's lock is never a pass |
| CLI-INV-183 | Detector power (§3): line-deletion mutants on `X`'s area, deterministic sample capped per file, build failures invalid, fewer than 10 valid or below the floor is WEAK |
| CLI-INV-184 | A held lock stands for a review only under §4's five rules; `check` verifies the signed `LOCK-` record's inputs and never runs tests |
| CLI-INV-185 | A person governs (§4.2): bench override; NEEDS_WORK marks the lock until a person changes it; lock reviews never touch fast lanes |
| CLI-INV-186 | Surfaces (§5): `check`'s line, P8's "(behavior lock held)", `report locks [--json]`, bench and Audit room |
| W-INV-19 | The v3 `lock` review kind (§5), refused by v1 and v2, verified against a clone |

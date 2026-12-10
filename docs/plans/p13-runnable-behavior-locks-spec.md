# Spec: runnable behavior locks (P13)

**Status:** draft 2, 2026-12-10, for non-author review round 2 (Law 11: the last spec round). Round 1
returned NEEDS_WORK: 9 HIGH, 7 MED and 6 LOW. Every HIGH and MED is folded in (marked "r1"), as are
the definitional LOWs L1, L2, L3 and L6. L4 (OV/RR wording elsewhere) and L5 (power dilution by
padding) are recorded in `DEF-P13-SPEC-LOWS-001`.

The biggest change from draft 1 (r1 H1): a lock does not enter `check` as a new kind of record. It
enters as P9's fast lane does: an **obligation verdict signed by an `fl-` key**, routed by
`signedReviewsReason` to rules of its own. That verdict cites a signed lock record, and only an `fl-`
key in a protected CI job may sign it. A person who wants to accept a rewrite reviews it as today.

Decision: `VD-p13-runnable-behavior-locks-2026-12-10` (option A: Proofbound runs the lock and judges
the rewrite, the client's own agents do the rewriting, no model call in tests or runtime). DoD:
[ROADMAP.md](../../ROADMAP.md) "P13 — Runnable behavior locks". Intent: `CI-runnable-behavior-locks-915n5x`.
**Contract rows (proposed):** CLI-INV-181..187 and W-INV-19. Builds on:
- tests that can fail, i.e. the hunk-undo sweep (`kernel/internal/cli/tests.go`, CLI-INV-66..68);
- the earned fast lane: the three-job CI split, `fl-` verdicts, spot checks and the override
  ([p9-fast-lane-spec.md](p9-fast-lane-spec.md) §4.1, §5, §6);
- living promises ([p8-living-promises-spec.md](p8-living-promises-spec.md));
- person-committed trust inputs (`fastLanePersonVersionAt` and `trustPath`, `kernel/internal/cli`).

## 0. The problem

**In 2028** agents rewrite whole modules overnight: dependency upgrades, language migrations,
performance rewrites. A rewrite of 3,000 lines that changes nothing a user can observe is the most
valuable kind of agent work, and the kind a line-by-line review handles worst. Either the reviewer
skims, and the signature is a rubber stamp, or the rewrite waits for days and agents stop doing it.

The vision's answer (vision-2028 §"behavior lock") is to pin what must stay true in a form a machine
runs. Code may be replaced freely between locks. A rewrite is accepted when the lock still passes, and
an intended change of behavior is a person's change to the lock, never to the code.

**Three failures a lock must not have:**
1. **A weak lock waves anything through.** So a lock is a judge only when it is shown to catch broken
   versions of the very code it judges: its **detector power**, measured on the rewrite (§3).
2. **The rewrite weakens its own judge.** The agent controls the rewrite's files. So everything the
   lock runs comes from people's commits, path by path (§1.2), and the rewrite may change nothing
   but the locked code (§4 rule 1).
3. **The rewrite fools its judge from inside.** The rewrite's code runs the tests, so it can detect
   that it is being tested or print the expected answers. So each run carries controls that must
   *not* be caught, people spot-check a sample of lock-accepted commits, and the residual risk is
   stated plainly (§3.2, §4.3, §8).

**What a lock never does:** write or repair code, or call a model. The client's agents produce
rewrites with their own tools and tokens. Proofbound's tests, demo and runtime make no model call
(decision rule 3); a test that needs one is a defect.

**Threat model.** As P9 §0: the author agent may be adversarial. It controls the rewrite's files and
its commit message. It does not control what people commit, a person's key, or the CI job holding the
`fl-` key. Residual risks are in §8.

## 1. The lock file (CLI-INV-181)

A lock is `.proofbound/locks/<name>.json`, where `<name>` matches `[a-z0-9][a-z0-9-]{0,62}`. Unknown
fields are refused.

```json
{
  "schema": "proofbound.lock.v1",
  "area": ["src/billing/**"],
  "checks": ["tests/billing/**", "testdata/billing/**"],
  "build": "go vet ./... && go build ./...",
  "run": "go test ./tests/billing/...",
  "cases": [
    {"name": "invoice-totals", "run": "go run ./cmd/billing totals testdata/billing/invoices.csv"}
  ],
  "mutants": 30,
  "floor_percent": 80,
  "spot_check_percent": 10,
  "verifiers": ["fl-ci"],
  "workflow": ".github/workflows/proofbound-lock.yml",
  "timeout_seconds": 300
}
```

- `area`: the code the lock governs, as area patterns (`checkAreaPattern`), non-empty. An area that
  matches any `trustPath` (everything under `.proofbound/`, the CI workflows, `gates/`, `.claude/`,
  agent-instruction files) is invalid (r1 M2).
- `checks`: the lock's tests and fixtures, as area patterns, possibly empty. They are frozen (§1.2).
  **Overlap (r1 M2)** is decided on files, not patterns: a lock is invalid when any path in the tree
  at `X^1` or at `X` matches both `area` and `checks`.
- `build`: one line, run before every mutant to tell a broken build from caught behavior (§3).
  Required. The docs say it must fail on code that does not compile or parse (`go vet ./... && go
  build ./...`, `tsc --noEmit`, `python -m compileall -q src`). Proofbound cannot check this, and
  `report locks` prints it.
- `run`: the lock's test command, one line, which must exit 0. Optional when `cases` is non-empty.
- `cases`: up to 32 named commands. Each `name` matches the same pattern as `<name>`, and each `run`
  is one line. A case passes when its exit status and its standard output are byte-identical to the
  recorded ones (§1.1). Standard error is ignored. Cases make a lock **language-neutral**: a
  migration to another language can keep its cases where unit tests cannot be kept. At least one of
  `run` and `cases` is required.
- `mutants`: how many valid mutants to try, 10..100, default 30.
- `floor_percent`: the detector-power floor, 50..100, default 80.
- `spot_check_percent`: the share of lock-accepted commits a person is asked to check (§4.3),
  1..100, default 10.
- `verifiers`: the `fl-` keys that may sign this lock's verdicts, non-empty (§4.1).
- `workflow`: the CI workflow that holds those keys (§4.1), as P9's policy names it.
- `timeout_seconds`: per command, as in `tests.json`: 1..3600, default 300.

### 1.1 Recorded outputs

Each case's expected result is `.proofbound/locks/<name>/<case>.out`. Its first line holds the exit
status (`exit 0`), and the exact standard output follows. It is at most 1 MiB.

`proofbound lock record <name> [--commit C]` runs each case on `C` (default HEAD) and writes the
`.out` files for a person to review and commit. It runs every case twice and refuses when the two
runs differ: a case whose output depends on time or randomness can never be part of a lock. It writes
files only and commits nothing.

**A fixed environment (r1 M5).** Every command a lock runs (`build`, `run`, cases), in `lock record`
and in `lock run` alike, gets `testsEnv` plus `TZ=UTC`, `LC_ALL=C`, `LANG=C` and `HOME` set to a
directory inside the copy. That way a case recorded on a person's laptop reproduces on the CI runner.
Tool versions are the user's concern, and the docs say so.

### 1.2 Trusted inputs, path by path (r1 H7)

A lock is read at a judged commit `X` from `X^1`. Each of its inputs is read **path by path** with
`fastLanePersonVersionAt(X^1, path)`, so a commit that is agent-named or machine-signed never sets an
input. That holds even when a person's later commit touched other files of the lock:
- **the lock file** `.proofbound/locks/<name>.json`, at its person's version;
- **the frozen set**: every path that, in any commit reachable from `X^1`, lay under
  `.proofbound/locks/<name>/` or matched the person's `checks`. Each is read at its person's version.
  It is absent when a person deleted it or no person ever wrote it. An agent-added test is therefore
  never part of the lock.

`frozen_sha256` is the SHA-256 of the sorted list of `(path, blob id)` pairs of the frozen set,
together with the lock file's blob id, with a NUL after every path and every id (r1 L2). When an
agent commit is the newest to touch a frozen path, `lock run` and `report locks` print "agent edit to
a frozen input ignored: `<path>` at `<sha>`". The edit never counts.

**Fail closed (r1 M3).** A lock is **invalid** at `X` when any of these hold:
- its person's version does not parse or breaks §1's rules;
- a case has no `.out` in the frozen set;
- an `.out` is over 1 MiB or has no `exit N` first line.

An invalid lock never accepts, and it **blocks lock acceptance** of every file its area matches.
`check` names it in one line, and `report locks` says why, as P11 shows an invalid outcome policy.

## 2. Running a lock (CLI-INV-182)

`proofbound lock run <name> --commit X --seed <hex> [--json] [--out <file>]` judges `X`. It reuses the
sweep's machinery: `runSweep`'s exported tree with no `.git`, a fresh copy per run, `testsEnv` with
§1.1's fixed variables, and a group kill on timeout.

1. Export `X`'s tree. **Remove `.proofbound/` entirely** (r1 H4), so the `.out` files and keys are
   never visible to the code under test. Then **overlay the frozen set** (§1.2): each frozen path is
   written at its person's version. A path matching `checks` that is not in the frozen set is
   removed.
2. **Symlinks (r1 H9).** If `X` has a symlink at any path under `area` or matching `checks`, or as any
   parent directory of one, the result is FAIL: "symlink in a locked path". Every write Proofbound
   makes (the overlay, mutants, controls) first checks each path component with `Lstat`, and replaces
   a symlinked component rather than writing through it.
3. Run `build`, then `run`, then each case. Any failure, timeout or difference is **FAIL**, naming the
   first thing that differed: for a case, its first differing line. Standard output over 1 MiB is
   FAIL.
4. Run `run` and the cases a second time, unchanged. A different result is FAIL as **unreliable**, as
   the sweep's `testsUnreliable` is.
5. Run the controls (§3.2), then the mutants (§3.1).

The result is one of three:
- **HELD**: everything passed, every control survived, and power met the floor;
- **FAIL**;
- **WEAK**: everything passed, but power was below the floor or too few mutants were valid.

Only HELD can accept (§4). A lock with no person's version at `X^1` is "no lock", never a pass.

`--seed` comes from the seal (§4.1). For a run by hand, `lock run --seed-from <LOCK record>`
reproduces a sealed run exactly, and `lock run --try` uses a seed of zeros and says that such a run
can never be sealed. `--out` writes the **outcome**: the record's body of §4.1 without its signature,
bound to `X`, the seed and `frozen_sha256`.

## 3. Detector power (CLI-INV-183)

The existing floor (CLI-INV-66..68) undoes each hunk of one change. A lock judges a whole area, so it
needs mutants of the code **as it stands at `X`**, the rewrite. This is the point: a rewrite that adds
code the lock never exercises lowers its own power and cannot be HELD.

### 3.1 Mutants

**Candidates (r1 H9).** A candidate line is in a regular file under `area` at `X`. The file is not
binary (no NUL in its first 8 KiB) and has no symlink anywhere in its path. The line contains at
least one letter or digit, so lines that are only braces or blank are skipped. One mutant deletes
one candidate line.

**Order (r1 H5, L2).** The candidates are sorted by `SHA-256(seed ‖ path ‖ NUL ‖ line number as
8-byte big-endian)`. The seed is the sealing key's signature (§4.1). It is computed over the area's
tree, never over a commit id, so it cannot be predicted without the key, and amending the commit does
not re-roll it offline.

**Drawing (r1 M1).** Mutants are taken in that order, at most 5 per file, until `mutants` of them are
valid or `3 × mutants` have been tried. Each mutant runs on a fresh copy with the frozen set:
- `build` fails: **invalid**, not counted, and the next candidate is drawn. In Go, deleting a line
  often breaks compilation, so without replacement most Go locks would be WEAK by construction;
- `build` passes, and `run` or any case fails or times out: **caught**. A mutant stops at its first
  failure (r1 L3);
- everything passes: **not caught**.

**Power** is caught / valid, shown as the fraction and the percent. It is WEAK when fewer than 10 are
valid (a lock is never HELD on too little evidence) or when it is below `floor_percent`. A line whose
deletion changes nothing observable, such as a log line, counts as not caught. Power is therefore a
lower bound, and the docs advise keeping such lines out of `area` or accepting the lower number.

**Cost (r1 L3).** A run is the 2 baseline runs, the controls (§3.2), and up to `3 × mutants` builds
plus one test run for each valid mutant. A test run is `run` plus every case, stopping at the first
failure. With the defaults that is about 35 test runs and up to 90 builds. `lock run` prints the
estimate before it starts. No model is involved; the cost is CPU time on the client's runner.

### 3.2 Controls that must not be caught (r1 H4)

A rewrite's code can hash its own source files and fail whenever they differ. Every mutant is then
"caught", and power reads 100%. The Law 9 corollary applies at run time: every run carries **neutral
controls**, changes that cannot alter behavior, and **all of them must survive**:
- one newline appended to the end of 3 area files chosen in seed order;
- one blank line inserted before 3 candidate lines chosen in seed order, in files whose language
  ignores blank lines. Inserting before a line keeps every statement intact.

If any control is caught, the result is **FAIL**: "the tests notice changes that cannot change
behavior; the lock cannot judge this code". This defeats a whole-file hash. A hash taken after
stripping whitespace still defeats it, which is why §4.3's spot checks exist and §8 says so.

## 4. When a held lock accepts a commit (CLI-INV-184)

A lock accepts a commit `X` through **obligation verdicts**, exactly where the gate needs them (r1
H1). The readiness gate passes a commit when each target obligation has a SATISFIED verdict (OV) on
the commit and a VERIFIABLE requirement review (RR) (`kernel/internal/gates/gates.go`). A lock
supplies the OVs. It never supplies an RR, so RRs come from people's earlier reviews, as they do
today.

`X` is lock-accepted when **all** of these hold, each worked out again by `check`:
1. **Only locked code changed (r1 H6).** Every path `X` changes, of any kind, lies in the `area` of a
   lock at `X^1`. Housekeeping, tests, `tests.json` and testdata are not exempt: a commit that
   touches anything else gets a normal review, with the lock results shown as evidence.
2. **Nothing that judges it changed (r1 H6).** `X` changes no `trustPath` and no path matching the
   `checks` of any lock at `X^1`.
3. **Every lock that applies held (r1 H8).** Every lock at `X^1` whose area contains a path `X`
   changes is valid and HELD in the record, including when areas overlap. `check` works out that set
   itself. A record that leaves one out, or an invalid lock, refuses acceptance.
4. **The claim is already proven (r1 H1).** `X` carries an `Intent:` claim as every code commit must
   (a rewrite with none is UNCOVERED, `check.go`). Every target obligation of its change intent is
   **proven before `X`**: some ancestor of `X^1` has a SATISFIED OV for the same requirement
   revision and obligation that counts by today's rules and is **not** a lock verdict. **A lock
   carries a promise's state forward; it never proves anything new.** A claim on an obligation never
   proven before needs a review as today.
5. **The record and the verdicts verify (r1 H2, H3).**
   - A `LOCK-<sha12>.json` record for `X` exists at HEAD, verifies, and its seed signature verifies
     (§4.1).
   - Its `X`, its locks, each lock's `frozen_sha256` and the area tree id match what `check`
     recomputes.
   - It and the OVs are signed by one `fl-` key that is listed in every applying lock's `verifiers`
     and **declared at the base** (as `rowReason` requires of people's keys).
   - That key holds none of `X`'s roles in `commitRoles` (author, co-authors, agents, the commit's
     signer, spec owners).
   - The record's `workflow` blob equals the blob at the lock's person version, as P9's FL record
     does.
6. **No person has said otherwise (r1 M4).** No verdict on `X` is signed by a non-`fl-` key. A
   person's verdict always governs: it voids the lock's verdicts, as it voids the fast lane's (P9
   §5), and then counts, or not, by the normal rules.

When a lock verdict does not count, `check` says which rule failed and ends "ask a person to review
it".

**Routing (r1 H1).** In `signedReviewsReason`, an OV signed by an `fl-` key that cites a LOCK record
(its evidence field names `docs/verification/verdicts/LOCK-…`) is judged by these rules, not by
`fastLaneRowReason`. A lock verdict never needs an FL record, an agent lane, or P12's verifier model
checks. No model ran, so its record carries no model (r1 L6). An `fl-` OV citing both a LOCK record and an FL record is refused.

**What a lock verdict never does (r1 H1, M4).**
- It never earns, closes or pauses a fast lane (P9 lanes are earned from people's verdicts).
- It never moves P8's proof commit: lock verdicts are excluded from `proofCommits`, so P8's R stays
  at the last real proof (§5).
- It never covers other commits as a fix-forward review does (`fixforward.go`). A lock verdict judges
  exactly one commit.
- It never satisfies an RR.
- A NEEDS_WORK verdict on `X` still blocks it (GATE-INV-17), whoever signed it.

### 4.1 Running and sealing: split, as P9 §4.1 (r1 H3)

The job that holds the `fl-` key never runs the change's code. The sample workflow, shipped under
`docs/releases/p13/`, has three jobs on fresh runners:
1. **seed**: a `workflow_run` job holding only the `fl-` key. It runs main's binary:
   `proofbound lock seed --commit X`. This works out, from git alone, the locks that apply, each
   `frozen_sha256` and the area's tree id. It then signs
   `proofbound.lock.seed.v1 ‖ NUL ‖ X's area tree id ‖ NUL ‖ sorted (lock name, frozen_sha256)`.
   Ed25519 is deterministic, so the same inputs always get the same seed, which cannot be computed
   without the key.
2. **run**: an unprivileged job with no secrets. It runs `lock run` for each applying lock with the
   seed, inside a nested sandbox (a separate user or container, no network), and uploads the outcome
   bound to `X`, the seed and the digests.
3. **seal**: a `workflow_run` job holding only the `fl-` key. It runs no code of the change:
   `proofbound lock seal --commit X --from <outcome> --key <fl-key>`. Main's binary recomputes
   everything except the run results: the applying locks, the digests, the seed, rules 1–4 and the
   key's eligibility. It takes **only the outcome** on trust. It then writes and signs:
   - `docs/verification/verdicts/LOCK-<sha12>.json`, schema `proofbound.lock-review.v1`;
   - one SATISFIED OV per target obligation of `X`, citing the LOCK record, with status
     ACCEPTABLE. These land in a later commit, which changes no code.

The record is signed and verified as `TESTS-` records are, with `signRecord` and `verifyRecord`.
Fields are flat strings, and `locks` is one canonical-JSON string field (r1 L1); the new schema is
registered in `recordFields` (`acts.go`):

```text
schema   proofbound.lock-review.v1
commit   <40 hex>
tree     <area tree id at X>
seed     <hex Ed25519 signature, §4.1 step 1>
locks    [{"name":"billing","lock_commit":"<40 hex>","frozen_sha256":"<64 hex>","result":"HELD",
           "reason":"","controls":{"tried":6,"caught":0},
           "mutants":{"tried":34,"invalid":4,"caught":27,"not_caught":3},
           "power_percent":90,"floor_percent":80}]
ci_run   <run ids of the three jobs>
workflow <blob id>
by, at, key   as in TESTS- records
```

`lock_commit` is the person's commit of the lock file, shown to people; the digest is what binds.

### 4.2 A person always governs (r1 M4)

- The Review bench lists every lock-accepted commit under **Accepted by a behavior lock**, with its
  locks, their power and **Override: review it yourself**, as P9's fast-lane section does. Overriding
  is a normal review. It voids the lock verdicts (rule 6), and the person's answers decide.
- **"Missed a defect."** When a person's verdict on a lock-accepted commit is NEEDS_WORK, every lock
  that accepted it is marked **missed a defect at `<sha>`**. Only a verdict signed by a person's key
  sets the mark. While it is marked, a lock accepts nothing. The mark clears when a person commits to
  the lock's file or frozen set **after** the commit that carried the NEEDS_WORK verdict.
- Earlier commits the marked lock accepted are **flagged, not voided**: "accepted by a lock that
  later missed a defect", on the bench and in the Audit room. That is where a person looks next, as
  P9 flags "sealed by a lane since closed".

### 4.3 Spot checks (r1 H4)

A lock-accepted commit is **selected for a spot check** when the first four bytes of its seed, read as
a big-endian number, are below `spot_check_percent` % of 2³². The seed is the sealing key's
signature, so neither the author nor the sealer chooses the selection. A selected commit shows on
**Now** as "spot check: behavior lock `<name>` accepted `<sha>`" until a person reviews it. An
agreeing review closes it, and a NEEDS_WORK review marks the lock (§4.2).

**Pause.** A lock with **2 unchecked spot checks** accepts nothing further until a person clears
them, as a fast lane pauses (P9). The volume a lock can accept unseen is therefore bounded by the
attention people actually give it.

## 5. Where it shows (CLI-INV-185, CLI-INV-186, W-INV-19)

- **`check`:** a lock-accepted commit reads
  `REVIEWED by behavior lock billing (held, power 27/30 = 90% ≥ 80%, signed fl-ci)`. A commit whose
  lock verdicts do not count gives the failed rule in one line. An invalid lock gives
  "behavior lock `<name>` invalid: <why>".
- **Living promises (P8):** lock verdicts never move R. A PROVEN promise whose proven code changed only
  in lock-accepted commits since R reads **PROVEN, code changed since (behavior lock held)**, naming
  the locks and commits. When any change since R is not lock-accepted, the plain P8 phrase stands.
  The state vocabulary does not change.
- **`proofbound report locks [--json]`:** for each lock at HEAD:
  - its area, `build` and person-version commit;
  - validity, and any "agent edit to a frozen input ignored" lines;
  - its last record's result and power;
  - unchecked spot checks, and "missed a defect" marks.
- **Review bench, Now and Audit room:** §4.2 and §4.3. The Audit room's commit evidence shows the LOCK
  record.
- **Warranty (W-INV-19):** a v3 body gains the review kind `lock`. The kind is read from the OV's
  `fl-` key **and** its cited LOCK record, never from the key name alone. It names the LOCK record
  with its digest and, per lock, its name, `frozen_sha256`, power and floor. It never names a model.
  An export citing a lock verdict is v3. v1 and v2 refuse the kind. Clone verification
  (`warranty verify --repo`) recomputes rules 1–5 against the clone and refuses on any mismatch.

## 6. Built for 2028 volume

- A rewrite is judged in time proportional to the tests × mutants, not to its size in lines. It needs
  a person only when it changes behavior, when the lock is weak, or when it is spot-checked.
- `check` reads records and never runs tests, so a fleet's CI pays for each run once.
- Locks compose. A module with several locks is accepted when every changed path is under locks that
  all held.

## 7. Not in P13

- Producing or repairing code (options B and C of the decision). `proofbound regenerate` stays a
  possible later phase on the client's own key.
- Mutation operators beyond line deletion (operator swaps, constant changes). Richer operators can
  raise power later without changing the record's shape.
- Recorded production traces as lock cases (the vision's third lock layer). P11's production records
  could feed them later.
- Signing a lock verdict with a person's key. A person who wants to accept a rewrite reviews it.
- The P7 internal lock (`kernel/internal/twin`) stays as it is.

## 8. Residual risks (documented, not fixed)

- **The rewrite's own code runs the lock** (as P9 §4.1). Code that prints hard-coded expected outputs,
  or detects mutation with a whitespace-insensitive hash, can still be HELD. The neutral controls
  defeat the crude forms only. The defences are the spot checks with their pause (§4.3), the person's
  override and the "missed a defect" mark. A lock-accepted commit is never read by a person unless
  selected. **This is the accepted cost of not reading 3,000-line rewrites**, and the warranty says
  `lock`, so a buyer knows no person read it.
- **Line deletion is not full mutation testing**, as the existing floor's basis says. A lock can catch
  every deleted line and still miss a wrong constant. Power is a lower bound on weakness, not a proof
  of strength.
- **The `build` command is the user's.** With `true` as `build`, syntax-breaking mutants count as
  caught and inflate power. The docs say so, and `report locks` prints `build`.
- **Retries through CI.** The author cannot compute the sample offline (§3.1), but it can push
  variants and watch CI results. Each try is a visible CI run, and each sealed FAIL or WEAK is a
  record. Accepted for P13.
- **Padding (r1 L5, `DEF-P13-SPEC-LOWS-001`).** An author can pad the area with lines that are always
  caught, diluting power. Per-file power is a possible later refinement.

## 9. Tests (planned; each must fail with its fix removed)

All tests use committed fixtures. **None calls a model** (decision rule 3).
- `TestLockFile`: schema, name and pattern rules; area matching a `trustPath` refused; overlap decided
  on files at `X^1` and `X`; at least one of `run` and `cases`; the bounds; unknown fields refused.
- `TestLockFailClosed`: invalid person's version, a missing `.out`, an oversized `.out`. Each is
  invalid, accepts nothing and blocks acceptance of its area.
- `TestLockTrustInput`: the lock file set by an agent commit is ignored. **Laundering (r1 H7):** an
  agent edits an `.out` and a test under `checks`, then a person changes only `floor_percent`; the
  frozen set still holds the person's versions. Positive control: the same edits made by a person
  are used.
- `TestLockRecord`: `lock record` writes `.out` files under the fixed environment; a case that differs
  on two runs is refused; a case reading `TZ` gives the same output under a different caller `TZ`.
- `TestLockFrozenInputs`: a rewrite that edits, adds or deletes a test under `checks` is judged with
  the person's versions, and `.proofbound/` is absent from the run tree. Positive control (r1 M7):
  with the overlay disabled, the same edit changes the result.
- `TestLockHeld`: a fixture module with a lock and three rewrites. A faithful rewrite is HELD. A
  behavior-changing rewrite is FAIL, naming the case and the first differing line. A rewrite that adds
  an unexercised path is WEAK; the fixture has fewer candidates than `mutants`, so the result does not
  depend on the sample (r1 M7).
- `TestLockMutants`: candidates skip punctuation-only lines, binary files and symlinked paths, with at
  most 5 per file; the order is fixed by the seed and differs with it; invalid mutants are replaced
  up to `3 × mutants`; fewer than 10 valid is WEAK. Calibration (Law 9): deleting a line every case
  depends on must be caught (positive control), and deleting a line whose only effect is a log write
  to standard error must not be caught (neutral control).
- `TestLockControls` (r1 H4): a rewrite that hashes its own files and fails on any change is FAIL
  because a control was caught. Positive control: without controls, the same rewrite reads 100% power.
- `TestLockSymlink` (r1 H9): a symlinked area directory is FAIL, and no write lands outside the copy.
- `TestLockUnreliable`: a `run` that passes once and then fails is FAIL as unreliable.
- `TestLockSeed` (r1 H5): the seed verifies with the key; a forged seed, a seed for another tree, or a
  seed of zeros is refused at seal and in `check`.
- `TestLockAccepts`: one fixture per rule in §4 that fails it, each not accepted:
  - rule 1: a housekeeping or testdata edit outside the area; a `tests.json` paths change;
  - rule 2: a workflow change;
  - rule 3: overlapping locks where one FAILs, and a record missing an applying lock;
  - rule 4: a claim on a never-proven obligation;
  - rule 5: a key declared only at HEAD, a key holding a role, a key not in `verifiers`, a workflow
    blob mismatch;
  - rule 6: a person's verdict on `X`.
  All six holding is accepted.
- `TestLockVerdictLimits` (r1 H1): a lock verdict leaves P8's R unmoved, earns no lane, covers no
  other commit, and is refused by a v2 export.
- `TestLockOverride` (r1 M4): a person's NEEDS_WORK on a lock-accepted commit governs, marks the lock
  and flags its earlier acceptances. A marked lock accepts nothing. Only a person's later commit to
  the lock's inputs clears the mark, and an agent's does not.
- `TestLockSpotChecks`: selection follows the seed, and 2 unchecked spot checks pause the lock.
- `TestLockSurfaces`: `check`'s lines, `report locks [--json]`, P8's phrase, and the bench and Now
  sections.
- `TestWarrantyLockKind` (warranty package): the `lock` kind's shape; v1 and v2 refuse it; clone
  verification refuses a changed `frozen_sha256`.

## 10. Payoff (Law 11)

`docs/releases/p13/demo-behavior-lock.sh` builds a real repository under `$HOME/projects/p13-lock-demo`
with the embedded database, as the P9–P12 demos do (r1 M6).

**Setup:**
- `proofbound init`;
- a person's key and an `fl-ci` key declared in an early commit, so both are declared at every later
  base;
- a spec with one promise and its intent chain;
- the person's commit of a small billing module with tests and one case, claiming the promise;
- the person's signed review, which makes the promise PROVEN;
- the person's commit of the lock, its recorded `.out` and the sample workflow file.

The demo runs the three CI jobs as three local commands with the same binary, since the split is about
custody, not code.

**Steps:**
1. An agent commit rewrites the module with the same behavior, claiming the same intent. The rewrite
   is committed fixture code written by hand, with no model. `lock seed`, `lock run` and `lock seal`
   give HELD, and `check` shows "REVIEWED by behavior lock billing".
2. An agent rewrite that rounds differently FAILS, naming the invoice line that changed.
3. An agent rewrite that also edits the lock's test to match its new rounding is refused acceptance
   by rule 2. Its run, judged with the person's test, FAILS.
4. A rewrite that hashes its own source is FAIL, with a control caught.
5. A lock whose test asserts nothing and which has no cases is WEAK, and `check` refuses acceptance.
6. A person commits the new rounding to the lock's case output. The rounding rewrite, **rebased onto
   that commit**, is HELD.

It prints DEMO PASSED.

## 11. Contract rows (proposed)

| Row | Statement |
|---|---|
| CLI-INV-181 | The lock file (§1): schema, fields and bounds; area never a trust path; overlap decided on files; recorded outputs; the fixed environment; `lock record` refuses a case differing between two runs |
| CLI-INV-182 | Trusted inputs path by path (§1.2): each frozen path at its person's version at `X^1`; `frozen_sha256`; fail closed on an invalid lock, which blocks acceptance in its area |
| CLI-INV-183 | `lock run` (§2, §3): `.proofbound/` removed and frozen set overlaid; symlinks refused; build, run, cases, second run; neutral controls must survive; seeded line-deletion mutants with replacement; HELD, FAIL or WEAK |
| CLI-INV-184 | Acceptance (§4): six rules, worked out again by `check`; lock verdicts are `fl-` OVs citing a LOCK record, routed apart from the fast lane; never earn lanes, move P8's R, cover other commits or satisfy an RR |
| CLI-INV-185 | Custody (§4.1): seed, run and seal jobs; the seal runs no code of the change and recomputes all but the outcome; the record's fields and signature |
| CLI-INV-186 | A person governs (§4.2, §4.3): override voids; "missed a defect" mark, set only by a person, cleared only by a person's later lock commit; flags on earlier acceptances; seeded spot checks; pause at 2 unchecked |
| CLI-INV-187 | Surfaces (§5): `check`'s lines, P8's "(behavior lock held)", `report locks [--json]`, bench, Now and Audit room |
| W-INV-19 | The v3 `lock` review kind (§5): read from the key and the cited LOCK record; refused by v1 and v2; verified against a clone |

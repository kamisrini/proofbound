# Spec: runnable behavior locks (P13)

**Status:** draft 3, 2026-12-10, **accepted for build** after two non-author rounds (Law 11); **built**
2026-12-10 (see the Built note below).
- **Round 2** returned NEEDS_WORK: 4 HIGH, 9 MED and 4 LOW. All are folded in here (marked "r2"),
  including the LOWs, which are definitional.
- **Round 1** returned NEEDS_WORK: 9 HIGH, 7 MED and 6 LOW. Every HIGH and MED was folded into draft 2
  (marked "r1"), as were LOWs L1, L2, L3 and L6. L4 and L5 are recorded in `DEF-P13-SPEC-LOWS-001`.

**Built 2026-12-10, with these differences from the text below** (the text keeps its draft-3 wording;
this note and `kernel/internal/cli/SPEC.md` CLI-INV-181..187 and W-INV-19 are what the code does):
- **Per-file mutant cap.** "At most 5 per file" made a lock over one file always WEAK (at most 5 valid
  mutants, under the 10 minimum). The cap is max(5, ⌈mutants/files⌉) **valid** mutants per file; an
  invalid mutant does not count against its file, so it is always redrawn.
- **Controls.** YAML (`.yaml`, `.yml`) never receives a control, even when `control_extensions` names it.
- **The record** carries `runs` (the CI run ids) and `workflow_blob` where the text says `ci_run`;
  `lock seal` requires its key declared at `X^1` and at HEAD.
- **`check`'s words** are in the reason column of a PASS line: "reviewed by behavior lock <name> (held,
  power c/v = p% ≥ f%), signed <key>)".
- **Rule 4** reads P8's state from the record with every lock verdict left out (by its `-lock-<n>` id
  and fl- reviewer) and only verdicts on ancestors of `X^1`; P11 production outcomes are not part of it.
  Clone verification of a warranty (`warranty verify --repo`) checks rules 1–3, the seed and the record,
  not rule 4, which needs the record.
- **The mark** is cleared by a person's commit to the lock file or a frozen path that descends from the
  commit that added the person's verdict; both marks and pauses are computed at `X^1` for acceptance
  and at HEAD for reporting.
- **An invalid lock** keeps its parsed fields, so it blocks by its area when its patterns parse.
- **A person's review** of a lock-accepted commit reuses the readiness gate the lock seal wrote, as a
  fast-lane override does.
- **Test names:** `TestLockSeedMessage` and `TestLockSeal` cover §9's `TestLockSeed` and
  `TestLockSample`. `TestLockOverride` covers §9's `TestLockSpotChecks` and `TestLockSurfaces`, with
  `TestLockVerdictLimits` (spot checks at 0%, P8's phrase). `TestLockSeal` covers a seal commit
  holding more; `TestLockSealCommit` a pull request with a fast-lane unit and then a lock-accepted
  commit. The other order is refused by P9 itself (a fast-lane unit's base may hold no readiness gate
  its pull request added, as for a second fast-lane unit). "Overlay disabled" is calibrated by a person's same edit, which reaches
  the run.
- **Code round (NEEDS_WORK: 4 HIGH, 2 MED, 8 LOW).** Every lock input, mark and proof is judged
  against the check's **base** (the default branch; `--base` on seed, run and seal), not only `X^1`:
  inside base..X^1 only a person-**signed** commit counts as a person's (H3); marks are the union of
  those at `X^1` and at the base, and a range that deletes a LOCK record is refused (H2); rule 4
  counts only verdicts whose `.sig` verifies by a person key declared at the base (H1). The run job is
  sandboxed as P9's sweep is, and the seal refuses a HELD row that disagrees with its own counts (H4).
  The sample also signs the count of LOCK records at `X^1`, so it differs per acceptance (M1).
  `TestLockSafeWriteSymlinks` covers the overlay's symlink refusal (M2). The LOWs are
  `DEF-P13-CODE-LOWS-001`.

**The shape, after both rounds.** A lock does not enter `check` as a new kind of record. It enters as
P9's fast lane does: as **obligation verdicts signed by an `fl-` key**, found and routed by naming
convention (r2 H1). Only an `fl-` key in a protected CI job may sign them. A person who wants to accept
a rewrite reviews it as today.

**A lock carries a promise's state forward and never proves anything new.** It applies only to
promises the person listed in the lock (r2 M8) that are already PROVEN by people (r2 H2), and its
verdicts are invisible to every proof computation.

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
2. **The rewrite weakens its own judge.** The agent controls the rewrite's files. So everything the lock
   runs comes from people's commits, path by path (§1.2). The rewrite may change nothing but the locked
   code (§4 rule 1), and the expected outputs never enter the tree it runs in (§2).
3. **The rewrite fools its judge from inside.** The rewrite's code runs the tests, so it can detect that
   it is being tested, or print the expected answers. Each run therefore carries controls that must
   *not* be caught. People spot-check a sample the author cannot re-roll (§4.3). The residual risk is
   stated plainly (§8).

**What a lock never does:** write or repair code, or call a model. The client's agents produce rewrites
with their own tools and tokens. Proofbound's tests, demo and runtime make no model call (decision rule
3); a test that needs one is a defect.

**Threat model.** As in P9 §0, the author agent may be adversarial. It controls the rewrite's files and
its commit message. It does not control what people commit, a person's key, or the CI job holding the
`fl-` key. Residual risks are in §8.

## 1. The lock file (CLI-INV-181)

A lock is `.proofbound/locks/<name>.json`, `<name>` matching `[a-z0-9][a-z0-9-]{0,62}`. Unknown fields
are refused.

```json
{
  "schema": "proofbound.lock.v1",
  "area": ["src/billing/**"],
  "checks": ["src/billing/**/*_test.go", "testdata/billing/**"],
  "promises": [{"requirement": "BR-billing-totals-ab12cd", "obligation": "O-1"}],
  "build": "go vet ./... && go build ./...",
  "run": "go test ./src/billing/...",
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

- **`area`**: the code the lock governs, as area patterns (`checkAreaPattern`, `areaMatch`). It is
  non-empty.
  - **Precedence (r2 M6):** a path that matches `checks` is never part of the area. That allows
    tests to sit beside the code they test (Go `_test.go`, `*.test.ts`, Rust test modules).
  - **Validity, decided on files (r2 L1):** the lock is invalid when no file at `X^1` is left in the
    area after the precedence rule, or when any file at `X^1` or at `X` that is in the area is a
    `trustPath`.
- **`checks`**: the lock's tests and fixtures, as area patterns, possibly empty. They are frozen
  (§1.2).
- **`promises` (r2 M8)**: the requirement obligations this lock stands behind, each as
  `{requirement, obligation}` (a requirement id and an obligation id). The list is non-empty. A lock
  carries forward only these (§4 rule 4). The person writing the lock is saying "these tests and cases
  are what these promises mean in code".
- **`build`**: one line, run before every mutant and control to tell a broken build from caught
  behavior (§3). It is required.
  - The docs say it must fail on code that does not compile or parse (`go vet ./... && go build ./...`,
    `tsc --noEmit`, `python -m compileall -q src`).
  - Proofbound cannot check this, and `report locks` prints it.
- **`run`**: the lock's test command, one line, which must exit 0. It is optional when `cases` is
  non-empty.
- **`cases`**: up to 32 named commands, each `name` matching `<name>`'s pattern and each `run` one
  line.
  - A case passes when its exit status and its standard output are byte-identical to the recorded ones
    (§1.1). Standard error is ignored.
  - Cases make a lock **language-neutral**: a migration to another language can keep its cases where
    its unit tests cannot be kept.
  - At least one of `run` and `cases` is required.
- **`mutants`**: how many valid mutants to try, 10..100, default 30.
- **`floor_percent`**: the detector-power floor, 50..100, default 80.
- **`spot_check_percent`**: the share of lock-accepted commits a person is asked to check (§4.3). It is
  0..100, default 10. An explicit 0 stays 0, as P9's `sample_percent` does (r2 M10).
- **`control_extensions`**: optional extra file extensions that may carry controls (§3.2), each
  `.[a-z0-9]{1,8}`.
- **`adopt`**: optional, `[{"path", "blob"}]`. These are agent-written `checks` files a person adopts as
  part of the lock without rewriting them (§1.2). `lock adopt` writes this field.
- **`verifiers`**: the `fl-` keys that may sign this lock's verdicts, non-empty (§4.1).
- **`workflow`**: the CI workflow that holds those keys (§4.1), named as P9's policy names its own.
- **`timeout_seconds`**: per command, as in `tests.json`: 1..3600, default 300.

### 1.1 Recorded outputs

Each case's expected result is `.proofbound/locks/<name>/<case>.out`. Its first line holds the exit
status (`exit 0`), and the exact standard output follows. It is at most 1 MiB.

`proofbound lock record <name> [--commit C]` runs each case on `C` (default HEAD) and writes the `.out`
files for a person to review and commit.
- It runs every case twice and refuses when the two runs differ: a case whose output depends on time or
  randomness can never be part of a lock.
- It writes files only and commits nothing.

**A fixed environment (r1 M5, r2 M5).** Every command a lock runs (`build`, `run` and the cases) gets
`testsEnv` plus `TZ=UTC`, `LC_ALL=C` and `LANG=C`. This holds in `lock record` and in `lock run`.
- `HOME` and the caller's tool caches stay as `testsEnv` passes them. Moving `HOME` into the copy
  would move Go's, pip's, npm's and cargo's caches there. Every build in the no-network sandbox would
  then fail, and every lock would read WEAK.
- The docs say that the runner's dependency caches must be warm before the sandboxed run, and that tool
  versions are the user's concern.

### 1.2 Trusted inputs, path by path (r1 H7, r2 M7)

A lock is read at a judged commit `X` from `X^1`, **path by path**: each path's content is the version
a person committed, so no input is ever set by an agent-named or machine-signed commit. That holds even
when a person's later commit touched other files of the lock. The inputs are:
- **the lock file** `.proofbound/locks/<name>.json`, at its person's version;
- **the frozen set**: every path that, in a commit reachable from `X^1`, lay under
  `.proofbound/locks/<name>/` or matched the person's `checks`. Each such path is read at its person's
  version, or at a blob the person's lock file **adopts** (below). It is absent when a person deleted
  it, or when no person ever wrote or adopted it.

**One walk, memoized (r2 M7).** The frozen set comes from a single
`git log --format=%H --raw --no-renames X^1 -- <lock folder> <checks patterns>`. It keeps git's default
history simplification, so it agrees with `fastLanePersonVersionAt`. Each commit is classified once
(person or not, `notAPersonCommit`). The result is memoized per `(X^1, lock file blob)` across `check`,
`report locks` and `warranty verify`.

**Adopting agent-written tests (r2 M7).** In an agent-first repository, most tests are written by
agents. A person adopts them without rewriting them:
- `proofbound lock adopt <name>` lists the paths matching `checks` that have no person's version, with
  their current blob ids;
- it writes them into the lock file's `adopt` field as `[{"path", "blob"}]`, for the person to review
  and commit.

An adopted path's frozen version is that blob until a person commits a newer version of the path.
`report locks` lists every `checks` path that is neither the person's nor adopted as "not part of the
lock: agent-written; adopt it or commit it". `lock run` prints the same list, so tests never vanish
silently.

`frozen_sha256` is the SHA-256 of the lock file's blob id followed by the sorted `(path, blob id)` pairs
of the frozen set, with a NUL after every path and every id. When an agent commit is the newest to touch
a frozen path, `lock run` and `report locks` print "agent edit to a frozen input ignored: `<path>` at
`<sha>`".

**Fail closed (r1 M3).** A lock is **invalid** at `X` when any of these hold:
- its person's version does not parse or breaks §1's rules;
- a case has no `.out` in the frozen set;
- an `.out` is over 1 MiB, or lacks an `exit N` first line.

An invalid lock never accepts, and it **blocks lock acceptance** of every file its area matches.
`check` names it in one line, and `report locks` says why, as P11 shows an invalid outcome policy.

## 2. Running a lock (CLI-INV-182)

`proofbound lock run <name> --commit X --seed <hex> [--json] [--out <file>]` judges `X`. It reuses the
sweep's machinery: an exported tree with no `.git`, a fresh copy per run, `testsEnv` with §1.1's fixed
variables, and a group kill on timeout.

1. **Export `X`'s tree and remove `.proofbound/` entirely (r1 H4).** Then **overlay the frozen paths
   outside `.proofbound/` (r2 H4)**: each is written at its frozen version, and any path matching
   `checks` that is not in the frozen set is removed.
   - The `.out` files are **never** written into the run tree.
   - Proofbound reads them from git and compares the output itself, so the code under test never sees
     the expected answers.
2. **Symlinks (r1 H9).** If `X` has a symlink at any path in the area or matching `checks`, or as any
   parent directory of one, the result is FAIL: "symlink in a locked path".
   - Every write Proofbound makes (the overlay, mutants, controls) first checks each path component
     with `Lstat`.
   - It replaces a symlinked component rather than writing through it.
3. **Run the tests:** `build`, then `run`, then each case. Any failure, timeout or difference is
   **FAIL**, naming the first thing that differed (for a case, its first differing line). Standard
   output over 1 MiB is FAIL.
4. **Run `run` and the cases a second time, unchanged.** A different result is FAIL as **unreliable**,
   as the sweep's `testsUnreliable` is.
5. **Run the controls (§3.2), then the mutants (§3.1).**

The result is one of three:
- **HELD**: everything passed, every valid control survived, and power met the floor;
- **FAIL**;
- **WEAK**: everything passed, but power was below the floor, too few mutants were valid, or no
  control could be placed.

Only HELD can accept (§4). A lock with no person's version at `X^1` is "no lock", never a pass.

- `--seed` comes from the seal job (§4.1).
- `lock run --seed-from <LOCK record>` reproduces a sealed run exactly.
- `lock run --try` uses a seed of zeros and says such a run can never be sealed.
- `--out` writes the **outcome**: the record's body (§4.1) without its signature, bound to `X`, the
  seed, `tree` and each `frozen_sha256`.

## 3. Detector power (CLI-INV-183)

The existing floor (CLI-INV-66..68) undoes each hunk of one change. A lock judges a whole area, so it
needs mutants of the code **as it stands at `X`**, which is the rewrite. A rewrite that adds code the
lock never exercises lowers its own power, and cannot be HELD.

**`tree` (r2 M3)** is the SHA-256 of the sorted `(path, mode, blob id)` of every file at `X` in the area
of any applying lock, with a NUL after each field. It stands for "the locked code at `X`" where git has
no tree object for a set of globs.

### 3.1 Mutants

**Candidates (r1 H9).** A candidate line meets all of these:
- it is in a regular file in the area at `X`;
- the file is not binary (no NUL in its first 8 KiB);
- the file has no symlink anywhere in its path;
- the line contains at least one letter or digit, so lines that are only braces or blank are skipped.

One mutant deletes one candidate line.

**Order (r1 H5).** Candidates are sorted by `SHA-256(seed ‖ path ‖ NUL ‖ line number as 8-byte
big-endian)`. The seed is the sealing key's signature over `tree` (§4.1). It cannot be predicted without
the key, so the author cannot try samples offline.

**Drawing (r1 M1).** Mutants are taken in that order, at most 5 per file, until `mutants` of them are
valid or `3 × mutants` have been tried. Each runs on a fresh copy with the overlay:
- **`build` fails:** **invalid**, not counted; the next candidate is drawn.
- **`build` passes, and `run` or any case fails or times out:** **caught**. A mutant stops at its first
  failure.
- **Everything passes:** **not caught**.

**Power** is caught / valid, shown as the fraction and as a percent. It is WEAK when fewer than 10
mutants are valid, or when it is below `floor_percent`. A line whose deletion changes nothing
observable, such as a log line, counts as not caught. Power is therefore a lower bound, and the docs
advise keeping such lines out of the area or accepting the lower number.

**Cost (r1 L3, r2 L4).** A run is made of:
- 2 baseline test runs;
- the controls: up to 6 valid ones, each one `build` and one test run;
- up to `3 × mutants` builds, plus one test run for each valid mutant.

A test run is `run` plus every case, stopping at the first failure. With the defaults that is about 38
test runs and up to 96 builds. `lock run` prints the estimate before it starts. No model is involved;
the cost is CPU time on the client's runner.

### 3.2 Controls that must not be caught (r1 H4, r2 M4)

A rewrite's code can hash its own source and fail whenever the source differs. Every mutant is then
"caught", and power reads 100%. The Law 9 corollary applies at run time: every run carries **neutral
controls**, changes that cannot alter behavior, and **every valid one must survive**.

**The control** appends one newline to the end of an area file. It is drawn in seed order, up to 6 valid
controls, at most one per file.
- **Which files:** only files whose extension is on a fixed allowlist of source languages, where an
  extra trailing newline is never significant: `.go .py .js .mjs .cjs .ts .tsx .jsx .rs .java .kt .c .h
  .cc .cpp .hpp .cs .rb .php .swift .scala`, plus the lock's `control_extensions`.
- **What is never drawn:** data and template files, `go:embed` sources, YAML and anything off the list.
- **No interior edits:** a control never edits inside a file. A blank line inside a multi-line string,
  after a line continuation or in a cgo preamble is not neutral.

**What counts:**
- **A control that breaks `build`** (a formatter in `build`, say) is **invalid** and redrawn, not FAIL.
- **No valid control possible** (no allowlisted file, or every control invalid): the run is **WEAK**,
  "no control could be placed".
- **Any valid control caught:** **FAIL**, "the tests notice changes that cannot change behavior; the
  lock cannot judge this code". The docs say to keep formatters and file hashes out of `run` and the
  cases.

This defeats a whole-file hash. A whitespace-insensitive hash still defeats the controls, which is why
§4.3's spot checks exist and §8 says so.

## 4. When a held lock accepts a commit (CLI-INV-184)

A lock accepts a commit `X` through **obligation verdicts** (OVs), exactly where the gate needs them
(r1 H1). The readiness gate passes a commit when each target obligation has a SATISFIED OV on the
commit and a VERIFIABLE requirement review (RR) (`kernel/internal/gates/gates.go`). A lock supplies the
OVs. It never supplies an RR: RRs come from people's earlier reviews, as today.

`X` is **lock-accepted** when **all** of these hold. `check` works each one out again.
1. **Only locked code changed (r1 H6).**
   - `X` is not a merge (r2 M3).
   - Every path `X` changes, of any kind, lies in the area of a lock at `X^1`.
   - Housekeeping, tests, `tests.json` and testdata are not exempt. A commit that touches anything else
     gets a normal review, with the lock results shown as evidence.
2. **Nothing that judges it changed (r1 H6).** `X` changes no `trustPath`, and no path matching the
   `checks` of any lock at `X^1`.
3. **Every lock that applies held (r1 H8).** Every lock at `X^1` whose area contains a path `X` changes
   must be valid and HELD in the record. That includes locks whose areas overlap. `check` works out
   that set itself. A record that leaves one out, or an invalid lock, refuses acceptance.
4. **Only listed promises, already proven by people (r2 H2, r2 M8).**
   - `X` carries an `Intent:` claim, as every code commit must. A rewrite with none is UNCOVERED
     (`check.go`).
   - Every target obligation of the claimed change intent is in the union of the applying locks'
     `promises`, matched by requirement id and obligation id.
   - Every such promise is **PROVEN at `X^1` by P8's rules**, computed **with every lock verdict
     excluded**. That uses P8's "same words" rule for requirement revisions, so a reworded promise is
     not carried.
   - A promise that is NOT KEPT, stale or changed after proof at `X^1` is not carried, even if an older
     SATISFIED verdict exists.
   - Any other target needs a review as today.
5. **The record and the verdicts verify (r1 H2, H3; r2 H1, M9).**
   - `LOCK-<sha12(X)>.json` is at HEAD. It verifies, names `X`, and its seed signature verifies (§4.1).
   - `FL-<sha12(X)>.json` is absent. A commit cannot have both a lock verdict and a fast-lane verdict.
   - Its `tree`, its locks, each lock's `frozen_sha256` and its spot-check signature match what `check`
     recomputes.
   - It and the OVs are signed by one `fl-` key. That key is listed in every applying lock's
     `verifiers` and is **declared at the base**, as `rowReason` requires of people's keys.
   - The key holds none of `X`'s roles in `commitRoles` (author, co-authors, agents, the commit's
     signer, spec owners).
   - The record's `workflow` blob equals the blob at the lock's person's version, as P9's FL record
     requires.
   - **Write-once (r2 M9):** a LOCK record changed, deleted or reverted within the check's range blocks
     `X`, as the F1 loop does for OVs (`signed_reviews.go`). A FAIL or WEAK record is never replaced by
     a re-run. A new attempt is a new commit.
6. **No person has said otherwise (r1 M4).** No verdict on `X` is signed by a non-`fl-` key. A person's
   verdict always governs. It voids the lock's verdicts, as it voids the fast lane's (P9 §5), and then
   counts, or not, by the normal rules.

When a lock verdict does not count, `check` names the rule that failed and ends "ask a person to review
it".

**Routing, by convention (r2 H1).** An OV has no field that could cite a record. Its evidence is ledger
event ids, or exactly the reviewed commit's ref (`connector/reviews/v2.go`). So the routing works as
P9's does, by path.
- **Classification:** an `fl-`-signed OV on `X` is a **lock verdict** when `LOCK-<sha12(X)>.json` is at
  HEAD and `FL-<sha12(X)>.json` is not. It is a **fast-lane verdict** in the opposite case. With both
  present it is refused.
- **Where the same classification applies:**
  - both loops of `signedReviewsReason` (the F1 loop over changed records and the per-target loop);
  - `warrantyV3Fields`;
  - `warrantyKindsProblem`.
- **What a lock verdict skips:** it never needs an FL record, an agent lane, or P12's verifier model
  checks. No model ran, so its record carries no model (r1 L6).

**The seal commit and the check range (r2 M1, M2).**
- **The seal writes the readiness gate.** As P9's seal does, it writes `gates/ready-<sha12>.yaml` for
  `X`, which `check` needs (`check.go`).
- **What the seal commit may hold:** the LOCK record, the OVs and that gate, and nothing else, by the
  same rule as P9's `sealOnlyRecords`.
- **Sharing a range with the fast lane:** P9's "nothing came after the seal" exemption
  (`fastlane_check.go`) also counts a lock-accepted `X` and its seal commit. A lock-accepted commit and
  fast-lane units can therefore share a pull request.
- **Commits after the seal:** nothing more is required of what follows `X`'s seal, because the
  judgement is pinned to `X^1`. Later commits are judged on their own.

**What a lock verdict never does (r1 H1, r2 H2).**
- It never earns, closes or pauses a fast lane. Lanes skip machine keys today (`fastlane_lane.go`); the
  spec keeps it so.
- It is **excluded from every P8 selection of a latest or proving verdict**: `proofsOf`, and the
  `verdicts`, `latestAny` and slice selections in `workspaces.go`. So it never changes a promise's
  state, its proof commit or its reviewer.
- It never covers other commits as a fix-forward review does (`fixforward.go`), and never satisfies an
  RR.
- It does not lift the NEEDS_WORK block: a NEEDS_WORK verdict on `X` still blocks it (GATE-INV-17),
  whoever signed it.

### 4.1 Running and sealing: split, as P9 §4.1 (r1 H3)

The job that holds the `fl-` key never runs the change's code. The sample workflow, shipped under
`docs/releases/p13/`, has three jobs on fresh runners:
1. **seed**: a `workflow_run` job holding only the `fl-` key. It runs main's binary,
   `proofbound lock seed --commit X`.
   - From git alone, it works out the locks that apply, `tree` and each `frozen_sha256`.
   - It signs `proofbound.lock.seed.v1 ‖ NUL ‖ tree ‖ NUL ‖ sorted (lock name, frozen_sha256)`.
   - Ed25519 is deterministic, so the same inputs always get the same seed, and no one can compute the
     seed without the key.
2. **run**: an unprivileged job with no secrets.
   - It runs `lock run` for each applying lock with the seed, inside a nested sandbox (a separate user
     or container, no network).
   - It uploads the outcome, bound to `X`, the seed and the digests.
3. **seal**: a `workflow_run` job holding only the `fl-` key. It runs none of the change's code; it runs
   `proofbound lock seal --commit X --from <outcome> --key <fl-key>`.
   - Main's binary recomputes everything except the run results: the applying locks, the digests, the
     seed, rules 1–4 and the key's eligibility. It takes **only the outcome** on trust.
   - It writes and signs:
     - `docs/verification/verdicts/LOCK-<sha12>.json`, schema `proofbound.lock-review.v1`;
     - when every applying lock HELD and rules 1–4 hold, one SATISFIED OV with status ACCEPTABLE per
       target obligation of `X`, and the readiness gate.
   - A FAIL or WEAK outcome is still recorded, with no OVs.

**Spot-check selection is a separate signature (r2 H3).** The run job sees the seed, and so does
anyone reading the CI logs. A selection taken from the seed could therefore be seen and re-rolled
before the seal. So the seal signs a second message, over inputs the author cannot re-roll with a code
edit, as P9's `sampleMessage` does:

`proofbound.lock.sample.v1 ‖ agent keys ‖ intent id ‖ sorted obligation ids ‖ sorted lock names`

It stores that signature as `sample`. Selection is `sampleSelected(sample, spot_check_percent)`, the
same mod-10000 rule as P9 (r2 L2).

The record is signed and verified as `TESTS-` records are, with `signRecord` and `verifyRecord`. Its
fields are flat strings, and `locks` is one canonical-JSON string field (r1 L1). The new schema is
registered in `recordFields` (`acts.go`).

```text
schema   proofbound.lock-review.v1
commit   <40 hex>
tree     <§3 tree digest>
seed     <hex Ed25519 signature, step 1>
sample   <hex Ed25519 signature, spot-check selection>
locks    [{"name":"billing","lock_commit":"<40 hex>","frozen_sha256":"<64 hex>","result":"HELD",
           "reason":"","controls":{"tried":6,"invalid":0,"caught":0},
           "mutants":{"tried":34,"invalid":4,"caught":27,"not_caught":3},
           "power_percent":90,"floor_percent":80}]
ci_run   <run ids of the three jobs>
workflow <blob id>
by, at, key   as in TESTS- records
```

`lock_commit` is the person's commit of the lock file, shown to people; the digest is what binds.

### 4.2 A person always governs (r1 M4, r2 L3)

- **The bench lists them.** The Review bench lists every commit with a HELD LOCK record under
  **Accepted by a behavior lock**, with its locks, their power and **Override: review it yourself**, as
  P9's fast-lane section does.
- **Overriding is a normal review.** It voids the lock verdicts (rule 6), and the person's answers
  decide.
- **"Missed a defect."** When a person's verdict on a commit with a HELD LOCK record is NEEDS_WORK,
  every lock in that record is marked **missed a defect at `<sha>`**.
  - Only a verdict signed by a person's key sets the mark.
  - While a lock is marked, it accepts nothing.
  - The mark clears when a person commits to the lock's file or its frozen set, in a commit that
    descends from the commit carrying the NEEDS_WORK verdict.
- **Earlier acceptances are flagged, not voided.** Commits the marked lock accepted before read
  "accepted by a lock that later missed a defect", on the bench and in the Audit room. That is where a
  person looks next, as P9 flags "sealed by a lane since closed".

### 4.3 Spot checks (r1 H4, r2 H3)

A lock-accepted commit is selected for a spot check by its `sample` signature (§4.1).
- **It shows on Now** as "spot check: behavior lock `<name>` accepted `<sha>`" until a person reviews
  it.
- **The review settles it.** An agreeing review closes it, and a NEEDS_WORK review marks the lock
  (§4.2).
- **Pause.** A lock with **2 unchecked spot checks**, counted over LOCK records at HEAD (r2 L3), accepts
  nothing further until a person clears them, as a fast lane pauses (P9). The volume a lock can accept
  unseen is therefore bounded by the attention people actually give it.

## 5. Where it shows (CLI-INV-185, CLI-INV-186, W-INV-19)

- **`check`:**
  - A lock-accepted commit reads
    `REVIEWED by behavior lock billing (held, power 27/30 = 90% ≥ 80%, signed fl-ci)`.
  - A commit whose lock verdicts do not count names the rule that failed, in one line.
  - An invalid lock reads "behavior lock `<name>` invalid: <why>".
- **Living promises (P8):** lock verdicts are invisible to P8's state.
  - A PROVEN promise whose proven code changed since its proof only in lock-accepted commits reads
    **PROVEN, code changed since (behavior lock held)**, naming the locks and commits.
  - When any change since the proof is not lock-accepted, the plain P8 phrase stands.
  - The state vocabulary does not change.
- **`proofbound report locks [--json]`:** for each lock at HEAD:
  - its area, `promises`, `build` and person-version commit;
  - its validity, and the "agent edit ignored" and "not part of the lock" lines (§1.2);
  - its last record's result and power;
  - unchecked spot checks, and "missed a defect" marks.
- **Review bench, Now and Audit room:** as in §4.2 and §4.3. The Audit room's commit evidence shows
  the LOCK record.
- **Warranty (W-INV-19):** a v3 body gains the review kind `lock`.
  - The kind comes from the `fl-` key **and** the path convention of §4 (r2 H1), never from the key
    name alone.
  - It names the LOCK record with its digest and, per lock, its name, `frozen_sha256`, power and floor.
    It never names a model.
  - An export citing a lock verdict is v3, and v1 and v2 refuse the kind.
  - Clone verification (`warranty verify --repo`) recomputes rules 1–5 against the clone and refuses
    on any mismatch.

## 6. Built for 2028 volume

- **Time grows with tests, not lines.** A rewrite is judged in time proportional to the tests ×
  mutants, not to its size in lines. It needs a person only when it changes behavior, when the lock is
  weak, or when it is spot-checked.
- **Each run is paid for once.** `check` reads records and never runs tests, and the frozen-set walk is
  memoized (§1.2), so a fleet's CI pays for each run once.
- **Locks compose.** A module with several locks is accepted when every changed path is under locks
  that all held.

## 7. Not in P13

- **Producing or repairing code** (options B and C of the decision). `proofbound regenerate` stays a
  possible later phase, run on the client's own key.
- **Mutation operators beyond line deletion,** such as operator swaps and constant changes. Richer
  operators can raise power later without changing the record's shape.
- **Recorded production traces as lock cases** (the vision's third lock layer). P11's production
  records could feed them later.
- **Signing a lock verdict with a person's key.** A person who wants to accept a rewrite reviews it.
- **The P7 internal lock** (`kernel/internal/twin`) stays as it is.

## 8. Residual risks (documented, not fixed)

- **The rewrite's own code runs the lock** (as P9 §4.1). Code that prints hard-coded expected outputs,
  or detects mutation with a whitespace-insensitive hash, can still be HELD.
  - The controls defeat only the crude forms.
  - The defences are the spot checks the author cannot re-roll, with their pause (§4.3), the person's
    override, and the "missed a defect" mark.
  - A lock-accepted commit is never read by a person unless it is selected. **This is the accepted cost
    of not reading 3,000-line rewrites.** The warranty says `lock`, so a buyer knows no person read it.
- **Line deletion is not full mutation testing,** as the existing floor's basis says. A lock can catch
  every deleted line and still miss a wrong constant. Power is a lower bound on weakness, not a proof
  of strength.
- **The `build` command is the user's.** With `true` as `build`, syntax-breaking mutants count as
  caught and inflate power. The docs say so, and `report locks` prints `build`.
- **Retries through CI.** The author cannot compute the mutant order offline (§3.1). It can, however,
  push variants and watch CI results, since the seed changes with `tree`. Each try is a visible CI run,
  and each sealed FAIL or WEAK is a write-once record. Spot-check selection does not change with
  variants (§4.1). Accepted for P13.
- **Controls on unusual source.** A file on the allowlist where a trailing newline matters gives an
  honest rewrite a false FAIL; there is no false pass. Such a file can be moved out of the area.
- **Padding (r1 L5, `DEF-P13-SPEC-LOWS-001`).** An author can pad the area with lines that are always
  caught, diluting power. Per-file power is a possible later refinement.

## 9. Tests (planned; each must fail with its fix removed)

All tests use committed fixtures. **None calls a model** (decision rule 3).
- `TestLockFile`:
  - schema, name and pattern rules;
  - `checks` takes precedence over `area`, so tests beside the code are allowed;
  - a lock whose area is left empty is invalid;
  - an area file that is a `trustPath` is invalid;
  - `promises` must be non-empty;
  - at least one of `run` and `cases`;
  - the bounds, including `spot_check_percent` 0;
  - unknown fields refused.
- `TestLockFailClosed`: an invalid person's version, a missing `.out` and an oversized `.out` are each
  invalid, accept nothing, and block acceptance in their area.
- `TestLockTrustInput`:
  - a lock file set by an agent commit is ignored;
  - **laundering (r1 H7):** an agent edits an `.out` and a test, then a person changes only
    `floor_percent`, and the frozen set still holds the person's versions. Positive control: the same
    edits made by a person are used;
  - **adoption (r2 M7):** an agent-written test is absent and listed as "not part of the lock". After
    `lock adopt` and a person's commit it is in the frozen set. An agent's later edit to it is ignored.
- `TestLockRecord`: `lock record` writes `.out` files; a case that differs between two runs is refused;
  a case printing the time zone gives the same output under a different caller `TZ`.
- `TestLockFrozenInputs`:
  - a rewrite that edits, adds or deletes a test is judged with the frozen versions;
  - **(r2 H4)** no `.out` file and nothing under `.proofbound/` is present in the run tree. A fixture
    test fails if it can read its own expected output;
  - positive control (r1 M7): with the overlay disabled, the same edit changes the result.
- `TestLockHeld` (r2 M9): `mutants` pinned to 30, on a fixture module with 20 candidate lines, all
  drawn.
  - The faithful rewrite has 20 valid mutants, at least 17 caught, and is HELD.
  - A behavior-changing rewrite is FAIL, naming the case and the first differing line.
  - A rewrite that adds 8 unexercised lines (28 candidates, all drawn) falls below 80% while staying
    above 10 valid, so it is WEAK **by power**.
- `TestLockMutants`:
  - candidates skip punctuation-only lines, binary files and symlinked paths, with at most 5 per file;
  - the order is fixed by the seed and differs with it;
  - invalid mutants are replaced, up to `3 × mutants`;
  - fewer than 10 valid is WEAK;
  - calibration (Law 9): deleting a line every case depends on must be caught (positive control), and
    deleting a line whose only effect is a write to standard error must not be (neutral control).
- `TestLockControls` (r1 H4, r2 M4):
  - a rewrite that hashes its own files is FAIL because a control was caught. Positive control: with
    controls off, the same rewrite reads 100% power;
  - a control that breaks a formatter in `build` is invalid and redrawn;
  - an area with no allowlisted file is WEAK;
  - a `.yaml` area file never receives a control.
- `TestLockSymlink` (r1 H9): a symlinked area directory is FAIL, and no write lands outside the copy.
- `TestLockUnreliable`: a `run` that passes once and then fails is FAIL as unreliable.
- `TestLockSeed` (r1 H5): the seed verifies with the key; a forged seed, a seed for another `tree` or a
  seed of zeros is refused at seal and in `check`.
- `TestLockSample` (r2 H3): the spot-check selection is unchanged by a whitespace edit that changes
  `tree`, and changes with the obligation set.
- `TestLockAccepts`: one fixture per rule in §4 that fails it, each not accepted:
  - **rule 1:** a merge; a testdata edit outside the area; a `tests.json` change;
  - **rule 2:** a workflow change;
  - **rule 3:** overlapping locks where one FAILs; a record missing an applying lock;
  - **rule 4:** a claim on an obligation not in `promises`; a promise never proven; **(r2 H2)** a promise
    PROVEN earlier and then judged NOT KEPT by a person;
  - **rule 5:** a key declared only at HEAD; a key holding a role; a key not in `verifiers`; a workflow
    blob mismatch; both LOCK and FL records present; a LOCK record rewritten in range;
  - **rule 6:** a person's verdict on `X`.

  With all six holding, the commit is accepted.
- `TestLockSealCommit` (r2 M1, M2): the seal commit holds only the record, the OVs and the readiness
  gate, and anything more is refused. A pull request holding a fast-lane unit and a lock-accepted
  commit passes `check`.
- `TestLockVerdictLimits` (r2 M9), each failing without P13's exclusions:
  - after a lock verdict, P8's state, proof commit and reviewer for the promise are unchanged;
  - a NOT KEPT promise is never turned back to PROVEN by a lock verdict;
  - a v3 export carries kind `lock` with the record's digest;
  - a v2 export of the same range is refused.
- `TestLockOverride` (r1 M4):
  - a person's NEEDS_WORK on a commit with a HELD record governs, marks the lock and flags its earlier
    acceptances;
  - a marked lock accepts nothing;
  - only a person's later commit to the lock's inputs, descending from the verdict's commit, clears
    the mark; an agent's does not.
- `TestLockSpotChecks`: selection follows `sample`; 2 unchecked spot checks at HEAD pause the lock;
  `spot_check_percent` 0 selects none.
- `TestLockSurfaces`: `check`'s lines, `report locks [--json]` with its "not part of the lock" list,
  P8's phrase, and the bench and Now sections.
- `TestWarrantyLockKind` (warranty package): the `lock` kind's shape; v1 and v2 refuse it; clone
  verification refuses a changed `frozen_sha256`.

## 10. Payoff (Law 11)

`docs/releases/p13/demo-behavior-lock.sh` builds a real repository under
`$HOME/projects/p13-lock-demo` with the embedded database, as the P9–P12 demos do (r1 M6).

**Setup (r2 M10).** There are **two people**, a spec owner and a reviewer, as in the P12 demo, so the
reviewer is independent (C8).
1. `proofbound init`.
2. An early commit declares both people's keys and an `fl-ci` key, so all three are declared at every
   later base.
3. The spec owner writes a spec with one promise, and its intent chain.
4. The spec owner commits a small billing module with tests and one case, claiming the promise.
5. The reviewer's signed review makes the promise PROVEN.
6. The spec owner commits the lock (listing the promise, with `spot_check_percent: 0`), its recorded
   `.out` and the sample workflow.

The demo runs the three CI jobs as three local commands with the same binary: the split is about who
holds the key, not about the code.

**Steps:**
1. An agent commit rewrites the module with the same behavior, claiming the same intent. The rewrite
   is committed fixture code written by hand, with no model. `lock seed`, `lock run` and `lock seal`
   give HELD, and `check` shows "REVIEWED by behavior lock billing".
2. An agent rewrite that rounds differently FAILS, naming the invoice line that changed.
3. An agent rewrite that also edits the lock's test to match its new rounding is refused acceptance by
   rule 2. Its run, judged with the frozen test, FAILS.
4. A rewrite that hashes its own source FAILS, because a control was caught.
5. A lock whose test asserts nothing and which has no cases is WEAK, and `check` refuses acceptance.
6. The spec owner commits the new rounding to the lock's case output. The rounding rewrite, **rebased
   onto that commit**, is HELD.

It prints DEMO PASSED.

## 11. Contract rows (proposed)

| Row | Statement |
|---|---|
| CLI-INV-181 | The lock file (§1): schema, fields and bounds; `checks` takes precedence over `area`; area never holds a trust path, decided on files; `promises`; recorded outputs; the fixed environment keeps `HOME`; `lock record` refuses a case differing between two runs |
| CLI-INV-182 | Trusted inputs path by path (§1.2): each frozen path at its person's version or an adopted blob, at `X^1`; one memoized walk; `frozen_sha256`; "not part of the lock" listed; fail closed on an invalid lock, which blocks acceptance in its area |
| CLI-INV-183 | `lock run` (§2, §3): `.proofbound/` removed, `.out` never in the run tree, frozen paths overlaid; symlinks refused; build, run, cases, a second run; trailing-newline controls on allowlisted files must survive; seeded line-deletion mutants with replacement; HELD, FAIL or WEAK |
| CLI-INV-184 | Acceptance (§4): six rules worked out again by `check`, including only listed promises PROVEN at `X^1` without lock verdicts; lock verdicts are `fl-` OVs classified by the LOCK/FL path convention; excluded from every P8 selection; never earn lanes, cover commits or satisfy an RR; write-once records; the seal commit's contents and its place in P9's range rule |
| CLI-INV-185 | Custody (§4.1): seed, run and seal jobs; the seal runs no code of the change and recomputes all but the outcome; the spot-check `sample` signature over re-roll-proof inputs; the record's fields and signature |
| CLI-INV-186 | A person governs (§4.2, §4.3): override voids; the "missed a defect" mark, set only by a person and cleared only by a person's descendant lock commit; flags on earlier acceptances; spot checks by `sampleSelected`; pause at 2 unchecked |
| CLI-INV-187 | Surfaces (§5): `check`'s lines, P8's "(behavior lock held)", `report locks [--json]`, bench, Now and Audit room |
| W-INV-19 | The v3 `lock` review kind (§5): read from the key and the path convention; refused by v1 and v2; verified against a clone |

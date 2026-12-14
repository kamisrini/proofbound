# Spec: Solo Lock (P16)

**Status:** draft 3, 2026-12-14, final for build (Law 11: two spec rounds). Round 2 (non-author)
returned NEEDS_WORK: 1 HIGH, 4 MED, 8 LOW, all folded in below, marked "r2". The HIGH: under a
pre-commit hook `HEAD` is the parent, so draft 2 blocked every lock commit. Now a re-record **this
clone's `lock add` wrote** runs normally with its difference from `HEAD` printed in the block; only a
lock file no `lock add` or `lock trust` here wrote reads *tests edited* (§3).

Code round (non-author): NEEDS_WORK, 0 HIGH, 2 MED, 7 LOW. Fixed: M1 (an interrupted run printed a
result on standard error; it now prints none), M2 (a lock `.gitignore` would hide was accepted, and
read *tests edited* for good once committed; `lock add` now refuses it), L1 to L5, and most of L6.
Deferred as `DEF-P16-CODE-LOWS-001`: the "task check:" prefix on snapshot errors (L6) and the thin
tests (L7).

Draft 2: Round 1 (non-author) returned NEEDS_WORK: 3 HIGH, 7 MED, 9 LOW. All
are folded in below, marked "r1". The largest change: what a lock is checked against is this clone's own
record of what `lock add` wrote, with differences shown against `HEAD` (r1 H1, H2, M5; refined in r2). Every
block names the commit that last changed the lock and any re-record since `HEAD`, so a re-record by an
agent is never silent.
Decision: `VD-p14-solo-path-2026-12-14`, with its amendment "P16 lock model". Intent:
`CI-solo-path-3zvmci` (implements `BR-solo-path-r7qibj` O-3). DoD: [ROADMAP.md](../../ROADMAP.md)
"P16 — Solo Lock". **Contract rows (proposed):** CLI-INV-198..203 in
[the CLI spec](../../kernel/internal/cli/SPEC.md).

**Builds on:**
- the P13 lock ([p13-runnable-behavior-locks-spec.md](p13-runnable-behavior-locks-spec.md),
  CLI-INV-181..187, `kernel/internal/cli/lock*.go`): its fields and their bounds (§1), recorded
  outputs (§1.1), the fixed environment, the run (§2), mutants and controls (§3);
- the P14 working-tree snapshot ([p14-quick-task-spec.md](p14-quick-task-spec.md) §3.1,
  `takeSnapshot`): what is checked is the working tree as it stands, commits and uncommitted work,
  without writing the index or the object store.

## 0. The problem and the boundary

An agent rewrites a module for one person: a refactor, a dependency upgrade, a port. The person wants
to know one thing before they commit: **does it still do what it did?** P13 answers that for a team,
with a promise, a verifier key and a CI seal. P16 answers it for one person with none of them.

A solo lock pins an area's behavior as **recorded outputs**: the exact exit status and standard
output of commands the person names, recorded on code they trust. Later, `lock check` runs the same
commands on the changed code, compares the outputs byte for byte, and measures whether the lock's
tests are strong enough to notice a broken version of that code. Four results, in plain words:
- **held (unverified)**: every output is as recorded and the tests are strong enough to tell;
- **changed**: an output differs, a test fails, or the build fails;
- **tests edited**: the lock's own inputs changed since they were recorded, so nothing was run;
- **too weak to tell**: the outputs match, but the tests would not notice broken code either.

**What P16 is not:**
- **Not evidence.** Nothing is written to the record, no verdict is minted, no key is used. A solo
  lock is never read by `check`, the warranty or the Review bench, which read only
  `.proofbound/locks/`. It never prints P13's HELD, FAIL or WEAK, or any team verdict word.
- **Not a judge of an adversary.** The person and the agent share one machine and one working tree.
  An agent with a shell can run `lock add --again` itself and commit the result (§6). A solo lock catches
  mistakes and drift. Catching an adversary needs P13: a person's version of every input, a verifier
  who did not write the change, and a seed nobody can predict.
- **Not a second runner.** P13's runner runs it (§4), so the two can never disagree about what
  "matches" or "strong enough" means.
- **No model call.** Nothing leaves the machine.

## 1. The solo lock file (CLI-INV-198)

A solo lock is `.proofbound/solo-locks/<name>.json`, `<name>` matching P13's
`[a-z0-9][a-z0-9-]{0,62}`. Its recorded outputs are `.proofbound/solo-locks/<name>/<case>.out`, in
P13's case-output format (first line `exit N`, then the exact standard output, at most 1 MiB). Unknown
fields are refused.

```json
{
  "schema": "proofbound.solo-lock.v1",
  "area": ["src/pricing/**"],
  "checks": ["tests/pricing/**"],
  "build": "sh -n src/pricing/price.sh",
  "run": "sh tests/pricing/test.sh",
  "cases": [{"name": "bulk-order", "run": "sh src/pricing/price.sh 100 1000"}],
  "mutants": 30,
  "floor_percent": 80,
  "control_extensions": [".sh"],
  "timeout_seconds": 300,
  "recorded": {
    "at": "2026-12-14T15:04:05Z",
    "commit": "<the HEAD commit at lock add, or \"\" when there is none>",
    "checks_sha256": {"tests/pricing/test.sh": "<sha256 of the file's bytes>"},
    "outputs_sha256": {"bulk-order": "<sha256 of the .out file's bytes>"},
    "strength": {"result": "held (unverified)", "reason": "", "power_percent": 90,
                 "caught": 27, "valid": 30, "controls_placed": 3}
  }
}
```

- **The lock's own fields** are P13's, with P13's meaning, bounds and defaults: `area` (non-empty;
  a path matching `checks` is never in the area), `checks`, `build` (required), `run`, `cases` (at most
  32; at least one of `run` and `cases`; `run` needs a `checks` that matches at least one file in the snapshot, so its tests are frozen,
  and `lock add` warns when a path written in `run` matches no `checks` pattern (r1 M6, r2 M3)), `mutants` (10..100, default 30), `floor_percent` (50..100,
  default 80), `control_extensions`, `timeout_seconds` (1..3600, default 300). The checks are shared
  with P13 (`checkLockCore`, split out of `parseLockFile`), so a bound can never drift between them.
  `parseLockFile` keeps every message, and `promises` is still checked before `build`. The order
  changes in one way: the shared checks (the area patterns, the case names, the control extensions,
  `timeout_seconds`) now run before `spot_check_percent`, `verifiers`, `workflow`, the promise IDs and
  the verifier names. That only changes which message a file with two errors gets. P13's unit tests pass unchanged (r1 L7).
- **P13's team fields are absent:** `promises`, `verifiers`, `workflow`, `spot_check_percent` and
  `adopt` are refused as unknown. A solo lock promises nothing to anyone.
- **`recorded`** is what `lock add` saw, and is written only by `lock add`:
  - `at` (UTC, RFC 3339) and `commit` (the commit the working tree was on);
  - `checks_sha256`: every file that matched `checks` in the snapshot, with the SHA-256 of its
    snapshot blob (the bytes git stores, after clean filters, r1 L3). The checks are frozen by digest
    only: their content stays in the working tree, where the person keeps it. **Only files matching
    `checks` are frozen** (r1 M6): a test inside the area is area code, mutated like any line, and
    `lock add` warns when area files look like tests (P15's test-path rule) and names them;
  - `outputs_sha256`: the SHA-256 of each case's `.out` file;
  - `strength`: the result of the full run at `lock add` (§2), with its counts.
- **The record of `lock add`** lives outside the working tree, in the clone's **common** git directory
  (`git rev-parse --git-common-dir`), so every worktree of a clone shares it (r1 H2):
  `<common>/proofbound/solo-locks/<name>/<sha256>.add.json` holds the bytes of each lock file this
  clone's `lock add` wrote, and `<sha256>.trust.json` each one `lock trust` accepted, named by the
  SHA-256 of those bytes. They are compared with the snapshot's and `HEAD`'s blobs; in a repository
  whose clean filters rewrite JSON files the two differ, and the lock reads *not recorded* until
  `lock trust` (r2 L6). A renamed lock is a new name and reads *not recorded* until `lock trust` (r2 L1). It is a set, not one value, so switching branches,
  `git stash` or going back to an older lock the person recorded never reads *tests edited* (r1 M5).
  Keeping the bytes, not only the digest, lets `lock check` and `--again` show a field-by-field
  difference (r1 M3). It is per clone: a fresh clone has none (§3).
- **What is read** is the snapshot (P14 §3.1): the lock file, the `.out` files and the checks files
  are the snapshot's blobs, so staged, unstaged and untracked content all count (r1 L3).

## 2. Commands (CLI-INV-199)

```
proofbound lock add <name> --area '<pattern>'… [--checks '<pattern>']… --build '<cmd>'
                    [--run '<cmd>'] [--case <case>='<cmd>']… [--mutants n] [--floor n]
                    [--control-ext .x]… [--timeout s]
proofbound lock add <name> --again
proofbound lock trust <name>
proofbound lock check [<name>…] [--json]
proofbound lock list [--json]
proofbound lock remove <name>
proofbound lock promote <name>
```

These verbs are parsed before P13's (`record`, `adopt`, `seed`, `run`, `seal`), which keep their
meaning. A P13 lock name and a solo lock name may be the same; the verb says which is meant.

**`lock add <name> …`** makes a solo lock from the working tree as it stands:
1. It refuses when a solo lock of that name exists ("use `lock add <name> --again` to record it
   again"), and in a repository set up with `proofbound init` ("a repository with keys uses
   `proofbound lock record`: see P13"), as a Quick Task does (P14 §2).
2. It validates the fields (§1) and takes the snapshot (P14 §3.1).
3. It records each case on a copy of the snapshot: run twice, as `lock record` does; output that
   differs between the two runs is refused ("a case whose output depends on time or randomness cannot
   be part of a lock"), and so is a timeout or output over 1 MiB. The outputs are kept **in memory**.
4. It runs the full lock on the snapshot with those outputs (§4). Only **held (unverified)** is
   accepted (r1 M7). A result of **changed** is refused ("the tests fail on the code as it stands")
   and so is **too weak to tell**, with its reason and what would strengthen it: more cases, fewer
   `--mutants`, or `--control-ext` when no control could be placed, naming the area's extensions
   (r1 L8).
5. **Only then** does it write, in this order: the `.out` files, the lock file with `recorded`, and the
   record of `lock add`, last (r1 M4). Each is written to a temporary name beside it and renamed. A
   refusal, or an interrupt before this step, writes nothing, and under `--again` the previous
   outputs and lock file are left exactly as they were. An interrupt during this step can leave some
   files new and some old, or a temporary file; that reads *tests edited*, and `--again` recovers it
   (r2 L4). Under `--again`, every entry of the `.out` folder that is not a current case's `.out` is
   deleted: a removed case's output, a temporary file left by an interrupt (r2 L5, code round L4).
6. It prints the result, the strength and "commit .proofbound/solo-locks/ to keep this lock; until
   then `lock check` names it as new or re-recorded".
7. The temporary directory must be outside the repository (P15's `tempOutside`, r1 L4).
8. Before step 5, `lock add` refuses when git would ignore the lock file or any `.out`
   (`git check-ignore --no-index`), naming the rule and the `!.proofbound/solo-locks/**` line that
   fixes it, and writes nothing: an ignored output is never committed, so every later check would
   read *tests edited* (code round M2).

**`lock add <name> --again`** records an intended change of behavior, or edited tests. It takes the
existing lock's own fields (the lock file must parse), records the cases again, measures strength
again, and rewrites `recorded` and the record of `lock add`. It prints, against **`HEAD`'s** lock file (r2 M2), every field that changed
(a lowered `floor_percent`, a changed `run`, a removed or added case, a widened `checks`), each
case whose recorded output changed and each checks file whose digest changed, so the person sees
what they are accepting, including a weakened lock (r1 M3). When the working-tree lock file differs
from `HEAD`'s before `--again` runs, it says "the lock file was edited since your last commit" first,
so a hand edit it is about to record is shown, not absorbed. A lock never committed is compared
with this clone's record instead: when it is not one this clone recorded, `--again` says so (code
round L3). It is the only way a lock's expected behavior changes: an intended change is a person's
act on the lock, never an edit to the code that a lock then waves through.

**`lock trust <name>`** accepts the lock as committed at `HEAD` in this clone: a fresh clone, a lock
another person or another clone recorded. It prints the lock's fields, the field-by-field difference
from the newest entry of this clone's record for that name when there is one, and every commit that
touched the lock since that entry (or all of them), then adds `HEAD`'s bytes to the record as a trust
entry. It runs nothing and changes nothing in the working tree. It refuses when the working-tree lock
differs from `HEAD`'s (r2 M1).

**`lock check [<name>…]`** checks every solo lock (or the named ones) against one snapshot of the
working tree, in name order: the locks in the snapshot, and the locks at `HEAD` missing from it. For
each lock it decides **tests edited** first (§3), and runs the lock (§4) only when nothing was edited.
It prints one block per lock (§5). Edge cases (r1 L5):
- no solo lock at all: "no solo locks in this repository", exit 0;
- a named lock that exists neither in the snapshot nor at `HEAD`: a usage error, exit 2;
- a `.json` in the folder whose name breaks the name rule: its own block, *tests edited: not a solo
  lock name*;
- a lock whose run returns an error (a temporary directory, the export): that lock's block says
  "could not run: <error>", the other locks still run, and the exit is 1.

`lock check` checks the **working tree**, not what is staged. In a pre-commit hook that is a superset
of the commit, and a full run with mutants takes minutes; the docs say both (r1 L9). In a hook `HEAD`
is the parent of the commit being made, so a lock being committed reads as re-recorded or new (§3
step 1): it runs, and its block says so (r2 H-1).

**`lock list`** prints each solo lock: name, area, the recorded result and power, when it was
recorded, the commit that last changed it, and whether this clone recorded it, trusted it (its
strength then reads "as written in the file", since no `lock add` here measured it, r2 M1) or needs
`lock trust`. It runs nothing.

**`lock remove <name>`** deletes the lock file and its `.out` folder from the working tree, and prints
the paths it deleted and "commit the removal". The record of `lock add` is kept. It refuses a name
with no solo lock in the working tree. Until the removal is committed, `lock check` prints a block for
the lock at `HEAD`: "removed since your last commit", with nothing run; that block does not change
the exit code, so the commit that removes it is not blocked (r1 H1, r2 H-1).

**`lock promote <name>`** writes nothing (§7).

**Exit codes:**
- `0`: the command did what it says; for `lock check`, every lock checked is held (unverified);
- `3`: `lock check` with any lock changed, tests edited or too weak to tell, for a pre-commit hook;
- `1`: an error (including a refused `lock add`);
- `2`: a usage error;
- `130`: interrupted (the handler is installed before the snapshot, as in P15 §3; temporary copies
  are removed, no report is printed and nothing is written). A run cut short by the interrupt is never
  mapped to a result: a cancelled command reads as a failure with exit -1, so `lock check` and
  `lock add` test `ctx.Err()` when the runner returns and discard its result. The runner itself is
  unchanged, so P13's `lock run` keeps today's behavior on an interrupt (r1 M2, r2 L3).

## 3. Tests edited (CLI-INV-200)

A lock whose inputs changed cannot judge anything: its tests may have been bent to the code. The
reference is **this clone's record** of the lock files `lock add` wrote and `lock trust` accepted, and,
through the lock file's `recorded`, the digests of its outputs and checks; `HEAD` is what a difference
is shown against. Before running a lock, `lock check` compares, in this order, and stops at the first
that reads *tests edited*:
1. **The lock file in the snapshot against this clone's record.** The lock file that will run is the
   snapshot's. When its bytes are in the record (an `add` or a `trust` entry), it may run. When they
   are not, the result is **tests edited**: "the lock file was changed by hand" when `HEAD`'s is in
   the record (with the field-by-field difference from `HEAD`), or "this lock was not recorded in
   this clone; if it is yours, `proofbound lock trust <name>`" when neither is (r1 H2). It is never
   trusted as committed by default.
2. **The lock file in the snapshot against `HEAD`'s.** When they differ, the block says "re-recorded
   since your last commit" with the field-by-field difference, or "new since your last commit"
   (always so with no commit yet, r2 M4), and the lock runs. This makes a re-record visible whoever
   ran it (r1 H1) without blocking the commit that records it (r2 H-1). A lock at `HEAD` missing from
   the snapshot prints "removed since your last commit", runs nothing and leaves the exit code alone.
3. **The recorded outputs**: each case's `.out` in the snapshot against `outputs_sha256`. A missing,
   added or changed `.out` is **tests edited**, naming it.
4. **The checks**: the files matching `checks` in the snapshot against `checks_sha256`. A file that is
   new, gone or changed is **tests edited**, naming up to 10 of them, then "and n more".

A lock file that does not parse is **tests edited: the lock file does not parse (<reason>)**, never an
error that stops the other locks.

**Nothing from an edited lock is ever run.** The commands come from the lock file, so a changed lock
file's commands are not trusted, and a lock whose tests changed has no meaning to run. The block ends
with what to do: `lock trust` or `lock add <name> --again` (step 1), or
`proofbound lock add <name> --again` (steps 3 and 4).

**Every block names the commit that last changed the lock** (`git log -1` over the lock file and its
folder: short sha, date, author, subject; "not committed yet" when there is none, r2 M4, L1), so a
person sees when a lock moved, who committed it and why, even when the result is held (r1 H1).

## 4. Running a solo lock (CLI-INV-201)

The run is P13's (§2, §3 there), by P13's code: `runLock` becomes `runLockFrom(ctx, src, l, seed,
progress)`. **`src` is an interface** (r1 M1), because every git command the run makes must go
through the right object store: the snapshot's tree exists only in its temporary object directory,
and a run that read it through the repository's own `gitBytes` would find no entries, place no
control and read *too weak to tell*, a quiet lie. `src` has three methods: the tree's entries (path,
mode, blob), the export of the files into a directory, and the recorded output of a case. The area
digest for P16's seed is computed by P16 from the same entries (r2 L7).
P13 builds it from `(root, X, Frozen)`, exactly as `runLock` reads them today; P16 builds it from
`snapshot.git`. `lockState.Frozen`, `Commit` and `FrozenSHA` stay P13's.

| | P13 (`runLock`) | P16 (`runSoloLock`) |
|---|---|---|
| the files | `X`'s tree, `.proofbound/` removed, the frozen set laid over (`lockPrepare`) | the snapshot's index checked out (`checkout-index`, as P15), `.proofbound/` removed |
| entries (modes, for symlinks and mutants) | `ls-tree X` | `ls-tree` of the snapshot tree |
| recorded outputs | the frozen `.out` blobs | the snapshot's `.out` files, already checked against `outputs_sha256` |
| seed | the sealing key's signature over `tree` | SHA-256 of `proofbound.solo-lock.seed.v1`, NUL, and the area digest: `lockTreeDigest`'s formula over the snapshot's entries for this one lock (r1 L1) |
| progress | today's lines | P16's own lines: "lock <name>: about n test runs and up to m builds", "lock <name>: the tests pass on the code as it stands, twice", "lock <name>: <P16 result>" |

Everything else is shared and unchanged: the fixed environment (`lockEnv`), a fresh copy per run, the
build before every mutant and control, the two baseline runs, the controls (every valid one must
survive), the mutants (one deleted line each, at most 5 per file, `3 × mutants` tries), power against
the floor, and `lockResultProblem` as defence in depth. With P13's source and P13's progress, `runLockFrom` is
exactly today's `runLock`, every stderr line byte-identical, and P13's tests and demos are its
calibration.

**Progress and reasons are events, not P13's words** (r1 H3). The runner reports typed events (the
estimate, the baselines passed, a control or mutant tried, the result) and a result with a **kind**
(`invalid`, `symlink`, `build`, `tests` (a test, a case, a timeout or output over 1 MiB, its reason in
the detail), `unreliable`, `control`, `weak-no-control`, `weak-few`, `weak-power`, `held`) and its
detail (r2 L7). P13 words them as today (`lock x: FAIL: …`, "on the code as
committed"). P16 words them itself, so no P16 output, stdout or stderr, carries HELD, FAIL, WEAK or
P13's "as committed".

**The seed is predictable.** It depends only on the code, so the same code always draws the same
mutants and `lock check` gives the same answer twice. An agent that knows this can write code that
survives exactly those mutants. That is one more reason the result is unverified (§6).

**Mapping P13's result to P16's words:**

| P13 result and reason | P16 result |
|---|---|
| HELD | held (unverified) |
| FAIL `build`, `tests`, `symlink` | changed: the build fails, a test fails or times out, a case's exit or output differs (its first differing line), output over 1 MiB, a symlink in a locked path |
| FAIL `unreliable` | changed: "the tests passed once, then failed run again unchanged". `lock add` proved them reliable on the recorded code, so this comes from the change (state in HOME or /tmp, say) (r1 M2) |
| FAIL `control` | changed: "the code notices a trailing newline in <file>". `lock add` proved the controls survive on the recorded code, so the new code reads its own bytes (r1 M2) |
| WEAK `weak-*` | too weak to tell, with its reason |
| `lockResultProblem` fires | an error, exit 1, worded by P16: "the lock's run contradicted its own counts" (P13's message holds HELD, r2 L2) |
| an error returned (temporary directory, export) | "could not run: <error>" (§2), exit 1 |
| `ctx` cancelled | no result: exit 130 (§2) |

`l.Invalid` never arises: a solo lock that does not parse is *tests edited* (§3) before any run.

A **changed** result is not a verdict that the code is wrong: the change may be the one the person
wanted. The block says which output differs; `lock add --again` accepts it.

## 5. Output (CLI-INV-202)

```
lock  pricing        area src/pricing/**        recorded 2026-12-14 (power 27/30 = 90%)
last changed in 3f2a91c 2026-12-14 "lock pricing"

held (unverified)    every recorded output matched; power 28/30 = 93% (floor 80%), 3 controls placed, none noticed
```

```
lock  pricing        area src/pricing/**        recorded 2026-12-14 (power 27/30 = 90%)
last changed in 3f2a91c 2026-12-14 "lock pricing"

changed              case bulk-order: line 1 differs: got "90000", recorded "45000"
                     if you meant this change: proofbound lock add pricing --again
```

```
lock  pricing        area src/pricing/**        recorded 2026-12-14 (power 27/30 = 90%)
last changed in 3f2a91c 2026-12-14 "lock pricing"

tests edited         tests/pricing/test.sh changed since the lock was recorded; nothing was run
                     if you made this change on purpose: proofbound lock add pricing --again
```

After the blocks, always:

```
A solo lock is unverified: it checks your own recorded outputs on this machine, and nobody else has run it.
It counts toward a warranty only after a verifier who did not make it seals it (proofbound lock promote <name>).
```

- Before each run, P16's estimate goes to standard error ("lock pricing: about n test runs and up to m
  builds"), and P16's progress lines follow (§4). Standard output holds only the report.
- Every block has a line "last changed in <short sha> <date> <subject>" (§3).
- Paths, reasons and excerpts go through `printableUnit`.
- `--json` prints `proofbound.solo-lock-check.v1`: `locks`, each with `name`, `result` (held
  (unverified) | changed | tests edited | too weak to tell | removed | could not run), `reason`,
  `edited` (the paths), `notes` (a list: re-recorded, differences from `HEAD`), `hint` (the next
  command, when there is one),
  and the counts P13 reports (`controls`, `mutants`, `power_percent`, `floor_percent`), and `limits`
  (the two lines).
- No output, stdout or stderr, prints HELD, FAIL, WEAK, WARRANTED, PROVEN, ACCEPT, NEEDS_WORK or
  VALID (whole words, case-sensitive). The lock's own name and the repository's content (paths,
  commit subjects, output excerpts) are left out of that match, as in P14.

## 6. Trust: what a solo lock can and cannot catch

**It catches:**
- an agent's rewrite that changes an output, breaks a test or the build, or behaves differently on a
  second run (changed);
- code that detects it is being tested by its own source's bytes (the controls: changed);
- tests too weak to notice broken code (too weak to tell);
- an edit to the lock's frozen inputs (the lock file, the `.out` files, the files matching `checks`),
  uncommitted or committed in a clone that did not record it (tests edited);
- a re-record or a removal by anyone, until it is committed: a re-record runs and its block names it
  as re-recorded, with its difference from `HEAD`; a removal reads *removed*. Afterwards the re-record
  shows in the "last changed in" line of every block (code round L1).

**It cannot catch** (r1 H1):
- **an agent that runs `lock add --again` (or `lock remove`) and commits the result.** On one machine,
  with one working tree, nothing tells the agent's command from the person's. The commit is what
  shows it: the "last changed in" line, and `git log -- .proofbound/solo-locks/`. The perimeter hook
  (§8) sees an agent's Edit and Write tools, not its shell commands, and is installed to fail open;
- **an agent that hand-edits the lock, its `.out` files and its digests, commits, and runs
  `lock trust`** (which the block suggests): trust skips `lock add`'s checks, so a trusted lock's
  recorded strength is only what the file says. `lock trust` shows the difference from this clone's
  last record and the commits since, and `lock list` marks the strength (r2 M1);
- **a return to an older lock this clone once recorded** (`git checkout <old> -- .proofbound/solo-locks/`,
  then a commit): the record is a set, so an older, weaker lock reads as recorded. The re-record line
  and "last changed in" show it (r2 M1);
- **an agent that deletes the lock file and changes the code** (`rm .proofbound/solo-locks/pricing.json`):
  `lock check` reads *removed* and exits 0, and once that commit is made the lock is gone and nothing
  is checked. Only `git log -- .proofbound/solo-locks/` shows it; the perimeter hook blocks the
  agent's Edit and Write tools, not `rm` (code round L1);
- an edit to a test or fixture that does not match `checks` (only `checks` is frozen, §1);
- code written to survive the predictable mutants (§4);
- behavior the commands never exercise.

These are the reasons it is unverified. P13 closes each one: a person's version of every input, by
commit author; a verifier key the author does not hold; and a seed from that key.

## 7. Promotion (CLI-INV-203)

`lock promote <name>` writes nothing. It prints:
1. the P13 lock file the person would commit at `.proofbound/locks/<name>.json`: the solo lock's own
   fields unchanged, `recorded` dropped, and `promises`, `verifiers` and `workflow` as placeholders
   to fill in (`"BR-…"`, `"O-…"`, `"fl-…"`, `.github/workflows/proofbound-lock.yml`);
2. the commands that move the recorded outputs (`mkdir -p .proofbound/locks/<name>` and a `git mv`
   per `.out`), then `proofbound lock record <name>` to record them again under P13's rules, and
   `proofbound lock adopt <name>` for checks files no person committed;
3. "This lock counts toward a warranty only after P13's CI seal by an fl- key, which you do not hold.
   Until then it is a candidate." When the repository has no `proofbound init`, it says that comes
   first.

It refuses when `.proofbound/locks/<name>.json` already exists (a P13 lock of that name). For an
`.out` file that was never committed it prints `mv`, not `git mv` (r1 L6). P13 exports with
`git archive`, which applies `export-ignore`, where the solo lock's copy did not: a held solo lock
can fail as a P13 lock when the area depends on an `export-ignore` file, and promote says so when
`.gitattributes` has one (r1 L2).

A promoted lock is a P13 lock and nothing else: P13 never reads `recorded`, the solo lock's result or
its strength. The solo lock is evidence of nothing; the seal is.

## 8. The perimeter hook

While a Quick Task is active, the P14 perimeter hook already refuses edits outside its paths. P16
adds two guarded paths, whether or not a Quick Task is active, for as long as a solo lock exists:
`.proofbound/solo-locks/**` and the common git directory's `proofbound/solo-locks/` records. The
refusal says "a solo lock's files change only through `proofbound lock add`". The hook sees an
agent's file tools, not its shell, and stays optional. §3 is what holds when it is not installed or
is gone around.

## 9. Invariants (proposed CLI-INV rows)

- **CLI-INV-198 (§1):** a solo lock is `.proofbound/solo-locks/<name>.json` with schema
  `proofbound.solo-lock.v1`. Its own fields are checked by the same code as P13's (`checkLockCore`),
  P13's team fields and unknown fields are refused, and `recorded` holds the checks and output
  digests and the strength at `lock add`. P13's `check`, warranty and bench never read it.
- **CLI-INV-199 (§2):** `lock add` records each case twice on the working-tree snapshot, refuses
  output that differs between runs, refuses a lock that is not held (unverified) as it stands,
  refuses in an initialized repository, and writes nothing until the run has passed: the `.out`
  files, the lock file, then the record of `lock add` in the common git directory, last.
  `lock add --again` is the only command that changes what a lock expects, and it names every field,
  case, output and checks file that changed.
- **CLI-INV-200 (§3):** `lock check` reads tests edited before it runs anything: the snapshot's lock
  file against this clone's record (never trusted by default), and the `.out` files and the checks
  files against their digests. Nothing from an edited lock is run. A recorded lock that differs from
  `HEAD`'s runs with its difference printed; a lock removed since `HEAD` prints a block and leaves the
  exit code alone; every block names the commit that last changed the lock. `lock trust` runs nothing,
  refuses an uncommitted lock, prints its difference from the last record and the commits since, and
  adds `HEAD`'s bytes; `lock remove` keeps the record (r2 L8).
- **CLI-INV-201 (§4):** a solo lock runs on P13's runner (`runLockFrom`) with the snapshot as its
  source (through the snapshot's object store) and a seed from the code, and its result maps onto
  held (unverified), changed or too weak to tell by §4's table; a cancelled run is never a result.
  With P13's source and progress, `runLockFrom` is `runLock` unchanged, byte for byte on stderr.
  `lock check` writes nothing to the working tree, the index or the object store.
- **CLI-INV-202 (§5):** no solo-lock output, on stdout or stderr, prints P13's HELD, FAIL or WEAK or a
  team verdict word, and every `lock check` prints the two limit lines. `lock check` exits 3 when any lock is not held
  (unverified).
- **CLI-INV-203 (§7):** `lock promote` writes nothing, and what it prints is a P13 lock file that
  `parseLockFile` refuses until its placeholders are filled in, so a promoted lock cannot count before
  a person names its promises and an `fl-` verifier seals it.

## 10. Tests (derived from §9)

- `TestSoloLockFile`: a valid file parses; each of P13's bounds is refused through `checkLockCore`
  (the same table P13's tests use); `promises`, `verifiers`, an unknown field, and `run` with empty
  `checks` are refused. P13's `parseLockFile` tests pass unchanged.
- `TestSoloLockAdd`: a `run` whose `checks` match no file is refused (r2 M3); `lock add` writes the lock, the `.out` files and the record, and `git status`
  shows only `.proofbound/solo-locks/` while `count-objects` is unchanged; a case printing the time
  is refused; a lock whose run fails, and a lock too weak to tell, are refused and **leave no file**;
  an interrupted add leaves no file; in an initialized repository it is refused; area files that look
  like tests are named in a warning.
- `TestSoloLockResults`, one scripted repository, the rewrite **uncommitted and adding an untracked
  area file** (so a run that read the repository's objects instead of the snapshot's would fail,
  r1 M1):
  - a rewrite that keeps every output, with strong tests: held (unverified);
  - a rewrite that changes one case's output: changed, naming the case and the line;
  - code that keeps state between runs: changed (passed once, then failed);
  - an edit to a checks file, then to an `.out`, then to the lock file: tests edited each time, and
    a sentinel in `build` proves nothing was run. **Positive control:** the same sentinel fires on the
    unedited lock;
  - an edit to `README.md`, outside the area, the checks and the lock: **not** tests edited (the
    neutral control, r1 L9);
  - tests that assert nothing beyond the exit code: too weak to tell.
- `TestSoloLockReRecord` (r1 H1, M3, M5, r2 H-1, M2): `lock add --again` names a lowered
  `floor_percent` and a removed case, and a floor lowered by hand before `--again`; until committed,
  `lock check` runs the lock with "re-recorded since your last commit" and the difference; **a commit
  of the re-record through an installed pre-commit hook running `lock check` succeeds**; after it,
  "last changed in" names that commit. A hand edit to the lock file reads tests edited. `lock remove`
  prints "removed" and exits 0. A branch switch back to an older recorded lock reads held. With no
  commit yet, a lock reads "new" and "not committed yet" (r2 M4).
- `TestSoloLockClone` (r1 H2): in a linked worktree the record is shared and the lock holds; in a
  fresh clone, and with the record deleted, the lock reads tests edited (not recorded) and holds after
  `lock trust`; a lock edited, re-digested and committed in a clone that never recorded it reads tests
  edited; `lock trust` prints its difference from the last record and refuses an uncommitted lock.
- `TestSoloLockUntouched`: index bytes, `git status`, `count-objects` and a hash of every file in the
  working tree are equal before and after `lock check`, an erroring one and a cancelled one; the
  cancelled one exits 130 and never prints *changed*.
- `TestSoloLockWords`: no output, **stdout and stderr**, of `add`, `check` (all four results),
  `list`, `trust`, `promote` and an interrupted check holds a forbidden word. **Positive control:** the
  matcher finds HELD in "HELD"; it does not find it in "held (unverified)".
- `TestSoloLockPromote`: nothing is written; the printed P13 file fails `parseLockFile` as printed,
  and passes once its placeholders are replaced; an existing P13 lock of that name is refused.
- `TestSoloLockPerimeter`: the hook refuses an edit to a solo lock's files and its record.
- P13's tests (`lock_flow_test.go`, `lock_unit_test.go`) and the P13 demo on Spec Kit and OpenSpec
  pass unchanged: the shared runner's calibration, including P13's stderr lines.

## 11. Payoff (Law 11)

`docs/releases/p16/demo-solo-lock.sh [workdir]` runs a small shell repository, with no `init` and no
keys, on a plain, a Spec Kit and an OpenSpec repository:
- the person locks `src/pricing/**` with a test and two cases: held (unverified) at `lock add`, then
  commits the lock;
- an "agent" refactors the code without changing its behavior: held (unverified);
- an "agent" changes one price: changed, naming the case and the line; `lock check` exits 3;
- an "agent" edits the test to make it pass: tests edited, nothing run;
- a second lock with a test that checks nothing: too weak to tell;
- `lock add --again` accepts an intended change: `lock check` runs it, held, and names the re-record
  until it is committed;
- `lock promote` prints the P13 draft and changes nothing in `git status`;
- it prints DEMO PASSED. The P13 demo still prints DEMO PASSED on both kits.

## 12. Non-goals

- Reading a solo lock as evidence, in any command, in any repository.
- A solo lock in `.proofbound/locks/`, or P13 fields left empty.
- A time budget for `lock check` (the estimate is printed first; `mutants` lowers the cost).
- Running a solo lock in CI or on a commit other than the working tree.
- Keeping the checks files' content: they are frozen by digest only.

# Spec: a first start that was killed is finished on the next start

**Status:** draft 3, 2026-11-29, accepted for build (Law 11 budget spent: round 2 found 1 MED, fixed
here without a third round).
Resolves `DEF-FIRST-START-CRASH-001`. **Built 2026-11-29** under `CI-first-start-crash-k4w9tq`.
**Owner context:** the owner put this item in the v0.3.2 launch scope on 2026-11-29 ("yes to all").
**Review budget (Law 11):** at most 2 non-author spec rounds, 1 code round.
**Package:** `kernel/internal/store` (Law 6: its `SPEC.md` gains the rows in §6 before code).

## 0. The gap

`Open` writes the identity marker `<DataDir>/.proofbound-identity` only as its last step, after the
server started, the pool pinged and migrations ran (`kernel/internal/store/store.go:139-146`), with a
plain `os.WriteFile` (`store.go:140`). Before the marker exists, `embeddedIdentityFor` reads a
directory that has `PG_VERSION` and no marker as a **legacy cluster** (made under the project's former name) (`store.go:165-166`). So
the next start asks embedded-postgres for user and database `vera` (`store.go:113`).

embedded-postgres skips `initdb` and `CREATE DATABASE` whenever `PG_VERSION` matches
(`embedded-postgres@v1.31.0/embedded_postgres.go:111-137`, `dataDirIsValid` at :257). It then polls for
`startTimeout`, 15 s by default (`config.go:44`), and fails with "timed out waiting for database to
become available" (`prepare_database.go:136`).

So a run killed anywhere between `initdb` writing `PG_VERSION` and the marker write fails **forever**.
That's wider than the deferral row says: a kill after `CREATE DATABASE proofbound`, or during
`migrate`, misreads the same way. The only recovery today is `rm -rf .proofbound/db`.

**The same library path silently empties a real ledger.** When `PG_VERSION` is missing or doesn't
match the configured major (V16 by default, `config.go:39`), `cleanDataDirectoryAndInit` runs
`RemoveAll(dataPath)`. The store SPEC's INV-33 (`SPEC.md:699`, row `:1488`) promises a refusal, but
`store.go` has no version check: the only `PG_VERSION` read is `store.go:165`. This slice implements
INV-33 (rule 5).

**Why the recovery is safe:** no event can reach a cluster before `Open` returns, and `Open` returns
only after the marker is written (`store.go:139-147`). Appends, imports and syncs all need a `*Store`
(`store.go:243`, `:471`, `:525`). So a cluster that Proofbound initialized, with no valid marker, has
never held an event. The fix needs a reliable signal that Proofbound initialized it.

## 1. The rule (store INV-53, INV-54; INV-33 implemented)

1. **A first-start sentinel.** In embedded mode, after the lock is held and before `server.Start`,
   `Open` writes `<DataDir>.first-start` when `<DataDir>/PG_VERSION` and the marker are both absent,
   which means embedded-postgres is about to run `initdb`.
   - **Location:** beside the data directory, like `.lock` and `.log`. Inside it, the library's
     `RemoveAll(dataPath)` would take it.
   - **A failed sentinel write fails `Open`,** releasing the lock, before `Start`.
   - **Marker present, PG_VERSION absent:** `Open` writes no sentinel. Rule 5 refuses that state.
2. **The marker is written atomically, and only a recognized marker counts.**
   - The marker is written to `<DataDir>/.proofbound-identity.tmp` and then renamed into place.
     - The marker is written only when it is absent or its trimmed content differs. That avoids a
       rename over an open file on Windows on every start.
     - A leftover `.proofbound-identity.tmp` is ignored, and overwritten by the next write.
   - **Marker states.** Content is compared after trimming whitespace.
     - **Recognized:** `proofbound-v1` or `vera-v1`.
     - **Absent, for rule 3:** a missing file, an empty file, or a torn one whose content is a strict
       prefix of `proofbound-v1` or `vera-v1`.
     - **Anything else:** today's refusal (`store.go:158-159`, unchanged), and rule 3 never removes
       the directory.
   - `Open` removes the sentinel after the rename. A removal returning `ErrNotExist` counts as removed.
     Any other removal error fails `Open`, and the next `Open` handles it as rule 3's second case.
3. **Recognize and redo (INV-53).** On `Open`, before `embeddedIdentityFor`:
   - **Sentinel present, marker absent (rule 2's meaning), and `PG_VERSION` absent or not older than the
     sentinel (mtime):** a first start that never finished.
     - `stopOrphan` runs as today, trying every identity (`orphan.go:80-87`).
     - `Open` removes `DataDir`, logs the §3 line, and continues as a fresh start
       (`proofbound-v1`, the library runs `initdb`).
     - The sentinel is kept until rule 2 removes it. If `RemoveAll` fails partway, `Open` fails, and
       the sentinel stays so the next start retries.
   - **Sentinel present, recognized marker present:** the kill came between rename and removal.
     `Open` removes the sentinel and opens normally.
   - **Sentinel present, no marker, `PG_VERSION` older than the sentinel:** that cluster predates
     the sentinel, so Proofbound didn't initialize it here. Nothing is removed, and `Open` goes on to
     rule 4.
   - **No sentinel:** behaviour is unchanged, legacy fallback included.
4. **A stuck cluster made before this fix (no sentinel).** Its files can't tell it apart from a legacy
   cluster, so it isn't removed. When `server.Start` fails, there's no recognized marker, and the error
   is the health-check timeout, `Open` wraps the error with the §3 advice.
5. **INV-33, implemented.** In embedded mode, before `server.Start`:
   - a `PG_VERSION` whose major doesn't match the major `Open` configures (the library's
     prefix rule, `dataDirIsValid`) returns `ErrConfig` naming both versions and releases the lock;
   - a recognized marker with `PG_VERSION` absent returns `ErrConfig`, because that ledger lost its
     cluster files and the library would `RemoveAll` it.
6. **Open's own recovery never removes a real ledger (INV-54).** Rule 3's first case is the only path
   in `store` that removes a data directory. It never removes:
   - a directory with a recognized marker;
   - a directory without a sentinel;
   - a cluster older than the sentinel.

   `DatabaseURL` mode reads and writes no sentinel (INV-26).

   The library's own wipe (`cleanDataDirectoryAndInit`, `embedded_postgres.go:111-115`) runs whenever
   `PG_VERSION` is missing or mismatched. Rule 5 closes two of its cases: a mismatched `PG_VERSION`,
   and a recognized marker with no `PG_VERSION`. **One case stays open on purpose:** no
   `PG_VERSION` and no recognized marker. That directory is treated as empty, as it is today, and
   the library wipes and initializes it.
7. **Config guard.** `normalized()` refuses a `RuntimeDir` that is the sentinel path, as INV-27 already
   refuses the `.lock` path (`normalized` in `lock.go`; that refusal was missing and was added with this build), because the library's `RemoveAll(runtimePath)` would take
   the sentinel.

## 2. Deterministic kill-mid-start (test seam)

- **Fault seam.** An unexported package variable `firstStartStage func(stage string)` stays nil in
  production. `Open` calls it at three points:
  - `"started"`: after `server.Start` succeeds (`store.go:114-118`), before the pool;
  - `"migrated"`: after `migrate` (`store.go:133-138`), before the marker write;
  - `"marked"`: after the marker rename, before the sentinel is removed.
- **The child.** `TestOrphanChild` (`orphan_test.go:20`) takes a stage in its env spec. The child
  prints `child-at-<stage>` and blocks there, and the parent kills it on that line, as `killedChild`
  does (`orphan_test.go:166-212`). Only `Process.Kill` is used, so it's portable.
- **The deferral's exact state.** At `"started"`, the child first runs `DROP DATABASE proofbound` over a
  connection to `postgres`, then blocks. That leaves initdb done, no ledger database, an orphaned
  server and no marker.

## 3. User-facing words

- **Recovered (rule 3):** nothing extra on the CLI. `<DataDir>.log` (INV-52) gets: `proofbound:
  <DataDir> was left half-made by a proofbound stopped during its first start; it never held a
  ledger, so it was removed and initialized again`.
- **Stuck (rule 4):** `embedded postgres (server log: <log>): <DataDir> has no identity marker and did
  not answer as a ledger. If a proofbound was stopped during its first start, it holds no events:
  remove <DataDir> and run again. If it is a ledger from before 2026-09-10, keep it and report this.`
- **INV-33 (rule 5):** `<DataDir> was written by PostgreSQL <on-disk>, and this proofbound runs
  <configured>; refusing to start it (it would be wiped). Run the release that wrote it, or report
  this; do not delete <DataDir>.`

## 4. What this is not

- Not a "finish creating the database" path, and not a repair of a cluster that once held a ledger.
- Not crash consistency for power loss: there's no `fsync`, and a process kill leaves the page cache
  intact.
- Not `DatabaseURL` mode, and not automatic repair of a pre-fix stuck cluster (D1).
- **Not a precise clock.** The mtime condition (rule 3) has these edges:
  - coarse filesystem mtimes round both files alike, and "equal" counts as a first start. That is
    safe, because a cluster `initdb` made after the sentinel was written can't hold events;
  - a clock stepped back between the sentinel write and `initdb` makes `PG_VERSION` look older. That
    fails safe, to rule 4's advice;
  - a wipe of a real ledger needs three things at once: a stale sentinel, a missing or torn marker,
    and a restore that doesn't preserve mtimes.

## 5. Tests (`orphan_test.go`, `surface_test.go`, untagged)

**Recovered.** Each case is followed by an `Open` that serves, appends, closes and re-opens with the
event at its seq (INV-31). The cases:
- killed at `"started"` after dropping the ledger database;
- killed at `"started"`;
- killed at `"migrated"`;
- a truncated marker (0 bytes) plus a sentinel.

**Stale sentinel:**
- killed at `"marked"`: `Open` keeps the event and removes the sentinel;
- a sentinel planted beside a completed ledger with one event, its marker removed, and its
  `PG_VERSION` mtime set older than the sentinel (`os.Chtimes`). It is **not** removed: `Open` fails
  with rule 4's advice, and after the marker is restored the event is still there.

**Stuck (rule 4).** This replaces the old `orphan_test.go:79` test. Its child finished `Open`, so the
sentinel was already removed. It then deletes the marker, which gives the rule-4 fixture: a real
Proofbound-initialized cluster with no marker and no sentinel. The orphan is still stopped (that
test's existing assertion). `Open` fails with rule 4's advice, and a canary file in `DataDir` survives.

**INV-33:**
- a real cluster whose `PG_VERSION` is rewritten to `15`: `ErrConfig` naming 15 and 16, the canary
  survives, and the lock is released;
- marker present with `PG_VERSION` deleted: `ErrConfig`;
- the existing `TestOpen_FailureRoutesReleaseTheLock` row is pointed at these cases.

**Fail-closed:**
- the sentinel's directory is read-only: `Open` fails before `Start`, and `PG_VERSION` is never
  created;
- `RuntimeDir` equal to the sentinel path: `ErrConfig`;
- a `DatabaseURL` Open leaves no sentinel.

**Calibration:**
- positive controls (must fail):
  - drop rule 3's removal: the four recovered cases time out;
  - write the sentinel inside `DataDir`: the `"started"` case fails;
  - drop the "no recognized marker" condition: the `"marked"` case loses its event;
  - drop the mtime condition: the old-cluster case loses its event;
  - drop rule 5's check: the `15` case's canary is gone;
- neutral control (must survive): the `"marked"` case with rule 3's second branch removed. The event
  survives, and the sentinel is still removed by the end-of-Open removal (rule 2).
- **Marker cases:**
  - a marker reading `proofbound-v` (torn) plus a sentinel is re-initialized;
  - a marker reading `unknown` plus a sentinel is refused, and its canary survives;
  - a leftover `.proofbound-identity.tmp` beside a valid marker is ignored.

## 6. Contract rows (`kernel/internal/store/SPEC.md`)

- **New:**
  - INV-53, recognition and re-init (rules 1-3);
  - INV-54, rule 6's wording.
- **Amended:**
  - INV-28's row: the no-marker case asserts rule 4;
  - INV-33: implemented, with a mismatch test, and the marker-without-PG_VERSION refusal;
  - INV-27: the sentinel path joins the `.lock` path clause;
  - INV-52: the recovery line.
- **Unchanged, stated:** INV-26, INV-30, INV-31.

## 7. Decisions (defaults marked)

- **D1, a stuck cluster made before the fix.** **Default: advise, don't remove (rule 4).** Probing
  roles over a separate `pg_ctl start` is more code, for a window that only pre-v0.3.2 binaries had.
- **D2, remove or move aside.** **Default: remove** (rule 6 bounds it). Moving aside costs ~40 MB per
  occurrence.
- **D3, INV-33 now.** **Default: implement in this slice (owner's default, round 1).**
- **D4, release.** **Default: fold into v0.3.2.**

## Review and amendments

**Round 1 (non-author, 2026-11-29): NEEDS_WORK, 5 MED and 3 LOW, all fixed in draft 2.**

| ID | Sev | Finding | Handled |
|---|---|---|---|
| F1 | MED | the old `orphan_test.go:79` test leaves no sentinel, so it's rule 4's case | §5 "Stuck": that test asserts rule 4 and serves as the fixture |
| F2 | MED | a fake PG_VERSION fixture is wiped by the library or fails at start | fixtures are real Proofbound-initialized clusters (§5) |
| F3 | MED | INV-54 overclaimed; INV-33 isn't implemented | INV-54 reworded (rule 6); INV-33 implemented (rule 5, D3); dropped from "unchanged" |
| F4 | MED | torn marker write | temp file plus rename; only a recognized marker counts; truncated-marker test |
| F5 | MED | a stale sentinel is the only guard | failed removal fails Open; mtime condition; old-cluster test |
| F6 | LOW | sentinel write, partial RemoveAll, marker without PG_VERSION | rules 1, 3, 5 |
| F7 | LOW | missing positive control | added (§5) |
| F8 | LOW | RuntimeDir equal to the sentinel path | refused (rule 7) |

**Round 2 (non-author, 2026-11-29, the last): NEEDS_WORK, 1 MED and 4 LOW, all fixed here without a
third round.**

| ID | Sev | Finding | Handled |
|---|---|---|---|
| N1a | MED | an unrecognized non-empty marker counted as absent | absent means only missing, empty, or a strict prefix of a known marker; anything else keeps the refusal (rule 2); tests |
| N1b | MED | rule 6 overclaimed the library's wipe | rule 6 names the one open case: no `PG_VERSION` and no recognized marker, treated as empty |
| N2 | LOW | ErrNotExist on sentinel removal; the neutral control's result | ErrNotExist counts as removed; the control expects the sentinel removed |
| N3 | LOW | mtime edge cases | stated in §4 |
| N4 | LOW | rename on every start (Windows); leftover tmp | marker written only when absent or different; tmp ignored |
| N5 | LOW | INV-33 message has no next step | added (§3) |

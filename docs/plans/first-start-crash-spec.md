# Spec: a first start that was killed is finished on the next start

**Status:** draft 1, 2026-11-29, **not built**. Resolves `DEF-FIRST-START-CRASH-001` when built.
**Owner context:** the owner put this item in the v0.3.2 launch scope on 2026-11-29 ("yes to all").
**Review budget (Law 11):** at most 2 non-author spec rounds, 1 code round.
**Package:** `kernel/internal/store` (Law 6: its `SPEC.md` gains the rows in §6 before code).

## 0. The gap

`Open` writes the identity marker `<DataDir>/.proofbound-identity` only as its last step, after the
server started, the pool pinged and migrations ran (`kernel/internal/store/store.go:139-146`). Before
the marker exists, `embeddedIdentityFor` reads a directory that has `PG_VERSION` and no marker as a
**legacy (VERA) cluster** (`store.go:165-166`), so the next start asks embedded-postgres for user and
database `vera` (`store.go:113`).

embedded-postgres skips `initdb` and `CREATE DATABASE` whenever `PG_VERSION` matches
(`embedded-postgres@v1.31.0/embedded_postgres.go:111-137`, `dataDirIsValid` at :257). Then it polls the
database for `startTimeout`, 15 s by default (`config.go:44`), and fails with "timed out waiting for
database to become available" (`prepare_database.go:136`).

So a run killed anywhere between `initdb` writing `PG_VERSION` and the marker write fails **forever**.
That is wider than the deferral row says ("before the ledger database exists"): a kill after `CREATE
DATABASE proofbound`, or during `migrate`, misreads the same way. The existing orphan test simulates
this state by deleting the marker and only asserts the port is freed. It says outright that the
following `Open` "then fails on the half-made cluster" (`orphan_test.go:76-98`). The only recovery
today is `rm -rf .proofbound/db`.

**Why that's safe to automate:** no event can reach a cluster before `Open` returns, and `Open` returns
only after the marker is written (`store.go:139-147`). Appends, imports and syncs all need a `*Store`
(`store.go:243`, `:471`, `:525`). A cluster Proofbound initialized itself, with no marker, has
therefore never held an event. The fix needs only a way to know "Proofbound initialized this itself",
without guessing from the files.

## 1. The rule (store INV-53, INV-54)

1. **A first-start sentinel.** In embedded mode, after the lock is held and before `server.Start`,
   `Open` writes `<DataDir>.first-start` (a sibling, like `<DataDir>.lock` and `<DataDir>.log`) when
   `<DataDir>/PG_VERSION` and the marker are both absent, which means embedded-postgres is about to
   `initdb`. It goes beside the data directory, not inside it, because `cleanDataDirectoryAndInit`
   runs `RemoveAll(dataPath)` (`embedded_postgres.go`, `cleanDataDirectoryAndInit`). `Open` removes the
   sentinel **after** the marker write succeeds, never before.
2. **Recognize and redo (INV-53).** On `Open`, before `embeddedIdentityFor`:
   - **sentinel present, marker absent:** the directory is a first start that never finished.
     - `stopOrphan` runs as today. It already tries every identity (`orphan.go:80-87`), so a server
       the killed run left behind is stopped.
     - `Open` removes `DataDir`, writes one line to the server log (§3), and continues as a fresh
       start: the identity is `proofbound-v1` and embedded-postgres runs `initdb`.
   - **sentinel present, marker present:** the kill came between the two writes. `Open` removes the
     sentinel and opens normally.
   - **no sentinel:** behaviour is unchanged, legacy fallback included.
3. **Never a real ledger (INV-54).** `Open` removes a data directory only under rule 2's first case.
   - A directory with a marker is never removed.
   - A legacy cluster (PG_VERSION, no marker, written before `45af90d`, 2026-09-10) has no sentinel,
     so it is never removed.
   - `DatabaseURL` mode writes and reads no sentinel (INV-26 unchanged).
4. **A stuck cluster made before this fix (no sentinel).** It can't be told apart from a legacy
   cluster by its files, so it isn't removed. Instead, when `server.Start` fails, the marker is absent
   and the error is the health-check timeout, `Open` wraps the error with the §3 advice.

## 2. Deterministic kill-mid-start (test seam)

- **Fault seam.** An unexported package variable `firstStartStage func(stage string)` stays nil in
  production. `Open` calls it at two points:
  - `"started"`: after `server.Start` succeeds (`store.go:114-118`), before the pool;
  - `"migrated"`: after `migrate` (`store.go:133-138`), before the marker write.
- **The child.** It extends `TestOrphanChild` (`orphan_test.go:20`) with a stage in its env spec. The
  child sets the seam to print `child-at-<stage>` and block. The parent kills it on that line, the
  way `killedChild` kills on `child-ready` (`orphan_test.go:166-212`). No timing, no signals beyond
  `Process.Kill`, so it's portable to the Windows lock build.
- **The "after initdb, before the ledger database" case.** At `"started"` the child first runs
  `DROP DATABASE proofbound` over a connection to `postgres`, then blocks. That reproduces the
  deferral's exact state: initdb done, no ledger database, an orphaned server, no marker.

## 3. User-facing words

- **The recovered case (rule 2).** The CLI prints nothing extra, and the run just works. The server
  log (`<DataDir>.log`, INV-52) gets: `proofbound: <DataDir> was left half-made by a proofbound
  stopped during its first start; it never held a ledger, so it was removed and initialized again`.
- **The pre-fix stuck case (rule 4).** The error reads:
  `embedded postgres (server log: <log>): <DataDir> has no identity marker and did not answer as a
  ledger. If a proofbound was stopped during its first start, it holds no events: remove <DataDir>
  and run again. If it is a ledger from before 2026-09-10, keep it and report this.`

## 4. What this is not

- Not a "finish creating the database" path. Re-init is one `RemoveAll` plus the library's own fresh
  path; finishing would need a server start outside embedded-postgres, with its own health check.
- Not a repair of a cluster that once held a ledger, not crash consistency for power loss (no
  `fsync` of the sentinel: a process kill leaves the page cache intact), and not `DatabaseURL` mode.
- Not automatic repair of a stuck cluster made before the fix (rule 4, decision D1).

## 5. Tests (`orphan_test.go`, untagged, so `make check` runs them)

**Recovered, each followed by an `Open` that serves, appends, closes and re-opens with the event still
at its seq (INV-31):**
- killed at `"started"` after dropping the ledger database (the deferral's case);
- killed at `"started"`;
- killed at `"migrated"`.

**Stale sentinel:** a sentinel planted beside a completed ledger that holds one appended event (the
kill between marker and sentinel removal). `Open` keeps the event and removes the sentinel.

**Never touched (INV-54):**
- a legacy fixture (PG_VERSION, no marker, no sentinel, plus a canary file in `DataDir`). After
  `Open` fails, the canary is still there and the error carries rule 4's advice;
- a `DatabaseURL` Open leaves no sentinel.

**Calibration:**
- positive control (must fail): drop rule 2's removal, and the three recovered cases fail with the
  timeout;
- positive control (must fail): write the sentinel inside `DataDir`, and the `"started"` case fails,
  because `RemoveAll` took it with the cluster;
- neutral control (must survive): the stale-sentinel case with rule 2's second branch removed. The
  event survives (only the sentinel lingers), which proves the marker, not the sentinel, guards a real
  ledger.

The existing test at `orphan_test.go:79` is narrowed: its `Open` must now **succeed**.

## 6. Contract rows (`kernel/internal/store/SPEC.md`)

- **New:**
  - INV-53, a first start killed before the marker is recognized by its sentinel and re-initialized;
  - INV-54, a data directory with a marker, or without a sentinel, is never removed.
- **Amended:**
  - INV-28's row, whose test now asserts the follow-on `Open` serves;
  - INV-52, which gains the recovery line;
  - INV-27, whose note adds that a `RuntimeDir` equal to the sentinel path only disables recovery (the
    library's `RemoveAll(runtimePath)` deletes the sentinel), so it is not refused.
- **Unchanged, stated:** INV-26, INV-30, INV-31, INV-33.

## 7. Decisions (defaults marked)

- **D1, a stuck cluster made before the fix.** **Default: advise, don't remove (rule 4).** The
  alternative is to probe roles over a separate `pg_ctl start`. A cluster whose superuser is
  `proofbound`, with no `events` rows, would be re-initialized. That's more code and a second server
  start path, for a window that existed only on pre-v0.3.2 binaries.
- **D2, remove or move aside.** **Default: remove.** The sentinel proves the directory is one Open
  created and never handed out. Moving it aside (`<DataDir>.half-made-<unix>`) costs ~40 MB per
  occurrence and no user would ever need it.
- **D3, release.** **Default: fold into v0.3.2** (the roll-into-v0.3.2 rule until launch eve).

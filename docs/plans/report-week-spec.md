# Spec: `report week` reads v2 obligation verdicts

**Status:** draft 3, 2026-11-29, accepted for build (Law 11 budget spent: round 2 found 1 MED, fixed
here without a third round).
Resolves `DEF-REPORT-WEEK-V2-001` when built.
**Owner context:** the owner put this item in the v0.3.2 launch scope on 2026-11-29 ("yes to all").
**Review budget (Law 11):** at most 2 non-author spec rounds, 1 code round.
**Package:** `kernel/internal/projections` (rows in its `SPEC.md`, §6), plus a CLI end-to-end test.

## 0. The gap and its root cause

`proofbound report week` (`kernel/internal/cli/cli.go:1280-1292`) runs `applyProjection`
(`cli.go:1288`), then calls `Projector.ReportWeek` (`kernel/internal/projections/report.go:21`). That
runs in two phases:

1. **`Ensure`, then the four view reads** (`report.go:25-49`). These already handle v2.
   - `reduceReview` dispatches on `schema` (`projections.go:415-460`). A
     `proofbound.obligation-verdict.v2` event goes to `reduceObligationVerdict`.
   - That reducer writes each v2 finding into `reviews_view` too (`projections.go:571`), so the
     report's `reviews` section already lists v2 findings.
2. **`readRedVerdictChains`** (`report.go:320-357`). This is the failure. It re-reads raw events and
   treats every `reviews`/`review.verdict` event as v1:
   - it unmarshals every such event into the v1 `reviewPayload` (`report.go:327`);
   - it calls the v1 `validate()` (`report.go:331`), which requires `schema == "vera.verdict.v1"`
     and a v1 `artifact_sha` field (`projections.go:808-810`).

   A v2 event carries `artifact_sha256` and its own schema (`connector/reviews/v2.go:35-47`), so it
   fails with `invalid or missing review field`. `ReportWeek` returns
   `report: read review chains: review event <id>: invalid or missing review field` (`report.go:52`).

So one v2 verdict sealed in the window breaks the whole report. That means every tenant using
OpenSpec or Spec Kit, because `review seal` writes only v2.

- **Requirement reviews** (`proofbound.requirement-review.v1`) are kind `requirement.reviewed`
  (`core/core.go:33`), and the filter at `report.go:323` already skips them.
- **v1 coverage:** the integration tests cover v1 only (`report_integration_test.go`, tagged
  `integration`, so `make check` doesn't run them).

**A second, quieter fact.** `review seal` writes `Findings: []` (`starter.go:652`), so a sealed
verdict adds no row to `reviews_view`, and the `reviews` section prints `count=0` for it. A sealed
verdict shows up only as a marker in `red_verdict_chains`.

## 1. The rule (P-INV-36)

1. **One parser for a review event's chain fields.**
   - **Precondition, part of P-INV-36:** `report week` reads chains only after `applyProjection` and
     `Ensure` succeeded over every seq (`cli.go:1288`, `report.go:25`). So every review event has
     already passed `reduceReview`'s full checks, including its database cross-checks
     (`projections.go:464-560`).
   - A new pure function, `verdictMarker(e core.Event) (status, reviewedCommit string, err error)`,
     probes `schema` as `reduceReview` does:
     - **`vera.verdict.v1`:** today's lenient `json.Unmarshal` and `validate()`, unchanged, so v1
       output can't move;
     - **`proofbound.obligation-verdict.v2`:** a strict `decode` into
       `connectorreviews.ObligationVerdict` (as `projections.go:445` does). It then calls `checkV2Envelope(v, nativeID) error`, **one shared
       function** (Law 2) that `reduceObligationVerdict` also calls, in place of its own copies.
       `checkV2Envelope` holds every check that needs no database:
       - the schema, `VerdictID == NativeID`, `ReviewedCommit` matching `gitPattern`, a status of
         `ACCEPTABLE`/`NEEDS_WORK`, a non-empty `DeclaredReviewer`, and `ArtifactSHA256` matching
         `hexPattern` (`projections.go:464`);
       - `ChangeIntent.Source` has the `intent.` prefix (`:474-477`);
       - each outcome is `SATISFIED`, `NOT_SATISFIED` or `INCONCLUSIVE` (`:525`);
       - an `ACCEPTABLE` verdict has no non-satisfied outcome (`:567-568`).

       The reducer keeps its database checks, and its error texts are unchanged;
     - **any other schema:** an error naming it (`projections.go:459`), which keeps P-INV-10.

     `readRedVerdictChains` uses it in place of `report.go:327-334`.
2. **A v2 verdict is a chain marker like a v1 verdict.** `NEEDS_WORK` is red. The chain rule is
   unchanged (`report.go:340-355`): a red verdict, then at least one commit, then the next verdict.
3. **v1 output is byte-identical.** For a ledger with only v1 events, the report is the same bytes as
   today.

## 2. What the report says about review states (signed reviews, fix-forward)

- **`report week` is a digest of the record, not a verdict.**
  - The `reviews` section lists each recorded finding's `status`, `severity` and proof event
    (`report.go:401-408`). Sealed verdicts carry no findings, so they don't appear there (§0).
  - `red_verdict_chains` lists NEEDS_WORK, then commits, then the next review.
  - It doesn't print PASS, WARRANTED or FIXED FORWARD.
- **Signed reviews (CLI-INV-98):** `check` counts only signed rows by keys declared at the base. The
  report keeps listing every recorded verdict, signed or not, because it reports what was recorded
  (decision D1).
- **Fix-forward (CLI-INV-97):** a FIXED FORWARD state lives in `check` and the bundle
  (`cli/bundleview.go:45-83`), not in the projections. A fix-forward review is a v2 verdict on a later
  commit C, so under rule 2 it appears as the "next verdict" that closes a red chain. Nothing more is
  added: the report doesn't re-derive the CLI-INV-97 rule.

## 3. What this is not

- No new report section, no change to the text format, no new projection table or migration.
- Requirement reviews aren't added to the report.
- Sealed verdicts aren't listed from `obligation_verdicts_view`. That's a possible follow-up (D5).
- The chain rule doesn't become per-change (D2). Today "the next verdict" is the next review event of
  any change, and that stays.

## 4. Tests

**Unit (untagged `report_test.go`, so `make check` runs it):** `verdictMarker` on:
- a v1 payload (ACCEPTABLE and NEEDS_WORK);
- a v2 payload with the real field set (built from `connectorreviews.ObligationVerdict` and
  marshalled);
- `checkV2Envelope`, one case per check, each run through both callers. The cases are the wrong
  schema, a `VerdictID` other than `NativeID`, a bad commit, status `MAYBE`, an empty reviewer, a bad
  digest, a change-intent source without `intent.`, an outcome `MAYBE`, and `ACCEPTABLE` with a
  `NOT_SATISFIED` outcome. The existing `TestObligationVerdictProjectionValidation` cases keep their
  error texts;
- each v2 envelope violation from rule 1, one per case: `VerdictID` other than `NativeID`, an empty
  reviewer, a bad digest, status `MAYBE`, a bad commit;
- a v2 payload with an unknown extra field (an error);
- an unknown schema (an error naming it).

**End to end (untagged, `kernel/internal/cli/report_week_test.go`).** It drives the real
`review draft` and `review seal` on real commits, not `sealDraft`'s fixed commit. It sets up the sdd
tenant with `testsRepoWith` and commits with `uiCommit`, as `agentreview_test.go:381-397` does, with
the reviewer's key declared first. `sync all` runs git before reviews (`cli.go:1242`, `:1263`), so the
test syncs after each step:

1. Commit X (claims `sdd:001-a`), then `sync all`.
2. `review draft X`, set one obligation `NOT_SATISFIED`, then `review seal`. Commit the records as R1,
   then `sync all`. This appends commit R1, then the NEEDS_WORK event NW.
3. Commit the fix Y, which also claims `sdd:001-a`, then `sync all`, which appends commit Y.
4. `review draft Y`, set everything `SATISFIED`/`VERIFIABLE`, then `review seal`. Commit as R2, then
   `sync all`. This appends commit R2, then the ACCEPTABLE event A.
5. `report week` exits 0. The test asserts:
   - `reviews count=0` (sealed verdicts carry no findings, §0);
   - `red_verdict_chains count=1`, exactly
     `- red_proof=<NW> red_seq=<NW seq> changes=<Y event>,<R2 event> next_verdict_proof=<A> next_verdict_seq=<A seq>`.
     The ids and seqs are read from the ledger by commit SHA and verdict id.

Repeated unsigned, the report is the same (D1).

**v1 kept:** the existing `TestReportWeek_*` cases still pass. A new untagged golden test in
`report_test.go` feeds a fixed v1 `store.Record` slice (one NEEDS_WORK, one commit, one ACCEPTABLE)
through the chain builder and `renderWeekReport`. It compares against the bytes captured before the
change.

**Calibration:**
- positive controls (must fail):
  - the v1-only parse restored: the end-to-end test fails with `invalid or missing review field`;
  - v2 parsed leniently: the unknown-field case fails;
  - the `VerdictID == NativeID` check dropped: its case fails;
- neutral control (must survive): the v1 golden test.

**Demo:** the owner's hands-on rule applies only if D3 adds `report week` to the tour. Then that block
is run before acceptance.

## 5. Interactions

- **Other commands:** `report drift`, `report intent` and `report requirement` read the views, not the
  raw review events, so they're unaffected. A grep for `reviewPayload` finds only `report.go:327` and
  the reducer.
- **Proofbound's own repository:** its ~211 historical v1 verdicts keep the v1 path (rule 3).

## 6. Contract rows (`kernel/internal/projections/SPEC.md`)

- **New:** P-INV-36. Given the projection precondition, red-verdict chains read v1 and v2 verdicts
  through one schema-probing parser that checks the database-free v2 envelope; an unknown schema
  fails closed. Proven by the unit test and `report_week_test.go`.
- **Amended:** P-INV-10's row, which gains the v2 unit case.
- **Unchanged, stated:** P-INV-13/14/15, P-INV-27, CLI-INV-97, CLI-INV-98.

## 7. Decisions (defaults marked)

- **D1, show signatures in the report?** **Default: no.** The report is the record. A `signed=`
  column would make it a second, weaker copy of `check`'s rule (Law 2: one home).
- **D2, chains per change?** **Default: no, keep the global next-verdict rule.** Matching v2 chains on
  `change_intent` would be more correct for multi-change weeks, but it changes v1 output. It can be a
  separate deferral row.
- **D3, put `report week` in the r3 tour?** **Default: yes, one `run report week` line in
  `docs/releases/r3/tour.sh`, after the fix-forward step,** with its printed output refreshed by
  running it. The deferral says the tour leaves it out only because of this bug.
- **D4, release.** **Default: fold into v0.3.2.**
- **D5, a section listing sealed verdicts?** **Default: not now.** Record it as a deferral if the owner
  wants sealed verdicts visible beyond the chains.

## Review and amendments

**Round 1 (non-author, 2026-11-29): NEEDS_WORK, 2 HIGH, 1 MED and 3 LOW, all fixed in draft 2.**

| ID | Sev | Finding | Handled |
|---|---|---|---|
| F1 | HIGH | one sync puts every commit before the reviews, so the chain count is 0 | sync after each step; exact `changes=<Y>,<R2>` pinned (§4) |
| F2 | HIGH | seal writes `Findings: []`, so `reviews` is 0 | `reviews count=0` asserted; stated in §0 and §2; sealed-verdict listing is D5 |
| F3 | MED | the parser checks fewer fields than claimed | precondition made part of P-INV-36; database-free envelope fields checked |
| F4 | LOW | the v1 path's leniency is unstated | stated: it keeps `json.Unmarshal` |
| F5 | LOW | the v1 control is unnamed | golden test in untagged `report_test.go`, fixture named |
| F6 | LOW | `sealDraft` hard-codes a commit | real `review draft` and `review seal` on real commits |

**Round 2 (non-author, 2026-11-29, the last): NEEDS_WORK, 1 MED and 1 LOW, both fixed here without a
third round.**

| ID | Sev | Finding | Handled |
|---|---|---|---|
| N1 | MED | the database-free checks would be copied (Law 2), and some were missing | one shared `checkV2Envelope` called by the reducer and `verdictMarker`; the source prefix, outcome values and the ACCEPTABLE rule added; a test per check through both callers |
| N2 | LOW | Y's claim unstated | Y claims `sdd:001-a` (§4 step 3) |

## Code review (non-author, 2026-11-30): ACCEPT, LOWs recorded (Law 11)

Commit a09ff61. The refactor changes no rejected-event set; verdictMarker and the e2e test are correct
and can fail. LOWs recorded, not fixed:
- **F1:** with several defects in one event, the first error reported can now differ (an envelope
  error wins over "reviewed commit is dangling"). Per check, the error texts are unchanged.
- **F2:** the v1 golden's comment says "captured from the v1-only reader". It is really derived
  from the unchanged chain rule.
- **F3:** `reduceEnvelope`'s `recover()` in report_test.go could mask a nil dereference. Re-panic
  unless the error is ErrClosed.
- **F4:** the signed-reviews fixture's `portTaken` retry is outside this intent's scope (test-only,
  disclosed in the commit), and retries a real start failure up to 5 times.
- **F5:** D3 says "after the fix-forward step", but the tour has no such chapter. It runs at the end
  of chapter 12.

The pre-existing broken integration suites are `DEF-PROJ-INTEGRATION-TRUNCATE-001`.

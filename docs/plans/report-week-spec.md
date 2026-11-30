# Spec: `report week` reads v2 obligation verdicts

**Status:** draft 1, 2026-11-29, **not built**. Resolves `DEF-REPORT-WEEK-V2-001` when built.
**Owner context:** the owner put this item in the v0.3.2 launch scope on 2026-11-29 ("yes to all").
**Review budget (Law 11):** at most 2 non-author spec rounds, 1 code round.
**Package:** `kernel/internal/projections` (rows in its `SPEC.md`, §6), plus a CLI end-to-end test.

## 0. The gap and its root cause

`proofbound report week` (`kernel/internal/cli/cli.go:1280-1292`) calls `Projector.ReportWeek`
(`kernel/internal/projections/report.go:21`). That runs in two phases:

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

## 1. The rule (P-INV-36)

1. **One parser for a review event's chain fields.** A new pure function,
   `verdictMarker(e core.Event) (status, reviewedCommit string, err error)`, probes `schema` the way
   `reduceReview` does:
   - **`vera.verdict.v1`:** the existing decode and `validate()`, unchanged;
   - **`proofbound.obligation-verdict.v2`:** `decode` into `connectorreviews.ObligationVerdict`
     (strict, as `projections.go:445` does). It requires a status of `ACCEPTABLE` or `NEEDS_WORK` and
     a reviewed commit matching `gitPattern`, the same envelope fields `reduceObligationVerdict`
     checks (`projections.go:464`);
   - **any other schema:** an error naming it, as `reduceReview` does (`projections.go:459`). That
     keeps P-INV-10's fail-closed rule.

   `readRedVerdictChains` uses it in place of `report.go:327-334`.
2. **A v2 verdict is a chain marker like a v1 verdict.** `NEEDS_WORK` is red. The chain rule is
   unchanged (`report.go:340-355`): a red verdict, then at least one commit, then the next verdict.
3. **v1 output is byte-identical.** For a ledger with only v1 events, the report is the same bytes as
   today.

## 2. What the report says about review states (signed reviews, fix-forward)

- **`report week` is a digest of the record, not a verdict.**
  - The `reviews` section lists each recorded finding's `status`, `severity` and proof event
    (`report.go:401-408`).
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
- The chain rule doesn't become per-change (D2). Today "the next verdict" is the next review event of
  any change, and that stays.

## 4. Tests

**Unit (untagged `report_test.go`, so `make check` runs it):** `verdictMarker` on:
- a v1 payload (ACCEPTABLE and NEEDS_WORK);
- a v2 payload with the real field set (built from `connectorreviews.ObligationVerdict` and
  marshalled);
- a v2 payload with an unknown extra field (an error);
- a v2 payload whose status is `MAYBE` (an error);
- an unknown schema (an error naming it).

**End to end (untagged, in `kernel/internal/cli`).** On a sdd tenant, using the existing seal helpers
(`testsRepoWith`, `sealDraft`, `uiCommit`, as in `agentreview_test.go:381-397`):
- seal a signed NEEDS_WORK v2 verdict on commit X;
- commit a fix Y and seal an ACCEPTABLE v2 verdict on Y;
- run `sync all`, then `report week`. It exits 0 and prints:
  - the v2 findings in `reviews`, each with its proof event;
  - `red_verdict_chains count=1`, with the NEEDS_WORK proof, Y's commit event and the ACCEPTABLE
    proof.

The same test, unsigned, gives the same report (D1).

**v1 kept:** the existing `TestReportWeek_*` cases still pass, and the render fixture in
`report_test.go:10` is unchanged.

**Calibration:**
- positive control (must fail): restore the v1-only parse at `report.go:327-334`, and the end-to-end
  test fails with `invalid or missing review field`;
- positive control (must fail): parse v2 leniently (`json.Unmarshal`), and the unknown-field unit
  case fails;
- neutral control (must survive): a v1-only ledger's report, compared byte for byte before and after.

**Demo:** the owner's hands-on rule applies only if D3 adds `report week` to the tour. Then that block
is run before acceptance.

## 5. Interactions

- **Other commands:** `report drift`, `report intent` and `report requirement` read the views, not the
  raw review events, so they're unaffected. A grep for `reviewPayload` finds only `report.go:327` and
  the reducer.
- **Proofbound's own repository:** its ~211 historical v1 verdicts keep the v1 path (rule 3).

## 6. Contract rows (`kernel/internal/projections/SPEC.md`)

- **New:** P-INV-36. Red-verdict chains read v1 and v2 obligation verdicts through one schema-probing
  parser; an unknown schema fails closed. It is proven by the unit test and the CLI end-to-end test.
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

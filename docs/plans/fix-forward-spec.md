# Spec: a NEEDS_WORK change is fixed forward, by a review of the whole change

**Status:** draft 1, 2026-11-29, not built. Decision: VD-needs-work-fix-forward-kkb4sf (owner,
2026-11-29). Change intent: `CI-needs-work-fix-forward-gj3ozb` (BR-vertical-mvp-xc31gp O-2).
**Review budget (Law 11):** at most 2 non-author spec rounds, 1 code round.
**Evidence base:** a read-only map of every place that assumes one review per commit (2026-11-29),
cited below by file:line.

## 0. The gap

`check` judges each claiming commit alone, and is WARRANTED only when every one passes
(check.go:64-128, `releaseBlockers` change.go:74-97). So once commit A is reviewed NEEDS_WORK, A blocks
every range that contains it. A fix in a new commit B never helps:

- verdict ids embed `<commit12>`, so B's verdict never supersedes A's (projections.go:463-570);
- the readiness query for A joins A's own change-intent revision (gates.go:294), and B is often bound
  to a different revision, because any edit to the change folder makes a new one (sdd SPEC:366-376);
- `bundle` and Issue need every entry VALID, so the release is blocked for good (change.go:305-317);
- `/agent/next` gives A `fix_code` for ever (workspaces.go:404-407).

Today's only recovery is deleting A's records and gate, or rewriting history. Both erase the rejection.
Two tests pin today's rule: `TestPRCheckEndToEnd` (pr_check_e2e_test.go:27-69) and
`TestNeedsWorkBlocksEndToEnd` (needs_work_e2e_test.go:69-160).

## 1. The rule

**Terms.** For a range `base..HEAD` and a change X:

- **X's commits** are the claiming commits in the range whose claims include `sdd:X`.
- A **covering review** is a review of a commit C of X that judges the whole change up to C. When it
  passes, it covers C's **covered set**: every other commit of X in the range that is an ancestor of C
  (by ancestry, never list order) and that was not PASS when C was sealed.

**What the covering review judges: the change's surviving lines at C.** For every file a commit of X
touched, the lines at C's tree that `git blame` attributes to a commit of X (C or a covered commit),
plus X's deletions that are still deleted at C. Not the diff `first^..C`: interleaved commits of other
changes stay out of it (hazard 2). Each part of today's review applies to that unit:

| Part | Today (one commit) | Covering review |
|---|---|---|
| Promises | judged at C's tree | unchanged: judged at C's tree, for C's change-intent revision |
| Area (C10) | hunks of `C^1..C`, patterns from `C^1` (area.go:205-268) | X's surviving lines at C; patterns from the parent of X's **earliest** covered commit, the state before the change began, so an agent can't widen the area inside its own change (hazard 10) |
| Tests (C11) | undo `C^1..C` hunks, config from `C^1` (tests.go:115-343) | undo X's surviving hunks at C; tests config from the same earliest parent |
| Provenance (C12) | lines added in `C^1..C` (provenance.go:302-358) | X's surviving lines at C |
| Independence (C8, `eligible`) | one commit's author, agents, signer, owners | the reviewer must be independent of **every** commit in C and its covered set |

A rejected out-of-area line from A that is still in the code survives at C, so it is flagged again and
must be decided again. A line the fix removed no longer survives, so it drops out.

**When a review is a covering review.** `review draft <C>` (and the bench) makes it one automatically
when C has a covered set that isn't empty. Otherwise it is today's one-commit review, byte for byte.
`review draft` gains `--base <ref>`, defaulting to the merge base with `origin/HEAD` (the base the
Action checks), so the covered set is the one `check` will see. The draft and the preview list the
covered commits.

**What seal writes.** Today's records for C (`OV-`, `RR-`, `AREA-`, `TESTS-`, `PROV-`, `AGENT-`,
`gates/ready-<C12>.yaml`), with the area, tests and provenance records over the surviving-lines unit.
Plus one new signed record: `docs/verification/verdicts/COVER-<C12>.json`, holding `{schema:
proofbound.cover.v1, commit: C, change: X, base, covers: [sha…], by, at, key, signature}`, signed like
AREA (acts.go:150-166). Covered commits' records are never touched, deleted or rewritten.

## 2. How `check` counts it

- A claiming commit A gets the new state **COVERED** when a COVER record at HEAD, verified against
  HEAD's declared keys and by a reviewer independent of A, lists A, and its commit C is PASS in the
  same range. The reason names C: `covered by <C12> (review of the whole change)`.
- WARRANTED: every claiming commit is PASS or COVERED, with no UNCOVERED commit (amends CLI-INV-26).
  The text output, `--markdown`, the badge ("v of n claims verified", CLI-INV-29) and the exit code
  count COVERED as verified, and say so.
- **Never covered:**
  - a commit not in C's ancestry;
  - a commit outside the range, or one listed by a COVER that doesn't verify;
  - a merge (a claiming merge is judged alone, as today, hazard 4);
  - a commit that also claims another change Y, unless a passing COVER for Y lists it too (hazard 5).
- UNBOUND commits of X can be covered: the covering review judged their surviving lines. Their
  reason says they were UNBOUND and covered.
- The gate (`gates/`) is not changed: C's own gate is evaluated as today. COVERED is a `check` state,
  decided in `cli` from the signed COVER record (GATE-INV-17 stays as written: it is "for the commit").

## 3. History stays visible

- **Audit room:** a covered NEEDS_WORK commit's C1 exception closes as **Fixed forward by `<C12>`**,
  disclosed and not open, with links to both reviews (the UI spec's 1f view). This uses the
  CLI-INV-39 outcome vocabulary (`fixed`, `fixed_by`) without needing a person to record it, because
  the COVER record is the signed evidence.
- **Promise map** and **Changes:** they show C's state, with "earlier commits covered" listed.
- **`/agent/next`:** a covered commit produces no `fix_code`. A BLOCKED commit that isn't covered
  produces `fix_code` then `hand_off_for_re_review` (CLI-INV-48 amended).

## 4. The warranty

- `warranty export <C>` for a covering commit writes a warranty whose body gains `covers: [sha…]` and
  `cover_record` (the COVER record's path and sha256). The body schema becomes
  `proofbound.warranty.v2`; v1 bodies still verify as today (amends W-INV-2, W-INV-3).
- `warranty verify --repo` additionally checks that the COVER record at HEAD matches, verifies against
  a declared key, and lists exactly `covers`, and that each covered commit is an ancestor of C
  and claims X. A body that lists commits the COVER record doesn't is INVALID.
- `warranty bundle`: a covered commit's entry is `COVERED by warranty-<C12>.json`, with no file of
  its own. The bundle is VALID when every entry is VALID or COVERED by a VALID entry (amends CLI-INV-28
  and CLI-INV-78; `/act/issue` follows).
- The verify page (`proofbound-verify.html`) shows `covers` as a list; its signature check is unchanged
  (W-INV-13).

## 5. Contract rows

- **New:** CLI-INV-95 (covering review: the covered set, the unit, the earliest-parent config, and
  independence over all), CLI-INV-96 (the COVER record), CLI-INV-97 (`check`'s COVERED state and its
  exclusions), W-INV-14 (warranty v2 `covers`).
- **Amended:** CLI-INV-26, 28, 29, 38, 42, 47, 48, 53, 66, 71, 77, 78; W-INV-2, W-INV-3.
- **Unchanged and stated:** GATE-INV-12/17, P-INV-27, R-INV-14 (verdicts still bind their own commit;
  covering is a separate signed record, never a verdict rewrite).
- **Plan text superseded:** `docs/plans/needs-work-blocks-spec.md` §3 "Fixing the code in a new commit
  stays the advice" now has a mechanism. The withdraw-and-re-seal path in `TestNeedsWorkBlocksEndToEnd`
  stays valid.

## 6. Tests

- **End to end, the demo's case:** A adds the totals row and edits `pricing.sh` (out of area); A is
  reviewed NEEDS_WORK.
  - Fix B **keeps** the pricing line: B's covering review flags `pricing.sh` line 3 again, and
    rejecting it means B is NEEDS_WORK and nothing is covered.
  - Fix B **removes** the line: B's covering review has no out-of-area line, B passes, A is COVERED,
    `check` is WARRANTED, the bundle is VALID, and A's NEEDS_WORK records are still at HEAD,
    byte-identical.
- **Interleaving:** change Y's commit between A and B. Y's lines are not in X's unit.
- **Revision drift:** B edits `tasks.md`, so A and B bind different revisions. B's covering review
  still covers A.
- **Order:** two parallel branches merged, with X's commits on both. Only C's ancestors are covered.
- **Independence:** the author of A can't review B's covering review (refused in the bench and the
  CLI), and C8 flags it if forced.
- **Config inside the change:** A widens `scope.paths`. The covering review reads the area from before
  A, so the widened area doesn't excuse A's lines.
- **Refusals:**
  - a COVER record that doesn't verify (key, signature, tampered `covers`);
  - one naming a commit outside the range or not in C's ancestry;
  - a merge;
  - a multi-claim commit only half covered.
- **Today's behaviour kept:** a change with one commit produces byte-identical records and `check`
  output (neutral control); a warranty v1 still verifies.
- **Updated on purpose:** `TestPRCheckEndToEnd` now expects WARRANTED once x's review covers z,
  plus a second case keeping today's expectation (x reviewed alone, before z existed).
- **Calibration:**
  - positive controls (must fail): drop the ancestry filter (the order test must fail); compute
    the unit as `first^..C` (the interleaving test must fail); read the area from `C^1` (the
    config-inside-the-change test must fail);
  - neutral control (must survive): rewording the COVERED reason.

## 7. What this is not

- No re-review of the same commit, and no deletion of records (both unchanged).
- No change to the gate, the projections, verdict schemas or requirement reviews.
- No covering across changes, and no covering by a merge.
- No automatic COVER without a person's signed review.

## 8. Risks

- **Blame is the unit.** `git blame` on a renamed or heavily moved file may attribute lines oddly. A
  file renamed within X is judged by its new name, with `-M`; the test includes a rename.
- **Size.** A long change gives a long review. That's the honest cost of judging what ships.
- **The warranty schema goes to v2.** Old verifiers (v0.3.1 and earlier) won't read v2 bodies; they
  say "unknown schema", never VALID.

## 9. Decisions (defaults taken; the owner may change them)

- **D1:** the covering review is automatic when the covered set isn't empty (rather than opt-in with
  a flag), so no NEEDS_WORK commit can be forgotten.
- **D2:** area and tests config come from before the change began (the earliest covered commit's
  parent), not from C's parent.
- **D3:** a separate signed COVER record, not a new verdict schema, so projections and the gate stay
  untouched.

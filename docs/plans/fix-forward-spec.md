# Spec: a NEEDS_WORK change is fixed forward, by a review of the whole change

**Status:** draft 3, 2026-11-29, **accepted for build** (Law 11 budget spent: round 2 found 2 HIGH and
4 MED, all fixed here without a third round, §10-§11). §11 is normative and overrides earlier text
where they differ. Decision: VD-needs-work-fix-forward-kkb4sf (owner,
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
  passes, it covers C's **covered set**: every other commit of X in `base..C` that is an ancestor of C
  (by ancestry, never list order), is not a merge, and was not PASS when C was sealed.

**What the covering review judges: the diff from the base to C, over every path X touched.**
The unit is `git diff --no-renames <base> C -- <P>`, where P is every path any commit of X (C or a
covered commit) touched. It is today's machinery (area.go:205-319, tests.go:115-343,
provenance.go:302-358) with `<base>` in place of `C^1`. So:

- A rejected line from A that is still in the code is in the diff, however it got there. That includes
  a later commit of another change reformatting it, and a move within the file. It is flagged again
  and must be decided again (review F1, F2).
- Mode changes, binary files, symlinks, submodule gitlinks and whole-file deletions keep today's
  whole-file labels (`mode change`, `binary file`, `file deleted`, CLI-INV-53) (review F3).
- The unit uses no `git blame` and no `-M`/`-C` rename or copy detection. The display-only marking
  below uses `git log --format=%H -L<start>,<end>:<path> base..C`, and never changes what is judged.
- It **over-includes:** another change's edits to a path in P between base and C appear too. That is
  the safe direction. The reviewer decides them like any other hunk (an in-area hunk needs nothing),
  and the draft marks each hunk with the commits that last touched it.

| Part | Today (one commit) | Covering review |
|---|---|---|
| Promises | judged at C's tree | unchanged: judged at C's tree, for C's change-intent revision; plus §1's dropped-promise list |
| Area (C10) | hunks of `C^1..C`, patterns from `C^1` | hunks of the unit; patterns from `C^1`, as today. When `scope.paths` changed between `base` and `C^1`, the draft shows both versions and the diff as a warning (review F5) |
| Tests (C11) | undo `C^1..C` hunks, config from `C^1` | undo the unit's hunks, config from `C^1` as today. A hunk that can't be undone is "undo failed", decided as CLI-INV-67 already says (accepted with a reason or rejected), never silently passed (review F9, round 2 N7) |
| Provenance (C12) | lines added in `C^1..C` | lines added in the unit |
| Agent reviewer | config from `C^1` | unchanged (config from `C^1`) |
| Independence | one commit's writers | C8's rule (`independence`, oversight.go:139-158) for C **and every covered commit**: author, agents from `commitInfos`, verified signer, and every spec owner of each commit's revision; plus CLI-INV-57's e-mail-local-part and other-name clauses (review F8, round 2 N5) |

**Dropped promises (review F7).** When a covered commit was bound to a different change-intent
revision than C, the draft, the FIXFWD record and the warranty list every requirement and obligation
in the covered commit's revision that is not in C's, as "dropped since `<A12>`". The reviewer must
confirm each drop as intended (a per-drop decision, like an out-of-area hunk) or the review is
NEEDS_WORK.

**When a review is a covering review.** `review draft <C>` (and the bench) makes it one automatically
when C's covered set isn't empty. Otherwise it is today's one-commit review, byte for byte.
`review draft` gains `--base <ref>`. Its default is the merge base with the upstream of the current
branch, then with `origin/HEAD`. It refuses, asking for `--base`, when neither resolves (review F6).
Seal re-derives the covered set and refuses if it differs from the draft's.

**What seal writes.** Today's records for C (`OV-`, `RR-`, `AREA-`, `TESTS-`, `PROV-`, `AGENT-`,
`gates/ready-<C12>.yaml`). The AREA, TESTS and PROV records gain `from: <base sha>` and `covers:
[sha…]`, so a record states the unit it judged. Plus one new signed record,
`docs/verification/verdicts/FIXFWD-<C12>.json`:

```
{schema: proofbound.fix-forward.v1, commit: C, change: X, base, covers: [sha…],
 dropped: [{commit, requirement, obligation}…],
 records: {<path>: <sha256>} for C's OV-, AREA-, TESTS- and PROV- records,
 by, at, key, signature}
```

It is signed like AREA (acts.go:150-166). Covered commits' records are never touched, deleted or
rewritten.

## 2. How `check` counts it

- A claiming commit A gets the new state **FIXED FORWARD** (a new name, because UNCOVERED already
  means unclaimed code, review F11) when all of these hold (review F4):
  - a FIXFWD record at HEAD lists A;
  - it verifies against a key declared for its `by` **with the same public key at the range base**
    (CLI-INV-57's rule, so a key added inside the range can't make one);
  - its `by` is C's verdict reviewer;
  - its `records` digests match C's records at HEAD, and those records state the same `from` and
    `covers`;
  - `check` itself recomputes that A is a non-merge commit of X in the range, an ancestor of C, and
    claims X;
  - the reviewer is independent of A by §1's rule;
  - C is PASS in the same range.

  The reason names C: `fixed forward by <C12> (review of the whole change)`.
- WARRANTED: every claiming commit is PASS or FIXED FORWARD, with no UNCOVERED commit (amends
  CLI-INV-26). The text output, `--markdown`, the badge (CLI-INV-29) and the exit code count FIXED
  FORWARD as verified, and say so.
- **Never fixed forward:**
  - a commit not in C's ancestry;
  - a commit outside the range;
  - a merge (judged alone, as today);
  - a commit that also claims another change Y, unless a valid FIXFWD for Y lists it too;
  - any X commit that isn't PASS and that no valid FIXFWD lists. A FIXFWD made with a narrower base
    simply doesn't list it, so it stays blocking, and `check` says which FIXFWD left it out (review F6).
- UNBOUND commits of X can be fixed forward: the unit includes their lines. Their reason says they
  were UNBOUND.
- The gate (`gates/`) is not changed: C's own gate is evaluated as today. FIXED FORWARD is a `check`
  state decided in `cli`. GATE-INV-17 stays as written ("for the commit").

## 3. History stays visible

- **Audit room:** a fixed-forward commit's C1 exception closes as **Fixed forward by `<C12>`**,
  disclosed and not open, with links to both reviews. It closes only through the same function that
  gives `check` its FIXED FORWARD state, never through CLI-INV-39's person-recorded `fixed_by` (review
  F13).
- **Promise map** and **Changes:** they show C's state and list "fixed forward: <A12>…".
- **`/agent/next`:** a fixed-forward commit produces no `fix_code`. A BLOCKED commit that isn't fixed
  forward produces `fix_code` then `hand_off_for_re_review` (CLI-INV-48 amended).

## 4. The warranty

- `warranty export <C>` for a covering commit writes a body with `covers: [sha…]`, `dropped: […]` and
  `fixfwd_record` (path and sha256). The body schema becomes `proofbound.warranty.v2`; v1 bodies still
  verify as today (amends W-INV-2, W-INV-3).
- `warranty verify --repo` additionally re-runs §2's FIXED FORWARD rule for each covered commit, at the
  clone's HEAD. A body whose `covers` or `dropped` differ from the FIXFWD record is INVALID (amends
  W-INV-5, W-INV-6: reviews are cited at HEAD, and HEAD descends from C and from each covered commit).
- `warranty bundle`: a fixed-forward commit's entry is `FIXED FORWARD by warranty-<C12>.json`, with no
  file of its own. Bundle verification re-checks that C's warranty lists it. The bundle is VALID when
  every entry is VALID or fixed forward by a VALID entry (amends CLI-INV-28 and 78; `/act/issue`
  follows).
- The verify page shows `covers` and `dropped` as lists; its signature check is unchanged (W-INV-13).

## 5. Contract rows

- **New:**
  - CLI-INV-95: the covering review (the covered set, the unit, `--base`, independence over all, dropped
    promises, fail-closed undo, no blame or rename detection);
  - CLI-INV-96: the FIXFWD record;
  - CLI-INV-97: `check`'s FIXED FORWARD state and its exclusions;
  - W-INV-14: warranty v2.
- **Amended:** CLI-INV-26, 28, 29, 38, 42, 47, 48, 53 (the unit and its labels), 54, 66, 67, 71, 77,
  78; W-INV-2, 3, 5, 6.
- **Reused as stated:** CLI-INV-57 (the key-at-base rule and the writer rule).
- **Unchanged and stated:** GATE-INV-12/17, P-INV-27, R-INV-14 (verdicts still bind their own commit;
  fixing forward is a separate signed record, never a verdict rewrite).
- **The perimeter:** CLI-INV-84 keeps an agent off `.proofbound/` and `gates/` mid-task, but FIXFWD
  records live under `docs/verification/verdicts/`, outside it. An agent can write one, but it can't
  sign one with a key declared at the base for C's reviewer, so `check` refuses it. The test plants
  one.
- **Plan text superseded:** `docs/plans/needs-work-blocks-spec.md` §3 now has a mechanism. The
  withdraw-and-re-seal path in `TestNeedsWorkBlocksEndToEnd` stays valid.

## 6. Tests

**End to end, the demo's case.** A adds the totals row and edits `pricing.sh` out of area; A is
reviewed NEEDS_WORK.
- Fix B keeps the line: B's covering review flags `pricing.sh` line 3 again.
- Fix B removes it: B passes, A is FIXED FORWARD, `check` is WARRANTED, the bundle is VALID, and A's
  records are still at HEAD, byte-identical.

**The rejected line survives (F1–F3):**
- Y, another change's commit, changes only the whitespace of A's rejected line: still flagged.
- Y changes one token of it: still flagged.
- A moves the line within the file: flagged.
- A makes a mode change, adds a binary file, deletes a file, or changes a submodule: each is in the
  unit with today's label.
- A renames a file: judged as deleted plus added (`--no-renames`).

**Coverage and scope:**
- Interleaving: Y's in-area edit to a file in P appears, marked with Y's commit, and needs no decision.
- Revision drift: B edits `tasks.md`; A is still fixed forward. B drops A's failed promise: the draft
  lists it as dropped, and without a decision the review is NEEDS_WORK.
- Order: two parallel branches, X's commits on both. Only C's ancestors are fixed forward.

**Forgery and independence (F4, F8):**
- each of these leaves A BLOCKED:
  - a FIXFWD signed by a key added inside the range;
  - one whose `by` isn't C's verdict reviewer;
  - one listing a commit of another change;
  - one with a tampered `covers`;
  - one whose `records` digest doesn't match;
  - one planted by an agent;
- the author of A, or an agent named in A's PROV record, can't seal B's covering review (bench and CLI);
- on a fresh clone (CLI-INV-31), FIXED FORWARD holds.

**Base (F6):**
- no upstream and no `origin/HEAD`: `review draft` refuses and asks for `--base`;
- the draft's covered set differs at seal: refused;
- a FIXFWD from a narrower base leaves the unlisted commit blocking, named.

**Tests undo (F9):** a hunk that can't be undone fails closed.

**Warranty and bundle:**
- v2 verifies;
- a v2 body listing a commit the FIXFWD doesn't: INVALID;
- a bundle index claiming FIXED FORWARD for a commit C's warranty lacks: refused;
- a v1 warranty still verifies.

**Kept:**
- a change with one commit produces byte-identical records and `check` output;
- `TestPRCheckEndToEnd` now expects WARRANTED once x's review fixes z forward, plus a case keeping
  today's expectation (x reviewed alone, before z existed).

**Calibration:**
- positive controls (must fail): drop the ancestry filter (the order test); use `C^1` as the unit's
  start (the demo case); skip the key-at-base rule (the forgery test);
- neutral control (must survive): list the same commits in `covers` in a different order.

## 7. What this is not

- No re-review of the same commit, and no deletion of records (both unchanged).
- No change to the gate, the projections, verdict schemas or requirement reviews.
- No covering across changes, and no covering by a merge.
- No automatic FIXFWD record without a person's signed review.

## 8. Risks

- **Over-inclusion.** Other changes' edits to the same files are shown. That's noise, never a hole.
  The draft marks them with their commits.
- **Size.** A long change gives a long review. That's the honest cost of judging what ships.
- **The area can change during the change.** Patterns come from `C^1` as today. A widening inside the
  change is shown as a warning, not prevented (`specs/` is housekeeping). Recorded as accepted.
- **The warranty schema goes to v2.** Old verifiers (v0.3.1 and earlier) won't read v2 bodies; they
  say "unknown schema", never VALID.

## 9. Decisions (defaults taken; the owner may change them)

- **D1:** the covering review is automatic when the covered set isn't empty, so no NEEDS_WORK commit
  can be forgotten.
- **D2:** the unit is the plain diff from the base over the change's paths: over-inclusion accepted
  for soundness (no blame).
- **D3:** a separate signed FIXFWD record, not a new verdict schema, so projections and the gate stay
  untouched.

## 10. Review and amendments (owner-visible)

**Round 1 (non-author, 2026-11-29): NEEDS_WORK, 4 HIGH, 6 MED, 3 LOW, all addressed in draft 2.**

| Finding | Fix |
|---|---|
| F1–F3 (HIGH) | The blame unit could lose a rejected line (another change reformatting it, `-M` moves, line-less changes). It is replaced by the plain diff from base over X's paths, with today's labels and no rename detection. |
| F4 (HIGH) | `check` recomputes the set; the record binds C's records by digest; `by` must be C's reviewer; the key must be declared at the base. |
| F5 | Patterns from `C^1` as today, plus a visible warning when the area changed. The intersection idea is rejected as complex for little gain; the risk is recorded. |
| F6 | The base resolves from the upstream, else refuse; seal re-derives; narrower bases leave commits blocking. |
| F7 | Dropped promises are listed and each needs a decision. |
| F8 | Independence uses CLI-INV-57's writer rule plus PROV agents. |
| F9 | Undo fails closed. |
| F10 | Tests added; the neutral control is now a real no-op. |
| F11 | Renamed FIXED FORWARD. |
| F12 | Rows added, including CLI-INV-53, CLI-INV-57, W-INV-5 and W-INV-6, and the perimeter note. |
| F13 | Closing goes through `check`'s own function. |

**Round 2 (non-author, 2026-11-29): NEEDS_WORK, 2 HIGH, 4 MED, LOWs.** F1, F3, F7, F11 confirmed fixed;
the PARTLY ones are completed by §11. Fixed in draft 3 (§11 is the rule text).

## 11. Round 2 amendments (normative)

**N1 (HIGH), the base is validated.** `review draft`/seal and `check` all require:
- the record's `base` is an ancestor of C and of **every** covered commit (`git merge-base
  --is-ancestor base A`);
- the base is reachable from HEAD in the range `check` judges.

A FIXFWD record whose `base` fails either test fixes nothing forward. Its covered commits stay
blocking, and the reason says so. The key-at-base rule and C8 use the record's `base`, so `check`
and `bundle` agree even when their own ranges differ (N7).
- **Tests:** a planted non-ancestor base (a cherry-pick of A on a side branch); a base after A.
- **Known blind spot (code review L2, 2026-11-29):** an unclaimed housekeeping commit that drops a
  requirement before A is not surfaced: dropped promises compare each covered commit's revision with
  C's, never the base's. It is the same blind spot a per-commit review has.

**N2 (MED), the paths close over moves.** P starts as the paths X's commits touched. Then, until it
stops growing: any commit in `base..C` that deletes a path in P, or removes lines from one, adds every
path it adds or changes to P. So a file another change moved or split stays in the unit.
- **Test:** A creates `f` with the rejected line; another change's commit renames `f` to `g`; the
  covering review flags the line in `g`.

**N3 (MED), a widened area never un-rejects.**
- A hunk is out of area if **any** of these area versions excludes it: the one at `base`, at each
  covered commit's first parent, and at `C^1`. These are plain unions of exclusions, read with
  today's `commitArea`.
- Any hunk that overlaps a hunk rejected in a covered commit's AREA or TESTS record always needs a
  decision, whatever the area says now.
- **Test:** a covered commit widens `scope.paths` to include `pricing.sh`; the rejected line still
  needs a decision.

**N4 (MED), the audit controls follow the unit.**
- C10, C11 and C12 recompute a covering commit's hunks or added lines over its record's `from..C`
  (with `from` validated as in N1), instead of `C^1..C`.
- A fixed-forward commit's C10, C11 and C12 exceptions close through the same function that gives
  `check` its FIXED FORWARD state, like C1 (§3).
- **Amended:** CLI-INV-55, 68, 72 and 73.
- **Test:** after the demo fix, the Audit room shows no open exception for A or C.

**N5 (MED), independence is C8's rule.** See the §1 table: C8's rule for C and every covered commit,
including every spec owner of each commit's revision, plus CLI-INV-57's e-mail and other-name
clauses. A covered commit that was never reviewed still has its writers from git (`commitInfos`), not
from a PROV record.
- **Test:** a spec owner of A's revision can't seal B's covering review.

**N6 (MED), the record formats.**
- AREA, TESTS and PROV move to schema v2 (`proofbound.area-review.v2`, `proofbound.tests-review.v2`,
  `proofbound.provenance.v2`). They add `from` and `covers`, each a canonical-JSON string, as `hunks`
  already is. `covers` is the sorted list of 40-hex shas and is compared as a set.
- v1 records still verify. A one-commit review keeps writing v1, byte for byte. v0.3.1 binaries reject
  v2 records ("unexpected field"), and that cost is accepted.
- FIXFWD's `records` holds the digests of the records that exist for C: always OV and PROV (a covering
  review must be signed, so PROV is always written); AREA and TESTS when written.
- `by` is compared through `KeyName`.
- The key must be declared with the same public key at C, at the record's `base` and at HEAD.

**N7 (LOW), fixed:**
- **Hunk cap:** hunks holding a covered commit's lines are never collapsed into "and N more". Over
  `areaMaxTotal` the draft refuses and names the cap, rather than letting one reason accept many.
- **Display marking:** uses `git log -L`, display only (§1).
- **Undo failures:** follow CLI-INV-67 (§1 table).
- **Neutral control:** reorder the commits fed in before `covers` is sorted. The signed bytes are
  identical, so it must survive.
- **Other changes' hunks:** accepting another change's out-of-area hunk in X's covering review changes
  nothing in that change's own records (area.go:484-505 reads only `AREA-<own commit>`). It is X's
  reviewer saying it can ship with X, not a review of the other change.

## 12. Folded in: the warranty cites the area and tests records (owner, 2026-11-29)

`DEF-WARRANTY-CITES-AREA-TESTS-001` lands with the warranty v2 schema (§4), because it changes the
same body and verification.

- A v2 warranty for a commit whose review wrote an `AREA-` or `TESTS-` record (one-commit or covering)
  cites each one by path and sha256 in a new body field, `records: [{path, sha256}]`. A covering
  review also cites its PROV and FIXFWD records.
- `warranty verify --repo` checks each cited record:
  - it is at HEAD with that digest;
  - it verifies against its signer's key, by the record's own signature rule (acts.go:150-166);
  - it names the warranted commit.

  A missing, changed or unverifiable record makes the warranty INVALID (amends W-INV-5).
- The verify page lists the cited records; its check is unchanged (W-INV-13).
- **Tests:**
  - a warranty for a commit with an AREA record verifies VALID;
  - with that record changed at HEAD it is INVALID;
  - with it deleted it is INVALID;
  - a v1 warranty still verifies.
- The deferral row is resolved when this ships.

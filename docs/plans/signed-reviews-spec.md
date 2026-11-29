# Spec: the check counts only signed reviews by keys declared at the base

**Status:** draft 3, 2026-11-29, **accepted for build** (Law 11 budget spent: round 2 found 1 HIGH and
3 MED, all fixed here without a third round, §7-§8; §8 is normative and overrides earlier text). Decision: VD-warranted-needs-signed-reviews-m2oz8o (owner,
2026-11-29). Resolves `DEF-KEY-ADDED-IN-RANGE-001` when built.
**Review budget (Law 11):** at most 2 non-author spec rounds, 1 code round.

## 0. The gap

The readiness gate counts obligation verdicts and requirement reviews from the record
(`kernel/internal/gates/gates.go:294`), whatever their signatures. `review seal` without a key writes
unsigned records (`kernel/internal/cli/starter.go:532-537, 693`). So `check` reads PASS for a review
nobody signed, and for one signed by a key committed inside the pull request under check.

## 1. The rule (CLI-INV-98)

`check` resolves `base` to one SHA, once, and uses that SHA for `rev-list`, `declaredKeys` and every
rule below (review F6). After the gate says PASS for a claiming commit X, `check` also requires the
following, **driven by the rows the gate counted, not by file names** (review F1).

1. **Each counted row is signed and at HEAD.** For each target obligation of X's change-intent
   revision (the gate's targets, gates.go:294):
   - at least one SATISFIED row for X in `obligation_verdicts_view`;
   - at least one VERIFIABLE row for that exact requirement revision in `requirement_reviews_view`.

   For each such row, take its `event_id`'s payload `artifact_path` and `artifact_sha256`. The row
   counts only when:
   - the file at HEAD at that path has that `artifact_sha256` (the self-digest rule);
   - `<path>.sig` at HEAD verifies over the HEAD bytes, with the warranty package's existing
     `checkArtifactSig` (reviewer.go:45), exported unchanged as `CheckArtifactSig`;
   - the signing key equals the key declared for the row's `declared_reviewer` (rule 3).

   Rows that fail don't count. If an obligation is left with no counting SATISFIED or VERIFIABLE row,
   X is BLOCKED.
2. **No current verdict for X is missing at HEAD.** Every NEEDS_WORK or ACCEPTABLE verdict row for X
   must have its ledgered path and digest at HEAD. Otherwise X is BLOCKED with "a review record in
   the ledger is not at HEAD; run `check` on a fresh ledger". This catches deleted and reverted
   records.
3. **The key is declared at the base and at HEAD.** The key for `declared_reviewer` is
   `.proofbound/keys/<KeyName(declared_reviewer)>.pub` with the **same public key at the base SHA and
   at HEAD** (CLI-INV-57's rule, `declaredKeys` at both).
4. **The reviewer is independent** (review F2). C8's rule (`independence`, oversight.go:139-158), the
   same rule fix-forward uses. Each counting row's reviewer must differ, by `KeyName` and by public
   key, from:
   - X's author and co-authors;
   - every agent named on X;
   - X's verified signer;
   - every spec owner of X's revision.

   A key declared under more than one name never counts (as `reviewersProven`, reviewer.go:169-177).

**Reasons when X is BLOCKED.** One reason names the first failing row's file:
- `review not signed: <file>`;
- `review signature does not verify: <file>`;
- `review key missing at HEAD: <name> (merge or rebase onto the base)`;
- `review key not declared at the base: <name> (added or changed in this range; declare it in an
  earlier pull request)`;
- `review not independent: <name> is <role> of this change`;
- the "not at HEAD" reason above.

Each reason ends with the fix. The JSON and `--markdown` carry the same reason. The gate itself is
unchanged.

## 2. Every surface that calls a change reviewed (review F5)

- **Follow `check`'s state with no code of their own:** the audit's C1, the bundle, Issue, `/now`,
  the Changes page and `/agent/next`.
- **`warranty export`:** refuses a commit `check` would BLOCK under this rule, with the same reason
  (amends W-INV-2). Today it would still issue a warranty that verifies UNREVIEWED.
- **`gates canary` / `gates enforce`:** stay the raw gate. Their output gains one line: "gate only;
  `proofbound check` also requires signed, independent reviews". The demos that print the gate's PASS
  say "the gate passes" (§4).
- **Promise map:** PROVEN keeps meaning "a review says it is kept". The UI spec's 1b gains cause rows
  for each §1 reason, so a signature BLOCK with every promise PROVEN names its cause. That's an
  amendment to `docs/plans/ui-functional-spec.md` 1b, with a fixture.
- **Fix-forward:** FIXFWD uses the same key rule, wording aligned: declared with the same public key
  at the record's base, at C and at HEAD (fix-forward spec §11 N6). It also uses the same independence
  rule.
- **`review seal` without a key:** still writes records, and prints `unsigned: this review will not
  count in check until it is signed by a key declared before the pull request`. Seal reads the
  reviewer's key from HEAD rather than the working tree, so what it signs with is what `check` will
  find.

## 3. What this is not

- No change to how a warranty verifies (`reviewersProven` already proves reviewers, W-INV-9).
- No change to the gate, the projections or the record formats.
- No hosted identity: a key is still a file in the repository, trusted as of the base.

## 4. Demos, docs and Proofbound's own repository (review F3, F7)

| Where | Today | Change |
|---|---|---|
| `docs/releases/r3/tour.sh` | keys declared at :92-95, after `base` (:57), so check reads NOT WARRANTED | declare the keys before setting `base` |
| `docs/releases/r2/demo-loop.sh` | `keys init` right before seal (:138); unsigned branch (:142) | declare the key in the setup commit; drop the unsigned branch |
| `docs/releases/mvp/demo-share.sh` | bundles from "add proofbound", which includes the key commit | declare keys in the setup commit, or base after it |
| `docs/releases/r3/agent-demo.sh` | keys before base (:76-80) | none |
| `DEMO-MANUAL.md`, `DEMO.md`, `DEMO-AGENT*.md`, the r3 README, `releases/mvp/QUICKSTART.md`, `docs/quickstart.md` step 4 | key steps and outputs | say reviewers' keys are declared and merged before a pull request's reviews count; update the printed outputs from running the scripts |

- **Run each changed demo's blocks** before this is accepted (the owner's hands-on rule).
- **Proofbound's own repository:** its ~211 historical verdicts are unsigned and it declares no
  `.proofbound/keys/`. `make check` doesn't run tenant `check` on it (it uses `delivery-enforce`), so
  the gate is unaffected. Running `proofbound check <old base>` on this repository reads its historical
  sdd-style claims as BLOCKED. That's accepted and stated in the release notes. The self-hosting
  acceptance runs with a base after the maintainer's key is declared.

## 5. Tests (check_test.go and the e2e tests)

**One shared fixture helper:** declare the reviewer's key in a base commit, then seal signed. These
existing tests move to it and keep their expected states:
- `pr_check_e2e_test.go`, `fresh_ledger_e2e_test.go` and `needs_work_e2e_test.go` (which write
  records by hand);
- every `check`, `change`, `bundle`, `ui`, `audit` and `track` test that asserts PASS or WARRANTED
  (enumerated by `grep` at build).

**PASS:** a review sealed and signed by alice, whose key is declared at the base.

**BLOCKED, each with its own reason:**
- `.sig` deleted;
- `.sig` by another key;
- one byte changed after signing;
- the RR unsigned while the OV is signed;
- mallory's key added inside the range;
- alice's key replaced inside the range;
- alice's key at the base but deleted at HEAD;
- an unsigned SATISFIED verdict stored under a non-`OV-` name (review F1a);
- a verdict file deleted at HEAD but still in the ledger;
- a verdict file reverted to an older signed revision (review F1c);
- self-review by a case variant (`Alice` as the owner, `alice` as the reviewer);
- two names sharing one key;
- an OV by X's author.

**Base:** `check main`, with a branch name as the base, PASSes (review F6). `check HEAD` (empty range)
is NO CLAIMS. A root commit can't be in `base..HEAD`, so there is no such case.

**Fresh clone:** the PASS case PASSes in a fresh clone (CLI-INV-31).

**Calibration:**
- positive controls (must fail): read keys only at HEAD (the mallory case); scan by the `OV-` prefix
  instead of ledger rows (the non-`OV-` case); skip independence (the case-variant case);
- neutral control (must survive): rename a signed verdict file, same content, plus `.sig`.

## 6. Contract rows

- **New:** CLI-INV-98.
- **Amended:**
  - CLI-INV-26 (PASS needs §1);
  - CLI-INV-19 (seal's unsigned message; key read from HEAD);
  - W-INV-2 (export refuses what `check` blocks);
  - the gates commands' output line;
  - UI spec 1b's cause rows.
- **Unchanged, stated:** GATE-INV-12/17, the R-INV rows ("declared, not authenticated" stays true of
  the record; `check` authenticates on top of it), W-INV-9.

## 7. Review and amendments (owner-visible)

**Round 1 (non-author, 2026-11-29): NEEDS_WORK, 3 HIGH, 4 MED, 3 LOW, all fixed in draft 2:**
- **F1 (HIGH):** the rule now reads the ledger rows the gate counted, checks their HEAD bytes and
  digests, and blocks on records missing at HEAD.
- **F2 (HIGH):** C8 independence, by `KeyName` and by key.
- **F3 (HIGH):** demos and docs are listed, and their blocks are run before acceptance.
- **F4:** the tests are enumerated, with a shared fixture.
- **F5:** each surface's behaviour is stated.
- **F6:** one base SHA, and separate reasons.
- **F7:** Proofbound's own repository is stated.
- **LOWs:** F8 (removed by F1), F9 (the key rule wording aligned with fix-forward) and F10 (controls
  and cases added).

**Round 2 (non-author, 2026-11-29): NEEDS_WORK, 1 HIGH, 3 MED, 3 LOW.** Round 1 status: F2, F4 and
F6-F9 fixed; F1, F3, F5 and F10 partly, and completed by §8. The reviewer confirmed the per-row rule
can be built from what the ledger stores. The reviews connector's payload carries `artifact_path`,
`artifact_sha256` and `declared_reviewer` (reviews.go:221-225), and `ParseObligationVerdict` /
`ParseRequirementReview` already enforce path and self-digest (v2.go:90-99, 326).

## 8. Round 2 amendments (normative)

**N1 (HIGH), deleted and reverted reviews are judged from git, not the ledger.** §1 rule 2 is
replaced. For every path under `docs/verification/verdicts/` that a commit in `base..HEAD` added,
changed or deleted (`git log --name-status base..HEAD`), X is BLOCKED when that path is about X (an
`OV-`/`RR-` record whose parsed commit or revision is X's) and either:
- it is absent at HEAD: `review record deleted in this range: <path>`; or
- HEAD's blob equals an earlier blob of that path (the base's included) that a later commit in the
  range replaced: `review record reverted in this range: <path>`.

A ledger row whose bytes aren't at HEAD simply doesn't count under rule 1, so there is no "fresh
ledger" advice, and no false BLOCK on a developer's ledger that synced other branches. Both tests run
on a fresh ledger, as the Action does (`fresh_ledger_e2e_test.go`).

**N2 (MED), option B (cosign) no longer makes a commit reviewed for `check` or `export`.**
- A reviewer proves a review only by a `.sig` (option A).
- `warranty cosign` stays, as an extra signature on a warranty that is already exportable, and
  `warranty verify` keeps accepting cosignatures on warranties issued before this change (W-INV-9
  unchanged for verification).
- Seal's unsigned message drops "until the reviewer cosigns".
- §4 adds `docs/releases/r3/demo-warranty.sh` (its steps 2-5 export after an unsigned seal: it seals
  signed instead, and shows cosign as an extra signature), `docs/releases/r3/DEMO-AGENT-LIVE.md` and
  `docs/releases/r2/DEMO.md`.

**N3 (MED), the neutral control.** Renaming a record breaks its `artifact_path`, so that control
would rightly fail. The neutral control is instead: add an unrelated signed RR for another
requirement. It must survive.

**N4 (MED), `check` runs its own query.**
- `obligation_verdicts_view` has no reviewer column, and the gate's count exposes no row ids.
  `check` runs its own targets-and-rows query, joining `events` on `event_id` for `artifact_path`,
  `artifact_sha256` and `declared_reviewer`.
- **Test:** this query and the gate's select the same target set for every gate fixture (a
  disagreement fails the test).

**N5 (LOW), how authors are compared.**
- Comparing by public key applies to the verified signer, and to an author or agent whose `KeyName`
  has a declared key.
- Otherwise the comparison is by `KeyName`. A git author name is a claim, not a proof, and the
  release notes say so.

**N6 (LOW), the spec owner can't review.** Whoever is the profile's owner of the spec paths (`init
--owner`, default `project-owner`) can't be the reviewer: seal already refuses it (starter.go:539),
and rule 4 now blocks it in `check`. The "spec owner" reason names the fix: a different reviewer, or
change the owners pattern in `.proofbound/sdd-profile.json`. The quick start and release notes state
that a reviewer must be someone other than the spec's owner and the code's writers.

**N7 (LOW), hand-written test records.** The case-variant self-review and reverted-revision tests
write their records by hand, as the e2e helpers do, because seal refuses both.

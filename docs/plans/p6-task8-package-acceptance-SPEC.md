# P6 Task 8 — final package acceptance SPEC

## Scope

Task 8 is the final package acceptance sweep after all P6 code-changing tasks. It freezes one
implementation commit and evaluates the current production package universe against the existing
package acceptance bar: calibrated mutation evidence plus a non-author verdict. It adds no product
capability and does not reinterpret older verdicts as current acceptance.

The production package set is every package returned by `go list ./internal/...` that contains at
least one non-test `.go` file. At the current inventory this is 20 packages. `internal/specfirst`
is returned by `go list` but contains only `SPEC.md` and `_test.go`; it is explicitly classified as
`not-in-production-package-set` and receives no mutation requirement.

The 17th package, `internal/twin/manifest`, landed after the original P6 freeze as authorized P7
non-runtime work and is accepted under this same bar on 2026-10-31 — see the addendum at the end of
this SPEC.

The 18th package, `internal/connector/intent/sdd`, landed as R2 M1 (OpenSpec `intent.sdd` provider)
and is accepted under this same bar on 2026-11-18 — see its addendum at the end of this SPEC.

The 19th package, `internal/warranty`, landed as R3 slice 1 (the portable signed warranty) and is
accepted under this same bar on 2026-11-19 — see its addendum at the end of this SPEC.

The 20th package, `internal/jira`, landed as P18 (promises from Jira). It is registered on 2027-01-01 with its
sweep and its one non-author review; the fixes to that review are the author's — see its addendum at the end.

## Frozen package evidence

For each production package, the final packet must record:

- the one frozen implementation commit;
- the exact package tree object from `git rev-parse <commit>:kernel/<package-path>`;
- candidate, killed, invalid, and survived mutation counts from the calibrated `make mutants`
  route, with neutral/invalid/lethal controls identified; and
- an exact path to a committed non-author verdict that names the same commit and package tree
  object. A verdict bound to an earlier commit or only to a package name does not close the row.

The packet must separately list test-only packages and must not silently exclude a package because
it has no mutation candidates. An undeclared survivor, invalid calibration, missing tree object,
missing package, or missing exact non-author verdict keeps the package row open.

## Invariants and test derivation

| ID | Statement | Proving test |
|---|---|---|
| T8-INV-1 | The production package universe is exactly the current non-test Go package set | p6-task8-package-universe.test.sh::production-and-test-only-universe |
| T8-INV-2 | Test-only packages are explicitly classified and excluded from mutation acceptance | p6-task8-package-universe.test.sh::production-and-test-only-universe |
| T8-INV-3 | Every production package binds one frozen commit and exact tree object | final acceptance checker and package packet |
| T8-INV-4 | Every mutation result has calibrated counts with no undeclared survivors | final acceptance checker and mutation result packet |
| T8-INV-5 | Every package is covered by a committed non-author verdict for the same commit and tree | final acceptance checker and committed verdict artifact |

## Acceptance

Task 8 closes only after the final code-changing commit is frozen and all 20 production rows have
calibrated mutation results, zero undeclared survivors, exact tree-object bindings, and committed
non-author verdict coverage. Then, and only then, the C3 census rows may cite the packet and the
final package acceptance sweep may proceed to the Task 9 consolidation round.

The mutation sweep is deliberately not part of plain `make check`; package acceptance is an
explicit release gate. No author-authored verdict can satisfy the non-author requirement.

## Non-goals

- No new implementation capability, package, provider, event kind, or acceptance level.
- No reuse of a prior verdict bound to a superseded commit.
- No self-authored “non-author” verdict and no claim that mutation alone proves semantic correctness.
- No Task 9 close or P6 deep-complete claim until package acceptance and the final independent round
  are both committed.

## Addendum — 17th production package `internal/twin/manifest` (accepted 2026-10-31)

This package landed after the original Task-8 freeze as authorized P7 non-runtime work and is
accepted here under the same bar; `DEF-P7-003` tracked the gap and is now resolved.

- Reviewed commit: `87577ce431a9db0bad91e73f807ba8fb57a6280b`; production package tree object
  `ac36cf84b258abed173fc5d102fe4cda604789a6` (`git rev-parse <commit>:kernel/internal/twin/manifest`;
  production `.go` byte-identical to the reviewed tree — the acceptance commit adds only tests/docs).
- Calibrated mutation evidence (`scripts/mutants.sh internal/twin/manifest`): 190 candidates, 185
  killed, 0 invalid, 5 survived. Calibration controls behaved (neutral=survived, invalid=invalid,
  lethal=killed). The 5 survivors are all EQUIVALENT and declared in `docs/allowed-survivors.txt`
  (four input-layer checks redundant with `Bind→Validate`; one defensive nil-guard). Zero undeclared
  survivors. Coverage gaps found by the sweep were closed in `mutation_kill_test.go`.
- Committed non-author verdict:
  [`p7-twin-manifest-acceptance-round1-20261031.md`](../verification/verdicts/p7-twin-manifest-acceptance-round1-20261031.md)
  — `ACCEPTABLE`, binding the same commit and tree object.

## Addendum — 18th production package `internal/connector/intent/sdd` (accepted 2026-11-18)

This package is R2 milestone M1 (the OpenSpec `intent.sdd` provider, change intent
`CI-sdd-warranty-m1-6op6vl`, scope per `VD-sdd-m1-openspec-first-2026-11-17`) and is accepted here
under the same bar.

- Reviewed commit: `77cc6ba57aa1d6e42ee1bf02401a4f55d6a6173e`; production package tree object
  `066f8b01d873986fc645d4e402a13739408ce55f` (`git rev-parse <commit>:kernel/internal/connector/intent/sdd`;
  that tree object binds the package as reviewed. What stays bound afterwards is the production
  source: every non-`_test.go` `.go` file is byte-identical to the reviewed tree, which
  `git diff --quiet 77cc6ba HEAD -- 'kernel/internal/connector/intent/sdd/*.go' ':(exclude)kernel/internal/connector/intent/sdd/*_test.go'`
  confirms. The package tree object itself moves whenever tests, the SPEC or `testdata/` change.
  Those changes are not listed here, since a list would go stale with the next test commit; see
  `git log 77cc6ba.. -- kernel/internal/connector/intent/sdd` (corrected per
  `r2-m1-lowfix-recheck-20261118` F3)).
- Calibrated mutation evidence (`MUTANT_TEST_TIMEOUT=4m scripts/mutants.sh
  internal/connector/intent/sdd`; the suite's honest run exceeds the 1-minute default bound): 252
  candidates, 248 killed, 0 invalid, 4 survived. Calibration controls behaved (neutral=survived,
  invalid=invalid, lethal=killed). The 4 survivors are all REDUNDANTLY-PINNED and declared in
  `docs/allowed-survivors.txt` (each flipped condition admits only input a later check already
  rejects). Zero undeclared survivors. The first sweep's 24 other survivors (per-branch gaps) were
  closed in `mutation_kill_test.go`.
- Committed non-author verdicts:
  [`r2-m1-review-round1-20261117.md`](../verification/verdicts/r2-m1-review-round1-20261117.md)
  (`NEEDS_WORK`, findings fixed) and
  [`r2-m1-recheck-round1-20261118.md`](../verification/verdicts/r2-m1-recheck-round1-20261118.md)
  — `ACCEPTABLE`, binding the reviewed commit above.

## Addendum — 19th production package `internal/warranty` (accepted 2026-11-19)

This package is R3 slice 1, the portable signed warranty. It is governed by change intent
`CI-warranty-slice1-7t4iok`, with scope set by `VD-r3-warranty-first-s59ktv`, and it is accepted here
under the same bar.

- **Contract:** `kernel/internal/warranty/SPEC.md` (W-INV-1..8), from
  `docs/plans/R3-warranty-export-spec.md` draft 2, which was ACCEPTABLE at spec round 2
  (`r3-warranty-spec-recheck-20261119`).
- **Calibrated mutation evidence** (`scripts/mutants.sh internal/warranty`): 86 candidates, 86
  killed, 0 invalid, 0 survived. The calibration controls behaved: neutral survived, invalid was
  invalid, lethal was killed.
  - The first sweep's 11 survivors were gaps between branches. They are closed in `repo_test.go`
    (`TestKeyDeclarationIsExact`) and `warranty_test.go` (`TestParseAndSignatureRefuseNearMisses`,
    `TestKeyPathAndLoadAreExact`).
  - One survivor came from a doc comment containing `repo == ""`. The comment was reworded; this is
    the only production-source change after the code review.
  - The repository checks are now proven inside the package (`TestVerifyAgainstARepository`), not
    only by the sdd e2e test.
- **Committed non-author verdict:**
  [`r3-warranty-code-review-20261119.md`](../verification/verdicts/r3-warranty-code-review-20261119.md),
  ACCEPTABLE (8 LOW recorded).
- **MVP step 3 extension (2026-11-20, `CI-mvp-reviewer-sign-5tqv2c`):** reviewer proof (W-INV-9..12,
  W-INV-1..3 amended; `reviewer.go`), contract `docs/plans/mvp-3-reviewer-signed-spec.md` draft 3
  (spec rounds `mvp-3-spec-review-round1-20261120` NEEDS_WORK → `…-round2-20261120` ACCEPTABLE).
  Re-swept: first 157 candidates / 8 survived (exactness clauses of the `.sig` line, the declared-key
  line and the regular-file check), closed by `TestArtifactSignatureLineIsExact` and
  `TestDeclaredKeyAndSigFileShapes` plus two redundant clauses removed (`declaredKey` format checks
  subsumed by the exact `PubLine` comparison; the `.sig` length check subsumed by `ed25519.Verify`).
  Final: **148 candidates, 148 killed, 0 invalid, 0 survived**; calibration neutral survived, invalid
  invalid, lethal killed. Code review `mvp-3-code-review-20261120` ACCEPTABLE (5 LOW recorded).

## Addendum — 20th production package `internal/jira` (registered 2027-01-01)

This package is P18, the reader of one Jira Cloud site. It is governed by change intent
`CI-jira-promises-build-4c7p73`, with scope set by `VD-p18-jira-promises-2026-12-30`. It was pushed at `b31d87d`
before it was registered here; the full gate, run afterwards, found that.

- **Contract:** `kernel/internal/jira/SPEC.md` (JIRA-INV-1..9), from `docs/plans/p18-jira-promises-spec.md`,
  ACCEPTABLE at spec round 2 (`p18-spec-round2-ca3f592`).
- **Calibrated mutation evidence** (`scripts/mutants.sh internal/jira`): 144 candidates,
  142 killed, 0 invalid, 2 survived, run in six ranges. The controls behaved in each: neutral survived, invalid was
  invalid, lethal was killed. Both survivors are equivalent and declared in `docs/allowed-survivors.txt`.
  - The first sweep's 23 survivors were 21 untested branches, now covered by `sweep_test.go`, and the 2 declared
    ones. No production code changed.
- **Committed non-author verdict:**
  [`p18-code-review-d5ab73b.md`](../verification/verdicts/p18-code-review-d5ab73b.md), NEEDS_WORK: 1 HIGH and 6
  MED, fixed with tests in `8dc398c`; 7 LOW recorded (`DEF-P18-CODE-LOW-001`).
- **Not met:** no non-author has reviewed those fixes. The one code round Law 11 allows is used, so a second is the
  owner's call.

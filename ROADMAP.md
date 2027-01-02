# Proofbound Roadmap

Phases are sequential; each has a mechanical Definition of Done. A phase is not done because it feels done — it is done when its DoD checks pass. Update `notes/state.md` as phases move.

**★ Every phase climbs toward the north star** (VD-north-star-6io56h: software as verified promises — 100x sets direction, 10x sets pace). Each phase review asks: *did we build what we planned?* AND *did we imagine hard enough?*

## P0 — Scaffolding ✅ when `make check` is green

Repo structure, CLAUDE.md constitution, hooks (self-tested), gates registry, decision records, session protocol, meta-tax metric.

**DoD:** `make check` green · `make hooks-test` proves every hook fires · founding decisions recorded · state.md + journal established · initial commit.

## P1 — Flight Recorder kernel, self-hosted (target: +6 weeks)

The event ledger + witness substrate, with **this repo as the first tenant**: ingest Proofbound's own git commits, `make check` runs (as witnesses), and agent-session telemetry. Zero external dependencies. Full execution plan: [docs/plans/P1-flight-recorder-plan.md](docs/plans/P1-flight-recorder-plan.md).

**P1 preflight:** Go ≥1.26 pinned via the `go.mod` toolchain directive; golangci-lint installed; `kernel/go.mod` is the module the Makefile builds/tests; test DB = embedded-postgres per VD-stack-go-fid9mi (daemon-free, `DATABASE_URL` escape hatch).

- `kernel/` single Go module (Go + Postgres/pgx — VD-stack-go-fid9mi)
- `events` append-only table; idempotency on (source, native_id, content_sha)
- Connectors: git (commits→events), check-runner (make check emits witness JSON, content-digested; signing deferred to P2 verifier identities), agent-sessions
- One projection + one view: "what happened this week, with proof" — replaces the journal's factual half
- **DoD:** re-ingest twice → zero new events · drop projections + replay → row-set-identical projections · witness event for every `make check-witnessed` run since Task 5 landed · `make check` extended to kernel build/test/lint · spec exists for every package

**Scope added 2026-08-11 (vision pass).** The kinds registry grows a fourth kind, **`review.verdict`** —
finding id, severity, the commit under review, and the commit that introduced the defect *where known*.
Without it the ledger records that checks RAN, not that anything was FOUND: every defect in Task 3 was found
by adversarial review while `make check` was green, so a fix→check→break series derived from `check.run`
alone reads zero for the week that measured one to three new defects per remediation cycle. Added to the P1
DoD: a projection exposing that chain — a change following a red verdict and preceding another.
**Stated limit, deliberately:** attributing a fix to a specific finding is an AUTHORED claim (this repo does
it by commit-subject convention), and Build Law 1 refuses authored state. The series is measurable; the
attribution is not, and the projection must say so on its face. **Falsifier:** if the series shows no signal
distinguishable from noise across three packages, the metric is n=1 folklore and gets demoted from "probably
the commercial one".

**Package acceptance bar (added 2026-08-14, Law 9 + VD-verification-asymmetry-2dyjnd):** a kernel
package is DONE only when `make mutants` is green for it (all survivors declared) AND a non-author
adversarial verdict says ACCEPTABLE, committed under `docs/verification/verdicts/`. Author-green
predicts nothing — measured three times.

**Position 2026-08-26:** P1 Tasks 0–9 are DONE. Task 9 closed the review-verdict connector and
ledger-ordered red-verdict chain, graduated spec-first enforcement to a blocking `make check`
test, and recorded the full verifier run. Task status detail: the plan's Position section.

**P6 final consolidation review 2026-09-22:** P1 is deep-complete under the P6 round-C verdict and
the final zero-open census; evidence is recorded in
[`p6-task9-consolidation.md`](docs/verification/p6-task9-consolidation.md).

## P2 — Gates as data ✅ (target: +4 weeks)

**Status 2026-08-26:** P2 is complete. The gate set and delivery boundary are complete: `gates/make-check-success.yaml`, the
ledger-backed `proofbound gates canary` command, proof-bearing PASS/BLOCKED/UNKNOWN results, and an
explicit `proofbound gates enforce` path. All seven current definitions are promoted to `mode: enforce`
after PASS canary evidence; enforcement is explicit and fails closed. Gate definitions also carry
an ISO expiry date, and enforcement rejects expired definitions. The canary→enforce bad-witness
sequence is proven in `docs/verification/p2-gate-evidence.md`. The runtime P0 checks are represented
by dedicated witnessed gates; `hooks-test` remains explicitly retained as a mechanism self-test.

**P6 final consolidation review 2026-09-22:** P2 is deep-complete under the same round-C verdict
and zero-open census; evidence is recorded in
[`p6-task9-consolidation.md`](docs/verification/p6-task9-consolidation.md).

- Gate definitions in `gates/*.yaml` evaluated by the kernel against the ledger (replaces parts of Makefile checks)
- Canary evaluation against historical events before a gate can block
- Advisory-expiry enforcement moves from docs/gates.md prose into the engine
- **DoD:** every P0 Makefile check re-expressed as a data gate OR explicitly retained with reason · one gate demonstrably blocked a real bad change in canary-then-enforce sequence

## P3 — First external connector ✅ (target: +4 weeks)

**Status 2026-08-26:** P3 is complete. The first connector decision selected a narrow, read-only
GitHub Actions and deployments slice for one organization with an explicit repository allowlist.
The connector, joined deployed-where / tested-what projection, and CLI sync/report surface are
implemented; live acceptance is recorded in `docs/verification/p3-github-live-acceptance.md`.

- **DoD:** the deployed-where / tested-what view running on real external data; cold sync < 10 min; freshness rendered on every surface

**P6 final consolidation review 2026-09-22:** P3 is deep-complete under the same round-C verdict
and zero-open census; evidence is recorded in
[`p6-task9-consolidation.md`](docs/verification/p6-task9-consolidation.md).

## P4 — Twin spike (target: +6 weeks)

**Accepted 2026-08-27:** `kernel/internal/twin` provides bounded replay, a
temporary embedded-PostgreSQL projection path, deterministic `vera.replay.v1` proof metadata,
and validated in-memory forecast calibration. Isolated replay preserves the source ledger and
projects only in a disposable store. Independent acceptance is recorded in
[`p4-current-round1.md`](docs/verification/verdicts/p4-current-round1.md); durable prediction
events remain a later feed-backed extension.
Decision and acceptance boundary: [VD-p4-twin-replay-calibration-2026-08-26](docs/decisions/VD-p4-twin-replay-calibration-2026-08-26.md).

**P6 final consolidation review 2026-09-22:** P4 is deep-complete under the same round-C verdict
and zero-open census; evidence is recorded in
[`p6-task9-consolidation.md`](docs/verification/p6-task9-consolidation.md).

## P5 — Intent provenance (ratified 2026-09-10)

P5 builds the smallest honest, proof-bearing chain from a declared business decision through exact
requirement obligations, change intent, commit claim, independent verdict, and observed deployment.
The ratified execution plan is
[`P5-PROOFBOUND-INTENT-PROVENANCE-v3.md`](docs/plans/P5-PROOFBOUND-INTENT-PROVENANCE-v3.md);
the semantic decision is
[`VD-p5-intent-provenance-2026-09-10`](docs/decisions/VD-p5-intent-provenance-2026-09-10.md).

**P5 DoD, in required order:**

1. Ratification artifacts, reviewed exhibit, local baseline, semantic VD, roadmap, and stale README
   status are durable and mutually linked.
2. Live product identity migrates to Proofbound while frozen `vera.witness.v1`, `vera.verdict.v1`,
   `vera.replay.v1`, pinned vectors, and historical artifacts remain byte-compatible; the complete
   case-insensitive identity inventory has zero unclassified hits and records dated alias removal.
3. Spec-first contracts freeze the canonical BD/BR/CI model, requirement review and verdict schemas,
   both digest meanings, provider interface, native-record and `specdir` mappings, hostile fixtures,
   conformance tests, and the unmappable-provider STOP control before implementation.
4. `intent.records` and `intent.specdir` ingest immutable revisions idempotently; partial chains stay
   honest; replay from an empty projection store reconstructs all relation and obligation meaning.
5. Explicit commit trailers bind exact CI revisions with correct commit-tree/provider point-in-time
   resolution; missing, withdrawn, ambiguous, wrong-digest, spoofed, and unordered references fail
   closed while historical citations remain readable.
6. Disposable projections and reports preserve event proof and distinguish missing, contradictory,
   superseded, inconclusive, and unverified components. Non-verifiable or absent requirement review
   caps green without blocking general users.
7. Verdict v2, requirement-review v1, and deployment joins bind exact commits, revisions,
   obligations, prior evidence events, and environments; v1 artifacts retain their original meaning.
8. Reference- and verdict-integrity gates prove bad chains BLOCK and good chains PASS before
   promotion. Delivery readiness graduates only in Proofbound's own `make delivery-enforce` boundary.
9. Proofbound self-hosts P5 with a complete BD/BR/CI chain, non-author all-`VERIFIABLE` requirement
   review, exact commit and evidence binding, v2 verdict, report, and a demonstrated bad-chain block.
   Bare `make check` and `proofbound verify` pass; calibrated package mutation sweeps are green; and
   a non-author independent package verdict is committed on receipt.

**P6 final consolidation review 2026-09-22:** P5 is deep-complete under the same round-C verdict
and zero-open census; evidence is recorded in
[`p6-task9-consolidation.md`](docs/verification/p6-task9-consolidation.md).

## P6 — Consolidation: deep completion of P1–P5 (ratified 2026-09-12)

Depth before width. P6 closes a mechanically generated C1–C8 census covering live documentation,
gate/build-law estate, current package acceptance, connector reality, the full source-kind event
universe, Proofbound intent self-coverage, P5 measurements, and clean-clone/platform/artifact
integrity. Every live P1–P5 promise is either evidenced or explicitly superseded, narrowed, or
retired; deferral alone is not completion. The ratified plan is
[`P6-CONSOLIDATION-PLAN-draft2.md`](docs/plans/P6-CONSOLIDATION-PLAN-draft2.md), and the semantic
authority is
[`VD-p6-consolidation-2026-09-12`](docs/decisions/VD-p6-consolidation-2026-09-12.md).

**DoD:** committed census with zero unclassified rows and zero open `close-in-P6` rows; no live
promise hidden by defer/wontfix; all production packages mutation-green and non-author accepted on
one frozen final implementation commit; zero expired advisories; full event-route and clean-clone
proof; round-C non-author verdict ACCEPTABLE and committed; bare `make check` and
`proofbound verify` green. P7+ capability planning begins only after P6 closes.

**Status 2026-09-22:** Task 9 final consolidation is complete. The round-C verdict is ACCEPTABLE,
the final census is 327/327 closed with zero unclassified rows, and P1–P5 are annotated
deep-complete with evidence above. The initial closeout environment had a Go 1.26-built
`golangci-lint` versus Go 1.27 compatibility mismatch; a compatible Go 1.27.1-built
`golangci-lint` 2.13.2 rerun subsequently passed with zero issues, and both `make check` and
`make verify` passed under that toolchain.

**Ratified boundaries:** no new capability; the conditional snapshot provider is skipped and its
contract remains pinned for P7+; intent applicability uses the closed path rule in the semantic VD,
with zero known false negatives and a greater-than-10% false-positive redesign trigger; the
stop-early ceiling is 40 active execution hours after Task 0, excluding founder/verifier wait time.
P6 retains both Linux and native Windows execution for the existing tooling under
[`VD-p6-dual-platform-2026-09-13`](docs/decisions/VD-p6-dual-platform-2026-09-13.md); native Windows
acceptance remains an evidence requirement, not an assumed green result.

## P7+ — Capability planning and authorized companion slice (Gate 1 resolved)

P6 is closed. P7 Gate 1 is resolved: the founder retained the conditional snapshot-provider skip.
The no-width doctrine and pinned provider contract remain in force. The behavior-lock planning
subject was accepted by a fresh non-author review in round 3. The replay-lock addendum and fixture
matrix were accepted for documentary planning in round 4, the amended first implementation-slice
scope was accepted for documentary planning in round 2, and the setup-source documentation was
accepted for documentary planning in round 2. The planning drafts are
[P7-snapshot-provider-plan-draft1.md](docs/plans/P7-snapshot-provider-plan-draft1.md) and
[P7-behavior-locks-regeneration-plan-draft1.md](docs/plans/P7-behavior-locks-regeneration-plan-draft1.md), and
the planning-only [P7-readiness-manifest-plan-draft1.md](docs/plans/P7-readiness-manifest-plan-draft1.md)
for the future case/evidence index.
The documentary slice is captured in the proposed
[twin API/SPEC amendment](docs/plans/P7-replay-lock-twin-api-amendment-draft1.md) and
[companion fixture plan](docs/plans/P7-replay-lock-companion-fixture-plan-draft1.md). Both were
accepted for documentary planning; the narrow preflight/staging implementation was subsequently
authorized and independently accepted. The revised documentary API/SPEC boundary is captured in
[draft 2](docs/plans/P7-replay-lock-twin-api-amendment-draft2.md) and was accepted after the
follow-up [round-3 non-author verdict](docs/verification/verdicts/p7-replay-lock-companion-api-round3-20261024.md).
The owner then authorized `P7-SPEC-ADOPT-1` through its
[change intent](docs/intent/records/change-intents/CI-p7-spec-adopt-1a2b3c/0001.md); the live
SPEC/API wording was adopted within that narrow documentary slice and independently accepted in
[the SPEC adoption verdict](docs/verification/verdicts/p7-spec-adopt-round2-20261024.md).
Launched-process observation remains future runtime evidence; neither acceptance authorizes runtime
fixtures, binary validation, PostgreSQL approval, or L12/L17.
The review corpus is frozen in
[p7-replay-lock-companion-review-packet-20261019.md](docs/verification/p7-replay-lock-companion-review-packet-20261019.md);
round-1 non-author documentary review accepted it with no findings in
[p7-replay-lock-companion-round1-20261019.md](docs/verification/verdicts/p7-replay-lock-companion-round1-20261019.md).
This remains planning acceptance only. Owner authorization was subsequently given for the narrow
companion implementation slice. The live `twin` SPEC and code now record the verified-archive
preflight/staging seam, and the slice has an independent non-author `ACCEPT` with no findings.
Additional synthetic archive-control tests cover inventory shape, unsafe paths, staged-file drift,
and cancellation; that test expansion has an independent non-author `ACCEPT` with no findings in
[p7-replay-lock-companion-archive-controls-round1-20261020.md](docs/verification/verdicts/p7-replay-lock-companion-archive-controls-round1-20261020.md).
The first non-PostgreSQL Phase-A Go/projector build probe is captured as explicitly `UNVERIFIED`
evidence in [phase-a-build-probe-20261020.md](docs/verification/p7-replay-lock-fixtures/phase-a-build-probe-20261020.md);
it does not satisfy the complete projector/build manifest or clean-clone evidence contract.
The selected module corpus inventory is captured separately at
[phase-a-module-corpus-inventory-20261020.md](docs/verification/p7-replay-lock-fixtures/phase-a-module-corpus-inventory-20261020.md).
The owner activated `DEF-P7-002`, approved the narrow nested-source-archive payload boundary in
[VD-p7-go-module-source-archive-payload-scope-2026-10-23](docs/decisions/VD-p7-go-module-source-archive-payload-scope-2026-10-23.md),
and the 171 MB source set is now bound under the accepted content-addressed evidence route.
The independent non-author review is recorded in
[p7-go-module-corpus-round1-20261023.md](docs/verification/verdicts/p7-go-module-corpus-round1-20261023.md);
`DEF-P7-002` is resolved.
Runtime fixtures and runtime acceptance remain pending.
The implementation review corpus is frozen in
[p7-replay-lock-companion-implementation-review-packet-20261019.md](docs/verification/p7-replay-lock-companion-implementation-review-packet-20261019.md);
the implementation verdict is recorded in
[p7-replay-lock-companion-implementation-round1-20261019.md](docs/verification/verdicts/p7-replay-lock-companion-implementation-round1-20261019.md).
No provider, vendor, feed, schema, or event kind is authorized. The read-only provenance and
licensing go/no-go for the pinned replay setup inputs remains deferred by owner direction. It is an
unresolved prerequisite, not a pass or `NO-GO`; no runtime binary validation is part of this slice.

**P7 non-runtime contract completion 2026-11-01.** The replay-lock line's non-runtime documentary
contracts are now all implemented and independently accepted. Beyond the prior projector/build
manifest, source/toolchain inventory, evidence closure, skeleton, and declaration (the 17th package,
`internal/twin/manifest`), this slice added the `proofbound.p7.case-manifest.v1` `ReplayIsolated`
case evidence index and the `proofbound.p7.behavior-lock.v1` authored behavior-lock with a pure
`EvaluateLock` over caller-supplied committed `vera.replay.v1` proof bytes. Both are non-runtime:
they validate declarations and supplied bytes, run no replay, fetch/build/validate no binary, and
approve no PostgreSQL route; a lock or case that depends on an uncleared runtime input derives
`UNVERIFIED`, never `PASS`/`LOCKED` by absence. Added to the accepted package (frozen production
count stays 17), under change intents `CI-p7-case-manifest-1a2b3c` and `CI-p7-behavior-lock-1a2b3c`
(both binding `BR-replay-evidence-6e3d2b` O-1); calibrated mutation sweep green with zero new
survivors; non-author verdict `p7-case-behaviorlock-round1-20261101` ACCEPTABLE. Everything past this
is runtime/provider work: a *verified* runtime `ReplayIsolated` lock, L12/L17, clean-clone proof, and
a shippable embedded-DB release all remain gated on the owner's PostgreSQL provenance/licensing
go/no-go (`DEF-P7-001`), for which a decision brief now exists at
[P7-postgres-provenance-go-no-go-brief.md](docs/plans/P7-postgres-provenance-go-no-go-brief.md). The
snapshot provider remains deliberately skipped (Gate 1).

**P7 B1 runtime acceptance — `DEF-P7-001` RESOLVED 2026-11-05.** The runtime half the 2026-11-01
paragraph deferred is now delivered and independently accepted, superseding the "runtime fixtures and
runtime acceptance remain pending" / "launched-process observation remains future runtime evidence"
statements above. The B1 route (build PostgreSQL from official source,
[VD-p7-postgres-source-route-2026-11-01](docs/decisions/VD-p7-postgres-source-route-2026-11-01.md))
completed three accepted units: unit-1 SHA-256/official-domain-TLS source provenance; unit-2
minimal-permissive all-permissive build + two-dimension (dynamic + statically-vendored)
license/notice inventory; and unit-3, a prepared-offline runtime fixture that runs a real from-source
PostgreSQL 16.4 under `ReplayIsolated`. Unit 3 added runtime invariants TWIN-INV-18..22 — a
launched-process `/proc/<pid>/exe` witness binding the *running* image to the declared `bin/postgres`
digest (closing the TWIN-INV-14 deferral), no-fetch (labeled declaration per
[VD-p7-nofetch-witness-2026-11-04](docs/decisions/VD-p7-nofetch-witness-2026-11-04.md)),
whole-ledger-preservation, cleanup-absence, and real-proof determinism — and authored a real `LOCKED`
`behavior-lock` + `PASS` `case-manifest` over a genuine `vera.replay.v1` proof. It carries a non-author
ACCEPTABLE package verdict
([p7-b1-unit3-impl-review-round1-20261105](docs/verification/verdicts/p7-b1-unit3-impl-review-round1-20261105.md))
AND a non-author §9.3a **live** acceptance run
([p7-b1-unit3-9.3a-live-run-20261105](docs/verification/p7-b1-unit3-9.3a-live-run-20261105.md)); the
focused `launch_witness.go` mutation sweep killed 4/4 with calibration controls behaving. The owner
then resolved `DEF-P7-001`
([VD-p7-def001-resolve-2026-11-05](docs/decisions/VD-p7-def001-resolve-2026-11-05.md)). RESOLVED
closes the provenance/licensing-**evidence** deferral only: the binary-exclusion law is unchanged and
it is **not** a release authorization; residuals are carried in the VD (prefix-embedded digests,
dynamic-dependency provenance out of scope, the no-fetch declaration, SHA-256+TLS source provenance,
and a deferred full-package mutation sweep). L12/L17, a clean-clone proof, and a shippable embedded-DB
*release* remain separate downstream work; the snapshot provider stays deliberately skipped (Gate 1).

**Path to product completion.** With P7 B1 complete, the forward plan for the remaining build-order
steps (#2b witnessed regeneration → #3 Twin prediction ledger → #4 Governor → #5 Trust Engine /
portable warranties, and the 2029 self-hosting milestone) is sequenced in
[product-completion-plan-2026-11-05.md](docs/plans/product-completion-plan-2026-11-05.md), with each
item's gate and the release/hardening gaps. The recommended next step *was* #2b, spec-first; as of
2026-11-16 the release line places the SDD Warranty Connector (Release 2) ahead of it, and #2b now
leads Release 3 (still spec-first). As of 2026-12-07 the sequence is P8 living promises first
(`VD-p8-living-promises-2026-12-07`); position: the section "Where we stand against the long-term plan"
below.

**Release line (redrawn 2026-11-16, VD-release-line-r2-sdd-t5j34p; supersedes VD-release-line-kwdh4v).**
A three-release line over the phase record: **Release 1 = "the Trust Record"** (P1–P3 + P5 + P7 B1 —
records + verifies, run against a user-supplied Postgres) — **accepted as shipped 2026-11-16**;
**Release 2 = the SDD Warranty Connector** — warrant the output of spec-driven-dev tools (OpenSpec and
Spec Kit), carrying all of R1; plan in
[sdd-warranty-connector-plan.md](docs/plans/sdd-warranty-connector-plan.md) — **built and owner-accepted
2026-11-19** (every milestone passed one non-author review; notes and demos in
[docs/releases/r2/](docs/releases/r2/RELEASE-NOTES.md)); **Release 3** = the
revenue organs, starting with slice 1 of the Trust Engine, the portable signed warranty (built
2026-11-19, owner-accepted 2026-11-20, LOWs recorded not fixed; `VD-r3-warranty-first-s59ktv`, [docs/releases/r3/](docs/releases/r3/DEMO.md)), (#2b full loop, #3 Twin product, #4 Governor, #5 Trust Engine) plus embedded-DB
redistribution. The maintained scope split is in [RELEASE-PLAN.md](docs/plans/RELEASE-PLAN.md).

## Where we stand against the long-term plan (as of 2026-12-07)

The releases are increments toward the long-term plan, not detours from it
(`VD-p8-living-promises-2026-12-07`). What real use teaches adjusts the order and the shape of the
next step, never the destination. **Every phase targets the problems expected in 2028 and 2030**
(vision-2028, vision-100x); today's research and client reports count only as early evidence that
such a problem is real, never as the target or the scale to design for. This table is the single position record. Every phase review
updates it, and the [product-completion plan](docs/plans/product-completion-plan-2026-11-05.md) and
[RELEASE-PLAN.md](docs/plans/RELEASE-PLAN.md) defer to it for status.

| Long-term step (vision-2028 §9) | Where we are | Built by |
|---|---|---|
| 1. Flight Recorder | ✅ done for 10x, except the witness *substrate* (sandboxed runs signed by the substrate, not the agent) and offline append-and-merge | P1–P3, P6; every release since |
| 2. Behavior locks (Intent Fabric) | 🟡 **intent half in users' hands:** Spec Kit and OpenSpec specs as intents, the promise as the unit of claim, clarity rulings carried forward. Locks exist only inside this repository's replay | P5, P7, R2, v0.3.2 |
| 2b. Regeneration as repair | 🟡 the gate that decides whether a rebuild can be trusted (R3 preview); the per-change detector-power floor (C11) ships to users; no rebuilder | P7, v0.3.2 |
| 3. Twin: replay + prediction ledger | 🟡 `twin replay` and the Audit room's time rail (the past is navigable); no prediction ledger or calibration a user sees | P4, P7 B1, v0.3.2 |
| 4. Governor: autonomy ratchet + decision router | 🟡 **seeds:** change area as a per-task envelope, hook guard, agent track record, expiring waivers, the Now attention list; no ratchet, no router | v0.3.2 |
| 5. Trust Engine: portable warranties + verifier market | 🟡 **slice 1 in users' hands:** signed independent reviews, line provenance, portable signed warranty, offline verifier page, release bundle, compliance map; no decay of verified claims, no production signal, no market | R3, v0.3.2 |
| 2029: Proofbound builds Proofbound | 🟡 this repo is its own first tenant (record + intent chain); its own changes do not yet carry Proofbound warranties | P1–P6 |

**Against the north star** (vision-100x: three things persist): **the record** is built; **the
promise ledger** is half built (promises are recomputed, but only the spec side is watched over time,
and P8 adds the code side); **the precedent corpus** exists (P10: clarity carry-forward plus signed, revocable precedents for
out-of-area lines and uncaught parts).

**Sequence from here** (`VD-p8-living-promises-2026-12-07`, extended by `VD-p10-precedent-ledger-2026-12-08`):
P8 living promises ✅ → P9 the earned review fast lane ✅ → P10 precedent ledger ✅ → production
truth ✅ (P11) → model-change awareness ✅ (P12) → runnable behavior locks (2 / 2b) → regulatory evidence pack →
decision router and measured verifier calibration. Each is re-decided when reached. Each targets a
problem expected in 2028–2030, not only today's.
Phase review: [P8-vision-review-2026-12-07.md](docs/plans/P8-vision-review-2026-12-07.md).

## P8 — Living promises (decided 2026-12-07; built)

**The 2028 problem:** fleets of agents rewrite code continuously, in runs that last days, so the
code under a promise changes long after anyone reviewed it. A warranty that speaks only about the
merge is stale within hours (vision-2028: "trust decays"; "'Done' is not a terminal state"). A
promise is kept or broken by the code, so the Promise map watches the code after the merge, not only
the spec. P8 builds that at today's scale and designs the rule so it can run continuously over every
promise of a large estate. Decision: `VD-p8-living-promises-2026-12-07`. The spec (Law 6) comes first.

**DoD:**
1. A spec, accepted after at most two non-author rounds, decides tests over time, granularity and
   which area applies (leans: review doc §3.A).
2. A PROVEN promise whose proven code (the files its change actually changed, not its area) has
   different content at HEAD than at its proof commit carries the signal "PROVEN, code changed
   since", naming the commits since and any revert. The state vocabulary does not change. Settled in
   [p8-living-promises-spec.md](docs/plans/p8-living-promises-spec.md).
3. `proofbound report promises [--json]` prints every promise's state today. The Promise map and the
   Now page show the same states.
4. One non-author code review; HIGH and MED findings fixed.
5. **Payoff (Law 11):** on a real repository, a script anyone can rerun proves a promise, then
   rewrites its code in an unclaimed commit, and `report promises` shows the promise is no longer
   simply PROVEN and names that commit.

**Status 2026-12-07: built** (`efaf184`, `CI-living-promises-t1zps8`). Spec accepted after two
non-author rounds, one non-author code review (MEDs fixed, LOWs in `DEF-P8-CODE-LOWS-001`), `make check`
green, payoff [demo-living-promises.sh](docs/releases/p8/demo-living-promises.sh) passes. Open: the noise
measurement on a real OpenSpec or Spec Kit repository with signed reviews
([docs/releases/p8/README.md](docs/releases/p8/README.md)); the owner has not yet run it.

## P9 — The earned review fast lane (built 2026-12-08; spec `docs/plans/p9-fast-lane-spec.md`, demo `docs/releases/p9/demo-fast-lane.sh`)

**The 2028 problem:** generation is nearly free and agent fleets produce far more changes than
people could ever review, so a rule that every change waits for a person either stops delivery or
turns review into rubber-stamping. The vision's answer is that human attention goes only where the
evidence is weak or a value judgment is needed (vision-2028 Law 8; the trust ratchet in the
Governor). Today's surveys already name review as the top delivery bottleneck; that is the early
sign, not the target. P9 lets an **independent
verifier agent** sign the review of a **low-risk** change by itself. A change counts as low-risk only
when the tests catch every part of it, no line falls outside its area, its author agent (identified by its own
signed commits) has earned a lane, per agent and repo-wide, and none of that agent's earlier promises is broken (P8's signal). The verifier
runs in a protected CI job (main's workflow, key in a protected secret) with its own declared key; it
is never the author agent, its session or its model family. Every other change
goes to a person, as today. This is the vision's trust ratchet: the lane widens with a good record and
closes when a promise breaks. Decisions: `VD-p8-living-promises-2026-12-07` (amended 2026-12-07) and
`VD-p9-fast-lane-2026-12-07` (the owner's three trust answers and the three rules P9 changes).

**Owner's condition (2026-12-07):** people keep full visibility and the final say. Every fast-lane
verdict shows on the Review bench, marked as the verifier agent's, with its evidence, and a person
can override it; a person's signed review takes its place.

**DoD (to be fixed by the P9 spec, after P8 ships):**
1. A spec, at most two non-author rounds, decides: the exact low-risk rule; how an agent earns and
   loses its lane; what makes a verifier independent (key, session, ideally model family); how an
   override works in both directions; how `check` and the warranty name a fast-lane verdict.
2. `proofbound check` counts a fast-lane verdict only for a qualifying change signed by a declared
   verifier key, and the warranty says which reviews were fast-lane.
3. The Review bench lists fast-lane verdicts with their evidence and an override.
4. One non-author code review; HIGH and MED findings fixed.
5. **Payoff (Law 11):** a script anyone can rerun on a real repository, where one low-risk change is
   warranted with no person reviewing it, one risky change is sent to a person, and a person
   overrides a fast-lane verdict on the Review bench.

**Standing rules across all phases:** meta-tax within budget (docs/gates.md) · no new primitive without a feed · no hand-authored fact rows · Go ≥1.26 + golangci-lint installed at P1 start (VD-stack-go-fid9mi).

## P10 — The precedent ledger (decided 2026-12-08; built 2026-12-08; spec `docs/plans/p10-precedent-ledger-spec.md`, demo `docs/releases/p10/demo-precedents.sh`)

**The 2028 problem:** with agent fleets, the same review questions repeat constantly (this lockfile
edit outside the area, this part the tests cannot catch). Asking a person each time is how review
becomes rubber-stamping. Clarity carry-forward (CLI-INV-111) already stops one question repeating;
P10 does it for the others. Decision: `VD-p10-precedent-ledger-2026-12-08` (Option A).

**What it does:** a person's signed decision on a review question becomes a **precedent**. A later
matching question shows it on the Review bench (reason, reviewer, whether its promise still holds),
informing and never pre-selecting. In the **fast lane** a live precedent may stand in for the rule it
answered, so the verifier, never the author, can still seal: the lane widens with people's decisions.
A precedent dies with its promise (P8), when revoked, or when it expires. `proofbound report
precedents` lists them.

**DoD:**
1. A spec, at most two non-author rounds, decides: what a precedent is and who may set one; exact
   matching (narrow and explained); which fast-lane rules a precedent may stand in for and which never
   (trust inputs never); expiry and revocation; how `check` and the warranty name a precedent.
2. The Review bench shows matching precedents; `report precedents [--json]` lists them.
3. The fast lane admits a change whose only obstacle a live precedent answers, and its FL record and
   warranty name the precedent.
4. One non-author code review; HIGH and MED findings fixed.
5. **Payoff (Law 11):** a rerunnable script on a real repository: a person decides once, the same
   question later shows the precedent, the fast lane admits the repeat, and breaking the promise kills
   the precedent.

## P11 — Production truth (decided 2026-12-09; built 2026-12-09; spec `docs/plans/p11-production-truth-spec.md`, demo `docs/releases/p11/demo-production-truth.sh`)

**The 2028 problem:** agent fleets ship continuously, and a warranty that speaks only about review and
tests never hears that its code took production down. "Done" is not a terminal state (vision-2028):
reality is the final verifier. P8 watches the code after the merge; P11 watches the running system.
Decision: `VD-p11-production-truth-2026-12-09` (owner chose 1A, 2A, 3). Intent: `CI-production-truth-v4zcdx`.

**What it does:** `proofbound record outcome` writes a signed outcome record (`deployed`,
`deploy_failed`, `rolled_back`, `incident`) to `.proofbound/production/` on the default branch, from a protected CI job with an `ops-`
key (a sample workflow on GitHub's `deployment_status`) or from a person. A bad outcome makes the
claiming changes since that environment's last good deploy **production suspects** and pauses their
agents' lanes. A person's signed attribution sets the responsible change's promises to **NOT KEPT
(production)**, closes its agent's lane (P9 closing event 6) and kills precedents on those promises
(P10). A person can dismiss, withdraw or re-attribute; the author agent and `ops-` keys never can.

**DoD:**
1. A spec, at most two non-author rounds, decides: the outcome record and its keys; the suspect range
   per environment; when attribution may be automatic; pause, close and voiding in the lane; how
   `check`, the warranty, the Review bench and the Now page show outcomes.
2. `record outcome` and `report outcomes [--json]`; `report promises` shows "PROVEN, suspect in
   production" and NOT KEPT (production).
3. A sample GitHub Actions workflow records deployment statuses.
4. One non-author code review; HIGH and MED findings fixed. Done: NEEDS_WORK (1 HIGH, 5 MED), all
   fixed with calibrated tests; LOWs in `DEF-P11-CODE-LOWS-001`.
5. **Payoff (Law 11):** `docs/releases/p11/demo-production-truth.sh` on a real repository, no network:
   a good deploy, the agent's next change fails to deploy, its promise becomes a suspect and the lane
   pauses; a person attributes it, the promise is NOT KEPT (production), the lane closes and a
   precedent dies; withdrawing the attribution restores everything.

## P12 — Model-change awareness (decided 2026-12-09; built 2026-12-09; spec `docs/plans/p12-model-change-awareness-spec.md`, demo `docs/releases/p12/demo-model-change.sh`)

**The 2028 problem:** models update roughly monthly, often silently behind the same name, and fleets
mix families, so a fast lane earned by one model is quietly inherited by another. Decision:
`VD-p12-model-change-awareness-2026-12-09` (owner approved the recommendations). Intent:
`CI-model-change-awareness-y8b9j7`.

**What it does:** every agent change and fast-lane verification records its model from a signed
`Model:` declaration. Model IDs normalize to a family and a version through a person-committed family
map, and each agent key is bound to its declared family. A new version of the same family keeps the
lane under probation (its next 2 changes always spot-checked; a verifier at a higher rate). A new
family, or a missing or unknown model, resets the lane. The model is shown as declared or attested,
with room for provider attestation later.

**DoD:**
1. A spec, at most two non-author rounds, decides the declaration format, the family map and key
   binding, probation and reset in the lane, the verifier rules, and where the model shows.
2. Lanes, `check`, the warranty and the Review bench honour and show the model.
3. One non-author code review; HIGH and MED findings fixed. Done: NEEDS_WORK (0 HIGH, 3 MED), all
   fixed with calibrated tests; LOWs in `DEF-P12-CODE-LOWS-001`.
4. **Payoff (Law 11):** `docs/releases/p12/demo-model-change.sh` on a real repository: an agent earns
   its lane, a new version puts it on probation, a new family resets it, and a commit with no model
   never keeps it. Prints DEMO PASSED.

## P13 — Runnable behavior locks (decided 2026-12-10; built 2026-12-10; spec `docs/plans/p13-runnable-behavior-locks-spec.md`, demo `docs/releases/p13/demo-behavior-lock.sh`)

**The 2028 problem:** agents rewrite whole modules overnight (dependency upgrades, language
migrations, performance work), and a per-line review cannot keep up with a rewrite of thousands of
lines. Decision: `VD-p13-runnable-behavior-locks-2026-12-10` (owner chose option A, "go with
recommendation"). Intent: `CI-runnable-behavior-locks-915n5x`.

**What it does:** a person commits a behavior lock for an area of the repository, and the CLI runs it.
When any agent rewrites code under the lock, Proofbound says whether the rewrite passes and whether
the lock is strong enough for that answer to be trusted (detector power, built on the existing
hunk-undo floor). A rewrite under a lock too weak to trust is never a pass, and an intended behavior
change is a person's change to the lock. Proofbound never writes code: the client's own agents do the
rewriting and pay their own tokens, and Proofbound calls no model in its tests or at run time.

**DoD:**
1. A spec, at most two non-author rounds, decides what a lock contains, how lock detector power is
   measured, and where the lock shows (`check`, the warranty, the Review bench).
2. Tests use committed fixtures only: correct rewrites that must pass, broken ones that must fail,
   and mechanical mutants. No test calls a model.
3. One non-author code review; HIGH and MED findings fixed.
4. **Payoff (Law 11):** `docs/releases/p13/` script on a real repository: a person locks an area, a
   faithful rewrite passes, a behavior-changing rewrite fails until a person changes the lock, and a
   weak lock is refused as a judge. Prints DEMO PASSED.

## P14 — Quick Task and Scope Report (decided 2026-12-14; spec `docs/plans/p14-quick-task-spec.md`)

**The problem:** everything Proofbound shows starts after the full setup (a spec, `init`, keys, a
reviewer), so one developer trying it gets nothing in the first minute. This is the adoption-asymmetry
disease (vision-2028 §"three shared diseases"). Meanwhile "the agent edited files I never asked it to"
is answerable from git alone. Decision: `VD-p14-solo-path-2026-12-14` (the owner: "lets build all").
Intent: `CI-solo-path-3zvmci`.

**What it does:** `proofbound task start "<what>" --allow <pattern>` in any git repository, and
`proofbound task check` lists every line changed since the task's base outside the declared paths,
before commit. It also works during a spec task. It is never evidence and never prints a verdict word.

**DoD:**
1. A spec, with at most two non-author rounds.
2. Tests on scripted repositories (committed, staged, unstaged and untracked changes, renames,
   deletions); no database.
3. One non-author code review, with HIGH and MED findings fixed.
4. **Payoff (Law 11):** a `docs/releases/p14/` script on a plain, a Spec Kit and an OpenSpec
   repository, which prints DEMO PASSED.

**Built 2026-12-14** (CLI-INV-188..193): DoD 1–4 met. Spec round 1 and the code round are folded in;
the LOWs are in `DEF-P14-SPEC-LOWS-001` and `DEF-P14-CODE-LOWS-001`. See [the release note](docs/releases/p14/README.md).

## P15 — Test Notice (decided 2026-12-14; spec `docs/plans/p15-test-notice-spec.md`)

`proofbound task check --tests '<command>'` adds the parts of the change whose undoing no test
notices. It is the C11 hunk-undo engine run on a snapshot of the working tree, in a throwaway copy.
Same decision and intent as P14; DoD shaped as P14's.

**Built 2026-12-14** (CLI-INV-194..197): DoD 1–4 met. Spec draft 2 folds round 1; the code round's 2 MED
are fixed, its LOWs in `DEF-P15-CODE-LOWS-001`; the demo prints DEMO PASSED on all three repositories. See [the release note](docs/releases/p15/README.md).

## P16 — Solo Lock (decided 2026-12-14; spec `docs/plans/p16-solo-lock-spec.md`)

One person locks an area with no spec, key or reviewer and later learns whether a change kept its
behavior (held, changed, tests edited, or too weak to tell). Recorded outputs are the core. A solo
lock is a **candidate**, never evidence, until a verifier who did not make it seals it. Before the
spec, the lock model (its relation to the P13 lock file) is decided as an amendment to
`VD-p14-solo-path-2026-12-14`. DoD shaped as P14's.

**Built 2026-12-14** (CLI-INV-198..203): spec draft 3 after two rounds (3H/7M/9L, then 1H/4M/8L, all
folded in); `runLock` is now `runLockFrom` over a source, so P13 and P16 share one runner. The code
round's 2 MED are fixed (an interrupted run printed a result; a lock `.gitignore` would hide was
accepted), its LOWs fixed or in `DEF-P16-CODE-LOWS-001`. The demo prints DEMO PASSED on all three
repositories, and P13's demo still does on Spec Kit and OpenSpec. See [the release note](docs/releases/p16/README.md).

## P17 — The regulatory dossier (decided 2026-12-15; spec `docs/plans/p17-regulatory-dossier-spec.md`)

**The problem:** from December 2027 the EU Cyber Resilience Act and the AI Act's high-risk rules ask
makers for technical documentation, kept for ten years, about how their software was built. When agents
write the code, nobody can reconstruct that afterwards. Decision:
`VD-p17-regulatory-dossier-2026-12-15`. Intent: `CI-regulatory-dossier-n5c8hq`.

**What it does:** `proofbound dossier build <base>` writes one signed folder that lists every
documentation point of both laws, the evidence Proofbound has toward it in this range, and what the team
must supply itself. `proofbound dossier verify` checks the folder against a clone. It never says a
requirement is met.

**DoD:**
1. A spec, with at most two non-author rounds.
2. Tests that every point of the two laws' lists appears once, that no output claims compliance, and
   that each kind of alteration is refused, with calibration controls.
3. One non-author code review, with HIGH and MED findings fixed.
4. **Payoff (Law 11):** `docs/releases/p17/demo-dossier.sh`, on Spec Kit and OpenSpec, prints DEMO PASSED.

## P18 — Promises from Jira (decided 2026-12-30; owner approved the build 2027-01-01; built, spec draft 3, `docs/plans/p18-jira-promises-spec.md`)

**The problem:** a team that writes its requirements in Jira has to write them again as a spec before
Proofbound gives it anything. Decision: `VD-p18-jira-promises-2026-12-30`. Intents: `CI-jira-promises-ky5wc2`
(decision and spec), `CI-jira-promises-build-4c7p73` (build).

**What it does:** a story's acceptance criteria become promises as worded, a promise found in a comment needs
a person's yes, and a person commits them before the code. After that nothing differs from OpenSpec or Spec Kit.

Still to come: the reaction of someone who asked for real work (`DEF-TICKET-WARRANTY-TRIAL-001`). **Payoff (Law 11):** `docs/releases/p18/demo-jira.sh` prints DEMO PASSED on both formats.

## P19 — Off-limits paths (decided 2026-12-30; owner approved the build the same day; built, spec draft 3, `docs/plans/p19-off-limits-paths-spec.md`)

**The problem:** nobody can list in advance every file a spec will need, but most teams can say what must
not be touched. Decision: `VD-p19-off-limits-paths-2026-12-30`. Intent: `CI-off-limits-paths-9k29tm`.

**What it does:** one project-wide off-limits list beside `scope.paths`; both stay, and off limits wins.

**Payoff (Law 11):**
`docs/releases/p19/demo-off-limits.sh` prints DEMO PASSED on both formats. Code reviewed (six MED fixed), full gate
green, on `main` since 2026-12-30; not in a release yet.

## P20 — A promise in plain words (decided 2027-01-01; owner approved the build the same day; built, spec draft 4, `docs/plans/p20-plain-promise-spec.md`)

**The problem:** a team with no spec tool has to write spec files by hand before Proofbound gives it a warranty.
Decision: `VD-p20-plain-promise-2027-01-01`. Intent: `CI-plain-promise-pgnveq`.

**What it does:** `proofbound promise "<sentence>"` writes, commits and starts a change. It always asks what the
agent must not touch; "none" is an answer, and it is kept in git.

**Payoff (Law 11):** `docs/releases/p20/demo-promise.sh`, prints DEMO PASSED on both formats. Code review used (1 of 1), its HIGH and MED fixed; not in a release.

## P21 — Promises from a ticket the agent reads (decided 2027-01-01; built, spec draft 3, `docs/plans/p21-promises-through-the-agent-spec.md`)

**The problem:** P18 needs its own Jira login and reads Jira Cloud only; the agent can often read the ticket already.
Decision: `VD-p21-agent-read-tickets-2027-01-01`. Intent: `CI-agent-read-tickets-qfdwa5`.

**What it does:** the agent drafts promises from a ticket it reads through MCP; a person agrees with
`proofbound promise --from <ticket>`. The P18 import stays as the second way.

**Payoff (Law 11):** `docs/releases/p21/demo-from-ticket.sh`, prints DEMO PASSED on both formats. Code review used (1 of 1), its 4 MED fixed; not in a release.

## After P10 — the 2028–2030 queue (recorded 2026-12-08)

Each is re-decided when reached (`VD-p10-precedent-ledger-2026-12-08`):

1. **Production truth.** Now P11, decided 2026-12-09 (`VD-p11-production-truth-2026-12-09`).
2. **Model-change awareness.** Now P12, decided 2026-12-09 (`VD-p12-model-change-awareness-2026-12-09`).
3. **Behavior locks you can run** (vision 2 / 2b). Now P13, decided 2026-12-10
   (`VD-p13-runnable-behavior-locks-2026-12-10`).
4. **Regulatory evidence pack.** Now P17, the regulatory dossier, decided 2026-12-15
   (`VD-p17-regulatory-dossier-2026-12-15`).
5. **Then:** the decision router (who gets which question across a fleet; agents in conflict on one
   promise) and measured verifier calibration (accuracy from spot checks).

# Vision review and P8 proposal — 2026-12-07

**Status:** accepted by the owner 2026-12-07 ("okay, update roadmap"): P8 = A, recorded in
`VD-p8-living-promises-2026-12-07`; position and sequence live in [ROADMAP.md](../../ROADMAP.md).
This file is the phase review behind that decision. Nothing in P8 is built yet. Draft 2: draft 1 had one
non-author fact check (NEEDS_WORK, 2 HIGH, 8 MED, 3 LOW). Every finding is folded in here; the LOWs
were one-line wording fixes, so they are fixed rather than recorded.
**Asked by:** the owner, 2026-12-07 ("lets move our focus to proofbound longterm vision").
**Authorities (not restated here):** [vision-100x.md](../../vision-100x.md) (direction),
[vision-2028.md](../../vision-2028.md) (pace), [ROADMAP.md](../../ROADMAP.md) (phase record),
[RELEASE-PLAN.md](RELEASE-PLAN.md) (release cuts),
[product-completion-plan-2026-11-05.md](product-completion-plan-2026-11-05.md) (last forward plan).

The north star asks two questions at every phase review: *did we build what we planned?* and *did we
imagine hard enough?* Sections 1 and 2 answer them. Section 3 proposes P8.

## 1. Did we build what we planned? On course, adjusted by real use

The plan was the vision's build order (vision-2028 §9): Flight Recorder (step 1), behavior locks
(step 2), regeneration (step 2b), twin (step 3), Governor (step 4), and Trust Engine (step 5). The
releases did not follow that order step by step, and they were not a detour from it: each is an
increment toward the same destination, and what real use taught us adjusted the order (owner,
2026-12-07). After R1 and R2, the release line put the **portable warranty
first** (`VD-r3-warranty-first-s59ktv`) and then the **vertical MVP** (`VD-vertical-mvp-first-ai3dhn`).
That produced v0.3.2: a warranty for each change an AI agent makes.

The result is a **small, per-change seed of every organ**, each the first increment of its step:

| Organ (build-order step) | What v0.3.2 ships (runnable) | What is still missing |
|---|---|---|
| **Flight Recorder** (step 1) | ledger; git / checks / sessions / reviews / GitHub connectors; `verify`, `rebuild` | the witness *substrate* (sandboxed runs whose results the substrate signs, so the agent cannot); offline append-and-merge |
| **Intent Fabric** (step 2) | specs from Spec Kit and OpenSpec as intents (`sync intent sdd`); **the promise is the unit of claim** (`task start --promises`); clarity rulings carried to later reviews so they are not asked again (CLI-INV-111) | behavior locks have no user surface; no ambiguity measurement |
| **Living Twin** (step 3) | `twin replay [--candidate]` on the ledger; the regeneration *gate* (R3 preview demo); the Audit room's time rail, which shows the audit as it stood at any commit (CLI-INV-50/51) | no prediction ledger, no calibration a user sees, no rebuilder |
| **Trust Engine** (step 5) | signed independent reviews; the **detector-power floor** per change (C11: do the tests notice when each part is undone); line provenance (C12); signed portable warranty, offline browser verifier, release bundle; compliance framework map; waivers that expire; promises marked CHANGED AFTER PROOF when their spec changes | verified claims have no half-life; deployments are recorded (id, environment, sha) but no status or outcome, so nothing comes from production |
| **Governor** (step 4) | the change **area** (`scope.paths`, C10), a per-task policy envelope; the **hook guard**, which refuses an agent's edit outside its area as it is made (it is guidance at the moment of writing, not a trust boundary: C10 still judges every committed line); the agent track record (`report agents`, counts only); business acceptance sign-off; the **Now** page, an attention list across all of a period's changes | no decision router (classify, auto-proceed); no envelope that grows or shrinks with the record |

**Findings:**

1. **The stated build order is stale in three places.** vision-2028 §9, the R3 table in
   RELEASE-PLAN.md (Governor and Trust Engine "not started") and the product-completion plan's
   "recommended next: #2b" all predate v0.3.2. Each still reads as current. Corrected 2026-12-07: each now
   points to the position table in ROADMAP.md.
2. **Seeding every step at once was the right adjustment.** Each seed is proven on a real repository
   (ScentBid, three PRs walked) and sized to a single change. The vision's own graveyard check names
   *adoption asymmetry* as what killed earlier attempts. Seeds that pay off on the first PR are that
   cure.
3. **Time is only half watched.** The product watches the *spec* after the merge but not the *code*.
   This is the main finding of §2.

## 2. Did we imagine hard enough? Not in one specific place

The north star says: *software stops being an artifact you possess and becomes **a promise the world
keeps**.* The 100x document names three things that persist once implementation is fungible:
**the promise ledger, the precedent corpus, and the record.**

Measured against that, v0.3.2:

- **The record** is built, and it is the strongest part.
- **The promise ledger** is half built. The Promise map works out every promise's state again from
  the record on each run (PROVEN, NOT KEPT, INCONCLUSIVE, CHANGED AFTER PROOF, CLAIMED NOT REVIEWED,
  NOT CLAIMED). `report drift` and the Now page show spec drift. **But every one of those signals
  watches the spec, not the code.** A promise proven in March stays PROVEN after forty later commits
  rewrite the files it was proven on, as long as nobody edits its spec. Nothing notices if the proven
  change is reverted, overwritten, or edited by an agent that never claimed the promise. The vision
  has the mechanism ("Trust decays … 'Done' is not a terminal state — it is a claim continuously
  re-earned by reality", vision-2028 §3, Trust Engine). Expiring waivers and CHANGED AFTER PROOF are
  its seeds. Decay on the *code* side does not exist.
- **The precedent corpus** has one seed: clarity rulings (is this promise clear enough to review?)
  carry forward, so the same ambiguity question is not asked twice (CLI-INV-111). That is the
  vision's disambiguation ledger at its smallest. Every other human decision a review records is
  sealed into that one review and not consulted again: a line outside the area accepted or rejected,
  an untested part accepted, a promise Not kept and why, a waiver. Those are risk acceptances rather
  than rulings on meaning, so they are not literally the vision's disambiguation moat, but they are
  the same kind of asset: an organization's accumulated judgment.

**Where we under-imagined:** we built a very good **warranty of a change**, and we watch whether its
*spec* still stands. The north star asks for a **promise that is kept**, and a promise is kept or
broken by the *code*. The gap is time on the code side. Time is also where the 100x lives (Wonder 2,
"time becomes a primitive"; axiom 5, "time is navigable"). The time rail already makes the *past*
navigable; nothing yet makes the *present* honest about it.

**Where the vision over-imagines for now** (not wrong, just not next for a one-person project before
its first outside user): the verifier marketplace with staking and slashing, twin-to-twin commerce,
microVM futures, and N-lineage ambiguity tournaments. Each one needs users, money or other
organizations that do not exist yet. They stay as direction.

## 3. P8 candidates

Each candidate ends in one command the owner can run on a real repository (Law 11). Each builds on
data the ledger already holds.

### A. Living promises: the Promise map watches the code, not only the spec (recommended)

Extend the Promise map's existing rule. This is **one vocabulary, not a second one** (Law 2): new
states join PROVEN, CHANGED AFTER PROOF and the rest, in the same `computePromises` rule. A new
`proofbound report promises` prints the map as text and JSON, which no command does today.

What becomes derivable, and from where:

| New signal on a PROVEN promise | Derived from | Exists today? |
|---|---|---|
| **Code changed after proof:** a later commit touched the area of the change that proved it without claiming the promise; the report names that commit | the proving verdict's commit, the change's `scope.paths`, git log over those paths | data yes, rule new |
| **Proof undone:** the proved change was reverted or its lines overwritten | git history and blame, with the PROV- line provenance where present | new computation |
| spec changed after proof (today's CHANGED AFTER PROOF) | drift | yes |
| a later review found it Not kept | the latest-verdict rule | yes |

**Decisions it carries** (for the spec, with my lean):

1. **Tests over time.** The record cannot say which test guards which promise: a TESTS- record holds
   one run command, the repository's test paths and a result per hunk, with no test attributed to a
   hunk. Options: (a) **re-check on demand**, re-running the change's own undo sweep at HEAD where its
   hunks still apply and saying "cannot re-check" where they do not; (b) add test attribution to new
   TESTS- records; (c) leave tests out of the time signal. **Lean: (a)**, because it reuses the C11
   sweep and records nothing new.
2. **Granularity.** The area belongs to a change (a spec folder), not to one promise, so "code
   changed after proof" fires for every promise of that change together. Options: accept that
   honestly and name the touching commit, or let promise slices narrow the area. **Lean:** change
   level for P8, because slices already narrow what a change claims.
3. **Which area.** `scope.paths` can change over time. **Lean:** use the area as it stood at the
   proving commit, and say so in the output.

**Why first:** it is the north star's own sentence made into a command. It moves Proofbound from
something you run on a PR to something that tells you, any day, which of your product's promises the
code still keeps. Both later candidates also need its signal: a ratchet that cannot see a broken
promise grants autonomy blindly, and a precedent only counts if the promise it decided still holds.
**Follow-on, not P8:** production signals ("reality is the final verifier"). The GitHub connector
records deployments but no status or outcome, so that first needs deployment statuses ingested.

### B. The trust ratchet: agents earn their area

The agent track record stops being counts only. An agent's area and its permissions (how wide an
area it may claim, whether its reviews may be lighter) are granted from its record and pulled back
mechanically when one of its promises breaks. This needs A's signal. **Decision it carries:**
reversing the agent-track-record spec's explicit "not a score or a ranking" (its §3). That needs a VD,
and the owner should make it with A's data in hand.

### C. The precedent ledger: the same question is never asked twice

Generalize what clarity carry-forward (CLI-INV-111) already does for ambiguity rulings to the other
review decisions. When a review meets an out-of-area path, an untested part or a waiver pattern that
was decided before, the review bench shows the earlier decision, its reason, its reviewer, and
whether that promise is still kept (A again). `proofbound report precedents` lists them.
**Decision it carries:** whether a precedent only informs the reviewer or can also decide on its
own. The vision says binding; Law 9 says a non-author still accepts.

### D. Behavior locks you can run (vision step 2 / 2b)

Bring the P7 lock and the regeneration gate onto the CLI for a real dependency upgrade. This is the
"safest, most demonstrable wedge" from the old order. Ranked last: it does not touch the warranty
users already have, and the lock machinery is built for this repository's replay, not for a tenant's
code.

## 4. Recommendation

**P8 = A, living promises**, with B and C named as P9 and P10 in that order, each re-decided when
its time comes. A is first because it is the north star's sentence made runnable, and because B and
C are both only honest once A's signal exists.

Once the owner picks:
1. a VD records the choice and amends the build order (`/proofbound-decide`). vision-100x §7: "The
   100x direction is allowed to invalidate 10x decisions — through a recorded VD";
2. ROADMAP.md gets a P8 section with a mechanical DoD ending in the one command;
3. RELEASE-PLAN.md's R3 table and the product-completion plan get a one-line pointer to the VD, so
   neither keeps reading as current (one home per datum);
4. a spec for A (Law 6), at most two non-author rounds, then a change intent and the build.

None of this is started.

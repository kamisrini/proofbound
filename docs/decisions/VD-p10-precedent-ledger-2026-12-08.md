# VD-p10-precedent-ledger-2026-12-08: P10 is the precedent ledger (informs people; stands in for a rule in the fast lane); the 2028–2030 queue after it

**Status:** Accepted
**Date:** 2026-12-08

**Context:** `VD-p8-living-promises-2026-12-07` sequenced P8 living promises, then P9 the earned
review fast lane (`VD-p9-fast-lane-2026-12-07`), then P10 the precedent ledger, each re-decided when
reached. P8 and P9 are built. The phase review
([P8-vision-review-2026-12-07.md](../plans/P8-vision-review-2026-12-07.md) §3.C) described P10 as
generalizing clarity carry-forward (CLI-INV-111: a promise ruled clear is not asked again) to the
other review decisions:
- a line outside the change's area;
- a part the tests do not catch;
- a waiver pattern.

The phase review left one decision open: can a precedent decide on its own, or only inform? The
vision says precedents bind; Law 9 says a non-author still accepts. The owner also asked which
2028–2030 problems should follow P10 (standing rule: target the problems expected in 2028–2030, not
today's).

**Decision:** The owner approved both on 2026-12-08 ("option A" and "record them in roadmap, go ahead
with p10").

1. **P10 = the precedent ledger, Option A.**
   - A precedent is a person's signed decision on a review question: what was decided, why, by whom,
     on which change. Proofbound records it and matches it to later questions of the same kind.
   - **On the review bench a precedent informs.** It is shown beside the question with its reason,
     reviewer and whether its promise still holds (P8), and it is never pre-selected. The person
     still decides.
   - **In the fast lane a precedent may stand in for the rule it answered.** An out-of-area line or an
     uncaught part that matches a live precedent set by a person no longer makes the change
     ineligible. The independent verifier still reviews and seals, and the author never does, so Law
     9 holds. This is how the P9 lane widens with use: the trust ratchet.
   - A precedent stops counting when the promise it was decided on is broken, when a person revokes
     it, or when it expires.
   - `proofbound report precedents` lists every precedent.
   - Rejected: Option B (inform only), because every repeat still needs a person, which does little
     for 2028 volume. Rejected: Option C (binding without a reviewer), because nobody independent
     reads the new change, which breaks Law 9.
2. **After P10, in this order, each re-decided when reached** (recorded in [ROADMAP.md](../../ROADMAP.md)):
   1. **Production truth:** promises checked against what happens after deployment. Deployment
      outcomes and incidents mark promises broken and close the responsible agent's lane ("reality is
      the final verifier").
   2. **Model-change awareness:** each change and review records the model behind it. A model change
      resets or flags the agent's or verifier's earned lane.
   3. **Behavior locks you can run:** the P7 lock and the regeneration gate on the CLI, for agents
      that rewrite whole modules (vision steps 2/2b).
   4. **Regulatory evidence pack:** warranties and bundles mapped to what the EU Cyber Resilience Act
      (fully applicable 2027) and the AI Act's high-risk obligations ask for.
   5. **Grow on top of those:** the decision router (which person gets which question across an agent
      fleet; conflicting agents on one promise), and measured verifier calibration (each verifier's
      accuracy from spot checks, replacing P9's family rule with a measured one).

**Consequences:** Repeat questions stop costing a person's attention, and the fast lane widens only
where a person has already decided, so autonomy grows from people's decisions rather than from a
score. The cost: a wrongly broad precedent can admit many changes into the fast lane before anyone
notices. Matching must be narrow and explained, and every precedent must be listable and revocable,
and it dies with its promise. The queue gives up behavior locks as the immediate next step (they move
behind production truth and model-change awareness), because the warranty users have today benefits
more from reality and model drift.

**Revisit when:** a precedent admits a fast-lane change that a person or spot check later overturns;
or precedent matching proves too coarse or too narrow on a real repository; or a regulation's dates
or scope move enough to change the queue's order.

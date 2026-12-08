# VD-p8-living-promises-2026-12-07: P8 is living promises; releases are increments toward the long-term plan

**Status:** Accepted
**Date:** 2026-12-07

**Context:** `VD-vertical-mvp-first-ai3dhn` froze the organs (vision build-order steps 2b, 3, 4 and
the verifier marketplace) while one vertical path was made usable. That path shipped as v0.3.2 and
was walked on a real repository (ScentBid). On 2026-12-07 the owner moved focus back to the
long-term vision. A phase review ([P8-vision-review-2026-12-07.md](../plans/P8-vision-review-2026-12-07.md),
fact-checked once by a non-author) found two things. First, v0.3.2 grew a per-change seed of every
organ. Second, every promise signal watches the *spec* after the merge, never the *code*: a promise
stays PROVEN while later commits rewrite, revert or overwrite the code that proved it. The forcing
question: what is P8, and how do the incremental releases relate to the long-term plan?

**Decision:** The owner approved it on 2026-12-07 ("okay, update roadmap"):
1. **The releases are not a diversion from the long-term plan.** Each release (R1, R2, the R3
   slices, v0.3.2) is an increment toward the vision-2028 build order and the vision-100x north
   star. What real use taught us adjusts the order and the shape of the next step, never the
   destination. [ROADMAP.md](../../ROADMAP.md) holds the single position table against the long-term
   plan. Every phase review updates it.
2. **P8 = living promises.** The Promise map's own rule gains code-side time:
   - a PROVEN promise whose change's area was touched by a later commit that did not claim it;
   - a PROVEN promise whose proving change was reverted or overwritten.
   Each shows with the commit that caused it, in the same state vocabulary (Law 2).
   `proofbound report promises` prints the map as text and JSON. That command is P8's payoff
   (Law 11). Its spec decides tests over time, granularity and which area applies; the review doc
   §3.A records the leans.
3. **Next in line, each re-decided when reached:** P9 the trust ratchet (agents earn their area from
   their record, which reverses the track record's "not a score" rule and needs its own VD), then
   P10 the precedent ledger (clarity carry-forward, CLI-INV-111, generalized to area, test and
   waiver decisions). Runnable behavior locks (step 2 / 2b) follow them.
4. The organ freeze in `VD-vertical-mvp-first-ai3dhn` is lifted for P8 only. Every other organ
   item stays where RELEASE-PLAN.md puts it until a phase picks it.

**Consequences:** P8 makes the warranty a statement about the present, not only about the merge,
and it produces the signal P9 and P10 need. Given up: P8 stays inside the repository. Production
signals wait, because the GitHub connector records deployments without status or outcome. Behavior
locks and the twin product wait behind P8 to P10. P8 also lands before the commercial step in
`VD-vertical-mvp-first-ai3dhn` has reported back from outside users, so its value is judged on the
owner's own repositories first.

**Amended 2026-12-07 (P8 spec draft 2):** decision 2 is refined by the spec's non-author review.
The code watched is the files the proving change actually changed, not its `scope.paths` area. The
signal is a field beside the state ("PROVEN, code changed since"), not a new state, so the state
vocabulary stays exactly as it is. Detail: [p8-living-promises-spec.md](../plans/p8-living-promises-spec.md).

**Amended 2026-12-07:** P9 is the **earned review fast lane**, the client-facing form of the trust
ratchet, approved in principle by the owner the same day ("okay, but human still needs visibility to
these on review bench, with option to override"). It targets the 2028 problem of change volume far beyond human review capacity. Published research
(review as today's top delivery bottleneck; agents reviewing their own code; reward hacking of coding
tests) counts only as early evidence of that problem. Owner, 2026-12-07: "we are targeting expected
problems in 2028 and 2030 not current issues". An independent verifier agent may sign the review
of a low-risk change. It runs in CI with its own declared key and is never the author agent. Every
fast-lane verdict is visible on the Review bench, and a person can override it. This changes the rule
in `VD-agent-reviewer-on-by-default-d6238a` that an agent's review never counts, but only for
qualifying changes and only once the P9 spec is accepted. Until then that rule stands unchanged.
Detail: ROADMAP.md "P9".

**Revisit when:** the P8 spec finds that code-side signals cannot be derived honestly from the
record (for example, revert detection proves unreliable), or the first outside users ask for
something that outranks it.

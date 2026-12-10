# VD-p13-runnable-behavior-locks-2026-12-10: P13 is runnable behavior locks (Proofbound runs the lock and judges rewrites; the client's own agents do the rewriting; no model call in Proofbound's tests or runtime)

**Status:** Accepted
**Date:** 2026-12-10

**Context:** `VD-p10-precedent-ledger-2026-12-08` put **behavior locks you can run** (vision-2028 build
order 2 and 2b) third in the 2028–2030 queue, after production truth (P11) and model-change awareness
(P12), both built 2026-12-09.

The 2028 problem: agents rewrite whole modules overnight, for dependency upgrades, language migrations
and performance work. A per-line review cannot keep up with a rewrite of thousands of lines. The
vision's answer is the **behavior lock**: what the software must keep doing, pinned in a form a
machine runs. Code may be rewritten freely between locks. A rewrite is accepted only if the lock still
passes. An intended behavior change is a reviewed change to the lock, not to the code.

What exists today:
- **The P7 lock** runs only inside this repository's own replay (`kernel/internal/twin`, see
  [the P7 plan](../plans/P7-behavior-locks-regeneration-plan-draft1.md)). No user can make or run one.
- **The per-change detector-power floor** ships to users. For each claimed commit, the reviewer's
  record must show the declared tests pass, fail when the whole change is undone, and fail when each
  hunk is undone (`kernel/internal/cli/tests.go`). This is a mechanical mutant generator that needs
  no model.
- **No rebuilder.** Nothing in Proofbound produces code.

The forcing question: **who produces the rewrites, and who pays for the model tokens?** Proofbound is
built and run by one person on a budget. A rebuilder that calls a model would cost tokens on every
test run and on every client rebuild.

**Decision:** On 2026-12-10 the owner chose the recommended option A ("go with recommendation"):

1. **Proofbound runs the lock and judges the rewrite; it never writes code.** The CLI lets a person
   make a lock for an area of the repository and run it. When any agent rewrites code under a lock,
   Proofbound says two things: whether the rewrite passes the lock, and whether the lock is strong
   enough for that answer to be trusted (detector power, built on the existing hunk-undo floor). A
   rewrite under a lock too weak to trust is never a pass.
2. **The client's agents produce rewrites and pay for their own tokens.** Proofbound works with
   whatever agent the client uses and calls none.
3. **No model call in Proofbound's tests or runtime.** Tests use committed fixtures: correct
   rewrites that must pass, broken ones that must fail, and mechanical mutants (hunk undo and the
   like). The payoff demo uses a rewrite written by hand or recorded once and committed. A test that
   needs a live model is a defect in that test.
4. **A behavior change is a change to the lock.** A lock is a person-committed file, as P11's outcome
   policy and P12's family map are, and a lock change committed by an agent is ignored. A rewrite
   that changes behavior fails until a person changes the lock.

Rejected:
- **B, regeneration on the client's own key** (`proofbound regenerate` calling a configured agent).
  It is not rejected for good, only deferred. It is more code and support across many agents, and it
  is worth building only if clients ask for it once A ships. It remains vision 2b's repair loop.
- **C, regeneration on Proofbound's own model.** Token cost grows with every client and every rebuild.
  That is wrong for a one-person business, and it also makes Proofbound the author of code it then
  judges (Law 9).

The spec decides the rest, with at most two non-author rounds:
- what a lock contains for an ordinary repository (lean: the declared test command plus recorded
  outputs for named inputs, compared exactly);
- how detector power is measured for a whole lock rather than one change;
- how the lock shows in `check`, the warranty and the Review bench.

Then comes one code round with HIGH and MED findings fixed, then a payoff script.

**Consequences:** Clients get the vision's "code between locks" guarantee for rewrites done by any
agent, and Proofbound stays an independent judge that never wrote the code it judges. Running costs
stay flat: Proofbound spends no tokens at test time or run time.

The accepted costs:
- Proofbound offers no "fix it for me" button. A client whose rewrite fails must get the fix from
  their own agent.
- Lock strength is only as good as the mechanical mutants. Hunk undo can miss subtle bugs, as the
  existing floor already states, so detector power is a lower bound, not a guarantee.
- Clients must write and maintain locks. That is adoption friction, and it is the point: the lock is
  where the precision lives.

**Revisit when:** clients ask for Proofbound to drive the rebuild (then build option B on their own
key); or mechanical mutants prove too weak to tell strong locks from weak ones on a real repository;
or an agent platform ships a standard rebuild interface that Proofbound could call without per-agent
support.

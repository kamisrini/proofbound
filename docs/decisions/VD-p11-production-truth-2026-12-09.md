# VD-p11-production-truth-2026-12-09: P11 is production truth (signed outcome records in the repository; a person attributes; an attributed outcome breaks the promise and closes the agent's lane)

**Status:** Accepted
**Date:** 2026-12-09

**Context:** `VD-p10-precedent-ledger-2026-12-08` put **production truth** first in the 2028–2030
queue: promises checked against what happens after deployment, so a deployment outcome or an incident
marks a promise broken and closes the responsible agent's lane ("reality is the final verifier",
vision-2028 "'Done' is not a terminal state"). The 2028 problem: agent fleets ship continuously, and
a warranty that only speaks about review and tests never hears that its code took production down.
P8 watches the code after the merge; nothing yet watches the running system.

What exists today:
- Everything users run (promise states, P8's "PROVEN, code changed since", P9 lanes, P10 precedents)
  is **computed from the repository, never stored**, and the warranty verifies offline.
- The kernel's GitHub connector (P3) already ingests `github.deployment` events, but without their
  success or failure status, and the CLI does not read the kernel store.

Three forcing questions:
1. Where do deployment and incident signals come from?
2. What may an outcome close?
3. How does a person override it?

**Decision:** The owner approved the recommended option on all three questions on 2026-12-09
("approved"): **1A, 2A, and 3 as written**. The rejected options stay below with their reasons.

### 1. Where signals come from

- **A (chosen): signed outcome records committed to the repository.**
  - A new `proofbound record outcome` writes `.proofbound/outcomes/OC-*.json` plus a `.sig`.
  - An outcome is one of `deployed`, `deploy_failed`, `rolled_back` or `incident`. It names the
    environment, the deployed commit and the time. An incident may also name a commit or a promise.
  - It is signed by one of two keys:
    - a declared **`ops-` key** used by a protected CI job;
    - a person's key.
  - The first adapter is a sample GitHub Actions workflow on the `deployment_status` event that calls
    `record outcome`, so GitHub deployments work out of the box.
  - Any other deployment system or incident tool (Argo, PagerDuty, a person at a terminal) calls the
    same command.
  - Why: it keeps the rule that everything is computed from the repository and verifies offline. It
    reuses P9's custody model (a protected job with a declared key). It is not tied to one vendor.
  - The cost: someone must add the workflow step, and an outcome counts only once its record is
    committed.
- **B: the CLI queries the GitHub Deployments API when it runs.** No setup for GitHub users. But
  answers depend on the network and a token, they cannot be reproduced later, the offline warranty
  verifier cannot see them, and other systems are left out.
- **C: the kernel connector feeds the kernel store.** The ingestion half exists. But users run the
  CLI, not the kernel, so this rebuilds the bridge P6 never finished.

### 2. What an outcome may close

- **A (chosen): the machine narrows, a person attributes, and the attribution breaks.**
  - **Narrowing.** A `deploy_failed`, `rolled_back` or `incident` outcome at commit `D` makes every
    claiming change between the last `deployed` commit in that environment and `D` a **production
    suspect**. This is a signal beside the state, like P8's: **PROVEN, suspect in production**.
  - **Pausing.** Suspects **pause** the lanes of their agents. This reuses P9's existing "paused"
    state: the lane earns no new fast-lane seals until a person looks. Pausing never closes a lane.
  - **Attribution.** A person's signed attribution (`record outcome --attribute <OC> --commit <sha>`)
    names the responsible change. It sets that change's promises to **NOT KEPT (production)**. The
    states do not change: NOT KEPT already exists, and this adds a reason.
  - **What attribution closes.** It is P9 closing event 6, and it closes the author agent's lane. A
    P10 precedent decided on that promise dies through P10's existing rule.
  - **Automatic attribution.** An outcome record that itself names the commit is attributed without a
    person when two things hold: it is signed by a person's key, or by an `ops-` key whose policy
    allows it, **and** the suspect range holds exactly that one claiming change.
- **B: automatic.** Every change in the failed range becomes NOT KEPT and every author lane closes.
  This is reality as the verifier with no person in the loop. But one bad deploy of a 2028-sized
  batch would break dozens of promises and close every lane in the fleet for one culprit. The blast
  radius grows with the batch size.
- **C: inform only.** Outcomes show as suspects, and nothing breaks or closes. This is safe, but it
  fails the north star, because a promise production broke still reads PROVEN.

### 3. How a person overrides

- **Chosen:** overrides work in both directions, are signed by a counting person key, and are
  shown on the Review bench and the Now page.
- A person may **dismiss** a suspect ("not this change", with a reason). That releases the pause for
  that change.
- A person may **withdraw** an attribution, with a reason. The promise returns to its prior state,
  and closing event 6 is voided as if it had never happened. Lanes are computed, not stored, so this
  is exact.
- A person may **re-attribute** to another change.
- Never allowed:
  - the author agent overriding an outcome against its own change (Law 9);
  - an `ops-` key overriding anything. It records outcomes; it never judges them.
- Every override stays in history, and `proofbound report outcomes [--json]` lists outcomes, suspects,
  attributions and overrides.

### Payoff (Law 11): the one command the owner runs

`docs/releases/p11/demo-production-truth.sh`, on a real repository, with a stub deployment status
and no network:
1. An agent's lane is open and its promise is PROVEN.
2. A `deployed` record, then the agent's next change, then a `deploy_failed` record.
3. `report promises` shows **PROVEN, suspect in production**, and the lane is paused.
4. A person attributes the outcome. The promise reads NOT KEPT (production), the lane is closed, and
   a precedent on that promise is dead.
5. The person withdraws the attribution, and everything returns.

Then a spec with at most two non-author rounds, one code round, and HIGH/MED findings fixed.

**Amended 2026-12-09 (owner: "go with recommendation", after spec round 1):** records stay on the
**default branch**, as 1A says, rather than on a separate branch. A separate branch was considered and
rejected: a PR check that skips fetching it fails open, anyone with push rights can rewrite it to erase
an attribution, and lanes and precedents would read data pinned to no commit. The deploy job commits its
record directly, under a branch-protection bypass held only by its bot, with the `ops-` key as an
environment secret limited to the default branch. People commit attributions, dismissals and
withdrawals like any change. The details the spec settles: records are `.proofbound/outcomes/*.json`
with an embedded signature (not a `.sig` file); an outcome may name a `blame` commit and promises; a
person may also dismiss a whole outcome as "not a code cause". The commands are `proofbound record outcome`, `record attribution <OC> --to <sha>`, `record dismissal` and `record withdrawal`; 2A's `record outcome --attribute` shape is superseded by them. The policy also lists the `deployers` whose GitHub deployments are recorded. The spec is
`docs/plans/p11-production-truth-spec.md`.

**Consequences:** Reality enters the warranty through the same
model as every other trust input: signed, in the repository, recomputable and verifiable offline.
The fast lane gains its strongest closing signal. Production failures stop being invisible to the
record.

The accepted costs:
- A person stays in the attribution loop for multi-change deploys, so this is not yet fully
  autonomous.
- Repositories must wire a workflow step before any outcome exists.
- Outcome records add commits to the repository.
- The "last good deploy" range is coarse when deploys are rare.
- We give up live API reads (option 1B) and full automation (option 2B) for now.

**Revisit when:** attribution by a person becomes the bottleneck on a real repository (more than a
handful of suspects a week), which argues for narrower automatic attribution (per-change canaries,
feature flags or trace data); or outcome commits prove too noisy and records should move to a
dedicated ref; or model-change awareness (the next queue item) needs outcomes tied to the model behind
a change.

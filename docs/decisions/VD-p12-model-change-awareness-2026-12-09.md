# VD-p12-model-change-awareness-2026-12-09: P12 is model-change awareness (a new version flags the lane with probation; a new family or an unknown model resets it; the repository declares families; a signed declaration now, provider attestation later)

**Status:** Accepted
**Date:** 2026-12-09

**Context:** `VD-p10-precedent-ledger-2026-12-08` put **model-change awareness** second in the
2028–2030 queue, after production truth (P11, built 2026-12-09). The 2028 problem: P9's fast lane
trusts an agent because of a track record ("two changes reviewed and kept"), but that record was earned
by one model. In 2028–2030, models update roughly monthly, often silently behind the same name.
Routers also pick a model per request, and fleets mix several families. vision-2028 names "generator
identity (model family, weights digest, prompt lineage)" as a link in the trust chain. Its
anti-monoculture rule says two verifiers of one lineage count as one.

What exists today:
- A fast-lane seal (FL record) already carries the verifier's model and family. The fast-lane check
  refuses a seal whose model is not of the verifier's family, using a built-in table of three vendor
  families (`modelFamilies` in `kernel/internal/cli/fastlane.go`: anthropic, openai, google).
- Nothing ties an agent's lane to the model that earned it, and nothing notices a switch.

Three forcing questions:
1. On a model change, is the earned lane reset or flagged?
2. What counts as a model change?
3. Where does the model information come from, and how far is it trusted?

**Decision:** On 2026-12-09 the owner approved the recommendation on all three questions as written
("approved"), after asking for them in plain terms.

### 1. Reset or flag: by the size of the change and the role

| Change | Agent (`ag-`) | Verifier (`fl-`) |
|---|---|---|
| Same family, new version | **Flag + probation**: the lane stays open, and its next 2 changes are always spot-checked | **Flag + probation**, plus a higher spot-check rate until probation ends |
| New family | **Reset**: the lane is earned again on the new model | **Reset**, and its independence from the agent's family is judged again |
| Unknown (missing, unparseable, or an alias such as `latest` or `auto`) | **Reset**, as a new family | **Reset** |

- A track record is evidence about a lineage, so a new family starts again.
- A new version keeps the lane under probation. At monthly releases, a reset on every version would mean
  no lane stays earned, and verification must grow sublinearly with volume.
- A verifier is held stricter, because its family matters twice: for its own accuracy, and for its
  independence from the agent it checks.
- The probation numbers are fixed for now. The later measured-calibration item replaces them with
  escape rates measured per model version.
- Rejected: **always reset.** It is simplest, but at monthly releases it makes the fast lane dead weight
  by 2028.
- Rejected: **always flag.** It lets a different author inherit a track record.

### 2. What counts as a model change: family, version, unknown

- Each model ID is normalized to a **family** (a vendor lineage: anthropic, openai, google, …) and a
  **version** (the exact ID).
  - The same exact ID is no change.
  - The same family with a different ID is a version change.
  - A different family is a family change.
  - An ID that does not normalize is unknown.
- **The repository declares the families, not Proofbound.** A person-committed file maps model IDs to
  families. It is ignored when committed by an agent, as P11's outcome policy is. The built-in table
  stays as the default, and the repository's map extends or overrides it. Proofbound never ships a
  model catalog it must keep current.
- **Each agent key is bound to its declared family** in a person's commit. A switch to another family
  is then a person's visible act, never a silent one.
- **Prompt and configuration lineage** (a digest of the system prompt or tool set) is recorded when it
  is offered, but is never gated on in P12. Calibration decides later whether it matters.

### 3. Where the information comes from: a signed declaration now, provider attestation later

- **Now:** the agent's harness writes a `Model:` trailer in its commit, which the `ag-` key already
  signs. Fast-lane seals keep their existing model fields.
  - A missing or unparseable model is **unknown**, which means a reset. Silence never keeps a lane
    (no PASS by absence).
  - A signature proves who said it, not that it is true. Two things contain a lie. First, the family is
    bound to the key by a person, so a lie has to be deliberate and ongoing. Second, spot-checks and
    P11's production truth judge what the code actually did.
- **Later:** the record has an optional provider-attestation field from the start, for signed provider
  metadata such as a weights digest. It is verified when present, and the model is shown as
  **attested** or **declared**. It is never required until providers ship attestations.
- Rejected: **behavioral fingerprinting** (inferring the model from its output). It is speculative
  and easy to defeat, and spot-checks plus production truth already catch the consequences.

Then comes a spec with at most two non-author rounds, then one code round with HIGH and MED findings
fixed, then a payoff script.

**Amended 2026-12-09 (owner: "go with recommendations", after spec round 1):** the model
requirement starts at an explicit opt-in. A person sets `"model_required": true` in the fast-lane
policy, and P12's lane rules apply only to commits landing after the first person's policy version
that sets it. Earlier commits read "before declarations": they never close a lane, so every seal,
precedent use and warranty made before P12 keeps counting. Without this, the "missing model resets
the lane" rule would have voided all existing history. `proofbound init` writes new policies with it
on; an existing repository opts in with one commit. The spec is
`docs/plans/p12-model-change-awareness-spec.md`.

**Consequences:** The fast lane's trust becomes trust in a specific author, not in a name. A silent
upgrade becomes visible: probation for a new version, a new start for a new family. Warranties can
say which model wrote and which model checked each change.

The accepted costs:
- Agent harnesses must write a `Model:` trailer. Until they do, every agent change is "unknown" and
  no lane is earned. This is deliberate, but it is adoption friction.
- Each repository maintains its family map when a new family appears.
- A declaration can be false. P12 bounds the damage rather than preventing it.
- Fixed probation numbers are a guess until calibration measures them.
- Prompt lineage is recorded but not acted on.

**Revisit when:** model providers ship signed response attestations (make attested the norm and
consider requiring it); or the measured-calibration item can set probation per model version; or
probation proves too costly on a real repository (more than a handful of probation spot-checks a
week); or prompt or configuration changes show measurable escape-rate effects (gate on them).

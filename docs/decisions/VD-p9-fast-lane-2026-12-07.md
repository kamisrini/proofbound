# VD-p9-fast-lane-2026-12-07: P9 is the earned review fast lane; three trust rules change

**Status:** Accepted
**Date:** 2026-12-07

**Context:** `VD-p8-living-promises-2026-12-07` put P9 next: the earned review fast lane, approved by
the owner on 2026-12-07 ("okay, approved these 2. lets go") with one condition: "human still needs
visibility to these on review bench, with option to override." The 2028 problem it targets is
review volume. Agents write more changes than people can review, so a person's review becomes the
bottleneck or a rubber stamp. P9 spec draft 1 (docs/plans/p9-fast-lane-spec.md) had a non-author
round 1 review, which returned NEEDS_WORK. Three of its HIGH findings were trust decisions only the
owner could make: who holds the verifier's key, how an agent is identified, and what a lane covers.
The fast lane also contradicts three standing rules. The forcing question: which rules change, and
how far?

**Decision:** The owner answered on 2026-12-07 (all three were the recommended options):
1. **Key custody: a protected CI job.** The verifier's signing key exists only as a protected CI
   secret. The workflow that uses the key always runs from the main branch, never from the change's
   own branch. A change that touches any CI workflow is never fast-lane eligible. The fast-lane
   record names the CI run. Residual risk, accepted: a repository admin can read or replace the
   secret.
2. **Agent identity: agents sign commits.** Each agent has a key declared on main with its model
   family. A commit counts as an agent's only when that agent's declared key signs it. Unsigned or
   undeclared agent work, and tool-only names that do not identify a model, are never eligible.
3. **Lane scope: per agent, repo-wide.** An agent earns one lane for the whole repository, not one
   per area. The ROADMAP P9 Definition of Done is amended to match.

Three standing rules change, and only for changes the fast lane admits:
- **`VD-agent-reviewer-on-by-default-d6238a` item 6** ("the agent never decides, seals, signs or
  counts as the reviewer"). A *verifier* agent may now seal an ACCEPTABLE verdict, under the P9 spec's
  eligibility rules. It never seals NEEDS_WORK, and it is never the agent that wrote the change. A
  person's verdict always outranks a fast-lane verdict. Outside the fast lane, item 6 stands
  unchanged.
- **The agent track record's "counts, not a score" rule** (agent-track-record-spec.md §3). The
  record now has a consequence: consecutive kept reviews open a lane, and one bad outcome closes it.
  The lane rule is still facts (counts and events), never a rate, grade or risk score.
- **The ROADMAP P9 wording "earned that area"** becomes "earned a lane, per agent, repo-wide".

The owner's condition is binding. Every fast-lane review is shown on the review bench as "Fast lane"
with an override. A configured share of fast-lane reviews goes to people as spot checks. Every
warranty names each review's kind.

**Consequences:** Low-risk agent changes no longer wait for a person, which is the payoff the 2028
volume problem needs. The cost: Proofbound now trusts an agent's verdict on some changes. The
defences against that are independence (a different model family), trust inputs pinned to a
person's version, spot checks, P8's broken-promise signal closing lanes, and a person's override.
Signing every agent commit and running a protected CI job is setup work an adopter must do before
the lane exists. Without them nothing changes. We gave up area-scoped lanes, which would be finer
but would take longer to earn and be harder to read.

**Revisit when:** a fast-lane verdict is overturned by a person or a spot check on a change that
later caused a defect; or an adopter cannot run a protected CI job; or the spot-check share shows
fast-lane verdicts disagreeing with people's more than the policy allows.

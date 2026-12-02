# VD-business-acceptance-signoff-z4n8rr: The spec owner accepts a change in a sign-off of their own

**Status:** Accepted
**Date:** 2026-12-02
**Context:** The Review bench asks two questions, both written for someone who reads code: "Does the
code keep this promise?" (Kept / Not kept / Inconclusive, with the diff as the only evidence) and "Are
the words clear enough to verify?" about the spec owner's own sentences. The person who wrote the
promises is often not technical (a product or business owner), and today they have no way to say
whether what was built is what they asked for; the independence rule (CLI-INV-20, CLI-INV-42) keeps
them off the technical review, rightly, since that review also judges their own wording. Found
walking ScentBid PR 2 (R2-F16). The forcing question: how does a person who cannot read code take part
in the warranty without signing a judgment they cannot make?

**Decision:** Two roles, two sign-offs (option B).
1. The **technical review** is unchanged: an independent reviewer on the Review bench decides whether
   the code keeps each claimed promise, and `check`/the gate require it as today
   (VD-warranted-needs-signed-reviews-m2oz8o).
2. **Business acceptance** is a separate signed record by a spec owner of the change, made on an
   **Acceptance** page with no diff. Per claimed promise the decision is **Accepted / Not what I meant
   / Can't tell**; "Not what I meant" asks for a reworded promise or a fix, never silently passes.
   Acceptance never replaces the technical review and the spec owner still cannot be its reviewer.
3. The Acceptance page shows only evidence the writing agent did not author: tests Proofbound ran,
   linked to promise IDs, with pass/fail; screenshots or a preview link from a real run; and the
   agent reviewer's plain-language note, marked as AI and coming from the reviewer, never the author.
   Clarity questions reach the spec owner only where a reviewer flagged a sentence.
4. Each repository configures acceptance per spec: off (the default, today's behaviour), optional
   (shown on the warranty when present), or required (the change is not WARRANTED without it).
   A warranty names both: reviewed by X, accepted by Y.
5. Built before the 2026-12-06 launch, in v0.3.2 (owner, 2026-12-02: "we will this before
   launch"), spec first: it adds a record kind that the gate, `check` and warranty export/verify must
   read (`DEF-BUSINESS-ACCEPTANCE-001`).

Rejected: **A**, a plain-language toggle on the same bench (a non-coder would click "Kept", a technical
judgment, on evidence they cannot weigh, and the warranty would claim more than was checked); **C**,
the spec owner signing on the writing agent's own description of its work (the author grading itself
by proxy, Build Law 9).

**Consequences:** Easy: each person decides only what they can judge, and the warranty says who
checked what; the agent reviewer (on by default, R2-F15) becomes the plain-language translator. Hard:
a new signed record kind, a spec-owner key, a second page, and a configuration rule the gate must
honour; tests must be linked to promise IDs for the page to have its strongest evidence. Accepted
cost: a new record kind touching the gate and warranty enters the release four days before launch.

**Amended 2026-12-02** (spec review, `docs/plans/business-acceptance-spec.md`): point 3's evidence is
the signed technical verdict, the separate AI session's note and the tests' signed result, which the
writing agent did not author, **plus** the change's own test lines naming each promise, shown clearly
labelled as written with the change by its author or coding agent (they are the agent's work, so they
are never presented as independent). Screenshots, a preview and clarity questions routed to the owner
are later (`DEF-BUSINESS-ACCEPTANCE-LATER-001`). Built in v0.3.2 (CLI-INV-116..120).

**Revisit when:** the build starts (spec first, Law 6), or a user reports that required acceptance
blocks releases a spec owner cannot attend to, or the evidence available without code (tests linked
to promises, screenshots) proves too thin for a non-coder to decide.

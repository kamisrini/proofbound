# VD-see-it-yourself-vqbw6s: People check a change by seeing it work, and the spec owner's check is a signed part of their acceptance, never a QE test plan

**Status:** Accepted
**Date:** 2026-12-05

**Context:** Walking ScentBid's PR 2 on the Review bench, the owner asked for a "QE" box under each
agent block: manual test steps (Do → Expect) to check a promise in the running app
(`DEF-BENCH-QE-STEPS-001`). A QE checklist is exactly the activity `vision-2028.md` says becomes
redundant ("testing becomes 100% redundant as a human activity … no test plans, no QA phase, no UAT
sign-off"), yet its useful core, a person seeing the change work, is what the vision keeps:
"experiential review replaces sign-off" and "human judgment as a scoped, expiring, signed
attestation". The forcing question: how does a person's own look at the running change appear in the
product?

**Decision:**
1. The agent reviewer, in the same run, may suggest for each "does the code keep this promise?"
   question a short **See it yourself** guide: one "Start" line and at most 8 Do → Expect steps in the
   words on screen. It is labelled as the agent's suggestion (AI), comes from the reviewer agent never
   the writing agent, and never counts as a review or a test.
2. The Review bench shows it under the agent's answer; the Acceptance page shows it under the AI note,
   only from the verifying AGENT record of the counted reviewer (as the note, CLI-INV-127).
3. On the Acceptance page the spec owner may mark, per promise, **I saw it work myself**, with an
   optional one-line note of what they did. It is recorded inside their signed acceptance: scoped to
   that commit, that change and those words, and expiring with them (a new newest commit needs a new
   acceptance). It is shown with the acceptance, named as the signer's; it never changes whether the
   change is accepted or warranted.
4. There is no QE role, no test plan, no pass/fail per step and nothing a check counts.

Rejected: a QE box with per-step pass/fail recorded as evidence (a manual test plan by another name,
against the vision); steps written by the writing agent (the author grading its own work); recording
the reviewer's hand check in the technical review (the technical verdict is about the code; seeing it
work is the spec owner's question, "is this what I asked for?").

**Consequences:** A non-coder gets a concrete way to look at what was built, and the record shows
that they looked, signed, without a manual-testing activity to maintain. The cost: the agent's steps can
be wrong (it guesses screens from code), so they are only suggestions; and "I saw it work" is the spec
owner's word, signed, not a reproducible witness: the vision's twin and recorded traversals remain the
long-term answer (`vision-2028.md`: "Sign-off is the recorded traversal — replayable evidence, not an
attested checkbox"; this is the attested checkbox, honestly labelled, until that exists). Every agent
run writes a little more, so it costs a little more and has one more part that can be malformed (a
malformed guide is dropped, never the run).

**Revisit when:** the product can record a replayable traversal of the running app (a witness), which
should replace the spec owner's signed word; or spec owners report the steps mislead more than help.

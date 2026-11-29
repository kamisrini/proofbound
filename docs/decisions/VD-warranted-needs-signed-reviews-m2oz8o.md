# VD-warranted-needs-signed-reviews-m2oz8o: The check counts a review only when it is signed by a key declared at the base

**Status:** Accepted
**Date:** 2026-11-29
**Context:** `proofbound check` (and the GitHub Action) counted a review without checking any
signature. The readiness gate counts the obligation verdicts and requirement reviews in the record,
and the reviews connector treats independence as "declared, not authenticated"
(`kernel/internal/connector/reviews/SPEC.md`). `review seal` without a key writes unsigned records
that pass, and only a warranty checked later says UNREVIEWED (mvp-3 option A). So anyone with push
access could commit review records naming another person and the pull request read WARRANTED. The open
deferral `DEF-KEY-ADDED-IN-RANGE-001` (a key added inside the pull request counts) is a narrower case
of the same gap. Found 2026-11-29 while planning that deferral. The owner chose among requiring signed
reviews, fixing only the deferral, or documenting the gap.
**Decision:** A claiming commit is PASS in `check` only when, besides today's gate, every obligation
verdict (`OV-`) and requirement review (`RR-`) the gate counted for it has a `.sig` at HEAD that
verifies against a key declared for its `declared_reviewer`. That key must be declared **with the same
public key both at the range base and at HEAD**, the rule waivers already follow (CLI-INV-57), so a key
added inside the range never counts. Otherwise the commit is BLOCKED, with the reason `review not
signed by a key declared at the base` and the fix. The same rule applies wherever the product calls a
change reviewed: the audit's C1, the bundle, Issue and the fix-forward FIXFWD record
(VD-needs-work-fix-forward-kkb4sf). Exact rule and tests: a spec before code (Law 6).
**Consequences:** Easy: WARRANTED now means what the site says, an independent person's signed
review, and the deferral closes. Hard: a team must declare reviewers' keys before a pull request
(quick start step 4 already does), a first-ever reviewer's key must be merged before their first review
counts, and unsigned reviews sealed earlier stop counting until re-sealed. Given up: mvp-3's "unsigned
review passes, the warranty says UNREVIEWED" path for the check.
**Revisit when:** pilots find the "key merged first" step blocks a new reviewer's first review (then
consider a key endorsed by an already-declared key), or reviews move to a hosted identity.

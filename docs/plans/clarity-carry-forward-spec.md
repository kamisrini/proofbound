# A spec's clarity is reviewed once per revision, not on every pull request

Spec for finding R2-F12 (`notes/journal/2026-12-01.md`): ScentBid PR 2, a slice claiming 2 promises,
was asked 35 clarity questions ("Are the words clear enough to verify?"), one for every promise of
the spec, and every later slice of the same unchanged spec would be asked the same 35 again. Owner,
2026-12-02: every walkthrough finding is built before the 2026-12-06 launch. Invariant CLI-INV-111.

## 1. What already holds

- A requirement review (RR) is about a requirement **revision** (its id and digest), never a commit;
  its record must answer every obligation of that revision (R-INV-12, `reduceRequirementReview`).
- The gate and `check` (CLI-INV-98) need, for each target obligation of a commit, one VERIFIABLE RR
  row that counts: the record at HEAD with its digest, its `.sig` verifying under the reviewer's key
  declared at the base and at HEAD, by a reviewer independent of the commit (`rowReason`). Any RR of
  that revision counts, whichever commit's review wrote it.

So once a revision's clarity is reviewed and signed, later commits claiming promises of the same
revision already pass that half; asking again only adds questions.

## 2. Rule (CLI-INV-111), revision 2

**Which questions.** A draft for commit X (`review draft`, the Review bench, seal's truth, the agent
reviewer's truth) takes X's target obligations over **every** change intent X binds. For each
requirement revision among them, when every one of X's target obligations in that revision already has
at least one VERIFIABLE RR row that counts (several RRs together may cover them), the draft carries no
requirement review for that revision and lists it under `clarity_reviewed`, with every counting
record's path and reviewer. Otherwise the draft asks the whole revision, as today. An RR has no veto:
a later AMBIGUOUS RR beside a counting VERIFIABLE one does not stop the carry, exactly as `check`
counts it.

**Counts** means what `check` would count (CLI-INV-98 (1) through `rowReason`) plus its history rules
(2) and (3) for the carried record (not deleted, rewritten or reverted in the range), judged:
- from **the base the draft is built from**: the bench's period base; a covering draft's base
  (`unit.Base`); otherwise `review draft --base`, else `draftBase`, else `exportBase(X)`. An earlier
  base is stricter (a key must be declared at it), so the draft never carries a row its own check
  would not count;
- with the roles of X **and, for a review of the whole change (CLI-INV-95), of every covered
  commit** (author, co-authors, agents, verified signer, spec owners): a carried RR must be
  independent of every commit the review covers, as the review's own reviewer must be (CLI-INV-95,
  CLI-INV-42), so a covered commit's author can never supply its only clarity review.

The draft always records the base it was judged from (`draft.Base`, for a one-commit draft too). An
audit or `check` over an older base than the draft's may still block a carried row whose key was
declared after that older base, as it would block X's own RR signed with that key today.

**Seal.** Seal rebuilds the truth at seal time, judging carries from the draft's recorded base (it
must be an ancestor of X, else seal refuses); the bench passes its period base the same way. It refuses a draft that carries a revision the truth
now asks (the carried RR stopped counting: "the earlier clarity review no longer counts; draft
again"). It accepts a draft that asks a revision the truth would carry: a redundant RR is today's
behaviour, so moving HEAD between draft and seal (sealing another commit's review first) never costs
the reviewer their decisions; that RR is rebuilt from the full, uncarried ledger draft, taking only
outcomes and findings from the edited draft. `clarity_reviewed` is taken from the truth, never from
the edited draft.

**Bench.** A review decision names its requirement id and digest as well as its obligation. A
decision for a revision the draft now carries is dropped with a note (the reviewer's other answers
stand); a decision whose requirement is neither asked nor carried, or whose obligation does not match,
is refused ("the page is out of date; reload it"), so a carried revision can never shift another
revision's answers. The page shows, for a
carried revision: `Clarity of <requirement> already reviewed (<record path>, by <reviewer>; …); not
asked again.`; `review draft` prints the same line. The agent reviewer's question keys follow the
draft; an answer made before a carry changed them is dropped as stale (`errAgentStale`), never
misapplied.

**What it gives, plainly.** The requirement revision is the spec file *and* the spec profile, so an
edit to either asks every revision again. A slice benefits only when the earlier RR is committed at
its branch's HEAD and synced: a pull request forked before the earlier one merged is asked as today.

**Rows amended:** CLI-INV-20 (the truth depends on git HEAD for carried revisions; seal's
asymmetric comparison), CLI-INV-95 ("today's one-commit review byte for byte" gains
`clarity_reviewed`), CLI-INV-47 (the bench's carried line and requirement-bound decisions).

## Non-goals
- No record-format change: an RR still answers every obligation of its revision.
- Not scoping a new clarity review to the claimed promises (that would change R-INV-12).
- No change to the gate, `check`, warranties or what counts.

## Test derivations
- A slice whose spec revision has a signed, counting VERIFIABLE RR: the draft has no `reviews`, lists
  it under `clarity_reviewed`; seal writes only verdicts; `check` PASS; the warranty verifies.
- Two RRs that together cover the target obligations: carried, both listed.
- A later independent AMBIGUOUS RR beside the counting VERIFIABLE one: still carried.
- Asked in full: the earlier RR AMBIGUOUS on a target obligation; its record deleted or reverted at
  HEAD; its reviewer X's author; an edited spec or profile (new revision).
- Whole change (H1): the earlier RR's reviewer wrote a covered commit: asked in full.
- Base (M2): the earlier RR's key declared after the bench's base but before `exportBase(X)`: asked.
- Seal (M1): a draft made before HEAD moved, still asking, seals; a draft carrying a revision the
  truth now asks is refused; an edited draft adding `clarity_reviewed` is ignored.
- Bench (M3, N1): a decision for a revision the draft now carries is dropped with a note and the
  verdict answers are kept; one for a revision neither asked nor carried is refused with "reload".
- Base (N2): a draft carried under base B is judged at seal from B; a base that is not an ancestor
  of X is refused.
- Agent reviewer: an answer made before HEAD moved and a carry changed the keys is dropped as stale.
- Positive control: without the rule, the first case's draft asks every promise again.

## Spec review (non-author, round 1, 2026-12-02): NEEDS_WORK, folded into revision 2
- H1 a covering review carried an RR only checked against X's roles: now the union over every
  covered commit. M1 seal refused after a harmless HEAD move: now asymmetric. M2 `exportBase` could
  carry a row the bench's own base rejects: now the draft's base. M3 bench decisions bound by
  position only: now by requirement. L1 every intent, several RRs; L2 history rules included; L3 the
  payoff stated plainly; L4 rows named; L5 one signed range per base (build note); L6, L7 tests added.

## Spec review (non-author, round 2, 2026-12-02): NEEDS_WORK, folded in (no further round, Law 11)
All round-1 findings resolved. N1 MED the bench's refusal undid M1: a decision for a now-carried
revision is dropped, not refused. N2 MED seal's base was unstated: the draft records its base and seal
judges from it; the bench passes its period base. N3 LOW the redundant RR is rebuilt from the full
ledger draft. N4 LOW a wider audit base may block a carried row, stated.

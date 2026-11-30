# VD-needs-work-fix-forward-kkb4sf: A NEEDS_WORK change is fixed forward, by a review of the whole change

**Status:** Accepted
**Date:** 2026-11-29
**Context:** `proofbound check` judges every claiming commit on its own and is WARRANTED only when
each one passes (`kernel/internal/cli/check.go`, `releaseBlockers` in `change.go`). So once a review
records NEEDS_WORK, that commit stays BLOCKED in every range that contains it. Fixing it in a new
commit never turns the pull request green, although the docs say "the pull request stays red ...
until the work is fixed" (`docs/releases/r3/DEMO-AGENT.md` step 11). The only recovery today is to
rewrite history, which also removes the rejected review from the branch. Found by the non-author
review of `docs/plans/ui-functional-spec.md` (F2). The owner weighed three options (rewrite history,
a later commit supersedes, a signed "fixed by" outcome) and chose a later commit, designed so it
cannot hide a rejected line, judged on merit and not on the launch timeline.
**Decision:** The author fixes a NEEDS_WORK change **forward**, in a new commit claiming the same
spec. That commit's review covers the **whole change**: every commit in the range that claims that
spec, judged together (promises, out-of-area lines, tests, provenance). When that review passes, it
covers the change's earlier commits, including the NEEDS_WORK one, and `check` stops counting them as
blockers. A review of only the fix's own diff never covers earlier commits. The earlier rejection is
never erased: its records stay committed, and the Audit room and the warranty show it as history
("rejected, then fixed in `<commit>`"). Rewriting history is not the documented recovery path. The
exact rule (which commits a whole-change review covers, interleaved changes, what the warranty cites)
is set in a spec before code (Law 6).
**Consequences:** Easy: the natural workflow for people and agents (commit the fix) works, and the
audit trail of a rejection survives. Hard: review, the area check, the tests check and the warranty
gain a whole-change unit beside the per-commit one, and this changes what WARRANTED means, so it gets
a spec, its review budget and a non-author code review. Given up: the simplicity of "every claiming
commit passes on its own", and the no-code option of amending the commit. Until it ships, the docs'
"until the work is fixed" claim is wrong and must be corrected with it.
**Revisit when:** whole-change reviews prove too slow or too large on real pilot repositories (for
example a change with many commits), or a pilot's audit requires a per-commit verdict for every
commit regardless of later fixes.

**Amended 2026-11-30:** shipped. The whole-change review is built (`cbb6b88`, `70e1f55`, `9ac65e0`,
`f5032a4`; CLI-INV-95..97, W-INV-14; `docs/plans/fix-forward-spec.md`) and released in v0.3.2 at
`d98c479`. The "only recovery today is to rewrite history" and "Until it ships" sentences above describe
2026-11-29 and are history. To recover from NEEDS_WORK, or to review a change built in several commits
(for example Spec Kit tasks T001..T006), review the change's latest commit: its review judges the whole
change from the base and covers the earlier commits. Found when an independent project's agent read the
unamended text as current (ScentBid FINDINGS F-015, F-019).

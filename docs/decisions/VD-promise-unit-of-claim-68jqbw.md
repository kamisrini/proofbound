# VD-promise-unit-of-claim-68jqbw: The promise is Proofbound's unit of claim; spec tools are only promise sources

**Status:** Accepted
**Date:** 2026-12-01
**Context:** Proofbound took its unit of claim from each spec tool: a commit claims a whole Spec Kit
feature or OpenSpec change, and its review judges every requirement that unit declares
(`VD-sdd-change-scoped-r2-k7q3wz`). ScentBid round 2 (journal 2026-12-01, R2-F6..F8) showed the cost.
Spec Kit's own templates deliver a feature one user story at a time, so a pull request that delivers
one story could never honestly pass (`DEF-PARTIAL-FEATURE-DELIVERY-001`). The Spec Kit reader also
silently dropped promise lines it did not recognise (`DEF-SPECKIT-LABELLED-IDS-001`: ScentBid's 8
matching rules) and cut wrapped statements at their first line (`DEF-SPECKIT-WRAPPED-STATEMENT-001`).
The forcing question: should Proofbound keep following each tool's unit, or define its own? Owner:
"proofbound should have its own way that is framework agnostic, follow best practices. We should set
standard not other frameworks."
**Decision:** (owner, 2026-12-01) **A promise (a stable id plus one statement) is what a change claims
and what a review judges, whatever spec tool wrote it.**
1. Spec Kit, OpenSpec and plain Markdown are promise *sources*. An adapter reads a spec into promises;
   no tool's feature or change folder is the unit a review is asked about.
2. A change claims the promises it delivers, by naming them when its task starts. Its review judges
   exactly those, so a change that delivers part of a spec can PASS on what it claims.
3. A spec's unclaimed or unwarranted promises are shown as *open*, never dropped. A spec counts as
   complete only when every promise has a passing review, and a coverage view per spec shows this.
4. Reading is strict. A line that looks like a promise but does not parse is reported by name. A
   promise's statement is read whole, including wrapped lines.
5. Existing guarantees stand: the spec is committed before the code, there is an independent signed
   review, and line-level scope (`scope.paths`) applies per change.

The exact claim syntax, the change file, and the coverage view are a spec's job (Law 6).
**Consequences:**
- *Easy:* small, story-sized pull requests can be warranted honestly. A new spec tool needs only an
  adapter. One fix in the reader covers every format variation found today. An auditor sees what is
  open per spec, not just what passed.
- *Hard:* claims, reviews, the check, warranties and the UI all change from "a change and everything
  it declares" to "the promises it claims". A claim that names too few promises must not read as a
  complete spec, so coverage has to be visible wherever a warranty is shown.
- *Given up:* "the tool's unit is the warranty's unit" (`VD-sdd-change-scoped-r2-k7q3wz`, amended).
  A commit's claim alone no longer says which promises it delivers; the claimed promise list does.

Built before the 2026-12-06 launch, in v0.3.2 (owner: "We will run all the findings later today not
after launch").
**Revisit when:** a pilot's spec tool has promises that cannot carry stable ids. Or a reviewer
reports that per-promise claims let a change dodge a promise it obviously affects; then consider
requiring a claim to include every promise whose files it touches.

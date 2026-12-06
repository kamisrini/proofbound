# VD-review-reason-in-text-zigyca: A reviewer's reason for Not kept or Inconclusive is signed text, not a schema field

**Status:** Accepted
**Date:** 2026-12-06
**Context:** Walking ScentBid PR 3, the owner sealed a review with every promise Inconclusive and found that
neither the writing agent nor the spec owner could learn why: an obligation outcome carries no reason
(`DEF-R3-INCONCLUSIVE-SURFACE-001`). A reason could go in the signed verdict's JSON
(`proofbound.obligation-verdict.v2`, strictly decoded by the reviews connector and by every released
binary) or in the verdict artifact's text after its front matter, which the self-digest and the `.sig`
already cover but no parser reads.

**Decision:** The reason goes in the OV artifact's text, as a fixed block written by `review seal` only
when at least one reason exists ("Why, in the reviewer's words (shown, never counted):" then one
`- <obligation id> <OUTCOME>: <reason>` line each). It is shown only when the file's self-digest
matches the ledger's and its `.sig` verifies with the declared reviewer's key, and only for a line whose
outcome matches the front matter. It is never counted. Spec: `docs/plans/r3-walkthrough-fixes-spec.md`
(CLI-INV-136).

**Consequences:** No schema change: every existing verdict keeps its bytes, a verdict with no reason is
byte-identical to today's, and older binaries still read new verdicts (they ignore the text). The reason
is tamper-evident because the signature covers it. What we gave up: the reason is not a structured field
other tools can rely on; anything reading it must use the same parser and the same signature check; a
reason on a verdict that does not verify is not shown.

**Revisit when:** the verdict schema next changes for another reason (then move the reason into it), or a
second consumer outside `kernel/internal/cli` needs to read reasons.

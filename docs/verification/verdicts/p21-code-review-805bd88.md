---
schema: vera.verdict.v1
verdict_id: p21-code-review-805bd88
status: NEEDS_WORK
reviewed_commit: 805bd8811bdfdc57409c9f4e3b12eff5604314f4
findings:
  - finding_id: p21-code-review-805bd88-M1
    severity: MED
  - finding_id: p21-code-review-805bd88-M2
    severity: MED
  - finding_id: p21-code-review-805bd88-M3
    severity: MED
  - finding_id: p21-code-review-805bd88-M4
    severity: MED
  - finding_id: p21-code-review-805bd88-L1
    severity: LOW
  - finding_id: p21-code-review-805bd88-L2
    severity: LOW
  - finding_id: p21-code-review-805bd88-L3
    severity: LOW
  - finding_id: p21-code-review-805bd88-L4
    severity: LOW
  - finding_id: p21-code-review-805bd88-L5
    severity: LOW
  - finding_id: p21-code-review-805bd88-L6
    severity: LOW
  - finding_id: p21-code-review-805bd88-L7
    severity: LOW
artifact_path: docs/verification/verdicts/p21-code-review-805bd88.md
artifact_sha: f2dd1a2e793dfc3237cbfedf66d817690e2b2c35699c8c59e95da22c45d68d69
---
## Provenance
Non-author review (Law 9), code round 1 of 1 (Law 11), by a fresh subagent that wrote none of it, 2027-01-01.
Reviewed: `805bd88`. Condensed by the author session; severities, claims and evidence are the reviewer's. Not
verbatim. The fixes are the author's and have had no second review.

## Findings
0 HIGH. The MED were run with the real binary, and M1 and M2 compared with the parent commit.
- **M1**: The stricter check for unseen characters refuses ordinary text that was accepted before: the emoji U+2139 with its selector, Persian endings joined to a Latin word or digit, Mongolian letter forms and ideograph forms in names. `ticket confirm` then fails after its last question.
- **M2**: The hook exception lets an agent's file tool create `.proofbound/` trust files through a link whose target does not exist yet (`trustConfigPath`, CLI-INV-248). The parent commit refused it.
- **M3**: Where git ignores `*.txt`, `--from` fails only after the yes, leaves files, and the commands it prints fail too.
- **M4**: For `#42` the agent is told its draft is good and gets a command that always fails for the person: no name, or the change exists.
- **L1**: No Go test covers the origin line in `review draft` or the Review bench.
- **L2**: The link check on the folders and the limit of 50 left-out lines have no test.
- **L3**: Renaming an OpenSpec change drops its origin lines.
- **L4**: Two slices in one commit print the origin lines twice, for all promises of the change.
- **L5**: A promise typed with `[a]`, or twice in one draft, is not compared with those already there.
- **L6**: `--not` is dropped without a word when nothing is left to add.
- **L7**: Some unseen characters still pass, each holding very little.

## Mutations
The positive control died (the draft never removed) and the neutral one survived (a reworded comment). 6 mutants were
killed; 4 survived, all in L1 and L2.

## Not run by the reviewer
`review draft`, the Review bench and the demo script (the database), a live agent, a real MCP server.

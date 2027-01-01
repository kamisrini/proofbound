---
schema: vera.verdict.v1
verdict_id: p20-code-review-517a00f
status: NEEDS_WORK
reviewed_commit: 517a00f9f2c5d94b7338aacb8a996353df9bb863
findings:
  - finding_id: p20-code-review-517a00f-H1
    severity: HIGH
  - finding_id: p20-code-review-517a00f-M1
    severity: MED
  - finding_id: p20-code-review-517a00f-M2
    severity: MED
  - finding_id: p20-code-review-517a00f-M3
    severity: MED
  - finding_id: p20-code-review-517a00f-M4
    severity: MED
  - finding_id: p20-code-review-517a00f-L1
    severity: LOW
  - finding_id: p20-code-review-517a00f-L2
    severity: LOW
  - finding_id: p20-code-review-517a00f-L3
    severity: LOW
  - finding_id: p20-code-review-517a00f-L4
    severity: LOW
  - finding_id: p20-code-review-517a00f-L5
    severity: LOW
  - finding_id: p20-code-review-517a00f-L6
    severity: LOW
  - finding_id: p20-code-review-517a00f-L7
    severity: LOW
artifact_path: docs/verification/verdicts/p20-code-review-517a00f.md
artifact_sha: 04bd3ff3575c88657f56b0c5306f2d2bb9c2419f12ce95f8bb2017c2f52bddc3
---
## Provenance
Non-author review (Law 9), code round 1 of 1 (Law 11), by a fresh subagent that wrote none of it, 2027-01-01.
Reviewed: `517a00f`. Condensed by the author session; severities, claims and evidence are the reviewer's. Not
verbatim. Paths are under `kernel/internal/cli/`. The fixes are the author's and have had no second review.

## Findings
Reproduced with the real binary at a pseudo-terminal or with throwaway tests, unless marked "by reading".
- **H1**: `ticket confirm` reads the off-limits list from HEAD only and overwrites the one in the folder, so an answer not committed yet is lost, never shown, and "none" is recorded; lines written by hand go too.
- **M1**: A new change under a name whose list an agent deleted drops the patterns still in force, right after the screen says they stay; a rename to that name says nothing (CLI-INV-240).
- **M2**: What changes while a question is open is overwritten: uncommitted edits, files that appeared, and other people's commits are reverted by the person's yes (spec §2).
- **M3**: The reviewer's line says a list was "not there yet" for a commit when its patterns were in force and only an agent had deleted the file.
- **M4**: Text an agent writes in the list reaches the agent reviewer after the untrusted part, labelled a fact from git.
- **L1**: `--not` with a leading space passes the checks and protects nothing.
- **L2**: Only the spec's path is checked against `.gitignore` before writing.
- **L3**: A symlinked `specs` folder is written through before git refuses.
- **L4**: No test covers the off-limits line in the agent reviewer's input, `review draft` or the Review bench.
- **L5**: A shallow clone can reuse a retired number (by reading).
- **L6**: A commit-message rule (commitlint style) refuses every promise.
- **L7**: The yes runs git with the caller's `GIT_*` variables; the checks drop them (by reading).

## Mutations
The positive control died (next number +2) and the neutral one survived (a no-op statement). 9 mutants were killed.
3 survived: the agent reviewer's context and the `review draft` line removed (both L4), and the archived refusal in
`--add` removed (refused further down; not a finding). One, the bench line, had no result: the run hit its time limit.

## Not run by the reviewer
`demo-promise.sh`; `check`, `ui` and `sync` with the database; the full suite; a model reading M4's prompt.

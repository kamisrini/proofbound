---
schema: vera.verdict.v1
verdict_id: p19-spec-round2-3fe9841
status: NEEDS_WORK
reviewed_commit: 3fe98412fdcf0164826c0a8d3ce8a41b1d9e071d
findings:
  - finding_id: p19-spec-round2-3fe9841-N1
    severity: MED
  - finding_id: p19-spec-round2-3fe9841-N2
    severity: MED
  - finding_id: p19-spec-round2-3fe9841-N3
    severity: MED
  - finding_id: p19-spec-round2-3fe9841-N4
    severity: MED
  - finding_id: p19-spec-round2-3fe9841-R1
    severity: LOW
  - finding_id: p19-spec-round2-3fe9841-R2
    severity: LOW
  - finding_id: p19-spec-round2-3fe9841-R3
    severity: LOW
  - finding_id: p19-spec-round2-3fe9841-R4
    severity: LOW
  - finding_id: p19-spec-round2-3fe9841-R5
    severity: LOW
  - finding_id: p19-spec-round2-3fe9841-R6
    severity: LOW
artifact_path: docs/verification/verdicts/p19-spec-round2-3fe9841.md
artifact_sha: ffe3dd763eefb6c65308c34f6c28c843451b2c050857da542034dca332319229
---
## Provenance
Non-author review (Law 9), spec round 2 of 2 (Law 11), by the subagent that made round 1 and wrote neither draft,
2026-12-30. Reviewed: `docs/plans/p19-off-limits-paths-spec.md` draft 2, read from the commit above. Condensed by the
author session; severities, claims and evidence are the reviewer's. Not verbatim. Paths are under `kernel/internal/cli/`.

## Round 1 findings
H1, M2, M4 to M9: closed. M1: partly, reopened by N2. M3: partly, open for patterns an agent committed (N1). The
condensed round 1 record was found accurate.

## New findings
- **N1**: An agent can remove any pattern an agent added, including a whole list it wrote for its person: with no person's version, an agent's later deletion leaves nothing in force. This is the normal case for a spec's own list. Test 3 does not say who wrote the pattern.
- **N2**: An agent's bad line puts docs back under today's exemption, so an unclaimed commit to an off-limits doc is not UNCOVERED, is let through by `commit-msg` and is never reviewed. Reopens M1; test 5 would lock it in.
- **N3**: An agent's merge that keeps its branch's old copy of the list drops a person's newer pattern with no notice: `git log -- <path>` follows only the matching parent (`fastlane.go:320-336`), and `diff-tree --cc` prints nothing, so C6 does not list it. Reproduced with git; `--full-history` shows both commits.
- **N4**: The refusal names the command that opens the fence to the agent, and `task check` then reports that a person allowed it, which the tool cannot know. A Quick Task has no review behind it.
- **R1**: `keys init` repairs `.gitignore` only when `acceptance.json` is ignored, so newer repositories would not get this exception (`upgradeGitignore`).
- **R2**: O-2 says an agent's version "is ignored"; here it is partly in force. The change is in the protective direction.
- **R3**: A pattern that reaches only an exempt folder silently does nothing.
- **R4**: `docs/warranties/` is not exempt, so `docs/**` would make Proofbound's own warranties commit UNCOVERED.
- **R5**: `historySignatures` checks every commit reachable; used as is, the hook would do that on every edit. Not measured.
- **R6**: A waiver signed before the list existed still lets an unclaimed change to an off-limits code file through without naming its lines.

## Not checked
No kernel tests, demos or gate; the code being started was not looked at; no macOS or Windows path behavior.

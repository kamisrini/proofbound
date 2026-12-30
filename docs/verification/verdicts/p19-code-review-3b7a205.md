---
schema: vera.verdict.v1
verdict_id: p19-code-review-3b7a205
status: NEEDS_WORK
reviewed_commit: 3b7a205d42c6bbb928aa56bdac73503219d813ee
findings:
  - finding_id: p19-code-review-3b7a205-C1
    severity: MED
  - finding_id: p19-code-review-3b7a205-C2
    severity: MED
  - finding_id: p19-code-review-3b7a205-C3
    severity: MED
  - finding_id: p19-code-review-3b7a205-C4
    severity: MED
  - finding_id: p19-code-review-3b7a205-C5
    severity: MED
  - finding_id: p19-code-review-3b7a205-C6
    severity: MED
  - finding_id: p19-code-review-3b7a205-L1
    severity: LOW
  - finding_id: p19-code-review-3b7a205-L2
    severity: LOW
  - finding_id: p19-code-review-3b7a205-L3
    severity: LOW
  - finding_id: p19-code-review-3b7a205-L4
    severity: LOW
  - finding_id: p19-code-review-3b7a205-L5
    severity: LOW
  - finding_id: p19-code-review-3b7a205-L6
    severity: LOW
  - finding_id: p19-code-review-3b7a205-L7
    severity: LOW
artifact_path: docs/verification/verdicts/p19-code-review-3b7a205.md
artifact_sha: f39f2e5387697164db5b312f8e0562257f7f09ed48a83c5e69f95235f2ea8d1c
---
## Provenance
Non-author review (Law 9), code round 1 of 1 (Law 11), by a fresh subagent that wrote none of it, 2026-12-30.
Reviewed: `3b7a205` and `5cc6ce8` against `3fe9841`. Condensed by the author session; severities, claims and
evidence are the reviewer's. Not verbatim. Paths are under `kernel/internal/cli/`. The fixes are the author's
and have had no second review.

## Findings
Reproduced by the reviewer unless marked "by reading".
- **C1**: C10 is HELD when the AREA record accepting an off-limits line is signed by a declared `ag-` key: only `fl-` is refused and independence compares names (`area.go:858`, `oversight.go:147`). Predates P19 for `scope.paths`.
- **C2**: A removal signed by an `ag-` key counts as a person's once that key's file is deleted, or on a machine without `ssh-keygen`, with no notice (`offlimits.go:219`).
- **C3**: With 30,000 commits, `uncoveredCommits` over 200 commits took 19.5 s against 1.7 s before, with no list; with a three-version list it did not finish in 58 s. One history walk for each unclaimed doc commit (`offlimits.go:234`).
- **C4**: A UTF-8 byte-order mark becomes part of the first pattern, which then matches nothing, silently.
- **C5**: `src/payments/` does not match a submodule at `src/payments`.
- **C6**: The notice says a person removes a pattern by committing the list without it, but the file already lacks it, so there is nothing to commit; an empty commit does not count.
- **L1**: A pattern is lost when a person archives a spec folder and an agent moves it back without its list.
- **L2**: With a list, no `scope.paths` and an earlier rejected hunk in an unlisted file, the draft says "not declared" while seal refuses over that hunk.
- **L3**: `TestOffLimitsWholeChange` does not exercise a middle covered commit's first parent.
- **L4**: `triage` misses a pattern added and removed mid-range (by reading).
- **L5**: In `task check`, a listed file renamed outside `--allow` lacks the "off limits" mark.
- **L6**: A bare folder name with no `/` matches only a file of that name, with no warning (by reading).
- **L7**: `task instructions` says nothing when the list is invalid (by reading).

Round 2: N2 and N4 closed; N1 closed except for C2 and L1; N3 closed.

## Not checked
`make check`, the full cli package, the demos, `sync`, draft and seal end to end, the bench in a browser, the
installed commit hooks, macOS and Windows paths, histories over 30,000 commits.

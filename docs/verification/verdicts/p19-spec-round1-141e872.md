---
schema: vera.verdict.v1
verdict_id: p19-spec-round1-141e872
status: NEEDS_WORK
reviewed_commit: 141e87228b2b0317d5cd3e8414cff82ffec8bbb4
findings:
  - finding_id: p19-spec-round1-141e872-H1
    severity: HIGH
  - finding_id: p19-spec-round1-141e872-M1
    severity: MED
  - finding_id: p19-spec-round1-141e872-M2
    severity: MED
  - finding_id: p19-spec-round1-141e872-M3
    severity: MED
  - finding_id: p19-spec-round1-141e872-M4
    severity: MED
  - finding_id: p19-spec-round1-141e872-M5
    severity: MED
  - finding_id: p19-spec-round1-141e872-M6
    severity: MED
  - finding_id: p19-spec-round1-141e872-M7
    severity: MED
  - finding_id: p19-spec-round1-141e872-M8
    severity: MED
  - finding_id: p19-spec-round1-141e872-M9
    severity: MED
  - finding_id: p19-spec-round1-141e872-L1
    severity: LOW
  - finding_id: p19-spec-round1-141e872-L2
    severity: LOW
  - finding_id: p19-spec-round1-141e872-L3
    severity: LOW
  - finding_id: p19-spec-round1-141e872-L4
    severity: LOW
artifact_path: docs/verification/verdicts/p19-spec-round1-141e872.md
artifact_sha: 4b95e44c02736c31cfb1c05a6e4d5b2c7dcac63448370b6c81dc31d3a6d0e272
---
## Provenance
Non-author review (Law 9), spec round 1 of 2 (Law 11), by a subagent that did not write the spec, 2026-12-30.
Reviewed: `docs/plans/p19-off-limits-paths-spec.md` draft 1 at the commit above, against the code it changes.
Condensed by the author session from the reviewer's report; severities, claims and evidence are the reviewer's.
Not verbatim. Paths are under `kernel/internal/cli/`.

## Findings
- **H1**: `init` writes `.proofbound/*` to `.gitignore` with exceptions for named files only (`starter.go:95`, `starter.go:147`); `off-limits.paths` is not among them. Tried in a scratch repository: `git add -A` exits 0 and leaves the list out, `git status` does not show it, naming it is refused. The list is read only from commits, so nothing is off limits, with no warning. O-1 and O-2 unmet. Repeats R2-F20.
- **M1**: An off-limits file that needs no claim (docs, Markdown) can be changed in a commit with no claim: the area check returns nothing (`area.go:257-260`), C10 skips it, `check` does not list it (CLI-INV-33), and with no task the hook allows it.
- **M2**: "Only a person's commit changes the project list" is not true under the `agent-review.json` rule: an agent committing under the person's identity with no trailer, or signed by an `ag-` key and naming no agent, counts as a person. Two stricter rules exist (`notAPersonCommit`; CLI-INV-182). The limit is not stated.
- **M3**: A spec's own list is outside the person's-commit rule, so an agent can shorten it in one commit and use that in the next. C10's setter check and the fast lane's trust inputs look only at `scope.paths`. The file is not named.
- **M4**: "From its base" for a whole-change review contradicts CLI-INV-53 and weakens it: a `scope.paths` narrowed after the base, or a pattern added after it, stops counting.
- **M5**: An invalid list blocks every claiming commit made on top of it, and a later fix changes neither the parent nor the base it is read from.
- **M6**: At the hook the list is a ban: no action by a person grants the edit; `task allow` cannot open an exclusion, though the refusal says to use it. The decision says it is not a ban.
- **M7**: C10 treats a change with no `scope.paths` as "not declared", evidence only, so an undecided or unsigned off-limits line passes; C6 does not list a change to the list (`audit.go:688`). CLI-INV-54, 150, 163, 184, 190 and 191 also change and are not named.
- **M8**: Past 199 entries a one-commit review folds the rest into one entry with an empty path, so an agent can push an off-limits file into it with 200 out-of-area hunks that sort first.
- **M9**: No listed test covers the Quick Task, behavior locks, a matched housekeeping path, a spec's own list, the whole-change rule, C10's decision rules, the "ignored" notice, or an agent deleting the list.
- **L1**: What applies when only agents ever committed the list is not stated.
- **L2**: On a case mismatch this list fails open at the hook on macOS and Windows; section 5 leaves it open.
- **L3**: `src/payments/` does not match a path named exactly `src/payments`, so a submodule there can move unnamed.
- **L4**: The AREA record stores only path and lines, so it cannot say later which list or pattern applied.

## Checked and sound
What the spec says about today's `scope.paths`, `agent-review.json` and `--not`; the list and a listed file in
one commit; agents' file tools on `.proofbound/` while a task is active; renames; the fast lane's trust inputs;
unclaimed code changes; the four-row table.

## Not checked
No kernel tests, demos or gate were run; no macOS or Windows path behavior; no cost of walking history per
hook call; no intent digests.

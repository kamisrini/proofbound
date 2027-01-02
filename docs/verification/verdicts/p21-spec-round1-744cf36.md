---
schema: vera.verdict.v1
verdict_id: p21-spec-round1-744cf36
status: NEEDS_WORK
reviewed_commit: 744cf361e22cef07f798ec1a5b35814e08ce95e3
findings:
  - finding_id: p21-spec-round1-744cf36-M1
    severity: MED
  - finding_id: p21-spec-round1-744cf36-M2
    severity: MED
  - finding_id: p21-spec-round1-744cf36-M3
    severity: MED
  - finding_id: p21-spec-round1-744cf36-M4
    severity: MED
  - finding_id: p21-spec-round1-744cf36-M5
    severity: MED
  - finding_id: p21-spec-round1-744cf36-L1
    severity: LOW
  - finding_id: p21-spec-round1-744cf36-L2
    severity: LOW
  - finding_id: p21-spec-round1-744cf36-L3
    severity: LOW
  - finding_id: p21-spec-round1-744cf36-L4
    severity: LOW
  - finding_id: p21-spec-round1-744cf36-L5
    severity: LOW
  - finding_id: p21-spec-round1-744cf36-L6
    severity: LOW
  - finding_id: p21-spec-round1-744cf36-L7
    severity: LOW
  - finding_id: p21-spec-round1-744cf36-L8
    severity: LOW
  - finding_id: p21-spec-round1-744cf36-L9
    severity: LOW
  - finding_id: p21-spec-round1-744cf36-L10
    severity: LOW
  - finding_id: p21-spec-round1-744cf36-L11
    severity: LOW
artifact_path: docs/verification/verdicts/p21-spec-round1-744cf36.md
artifact_sha: cd52234ac8c99ea8928c9b26adb461033dca173c1fc1ef9107cf920f9d21ad5f
---
## Provenance
Non-author review (Law 9), spec round 1 of at most 2 (Law 11), by a fresh subagent that wrote none of it, 2027-01-01.
Reviewed: `docs/plans/p21-promises-through-the-agent-spec.md`, draft 2. Condensed by the author session; severities,
claims and evidence are the reviewer's. Not verbatim.

## Findings
- **M1**: The hook refuses the draft while a task is active, so `--from --add` cannot be used during the work (`trustConfigPath`, CLI-INV-84). Ran on both formats.
- **M2**: A criterion that starts with `#` is skipped as a comment, and nothing says so; Jira writes a numbered list that way.
- **M3**: Variation selectors, U+3164 and U+2800 pass the hidden-character check, so text the person cannot see is committed and reaches the agent. Ran.
- **M4**: With sentences, the required notice names a draft nobody read.
- **M5**: One origin line for the whole change is undefined for `--add`, and says typed promises come from a ticket.
- **L1**: `--from #42` unquoted is a shell comment. Ran.
- **L2**: `acme.atlassian.net` passes the rule that refuses addresses.
- **L3**: A promise can look like the "from" line.
- **L4**: With `--add`, a full draft adds every promise again.
- **L5**: Dropping the last promise is undefined.
- **L6**: Removing the draft can lose a newer one.
- **L7**: One ticket can be imported by P18 and agreed here under another name; an epic record blocks a later `--add`.
- **L8**: What the draft left out is shown once and kept nowhere.
- **L9**: The off-limits question comes before the promises are shown.
- **L10**: A repository set up earlier never gets the new lines in `AGENTS.md`.
- **L11**: The draft's reading rules are thin: case, line ends, tabs, size.

## Held
The draft is ignored by git after `init speckit` and `init openspec`; draft names do not collide; ticket text is safe as
a shell word, a git argument and a commit trailer; P18 and this refuse each other's folders; no path skips the
off-limits question; no existing digest, verdict or review changes.

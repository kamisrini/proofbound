---
schema: vera.verdict.v1
verdict_id: p18-spec-round2-ca3f592
status: ACCEPTABLE
reviewed_commit: ca3f592a2e76f026209345ebba61edf6570108e0
findings:
  - finding_id: p18-spec-round2-ca3f592-L1
    severity: LOW
  - finding_id: p18-spec-round2-ca3f592-L2
    severity: LOW
  - finding_id: p18-spec-round2-ca3f592-L3
    severity: LOW
  - finding_id: p18-spec-round2-ca3f592-L4
    severity: LOW
  - finding_id: p18-spec-round2-ca3f592-L5
    severity: LOW
  - finding_id: p18-spec-round2-ca3f592-L6
    severity: LOW
  - finding_id: p18-spec-round2-ca3f592-L7
    severity: LOW
  - finding_id: p18-spec-round2-ca3f592-L8
    severity: LOW
  - finding_id: p18-spec-round2-ca3f592-L9
    severity: LOW
  - finding_id: p18-spec-round2-ca3f592-L10
    severity: LOW
  - finding_id: p18-spec-round2-ca3f592-L11
    severity: LOW
artifact_path: docs/verification/verdicts/p18-spec-round2-ca3f592.md
artifact_sha: 7d0732d8de9d44ec2458a4800dc2144d7d4befe40e7c45eb98b9bba9a26b25f1
---
## Provenance
Non-author review (Law 9), spec round 2 of 2 (Law 11), by the subagent that did round 1 and did not write the spec,
2026-12-31. Reviewed: `docs/plans/p18-jira-promises-spec.md` draft 3, `BR-jira-promises-x3vb49` revision 0002 and
`CI-jira-promises-build-4c7p73` at the commit above. "Tried" means in a throwaway repository or clone with a binary built
from that commit. ACCEPTABLE means no HIGH or MED remains in the spec; it does not approve code, which is the owner's call.

## Round 1 findings
- **H1 closed.** Tried on both formats: single-line Given/When/Then, a flattened nested list, backticks, a fence left open
  mid-line, and `- **FR-009**:` inside an item all read back word for word. Two OpenSpec cases still lose words (an
  item starting with `#`, or with an unclosed fence, which also removed the next two promises). Both read back
  differently from the list, so the read-back rule refuses them. Names "SHOP-123 promise N" give distinct ids, and
  "Not promised" after them is not read.
- **H2 closed.** The site must equal one in the person's own environment before anything is sent; redirects are not followed.
- **M1 closed.** One named file, the existing person-set rule, the exact words and setting commit shown, yes each time. See L1, L2.
- **M2 closed.** Tried with the three lines after `init`: `git add -A` takes `jira.json` and `tickets/` and no draft. Import
  refuses when drafts are not ignored. See L3.
- **M3 closed.** Tried on both formats: changing only `.proofbound/tickets/shop-123.json` left the whole `report intent` output,
  digest included, unchanged.
- **M4 closed.** Numbers are for life, retired ones are never reused, and earlier answers are carried forward. See L4.
- **M5 closed.** Comments are hashed and reported separately; "as imported" is ruled out while one is new, edited or gone.
- **M6 closed.** The omission is now stated, unsuggested comments are counted and can be opened, and author, date and the
  whole comment are shown.
- **M7 closed.** O-1 is retired and O-4 says what the owner decided. Tried: both new records load and the change intent
  resolves to O-2, O-3 and O-4. Section 10 no longer contradicts section 3.
- **M8 closed.** Parents' criteria are named at import and listed in the report, with a command to link them. See L5.
- **M9 closed.** Answers are given at a terminal, the record claims only that, the limit is stated, and the warning covers
  later commits to the folder and its record.
- **M10 closed.** Control and reordering characters are escaped on screen and refused in a promise; test 10 covers the screen.

## New findings
- **L1**: `agentSettings` starts at the given commit's parent (`cli/agentreview.go:108`). Tried: called with HEAD it missed a person's `enabled: false` and a local model committed in HEAD itself, so "read at HEAD" needs another starting point.
- **L2**: "The most it may cost" is true only for the default command; a configured command is given no budget (`cli/agentreview.go:174-180`).
- **L3**: Where `.gitignore` already has `.proofbound/` (the folder, not `/*`), the added exceptions do nothing. Tried: `jira.json` and `tickets/` stay out.
- **L4**: Refused suggestions are only counted, so another computer cannot know which were "already answered" and will ask again.
- **L5**: `ticket cover` needs no terminal, and no warning covers an epic's record, yet the report says "when a person said so"; `<number>` can also shift if the epic changed since the report.
- **L6**: The record's order from the existing reader is by id: tried, OpenSpec promise 10 comes before 2. "Same order" must compare file order or ids, or ten promises are refused.
- **L7**: With only `<name>.atlassian.net` over HTTPS allowed and a terminal required, how the tests and `demo-jira.sh` reach a fake server is not stated; an override would reopen H2.
- **L8**: A one-line "Given …; when …; then …" fits two of section 3's item rules; split by semicolons it gives three meaningless promises.
- **L9**: A committed SHA-256 of a short comment can be guessed, which matters for a restricted comment in a shared repository.
- **L10**: The warning also fires when a coding agent ticks `tasks.md` or adds a slice list in an imported folder, which is normal work.
- **L11**: The new change intent, which has new terms, dates the owner's acceptance 2026-12-30 with the quote given for the earlier one.

## Not checked
No Jira site, Atlassian documentation or model was contacted. OpenSpec's own validator, a run from review to warranty, kernel
tests, demos and `make check` were not run. Commands that do not exist yet (the read-back, the escapes, the site check, the
numbering rules) were judged as rules, not as behavior.

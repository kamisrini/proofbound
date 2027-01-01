---
schema: vera.verdict.v1
verdict_id: p18-code-review-d5ab73b
status: NEEDS_WORK
reviewed_commit: d5ab73baf1eee503089334de0bea0f89da59c77f
findings:
  - finding_id: p18-code-review-d5ab73b-H1
    severity: HIGH
  - finding_id: p18-code-review-d5ab73b-M1
    severity: MED
  - finding_id: p18-code-review-d5ab73b-M2
    severity: MED
  - finding_id: p18-code-review-d5ab73b-M3
    severity: MED
  - finding_id: p18-code-review-d5ab73b-M4
    severity: MED
  - finding_id: p18-code-review-d5ab73b-M5
    severity: MED
  - finding_id: p18-code-review-d5ab73b-M6
    severity: MED
  - finding_id: p18-code-review-d5ab73b-L1
    severity: LOW
  - finding_id: p18-code-review-d5ab73b-L2
    severity: LOW
  - finding_id: p18-code-review-d5ab73b-L3
    severity: LOW
  - finding_id: p18-code-review-d5ab73b-L4
    severity: LOW
  - finding_id: p18-code-review-d5ab73b-L5
    severity: LOW
  - finding_id: p18-code-review-d5ab73b-L6
    severity: LOW
  - finding_id: p18-code-review-d5ab73b-L7
    severity: LOW
artifact_path: docs/verification/verdicts/p18-code-review-d5ab73b.md
artifact_sha: 177d5eea0586c79d743dfbc33fc4f3f14881000ab16b714891311c08c2b4b020
---
## Provenance
Non-author review (Law 9), code round 1 of 1 (Law 11), by a fresh subagent that wrote none of it, 2026-12-31.
Reviewed: `d5ab73b` against `eca0a20`. Condensed by the author session; severities, claims and evidence are the
reviewer's. Not verbatim. Paths are under `kernel/internal/`. The fixes are the author's and have had no second
review.

## Findings
Reproduced by the reviewer with throwaway tests unless marked "by reading".
- **H1**: Importing again silently deletes what a person wrote among the promises, such as the OpenSpec scenario the guide tells them to add: `confirm` replaces the whole region (`cli/ticket_confirm.go:62`). A wording edited by hand between `import` and `confirm` is also overwritten, shown "as before".
- **M1**: A crossed-out criterion becomes a normal promise, and a superscript is flattened (ten to the sixth becomes 106), with no note (`jira/doc.go:38`).
- **M2**: A list under a bold "Out of scope" line becomes promises: only a real heading ends the section (`jira/doc.go:279`).
- **M3**: Separate criteria that start with Given, When or And are merged into one promise, or all become one "not read" line (`jira/doc.go:428`; JIRA-INV-7).
- **M4**: Importing an unchanged ticket can change the change's folder: the order of two dropped criteria, and a picked line that was dropped later, which disappears (`cli/ticket_import.go:443`, `:589`; CLI-INV-226).
- **M5**: Confidential words reworded before dropping come back from the ticket at the next import (`cli/ticket_import.go:443`).
- **M6**: Tests only: the tests named for CLI-INV-229 and CLI-INV-230 pass with the Promise map note and the `check` warning disconnected. The warning does print.
- **L1**: If writing the ticket record fails after the spec is written, both commands refuse the folder as somebody's own spec.
- **L2**: `import` again overwrites an unconfirmed draft without saying so (by reading).
- **L3**: When a comment that already gave a promise is edited, neither the model nor the person is told of that promise (by reading).
- **L4**: A promise edited directly in the spec keeps `"from": "the ticket"` in the record (by reading).
- **L5**: `ticket report` has no Go test; only the demo runs it.
- **L6**: Parts of a criterion that could not be read are named at import, not at `confirm` (by reading).
- **L7**: The address behind ordinary linked text is dropped with no note (by reading).

No defect found by reading: where the login goes, redirects and pages, hidden characters, file paths, the terminal refusal.

## Not checked
A live Jira site, whether the real API matches the fake one, macOS and Windows at run time, `make check`, the
rest of the cli tests, the Promise map in a browser. The full `sdd` package timed out and was not rerun.

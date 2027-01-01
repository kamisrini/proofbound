---
schema: vera.verdict.v1
verdict_id: p20-spec-round2-db4ee08
status: NEEDS_WORK
reviewed_commit: db4ee087a09434a373d5f2d7051f1eea2541ccb3
findings:
  - finding_id: p20-spec-round2-db4ee08-M1
    severity: MED
  - finding_id: p20-spec-round2-db4ee08-M2
    severity: MED
  - finding_id: p20-spec-round2-db4ee08-L1
    severity: LOW
  - finding_id: p20-spec-round2-db4ee08-L2
    severity: LOW
  - finding_id: p20-spec-round2-db4ee08-L3
    severity: LOW
  - finding_id: p20-spec-round2-db4ee08-L4
    severity: LOW
  - finding_id: p20-spec-round2-db4ee08-L5
    severity: LOW
  - finding_id: p20-spec-round2-db4ee08-L6
    severity: LOW
  - finding_id: p20-spec-round2-db4ee08-L7
    severity: LOW
artifact_path: docs/verification/verdicts/p20-spec-round2-db4ee08.md
artifact_sha: 294386703f94ef6bc69dd411854d6922c5cb57bc3d1b93596ebfc9636e1e0714
---
## Provenance
Non-author review (Law 9), spec round 2 of 2 (Law 11), by a second subagent that did not write the spec,
2027-01-01. Reviewed: `docs/plans/p20-plain-promise-spec.md` draft 3 at the commit above. "Ran" means a throwaway Go
test calling the real functions in a copy of `kernel/`; `sync`, `check`, `ui` and the database were not run.

## Round 1 findings

| Finding | Result | Why |
|---|---|---|
| H1 `--add` commits an unseen edit | Closed | §2 refuses when any file in the change's folder differs from HEAD (staged, unstaged or untracked). §3 and §4 do the same for `--off-limits`. It works on the folder, so it holds in both formats. Test 5 covers the reworded FR-001. A related hole through an agent's *committed* edit of the off-limits list is new M1. |
| H2 `--off-limits` makes C7 pass falsely | Closed | C7 only asks whether the folder is in the parent commit (audit.go:701-718, area.go:180-198). §3 now needs a readable spec with promises at HEAD, so this command can no longer be what first puts the folder there. Holds for `specs/<c>/spec.md` and OpenSpec deltas. Test 14 has the C7 case. |
| M1 "(asked)" when nobody was | Closed | The line now says what the file says and which commit last changed it, never that someone answered. A pattern an agent dropped still shows as in force. `check` also warns on `proofbound:asked` before or after the change, which covers hand-written specs. |
| M2 an answer after the code | Harm closed, its test is not buildable | The question now says earlier commits are not covered. A review of the earlier commit reads the list at that commit, so it no longer shows a false "off limits". The "added after" example in test 14 cannot occur, and one case has no line (new M2). |
| M3 `--add` breaks a ticket | Closed | Imported changes lack the `proofbound:promise` line and are refused, in both formats. The reverse also holds: importing over a change this command made is refused by `readEarlier` (ticket_import.go:136-150). |
| M4 `--add` on other OpenSpec changes | Closed | Only changes this command made, whose only section is its own ADDED one. Test 5 has the REMOVED case. The Spec Kit reader has no such sections. |
| M5 an unchanged ticket changed the folder | Closed | It asks nothing and leaves the change's folder alone. §5 lists the P18 amendments. Test 13 covers tickets imported before and after P20. |
| M6 names and profiles that can't be warranted | Closed | The name rule is a subset of the connector's claim grammar (task.go:30) and of the slug rule (ids.go). It excludes `--` and `archive`. §4 covers a custom root and a missing owner or sponsor. Tests 6 and 15. |
| M7 a hook rewrites the words | Closed | Each committed file is compared with what was agreed. On a difference no task starts and both wordings are shown. Test 4 has a control. |

## HIGH

None.

## MED

**M1. Adding to an answer can lift a pattern an agent had dropped, under the person's name, without the person being shown it.**
- **The rule:** §3 says `--add`, `--off-limits` and a repeated `ticket confirm` show "the change's present answer" and that "what was there stays". It never says whether that means the file at HEAD or what is in force by P19 §2. Only the reviewer's line is defined by "in force".
- **Why they differ:** after an agent's commit drops `app.conf`, the file no longer holds it but P19 keeps it in force. P19 then treats any later commit by a person that writes the list without it as the person's removal (offlimits.go, `offLimitsFileAt`; CLI-INV-210).
- **Ran, same result under `specs/a-b/` and `openspec/changes/a-b/`:**
  1. A person commits `app.conf`: it is off limits.
  2. An agent-named commit writes `# proofbound:asked none`: still off limits, with one notice.
  3. A person's commit adds `db/**` to the file as it stands: `app.conf` is no longer off limits, and the notice is gone.
- **Harm:** a person who answers the question to protect more ends up removing a protection. They are shown "none", not "app.conf is still in force". From then on the hook lets an agent edit `app.conf`, and later reviews do not name it. This defeats P19's "only a person's own commit removes it".
- **Draft 3's guards miss it:** the "differs from HEAD" refusal passes because the agent's edit is committed. What remains is the `check` warning on the agent's commit, which is why this is MED and not HIGH.
- **Tests:** test 12 stops at the agent's commit. Test 13 keeps an answer nobody tampered with. Neither would catch this.

**M2. Test 14's "added after 1 of these 1 commits" cannot happen as described, and a list that is present but not in force has no defined line.**
- **Test 14:** a commit changes app.conf, then `--off-limits` commits the answer `app.conf`, and the review line must read "added after 1 of these 1 commits". §3 adds those words only when "the list at the reviewed commit holds an answer".
- **Ran:** the answer commit carries no claim, because only housekeeping is staged and the hook never stamps it. The one claiming commit is the earlier code commit, and its tree has no list.
- **Read:** `review draft` on the branch goes back to the last claiming commit (`resolveClaimingCommit`, starter.go). The line there is "no list". By §3's own rule the test's expected text is unreachable. A builder must either break the "reviewed commit" rule, which brings round 1's M2 back, or change the test.
- **The gap:** "1 of 1" does arise when the list is first committed together with the code. Then no pattern is in force (P19 reads the first parent), but the list at the reviewed commit holds patterns. None of §3's four rows fits: not "patterns of this change", not "says none", not "is empty", not "no list".
- **Harm:** the late-answer case round 1 asked about has no working control. In the same-commit case the reviewer's line is undefined, and the nearest rows would be false.

## LOW

**L1. Machine-key commits.** P19 counts a commit signed with an `ag-`, `fl-` or `ops-` key as not a person's, even when it names no agent. §3's "by an agent" and §2's warning look only at the name.

**L2. Invalid list.** A list with a bad line, which puts everything off limits under P19, has no row in §3's table.

**L3. Nothing to commit.** `--off-limits` or `--add` with an unchanged answer leaves the list file as it was. For `--off-limits` there is then nothing to commit, and the outcome is not stated. "`none` is refused once a pattern was typed" does not say whether patterns already on record count.

**L4. "Writes nothing, as today" for an unchanged ticket.** Today `ticket confirm` still rewrites the ticket record with a new read time and removes the draft. CLI-INV-226 promises only that no file *of the change* changes. Test 13's "changes no file" is stricter than both.

**L5. `[e]` at confirm.** The off-limits question comes before confirm's own, so an unchanged ticket edited with `[e]` becomes a changed one after the point where the question is asked.

**L6. Files a hook adds.** §2 compares the agreed files only. A hook that stages an extra file puts it in a commit the spec says "holds only these files".

**L7. "Who committed it".** §3 says the line tells who committed the list. The examples give only a commit id.

## Tried, and it held

- The off-limits answer is housekeeping in both folders, so it needs no claim and is never stamped, even with the task active (ran for `specs/`, read for `openspec/`).
- An agent's own commit does not lift a pattern in either format. Only the later person's commit in M1 does.
- For a whole-change review where code commits exist both before and after the answer, the in-force union (`unitArea`, area.go) gives patterns, and "added after N of M" can be computed.
- `off-limits.paths` in an imported change's folder does not disturb importing again: `folderPromises` reads only spec files, and confirm's printed `git add` takes the whole folder.
- A carelessly appended promise, for example after an open code fence, is caught by the pre-write read-back in both readers.
- §5's P18 amendments match the current CLI-INV-225, 226 and 230 rows. I found no other P18 or P19 row that draft 3 contradicts, apart from M1 above.
- `DEF-P20-SPEC-LOW-001` names the round 1 LOW findings the builder must read.

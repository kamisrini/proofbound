---
schema: vera.verdict.v1
verdict_id: p20-spec-round1-1c389bb
status: NEEDS_WORK
reviewed_commit: 1c389bbbebc56991bca76c001fda983c926e177d
findings:
  - finding_id: p20-spec-round1-1c389bb-H1
    severity: HIGH
  - finding_id: p20-spec-round1-1c389bb-H2
    severity: HIGH
  - finding_id: p20-spec-round1-1c389bb-M1
    severity: MED
  - finding_id: p20-spec-round1-1c389bb-M2
    severity: MED
  - finding_id: p20-spec-round1-1c389bb-M3
    severity: MED
  - finding_id: p20-spec-round1-1c389bb-M4
    severity: MED
  - finding_id: p20-spec-round1-1c389bb-M5
    severity: MED
  - finding_id: p20-spec-round1-1c389bb-M6
    severity: MED
  - finding_id: p20-spec-round1-1c389bb-M7
    severity: MED
  - finding_id: p20-spec-round1-1c389bb-L1
    severity: LOW
  - finding_id: p20-spec-round1-1c389bb-L2
    severity: LOW
  - finding_id: p20-spec-round1-1c389bb-L3
    severity: LOW
  - finding_id: p20-spec-round1-1c389bb-L4
    severity: LOW
  - finding_id: p20-spec-round1-1c389bb-L5
    severity: LOW
  - finding_id: p20-spec-round1-1c389bb-L6
    severity: LOW
  - finding_id: p20-spec-round1-1c389bb-L7
    severity: LOW
  - finding_id: p20-spec-round1-1c389bb-L8
    severity: LOW
  - finding_id: p20-spec-round1-1c389bb-L9
    severity: LOW
  - finding_id: p20-spec-round1-1c389bb-L10
    severity: LOW
  - finding_id: p20-spec-round1-1c389bb-L11
    severity: LOW
artifact_path: docs/verification/verdicts/p20-spec-round1-1c389bb.md
artifact_sha: 88101746c73f40b78d707eba5f0792207fc2b7dbafd4a63f9e249748fdff43a2
---
## Provenance
Non-author review (Law 9), spec round 1 of 2 (Law 11), by a subagent that did not write the spec, 2027-01-01.
Reviewed: `docs/plans/p20-plain-promise-spec.md` draft 2 at the commit above, against the decision record, the
intent records and the code it builds on. "Ran" means in a throwaway repository, with files and plain git standing
in for the command, which does not exist yet; `sync`, `check` and the database were not run. "Read" means from code.

## HIGH

**H1. `--add` can commit a change to an existing promise that the person never saw, under the person's name.**
- **Rule in the spec:** §2 "Adding to a change" keeps other text "byte for byte", and the commit "holds only these files". Both are relative to the working tree. Nothing covers a spec.md or off-limits.paths that already has uncommitted edits. "Work already begun" speaks only of code files, and §4 has no row for it.
- **Ran:** FR-001 was committed as "Refunds need two approvals". An uncommitted edit made it "one approval". I then appended FR-002 and ran `git commit --only -- specs/a-b/spec.md`. The commit, by the person and with no agent named, held both the FR-001 rewording and the new FR-002.
- **Harm:** the question is only required to show the new sentence. An agent can reword a promise, suggest `--add`, and have the person's yes commit the rewording. The CLI-INV-230 style warning stays silent because the commit names no agent.
- **Same hole:** `promise --off-limits <change>`, when off-limits.paths has uncommitted edits.
- **Tests:** test 5 would pass with this defect, since the text is byte for byte what was on disk.

**H2. `--off-limits <change>` on a spec that is not committed yet makes audit control C7 pass falsely.**
- **Rule in the spec:** §3 says it "commits only that file". `task start` recommends it for specs written by hand or by a tool, which are often still untracked at that point.
- **Why it breaks C7:** C7 ("Each claimed spec existed before the code that claims it") only asks whether the change's folder is in the parent commit (audit.go `specInParent`, and `specDirsAt` in area.go).
- **Ran:** I committed only specs/new/off-limits.paths, with spec.md and tasks.md untracked. I then put spec.md, tasks.md and code in one commit claiming `sdd:new`. `specInParent` returned true. Without the off-limits commit the folder is absent from the parent, which is the case C7 reports as an exception.
- **Harm:** words written together with the code are reported as agreed before it. §4 covers only `--add` for a missing or unreadable spec, and no test covers this.

## MED

**M1. "(asked)" can be shown when nobody was asked.**
- The review line reads a comment that any commit can write.
- **Ran:** with no task active, the pre-tool-use hook allows an agent's Write to specs/forged/off-limits.paths. With a task active it refuses.
- **Ran:** an agent-named commit replaced `# proofbound:asked` / `app.conf` with `# proofbound:asked none`, and the hooks accepted it. `app.conf` stays in force by P19 §2. So "none beyond the project's list (asked)" would be false twice: nobody answered, and a pattern is in force.
- The §2 warning depends on the `proofbound:promise` line in spec.md, which hand-written specs answered through `--off-limits` do not have.
- An agent that copies the format of a neighbouring change would do this by accident. P18 avoided the same claim ("accepted at the terminal", never "a person accepted").
- Test 12 has no case for it. Also undefined: what the line says for a list with no marker and no pattern.

**M2. An answer given after code started looks as if it applied to that code.**
- `task start` prints its line but does not block, so code commits before the answer are the expected case for `--off-limits`.
- **Ran:** a commit changed app.conf, and a later commit added the answer `app.conf`. For the first commit, `commitArea` gives no patterns and prints "area: not declared by a-b". At HEAD, app.conf is off limits.
- §3 does not say at which revision the new review line is read. Read at HEAD, the reviewer sees "off limits: app.conf" above a commit that changed app.conf, with no entry to decide.
- The spec does not tell the person that earlier commits are not covered. Test 11 covers only the good order.

**M3. `--add` on a change imported from Jira breaks importing that ticket again.**
- P18 keeps its own numbers and retirements in `.proofbound/tickets/<key>.json`. §4 does not refuse such a change.
- **Ran:** a ticket record for FR-001 and FR-002, with FR-003 added to the spec. `ticket import SHOP-123` at a terminal stopped with "specs/shop-123 holds FR-003, which no import wrote; move it to a change of its own…".
- **Read:** on OpenSpec the written name `shop-123 promise 3` also fails `openSpecNumberRE`, which needs an upper-case key, so it stops the same way.
- **Read:** numbers retired in the ticket record but never committed to the spec are invisible to §2's "highest the spec ever had", so "a number for life" (CLI-INV-226) can break.

**M4. `--add` is not defined for an OpenSpec change that the command did not write.**
- An OpenSpec change can hold several `specs/<capability>/spec.md` files, each with ADDED, MODIFIED, REMOVED and RENAMED sections. §2 says only "appends with the next number". It does not say which file or section, or what the "highest number" is when requirements have ordinary names.
- **Ran:** appending at the end of a delta whose last section is REMOVED, `sdd.ReadPromises` returns the exact words but as `O-REM-ADD-CSV-PROMISE-2`, a removal. A read-back that compares number and words, as P18's `readsBack` does, accepts it.
- Spec Kit has no such case. Test 5 does not separate the formats.

**M5. Importing an already-imported, unchanged ticket now changes the change's folder.**
- §3 makes `ticket confirm` write off-limits.paths on every confirm, and every ticket imported before P20 has none.
- This contradicts CLI-INV-226 ("changes no file of the change when the ticket is unchanged"), P18 §5 and P18 test 8 ("reading an unchanged ticket again changes no digest a review names").
- **Ran:** the sdd `manifest` over the folder differs once the file is added, so the change-intent digest that reviews name is different at HEAD.
- It also contradicts P18 §9.3 and CLI-INV-225 ("asks only confirm's one question", "asks once").
- P19 listed what it amended. P20 has no such list. Test 13 covers only a change that already has an answer.
- `--off-limits` on an already reviewed change has the same digest effect, and its question does not say so, though `--add`'s does.
- **Limit of the harm (read):** existing warranties resolve at their own commit, and `report drift` compares promises, not digests. So I found no verdict that flips.

**M6. A promise can be committed and its task started under a name or profile that can never be warranted.** The spec gives no rule for `--name`, and §4 has no row for these cases.
- **Upper case, dot or underscore.** Ran: `task start Order_V2` is accepted and the hooks stamp and accept `Intent: sdd:Order_V2`. Read: the git connector binds only `^sdd:[a-z0-9][a-z0-9-]{1,99}$`, so the claim does not bind.
- **One character.** Ran: the provider's `slug` gives `slug-too-short`. A one-letter sentence reaches this by the default rule.
- **`--` in the name.** It is reserved for slices, and `task start` refuses it, but only after the commit.
- **`archive` on OpenSpec.** Ran: `task start archive` is accepted. Read: the provider skips that folder.
- **Profile.** Read: an owners or sponsors rule that does not cover the path gives `owner-uncovered` or `sponsor-uncovered`, and a changes root other than the default is not read at `specs/`. The in-memory read-back parses only the file's text, so it catches none of these. P18 refuses a custom root (`ticketKit`) and guarantees a claimable name (CLI-INV-224).

**M7. The committed words can differ from the words agreed to.**
- The read-back happens only before writing, but §2 runs the repository's hooks.
- **Ran:** a pre-commit hook that rewrites and re-adds the file, as formatters do. `git commit --only` returned 0, HEAD held "it shall cost 10% less" where "it costs 10% less" was agreed, and the working tree was left `MM`.
- As written, the command would then print success and start the task. This breaks O-1's "word for word". Test 4 covers only a hook that fails.

## LOW (record only)

- **L1.** Default OpenSpec ids are opaque. Names over 28 characters are cut and hashed: the spec's own example style gives `O-ADD-AN-ORDER-OF-100-ITEMS-F58C78`, `…-617E40`, `…-D92C18`. They are hard to tell apart in a review or in `--promises`. Jira's short names avoid this.
- **L2.** A typed pattern starting with `#` is a comment under the list's grammar: no error, no protection (ran). §3's "checked by the file's own rules" would accept it.
- **L3.** `no`, `n`, `nothing` or `y` are valid patterns, so a natural "no" becomes a pattern with only a "matches no file" note.
- **L4.** A cherry-pick in progress is not in §4. Ran: "fatal: cannot do a partial commit during a cherry-pick", and the printed commands to finish would fail too.
- **L5.** New files need `git add` before a partial commit (ran: "pathspec did not match"). After a refused commit they stay staged and can enter someone's next commit. The spec says only "the files stay".
- **L6.** `task start` clears a person's `task allow --off-limits`. `--add` during this change's own task restarts it and silently ends that yes.
- **L7.** After `ticket confirm` but before its commit, `task start` would say "nobody has said" although the person just answered. The existing not-in-force warning prints as well.
- **L8.** "Importing again… asks only whether it still holds" does not say what a "no" does.
- **L9.** The agent warning is keyed to a line in spec.md. An agent commit that removes the line may escape it. P18 handles the matching case of a removed record.
- **L10.** docs/releases/p18/demo-jira.sh feeds a single `y` to `ticket confirm`, and the new question comes first. That script and the P18 guide are not in §5.
- **L11.** In a shallow clone, or when the number was used on another branch, "the highest ever on this branch" can reuse a number.

## Tried, and it held

- A partial commit with other files staged held only the named files, left `price.sh` staged, and passed both Proofbound hooks with no claim. off-limits.paths under specs/ counts as housekeeping.
- Hostile sentences on both readers (`**`, a second `FR-002:`, code fences, `<!--`, leading `#`, `### Requirement:`, `~~~`, outer spaces): each read back exactly or differed detectably, so the pre-write refusal works. OpenSpec loses words on a fence, `#` or `###`, and the comparison catches it.
- The `<!-- proofbound:promise -->` line at the top changes neither reader's result.
- `# proofbound:asked` and `# proofbound:asked none` are valid under today's list grammar and add no pattern.
- With the answer committed first, patterns are read at the code commit's first parent, as §3 needs. `task check` names the file.
- An agent's commit that drops a pattern does not lift it, and a notice says so.
- Quick Tasks refuse to start in a repository with the full setup, so they are not a way around the question for teams.
- CLI-INV-231's terminal check can be reused as it is.
- The VD, BD, BR and CI records agree with the spec on scope and on the owner's words.

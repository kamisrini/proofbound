---
schema: vera.verdict.v1
verdict_id: p18-spec-round1-eb24e9e
status: NEEDS_WORK
reviewed_commit: eb24e9e45e5f080f2b4b1b1136ff5e412e3c7cb5
findings:
  - finding_id: p18-spec-round1-eb24e9e-H1
    severity: HIGH
  - finding_id: p18-spec-round1-eb24e9e-H2
    severity: HIGH
  - finding_id: p18-spec-round1-eb24e9e-M1
    severity: MED
  - finding_id: p18-spec-round1-eb24e9e-M2
    severity: MED
  - finding_id: p18-spec-round1-eb24e9e-M3
    severity: MED
  - finding_id: p18-spec-round1-eb24e9e-M4
    severity: MED
  - finding_id: p18-spec-round1-eb24e9e-M5
    severity: MED
  - finding_id: p18-spec-round1-eb24e9e-M6
    severity: MED
  - finding_id: p18-spec-round1-eb24e9e-M7
    severity: MED
  - finding_id: p18-spec-round1-eb24e9e-M8
    severity: MED
  - finding_id: p18-spec-round1-eb24e9e-M9
    severity: MED
  - finding_id: p18-spec-round1-eb24e9e-M10
    severity: MED
  - finding_id: p18-spec-round1-eb24e9e-L1
    severity: LOW
  - finding_id: p18-spec-round1-eb24e9e-L2
    severity: LOW
  - finding_id: p18-spec-round1-eb24e9e-L3
    severity: LOW
  - finding_id: p18-spec-round1-eb24e9e-L4
    severity: LOW
  - finding_id: p18-spec-round1-eb24e9e-L5
    severity: LOW
  - finding_id: p18-spec-round1-eb24e9e-L6
    severity: LOW
  - finding_id: p18-spec-round1-eb24e9e-L7
    severity: LOW
  - finding_id: p18-spec-round1-eb24e9e-L8
    severity: LOW
artifact_path: docs/verification/verdicts/p18-spec-round1-eb24e9e.md
artifact_sha: 861793054ab6d4942948f42349fd84caf9ed3b62f0c044d4a9de0d1d18feb5b3
---
## Provenance
Non-author review (Law 9), spec round 1 of 2 (Law 11), by a subagent that did not write the spec, 2026-12-31.
Reviewed: `docs/plans/p18-jira-promises-spec.md` draft 2 at the commit above, against the decision record, the
intent records and the code it builds on. "Tried" means in a throwaway repository with a binary built from that
commit, using `sync all` and `report intent`. Code paths are under `kernel/internal/`.

## Findings
- **H1**: A criterion "worded as written" can lose its words, or remove other promises, with no message. Section 4
  says only "`- **FR-001**: …` lines" and "that tool's format". Tried:
  - Spec Kit, a three-line Given/When/Then with unindented lines: the promise is "Given a signed-in buyer".
  - Spec Kit, a nested list with a blank line in it: everything after the blank line is gone.
  - Spec Kit, a criterion with an unclosed code fence: FR-002 and FR-003 after it are not promises, and no skip is printed.
  - Spec Kit, a second line starting `- **fr-1a**`: the whole change is unreadable (this one is reported).
  - OpenSpec reads only the first line of a statement (`connector/intent/sdd/parse.go`, `parseDeltaMasked`):
    "Sellers can pause a listing," lost "except while a bid is open.", and a Given/When/Then kept only its Given.
  - OpenSpec ids come from the requirement's name, which the spec never says how to choose. A name with no ASCII
    letter or digit makes the change unreadable (`empty-name-part`).

  Section 3 makes Given/When/Then blocks one item, so this is an ordinary case. A review and a warranty would then
  cover a shorter promise than the one printed at confirm. Section 3 also has no rule for a nested list item.
- **H2**: The credential goes to whatever site `.proofbound/jira.json` names (section 7), and nothing says that value is
  checked when read or who may have set it. A branch or an agent's commit that changes the site receives the person's
  e-mail and API token at the next `ticket diff` or `import`. The redirect rule does not help: this is the first host.
  Breaks section 7's own aim and O-3 ("never sent to another host"). The repository already treats a committed
  setting of this kind as untrusted unless a person set it (`cli/agentreview.go:100-133`).
- **M1**: "The project's command" that receives the ticket is not located: no file, field or default is named, and
  `jira.json` is described without one. If it is `agent-review.json`, that command was set up for another prompt and
  answer schema (`cli/agentreview.go:172`), and its rules are tied to a reviewed commit, which an import does not have.
  The spec says only that the import "names the command"; the agent reviewer shows it word for word with the commit that
  set it, and ignores an agent's version, after a HIGH finding (`agent-reviewer-spec.md` sections 11 and 12, F1).
- **M2**: The ignore rules are wrong in both directions. Tried: after `init speckit`, `git add .proofbound/jira.json` is
  refused by `.proofbound/*` and `git add -A` leaves it out silently (`cli/starter.go:95`, `:151`), so a team never shares
  it. In a repository with a profile but no such line, which section 2 "leaves as it is", `git add -A` stages
  `.proofbound/drafts/`, which holds comment text, although section 2 says git ignores it. Same class as P19 round 1 H1.
- **M3**: "`ticket.json` ... changes no digest a review signs" (section 4) is false. The change intent's digest covers every
  file in the folder (`connector/intent/sdd/build.go`, `buildChange`; `provider.go:104`), and a sealed verdict names that
  digest (`cli/starter.go:551`, `:853`). Tried: changing only the read time in `ticket.json` moved it from `d7ca80e1…` to
  `c2f7c8d9…`. Every re-confirm with unchanged promises therefore makes a new change-intent revision.
- **M4**: Importing again has no rule for ids or earlier answers. Tried: with a slice listing FR-002, inserting one
  criterion and renumbering turned the slice's promise from "Users can export." into "Admins can delete users.", with no
  message. Nor does the spec say what happens to hand-written promises, rewordings and accepted suggestions, which are not
  in the ticket's criteria and so could be lost by the procedure section 5 prescribes.
- **M5**: `ticket diff` can say "as imported" after a comment changed what was promised. Section 5 compares "the current
  criteria"; whether comments, or comments the import did not read, are in the SHA-256 is not stated. Section 3 says
  people change promises in comments "and rarely update the criteria", so the likeliest change is the one not covered.
- **M6**: "A comment that instructs the model can at worst cause a bad suggestion" is not true: it can also make the model
  leave a real change out. With a model, nothing tells the person which or how many comments gave no suggestion (only the
  no-model path counts unread comments), so the omission is invisible; O-1 says "losing none silently". The person is also
  not told who wrote a comment or shown the whole of it, so an outsider's comment, or a quote cut before its "not", looks
  like a product owner's decision.
- **M7**: The spec says it implements O-1, but O-1 reads "nothing becomes a promise until a person has decided every
  item", and the change intent excludes any "promise without a person's decision". The 2027-01-01 amendment changed the
  decision record, not these. Built as written, O-1 cannot be judged satisfied. Section 10 point 1 also still wants a
  semicolon split offered "for a person to confirm", against section 3.
- **M8**: Section 10 says the epic report "must list the parents' criteria and let a person mark which story covers each".
  Sections 2, 6 and 9 have no such thing, and section 6 says the report "changes nothing". Criteria held only by a parent
  would be in no promise, and neither the import nor the report would say so.
- **M9**: How a person answers is not defined: a prompt, a flag or an edit of the draft, whose format is not given. So
  "none is kept without an explicit answer" (test 2) cannot be derived, and a coding agent can edit the draft and run
  `ticket confirm`, after which `ticket.json` records a promise "a person kept". The only signal, the agent-commit warning,
  covers just "the commit that adds the folder": a later `--update` or edit committed by an agent gives none.
- **M10**: No rule covers control characters in ticket, comment or model text, all of which is printed for the person to
  decide on. An escape sequence in a comment can hide or rewrite the lines being answered. The repository guards other
  outside text for this reason (`cli/cli.go:867`, `printableUnit`); no test in section 9 mentions it.
- **L1**: Comments restricted to a role or internal to a service desk are sent and may be committed without being marked.
- **L2**: How long a draft, with its comment text, stays on disk after confirm is not stated.
- **L3**: A coding agent started from the same shell inherits the token variables; only runs Proofbound starts are cleaned.
- **L4**: `--update` and `--breaks` are used in sections 6 and 8 but are not in section 2's command list.
- **L5**: The key's format is not checked before it becomes a folder name and part of a URL.
- **L6**: Section 10 still lists points 4, 5 and 6 as open although the owner decided them.
- **L7**: A Spec Kit profile with another root or sibling file than `specs` and `tasks.md` would not load these files.
- **L8**: No limit is given for the prompt's size, and the question before sending does not mention cost.

## Checked and sound
Loading: a folder named `shop-4` with one-line promises, `tasks.md` and `ticket.json` loads through the Spec Kit reader; an
OpenSpec change with `ticket.json` beside it loads, and `task start shop-1` accepts the key alone. "Not promised" as a
plain list is not read as promises in either format. The requirement's own digest does not move with `ticket.json`.
Proofbound's own runs of an agent, tests and locks drop `PROOFBOUND_*` (`cli/tests.go:230`), so the token names fit. The
owner comes from the profile as stated. No Jira call at `check` time is consistent across the spec and the decision.

## Not checked
No Jira site, Atlassian documentation or model was contacted, so the API paths, hierarchy levels, token scopes and the trial's
numbers are taken as written. OpenSpec's own validator was not run on the files. No full review-to-warranty run, kernel
tests, demos or `make check`.

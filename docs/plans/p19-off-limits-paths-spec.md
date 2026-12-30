# Spec: off-limits paths (P19)

**Status:** draft 3, 2026-12-30. Owner approved building it (2026-12-30). Both budgeted rounds are used:
`docs/verification/verdicts/p19-spec-round1-141e872.md` (1 HIGH, 9 MED) and
`docs/verification/verdicts/p19-spec-round2-3fe9841.md` (4 MED), all answered here (§7). The answers to
round 2 were not reviewed as spec text; the code review judges them as built.
Decision: `VD-p19-off-limits-paths-2026-12-30`. Intent: `CI-off-limits-paths-9k29tm` (implements
`BR-off-limits-paths-k5u4p7` O-1, O-2).

## 1. The two lists

| | `scope.paths` (today, unchanged) | `off-limits.paths` (new) |
|---|---|---|
| Says | what this change may touch | what no change may touch without a person's decision |
| Where | the spec's folder | `.proofbound/off-limits.paths` for the project; `off-limits.paths` in a spec's folder adds to it |
| Use it when | the files are known | they are not |

Same grammar as `scope.paths` (CLI-INV-52), but patterns match **without regard to letter case**: on macOS
and Windows `SRC/Payments/x` is the same file, and a fence must not open on spelling.

```text
# .proofbound/off-limits.paths
src/payments/**
db/migrations/**
docs/legal/**
```

**Never off limits, whatever a pattern says:** `.proofbound/`, `gates/`, `docs/verification/`,
`docs/warranties/`, `openspec/` and `specs/`. Proofbound's reviews, warranties and specs are written there;
`.proofbound/` and `gates/` have their own guard (CLI-INV-84).

## 2. Which patterns are in force at a commit

**Once a pattern is committed, only a person's own commit removes it.** At revision R, a pattern counts when

- the list at R holds it, or
- any earlier version held it, and no person's later commit wrote the list without it.

It does not matter who added it: a list an agent wrote for its person holds against the next agent. An
agent's commit that shortens or deletes a list changes nothing. Neither does a merge, whoever makes it, so
the walk uses git's full history (the default walk skips a version a merge left out). Merging a branch older
than a person's removal does not bring the pattern back. A notice names each pattern still in force that the
list no longer holds, and says how a person removes it: any edit of their own to the file that leaves it out. (O-2's "ignored" is read so: what an agent's version
leaves out is ignored.)

- **A person's commit** names no coding agent, and its signature holds no key that was ever declared as an
  `ag-`, `fl-` or `ops-` key by R. The key is read from the signature itself, so retiring a key, or a machine
  without `ssh-keygen`, changes no answer.
- **The limit, stated plainly:** an agent that commits under the person's git identity with no trailer and no
  key looks like the person. So audit control C6 lists **every** commit that changes a list, whoever made
  it, for a person to answer for, as it does for `tests.json`.
- A spec's list is looked for wherever its `scope.paths` could be, including the places it was before
  (`areaCandidates`), so archiving or moving the folder drops nothing.
- **R is the commit's first parent**, never the commit itself. For a review of the whole change, a pattern in
  force at the base, at any covered commit's first parent or at C's first parent counts. `scope.paths` keeps
  CLI-INV-53's rule for both kinds of review.
- **An invalid list puts everything off limits, and can still be sealed.** When the list at R, or the one a
  person last committed, has a bad line, every changed file outside the exempt folders is listed, and the
  reason names the file and line. A reviewer can accept each, so fixing the typo later never leaves a commit
  that cannot be reviewed. The valid lines keep counting, so breaking a list frees nothing. (An invalid
  `scope.paths` still refuses, as today.)

## 3. Which files are outside

A changed file is outside when a pattern in force matches it, or when every claimed change has a
`scope.paths` and it excludes the file. Off limits wins.

| Lists | Outside |
|---|---|
| neither | nothing: "area: not declared", as today |
| `scope.paths` only | as today |
| off-limits only | what it matches |
| both | what it matches, and what `scope.paths` leaves out |

- **Specs, docs and Markdown** need no claim today and are never outside a `scope.paths`. When an off-limits
  pattern matches one, both exemptions end: a commit that changes it with no claim is UNCOVERED in `check`,
  is refused by the `commit-msg` hook, and may be waived as any other (CLI-INV-56..58). A bad line
  puts no other doc under a claim, and frees none a valid pattern covers.
- **Off-limits files are always named.** Their entries come before the `scope.paths` ones and never fold into
  "and N more hunks in other files". When they alone pass the 200 cap, each such file gets one entry,
  "N changed places", instead of one per place; a review of the whole change does the same instead of refusing.

## 4. Where it shows

- **Review** (draft, seal, bench, agent reviewer, whole change): each entry is decided as an out-of-area line
  is (CLI-INV-54). What is printed says which rule: `off limits (src/payments/**)` or `not in scope.paths`.
  The AREA record's format does not change.
- **Audit C10:** a change is judged when it has a `scope.paths` **or any off-limits entry**. An entry with no
  signed accept from someone independent (CLI-INV-55) is an exception, including when there is no
  `scope.paths`. An `ag-` or `ops-` key's accept never counts, for either list. An `fl-` accept never counts for an off-limits entry, precedent or not.
- **Audit C6** lists every change to either list file.
- **Claude Code hook:** with a task active, an edit to an off-limits file is refused, with or without a
  `scope.paths`, docs included. With no task, an off-limits doc is refused as code is (CLI-INV-99). The lists
  are read at HEAD by §2. An invalid list refuses every code edit. A spec's own list is guarded from agents'
  file tools while a task is active, as `.proofbound/` is.
- **A person's yes:** `proofbound task allow --off-limits <pattern>` opens the hook for the active task only,
  spec task or Quick Task. The refusal tells the agent to stop and ask, and does not name the command. The
  command refuses to run inside Claude Code's shell (`CLAUDECODE` set). The pattern is kept with its time in
  the git directory, guarded as the Quick Task's file is, and ends with the task. It opens the hook and
  nothing else: `task check` still counts the file as outside, and a review still decides its lines. It is
  guidance, since an agent can clear the variable, so no report says who gave the yes.
- **Quick Task:** the project list at its base and at HEAD applies by itself, `--observe` included; `--not`
  adds to it. `task check` names the files, spec tasks included, and says which were opened for this task, and when.
- **Fast lane:** any off-limits entry sends the change to a person; no precedent stands in. **Behavior locks:**
  a commit that touches an off-limits file is never accepted by a lock.
- **A list that is not in force is said out loud.** `init` and `keys init` add `!.proofbound/off-limits.paths`
  to `.gitignore` (they ignore the rest of `.proofbound/`). When a list file is in the working tree but
  missing from HEAD or different there, `task start` and `review draft` print one line: it is not in force
  until committed; and, when git ignores it, how to fix that.
- **`init`** writes no list and prints one line on how to make one.

## 5. Not in this phase

A picker or editor for the list in the browser; suggesting patterns; a list shared between repositories.

## 6. Tests (each with a neutral control that stays inside)

1. §3's four rows; letter case; the exempt folders under a `**` pattern.
2. A commit that edits the list and a listed file is judged by the list before it.
3. An agent's commit that shortens or deletes a list changes nothing and is named, whether a person or an
   agent wrote the pattern, for the project's and a spec's list; an `ag-`-signed one with no agent name too; a
   merge that keeps an old copy too. A person's removal counts, and merging an older branch does not undo it.
4. An archived spec folder keeps its list.
5. Invalid list: everything is listed, the seal accepts it once decided, the hook refuses, a doc under a
   valid pattern still needs a claim and another does not.
6. Whole change: a pattern added after the base counts; one a person removed after the base still counts;
   `scope.paths` narrowed after the base still counts.
7. An unclaimed commit to a listed doc is UNCOVERED and refused by `commit-msg`; an unlisted doc is not.
8. Over 200 outside hunks sorting before it, the listed file is still named; over 200 listed hunks, one entry
   per file.
9. C10 with no `scope.paths`: no record, unsigned, signed by the author, `fl-`-signed (exceptions); signed and
   independent (held). C6 lists a list change.
10. Hook: listed file refused with no `scope.paths`, with one that allows it, for a doc, and with no task;
    `task allow --off-limits` opens it for that task only, is refused in the agent's shell, and the review
    still names the lines.
11. Quick Task: project list with `--allow` and with `--observe`; `task check` names it.
12. Fast lane with a matching live precedent, and a behavior lock whose area holds the file: both go to a person.
13. `init` then `git add -A` stages the list; an older `.gitignore` is repaired by `keys init`; the
    not-in-force line prints.
14. With no list anywhere, the existing area, hook, check, lane and lock tests pass unchanged.

**Payoff (Law 11):** `docs/releases/p19/demo-off-limits.sh`, on Spec Kit and OpenSpec: an agent's edit to
payments is refused, the change is then made by shell, and the review names it.

## 7. What this amends, and round 1

Amends CLI-INV-33, 53, 54, 55, 69, 99, 150, 163, 184, 190, 191 and C6's file list; adds invariants from
CLI-INV-210.

| Finding | Answer |
|---|---|
| H1 git ignores the list | §4, not in force; test 13 |
| M1 unclaimed docs | §3, first bullet; test 7 |
| M2 whose commit | §2, person's rule, limit and C6; tests 3, 9 |
| M3 a spec's own list | §2 applies to both files; §4 hook; tests 3, 4 |
| M4 whole change | §2, R; test 6 |
| M5 invalid list traps | §2, last bullet; test 5 |
| M6 no way to say yes | §4, a person's yes; test 10 |
| M7 audit | §4, C10 and C6; test 9 |
| M8 the cap hides files | §3, last bullet; test 8 |
| M9 missing tests | §6 |
| L1, L2 | §2 (an agent's additions count), §1 (letter case) |
| L3, L4 | recorded, left |
| Round 2: N1 patterns agents added | §2, first rule; test 3 |
| N2 breaking the list frees docs | §2, invalid list; test 5 |
| N3 a merge drops a pattern | §2, full history; test 3 |
| N4 the refusal teaches the command, and "a person" did it | §4, a person's yes; test 10 |
| R1, R4, R5 | done: `keys init` asks about this file too; `docs/warranties/`; one signature read per list commit |
| R2, R3, R6 | recorded, left |
| Code review: C1 an agent's key accepts | §4, Audit C10 |
| C2 a retired key, no `ssh-keygen` | §2, a person's commit |
| C3 long histories | one walk of the history for a command, not one for each commit |
| C4 byte-order mark | ignored at the start of either list; anywhere else the line is bad |
| C5 a submodule at `dir/` | off limits, a trailing `/` covers the path itself too |
| C6 the notice could not be followed | §2, the notice |
| L1 to L7 | recorded, left (`DEF-OFF-LIMITS-LOW-001`) |

# Spec: a promise in plain words (P20)

**Status:** draft 4, 2027-01-01. The owner approved draft 1 with both recommendations (§8) and one change: what
the agent must not touch is asked every time, and "none" is an answer (§3). Both budgeted rounds are used:
`docs/verification/verdicts/p20-spec-round1-1c389bb.md` (2 HIGH, 7 MED) and
`docs/verification/verdicts/p20-spec-round2-db4ee08.md` (2 MED), all answered here (§9). The answers to
round 2 were not reviewed as spec text; the code review judged them as built
(`docs/verification/verdicts/p20-code-review-517a00f.md`: 1 HIGH, 4 MED, fixed; CLI-INV-237, 240, 241, 242 say how). The LOW are `DEF-P20-SPEC-LOW-001`,
to be read before building. Contract rows: CLI-INV-235..243.
Decision: `VD-p20-plain-promise-2027-01-01`. Intent: `CI-plain-promise-pgnveq` (implements `BR-plain-promise-2udsbe` O-1, O-2, O-3).

**Builds on:** the promise formats ([promises.md](../promises.md)), the sdd profile and its owners, tasks
(CLI-INV-34), off-limits paths ([P19](p19-off-limits-paths-spec.md)), and what P18 already has for writing a promise and reading it back (CLI-INV-225, 231).

## 0. The problem and the boundary

A team without Spec Kit, OpenSpec or Jira can use Proofbound today only by writing two files by hand in the
right shape and folder, committing them, and starting a task under the same name. One missing file, and the
spec is silently not a change. This adds one command that does it from a sentence.

**What it is not:**
- Not a warranty without a promise. The sentence is the promise; what is removed is the need to know the files.
- Not a lighter review. Keys, a reviewer who is not the author, and the verdicts stay as they are.
- Not a judge of the sentence. A vague one makes a vague promise, and the reviewer can mark it unclear.
- Not a model. Nothing is rewritten, suggested or sent anywhere.
- Not a second spec format. What it writes is an ordinary change, which a person can go on editing by hand.

## 1. The command

```text
proofbound promise "<sentence>" ["<sentence>" ...] [--name <change>] [--allow '<pattern>' ...] [--not '<pattern>' ...]
proofbound promise --add <change> "<sentence>" ["<sentence>" ...] [--not '<pattern>' ...]
proofbound promise --off-limits <change>
```

```text
$ proofbound promise "An order of 100 items or more costs 10% less" --allow price.sh --allow 'tests/**'

What must the agent not touch for this?
  Always off limits here (.proofbound/off-limits.paths): db/migrations/**
  Type a path or pattern and Enter, one at a time; `done` when finished; `none` if there is nothing more.
> app.conf
> done

New change: an-order-of-100-items
  FR-001  An order of 100 items or more costs 10% less
May change: price.sh, tests/**
Must not touch: app.conf, and the project's list: db/migrations/**
Will write and commit:
  specs/an-order-of-100-items/spec.md
  specs/an-order-of-100-items/tasks.md
  specs/an-order-of-100-items/scope.paths
  specs/an-order-of-100-items/off-limits.paths

Make this promise? [y] yes   [n] no   [e] change the words   [r] rename the change   [o] change what is off limits
```

On yes: the files are written, committed alone, and the task is started. It then prints the commit, the task
line `task start` prints, and that someone other than the author reviews it when the code is done.

## 2. Rules

**The words.** One sentence is one promise, on one line: line breaks become spaces and nothing else changes.
A hidden or control character is refused, as in P18. Before anything is written the files are read back in
memory with the reader `sync` uses. Unless that gives exactly these promises, it refuses and writes nothing.

**The name.** Without `--name`: the first five words, lower case, other characters than `a-z` and `0-9` turned
into single hyphens. If that leaves less than two characters, it asks for `--name`. A name, given or made, must
be one a commit can claim and the record can bind: `a-z`, `0-9` and single hyphens, 2 to 100 characters, starting
and ending with a letter or digit, and not `archive`. So `Order_V2` and `a--b` are refused before anything is
written. A name that exists, in either folder or the archive, is refused, naming `--add` and `--name`; it never
picks `-2` by itself.

**The allowed paths.** `--allow` writes the change's `scope.paths`, by that file's own rules. Without it there is
no such file, the question says "May change: anything not off limits", and nothing else differs from today.

**Adding to a change.** `--add` works on a change this command made: its spec holds the `proofbound:promise`
line (below) and, on OpenSpec, its only section is the ADDED one this command wrote. Any other is refused, saying
where to add the promise instead: an imported one through `ticket import`, whose record keeps its own numbers, and
one written by hand or by a tool in its own file.
- It takes the next number, above the highest that spec ever had in any commit on this branch or has now.
  Other text stays byte for byte.
- **Nothing unseen is committed.** When any file in the change's folder differs from HEAD, staged, unstaged or
  untracked, `--add` refuses and names it. Otherwise a promise reworded in the file by someone else would go in
  under this person's yes.
- An existing review no longer covers the change, as with any edit; the question says so. Rewording and removing
  are done in the file.

**The format** is the profile's:

| Profile | Written |
|---|---|
| Spec Kit | `specs/<change>/spec.md` with `- **FR-001**: …` lines, and `tasks.md` with one line |
| OpenSpec | `openspec/changes/<change>/proposal.md`, and `specs/<change>/spec.md` under it with `### Requirement: <change> promise 1` |

OpenSpec's own `validate` may also want SHALL, MUST or a scenario. None is added: nobody agreed to it.

**A person answers.** The question needs a terminal, and no flag answers it (CLI-INV-231). Run without one, as a
coding agent does, it writes nothing and prints the same command for the person to run. So an agent can
propose the words, and a person says yes. This is a speed bump, not proof: an agent can drive a terminal.

**The commit.** It holds only these files; other staged work stays staged and out of it. It is made under the
person's own git identity, with the repository's hooks and signing. A hook may rewrite files, so afterwards each
file in the commit is compared with what was agreed. If one differs, no task is started: it shows both wordings,
says the commit holds words nobody agreed to, and leaves the commit for the person to keep or undo. If git refuses it, the files stay, no task
is started, and the commands to finish by hand are printed.

**Work already begun.** If code files have uncommitted changes, the question says so and names up to five: the
promise will come before their commit, but not before the work. It does not refuse.

**An agent's hand in it.** The spec carries one comment line, `<!-- proofbound:promise -->`. A commit that names
an agent and changes a folder that holds that line before or after it gets the warning P18 gives imported promises
(CLI-INV-230). So does one that changes an `off-limits.paths` holding `proofbound:asked` before or after. Neither
changes a verdict.

## 3. What must the agent not touch

**Asked every time a change is made from here, never skipped** (owner, 2027-01-01). People rarely know every file
a change needs, but they usually know what must stay alone. There may be nothing, and then a person says so.

- **The question** shows the project's list in force at HEAD (P19 §2), or "This project has no list yet". An empty
  line is not an answer: it asks again. `none` is refused once a pattern was typed; `done` is refused before one.
- **Each pattern** is checked by `off-limits.paths`' own rules as it is typed. One that matches no file in the
  repository is accepted with a note, since a typing mistake would protect nothing. One that falls in a folder P19
  never protects is refused, with the reason.
- **The answer is committed** as `off-limits.paths` in the change's folder, in the same commit as the promise, so
  it is in force before the first code commit:
  - patterns: one a line, after a first line `# proofbound:asked`.
  - none: `# proofbound:asked none`, and no pattern. That is a valid list already, and it records that the
    question was asked and the answer was nothing beyond the project's list.
- **`--not`** proposes patterns, so an agent can suggest them. They are shown and the question is still asked:
  `[y] these   [e] change them`. No flag answers it.
- **A pattern that `--allow` also names:** off limits wins, as in P19. The final question names the overlap.
- **`--add`** shows the change's present answer and asks the same question for more; what was there stays. A
  change with no answer on record gets one.
- **The present answer is what is in force at HEAD** (P19 §2), not only what the file says. A pattern an agent's
  commit dropped is still in force, and is shown with that commit. Whatever is written here, by `--add`, `--off-limits`
  or `ticket confirm`, holds every pattern in force, so a dropped one goes back in. Otherwise the person's own commit
  would count as the person removing it. Taking a pattern out is done in the file, by a person. A list that
  can't be read is refused, naming the line.
- **Patterns typed here are for this change.** The question ends by saying that a path no change may touch belongs
  in `.proofbound/off-limits.paths`. It doesn't edit that file.

**The other ways a change begins:**

| Way | What happens |
|---|---|
| `ticket confirm` (P18), first import | asks the same question before its own, and writes the same file |
| `ticket confirm`, importing again | when the ticket changed: shows the present answer, if any, and asks for more, as `--add` does. When it did not change: asks nothing and writes nothing, as today (CLI-INV-226); if no answer is on record, it prints `task start`'s line |
| A spec written by hand, or by Spec Kit or OpenSpec | `task start` never asks, since agents run it. When the change has no `off-limits.paths` at HEAD, it prints one line: nobody has said what must stay untouched, and `proofbound promise --off-limits <change>` asks |
| A Quick Task | `--allow`, `--not` or `--observe` is its answer, as today |

**`proofbound promise --off-limits <change>`** asks only this question, and commits only that file, for any
change, whoever wrote its spec.
- **The spec must be at HEAD first,** readable, with its promises. Otherwise it refuses and says to commit the spec:
  this file alone would put the change's folder in git, and audit control C7 would then take a spec written with the
  code for one agreed before it. For a spec not yet committed, `task start`'s line says "commit the spec, then …".
- It refuses when `off-limits.paths` in the folder differs from HEAD, as `--add` does.
- **It covers only what comes after.** When commits already claim the change, the question says how many, and that
  the answer does not apply to them.
- It says that an existing review no longer covers the change.

**What a reviewer sees.** `review draft`, the Review bench and the agent reviewer's input show one line. It says what
the file says and who committed it, never that a person answered: an agent can write the file too.

| For the work under review | The line, after "off limits for this change: " |
|---|---|
| patterns of this change are in force | "app.conf (list last changed in 1a2b3c4)" |
| none in force, and the list before the work says `none` | "the list says none (last changed in 1a2b3c4)" |
| none in force, and the list before the work has no mark and no pattern | "the list is empty (last changed in 1a2b3c4)" |
| no list before any of the work, but one in the reviewed commit | "a list came with the work and does not cover it (1a2b3c4)" |
| no list in either | "no list" |

"In force" and "before the work" are P19 §2's: a commit's first parent, and for a whole change the base and every
covered commit's first parent. So a pattern an agent dropped still shows. When that commit names an agent, the line
adds "by an agent". When some of several covered commits had no list before them, it adds "not there yet for 1 of
these 3 commits". A list committed after the reviewed commit is not mentioned: it has nothing to do with that work.
The line changes no verdict, and a missing list blocks nothing: older changes have none.

## 4. Refusals

Each writes nothing and says what to run instead.

| When | It says |
|---|---|
| no profile at HEAD | run `proofbound init speckit --owner <name>` or `init openspec`, and commit |
| a quick task, or another change's task, is active (not for `--off-limits`, which starts none) | `proofbound task stop` first |
| a merge or rebase is in progress, or HEAD is detached | finish it, or switch to a branch |
| the profile reads specs from another folder, or names no owner or sponsor for this one | what the profile says, and that a change there could never be warranted |
| a name that cannot be claimed (§2) | the rule, and a name that would do |
| `--add` or `--off-limits` on a change with uncommitted edits | which files; commit or undo them first |
| `--off-limits` on a spec that is not at HEAD | commit the spec first |
| the specs folder is ignored by git | the line that ignores it |
| `--add` names no change, an archived one, one this command did not make, or a spec that can't be read | which, and where to add the promise instead |

## 5. What changes elsewhere

- The hint when an agent edits with no task, and no change has a spec (CLI-INV-100), names this command beside
  writing the spec by hand.
- The agents block `init` writes says to propose the words with this command and let the person run it.
- **Amended in P18:** CLI-INV-225, `ticket confirm` asks the off-limits question and then its own, where it asked
  once; its draft test 3 likewise. CLI-INV-226 stands: an unchanged ticket changes no file. CLI-INV-230 covers the two marks above.
- The quick start gets "No spec tool" as a fourth choice; the FAQ answer on teams without one is shortened.

## 6. Tests (to derive)

Each has a control that must fail.
1. On both formats, the sentence is read back word for word by `sync`. Sentences holding `**`, a second
   `FR-002:`, a code fence, `<!--` or a line break either read back or are refused with nothing written.
2. The spec commit comes before the code commit and holds only the named files, with other files staged.
3. Input that is not a terminal writes nothing and prints a command that, pasted into a shell, gives the same
   words, for sentences with quotes, `$`, backticks and `!`.
4. A failing pre-commit hook leaves the files, no task and the commands to finish. One that rewrites the promise
   and succeeds starts no task and shows both wordings; one that rewrites nothing is the control.
5. `--add` never reuses a number removed in an earlier commit, and keeps hand-written text byte for byte. With an
   uncommitted rewording of FR-001 in the file, staged or not, it refuses and HEAD does not move. It refuses an
   imported change, a hand-written one, and an OpenSpec delta with a REMOVED section.
6. An existing name is refused in each folder and in the archive. Non-Latin words ask for `--name`. `Order_V2`, `a`,
   `a--b` and `archive` are refused with nothing written. Every name accepted is bound by the git connector and read by `sync`.
7. `--allow` gives the same `scope.paths` result as the file written by hand.
8. Each refusal in §4 leaves the tree, index and task as they were.
9. A commit that names an agent and changes the promise warns in `check`; the verdict is the same.
10. No path through `promise` or `ticket confirm` writes a change without an `off-limits.paths`: not an empty line,
    not `--not`, not end of input. `none` writes the marker and no pattern.
11. A pattern typed here refuses an agent's edit and is named at review, with no other commit in between.
12. `task start` on a hand-written spec prints the line once the file is missing at HEAD, and not when it is there.
    The five review lines each appear for their own case, and no verdict differs between them. An agent's commit that
    replaces `app.conf` with `none` still shows app.conf, and "by an agent"; `check` warns. Then `--off-limits` adding
    `db/**` names app.conf in its question, writes both, and both are in force after it, on both formats. The control
    adds `db/**` to the file by hand and must lose app.conf.
13. A changed ticket imported again keeps the answer. An unchanged one, imported before or after P20, changes no file
    and no digest.
14. `--off-limits` on an untracked spec is refused and C7 still reports a spec committed with its code; on a committed
    one it commits one file. Code, then an answer: the review of that code says "no list", never that app.conf was
    off limits. An answer in the same commit as the code: "came with the work". Code, answer, code, reviewed as a
    whole: app.conf, and "not there yet for 1 of these 2 commits".
15. A profile with another root, and one whose owners do not cover the folder, are refused before anything is written.

**Payoff (Law 11):** `docs/releases/p20/demo-promise.sh` takes one sentence to a warranty that is VALID in a fresh
clone, on both formats, and is typed by hand in the guide.

## 7. Limits

- It doesn't shorten the rest of the setup: `init`, keys and a second person are still needed.
- One sentence can hide three promises. Nothing splits it.
- The person who types the promise need not be the spec owner. As today, the owner's part is the review.

- An answer of "none" can be careless. It is on record, and nothing more.

## 8. Decided by the owner, 2027-01-01

1. Yes also commits. P18 only prints the commands, because there a person should look at a whole imported list in
   git first; here it is a sentence just typed, and a forgotten commit is the likeliest mistake.
2. `--allow` is optional: people often do not know the files at the start.
3. What must not be touched is always asked, and may be none.

## 9. Round 1, answered

| Finding | Answer |
|---|---|
| H1 `--add` commits an edit nobody saw | §2, nothing unseen is committed; test 5 |
| H2 `--off-limits` makes C7 pass falsely | §3, the spec must be at HEAD first; test 14 |
| M1 "(asked)" when nobody was | §3, what a reviewer sees; §2, an agent's hand in it; test 12 |
| M2 an answer after the code | §3, it covers only what comes after, and the line; test 14 |
| M3 `--add` breaks a ticket | §2, refused for an imported change; test 5 |
| M4 `--add` on other OpenSpec changes | §2, only changes this command made; test 5 |
| M5 an unchanged ticket changed the folder | §3, importing again; §5, what is amended; test 13 |
| M6 names and profiles that can't be warranted | §2, the name; §4; tests 6, 15 |
| M7 a hook rewrites the words | §2, the commit; test 4 |
| Round 2: M1 adding to an answer lifts a dropped pattern | §3, the present answer is what is in force; test 12 |
| M2 a line that can't occur, and a case with none | §3, the table; test 14 |
| Round 1 L1 to L11, round 2 L1 to L7 | recorded, left (`DEF-P20-SPEC-LOW-001`) |

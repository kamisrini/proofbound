# Spec: a promise in plain words (P20)

**Status:** draft 1, 2027-01-01. Not reviewed, not approved. No code until the owner approves it. The decision
record, the intent and the contract rows are written then.

**Builds on:** the promise formats ([promises.md](../promises.md)), the sdd profile and its owners, tasks
(CLI-INV-34), and what P18 already has for writing a promise and reading it back (CLI-INV-225, 231).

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
proofbound promise "<sentence>" ["<sentence>" ...] [--name <change>] [--allow '<pattern>' ...]
proofbound promise --add <change> "<sentence>" ["<sentence>" ...]
```

```text
$ proofbound promise "An order of 100 items or more costs 10% less" --allow price.sh --allow 'tests/**'

New change: an-order-of-100-items
  FR-001  An order of 100 items or more costs 10% less
May change: price.sh, tests/**
Will write and commit:
  specs/an-order-of-100-items/spec.md
  specs/an-order-of-100-items/tasks.md
  specs/an-order-of-100-items/scope.paths

Make this promise? [y] yes   [n] no   [e] change the words   [r] rename the change
```

On yes: the files are written, committed alone, and the task is started. It then prints the commit, the task
line `task start` prints, and that someone other than the author reviews it when the code is done.

## 2. Rules

**The words.** One sentence is one promise, on one line: line breaks become spaces and nothing else changes.
A hidden or control character is refused, as in P18. Before anything is written the files are read back in
memory with the reader `sync` uses. Unless that gives exactly these promises, it refuses and writes nothing.

**The name.** Without `--name`: the first five words, lower case, other characters than `a-z` and `0-9` turned
into single hyphens. If nothing is left (a sentence in another script), it asks for `--name`. A name that
exists, in either folder or the archive, is refused, naming `--add` and `--name`; it never picks `-2` by itself.

**The allowed paths.** `--allow` writes the change's `scope.paths`, by that file's own rules. Without it there is
no such file, the question says "May change: anything not off limits", and nothing else differs from today.

**Adding to a change.** `--add` appends with the next number, above the highest that change's spec ever had in
any commit on this branch or has now, so a removed promise's number is not used again. Other text stays byte
for byte. An existing review no longer covers the change, as with any edit; the question says so. Rewording
and removing are done in the file.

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
person's own git identity, with the repository's hooks and signing. If git refuses it, the files stay, no task
is started, and the commands to finish by hand are printed.

**Work already begun.** If code files have uncommitted changes, the question says so and names up to five: the
promise will come before their commit, but not before the work. It does not refuse.

**An agent's hand in it.** The spec carries one comment line, `<!-- proofbound:promise -->`. A commit that names
an agent and changes a folder with that line gets the warning P18 gives imported promises (CLI-INV-230). It
changes no verdict.

## 3. Refusals

Each writes nothing and says what to run instead.

| When | It says |
|---|---|
| no profile at HEAD | run `proofbound init speckit --owner <name>` or `init openspec`, and commit |
| a quick task, or another change's task, is active | `proofbound task stop` first |
| a merge or rebase is in progress, or HEAD is detached | finish it, or switch to a branch |
| the specs folder is ignored by git | the line that ignores it |
| `--add` names no change, an archived one, or a spec that can't be read | which, and the cause |

## 4. What changes elsewhere

- The hint when an agent edits with no task, and no change has a spec (CLI-INV-100), names this command beside
  writing the spec by hand.
- The agents block `init` writes says to propose the words with this command and let the person run it.
- The quick start gets "No spec tool" as a fourth choice; the FAQ answer on teams without one is shortened.

## 5. Tests (to derive)

Each has a control that must fail.
1. On both formats, the sentence is read back word for word by `sync`. Sentences holding `**`, a second
   `FR-002:`, a code fence, `<!--` or a line break either read back or are refused with nothing written.
2. The spec commit comes before the code commit and holds only the named files, with other files staged.
3. Input that is not a terminal writes nothing and prints a command that, pasted into a shell, gives the same
   words, for sentences with quotes, `$`, backticks and `!`.
4. A failing pre-commit hook leaves the files, no task and the commands to finish.
5. `--add` never reuses a number removed in an earlier commit, and keeps hand-written text byte for byte.
6. An existing name is refused in each folder and in the archive. Non-Latin words ask for `--name`.
7. `--allow` gives the same `scope.paths` result as the file written by hand.
8. Each refusal in §3 leaves the tree, index and task as they were.
9. A commit that names an agent and changes the promise warns in `check`; the verdict is the same.

**Payoff (Law 11):** `docs/releases/p20/demo-promise.sh` takes one sentence to a warranty that is VALID in a fresh
clone, on both formats, and is typed by hand in the guide.

## 6. Limits

- It doesn't shorten the rest of the setup: `init`, keys and a second person are still needed.
- One sentence can hide three promises. Nothing splits it.
- The person who types the promise need not be the spec owner. As today, the owner's part is the review.

## 7. For the owner to decide

1. **Should yes also commit?** Drafted: yes. P18 only prints the commands, because there a person should look at a
   whole imported list in git first. Here the list is a sentence the person just typed, and a forgotten commit
   is the likeliest mistake. The other choice is to print the commands, as P18 does.
2. **Should `--allow` be required?** Drafted: no. Requiring it would fence every such change, but it asks for file
   names before anyone knows them.

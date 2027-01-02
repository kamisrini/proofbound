# A promise in plain words (P20)

[Docs home](../../README.md) · [All features](../r3/README.md#3-what-you-can-do)

Your team can get a warranty without Spec Kit, OpenSpec or Jira. Say in one sentence what must be true, and
Proofbound writes it down as a promise, commits it before the code and starts the task. Each time, it also asks
what the agent must not touch. "None" is an answer, but you have to give one.

From there nothing is different: the agent works, someone else reviews, and the warranty says whether the
promise was kept.

**Needs v0.4.0 or later** (`proofbound version`); to upgrade, run the [install command](../../quickstart.md#1-install-the-cli) again.

[Try it](#try-it) · [Set it up](#set-it-up) · [Make a promise](#make-a-promise) ·
[What the agent must not touch](#what-the-agent-must-not-touch) · [Add a promise](#add-a-promise-later) ·
[If something goes wrong](#if-something-goes-wrong) · [What it does not do](#what-it-does-not-do) · [Commands](#commands)

## Try it

```bash
bash docs/releases/p20/demo-promise.sh
```

It takes one sentence to a verified warranty in two throwaway repositories under
`$HOME/projects/p20-promise-demo`, and ends with `DEMO PASSED`. No AI model runs: the script plays the agent and
the reviewer. Add `--ask` to answer the questions yourself.

## Set it up

Once per repository:

```bash
proofbound init speckit --owner maya
```

The owner is whoever decides what is promised. You don't need Spec Kit installed: this only chooses the format
the promises are kept in. If you already ran `init openspec`, keep it. Commit what it writes, and set up keys as in
the [quick start](../../quickstart.md), because a reviewer signs.

## Make a promise

```bash
proofbound promise "An order of 100 items or more costs 10% less"
```

```text
What must the agent not touch for this?
  This project has no list yet (.proofbound/off-limits.paths).
  Type a path or pattern and Enter, one at a time; `done` when finished; `none` if there is nothing more.
off limits> app.conf
off limits> done

New change: an-order-of-100-items
  FR-001  An order of 100 items or more costs 10% less
May change: anything not off limits
Must not touch: app.conf
Will write and commit:
  specs/an-order-of-100-items/spec.md
  specs/an-order-of-100-items/tasks.md
  specs/an-order-of-100-items/off-limits.paths

Make this promise? [y] yes   [n] no   [e] change the words   [r] rename the change   [o] change what is off limits
```

On `y` it commits those files, and only those, under your name, and starts the task. Anything else you had staged
stays staged.

- **Write something a reviewer can check.** "Checkout is fast" can't be checked. "Checkout answers within one
  second" can.
- **Several promises for one piece of work:** give several sentences, each in its own quotes.
- **You know which files it may change?** Add `--allow 'src/pricing/**'`, as often as you need.
- **You want another name:** add `--name bulk-discount`, or answer `r`.

Then let the agent work, and have someone else review the commit: [Your first warranty](../mvp/QUICKSTART.md).

### When the words are in a ticket

Let your agent read it and draft the promises: [Promises from a ticket your agent reads](../p21/README.md).

### When an agent wants to start

An agent can suggest the words, but not answer. If it runs the command, nothing is written, and it gets the same
command to hand to you. It can suggest off-limits paths with `--not`; you are still asked.

## What the agent must not touch

| You type | It means |
|---|---|
| `app.conf` | that file |
| `src/payments/` or `src/payments/**` | everything in that folder |
| `done` | that is all |
| `none` | nothing more than the project's list |

The answer is committed with the promise, so it holds from the first code commit. Claude Code refuses an agent's
edit to those files, and a review names any change to one, however it was made.

**What is off limits stays so until a person lifts it.** If an agent's commit removes a path from the list, or
deletes the whole change, the path is still off limits. That also holds when you make a new change with the same
name: the last question shows it under `kept from an earlier change of this name`. To lift one, edit
`off-limits.paths` and commit it yourself.

It is for this change only. Put what no change may touch in the project's list once:
[Off-limits paths](../p19/README.md).

**It is asked for other kinds of work too:**

| How the work starts | What happens |
|---|---|
| `proofbound promise` | always asked |
| [A Jira story](../p18/README.md) | asked at `ticket confirm`; an unchanged story imported again is not asked again |
| A spec you wrote by hand, or with Spec Kit or OpenSpec | `task start` prints one line when nobody has answered |

To answer for a spec that exists already, commit the spec, then run:

```bash
proofbound promise --off-limits add-csv-export
```

**What the reviewer sees** is one line in `review draft`, in the Review bench, and in what the agent reviewer reads:

| Line | Meaning |
|---|---|
| `off limits for this change: app.conf (list last changed in 82f6b4993fa0)` | these paths were off limits for this work |
| `… the list says none` | there is an answer, and it is "nothing more" |
| `… the list is empty` | there is a file, but no answer in it |
| `… a list came with the work and does not cover it` | it was committed together with the code, too late for it |
| `… no list` | nobody answered before this work |
| `…; not there yet for 1 of these 2 commits` | nothing was off limits yet when the first of them was made |

"By an agent" after the commit means an agent changed the list last. No line changes a verdict, and a missing answer
blocks nothing.

## Add a promise later

```bash
proofbound promise --add an-order-of-100-items "The total is never negative"
```

It gets the next number. A review made before this no longer covers the change. To reword or remove a promise, edit
the spec file and commit it.

`--add` works on changes this command made. For a Jira story, add the promise at
[`ticket confirm`](../p18/README.md#import-a-story); for a spec written another way, add it in its own file.

## If something goes wrong

| It says | Do this |
|---|---|
| `this repository is not set up yet` | Run `proofbound init speckit --owner <name>` and commit what it writes. |
| `a person answers this at a terminal` | Run the command it prints yourself, in your own terminal. |
| `… is active; run proofbound task stop first` | Finish or stop the other task. |
| `… exists already` | Add to that change with `--add`, or give another `--name`. |
| `cannot name a change a commit claims` | Use `a` to `z`, `0` to `9` and single hyphens. |
| `these files of … differ from the last commit` | Someone edited that change. Look at the edit, then commit or undo it. |
| `… while you were answering` | The change, its lists or the branch moved while the question was open, perhaps by an agent. Nothing was written. Run the command again to see it as it is now. Work in other files doesn't cause this. |
| `git did not make the commit` | A hook or signing failed. Fix the cause, then run the commands it prints. |
| `is not what you agreed to` | A git hook changed the files while committing. It shows both versions; keep the commit or undo it. |
| `commit the spec first` | `--off-limits` needs the spec in git before the answer. |

## What it does not do

- **It gives no warranty without a promise.** The sentence is the promise. For checks with no promise at all, for
  yourself, see [Quick Task](../p14/README.md).
- **It doesn't judge the sentence.** A vague one makes a vague promise, and the reviewer can mark it unclear.
- **It doesn't replace the reviewer.** Someone who didn't write the code still decides.
- **A terminal isn't proof of a person.** An agent that drives a terminal can answer. `check` warns when a commit
  that names an agent changes a promise made here, or an answer about what is off limits.
- **"None" can be a careless answer.** It is on record, and nothing more.
- **OpenSpec's own `validate` may want SHALL or MUST, or a scenario.** Nothing is added to your words.

## Commands

| Command | What it does |
|---|---|
| `proofbound promise "<sentence>" ["<sentence>" ...] [--name <change>] [--allow '<pattern>' ...] [--not '<pattern>' ...]` | makes a new change and starts it |
| `proofbound promise --add <change> "<sentence>" [...] [--not '<pattern>' ...]` | adds promises to a change made this way |
| `proofbound promise --off-limits <change> [--not '<pattern>' ...]` | asks only what must not be touched, for any change with a spec |

## Reference

The contract is [p20-plain-promise-spec.md](../../plans/p20-plain-promise-spec.md) (CLI-INV-235..243 in
[the CLI spec](../../../kernel/internal/cli/SPEC.md)). The decision is `VD-p20-plain-promise-2027-01-01`.

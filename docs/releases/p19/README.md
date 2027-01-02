# Off-limits paths (P19)

[Docs home](../../README.md) · [All features](../r3/README.md#3-what-you-can-do)

You usually can't list every file a change will need. You usually can say what must not be touched:
payments, sign-in, database migrations, release settings. P19 lets you write that down once. From then on,
an agent's edit to one of those files is refused in Claude Code, and any change to one, however it was made,
waits for a reviewer to accept it with a reason or reject it.

**Needs v0.4.0 or later** (`proofbound version`); to upgrade, run the [install command](../../quickstart.md#1-install-the-cli) again.
An older version ignores the list and says nothing about it.

## Try it

```bash
bash docs/releases/p19/demo-off-limits.sh
```

It makes two throwaway repositories under `$HOME/projects/p19-off-limits-demo`, one Spec Kit and one
OpenSpec, and ends with `DEMO PASSED`. No AI model runs: the script plays the agent.

## Set it up

Create `.proofbound/off-limits.paths`, one pattern a line, and commit it yourself:

```text
# no change touches these without a person
src/payments/**
db/migrations/**
docs/legal/**
```

Patterns are the ones `scope.paths` uses: `*` within a folder, `**` for any depth, a trailing `/` for
everything under a folder (and a submodule there). Upper and lower case count as the same.

Only a committed list counts. If your repository was set up before this feature, git may ignore the file;
`proofbound task start` tells you so and names the line to add to `.gitignore`.

One spec can add patterns with an `off-limits.paths` in its own folder. It can't remove the project's.

## What happens then

| Where | What you see |
|---|---|
| Claude Code, as the agent edits | The edit is refused, and the agent is told to stop and ask |
| `proofbound task check` | The file is listed outside scope, marked `off limits`, in a Quick Task too |
| `proofbound review draft` and the Review bench | Each changed place is named and must be accepted with a reason, or rejected |
| The Audit room | A change without that signed decision is an exception (C10); so is each change to the list (C6) |
| The fast lane and behavior locks | They never accept such a change; it goes to a person |
| A document on the list | It needs a spec claim, like code |

## When the work really needs one of these files

Run this yourself, in your own terminal:

```bash
proofbound task allow --off-limits 'src/payments/**'
```

The agent can then edit matching files until the task stops. The reviewer still decides every changed line.

## Both lists

| | `scope.paths` | `off-limits.paths` |
|---|---|---|
| Says | what one change may touch | what no change may touch |
| Use it when | you know the files | you don't |

Use either, both or neither. When both name a file, off limits wins.

## What it does not do

- **It is not a ban.** A reviewer can accept a line with a reason.
- **It catches only what you list.** An unasked change anywhere else is still for the reviewer to notice.
- **The edit refusal is guidance.** An agent can write a file through a shell command. The review is what
  names it, whichever way it was made.
- **Only a person's own commit removes a pattern.** An agent's commit that shortens or deletes the list
  changes nothing, and neither does a merge. If you ask an agent to remove one for you and it commits, the
  pattern stays. To remove it then, make any edit of your own to the list, such as a comment line, and commit it.
- **An agent that commits under your name, with no sign it is an agent, looks like you.** That is why the
  Audit room lists every change to the list.
- **Some folders are never off limits:** `.proofbound/`, `gates/`, `docs/verification/`, `docs/warranties/`,
  `openspec/` and `specs/`. Proofbound and your specs are written there.

## Reference

The contract is [p19-off-limits-paths-spec.md](../../plans/p19-off-limits-paths-spec.md) (CLI-INV-210..217 in
[the CLI spec](../../../kernel/internal/cli/SPEC.md)). The decision is `VD-p19-off-limits-paths-2026-12-30`.

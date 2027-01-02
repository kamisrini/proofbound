# Promises from a ticket your agent reads (P21)

[Docs home](../../README.md) · [All features](../r3/README.md#3-what-you-can-do)

If your coding agent can read your tracker, for example Jira through MCP, tell it which ticket to start. It reads
the ticket and drafts the promises. You compare them with the ticket, change what is wrong, and agree. Proofbound
commits them before the code and starts the task.

Proofbound itself contacts no tracker and needs no token, so this works with any tracker your agent can read.

**Proofbound has not read the ticket, so it can't tell you when the agent changed a criterion or missed one.** It says
so before you answer. Open the ticket and compare.

**Needs v0.4.0 or later** (`proofbound version`); to upgrade, run the [install command](../../quickstart.md#1-install-the-cli) again.
It has so far been tested with a script playing the agent, not with a live agent and a real ticket.

[Try it](#try-it) · [Set it up](#set-it-up) · [Start a ticket](#start-a-ticket) ·
[When the ticket changes](#when-the-ticket-changes) · [If something goes wrong](#if-something-goes-wrong) ·
[What it does not do](#what-it-does-not-do) · [This or the Jira import?](#this-or-the-jira-import) · [Commands](#commands)

## Try it

```bash
bash docs/releases/p21/demo-from-ticket.sh
```

It takes one ticket to a verified warranty in two throwaway repositories under `$HOME/projects/p21-ticket-demo`,
and ends with `DEMO PASSED`. No tracker is contacted and no AI model runs: the script plays the agent, which misses
one criterion, and the reviewer. Add `--ask` to answer the questions yourself: then you find the missing one.

## Set it up

### Once per repository

```bash
proofbound init speckit --owner maya
```

You don't need Spec Kit installed: this only chooses the format the promises are kept in. If you already ran `init
openspec`, keep it. Commit what it writes, and set up keys as in the [quick start](../../quickstart.md).

`init` also writes the agent's instructions to `AGENTS.md`. If your repository was set up with an older version, it
keeps the old ones: copy the line that starts "The person names a ticket" from
[the current block](../../../kernel/internal/cli/starterkit/agents-block.md).

### Once per person: let your agent read the tracker

This is between your agent and your tracker. Proofbound has no part in it.

- **Jira Cloud:** Atlassian has its own MCP server. With Claude Code, follow
  [Atlassian's guide](https://support.atlassian.com/atlassian-rovo-mcp-server/docs/getting-started-with-the-atlassian-remote-mcp-server/),
  then run `/mcp` to sign in.
- **Jira on your company's own servers:** the community server [mcp-atlassian](https://github.com/sooperset/mcp-atlassian)
  says it supports Jira Data Center from version 8.14, and has a read-only mode.
- **Another tracker:** any MCP server for it, or paste the ticket into the chat.

Give it read-only access if you can: nothing here needs to write. The ticket's text goes to your agent's AI model,
so check first that your company allows that.

## Start a ticket

**1. Tell your agent:** "Start SHOP-123." It reads the ticket and writes a draft, one promise on a line, to
`.proofbound/drafts/SHOP-123.promises`. Git ignores that file.

```text
An order of 100 items or more costs 10% less
left out: It should feel generous (nothing to check)
```

**2. Run the command it gives you,** in your own terminal:

```bash
proofbound promise --from SHOP-123
```

```text
These words are from a draft, .proofbound/drafts/SHOP-123.promises. An agent may have written it.
Proofbound has not read SHOP-123. Open the ticket and compare before you say yes.
  An order of 100 items or more costs 10% less
Left out, the draft says:
  It should feel generous (nothing to check)
```

**3. Compare with the ticket.** Look for a criterion that is missing, changed, or agreed only in a comment.

**4. Say what the agent must not touch,** or `none`: [how it works](../p20/README.md#what-the-agent-must-not-touch).

**5. Agree, or change the list first:**

| Answer | It does |
|---|---|
| `y` | commits the promises, and only those files, under your name, and starts the task |
| `n` | nothing; the draft stays |
| `e` | changes the words of one |
| `a` | adds one, for example one the agent missed |
| `d` | drops one |
| `r` | renames the change, which is otherwise `shop-123` |
| `o` | asks again what is off limits |

Then the agent works, and someone else reviews: [Your first warranty](../mvp/QUICKSTART.md).

**What is kept about the ticket:** `promised-from.txt`, beside the spec, says which promise is said to come from which
ticket, and the commit's subject ends with the key. `task start`, `review draft` and the Review bench show it:

```text
FR-001, FR-002 are said to come from SHOP-123; Proofbound has not read it
```

What the draft left out is shown to you once and is not kept.

## When the ticket changes

Nothing watches the ticket. Ask your agent to compare it with the spec.

- **A new criterion:** the agent writes a new draft, also while it is working on the task. You run
  `proofbound promise --from SHOP-123 --add shop-123`. A promise the change already has, word for word, is not added again.
- **A changed or removed one:** edit the spec file and commit it yourself.

Either way the change needs a new review.

## If something goes wrong

Nothing is written in any of these cases.

| It says | Do this |
|---|---|
| `there is no draft …` | Ask the agent to write it, or give the sentences yourself: `proofbound promise "<sentence>" --from SHOP-123`. |
| `a person answers this at a terminal` | Run the command it prints yourself, in your own terminal. |
| `give the ticket's name, not its address` | Use `SHOP-123`, not the link. This keeps your site's name out of git. In a shell, put `'#42'` in quotes. |
| `gives no name for the change; add --name` | The key can't be a folder name, for example `PROJ_A-12`. Add `--name`. |
| `It holds a hidden or control character` | The text holds something you can't see, shown as a code such as `\u{202e}`. Look at the ticket, then ask the agent to write that line again without it. |
| `would not be read back as you wrote it` | The format would read the line as something else, such as a heading. Change its words with `e`. |
| `… exists already` | The change is there. Add to it with `--add`. |
| `was imported from Jira` | That story came in with the import. Go on with [`ticket import`](../p18/README.md#when-the-ticket-changes). |
| `git does not ignore …` | Add the line it names to `.gitignore`. |
| `git ignores …, so the promise could not be committed` | A rule in `.gitignore`, for example `*.txt`, covers a file of the change. Add an exception, such as `!specs/**/promised-from.txt`. |

For the messages about off-limits paths, other tasks and git hooks, see
[A promise in plain words](../p20/README.md#if-something-goes-wrong).

## What it does not do

- **It doesn't check the words against the ticket,** and nothing it records says they are the ticket's.
- **It can't find what the agent left out without saying so.** Only a person who opens the ticket can.
- **A terminal isn't proof of a person,** and a person can say yes without comparing. The commit is theirs all the same.
- **It doesn't control what your agent reads or writes in the tracker.** That is the MCP server's setup.
- **Instructions to an agent are not a guarantee.** The agent is told to copy each criterion word for word. Compare.

## This or the Jira import?

Use this one unless you need the exact words. (No ticket at all?
[All the ways compared](../../promises.md#where-promises-come-from).) [The import](../p18/README.md) has Proofbound read Jira Cloud itself.

| | Your agent reads the ticket | The Jira import |
|---|---|---|
| The ticket's words | passed on by an AI model; you compare | copied by fixed rules |
| Login | your agent's own | a Jira token for each person |
| Trackers | any your agent can read | Jira Cloud |
| What changed in the ticket | ask your agent | `ticket diff` |
| Epics and bugs | no | `ticket report`, `ticket cover`, `--breaks` |

One ticket goes one way: each refuses the other's change.

## Commands

| Command | What it does |
|---|---|
| `proofbound promise --from <ticket> [--name <change>] [--allow '<pattern>' ...] [--not '<pattern>' ...]` | reads the agent's draft, asks, and makes the change |
| `proofbound promise --from <ticket> --add <change> [--not '<pattern>' ...]` | adds the draft's new promises to a change |
| `proofbound promise "<sentence>" ["<sentence>" ...] --from <ticket>` | the same with your own words, and no draft |

## Reference

The contract is [p21-promises-through-the-agent-spec.md](../../plans/p21-promises-through-the-agent-spec.md)
(CLI-INV-244..249 in [the CLI spec](../../../kernel/internal/cli/SPEC.md)). The decision is
`VD-p21-agent-read-tickets-2027-01-01`.

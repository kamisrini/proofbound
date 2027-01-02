# Promises from Jira (P18)

[Docs home](../../README.md) · [All features](../r3/README.md#3-what-you-can-do)

> **Most teams should start with [Promises from a ticket your agent reads](../p21/README.md).** It needs no Jira token
> and works with any tracker. Use this import when you need the ticket's exact words, copied by fixed rules and not
> by an AI model. [The two compared](../p21/README.md#this-or-the-jira-import).

If your team writes its requirements in Jira, you don't have to write them again as a spec. Proofbound reads
one story and turns its acceptance criteria into promises, in their own words. It can also point out what
people agreed to only in the comments, and you decide on each. You commit the result before the code. From
there, tasks, reviews and warranties work as for any spec.

**Not in v0.3.2.** Until the next release, build Proofbound [from source](../../../README.md#quick-start-from-source).
It has so far been tested only against a fake Jira, not a live site.

[Try it](#try-it) · [Set it up](#set-it-up) · [Import a story](#import-a-story) ·
[When the ticket changes](#when-the-ticket-changes) · [Epics and bugs](#epics-and-bugs) ·
[What goes where](#what-goes-where) · [If something goes wrong](#if-something-goes-wrong) ·
[What it does not do](#what-it-does-not-do) · [Commands](#commands)

## Try it

```bash
bash docs/releases/p18/demo-jira.sh
```

It takes one story to a verified warranty in two throwaway repositories under `$HOME/projects/p18-jira-demo`,
one Spec Kit and one OpenSpec, and ends with `DEMO PASSED`. Jira and the AI model are small stand-ins on your
computer, so nothing is sent and nothing costs money. Add `--ask` to answer the questions yourself. Linux or WSL.

## Set it up

You need a Jira Cloud site (`yourcompany.atlassian.net`; Jira Data Center is not supported) and a Jira login
that can see the stories. Proofbound only reads, so the login needs no right to edit.

### Once per repository

```bash
proofbound init jira --site yourcompany.atlassian.net --owner maya
```

The owner is whoever decides what is promised, usually the product owner. If the repository already has an
OpenSpec or Spec Kit profile, it stays as it is, owner included. If it has none, this also sets up Spec Kit's
format, as `proofbound init speckit` does; for OpenSpec, run `proofbound init openspec` first.

Commit the files it lists. Reviews also need keys: see the [quick start](../../quickstart.md).

### Once per person

1. Open [Atlassian's API tokens page](https://id.atlassian.com/manage-profile/security/api-tokens) and choose
   **Create API token**, not **Create API token with scopes**. Atlassian documents tokens with scopes for another
   address (`api.atlassian.com`), which Proofbound does not use.
2. Choose how long it lasts: 1 to 365 days. After that, make a new one.
3. Copy it. Atlassian shows it only once.

Then, in your own shell:

```bash
export PROOFBOUND_JIRA_SITE=yourcompany.atlassian.net
export PROOFBOUND_JIRA_EMAIL=you@yourcompany.com
read -rs PROOFBOUND_JIRA_TOKEN && export PROOFBOUND_JIRA_TOKEN
```

The last line waits for you to paste the token, without showing it. These last until you close the shell.

Treat the token like a password: it isn't limited to one project or to reading. Proofbound never writes it to
a file, never gives it to the AI model, and sends it only to the site you named in `PROOFBOUND_JIRA_SITE`. If
`.proofbound/jira.json` names another site, it stops and sends nothing.

### Where your criteria are

By default, criteria are read from the heading "Acceptance criteria" in the story's description. If yours are
in a field of their own, the import looks for one with "acceptance" or "criteria" in its name and gives you its
id. Add it to `criteria` in `.proofbound/jira.json`:

```json
"criteria": [{"field": "customfield_10042"}, {"heading": "Acceptance criteria"}]
```

The first place that holds any text is used.

## Import a story

```bash
proofbound ticket import SHOP-123
proofbound ticket confirm SHOP-123
```

**1. `import`** reads the story and lists its criteria as promises:

```text
Promises so far:
  FR-001  The cart shows the total with tax
  FR-002  An empty cart shows zero
```

Each of these counts as one criterion: a list item with everything nested under it, a Given/When/Then, or a part
of a one-line text separated by semicolons. Anything else is listed under "Not read as a criterion". Compare
both lists with the ticket.

If there are comments, it offers to ask an AI model which ones hold a promise. Before you say yes, it shows the
command, what is sent and the cost limit. You answer each suggestion:

```text
Comment by Priya, 2027-01-01T11:00:00.000+0000 (the words relied on are between >> and <<):
  | Talked to finance: >>a retry must never charge twice<<. Please make sure.
It may be a new promise:
  Paying again after a failed try charges the card once
[y] add it   [r] reword and add   [x] not a promise
```

`--no-ai` skips the model and lets you read the comments yourself. To turn it off for the project, set
`"suggest": false` in `.proofbound/jira.json`. The model is the one your project uses for the
[agent reviewer](../../quickstart.md#the-agent-reviewer-on-by-default).

**2. `confirm`** first asks what the agent must not touch for this story. Type paths, then `done`, or `none`. The
answer is saved with the promises: [how it works](../p20/README.md#what-the-agent-must-not-touch). If you confirm a changed
story, it first shows the paths already named, committed or not, and they stay. Then it shows the whole list and
asks once before it writes:

```text
Write these 3 promise(s)? [y] yes   [n] no   [e] change the list
```

Nothing is in your spec until you answer `y`. If you run `import` again before that, it starts over, and your
unconfirmed answers are lost. With `e` you can change the list:

| Type | To |
|---|---|
| `a` | add a promise, for example one agreed in a meeting |
| `r 2` | reword promise 2 |
| `d 2` | drop promise 2; if it came from the criteria, you give a reason, which is kept in the spec |
| `p 1` | promise line 1 of "Not read as a criterion" |
| `l` | see both lists again |
| `done` | go back to the question |

**3. Commit, before the code.** `confirm` prints the commands. For Spec Kit:

```bash
git add specs/shop-123 .proofbound/tickets/shop-123.json .proofbound/jira.json
git commit -m "Promises from SHOP-123"
proofbound task start shop-123
```

The commit is where you agree to the promises, so make it yourself and not through an agent. From here on, follow
[Your first warranty](../mvp/QUICKSTART.md).

## When the ticket changes

Editing the ticket changes no promise, review or warranty. To see what moved:

```bash
proofbound ticket diff SHOP-123   # without a key: every imported story
```

```text
shop-123: CRITERIA CHANGED IN JIRA
  the ticket now says:
    + The cart shows the total without tax
      An empty cart shows zero
  the promises agreed here:
      FR-001  The cart shows the total with tax
      FR-002  An empty cart shows zero
```

It also counts new, edited and deleted comments. If nothing moved, it says `as imported`.

To agree to the new version, run `import` and `confirm` again, and commit:

- **Each promise keeps its number.** For a changed criterion, `import` asks whether it is an earlier promise
  reworded or a new one. The number of a removed promise is never used again.
- **A changed promise needs a new review,** as with any spec.
- **Your earlier answers stay:** promises you added or reworded, criteria you dropped, and comments you
  answered, unless the comment was edited.
- **What you wrote under a promise stays with it,** such as a scenario. If its criterion is gone from the
  ticket, `confirm` shows your text before you say yes, because it goes with the promise.

## Epics and bugs

- **Import stories, not epics.** If you name an epic, the import lists its stories. If you name a sub-task, it
  names the parent.
- **See an epic's stories:** `proofbound ticket report SHOP-100` lists them with the state of each promise, and
  the epic's own criteria that no promise covers. It is a list, not a warranty.
- **Say what covers an epic's criterion:** `proofbound ticket cover SHOP-100 1 shop-123/1` records that
  promise 1 of `shop-123` covers the epic's criterion 1. Commit the file it writes.
- **Say what a bug broke:** `proofbound ticket import SHOP-200 --breaks shop-123/1` shows the bug beside that
  promise on the Promise map. It doesn't change the promise's state.

## What goes where

| File | Holds | In git? |
|---|---|---|
| `specs/shop-123/` (Spec Kit) or `openspec/changes/shop-123/` (OpenSpec) | the promises, and what you dropped with your reason | yes |
| `.proofbound/tickets/shop-123.json` | which ticket, when it was read, and a fingerprint of each criterion and comment; not their text | yes |
| `.proofbound/jira.json` | your site, where the criteria are, and whether a model may suggest | yes |
| `.proofbound/drafts/` | the ticket's words until you confirm | no, git ignores it |

- **The promises' words go into git,** and so do those you drop. Reword what is confidential before you answer `y`.
- **The rest of the ticket is not copied:** no description, comments, people or attachments.
- **A model, if you say yes, gets** the criteria and the comments' text. Authors' names are not sent; a name
  written inside a comment is.

## If something goes wrong

Nothing is written to your spec in any of these cases.

| It says | Do this |
|---|---|
| `set PROOFBOUND_JIRA_…` | Set that variable in this shell. A new shell starts without them. |
| `Jira refused this login` | Check the email and the token. The token may have expired, or be one with scopes. |
| `… names …, but PROOFBOUND_JIRA_SITE is …; nothing was sent` | The project and your shell name different sites. Find out which is right before you change either. |
| `not found, or this login cannot see it` | Check the key, and that you can open the story in Jira with that account. Jira doesn't say which it is. |
| `Jira is limiting requests` or `Jira is not answering` | Try again later. |
| `No acceptance criteria found` | See [Where your criteria are](#where-your-criteria-are), or pick lines from the description with `p`. |
| `this asks questions, so it runs only at a terminal` | Run it yourself in a terminal, not from a script or an agent's tool. |
| `git does not ignore .proofbound/drafts/…` | Add the line it names to `.gitignore`. |
| `… exists and no ticket record explains it` | A spec with that name is already there and didn't come from Jira. Rename it, or keep using it without the import. |
| `… changed since this draft was made` | Someone edited the spec or the ticket record after `import`. Run `import` again. |
| `… changed while you were answering` | Someone, perhaps an agent, edited the spec while the question was open. Look at the edit, then run `import` again. |
| `… is invalid: …; fix that line first` | A line in an off-limits list can't be read. Correct it, then run `confirm` again. |
| `… has moved: it is now …` | The story has a new key. Import that one. |

## What it does not do

- **It doesn't judge the ticket.** A vague criterion becomes a vague promise. Reword it at `confirm`, or the
  reviewer can mark it unclear.
- **It doesn't write to Jira,** and nothing keeps the two in step. `check` never contacts Jira.
- **It doesn't guess about bold titles or crossed-out text.** A list under a bold title, such as "Out of scope",
  is shown but not promised, unless the title says "criteria". If it does hold promises, pick them at `confirm`.
  Crossed-out words are in no promise.
- **It reads a list under a real "Out of scope" sub-heading as criteria,** when that heading is inside the
  criteria section. Drop those at `confirm`.
- **The model can miss a promise.** The import says how many comments gave no suggestion and offers to show them.
- **A terminal isn't proof of a person.** An agent can answer the questions too. `check` warns when an agent's
  commit changes imported promises. An agent that commits under your name, with no sign it is an agent, looks like you.
- **OpenSpec's own `validate` may want SHALL or MUST, or a scenario.** The import adds no words nobody agreed
  to, so add them yourself: a scenario under the promise, and SHALL or MUST by rewording it at `confirm`.

## Commands

| Command | What it does |
|---|---|
| `proofbound init jira --site <name>.atlassian.net [--owner <name>]` | sets the repository up |
| `proofbound ticket import <KEY> [--no-ai] [--breaks <change>/<promise>]` | reads a story and asks about its comments |
| `proofbound ticket confirm <KEY>` | asks what is off limits, shows the list, asks once, writes the spec |
| `proofbound ticket diff [<KEY>]` | says what changed in Jira since the import |
| `proofbound ticket report <EPIC-KEY>` | lists an epic's stories, and its criteria no promise covers |
| `proofbound ticket cover <EPIC-KEY> <number> <change>/<promise>` | records that a promise covers an epic's criterion |

`import`, `diff`, `report` and `cover` contact Jira. `init jira` and `confirm` don't.

## Reference

The contract is [p18-jira-promises-spec.md](../../plans/p18-jira-promises-spec.md) (CLI-INV-218..234 in
[the CLI spec](../../../kernel/internal/cli/SPEC.md)). The decision is `VD-p18-jira-promises-2026-12-30`.

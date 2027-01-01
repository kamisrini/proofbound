# P18: Promises from Jira

If your team writes its requirements in Jira, you don't have to write them again as a spec. Proofbound reads
one story and turns its acceptance criteria into promises, in their own words. It can also point out what
people agreed to only in the comments, and you decide on each. You commit the result before the code. From
there, tasks, reviews and warranties work as for any spec.

The contract is [p18-jira-promises-spec.md](../../plans/p18-jira-promises-spec.md) (CLI-INV-218..234 in
[the CLI spec](../../../kernel/internal/cli/SPEC.md)). The decision is `VD-p18-jira-promises-2026-12-30`.

**Not in v0.3.2.** Until the next release, build Proofbound [from source](../../../README.md#quick-start-from-source).
It works with Jira Cloud, and has so far been tested only against a fake Jira, not a live site.

## Try it

```bash
bash docs/releases/p18/demo-jira.sh
```

It takes one story to a verified warranty in two throwaway repositories under `$HOME/projects/p18-jira-demo`,
one Spec Kit and one OpenSpec, and ends with `DEMO PASSED`. Jira and the AI model are small stand-ins on your
computer, so nothing is sent and nothing costs money. Add `--ask` to answer the questions yourself. Linux or WSL.

## Set it up

In your repository:

```bash
proofbound init jira --site yourcompany.atlassian.net --owner maya
```

The owner is whoever decides what is promised, usually the product owner. If the repository already has an
OpenSpec or Spec Kit profile, it stays as it is, owner included.

In your own shell, set your Jira login. Proofbound never writes it to a file, and sends it only to the site
named here:

```bash
export PROOFBOUND_JIRA_SITE=yourcompany.atlassian.net
export PROOFBOUND_JIRA_EMAIL=you@yourcompany.com
read -rs PROOFBOUND_JIRA_TOKEN && export PROOFBOUND_JIRA_TOKEN
```

The last line waits for you to paste an API token from your Atlassian account, without showing it.

Criteria are read from the heading "Acceptance criteria" in the description. If yours are in a field of their
own, the import names it; add it to `criteria` in `.proofbound/jira.json`:

```json
"criteria": [{"field": "customfield_10042"}, {"heading": "Acceptance criteria"}]
```

## Use it

```bash
proofbound ticket import SHOP-123
proofbound ticket confirm SHOP-123
```

- **`import`** lists the criteria as promises. If there are comments, it offers to ask an AI model which ones
  hold a promise, and shows the command, what is sent and the cost limit before you say yes. You answer each
  suggestion. `--no-ai` skips the model and lets you read the comments yourself.
- **`confirm`** shows the whole list. There you can add, reword or drop a promise, then write the files. It
  prints the `git add` and `git commit` to run.

Then `proofbound task start shop-123`, as for any change.

## When the ticket changes

Editing the ticket changes no promise, review or warranty. To see what moved:

```bash
proofbound ticket diff SHOP-123
```

To agree to the new version, run `import` and `confirm` again. Each promise keeps its number. A changed
promise needs a new review, as with any spec.

What you wrote under a promise, such as a scenario, stays with it. If its criterion is gone from the ticket,
`confirm` shows your text before you say yes, because it goes with the promise.

## Epics and bugs

- Import stories, not epics. `proofbound ticket report SHOP-100` lists an epic's stories with the state of
  each promise, and the epic's own criteria that no promise covers.
- `proofbound ticket cover SHOP-100 1 shop-123/FR-001` records that a promise covers the epic's criterion 1.
- `proofbound ticket import SHOP-200 --breaks shop-123/FR-001` notes on the Promise map which promise a bug
  broke. It doesn't change the promise's state.

## What it does not do

- **It doesn't judge the ticket.** A vague criterion becomes a vague promise. Reword it at `confirm`, or the
  reviewer can mark it unclear.
- **It doesn't write to Jira,** and nothing keeps the two in step. `check` never contacts Jira.
- **It doesn't guess about bold titles or crossed-out text.** A list under a bold title, such as "Out of scope",
  is shown but not promised, unless the title says "criteria". If it does hold promises, pick them at `confirm`.
  Crossed-out words are in no promise.
- **The model can miss a promise.** The import says how many comments gave no suggestion and offers to show them.
- **A terminal isn't proof of a person.** An agent can answer the questions too. `check` warns when an agent's
  commit changes imported promises. An agent that commits under your name, with no sign it is an agent, looks like you.
- **The criteria's words go into git,** and so does anything you drop, with your reason. Reword what is
  confidential before you write the files.
- **OpenSpec's own `validate` may want SHALL or MUST, or a scenario.** The import adds no words nobody agreed
  to, so add them yourself under the promise if you use it. They stay when you import again.

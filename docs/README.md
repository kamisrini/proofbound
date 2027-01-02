# Proofbound documentation

Proofbound is a warranty layer for code written by AI agents. Your agents write the code. Proofbound
shows what each change was asked to do, every line it touched outside that, whether its tests notice
when its code is undone, and which agent session wrote each line. Someone other than the author signs
off, and you get a warranty anyone can verify against your repository.

Current release: **v0.3.2** ([release notes](releases/r3/RELEASE-NOTES.md)).

**Find it here:** [Start](#start) · [Guides by task](#guides-by-task) · [Demos](#demos) · [Reference](#reference) ·
[Questions and problems](#questions-and-problems) · [Why it exists](#why-it-exists) ·
[How Proofbound is built](#how-proofbound-is-built) · [Earlier releases](#earlier-releases)

## Start

| You want to | Go to |
|---|---|
| Check an agent's work alone, in any git repository, with no setup | [Quick Task and Scope Report](releases/p14/README.md) |
| Set Proofbound up on an OpenSpec or Spec Kit project (about 5 minutes) | **[Quick start](quickstart.md)** |
| Set it up when your requirements are in Jira or another tracker † | **[Quick start: Jira](quickstart.md#jira)** |
| Set it up with no spec tool: promises as plain sentences † | **[Quick start: no spec tool](quickstart.md#no-spec-tool)** |
| Take one change from a task to a signed warranty, after setup | **[Your first warranty](releases/mvp/QUICKSTART.md)** |
| See it catch an agent before you install anything in your own project (about 15 minutes) | [Agent demo](releases/r3/DEMO-AGENT.md) |

## Guides by task

Entries marked † are newer than v0.3.2 and need a
[build from source](../README.md#quick-start-from-source). For the same list with each command, see
[all features](releases/r3/README.md#3-what-you-can-do).

### Say what is promised

| Task | Guide |
|---|---|
| Choose where your promises come from | [Promises: the ways compared](promises.md#where-promises-come-from) |
| Understand promises, and claim only some of a spec's | [Promises](promises.md) |
| Let your agent read a ticket, in Jira or any tracker, and agree to the promises it drafts † | [Promises from a ticket your agent reads](releases/p21/README.md) |
| Copy a Jira Cloud story's acceptance criteria word for word, and see later what changed in the ticket † | [Promises from Jira, word for word](releases/p18/README.md) |
| Write a promise as one sentence, with no spec tool † | [A promise in plain words](releases/p20/README.md) |
| Get an agent's commits to claim their spec automatically | [Your first warranty §1](releases/mvp/QUICKSTART.md#1-start-a-task-review-it-get-a-warranty) |

### Keep an agent inside its task

| Task | Guide |
|---|---|
| Keep a Claude Code agent inside the spec's area, and log which session wrote each line | [Your first warranty: Claude Code](releases/mvp/QUICKSTART.md#when-your-agents-run-in-claude-code) |
| Say which files no change may touch without a person's decision † | [Off-limits paths](releases/p19/README.md) |
| Answer, for each change, what the agent must not touch † | [A promise in plain words](releases/p20/README.md#what-the-agent-must-not-touch) |

### Review a change

| Task | Guide |
|---|---|
| Review in the browser: the Audit room, the Review bench, Issue the warranty | [Hands-on tour, step 15](releases/r3/DEMO-MANUAL.md#step-15--the-audit-room-audit-the-release-in-a-browser-and-close-the-exception) |
| Have an agent review first, while a person decides (on by default, runs on your click, costs money) | [The agent reviewer](quickstart.md#the-agent-reviewer-on-by-default) |
| Find the parts of a change no test notices | [Your first warranty: tests that can fail](releases/mvp/QUICKSTART.md#tests-that-can-fail-optional) |
| Fix a change whose review needs work | [Your first warranty: fix it forward](releases/mvp/QUICKSTART.md#when-a-review-says-needs_work-fix-it-forward) |

### Need fewer reviews by a person

| Task | Guide |
|---|---|
| Let an agent that earned trust have small, fully tested changes reviewed by a verifier key | [The earned review fast lane](releases/p9/README.md) |
| Make an agent earn trust again when its model changes | [Model-change awareness](releases/p12/README.md) |
| Settle a recurring review question once, with an expiry | [The precedent ledger](releases/p10/README.md) |
| Accept an agent's rewrite that keeps recorded behavior | [Runnable behavior locks](releases/p13/README.md) |

### Pull requests and releases

| Task | Guide |
|---|---|
| Make every pull request get a verdict | [Your first warranty §2](releases/mvp/QUICKSTART.md#2-every-pull-request-gets-a-verdict) |
| Attach signed proof to a release, and let a buyer check it in a browser | [Your first warranty §3](releases/mvp/QUICKSTART.md#3-attach-the-proof-to-a-release) |

### After the merge

| Task | Guide |
|---|---|
| See which proven promises have had their code changed since | [Living promises](releases/p8/README.md) |
| Record what happened in production, and stop counting a promise that broke there | [Production truth](releases/p11/README.md) |

### Audit and compliance

| Task | Guide |
|---|---|
| Map controls to SOC 2, ISO 27001, NIST SSDF, the EU AI Act and the EU Cyber Resilience Act | [Framework map](compliance/FRAMEWORK-MAP.md) |
| Arrange a range's checks under the points the EU Cyber Resilience Act and AI Act list, signed | [The regulatory dossier](releases/p17/README.md) |

### On your own, with no setup

| Task | Guide |
|---|---|
| See what an agent changed outside the paths you allowed | [Quick Task and Scope Report](releases/p14/README.md) |
| See which parts of the change no test notices | [Test Notice](releases/p15/README.md) |
| See whether a rewrite still does what the code did | [Solo Lock](releases/p16/README.md) |

## Demos

| Demo | What you do |
|---|---|
| [Agent demo](releases/r3/DEMO-AGENT.md) | An agent goes off-script and Proofbound catches it: about 15 minutes, you type every step. |
| [Live agent demo](releases/r3/DEMO-AGENT-LIVE.md) | The same, with a real Claude Code agent on your own account (about 20 minutes, about $1 of usage). |
| [The full tour](releases/r3/DEMO.md) | One script runs every feature in order on a Spec Kit project (about 2 minutes). |
| [The hands-on tour](releases/r3/DEMO-MANUAL.md) | The same tour, typed by hand, with why each step matters (about 20–30 minutes). |
| [One demo per feature](releases/r3/README.md#4-see-it-work-demos) | Each script builds a throwaway project and shows one feature. |

## Reference

- **CLI:** `proofbound help` prints every command and its flags.
- **Features and their commands:** [all features](releases/r3/README.md#3-what-you-can-do).
- **GitHub Action:** [`action.yml`](../action.yml), with the inputs `version`, `base` and
  `require-claims`.
- **Installer:** [`install.sh`](../install.sh).
- **Release notes and caveats:** [v0.3.x](releases/r3/RELEASE-NOTES.md). Read the caveats before
  relying on a warranty.

## Questions and problems

The [FAQ](faq.md) lists every question at the top, in these groups:

| Topic | In the FAQ |
|---|---|
| Windows or WSL, no spec, Spec Kit, OpenSpec, Jira and MCP, what it adds to git | [Getting started](faq.md#getting-started) |
| Where promises come from, Jira and your token, part of a spec, what a claim is checked for | [Specs and promises](faq.md#specs-and-promises) |
| Why start a task, lines outside the area, locks | [Working with agents](faq.md#working-with-agents) |
| The three roles, team setup, working alone, committed `.proofbound/` files | [Teams and roles](faq.md#teams-and-roles) |
| Whether AI decides, the browser, the kinds of question, re-reviews, a review that needs work | [Reviewing a change](faq.md#reviewing-a-change) |
| What a warranty does not guarantee, QA, EU laws, other tools | [What a warranty means, and compliance](faq.md#what-a-warranty-means-and-compliance) |
| A first release bundle, a page that stopped working | [Troubleshooting](faq.md#troubleshooting) |

Setup problems: [quick start, Troubleshooting](quickstart.md#troubleshooting). Messages about tickets:
[your agent reads them](releases/p21/README.md#if-something-goes-wrong), or
[the Jira import](releases/p18/README.md#if-something-goes-wrong).

## Why it exists

- [Overview](../README.md): what Proofbound answers for every agent change, and which checks hold even
  when the agent misbehaves.
- [Plain-English vision](../vision-plain-english.md): where the product is going.

## How Proofbound is built

For contributors, and for anyone checking our work. Proofbound is built under its own rules.

| Topic | Where |
|---|---|
| Rules | [Build laws](../CLAUDE.md), [quality gates](gates.md) |
| Plans | [Roadmap](../ROADMAP.md), [release plan](plans/RELEASE-PLAN.md), and each feature's spec in [`plans/`](plans/) |
| Why each choice was made | [Decisions](decisions/INDEX.md) |
| Package contracts | each `kernel/internal/<package>/SPEC.md`, for example [the CLI](../kernel/internal/cli/SPEC.md) |
| Evidence | independent reviews in [`verification/`](verification/), intent records in [`intent/`](intent/) |
| Known gaps | [Deferrals](deferrals.tsv), each with a stable ID ([format](deferrals-SPEC.md)) |
| Working in this repository | [Session commands](session-commands.md), [end-of-day prompt](eod-prompt.md) |
| Direction | [Vision 2028](../vision-2028.md), [the north star](../vision-100x.md) |
| Project history and rebuild | [The move to the Proofbound name](proofbound-identity-migration.md), [genesis prompt](../GENESIS-PROMPT.md), [migration prompt](../MIGRATION-PROMPT.md) |
| Preview, not finished | [Regeneration-repair gate](releases/r3/regen-repair/README.md) |

## Earlier releases

Everything they shipped is still in v0.3.2.

| Release | Pages |
|---|---|
| Release 2, the SDD warranty connector | [release notes](releases/r2/RELEASE-NOTES.md), [demo](releases/r2/DEMO.md) |
| Release 1, the trust record | [release notes](releases/r1/RELEASE-NOTES.md), [user guide](releases/r1/USER-GUIDE.md), [demo](releases/r1/DEMO.md), [full tour](releases/r1/FULL-TOUR.md) |

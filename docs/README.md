# Proofbound documentation

Proofbound is a warranty layer for code written by AI agents. Your agents write the code. Proofbound
shows what each change was asked to do, every line it touched outside that, whether its tests notice
when its code is undone, and which agent session wrote each line. Someone other than the author signs
off, and you get a warranty anyone can verify against your repository.

Current release: **v0.3.2** ([release notes](releases/r3/RELEASE-NOTES.md)).

## Get started

| | |
|---|---|
| **[Quick start](quickstart.md)** | Set Proofbound up on your OpenSpec or Spec Kit project in about 5 minutes. |
| **[Your first warranty](releases/mvp/QUICKSTART.md)** | After setup: start a task, let the agent work, review it, get a PASS, a pull-request verdict and a signed warranty. |
| **[Agent demo](releases/r3/DEMO-AGENT.md)** | An agent goes off-script and Proofbound catches it: about 15 minutes, you type every step. |
| **[Live agent demo](releases/r3/DEMO-AGENT-LIVE.md)** | The same, with a real Claude Code agent on your own account (about 20 minutes, about $1 of usage). |
| **[Promises](promises.md)** | What a change claims: how Proofbound reads a spec's promises, and how a pull request claims only some of them. |
| **[FAQ](faq.md)** | Short answers: pull requests only?, Windows or WSL, the EU Cyber Resilience Act and AI Act, using Proofbound without a spec, the Quick Task beside a spec task, Spec Kit and `init`, OpenSpec as well as Spec Kit, prompting a Spec Kit agent, part of a spec, working alone, why start a task when an agent codes, how lines outside the spec's area are found, the three roles and how each is recognised, where promises come from, what it reads from Jira and where your token goes, whether AI decides, whether the agent reviewer counts, team setup, what it adds to git, what is checked when a commit claims a spec, committed `.proofbound/` files, the browser, the two kinds of review question, where findings go, pointing the agent at a review that needs work, marking a promise unclear, re-reviews, earlier commits after a review that needs work, what a warranty does not guarantee, whether it replaces QA and testing, Proofbound beside Claude Approvals and Rattle, the first release bundle, a page that stopped working, the same review question twice. |

## Why it exists

- [Overview](../README.md): what Proofbound answers for every agent change, and which checks hold even
  when the agent misbehaves.
- [Plain-English vision](../vision-plain-english.md): where the product is going.

## Guides

| Task | Guide |
|---|---|
| Every command, what it is for, and where it is shown working | [What you can do](releases/r3/README.md#3-what-you-can-do) |
| Get an agent's commits to claim their spec automatically | [Your first warranty §1](releases/mvp/QUICKSTART.md#1-start-a-task-review-it-get-a-warranty) |
| Keep a Claude Code agent inside the spec's area, and log which session wrote each line | [Your first warranty: Claude Code](releases/mvp/QUICKSTART.md#when-your-agents-run-in-claude-code) |
| Check an agent's work alone, in any git repository, with no spec or setup | [Scope Report](releases/p14/README.md), [Test Notice](releases/p15/README.md), [Solo Lock](releases/p16/README.md) |
| Turn a Jira story's acceptance criteria into promises, and see later what changed in the ticket | [Promises from Jira](releases/p18/README.md) |
| Say which files no change may touch without a person's decision | [Off-limits paths](releases/p19/README.md) |
| Arrange a range's checks under the points the EU Cyber Resilience Act and AI Act list, signed | [The regulatory dossier](releases/p17/README.md) |
| Find the parts of a change no test notices | [Your first warranty: tests that can fail](releases/mvp/QUICKSTART.md#tests-that-can-fail-optional) |
| Make every pull request get a verdict | [Your first warranty §2](releases/mvp/QUICKSTART.md#2-every-pull-request-gets-a-verdict) |
| Attach signed proof to a release, and let a buyer check it in a browser | [Your first warranty §3](releases/mvp/QUICKSTART.md#3-attach-the-proof-to-a-release) |
| Review in the browser: the Audit room, the Review bench, Issue the warranty | [Hands-on tour, step 15](releases/r3/DEMO-MANUAL.md#step-15--the-audit-room-audit-the-release-in-a-browser-and-close-the-exception) |
| Have an agent review first, while a person decides (opt-in, costs money) | [Live agent demo: the review in the browser](releases/r3/DEMO-AGENT-LIVE.md#the-same-review-in-the-browser-optional) |
| Map controls to SOC 2, ISO 27001, NIST SSDF, the EU AI Act and the EU Cyber Resilience Act | [Framework map](compliance/FRAMEWORK-MAP.md) |

## Demos and tours

- [All demos](releases/r3/README.md#4-see-it-work-demos): each script builds a throwaway project and
  shows one feature.
- [The full tour](releases/r3/DEMO.md): every feature in order on one Spec Kit project.
- [The hands-on tour](releases/r3/DEMO-MANUAL.md): the same tour, typed by hand, with what each step
  does and why it matters.

## Reference

- **CLI:** `proofbound help` prints every command and its flags.
- **GitHub Action:** [`action.yml`](../action.yml), with the inputs `version`, `base` and
  `require-claims`.
- **Installer:** [`install.sh`](../install.sh).
- **Release notes and caveats:** [v0.3.x](releases/r3/RELEASE-NOTES.md). Read the caveats before
  relying on a warranty.
- **Earlier releases:** [Release 2](releases/r2/RELEASE-NOTES.md) (the SDD warranty connector) and
  [Release 1](releases/r1/RELEASE-NOTES.md) (the trust record, with its
  [user guide](releases/r1/USER-GUIDE.md)).

## How Proofbound is built

For contributors, and for anyone checking our work. Proofbound is built under its own rules.

- [Build laws](../CLAUDE.md) and [quality gates](gates.md).
- [Roadmap](../ROADMAP.md) and [release plan](plans/RELEASE-PLAN.md).
- [Decisions](decisions/INDEX.md): why each choice was made.
- Package contracts: each `kernel/internal/<package>/SPEC.md`.
- [Deferrals](deferrals.tsv): known gaps, each with a stable ID.
- [Vision 2028](../vision-2028.md) and [the north star](../vision-100x.md).

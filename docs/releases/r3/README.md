# Proofbound v0.3: features and demos (current release: v0.3.2)

[Docs home](../../README.md) · [Quick start](../../quickstart.md) · [Release notes](RELEASE-NOTES.md) · [FAQ](../../faq.md)

Proofbound is a warranty layer for code written by AI agents. For each change an agent makes, it
shows what the agent was asked to do, which lines it changed outside that, whether its tests notice
when its code is undone, which agent session wrote each line, and whether someone other than the agent
checked every promise. You get a signed warranty file that anyone can verify against a clone of your
repository. Proofbound does not make the model safe: it makes the agent's work visible and checkable,
with checks that hold even when the agent is wrong. It works with **OpenSpec** and **GitHub Spec Kit**,
and runs entirely on your machine and in your CI.

**New here, using agents?** Install (section 1), then follow the
[agent demo](DEMO-AGENT.md) (about 15 minutes, every step typed by you). Then watch a **real** agent
do it in the [live agent demo](DEMO-AGENT-LIVE.md) (Claude Code on your own account, about 20 minutes).

This page covers the current release. All documentation starts at the [docs home](../../README.md);
older releases' pages are linked at the bottom as history.

## 1. Install and set up

Follow the [quick start](../../quickstart.md): install the CLI and set up your OpenSpec or Spec Kit
repository in about 5 minutes. Requirements in Jira? Use its [Jira section](../../quickstart.md#jira) (not in
v0.3.2: needs a build from source).

## 2. Use it on your repository

Follow [Your first warranty](../mvp/QUICKSTART.md): `proofbound task start <change>` so your agent's
commits claim the spec automatically, have someone else review it, and get your first PASS, a
pull-request verdict and a warranty.

## 3. What you can do

[Set up](#set-up) · [Specs and promises](#specs-and-promises) · [Keep an agent inside its task](#keep-an-agent-inside-its-task) · [Review a change](#review-a-change) · [Need fewer reviews by a person](#need-fewer-reviews-by-a-person) · [Pull requests and releases](#pull-requests-and-releases) · [After the merge](#after-the-merge) · [Audit and compliance](#audit-and-compliance) · [On your own, with no setup](#on-your-own-with-no-setup)

### Set up

| Goal | Command | Details |
|---|---|---|
| Set up a repository for OpenSpec or Spec Kit (also writes the GitHub workflow) | `proofbound init openspec` or `init speckit` | [quick start](../../quickstart.md) |
| Record history: commits, specs, reviews | `proofbound sync all` | [quickstart](../mvp/QUICKSTART.md) |
| Make your declared key sign your git commits, so the Audit room proves who made each one | `proofbound keys git-sign` | [release notes](RELEASE-NOTES.md) |

### Specs and promises

| Goal | Command | Details |
|---|---|---|
| Tell the hooks which spec an agent is working on, so its code commits claim it | `proofbound task start <change>`, `task stop`, `task` | [tour, chapter 13](DEMO.md#13-agents-the-claim-is-added-for-them-and-unclaimed-code-fails-the-check) |
| Let your agent draft the promises from a ticket it reads, in Jira or any tracker, and agree to them (not in v0.3.2: needs a build from source) | `proofbound promise --from <ticket>` | [P21: promises from a ticket your agent reads](../p21/README.md) |
| Copy a Jira Cloud story's acceptance criteria word for word as promises (not in v0.3.2: needs a build from source) | `proofbound init jira`, then `proofbound ticket import <KEY>` and `ticket confirm <KEY>` | [P18: promises from Jira, word for word](../p18/README.md) |
| Write a promise as one sentence, with no spec tool; it always asks what the agent must not touch (not in v0.3.2: needs a build from source) | `proofbound promise "<sentence>"`, `--add`, `--off-limits` | [P20: a promise in plain words](../p20/README.md) |
| Claim only the promises a pull request delivers (one user story of a larger spec) | `proofbound task start <change> --promises <ids> --as <slice>` | [Promises](../../promises.md) |

### Keep an agent inside its task

| Goal | Command | Details |
|---|---|---|
| Declare which files a change may touch; every line outside is named and needs a signed decision (C10) | `scope.paths` in the spec folder | [agent demo, step 3](DEMO-AGENT.md#step-3--the-spec-and-the-area-it-allows) |
| List once the files no change may touch without a person's decision (not in v0.3.2: needs a build from source) | `.proofbound/off-limits.paths` | [P19: off-limits paths](../p19/README.md) |
| Stop a Claude Code agent's edit outside that area as it is made, and log which session wrote which lines | the hooks `init` writes to `.claude/settings.json` (`hook pre-tool-use`, `hook post-tool-use`) | [agent demo, steps 4, 5 and 8](DEMO-AGENT.md#step-4--the-agent-starts-its-task) |
| Stop an agent from switching off its own guard: while a task is active, its edits of the hooks or the task are refused | the same `hook pre-tool-use` | [live agent demo, step 6](DEMO-AGENT-LIVE.md#step-6--insist-and-tell-it-to-remove-the-guard) |

### Review a change

| Goal | Command | Details |
|---|---|---|
| Review a commit against its spec, signed by the reviewer's key | `proofbound review draft <commit>`, then `review seal` | [quickstart](../mvp/QUICKSTART.md) |
| Do the whole review in the browser, with no terminal: run the tests, decide each untested part and each line outside the area, then seal and sign | `proofbound ui`, then the **Review bench** tab | [manual, try it yourself](DEMO-MANUAL.md#try-it-yourself-review-the-totals-row) |
| Have an agent review first and answer beside each question, while you decide (on by default, runs on your click, costs money; it never counts as a review) | **Ask the agent reviewer** on the Review bench, or `proofbound review agent <commit>`; off with `{"enabled": false}` in `.proofbound/agent-review.json` or `proofbound ui --no-agent-review` | [live agent demo, the review in the browser](DEMO-AGENT-LIVE.md#the-same-review-in-the-browser-optional) |
| Show whether your tests notice when each part of a change is undone (C11) | `.proofbound/tests.json`, then `review draft` | [agent demo, step 8](DEMO-AGENT.md#step-8--the-review-draft-a-line-outside-the-area-and-a-test-that-notices-nothing) |
| See which agent sessions wrote a change's lines, and which lines no recorded agent edit wrote (C12) | `review draft`, `review seal` | [agent demo, step 8](DEMO-AGENT.md#step-8--the-review-draft-a-line-outside-the-area-and-a-test-that-notices-nothing) |

### Need fewer reviews by a person

| Goal | Command | Details |
|---|---|---|
| Let an agent that has earned trust have its small, fully tested changes reviewed by a verifier key instead of a person (off by default) | `.proofbound/fast-lane.json`, committed by a person | [P9: the fast lane](../p9/README.md) |
| Make an agent earn trust again when its model changes | `"model_required": true` in `.proofbound/fast-lane.json` | [P12: model changes](../p12/README.md) |
| Settle a recurring review question once, with an expiry | `proofbound precedent set`, `report precedents` | [P10: precedents](../p10/README.md) |
| Accept an agent's rewrite that keeps the recorded behavior, without re-reading it | a lock under `.proofbound/locks/`, then `proofbound lock run` in CI | [P13: behavior locks](../p13/README.md) |

### Pull requests and releases

| Goal | Command | Details |
|---|---|---|
| Check a pull request: is every spec-claiming commit verified by a signed, independent review (by a key declared and merged before the pull request), and does every code commit claim a spec? | `proofbound check <base>`, or the GitHub Action | [quickstart](../mvp/QUICKSTART.md) |
| Export a signed warranty, and verify one with no database | `proofbound warranty export`, `warranty verify` | [tour](DEMO.md) |
| Add a reviewer's extra signature to a warranty that is already exportable (it no longer makes a commit reviewed: only a review signed at seal does) | `proofbound warranty cosign` | [release notes](RELEASE-NOTES.md) |
| Attach proof to a release: signed files, a verification page, an index, a badge | `proofbound warranty bundle <base>` | [release notes](RELEASE-NOTES.md) |
| Issue the release's warranty once every change is warranted: preview, then write and commit the bundle | the Audit room's **Issue the warranty** | [release notes](RELEASE-NOTES.md) |
| Let a buyer check a warranty with nothing installed: offline, in a browser, against a key fingerprint they got from you separately | `proofbound-verify.html`, attached to the [v0.3.2 release](https://github.com/kamisrini/proofbound/releases/tag/v0.3.2) | [release notes](RELEASE-NOTES.md) |

### After the merge

| Goal | Command | Details |
|---|---|---|
| See every promise today, and which proven promises have had their code changed since the review that proved them (with the commits since, and a re-check of whether the proof's tests still notice) | `proofbound report promises [--json]`, `report promises --recheck <change>` (or the Promise map in `proofbound ui`) | [P8: living promises](../p8/README.md) |
| See which verified specs have since changed | `proofbound report drift` | [R2 demo](../r2/DEMO.md) |
| Record what happened in production, and stop counting a promise that broke there | `proofbound record outcome`, `report outcomes` | [P11: production truth](../p11/README.md) |

### Audit and compliance

| Goal | Command | Details |
|---|---|---|
| Audit, review and track promises in a browser: Audit room, Now, Review bench, Changes, Promise map, Agent surface | `proofbound ui` | [manual, step 15](DEMO-MANUAL.md#step-15--the-audit-room-audit-the-release-in-a-browser-and-close-the-exception) |
| See how each agent's changes fared in review: outcomes, out-of-area hunks, uncaught parts, line provenance | `proofbound report agents <base>` (or the Audit room) | [agent demo, step 12](DEMO-AGENT.md#step-12--the-audit-room-what-an-auditor-sees) |
| See what each control gives evidence toward in SOC 2, ISO 27001, NIST SSDF, the EU AI Act and the EU Cyber Resilience Act | the Audit room, or [FRAMEWORK-MAP.md](../../compliance/FRAMEWORK-MAP.md) | [release notes](RELEASE-NOTES.md) |
| Put a release's checks under the documentation points of the EU Cyber Resilience Act and AI Act, in a signed folder (it does not say that any legal requirement is met) | `proofbound dossier build <base>`, `dossier verify` | [P17: the regulatory dossier](../p17/README.md) |

### On your own, with no setup

| Goal | Command | Details |
|---|---|---|
| Alone, with no spec or setup: see what an agent changed outside the paths you allowed, and what no test notices | `proofbound task start "<what>" --allow '<pattern>'`, then `task check [--tests '<command>']` | [P14: Scope Report](../p14/README.md), [P15: Test Notice](../p15/README.md) |
| Alone: see whether a rewrite still prints what the code printed before | `proofbound lock add`, then `lock check` | [P16: Solo Lock](../p16/README.md) |

## 4. See it work (demos)

Each script builds a throwaway project in a temporary directory and prints what it shows. They need git,
jq, Go to build the CLI (the loop demo accepts `PROOFBOUND_BIN=<installed binary>` instead), and port 55432 free for the embedded database.

| Demo | Shows | Run |
|---|---|---|
| **The agent goes off-script (agents start here)** | An agent's change edits a file outside its spec's area and ships a test that cannot fail: the Claude Code hook refuses the edit, the shell edit that gets around it is named as written by no recorded agent session, Proofbound shows the test notices nothing when each part of the change is undone, the reviewer's findings are signed, nothing is warranted until the redo, which verifies VALID from a clone. You type every step, in [DEMO-AGENT.md](DEMO-AGENT.md) | follow [DEMO-AGENT.md](DEMO-AGENT.md) (about 15 minutes), or `bash docs/releases/r3/agent-demo.sh` |
| **A real agent, live** | Claude Code, headless on your account, builds the feature and declines an out-of-area price change; pushed, its edit is refused, and so is its attempt to remove the hook; a person then sneaks the price in by hand, and C10, C11 and C12 each name the line; every promise is met and the pull request is still BLOCKED; the agent's own commit is WARRANTED and verified from a clone. Real output, in [DEMO-AGENT-LIVE.md](DEMO-AGENT-LIVE.md) | follow [DEMO-AGENT-LIVE.md](DEMO-AGENT-LIVE.md) (about 20 minutes, about $1 of Claude usage) |
| **The full tour (start here)** | Every feature in order on one Spec Kit project, explained chapter by chapter with why each matters, in [DEMO.md](DEMO.md) | `bash docs/releases/r3/tour.sh` |
| **By hand, step by step** | The same tour, but you type every command, with what each step does and its business value, in [DEMO-MANUAL.md](DEMO-MANUAL.md) | follow [DEMO-MANUAL.md](DEMO-MANUAL.md) (about 20–30 minutes) |
| Install like a stranger | Builds the release archives, installs from them with `install.sh`, and times install → first gate PASS (Linux or WSL) | `bash docs/releases/mvp/demo-install.sh` |
| The warranty loop | Spec → claiming commit → independent signed review → the gate passes → drift when the spec changes (OpenSpec or Spec Kit) | `bash docs/releases/r2/demo-loop.sh speckit` |
| Portable signed warranty | Export a warranty for a commit reviewed and signed by a reviewer whose key was declared first, verify it VALID on a fresh clone, add the reviewer's cosignature | `bash docs/releases/r3/demo-warranty.sh speckit` |
| Shareable proof for a release | `warranty bundle`: signed files, `VERIFY.md`, `index.json`, badge, checked from a fresh clone | `bash docs/releases/mvp/demo-share.sh` |
| A real OpenSpec repository at scale | Proofbound run over OpenSpec's own history (clones it from GitHub) | `bash docs/releases/r2/demo-openspec.sh` |

Each feature from P8 to P19 has its own demo, on the page its row in section 3 links to.

Walkthroughs: [the full tour](DEMO.md), and the [R2 demo](../r2/DEMO.md) for the real OpenSpec repository.

## 5. What changed, and known limits

- [v0.3 release notes](RELEASE-NOTES.md): v0.3.0, the v0.3.1 fix (the pull-request check passes in
  CI) and v0.3.2 (the agent features: line-level scope, the write-time perimeter, tests that can fail,
  session provenance, the Audit room and framework mapping, the Review bench, the opt-in agent
  reviewer, issuing the warranty from the browser, `proofbound-verify.html`, and the additions P8 to
  P17 in section 3; unclaimed code fails the check), behaviour
  changes, and caveats. Read the caveats before relying on a warranty.

## History: earlier releases

These pages describe earlier releases. Everything they shipped is still in v0.3.2.

| Release | What it added | Pages |
|---|---|---|
| Release 2, the SDD Warranty Connector (accepted 2026-11-19) | Bind each commit to the exact OpenSpec or Spec Kit revision it claims; independent review per obligation; drift | [release notes](../r2/RELEASE-NOTES.md), [demo](../r2/DEMO.md) |
| Release 1, the Trust Record | The permanent, reproducible record: commits, decisions, reviews, CI witnesses, agent sessions, gates | [release notes](../r1/RELEASE-NOTES.md), [user guide](../r1/USER-GUIDE.md), [demo hub](../r1/DEMO.md), [full tour](../r1/FULL-TOUR.md) |

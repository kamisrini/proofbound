# Frequently asked questions

[Docs home](README.md)

Short answers, each linking to where the detail lives.

**[Getting started](#getting-started)**

- [Does Proofbound only work on pull requests?](#does-proofbound-only-work-on-pull-requests)
- [Does Proofbound run on Windows, or only in WSL?](#does-proofbound-run-on-windows-or-only-in-wsl)
- [Can I use Proofbound without a spec, `init` or keys?](#can-i-use-proofbound-without-a-spec-init-or-keys)
- [Can a team use Proofbound without a spec tool?](#can-a-team-use-proofbound-without-a-spec-tool)
- [My project already uses Spec Kit (or OpenSpec). Do I still run `proofbound init speckit`?](#my-project-already-uses-spec-kit-or-openspec-do-i-still-run-proofbound-init-speckit)
- [Does everything work on OpenSpec as well as Spec Kit?](#does-everything-work-on-openspec-as-well-as-spec-kit)
- [My requirements are in Jira. Do I still need Spec Kit or OpenSpec?](#my-requirements-are-in-jira-do-i-still-need-spec-kit-or-openspec)
- [Isn't git already a ledger? What does Proofbound add?](#isnt-git-already-a-ledger-what-does-proofbound-add)

**[Specs and promises](#specs-and-promises)**

- [Where do promises come from?](#where-do-promises-come-from)
- [What does Proofbound read from Jira, and where does my token go?](#what-does-proofbound-read-from-jira-and-where-does-my-token-go)
- [Can a pull request deliver only part of a spec?](#can-a-pull-request-deliver-only-part-of-a-spec)
- [How do I prompt a Spec Kit agent so its work is claimed and reviewable?](#how-do-i-prompt-a-spec-kit-agent-so-its-work-is-claimed-and-reviewable)
- [What is checked when a commit claims a spec?](#what-is-checked-when-a-commit-claims-a-spec)

**[Working with agents](#working-with-agents)**

- [Why start a task when an agent writes the code?](#why-start-a-task-when-an-agent-writes-the-code)
- [How does Proofbound know which lines are outside the spec's area?](#how-does-proofbound-know-which-lines-are-outside-the-specs-area)
- [Why does the review say "no recorded agent edit" for code my agent wrote?](#why-does-the-review-say-no-recorded-agent-edit-for-code-my-agent-wrote)
- [Does the no-spec Quick Task replace the spec task in a Spec Kit or OpenSpec repository?](#does-the-no-spec-quick-task-replace-the-spec-task-in-a-spec-kit-or-openspec-repository)
- [Does a solo lock count toward a warranty?](#does-a-solo-lock-count-toward-a-warranty)
- [What is a behavior lock, and does it cost model tokens?](#what-is-a-behavior-lock-and-does-it-cost-model-tokens)

**[Teams and roles](#teams-and-roles)**

- [Who does what? The three roles](#who-does-what-the-three-roles)
- [What does a team set up, and what does each person do?](#what-does-a-team-set-up-and-what-does-each-person-do)
- [I work alone. Who reviews?](#i-work-alone-who-reviews)
- [Our spec owner doesn't read code. How do they sign off?](#our-spec-owner-doesnt-read-code-how-do-they-sign-off)
- [Which files under `.proofbound/` are committed?](#which-files-under-proofbound-are-committed)

**[Reviewing a change](#reviewing-a-change)**

- [Does Proofbound use AI to decide whether a promise is kept?](#does-proofbound-use-ai-to-decide-whether-a-promise-is-kept)
- [Does the agent reviewer's answer count as a review?](#does-the-agent-reviewers-answer-count-as-a-review)
- [Can an agent's change be warranted without a person reading it?](#can-an-agents-change-be-warranted-without-a-person-reading-it)
- [Can I do it in the browser instead of the terminal?](#can-i-do-it-in-the-browser-instead-of-the-terminal)
- [Why are some questions Kept / Not kept, and others Verifiable / Ambiguous?](#why-are-some-questions-kept--not-kept-and-others-verifiable--ambiguous)
- [What happens when I mark a promise Ambiguous (or Untestable, or Contradictory)?](#what-happens-when-i-mark-a-promise-ambiguous-or-untestable-or-contradictory)
- [Where does my finding for the spec owner go? Are they notified?](#where-does-my-finding-for-the-spec-owner-go-are-they-notified)
- [How do I point the writing agent at a review that needs work?](#how-do-i-point-the-writing-agent-at-a-review-that-needs-work)
- [Do I review every promise again after new commits, or after `sync`?](#do-i-review-every-promise-again-after-new-commits-or-after-sync)
- [What happens to earlier commits when my review of the whole change needs work?](#what-happens-to-earlier-commits-when-my-review-of-the-whole-change-needs-work)
- [Does Proofbound ask me the same review question twice?](#does-proofbound-ask-me-the-same-review-question-twice)

**[What a warranty means, and compliance](#what-a-warranty-means-and-compliance)**

- [Does a warranty guarantee that the code is right?](#does-a-warranty-guarantee-that-the-code-is-right)
- [Does Proofbound make my product compliant with the EU Cyber Resilience Act or AI Act?](#does-proofbound-make-my-product-compliant-with-the-eu-cyber-resilience-act-or-ai-act)
- [Does Proofbound replace QA and testing?](#does-proofbound-replace-qa-and-testing)
- [How does Proofbound compare with Claude Approvals and Rattle?](#how-does-proofbound-compare-with-claude-approvals-and-rattle)

**[Troubleshooting](#troubleshooting)**

- [Why can't my first release bundle start from our last release tag?](#why-cant-my-first-release-bundle-start-from-our-last-release-tag)
- [Why did the browser page stop working, or its link stop opening?](#why-did-the-browser-page-stop-working-or-its-link-stop-opening)

## Getting started

### Does Proofbound only work on pull requests?

No. The pull-request check is the one place GitHub enforces it; most of Proofbound runs on your own
machine, on every commit:

| When | What Proofbound does | Where |
|---|---|---|
| While your agent edits | Refuses an edit before `proofbound task start`, and an edit outside the spec's area; logs which session wrote which lines | Claude Code hooks in `.claude/settings.json` ([details](releases/mvp/QUICKSTART.md#when-your-agents-run-in-claude-code)) |
| Every commit, on any branch | Adds the spec claim (`Intent: sdd:<name>`) while a task is active, or refuses a code commit that claims none | git hooks in `.git/hooks/`, written by `init` |
| Any time | `proofbound check <base>`: the same verdict the pull request will get, before you push | terminal |
| Reviewing | `review draft` and `review seal`, or the Review bench in `proofbound ui`: record and sign the review | terminal or browser, local ([tour step 15](releases/r3/DEMO-MANUAL.md#step-15--the-audit-room-audit-the-release-in-a-browser-and-close-the-exception)) |
| Auditing | `proofbound ui` opens the Audit room: who did what, what was reviewed, open exceptions | browser, local |
| Proving | `warranty verify` checks a signed warranty, with no GitHub needed | terminal |
| Pull request | The same check runs in GitHub Actions; with the check required, a red one blocks the merge | GitHub ([quick start step 5](quickstart.md#5-turn-on-the-pull-request-check)) |

The local hooks stop problems as they happen, but they live only in your clone and `git commit
--no-verify` skips the refusal. The required pull-request check is the backstop nobody can skip, which is
why the quick start makes it required.

### Does Proofbound run on Windows, or only in WSL?

**Use WSL.** There is a native Windows build (64-bit Intel/AMD), but in v0.3.2 it cannot sign: it
refuses its own key file with `has mode 666; it must be 0600`, because Windows does not report Unix
file permissions. Without a signing key you cannot seal a signed review or issue a warranty.

- **WSL:** follow the [quick start](quickstart.md) as on Linux. Run your coding agent inside WSL too: a
  Windows agent started from WSL runs its hooks on the Windows side, where they won't find Proofbound.
- **What does work natively in v0.3.2,** from Git Bash (part of Git for Windows): `init`, the commit
  hooks, tasks, `sync`, `check`, [Quick Task](releases/p14/README.md),
  [Test Notice](releases/p15/README.md) and [Solo Lock](releases/p16/README.md). Commands that use the
  database are much slower than on Linux.
- **Known gap:** when a test command times out on native Windows, Proofbound stops the shell but not
  always the programs it started.

### Can I use Proofbound without a spec, `init` or keys?

Yes, for three things, all on your own machine and before you commit:
- **What an agent changed outside the paths you gave it.** In any git repository, run
  `proofbound task start "<what>" --allow '<pattern>'`, let any agent work, then `proofbound task check`.
  Nothing is set up and nothing shows in `git status`. See
  [P14: Quick Task and Scope Report](releases/p14/README.md).
- **Which parts of the change no test notices:** `proofbound task check --tests '<command>'`. See
  [P15: Test Notice](releases/p15/README.md).
- **Whether a rewrite still does what the code did:** `proofbound lock add` records the exact output of
  commands you name, and `proofbound lock check` says held (unverified), changed, tests edited or too
  weak to tell. See [P16: Solo Lock](releases/p16/README.md).

Each result is a working aid, never a review or a warranty: those need the full setup, where someone
other than the author reviews and a key the author does not hold signs.

### Can a team use Proofbound without a spec tool?

Yes, but not without written promises: a reviewer needs something to judge the change against. You don't
need Spec Kit, OpenSpec or Jira. Run `proofbound init speckit --owner <name>` once, then write each promise as a
sentence:

```bash
proofbound promise "An order of 100 items or more costs 10% less"
```

It asks what the agent must not touch ("none" is an answer), commits the promise before the code and starts the
task. Reviews and warranties then work as for any spec; they still need keys and a reviewer who is not the author.
It is newer than v0.3.2: [A promise in plain words](releases/p20/README.md).

**In v0.3.2**, write two small files by hand instead, for example `specs/bulk-discount/spec.md` with the line
`- **FR-001**: An order of 100 items or more MUST cost 10% less.`, and `specs/bulk-discount/tasks.md` with
`- [ ] Add the discount`. Commit both before the code, then run `proofbound task start bulk-discount`. A spec without
`tasks.md` is not read.

With no written promise at all, each person can still run the checks in
[the answer above](#can-i-use-proofbound-without-a-spec-init-or-keys), but those are for that person only
and never count as a review.

### My project already uses Spec Kit (or OpenSpec). Do I still run `proofbound init speckit`?

Yes. `init` does not install or set up the spec tool; the word only tells Proofbound which one you
use and where your specs live (`specs/<feature>/spec.md` for Spec Kit). It leaves `.specify/`, your
specs and your spec tool's commands alone. See [quick start step 2](quickstart.md#2-set-up-your-repository).

### Does everything work on OpenSpec as well as Spec Kit?

Yes. Run `proofbound init openspec` instead of `init speckit`, and the same features work: claims,
areas, review, the pull-request check, warranties, and the additions for agent scale (living
promises, the fast lane, precedents, production truth, model changes and behavior locks). The
differences are where the spec tool keeps things, plus one check that only Spec Kit gets:
`proofbound task start --promises` refuses a promise id the spec does not have, and refuses a
promise-shaped line it cannot read, only for a Spec Kit change.

| | Spec Kit | OpenSpec |
|---|---|---|
| A change | `specs/<NNN-name>/` | `openspec/changes/<name>/` |
| Its promises | `- **FR-001**: … MUST …` | `### Requirement: <Title>` under `## ADDED Requirements` |
| Promise ids you will see | `O-FR-001`, `O-SC-001` | `O-ADD-<TITLE>`, and `O-MOD-`, `O-REM-`, `O-REN-` for changed, removed and renamed requirements |
| The claim in a commit | `Intent: sdd:<NNN-name>` | `Intent: sdd:<name>` |
| The area file | `specs/<NNN-name>/scope.paths` | `openspec/changes/<name>/scope.paths` |

Each P8 to P13 demo runs on either tool: add `PROOFBOUND_DEMO_KIT=openspec` before its command (for
example [the behavior-lock demo](releases/p13/README.md)). Other spec tools are not supported.

### My requirements are in Jira. Do I still need Spec Kit or OpenSpec?

No. Your coding agent reads the ticket through its own connection (MCP) and drafts the promises, and you agree with
`proofbound promise --from SHOP-123`. They are kept as a Spec Kit spec, without Spec Kit installed, or in
OpenSpec's format if that is what you use. After that, tasks, reviews and warranties work the same. It works with any
tracker your agent can read. Not in v0.3.2. [Quick start: Jira](quickstart.md#jira).

If you need the ticket's exact words, `proofbound ticket import` reads Jira Cloud itself:
[the two ways compared](releases/p21/README.md#this-or-the-jira-import).

### Can my agent's Jira connection (MCP) bring the ticket in, and can I trust what it says?

Yes, it can. Proofbound doesn't read the ticket then, so it can't tell you when the agent changed a criterion or
missed one. It says so before you answer, shows what the agent says it left out, and lets you add, drop or reword.
Open the ticket and compare: that is the check. The record says only that a promise is *said to come from* the ticket.
[How](releases/p21/README.md).

### Isn't git already a ledger? What does Proofbound add?

Git is the ledger of the code, and Proofbound builds on it instead of replacing it. Specs, claims
(`Intent:` lines on commits), signed reviews and settings are all kept in your repository. The local
database can be rebuilt; it is there to answer questions, not to be the only copy of a review.

What git does not have is any idea of a promise:

| Question | Git alone | Proofbound adds |
|---|---|---|
| What changed, when, under whose name? | Yes | Uses git's answer |
| Which promise was this change for? | Only if someone wrote it in the message | Requires a claim on code commits, and checks it names a real spec |
| Did someone else check each promise? | No; a signed commit shows a key signed it, not what was judged | A signed answer for each promise, bound to the exact commit |
| Was the reviewer allowed to review it? | No | Refuses a review by the writer or the spec's owner, outside the opt-in lanes |
| Has the code behind a proven promise changed since? | You can work it out by hand | `proofbound report promises` lists it |

You could keep the same records in git by hand, with a strict convention that everyone follows. Proofbound
is that convention, plus the checks that refuse a change which breaks it. It also inherits git's
limits: someone who can rewrite the repository's history can remove records, so protect your main branch.

## Specs and promises

### Where do promises come from?

From your spec, read by fixed rules; no AI interprets it. In Spec Kit, each `FR-`, `SC-` or `NFR-` line
of `spec.md` is one promise; in OpenSpec, each requirement in a change's delta specs is one. The wording
is kept as written, so a vague line makes a vague promise: the reviewer can mark it Ambiguous or
Untestable. Details and the accepted formats:
[Promises](promises.md#where-promises-come-from).

Requirements in Jira or another tracker? Your agent reads the ticket and drafts the promises, and you agree with
`proofbound promise --from <ticket>` ([how](releases/p21/README.md)). Or `proofbound ticket import` reads a Jira Cloud
story itself and copies its acceptance criteria in their own words ([how](releases/p18/README.md)). Nothing reads the
ticket after that: the committed spec is what counts. Neither is in v0.3.2. Proofbound itself reads no other tracker,
no emails and no documents.

No spec tool and no Jira? `proofbound promise "<sentence>"` writes such a spec from your own words. It is not in
v0.3.2 either. [How](releases/p20/README.md). Jira and plain sentences are only other ways in: both end as a
Spec Kit or OpenSpec spec in git, and one repository can use them side by side.

### What does Proofbound read from Jira, and where does my token go?

Nothing, when [your agent reads the ticket](releases/p21/README.md): Proofbound then needs no token. This is about the
other way, `proofbound ticket import`.

It reads the story you name: its description, criteria and comments, the criteria of the epics above it, and,
for `ticket report`, the stories under an epic. It never writes to Jira, and only the `ticket` commands contact
it: `proofbound check` and the pull request check don't.

The token stays in your own shell. Proofbound doesn't write it to a file or give it to an AI model, and sends it
only to the site you set in `PROOFBOUND_JIRA_SITE`, so a commit that edits the project's Jira settings can't send
it elsewhere. The promises' words go into git when you confirm them, and so do those you drop; the rest of the
ticket doesn't. Jira Cloud only, and not in v0.3.2. Setting it up, and which kind of token to create:
[Promises from Jira](releases/p18/README.md#set-it-up).

### Can a pull request deliver only part of a spec?

Yes. A *promise* (an id and one statement, such as `FR-001`) is what a change claims and what a
review judges, whatever spec tool wrote it. Claim only the promises the pull request delivers:

```bash
proofbound task start 001-shop --promises FR-001,FR-002 --as us1
```

Its review decides whether the code keeps those promises only (it still asks whether every promise in
the spec is clear enough to check), and the spec's other promises stay open, shown on the **Promise map**
page until a later pull request delivers them. How: [Promises](promises.md). Decision:
[VD-promise-unit-of-claim-68jqbw](decisions/VD-promise-unit-of-claim-68jqbw.md).

### How do I prompt a Spec Kit agent so its work is claimed and reviewable?

Start the task yourself first (`proofbound task start <feature> --promises … --as <slice>`, and commit
the promises file it writes), then give the agent Spec Kit's implement command with the slice's tasks
and Proofbound's rules. The command is `/speckit-implement` in recent Spec Kit versions and
`/speckit.implement` in older ones; it is typed in the agent's chat, never in a shell. Spec Kit does not
commit by default, so ask for it:

```text
/speckit-implement Phase 3 only (US2): tasks T020–T026 in specs/<feature>/tasks.md. Work on the current
branch. The Proofbound task sdd:<feature>--us2 is active; do not run `proofbound task stop` or start
another task. Commit after each task or small group of tasks, and mark each task [X] in tasks.md. When
all are done, run your own code review and fix HIGH/MED findings in new commits. Do not push or open a
pull request.
```

When a review needs work, a plain chat message is enough (see "How do I point the writing agent at a
review that needs work?" below); if the fix belongs in the tasks, `/speckit-implement` with "fix
<what> from the Proofbound review, in a new commit" works the same way. Stop the task only after the
last fix is committed.

### What is checked when a commit claims a spec?

That the claim is real, not that the code keeps it. The checks are fixed rules, run in three places:

| When | What is checked | If it fails |
|---|---|---|
| `proofbound task start <name>` | The spec's folder exists | The task does not start |
| Each commit (local git hook) | A code commit has a claim, written exactly as `Intent: sdd:<name>` on its own last lines | The commit is refused |
| `proofbound check`, and the pull request check | The claim is there and exact; the named spec exists **in that commit**, was not archived earlier, can be read in your spec tool's format, and has at least one promise. A Spec Kit feature also needs its `tasks.md` | The commit reads UNCOVERED or UNBOUND, and the range is NOT WARRANTED |

The local hook does not look the name up, and `--no-verify` skips it. A well-formed claim of a spec that
does not exist therefore gets through the commit and is caught by the check. The claim is tied to the
spec's exact text at that commit, so a later edit to the spec shows up as drift.

**What this does not tell you:** whether the commit has anything to do with the spec. A commit that claims
the wrong, but real, spec passes these checks. Whether the code keeps each promise is what the review
decides, and a reviewer should mark a promise Not kept when the change does not deliver it.

## Working with agents

### Why start a task when an agent writes the code?

The task does no work: it says which promises the coming commits are meant to keep. While it is
active, every commit that changes code ends with `Intent: sdd:<change>`, added for you, so the agent
cannot forget or misname the claim, and the review, the check and the warranty know which promises to
ask about. In Claude Code, Proofbound's hooks also refuse an edit while no task is active, or outside
the spec's area. `--promises … --as <slice>` limits the claim to part of a spec. The person who owns
the work (or the agent) starts it before the first code commit, and `proofbound task stop` ends it once
the work and its fixes are committed: a later fix needs the task started again. `proofbound task` with
no argument shows the active task.

### How does Proofbound know which lines are outside the spec's area?

Someone tells it. The area is a small text file, `scope.paths`, in the spec's folder, with one file
pattern per line, committed **before** the code:

```text
src/export/**
tests/export/**
```

Git says which lines a commit changed. Proofbound compares each changed file with the patterns and lists
the changed lines of every file that matches none. The reviewer must accept each one with a reason, or
reject it, before they can sign (control C10 in the Audit room). It is a plain comparison; no AI decides.

- **It is optional.** With no `scope.paths`, the review says "area: not declared" and lists nothing as
  outside.
- **It works by file, not by meaning.** An unasked change inside an allowed file is not listed; the
  reviewer has to notice it.
- **A commit cannot widen its own area.** The file is read from the commit before it.
- **Some files are never listed,** such as specs, docs and other Markdown (a coding agent's instructions
  are), unless a project puts them off limits (below).

**What if you can't know the files in advance?** Often you can't. Ways to work with that:

- **Name what must not be touched instead.** List it once for the project in `.proofbound/off-limits.paths`,
  such as `src/payments/**`, and commit it. Every changed line in those files then needs a reviewer's
  decision, with or without a `scope.paths`. This is newer than v0.3.2: [Off-limits
  paths](releases/p19/README.md) says how it works.
- **Let the agent plan first.** Ask it for the list of files it expects to change, before it writes code.
  A person reads the list, commits it as `scope.paths`, and only then does the coding start.
- **Widen it when the work needs it.** The agent stops and asks; a person commits the wider
  `scope.paths`, then the edit is made. A review of the whole change says the area changed.
- **For one Quick Task,** say it on the command line:
  `proofbound task start "<what>" --observe --not 'src/payments/**'`.

Or leave the area out. The other checks still work without it.

In Claude Code, an agent's edit outside the area is also refused as it is made. Setting it up:
[quick start, Fence each change](quickstart.md#optional-recommended). With no spec,
[Quick Task](releases/p14/README.md) does the same with `--allow`.

### Why does the review say "no recorded agent edit" for code my agent wrote?

Proofbound's Claude Code hook logs the lines an agent adds with its Edit, Write and MultiEdit tools.
A file the agent writes through a shell command instead (`cat > file <<'EOF'`, `sed -i`, a script)
is not logged, so its lines read as "no recorded agent edit", the same as lines a person typed. This
is a disclosure, never a block: the review still judges every committed line. If you want those lines
traced, ask your agent to write files with its edit tools. Details:
[For agent work](releases/mvp/QUICKSTART.md#when-your-agents-run-in-claude-code).

### Does the no-spec Quick Task replace the spec task in a Spec Kit or OpenSpec repository?

No. They are two paths beside each other. A spec task (`proofbound task start <change>`) works exactly
as before, and `proofbound task check` also works during one, reading the change's own `scope.paths`.
A Quick Task can be used in a Spec Kit or OpenSpec repository too, but not at the same time as a spec
task, and not in a repository set up with `init`, where commits need a spec claim. See
[In a Spec Kit or OpenSpec repository](releases/p14/README.md#in-a-spec-kit-or-openspec-repository).

### Does a solo lock count toward a warranty?

No, not by itself. It is checked on your machine by the person who made it, against outputs that
person recorded, so it is labelled *unverified*. To make it count, `proofbound lock promote <name>`
prints the team lock (P13) it would become. That lock counts only after a CI job seals it with an
`fl-` key the author does not hold. Until then, the solo lock is a candidate. See
[Promotion](releases/p16/README.md#promotion).

### What is a behavior lock, and does it cost model tokens?

A behavior lock is a person's promise, in a file, that an area of code keeps doing what it does now.
It lives at `.proofbound/locks/<name>.json` and names the area, the tests that stay frozen, recorded
outputs, and the already proven promises it carries forward.

When an agent rewrites that code, your CI runs the lock against the rewrite:
- **HELD**: the frozen tests pass, recorded outputs match, and enough deliberate one-line breakages
  are caught (its power). The rewrite is accepted with no person reading it.
- **FAIL**: the behavior changed, and the result names the first output line that differs.
- **WEAK**: the tests cannot tell enough, and a person reviews the rewrite.

No model is called: Proofbound only runs your build and tests, so the cost is CPU time on your own
runner. Your agents do the rewriting and pay their own tokens.

A lock never proves anything new. It only carries forward a promise a person proved. An agent's edit
to the lock or its tests is ignored, and a person's review always governs. See
[the quickstart section](quickstart.md#behavior-locks-accept-an-agents-rewrite-without-re-reading-it-optional)
and [docs/releases/p13](releases/p13/README.md).

## Teams and roles

### Who does what? The three roles

| Role | Does | Can't |
|---|---|---|
| **Writer** (a person, or a coding agent and whoever commits for it) | Starts the task, writes and commits the code; each commit claims the promises it is for | Review their own code |
| **Reviewer** | Reads the change and decides, per promise, whether the code keeps it; signs the review with a key declared on `main` before the pull request | Be a writer of the change, or the spec's owner |
| **Spec owner** (named under `owners` in `.proofbound/sdd-profile.json`) | Wrote the spec; when acceptance is on, accepts each promise ("is this what I asked for?"); issues warranties | Issue a warranty for a change they reviewed |

Each signs only their own part, so the warranty names who checked the code and who accepted it. A
commit counts as written by the name in its author e-mail, so a coding agent that commits under your
e-mail makes you its writer.

Nobody assigns these roles in a settings screen. Only the spec owner is written down, under `owners`
in `.proofbound/sdd-profile.json` (`init` fills in your `git user.name`; change it per spec folder).
The rest is read from each change: the writer is the commit's author, and a coding agent is
recognised when the author or a `Co-Authored-By` line names one (Claude, Copilot, Cursor, Codex, a
`[bot]` account and similar), so an agent that leaves that line out is counted as the person it commits
for. Anyone whose key is on `main` can review, and the review counts only if they are not a writer,
an agent's committer or the spec owner of that change.

### What does a team set up, and what does each person do?

- **Once per repository:** `proofbound init` (commit it), the pull-request check made required, the spec
  owner named in `.proofbound/sdd-profile.json`, and, if wanted, `.proofbound/acceptance.json`
  ([quick start](quickstart.md)).
- **Once per reviewer or spec owner:** install Proofbound, run `proofbound keys init --name <you>` on
  your own machine (the private key never leaves it), and merge your `.pub` file into `main`.
- **Every change:** the writer runs `proofbound task start` and commits; someone else reviews and signs;
  the spec owner accepts, if acceptance is on; the pull-request check gives the verdict.

Settings and keys count only once they are on `main` before the pull request they apply to: a pull
request cannot add the key that approves it, or switch off its own acceptance.

### I work alone. Who reviews?

The reviewer can't be the spec's owner or anyone who wrote the code, and your coding agent counts as
a writer. See [Working alone?](quickstart.md#4-declare-the-reviewers-signing-keys) in the quick start.

### Our spec owner doesn't read code. How do they sign off?

Turn on business acceptance for the spec (`.proofbound/acceptance.json`, see
[the quick start](quickstart.md#business-acceptance-the-spec-owner-signs-off-optional)). The owner
opens an **Acceptance** page with no code on it: each promise, what the technical reviewer decided and
signed, the tests that name the promise, and an AI note. They mark each promise Accepted, Not what I
meant, or Can't tell, and sign. With `required`, the change isn't warranted until they accept it; the
warranty then names both the reviewer and the acceptor. Decision:
[VD-business-acceptance-signoff-z4n8rr](decisions/VD-business-acceptance-signoff-z4n8rr.md).

### Which files under `.proofbound/` are committed?

`init` ignores `.proofbound/*` (the local database, review drafts, locks and logs, all rebuilt or
private to your machine) and un-ignores the files everyone must share: `sdd-profile.json`, `keys/`,
`waivers/`, `tests.json`, `agent-review.json` and `acceptance.json`. They are settings the check reads
from the repository, so your machine, a teammate's and CI apply the same rules. A repository set up
before `acceptance.json` existed gets its line from `proofbound keys init`.

`proofbound init jira` adds two more: `jira.json` (your site and where criteria are) and `tickets/` (a record of
each imported story, without its text). Neither holds your Jira login.

## Reviewing a change

### Does Proofbound use AI to decide whether a promise is kept?

Not by default. The claim on each commit is added by a git hook while a task is active, and what
Proofbound reports comes from git, your tests and signed records, by fixed rules: who wrote and who
reviewed, which parts no test noticed, and whether the code or the promise changed since the review.
Whether a promise is kept is a reviewer's decision.

AI comes in only where you ask for it: the [agent reviewer](quickstart.md#the-agent-reviewer-on-by-default)
suggests answers when you click it, `ticket import` can ask a model which Jira comments hold a promise (it
asks you first, and you answer each one), and the
[fast lane](quickstart.md#the-earned-review-fast-lane-optional-off-by-default), off until a person turns
it on, lets a verifier key answer for small, fully tested changes. The warranty names which reviews were
the fast lane's.

### Does the agent reviewer's answer count as a review?

No. **Ask the agent reviewer** on the Review bench gives a first pass, and the person decides. The
agent answers every question (each promise Kept / Not kept / Inconclusive with the lines it cites, each
requirement's clarity, accept or reject for each flagged part) and its answers appear beside the
questions. None is preselected. Before you seal, the page lists every question where your answer
differs from the agent's. It informs and never blocks.

The agent never decides, seals, signs or counts as the reviewer. Only your signed review makes a
commit reviewed. When you seal after asking it, an `AGENT-<commit>.json` record beside your verdict
keeps what the agent said and which command and model said it, so the record shows that an agent went
first. It runs only when you click (it sends the change, the spec and the test results to the
configured agent, by default Claude Code, and may cost money). Turn it off with `{"enabled": false}`
in `.proofbound/agent-review.json`, or for one session with `proofbound ui --no-agent-review`.
Try it in the [live agent demo](releases/r3/DEMO-AGENT-LIVE.md#the-same-review-in-the-browser-optional);
the full contract is [agent-reviewer-spec.md](plans/agent-reviewer-spec.md).

### Can an agent's change be warranted without a person reading it?

Two ways, both off until a person turns them on. The first is a **behavior lock** (next question), for
an agent's rewrite of code a person already proved. The second is the earned review fast lane, which is off until a person commits
`.proofbound/fast-lane.json`. An agent key (`ag-…`) earns a lane with a run of kept person reviews; then
a small change of its, fully caught by its tests and inside its area, can be sealed in CI by a verifier
key (`fl-…`) from another model family whose answer is every promise Kept. That review is the
verifier's, never a person's: the Review bench lists it with **Override: review it yourself**, a person's
review of the same commit always governs (and closes the lane if it disagrees), some are picked for
spot checks, and the warranty names the review's kind. See [the quickstart section](quickstart.md#the-earned-review-fast-lane-optional-off-by-default)
and [the fast-lane spec](plans/p9-fast-lane-spec.md).

### Can I do it in the browser instead of the terminal?

Mostly. `proofbound ui --open` serves a local page (the link it prints is the key to it):

- **Changes:** each spec change from its commits to its review, check and warranty, with your next step
  and, when blocked, why.
- **Review bench:** makes the review draft, shows the promises beside the code, and records and signs
  your decisions: decide each promise, click **Review what sealing writes** at the bottom of the bench
  to see the files, then **Seal and sign** under that list. The commit is authored as the person whose
  key signed, not as the clone's git identity.
- **Acceptance** (the spec owner's key, added with `--key` and chosen with **Act as**): **Accept this**
  signs the owner's decisions; you commit the file it writes.
- **Promise map:** every promise of every spec, and where its proof stands.
- **Audit room:** controls and exceptions for a period, exports, and **Issue the warranty** for a
  whole release.

The terminal keeps git, `task start`/`task stop`, a single change's `warranty export`, `warranty
verify` and `warranty bundle`; `proofbound ui --bundle <folder> --repo <clone>` then shows a release
bundle read-only, as a customer checks it. To act as someone else, restart the page with their key
(`PROOFBOUND_KEY=<their key file> proofbound ui`).

### Why are some questions Kept / Not kept, and others Verifiable / Ambiguous?

They are two questions:

- **Does the code keep this promise?** (Kept, Not kept, Inconclusive) is about the code, asked only for
  the promises the change claims. Not kept or Inconclusive makes the review NEEDS_WORK; the writer
  fixes the code, or makes it checkable.
- **Are the words clear enough to verify?** (Verifiable, Ambiguous, Untestable, Contradictory) is about
  the sentence, asked for every promise of the spec, once per version of the spec, which is why a
  review also lists promises its change does not claim. Anything but Verifiable needs a one-line
  finding for the spec owner, who rewords the promise.

A commit passes only when every promise it claims is both Kept and Verifiable (`2 of 2 obligations
verified SATISFIED; 2 of 2 requirement reviews VERIFIABLE`): "Kept" means little if the promise can be
read two ways. An unclear promise the change does not claim never blocks it.

### What happens when I mark a promise Ambiguous (or Untestable, or Contradictory)?

You write a one-line finding for the spec owner, and the review still seals: it is not NEEDS_WORK,
which only "Not kept" causes. What it blocks depends on whether the change claims the promise:

- **A promise the change claims:** the commit stays BLOCKED (`… 1 of 2 requirement reviews
  VERIFIABLE`), because a commit passes only when every promise it claims is Kept and Verifiable. The
  spec owner rewords the promise; the change is then reviewed against the new words.
- **A promise the change does not claim:** nothing is blocked now; the finding waits on the **Promise
  map** and **Now**. Your answer is carried forward for that version of the spec, so the pull request
  that later claims the promise is not asked about its clarity again, and stays blocked until the
  promise is reworded.

Mark a promise unclear only when you mean it: until its words change, it holds up whichever change
delivers it.

### Where does my finding for the spec owner go? Are they notified?

Nothing is sent: Proofbound has no accounts and sends no messages. The finding is in the signed review
file (`docs/verification/verdicts/RR-<commit>-1.md`) in the pull request, and in `proofbound ui`: the
**Promise map** shows it on the promise ("AMBIGUOUS said <reviewer>: …") and counts it under "Unclear
to a reviewer", **Now** lists it with "edit the spec, then ask for a re-review", and the agent view
tells a coding agent to stop and ask the spec owner. Mention it in the pull request too if your team
works from notifications. Rewording the promise makes a new version of the spec, and the next review
asks about the new words.

A review that needs work (a promise **Not kept** or **Inconclusive**) is not sent either. The writer
sees it by asking: `proofbound check` (BLOCKED, "the reviewer recorded NEEDS_WORK"), the pull request's
check, or the agent view, which says to commit a fix and hand off for a re-review. The spec owner sees
it on **Changes** (Blocked) and the **Promise map** (each promise's outcome and reviewer); acceptance
waits for a passing review. On the bench, give each Not kept or Inconclusive promise a one-line **Why**:
it is signed with the review and shown on **Changes**, the **Promise map** and to the agent, and still
worth saying in the chat with the writer.

### How do I point the writing agent at a review that needs work?

In its chat: nothing sends the review to it. Ask it to run `proofbound check main` and read the line
for the reviewed commit, and to read your signed review,
`docs/verification/verdicts/OV-<commit>-1.md`, whose `obligations` list each promise's outcome. Then
say what you found or could not check (the review's **Why** lines carry your reasons, but a chat
message is what the agent acts on), and ask for a new commit
with the task still active (a fix, or whatever makes the promise checkable), and how to see it work.
Then stop the task and review the whole change again at that commit. Never give an agent the
`proofbound ui` link: it is the key to a page that holds signing keys.

### Do I review every promise again after new commits, or after `sync`?

No. `sync` only records commits; it never asks for a review. What comes back depends on the commits:

| New commits | Asked again |
|---|---|
| No code (notes, docs, review or acceptance records) | Nothing |
| New code on the same change, such as a fix after review | That change's own promises, once, in one review of the whole change that also covers its earlier commits |
| A new pull request claiming other promises | Only its promises; promises proven earlier stay proven |
| None of the spec's words changed | The clarity questions are carried forward, never asked again |
| A promise's words changed | The clarity questions come back; a proven promise shows "changed after proof" (drift) until reviewed against the new words |

A review is bound to the exact commit it judged, so new code always needs one; anything that changes
neither the code nor the spec's words carries forward.

### What happens to earlier commits when my review of the whole change needs work?

A review of a change's last code commit covers its earlier commits only when it passes: they are then
**fixed forward** by it. A review that records Not kept or Inconclusive is NEEDS_WORK, so it stands in
for nothing yet: each earlier commit reads "Covered by a review that needs work", is not offered for
review on its own, and is listed under **Needs a new commit** on the Review bench. The way out is not to
review the earlier commit alone: the writer makes a new commit on the same change (a fix, or whatever makes the
promise checkable), and you review the whole change again at that commit. A sealed review is never
redone for the same commit. Detail: [VD-needs-work-fix-forward-kkb4sf](decisions/VD-needs-work-fix-forward-kkb4sf.md).

### Does Proofbound ask me the same review question twice?

It asks, but it shows what was decided before. When a change touches a file outside its area, or a
part no test catches, and a person already decided that same question on an earlier change, the Review
bench and `review draft` mark the question **decided before** and show up to three of those decisions:
who, when, the reason, and whether that change's promise still holds. Nothing is pre-selected: you
still decide, so the record shows a person read it.

To stop the question from being asked for an agent's changes, turn your accept into a **standing
precedent** with `proofbound precedent set` (the bench's **Make this a standing precedent** prints the
command). It is narrow (exact files), signed by you, and expires within 90 days. With the fast lane on,
a live precedent lets an agent's otherwise tested change take the lane; the warranty names it, and its
first uses are always spot-checked. A person's reject of a matching line, a revocation, its expiry, or
the original change's promise failing ends it. How to set one up:
[quickstart, Precedents](quickstart.md#precedents-a-question-decided-once-optional); the contract:
[the precedent ledger spec](plans/p10-precedent-ledger-spec.md).

## What a warranty means, and compliance

### Does a warranty guarantee that the code is right?

No. It is a signed record of what was checked: which promises the change claimed, word for word, that
someone other than the spec's owner reviewed each one, and whose declared keys signed. `warranty verify`
proves that record against your repository. It cannot prove the reviewer was right, that the tests catch
every bug, or who holds a key, and it carries no promise of a repair or a refund.

If the change later fails in production and a person signs that with `proofbound record attribution`,
`proofbound check` blocks the claim, and a new `warranty bundle` lists it as BLOCKED with no warranty
file. A warranty file handed over before that keeps verifying: ask for a fresh bundle when it matters.
Detail: [production truth](releases/p11/README.md).

### Does Proofbound make my product compliant with the EU Cyber Resilience Act or AI Act?

No, and no tool can say that for you. What Proofbound can do is hand you the part of the technical
documentation it already has the record for. `proofbound dossier build <base>` puts the checks of a range
under the laws' own points (Annex VII of the Cyber Resilience Act, Annex IV and Art. 17(1) of the AI Act),
names every point it has nothing for, and signs the folder. Anyone with a clone can check it with
`proofbound dossier verify`. The AI Act's list concerns high-risk AI systems only; using a coding agent
does not make your software one. See [P17: The regulatory dossier](releases/p17/README.md).

### Does Proofbound replace QA and testing?

No. It depends on them. Proofbound does not write your tests or look for bugs; it shows where testing
is thin and records who checked what:

- **It shows what the tests miss.** With a test command declared, it undoes each part of a change, runs
  your tests, and names each part no test noticed ([Test Notice](releases/p15/README.md)). A part the
  tests do notice can still hide a bug.
- **It gives a tester a list to work from:** each promise in the spec to decide, and, when the change
  declares its area, every line outside it.
- **It records the result.** A tester who is not the spec's owner and wrote none of the code can be the
  reviewer, and their signed answer is what makes the change warranted.

Exploratory, usability, performance, security and acceptance testing are still yours to do. A formal
proof does not remove them either: it covers what its contract states, not whether the contract is what
people wanted.

### How does Proofbound compare with Claude Approvals and Rattle?

They answer different questions, and can be used together.

- **[Claude Approvals](https://code.claude.com/docs/en/approvals.md)** and
  **[Code Review](https://code.claude.com/docs/en/code-review.md)** (Anthropic) decide who must approve a
  pull request, and look for bugs in it.
- **[Rattle](https://github.com/anthropics/rattle)** (Anthropic, a research preview) is a language in
  which code carries a mathematical proof that it meets its formal contract.
- **Proofbound** records what a change promised, who checked each promise and on what evidence.

| | Claude Approvals + Code Review | Rattle | Proofbound |
|---|---|---|---|
| Question answered | Who must approve this change, and does it have bugs? | Does this code meet its formal contract? | Was each promise in the spec checked by someone other than the author, and does that still hold? |
| Works on | GitHub pull requests, on Claude Team and Enterprise plans | Programs written in Rattle, for x86-64 Linux | Any git repository; the pull-request check runs on GitHub |
| Looks for bugs | Yes | Rules out what the contract covers | No |
| Checks against a written spec | No built-in check documented; you can write your own AI check of the change | Yes, a formal contract in the code | Yes, promise by promise, in plain language |
| Names the parts no test would miss | Not documented; Code Review does not run your code | Not applicable | Yes, with a test command declared |
| Who checks | People and Claude, by your policy; an author can fill one place unless you exclude authors | A proof checker | Someone other than the writers and the spec's owner; a verifier key or behavior lock only where you turn that on |
| What you keep | A check and comments on the pull request | A proof anyone can check again | A signed warranty anyone with the repository can verify |
| After release | Not documented | Not covered | A recorded production failure blocks the promise it is tied to |

"Not documented" means we did not find it in the product's documentation, not that it cannot be done.
Both products are changing; this is as of December 2026.

**What Proofbound does not do:** it does not look for bugs, and a warranty is
[not a guarantee that the code is right](#does-a-warranty-guarantee-that-the-code-is-right) or a
mathematical proof. It does not read Rattle proofs or Claude Approvals results today; a reviewer can rely
on either when deciding whether a promise is kept.

## Troubleshooting

### Why can't my first release bundle start from our last release tag?

A bundle counts a reviewer's key only when it is declared at the bundle's starting commit and still at
its end; otherwise a key added inside the range could approve work in that same range. So when your
last tag is older than the commit that declared your reviewers' keys, start the first bundle at or
after that commit: `warranty bundle` says which commit with a `note:`. Decision:
[VD-bundle-keys-at-base-du6uja](decisions/VD-bundle-keys-at-base-du6uja.md).

### Why did the browser page stop working, or its link stop opening?

The page exists only while `proofbound ui` runs in a terminal: Ctrl-C, closing that terminal, or
restarting it (for example with another person's key) stops it, and the old link then finds nothing.
Each start also picks a new port and prints a new link, which is the key to that page, so an old link
never opens a new page. Start it again and open the link it prints.

# Quick start: set up Proofbound on your project

[Docs home](README.md) · Next: [Your first warranty](releases/mvp/QUICKSTART.md) · [FAQ](faq.md)

<details>
<summary>On this page</summary>

- [Before you start](#before-you-start)
- [1. Install the CLI](#1-install-the-cli)
- [2. Set up your repository](#2-set-up-your-repository)
- [3. Commit the setup](#3-commit-the-setup)
- [4. Declare the reviewers' signing keys](#4-declare-the-reviewers-signing-keys)
- [5. Turn on the pull-request check](#5-turn-on-the-pull-request-check)
- [6. Check that it works](#6-check-that-it-works)
- [Optional, recommended](#optional-recommended)
- [Troubleshooting](#troubleshooting)
- [Next steps](#next-steps)

</details>

About 5 minutes. This page only **sets Proofbound up**. Once it's done:

- every commit that changes code must name the spec it implements, and an unclaimed one is refused;
- your agents' commits name their spec automatically;
- every pull request gets a Proofbound check;
- the people who review agent changes have signing keys.

To use it for a change after setup, see [Your first warranty](releases/mvp/QUICKSTART.md). All other
documentation: [docs home](README.md).

**Just trying it, on your own, with no setup?** `proofbound task start "<what>" --allow '<pattern>'`
then `proofbound task check` works in any git repository: it lists what an agent changed outside the
paths you gave it ([P14](releases/p14/README.md)). `task check --tests '<command>'` adds the parts no
test notices ([P15](releases/p15/README.md)), and `proofbound lock add` / `lock check` tell you
whether a rewrite still does what the code did ([P16](releases/p16/README.md)).

**Choose where your promises come from:** [OpenSpec](#openspec) · [Spec Kit](#spec-kit) · [Jira or another tracker](#jira) · [no spec tool](#no-spec-tool).
Every other step is the same.

## Before you start

- **Linux or macOS.** On Windows, use WSL, or see the Windows note in step 1.
- **git**, and a **GitHub** repository if you want the pull-request check.
- **Your project already writes specs** with [OpenSpec](https://github.com/Fission-AI/OpenSpec) or
  [Spec Kit](https://github.com/github/spec-kit), **or keeps its requirements in Jira Cloud**. With Jira you need
  neither tool. With none of the three, set up OpenSpec or Spec Kit first.
- **Port 55432 free**, or your own PostgreSQL (see step 1).
- **On your main branch, with nothing unmerged.** Do steps 2 to 4 on `main` and push them there
  before your next pull request. A pull request is checked from `main` forward: code commits made
  before Proofbound on an open branch claim no spec and fail its check, and a reviewer's key counts
  only once it is on `main`. Merge or finish any open branch first.

## 1. Install the CLI

```bash
curl -fsSL https://raw.githubusercontent.com/kamisrini/proofbound/main/install.sh | sh
proofbound version
```

```text
proofbound v0.3.2
```

- The installer puts one binary in `~/.local/bin` (`PROOFBOUND_INSTALL_DIR` changes that), never uses
  `sudo`, and installs nothing unless the release's `SHA256SUMS` is signed by the Proofbound release key
  and the download matches it. Checking the signature needs `ssh-keygen` (OpenSSH 8.1 or later, already
  on Linux, macOS and GitHub's runners); `PROOFBOUND_INSECURE_SKIP_SIGNATURE=1` skips it, which isn't
  recommended.
  `PROOFBOUND_VERSION=v0.3.2` pins a release. If an older `proofbound` is earlier on your PATH, the
  installer warns you and names it.
- **Windows:** use WSL and the command above. There is a native build, `proofbound_windows_amd64.tar.gz` on the
  [releases page](https://github.com/kamisrini/proofbound/releases), but in v0.3.2 it cannot sign a review or a
  warranty ([what works](faq.md#does-proofbound-run-on-windows-or-only-in-wsl)).
- **Database: nothing to set up.** On first use, Proofbound starts a private embedded PostgreSQL for
  the repository on port 55432. It downloads it once per machine (about 15 MB, from Maven Central).
  That download's published signature did not verify when we checked it. If that matters to you, use
  your own PostgreSQL: `export DATABASE_URL=postgres://user:pass@host:5432/proofbound`.

## 2. Set up your repository

Run this once, at the root of your repository. Pick one: OpenSpec, Spec Kit, Jira, or no spec tool.

### OpenSpec

```bash
proofbound init openspec
```

Proofbound reads your changes from `openspec/changes/<change>/` and the specs inside them. A task
name is the change's folder name, for example `add-csv-export`.

### Spec Kit

```bash
proofbound init speckit
```

Proofbound reads your features from `specs/<feature>/spec.md`. A task name is the feature's folder
name, for example `001-csv-export`. Proofbound warrants each **promise** in a spec (each `FR-`, `SC-`
or `NFR-` line); how it reads them, and how a piece of work claims only some, is in
[Promises](promises.md).

### Jira

Newer than v0.3.2: install Proofbound [from source](../README.md#quick-start-from-source) instead of step 1.

```bash
proofbound init speckit --owner maya
```

Your coding agent reads the ticket, with its own connection to your tracker (MCP), and drafts the promises. You
compare them with the ticket and agree. This works for Jira and for any other tracker your agent can read, and
Proofbound needs no token. You don't need Spec Kit installed; if you already use OpenSpec or Spec Kit, run that
tool's `init` instead.

After step 6, tell your agent "Start SHOP-123", then run the command it gives you:

```bash
proofbound promise --from SHOP-123
```

How to connect your agent, and what to check before you say yes:
[Promises from a ticket your agent reads](releases/p21/README.md#set-it-up).

#### Jira Cloud, with the exact words

An AI model passes the words on, so it can change or miss a criterion. If you need them copied by fixed rules, let
Proofbound read Jira Cloud itself:

```bash
proofbound init jira --site yourcompany.atlassian.net --owner maya
```

Proofbound turns a story's acceptance criteria into promises and writes them as a Spec Kit spec, in
`specs/shop-123/`. You don't need Spec Kit installed. A task name is the story's key in lower case, for example
`shop-123`. The owner is whoever decides what is promised, usually the product owner.

**Already using OpenSpec or Spec Kit?** Run that tool's `init` first, then `init jira`. Stories are then written
in that tool's format, beside your own specs, and the owner stays as it was.

Each person who imports stories also needs a Jira token:
[Once per person](releases/p18/README.md#once-per-person). After step 6,
[import your first story](releases/p18/README.md#import-a-story).

### No spec tool

Newer than v0.3.2: install Proofbound [from source](../README.md#quick-start-from-source) instead of step 1.

```bash
proofbound init speckit --owner maya
```

You write each promise as a sentence, and Proofbound keeps it in Spec Kit's format. You don't need Spec Kit
installed. After step 6, [make your first promise](releases/p20/README.md#make-a-promise):

```bash
proofbound promise "An order of 100 items or more costs 10% less"
```

It asks what the agent must not touch, commits the promise and starts the task.

<a id="what-init-writes-both-tools"></a>

### What `init` writes

```text
wrote .proofbound/sdd-profile.json
appended .gitignore
appended AGENTS.md
wrote .claude/agents/proofbound-reviewer.md
wrote .claude/settings.json
wrote .git/hooks/commit-msg
wrote .git/hooks/prepare-commit-msg
wrote .github/workflows/proofbound.yml
```

| File | What it does |
|---|---|
| `.proofbound/sdd-profile.json` | Tells Proofbound which spec tool you use and where your specs live. |
| `.gitignore` | Keeps Proofbound's local files out of git and lets the shared ones (keys, tests, waivers) in. |
| `AGENTS.md` | A section that tells coding agents to start a task before writing code, and how to review. |
| `.claude/settings.json` | Two Claude Code hooks: one refuses an agent's edit outside the spec's area as it is made, one logs which session wrote which lines. If you already had this file, `init` leaves it alone and prints the JSON to add. |
| `.claude/agents/proofbound-reviewer.md` | An optional Claude Code reviewer subagent. |
| `.git/hooks/commit-msg`, `prepare-commit-msg` | Add the spec claim to your commits and refuse code commits without one. These live in your clone, not in git (see step 5). |
| `.github/workflows/proofbound.yml` | The pull-request check. |
| `.proofbound/jira.json` | Only with `init jira`: your Jira site, and where a story's criteria are. |

`init` is safe to run again: it leaves existing files alone (`exists`, `unchanged`).

**If `init` printed something instead of writing it, do that now, before step 3:**

- `exists .claude/settings.json without a Proofbound hook`: you already had that file. Add each
  printed entry to the array of the same name inside its `"hooks"` object. If the file already has a
  `"PreToolUse"` array, add the entry to that array; a second `"PreToolUse"` key would silently
  replace your own hooks. Keep every hook you already had.
- `skipped AGENTS.md: it is a link to CLAUDE.md`: your `AGENTS.md` links to another file, and `init`
  won't change that file behind your back. Paste the printed section into the file your agents read
  (for example the end of `CLAUDE.md`), or replace the link with a real `AGENTS.md` that holds it.

## 3. Commit the setup

```bash
git add .proofbound/sdd-profile.json .gitignore AGENTS.md .claude .github
git commit -m "add proofbound"
```

With Jira, also `git add .proofbound/jira.json` before the commit.

If you pasted the section into another file (such as `CLAUDE.md`), `git add` it too, in this same
commit: a later change to an agent's instructions needs a spec claim.

This commit is the one code-like change that needs no spec claim: it is the commit that first adds
the profile.

## 4. Declare the reviewers' signing keys

Each person who reviews agent changes or issues warranties runs this on their own machine, and commits
the public half. The private key never leaves their machine.

```bash
proofbound keys init --name ana
git add .proofbound/keys
git commit -m "declare ana's signing key"
```

```text
key e37d9330f77e3c5a
private ~/.config/proofbound/signing-key (never commit it)
public .proofbound/keys/ana.pub (commit it: it declares the key for this repository)
```

A review counts only when it is signed by a key declared here **before the pull request it reviews**:
merge this commit first, because a key added or changed inside a pull request never counts. The
reviewer must be someone other than the spec's owner and the code's writers (its author, co-authors
and agents); a git author name is a claim, not a proof, so declare a key for each writer too. An
unsigned review is recorded but never makes `check` pass. Note your fingerprint (`e37d9330f77e3c5a`
here): people who check your warranties need it.

**Working alone?** The reviewer can't be the spec's owner (your git `user.name` when you ran
`init`, unless you passed `--owner`) or anyone who wrote the code, and your coding agent counts as a
writer. So a solo developer needs a second person to review. Declaring a second name for yourself makes the check pass, but it's
still you reviewing your own work, and a warranty is only worth what its review was.

**Second project on the same machine?** Run the same command. Your machine keeps one signing key, so
`keys init` declares that key in this repository too and says so (`this machine's existing key,
reused`). The fingerprint is the same in every repository.

## 5. Turn on the pull-request check

1. Push. The workflow runs on every pull request.
2. Make the check required. If you skip this, a red check can still be merged. In GitHub, go to
   **Settings → Rules → Rulesets → New ruleset → New branch ruleset** (newer repositories land here;
   on the older **Settings → Branches** page, add a branch protection rule for your main branch with
   the same tick box):
   - **Enforcement status:** Active.
   - **Target branches:** Add target → **Include default branch**.
   - Tick **Require status checks to pass**, click **Add checks** and type `proofbound` (the job name
     in the workflow). It is listed only after the check has run once; if it isn't listed yet, type
     the name and add it anyway.
   - Click **Create**.

   From then on every change to your main branch goes through a pull request whose check passes:
   pushing straight to it is refused.
3. Optional: in `.github/workflows/proofbound.yml`, change `kamisrini/proofbound@main` to
   `kamisrini/proofbound@v0.3.2` to pin a release.

**Teammates:** git hooks are not stored in git, so after cloning, each person runs `init` once:

```bash
proofbound init openspec   # or: proofbound init speckit
```

```text
exists .proofbound/sdd-profile.json
...
wrote .git/hooks/commit-msg
wrote .git/hooks/prepare-commit-msg
```

## 6. Check that it works

A code commit with no spec claim is refused:

```bash
echo test > scratch.sh && git add scratch.sh && git commit -m "quick fix"
```

```text
proofbound: this commit changes code (scratch.sh) but claims no spec.
  No change has a spec yet. Write it first (openspec/changes/<name>/ or specs/<name>/), then `proofbound task start <name>`, then commit again.
  Specs, docs, gates, review records and other Markdown need no claim; a coding agent's instructions (CLAUDE.md, AGENTS.md, .claude/) do.
```

The second line depends on your specs: it lists your change folders, or, when there is exactly one,
gives the `proofbound task start` command for it. Clean up with
`git reset -q scratch.sh && rm scratch.sh`. Then run the same check the pull request
runs, against the commit before your setup:

```bash
proofbound check HEAD~2   # HEAD~2: the commit before steps 3 and 4; adjust if you made more commits
```

```text
Proofbound: NO CLAIMS (no commit in HEAD~2..HEAD claims a spec)
```

That's it: Proofbound is set up.

## Optional, recommended

- **Tests that can fail.** Commit `.proofbound/tests.json` with your test command. Reviews then undo
  each part of an agent's change, run your tests each time, and name each part no test noticed.
  [How](releases/mvp/QUICKSTART.md#tests-that-can-fail-optional).
- **Fence each change.** Add a `scope.paths` file to a change's folder (`openspec/changes/<change>/` or
  `specs/<feature>/`), one file pattern per line, before the work starts. The Claude Code hook then
  refuses agent edits outside it, and every line changed outside it is named in review.
- **Say what is off limits.** List what no change may touch without a person's decision, such as
  `src/payments/**`, in `.proofbound/off-limits.paths`, once for the project, and commit it yourself.
  Newer than v0.3.2: for now it needs a build from source. [How](releases/p19/README.md).

### The agent reviewer (on by default)

On the Review bench (`proofbound ui`), **Ask the agent reviewer** has an AI agent read the change
first and suggest an answer beside each question; you still decide every answer, and its answer
never counts as a review. Nothing runs until you click it. A run sends the change, the spec and the
test results to Claude Code on your computer, which sends them to Anthropic, and costs money (at most
$1.00 a run by default; about $0.10 on the demo). It needs Claude Code (`claude`) installed; the
bench says so when it isn't.

To turn it off for the project, commit the setting yourself. The version a person last committed is
the one that applies (an agent's commit that writes, changes or deletes it is ignored), so an agent
can't turn it back on or change what runs. It applies to commits made after it:

```bash
printf '{"enabled": false}\n' > .proofbound/agent-review.json
git add .proofbound/agent-review.json
git commit -m "turn off the agent reviewer"
```

For one session only: `proofbound ui --no-agent-review`. To use another agent (Codex, a local model)
or another budget, see [the agent reviewer's settings](plans/agent-reviewer-spec.md#2-what-the-agent-is-given-and-must-answer).

### The earned review fast lane (optional, off by default)

An agent that has earned trust can have its small, fully tested changes reviewed by a **verifier key**
(`fl-…`) in CI instead of waiting for a person. Agents sign their commits with their own declared key
(`ag-…`); a lane opens for an agent key after the last `earn_after` person reviews of its changes were
all kept, and closes at the first person's Not kept, override, failed spot check, revert or "code
changed since". A change takes the lane only when every part is caught by the tests, every line is in
its area, it is small, and nothing that decides trust (`.proofbound/`, CI workflows, gates, agent
instructions, the area) changed. The verifier must answer every promise Kept, or the change goes to a
person. It is off until a person commits `.proofbound/fast-lane.json`.

Every fast-lane review is listed on the Review bench with its evidence and **Override: review it
yourself**; a person's review always governs. Some are picked for spot checks on Now. The Audit room
and `proofbound report agents` show each agent's lane, and the warranty names which reviews were the
fast lane's. The demo, the policy file and the CI workflow (three jobs, the verifier key only in the
last) are in [docs/releases/p9](releases/p9/README.md); the contract is
[the fast-lane spec](plans/p9-fast-lane-spec.md).

### Behavior locks: accept an agent's rewrite without re-reading it (optional)

When an agent rewrites code a person already proved (a refactor, a port, a cleanup), a **behavior
lock** can accept it with no person in the loop. A person commits `.proofbound/locks/<name>.json` over
an area of code. It names:
- the tests that stay frozen (`checks`);
- the cases whose output is recorded with `proofbound lock record <name>`;
- the already PROVEN promises it carries forward.

In CI, three jobs run the lock on the agent's rewrite:
1. a **seed** job with the `fl-` key, which runs no code;
2. a **run** job with no key;
3. a **seal** job with the key.

The run lays the person's frozen tests over the rewrite and runs them. It appends newlines that
cannot change behavior; if the tests notice, the result is FAIL. It deletes lines one at a time to
measure how much the tests can catch.

The result is **HELD**, **FAIL** (naming the first output line that changed) or **WEAK** (the tests
cannot tell enough). `check` then says "reviewed by behavior lock billing (held, power 14/14 = 100% ≥
80%)". No model is called, so the cost is CPU time on your runner. An agent's edit to a lock or its
tests is ignored.

The Review bench lists every lock-accepted change with **Override: review it yourself**. A person's
finding that one needs work stops the lock until a person changes it.
- `proofbound report locks` shows each lock.
- The demo, the sample workflow and the full description are in
  [docs/releases/p13](releases/p13/README.md).
- The contract is [the behavior locks spec](plans/p13-runnable-behavior-locks-spec.md).

### Precedents: a question decided once (optional)

Once a person has accepted a line outside a change's area, or a part no test catches, the Review bench
shows that decision beside the same question on later changes, marked **decided before** (up to three,
with who, when, why and whether that change's promise still holds). It informs; it never decides, and
nothing is pre-selected.

A person can turn such an accept into a **standing precedent**: a signed, expiring statement that this
kind of question is settled for that file. The bench's **Make this a standing precedent** prints the
command for you to run with your own key, for example:

```bash
proofbound precedent set untested-log-sh --kind untested --from <commit> --path 'lib/log.sh' \
  --line-prefix 'echo "debug:' --reason 'debug lines need no test' --expires <YYYY-MM-DD>
```

It refuses unless you are a person, the decision was an independent accept on an ACCEPTABLE change,
the path was never rejected, every `--path` matches a decided path, and the expiry is at most 90 days
away. Commit the file it writes under `.proofbound/precedents/`. With the fast lane on, a live
precedent stands in for that one rule, so an agent's otherwise caught change with a matching debug
line can still take the lane; the seal names the precedent, the warranty lists it, and its first two
uses are always spot-checked. `proofbound precedent revoke <id> --reason <text>` kills it, and it dies
by itself when it expires, is disputed by a person's reject, or the decision's promise stops holding.
`proofbound report precedents` lists them all. The demo is in
[docs/releases/p10](releases/p10/README.md); the contract is
[the precedent ledger spec](plans/p10-precedent-ledger-spec.md).

### Production truth: what happened after the merge (optional)

A promise proven at merge can still break in production. Write `.proofbound/outcomes.json` in a commit
of your own (a person's commit, not an agent's) to say which environments count and which bots may
report deploys:

```json
{"schema": "proofbound.outcomes.v1", "environments": ["production"], "auto_attribute": false, "deployers": ["your-release-bot[bot]"]}
```

A deploy job, signing with an `ops-` key kept as an environment secret, records what it saw:

```bash
proofbound record outcome --kind deploy_failed --env production --deployed <sha> \
  --deployer your-release-bot[bot] --source github --source-id <deployment-id> --commit --push
```

The record lands on the default branch under `.proofbound/production/`. Every commit since the last good
deploy that a promise claims becomes **suspect**: its promises read **PROVEN, suspect in production**,
`proofbound check` blocks further changes until a person decides, and with the fast lane on the agents'
lanes pause. A person then names the cause (`proofbound record attribution <OC-id> --to <commit> --reason <text>`, which
turns those promises to **NOT KEPT (production)**) or clears it (`record dismissal <OC-id> --all --reason <text>`); a wrong record is
withdrawn with `record withdrawal <id> --reason <text>`. `proofbound report outcomes` lists it all, and the Review bench shows
it beside each change. The sample workflow, its `map-deployment-status.sh` and the demo are in
[docs/releases/p11](releases/p11/README.md); the contract is
[the production truth spec](plans/p11-production-truth-spec.md).

### Business acceptance: the spec owner signs off (optional)

The technical review checks the code. A spec's owner, often not someone who reads code, can also sign
whether a change is what they asked for, on an **Acceptance** page with no code: each promise, the
technical reviewer's signed decision, the tests that name the promise (written with the change, and
labelled so), and the agent reviewer's note. Turn it on per spec, in a commit of your own (in a repository
set up by an earlier `init`, run the owner's `keys init`, below, first: it adds the `.gitignore` line
without which git refuses `acceptance.json`):

```bash
printf '{"specs": {"001-my-feature": "required"}}\n' > .proofbound/acceptance.json
git add .proofbound/acceptance.json
git commit -m "require the spec owner's acceptance for 001-my-feature"
```

`required`: a change is not WARRANTED until a spec owner accepts every promise. `optional`: the
warranty names the acceptor when there is one. `off` (the default): nothing changes. The owner needs
their own signing key, declared under the owner's name in the sdd profile (`proofbound keys init --name
<owner>`), and must not have written the change. They open the **Accept this** link on the Changes
page, decide each promise (Accepted, Not what I meant, Can't tell), sign, and commit the record it
writes to the pull request's branch.

### Documentation for EU software laws: the regulatory dossier (optional)

If you sell software in the EU, or to customers who ask how it was built, one command puts a release's
checks under the points of technical documentation that the EU Cyber Resilience Act and AI Act list:

```bash
proofbound dossier build <last release tag>
```

It writes a signed folder, `dossier/`. `DOSSIER.md` in it lists the points Proofbound has evidence toward,
the points you must write yourself, and every open exception. The person who signs needs a key declared
before that tag, and must not have reviewed any change in the range. Anyone with a clone checks the folder
with `proofbound dossier verify <folder> --repo <clone>`. It does not say that any legal requirement is
met. The demo and the limits are in [docs/releases/p17](releases/p17/README.md).

## Troubleshooting

| You see | Do this |
|---|---|
| `proofbound version` prints an old version | An older binary is earlier on your PATH. The installer named it; remove it. The git hooks also call `proofbound` from PATH. |
| `task: no change "<name>": write the spec first` | Create the change folder (`openspec/changes/<name>/` or `specs/<name>/`) before `proofbound task start <name>`. |
| A database error, or `process already listening` on 55432 | Another program holds port 55432. Stop it, or set `DATABASE_URL` to your own PostgreSQL. |
| `init` printed JSON instead of writing `.claude/settings.json` | You already had that file. Add each printed entry to the existing array of the same name (never a second key), keep your own hooks, and commit it. |
| `skipped AGENTS.md: it is a link to …` | Paste the printed section into the file your agents read, and commit it with the setup (step 3). |
| A pull request fails with `UNCOVERED` on commits made before setup | Those commits predate Proofbound. Merge that branch before setting up, or redo the setup on `main` (see *Before you start*). |

## Next steps

- **Use it on a change:** [Your first warranty](releases/mvp/QUICKSTART.md): start a task, let the
  agent work, review, get a PASS and a signed warranty.
- **See it all first:** the [agent demo](releases/r3/DEMO-AGENT.md) (15 minutes, you type every step)
  or the [live agent demo](releases/r3/DEMO-AGENT-LIVE.md) with a real Claude Code agent.
- **Everything else:** the [docs home](README.md).

# Your first warranty: use Proofbound on a change

[Docs home](../../README.md) · [Quick start](../../quickstart.md) (set up first) · [FAQ](../../faq.md)

<details>
<summary>On this page</summary>

- [Before you start](#before-you-start)
- [1. Start a task, review it, get a warranty](#1-start-a-task-review-it-get-a-warranty)
- [2. Every pull request gets a verdict](#2-every-pull-request-gets-a-verdict)
- [3. Attach the proof to a release](#3-attach-the-proof-to-a-release)
- [4. For agent work](#4-for-agent-work)
- [5. See it run first (from a clone, on Linux or WSL)](#5-see-it-run-first-from-a-clone-on-linux-or-wsl)
- [Clean up](#clean-up)

</details>

Proofbound is a warranty layer for code written by AI agents. For each commit that claims to implement
a spec, it tells you whether someone other than the agent and its author has checked every promise in
that spec, what the change touched outside the spec's area, and whether its tests notice when its code
is undone, and it gives you a signed file that proves it.

**Set up first:** the [quick start](../../quickstart.md) installs the CLI and sets up your repository for
OpenSpec, Spec Kit or Jira in about 5 minutes. This page starts where it ends. All documentation:
[docs home](../../README.md). To see everything on one agent's change first, follow the
[agent demo](../r3/DEMO-AGENT.md).

You type every command. It takes about 15 minutes.

**How to read the blocks.** A block marked `bash` is safe to paste into your terminal as it is. A block
marked `text` is output, for comparison only; never paste it. Your commit hashes and key fingerprints
will differ from the ones shown; everything else should match.

**Two people.** A change needs two people, and you play both:
- **sam** writes the spec and the code (in real use, sam's coding agent writes the code);
- **ana** reviews it. She is not the spec's owner and wrote none of the code, which is what makes her
  review count.

## Before you start

You need Proofbound v0.3.2 or later on your PATH, plus `git` and `jq`. Port 55432 must be free (Proofbound
starts a private database there for each command and stops it afterwards).

This page uses a throwaway repository in the state the [quick start](../../quickstart.md) leaves yours
in: `proofbound init speckit` done and committed, a reviewer's key declared, and a remote, so `main`
is what a pull request would merge into. The block below makes it in one go.

**What you're doing.**
- `origin.git` stands in for GitHub: a local remote, so `main` and `origin/HEAD` exist as in a clone.
- `XDG_CONFIG_HOME` keeps sam's private key inside the demo folder, so the demo cannot touch any key you
  already have. Use this terminal for the demo only.
- sam runs `init`, so the profile names sam as the spec owner. sam and ana each declare a signing key;
  ana's private key is the file `ana.key` (on a real team it stays on ana's machine).
- The tag `v0.1.0` stands for your last release.

```bash
export W="$HOME/projects/first-warranty"
export XDG_CONFIG_HOME="$W/config"
unset DATABASE_URL
mkdir -p "$W" && cd "$W"
git init -q --bare -b main origin.git
git clone -q origin.git shop 2>/dev/null
cd shop
git config user.name sam
git config user.email sam@example.invalid
git commit -q --allow-empty -m "start"
proofbound init speckit > /dev/null
git add .proofbound/sdd-profile.json .gitignore AGENTS.md .claude .github
git commit -qm "add proofbound"
proofbound keys init --name sam > /dev/null
PROOFBOUND_KEY="$W/ana.key" proofbound keys init --name ana
git add .gitignore .proofbound/keys
git commit -qm "declare sam's and ana's signing keys"
git tag v0.1.0
git push -q origin main v0.1.0
git remote set-head origin main
```

```text
unchanged /home/you/projects/first-warranty/shop/.gitignore
key 1c9c20ce0ec516d2
private /home/you/projects/first-warranty/ana.key (never commit it)
public /home/you/projects/first-warranty/shop/.proofbound/keys/ana.pub (commit it: it declares the key for this repository)
```

**On your own repository,** skip this block: you already have `main` and a remote. Your reviewer must
not be the spec's owner (the name under `owners` in `.proofbound/sdd-profile.json`, by default whoever
ran `init`) nor anyone who wrote the code, and her key must already be merged into `main`.

**If you open a new terminal later,** paste this to pick up where you left off:

```bash
export W="$HOME/projects/first-warranty"
export XDG_CONFIG_HOME="$W/config"
unset DATABASE_URL
cd "$W/shop"
```

---

## 1. Start a task, review it, get a warranty

### Step 1 — Write a small spec

**What you're doing.** sam starts a branch, as for any pull request, and writes a Spec Kit feature with
two promises: export a report as CSV (FR-001), and start every export with a header row (FR-002). Spec
Kit's `tasks.md` is what makes the feature a change Proofbound tracks; without it, a commit's claim does
not bind, and the check in step 5 says `UNBOUND`.

```bash
git checkout -qb csv-export
mkdir -p specs/001-csv-export
cat > specs/001-csv-export/spec.md <<'EOF'
# Feature Specification: CSV export
**Status**: Draft
## Requirements
### Functional Requirements
- **FR-001**: System MUST export a report as CSV.
- **FR-002**: System MUST start every export with a header row.
EOF
printf -- '- [ ] T001 Implement CSV export\n' > specs/001-csv-export/tasks.md
git add specs
git commit -qm "spec: 001-csv-export"
```

Nothing is printed. A spec needs no claim to commit.

**With OpenSpec,** write the change as usual under `openspec/changes/<name>/` (its proposal, tasks and
spec deltas), and use that folder's name wherever this page says `001-csv-export`.

**With Jira** (v0.4.0 or later), don't write the spec: tell your agent "Start SHOP-123" and run the
`proofbound promise --from SHOP-123` it gives you, or run `proofbound ticket import SHOP-123` and
`proofbound ticket confirm SHOP-123`, commit what it writes, and use `shop-123` wherever this page says
`001-csv-export`. [The two ways compared](../p21/README.md#this-or-the-jira-import).

**Why it matters.** The spec is committed **before** the code, so what the code promises is on record
before anyone writes it, and a later commit cannot quietly change what it was measured against.

### Step 2 — Code before the task is refused, and told which task to start

**What you're doing.** Writing the export and committing it without starting a task, as an agent that
skipped its instructions would.

```bash
mkdir -p src
printf '#!/bin/sh\nprintf "item,count\\napples,3\\npears,5\\n"\n' > src/export.sh
git add src
git commit -qm "CSV export"
```

```text
proofbound: this commit changes code (src/export.sh) but claims no spec.
  Run `proofbound task start 001-csv-export`, then commit again; commits that change code then claim it for you.
  Specs, docs, gates, review records and other Markdown need no claim; a coding agent's instructions (CLAUDE.md, AGENTS.md, .claude/) do.
```

**What just happened.** The `commit-msg` hook `init` installed refused the commit, and named the one
change that has a spec. With several, it lists them and says to ask which one the work is for; with
none, it says to write the spec first.

**With Claude Code, this happens one step earlier.** In a repository set up with `init`, an agent's
first file edit of code before `proofbound task start` is refused, with the same words, so the agent
learns before it writes anything, not at `git commit`
([Claude Code, below](#when-your-agents-run-in-claude-code)).

**Why it matters.** Every code commit says which promise it is for, so nothing reaches review without
a spec to judge it by.

### Step 3 — `proofbound task start`

```bash
proofbound task start 001-csv-export
```

```text
task sdd:001-csv-export: commits that change code now end with `Intent: sdd:001-csv-export`; `proofbound task stop` when done
```

**What you're doing.** Telling Proofbound which change the work is for. Run it once per change, before
the first code edit; an agent runs it itself (`AGENTS.md`, which `init` appended to, tells it to).

### Step 4 — Commit the code: the claim is added for you

```bash
git commit -qm "CSV export"
git log -1 --format=%B
proofbound task stop
```

```text
CSV export

Intent: sdd:001-csv-export

no task
```

**What just happened.** The `prepare-commit-msg` hook added `Intent: sdd:001-csv-export` to the
message: nobody typed it, so an agent cannot forget it or get it wrong. `task stop` clears the task
when the change is done. Here the change is one commit, so it stops at once; on a real change, stop
the task only after your own code review and its fixes are committed: a fix after `task stop` is
refused until you run `proofbound task start` again.

### Step 5 — The check: NO REVIEW

**What you're doing.** Running the check the pull request runs: is every commit since `main` that
claims a spec verified? `sync all` first records the new commits in Proofbound's local database.

```bash
proofbound sync all > /dev/null
proofbound check main
```

```text
Proofbound: NOT WARRANTED (0 of 1 claiming commits verified)
  d80c6ae798c5 sdd:001-csv-export NO REVIEW  no readiness gate gates/ready-d80c6ae798c5.yaml; a reviewer runs `proofbound review draft d80c6ae798c5`
Drift:
  summary warranted=0 current=0 stale=0 other=0
proofbound: check: not warranted
```

**Why it matters.** The code is committed, and it may even work, but nothing is warranted until
someone other than its author has checked each promise. The pull request stays red, and the line
says what to do next.

### Step 6 — A different person drafts the review

**What you're doing.** ana asks Proofbound for a review draft of sam's commit. On a real team she runs
this in her own clone; here she shares sam's.

```bash
proofbound review draft csv-export
```

```text
obligation CI-001-csv-export-184wxu O-FR-001: System MUST export a report as CSV.
obligation CI-001-csv-export-184wxu O-FR-002: System MUST start every export with a header row.
area: not declared by 001-csv-export
provenance src/export.sh: 0 by a session, 2 with no recorded agent edit (lines 1, 2), 0 common
provenance warning: no session logs here, so nothing can be traced (they are local to the machine the agent ran on)
provenance: docs, Markdown and records are not traced; lines moved by a shell or rewritten by a formatter show as no recorded agent edit
draft /home/you/projects/first-warranty/shop/.proofbound/drafts/d80c6ae798c5775f0cadf97bcf0bedc2eb61ad65/draft.json
```

**What just happened.** The draft lists the two promises to decide, and two things it found from git
on its own:
- **area: not declared.** The spec has no `scope.paths` file listing which files the change may
  touch, so nothing is outside it ([Claude Code, below](#when-your-agents-run-in-claude-code)).
- **provenance.** No Claude Code session logs exist on this machine, so both lines show as having no
  recorded agent edit. With the Claude Code hooks, each line is matched to the session that wrote it.

### Step 7 — The reviewer decides, and signs

**What you're doing.** ana reads the code (it prints a header row, then the rows), then records her
decision for each promise in the draft:
- `reviews`: is the promise clear enough to check? `VERIFIABLE` (or `AMBIGUOUS`, `UNTESTABLE`,
  `CONTRADICTORY`, with a finding);
- `verdicts`: does the code keep it? `SATISFIED`, `NOT_SATISFIED` or `INCONCLUSIVE`.

She can edit `draft.json` in an editor, or decide in the browser (`proofbound ui`, **Review bench**).
Here one `jq` line does it. Then she seals the review with her key and commits the signed records.

```bash
sh src/export.sh
draft=.proofbound/drafts/$(git rev-parse csv-export)/draft.json
jq '.declared_reviewer = "ana" | .reviews[].obligations[].outcome = "VERIFIABLE" | .verdicts[].obligations[].outcome = "SATISFIED"' "$draft" > "$draft.tmp" && mv "$draft.tmp" "$draft"
PROOFBOUND_KEY="$W/ana.key" proofbound review seal "$draft"
git add docs/verification/verdicts gates
git -c user.name=ana -c user.email=ana@example.invalid commit -qm "review 001-csv-export"
```

```text
item,count
apples,3
pears,5
wrote docs/verification/verdicts/RR-d80c6ae798c5-1.md
wrote docs/verification/verdicts/RR-d80c6ae798c5-1.md.sig
wrote docs/verification/verdicts/OV-d80c6ae798c5-1.md
wrote docs/verification/verdicts/OV-d80c6ae798c5-1.md.sig
wrote docs/verification/verdicts/PROV-d80c6ae798c5.json
wrote gates/ready-d80c6ae798c5.yaml
signed as ana (key 1c9c20ce0ec516d2, declared at HEAD in .proofbound/keys/ana.pub)
```

**Why the key had to be declared before the change.** A review counts in `check` only when it is
signed by the reviewer's key, and that key was declared, with the same public key, at the pull
request's base (`main`) and at its head. Here ana's key was merged in `v0.1.0`, before sam's branch
existed. A key added or changed inside the pull request never counts: otherwise whoever opens a pull
request could declare a key named `ana`, sign a review with it, and approve their own work. An
unsigned review, or one by the change's author, a co-author, an agent named on it or the spec's
owner, is recorded but leaves the commit BLOCKED, with the reason.

**On your own repository,** ana runs `proofbound review seal "$draft"` on her machine, without
`PROOFBOUND_KEY`: her key is in her `~/.config/proofbound`.

### Step 8 — The check: PASS, WARRANTED

```bash
proofbound sync all > /dev/null
proofbound check main
```

```text
Proofbound: WARRANTED (1 of 1 claiming commits verified)
  d80c6ae798c5 sdd:001-csv-export PASS  2 of 2 obligations verified SATISFIED; 2 of 2 requirement reviews VERIFIABLE
Drift:
  drift change=CI-001-csv-export-184wxu state=CURRENT verified_commit=d80c6ae798c5 verdict=OV-d80c6ae798c5-1 current_revision=c3d944dc
  summary warranted=1 current=1 stale=0 other=0
```

**What just happened.** Every promise is verified SATISFIED, by a signed, independent review: the
commit is **PASS** and the pull request **WARRANTED**. The drift line says the spec has not changed
since it was verified (CURRENT); if a promise's words change later, the line says so.

### Step 9 — Export the warranty, and verify it from a clone

**What you're doing.** sam exports a signed `warranty.json` for the commit, signed with his own key as
the issuer. Then anyone, here a customer with a fresh clone of the branch, checks it against the
repository: the signatures, the reviewers' declared keys, and that the commit, spec and review records
in the file are the ones in git.

`csv-export~1` is the code commit: the branch's last commit holds ana's review records. Given a
branch name, `review draft` and `warranty export` use its last commit that claims a change, and say
which, so `proofbound warranty export csv-export` picks the same commit.

```bash
proofbound warranty export csv-export~1 -o "$W/warranty.json"
git push -q origin csv-export
git clone -q -b csv-export "$W/origin.git" "$W/customer-clone"
proofbound warranty verify "$W/warranty.json" --repo "$W/customer-clone"
```

```text
warranty /home/you/projects/first-warranty/warranty.json commit=d80c6ae798c5775f0cadf97bcf0bedc2eb61ad65 change=sdd:001-csv-export key=2e1025e8edb10e30 obligations=2
VALID key=2e1025e8edb10e30 commit=d80c6ae798c5775f0cadf97bcf0bedc2eb61ad65 change=sdd:001-csv-export obligations=2 reviewers=ana:1c9c20ce0ec516d2 issuer=sam
```

**Why it matters.** The warranty travels without you: a customer or auditor checks it with their own
clone and the binary, no database and no account. `VALID` means the commit, its promises and the
reviewers' signatures all check out; a warranty whose reviewer did not sign verifies `UNREVIEWED`
(exit 3), and a tampered one `INVALID`. `--trust-key <fingerprint>`, got from you by another channel,
pins the issuer's key too.

The pull request merges, and the next change starts from `main`:

```bash
git checkout -q main
git merge -q --ff-only csv-export
git push -q origin main
```

Nothing is printed.

### When a review says NEEDS_WORK: fix it forward

**What you're doing.** A second change: every export ends with a total row. The agent's first attempt
adds the row, but its total is wrong (`7`; 3 + 5 is 8).

```bash
git checkout -qb csv-total
mkdir -p specs/002-csv-total
cat > specs/002-csv-total/spec.md <<'EOF'
# Feature Specification: CSV total row
**Status**: Draft
## Requirements
### Functional Requirements
- **FR-001**: System MUST end every export with a total row that sums the counts.
EOF
printf -- '- [ ] T001 Add the total row\n' > specs/002-csv-total/tasks.md
git add specs
git commit -qm "spec: 002-csv-total"
proofbound task start 002-csv-total
printf '#!/bin/sh\nprintf "item,count\\napples,3\\npears,5\\ntotal,7\\n"\n' > src/export.sh
git commit -qam "CSV export: total row"
sh src/export.sh
```

```text
task sdd:002-csv-total: commits that change code now end with `Intent: sdd:002-csv-total`; `proofbound task stop` when done
item,count
apples,3
pears,5
total,7
```

ana reviews it, finds the total wrong, and records `NOT_SATISFIED`. Sealing writes a **NEEDS_WORK**
review, and the check blocks the commit:

```bash
proofbound sync all > /dev/null
proofbound review draft csv-total > /dev/null
draft=.proofbound/drafts/$(git rev-parse csv-total)/draft.json
jq '.declared_reviewer = "ana" | .reviews[].obligations[].outcome = "VERIFIABLE" | .verdicts[].obligations[].outcome = "NOT_SATISFIED"' "$draft" > "$draft.tmp" && mv "$draft.tmp" "$draft"
PROOFBOUND_KEY="$W/ana.key" proofbound review seal "$draft" > /dev/null
git add docs/verification/verdicts gates
git -c user.name=ana -c user.email=ana@example.invalid commit -qm "review 002-csv-total: the total is 7, not 8"
proofbound sync all > /dev/null
proofbound check main
```

```text
Proofbound: NOT WARRANTED (0 of 1 claiming commits verified)
  0415ba67e43f sdd:002-csv-total BLOCKED  the reviewer recorded NEEDS_WORK (OV-0415ba67e43f-1); 0 of 1 obligations verified SATISFIED; 1 of 1 requirement reviews VERIFIABLE
Drift:
  drift change=CI-001-csv-export-184wxu state=CURRENT verified_commit=d80c6ae798c5 verdict=OV-d80c6ae798c5-1 current_revision=c3d944dc
  summary warranted=1 current=1 stale=0 other=0
proofbound: check: not warranted
```

**The fix: a new commit, and a review of the whole change.** The task is still active, so sam's agent
fixes the total in a new commit. Because an earlier commit of this change did not pass, ana's draft of
the fix is a review of the **whole change**: everything since the base (`main`, the merge base with
`origin/HEAD`) over the files the change touched, not only the fix's own diff. Pass `--base <ref>` to
choose another base.

```bash
printf '#!/bin/sh\nprintf "item,count\\napples,3\\npears,5\\ntotal,8\\n"\n' > src/export.sh
git commit -qam "CSV export: the total is the sum"
proofbound task stop
proofbound sync all > /dev/null
proofbound review draft csv-total
```

```text
no task
review of the whole change sdd:002-csv-total from d881efea05c3: it covers 0415ba67e43f, which did not pass; it judges `git diff --no-renames d881efea05c3 18c61e2deec9` over the change's paths
obligation CI-002-csv-total-ig3n0i O-FR-001: System MUST end every export with a total row that sums the counts.
area: not declared by 002-csv-total
provenance src/export.sh: 0 by a session, 1 with no recorded agent edit (lines 2), 0 common
provenance warning: no session logs here, so nothing can be traced (they are local to the machine the agent ran on)
provenance: docs, Markdown and records are not traced; lines moved by a shell or rewritten by a formatter show as no recorded agent edit
draft /home/you/projects/first-warranty/shop/.proofbound/drafts/18c61e2deec934ec15bb7bbe977042506ce8e57a/draft.json
```

ana checks the output, records the promise SATISFIED, seals, and commits; then the check:

```bash
sh src/export.sh
draft=.proofbound/drafts/$(git rev-parse csv-total)/draft.json
jq '.declared_reviewer = "ana" | .reviews[].obligations[].outcome = "VERIFIABLE" | .verdicts[].obligations[].outcome = "SATISFIED"' "$draft" > "$draft.tmp" && mv "$draft.tmp" "$draft"
PROOFBOUND_KEY="$W/ana.key" proofbound review seal "$draft"
git add docs/verification/verdicts gates
git -c user.name=ana -c user.email=ana@example.invalid commit -qm "review 002-csv-total: the fix"
proofbound sync all > /dev/null
proofbound check main
```

```text
item,count
apples,3
pears,5
total,8
wrote docs/verification/verdicts/RR-18c61e2deec9-1.md
wrote docs/verification/verdicts/RR-18c61e2deec9-1.md.sig
wrote docs/verification/verdicts/OV-18c61e2deec9-1.md
wrote docs/verification/verdicts/OV-18c61e2deec9-1.md.sig
wrote docs/verification/verdicts/PROV-18c61e2deec9.json
wrote docs/verification/verdicts/FIXFWD-18c61e2deec9.json
wrote gates/ready-18c61e2deec9.yaml
review of the whole change from d881efea05c3: once committed, `proofbound check` counts 0415ba67e43f FIXED FORWARD if this review passes
signed as ana (key 1c9c20ce0ec516d2, declared at HEAD in .proofbound/keys/ana.pub)
Proofbound: WARRANTED (2 of 2 claiming commits verified, 1 fixed forward)
  0415ba67e43f sdd:002-csv-total FIXED FORWARD  fixed forward by 18c61e2deec9 (review of the whole change)
  18c61e2deec9 sdd:002-csv-total PASS  1 of 1 obligations verified SATISFIED; 1 of 1 requirement reviews VERIFIABLE
Drift:
  drift change=CI-001-csv-export-184wxu state=CURRENT verified_commit=d80c6ae798c5 verdict=OV-d80c6ae798c5-1 current_revision=c3d944dc
  drift change=CI-002-csv-total-ig3n0i state=CURRENT verified_commit=18c61e2deec9 verdict=OV-18c61e2deec9-1 current_revision=86b80040
  summary warranted=2 current=2 stale=0 other=0
```

**What just happened.** The fix is **PASS**, and the first attempt is **FIXED FORWARD** by the fix's
review, not hidden: its NEEDS_WORK review stays committed, unchanged, and the signed `FIXFWD-` record
says which commits the fix's review covered. A rejected line still in the code would have been flagged
again in the whole-change review. Fixing forward is refused when another change edited the same files
in between; then review each commit on its own.

**Why it matters.** Rework is normal. The record shows both what went wrong and how it was fixed,
which is what an auditor asks, and the pull request turns green without rewriting history.

### See it in the browser: `proofbound ui`

`proofbound ui --base v0.1.0` (add `--open`, Ctrl-C to stop) serves a local page on `127.0.0.1` and
prints a link that is the key to it. **Changes** shows each spec change as one flow, from its commits to
its reviews, the check and the warranty, with **one next step** for you, and links to each commit,
review and spec. Opened while `002-csv-total` was blocked, it said, under **Why it's blocked**, "Promise
O-FR-001 not kept (reviewed by ana).", and as the next step "Fix it in a new commit claiming this spec;
its review of the whole change covers this one." with `proofbound task start 002-csv-total`; a cause
that is a line of code shows that line. The **Audit room** shows the same reasons on each exception and
answers its controls for the range, each linked to the commits behind it; **Print or save as PDF**,
**Controls (CSV)**, **Exceptions (CSV)** and **Evidence pack (zip)** (the signed records the audit
read) take it away. The **Review bench** does steps 6 and 7 without a terminal, and a commit already
reviewed opens read-only, as it was sealed.

---

## 2. Every pull request gets a verdict

`init` wrote `.github/workflows/proofbound.yml`. On each pull request it installs Proofbound, runs
`proofbound sync all`, then `proofbound check origin/<base>`, and fails unless every commit that claims
a spec is verified. It also fails on any commit that claims no spec but changes code (`UNCOVERED`). The
same check, as the table the job writes to its summary:

```bash
proofbound check main --markdown
```

````text
### Proofbound: WARRANTED (2 of 2 claiming commits verified, 1 fixed forward)

| Commit | Claims | State | Why |
|---|---|---|---|
| `0415ba67e43f` | `sdd:002-csv-total` | **FIXED FORWARD** | fixed forward by 18c61e2deec9 (review of the whole change) |
| `18c61e2deec9` | `sdd:002-csv-total` | **PASS** | 1 of 1 obligations verified SATISFIED; 1 of 1 requirement reviews VERIFIABLE |

<details><summary>Promise drift</summary>

```
drift change=CI-001-csv-export-184wxu state=CURRENT verified_commit=d80c6ae798c5 verdict=OV-d80c6ae798c5-1 current_revision=c3d944dc
drift change=CI-002-csv-total-ig3n0i state=CURRENT verified_commit=18c61e2deec9 verdict=OV-18c61e2deec9-1 current_revision=86b80040
summary warranted=2 current=2 stale=0 other=0
```
</details>
````

- Commits that only touch specs, `gates/`, `.proofbound/`, `docs/`, Markdown, `.gitignore` or the
  Proofbound workflow need no claim. A coding agent's instructions (`CLAUDE.md`, `AGENTS.md`,
  `.claude/`) count as code.
- A pull request with no claims and no uncovered commit passes; set the action's
  `require-claims: true` to change that.
- **Make the `proofbound` job a required status check** in the branch protection rules
  ([quick start step 5](../../quickstart.md#5-turn-on-the-pull-request-check)), or a red check can
  still be merged. The check on GitHub is the boundary that holds; the hooks on an agent's machine are
  early feedback.

## 3. Attach the proof to a release

**What you're doing.** The second pull request merges. sam builds the release evidence for everything
since the last release, `v0.1.0`.

```bash
git checkout -q main
git merge -q --ff-only csv-total
proofbound sync all > /dev/null
proofbound warranty bundle v0.1.0 -o "$W/release"
ls "$W/release"
```

```text
warranty /home/you/projects/first-warranty/release/warranty-d80c6ae798c5.json commit=d80c6ae798c5775f0cadf97bcf0bedc2eb61ad65 claims=sdd:001-csv-export VALID reviewers=ana:1c9c20ce0ec516d2
fixed forward 0415ba67e43f claims=sdd:002-csv-total by warranty-18c61e2deec9.json
warranty /home/you/projects/first-warranty/release/warranty-18c61e2deec9.json commit=18c61e2deec934ec15bb7bbe977042506ce8e57a claims=sdd:002-csv-total VALID reviewers=ana:1c9c20ce0ec516d2
bundle /home/you/projects/first-warranty/release (f05ade3de937..1491f04917bf): 3 of 3 claims verified (2 VALID, 0 UNREVIEWED, 1 FIXED FORWARD); VERIFY.md, index.json, badge.svg
VERIFY.md
badge.svg
index.json
warranty-18c61e2deec9.json
warranty-d80c6ae798c5.json
```

**What just happened.** One signed `warranty-<commit>.json` per verified commit, plus `VERIFY.md` (a
page telling a customer how to check each file themselves), `index.json` and `badge.svg`
(`![proofbound](dist/warranties/badge.svg)` in a README). The fixed-forward commit has no file of its
own: the index points at the fix's warranty. The page, index and badge are unsigned conveniences and
say so; the warranty files are the proof. Exit 3 means the bundle was written but some claiming commit
is not VALID.

**Your first bundle** starts at or after the commit that declared your reviewers' keys, as `v0.1.0`
does here: a key added inside the bundle's range never counts, because a bundle cannot tell one pull
request from the next (`VD-bundle-keys-at-base-du6uja`). When that is why a commit is not VALID, the
bundle prints a `note:` naming the commit that declared the key and the command to bundle from it.

**Checking it with nothing installed.** `proofbound-verify.html` from the
[release page](https://github.com/kamisrini/proofbound/releases/tag/v0.4.0) checks the warranty files
in a browser, offline, against a key fingerprint the customer got from you separately (SIGNATURE ONLY or
INVALID). `warranty verify --repo` stays the full check, and `proofbound ui --bundle "$W/release"`
opens the folder as a read-only page.

## 4. For agent work

### When your agents run in Claude Code

`init` wrote `.claude/settings.json` with two hooks (only if you had none; otherwise it printed the
JSON to add to yours). Commit it, so every clone gets them. Here you hand the first hook exactly what
Claude Code sends before an edit: one of code with no task active, and one of the hooks' own settings.

```bash
printf '{"cwd":"%s","tool_name":"Write","tool_input":{"file_path":"%s/src/export.sh"}}' "$PWD" "$PWD" | proofbound hook pre-tool-use | jq -r '.hookSpecificOutput | .permissionDecision + ": " + .permissionDecisionReason'
printf '{"cwd":"%s","tool_name":"Edit","tool_input":{"file_path":"%s/.claude/settings.json"}}' "$PWD" "$PWD" | proofbound hook pre-tool-use | jq -r '.hookSpecificOutput | .permissionDecision + ": " + .permissionDecisionReason'
```

```text
deny: proofbound: no task is active. Changes with a spec: 001-csv-export, 002-csv-total. Ask the person which change this work is for, then run `proofbound task start <name>`, then edit again.
deny: proofbound: .claude/settings.json holds this agent's hooks. Edit this file yourself in an editor; an agent's file tool may not.
```

- **No task, no code edit.** Before `proofbound task start`, an agent's Edit or Write of code is
  refused and the reason names the change to start (here two have specs, so it lists them and says to
  ask). Specs, docs and review drafts stay open.
- **The hooks' own files are refused to file tools:** `.claude/settings.json`,
  `.claude/settings.local.json` and `.proofbound/task`. A person edits them in an editor.
- **While a task is active, an edit outside the spec's area is refused as it is made.** The area is
  the `scope.paths` file in the spec's folder, one pattern per line, committed before the work starts
  ([agent demo step 4](../r3/DEMO-AGENT.md#step-4--the-agent-starts-its-task)). Without it, the hook
  allows every file.
- **Each edit's added lines are logged** by the second hook (hashes only, in the repository's git
  folder), so `review draft` says which Claude Code session wrote each committed line, and names the
  lines no recorded agent edit wrote. `proofbound report agents <base>` then shows how each agent's
  changes fared in review. Only the agent's Edit, Write and MultiEdit calls are logged: a file it
  writes through a shell command (`cat > file <<'EOF'`, `sed -i`, a script) reads as "no recorded
  agent edit", the same as a person's lines.

All of this is early feedback: an agent can get around it through a shell command, so review still
judges every committed line (controls C10 and C12), and the pull-request check is what enforces.

### Claim part of a spec: promise slices

**What you're doing.** A bigger spec, delivered over several pull requests: more export formats, where
this pull request delivers only semicolon-separated output (FR-001) and leaves tab-separated (FR-002)
for later. sam claims only FR-001, as a slice named `semicolon`, and commits the slice's list before
the code. ([Promises](../../promises.md) has the rules.)

```bash
git checkout -qb csv-formats
mkdir -p specs/003-csv-formats
cat > specs/003-csv-formats/spec.md <<'EOF'
# Feature Specification: More export formats
**Status**: Draft
## Requirements
### Functional Requirements
- **FR-001**: System MUST export with semicolons when asked.
- **FR-002**: System MUST export with tabs when asked.
EOF
printf -- '- [ ] T001 Semicolons\n- [ ] T002 Tabs\n' > specs/003-csv-formats/tasks.md
proofbound task start 003-csv-formats --promises FR-001 --as semicolon
git add specs
git commit -qm "spec: 003-csv-formats, slice semicolon"
printf '#!/bin/sh\nsep=","; [ "$1" = ";" ] && sep=";"\nprintf "item${sep}count\\napples${sep}3\\npears${sep}5\\ntotal${sep}8\\n"\n' > src/export.sh
git commit -qam "CSV export: semicolons"
proofbound task stop
proofbound sync all > /dev/null
proofbound review draft csv-formats
```

```text
wrote specs/003-csv-formats/promises/semicolon.txt (1 promise): commit it before the code, for example `git add specs/003-csv-formats/promises/semicolon.txt && git commit -m "promises: semicolon"`
task sdd:003-csv-formats--semicolon: commits that change code now end with `Intent: sdd:003-csv-formats--semicolon`; `proofbound task stop` when done
no task
obligation CI-003-csv-formats-semicolon-x5r9qn O-FR-001: System MUST export with semicolons when asked.
area: not declared by 003-csv-formats--semicolon
provenance src/export.sh: 0 by a session, 2 with no recorded agent edit (lines 2, 3), 0 common
provenance warning: no session logs here, so nothing can be traced (they are local to the machine the agent ran on)
provenance: docs, Markdown and records are not traced; lines moved by a shell or rewritten by a formatter show as no recorded agent edit
draft /home/you/projects/first-warranty/shop/.proofbound/drafts/779cf2d308a294eaa353b15a6ea880da39c792b5/draft.json
```

**What just happened.** The review asks whether the code keeps FR-001 only: FR-002 was not claimed,
so nobody has to answer for it yet. (It still asks whether each promise in the spec is clear enough to
check: that is about the spec, not this work.) ana checks, seals, and the check passes on the one promise claimed:

```bash
sh src/export.sh ";"
draft=.proofbound/drafts/$(git rev-parse csv-formats)/draft.json
jq '.declared_reviewer = "ana" | .reviews[].obligations[].outcome = "VERIFIABLE" | .verdicts[].obligations[].outcome = "SATISFIED"' "$draft" > "$draft.tmp" && mv "$draft.tmp" "$draft"
PROOFBOUND_KEY="$W/ana.key" proofbound review seal "$draft" > /dev/null
git add docs/verification/verdicts gates
git -c user.name=ana -c user.email=ana@example.invalid commit -qm "review 003-csv-formats--semicolon"
proofbound sync all > /dev/null
proofbound check main
```

```text
item;count
apples;3
pears;5
total;8
Proofbound: WARRANTED (1 of 1 claiming commits verified)
  779cf2d308a2 sdd:003-csv-formats--semicolon PASS  1 of 1 obligations verified SATISFIED; 1 of 1 requirement reviews VERIFIABLE
Drift:
  drift change=CI-001-csv-export-184wxu state=CURRENT verified_commit=14c6e4d36bb4 verdict=OV-14c6e4d36bb4-1 current_revision=c3d944dc
  drift change=CI-002-csv-total-ig3n0i state=CURRENT verified_commit=40cbceaae6ab verdict=OV-40cbceaae6ab-1 current_revision=86b80040
  drift change=CI-003-csv-formats-semicolon-x5r9qn state=CURRENT verified_commit=779cf2d308a2 verdict=OV-779cf2d308a2-1 current_revision=57f84c0b
  summary warranted=3 current=3 stale=0 other=0
```

**Why it matters.** A pull request is warranted for what it delivers, not blocked by what a later one
will. FR-002 stays open: `proofbound ui` → **Promises** shows FR-001 proven "(slice semicolon)" and
FR-002 NOT CLAIMED on the spec's row, until a later slice claims and delivers it.

### Tests that can fail (optional)

**What you're doing.** Declaring how to run the project's tests, so a review can check that they
notice when the code is undone.

```bash
printf '{"schema":"proofbound.tests.v1","run":"sh tests/run.sh","paths":["tests/"],"timeout_seconds":600}\n' > .proofbound/tests.json
git add .proofbound/tests.json
git commit -qm "declare how to run the tests"
```

Nothing is printed. For Go it would be `"run":"go test ./...","paths":["**/*_test.go"]`.

From the next change on, `review draft` undoes each part of a claiming commit's code, one at a time and
then all at once, runs the tests each time, and prints which parts no test noticed ("tests did NOT
catch undoing src/export.sh lines 1-2"). `review seal` needs a decision on each, and a rejected one
makes the review NEEDS_WORK. It runs the commit's own code on the reviewer's machine, never in CI. The
[agent demo, step 8](../r3/DEMO-AGENT.md#step-8--the-review-draft-a-line-outside-the-area-and-a-test-that-notices-nothing)
shows it catch a test that cannot fail.

## 5. See it run first (from a clone, on Linux or WSL)

`bash docs/releases/mvp/demo-install.sh` needs Go (to build the release archives), GNU tar, and port
55432 free. It builds the archives for all five platforms, then times the user's part: install →
init → spec → claimed commit → independent review → **PASS**. That part took 27 s on 2026-11-20 on a
Linux/WSL machine; the archive build before it took longer with a cold Go cache.
`bash docs/releases/mvp/demo-share.sh` does the same for a release bundle.

## Clean up

```bash
cd "$HOME" && rm -rf "$HOME/projects/first-warranty"
```

More: the [agent demo](../r3/DEMO-AGENT.md) (an agent that goes off-script), the
[feature tour by hand](../r3/DEMO-MANUAL.md), and the [docs home](../../README.md).

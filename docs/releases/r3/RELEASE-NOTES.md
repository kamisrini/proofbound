# Proofbound release notes (v0.3.0 to v0.4.0)

[Docs home](../../README.md) · [Features and demos](README.md)

<details>
<summary>On this page</summary>

- [v0.4.0 (2027-01-01)](#v040-2027-01-01-off-limits-paths-and-promises-from-a-ticket-or-a-sentence)
- [v0.3.2 (2026-11-23)](#v032-2026-11-23-a-ui-for-compliance-reviewers-spec-owners-and-agents-unclaimed-code-fails-the-check-agents-get-the-claim-added-for-them-line-level-scope-signed-waivers-and-release-evidence-in-a-browser)
- [v0.3.1 (patch, 2026-11-20): the pull-request check works in CI](#v031-patch-2026-11-20-the-pull-request-check-works-in-ci)
- [Install](#install)
- [What's new since v0.2.0](#whats-new-since-v020)
- [Changes in behaviour](#changes-in-behaviour)
- [Known issue (v0.3.0 only; fixed in v0.3.1)](#known-issue-v030-only-fixed-in-v031)
- [Caveats](#caveats)

</details>

**Release 3, first public cut: install it, gate pull requests, and hand over signed warranties.**
Tag `v0.3.0` · Decisions [`VD-r3-warranty-first-s59ktv`](../../decisions/VD-r3-warranty-first-s59ktv.md)
and [`VD-vertical-mvp-first-ai3dhn`](../../decisions/VD-vertical-mvp-first-ai3dhn.md) · Scope in
[`plans/RELEASE-PLAN.md`](../../plans/RELEASE-PLAN.md).

**Status:** R3 slice 1 accepted by the owner 2026-11-20. MVP steps 1 to 4 built 2026-11-20, each with
its spec and code reviewed by a non-author (Law 11 budget). Published by the owner's decision of
2026-11-20.

## v0.4.0 (2027-01-01): off-limits paths, and promises from a ticket or a sentence

You no longer need a spec tool to start, and you can say once what no agent may touch.

### New

- **Promises from a ticket your agent reads** ([P21](../p21/README.md)). Your coding agent reads a ticket, in Jira
  or any tracker it is connected to, and drafts the promises. You run `proofbound promise --from <ticket>`, compare
  them with the ticket, change what is wrong and agree. Proofbound never contacts the tracker and needs no token.
- **A promise in plain words** ([P20](../p20/README.md)). `proofbound promise "<sentence>"` writes the promise,
  commits it before the code and starts the task.
- **Promises from Jira Cloud, word for word** ([P18](../p18/README.md)). `proofbound ticket import` copies a story's
  acceptance criteria exactly, and `ticket diff` shows later what changed in the ticket.
- **What the agent must not touch is asked every time** one of these makes promises. "None" is an answer, and it is
  kept in git with the promise.
- **Off-limits paths** ([P19](../p19/README.md)). List once, in `.proofbound/off-limits.paths`, the files no change
  may touch without a person's decision. Claude Code refuses an agent's edit to them, and any change to one, however
  it was made, waits for a reviewer.

[The ways to get promises in, compared](../../promises.md#where-promises-come-from).

### Upgrading from v0.3.2

- Run the install command again. Specs, reviews, keys and warranties you have stay as they are.
- **Upgrade everyone.** v0.3.2 ignores an off-limits list and says nothing about it. A pull-request check pinned to
  `@v0.3.2` needs the new tag too.
- `init` does not change an `AGENTS.md` block it wrote earlier, so your agent won't know the ticket steps until you
  add them: [how](../p21/README.md#set-it-up).
- If git ignores a file these features need, the command names the line to add to `.gitignore`.

### Not proven yet

- No live agent has read a real ticket through MCP, and the Jira import has never run against a live Jira site. Both
  were tested with a script playing the agent and a stand-in Jira.
- With `--from`, Proofbound cannot tell whether the agent's words match the ticket. The screen says so; compare them.
- The native Windows build still cannot sign a review or a warranty. Use WSL.

## v0.3.2 (2026-11-23): a UI for compliance, reviewers, spec owners and agents; unclaimed code fails the check; agents get the claim added for them; line-level scope, signed waivers, and release evidence in a browser

### Added before launch (2026-12-15): documentation for EU software laws

- **The regulatory dossier** ([P17](../p17/README.md)). `proofbound dossier build <base>` writes one
  signed folder for a range of commits: its checks under the points of technical documentation that the
  EU Cyber Resilience Act (Annex VII) and AI Act (Annex IV, Art. 17(1)) list, every point you must
  supply yourself, and every open exception. `proofbound dossier verify <folder> --repo <clone>` checks
  it with no account or database. It needs the full setup, with a declared key that reviewed none of the
  range's changes. It does not say that any legal requirement is met; which check belongs to which point
  is the maintainer's reading of the laws on 2026-12-15. Its answers to the checks and its exceptions are
  the signer's statement: a declared person can still make a false one there.
- The Audit room and the audit transcript name the Cyber Resilience Act beside the other four
  frameworks, and C13 counts a change that a behavior lock accepted apart from those a person reviewed.
- **A claim that failed in production is no longer VALID in a bundle.** `warranty bundle` and the Audit
  room now give `proofbound check`'s answer: the claim is BLOCKED `not kept in production`, with no
  warranty file, and the bundle exits 3. A commit that its review had fixed forward is blocked with it.
- **A fix for a production failure is reviewed as that commit alone.** `review draft` used to widen it to
  the whole change, and such a review could never be warranted.
- v0.3.2 was published more than once before launch. A copy installed before this change
  calls a dossier INVALID when it lists a claim as failed in production: run the installer again.

### Added before launch (2026-12-14): useful to one person, with no setup

Three checks for one person in any git repository, before committing. They need no spec, `init`, keys
or database, and nothing leaves your machine. They also work in a Spec Kit or OpenSpec repository.
None of them is evidence, a review or a warranty.

- **Quick Task and Scope Report** ([P14](../p14/README.md)). `proofbound task start "<what>" --allow
  '<pattern>'` names the paths an agent may change; `proofbound task check` lists every line changed
  outside them, committed or not, including untracked files.
- **Test Notice** ([P15](../p15/README.md)). `proofbound task check --tests '<command>'` undoes each
  part of the change in a throwaway copy, runs your tests, and lists the parts no test notices. A part
  a test does notice can still hide a bug.
- **Solo Lock** ([P16](../p16/README.md)). `proofbound lock add` records the exact output of commands
  you name; `proofbound lock check` later says held (unverified), changed, tests edited or too weak to
  tell. A solo lock counts toward a warranty only after a verifier who did not make it seals it.

### Added before launch (2026-12-07 to 2026-12-10): agent work that people do not have to re-read

Six additions for teams whose agents write more changes than people can read. Each one is off or only
informative until a person turns it on in a committed file. A person's verdict always governs, and
each has its own page and a demo you can run. Every demo runs on OpenSpec as well as Spec Kit: put
`PROOFBOUND_DEMO_KIT=openspec` before its command (Spec Kit is the default).

- **Living promises** ([P8](../p8/README.md)). A proven promise now says when the code its proof
  covered has changed since, and which commits changed it: `proofbound report promises`. It is a
  report and gates nothing.
- **The earned review fast lane** ([P9](../p9/README.md)). After an agent's last few changes were
  reviewed by a person and kept, a small change of that agent's may be reviewed by a verifier. The
  change must stay inside its area and be fully caught by its own tests. The verifier is a model of
  another family, holding its own `fl-` key in a CI job. The Review bench lists every such review, a
  person can override it, and the warranty names the review's kind. Turned on by
  `.proofbound/fast-lane.json`.
- **The precedent ledger** ([P10](../p10/README.md)). Every answer a person gave to a scope or
  untested-code question is shown again the next time the same question comes up. A person can turn
  one answer into a signed, expiring precedent for one file: `proofbound precedent set`.
- **Production truth** ([P11](../p11/README.md)). A deploy job records each deploy, failed deploy,
  rollback or incident as a signed record. A bad outcome makes the changes since the last good deploy
  suspects. A person who did not work on a change can attribute the outcome to it; its promises then
  read NOT KEPT (production), and `check` blocks it.
- **Model-change awareness** ([P12](../p12/README.md)). Agent commits declare their model in a signed
  `Model:` trailer. A new model of the same family is spot-checked until people have checked it. A
  model of another family, or a commit with no model, closes the agent's fast lane.
- **Runnable behavior locks** ([P13](../p13/README.md)). A person locks an area of code with frozen
  tests and recorded outputs. An agent's later rewrite of that area is accepted with no person in the
  loop when it keeps the behavior and the lock is strong enough to tell: `proofbound lock`. The lock
  runs your own tests on your own CI runner, and no model is called.

### Added 2026-11-23 to 2026-12-06

- **`proofbound ui`** opens the Audit room in your browser, served by the binary on `127.0.0.1` only.
  Run it in a repository, open the link it prints, and pick the range to audit (by default, everything
  since the last tag). It answers twelve controls, each with the commits behind its answer and the
  terminal command that gives the same answer:
  1. Every commit that claims a spec passed its readiness gate.
  2. No commit changed code without claiming a spec.
  3. Every passing claim carries a warranty that verifies.
  4. Promises that changed after they were verified are disclosed.
  5. Every commit in the range is accounted for.
  6. Changes to who may sign (declared keys, the sdd profile), to the check's workflow, or to an
     existing gate are listed for review.
  7. Each claimed spec existed before the code that claims it.
  8. No change was reviewed by its own author, agent or spec owner.
  9. Commits are signed by a key the repository declares (a disclosure).
  10. Each agent change stayed inside the area its spec declares (see line-level scope below).
  11. Each claimed change's tests fail when its code is undone (see tests that can fail below).
  12. Traced changes say which agent sessions wrote their lines, in records that verify.
- **Agent oversight.** The page shows who did the work: every agent (from the commit author or a
  `Co-Authored-By` line naming Claude, Copilot, Cursor, Codex and similar) and every person, with
  their commits, claims, code without a spec and open exceptions; who reviewed each change, and
  whether that reviewer was independent of its author, agent and spec owner (control 8); which
  commits are signed by a key the repository declares (control 9); and the Claude Code sessions in
  the period (times and counts, never content) with the commits made while each ran.
- **`proofbound keys git-sign`.** Run once in a repository and your declared Proofbound key signs your
  git commits, so the Audit room can prove who (or which agent) made each one instead of trusting the
  author name.
- **Fixed:** the sessions connector read no real Claude Code logs (their lines exceed 64 KiB) and did
  not count Claude Code's file edits; both work now.
- **Four more workspaces in the same `proofbound ui`:**
  - **Now** (developer): what needs a person, each with the exact command; which task each
    worktree's agent holds; commits since your last visit.
  - **Review bench** (reviewer): only the changes you may review (never your own, your agent's or
    your spec's); each promise beside the change; record an outcome per promise and **seal and sign
    the review in the browser**, writing and committing exactly what `proofbound review seal` writes.
    The whole review, with no terminal: **Run the tests** (in the background, with progress; they
    remove each piece of new code and show which pieces no test checks), decide each untested
    part, and see every added line marked *outside the area*, *not tested* or *no recorded agent
    edit*. On a wide screen the change, who wrote it and the spec sit beside the questions, each
    question says in plain words what its answers mean, and **Show in the code** jumps to a flagged
    part. Sealing runs the tests again. After sealing, the page shows the check result.
  - **Agent reviewer first** (may cost money; on by default since the change below, "The agent
    reviewer is on by default"): **Ask the agent reviewer** sends the promises, the
    spec, the change and the test results to an agent command you configure (by default Claude Code
    headless, with no tools and none of your settings). Its answer, its reasons and the lines it
    relies on sit beside each question; nothing is chosen for you, the preview lists where you
    differ, and the seal records the agent's answer and your differences in a signed
    `AGENT-<commit>.json`. It never counts as a review: `check` reads the same with or without it.
    Also `proofbound review agent <commit>`. A live run on the demo cost $0.08.
  - **Changes**: each spec change as one flow, from the agent's commits to reviews, the check and
    the warranty, with your one next step ("Review this", "Issue the warranty").
  - **Promise map** (spec owner): every promise with its state (proven, changed after proof, not
    kept, claimed but not reviewed, not claimed) and any reviewer's finding that the words are unclear.
  - **Agent surface**: every page as JSON, and `/agent/next` gives a coding agent its task's
    promises, what blocks it, whether it may act, and the next command. Agents read with the token in
    `.proofbound/ui.json`; only people act.
- **Issue the warranty from the Audit room.** When every change of the period is warranted, one
  click previews and then writes the bundle into `docs/warranties/<head>/` and commits it. A partial
  release is refused, and a reviewer of a change cannot issue its warranty.
- **Check a warranty with nothing installed.** The release carries `proofbound-verify.html`: open
  it in a browser, type the vendor's key fingerprint (got by another channel, never from the bundle),
  choose the warranty files. It runs Proofbound's own verification code in the page, offline, and
  answers SIGNATURE ONLY or INVALID; `warranty verify --repo` remains the full check.
- **Time rail.** Pick any commit of the period and the Audit room shows the audit exactly as it
  stood then, computed from a checkout of that commit with its own record (nothing later can leak
  in), and lists which controls and exceptions differ from now.
- **Proof in your browser.** Every signed outcome, countersignature and reviewer signature the page
  shows is verified again by your browser itself (Ed25519), so you do not have to take the server's
  word for it.
- **Close exceptions without a terminal.** For each exception, choose accepted risk, fixed in a later
  commit, or reverted, and give a reason. The page shows the exact record first; "Sign and record"
  signs it with your own key on your machine and commits it under `.proofbound/outcomes/`. Only a key
  declared before the range began can sign for it, and nobody can close an exception on their own
  commit.
- **Countersign the transcript.** Download the audit as JSON, print it or save it as PDF, and sign it
  as the auditor: the attestation is committed under `.proofbound/attestations/`.
- **Safe by construction:** the link the command prints is the only way in (a strict cookie, never
  written into the page); other web pages cannot read or act, and another local program cannot
  without that link; the server holds the ledger only for the seconds it takes to answer, and a
  second request while one runs is told the ledger is busy.
- **Decision and contract:** [`VD-audit-room-ui-q2v6x3`](../../decisions/VD-audit-room-ui-q2v6x3.md),
  [U1 spec](../../plans/ui-u1-audit-room-spec.md) (CLI-INV-37..41), reviewed by a non-author twice
  (spec and code; every HIGH and MED finding fixed).
- **Line-level scope.** A spec folder may list the files its change may touch in a `scope.paths`
  file (paths and patterns such as `src/cart/` or `src/**/*_test.go`, read from the commit's parent so
  a commit cannot widen its own area). `proofbound review draft` lists every line range a claiming
  commit changed outside that area; `review seal` (and the Review bench) refuses until the reviewer
  accepts each with a reason or rejects it, keeps the decisions in a signed record, and a rejection
  makes the review NEEDS_WORK. Control 10 flags anything no independent reviewer accepted, an invalid
  area, and an area an agent changed. A spec without `scope.paths` is counted, not flagged. Spec:
  [change-area-spec.md](../../plans/change-area-spec.md).
- **Signed exception waivers.** For the rare commit that must change code without a spec (a hotfix,
  vendored code), `proofbound waiver sign <id> --path <pattern> --reason <text> --expires <date>`
  writes a signed waiver that lasts at most 90 days. A commit is WAIVED only when the waiver was
  committed before it, is signed by a key declared at the start of the range, by someone who is not
  the commit's author, co-author or signer, and has not expired. `proofbound check` lists it ("1 commit
  waived") and still passes; the release bundle, its badge and the Audit room show it; the commit hook
  lets it through. **Optional:** commit `.proofbound/waivers/policy.json` with
  `{"schema":"proofbound.waiver-policy.v1","require_signed_commits":true}` and waivers cover only
  commits signed by a declared key (`proofbound keys git-sign`), since a git author name is
  self-declared. Specs: [signed-waiver-spec.md](../../plans/signed-waiver-spec.md),
  [waiver-signed-commits-spec.md](../../plans/waiver-signed-commits-spec.md).
- **Release evidence in a browser, no clone.** `proofbound ui --bundle <folder>` opens the folder
  `proofbound warranty bundle` wrote as a read-only page, anywhere, with no repository or database.
  Each warranty shows its promises, verdicts, reviews and reviewers from the signed file, labelled
  with how far it was checked: SIGNATURE ONLY without a clone, VALID / UNREVIEWED / INVALID with
  `--repo <clone>`, MISSING or ALTERED when it disagrees with the (unsigned) index; `--trust-key`
  pins the exporter's key, and the browser re-verifies each signature. Spec:
  [ui-bundle-spec.md](../../plans/ui-bundle-spec.md).
- **Write-time perimeter for Claude Code.** `proofbound init` now writes `.claude/settings.json` (only
  when there is none) with a PreToolUse hook: while a task is active, an agent's Edit, Write,
  MultiEdit or NotebookEdit of a file outside the spec's committed `scope.paths` is refused before it
  happens, and the agent is told why and what to do. It is early feedback, not the guarantee: the
  agent controls its own machine (a shell command, or removing the hook, gets past it), so control
  C10 still judges every committed line. The settings file needs no claim to commit, and C6 lists
  every change to it. In an existing repository, run `proofbound init` again, or add the hook to your
  own `.claude/settings.json` (init prints how). While a task is active, the hook also refuses an
  agent's edit of the files that hold its own guard: `.claude/settings.json`,
  `.claude/settings.local.json` and `.proofbound/task` (any letter case, through any link). Spec:
  [hook-guard-spec.md](../../plans/hook-guard-spec.md).
- **Tests that can fail.** Commit `.proofbound/tests.json` with your test command and test folders,
  and `review draft` undoes each hunk of code a claiming commit changed, one at a time and then all
  at once, runs your tests in a temporary worktree, and prints whether they noticed ("tests did NOT
  catch undoing src/export.sh lines 1-2"). `review seal` runs them again and needs a signed decision
  (accept with a reason, or reject) for every hunk the tests did not catch; a reject, an uncaught
  whole change or a failing test run makes the review NEEDS_WORK. The signed `TESTS-` record feeds
  control C11 in the Audit room, which runs nothing itself. The declaration is read from the
  commit's parent, so a commit cannot weaken its own tests. It is opt-in, never runs in CI, and runs
  the commit's own code, so use it where you would run that commit's tests anyway. Undoing a hunk is
  not full mutation testing: a test can notice a removed hunk and still miss a subtle bug in it. Run
  `proofbound init` again in an existing repository so `.gitignore` stops hiding `.proofbound/tests.json`.
- **Session-to-line provenance.** `proofbound init` adds a second Claude Code hook (`PostToolUse`)
  that logs a hash of every line an agent's Edit, Write or MultiEdit adds (never the content), in the
  repository's git folder, so agents in worktrees are seen too. `review draft` then matches every line
  the commit adds: written by which session, with **no recorded agent edit** (a shell command, a
  person, a formatter, or an agent whose hook was not running), or too common to count (`}`,
  repeated lines). `review seal` matches again and writes a signed `PROV-` record, and control C12 in
  the Audit room discloses it; the counts never block. It is the reviewer's signed statement of what
  the logs on the agent's machine showed, not proof against a hostile agent, which could write to its
  own log. In a repository set up with an earlier v0.3.2, run `proofbound init` again: it prints the
  exact hook to add to your `.claude/settings.json`.
- **Review outcomes by agent.** `proofbound report agents <base>` (and a new section of the Audit
  room) shows, per coding agent, how its changes fared when someone checked them: ACCEPTABLE,
  NEEDS_WORK, reviewed but not independent, or not reviewed; the hunks outside the spec's area and the
  parts no test caught, with how each was decided; the lines a recorded session wrote and the lines
  no recorded agent edit wrote; and the open exceptions. It also lists the sessions in the provenance
  records. The counts come only from signed records the controls C10, C11 and C12 trust, never from
  what an agent says. They are counts, not a score, and the output says what they do not mean.
  `--json` gives the same for a script or an agent.
- **What each control maps to.** Every Audit room control names the criteria it gives evidence
  toward in SOC 2 (CC5.1, CC6.1, CC8.1), ISO/IEC 27001:2022 Annex A (for example A.8.32 change
  management, A.5.3 segregation of duties), NIST SSDF v1.1 (PS.1, PS.2 partial, PS.3, PW.7, PO.3) and,
  for providers of high-risk AI systems, the EU AI Act (Art. 17(1)(a)–(d) and (k), Art. 11 with
  Annex IV). Each entry has a one-line reason, on the card and in the transcript (`maps_to`); the
  whole mapping, with versions and caveats, is in
  [FRAMEWORK-MAP.md](../../compliance/FRAMEWORK-MAP.md). It is worded "maps to", meaning evidence
  toward a criterion, never compliance: whether a criterion is met is the auditor's judgment. EU AI
  Act Art. 12 and Art. 14 are deliberately not mapped, and the page says why.
- **Not yet:** anything an agent did outside the repository, which the Audit room says on the page it
  cannot see.

- **Stricter pull-request check (behaviour change).** `proofbound check` now lists every commit that
  claims no spec but changes code as `UNCOVERED`, and the pull request is **NOT WARRANTED**. Before,
  such commits were ignored, so one reviewed commit plus an unclaimed code commit read WARRANTED.
  Commits that only touch specs, `gates/`, `.proofbound/`, `docs/`, Markdown, `.gitignore` or the
  Proofbound workflow still need no claim. **Some pull requests that passed on v0.3.1 will fail.**
  Make the check a required status check, or a red check can still be merged.
- **A coding agent's instructions count as code (behaviour change, 2026-11-27).** `CLAUDE.md`,
  `CLAUDE.local.md`, `AGENTS.md` and `GEMINI.md` in any folder, anything in a `.claude/` or `.cursor/`
  folder (except the root `.claude/settings.json`), `.cursorrules` and Copilot's instruction files
  now need a claim or a waiver like code; only the setup commit that first adds
  `.proofbound/sdd-profile.json` is exempt. While a task is active, the agent hook also refuses an
  agent's edit of `.proofbound/`, `gates/` or the Proofbound workflow, whatever the area says. Put
  `.proofbound/keys/` and the workflow behind CODEOWNERS: `check` still lets them change unclaimed.
- **`proofbound task start <change>`.** Run it once before writing code for a change: every commit
  that changes code then ends with `Intent: sdd:<change>` without anyone typing it. `proofbound task`
  shows the active task, `proofbound task stop` clears it. The change's spec folder must exist first.
- **New hooks from `init`.** `prepare-commit-msg` adds the claim; `commit-msg` refuses a code commit
  with no claim, a mistyped claim, or a claim outside the message's final trailer block (put it on the last line, after a blank line). `PROOFBOUND_NO_INTENT=1`
  is retired: housekeeping commits need no claim, and code commits cannot opt out.
- **Action needed for repositories set up before v0.3.2:** `init` never replaces an existing hook, so
  remove `.git/hooks/commit-msg` and run `proofbound init openspec` (or `speckit`) again to get both
  new hooks. The old hook still works, but keeps the retired opt-out.
- **`init` now stops ignoring `.proofbound/waivers/`.** Run `proofbound init` again in an existing
  repository to add the line, or commit a waiver with `git add -f`.
- **Fixed:** the reviewer agent `init` writes has valid YAML front matter (it was rejected by VS Code
  and strict parsers). `install.sh` now warns when an older `proofbound` earlier on PATH would run
  instead of the new one. The quickstart points to a from-scratch path for an empty folder.
- **Fixed:** after a reviewed branch was abandoned and the work redone on a new branch, `warranty
  export` and `warranty bundle` for the redo failed on the same machine ("… is not committed at
  HEAD"), because the warranty cited the abandoned branch's review. A warranty now cites only the
  reviews committed at HEAD. Fresh clones, and so the GitHub Action, were never affected.
- **Fixed:** a review that met every promise but rejected something else (a line outside the area, or
  a part no test caught) sealed NEEDS_WORK, yet the pull-request check read WARRANTED and the bundle
  issued a VALID warranty. A NEEDS_WORK review now blocks the commit, no warranty is issued, and a
  warranty issued before the fix that cites one verifies INVALID. Existing ledgers are migrated on
  first use. Found by the first live agent run. Spec:
  [needs-work-blocks-spec.md](../../plans/needs-work-blocks-spec.md).
- **Fixed:** a `proofbound` stopped during its very first start no longer breaks every later run; the next start finishes it (a database that never held events), and a database written by another PostgreSQL version is refused instead of wiped. Spec: [first-start-crash-spec.md](../../plans/first-start-crash-spec.md).
- **The local UI says why, and what to do next (2026-11-29).** On the Changes page and on each Audit
  room exception, a blocked change says **why it's blocked** in plain words, one line per cause ("Promise
  O-FR-001 not kept (reviewed by ana)."), with the line of code when the cause is a line; the gate's raw
  reason stays under Details. Each change gets one next step, the same on every person's page, with
  its command ("Fix it in a new commit claiming this spec; …", `proofbound task start <change>`).
  Commits, reviews, specs and controls link to where they are explained or done. The Audit room prints
  (or saves as PDF), downloads `controls.csv` and `exceptions.csv`, and an evidence pack: a zip of the
  transcript, the CSVs and the signed records the audit read, as committed at the range's head, never a
  private key. A commit already reviewed opens read-only in the Review bench, built from the records
  committed at HEAD. Spec: [ui-functional-spec.md](../../plans/ui-functional-spec.md) (CLI-INV-86..94).
- **With Claude Code, an agent learns which change to start at its first code edit (2026-11-30).** In
  a repository set up with `init`, an agent's Edit or Write of code before `proofbound task start` is
  refused, and the reason names the change to start (or, with several, lists them and says to ask the
  person); specs, docs, review drafts and ignored files stay open. The hook settings
  (`.claude/settings.json`, `.claude/settings.local.json`) and `.proofbound/task` are refused to an
  agent's file tools with or without a task: a person edits them in an editor, and the task file is
  written by `task start`. The `commit-msg` refusal names the change the same way. This is early
  feedback (a shell command gets past it); the pull-request check stays the only enforced boundary.
  Spec: [agent-native-intent-spec.md](../../plans/agent-native-intent-spec.md) (CLI-INV-99, 100).
- **New demo: [the agent goes off-script](DEMO-AGENT.md).** By hand, about 15 minutes: an agent's
  change edits a file outside its spec's area and ships a test that cannot fail; the line is named,
  the reviewer's finding is signed, and nothing is warranted until the redo.
- **New demo: [a real agent, live](DEMO-AGENT-LIVE.md).** Claude Code on your own account: the hooks
  refuse its out-of-area edit and its attempt to remove them; a person's hand edit is named by C10,
  C11 and C12; NEEDS_WORK blocks the pull request though every promise is met.
- **The UI is fast, and the Review bench reviews a change, not each task commit** (v0.3.2,
  [spec](../../plans/ui-speed-bench-change-spec.md), CLI-INV-101..103). A page used to take 4-8 s: each
  click synced and started the embedded PostgreSQL up to three times. Now a click opens it at most once,
  and a click on an unchanged repository is served from the last result (about 0.2 s on the demo
  repository); a new commit, review, key, draft or session log makes the next click recompute, and no
  result is older than 5 minutes. The `check` gate never reads this cache. A change built in several
  commits (Spec Kit tasks T001…T006) is listed once in the bench, as its latest commit: "Reviews the
  whole change: also covers …". Its review judges every promise against the whole change and covers
  the earlier commits; one is listed alone when you may not review the change as a whole, or when such
  a review would be refused. Each Spec Kit promise card links to the lines that name its key
  (`FR-003`), outside Markdown and the spec folder. Lock files such as `package-lock.json` show as
  one summary line.
- **A pull request can claim only the promises it delivers** (v0.3.2,
  [Promises](../../promises.md), [spec](../../plans/promise-unit-spec.md), SDD-INV-73..76,
  CLI-INV-106..107). A promise (an id and one statement, such as `FR-001`) is now what a change claims
  and what a review judges, whatever spec tool wrote it
  ([VD-promise-unit-of-claim-68jqbw](../../decisions/VD-promise-unit-of-claim-68jqbw.md)).
  `proofbound task start <change> --promises FR-001,FR-002 --as us1` writes the list to
  `promises/us1.txt` in the spec's folder and claims `sdd:<change>--us1`; its review decides whether the code keeps
  those promises only (whether every promise is clear enough to check is still asked of the whole spec), and the spec's others stay open on the **Promises** page, marked by the slice that
  proved each one. Before, a review was asked every promise of the spec, so a story-sized pull request
  could never honestly pass.
- **Fixed:** Spec Kit promises are read whole and strictly. A labelled id (`- **FR-020 (R1)**: …`) was
  skipped without a word, and a wrapped promise was cut at its first line. Now both are read (the label
  stays in the statement), and a line that looks like a promise but can't be read is named:
  `proofbound task start` refuses with its line number. Upgrading: a spec with a promise-shaped
  line Proofbound can't read (for example an indented `  - **FR-005**`, ignored before) now stops its
  claims from binding until the line is fixed; a wrapped or labelled promise gets its full statement,
  so a promise proven before reads CHANGED AFTER PROOF and drift reads STALE until it is reviewed again;
  and a spec folder or change whose name contains `--` is refused (`name-reserved`), because `--` now
  names a slice. A warranty sealed earlier on a spec with such
  lines no longer verifies, because its promises now read differently.
- **Fixed before launch, found running the walkthrough on a real project** (v0.3.2,
  [spec](../../plans/r2-restart-fixes-spec.md),
  [VD-bundle-keys-at-base-du6uja](../../decisions/VD-bundle-keys-at-base-du6uja.md), CLI-INV-121..124):
  the Review bench's "Read these first", folds and the agent's line notes were drawn only on an
  already-reviewed commit's page, never where a review is made; they now are. `init` left
  `.proofbound/acceptance.json` ignored, so `git add` refused it; `init` and `keys init` now add the
  `.gitignore` line. A release bundle whose range includes the commit that declared a reviewer's key
  still doesn't count that key (a bundle can't tell one pull request from the next), and now prints
  which commit to bundle from. The bundle names the spec owner who accepted each warranty
  (`accepted_by=` on its line, in `index.json` and in VERIFY.md).
  The Acceptance page no longer says the technical review is "still needed" once a reviewer has
  signed every promise Kept, and in a project that declares no tests it says so, instead of a test
  result "not recorded yet" that no review would record (CLI-INV-124).
- **Business acceptance: the spec owner signs off** (v0.3.2,
  [spec](../../plans/business-acceptance-spec.md),
  [VD-business-acceptance-signoff-z4n8rr](../../decisions/VD-business-acceptance-signoff-z4n8rr.md),
  CLI-INV-116..120). A spec owner who doesn't read code accepts a change on an **Acceptance** page with
  no diff (the reviewer's signed decision, the tests that name each promise, the agent's note), per
  promise: Accepted, Not what I meant, or Can't tell. Turn it on per spec in
  `.proofbound/acceptance.json` (`off` by default, `optional`, `required`). With `required`, `check`
  and `warranty export` block the change until its owner accepts it, and the warranty cites the signed
  acceptance (`warranty verify` prints `accepted_by=`). The setting and owners are read at the pull
  request's base, so a commit in it cannot lower them. Upgrading: a warranty citing an acceptance does
  not verify on a binary older than v0.3.2.
- **The Review bench sorts a change by what vouches for it** (v0.3.2,
  [spec](../../plans/review-triage-spec.md), CLI-INV-112..115). The full code stays on the page, in
  git's order; on top of it, "Read these first" lists the parts no test caught, files outside the
  spec's area, test files, agent instructions and edits to the spec itself, each with a jump to the
  code. When the tests ran reliably, code they caught is folded in place ("Caught by the tests", one
  click to open), and the page says what caught means: removing it made the test command fail, not
  that a test checks the promise. Each promise lists the test lines that name it, the agent
  reviewer's findings sit on the lines they cite, and a change over 400 lines of code says so.
- **A spec's clarity is asked once** (v0.3.2, [spec](../../plans/clarity-carry-forward-spec.md),
  CLI-INV-111). Each review asked "Are the words clear enough to verify?" for every promise of the
  spec, on every pull request (35 questions for a pull request claiming 2 promises). Now a review
  skips them when the spec, unchanged, already has a signed Verifiable review that `check` counts for
  this commit (by a reviewer independent of it and of every commit a whole-change review covers), and
  says so: "Clarity of … already reviewed (…); not asked again." Edit the spec and it is asked again.
- **The agent reviewer is on by default** (v0.3.2,
  [VD-agent-reviewer-on-by-default-d6238a](../../decisions/VD-agent-reviewer-on-by-default-d6238a.md),
  CLI-INV-80 amended). **Ask the agent reviewer** is on the Review bench with no setup and runs only
  when you click it (it sends the change to Claude Code, which sends it to Anthropic, and costs at
  most $1.00 a run by default); the bench says why when it can't run (Claude Code not installed) and
  how to turn it off: `{"enabled": false}` in `.proofbound/agent-review.json`, committed by a person,
  or `proofbound ui --no-agent-review`. The setting that applies is the version a person last committed:
  one written, changed or deleted by an agent's commit is ignored (the page says so) instead of
  refusing, so an agent can neither change what runs nor turn it on or off.
  `--agent-review` is no longer needed and still accepted. Upgrading: a project that must not send
  code to a model provider commits the off switch.
- **Fixed:** three rough edges found walking a real pull request (v0.3.2,
  [spec](../../plans/r2-walkthrough-fixes-spec.md), CLI-INV-108..110). Given a branch name,
  `review draft` and `warranty export` now use the branch's last commit that claims a change, and say
  which, instead of stopping on a last commit that only ticks `tasks.md` or adds notes. A repository
  with no `origin/HEAD` (made with `git init` and `git remote add`) now takes `origin/main`, else
  `origin/master`, as its default branch, so a review of a whole change no longer asks for `--base`.
  `proofbound ui` on a branch now starts its period where the branch left the default branch, so the
  Review bench lists a pull request's commits as one review of the whole change, as `review draft`
  does; on the default branch it still starts at the last tag. Your first warranty now says to stop a
  task only after your own code review's fixes are committed.
- **Fixed:** `init` no longer writes through a linked `AGENTS.md` (v0.3.2,
  [spec](../../plans/init-linked-agents-spec.md), CLI-INV-104..105). Where `AGENTS.md` links to
  `CLAUDE.md`, the agent section used to land in `CLAUDE.md` unseen; now `init` leaves the link and
  the file alone and prints the section for you to paste. When `.claude/settings.json` already exists,
  its message now says to add each hook to the existing array of the same name, because a second
  `"PreToolUse"` key silently replaces the project's own hooks. The [quick start](../../quickstart.md)
  now says to set up on `main` with nothing unmerged, to finish what `init` printed before committing,
  and what a person working alone can and can't do about review.

## v0.3.1 (patch, 2026-11-20): the pull-request check works in CI

- **Fixed:** the GitHub Action failed on every reviewed commit with `v2 verdict evidence … is
  dangling`. `review seal` now cites the reviewed commit by its SHA (`evidence_refs:
  ["git:commit.recorded:<sha>"]`), which every machine resolves, instead of an event id that existed
  only in the reviewer's local database (`DEF-VERDICT-EVIDENCE-PORTABILITY-001`, spec
  [`mvp-evidence-portability`](../../plans/mvp-evidence-portability-spec.md)).
- **Action needed:** verdicts sealed with v0.3.0 still work locally but still fail in CI. Seal them
  again with v0.3.1: remove that commit's `docs/verification/verdicts/OV-<commit12>-*` and
  `RR-<commit12>-*` files (with any `.sig`) and `gates/ready-<commit12>.yaml`, run `proofbound sync
  all`, then `proofbound review draft <commit>` and `review seal`. Verified on the first live Action
  run: after a re-seal the pull-request check reports WARRANTED in CI. A draft written by
  v0.3.0 is refused; run `review draft` again.
- **Upgrade together:** v0.3.0 cannot read a verdict sealed by v0.3.1. The Action installs the
  latest release unless its `version` input is pinned; reviewers should upgrade too.

## Install

```bash
curl -fsSL https://raw.githubusercontent.com/kamisrini/proofbound/main/install.sh | sh
proofbound version
```

Linux and macOS (amd64, arm64); Windows users download `proofbound_windows_amd64.tar.gz`. The script
checks that `SHA256SUMS` is signed by the Proofbound release key, then checks the archive against it,
and never uses `sudo`. Quickstart:
[`docs/releases/mvp/QUICKSTART.md`](../mvp/QUICKSTART.md).

## What's new since v0.2.0

| What | Command | Where |
|---|---|---|
| Portable signed warranty: a file anyone can verify against a clone, no database | `keys init`, `warranty export`, `warranty verify` | [R3 demo](DEMO.md) |
| Reviewer proof: VALID only when each named reviewer's own declared key signed (at seal, or by cosigning) | `review seal` (signs), `warranty cosign`; verify exit 3 = UNREVIEWED | [`mvp-3` spec](../../plans/mvp-3-reviewer-signed-spec.md) |
| Release archives and a checksum-verified installer | `install.sh`, `proofbound version` | [`mvp-1` spec](../../plans/mvp-1-install-spec.md) |
| Pull-request check and GitHub Action; `init` writes the workflow | `proofbound check <base>`, `uses: kamisrini/proofbound@main` | [`mvp-2` spec](../../plans/mvp-2-pr-check-spec.md) |
| Release bundle: signed files, a verification page, an index and a badge | `proofbound warranty bundle <base>` | [`mvp-4` spec](../../plans/mvp-4-shareable-proof-spec.md) |

## Changes in behaviour

- **`proofbound report week` works on Spec Kit and OpenSpec projects** (v0.3.2, [spec](../../plans/report-week-spec.md), P-INV-36): it no longer fails with `invalid or missing review field` when the week holds a sealed review (a `proofbound.obligation-verdict.v2` verdict); a NEEDS_WORK review, the commits after it and the next review are listed under `red_verdict_chains`, and reports on v1 reviews are unchanged.
- **A NEEDS_WORK change is fixed forward** (v0.3.2, [`VD-needs-work-fix-forward-kkb4sf`](../../decisions/VD-needs-work-fix-forward-kkb4sf.md),
  [spec](../../plans/fix-forward-spec.md), CLI-INV-95..97, W-INV-14). The author fixes a rejected commit
  in a new commit that claims the same spec. When an earlier commit of that change did not pass, `review
  draft <fix> [--base <ref>]` (and the Review bench) makes the review one of the **whole change**: it
  judges `git diff --no-renames <base> <fix>` over every path the change touched, so a rejected line
  still in the code is flagged again however it got there; promises dropped since the earlier commit are
  listed for the reviewer to accept. Seal also writes a signed `FIXFWD-<commit>.json`. When that review
  passes, `check` counts the earlier commits **FIXED FORWARD** (`WARRANTED (2 of 2 claiming commits
  verified, 1 fixed forward)`), the Audit room closes their exceptions as fixed forward, and the bundle
  lists them by the fix's warranty. Their rejected records stay committed, unchanged. The base defaults
  to the merge base with origin/HEAD; with none, or when an earlier commit of the change that did not
  pass is before the base, `review draft` refuses and asks for `--base`.
  Warranties that cite a review's `AREA-`, `TESTS-`, `PROV-` or `FIXFWD-` records are
  `proofbound.warranty.v2` (v1 warranties verify as before; v0.3.1 and earlier read v2 as unknown), and
  `warranty verify --repo` checks every cited record against the clone. Fixing forward is refused when another change edited the same files in between (then review
  each commit on its own, or base the review after that change). A change with one commit is
  reviewed exactly as before.
- **`proofbound check` counts only signed, independent reviews by keys declared at the base**
  (v0.3.2, [`VD-warranted-needs-signed-reviews-m2oz8o`](../../decisions/VD-warranted-needs-signed-reviews-m2oz8o.md),
  CLI-INV-98). After the gate passes, each review it counted must be committed at HEAD byte for byte,
  carry a `.sig` that verifies, and be signed by the reviewer's key declared with the same public key
  at the pull request's base and at HEAD; the reviewer must not be the change's author, a co-author,
  an agent named on it, its verified signer or the spec's owner. A review record about the commit
  deleted or reverted inside the pull request also blocks it. Otherwise the commit is **BLOCKED**
  with the reason and the fix (`review not signed`, `review key not declared at the base`, …).
  - Declare and merge a reviewer's key (`proofbound keys init --name <reviewer>`) **before** the pull
    request whose reviews it signs: a key added or changed inside a pull request never counts.
  - `review seal` reads the reviewer's key from HEAD, not the working tree. With none it still writes
    the review, and says `unsigned: this review will not count in check until it is signed by a key
    declared before the pull request`. Unsigned reviews sealed earlier stop counting until sealed again.
  - `warranty export` refuses what `check` would block, with the same reason. `warranty cosign` stays,
    as an extra signature on a warranty that is already exportable, and `warranty verify` still accepts
    cosignatures on warranties issued earlier; a cosignature no longer makes a commit reviewed.
  - `gates canary` / `gates enforce` are the raw gate and now say so in one more line,
    "gate only; `proofbound check` also requires signed, independent reviews".
  - `check` reads the range's whole history, merges included, so a review deleted, rewritten or
    reverted inside the pull request blocks it; history erased by a force-push is out of its reach,
    so branch protection (no force-push to the protected branch) is assumed.
  - `warranty export <commit> [--base <rev>]` judges the reviews against the pull request's base: by
    default the merge-base with origin/HEAD, or, once merged, the base of the merge commit that
    brought the commit in (its parent for a squash, rebase or fast-forward). This guards an honest
    exporter; a recipient relies on `warranty verify` and the pull-request check.
  - A git author or co-author name is a claim, not a proof: it is compared by key name, and by key only
    when that name has a declared key. Give every writer and reviewer their own key.
  - Proofbound's own repository declares no reviewer keys and its historical verdicts are unsigned, so
    `proofbound check <old base>` on it reads those claims as BLOCKED; its own gate (`make check`) does
    not run tenant `check`.
- `warranty verify` now returns **UNREVIEWED (exit 3)** for a warranty whose reviewer has not signed;
  warranties made before reviewer signatures existed verify UNREVIEWED until the reviewer cosigns
  (verification only: since v0.3.2 `check` and `export` need reviews signed at seal).
- Reviewer and owner names are compared by key name: `Alice` and `alice` are one person.
- `proofbound check` lists a mistyped claim (for example `intent: SDD:x`) as UNBOUND instead of ignoring it.

## Known issue (v0.3.0 only; fixed in v0.3.1)

- **The GitHub Action fails on reviewed commits in CI.** A sealed verdict cites its evidence by an
  event id that exists only in the reviewer's local database, so `proofbound sync all` on a fresh CI
  runner stops with `v2 verdict evidence … is dangling` (`DEF-VERDICT-EVIDENCE-PORTABILITY-001`, found
  by the first live Action run, 2026-11-20). `proofbound check` and warranties work locally, and
  `warranty verify` is unaffected (it needs no database). Fixed in v0.3.1 (above).

## Caveats

- The repository is the trust anchor: anyone who can commit to it can declare a key. Clone from a
  source you trust and pin the exporter's fingerprint, obtained out of band.
- A reviewer signature proves the key declared for that name signed, not who holds it.
- A warranty is a signed record of what was checked, not a guarantee that the code is right. A warranty
  file keeps verifying after a later failure: `proofbound check` and a new `warranty bundle` block a
  claim that a signed record says failed in production, but a file handed over before that does not know.
- The embedded database downloads a PostgreSQL build from Maven Central on first use; its published
  signature did not verify when we checked (`DEF-P7-001`). Set `DATABASE_URL` to use your own.
- Release archives are listed in `SHA256SUMS`, which is signed with the Proofbound release key
  (`SHA256SUMS.sig`, fingerprint `SHA256:JJboh9f0sFMRXCiMbVxUSWuxRQT7+BKBtkSj9RU+33I`); `install.sh`
  checks the signature with `ssh-keygen` and installs nothing if it fails. The key comes from this
  repository, so the signature proves the release files were not swapped after signing, not that the
  repository is uncompromised. Releases before v0.3.2 are unsigned. To check a download by hand (for
  example on Windows): put `proofbound-release ssh-ed25519
  AAAAC3NzaC1lZDI1NTE5AAAAIFLIwnIq3YYymWK+4jjvFefgK356m/6mi+yI2A3gCj3U` in a file `signers`, then run
  `ssh-keygen -Y verify -f signers -I proofbound-release -n proofbound-release -s SHA256SUMS.sig < SHA256SUMS`
  (in PowerShell, wrap it: `cmd /c "ssh-keygen ... < SHA256SUMS"`). The installer, and so the GitHub
  Action, refuses an unsigned release such as v0.3.1 or earlier; set
  `PROOFBOUND_INSECURE_SKIP_SIGNATURE: "1"` in the job's `env` to install one anyway. Pin the action to
  a tag once you rely on it.
- Promises are kept in OpenSpec or GitHub Spec Kit format, whichever way they get in.

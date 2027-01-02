# Proofbound — Current State

> Durable resume state. Rewrite this file in place; do not create a second state file.

As of: 2027-01-01

## Resume — 2027-01-01

**Exact next action:** finish publishing v0.4.0 (below), then the owner tries one real ticket through a live agent and MCP (`docs/releases/p21/README.md`).

**v0.4.0, holding P18 to P21:** the owner chose a new release over replacing v0.3.2, and approved publishing it once
the full check passes (2027-01-01). Notes: `docs/releases/r3/RELEASE-NOTES.md`. v0.3.2 stays published as it was.
If `gh release view v0.4.0` finds nothing, it is not out yet: gate, push, `scripts/release-build.sh v0.4.0 <dir>`, tag, release.

**P21, promises from a ticket the agent reads: built** (`docs/plans/p21-promises-through-the-agent-spec.md` draft 3,
`VD-p21-agent-read-tickets-2027-01-01`, `CI-agent-read-tickets-qfdwa5`). The owner does not like the P18 import and expected
MCP. `proofbound promise --from <ticket>`; `bash docs/releases/p21/demo-from-ticket.sh` prints DEMO PASSED on both
formats. Spec round 1: 0 HIGH, 5 MED, answered; the second round was not used. Code
review (1 of 1): 0 HIGH, 4 MED, fixed with tests and reviewed by no one else; LOW are `DEF-P21-CODE-LOW-001`.
Every part of `make check` passed on `76ab8de`, run as separate parts, and so did the P18, P20 and P21 demos. The owner
said to push on 2027-01-01, after a docs clean-up; the ways to get promises in are compared in `docs/promises.md`. The P18 import stays as the second way.

**P20, a promise in plain words: built, code review used (1 of 1)** (spec draft 4, `docs/plans/p20-plain-promise-spec.md`,
`VD-p20-plain-promise-2027-01-01`, `CI-plain-promise-pgnveq`). `proofbound promise`, `--add`, `--off-limits`; guide
`docs/releases/p20/README.md`; `bash docs/releases/p20/demo-promise.sh` prints DEMO PASSED on both formats. What the
agent must not touch is asked for every change, `ticket confirm` included, and may be none. The review
found 1 HIGH, 4 MED, 7 LOW (`docs/verification/verdicts/p20-code-review-517a00f.md`); the HIGH and MED are fixed with
tests, and no one but the author has reviewed those fixes. The LOW are `DEF-P20-CODE-LOW-001`. Every part
of `make check` passed on `f59f522`, run as separate parts, and so did both demos. The owner said to push on
2027-01-01, after a docs update.

**P18, promises from Jira: built.** The owner approved the spec on 2027-01-01. `proofbound init jira` and
`proofbound ticket import|confirm|diff|report|cover`; guide: `docs/releases/p18/README.md`. Try it:
`bash docs/releases/p18/demo-jira.sh` (DEMO PASSED on both formats; `--ask` lets you answer). Tested only against a
fake Jira, never a live site.
The user docs were updated on 2027-01-01. A real site needs an API token without scopes (the guide says why).
Docs reorganized the same day: `docs/README.md` is the one starting page, guides and FAQ are grouped by task.

**P18 code review: used (1 of 1, Law 11).** 1 HIGH, 6 MED, 7 LOW (`docs/verification/verdicts/p18-code-review-d5ab73b.md`).
The HIGH and MED are fixed with tests; no one but the author has reviewed those fixes. The LOW are
`DEF-P18-CODE-LOW-001`, with one case the M2 fix leaves: a list under a real lower heading "Out of scope" is still
read as criteria.

**P18, decided by the owner 2027-01-01:** criteria become promises as worded; a model suggests promises from
comments and a person answers each, or adds one by hand; an agent-made promise commit warns; the owner is the
product owner. The ticket trial ran on a simulated backlog; no requester of real work has reacted yet. Its text
and the pages made from it stay outside this public repository.

**Review dates moved 2027-01-01 (owner):** the three advisory rows in `docs/gates.md` now read 2027-03-31.
**Gate definitions renewed 2027-01-01 (owner):** the three `gates/intent-*.yaml` files, to 2027-03-31
(`CI-intent-gates-renew-br9rjd`). The full `make check` then passed on `fe158b8` (EXIT 0, 58 minutes) and
`main` was pushed there.

**Pushed 2027-01-01:** `main` to `9df114f`, at the owner's word, without a full gate: P18, its docs and the docs
reorganization. The full gate ran later that day, on `fe158b8`; see below.

**Open for the owner:** the Windows signing fixes, and whether the two architecture
pages join the public docs.

**P19, off-limits paths: built.** Two spec rounds and one code round used (Law 11). The code review found 0 HIGH,
6 MED, 7 LOW (`docs/verification/verdicts/p19-code-review-3b7a205.md`); the MEDs are fixed with tests, and no
one but the author has reviewed those fixes. The LOWs are `DEF-OFF-LIMITS-LOW-001`. Try it:
`bash docs/releases/p19/demo-off-limits.sh`. It is not in v0.3.2.

**Immediate blockers:** none. Never run a demo or cli tests while `make check` runs (port 55432).

**Pushed 2026-12-30:** `main` to `3d5173e`, after a full gate there (EXIT 0, 58 minutes with `TMPDIR` in memory).

**Decided 2026-12-30:**
- `VD-p18-jira-promises-2026-12-30` (`CI-jira-promises-ky5wc2`): Jira is a third source of promises. Draft 1
  spec, no review round used yet.
- `VD-p19-off-limits-paths-2026-12-30` (`CI-off-limits-paths-9k29tm`): an off-limits list joins `scope.paths`;
  both stay. Built, above.
- The spec owner keeps issuing warranties, as built.

**Found by a native Windows run of the published v0.3.2 (2026-12-29); nothing fixed yet:**
- `LoadKey` (`kernel/internal/warranty/keys.go`) and `keys git-sign` require mode 0600, which Windows never
  reports: no signed review or warranty on native Windows. With only that check changed in a throwaway
  build, the first-warranty walkthrough passed. P14, P15 and P16 demos passed as published.
- `keys git-sign` does not check the git version: under git older than 2.34 it leaves the repository unable
  to run `git log`, on any system.
- Native Windows is about 5 times slower on that walkthrough (448 s against 87 s). Not measured further.
- Not run on Windows: the P8 to P13 and P17 demos, a live Claude Code session.
The FAQ says to use WSL. The owner has not said to start the fixes.

**Launch:** the owner keeps the plan; dates have one home, the private repository's `gtm-plan.md` (its days
moved on 2026-12-21, so the dates in the older resume below are out of date).

## Previous resume — 2026-12-15

**Exact next action:** read the EXIT line of the gate started at the 2026-12-15 closeout, on the commit
that holds this note. Green: push `main` (notes only since `7ffb7d4`; no republish). Red: fix, commit, gate
again. Then ask the owner which of the open items below comes next; none of them is started.
Before starting any gate run: `golangci-lint run ./...` in kernel/, `make invariant-table-lint`, the
route-matrix pin, and every test that builds by hand a type you changed (`grep '<Type>{' *_test.go`): one
missed fixture cost a 90-minute gate on 2026-12-15. `make delivery-enforce` holds two more full gates:
never use it as a quick check. OPEN deferrals stay dormant until the owner names them.

**Immediate blockers:** none. Never run a demo or cli tests while `make check` runs (port 55432).

**Published now:** v0.3.2 at `7ffb7d4` with P8–P17 and the bundle production fix (gate EXIT=0 on it, 18:02;
8 signed assets). Checked after publishing: clean-HOME install (same binary as built), the P11 and P17 demos
on it, the PR check (run 46288689156, attempt 13, WARRANTED 1 of 1). proofbound.app has a shorter home page
and a Features page; both live pages matched the build byte for byte.

**Done 2026-12-15:**
1. P14, P15 and P16 demos ran here: DEMO PASSED.
2. **P17, the regulatory dossier** (`VD-p17-regulatory-dossier-2026-12-15`,
   `CI-regulatory-dossier-n5c8hq`, spec `docs/plans/p17-regulatory-dossier-spec.md`, CLI-INV-204..209),
   144ee5a. Two spec rounds and the one code round (3 HIGH, 3 MED, 7 LOW), all non-author, all NEEDS_WORK;
   findings fixed, no round after the last fixes. LOWs: `DEF-P17-SPEC-LOWS-001`. Its demo passes on Spec Kit
   and OpenSpec.
3. **`DEF-BUNDLE-PRODUCTION-001` closed** (2940748, test fixture in 7ffb7d4): `warranty bundle` and the Audit
   room apply production truth as `check` does; a fix for a production failure is reviewed as that commit
   alone. One code round (2 HIGH, fixed with a test each). LOWs: `DEF-BUNDLE-PRODUCTION-LOWS-001`.
4. v0.3.2 republished three times (`6ce7fdf`, `02480d0`, `7ffb7d4`).

**Open, waiting on the owner:** the film's version 2 (the owner renders it; the script is in the private
repository); whether the launch posts should take the site's new wording; trying the P14–P17 demos. Soft
launch Sunday 2026-12-20, main push Friday 2027-01-01.

**Unverified:** the fixes made after the last review rounds of P17 and of the bundle change rest on tests
and mutants, not on a second reader (Law 11 budget used). A warranty file handed over before a production
failure still verifies; the release notes say so.

**Solo path P14–P16 2026-12-14** (`VD-p14-solo-path-2026-12-14` + its P16 lock-model amendment,
`CI-solo-path-3zvmci`, BR O-1..O-3): from four outside proposals the owner asked to build all.
- **P14 Quick Task + Scope Report:** built (quicktask.go, taskcheck.go, perimeter.go; CLI-INV-188..193);
  spec round 1 and code round folded in, LOWs in `DEF-P14-SPEC-LOWS-001` and `DEF-P14-CODE-LOWS-001`;
  `docs/releases/p14/demo-quick-task.sh` prints DEMO PASSED.
- **P15 Test Notice:** built (testnotice.go, `sweepExport` in tests.go; CLI-INV-194..197); spec draft 2
  folds round 1 (5H/8M/10L); code round 0H/2M/9L, Ms fixed, LOWs in `DEF-P15-CODE-LOWS-001`; demo
  prints DEMO PASSED. Found on the way: the P14 snapshot's index copy lost git's racy-clean check
  (fixed: the copy keeps the index's mtime; `TestTaskCheckRacyClean`, mutation-checked).
- **P16 Solo Lock:** spec draft 3 after both rounds (round 2's HIGH: a pre-commit hook would have
  blocked every lock commit; now a re-record this clone recorded runs with its difference shown).
  Built: sololock.go, `runLockFrom`/`checkLockCore` shared with P13, perimeter guard; CLI-INV-198..203;
  `TestSoloLock*` pass; P13's TestLock* pass after the refactor; demo prints DEMO PASSED; P13's demo
  still passes on Spec Kit and OpenSpec. Code round 0H/2M/7L: M1 (an interrupted run printed a result
  on stderr) and M2 (a lock `.gitignore` hides) fixed with mutation-checked tests; LOWs fixed or in
  `DEF-P16-CODE-LOWS-001`.

**Immediate blockers:** none. Never run the demo or cli tests while `make check` runs (port 55432).
The full cli package needs `-timeout 105m` (the gate's, since 2026-12-14; Go's default 10 m kills it).

**OpenSpec parity 2026-12-11** (`CI-openspec-parity-k9sv8u`, owner: "proofbound should work for both"):
all six P8–P13 demos take `PROOFBOUND_DEMO_KIT=openspec` and pass on both tools (12 runs); new
`TestOpenSpecFlows` runs the P9/P12/P13 flows on OpenSpec (positive control: a wrong obligation id
fails it). Found on the way: the shipped P9 and P10 demos FAILED on v0.3.2 for both tools (their
warranty-kind greps predate P12's `; model …` suffix): fixed. Gate green on `c126704`, pushed, and
v0.3.2 republished there (tag → c126704, 8 signed assets, body gained the PROOFBOUND_DEMO_KIT line);
clean-HOME install `proofbound v0.3.2`, PR check run 46288689156 WARRANTED 1 of 1. Non-author review
ACCEPT (no HIGH/MED); FAQ overstatement fixed after it, other LOWs in DEF-OPENSPEC-PARITY-LOWS-001.

**v0.3.2 republished 2026-12-11** at `9ef0938` (gate green on that commit, `make check` EXIT=0, pushed):
old release and tag deleted, 8 assets rebuilt and signed (key SHA256:JJboh9f0…), body = the v0.3.2
section plus Install plus Caveats with links absolute to the tag. Clean-HOME install got
`proofbound v0.3.2`; fresh-repo PR check (run 46288689156) re-ran WARRANTED 1 of 1. The machine had
restarted at 2026-12-10 23:12, before any of this, so nothing from the earlier attempt was published.

**Immediate blockers:** none. Never run the demo or cli tests while `make check` runs (port 55432).
The owner's untracked files still trip commit-cadence when HEAD is >90 min old: commit, then gate.

**P13 is done 2026-12-10:** runnable behavior locks built to spec draft 3 (CLI-INV-181..187, W-INV-19;
Built note in `docs/plans/p13-runnable-behavior-locks-spec.md`). The code round's 4 HIGH and 2 MED are
fixed in df80894, and the LOWs are in `DEF-P13-CODE-LOWS-001`. Lock inputs, marks and proofs are
judged against the default branch (`--base`). The sample workflow's run job is sandboxed. The gate was
green at d9fd0e0, which is pushed. `docs/releases/p13/demo-behavior-lock.sh` prints DEMO PASSED here
and on the owner's run.

**Immediate blockers:** none. Never run the demo or cli tests while `make check` runs (port 55432).

**P12 is done 2026-12-09:** built (eae6db4), code round fixed (LOWs `DEF-P12-CODE-LOWS-001`), demo prints
DEMO PASSED, gate green at 4d5dc1e and pushed. One gate run hit a flake in
`TestEmitter_PublicationFailuresAreLoud` (connector/checks: leftover version temp file under load; 20/20
alone); watch for a repeat.

**P11 is done 2026-12-09:** built, code round fixed (066eb7d; LOWs `DEF-P11-CODE-LOWS-001`), gate green
at 6c622f1, pushed; demo `docs/releases/p11/demo-production-truth.sh` prints DEMO PASSED.

**P11 decided 2026-12-09:** the owner approved the decision record's recommended options ("approved":
1A signed outcome records in the repository, 2A machine narrows and a person attributes, 3 two-way
overrides by a person). Intent chain `BD-production-truth-7c78ox` → `BR-production-truth-gn2ssz` O-1 →
`CI-production-truth-v4zcdx`. Spec rounds: r1 NEEDS_WORK (5 HIGH, 12 MED); the owner then chose records
on the default branch, not a separate branch ("go with recommendation"; VD amended); r2 NEEDS_WORK
(3 HIGH, 8 MED), all folded into draft 3; L8 in `DEF-P11-SPEC-LOWS-001`. Gate green at d6ea36f
(`make check` 2026-12-09). Meta-tax was 78% at session start: the build is product work.

**P10 (precedent ledger) is done 2026-12-08:** spec `docs/plans/p10-precedent-ledger-spec.md` (draft 3,
two non-author rounds), built (f8f8e1d), code round fixed (06e03d0; LOWs `DEF-P10-CODE-LOWS-001`), gate
green at b92e6a8 (the cli package's test timeout went 45m→75m, `DEF-CLI-TEST-RUNTIME-001`), pushed;
`docs/releases/p10/demo-precedents.sh` passed here and on the owner's run. `VD-p10-precedent-ledger-2026-12-08`.
P8 and P9 are built and pushed. The owner will try P8/P9 on ScentBid later, which is also P8's open
noise measurement (never change ScentBid from here). Fix `DEF-P8-CODE-LOWS-001` L1 before P9 uses
`report promises` in CI. Still unverified for P9: install from a release, a real model as verifier,
environment protection rules, fork PRs, the decline paths on GitHub.

**Branch / health (2026-12-08 EOD):** `main` = `origin/main` after this closeout; gate green at b92e6a8.
Untracked, not ours: docs/plans/P5-intent-provenance-plan.md and kernel/cmd/p6dbprobe/.

**Decided 2026-12-07 (owner: "okay, update roadmap"):** focus moved from ScentBid to the long-term
vision. `VD-p8-living-promises-2026-12-07` (intent `CI-p8-living-promises-0zx4so`): the releases are
increments toward the long-term plan, not diversions; ROADMAP.md now holds the single position table
"Where we stand against the long-term plan"; sequence P8 living promises → P9 the earned review fast lane (owner: visible on the Review bench, a person can override) → P10
precedent ledger → runnable behavior locks, each re-decided when reached. The phase review had one
non-author fact check (NEEDS_WORK; all findings folded into draft 2). ScentBid PR 3 support is
paused by the owner, not dropped; the launch (2026-12-13) and item 12 are unchanged.

**Previous resume (2026-12-06), kept for ScentBid:** v0.3.2 is republished signed at `ace681d` with the R3
walkthrough fixes. The owner's installed binary is still the old build; the walkthrough page
`notes/tmp/first-warranty-scentbid.md` has "Get today's build first" before P3-6. Never change
ScentBid from here.

**Done 2026-12-06:** the three deferrals from walking PR 3 are RESOLVED in `981ca66`
(`DEF-R3-INCONCLUSIVE-SURFACE-001`, `DEF-TASK-STOP-WORDS-001`, `DEF-UI-ACTING-BAR-LAYOUT-001`; spec
`docs/plans/r3-walkthrough-fixes-spec.md`, CLI-INV-136..140, `VD-review-reason-in-text-zigyca`;
two spec rounds, one code round, LOWs in `DEF-R3-FIXES-LOWS-001`). The gate failed three times on
twin `TestReplay*` skips (fixed port 55440 in the ephemeral range); the owner OK'd the test-only fix
`8e5b037` (`CI-twin-test-free-port-fi9zdi`; product 55432 stays open in
`DEF-EMBEDDED-PORT-EPHEMERAL-001`). Two untracked files predate this session and are not ours to
commit without the owner: `docs/plans/P5-intent-provenance-plan.md`, `kernel/cmd/p6dbprobe/`.

**Branch / health (2026-12-06 EOD):** `main` = `origin/main`; gate green at `8e5b037`; v0.3.2 tag at
`ace681d`. Unverified: the new build on the owner's real ScentBid (the covered-commit wording and the
Why field are proven by the cli tests only: no browser run of the new build yet, and not yet seen by the owner on PR 3). Untracked and
predating this session, left alone: `docs/plans/P5-intent-provenance-plan.md`, `kernel/cmd/p6dbprobe/`.
Offered, not built: a lint against fixed test ports (LESSON class `fixed-test-port-ephemeral`).

**Launch moved to Sunday 2026-12-13** (owner, 2026-12-05: "release moved to next sunday"; was
2026-12-06). Whether finished changes keep folding into v0.3.2 until then is not yet confirmed.

**Previous (2026-11-30):** v0.3.2 republished signed at `0dfc2d2` (2026-11-30
evening, the UI-speed fix): clean-HOME install got the new build; the fresh-repo PR check re-ran
WARRANTED 1 of 1. Next: nothing until Saturday 2026-12-05, when item 12 (launch + commercial) is picked up.
**2026-11-30 afternoon:** the owner ran ScentBid (an independent Spec Kit project whose agent adopted
Proofbound from the public docs), found the UI slow and the bench asking every promise of each task
commit; fixed in `bd0fdf0`/`cbf0048` (spec `docs/plans/ui-speed-bench-change-spec.md`, CLI-INV-101..103,
two spec rounds + one code round, HIGH/MED fixed, LOWs in `DEF-UI-CACHE-LOWS-001`; repeat page loads
0.2 s, were 4-8 s). `VD-needs-work-fix-forward-kkb4sf` amended: it still said fix-forward was unshipped
and misled ScentBid's agent. The owner deleted ScentBid; its 22 findings are preserved in
`notes/journal/2026-11-30.md`. Next round: a clean ScentBid with a Proofbound-free prompt; the owner
follows `docs/quickstart.md` by hand. Candidate fixes from the findings (offer, don't nag): F-020/F-022
(a "Not kept" carries no reason; a random review seals like a real one), F-004, F-014, F-018.
Earlier: v0.3.2 republished at `d98c479`, signed; install and the fresh-repo PR check verified.
Lessons logged 2026-11-30 (journal): `decision-record-stale-after-ship` (amend a VD in the commit that
ships it) and `evaluation-prompt-names-tool-under-test` (a tool evaluation prompt never names the tool). Launch is Sunday 2026-12-06: the owner posts the drafts in
`~/projects/proofbound-commercial/gtm/launch-post.md` (post only what the v0.3.2 notes say). Keep folding
any fix into v0.3.2 until 2026-12-05 (republish: sign the old SHA256SUMS first if install.sh changes; a
CDN may serve the previous assets for about a minute after a swap).
After launch (open deferrals, dormant until the owner names them): `DEF-PERIMETER-REQ-REVISION-001`,
`DEF-SPECKIT-TASKS-UNBOUND-MSG-001`, `DEF-PROJ-INTEGRATION-TRUNCATE-001`, `DEF-AGENT-NATIVE-INTENT-001`
(options 1, 4), `DEF-UI-AGENT-REQ-ROUND6-001`, `DEF-AGENT-FILES-LOWS-001`, `DEF-UI-CACHE-LOWS-001`, `DEF-INIT-LINK-LOWS-001`, `DEF-PROMISE-SLICE-LOWS-001`; plus the roadmap features
(more agents, own PostgreSQL build, team features, #2b, Governor, Twin, Trust Engine).
DONE 2026-11-29/30 (each with non-author review, `make check` green at `d98c479`): signed reviews; fix-forward
(+ warranty cites AREA/TESTS); UI pass; first-start crash (+ INV-33, INV-27 lock path); report week; agent
told which task to start; release signing; setup fixes; "Your first warranty" walkthrough; release notes.
Owner, 2026-11-29: release key backed up offline; contact email as is; lawyer review deferred until the
owner raises it. Watch for orphaned test postgres processes after interrupted test runs.

**Launch scope, judged on merit not timeline (owner 2026-11-29: "dont have timeline influence",
"yes to all"). All of it ships in v0.3.2:**
- **Core trust rules:** 1. DONE `f5032a4` fix-forward after NEEDS_WORK via a whole-change review
  (VD-needs-work-fix-forward-kkb4sf; the docs' "red until the work is fixed" is wrong until then);
  2. DONE `7dfd57e` signed reviews: `check` counts a review only when signed by a key declared at the base and HEAD
  (VD-warranted-needs-signed-reviews-m2oz8o; found 2026-11-29: check verified no review signature at
  all, so the deferral `DEF-KEY-ADDED-IN-RANGE-001` was the narrow case); 3. `DEF-WARRANTY-CITES-AREA-TESTS-001` (folded into fix-forward §12); 4. signed release archives (VD-release-signing-ssh-keygen-he4a5k;
  built, uncommitted at time of writing, key `~/.config/proofbound/release-key`; push ONLY with the
  v0.3.2 republish carrying `SHA256SUMS.sig`, since `install.sh` refuses an unsigned release).
- **UI does the job:** 5. DONE `1347cf9` UI functional pass 1a-1i (`docs/plans/ui-functional-spec.md`), its next step
  is item 1's flow.
- **A stranger reaches a PASS:** 6. quick-start fixes + `keys init` reuses the machine key (CLI-INV-85)
  + one-command-per-line usage + workflow comment (`CI-launch-setup-polish-a2hl8o`, built, uncommitted);
  7. "Your first warranty" as a typed walkthrough, incl. fix-forward; 8. PR check proven on a brand-new
  GitHub repo (DONE 2026-11-29: private `kamisrini/proofbound-pr-check-proof` PR #1, v0.3.2 Action red NO REVIEW
  then green WARRANTED after a signed review; re-run it after the republish); 9. DONE `ba3e8b0` (CLI-INV-99/100) `DEF-AGENT-NATIVE-INTENT-001`.
- **Reliability:** 10. DONE `b592a16` `DEF-FIRST-START-CRASH-001`; 11. DONE `a09ff61` `DEF-REPORT-WEEK-V2-001` (fix, not hide).
- **Launch + commercial:** 12. DEFERRED to Saturday 2026-12-05 (owner, 2026-11-30). Done: commercial
  README, launch drafts (`gtm/launch-post.md`), demo repo stays local. Open for Saturday: pilot@proofbound.app
  two-way test; three named outreach emails (needs the owner's three recipients); lawyer review stays
  deferred until the owner raises it. 13. DONE `d98c479` final gate.
- **After launch, on merit:** more agents (Cursor, Copilot, Codex); own PostgreSQL build (pre-launch
  if a buyer's security review would stop at the signature caveat); team features from pilots; #2b,
  Governor, Twin, Trust Engine.

UI findings behind item 5 (2026-11-29, `proofbound ui` on the demo's `totals-row`): no cross-links;
the blocked reason never names the rejected out-of-area line; "Unreviewed change" on a reviewed
change; Promise map PROVEN beside BLOCKED; next step "none"; no print/CSV; sealed reviews can't be
opened; read-only box repeated; table cut off at 1400 px; no refresh.

**Done 2026-11-29 (commercial repo, not this one):** the r3 film on proofbound.app's hero, live.

**Immediate blockers:** none. **Owner pending (do not nag; the deferral rows hold them):**
- `DEF-UI-AGENT-REQ-ROUND6-001`: unchanged.
- `DEF-AGENT-FILES-LOWS-001`: the review LOWs F6-F8 (symlink/Windows trust paths, other agents' files).
- Update the local binary: `curl -fsSL https://raw.githubusercontent.com/kamisrini/proofbound/main/install.sh | sh`.

**2026-11-27 in brief** (details: `notes/journal/2026-11-27.md`):
- Agent instruction files are code (CLI-INV-83): `CLAUDE.md`, `AGENTS.md`, `.claude/**` (not the root
  settings), `.cursor/**`, Copilot files need a claim or waiver; only the setup commit that first adds
  the profile is exempt. The agent hook refuses `.proofbound/`, `gates/`, the workflow mid-task
  (CLI-INV-84). BR-write-perimeter 0007 O-5 (proposed). Review NEEDS_WORK: 4 MED + F5 fixed, LOWs in
  `DEF-AGENT-FILES-LOWS-001`. Pushed; v0.3.2 republished at `be23c7d`.
- `f4d6f0b` docs: README, the r3 start page and QUICKSTART now name the Review bench, the opt-in agent
  reviewer, Issue the warranty and `proofbound-verify.html`.
- Browser checks (no commit): verify page SIGNATURE ONLY / INVALID (wrong key) / INVALID (tampered);
  bench Show in the code lands on the flagged line at 1400 and 1000 px; evidence column sticks at 12 px;
  `ui --bundle` badge "verified in this browser", and "does NOT verify" when one signature digit changes.
- `f64b760` fix(store): `Open` stops an orphan of its own data directory (store INV-28 amended; the SPEC
  had promised adoption since the migration corpus and the store never had it).
  `DEF-ORPHAN-EMBEDDED-PG-001` RESOLVED. Non-author review NEEDS_WORK, 2 MED fixed, LOWs in the row.
  `make check` green.

**2026-11-25 in brief** (details: `notes/journal/2026-11-25.md`):
- Hook guard (`681195a`) and the live agent demo page (`93e3372`).
- R1 + R2 (`b553d2d`, `43746ee`, `fb527cf`; `docs/plans/ui-reviewer-spec.md`): the Review bench runs
  the tests and seals in the browser; Changes page; Issue the warranty; `proofbound-verify.html`
  release asset (WebAssembly, W-INV-13). BR-audit-room-ui 0006 active (O-5, O-7, O-8).
- R3 (`2163bf3`, spec §10–11): code beside the questions, Show in the code, plain words, tests section
  reworded. Review F1/F2 MED fixed.
- Agent reviewer (`d4f1e04`, `docs/plans/agent-reviewer-spec.md`, CLI-INV-80..82): opt-in
  (person-committed `.proofbound/agent-review.json` + `--agent-review`), default `claude -p
  --safe-mode` with no tools; answers beside each question, nothing pre-selected; signed AGENT record
  that no control reads. Spec review F1 HIGH and code review F1 HIGH fixed (agent-set config refused;
  a configured command is shown and needs confirmation). Live run: $0.08, 21 s, found the price line
  and a seal bug (fixed, regression test). Owner D4 decisions D-A..D-D taken as recommended.

**Standing rules:** use kamisrini@yahoo.com; commercial material stays outside this
repository; never push `backup/pre-scrub-20261120`; never stage
`docs/plans/P5-intent-provenance-plan.md` or `kernel/cmd/p6dbprobe/`; token-spending features stay
off by default; the demo repository stays local (`~/projects/proofbound-demo-build`); open deferrals
stay dormant until the owner names them.

**Earlier this week** (condensed; the journal has each day): 2026-11-24 write-time perimeter
(`2e9a13f`), session provenance, tests that can fail (`205e557`), framework mapping (`e7f2ff8`),
review outcomes by agent, documentation pass, the NEEDS_WORK-blocks fix (`61ba190`).
2026-11-23: line-level scope (`78803fd`), signed waivers (`5a73932`), `ui --bundle` (`48519f2`),
signed-commit waiver policy (`670517a`); v0.3.2 published then the UI folded in.

## Today in detail — 2026-11-22

- **U1 BUILT, not released: `proofbound ui`, the Audit room** (`a271e2d`, `CI-audit-room-u1-h5n9d2`,
  owner 2026-11-22 "lets build it, so we can ship it to clients"). U0 `381edea`: VD-audit-room-ui-q2v6x3,
  BD-audit-room-ui-k4m2p8 -> BR-audit-room-ui-r7t3w1 (O-1 Audit room, O-2 signed acts, `proposed`),
  spec `docs/plans/ui-u1-audit-room-spec.md` (draft 2), CLI-INV-37..41. Seven controls C1..C7 over
  base..HEAD; signed exception outcomes (`.proofbound/outcomes/`) and transcript attestations
  (`.proofbound/attestations/`) from the browser; token only via the terminal link (port-named
  SameSite=Strict cookie); signer key must be declared at the base and must not be the commit's author.
  Spec review `ui-u1-spec-review-20261122` NEEDS_WORK (F1, F2 HIGH, F3..F11 MED) and code review
  `ui-u1-code-review-20261122` NEEDS_WORK (F1..F4 MED): all fixed; mutants (Origin check, author rule,
  tag) killed. Gate GREEN before commit. Accepted on the tour's shop repo and the DEMO-MANUAL repo
  (all 19 blocks + new Step 15). Release notes v0.3.3 section marked unreleased.
  **Owner try-out round** (`3688ee9`): requests wait instead of "busy"; a control that cannot be
  computed is "not assessed"; audit-report layout in a lighter dark scheme (prints light); agent
  oversight: C8 independent review, C9 commits signed by a declared key (`proofbound keys git-sign`),
  Who did the work, Who reviewed each change, Agent sessions, commit log (CLI-INV-42..44); sessions
  connector now reads real Claude Code logs (INV-7, INV-8). Gate GREEN before commit. These additions
  came after the one code review; a short non-author review of `keys git-sign`/C9 was offered to the
  owner (their call, Law 11). Dev binary for the owner at `~/projects/proofbound-dev-bin/proofbound`.
  **U2 BUILT** (`b02e95f`, `CI-ui-workspaces-u2-p3k7d4`, owner "All four, fully interactive"): Now,
  Review bench (seal and sign in the browser via the existing `reviewSeal`), Promise map, Agent surface
  (`/agent/next`, separate read-only agent token in `.proofbound/ui.json`). CLI-INV-45..49. Review
  `ui-u2-review-20261122` NEEDS_WORK (F1..F4 MED) all fixed. Gate GREEN before commit. Accepted on the
  tour repo: a real review sealed and committed from the bench; Promise map agrees with report drift.
  **Owner ran DEMO-MANUAL end to end** on v0.3.3-rc builds; fixes from the run in `d6e4e52` (outcome
  signers judged before the judged commit, so validity no longer depends on the viewed period; C3
  "not checked here" from a reviewer's key; readable period label). **Owner decided to fold the UI
  into v0.3.2** (no one outside had it; public launch 2026-11-30): notes merged, VD amended (`e2e3490`).
  **v0.3.2 REPUBLISHED 2026-11-23 01:19Z** at `463b369` (was `3c2995c`; owner-approved, nobody outside
  had it): release and tag recreated, 5 archives + SHA256SUMS from `scripts/release-build.sh v0.3.2`;
  public install.sh installs it (has `ui`); live Action re-run in `kamisrini/proofbound-action-test`
  installed it and reported WARRANTED; owner's `~/.local/bin/proofbound` upgraded (identical bytes).
  **After the republish (owner "lets do them now"):** gate test limit 25m (`ddeea74`,
  DEF-KERNELCHECK-SDD-TIMEOUT-001 RESOLVED); requirement reviews (`2702f8f`): BR-audit-room-ui active
  (0002), BR-ui-workspaces O-4/O-5 AMBIGUOUS twice, reworded O-6 in 0003, `proposed` (third round is the
  owner's call); U3 time rail + proof in the browser (`e103947`, CLI-INV-50/51, review
  ui-u3-review-20261122 F1..F3 fixed). Not pushed; not in the v0.3.2 release. Owner rc build
  `~/projects/proofbound-dev-bin/proofbound` = v0.3.3-rc3.
  **Exact next action:** owner picks the next build item (offered: line-level scope
  DEF-CLAIMED-CODE-SCOPE-001 recommended, signed waivers, `ui --bundle` evidence pack, framework
  mapping); documentation pass after the building (owner: "update documentation after this"). Not in U1: other workspaces,
  time rail, in-browser signature check, `--bundle`, sample draw. New: `DEF-KERNELCHECK-SDD-TIMEOUT-001`
  (sdd package 442 s alone, near the 600 s go test limit under make check; failed the gate twice).
- **v0.3.2 PUBLISHED 2026-11-22** (owner: "i reviewed and accept, and do the rest"; owner accepted
  both CIs of `d8e0714`). Release commit `3c2995c` (`CI-mvp-release-v032-811d44`; review
  `mvp-release-v032-review-20261122` ACCEPTABLE, F1/F3 LOW fixed, F2 LOW recorded): install.sh warns on
  a shadowing older binary, QUICKSTART fixes, DEMO-MANUAL step 1b for the new hook, release notes
  (stricter check + hook upgrade step). Pushed main, tag + GitHub release `v0.3.2` (5 archives +
  SHA256SUMS); public `install.sh` installs v0.3.2 (verified); live Action re-run in
  `kamisrini/proofbound-action-test` installed v0.3.2 and reported WARRANTED. Deferrals
  `DEF-RELEASE-V032-001`, `DEF-QUICKSTART-STALE-001`, `DEF-QUICKSTART-EMPTY-REPO-001`,
  `DEF-INSTALL-PATH-SHADOW-001` RESOLVED.
  Owner's `~/.local/bin/proofbound` upgraded to v0.3.2.
- **Docs and demos updated for v0.3.2** (`b908ea5`, owner: "lets update all the docs, demo etc"): tour
  chapter 13 (hook refusal, `task start` stamping, `--no-verify` commit UNCOVERED), DEMO.md, DEMO-MANUAL,
  R2 DEMO usage, r3 README table; demo scripts put their own build on PATH for the hooks and drop the
  retired env var. Manual blocks, tour, demo-warranty (both kits), demo-share, demo-install all run
  clean on the published v0.3.2. Historical specs/plans under `docs/plans/` left as written.

- **Owner's two priorities built** (`d8e0714`, owner 2026-11-22 "lets do both one after other"):
  (1) `proofbound check` fails on UNCOVERED commits, i.e. unclaimed commits that change code
  (`CI-mvp-uncovered-code-581081`, CLI-INV-33; `DEF-CHECK-UNCLAIMED-CODE-001` RESOLVED); (2)
  `proofbound task start|stop` + init-installed prepare-commit-msg/commit-msg hooks stamp and require
  the claim; `PROOFBOUND_NO_INTENT` retired (`CI-mvp-agent-intent-3k7q2w`, CLI-INV-34..36). Review
  `mvp-uncovered-and-agent-intent-review-20261122` NEEDS_WORK (F1 HIGH, F2-F4 MED) all fixed by the
  author, F5-F7 LOW recorded; calibration mutant killed. Gate GREEN at `d8e0714`. Not released:
  ships with v0.3.2 (owner: no bump; release notes say check now fails PRs that passed before). Demo scripts still
  set the retired env var (harmless; owner: demos not to be fixed).
- **Also 2026-11-22:** gap deferrals `DEF-NO-INTENT-SELF-WAIVER-001`, `DEF-CLAIMED-CODE-SCOPE-001`,
  `DEF-AGENT-NATIVE-INTENT-001` (minimal slice now built; rest open); `DEF-P7-REGENLOOP-001` now
  requires an off-by-default opt-in flag for token-spending steps; DEMO-MANUAL demo folder moved
  under `~/projects`.

## Earlier — 2026-11-21

**Vertical MVP is under way (`VD-vertical-mvp-first-ai3dhn`, owner "go" 2026-11-20): five steps in
order — 1 installable, 2 PR check, 3 reviewer-signed warranty, 4 shareable proof, 5 tracked outside this repository.
Deeper R3 organs are frozen until real users ask.** Chain: `BD-vertical-mvp-qbacah` →
`BR-vertical-mvp-xc31gp` O-1..O-5 (one per step).

- **R3 slice 1** (portable signed warranty) owner-accepted 2026-11-20 without the optional LOW fixes.
- **Step 1 DONE** (`a1794af`, pin refresh `a0ffc04`, `CI-mvp-install-k99zpl` → O-1): spec
  `docs/plans/mvp-1-install-spec.md`; `scripts/release-build.sh`, `install.sh`, `proofbound version`
  (CLI-INV-25), `docs/releases/mvp/{QUICKSTART.md,demo-install.sh}`. Install → first PASS 27 s
  (cold DB cache 23 s for the loop). Review `mvp-1-install-review-20261120` ACCEPTABLE; F1/F2 MED fixed;
  F4-F8 LOW recorded. Nothing published (pushes held).
- **Step 2 DONE** (`e9a0d48`, pin refresh `e0b3121`, `CI-mvp-pr-check-8hq2rm` → O-2): `proofbound
  check <base> [--markdown] [--require-claims]` (CLI-INV-26), `action.yml` + `scripts/action-check.sh`,
  `init` writes the tenant workflow (CLI-INV-18 amended), QUICKSTART §4. Review
  `mvp-2-pr-check-review-20261120` ACCEPTABLE, 6 LOW recorded (F1 worth the owner's eye: a mistyped
  `intent: SDD:x` claim is not listed, so such a PR reads NO CLAIMS and passes without
  `--require-claims`). The action's `${{ }}` expressions are unexercised until a real PR run.
- **Step 3 DONE** (`210d08d`, pin `8c7e2ef`, `CI-mvp-reviewer-sign-5tqv2c` → O-3; owner: "first A and
  then B"): verify check 9 — every named reviewer proven by their declared key via `.sig` beside their
  artifacts (A, written by `review seal`) or a cosignature (B, `warranty cosign`); else UNREVIEWED
  (exit 3); identity is `KeyName`; `PROOFBOUND_KEY`. Spec rounds: r1 NEEDS_WORK (1 HIGH, 5 MED, all
  answered) → r2 ACCEPTABLE; code review ACCEPTABLE (5 LOW); `internal/warranty` sweep 148/148 killed.
  R3 demo shows UNREVIEWED → cosign → VALID on both kits.

- **Step 4 DONE, locally** (`66ffd36`, pin `95b5589`, `CI-mvp-share-proof-w7c4na` → O-4; owner: "build
  it locally for now"): `proofbound warranty bundle <base> [-o dir]` writes signed warranty files plus
  `VERIFY.md` / `index.json` (both say unsigned; fingerprint out of band) and `badge.svg`; exit 0/3/1
  (CLI-INV-28..30). Demo `docs/releases/mvp/demo-share.sh`. Spec r1 NEEDS_WORK (3 MED) → r2 ACCEPTABLE;
  code review ACCEPTABLE (4 LOW). Nothing published.

- **Step 5:** tracked outside this repository by the owner's decision (2026-11-20).

- **Claim-typo fix** (`043afd7`, `CI-mvp-claim-typo-r4n8xk`): a mistyped `Intent:` claim now fails
  `proofbound check` (UNBOUND) instead of reading as NO CLAIMS. Review ACCEPTABLE (3 LOW).
- **v0.3.0 PUBLISHED 2026-11-20:** main pushed (`b783b61`), tag `v0.3.0`, GitHub release with 5
  archives + SHA256SUMS; `curl …/install.sh | sh` from GitHub installs v0.3.0 (verified). Before the push
  25 unpushed commits were rewritten (filter-branch) to drop material that stays outside this
  repository; old history on local branch `backup/pre-scrub-20261120` (never push it).
- **Live Action test FAILED (real finding):** private throwaway repo `kamisrini/proofbound-action-test`
  PR #1. Install step worked; `proofbound sync all` on the runner failed: `v2 verdict evidence … is
  dangling` — `DEF-VERDICT-EVIDENCE-PORTABILITY-001` (verdict evidence = per-ledger random event id). The
  PR check cannot pass in CI for any reviewed commit until this is fixed. Known issue added to the
  release notes.

- **v0.3.1 PUBLISHED 2026-11-20 — the Action now passes in CI.** Owner authorized
  `DEF-VERDICT-EVIDENCE-PORTABILITY-001` ("go with recommendation"); fix `bddf9c0` (pin `0da19a8`,
  `CI-mvp-evidence-portable-6dq3ve` → O-2): seal cites `evidence_refs: ["git:commit.recorded:<sha>"]`,
  resolved on whichever ledger projects it (R-INV-14, CLI-INV-20 amended, CLI-INV-31); legacy event ids
  keep their ledger-local meaning (re-seal). Spec `docs/plans/mvp-evidence-portability-spec.md`: r1
  NEEDS_WORK (4 MED answered) → r2 ACCEPTABLE. Code review NEEDS_WORK (F1 MED: no test could fail on
  resolution) fixed by the author — reducer refuses SATISFIED with no resolved evidence, e2e asserts clone
  B's own event id; skip-resolution mutant killed; 2 LOW recorded. Row RESOLVED. Tag + release `v0.3.1`
  (5 archives + SHA256SUMS); public install gives v0.3.1. **Live re-test:** PR #1 in
  `kamisrini/proofbound-action-test` re-sealed with v0.3.1 → Action run installed v0.3.1 and reported
  WARRANTED (PASS). The test repo is kept.
- **Found, not fixed:** the integration-tagged projections harness (`go test -tags integration
  ./internal/projections/`) fails at `testStore` with `store: ledger tables are append-only` even at
  `98b33a7` (pre-existing; `make check` does not run integration tests).

- **R3 docs consolidated** (`25e8e9a`, owner 2026-11-20): `docs/releases/r3/README.md` is the one front
  door (nothing moved); `docs/releases/r3/tour.sh` + `DEMO.md` walk every v0.3.1 feature in 12 chapters
  with real output and why each matters. Found: `report week` fails on tenants with v2 verdicts
  (`DEF-REPORT-WEEK-V2-001`, OPEN, dormant). Gate GREEN at `25e8e9a`.

- **DEMO-MANUAL.md** (`de53647`, owner 2026-11-21): the tour typed by hand, 14 steps with business value;
  all 20 bash blocks run from the page against v0.3.1.
- **Owner trying the R3 README (2026-11-21), findings so far:** (1) FIXED `986bf32` (pin `190c102`,
  `CI-mvp-reviewer-frontmatter-05p936` → O-1; owner: "fix it now"): the `init`-written reviewer agent's
  front matter was invalid YAML (unquoted `Intent: sdd:` in `description`; VS Code preview rejected it);
  now quoted, CLI-INV-32. Review `mvp-1-reviewer-frontmatter-review-20261121` ACCEPTABLE, 2 LOW. Not
  released: users get it only with a v0.3.2 (needs the owner's OK to publish). (2) QUICKSTART §1/§4
  still say "Not published yet". (3) QUICKSTART assumes an existing OpenSpec/Spec Kit repo; nothing for
  an empty folder. (4) `install.sh` does not warn when an older `proofbound` earlier on PATH shadows
  the new one. (2)-(4) not fixed: `DEF-QUICKSTART-STALE-001`, `DEF-QUICKSTART-EMPTY-REPO-001`,
  `DEF-INSTALL-PATH-SHADOW-001`. The owner's old `~/bin/proofbound` was renamed `.old-20261114`.

**Exact next action:** the owner continues the DEMO-MANUAL trial on v0.3.2 and adds gaps as
deferrals. Fix new trial findings when asked. MVP step 5 continues outside this
repository. Ask before starting other work.

**Gate:** GREEN at `b908ea5` (2026-11-22). main is pushed (in sync with origin). Untracked
`docs/plans/P5-intent-provenance-plan.md` and `kernel/cmd/p6dbprobe/` are the owner's to keep or
drop. **Immediate blockers:** none.

## R2 build log — 2026-11-19

**Now: R2 M3 implementation, under `CI-sdd-warranty-m3-xaqocp`** (owner-approved 2026-11-19, `260b563`).
- **Decision record:** `VD-sdd-m3-git-binding-2026-11-19` records D1-D6.
- **Contract:** the M3 SPEC, `docs/plans/R2-sdd-m3-git-binding-spec-draft5.md` as amended by drafts
  6-8. Non-author round 7 found it ACCEPTABLE (`fe8d116`).
- **Deferrals filed:** `DEF-VERDICT-STALE-OUTCOME-001` and `DEF-VERDICT-EVIDENCE-PORTABILITY-001`
  (owner-approved), beside `DEF-INTENT-GIT-ORDERING-001`.

**Done (units, each calibrated with hand mutants):**
1. **Git connector** (`9600441`, pin `033f5b7`):
   - sdd claims become per-commit `ClaimSkip`s with all-or-nothing refs;
   - git SPEC INV-29 is amended and INV-31/32 appended;
   - 3 sdd corpus rows are added, and the oracle counts a bound ref;
   - 9/9 mutants are killed.
2. **Projections** (`b993d0b`, pin `9cb920c`): provider `sdd` is accepted, under P-INV-33 with an
   untagged test, and the invariants lock is regenerated. 2/2 mutants are killed.
3. **CLI resolver** (`e596e06`):
   - the `sdd` arm, with the lazy provider, lazy `L` and the §4.2 checks;
   - claim-skip lines;
   - 14 mutants killed.
4. **Reviews hold and refusal, plus the CLI `storeLedgerView`** (`fc96b9c`):
   - D5/D6 per draft 8 §4.6: R-INV-13, CLI-INV-15/16;
   - 27 mutants killed;
   - the view is checked against this repo's own archived p5 claim.
- **Lesson compiled** (`7ffe671`): `port_home_test.go` fails `make check` if an untagged test outside
  the sdd package opens the default embedded port. Every end-to-end embedded test lives in the sdd
  package; cli tests use ephemeral ports.

5. **End-to-end procedures** (`6ac05c6`) in sdd `m3_e2e_test.go`:
   - §7.1, row 8: x1 PASS, x2/x3 BLOCKED on one ledger, and X3's verdict held;
   - §7.2: interleavings A and B with the five-record archive;
   - §7.3: in-place revisions refused, the rebuild green, then recovery to PASS;
   - 7 mutants killed.
6. **sdd SPEC M3 note** (`075a1dd`):
   - §12 records M3 as landed and SDD-INV-56 in substance;
   - §14 gets the M2 entry condition (monotone bindings);
   - the draft 10 copy stays byte-identical.

**Implementation review (non-author, foundational tier, two lenses):**
- **Lens A, spec-truth and laws** (`ed1744d`): NEEDS_WORK, 1 MED and 4 LOW. All five are answered in
  `9464e06`:
  - row 10 / M3-INV-10 is proven by `TestBindingsAreMonotone` (P-INV-34);
  - the view's error paths are tested;
  - the CLI half of malformed-after-refusal is tested;
  - cli uses `ValidateRevision` and the producer decoders (Law 2);
  - the port detector is rebuilt on go/ast, with 14 in-test probes.
- **Lens B, mutation and concurrency** (`8d6dbde`): ACCEPTABLE, 5 LOW. All five are answered in
  `af57109` (pins `75c9eac`), test-only plus one SPEC note, with every new test calibrated by hand
  mutants:
  - F1: fail-closed decode paths of the view and of L (C22/C39/C43/C46/C49 killed);
  - F2: printableUnit on claim-skip values and held/refused paths, and write errors (C28/C29/C54);
  - F3: the D1 100/101 bound and near-sdd values (sweep #39/#40, G1/G7/G8);
  - F4: the port guard also flags `Unsetenv("DATABASE_URL")` (multi-line evasion was already closed);
  - F5: the reviews SPEC R-INV-13 states the cross-root held-vs-refused limitation with a revisit trigger.

- **Non-author re-check** (`b9eda29`, over `eecd941`): ACCEPTABLE. All ten lens A/B findings are
  closed (B-F5 as an accepted limitation). Two new LOWs, **left on record by the owner (2026-11-19)**:
  - F1: residual blind spots in the default-port guard: a file-scoped `openStore` stub, the
    historical-evidence opener, an aliased store import, and a non-literal `store.Config`;
  - F2: held lines printed before a NON-refusal error are unpinned (mutant R2 survives).
- **Gate:** `go test ./...` (19 ok) and `make check` both exit 0 at `b9eda29`.

**M3 is accepted.** Lens B and the re-check are ACCEPTABLE, and lens A's findings are closed.

**Process changed 2026-11-19 (owner, `CI-review-budget-fs8f5h`):** Law 11 "Payoff first" and the
review budget: a spec gets at most 2 review rounds, code gets 1, and LOW findings are recorded, not
fixed. Pins now digest the staged code, so they commit WITH the change. The state-note limit is 10
commits.

**R2 step 1 done: the real-repo demo** (`CI-openspec-demo-mju3te`). Run `bash docs/releases/r2/demo-openspec.sh`
(about 4 minutes). It clones `Fission-AI/OpenSpec` at a pin and commits the profile into every commit
of the local clone (O-3 needs a committed profile). It ingests 648 spec revisions from 1,059 real
commits, binds a demo commit to `install-skills-globally`, and shows both demo gates BLOCKED. The
claimed change shows real obligations, all UNVERIFIED. No kernel code changed.

**Rough edges fixed** (`CI-demo-polish-i3ew84`): the embedded server's output goes to `.proofbound/db.log`
(store INV-52); readiness gates print `reason="..."` with their counts (GATE-INV-16);
`report intent sdd:<change-name>` looks a change up by name (CLI-INV-17). The demo moved to
`docs/releases/r2/` (`demo-openspec.sh` + `DEMO.md`, R1's layout) and is linked from the README.

**Starter kit and reviewer workflow built** (`CI-starter-kit-68z7m8`, spec
`docs/plans/R2-starter-kit-spec.md`):
- `proofbound init openspec` writes a tenant's profile, `.gitignore` lines, AGENTS.md block, Claude
  Code reviewer subagent, and commit-msg hook;
- `proofbound review draft <commit>` / `review seal <dir>` turn a reviewer's decisions into review
  and verdict artifacts plus that commit's readiness gate (CLI-INV-18..20).
- Proven end to end on the embedded ledger (`TestStarterKitReviewFlow`: SATISFIED gives PASS,
  INCONCLUSIVE gives BLOCKED), and by hand on the OpenSpec demo clone, where a sealed review turned
  the claimed commit's gate to PASS.
- Usage: `docs/releases/r2/DEMO.md` "Use it on your own OpenSpec project".

**Review:** `r2-starter-kit-review-20261119` (`592a52e`), NEEDS_WORK on one MED: seal trusted the
editable draft. Fixed: seal now rebuilds all but the decisions from the ledger. 3 LOWs recorded; the
mid-write rollback LOW was fixed with it.

**Re-check** `r2-starter-kit-recheck-20261119`: ACCEPTABLE, F1 closed. **The starter kit is accepted.**

**M4 drift built** (`CI-sdd-warranty-m4-dcom6f`, spec `docs/plans/R2-m4-drift-spec.md`, BR rev 0004 O-13):
`proofbound report drift` compares a change's promise (obligation ids and statements), not digests.
This was measured on OpenSpec's real history: every archive move changes every digest, yet 60 of 73
promise the same thing. Proven by `TestDriftComparesPromises` and `TestDriftEndToEnd` (verify,
reword gives STALE, re-verify gives CURRENT, archive stays CURRENT), and on the OpenSpec demo clone
(a reworded obligation is reported as `changed` with the old and new text).

**M4 review** `r2-m4-drift-review-20261119` (`441577c`) found one HIGH: "current = highest ledger seq"
fails after a revert, because the ledger dedupes the re-emitted bytes, so a never-verified promise read
CURRENT. **Fixed** (`CI-sdd-warranty-m4-head-4ut53f`, BR rev 0005 O-14 replaces O-13): drift reads each
change's revision at HEAD via the new `sdd.Provider.StateRevision` (SDD-INV-68). Tests cover both
revert directions, and the e2e asserts the revert appends nothing.

**Re-check** `r2-m4-drift-recheck-20261119`: ACCEPTABLE, F1 closed. **M4 is accepted.**

**Spec Kit built** (`CI-sdd-warranty-speckit-eiis5s`, spec `docs/plans/R2-speckit-spec.md`):
- the provider gains a `speckit` profile shape and mapping path: a feature `specs/<name>/` gives one
  requirement record from `- **FR-001**:` lines, and a change intent once `tasks.md` exists;
- ids hash the kit, and OpenSpec ids are unchanged;
- `proofbound init speckit`;
- SDD-INV-58/64 retired, SDD-INV-68..71 numbered.
- Proven by `TestSpecKitHistoryMapsExactly`, `TestSpecKitProfileIsStrict`, `TestSpecKitResolveAndIDs`
  (three mutants killed) and `TestSpecKitEndToEnd` (init, claim, review, gate PASS, drift CURRENT,
  then STALE on an in-place edit).
- Spec Kit's own repo does not use its layout, so no real-repo run; its template confirms the format.

**Review** `r2-speckit-review-20261119`: ACCEPTABLE. OpenSpec ids, digests, skip order and Resolve are
unchanged, and a 15-shape hostile probe gave no wrong record and no panic. 3 LOWs recorded, not fixed: a
near-miss FR line format is dropped silently; the sibling can be any segment; the init profile test
checks JSON only (the e2e covers acceptance). **Spec Kit is accepted.**

**Docs audit (2026-11-19, owner request):**
- New `docs/releases/r2/demo-loop.sh {openspec|speckit}` runs the full loop (claim, review, PASS,
  drift) on a tiny project in about 2 minutes.
- DEMO.md rewritten: setup, three demos, own-project steps, a command reference.
- README, RELEASE-PLAN, ROADMAP and the R2 plan say R2 is built (accepted later the same day).
- Literal walkthroughs found and fixed two things:
  1. `sync all` does not read specs (SDD-INV-56, by design), so every instruction now says
     `sync intent sdd && sync all`, including the AGENTS block `init` writes.
  2. **`sync all` failed on every Spec Kit project:** the P5 `specdir` provider is also rooted at
     `specs/`. Fixed as CLI-INV-22 (omit `specdir` when HEAD's profile is Spec Kit at `specs/`).
- All three demos and the documented own-project path were re-run clean. The CLI-INV-22 fix passed
  its scoped non-author review (`r2-speckit-specdir-review-20261119`, ACCEPTABLE).

**R2 release notes drafted** (`docs/releases/r2/RELEASE-NOTES.md`, suggested tag `v0.2.0`), linked from
the README and the R2 demo hub.

**Owner accepted Release 2 (2026-11-19).**

**Commit trailers:** every M3 commit carries `Authorized-By: Srinivas Kamisetty` and
`Intent: CI-sdd-warranty-m3-xaqocp`, adjacent to `Co-Authored-By`.

**Immediate blockers:** pushes are held (DEF-PUSH-HOLD-20261116).

**M1 is closed and accepted.** `sdd` is the 18th Task-8 package. The M1 LOW findings and the
re-check's answers were accepted, ending with the owner's verdict `r2-m1-lowfix2-owner-20261118` in
`b18e672`.

**Gotchas:**
- invariant-lint resolves `file_test.go::Test` citations only inside the SPEC's own package.
- invariant-table-lint takes exactly one citation per §9 row.

**Immediate blockers:** pushes are held (DEF-PUSH-HOLD-20261116). Do not push without the owner's word.

**Draft 9 (2026-11-17)** answers round 8 (NEEDS_WORK, 2 MED + 5 LOW): record units (pre-parse skips and
unpaired-only deltas count → `cascade`); change entries are trees/symlinks/gitlinks only — plain files
under root/archive ignored (real `IMPLEMENTATION_ORDER.md` at 1393/1624 commits; INV-66); name domain
inside §5; archive = direct child of root; `requirements.paths` fixed to the exact pair; literal
pathspecs = defence in depth, not claimed tested; INV-63 → INV-65; uniform Skip-digest definition.

**Draft 8 (2026-11-17)** answers round 7 under **`VD-sdd-m1-openspec-first-2026-11-17`** (owner: M1 =
OpenSpec only, Spec Kit → M2 parked in Appendix A; literal profile path grammar + `--literal-pathspecs`).
One `changeOutcome` function with precedence drives both `Resolve` and `Skipped` (name-reuse covers
archived-twice and re-archive); new `resolve-edges` fixture + `expected-resolve.json`; state key =
mode+oid of profile and roots (INV-63); `id-vectors.json` with non-ASCII inputs (`--vectors`);
`--pins`/`--vectors` standalone with `@generated by` markers; skip de-dup by (unit, cause, digest).
**Raised to owner, not filed:** (1) git connector fails on non-UTF-8 paths in history; (2) a
`records`/`specdir` U+0000 value passes ValidateRevision and wedges every rebuild (draft 8 §14).

**Draft 7 (2026-11-17)** answers round 6 (NEEDS_WORK, 2 MED + 5 LOW): `ErrNoChangeIntent` + a change-name
domain make `Resolve` total (INV-59 re-issues INV-50); the U+0000 rule moved out of `ValidateRevision`
(rebuild re-validates history — §10 I: only retroactively-safe checks go there); state-level object
types (INV-61); byte-wise ASCII case mapping; `archive-name-invalid`; CLI prints skips (INV-60);
naive toggle defined + `history_probe.py --pins` regenerates `expected-obligations.json`; self-test
rejects causes outside §7's list.

**Draft 6 (2026-11-17)** answers round 5 (NEEDS_WORK, 3 MED + 4 LOW, no HIGH). The §7 skip-cause table is
derived from every check tenant bytes reach (adds `nul-byte`, `statement-blank`, `obligation-id-invalid`,
`non-regular-file`); `ValidateRevision` rejects U+0000 + oversize for all providers; the reader shares
gitcmd's listing but not its per-commit file lists; §4.2 is re-pinned to OpenSpec's `parseDeltaSpec`
with JS regex classes made explicit; Spec Kit `changes.status` is declared. **Owner decisions
2026-11-17:** `sync intent all` excludes `sdd` (SDD-INV-56); the replay helper is committed. Fixtures:
fence-precision cases, `head-on-leftover`, `expected-obligations.json`, a mechanised pin test.
**Raised to owner, not filed:** the git connector itself fails on any non-UTF-8 path in history
(pre-existing; draft 6 §14).

**Draft 5 (2026-11-17)** answers round 4 (NEEDS_WORK, 6 MED + 4 LOW, no HIGH): closed list of tenant-data
skip causes (incl. `payload-too-large`, `invalid-utf8`); everything else fails `Revisions`;
`ValidateRevision` gains the size bound for all providers; complete grep-derived amendment list (§12,
M1 vs M3 sites); the reader is `gitcmd.Repo` (replace/graft/shallow contract); fence/section rules
pinned to OpenSpec's code; INV-1/3/4/6/25/29/36/37/38 retired and re-issued as INV-40..52; tombstone
reasons restored; profile schema inlined; Resolve sentinels. Fixtures: `branches/14-stale-tip`, the
column-0 fenced case (masked 3 / unmasked 1), `expected-skips.json`. Probe re-measured: 23
dual-presence commits on the provider walk, 4 branch tips, 1 of 401 delta blobs changes under masking.

**Draft 4 (written 2026-11-17)** answers round 3: fail-closed **per state** with reported `Skip`s and a
cascade (never batch-fatal; INT-INV-4 holds unchanged because the provider pre-validates); the walk is
the git connector's own `rev-list --all`, unsimplified, deduplicated by SDD state key (OpenSpec: 1624
commits → 338 states); "archived by" = absent from **every** parent (merge / root cases defined); drifted
invariants retired and re-issued (INV-8/11/14/24/27 → INV-31..39); slug/suffix (`kit`, `kind` literals)
defined in-draft; RENAMED read as FROM/TO pairs; intent SPEC §1/§2/§4 amendments named (§12); M3 entry
conditions named (§14, incl. the git connector's own unresolvable-claim wedge). **New beyond round 3:**
re-running the probe found fenced documentation examples (`## RENAMED Requirements` inside a code fence,
47 lines) that an unmasked parser would mint as renames → code fences are masked (SDD-INV-39).

**Fixtures added:** `testdata/branches/` (13-step commit graph: root-with-archive, TREESAME `--no-ff`
merge, side-branch archive + merge, unmerged-branch claim, leftover-after-archive) and `testdata/fenced/`;
the replay helper gained `PARENTS`/`REF`; `TestBranchFixtureReplaysAsDocumented` passes and was
calibrated (breaking the TREESAME revert makes it fail). The probe now prints every draft-4 §0 count.
**Found + fixed:** root `.gitignore` (`.proofbound/`) had kept every fixture profile out of git since
`4d91413`; a re-include rule now tracks all 29, and `requireProfiles` (in the held helper) guards it.

**Owner priorities (2026-11-16):** build activities first; **checks, hooks, and pushes are held for a
few days** (`DEF-PUSH-HOLD-20261116`). Do **not** push without the owner's word.

**Immediate blockers:** none for draft 5. M1 code is blocked until the round-4 findings are fixed and
a non-author re-check passes (Law 9).

**⚠ Known gate trap:** the two permanent-untracked paths (`docs/plans/P5-intent-provenance-plan.md`,
`kernel/cmd/p6dbprobe/`) keep the tree dirty, so bare `make check` goes RED on `commit-cadence` once
HEAD is >90 min old — by the clock alone. A commit clears it. Owner decision pending on those files.
Committing under `kernel/internal/connector/` re-stales the `p6-task2-close` pin: run
`scripts/p6-task2-close.sh --write` and commit the refresh.

## Where R2 stands

- **Release line:** R1 (Trust Record) accepted as shipped; **R2 = SDD Warranty Connector**; R3 = the
  revenue organs (`VD-release-line-r2-sdd-t5j34p`, amended).
- **R2 scope (owner, option 2):** warrant OpenSpec changes / Spec Kit features against the
  requirements they declare, read **history-natively**; main-spec lifecycle deferred
  (`VD-sdd-change-scoped-r2-k7q3wz`). Accountable identity from the tenant's committed profile
  (`VD-sdd-accountable-identity-ypcx7x`).
- **Intent home:** `BD-sdd-warranty-jdyjhh` → `BR-sdd-warranty-i9miv7` rev 0002 (O-1..O-5, O-8, O-9
  active; O-6/O-7 retired; `proposed`) → `CI-sdd-warranty-m0-a49f5b`, `CI-sdd-warranty-m0b-ti5ga9`.
- **Contract history:** draft 1 (snapshot) and draft 2 (fold/tombstones) rejected by review; draft 3
  (change-scoped, history-native) rejected on 2 HIGH (round 3); **draft 4** (per-state fail-closed,
  git-connector walk) awaits round 4. Drafts kept as reviewed artifacts in `docs/plans/`.
- **M1 test assets:** `kernel/internal/connector/intent/sdd/testdata/` (OpenSpec 10-step and Spec Kit
  3-step commit-sequence fixtures, hostile trees, derivation probe) + `fixture_test.go` replay helper
  and calibrated self-test. **Profile shape in the fixtures is provisional** until the contract lands.

## Intent-trailer gate

`DEF-INTENT-TRAILER-BLOCK-001` OPEN. Shipped: kernel-grammar port, shared 32-case corpus with
end-to-end kernel test, unpushed-range checking, strict UTF-8, explicit `make check` step
`intent-trailer-gate`, proven `delivery-enforce` invocation, `scripts/mutant-apply.sh`. Round 3
(`intent-trailer-gate-review-round3-20261116`) NEEDS_WORK: any pre-push check is skipped by pushing
first; owner chose a **local pre-push hook** (residual: `--no-verify`, uninstalled clones) — held
with the other checks. Round-3 LOWs open: six unpinned mechanisms, Perl rejects noncharacters Go
accepts, quoted paths in `intent-applicability.sh`, `mutant-apply` comment classification.
**Convention:** `Intent:` directly above `Co-Authored-By:`, no blank line.

## Branch status

`main` is ahead of `origin/main` (`7ffb7d4`) by notes commits only, until the closeout gate is read green.
Tags `v0.3.0`, `v0.3.1`, `v0.3.2` (at `7ffb7d4`).
Local-only branch `backup/pre-scrub-20261120` must never be pushed.

## Open / deferred (`docs/deferrals.tsv`) — all dormant until the owner names them

- `DEF-INTENT-TRAILER-BLOCK-001` — gate: pre-push hook + round-3 LOWs.
- `DEF-INTENT-CI-REVISION-001` — change intents cannot supersede themselves (kernel limitation).
- `DEF-P7-REGENLOOP-001`, `DEF-P7-DP-TWINROOT-001` — unchanged.
- New 2026-11-25: `DEF-UI-AGENT-REQ-ROUND6-001`, `DEF-ORPHAN-EMBEDDED-PG-001`,
  `DEF-UI-BENCH-BROWSER-CHECK-001` (see Resume).

## Unverified assumptions

- Checked 2026-11-17: per-state unmappability needs **no** INT-INV-4 change (the provider pre-validates
  and cascades); it needs an additive intent SPEC §2 `Skip` report (draft 4 §12).
- Round 4 has not yet confirmed that skips being derived-not-ledgered is acceptable (draft 4 §7).
- That a history walk over `rev-list --all --full-history` stays fast on real tenants (OpenSpec:
  ~7 s, reviewer-measured).

## Institutionalized today

- 2026-12-15: before a gate, run every test that builds a changed type by hand (in the pre-gate list at the
  top). LESSON `fixture-not-what-it-claims`, fifth sighting.

- 2026-11-25: LESSON `requirement-id-ordering` (obligation ids compare as strings: O-10 < O-9; name
  the next O-9A). Live runs before release keep paying off: the agent reviewer's real Claude Code run
  found a seal bug no test had.

- 2026-11-22: explicit `-timeout 25m` in `scripts/kernel-check.sh` (a red gate that is not a fault);
  memory note: never run embedded-Postgres work while `make check` runs (port 55432 contention).

- `scripts/mutant-apply.sh` (+ self-test in `make check`): refuses no-op / comment-only mutants —
  compiled response to `LESSON class=fixture-not-what-it-claims` (3 sightings).
- Trailer gate checks the unpushed range and runs as an explicit `make check` step.
- Evidence-probe rule (journal): every metric a document cites must be a line the probe prints, and a
  zero must be shown reachable by a run that finds a non-zero.

## Key facts

- **Never pipe `make check`** — the pipe swallows make's exit code.
- **Validate uncommitted intent records** with the overlay test pattern, not `proofbound sync` (sync
  reads committed HEAD only).
- `block-secrets` refuses a command containing both `docs/decisions/INDEX.md` and a redirect / `>`
  (including `<noreply@…>` in a heredoc) — stage `docs/decisions/` as a directory; run `make index`
  alone.
- Committing under `kernel/internal/connector`, `scripts/delivery-enforce.sh`, or its test requires
  `scripts/p6-task2-close.sh --write` + a pin commit afterwards.
- Census: live docs must not backtick a kernel path that is not a tracked file; kernel SPECs may not
  cite tests that do not exist (spec-first drafts live in `docs/plans/`); new `docs/gates.md` rows
  need a census row + `p6-task1-close.sh` count bumps + `--write` regeneration.
- `specfirst` walks into `testdata/` — fixture stand-in code must not use `.go`.

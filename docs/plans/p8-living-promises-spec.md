# Spec: living promises — the Promise map watches the code after the proof (P8)

**Status:** draft 3, 2026-12-07, accepted for build after two non-author rounds (Law 11; round 2's
2 HIGH and 6 MED were local fixes, folded in here, LOWs too). The owner approved P8 ("okay, approved these 2. lets go"); decision
`VD-p8-living-promises-2026-12-07`; DoD in [ROADMAP.md](../../ROADMAP.md) "P8 — Living promises";
phase review [P8-vision-review-2026-12-07.md](P8-vision-review-2026-12-07.md) §3.A. Draft 1 had one
non-author round (NEEDS_WORK: 4 HIGH, 8 MED, 7 LOW). Every finding is folded in, the LOWs too
because each was a sentence. Biggest change: the code signal is a second field beside the state, not
a seventh state (§2). **Contract rows (proposed):** CLI-INV-141..147. Review budget (Law 11): spent; next is one
non-author code round.

## 0. The problem

**In 2028**, fleets of agents rewrite code continuously, in runs that last days. A warranty that
speaks only about the moment of review is stale within hours of being issued (vision-2028, Trust
Engine: "Trust decays … 'Done' is not a terminal state — it is a claim continuously re-earned by
reality"). The north star asks for *a promise the world keeps*, and a promise is kept or broken by
the code.

**Today** the Promise map's rule (CLI-INV-45) watches only the spec: a promise reads CHANGED AFTER
PROOF when its words change. A promise proven in March stays PROVEN after any number of later commits
rewrite, revert or delete the code its reviewer read, as long as nobody edits the spec.

P8 closes that gap at today's scale and is designed so the same rule can run continuously, in CI,
over every promise of a large estate (§7).

## 1. The proof commit and the proven code (CLI-INV-141)

**Proof commits.** `computePromises` stays pure. For each promise it now also carries, unexported,
the change intent its state came from (`proofIntent`: its own, or the slice's when decided `Via` a
slice) and every reviewed commit with a v2 verdict of SATISFIED on that obligation of that intent,
on any revision whose words for the obligation are the ones shown (`proofCommits`). It sets them in
all three PROVEN branches (direct, same-words earlier revision, `Via`), and `withSliceCoverage`
copies them with the state.

**The proof commit `R`** is chosen in a post-pass with git access (§1a), only for a promise the
existing rule makes PROVEN: the newest of `proofCommits` by ancestry, that is, the one every other one
is an ancestor of. If no single one is newest (proofs on diverged branches), `R` is the one with the
latest committer date, and the output says "several proofs on diverged history; compared with
<R12>". So the order in which reviews were *ingested* never matters, only the commits' history
(review H2). Draft 3 (round 2): for each (intent, obligation, reviewed commit) only that commit's
**latest** verdict on a same-words revision counts, so a commit whose SATISFIED verdict was later
superseded by NOT_SATISFIED is not a proof commit. A proof commit missing from the object store is
dropped from the ordering and the output notes "an earlier proof's commit is missing"; when every
one is missing the outcome is `proof_commit_missing`. **Known limit, not fixed in P8:** the state
itself still comes from the latest verdict in ledger order (CLI-INV-45), so a NOT_SATISFIED verdict on
a newer commit ingested before a SATISFIED one on an older commit can still read PROVEN; `R` is chosen
by history regardless.

**The proven code** of a promise is the union of:

- each **claiming commit** of `proofIntent` that is `R` or an ancestor of `R` (a claiming commit that
  is not an ancestor of `R` is not part of this proof): its paths from `commitChanges` (no rename
  detection, so a moved file is its old and its new path; the empty tree for a root commit). **A
  claiming merge commit contributes no paths of its own**, as CLI-INV-33 treats merges;
- when `R`'s review was a covering (fix-forward) review, that unit's paths, recovered exactly as the
  Audit room recovers it: `auditUnits(ctx, root, head)`, from HEAD's tree and HEAD's keys. (A FIXFWD
  record names `R`, so it is always committed after `R` and is never in `R`'s own tree; round 2 H1.)
  When no verified record for `R` exists at HEAD, the one-commit unit is used and the output says
  "covering review not recoverable at HEAD".

It leaves out only what is not the code the reviewer judged: spec folders (`openspec/`, `specs/`),
whose words CHANGED AFTER PROOF already tracks; trust configuration (`.proofbound/`, `gates/`,
`docs/verification/verdicts/`, the hook settings `.claude/settings.json`,
`.github/workflows/proofbound.yml`). Everything else stays, including `docs/`, Markdown, lockfiles and
generated files: a README promise, an API document or a dependency bump can break a promise. Noise
from shared files is measured in the payoff (§6) before Now shows it. (Review M3: `housekeepingPath`
answers a different question, may a commit go without a claim, so P8 does not use it.)

**Empty proven code** (the change touched only excluded paths): no comparison runs and the promise
has no code signal. A pathspec-less diff would compare the whole tree (review H1).

**Decision 1, which code.** The proven code is what the change actually changed, not its
`scope.paths` area. The area says what a change *may* touch, is often a whole directory, and is
optional; the changed files are what the reviewer read and what the proof is about. Cost accepted: a
change to an unchanged file the proven code depends on is not seen. The re-check (§4) is how the
tests speak to that. This amends the decision record's and the DoD's "area" wording, which said the
area before this was settled (both now point here).

**Decision 2, granularity.** Proven code belongs to an intent and a proof commit, so every promise
that intent proved at the same `R` shares it and a change marks all of them together. The output says
so. A promise slice is its own intent with its own claiming commits, so slices narrow this exactly as
they narrow what a change claims.

### 1a. Where it is computed

`fillCodeSince(ctx, root, head, changes)` runs after `computePromises` (and so after
`withSliceCoverage`) and after `fillWhy`, at both call sites: the UI compute (`uicache.go`, with
`lv.Report.Head`) and the time rail (`timeproof.go`, in its checkout, with that checkout's head). The
report (§3.1) calls the same function. **No git command it runs takes a pathspec.** It lists what
changed with `git diff --name-only -z --no-renames --no-ext-diff --ignore-submodules=none R HEAD` and
`git log -z --no-renames --cc --name-only --format=… R..HEAD`, and matches paths against the proven
set in Go. So no path globs, no list hits an argument limit, and an empty proven set can never become
a whole-tree diff (round 2 H2: `--pathspec-from-file` does not exist for diff or log).

`computePromises` also returns, unexported and still pure, the two maps the post-pass needs: each
commit's claimed intents (the inverse of `claims`) and each (intent, reviewed commit)'s verdict
`status` (ACCEPTABLE or NEEDS_WORK). `commitChanges` results are memoized by commit SHA in the UI
server's cache, so they are shared across promises and computes.

## 2. The signal: code changed since the proof (CLI-INV-142)

The state vocabulary does **not** change (Law 2): PROVEN, NOT KEPT, INCONCLUSIVE, CHANGED AFTER PROOF,
CLAIMED NOT REVIEWED and NOT CLAIMED keep their meaning, which is what review decided. A PROVEN
promise gains a second, independent field, `code_since_proof`, present only when it applies:

- **changed:** some path of the proven code has different content at HEAD's committed tree than at
  `R` (`git diff --name-only R HEAD` over those paths is non-empty; a deleted path counts).
  Content decides, not history: a change and its exact restore leave nothing; a squash or rebase that
  leaves `R` outside HEAD's history still compares content. Uncommitted edits are not counted, and
  the report says it reads HEAD's commit.
- `proved_at`: `R`.
- `changed_files`: the differing proven paths, sorted, at most 20 with a count of the rest.
- `since`: when `R` is an ancestor of HEAD, the commits in `R..HEAD` that changed any of those paths
  (from the `git log` of §1a, read with `%H`, `%s` and the body `%b`; with `--cc` a merge is listed
  only for paths it resolved differently from all its parents, so a conflict-resolving merge is listed
  on purpose), newest first, at most 10 with a count of the rest. Each commit carries
  **every** relation that applies (review L3):
  - `claims this change` when it claims `proofIntent` (or a slice of it), followed by `reviewed:
    <status>` (its v2 verdict's ACCEPTABLE or NEEDS_WORK, one signed word that is the same for every
    promise sharing the list) when it has its own verdict for that intent, and `not reviewed` when it
    has none (a reviewed commit is never called unreviewed);
  - `claims <other change>` for each other change it claims;
  - `claims nothing` when it is in the ledger and claims none; `not in the record` when the ledger does
    not hold it (for example after a failed sync), never `claims nothing`;
  - `reverts <short id>` when its message **body** carries git's `This reverts commit <sha>.` naming
    `R` or a claiming commit of the change.
- `proof_not_in_history`: `R` exists but is not an ancestor of HEAD. `since` is then empty and the
  output says "the proof's commit is not in this branch's history; its code has changed".
- `proof_commit_missing`: `R` is not in the object store (a squash-merged branch, then garbage
  collection; the ledger still names it). No comparison is possible; the output says so. This is a
  shown outcome, never an error that fails the compute (review M4).

The page and the text label it as one phrase beside the state: **PROVEN, code changed since**. A
promise in any other state carries no code signal, because review already says it is not proven.

Nothing in the record changes: no event kind, no verdict field, no gate, no `check` outcome. The
signal is derived on read from the ledger plus git, like `Why` (CLI-INV-136).

## 3. Where it shows (CLI-INV-143, CLI-INV-144)

1. **`proofbound report promises [--json]`** (new). Syncs first as `report agents` does (a failed sync
   is a printed note, not fatal), computes the promise rule and `fillCodeSince` at HEAD, and prints:

   ```
   promises at 1a2b3c4d5e6f (committed tree; uncommitted edits not counted): 3 changes, 9 promises
     PROVEN 6 (2 with code changed since) · CHANGED AFTER PROOF 1 · NOT KEPT 0 · ...

   add-cart
     FR-001  PROVEN, code changed since   proved at 9f8e7d6c5b4a by alice
             changed: src/cart/total.go
             since:   4c3b2a190817 "tidy totals" (claims nothing)
             next:    proofbound report promises --recheck add-cart
     FR-002  PROVEN, code changed since   (same code as FR-001)
   ```

   `--json` prints the `promiseChange` list with `code_since_proof` on each affected promise. Exit 0
   whatever it finds: a report, not a gate. It needs the full history (the git connector refuses a
   shallow clone), so a CI job uses `fetch-depth: 0`. **That is enough only where the reviewed commits
   stay in history (merge-commit workflows).** With squash or rebase merges the reviewed commits live
   on pull-request branches a CI clone never fetches, so every promise there reads
   `proof_commit_missing` unless the job also fetches those commits; the docs say so.
2. **The Promise map** shows the label and the fields of §2.
3. **Now** lists one item per (intent, `R`) with code changed, not per promise and not twice for a
   slice and its parent's `Via` row: kind `code-changed`, title "<change>: its code changed after it was
   proven", why naming the newest `since` commit and its relations, command `proofbound report promises
   --recheck <change>`, link to the first such promise on the Promise map.
4. **The time rail** (CLI-INV-50/51) runs the same post-pass in its checkout.
5. **Every other reader of a promise's state**, handled explicitly (review H4):
   - `agentNext` (what an agent is told to do next): when every promise is PROVEN but some carry the
     code signal, the step is `recheck_then_re_review` with the re-check command, not "every promise of
     the change is proven";
   - `ui_causes` (why a commit is blocked) keeps judging on the **state only**. The code signal is
     never named as a cause the gate did not count: no hidden gate in the wording;
   - `promiseNotes` keeps "Kept, but the change is blocked" for PROVEN, signal or not;
   - `stateClass` gives the label its own class, so it never shows as "none";
   - `personStep` adds the same re-check step for a person.

## 4. Re-check: do the tests still notice? (CLI-INV-145)

**Decision 3, tests over time.** No test is attributed to a hunk in a TESTS record, so P8 does not
guess from file names. It re-runs the proof's own sweep at HEAD, on demand:

`proofbound report promises --recheck <change>`:

- runs once per distinct (`proofIntent`, `R`) among the change's promises with the code signal, and
  prints which `R` each run is for;
- takes `R`'s review unit from `R`'s own tree (a covering unit from its verified FIXFWD record, else the
  one-commit unit);
- reads `.proofbound/tests.json` from `R`'s first parent: the same command that proved it (the change
  could not weaken that config; later commits may have weakened the tests it runs, which is exactly
  what `no longer caught` reports);
- builds the undo patches **with context** (`diff -U3`) and applies them **without**
  `--unidiff-zero`, so a hunk whose surroundings changed fails to apply instead of landing at a stale
  line number. With context, hunks within six lines of each other merge, so **a re-check's parts are
  the `-U3` hunks, labelled by their ranges at `R`**, and may group parts the review listed apart; the
  output says so. A hunk whose context still matches applies at an offset (code moved, not changed),
  which is correct;
- exports **HEAD's** tree (the tree exported and the unit undone are now separate inputs to the sweep),
  runs the tests once (the baseline), then undoes each part at HEAD, one at a time, and runs them;
- prints per part `still caught`, `no longer caught` or `cannot undo at HEAD (the code has changed
  here)`, plus the baseline and the whole-change result. A failing baseline (for example `R`'s command
  no longer works at HEAD) is printed plainly and no part runs.

It writes nothing, signs nothing and changes no state: a re-check is evidence for the person deciding
whether to ask for a new review. With no TESTS record, no `tests.json` at `R`'s parent, an `R` that is
missing or not in HEAD's history, or nothing to re-check, it says so and runs nothing. C11's limits apply (20 parts, the configured timeout).

**Security.** It runs HEAD's code, which may not have been reviewed, with `R`'s command. It runs only on
an explicit CLI invocation, by a person or by the change's own agent in its own worktree (the agent's
next step names it, §3.5): the UI never triggers it (no POST, no page load), and it must never run in
CI on a fork's head; the docs say so.

The default report stays cheap enough for every page load and every CI run, which is why the re-check
is separate (§7).

## 5. Tests (planned; each must fail with its fix removed)

Signal:
- `TestCodeSinceChanged`: proven; an unclaimed commit changes a proven file, so the signal with that
  commit, `claims nothing`, and the file.
- `TestCodeSinceRestored`: a change and its exact restore, so no signal.
- `TestCodeSinceOtherAreaFile`: a new file elsewhere in the area, so no signal (decision 1).
- `TestCodeSinceEmptyProvenCode`: a change that touched only `specs/` and `.proofbound/`, then an
  unrelated commit: no signal and no whole-tree diff (H1).
- `TestCodeSinceOutOfOrderReviews`: commits A then B claim the change; B's verdict ingested before A's.
  `R` is B, and a later change to B's file lists nothing reviewed as `not reviewed` (H2).
- `TestCodeSinceClaimedNotReviewed`: a later claiming commit with no verdict, so `claims this change,
  not reviewed`; after its SATISFIED verdict `R` moves and the signal clears.
- `TestCodeSinceRevert`: `git revert R`, whose revert line is in the body, so `reverts <R12>`.
- `TestCodeSinceSupersededVerdict`: X SATISFIED then NOT_SATISFIED, its ancestor W SATISFIED later:
  `R` is W, never X.
- `TestCodeSinceSomeProofMissing`: one proof commit missing from the store, so it is dropped with the
  note; all missing, so `proof_commit_missing`.
- `TestCodeSinceNotInRecord`: a commit since that the ledger lacks reads `not in the record`.
- `TestCodeSinceMergeAndRoot`: a claiming merge contributes no paths; a claiming root commit counts its
  files against the empty tree; a claiming commit that is not an ancestor of `R` is left out.
- `TestCodeSinceSameWords` and `TestCodeSinceSlice`: the same-words earlier-revision path and the `Via`
  path carry their own `R` and intent; the parent row and the slice row give one Now item.
- `TestCodeSinceCovering`: a fix-forward proof includes its unit's paths.
- `TestCodeSinceNotInHistory` and `TestCodeSinceCommitMissing`: the two shown outcomes, compute not
  failed.
- `TestCodeSinceLiteralPaths`: a path holding `*` and `[` is matched literally (no pathspec is passed).
- `TestCodeSinceDocsKept`: a proven `docs/api.md` changed later, so the signal (M3).
- `TestCodeSinceTimeRail`: the post-pass runs in the time rail's checkout.
- `TestAgentNextCodeChanged`, `TestPersonStepCodeChanged`, `TestCausesIgnoreCodeSignal`,
  `TestStateClassCodeChanged`, `TestPromiseNotesKeepKept`: every reader of §3.5.
- `TestReportPromisesText`, `TestReportPromisesJSON`: §3.1, exit 0.
- `TestNowCodeChanged`: one item per (intent, `R`), with the re-check command.

Re-check:
- `TestRecheck`: still caught; a weakened test, so `no longer caught`; an edit inside a hunk's context
  after `R`, so `cannot undo at HEAD`, **never silently applied at a stale line**; lines inserted far
  above a hunk, so it applies at an offset and runs; two hunks within six lines reported as one part;
  a covering unit; a failing baseline at HEAD; no TESTS record, a missing `R` and an `R` not in
  history, so nothing runs.

Calibration (Law 9 corollary): a positive control, the content comparison replaced by "always
unchanged", must fail `TestCodeSinceChanged`; a neutral one, an extra commit between `R` and HEAD that
touches only excluded paths, must leave every test passing.

## 6. Payoff (Law 11, DoD 5)

`docs/releases/p8/demo-living-promises.sh`, rerunnable, in a throwaway repository: set up Proofbound,
prove a promise with a signed review, then rewrite its code in an unclaimed commit. `report promises`
shows **PROVEN, code changed since** and names that commit; `--recheck` shows whether the tests still
notice. Then the same command runs on this repository, and the build notes record how many proven
promises carry the signal and through which files. If shared files (lockfiles, generated files)
dominate, that measurement comes back to the owner before Now shows the item, with a recommendation.

## 7. Built for scale (the 2028 shape)

Per compute: one `git rev-list` per distinct proof set (to order `proofCommits` and test which claiming
commits are ancestors), one `commitChanges` per claiming commit (memoized by commit, so shared across
promises and computes), one content diff per distinct (intent, `R`), and one `git log` per changed
proof (capped at 10). Nothing is per promise. The UI's fingerprint cache (CLI-INV-101) keys on HEAD,
so a page load after an unchanged HEAD costs nothing. `report promises --json` is the machine surface:
a CI job or a fleet supervisor can run it after every merge and act on what it lists. That is the hook
P9 needs: the fast lane closes for an agent whose commits that claim nothing changed proven code.

## 8. Not in P8

- No gate: `check`, the PR check and the readiness gate do not change, and no cause wording names the
  code signal. Whether it should block is P9's question.
- No change to the warranty, `warranty verify` or the bundle: a warranty stays a signed statement about
  `R`; the report says whether HEAD still matches it.
- No production signal (deployments are recorded without status or outcome).
- No test attribution in TESTS records (§4, option b): revisit if re-checks prove too slow.
- No change to `report drift`; it stays the spec-side report.

## 9. Contract rows (proposed)

| Row | Contract |
|---|---|
| CLI-INV-141 | For a PROVEN promise, `R` is the newest by ancestry (else latest committer date, said) of the reviewed commits whose own latest same-words v2 verdict on the obligation of its deciding intent (own, same-words, or `Via` slice) is SATISFIED, missing commits dropped with a note (all missing: `proof_commit_missing`); ingestion order never chooses `R`. Proven code: the `commitChanges` paths (no renames; empty tree for a root; nothing for a merge) of the intent's claiming commits that are `R` or its ancestors, plus the covering unit's paths when `auditUnits` at HEAD recovers one for `R`, minus spec folders and trust configuration. Empty proven code gives no signal. |
| CLI-INV-142 | A PROVEN promise carries `code_since_proof` when a proven path's content differs between `R` and HEAD's committed tree, with `proved_at`, `changed_files` (≤20 plus a count), `since` (≤10 commits of `R..HEAD`, full history, each with every relation and any `reverts`; a commit with its own verdict is never called unreviewed), or `proof_not_in_history` / `proof_commit_missing`. The state vocabulary is unchanged. No git command takes a pathspec: path matching is done in-process, never a glob. A `since` commit the ledger lacks reads `not in the record`; reverts are read from the message body. |
| CLI-INV-143 | `report promises [--json]` syncs, prints every change's promises with CLI-INV-142's field, says it reads HEAD's committed tree, and exits 0 whatever it finds. |
| CLI-INV-144 | The Promise map and the time rail show the field; Now lists one `code-changed` item per (intent, `R`); `agentNext` and the person's next step say to re-check then ask for a re-review; `ui_causes` never names the code signal as a cause; `stateClass` gives the label its own class. |
| CLI-INV-145 | `report promises --recheck <change>` runs once per (intent, `R`), with `R`'s unit as `auditUnits` at HEAD recovers it (else the one-commit unit, said), the config from `R`'s first parent, `-U3` patches applied without `--unidiff-zero` to HEAD's exported tree, parts being those hunks labelled at `R`, and prints per part `still caught`, `no longer caught` or `cannot undo at HEAD`; a failing baseline, a missing `R` or an `R` not in history runs nothing; it writes and signs nothing; only an explicit CLI invocation runs it, never the UI. |
| CLI-INV-146 | Cost per compute is bounded as §7 states (nothing per promise); `check`, the warranty and the bundle are unchanged. |
| CLI-INV-147 | `docs/releases/p8/demo-living-promises.sh` proves a promise, changes its code in an unclaimed commit, and shows `report promises` naming that commit. |

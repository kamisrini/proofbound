# Spec: the earned review fast lane (P9)

**Status:** draft 3, 2026-12-07, **accepted for build** after two non-author rounds (Law 11). Round 2
returned NEEDS_WORK with 4 HIGH and 6 MED, all folded in here (marked "round 2"); its LOWs are recorded in
`DEF-P9-SPEC-LOWS-001`, not fixed. Round 1 (non-author) returned NEEDS_WORK: 5 HIGH and 10 MED, all
folded in, plus LOWs L1, L3 and L4. L2 (`earn_after` 5 is a weak bar) is recorded as the owner's
choice: the default stays 5 and a repository may raise it. The owner approved P9 ("okay, approved
these 2. lets go") with one condition: "human still needs visibility to these on review bench, with
option to override". The owner answered the three trust questions on 2026-12-07:
- the verifier key lives in a **protected CI job**;
- **agents sign their commits**;
- lanes are **per agent, repo-wide**.

Decision: `VD-p9-fast-lane-2026-12-07`, which also records the three rules this changes. DoD:
[ROADMAP.md](../../ROADMAP.md) "P9 — The earned review fast lane". Intent: CI-fast-lane-a3k0u6.
**Contract rows (proposed):** CLI-INV-148..158. Budget (Law 11): this is the last non-author spec
round, now spent; one code round follows.

## 0. The problem

**In 2028** generation is nearly free, and agent fleets produce far more changes than people can
review. A rule that every change waits for a person then either stops delivery or turns review into
rubber-stamping. Rubber-stamping is worse than no review, because it still signs. The vision's
answer is that human attention goes only where the evidence is weak or a value judgment is needed
(vision-2028 Law 8). The Governor's trust ratchet does this: autonomy is "expanded mechanically on
witness-verified track record, auto-contracted on incident". Today's surveys already name review as
the top delivery bottleneck. That is the early sign, not the target.

**What must not change:** no actor grades its own work (Law 9, vision Law 2). The fast lane is not
"the agent approves itself". It is an **independent verifier**: a different key and a different model
family, running where the author cannot reach its key. The verifier may sign a review **only** when
the evidence Proofbound already measures says the change is low-risk, and **only** in the direction
of "kept". Everything else still goes to a person, and a person can always override.

**Threat model.** We assume the author agent may be adversarial or prompt-injected. It controls:
- the change's code and tests;
- its own commit messages;
- any file the change touches.

It does not control:
- main's configuration;
- the verifier's key;
- a person's key.

Residual risks, accepted and documented in §11 (round 2 H-a adds the fourth):
- a repository admin can read or replace the CI secret;
- an author who games its own tests games C11 for people too;
- a diff can prompt-inject the verifier into answering Kept. Model-family diversity, spot checks and
  lane closing are the defences, not prevention;
- the change's own code runs the sweep, so it can forge the sweep's outcome (§4.1).

## 1. Keys and the policy: `.proofbound/fast-lane.json` (CLI-INV-148)

**Key names carry their role (round 1 H2).** Keys are declared as today, in `.proofbound/keys/<name>.pub`.
- A name starting `fl-` is a **verifier key**.
- A name starting `ag-` is an **agent key**.

The role is read from the name, never from the policy. So deleting or editing the policy never turns
a verifier or agent key into a person's key. Neither kind ever counts as a person's review anywhere:
- `check`;
- signed reviews (`rowReason`);
- the Audit room;
- the lane's earning.

From P9 on, a key named `fl-…` or `ag-…` that was declared before P9 is treated by its prefix; the
release notes say so.

**Policy.** The fast lane is off unless the policy file exists. It is a **trust input** (§3.1), so it
is read only from a person's version, as `personVersionAt` reads `acceptance.json`. Unknown fields
are refused. An invalid file closes every lane, and the output says why.

```json
{
  "schema": "proofbound.fast-lane.v1",
  "verifiers": [{"key": "fl-ci", "model_family": "openai",
                 "command": ["verifier-agent", "--json"]}],
  "agents": [{"key": "ag-claude", "model_family": "anthropic"}],
  "workflow": ".github/workflows/proofbound-fast-lane.yml",
  "earn_after": 5,
  "max_changed_lines": 200,
  "sample_percent": 10
}
```

- `verifiers`: each entry has:
  - an `fl-` key;
  - its model family, from the closed table (CLI-INV-156);
  - its own agent command (round 1 M5), in the agent reviewer's command format (CLI-INV-80). It is
    not read from `agent-review.json`.
- `agents`: each `ag-` key that signs an agent's commits, and that agent's model family. **The key
  name is the agent's identity** (round 1 H3). Free-text names such as Claude, Copilot or Cursor
  never select a lane or a family.
- `workflow`: the CI workflow that holds the verifier key (§4.1).
- `earn_after`: default 5, minimum 2.
- `max_changed_lines`: default 200, maximum 1000.
- `sample_percent`: default 10, range 0..100. At 0 the Audit room says "no spot checks".

## 2. An agent's lane (CLI-INV-149)

A lane belongs to an **agent key**. Signatures are verified by a new helper,
`signaturesAt(ctx, root, keysRev, revs)`, which generalizes `commitSignatures` (that one checks only
base..HEAD against HEAD's keys). It checks any range against the keys declared at `keysRev`. A lane
is computed at a point `X` (for a seal, `X` = `S`), and it uses `X`'s keys for the whole history
(round 2 M-a).

- **Earning** needs both of these: the commit's signature verifies against the `ag-` key, **and** the
  commit names a coding agent (`commitHasAgent`).
- **Closing** needs the signature alone (round 2 H-b). An `ag-`-signed commit that leaves out the
  agent marker still takes its NEEDS_WORK, its reverts and its overrides.
- **Unattributed agent work closes lanes (round 2 H-b).** While a policy exists, take a commit that
  names a coding agent but is unsigned, or signed by an undeclared key. A person's NEEDS_WORK,
  rejection or revert on that commit is a closing event for every lane whose declared family matches
  the commit's marker, through the family table (CLI-INV-156: `claude`/`anthropic.com` → anthropic,
  `codex`/`openai` → openai, `gemini` → google). A marker with no family (Copilot, Cursor, Devin,
  Aider, Windsurf, `[bot]`, Amazon Q) closes **every** lane. So an agent cannot hide its risky work by
  dropping the signature or the marker.

A commit that is not `ag-`-signed and agent-named belongs to no lane, and it is never eligible. A lane is computed from the repository, never
stored, so nobody can set it.

**History it reads (round 1 H5).** The lane reads every review verdict blob that was ever committed
in a commit reachable from the point it is computed at, including blobs later deleted or rewritten.
It lists them with `git log --full-history` over the verdicts directory, and it adds every spot check
and override. A NEEDS_WORK verdict deleted from the tree therefore still closes the lane.
**Verifying a historical verdict (round 2 M-b).** `rowReason` reads only HEAD entries, so the lane
pairs each historical `OV-*.md` blob with its `.sig` from the **same commit**. It checks the signing key
as declared at that commit's first parent, with independence from that commit's roles. The safe
direction decides doubt: an unverifiable NEEDS_WORK or rejection still **closes**, and an unverifiable
ACCEPTABLE never **earns**.
**Limitation, stated in the docs:** a verdict committed only on a branch that was never merged, nor
carried into a squash, is not seen.

**Order (round 1 M6).** Reviews are ordered by the reviewed commit's position in first-parent
history. Ties are broken by the order in which the verdict blob first appeared.

**Three separate rule sets (round 1 M2):**
- **Earning.** These verdicts count: a counting person's verdict on one of the agent's commits. That
  means a non-`fl-`, non-`ag-` key, declared at the base and independent of the commit, as
  `rowReason` counts today.
- **Closing.** These verdicts count: a signed verdict by any declared person's key, independent or
  not. A co-author's NEEDS_WORK on its own commit closes the lane, which is the safe direction.
- **Voiding a fast-lane verdict:** §5.

**Open** when the latest `earn_after` earning verdicts in that order are all ACCEPTABLE, with no
rejected out-of-area line and no rejected uncaught part, **and** no closing event is newer than the
oldest of them. "Consecutive" means exactly this: the latest N, with nothing bad since the first of
them.

**Closing events.** Each is named in the reason and dated by the commit that brings it into history:
1. a person's verdict on one of the agent's commits is NEEDS_WORK, or rejects a line or a part;
2. a person **overrides** a fast-lane verdict on one of its commits and disagrees on any promise (§5);
3. a spot check (§6) disagrees with a fast-lane verdict;
4. a promise proven on its claiming commits reads **PROVEN, code changed since** (P8) through a commit
   by the same agent key that **claims nothing**. It changed proven code outside any task. This is
   computed at the point the lane is computed (round 1 M7);
5. a commit **reverts** one of the agent's commits: its body carries git's `This reverts commit <sha>.`
   It is not by the same agent key, and it is a person's commit or carries a person's verdict
   (round 1 M7).

**Paused** (not closed) when 2 or more spot checks of its commits are unchecked (round 1 M1). The
lane earns no new seals until a person checks them.

**Reopening.** A closed lane reopens only after `earn_after` fresh earning verdicts, all newer than the
latest closing event.

**Decision 1, lane scope** (owner, 2026-12-07): one lane per agent key for the whole repository, not
per area. Revisit trigger: §10.

## 3. Which changes may take the lane (CLI-INV-150)

The fast lane reviews one **unit**: a claiming commit, or a fix-forward unit as `auditUnits` recovers
it. For a unit, every commit in it must satisfy what follows, and every agent in it must have an
open, unpaused lane (round 1 M6). A commit that claims several intents gets one verdict per intent,
and every one must be Kept.

A unit is **eligible** only when all of the following hold. Each is recomputed from the repository
and its records, never taken from the verifier's word.

### 3.1 Trust inputs are pinned (round 1 H1)

The **trust inputs** are:
- everything under `.proofbound/` (the policy, `tests.json`, `agent-review.json`, `acceptance.json`
  and keys);
- everything under the CI workflows directory and `gates/`;
- `.claude/` settings;
- every agent-instruction file (CLI-INV-83);
- the declared area of the change's intent (`scope.paths`).

Let three **pinned points** be:
- `P`, the unit's oldest commit's parent;
- `B`, the base the CI job ran against (recorded in the FL record, §4);
- `S`, the commit that adds the FL record.

The unit is eligible only when **every trust input is byte-identical at `P`, `B` and `S`**, and
**each is a person's version at `S`**, meaning a fast-lane variant of `personVersionAt` returns that
same blob. That variant skips commits that name an agent **and** commits signed by any `ag-` or `fl-`
key (round 2 M-f: the marker alone is self-declared). The area-setter guard uses the same rule. No commit in
the unit, or in `B..S`, touches a trust input. The area must also pass the existing area-setter guard:
a person set it, not the author agent.

### 3.2 The evidence

1. **Tests can fail** (C11):
   - `tests.json` exists at `P`;
   - the baseline passes;
   - undoing the whole change is caught;
   - **every** part is `caught`: no `not caught`, no `not run`, no `undo failed`, and no part past
     the 20th.
2. **Inside its area** (C10): the intent declares `scope.paths` and no line falls outside it.
3. **Small and plain (round 1 M3).** Lines are counted as the sum of added plus removed lines from
   `git diff --numstat --no-renames P <unit tip>`, tests included. It must be at most
   `max_changed_lines`, and at least one code part must exist. The unit is not eligible if any of
   these appear:
   - a binary file, a mode change, a symlink, a submodule or a deleted file;
   - **any removed line outside the code parts the sweep covered**, such as a removed test line.
     Tests may grow and never shrink in the lane.
4. **Every promise is clear:** each target obligation already has a counting VERIFIABLE requirement
   review, either a person's or carried by CLI-INV-111. The verifier never judges clarity.
5. **No business sign-off is pending.** When `acceptance.json` requires acceptance, the fast lane may
   still review the code, but the change waits for the spec owner, exactly as today.

**Decision 2, facts not a risk score.** Each condition is a fact the record holds and `check` can
recompute. There are no weights and no model judging the risk of its own work. A unit is eligible or
not, and the reason it is not is one sentence.

## 4. The fast-lane review (CLI-INV-151, CLI-INV-152)

### 4.1 Where it runs (round 1 H4, round 2 H-a)

The verifier key is a protected CI secret, used only by `workflow`, which always runs **main's** copy.
A change that touches the workflow is not eligible (§3.1). The run is split into **three jobs on fresh
runners**. Steps in one job share a filesystem, processes, `$GITHUB_ENV`, `$GITHUB_PATH` and the
token, so a step is not a boundary.

1. **sweep**: an unprivileged `pull_request` job with no secrets. It runs `review draft`'s C10/C11/C12
   on the unit inside a nested sandbox: a separate user or container, no network, and an outcome
   directory the sandbox cannot write. The job uploads the outcome, bound to the unit's commit ids, as
   an artifact.
2. **verify**: a `workflow_run` job holding only the model API secret, never the `fl-` key. It never
   checks out the change as a working tree: it reads the diff from git objects. It runs
   `proofbound review fast-lane <unit> --answers-out <file>`, which:
   - computes eligibility, using the sweep outcome;
   - runs the verifier's `command` on the draft's questions, with the diff as data in the draft's
     existing untrusted-data framing;
   - uploads the answers.
3. **seal**: a `workflow_run` job holding only the `fl-` key. It runs no model and none of the
   change's code. It runs `proofbound review fast-lane <unit> --seal <file>` with main's proofbound
   binary, and re-derives eligibility, lane and independence itself. It takes only two things on
   trust: the sweep outcome and the answers, each bound to the commit ids.

**What stays trusted, stated in §11.** The sweep outcome comes from running the change's own code. A
malicious change can therefore forge "every part caught", even inside the sandbox, by gaming the test
command. Prompt injection can likewise shape the answers. Neither can reach the `fl-` key.

What Proofbound verifies about custody is recorded, not proved. The FL record names:
- the CI run ids;
- `workflow`'s blob at `B`, which must equal the blob in the policy's person's version.

The payoff ships a sample workflow under `docs/releases/p9/`.

### 4.2 What it does

1. **Not eligible:** prints why, writes nothing, exits **2** (round 1 L3: exit codes are distinct).
2. **Independence** (CLI-INV-152). It refuses unless all of these hold:
   - the `fl-` key is none of the unit's roles (author, co-authors, agents, signer, spec owners:
     `commitRoles`);
   - the verifier's family differs from every unit agent's declared family;
   - no session id in the unit's PROV records is the verifier's session (round 1 L4).
   A refusal exits **4**.
3. **The reply (round 1 M4, M5).** The reply must:
   - answer every question the draft asks, with no question missing and none extra;
   - give overall `ready` and Seen `all`;
   - report a model whose name maps through the family table to the verifier's declared family.
   Anything else is a **decline**. Prompt injection is named in the docs as the residual risk that
   §6's spot checks and §2's closing exist for.
4. **It seals only "Kept".** If every promise is Kept, the seal step signs, with the `fl-` key:
   - the unit's **TESTS and AREA records**, written by the seal step itself from the sweep outcome
     (round 2 M-c). It **refuses** (exit 2) if either already exists for the unit, so an agent cannot
     commit its own records ahead of CI. A PROV record, when present, is read as data for the session
     check and its digest is recorded, whoever signed it;
   - a v2 verdict: ACCEPTABLE, every obligation SATISFIED;
   - `FL-<commit12>.json` (`proofbound.fast-lane-record.v1`), which holds:
     - the unit's commits, `B`, the CI run id and the workflow blob;
     - the verifier key and family, the reported model, and the command;
     - the digests of the TESTS, AREA and PROV records it relied on;
     - the answers and their reasons;
     - the **sample signature** (§6).
   It exits **0**.
5. **It never seals "not kept".** Any other reply (Not kept, Inconclusive, unreadable, a timeout)
   writes nothing signed and exits **3**, printing the answers. A person reviews the change, and Now
   says the fast lane declined and why. The fast lane can only speed up "yes". It can never block,
   and it never records a failure in a person's place.

The records are committed like any review: the CI job pushes them to the pull-request branch. Errors
exit 1.

## 5. What counts, and overrides (CLI-INV-153, CLI-INV-154)

`check` (and so the PR check, the warranty and the bundle) counts a fast-lane verdict only when all of
these hold:
- its key is an `fl-` key listed as a verifier in the policy's person's version at `S`, and declared
  at `B`;
- its FL record exists at HEAD, verifies with the same key, and names this unit;
- the TESTS, AREA and PROV records whose digests the FL record holds are still at HEAD, unchanged, and
  the TESTS and AREA records are signed by the same `fl-` key (round 2 M-c);
- **nothing came after the seal (round 2 H-c).** Every commit in the check's base..HEAD is a commit of
  a sealed unit, an `S`, or a merge of the base. Otherwise the reason is "commits after the fast-lane
  seal; ask a person";
- eligibility (§3) and independence (§4.2) hold **at the pinned points recorded in the FL record**.
  Trust inputs changed later on main do not void merged fast-lane verdicts;
- the lane was open and unpaused **as computed at `S`**;
- **no non-`fl-` key has signed a verdict on the same commit.** Any such verdict **voids** the
  fast-lane verdict, whatever its outcome and whichever came first. A person's verdict always
  outranks the fast lane. The voiding verdict then counts, or not, by the normal rules.

When a fast-lane verdict does not count, the check's reason says why and ends "ask a person to review
it".

**The existing signed-reviews loop (round 2 M-d).** `signedReviewsReason`'s F1 loop judges every
verdict changed in the range with `rowReason`. In that loop, an `fl-`-signed verdict is routed to the
rules above instead. Without this, a merged fast-lane verdict would fail `rowReason`, which never
counts `fl-` as a person, and block its own commit.

**After merge (round 1 M2).** A closing event that lands after `S` does not void earlier fast-lane
verdicts. Instead it **flags** each of that agent's fast-lane verdicts since the lane's last opening
as "sealed by a lane since closed" on the Review bench and in the Audit room. That is where a person
looks next.

**Override** (the owner's condition): on the Review bench, a person opens any fast-lane commit and
sees the verifier's evidence and answers. They review it with the normal bench, with the verifier's
answers shown beside each question, as the agent reviewer's are today, and never pre-selected.
Sealing records a normal person's verdict, which governs. If it differs from the fast lane's on any
promise, that is closing event 2. An agreeing override closes nothing and counts as a spot check
that agreed.

## 6. Visibility: nothing happens out of sight (CLI-INV-155)

- **Review bench**: a "Fast lane" section lists every fast-lane commit, newest first, with:
  - its verifier and family;
  - the eligibility facts and the answers;
  - any "sealed by a lane since closed" flag;
  - **Override: review it yourself**.
- **Spot checks (round 1 M1, round 2 H-d).** The FL record holds the verifier's ed25519 signature over
  `proofbound.fast-lane.sample.v1 ‖ agent key ‖ intent id ‖ sorted obligation ids`. It is **not** over
  a commit id, which the author could re-roll by amending. Ed25519 is deterministic, so the same work
  always gets the same selection, and neither the author nor the verifier can choose it. A unit is selected when the first four bytes of the signature, read as a big-endian
  integer mod 10000, are below `sample_percent × 100`. `check` re-verifies the signature. Selected
  units show on Now as "spot-check this fast-lane review", with the bench link. A spot check is a
  person's verdict on the unit, and it agrees or overrides as §5 says. Unchecked spot checks:
  - are open exceptions in the Audit room;
  - pause the lane at 2 (§2).
- **Audit room**: a control row counts reviews by kind (person, fast lane, overridden, spot-checked)
  and lists every agent key's lane: open, paused or closed, why, and since when.
- **`proofbound report agents`** adds each agent key's lane and its fast-lane counts, in `--json`
  too.
- **Warranty v3 (round 1 M8).** `proofbound.warranty.v3` adds to each review its `kind` (`person` or
  `fast-lane`). A fast-lane review also carries the verifier key, the family and the FL record digest.
  The kind is derived from the key's prefix plus a verifying FL record, never from a field the signer
  chose. v1 and v2 warranties still verify unchanged. `warranty verify` prints the kind, so a buyer
  sees which promises no person read. v3 lives in the warranty package and gets its own row,
  **W-INV-16**: the body shape, the domain tag, and v1 and v2 still verifying (round 2 M-e).

## 7. Built for 2028 volume

- Eligibility reuses records the draft already produces. The lane is memoized per (agent key, point).
- Fast-lane reviews are grouped on the bench and Now. Only spot checks and declines appear one per
  item.
- `report agents --json` and `check --json` expose lane state for a fleet supervisor.

## 8. Tests (planned; each must fail with its fix removed)

- `TestFastLanePolicy`:
  - off without the file;
  - invalid closes every lane;
  - an agent's version of the file is ignored;
  - an unknown family is refused.
- `TestKeyRolesByPrefix`:
  - `fl-` and `ag-` keys never count as a person's review;
  - **deleting `fast-lane.json` at HEAD does not make an `fl-` verdict count as a person's** (H2).
- `TestLaneAgentBySignature` (H3):
  - an unsigned agent commit, a person-signed agent commit, an `ag-`-signed commit naming no agent,
    and a commit by an undeclared key each belong to no lane;
  - a unit with two agents needs both lanes open.
- `TestLaneOpens`, `TestLaneCloses` (each of the five events), `TestLanePaused`, `TestLaneReopens`.
- `TestLaneHistoryDeletedVerdict` (H5): a NEEDS_WORK verdict committed and then deleted still closes
  the lane.
- `TestLaneOrderConsecutive` (M6): an older ACCEPTABLE verdict ingested after a newer NEEDS_WORK does
  not reopen the lane.
- `TestEligibilityTrustInputs` (H1): one test for each trust input, changed at `B`, at `S` or by an
  agent's version, gives its reason. The area set by the agent is refused.
- `TestEligibility`: every condition in §3.2 fails alone and gives its reason, including a binary
  file, a removed test line, the 201st line and no code part.
- `TestFastLaneSealsKeptOnly`:
  - all Kept seals, exit 0;
  - Not kept, Inconclusive, bad output, a missing answer, Seen not `all`, a wrong-family model and a
    timeout each write nothing and exit 3;
  - not eligible exits 2; not independent exits 4.
- `TestFastLaneIndependence`:
  - the verifier as author, co-author, agent, signer or owner refuses;
  - same family refuses;
  - the same session refuses.
- `TestSealNeverRunsChange` (H4): the verify and seal steps, given a unit whose build or hooks would
  write a marker file, leave no marker.
- `TestLaneClosedByUnattributed` (H-b): a person's NEEDS_WORK on an unsigned `claude`-named commit
  closes the anthropic lane; one on a `cursor`-named commit closes every lane; an `ag-`-signed commit
  without a marker still closes its lane.
- `TestHistoricalVerdictVerify` (M-b): a deleted verdict with a valid `.sig` counts in either
  direction; an unverifiable NEEDS_WORK closes; an unverifiable ACCEPTABLE does not earn.
- `TestPersonVersionSkipsAgentSigned` (M-f): an `ag-`-signed trust-input edit with no marker is not a
  person's version.
- `TestSealWritesOwnRecords` (M-c): a pre-existing TESTS or AREA record for the unit refuses the seal.
- `TestCheckCountsFastLane`:
  - counts with everything in place;
  - stops when the FL record is missing or forged, a digested record changed, the key is not a
    verifier, or the lane was closed at `S`;
  - **still counts after a later person edit to `tests.json` on main**;
  - stops when an unsealed commit follows `S` in the range (H-c);
  - the signed-reviews F1 loop does not block the commit carrying the merged fast-lane verdict (M-d).
- `TestNonVerifierVoids`: any non-`fl-` verdict voids the fast-lane verdict, in both orders.
- `TestClosedLaterFlags`: a closing event after `S` flags, never voids.
- `TestSpotCheckSample` (M1):
  - over 1000 synthetic intent ids at 10%, the selected share is within 7..13%;
  - amending the unit's commits does not change the selection (round 2 H-d);
  - at 0 none are selected; at 100 all are;
  - a forged sample signature fails `check`.
- `TestWarrantyV3Kind`: export and verify name the kind; v2 still verifies.
- `TestBenchFastLane`: the section lists evidence, flags and the override path.
- **Calibration (round 1 L1):**
  - positive controls, each of which must fail its test:
    - eligibility forced to true fails `TestEligibility`;
    - prefix roles ignored fails `TestKeyRolesByPrefix`;
    - the history read without `--full-history` fails `TestLaneHistoryDeletedVerdict`;
  - neutral controls, each of which must leave every test passing:
    - `sample_percent` changed from 10 to 11 on a fixture whose selection does not change;
    - reordering `verifiers` in the policy.

## 9. Payoff (Law 11, round 1 M10)

`docs/releases/p9/demo-fast-lane.sh` runs in a throwaway clone of a real public repository with a
`tests.json` (the README names it). Its fixture keys are labelled demo keys. Its verifier command is a
deterministic stub with no model cost, and the README shows the real CI configuration and the sample
workflow. Each step asserts its output:

1. A policy with `earn_after: 2`. An `ag-` agent signs two changes and a person reviews them; the
   lane opens.
2. A small, fully caught, in-area change is sealed by `review fast-lane`. `check` says WARRANTED, and
   the warranty names the review as fast-lane.
3. A change with an uncaught part exits 2: "goes to a person".
4. A change carrying a **planted defect**: the stub declines it (exit 3) and nothing is sealed.
5. A change that edits `tests.json` exits 2 with the trust-input reason.
6. A person **overrides a fast-lane review on the Review bench** with Not kept. `check` follows the
   person, and the agent's lane closes with the reason.

## 10. Not in P9

- Per-area lanes (decision 1). Revisit when any agent key has 20 or more person-reviewed changes.
- Auto-merge. The fast lane makes a change WARRANTED; merging stays the repository's own rule.
- Staking, slashing and verifier markets (the vision's Trust Engine): later.
- The fast lane judging clarity, business acceptance or any value judgment.
- Running `--recheck` (P8) automatically. Closing event 4 uses P8's signal, not a re-check.

## 11. Residual risks (documented, not fixed)

- A repository admin can read or replace the CI secret, or edit the workflow on main. Custody is
  recorded (run id, workflow blob), not proved.
- An author that games its own tests games C11 for people too. The fast lane adds the verifier's
  reading of the diff, spot checks and lane closing.
- A diff can prompt-inject the verifier. Family diversity reduces correlated failure, and spot checks
  and closing bound the damage.
- Verdicts that exist only on unmerged branches are invisible to the lane (§2).
- The change's own code runs the sweep and can forge its outcome. This is a different risk from an
  author gaming its own tests: the sandbox stops it reaching the key, not lying about the result (§4.1).

## 12. Contract rows (proposed)

| Row | Contract |
|---|---|
| CLI-INV-148 | `fl-` keys are verifier keys and `ag-` keys agent keys, by name alone, and neither ever counts as a person's review. The policy (`proofbound.fast-lane.v1`: verifiers with family and command, agents with family, workflow, `earn_after` ≥2, `max_changed_lines` ≤1000, `sample_percent` 0..100) is read only from a person's version, is off when absent, and closes every lane when invalid. |
| CLI-INV-149 | A lane belongs to an `ag-` key. Earning needs the key's signature plus the agent marker; closing needs the signature alone, and a person's NEEDS_WORK, rejection or revert on an unsigned or undeclared-signed agent-named commit closes the lanes of the marker's family, or every lane when the marker has none. Signatures are verified with `signaturesAt` against the keys at the point the lane is computed. It is computed from every verdict blob ever committed in reachable history, each verified with its same-commit `.sig` and the key at that commit's parent (an unverifiable NEEDS_WORK closes; an unverifiable ACCEPTABLE never earns), plus spot checks and overrides, in first-parent order. It opens on the latest `earn_after` counting person verdicts all being ACCEPTABLE with no closing event newer than the oldest. It closes on any of five events: a person's NEEDS_WORK or rejection, a disagreeing override, a disagreeing spot check, a P8 code-changed-since through its own unclaimed commit, or another party's revert. It pauses at 2 unchecked spot checks, and reopens only on fresh verdicts. |
| CLI-INV-150 | A unit is eligible only when every agent's lane is open and unpaused, and every trust input is byte-identical at `P`, `B` and `S` and is a person's version at `S` (skipping agent-named and `ag-`/`fl-`-signed commits), with the area set by a person by the same rule. Also: C11 catches every part with a passing baseline and whole-change undo; no line is outside the area; added plus removed lines, tests included, are at most the limit, with at least one code part; and there is no binary, mode, symlink, submodule, deletion or removed line outside covered code parts. Every target obligation must have a counting VERIFIABLE review. |
| CLI-INV-151 | `review fast-lane` exits 2 when not eligible, 4 when not independent, and 3 on any reply other than every question answered Kept, overall `ready`, Seen `all`, and a model of the declared family. Only then does the seal step, which never runs the change's code, sign the unit's TESTS and AREA records (refusing if either exists), an ACCEPTABLE v2 verdict and an FL record with the `fl-` key, and exit 0. It never seals any other outcome. |
| CLI-INV-152 | The verifier key is none of the unit's roles, its family differs from every unit agent's declared family, and no unit session is the verifier's. |
| CLI-INV-153 | `check` counts a fast-lane verdict only when: the `fl-` key is in the person's policy at `S` and declared at `B`; the FL record verifies; its digested records are unchanged at HEAD, with TESTS and AREA signed by that `fl-` key; every commit in the range is a sealed unit's, an `S` or a base merge; eligibility and independence hold at the recorded points; the lane was open at `S`; and no non-`fl-` key has signed a verdict on the commit. A closing event after `S` flags the verdict and never voids it. The signed-reviews F1 loop routes `fl-` verdicts to these rules. |
| CLI-INV-154 | A person's verdict on a fast-lane commit governs in either order. One that disagrees on any promise closes the author agent's lane; one that agrees counts as an agreeing spot check. |
| CLI-INV-155 | The Review bench lists fast-lane reviews with evidence, flags and an override. Spot checks are selected from the verifier's deterministic signature over the agent key, intent id and sorted obligation ids, re-verified by `check`, shown on Now, and listed as Audit room exceptions while unchecked. The Audit room and `report agents` show lanes and counts. `proofbound.warranty.v3` names each review's kind and verifier, derived from the key prefix and FL record; v1 and v2 still verify. |
| CLI-INV-156 | The model-family table (families and model-name prefixes) is in code and tested; adding a family is a code change. |
| CLI-INV-157 | The sweep runs in an unprivileged job in a nested sandbox; verify (model secret only) and seal (`fl-` key only) run in separate fresh `workflow_run` jobs that never execute the change's code; seal runs main's binary and takes only the sweep outcome and the answers, bound to the commit ids. The FL record names the CI run and the workflow blob at `B`, which equals the policy's workflow blob. |
| CLI-INV-158 | `docs/releases/p9/demo-fast-lane.sh` shows, on a clone of a real repository: a lane opening, a fast-lane WARRANTED, a refusal, a planted defect declined, a trust-input change refused, and a person's override on the bench closing the lane. |

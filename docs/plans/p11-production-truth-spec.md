# Spec: production truth (P11)

**Status:** draft 1, 2026-12-09, before non-author review (at most two rounds, Law 11). Decision:
`VD-p11-production-truth-2026-12-09` (the owner chose 1A, 2A and 3). DoD: [ROADMAP.md](../../ROADMAP.md)
"P11 — Production truth". Intent: CI-production-truth-v4zcdx. **Contract rows (proposed):**
CLI-INV-169..176.

## 0. The problem

**In 2028** agent fleets ship continuously. A warranty that speaks only about review and tests never
hears that its code took production down. P8 watches the code after the merge; nothing watches the
running system. "Done" is not a terminal state (vision-2028), and reality is the final verifier.

**What P11 adds:**
- signed **outcome records**: a deploy, a failed deploy, a rollback or an incident;
- **suspects**: the claiming changes a bad outcome could have come from;
- a person's **attribution**, which marks the responsible change's promises NOT KEPT in production
  and closes its agent's lane;
- **overrides** in both directions, by a person.

**What must not change:**
- No actor grades its own work (Law 9). Neither the author of a change nor an `ops-` key ever
  attributes, dismisses or withdraws an outcome on that change.
- An outcome alone never breaks a promise. Only an attribution does (decision 2A), apart from the one
  narrow automatic case in §4.3.
- Everything is computed from the repository and verifies offline. Proofbound never calls a deploy
  system's API when it computes.
- Without `.proofbound/outcomes.json`, nothing in this spec runs, and every output is byte-identical
  to P10's.

## 1. The policy and the `ops-` key (CLI-INV-169)

**Key role by prefix**, as P9 does for `fl-` and `ag-`: a key declared in `.proofbound/keys/` whose
name starts with `ops-` is an **outcome key**. It may sign outcome records and nothing else counts
from it. It is never a person's review anywhere (`isMachineKey` gains `ops-`): `check`, signed
reviews, the Audit room, lane earning, precedents. A key named `ops-…` declared before P11 is treated
by its prefix; the release notes say so.

**Policy: `.proofbound/outcomes.json`.** It is a **trust input**: read only from a person's version,
as `personVersionAt` reads `acceptance.json`, and `trustPath` covers it, so a change that edits it is
never fast-lane eligible. Unknown fields are refused. An invalid file is reported by every command
that reads outcomes, and outcomes are then ignored (said in the output) while every lane is paused,
which is the safe direction.

```json
{
  "schema": "proofbound.outcomes.v1",
  "branch": "proofbound-outcomes",
  "environments": ["production"],
  "auto_attribute": false
}
```

- `branch`: the outcome log's branch (§2). Default `proofbound-outcomes`. A valid branch name that is
  not the repository's default branch.
- `environments`: the environments that count, a non-empty list of names (`[a-z0-9][a-z0-9._-]{0,62}`).
  An outcome in any other environment is recorded but ignored, and shown as ignored.
- `auto_attribute`: whether an `ops-`-signed outcome that names a commit may attribute automatically
  (§4.3). Default false. A person-signed outcome never needs this flag.

## 2. The outcome log (CLI-INV-170)

**Where the records live.** Decision 1A says outcome records are committed to the repository. A
deploy job cannot normally push to a protected default branch, and one commit per deploy on `main`
would be noise. So the records live on **their own branch**, `branch`, an orphan branch that holds
only `outcomes/*.json` files. It is in the repository, it is pushed and fetched like any branch, and
it verifies offline. This is how the spec reads decision 1A; the decision's "dedicated ref" revisit
trigger is met from the start, and the VD gets a dated amendment when the spec is accepted.

**Which copy is read.** Every reader uses, in order: `refs/remotes/origin/<branch>` when it exists,
else `refs/heads/<branch>`. Readers never fetch. The sample workflows fetch the branch first. With
the policy present and neither ref present, the output says "outcome log not present: fetch
<branch>". Outcomes are then empty, and §5's fast lane refuses.

**Order.** Records are ordered by the first-parent history of the log branch, oldest first. Records
added in the same commit are ordered by file name. The log is read with `git log --full-history` over
`outcomes/`, so **deleting a record from the branch tip never erases it**, as P9 reads verdicts. A
force-push that rewrites the branch does erase it: §9 states this, and the docs tell people to protect
the branch against force-pushes.

**Verification.** A record counts at a point `X` (a commit of the default branch's history, normally
HEAD) only when its embedded signature (`signRecord`/`verifyRecord`, as AREA, TESTS, waivers and
precedents are signed) verifies with a key declared in `X`'s tree, of the role its kind allows (§3).
A record that does not verify is listed by `report outcomes` as "does not verify: <why>" and counts
for nothing.

**Writing.** Every `record` command (§3) writes the file without a working tree:
`hash-object`, a new tree from the log tip's tree plus the file, `commit-tree` on the tip (an orphan
root when the branch does not exist), then `update-ref refs/heads/<branch>` guarded by the old value.
With `--push` it pushes the branch. A rejected push fetches, rebuilds the commit on the new tip and
retries, up to 5 times. Records are separate files, so the retry never conflicts. Never a force-push.

## 3. Records (CLI-INV-171)

All records are JSON, signed with the embedded signature, and named `outcomes/<prefix>-<digest12>.json`.
`digest12` is the first 12 hex characters of the sha256 of the unsigned body, so a name never
collides and never depends on a clock. The local clock is never trusted: a record's **recorded time**
is the committer date of the log commit that added it, read when it is used.

### 3.1 Outcome: `OC-*` (`proofbound.outcome.v1`)

```
proofbound record outcome --kind deployed|deploy_failed|rolled_back|incident
    --env <name> --commit <sha> [--blame <sha>]
    [--source <system> --source-id <id> [--source-url <url>]] [--reason <text>] [--key <name>] [--push]
```

Fields: `kind`, `environment`, `commit`, `blame` (optional), `source` (`system`, `id`, `url`;
informational), `reason`, `by` (the key name).
- `commit` is the commit that was running or being deployed: for `deployed` and `deploy_failed`,
  the commit deployed; for `rolled_back`, the commit rolled back **from**; for `incident`, the commit
  running when the incident started.
- `blame` names a commit the reporter believes caused it. It is used only by §4.3.
- Signed by an `ops-` key or a person's key. Never `ag-` or `fl-`.
- `record outcome` refuses an `--env` the policy does not list, an unknown commit, and a `--blame`
  that is not an ancestor of (or equal to) `commit`.

### 3.2 Attribution: `AT-*` (`proofbound.attribution.v1`)

```
proofbound record attribution <OC-id> --commit <sha> [--promise <O-id>]... --reason <text> [--push]
```

Fields: `outcome` (the outcome record's digest), `commit` (the responsible commit), `promises`
(empty means every promise of every change the commit claims), `reason`, `by`.
- Signed by a person's key that is **none of the commit's roles** (`commitRoles`: author, co-authors,
  agents, signer, plus the spec owners of the changes it claims). The author never attributes or
  clears its own work (Law 9).
- `commit` must be an ancestor of (or equal to) the outcome's `commit`. When it is outside the
  suspect range (§4.1), the command says so and asks for `--outside-range`. The person is
  accountable for that choice, and the record keeps the flag.
- A reason is required, checked by `checkReason` (CLI-INV-136).

### 3.3 Dismissal: `DM-*` (`proofbound.dismissal.v1`)

```
proofbound record dismissal <OC-id> --commit <sha> --reason <text> [--push]
```

"Not this change." It clears one suspect of one outcome. Same signer rule as an attribution.

### 3.4 Withdrawal: `WD-*` (`proofbound.withdrawal.v1`)

```
proofbound record withdrawal <AT-id or OC-id> --reason <text> [--push]
```

- It names an attribution's digest, or an automatic attribution's outcome digest (§4.3), and voids
  it.
- Same signer rule, against the attributed commit's roles. The withdrawal need not come from the
  person who attributed.
- **Re-attributing** is a withdrawal plus a new attribution.

**Nothing is ever deleted or edited.** Every record stays in the log's history, and `report outcomes`
lists them all.

## 4. What an outcome means (CLI-INV-172)

Everything here is computed at a point `X`, from `X`'s history plus the log, never stored.

### 4.1 Bad outcomes and their suspects

A **bad outcome** is a counting `deploy_failed`, `rolled_back` or `incident` outcome whose `commit`,
`D`, is in `X`'s history.

**Its base `G`** is the `commit` of the latest counting `deployed` outcome in the same environment
that comes earlier in log order and whose `commit` is a **strict** ancestor of `D`. This is strict so
that an incident on a commit that deployed fine still looks back past its own deploy.

**Its range** is `git rev-list G..D`, every commit including merges' sides, with no pathspec. With
no `G` the range is `D` alone, and the output says "no earlier deploy of <env> recorded; only <D12>
is suspected".

**Its suspects** are the range's commits that claim a change (the ledger at `X`). The range's
unclaimed code commits (CLI-INV-33's rule) are listed as "unclaimed code in the range": they have no
promise to break, but they can still be attributed (§4.2).

**A suspect is open** while three things hold:
- the outcome has no live attribution;
- no live dismissal names that suspect for that outcome;
- it is in `X`'s history.

An outcome with a live attribution has no open suspects: it is explained. Withdrawing the attribution
reopens them.

### 4.2 Live attributions

An attribution is **live** at `X` when all of these hold:
- it counts (§2);
- its outcome counts and is bad;
- its `commit` is in `X`'s history;
- no counting withdrawal of its digest exists anywhere in the log.

An attribution on a commit that claims no change breaks no promise. It still closes the lane of the
`ag-` key that signed the commit (§5).

### 4.3 Automatic attribution (decision 2A's narrow case)

A bad outcome with `blame` `B` is attributed by itself to `B`, with no attribution record, when all
of these hold:
- it is signed by a person's key that is none of `B`'s roles, **or** by an `ops-` key while the
  policy says `auto_attribute: true`;
- `B` is in the outcome's range;
- the range holds **exactly one** suspect, and it is `B`, or `B` is that suspect's only claiming
  commit.

Otherwise `blame` is shown as the reporter's belief, beside the suspects, and attributes nothing.
Withdrawing an automatic attribution is a withdrawal naming the outcome's digest.

### 4.4 Promises

`fillProduction` is a post-pass after `fillCodeSince` (P8), equally pure given its inputs. For each
live attribution on commit `C`, every promise it names, of every change `C` claims, reads **NOT KEPT**
with a `production` field: outcome kind, environment, `D`, recorded time, attributor, reason,
attribution digest. The exception is a fix-forward proof: the promise's latest deciding verdict is
SATISFIED on a reviewed commit `F` that has `C` as a **strict** ancestor. The promise then keeps its
state, PROVEN, with the note "fixed after a production failure (<OC12>)". A fix proven after the
failure restores the promise; nothing else does, except a withdrawal.

A PROVEN promise whose change has a claiming commit that is an **open suspect** carries the label
**PROVEN, suspect in production**. Like P8's label, it sits beside the state, and the state vocabulary
does not change. The text label for a promise broken in production is **NOT KEPT (production)**.

**Precedents (P10).** A precedent's promise no longer holds when that promise reads NOT KEPT
(production) at `X`. This needs no change to P10: liveness reads the promise state. A withdrawal
revives it, because nothing was ever recorded as NOT_SATISFIED.

### 4.5 `check`

In `check`'s range, a claiming commit with a live attribution is **BLOCKED** with the fixed reason
prefix `not kept in production:` followed by `<kind> in <env> at <D12> (<OC12>), attributed by <name>:
<reason>`. It is fixable like a NOT KEPT review: a fix-forward unit whose proof satisfies §4.4. A
withdrawal unblocks it. `changeCauses` (CLI-INV-87) and `nextStep` (CLI-INV-89) name it, and the step
is the author's "fix it in a new commit claiming this spec".

An open suspect never blocks `check`. It is a question for a person, not a verdict.

The warranty format does not change. A WARRANTED range can no longer contain a live-attributed
commit, because `check` blocks it. Warranties issued before an attribution are signed and stay as
issued; their decay is not in P11 (§8).

## 5. Lanes (CLI-INV-173)

Two changes to P9 §2:

- **Pause.** An agent's lane is **paused** while any open suspect (§4.1) is a commit signed by that
  `ag-` key. The existing rule of pausing at two unchecked spot checks stays.
- **Closing event 6.** A live attribution on a commit signed by an `ag-` key closes that key's lane.
  The reason names the outcome, `D` and the attributor.

**Reopening after event 6.** P9 dates its closing events by first-parent position. An outcome has no
position in `X`'s history, so event 6 has its own rule. The lane reopens only after `earn_after`
fresh earning verdicts, every one of them on an agent commit that is **not** an ancestor of, or
equal to, the outcome's `D`. It must be work done after what failed. A withdrawal removes the event
entirely, as if it never happened. Lanes are computed, not stored, so this is exact.

**The seal pins the log (CLI-INV-174).** `check` re-derives the lane as computed at `S` (P9 §5), but
the log is not part of `S`'s history. So when the policy is present at `S`:
- the seal records the log commit it read, `outcomes_at`, in the FL record (a new field of
  `proofbound.fast-lane-record.v1`; it is absent and not required without the policy);
- the seal refuses (exit 2: "outcome log not present") when the log is missing;
- `check` recomputes the lane at `S` with the log at `outcomes_at`. When that commit is not in the
  object store, the fast-lane verdict does not count, with the reason "outcome log at <c12> not
  available; fetch <branch>".

An attribution that lands after the seal never voids the seal. It flags it, as P9 §5 "After merge"
already does for every closing event.

## 6. Where it shows (CLI-INV-175)

- **`proofbound report outcomes [--json]`.** It reads at HEAD and prints `outcomes at <head12> (log
  <log12>)`, then per environment, newest first:
  - every outcome: kind, `D`, recorded time, source, by, and whether it counts;
  - for a bad outcome: its base and range size, each suspect with its change, `ag-` key and status
    (open, dismissed by …, attributed), the unclaimed code, any `blame`, and its live attribution or
    "not attributed";
  - every attribution, dismissal and withdrawal with reasons;
  - records that do not verify, and outcomes in unlisted environments, under "ignored".

  The exact next command is shown per open outcome: `proofbound record attribution <OC> --commit
  <sha> --reason "…"` and `record dismissal`. With `--json` it prints the same as data. It exits 0
  whatever it finds, as `report promises` does.
- **`report promises`** (CLI-INV-143) shows NOT KEPT (production) with its `production` field, and the
  suspect label. `report agents` shows a lane paused by suspects or closed by event 6, with why.
- **Now** (CLI-INV-46):
  - one item per bad outcome with open suspects, titled "<kind> in <env> at <D12>: <n> suspects", with
    the `report outcomes` command, linked to the Production section of the Review bench;
  - one item per change with a promise NOT KEPT (production), with its next step.
- **Review bench:** a **Production** section lists each bad outcome with open suspects, and each live
  attribution. For each suspect it offers **Attribute** and **Not this change**, and for each
  attribution **Withdraw**. Each prints the exact `record` command for the person to run with their
  own key, as P10's "Make this a standing precedent" does. The bench never signs for anyone. Commits
  for which the viewer's key holds a role show the commands disabled, with the reason "you worked on
  this change".
- **Promise map:** the two labels, each with its own `stateClass` class: `production` for NOT KEPT
  (production), and `suspect`. `agentNext` gives a promise broken in production `fix_code` with the
  outcome as its reason. A suspect is never the agent's to clear.
- **Audit room:** the lane row (P9 §6) shows paused-by-suspects and closed-by-event-6.

## 7. GitHub, the first source

`docs/releases/p11/proofbound-outcomes.yml` is a sample workflow. It runs on `deployment_status`,
with main's copy and a protected `ops-` key secret. It:
- fetches the log branch;
- maps the event: `success` becomes `deployed`, and `failure` or `error` becomes `deploy_failed`.
  Other states (`inactive`, `queued`, `in_progress`, `pending`) record nothing;
- runs `proofbound record outcome --kind … --env "$ENVIRONMENT" --commit "$SHA" --source github
  --source-id "$DEPLOYMENT_ID" --source-url "$LOG_URL" --key ops-deploy --push`.

Environments outside the policy record nothing (the command refuses; the workflow treats that as
success). Incidents and rollbacks from other tools use the same command, from a person or another
job. The README shows one PagerDuty-style example as plain shell, with no integration code.

The sample PR workflow (`proofbound.yml`) and the fast-lane workflow add a fetch of the log branch
when the policy exists.

## 8. Not in P11

- Live API reads of any deploy system (decision 1B rejected).
- Attributing automatically from canaries, feature flags or traces. This is the VD's revisit
  trigger.
- Decay of warranties already issued, and `warranty verify` hearing about later outcomes (the Trust
  Engine's verified-claim decay; later).
- Outcomes on the time rail (P4/P8). The rail shows outcomes as at its head only when this is cheap;
  otherwise it says "outcomes not shown on the time rail".
- Model-change awareness (the next queue item). Outcomes do not record the model.
- Any change to `ScentBid`.

## 9. Residual risks (documented, not fixed)

- **Branch rewrite.** Anyone who can force-push the log branch can erase outcomes. Branch protection
  is the defence, and the docs say so. A rewrite after a seal makes that seal's `outcomes_at` missing,
  so the fast-lane verdict stops counting: the safe direction.
- **Unreported outcomes.** A deploy system that is not wired in reports nothing. Proofbound shows
  what was recorded, never "no incidents".
- **A careless or hostile `ops-` key** can record false bad outcomes. These pause lanes; they never
  break a promise, unless `auto_attribute` is true and the range holds one suspect. Keep
  `auto_attribute` off unless the source is trusted.
- **Coarse ranges** when deploys are rare: many suspects and long pauses. A person dismisses suspects
  in bulk by attributing the real cause.
- **Removing a person's key** from `.proofbound/keys` makes that person's records stop counting. It is
  a visible trust-input change by a person.

## 10. Built for 2028 volume

Per compute, nothing runs per promise:
- one `git log --full-history` of the log;
- one batch read of the records;
- one `rev-list` per bad outcome with open suspects or a live attribution (memoized by `(G, D)`);
- a reachability check per attribution through one `merge-base --is-ancestor` batch.

The UI server caches the log read by the log's tip commit.

## 11. Tests (planned; each must fail with its fix removed)

- `TestOutcomePolicy`: an absent policy changes nothing (P10 golden outputs are byte-identical); an
  invalid one pauses every lane and says so; unknown fields are refused; the policy is a trust input.
- `TestOpsKeyRole`: an `ops-` key never counts as a person (check, rowReason, earning, precedents,
  attribution).
- `TestOutcomeLogWrite`: the file is written without a worktree, and the orphan root is created;
  `--push` retries after a rejected push without force; two concurrent writers both land.
- `TestOutcomeLogRead`: remote ref preferred to local; a record deleted from the tip still counts; a
  record that does not verify counts for nothing and is listed.
- `TestSuspectRange`: strict-ancestor base (an incident on a cleanly deployed `D`); no base gives `D`
  alone; merges' sides included; unclaimed code listed and not suspected; another environment's
  deploy is not a base.
- `TestAttributionSigner`: refused for every role of the commit (author, co-author, agent, signer,
  spec owner), and for `ag-`, `fl-` and `ops-`; outside the range only with `--outside-range`.
- `TestProductionPromise`: NOT KEPT (production) with the field; the fix-forward proof restores
  PROVEN with the note; a non-descendant SATISFIED does not; withdrawal restores; a precedent on it is
  not live, and is live again after withdrawal.
- `TestSuspectLabel`: PROVEN, suspect in production; cleared by dismissal and by any live
  attribution; reopened by withdrawal.
- `TestAutoAttribution`: one suspect plus `blame` attributes; two suspects do not; an `ops-` key
  attributes only with `auto_attribute`; a person who holds a role of `B` does not.
- `TestCheckProduction`: a live-attributed commit in range is BLOCKED with the prefix; a fix-forward
  unit clears it; a withdrawal clears it; an open suspect never blocks.
- `TestLaneProduction`: paused by an open suspect; closed by event 6; reopened only by `earn_after`
  verdicts on commits that are not ancestors of `D`; a withdrawal removes the event.
- `TestSealPinsOutcomeLog`: `outcomes_at` is recorded; the seal refuses with no log; `check` refuses
  the fast-lane verdict when `outcomes_at` is missing, and recomputes with the pinned log, not the
  current one.
- `TestReportOutcomes` (text and `--json`), `TestNowProduction`, `TestBenchProduction` (commands
  printed, disabled for roles, never signed).
- **Calibration** (Law 9 corollary):
  - positive controls, each of which must fail its test:
    - a base taken as non-strict ancestor fails `TestSuspectRange`;
    - withdrawal ignored fails `TestProductionPromise`;
    - the author allowed to dismiss fails `TestAttributionSigner`;
  - neutral controls, each of which must leave every test passing:
    - adding an outcome in an unlisted environment;
    - reordering `environments` in the policy.

## 12. Payoff (Law 11)

`docs/releases/p11/demo-production-truth.sh` runs in a throwaway clone of a real public repository,
with labelled demo keys (a person, `ag-demo`, `fl-demo`, `ops-demo`) and no network: the deploy
events are plain `record outcome` calls standing in for the sample workflow. Each step asserts its
output:

1. A policy with `earn_after: 2`. The agent earns its lane, and its promise is PROVEN.
2. `record outcome --kind deployed` at that commit.
3. The agent's next change is reviewed and merged; then `record outcome --kind deploy_failed` at it.
4. `report promises` shows **PROVEN, suspect in production**; `report agents` shows the lane
   paused; `report outcomes` prints the attribution command.
5. A person runs `record attribution`. `report promises` shows **NOT KEPT (production)**, the lane is
   closed with event 6, a precedent on that promise is not live, and `check` over the range is BLOCKED
   with "not kept in production:".
6. The person runs `record withdrawal`, and every one of those returns to step 4's state.

## 13. Contract rows (proposed)

| Row | Holds | Test |
|---|---|---|
| CLI-INV-169 | §1: the `ops-` role and the outcomes policy as a trust input | TestOpsKeyRole, TestOutcomePolicy |
| CLI-INV-170 | §2: the log branch, read order, full-history reading, verification at `X`, writing without force | TestOutcomeLogWrite, TestOutcomeLogRead |
| CLI-INV-171 | §3: the four record kinds, their fields and signer rules | TestAttributionSigner |
| CLI-INV-172 | §4.1–4.4: ranges, suspects, live attributions, automatic attribution, promise states, precedents | TestSuspectRange, TestProductionPromise, TestSuspectLabel, TestAutoAttribution |
| CLI-INV-173 | §4.5, §5: `check` blocking, the lane pause, event 6 and reopening | TestCheckProduction, TestLaneProduction |
| CLI-INV-174 | §5: the seal pins `outcomes_at` | TestSealPinsOutcomeLog |
| CLI-INV-175 | §6: `report outcomes`, Now, the bench, the Promise map, the Audit room | TestReportOutcomes, TestNowProduction, TestBenchProduction |
| CLI-INV-176 | §12: the payoff script, rerunnable | — |

# Spec: production truth (P11)

**Status:** draft 2, 2026-12-09. Round 1 (non-author) returned NEEDS_WORK: 5 HIGH, 12 MED, 8 LOW.
Every HIGH and MED is folded in here (marked "r1"). The definitional LOWs (L2–L6, L8) are folded in
too. L1 is moot after the move to the default branch. L7 (scope) is applied: surfaces are cut to what
the DoD names. **Owner, 2026-12-09:** outcome records live on the **default branch**, not on a separate
branch ("go with recommendation", r1 M1). That is decision 1A as written; the amendment covers the bot
bypass and the record details.

Decision: `VD-p11-production-truth-2026-12-09` (1A, 2A, 3; amended 2026-12-09). DoD:
[ROADMAP.md](../../ROADMAP.md) "P11 — Production truth". Intent: CI-production-truth-v4zcdx.
**Contract rows (proposed):** CLI-INV-169..175. Budget (Law 11): one spec round left, then one code
round.

## 0. The problem

**In 2028** agent fleets ship continuously. A warranty that speaks only about review and tests never
hears that its code took production down. P8 watches the code after the merge; nothing watches the
running system. "Done" is not a terminal state (vision-2028), and reality is the final verifier.

**What P11 adds:**
- signed **outcome records** on the default branch: a deploy, a failed deploy, a rollback or an incident;
- **suspects**: the commits a bad outcome could have come from;
- a person's **attribution**, which marks the responsible change's promises NOT KEPT in production
  and closes its agent's lane;
- **overrides** in both directions, by a person.

**What must not change:**
- No actor grades its own work (Law 9). Nobody who holds a role in a commit, and no `ag-`, `fl-` or
  `ops-` key, ever attributes, dismisses or withdraws on that commit. For a dismissal or withdrawal,
  the roles include the reviewers whose verdicts proved its promises (r1 M12).
- An outcome alone never breaks a promise. Only an attribution does (decision 2A), apart from the one
  narrow automatic case in §4.3.
- Everything is computed from `X`'s history, where `X` is the point being judged (normally HEAD). It
  verifies offline. Proofbound never calls a deploy system's API when it computes.
- If neither the policy nor any outcome record exists in `X`'s history, every output is byte-identical
  to P10's.

## 1. The policy and the `ops-` key (CLI-INV-169)

**Key role by prefix**, as P9 does for `fl-` and `ag-`: a key declared in `.proofbound/keys/` whose
name starts with `ops-` is an **outcome key**.
- It may sign outcome records (§3.1) and nothing else.
- `isMachineKey` gains `ops-`, so it is never a person anywhere: `check`, signed reviews, the Audit
  room, lane earning, precedents, attribution.
- A commit signed by an `ops-` key is machine-signed (`machineSigned`, `notAPersonCommit`).
- A key named `ops-…` declared before P11 is treated by its prefix, and the release notes say so.

**Policy: `.proofbound/outcomes.json`.** It is a **trust input**: read with `fastLanePersonVersionAt`
(fastlane.go:317), which skips commits that are agent-named or machine-signed (r1 M5). `trustPath`
covers it. Unknown fields are refused.

```json
{
  "schema": "proofbound.outcomes.v1",
  "environments": ["production"],
  "auto_attribute": false
}
```

- `environments`: a non-empty list of names matching `[a-z0-9][a-z0-9._-]{0,62}`.
- `auto_attribute`: whether an `ops-`-signed outcome that names a commit may attribute by itself
  (§4.3). Default false.

**Fail closed (r1 M2).** Each record is judged by the policy **as it stood when the record landed**:
the person's version at the first parent of the commit that added the record. So:
- removing an environment, or the whole policy, later never voids a record that already landed;
- `record outcome` refuses an environment the current policy does not list.

At `X`, a policy that is invalid, or absent while outcome records exist in `X`'s history, has three
effects. Every agent lane is **paused**. `check` is NOT WARRANTED with the reason "outcome policy
invalid or removed". `report outcomes` says why.

## 2. Where records live (CLI-INV-170)

**Location.** Records are files under `.proofbound/outcomes/` on the **default branch**: decision 1A
as written, and `VD-p11-production-truth-2026-12-09` amended 2026-12-09. Two kinds of writer:
- **The deploy job** commits its outcome record directly to the default branch (§7). Only the job's
  bot holds a narrow branch-protection bypass, and only that job holds the `ops-` secret.
- **People** commit attributions, dismissals and withdrawals like any change: directly or through a PR.

`.proofbound/` is housekeeping (CLI-INV-33), so a record commit is never UNCOVERED code. It is also a
trust path, so a change that touches a record is never fast-lane eligible.

**Reading at `X` (r1 H2, H3, M3).** Every record blob ever added under `.proofbound/outcomes/` in `X`'s
history counts, read with `git log --full-history`, as P9 reads verdicts.
- A record deleted later still counts, so an agent's commit cannot erase an attribution against it.
- Rewriting the default branch is what branch protection already guards.
- The PR check, the seal and every surface read the records from the checkout they already have. There
  is no extra fetch, no extra ref and no unpinned data.
- Lanes and precedents at `S` see exactly `S`'s records, so P9's re-derivation at `S` and the per-point
  lane memo (fastlane_lane.go:136-157) stay correct unchanged.

**Order.** A record's **landing** is the first-parent position, in `X`'s history, of the commit that
added it. Records that landed in the same commit are ordered by file name. Committer dates are shown as
information only and never order anything (r1 L3).

**Verification (r1 M2).** A record counts when its embedded signature (`signRecord`/`verifyRecord`)
verifies against a key declared at the **first parent of its landing commit**, as historical verdicts
use `keysAt(parent)` (fastlane_lane.go:263-268), with the role its kind allows (§3). Removing a key
later does not void what that key signed. A record that does not verify counts for nothing, and
`report outcomes` lists it under "ignored" with why.

**Writing.** `record …` writes the file into the working tree and stages it. With `--commit` it commits
that file alone, with the message `proofbound: <kind> <env> <D12>` or `proofbound: <record kind>
<OC12>`. With `--push` it also pushes the current branch. When a push is rejected, it runs
`git pull --rebase` and retries, up to 5 times. Records are separate files, so a retry never conflicts.
It never force-pushes.

## 3. Records (CLI-INV-171)

Every record is `.proofbound/outcomes/<prefix>-<digest12>.json`, signed with the embedded signature.
`digest12` is taken from the unsigned body.

**Every field is a string**, as `verifyRecord` (acts.go:209-226) requires, and `schema` and `key` are
always present (r1 L2). Lists and objects are JSON-encoded strings, as the FL record encodes them.

Every record carries a `nonce`: 16 random hex characters, which are signed. Repeated events therefore
never collide, and an attribution made again after a withdrawal is a new record (r1 M9).

### 3.1 Outcome: `OC-*` (`proofbound.outcome.v1`)

```
proofbound record outcome --kind deployed|deploy_failed|rolled_back|incident
    --env <name> --deployed <sha> [--blame <sha>] [--promise <change>:<O-id>]...
    [--source <system> --source-id <id> [--source-url <url>]] [--reason <text>] [--key <name>]
    [--commit] [--push]
```

Fields: `kind`,
`environment`, `deployed` (the commit `D`), `blame`, `promises`, `source`, `reason`, `key`, `nonce`.

What `D` names depends on the kind:

| Kind | `D` is |
|---|---|
| `deployed`, `deploy_failed` | the commit deployed |
| `rolled_back` | the commit rolled back **from** |
| `incident` | the commit running when the incident started |

The optional fields:
- `blame` is a commit the reporter believes caused it. It is used only by §4.3.
- `promises` narrows that belief to particular promises (`<change>:<O-id>`, r1 L5, VD L8).

Rules:
- Signed by an `ops-` key or a person's key; never `ag-` or `fl-`.
- `record outcome` refuses an environment the policy does not list, an unknown `D`, and a `blame` that
  is not an ancestor of, or equal to, `D`.

### 3.2 Attribution: `AT-*` (`proofbound.attribution.v1`)

```
proofbound record attribution <OC-id> --to <sha> [--promise <change>:<O-id>]... --reason <text>
    [--outside-range] [--commit] [--push]
```

Fields: `outcome` (the OC record's digest), `to` (the responsible commit), `promises` (empty means every
promise of every change `to` claims), `outside_range`, `reason`, `key`, `nonce`.

Rules:
- Signed by a person's key that holds **none of `to`'s roles** (`commitRoles`: author, co-authors,
  agents, signer, spec owners of the changes it claims).
- `to` must be an ancestor of, or equal to, `D`.
- When `to` is outside the outcome's range (§4.1), the command refuses unless `--outside-range` is
  given. The record keeps that flag.
- `checkReason` applies (CLI-INV-136).

### 3.3 Dismissal: `DM-*` (`proofbound.dismissal.v1`)

```
proofbound record dismissal <OC-id> (--suspect <sha> | --all) --reason <text> [--commit] [--push]
```

Fields: `outcome`, `suspect` (empty with `--all`), `all`, `reason`, `key`, `nonce`.

- "Not this change" (`--suspect`), or "not a code cause" for the whole outcome (`--all`), for example
  an infrastructure failure or a false report (r1 M8).
- It clears only the suspects for which the signer holds **no role**. The roles here also include the
  reviewers of the verdicts that proved the suspect's promises (r1 M12).
- `--all` prints the suspects it could not clear, and why. They stay open for someone independent.

### 3.4 Withdrawal: `WD-*` (`proofbound.withdrawal.v1`)

```
proofbound record withdrawal (<AT-id> | <OC-id>) --reason <text> [--commit] [--push]
```

- It voids an attribution, or an automatic attribution by naming its outcome (§4.3).
- Same signer rule as a dismissal, judged against the attributed commit. It need not come from the
  person who attributed.
- **Re-attributing** is a withdrawal followed by a new attribution.

**Nothing is ever deleted or edited.** Every record stays in history, and `report outcomes` lists them
all.

## 4. What an outcome means (CLI-INV-172)

Everything here is computed at a point `X` from `X`'s history and is never stored. "Counting" means
that the record verifies (§2), that its environment was listed when it landed (§1), and that `D` is in
`X`'s history. A record whose `D` is not in that history, for example after a squash, a rebase or a
release branch, is listed under "ignored: deployed commit not in this history" (r1 M11).

### 4.1 Bad outcomes and their suspects

A **bad outcome** is a counting `deploy_failed`, `rolled_back` or `incident`.

**Its base `G` (r1 M11, H4).** `G` is `D'` of the latest counting `deployed` outcome that meets all of
these:
- it is in the same environment;
- it landed before the bad outcome;
- its `D'` is a **strict** ancestor of `D`;
- its `D'` is not the `D` of any counting bad outcome that landed before this one, so a deploy that
  later failed is never a base;
- if a person signed it, that person holds no role in any commit of `G..D` (`commitRoles`). A person
  cannot shrink the range around their own work.

The base is strict so that an incident on a commit that deployed fine still looks back past its own
deploy.

**Its range** is `git rev-list G..D`, every commit including merges' sides, with no pathspec. With no
`G`:
- the range is `D` alone, or `D^1..D` (the merged side) when `D` is a merge;
- the output says "no earlier deploy of <env> recorded; only <these> are suspected".

**Its suspects** are the range's commits that are one of two kinds:
- a commit that claims a change (the ledger at `X`);
- a code commit (CLI-INV-33's rule) that `closingLanes` (fastlane_lane.go:337) ties to an agent lane:
  `ag-`-signed, or agent-named under P9's marker-family rule (r1 M7).

Other unclaimed code commits are listed as "unclaimed code in the range": they pause no lane and break
no promise, but they can be attributed. A suspect is always a **commit** (r1 M11).

**A suspect is open** while it is not cleared. It is cleared by:
- a live dismissal that clears it (§3.3);
- a live attribution of the same outcome whose signer holds none of the suspect's roles. The roles
  include its promises' reviewers (r1 H5). An attribution never clears a suspect its signer worked on.

### 4.2 Live attributions

An attribution is **live** at `X` when it counts, its outcome counts and is bad, `to` is in `X`'s
history, and no counting withdrawal names its digest.

### 4.3 Automatic attribution (decision 2A's narrow case)

A bad outcome with `blame` `B` attributes itself to `B`, with no AT record, when all of these hold:
- it is signed by a person who holds none of `B`'s roles, **or** by an `ops-` key while the policy at
  its landing says `auto_attribute: true`;
- `B` is the range's **only** suspect.

Otherwise `blame` is shown beside the suspects as the reporter's belief, and attributes nothing. An
automatic attribution lands with its outcome, and a withdrawal naming the outcome's digest voids it.

### 4.4 Promises (r1 M4, M6)

`fillProduction(promises, outcomes at X)` is a post-pass after `fillCodeSince`, equally pure. It runs
wherever `fillCodeSince` runs, with the records of the point that site computes at:

| Call site | Records read at |
|---|---|
| `report promises` (report_promises.go:62) and the UI (uicache.go:73) | HEAD |
| precedent liveness, `precEnv.promisesAt` (precedent.go:960) | the precedent's point `X` |
| the fast-lane review (fastlane_review.go:646) | the unit's point |
| the time rail (timeproof.go:163) | its moment's head |

Records live in history, so every site is pinned by its own commit.

**NOT KEPT (production).** For a live attribution on `to` = `C`, every promise it names (all of `C`'s
changes' promises when it names none) reads **NOT KEPT** with a `production` field. The field holds:
- the outcome kind, environment and `D`;
- the landing commit;
- the attributor and the reason;
- the attribution's digest.

**Fixed after a failure.** The exception: the promise's latest deciding verdict is SATISFIED on a
reviewed commit `F` such that `C` is a **strict** ancestor of `F` **and** `F` is not an ancestor of, or
equal to, `D` (r1 M6). The promise then keeps PROVEN, with the note "fixed after a production failure
(<OC12>)". Nothing else restores it, apart from a withdrawal.

**Suspect label.** A PROVEN promise whose change has a claiming commit that is an open suspect carries
the label **PROVEN, suspect in production**. Labels beside PROVEN are shown together, suspect first:
"PROVEN, suspect in production; code changed since" (r1 L4). The state vocabulary does not change.

**Precedents (P10).** `precEnv.promisesAt` runs `fillProduction`, so a precedent whose promise reads NOT
KEPT (production) at `X` is not live there. A withdrawal revives it, because nothing was recorded as
NOT_SATISFIED.

### 4.5 `check` (r1 M6, M10)

In `check`'s range, a claiming commit `C` with a live attribution is **BLOCKED**. Its reason has the
fixed prefix `not kept in production:` and continues `<kind> in <env> at <D12> (<OC12>), attributed by
<name>: <reason>`.

It clears only when §4.4's "fixed after a failure" restores **every** promise the attribution names, or
when the attribution is withdrawn. This is its own rule; CLI-INV-97's FIXFWD records do not clear it.

Every surface built on `check`'s states follows it, because they share the CLI-INV-98 reasons:
- the PR check;
- `warranty export` and the bundle;
- the Audit room's C1;
- `changeCauses` (CLI-INV-87) and `nextStep` (CLI-INV-89), where the author's step is "fix it in a new
  commit claiming this spec".

**Stated plainly:** in a PR check the attributed commit is almost always in the base, outside
base..HEAD, so this block mostly fires for release-period ranges. What reaches PRs is the lane (§5) and
the promise state (§4.4).

An open suspect never blocks `check`. The warranty format does not change. A warranty issued before an
attribution stays as issued; its decay is not in P11 (§8).

## 5. Lanes (CLI-INV-173)

Additions to P9 §2, applied through `closingLanes`, so an unsigned agent-named commit pauses or closes
its marker family's lanes, or every lane, as P9's H-b rule does (r1 M7):

- **Pause.** A lane is **paused** while an open suspect maps to it.
- **Closing event 6 (r1 H1).** A live attribution on `to` closes the lanes `to` maps to.
  - The event is dated at the attribution's **landing**, for `Order` and `Landed` alike. For an
    automatic attribution, that is its outcome's landing.
  - P9's dating and the "after `S`" flag (fastlane_lane.go:524-527, 539-543) therefore work unchanged.
- **Reopening after event 6.** P9's rule: `earn_after` fresh earning verdicts that landed after the
  event. Each must **also** be on a commit that is not an ancestor of, or equal to, `D`: work done after
  what failed.
  - Verdicts that had already landed before the attribution never reopen a lane. So attributing can
    never move a lane from paused to open.
- **Withdrawal.** A withdrawal removes event 6 entirely, as if it never happened. Lanes are computed,
  not stored, so this is exact.
- **Policy.** An invalid or removed policy pauses every lane (§1).

**Seals.** Records are in `S`'s history, so the lane at `S`'s first parent (CLI-INV-153) and precedent
liveness at `S` and `B` read exactly the records there (r1 M3). The FL record gains nothing. An
attribution that lands after the seal never voids it; it flags it, as P9 §5 "After merge" does for
every closing event.

## 6. Where it shows (CLI-INV-174)

Kept to what the DoD names (r1 L7).

**`proofbound report outcomes [--json]`** reads at HEAD and prints `outcomes at <head12>`, then for each
environment, newest landing first:
- every outcome, with its kind, `D`, landing commit, source, signer and whether it counts;
- for a bad outcome:
  - its base and range size;
  - each suspect with its change or "unclaimed code", its lane and its status: open, cleared by
    dismissal, cleared by attribution, or not cleared because the signer worked on it;
  - its `blame`, and any live attribution;
  - the exact next commands: `record attribution <OC> --to <sha> --reason "…"` and `record dismissal`;
- every attribution, dismissal and withdrawal, with its reason;
- under "ignored", each record with why.

`--json` prints the same data. The command exits 0 whatever it finds.

**`report promises`** (CLI-INV-143) shows NOT KEPT (production) with its `production` field, and the
suspect label. **`report agents`** shows a lane paused by suspects or closed by event 6, with why.

**Now** (CLI-INV-46) lists:
- one item per bad outcome with open suspects, titled "<kind> in <env> at <D12>: <n> open suspects",
  with the `report outcomes` command;
- one item per change with a promise that reads NOT KEPT (production), with its next step.

**Review bench.** A **Production** section lists each bad outcome with open suspects, and each live
attribution, with the exact `record` commands for the person to run with their own key. The bench never
signs. The CLI enforces the signer rules.

**Promise map.** It shows the two labels, reusing the existing NOT KEPT class and adding one `suspect`
class. `agentNext` gives a promise broken in production `fix_code`, with the outcome as its reason; a
suspect is never the agent's to clear.

**Audit room.** P9's lane row already shows paused and closed with why. It gains the two new reasons
and nothing else.

## 7. GitHub, the first source (r1 H4)

`docs/releases/p11/proofbound-outcomes.yml` is a sample workflow on `deployment_status`.

**Why it is safe.** GitHub runs the workflow file from the commit being deployed. So:
- the `ops-` key must be an **environment secret** of an environment whose deployment-branch rule
  allows only the protected default branch. A deploy of any other branch, an agent's preview for
  example, gets no key;
- the job then checks out the **default branch**, not the deployed commit, and runs main's `proofbound`;
- the README and the workflow header say all of this.

**What the job does:**
1. Maps the event with `docs/releases/p11/map-deployment-status.sh`, a small shell and `jq` script that
   reads `$GITHUB_EVENT_PATH` and prints the `record outcome` flags. `success` becomes `deployed`;
   `failure` and `error` become `deploy_failed`. Other states print nothing, and the job ends.
2. Runs `proofbound record outcome … --deployed "$SHA" --key ops-deploy --commit --push` onto the default branch with the
   bot's bypass. An environment outside the policy is refused, and the job treats that as success.

Incidents and rollbacks from other tools use the same command, from a person or another job. The README
shows one plain-shell incident example, with no integration code.

**Accepted cost:** one bot commit per deploy on the default branch. In repositories that require PR
branches to be up to date, that means more "update branch" clicks.

## 8. Not in P11

- Live API reads of any deploy system (decision 1B rejected).
- Attributing automatically from canaries, feature flags or traces. This is the VD's revisit trigger.
- Decay of warranties already issued, and `warranty verify` hearing about later outcomes. That is the
  Trust Engine's decay of verified claims.
- Model-change awareness (the next queue item). Outcomes do not record the model.
- Any change to ScentBid.

## 9. Residual risks (documented, not fixed)

- **A careless or hostile `ops-` key** can:
  - record false bad outcomes, which pause lanes but never break a promise unless `auto_attribute` is
    on and the range holds one suspect;
  - record false `deployed` outcomes, which move the base and **shrink a later range**, so a culprit
    escapes suspicion (r1 H4).

  §7's environment secret is the defence. Keep `auto_attribute` off unless the source is trusted.
- **The bypass.** Whoever controls the bot's branch-protection bypass can push anything to the default
  branch. It is scoped to the bot and the protected job, and custody is a recorded setup step, not a
  proof.
- **Unreported outcomes.** A deploy system that is not wired in reports nothing. Proofbound shows what
  was recorded, never "no incidents".
- **Coarse ranges when deploys are rare:** many suspects and long pauses. `--all` dismissals and
  attributions clear them, within the signer rules.
- **A person with every role** (a solo maintainer) cannot clear suspects in their own work. This is
  Law 9 working, and the docs say so: a second person, or the owner, decides.

## 10. Built for 2028 volume

Per compute, nothing runs per promise:
- one `git log --full-history` of `.proofbound/outcomes/`;
- one batch read of the records;
- one `rev-list` per bad outcome (memoized by `(G, D)`);
- one batch of `merge-base --is-ancestor` checks for the ancestry rules.

The existing per-point caches key on the commit, which now pins the records.

## 11. Tests (planned; each must fail with its fix removed)

- `TestOutcomePolicy`:
  - no policy and no records: P10's golden outputs are byte-identical;
  - a policy removed while records exist: lanes paused and NOT WARRANTED;
  - an environment dropped later does not void earlier records;
  - unknown fields refused;
  - an `ag-`-signed policy edit ignored.
- `TestOpsKeyRole`: an `ops-` key never counts as a person, and an `ops-` commit is machine-signed.
- `TestOutcomeRecords`:
  - every field is a string, and `key`/`schema` are present;
  - nonces make repeats distinct;
  - a re-attribution after a withdrawal is live;
  - verification uses the landing's first-parent keys, so removing the key later keeps the record;
  - a record deleted later still counts;
  - a push retries after a rejection without force.
- `TestSuspectRange`:
  - the strict-ancestor base;
  - a deploy that later failed is not a base;
  - a person's `deployed` record bracketing their own work is not a base;
  - no base, including `D` a merge;
  - merges' sides included;
  - an unsigned agent-named code commit is a suspect;
  - a `D` not in history is ignored and listed.
- `TestSignerRules`: attribution, dismissal and withdrawal are refused for every role, including the
  promise's reviewer for dismissal and withdrawal, and for `ag-`, `fl-` and `ops-`; `--outside-range`
  is required outside the range.
- `TestAttributionClearsOnlyIndependent` (r1 H5): an attribution leaves open a suspect its signer
  authored; `--all` leaves open the suspects it may not clear.
- `TestProductionPromise`:
  - NOT KEPT (production) with its field;
  - a fix `F` after `C` and outside `G..D` restores PROVEN with the note;
  - an `F` inside the failed deploy does not (r1 M6);
  - a withdrawal restores;
  - a precedent is dead, then live again after the withdrawal;
  - the label order.
- `TestAutoAttribution`: one suspect with `blame` attributes; two do not; an `ops-` key only with
  `auto_attribute` set at landing; a person with a role in `B` does not.
- `TestCheckProduction`: BLOCKED with the prefix; cleared only by a full restoration or a withdrawal
  (a FIXFWD record alone does not); the export and C1 follow; an open suspect never blocks.
- `TestLaneProduction` (r1 H1):
  - paused by an open suspect, including through `closingLanes` for an unsigned agent commit;
  - verdicts that landed before the attribution do not reopen, so paused never becomes open;
  - reopening needs `earn_after` verdicts landed after the attribution, on commits not `≤ D`;
  - the event's landing drives the "after `S`" flag;
  - a withdrawal removes the event.
- `TestReportOutcomes` (text and `--json`), `TestNowProduction`, `TestBenchProduction` (the commands are
  printed, never signed).
- `TestMapDeploymentStatus`: the shell mapping on stub payloads for each state.
- **Calibration** (Law 9 corollary):
  - positive controls, each of which must fail its test:
    - a non-strict base fails `TestSuspectRange`;
    - an ignored withdrawal fails `TestProductionPromise`;
    - the author allowed to dismiss fails `TestSignerRules`;
    - event 6 dated at `D` instead of the attribution's landing fails `TestLaneProduction`;
  - neutral controls, each of which must leave every test passing:
    - an outcome in an unlisted environment;
    - reordering `environments`.

## 12. Payoff (Law 11)

`docs/releases/p11/demo-production-truth.sh` runs in a throwaway clone of a real public repository. Like
P10's demo, it uses `PROOFBOUND_DEMO_SOURCE` for a network-free run (r1 L6). It uses labelled demo keys
for two people (`alice`, `bob`), `ag-demo` and `ops-demo`. Each step asserts its output:

1. A policy with `earn_after: 2`. The agent earns its lane, and its promise is PROVEN.
2. The deploy mapping turns a stub `success` payload into `record outcome --kind deployed`, recorded by
   `ops-demo`.
3. The agent's next change is reviewed by alice and merged. Alice makes a decision on it, and bob sets
   a standing precedent from it (P10).
4. A stub `failure` payload becomes `record outcome --kind deploy_failed` at the new commit.
5. `report promises` shows **PROVEN, suspect in production**. `report agents` shows the lane paused.
   `report outcomes` prints the attribution command.
6. Bob runs `record attribution`. Then:
   - `report promises` shows **NOT KEPT (production)**;
   - the lane is closed with event 6;
   - bob's precedent is not live;
   - `check` over the period is BLOCKED with "not kept in production:".
7. Bob runs `record withdrawal`, and everything returns to step 5's state.

## 13. Contract rows (proposed)

| Row | Holds | Test |
|---|---|---|
| CLI-INV-169 | §1: the `ops-` role; the policy as a trust input read at each record's landing; failing closed | TestOpsKeyRole, TestOutcomePolicy |
| CLI-INV-170 | §2, §3: records on the default branch read with full history, ordered by landing, verified with landing keys; the four kinds, string fields, nonce; signer rules | TestOutcomeRecords, TestSignerRules |
| CLI-INV-171 | §4.1–4.3: base, range, suspects, clearing, live and automatic attribution | TestSuspectRange, TestAttributionClearsOnlyIndependent, TestAutoAttribution |
| CLI-INV-172 | §4.4: `fillProduction` at every `fillCodeSince` site; NOT KEPT (production); fixed after; labels; precedents | TestProductionPromise |
| CLI-INV-173 | §4.5, §5: `check` blocking and its surfaces; pause, event 6 dated at landing, reopening, withdrawal | TestCheckProduction, TestLaneProduction |
| CLI-INV-174 | §6, §7: `report outcomes`, Now, the bench, labels; the sample workflow's mapping | TestReportOutcomes, TestNowProduction, TestBenchProduction, TestMapDeploymentStatus |
| CLI-INV-175 | §12: the payoff script, rerunnable | — |

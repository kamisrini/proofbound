# Spec: model-change awareness (P12)

**Status:** draft 2, 2026-12-09, for non-author review round 2 of at most 2 (Law 11). Round 1 returned
NEEDS_WORK: 4 HIGH, 8 MED and 8 LOW. Every HIGH and MED is folded in (marked "r1"). The definitional
LOWs (L1–L8) are folded in too. **Owner, 2026-12-09:** the model requirement starts at a person's
explicit opt-in (§1.5, r1 H1's fix), on by default for new policies ("go with recommendations"; VD
amended).

Decision: `VD-p12-model-change-awareness-2026-12-09`. DoD: [ROADMAP.md](../../ROADMAP.md) "P12 —
Model-change awareness". Intent: `CI-model-change-awareness-y8b9j7`.
**Contract rows (proposed):** CLI-INV-176..180 and W-INV-18. Builds on the earned fast lane
([p9-fast-lane-spec.md](p9-fast-lane-spec.md)), precedents ([p10-precedent-ledger-spec.md](p10-precedent-ledger-spec.md))
and production truth ([p11-production-truth-spec.md](p11-production-truth-spec.md)).

**Where this spec refines the decision (r1 L5), stated so nobody reads it as a silent change:**
- The decision's provider attestation is "verified when present". P12 ships no scheme verifier, so an
  attestation is recorded and shown as not verified (§1.3). Verification comes with the first scheme.
- The decision's verifier "Unknown → Reset" is, for a verifier, a **decline**: an unknown model never
  seals at all, which is stricter than a reset (§4).
- The decision's agent "next 2 changes always spot-checked" is made precise as "until 2 independent
  person checks clear the new model" (§3.3): a person-reviewed change is a check too, so probation
  never waits on fast-lane units alone.
- The decision's "a missing model resets the lane" applies from a person's opt-in point (§1.5, r1 H1),
  so history before P12 is never voided.

## 0. The problem

**In 2028** models update roughly monthly, often silently behind the same name. Routers pick a model
per request, and fleets mix families. P9's lane trusts an agent key because of its track record, but
that record was earned by whatever model sat behind the key at the time. Today a swap is invisible:
the lane, its seals and the warranty carry straight over.

**What P12 adds:**
- each agent commit **declares its model** in a signed trailer;
- model IDs **normalize** to a family and a set of IDs, through the built-in table plus the
  repository's own map;
- a **new model ID** of the key's family keeps the lane open under **probation**: fast-lane units
  holding it are always spot-checked until 2 independent person checks clear it;
- a **family other than the key's declared one**, or an **unknown** model, **closes** the lane
  (closing event 7), which reopens only on fresh evidence from the declared family;
- a **new verifier key** or a verifier's **family change** starts it in the strict state (every seal
  spot-checked until it has earned trust); a verifier's **new model ID** puts it on a lighter
  probation;
- the model is shown on every surface that shows the lane, and in the warranty, as **declared**.

**What must not change:**
- A person's review never depends on a model declaration; only the fast lane does.
- Lanes, eligibility and seals stay computed from the repository at a point, never stored (P9 §2).
- **A seal that counted before P12 still counts after it (r1 H1)**, with the same lane, the same P10
  use indexes and the same warranty. P12's rules apply only from the opt-in point (§1.5).
- Everything P9, P10 and P11 decide still holds; P12 adds a closing event, an earning filter, forced
  spot checks and display.
- No model catalog that Proofbound must keep current; no behavioral fingerprinting; no gate on prompt
  or configuration lineage (VD §2, §3).

## 1. The declaration (CLI-INV-176)

### 1.1 The agent's commit

An agent's harness writes, in the commit message's final trailer block (the same block and the same
kernel trailer grammar as `Intent:`):

```text
Model: claude-opus-5-5
```

- The value is one model ID, or several separated by `,` when a router used several for one commit.
- **Grammar (r1 L1):** each ID is 1 to 128 characters of ASCII letters, digits and `. - _ : / @ [ ]`,
  compared case-insensitively (lowercased), at most 8 IDs. So OpenRouter IDs
  (`anthropic/claude-opus-5-5`), Vertex IDs (`claude-opus-5-5@20261101`) and suffixes such as `[1m]`
  parse. Anything else is **unparseable**, which is **unknown** (§2.2).
- At most one `Model:` trailer per commit; two or more are unparseable.
- A `Model:` line outside the final trailer block is not a declaration.
- The declaration is trusted only as far as its signature: P9 already requires a lane commit to be
  signed by its `ag-` key, and the SSH signature covers the message. An unsigned commit's trailer is
  shown for information only, labelled unsigned, and never selects or affects a lane.

### 1.2 Which commits carry a model (r1 H3)

The **model history** of an agent key is its `ag-`-signed, **non-merge** commits (one parent) in
first-parent order (P9 §2's order). Merge commits are left out: a `git merge` or `git pull` made with
signing on is written by git, not by the harness, and P9 already expects agent branches to merge their
base. Every other commit the harness makes (including `git revert`, fixups and autosquash results)
carries `Model:`; the harness configures git to write it (the release notes show how).

### 1.3 Optional trailers, recorded and never judged

- `Model-Config: sha256:<64 hex>`: a digest of the harness's system prompt and tool set. Recorded and
  shown; a malformed value is shown as malformed. Never changes a lane, a seal or a check.
- `Model-Attestation: <scheme>:<payload>`: the slot for signed provider metadata. P12 ships **no**
  scheme verifier, so it is shown as "attestation present, not verified (scheme <scheme>)" and never
  changes a lane, a seal or a check. Every model is shown as **declared** until a verifier exists.

### 1.4 The verifier

A verifier's model is the `model` field of its FL record, reported by its reply and required to map to
its declared family (P9 §4.2 step 3, CLI-INV-152). **P12 does not change that acceptance rule (r1 M3):**
the verifier's reported model is not held to §1.1's grammar, and its family is still `modelFamilyOf`'s
answer. P12 only reads the field (§4).

### 1.5 The opt-in point (r1 H1)

The fast-lane policy gains `"model_required": true`. A commit is **in scope** of P12's lane rules
(§3, §4) when the policy's person's version at its landing's first parent (`L^1`) has
`model_required: true`. The landing is the first-parent commit that brought it in, as P11 defines it.

- Commits **out of scope** are "before declarations": shown as such, never a closing event, never
  filtered from earning. So every seal made before the opt-in keeps its lane at its `S^1`, its P10 use
  indexes and its warranty.
- A person who turns `model_required` off puts later commits out of scope again; that is a person's
  visible act, as every policy change is.
- `proofbound init` writes new fast-lane policies with `model_required: true`, so new repositories
  start on. An existing repository opts in with one commit.

## 2. Families and IDs (CLI-INV-177)

### 2.1 The family map

The fast-lane policy (`.proofbound/fast-lane.json`, read only from a person's version, P9 §1) gains one
optional field:

```json
"model_families": {"acme": ["acme-coder", "acme-chat"], "anthropic": ["claude", "anthropic-"]}
```

- Each key is a family name (lowercase letters, digits and `-`, 1 to 32 characters). Each value is a
  non-empty list of lowercase model ID prefixes.
- The **effective table** is the built-in table (`modelFamilies`: anthropic, openai, google) with each
  named family's **model prefixes** replaced by the repository's list and new families added. A
  replaced built-in family keeps its built-in git-identity `Markers`, which P9's unattributed-work rule
  (`markerFamily`, `closingLanes`) still uses (r1 L8).
- **Refused, making the policy invalid** (every lane closes with the reason, P9 §1's rule):
  - a prefix that equals, or extends at a separator (`-`, `.`), a prefix of another family in the
    effective table (r1 M1). So `claude` and `claude-acme` cannot belong to different families, and
    no ID ever matches two families;
  - a **built-in prefix, or an extension of one, listed under a family other than its built-in
    family** (r1 M2). So no map can move `gpt-5` into `anthropic`, and P9's independence check, which
    compares family names, cannot be fooled by a remap;
  - `agents[].model_family` or `verifiers[].model_family` naming a family not in the effective table.
- Unknown fields stay refused (P9 §1).
- **Compatibility (r1 L6):** the schema stays `proofbound.fast-lane.v1`. A pre-P12 binary refuses a
  policy carrying `model_families` or `model_required` and closes every lane; a repository must
  upgrade every CI binary before opting in. The release notes say so first.

### 2.2 Normalization

`modelOf(declaration, table)` gives a family, an ID set and a state:

1. Split on `,` and trim each element; an empty element is unparseable.
2. For matching only, drop everything up to and including the last `/` (so
   `anthropic/claude-opus-5-5` matches as `claude-opus-5-5`). The ID set keeps the full ID.
3. An ID **matches** a prefix `p` when it equals `p` or starts with `p` followed by `-` or `.`
   (`modelFamilyOf`'s rule, unchanged; r1 M3). Prefixes never overlap (§2.1), so the match is unique.
4. **Aliases are unknown:** an ID whose last part (after the last `-` or `.`) is `latest`, `auto`,
   `default` or `preview`. A bare prefix such as `o3` or `claude` is **not** an alias (r1 M3); a
   repository that wants a bare name treated as an alias lists it under the reserved family `alias` in
   `model_families`.
5. All IDs must match the same family; otherwise **unknown** ("mixed families").
6. The **ID set** is the de-duplicated set of lowercased IDs.

States:
- **known**: a family and an ID set;
- **unknown**: missing, unparseable, an alias, an unmatched ID, or mixed families. Unknown never
  matches any family (no PASS by absence).

### 2.3 What counts as a change (r1 H2)

A change is judged by **set membership, never by sequence**:

- **Cleared IDs.** An agent key's cleared IDs at point X are the IDs of its declared family that two
  independent person checks have cleared (§3.3). Every ID of a commit that earned a verdict counting
  toward the lane **before the opt-in point** is cleared too, so an opted-in repository does not start
  every key on probation.
- **Same model:** every ID of the commit is cleared.
- **New model ID:** the commit's model is known, of the key's declared family, and holds at least one
  ID not yet cleared. Alternating between cleared IDs (A, B, A) is never a change, and two branches on
  different IDs merging in either order change nothing once both are cleared.
- **Family change:** a known model of a family other than the key's declared family at X.
- **Unknown:** as §2.2.

## 3. The agent's lane (CLI-INV-178)

### 3.1 Closing event 7: model

P9 §2's closing events gain:

> 7. an in-scope commit (§1.5) of the agent key's model history (§1.2) declares a model that is
>    **unknown** or of a **family other than the key's declared family**.

**Dating (r1 M7):**
- When the commit's declaration is unknown, or names another family than the one the key was declared
  with **at the commit's landing**, the event is dated by the commit's landing, as events 1–5 are.
- When a person later changes the key's declared family in the policy, earlier commits of the old
  family become event 7 **dated at that person's policy commit**. Such an event is a **re-declaration**:
  it resets the lane (earning after it needs the new family) but never flags earlier seals as "sealed
  by a lane since closed", because it is a person's decision, not evidence about those seals.

The reason names the commit and why, e.g.
`closed: 3bc16e1e7cc9 declares no model (Model: trailer missing); declare it and earn again` or
`closed: 3bc16e1e7cc9 declares gpt-5.2 (openai), not ag-claude's declared family anthropic`.

Event 7 applies only to the key's own signed, non-merge, in-scope commits. Unsigned or undeclared-key
agent work stays governed by P9's existing rule for unattributed work.

### 3.2 Earning

An earning verdict on an in-scope commit counts toward the lane only when the commit's model is known
and of the key's declared family at X (the verdict's own date is unchanged). An ACCEPTABLE review of
an unknown-model commit earns nothing, and the commit is still event 7. Out-of-scope commits earn as
in P9.

Reopening after event 7 follows P9: `earn_after` fresh earning verdicts newer than the latest closing
event.

### 3.3 Probation for a new model ID

An agent's lane is **on probation** at X while any in-scope commit of its model history up to X holds a
known declared-family ID that is not cleared (§2.3). The lane stays open (P9's state); probation only
forces spot checks.

**A person check (r1 M4, M8)** is one verdict that is all of:
- a person's verdict that **meets P9's earning rule** (a counting, independent person's key, not of
  any of the unit's roles, including its author and co-authors), so an operator who co-authors the
  agent's commits can never end its probation;
- ACCEPTABLE, or a spot check or override that agreed (P9 §5, §6);
- on a unit (or a person-reviewed commit) holding commits of the agent.

Each person check counts **once per unit**, and clears, for each of the agent's commits in that unit,
the IDs that commit declares. An ID is **cleared** when 2 person checks have cleared it.

While on probation:
- every fast-lane unit holding a commit of the agent with an uncleared ID is **always selected** for a
  spot check, whatever `sample_percent` says;
- the FL record carries `probation`: a JSON list (r1 L2) of `{"agent": <key>, "ids": [<uncleared
  ids>]}`, sorted by agent then id. The seal step computes it at the lane point (`S^1`, the same point
  P9 judges the lane at); `check` recomputes it at the same `S^1` and refuses a seal whose field
  differs: "<FL> says probation <x>, but at its seal it is <y>". Because both read `S^1`, checks that
  land on main after a PR branched change nothing for that seal;
- `sealSelected` treats a unit with a non-empty `probation` as selected (P10's first-two-uses
  mechanism);
- P9's pause at 2 unchecked spot checks applies unchanged, so an unattended probation pauses the lane,
  and a person review of any agent change both clears probation and needs no fast-lane unit (no
  deadlock).

A NEEDS_WORK on a probation commit is closing event 1, as always. Probation never extends a lane P9
would close.

## 4. The verifier (CLI-INV-179)

A verifier key's **seal history** is its FL records whose seal counts, in seal order (`S` in
first-parent order). Each one is judged in a **no-recompute mode** (`noProbation`, like P10's
`noUseIndex`): the history never recomputes earlier seals' own probation fields, so the cost stays
linear (r1 M5).

Each seal is in one of three **states**, computed at its `S^1` with the policy's person's version at
`S^1` (never at a later X, so a later policy edit cannot flip a past seal; r1 M5):

| State | When | Selection |
|---|---|---|
| `strict` | the key's first counting seal ever, or the first after a person changed its declared family, until `earn_after` agreeing independent person checks of its seals since then (r1 H4) | **every** seal is spot-checked |
| `probation` | its reported model holds an ID not among its cleared IDs, until `earn_after` agreeing independent person checks of seals carrying that ID; the first 2 such seals are forced | the first 2 forced, then **twice** `sample_percent` (P10's `precedentThreshold`) |
| `normal` | otherwise | P9's `sample_percent` |

- A verifier's **cleared IDs** are the IDs of seals that ended a `strict` or `probation` state.
- `strict` is the decision's **reset** (a new verifier key is the reset state, so declaring a fresh
  `fl-` key never escapes it); `probation` is its **flag + probation, plus a higher rate**; the two now
  differ measurably (r1 H4).
- An **unknown** reported model is a decline (P9 §4.2 step 3, unchanged): it never seals.
- **`sample_percent` 0 (r1 L7):** the doubled rate is 0 too, so a `probation` state past its 2 forced
  seals would never end on sampling alone; it ends on person checks, and every seal in it is forced
  while `sample_percent` is 0.
- The FL record carries `verifier_state`: `strict`, `probation`, or `normal`, and for `probation` the
  number of forced seals so far (`probation:1`, `probation:2`, `probation`). The seal step writes it;
  `check` recomputes it at `S^1` (in `noProbation` mode for the history) and refuses a seal whose
  field differs. `sealSelected` reads the signed field: `strict` and `probation:1`/`:2` select;
  `probation` uses the doubled threshold.
- Independence (P9 §4.2 step 2: the verifier's family differs from every unit agent's) is judged per
  seal as today, with the family at `S^1`.

## 5. Where it shows (CLI-INV-180, W-INV-18)

- **`report agents [--json]`:** each lane line adds the key's current model (`claude-opus-5-5,
  declared`) and, when it applies, `on probation: <ids> (<n> of 2 person checks)`. Commits before the
  opt-in read "before declarations". A closed lane's reason is event 7's sentence. JSON adds `model`,
  `model_state` (`known`, `unknown` or `before`), `model_source` (`declared`), `probation`, and each
  verifier's `verifier_state`.
- **Audit room:** the same, and probation spot checks are open exceptions like any unchecked spot check.
- **Now:** a probation spot check reads "spot-check this fast-lane review (probation: <agent> on
  <id>)"; a strict verifier's reads "(new verifier <key>)".
- **Review bench:** the Fast lane section shows each unit's agent models and the verifier's model and
  state. The person review page shows a commit's declared model, its `Model-Config:` digest and any
  attestation note beside the commit; it never changes a question or pre-selects an answer.
- **Warranty (W-INV-18, r1 M6):**
  - A v3 body may carry `models`: one entry per claiming commit it covers that is **`ag-`-signed and
    declares a model**, `{"commit": <sha>, "ids": [<id>...], "family": <name or "">, "source":
    "declared"}`, sorted by commit, never an empty list. Unsigned commits' trailers are never in it.
  - A `fast-lane` kind may carry `model`: the verifier's reported model.
  - **Verified against the clone:** `warranty verify --clone` refuses a body whose `models` entry
    differs from the commit's signed trailer, or whose fast-lane `model` differs from the FL record's,
    as W-INV-17 refuses mismatched precedent ids. Without a clone they are informational, and their
    absence means "no declaration", never "a person".
  - v1 and v2 bodies never carry them. Like W-INV-17, an older binary refuses a v3 body carrying them
    (strict parse, W-INV-1); the release notes say so.

## 6. Built for 2028 volume

- The model history is read in the same `git log` pass the lane already makes (one `%(trailers)`
  field more, merges skipped by `--no-merges` over the agent's commits), memoized per (agent key,
  point) with the lane.
- Normalization is a pure function of the declaration and the effective table.
- The verifier's seal history is judged in `noProbation` mode (§4), so it is linear in seals.
- `report agents --json` exposes model and probation per lane for a fleet supervisor.

## 7. Not in P12

- Any provider attestation scheme (§1.3); gating on `Model-Config:`.
- Probation lengths measured from escape rates (the measured-calibration item replaces the fixed 2
  and `earn_after`).
- Production truth per model (P11 outcomes by model); a model's track record across keys.
- Models of a person's own tooling: a person's review never needs a declaration.
- Rewriting history: commits before the opt-in stay "before declarations".

## 8. Residual risks (documented, not fixed)

- **A false declaration.** An operator can declare an old, cleared ID after switching. A signature
  proves who said it, not that it is true. Bounded by: the family bound to the key in a person's
  policy (a cross-family lie must be deliberate and ongoing); spot checks; P11's production truth.
- **A person's family map is trusted.** A person can list a new vendor's prefixes under a new family
  freely; only built-in prefixes are pinned (§2.1). The map is a person's visible commit.
- **Opt-in, not default.** An existing repository that never sets `model_required` gets display only.
  `init` turns it on for new ones.
- **Alias drift.** A provider can change what a fixed-looking ID serves. Only attestation (later)
  closes that.
- **Router commits.** A new ID in a router's list starts probation for that ID only; known IDs stay
  cleared.

## 9. Tests (planned; each must fail with its fix removed)

Calibration (Law 9): each rule test pairs a positive control (the rule fires) with a neutral case (an
unrelated difference survives), and each fix is calibrated by a reverted mutation in the code round.

1. **TestModelTrailer:** one ID; a router list; OpenRouter, Vertex and `[1m]` forms; two trailers
   (unparseable); a bad character; a `Model:` line in the body (not a declaration); an unsigned
   commit's trailer (display only, never a lane).
2. **TestModelNormalize:** prefix match with `-` and `.`; a `/` vendor segment; aliases by last part;
   a bare `o3` (known, not an alias) and a repository `alias` entry; mixed families; an unmatched ID.
3. **TestFamilyMap:** a family added; a built-in family's prefixes replaced (its markers kept); an
   overlapping prefix across families (invalid); a built-in prefix moved to another family (invalid);
   `agents[].model_family` naming an unknown family (invalid); an agent's edit of the map ignored.
4. **TestOptIn (r1 H1):** a seal made before `model_required` still counts after upgrade, with the same
   P10 use index and warranty; the same history after the opt-in closes the lane on a commit with no
   `Model:`.
5. **TestLaneModelClose:** an in-scope commit with no `Model:` closes; one of another family closes;
   reopens after `earn_after` declared-family earning verdicts; an ACCEPTABLE review of an unknown-model
   commit earns nothing; an `ag-`-signed base **merge** without `Model:` changes nothing (r1 H3); a
   `git revert` without `Model:` closes.
6. **TestFamilyRedeclare (r1 M7):** a person changes `agents[].model_family`; the lane resets at that
   policy commit; earlier seals are not flagged "sealed by a lane since closed".
7. **TestProbation:** a new ID keeps the lane open; its unit is selected though `sample_percent` is 0;
   two independent person checks clear it; a check by the commits' co-author does not (r1 M4); one
   verdict on a multi-commit unit counts once (r1 M8); alternating cleared IDs never re-open probation,
   and two branches on different IDs merged in either order end the same (r1 H2); a version change
   inside one unit; two unchecked probation spot checks pause the lane.
8. **TestProbationRecord:** `check` refuses an FL record whose `probation` field is missing or forged;
   a PR branched before checks landed on main keeps the probation computed at its `S^1`; neutral: an
   FL record for a unit with no agent on probation and an empty field verifies.
9. **TestVerifierStates (r1 H4, M5):** a new `fl-` key starts `strict`; a family change returns it to
   `strict`; a new reported ID gives `probation:1`, `:2`, then the doubled rate until `earn_after`
   checks; `sample_percent` 0 forces every probation seal; a forged `verifier_state` is refused; a
   later policy edit does not change a past seal's state.
10. **TestModelSurfaces:** `report agents` and `--json`; the Now wordings; the bench; the review page
    shows the declaration without pre-selecting; `Model-Config` and `Model-Attestation` never change a
    lane.
11. **TestWarrantyModels (W-INV-18):** a v3 body with `models` and a fast-lane `model` verifies and
    prints them; an empty list, an unsigned commit's entry, and a v1 or v2 body carrying either are
    refused; with a clone, a `models` entry or `model` that differs from the commit or FL record is
    refused.

## 10. Payoff (Law 11)

`docs/releases/p12/demo-model-change.sh` on a real repository (a bats clone, as P9–P11; no network with
`PROOFBOUND_DEMO_SOURCE`), ending `DEMO PASSED`:

1. A person commits the fast-lane policy with `model_required: true`; `ag-claude` is declared
   `anthropic`.
2. The agent's commits declare `Model: claude-opus-5-5`; it earns its lane (`report agents`: open,
   model `claude-opus-5-5, declared`).
3. Its next commit declares `claude-opus-5-6`: the lane stays open **on probation**; the next fast-lane
   unit is a forced spot check on Now; two independent person checks clear it; going back to
   `claude-opus-5-5` stays clear.
4. Its next commit declares `gpt-5.2`: the lane **closes** with event 7's sentence.
5. After it is earned again, a commit with no `Model:` closes it ("declares no model").
6. `warranty export` of an earlier change shows its declared model.

## 11. Contract rows (proposed)

| ID | Rule |
|---|---|
| CLI-INV-176 | §1: the `Model:` trailer's grammar and place; the model history (signed, non-merge); `Model-Config:` and `Model-Attestation:` recorded and shown, never judged; the verifier's acceptance unchanged; the `model_required` opt-in point at `L^1`. |
| CLI-INV-177 | §2: `model_families` over the built-in table, keeping markers; the overlap, built-in-move and unknown-family refusals; `modelOf`'s normalization, aliases and states; cleared IDs and what counts as a change. |
| CLI-INV-178 | §3: closing event 7 and its dating (re-declaration never flags seals); earning only on known declared-family in-scope commits; probation by uncleared IDs, independent person checks counted once per unit, the forced spot checks, the FL record's `probation` recomputed at `S^1`. |
| CLI-INV-179 | §4: the verifier's `strict`, `probation` and `normal` states at `S^1` in `noProbation` mode; `verifier_state` recomputed at check; the forced and doubled selection; `sample_percent` 0. |
| CLI-INV-180 | §5: `report agents`, the Audit room, Now, the Review bench and the review page show the model, the scope and probation. |
| W-INV-18 | §5: the v3 body's optional `models` (signed commits only) and the fast-lane kind's optional `model`; clone verification refuses a mismatch; v1 and v2 never carry them. |

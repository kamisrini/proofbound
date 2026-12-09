# Spec: model-change awareness (P12)

**Status:** draft 1, 2026-12-09, for non-author review round 1 of at most 2 (Law 11).

Decision: `VD-p12-model-change-awareness-2026-12-09`. DoD: [ROADMAP.md](../../ROADMAP.md) "P12 —
Model-change awareness". Intent: `CI-model-change-awareness-y8b9j7`.
**Contract rows (proposed):** CLI-INV-176..180 and W-INV-18. Builds on the earned fast lane
([p9-fast-lane-spec.md](p9-fast-lane-spec.md)), precedents ([p10-precedent-ledger-spec.md](p10-precedent-ledger-spec.md))
and production truth ([p11-production-truth-spec.md](p11-production-truth-spec.md)).

## 0. The problem

**In 2028** models update roughly monthly, often silently behind the same name. Routers pick a model
per request, and fleets mix families. P9's lane trusts an agent key because of its track record, but
that record was earned by whatever model sat behind the key at the time. Today a swap is invisible:
the lane, its seals and the warranty carry straight over.

**What P12 adds:**
- each agent commit **declares its model** in a signed trailer;
- model IDs **normalize** to a family and a version, through the built-in table plus the
  repository's own map;
- a **new version** of the key's family keeps the lane open under **probation**: its fast-lane units
  are always spot-checked until people have checked 2 of its changes on that version;
- a **new family**, a family other than the key's declared one, or an **unknown** model **closes**
  the lane (closing event 7), which reopens only on fresh evidence from the declared family;
- a verifier's version change puts it on probation, and a change of its declared family restarts its
  probation from zero;
- the model is shown on every surface that shows the lane, and in the warranty, as **declared**
  (P12 verifies no attestation; §1.3).

**What must not change:**
- A person's review never depends on a model declaration; only the fast lane, which counts trust in
  an agent, does.
- Lanes, eligibility and seals stay computed from the repository at a point, never stored (P9 §2).
- Everything P9, P10 and P11 decide still holds; P12 only adds a closing event, an eligibility fact,
  and forced spot checks.
- No model catalog that Proofbound must keep current; no behavioral fingerprinting; no gate on
  prompt or configuration lineage (VD §2, §3).

## 1. The declaration (CLI-INV-176)

### 1.1 The agent's commit

An agent's harness writes, in the commit message's final trailer block (the same block as `Intent:`
and `Co-Authored-By:`, kernel trailer grammar):

```text
Model: claude-opus-5-5
```

- The value is one model ID, or several separated by `,` when a router used several for one commit.
  Each ID is lowercase ASCII letters, digits, `.`, `-`, `_` and `:`, 1 to 64 characters, at most 8 IDs.
  Anything else makes the declaration **unparseable**, which is **unknown** (§2.2).
- At most one `Model:` trailer per commit. Two or more are unparseable.
- A `Model:` line outside the final trailer block is not a declaration (the same rule as `Intent:`,
  learned 2026-11-16).
- The declaration is trusted only as far as its signature: P9 already requires a lane commit to be
  signed by its `ag-` key, and the SSH signature covers the message. An unsigned commit's trailer is
  read for display only and never selects a lane (P9 §2 unchanged).

### 1.2 Optional lineage: `Model-Config:`

`Model-Config: sha256:<64 hex>` (a digest the harness computes over its system prompt and tool set) is
**recorded and shown, never judged**. A malformed value is shown as malformed and changes nothing.
Gating on it is out of scope (VD §2).

### 1.3 Optional attestation: `Model-Attestation:`

`Model-Attestation: <scheme>:<payload>` reserves the slot for signed provider metadata (VD §3).
P12 ships **no** scheme verifier. So every model is shown as **declared**, an attestation is shown as
"attestation present, not verified (scheme <scheme>)", and it never changes a lane, a seal or a check.
A future scheme verifier makes "attested" possible without changing this format.

### 1.4 The verifier

A verifier's model is already the `model` field of its FL record, reported by its reply and required
to map to its declared family (P9 §4.2 step 3, CLI-INV-152). P12 reads that field; it adds no verifier
trailer.

## 2. Families and versions (CLI-INV-177)

### 2.1 The family map

The fast-lane policy (`.proofbound/fast-lane.json`, a trust input read only from a person's version,
P9 §1) gains one optional field:

```json
"model_families": {"acme": ["acme-coder", "acme-chat"], "anthropic": ["claude", "anthropic-"]}
```

- Each key is a family name (lowercase letters, digits and `-`, 1 to 32 characters). Each value is a
  non-empty list of model ID prefixes in the §1.1 alphabet.
- The effective table is the built-in table (`modelFamilies`: anthropic, openai, google) with each
  named family **replaced** by the repository's entry, and new families added.
- A prefix listed under two families is refused: the policy is invalid, so every lane closes with that
  reason (P9 §1's existing rule for an invalid policy).
- The policy's `agents[].model_family` and `verifiers[].model_family` must name a family of the
  effective table; otherwise the policy is invalid. This is P9's closed-table rule, opened to the
  repository's map.
- Unknown fields stay refused (P9 §1).

### 2.2 Normalization

`modelOf(declaration, table)` gives a family, a version and a state:

1. Split the value on `,`, trim each, and drop nothing: an empty element is unparseable.
2. An ID **matches** a prefix `p` when it equals `p` or starts with `p` followed by `-`, `.`, `:` or
   `_` (`modelFamilyOf`'s rule, plus `:` and `_`).
3. **Aliases are unknown:** an ID that equals a prefix exactly (`claude`), or whose last `-`/`.`
   separated part is `latest`, `auto`, `default` or `preview`, is unknown, because it names no fixed
   model.
4. All IDs must match the same family; otherwise **unknown** ("mixed families").
5. The **version** is the sorted, de-duplicated list of IDs joined by `,`.

States:
- **known**: family and version set;
- **unknown**: missing, unparseable, an alias, an unmatched ID, or mixed families. Unknown is never
  treated as matching any family (no PASS by absence).

### 2.3 What counts as a change

Per agent key, its **model history** is its `ag-`-signed commits in first-parent order (P9 §2's
order), each with its normalized model.

- **Same model:** the same version as the key's previous commit.
- **Version change:** a known model of the key's declared family with a version different from the
  previous **known** model's version. The first known model after unknown ones is a version change
  too.
- **Family change:** a known model of a family other than the key's declared family (at the point the
  lane is computed).
- **Unknown:** as §2.2.

## 3. The agent's lane (CLI-INV-178)

### 3.1 Closing event 7: model

P9 §2's closing events gain:

> 7. one of the agent key's `ag-`-signed commits declares a model that is **unknown** or of a
>    **family other than the key's declared family**. It is dated by the commit itself (its
>    first-parent landing, as events 1–5 are).

The reason names the commit, what it declared and why it does not count, e.g.
`closed: 3bc16e1e7cc9 declares no model (Model: trailer missing); declare it and earn again` or
`closed: 3bc16e1e7cc9 declares gpt-5.2 (openai), not ag-claude's declared family anthropic`.

- The family is judged against the key's declared family **at the point X** the lane is computed. So a
  person who changes a key's declared family in the policy makes every earlier commit of the old
  family a closing event at X: the lane **resets**, as the decision says, and the switch is a
  person's visible commit.
- Event 7 needs a model history, which needs the `ag-` signature, so it applies only to the key's own
  signed commits. Unsigned or undeclared-key agent work stays governed by P9's existing rule for
  unattributed work.

### 3.2 Earning

A P9 earning verdict counts toward the lane only when its commit's model is **known and of the key's
declared family** at X. An ACCEPTABLE review of an unknown-model commit earns nothing (it is still
event 7 on that commit).

Reopening after event 7 follows P9: `earn_after` fresh earning verdicts newer than the latest closing
event. So after a reset, the lane is earned again on declared-family commits only.

### 3.3 Probation on a version change

After a **version change** at commit `c` (§2.3), the lane stays open but is **on probation** until
**2 person checks** of the agent's commits at or after `c`, with `c`'s version, exist at X. A person
check is either:
- a counting person's ACCEPTABLE earning verdict on such a commit, or
- a spot check or override on such a commit that agreed (P9 §5, §6).

While on probation:
- every fast-lane unit containing a commit of the agent at or after `c` is **always selected for a
  spot check**, whatever `sample_percent` says;
- the FL record carries `probation: "<agent key>@<version>"` for each such agent, sorted, so the
  selection is part of what the verifier signs. The seal step writes it; `check` recomputes it at the
  lane point (`S`'s first parent, as P10 recomputes a precedent's use index) and refuses a seal whose
  field differs: "<FL> says probation <x>, but at the seal it is <y>";
- `sealSelected` treats a unit with a non-empty `probation` field as selected (the same mechanism as
  P10's first two precedent uses);
- P9's pause at 2 unchecked spot checks applies unchanged, so an unattended probation pauses the lane.

A NEEDS_WORK on a probation commit is closing event 1, as always. Probation never extends a lane that
P9 would close.

A version change inside a unit's commits starts probation at the earliest changed commit.

## 4. The verifier (CLI-INV-179)

A verifier key's **model history** is its counting FL records in seal order (`S` in first-parent
order), each with its normalized reported model.

- **Unknown** reported model: the reply is a decline (P9 §4.2 step 3, unchanged). It never seals.
- **Version change** (a model of the verifier's declared family whose version differs from its
  previous counting FL record's): the verifier is **on probation**. Its next 2 seals are always
  spot-checked, then its seals are spot-checked at **twice** `sample_percent` (P10's
  `precedentThreshold`) until `earn_after` of its seals on the new version have been checked by a
  person and agreed.
- **Family change** (a person changes `verifiers[].model_family` for the key): the same probation,
  **restarted from zero** under the new family: seals before the change never count toward it.
  Independence (P9 §4.2 step 2: the verifier's family differs from every unit agent's family) is
  judged per seal as today, with the new family.
- The FL record carries `verifier_probation: "<n>"`, the number of agreeing person checks so far on
  the current version (0 when the verifier is not on probation is written as an empty field). `check`
  recomputes it at the lane point and refuses a seal whose field differs. `sealSelected` selects a unit
  when the field is `0` or `1`, and uses the doubled threshold while it is below `earn_after`.

A verifier's first counting seal ever starts no probation (P9 already trusts a declared verifier from
its first seal); only a change does.

## 5. Where it shows (CLI-INV-180, W-INV-18)

- **`report agents [--json]`:** each lane line adds the key's current model (`claude-opus-5-5,
  declared`), and `on probation since <commit12> (<n> of 2 person checks)` when it applies. A closed
  lane's reason is event 7's sentence. JSON adds `model`, `model_state` (`known` or `unknown`),
  `model_source` (`declared`) and `probation`.
- **Audit room:** the lane list shows the same; probation spot checks are open exceptions like any
  unchecked spot check.
- **Now:** a probation spot check reads "spot-check this fast-lane review (probation: <agent> moved to
  <version>)".
- **Review bench:** the Fast lane section shows each unit's agent models and the verifier's model,
  with "probation" when it applies. The person review page shows a commit's declared model, its
  `Model-Config:` digest and any attestation note, as information beside the commit; it never changes
  a question or pre-selects an answer.
- **Warranty (W-INV-18):** a v3 body may carry `models`: one entry per claiming commit it covers that
  declares a model, `{"commit": <sha>, "models": [<id>...], "family": <name or "">, "source":
  "declared"}`, sorted by commit, never an empty list. A `fast-lane` kind may carry `model`: the
  verifier's reported model from its FL record. Both are optional; v1 and v2 bodies never carry them.
  `warranty verify` prints them. They are informational: verification does not depend on them, and
  their absence means "no declaration", never "a person".

## 6. Built for 2028 volume

- The model history is read in the same `git log` pass the lane already makes over the agent's
  commits (one `%(trailers)` field more), memoized per (agent key, point) with the lane.
- Normalization is a pure function of the declaration and the effective table.
- The verifier history reuses `sealedUnits`; probation counts reuse the spot-check pass.
- `report agents --json` exposes model and probation per lane for a fleet supervisor.

## 7. Not in P12

- Any provider attestation scheme (§1.3); gating on `Model-Config:`.
- Probation lengths measured from escape rates (the measured-calibration item replaces the fixed 2
  and `earn_after`).
- Production truth per model (P11 outcomes by model); counting a model's track record across keys.
- Models of a person's own tooling: a person's review never needs a declaration.
- Rewriting history: commits before an agent's harness writes `Model:` stay unknown.

## 8. Residual risks (documented, not fixed)

- **A false declaration.** An operator can declare the old model after switching. A signature proves
  who said it, not that it is true. Bounded by: the family bound to the key in a person's policy (a
  cross-family lie must be deliberate and ongoing); spot checks; P11's production truth.
- **Upgrade friction, by design.** On upgrade, every lane whose agent's recent commits lack `Model:`
  closes (event 7) until the harness declares it and the lane is earned again. The release notes say so
  first.
- **Alias drift.** A provider can change what a fixed-looking ID serves. Only attestation (later)
  closes that.
- **Router commits.** A commit made by several models of one family is one version (the joined
  list); a new combination is a version change, so routers trigger probation often. Accepted: it is
  the safe direction.

## 9. Tests (planned; each must fail with its fix removed)

Calibration controls (Law 9): every rule test pairs a positive control (the rule fires) with a neutral
one (an unrelated change survives), and each fix is calibrated by a reverted mutation in the code round.

1. **TestModelTrailer:** one ID, a router list, two trailers (unparseable), a bad character, a
   `Model:` line in the body (not a declaration), an unsigned commit's trailer (display only).
2. **TestModelNormalize:** prefix match with each separator; aliases (`claude`, `…-latest`, `auto`);
   mixed families; an unmatched ID; version de-duplication and order.
3. **TestFamilyMap:** a repository family added; a built-in family replaced; a prefix under two
   families (policy invalid, every lane closed); `agents[].model_family` naming an unknown family
   (invalid); an agent's edit of the map ignored (person's version only).
4. **TestLaneModelClose:** an earned lane closes on a commit with no `Model:`; on a commit of another
   family; reopens after `earn_after` declared-family earning verdicts; an ACCEPTABLE review of an
   unknown-model commit earns nothing.
5. **TestLaneFamilyReset:** a person changes `agents[].model_family`; earlier commits of the old family
   close the lane at X; the switch is visible as the policy commit.
6. **TestProbation:** a version change keeps the lane open; the next unit is selected though
   `sample_percent` is 0; after 2 person checks on the new version it is not; a NEEDS_WORK on a
   probation commit closes the lane; two unchecked probation spot checks pause it.
7. **TestProbationRecord:** `check` refuses an FL record whose `probation` field differs from the
   recomputed one (both a missing and a forged field); a neutral field order change survives.
8. **TestVerifierProbation:** a verifier's version change forces its next 2 seals, then the doubled
   rate until `earn_after` agreed checks; a family change restarts it; `verifier_probation` forged is
   refused.
9. **TestModelSurfaces:** `report agents` and `--json` fields; the Now wording; the bench shows the
   models; the review page shows the declaration without pre-selecting.
10. **TestWarrantyModels (W-INV-18):** a v3 body with `models` and a fast-lane `model` verifies and
    prints them; an empty `models` list is refused; a v1 or v2 body carrying either is refused.

## 10. Payoff (Law 11)

`docs/releases/p12/demo-model-change.sh` on a real repository (a bats clone, as P9–P11; no network
with `PROOFBOUND_DEMO_SOURCE`), ending `DEMO PASSED`:

1. A person commits the fast-lane policy; `ag-claude` is declared `anthropic`.
2. The agent's commits declare `Model: claude-opus-5-5`; it earns its lane (`report agents`: open,
   model `claude-opus-5-5, declared`).
3. Its next commit declares `claude-opus-5-6`: the lane stays open **on probation**; the next fast-lane
   unit is a forced spot check on Now; two person checks end probation.
4. Its next commit declares `gpt-5.2`: the lane **closes** with event 7's sentence.
5. A commit with no `Model:` after reopening closes it again ("declares no model").
6. `warranty export` of an earlier change shows its declared model.

## 11. Contract rows (proposed)

| ID | Rule |
|---|---|
| CLI-INV-176 | §1: the `Model:` trailer's grammar and place; `Model-Config:` and `Model-Attestation:` recorded and shown, never judged; the verifier's model is its FL record's `model`. |
| CLI-INV-177 | §2: `model_families` in the fast-lane policy over the built-in table; refusals; `modelOf`'s normalization, aliases and states; what counts as a version or family change. |
| CLI-INV-178 | §3: closing event 7; earning only on known declared-family commits; probation on a version change, its forced spot checks, the FL record's `probation` field recomputed at check. |
| CLI-INV-179 | §4: verifier probation on a version change and restarted on a family change; `verifier_probation` recomputed at check; the forced and doubled selection. |
| CLI-INV-180 | §5: `report agents`, the Audit room, Now, the Review bench and the review page show the model and probation. |
| W-INV-18 | §5: the v3 body's optional `models` and the fast-lane kind's optional `model`, their shape, and that v1 and v2 never carry them. |

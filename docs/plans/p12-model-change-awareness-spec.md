# Spec: model-change awareness (P12)

**Status:** draft 3, 2026-12-09, **accepted for build** after two non-author rounds (Law 11). Round 2
returned NEEDS_WORK: 2 HIGH, 10 MED and 7 LOW. Every HIGH and MED is folded in (marked "r2"); M10 (the
opt-in needs the owner) was already settled by the owner. The definitional LOWs (L1–L3, L5–L7) are
folded in too; L4 is recorded in `DEF-P12-SPEC-LOWS-001`. Round 1 returned NEEDS_WORK: 4 HIGH, 8 MED
and 8 LOW, all folded into draft 2 (marked "r1"). **Owner, 2026-12-09:** the model requirement starts
at a person's explicit opt-in (§1.5, r1 H1's fix), on by default for new policies ("go with
recommendations"; VD amended).

**Built 2026-12-09, with these differences from the text below** (the text keeps its draft-3 wording;
this note and `kernel/internal/cli/SPEC.md` CLI-INV-176..180 and W-INV-18 are what the code does):
- `proofbound init` writes no fast-lane policy, so "on by default for new policies via init" is
  carried by the documented policy (`docs/releases/p12/README.md`, the P12 demo), which sets
  `model_required: true`.
- The history mode's single judgment (§4, §6) is memoized across points, keyed on everything it
  reads at the judging point: the FL record's bytes and the commit that added it, the bytes of every
  record it cites, the verifier's declared key and the unit FIXFWD records make of it (code round M2).
- A verifier's clearings count only from the newest run of person policy commits declaring its
  current family (code round M1), so a change of family and back starts `strict` again.
- A warranty `models` entry lists the declaration's well-formed IDs even when they map to no family
  (`family` ""); a malformed declaration has no entry.
- Clone verification is `warranty verify --repo <clone>` (the existing flag); the text's `--clone`
  means it.
- A seal under model checks writes the two FL fields as new allowed fields of
  `proofbound.fast-lane-record.v1`; an older binary refuses such a record (the README says so).

Decision: `VD-p12-model-change-awareness-2026-12-09` (amended 2026-12-09). DoD:
[ROADMAP.md](../../ROADMAP.md) "P12 — Model-change awareness". Intent: `CI-model-change-awareness-y8b9j7`.
**Contract rows (proposed):** CLI-INV-176..180 and W-INV-18. Builds on the earned fast lane
([p9-fast-lane-spec.md](p9-fast-lane-spec.md)), precedents ([p10-precedent-ledger-spec.md](p10-precedent-ledger-spec.md))
and production truth ([p11-production-truth-spec.md](p11-production-truth-spec.md)).

**Where this spec makes the decision precise (r1 L5, r2 M10).** None is a silent re-decision. Each one
either applies a rule the decision states, or is the owner's amendment:
- **Opt-in (owner's amendment):** "a missing model resets the lane" applies from a person's opt-in
  (§1.5), so history before P12 is never voided.
- **Attestation:** the decision says "verified when present". P12 ships no scheme verifier, so an
  attestation is recorded and shown as not verified (§1.3).
- **Verifier, unknown model:** "Unknown → Reset" is a **decline** for a verifier, which is stricter. An
  alias or an unmatched ID never seals (§1.4).
- **Verifier, reset:** "Reset" for a verifier is the `strict` state, and a **new** `fl-` key starts in
  it (§4). Otherwise declaring a fresh key would escape the reset.
- **Verifier, probation length:** "a higher rate until probation ends" means probation ends after
  `earn_after` agreeing checks, not 2. The verifier is "held stricter".
- **Agent, probation:** "next 2 changes always spot-checked" means "until 2 independent person checks
  on 2 distinct changes clear the new ID" (§3.3). A person-reviewed change counts too, so probation
  never waits on fast-lane units alone.
- **Aliases:** aliases are IDs whose last part is `latest`, `auto`, `default` or `preview`. A bare
  prefix such as `o3` is a fixed model, not an alias (§2.2).

## 0. The problem

**In 2028** models update roughly monthly, often silently behind the same name. Routers pick a model
per request, and fleets mix families. P9's lane trusts an agent key because of its track record, but
that record was earned by whatever model sat behind the key at the time. Today a swap is invisible:
the lane, its seals and the warranty carry straight over.

**What P12 adds:**
- each agent commit **declares its model** in a signed trailer;
- model IDs **normalize** to a family and a set of IDs, through the built-in table plus the
  repository's own map, one normalizer for agents and verifiers alike;
- a **new model ID** of the key's family keeps the lane open under **probation**. Fast-lane units
  holding the new ID are always spot-checked until independent person checks on 2 distinct changes
  clear it;
- a **family other than the key's declared one**, or an **unknown** model, **closes** the lane
  (closing event 7). It reopens only on fresh evidence from the declared family;
- a **new verifier key**, or a verifier's **family change**, starts it **strict**: every seal is
  spot-checked until it earns trust. A verifier's **new model ID** puts it on a lighter probation;
- the model is shown on every surface that shows the lane, and in the warranty, as **declared**.

**What must not change:**
- A person's review never depends on a model declaration. Only the fast lane does.
- Lanes, eligibility and seals stay computed from the repository at a point, never stored (P9 §2).
- **A seal that counted before P12 still counts after it (r1 H1, r2 H1).** It keeps the same lane, the
  same P10 use indexes and the same warranty, including an FL record in the pre-P12 wire format.
- Everything P9, P10 and P11 decide still holds. P12 adds a closing event, an earning filter, forced
  spot checks, a stricter in-scope verifier acceptance, and display.
- No model catalog that Proofbound must keep current. No behavioral fingerprinting. No gate on prompt
  or configuration lineage (VD §2, §3).

## 1. The declaration (CLI-INV-176)

### 1.1 The agent's commit

An agent's harness writes `Model:` in the commit message's final trailer block. That is the same block,
under the same kernel trailer grammar, as `Intent:`:

```text
Model: claude-opus-5-5
```

- The value is one model ID, or several separated by `,` when a router used several for one commit.
- **Grammar:** each ID is 1 to 128 characters of ASCII letters, digits and `. - _ : / @ [ ]`, at most 8
  IDs. IDs are lowercased. OpenRouter IDs (`anthropic/claude-opus-5-5`), Vertex IDs
  (`claude-opus-5-5@20261101`) and suffixes such as `[1m]` parse. Anything else is **unparseable**,
  which is **unknown** (§2.2).
- A commit has at most one `Model:` trailer. Two or more are unparseable.
- A `Model:` line outside the final trailer block is not a declaration.
- The declaration is trusted only as far as its signature. P9 already requires a lane commit to be
  signed by its `ag-` key, and the SSH signature covers the message. An unsigned commit's trailer is
  shown for information only, labelled unsigned. It never selects or affects a lane.

### 1.2 Which commits carry a model (r1 H3, r2 M1)

The **model history** of an agent key is its `ag-`-signed commits in first-parent order (P9 §2's
order), with one exception: a **clean merge**.

- **A clean merge** has two parents and the tree git's automatic merge of those parents produces.
  `cleanBaseMerge`'s tree test applies, without its condition on the base. A clean merge is written by
  git, not by the harness, so it is left out of the model history. It is neither a closing event nor
  an earning commit.
- **Any other `ag-`-signed merge** carries code the agent chose: a conflict resolution, or a tree that
  is not the automatic one. It must declare `Model:` like any commit. An undeclared one is unknown,
  which is event 7 (§3.1), and **never earns** (§3.2).
- Root commits are kept, as `git log --no-merges` keeps them.
- Every non-merge commit the harness makes, including `git revert`, fixups and autosquash results,
  carries `Model:`. The release notes show how a harness configures git to write it.

### 1.3 Optional trailers, recorded and never judged

- `Model-Config: sha256:<64 hex>` is a digest of the harness's system prompt and tool set. It is
  recorded and shown, and a malformed value is shown as malformed. It never changes a lane, a seal or a
  check.
- `Model-Attestation: <scheme>:<payload>` is the slot for signed provider metadata. P12 ships **no**
  scheme verifier. An attestation is shown as "attestation present, not verified (scheme <scheme>)" and
  never changes a lane, a seal or a check. Every model is shown as **declared** until a verifier exists.

### 1.4 The verifier's model (r2 H2)

A verifier's model is the `model` field of its FL record, which its reply reports. Its **ID set** is
the field split on `,`, each element trimmed and lowercased. Claude Code reports several models joined
by `, `.

- An **in-scope** seal (§1.5) is accepted only when `modelOf` (§2.2) over the **effective table at
  `S^1`** gives a **known** model of the verifier's declared family. An alias such as `gpt-5-latest`,
  an unmatched ID or mixed families is a **decline**, so the verifier never seals. A verifier of a
  repository-added family (§2.1) is accepted through the same table.
- An **out-of-scope** seal keeps P9's acceptance exactly (`modelFamilyOf` over the built-in table). So a
  seal made before the opt-in keeps counting.
- The verifier's ID set is not held to §1.1's character grammar. Only its normalization decides.

### 1.5 Scope: the opt-in point (r1 H1, r2 H1, M2, L1, L5)

The fast-lane policy gains `"model_required": true`. Scope is judged **at the point X being computed**,
from X's first-parent history.

- **A commit is in scope** when the person's policy version at its landing's first parent (`L^1`) has
  `model_required: true`. The landing is the first-parent commit of X that brought the commit in, as P11
  defines it, so a PR branch and main can differ (r2 L1).
- **A seal is in scope** when the person's policy at its `S^1` has `model_required: true`.
- **No policy, or an invalid one, at that point: out of scope.** The fast lane is then off or closed
  anyway (r2 L5).
- **The first opt-in** is the first commit in X's first-parent history whose person's policy version
  has `model_required: true`.
- **Out of scope** reads "before declarations" when it is before the first opt-in, and "model checks off
  since <sha>" when it is after the first opt-in.
  - Out-of-scope work is never a closing event, and it earns as in P9.
  - An out-of-scope seal carries neither `probation` nor `verifier_state`. `check` requires both fields
    to be **absent**, so an FL record in the pre-P12 wire format verifies unchanged.
- **Legacy clearing happens only before the first opt-in (r2 M2).**
  - Before the first opt-in, every ID of an agent commit that earned a counting verdict is cleared, and
    every ID of a counting seal is cleared for its verifier.
  - Its seals also count in the verifier's history, so a key with seals from before the first opt-in is
    not "new".
  - In a later "checks off" window, work earns as in P9 but clears **no** ID, and its seals never take
    a key out of `strict`.
  - So switching `model_required` off and on launders nothing. Legacy clearing is usually empty in
    practice: harnesses rarely write `Model:` before a repository opts in, so most keys start on
    probation, which is the safe direction.
- `proofbound init` writes new fast-lane policies with `model_required: true`. An existing repository
  opts in with one commit.

## 2. Families and IDs (CLI-INV-177)

### 2.1 The family map

The fast-lane policy (`.proofbound/fast-lane.json`, read only from a person's version, P9 §1) gains one
optional field:

```json
"model_families": {"acme": ["acme-coder", "acme-chat"],
                   "anthropic": ["claude", "anthropic.claude", "us.anthropic.claude"],
                   "alias": ["claude-sonnet-house"]}
```

- Each key is a family name: lowercase letters, digits and `-`, 1 to 32 characters. Each value is a
  non-empty list of lowercase model ID prefixes. The example adds Bedrock's `anthropic.claude-…` IDs,
  which are unknown by default (r2 L2; the release notes say so).
- **The effective table** is the built-in table (`modelFamilies`: anthropic, openai, google) with these
  changes:
  - each named family's **model prefixes** are replaced by the repository's list;
  - new families are added;
  - a replaced built-in family keeps its built-in git-identity `Markers`, which P9's unattributed-work
    rule still uses.
- **`alias` is reserved (r2 M9).** Its entries are **exact IDs**, not prefixes, and are checked before
  family matching. Its entries are exempt from the two refusals below. `alias` can never be an agent's
  or a verifier's `model_family`.
- **Refused, making the policy invalid** (every lane closes with the reason, P9 §1's rule):
  - a prefix that equals, or extends at a separator (`-`, `.`), a prefix of another family. So no ID
    ever matches two families;
  - a **built-in prefix, or an extension of one, listed under a family other than its built-in
    family**. So no map can move `gpt-5` into `anthropic`. P9's independence check, which compares
    family names, then cannot be fooled by a remap;
  - an `agents[].model_family` or `verifiers[].model_family` not in the effective table, or `alias`.
- Unknown fields stay refused (P9 §1).
- **Compatibility:** the schema stays `proofbound.fast-lane.v1`. A pre-P12 binary refuses a policy
  carrying `model_families` or `model_required`, and closes every lane. A repository must upgrade every
  CI binary before it opts in. The release notes say so first.

### 2.2 Normalization: `modelOf`

`modelOf(declaration, table)` gives a family, an ID set and a state. One function serves agents (§1.1)
and in-scope verifiers (§1.4).

1. Split on `,` and trim each element. An empty element is unparseable.
2. An ID that equals an `alias` entry is an **alias**.
3. For matching only, drop everything up to and including the last `/`, so `anthropic/claude-opus-5-5`
   matches as `claude-opus-5-5`. The ID set keeps the full ID.
4. An ID **matches** a prefix `p` when it equals `p`, or starts with `p` followed by `-` or `.`. This is
   `modelFamilyOf`'s rule. Prefixes never overlap (§2.1), so the match is unique.
5. **An alias is also** an ID whose last part, after the last `-`, `.`, `@` or `:`, is `latest`, `auto`,
   `default` or `preview` (r2 L3). So `x@latest` and `qwen:latest` are aliases too. A bare prefix such
   as `o3` or `claude` is a known model, not an alias.
6. All IDs must match the same family. Otherwise the model is **unknown** ("mixed families").
7. The **ID set** is the de-duplicated set of lowercased IDs.

States:
- **known:** a family and an ID set;
- **unknown:** missing, unparseable, an alias, an unmatched ID, or mixed families. Unknown never matches
  any family (no PASS by absence).

### 2.3 What counts as a change (r1 H2)

A change is judged by **set membership, never by sequence**:
- **Same model:** every ID of the commit is cleared (§3.3, and §1.5's legacy clearing).
- **New model ID:** the commit's model is known, of the key's declared family, and holds at least one
  ID not yet cleared. Alternating between cleared IDs (A, B, A) is never a change. Two branches on
  different IDs, merged in either order, change nothing once both IDs are cleared.
- **Family change:** a known model of a family other than the key's declared family at X.
- **Unknown:** as §2.2.

## 3. The agent's lane (CLI-INV-178)

### 3.1 Closing event 7: model

P9 §2's closing events gain:

> 7. an in-scope commit (§1.5) of the agent key's model history (§1.2) declares a model that is
>    **unknown** or of a **family other than the key's declared family**.

**Dating:**
- The event is dated by the commit's landing, as events 1–5 are, when the commit's declaration is
  unknown, or when it names another family than the one the key was declared with at the commit's
  landing.
- When a person later changes the key's declared family in the policy, earlier commits of the old
  family become event 7 **dated at that person's policy commit**. Such an event is a
  **re-declaration**. It resets the lane, so earning after it needs the new family. It never flags
  earlier seals as "sealed by a lane since closed", because it is a person's decision, not evidence
  about those seals.

The reason names the commit and why, for example
`closed: 3bc16e1e7cc9 declares no model (Model: trailer missing); declare it and earn again`, or
`closed: 3bc16e1e7cc9 declares gpt-5.2 (openai), not ag-claude's declared family anthropic`.

Event 7 applies only to the key's own signed, in-scope commits of its model history. Unsigned agent
work, or work under an undeclared key, stays governed by P9's existing rule for unattributed work.

### 3.2 Earning

An earning verdict on an in-scope commit counts toward the lane only when the commit's model is known
and of the key's declared family at X. The verdict's own date is unchanged.
- An ACCEPTABLE review of an unknown-model commit earns nothing, and the commit is still event 7.
- An undeclared `ag-`-signed merge that is not clean never earns (§1.2).
- Out-of-scope commits earn as in P9.

Reopening after event 7 follows P9: `earn_after` fresh earning verdicts newer than the latest closing
event.

### 3.3 Probation for a new model ID (r1 M4, M8; r2 M5, M6)

**A person check** is one verdict that is all of:
- a person's verdict that **meets P9's earning rule**: a counting, independent person's key, not one of
  the unit's roles, including its author and co-authors. So an operator who co-authors the agent's
  commits never clears an ID;
- ACCEPTABLE, or a spot check or override that agreed (P9 §5, §6);
- on a unit, or a person-reviewed commit, holding the agent's in-scope commits.

A person check clears, for each of the agent's commits in that unit, the IDs the commit declares. **An
ID is cleared** when person checks on **2 distinct units or reviewed commits** have cleared it. Two
reviewers accepting the same change count as one change (r2 M6).

- **Pending IDs:** an agent's pending IDs at X are its in-scope commits' known declared-family IDs that
  are not cleared. `report agents` lists them as "pending". They force nothing by themselves. An ID seen
  once and then abandoned stays pending, but it never forces a later unit (r2 M5).
- **Forced spot checks:** a fast-lane unit is **always selected** for a spot check, whatever
  `sample_percent` says, when one of **its own** commits holds a pending ID of its agent.
- **The FL record's `probation` field:** a JSON list of `{"agent": <key>, "ids": [<pending ids of this
  unit's own commits>]}`, sorted by agent then ID. It is empty when no commit of the unit holds a
  pending ID, and absent for an out-of-scope seal.
  - The seal step computes it at the lane point, `S^1`, the same point P9 judges the lane at.
  - `check` recomputes it at the same `S^1`, and refuses a seal whose field differs: "<FL> says
    probation <x>, but at its seal it is <y>". Checks that land on main after a PR branched change
    nothing for that seal.
- `sealSelected` treats a unit with a non-empty `probation` as selected, the same mechanism as P10's
  first two precedent uses.
- P9's pause at 2 unchecked spot checks applies unchanged. A person review of any agent change clears
  IDs and needs no fast-lane unit, so probation cannot deadlock.

The lane stays open (P9's state) while IDs are pending. A NEEDS_WORK on a commit with a pending ID is
closing event 1, as always.

## 4. The verifier (CLI-INV-179, r1 H4, M5; r2 M3, M4, M8)

**A verifier person check** is a spot check or override of one of its seals by a person meeting P9's
earning rule. It **agrees** or **disagrees** (P9 §5).

**Cleared IDs, per ID.** A verifier's ID is cleared at point P when the latest `earn_after` person
checks of its seals carrying that ID, under its current declared family, landed at or before P, and all
of them agree (`decideLane`'s rule). A disagreeing check therefore keeps the ID uncleared until
`earn_after` fresh agreeing ones follow. A person who changes the key's declared family discards every
earlier clearing. §1.5's legacy clearing counts as cleared.

**The state of a seal**, computed at its `S^1` from the policy's person's version at `S^1`, never at a
later X:

| State | When | Field | Selection |
|---|---|---|---|
| `strict` | the key has **no** cleared ID under its current family at `S^1`: a new `fl-` key, or a key whose declared family changed | `strict` | always |
| `probation` | the seal's ID set holds an uncleared ID, while the key has some cleared ID | `probation:forced` for the first 2 seals carrying that ID, and for every such seal while `sample_percent` at `S^1` is 0 (r2 M4); otherwise `probation:<bp>`, with the doubled threshold `min(10000, sample_percent × 200)` at `S^1` written in | forced, or below the written threshold |
| `normal` | every ID of the seal is cleared | `normal` | P9's `sample_percent` |

- `strict` is the decision's **reset**: a new key is the reset state, so declaring a fresh `fl-` key
  never escapes it. `probation` is its **flag + probation, plus a higher rate**. The counters are per
  ID, so two uncleared IDs are judged separately.
- The FL record's `verifier_state` holds the field. The seal step writes it, and `check` recomputes it
  at `S^1` and refuses a seal whose field differs. `sealSelected` reads the signed field, never X's
  policy, so a later policy edit cannot flip a past seal's selection.
- Independence (P9 §4.2 step 2: the verifier's family differs from every unit agent's) is judged per
  seal as today, with the family at `S^1`.

**One history mode (r2 M8).** A seal's history at `S^1` judges earlier seals in a single **history
mode** that skips **both** self-referential recomputations: P10's use index (`noUseIndex`) and P12's
`probation` and `verifier_state`. Each seal's history judgment is memoized per seal, keyed by the
seal's blob and its `S^1`. So every seal's own fields are judged once, and the history is never
re-entered recursively.

## 5. Where it shows (CLI-INV-180, W-INV-18)

- **`report agents [--json]`:**
  - Each lane line adds the key's current model (`claude-opus-5-5, declared`), its pending IDs with
    their person checks so far (`pending: claude-opus-5-6 (1 of 2 changes)`), and "before declarations"
    or "model checks off since <sha>" when out of scope.
  - A closed lane's reason is event 7's sentence.
  - JSON adds `model`, `model_state` (`known`, `unknown`, `before` or `off`), `model_source`
    (`declared`), `pending`, and each verifier's `verifier_state` and cleared IDs.
- **Audit room:** the same. Forced spot checks are open exceptions like any unchecked spot check.
- **Now:** a forced spot check reads "spot-check this fast-lane review (new model: <agent> on <id>)",
  or "(new verifier <key>)" for a strict one.
- **Review bench:** the Fast lane section shows each unit's agent models, and the verifier's model and
  state. The person review page shows a commit's declared model, its `Model-Config:` digest and any
  attestation note beside the commit. It never changes a question or pre-selects an answer.
- **Warranty (W-INV-18, r2 M7):**
  - `warranty export` writes a **v3** body when any covered claiming commit is `ag-`-signed and
    declares a model, not only when a fast-lane verdict exists. A person-reviewed agent change then
    shows its model too.
  - The v3 body's `models` holds one entry per covered `ag-`-signed commit that declares a model:
    `{"commit": <sha>, "ids": [<id>...], "family": <name or "">, "source": "declared"}`. Entries are
    sorted by commit, and the list is never empty. `family` is `modelOf` over the effective table at
    the **exported commit**. Unsigned commits' trailers are never in it.
  - A `fast-lane` kind may carry `model`, the verifier's reported model.
  - **Verified against the clone:** `warranty verify --clone` refuses a body whose `models` list is not
    **exactly** the covered signed declaring commits, with their signed trailers. A missing entry and a
    differing entry are both refused. It also refuses a fast-lane `model` that differs from the FL
    record's. Without a clone they are informational, and an absent list means "no declaration", never
    "a person".
  - v1 and v2 bodies never carry them. Like W-INV-17, an older binary refuses a v3 body carrying them
    (strict parse, W-INV-1), and the release notes say so.

## 6. Built for 2028 volume

- The model history is read in the same `git log` pass the lane already makes, with one `%(trailers)`
  field more. Merges get one tree test each (§1.2). The history is memoized per (agent key, point) with
  the lane.
- Normalization is a pure function of the declaration and the effective table.
- The verifier's seal history uses the single history mode (§4), with each seal judged once and
  memoized.
- `report agents --json` exposes model, pending IDs and verifier state per lane, for a fleet supervisor.

## 7. Not in P12

- Any provider attestation scheme (§1.3), and gating on `Model-Config:`.
- Probation lengths measured from escape rates. The measured-calibration item replaces the fixed 2 and
  `earn_after`.
- Production truth per model (P11 outcomes by model), and a model's track record across keys.
- Models of a person's own tooling: a person's review never needs a declaration.
- Rewriting history: commits before the opt-in stay "before declarations".

## 8. Residual risks (documented, not fixed)

- **A false declaration.** An operator can declare an old, cleared ID after switching. A signature
  proves who said it, not that it is true. The damage is bounded by:
  - the family bound to the key in a person's policy, so a cross-family lie must be deliberate and
    ongoing;
  - spot checks;
  - P11's production truth.
- **Pre-cleared speculative IDs (r2 L6).** A router list may name IDs that are not in use yet (for
  example `claude-opus-6`), and the commit's checks clear them. A later real switch to that ID then
  starts no probation.
- **A person's family map is trusted.** A person can list a new vendor's prefixes under a new family
  freely. Only built-in prefixes are pinned (§2.1). The map is a person's visible commit.
- **Opt-in, not default, for existing repositories.** An existing repository that never sets
  `model_required` gets display only. `init` turns it on for new ones.
- **Alias drift.** A provider can change what a fixed-looking ID serves. Only attestation, later,
  closes that.

## 9. Tests (planned; each must fail with its fix removed)

Calibration (Law 9): each rule test pairs a positive control, where the rule fires, with a neutral case,
where an unrelated difference survives. Each fix is calibrated by a reverted mutation in the code
round.

1. **TestModelTrailer:**
   - one ID; a router list;
   - OpenRouter, Vertex and `[1m]` forms;
   - two trailers (unparseable); a bad character;
   - a `Model:` line in the body (not a declaration);
   - an unsigned commit's trailer (display only, never a lane).
2. **TestModelNormalize:**
   - prefix matches with `-` and `.`; a `/` vendor segment;
   - aliases by last part, with `-`, `.`, `@` and `:`; an `alias` exact entry;
   - a bare `o3` (known); mixed families; an unmatched ID.
3. **TestFamilyMap:**
   - a family added; a built-in family's prefixes replaced, with its markers kept;
   - an overlapping prefix (invalid); a built-in prefix moved (invalid); `alias` as a `model_family`
     (invalid);
   - an `alias` entry that equals a built-in prefix (allowed);
   - an agent's edit of the map ignored.
4. **TestOptIn (r2 H1, M2):**
   - an FL record **in the pre-P12 wire format** (a fixture, as `v1_compat_test.go` does) still counts
     after upgrade, with the same P10 use index and warranty;
   - an out-of-scope seal carrying a `probation` field is refused;
   - after the opt-in, a commit with no `Model:` closes the lane;
   - toggling `model_required` off and on clears no ID and lets no new `fl-` key leave `strict`;
   - `report agents` shows "model checks off since".
5. **TestLaneModelClose:**
   - an in-scope commit with no `Model:` closes the lane; one of another family closes it;
   - it reopens after `earn_after` declared-family earning verdicts;
   - an ACCEPTABLE review of an unknown-model commit earns nothing;
   - a clean `ag-`-signed base merge without `Model:` changes nothing;
   - an evil merge (a tree that is not the automatic one) without `Model:` closes the lane and never
     earns (r2 M1);
   - a `git revert` without `Model:` closes the lane.
6. **TestFamilyRedeclare:** a person changes `agents[].model_family`. The lane resets at that policy
   commit, and earlier seals are not flagged.
7. **TestProbation:**
   - a new ID keeps the lane open, and its unit is selected though `sample_percent` is 0;
   - checks on 2 distinct changes clear the ID; two reviewers on one change do not (r2 M6);
   - a co-author's check does not count;
   - one verdict on a multi-commit unit counts once;
   - alternating cleared IDs never force a unit;
   - two branches on different IDs, merged in either order, end the same;
   - an abandoned pending ID never forces a later unit of other IDs (r2 M5);
   - two unchecked forced spot checks pause the lane.
8. **TestProbationRecord:**
   - `check` refuses an FL record whose `probation` field is missing or forged;
   - a PR branched before checks landed on main keeps the field computed at its `S^1`;
   - neutral: a unit with no pending ID and an empty field verifies.
9. **TestVerifierStates (r2 H2, M3, M4):**
   - a new `fl-` key starts `strict`, and a family change returns it to `strict`;
   - a disagreeing check during `strict` keeps it `strict` until `earn_after` fresh agreeing ones;
   - an ID switch at `strict`'s end gives that ID `probation`, never `normal`;
   - a new ID gives `probation:forced` twice, then `probation:<bp>`;
   - `sample_percent` 0 gives `probation:forced` throughout;
   - a forged `verifier_state` is refused;
   - a later policy edit does not change a past seal's selection;
   - an in-scope verifier reporting an alias is declined;
   - a repository-family verifier seals;
   - an out-of-scope verifier keeps P9's acceptance.
10. **TestModelSurfaces:**
    - `report agents` and `--json`, including pending IDs;
    - the Now wordings; the bench;
    - the review page shows the declaration without pre-selecting;
    - `Model-Config` and `Model-Attestation` never change a lane.
11. **TestWarrantyModels (W-INV-18):**
    - a person-reviewed agent change exports v3 with `models`;
    - a fast-lane `model` verifies and prints;
    - an empty list, an unsigned commit's entry, and a v1 or v2 body carrying either are refused;
    - with a clone, a missing entry, a differing entry, or a differing `model` is refused.
12. **TestHistoryMode (r2 M8):** a verifier with N seals judges each seal's history fields once. A
    counting harness asserts the calls stay linear in N.

## 10. Payoff (Law 11)

`docs/releases/p12/demo-model-change.sh` runs on a real repository: a bats clone, as P9–P11, with no
network when `PROOFBOUND_DEMO_SOURCE` is set. It ends `DEMO PASSED`:

1. A person commits the fast-lane policy with `model_required: true`. `ag-claude` is declared
   `anthropic`.
2. The agent's commits declare `Model: claude-opus-5-5`. Person reviews clear the ID, and the agent
   earns its lane (`report agents`: open, model `claude-opus-5-5, declared`).
3. Its next commit declares `claude-opus-5-6`. The lane stays open with the ID **pending**, the next
   fast-lane unit is a forced spot check on Now, and two independent person checks on two changes clear
   it. Going back to `claude-opus-5-5` stays clear.
4. Its next commit declares `gpt-5.2`. The lane **closes** with event 7's sentence.
5. After the lane is earned again, a commit with no `Model:` closes it ("declares no model").
6. `warranty export` of a person-reviewed agent change shows its declared model, and
   `warranty verify --clone` accepts it.

## 11. Contract rows (proposed)

| ID | Rule |
|---|---|
| CLI-INV-176 | §1: the `Model:` trailer's grammar and place; the model history (signed, clean merges left out, other merges declared); `Model-Config:` and `Model-Attestation:` recorded and shown, never judged; the verifier's ID set and its in-scope acceptance through `modelOf`; scope per X at `L^1` and `S^1`, the first opt-in, legacy clearing only before it, and absent fields out of scope. |
| CLI-INV-177 | §2: `model_families` over the built-in table, keeping markers; the reserved `alias` family of exact IDs; the overlap, built-in-move and family refusals; `modelOf`'s normalization, aliases and states; set membership as what counts as a change. |
| CLI-INV-178 | §3: closing event 7 and its dating (a re-declaration never flags seals); earning only on known declared-family in-scope commits; pending IDs cleared by independent checks on 2 distinct changes; forced spot checks by the unit's own pending IDs; the FL record's `probation` recomputed at `S^1`. |
| CLI-INV-179 | §4: the verifier's per-ID clearing by the latest `earn_after` agreeing checks; the `strict`, `probation` and `normal` states at `S^1`; the `verifier_state` field values, recomputed at check; selection from the signed field; the single history mode. |
| CLI-INV-180 | §5: `report agents`, the Audit room, Now, the Review bench and the review page show the model, the scope, pending IDs and verifier states. |
| W-INV-18 | §5: v3 export when a covered signed commit declares a model; the body's `models` (signed commits only, `family` at the exported commit) and the fast-lane kind's `model`; clone verification refuses a missing or differing entry; v1 and v2 never carry them. |

# Model-change awareness (P12)

[Docs home](../../README.md) · [All features](../r3/README.md#3-what-you-can-do)

An agent's key says who signed a change, not which model wrote it. Providers ship new models often,
and an agent that earned trust on one model is not automatically trustworthy on the next. P12 makes the
model part of what an agent earns. Each agent commit declares its model in a signed `Model:` trailer.
A new model of the same family keeps the lane open, but its changes are spot-checked until people have
checked it. A model of another family, or a commit that declares none, closes the lane. A new fast-lane
verifier starts strict.

## Turning it on

Model checks start where a person turns them on. Add `"model_required": true` to
`.proofbound/fast-lane.json` and commit it as a person:

```json
{
  "schema": "proofbound.fast-lane.v1",
  "agents": [{"key": "ag-claude", "model_family": "anthropic"}],
  "model_required": true,
  "model_families": {"bedrock-claude": ["anthropic.claude"], "alias": ["my-router"]}
}
```

- **Before that commit** nothing changes. Models are shown when declared. A model that earned a
  person's review before it counts as already checked.
- **After it**, every agent commit must declare its model. A commit is judged by the policy in force
  where it landed. Turning the flag off again stops the checks from that point on, shows "model checks
  off since `<sha>`" and clears nothing.
- **`model_families`** (optional) adds a family or replaces a built-in family's model prefixes. The
  built-in families are `anthropic` (`claude`), `openai` (`gpt`, `o1`, `o3`, `o4`, `codex`, `chatgpt`)
  and `google` (`gemini`). A replaced family keeps its agent markers.
  - The reserved `alias` family lists exact IDs that name no fixed model.
  - A policy is invalid when a prefix overlaps another family's, or a built-in prefix is moved to
    another family.
  - Amazon Bedrock IDs (`anthropic.claude-…`) do not match a built-in prefix, so add them as above.
    The agent's key is then declared with that family.
- **Upgrade every binary that checks first.** A seal under model checks carries two new FL record
  fields, `probation` and `verifier_state`. An older binary refuses them, as it refuses a warranty that
  carries `models`.

## Declaring the model

The agent's harness adds the trailer to the commit message's final trailer block, next to `Intent:`:

```
greet: add hola

Intent: sdd:001-greeting
Model: claude-opus-5-5
Model-Config: sha256:…            (optional; recorded and shown, never judged)
Model-Attestation: …              (optional; recorded and shown, never judged)
```

The trailer must follow these rules:

- One `Model:` line, with up to 8 comma-separated IDs (a router list), lowercased. Each ID matches
  `[a-z0-9._:/@\[\]-]{1,128}`.
- A vendor prefix is ignored for matching: `anthropic/claude-sonnet-5-5` and `vertex/…` both work.
- An alias such as `…-latest`, `…@auto`, `…:default` or `…-preview` is refused. So are an ID that
  matches no family, and IDs of two families.

Only commits that an `ag-` key signed count. A clean merge needs no trailer, but any other merge must
declare one.

## What it does to a lane

| The agent's commit declares | In scope it… |
|---|---|
| a known model of its declared family, already checked | changes nothing |
| a known model of its declared family, **new** | keeps the lane open; the ID is **pending** until independent person checks on 2 distinct changes clear it; each fast-lane unit with a pending ID is a forced spot check, even at `sample_percent: 0` |
| another family's model, an alias, an unknown ID, or nothing | **closes** the lane (event 7) until `earn_after` fresh person reviews |

A person can re-declare the key's family in the policy. The lane then closes at that policy commit and
flags no earlier seal.

**Verifiers** report their model too. In scope, the reported model must be a known model of the
verifier's declared family; an alias is declined. Each seal records the verifier's state:

- **`strict`** for a new `fl-` key or a family change: every seal is a spot check.
- **`probation`** for a new ID:
  - its first 2 seals, or every seal while `sample_percent` is 0, are spot checks;
  - after that, seals are selected at twice the usual share.
- **`normal`** once the latest `earn_after` person checks of its seals carrying that ID agree.

## Where it shows

- **`proofbound report agents <base> [--json]`** shows each lane's model line, for example
  `model: claude-opus-5-5, declared; pending: claude-opus-5-6 (1 of 2 changes)`. It also shows each
  verifier's state and cleared IDs.
- **The Audit room** adds the same model line to each lane's evidence.
- **Now** explains a forced spot check:
  "Spot-check this fast-lane review (new model: ag-claude on claude-opus-5-6)", or
  "(new verifier fl-…)".
- **The Review bench** shows each fast-lane unit's declared models and the verifier's state.
- **The person review page** shows the commit's `Model:`, `Model-Config:` and `Model-Attestation:`
  as declarations. It never pre-selects an answer.
- **The warranty:**
  - `warranty export` writes a v3 body when a covered `ag-`-signed commit declares a model, including
    a change only a person reviewed.
  - The body's `models` lists each such commit's IDs and family, with source `declared`. A fast-lane
    entry carries the verifier's model.
  - `warranty verify --repo` refuses a body whose list differs from the clone's.

The model is what the agent declared in a commit its key signed. Proofbound records the declaration;
it does not prove which model actually ran.

<a id="the-demo"></a>

## Try it

```bash
bash docs/releases/p12/demo-model-change.sh            # clones sstephenson/bats into ${TMPDIR:-/tmp}/proofbound-model-change
PROOFBOUND_DEMO_SOURCE=/path/to/bats bash docs/releases/p12/demo-model-change.sh   # offline
PROOFBOUND_DEMO_KIT=openspec bash docs/releases/p12/demo-model-change.sh   # on an OpenSpec repository; Spec Kit is the default
```

The demo runs on a throwaway clone of **sstephenson/bats**, with P9's setup and `model_required: true`.
Every step asserts its output:

1. The agent declares `claude-opus-5-5` and earns its lane.
2. It moves to `claude-opus-5-6`:
   - the lane stays open with the ID pending;
   - its fast-lane change is a forced spot check, and Now says "new model";
   - person checks on two changes clear the ID;
   - going back to `claude-opus-5-5` stays clear.
3. It moves to `gpt-5.2`: the lane closes, saying why.
4. Earned again, a commit with no `Model:` closes it.
5. The warranty of a person-reviewed agent change carries the declared model and verifies.

The verifier is a deterministic stub, and every key is a demo key made outside the repository. Nothing
is pushed.

## Reference

The contract is
[p12-model-change-awareness-spec.md](../../plans/p12-model-change-awareness-spec.md) (CLI-INV-176..180
in [the CLI spec](../../../kernel/internal/cli/SPEC.md), W-INV-18 in
[the warranty spec](../../../kernel/internal/warranty/SPEC.md)). The decision is
`VD-p12-model-change-awareness-2026-12-09`.

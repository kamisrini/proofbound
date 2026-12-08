# Spec: the earned review fast lane (P9)

**Status:** draft 1, 2026-12-07. The owner approved P9 ("okay, approved these 2. lets go") with one
condition: "human still needs visibility to these on review bench, with option to override".
Decision: `VD-p8-living-promises-2026-12-07` (amended for P9); DoD in [ROADMAP.md](../../ROADMAP.md)
"P9 — The earned review fast lane". Rule it changes: `VD-agent-reviewer-on-by-default-d6238a` item 6
(an agent's review never counts), only as this spec allows. **Contract rows (proposed):**
CLI-INV-148..157. Budget (Law 11): at most two non-author spec rounds, then one code round.

## 0. The problem

**In 2028** generation is nearly free and agent fleets produce far more changes than people can
review. A rule that every change waits for a person either stops delivery or turns review into
rubber-stamping, which is worse than no review because it still signs. The vision's answer: human
attention goes only where the evidence is weak or a value judgment is needed (vision-2028 Law 8; the
Governor's trust ratchet: autonomy "expanded mechanically on witness-verified track record,
auto-contracted on incident"). Today's surveys already name review as the top delivery bottleneck;
that is the early sign, not the target.

**What must not change:** no actor grades its own work (Law 9, vision Law 2). The fast lane is not
"the agent approves itself". It is an **independent verifier** (a different key, ideally a different
model family) that may sign a review **only** when the evidence Proofbound already measures says the
change is low-risk, and **only** in the direction of "kept". Everything else still goes to a person,
and a person can always override.

## 1. The policy: `.proofbound/fast-lane.json` (CLI-INV-148)

Off unless the file exists. Read like `acceptance.json`: from the pull request's base **and** HEAD,
and the stricter of the two applies (a pull request cannot widen its own lane). Unknown fields are
refused; an invalid file means the lane is closed for everyone, said.

```json
{
  "schema": "proofbound.fast-lane.v1",
  "verifiers": [{"key": "ci-verifier", "model_family": "openai"}],
  "earn_after": 5,
  "max_changed_lines": 200,
  "sample_percent": 10
}
```

- `verifiers`: key names (declared in `.proofbound/keys/` like any reviewer key, at the base) that may
  sign a fast-lane review, each with the model family that runs behind it. A verifier key is never a
  person's key: the file says so, and a key listed here never counts as a person's review.
- `earn_after` (default 5, minimum 2): person-reviewed changes an agent needs before its lane opens
  (§2).
- `max_changed_lines` (default 200, maximum 1000): added plus removed code lines of the change.
- `sample_percent` (default 10, range 0..100): the share of fast-lane reviews a person must still
  spot-check (§6). Zero is allowed and the Audit room then says "no spot checks".

**Stricter of two:** the intersection of `verifiers`, the larger `earn_after`, the smaller
`max_changed_lines`, the larger `sample_percent`.

## 2. An agent's lane (CLI-INV-149)

A lane belongs to an **author agent** (the agent names C8 already reads from the commit: the author
when it is an agent, each `Co-Authored-By` naming a coding agent). It is computed from records at
HEAD, never stored, so nobody can set it.

**Open** when, among that agent's claiming commits whose reviews were signed by a person (not a
verifier key), the latest `earn_after` reviews in commit order are all ACCEPTABLE with no rejected
out-of-area line and no rejected uncaught part, **and** none of the closing events below happened
after the earliest of them.

**Closed** otherwise. Closing events, each named in the reason:

1. a person's review of one of its commits is NEEDS_WORK, or rejects a line or a part;
2. a person **overrides** a fast-lane review of its commits with any outcome but agreement (§5);
3. a spot check (§6) disagrees with the fast-lane review;
4. a promise proven on its claiming commits reads **PROVEN, code changed since** (P8) through a commit
   by the same agent that **claims nothing**: it changed proven code outside any task.

A closed lane reopens only after `earn_after` fresh person reviews, counted from after the latest
closing event. So the lane widens with a good record and closes on the first incident, mechanically.

**Decision 1, lane granularity.** One lane per agent for the whole repository, not per (agent, area).
Per-area lanes are what the vision describes, but they need many reviews per area before any opens;
with today's volumes no lane would ever open. Lean: per agent in P9; per area when an agent's history
is large enough (revisit trigger in §10).

## 3. Which changes may take the lane (CLI-INV-150)

A claiming commit (or a fix-forward review unit) is **eligible** only when every one of these holds,
each recomputed from the repository and its records, never taken from the verifier's word:

1. the policy is on and the commit's author agent's lane is **open**;
2. **tests can fail** (C11): `.proofbound/tests.json` exists at the commit's parent, the baseline
   passes, undoing the whole change is caught, and **every** part is `caught`: no `not caught`, no
   `not run`, no `undo failed`, no part past the 20th (a change too big to sweep is not low-risk);
3. **inside its area** (C10): the change declares `scope.paths` and no line falls outside it;
4. **no trust or steering paths**: nothing under `.proofbound/`, `gates/`, `.github/workflows/`, and
   no agent-instruction file (CLI-INV-83) is changed;
5. **small**: changed code lines ≤ `max_changed_lines`;
6. **every promise is clear**: each target obligation already has a counting VERIFIABLE requirement
   review (a person's, or carried by CLI-INV-111). The verifier never judges whether a promise is
   clear: that is meaning, which is human work (vision Law 8);
7. **no business sign-off pending**: if `acceptance.json` makes the change's acceptance required, the
   fast lane may still review the code, but the change waits for the spec owner exactly as today.

**Decision 2, why these and not a risk score.** Each condition is a fact the record already holds and
`check` can recompute: no weights, no model judging the risk of its own work. A change is eligible or
not, and the reason it is not is one sentence.

## 4. The fast-lane review (CLI-INV-151, CLI-INV-152)

`proofbound review fast-lane <commit> [--base <ref>]`, run where the verifier's private key is (a CI
job with the key as a secret, or a machine that holds it):

1. computes eligibility (§3). Not eligible: prints why, writes nothing, exits 2 ("goes to a person").
2. computes the review draft exactly as `review draft` does (C10, C11, C12 included);
3. runs the verifier's configured agent (`.proofbound/agent-review.json` at the commit's parent, the
   same command format as the agent reviewer, CLI-INV-80) with the draft's questions;
4. **independence** (CLI-INV-152): refuses unless the verifier's key name is none of the commit's
   roles (author, co-authors, agents, signer, spec owners: `commitRoles`), **and** the verifier's
   `model_family` differs from every author agent's family. The family of an author agent is read from
   its name (Claude → anthropic, Codex or GPT → openai, Gemini → google, Copilot → github; the table is
   in code with a test). An author agent whose family is unknown makes the change **not eligible**: a
   verifier that might be the same model is not independent (vision: "two perfectly-correlated
   verifiers count as one");
5. **seals only "kept"**: if the agent answers Kept for every promise, it seals a v2 verdict
   (ACCEPTABLE, every obligation SATISFIED) signed by the verifier key, plus `FL-<commit12>.json`
   (`proofbound.fast-lane-record.v1`): the commit, the verifier key and model family, the agent
   command and model it reported, the eligibility facts it saw (the digests of the TESTS, AREA and
   PROV records it relied on), and the agent's answers with their reasons. Signed by the same key.
6. **never seals "not kept"**: any other answer (Not kept, Inconclusive, an unreadable reply, a
   timeout) writes nothing signed and exits 2 with the agent's answers printed. A person reviews it,
   and the Now page says the fast lane declined and why. The fast lane can only speed up "yes"; it can
   never block, and it can never record a failure in a person's place.

The records are committed like any review (the CI job pushes them to the pull request branch, or a
person commits them).

## 5. What counts, and overrides (CLI-INV-153, CLI-INV-154)

`check` (and so the PR check, the warranty and the bundle) counts a fast-lane verdict only when all of
these hold, each recomputed at check time:

- the verdict's reviewer key is a verifier in the stricter-of policy at base and HEAD, declared at the
  base like any reviewer key (CLI-INV-98);
- its `FL-` record exists at HEAD, verifies with the same key, and names this commit;
- eligibility (§3) still holds at check time, from the records at HEAD (a test record changed since,
  or a lane closed since, means it no longer counts);
- independence (§4.4) holds;
- **no person has reviewed the same commit.** A person's signed verdict on the commit **outranks** a
  fast-lane verdict, whatever its outcome and whichever came first. That is the override.

When a fast-lane verdict does not count, the check's reason says why and ends "ask a person to
review it".

**Override** (the owner's condition): on the Review bench, a person opens any fast-lane-reviewed
commit, sees the verifier's evidence and answers, and reviews it with the normal bench, starting from
the verifier's answers as the agent reviewer's answers are shown today (beside each question, never
pre-selected). Sealing records a normal person's review, which now governs. If the person's outcome
differs from the fast lane's on any promise, that is a closing event for the author agent's lane (§2,
event 2). An override that agrees closes nothing and is recorded as a spot check that agreed.

## 6. Visibility: nothing happens out of sight (CLI-INV-155)

- **Review bench**: a "Fast lane" section lists every fast-lane-reviewed commit of the period, newest
  first, with its verifier and model family, the eligibility facts, the agent's answers, and
  **Override: review it yourself**.
- **Spot checks**: a deterministic `sample_percent` share of fast-lane reviews, chosen by the commit
  id's hash (so nobody can pick which), shows on Now as "spot-check this fast-lane review", with the
  bench link. A spot check is a person's review of that commit; it agrees or overrides as in §5.
  Unchecked spot checks are listed in the Audit room as open exceptions.
- **Audit room**: a new control row counts reviews by kind (person, fast lane, overridden, spot
  checked) and lists every agent's lane: open or closed, why, and since when.
- **`proofbound report agents`** adds each agent's lane and its fast-lane counts; `--json` too.
- **Warranty**: each review in a warranty names its kind (`person` or `fast-lane`); a fast-lane review
  carries the verifier key and model family. `warranty verify` prints the kind, so a buyer always sees
  which promises no person read.

## 7. Built for 2028 volume

- Eligibility is computed from records the review draft already produces; the extra cost per commit is
  the lane computation, memoized per (agent, HEAD).
- The fast lane is the default path for eligible changes and people are the exception, so the bench
  and Now group fast-lane reviews instead of listing one item per commit beyond the spot checks.
- `report agents --json` and `check --json` expose lane state for a fleet supervisor.

## 8. Tests (planned; each must fail with its fix removed)

- `TestFastLanePolicy`: off without the file; invalid closes every lane; stricter-of base and HEAD.
- `TestLaneOpens`, `TestLaneCloses` (each of the four closing events), `TestLaneReopens`.
- `TestEligibility`: each of §3's seven conditions, one failing at a time, gives its reason.
- `TestFastLaneSealsKeptOnly`: all Kept seals; Not kept, Inconclusive, bad output and timeout write
  nothing and exit 2.
- `TestFastLaneIndependence`: the verifier as author, co-author, agent, signer or owner refuses; same
  model family refuses; unknown family is not eligible.
- `TestCheckCountsFastLane`: counts with everything in place; stops counting when the FL record is
  missing or forged, the key is not a verifier at base, eligibility breaks after sealing, or the lane
  closed.
- `TestPersonOutranksFastLane`: a person's verdict governs in both orders; a disagreeing override
  closes the lane; an agreeing one does not.
- `TestSpotCheckSample`: deterministic selection; Now lists them; the Audit room counts open ones.
- `TestWarrantyKind`: export and verify name the kind and verifier.
- `TestBenchFastLane`: the section lists commits with evidence and the override path.
- Calibration: positive control, eligibility forced to true, must fail `TestEligibility`; neutral
  control, `sample_percent` changed from 10 to 11 on a commit set where the selection does not change,
  must leave every test passing.

## 9. Payoff (Law 11)

`docs/releases/p9/demo-fast-lane.sh`, rerunnable in a throwaway repository, with a deterministic stub
as the verifier's agent command (no model cost; the README shows the real configuration):

1. a policy with `earn_after: 2`; an agent's first two changes reviewed by a person: its lane opens;
2. a small, fully-caught, in-area change is sealed by `review fast-lane`; `check` says WARRANTED, and
   the warranty names the review as fast-lane;
3. a change with an uncaught part is refused: "goes to a person";
4. a person overrides a fast-lane review with Not kept: `check` follows the person, and the agent's
   lane closes, with the reason.

## 10. Not in P9

- Per-area lanes (decision 1). Revisit when any agent has 20 or more person-reviewed changes.
- Auto-merge: the fast lane makes a change WARRANTED; merging stays the repository's own rule.
- Staking, slashing and verifier markets (vision Trust Engine): later.
- The fast lane judging clarity, business acceptance or anything that is a value judgment.
- Running `--recheck` (P8) automatically: the lane's closing event 4 uses P8's signal, not a re-check.

## 11. Contract rows (proposed)

| Row | Contract |
|---|---|
| CLI-INV-148 | `.proofbound/fast-lane.json` (schema, verifiers with model families, `earn_after` ≥2, `max_changed_lines` ≤1000, `sample_percent` 0..100) is off when absent, closes every lane when invalid, and applies as the stricter of base and HEAD. |
| CLI-INV-149 | An author agent's lane is computed from records at HEAD: open after `earn_after` consecutive person-signed ACCEPTABLE reviews with nothing rejected and no closing event since; closed by a person's NEEDS_WORK or rejection, a disagreeing override, a disagreeing spot check, or a P8 "code changed since" through its own unclaimed commit; reopened only by fresh reviews after the latest closing event. |
| CLI-INV-150 | A change is eligible only when the lane is open, every C11 part is caught with a passing baseline and caught whole-change undo, no line is outside a declared area, no trust or agent-instruction path changed, code lines ≤ the limit, and every target obligation has a counting VERIFIABLE requirement review. |
| CLI-INV-151 | `review fast-lane` writes nothing and exits 2 unless eligible and the agent answers Kept for every promise; then it seals an ACCEPTABLE v2 verdict and an `FL-` record, both signed by the verifier key. It never seals any other outcome. |
| CLI-INV-152 | The verifier key is none of the commit's roles, and its model family differs from every author agent's family; an unknown author family is not eligible. |
| CLI-INV-153 | `check` counts a fast-lane verdict only with a verifier key declared at the base in the stricter-of policy, a verifying `FL-` record, eligibility and independence recomputed at check time, and no person's verdict on the commit. |
| CLI-INV-154 | A person's signed verdict on a fast-lane-reviewed commit governs in either order; one that disagrees on any promise closes the author agent's lane. |
| CLI-INV-155 | The Review bench lists fast-lane reviews with evidence and an override; a deterministic `sample_percent` share shows on Now as spot checks and unchecked ones are Audit room exceptions; the Audit room and `report agents` show lanes and counts; warranties name each review's kind and verifier. |
| CLI-INV-156 | The agent-family table is in code and tested; adding a family is a code change. |
| CLI-INV-157 | `docs/releases/p9/demo-fast-lane.sh` shows a lane opening, a fast-lane WARRANTED, a refusal, and a person's override closing the lane. |

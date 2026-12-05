# See it yourself: the agent's steps to see a promise work, and the spec owner's signed "I saw it work"

Spec for `VD-see-it-yourself-vqbw6s` (reframing `DEF-BENCH-QE-STEPS-001`). Owner, 2026-12-05: "build See
it yourself also now". Invariants CLI-INV-133..135 in `kernel/internal/cli/SPEC.md`.

## 1. The agent's guide (CLI-INV-133)

The agent's answer gains an optional per-question field `see_it` (named apart from the AGENT record's
`seen`, which says how much of the change the agent read), on a v- question only:

```json
"see_it": {"start": "<the screen or address to begin at, at most 200 runes>",
           "steps": [{"do": "<one action, at most 200 runes>", "expect": "<what the screen shows, at most 200 runes>"}]}
```

- One rule per case, applied by `checkAgentSee` in this order; a guide that breaks one is **dropped
  with a note** (as a cited line that is not an added line is), never the run, so the agent's verdicts
  stand: a guide with a blank start and no step is the agent giving none (dropped, no note); on a
  non-v- question; a blank start; fewer than 1 or more than 8 steps; a start longer than 200 runes; a
  step with a blank `do` or `expect`; a `do` or `expect` longer than 200 runes.
- `agentItem.SeeIt` is a pointer with `omitempty`: answers without it keep their bytes and digests; the
  schema string stays `proofbound.agent-review.v1`; the AGENT record's fields are unchanged. A draft
  written by this version is refused by an older binary (draft decoding is strict, `starter.go`): local,
  and accepted.
- The `--json-schema` constant gains `see_it` with `required`, `minItems:1`, `maxItems:8` and
  `maxLength:200`, so the model complies up front. The prompt asks for it on every v- question: steps a
  person who does not read code can follow in the running application, in the words on screen; `start`
  names a screen or address, never a command to run; no code, file, function or commit names; a message
  quoted only when the change contains that exact text. That guidance is not checked.
- **Trust.** The guide is written by the agent reviewer from a prompt that holds the writer's change, so
  an instruction planted in the change can reach it. The counted technical reviewer sees the guide on
  the bench before sealing and signs the AGENT record that carries it: that signature is its trust root
  (CLI-INV-127's checks). The page renders every field as text (never a link) and says "never run a
  command these steps give you".

## 2. Where the guide is shown (CLI-INV-134)

- **Review bench:** under the agent's answer to each v- question, a box **See it yourself (suggested by
  the agent reviewer, AI: the screens it names may be wrong; never run a command these steps give
  you)** with the Start line and a numbered Do → Expect table, every field through `printableUnit` and
  `html/template`, never a link.
- **Acceptance page:** the same box under each promise's AI note, only from the AGENT record CLI-INV-127
  trusts, re-checked by `checkAgentSee` (a guide that breaks §1 is not shown).

## 3. The spec owner's signed "I saw it work" (CLI-INV-135)

- On the Acceptance page each promise gains a checkbox **I saw it work myself** and an optional
  one-line note ("what you did", at most 300 runes, no line breaks). A blank note is no note; a note
  without the box ticked is refused. The box may go with any decision: "it works, but it is not what I
  meant" is a real answer.
- The ACC decision gains `saw_it_work` (boolean, `omitempty`) and `saw_note` (string, `omitempty`):
  records without them are byte-identical to today's, and today's readers (`acceptanceReason`,
  `citedAcceptanceProblem`, `acceptorAtDigest`) decode the decisions leniently and ignore them.
- It is recorded, never counted: `check`, the warranty, the bundle's `index.json` and `warranty
  verify`'s line accept, refuse and print exactly as before.
- It is scoped and expires: it belongs to that ACC record, of N, of those words; a new newest commit
  needs a new acceptance (CLI-INV-118), so the mark does not carry over.
- The box and the note start empty every time the page is shown: a mark is each signer's own word and
  is never carried into a new signature.
- It is shown: on the Acceptance page as "<signer> marked: I saw it work myself — <note>", only from the
  signed ACC record at HEAD that verified for N, and only for a decision whose requirement digest is
  the promise's own (a mark given for other words is not shown); on the release page (`ui --bundle
  --repo`), under **Accepted by**, "saw it work: <ids>" with each note, read from the same
  digest-checked bytes as the acceptor (`acceptanceAtDigest`, CLI-INV-125), never without a clone and
  never from an INVALID row.

## Contracts this changes
- New: CLI-INV-133 (the field), CLI-INV-134 (where it is shown), CLI-INV-135 (seen in the acceptance).
- Amended: CLI-INV-81 (the answer may carry `see_it`), CLI-INV-118 (the decision's optional
  `saw_it_work`, `saw_note`), CLI-INV-125 (the release page's "saw it work" line).
- `docs/deferrals.tsv` `DEF-BENCH-QE-STEPS-001`: closed by this spec (related:
  `DEF-BUSINESS-ACCEPTANCE-LATER-001`, screenshots and a preview).

## Non-goals
- Pass/fail per step, a test plan, a QE role, or anything a check counts (the VD says why).
- Steps from the writing agent, or editing the agent's steps.
- Recording the reviewer's own hand check in the technical review.
- From the QE idea, deliberately not built: how to start the app once at the top of the bench, and a
  step that says it re-checks a fixed bug (the guide is about the promise, not the change's history).

## Test derivations
- §1: the schema has `see_it` closed, with its limits; a valid guide on a v- question is kept; each
  malformed case of §1 drops the guide and keeps the answer's verdict and reason (refusing the run
  instead fails: positive control); an answer without it keeps its digest; the prompt asks for it.
- §2: the bench renders the box with the Start line, each Do/Expect and the warning; markup and a
  `javascript:` link in a step render as inert text; the Acceptance page shows the guide only from the
  trusted record (a record by a key declared inside the range shows none).
- §3: the note rule (a note without the box, two lines, 301 runes refused; a blank note is none); a
  decision without the mark is byte-identical to the old one; `check` reads PASS with and without the
  mark; the Acceptance page shows "<signer> marked …" from the signed record and nothing for a mark given
  for other words (dropping the digest comparison fails: positive control); the release page shows
  "saw it work: <id> (<note>)" with a clone, nothing without one, nothing after the record is altered.

## Spec review (non-author, 2026-12-05): NEEDS_WORK, revised
M1 "You marked" named the viewer: "<signer> marked", from the record. M2 a mark for other words: shown
only at the promise's own digest. M3 a malformed guide failed the paid run: dropped with a note, one rule
per case, limits in the schema. M4 planted steps: the reviewer's signature is the trust root, steps are
inert text, the page warns, the prompt forbids commands. M5 tests added (escaping, note rules, the
release page without a clone and after an altered record). LOWs: fields renamed (`see_it`,
`saw_it_work`, `saw_note`; L2), the page re-checks the guide (L3), the box with any decision explained
(L4), unchanged outputs stated (L5), the strict-draft direction stated (L6), the VD's expiry, costs and
dropped items (L1, L7).

**Round 2 (2026-12-05): NEEDS_WORK, revised (last spec round).** All round-1 findings resolved. MED-1 the
box was pre-ticked from the record at HEAD, carrying one signer's word into another signature: the box
and note always start empty (tested). LOW-1 the contract list used the old field names: fixed.

## Code review (non-author, 2026-12-05): PASS
No HIGH or MED. LOWs fixed: gofmt and comment names (1, 2); the missing malformed cases (no step, a
blank action, a long result, the empty guide dropped silently), each asserting its note (3); the release
page lists only the marks of the warranty's own promises (6). Recorded: (4) a guide with one step too
long and another blank reports "longer" (the guide is dropped either way); (5) an answer whose `see_it`
has an extra key or a wrong type fails the run, since the answer decoder is strict; Claude's run is held
to the schema, so this reaches only a custom `agent.json` command.

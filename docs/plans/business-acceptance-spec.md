# Business acceptance: the spec owner accepts a change in a sign-off of their own (revision 2)

Spec for finding R2-F16 and `VD-business-acceptance-signoff-z4n8rr` (option B, owner 2026-12-02), built
before the 2026-12-06 launch (`DEF-BUSINESS-ACCEPTANCE-001`). Owner's scope, 2026-12-02: "Core + optional
+ agent note" (cut: a `proofbound accept` command, screenshots and preview). Invariants CLI-INV-116..120.

The technical review is unchanged. This adds a second, separate signed record by a **spec owner**: did
the change do what I asked? It is written on an **Acceptance** page with no diff. A project turns it on
per spec; `off` is the default, and then nothing changes.

## 1. The setting (CLI-INV-116)

`.proofbound/acceptance.json`, committed by a person:

```json
{"default": "off", "specs": {"001-scentbid-v1": "required", "002-alerts": "optional"}}
```

- Values `off`, `optional`, `required`. A key is a change name as a claim names it **without** a slice;
  a key containing `--` is refused (it names a slice). A claim `sdd:001-scentbid-v1--us1` takes
  `001-scentbid-v1`'s value. Unknown fields or values make the file invalid.
- **Read where it cannot be changed by the pull request (round 1 H1):** at the range's base (check's
  base; the bench's period base; export's base) **and** at HEAD, each as the version a person last
  committed at or before that commit (versions an agent's commit wrote, changed or deleted are ignored,
  as `agentSettings`). When the two differ, the stricter value applies (`required` > `optional` >
  `off`). So a commit inside the pull request cannot lower it.
- An invalid file a person committed fails closed: every claiming commit of the range is BLOCKED
  `acceptance setting invalid: <why>` (round 1 L1) when it is invalid at HEAD. When it is invalid at
  the base and valid at HEAD, HEAD's value applies alone and the page says so, so a pull request can
  repair a broken file (round 2 M-N2).

## 2. Who may accept (CLI-INV-117)

The acceptor is a **spec owner**: a key whose name is `KeyName(owner)` for an owner the sdd profile
names for a requirement the change targets. For each of the change's requirement paths, the owner the
profile maps it to is read at the base **and** at HEAD; if any differs, or the base has no profile (the
pull request that adopts Proofbound), every commit of a `required` change is BLOCKED `acceptance owner
changed in this range` (round 1 H2, round 2 L-N4). An unrelated profile edit does not block. The owner's key must be declared at the base and at HEAD under that name only
(`rowReason`'s key rules). The acceptor must not be, by key name or declared key, the author, a
co-author, an agent named on, or the verified signer of any claiming commit of the change in the range
(C8's roles without the owner clause). The page says plainly when the local key is the author of a
commit ("you wrote a commit of this change, so you cannot accept it: someone else who owns this spec
must") or is not an owner ("your key is named X; this spec's owner is Y"). With several owners, any one
may accept every promise; the warranty names who did (round 1 L4).

## 3. The Acceptance page and record (CLI-INV-118)

**One acceptance per change, at its newest commit (round 1 H4, M1):** for each change whose value is
`optional` or `required`, N is the claiming commit of the change in the range that every other claiming
commit of the change in the range is an ancestor of (`merge-base --is-ancestor`, as CLI-INV-95); every
claiming commit of the change in the range relies on N's acceptance. When no such commit exists (two
branches claiming the change were merged), every commit of the change is BLOCKED `acceptance needs one
newest commit of the change: claim it in a commit after the merge` (round 2 M-N3).

`/accept?change=<name>` (linked from the Changes page's next step for a spec owner, CLI-INV-89) shows, for
each promise N claims, and **no diff**:
- the promise's words;
- **The tests that name it** (CLI-INV-113), quoted with file and line, labelled: "Written with the
  change, by its author or coding agent. A passing test run shows they ran, not that they check this
  promise; the technical reviewer's decision below is the check on them." (round 1 H6);
- **The project's tests** on this change: the signed TESTS record's baseline (pass / fail / unreliable),
  or "not recorded yet" (with no tests declared, or an unreadable declaration, the page says that
  instead: CLI-INV-124, `docs/plans/r2-restart-fixes-spec.md` §5); never a claim that one test passed;
- **What the technical reviewer decided**: the signed verdict (Kept / Not kept / Inconclusive) and who
  signed it, or "not reviewed yet";
- **What the agent reviewer said** (owner scope: agent note), when the review recorded an AGENT record:
  its reason for this promise's Kept question, marked "AI: a separate AI session that read the change,
  not the person who decides". Since 2026-12-05 (R2-F28) the note is the agent's plain-language answer,
  from a verifying record of the counted reviewer only:
  [r2-walkthrough-small-fixes-spec.md §3](r2-walkthrough-small-fixes-spec.md), CLI-INV-127.

The owner decides each promise: **Accepted**, **Not what I meant** (a comment is required: what was
meant), or **Can't tell** (a comment is required: what would let them tell). A comment is one line, at
most 300 characters, shown escaped wherever it appears (round 1 L3). **Sign the acceptance** writes
`docs/verification/verdicts/ACC-<N12>.json`, a flat record signed inline like TESTS and AGENT (round 1
M2): `{schema: "proofbound.acceptance-record.v1", commit: N (full), change, change_intent_sha256, by,
key, at, decisions: "<canonical JSON>"}`, where `decisions` lists `{requirement_id, requirement_sha256,
obligation_id, decision, comment}` for every promise N claims (round 1 M3: the requirement revision's
digest binds the words). The page writes the file and shows the commit message `acceptance <N12>`; the
person commits and pushes it to the pull request's branch, as the bench's seal does (round 1 M6). The
page says so, and that it needs a checkout of the branch and the owner's declared key.

The page stays reachable after Not what I meant or Can't tell; a later signed record at the same path
replaces the earlier one only as a new commit (§4's history rules apply).

## 4. What `check` and `warranty export` require (CLI-INV-119)

Acceptance is judged **after** the review rules and FIXED FORWARD (round 1 H4): a commit whose only
failure is acceptance is BLOCKED but counts as passing its review for CLI-INV-95/97, both for the
covered set and for CLI-INV-97's "the covering commit is PASS" (it is never listed as covered by a
later review of the whole change), so `warranty verify` and `check` agree. A FIXED FORWARD commit of a
`required` change also needs N's acceptance (round 2 L-N5).

For a change whose value is `required`, each claiming commit of the change that passes its review is
BLOCKED, with the first applying reason, unless N's ACC record at HEAD holds:

| Failure | Reason |
|---|---|
| no record | `acceptance missing: a spec owner signs it on the Acceptance page` |
| record names another commit or change, or another change-intent revision than N binds | `acceptance is of another commit` |
| signature / key | `acceptance not signed`, `acceptance signature does not verify`, `acceptance key not declared at the base: <name>` (the name added by R2-F19; the hint since CLI-INV-128, [r2-walkthrough-small-fixes-spec.md §4](r2-walkthrough-small-fixes-spec.md)), `acceptance key missing at HEAD`, `acceptance key shared by two names` |
| not an owner, or not independent | `acceptance not by a spec owner`, `acceptance not independent: <name> is <role> of this change` |
| a promise missing, or other words | `acceptance does not cover <id>`, `acceptance is of other words for <id>` |
| a decision | `not accepted: <id> Not what I meant: <comment>`, `not accepted: <id> Can't tell: <comment>` |
| history (round 1 H3) | `acceptance deleted in this range`, `acceptance reverted in this range` (CLI-INV-98 rule (2) over ACC paths) |
| setting / owners | `acceptance setting invalid: <why>`, `acceptance owner changed in this range` |

`warranty export` refuses with the same reason, judged at export's base (round 1 H5). For `optional`,
check and export never block on acceptance.

Downstream (round 1 M5): CLI-INV-87 causes carry these reasons; CLI-INV-88 labels them "Waiting for the
spec owner's acceptance", "Not what the owner meant", "The owner can't tell"; CLI-INV-89's next step
for a spec owner is "Accept this" (a link to `/accept?change=`), for others "Waiting for the spec
owner's acceptance".

## 5. The warranty (CLI-INV-120)

A v2 warranty body **for N itself** cites N's ACC record in `records` only when it passes §4's rules
with **every** promise Accepted (round 1 H5, L8), for `optional` and `required` alike; otherwise it is
not cited and the body is unchanged. A warranty for an earlier claiming commit of the change cites no
ACC record (a cited record must name the warranted commit); under `required` its export still passes
through N's acceptance (round 2 M-N1). `warranty verify --repo` checks a cited ACC as any cited record (bytes at HEAD,
inline signature, the record's commit) and that its key is an owner's (§2) at the clone's HEAD; independence is enforced by check and export,
not re-checked by verify (round 2 L-N7). The
warranty page says "Accepted by <owner>" beside "Reviewed by <reviewer>". A warranty citing an ACC
record does not verify on a binary older than v0.3.2 (release notes, round 1 L5).

## Non-goals (v0.3.2), recorded in DEF-BUSINESS-ACCEPTANCE-LATER-001
- A `proofbound accept` command (the page is the product).
- Screenshots or a preview deployment; per-test results (the tests run as one command).
- Asking the spec owner only the clarity questions a reviewer flagged (VD point 3, later).

`VD-business-acceptance-signoff-z4n8rr` point 3 is amended in the same commit: the page shows evidence
the writing agent did not author (the reviewer's signed decision, the separate AI session's note, the
tests' signed result), plus the change's own tests, clearly labelled as written with the change.

## Test derivations
- Setting: absent or `off`: no link, check unchanged. `required` at the base, lowered to `off` inside
  the range: still required. An agent's edit ignored. A slice key refused. An invalid file: every
  claiming commit BLOCKED.
- Owner: a non-owner key refused on the page and in check; the profile's owners changed in the range:
  BLOCKED; the acceptor who authored a claiming commit: refused, with the page's sentence.
- Page: no diff; a test line quoted under its promise with the label; the reviewer's verdict and
  signer; the agent's reason marked AI; a comment over 300 characters or with a newline refused.
- Check, for each row of the table: the reason. All Accepted at N: every claiming commit of the change
  PASS. ACC-A copied to ACC-B's path: `acceptance is of another commit`. A reworded promise:
  `of other words`. An Accepted record reverted after Not what I meant: `acceptance reverted`.
- Covering: a commit blocked only for acceptance is not covered by a later review of the whole change;
  `warranty verify` and check agree.
- N: two merged branches claiming the change: BLOCKED "needs one newest commit"; a commit after the
  merge becomes N. A warranty for an earlier commit A cites no ACC and exports under `required`.
- Setting repair: invalid at the base, valid at HEAD: HEAD's value applies.
- Export: refuses with check's reason for `required`; `optional` exports.
- Warranty: an all-Accepted ACC cited and shown "Accepted by"; a Not-what-I-meant ACC under `optional`
  not cited; verify fails when the cited bytes change; a warranty with no ACC is byte-identical.
- Positive control for each rule.

## Spec review (non-author, round 1, 2026-12-02): NEEDS_WORK, folded into revision 2
H1 setting read at the base and HEAD, stricter wins. H2 owners read at the base and HEAD, a change
blocks. H3 CLI-INV-98 rule (2) over ACC paths. H4 judged after FIXED FORWARD, not coverable; one
acceptance per change at its newest commit. H5 export refuses; only an all-Accepted ACC is cited. H6
labels, and the VD amended. M1 per change. M2 flat inline-signed record. M3 promise ids and the
requirement digest. M4 the full reason table. M5 CLI-INV-87..89. M6 the person commits. M7 the author
sentence. L1 fail closed, L2 slice keys refused, L3 comment rules, L4 disclosed, L5 noted, L6 DEF row,
L7 label. L8 only all-Accepted cited. Owner cut list applied: no CLI, no screenshots.

## Spec review (non-author, round 2, 2026-12-02): ACCEPT with three MEDs, folded in (no further round)
M-N1 only N's own warranty cites ACC. M-N2 an invalid base file can be repaired by the pull request.
M-N3 N is the commit every other claiming commit is an ancestor of; else BLOCKED. L-N4 owners compared
per requirement path; adoption blocks under required. L-N5 CLI-INV-97's covering PASS and FIXED FORWARD
stated. L-N6 change_intent_sha256 checked. L-N7 verify does not re-check independence. Reviewer's
estimate at this scope: about 2.5 days.

# Business acceptance: the spec owner accepts a change in a sign-off of their own

Spec for finding R2-F16 and `VD-business-acceptance-signoff-z4n8rr` (option B, owner 2026-12-02), built
before the 2026-12-06 launch (`DEF-BUSINESS-ACCEPTANCE-001`). Invariants CLI-INV-116..119.

The technical review is unchanged. This adds a second, separate signed record by a **spec owner**: did
the change do what I asked? It is written on an **Acceptance** page with no diff, from evidence the
writing agent did not author. A project turns it on per spec; off is the default, and then nothing
changes.

## 1. The setting (CLI-INV-116)

`.proofbound/acceptance.json`, read like the agent reviewer's setting (VD-agent-reviewer-on-by-default-d6238a):
the version a person last committed before the commit's parent applies; versions an agent's commit
wrote, changed or deleted are ignored, and the page says so.

```json
{"default": "off", "specs": {"001-scentbid-v1": "required"}}
```

Values: `off` (no Acceptance page offered; check unchanged), `optional` (offered; check unchanged; a
warranty names the acceptor when there is one), `required` (check needs it, §3). A key is a change's
name as claims name it without a slice (`001-scentbid-v1` covers `001-scentbid-v1--us1`). Unknown
fields or values are refused (the page and `check` say the file is invalid; check BLOCKs the commits
of a spec it would make required, never passes them).

## 2. The Acceptance page and record (CLI-INV-117)

`/accept?commit=<sha>`, linked from the Changes page's next step for a spec owner when acceptance is
`optional` or `required` for the commit's change and it has no acceptance yet. It shows, per promise
the commit claims, and **no diff**:
- the promise's words;
- **What the tests show**: each test line in the change that names the promise (CLI-INV-113), quoted,
  with its file and line, and whether the project's tests passed on this change, from the review's
  signed TESTS record when there is one (else "the tests' result is not recorded yet"). Proofbound runs
  the tests as one command, so it never claims a single test passed;
- **What the reviewer decided**: the signed technical verdict for this promise and who signed it,
  when the review is sealed (else "not reviewed yet");
- **What the agent reviewer said**, when the review recorded one (its AGENT record), marked "AI, the
  reviewing agent, not the one that wrote the code", with its reason for this promise.

The owner decides each promise: **Accepted**, **Not what I meant** (a comment is required: what was
meant), or **Can't tell** (a comment is required: what would let them tell). **Sign the acceptance**
needs the local key's name to be a declared owner of a requirement the commit targets (as C8 reads
owners) and not the commit's author, a co-author or an agent named on it. It writes
`docs/verification/verdicts/ACC-<commit12>.json` (`proofbound.acceptance-record.v1`: commit, change,
each promise's id, statement digest, decision and comment, the acceptor), signs it (`.sig`) with the
owner's key and commits it with the message `acceptance <commit12>`, as the bench commits a review.
`proofbound accept <commit> --decisions <file>` does the same from the command line. A later record
for the same commit replaces the earlier (the newest commit at HEAD that wrote the path counts).

## 3. What `check` requires (CLI-INV-118)

Only for a commit whose change is `required`, after the review rules (CLI-INV-98) say PASS: HEAD holds
`ACC-<commit12>.json` for it, signed by a key declared at the base and at HEAD under a name that is a
declared owner of a requirement the commit targets and independent of the commit (C8's rule without
the owner clause), covering every promise the commit claims, every one **Accepted**. Otherwise the
commit is BLOCKED with one reason: `acceptance missing (the spec owner signs it on the Acceptance
page)`, `acceptance not signed`, `acceptance signature does not verify`, `acceptance not by a spec
owner`, `not accepted: <id> Not what I meant: <comment>`, `not accepted: <id> Can't tell: <comment>`,
or `acceptance does not cover <id>`. A FIXED FORWARD commit relies on its covering commit's acceptance.
`off` and `optional` never change check.

## 4. The warranty (CLI-INV-119)

When HEAD holds the commit's ACC record, a v2 warranty body cites it in `records` (as it cites AREA and
TESTS); `warranty verify --repo` checks it as any cited record (bytes at HEAD, signature) and that its
signer is a declared owner of a requirement the body's change intent targets. The warranty page says
"Accepted by <owner>" beside "Reviewed by <reviewer>". With no ACC record the body is unchanged.

## Non-goals (v0.3.2)
- Screenshots or a preview deployment captured by Proofbound (a later version; the page shows the
  tests and the reviewer's decision, not the running product).
- Per-test results (the tests run as one command).
- Acceptance replacing the technical review, or the spec owner reviewing the code.

## Test derivations
- Setting: absent or `off`: no page link, check unchanged; `required` for the change: a reviewed PASS
  commit with no ACC record is BLOCKED "acceptance missing"; an agent's edit to the setting ignored.
- Page: no diff on the page; a test line naming FR-002 quoted under FR-002; the reviewer's verdict and
  signer shown after the review is sealed; the agent's reason marked AI.
- Sign: by a non-owner refused; by the commit's author refused; Not what I meant without a comment
  refused; by the owner writes and signs ACC and commits it.
- Check: all Accepted: PASS; one Not what I meant: BLOCKED with its comment; unsigned or a forged
  signer: BLOCKED; a promise missing from the record: BLOCKED.
- Warranty: the ACC record cited; verify fails when its bytes change at HEAD or its signer is not an
  owner; a warranty with no acceptance is byte-identical to before.
- Positive control for each rule.

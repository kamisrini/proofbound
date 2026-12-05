# ScentBid walkthrough, 2026-12-05: the acceptor on the release page, summaries on collapsed lines, a plain-language note for the spec owner, the delivery gate's own lock, the acceptance key's hint

Spec for findings R2-F25, R2-F27 and R2-F28 (`notes/journal/2026-12-05.md`), found walking ScentBid's
PR 2 browser-first, and two small items from the same review of the run. Owner, 2026-12-05: "go with
your recommendations for all above. lets build". Invariants CLI-INV-125..128 in
`kernel/internal/cli/SPEC.md`; the gate item is a test fix, not an invariant.

## 1. The release page names the acceptor (R2-F25, CLI-INV-125)

**Problem.** `warranty bundle` prints `accepted_by=<name>` and writes it to `index.json` and
`VERIFY.md` (CLI-INV-123), but `proofbound ui --bundle` shows each warranty's reviewers and never who
accepted it. A customer reading the page cannot see the spec owner's sign-off.

**Rule.** For a warranty row whose signed body cites an ACC record (CLI-INV-120):
- opened with `--repo <clone>` and the row VALID or UNREVIEWED: verification has already checked the
  cited ACC record against the clone (present at HEAD, the cited sha256, its signature, its commit:
  `citedRecordProblem`, `citedAcceptanceProblem`); the page shows **Accepted by** `<by>` "· proven
  against the clone", where `<by>` is taken from that verified record (read at the same resolved HEAD,
  shown through `printableUnit`). The page reads that record at the clone's HEAD and uses it only when
  its sha256 is the cited one, i.e. the bytes verification checked. An altered record makes the row
  INVALID, and an INVALID row shows nothing from its body (bundleview.go `checkWarranty`, review
  ui-bundle-review-20261123 F1; stated in CLI-INV-125), so no acceptor either;
- without `--repo` (SIGNATURE ONLY): **Accepted by** "cited (`<ACC path>`); open with --repo <clone>
  to see who accepted".

The page never shows `index.json`'s `accepted_by`, which is unsigned. No acceptance cited: no line. The
terminal's acceptor (`acceptorOf`, used by `warranty bundle` for its line, `index.json` and `VERIFY.md`)
now names someone only when the record at HEAD has the cited sha256: this closes LOW-4 of
`DEF-R2-RESTART-LOWS-001` (the row is updated).

## 2. A collapsed section says what is inside (R2-F27, CLI-INV-126)

**Rule, every page.** Collapsing is fine, but every `<details>` in `uikit/*.html` shows on its closed
line a summary of what it holds, never one bare word. A template function `headline` gives a text's
first non-empty line, at most 100 runes counting the "…": longer, it is cut at the last space after
rune 50 (a hard cut at 99 when there is none) and ends with "…"; "…" also ends it whenever text after the first line is
left out. The three sections that broke the rule:
- Changes, each commit's check: `Details` becomes `{{headline .Gate}}`;
- Audit room, each gate exception: `Details` becomes `{{headline .Text}}`;
- Review bench, the agent's note on a line: `agent` becomes `agent: {{headline .}}`.

The full text stays inside, as today. A template test fails on any `<summary>` in `uikit/*.html`
whose text is a single word with no template value in it.

## 3. A plain-language note for the spec owner (R2-F28, CLI-INV-127)

**Problem.** The Acceptance page shows the agent reviewer's reason for each promise's "kept?" question,
which is written for the technical reviewer (function names, "the diff"). `VD-business-acceptance-
signoff-z4n8rr` makes the agent "the plain-language translator" for a spec owner who does not read code.

**Rule.**
- The agent's answer gains an optional per-question field `plain`, in the `--json-schema` it is given
  and in `agentItem` (`omitempty`, so answers and drafts written before stay byte-identical and keep
  their digests). Only "does the code keep this promise?" (`v-`) questions may carry it; on any other
  question it is refused. It is at most 500 runes; whitespace-only is treated as absent; it is shown
  through `printableUnit`. The prompt asks for it on every `v-` question: what the promise means in
  practice and whether the change does it, for a person who does not read code, naming no code, file,
  function or commit. That guidance is not checked.
- The answer's schema string stays `proofbound.agent-review.v1`; the AGENT record's fields are
  unchanged (its answer is an opaque signed string, CLI-INV-82).
- **The reviewer sees what they sign.** The bench shows `plain` beside the agent's reason for each `v-`
  question ("For the spec owner: …"), so the technical reviewer who seals the AGENT record has read it.
- **The Acceptance page trusts only the counted reviewer's record.** It uses `AGENT-<N12>.json` at HEAD
  only when: `verifyRecord` passes with the keys declared at HEAD; `answer_sha256` is the sha256 of
  `answer`; its `commit` is N; and its `by` is a reviewer whose signed review of N counts (CLI-INV-98:
  that reviewer's key is declared, the same, at the base and at HEAD, and is independent of N's
  writers). Otherwise the page shows no AI note. A key added inside the range, or another commit's
  record copied under N's name, therefore shows nothing.
- The AI note keeps the agent's verdict first: `<Kept | Not kept | Inconclusive>: <plain>`, or, for an
  answer without `plain` (from before), `<word>: Technical note: <reason>`. It stays marked "AI: a
  separate AI session that read the change, not the person who decides".

## 4. An acceptance key added in the range says what to do (CLI-INV-128)

The check's reason `acceptance key not declared at the base: <name>` gains the hint the review reason
already has: `(added or changed in this range; declare it in an earlier pull request)`. The bundle's
key hint (CLI-INV-122) matches on the unchanged prefix.

## 5. The delivery gate's self-test uses its own lock (gate)

**Problem.** `scripts/delivery-enforce.sh` holds `.proofbound/delivery.lock` while it runs the gate;
the gate's `hooks-test` runs `scripts/tests/delivery-enforce.test.sh`, which takes the same lock (so
`make delivery-enforce` always fails there) and removes it on exit (removing the running workflow's
lock).

**Rule.** The lock's path is `${PROOFBOUND_DELIVERY_LOCK:-.proofbound/delivery.lock}`; the self-test
sets it to a path in its own temporary folder and never touches `.proofbound/delivery.lock`. The
self-test also runs once with the real lock held by a live process, and asserts it passes and the real
lock and its pid are still there.

## Contracts this changes

- **CLI-INV-125** (new, §1): the bundle page's **Accepted by** line from the ACC record verification
  checked, never from `index.json`; without `--repo`, the cited path and how to see the name;
  `acceptorOf` names nobody when the record's digest is not the cited one.
- **CLI-INV-126** (new, §2): every collapsible section's closed line summarizes its content; `headline`.
- **CLI-INV-127** (new, §3): `plain` (v- questions only, at most 500 runes), shown on the bench; the
  Acceptance page's AI note from a verifying AGENT record only, the verdict word first.
- **CLI-INV-128** (new, §4): the acceptance key reason's hint.
- **CLI-INV-118** amended: "the AGENT record's reason" becomes "the AI note of CLI-INV-127".
- **CLI-INV-81** amended: the answer may carry `plain` per CLI-INV-127.
- `docs/plans/business-acceptance-spec.md`: the agent note (§3, "What the agent reviewer said") and
  the reason table (`acceptance key not declared at the base: <name>`) link here.
- `docs/deferrals.tsv` `DEF-R2-RESTART-LOWS-001`: LOW-4 closed by §1. LOW-6 (no rendered-page check of
  the agent's line notes) stays open: §2 checks the template, not a rendered bench.

## Non-goals
- A manual-test (QE) box: `DEF-BENCH-QE-STEPS-001`, reframed after launch.
- Any change to who may accept, or to how acceptance is counted.

## Test derivations
- §1: a bundle with an accepted change, opened with `--repo`, shows "Accepted by <owner> · proven against
  the clone"; with the clone's ACC record altered after export the row is INVALID and no acceptor name
  appears on the page (showing `index.json`'s `accepted_by` instead fails this: positive control);
  without `--repo`, the "cited … open with --repo" line. `acceptorOf` on a record whose digest is not
  the cited one names nobody.
- §2: `headline` keeps a short text, takes the first non-empty line, cuts at a space with "…", hard-cuts
  a 120-rune word, counts runes, adds "…" when later lines are left out; the rendered Changes page and
  Audit room carry the headline in `<summary>` and no `<summary>Details</summary>`; no `<summary>` in
  `uikit/*.html` is one bare word (the old templates fail: positive control).
- §3: the schema constant still parses with `additionalProperties:false` and has `plain`; an answer with
  `plain` on a v- question parses and keeps it; on an r- question it is refused; 501 runes refused;
  whitespace-only dropped; an answer without it keeps its old digest; the prompt asks for it; the bench
  shows it; the Acceptance page shows "Not kept: <plain>" for a NOT_SATISFIED answer with a reassuring
  `plain` (dropping the word fails: positive control), "Kept: Technical note: <reason>" without
  `plain`, and no note for an AGENT record whose signature or answer digest does not verify, one signed
  by a key added in the range, one by a declared key that did not sign N's counted review, or one whose
  `commit` is another commit (using the record without these checks fails: positive control).
- §4: the reason carries the hint; the bundle's key hint still yields exactly one `note:` line for that
  key (`r2_restart_test.go` updated to the new reason).
- §5: the delivery self-test passes with the real lock held by a live process and leaves it in place
  (the old trap, which removed it, fails: positive control).

## Spec review (non-author, 2026-12-05): NEEDS_WORK, revised
H1 (an altered ACC makes the row INVALID, so the mismatch line could not happen) — §1 now takes the
acceptor from the verified record and never from `index.json`. M1 verdict word kept first; M2 `plain`
shown on the bench; M3 the AGENT record verified before use; M4 contracts listed. LOWs L1-L7 folded in
(headline edge cases, a mechanical summary test, `plain` rules, schema/prompt tests, printableUnit and
the deferral row, the lock test, the r2 test update).

**Round 2 (2026-12-05): NEEDS_WORK, revised (last spec round, Law 11).** All round-1 findings resolved.
MED-1 a forged AGENT record (a key added in the range, or another commit's record) still verified with
HEAD's keys: §3 now requires the record's `commit` to be N and its signer to be N's counted reviewer.
LOW-1 §1 says how the record is read (at HEAD, used only at the cited digest); LOW-2 the INVALID-row rule
cited from its real home. LOW-3 (the summary test catches one-word summaries only) recorded: today
every summary passes it and the two old ones fail it.

## Code review (non-author, 2026-12-05): NEEDS_WORK, fixed
The code matched the spec and no trust hole was found; three positive controls did not hold. MED-1 the
AGENT record's signature check had no failing case: a record whose answer was replaced (signature no
longer verifies, digest matching) and one signed by a key declared since the base that did not sign
N's counted review now show no note (dropping `verifyRecord` fails the first). MED-2 the release page's
"Accepted by" line was never rendered in a test: the page is rendered with and without the clone and
after the record is altered (deleting the line fails it). MED-3 the lock test checked before the EXIT
trap ran: the whole self-test now runs again as a child with the real lock held by a live process, and
the lock is checked after the child exits (the old trap fails it: "the self-test removed or changed
the real lock"). LOW-1 every counted reviewer may have signed the AGENT record. LOW-2 a cut headline is
at most 100 runes with its "…". LOW-3 (the acceptor is read at `HEAD`, not the HEAD verification
resolved; the digest check makes it the same bytes) recorded here.

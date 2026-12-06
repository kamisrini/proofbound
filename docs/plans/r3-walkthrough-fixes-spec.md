# R3 walkthrough fixes: a review that needs work says why, covered commits say so, `task stop` says what it did

Spec for `DEF-R3-INCONCLUSIVE-SURFACE-001`, `DEF-TASK-STOP-WORDS-001` and `DEF-UI-ACTING-BAR-LAYOUT-001`,
found walking ScentBid PR 3 on 2026-12-06. Owner, 2026-12-06: "lets fix these". Invariants
CLI-INV-136..140. Decision: `VD-review-reason-in-text-zigyca`. Two non-author rounds
(`r3-fixes-spec-review-20261206`, rounds 1 and 2; round 2's MED and LOWs folded in without a third round,
per Law 11) in `kernel/internal/cli/SPEC.md`. Implements `BR-vertical-mvp-xc31gp` O-1.

The case: a reviewer sealed a review of a change's last code commit C, covering six earlier commits,
with all 13 promises Inconclusive. The review is NEEDS_WORK. Then:
- the Audit room showed the earlier commits as "Not reviewed yet", with **Review this** for one of them
  (`nextStep` takes the first NO REVIEW commit), though the review covered them and the way out is a new
  commit (F01);
- **Changes** said "The reviewer recorded NEEDS_WORK without marking a promise or line", because
  `needsWorkCauses` lists only Not kept promises (F03);
- the agent answer told the writer to fix code, with no list of the Inconclusive promises (F04);
- nothing anywhere said why: an outcome carries no reason (F05);
- `proofbound task stop` printed `no task` both when it stopped the task and when there was none, and
  the owner stopped it too early without knowing (F02);
- the **Act as** section had no style rule and ran edge to edge (F06).

## 1. The reviewer's reason, signed in the review's text (CLI-INV-136)

- **Draft.** `draftVerdictObligation` gains `reason` (`json:"reason,omitempty"`). A draft without it
  keeps its bytes. A draft written by this version is refused by an older binary (seal's draft decoding
  is strict): local, and accepted, as for `see_it`.
- **Bench.** Under each "kept?" question, a one-line input `f-v-<g>-<i>` (label "Why (one line, for the
  writer and the spec owner)", `value="{{$o.Reason}}"`), always shown, as the clarity question's finding
  input is; it is kept only on **Not kept** or **Inconclusive**. app.js already sends any `input[name^=f-]` of the fieldset as `finding`; `applyDecisions`'
  `verdict` case sets `o.Reason = dec.Finding` after `checkReasonOrEmpty` (as the clarity case does), and
  clears it when the outcome is SATISFIED.
- **Carried through.** `mergeDecisions` carries the reason for verdict obligations as it carries the
  finding for clarity reviews, so a saved draft, a page reload and seal all keep it.
- **Rules, at seal.** The reason must pass `checkReasonOrEmpty` (at most 500 characters, no control or
  invisible formatting characters: one line, no bidi spoofing) and may not contain `"artifact_sha256"`
  (which would move the self-digest's window); seal refuses either, naming the promise. A reason on an
  outcome other than NOT_SATISFIED or INCONCLUSIVE is not written. Seal refuses a reason on an obligation
  when another obligation of the same verdict has the same id and the same outcome (one id under two
  requirement revisions), so each body line names exactly one obligation.
- **Where it is written.** Not in the verdict's JSON front matter: `proofbound.obligation-verdict.v2`
  and the reviews connector are unchanged, and a verdict with no reason keeps today's bytes exactly.
  Seal appends to the OV artifact's text, after the existing line, only when at least one reason is left:

  ```text

  Why, in the reviewer's words (shown, never counted):
  - O-FR-024 NOT_SATISFIED: the price check uses < where the spec says at most
  ```

  one line per obligation, in the verdict's obligation order. The self-digest covers the whole file, and
  so does the `.sig` (`SignArtifact` signs the tag and the file's bytes). FIXFWD `records` digests are
  computed from the same sealed bytes, so they still match.
- **Read back.** `verdictWhy` returns reasons keyed by (requirement id, requirement digest, obligation
  id) from an OV file's bytes at HEAD only when: the file parses (`ParseObligationVerdict`); its
  `artifact_sha256` equals the ledger event's; and its `.sig` verifies with the declared reviewer's key
  at the view's head (`fileSignature`, which reads `HEAD:` today, takes the head and that head's
  declared keys, so a past moment of the page reads the reason as it stood then). A reason in a review
  that is not signed is written but never shown; seal says so in one line. Then only lines after the marker line,
  exactly as written above, each matching `^- (O-[A-Za-z0-9._-]+) (NOT_SATISFIED|INCONCLUSIVE): (.+)$`,
  attached to the one obligation with that id and that outcome (seal guarantees there is at most one;
  a line matching two is ignored). Anything else is ignored. A reason is display only: `check`, the gate, the warranty and
  every count ignore it.
- **Which verdict.** `computePromises` stays a pure fold. Its `decided` and `proof` entries keep the
  deciding verdict event's `ArtifactPath` and `ArtifactSHA256` (the highest-seq verdict for the
  promise, as today), exposed on `promiseView` unexported. A separate pass, at the view's HEAD, reads
  that file and fills `promiseView.Why` (`json:"why,omitempty"`). `withSliceCoverage` copies `Why` with
  State and Reviewer.
- **Shown** on Changes (§2), in the agent answer (§3), on the Promise map beside the promise's state,
  and in the reviewed-commit view beside each outcome. Not on the Acceptance page: it is offered only
  once the review passes, when no promise is Not kept or Inconclusive.

## 2. Changes says what was marked (CLI-INV-137)

`needsWorkCauses` lists, in promise order, every promise whose state is NOT KEPT or INCONCLUSIVE:
- "Promise O-X not kept[: <why>][ (unclear: <finding>)] (reviewed by R)." The reviewer's reason
  first; a clarity finding on the same promise, which today is shown in its place, follows in brackets.
- "Promise O-X inconclusive: the reviewer could not confirm it[: <why>] (reviewed by R)." with the new
  kind `causeInconclusive`, which is in `needsWorkKinds` and labelled "Review asked for changes".

"Without marking a promise or line" is shown only when no promise is NOT KEPT or INCONCLUSIVE and no
line was rejected.

## 3. The agent is told which promises, and why (CLI-INV-138)

In `agentNext`, after the BLOCKED steps:
- a NOT KEPT promise: `fix_code`, why "O-X was reviewed as not kept[: <why>]" (reason added);
- an INCONCLUSIVE promise (new): `fix_or_make_checkable`, why "O-X was reviewed as inconclusive: the
  reviewer could not confirm it[: <why>]", command "commit a fix, or what makes it checkable (a test,
  run steps), with the task active".

Each promise in the answer's `change.promises` carries `why`. (No agent instruction file lists the
`do` values, so none changes.)

## 4. A commit covered by a whole-change review that does not pass says so (CLI-INV-139)

A commit is **covered by a review that does not pass** when its C1 state is NO REVIEW and one of its
FIXFWD notes is `FIXFWD-<C12>.json fixes nothing forward: <C12> itself does not pass` (written by
fixforward.go: `short(c,12)+" itself does not pass"`, joined as `name+" fixes nothing forward: "+why`,
appended to the C1 reason with `"; "`; nothing in `check` changes), **every** FIXFWD note on it is such
a refusal, and the covering commit's own C1 state is neither PASS nor FIXED FORWARD (amended after the
code review, M1: the note is never withdrawn, so a commit a later passing review left out, or whose
covering commit was since fixed forward, needs its own review again). `coveredCommits` decides it once
per report. When several such notes exist, the newest covering commit (latest in the period's commit
order) is named and all of them are dropped. Then:
- `changeCauses` gives it, **in place of** `causeNoReview`, one cause of kind `causeCoveredNeedsWork`:
  - when C's verdict status at HEAD is NEEDS_WORK (`reviewStatus`): "Covered by the review of the whole
    change at <C12>, which needs work: a later review of the whole change that passes fixes this commit
    forward." Label "Covered by a review that needs work".
  - otherwise (C blocked for another reason, or not synced): "Covered by the review of the whole change
    at <C12>, which does not pass yet: see <C12>." Label "Covered by a review that does not pass yet".
  Other FIXFWD notes stay as causes.
- `nextStep` skips it when looking for a commit to review, so the change's step comes from C's own
  state (BLOCKED: the fix step or the cause's command; UNBOUND: the sync step).
- **Now** lists no "Waiting for a reviewer" item for it.
- `agentNext` adds no `needs_independent_review` block and no `hand_off` step for it.
- **The Review bench** keeps its `waiting` set as it is (it decides the prefetched drafts and which
  `/review?commit=` opens), but never queues a covered commit, and a covered commit folds under a later
  one without ever heading a fold, so until a new commit of the change exists the queue has no entry for
  the change. It is listed under "Needs a new commit" (from the C1 lines, not the drafts) until a new
  commit of its change waits for review. A new
  rendered section of review.html, "Needs a new commit", lists each covered commit with its cause's
  words and a link to the change page (`reviewPage.NeedsWork` is filled today but not rendered; only
  covered commits are listed there). A fix commit's whole-change review is unaffected: `benchCoverage`
  derives the covered set from the C1 lines itself.
- **Where C's status comes from.** `causeInput` gains `CoverStatus`, C's `reviewStatus` at the view's
  head, C found by its 12-character prefix among the period's commits; `commitStates` fills it in a
  pass before `changeCauses` runs (C usually comes after the commits it covers).

A NO REVIEW commit with any other note, or none, is unchanged.

## 5. `task stop` says what it did (CLI-INV-140)

`proofbound task stop` prints `stopped task sdd:<change>` when a valid task was active (the task file is
read before it is removed), `no task to stop` when none was, and, for a task file whose contents are not one well-formed `sdd:<change>` (CLI-INV-34:
never "no task"), removes it and prints `stopped task (the task file was not a valid sdd:<change>)`.
A file that cannot be read (permissions, a directory) is an error, returned as it is, and nothing is
removed. `proofbound task` with no argument is unchanged. CLI-INV-34 is amended to say so. The current docs that
quote `task stop`'s output are updated (`docs/releases/r3/DEMO.md`, `DEMO-AGENT.md`,
`DEMO-AGENT-LIVE.md`); the past release's `docs/releases/mvp/QUICKSTART.md` is left as it shipped.

## 6. The **Act as** section's layout (no invariant)

`uikit/static/app.css` gains `.acting` like `.readonly` and `.newwork` (centred, 1120px, padded,
bordered), smaller switch buttons, hidden in print, as `DEF-UI-ACTING-BAR-LAYOUT-001` records.

## Non-goals

No notification to anyone; no reason field in the verdict schema; no reason required; nothing counted
differently; no change to `check`'s states or notes; no re-review of a sealed commit.

## Test derivations

- 136: a seal with a Not kept and an Inconclusive reason writes the block in order, the file parses and
  its `.sig` verifies; no reason → the file is byte-identical to today's; a reason on a Kept promise is
  not written; a reason with a newline, a bidi override, or `"artifact_sha256"` → seal refuses naming
  the promise; the reason survives draft save, page reload (`mergeDecisions`) and seal; `verdictWhy`
  returns both; a body line whose outcome differs from the front matter, a line before the marker, a
  file whose digest fails, and a file whose `.sig` does not verify each give nothing; one id with the same
  outcome under two requirement revisions → seal refuses its reason; a reason in an unsigned review is
  not shown. Positive control: drop the `.sig` check from `verdictWhy` → the
  forged-body test fails.
- 137: a NEEDS_WORK review with only Inconclusive promises → causes list each, kind
  `causeInconclusive`, never "without marking"; Not kept with a reason and a clarity finding → both, in
  that order.
- 138: agentNext with an Inconclusive promise → a `fix_or_make_checkable` step naming it and its
  reason; Not kept → `fix_code` with the reason.
- 139: a NO REVIEW commit with the "itself does not pass" note and C NEEDS_WORK → one
  `causeCoveredNeedsWork` cause in place of no-review, "needs work" words, the note dropped; with C
  blocked for a signature reason → the "does not pass yet" words; `nextStep` gives C's step, not
  "Review this"; Now has no review item for it; agentNext no hand-off; the bench queue has no entry for
  the change and its "Needs a new commit" section lists the commit. Positive control: remove the skip in `nextStep` → the test sees "Review this".
- 140: stop with a task → `stopped task sdd:x` and the file gone; stop without → `no task to stop`;
  stop with a malformed file → the file gone and the malformed words; an unreadable task path (a directory)
  → an error, nothing removed.

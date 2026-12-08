# Spec: the precedent ledger (P10)

**Status:** draft 3, 2026-12-08, **accepted for build** after two non-author rounds (Law 11). Round 2
returned NEEDS_WORK: 3 HIGH and 5 MED, all folded in here (marked "r2"). Its L3 and L4 are definitions
the builder needs, so they are folded in too; L1 and L2 are recorded in `DEF-P10-SPEC-LOWS-001`.
Round 1 returned NEEDS_WORK: 3 HIGH, 6 MED and 4 LOW, all folded in (marked "r1"). The owner chose Option A on 2026-12-08: a precedent informs the
Review bench, and in the fast lane it may stand in for the rule it answered. Decision:
`VD-p10-precedent-ledger-2026-12-08`. DoD: [ROADMAP.md](../../ROADMAP.md) "P10 — The precedent
ledger". Intent: CI-precedent-ledger-u8zryb. **Contract rows (proposed):** CLI-INV-159..168.
Budget (Law 11): spec rounds spent; one code round follows.

## 0. The problem

**In 2028** agent fleets ask the same review questions over and over. Two examples: "this change
also touched the shared config loader, outside its area" and "the tests cannot catch this logging
line". Housekeeping paths (`housekeepingPath`: docs, `.md` files, `.proofbound/` and similar) are never
asked about, so they never need a precedent (r2 H1). A
person answering each repeat by hand becomes either the bottleneck or a rubber stamp. Clarity
carry-forward (CLI-INV-111) already stops one question from repeating: whether a promise is clear
enough to review. P10 does the same for the two other per-hunk review decisions. Both already live
in the signed records under `docs/verification/verdicts/`:
- **area decisions:** a hunk outside the change's declared area, accepted or rejected with a reason
  (`AREA-<sha12>.json`, `hunks`);
- **untested-part decisions:** a part whose undo the tests did not catch, accepted or rejected
  (`TESTS-<sha12>.json`, `hunks`).

**Waivers are already precedent-shaped.** They are signed, path-scoped, expiring and reusable
(CLI-INV-56..59). P10 lists them and does not change them.

**What must not change:**
- A precedent never decides a person's review.
- A precedent never stands in for a trust input, clarity, the lane, independence, size, or evidence
  that failed (`not run`, `undo failed`, a failing baseline).
- The author of a change never benefits from a precedent it set, or from a decision on its own work
  (Law 9).

## 1. Two kinds of precedent (CLI-INV-159)

### 1.1 Remembered decisions (inform only)

A **remembered decision** is every per-hunk `accept` or `reject` in an AREA or TESTS record that:
- verifies (`verifyRecord`) with a key declared at its commit's first parent;
- was signed by a person's key: not `fl-` or `ag-` (`isMachineKey`).

They are read across history with `--full-history`, as P9's `recordRejects` reads them, so deleting
a record does not erase a rejection. A decision with no reason shows "(no reason given)" (r1 L2).
Nothing new is written. A remembered decision only **informs**: it is never pre-selected and never
counts.

### 1.2 Standing precedents (may stand in, in the fast lane)

A **standing precedent** is a person's explicit, signed, expiring statement that a kind of question
is settled:

```
proofbound precedent set <id> --kind area|untested --from <commit>
    --path <pattern> [--path <pattern>]...
    [--line-prefix <text> [--line-prefix <text>]...]     (required for --kind untested)
    --reason <text> --expires <YYYY-MM-DD>
```

It writes `.proofbound/precedents/<id>.json` (`proofbound.precedent.v1`), signed with `signRecord`
(signature embedded, as AREA, TESTS and waiver records are; r1 L1). Its fields: `id`, `kind`,
`paths`, `line_prefixes`, `from`, `from_record` (path and digest), `from_hunks` (the decided hunks'
paths and lines), `reason`, `by`, `created` (the committer date of the commit that adds it, read at
use; the local clock is never trusted, r1 L3), `expires`.

**Set-time checks (r1 H1, H2, M1).** `precedent set` refuses unless all of these hold:
1. The local key is a person's key.
2. `--from` names a commit, reachable from HEAD, whose AREA or TESTS record of that kind holds at
   least one `accept` that:
   - is a **remembered decision** (§1.1): signed by a person's key, never an `fl-` precedent-accept
     written by a seal (§4.2), so precedents are never derived from their own fast-lane output
     (r2 M3);
   - for `untested`, is on a part whose result was `not caught`;
   - was decided by a key **independent** of `from` (the C10 and C11 independence rule: not one of
     `from`'s roles);
   - is on a commit whose latest counting verdict is ACCEPTABLE;
   - is on a path that **no** person's record anywhere in history has rejected. The reader for this
     is `recordHistory` over the verdicts directory with `--full-history`, keeping only verified
     records signed by a person's key. It is not `rejectedPaths`, which reads only a unit's covered
     commits (r2 M5).
3. **Every** `--path` pattern matches at least one path of those accepted hunks. A precedent never
   reaches a path nobody decided on.
4. Every pattern is narrow (§2.1), and no pattern matches a housekeeping path or a trust input
   (`trustPath`), since those are never asked about or never eligible (r2 H1).
5. For `--kind untested`, at least one `--line-prefix` is given, and **every changed line** (§2.2)
   of every accepted hunk it generalizes starts, after leading whitespace, with one of the prefixes
   (for example `log.Printf(` or `// `). A prefix is at least 3 characters and is not whitespace
   alone. `precedent set` rebuilds each decided hunk's text from the source record's unit diff (the
   `from` commit, plus `covers` for a covering review), because the record itself holds only the
   path and a line label (r2 H2).
6. `expires` is at most 90 days after the date of HEAD's commit (`waiverMaxDays`).

`proofbound precedent revoke <id> --reason <text>` writes a signed revocation beside the record,
naming the precedent's **digest**: the sha256 of the record file's bytes, the same digest the FL
record's `records` field uses. Any verifying revocation **ever committed** in `X`'s history kills that
digest at `X`, so deleting the revocation file revives nothing. Running `set` again under a revoked id
creates a new digest, which the old revocation does not cover (r2 M1).
`precedent set` and `precedent revoke` never delete a record, so an expired or revoked precedent
stays in the tree and in history (r1 M6).

**Where to set one.** On the Review bench, an accepted decision offers **Make this a standing
precedent**, which fills in `--from`, the exact path and, for an untested part, suggested prefixes
taken from its lines. The bench prints the command for the person to run with their own key. It
never signs for them.

**Reach is shown (r1 H1).** A standing precedent applies to every change in the repository. The
bench, `report precedents` and the FL record say so: "applies to every change; set from
<change>".

## 2. Matching and life (CLI-INV-160)

### 2.1 Patterns are narrow

A pattern is either an exact repository path, or a path with at least one directory segment whose
**last** segment holds exactly one `*`. Examples:
- allowed: `go.sum`, `config/loader.go`, `internal/log/*.go`;
- refused: `*.go` and any other root-level `*`, `**`, `*` alone, a `*` in a directory segment,
  `..`, an absolute path, an empty pattern.

Matching is literal and done in Go, with no git pathspec.

### 2.2 What matches

- **An area question** (a hunk outside the change's area) matches an `area` precedent when its path
  matches one of the precedent's patterns.
- **An untested question** (a part whose result is `not caught`) matches an `untested` precedent
  when both hold:
  - its path matches one of the precedent's patterns;
  - **every changed line of the part** starts, after leading whitespace, with one of the precedent's
    line prefixes.

  **Changed lines (r2 H2)** are every `+` line and every `-` line of the part's `-U0` diff. The prefix
  is tested on the text after the one-character marker, and `\ No newline` lines are ignored. A
  removed check (`-  if err != nil {`) therefore fails the prefix test exactly as an added one would.
  A part with no changed lines never matches.

  `not run`, `undo failed`, a part past the 20th, a failing baseline, and a whole-change undo that
  was not caught never match.
- **Forced hunks never match (r1 M3).** A hunk the draft must reconsider, because a review covered by
  this unit already rejected it (`rejectedPaths`, the "Reconsidered" hunks), is never
  precedent-admitted.
- **A remembered decision** matches the same way, with its own exact path, and for an untested
  question with no prefix test.

### 2.3 Live

A standing precedent is **live** at a point `X` when all of these hold:
- it is present in `X`'s tree, and its record verifies with a person's key declared at `X`;
- `X`'s committer date is before `expires`;
- no verifying revocation of its digest was ever committed in `X`'s history (§1.2);
- `from` is an ancestor of `X`;
- it is not **disputed** at `X` (§2.5);
- **its promise holds** at `X` (§2.4).

### 2.4 Its promise holds (r1 M2)

Every promise of the change that `from` claims reads **PROVEN** at `X`. "PROVEN, code changed since"
also counts, and is shown beside it. Also:
- **No NOT_SATISFIED verdict was ever recorded** for `from`'s intent, in any revision, anywhere in
  `X`'s history. One kills the precedent permanently, so editing the spec cannot revive it.
- **No commit reverts `from`**, using P8's `reverts` relation: git's revert line in the message body.
  A manual undo without that line is not detected. That limitation is stated in §8.

### 2.5 Disputed (r1 M3, M4)

A standing precedent with digest `D` is **disputed** at `X` when either of these happened in `X`'s
history after the commit that added `D`:
- a person's verified record **rejects** a hunk that `D` would match (§2.2), in any review;
- a person's override or spot check **disagrees** with a fast-lane unit whose FL record names `D`.

A disputed precedent still informs, shown as disputed, but never stands in. Re-signing the same `id`
gives a new digest. **Only a new digest added after the dispute clears it**; the old digest stays
disputed. **A person's reject on a decided path is permanent (r2 M5):** that path is now rejected in
history, so `precedent set` refuses it (§1.2 check 2). Re-signing clears only disputes that came from
an override or a spot check.

## 3. Where precedents show (CLI-INV-161, CLI-INV-162)

- **Review bench and `review draft`:** beside each area and untested question, the bench shows:
  - up to 3 matching remembered decisions, newest first, then "and N more". Each shows its decision,
    reason, reviewer, date and commit, and whether its promise holds;
  - every matching standing precedent, live or not, and if not, why. Its id, reach and expiry are
    shown.

  The question's heading says "decided before". **Nothing is pre-selected**: the person still decides
  each question, and seal without a decision still refuses.
- **The agent reviewer** (advice to a person) gets the same matches as context.
- **The fast-lane verifier** gets, per part, only which standing precedent covers it, with its id,
  kind, patterns and prefixes. It never gets earlier reviewers' reasons, so people's past words do
  not bias it toward Kept (r1 L4).
- **`proofbound report precedents [--json]`** lists three kinds:
  - standing precedents: id, digest, kind, patterns, prefixes, from, reason, by, created, expires,
    live or why not, disputed and by what, and uses (fast-lane units that name it);
  - remembered decisions, grouped by path and decision, with counts and the newest example;
  - waivers (CLI-INV-56), with their own validity.
- **Now:** a standing precedent within 7 days of expiry, and every disputed one, is an attention
  item.

## 4. The fast-lane stand-in (CLI-INV-163..166)

### 4.1 Eligibility (CLI-INV-163)

P9's eligibility (CLI-INV-150) changes in exactly two conditions, each judged with precedents live
at **both `B` and `S`**. A revocation, dispute, NOT_SATISFIED verdict or revert that lands on main
therefore stops every open pull request branched before it, without a rebase (r2 H3):

1. **Inside its area.** An out-of-area hunk that matches a live standing `area` precedent no longer
   fails the condition.
2. **Tests can fail.** A `not caught` part that matches a live standing `untested` precedent no
   longer fails the condition, provided:
   - the baseline passes;
   - the whole-change undo is caught;
   - at least one part not covered by a precedent is `caught`;
   - **at most 20 changed lines per unit are covered by `untested` precedents** (r1 H2).

**Law 9 (r2 M4).** A precedent never stands in for a unit if any of these holds:
- its `by` key holds any of the unit's roles (`commitRoles`);
- its `from` is one of the unit's commits;
- **`from`'s roles overlap the unit's roles.** An agent never benefits from a decision on its own
  earlier work.

**Pinning (r1 M6).** P9's trust-input rule (§3.1 of the P9 spec) treats `.proofbound/precedents/`
specially:
- **No commit of the unit, and none in `B..S`, may touch it.** An agent can never add, widen or
  extend a precedent within the work that uses it.
- **Only the precedents the unit uses are pinned:** each must have the same digest at `P`, `B` and
  `S`.

**In code (r2 L4):** `.proofbound/precedents/` is dropped from `trustInputs`, which drives the
`P`/`B`/`S` comparison and the person's-version check, and kept in `commitsTouching`, which refuses any
unit or `B..S` commit that touches it. No other trust input is weakened.

Other precedents set or revoked on main between `P` and `B` therefore do not make an open pull
request ineligible.

### 4.2 What the seal writes (r1 H3; CLI-INV-164)

For every hunk or part that a precedent stood in for, the `fl-` seal writes into the unit's AREA or
TESTS record a decision `accept` with the reason `precedent <id>@<digest12>`.

The FL record gains `precedents`. Each entry holds:
- `id`, `digest`, `kind`;
- the `path` and `lines` it covered;
- its **use index**: its position among FL records naming that digest that are reachable from `S`,
  starting at 1 (r1 M4). **Only FL records whose seal holds count (r2 M2):** a record that verifies
  with a policy `fl-` verifier key and passes the `sealedUnits` rule. One record per commit is
  counted, memoized per `S`, so fake FL files cannot push a unit past its mandatory spot checks.
  Units sealed in parallel may each get index 1, which only adds spot checks.

**C10 and C11 (the Audit room and `check`) accept an `fl-` decision only when all of these hold:**
- its reason names a precedent;
- the unit's FL record names that precedent for that very hunk or part;
- that precedent was live at `S`.

Any other `fl-` accept is a finding: "accepted by the fast lane without a live precedent". So
WARRANTED and the Audit room agree.

### 4.3 What `check` recomputes (CLI-INV-165)

For each named precedent, `check`:
- reads the precedent from **`S`'s tree** (`S:.proofbound/precedents/<id>.json`; `S` is in HEAD's
  history, as `flRecordAt` requires) and compares its sha256 with the FL record's digest (r2 L3). A
  later deletion from HEAD never loses it;
- re-verifies that it was live at **both `B` and `S`** and matched the covered hunk or part;
- recomputes the use index.

A revocation, dispute or expiry **after** `S` does not void the verdict. It **flags** it on the
bench and in the Audit room, as P9's late closing events do.

### 4.4 Extra scrutiny (CLI-INV-166)

- A unit whose FL record names a precedent with **use index 1 or 2** is always a spot check,
  whatever `sample_percent` says.
- Any other precedent-admitted unit is a spot check when P9's sample value is below
  `min(10000, sample_percent × 200)`: twice the usual share.
- Both rules are recomputed by `check` from the FL record and the sample signature.
- A disagreeing override or spot check disputes each precedent named (§2.5), and the author agent's
  lane closes as P9 already says.

## 5. Built for 2028 volume

- Remembered decisions are indexed once per HEAD by path (memoized in the UI cache).
- Matching is a map lookup by exact path, plus one `*` scan per directory.
- Pinning only the precedents a unit uses means setting a precedent on main never forces open pull
  requests to be rebased.
- `report precedents --json` and `check --json` expose precedent use for a fleet supervisor.

## 6. Tests (planned; each must fail with its fix removed)

- `TestRememberedDecisions`:
  - accepts and rejects are remembered;
  - `ag-` and `fl-` decisions are not;
  - a deleted record is still remembered;
  - an unverifiable record is not;
  - an empty reason reads "(no reason given)".
- `TestPrecedentSet`:
  - refuses each of these:
    - an `ag-` or `fl-` key;
    - a `--from` decision that is missing, rejected, not independent, or on a NEEDS_WORK commit;
    - a path rejected anywhere in history;
    - **a second pattern that matches no decided path** (H1);
    - `*.go` at the root, `**`, `*`, and a directory `*`;
    - untested with no prefix, or a prefix that one of the decided hunk's lines does not start with
      (H2);
    - a `--from` accept written by an `fl-` seal, and an untested `--from` whose result was not
      `not caught` (r2 M3);
    - a pattern matching a housekeeping path or a trust input (r2 H1);
    - more than 90 days;
  - writes a verifying embedded-signature record;
  - never deletes.
- `TestPrecedentLive`:
  - each of these makes it not live: expired, revoked, `from` not an ancestor, a promise INCONCLUSIVE
    or NOT REVIEWED, **a NOT_SATISFIED verdict later followed by a spec edit** (M2), and a revert;
  - "PROVEN, code changed since" is still live.
- `TestPrecedentDisputed`:
  - a person's reject of a matching hunk in an ordinary review disputes it (M3);
  - so does a disagreeing override;
  - re-signing with a new digest after an override dispute clears it;
  - the old digest stays disputed;
  - a reject on the decided path is permanent (r2 M5);
  - deleting a revocation file does not revive the digest (r2 M1).
- `TestPrecedentMatch`:
  - an exact path and a last-segment `*` match;
  - a different directory does not;
  - an untested part with one line outside the prefixes does not (H2);
  - a removed line is tested after its `-` marker, a removal-only part of a non-prefix line does not
    match, and `- ` is never matched by the marker itself (r2 H2);
  - `not run` and `undo failed` never match;
  - a forced "Reconsidered" hunk never matches (M3).
- `TestBenchShowsPrecedents`:
  - the "decided before" heading appears, with at most 3 matches plus a count;
  - nothing is pre-selected; seal without a decision refuses;
  - the reach is shown.
- `TestVerifierPromptNoReasons` (L4): the fast-lane verifier's prompt carries precedent ids and
  patterns and no reviewer reasons.
- `TestFastLaneAreaStandIn`:
  - a matching out-of-area hunk is eligible;
  - not matching, expired or disputed is not.
- `TestFastLaneUntestedStandIn`:
  - a matching `not caught` part is eligible;
  - not eligible when every part is precedent-covered, when the whole-change undo is not caught, or
    when covered lines are over 20 (H2).
- `TestPrecedentLaw9`: a precedent signed by a unit's role, whose `from` is in the unit, or whose
  `from`'s roles overlap the unit's roles (r2 M4), does not stand in.
- `TestPrecedentLiveAtBase` (r2 H3): a precedent revoked on main after the pull request branched
  makes the unit ineligible, and `check` refuses a unit sealed with it.
- `TestPrecedentPinning` (M6):
  - the unit or `B..S` touching `.proofbound/precedents/` is ineligible;
  - an unrelated precedent set on main between `P` and `B` is not;
  - a used precedent whose digest differs between `P`, `B` and `S` is ineligible.
- `TestSealWritesPrecedentDecisions` (H3):
  - the AREA and TESTS records carry the `precedent <id>@<digest12>` accepts;
  - C10 and C11 accept them;
  - an `fl-` accept with no named live precedent is a finding.
- `TestCheckPrecedentNamed`:
  - counts;
  - stops when a named precedent was not live at `S` or did not match;
  - deleting the precedent file from HEAD later does not stop it (read by digest);
  - a revocation after `S` flags and does not void.
- `TestPrecedentSpotChecks` (M4):
  - use indexes 1 and 2 are spot checks at `sample_percent` 0;
  - two parallel units each get the index computed from their own `S`;
  - forged FL records naming the digest do not raise the index (r2 M2);
  - the doubled threshold is capped.
- `TestReportPrecedents`: text and `--json` list standing precedents, remembered decisions and
  waivers.
- `TestWarrantyPrecedentIDs`: the v3 fast-lane entry lists the ids; verify prints them.
- **Calibration:**
  - positive controls, each of which must fail its test:
    - pattern-to-decision matching removed fails `TestPrecedentSet`;
    - the prefix rule ignored fails `TestPrecedentMatch`;
    - the NOT_SATISFIED-ever rule removed fails `TestPrecedentLive`;
    - C10 accepting any `fl-` decision fails `TestSealWritesPrecedentDecisions`;
  - neutral control, which must leave every test passing: reordering a precedent's `paths`.

## 7. Payoff (Law 11, r1 M5, r2 H1)

`docs/releases/p10/demo-precedents.sh` runs on a throwaway clone of a real public repository, using
P9's setup. The README names the repository and the file. The setup is chosen so that the result has
exactly one cause: the `from` change is **a person's own commit**, reviewed by another person, so no
agent lane is touched by its fate. The file is a **non-housekeeping code file**, and the logging line
uses that language's logging call (for example `echo "debug:` in a shell project, or `log.Printf(` in a
Go one; the README states the prefix). Every step asserts its output:

1. A person's change edits that code file outside its area with a logging line the tests cannot
   catch. The reviewer accepts both: the out-of-area hunk and the untested part.
2. The reviewer sets two standing precedents from it: `area` on that file, and `untested` on that
   file with the logging prefix.
3. The agent's next small, otherwise caught change adds a logging line to that file. Its effects:
   - the bench shows "decided before";
   - the fast lane admits it, naming both precedents;
   - `check` says WARRANTED, and the Audit room agrees;
   - the warranty lists the precedents;
   - it is a spot check (use 1).
4. Another agent change on the same file **removes** a non-logging line there. It goes to a person,
   because a removed line must pass the prefix test too (r2 H2).
5. A person records a NOT_SATISFIED verdict on the first change's promise. The script asserts **the
   agent's lane is still open**. The agent's next logging-line change goes to a person, with the
   reason naming the precedent: "its promise no longer holds".
6. `proofbound report precedents` shows both precedents, why they are not live, their uses, and the
   remembered decisions.

## 8. Not in P10; residual risks

**Not in P10:**
- Precedents for clarity: CLI-INV-111 already carries it.
- Precedents for business acceptance or any value judgment.
- Precedents learned automatically. A person always signs; the bench only suggests.
- Cross-repository precedents (the vision's shared precedent corpus): later, with the Trust Engine.

**Residual risks** (documented, not fixed):
- **An agent with shell access to a person's key can run `precedent set`.** A precedent has more
  leverage than one review, which is why it is narrow, tied to decided paths, expiring, pinned, and
  spot-checked on its first uses. Keeping keys away from agents remains the person's job.
- **A manual undo without git's revert line is not detected as a revert.** The NOT_SATISFIED-ever
  rule and disputes cover the usual paths.
- **A line prefix is a syntactic test, not a semantic one.** A `log.Printf(` line can still carry a
  side effect. The 20-line cap and the verifier's reading of the diff bound it.

## 9. Contract rows (proposed)

| Row | Contract |
|---|---|
| CLI-INV-159 | Remembered decisions are every per-hunk accept or reject in a verifying, person-signed (non-`fl-`, non-`ag-`) AREA or TESTS record in `--full-history`. They inform and never count. Standing precedents (`proofbound.precedent.v1`, embedded signature, in `.proofbound/precedents/`) are written only by `precedent set` with a person's key. Each one: is set from a person's (never an `fl-` seal's) independent, ACCEPTABLE, never-rejected accept of that kind (for `untested`, on a `not caught` part), with no pattern matching a housekeeping path or a trust input; has every pattern matching a decided path; for `untested`, has prefixes that every decided changed line starts with; expires within 90 days of HEAD's date; and is revoked by a signed revocation naming its digest, which kills that digest once ever committed. Nothing is ever deleted. |
| CLI-INV-160 | A pattern is an exact path, or a path with a directory whose last segment holds one `*`, matched in Go. An area hunk matches an `area` precedent by path. A `not caught` part matches an `untested` precedent by path when every changed line (every `+` and `-` line of its `-U0` diff, tested after the marker) starts with one of its prefixes; a part with no changed lines never matches. Forced "Reconsidered" hunks never match. A precedent is live at `X` when it is present and verifies with a person's key, is unexpired by `X`'s date, its digest never revoked in `X`'s history, undisputed, `from` is an ancestor of `X`, every promise of `from`'s change is PROVEN (code changed since allowed), no NOT_SATISFIED verdict was ever recorded for `from`'s intent, and no commit reverts `from`. A person's reject of a matching hunk, or a disagreeing override or spot check on a unit naming it, disputes a digest; only a newer digest clears an override or spot-check dispute, and a reject on a decided path is permanent. |
| CLI-INV-161 | The Review bench and `review draft` show, per area and untested question, up to 3 matching remembered decisions plus a count, and every matching standing precedent with liveness and reach. They mark the question "decided before" and pre-select nothing. The agent reviewer gets them as context. The fast-lane verifier gets only covering precedent ids, kinds, patterns and prefixes, never reasons. |
| CLI-INV-162 | `report precedents [--json]` lists standing precedents (digest, live or why not, disputes, uses), remembered decisions grouped by path and decision, and waivers. Now lists precedents within 7 days of expiry and disputed ones. |
| CLI-INV-163 | In P9 eligibility, with precedents live at both `B` and `S`: an out-of-area hunk matching an `area` precedent no longer fails; a `not caught` part matching an `untested` precedent no longer fails, given a passing baseline, a caught whole-change undo, at least one caught part not covered by a precedent, and at most 20 precedent-covered lines. A precedent whose `by` holds a unit role, whose `from` is in the unit, or whose `from`'s roles overlap the unit's never stands in. No unit commit and no commit in `B..S` may touch `.proofbound/precedents/` (kept in `commitsTouching`, dropped from `trustInputs`); only used precedents are pinned, by digest at `P`, `B` and `S`. |
| CLI-INV-164 | The `fl-` seal writes `accept` with reason `precedent <id>@<digest12>` for each covered hunk or part, and the FL record names each precedent (id, digest, kind, path, lines, use index, counting only FL records whose seal holds, one per commit). C10 and C11 accept an `fl-` decision only when the FL record names a precedent live at `S` for that hunk or part; any other `fl-` accept is a finding. |
| CLI-INV-165 | `check` reads each named precedent from `S`'s tree, compares its sha256 with the named digest, re-verifies it was live at both `B` and `S` and matched, and recomputes the use index. A revocation, dispute or expiry after `S` flags and does not void. The v3 warranty's fast-lane entry lists the precedent ids. |
| CLI-INV-166 | A unit naming a precedent with use index 1 or 2 is always a spot check. Any other precedent-admitted unit is a spot check below `min(10000, sample_percent × 200)`. A disagreeing override or spot check disputes each precedent named. |
| CLI-INV-167 | The Review bench offers "Make this a standing precedent" on an accepted decision. It prints a `precedent set` command with `--from`, the exact path and suggested prefixes, and never signs for the person. |
| CLI-INV-168 | `docs/releases/p10/demo-precedents.sh` shows, on a clone of a real repository: a person's decision made once; two standing precedents set from it; on a non-housekeeping code file; an agent's repeat admitted to the fast lane, named in the warranty and agreed by the Audit room; a removed non-prefix line going to a person; the precedents dying when the promise is marked not satisfied, while the agent's lane stays open; and `report precedents`. |

# Spec: the precedent ledger (P10)

**Status:** draft 1, 2026-12-08. The owner chose Option A on 2026-12-08: a precedent informs the
Review bench, and in the fast lane it may stand in for the rule it answered. Decision:
`VD-p10-precedent-ledger-2026-12-08`. DoD: [ROADMAP.md](../../ROADMAP.md) "P10 — The precedent
ledger". Intent: CI-precedent-ledger-u8zryb. **Contract rows (proposed):** CLI-INV-159..167.
Budget (Law 11): at most two non-author spec rounds, then one code round.

## 0. The problem

**In 2028** agent fleets ask the same review questions over and over. Two examples: "this change
also touched the lockfile, outside its area" and "the tests cannot catch this logging line". A
person answering each repeat by hand either becomes the bottleneck or stops reading. Clarity
carry-forward (CLI-INV-111) already stops one kind of question from repeating: whether a promise is
clear enough to review. P10 does the same for the two other per-line review decisions:
- **area decisions:** a line outside the change's declared area, accepted or rejected with a reason
  (change-area spec, the signed AREA record);
- **untested-part decisions:** a part whose undo the tests did not catch, accepted or rejected with a
  reason (tests-can-fail spec, the signed TESTS record).

**Waivers are already precedent-shaped.** A signed waiver is path-scoped, expiring, decided before
the work, and reusable (CLI-INV-56..59). P10 lists waivers in `report precedents` but does not change
them.

**What must not change:**
- A precedent never decides a person's review.
- A precedent never stands in for a trust input, clarity, the lane, independence or size.
- The author of a change never benefits from a precedent it set itself (Law 9).

## 1. Two kinds of precedent (CLI-INV-159)

### 1.1 Remembered decisions (inform only)

Every area or untested-part decision that a person sealed is a **remembered decision**: path, line
range, decision (accepted or rejected), reason, reviewer, commit, the record it lives in, and the
date. "Sealed by a person" means it lives in a counting person's AREA or TESTS record: a non-`fl-`,
non-`ag-` key, declared at the commit's parent, and the record verifies. Nothing new is written.
Remembered decisions are derived from the signed records already in history, read with
`--full-history` as P9's lane reads verdicts, so deleting a record does not erase a rejection.

A remembered decision only **informs**. It is never pre-selected and never counts.

### 1.2 Standing precedents (may stand in, in the fast lane)

A **standing precedent** is a person's explicit, signed, expiring decision that a kind of question
is settled. It is written by:

```
proofbound precedent set <id> --kind area|untested --path <pattern> [--path <pattern>]...
    --from <commit> --reason <text> --expires <YYYY-MM-DD>
```

The command writes `.proofbound/precedents/<id>.json` (`proofbound.precedent.v1`) plus `.sig`,
signed by the local key. Its fields: `id`, `kind`, `paths`, `from` (the commit whose sealed decision
it generalizes), `from_record` (that AREA or TESTS record's path and digest), `reason`, `by`,
`created`, `expires`.

It refuses unless all of these hold:
- the local key is a person's key (not `fl-` or `ag-`);
- `--from` names a commit with a sealed, **accepted**, person-signed decision of that kind, on a path
  that one of `--path` matches. A standing precedent always generalizes something a person actually
  decided; it is never written from nothing;
- `expires` is at most 90 days ahead (the waiver limit, `waiverMaxDays`);
- every pattern is narrow (§2.1).

`proofbound precedent revoke <id> --reason <text>` writes a signed revocation beside it. The Review
bench offers **Make this a standing precedent** on an accepted decision, which fills in `--from` and
offers the exact path as the default pattern.

**Precedents are trust inputs.** `.proofbound/precedents/` is under `.proofbound/`, so P9's §3.1
already pins it. A precedent must be byte-identical at `P`, `B` and `S`, and be a person's version.
An agent can never add, widen or extend a precedent within the change that would use it.

## 2. Matching (CLI-INV-160)

### 2.1 Patterns are narrow

A pattern is an exact repository path, or a path whose **last** segment holds one `*`. Examples:
- allowed: `go.sum`, `web/package-lock.json`, `docs/changelog/*.md`;
- refused: `**`, `*` alone, any `*` in a directory segment, `..`, an absolute path, an empty pattern.

Matching is literal, done in Go, with no git pathspec (P8's rule).

### 2.2 What matches

- **An area question** (a hunk outside the change's area) matches a precedent of kind `area` when
  the hunk's path matches one of its patterns.
- **An untested-part question** matches a precedent of kind `untested` only when **all** of these
  hold:
  - the part's result is `not caught`. Never `not run`, `undo failed`, a part past the 20th, a
    failing baseline, or a whole-change undo that was not caught: those are evidence failures, not
    decisions;
  - its path matches one of the precedent's patterns.
- A **remembered decision** (§1.1) matches the same way, with its own exact path as the pattern.

### 2.3 Live

A standing precedent is **live** at a point `X` when all of these hold:
- its record and `.sig` verify with a key declared at `X` that is a person's key;
- it is not expired at `X`'s committer date;
- it has no revocation at `X`;
- it is not **disputed** (§4);
- **its promise still holds** (§2.4).

### 2.4 Its promise still holds

Take the promises of the `from` commit's claimed change. Using the Promise map's own vocabulary
(CLI-INV-45, P8), none may read NOT KEPT. Also, no commit since may **revert** the `from` commit (P8's
`reverts` relation). "PROVEN, code changed since" does not kill a precedent; it is shown beside it.
A remembered decision whose promise no longer holds is still shown, with that fact stated.

## 3. Where precedents show (CLI-INV-161, CLI-INV-162)

- **Review bench** (and `review draft`): beside each area and untested-part question, every matching
  remembered decision is shown, newest first, at most 3, then "and N more". Each shows its decision,
  reason, reviewer, date and commit, and whether its promise still holds. Every matching live
  standing precedent is shown with its id and expiry. **Nothing is pre-selected; the person still
  decides each question.** The bench says "decided before" in the question's heading, so a reader
  sees at a glance which questions repeat.
- **Agent reviewer:** its prompt includes the same matches, as context, never as an answer.
- **`proofbound report precedents [--json]`** lists:
  - standing precedents: id, kind, patterns, from, reason, by, created, expires, live or why not,
    and uses (fast-lane units admitted by it);
  - remembered decisions grouped by path and decision, with counts and the newest example;
  - waivers (CLI-INV-56) as a third kind, with their own validity.
- **Now:** a standing precedent within 7 days of expiry, and every disputed one, is an attention item.

## 4. The fast-lane stand-in (CLI-INV-163, CLI-INV-164)

P9's eligibility (CLI-INV-150) changes in exactly two conditions:

1. **Inside its area.** An out-of-area hunk whose path matches a **live** standing `area` precedent
   at `S` no longer fails the condition. Every other out-of-area hunk still does.
2. **Tests can fail.** A `not caught` part that matches a **live** standing `untested` precedent at
   `S` no longer fails the condition, provided:
   - the baseline passes;
   - the whole-change undo is caught;
   - **at least one part not covered by a precedent is `caught`**, so the change is never admitted on
     precedents alone.

Everything else in P9 holds unchanged: trust inputs, size, plainness, clarity, lane, independence,
the reply and the seal.

**Law 9 for precedents.** A precedent cannot stand in for a change if:
- its `by` key holds any of the unit's roles (`commitRoles`);
- its `from` commit is one of the unit's commits.

**Named everywhere.** For each part a precedent stood in for, the FL record gains `precedents`
(`[{id, digest, kind, path, lines}]`). `check` re-verifies that each named precedent was live at `S`
and is byte-identical at HEAD or legitimately revoked after `S`. A revocation after `S` does not void
the verdict, as with P9's closing events: it flags it. The warranty's fast-lane review entry (v3)
lists the precedent ids, and `warranty verify` prints them.

**Extra scrutiny.** The **first 2 fast-lane uses** of every standing precedent are always spot checks
(P9 §6), whatever `sample_percent` says. A fast-lane unit admitted by any precedent has its spot-check
threshold doubled, capped at 100.

**Disputed.** A person's override or spot check that disagrees on a fast-lane unit admitted by a
precedent **disputes** that precedent. A disputed precedent stops standing in (it still informs, and
the bench and Now show it as disputed) until a person signs a new one. The author agent's lane closes
as P9 already says.

## 5. Built for 2028 volume

- Remembered decisions are indexed once per HEAD by path (memoized in the UI cache), not re-read per
  question.
- Matching is a map lookup by exact path, plus one `*` scan per directory.
- `report precedents --json` and `check --json` expose precedent use for a fleet supervisor.

## 6. Tests (planned; each must fail with its fix removed)

- `TestRememberedDecisions`:
  - an accepted and a rejected decision are both remembered;
  - a decision by an `ag-` or `fl-` key is not;
  - a deleted record is still remembered;
  - an unverifiable record is not remembered.
- `TestPrecedentSet`:
  - refuses an `ag-`/`fl-` key, a missing or rejected `--from` decision, a pattern not matching the
    `--from` path, more than 90 days, `**`, `*`, and a `*` in a directory segment;
  - writes a verifying record.
- `TestPrecedentRevoke`: a revoked precedent is not live; it is still listed.
- `TestPrecedentLive`: expired, revoked, disputed, `from` promise NOT KEPT, and `from` reverted are
  each not live; "PROVEN, code changed since" is still live.
- `TestPrecedentMatch`:
  - an exact path and a last-segment `*` match;
  - a different directory does not;
  - `not run` and `undo failed` never match an `untested` precedent.
- `TestBenchShowsPrecedents`: matches appear newest first (at most 3 plus a count); nothing is
  pre-selected; seal without the person's decision still refuses.
- `TestFastLaneAreaStandIn`: an out-of-area lockfile hunk matching a live precedent is eligible; one
  not matching, or matching an expired precedent, is not.
- `TestFastLaneUntestedStandIn`: a `not caught` part matching a live precedent is eligible; when every
  part is precedent-covered it is not; with a whole-change undo not caught it is not.
- `TestPrecedentLaw9`: a precedent signed by a unit's co-author or reviewer, or whose `from` is in the
  unit, does not stand in.
- `TestPrecedentPinned`: a precedent added or widened in `B..S` makes the change ineligible (P9's
  trust-input rule names it).
- `TestCheckPrecedentNamed`:
  - `check` counts with the precedent named;
  - stops when the named precedent was not live at `S`, or its bytes differ;
  - flags, without voiding, a revocation after `S`.
- `TestPrecedentSpotChecks`: the first 2 uses are spot checks at `sample_percent` 0; doubling is
  capped at 100.
- `TestPrecedentDisputed`: a disagreeing override on a precedent-admitted unit disputes the precedent,
  and the next matching change is ineligible.
- `TestReportPrecedents`: text and `--json` list standing, remembered and waivers.
- `TestWarrantyPrecedentIDs`: the v3 fast-lane entry lists the ids; verify prints them.
- **Calibration:**
  - positive controls, each of which must fail its test:
    - matching that ignores the directory fails `TestPrecedentMatch`;
    - "live" that ignores the promise check fails `TestPrecedentLive`;
    - the "at least one caught part" rule removed fails `TestFastLaneUntestedStandIn`;
  - neutral control, which must leave every test passing: reordering a precedent's `paths`.

## 7. Payoff (Law 11)

`docs/releases/p10/demo-precedents.sh` runs on a throwaway clone of a real public repository (as P9's
demo does). It reuses P9's setup. Each step asserts its output:

1. An agent's change touches the lockfile outside its area, so it goes to a person (P9 exit 2), who
   accepts the line with a reason.
2. The person makes it a standing precedent from the bench's decision (`precedent set … --from`).
3. The agent's next change touches the lockfile again. The bench shows "decided before", and the fast
   lane admits it, naming the precedent; `check` says WARRANTED, and the warranty lists the precedent.
   It is a spot check (first use).
4. A person marks the first change's promise Not kept. The precedent is no longer live, and the third
   lockfile change goes to a person, with the reason naming the precedent.
5. `proofbound report precedents` shows all of it.

## 8. Not in P10

- Precedents for clarity: CLI-INV-111 already carries clarity.
- Precedents for business acceptance, or any value judgment.
- Precedents learned automatically from repeated decisions. A person always signs a standing
  precedent; the bench only suggests it.
- Cross-repository precedents (vision: the precedent corpus as a shared asset): later, with the
  Trust Engine.

## 9. Contract rows (proposed)

| Row | Contract |
|---|---|
| CLI-INV-159 | Remembered decisions are every accepted or rejected area and untested-part decision in a counting, verifying person-signed AREA or TESTS record anywhere in reachable history; they inform and never count. Standing precedents (`proofbound.precedent.v1` in `.proofbound/precedents/`, signed) are written only by `precedent set` with a person's key from an accepted sealed decision of that kind whose path a pattern matches, expire within 90 days, and are revoked by a signed revocation. |
| CLI-INV-160 | A pattern is an exact path or one `*` in the last segment, matched in Go. An area question matches an `area` precedent by path; an untested question matches an `untested` precedent only when `not caught`. A standing precedent is live when it verifies with a person's key declared at the point, is unexpired, unrevoked and undisputed, and no promise of its `from` change is NOT KEPT and no commit reverts `from`. |
| CLI-INV-161 | The Review bench and `review draft` show, per area and untested question, up to 3 matching remembered decisions (newest first, then a count) and every matching live standing precedent, mark the question "decided before", and pre-select nothing; the agent reviewer gets them as context. |
| CLI-INV-162 | `report precedents [--json]` lists standing precedents (live or why not, uses), remembered decisions grouped by path and decision, and waivers; Now lists precedents within 7 days of expiry and disputed ones. |
| CLI-INV-163 | In P9 eligibility, an out-of-area hunk matching a live standing `area` precedent at `S`, and a `not caught` part matching a live standing `untested` precedent at `S` (with a passing baseline, a caught whole-change undo, and at least one caught part not covered by a precedent), no longer fail; nothing else in CLI-INV-150 changes. A precedent whose `by` holds a unit role or whose `from` is in the unit never stands in. |
| CLI-INV-164 | The FL record names each precedent used (id, digest, kind, path, lines); `check` re-verifies each was live at `S` and is unchanged at HEAD, and flags a later revocation without voiding; the v3 warranty's fast-lane entry lists the ids. |
| CLI-INV-165 | The first 2 fast-lane uses of each standing precedent are always spot checks, and a precedent-admitted unit's spot-check threshold is doubled, capped at 100. |
| CLI-INV-166 | A person's override or spot check that disagrees on a precedent-admitted unit disputes each precedent it used; a disputed precedent informs but never stands in until a person signs a new one. |
| CLI-INV-167 | `docs/releases/p10/demo-precedents.sh` shows a decision made once, a standing precedent set from it, the repeat admitted to the fast lane and named in the warranty, the precedent dying when its promise breaks, and `report precedents`. |

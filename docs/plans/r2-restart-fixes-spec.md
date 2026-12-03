# ScentBid walkthrough restart fixes: the triage on the review page, the acceptance setting's ignore line, the bundle's key hint and acceptor, the Acceptance page's status lines

Spec for findings R2-F18..R2-F21 (`notes/journal/2026-12-02.md`), found running "Your first warranty"
end to end on a scratch clone of ScentBid before the owner restarts the walkthrough. Owner, 2026-12-02:
"go ahead and fix"; R2-F19's rule: `VD-bundle-keys-at-base-du6uja`. Invariants CLI-INV-112 (amended),
CLI-INV-121..124 in `kernel/internal/cli/SPEC.md`. R2-F22 and R2-F23 (§5) were found re-running the
page on the released build; owner, 2026-12-02: "fix".

## 1. The triage is on the page a review is made on (R2-F18, CLI-INV-112 amended)

**Problem.** R2-F17's markup ("Read these first", the size warning, the sorting note, the folds, the
agent's notes on lines) was put in `review.html`'s reviewed-commit branch (`{{with .View}}`). The
handler fills `Triage` and folds `Lines` for the page where a review is made, and that branch of the
template never read them, so no reviewer saw the triage. Its tests checked the data, not the page.

**Rule.** The page where a review is made renders the triage section, the folds and the agent's line
notes over its diff (keeping `data-keys`). The reviewed-commit page renders its diff as before R2-F17,
and `reviewedView` has no `Triage` field.

## 2. `acceptance.json` is not ignored (R2-F20, CLI-INV-121)

**Problem.** `init` ignores `.proofbound/*` and un-ignores the committed files, but not
`.proofbound/acceptance.json`, so `git add .proofbound/acceptance.json` (the quick start) is refused.

**Rule.** One list, `trackedProofbound`, holds the exceptions: `sdd-profile.json`, `keys/`, `waivers/`,
`tests.json`, `agent-review.json`, `acceptance.json`. `init` appends `.proofbound/*` and the list.
`keys init` appends the whole list when git ignores `.proofbound/acceptance.json` here (`git
check-ignore --no-index`: a repository set up by an older init, or by hand; the spec owner runs `keys
init` before acceptance), else only `!.proofbound/keys/` as today, and does so also when it then
refuses because the key is declared already. Lines already present are not repeated.

## 3. The bundle names the commit to bundle from (R2-F19, CLI-INV-122)

**Rule.** Unchanged: a bundle counts a key only when declared, with the same public key, at its base
and at HEAD. New: when any entry's reason contains `key not declared at the base` (review or
acceptance; both reasons name the key, the acceptance one now as `acceptance key not declared at the
base: <name>`), `warranty bundle` prints, after the entries and the summary, one line per **blocking**
key, from `git log --first-parent -m` over `base..HEAD` (so a key brought in by a merge names the
merge): `note: <name>'s key was declared or changed in <sha12> <subject>, after this bundle's base
<base12>; a key added in the range never counts`; or, when the key file is gone at HEAD, `note: <name>'s
key was removed in <sha12> <subject>: a removed key never counts`; or, when no commit in the range
touches it, `note: <name>'s key is not declared at this bundle's base <base12>, and no commit in the
range declares it: a later base cannot count it`. Then, only when every blocking key has a commit that
declared it and none was removed, one line `note: bundle from <sha12> or later to count these keys:
`proofbound warranty bundle <sha12>``, the newest of those commits on the first-parent line. No
blocked entry, no line.

## 4. The bundle names the acceptor (R2-F21, CLI-INV-123)

**Rule.** A VALID or UNREVIEWED bundle entry whose warranty cites an ACC record (CLI-INV-120) carries
`accepted_by` in `index.json`, ` accepted_by=<name>` on its line, and a name in VERIFY.md's new
"Accepted by" column (`—` when none).

## 5. The Acceptance page says where the technical review and the tests stand (R2-F22, R2-F23, CLI-INV-124)

**Problem.** The page always said "The technical review is separate and still needed.", even when a
counted review had marked every promise Kept; and with no `.proofbound/tests.json` it said "The
project's tests' result is not recorded yet (the technical review records it)", which no review
would ever change. A spec owner who does not read code reads both as "something is still pending".

**Rule.** The review line follows what each promise's "What the technical reviewer decided" says
(CLI-INV-118's counted verdict): every promise counted Kept, "The technical review is done: a reviewer
signed every promise below as Kept."; some, "The technical review is separate, and it does not count
every promise below as Kept yet: see each promise."; none, "The technical review is separate and still
needed." The tests line: a signed TESTS record at HEAD, its baseline as today (a baseline this
version does not read: "The reviewer's signed test run has a result this version does not read
(<it>)."); else, when `tests.json` is not declared at N's parent (where the review reads it), "This
project declares no tests (.proofbound/tests.json), so no test run is recorded for this change.";
else, when it is declared but cannot be read (no review records a run then either), "This project's
.proofbound/tests.json cannot be read, so no review records a test run: <why>"; else today's "not
recorded yet".

**Code review (non-author, 2026-12-02): NEEDS_WORK, fixed.** MED-1 the test built the page's data by
hand, so it never saw how the page decides "Kept" or "declared": the page's data now has a form that
takes the ledger, and two ledger tests check it (a counted review, a review by the commit's author
that must not read "done", tests declared then run). LOW-1 an unreadable `tests.json` and LOW-3 an
unknown baseline gave a forever-pending or blank line: each has its own words. LOW-2 the business
acceptance spec now links here.

## Code review (non-author, 2026-12-02): NEEDS_WORK, fixed
- MED-1 `keys init` refused an existing key before the `.gitignore` step, so the spec owner of an
  earlier round never got the line: the step now runs on that path too.
- MED-2 the hints named every key changed in the range and said "bundle from" each: now only blocking
  keys, one bundle-from line, and the never-declared and removed cases say a later base won't help.
- LOW-1 merges (no files in plain `git log`; side-branch commits named): `--first-parent -m`. LOW-2
  `.proofbound/*` matched as text: asked of git. LOW-3 `accepted_by` stored escaped in index.json: the
  raw name. LOW-5 VERIFY.md's empty-range row had 6 cells: 7. LOW-4 (the acceptor read from HEAD, not
  checked against the cited digest in `acceptedBy`) and LOW-6 (no rendered-page check of the agent's
  line notes) recorded in `DEF-R2-RESTART-LOWS-001`.

## Non-goals
- Judging a bundle's keys per pull request, or an option to choose the key base (the VD says why).
- The Audit room's Issue button prints no hint (it shows each entry's reason, as today).

## Test derivations
- §1: the bench flow's page, after a tests run, contains the triage section, "Read these first" with
  the part no test caught, and a fold; with the old template it does not (positive control).
- §2: a repository with the pre-acceptance `.gitignore` ignores `acceptance.json` (control); after
  `keys init`, `git check-ignore` says it, the keys, `tests.json` and `agent-review.json` are not
  ignored, `.proofbound/db` and drafts still are, and no line is repeated; a repository without init's
  line gets only the keys line; `init`'s `.gitignore` snapshot includes the new line.
- §2 (review M1): with the key declared already, `keys init` refuses and acceptance.json is no longer
  ignored; with the upgrade removed on that path, the test fails (positive control).
- §3: no hint when nothing is blocked by a key; lines only for blocking keys (review and acceptance),
  each naming its newest first-parent change (a merge for a key from a merged branch, never the side
  commit), never a key that blocks nothing; the bundle-from line names the newest; a key never declared
  or removed gets its own line and no bundle-from line; emitting every changed key fails the test
  (positive control).
- §5: the rendered page (`accept.html`) carries each review line for all, some and no promises
  counted Kept, and each tests line (a record, an unknown baseline, no declared tests, unreadable, and
  declared with no record); with the old fixed sentence, or the old tests line, the test fails
  (positive control). From the ledger: "still needed" then "done" around a counted review, with "no
  tests" throughout; a review by the commit's own author keeps "still needed" (counting it as Kept
  fails the test: positive control); declared tests read "not recorded yet", then the signed run's
  result (reading tests as always declared fails the end-to-end test: positive control).
- §4: the acceptance end-to-end bundle's line, `index.json` and VERIFY.md name the acceptor; with the
  old `bundle.go` they do not (positive control).

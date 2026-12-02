# Review triage: read what nothing vouches for first, and the tests that name each promise

Spec for finding R2-F17 (`notes/journal/2026-12-01.md`, `DEF-REVIEW-TRIAGE-001`). AI-written changes
are too large to read line by line, and the Review bench gives no order: the per-part test result
("caught" / "No test checks this") sits beside a whole diff in file order. Owner, 2026-12-02: "we
still need code as we have for tech folks, but having these 3 would speed up and assist the
process": keep the full code view, add (1) grouping by what vouches for the code, (2) the agent
reviewer's findings pinned to lines, (3) a size warning. Invariants CLI-INV-112..115.

The reviewer's decisions do not change: Kept / Not kept / Inconclusive per promise, a decision per
part no test caught, and per line outside the area. These aids only order and point.

## 1. Read these first, and caught code folded in place (CLI-INV-112), revision 2

The code view keeps git's order and its hunks (3 lines of context, as today). Two additions:

**A trustworthy run.** A tests run counts for triage only when its baseline passed (`Baseline ==
pass`) and undoing the whole change was not `not caught` (`undo failed`, or nothing to undo, still
counts: each part's own result is what folds). Otherwise nothing is
folded and the page says why ("the tests do not pass reliably, so nothing is folded").

**"Read these first"**, a list at the top of the code view, each entry with the existing **Show in
the code** jump: every part no test caught, every part not tried (past the 20th part, the page says
"parts past the 20th were not tried"), every part Proofbound could not check, every file outside the
spec's area (decided per file with `!inArea`, never from the capped hunk list), every test file
(`tests.json` paths, else files named like tests), every agent-instruction file (CLI-INV-83), the
claimed spec's own edits, `scope.paths`, `.proofbound/` and `gates/` files, the hook settings and the
pull-request workflow file; a part listed for several reasons shows them all. Removed-only parts and
deleted files are listed and jump to their file's header (built as code review M2 allowed: no old line
numbers), and any such entry, or a whole-file entry, keeps every hunk of its file open. With no
trustworthy run, every code part is listed. An entry past the view's line budget is still listed, with
"not shown in the page: `git show <commit> -- <path>`".

**Folded in place:** a hunk holding a test part and no line flagged not tested or outside the area
(lines the agent cites may fold; the summary counts them), every test part in it caught, under a trustworthy run, collapses into a
`<details>` titled "Caught by the tests (N lines)"; its summary also counts what is inside ("2 lines
with no recorded agent edit, 1 agent finding"). A mixed hunk stays open. Lock summaries and binary files never fold (stricter than
folding a fully caught lock file, code review L4). Housekeeping files other than
those listed above fold the same way under "Specs, docs and Proofbound files (N lines)". Folding uses
`<details>` (works without JS, from the keyboard, and opens for print); a jump to a line inside a
folded hunk opens it, as does a URL hash on page load. The view's line budget is spent in file order as
today; folded lines count toward it as they always did.

The page says once, above the view: "Caught means removing this part made the test command fail
(failing to build counts): the tests notice it, not that they check what the promise says. Read the
tests named under each promise."

## 2. The tests that name each promise (CLI-INV-113)

Each promise card already links the added lines that name its key (`FR-002`) outside the spec
folder. They are now split: **Tests that name FR-002**, lines in the declared `tests.json` paths,
listed first with every file and line (`promiseLines` keeps every line, not only the first); when the
project declares no test paths, lines in files that look like tests (a path segment `test`, `tests`,
`__tests__` or `spec`, or a file name ending `_test.go`, `.test.<ext>` or `.spec.<ext>`, or starting
`test_`), labelled "files that look like tests"; then other lines. A promise no test line names says:
"No test in this change names FR-002." This is the link R2-F16's Acceptance page reuses.

## 3. The agent reviewer's findings on the lines (CLI-INV-114)

When the agent reviewer has answered, each line it cites (`lines` in its answer, already checked
against the change) carries an "agent" flag in the code view, and below the line, as page text in a
`<details>` (readable without JS, from the keyboard and by screen readers; no hover), every question
that cites it with the agent's outcome and reason. Advice only, as today: nothing is chosen for the
person.

## 4. A size warning (CLI-INV-115)

N is the sum of added and deleted lines from `git diff --numstat` over the review's unit (for a review
of the whole change, from its base), not counting housekeeping paths, lock files (the bench's lock
list) or binary files (numstat `-` counts 0). When N > 400, the bench and `review draft` say: "This
change is N lines of code. Large reviews are easier to get wrong: consider claiming fewer promises per
pull request (promise slices)." A warning only; nothing is refused.

## Non-goals
- No change to any decision, record, the gate, `check` or warranties.
- No per-test attribution of which test caught a part (the tests run as one command).
- No hiding: every line stays reachable in one click.

## Test derivations
- Read these first: a fixture with a caught part, a not-caught part, a not-caught removed-only part, a
  deleted file, a file outside the area past the hunk cap, a test file, the claimed spec's edit and a
  docs edit lists exactly the not-caught, removed-only, deleted, out-of-area, test-file and spec parts.
- Folding: the all-caught hunk is folded; a hunk holding a caught and a not-caught part is open; the
  docs edit folds under "Specs, docs and Proofbound files"; every line of the view appears exactly once
  (folded or open), and the view holds the same lines as before.
- Trustworthy run: an unreliable baseline, or a whole change not caught, folds nothing and says why;
  no run lists every code part.
- Budget: a not-caught part past the view's line budget is listed with its `git show` line.
- Jumps: a jump to a line inside a folded hunk opens it.
- Tests that name: a declared test path naming FR-002 is listed first with every line; a production
  file `latest.go` naming it is not called a test; with no declared paths the look-alike label is used.
- Agent flags: a line cited by two questions shows both reasons; an uncited line has no flag.
- Size: N = 401 warns, 400 does not; a `go.sum` or spec change of 1000 lines does not warn.
- Positive control for each rule: without it, its test fails.

## Spec review (non-author, round 1, 2026-12-02): NEEDS_WORK, folded into revision 2
Adopted the reviewer's simpler design: one view in file order, fully caught hunks folded in place, a
"Read these first" list (H1 parts vs hunks, M6 duplicate ids). H2 a trustworthy run only. H3 the list
names parts past the line budget. M1 test, instruction, not-tried, binary and lock files placed. M2 the
claimed spec, hook settings and workflow stay listed. M3 area by file. M4 folded summaries count flags.
M5 "failing to build counts" said. M7 "not tried" said. L1 declared test paths first; L2 text, not
hover; L3 N defined; L4 numbering; L5 every line once; L6 `<details>`.

## Spec review (non-author, round 2, 2026-12-02): NEEDS_WORK, folded in (no further round, Law 11)
N1 HIGH §2-§4 had been deleted by the revision: restored with round-1 L1-L4 applied. L-a lock and
binary files placed; L-b an `undo failed` whole run stated as trustworthy.

## Code review (non-author, 2026-12-02): NEEDS_WORK, fixed
H1 every reviewed-commit page answered 500 (review.html read Triage on reviewedView): fixed,
TestUILinksCrawl green. M1 not-shown decided per line. M2 removed-only placement amended above (header
jump, file stays open). M3 a mixed hunk in one hunk now tested (positive control run). M4 read-first
coverage tested (test file, instructions, hook settings, deleted, not tried). M5 tests.json, scope.paths,
`.proofbound/` and `gates/` read first. L1 guessed test files listed, L3 reasons merged, L4 and L5
stated; L2, L6, L7, L8 `DEF-REVIEW-TRIAGE-LOWS-001`. The review also found the R2-F12 bench carry
opened a second store session (TestUIOneStoreSession): the compute now prefetches carries.

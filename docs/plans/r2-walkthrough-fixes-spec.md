# ScentBid round 2 walkthrough fixes: branch arguments, the default branch, the bench's base

Spec for findings R2-F9, R2-F10, R2-F11 and R2-F14 (`notes/journal/2026-12-01.md`), found walking
"Your first warranty" on ScentBid PR 2. Owner, 2026-12-02: "lets start implementing these before I try
scentbid first warranty". Invariants CLI-INV-108..110 in `kernel/internal/cli/SPEC.md`.

## 1. A branch argument means the branch's last claiming commit (R2-F9, CLI-INV-108)

**Problem.** `review draft <branch>` and `warranty export <branch>~1` assume the branch's last commit
is its code commit. A real branch often ends with a commit that changes no code (Spec Kit ticking
`tasks.md`, `/wrap` notes, deferrals), and `review draft` then stops with "binds no spec change".

**Rule.** For `review draft <arg>` and `warranty export <arg>`: when `<arg>` is exactly a branch name
(`git show-ref --verify refs/heads/<arg>` or `refs/remotes/<arg>`, never an expression) whose commit is
the one `<arg>` resolves to (a tag of the same name wins, as in git, and is used as given), and the
branch's tip has no `Intent: sdd:` line (well-formed or not), the walk goes down the branch's first
parents (`--max-count 200`, `--not` the default branch of §2 when there is one): it passes commits
with no claim line that change only housekeeping paths (CLI-INV-33: specs, docs, notes, Markdown,
review records) and takes the first commit with a claim line. The command prints `note: <arg>'s last
commit <short12> claims no change; using <short12> <subject>, its last commit that does`. A commit
id, a tag, any expression (`<branch>~1`), a branch whose tip has a claim line, a walk that meets a
commit changing code without a claim, or one that finds nothing resolves exactly as given, and
today's errors apply.

## 2. The default branch when there is no origin/HEAD (R2-F11, CLI-INV-109)

**Problem.** A repository made with `git init` and `git remote add` (ScentBid) has no `origin/HEAD`;
`review draft` of a whole change then stops asking for `--base`, and `warranty export` falls back to
the commit's parent.

**Rule.** `defaultBranch` is the first of `origin/HEAD`, `origin/main`, `origin/master` that resolves
to a commit, else none. `review draft`'s default base, `warranty export`'s default base and the
bench's default base (§3) read it in place of `origin/HEAD`. The refusal that asks for `--base` says
"there is no origin/HEAD, origin/main or origin/master".

## 3. The bench's base on a branch (R2-F14, CLI-INV-110)

**Problem.** `proofbound ui` without `--base` on a repository with no tag took the root commit as the
period's base; the Review bench then could not fold PR 2's commits under the fix (CLI-INV-102: commits
of PR 1 in `base..L` changed the same paths), while `review draft` (base: merge base with the default
branch) reviewed the whole change.

**Rule.** With no `--base` and no base in the request, the period's base is the merge base of HEAD
with the default branch (§2) when the checked-out branch is not the default branch (by name:
origin/HEAD's target, else `main` or `master`; a detached HEAD counts as not) and that merge base is
not HEAD. Otherwise, the default branch included even with unpushed commits, it is today's rule: the
newest tag reachable from `HEAD^`, else the root commit. The page already shows its base.

## 4. Stop the task when the change is done (R2-F10, docs)

"Your first warranty" step 4 runs `task stop` right after the code commit. It now says to stop the
task when the change is done, after your own code review and its fixes (a fix after `task stop` is
refused until `task start` again). The quick start does not cover `task stop`, so only the walkthrough changes.

## Non-goals
- Choosing among several remotes: only `origin` is read, as today.
- Changing `check`'s, the audit's or the pull-request check's base rules.

## Test derivations
- §1: a branch ending with a commit that ticks tasks.md drafts its claiming commit through `review
  draft`, with the note, while the tip by id still fails with "binds no spec change" (the control);
  a sha, `<branch>~0` and `HEAD` are used as given; a tag of the same name wins; a tip with a
  malformed claim and a branch with unclaimed code below its tip are not walked; a branch whose tip
  claims is unchanged; the walk does not reach the default branch.
- §2: with `origin/main` and no `origin/HEAD`, `draftBase` and `exportBase` take the merge base with
  `origin/main`; origin/HEAD wins when both resolve and differ; then `origin/master`; with none, "".
- §3: on a branch ahead of `origin/main`, with no tag, the bench's default base is the branch point
  and the page computes from it (`viewLocked`); on main, with or without unpushed commits, today's.
  Folding from that base is CLI-INV-102, unchanged.

## Code review (non-author, 2026-12-02): NEEDS_WORK, fixed
- MED-1 the bench's base moved on `main` with unpushed commits: now only off the default branch.
- MED-2 the tests proved helpers, not the commands: `review draft` with a ledger, `viewLocked`, and
  origin/HEAD's precedence now tested; positive controls run for each rule.
- MED-3 a tip with a malformed claim, or unclaimed code below the tip, was walked past: no longer.
- LOW-1 a tag and branch of one name mixed commits: the branch's own commit must equal the resolved
  one. LOW-2 the plan's 200 cap wording aligned with the code. LOW-3 (with only `origin/main`, a
  whole-change draft on `main` gets a worse `--base` message) and LOW-4 (the default base is HEAD's
  merge base, not the drafted commit's, so `review draft pr2` from `main` asks for `--base`) recorded
  in `DEF-R2-WALKTHROUGH-LOWS-001`.

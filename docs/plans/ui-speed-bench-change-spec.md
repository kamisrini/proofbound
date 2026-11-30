# Spec: a fast UI, and a Review bench that reviews a change, not a task commit

**Status:** draft 3, accepted for build 2026-11-30 (two non-author rounds, §7).
**Owner:** project-owner. **Ships in:** v0.3.2 (fold-in until 2026-12-05).
**Resolves:** `DEF-UI-SLOW-PAGE-LOAD-001`, `DEF-BENCH-PROMISES-PER-TASK-001`. **Invariants:** CLI-INV-101..103.
**Found by:** the owner on ScentBid (an independent Spec Kit project), 2026-11-30; its `FINDINGS.md`
F-015 and F-019.

## 0. The gaps

1. **Every page takes 4–8 s.** Measured 2026-11-30 on a copy of the 6-commit demo repo
   (`proofbound ui`, curl, warm): Audit room 4.0–4.4 s, Promise map 4.1 s, Now 4.3 s, Review bench
   5.3–8.0 s; `/state` (git only, CLI-INV-94) 0.01 s. Each request runs `run(sync all)`, which opens
   and closes the store (embedded PostgreSQL start + stop), then opens it again for the audit
   (ui.go:462-481); the bench opens it again for drafts (workspaces_http.go:238, and :980 for a
   covering review). Nothing is reused between requests.
2. **The bench queues task commits, not changes.** A Spec Kit feature built as T001..T006 claims
   `sdd:001-catalog` six times. The queue lists all six, oldest first; the reviewer opens T001 (the
   app skeleton) and is asked whether it keeps all 7 promises, beside T001's diff alone. The honest
   answer is NEEDS_WORK, which then blocks (F-015). Opening the *latest* commit already gives a review
   of the whole change that covers the others (CLI-INV-95, `benchCoverage`), but nothing says so.
3. **A promise card doesn't point at its code**, and a 951-line `package-lock.json` fills the diff.
4. **Our own record said fix-forward wasn't shipped.** `VD-needs-work-fix-forward-kkb4sf` said "Until
   it ships" after it shipped; ScentBid's agent read that as current (F-015, F-019). Fixed in the
   working tree with this spec (§1d).

## 1. What changes

### 1a. One store session per request, and a cache of what that session computes (CLI-INV-101)

- **One session.** The UI's compute opens the store once and, on that store: runs the `sync all` steps
  (extracted from cli.go's `sync all` as `syncAllOnStore`; `sync all`'s output and exit codes are
  unchanged); computes the audit and the promises; and reads the ledger draft of **every claiming
  commit whose C1 line is not PASS** (the set `benchCoverage` and the queue may need, review F3). It
  then closes the store. `s.drafts` serves those from the result and opens the store only for a sha
  not in it (POST actions keep their own opens).
- **What is cached: only the compute's output** — `ledgerView`, the sync note and the drafts — keyed
  by the resolved base sha. Everything `viewLocked` and each page do after the compute (actor,
  read-only state, attestations, tags, states, excerpts, live state, queue eligibility) runs on every
  request, as today (review F4). An error result, including `ErrLocked`, is never cached.
- **The fingerprint** is a sha256 over:
  - `git rev-parse HEAD`, `git for-each-ref --format='%(refname) %(objectname)'` (branches and tags,
    which `describe --tags` and the base may read), and `git status --porcelain=v1 -z
    --untracked-files=all`;
  - `git config --get user.name` and `user.email`, and the path, size and mtime of the local signing
    key (`PROOFBOUND_KEY`, else `~/.config/proofbound/signing-key`, warranty/keys.go:17-29), absent =
    empty (the audit's C3 reads the local actor, audit.go:259);
  - the path, size and mtime of every file under `.proofbound/` except the database's own `db/`,
    `pgbin/`, `pgrun/`, `db.log`, `db.lock`;
  - the size and mtime of `.proofbound/db/global/pg_control` and the name and mtime of every file in
    `.proofbound/db/pg_wal/` (segments have a fixed size, so mtime is what moves);
  - the name, size and mtime of the top-level `*.jsonl` files in
    `connectorsessions.ProjectDir(home, root)`, absent = empty.
  With `DATABASE_URL` set the ledger has no local files: **the cache is off**, and each GET computes
  with one store session.
- **When each part is read, and what is accepted.** The repository, key and session parts are read
  before the compute; the database part right after the store is closed. Another process's write that
  lands between our close and that stat would be missed by this entry. That is accepted: any other
  proofbound command starts and stops PostgreSQL (seconds), and its shutdown checkpoint moves
  `pg_control` after our stat, so the next fingerprint differs; and the 5-minute cap below bounds it
  anyway (review F9).
- **Never older than 5 minutes.** An entry older than 5 minutes is recomputed even when the
  fingerprint matches: waiver expiry and other time-dependent states, and the sessions connector,
  which skips files modified in the last 10 minutes (sessions.go:116), so a session file can become
  readable with no file change (review F10). The page's "Generated" time is the compute time.
- **Every POST clears the cache** before it runs.
- **Not:** no background recompute, no cache across `ui` restarts, no change to the request gate,
  `/state`, `viewAsOf`/`asOfMem`, exports or bundle mode (they call the same compute and get the same
  cache rules).

### 1b. The queue lists a change once, when a review of its latest commit covers the rest (CLI-INV-102)

A waiting commit W is **folded** under a later waiting commit L only when **all** of these hold
(review F1, F2):
1. W and L each claim exactly one thing, the same `sdd:<change>` (`claimLines`), and neither is a merge;
2. W is in `coveredSet(L)`, the set a seal of L would cover (CLI-INV-95);
3. L is itself listed in this person's queue (it has a ledger draft and the person is eligible for it,
   workspaces_http.go:264-272);
4. `coverReviewerFor` passes for L's covered set for this person (they may review the change as a
   whole).

Otherwise W is listed alone, as today. L's entry then says **"Reviews the whole change: also covers
<short sha> <subject>, …"** for each folded commit.

- **Cost (review F5).** Each waiting commit's claims and merge status are read once per compute and
  held in the cache with it; `coveredSet` is called only for the latest waiting commit of each change
  (one call per change, not per commit), also inside the cached compute. Eligibility (3, 4) is
  checked per request, in memory.
- **Opening a folded commit directly** (a link, or `review draft` in a terminal) still works, with a
  note at the top: **"This judges every promise of <change> against this commit alone. To review the
  whole change, open <L short>."** with a link. Nothing is refused.

### 1c. Each promise points at the lines that name it; lock files are summarised (CLI-INV-103)

- **Which promises.** A promise whose ID is `O-<key>` (Spec Kit: `FR-`, `SC-`, `NFR-` keys,
  speckit.go:16,34). Other promise IDs (OpenSpec `O-<sec>-<n>`, record and specdir obligations) get no
  line, and no "no line" text either.
- **Which lines.** Added lines of the rendered review unit (within the 1,500-line view, bench.go:357),
  in files that are not Markdown (`*.md`) and not under the change's spec folder (the directory of the
  change's `tasks.md`), so the spec's own requirement lines are never the match (review F7). The key
  matches case-sensitively as a whole token: the characters before and after are not a letter, digit,
  `_` or `-` (`FR-003` matches in `it("FR-003: …")`, not in `FR-0031`, `FR-003-a` or `fr-003`).
- **What the card shows.** **"Lines that name FR-003 (n)"**, linking to the first, through the
  existing jump code (app.js:264), which marks all n; or **"No line in this change names FR-003"**.
  Display only: never part of what is judged or sealed. The card says "names", not "implements".
- **Lock files (review F6).** A file whose base name is `package-lock.json`, `yarn.lock`,
  `pnpm-lock.yaml`, `go.sum`, `Cargo.lock`, `poetry.lock`, `Gemfile.lock` or `composer.lock` is
  **always** rendered as its `diff --git` line (which keeps its Path, so every "Show in the code" jump
  and `#lineID` anchor into it lands on its header) and one summary line carrying the same Path:
  **"<n> changed lines of a lock file, not shown (git diff <base> <commit> -- <path>)"**, plus its
  flag counts when any ("<k> outside the area, <m> not tested"). Its area or tests decisions stay on
  their cards as today (round 2 F1, F2). A summarised file's lines don't count toward the 1,500-line
  view.
- The local key's path is `pbwarranty.KeyPath()` (honours `PROOFBOUND_KEY`, `XDG_CONFIG_HOME`, then
  `~/.config`). A change with two tips that are not ancestors of each other keeps the other tip
  listed. A promise shown in both a draft's reviews and its verdicts gets the same link on each card.

### 1d. The decision record says it shipped

`VD-needs-work-fix-forward-kkb4sf` gets a dated amendment: built in `cbb6b88`, `70e1f55`, `9ac65e0`,
`f5032a4` (CLI-INV-95..97, W-INV-14), released in v0.3.2 at `d98c479`; to review a change built in
several commits, review its latest commit. (In the working tree, review F11.)

## 2. What this is not

- No change to what `check` judges, to the covered set, or to any record format.
- Not a review-quality fix (a reason for "Not kept", ScentBid F-020/F-022): separate.
- Not a persistent or shared cache.

## 3. Tests (each must fail with its fix removed)

- **101 one session:** a page load opens the store once (counted through the `openStore` seam), and a
  covering-review bench page also opens it once; a second identical GET opens it zero times.
  *Calibration:* restore `run(sync all)` inside compute → the count test fails.
- **101 invalidation, one test per part:** after a cached GET, each of these makes the next GET
  recompute: a new commit; a new tag; an untracked worktree file; a new file under
  `.proofbound/drafts`; a touched fake `pg_control`; a new session file; a replaced key file; a changed
  `user.name`; a POST; a clock 5 minutes and 1 second later. *Calibration:* drop each part from the
  fingerprint → its test fails. *Neutral:* nothing touched → served from the cache.
- **101 errors and external database:** a compute that fails is not cached; with `DATABASE_URL`, every
  GET computes.
- **101 acceptance (real repository, embedded PostgreSQL, run by hand and recorded in the commit):**
  on a copy of the demo repo, the second identical GET of `/audit` and `/review` takes under 0.5 s,
  and after `git commit --allow-empty` the next GET recomputes (review F12).
- **102:** three commits of `sdd:x` → one entry naming the other two. *Calibration:* list every
  waiting commit → fails. Plus: a W claiming `sdd:x` and `sdd:y` stays listed (fails if rule 1
  checks only "includes"); a person eligible for W but not for L (they authored L) sees W listed
  (fails without rules 3-4); opening W shows the note and link.
- **103:** an added test line `it("FR-003 …")` gets the link; the same key only in
  `specs/x/spec.md` gives "No line"; `FR-0031`, `FR-003-a`, `fr-003` don't match; an OpenSpec promise
  shows neither; a non-Markdown file under the spec folder (`specs/x/contracts/api.yaml`) naming the key
  gives "No line" too. A `package-lock.json` in the unit renders as its header and one summary line and
  does not use the view's budget, also when its lines are outside the area (with the counts); a jump
  to it lands on its header.
- Existing UI, bench and fix-forward tests stay green.

## 4. Risks

- **A stale page** is 1a's risk: mitigated by the fingerprint, the 5-minute cap, POST clearing and the
  per-part tests; the gate (`check`) never reads the cache, so a stale page can mislead a person for at
  most one reload, never a verdict.
- **Folding** could hide a commit a reviewer wanted to judge alone: it stays openable, and the
  covering entry names it.
- **Token matching** is a hint and says so.

## 7. Review (owner-visible)

- **Round 1 (non-author, 2026-11-30): NEEDS_WORK.** F1 HIGH (folding could drop a change from the
  queue when the person can't review L) → §1b rules 3-4. F2 HIGH (a two-claim W folded but never fixed
  forward) → rule 1. F3 MED (draft prefetch too narrow) → every non-PASS claiming commit. F4 MED (cache
  scope; tags, key, git config) → only compute's output is cached; refs, git config and key added. F5
  MED (git calls per request) → claims read once per compute, `coveredSet` once per change, cached.
  F6 MED (lock files and the 1,500-line view) → summarised server-side, outside the budget. F7 MED
  (matches land on the spec) → Markdown and the spec folder excluded; token rule defined. F8 LOW
  (no default open) → sentence dropped. F9 LOW (read-order argument) → restated. F10 LOW (sessions'
  10-minute skip; use `ProjectDir`) → done. F11 LOW (1d already in the tree) → noted. F12 LOW
  (calibration) → tests for F1, F2 and a real-repository acceptance run added.
- **Round 2 (non-author, final per Law 11): NEEDS_WORK** on 1c only (1a, 1b acceptable). F1 MED (a
  flagged lock file rendered in full anyway) → always summarised, with flag counts. F2 MED (jumps into
  a summarised file had no target) → the `diff --git` line and the summary line keep the Path. LOWs
  (key path, spec-folder test, two tips, duplicate cards) → §1c last bullet and §3. Accepted for build
  by the author without a third round (Law 11); the code review checks these.

# Spec: the local UI does the job, not only shows the record

**Status:** draft 3, 2026-11-29, **accepted for build** (Law 11 budget spent: two non-author rounds;
round 2 found no HIGH, and its four MEDs are fixed here without a third round, §7). Owner asked
(2026-11-29): "we need to improve proofbound's internal UIs to be more functional, like audit rooms
etc.", then put it in the v0.3.2 launch scope (launch 2026-12-06), judged on merit rather than the
timeline.
**Depends on:** the fix-forward rule (VD-needs-work-fix-forward-kkb4sf, its own spec), which sets what
"the author fixes it" means. 1d's next step for a NEEDS_WORK change follows that rule.
**Implements (proposed, §6 D1):** one change intent under `BR-audit-room-ui-r7t3w1`, one new obligation.
**Contract rows:** new CLI-INV-86..CLI-INV-94 (one per item 1a–1i). Amended: CLI-INV-46 (Now's
items), CLI-INV-47 (the bench opens a reviewed commit, read-only) and CLI-INV-77 (the Changes page's
next action). CLI-INV-48 (the agent's steps) is not amended. All are
written into `kernel/internal/cli/SPEC.md` with the code. No row is relaxed: every amendment adds
what a page shows, and none changes what passes, blocks or is signed. The gate (`kernel/internal/gates`)
is not touched.
**Review budget (Law 11):** the code gets one non-author review.

## 0. The gap, in one line

The UI shows the whole record, but a person can't follow it: almost nothing links to where things
are explained or done, a blocked change never says what blocked it, and the next step is often "none".

**Evidence** (2026-11-29, `proofbound ui --base main` on the local demo's `totals-row` branch: an
agent's change that keeps both promises but edits `src/pricing.sh` outside its area; the reviewer
rejected that line, and no test catches it):

| Page | What a person sees | Why it fails them |
|---|---|---|
| Audit room | Exception "**Unreviewed change** · control C1 · commit 0e811c2cce79" | It *was* reviewed (NEEDS_WORK). `kindLabel("gate")` (ui.go:49) has one word for every C1 failure. |
| Audit room, Changes, Now | "BLOCKED: the reviewer recorded NEEDS_WORK (OV-0e811c2cce79-1); 2 of 2 obligations verified SATISFIED; 2 of 2 requirement reviews VERIFIABLE" | The real cause, the rejected line in `AREA-0e811c2cce79.json`, never appears next to the block. The verdict itself has `findings: []`. |
| Promise map | Both `003-totals-row` promises **PROVEN** | The change is BLOCKED. Both are true, and nothing says so. |
| Changes | The note says "The author fixes it in a new commit." (change.go:159), but the action is "**none**" | The note isn't actionable, and under today's rule it is also untrue: a new commit does not unblock (VD-needs-work-fix-forward-kkb4sf). |
| Now | The blocked item's command is `proofbound check <base>`; its link goes to the Audit room | Running it only repeats the verdict. |
| Audit room, Now, Review bench, Promise map | Commit ids, exceptions and promises are plain text | Cross-page links are few (Now → Audit room; Changes → one change); none leads from an exception to its code. |
| Review bench | Lists only NEEDS_WORK reviews (workspaces_http.go:182), and opens none of them (404 for any commit not waiting for review, workspaces_http.go:226-235) | Nobody can see in the browser what was decided, by whom, on which line. Passed reviews aren't listed at all. |
| Audit room (read-only) | The same long `keys init` instruction three times; every action greyed out | It doesn't say what a read-only person *can* do. |
| Audit room at 1400 px | "Review outcomes by agent" cut off at the right ("HUN…") | — |
| Audit room | Time rail: three dots, all labelled "2026-11-25" | It doesn't say what happened at each point. |
| Audit room | Exports: the JSON transcript (and countersigning) only | An auditor can't print it or take a spreadsheet away. |
| All | Nothing changes until you reload | A review sealed in another tab isn't shown. |

## 1. What changes

Each item says what a person sees, where its data comes from (all of it is recorded today; nothing new
is collected), and the test that proves it.

### 1a. Everything links to where it is explained or done (CLI-INV-86)

- **One helper builds every internal link**, and it carries the page's period (`base`). The target page
  then shows the same period, and its anchors exist. Only `/audit` reads `asof` today (ui.go:718), so
  `asof` is carried only between `/audit` views. A link from an as-of audit to another page says
  "(shown as of now)" beside it, rather than silently changing the moment.
- **Commit ids** everywhere: a claiming commit links to its change (`/change?claim=<name>&base=…#c-<sha>`),
  and change.html gets `id="c-<sha>"` on each commit. Any other commit links to its row on Now
  (`/now?base=…#c-<sha>`), which gets row ids.
- **Exceptions** (Audit room): **Open the change**, and for area and tests exceptions, **Show the
  line**, which opens the reviewed-commit view (1f) at that line using the existing anchors (CLI-INV-76).
- **Promises** (Promise map): each claiming commit links to its change; each promise links to its
  review (1f) when it has one.
- **Now, "Needs a person"**: each item's button goes to the page where you act (1d).
- **Rules:** an internal link is a path on this server built by the helper. It carries `base` and
  never the token (`k`). The only external links are the listed documentation URLs (today:
  `frameworkDocURL`, frameworks.go:140), each `https://github.com/kamisrini/proofbound/…`.
- **Test:** a crawler starts the UI on a fixture with one change in each state and a **non-default
  base**, and runs again from an `asof` audit view. It follows every `href` on every page and fails on:
  - a non-200 response;
  - a link containing `k=`;
  - an internal link without `base` (exempt: `/static/…` and same-page `#fragments`);
  - a link between `/audit` views that drops `asof`;
  - a `#fragment` whose `id` is not on the target page;
  - an external link not on the list.

### 1b. A blocked change says why, in plain words (CLI-INV-87)

- **Where:** the Changes page and the Audit room's C1 exception show **"Why it's blocked"**, one line
  per cause.
- **One function decides the causes:** `changeCauses` in `cli`. It reads the same inputs `check` and
  the audit already use, never the gate's text:
  - the commit's `check` line state (check.go:380-416);
  - the verdict status (`reviewStatus`, track.go:66). A status other than the known ones is "status
    unreadable";
  - each promise's state, from `computePromises` (workspaces.go:77), the function the Promise map
    already uses. A promise of the change that isn't PROVEN, with no NEEDS_WORK, is "review
    incomplete", naming each such promise and its state;
  - the area record (`readAreaRecord`);
  - the tests record.

| Cause | Plain words (example) |
|---|---|
| No review yet (NO REVIEW) | "Not reviewed yet: someone who didn't write it reviews it in the Review bench." |
| Not bound (UNBOUND, seen) | "The claim did not bind to a committed spec: check that the spec folder is committed and the claim is spelled right; `proofbound sync git` says why." |
| Review incomplete | "Not every promise is proven yet: O-FR-002 claimed, not reviewed." |
| Not in the record (UNBOUND, unseen) | "Not in the record yet: it appears after the next sync (reload this page)." |
| A promise not kept | "Promise O-FR-001 not kept: <the reviewer's finding>." |
| Out-of-area line rejected | "Changed outside its spec's area: `src/pricing.sh` line 3, rejected by demo-reviewer (no reason given)." |
| Uncaught part rejected | "No test catches `src/pricing.sh` line 3, rejected by demo-reviewer." |
| Tests baseline did not pass / unreliable / whole change not caught | Said in those words, with the test command (tests.go:501-526). |
| Review status unreadable | "The review record's status can't be read: re-seal the review." |
| NEEDS_WORK with none of the above | "The reviewer recorded NEEDS_WORK without marking a promise or line: open the review." |
| Review not signed / signature does not verify (CLI-INV-98) | "The review of this change isn't signed: `docs/verification/verdicts/OV-….md` has no signature. The reviewer seals it with their declared key." |
| Review key not declared at the base / missing at HEAD / shared by two names (CLI-INV-98) | "demo-reviewer's key was added in this pull request, so their review doesn't count yet: merge the key first, then review again." |
| Review not independent (CLI-INV-98) | "demo-reviewer is the author of this change, so their review doesn't count: someone else reviews it." |
| Review record not at HEAD / deleted / reverted in the range (CLI-INV-98) | "A review of this change was deleted in this pull request: `docs/verification/verdicts/OV-….md`. Restore it, or review again." |

- Each line-level cause shows its code excerpt (the bench's read-only diff rendering) and a **Show
  the line** link. The raw gate reason stays under **Details**, and in the JSON.
- Self-review is **not** a block cause. It is C8's own exception, with its own label. Amended
  2026-11-29 (signed-reviews-spec §2): a `check` BLOCK under CLI-INV-98 is a cause, read from the
  `check` line's reason, so a signature BLOCK with every promise PROVEN still names its cause; the
  signed-review rows above get one fixture each, like every other cause.
- **Test:** one fixture per cause, including review incomplete and status unreadable. Each page names
  exactly that cause, and only it. A neutral control, run on every fixture: changing the gate's reason
  text changes no cause.

### 1c. Labels say what happened (CLI-INV-88)

- The C1 exception's title follows 1b's cause:

| C1 state | Title |
|---|---|
| NO REVIEW | **Not reviewed yet** |
| BLOCKED, NEEDS_WORK | **Review asked for changes** |
| BLOCKED, counts short | **Review incomplete** |
| BLOCKED, status unknown | **Review status unreadable** |
| UNBOUND, seen | **Claim not bound to a committed spec** |
| UNBOUND, unseen | **Not in the record yet** |

  "Unreviewed change" is retired. C8's "Reviewed by its own author or owner" is unchanged and not
  reused.
- **Promise map:** a promise PROVEN whose claiming commit is not PASS gets the note "Kept, but the
  change is blocked: <1b's first cause>", linked to the change.
- **Test:** a table test over every C1 state and reason. The promise-map fixture shows the note.

### 1d. One next step per change, the same on every person's page (CLI-INV-89; amends 46, 77)

- **One function decides the person's next step:** `nextStep(change, commits, promises, viewer)` in
  `cli`. Its inputs are the change, its claiming commits with their `check` states, its promises from
  `computePromises`, and the viewer. It returns the person's words, a link, and the exact command when
  there is one (CLI-INV-46). Now, Changes and the Audit room all call it.
- **The agent keeps its own list.** `/agent/next` (`agentNext`, workspaces.go:360) keeps returning a
  list, with one step per commit and per promise, in exactly today's words. It reads the same states
  (the `check` lines and `computePromises`), so person and agent agree on the facts. CLI-INV-48 is not
  amended here. The NEEDS_WORK steps of both change only with the fix-forward rule, in its own spec.
- The **viewer** matters as CLI-INV-77 describes: whether the local key may review (not the author,
  an agent named on it, its signer or an owner) and whether it has reviewed any of the period's changes.
  Today `changeAction` passes no owners to `eligible` (change.go:182), so the Changes page offers
  "Review this" to a spec owner. `nextStep` passes `draftOwners`.

| State (from the inputs above) | Person's next step |
|---|---|
| No commit claims the change yet | "Start the task" + `proofbound task start <name>` |
| A commit UNBOUND | 1b's words, with `proofbound sync git` |
| A commit NO REVIEW, viewer may review | "Review it" → Review bench, this commit |
| A commit NO REVIEW, viewer may not | "Waiting for a reviewer who didn't write it or own the spec" |
| A commit BLOCKED by NEEDS_WORK | Today: 1b's cause, then "fix it in a new commit". The fix-forward spec sets how that new commit's review covers this one (VD-needs-work-fix-forward-kkb4sf). |
| A commit BLOCKED, review incomplete or status unreadable | 1b's words |
| A promise NOT KEPT | "Author: fix the code so <promise> is kept" + `proofbound task start <name>` |
| A promise unclear | "Spec owner: reword the promise, then ask for a re-review" → Promise map |
| A promise changed after proof | "The promise's words changed after its review: a reviewer reviews it again" → Review bench |
| Code without a spec in the period | "Claim a spec or record a waiver" + `proofbound task start <name>` / `proofbound waiver sign …` |
| All PASS, the period not WARRANTED | "Passed. The release waits on: <the period's blockers>" |
| All PASS, period WARRANTED, not issued, viewer may issue | "Issue the warranty" → Audit room |
| Warranted | none |

  Rows are checked in this order; the first that applies is the next step. The warranty stays per
  period (CLI-INV-77, change.go:150-200).
- **Test:**
  - a table test over every row and three viewers: a reviewer, the author, and a spec owner;
  - Now never offers `proofbound check` as an item's action;
  - neutral control: `/agent/next`'s output is byte-identical to today's for every fixture in
    `TestAgentNext` (workspaces_test.go:160).

### 1e. An auditor can take the evidence away (CLI-INV-90)

The JSON transcript download and countersigning stay as they are. Added:

- **Print:** a print stylesheet for the Audit room, and a **Print** button. It expands every section,
  hides the navigation and buttons, and puts the period, range, computed time and HEAD in the header.
- **CSV:** two files, with fixed columns.
  - `controls.csv`: `control, question, state, count, basis, command`.
  - `exceptions.csv`: `exception_id, kind, control, commit, change, subject, cause, outcome, outcome_by`
    (subject and cause are separate cells, not today's quoted text).
  - Every cell starting with `=`, `+`, `-`, `@`, tab or carriage return is prefixed with `'`.
- **Evidence pack:** `proofbound-evidence-<base12>-<head12>.zip`. This is the auditor's working copy
  of the records behind the audit. It is different from the buyer-facing signed `warranty bundle`
  (CLI-INV-28..30), which it includes when one is issued.
  - **Contents:** the transcript, both CSVs, and the records **at the range's head** that the audit read
    for this period's commits (the "records at the range's head" rule of CLI-INV-73). Each entry
    must match one of these **exact patterns**, where `<c12>` is a period commit's 12-hex prefix:
    - `docs/verification/verdicts/(OV|RR)-<c12>-<n>.md` and its `.md.sig`;
    - `docs/verification/verdicts/(AREA|TESTS|PROV|AGENT)-<c12>.json` (these carry their signature
      inside the record: acts.go:160, area.go:488);
    - `gates/ready-<c12>.yaml`;
    - `.proofbound/outcomes/<kind>-<c12>.json` and `.proofbound/attestations/<base12>-<head12>.json`
      for this range;
    - `.proofbound/waivers/<id>.json` for waivers that cover a period commit;
    - `.proofbound/keys/<name>.pub`, with `<name>` matching `keyNameFileRE`;
    - the issued `docs/warranties/<head12>/` folder's files, if any.
  - **How entries are made:** each one is `git show <range head>:<path>` for a path matching a pattern
    above. Anything else is refused, including any other file under `.proofbound/keys/` (a private key
    committed by mistake is never exported), a path with `..`, and a leading `/`. Never included: a
    private key, `.proofbound/db`, `.proofbound/ui.json`, or any worktree file. The file is named
    after the range's head; under `asof` that is the as-of commit.
  - **`README.txt`:** what each file is, and how to check it: "clone the repository at `<head>`, run
    `proofbound check <base>`; for an issued warranty, `proofbound warranty verify <file> --repo
    <clone> --trust-key <fingerprint>`". No command checks a loose `.sig`, so none is claimed.
  - **Deterministic:** names sorted, and every entry's modified time is the range head's committer time.
- **Tests:**
  - the CSVs round-trip through `encoding/csv`, and a fixture subject starting with `=` is escaped;
  - the zip's name list equals the expected list;
  - each entry is byte-identical to `git show <range head>:<path>`;
  - every entry's modified time equals the range head's committer time;
  - absent: a planted `.proofbound/ui.json`, a key file in the worktree, a **committed**
    `.proofbound/keys/signing-key` (not a `.pub`), and a record of a commit outside the period.

### 1f. A reviewed commit can be opened (CLI-INV-91; amends 47)

- `/review?commit=<sha>` for a claiming commit of the period that already has a review shows it
  **read-only**, built from the records committed **at HEAD** (`OV-`, `RR-`, `AREA-`, `TESTS-`, `AGENT-`),
  never from a local draft. It shows:
  - each promise with its outcome and finding;
  - each out-of-area and uncaught line, with the decision and reason;
  - who sealed it, and whether each signature verifies;
  - the code, with those lines marked.
- The bench gets a **Reviewed** list: every reviewed claiming commit of the period, passed or needs
  work, each linking to its view. The current needs-work list is folded into it.
- No save, seal, test run or agent action is offered there. Today the GET answers 404 for any commit
  not waiting for review (workspaces_http.go:236), and 1f changes that for reviewed commits. The POST
  endpoints still refuse any commit not waiting for review (workspaces_http.go:476, unchanged).
- **Test:**
  - the view renders every decision in the fixture's sealed review;
  - a local `draft.json` with different decisions is ignored;
  - the POST endpoints still refuse that commit;
  - a passed review appears in the Reviewed list.

### 1g. Read-only mode says what you can do (CLI-INV-92)

- One box at the top of each page replaces the repeated instruction: **"You're viewing as <git user>,
  read-only. You can read everything, and download the transcript, the CSVs and the evidence pack."**
  It then gives the remedy for the actual reason, taken from `localActor`'s problem (acts.go:120-145),
  each command with a Copy button:

| Why read-only | Remedy shown |
|---|---|
| No signing key location | The error, and "set `PROOFBOUND_KEY` to a key file outside any repository" |
| No signing key on this machine | `proofbound keys init --name <you>`, **then commit the `.pub` it writes** |
| Key not declared in this repository | If `.proofbound/keys/<name>.pub` holds this key but isn't committed: "commit `<that file>`". Otherwise `proofbound keys init --name <you>` (it declares this machine's existing key, CLI-INV-85), then commit the `.pub`. |
| Key declared under more than one name | "Keep one: remove the other `.pub` files that hold key `<fingerprint>`", naming them |

- Disabled buttons get a tooltip saying why.
- **Test:** one fixture per reason. Each shows the box once per page with that reason's remedy, and no
  enabled action button.

### 1h. Layout holds at laptop widths (CLI-INV-93)

- Wide tables scroll inside their card, with a sticky first column. No page scrolls sideways at 1000
  or 1400 px.
- **Time rail:** each point shows its date *and* what happened ("spec written", "agent change",
  "review signed: needs work"), from the commit's class and records.
- **Filters:** Now's commit list and the Audit room's exceptions get a text filter and a state filter
  (client side, in `app.js`). They're shown only when there are more than 10 rows.
- **Test:**
  - a Go test asserts every table with more than 5 columns sits in the scroll container;
  - a Go test asserts each time-rail point carries its event words;
  - the 1000 px and 1400 px screenshots are recorded in the journal (manual, as on 2026-11-27, and
    not counted as a test).

### 1i. The page notices new work (CLI-INV-94)

- `GET /state` returns `{head, records}` **without opening the store or syncing**:
  - `head` is git's HEAD;
  - `records` is a hash of the sorted paths and blob ids of HEAD's review, outcome and attestation
    records (`git ls-tree`).
  Agent sessions don't move it, so agent work alone never raises the banner.
- It sits behind the same checks as every GET: the loopback Host, and the person's cookie or the agent
  bearer token (CLI-INV-48).
- Each page except the Review bench polls it every 10 s. In bundle mode (`ui --bundle`) nothing polls
  and `/state` is not served (ui.go:505-516). When either value moves, a banner says **"New
  commits or reviews since this page loaded — Reload"**. The page never reloads by itself.
- **Test:** `/state` changes after a commit lands in the fixture, and is unchanged when a file only
  changes in the worktree. It refuses a request with no cookie or bearer, a wrong token, and a
  non-loopback Host. It never takes the request lock (a concurrent `acquire` holder doesn't block it).

## 2. What this is not

- No new control, no change to what passes or blocks (C1–C12 and the gate are untouched). The
  fix-forward rule that does change it has its own spec.
- No hosted UI, accounts or sharing. It stays local, loopback-only.
- No new signing path: the evidence pack copies committed records and signs nothing.
- No change to the agent reviewer or its requirement (`DEF-UI-AGENT-REQ-ROUND6-001` stays dormant).
- No visual redesign beyond 1h.

## 3. Build order

1. **1c and 1b:** the cause function, which 1c's labels and 1d's words use.
2. **1f:** the destination for 1a's line links.
3. **1a:** the link helper and the crawler.
4. **1d:** after the fix-forward rule is built, since its NEEDS_WORK words depend on it.
5. **1e, 1g, 1h, 1i:** independent of each other.

Before the code review: `make check` green, and a headless-Chrome pass at 1000 and 1400 px. Folded into
v0.3.2.

## 4. Tests (summary)

The crawler (1a) and the cause fixtures (1b) are new shared helpers in `ui_test.go`; every other test
is listed in its section.

**Mutation calibration for the code review:**
- **Positive controls (must fail):** deleting the CSV `'` prefix fails 1e; a link built without the
  helper fails 1a; mapping NEEDS_WORK to "Not reviewed yet" fails 1c; a `time.Now()` zip time fails 1e.
- **Neutral controls (must survive):** rewording the gate's reason text; reordering the controls table's
  rows.

## 5. Risks

- **The evidence pack** is a new way for data to leave the machine. It holds only committed records
  (already in any clone) and the transcript (already downloadable). The test pins the list and refuses
  everything else.
- **`nextStep` replaces three existing places' logic.** The neutral control on `/agent/next` keeps the
  agent contract byte-identical where it is already defined.

## 6. Decisions (defaults taken; the owner may change them)

- **D1, the intent chain.** One change intent `CI-ui-functional-*` under `BR-audit-room-ui-r7t3w1`,
  with one new obligation: "Each page of the local UI links every commit, exception and promise to where
  it is explained or acted on, states why a blocked change is blocked from the records the check and the
  audit trust, and names one next step per change." One requirement-review round (Law 11). If it comes
  back AMBIGUOUS, the reviewer's wording is taken, as with O-9A.
- **D2, refresh is a banner, never an automatic reload** (1i).
- **D3, the evidence pack copies committed records, never signs** (1e).
- **D4, filters only over 10 rows** (1h).
- **D5, recovering from NEEDS_WORK:** decided by the owner (VD-needs-work-fix-forward-kkb4sf).

## 7. Review and amendments (owner-visible)

**Round 1 (non-author, 2026-11-29): NEEDS_WORK, 2 HIGH, 7 MED, 4 LOW.** Fixed in draft 2:

| Finding | Severity | Fix in draft 2 |
|---|---|---|
| F1 | HIGH | The gate never knew most causes. 1b now uses one `cli` function over the check state, verdict, area and tests records; the gates amendment is dropped; the missing causes are added; self-review is out. |
| F2 | HIGH | NEEDS_WORK led nowhere: a new commit never unblocks. The owner decided fix-forward by a whole-change review (VD-needs-work-fix-forward-kkb4sf). 1d follows it and is built after it. |
| F3 | MED | 1d changed rows 46, 48 and 77 while claiming none relaxed. The amendments are named, it is one `(state, viewer)` function with the agent's existing words, and the state table is complete. |
| F4 | MED | Labels for every C1 state; the C8 label is not reused. |
| F5 | MED | Links keep `base` through one helper; the crawler uses a non-default base and checks fragments; external links are listed. |
| F6 | MED | 1f amends CLI-INV-47, reads committed records at HEAD only, and adds the Reviewed list. |
| F7 | MED | The pack's scope is "records at HEAD for the period"; the file list is complete; the README names only commands that exist; its relation to `warranty bundle` is stated; the prefix allowlist is pinned. |
| F8 | MED | The zip test asserts modified times equal HEAD's committer time, and sorted names. |
| F9 | MED | `/state` uses git only (no store, no sync, no lock), agent sessions don't move it, the auth claim is corrected, and the test is a Go test. |

**LOWs:** F10 (CSV columns), F11 (neutral controls) and F12 (two evidence rows were partly wrong) are
fixed, because they corrected facts or made a test able to fail. F13 (the estimate) is moot: the build
plan no longer carries one (owner: judge on merit, not timeline).

**Round 2 (non-author, 2026-11-29): NEEDS_WORK, no HIGH, 4 MED, 6 LOW.** Round 1 status: F2, F4, F6,
F8, F9, F10 and F13 fixed. F1, F5, F7, F11 and F12 were partly fixed and F3 was not; all are completed
by the round-2 fixes below. Fixed in draft 3:

| Finding | Severity | Fix in draft 3 |
|---|---|---|
| N1 | MED | 1d no longer gives the agent new words. `agentNext` keeps today's list and words (CLI-INV-48 not amended; neutral control on `TestAgentNext`); `nextStep` serves people only, with its real inputs, NOT KEPT and every BLOCKED cause, and an order. NEEDS_WORK steps change only in the fix-forward spec. |
| N2 | MED | `asof` is carried only between `/audit` views; other links say "(shown as of now)"; the crawler also runs from an `asof` view. |
| N3 | MED | The pack uses exact patterns, not prefixes (keys: `<name>.pub` matching `keyNameFileRE` only), and the JSON records' signatures are inside them; a committed non-`.pub` key file is tested absent. |
| N4 | MED | The read-only box gives the remedy for each of `localActor`'s four problems, including "commit the `.pub`", with one fixture each. |
| N5 | LOW | Fixed: `nextStep` passes `draftOwners`, and a spec-owner viewer is in the test. |
| N6 | LOW | Fixed: the crawler exempts `/static/` and same-page fragments; change.html gets commit ids. |
| N7 | LOW | Fixed: the pack uses the range's head throughout, and its name follows it. |
| N8 | LOW | Fixed: no polling, and no `/state`, in bundle mode. |
| N9 | LOW | Fixed: the UNBOUND wording says "did not bind" and gives `proofbound sync git`. |
| N10 | LOW | Fixed: review incomplete and status unreadable now have sources (`computePromises`, `reviewStatus`) and fixtures, so the neutral control can hold. |

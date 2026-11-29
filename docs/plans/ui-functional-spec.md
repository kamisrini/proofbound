# Spec: the local UI does the job, not only shows the record

**Status:** draft 2, 2026-11-29, not built. Owner asked (2026-11-29): "we need to improve proofbound's
internal UIs to be more functional, like audit rooms etc.", then put it in the v0.3.2 launch scope
(launch 2026-12-06), judged on merit rather than the timeline. Draft 1 was reviewed once by a
non-author (§7: NEEDS_WORK, 2 HIGH, 7 MED, 4 LOW). Draft 2 fixes every HIGH and MED, and the LOWs that
corrected facts. This is the last review round under the Law 11 budget.
**Depends on:** the fix-forward rule (VD-needs-work-fix-forward-kkb4sf, its own spec), which sets what
"the author fixes it" means. 1d's next step for a NEEDS_WORK change follows that rule.
**Implements (proposed, §6 D1):** one change intent under `BR-audit-room-ui-r7t3w1`, one new obligation.
**Contract rows:** new CLI-INV-86..CLI-INV-94 (one per item 1a–1i). Amended: CLI-INV-46 (Now's
items), CLI-INV-47 (the bench opens a reviewed commit, read-only), CLI-INV-48 (the agent's next step
comes from the shared function, same words) and CLI-INV-77 (the Changes page's next action). All are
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
| Changes | The note says "The author fixes it in a new commit." (change.go:157), but the action is "**none**" | The note isn't actionable, and under today's rule it is also untrue: a new commit does not unblock (VD-needs-work-fix-forward-kkb4sf). |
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

- **One helper builds every internal link**, and it carries the page's period (`base`, and `asof` when
  the time rail is set). The target page then shows the same period, and its anchors exist.
- **Commit ids** everywhere: a claiming commit links to its change (`/change?claim=<name>&base=…#c-<sha>`).
  Any other commit links to its row on Now (`/now?base=…#c-<sha>`), which gets row ids.
- **Exceptions** (Audit room): **Open the change**, and for area and tests exceptions, **Show the
  line**, which opens the reviewed-commit view (1f) at that line using the existing anchors (CLI-INV-76).
- **Promises** (Promise map): each claiming commit links to its change; each promise links to its
  review (1f) when it has one.
- **Now, "Needs a person"**: each item's button goes to the page where you act (1d).
- **Rules:** an internal link is a path on this server built by the helper. It carries `base` and
  never the token (`k`). The only external links are the listed documentation URLs (today:
  `frameworkDocURL`, frameworks.go:140), each `https://github.com/kamisrini/proofbound/…`.
- **Test:** a crawler starts the UI on a fixture with one change in each state and a **non-default
  base**. It follows every `href` on every page and fails on:
  - a non-200 response;
  - a link containing `k=`;
  - an internal link without `base`;
  - a `#fragment` whose `id` is not on the target page;
  - an external link not on the list.

### 1b. A blocked change says why, in plain words (CLI-INV-87)

- **Where:** the Changes page and the Audit room's C1 exception show **"Why it's blocked"**, one line
  per cause.
- **One function decides the causes:** `changeCauses` in `cli`. It reads the same inputs `check` and
  the audit already use, never the gate's text:
  - the commit's `check` line state (check.go:380-416);
  - the verdict status (`reviewStatus`, track.go:64) and its per-promise outcomes;
  - the area record (`readAreaRecord`);
  - the tests record.

| Cause | Plain words (example) |
|---|---|
| No review yet (NO REVIEW) | "Not reviewed yet: someone who didn't write it reviews it in the Review bench." |
| Not bound (UNBOUND, seen) | "The claim names a spec that isn't committed: commit `specs/003-totals-row/` first." |
| Not in the record (UNBOUND, unseen) | "Not in the record yet: it appears after the next sync (reload this page)." |
| A promise not kept | "Promise O-FR-001 not kept: <the reviewer's finding>." |
| Out-of-area line rejected | "Changed outside its spec's area: `src/pricing.sh` line 3, rejected by demo-reviewer (no reason given)." |
| Uncaught part rejected | "No test catches `src/pricing.sh` line 3, rejected by demo-reviewer." |
| Tests baseline did not pass / unreliable / whole change not caught | Said in those words, with the test command (tests.go:501-526). |
| Review status unreadable | "The review record's status can't be read: re-seal the review." |
| NEEDS_WORK with none of the above | "The reviewer recorded NEEDS_WORK without marking a promise or line: open the review." |

- Each line-level cause shows its code excerpt (the bench's read-only diff rendering) and a **Show
  the line** link. The raw gate reason stays under **Details**, and in the JSON.
- Self-review is **not** a block cause. It is C8's own exception, with its own label.
- **Test:** one fixture per cause. Each page names exactly that cause, and only it. A neutral control:
  changing the gate's reason text changes no cause.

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

### 1d. One next step per change, the same everywhere (CLI-INV-89; amends 46, 48, 77)

- **One function decides it:** `nextStep(state, viewer)` returns the person's words, a link, the exact
  command when there is one (CLI-INV-46), and the agent's step in CLI-INV-48's existing vocabulary.
  Now, Changes, the Audit room and `/agent/next` all call it, so person and agent read one truth.
- The **viewer** matters as CLI-INV-77 says today: whether the local key may review (not the author,
  an agent named on it, its signer or an owner), and whether it has reviewed any of the period's changes.

| State | Person's next step | Agent step (CLI-INV-48) |
|---|---|---|
| NO REVIEW, viewer may review | "Review it" → Review bench, this commit | `hand_off` |
| NO REVIEW, viewer may not | "Waiting for a reviewer who didn't write it" | `hand_off` |
| NEEDS_WORK | "Author: fix it in a new commit claiming this spec. The review of the whole change covers this one (VD-needs-work-fix-forward-kkb4sf)" + `proofbound task start <name>` | `fix_code`, then `hand_off_for_re_review` |
| Promise unclear | "Spec owner: reword the promise, then ask for a re-review" → Promise map | `stop_and_ask_spec_owner` |
| Changed after proof | "Spec owner: confirm the new words; the change needs a new review" → Promise map | `stop_and_ask_spec_owner` |
| UNBOUND | 1b's words, with the command | `commit_code` / `stop_and_ask_spec_owner` (unknown change) |
| Code without a spec | "Claim a spec or record a waiver" + `proofbound task start <name>` / `proofbound waiver sign …` | `start_task` |
| No commit yet | "Start the task" + `proofbound task start <name>` | `start_task` |
| PASS, period not WARRANTED | "Passed. The release waits on: <the period's blockers>" | `done` |
| PASS, period WARRANTED, not issued, viewer may issue | "Issue the warranty" → Audit room | `done` |
| Warranted | none | `done` |

- The warranty stays per period, as now (CLI-INV-77, change.go:150-200).
- **Test:** a table test over every state and both viewers. Now never offers `proofbound check` as an
  item's action. `/agent/next`'s step words are byte-identical to today's for every state today's
  tests cover (neutral control).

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
  - **Contents:** the transcript, both CSVs, and the records **at HEAD** that the audit read for this
    period's commits (the same "records at the range's head" rule as CLI-INV-73):
    - `docs/verification/verdicts/{OV,RR,AREA,TESTS,PROV,AGENT}-<commit>…` with their `.sig` files;
    - `gates/ready-<commit12>.yaml`;
    - `.proofbound/outcomes/*.json` and `.proofbound/attestations/*.json` for this period;
    - `.proofbound/waivers/*.json` that cover the period's commits;
    - `.proofbound/keys/*.pub`;
    - the issued `docs/warranties/<head12>/` folder, if any.
  - **How entries are made:** each one is `git show HEAD:<path>` for a path under one of those
    prefixes. A path with `..`, a leading `/`, or outside those prefixes is refused. Never included:
    a private key, `.proofbound/db`, `.proofbound/ui.json`, or any worktree file.
  - **`README.txt`:** what each file is, and how to check it: "clone the repository at `<head>`, run
    `proofbound check <base>`; for an issued warranty, `proofbound warranty verify <file> --repo
    <clone> --trust-key <fingerprint>`". No command checks a loose `.sig`, so none is claimed.
  - **Deterministic:** names sorted, and every entry's modified time is HEAD's committer time.
- **Tests:**
  - the CSVs round-trip through `encoding/csv`, and a fixture subject starting with `=` is escaped;
  - the zip's name list equals the expected list;
  - each entry is byte-identical to `git show HEAD:<path>`;
  - every entry's modified time equals HEAD's committer time;
  - a planted `.proofbound/ui.json`, a key file in the worktree, and a record of a commit outside
    the period are absent.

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
- No save, seal, test run or agent action is offered there. The POST endpoints still refuse any commit
  not waiting for review (workspaces_http.go:226-235, unchanged).
- **Test:**
  - the view renders every decision in the fixture's sealed review;
  - a local `draft.json` with different decisions is ignored;
  - the POST endpoints still refuse that commit;
  - a passed review appears in the Reviewed list.

### 1g. Read-only mode says what you can do (CLI-INV-92)

- One box at the top of each page replaces the repeated instruction: **"You're viewing as <git user>,
  read-only. You can read everything, and download the transcript, the CSVs and the evidence pack. To
  record outcomes, review or issue a warranty, declare your key:"**, then `proofbound keys init --name
  <you>` with a Copy button. (On a machine that already has a key, the same command declares it,
  CLI-INV-85.)
- Disabled buttons get a tooltip saying why.
- **Test:** a read-only fixture shows the box once per page and no enabled action button.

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
- Each page except the Review bench polls it every 10 s. When either value moves, a banner says **"New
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

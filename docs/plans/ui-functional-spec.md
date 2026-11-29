# Spec: the local UI does the job, not only shows the record

**Status:** draft 1, 2026-11-29, not built. Owner asked (2026-11-29): "we need to improve proofbound's
internal UIs to be more functional, like audit rooms etc.", put it at the top of the launch list, then
"dont make UI change now, first lets compile a list", then put the whole list in scope for v0.3.2
(launch 2026-12-06). **Waiting for the owner's OK before any code.**
**Implements (proposed, §6 D1):** one change intent under `BR-audit-room-ui-r7t3w1`, one new obligation.
**Contract rows (planned):** CLI-INV-85..CLI-INV-93, one per section 1a–1i, written into
`kernel/internal/cli/SPEC.md` with the code. Existing rows CLI-INV-30, 65, 67, 73, 75–78 keep their
meaning; none is relaxed.
**Review budget (Law 11):** this spec gets at most 2 non-author rounds, the code gets 1.

## 0. The gap, in one line

The UI shows the whole record, but a person can't follow it: nothing links to where things are
explained or done, a blocked change never says what blocked it, and the next step is often "none".

**Evidence** (2026-11-29, `proofbound ui --base main` on the local demo's `totals-row` branch: an
agent's change that keeps both promises but edits `src/pricing.sh` outside its area, which the reviewer
rejected and no test catches):

| Page | What a person sees | Why it fails them |
|---|---|---|
| Audit room | Exception "**Unreviewed change** · control C1 · commit 0e811c2cce79" | It *was* reviewed (NEEDS_WORK). The label comes from `kindLabel("gate")`, which has one word for every gate failure. |
| Audit room, Changes, Now | "BLOCKED: the reviewer recorded NEEDS_WORK (OV-0e811c2cce79-1); 2 of 2 obligations verified SATISFIED; 2 of 2 requirement reviews VERIFIABLE" | The real cause, the rejected line in `AREA-0e811c2cce79.json`, never appears next to the block. The verdict itself has `findings: []`. |
| Promise map | Both `003-totals-row` promises **PROVEN** | The change is BLOCKED. Both are true, and nothing says so. |
| Changes | "Your next step: **none**" for the blocked change | The author has a next step: fix it in a new commit. |
| Now | The action for the blocked commit is `proofbound check 31f8a76adfb2` | Running it only repeats the verdict. |
| Audit room, Now, Review bench, Promise map | Commit ids, exceptions and promises are plain text | The only cross-page link is Changes → one change. You can't go from an exception to its code. |
| Review bench | The reviewed change is listed under "Reviewed: needs work" | It can't be opened, so nobody can see what was decided, by whom, on which line. |
| Audit room (read-only) | The same long `keys init` instruction three times; every action greyed out | It doesn't say what a read-only person *can* do. |
| Audit room at 1400 px | "Review outcomes by agent" cut off at the right ("HUN…") | — |
| Audit room | Time rail: three dots all labelled "2026-11-25" | It doesn't say what happened at each point. |
| Audit room | Exports: the JSON transcript only (and countersign) | An auditor can't print it or take a spreadsheet away. |
| All | Nothing changes until you reload | A review sealed in another tab isn't shown. |

## 1. What changes

Each item says what a person sees, where its data comes from (all of it is recorded today; nothing
new is collected), and the test that proves it.

### 1a. Everything links to where it is explained or done (CLI-INV-85)

- **Commit ids** everywhere: a claiming commit links to its change (`/change?claim=<name>#c-<sha>`);
  any other commit links to its row on Now (`/now#c-<sha>`), which gets row anchors.
- **Exceptions** (Audit room): **Open the change**, and for area and tests exceptions, **Show the
  line**, which opens the review view (1f) at that line using the existing anchors (CLI-INV-76).
- **Promises** (Promise map): each claiming commit links to its change; each promise links to its
  review (1f) when it has one.
- **Now, "Needs a person"**: each item's button goes to the page where you act (1d), not to a command.
- **Rule:** a link is a loopback path on this server, never carries the token (`k`), and resolves.
- **Test:** a crawler test starts the UI on a fixture with one change in each state, follows every
  `href` on every page, and fails on any non-200 or any link containing `k=`.

### 1b. A blocked change says why, in plain words (CLI-INV-86)

- The Changes page and the Audit room exception show **"Why it's blocked"**: one line per cause, read
  from the signed records the gate already trusts:
  - the review's per-promise outcomes (`OV-*`): "Promise O-FR-001 not kept: <the reviewer's finding>";
  - rejected out-of-area lines (`AREA-*`): "Changed outside its spec's area: src/pricing.sh line 3,
    rejected by demo-reviewer" plus the reviewer's reason, or "no reason given";
  - rejected uncaught parts (`TESTS-*`): "No test catches src/pricing.sh line 3 (rejected)";
  - no review yet, or a review by the author or owner: said in those words.
- Each cause shows its code excerpt (the bench's read-only diff rendering) and a **Show the line** link.
- The raw gate reason stays available under **Details**, and in the JSON.
- **Rule:** the causes come from the same records and checks the gate uses (the C1, C10 and C11
  evaluations), never from parsing the gate's text. Today the gate returns only a state and a text
  reason (`kernel/internal/gates/gates.go:370` builds "the reviewer recorded NEEDS_WORK (…); …"), so
  the build adds a reason code to that evaluation; the text stays byte-identical.
- **Test:** fixtures for each cause (promise not kept, area rejected, tests rejected, no review,
  self-review); each page names exactly that cause; a changed reason string doesn't break it.

### 1c. Labels say what happened (CLI-INV-87)

- The gate exception's title follows the cause: **Not reviewed yet** / **Review asked for changes** /
  **Reviewed by its own author or owner** / **Review incomplete**. "Unreviewed change" is used only
  when there is no review.
- **Promise map:** a promise PROVEN whose claiming commit is BLOCKED gets the note "Kept, but the
  change is blocked: <1b's first cause>", linked to the change.
- **Test:** a table test over every gate cause and its label; the promise-map fixture shows the note.

### 1d. One next step per change, the same everywhere (CLI-INV-88)

- One function decides a change's next step, and Now, Changes, the Audit room and `/agent/next` all
  use it. Today's agent endpoint already returns next steps; the person's pages adopt the same source.

| Where the change stands | Next step (person) | Link |
|---|---|---|
| Waiting for review | "Review it" (anyone but the author or owner) | Review bench, this commit |
| Review asked for changes | "Author: fix it in a new commit; it goes back to review" + `proofbound task start <name>` | the change's "Why it's blocked" |
| Promise wording unclear | "Spec owner: reword the promise, then ask for a re-review" | Promise map |
| Passed, no warranty | "Issue the warranty" | Audit room, Issue the warranty |
| Warranted | none | — |

- Commands appear with a **Copy** button.
- **Test:** a table test over each state; the Now page never offers `proofbound check` as the action.

### 1e. An auditor can take the evidence away (CLI-INV-89)

The JSON transcript download and countersigning stay as they are. Added:

- **Print:** a print stylesheet for the Audit room (and a **Print** button). It expands every section,
  hides the navigation and buttons, and puts the period, range, computed time and HEAD in the header.
- **CSV:** `controls.csv` and `exceptions.csv` for the period. Every cell that starts with `=`, `+`,
  `-`, `@`, tab or carriage return is prefixed with `'` (spreadsheet formula injection).
- **Evidence pack:** `proofbound-evidence-<base>-<head>.zip` with the transcript, both CSVs, every
  review record committed in the period *exactly as in git* (`OV-*`, `RR-*`, `AREA-*`, `TESTS-*`,
  `PROV-*`, with their `.sig` files), the declared public keys, and a `README.txt` naming how to check
  each signature with `proofbound`. Nothing is signed by this server; no private key, local database or
  `.proofbound/ui.json` is ever included.
- **Test:** the CSVs round-trip through a CSV reader and escape a fixture subject starting with `=`; the
  zip lists exactly the expected paths, each byte-identical to `git show <head>:<path>`, and two
  downloads at the same HEAD are byte-identical.

### 1f. A sealed review can be opened (CLI-INV-90)

- `/review?commit=<sha>` for a commit that already has a review shows it **read-only**: each promise
  with its outcome and finding, each out-of-area and uncaught line with the decision and reason, who
  sealed it, whether each signature verifies, and the code with those lines marked.
- It is reached from Review bench's "Reviewed" lists, the change page and 1a's links.
- No save, seal or agent action is offered on this view, and the endpoints refuse a commit that
  already has a review (as today).
- **Test:** the view renders every decision in the fixture's sealed review; the POST endpoints still
  refuse that commit.

### 1g. Read-only mode says what you can do (CLI-INV-91)

- One box at the top of each page, replacing the repeated instruction: **"You're viewing as <git
  user>, read-only. You can read everything, download the transcript and the evidence pack. To record
  outcomes, review or issue a warranty, declare your key:"** + the command with a Copy button, and
  "already have a key from another project? copy its `.pub`" (quick-start item 3).
- Disabled buttons get a tooltip saying why.
- **Test:** a read-only fixture shows the box once per page and no enabled action button.

### 1h. Layout holds at laptop widths (CLI-INV-92)

- Wide tables scroll inside their card, with a sticky first column. No page scrolls sideways at 1000
  or 1400 px.
- **Time rail:** each point shows its date *and* what happened ("spec written", "agent change",
  "review signed: needs work"), taken from the commit's class and records.
- **Filters:** Now's commit list and the Audit room's exceptions get a text filter and a state filter
  (client side, in `app.js`). They're shown only when there are more than 10 rows.
- **Test:** headless-Chrome screenshots at 1000 and 1400 px (recorded in the journal, as for the bench
  in 2026-11-27); a Go test asserts every wide table sits in the scroll container.

### 1i. The page notices new work (CLI-INV-93)

- Each page (except the Review bench while a draft is open) polls a tiny `GET /state` every 10 s. It's
  behind the same cookie and loopback checks, and returns `{head, ledger_seq}` only.
- When either moves, a banner says **"New commits or reviews since this page loaded — Reload"**. The
  page never reloads by itself, so nobody loses their place or a half-written outcome.
- **Test:** `/state` refuses without the cookie and from a non-loopback Host; the banner appears in a
  browser check after a commit lands.

## 2. What this is not

- No new control, no change to what passes or blocks (C1–C12 and the gate are untouched).
- No hosted UI, accounts or sharing. It stays local, loopback-only.
- No new signing path: the evidence pack copies records; it signs nothing.
- No change to the agent reviewer or its requirement (`DEF-UI-AGENT-REQ-ROUND6-001` stays dormant).
- No visual redesign beyond 1h.

## 3. Build order and effort

| Day | Items | Why this order |
|---|---|---|
| Tue 12-01 | 1a, 1c, 1f | Links need the review view (1f) as a destination; labels are small. |
| Wed 12-02 | 1b, 1d | Both read the same causes; 1d reuses 1b's cause for "Review asked for changes". |
| Thu 12-03 | 1e, 1g | Independent of the rest. |
| Fri 12-04 | 1h, 1i; one non-author code review; fixes | — |

About four days, plus the review. `make check` green and a headless-Chrome pass at 1000 and 1400 px
before the code review. The result is folded into v0.3.2 (owner, 2026-11-29).

## 4. Tests (summary)

The crawler (1a) and the cause fixtures (1b) are new shared test helpers in `ui_test.go`. Every other
test is listed in its section. Mutation calibration for the code review: deleting the `'` CSV prefix
must fail 1e's test, and a link carrying `k=` must fail 1a's.

## 5. Risks

- **The gate's reason exists only as text (checked 2026-11-29).** 1b adds a reason code to the gate
  evaluation in `kernel/internal/gates`, a kernel package with its own SPEC, so its SPEC gets the
  amendment first (Law 6). The code review must check that `proofbound check` output is byte-identical.
- **The evidence pack** is a new way for data to leave the machine. It holds only what is already
  committed to git plus the transcript, which is already downloadable. The test pins the file list.
- **Four days is the whole of Tuesday to Friday.** If it runs over, 1i and 1h's filters are the first
  to move after launch (the owner's call).

## 6. Decisions (defaults taken; the owner may change them)

- **D1, the intent chain.** One change intent `CI-ui-functional-*` under `BR-audit-room-ui-r7t3w1`,
  with one new obligation: "Each page of the local UI links every commit, exception and promise to where
  it is explained or acted on, states why a blocked change is blocked from the signed records the gate
  trusts, and names one next step per change." One requirement-review round (Law 11). If it comes back
  AMBIGUOUS, the reviewer's wording is taken, as with O-9A.
- **D2, refresh is a banner, never an automatic reload** (1i).
- **D3, the evidence pack copies git, never signs** (1e).
- **D4, filters only over 10 rows** (1h).

## 7. Review and amendments (owner-visible)

(empty: not yet reviewed)

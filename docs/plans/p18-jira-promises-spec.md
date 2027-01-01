# Spec: promises from Jira (P18)

**Status:** draft 3, 2027-01-01. Draft 2 had its first independent review
(`docs/verification/verdicts/p18-spec-round1-eb24e9e.md`: 2 HIGH, 10 MED, 8 LOW); this draft answers every HIGH
and MED. The second round found it ACCEPTABLE (`docs/verification/verdicts/p18-spec-round2-ca3f592.md`: 11 LOW,
`DEF-P18-SPEC-LOW-001`, to be read before building). Approved for code by the owner,
2027-01-01.
Decision: `VD-p18-jira-promises-2026-12-30`. Intent: `CI-jira-promises-build-4c7p73` (implements
`BR-jira-promises-x3vb49` O-2, O-3, O-4). Contract rows are numbered when the draft is settled.

**Builds on:** the promise formats ([promises.md](../promises.md)), the sdd profile and its owners
(`kernel/internal/connector/intent/sdd`), tasks (`task.go`), and the agent reviewer's way of running a
model with no tools (CLI-INV-80, [agent-reviewer-spec.md](agent-reviewer-spec.md)).

## 0. The problem and the boundary

A team that writes its requirements in Jira cannot get a warranty without writing them again as a spec.
This adds one step in front of today's flow: a story becomes promises a person agreed to, in git, before
the code. From there nothing changes.

**What it is not:**
- Not a Jira replacement, board or sync. It reads one story when asked.
- Not a judge of the ticket. It points at vague criteria; a person decides what was meant.
- Not evidence. What a ticket says today never changes a verdict; only the committed promises count.

## 1. How Jira maps

| Jira | Proofbound | Rule |
|---|---|---|
| Story, Task or other base-level issue (hierarchy level 0) | one change, named by its key in lower case (`shop-123`) | one import, one folder |
| Acceptance criteria | the promises | §3 |
| Epic, or any level above 0 | a group | §6; importing one is refused, with its stories listed |
| Sub-task (negative level) | not read | the refusal names its parent story |
| Bug | a change like a story, which may name the promise it broke | §6 |

The level comes from the issue type's hierarchy level, never from its name: companies rename types, and a
"Feature" level exists only in some.

## 2. The commands

```text
proofbound init jira --site <name>.atlassian.net [--owner <name>]
proofbound ticket import <KEY> [--no-ai] [--breaks <change>/<promise>]
proofbound ticket confirm <KEY>
proofbound ticket diff [<KEY>]
proofbound ticket report <EPIC-KEY>
proofbound ticket cover <EPIC-KEY> <number> <change>/<promise>
```

- **`init jira`** writes `.proofbound/jira.json` (the site, where criteria are, and `suggest`). With no sdd
  profile it also does what `init speckit` does; an existing profile is left as it is. In every case it adds
  the `.gitignore` lines this feature needs: `.proofbound/drafts/` ignored, `.proofbound/jira.json` and
  `.proofbound/tickets/` shared.
- **`ticket import`** reads the story, asks its questions in the terminal and keeps the answers in a draft
  under `.proofbound/drafts/`. It first asks git whether that path is ignored and refuses if not, naming the
  line to add. It writes nothing in the specs folder.
- **`ticket confirm`** writes the spec files (§4) and prints the `git add` and `git commit` to run.
- **`ticket diff`** compares the ticket now with what was imported (§5).
- **`ticket report`** and **`ticket cover`** are about epics (§6).

`task start shop-123` then works as for any change.

## 3. From criteria to promises

**Where criteria are read.** `jira.json` names, in order, the places to look: a field id, or a heading in
the description. With none configured: a heading "Acceptance criteria" in the description, letter case
ignored. If nothing is found, the import says so and offers the description's text; it never guesses.

**The criteria, without a model.** One item is: a top-level list item together with everything nested under
it, a Given/When/Then block, or a clause of a one-line value separated by semicolons. Text that is none of
these is shown as "not read as a criterion", never dropped. Three cases the code review added (2027-01-01):
- **Steps written as separate items** are joined only when each is one step and one of them is the Then.
- **A bold title** ("Out of scope") may end the criteria or only group them. The import can't tell, so a list
  under one is shown as not read, and the person can pick from it. A bold title that says "criteria" is read on.
- **Crossed-out words** were withdrawn: they are named as not read and are in no promise.

**One promise, one line.** The readers of both formats can cut a longer text short, so each item is written on
a single line: line breaks become spaces, and nested items are joined with "; ". Nothing else in the words
changes. Before it writes, `ticket confirm` reads the files back from memory with the same reader `sync` uses.
Unless that gives exactly the listed promises, same number, order and words, it refuses, names the item and
writes nothing. So a code fence, an odd marker or a future reader change stops the import instead of losing a
promise.

**The comments, with a model.** People change what was promised in comments and rarely update the criteria.
So the import asks a model which comments look like promises, and the person decides on each. This is its own
step, before any code exists; it is not the agent reviewer, and its answer is about words, not code.
- **Which command runs.** The one the project already chose in `.proofbound/agent-review.json`, by the same rule
  (CLI-INV-80) read at HEAD: the version a person last committed, an agent's version ignored and named, else
  `claude` with no tools. A project that chose a local model for its code gets that model for its tickets, and
  `enabled: false` turns this off too. The prompt and the answer's schema are this step's own. It runs in an
  empty directory, with no session, a cleaned environment, and that file's budget and time limit.
- **Ask first, every time.** The import shows the command word for word, which commit set it, that the
  criteria and comments will be sent to it, and the most it may cost, and waits for yes. `--no-ai`, or
  `"suggest": false` in `jira.json`, skips it. With no model available, it says so and goes on.
- **What is sent:** the criteria and each comment's id and text. Authors' names are not sent; names inside a
  comment are.
- **What comes back, per suggestion:** the comment's id, the exact words relied on, one proposed sentence,
  whether it is new or changes a criterion (and which), and a question when unsure.
- **What is refused:** an answer that is not the expected JSON, whole. A suggestion whose comment or criterion
  id is not on the ticket, or whose quoted words are not in that comment, is dropped with a line saying so.
- **What the person sees with each suggestion:** who wrote the comment, when, and the whole comment with the
  quoted words marked, so that a quote cut before its "not", or an outsider's remark, can be recognized.
- **What was not suggested.** The import then says how many comments gave no suggestion, and offers to show
  them. A ticket is untrusted text: a comment can make the model suggest something wrong, or leave a real
  change out. This list is the answer to the second, and it is only as good as the person who opens it.
- **A suggestion is never selected.** The model may also ask about a vague criterion ("fast: how fast?"). It
  may not answer it.

**The comments, without a model.** The import says how many comments there are, offers to show them, and asks
whether any changes a promise.

**Adding one by hand.** With or without a model, the person can add a promise at any point before confirming.
This is the way to record something agreed in a meeting or an e-mail.

**What needs an answer.** Only what came from comments (owner, 2027-01-01). The criteria were agreed when the
ticket was written, so each is a promise as worded, with nothing to click.

| Item | Needs an answer? |
|---|---|
| A criterion | No. It is listed, and can be reworded or dropped (with a reason) |
| A suggestion for a new promise | Yes: keep, reword, or not a promise |
| A suggestion that changes a criterion | Yes. Both wordings are shown one above the other: keep the criterion, replace it, or reword. The result is one promise, never two that overlap |
| A question about a vague criterion | No. It is shown, and blocks nothing; the reviewer can still mark the promise unclear |
| No criteria found in the ticket | Yes: the person writes or picks at least one |

**How an answer is given.** At a prompt, in a terminal. There is no flag that answers, and `import` and
`confirm` refuse when their input is not a terminal. The draft is Proofbound's own file: `confirm` shows the
full list again and asks once, "Write these N promises?", so an edit made to the draft in between is seen.
This is a speed bump, not proof: a coding agent that drives a terminal can answer. What is recorded is
therefore "accepted at the terminal", never "a person accepted", and the commit is where a person agrees (§4).

**Dropped and refused items.** A dropped criterion is written into the spec under "Not promised", with its
reason, so that what was left out is on record too. A refused suggestion is only counted: writing it out would
copy a comment into the repository. Any wording can be changed before it is saved; where even that is too
confidential, the repository should not use the import.

**Text that reaches the screen or a file.** Ticket, comment and model text is printed with control characters
and the Unicode marks that reorder text shown as visible escapes, so a comment cannot hide or redraw the line
being answered. A promise that contains one is refused until it is reworded.

## 4. What is committed

| File | Holds |
|---|---|
| `specs/shop-123/spec.md` (Spec Kit) | the promises as `- **FR-001**: …` lines, then "Not promised" |
| `specs/shop-123/tasks.md` (Spec Kit) | one line pointing at the ticket (it makes the folder a change) |
| `openspec/changes/shop-123/` (OpenSpec, instead of the two above) | one requirement per promise, named `SHOP-123 promise 1`, `SHOP-123 promise 2` and so on, its statement the promise's single line, then "Not promised" |
| `.proofbound/tickets/shop-123.json` (both) | the ticket record, below |

- **The ticket record** holds: key, site, issue type, parent key, when it was read, the ticket's `updated`
  time, where the criteria were; a SHA-256 of each criterion and of each comment, with the comment's id; and
  for each promise its number, where its words came from (the ticket, the terminal, or a model's suggestion
  accepted at the terminal) and the criterion or comment behind it. Numbers that were used and dropped are
  listed as retired.
- **It is kept outside the change's folder on purpose.** A review names the digest of every file in that
  folder, so a record inside it would make a new version of the change each time the ticket is read again.
- **The rest of the ticket is not copied**: no description, comment text, people or attachments.
- The commit is made by a person and comes before the code. When a commit that adds or changes an imported
  change's folder or its ticket record names an agent, `check` prints a warning and does not block (owner,
  2027-01-01).
- The **owner** comes from the profile, set once for the project: normally the product owner. The reporter is
  suggested at import and never used without a person writing it: a Jira account is not a declared key.
- OpenSpec's own `validate` may ask for its wording (SHALL or MUST) or a scenario. The import does not add
  words nobody agreed to; the guide says so.

## 5. When the ticket changes

**`ticket diff`** reads the story again and reports the criteria and the comments separately:
- nothing changed: `shop-123: as imported`;
- criteria changed: `CRITERIA CHANGED IN JIRA`, with the current criteria beside the committed promises;
- comments changed: `2 new comments, 1 edited since the import`, also when the criteria are the same. It never
  says "as imported" while a comment is new, edited or gone;
- story moved, deleted or not visible: named as such, never as unchanged.

The old ticket text was not kept, so it cannot show what the ticket said before, and says so.

**Importing again** starts from what was agreed, not from nothing:
- **A promise keeps its number for life.** A criterion whose text is unchanged keeps its promise. A new one gets
  the next number never used. A removed one's number is retired, never given to another promise, because
  slices, reviews and warranties name promises by number.
- **A changed criterion is asked about:** "is this FR-002 reworded, or a new promise?" A rewording keeps the
  number and is a new version, so today's drift rules ask for a new review.
- **Promises from comments or written by hand, rewordings and drops are carried forward** and listed as such.
  A suggestion already answered is not asked again unless its comment changed.
- `confirm` prints what is added, changed, retired and unchanged before its one question.
- **A person's own text stays** (code review, 2027-01-01): what stands under a promise, such as an OpenSpec scenario, moves
  with it. If the promise is retired, `confirm` shows that text before it asks. A dropped criterion keeps the
  words the spec has. An unchanged ticket leaves the files byte for byte as they are, and a spec edited after
  `import` stops `confirm`.

`check` never contacts Jira.

## 6. Epics and bugs

- **Criteria on a parent.** An import says when the story's parent, or a level above it, has criteria of its
  own, and how many: they are not promises of this story.
- **`ticket report <EPIC-KEY>`** lists the epic's stories with each one's promise states from the local record,
  names stories never imported, and lists the criteria of the epic and of the levels between. Each of those
  reads "covered by shop-123/FR-002", when a person said so, or "in no promise". It infers nothing, changes
  nothing and is not a warranty.
- **`ticket cover`** records that link, in `.proofbound/tickets/<epic>.json`, for a promise that exists, with
  the criterion's SHA-256. If the criterion changes in Jira, the link reads "the criterion changed since".
- **A bug** imported with `--breaks <change>/<promise>` records the link in its ticket record and shows it on
  the Promise map. It does not mark the promise broken: that stays a person's signed act (P11).

## 7. The connection

- Jira Cloud only, over HTTPS, to one site whose name is exactly `<name>.atlassian.net`.
- **The person's own environment decides where the credential may go.** It is three variables:
  `PROOFBOUND_JIRA_SITE`, `PROOFBOUND_JIRA_EMAIL` and `PROOFBOUND_JIRA_TOKEN`. Nothing is sent unless the site in
  `jira.json` equals `PROOFBOUND_JIRA_SITE`; otherwise the command names both and stops. So a branch, or an
  agent's commit, that edits `jira.json` cannot redirect a token. A redirect is not followed.
- The credential is never written to a file, printed, logged or passed to the model.
- Requests are reads: get issue, get a ticket's comments (in pages: all are read, or the import says how many
  were not), list fields, search for an epic's stories. Checked against Atlassian's published v3 description,
  2026-12-30 and 2027-01-01: `GET /rest/api/3/issue/{issueIdOrKey}` and its `/comment` take basic
  authentication, and the OAuth scope is `read:jira-work`. The other two are to be checked when built.
- Descriptions and comments arrive as structured documents. An unknown node type is shown as "not read",
  never dropped.
- Dependency-free: Go's standard library (Law 8).

## 8. Failures

| Case | Result |
|---|---|
| No credential, a site that does not match, or a refused login | names the variable, both sites, or "Jira refused this login"; nothing sent in the first two, nothing written in any |
| Ticket not found | "not found, or this login cannot see it": Jira does not say which |
| Rate-limited or down | says so and stops; no partial draft |
| The change already exists from an earlier import | §5, importing again |
| A folder of that name that no ticket record explains | refused: it is somebody's own spec |
| No criteria | says so; nothing is invented |
| Input is not a terminal, or the drafts folder is not ignored by git | refused, with the reason |
| The files read back differently from the list | refused, naming the item; nothing written |

## 9. Tests (to derive)

A fake Jira server, no network. Each has a control that must fail:
1. Every criterion reaches the list or "not read"; none is lost. Nested items stay with their parent.
2. Given/When/Then over three lines, a nested list with a blank line, a code fence left open, and a line that
   looks like a second promise: on both formats each either reads back word for word or stops confirm with
   nothing written. The control writes them unflattened and must lose words.
3. An unanswered suggestion blocks confirm. A ticket with criteria and no suggestion asks only confirm's one
   question. A replaced criterion gives one promise; a dropped one appears under "Not promised".
4. A suggestion with an unknown id, or words not in that comment, never reaches the person. Comments with no
   suggestion are counted and shown on request. `--no-ai` and `enabled: false` run no command.
5. An agent's commit that changes the model command is ignored and named; the command shown is the one run.
6. The token appears in no file, output, error or model input. With a changed site in `jira.json`, or a
   redirect, the fake server on the other address receives no request.
7. An edit in Jira changes no verdict. `ticket diff` reports a changed criterion, and a new comment alone.
8. Importing again: an inserted criterion moves no number, a retired number is never reused, hand-written and
   accepted promises survive, and reading an unchanged ticket again changes no digest a review names.
9. Input that is not a terminal is refused. A commit that names an agent and changes an imported promise
   warns in `check`, on the first import and on a later one.
10. An escape sequence and a text-reordering mark in a comment are printed as visible escapes.
11. An epic and a sub-task are refused by level, whatever their type is called. A parent's criterion no one
    linked reads "in no promise".
12. In a fresh repository and in one with an older profile, `git add -A` takes `jira.json` and the ticket
    records and never a draft.
13. The first-warranty flow runs from a ticket to VALID on both formats.

**Payoff (Law 11):** `docs/releases/p18/demo-jira.sh`, against the fake server, on both formats; then one
real story by hand.

## 10. What is still open, and what was learned

**Open:** the reaction of a person who asked for real work, and whether other teams keep criteria as prose.
**Decided by the owner (2027-01-01):** criteria need no confirmation, comments do; an agent-made promise
commit warns; confidential wording can be changed before saving; the owner is the product owner.

### What a first backlog showed (2026-12-31)

The owner supplied a small backlog (one epic, two features, nine stories, none started yet). Turned into
promises by hand, in a private local repository; no ticket text is kept here.
- **Loading works.** 26 criteria as Spec Kit promises were read by `sync all` and `report promises`, and
  `task start` accepts a folder named by the ticket key alone. No engine change was needed.
- **Form of criteria:** criteria were in their own field, as one line of short clauses separated by semicolons. Draft 1
  would have read that as one promise; §3 now splits it.
- **Without a model:** splitting without a model gave usable promises. Half of them still needed an answer (a
  number, a definition), which a split cannot see and a model could ask about.
- **Size:** two or three promises a story is a workable size for one change.
- **New: levels above a story carry criteria of their own**, and some were in no story. §6
  now lists them.
- **New, from a second version with simulated finished stories: comments carry decisions that change what
  was promised** (what a word covers, a safety rule, a retry rule), and none reached the criteria. §4 copies
  no comments and draft 1 read none. §3 now does.
- **A trial of the comments step** (2027-01-01, `claude` with no tools, four of those stories, 28 comments,
  one run each): 12 suggestions, among them every rule a hand reading had found. Every quote was in its
  ticket. A few were doubtful, and most of those carried a question. One story's answers put a sentence where
  the comment id belongs, which is why ids are checked. About 3.5 US cents a story. One small, simulated
  sample: it shows the step is worth building, not how often it is right.

## 11. Later, not in this spec

Writing a link or the warranty back to the ticket; Jira Data Center; OAuth; other trackers; the one-page
client warranty (which every source of promises would share).

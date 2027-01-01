# Spec: promises from Jira (P18)

**Status:** draft 1, 2026-12-30. Not reviewed, not approved for code. It is settled against a real ticket
first (`DEF-TICKET-WARRANTY-TRIAL-001`); §10 lists what that ticket decides.
Decision: `VD-p18-jira-promises-2026-12-30`. Intent: `CI-jira-promises-ky5wc2` (implements
`BR-jira-promises-x3vb49` O-1, O-2, O-3). Contract rows are numbered when the draft is settled.

**Builds on:** the promise formats ([promises.md](../promises.md)), the sdd profile and its owners
(`kernel/internal/connector/intent/sdd`), tasks (`task.go`), and the agent reviewer's way of running a
model with no tools (CLI-INV-80, [agent-reviewer-spec.md](agent-reviewer-spec.md)).

## 0. The problem and the boundary

A team that writes its requirements in Jira cannot get a warranty without writing them again as a spec.
This adds one step in front of today's flow: a story becomes promises a person confirmed, in git, before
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
proofbound ticket import <KEY> [--draft-with-agent]
proofbound ticket confirm <KEY>
proofbound ticket diff [<KEY>]
proofbound ticket report <EPIC-KEY>
```

- **`init jira`** writes `.proofbound/jira.json` (the site and where criteria are, §3). If the repository
  has no sdd profile, it also does what `init speckit` does. An existing OpenSpec or Spec Kit profile is
  left as it is.
- **`ticket import`** reads the story and writes a draft under `.proofbound/drafts/`, which git ignores.
  It writes nothing in the specs folder.
- **`ticket confirm`** turns the edited draft into the spec files (§4) and prints the `git add` and
  `git commit` to run. It refuses while an item is undecided.
- **`ticket diff`** compares the ticket now with what was imported (§5).
- **`ticket report`** rolls an epic up (§6).

`task start shop-123` then works as for any change.

## 3. From criteria to promises

**Where criteria are read.** `jira.json` names, in order, the places to look: a field id, or a heading in
the description. With none configured: a heading "Acceptance criteria" in the description, letter case
ignored. If nothing is found, the import says so and offers the description's text; it never guesses.

**Without a model (the default).** Each top-level list item, and each Given/When/Then block, is one draft
item, worded as written. Text outside a list is shown as "not read as a criterion", never dropped.

**With `--draft-with-agent`.** The configured agent gets the criteria and the description, with no tools,
no session and a budget, as the agent reviewer does. It returns, per item: a proposed wording, the ticket
words it came from, and any question ("fast: how fast?"). The rules:
- An item whose quoted words are not in the ticket is marked **added by the agent**.
- A question is printed as a question. The agent may not answer it.
- The ticket is untrusted text: an answer that is not the expected JSON is refused whole.

**Confirming.** Each draft item is `keep`, `reword`, `drop` (with a reason) or `undecided`, and every item
starts as `undecided`. A person's edit of the draft decides. A dropped criterion is written into the spec
under "Not promised", with its reason, so that what was left out is on record too.

## 4. What is committed

In a Spec Kit-shaped repository, `specs/shop-123/`:

| File | Holds |
|---|---|
| `spec.md` | the confirmed promises as `- **FR-001**: …` lines, then "Not promised" |
| `tasks.md` | one line pointing at the ticket (it makes the folder a change) |
| `ticket.json` | key, site, issue type, parent key, when it was read, the ticket's `updated` time, the fields read, a SHA-256 of the text read, and per promise whether its words are the ticket's, a person's or an agent's draft a person kept |

In an OpenSpec repository, the same promises go to `openspec/changes/shop-123/` as requirements in that
tool's format, with `ticket.json` beside them.

- **The rest of the ticket is not copied**: no description, comments, people or attachments.
- `ticket.json` is about the ticket, not a promise: it changes no digest a review signs.
- The commit is made by a person and comes before the code. If the commit that adds the folder names an
  agent, `check` prints a warning in the first version; whether it should block is open (§10).
- The **owner** comes from the profile, as today. The reporter is suggested at import and never used
  without a person writing it: a Jira account is not a declared key.

## 5. When the ticket changes

`ticket diff` reads the story again:
- text unchanged: `shop-123: as imported`;
- text changed: `CHANGED IN JIRA`, with the current criteria beside the committed promises. The old ticket
  text was not kept, so it cannot show what the ticket said before, and says so;
- story moved, deleted or not visible: named as such, never as unchanged.

To agree again, import and confirm once more. A changed promise is a new revision, so today's drift rules
ask for a new review. `check` never contacts Jira.

## 6. Epics and bugs

- **`ticket report <EPIC-KEY>`** lists the epic's stories from Jira with each one's promise states from the
  local record, and names stories never imported. It is a report: it changes nothing and is not a warranty.
- **A bug** imported with `--breaks <change>/<promise>` records the link in its `ticket.json` and shows it
  on the Promise map. It does not mark the promise broken: that stays a person's signed act (P11).

## 7. The connection

- Jira Cloud only, over HTTPS, to the one site in `jira.json`. The credential is not sent on a redirect to
  another host.
- The credential is an account e-mail and API token in `PROOFBOUND_JIRA_EMAIL` and
  `PROOFBOUND_JIRA_TOKEN`. It is never written to a file, printed, logged or passed to the agent.
- Requests are reads: get issue, list fields, search for an epic's stories. Checked 2026-12-30 against
  Atlassian's published v3 description: get issue is `GET /rest/api/3/issue/{issueIdOrKey}`, takes basic
  authentication, and its OAuth scope is `read:jira-work`. The other two are to be checked when built.
- Descriptions arrive as a structured document. An unknown node type is shown as "not read", never dropped.
- `curl`-free and dependency-free: Go's standard library (Law 8).

## 8. Failures

| Case | Result |
|---|---|
| No credential, or refused | names the variable or "Jira refused this login"; nothing written |
| Ticket not found | "not found, or this login cannot see it": Jira does not say which |
| Rate-limited or down | says so and stops; no partial draft |
| Folder `shop-123` exists | import still drafts; confirm shows the difference and needs `--update` |
| No criteria | says so; nothing is invented |

## 9. Tests (to derive)

A fake Jira server, no network. Each has a control that must fail:
1. Every list item of the criteria reaches the draft or the "not read" list; none is lost.
2. An undecided item blocks confirm; a dropped one appears under "Not promised".
3. An agent item with words not in the ticket is marked as added.
4. The written files give the same promises through the existing Spec Kit and OpenSpec readers.
5. The token appears in no file, output, error or agent input, and is not sent to a second host.
6. An edit in Jira changes no verdict; `ticket diff` reports it.
7. An epic and a sub-task are refused by level, whatever their type is called.
8. The first-warranty flow runs from a ticket to VALID on both formats.

**Payoff (Law 11):** `docs/releases/p18/demo-jira.sh`, against the fake server, on both formats; then one
real story by hand.

## 10. Open until a real ticket is read

1. Where the criteria are, and in what form: list, prose, Given/When/Then, or absent.
2. Whether drafting without a model gives anything usable. If not, the agent draft becomes the default.
3. Whether one story is the right size for one warranty.
4. Whether an agent-made promise commit should fail `check` or only warn.
5. Whether the promise text itself is too confidential to commit in some repositories.
6. Who the owner is in practice: the reporter, a product owner or an analyst.

### What a first backlog showed (2026-12-31)

The owner supplied a small backlog (one epic, two features, nine stories, none started yet). Turned into
promises by hand, in a private local repository; no ticket text is kept here.
- **Loading works.** 26 criteria as Spec Kit promises were read by `sync all` and `report promises`, and
  `task start` accepts a folder named by the ticket key alone. No engine change was needed.
- **Point 1:** criteria were in their own field, as one line of short clauses separated by semicolons. §3's
  "each top-level list item" would read that as one promise. A one-line value with semicolons must be
  offered split, for a person to confirm.
- **Point 2:** splitting without a model gave usable promises. Half of them still needed an answer (a
  number, a definition), which a split cannot see and a model could ask about.
- **Point 3:** two or three promises a story is a workable size for one change.
- **New: levels above a story carry criteria of their own**, and some were in no story. §6's epic report must
  list the parents' criteria and let a person mark which story covers each; it must not infer it.
- **New, from a second version with simulated finished stories: comments carry decisions that change what
  was promised** (what a word covers, a safety rule, a retry rule), and none reached the criteria. §4 copies
  no comments and §3 reads none. Import should say how many comments it did not read and ask the person
  whether any changes a promise; whether the agent draft may read them is open.
- **Not settled:** points 4 to 6, and the reaction of a person who asked for real work: the finished
  stories are simulated.

## 11. Later, not in this spec

Writing a link or the warranty back to the ticket; Jira Data Center; OAuth; other trackers; the one-page
client warranty (which every source of promises would share).

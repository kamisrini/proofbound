# Spec: off-limits paths (P19)

**Status:** draft 1, 2026-12-30. Not reviewed, not approved for code.
Decision: `VD-p19-off-limits-paths-2026-12-30`. Intent: `CI-off-limits-paths-9k29tm` (implements
`BR-off-limits-paths-k5u4p7` O-1, O-2). It amends CLI-INV-52, CLI-INV-53 and CLI-INV-69 when built.

## 1. The two lists

| | `scope.paths` (today) | `off-limits.paths` (new) |
|---|---|---|
| Says | what this change may touch | what no change may touch without a person's decision |
| Where | the spec's folder | `.proofbound/off-limits.paths`, for the project; a spec's folder may add its own |
| Use it when | the files are known | they are not |

Same grammar as `scope.paths`: one pattern per line, `#` comments, an invalid line makes the file invalid.

```text
# .proofbound/off-limits.paths
src/payments/**
src/auth/**
db/migrations/**
```

## 2. The rule

A changed file is **outside** when an off-limits pattern matches it, or when a `scope.paths` exists and no
line of it matches. Off limits wins over `scope.paths`. The report says which: `off limits
(src/payments/**)` or `not in scope.paths`.

| Lists present | Outside |
|---|---|
| neither | nothing: "area: not declared", as today |
| `scope.paths` only | as today |
| off-limits only | what it matches |
| both | what it matches, and what `scope.paths` leaves out |

- Both are read from the commit before the change, never from the change itself. For a review of the whole
  change, from its base.
- A spec's own list adds to the project's. Nothing removes a project pattern for one spec.
- **Only a person's commit changes the project list**: a version last changed by an agent's commit is
  ignored for the last one a person committed, and the review says so (as `agent-review.json` works).
- An invalid list never allows everything: the review names the bad line and will not seal until it is
  fixed; the hook refuses code edits.
- Paths that need no claim (specs, docs, Markdown) are outside only when an off-limits pattern matches them.

## 3. Where it shows

- **Review:** each line needs accept with a reason, or reject, as an out-of-area line does now (C10).
- **Claude Code hook:** the edit is refused as it is made, and the reason tells the agent to ask a person.
  It applies whenever a task is active, with or without `scope.paths`.
- **Quick Task:** the project list applies by itself; `--not` adds to it.
- **Fast lane and locks:** a change with an off-limits line always goes to a person. A precedent does not
  stand in for one.
- **`init`** writes no list. It prints one line saying how to make one: a made-up default would be wrong for
  most projects.

## 4. Tests (to derive)

1. The four rows of §2's second table, each with a neutral control inside the area.
2. A commit that edits the list and a listed file together is judged by the list before it.
3. An agent's commit that shortens the list changes nothing.
4. An invalid line blocks the seal and the hook.
5. The hook refuses a listed file with no `scope.paths`, and allows an unlisted one.
6. A lane-eligible change with one off-limits line goes to a person, precedent or not.
7. Repositories with no list behave as before.

**Payoff (Law 11):** `docs/releases/p19/demo-off-limits.sh`, on Spec Kit and OpenSpec: an agent's change
touches payments, is refused at the edit, then made by shell and named at review.

## 5. Open

Letter case on macOS and Windows (`DEF-P14-CODE-LOWS-001` L6 is the same question for `--not`): this list
should match without regard to case where the repository does.

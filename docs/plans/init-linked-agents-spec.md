# Spec: `init` never writes through a linked AGENTS.md, and says how to merge hooks into an existing settings file

Status: accepted by the owner 2026-12-01 ("do it and update"), found on ScentBid round 2.
Intent: `CI-init-linked-agents-h7v2nq`. Contract: CLI-INV-104, CLI-INV-105.

## 0. The problem

1. Many projects make `AGENTS.md` a symbolic link to `CLAUDE.md`, so every agent reads one file.
   `init` appends its 36-line block to `AGENTS.md` with `O_APPEND`, which follows the link, so the
   block silently lands in `CLAUDE.md`. On ScentBid that took `CLAUDE.md` past the project's own
   120-line limit, and because `CLAUDE.md` is an agent instruction file (CLI-INV-83), committing it
   afterwards needs a spec claim the setup commit does not have.
2. When `.claude/settings.json` exists, `init` prints the hook entries and says "add to its "hooks"
   object". A project that already has a `PreToolUse` array (ScentBid has two hooks) and follows that
   literally gets a second `"PreToolUse"` key; JSON parsers keep the last one, so the project's own
   hook is silently dropped.

## 1. Behaviour

**CLI-INV-104.** When `AGENTS.md` at the repository root is a symbolic link (by `Lstat`, whatever it
points at, including a dangling link), `init` writes nothing through it and does not replace it:
- if the file it resolves to already contains `<!-- proofbound:begin -->`, it prints
  `unchanged AGENTS.md (a link to <target>)`;
- otherwise it prints `skipped AGENTS.md: it is a link to <target>, so appending would change that
  file. Paste this section into the file your agents read:` followed by the block, and carries on with
  the remaining steps. Exit status is unchanged (success).

A regular `AGENTS.md`, or none, behaves exactly as today (CLI-INV-18).

**CLI-INV-105.** When `.claude/settings.json` exists without a Proofbound hook, the message names the
merge rule: `add each entry below to the array of the same name inside its "hooks" object (append
to the array when it already exists; never add a second key of the same name):`, then the entries as
today. Which entries are printed, and when, is unchanged.

## 2. Non-goals

No other `init` step changes. `.gitignore` is still appended, through a link if it is one (a few
ignore lines the project wants anyway); files `init` creates use `writeNew`, which refuses any
existing final path, a link included, though a linked parent folder (`.claude`, `.github`) is still
written into (review LOW L2). No automatic JSON merge of
`settings.json` (`init` never edits a file the project owns); no change to `check`.

## 3. Tests (derived from §1)

- `TestInitLinkedAgentsIsNotWrittenThrough`: `AGENTS.md -> CLAUDE.md`; after `init` the link is
  still a link, `CLAUDE.md` is byte-identical, the output holds `skipped AGENTS.md` and the whole
  block; every other file is still written. Second case: the target already holds the block, the
  output says `unchanged AGENTS.md (a link to`. Third: a dangling link is skipped and not created.
- `TestInitWritesPerimeterHook` (the existing perimeter test, extended): the message holds
  `append to the array when it already exists` and still both entries.

Positive control: reverting the `Lstat` check makes the first case fail (`CLAUDE.md` changed).

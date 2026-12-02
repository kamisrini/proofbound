# ScentBid walkthrough restart fixes: the triage on the review page, the acceptance setting's ignore line, the bundle's key hint and acceptor

Spec for findings R2-F18..R2-F21 (`notes/journal/2026-12-02.md`), found running "Your first warranty"
end to end on a scratch clone of ScentBid before the owner restarts the walkthrough. Owner, 2026-12-02:
"go ahead and fix"; R2-F19's rule: `VD-bundle-keys-at-base-du6uja`. Invariants CLI-INV-112 (amended),
CLI-INV-121..123 in `kernel/internal/cli/SPEC.md`.

## 1. The triage is on the page a review is made on (R2-F18, CLI-INV-112 amended)

**Problem.** R2-F17's markup ("Read these first", the size warning, the sorting note, the folds, the
agent's notes on lines) was put in `review.html`'s reviewed-commit branch (`{{with .View}}`). The
handler fills `Triage` and folds `Lines` for the page where a review is made, and that branch of the
template never read them, so no reviewer saw the triage. Its tests checked the data, not the page.

**Rule.** The page where a review is made renders the triage section, the folds and the agent's line
notes over its diff (keeping `data-keys`). The reviewed-commit page renders its diff as before R2-F17,
and `reviewedView` has no `Triage` field.

## 2. `acceptance.json` is not ignored (R2-F20, CLI-INV-121)

**Problem.** `init` ignores `.proofbound/*` and un-ignores the committed files, but not
`.proofbound/acceptance.json`, so `git add .proofbound/acceptance.json` (the quick start) is refused.

**Rule.** One list, `trackedProofbound`, holds the exceptions: `sdd-profile.json`, `keys/`, `waivers/`,
`tests.json`, `agent-review.json`, `acceptance.json`. `init` appends `.proofbound/*` and the list.
`keys init` appends the whole list when `.gitignore` has init's `.proofbound/*` line (a repository set
up by an older init; the spec owner runs `keys init` before acceptance), else only `!.proofbound/keys/`
as today. Lines already present are not repeated.

## 3. The bundle names the commit to bundle from (R2-F19, CLI-INV-122)

**Rule.** Unchanged: a bundle counts a key only when declared, with the same public key, at its base
and at HEAD. New: when any entry's reason contains `key not declared at the base` (review or
acceptance), `warranty bundle` prints, after the entries and the summary, one line per key file
changed in `base..HEAD` under `.proofbound/keys/`, newest change first: `note: <name>'s key was declared
or changed in <sha12> <subject>, after this bundle's base <base12>; a key added in the range never
counts, so bundle from that commit or later: `proofbound warranty bundle <sha12>``. No entry, no line.

## 4. The bundle names the acceptor (R2-F21, CLI-INV-123)

**Rule.** A VALID or UNREVIEWED bundle entry whose warranty cites an ACC record (CLI-INV-120) carries
`accepted_by` in `index.json`, ` accepted_by=<name>` on its line, and a name in VERIFY.md's new
"Accepted by" column (`—` when none).

## Non-goals
- Judging a bundle's keys per pull request, or an option to choose the key base (the VD says why).
- The Audit room's Issue button prints no hint (it shows each entry's reason, as today).

## Test derivations
- §1: the bench flow's page, after a tests run, contains the triage section, "Read these first" with
  the part no test caught, and a fold; with the old template it does not (positive control).
- §2: a repository with the pre-acceptance `.gitignore` ignores `acceptance.json` (control); after
  `keys init`, `git check-ignore` says it, the keys, `tests.json` and `agent-review.json` are not
  ignored, `.proofbound/db` and drafts still are, and no line is repeated; a repository without init's
  line gets only the keys line; `init`'s `.gitignore` snapshot includes the new line.
- §3: no hint when nothing is blocked by a key; with one entry blocked, one line per key changed in the
  range, naming its newest change only; an acceptance-key reason gives the same lines.
- §4: the acceptance end-to-end bundle's line, `index.json` and VERIFY.md name the acceptor; with the
  old `bundle.go` they do not (positive control).

# The precedent ledger (P10)

[Docs home](../../README.md) · [All features](../r3/README.md#3-what-you-can-do)

People answer the same review question again and again: "this line is outside the change's area: was
it needed?", "no test catches this part: is that OK?". P10 remembers every answer a person gave, shows
it the next time the same question comes up, and lets a person turn one answer into a **standing
precedent**: a narrow, signed, expiring statement that this kind of question is settled for one file.
With P9's fast lane on, a live precedent may stand in for that one rule, so an agent's otherwise
caught change can still be reviewed by the verifier instead of waiting for a person. A precedent never
becomes a trust input and never decides a promise.

## Two kinds of precedent

- **Remembered decisions** (spec §1.1) are every accept or reject a person signed in an AREA or TESTS
  record, read across the whole history, so deleting a record forgets nothing. They only inform: the
  Review bench and `review draft` mark the question **decided before** and show up to three, newest
  first, with "and N more". Nothing is pre-selected; the person still decides.
- **Standing precedents** (spec §1.2) are written only by `proofbound precedent set`, with a person's
  key, from a decision a person already made:

```bash
proofbound precedent set <id> --kind area|untested --from <commit> --path <pattern> [--path <pattern>]... \
  [--line-prefix <text>]... --reason <text> --expires <YYYY-MM-DD>
proofbound precedent revoke <id> --reason <text>
proofbound report precedents [--json]
```

`set` syncs the record first (it reads who owns the specs `--from` claims) and refuses unless the key
is a person's; `--from` holds that person-signed, independent accept (never by the change's author,
agent, signer or an owner of a spec it claims) of that kind (for `untested`, on a part the tests did not catch) on a change whose latest counting
verdict is ACCEPTABLE, on a path no person ever rejected; every `--path` matches a decided path and is
narrow (an exact path, or one `*` in the last segment, never a housekeeping path or a trust input);
for `untested`, every changed line of the decided part, added or removed, starts with a
`--line-prefix`; and the expiry is at most 90 days after HEAD's date. The bench's **Make this a
standing precedent** prints the command; it never signs for you. Commit the file under
`.proofbound/precedents/` on its own: a change that touches that folder never takes the fast lane.

A precedent is **live** at a commit while it verifies, has not expired, was never revoked (a
revocation names the digest; deleting the revocation revives nothing), is not disputed (a person's
reject of a matching line, or a person's override or spot check that disagrees with a unit that used
it), its decision's commit is in the history, everything `set` checked about that decision still
holds there (so a record signed by hand, past `set`, is never live), and that change's promise still
holds at that commit, read from the spec as it stands there: every promise PROVEN, no NOT_SATISFIED
verdict ever recorded for it, and no revert. The 90-day cap is also checked from the commit that added
the precedent; one whose adding commit cannot be found is not live.

## In the fast lane

With precedents live at both the base and the seal (spec §4), an out-of-area hunk matching an `area`
precedent, or an untested part matching an `untested` one, no longer makes the change ineligible,
given a caught whole-change undo, at least one caught part no precedent covers, and at most 20 covered
lines. Law 9 holds: a precedent never stands in for its signer's work, or for the people who made
the decided change. The seal writes `accept` with reason `precedent <id>@<digest12>`, the FL record
names each precedent and its use index, `check` recomputes all of it from the seal's tree, and a
precedent's first two uses are always spot checks. A revocation, dispute or expiry after the seal
flags the unit (Audit room C13, the bench) and never voids it. The warranty's fast-lane entry lists
the precedent ids, and `warranty verify` prints them.

<a id="the-demo"></a>

## Try it

```bash
bash docs/releases/p10/demo-precedents.sh            # clones sstephenson/bats into ${TMPDIR:-/tmp}/proofbound-precedents
PROOFBOUND_DEMO_SOURCE=/path/to/bats bash docs/releases/p10/demo-precedents.sh   # offline
PROOFBOUND_DEMO_KIT=openspec bash docs/releases/p10/demo-precedents.sh   # on an OpenSpec repository; Spec Kit is the default
```

It runs on a throwaway clone of **sstephenson/bats** (the Bash test runner), with P9's setup: an
`ag-` agent that earned its lane and an `fl-` verifier stub. The file is **`install.sh`**, bats' real
installer: a non-housekeeping code file that no test runs and that sits outside every spec's area.
The logging line uses the shell's logging call, so the line prefix is **`echo "debug:`**. Every step
asserts its output:

1. demo-author (a person) adds a greeting and a debug line in `install.sh`; demo-reviewer accepts the
   out-of-area hunk and the untested part.
2. demo-reviewer sets `area-install` and `untested-install` from that decision (a `*.sh` pattern is
   refused).
3. The agent's next caught greeting adds a debug line to `install.sh`: `review draft` shows "decided
   before"; the fast lane admits it naming both precedents; `check` says WARRANTED and the Audit room
   agrees; the warranty lists the precedents; it is a spot check (use 1).
4. Another agent change removes a non-logging line of `install.sh`: it goes to a person.
5. A person records NOT_SATISFIED on the first change's promise: the agent's lane stays open, and its
   next debug-line change goes to a person, because "its promise no longer holds".
6. `proofbound report precedents` shows both precedents, why they are not live, their use and the
   remembered decisions.

The verifier is a deterministic stub and every key is a demo key made outside the repository. Nothing
is pushed.

## Reference

The contract is
[p10-precedent-ledger-spec.md](../../plans/p10-precedent-ledger-spec.md) (CLI-INV-159..168 in
[the CLI spec](../../../kernel/internal/cli/SPEC.md), W-INV-17 in
[the warranty spec](../../../kernel/internal/warranty/SPEC.md)). The decision is
`VD-p10-precedent-ledger-2026-12-08`.

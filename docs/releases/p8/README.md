# Living promises (P8)

[Docs home](../../README.md) · [All features](../r3/README.md#3-what-you-can-do)

A promise is kept or broken by the code. Until P8 the Promise map watched only the spec: a promise
proven in March stayed PROVEN after any number of later commits rewrote the code its reviewer read,
as long as nobody edited the spec's words. Now a PROVEN promise also says whether the code its proof
covered has changed since.

## The command

```bash
proofbound report promises            # every change's promises at HEAD, with the code signal
proofbound report promises --json     # the same, for a CI job or a fleet supervisor
proofbound report promises --recheck <change>   # re-run the proof's own tests at HEAD
```

`report promises` syncs first (a failed sync is a printed note), then prints each promise's state.
The states do not change: PROVEN, CHANGED AFTER PROOF, NOT KEPT, INCONCLUSIVE, CLAIMED NOT REVIEWED
and NOT CLAIMED still say what review decided. A PROVEN promise whose proven code differs between the
reviewed commit (its proof commit) and HEAD's committed tree reads **PROVEN, code changed since**,
with the files that differ and the commits since that changed them, each with what it claims
(`claims this change, reviewed: <status>`, `claims this change, not reviewed`, `claims <other change>`,
`claims nothing`, `not in the record`) and any `reverts <commit>`. It reads HEAD's commit, never
uncommitted edits. It always exits 0: it is a report, not a gate; `check`, the pull-request check,
the readiness gate and the warranty are unchanged.

The proven code is what the change's claiming commits up to the proof actually changed (plus a
covering review's unit), not its declared area, and not spec folders or trust configuration.
Every promise the change proved at the same commit shares it, so one rewrite marks them together.

The same signal shows on the Promise map and as one item on the Now page per change and proof commit
in `proofbound ui`; an agent asking for its next step is told to re-check, then hand off for a
re-review.

Try it: [demo-living-promises.sh](demo-living-promises.sh) builds a throwaway repository, proves a
promise with a signed review, rewrites its code in a commit that claims nothing, and shows both
commands. `PROOFBOUND_DEMO_KIT=openspec bash docs/releases/p8/demo-living-promises.sh` runs it on an
OpenSpec repository; Spec Kit is the default.

## In CI, and the squash-merge limit

The report needs the full history (the git connector refuses a shallow clone), so a CI job uses
`fetch-depth: 0`. That is enough only where the reviewed commits stay in the branch's history
(merge-commit workflows). With squash or rebase merges the reviewed commits live on pull-request
branches a CI clone never fetches, so every promise there reads "the proof's commit is not in this
repository" unless the job also fetches those commits. A proof commit that exists but is not in
HEAD's history is still compared by content, and the report says so.

## The re-check runs code: read this first

`--recheck` undoes each part of the proof's review unit at HEAD, one at a time, and runs the test
command declared in `.proofbound/tests.json` at the proof commit's parent. Each part reads `still
caught`, `no longer caught`, or `cannot undo at HEAD (the code has changed here)`. It writes nothing,
signs nothing and changes no state: it is evidence for whoever decides whether to ask for a new review.

It runs **HEAD's code, which may not have been reviewed**, with the proof's command. Run it only where
you would run that code: by a person, or by the change's own agent in its own worktree. The UI never
runs it, and it must never run in CI on a fork's head.

## What the build measured (2026-12-07)

The spec (§6) asks how noisy the signal is on a real repository before the Now page shows it, because
shared files such as lockfiles or generated files would mark many promises at once. That could not be
measured yet. Proofbound's own repository keeps its intent in `docs/intent/` records, not in OpenSpec
or Spec Kit folders, so `report promises` here finds no promises (0 changes, 0 promises). The demo
repository shows exactly one rewritten file and no shared-file noise. The measurement waits for a
repository that uses OpenSpec or Spec Kit and has signed reviews.

## Reference

The contract is [p8-living-promises-spec.md](../../plans/p8-living-promises-spec.md)
(CLI-INV-141..147 in [the CLI spec](../../../kernel/internal/cli/SPEC.md)).

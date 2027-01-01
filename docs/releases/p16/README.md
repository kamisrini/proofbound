# Solo Lock (P16)

[Docs home](../../README.md) · [All features](../r3/README.md#3-what-you-can-do)

An agent rewrites a module for you: a refactor, an upgrade, a port. Before you commit, you want to
know one thing: **does it still do what it did?** A solo lock answers that for one person, with no
spec, `init`, key or reviewer. You record the exact output of a few commands on code you trust.
Later, `proofbound lock check` runs them again on the changed code and gives one of four answers:

| Result | Meaning |
|---|---|
| **held (unverified)** | every recorded output matched, and the tests are strong enough to notice broken code |
| **changed** | an output differs (it names the case and the first line that differs), a test fails, or the build fails |
| **tests edited** | the lock's own tests, recorded outputs or lock file changed since they were recorded, so nothing was run |
| **too weak to tell** | the outputs match, but the tests would not notice broken copies of the code either |

The run is P13's [behavior lock](../p13/README.md) runner: the same output comparison, the same
controls and one-line-deletion mutants. It runs on a snapshot of your working tree, in a throwaway
copy. Your files, index and git objects are never written by `lock check`, and nothing leaves your
machine. A solo lock is **never evidence**: it promises nothing to anyone until a verifier who did
not make it seals it (see [Promotion](#promotion)).

## Try it

```bash
bash docs/releases/p16/demo-solo-lock.sh
```

The demo makes three throwaway repositories under `$HOME/projects/p16-solo-lock-demo`: a plain one, a
Spec Kit one and an OpenSpec one. It needs only git and `sh`, and ends with `DEMO PASSED`.

## Make a lock

```bash
proofbound lock add pricing --area 'src/**' --checks 'tests/**' --build 'sh -n src/price.sh' \
  --run 'sh tests/test_price.sh' --case 'bulk=sh src/price.sh 100 1000' --case 'small=sh src/price.sh 7 3' \
  --control-ext .sh --mutants 10
```

```text
solo lock pricing added: held (unverified), every recorded output matched; power 10/10 = 100% (floor 80%), 1 control placed, none noticed
commit .proofbound/solo-locks/ to keep this lock; until then `lock check` names it as re-recorded
```

- **`--area`** is the code the lock covers. **`--checks`** are its tests and fixtures. They are frozen
  by digest, so an edit to one reads *tests edited*. A test inside the area is area code: `lock add`
  warns and names it.
- **`--case <name>=<command>`** records a command's exit status and exact standard output. Each case is
  run twice, and output that differs between the two runs (a time, a random number) is refused.
- **`--build`** must fail on code that does not parse or compile. Before every mutant it tells broken
  code from noticed behavior.
- **`--run`** is the test command. It needs `--checks`.
- `lock add` accepts only a lock that is **held (unverified)** as it stands. When the tests are too
  weak, it says why and writes nothing.

Commit `.proofbound/solo-locks/`. This clone also keeps its own record of what `lock add` wrote, in
the git directory. That is how `lock check` tells a lock you recorded from one changed by hand.

## Check it

```bash
proofbound lock check
```

```text
lock  pricing        area src/**        recorded 2026-12-14 (power 10/10 = 100%)
last changed in d375f8c 2026-12-14 demo: lock pricing

changed              case bulk: line 1 differs: got "total 52500", recorded "total 47250"
                     if you meant this change: proofbound lock add pricing --again

A solo lock is unverified: it checks your own recorded outputs on this machine, and nobody else has run it.
It counts toward a warranty only after a verifier who did not make it seals it (proofbound lock promote <name>).
```

- It exits **3** when any lock is changed, tests edited or too weak to tell, so a pre-commit hook can
  stop there. A full run takes a while (about `2 + mutants` test runs), and it checks the working tree,
  not only what is staged.
- Every block names the commit that last changed the lock.
- `--json` prints every field.

## Change what a lock expects

When the change is what you wanted:

```bash
proofbound lock add pricing --again
```

It records the outputs again and names everything that changed since your last commit: fields
(a lowered floor, a removed case), outputs and checks files. Until you commit, `lock check` shows
"re-recorded since your last commit" in the lock's block. That makes a re-record visible, whoever ran it.

Other commands:
- `lock list` shows every lock without running anything.
- `lock trust <name>` accepts a committed lock in a fresh clone. It shows what changed since this
  clone last recorded the lock.
- `lock remove <name>` deletes the lock's files.

## Promotion

```bash
proofbound lock promote pricing
```

This writes nothing. It prints the P13 lock file the lock would become, with `promises`, `verifiers`
and `workflow` to fill in, and the commands that move the recorded outputs. A promoted lock counts
toward a warranty only after P13's CI seal by an `fl-` key, which the person who made it does not
hold.

## What it cannot catch

- **An agent that runs `lock add --again` (or `lock trust`) itself and commits the result.** On one
  machine nothing tells its command from yours. The "last changed in" line and `git log` show it.
- An edit to a test or fixture that does not match `--checks`.
- Code written to survive the mutants: the order they are drawn in is predictable, because it depends
  only on the code.
- Behavior your commands never exercise.

These are why it says *unverified*. P13 closes each one with a person's version of every input, a key
the author does not hold, and a seed from that key.

## Reference

The contract is [p16-solo-lock-spec.md](../../plans/p16-solo-lock-spec.md) (CLI-INV-198..203 in
[the CLI spec](../../../kernel/internal/cli/SPEC.md)). The decision is `VD-p14-solo-path-2026-12-14`
and its P16 amendment.

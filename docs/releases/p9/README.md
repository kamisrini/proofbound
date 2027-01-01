# The earned review fast lane (P9)

[Docs home](../../README.md) · [All features](../r3/README.md#3-what-you-can-do)

Agents write more changes than people can read. Until P9 every change that claims a spec waited for
a person's signed review, however small, however well tested, however reliable its agent had been.
P9 lets an agent **earn** a lane: after its last few changes were reviewed by a person and kept, a
small change that stays in its area and is fully caught by its own tests may be reviewed by a
**verifier**, a model of a different family that holds its own key. Nothing about this happens out
of sight. The Review bench lists every fast-lane review and lets a person override it, a person's
verdict always governs, and the warranty names each review's kind.

It is **off** unless `.proofbound/fast-lane.json` exists, and that file counts only in a version a
person committed.

## What it takes

- **Keys carry their role in their name.** `fl-…` is a verifier key and `ag-…` an agent key (spec §1).
  Neither ever counts as a person's review anywhere. Declare them as any key:
  `proofbound keys init --name fl-ci`. The agent signs its commits with its own key
  (`proofbound keys git-sign` in its worktree).
- **A policy** (spec §1) names each verifier key with its model family and command, each agent key
  with its family, the CI workflow that holds the verifier key, `earn_after` (default 5),
  `max_changed_lines` (default 200) and `sample_percent` for spot checks (default 10).
- **A lane per agent key** (spec §2) opens after `earn_after` consecutive person reviews of its
  commits were all kept. It closes on a person's NEEDS_WORK or rejected part, an override or spot
  check that disagrees with a fast-lane review, a commit of its own that claims nothing and changes
  proven code, or a person's revert of one of its changes. A person's NEEDS_WORK, rejection or revert
  of agent-marked work that is unsigned or signed by an undeclared key closes lanes too. The lane
  pauses at two unchecked spot checks. It is computed from the whole verdict history, so deleting a
  verdict does not reopen it (a verdict only on a branch that was never merged is not seen).
  `proofbound report agents <base>` lists every lane and why.
- **Eligibility** (spec §3) is strict: every trust input (the policy, `tests.json`, the spec, its
  area, the keys, the workflow, the readiness gate, the agent reviewer's settings) must be the same
  at the change's parent, the base and the seal, all in a person's version. The tests must catch
  every part. The change must stay in its area, be small and plain, and the clarity of every promise
  must already have a person's review that still counts.

## The command

```bash
proofbound review fast-lane <commit> --sweep-out <file>          # the sweep job: runs the change's tests (sandbox it)
proofbound review fast-lane <commit> --sweep <file> --answers-out <file> [--base <rev>] [--run-id <id>]   # the verify job
proofbound review fast-lane <commit> --seal <file> [--run-id <id>]   # the seal job: signs only every promise Kept
```

Exit codes: **0** sealed (or answers written), **1** error, **2** not eligible (it goes to a person,
and the output says why), **3** the verifier did not say Kept to every promise (nothing is signed; it
goes to a person, and Now says why), **4** no verifier is independent of the change (spec §4.2).

The seal writes the unit's TESTS and AREA records itself, a v2 verdict per change intent (every
promise SATISFIED), the readiness gate, and `FL-<commit12>.json`, the fast-lane record that holds the
evidence, the answers and the spot-check signature. Commit them with the pull request.
`check`, the pull-request check, the warranty and the bundle then count the review as a
**fast-lane** review (spec §5), never a person's. A person's review of the same commit always governs.

## Run it in CI: three jobs

The sample workflow is two files (spec §4.1):
[proofbound-fast-lane-sweep.yml](proofbound-fast-lane-sweep.yml) runs the sweep, and
[proofbound-fast-lane.yml](proofbound-fast-lane.yml), which holds the secrets, runs verify and seal when
the sweep completes. It is two files because GitHub rejects a workflow whose `workflow_run` trigger
names itself. The jobs run on fresh runners because steps in one job share a filesystem, processes and
the token:

1. **sweep** (`pull_request`, no secrets) runs the change's tests in a nested sandbox (a separate
   user, no network) and uploads the outcome;
2. **verify** (`workflow_run`, the model secret only) fetches the change's git objects without
   checking it out, runs the verifier, and uploads the answers;
3. **seal** (`workflow_run`, the `fl-` key only, the default branch's copy of the workflow and a
   pinned release binary) runs no model and none of the change's code. It re-derives eligibility,
   lane and independence, signs, and pushes the records to the pull request's branch.

Put `proofbound-fast-lane.yml` at the path the policy's `workflow` names and the sweep file beside it.
Every file under `.github/workflows/` is a trust input, so a change that touches either is never
eligible. The two secrets live in two GitHub environments (`fast-lane-model`, `fast-lane-seal`).

**Run on GitHub on 2026-12-08** (a private trial repository on `ubuntu-latest`, with demo keys, the
demo's stub verifier and proofbound built from source at `f9601d9`, since v0.3.2 lacks P9): the sweep
ran in its sandbox on `pull_request`, its completion started verify and seal through `workflow_run`,
the artifacts crossed between the runs, the seal pushed the records to the pull request's branch, and
`proofbound check` on that branch said WARRANTED. That run found and fixed two faults in the sample as
first shipped: the self-naming `workflow_run` trigger (the file was rejected as invalid; now two
files), and the sandbox line (the sandbox user could not execute a binary under the runner's home, and
`sudo` inside the network-less namespace stalled; it now copies the binary to `/opt/proofbound`, drops
to the user with `setpriv` and a clean `env -i`, and passes the run id explicitly). Not exercised there:
the install step from a release (none contains P9 yet), a real model as verifier, environment
protection rules, and pull requests from forks. The demo runs the same three commands locally, each in
its own fresh clone (the verify clone, like the job, checks out no file of the change: HEAD is moved to
it with `git update-ref`).

**What stays trusted** (spec §11): the sweep runs the change's own code, so a malicious change can
game its tests, and a prompt in the change can shape the verifier's answers. Neither can reach the
`fl-` key. Spot checks, the lane closing on any person's Not kept, and the override are what catch it.

## Where you see it

- **Review bench** (`proofbound ui`): a "Fast lane" section lists each fast-lane commit with its
  verifier, family, model, answers and evidence, and **Override: review it yourself**. An override is
  an ordinary review, with the verifier's answers shown beside each question and never pre-selected.
  A Not kept closes the agent's lane.
- **Now**: each spot check the sample selected that no person has checked, and each change the fast
  lane declined, with why.
- **Audit room**: control C13 counts reviews by kind and lists every lane. It is shown only where the
  fast lane is in use. An unchecked spot check is an open exception.
- **`proofbound check <base> --json`** and **`proofbound report agents <base> [--json]`** carry the
  lanes. A v3 warranty names each review's kind (`person`, `fast-lane(fl-…)`); a warranty with no
  fast-lane review stays v2.

<a id="try-it-the-demo"></a>

## Try it

```bash
bash docs/releases/p9/demo-fast-lane.sh            # workdir: ${TMPDIR:-/tmp}/proofbound-fast-lane
PROOFBOUND_DEMO_KIT=openspec bash docs/releases/p9/demo-fast-lane.sh   # on an OpenSpec repository; Spec Kit is the default
```

[demo-fast-lane.sh](demo-fast-lane.sh) clones a small real public repository,
[sstephenson/bats](https://github.com/sstephenson/bats) (the Bash test runner; its own `bin/bats` runs
the demo's tests). Offline, point `PROOFBOUND_DEMO_SOURCE` at a local clone of it. The greeting
feature it adds is synthetic, made for the demo. The demo plays the spec owner, the agent
(`ag-claude`), the three CI jobs and the reviewer (`demo-reviewer`). Every key is a **demo key**
made in the workdir. The verifier `fl-gpt` runs `proofbound-verifier-stub`, a deterministic script
that answers Kept unless an added line echoes a greeting without the name. It costs nothing and is
not a model. Each step asserts its output, and the run ends with `DEMO PASSED`:

1. the policy has `earn_after: 2`; `ag-claude` signs two changes, a person keeps both, and the lane opens;
2. a small, fully caught change is swept, verified and sealed: `check` says WARRANTED, and the
   warranty's kinds name the verdict `fast-lane(fl-gpt)`;
3. a change with an untested part exits 2, "goes to a person";
4. a planted defect (its test agrees with it) is declined by the verifier: exit 3, nothing sealed;
5. a change that edits `.proofbound/tests.json` exits 2 with the trust-input reason;
6. a person overrides step 2's review on the Review bench (through `proofbound ui`'s own HTTP
   endpoints) with Not kept: `check` says NOT WARRANTED (NEEDS_WORK), and `report agents` shows the
   lane closed because a person overrode the fast-lane review.

It needs git, jq, curl, Go (unless `PROOFBOUND_BIN` is set) and the embedded database's port 55432.
Nothing is pushed anywhere.

## Upgrading

A key declared before P9 whose name starts `fl-` or `ag-` is now treated by its prefix: it no longer
counts as a person's key (spec §1). `proofbound init` now leaves `.proofbound/fast-lane.json` tracked.

## Reference

The contract is
[p9-fast-lane-spec.md](../../plans/p9-fast-lane-spec.md) (CLI-INV-148..158 in
[the CLI spec](../../../kernel/internal/cli/SPEC.md), W-INV-16 in
[the warranty spec](../../../kernel/internal/warranty/SPEC.md)). The decision is
`VD-p9-fast-lane-2026-12-07`.

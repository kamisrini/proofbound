# Runnable behavior locks (P13)

[Docs home](../../README.md) · [All features](../r3/README.md#3-what-you-can-do)

Agents rewrite code a person has already proven: a refactor, a port, a cleanup. Re-reading every such
rewrite is what makes agent work expensive to trust. P13 lets a person **lock** an area of code once,
with frozen tests and recorded outputs, and lets Proofbound accept a later agent rewrite of that area
with no person in the loop when the rewrite provably keeps the behavior. It also shows how strong
that proof was.

Proofbound runs the lock and judges the result. **No model is called**, and the cost is CPU time on
your own CI runner.

## Writing a lock

A lock is a file a person commits at `.proofbound/locks/<name>.json`:

```json
{
  "schema": "proofbound.lock.v1",
  "area": ["billing/**"],
  "checks": ["tests/billing/**"],
  "promises": [{"requirement": "BR-001-billing-abc123", "obligation": "O-FR-001"}],
  "build": "go vet ./billing/...",
  "run": "go test ./billing/...",
  "cases": [{"name": "invoice", "run": "go run ./cmd/invoice testdata/order.txt"}],
  "verifiers": ["fl-ci"],
  "workflow": ".github/workflows/proofbound-lock.yml"
}
```

- **`area`** is the code a lock may judge. **`checks`** are its tests and fixtures. A path that
  matches `checks` is never in the area, so tests can sit beside the code.
- **`promises`** are the requirement obligations the lock carries forward. Each must already be
  PROVEN by a person's review. A lock carries a proof forward; it never makes a new one.
- **`build`** must fail on code that does not compile. Otherwise a mutant that breaks the build counts
  as caught.
- **`run`** and/or **`cases`**: `run` must pass. Each case's standard output and exit code must equal
  its recorded `.proofbound/locks/<name>/<case>.out`. Write them with `proofbound lock record <name>`:
  it runs each case twice on the committed code and refuses a case whose output changes between runs.
- **Optional:**
  - `mutants` (10..100, default 30) and `floor_percent` (50..100, default 80);
  - `spot_check_percent` (0..100, default 10);
  - `control_extensions` (extra source extensions where a trailing newline is meaningless, such as
    `".awk"`);
  - `timeout_seconds`;
  - `adopt`, written by `proofbound lock adopt <name>` to take in tests an agent wrote.

Every input to a lock is a person's: the lock file, and each test and recorded output **at the
version a person last committed**. An agent's edit to any of them is ignored, and is listed as such.
`proofbound report locks` shows each lock, what it froze, what is "not part of the lock", its last
result, and its spot checks.

## What a run does

`proofbound lock run` exports the rewrite and lays the person's frozen checks over it. Then:

1. **Baseline.** It runs build, run and cases twice. A difference is FAIL, "unreliable" on the second
   run.
2. **Controls.** It appends a newline to up to 6 source files, which cannot change behavior. If the
   tests notice that, the rewrite is fingerprinting itself, and the result is **FAIL**.
3. **Mutants.** It deletes one line at a time, in an order only the CI key can produce. The share
   caught is the lock's **power**.
4. **The result:**
   - **HELD**: everything passed and power is at least the floor;
   - **FAIL**: a behavior change, named down to the first differing output line;
   - **WEAK**: fewer than 10 valid mutants, no control could be placed, or power below the floor.

A line whose deletion changes nothing observable, such as a log line, counts as not caught. Power is
therefore a lower bound.

## In CI

The sample workflow is in two files, [proofbound-lock-trigger.yml](proofbound-lock-trigger.yml) and
[proofbound-lock.yml](proofbound-lock.yml). It runs three jobs:
- **seed** holds the `fl-` key and runs no code of the change;
- **run** holds no key and runs the change's code in a sandbox: a separate user, with no network.
  The sandbox prints the outcome; the job's own user writes the file, so the code under test cannot
  replace it;
- **seal** holds the key and runs no code. It recomputes everything but the outcome and writes the
  signed `LOCK-<sha12>.json` record. When every lock held, it also writes one ACCEPTABLE verdict per
  intent and the readiness gate.

## What `check` then says

```
a627a06643bb sdd:001-export PASS  reviewed by behavior lock export (held, power 14/14 = 100% ≥ 80%), signed fl-gpt)
```

`check` works out every rule again before it counts a lock verdict. The commit must change only area
files, and no check or trust input. Every lock that applies must have held, with its frozen inputs
unchanged. The record and seed signatures must verify, and the workflow must be a person's version.
The seal commit may hold nothing else. A HELD result must agree with its own counts.

All of this is judged against the default branch at the time of the check, not against the pull
request's own history:
- Inside the pull request, only a commit **signed** by a person counts as that person's. An unsigned
  edit to the lock or a frozen check is an agent's, and is ignored.
- A spot check or a missed-defect mark that stands on the default branch stands for the pull request.
  A pull request that deletes a LOCK record is never accepted by a lock.
- Rule 4's person proof counts only verdicts whose signature verifies against a person key declared
  on the default branch.

Elsewhere:
- P8 still shows the person's proof. A promise whose code changed only in lock-accepted rewrites reads
  "PROVEN, code changed since (behavior lock held: billing)".
- The warranty names the review kind `lock`, with each lock's frozen digest and power.

## A person still governs

- The Review bench lists every lock-accepted change under **Accepted by a behavior lock**, each with
  an override link.
- A person's review of such a change governs. If it finds the change needs work, the lock is marked as
  having **missed a defect**: it accepts nothing, and its earlier acceptances are flagged, until a
  person changes the lock file or a frozen check.
- Spot checks are drawn from the seal's signature at `spot_check_percent`. Two unchecked ones pause
  the lock, and Now lists them.

## Try it

```bash
bash docs/releases/p13/demo-behavior-lock.sh   # builds a repository under $HOME/projects/p13-lock-demo
PROOFBOUND_DEMO_KIT=openspec bash docs/releases/p13/demo-behavior-lock.sh   # on an OpenSpec repository; Spec Kit is the default
```

The demo has two people prove a small billing module and lock it. An agent then rewrites the module
six ways. Each result prints, and the demo ends with `DEMO PASSED`.

## Reference

The contract is
[p13-runnable-behavior-locks-spec.md](../../plans/p13-runnable-behavior-locks-spec.md) (CLI-INV-181..187
in [the CLI spec](../../../kernel/internal/cli/SPEC.md), W-INV-19 in
[the warranty spec](../../../kernel/internal/warranty/SPEC.md)). The decision is
`VD-p13-runnable-behavior-locks-2026-12-10`.

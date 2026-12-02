# Frequently asked questions

Short answers, each linking to where the detail lives. Back to the [docs home](README.md).

## Does Proofbound only work on pull requests?

No. The pull-request check is the one place GitHub enforces it; most of Proofbound runs on your own
machine, on every commit:

| When | What Proofbound does | Where |
|---|---|---|
| While your agent edits | Refuses an edit before `proofbound task start`, and an edit outside the spec's area; logs which session wrote which lines | Claude Code hooks in `.claude/settings.json` ([details](releases/mvp/QUICKSTART.md#when-your-agents-run-in-claude-code)) |
| Every commit, on any branch | Adds the spec claim (`Intent: sdd:<name>`) while a task is active, or refuses a code commit that claims none | git hooks in `.git/hooks/`, written by `init` |
| Any time | `proofbound check <base>`: the same verdict the pull request will get, before you push | terminal |
| Reviewing | `review draft` and `review seal`, or the Review bench in `proofbound ui`: record and sign the review | terminal or browser, local ([tour step 15](releases/r3/DEMO-MANUAL.md#step-15--the-audit-room-audit-the-release-in-a-browser-and-close-the-exception)) |
| Auditing | `proofbound ui` opens the Audit room: who did what, what was reviewed, open exceptions | browser, local |
| Proving | `warranty verify` checks a signed warranty, with no GitHub needed | terminal |
| Pull request | The same check runs in GitHub Actions; with the check required, a red one blocks the merge | GitHub ([quick start step 5](quickstart.md#5-turn-on-the-pull-request-check)) |

The local hooks stop problems as they happen, but they live only in your clone and `git commit
--no-verify` skips the refusal. The required pull-request check is the backstop nobody can skip, which is
why the quick start makes it required.

## My project already uses Spec Kit (or OpenSpec). Do I still run `proofbound init speckit`?

Yes. `init` does not install or set up the spec tool; the word only tells Proofbound which one you
use and where your specs live (`specs/<feature>/spec.md` for Spec Kit). It leaves `.specify/`, your
specs and your spec tool's commands alone. See [quick start step 2](quickstart.md#2-set-up-your-repository).

## Can a pull request deliver only part of a spec?

Yes. A *promise* (an id and one statement, such as `FR-001`) is what a change claims and what a
review judges, whatever spec tool wrote it. Claim only the promises the pull request delivers:

```bash
proofbound task start 001-shop --promises FR-001,FR-002 --as us1
```

Its review decides whether the code keeps those promises only (it still asks whether every promise in
the spec is clear enough to check), and the spec's other promises stay open, shown on the **Promises**
page until a later pull request delivers them. How: [Promises](promises.md). Decision:
[VD-promise-unit-of-claim-68jqbw](decisions/VD-promise-unit-of-claim-68jqbw.md).

## I work alone. Who reviews?

The reviewer can't be the spec's owner or anyone who wrote the code, and your coding agent counts as
a writer. See [Working alone?](quickstart.md#4-declare-the-reviewers-signing-keys) in the quick start.

## Why does the review say "no recorded agent edit" for code my agent wrote?

Proofbound's Claude Code hook logs the lines an agent adds with its Edit, Write and MultiEdit tools.
A file the agent writes through a shell command instead (`cat > file <<'EOF'`, `sed -i`, a script)
is not logged, so its lines read as "no recorded agent edit", the same as lines a person typed. This
is a disclosure, never a block: the review still judges every committed line. If you want those lines
traced, ask your agent to write files with its edit tools. Details:
[For agent work](releases/mvp/QUICKSTART.md#when-your-agents-run-in-claude-code).

## Our spec owner doesn't read code. How do they sign off?

Turn on business acceptance for the spec (`.proofbound/acceptance.json`, see
[the quick start](quickstart.md#business-acceptance-the-spec-owner-signs-off-optional)). The owner
opens an **Acceptance** page with no code on it: each promise, what the technical reviewer decided and
signed, the tests that name the promise, and an AI note. They mark each promise Accepted, Not what I
meant, or Can't tell, and sign. With `required`, the change isn't warranted until they accept it; the
warranty then names both the reviewer and the acceptor. Decision:
[VD-business-acceptance-signoff-z4n8rr](decisions/VD-business-acceptance-signoff-z4n8rr.md).

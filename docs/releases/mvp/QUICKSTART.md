# Your first warranty: use Proofbound on a change

Proofbound is a warranty layer for code written by AI agents. For each commit that claims to implement
a spec, it tells you whether someone other than the agent and its author has checked every promise in
that spec, what the change touched outside the spec's area, and whether its tests notice when its code
is undone, and it gives you a signed file that proves it.

**Set up first:** the [quick start](../../quickstart.md) installs the CLI and sets up your OpenSpec or
Spec Kit repository in about 5 minutes. This page starts after that. All documentation:
[docs home](../../README.md). To see everything on one agent's change first, follow the
[agent demo](../r3/DEMO-AGENT.md).

## 1. Start a task, review it, get a warranty

Before an agent writes code for a change, run `proofbound task start <change-or-feature-name>`:
every commit that changes code then ends with `Intent: sdd:<name>` without anyone typing it, and a
code commit with no claim is refused (`proofbound task stop` when the change is done). Commits that
only touch specs, docs, `gates/`, review records or Markdown need no claim, except a coding agent's instructions (`CLAUDE.md`, `AGENTS.md`, `.claude/`), which count as code. Then have
someone who is not the author review it (`proofbound review draft <commit>`, decide, `review seal`;
or in the browser, `proofbound ui` and the **Review bench** tab, which runs the tests and seals there),
and run `proofbound sync all`. The commit is **PASS** in `proofbound check` when every obligation is
verified and every review is signed by a reviewer's key declared and merged before the pull request
(`proofbound keys init --name <reviewer>`, [quick start step 4](../../quickstart.md)); the reviewer
must be someone other than the spec's owner and the code's writers.
`proofbound warranty export <commit>` then writes a signed `warranty.json` that anyone can check
with `proofbound warranty verify warranty.json --repo <clone>`.

### When your agents run in Claude Code

`init` also wrote `.claude/settings.json` with two hooks (only if you had none; otherwise it prints the
exact JSON to add to yours):
- **While a task is active, an edit outside the spec's area is refused as it is made.** The area is the
  `scope.paths` file in the spec's folder, one pattern per line, committed before the work starts.
  Without it, the hook allows everything.
- **Each edit's added lines are logged** (hashes only, in the repository's git folder), so
  `review draft` can say which Claude Code session wrote each committed line, and name the lines no
  recorded agent edit wrote.

Both help while the agent works, but the agent could get around them through a shell command, so
review still judges every committed line (controls C10 and C12). Commit `.claude/settings.json` so
every clone gets the hooks. `proofbound report agents <base>` then shows how each agent's changes
fared in review.

### Tests that can fail (optional)

Commit `.proofbound/tests.json` with your test command:

```json
{"schema":"proofbound.tests.v1","run":"go test ./...","paths":["**/*_test.go"],"timeout_seconds":600}
```

`review draft` then undoes each part of a claiming commit's code, runs the tests each time, and says
which parts no test noticed. It runs the commit's own code on the reviewer's machine, never in CI.

Step-by-step, with what each command prints: [Release 2 demo hub §4](../r2/DEMO.md#4-use-it-on-your-own-openspec-or-spec-kit-project)
and the [warranty demo](../r3/DEMO.md).

## 2. Every pull request gets a verdict

`init` also writes `proofbound.yml` in the tenant's `.github/workflows/`. On each pull request it installs Proofbound,
runs `proofbound sync all`, then `proofbound check origin/<base>`:

```
Proofbound: NOT WARRANTED (1 of 2 claiming commits verified)
  1f0c9e2a7b3d sdd:001-export BLOCKED  …
  8d4e6a1c2b9f sdd:001-export PASS  2 of 2 obligations verified SATISFIED; 2 of 2 requirement reviews VERIFIABLE
```

The job fails unless every commit that claims a spec is verified, and it fails on any commit that
claims no spec but changes code (listed as `UNCOVERED`). Commits that only touch specs, `gates/`,
`.proofbound/`, `docs/`, Markdown files, `.gitignore` or the Proofbound workflow need no claim. A pull
request with no claims and no uncovered commit passes (set the action's `require-claims: true` to
change that). Make the `proofbound` job a required status check in the branch protection rules, or a
red check can still be merged. The same check runs locally:
`proofbound check main`.

## 3. Attach the proof to a release

```bash
proofbound warranty bundle <previous-release-tag> -o dist/warranties
```

writes one signed `warranty-<commit>.json` per verified commit since that tag, plus `VERIFY.md` (a page
telling a buyer how to check each file themselves), `index.json` and `badge.svg`
(`![proofbound](dist/warranties/badge.svg)` in a README). The page, index and badge are unsigned
conveniences and say so; the warranty files are the proof. Exit 3 means the bundle was written but some
claiming commit is not VALID. Try it locally: `bash docs/releases/mvp/demo-share.sh`. A buyer with
nothing installed can check the warranty files in a browser with `proofbound-verify.html` from the
[release page](https://github.com/kamisrini/proofbound/releases/tag/v0.3.2): it checks signatures
offline against a key fingerprint they got from you separately (SIGNATURE ONLY or INVALID), and
`warranty verify --repo` stays the full check.

## 4. See it run first (from a clone, on Linux or WSL)

`bash docs/releases/mvp/demo-install.sh` needs Go (to build the release archives), GNU tar, and port
55432 free. It builds the archives for all five platforms, then times the user's part: install →
init → spec → claimed commit → independent review → **PASS**. That part took 27 s on 2026-11-20 on a
Linux/WSL machine; the archive build before it took longer with a cold Go cache.

# Production truth (P11)

[Docs home](../../README.md) · [All features](../r3/README.md#3-what-you-can-do)

What happens after deployment is evidence about promises. A deploy job records each outcome as a
signed record on the default branch: a deploy, a failed deploy, a rollback or an incident. A bad
outcome makes the changes since the last good deploy **production suspects**. Their promises read
"PROVEN, suspect in production", and their agents' lanes pause. A person who did not work on a change
**attributes** the outcome to it. Its promises then read **NOT KEPT (production)**, its agent's lane
closes, precedents set from it die, and `check` blocks it with `not kept in production:`. A person
can dismiss a suspect, withdraw an attribution, or re-attribute it. The author, the change's
reviewers, agents and the deploy key never can.

<a id="run-the-payoff"></a>

## Try it

```bash
bash docs/releases/p11/demo-production-truth.sh
PROOFBOUND_DEMO_KIT=openspec bash docs/releases/p11/demo-production-truth.sh   # on an OpenSpec repository; Spec Kit is the default
```

The default run clones `sstephenson/bats` over the network. Set `PROOFBOUND_DEMO_SOURCE` to a local
clone of bats to run with no network:

```bash
git clone https://github.com/sstephenson/bats ~/projects/bats-clone   # once
PROOFBOUND_DEMO_SOURCE=~/projects/bats-clone bash docs/releases/p11/demo-production-truth.sh
```

It ends with `DEMO PASSED`, and every step asserts its own output.

## Set it up in a repository

1. A person commits `.proofbound/outcomes.json`:

   ```json
   {
     "schema": "proofbound.outcomes.v1",
     "environments": ["production"],
     "auto_attribute": false,
     "deployers": ["your-release-bot[bot]"]
   }
   ```

   - `environments`: the environments that count.
   - `deployers`: the GitHub logins or app slugs allowed to create deployments and their statuses.
     Events from anyone else record nothing.
   - `auto_attribute`: leave it `false` unless you trust the deploy source to name the guilty commit.

2. Make an `ops-deploy` key on a safe machine:

   ```bash
   PROOFBOUND_KEY=~/secure/ops-deploy.key proofbound keys init --name ops-deploy
   ```

   Commit only `.proofbound/keys/ops-deploy.pub`. A key whose name starts with `ops-` signs outcome
   records and nothing else, and it never counts as a person.

3. Copy [map-deployment-status.sh](map-deployment-status.sh) to `docs/proofbound/` in your repository.
   Copy [proofbound-outcomes.yml](proofbound-outcomes.yml) to `.github/workflows/`.
   **Read the workflow's header and do every setup step it lists:**
   - an environment that only the protected default branch may deploy to;
   - the `ops-` key and a push credential as that environment's secrets;
   - the push credential is the only bypass actor of "require a pull request". It is never
     `GITHUB_TOKEN`, never the "GitHub Actions" app, and never allowed to force-push.

4. Fetch full history wherever `proofbound check` runs: `fetch-depth: 0`, as the P9 workflows do.

## The commands

```bash
proofbound report outcomes [--json]
proofbound record outcome --kind incident --env production --deployed <commit> --reason "…" --commit
proofbound record attribution <OC-id> --to <commit> --reason "…" --commit
proofbound record dismissal <OC-id> --suspect <commit> --reason "…" --commit
proofbound record dismissal <OC-id> --all --reason "not a code cause: …" --commit
proofbound record withdrawal <AT-id> --reason "…" --commit
```

Incidents and rollbacks from other tools use `record outcome` too, from a person or another job. For
example, an on-call engineer can record an incident by hand with the commit that was running.

Signing works as it does for every Proofbound record: `PROOFBOUND_KEY` points at the signer's key.
Records live in `.proofbound/production/`. They are never deleted or edited, and deleting one from
the tree does not erase it.

## What is not proved, stated plainly

- **Custody is recorded, not proved.** Whoever controls the bot's push bypass, or the `ops-` key, can
  record false outcomes. A false `deployed` record moves the base and shrinks a later suspect range.
  The environment rule and the `deployers` list are the defences.
- **Proofbound shows what was recorded, never "no incidents".** A deploy system that is not wired in
  reports nothing.
- **A solo maintainer cannot clear suspects in their own work.** A second person, or the owner,
  decides.
- **Warranties issued before an attribution stay as issued.** They do not decay yet.
- **PR checks rarely carry the block.** In a PR check the attributed commit is usually in the base,
  so the block mostly shows on release-period ranges. What reaches PRs is the agent's lane: a
  fast-lane verdict stops counting while the lane at the PR's base is paused or closed by production.

## Reference

Spec: [p11-production-truth-spec.md](../../plans/p11-production-truth-spec.md). Decision:
`VD-p11-production-truth-2026-12-09`.

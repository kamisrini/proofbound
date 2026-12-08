# VD-agent-reviewer-on-by-default-d6238a: The agent reviewer is offered by default, and runs only on the reviewer's click

**Status:** Accepted
**Date:** 2026-12-02
**Context:** The agent reviewer (`docs/plans/agent-reviewer-spec.md`, CLI-INV-80..82) was off by
default: it needed a committed `.proofbound/agent-review.json` with `enabled: true` *and* `proofbound
ui --agent-review`, and the bench said nothing when it was off. Walking ScentBid PR 2 (R2-F15), the
owner opened the Review bench expecting the agent to have gone first and found no trace of it. With
AI-written changes too large to read line by line (R2-F17), the first pass is the part of the bench
most reviewers need; hiding it behind two opt-ins means almost nobody sees it.

**Decision:**
1. **On by default.** With no `.proofbound/agent-review.json` in the reviewed commit's parent, the
   agent reviewer is available with the default command (Claude Code headless, no tools, budget
   $1.00, timeout 600 s). `--agent-review` is no longer needed for `ui` or `review agent`.
2. **Runs only on the reviewer's click** (owner, 2026-12-02: "On click"). Nothing is sent on page
   load; the existing warning (it sends the change, spec and test results to the configured agent,
   by default to Anthropic, and may cost money) shows before each run. Not automatic on open.
3. **Turning it off:** a person commits `.proofbound/agent-review.json` with `{"enabled": false}` (the
   project), or runs `proofbound ui --no-agent-review` (one session). Both documented.
4. **An agent cannot change it.** The setting that applies is the version a person last committed
   before the reviewed commit; any later version written, changed or deleted by a commit that names
   a coding agent is ignored, and the bench says so and which version applies (the default when no
   person ever committed one). So an agent can neither change what runs nor turn the reviewer on or
   off. (Code review MED-1: "ignore the agent's file, use the default" would have let an agent undo a
   person's off switch by editing or deleting it.)
5. **When it cannot run** (the `claude` command is not installed, `--bundle`), the bench says why in
   one line and how to fix or turn it off, instead of showing nothing.
6. Unchanged: the agent never decides, seals, signs or counts as the reviewer; a configured command
   is shown word for word and needs a ticked confirmation; `check`, the gate and warranties do not
   read its answer.

**Consequences:** Easy: every reviewer sees the first pass without setup, and the bench always says
whether the agent reviewer is available. Hard: a project that must not send code to a model provider
has to commit the off switch, and a person who clicks spends money; both are said before a run and in
the quick start. Given up: the "off until you opt in" privacy default of the original spec, accepted
because nothing leaves the machine without a click.

**Revisit when:** a user reports code sent without intending to (then a first-run confirmation per
repository), or the default model's cost per review rises above the $1.00 budget.

**Amended 2026-12-07:** planned, not in force: P9 (the earned review fast lane) would let an independent
verifier agent's signed review count for qualifying low-risk changes, visible on the Review bench and
overridable by a person. Until the P9 spec is accepted, item 6 stands unchanged. See
`VD-p8-living-promises-2026-12-07` and `VD-p9-fast-lane-2026-12-07`, which records exactly how far item
6 changes (a verifier agent may seal ACCEPTABLE only inside the fast lane; never NEEDS_WORK).

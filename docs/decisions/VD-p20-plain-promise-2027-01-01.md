# VD-p20-plain-promise-2027-01-01: P20 turns a sentence into a promise, and always asks what the agent must not touch

**Status:** Accepted
**Date:** 2027-01-01

**Context:** A team with no Spec Kit, OpenSpec or Jira reaches a warranty only by writing two files by hand in
the right shape, committing them and starting a task. The owner asked whether Proofbound can work without a
spec for teams. A warranty says promises were kept, so without a written promise there is nothing to warrant.

**Decision:** The owner approved draft 1 of `docs/plans/p20-plain-promise-spec.md` on 2027-01-01, with one addition.

1. **`proofbound promise "<sentence>"`** writes the promise in the repository's own format. The written promise
   stays; knowing the files goes.
2. **A yes at a terminal also commits it**, before the code. Without a terminal it prints the command for a person.
3. **Naming the files a change may touch stays optional.**
4. **What the agent must not touch is asked every time, and "none" is an answer** (owner: "we always need files
   agent can't touch, there may be none, but this questions needs to be part of process"). The answer is
   committed with the promise. The Jira import asks it too. A spec written by hand is told when nobody answered.

Rejected:
- **A team warranty with no promise.** It could say only that the agent stayed inside some files.
- **A missing answer that blocks.** Every change made before this has none.
- **Letting a flag or an agent answer.** A question nobody has to read is not part of the process.

**Consequences:** A team can start from a sentence. The accepted costs: one more question for each change, which
people may learn to answer "none"; and Proofbound makes a commit on a person's behalf for the first time outside
`git commit` itself.

**Revisit when:** most answers are "none" in repositories where reviews keep finding files nobody asked to change.

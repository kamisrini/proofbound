# VD-p21-agent-read-tickets-2027-01-01: P21 lets the agent read the ticket and a person agree to the promises

**Status:** Accepted
**Date:** 2027-01-01

**Context:** P18 reads Jira itself: a token for each person, Jira Cloud only, one tracker. The owner does not like
that import and expected MCP. A coding agent connected to a tracker through MCP already reads the ticket, with a
login its user approved. Nobody had put that choice to the owner before P18 was built.

**Decision:** The owner approved draft 1 of `docs/plans/p21-promises-through-the-agent-spec.md` on 2027-01-01, with both
recommendations.

1. **The agent reads the ticket and writes a draft; a person agrees** with `proofbound promise --from <ticket>`.
   Proofbound contacts no tracker and holds no login.
2. **The screen says Proofbound has not read the ticket,** because a model passed the words on and may have
   changed or missed some.
3. **The P18 import stays, as the second way,** for a team that needs the exact words. The guides lead with this one.
   Whether to remove it is decided after one real ticket through MCP.
4. **It does not ask how many criteria the ticket has.** The notice is enough to start with.

Rejected:
- **Proofbound as an MCP client.** It would need a login again, and a browser sign-in to build and keep.
- **Removing P18 now.** It is the only way that copies the words exactly, and no real ticket has been tried either way.
- **Both ways as equals in the guides.** Two answers to one question.

**Consequences:** Any tracker the agent can read works, a company's own server included. The accepted cost: the
agent that does the work also says what the work is, and only a person who opens the ticket can see what it missed.

**Revisit when:** one real ticket has gone through, or reviews find promises that differ from their ticket.

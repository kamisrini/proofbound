# VD-p18-jira-promises-2026-12-30: P18 makes Jira a third source of promises, beside OpenSpec and Spec Kit (a person confirms promises drafted from a story; the confirmed text lives in git, and everything after it is unchanged)

**Status:** Accepted
**Date:** 2026-12-30

**Context:** A warranty needs promises, and Proofbound reads them only from OpenSpec and Spec Kit. Many
teams, the owner's own projects among them, write what they want in Jira and have neither tool. For
them Proofbound asks for a new way of writing requirements before it gives anything back. A Jira
ticket differs from a spec file in three ways that matter here: it is outside git, anyone can edit it at
any time, and its criteria are often vague, missing or kept in a field each company names itself.

**Decision:** The owner said "we are better off adding jira to this list openspec, speckit" and then
"yes" to recording it and drafting the spec (2026-12-30). The shape is the agent's recommendation,
recorded for the owner to amend:

1. **A story is a change; its acceptance criteria are its promises.** Epics and any level between are
   groups that roll their stories up. Sub-tasks are not read. A bug can name the promise it broke.
2. **Git stays the record.** What counts is the promise text a person committed before the code, never
   the ticket as it reads today. A later edit in Jira is reported as a difference to agree on again.
3. **A person confirms every promise.** A model may draft the wording and point out what is vague. Its
   draft is never a promise, and nothing is filled in silently.
4. **The import writes the format the repository already uses** (Spec Kit's or OpenSpec's), so claims,
   review, acceptance, `check` and warranties do not change. A repository with neither gets Spec Kit's
   layout, with no Spec Kit installed.
5. **Read-only toward Jira.** Writing a link back to the ticket is a later, separate opt-in.
6. **No code until the spec is settled against a real ticket** (`DEF-TICKET-WARRANTY-TRIAL-001`) and the
   owner approves it.

Rejected:
- **Replacing Jira.** Every team, report and manager would have to move at once.
- **Reading Jira live at check time.** A verdict would change when someone edits a ticket, would need a
  login to verify, and could not be checked years later.
- **A separate Jira record kind through the whole kernel.** Everything downstream would need a third
  path for the same data.
- **Turning tickets into promises with no confirmation.** A guess nobody agreed to would be warranted.

**Amended 2027-01-01** (owner): point 3 is narrowed. Acceptance criteria become promises as worded, with no
confirmation of each, because the team agreed to them when the ticket was written. A model reads the
comments and suggests what looks like a promise or a change to one; a person answers each suggestion, and can
add a promise by hand. The person still makes the commit that records the list.

**Consequences:** A team on Jira can reach a warranty without learning a spec format. The accepted costs:
- Proofbound holds a credential for the first time beside GitHub's, and talks to a service each company
  sets up differently.
- Promise text from a ticket is copied into the repository, where everyone with the repository reads it.
- An import is a copy: until someone runs the comparison, a ticket edited after it goes unnoticed.

**Revisit when:** the ticket trial shows the requester learns nothing the ticket did not say; real
stories turn out to have no usable criteria; or a team needs Jira Data Center or another tracker.

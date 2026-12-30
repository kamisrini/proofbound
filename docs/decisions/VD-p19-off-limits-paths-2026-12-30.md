# VD-p19-off-limits-paths-2026-12-30: P19 adds a list of what a change must not touch, beside scope.paths (both options stay; off limits wins)

**Status:** Accepted
**Date:** 2026-12-30

**Context:** A spec's area is an allow-list: `scope.paths` names the files a change may touch. The owner
pointed out that a developer cannot know those files before the work is done, so teams will skip the file
or write one too broad to catch anything. They do know what must not be touched: payments, sign-in,
migrations, release settings. Today only a Quick Task takes such a list (`--not`).

**Decision:** The owner first said the list should be what can't be touched, then settled it: "we need
both options" (2026-12-30).

1. **An off-limits list joins `scope.paths`; neither replaces the other.** A project can use either, both
   or none.
2. **It is written once for the project** and applies to every change. A spec can add to it, never
   subtract from it.
3. **Off limits wins.** A path on both lists is outside.
4. **Same consequence as today's area:** the lines are named and a reviewer who did not write them
   accepts each with a reason or rejects it. It is a question for a person, not a ban.

Rejected:
- **Replacing `scope.paths`.** Where the files are known, as in a small fix, an allow-list is stricter,
  and repositories already use it.
- **`!` lines inside `scope.paths`.** That list is per spec, and older versions would read the file as
  invalid.
- **An absolute ban with no way through.** Real work sometimes needs one of these files.

**Consequences:** A team gets a useful fence from one short file. The accepted costs: two lists to
explain, and an off-limits list catches only what someone thought to name; an unasked change anywhere
else is still for the reviewer to notice.

**Revisit when:** teams that adopt it accept most of the lines it names without reading them.

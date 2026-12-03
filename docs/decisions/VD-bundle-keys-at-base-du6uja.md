# VD-bundle-keys-at-base-du6uja: A release bundle judges keys at its own base, and says which commit to bundle from

**Status:** Accepted
**Date:** 2026-12-02
**Context:** Walking ScentBid (R2-F19), a first release bundle from the last release made before
Proofbound was set up read 0 of 8 VALID: `warranty bundle <base>` judges every review key (and
acceptance key) at the bundle's base, as `check` does for one pull request (CLI-INV-98), and the
reviewer's key was declared after that base. A new user's first release bundle hits this. The proposed
fix, judging each change at its own pull request's base, needs pull-request boundaries, and a bundle
has only git history: a rebase-merge, or a fast-forward of a branch holding its own merge commits,
can make a key added inside a pull request look like it came before it, so an author could approve
their own change in the bundle.

**Decision:** Keep the rule: a bundle counts a key only when it is declared, with the same public key,
at the bundle's base and at HEAD. When an entry is blocked by a key declared inside the range, the
bundle keeps the reason and adds one line per blocking key, naming the first-parent commit that last
declared, changed or removed it (or saying none declares it), then, only when a later base would count
every blocking key, one command to bundle from the newest of those commits (CLI-INV-122). The quick start says a first
release bundle starts at or after the commit that declared the keys. Owner, 2026-12-02: "Keep rule,
explain" over judging each change at its pull request's base (unsafe as above) and an explicit
`--keys-from <ref>` option (a new trust setting the issuer could misuse).

**Consequences:** A bundle stays self-contained: what it proves needs no trust in how the history was
merged or in a CI run nobody can replay. The cost: a release whose range includes the commit that
declared a reviewer's key cannot be one bundle; the first bundle after adopting Proofbound starts at
the key commit, and work before it is not in any bundle. A key replaced mid-release does the same.

**Revisit when:** a customer needs one bundle across a key declaration or rotation, or pull-request
boundaries become provable from the repository (for example signed merge commits by a declared key).

# Identity comes from the signing key: the warranty's issuer, acting in another role in the browser, and the browser's commits

Spec for findings R2-F24 and R2-F26 (`notes/journal/2026-12-05.md`), found walking ScentBid's PR 2
browser-first. Owner, 2026-12-05: "go with your recommendations for all above. lets build"; the
recommendation was one spec, "identity comes from the key", for the issuer, roles in the browser and
who the browser commits as. Invariants CLI-INV-129..132 in `kernel/internal/cli/SPEC.md`, W-INV-15 in
`kernel/internal/warranty/SPEC.md`.

**The principle.** Who a person is, to Proofbound, is the name their signing key is declared under in
`.proofbound/keys/` (W-INV-3). Git's `user.name`/`user.email` is a label anyone can set; three places
used it where the key should decide. **What the tool proves is keys, not people**: one person holding
two declared keys can sign as both, today with `PROOFBOUND_KEY` and after this with the page's switch.
Independence (C8, CLI-INV-98, W-INV-10, CLI-INV-117) stays between keys; §2 makes it visible when one
page holds keys of more than one role, and never hides it.

## 1. A warranty's issuer is its key's declared name (R2-F24, CLI-INV-129, W-INV-15)

**Problem.** `buildWarrantyAfter` sets the signed `issuer` from `git config user.name`
(`warranty.go:319`). ScentBid's warranties, signed by the spec owner's key, read "Issued … by
scentbid-dev" (the writer). No invariant governs the field; `R3-warranty-export-spec.md` said
"declared name".

**Rule.**
- Every warranty build (`warranty export`, `warranty bundle`, the browser's Issue) sets `issuer` to the
  name the **signing** key is declared under at HEAD (the reverse lookup `localActor` does). The key
  must already be declared at HEAD (W-INV-6); declared under more than one name, the build is refused
  with the browser's words ("declared under more than one name (…); keep one").
- **W-INV-15.** When a warranty verifies (VALID or UNREVIEWED), its signing key is declared at the
  clone's HEAD (W-INV-6), so the issuer is **confirmed** exactly when that declaration is under
  `KeyName(issuer)` (one of its declarations, when it has several), and **unconfirmed** otherwise (a warranty from before this change carrying a git
  name, or the signing key declared under another name). `warranty verify` appends ` issuer=<name>` to
  its VALID or UNREVIEWED line (last, after `accepted_by=`), and ` issuer_unconfirmed` after it when
  unconfirmed. The release page shows **Issued** `<at> by <issuer>` and, with `--repo`, "· its key is
  declared for <issuer> in the clone" or "· issued under a name the clone does not declare for its
  key"; without `--repo` (SIGNATURE ONLY), no suffix. The issuer stays informational: it never changes
  VALID, UNREVIEWED or INVALID.
- The `Body` comment (`warranty/warranty.go`: "nothing in a repository can confirm them") is amended:
  the issuer can now be confirmed by W-INV-15; issued-at and the repository hint still cannot.

## 2. Acting in another role in the browser (R2-F26, CLI-INV-130, CLI-INV-131)

**Problem.** The page signs with one key, read from `PROOFBOUND_KEY` or the default location when it
starts. To act as someone else (a spec owner accepting, after reviewing as the reviewer), a person stops
the page and starts it again with another key, and gets a new link.

**Rule (CLI-INV-130, the keys and the switch).**
- `proofbound ui` takes `--key <file>`, repeatable: private keys this person may act with besides the
  default key (`PROOFBOUND_KEY` or the default location, as today). `ui --bundle` refuses `--key`.
- The offered keys are worked out **on every request**, as `localActor` is today: each file is loaded
  with `LoadKey`'s checks (one that fails is named once in the terminal and on the page's notice, and
  skipped), keys are de-duplicated by fingerprint, and a key is offered only when it is declared under
  exactly one name at HEAD.
- **The acting key** is the one chosen with the switch; before any choice, the default key when it is
  offered, else the first offered `--key` in the order given. The choice is a POST `/act/actor` (same
  Host, token cookie and Origin rules as every act) naming a fingerprint; it is kept in a cookie named
  per port like the token's (`HttpOnly`, `SameSite=Strict`) holding that fingerprint. A cookie naming
  a key that is not offered (any more) makes the page read-only, with CLI-INV-92's box saying so
  ("the key you chose, <fpr>, is no longer offered: choose again"); it never falls back silently to
  another key.
- **Every act states who it acts as.** Every POST under `/act/` carries the fingerprint the page was
  rendered with; when it is not the acting key's, the act is
  refused (409, "you switched to <name> in another tab: reload this page").
- **A draft is sealed as the acting reviewer.** The local draft is one per commit, so decisions saved
  while acting as A could be sealed after a switch to B: the seal (and its preview) stamps the draft's
  reviewer from the acting key, and when the saved draft names another reviewer the preview says
  "these decisions were saved as <A>; sealing signs them as <B>".
- The top bar shows **Acting as** `<name> · key <fpr>` and, with more than one key offered, the list to
  switch between them, each with its roles **for this period**: "spec owner of <specs>" (owner by
  `KeyName` in `.proofbound/sdd-profile.json` at both the base and HEAD, as CLI-INV-117), "writer of
  <changes>" (the author, an agent, a co-author or the verified signer of a claiming commit, by C8's
  roles), and "may review <changes>" for the changes it is independent of. When the offered keys hold
  more than one role for the same change (owner and writer, owner and reviewer, writer and reviewer),
  the top bar says: "this page holds the keys of <names>: anything signed here is signed at one
  machine"; the terminal says the same at start whenever more than one key is offered (it has no
  period yet). Key files not offered are listed on the page and in the terminal.
- **Roles are assigned in git, not in the browser.** Spec owners (`sdd-profile.json`) and keys
  (`.proofbound/keys/`) are committed and count only once on `main` before the pull request they apply
  to (CLI-INV-98, `VD-bundle-keys-at-base-du6uja`). The roles list links to the quick start's section
  on declaring keys; the browser never edits them.

**Rule (CLI-INV-131, everything uses the acting key).** Every check that names the viewer (who may
review, accept, issue, sign an outcome: CLI-INV-47, 77, 78, 89, 92, 117), every signature the page makes
(seal, outcome record, acceptance, and Issue's warranties and bundle: `bundleCompute` and
`buildWarrantyAfter` take the private key instead of reading `KeyPath()`), and the Audit room's C3
(CLI-INV-38: "not checked here: this machine signs as …" judged for the acting key) use the acting key.
The page's compute takes the acting key's fingerprint, and the compute cache's key includes it
(CLI-INV-101), so a switch never shows another person's C3. The terminal commands are unchanged.

## 3. The browser commits as the person who signed (CLI-INV-132)

**Problem.** The page's own commits (a sealed review, an issued release, a signed outcome record:
`commitPaths`, `writeAndCommit`) carry the clone's git identity, so a review signed by kamisrini's key
in a clone whose `user.name` is the agent's is committed as the agent's. These are records-only commits:
no check judges them as claiming commits, so this is honest attribution (and C9's disclosure), not
independence.

**Rule.**
- Those commits run `git -c user.name=<n> -c user.email=<e> -c author.name=<n> -c author.email=<e>
  -c committer.name=<n> -c committer.email=<e> commit …` (the `-c` options before the subcommand, so
  configured `author.*`/`committer.*` cannot override them; `GIT_*` variables are already stripped,
  `repositoryGitEnv`). `<n>` is the acting key's declared name. `<e>` is the clone's configured
  `user.email` when `KeyName` of its local part is `<n>`, else `<n>@users.proofbound.invalid`
  (`.invalid` is reserved: the address claims nothing; its local part is the name, so CLI-INV-57's
  e-mail rule sees the same name).
- The commit keeps its signature only when the clone signs with the acting key: `gpg.format=ssh` and
  `user.signingkey` a regular file that `sameOpenSSHKey` matches to the acting key (as `keys git-sign`
  writes); in every other configuration it runs with `-c commit.gpgsign=false`, and the act's answer says
  "committed unsigned: this clone signs commits with another key" (only when `commit.gpgsign` is on). A branch that requires signed commits
  then refuses the push, which is the truth about it.
- Commits the person makes in the terminal are untouched. Hooks run with these values set.
- Known interaction: a squash merge on GitHub adds `Co-authored-by:` for each author it squashes, so the
  reviewer becomes a co-author of the squashed claiming commit. Squash merges already break warranties
  (the reviewed commit is not an ancestor of HEAD); nothing new is fixed here.

## Contracts this changes
- New: CLI-INV-129 (§1 issuer), CLI-INV-130 (§2 keys and switch), CLI-INV-131 (§2 the acting key
  everywhere), CLI-INV-132 (§3 commits), W-INV-15 (§1 confirming the issuer).
- Amended: CLI-INV-38 (C3 judged for the acting key), CLI-INV-92 (the top bar shows "Acting as <name>"; the
  read-only box says "viewing as <the chosen key's name, else the git name>, read-only" and the chosen
  key's problem), CLI-INV-101 (the
  cache key includes the acting fingerprint), W-INV-2 (a key declared under several names is refused for a build), the `Body` comment.
- Docs whose `warranty verify` VALID line is quoted: `docs/releases/r3/DEMO-MANUAL.md`,
  `docs/releases/mvp/QUICKSTART.md`, `docs/releases/r3/DEMO-AGENT-LIVE.md`, `docs/releases/r3/DEMO.md`,
  `docs/plans/R3-warranty-export-spec.md`, updated to the new line.

## Non-goals
- Editing roles or keys in the browser (§2 says why).
- The Acceptance page committing its file (it writes it; the spec owner may have no checkout of the
  branch, CLI-INV-118).
- Accounts, logins or a server: the page stays local, one person's keys on one machine. Proving that two
  keys are two people is out of reach for a local tool; §2 discloses it instead.

## Test derivations
- §1: a build by a key declared as `owner` carries `issuer: owner` whatever `user.name` is (the old code
  fails: positive control); a key declared under two names is refused; `warranty verify --repo` prints
  `issuer=owner` and no `issuer_unconfirmed`; a body whose issuer is a git name with no declaration, and
  one whose signing key is declared under another name, print `issuer_unconfirmed` and stay VALID; the
  release page shows the matching words, and none without `--repo`.
- §2 (CLI-INV-130): `ui --key` with a second declared key offers both, de-duplicated, with roles for the
  period (an owner, a writer, a "may review"); a mode-0644 key is skipped with a message; an undeclared
  key is not offered; with only `--key` usable, it is the acting key; switching makes the page act as it;
  a stale cookie makes the page read-only, never another key; an act carrying the old fingerprint after
  a switch is refused 409; a switch POST without the token or from another origin is refused; `ui
  --bundle --key` is refused; the one-machine notice appears when the keys hold two roles of a change;
  with no `--key`, the page is unchanged.
- §2 (CLI-INV-131): after switching to the second key, Issue's bundle and every warranty in it are
  signed by the second key with `issuer` its name (signing with the default key fails: positive
  control); the Acceptance page signs as it; C3's "not checked here" names it, served fresh after the
  switch (the cache keyed without the fingerprint fails: positive control).
- §3: a bench seal in a clone whose `user.name` is the writer commits with the acting reviewer's name as
  author and committer (the old code fails: positive control), also with `author.name` configured; the
  e-mail is the configured one when its local part is the name, else `<name>@users.proofbound.invalid`;
  with `commit.gpgsign` and another key, the commit is unsigned and the answer says so; with `keys
  git-sign` for the acting key, the commit is still signed (neutral control).

## Spec review (non-author, 2026-12-05): NEEDS_WORK, revised
H1 Issue signed with the default key after a switch: CLI-INV-131 makes every page signature use the
acting key. H2 "replaced owner.pub, still VALID" was impossible (W-INV-6): W-INV-15 is now "declared under
`KeyName(issuer)`" with reachable unconfirmed cases. H3 C3 and the cache were the default key's: the
compute and cache key take the acting fingerprint. M1 tabs and stale cookies: every act carries its
fingerprint (409 on mismatch), a stale choice is read-only. M2 `author.*`/`committer.*`: all six keys
passed. M3 "signs with another key" defined by `gpg.format=ssh` + `sameOpenSSHKey`, with a neutral
control. M4 keys, not people: stated, and the one-machine notice. M5 roles for the period (writer, owner,
may review). M6 per-request loading, de-duplication, the initial key, the read-only box, `--bundle`.
LOWs: §3's rationale reworded (L1), squash noted (L2), page words for every case (L3), the verify line
position and docs (L4), amendments listed (L5), the e-mail comparison and why it is safe (L6), `-c`
before the subcommand and hooks (L7).

**Round 2 (2026-12-05): PASS.** Six LOWs, folded in: every POST under `/act/` carries the fingerprint;
a draft is sealed as the acting reviewer (preview warns when saved as another); the unsigned message only
with `commit.gpgsign` on; W-INV-15 with a key under several names; the build refusal amends W-INV-2 and
two more docs quote the VALID line; CLI-INV-92's wording.

## Code review (non-author, 2026-12-05): NEEDS_WORK, fixed
H1 a seal on a project with declared tests runs as a background job whose context had no acting key, so
"review, switch, seal" failed there: every job now runs with the request's acting key (`jobContext`).
M1 a stale choice signed with the machine's key in `signingKeyPath`: it now refuses. M2 key files not
offered were not on the page: they are listed, and a machine key that exists but is refused is said. M3
the one-machine notice fired for any two keys: only for two different roles of one change (two
reviewers are no conflict). LOWs fixed: the UNREVIEWED line ends with the issuer (L1), the quick start is
a link (L2), the issuer words only for rows that verify (L3), `~/` in `user.signingkey` (L4), no key work
for `/static/` and the declared keys read once per request (L5). L6's test gaps partly closed (an
unknown fingerprint, only a `--key` usable, the writer and notice cases, committer config); the rest are
recorded in `DEF-R2-IDENTITY-LOWS-001`.

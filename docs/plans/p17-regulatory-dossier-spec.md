# Spec: the regulatory dossier (P17)

**Status:** draft 3, 2026-12-15, final. Round 1 (non-author) returned NEEDS_WORK: 3 HIGH, 11 MED, 8 LOW;
all are folded in, marked "r1". Round 2, the last (Law 11), returned NEEDS_WORK: 2 HIGH, 6 MED, 8 LOW. Its
HIGHs and MEDs are folded in, marked "r2", with LOWs 1, 2, 4 and 6; the other LOWs are in
`DEF-P17-SPEC-LOWS-001`. The one code round (non-author) returned NEEDS_WORK: 3 HIGH, 3 MED, 7 LOW; all are
fixed and the rules it changed are marked "c1". No round follows it (Law 11), so the fixes rest on their
tests and a mutation check.
Decision: `VD-p17-regulatory-dossier-2026-12-15`. Intent: `CI-regulatory-dossier-n5c8hq` (implements
`BR-regulatory-dossier-x7d2mf` O-1, O-2). DoD: [ROADMAP.md](../../ROADMAP.md) "P17".
**Contract rows (proposed):** CLI-INV-204..209 in [the CLI spec](../../kernel/internal/cli/SPEC.md).

**Builds on:** the framework map (CLI-INV-65, `frameworks.go`), the audit transcript (CLI-INV-38,
`audit.go`), the warranty bundle (CLI-INV-28..30, `bundle.go`) and signed records (`acts.go`).

## 0. The problem and the boundary

A maker of software sold in the EU must hold technical documentation that covers a list the law gives.
Part of that list is about how the software was developed and checked. A team whose agents write code
has that part in Proofbound's record, spread over an audit, warranties and reviews. The dossier puts it
under the law's own list, signed, in a folder that can still be checked years later.

**What it is not:**
- **Not a statement of compliance.** No text of ours says complies, compliant, conforms, satisfied,
  fulfilled or met about a legal point. The only exceptions are the denials in `dossierDenials`, a fixed
  list in the code ("It does not say that any legal requirement is met." and the like). Text quoted from
  the repository (a commit subject, an outcome's reason) is the repository's own and is shown as such
  (r1 L2).
- **Not the technical documentation.** It is input to it. Most points are the maker's to write.
- **Not legal advice.** The mapping is the maintainer's reading of the texts. Every dossier says so.
- **Not the Audit room's evidence pack** (CLI-INV-90), an unsigned zip of raw records.

## 1. The laws, as read

Read on 2026-12-15 from the Official Journal texts (Publications Office, CELEX 32024R2847, 32024R1689,
32026R1744). The code holds this as one table, each with the as-of date.

| Law | Text | List used | Dates stated |
|---|---|---|---|
| CRA | Regulation (EU) 2024/2847 | Annex VII points 1(a)–(d), 2(a)–(c), 3, 4, 5, 6, 7, 8 (13 points) | applies from 11 December 2027, Art. 14 reporting from 11 September 2026 (Art. 71(2)); keep the documentation at least 10 years after placing on the market or for the support period, whichever is longer (Art. 13(13)); microenterprises and small enterprises may use the Commission's simplified form once it is adopted (Art. 33(5)) (r1 M1) |
| AI Act | Regulation (EU) 2024/1689 as amended by Regulation (EU) 2026/1744 | Annex IV points 1(a)–(h), 2(a)–(h), 3, 4, 5, 6, 7, 8, 9 (23 points); Art. 17(1)(a)–(m) (13 points) | high-risk systems: 2 December 2027 (Annex III), 2 August 2028 (Annex I, Section A) (Art. 113); keep the technical documentation and the quality-system documentation 10 years after the system is placed on the market or put into service (Art. 18(1)); SMEs, start-ups and small mid-caps may use the Commission's simplified form once it is established (Art. 11(1)) and some SMEs a simplified quality system (Art. 63(1)) (r1 M1, L1) |

Who each law concerns is stated once at the top: the CRA for manufacturers of products with digital
elements; the AI Act's list only for providers of a **high-risk AI system**, and not for a system that is
high-risk only through a product under Annex I **Section B** (machinery among them since the 2026
amendment), to which Art. 2(2) applies almost none of the Act (r1 M1, r2 L6). A coding agent used to
write software does not make that software a high-risk AI system (framework-map-spec §2).

## 2. The mapping

### 2.1 The CRA joins the framework map

`frameworks` gains a fifth entry, `EU CRA`. `frameworkMap` gains:

| Control | CRA criterion | Reason |
|---|---|---|
| C1 | Annex VII(2)(a) | evidence toward development information: which claimed changes have a recorded readiness gate |
| C2 | Annex VII(2)(a) | evidence toward development information: code changes made with no spec are listed |
| C5 | Annex VII(2)(a) | evidence toward development information: every commit of the range is classed |
| C6 | Annex VII(2)(a) | evidence toward development information: changes to the signing keys, the workflow and the gates are listed |
| C7 | Annex VII(2)(a) | evidence toward design information: whether each claimed spec was committed before its code |
| C8 | Annex VII(2)(a) | evidence toward development information: each change's reviewers are compared with its author, agents and spec owner |

Nothing maps to Annex VII(2)(c) or (6), and the dossier says so beside them:
- **(2)(c)** asks for the production and monitoring processes and the validation *of those processes*; a
  gate per change validates neither (r1 M4).
- **(6)** asks for tests that verify the *cybersecurity* requirements; C11 shows only that tests notice
  undone code (r1 M3, the same refusal as framework-map-spec §6 F2).

The AI Act rows gain three entries, each worded as partial (r1 M5): C7 and C12 to **Annex IV(2)(a)** (the
methods and steps of development: spec before code; which recorded agent sessions wrote which lines),
and C11 to **Annex IV(2)(g)** (a signed record of which parts of a change the tests notice). The AI Act's
version string becomes "Regulation (EU) 2024/1689, as amended by Regulation (EU) 2026/1744".

Because the map feeds the Audit room page, the transcript (`maps_to`) and `FRAMEWORK-MAP.md`, all three
change. As in framework-map-spec §4, an older transcript's digest is never re-derived, so nothing signed
breaks. This amends CLI-INV-65's row (five frameworks; C1..C12) (r1 L8).

### 2.2 The points

`dossierPoints` (a new file, `dossier_points.go`) is the list of §1, in the law's order: `{law, ref,
asks, when, criteria, supply}`.
- `asks` is a short summary in our words, never a quotation.
- `when` is the law's own condition where a point applies only sometimes: hardware (CRA 1(c)), a reasoned
  request from an authority (CRA 8), a component of a product (AI 1(f)), pre-determined changes (AI
  2(f)) (r1 M6). CRA Annex VII and AI Act Annex IV ask for their points "as applicable"; Art. 17(1) asks
  for "at least" its points, in proportion to the provider's size (Art. 17(2)). The page says both (r2 M4).
- `criteria` names the `frameworkMap` criteria that belong to the point. A point's controls are looked
  up from the table through them, so no control is named here (Law 2).
- `supply` says what the maker must supply. It is never empty, also where Proofbound has evidence.

The AI Act criterion "Art. 11 and Annex IV(6)" belongs to point Annex IV(6). Every CRA and AI Act
criterion in `frameworkMap` belongs to exactly one point, and a test checks both directions.

**What counts as evidence** (r1 H3). `computeAudit` records for each control how many changes it has a
good answer for, in a field that never enters the transcript (`auditControl.good`):
- C1 the passed claims, C3 the VALID warranties, C7 the specs found in the parent, C8 the independent
  reviews, C10, C11 and C12 the changes their count calls good;
- C2, C4, C5 and C6 also hold for a range with no work under a spec, or with one claim that failed, so
  they count the passed claims, as C1 does (r2 M1);
- a claim not kept in production (§3) is taken out of C1 to C6.

A point then reads, for a given range:
- **evidence**: some control of it has a good answer for at least one change;
- **only exceptions**: none has, and at least one is an EXCEPTION;
- **no evidence in this range**: it has controls, and neither of the above;
- **not from Proofbound**: no control maps to it.

## 3. `proofbound dossier build <base> [--for cra|ai-act] [-o <dir>]`

`--for` limits the points to one law; the default is both. `-o` defaults to `dossier`.

**It refuses, writing nothing (exit 1), when:**
- the folder exists and is not empty, or `gates/` or `.proofbound/keys/` differ from HEAD (as the
  bundle does);
- `<base>` is not an ancestor of HEAD, or is HEAD (the range holds no commits);
- this machine's key is not declared under exactly one name at HEAD (`localActor`'s reasons), or is not
  the same key under that name at `<base>` (r1 H1; as for an attestation, a key added in the range cannot
  sign for it);
- that name is a machine key (`ag-`, `fl-`, `ops-`): a person signs a dossier (r1 M9);
- the signer reviewed a change in the range that passes: a warranty's issuer cannot be its reviewer, so
  those changes would read as unwarranted. The refusal names the commits and the way out: a declared key
  that reviewed none of them, another person's or a second key kept only for issuing, declared in a commit
  before the base. So two people who review each other can build one (r1 M8, r2 M5);
- the ledger's sync fails. Build runs `sync all` first, as the Audit room does, so it never signs a stale
  record (r1 M7);
- HEAD moved while it computed: the audit's, the bundle's and the repository's HEAD must agree at the end
  (r1 L6);
- a file it would write is larger than `dossier verify` reads (4 MiB for `index.json` and a warranty, 64
  MiB for any other) (r1 L5).

**Production truth** (r2 H1). `check` blocks a reviewed claim that a signed record says failed in
production (CLI-INV-173). Since 2026-12-15 (`DEF-BUNDLE-PRODUCTION-001`) the bundle and the audit do too:
the index lists it BLOCKED and C1 as an exception. Build takes that answer, judges it again as `check` does,
with the spec owners from the ledger and once more from git alone. A claim either judgment blocks is not
counted as verified or as evidence, is listed on the page under "Claims not kept in production" with its
reason, and makes build exit 3.

**It writes**, atomically as the bundle does, one flat folder:

| File | What it is |
|---|---|
| `DOSSIER.md` | the page a person reads (§3.1) |
| `dossier.json` | the same content for machines: schema, base, head, the laws, the points with their state and controls, every control's answer, the exceptions |
| `audit.json` | the canonical audit transcript with HEAD's committed outcomes attached, the bytes the Audit room serves as its transcript |
| `index.json`, `VERIFY.md`, `badge.svg`, `warranty-*.json` | exactly the files `warranty bundle <base>` writes, so `proofbound ui --bundle <dir>` opens the dossier too |
| `manifest.json` | signed: `schema` `proofbound.dossier.v1`, `base`, `head`, `for`, `version` (Proofbound's), `files`, `by`, `key`, `at`, `signature` |

`files` is a string field holding canonical JSON of `{name: sha256}` for every other file, so the
manifest is an ordinary signed record (`signRecord`, `verifyRecord`).

**Exit codes:** 0 when written, every claim is verified and every exception has a verified outcome; 3
when written and something is open (the last line counts what); 1 nothing written; 2 usage.

### 3.1 DOSSIER.md

In this order:
1. the range, the head's date, who signed, and the counts: commits, claims verified and, of those, how
   many by a person (every verdict of the warranty is a person's), with a fast-lane verifier, with a
   behavior lock, and through a later review that covers them (r1 M9), and exceptions open;
2. a limit block: what it is not (§0), the as-of date; that the control answers, the exceptions and this
   page's text are the signer's statement, while the warranties can be checked by anyone; and that
   `VERIFY.md` and `index.json` call themselves unsigned because they are when alone, and are covered by
   `manifest.json` here (r1 L7);
3. per law: who it concerns, its dates, how long to keep the documentation, the simplified forms;
4. **"Points Proofbound has evidence toward in this range"**. Per point: what the law asks; a table headed
   **"Proofbound's own checks (not the legal point)"** with each control's question, its answer in the
   Audit room's words and its count, and "what this check looks for" (the map's reason) (r1 H3, M10); and
   what the maker still supplies. No result word stands on the point itself;
5. **"Points with no evidence from Proofbound"** (r1 M6): every other point, with what it asks, when it
   applies, what to supply and, for a point that has controls, "only exceptions in this range" or "no
   evidence in this range";
6. every control's answer, C13 included where the repository uses the fast lane, with a note that C4
   covers the whole repository and not only the range (r1 M7);
7. open exceptions, then closed ones with outcome, by whom and why;
8. how to check it: the `dossier verify` command against any clone that holds the head. The page never
   tells the reader to check out the dossier's head (r1 H1).

Every value that comes from the repository goes through `dossierCell`: a backslash before each of
`\ | < > [ ] ! * _ # ~ & $`, backticks made quotes, and a zero-width space inside `https:`, `www` and `@`,
wherever they stand (c1 M1), where GitHub would make a link of plain text. So no link, image, formula, HTML
or table cell from a commit subject is live (r1 L3, r2 M6).

## 4. `proofbound dossier verify <dir> --repo <clone> [--trust-key <fingerprint>]`

It needs no repository around it and no ledger. `--repo` is required. The reader's clone, at the HEAD the
reader chose to trust, is the anchor; a folder inside the clone means the clone (c1 M2). A folder that is no clone, and a shallow clone, print `NOT CHECKED:
<why>` and exit 1: nothing is said about the dossier. The checks, in this order; the first that fails prints
`INVALID: <what>` and exits 1:
1. **The manifest.** `base` and `head` are 40 hex digits before either reaches git, and every name in
   `files` is a plain file name (r1 L4). `head` is the clone's HEAD or an ancestor of it, so a commit
   pushed to a side branch can never vouch for itself (r1 H1), and `base` is an ancestor of `head`. The
   record is signed by the key declared for `by` at `base`, and the same key is declared for that name at
   `head`. `by` is not a machine key. With `--trust-key`, the key has that fingerprint.
2. **The folder** holds exactly `manifest.json` and the files it lists: regular files, no symlinks or
   folders, each with the listed sha256. The list holds every fixed file of §3 and otherwise only
   warranty files, so nothing can be added or left out by signing again (r2 M2).
3. **The range.** `audit.json`, `dossier.json` and `index.json` name the manifest's base and head.
   `audit.json` lists exactly the commits `git rev-list base..head` gives in the clone. `index.json` has
   exactly one entry, with the message's own claims, for each commit of the range whose message has a claim
   line or one that looks like it (`claimLines`), and its `non_claiming_commits` is the rest (r1 H2, r2 L2). The control answers and exceptions in `dossier.json` are
   those of `audit.json` (r1 H2). When this Proofbound is the version that built the dossier, its points
   are the whole list for the manifest's `for` (r2 M3) and `DOSSIER.md` is the page that `dossier.json`
   makes; another version says that it did not check the two (c1 L4, L5). `audit.json`, `dossier.json` and
   `index.json` are canonical JSON with lower-case field names, so no second spelling of a field can hide
   the first (c1 L3).
4. **The warranties**, checked by the bundle page's own code (`loadBundle`, `bindRow`,
   `fixedForwardRows`), as the repository stood at the manifest's `head`: a temporary `git clone --shared
   --no-checkout` of the clone with its HEAD set there, removed afterwards. So a key rotated or a review
   signed later does not turn an intact dossier INVALID (r1 M2). Each row's result must be the state its
   index entry gives, VALID or UNREVIEWED; an entry with no file is FIXED FORWARD by VALID fixers, or one
   of NOT EXPORTABLE, NO REVIEW, BLOCKED and UNBOUND; and no warranty file is outside the index (r1 H2,
   r2 L1). Every warranty is issued by the manifest's key.
5. **Who reviewed** (r2 H2). A warranty alone reads VALID when its reviewer's key is declared at the head
   and the reviewer is not the spec owner. `check` asks for more, so verify does too, for every VALID
   warranty and from git alone: the reviewer's key is declared at the manifest's `base`, and the reviewer
   is not the author, a co-author, an agent or the signer of the commit (CLI-INV-98). Three more ways to
   leave a reason out are closed the same way (c1 H1, H2, H3): no verdict committed at the head rejects the
   commit; the warranty covers everything the commit claims, not one change of two; and where the
   repository requires a spec owner's acceptance (P9), it is there. When the newest commit of such a change
   has no warranty in the folder, verify prints that its acceptance was not checked. A machine's verdict
   needs the ledger to judge again: for it verify checks its record, signature and key at the base, and
   prints how many warranties rest on one.
6. **Production** (r2 H1). Every claim that git's own records say was not kept in production is listed in
   `dossier.json`, and so is every claim `index.json` itself blocks for it.

Then it prints `INTACT`, the signer and key, the range, the claims verified, and whether the clone's HEAD
still declares that key for that name (r1 H1). It ends with what it checked; "Not checked: everything else
in the folder, above all the answers to the checks, the exceptions and the points' states, which are
<name>'s signed statement" (r2 M3); and "It does not say that any legal requirement is met." Exit 0.

What still reads INTACT, and is said in the release note: a false statement by a declared person in the
parts not checked; and anything, when someone who can write to the repository's main line declares a key.

## 5. Invariants

| ID | Rule |
|---|---|
| CLI-INV-204 | (§1, §2) every point of CRA Annex VII and of AI Act Annex IV and Art. 17(1) is in `dossierPoints` exactly once, in order, each with what it asks and what to supply; every CRA and AI Act criterion of `frameworkMap` belongs to exactly one point and every point's criteria are in the map |
| CLI-INV-205 | (§2.2, §3.1) a point reads evidence only when a control of it has a good answer for at least one change of the range; only exceptions, no evidence in this range and not from Proofbound are told apart; the page and `dossier.json` list every selected point once and agree |
| CLI-INV-206 | (§0, §3.1) no text of ours in the folder, or printed by build or verify, says complies, conforms, satisfies, fulfils or meets, in any form, about a legal point outside `dossierDenials` (the law's own noun "conformity" is allowed); every dossier carries the limit block; text from the repository cannot make a live link, image or HTML |
| CLI-INV-207 | (§3) build refuses, writing nothing, in each of §3's cases |
| CLI-INV-208 | (§3) build writes the bundle's files as `warranty bundle` computes them and a signed manifest over every other file; exit 3 when a claim is not verified or an exception is open, else 0 |
| CLI-INV-209 | (§4) verify is INTACT only when every check of §4 holds, from any clone whose HEAD contains the dossier's head; each alteration is INVALID and names its check |

## 6. Tests

- **Table tests, no ledger:**
  - 204 against a list of refs written out by hand in the test;
  - 205 with made reports: docs-only commits (C2, C5, C6 held with no claim: no point has evidence), all
    EXCEPTION with nothing good, all NONE, and mixed; and, on the real repository, one claim that did not
    pass (r2 M1);
  - 206 over the page, the JSON and what build and verify print, with each banned word planted in turn
    and caught, and with a hostile commit subject (a link, an image, an HTML tag, a pipe).
- **207, one case per refusal,** each checking that nothing was written: a non-empty folder, changed
  gates, a base that is not an ancestor, no declared key, a key declared under two names, a key declared
  after the base, a machine key, a signer who reviewed a passing change, a failed sync, a HEAD that moved.
- **208 and 209, one flow on a real repository** (the sdd package's end-to-end fixture): exit 3 with an
  unverified claim; exit 3 with every claim verified and only an exception open; exit 0 with neither.
  Verify reads INTACT from a fresh clone, and from one that has later commits, a removed reviewer key
  among them. Then each alteration on a copy is INVALID at its own check:
  - unsigned: a byte changed in `DOSSIER.md`, a file added, a file removed, a symlink, a wrong
    `--trust-key`;
  - signed again by the declared key: a commit dropped from `audit.json`; a base and a head changed in
    one file; a claim's entry dropped from the index; a state raised to VALID with no file; an entry given
    another commit's warranty; an invented FIXED FORWARD; a warranty file outside the index; a control's
    answer changed in `dossier.json` only; an extra file, the page or a point left out; a warranty whose
    reviewer wrote the change, and one whose reviewer's key the range declared, both of which the warranty
    check alone calls VALID (the test asserts that first); a claim not kept in production left unsaid;
  - signed again by someone who knows why `check` blocks a claim and leaves that out of its warranty (c1):
    a person's rejection, also of a change a fast-lane verifier accepted; the second of two claims; a
    required acceptance that is missing. Each first shows the honest dossier INTACT;
  - signed by another key: an undeclared one, a machine key, and a key that replaces the signer's `.pub`
    on a side branch the clone has fetched (H1's forgery).
- **Calibration:** the unaltered copy stays INTACT beside every altered one, and a copy signed again with
  no alteration stays INTACT, so a re-signed case fails for its alteration and not for the re-signing.
- **A machine's verdict** (c1 L6): an honest fast-lane dossier and a behavior-lock one read INTACT, and the
  page, C13 and verify each say that no person reviewed the change (c1 M3).
- `TestFrameworkMap` and `TestFrameworkMapDoc` extended to the fifth framework.

## 7. Payoff

`docs/releases/p17/demo-dossier.sh [workdir]` (default `$HOME/projects/p17-dossier-demo`,
`PROOFBOUND_DEMO_KIT=openspec` for OpenSpec): a small shop repository with one reviewed change and one
commit that claims no spec. It builds the dossier, shows the page's two lists, verifies it INTACT from a
fresh clone, then edits one answer in `DOSSIER.md` and shows INVALID. It ends with DEMO PASSED.

## 8. Non-goals

- No SBOM, risk assessment, declaration of conformity or other document the maker must write.
- No other law or framework, no other language than English, no PDF.
- No submission to an authority and no Art. 14 report.
- No page in `proofbound ui`. The folder opens with `ui --bundle` for its warranties.

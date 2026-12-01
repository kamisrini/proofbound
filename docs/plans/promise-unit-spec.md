# Spec: the promise is the unit of claim (promise slices), and promises are read strictly

Status: built 2026-12-01 on the owner's go ("actually lets go and implement all the above we agreed on
now"), in v0.3.2 before the 2026-12-06 launch. Decision: `VD-promise-unit-of-claim-68jqbw`.
Intent: `CI-promise-slices-k3v8pd`. Contract: SDD-INV-73..76, CLI-INV-106..107, CLI-INV-45 (amended).
Resolves `DEF-PARTIAL-FEATURE-DELIVERY-001`, `DEF-SPECKIT-LABELLED-IDS-001`,
`DEF-SPECKIT-WRAPPED-STATEMENT-001`.

## 0. The problem

A claim bound a commit to a whole Spec Kit feature or OpenSpec change, and its review was asked every
promise in it. Spec Kit delivers a feature one user story at a time, so a story-sized pull request
could not honestly pass (ScentBid: one feature, 8 pull requests). The Spec Kit reader also dropped
`- **FR-020 (R1)**: …` lines silently (ScentBid's 8 matching rules) and cut wrapped statements at
their first line.

## 1. A promise slice is a change of exactly its promises (SDD-INV-73..75)

A change folder may hold `promises/<slice>.txt`: one promise id per line (`FR-001` or `O-FR-001`;
blank lines and `#` comments ignored). The sdd connector maps each such file into the change
`<change>--<slice>`, whose change intent targets exactly the listed obligations of the change's
records; the change's own intent is unchanged. This works for Spec Kit and OpenSpec alike: the spec
tool supplies the promises, and the slice, Proofbound's own file, says which a piece of work delivers.

Why a committed file and not a flag on the claim: the change-intent schema already allows a subset of
a requirement's obligations, so a slice needs **no** change to the ledger's verdict rules (R-INV-10,
R-INV-12), the readiness gate (GATE-INV-16/17), the check, the warranty format (W-INV-3/5: verify
re-derives the slice from git like any change), drift or fix-forward. The list is committed with the
spec, before the code (C7 looks at the change's folder), so what the work promises is on record first.

Defects are named causes (§7 of the sdd SPEC): `slice-bad-name`, `slice-name-collision`,
`slice-unparsed-line`, `slice-duplicate-promise`, `slice-empty`, `slice-unknown-promise`, `cascade`.

## 2. Promises are read whole and strictly (SDD-INV-76)

A Spec Kit promise line is a top-level `-` or `*` bullet whose bold part is the id, optionally with a
parenthesised label and a colon inside or after the bold:
`- **FR-001**: …`, `- **FR-020 (R1)**: …` (statement `(R1) …`), `- **SC-001:** …`. Its statement
continues over every following indented, non-blank line that is not itself promise-shaped. A
promise-shaped line (a bullet whose bold part starts with FR, SC or NFR) that is not a promise line
makes the record `promise-unparsed`: named, never dropped.

Accepted cost: a warranty sealed before this change, on a spec with a wrapped or labelled promise,
re-derives different statements and no longer verifies. Pre-launch, no such warranty is held outside
this repository's tests.

## 3. Claiming a slice (CLI-INV-106, CLI-INV-107)

`proofbound task start <change> --promises FR-001,FR-002 --as <slice>` writes the slice file (checking
each id against the Spec Kit spec), prints that it must be committed before the code, and starts the
task `sdd:<change>--<slice>`. `proofbound task start <change>--<slice>` starts an existing slice. Every
`task start` of a Spec Kit change refuses while its spec has an unreadable promise-shaped line, naming
the line. A slice resolves to its change's folder for `scope.paths`, spec lookups and C7, and C7 also
needs the slice's list in the claiming commit's parent (on record before the code). `--` is reserved:
a change or feature named with it is `name-reserved`, and `task start` refuses such a name.

## 4. Coverage (CLI-INV-45 amended)

On `/promises`, a change's row shows, for each promise its own verdicts leave undecided, the state its
slices' own rows computed (so a proof survives a spec edit, and changed words read CHANGED AFTER
PROOF), the latest decision winning, marked "(slice <name>)". A slice is recognised by its list's
path, never by its name. The change's row is therefore its coverage: which promises
are proven, by which slice, and which are still open (NOT CLAIMED). A verdict still never shows on
another change's row.

## 5. Tests (derived from §1-§4)

- `TestSpecKitPromiseLinesAreReadWholeAndStrictly` (§2), `TestPromiseSlicesAreChangesOfTheirPromises`
  and `TestPromiseSlicesOpenSpec` (§1), `TestPromiseSliceEndToEnd` (§1, through `check` and a warranty
  verified from a clone), `TestTaskStartPromiseSlice` and `TestSliceNamesAndFolders` (§3),
  `TestPromiseCoverageThroughSlices` (§4).

## 6. Documentation (owner, 2026-12-01: "lets do it that way")

The one home is `docs/promises.md`; everything else links to it: Your first warranty (a slice in the
walkthrough), quick start step 2, the `AGENTS.md` section `init` writes, `proofbound help`, the command
table in `docs/releases/r3/README.md`, the FAQ entry, and the v0.3.2 release notes.

## 7. Decisions taken for the owner (owner said go; recommended option taken)

- D1 A committed slice file, not a flag on the claim (§1): no ledger, gate or warranty format change.
- D2 Slice name `<change>--<slice>`, lower-case: it fits the existing claim grammar (`sdd:[a-z0-9-]`),
  so older binaries read the claim as an unknown change rather than mis-binding it.
- D3 A slice uses its change's `scope.paths`; a per-slice area is not added.
- D4 Strict reading names a bad line by refusing the record (`promise-unparsed`), loud over silent.
- D5 `--` is reserved for slices (review M2), and coverage takes the latest slice decision (review L7).

## 9. Review

`promise-slices-review-20261201` (non-author, one round): NEEDS_WORK. H1 (a slice claim failed
`sync`: the resolver's name check read the list's path as a folder), M1 (C7 did not require the list
before the code), M2 (`--` names not reserved: a look-alike change could shadow a slice or show on its
change's row), M3 (coverage lost slice proofs after a spec edit): all fixed, each with a test that
fails without its fix. L1 (wording: the clarity review still covers the whole spec), L3 (bold words
like `**SC Account**` judged promise-shaped), L5 (upgrade costs), part of L6 and L7 fixed; the rest in
`DEF-PROMISE-SLICE-LOWS-001`.

## 8. Non-goals

No per-commit promise list; no change to the verdict, review, gate, warranty or fix-forward formats;
no coverage gate in `check` (coverage is shown, not enforced); no per-slice area.

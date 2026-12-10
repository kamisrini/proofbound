# warranty — SPEC (R3 slice 1: the portable signed warranty)

Contract source: [`docs/plans/R3-warranty-export-spec.md`](../../../docs/plans/R3-warranty-export-spec.md)
draft 2. It was accepted at round 2 (`r3-warranty-spec-recheck-20261119`) under
`CI-warranty-slice1-7t4iok` → `BR-portable-warranty-oeffoe` O-1..O-5, with the decision record
`VD-r3-warranty-first-s59ktv`. This file states the interface and the invariants. The plan holds the
rationale and the review dispositions (one home per datum).

**MVP step 3 (reviewer proof)** extends it under `CI-mvp-reviewer-sign-5tqv2c` →
`BR-vertical-mvp-xc31gp` O-3; contract [`docs/plans/mvp-3-reviewer-signed-spec.md`](../../../docs/plans/mvp-3-reviewer-signed-spec.md)
draft 3 (ACCEPTABLE at spec round 2). It adds check 9 and the rows W-INV-9..12 below, and amends
W-INV-1, 2 and 3.

## Interface

- `Body`, `Signature`, `File`; `Schema = "proofbound.warranty.v1"`; `SchemaV2 = "proofbound.warranty.v2"` with
  `RecordRef`, `Dropped` and the v2 body fields (W-INV-14, `docs/plans/fix-forward-spec.md`);
  `SchemaV3 = "proofbound.warranty.v3"` with `ReviewKind`, `KindPerson`, `KindFastLane`, `Body.Kinds` and
  `KindOf` (W-INV-16, `docs/plans/p9-fast-lane-spec.md`);
  `SpecOwners(ctx, repo, commit, change)`, the owners `sdd.StateRecords` maps at a commit.
- `Sign(body, key) ([]byte, error)`: the file bytes. The signed bytes are
  `body.Schema + "\n" + core.Canonicalize(body)` (for v1, `Schema + "\n" + …` as before).
- `Parse(data) (File, error)`: strict. It rejects duplicate keys, unknown fields, trailing data, and a
  body that does not round-trip to the same canonical bytes.
- `File.CheckSignature()`; `CheckRule(body)` (the readiness rule on the body alone).
- `Verify(ctx, file, repo, trustKey)`. It returns `nil` (VALID), `ErrUnverified` (when `repo == ""`), or
  the first failing check, in the plan's §5 order:
  1. signature;
  2. rule;
  3. pin;
  4. commit in the clone;
  5. HEAD descends from the commit;
  6. key declared at HEAD;
  7. re-derivation through `sdd.StateRecords` (SDD-INV-72);
  8. every cited artifact at HEAD re-parses to exactly the cited record.
  9. (MVP step 3) every named reviewer proven by their declared key, through `.sig` files beside their
     artifacts (A) or a cosignature (B); else `ErrUnreviewed`. INVALID anywhere wins.
- `VerifyReport` is `Verify` plus the proven reviewers. `File.Cosignatures`; `Cosign(data, key)`;
  `SignArtifact(data, key)`; `KeyName(name)`; `ErrUnreviewed`.
- `KeyPath()` (`$PROOFBOUND_KEY` verbatim when set), `InitKey(path)`, `LoadKey(path)`, `PubLine(pub)`,
  `Fingerprint(pub)`; `KeysDir`.

The CLI commands `keys init`, `warranty export` and `warranty verify` live in `internal/cli/warranty.go`.
`warranty verify` needs no repository root and no database, and exits 0 VALID, 2 UNVERIFIED,
3 UNREVIEWED, 1 INVALID. `warranty cosign` (MVP step 3) lives there too.

## Invariants

| ID | Invariant | Proving test |
|---|---|---|
| W-INV-1 | Changing any byte of the body, or the signature, fails verification. Duplicate keys, unknown fields (body or outer) and non-canonical bodies are malformed. The outer object may also hold `cosignatures`, validated by W-INV-11 (MVP step 3) | warranty_test.go::TestSignatureCoversEveryByte |
| W-INV-2 | `warranty export` writes nothing unless the commit's readiness gate is PASS and its own `Verify` of the signed result against this repository is VALID or, amended for MVP step 3, UNREVIEWED (printing a warning). Proven end to end by the sdd package's `TestWarrantyEndToEnd` (export before review is refused and writes no file); amended 2026-11-29 (signed-reviews-spec): it also refuses, writing nothing, a commit `proofbound check` would BLOCK under CLI-INV-98 (judged over `<base>..HEAD`, the base being `--base <rev>`, else the merge-base with origin/HEAD while the commit is not merged there, else the merge-base with the first parent of the merge commit that brought it in, else, for a squash, rebase or fast-forward, its first parent), with the same reason, so an unsigned review, or one signed by a key added in the range, no longer exports (cosign stays an extra signature that `Verify` accepts, W-INV-9 unchanged); the export-time check guards an honest exporter (an exporter can pass any ancestor as `--base`, and the warranty does not record the base), so a recipient relies on `warranty verify` and the pull-request check, not on export's refusal; amended 2026-11-29 (fix-forward-spec): for a commit whose review wrote AREA- or TESTS- records, or a review of the whole change, the body is v2 (W-INV-14) and the self-verification includes W-INV-14's checks; amended 2026-12-05 (CLI-INV-129): a signing key declared under more than one name at HEAD is refused before anything is written | — |
| W-INV-3 | `CheckRule` holds on the body alone. A body re-signed by the same key fails when any target obligation lacks a SATISFIED verdict outcome or a VERIFIABLE review outcome for its exact requirement revision, a reviewer is the requirement's declared owner, a verdict is for another commit or change-intent revision, or a requirement is missing, untargeted, or lacks a targeted obligation. Amended for MVP step 3: identity is `KeyName`, so the rule also fails on an empty reviewer or owner key name, a reviewer whose key name is the owner's, and two spellings of one key name (also proven by reviewer_test.go::TestRuleUsesKeyNames). Amended 2026-11-24 (`CI-needs-work-blocks-h4r8wq`): the rule also fails on a verdict whose status is not ACCEPTABLE, so a warranty citing a NEEDS_WORK verdict is INVALID in `warranty verify` and `ui --bundle`; amended 2026-11-29 (fix-forward-spec): `CheckRule` applies unchanged to a v2 body; the v2 fields' shape is W-INV-14's | warranty_test.go::TestRuleRejectsReSignedForgeries |
| W-INV-4 | Without a repository, a good file is `ErrUnverified`, never VALID. A `--trust-key` pin that does not match fails even then | warranty_test.go::TestNoRepositoryIsNeverValid |
| W-INV-5 | With a repository, verification fails when the change intent or any requirement differs from what `sdd.StateRecords` derives from git at the commit (compared as whole canonical records), or when any cited review or verdict is missing at HEAD, edited, or parses to a different record. Proven end to end by the sdd package's `TestWarrantyEndToEnd` (a reworded obligation re-signed by the declared key; an edited review at HEAD); amended 2026-11-29 (fix-forward-spec): with a repository, a v2 body's cited records are also checked at HEAD (W-INV-14), a missing, changed or unverifiable one failing verification | — |
| W-INV-6 | With a repository, verification fails unless HEAD descends from the commit and HEAD commits, under `.proofbound/keys/`, a `.pub` regular file whose content is exactly `ed25519 <key hex>\n`. Proven end to end by the sdd package's `TestWarrantyEndToEnd` (the key removed at HEAD) and by `docs/releases/r3/demo-warranty.sh` (an undeclared key is refused at export); amended 2026-11-29 (fix-forward-spec): for a v2 body that covers commits, HEAD must also descend from each of them, re-checked through CLI-INV-97's rule at HEAD (W-INV-14) | — |
| W-INV-7 | The package's own imports exclude `internal/store`, pgx and the network packages | warranty_test.go::TestNoDatabaseOrNetworkImports |
| W-INV-8 | `InitKey` never creates a key inside a git work tree and never replaces an existing key. `LoadKey` refuses a missing file, a symlink, or a mode other than 0600 | warranty_test.go::TestKeyFileSafety |
| W-INV-9 | With a repository, VALID requires every named reviewer proven by their declared key (a regular file at HEAD that is exactly `PubLine`): every artifact of theirs carries a verifying `.sig` (A), or the file carries their cosignature (B). A reviewer with no proof is `ErrUnreviewed`; check 9 evaluates everything first, and any INVALID condition wins over UNREVIEWED | reviewer_test.go::TestReviewerProofByArtifactSignatures |
| W-INV-9a | A present `.sig` is never ignored: one by another key, over other bytes, malformed, a symlink, or present for a reviewer with no declared key is INVALID; a declared key file that is not exactly a key line is INVALID | reviewer_test.go::TestBadArtifactSignaturesAreInvalid |
| W-INV-10 | A reviewer's declared key equal to the exporter's key, a requirement owner's declared key, or another reviewer's declared key is INVALID | reviewer_test.go::TestReviewerKeysMustBeDistinct |
| W-INV-11 | `Parse` accepts `cosignatures` only as 1-16 entries of lowercase hex (64-char key, 128-char sig), strictly sorted by key, no other fields; `[]` and `null` are malformed; absent parses as before | reviewer_test.go::TestCosignatureParsingIsStrict |
| W-INV-12 | A cosignature (over the domain tag, the exporter's key and the canonical body) by a reviewer's declared key proves that reviewer; one carried to another exporter's file does not verify (INVALID even without a repository); one by a key that is no reviewer's declared key is INVALID; `Cosign` refuses the exporter's key and a repeat. Also proven end to end by the sdd package's `TestWarrantyCosignEndToEnd` | reviewer_test.go::TestCosignatureProvesAReviewer |
| W-INV-13 | `PageCheck`, the check `proofbound-verify.html` runs in the browser (compiled to WebAssembly by `kernel/cmd/proofbound-verify`, built by `scripts/release-build.sh` and listed in SHA256SUMS), refuses to check anything unless the reader typed a 16-hex trust key (case and surrounding space ignored; never a key read from the file), then runs `Parse` and `Verify` with no repository and answers SIGNATURE ONLY or INVALID with the reason, never VALID | page_test.go::TestPageCheck |
| W-INV-14 | `proofbound.warranty.v2` (fix-forward-spec §4, §12): the body's schema is the signature's domain tag; a v1 body carries none of `covers`, `dropped`, `fixfwd_record`, `records` and signs and verifies exactly as before; in a v2 body `covers` are sorted unique 40-hex commits present exactly when `fixfwd_record` is, every `dropped` entry names a covered commit, and `records` (path and sha256) are sorted unique by path; `warranty export` writes v2 citing the commit's AREA- and TESTS- records at HEAD and, for a review of the whole change, its PROV- and FIXFWD- records, its covers and dropped promises; with a repository, the CLI's verification against a clone (`warranty verify` and the bundle page given a clone, and export's self-check; cli SPEC CLI-INV-97) also requires each cited record at HEAD with its digest, verifying by its own signature rule against HEAD's declared keys and naming the warranted commit, the body's covers and dropped equal to its FIXFWD record's, and CLI-INV-97's rule for each covered commit at the clone's HEAD (owners mapped from git at each covered commit, C's reviewer by the same rule as the check, C proven by checks 1-9) including its rule that no other commit in the record's base..C changed a path of the unit, any failure INVALID; the in-browser proof of a warranty uses its body's schema as the tag; the verify page lists covers, dropped and records only for a file that checks out, its check unchanged (a v1 file exported by the 7dfd57e build also proven by v1_compat_test.go::TestV1WarrantyFrom7dfd57eStillVerifies) (also proven by the cli package's TestFixForwardCheck, in its fixforward_test.go) | v2_test.go::TestWarrantyV2Shape |
| W-INV-15 | (`docs/plans/r2-identity-from-key-spec.md` §1) `IssuerConfirmed`: a warranty that verifies has its signing key declared at the clone's HEAD (W-INV-6), so its `issuer` is confirmed exactly when the clone declares that key under `KeyName(issuer)` (one of its names, when it has several), unconfirmed otherwise and without a clone; informational, it never changes VALID, UNREVIEWED or INVALID | issuer_test.go::TestIssuerConfirmed |
| W-INV-16 | (`docs/plans/p9-fast-lane-spec.md` §6) `proofbound.warranty.v3`: the body's schema is the signature's domain tag; a v3 body carries `kinds`, exactly one per cited review and verdict, sorted by artifact path, each `person` (its reviewer's key name starts with neither `fl-` nor `ag-`, and it carries no verifier field) or `fast-lane` (its `verifier_key` is the reviewer's `fl-` key name, with a `family` and an `fl_record` path and sha256); a v1 or v2 body carries no `kinds`, cites no review by an `fl-` or `ag-` key (refused when signed and when read, so a signer cannot hide a fast-lane review behind the older schema), and otherwise signs and verifies exactly as before; `KindOf` reads a v3 kind, else the reviewer's key prefix. The CLI derives the kind from the key prefix plus a verifying FL record, never from a field the signer chose, and checks each fast-lane kind's FL record against the clone (CLI-INV-155) Also proved by: v2_test.go::TestWarrantyV2Shape. | v3_test.go::TestWarrantyV3Shape |
| W-INV-17 | (`docs/plans/p10-precedent-ledger-spec.md` §4.3) A v3 `fast-lane` kind may carry `precedents`: the ids of the standing precedents its unit used, sorted, unique, each lowercase letters and digits joined by `-` (at most 64 characters), never an empty list; a `person` kind never carries them; a kind without them is absent from the body, so earlier v3 bodies sign and verify exactly as before. The CLI takes the ids from the verifying FL record, refuses on verification against a clone when the FL record names other ids, and `warranty verify` prints them (CLI-INV-165) | precedents_test.go::TestWarrantyKindPrecedents |
| W-INV-18 | (`docs/plans/p12-model-change-awareness-spec.md` §5) A v3 body may carry `models`: one entry per covered commit (the warranted one and any it covers) verified-signed by an `ag-` key with a well-formed `Model:` trailer, `{commit, ids, family, source}`, sorted by unique commit, 1 to 8 valid IDs each, `family` a family name or "" (computed at the exported commit), `source` `declared`, never an empty list; a `fast-lane` kind may carry `model`, the verifier's reported model (printable, at most 256 bytes); a `person` kind never does. v1 and v2 bodies never carry them, and a body without them signs exactly as before. The CLI exports v3 when such a commit exists even with only a person's reviews, refuses on verification against a clone when `models` is not exactly that clone's list or a kind's `model` differs from its FL record's, and `warranty verify` prints both | models_test.go::TestWarrantyModels |
| W-INV-19 | (`docs/plans/p13-runnable-behavior-locks-spec.md` §5) A v3 kind `lock` names a verdict by an `fl-` key (`verifier_key` its reviewer's name), its `lock_record` (a `LOCK-` path under `docs/verification/verdicts/` and its SHA-256) and `locks`: each `{name, frozen_sha256, power_percent, floor_percent}`, sorted by unique name, power at or above a floor of 50..100; it carries no family, FL record, precedents or model, and no other kind carries a lock's fields; v1 and v2 bodies never carry it. The CLI exports it from the verifying LOCK record and refuses on verification against a clone whose record or frozen digests differ | lock_test.go::TestWarrantyLockKind |

## Non-goals

These are in the plan's §11:
- multi-signature beyond "every named reviewer" (reviewer signatures arrived in MVP step 3);
- anchors beyond the repository, revocation and rotation, a transparency log;
- non-SDD warranties;
- drift inside verify.

**Trust caveat:** whoever can commit to the repository can declare a key. A verifier must clone from
a source they trust, and may pin `--trust-key`.

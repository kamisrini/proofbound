# Spec: signed release archives

**Status:** draft 2, 2026-11-29, **built (simplified)**. Owner: "keep it on the list, go with
recommended, but keep it simple for now so we can move fast" (2026-11-29), so D1–D3 take the
recommended options, simplified as §6 says. Decision: VD-release-signing-ssh-keygen-he4a5k.
**Amends** the install contract in `docs/plans/mvp-1-install-spec.md` §2.3.
**Review budget (Law 11):** at most 2 non-author spec rounds, 1 code round.

## 0. The gap

Releases are built on the maintainer's machine (`scripts/release-build.sh`) and uploaded to GitHub.
`install.sh` checks each archive against `SHA256SUMS`, but `SHA256SUMS` comes from the same place as the
archive. Its own header says it "proves the download is intact, not that the server is honest". The
release notes list it as a caveat: "Release archives are checksummed, not signed." For a product that
sells verifiable signatures, its own releases should be signed.

## 1. What a signature does and does not stop (stated in the docs)

- **Stops:** a changed archive or `SHA256SUMS` in a GitHub release (a stolen upload token, a replaced
  asset), a mirror or `PROOFBOUND_BASE_URL` serving other files, and a cached old release presented as
  current under a different tag (the signed file names the version).
- **Does not stop:** a compromise of this repository's `main`, because `install.sh` and the public key
  it carries come from there; or theft of the maintainer's signing key. Pinning `install.sh` to a
  commit, and checking the key fingerprint published in the README, narrow the first.

## 2. What changes

1. **Signing (maintainer).** `scripts/release-build.sh` writes `SHA256SUMS` as today, then
   `SHA256SUMS.sig`. The first line of `SHA256SUMS` becomes `# proofbound <version>`, so the signature
   binds the version. The signature is made by `ssh-keygen -Y sign -f <key> -n proofbound-release`
   (D1). The private key never enters the repository. The script refuses to sign if the key file is
   inside a git work tree, is a symlink, or has a mode other than 0600 (the same rules as W-INV-8).
2. **The public key.** `install.sh` carries an `allowed_signers` block, `proofbound-release
   ssh-ed25519 AAAA…`, holding at most two keys (current and next) for rotation. The same key and its
   fingerprint appear in the release notes (§6: one key for now).
3. **Verifying (`install.sh`).** It downloads `SHA256SUMS.sig` and runs `ssh-keygen -Y verify -f
   <allowed_signers> -I proofbound-release -n proofbound-release -s SHA256SUMS.sig < SHA256SUMS`
   before it reads any checksum. It then checks that `SHA256SUMS`'s version line equals the requested
   tag (when one was requested). On any failure it installs nothing, as today.
4. **No `ssh-keygen`** (D2): it fails closed and names the escape hatch,
   `PROOFBOUND_INSECURE_SKIP_SIGNATURE=1`, which installs with a printed warning.
5. **The GitHub Action** installs through `install.sh`, so it verifies too. `ubuntu-latest` has OpenSSH
   with `-Y`.
6. **Windows (manual download):** the release notes give the one `ssh-keygen -Y verify` command
   (Windows 10+ ships OpenSSH).
7. **Old releases:** v0.3.2 is republished signed (owner's fold rule). Earlier tags stay unsigned.
   `install.sh` names them ("v0.3.1 has no signature") and refuses them unless the escape hatch is set.

## 3. Tests

All tests use a throwaway key and a `file://` base URL, as `install.sh`'s tests do today:

- a correct signature installs;
- each of these fails and installs nothing: one changed byte in an archive (with `SHA256SUMS`
  re-hashed but not re-signed), a signature by a different key, a missing `.sig`, and a version line
  that doesn't match the requested tag;
- with no `ssh-keygen` on PATH it fails, and the escape hatch installs with the warning;
- `release-build.sh` refuses a key inside a work tree, a symlinked key, and a mode-0644 key.

**Calibration:** a positive control (skip the verify call, and the changed-byte case must then
install, proving the test can fail) and a neutral one (re-signing the same files gives a signature that
still verifies).

## 4. What this is not

- No Sigstore, GitHub attestations or transparency log (D1 alternatives).
- No signing of the Go module or of the repository's commits (`keys git-sign` covers commits already,
  separately).
- No change to warranty signing.

## 5. Decisions for the owner

- **D1, the signing tool.**
  - **(recommended) `ssh-keygen -Y`:** already on Linux, macOS and Windows 10+ and in GitHub's
    runners, with no new download for users. Ed25519, the same family as warranty keys.
  - **minisign:** small and well regarded, but users would have to install it.
  - **Sigstore / GitHub artifact attestations:** keyless and logged, but they need releases built in
    GitHub Actions instead of on your machine, and users need `cosign` or `gh` to verify.
- **D2, `ssh-keygen` missing.** **(recommended)** fail closed with the named escape hatch, or install
  with a warning.
- **D3, key custody.** **(recommended)** you generate the key on your machine
  (`ssh-keygen -t ed25519 -f ~/.config/proofbound/release-key -C proofbound-release`), keep it outside
  every repository, and keep one offline backup. A second, "next" key is generated now and kept
  offline, so a rotation never needs a release signed by a lost key.

## 6. Simplified for launch (owner, 2026-11-29)

Built as §2, except:

- **No version line in `SHA256SUMS`.** Its format is unchanged, so the signature doesn't bind the
  version, and a validly signed older release could be served under a newer tag's URL. Deferred.
- **One key**, the maintainer's (`~/.config/proofbound/release-key`, fingerprint
  `SHA256:JJboh9f0sFMRXCiMbVxUSWuxRQT7+BKBtkSj9RU+33I`), with an offline backup. No pre-made "next" key.
  `install.sh`'s trusted-keys list takes a second line when a rotation needs it.
- **`PROOFBOUND_TRUSTED_RELEASE_KEY`** overrides the embedded key, for test and demo releases (the
  installer's own tests and `docs/releases/mvp/demo-install.sh` use throwaway keys). Only whoever runs
  `install.sh` can set it.
- **`release-build.sh --unsigned`** builds without signing (tests only); `install.sh` refuses such a
  release unless it is told to trust another key or skip the check.
- **Tests as built:** `scripts/tests/install.test.sh` INST-4 (a re-hashed tampered archive, another
  key, no signature, no `ssh-keygen`, the escape hatch, and the embedded key refusing a test-signed
  release) and `scripts/tests/release-build.test.sh` SIGN-1/SIGN-2 (missing, symlinked, mode-0644 and
  in-work-tree keys refused; the signed build verifies). Positive control: with the verify call made
  to always pass, INST-4's tampered case installs and the test fails.
- **Going live:** `install.sh` on `main` refuses a release with no `.sig`, so this change and the
  v0.3.2 republish (with `SHA256SUMS.sig`) must be pushed together, never this alone.

## 7. Code review (owner-visible)

**Round 1 (non-author, 2026-11-29): NEEDS_WORK, 2 MED, 4 LOW.** Fixed:
- **F1 (MED):** `release-build.sh` now refuses a key that isn't the one `install.sh` trusts, before
  building, and verifies the signature against it after signing.
- **F2 (MED):** `install.sh` names an OpenSSH older than 8.1 as "too old", never as tampering, and shows
  `ssh-keygen`'s own error otherwise.
- **LOWs:** F3 (stale docs and the PowerShell hand-check), F4 (tests: the escape hatch only `=1`, the
  embedded-key refusal's message), F6 (a key under `.git/` refused; the GNU tool check before the key
  checks) are fixed. F5 (old versions in the Action) is documented in the release notes. The push
  order stands: upload `SHA256SUMS.sig` to v0.3.2 before `install.sh` reaches `main`.

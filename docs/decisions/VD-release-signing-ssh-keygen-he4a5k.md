# VD-release-signing-ssh-keygen-he4a5k: Releases are signed with ssh-keygen, and install.sh refuses an unsigned one

**Status:** Accepted
**Date:** 2026-11-29
**Context:** Releases are built on the maintainer's machine and installed by `install.sh`, which
checked archives only against a `SHA256SUMS` served from the same place, so a swapped release (a
leaked upload token, a replaced asset, a hostile mirror) would install. The release notes carried
"checksummed, not signed" as a caveat, in a product that sells verifiable signatures. The owner kept
signing in the launch scope ("go with recommended, but keep it simple for now so we can move fast",
2026-11-29) over the alternatives: minisign (users must install it) and Sigstore / GitHub
attestations (releases built in CI; users need cosign or gh).
**Decision:** `scripts/release-build.sh` signs `SHA256SUMS` with `ssh-keygen -Y sign` (namespace
`proofbound-release`), using one Ed25519 key held by the maintainer outside every repository
(`~/.config/proofbound/release-key`, fingerprint `SHA256:JJboh9f0sFMRXCiMbVxUSWuxRQT7+BKBtkSj9RU+33I`).
`install.sh` embeds the public key and verifies `SHA256SUMS.sig` before reading any checksum. With no
`ssh-keygen`, no signature or a bad signature, it installs nothing (fail closed), unless
`PROOFBOUND_INSECURE_SKIP_SIGNATURE=1` (with a warning) or `PROOFBOUND_TRUSTED_RELEASE_KEY` (for
test, demo and mirror builds) is set by whoever runs it. `ssh-keygen` (OpenSSH 8.1+) becomes a
prerequisite for installing. It is already present on Linux, macOS, Windows 10+ and GitHub's runners.
Contract: `docs/plans/release-signing-spec.md`.
**Consequences:** Easy: no new tool for users, the same key family as warranties, and a release can no
longer be swapped silently. Hard: the maintainer must guard and back up one key, and an install on a
machine without OpenSSH needs the escape hatch. Given up: protection against a compromise of the
repository itself (the key ships in `install.sh` from `main`), binding the version into the signature,
a pre-made rotation key, and keyless provenance (Sigstore). Releases before v0.3.2 stay unsigned.
**Revisit when:** a buyer's security review asks for build provenance (then move releases into CI
with Sigstore attestations), the key is lost or exposed (rotate by adding a second trusted line), or
users report installs failing for want of `ssh-keygen`.

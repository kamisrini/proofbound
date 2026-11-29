#!/usr/bin/env bash
# INST-1 / INST-2 of docs/plans/mvp-1-install-spec.md, against a local file:// release.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
repo=$PWD
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
case $(uname -m) in x86_64 | amd64) arch=amd64 ;; aarch64 | arm64) arch=arm64 ;; *) echo "install.test: skip machine" >&2; exit 1 ;; esac
case $(uname -s) in Linux) os=linux ;; Darwin) os=darwin ;; *) echo "install.test: unsupported system" >&2; exit 1 ;; esac
archive=proofbound_${os}_$arch.tar.gz

# A throwaway release key: fake releases are signed with it, and installs trust it through
# PROOFBOUND_TRUSTED_RELEASE_KEY (release-signing-spec.md). A second key signs the forgeries.
ssh-keygen -q -t ed25519 -N '' -C test -f "$tmp/key"
ssh-keygen -q -t ed25519 -N '' -C other -f "$tmp/other"
trusted=$(cut -d' ' -f1,2 "$tmp/key.pub")
sign() { ssh-keygen -q -Y sign -f "${2:-$tmp/key}" -n proofbound-release "$1/SHA256SUMS" 2>/dev/null; }

# A fake release: a shell "binary" that answers `version`, signed with the test key.
make_release() { # <dir> <version>
  mkdir -p "$1/src"
  printf '#!/bin/sh\necho "proofbound %s"\n' "$2" >"$1/src/proofbound"
  chmod 0755 "$1/src/proofbound"
  printf 'license\n' >"$1/src/LICENSE"
  tar -C "$1/src" -czf "$1/$archive" proofbound LICENSE
  (cd "$1" && sha256sum "$archive" >SHA256SUMS)
  sign "$1"
}
run_install() { # <base-dir> <dest> [extra env...]
  local base=$1 dest=$2; shift 2
  env PROOFBOUND_BASE_URL="file://$base" PROOFBOUND_INSTALL_DIR="$dest" PROOFBOUND_TRUSTED_RELEASE_KEY="$trusted" "$@" sh "$repo/install.sh"
}
refuses() { # <label> <base> <dest> [extra env...]
  local label=$1; shift
  if run_install "$@" >"$tmp/out" 2>&1; then echo "install.test: $label installed" >&2; cat "$tmp/out" >&2; exit 1; fi
  [[ ! -e $2/proofbound ]] || { echo "install.test: $label left a binary" >&2; exit 1; }
}

# INST-1: bad checksum, missing line, no sha tool -> nothing installed.
make_release "$tmp/bad" v1.0.0
printf '%064d  %s\n' 0 "$archive" >"$tmp/bad/SHA256SUMS"
rm -f "$tmp/bad/SHA256SUMS.sig" && sign "$tmp/bad"
refuses "bad checksum" "$tmp/bad" "$tmp/d1"
grep -q "checksum mismatch" "$tmp/out"
make_release "$tmp/noline" v1.0.0
printf '%064d  other.tar.gz\n' 0 >"$tmp/noline/SHA256SUMS"
rm -f "$tmp/noline/SHA256SUMS.sig" && sign "$tmp/noline"
refuses "missing line" "$tmp/noline" "$tmp/d2"
grep -q "no line for $archive" "$tmp/out"
make_release "$tmp/good" v1.0.0
mkdir "$tmp/bin"
for t in sh curl tar gzip mktemp uname awk cut mkdir cp chmod mv rm cat ssh-keygen; do ln -s "$(command -v "$t")" "$tmp/bin/$t"; done
refuses "no sha tool" "$tmp/good" "$tmp/d3" PATH="$tmp/bin"
grep -q "no sha256sum or shasum" "$tmp/out"

# INST-4 (release-signing-spec.md): a release whose SHA256SUMS is not signed by the trusted key
# installs nothing: a re-hashed tampered archive, a signature by another key, no signature, and no
# ssh-keygen; the escape hatch installs with a warning.
make_release "$tmp/tampered" v1.0.0
printf 'evil\n' >"$tmp/tampered/src/proofbound" && tar -C "$tmp/tampered/src" -czf "$tmp/tampered/$archive" proofbound LICENSE
(cd "$tmp/tampered" && sha256sum "$archive" >SHA256SUMS)
refuses "re-hashed tampered archive" "$tmp/tampered" "$tmp/s1"
grep -q "not signed by the Proofbound release key" "$tmp/out"
make_release "$tmp/otherkey" v1.0.0
rm "$tmp/otherkey/SHA256SUMS.sig" && sign "$tmp/otherkey" "$tmp/other"
refuses "signed by another key" "$tmp/otherkey" "$tmp/s2"
grep -q "not signed by the Proofbound release key" "$tmp/out"
make_release "$tmp/nosig" v1.0.0
rm "$tmp/nosig/SHA256SUMS.sig"
refuses "no signature" "$tmp/nosig" "$tmp/s3"
grep -q "this release has no signature" "$tmp/out"
mkdir "$tmp/bin2"
for t in sh curl tar gzip mktemp uname awk cut mkdir cp chmod mv rm cat sha256sum; do ln -s "$(command -v "$t")" "$tmp/bin2/$t"; done
refuses "no ssh-keygen" "$tmp/good" "$tmp/s4" PATH="$tmp/bin2"
grep -q "ssh-keygen (OpenSSH 8.1 or later) is needed" "$tmp/out"
refuses "escape hatch other than =1" "$tmp/nosig" "$tmp/s7" PROOFBOUND_INSECURE_SKIP_SIGNATURE=yes
grep -q "this release has no signature" "$tmp/out"
# An ssh-keygen without -Y (OpenSSH before 8.1) is named as too old, never as tampering (review F2).
mkdir "$tmp/oldssh"
printf '#!/bin/sh\necho "ssh-keygen: unknown option -- Y" >&2\necho "usage: ssh-keygen [-q] [-b bits]" >&2\nexit 1\n' >"$tmp/oldssh/ssh-keygen"
chmod 0755 "$tmp/oldssh/ssh-keygen"
refuses "old ssh-keygen" "$tmp/good" "$tmp/s8" PATH="$tmp/oldssh:$PATH"
grep -q "too old to check the release signature" "$tmp/out"
run_install "$tmp/nosig" "$tmp/s5" PROOFBOUND_INSECURE_SKIP_SIGNATURE=1 >"$tmp/out" 2>&1
[[ -x $tmp/s5/proofbound ]] && grep -q "signature was NOT checked" "$tmp/out"
# The embedded key is the real release key: without the override, a test-signed release is refused.
if env PROOFBOUND_BASE_URL="file://$tmp/good" PROOFBOUND_INSTALL_DIR="$tmp/s6" sh "$repo/install.sh" >"$tmp/out" 2>&1; then
  echo "install.test: a test-key release installed against the embedded key" >&2; exit 1
fi
grep -q "not signed by the Proofbound release key" "$tmp/out" || { echo "install.test: embedded-key refusal for the wrong reason" >&2; cat "$tmp/out" >&2; exit 1; }

# INST-2: a good release installs, prints its version, and replaces an older binary.
run_install "$tmp/good" "$tmp/d4" >"$tmp/out"
[[ -x $tmp/d4/proofbound && $("$tmp/d4/proofbound" version) == "proofbound v1.0.0" ]]
grep -q "installed proofbound v1.0.0" "$tmp/out"
make_release "$tmp/newer" v1.1.0
run_install "$tmp/newer" "$tmp/d4" >/dev/null
[[ $("$tmp/d4/proofbound" version) == "proofbound v1.1.0" ]]
[[ -z $(find "$tmp/d4" -name '.proofbound.tmp.*') ]]

# INST-3: an older proofbound earlier on PATH is named in a warning; none when the install comes first.
mkdir "$tmp/old"
printf '#!/bin/sh\necho "proofbound v0.0.1"\n' >"$tmp/old/proofbound"
chmod 0755 "$tmp/old/proofbound"
run_install "$tmp/newer" "$tmp/d4" PATH="$tmp/old:$tmp/d4:$PATH" >"$tmp/out"
grep -q "warning: $tmp/old/proofbound comes first on your PATH and will run instead (proofbound v0.0.1)" "$tmp/out"
run_install "$tmp/newer" "$tmp/d4" PATH="$tmp/d4:$tmp/old:$PATH" >"$tmp/out"
if grep -q "warning:" "$tmp/out"; then echo "install.test: a warning with the install first on PATH" >&2; exit 1; fi
echo "install.test: ok"

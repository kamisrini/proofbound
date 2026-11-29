#!/bin/sh
# Install the proofbound CLI.
#
#   curl -fsSL https://raw.githubusercontent.com/kamisrini/proofbound/main/install.sh | sh
#
# Environment (all optional):
#   PROOFBOUND_VERSION      a release tag such as v0.3.0 (default: the latest release)
#   PROOFBOUND_BASE_URL     where the archives and SHA256SUMS live; any URL curl accepts, file:// too
#   PROOFBOUND_INSTALL_DIR  where to put the binary (default: $HOME/.local/bin)
#   PROOFBOUND_TRUSTED_RELEASE_KEY  an "ssh-ed25519 AAAA..." public key to trust instead of the one
#                           below (your own test or mirror builds only)
#   PROOFBOUND_INSECURE_SKIP_SIGNATURE=1  install without checking the signature (not recommended)
#
# It checks that SHA256SUMS is signed by the Proofbound release key (ssh-keygen -Y verify), then
# checks the archive against SHA256SUMS, and installs nothing if either fails. The key below comes
# from this repository, so a signature proves the release files were not swapped after signing; it
# does not protect against a compromise of the repository itself. Fingerprint:
# SHA256:JJboh9f0sFMRXCiMbVxUSWuxRQT7+BKBtkSj9RU+33I. It never uses sudo.
# Contract: docs/plans/mvp-1-install-spec.md §2.3, docs/plans/release-signing-spec.md.
set -eu

fail() { echo "install.sh: $*" >&2; exit 1; }

release_key='ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIFLIwnIq3YYymWK+4jjvFefgK356m/6mi+yI2A3gCj3U'

repo_url=https://github.com/kamisrini/proofbound/releases
if [ -n "${PROOFBOUND_BASE_URL:-}" ]; then
  base=$PROOFBOUND_BASE_URL
elif [ -n "${PROOFBOUND_VERSION:-}" ]; then
  base=$repo_url/download/$PROOFBOUND_VERSION
else
  base=$repo_url/latest/download
fi
dest=${PROOFBOUND_INSTALL_DIR:-${HOME:?HOME is not set}/.local/bin}

case $(uname -s) in
  Linux) os=linux ;;
  Darwin) os=darwin ;;
  *) fail "unsupported system $(uname -s); download an archive from $repo_url by hand" ;;
esac
case $(uname -m) in
  x86_64 | amd64) arch=amd64 ;;
  aarch64 | arm64) arch=arm64 ;;
  *) fail "unsupported machine $(uname -m); download an archive from $repo_url by hand" ;;
esac
archive=proofbound_${os}_$arch.tar.gz

if command -v sha256sum >/dev/null 2>&1; then
  sha() { sha256sum "$1" | cut -d' ' -f1; }
elif command -v shasum >/dev/null 2>&1; then
  sha() { shasum -a 256 "$1" | cut -d' ' -f1; }
else
  fail "no sha256sum or shasum found; cannot check the download, so nothing was installed"
fi
command -v curl >/dev/null 2>&1 || fail "curl is required"
command -v tar >/dev/null 2>&1 || fail "tar is required"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM

echo "downloading $archive from $base"
curl -fsSL "$base/$archive" -o "$tmp/$archive" || fail "could not download $base/$archive"
curl -fsSL "$base/SHA256SUMS" -o "$tmp/SHA256SUMS" || fail "could not download $base/SHA256SUMS"

# The signature is checked before any checksum is read (docs/plans/release-signing-spec.md).
if [ "${PROOFBOUND_INSECURE_SKIP_SIGNATURE:-}" = 1 ]; then
  echo "warning: PROOFBOUND_INSECURE_SKIP_SIGNATURE=1: the release signature was NOT checked" >&2
else
  command -v ssh-keygen >/dev/null 2>&1 ||
    fail "ssh-keygen (OpenSSH 8.1 or later) is needed to check the release signature; nothing was installed (PROOFBOUND_INSECURE_SKIP_SIGNATURE=1 skips the check)"
  curl -fsSL "$base/SHA256SUMS.sig" -o "$tmp/SHA256SUMS.sig" ||
    fail "this release has no signature ($base/SHA256SUMS.sig); nothing was installed (releases before v0.3.2 are unsigned: PROOFBOUND_INSECURE_SKIP_SIGNATURE=1 installs one anyway)"
  printf 'proofbound-release %s\n' "${PROOFBOUND_TRUSTED_RELEASE_KEY:-$release_key}" >"$tmp/allowed_signers"
  if ! ssh-keygen -Y verify -f "$tmp/allowed_signers" -I proofbound-release -n proofbound-release \
    -s "$tmp/SHA256SUMS.sig" <"$tmp/SHA256SUMS" >/dev/null 2>"$tmp/verify.err"; then
    # An OpenSSH before 8.1 has no -Y: say so, rather than report tampering (review F2).
    if grep -qi -e 'illegal option' -e 'unknown option' -e '^usage:' "$tmp/verify.err"; then
      fail "this ssh-keygen is too old to check the release signature (OpenSSH 8.1 or later is needed); nothing was installed (PROOFBOUND_INSECURE_SKIP_SIGNATURE=1 skips the check)"
    fi
    fail "SHA256SUMS is not signed by the Proofbound release key; nothing was installed ($(head -c 200 "$tmp/verify.err" | tr '\n' ' '))"
  fi
fi

want=$(awk -v f="$archive" '$2 == f || $2 == "*" f { print $1 }' "$tmp/SHA256SUMS")
[ -n "$want" ] || fail "SHA256SUMS has no line for $archive; nothing was installed"
got=$(sha "$tmp/$archive")
[ "$got" = "$want" ] || fail "checksum mismatch for $archive (expected $want, got $got); nothing was installed"

mkdir "$tmp/x"
tar -xzf "$tmp/$archive" -C "$tmp/x" proofbound || fail "archive has no proofbound binary"
mkdir -p "$dest"
cp "$tmp/x/proofbound" "$dest/.proofbound.tmp.$$"
chmod 0755 "$dest/.proofbound.tmp.$$"
mv -f "$dest/.proofbound.tmp.$$" "$dest/proofbound"

echo "installed $("$dest/proofbound" version) to $dest/proofbound"
case ":$PATH:" in
  *":$dest:"*)
    # An older proofbound earlier on PATH would run instead of this one (DEF-INSTALL-PATH-SHADOW-001).
    found=$(command -v proofbound 2>/dev/null || true)
    if [ -n "$found" ] && [ "$found" != "$dest/proofbound" ]; then
      echo "warning: $found comes first on your PATH and will run instead ($("$found" version 2>/dev/null || echo "unknown version")); remove it or put $dest earlier on PATH"
    fi
    ;;
  *) echo "note: $dest is not on your PATH; add it, e.g.  export PATH=\"$dest:\$PATH\"" ;;
esac

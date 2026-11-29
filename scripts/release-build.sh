#!/usr/bin/env bash
# Build reproducible per-OS release archives of the proofbound CLI plus SHA256SUMS.
#
#   scripts/release-build.sh [--allow-dirty] [--unsigned] <version> [outdir]    # outdir defaults to dist/
#
# SHA256SUMS is signed (SHA256SUMS.sig, `ssh-keygen -Y sign`, namespace proofbound-release) with the
# maintainer's release key: $PROOFBOUND_RELEASE_KEY, default ~/.config/proofbound/release-key. The key
# must be a regular 0600 file outside any git work tree. --unsigned skips signing (tests and demos
# only; install.sh refuses an unsigned release). Contract: docs/plans/release-signing-spec.md.
#
# Contract: docs/plans/mvp-1-install-spec.md §2.2 (REL-1, REL-2). Archive names carry no version
# (proofbound_<os>_<arch>.tar.gz) so a "latest" download URL is stable; the version is stamped into
# the binary. PROOFBOUND_RELEASE_TARGETS ("os/arch ...") narrows the target list, for tests.
# No PostgreSQL binary is ever packed: the archive holds the CLI and LICENSE only.
# Maintainer side, Linux only: it needs GNU tar and sha256sum (macOS's bsdtar lacks the flags that
# make archives reproducible). Installing (install.sh) works on Linux and macOS.
set -euo pipefail

usage() { echo "usage: $0 [--allow-dirty] [--unsigned] <vMAJOR.MINOR.PATCH[-pre]> [outdir]" >&2; exit 2; }

allow_dirty=0
unsigned=0
while [[ ${1:-} == --* ]]; do
  case $1 in
    --allow-dirty) allow_dirty=1 ;;
    --unsigned) unsigned=1 ;;
    *) usage ;;
  esac
  shift
done
version=${1:-}
[[ $version =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$ ]] || usage
(($# <= 2)) || usage

repo=$(git -C "$(dirname "$0")" rev-parse --show-toplevel)
outdir=${2:-$repo/dist}
if [[ -d $outdir ]] && [[ -n $(ls -A "$outdir") ]]; then
  echo "release-build: $outdir is not empty; pass an empty or new directory" >&2
  exit 1
fi
if ((allow_dirty == 0)) && ! git -C "$repo" diff --quiet HEAD --; then
  echo "release-build: tracked files differ from HEAD; commit first or pass --allow-dirty" >&2
  exit 1
fi
command -v go >/dev/null || { echo "release-build: go is required" >&2; exit 1; }
command -v sha256sum >/dev/null && tar --version 2>/dev/null | grep -q 'GNU tar' || {
  echo "release-build: needs GNU tar and sha256sum (build releases on Linux)" >&2
  exit 1
}
if ((unsigned == 0)); then
  key=${PROOFBOUND_RELEASE_KEY:-${HOME:?HOME is not set}/.config/proofbound/release-key}
  command -v ssh-keygen >/dev/null || { echo "release-build: ssh-keygen is required to sign (or pass --unsigned)" >&2; exit 1; }
  [[ -f $key && ! -L $key ]] || { echo "release-build: no release key at $key (a regular file; or pass --unsigned)" >&2; exit 1; }
  [[ $(stat -c %a "$key") == 600 ]] || { echo "release-build: $key must have mode 600" >&2; exit 1; }
  if git -C "$(dirname "$key")" rev-parse --git-dir >/dev/null 2>&1; then
    echo "release-build: $key is inside a git work tree; keep the release key outside every repository" >&2
    exit 1
  fi
  # The key must be the one install.sh trusts, or nobody could install this release (review F1).
  # PROOFBOUND_TRUSTED_RELEASE_KEY names another public key, for test and demo builds.
  trusted=${PROOFBOUND_TRUSTED_RELEASE_KEY:-$(sed -n "s/^release_key='\(.*\)'$/\1/p" "$repo/install.sh")}
  [[ -n $trusted ]] || { echo "release-build: cannot read release_key from $repo/install.sh" >&2; exit 1; }
  have=$(ssh-keygen -y -f "$key" 2>/dev/null | cut -d' ' -f1,2)
  [[ $have == "$(printf '%s' "$trusted" | cut -d' ' -f1,2)" ]] || {
    echo "release-build: $key is not the release key install.sh trusts ($trusted); nobody could install this release" >&2
    exit 1
  }
fi

targets=${PROOFBOUND_RELEASE_TARGETS:-"linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64"}
epoch=$(git -C "$repo" log -1 --format=%ct HEAD)
mkdir -p "$outdir"
outdir=$(cd "$outdir" && pwd)
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT

for target in $targets; do
  os=${target%/*}
  arch=${target#*/}
  [[ $os =~ ^(linux|darwin|windows)$ && $arch =~ ^(amd64|arm64)$ ]] || {
    echo "release-build: unsupported target $target" >&2
    exit 2
  }
  exe=proofbound
  [[ $os == windows ]] && exe=proofbound.exe
  dir="$stage/${os}_$arch"
  mkdir -p "$dir"
  (cd "$repo/kernel" && CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -buildvcs=false \
    -ldflags "-s -w -buildid= -X github.com/kamisrini/proofbound/kernel/internal/cli.Version=$version" \
    -o "$dir/$exe" ./cmd/proofbound)
  cp "$repo/LICENSE" "$dir/LICENSE"
  chmod 0755 "$dir/$exe"
  chmod 0644 "$dir/LICENSE"
  archive="proofbound_${os}_$arch.tar.gz"
  tar -C "$dir" --sort=name --mtime="@$epoch" --owner=0 --group=0 --numeric-owner \
    -cf - LICENSE "$exe" | gzip -n -9 >"$outdir/$archive"
  echo "built $archive"
done

# The warranty verify page (docs/plans/ui-reviewer-spec.md §2.3): the warranty check compiled to
# WebAssembly inside one self-contained HTML file. A release asset, never part of a bundle.
if [[ -d $repo/kernel/cmd/proofbound-verify ]]; then
  (cd "$repo/kernel" && CGO_ENABLED=0 GOOS=js GOARCH=wasm go build -trimpath -buildvcs=false \
    -ldflags "-s -w -buildid=" -o "$stage/verify.wasm" ./cmd/proofbound-verify &&
    go run ./cmd/proofbound-verify -wasm "$stage/verify.wasm" -exec "$(go env GOROOT)/lib/wasm/wasm_exec.js" \
      -version "$version" -o "$outdir/proofbound-verify.html")
  echo "built proofbound-verify.html"
fi

(cd "$outdir" && shopt -s nullglob && LC_ALL=C sha256sum proofbound_*.tar.gz proofbound-verify.htm[l] | LC_ALL=C sort -k2 >SHA256SUMS)
echo "wrote $outdir/SHA256SUMS ($version)"
if ((unsigned == 0)); then
  ssh-keygen -q -Y sign -f "$key" -n proofbound-release "$outdir/SHA256SUMS" ||
    { echo "release-build: signing SHA256SUMS failed" >&2; exit 1; }
  printf 'proofbound-release %s\n' "$trusted" >"$stage/allowed_signers"
  ssh-keygen -Y verify -f "$stage/allowed_signers" -I proofbound-release -n proofbound-release \
    -s "$outdir/SHA256SUMS.sig" <"$outdir/SHA256SUMS" >/dev/null 2>&1 ||
    { echo "release-build: SHA256SUMS.sig does not verify against the trusted key" >&2; exit 1; }
  echo "wrote $outdir/SHA256SUMS.sig (key $(ssh-keygen -lf "$key" | cut -d' ' -f2))"
else
  echo "release-build: UNSIGNED (--unsigned); install.sh refuses this release without PROOFBOUND_TRUSTED_RELEASE_KEY or the escape hatch"
fi

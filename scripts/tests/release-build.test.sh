#!/usr/bin/env bash
# REL-1 / REL-2 of docs/plans/mvp-1-install-spec.md.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
repo=$PWD
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT

expect_fail() { # <code> <message-substring> <cmd...>
  local want=$1 msg=$2; shift 2
  local code=0
  "$@" >"$tmp/out" 2>&1 || code=$?
  [[ $code == "$want" ]] || { echo "release-build.test: want exit $want, got $code: $*" >&2; cat "$tmp/out" >&2; exit 1; }
  grep -q -- "$msg" "$tmp/out" || { echo "release-build.test: missing '$msg': $*" >&2; cat "$tmp/out" >&2; exit 1; }
}

# REL-1: refusals, in a fixture repository holding only the script (it never reaches go build).
fx=$tmp/fixture
mkdir -p "$fx/scripts"
cp scripts/release-build.sh "$fx/scripts/"
cp install.sh "$fx/install.sh"
printf 'x\n' >"$fx/LICENSE"
git -C "$fx" init -q
git -C "$fx" config user.email fixture@example.invalid
git -C "$fx" config user.name fixture
git -C "$fx" add . && git -C "$fx" commit -qm fixture
expect_fail 2 usage bash "$fx/scripts/release-build.sh" 1.2.3 "$tmp/o1"
expect_fail 2 usage bash "$fx/scripts/release-build.sh" v1.2 "$tmp/o1"
mkdir -p "$tmp/full" && touch "$tmp/full/x"
expect_fail 1 "not empty" bash "$fx/scripts/release-build.sh" v1.2.3 "$tmp/full"
printf 'y\n' >>"$fx/LICENSE"
expect_fail 1 "differ from HEAD" bash "$fx/scripts/release-build.sh" v1.2.3 "$tmp/o2"
[[ ! -e $tmp/o2 ]] || { echo "release-build.test: refused build created its outdir" >&2; exit 1; }
git -C "$fx" checkout -q -- LICENSE

# SIGN-1 (release-signing-spec.md): the release key must be a regular 0600 file outside any work tree.
ssh-keygen -q -t ed25519 -N '' -C test -f "$tmp/key"
expect_fail 1 "no release key" env PROOFBOUND_RELEASE_KEY="$tmp/missing" bash "$fx/scripts/release-build.sh" v1.2.3 "$tmp/o3"
ln -s "$tmp/key" "$tmp/keylink"
expect_fail 1 "no release key" env PROOFBOUND_RELEASE_KEY="$tmp/keylink" bash "$fx/scripts/release-build.sh" v1.2.3 "$tmp/o3"
cp "$tmp/key" "$tmp/key644" && chmod 0644 "$tmp/key644"
expect_fail 1 "must have mode 600" env PROOFBOUND_RELEASE_KEY="$tmp/key644" bash "$fx/scripts/release-build.sh" v1.2.3 "$tmp/o3"
cp "$tmp/key" "$fx/key" && chmod 0600 "$fx/key"
expect_fail 1 "inside a git work tree" env PROOFBOUND_RELEASE_KEY="$fx/key" bash "$fx/scripts/release-build.sh" v1.2.3 "$tmp/o3"
rm "$fx/key"
cp "$tmp/key" "$fx/.git/key" && chmod 0600 "$fx/.git/key"
expect_fail 1 "inside a git work tree" env PROOFBOUND_RELEASE_KEY="$fx/.git/key" bash "$fx/scripts/release-build.sh" v1.2.3 "$tmp/o3"
rm "$fx/.git/key"
# A valid key that is not the one install.sh trusts is refused before anything is built (review F1).
expect_fail 1 "not the release key install.sh trusts" env PROOFBOUND_RELEASE_KEY="$tmp/key" bash "$fx/scripts/release-build.sh" v1.2.3 "$tmp/o3"
[[ ! -e $tmp/o3 ]] || { echo "release-build.test: refused build created its outdir" >&2; exit 1; }

# REL-2: two builds of the same tree are byte-identical; version stamped; archive holds two entries.
export PROOFBOUND_RELEASE_TARGETS=linux/amd64
PROOFBOUND_RELEASE_KEY="$tmp/key" PROOFBOUND_TRUSTED_RELEASE_KEY="$(cut -d' ' -f1,2 "$tmp/key.pub")" \
  scripts/release-build.sh --allow-dirty v0.0.0-test "$tmp/a" >/dev/null
scripts/release-build.sh --allow-dirty --unsigned v0.0.0-test "$tmp/b" >/dev/null
# SIGN-2: the signed build's SHA256SUMS.sig verifies with the key; the unsigned build has none.
printf 'proofbound-release %s\n' "$(cut -d' ' -f1,2 "$tmp/key.pub")" >"$tmp/signers"
ssh-keygen -Y verify -f "$tmp/signers" -I proofbound-release -n proofbound-release -s "$tmp/a/SHA256SUMS.sig" <"$tmp/a/SHA256SUMS" >/dev/null 2>&1 ||
  { echo "release-build.test: SHA256SUMS.sig does not verify" >&2; exit 1; }
[[ ! -e $tmp/b/SHA256SUMS.sig ]] || { echo "release-build.test: --unsigned wrote a signature" >&2; exit 1; }
cmp "$tmp/a/SHA256SUMS" "$tmp/b/SHA256SUMS" || { echo "release-build.test: SHA256SUMS differ" >&2; exit 1; }
cmp "$tmp/a/proofbound_linux_amd64.tar.gz" "$tmp/b/proofbound_linux_amd64.tar.gz"
(cd "$tmp/a" && sha256sum -c --quiet SHA256SUMS)
# CLI-INV-79: the warranty verify page is built and listed (a silently skipped page must fail here).
[[ -s $tmp/a/proofbound-verify.html ]] && grep -q ' proofbound-verify.html$' "$tmp/a/SHA256SUMS" ||
  { echo "release-build.test: proofbound-verify.html missing or not in SHA256SUMS" >&2; exit 1; }
entries=$(tar -tzf "$tmp/a/proofbound_linux_amd64.tar.gz" | tr '\n' ' ')
[[ $entries == "LICENSE proofbound " ]] || { echo "release-build.test: entries '$entries'" >&2; exit 1; }
mkdir "$tmp/x" && tar -xzf "$tmp/a/proofbound_linux_amd64.tar.gz" -C "$tmp/x"
[[ $(cd "$tmp" && "$tmp/x/proofbound" version) == "proofbound v0.0.0-test" ]] || { echo "release-build.test: version not stamped" >&2; exit 1; }
cmp -s "$tmp/x/LICENSE" "$repo/LICENSE"
# No git state in the binary: otherwise a clone with an untracked file builds different bytes.
if go version -m "$tmp/x/proofbound" | grep -q 'vcs\.'; then echo "release-build.test: binary embeds vcs.* stamps" >&2; exit 1; fi
echo "release-build.test: ok"

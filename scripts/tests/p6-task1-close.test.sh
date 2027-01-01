#!/usr/bin/env bash
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/repo"
cp -a .claude README.md Makefile docs gates kernel scripts "$tmp/repo/"

P6_TASK1_ROOT="$tmp/repo" bash "$tmp/repo/scripts/p6-task1-close.sh" --write
P6_TASK1_ROOT="$tmp/repo" bash "$tmp/repo/scripts/p6-task1-close.sh" --check

sed -i '/make gates-canary/d' "$tmp/repo/README.md"
if P6_TASK1_ROOT="$tmp/repo" bash "$tmp/repo/scripts/p6-task1-close.sh" --check >/dev/null 2>&1; then
  echo 'missing documented target was accepted' >&2
  exit 1
fi
cp README.md "$tmp/repo/README.md"

sed -i '/gates\/intent-reference-integrity.yaml/d' "$tmp/repo/docs/gates.md"
if P6_TASK1_ROOT="$tmp/repo" bash "$tmp/repo/scripts/p6-task1-close.sh" --check >/dev/null 2>&1; then
  echo 'unregistered gate path was accepted' >&2
  exit 1
fi
cp docs/gates.md "$tmp/repo/docs/gates.md"

# Expire the ADVISORY rows, whatever their review date is, and confirm rejection.
sed -i -E '/\| ADVISORY/s/\| 20[0-9]{2}-[0-9]{2}-[0-9]{2}/| 2026-01-01/' "$tmp/repo/docs/gates.md"
cmp -s docs/gates.md "$tmp/repo/docs/gates.md" && { echo 'no advisory row was expired' >&2; exit 1; }
if P6_TASK1_ROOT="$tmp/repo" bash "$tmp/repo/scripts/p6-task1-close.sh" --check >/dev/null 2>&1; then
  echo 'expired advisory was accepted' >&2
  exit 1
fi

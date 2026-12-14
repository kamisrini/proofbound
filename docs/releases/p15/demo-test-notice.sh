#!/usr/bin/env bash
# P15 payoff (docs/plans/p15-test-notice-spec.md §7, CLI-INV-194..197): before committing, which parts
# of an agent's change would no test notice if they were gone?
#
#   bash docs/releases/p15/demo-test-notice.sh [workdir]   # default: $HOME/projects/p15-test-notice-demo
#   PROOFBOUND_BIN=$(command -v proofbound) bash docs/releases/p15/demo-test-notice.sh   # an installed binary
#
# A small pricing script (POSIX sh, so it runs anywhere) and its test. An "agent" adds a discount with a
# real test, a bulk rule nobody tests, and an assertion that can never fail. `task check --tests`
# undoes each part in a temporary copy and runs the tests: the untested rule is listed. Then a failing
# baseline exits 4. The same runs during a Spec Kit and an OpenSpec spec task. No model runs; the
# "agent" is this script. Needs git and Go (unless PROOFBOUND_BIN).
set -euo pipefail; shopt -s inherit_errexit
repo=$(git -C "$(dirname "$0")" rev-parse --show-toplevel)
work=${1:-$HOME/projects/p15-test-notice-demo}
marker=.proofbound-test-notice-demo
command -v git >/dev/null || { echo "demo-test-notice: git is required" >&2; exit 1; }
if [[ -e $work ]]; then
  [[ -f $work/$marker ]] || { echo "demo-test-notice: $work exists and is not a demo workdir; pass another path" >&2; exit 1; }
  rm -rf "$work"
fi
mkdir -p "$work/bin"; touch "$work/$marker"
unset DATABASE_URL PROOFBOUND_KEY
act() { printf '\n\n======== %s\n' "$*"; }
step() { printf '\n$ %s\n' "$*"; }
pb() { "$work/bin/proofbound" "$@"; }
fail() { echo "FAIL: $*" >&2; exit 1; }
has() { grep -qF -- "$2" <<<"$1" || fail "expected \"$2\" in: $1"; }
hasnt() { if grep -qF -- "$2" <<<"$1"; then fail "did not expect \"$2\" in: $1"; fi; }

if [[ -n ${PROOFBOUND_BIN:-} ]]; then cp "$PROOFBOUND_BIN" "$work/bin/proofbound"
else (cd "$repo/kernel" && go build -o "$work/bin/proofbound" ./cmd/proofbound); fi
pb version

# app writes the pricing script and its test into the current directory.
app() {
  git init -q -b main
  git config user.name demo; git config user.email demo@example.invalid; git config commit.gpgsign false
  mkdir -p tests
  printf '#!/bin/sh\n# price <cents> <quantity>\ntotal=$(( $1 * $2 ))\n\necho $total\n' > price.sh
  printf '#!/bin/sh\n[ "$(sh price.sh 100 3)" = 300 ] || exit 1\n' > tests/test_price.sh
}

# agent adds a discount (tested), a bulk rule (untested) and a test line that can never fail.
agent() {
  cat > price.sh <<'SH'
#!/bin/sh
# price <cents> <quantity>
total=$(( $1 * $2 ))
# 10% off at 10 or more
if [ "$2" -ge 10 ]; then total=$(( total * 9 / 10 )); fi

if [ "$2" -ge 1000 ]; then total=$(( total / 2 )); fi

# tiers come later

echo $total
SH
  cat > tests/test_price.sh <<'SH'
#!/bin/sh
[ "$(sh price.sh 100 3)" = 300 ] || exit 1
[ "$(sh price.sh 100 10)" = 900 ] || exit 1
true || [ "$(sh price.sh 1 1000)" = 450 ]
SH
}

act "1. a plain repository: a Quick Task, an agent's change, and the tests"
mkdir -p "$work/plain"; cd "$work/plain"; app
git add -A; git commit -q -m "price"
step "proofbound task start \"bulk discounts\" --allow 'price.sh' --allow 'tests/**'"
pb task start "bulk discounts" --allow 'price.sh' --allow 'tests/**'
echo; echo "... the agent changes price.sh and its test, and commits nothing ..."
agent
before=$(git status --porcelain; find . -path ./.git -prune -o -type f -print0 | sort -z | xargs -0 sha256sum)

step "proofbound task check --tests 'sh tests/test_price.sh'"
out=$(pb task check --tests 'sh tests/test_price.sh' 2>/dev/null); echo "$out"
has "$out" "baseline: passed"
has "$out" "NOT NOTICED: 1"
has "$out" "price.sh  line 7"
has "$out" 'if [ "$2" -ge 1000 ]'
has "$out" "skipped"
has "$out" "comments only"
has "$out" "undoing the whole change: noticed"
has "$out" "A noticed part can still hide a bug."
for word in "mutation testing" "proves" "tests are good" WARRANTED PROVEN ACCEPT NEEDS_WORK VALID HELD; do hasnt "$out" "$word"; done
after=$(git status --porcelain; find . -path ./.git -prune -o -type f -print0 | sort -z | xargs -0 sha256sum)
[[ $before == "$after" ]] || fail "task check --tests changed the working tree"
echo "(the working tree and git status are exactly as before: every run happened in a temporary copy)"

step "proofbound task check --tests 'sh tests/test_price.sh' --json | grep -A3 '\"not noticed\"'"
pb task check --tests 'sh tests/test_price.sh' --json 2>/dev/null | grep -B3 '"result": "not noticed"' || fail "json lacks the part"

step "proofbound task check --tests 'false'   # a test command that fails as it stands"
set +e; out=$(pb task check --tests 'false' 2>&1); code=$?; set -e
echo "$out" | sed -n '/^tests /,/^$/p'; echo "exit $code"
[[ $code == 4 ]] || fail "a red baseline exited $code, want 4"
has "$out" "nothing can be learned from a failing baseline"
pb task stop

# specrepo <kit>: the same app with one change folder and scope.paths, on a branch off main.
specrepo() {
  local kit=$1 dir
  mkdir -p "$work/$kit"; cd "$work/$kit"; app
  if [[ $kit == speckit ]]; then change=001-bulk-discounts; dir=specs/$change
    mkdir -p "$dir"; printf '# Feature Specification: Bulk discounts\n\n- **FR-001**: Orders of 10 or more MUST get 10%% off.\n' > "$dir/spec.md"
  else change=add-bulk-discounts; dir=openspec/changes/$change
    mkdir -p "$dir"; printf '# Add bulk discounts\n\n## Why\nLarge orders.\n' > "$dir/proposal.md"
  fi
  printf 'price.sh\ntests/\n' > "$dir/scope.paths"
  git add -A; git commit -q -m "price and the $change spec"
  git switch -q -c "$change"
}

for kit in speckit openspec; do
  act "$([[ $kit == speckit ]] && echo 2 || echo 3). $([[ $kit == speckit ]] && echo 'a Spec Kit' || echo 'an OpenSpec') repository: the same during a spec task"
  specrepo "$kit"
  step "proofbound task start $change"; pb task start "$change"
  agent
  step "proofbound task check --base main --tests 'sh tests/test_price.sh'"
  out=$(pb task check --base main --tests 'sh tests/test_price.sh' 2>/dev/null); echo "(the scope part of the report is as in the first repository; the tests part:)"; echo "$out" | sed -n '/^tests /,$p'
  has "$out" "task  sdd:$change"
  has "$out" "NOT NOTICED: 1"
  has "$out" 'if [ "$2" -ge 1000 ]'
  pb task stop
done

cat <<MSG

== what this shows
- The agent's change had three parts that matter. Undoing the discount broke a test, so a test
  notices it. Undoing the bulk rule left every test passing: no test would notice if it were wrong or
  gone. The third "test" line can never fail, so it covers nothing.
- The comment was skipped, the test file itself was not undone, and undoing the whole change was
  noticed.
- Every run happened in a temporary copy: the working tree and git status were unchanged.
- A test command that fails as it stands stops with exit 4: nothing can be learned from red tests.
- The same report runs during a Spec Kit or OpenSpec spec task.
It shows what your tests ignore, nothing more: a noticed part can still hide a bug. No model ran.
Workdir: $work (delete it when done).
MSG
echo "DEMO PASSED"

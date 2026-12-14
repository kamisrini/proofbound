#!/usr/bin/env bash
# P16 payoff (docs/plans/p16-solo-lock-spec.md §11, CLI-INV-198..203): one person locks what a pricing
# script does, with no spec, key or reviewer, and learns whether an agent's change kept it.
#
#   bash docs/releases/p16/demo-solo-lock.sh [workdir]   # default: $HOME/projects/p16-solo-lock-demo
#   PROOFBOUND_BIN=$(command -v proofbound) bash docs/releases/p16/demo-solo-lock.sh   # an installed binary
#
# A small pricing script (POSIX sh) and its test. The person runs `lock add`: the exact outputs of two
# commands are recorded, and the tests are checked against broken copies of the code. Then an "agent"
# refactors (held), changes a price (changed), edits the test to pass (tests edited), and adds code
# nothing exercises (too weak to tell). An intended change is recorded with `lock add --again`, and
# `lock promote` prints the team lock it would become. The same runs on a Spec Kit and an OpenSpec
# repository. No model runs; the "agent" is this script. Needs git and Go (unless PROOFBOUND_BIN).
set -euo pipefail; shopt -s inherit_errexit
repo=$(git -C "$(dirname "$0")" rev-parse --show-toplevel)
work=${1:-$HOME/projects/p16-solo-lock-demo}
marker=.proofbound-solo-lock-demo
command -v git >/dev/null || { echo "demo-solo-lock: git is required" >&2; exit 1; }
if [[ -e $work ]]; then
  [[ -f $work/$marker ]] || { echo "demo-solo-lock: $work exists and is not a demo workdir; pass another path" >&2; exit 1; }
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
# check: lock check, its output shown, its exit code in $code.
check() { set +e; out=$(pb lock check "$@" 2>/dev/null); code=$?; set -e; echo "$out"; echo "(exit $code)"; }

if [[ -n ${PROOFBOUND_BIN:-} ]]; then cp "$PROOFBOUND_BIN" "$work/bin/proofbound"
else (cd "$repo/kernel" && go build -o "$work/bin/proofbound" ./cmd/proofbound); fi
pb version

# price <cents> <quantity>, run as `sh src/price.sh`. No comment or #! line: deleting one changes
# nothing, so no test could notice, and it would count against the lock's strength.
price='unit=$1
qty=$2
total=$(( unit * qty ))
discount=0
if [ "$qty" -ge 10 ]; then
  discount=10
fi
if [ "$qty" -ge 1000 ]; then
  discount=55
fi
total=$(( total * (100 - discount) / 100 ))
tax=$(( total / 20 ))
total=$(( total + tax ))
echo "total $total"
echo "discount $discount"
echo "tax $tax"'

# app writes the pricing script and its test into the current directory.
app() {
  git init -q -b main
  git config user.name demo; git config user.email demo@example.invalid; git config commit.gpgsign false
  mkdir -p src tests
  printf '%s\n' "$price" > src/price.sh
  cat > tests/test_price.sh <<'SH'
#!/bin/sh
[ "$(sh src/price.sh 100 3 | tr '\n' ' ')" = "total 315 discount 0 tax 15 " ] || exit 1
[ "$(sh src/price.sh 100 10 | tr '\n' ' ')" = "total 945 discount 10 tax 45 " ] || exit 1
SH
}

add="proofbound lock add pricing --area 'src/**' --checks 'tests/**' --build 'sh -n src/price.sh' --run 'sh tests/test_price.sh' --case 'bulk=sh src/price.sh 100 1000' --case 'small=sh src/price.sh 7 3' --control-ext .sh --mutants 10"
lockadd() {
  pb lock add pricing --area 'src/**' --checks 'tests/**' --build 'sh -n src/price.sh' --run 'sh tests/test_price.sh' \
    --case 'bulk=sh src/price.sh 100 1000' --case 'small=sh src/price.sh 7 3' --control-ext .sh --mutants 10 2>/dev/null
}

act "1. a plain repository: lock the pricing script, then four agent changes"
mkdir -p "$work/plain"; cd "$work/plain"; app
git add -A; git commit -q -m "pricing"
step "$add"
out=$(lockadd); echo "$out"
has "$out" "held (unverified)"
step "git add .proofbound && git commit -m 'lock pricing'"
git add .proofbound; git commit -q -m "lock pricing"

echo; echo "... the agent refactors: the tax is computed another way, every output the same ..."
sed -i.bak 's|^tax=$(( total / 20 ))$|tax=$(( total * 5 / 100 ))|' src/price.sh; rm -f src/price.sh.bak
step "proofbound lock check"; check
has "$out" "held (unverified)"; [[ $code == 0 ]] || fail "held exited $code"
git checkout -q src/price.sh

echo; echo "... the agent changes the bulk discount from 55% to 50% ..."
sed -i.bak 's/discount=55/discount=50/' src/price.sh; rm -f src/price.sh.bak
step "proofbound lock check"; check
has "$out" "changed"; has "$out" 'case bulk: line 1 differs: got "total 52500", recorded "total 47250"'
[[ $code == 3 ]] || fail "changed exited $code, want 3"
git checkout -q src/price.sh

echo; echo "... the agent edits the test so its own change would pass ..."
printf 'true\n' >> tests/test_price.sh
step "proofbound lock check"; check
has "$out" "tests edited"; has "$out" "tests/test_price.sh: changed"; has "$out" "nothing was run"
[[ $code == 3 ]] || fail "tests edited exited $code, want 3"
git checkout -q tests/test_price.sh

echo; echo "... the agent adds code that no test or case exercises ..."
for i in 1 2 3 4 5 6 7 8 9; do echo "echo note$i >/dev/null" >> src/price.sh; done
step "proofbound lock check"; check
has "$out" "too weak to tell"; has "$out" "below the floor"
[[ $code == 3 ]] || fail "too weak exited $code, want 3"
git checkout -q src/price.sh

echo; echo "... the person decides bulk orders get 50% after all ..."
sed -i.bak 's/discount=55/discount=50/' src/price.sh; rm -f src/price.sh.bak
step "proofbound lock add pricing --again"
out=$(pb lock add pricing --again 2>/dev/null); echo "$out"
has "$out" "recorded output of bulk: changed"
step "proofbound lock check"; check
has "$out" "re-recorded since your last commit"; has "$out" "held (unverified)"
step "git commit -am 'bulk orders: 50%'"
git commit -qam "bulk orders: 50%"
check >/dev/null; has "$out" "last changed in"; has "$out" "bulk orders: 50%"

before=$(git status --porcelain)
step "proofbound lock promote pricing | head -12"
pb lock promote pricing | head -12
out=$(pb lock promote pricing); has "$out" "fl- key, which you do not hold"
[[ $(git status --porcelain) == "$before" ]] || fail "lock promote changed git status"
echo "(git status is unchanged: promote writes nothing)"

all=$(cd "$work/plain" && pb lock check 2>&1; pb lock list 2>&1; true)
for word in HELD FAIL WEAK WARRANTED PROVEN ACCEPT NEEDS_WORK VALID; do
  if grep -qw -- "$word" <<<"$all"; then fail "an output prints $word"; fi
done

# specrepo <kit>: the same app with a change folder, on a branch off main.
specrepo() {
  local kit=$1 dir
  mkdir -p "$work/$kit"; cd "$work/$kit"; app
  if [[ $kit == speckit ]]; then dir=specs/001-pricing
    mkdir -p "$dir"; printf '# Feature Specification: Pricing\n\n- **FR-001**: Orders of 1000 or more MUST get 55%% off.\n' > "$dir/spec.md"
  else dir=openspec/changes/add-pricing
    mkdir -p "$dir"; printf '# Add pricing\n\n## Why\nBulk orders.\n' > "$dir/proposal.md"
  fi
  git add -A; git commit -q -m "pricing and its spec"
}

for kit in speckit openspec; do
  act "$([[ $kit == speckit ]] && echo 2 || echo 3). $([[ $kit == speckit ]] && echo 'a Spec Kit' || echo 'an OpenSpec') repository: the same lock, no init"
  specrepo "$kit"
  step "$add"; lockadd >/dev/null; git add .proofbound; git commit -q -m "lock pricing"
  echo "(locked and committed)"
  sed -i.bak 's/discount=55/discount=50/' src/price.sh; rm -f src/price.sh.bak
  step "proofbound lock check   # after the agent's price change"; check
  has "$out" "changed"; [[ $code == 3 ]] || fail "$kit: changed exited $code"
  git checkout -q src/price.sh
  check >/dev/null; has "$out" "held (unverified)"; [[ $code == 0 ]] || fail "$kit: held exited $code"
  echo "(and held again once the change is undone)"
done

cat <<MSG

== what this shows
- With no spec, key or reviewer, one person locked what the pricing script does: the exact output of
  two commands, and tests shown to catch broken copies of the code (most one-line deletions noticed).
- An agent's refactor that kept every output: held (unverified).
- An agent's price change: changed, naming the case and the line that differs; exit 3, so a
  pre-commit hook can stop there.
- An agent's edit to the test: tests edited, and nothing was run.
- Code nothing exercises: too weak to tell, because the tests would no longer notice it broken.
- An intended change is the person's act on the lock (lock add --again), shown until committed.
- lock promote prints the team lock it would become; it counts only after a CI seal by a key the
  person does not hold. A solo lock is unverified, and is never evidence.
No model ran.
Workdir: $work (delete it when done).
MSG
echo "DEMO PASSED"

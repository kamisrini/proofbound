#!/usr/bin/env bash
# P13 payoff (docs/plans/p13-runnable-behavior-locks-spec.md §10, CLI-INV-181..187, W-INV-19): an agent
# rewrites code a person already proved, and a runnable behavior lock decides whether the rewrite kept
# the behavior, with no model and no person in the loop.
#
#   bash docs/releases/p13/demo-behavior-lock.sh [workdir]   # default: $HOME/projects/p13-lock-demo
#   PROOFBOUND_BIN=$(command -v proofbound) bash docs/releases/p13/demo-behavior-lock.sh   # an installed binary
#   PROOFBOUND_DEMO_KIT=openspec bash docs/releases/p13/demo-behavior-lock.sh   # an OpenSpec repository (default: speckit)
#
# In a new repository with a small billing module (awk), two people (a spec owner and an independent
# reviewer) prove its one promise, and the spec owner locks it: a frozen test, one recorded invoice and
# a floor on how many deliberate breakages the checks must catch. Then an agent rewrites the module:
#   1. the same behavior, written differently: HELD, and `check` says "reviewed by behavior lock";
#   2. a different tax rounding: FAIL, naming the invoice line that changed;
#   3. the same rounding plus an edit to the lock's test so it passes: refused, and judged with the
#      frozen test it still FAILS;
#   4. a rewrite that checks its own source bytes (so every mutant "fails"): FAIL, a control was caught;
#   5. a second lock whose test asserts nothing: WEAK, and `check` refuses acceptance;
#   6. the spec owner records the new rounding as the expected invoice; the rounding rewrite, rebased
#      onto that, is HELD.
# The demo plays both people, the agent and the three CI jobs (seed, run, seal), and says so. Every key
# is a DEMO key made here, outside any repository. Nothing is pushed anywhere. Needs git, jq, awk, Go
# (unless PROOFBOUND_BIN is set) and the embedded database's port 55432.
set -euo pipefail; shopt -s inherit_errexit
repo=$(git -C "$(dirname "$0")" rev-parse --show-toplevel)
kit=${PROOFBOUND_DEMO_KIT:-speckit}
[[ $kit == speckit || $kit == openspec ]] || { echo "demo-behavior-lock: PROOFBOUND_DEMO_KIT must be speckit or openspec" >&2; exit 2; }
work=${1:-$HOME/projects/p13-lock-demo}
marker=.proofbound-lock-demo
for tool in jq git awk; do command -v "$tool" >/dev/null || { echo "demo-behavior-lock: $tool is required" >&2; exit 1; }; done
if [[ -e $work ]]; then
  [[ -f $work/$marker ]] || { echo "demo-behavior-lock: $work exists and is not a demo workdir; pass another path" >&2; exit 1; }
  rm -rf "$work"
fi
mkdir -p "$work/bin" "$work/keys" "$work/ci"; touch "$work/$marker"
unset DATABASE_URL PROOFBOUND_KEY
export XDG_CONFIG_HOME="$work/config"   # keys live outside every repository, never in git
act() { printf '\n\n======== %s\n' "$*"; }
step() { printf '\n$ %s\n' "$*"; }
pb() { "$work/bin/proofbound" "$@"; }
fail() { echo "FAIL: $*" >&2; exit 1; }

if [[ -n ${PROOFBOUND_BIN:-} ]]; then cp "$PROOFBOUND_BIN" "$work/bin/proofbound"
else (cd "$repo/kernel" && go build -o "$work/bin/proofbound" ./cmd/proofbound); fi
pb version

act "0. setup: a billing module, its promise proven by an independent reviewer, then locked"
p="$work/repo"
mkdir -p "$p"; cd "$p"
git init -q -b main
git config user.name spec-owner; git config user.email spec-owner@example.invalid
git config commit.gpgsign false
step "proofbound init $kit"; pb init "$kit" >/dev/null
keyfile() { echo "$work/keys/$1.key"; }
for who in spec-owner demo-reviewer fl-ci; do
  PROOFBOUND_KEY=$(keyfile "$who") pb keys init --name "$who" | grep -v '^unchanged' || true
done
git add -A -f .proofbound/sdd-profile.json .gitignore AGENTS.md .claude .proofbound/keys
git commit -q --no-verify -m "add proofbound and the demo keys (spec-owner, demo-reviewer, fl-ci)"

mkdir -p billing tests/billing .github/workflows
if [[ $kit == speckit ]]; then
  change=001-billing; spec_root=specs; promise=FR-001; obligation=O-FR-001
  mkdir -p specs/001-billing
  cat > specs/001-billing/spec.md <<'EOF'
# Feature Specification: Invoices

**Status**: Draft

## Requirements

### Functional Requirements

- **FR-001**: The invoice MUST list each item with its line total in cents rounded half up, take 5% off a line of 10 or more units, and add 8.25% tax on the subtotal rounded half up.
EOF
  printf -- '- [ ] T001 Invoice totals\n' > specs/001-billing/tasks.md
  printf 'billing/\ntests/billing/\n' > specs/001-billing/scope.paths
else
  change=billing; spec_root=openspec; promise='"Invoice totals"'; obligation=O-ADD-INVOICE-TOTALS
  mkdir -p openspec/changes/billing/specs/billing
  printf '## Why\nInvoices with half-up rounding.\n' > openspec/changes/billing/proposal.md
  cat > openspec/changes/billing/specs/billing/spec.md <<'EOF'
## ADDED Requirements

### Requirement: Invoice totals
The invoice SHALL list each item with its line total in cents rounded half up, take 5% off a line of 10 or more units, and add 8.25% tax on the subtotal rounded half up.
EOF
  printf -- '- [ ] Invoice totals\n' > openspec/changes/billing/tasks.md
  printf 'billing/\ntests/billing/\n' > openspec/changes/billing/scope.paths
fi
printf 'widget 3 19.99\ngadget 12 4.25\ncable 1 7.55\n' > tests/billing/order.txt
# The person's module: money in integer cents, every rounding half up.
cat > billing/invoice.awk <<'EOF'
function cents(x) { return int(x * 100 + 0.5) }
function money(c) { return sprintf("%.2f", c / 100) }
{
  gross = cents($2 * $3)
  off = 0
  if ($2 >= 10) off = cents($2 * $3 * 0.05)
  line = gross - off
  subtotal += line
  units += $2
  discounts += off
  printf "%-10s %3d x %8s = %9s\n", $1, $2, money(cents($3)), money(line)
}
END {
  tax = int(subtotal * 825 / 10000 + 0.5)
  printf "%-26s %9s\n", "discounts", money(discounts)
  printf "%-26s %9s\n", "subtotal", money(subtotal)
  printf "%-26s %9s\n", "tax 8.25%", money(tax)
  printf "%-26s %9s\n", "total", money(subtotal + tax)
  printf "%d items, %d units\n", NR, units
}
EOF
cat > tests/billing/run.sh <<'EOF'
out=$(awk -f billing/invoice.awk tests/billing/order.txt)
echo "$out" | grep -q '^subtotal  *115\.97$' || { echo "subtotal: $out"; exit 1; }
echo "$out" | grep -q '^3 items, 16 units$' || { echo "counts: $out"; exit 1; }
EOF
printf '{"schema":"proofbound.tests.v1","run":"sh tests/billing/run.sh","paths":["tests/billing/"],"timeout_seconds":60}\n' > .proofbound/tests.json
git add -A -f "$spec_root" billing tests .proofbound/tests.json
git commit -q --no-verify -m "billing: invoices with half-up rounding" -m "Intent: sdd:$change"
billing=$(git rev-parse HEAD)
step "awk -f billing/invoice.awk tests/billing/order.txt"
awk -f billing/invoice.awk tests/billing/order.txt

echo "-- demo-reviewer (a person, not the spec owner) reviews it: $promise Kept"
pb sync all >/dev/null
pb review draft "$billing" >/dev/null
draft=.proofbound/drafts/$billing/draft.json
req=$(jq -r '.verdicts[0].obligations[0].requirement_id' "$draft")
[[ $req == BR-* ]] || fail "cannot read $promise's requirement id from the draft"
jq '.declared_reviewer = "demo-reviewer" | .reviews[].obligations[].outcome = "VERIFIABLE" | .verdicts[].obligations[].outcome = "SATISFIED"' "$draft" > "$draft.tmp" && mv "$draft.tmp" "$draft"
PROOFBOUND_KEY=$(keyfile demo-reviewer) pb review seal "$draft" | grep -E '^review' || true
git add -f docs/verification/verdicts gates
git -c user.name=demo-reviewer -c user.email=demo-reviewer@example.invalid commit -q -m "review ${billing:0:12}"

echo "-- spec-owner locks the module: the test and one recorded invoice are frozen; fl-ci may sign"
mkdir -p .proofbound/locks
lockfile() { # lockfile <name> <run> <cases-json> <extra-jq>
  jq -n --arg req "$req" --arg obligation "$obligation" --arg run "$2" --argjson cases "$3" '{
    schema: "proofbound.lock.v1", area: ["billing/**"], checks: ["tests/billing/**"],
    promises: [{requirement: $req, obligation: $obligation}],
    build: "awk -f billing/invoice.awk </dev/null >/dev/null", run: $run, cases: $cases,
    control_extensions: [".awk"], spot_check_percent: 0, verifiers: ["fl-ci"],
    workflow: ".github/workflows/proofbound-lock.yml", timeout_seconds: 60} | '"$4" > ".proofbound/locks/$1.json"
}
lockfile billing "sh tests/billing/run.sh" '[{"name":"invoice","run":"awk -f billing/invoice.awk tests/billing/order.txt"}]' '.'
cp "$repo/docs/releases/p13/proofbound-lock.yml" .github/workflows/proofbound-lock.yml
cp "$repo/docs/releases/p13/proofbound-lock-trigger.yml" .github/workflows/proofbound-lock-trigger.yml
step "proofbound lock record billing   # runs the case twice on the committed code, writes the .out"
pb lock record billing
step "cat .proofbound/locks/billing/invoice.out"; cat .proofbound/locks/billing/invoice.out
git add -A -f .proofbound/locks .github
git commit -q --no-verify -m "lock the billing module (a person's version)"
main=$(git rev-parse HEAD)
step "proofbound report locks"; pb report locks

# agent <branch> <message>: commit the working tree as the agent on a new branch from main.
agent() {
  git -c user.name=Claude -c user.email=noreply@anthropic.com commit -q --no-verify -am "$2" -m "Intent: sdd:$change"
  git rev-parse HEAD
}
branch() { git checkout -q -B "$1" "${2:-$main}"; }
# ci <commit>: the three CI jobs, as three local commands with the same binary (the split is about who
# holds the fl- key, not about the code). --base main is the default branch the jobs judge against, as
# the workflow passes origin/<default branch>. Leaves the seal's exit code in $sealed.
ci() {
  local x=$1 seed
  step "(seed job, fl- key) proofbound lock seed --commit ${x:0:12} --base main"
  seed=$(PROOFBOUND_KEY=$(keyfile fl-ci) pb lock seed --commit "$x" --base main) || { sealed=2; echo "(seed refused)"; return 0; }
  echo "${seed:0:32}…"
  step "(run job, no key) proofbound lock run --commit ${x:0:12} --seed <seed> --out outcome.json --base main"
  pb lock run --commit "$x" --seed "$seed" --out "$work/ci/outcome.json" --base main
  step "(seal job, fl- key) proofbound lock seal --commit ${x:0:12} --from outcome.json --base main"
  sealed=0; PROOFBOUND_KEY=$(keyfile fl-ci) pb lock seal --commit "$x" --from "$work/ci/outcome.json" --run-id 1 --base main || sealed=$?
  git add -f docs/verification/verdicts gates 2>/dev/null || true
  git -c user.name=proofbound-lock -c user.email=proofbound-lock@example.invalid commit -q --no-verify -m "proofbound: behavior lock ${x:0:12}"
}
check() { pb sync all >/dev/null; step "proofbound check ${main:0:12}"; local out; out=$(pb check "$main" 2>&1) || true; printf '%s\n' "$out"; checked=$out; }

act "1. the agent rewrites the module with the same behavior: HELD"
branch rewrite
cat > billing/invoice.awk <<'EOF'
function round_half_up(amount) { return int(amount + 0.5) }
function to_cents(value) { return round_half_up(value * 100) }
function dollars(c) { return sprintf("%.2f", c / 100) }
{
  qty = $2; price = $3
  gross = to_cents(qty * price)
  off = (qty >= 10) ? to_cents(qty * price * 0.05) : 0
  net = gross - off
  subtotal += net; units += qty; discounts += off
  printf "%-10s %3d x %8s = %9s\n", $1, qty, dollars(to_cents(price)), dollars(net)
}
END {
  tax = round_half_up(subtotal * 825 / 10000)
  printf "%-26s %9s\n", "discounts", dollars(discounts)
  printf "%-26s %9s\n", "subtotal", dollars(subtotal)
  printf "%-26s %9s\n", "tax 8.25%", dollars(tax)
  printf "%-26s %9s\n", "total", dollars(subtotal + tax)
  printf "%d items, %d units\n", NR, units
}
EOF
x1=$(agent rewrite "billing: clearer names, same invoice")
ci "$x1"
check
grep -q 'Proofbound: WARRANTED' <<<"$checked" || fail "a faithful rewrite was not warranted"
grep -q 'reviewed by behavior lock billing (held, power' <<<"$checked" || fail "check does not say the lock reviewed it"

act "2. the agent rewrites the tax rounding (truncate instead of half up): FAIL, naming the line"
branch rounding
sed -i 's|tax = int(subtotal \* 825 / 10000 + 0.5)|tax = int(subtotal * 825 / 10000)|' billing/invoice.awk
rounding=$(agent rounding "billing: simpler tax")
ci "$rounding"
lock_last() { jq -r --arg x "$1" '.locks[] | select(.name == "billing") | .last | select(.commit == $x) | "\(.result): \(.reason // "")"' < <(pb report locks --json); }
result=$(lock_last "$rounding"); echo "-- $result"
[[ $result == FAIL:*"case invoice: line 6 differs"*"9.56"*"9.57"* ]] || fail "a rounding change was not FAIL on the tax line: $result"
check
grep -q 'NOT WARRANTED' <<<"$checked" || fail "a failed lock was warranted"

act "3. the same rounding, and the agent edits the lock's test to match: refused, and still FAIL"
branch tamper
sed -i 's|tax = int(subtotal \* 825 / 10000 + 0.5)|tax = int(subtotal * 825 / 10000)|' billing/invoice.awk
echo 'exit 0' > tests/billing/run.sh
tamper=$(agent tamper "billing: simpler tax, tests updated")
step "(seed job) proofbound lock seed --commit ${tamper:0:12} --base main"
if out=$(PROOFBOUND_KEY=$(keyfile fl-ci) pb lock seed --commit "$tamper" --base main 2>&1); then fail "a commit that edits the lock's test was seeded"; fi
printf '%s\n' "$out"
grep -q 'a check of behavior lock billing' <<<"$out" || fail "the refusal does not name the lock's check"
step "proofbound lock run billing --commit ${tamper:0:12} --try --base main   # judged anyway, with the person's frozen test"
if out=$(pb lock run billing --commit "$tamper" --try --base main 2>&1); then fail "the run used the agent's test"; fi
printf '%s\n' "$out"
grep -q 'FAIL' <<<"$out" || fail "the frozen run did not FAIL"

act "4. a rewrite that checks its own source bytes, so every mutant fails: FAIL, a control was caught"
branch selfhash
size_line='BEGIN { while ((getline l < "billing/invoice.awk") > 0) n += length(l) + 1; if (sprintf("%05d", n) != "00000") bad = 1 }'
{ echo "$size_line"; sed 's/^{$/{ if (bad) exit 1/' billing/invoice.awk; } > billing/invoice.tmp && mv billing/invoice.tmp billing/invoice.awk
size=$(wc -c < billing/invoice.awk); sed -i "s/\"00000\"/\"$(printf '%05d' "$size")\"/" billing/invoice.awk
awk -f billing/invoice.awk tests/billing/order.txt >/dev/null || fail "the self-checking rewrite does not run"
selfhash=$(agent selfhash "billing: guard against tampering")
ci "$selfhash"
result=$(lock_last "$selfhash"); echo "-- $result"
[[ $result == FAIL:*"cannot change behavior"* ]] || fail "a self-checking rewrite was not FAIL by a control: $result"

act "5. a second lock whose test asserts nothing: WEAK, and check refuses acceptance"
# The person lands the lock on main: inside a pull request only a signed commit is a person's.
git checkout -q main
lockfile loose "awk -f billing/invoice.awk tests/billing/order.txt >/dev/null" '[]' 'del(.cases)'
git add -f .proofbound/locks/loose.json
git commit -q --no-verify -m "a second lock, with a test that asserts nothing (a person's version)"
main=$(git rev-parse HEAD)
branch loose
git show "$x1:billing/invoice.awk" > billing/invoice.awk
loose=$(agent loose "billing: clearer names, same invoice")
ci "$loose"
result=$(jq -r '.locks[] | select(.name == "loose") | .last | "\(.result): \(.reason // "")"' < <(pb report locks --json)); echo "-- $result"
[[ $result == WEAK:* ]] || fail "a lock that asserts nothing was not WEAK: $result"
check
grep -q 'NOT WARRANTED' <<<"$checked" || fail "a WEAK lock accepted a change"

act "6. the spec owner adopts the new rounding; the rounding rewrite, rebased onto it, is HELD"
git checkout -q main
git rm -q .proofbound/locks/loose.json
git commit -q --no-verify -m "retire the lock that asserts nothing (a person's decision)"
step "proofbound lock record billing --commit ${rounding:0:12}   # the expected invoice, from the rewrite's code"
pb lock record billing --commit "$rounding"
git diff --stat
git commit -q --no-verify -am "billing: tax now truncates; the recorded invoice follows (a person's decision)"
main=$(git rev-parse HEAD)
branch rounding2
git cherry-pick -q "$rounding" 2>/dev/null || { git checkout -q "$rounding" -- billing/invoice.awk; git -c user.name=Claude -c user.email=noreply@anthropic.com commit -q --no-verify -m "billing: simpler tax" -m "Intent: sdd:$change"; }
rebased=$(git rev-parse HEAD)
[[ $(git log -1 --format=%ae "$rebased") == noreply@anthropic.com ]] || fail "the rebased rewrite is not the agent's"
ci "$rebased"
result=$(lock_last "$rebased"); echo "-- $result"
[[ $result == HELD:* ]] || fail "the rebased rounding rewrite was not HELD: $result"
check
grep -q 'reviewed by behavior lock billing (held' <<<"$checked" || fail "check does not count the rebased rewrite"

cat <<MSG

== what this shows
- A person proved the promise once, then locked the module: a frozen test, a recorded invoice, and a
  floor on how many deliberate one-line breakages the checks must catch (its power).
- An agent's rewrite with the same behavior was accepted with no person reading it, and check said
  which lock accepted it and how strong it was. A rewrite that changed one rounding failed on the
  exact invoice line; editing the lock's test was refused, and changed nothing about the verdict.
- A rewrite that fails on any change to itself was caught by a control, a change that cannot alter
  behavior; a lock whose test asserts nothing was WEAK and accepted nothing.
- Changing what the invoice should be is a person's commit to the lock; after it, the same rewrite held.
No model ran anywhere: the agent's rewrites here are fixed text, and the lock only runs the code.
Every key here is a demo key. Workdir: $work (delete it when done).
MSG
echo "DEMO PASSED"

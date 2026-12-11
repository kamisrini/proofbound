#!/usr/bin/env bash
# P8 payoff (CLI-INV-147): a promise the world keeps is kept by the code, not only by the review.
#
#   bash docs/releases/p8/demo-living-promises.sh [workdir]   # default: ${TMPDIR:-/tmp}/proofbound-living-promises
#   PROOFBOUND_BIN=$(command -v proofbound) bash docs/releases/p8/demo-living-promises.sh   # an installed binary
#   PROOFBOUND_DEMO_KIT=openspec bash docs/releases/p8/demo-living-promises.sh   # an OpenSpec repository (default: speckit)
#
# In a throwaway repository it:
#   1. sets up Proofbound (Spec Kit, or OpenSpec) on a small shop project that declares how to run its tests;
#   2. writes a spec with two promises and implements them in a commit that claims the spec;
#   3. reviews that commit, signed by a reviewer who did not write it: both promises PROVEN;
#   4. rewrites the proven code in a commit that claims nothing;
#   5. `report promises` shows PROVEN, code changed since, and names that commit (--json too);
#   6. `report promises --recheck` re-runs the proof's own tests at HEAD, part by part.
# The demo plays the spec owner, the developer and the reviewer, and says so. Nothing is fetched or
# pushed. Needs git, jq, Go (unless PROOFBOUND_BIN is set) and the embedded database's port 55432.
set -euo pipefail
repo=$(git -C "$(dirname "$0")" rev-parse --show-toplevel)
kit=${PROOFBOUND_DEMO_KIT:-speckit}
[[ $kit == speckit || $kit == openspec ]] || { echo "demo-living-promises: PROOFBOUND_DEMO_KIT must be speckit or openspec" >&2; exit 2; }
work=${1:-${TMPDIR:-/tmp}/proofbound-living-promises}
marker=.proofbound-living-promises-demo
command -v jq >/dev/null || { echo "demo-living-promises: jq is required" >&2; exit 1; }
if [[ -e $work ]]; then
  [[ -f $work/$marker ]] || { echo "demo-living-promises: $work exists and is not a demo workdir; pass another path" >&2; exit 1; }
  rm -rf "$work"
fi
mkdir -p "$work"; touch "$work/$marker"
unset DATABASE_URL
export XDG_CONFIG_HOME="$work/config"   # keys live here, never in git
reviewer_key="$work/reviewer.key"
act() { printf '\n\n======== %s\n' "$*"; }
step() { printf '\n$ %s\n' "$*"; }
pb() { "$work/proofbound" "$@"; }
run() { step "proofbound $*"; pb "$@"; }
export PATH="$work:$PATH"  # the git hooks `init` installs run `proofbound` from PATH: use this build

if [[ -n ${PROOFBOUND_BIN:-} ]]; then
  cp "$PROOFBOUND_BIN" "$work/proofbound"
else
  (cd "$repo/kernel" && go build -o "$work/proofbound" ./cmd/proofbound)
fi

act "1. a small shop project, then Proofbound"
p="$work/shop"; mkdir -p "$p/src"; cd "$p"
git init -q -b main
git config user.name spec-owner
git config user.email spec-owner@example.invalid
cat > src/cart.sh <<'EOF'
#!/bin/sh
# cart.sh: prints the cart's total for the prices given as arguments.

# sum_prices adds the prices.
sum_prices() {
  echo 0
}

# The shop's scripts share these helpers; the lines between the two
# functions keep them apart, so a review undoes each one on its own.
#
# (nothing else lives here yet)
#

# format_total prints an amount.
format_total() {
  echo "$1"
}

format_total "$(sum_prices "$@")"
EOF
git add src; git commit -qm "the shop's cart script, before any spec"
run init $kit
PROOFBOUND_KEY=$reviewer_key pb keys init --name demo-reviewer
printf '{"schema":"proofbound.tests.v1","run":"sh tests/cart_test.sh","paths":["tests/"],"timeout_seconds":60}\n' > .proofbound/tests.json
git add .proofbound/sdd-profile.json .gitignore AGENTS.md .claude .proofbound/keys .proofbound/tests.json
git commit -qm "add proofbound; declare the reviewer's key and how to run the tests"

act "2. the spec, and the commit that implements it (the demo plays the developer)"
if [[ $kit == speckit ]]; then
  change=001-cart-total; spec_file=specs/001-cart-total/spec.md
  mkdir -p specs/001-cart-total
  cat > $spec_file <<'EOF'
# Feature Specification: Cart total

**Status**: Draft

## Requirements

### Functional Requirements

- **FR-001**: System MUST print the cart total as the sum of the item prices.
- **FR-002**: System MUST print the total with exactly two decimals.
EOF
  printf -- '- [ ] T001 Cart total\n' > specs/001-cart-total/tasks.md
  git add specs
else
  change=cart-total; spec_file=openspec/changes/cart-total/specs/cart/spec.md
  mkdir -p openspec/changes/cart-total/specs/cart
  printf '## Why\nShoppers need the cart total.\n' > openspec/changes/cart-total/proposal.md
  printf -- '- [ ] Cart total\n' > openspec/changes/cart-total/tasks.md
  cat > $spec_file <<'EOF'
## ADDED Requirements

### Requirement: Cart total
The system SHALL print the cart total as the sum of the item prices.

### Requirement: Two decimals
The system SHALL print the total with exactly two decimals.
EOF
  git add openspec
fi
git commit -qm "spec: $change"
step "cat $spec_file"; cat $spec_file
sed -i 's/^  echo 0$/  awk '"'"'BEGIN { s = 0; for (i = 1; i < ARGC; i++) s += ARGV[i]; print s }'"'"' "$@"/' src/cart.sh
sed -i 's/^  echo "\$1"$/  printf '"'"'%.2f\\n'"'"' "$1"/' src/cart.sh
mkdir -p tests
cat > tests/cart_test.sh <<'EOF'
#!/bin/sh
out=$(sh src/cart.sh 1.5 2.25); [ "$out" = "3.75" ] || { echo "FAIL: sum, got $out"; exit 1; }
out=$(sh src/cart.sh 2);        [ "$out" = "2.00" ] || { echo "FAIL: two decimals, got $out"; exit 1; }
echo "ok: cart total"
EOF
git add src tests
git -c user.name=dev -c user.email=dev@example.invalid commit -qm "compute the cart total" -m "Intent: sdd:$change"
claim=$(git rev-parse HEAD)
step "git show --stat HEAD"; git show --stat --format='%h %s' HEAD
step "sh tests/cart_test.sh"; sh tests/cart_test.sh

act "3. an independent review, signed (the demo plays the reviewer, demo-reviewer)"
run sync all
run review draft "$claim"
draft=.proofbound/drafts/$claim/draft.json
jq '.declared_reviewer = "demo-reviewer"
    | .reviews[].obligations[].outcome = "VERIFIABLE"
    | .verdicts[].obligations[].outcome = "SATISFIED"
    | (.tests.hunks // []) |= map(if .result != "caught" then .decision = "accept" | .reason = "decided by the demo reviewer" else . end)' "$draft" > "$draft.tmp" && mv "$draft.tmp" "$draft"
echo "-- outcomes recorded: both promises SATISFIED, by demo-reviewer"
step "PROOFBOUND_KEY=\$reviewer_key proofbound review seal $draft"
PROOFBOUND_KEY=$reviewer_key pb review seal "$draft"
git add docs/verification/verdicts gates
git commit -qm "review ${claim:0:12}"
run report promises

act "4. the proven code is rewritten in a commit that claims nothing"
echo "-- made with --no-verify, as any commit made outside an agent's task, or by a tool that skips hooks, can be"
sed -i 's/^  awk .*$/  printf '"'"'%s\\n'"'"' "$@" | awk '"'"'{ s += $1 } END { print s + 0 }'"'"'/' src/cart.sh
step "git diff"; git --no-pager diff
git -c user.name=dev -c user.email=dev@example.invalid commit -qa --no-verify -m "tidy the cart total"
rewrite=$(git rev-parse HEAD)
step "sh tests/cart_test.sh"; sh tests/cart_test.sh

act "5. report promises: still PROVEN by its review, and its code changed since"
step "proofbound report promises"
report=$(pb report promises); printf '%s\n' "$report"
# The demo checks what it claims (code review MED-3): fail loudly if the report does not say it.
grep -q 'PROVEN, code changed since' <<<"$report" || { echo "FAIL: no 'PROVEN, code changed since'" >&2; exit 1; }
grep -q "${rewrite:0:12} .*(claims nothing)" <<<"$report" || { echo "FAIL: the report does not name ${rewrite:0:12} as claiming nothing" >&2; exit 1; }
step "proofbound report promises --json | jq '.[].promises[] | {id, state, code_since_proof: (.code_since_proof | {proved_at, changed_files, since})}'"
pb report promises --json | jq '.[].promises[] | {id, state, code_since_proof: (.code_since_proof | {proved_at, changed_files, since})}'

act "6. re-check: do the proof's own tests still notice, at HEAD?"
step "proofbound report promises --recheck $change"
recheck=$(pb report promises --recheck $change); printf '%s\n' "$recheck"
grep -q 'cannot undo at HEAD' <<<"$recheck" || { echo "FAIL: the rewritten part was not reported as cannot undo at HEAD" >&2; exit 1; }
grep -q 'still caught' <<<"$recheck" || { echo "FAIL: the untouched part was not reported as still caught" >&2; exit 1; }

cat <<MSG

== what this shows
- The review of ${claim:0:12} proved both promises, and still does: the state vocabulary did not change
  and nothing in the record changed.
- ${rewrite:0:12} rewrote the code that review read and claims nothing. \`report promises\` now says
  "PROVEN, code changed since", names that commit and the file, and that both promises share the code.
- The re-check ran the command that proved it against HEAD's code: the part rewritten cannot be undone
  at HEAD (its code is not the code the review undid), the other part is still caught. That is evidence
  for asking a reviewer to look again, not a verdict: it writes and signs nothing.
Workdir: $work (delete it when done).
MSG

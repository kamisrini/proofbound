#!/usr/bin/env bash
# P17 payoff: the checks of a range, under the points two EU laws list, in a signed folder.
#
#   bash docs/releases/p17/demo-dossier.sh [workdir]   # default: $HOME/projects/p17-dossier-demo
#   PROOFBOUND_DEMO_KIT=openspec bash docs/releases/p17/demo-dossier.sh   # an OpenSpec repository (default: speckit)
#   PROOFBOUND_BIN=$(command -v proofbound) bash docs/releases/p17/demo-dossier.sh   # an installed binary
#
# In a throwaway repository it:
#   1. sets up Proofbound on a small shop project, with the keys of its owner and of a reviewer;
#   2. builds one change under a spec, reviewed by someone who did not write it, and one code change
#      that claims no spec;
#   3. builds the dossier: exit 3, because that second change is an open exception, and says so;
#   4. shows which points of the laws have evidence and which are left for the maker;
#   5. checks the dossier from a fresh clone: INTACT;
#   6. changes one answer in the page: INVALID.
# The demo plays every person, and says so. Nothing is fetched or pushed. Needs git, jq, Go (unless
# PROOFBOUND_BIN is set) and the embedded database's port 55432.
set -euo pipefail
repo=$(git -C "$(dirname "$0")" rev-parse --show-toplevel)
kit=${PROOFBOUND_DEMO_KIT:-speckit}
[[ $kit == speckit || $kit == openspec ]] || { echo "demo-dossier: PROOFBOUND_DEMO_KIT must be speckit or openspec" >&2; exit 2; }
work=${1:-$HOME/projects/p17-dossier-demo}
marker=.proofbound-dossier-demo
command -v jq >/dev/null || { echo "demo-dossier: jq is required" >&2; exit 1; }
if [[ -e $work ]]; then
  [[ -f $work/$marker ]] || { echo "demo-dossier: $work exists and is not a demo workdir; pass another path" >&2; exit 1; }
  rm -rf "$work"
fi
mkdir -p "$work"; touch "$work/$marker"
unset DATABASE_URL
export XDG_CONFIG_HOME="$work/config"   # keys live here, never in git
reviewer_key="$work/reviewer.key"
act() { printf '\n\n======== %s\n' "$*"; }
step() { printf '\n$ %s\n' "$*"; }
fail() { echo "DEMO FAILED: $*" >&2; exit 1; }
pb() { "$work/proofbound" "$@"; }
run() { step "proofbound $*"; pb "$@"; }
export PATH="$work:$PATH"  # the git hooks `init` installs run `proofbound` from PATH: use this build

if [[ -n ${PROOFBOUND_BIN:-} ]]; then
  cp "$PROOFBOUND_BIN" "$work/proofbound"
else
  (cd "$repo/kernel" && go build -o "$work/proofbound" ./cmd/proofbound)
fi

act "1. a small shop project, then Proofbound and two people's keys"
p="$work/shop"; mkdir -p "$p/src"; cd "$p"
git init -q -b main
git config user.name shop-owner
git config user.email shop-owner@example.invalid
printf '#!/bin/sh\n# total.sh: prints the total of the prices given.\necho 0\n' > src/total.sh
git add src; git commit -qm "the shop's total script, before any spec"
run init "$kit"
pb keys init --name shop-owner
PROOFBOUND_KEY=$reviewer_key pb keys init --name demo-reviewer
git add -A -- .gitignore AGENTS.md .claude .proofbound/keys .proofbound/sdd-profile.json
git commit -qm "add proofbound; declare the owner's and the reviewer's keys"
base=$(git rev-parse HEAD)

act "2. one change under a spec, reviewed; one code change that claims nothing"
if [[ $kit == speckit ]]; then
  change=001-total; mkdir -p specs/001-total
  printf '# Feature Specification: Total\n\n**Status**: Draft\n\n## Requirements\n\n### Functional Requirements\n\n- **FR-001**: System MUST print the sum of the item prices.\n' > specs/001-total/spec.md
  printf -- '- [ ] T001 Total\n' > specs/001-total/tasks.md
  git add specs
else
  change=total; mkdir -p openspec/changes/total/specs/cart
  printf '## Why\nShoppers need the total.\n' > openspec/changes/total/proposal.md
  printf -- '- [ ] Total\n' > openspec/changes/total/tasks.md
  printf '## ADDED Requirements\n\n### Requirement: Total\nThe system SHALL print the sum of the item prices.\n' > openspec/changes/total/specs/cart/spec.md
  git add openspec
fi
git commit -qm "spec: $change"
printf '#!/bin/sh\n# total.sh: prints the total of the prices given.\nprintf "%%s\\n" "$@" | awk '"'"'{ s += $1 } END { print s + 0 }'"'"'\n' > src/total.sh
git add src
git -c user.name=dev -c user.email=dev@example.invalid commit -qm "print the total" -m "Intent: sdd:$change"
claim=$(git rev-parse HEAD)
pb sync all > /dev/null
run review draft "$claim"
draft=.proofbound/drafts/$claim/draft.json
jq '.declared_reviewer = "demo-reviewer"
    | .reviews[].obligations[].outcome = "VERIFIABLE"
    | .verdicts[].obligations[].outcome = "SATISFIED"' "$draft" > "$draft.tmp"
mv "$draft.tmp" "$draft"
PROOFBOUND_KEY=$reviewer_key pb review seal "$draft"
git add docs/verification/verdicts gates
git commit -qm "review ${claim:0:12}"
printf 'echo "thank you"\n' >> src/total.sh
echo "-- the next commit uses --no-verify, as a tool that skips hooks does"
git -c user.name=dev -c user.email=dev@example.invalid commit -qa --no-verify -m "thank the shopper"
step "git log --oneline ${base:0:12}..HEAD"; git --no-pager log --oneline "$base..HEAD"

act "3. build the dossier, signed by shop-owner"
step "proofbound dossier build ${base:0:12}"
code=0; pb dossier build "${base:0:12}" || code=$?
echo "exit $code"
[[ $code == 3 ]] || fail "an open exception must make build exit 3"

act "4. what the page says"
step "sed -n 1,20p dossier/DOSSIER.md"; sed -n 1,20p dossier/DOSSIER.md
step "jq: the points with evidence, then how many are left for the maker"
jq -r '.points[] | select(.state == "evidence") | "\(.law)  \(.ref)  (\([.controls[].id] | join(" ")))"' dossier/dossier.json
jq -r '"left for the maker: \([.points[] | select(.state != "evidence")] | length) of \(.points | length) points"' dossier/dossier.json
step "the open exceptions"; jq -r '.exceptions[] | select(.open) | "\(.control) \(.text)"' dossier/dossier.json
grep -q 'thank the shopper' dossier/DOSSIER.md || fail "the page does not name the change with no spec"
grep -q 'It does not say that any legal requirement is met' dossier/DOSSIER.md || fail "the page lacks its limit"

act "5. a customer checks it, with their own clone"
git clone -q "$p" "$work/customer-clone"
cp -r dossier "$work/received"
fpr=$(jq -r .key dossier/manifest.json)
cd "$work"
run dossier verify received --repo customer-clone --trust-key "$fpr" || fail "the dossier must be INTACT"

act "6. someone changes one answer in the page"
step "sed -i 's/| Exception |/| Passed |/' received/DOSSIER.md"
cp received/DOSSIER.md before.md
sed -i 's/| Exception |/| Passed |/' received/DOSSIER.md
cmp -s before.md received/DOSSIER.md && fail "the page shows no exception to change"
step "proofbound dossier verify received --repo customer-clone"
code=0; out=$(pb dossier verify received --repo customer-clone) || code=$?
printf '%s\nexit %s\n' "$out" "$code"
[[ $code == 1 && $out == INVALID* ]] || fail "a changed page must be INVALID"

cat <<MSG

== what this shows
- One command arranged the range's checks under the points of the EU Cyber Resilience Act and AI Act,
  and named every point Proofbound has nothing for.
- The code change nobody specified is in the dossier as an open exception. Its commit cannot be left
  out, because verify compares the list of commits with git; calling it an exception is the signer's
  statement.
- Anyone with a clone can check the signature, the commits and the warranties. The answers to the
  checks remain the signer's statement, and it is no statement that a law's requirement is met.
Read it: $p/dossier/DOSSIER.md   Workdir: $work (delete it when done).

DEMO PASSED
MSG

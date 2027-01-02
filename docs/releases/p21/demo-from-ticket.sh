#!/usr/bin/env bash
# P21 payoff (docs/plans/p21-promises-through-the-agent-spec.md, CLI-INV-244..249): an agent drafts promises from
# a ticket it read, a person compares and agrees, and the change reaches a warranty that verifies in a fresh clone.
#
#   bash docs/releases/p21/demo-from-ticket.sh [--ask] [workdir]   # default: $HOME/projects/p21-ticket-demo
#
# --ask: you answer the questions yourself, for the Spec Kit half. Without it, the script types them.
# Two throwaway repositories, one for each spec format. No tracker is contacted and no AI model runs: the script
# plays the agent, which misses one criterion, and the reviewer. Needs git, jq, python3 and Go, and the embedded database's port 55432 free.
set -euo pipefail; shopt -s inherit_errexit
here=$(cd "$(dirname "$0")" && pwd)
repo=$(git -C "$here" rev-parse --show-toplevel)
ask=; if [[ ${1:-} == --ask ]]; then ask=1; shift; fi
work=${1:-$HOME/projects/p21-ticket-demo}
marker=.proofbound-ticket-demo
for tool in git jq python3 go; do command -v "$tool" >/dev/null || { echo "demo-from-ticket: $tool is required" >&2; exit 1; }; done
if [[ -e $work ]]; then
  [[ -f $work/$marker ]] || { echo "demo-from-ticket: $work exists and is not a demo workdir; pass another path" >&2; exit 1; }
  rm -rf "$work"
fi
mkdir -p "$work/bin"; touch "$work/$marker"
unset DATABASE_URL PROOFBOUND_KEY CLAUDECODE CLAUDE_PROJECT_DIR
act() { printf '\n\n======== %s\n' "$*"; }
step() { printf '\n$ %s\n' "$*"; }
fail() { echo "FAIL: $*" >&2; exit 1; }
has() { grep -qF -- "$2" <<<"$1" || fail "expected \"$2\" in: $1"; }
hasnt() { if grep -qF -- "$2" <<<"$1"; then fail "did not expect \"$2\" in: $1"; fi; }

(cd "$repo/kernel" && go build -o "$work/bin/proofbound" ./cmd/proofbound)
export PATH="$work/bin:$PATH"
pb() { "$work/bin/proofbound" "$@"; }
# types <answers> -- <proofbound arguments>
types() {
  local answers=()
  while [[ $1 != -- ]]; do answers+=("$1"); shift; done; shift
  printf '\n$ proofbound'; printf ' %q' "$@"; echo
  if [[ -n $ask && $kit == speckit ]]; then pb "$@"; else python3 "$here/../p18/typist.py" "${answers[@]}" -- "$work/bin/proofbound" "$@"; fi
}
person() { git -c user.name=maya -c user.email=maya@example.invalid commit -q "$@"; }
agent() { git -c user.name=Claude -c user.email=noreply@anthropic.com commit -q "$@"; }

run() {
  kit=$1; local out sha base draft name=shop-123 list
  act "$kit: a person sets the project up, once"
  mkdir "$work/$kit"; cd "$work/$kit"
  git init -q -b main; git config commit.gpgsign false; git config user.name maya; git config user.email maya@example.invalid
  printf '#!/bin/sh\necho "total $(( $1 * $2 ))"\n' > price.sh; echo 'debug=off' > app.conf; git add -A; person -m "the app"
  step "proofbound init $kit --owner maya"; pb init "$kit" --owner maya | tail -1
  export XDG_CONFIG_HOME="$work/$kit-maya"; pb keys init --name maya >/dev/null
  PROOFBOUND_KEY="$work/$kit-rosa" pb keys init --name rosa >/dev/null
  git add -A; person -m "set up Proofbound"

  act "$kit: the ticket, which Proofbound never sees"
  cat <<'TICKET'
  SHOP-123  Bulk discount
    - An order of 100 items or more costs 10% less
    - An order of 99 items costs the full price
    - It should feel generous
TICKET

  act "$kit: \"Start SHOP-123\": the agent reads it and writes a draft; it misses a criterion and does not say so"
  mkdir -p .proofbound/drafts
  printf '%s\n' "An order of 100 items or more costs 10% less" "left out: It should feel generous (nothing to check)" > .proofbound/drafts/SHOP-123.promises
  step "cat .proofbound/drafts/SHOP-123.promises"; cat .proofbound/drafts/SHOP-123.promises
  step "proofbound promise --from SHOP-123   # run by the agent"
  out=$(pb promise --from SHOP-123 </dev/null 2>&1) && fail "it answered itself"
  echo "$out"; has "$out" "1 promise(s), 1 left out"; has "$out" "Ask the person to run it"
  [[ -z $(git status --porcelain) ]] || fail "git sees something"

  act "$kit: a person compares with the ticket, adds the missing one with [a], and agrees"
  types app.conf done a "An order of 99 items costs the full price" y -- promise --from SHOP-123
  base=$(git rev-parse HEAD)
  step "git show --stat"; git show --stat --format='%h %an: %s' HEAD
  has "$(git log -1 --format=%s)" "(SHOP-123)"
  [[ ! -e .proofbound/drafts/SHOP-123.promises ]] || fail "the draft is still there"

  act "$kit: the agent writes the code; rosa, who did not write it, reviews"
  printf '#!/bin/sh\nt=$(( $1 * $2 ))\n[ "$2" -lt 100 ] || t=$(( t * 90 / 100 ))\necho "total $t"\n' > price.sh
  git add -A; agent -m "bulk discount"; sha=$(git rev-parse HEAD)
  git log -1 --format='%h %an: %s%n%(trailers)'
  pb sync all >/dev/null
  step "proofbound review draft ${sha:0:12}"; out=$(pb review draft "$sha"); grep -i 'off limits\|said to come' <<<"$out"
  has "$out" "said to come from SHOP-123; Proofbound has not read it"
  draft=.proofbound/drafts/$sha/draft.json
  jq '.declared_reviewer = "rosa" | .reviews[].obligations[].outcome = "VERIFIABLE" | .verdicts[].obligations[].outcome = "SATISFIED"' "$draft" > "$work/d.json" && cp "$work/d.json" "$draft"
  PROOFBOUND_KEY="$work/$kit-rosa" pb review seal "$draft" >/dev/null
  git add -A; person -m "review of ${sha:0:12}"; pb sync all >/dev/null
  step "proofbound check ${base:0:12}"; out=$(pb check "$base"); echo "$out"; has "$out" "WARRANTED (1 of 1"; has "$out" "2 of 2 obligations verified"; hasnt "$out" "NOT WARRANTED"; hasnt "$out" "made by an agent"
  pb warranty export "$sha" -o "$work/$kit-warranty.json" >/dev/null
  git clone -q "$work/$kit" "$work/$kit-clone"
  step "proofbound warranty verify $kit-warranty.json --repo $kit-clone   # a fresh clone, no database"
  out=$(cd "$work" && pb warranty verify "$kit-warranty.json" --repo "$kit-clone"); echo "$out"; has "$out" "VALID"; hasnt "$out" "INVALID"

  act "$kit: the ticket gains a criterion while the task is active"
  step "the agent writes a new draft, as Claude Code would ask"
  out=$(jq -n --arg f "$PWD/.proofbound/drafts/SHOP-123.promises" --arg d "$PWD" '{tool_name:"Write",cwd:$d,tool_input:{file_path:$f}}' | pb hook pre-tool-use 2>&1) && true
  [[ -z $out ]] || fail "the hook refused the draft: $out"; echo "allowed"
  printf '%s\n' "An order of 100 items or more costs 10% less" "The total is never negative" > .proofbound/drafts/SHOP-123.promises
  types none y -- promise --from SHOP-123 --add "$name"
  list=$(git ls-files | grep "$name/promised-from.txt"); step "cat $list"; cat "$list"
  [[ $(grep -c '^SHOP-123 ' "$list") == 3 ]] || fail "not three promises from SHOP-123"
}

run speckit
run openspec

cat <<EOF


== what this shows
- The agent read the ticket. Proofbound did not, and said so before the person answered.
- The draft missed a criterion. Nothing but the person's own look at the ticket could find it, and they added it.
- The promises were in git before the code, and the review says which ticket they are said to come from.
- From there it is an ordinary change: someone else reviewed it, and the warranty verifies in a fresh clone.
- Rosa's answers are the script's: this toy code was not really checked. In real use a person decides.
Workdir: $work (delete it when done).

DEMO PASSED
EOF

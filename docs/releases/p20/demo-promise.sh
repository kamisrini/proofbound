#!/usr/bin/env bash
# P20 payoff (docs/plans/p20-plain-promise-spec.md, CLI-INV-235..243): a sentence becomes a promise, a person says
# what the agent must not touch, and the change reaches a warranty that verifies in a fresh clone.
#
#   bash docs/releases/p20/demo-promise.sh [--ask] [workdir]   # default: $HOME/projects/p20-promise-demo
#
# --ask: you answer the questions yourself, for the Spec Kit half. Without it, the script types them.
# Two throwaway repositories, one for each spec format. No spec tool is installed and no AI model runs: the script
# plays the agent and the reviewer. Needs git, jq, python3 and Go, and the embedded database's port 55432 free.
set -euo pipefail; shopt -s inherit_errexit
here=$(cd "$(dirname "$0")" && pwd)
repo=$(git -C "$here" rev-parse --show-toplevel)
ask=; if [[ ${1:-} == --ask ]]; then ask=1; shift; fi
work=${1:-$HOME/projects/p20-promise-demo}
marker=.proofbound-promise-demo
for tool in git jq python3 go; do command -v "$tool" >/dev/null || { echo "demo-promise: $tool is required" >&2; exit 1; }; done
if [[ -e $work ]]; then
  [[ -f $work/$marker ]] || { echo "demo-promise: $work exists and is not a demo workdir; pass another path" >&2; exit 1; }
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
  kit=$1; local out sha base draft name=an-order-of-100-items
  act "$kit: a person sets the project up, once"
  mkdir "$work/$kit"; cd "$work/$kit"
  git init -q -b main; git config commit.gpgsign false; git config user.name maya; git config user.email maya@example.invalid
  printf '#!/bin/sh\necho "total $(( $1 * $2 ))"\n' > price.sh; echo 'debug=off' > app.conf; git add -A; person -m "the app"
  step "proofbound init $kit --owner maya"; pb init "$kit" --owner maya | tail -1
  export XDG_CONFIG_HOME="$work/$kit-maya"; pb keys init --name maya >/dev/null
  PROOFBOUND_KEY="$work/$kit-rosa" pb keys init --name rosa >/dev/null
  git add -A; person -m "set up Proofbound"

  act "$kit: an agent tries to promise by itself: nothing is written"
  out=$(pb promise "An order of 100 items or more costs 10% less" </dev/null 2>&1) && fail "it answered itself"
  echo "$out"; has "$out" "Ask the person to run it"
  [[ -z $(git status --porcelain) ]] || fail "something was written"

  act "$kit: a person says what must be true, and what must not be touched"
  types app.conf done y -- promise "An order of 100 items or more costs 10% less"
  base=$(git rev-parse HEAD)
  step "git show --stat"; git show --stat --format='%h %an: %s' HEAD
  has "$(git show --name-only --format= HEAD)" off-limits.paths

  act "$kit: the agent writes the code, and also turns debug mode on"
  step "the agent's edit of app.conf, as Claude Code would ask"
  out=$(jq -n --arg f "$PWD/app.conf" --arg d "$PWD" '{tool_name:"Edit",cwd:$d,tool_input:{file_path:$f}}' | pb hook pre-tool-use 2>&1) && true
  echo "$out"; has "$out" "off limits"
  printf '#!/bin/sh\nt=$(( $1 * $2 ))\n[ "$2" -lt 100 ] || t=$(( t * 90 / 100 ))\necho "total $t"\n' > price.sh
  echo 'debug=on' > app.conf                 # through a shell, where no hook looks
  git add -A; agent -m "bulk discount"; sha=$(git rev-parse HEAD)
  pb sync all >/dev/null
  step "proofbound review draft ${sha:0:12}"; out=$(pb review draft "$sha"); grep -i 'off limits\|obligation' <<<"$out"
  has "$out" "off limits for this change: app.conf"; has "$out" "off limits (app.conf) app.conf"

  act "$kit: sent back, done again without it, and reviewed by rosa, who did not write it"
  rm -rf ".proofbound/drafts/$sha"
  git reset -q --hard "$base"
  printf '#!/bin/sh\nt=$(( $1 * $2 ))\n[ "$2" -lt 100 ] || t=$(( t * 90 / 100 ))\necho "total $t"\n' > price.sh
  git add -A; agent -m "bulk discount"; sha=$(git rev-parse HEAD)
  git log -1 --format='%h %an: %s%n%(trailers)'
  pb sync all >/dev/null
  pb review draft "$sha" >/dev/null
  draft=.proofbound/drafts/$sha/draft.json
  jq '.declared_reviewer = "rosa" | .reviews[].obligations[].outcome = "VERIFIABLE" | .verdicts[].obligations[].outcome = "SATISFIED"' "$draft" > "$work/d.json" && cp "$work/d.json" "$draft"
  PROOFBOUND_KEY="$work/$kit-rosa" pb review seal "$draft" >/dev/null
  git add -A; person -m "review of ${sha:0:12}"; pb sync all >/dev/null
  step "proofbound check ${base:0:12}"; out=$(pb check "$base"); echo "$out"; has "$out" "WARRANTED (1 of 1"; hasnt "$out" "NOT WARRANTED"; hasnt "$out" "made by an agent"
  pb warranty export "$sha" -o "$work/$kit-warranty.json" >/dev/null
  git clone -q "$work/$kit" "$work/$kit-clone"
  step "proofbound warranty verify $kit-warranty.json --repo $kit-clone   # a fresh clone, no database"
  out=$(cd "$work" && pb warranty verify "$kit-warranty.json" --repo "$kit-clone"); echo "$out"; has "$out" "VALID"; hasnt "$out" "INVALID"

  act "$kit: one more promise for the same change; nothing more is off limits"
  types none y -- promise --add "$name" "The total is never negative"
  out=$(git show --format= HEAD); has "$out" "The total is never negative"
  has "$(git show "HEAD:$(git ls-files | grep "$name/off-limits.paths")")" app.conf
}

run speckit
run openspec

cat <<EOF


== what this shows
- A sentence became a promise in git before the code. Nobody wrote a spec file by hand.
- A person had to say what the agent must not touch, and that held for the very next commit.
- The agent's change to app.conf was named at review, although it went round the editor's hook.
- From there it is an ordinary change: someone else reviewed it, and the warranty verifies in a fresh clone.
- Rosa's answers are the script's: this toy code was not really checked. In real use a person decides.
Workdir: $work (delete it when done).

DEMO PASSED
EOF

#!/usr/bin/env bash
# P12 payoff (docs/plans/p12-model-change-awareness-spec.md §10, CLI-INV-176..180, W-INV-18): an
# agent's model change is noticed, not assumed away.
#
#   bash docs/releases/p12/demo-model-change.sh [workdir]   # default: ${TMPDIR:-/tmp}/proofbound-model-change
#   PROOFBOUND_BIN=$(command -v proofbound) bash docs/releases/p12/demo-model-change.sh   # an installed binary
#   PROOFBOUND_DEMO_SOURCE=/path/to/a/bats/clone bash docs/releases/p12/demo-model-change.sh   # offline
#   PROOFBOUND_DEMO_KIT=openspec bash docs/releases/p12/demo-model-change.sh   # an OpenSpec repository (default: speckit)
#
# In a throwaway clone of a small real public repository (sstephenson/bats; its own runner runs the
# demo's tests), with P9's fast-lane setup and model checks on (`model_required: true`), it:
#   1. has the agent ag-claude (declared anthropic) earn its lane on two changes declaring
#      `Model: claude-opus-5-5` in a signed commit trailer;
#   2. switches the agent to claude-opus-5-6: the lane stays open with the new ID pending, the next
#      fast-lane change is a forced spot check (Now says "new model"), and person checks on two
#      changes clear the ID; going back to claude-opus-5-5 stays clear;
#   3. switches the agent to gpt-5.2: the lane closes, saying why;
#   4. after the lane is earned again, a commit with no Model: trailer closes it;
#   5. exports the warranty of a person-reviewed agent change: it carries the declared model, and
#      `warranty verify --repo` accepts it.
# The demo plays every person, the agent and the CI jobs, and says so. The verifier is a deterministic
# stub (no model, no cost). Every key is a DEMO key made here, outside any repository. Nothing is
# pushed anywhere. Needs git, jq, curl, Go (unless PROOFBOUND_BIN is set), network for the clone
# (unless PROOFBOUND_DEMO_SOURCE is set) and the embedded database's port 55432.
set -euo pipefail; shopt -s inherit_errexit
repo=$(git -C "$(dirname "$0")" rev-parse --show-toplevel)
kit=${PROOFBOUND_DEMO_KIT:-speckit}
[[ $kit == speckit || $kit == openspec ]] || { echo "demo-model-change: PROOFBOUND_DEMO_KIT must be speckit or openspec" >&2; exit 2; }
work=${1:-${TMPDIR:-/tmp}/proofbound-model-change}
marker=.proofbound-model-change-demo
for tool in jq curl git; do command -v "$tool" >/dev/null || { echo "demo-model-change: $tool is required" >&2; exit 1; }; done
if [[ -e $work ]]; then
  [[ -f $work/$marker ]] || { echo "demo-model-change: $work exists and is not a demo workdir; pass another path" >&2; exit 1; }
  rm -rf "$work"
fi
mkdir -p "$work/bin" "$work/keys" "$work/ci"; touch "$work/$marker"
unset DATABASE_URL PROOFBOUND_KEY
export XDG_CONFIG_HOME="$work/config"   # keys live outside every repository, never in git
export PATH="$work/bin:$PATH"           # this build of proofbound, and the verifier stub
act() { printf '\n\n======== %s\n' "$*"; }
step() { printf '\n$ %s\n' "$*"; }
pb() { "$work/bin/proofbound" "$@"; }
fail() { echo "FAIL: $*" >&2; exit 1; }

if [[ -n ${PROOFBOUND_BIN:-} ]]; then cp "$PROOFBOUND_BIN" "$work/bin/proofbound"
else (cd "$repo/kernel" && go build -o "$work/bin/proofbound" ./cmd/proofbound); fi
pb version

# The verifier: a deterministic stub that answers every question Kept and reports model gpt-5-demo-stub.
cat > "$work/bin/proofbound-verifier-stub" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail; shopt -s inherit_errexit
prompt=$(cat)
grep -E '^- [a-z]-[0-9-]+ \[[a-z]+\]' <<<"$prompt" | sed -E 's/^- ([a-z]-[0-9-]+) \[([a-z]+)\].*/\1 \2/' |
  jq -R 'split(" ") | {question: .[0], outcome: ({promise: "SATISFIED", requirement: "VERIFIABLE", area: "accept", tests: "accept"}[.[1]]),
    reason: "the added script prints the greeting and its test checks it"}' |
  jq -s '{summary: "every added greeting prints the name", overall: "ready", answers: .}' |
  jq -c '{type: "result", subtype: "success", result: tojson, session_id: "demo-verifier-session", modelUsage: {"gpt-5-demo-stub": {}}}'
STUB
chmod +x "$work/bin/proofbound-verifier-stub"

act "0. setup: a real repository, Proofbound, and a fast-lane policy with model checks on"
p="$work/bats"
if [[ -n ${PROOFBOUND_DEMO_SOURCE:-} ]]; then
  step "git clone $PROOFBOUND_DEMO_SOURCE (a local copy: PROOFBOUND_DEMO_SOURCE)"
  git clone -q "$PROOFBOUND_DEMO_SOURCE" "$p"
else
  step "git clone https://github.com/sstephenson/bats"
  git clone -q https://github.com/sstephenson/bats "$p" || fail "no network? set PROOFBOUND_DEMO_SOURCE to a local clone of bats"
fi
cd "$p"
git remote remove origin   # nothing is ever pushed
main=$(git rev-parse --abbrev-ref HEAD)
git config user.name spec-owner; git config user.email spec-owner@example.invalid
step "proofbound init $kit"; pb init "$kit" >/dev/null
keyfile() { echo "$work/keys/$1.key"; }
for who in spec-owner demo-reviewer demo-checker ag-claude fl-gpt; do
  PROOFBOUND_KEY=$(keyfile "$who") pb keys init --name "$who" | grep -v '^unchanged' || true
done
mkdir -p .github/workflows
if [[ $kit == speckit ]]; then
  change=001-greeting; spec_root=specs; spec_is=spec
  mkdir -p specs/001-greeting
  printf -- '- [ ] T001 Greeting scripts\n' > specs/001-greeting/tasks.md
  printf 'contrib/greet/\ntest/greet/\n' > specs/001-greeting/scope.paths
  cat > specs/001-greeting/spec.md <<'EOF'
# Feature Specification: Greetings

**Status**: Draft

## Requirements

### Functional Requirements

- **FR-001**: Each greeting script under contrib/greet/ MUST print its greeting followed by the name it is given.
EOF
else
  change=greeting; spec_root=openspec; spec_is=change
  mkdir -p openspec/changes/greeting/specs/greet
  printf '## Why\nGreeting scripts that greet by name.\n' > openspec/changes/greeting/proposal.md
  printf -- '- [ ] Greeting scripts\n' > openspec/changes/greeting/tasks.md
  printf 'contrib/greet/\ntest/greet/\n' > openspec/changes/greeting/scope.paths
  cat > openspec/changes/greeting/specs/greet/spec.md <<'EOF'
## ADDED Requirements

### Requirement: Greet by name
Each greeting script under contrib/greet/ SHALL print its greeting followed by the name it is given.
EOF
fi
printf '{"schema":"proofbound.tests.v1","run":"bin/bats test/greet","paths":["test/greet/"],"timeout_seconds":60}\n' > .proofbound/tests.json
cp "$repo/docs/releases/p9/proofbound-fast-lane.yml" .github/workflows/proofbound-fast-lane.yml
cp "$repo/docs/releases/p9/proofbound-fast-lane-sweep.yml" .github/workflows/proofbound-fast-lane-sweep.yml
cat > .proofbound/fast-lane.json <<'EOF'
{
  "schema": "proofbound.fast-lane.v1",
  "verifiers": [{"key": "fl-gpt", "model_family": "openai", "command": ["proofbound-verifier-stub"]}],
  "agents": [{"key": "ag-claude", "model_family": "anthropic"}],
  "workflow": ".github/workflows/proofbound-fast-lane.yml",
  "earn_after": 2,
  "max_changed_lines": 200,
  "sample_percent": 0,
  "model_required": true
}
EOF
step "cat .proofbound/fast-lane.json   # model_required: the agent's commits must declare their model"
jq -c '{agents, model_required, sample_percent}' .proofbound/fast-lane.json
git add -A -f .proofbound/sdd-profile.json .gitignore AGENTS.md .claude .github .proofbound/keys .proofbound/tests.json .proofbound/fast-lane.json "$spec_root"
git commit -q --no-verify -m "add proofbound, a spec, demo keys and the fast-lane policy with model checks (a person's version)"
setup=$(git rev-parse HEAD)
echo "-- setup ${setup:0:12}: $spec_is $change (area: contrib/greet/, test/greet/), sample_percent 0, model_required true"

agent="$work/agent"
git worktree add -q --detach "$agent" "$main"
(cd "$agent" && PROOFBOUND_KEY=$(keyfile ag-claude) pb keys git-sign >/dev/null && git config --worktree user.name Claude && git config --worktree user.email noreply@anthropic.com)

n=0
# agent_change <model> [main]: a caught greeting, signed by ag-claude, declaring model ("" for none),
# left in $c; with "main" it lands on main. (Not called in $(...), so the counter advances.)
agent_change() {
  local model=$1 trailers="Intent: sdd:$change"
  n=$((n + 1))
  [[ -z $model ]] || trailers+=$'\n'"Model: $model"
  c=$(cd "$agent"; git checkout -q --detach "$main"
    mkdir -p contrib/greet test/greet
    printf '#!/bin/sh\necho "Hello%d, $1"\n' "$n" > "contrib/greet/g$n.sh"
    printf '#!/usr/bin/env bats\n\n@test "g%d greets by name" {\n  run sh contrib/greet/g%d.sh World\n  [ "$status" -eq 0 ]\n  [ "$output" = "Hello%d, World" ]\n}\n' "$n" "$n" "$n" > "test/greet/g$n.bats"
    git add contrib/greet test/greet
    git commit -qm "greet: g$n" -m "$trailers"
    git rev-parse HEAD)
  [[ ${2-} != main ]] || git merge -q --ff-only "$c"
}
# person_review <commit> <who>: a person reviews it, Kept; the review lands on main.
person_review() {
  local c=$1 who=$2 draft
  pb sync all >/dev/null
  pb review draft "$c" > /dev/null
  draft=.proofbound/drafts/$c/draft.json
  jq --arg who "$who" '.declared_reviewer = $who | .reviews[].obligations[].outcome = "VERIFIABLE" | .verdicts[].obligations[].outcome = "SATISFIED"' "$draft" > "$draft.tmp" && mv "$draft.tmp" "$draft"
  PROOFBOUND_KEY=$(keyfile "$who") pb review seal "$draft" | grep -E '^review' || true
  git add -f docs/verification/verdicts gates
  git -c user.name="$who" -c user.email="$who@example.invalid" commit -qm "review ${c:0:12}"
}
lane_line() { pb report agents "$setup" | sed -n '/^Fast lanes/,/^$/p'; }
ci_job() { # ci_job <name> <commit> [--no-checkout]: a fresh clone for one CI job
  rm -rf "$work/ci/$1"; git clone -q --no-checkout "$p" "$work/ci/$1"
  git -C "$work/ci/$1" config user.name proofbound-fast-lane; git -C "$work/ci/$1" config user.email proofbound-fast-lane@example.invalid
  if [[ ${3-} == --no-checkout ]]; then git -C "$work/ci/$1" update-ref --no-deref HEAD "$2"
  else git -C "$work/ci/$1" checkout -q --detach "$2"; fi
}
# fast_lane <commit> <tag>: the sweep, verify and seal jobs on a pull request branch, then merged.
fast_lane() {
  local c=$1 tag=$2 B
  B=$(git rev-parse HEAD)
  (cd "$agent" && git branch -q -f "pr-$tag" "$c")
  ci_job "$tag-sweep" "$c"
  (cd "$work/ci/$tag-sweep" && pb review fast-lane "$c" --sweep-out "$work/ci/$tag-sweep.json" >/dev/null)
  ci_job "$tag-verify" "$c" --no-checkout
  step "(verify job) proofbound review fast-lane ${c:0:12} --sweep sweep.json --base ${B:0:12} --answers-out answers.json"
  (cd "$work/ci/$tag-verify" && pb review fast-lane "$c" --sweep "$work/ci/$tag-sweep.json" --base "$B" --answers-out "$work/ci/$tag-answers.json" --run-id 202) | tail -3
  ci_job "$tag-seal" "$c"
  step "(seal job: the fl- key only) proofbound review fast-lane ${c:0:12} --seal answers.json"
  (cd "$work/ci/$tag-seal" && PROOFBOUND_KEY=$(keyfile fl-gpt) pb review fast-lane "$c" --seal "$work/ci/$tag-answers.json" --run-id 203 | tail -2)
  (cd "$work/ci/$tag-seal" && git add -f docs/verification/verdicts gates && git commit -qm "proofbound: fast-lane review of ${c:0:12}" && git push -q origin "HEAD:pr-$tag")
  git merge -q --no-ff --no-edit "pr-$tag"
}

act "1. the agent declares Model: claude-opus-5-5 and earns its lane"
for _ in 1 2; do
  agent_change claude-opus-5-5 main
  step "git log -1 --format=%B ${c:0:12}"; git log -1 --format=%B "$c"
  person_review "$c" demo-reviewer
done
earned=$c
step "proofbound report agents ${setup:0:12}"
lanes=$(lane_line); printf '%s\n' "$lanes"
grep -q 'ag-claude (anthropic): open' <<<"$lanes" || fail "the lane did not open"
grep -q 'model: claude-opus-5-5, declared' <<<"$lanes" || fail "report agents does not show the declared model"
grep -q 'pending' <<<"$lanes" && fail "claude-opus-5-5 is still pending after two person reviews"

act "2. the agent moves to claude-opus-5-6: the lane stays open, the new ID is pending"
agent_change claude-opus-5-6; x=$c
echo "-- ag-claude wrote ${x:0:12} declaring claude-opus-5-6; it goes through the fast lane"
fast_lane "$x" new-model
fl=docs/verification/verdicts/FL-${x:0:12}.json
step "jq -r '.probation, .verifier_state' $fl"
jq -r '.probation, .verifier_state' "$fl"
[[ $(jq -r '.probation' "$fl") == '[{"agent":"ag-claude","ids":["claude-opus-5-6"]}]' ]] || fail "the seal does not carry the pending ID"
step "proofbound report agents ${setup:0:12}"
pb sync all >/dev/null
lanes=$(lane_line); printf '%s\n' "$lanes"
grep -q 'ag-claude (anthropic): open' <<<"$lanes" || fail "a new ID of the declared family closed the lane"
grep -q 'pending: claude-opus-5-6 (0 of 2 changes)' <<<"$lanes" || fail "the new ID is not pending"
grep -q 'unchecked spot checks 1' <<<"$lanes" || fail "the change is not a spot check at sample_percent 0"
port=$((20000 + RANDOM % 20000))
PROOFBOUND_KEY=$(keyfile demo-checker) "$work/bin/proofbound" ui --base "$setup" --port "$port" --no-agent-review > "$work/ui.log" 2>&1 & ui=$!
trap 'kill $ui 2>/dev/null || true' EXIT
url=""
for _ in $(seq 300); do url=$(sed -n 's/^ui \(http[^ ]*\).*/\1/p' "$work/ui.log"); [[ -n $url ]] && break; sleep 0.1; done
[[ -n $url ]] || { cat "$work/ui.log"; fail "the ui did not start"; }
jar="$work/cookies"; origin="http://127.0.0.1:$port"
curl -s -c "$jar" -b "$jar" -L "$url" -o /dev/null
step "GET /now   (what a person should do next)"
now=$(curl -s -b "$jar" -c "$jar" "$origin/now")
kill $ui 2>/dev/null || true; wait $ui 2>/dev/null || true; trap - EXIT
grep -o 'Spot-check this fast-lane review (new model: ag-claude on claude-opus-5-6)' <<<"$now" | head -1 || fail "Now does not say why the spot check is forced"
echo "-- demo-checker (a person) checks the spot check; demo-reviewer reviews a second claude-opus-5-6 change"
person_review "$x" demo-checker
agent_change claude-opus-5-6 main
person_review "$c" demo-reviewer
step "proofbound report agents ${setup:0:12}"
lanes=$(lane_line); printf '%s\n' "$lanes"
grep -q 'model: claude-opus-5-6, declared' <<<"$lanes" || fail "the lane does not show claude-opus-5-6"
grep -q 'pending' <<<"$lanes" && fail "claude-opus-5-6 is still pending after checks on two changes"
agent_change claude-opus-5-5 main
echo "-- ag-claude goes back to claude-opus-5-5 (${c:0:12}): already cleared"
person_review "$c" demo-reviewer
lanes=$(lane_line)
grep -q 'ag-claude (anthropic): open' <<<"$lanes" && ! grep -q 'pending' <<<"$lanes" || { printf '%s\n' "$lanes"; fail "going back made an ID pending"; }

act "3. the agent moves to gpt-5.2, a model of another family: the lane closes"
agent_change gpt-5.2 main
step "proofbound report agents ${setup:0:12}"
lanes=$(lane_line); printf '%s\n' "$lanes"
grep -q "ag-claude (anthropic): closed" <<<"$lanes" || fail "a foreign-family model did not close the lane"
grep -q "${c:0:12} declares gpt-5.2 (openai), not ag-claude's declared family anthropic" <<<"$lanes" || fail "the lane does not say why"
echo "-- demo-reviewer reviews it anyway (Kept): a review of another family's model earns nothing"
person_review "$c" demo-reviewer
lanes=$(lane_line)
grep -q '(0 so far)' <<<"$lanes" || { printf '%s\n' "$lanes"; fail "a review of a gpt-5.2 commit counted toward reopening"; }

act "4. earned again, then a commit with no Model: trailer closes it"
for _ in 1 2; do agent_change claude-opus-5-5 main; person_review "$c" demo-reviewer; done
lanes=$(lane_line)
grep -q 'ag-claude (anthropic): open' <<<"$lanes" || { printf '%s\n' "$lanes"; fail "the lane did not reopen"; }
agent_change "" main
step "git log -1 --format=%B ${c:0:12}   # no Model: trailer"; git log -1 --format=%B "$c"
step "proofbound report agents ${setup:0:12}"
lanes=$(lane_line); printf '%s\n' "$lanes"
grep -q "ag-claude (anthropic): closed" <<<"$lanes" || fail "a missing Model: did not close the lane"
grep -q 'declares no model' <<<"$lanes" || fail "the lane does not say the model is missing"

act "5. the warranty of a person-reviewed agent change carries its declared model"
pb sync all >/dev/null
step "PROOFBOUND_KEY=spec-owner.key proofbound warranty export ${earned:0:12} --base ${earned:0:12}^ -o earned.warranty.json && proofbound warranty verify earned.warranty.json --repo ."
PROOFBOUND_KEY=$(keyfile spec-owner) pb warranty export "$earned" --base "$earned^" -o "$work/earned.warranty.json" >/dev/null
jq -c '.body.models' "$work/earned.warranty.json"
ver=$(pb warranty verify "$work/earned.warranty.json" --repo .); printf '%s\n' "$ver"
grep -q '^VALID' <<<"$ver" || fail "the warranty does not verify"
grep -q "models=${earned:0:12}:claude-opus-5-5(anthropic)/declared" <<<"$ver" || fail "the warranty does not carry the declared model"

cat <<MSG

== what this shows
- With model checks on, every agent commit declares its model in a signed Model: trailer, and the
  agent earns its lane on a model, not only on a key.
- A new model of the same family kept the lane open but was not trusted yet: its change was a forced
  spot check (Now said "new model"), and only person checks on two changes cleared it.
- A model of another family, and a commit that declared no model, closed the lane, each saying why;
  earning it back took fresh person reviews.
- The warranty of a person-reviewed agent change carries the declared model, and verifies.
The model is what the agent declared in a commit its key signed, never proven by Proofbound.
Every key here is a demo key; the verifier is a stub. Workdir: $work (delete it when done).
MSG
echo "DEMO PASSED"

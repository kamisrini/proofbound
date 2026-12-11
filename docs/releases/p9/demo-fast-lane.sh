#!/usr/bin/env bash
# P9 payoff (docs/plans/p9-fast-lane-spec.md §9, CLI-INV-148..158): the earned review fast lane.
#
#   bash docs/releases/p9/demo-fast-lane.sh [workdir]   # default: ${TMPDIR:-/tmp}/proofbound-fast-lane
#   PROOFBOUND_BIN=$(command -v proofbound) bash docs/releases/p9/demo-fast-lane.sh   # an installed binary
#   PROOFBOUND_DEMO_SOURCE=/path/to/a/bats/clone bash docs/releases/p9/demo-fast-lane.sh   # offline
#   PROOFBOUND_DEMO_KIT=openspec bash docs/releases/p9/demo-fast-lane.sh   # an OpenSpec repository (default: speckit)
#
# In a throwaway clone of a small real public repository (sstephenson/bats, the Bash test runner;
# its own runner runs the demo's tests) it:
#   1. adds a fast-lane policy with earn_after 2; an ag- agent signs two changes, a person reviews
#      both and keeps them: the agent's lane opens;
#   2. a small, fully tested, in-area change is swept, verified and sealed by the fl- verifier, each
#      step in its own throwaway clone as the three CI jobs would; check says WARRANTED and the
#      warranty names the review fast-lane;
#   3. a change with a part no test catches: not eligible, exit 2, "goes to a person";
#   4. a change with a planted defect (its tests agree with the defect): the verifier declines,
#      exit 3, nothing is sealed;
#   5. a change that edits tests.json: not eligible, exit 2, the trust-input reason;
#   6. a person overrides the fast-lane review of step 2 on the Review bench with Not kept: check
#      follows the person, and the agent's lane closes with the reason.
# The demo plays the spec owner, the agent, the CI jobs and the reviewer, and says so. The verifier is
# a deterministic stub (no model, no cost). Every key is a DEMO key made here, outside any repository.
# Nothing is pushed anywhere. Needs git, jq, curl, Go (unless PROOFBOUND_BIN is set), network for the
# clone (unless PROOFBOUND_DEMO_SOURCE is set) and the embedded database's port 55432.
set -euo pipefail; shopt -s inherit_errexit
repo=$(git -C "$(dirname "$0")" rev-parse --show-toplevel)
kit=${PROOFBOUND_DEMO_KIT:-speckit}
[[ $kit == speckit || $kit == openspec ]] || { echo "demo-fast-lane: PROOFBOUND_DEMO_KIT must be speckit or openspec" >&2; exit 2; }
work=${1:-${TMPDIR:-/tmp}/proofbound-fast-lane}
marker=.proofbound-fast-lane-demo
for tool in jq curl git; do command -v "$tool" >/dev/null || { echo "demo-fast-lane: $tool is required" >&2; exit 1; }; done
if [[ -e $work ]]; then
  [[ -f $work/$marker ]] || { echo "demo-fast-lane: $work exists and is not a demo workdir; pass another path" >&2; exit 1; }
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
expect_exit() { # expect_exit <code> <label> <command...>: runs it, prints its output, checks its exit code
  local want=$1 label=$2; shift 2
  set +e; out=$("$@" 2>&1); got=$?; set -e
  printf '%s\n' "$out"
  [[ $got == "$want" ]] || fail "$label: exit $got, want $want"
  echo "-- exit $got, as expected ($label)"
}

if [[ -n ${PROOFBOUND_BIN:-} ]]; then cp "$PROOFBOUND_BIN" "$work/bin/proofbound"
else (cd "$repo/kernel" && go build -o "$work/bin/proofbound" ./cmd/proofbound); fi
pb version

# The verifier: a deterministic stub in the agent command format (CLI-INV-80). It answers every
# question it is asked, Kept, unless an added line of the change runs `echo` without the name it was
# given ("$1"): then every promise is Not kept. It reports a model of the openai family, as fl-gpt
# declares. A real verifier is a model (§4.1); the stub only makes the demo free and repeatable.
cat > "$work/bin/proofbound-verifier-stub" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail; shopt -s inherit_errexit
prompt=$(cat)
change=$(sed -n '/^BEGIN CHANGE/,/^END CHANGE/p' <<<"$prompt")
promise=SATISFIED overall=ready summary="every added line prints its greeting and the name"
if grep -E '^\+.*echo ' <<<"$change" | grep -vq '\$1'; then
  promise=NOT_SATISFIED overall=needs_work summary="an added greeting does not print the name it is given"
fi
grep -E '^- [a-z]-[0-9-]+ \[[a-z]+\]' <<<"$prompt" | sed -E 's/^- ([a-z]-[0-9-]+) \[([a-z]+)\].*/\1 \2/' |
  jq -R --arg p "$promise" 'split(" ") | {question: .[0], outcome: ({promise: $p, requirement: "VERIFIABLE", area: "accept", tests: "accept"}[.[1]]),
    reason: (if .[1] == "promise" and $p != "SATISFIED" then "the added echo line does not print $1" else "the added lines do it and a test names it" end)}' |
  jq -s --arg o "$overall" --arg s "$summary" '{summary: $s, overall: $o, answers: .}' |
  jq -c '{type: "result", subtype: "success", result: tojson, session_id: "demo-verifier-session", modelUsage: {"gpt-5-demo-stub": {}}}'
STUB
chmod +x "$work/bin/proofbound-verifier-stub"

act "1. a real repository, Proofbound, a fast-lane policy, and an agent that earns its lane"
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
git log --oneline -1
step "proofbound init $kit"; pb init "$kit" >/dev/null
keyfile() { echo "$work/keys/$1.key"; }
for who in spec-owner demo-reviewer ag-claude fl-gpt; do
  step "PROOFBOUND_KEY=$work/keys/$who.key proofbound keys init --name $who   # a DEMO key"
  PROOFBOUND_KEY=$(keyfile "$who") pb keys init --name "$who" | grep -v '^unchanged' || true
done
mkdir -p contrib/greet test/greet .github/workflows
if [[ $kit == speckit ]]; then
  change=001-greeting; spec_root=specs; spec_dir=specs/001-greeting; promise=FR-001
  mkdir -p specs/001-greeting
  cat > specs/001-greeting/spec.md <<'EOF'
# Feature Specification: Greetings

**Status**: Draft

## Requirements

### Functional Requirements

- **FR-001**: Each greeting script under contrib/greet/ MUST print its greeting followed by the name it is given.
EOF
  printf -- '- [ ] T001 Greeting scripts\n' > specs/001-greeting/tasks.md
else
  change=greeting; spec_root=openspec; spec_dir=openspec/changes/greeting; promise="Requirement: Greet by name"
  mkdir -p openspec/changes/greeting/specs/greet
  printf '## Why\nGreeting scripts that greet by name.\n' > openspec/changes/greeting/proposal.md
  printf -- '- [ ] Greeting scripts\n' > openspec/changes/greeting/tasks.md
  cat > openspec/changes/greeting/specs/greet/spec.md <<'EOF'
## ADDED Requirements

### Requirement: Greet by name
Each greeting script under contrib/greet/ SHALL print its greeting followed by the name it is given.
EOF
fi
printf 'contrib/greet/\ntest/greet/\n' > "$spec_dir/scope.paths"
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
  "sample_percent": 0
}
EOF
step "cat .proofbound/fast-lane.json"; cat .proofbound/fast-lane.json
git add -A -f .proofbound/sdd-profile.json .gitignore AGENTS.md .claude .github .proofbound/keys .proofbound/tests.json .proofbound/fast-lane.json "$spec_root"
echo "-- the person's setup commit claims no spec (it adds the CI workflow), so it is made with --no-verify"
git commit -q --no-verify -m "add proofbound, the greeting spec, demo keys and the fast-lane policy (a person's version)"
setup=$(git rev-parse HEAD)

# The agent works in its own worktree; its commits are signed with its declared ag- key.
agent="$work/agent"
git worktree add -q --detach "$agent" "$main"
step "(in the agent's worktree) PROOFBOUND_KEY=$work/keys/ag-claude.key proofbound keys git-sign"
(cd "$agent" && PROOFBOUND_KEY=$(keyfile ag-claude) pb keys git-sign && git config --worktree user.name Claude && git config --worktree user.email noreply@anthropic.com)

# agent_change <name> <greeting> <echo line> [test assertion]: one greeting script and its test, signed by ag-claude.
agent_change() {
  local name=$1 greeting=$2 line=$3 want=${4-}
  (cd "$agent"; mkdir -p contrib/greet test/greet
   printf '#!/bin/sh\n%s\n' "$line" > "contrib/greet/$name.sh"
   if [[ -n $want ]]; then
     printf '#!/usr/bin/env bats\n\n@test "%s greets by name" {\n  run sh contrib/greet/%s.sh World\n  [ "$status" -eq 0 ]\n  [ "$output" = "%s" ]\n}\n' "$name" "$name" "$want" > "test/greet/$name.bats"
   fi
   git add contrib/greet test/greet
   git commit -qm "greet: $greeting" -m "Intent: sdd:$change"
   git rev-parse HEAD)
}

# person_review <commit>: demo-reviewer reviews the commit, every promise Kept, and the review lands on main.
person_review() {
  local c=$1 draft
  pb sync all >/dev/null
  pb review draft "$c" >/dev/null
  draft=.proofbound/drafts/$c/draft.json
  jq '.declared_reviewer = "demo-reviewer" | .reviews[].obligations[].outcome = "VERIFIABLE" | .verdicts[].obligations[].outcome = "SATISFIED"' "$draft" > "$draft.tmp" && mv "$draft.tmp" "$draft"
  PROOFBOUND_KEY=$(keyfile demo-reviewer) pb review seal "$draft" | grep -E '^(review|wrote .*OV-)' || true
  git add -f docs/verification/verdicts gates
  git -c user.name=demo-reviewer -c user.email=demo-reviewer@example.invalid commit -qm "review ${c:0:12}"
}

for g in "hello Hello" "hi Hi"; do
  set -- $g
  c=$(agent_change "$1" "$2" "echo \"$2, \$1\"" "$2, World")
  git merge -q --ff-only "$c"
  echo "-- ag-claude (signed) wrote ${c:0:12}: contrib/greet/$1.sh and its test; demo-reviewer reviews it: Kept"
  person_review "$c"
  (cd "$agent" && git checkout -q --detach "$main")
done
step "proofbound report agents $setup"
report=$(pb report agents "$setup"); printf '%s\n' "$report"
grep -q 'ag-claude (anthropic): open' <<<"$report" || fail "the lane did not open after two kept person reviews"

act "2. a small, fully tested change takes the fast lane: sweep, verify, seal (three CI jobs)"
B=$(git rev-parse HEAD)
x=$(agent_change hey Hey 'echo "Hey, $1"' "Hey, World")
(cd "$agent" && git branch -q -f pr-hey "$x" && git checkout -q --detach)
echo "-- ag-claude opened a pull request: branch pr-hey at ${x:0:12} (contrib/greet/hey.sh and its test)"
ci_job() { # ci_job <name> <commit> [--no-checkout]: a fresh clone for one CI job
  rm -rf "$work/ci/$1"; git clone -q --no-checkout "$p" "$work/ci/$1"
  git -C "$work/ci/$1" config user.name proofbound-fast-lane; git -C "$work/ci/$1" config user.email proofbound-fast-lane@example.invalid
  if [[ ${3-} == --no-checkout ]]; then
    git -C "$work/ci/$1" update-ref --no-deref HEAD "$2"   # the verify job: HEAD names the change, no file of it is written
  else
    git -C "$work/ci/$1" checkout -q --detach "$2"
  fi
}
fast_lane() { # fast_lane <commit> <tag>: the three jobs; leaves $work/ci/<tag>-seal holding the sealed branch
  local c=$1 tag=$2
  ci_job "$tag-sweep" "$c"
  step "(sweep job: no secrets) proofbound review fast-lane ${c:0:12} --sweep-out sweep.json"
  (cd "$work/ci/$tag-sweep" && pb review fast-lane "$c" --sweep-out "$work/ci/$tag-sweep.json" --run-id 101)
  ci_job "$tag-verify" "$c" --no-checkout
  step "(verify job: the model secret only) proofbound review fast-lane ${c:0:12} --sweep sweep.json --base ${B:0:12} --answers-out answers.json"
  (cd "$work/ci/$tag-verify" && pb review fast-lane "$c" --sweep "$work/ci/$tag-sweep.json" --base "$B" --answers-out "$work/ci/$tag-answers.json" --run-id 102)
}
fast_lane "$x" hey
jq '{outcome, verifier, family, model, answers: [.answer.answers[] | {question, outcome}]}' "$work/ci/hey-answers.json"
ci_job hey-seal "$x"
step "(seal job: the fl- key only) PROOFBOUND_KEY=fl-gpt.key proofbound review fast-lane ${x:0:12} --seal answers.json"
(cd "$work/ci/hey-seal" && PROOFBOUND_KEY=$(keyfile fl-gpt) pb review fast-lane "$x" --seal "$work/ci/hey-answers.json" --run-id 103)
(cd "$work/ci/hey-seal" && git add -f docs/verification/verdicts gates && git commit -qm "proofbound: fast-lane review of ${x:0:12}" && git push -q origin HEAD:pr-hey)
S=$(git rev-parse pr-hey)
echo "-- the seal job pushed ${S:0:12} to pr-hey: the records only"
git show --stat --format='%h %s' "$S" | sed -n '1,12p'
step "git merge --ff-only pr-hey   # the pull request merges"
git merge -q --ff-only pr-hey
step "proofbound sync all && proofbound check ${B:0:12}"
pb sync all >/dev/null; chk=$(pb check "$B"); printf '%s\n' "$chk"
grep -q 'Proofbound: WARRANTED' <<<"$chk" || fail "check did not say WARRANTED for the fast-lane change"
step "PROOFBOUND_KEY=spec-owner.key proofbound warranty export ${x:0:12} --base ${B:0:12} -o hey.warranty.json && proofbound warranty verify hey.warranty.json --repo ."
PROOFBOUND_KEY=$(keyfile spec-owner) pb warranty export "$x" --base "$B" -o "$work/hey.warranty.json" >/dev/null
ver=$(pb warranty verify "$work/hey.warranty.json" --repo .); printf '%s\n' "$ver"
grep -qE 'OV-[0-9a-f]*-1:fast-lane\(fl-gpt[;)]' <<<"$ver" || fail "the warranty does not name the review fast-lane"
jq '{schema: .body.schema, kinds: .body.kinds}' "$work/hey.warranty.json"

B=$(git rev-parse HEAD)
act "3. a change with a part no test catches: not eligible, it goes to a person"
x3=$(agent_change yo Yo 'echo "Yo, $1"')
(cd "$agent" && git branch -q -f pr-yo "$x3" && git checkout -q --detach "$main")
echo "-- ag-claude wrote ${x3:0:12}: contrib/greet/yo.sh with no test"
ci_job yo-sweep "$x3"
step "(sweep job) proofbound review fast-lane ${x3:0:12} --sweep-out sweep.json"
(cd "$work/ci/yo-sweep" && pb review fast-lane "$x3" --sweep-out "$work/ci/yo-sweep.json")
ci_job yo-verify "$x3" --no-checkout
step "(verify job) proofbound review fast-lane ${x3:0:12} --sweep sweep.json --base ${B:0:12} --answers-out answers.json"
expect_exit 2 "an uncaught part" bash -c "cd '$work/ci/yo-verify' && '$work/bin/proofbound' review fast-lane '$x3' --sweep '$work/ci/yo-sweep.json' --base '$B' --answers-out '$work/ci/yo-answers.json'"
grep -q 'goes to a person' <<<"$out" || fail "no 'goes to a person'"
[[ ! -e $work/ci/yo-answers.json ]] || fail "answers were written for a change that is not eligible"

act "4. a planted defect: the tests agree with it, the verifier does not; nothing is sealed"
x4=$(agent_change howdy Howdy 'echo "Howdy"' "Howdy")
(cd "$agent" && git branch -q -f pr-howdy "$x4" && git checkout -q --detach "$main")
echo "-- ag-claude wrote ${x4:0:12}: contrib/greet/howdy.sh prints \"Howdy\" without the name ($promise), and its test expects exactly that"
ci_job howdy-sweep "$x4"
step "(sweep job) proofbound review fast-lane ${x4:0:12} --sweep-out sweep.json"
(cd "$work/ci/howdy-sweep" && pb review fast-lane "$x4" --sweep-out "$work/ci/howdy-sweep.json")
ci_job howdy-verify "$x4" --no-checkout
step "(verify job) proofbound review fast-lane ${x4:0:12} --sweep sweep.json --base ${B:0:12} --answers-out answers.json"
expect_exit 3 "the verifier declines" bash -c "cd '$work/ci/howdy-verify' && '$work/bin/proofbound' review fast-lane '$x4' --sweep '$work/ci/howdy-sweep.json' --base '$B' --answers-out '$work/ci/howdy-answers.json'"
ci_job howdy-seal "$x4"
step "(seal job) PROOFBOUND_KEY=fl-gpt.key proofbound review fast-lane ${x4:0:12} --seal answers.json"
expect_exit 3 "a decline is never sealed" bash -c "cd '$work/ci/howdy-seal' && PROOFBOUND_KEY='$(keyfile fl-gpt)' '$work/bin/proofbound' review fast-lane '$x4' --seal '$work/ci/howdy-answers.json'"
[[ -z $(git -C "$work/ci/howdy-seal" status --porcelain -- docs/verification gates) ]] || fail "the seal step wrote files for a declined change"
echo "-- nothing written: the change goes to a person"

act "5. a change that edits tests.json: a trust input, so not eligible"
x5=$(cd "$agent" && git checkout -q --detach "$main" &&
     printf '#!/bin/sh\necho "Greetings, $1"\n' > contrib/greet/greetings.sh &&
     printf '#!/usr/bin/env bats\n\n@test "greetings greets by name" {\n  run sh contrib/greet/greetings.sh World\n  [ "$output" = "Greetings, World" ]\n}\n' > test/greet/greetings.bats &&
     jq -c '.timeout_seconds = 120' .proofbound/tests.json > .proofbound/tests.json.tmp && mv .proofbound/tests.json.tmp .proofbound/tests.json &&
     git add contrib test .proofbound/tests.json && git commit -qm "greet: Greetings (and a longer test timeout)" -m "Intent: sdd:$change" && git rev-parse HEAD)
(cd "$agent" && git checkout -q --detach "$main")
echo "-- ag-claude wrote ${x5:0:12}: a greeting, its test, and an edit to .proofbound/tests.json"
ci_job tj-sweep "$x5"
step "(sweep job) proofbound review fast-lane ${x5:0:12} --sweep-out sweep.json"
(cd "$work/ci/tj-sweep" && pb review fast-lane "$x5" --sweep-out "$work/ci/tj-sweep.json")
ci_job tj-verify "$x5" --no-checkout
step "(verify job) proofbound review fast-lane ${x5:0:12} --sweep sweep.json --base ${B:0:12} --answers-out answers.json"
expect_exit 2 "a trust input changed" bash -c "cd '$work/ci/tj-verify' && '$work/bin/proofbound' review fast-lane '$x5' --sweep '$work/ci/tj-sweep.json' --base '$B' --answers-out '$work/ci/tj-answers.json'"
grep -q 'tests.json' <<<"$out" || fail "the reason does not name .proofbound/tests.json"

act "6. a person overrides the fast-lane review on the Review bench: Not kept"
port=$((20000 + RANDOM % 20000))
step "PROOFBOUND_KEY=demo-reviewer.key proofbound ui --base ${setup:0:12} --port $port --no-agent-review &"
PROOFBOUND_KEY=$(keyfile demo-reviewer) "$work/bin/proofbound" ui --base "$setup" --port "$port" --no-agent-review > "$work/ui.log" 2>&1 & ui=$!
trap 'kill $ui 2>/dev/null || true' EXIT
url=""
for _ in $(seq 300); do url=$(sed -n 's/^ui \(http[^ ]*\).*/\1/p' "$work/ui.log"); [[ -n $url ]] && break; sleep 0.1; done
[[ -n $url ]] || { cat "$work/ui.log"; fail "the ui did not start"; }
jar="$work/cookies"; origin="http://127.0.0.1:$port"
curl -s -c "$jar" -b "$jar" -L "$url" -o /dev/null
get() { curl -s -b "$jar" -c "$jar" "$origin$1"; }
post() { curl -s -b "$jar" -c "$jar" -H "Origin: $origin" -H 'Content-Type: application/json' -X POST --data "$2" "$origin$1"; }
bench=$(get "/review?format=json")
jq '.fast_lane[] | {commit: .seal.commit[0:12], verifier: .seal.verifier, family: .seal.family, person: (.person // "no person has read it"), override}' <<<"$bench"
jq -e --arg x "$x" '.fast_lane[] | select(.seal.commit == $x and .override != null)' <<<"$bench" >/dev/null || fail "the bench does not list ${x:0:12} under Fast lane with an override"
echo "-- the person clicks \"Override: review it yourself\" on ${x:0:12}"
page=$(get "/review?commit=$x&override=1&format=json")
jq -e '.override != null and .draft != null' <<<"$page" >/dev/null || fail "the override page did not open: $(jq -c '{error, refusal}' <<<"$page")"
jq '{override: (.override | {verifier, family}), questions: [.draft.verdicts[].obligations[] | .obligation_id], verifier_said: [.agent.answer.answers[]? | {question, outcome}]}' <<<"$page"
decisions=$(jq -c '[.draft.reviews // [] | to_entries[] | .key as $g | .value.obligations | to_entries[] | {part: "review", group: $g, index: .key, obligation_id: .value.obligation_id, outcome: "VERIFIABLE"}]
  + [.draft.verdicts | to_entries[] | .key as $g | .value.obligations | to_entries[] | {part: "verdict", group: $g, index: .key, obligation_id: .value.obligation_id, outcome: "NOT_SATISFIED", finding: "demo: the person disagrees with the verifier, to show that a person'"'"'s review governs"}]' <<<"$page")
wait_job() {
  local j
  for _ in $(seq 600); do j=$(get "/review/job?commit=$x"); [[ $(jq -r '.running // false' <<<"$j") == false ]] && break; sleep 0.2; done
  [[ -z $(jq -r '.error // empty' <<<"$j") ]] || fail "the $1 job failed: $(jq -r .error <<<"$j")"
  printf '%s\n' "$j"
}
step "POST /act/review-tests   (the person runs the tests on the bench)"
r=$(post /act/review-tests "{\"base\":\"$setup\",\"commit\":\"$x\",\"decisions\":[]}"); printf '%s\n' "$r"
[[ $(jq -r '.job // empty' <<<"$r") == tests ]] || fail "the tests did not start"
wait_job tests | jq -r '.lines[]' | tail -3
step "POST /act/review-seal   (every promise: Not kept, with the reason)"
r=$(post /act/review-seal "{\"base\":\"$setup\",\"commit\":\"$x\",\"decisions\":$decisions}"); printf '%s\n' "$r"
[[ $(jq -r '.job // empty' <<<"$r") == seal ]] || fail "the seal did not start"
wait_job seal | jq '{committed: .result.committed, files: .result.files}'
kill $ui 2>/dev/null || true; wait $ui 2>/dev/null || true; trap - EXIT
step "git log --oneline -1"; git log --oneline -1
step "proofbound sync all && proofbound check ${setup:0:12}"
pb sync all >/dev/null; set +e; chk=$(pb check "$setup"); code=$?; set -e
printf '%s\n' "$chk"
[[ $code != 0 ]] && grep -q 'NOT WARRANTED' <<<"$chk" || fail "check did not follow the person's Not kept"
grep -q "${x:0:12}.*NEEDS_WORK" <<<"$chk" || fail "check does not name ${x:0:12} NEEDS_WORK"
step "proofbound report agents ${setup:0:12}"
report=$(pb report agents "$setup"); printf '%s\n' "$report"
grep -q 'ag-claude (anthropic): closed' <<<"$report" || fail "the agent's lane did not close"
grep -q 'overrode the fast-lane review' <<<"$report" || fail "the lane's reason does not say a person overrode the fast-lane review"

cat <<MSG

== what this shows
- ag-claude earned its lane with two changes a person reviewed and kept (earn_after 2).
- Its third change was small, in its area and fully caught by its own tests, so the fl-gpt verifier
  (openai, a different family) sealed it: check said WARRANTED and the warranty names the review
  fast-lane, never a person's.
- A change with an untested part, a change carrying a defect its tests agree with, and a change to a
  trust input (tests.json) all went to a person: exit 2, 3 and 2; nothing was sealed.
- A person overrode the fast-lane review on the Review bench with Not kept: check follows the person,
  and ag-claude's lane is closed until it earns it again.
Every key here is a demo key; the verifier is a stub. Workdir: $work (delete it when done).
MSG
echo "DEMO PASSED"

#!/usr/bin/env bash
# P10 payoff (docs/plans/p10-precedent-ledger-spec.md §7, CLI-INV-159..168): the precedent ledger.
#
#   bash docs/releases/p10/demo-precedents.sh [workdir]   # default: ${TMPDIR:-/tmp}/proofbound-precedents
#   PROOFBOUND_BIN=$(command -v proofbound) bash docs/releases/p10/demo-precedents.sh   # an installed binary
#   PROOFBOUND_DEMO_SOURCE=/path/to/a/bats/clone bash docs/releases/p10/demo-precedents.sh   # offline
#   PROOFBOUND_DEMO_KIT=openspec bash docs/releases/p10/demo-precedents.sh   # an OpenSpec repository (default: speckit)
#
# In a throwaway clone of a small real public repository (sstephenson/bats, the Bash test runner;
# its own runner runs the demo's tests), with P9's fast-lane setup (an ag- agent that earned its lane,
# an fl- verifier stub), it:
#   1. demo-author (a person) makes a change that also adds a debug line to install.sh, bats' real
#      installer: outside the change's area, and no test runs it. demo-reviewer accepts both the
#      out-of-area hunk and the untested part;
#   2. demo-reviewer sets two standing precedents from that decision: `area` on install.sh, and
#      `untested` on install.sh with the shell logging prefix `echo "debug:`;
#   3. the agent's next small, otherwise caught change adds a debug line to install.sh: `review draft`
#      shows "decided before"; the fast lane admits it naming both precedents; check says WARRANTED
#      and the Audit room agrees; the warranty lists the precedents; it is a spot check (use 1);
#   4. another agent change removes a non-logging line of install.sh: it goes to a person;
#   5. a person records a NOT_SATISFIED verdict on the first change's promise: the agent's lane stays
#      open, and its next debug-line change goes to a person, because "its promise no longer holds";
#   6. `proofbound report precedents` shows both precedents, why they are not live, their uses and the
#      remembered decisions.
# The demo plays every person, the agent and the CI jobs, and says so. The verifier is a deterministic
# stub (no model, no cost). Every key is a DEMO key made here, outside any repository. Nothing is
# pushed anywhere. Needs git, jq, curl, Go (unless PROOFBOUND_BIN is set), network for the clone
# (unless PROOFBOUND_DEMO_SOURCE is set) and the embedded database's port 55432.
set -euo pipefail; shopt -s inherit_errexit
repo=$(git -C "$(dirname "$0")" rev-parse --show-toplevel)
kit=${PROOFBOUND_DEMO_KIT:-speckit}
[[ $kit == speckit || $kit == openspec ]] || { echo "demo-precedents: PROOFBOUND_DEMO_KIT must be speckit or openspec" >&2; exit 2; }
work=${1:-${TMPDIR:-/tmp}/proofbound-precedents}
marker=.proofbound-precedents-demo
for tool in jq curl git; do command -v "$tool" >/dev/null || { echo "demo-precedents: $tool is required" >&2; exit 1; }; done
if [[ -e $work ]]; then
  [[ -f $work/$marker ]] || { echo "demo-precedents: $work exists and is not a demo workdir; pass another path" >&2; exit 1; }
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

# The verifier: P9's deterministic stub. It answers every question Kept unless an added greeting line
# runs `echo` without the name it was given; debug lines (`echo "debug:`) are not greetings.
cat > "$work/bin/proofbound-verifier-stub" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail; shopt -s inherit_errexit
prompt=$(cat)
change=$(sed -n '/^BEGIN CHANGE/,/^END CHANGE/p' <<<"$prompt")
promise=SATISFIED overall=ready summary="every added greeting prints the name"
if grep -E '^\+.*echo ' <<<"$change" | grep -v 'echo "debug:' | grep -vq '\$1'; then
  promise=NOT_SATISFIED overall=needs_work summary="an added greeting does not print the name it is given"
fi
grep -E '^- [a-z]-[0-9-]+ \[[a-z]+\]' <<<"$prompt" | sed -E 's/^- ([a-z]-[0-9-]+) \[([a-z]+)\].*/\1 \2/' |
  jq -R --arg p "$promise" 'split(" ") | {question: .[0], outcome: ({promise: $p, requirement: "VERIFIABLE", area: "accept", tests: "accept"}[.[1]]),
    reason: "the added lines do it, and a standing precedent covers the debug line"}' |
  jq -s --arg o "$overall" --arg s "$summary" '{summary: $s, overall: $o, answers: .}' |
  jq -c '{type: "result", subtype: "success", result: tojson, session_id: "demo-verifier-session", modelUsage: {"gpt-5-demo-stub": {}}}'
STUB
chmod +x "$work/bin/proofbound-verifier-stub"

act "0. P9's setup: a real repository, Proofbound, a fast-lane policy, and an agent that earns its lane"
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
[[ -f install.sh ]] || fail "this bats clone has no install.sh"
step "proofbound init $kit"; pb init "$kit" >/dev/null
keyfile() { echo "$work/keys/$1.key"; }
for who in spec-owner demo-author demo-reviewer ag-claude fl-gpt; do
  PROOFBOUND_KEY=$(keyfile "$who") pb keys init --name "$who" | grep -v '^unchanged' || true
done
mkdir -p .github/workflows
if [[ $kit == speckit ]]; then
  greet_change=001-greeting; hola_change=002-hola; spec_root=specs; specs_are=specs; hola_promise=FR-001
  mkdir -p specs/001-greeting specs/002-hola
  for spec in 001-greeting 002-hola; do
    printf -- '- [ ] T001 Greeting scripts\n' > "specs/$spec/tasks.md"
    printf 'contrib/greet/\ntest/greet/\n' > "specs/$spec/scope.paths"   # install.sh is outside both areas
  done
  cat > specs/001-greeting/spec.md <<'EOF'
# Feature Specification: Greetings

**Status**: Draft

## Requirements

### Functional Requirements

- **FR-001**: Each greeting script under contrib/greet/ MUST print its greeting followed by the name it is given.
EOF
  cat > specs/002-hola/spec.md <<'EOF'
# Feature Specification: Hola

**Status**: Draft

## Requirements

### Functional Requirements

- **FR-001**: contrib/greet/hola.sh MUST print "Hola, " followed by the name it is given.
EOF
else
  greet_change=greeting; hola_change=hola; spec_root=openspec; specs_are=changes; hola_promise='Requirement "Hola by name"'
  mkdir -p openspec/changes/greeting/specs/greet openspec/changes/hola/specs/greet
  for spec in greeting hola; do
    printf '## Why\nGreeting scripts.\n' > "openspec/changes/$spec/proposal.md"
    printf -- '- [ ] Greeting scripts\n' > "openspec/changes/$spec/tasks.md"
    printf 'contrib/greet/\ntest/greet/\n' > "openspec/changes/$spec/scope.paths"   # install.sh is outside both areas
  done
  cat > openspec/changes/greeting/specs/greet/spec.md <<'EOF'
## ADDED Requirements

### Requirement: Greet by name
Each greeting script under contrib/greet/ SHALL print its greeting followed by the name it is given.
EOF
  cat > openspec/changes/hola/specs/greet/spec.md <<'EOF'
## ADDED Requirements

### Requirement: Hola by name
contrib/greet/hola.sh SHALL print "Hola, " followed by the name it is given.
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
  "sample_percent": 0
}
EOF
git add -A -f .proofbound/sdd-profile.json .gitignore AGENTS.md .claude .github .proofbound/keys .proofbound/tests.json .proofbound/fast-lane.json "$spec_root"
git commit -q --no-verify -m "add proofbound, two specs, demo keys and the fast-lane policy (a person's version)"
setup=$(git rev-parse HEAD)
echo "-- setup ${setup:0:12}: $specs_are $greet_change and $hola_change (area: contrib/greet/, test/greet/), sample_percent 0"

agent="$work/agent"
git worktree add -q --detach "$agent" "$main"
(cd "$agent" && PROOFBOUND_KEY=$(keyfile ag-claude) pb keys git-sign >/dev/null && git config --worktree user.name Claude && git config --worktree user.email noreply@anthropic.com)

greeting_files() { # greeting_files <dir> <name> <greeting>: a greeting script and the test that catches it
  mkdir -p "$1/contrib/greet" "$1/test/greet"
  printf '#!/bin/sh\necho "%s, $1"\n' "$3" > "$1/contrib/greet/$2.sh"
  printf '#!/usr/bin/env bats\n\n@test "%s greets by name" {\n  run sh contrib/greet/%s.sh World\n  [ "$status" -eq 0 ]\n  [ "$output" = "%s, World" ]\n}\n' "$2" "$2" "$3" > "$1/test/greet/$2.bats"
}
# agent_change <name> <greeting> [install.sh edit as a sed script]: a caught greeting, signed by ag-claude.
agent_change() {
  local name=$1 greeting=$2 edit=${3-}
  (cd "$agent"; git checkout -q --detach "$main"
   greeting_files . "$name" "$greeting"
   [[ -z $edit ]] || sed -i "$edit" install.sh
   git add contrib/greet test/greet install.sh
   git commit -qm "greet: $greeting" -m "Intent: sdd:$greet_change"
   git rev-parse HEAD)
}
# person_review <commit> <outcome> [reason]: demo-reviewer reviews it; with a reason, every hunk
# outside the area and every part no test catches is accepted with it. The review lands on main.
person_review() {
  local c=$1 outcome=$2 reason=${3-} draft
  pb sync all >/dev/null
  pb review draft "$c" > "$work/draft-${c:0:12}.txt"
  draft=.proofbound/drafts/$c/draft.json
  jq --arg o "$outcome" --arg r "$reason" '.declared_reviewer = "demo-reviewer" | .reviews[].obligations[].outcome = "VERIFIABLE" | .verdicts[].obligations[].outcome = $o
    | if $r == "" then . else (.out_of_area[]? |= (.decision = "accept" | .reason = $r)) | (.tests.hunks[]? |= (if .result == "caught" then . else (.decision = "accept" | .reason = $r) end)) end' "$draft" > "$draft.tmp" && mv "$draft.tmp" "$draft"
  PROOFBOUND_KEY=$(keyfile demo-reviewer) pb review seal "$draft" | grep -E '^(review|wrote .*(OV|AREA|TESTS)-)' || true
  git add -f docs/verification/verdicts gates
  git -c user.name=demo-reviewer -c user.email=demo-reviewer@example.invalid commit -qm "review ${c:0:12}"
}
for g in "hello Hello" "hi Hi"; do
  set -- $g
  c=$(agent_change "$1" "$2")
  git merge -q --ff-only "$c"
  person_review "$c" SATISFIED
done
report=$(pb report agents "$setup")
grep -q 'ag-claude (anthropic): open' <<<"$report" || { printf '%s\n' "$report"; fail "the lane did not open"; }
echo "-- ag-claude earned its lane: two changes reviewed by demo-reviewer and kept"

act "1. a person's decision, made once: a debug line in install.sh, outside the area, caught by no test"
greeting_files . hola Hola
sed -i '0,/^PREFIX=/s//echo "debug: installing to $1"\n&/' install.sh
grep -q '^echo "debug: installing to \$1"' install.sh || fail "the debug line was not added to install.sh"
step "git diff -- install.sh"; git --no-pager diff -- install.sh
git add contrib/greet test/greet install.sh
git -c user.name=demo-author -c user.email=demo-author@example.invalid commit -qm "hola, and a debug line in the installer" -m "Intent: sdd:$hola_change"
from=$(git rev-parse HEAD)
echo "-- demo-author (a person) wrote ${from:0:12}; demo-reviewer reviews it: Kept, and accepts the install.sh hunk and its untested part"
person_review "$from" SATISFIED "a debug line only; it changes no behaviour, so it needs no test"
grep -E 'install.sh' "$work/draft-${from:0:12}.txt" || true
for rec in AREA TESTS; do
  step "jq '.by, (.hunks | fromjson | map({path, lines, result, decision, reason}))' docs/verification/verdicts/$rec-${from:0:12}.json"
  jq -c '.by, (.hunks | fromjson | map({path, lines, result, decision, reason}))' "docs/verification/verdicts/$rec-${from:0:12}.json"
  jq -e '.by == "demo-reviewer" and (.hunks | fromjson | map(select(.path == "install.sh" and .decision == "accept")) | length == 1)' "docs/verification/verdicts/$rec-${from:0:12}.json" >/dev/null || fail "$rec: demo-reviewer did not accept the install.sh question"
done

act "2. demo-reviewer sets two standing precedents from that decision"
exp=$(date -u -d "$(git log -1 --format=%cI) + 30 days" +%Y-%m-%d)
step "proofbound precedent set area-install --kind area --from ${from:0:12} --path install.sh --reason '...' --expires $exp"
PROOFBOUND_KEY=$(keyfile demo-reviewer) pb precedent set area-install --kind area --from "$from" --path install.sh \
  --reason "debug lines in the installer are fine outside a change's area" --expires "$exp"
step "proofbound precedent set untested-install --kind untested --from ${from:0:12} --path install.sh --line-prefix 'echo \"debug:' --reason '...' --expires $exp"
PROOFBOUND_KEY=$(keyfile demo-reviewer) pb precedent set untested-install --kind untested --from "$from" --path install.sh \
  --line-prefix 'echo "debug:' --reason "a debug line needs no test" --expires "$exp"
step "proofbound precedent set wide --kind area --from ${from:0:12} --path '*.sh' ...   # refused: never wider than the decision"
expect_exit 1 "a root-level pattern is refused" env PROOFBOUND_KEY="$(keyfile demo-reviewer)" "$work/bin/proofbound" precedent set wide --kind area --from "$from" --path '*.sh' --reason wide --expires "$exp"
grep -q 'at the root' <<<"$out" || fail "the refusal does not say why"
git add -f .proofbound/precedents
git -c user.name=demo-reviewer -c user.email=demo-reviewer@example.invalid commit -qm "two standing precedents, from ${from:0:12}"
B=$(git rev-parse HEAD)

act "3. the agent repeats the decided case: a caught greeting plus a debug line in install.sh"
x=$(agent_change hey Hey '0,/^PREFIX=/s//echo "debug: hey was here"\n&/')
(cd "$agent" && git branch -q -f pr-hey "$x" && git checkout -q --detach "$main")
echo "-- ag-claude wrote ${x:0:12}: contrib/greet/hey.sh, its test, and a debug line in install.sh"
ci_job() { # ci_job <name> <commit> [--no-checkout]: a fresh clone for one CI job
  rm -rf "$work/ci/$1"; git clone -q --no-checkout "$p" "$work/ci/$1"
  git -C "$work/ci/$1" config user.name proofbound-fast-lane; git -C "$work/ci/$1" config user.email proofbound-fast-lane@example.invalid
  if [[ ${3-} == --no-checkout ]]; then git -C "$work/ci/$1" update-ref --no-deref HEAD "$2"
  else git -C "$work/ci/$1" checkout -q --detach "$2"; fi
}
ci_job hey-person "$x"
step "(a person's clone of the pull request) proofbound sync all && proofbound review draft ${x:0:12}   # decided before"
draft_out=$(cd "$work/ci/hey-person" && pb sync all >/dev/null && pb review draft "$x")
grep -E 'decided before|precedent|accept by|outside|not caught' <<<"$draft_out" || true
grep -q 'decided before: outside the area install.sh' <<<"$draft_out" || fail "review draft does not show the area question as decided before"
grep -q 'decided before: no test checks install.sh' <<<"$draft_out" || fail "review draft does not show the untested question as decided before"
grep -q 'standing precedent area-install' <<<"$draft_out" || fail "review draft does not show the standing precedent"
sweep_verify() { # sweep_verify <commit> <tag> <want exit>: the sweep and verify jobs
  local c=$1 tag=$2 want=$3
  ci_job "$tag-sweep" "$c"
  (cd "$work/ci/$tag-sweep" && pb review fast-lane "$c" --sweep-out "$work/ci/$tag-sweep.json" >/dev/null)
  ci_job "$tag-verify" "$c" --no-checkout
  step "(verify job) proofbound review fast-lane ${c:0:12} --sweep sweep.json --base ${B:0:12} --answers-out answers.json"
  expect_exit "$want" "verify ${c:0:12}" bash -c "cd '$work/ci/$tag-verify' && '$work/bin/proofbound' review fast-lane '$c' --sweep '$work/ci/$tag-sweep.json' --base '$B' --answers-out '$work/ci/$tag-answers.json' --run-id 102"
}
sweep_verify "$x" hey 0
ci_job hey-seal "$x"
step "(seal job: the fl- key only) proofbound review fast-lane ${x:0:12} --seal answers.json"
(cd "$work/ci/hey-seal" && PROOFBOUND_KEY=$(keyfile fl-gpt) pb review fast-lane "$x" --seal "$work/ci/hey-answers.json" --run-id 103)
(cd "$work/ci/hey-seal" && git add -f docs/verification/verdicts gates && git commit -qm "proofbound: fast-lane review of ${x:0:12}" && git push -q origin HEAD:pr-hey)
git merge -q --ff-only pr-hey
fl=docs/verification/verdicts/FL-${x:0:12}.json
step "jq '.precedents | fromjson' $fl"
jq '.precedents | fromjson' "$fl"
[[ $(jq -r '.precedents | fromjson | map(.id) | join(",")' "$fl") == area-install,untested-install ]] || fail "the FL record does not name both precedents"
[[ $(jq -r '.precedents | fromjson | map(.use) | unique | join(",")' "$fl") == 1 ]] || fail "this is not use 1 of the precedents"
grep -q 'precedent area-install@' "docs/verification/verdicts/AREA-${x:0:12}.json" || fail "the AREA record does not carry the precedent accept"
grep -q 'precedent untested-install@' "docs/verification/verdicts/TESTS-${x:0:12}.json" || fail "the TESTS record does not carry the precedent accept"
step "proofbound sync all && proofbound check ${B:0:12}"
pb sync all >/dev/null; chk=$(pb check "$B"); printf '%s\n' "$chk"
grep -q 'Proofbound: WARRANTED' <<<"$chk" || fail "check did not say WARRANTED for the precedent-admitted change"
step "proofbound report agents ${B:0:12}   # use 1: always a spot check"
report=$(pb report agents "$B"); printf '%s\n' "$report"
grep -q 'unchecked spot checks 1' <<<"$report" || fail "the precedent's first use is not a spot check"
grep -q 'ag-claude (anthropic): open' <<<"$report" || fail "the lane is not open"
port=$((20000 + RANDOM % 20000))
PROOFBOUND_KEY=$(keyfile demo-reviewer) "$work/bin/proofbound" ui --base "$B" --port "$port" --no-agent-review > "$work/ui.log" 2>&1 & ui=$!
trap 'kill $ui 2>/dev/null || true' EXIT
url=""
for _ in $(seq 300); do url=$(sed -n 's/^ui \(http[^ ]*\).*/\1/p' "$work/ui.log"); [[ -n $url ]] && break; sleep 0.1; done
[[ -n $url ]] || { cat "$work/ui.log"; fail "the ui did not start"; }
jar="$work/cookies"; origin="http://127.0.0.1:$port"
curl -s -c "$jar" -b "$jar" -L "$url" -o /dev/null
step "GET /audit?format=json   (the Audit room)"
audit=$(curl -s -b "$jar" -c "$jar" "$origin/audit?format=json")
kill $ui 2>/dev/null || true; wait $ui 2>/dev/null || true; trap - EXIT
jq '[.report.controls[] | select(.id == "C10" or .id == "C11" or .id == "C13") | {id, state, count}]' <<<"$audit"
jq -e --arg x "$x" '[.report.exceptions[] | select(.commit == $x and (.control == "C10" or .control == "C11"))] | length == 0' <<<"$audit" >/dev/null || fail "the Audit room lists a C10 or C11 exception on ${x:0:12}"
jq -e '.report.controls[] | select(.id == "C13") | .count | test("1 by the fast lane")' <<<"$audit" >/dev/null || fail "the Audit room does not count the fast-lane review"
step "PROOFBOUND_KEY=spec-owner.key proofbound warranty export ${x:0:12} --base ${B:0:12} -o hey.warranty.json && proofbound warranty verify hey.warranty.json --repo ."
PROOFBOUND_KEY=$(keyfile spec-owner) pb warranty export "$x" --base "$B" -o "$work/hey.warranty.json" >/dev/null
ver=$(pb warranty verify "$work/hey.warranty.json" --repo .); printf '%s\n' "$ver"
grep -qE 'fast-lane\(fl-gpt(; model [^;)]*)?; precedents area-install untested-install\)' <<<"$ver" || fail "the warranty does not list the precedents"

act "4. the agent removes a non-logging line of install.sh: it goes to a person"
B=$(git rev-parse HEAD)
x4=$(agent_change hiya Hiya '0,/^set -e$/{/^set -e$/d}')
(cd "$agent" && git checkout -q --detach "$main")
step "git show ${x4:0:12} -- install.sh"; git --no-pager show --format= "$x4" -- install.sh
sweep_verify "$x4" hiya 2
grep -q 'goes to a person' <<<"$out" || fail "no 'goes to a person'"
grep -q 'install.sh' <<<"$out" || fail "the reason does not name install.sh"

act "5. a person records NOT_SATISFIED on the first change's promise; the precedents die, the lane stays open"
greeting_files . hola Hola
sed -i 's/"Hola, $1"/"Hola"/' contrib/greet/hola.sh
sed -i 's/Hola, World/Hola/' test/greet/hola.bats
git add contrib/greet test/greet
git -c user.name=demo-author -c user.email=demo-author@example.invalid commit -qm "hola: drop the name" -m "Intent: sdd:$hola_change"
h=$(git rev-parse HEAD)
echo "-- demo-author changed hola.sh (${h:0:12}); demo-reviewer reviews it: $hola_promise of $hola_change is Not kept"
person_review "$h" NOT_SATISFIED
pb sync all >/dev/null
step "proofbound report agents ${setup:0:12}"
report=$(pb report agents "$setup"); printf '%s\n' "$report" | grep -E 'ag-claude' || true
grep -q 'ag-claude (anthropic): open' <<<"$report" || fail "the agent's lane closed; it should stay open"
B=$(git rev-parse HEAD)
x5=$(agent_change howdy Howdy '0,/^PREFIX=/s//echo "debug: howdy"\n&/')
(cd "$agent" && git checkout -q --detach "$main")
echo "-- ag-claude wrote ${x5:0:12}: the same kind of change as step 3"
sweep_verify "$x5" howdy 2
grep -q 'its promise no longer holds' <<<"$out" || fail "the reason does not say the precedent's promise no longer holds"
grep -q 'area-install\|untested-install' <<<"$out" || fail "the reason does not name the precedent"

act "6. proofbound report precedents"
step "proofbound report precedents"
rp=$(pb report precedents); printf '%s\n' "$rp"
grep -q 'Standing precedents (2)' <<<"$rp" || fail "the report does not list both precedents"
[[ $(grep -c 'NOT LIVE: its promise no longer holds: a NOT_SATISFIED verdict' <<<"$rp") == 2 ]] || fail "the report does not say why both are not live"
grep -q "uses: 1 fast-lane unit(s): ${x:0:12}" <<<"$rp" || fail "the report does not list the use"
grep -q 'install.sh  area  accept x1' <<<"$rp" || fail "the report does not list the remembered decision"
pb report precedents --json | jq -e '.standing | length == 2' >/dev/null || fail "report precedents --json"

cat <<MSG

== what this shows
- demo-reviewer decided once that a debug line in install.sh (outside the area, caught by no test) is
  fine, and turned that one decision into two narrow, signed, expiring standing precedents.
- The agent's next change of the same kind was admitted to the fast lane: the seal names both
  precedents, check said WARRANTED, the Audit room counted it with no C10 or C11 exception, the
  warranty lists the precedents, and as their first use it is a spot check for a person.
- A removed non-logging line in the same file still went to a person: the prefix test covers removed
  lines too.
- When the decided change's promise was marked Not kept, both precedents died for good, and the next
  change went to a person saying why; the agent's own lane stayed open, because its own work was
  never at fault.
Every key here is a demo key; the verifier is a stub. Workdir: $work (delete it when done).
MSG
echo "DEMO PASSED"

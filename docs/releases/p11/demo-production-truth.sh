#!/usr/bin/env bash
# P11 payoff (docs/plans/p11-production-truth-spec.md §12, CLI-INV-169..175): production truth.
#
#   bash docs/releases/p11/demo-production-truth.sh [workdir]   # default: ${TMPDIR:-/tmp}/proofbound-production
#   PROOFBOUND_BIN=$(command -v proofbound) bash docs/releases/p11/demo-production-truth.sh   # an installed binary
#   PROOFBOUND_DEMO_SOURCE=/path/to/a/bats/clone bash docs/releases/p11/demo-production-truth.sh   # no network
#   PROOFBOUND_DEMO_KIT=openspec bash docs/releases/p11/demo-production-truth.sh   # an OpenSpec repository (default: speckit)
#
# The default run clones sstephenson/bats over the network; with PROOFBOUND_DEMO_SOURCE set it needs
# no network at all (the DoD's run). In a throwaway clone, with P9's fast lane (an ag- agent that earns
# its lane) and an ops- deploy key, it:
#   1. sets the outcome policy (a person's version): production counts, release-bot[bot] deploys;
#   2. a stub GitHub `success` deployment_status, mapped by map-deployment-status.sh, is recorded as
#      `deployed` by the ops- key;
#   3. the agent's next change (a greeting plus a debug line in install.sh) is reviewed and kept by
#      demo-reviewer, who also sets a standing precedent from that decision (P10);
#   4. a stub `failure` status is recorded as `deploy_failed`; a status posted by someone outside the
#      deployers records nothing;
#   5. report promises: PROVEN, suspect in production; report agents: the lane is paused; report
#      outcomes prints the attribution command;
#   6. on-call (a person who did not work on the change) attributes it: NOT KEPT (production), the
#      lane is closed, the precedent is not live, and check over the change is BLOCKED with
#      "not kept in production:";
#   7. on-call withdraws it, and everything returns to step 5's state.
# The demo plays every person, the agent and the deploy job, and says so. Every key is a DEMO key made
# here, outside any repository. Nothing is pushed anywhere. Needs git, jq, Go (unless PROOFBOUND_BIN is
# set) and the embedded database's port 55432.
set -euo pipefail; shopt -s inherit_errexit
repo=$(git -C "$(dirname "$0")" rev-parse --show-toplevel)
kit=${PROOFBOUND_DEMO_KIT:-speckit}
[[ $kit == speckit || $kit == openspec ]] || { echo "demo-production-truth: PROOFBOUND_DEMO_KIT must be speckit or openspec" >&2; exit 2; }
here="$repo/docs/releases/p11"
work=${1:-${TMPDIR:-/tmp}/proofbound-production}
marker=.proofbound-production-demo
for tool in jq git; do command -v "$tool" >/dev/null || { echo "demo-production-truth: $tool is required" >&2; exit 1; }; done
if [[ -e $work ]]; then
  [[ -f $work/$marker ]] || { echo "demo-production-truth: $work exists and is not a demo workdir; pass another path" >&2; exit 1; }
  rm -rf "$work"
fi
mkdir -p "$work/bin" "$work/keys" "$work/events"; touch "$work/$marker"
unset DATABASE_URL PROOFBOUND_KEY
export XDG_CONFIG_HOME="$work/config"   # keys live outside every repository, never in git
export PATH="$work/bin:$PATH"
act() { printf '\n\n======== %s\n' "$*"; }
step() { printf '\n$ %s\n' "$*"; }
pb() { "$work/bin/proofbound" "$@"; }
fail() { echo "FAIL: $*" >&2; exit 1; }
want() { # want <pattern> <label> <text>: the text holds the pattern
  grep -q -- "$1" <<<"$3" || { printf '%s\n' "$3"; fail "$2"; }
}

if [[ -n ${PROOFBOUND_BIN:-} ]]; then cp "$PROOFBOUND_BIN" "$work/bin/proofbound"
else (cd "$repo/kernel" && go build -o "$work/bin/proofbound" ./cmd/proofbound); fi
pb version

act "0. a real repository, Proofbound, a fast-lane policy, and an agent that earns its lane"
p="$work/bats"
if [[ -n ${PROOFBOUND_DEMO_SOURCE:-} ]]; then
  step "git clone $PROOFBOUND_DEMO_SOURCE (a local copy: PROOFBOUND_DEMO_SOURCE)"
  git clone -q "$PROOFBOUND_DEMO_SOURCE" "$p"
else
  step "git clone https://github.com/sstephenson/bats"
  git clone -q https://github.com/sstephenson/bats "$p" || fail "no network? set PROOFBOUND_DEMO_SOURCE to a local clone of bats"
fi
cd "$p"
git remote remove origin 2>/dev/null || true   # nothing is ever pushed
main=$(git rev-parse --abbrev-ref HEAD)
git config user.name spec-owner; git config user.email spec-owner@example.invalid
[[ -f install.sh ]] || fail "this bats clone has no install.sh"
step "proofbound init $kit"; pb init "$kit" >/dev/null
keyfile() { echo "$work/keys/$1.key"; }
for who in spec-owner demo-reviewer on-call ag-claude fl-gpt ops-deploy; do
  PROOFBOUND_KEY=$(keyfile "$who") pb keys init --name "$who" | grep -v '^unchanged' || true
done
mkdir -p .github/workflows
if [[ $kit == speckit ]]; then
  change=001-greeting; spec_root=specs; obligation=FR-001
  mkdir -p specs/001-greeting
  printf -- '- [ ] T001 Greeting scripts\n' > specs/001-greeting/tasks.md
  printf 'contrib/greet/\ntest/greet/\n' > specs/001-greeting/scope.paths   # install.sh is outside the area
  cat > specs/001-greeting/spec.md <<'EOF'
# Feature Specification: Greetings

**Status**: Draft

## Requirements

### Functional Requirements

- **FR-001**: Each greeting script under contrib/greet/ MUST print its greeting followed by the name it is given.
EOF
else
  change=greeting; spec_root=openspec; obligation=O-ADD-GREET-BY-NAME
  mkdir -p openspec/changes/greeting/specs/greet
  printf '## Why\nGreeting scripts that greet by name.\n' > openspec/changes/greeting/proposal.md
  printf -- '- [ ] Greeting scripts\n' > openspec/changes/greeting/tasks.md
  printf 'contrib/greet/\ntest/greet/\n' > openspec/changes/greeting/scope.paths   # install.sh is outside the area
  cat > openspec/changes/greeting/specs/greet/spec.md <<'EOF'
## ADDED Requirements

### Requirement: Greet by name
Each greeting script under contrib/greet/ SHALL print its greeting followed by the name it is given.
EOF
fi
printf '{"schema":"proofbound.tests.v1","run":"bin/bats test/greet","paths":["test/greet/"],"timeout_seconds":60}\n' > .proofbound/tests.json
cp "$repo/docs/releases/p9/proofbound-fast-lane.yml" .github/workflows/proofbound-fast-lane.yml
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
git commit -q --no-verify -m "add proofbound, a spec, demo keys and the fast-lane policy (a person's version)"
setup=$(git rev-parse HEAD)

agent="$work/agent"
git worktree add -q --detach "$agent" "$main"
(cd "$agent" && PROOFBOUND_KEY=$(keyfile ag-claude) pb keys git-sign >/dev/null && git config --worktree user.name Claude && git config --worktree user.email noreply@anthropic.com)
greeting_files() { # greeting_files <dir> <name> <greeting>: a greeting script and the test that catches it
  mkdir -p "$1/contrib/greet" "$1/test/greet"
  printf '#!/bin/sh\necho "%s, $1"\n' "$3" > "$1/contrib/greet/$2.sh"
  printf '#!/usr/bin/env bats\n\n@test "%s greets by name" {\n  run sh contrib/greet/%s.sh World\n  [ "$status" -eq 0 ]\n  [ "$output" = "%s, World" ]\n}\n' "$2" "$2" "$3" > "$1/test/greet/$2.bats"
}
agent_change() { # agent_change <name> <greeting> [install.sh edit]: a caught greeting, signed by ag-claude
  local name=$1 greeting=$2 edit=${3-}
  (cd "$agent"; git checkout -q --detach "$main"
   greeting_files . "$name" "$greeting"
   [[ -z $edit ]] || sed -i "$edit" install.sh
   git add contrib/greet test/greet install.sh
   git commit -qm "greet: $greeting" -m "Intent: sdd:$change"
   git rev-parse HEAD)
}
person_review() { # person_review <commit> <outcome> [reason]: demo-reviewer reviews it on main
  local c=$1 outcome=$2 reason=${3-} draft
  pb sync all >/dev/null
  pb review draft "$c" > "$work/draft-${c:0:12}.txt"
  draft=.proofbound/drafts/$c/draft.json
  jq --arg o "$outcome" --arg r "$reason" '.declared_reviewer = "demo-reviewer" | .reviews[].obligations[].outcome = "VERIFIABLE" | .verdicts[].obligations[].outcome = $o
    | if $r == "" then . else (.out_of_area[]? |= (.decision = "accept" | .reason = $r)) | (.tests.hunks[]? |= (if .result == "caught" then . else (.decision = "accept" | .reason = $r) end)) end' "$draft" > "$draft.tmp" && mv "$draft.tmp" "$draft"
  PROOFBOUND_KEY=$(keyfile demo-reviewer) pb review seal "$draft" | grep -E '^review' || true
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
want 'ag-claude (anthropic): open' "the lane did not open" "$report"
echo "-- ag-claude earned its lane: two changes reviewed by demo-reviewer and kept"

act "1. a person commits the outcome policy: production counts; only release-bot[bot] deploys"
cat > .proofbound/outcomes.json <<'EOF'
{
  "schema": "proofbound.outcomes.v1",
  "environments": ["production"],
  "auto_attribute": false,
  "deployers": ["release-bot[bot]"]
}
EOF
step "cat .proofbound/outcomes.json"; cat .proofbound/outcomes.json
git add -f .proofbound/outcomes.json
git -c user.name=spec-owner -c user.email=spec-owner@example.invalid commit -qm "production truth: the outcome policy"

# deploy_event <state> <sha> <creator>: a stub of the GitHub deployment_status event the workflow gets.
deploy_event() {
  local f="$work/events/$1-${2:0:12}-$3.json"
  jq -n --arg s "$1" --arg sha "$2" --arg who "$3" '{deployment_status: {state: $s, creator: {login: $who}, log_url: "https://example.invalid/deploys/\($sha[0:7])"},
    deployment: {id: 4242, sha: $sha, environment: "production", creator: {login: $who}}}' > "$f"
  echo "$f"
}
# deploy_job <event>: the sample workflow's step, as the deploy bot with the ops- key (no push here).
deploy_job() {
  local flags
  mapfile -t flags < <(bash "$here/map-deployment-status.sh" "$1" .proofbound/outcomes.json)
  if [[ ${#flags[@]} -eq 0 ]]; then echo "-- the deploy job recorded nothing"; return 0; fi
  step "proofbound record outcome ${flags[*]} --commit   (the deploy job, signing as ops-deploy)"
  GIT_AUTHOR_NAME=release-bot GIT_AUTHOR_EMAIL=release-bot@example.invalid GIT_COMMITTER_NAME=release-bot GIT_COMMITTER_EMAIL=release-bot@example.invalid \
    PROOFBOUND_KEY=$(keyfile ops-deploy) pb record outcome "${flags[@]}" --commit
}

act "2. the deploy succeeds: the deploy job records it"
good=$(git rev-parse HEAD)
deploy_job "$(deploy_event success "$good" 'release-bot[bot]')"

act "3. the agent's next change is reviewed and kept; demo-reviewer sets a precedent from that decision"
x=$(agent_change hey Hey '0,/^PREFIX=/s//echo "debug: hey was here"\n&/')
git merge -q --ff-only "$x"
echo "-- ag-claude wrote ${x:0:12}: contrib/greet/hey.sh, its test, and a debug line in install.sh"
person_review "$x" SATISFIED "a debug line only; it changes no behaviour, so it needs no test"
exp=$(date -u -d "$(git log -1 --format=%cI) + 30 days" +%Y-%m-%d)
step "proofbound precedent set area-install --kind area --from ${x:0:12} --path install.sh --reason '...' --expires $exp"
PROOFBOUND_KEY=$(keyfile demo-reviewer) pb precedent set area-install --kind area --from "$x" --path install.sh \
  --reason "debug lines in the installer are fine outside a change's area" --expires "$exp" | sed -n 1,3p
git add -f .proofbound/precedents
git -c user.name=demo-reviewer -c user.email=demo-reviewer@example.invalid commit -qm "a standing precedent, from ${x:0:12}"
pb sync all >/dev/null
rp=$(pb report precedents)
want 'area-install' "the precedent is not listed" "$rp"
grep -q 'NOT LIVE' <<<"$rp" && { printf '%s\n' "$rp"; fail "the precedent is not live before the failure"; }
echo "-- the precedent area-install is live"

act "4. the next deploy fails; a status from outside the deployers records nothing"
bad=$(git rev-parse HEAD)
step "(a failure status posted by mallory, who is not a deployer)"
deploy_job "$(deploy_event failure "$bad" mallory)"
deploy_job "$(deploy_event failure "$bad" 'release-bot[bot]')"

act "5. what Proofbound says now"
pb sync all >/dev/null
step "proofbound report promises"
rpr=$(pb report promises); printf '%s\n' "$rpr" | grep -E "$obligation|promises at" || true
want 'PROVEN, suspect in production' "the promise is not a suspect" "$rpr"
step "proofbound report agents ${setup:0:12}"
ra=$(pb report agents "$setup"); printf '%s\n' "$ra" | grep -E 'ag-claude' || true
want 'ag-claude (anthropic): paused' "the lane is not paused" "$ra"
step "proofbound report outcomes"
ro=$(pb report outcomes); printf '%s\n' "$ro"
want "suspect ${x:0:12}" "the agent's change is not the suspect" "$ro"
want "next: proofbound record attribution" "report outcomes does not print the next command" "$ro"
oc=$(pb report outcomes --json | jq -r '.outcomes[] | select(.bad) | .name')
[[ $oc == OC-* ]] || fail "no bad outcome in report outcomes --json"
before=$(git rev-parse "$x^1")
step "proofbound check ${before:0:12}   # an open suspect never blocks"
set +e; chk=$(pb check "$before"); set -e; printf '%s\n' "$chk" | sed -n 1,3p
want 'Proofbound: WARRANTED' "check is not WARRANTED while it is only a suspect" "$chk"

act "6. on-call, who did not work on the change, attributes the failure to it"
step "proofbound record attribution $oc --to ${x:0:12} --reason 'the installer change broke the deploy' --commit"
git config user.name on-call; git config user.email on-call@example.invalid
PROOFBOUND_KEY=$(keyfile on-call) pb record attribution "$oc" --to "$x" --reason "the installer change broke the deploy" --commit
at=$(pb report outcomes --json | jq -r '.attributions[0].name')
pb sync all >/dev/null
step "proofbound report promises"
rpr=$(pb report promises); printf '%s\n' "$rpr" | grep -E "$obligation" || true
want 'NOT KEPT (production)' "the promise is not NOT KEPT (production)" "$rpr"
step "proofbound report agents ${setup:0:12}"
ra=$(pb report agents "$setup"); printf '%s\n' "$ra" | grep -E 'ag-claude' || true
want 'ag-claude (anthropic): closed' "the lane is not closed" "$ra"
want 'in production' "the lane's reason does not name production" "$ra"
step "proofbound report precedents"
rp=$(pb report precedents); printf '%s\n' "$rp" | grep -E 'area-install|NOT LIVE' || true
want 'NOT LIVE' "the precedent is still live" "$rp"
step "proofbound check ${before:0:12}"
set +e; chk=$(pb check "$before"); code=$?; set -e; printf '%s\n' "$chk"
[[ $code == 1 ]] || fail "check exited $code, want 1 (NOT WARRANTED)"
want 'not kept in production:' "check does not block with the production reason" "$chk"
step "(the agent tries to clear it) PROOFBOUND_KEY=ag-claude proofbound record withdrawal $at ..."
set +e; out=$(PROOFBOUND_KEY=$(keyfile ag-claude) pb record withdrawal "$at" --reason "not me" 2>&1); code=$?; set -e
printf '%s\n' "$out"
[[ $code != 0 ]] || fail "the agent withdrew an attribution on its own change"
step "(the reviewer tries to dismiss it) PROOFBOUND_KEY=demo-reviewer proofbound record withdrawal $at ..."
set +e; out=$(PROOFBOUND_KEY=$(keyfile demo-reviewer) pb record withdrawal "$at" --reason "my review was fine" 2>&1); code=$?; set -e
printf '%s\n' "$out"
[[ $code != 0 ]] || fail "the reviewer withdrew an attribution on a change it reviewed"
want 'reviewer of its promises' "the refusal does not say why" "$out"

act "7. on-call withdraws the attribution: everything returns"
step "proofbound record withdrawal $at --reason 'the database was down, not the change' --commit"
PROOFBOUND_KEY=$(keyfile on-call) pb record withdrawal "$at" --reason "the database was down, not the change" --commit
pb sync all >/dev/null
rpr=$(pb report promises); want 'PROVEN, suspect in production' "the promise did not return to suspect" "$rpr"
ra=$(pb report agents "$setup"); want 'ag-claude (anthropic): paused' "the lane did not return to paused" "$ra"
rp=$(pb report precedents); grep -q 'NOT LIVE' <<<"$rp" && { printf '%s\n' "$rp"; fail "the precedent did not revive"; }
set +e; chk=$(pb check "$before"); set -e
want 'Proofbound: WARRANTED' "check did not return to WARRANTED" "$chk"
echo "-- promise: suspect again; lane: paused again; precedent: live again; check: WARRANTED again"

cat <<MSG

== what this shows
- A deploy job (here a stub GitHub deployment_status) records signed outcomes on the default branch;
  a status from someone outside the policy's deployers records nothing.
- A failed deploy made the agent's change a production suspect: its promise read "PROVEN, suspect in
  production" and the agent's lane paused, but nothing was broken and check still passed.
- A person who did not work on the change attributed the failure: the promise read NOT KEPT
  (production), the agent's lane closed, the precedent set from that change died, and check blocked
  with "not kept in production:". Neither the agent nor the change's reviewer could clear it.
- Withdrawing the attribution put every one of those back.
Every key here is a demo key. Workdir: $work (delete it when done).
MSG
echo "DEMO PASSED"

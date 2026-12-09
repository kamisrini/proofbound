#!/usr/bin/env bash
# P11 (docs/plans/p11-production-truth-spec.md §7, CLI-INV-174): map a GitHub `deployment_status`
# event to the flags of `proofbound record outcome`, one flag per line, or print nothing.
#
#   map-deployment-status.sh [event.json] [policy.json]
#     event.json   default $GITHUB_EVENT_PATH
#     policy.json  default .proofbound/outcomes.json (read it from the default branch's checkout)
#
# success becomes deployed; failure and error become deploy_failed; every other state records nothing.
# It records nothing unless BOTH the deployment's creator and the status's creator are listed in the
# policy's `deployers` (r2 H2: anyone with write access can create a deployment status), and it passes
# both as --deployer, so `record outcome` re-checks them against the PERSON's policy, not this checked-out
# file (review M3). A value holding a control character (a newline would inject a flag) records nothing.
# Why it records nothing is printed on stderr; the exit code is 0 either way, so the job ends quietly.
set -euo pipefail; shopt -s inherit_errexit
event=${1:-${GITHUB_EVENT_PATH:?map-deployment-status: no event file}}
policy=${2:-.proofbound/outcomes.json}
command -v jq >/dev/null || { echo "map-deployment-status: jq is required" >&2; exit 1; }
nothing() { echo "map-deployment-status: records nothing: $*" >&2; exit 0; }
[[ -f $policy ]] || nothing "no $policy"
state=$(jq -r '.deployment_status.state // empty' "$event")
case $state in
  success) kind=deployed ;;
  failure|error) kind=deploy_failed ;;
  *) nothing "deployment state '${state:-none}'" ;;
esac
clean() { [[ $1 != *[[:cntrl:]]* ]] || nothing "a field holds a control character"; }
creators=()
for who in "$(jq -r '.deployment.creator.login // empty' "$event")" "$(jq -r '.deployment_status.creator.login // empty' "$event")"; do
  [[ -n $who ]] || nothing "the event names no creator"
  clean "$who"; [[ " ${creators[*]} " == *" $who "* ]] || creators+=("$who")
  jq -e --arg w "$who" '(.deployers // []) | index($w) != null' "$policy" >/dev/null || nothing "'$who' is not in the policy's deployers"
done
sha=$(jq -r '.deployment.sha // empty' "$event")
env=$(jq -r '.deployment.environment // empty' "$event")
id=$(jq -r '.deployment.id // empty | tostring' "$event")
url=$(jq -r '.deployment_status.log_url // .deployment_status.target_url // empty' "$event")
for v in "$env" "$id" "$url"; do clean "$v"; done
[[ $sha =~ ^[0-9a-f]{40}$ ]] || nothing "the deployment names no commit"
[[ -n $env && -n $id ]] || nothing "the deployment names no environment or id"
jq -e --arg e "$env" '(.environments // []) | index($e) != null' "$policy" >/dev/null || nothing "environment '$env' is not in the policy"
printf '%s\n' --kind "$kind" --env "$env" --deployed "$sha" --source github --source-id "$id"
for who in "${creators[@]}"; do printf '%s\n' --deployer "$who"; done
[[ -z $url ]] || printf '%s\n' --source-url "$url"

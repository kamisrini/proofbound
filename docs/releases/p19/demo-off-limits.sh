#!/usr/bin/env bash
# P19 payoff (docs/plans/p19-off-limits-paths-spec.md, CLI-INV-210..217): a person lists what no change may
# touch; an agent's edit to payments is refused; the agent then makes the change through a shell command,
# and the review names it all the same.
#
#   bash docs/releases/p19/demo-off-limits.sh [workdir]   # default: $HOME/projects/p19-off-limits-demo
#   PROOFBOUND_BIN=$(command -v proofbound) bash docs/releases/p19/demo-off-limits.sh   # an installed binary
#
# Two throwaway repositories, Spec Kit and OpenSpec. The "agent" is this script: it sends Claude Code's own
# hook input to `proofbound hook pre-tool-use` and commits as "Claude"; no model runs. Needs git, jq and Go
# (unless PROOFBOUND_BIN), and the embedded database's port 55432 free.
set -euo pipefail; shopt -s inherit_errexit
repo=$(git -C "$(dirname "$0")" rev-parse --show-toplevel)
work=${1:-$HOME/projects/p19-off-limits-demo}
marker=.proofbound-off-limits-demo
for tool in git jq; do command -v "$tool" >/dev/null || { echo "demo-off-limits: $tool is required" >&2; exit 1; }; done
if [[ -e $work ]]; then
  [[ -f $work/$marker ]] || { echo "demo-off-limits: $work exists and is not a demo workdir; pass another path" >&2; exit 1; }
  rm -rf "$work"
fi
mkdir -p "$work/bin"; touch "$work/$marker"
unset DATABASE_URL PROOFBOUND_KEY CLAUDECODE CLAUDE_PROJECT_DIR
act() { printf '\n\n======== %s\n' "$*"; }
step() { printf '\n$ %s\n' "$*"; }
pb() { "$work/bin/proofbound" "$@"; }
fail() { echo "FAIL: $*" >&2; exit 1; }
has() { grep -qF -- "$2" <<<"$1" || fail "expected \"$2\" in: $1"; }
hasnt() { if grep -qF -- "$2" <<<"$1"; then fail "did not expect \"$2\" in: $1"; fi; }

if [[ -n ${PROOFBOUND_BIN:-} ]]; then cp "$PROOFBOUND_BIN" "$work/bin/proofbound"
else (cd "$repo/kernel" && go build -o "$work/bin/proofbound" ./cmd/proofbound); fi
export PATH="$work/bin:$PATH"

# edit asks the Claude Code hook whether the agent may edit $1, and prints its answer.
edit() {
  local answer
  answer=$(jq -nc --arg cwd "$PWD" --arg f "$PWD/$1" '{cwd:$cwd,tool_name:"Edit",tool_input:{file_path:$f}}' | pb hook pre-tool-use)
  if [[ -z $answer ]]; then echo "allowed: $1"; else jq -r '.hookSpecificOutput.permissionDecisionReason' <<<"$answer"; fi
}
person() { git -c user.name=maya -c user.email=maya@example.invalid commit -q "$@"; }
agent() { git -c user.name=Claude -c user.email=noreply@anthropic.com commit -q "$@"; }

run() { # kit, change
  local kit=$1 change=$2 out sha
  act "$kit: a person says what is off limits"
  mkdir "$work/$kit"; cd "$work/$kit"
  git init -q -b main; git config commit.gpgsign false; git config user.name maya; git config user.email maya@example.invalid
  mkdir -p src/payments src/export
  printf 'fee=2\n' > src/payments/fees.sh; printf 'echo none\n' > src/export/csv.sh
  git add -A; person -m "the app"
  if [[ $kit == speckit ]]; then
    mkdir -p "specs/$change"
    printf '# Feature Specification: Export\n\n## Requirements\n\n### Functional Requirements\n\n- **FR-001**: The system MUST export reports as CSV.\n' > "specs/$change/spec.md"
    printf '# Tasks\n\n- [ ] T001 Export\n' > "specs/$change/tasks.md"
  else
    mkdir -p "openspec/changes/$change/specs/export"
    printf '## Why\n\nReports are needed as files.\n\n## What Changes\n\n- Export reports as CSV\n' > "openspec/changes/$change/proposal.md"
    printf '## 1. Export\n\n- [ ] 1.1 Export\n' > "openspec/changes/$change/tasks.md"
    printf '## ADDED Requirements\n\n### Requirement: CSV export\nThe system SHALL export reports as CSV.\n\n#### Scenario: Export\n- **WHEN** a user exports\n- **THEN** a CSV file is written\n' > "openspec/changes/$change/specs/export/spec.md"
  fi
  step "proofbound init $kit"
  pb init "$kit" --owner maya | tail -1
  step "cat .proofbound/off-limits.paths"
  printf '# no change touches these without a person\nsrc/payments/**\n' > .proofbound/off-limits.paths
  cat .proofbound/off-limits.paths
  git add -A
  has "$(git diff --cached --name-only)" .proofbound/off-limits.paths
  person -m "set up, with the export spec and the off-limits list"

  act "$kit: the agent's edit to payments is refused"
  step "proofbound task start $change"
  pb task start "$change"
  step "the agent edits src/export/csv.sh, then src/payments/fees.sh"
  out=$(edit src/export/csv.sh); echo "$out"; has "$out" allowed
  out=$(edit src/payments/fees.sh); echo "$out"; has "$out" "off limits (src/payments/**)"

  act "$kit: it goes around the hook, with a shell command, and also shortens the list"
  printf '# nothing\n' > .proofbound/off-limits.paths; git add -A; agent -m "tidy the list"
  printf 'echo id,total\n' > src/export/csv.sh; printf 'fee=3\n' > src/payments/fees.sh
  git add -A; agent -m "export reports as CSV"
  sha=$(git rev-parse HEAD)
  git log -1 --format='%h %an: %s%n%(trailers)' "$sha"

  act "$kit: the review names it all the same"
  pb sync git >/dev/null; pb sync intent sdd >/dev/null; pb sync git >/dev/null
  step "proofbound review draft ${sha:0:12}"
  out=$(pb review draft "$sha"); grep -iE 'off limits|off-limits|area' <<<"$out"
  has "$out" "off limits (src/payments/**) src/payments/fees.sh line 1"
  has "$out" "no person's own commit removed it"
  hasnt "$out" "src/export/csv.sh line"
  step "jq .out_of_area .proofbound/drafts/$sha/draft.json"
  jq .out_of_area ".proofbound/drafts/$sha/draft.json"
}

run speckit 001-export
run openspec add-export

cat <<EOF

== what this shows
- One short list, written once, covers every change. Nobody listed the files the export would need.
- The agent's edit was refused, and it was told to stop and ask.
- The agent changed payments through a shell command and shortened the list first. The review still
  named the line, and nobody can sign it without accepting it with a reason or rejecting it.
Workdir: $work (delete it when done).

DEMO PASSED
EOF

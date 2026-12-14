#!/usr/bin/env bash
# P14 payoff (docs/plans/p14-quick-task-spec.md §6, CLI-INV-188..193): one person, any git repository,
# no setup. Name a task and the paths it may touch; an agent works; `proofbound task check` lists what
# changed outside those paths before anything is committed.
#
#   bash docs/releases/p14/demo-quick-task.sh [workdir]   # default: $HOME/projects/p14-quick-task-demo
#   PROOFBOUND_BIN=$(command -v proofbound) bash docs/releases/p14/demo-quick-task.sh   # an installed binary
#
# Three repositories, none set up with `proofbound init`, no keys, no database:
#   1. plain: a Quick Task, an "agent" that edits inside and outside its paths (one commit, the rest
#      uncommitted, a rename, an untracked file), the report, --strict, widening, the agent paragraph;
#   2. Spec Kit: the same report during a spec task, its scope read from the change's scope.paths;
#   3. OpenSpec: the same, from an OpenSpec change folder; then a Quick Task in the same repository.
# The "agent" is this script writing files: no model runs. Needs git and Go (unless PROOFBOUND_BIN).
set -euo pipefail; shopt -s inherit_errexit
repo=$(git -C "$(dirname "$0")" rev-parse --show-toplevel)
work=${1:-$HOME/projects/p14-quick-task-demo}
marker=.proofbound-quick-task-demo
command -v git >/dev/null || { echo "demo-quick-task: git is required" >&2; exit 1; }
if [[ -e $work ]]; then
  [[ -f $work/$marker ]] || { echo "demo-quick-task: $work exists and is not a demo workdir; pass another path" >&2; exit 1; }
  rm -rf "$work"
fi
mkdir -p "$work/bin"; touch "$work/$marker"
unset DATABASE_URL PROOFBOUND_KEY
act() { printf '\n\n======== %s\n' "$*"; }
step() { printf '\n$ %s\n' "$*"; }
pb() { "$work/bin/proofbound" "$@"; }
fail() { echo "FAIL: $*" >&2; exit 1; }
has() { grep -qF -- "$2" <<<"$1" || fail "expected \"$2\" in: $1"; }
hasnt() { if grep -qF -- "$2" <<<"$1"; then fail "did not expect \"$2\" in: $1"; fi; }

if [[ -n ${PROOFBOUND_BIN:-} ]]; then cp "$PROOFBOUND_BIN" "$work/bin/proofbound"
else (cd "$repo/kernel" && go build -o "$work/bin/proofbound" ./cmd/proofbound); fi
pb version

# app writes the same small web app into the current directory and commits it.
app() {
  git init -q -b main
  git config user.name demo; git config user.email demo@example.invalid; git config commit.gpgsign false
  mkdir -p src/components src/styles src/utils
  printf 'export function CopyButton() {\n  return null\n}\n' > src/components/CopyButton.tsx
  printf '.button { color: black; }\n' > src/styles/button.css
  printf 'export function formatDate(d: Date) {\n  return d.toISOString()\n}\n' > src/utils/format.ts
  printf '{\n  "strict": true\n}\n' > tsconfig.json
  printf '{\n  "lockfileVersion": 3\n}\n' > package-lock.json
  printf 'node_modules/\n' > .gitignore
  printf 'OLD\n' > NOTES.txt
}

# agent is a coding agent asked for a copy button that also "helpfully" changes other files.
agent() {
  printf 'export function CopyButton({ text }: { text: string }) {\n  if (!navigator.clipboard) { return null }\n  return <button onClick={() => navigator.clipboard.writeText(text)}>Copy</button>\n}\n' > src/components/CopyButton.tsx
  printf '.button { color: black; }\n.button:active { color: gray; }\n' > src/styles/button.css
  git add src/components src/styles; git commit -q -m "copy button"
  printf 'export function formatDate(d: Date) {\n  return d.toLocaleDateString()\n}\n' > src/utils/format.ts
  printf '{\n  "strict": false\n}\n' > tsconfig.json
  printf '{\n  "lockfileVersion": 3,\n  "packages": {"clipboard-polyfill": {}}\n}\n' > package-lock.json
  git mv NOTES.txt src/components/NOTES.txt
  printf 'export const DEBUG = true\n' > src/debug.ts
  mkdir -p node_modules; printf 'ignored\n' > node_modules/x.js
}

act "1. a plain repository: no spec, no init"
mkdir -p "$work/plain"; cd "$work/plain"; app
git add -A; git commit -q -m "app"
before=$(git status --porcelain)
step "proofbound task start \"add copy-to-clipboard button\" --allow 'src/components/**' --allow 'src/styles/button.css'"
out=$(pb task start "add copy-to-clipboard button" --allow 'src/components/**' --allow 'src/styles/button.css'); echo "$out"
has "$out" 'change only src/components/**, src/styles/button.css'
[[ $(git status --porcelain) == "$before" ]] || fail "task start changed git status"
echo "(git status is unchanged: the task lives under .git/)"

step "proofbound task instructions"
out=$(pb task instructions); echo "$out"
has "$out" "Change only these paths: src/components/**, src/styles/button.css."

echo; echo "... the agent works: one commit inside the paths, then uncommitted edits outside them ..."
agent

step "proofbound task check"
dirty=$(git status --porcelain)
out=$(pb task check); echo "$out"
[[ $(git status --porcelain) == "$dirty" ]] || fail "task check changed git status"
has "$out" "OUTSIDE SCOPE: 5 files"
has "$out" "src/utils/format.ts"
has "$out" "+ return d.toLocaleDateString()"
has "$out" 'tsconfig.json'
has "$out" 'src/debug.ts'
has "$out" 'NOTES.txt → src/components/NOTES.txt'
has "$out" 'package-lock.json'
has "$out" "Scope is what you declared. Proofbound cannot know what you meant."
hasnt "$out" "node_modules"
for word in WARRANTED PROVEN ACCEPT NEEDS_WORK VALID HELD; do hasnt "$out" "$word"; done

step "proofbound task check --strict   # for a pre-commit hook or CI"
set +e; pb task check --strict >/dev/null; code=$?; set -e
echo "exit $code"
[[ $code == 3 ]] || fail "--strict exited $code, want 3"

step "proofbound task check --json | head -20"
pb task check --json | head -20
pb task check --json | grep -q '"schema": "proofbound.task-check.v1"' || fail "json schema"

step "proofbound task allow 'src/utils/format.ts'   # widen on purpose; recorded with the time"
pb task allow 'src/utils/format.ts'
out=$(pb task check); has "$out" "OUTSIDE SCOPE: 4 files"; has "$out" "src/utils/format.ts (allowed "
echo "(format.ts is now in scope, and the report says when it was allowed)"

step "proofbound task stop"
pb task stop

# specrepo <kit>: the same app with one change folder and its scope.paths, on a branch off main.
specrepo() {
  local kit=$1 dir
  mkdir -p "$work/$kit"; cd "$work/$kit"; app
  if [[ $kit == speckit ]]; then change=001-copy-button; dir=specs/$change
    mkdir -p "$dir"; printf '# Feature Specification: Copy button\n\n- **FR-001**: The page MUST offer a copy button.\n' > "$dir/spec.md"
  else change=add-copy-button; dir=openspec/changes/$change
    mkdir -p "$dir"; printf '# Add a copy button\n\n## Why\nUsers copy codes by hand.\n' > "$dir/proposal.md"
  fi
  printf 'src/components/\nsrc/styles/button.css\n' > "$dir/scope.paths"
  git add -A; git commit -q -m "app and the $change spec"
  git switch -q -c "$change"
}

act "2. a Spec Kit repository: a spec task, its scope from scope.paths, then a Quick Task"
specrepo speckit
step "proofbound task start $change"; pb task start "$change"
agent
step "proofbound task check --base main"
out=$(pb task check --base main); echo "$out"
has "$out" "task  sdd:$change"
has "$out" "OUTSIDE SCOPE: 5 files"
has "$out" "src/utils/format.ts"
pb task stop
step "proofbound task start \"one quick fix\" --allow 'src/utils/**'   # a Quick Task in the same repository"
pb task start "one quick fix" --allow 'src/utils/**'
out=$(pb task check); echo "$out"
has "$out" 'task  "one quick fix"'
has "$out" "OUTSIDE SCOPE: 4 files"
pb task stop

act "3. an OpenSpec repository: the same, then a Quick Task in it"
specrepo openspec
step "proofbound task start $change"; pb task start "$change"
agent
step "proofbound task check --base main"
out=$(pb task check --base main); echo "$out"
has "$out" "task  sdd:$change"
has "$out" "OUTSIDE SCOPE: 5 files"
pb task stop
step "proofbound task start \"try it without the spec\" --observe"
pb task start "try it without the spec" --observe
out=$(pb task check); echo "$out"
has "$out" "observe: nothing is outside scope"
has "$out" "OUTSIDE SCOPE: 0 files"
pb task stop

cat <<MSG

== what this shows
- With no setup at all, one person named a task and the paths it may touch. Nothing appeared in
  git status: the task lives under .git/.
- The agent committed the work it was asked for and then changed four other files without
  committing. task check named every one, with the changed lines, before anything was committed:
  an edit, a config change, a new file and a moved file. The dependency lock file was listed on its
  own and the ignored folder was not.
- --strict exits 3 when anything is outside scope, so a pre-commit hook or CI step can stop there.
- Widening the scope is a recorded act, not a silent one.
- In Spec Kit and OpenSpec repositories, the same report reads the change's own scope.paths, and a
  Quick Task works there too.
None of this is a review or a warranty: it reads git and the working tree, and trusts no agent.
Workdir: $work (delete it when done).
MSG
echo "DEMO PASSED"

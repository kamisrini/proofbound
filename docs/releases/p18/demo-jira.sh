#!/usr/bin/env bash
# P18 payoff (docs/plans/p18-jira-promises-spec.md, CLI-INV-218..232): a Jira story becomes promises a person
# agreed to, then code, a signed review and a warranty that verifies in a fresh clone. Then the ticket is
# edited in Jira: the promises and the warranty stay as agreed, and `ticket diff` says what changed.
#
#   bash docs/releases/p18/demo-jira.sh [--ask] [workdir]   # default: $HOME/projects/p18-jira-demo
#
# --ask: you answer the questions yourself, for the Spec Kit half. Without it, the script types them.
# Two throwaway repositories, Spec Kit and OpenSpec. Jira is a fake one on this computer (fakejira/main.go), and
# the "AI model" is a small script with a fixed answer: nothing leaves the computer and nothing costs money.
# Needs git, jq, python3 and Go, Linux or WSL (it points the program at the fake site's certificate with
# SSL_CERT_FILE, which macOS ignores), and the embedded database's port 55432 free.
set -euo pipefail; shopt -s inherit_errexit
here=$(cd "$(dirname "$0")" && pwd)
repo=$(git -C "$here" rev-parse --show-toplevel)
ask=; if [[ ${1:-} == --ask ]]; then ask=1; shift; fi
work=${1:-$HOME/projects/p18-jira-demo}
marker=.proofbound-jira-demo
[[ $(uname -s) == Linux ]] || { echo "demo-jira: this demo needs Linux or WSL" >&2; exit 1; }
for tool in git jq python3 go; do command -v "$tool" >/dev/null || { echo "demo-jira: $tool is required" >&2; exit 1; }; done
if [[ -e $work ]]; then
  [[ -f $work/$marker ]] || { echo "demo-jira: $work exists and is not a demo workdir; pass another path" >&2; exit 1; }
  rm -rf "$work"
fi
mkdir -p "$work/bin"; touch "$work/$marker"
unset DATABASE_URL PROOFBOUND_KEY CLAUDECODE CLAUDE_PROJECT_DIR NO_PROXY no_proxy
act() { printf '\n\n======== %s\n' "$*"; }
step() { printf '\n$ %s\n' "$*"; }
fail() { echo "FAIL: $*" >&2; exit 1; }
has() { grep -qF -- "$2" <<<"$1" || fail "expected \"$2\" in: $1"; }
hasnt() { if grep -qF -- "$2" <<<"$1"; then fail "did not expect \"$2\" in: $1"; fi; }

(cd "$repo/kernel" && go build -o "$work/bin/proofbound" ./cmd/proofbound) &
build=$!
go build -o "$work/bin/fakejira" "$here/fakejira/main.go"
wait "$build"

cat > "$work/bin/demo-model" <<'EOF'
#!/bin/sh
# Plays the AI model: keeps what it was sent, and gives one fixed answer.
cat > "$DEMO_SENT"
cat <<'JSON'
{"suggestions":[
 {"comment":"501","quote":"a retry must never charge twice","promise":"Paying again after a failed try charges the card once","kind":"new"},
 {"comment":"502","quote":"an empty cart has no total at all","promise":"An empty cart shows no total","kind":"changes","criterion":"c2"}],
 "questions":[]}
JSON
EOF
chmod +x "$work/bin/demo-model"
export PATH="$work/bin:$PATH" DEMO_SENT="$work/sent-to-the-model.txt"

tickets() {
  cat > "$work/tickets.json" <<'EOF'
{
 "SHOP-100": {"type": "Epic", "level": 1, "summary": "Checkout", "reporter": "Priya", "criteria": ["Customers see what they pay", "Receipts arrive by e-mail"]},
 "SHOP-123": {"type": "Story", "level": 0, "parent": "SHOP-100", "summary": "Cart total", "reporter": "Priya",
  "criteria": ["The cart shows the total with tax", "An empty cart shows zero"],
  "comments": [
   {"id": "501", "by": "Priya", "text": "Talked to finance: a retry must never charge twice. Please make sure."},
   {"id": "502", "by": "Tom", "text": "Design decided that an empty cart has no total at all."},
   {"id": "503", "by": "Tom", "text": "First version is on my branch."}]},
 "SHOP-124": {"type": "Story", "level": 0, "parent": "SHOP-100", "summary": "Receipts", "reporter": "Priya", "criteria": ["A receipt is sent"]}
}
EOF
}
tickets
"$work/bin/fakejira" "$work/tickets.json" "$work/fake-site.pem" "$work/proxy" & fake=$!
trap 'kill "$fake" 2>/dev/null || true' EXIT
for _ in $(seq 50); do [[ -s $work/proxy ]] && break; sleep 0.1; done

# pb runs the real program. Only the standard proxy and certificate settings point it at the fake site.
pb() {
  HTTPS_PROXY=$(<"$work/proxy") SSL_CERT_FILE=$work/fake-site.pem \
  PROOFBOUND_JIRA_SITE=demo-shop.atlassian.net PROOFBOUND_JIRA_EMAIL=maya@example.invalid PROOFBOUND_JIRA_TOKEN=demo-token \
    "$work/bin/proofbound" "$@"
}
export -f pb; export work
# types <answers> -- <proofbound arguments>
types() {
  local answers=()
  while [[ $1 != -- ]]; do answers+=("$1"); shift; done; shift
  step "proofbound $*"
  if [[ -n $ask && $kit == speckit ]]; then pb "$@"; else python3 "$here/typist.py" "${answers[@]}" -- bash -c 'pb "$@"' _ "$@"; fi
}
person() { git -c user.name=maya -c user.email=maya@example.invalid commit -q "$@"; }
agent() { git -c user.name=Claude -c user.email=noreply@anthropic.com commit -q "$@"; }

run() {
  kit=$1; local out sha base draft
  tickets
  act "$kit: a person sets the project up for Jira"
  mkdir "$work/$kit"; cd "$work/$kit"
  git init -q -b main; git config commit.gpgsign false; git config user.name maya; git config user.email maya@example.invalid
  printf '#!/bin/sh\necho "no total yet"\n' > total.sh; git add -A; person -m "the app"
  [[ $kit == speckit ]] || pb init openspec --owner maya >/dev/null
  step "proofbound init jira --site demo-shop.atlassian.net"
  pb init jira --site demo-shop.atlassian.net | tail -1
  printf '{"enabled":true,"command":["demo-model"]}\n' > .proofbound/agent-review.json
  export XDG_CONFIG_HOME="$work/$kit-maya"; pb keys init --name maya >/dev/null
  PROOFBOUND_KEY="$work/$kit-rosa" pb keys init --name rosa >/dev/null
  git add -A; person -m "set up Proofbound with Jira"

  act "$kit: the story becomes promises; AI suggests two from the comments, a person decides"
  types y y u n -- ticket import SHOP-123
  has "$(cat "$DEMO_SENT")" "a retry must never charge twice"
  hasnt "$(cat "$DEMO_SENT")" Priya
  hasnt "$(cat "$DEMO_SENT")" demo-token
  types none y -- ticket confirm SHOP-123
  out=$(git status --porcelain -uall); hasnt "$out" drafts; has "$out" .proofbound/tickets/shop-123.json
  git add -A; person -m "Promises from SHOP-123"
  base=$(git rev-parse HEAD)
  [[ $kit == speckit ]] && spec=specs/shop-123/spec.md || spec=openspec/changes/shop-123/specs/shop-123/spec.md
  step "cat $spec"; cat "$spec"

  act "$kit: the agent writes the code; the claim is added for it"
  step "proofbound task start shop-123"; pb task start shop-123
  printf '#!/bin/sh\n[ "$1" = empty ] || echo "total with tax: 12.10"\n' > total.sh
  git add -A; agent -m "show the cart total"
  sha=$(git rev-parse HEAD); git log -1 --format='%h %an: %s%n%(trailers)'

  act "$kit: rosa, who did not write it, reviews each promise and signs"
  pb sync all >/dev/null
  pb review draft "$sha" >/dev/null
  draft=.proofbound/drafts/$sha/draft.json
  jq '.declared_reviewer = "rosa" | .reviews[].obligations[].outcome = "VERIFIABLE" | .verdicts[].obligations[].outcome = "SATISFIED"' "$draft" > "$work/d.json" && cp "$work/d.json" "$draft"
  PROOFBOUND_KEY="$work/$kit-rosa" pb review seal "$draft" >/dev/null
  git add -A; person -m "review of ${sha:0:12}"; pb sync all >/dev/null
  step "proofbound check $base"; out=$(pb check "$base"); echo "$out"; has "$out" "WARRANTED (1 of 1"; hasnt "$out" "NOT WARRANTED"; hasnt "$out" "Warning"
  pb warranty export "$sha" -o "$work/$kit-warranty.json" >/dev/null
  git clone -q "$work/$kit" "$work/$kit-clone"
  step "proofbound warranty verify $kit-warranty.json --repo $kit-clone   # a fresh clone, no Jira, no database"
  out=$(cd "$work" && pb warranty verify "$kit-warranty.json" --repo "$kit-clone"); echo "$out"; has "$out" "VALID"; hasnt "$out" "INVALID"

  act "$kit: weeks later, someone edits the ticket"
  jq '.["SHOP-123"].criteria[0] = "The cart shows the total without tax" | .["SHOP-123"].comments += [{"id":"504","by":"Tom","text":"Changed it."}]' "$work/tickets.json" > "$work/t.json" && cp "$work/t.json" "$work/tickets.json"
  step "proofbound ticket diff SHOP-123"; out=$(pb ticket diff SHOP-123); echo "$out"
  has "$out" "CRITERIA CHANGED IN JIRA"; has "$out" "1 new"
  step "proofbound check $base   # what was agreed has not moved"; out=$(pb check "$base" | head -1); echo "$out"; has "$out" "WARRANTED (1 of 1"; hasnt "$out" "NOT WARRANTED"

  act "$kit: the epic has goals of its own"
  pb ticket cover SHOP-100 1 shop-123/1 >/dev/null
  step "proofbound ticket report SHOP-100"; out=$(pb ticket report SHOP-100); echo "$out"
  has "$out" "covered by shop-123/"; has "$out" "in no promise"; has "$out" "never imported"
}

run speckit
run openspec

cat <<EOF


== what this shows
- The story's criteria became promises in their own words. Nobody retyped them as a spec.
- Two things agreed only in comments became promises too, because a person said yes to each.
- Editing the ticket later changed neither the promises nor the warranty, and did not go unnoticed.
- Rosa's answers are the script's: this toy code was not really checked. In real use a person decides.
- The epic still has a goal that no story promises.
Workdir: $work (delete it when done).

DEMO PASSED
EOF

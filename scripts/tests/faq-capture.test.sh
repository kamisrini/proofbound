#!/usr/bin/env bash
# Self-test for .claude/hooks/faq-capture.sh (Law 3): a question gets the FAQ reminder (positive
# control), a statement and a question only inside pasted text get nothing (neutral controls), and the
# hook is registered for UserPromptSubmit.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
hook=.claude/hooks/faq-capture.sh
run() { jq -n --arg p "$1" '{prompt: $p}' | "$hook"; }

out=$(run "does the reviewer review every promise again after new commits?")
grep -q 'docs/faq.md' <<<"$out" || { echo 'FAIL: a question got no FAQ reminder' >&2; exit 1; }
jq -e '.hookSpecificOutput.hookEventName == "UserPromptSubmit"' <<<"$out" >/dev/null || { echo 'FAIL: not a UserPromptSubmit answer' >&2; exit 1; }
out=$(run "Why are some answers Kept and others Verifiable")
grep -q 'docs/faq.md' <<<"$out" || { echo 'FAIL: a question without "?" got no reminder' >&2; exit 1; }

out=$(run "fix")
[[ -z $out ]] || { echo 'FAIL: a statement got a reminder' >&2; exit 1; }
out=$(run $'<pasted_content id="x">\nerror: what happened?\n</pasted_content id="x">')
[[ -z $out ]] || { echo 'FAIL: a "?" inside pasted text got a reminder' >&2; exit 1; }
out=$(run $'<pasted_content id="x">\nlog line\n</pasted_content id="x">\nwhat does this mean?')
grep -q 'docs/faq.md' <<<"$out" || { echo 'FAIL: the owner'"'"'s question after a paste got no reminder' >&2; exit 1; }

jq -e '.hooks.UserPromptSubmit[].hooks[] | select(.command == ".claude/hooks/faq-capture.sh")' .claude/settings.json >/dev/null \
  || { echo 'FAIL: faq-capture is not registered for UserPromptSubmit' >&2; exit 1; }
echo 'faq-capture: PASS'

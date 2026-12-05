#!/usr/bin/env bash
# UserPromptSubmit hook: when the owner's message asks a question, remind the session that a product
# question's answer also goes into docs/faq.md (CLAUDE.md, "One home per datum": FAQ). It never blocks
# a prompt and never answers anything itself; it only adds that reminder to the session's context.
# Pasted text (<pasted_content …>…</pasted_content …>) is ignored: a '?' in a pasted log is not the
# owner's question.
set -uo pipefail
command -v jq >/dev/null 2>&1 || exit 0
prompt=$(jq -r '.prompt // empty' 2>/dev/null) || exit 0
own=$(printf '%s' "$prompt" | perl -0pe 's/<pasted_content\b[^>]*>.*?<\/pasted_content\b[^>]*>//gs' 2>/dev/null) || own=$prompt
own=$(printf '%s' "$own" | tr '\n' ' ')
asks=0
[[ $own == *\?* ]] && asks=1
shopt -s nocasematch
[[ $own =~ ^[[:space:]]*(why|how|what|which|where|when|who|can|could|does|do|is|are|should|will)[[:space:]] ]] && asks=1
shopt -u nocasematch
(( asks )) || exit 0
jq -n '{hookSpecificOutput: {hookEventName: "UserPromptSubmit", additionalContext:
  "faq-capture: this message asks a question. If it is about how Proofbound works (not this machine, this session, or a one-off setup step), then after answering add it to docs/faq.md: written for any Proofbound user (no project names, nothing commercial), checked against the code, linking detail rather than copying it; update the FAQ row in docs/README.md, run scripts/link-lint.sh, and commit. Skip it if docs/faq.md already answers it."}}'

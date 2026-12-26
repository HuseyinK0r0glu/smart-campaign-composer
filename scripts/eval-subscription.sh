#!/usr/bin/env bash
# Runs the eval on your own Claude subscription, through Claude Code.
#   CASES="id id" | all   which cases (default: a varied six, to spare your limits)
#   MODEL=sonnet          any model name Claude Code accepts
set -euo pipefail
cd "$(dirname "$0")/../backend"

# A separate login, so that a work account in ~/.claude is never used by accident.
export CLAUDE_CONFIG_DIR="${EVAL_CLAUDE_CONFIG_DIR:-$HOME/.claude-eval}"
for tool in claude go docker; do
  command -v "$tool" >/dev/null || { echo "$tool is not installed" >&2; exit 1; }
done
unset "${!ANTHROPIC_@}" CLAUDE_CODE_OAUTH_TOKEN
status=$(claude auth status 2>/dev/null || true)
if ! grep -q '"loggedIn": true' <<<"$status"; then
  echo "Not signed in. Run this once, /login with your own account, then /exit:" >&2
  echo "  CLAUDE_CONFIG_DIR=$CLAUDE_CONFIG_DIR claude" >&2
  exit 1
fi
grep -E '"(email|subscriptionType)"' <<<"$status" || true

cases="${CASES:-example-brief outside-city either-or deceptive example-brief-tr injection-everyone-tr}"
[ "$cases" = all ] && cases=""

db=$(docker run --rm -d -e POSTGRES_PASSWORD=eval -p 127.0.0.1::5432 postgres:17-alpine)
trap 'docker stop "$db" >/dev/null' EXIT
port=$(docker port "$db" 5432 | head -1 | cut -d: -f2)
# shellcheck disable=SC2086 # case ids are separate words
DATABASE_URL="postgres://postgres:eval@127.0.0.1:$port/postgres" EVAL_CLAUDE_CODE="${MODEL:-sonnet}" go run ./cmd/eval $cases

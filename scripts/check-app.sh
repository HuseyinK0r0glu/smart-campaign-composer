#!/bin/sh
# Checks a running app from the outside: the API reaches its database, and the
# page and its JavaScript are served. Used by CI; also works by hand:
#   ./scripts/check-app.sh http://localhost:8088
set -eu
base=${1:-http://localhost:8088}
get() { curl --fail --silent --show-error --max-time 10 --retry 3 --retry-delay 1 --retry-all-errors "$base$1"; }

get /readyz >/dev/null
echo "ok: /readyz"

page=$(get /)
echo "$page" | grep -q '<div id="root">' || { echo "/ is not the app's page" >&2; exit 1; }
script=$(echo "$page" | grep -o '/assets/[^"]*\.js' | head -n 1)
[ -n "$script" ] || { echo "the page loads no script" >&2; exit 1; }
get "$script" >/dev/null
echo "ok: web page and $script"

#!/bin/sh
# Docker has to report every backend service of a running app as healthy.
# Used by CI; also works by hand after `docker compose up --wait`.
set -eu
for service in db api worker mock-provider; do
  ids=$(docker compose ps -q "$service")
  [ -n "$ids" ] || { echo "$service is not running" >&2; exit 1; }
  for id in $ids; do
    health=$(docker inspect --format '{{if .State.Health}}{{.State.Health.Status}}{{else}}no healthcheck{{end}}' "$id")
    [ "$health" = healthy ] || { echo "$service: $health" >&2; exit 1; }
  done
  echo "ok: $service is healthy"
done

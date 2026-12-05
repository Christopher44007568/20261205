#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ADDR="${MIGRATION_ADDR:-127.0.0.1:18023}"
URL="http://${ADDR}"

cd "$ROOT"
go run . -addr "$ADDR" >/tmp/legacy-migration-smoke.log 2>&1 &
PID=$!
trap 'kill "$PID" 2>/dev/null || true' EXIT

for _ in $(seq 1 40); do
  if curl -fsS "$URL/api/health" >/dev/null 2>&1; then
    break
  fi
  sleep 0.2
done

curl -fsS "$URL/api/health" >/dev/null
MIGRATION_URL="$URL" node test/ui-smoke.mjs

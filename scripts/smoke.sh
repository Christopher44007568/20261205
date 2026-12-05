#!/usr/bin/env bash
# End-to-end smoke for the user-language preference inheritor.
# Builds the Go server, waits for health, runs the dependency-free API contract
# smoke, and runs the Playwright UI smoke when a playwright install is visible.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ADDR="${INHERIT_ADDR:-127.0.0.1:18016}"
URL="http://${ADDR}"
BIN="$(mktemp -d)/lang-inherit-server"
LOG="/tmp/lang-inherit-smoke.log"

cd "$ROOT"
echo "[smoke] building Go server..."
go build -o "$BIN" .

echo "[smoke] starting server on $URL (data=$ROOT/data)"
"$BIN" -addr "$ADDR" -data-dir "$ROOT/data" >"$LOG" 2>&1 &
PID=$!
trap 'kill "$PID" 2>/dev/null || true; wait "$PID" 2>/dev/null || true' EXIT

for _ in $(seq 1 50); do
  if curl -fsS "$URL/api/health" >/dev/null 2>&1; then
    break
  fi
  if ! kill -0 "$PID" 2>/dev/null; then
    echo "[smoke] server exited early; log:"
    cat "$LOG"
    exit 1
  fi
  sleep 0.2
done
curl -fsS "$URL/api/health" >/dev/null
echo "[smoke] server healthy"

echo "[smoke] running API contract smoke..."
BASE_URL="$URL" node test/api-smoke.mjs

if [ "${SKIP_UI:-0}" != "1" ] && node -e "import('playwright').then(()=>process.exit(0)).catch(()=>process.exit(1))" 2>/dev/null; then
  echo "[smoke] playwright available; running real-browser UI smoke..."
  BASE_URL="$URL" node test/ui-playwright.mjs
else
  echo "[smoke] skipping Playwright UI smoke (set up playwright or run: node test/ui-playwright.mjs)"
fi

echo "[smoke] ALL SMOKE CHECKS PASSED"

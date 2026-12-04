#!/usr/bin/env bash
# Runs the full verification suite: Go tests, bidi unit tests and browser E2E.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

PORT="${EDITOR_PORT:-39117}"
ADDR=":${PORT}"
CHROME_BIN="${CHROME_BIN:-/home/hj/.cache/ms-playwright/chromium-1255/chrome-linux64/chrome}"

echo "==> go test"
go test ./...
go vet ./...

echo "==> node bidi unit tests"
node --test test/*.test.js

echo "==> building and starting server on ${ADDR}"
go build -o /tmp/bidi-editor-e2e ./cmd/bidi-editor
/tmp/bidi-editor-e2e -addr "$ADDR" -static "$ROOT/web" > /tmp/bidi-editor-e2e.log 2>&1 &
SERVER_PID=$!
trap 'kill "${SERVER_PID}" 2>/dev/null || true' EXIT

for _ in $(seq 1 30); do
  if curl -fsS "http://127.0.0.1:${PORT}/api/health" >/dev/null 2>&1; then
    break
  fi
  sleep 0.2
done

echo "==> browser end-to-end tests"
CHROME_BIN="$CHROME_BIN" EDITOR_URL="http://127.0.0.1:${PORT}" \
  node --test test/e2e/editor.e2e.js

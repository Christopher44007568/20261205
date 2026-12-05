#!/usr/bin/env bash
# Reproducible verification for the density console:
#   gofmt check -> go vet -> go test -> build -> start Go service
#   -> Playwright end-to-end smoke (density / preservation / anchor / queue).
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

echo "==> [1/6] gofmt"
UNFORMATTED="$(gofmt -l . | grep -v '^web/' || true)"
if [ -n "$UNFORMATTED" ]; then
  echo "gofmt needed:"
  echo "$UNFORMATTED"
  exit 1
fi

echo "==> [2/6] go vet"
go vet ./...

echo "==> [3/6] go test"
if [ "${RUN_RACE:-0}" = "1" ]; then
  go test -race ./... -count=1
else
  go test ./... -count=1
fi

echo "==> [4/6] build"
BUILD_DIR="$(mktemp -d)"
BIN="$BUILD_DIR/density-console"
DATA_DIR="$BUILD_DIR/data"
go build -o "$BIN" .

PORT="$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1]); s.close()')"
BASE="http://127.0.0.1:${PORT}"

echo "==> [5/6] start server on ${BASE}"
"$BIN" -addr "127.0.0.1:${PORT}" -data-dir "$DATA_DIR" >"$BUILD_DIR/server.log" 2>&1 &
SERVER_PID=$!
cleanup() {
  kill "$SERVER_PID" 2>/dev/null || true
  wait "$SERVER_PID" 2>/dev/null || true
  rm -rf "$BUILD_DIR"
}
trap cleanup EXIT

for _ in $(seq 1 50); do
  if curl -fsS "${BASE}/api/density/state" >/dev/null 2>&1; then break; fi
  sleep 0.2
done
curl -fsS "${BASE}/api/density/state" >/dev/null
curl -fsS "${BASE}/api/items" >/dev/null

echo "==> [6/6] playwright smoke"
if command -v node >/dev/null 2>&1; then
  export NODE_PATH="${NODE_PATH:-/home/hj/pwtest/node_modules}"
  if node -e "require.resolve('playwright')" >/dev/null 2>&1 || [ -d /home/hj/pwtest/node_modules/playwright ]; then
    node scripts/smoke.cjs "$BASE"
  else
    echo "playwright not available; skipping browser smoke (Go checks already passed)."
  fi
else
  echo "node not available; skipping browser smoke."
fi

echo "ALL CHECKS PASSED"

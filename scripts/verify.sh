#!/usr/bin/env bash
# verify.sh — 一键全量校验：格式/vet/单测/构建/API 冒烟/浏览器 E2E。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

echo "==> gofmt check"
UNFORMATTED="$(gofmt -l cmd internal web)"
if [ -n "$UNFORMATTED" ]; then
  echo "gofmt needed: $UNFORMATTED"
  exit 1
fi

echo "==> go vet"
go vet ./...

echo "==> go test"
go test ./...

echo "==> go build"
mkdir -p bin
go build -o bin/server ./cmd/server

pick_port() {
  python3 -c "import socket;s=socket.socket();s.bind(('127.0.0.1',0));print(s.getsockname()[1]);s.close()"
}

echo "==> API smoke (fresh server)"
SMOKE_PORT="$(pick_port)"
./bin/server -addr "127.0.0.1:${SMOKE_PORT}" >/tmp/uid5-smoke-server.log 2>&1 &
SMOKE_PID=$!
trap 'kill "${SMOKE_PID}" 2>/dev/null || true' EXIT
for _ in $(seq 1 40); do
  if curl -sf "http://127.0.0.1:${SMOKE_PORT}/api/health" >/dev/null 2>&1; then break; fi
  sleep 0.25
done
BASE_URL="http://127.0.0.1:${SMOKE_PORT}" node scripts/smoke-api.mjs
kill "${SMOKE_PID}" 2>/dev/null || true
wait "${SMOKE_PID}" 2>/dev/null || true
trap - EXIT

echo "==> Playwright E2E (e2e script starts its own fresh server)"
node scripts/e2e.mjs

echo "==> ALL VERIFICATION PASSED"

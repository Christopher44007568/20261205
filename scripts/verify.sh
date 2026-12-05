#!/usr/bin/env bash
# 可重复验证入口：Go 静态检查 + Go 测试 + 适配器核心 Node 测试 +
# 构建控制器二进制 + 启动服务 + Python 端到端冒烟。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

echo "==> [1/5] go vet"
go vet ./...

echo "==> [2/5] go test ./..."
go test ./... -count=1

echo "==> [3/5] node adapter tests (core + DOM wiring)"
node --test scripts/verify-adapter.mjs scripts/verify-page-dom.mjs

echo "==> [4/5] build orientation-controller"
BUILD_DIR="$(mktemp -d)"
BIN="$BUILD_DIR/orientation-controller"
DATA_DIR="$BUILD_DIR/data"
go build -o "$BIN" ./cmd/orientation-controller

PORT="$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1]); s.close()')"
ADDR="127.0.0.1:${PORT}"

echo "==> [5/5] start server on ${ADDR} and run smoke"
"$BIN" -addr "$ADDR" -data-dir "$DATA_DIR" >"$BUILD_DIR/server.log" 2>&1 &
SERVER_PID=$!
cleanup() {
  kill "$SERVER_PID" 2>/dev/null || true
  wait "$SERVER_PID" 2>/dev/null || true
  if [ "${VERIFY_KEEP_LOGS:-0}" = "1" ]; then
    echo "server log kept at: $BUILD_DIR/server.log"
  else
    rm -rf "$BUILD_DIR"
  fi
}
trap cleanup EXIT

for _ in $(seq 1 50); do
  if curl -fsS "http://${ADDR}/api/health" >/dev/null 2>&1; then
    break
  fi
  if ! kill -0 "$SERVER_PID" 2>/dev/null; then
    echo "server exited early; log:" >&2
    cat "$BUILD_DIR/server.log" >&2 || true
    exit 1
  fi
  sleep 0.2
done

python3 scripts/smoke_api.py "http://${ADDR}"

echo
echo "VERIFY OK: all Go tests, Node adapter tests and HTTP smoke checks passed."

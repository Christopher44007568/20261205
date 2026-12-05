#!/usr/bin/env bash
# End-to-end smoke for the dynamic language pack loader.
# Builds the Go mock server into .tmp/, starts it on a free port, checks the
# versioned HTTP contract with curl, and runs scripts/integration-check.mjs
# which drives the real browser Loader against the server.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

mkdir -p .tmp/tmp
export GOTMPDIR="$ROOT/.tmp/tmp"
# /tmp can be a small shared tmpfs; keep Go temporary build files on the
# workspace filesystem. GOCACHE defaults to the user cache when unset.

PORT="$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1]); s.close()')"
BASE_URL="http://127.0.0.1:${PORT}"
BIN="$ROOT/.tmp/langpack-server"
LOG="$ROOT/.tmp/server.log"

echo "==> building Go mock server"
go build -o "$BIN" .

echo "==> starting server on $BASE_URL"
"$BIN" -addr "127.0.0.1:${PORT}" >"$LOG" 2>&1 &
SRV_PID=$!

cleanup() {
  if kill -0 "$SRV_PID" 2>/dev/null; then
    kill "$SRV_PID" 2>/dev/null || true
    wait "$SRV_PID" 2>/dev/null || true
  fi
}
trap cleanup EXIT

for i in $(seq 1 50); do
  if curl -fsS "$BASE_URL/api/manifest" -o /dev/null 2>/dev/null; then
    break
  fi
  sleep 0.2
  if ! kill -0 "$SRV_PID" 2>/dev/null; then
    echo "server exited early; log:" >&2
    cat "$LOG" >&2 || true
    exit 1
  fi
done

echo "==> curl: manifest response marks version"
MANIFEST_HEADERS="$(curl -sS -D - -o "$ROOT/.tmp/manifest.json" "$BASE_URL/api/manifest")"
echo "$MANIFEST_HEADERS" | grep -qi '^x-langpack-version: 2026.12.05-v2'
jq -e '.version == "2026.12.05-v2" and (.modules | length == 6)' "$ROOT/.tmp/manifest.json" >/dev/null

echo "==> curl: module response marks the same pinned version"
curl -sS -D "$ROOT/.tmp/mod.headers" -o "$ROOT/.tmp/mod.json" \
  "$BASE_URL/langpack/2026.12.05-v2/zh-CN/editor.json"
grep -qi '^x-langpack-version: 2026.12.05-v2' "$ROOT/.tmp/mod.headers"
jq -e '.manifestVersion == "2026.12.05-v2" and .strings["editor.save"] == "保存文稿到云端"' "$ROOT/.tmp/mod.json" >/dev/null

echo "==> curl: missing module error names the concrete resource"
curl -sS -o "$ROOT/.tmp/missing.json" -w '%{http_code}' \
  "$BASE_URL/langpack/2026.12.05-v2/zh-CN/ghost.json" > "$ROOT/.tmp/missing.code"
test "$(cat "$ROOT/.tmp/missing.code")" = "404"
jq -e '.ok == false and .error.code == "MODULE_NOT_FOUND"
  and .error.resource == "langpack/2026.12.05-v2/zh-CN/ghost.json"' "$ROOT/.tmp/missing.json" >/dev/null

echo "==> curl: workbench static assets are served"
curl -fsS "$BASE_URL/" | grep -q 'data-i18n="common.appName"'
curl -fsS -o /dev/null "$BASE_URL/js/app.js"
curl -fsS -o /dev/null "$BASE_URL/js/langpack.js"
curl -fsS -o /dev/null "$BASE_URL/styles.css"

echo "==> node integration: loader <-> Go server full flow"
BASE_URL="$BASE_URL" node scripts/integration-check.mjs

echo "==> smoke OK"

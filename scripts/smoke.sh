#!/usr/bin/env bash
# End-to-end smoke for the pseudo-localization preview Go service.
# Builds the server, exercises versioned API + commit conflict flow + static
# hosting with curl/jq, then shuts the server down.
#
# Usage: bash scripts/smoke.sh
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PORT="${PORT:-19002}"
BASE="http://127.0.0.1:${PORT}"
BIN="${TMPDIR:-/tmp}/pseudoloc-smoke-$$"

cd "$ROOT"
go build -o "$BIN" ./cmd/server

"$BIN" -addr "127.0.0.1:${PORT}" >"/tmp/pseudoloc-smoke-${PORT}.log" 2>&1 &
SERVER_PID=$!
trap 'kill "${SERVER_PID}" 2>/dev/null || true' EXIT

for _ in $(seq 1 40); do
  curl -sf "${BASE}/api/health" >/dev/null && break
  sleep 0.25
done
curl -sf "${BASE}/api/health" >/dev/null || { echo "server did not start"; cat "/tmp/pseudoloc-smoke-${PORT}.log"; exit 1; }

echo "== version envelope + headers =="
curl -sD - -o /tmp/pl-version.json "${BASE}/api/version" | grep -i "X-PseudoLoc-Version: 1.0.0" >/dev/null
curl -sD - -o /dev/null "${BASE}/api/version" | grep -i "X-PseudoLoc-Data-Version: 0" >/dev/null
jq -e '.ok and .service=="pseudoloc-preview" and .version=="1.0.0" and .data.serverVersion=="1.0.0"' /tmp/pl-version.json >/dev/null

echo "== catalog seed =="
curl -s "${BASE}/api/catalog" | jq -e '.data.entries | length == 34' >/dev/null

echo "== server pseudo preview matches JS golden =="
curl -s -X POST "${BASE}/api/pseudo/preview" -H 'Content-Type: application/json' \
  --data '{"ratio":2,"items":[{"id":"save","source":"保存（Ctrl+S）"}]}' \
  | jq -e '.data.results[0].text == "保起存为（长Ctrl+S）么" and .data.results[0].protectedValues[0] == "Ctrl+S"' >/dev/null

echo "== explicit commit creates version 1 =="
curl -s -X POST "${BASE}/api/commits" -H 'Content-Type: application/json' \
  --data '{"baseDataVersion":0,"note":"smoke","ratio":2,"pseudoEnabled":true,
           "records":[{"id":"stg_1","source":"导入旧数据 {name}","origin":"import"}]}' \
  | jq -e '.ok and .dataVersion==1 and .data.commit.version==1 and .data.commit.records[0].committed==true' >/dev/null

echo "== stale base version -> 409 version_conflict =="
curl -s -o /tmp/pl-conflict.json -w '%{http_code}' -X POST "${BASE}/api/commits" \
  -H 'Content-Type: application/json' \
  --data '{"baseDataVersion":0,"records":[{"id":"stg_2","source":"stale"}]}' \
  | grep -q 409
jq -e '.error.code=="version_conflict" and .error.details.currentDataVersion==1' /tmp/pl-conflict.json >/dev/null

echo "== correct base -> version 2 and history =="
curl -s -X POST "${BASE}/api/commits" -H 'Content-Type: application/json' \
  --data '{"baseDataVersion":1,"records":[{"id":"stg_3","source":"second"}]}' \
  | jq -e '.data.commit.version==2' >/dev/null
curl -s "${BASE}/api/commits" | jq -e '.data.commits | (length==2) and (.[0].version==2)' >/dev/null
curl -s "${BASE}/api/commits/1" | jq -e '.data.commit.note=="smoke"' >/dev/null
curl -s -o /dev/null -w '%{http_code}' "${BASE}/api/commits/99" | grep -q 404

echo "== empty commit rejected =="
curl -s -o /dev/null -w '%{http_code}' -X POST "${BASE}/api/commits" -H 'Content-Type: application/json' \
  --data '{"baseDataVersion":2,"records":[]}' | grep -q 400

echo "== static app hosted =="
curl -s "${BASE}/" | grep -q "伪本地化预览工具"
curl -sf -o /dev/null "${BASE}/js/app.js"
curl -sf -o /dev/null "${BASE}/styles.css"

echo "smoke OK"

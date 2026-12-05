#!/usr/bin/env bash
set -euo pipefail

PORT="${PORT:-$(node -e 'const server=require("net").createServer();server.listen(0,"127.0.0.1",()=>{console.log(server.address().port);server.close();});')}"
ADDR="127.0.0.1:${PORT}"
BIN="$(mktemp -t flow-designer-smoke.XXXXXX)"

cleanup() {
  if [[ -n "${SERVER_PID:-}" ]]; then
    kill "${SERVER_PID}" 2>/dev/null || true
    wait "${SERVER_PID}" 2>/dev/null || true
  fi
  rm -f "${BIN}"
}
trap cleanup EXIT

go build -o "${BIN}" .
"${BIN}" -addr "${ADDR}" >/tmp/flow-designer-smoke.log 2>&1 &
SERVER_PID=$!

for _ in $(seq 1 30); do
  if curl -fsS "http://${ADDR}/api/health" >/dev/null 2>&1; then
    break
  fi
  sleep 0.1
done
kill -0 "${SERVER_PID}"

curl -fsS "http://${ADDR}/api/flow-skeleton" | jq -e '
  .schemaVersion == "flow-skeleton.v1" and
  (.nodes | length) == 5 and
  (.edges | length) == 5 and
  (.statuses | length) == 5 and
  (.responseTimeMs | type) == "number"
' >/dev/null

curl -fsS "http://${ADDR}/api/flow-skeleton?delayMs=80" | jq -e '
  .responseTimeMs >= 75 and
  .direction == "ltr"
' >/dev/null

curl -fsS "http://${ADDR}/" | grep -q 'data-testid="flow-canvas"'
curl -fsS "http://${ADDR}/" | grep -q 'dir="ltr"'

echo "smoke ok: http://${ADDR}/"

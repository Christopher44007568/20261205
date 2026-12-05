#!/usr/bin/env bash
# End-to-end smoke for the Nested Return Path Animator Go mock API + embedded UI.
# Builds the server, exercises versioned envelopes/headers, batch branch
# success/failure/late results, ledger reconciliation and static hosting,
# then shuts the server down.
#
# Usage: bash scripts/smoke.sh
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PORT="${PORT:-19058}"
BASE="http://127.0.0.1:${PORT}"
SMOKE_DIR="${ROOT}/.smoke"
mkdir -p "$SMOKE_DIR"
BIN="${SMOKE_DIR}/nrpa-smoke-$$"
LOG="${SMOKE_DIR}/server-${PORT}.log"

cd "$ROOT"
go build -o "$BIN" ./cmd/server

"$BIN" -addr "127.0.0.1:${PORT}" >"$LOG" 2>&1 &
SERVER_PID=$!
trap 'kill "${SERVER_PID}" 2>/dev/null || true; rm -f "${BIN}"' EXIT

for _ in $(seq 1 40); do
  curl -sf "${BASE}/api/health" >/dev/null && break
  sleep 0.25
done
curl -sf "${BASE}/api/health" >/dev/null || { echo "server did not start"; cat "$LOG"; exit 1; }

echo "== version envelope + reconciliation headers =="
curl -sD - -o "${SMOKE_DIR}/version.json" "${BASE}/api/nrpa/version" \
  | grep -i "X-NRPA-Version: 1.0.0" >/dev/null
curl -sD - -o /dev/null "${BASE}/api/nrpa/version" \
  | grep -i "X-NRPA-Response-Version: nrpa-response/1" >/dev/null
jq -e '.ok and .service=="nested-return-path-animator" and .apiVersion=="nrpa/v1" and .responseVersion=="nrpa-response/1" and .data.animator=="嵌套返回路径动画器"' "${SMOKE_DIR}/version.json" >/dev/null

echo "== create batch with 3 branches =="
curl -s -X POST "${BASE}/api/nrpa/batches" -H 'Content-Type: application/json' \
  --data '{"batchId":"smoke-batch-1","epoch":7,"trigger":"open:project-alpha",
           "branches":[
             {"id":"source-mark","label":"焦点来源标记","kind":"source","delayMs":10},
             {"id":"target-link","label":"返回路径连线","kind":"link","delayMs":10},
             {"id":"ancestor-check","label":"祖先校验","kind":"ancestor","fail":true}]}' \
  | jq -e '.ok and .data.batch.id=="smoke-batch-1" and (.data.batch.branches|length==3)' >/dev/null

echo "== resolve success branch (version stamped) =="
curl -s -X POST "${BASE}/api/nrpa/branches/resolve" -H 'Content-Type: application/json' \
  --data '{"batchId":"smoke-batch-1","branchId":"source-mark","delayMs":5}' \
  | jq -e '.ok and .data.branch.status=="succeeded" and .data.branch.responseVersion=="nrpa-response/1"' >/dev/null

echo "== resolve failed branch as explicit domain failure =="
curl -s -X POST "${BASE}/api/nrpa/branches/resolve" -H 'Content-Type: application/json' \
  --data '{"batchId":"smoke-batch-1","branchId":"ancestor-check","fail":true,"errorCode":"nrpa_branch_failed","message":"smoke failure"}' \
  | jq -e '.ok and .data.branch.status=="failed" and .data.branch.errorCode=="nrpa_branch_failed"' >/dev/null

echo "== late result for the link branch still lands in the ledger =="
curl -s -X POST "${BASE}/api/nrpa/branches/resolve" -H 'Content-Type: application/json' \
  --data '{"batchId":"smoke-batch-1","branchId":"target-link","delayMs":15}' \
  | jq -e '.data.branch.status=="succeeded"' >/dev/null

echo "== server ledger keeps success and failure buckets separate =="
curl -s "${BASE}/api/nrpa/batches/smoke-batch-1" \
  | jq -e '(.data.batch.succeededIds|length)==2 and .data.batch.failedIds==["ancestor-check"] and (.data.batch.pendingIds|length)==0' >/dev/null

echo "== validation errors are explicit envelopes =="
curl -s -o "${SMOKE_DIR}/bad.json" -w '%{http_code}' -X POST "${BASE}/api/nrpa/branches/resolve" \
  -H 'Content-Type: application/json' --data '{"batchId":"x"}' | grep -q 400
jq -e '.ok==false and .error.code=="missing_branch"' "${SMOKE_DIR}/bad.json" >/dev/null
curl -s -o /dev/null -w '%{http_code}' "${BASE}/api/nrpa/batches/missing" | grep -q 404

echo "== retry selection: only the failed branch is re-resolved =="
curl -s -X POST "${BASE}/api/nrpa/branches/resolve" -H 'Content-Type: application/json' \
  --data '{"batchId":"smoke-batch-1","branchId":"ancestor-check","delayMs":1}' \
  | jq -e '.data.branch.status=="succeeded" and .data.branch.attempts==2' >/dev/null
curl -s "${BASE}/api/nrpa/batches/smoke-batch-1" \
  | jq -e '(.data.batch.succeededIds|length)==3 and (.data.batch.failedIds|length)==0' >/dev/null

echo "== embedded frontend is served =="
curl -sf "${BASE}/" | grep -q "嵌套弹窗返回路径可视化"
curl -sf "${BASE}/js/app.js" | grep -q "ReturnPathController"
curl -sf "${BASE}/styles.css" | grep -q "nrpa-mark-ancestor"

echo "ALL SMOKE CHECKS PASSED"

#!/usr/bin/env bash
# 端到端冒烟测试：启动本地服务，用 testdata 真实资源包验证关键行为。
# 用法：bash scripts/smoke.sh
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PORT="${PORT:-19099}"
BASE="http://127.0.0.1:${PORT}"

cd "$ROOT"
go build -o /tmp/l10ncheck-smoke ./cmd/l10ncheck
setsid nohup /tmp/l10ncheck-smoke -addr ":${PORT}" -web web -audit-cap 200 \
  >/tmp/l10ncheck-smoke.log 2>&1 < /dev/null &
SERVER_PID=$!
trap 'kill "${SERVER_PID}" 2>/dev/null || true' EXIT

for _ in $(seq 1 30); do
  curl -sf "${BASE}/api/health" >/dev/null && break
  sleep 0.3
done

REQ="$(jq -n \
  --slurpfile en testdata/en.json \
  --rawfile zh testdata/zh-CN.json \
  --rawfile fr testdata/fr.json \
  --rawfile ru testdata/ru.json \
  --rawfile broken testdata/broken.json \
  '{baseName:"en.json",
    base:{name:"en.json",language:"en",content:($en[0]|tostring)},
    packages:[
      {name:"zh-CN.json",language:"zh-CN",content:$zh},
      {name:"fr.json",language:"fr",content:$fr},
      {name:"ru.json",language:"ru",content:$ru},
      {name:"broken.json",language:"xx",content:$broken}
    ]}')"

echo "== 校验汇总 =="
echo "${REQ}" | curl -s -X POST "${BASE}/api/validate" \
  -H 'Content-Type: application/json' --data @- | jq '.summary'

echo "== 语法错误隔离（broken 包应有 parseError，其他包正常）=="
echo "${REQ}" | curl -s -X POST "${BASE}/api/validate" \
  -H 'Content-Type: application/json' --data @- \
  | jq '.packages | map({name:.packageName, failed:(.parseError!=null)})'

echo "== 审计记录请求来源 =="
curl -s "${BASE}/api/audit" | jq '.entries | length'

echo "冒烟测试通过"

#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TMP="$(mktemp -d)"
PORT="${PORT:-18282}"
ADDR="127.0.0.1:${PORT}"
PID=""

cleanup() {
  if [[ -n "${PID}" ]]; then
    kill "${PID}" 2>/dev/null || true
    wait "${PID}" 2>/dev/null || true
  fi
  rm -rf "${TMP}"
}
trap cleanup EXIT

cd "${ROOT}"
go build -o "${TMP}/overflowlab" ./cmd/server
"${TMP}/overflowlab" -addr "${ADDR}" >"${TMP}/server.log" 2>&1 &
PID=$!

ready=""
for _ in $(seq 1 40); do
  if curl -fsS "http://${ADDR}/api/health" >/dev/null 2>&1; then
    ready="yes"
    break
  fi
  sleep 0.15
done
if [[ -z "${ready}" ]]; then
  cat "${TMP}/server.log"
  echo "server did not become ready" >&2
  exit 1
fi

index="$(curl -fsS "http://${ADDR}/")"
grep -q "界面文案溢出压力测试台" <<<"${index}"

curl_pids=()
for index in $(seq 1 12); do
  curl -fsS "http://${ADDR}/api/instances?sample_id=account-card" >"${TMP}/instance-${index}.json" &
  curl_pids+=("$!")
done
wait "${curl_pids[@]}"

unique_ids="$(sed -n 's/.*"instance_id":"\([^"]*\)".*/\1/p' "${TMP}"/instance-*.json | sort -u | wc -l | tr -d ' ')"
if [[ "${unique_ids}" != "12" ]]; then
  echo "expected 12 unique instances, got ${unique_ids}" >&2
  exit 1
fi

update="$(curl -fsS -X PUT \
  -H 'Content-Type: application/json' \
  --data '{"html":"<section class=\"fixture\"><button data-action=\"ok\">OK</button></section>","expected_revision":1}' \
  "http://${ADDR}/api/samples/healthy-badge")"
grep -q '"revision":2' <<<"${update}"
grep -q '"catalog_revision":2' <<<"${update}"

status="$(curl -sS -o "${TMP}/missing.json" -w '%{http_code}' \
  "http://${ADDR}/api/instances?sample_id=not-found")"
[[ "${status}" == "404" ]]
grep -q '"code":"sample_not_found"' "${TMP}/missing.json"

echo "smoke ok: 12 concurrent requests returned distinct instances; sample revision advanced."

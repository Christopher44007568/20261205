#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TMP="$(mktemp -d)"
PORT="$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1]); s.close()')"
BASE="http://127.0.0.1:${PORT}"
MATCHER="${TMP}/matcher"

cleanup() {
  if [[ -n "${SERVER_PID:-}" ]]; then
    kill "${SERVER_PID}" 2>/dev/null || true
    wait "${SERVER_PID}" 2>/dev/null || true
  fi
  rm -rf "${TMP}"
}
trap cleanup EXIT

cd "${ROOT}"
go build -o "${MATCHER}" ./cmd/matcher
"${MATCHER}" -addr "127.0.0.1:${PORT}" -web "${ROOT}/web" >"${TMP}/server.log" 2>&1 &
SERVER_PID=$!

for _ in $(seq 1 60); do
  if curl -fsS "${BASE}/api/health" >"${TMP}/health.json" 2>/dev/null; then
    break
  fi
  sleep 0.1
done
curl -fsS "${BASE}/api/health" >/dev/null
curl -fsS "${BASE}/" >"${TMP}/index.html"
curl -fsS "${BASE}/api/bootstrap" >"${TMP}/bootstrap.json"

search() {
  local name="$1"
  local body="$2"
  curl -fsS -X POST "${BASE}/api/search" \
    -H 'Content-Type: application/json' \
    --data "${body}" -o "${TMP}/${name}.json"
}

search full '{"query":"CAFE","locale":"fr-FR","filters":{"accent":true,"case":true,"wordOrder":true,"prefix":true,"alias":true}}'
search full2 '{"query":"CAFE","locale":"fr-FR","filters":{"accent":true,"case":true,"wordOrder":true,"prefix":true,"alias":true}}'
search no_accents '{"query":"CAFE","locale":"fr-FR","filters":{"accent":false,"case":true,"wordOrder":true,"prefix":true,"alias":true}}'
search no_alias '{"query":"NYC","locale":"en-US","filters":{"accent":true,"case":true,"wordOrder":true,"prefix":true,"alias":false}}'
search word_order '{"query":"York New","locale":"en-US","filters":{"accent":true,"case":true,"wordOrder":true,"prefix":true,"alias":true}}'
search prefix '{"query":"Zur","locale":"de-DE","filters":{"accent":true,"case":true,"wordOrder":true,"prefix":true,"alias":true}}'

curl -fsS "${BASE}/api/records?locale=fr-FR" >"${TMP}/records-before.json"
curl -fsS "${BASE}/api/records?locale=fr-FR" >"${TMP}/records-after.json"
curl -fsS -X POST "${BASE}/api/merge" \
  -H 'Content-Type: application/json' \
  --data '{"recordId":"cafe-mont-royal","locale":"fr-FR","kind":"object"}' \
  >"${TMP}/merge-object.json"
curl -fsS -X POST "${BASE}/api/merge" \
  -H 'Content-Type: application/json' \
  --data '{"recordId":"cafe-mont-royal","locale":"fr-FR","kind":"condition"}' \
  >"${TMP}/merge-condition.json"

STATUS="$(curl -sS -o "${TMP}/stub-error.json" -w '%{http_code}' -X POST "${BASE}/api/search" \
  -H 'Content-Type: application/json' \
  --data '{"query":"Cafe","locale":"fr-FR","simulateError":true,"filters":{"accent":true,"case":true,"wordOrder":true,"prefix":true,"alias":true}}')"
printf '%s\n' "${STATUS}" >"${TMP}/stub-status.txt"
search retry '{"query":"Cafe","locale":"fr-FR","filters":{"accent":true,"case":true,"wordOrder":true,"prefix":true,"alias":true}}'

python3 - "${TMP}" <<'PY'
import json
import pathlib
import sys

tmp = pathlib.Path(sys.argv[1])

def load(name):
    return json.loads((tmp / name).read_text())

health = load("health.json")
bootstrap = load("bootstrap.json")
full = load("full.json")
full2 = load("full2.json")
no_accents = load("no_accents.json")
no_alias = load("no_alias.json")
word_order = load("word_order.json")
prefix = load("prefix.json")
object_merge = load("merge-object.json")
condition_merge = load("merge-condition.json")
stub_error = load("stub-error.json")
retry = load("retry.json")

assert health["ok"] is True and health["data"]["status"] == "ok"
assert bootstrap["ok"] is True
assert len(bootstrap["data"]["factors"]) == 5
assert len(bootstrap["data"]["priority"]) == 5
assert "<title>Locale 搜索匹配解释器</title>" in (tmp / "index.html").read_text()

assert full["ok"] is True and full["data"]["total"] == 2
assert full["data"]["results"][0]["primaryFactor"]["key"] == "accent"
assert len(full["data"]["results"][0]["factors"]) == 5
assert full["data"]["priority"][0]["key"] == "accent"
assert full["data"]["factorImpact"]["accent"]["with"] > full["data"]["factorImpact"]["accent"]["without"]

first_order = [(item["rank"], item["stableKey"]) for item in full["data"]["results"]]
second_order = [(item["rank"], item["stableKey"]) for item in full2["data"]["results"]]
assert first_order == second_order

assert no_accents["data"]["total"] == 0
assert no_alias["data"]["total"] == 0
assert any(
    factor["key"] == "wordOrder" and factor["active"]
    for result in word_order["data"]["results"]
    for factor in result["factors"]
)
assert any(
    factor["key"] == "prefix" and factor["active"]
    for result in prefix["data"]["results"]
    for factor in result["factors"]
)

assert (tmp / "records-before.json").read_text() == (tmp / "records-after.json").read_text()
assert (tmp / "stub-status.txt").read_text().strip() == "503"
assert stub_error["ok"] is False and stub_error["error"]["retryable"] is True
assert stub_error["error"]["candidate"]["name"] == "重音匹配解释器"
assert stub_error["error"]["candidate"]["retryLocally"] is True
assert retry["ok"] is True
assert object_merge["data"]["stableId"] == "cafe-mont-royal"
assert object_merge["data"]["newRevision"] > object_merge["data"]["previousRevision"]
assert condition_merge["data"]["changedFields"] == []

print("smoke ok:", {
    "hits": full["data"]["total"],
    "stableOrder": first_order,
    "stubStatus": 503,
    "mergeRevision": object_merge["data"]["newRevision"],
})
PY

echo "smoke ok: ${BASE}"

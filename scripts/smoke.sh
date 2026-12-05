#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
PORT="${PORT:-18019}"
TMP_DIR="$(mktemp -d)"
BIN="$TMP_DIR/font-fallback-checker"
BASE="http://127.0.0.1:${PORT}"

go build -o "$BIN" .

RUN_DIR="$TMP_DIR/runs" \
ARTIFACT_DIR="var/font-fallback-runs" \
ADDR=":$PORT" \
DATA_DIR="$ROOT/data" \
WEB_DIR="$ROOT/web" \
"$BIN" >"$TMP_DIR/server.log" 2>&1 &
SERVER_PID=$!
trap 'kill "$SERVER_PID" 2>/dev/null || true' EXIT

for _ in $(seq 1 60); do
  if curl -fsS "$BASE/api/v1/health" >/dev/null 2>&1; then break; fi
  sleep 0.1
done

curl -fsS "$BASE/api/v1/health" -o "$TMP_DIR/health.json"
python3 - <<'PY' "$TMP_DIR/health.json"
import json, sys
e = json.load(open(sys.argv[1]))
assert e["ok"] is True
assert e["service"] == "font-fallback-data"
assert e["apiVersion"] == "v1"
assert e["responseVersion"] == "font-fallback-response/1"
print("health ok")
PY

curl -fsS -D "$TMP_DIR/all.headers" -o "$TMP_DIR/all.json" \
  -X POST "$BASE/api/v1/fallback/analyze" \
  -H 'Content-Type: application/json' \
  --data '{"requestVersion":"font-fallback-request/1","clientRequestId":"smoke-all"}'

grep -qi '^X-Persistence: persisted-readback' "$TMP_DIR/all.headers"
python3 - <<'PY' "$TMP_DIR/all.json" "$TMP_DIR"
import json, os, sys
envelope = json.load(open(sys.argv[1]))
tmp = sys.argv[2]
assert envelope["ok"] is True, envelope
proof = envelope["persistence"]
assert proof["persisted"] is True and proof["readBack"] is True
assert proof["runId"] and proof["sha256"]
data = envelope["data"]
assert data["languageCount"] == 9, data["languageCount"]
by_id = {item["languageId"]: item for item in data["languages"]}
assert by_id["ko"]["summary"]["riskLevel"] == "missing_glyph"
assert any(g["codepoint"] == "U+AE00" for g in by_id["ko"]["missingEvidence"])
assert by_id["load-failure"]["summary"]["riskLevel"] == "coverage_unverified"
assert "缺失示例字体" in by_id["load-failure"]["candidates"][0]["name"]
run_id = envelope["runId"]
with open(os.path.join(tmp, "run-id"), "w") as f:
    f.write(run_id)
print("all analysis ok:", run_id, "languages=", data["languageCount"])
PY

RUN_ID="$(cat "$TMP_DIR/run-id")"
curl -fsS "$BASE/api/v1/runs/$RUN_ID" -o "$TMP_DIR/run.json"
python3 - <<'PY' "$TMP_DIR/run.json" "$RUN_ID"
import json, sys
record = json.load(open(sys.argv[1]))
run_id = sys.argv[2]
assert record["runId"] == run_id
assert record["proof"]["persisted"] is True
assert record["proof"]["readBack"] is True
assert len(record["result"]["languages"]) == 9
print("run read-back ok")
PY

curl -fsS -o "$TMP_DIR/target.json" \
  -X POST "$BASE/api/v1/fallback/analyze" \
  -H 'Content-Type: application/json' \
  --data '{"languageIds":["en"],"assignments":{"en":"dejavu-mono"},"options":{"fontSizePx":18,"containerWidthPx":494,"lineHeight":1.5}}'
python3 - <<'PY' "$TMP_DIR/target.json"
import json, sys
e = json.load(open(sys.argv[1]))
assert e["ok"] and e["persistence"]["readBack"]
languages = e["data"]["languages"]
assert len(languages) == 1 and languages[0]["languageId"] == "en"
result = languages[0]
assert result["effectiveCandidateIds"][0] == "dejavu-mono"
assert result["layoutDiff"]["widthDeltaPercent"] > 10
print("targeted replacement ok: width delta", result["layoutDiff"]["widthDeltaPercent"], "%")
PY

curl -fsS "$BASE/" -o "$TMP_DIR/index.html"
grep -q '字体回退检查器' "$TMP_DIR/index.html"
grep -q '/js/app.js' "$TMP_DIR/index.html"
curl -fsS "$BASE/api/v1/fonts/dejavu-sans/file" -o "$TMP_DIR/font.ttf"
test "$(stat -c%s "$TMP_DIR/font.ttf")" -gt 100000

echo "SMOKE_OK $BASE run=$RUN_ID"

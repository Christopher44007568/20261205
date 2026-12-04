#!/usr/bin/env bash
# FormerR end-to-end verification: gofmt, vet, unit tests, build, the
# acceptance demo matrix, CLI render/batch contracts and the HTTP demo API.
set -euo pipefail
cd "$(dirname "$0")/.."
ROOT="$(pwd)"
REPORT="$ROOT/verify-report.txt"
: > "$REPORT"
GO="${GO:-go}"

log() { echo "$@" | tee -a "$REPORT"; }
fail() { echo "FAIL: $*" | tee -a "$REPORT"; exit 1; }
free_port() {
  python3 -c 'import socket;s=socket.socket();s.bind(("127.0.0.1",0));print(s.getsockname()[1]);s.close()'
}

command -v "$GO" >/dev/null 2>&1 || fail "未找到 Go 工具链"
command -v python3 >/dev/null 2>&1 || fail "未找到 python3"
command -v curl >/dev/null 2>&1 || fail "未找到 curl"

log "== 1/8 gofmt 检查 =="
BAD="$(gofmt -l cmd internal)"
[ -z "$BAD" ] || fail "以下文件未格式化: $BAD"
log "gofmt 通过"

log "== 2/8 go vet =="
$GO vet ./... 2>&1 | tee -a "$REPORT"

log "== 3/8 go test =="
$GO test ./... -count=1 2>&1 | tee -a "$REPORT"

log "== 4/8 构建 CLI =="
mkdir -p bin
$GO build -o bin/formerr ./cmd/formerr
log "构建通过: bin/formerr"

log "== 5/8 验收场景 demo（49 项断言） =="
./bin/formerr demo 2>&1 | tee -a "$REPORT" | grep -q "ALL CHECKS PASSED" || fail "demo 未全部通过"

log "== 6/8 render 三语言契约 =="
for LOC in zh-CN en-US ja-JP; do
  ./bin/formerr render --input data/render-input.json --locale "$LOC" > "/tmp/formerr-render-$LOC.json" 2>/dev/null
done
python3 - <<'PY'
import json
focus = {}
for loc in ("zh-CN", "en-US", "ja-JP"):
    p = json.load(open(f"/tmp/formerr-render-{loc}.json"))
    assert p["locale"] == loc, p["locale"]
    assert p["focus"]["field"] == "email" and p["focus"]["selector"] == "#field-email", p["focus"]
    assert p["order"] == ["email", "name", "age", "phone"], p["order"]
    email = p["fields"][0]
    assert email["field"] == "email" and email["count"] == 2, email
    assert email["primaryCode"] == "validation.email", email["primaryCode"]
    diag = p["diagnostics"][0]
    assert diag["code"] == "unknown.code.phone_format" and diag["field"] == "phone" and diag["locale"] == loc
    assert diag["params"]["country"] == "CN" and diag["params"]["digits"] == 11
    focus[loc] = p["focus"]["selector"]
assert len(set(focus.values())) == 1, focus
zh = json.load(open("/tmp/formerr-render-zh-CN.json"))
en = json.load(open("/tmp/formerr-render-en-US.json"))
ja = json.load(open("/tmp/formerr-render-ja-JP.json"))
assert zh["fields"][0]["message"] != en["fields"][0]["message"] != ja["fields"][0]["message"]
assert "未知错误代码" in zh["fields"][-1]["message"]
assert "Unknown error code" in en["fields"][-1]["message"]
assert "不明なエラーコード" in ja["fields"][-1]["message"]
print("render 三语言字段/焦点一致，未知代码诊断完整")
PY

log "== 7/8 batch 成功/失败分离与重试不重复 =="
./bin/formerr batch --input data/batch-records.json --repeat 2 > /tmp/formerr-batch.json 2>/tmp/formerr-batch.err
python3 - <<'PY'
import json
runs = json.load(open("/tmp/formerr-batch.json"))
first, second = runs[0], runs[1]
f_ok = [i["id"] for i in first["report"]["succeeded"]]
f_fail = [i["id"] for i in first["report"]["failed"]]
assert f_ok == ["job-001", "job-002", "job-003", "job-004"], f_ok
assert set(f_fail) == {"job-005-invalid-field", "job-006-invalid-code"}, f_fail
assert second["report"]["replayedThisRun"] == f_ok, second["report"]["replayedThisRun"]
counts = second["executionCounts"]
for job in f_ok:
    assert counts[job] == 1, (job, counts[job])
for job in f_fail:
    assert counts[job] == 2, (job, counts[job])
print("batch 首跑 4 成功/2 失败；重试成功项执行次数仍为 1，失败项重试一次")
PY

log "== 8/8 HTTP 服务与增量删除 =="
PORT="$(free_port)"
TMP_DIR="$(mktemp -d)"
./bin/formerr serve --addr "127.0.0.1:$PORT" >"$TMP_DIR/serve.log" 2>&1 &
SERVE_PID="$!"
cleanup() { kill "$SERVE_PID" 2>/dev/null || true; rm -rf "$TMP_DIR"; }
trap cleanup EXIT
for _ in $(seq 1 40); do curl -sf "http://127.0.0.1:$PORT/healthz" >/dev/null 2>&1 && break; sleep 0.25; done
curl -s "http://127.0.0.1:$PORT/healthz" | grep -q '"status": "ok"' || fail "healthz 失败"
for LOC in zh-CN en-US ja-JP; do
  curl -s "http://127.0.0.1:$PORT/?lang=$LOC" -o "$TMP_DIR/$LOC.html"
  grep -q "data-field=\"email\"" "$TMP_DIR/$LOC.html" || fail "$LOC 页面缺少 email 锚点"
  grep -q 'autofocus data-autofocus="true"' "$TMP_DIR/$LOC.html" || fail "$LOC 页面缺少 autofocus"
  grep -q 'value="not-an-email"' "$TMP_DIR/$LOC.html" || fail "$LOC 页面未回显表单数据"
done
curl -s -X DELETE "http://127.0.0.1:$PORT/api/sources/src-validation" -o "$TMP_DIR/delete.json"
python3 - "$TMP_DIR/delete.json" <<'PY'
import json, sys
d = json.load(open(sys.argv[1]))
assert d["action"] == "delete_source", d["action"]
assert "email" in d["affectedFields"] and "name" in d["affectedFields"], d["affectedFields"]
assert d["presentation"]["order"] == ["age", "phone"], d["presentation"]["order"]
assert d["presentation"]["focus"]["field"] == "phone", d["presentation"]["focus"]
print("HTTP 增量删除源对象后仅保留受影响结果，焦点重算为 phone")
PY
kill "$SERVE_PID" 2>/dev/null || true
wait "$SERVE_PID" 2>/dev/null || true
SERVE_PID=""
trap - EXIT
rm -rf "$TMP_DIR"

log ""
log "ALL CHECKS PASSED ✅  报告: $REPORT"

#!/usr/bin/env python3
"""屏幕方向响应控制器的端到端冒烟验证（仅用 Python 标准库）。

用法：python3 scripts/smoke_api.py http://127.0.0.1:18080
覆盖：健康检查、演示页资产、受控样例、降级判定、出错位置、来源移除后日志还原、
批量归档、确认决定不可推翻、重置可重复。
"""
import json
import sys
import urllib.error
import urllib.request

BASE = sys.argv[1].rstrip("/") if len(sys.argv) > 1 else "http://127.0.0.1:18765"
PASS_COUNT = 0


def check(name, condition, detail=""):
    global PASS_COUNT
    if not condition:
        print(f"FAIL: {name} {detail}")
        sys.exit(1)
    PASS_COUNT += 1
    print(f"PASS: {name}")


def request(method, path, body=None, raw=False):
    url = BASE + path
    data = None
    headers = {"Accept": "application/json"}
    if body is not None:
        data = json.dumps(body).encode("utf-8")
        headers["Content-Type"] = "application/json"
    req = urllib.request.Request(url, data=data, headers=headers, method=method)
    try:
        with urllib.request.urlopen(req, timeout=10) as resp:
            text = resp.read().decode("utf-8")
            status = resp.status
            ctype = resp.headers.get("Content-Type", "")
    except urllib.error.HTTPError as exc:
        text = exc.read().decode("utf-8")
        status = exc.code
        ctype = exc.headers.get("Content-Type", "") if exc.headers else ""
    if raw:
        return status, text, ctype
    try:
        return status, json.loads(text), ctype
    except json.JSONDecodeError:
        return status, None, ctype


def main():
    status, health, _ = request("GET", "/api/health")
    check("health 200", status == 200, f"status={status}")
    check("控制器中文名", health and health.get("name") == "屏幕方向响应控制器", str(health))
    check("控制器服务名", health and health.get("service") == "screen-orientation-response-controller")

    status, html, ctype = request("GET", "/", raw=True)
    check("演示页 HTML 200", status == 200 and "text/html" in ctype, f"status={status} ctype={ctype}")
    for marker in ["屏幕方向适配器", "control-panel", "demo-canvas", "description-panel",
                   "orientation-core.js", "app.js", "controller-lab"]:
        check(f"页面包含 {marker}", marker in html)

    for asset, marker, mime_fragment in [
        ("/orientation-core.js", "createAdapter", "javascript"),
        ("/app.js", "lab-batch", "javascript"),
        ("/styles.css", "layout-root", "css"),
    ]:
        status, content, ctype = request("GET", asset, raw=True)
        check(f"静态资产 {asset}", status == 200 and marker in content and mime_fragment in ctype,
              f"status={status} ctype={ctype}")

    status, payload, _ = request("GET", "/api/orientation/samples")
    check("样例接口 200 且 8 个受控样例", status == 200 and payload and payload.get("count") == 8,
          f"status={status}")
    samples = {s["id"]: s for s in payload["samples"]}
    for sid in ["sample-portrait-api", "sample-landscape-api", "sample-rotation-locked",
                "sample-api-unsupported-portrait", "sample-api-unsupported-landscape",
                "sample-resize-no-cross", "sample-removal-probe"]:
        check(f"受控样例存在 {sid}", sid in samples)

    request("POST", "/api/orientation/reset")

    # 单次评估：标准竖屏 API
    status, result, _ = request("POST", "/api/orientation/evaluate", {
        "recordId": "smoke-eval-portrait",
        "observation": samples["sample-portrait-api"]["observation"],
    })
    resp = result["response"]
    check("竖屏 API 评估 200", status == 200)
    check("判定 portrait / orientation-api",
          resp["direction"] == "portrait" and resp["source"] == "orientation-api", str(resp))
    check("输入版本为 sha256", resp["inputVersion"].startswith("sha256:") and len(resp["inputVersion"]) == 71)

    # 旋转锁定降级
    status, result, _ = request("POST", "/api/orientation/evaluate", {
        "recordId": "smoke-eval-locked",
        "observation": samples["sample-rotation-locked"]["observation"],
    })
    resp = result["response"]
    check("锁定时尺寸候选判横屏",
          resp["direction"] == "landscape" and resp["source"] == "size-fallback"
          and resp["sourceReason"] == "rotation-locked", str(resp))
    check("来源说明明确标注旋转锁定", "旋转锁定" in resp["sourceLabel"])
    check("布局为横屏双栏", resp["layout"]["mode"] == "landscape-split")

    # API 不支持降级
    status, result, _ = request("POST", "/api/orientation/evaluate", {
        "recordId": "smoke-eval-unsupported",
        "observation": samples["sample-api-unsupported-landscape"]["observation"],
    })
    resp = result["response"]
    check("API 不支持时尺寸候选",
          resp["source"] == "size-fallback" and resp["sourceReason"] == "api-unsupported"
          and resp["direction"] == "landscape", str(resp))
    check("来源说明明确标注 API 不支持", "不支持方向 API" in resp["sourceLabel"])

    # 出错记录 + 移除来源对象 + 日志还原
    bad_obs = dict(samples["sample-removal-probe"]["observation"])
    bad_obs["sampleId"] = "sample-removal-probe"
    bad_obs["viewport"] = {"width": 0, "height": 844}
    status, payload, _ = request("POST", "/api/orientation/evaluate", {
        "recordId": "rec-smoke-error", "observation": bad_obs})
    check("非法视口返回 400", status == 400, f"status={status}")
    field_error = payload["error"]
    check("错误码与出错位置", field_error["code"] == "INVALID_VIEWPORT"
          and "classify.go" in field_error["location"], str(field_error))

    status, removed, _ = request("DELETE", "/api/orientation/samples/sample-removal-probe")
    check("移除来源样例 200", status == 200 and removed.get("removed") is True, f"status={status}")
    status, _, _ = request("GET", "/api/orientation/samples/sample-removal-probe")
    check("移除后样例 404", status == 404, f"status={status}")

    status, recon, _ = request("GET", "/api/orientation/logs/reconstruct?recordId=rec-smoke-error")
    check("日志还原 200", status == 200)
    check("还原 found=true", recon.get("found") is True, str(recon)[:300])
    check("还原输入版本", recon.get("inputVersion", "").startswith("sha256:")
          and len(recon.get("inputVersion", "")) == 71)
    check("还原出错位置", "classify.go" in recon.get("errorLocation", ""), recon.get("errorLocation"))
    check("还原来源 ID 且来源已不存在",
          recon.get("sourceSampleId") == "sample-removal-probe" and recon.get("sourceExists") is False)

    # 批量处理 4 条记录
    batch_records = [
        ("rec-portrait-api", "sample-portrait-api"),
        ("rec-landscape-api", "sample-landscape-api"),
        ("rec-rotation-locked", "sample-rotation-locked"),
        ("rec-api-unsupported", "sample-api-unsupported-landscape"),
    ]

    def batch(batch_id):
        return request("POST", "/api/orientation/batch", {
            "batchId": batch_id,
            "records": [{"recordId": rid, "observation": samples[sid]["observation"]}
                        for rid, sid in batch_records],
        })

    status, batch1, _ = batch("smoke-batch-1")
    check("首次批量 200 且 4 条成功",
          status == 200 and len(batch1["results"]) == 4
          and all(item["ok"] for item in batch1["results"]), str(batch1)[:400])
    check("首次批量无归档", batch1.get("archiveTotal") == 0 and batch1.get("archived") == [])

    status, confirm, _ = request(
        "POST", "/api/orientation/decisions/rec-portrait-api/confirm", {"note": "smoke"})
    check("确认决定 200", status == 200 and confirm.get("confirmed") is True)
    frozen_version = confirm["decision"]["inputVersion"]
    status, confirm2, _ = request(
        "POST", "/api/orientation/decisions/rec-portrait-api/confirm", {"note": "repeat"})
    check("重复确认幂等且版本不变",
          status == 200 and confirm2["decision"]["inputVersion"] == frozen_version)

    status, batch2, _ = batch("smoke-batch-2")
    check("再次批量 200", status == 200)
    blocked = [item for item in batch2["results"] if item["recordId"] == "rec-portrait-api"][0]
    check("已确认记录被拦截且决定不被推翻",
          blocked.get("blocked") is True
          and blocked["confirmedDecision"]["inputVersion"] == frozen_version, str(blocked)[:300])
    check("旧结果归档 1 组含 3 条",
          len(batch2.get("archived", [])) == 1
          and {r["id"] for r in batch2["archived"][0]["records"]} ==
          {"rec-landscape-api", "rec-rotation-locked", "rec-api-unsupported"},
          str(batch2.get("archived"))[:400])

    status, archive, _ = request("GET", "/api/orientation/archive")
    check("归档列表 1 条", status == 200 and archive.get("count") == 1)
    status, decisions, _ = request("GET", "/api/orientation/decisions")
    check("确认决定列表仅 1 条", status == 200 and decisions.get("count") == 1)

    status, reset, _ = request("POST", "/api/orientation/reset")
    check("重置恢复 8 个样例", status == 200 and reset.get("samples") == 8)
    status, logs, _ = request("GET", "/api/orientation/logs")
    check("重置后日志仅 system.reset",
          status == 200 and logs.get("count") == 1 and logs["entries"][0]["action"] == "system.reset")

    print(f"\nSMOKE OK: {PASS_COUNT} checks passed against {BASE}")


if __name__ == "__main__":
    main()

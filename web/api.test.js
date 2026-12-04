/* 集成测试：对真实 Go 服务验证身份保留与执行身份独立。
 * 运行：node web/api.test.js（会自动构建并启动本地服务） */
const assert = require("node:assert/strict");
const { execSync, spawn } = require("node:child_process");
const path = require("node:path");
const fs = require("node:fs");
const os = require("node:os");

const { createClient } = require("./api.js");

const ROOT = path.join(__dirname, "..");
const PORT = 18177;

async function waitUp(url, tries = 50) {
  for (let i = 0; i < tries; i++) {
    try {
      const r = await fetch(url, { headers: { "X-Owner-Id": "probe", "X-Test-Delay": "0" } });
      if (r.ok) return;
    } catch (_) {}
    await new Promise((r) => setTimeout(r, 100));
  }
  throw new Error("server did not start");
}

(async () => {
  const bin = path.join(os.tmpdir(), "hcdesigner-test-bin");
  execSync(`go build -o ${bin} ./cmd/hcdesigner`, { cwd: ROOT, stdio: "inherit" });
  const data = path.join(os.tmpdir(), `hc-api-test-${Date.now()}.json`);
  const proc = spawn(bin, ["-addr", `127.0.0.1:${PORT}`, "-data", data, "-delay", "80ms"], {
    stdio: "ignore",
  });
  try {
    await waitUp(`http://127.0.0.1:${PORT}/api/health`);
    const client = createClient({ ownerId: "owner-it", baseUrl: `http://127.0.0.1:${PORT}` });

    // 延迟响应下身份保留：客户端校验 X-Request-Id 回显，不匹配会抛错。
    const theme = { foreground: "#fff", background: "#000", border: "#ff0", focusOutline: "#0ff" };
    await client.putTheme(theme);
    const got = await client.getTheme();
    assert.deepEqual(got, theme);

    // 新一轮执行建立独立身份。
    const e1 = client.currentExecutionId();
    const e2 = client.beginExecution();
    assert.notEqual(e1, e2);
    assert.equal(client.currentExecutionId(), e2);

    // 草稿标明归属并支持继续处理。
    await client.putDraft({ ...theme, foreground: "#eee" });
    const draft = await client.getDraft();
    assert.equal(draft.ownerId, "owner-it");
    assert.equal(draft.theme.foreground, "#eee");

    // 提交后草稿清除。
    await client.putTheme(theme);
    await client.deleteDraft();
    await assert.rejects(() => client.getDraft());

    console.log("api.test.js: all assertions passed");
  } finally {
    proc.kill();
    fs.rmSync(data, { force: true });
  }
})().catch((err) => {
  console.error(err);
  process.exit(1);
});

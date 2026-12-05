// End-to-end verification for the CSS Grid Area Editor.
// Runs against an already-running server (Go embedded web + /api/grid-flow).
//   BASE=http://127.0.0.1:18042 node test/verify.mjs

import { createRequire } from "node:module";
import { existsSync } from "node:fs";

const require = createRequire(import.meta.url);

async function loadChromium() {
  try {
    const pw = await import("playwright");
    return pw.chromium;
  } catch {
    for (const candidate of [
      "/home/hj/pwtest/node_modules/playwright",
      "/home/hj/tmp-diff-e2e/node_modules/playwright",
    ]) {
      if (existsSync(candidate)) return require(candidate).chromium;
    }
    throw new Error("playwright not found");
  }
}

const CHROME_CANDIDATES = [
  "/home/hj/.cache/ms-playwright/chromium-1255/chrome-linux64/chrome",
  "/home/hj/.cache/ms-playwright/chromium-1234/chrome-linux64/chrome",
  "/home/hj/.cache/ms-playwright/chromium-1169/chrome-linux64/chrome",
];

const BASE = process.env.BASE || "http://127.0.0.1:18042";
const chromium = await loadChromium();
const executablePath = CHROME_CANDIDATES.find((p) => existsSync(p));

let failures = 0;
let passes = 0;
function check(name, cond, extra = "") {
  const ok = Boolean(cond);
  if (ok) passes += 1;
  else failures += 1;
  console.log(`${ok ? "PASS" : "FAIL"} - ${name}${extra ? ` :: ${extra}` : ""}`);
}
function section(title) {
  console.log(`\n[${title}]`);
}
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

async function waitFor(fn, { timeout = 8000, label = "condition" } = {}) {
  const started = Date.now();
  let lastError;
  while (Date.now() - started < timeout) {
    try {
      const value = await fn();
      if (value) return value;
    } catch (error) {
      lastError = error;
    }
    await sleep(60);
  }
  throw new Error(`等待超时: ${label}${lastError ? ` (${lastError.message})` : ""}`);
}

const browser = await chromium.launch({
  headless: true,
  executablePath,
  args: ["--no-sandbox", "--disable-setuid-sandbox", "--disable-dev-shm-usage"],
});
const page = await browser.newPage({ viewport: { width: 1680, height: 1050 } });
const pageErrors = [];
const consoleErrors = [];
const expectedNetworkFailures = [];
page.on("pageerror", (error) => pageErrors.push(String(error && error.message ? error.message : error)));
page.on("console", (message) => {
  if (message.type() === "error") {
    const text = message.text();
    if (/Failed to load resource.*\b(409|500|502|503|504)\b/.test(text)) expectedNetworkFailures.push(text);
    else consoleErrors.push(text);
  }
});

// ---------- API contract (Go proxy) ----------
section("Go Grid 区域流程代理 API");
{
  const health = await fetch(`${BASE}/api/grid-flow/health`).then((r) => r.json());
  check("health 正确", health.status === "ok" && health.schema === "grid-area-flow/v1" && health.meta.flowId === "grid-region-flow");

  const round1 = await fetch(`${BASE}/api/grid-flow/round?round=1`).then((r) => r.json());
  check("round=1 经典五区 + requestId", round1.round?.id === "round-classic-five" && /^req-/.test(round1.meta.requestId) && round1.meta.round === 1);
  check("Go 种子第 1 轮 = 4 列 3 行 5 区", round1.round.layout.columns.length === 4 && round1.round.layout.rows.length === 3 && round1.round.layout.areas.length === 5);

  const failResp = await fetch(`${BASE}/api/grid-flow/round?round=2&fail=bad-gateway`);
  const failBody = await failResp.json();
  check("失败响应 HTTP 502", failResp.status === 502, `got ${failResp.status}`);
  check("失败 code 稳定 + 中文 message", failBody.error.code === "GRID_FLOW_UPSTREAM_BAD_GATEWAY" && /502/.test(failBody.error.message));
  check("失败响应保留元数据且 requestId 一致",
    failBody.meta.flowId === "grid-region-flow" && /^req-/.test(failBody.meta.requestId) &&
    failBody.error.details.requestId === failBody.meta.requestId &&
    failBody.error.details.mode === "bad-gateway" && failBody.meta.round === 2);

  for (const [mode, status, code, retryable] of [
    ["proxy-500", 500, "GRID_FLOW_PROXY_ERROR", true],
    ["unavailable", 503, "GRID_FLOW_UPSTREAM_UNAVAILABLE", true],
    ["timeout", 504, "GRID_FLOW_UPSTREAM_TIMEOUT", true],
    ["conflict", 409, "GRID_FLOW_ROUND_CONFLICT", false],
  ]) {
    const r = await fetch(`${BASE}/api/grid-flow/round?fail=${mode}`);
    const b = await r.json();
    check(`故障 ${mode} -> ${status}/${code} retryable=${retryable}`,
      r.status === status && b.error.code === code && b.error.retryable === retryable);
  }

  const setFail = await fetch(`${BASE}/api/grid-flow/failure`, {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ mode: "unavailable" }),
  }).then((r) => r.json());
  check("POST /failure 设置服务端故障", setFail.failureMode === "unavailable");
  const injected = await fetch(`${BASE}/api/grid-flow/round?round=1`);
  check("服务端故障开关生效 503", injected.status === 503);
  await fetch(`${BASE}/api/grid-flow/failure`, {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ mode: "none" }),
  });
  check("清除故障恢复 200", (await fetch(`${BASE}/api/grid-flow/round`)).status === 200);

  for (const alias of ["/api/grid-area-flow/round?round=3", "/api/grid-region-flow/round?round=3", "/api/grid/flow/round?round=3", "/api/grid/round?round=3"]) {
    const r = await fetch(`${BASE}${alias}`);
    const b = await r.json();
    check(`别名 ${alias}`, r.status === 200 && b.round?.id === "round-dashboard-grid", `status=${r.status}`);
  }
  const state = await fetch(`${BASE}/api/grid-flow/state`).then((r) => r.json());
  check("/state 状态与计数", state.schema === "grid-area-flow/v1" && state.requestCount >= 10 && state.roundCount === 3);
}

// ---------- 浏览器交互辅助 ----------
async function dragHandle(selector, dx, dy, { steps = 12, hoverFirst = true } = {}) {
  const handle = page.locator(selector).first();
  await handle.waitFor({ state: "visible", timeout: 5000 });
  await handle.scrollIntoViewIfNeeded().catch(() => {});
  await sleep(60);
  const box = await handle.boundingBox();
  if (!box) throw new Error(`handle not found: ${selector}`);
  const cx = box.x + box.width / 2;
  const cy = box.y + box.height / 2;
  if (hoverFirst) await page.mouse.move(cx, cy);
  await page.mouse.down();
  for (let i = 1; i <= steps; i += 1) {
    await page.mouse.move(cx + (dx * i) / steps, cy + (dy * i) / steps);
    await sleep(12);
  }
  await page.mouse.up();
  await sleep(120);
}

async function editorState() {
  return page.evaluate(() => window.gridAreaEditor ? {
    layout: window.gridAreaEditor.layout,
    selectedAreaId: window.gridAreaEditor.selectedAreaId,
    history: window.gridAreaEditor.history.length,
    pending: Boolean(window.gridAreaEditor.pendingDraft),
    drag: Boolean(window.gridAreaEditor.drag),
  } : null);
}

async function clickIfVisible(selector, timeout = 4000) {
  const loc = page.locator(selector).first();
  try {
    await loc.waitFor({ state: "visible", timeout });
    await loc.click({ timeout });
    return true;
  } catch {
    return false;
  }
}

// ---------- A. 初始渲染与 CSS 一致性 ----------
section("A. 初始渲染 / 稳定钩子 / CSS 与预览同源");
await page.goto(`${BASE}/`, { waitUntil: "networkidle" });
await waitFor(() => page.locator("#grid-canvas .grid-area").count().then((n) => n === 5), { label: "5 个区域" });

check("页面标题包含 Grid 区域编辑器", (await page.title()).includes("CSS Grid 区域编辑器"));
check("能力徽标显示 CSS Grid 可用", (await page.locator("#capability-badge").textContent()).includes("CSS Grid 可用"));
check("能力徽标 data-capability=grid", await page.locator("#capability-badge").getAttribute("data-capability") === "grid");
check("列标尺 4 个手柄", await page.locator("#col-ruler .ruler-handle").count() === 4);
check("行标尺 3 个手柄", await page.locator("#row-ruler .ruler-handle").count() === 3);
check("区域列表 5 个按钮", await page.locator("#area-list button").count() === 5);
check("默认选中主内容 area-main", await page.locator("#grid-canvas .grid-area.is-selected").getAttribute("data-area-id") === "area-main");

const cssText0 = await page.locator("#css-code").textContent();
check("CSS 面板含 grid-template-columns 初始值", /grid-template-columns:\s*200px 168px 200px 168px;/.test(cssText0), cssText0.split("\n").find((l) => l.includes("columns")) || "");
check("CSS 面板含 grid-template-rows 初始值", /grid-template-rows:\s*88px 190px 84px;/.test(cssText0));
check("CSS 面板含区域线位 1 / 5 与 1 / 2", /grid-column:\s*1 \/ 5;[\s\S]*grid-row:\s*1 \/ 2;/.test(cssText0));
const injectedCss = await page.locator("#generated-css-style").textContent();
check("注入样式表与 CSS 面板文本完全一致（CSS 与预览同源）", injectedCss.trim() === cssText0.trim());
const computedCols = await page.locator("#grid-canvas").evaluate((el) => getComputedStyle(el).gridTemplateColumns);
check("画布计算列宽与生成 CSS 一致（200/168/200/168）",
  computedCols.split(" ").map((v) => v.trim()).filter(Boolean).slice(0, 4).join(" ") === "200px 168px 200px 168px", computedCols);
const computedRows = await page.locator("#grid-canvas").evaluate((el) => getComputedStyle(el).gridTemplateRows);
check("画布计算行高与生成 CSS 一致（88/190/84）",
  computedRows.split(" ").map((v) => v.trim()).filter(Boolean).slice(0, 3).join(" ") === "88px 190px 84px", computedRows);
check("无初始冲突", (await page.locator("#conflict-count").textContent()).includes("0 个冲突") && await page.locator("#conflict-empty").isVisible());

// ---------- B. 拖拽列宽：预览不覆盖正式，提交后 CSS/画布一致，撤销恢复尺寸+选择 ----------
section("B. 列宽拖拽 / 草稿与正式分离 / 撤销恢复尺寸与选择");
{
  const col1Handle = page.locator('#col-ruler .ruler-handle[data-track-id="col-1"]');
  const box = await col1Handle.boundingBox();
  const cx = box.x + box.width / 2;
  const cy = box.y + box.height / 2;
  await page.mouse.move(cx, cy);
  await page.mouse.down();
  await page.mouse.move(cx + 30, cy, { steps: 4 });
  await sleep(150);

  const mid = await page.evaluate(() => ({
    formal: window.gridAreaEditor.layout.columns[0].value,
    preview: window.gridAreaEditor.drag?.preview?.columns?.[0]?.value ?? null,
    draftVisible: !document.getElementById("draft-bar").hidden,
    chip: document.getElementById("layout-state-chip").textContent,
    cssFirst: document.getElementById("css-code").textContent.split("\n").find((l) => l.includes("grid-template-columns")) || "",
  }));
  check("拖动中正式布局列宽仍为 200（预览不覆盖正式）", mid.formal === 200, `formal=${mid.formal}`);
  check("拖动中预览列宽已变化（≈230）", mid.preview !== null && mid.preview > 210, `preview=${mid.preview}`);
  check("拖动中显示预览条与预览状态 chip", mid.draftVisible && mid.chip.includes("预览"), mid.chip);
  check("拖动中 CSS 面板同步显示预览值", /230px|22[0-9]px|24[0-9]px/.test(mid.cssFirst), mid.cssFirst.trim());

  await page.mouse.move(cx + 60, cy, { steps: 6 });
  await sleep(80);
  await page.mouse.up();
  await waitFor(() => page.locator("#layout-state-chip").textContent().then((t) => t.includes("正式布局")), { label: "提交后回到正式布局" });

  const after = await editorState();
  check("松手有效调整已提交：col-1 = 260", after.layout.columns[0].value === 260, `got ${after.layout.columns[0].value}`);
  const cssAfter = await page.locator("#css-code").textContent();
  check("提交后生成 CSS 第一列为 260px", /grid-template-columns:\s*260px 168px 200px 168px;/.test(cssAfter));
  const computed = await page.locator("#grid-canvas").evaluate((el) => getComputedStyle(el).gridTemplateColumns);
  check("画布计算列宽与 CSS 一致（首列 260px）", computed.trim().startsWith("260px"), computed);
  check("标尺数值标签同步为 260", (await page.locator('#col-ruler .ruler-cell').first().locator(".ruler-value").textContent()).trim() === "260");
  check("撤销按钮可用（1 条历史）", await page.locator("#undo-btn").isEnabled());

  // 改变选择到页脚，然后撤销：必须同时恢复行列尺寸与提交时的选择（主内容）。
  await page.locator('#grid-canvas .grid-area[data-area-id="area-footer"]').click();
  await waitFor(() => page.locator('#grid-canvas .grid-area.is-selected').getAttribute("data-area-id").then((v) => v === "area-footer"), { label: "选中页脚" });
  await page.locator("#undo-btn").click();
  await waitFor(() => page.evaluate(() => window.gridAreaEditor.layout.columns[0].value === 200), { label: "撤销恢复列宽" });
  const afterUndo = await editorState();
  check("撤销恢复列宽 200", afterUndo.layout.columns[0].value === 200);
  check("撤销同时恢复选择到调整前的 area-main", afterUndo.selectedAreaId === "area-main", `selected=${afterUndo.selectedAreaId}`);
  check("DOM 选中态回到主内容", await page.locator('#grid-canvas .grid-area.is-selected').getAttribute("data-area-id") === "area-main");
  check("检查器读出主内容", (await page.locator("#selection-readout").textContent()).includes("main"));
  check("撤销后 CSS 回到初始列模板", /grid-template-columns:\s*200px 168px 200px 168px;/.test(await page.locator("#css-code").textContent()));
  check("撤销一次后历史为空、撤销按钮禁用", afterUndo.history === 0 && !(await page.locator("#undo-btn").isEnabled()));
  check("重做按钮可用", await page.locator("#redo-btn").isEnabled());

  // 行高拖拽同样产生一次可撤销调整。
  const row2 = page.locator('#row-ruler .ruler-handle[data-track-id="row-2"]');
  await dragHandle('#row-ruler .ruler-handle[data-track-id="row-2"]', 0, 40);
  const rowAfter = await editorState();
  check("行标尺拖拽提交 row-2 = 230", rowAfter.layout.rows[1].value === 230, `got ${rowAfter.layout.rows[1].value}`);
  check("CSS 行模板更新为 88px 230px 84px", /grid-template-rows:\s*88px 230px 84px;/.test(await page.locator("#css-code").textContent()));
  await page.keyboard.press("Control+z");
  await waitFor(() => page.evaluate(() => window.gridAreaEditor.layout.rows[1].value === 190), { label: "Ctrl+Z 恢复行高" });
  check("Ctrl+Z 撤销行高调整恢复 190", (await editorState()).layout.rows[1].value === 190);
}

// ---------- C. 区域重叠：实际冲突 + 回退配置 + 应用 + 撤销链 ----------
section("C. 区域重叠冲突与安全回退");
await page.reload({ waitUntil: "networkidle" });
await waitFor(() => page.locator("#grid-canvas .grid-area").count().then((n) => n === 5), { label: "重载后 5 区域" });
await page.locator("#demo-overlap-btn").click();
await waitFor(() => page.locator('#conflict-list li[data-conflict-code="AREA_OVERLAP"]').count().then((n) => n >= 1), { label: "重叠冲突出现" });

check("冲突计数为 1 个冲突", (await page.locator("#conflict-count").textContent()).trim() === "1 个冲突");
const overlapItem = page.locator('#conflict-list li[data-conflict-code="AREA_OVERLAP"]').first();
const overlapText = await overlapItem.textContent();
check("冲突信息点名两个区域 main 与 aside", overlapText.includes("main") && overlapText.includes("aside"), overlapText.slice(0, 120));
check("冲突信息给出具体单元格 C4R2", (await overlapItem.locator(".conflict-meta").textContent()).includes("C4R2"));
check("画布上两个区域标红 is-conflict", await page.locator("#grid-canvas .grid-area.is-conflict").count() >= 2);
check("冲突斜纹覆盖层可见", await page.locator('#grid-canvas .grid-area[data-area-id="area-main"] .conflict-overlay').isVisible());

check("回退配置卡片显示", await page.locator("#fallback-block").isVisible());
check("回退策略为单列堆叠", (await page.locator("#fallback-strategy").textContent()).includes("单列堆叠"));
const fbCss = await page.locator("#fallback-css").textContent();
check("回退 CSS 为 minmax 单列 + 逐行 placement", /grid-template-columns:\s*minmax\(\d+px, 1fr\);/.test(fbCss) && /grid-row:\s*5 \/ 6;/.test(fbCss));
check("回退预览渲染 5 个堆叠区域", await page.locator("#fallback-grid .fb-area").count() === 5);
const fbStyle = await page.locator("#fallback-css-style").textContent();
check("回退样式表与回退代码同源", fbStyle.trim() === fbCss.trim());

await page.locator("#apply-fallback-btn").click();
await waitFor(() => page.locator("#conflict-count").textContent().then((t) => t.includes("0 个冲突")), { label: "应用回退后无冲突" });
const fbState = await editorState();
check("应用回退后布局为 1 列 5 行", fbState.layout.columns.length === 1 && fbState.layout.rows.length === 5);
check("回退后无冲突列表且回退卡隐藏", await page.locator("#conflict-list li").count() === 0 && !(await page.locator("#fallback-block").isVisible()));
check("主画布仍为 5 个区域且使用回退 CSS", await page.locator("#grid-canvas .grid-area").count() === 5 && /minmax\(\d+px, 1fr\)/.test(await page.locator("#css-code").textContent()));

await page.locator("#undo-btn").click();
await waitFor(() => page.locator('#conflict-list li[data-conflict-code="AREA_OVERLAP"]').count().then((n) => n >= 1), { label: "撤销回退恢复重叠布局" });
check("撤销回退后重叠冲突重现（恢复到演练布局）", (await page.locator("#conflict-count").textContent()).includes("1 个冲突"));
await page.locator("#undo-btn").click();
await waitFor(() => page.locator("#conflict-count").textContent().then((t) => t.includes("0 个冲突")), { label: "再次撤销恢复默认" });
check("再次撤销恢复默认合法布局", await page.locator("#grid-canvas .grid-area").count() === 5 && await page.locator("#conflict-empty").isVisible());

// ---------- D. 最小尺寸不足 ----------
section("D. 最小尺寸不足：实际缺口与夹紧回退");
await page.locator("#demo-min-size-btn").click();
await waitFor(() => page.locator('#conflict-list li[data-conflict-code="TRACK_MIN_SIZE"]').count().then((n) => n >= 2), { label: "轨道最小冲突" });
const trackMeta = await page.locator('#conflict-list li[data-conflict-code="TRACK_MIN_SIZE"]').first().locator(".conflict-meta").textContent();
check("轨道冲突给出实际 48px / 最小 96px", trackMeta.includes("48") && trackMeta.includes("96"), trackMeta);
check("同时报告区域最小尺寸冲突", await page.locator('#conflict-list li[data-conflict-code="AREA_MIN_SIZE"]').count() >= 3);
const minCount = Number((await page.locator("#conflict-count").textContent()).match(/\d+/)?.[0] || 0);
check("冲突总数 >= 5（2 轨道 + 多个区域）", minCount >= 5, `count=${minCount}`);
check("最小尺寸场景回退策略为夹紧保留排布", (await page.locator("#fallback-strategy").textContent()).includes("夹紧"));
await page.locator("#apply-fallback-btn").click();
await waitFor(() => page.locator("#conflict-count").textContent().then((t) => t.includes("0 个冲突")), { label: "夹紧回退生效" });
const minFixed = await editorState();
check("回退后 col-2 夹紧到 >=96", minFixed.layout.columns[1].value >= 96, `col2=${minFixed.layout.columns[1].value}`);
check("回退后 row-2 夹紧到 >=120", minFixed.layout.rows[1].value >= 120, `row2=${minFixed.layout.rows[1].value}`);
check("回退后仍保留 4 列 3 行排布", minFixed.layout.columns.length === 4 && minFixed.layout.rows.length === 3);
await page.locator("#undo-btn").click();
await waitFor(() => page.evaluate(() => window.gridAreaEditor.layout.columns[1].value === 48), { label: "撤销恢复最小冲突布局" });
check("撤销恢复演练的不足尺寸 48", (await editorState()).layout.columns[1].value === 48);

// ---------- E. 拖拽区域跨度制造重叠：无效预览不覆盖正式 ----------
section("E. 跨度拖拽预览 / 待处理冲突 / 放弃与应用回退");
await page.reload({ waitUntil: "networkidle" });
await waitFor(() => page.locator("#grid-canvas .grid-area").count().then((n) => n === 5), { label: "重载" });
const mainColSpan = '#grid-canvas .grid-area[data-area-id="area-main"] .area-span-handle[data-span-axis="column"]';

// 第一次跨度拖拽：向右吸附到第 5 条线，覆盖辅助栏 -> 无效预览进入待处理。
await dragHandle(mainColSpan, 200, 0, { steps: 16 });
await waitFor(() => page.locator("#pending-bar").isVisible().catch(() => false), { timeout: 6000, label: "跨度拖拽进入待处理" });
check("无效跨度松手后显示待处理冲突条", await page.locator("#pending-bar").isVisible());
check("chip 标明预览未覆盖正式布局", (await page.locator("#layout-state-chip").textContent()).includes("未覆盖正式布局"));
const pending = await editorState();
check("正式布局未被拖动覆盖（main colEnd=4）且存在 pendingDraft",
  pending.layout.areas.find((a) => a.id === "area-main").colEnd === 4 && pending.pending === true);
check("冲突面板报告重叠（跨度吸附导致）", await page.locator('#conflict-list li[data-conflict-code="AREA_OVERLAP"]').count() === 1);

const cancelled = await clickIfVisible("#cancel-draft-btn");
check("点击放弃预览按钮成功", cancelled);
await sleep(150);
check("放弃预览后待处理条消失、冲突清空", !(await page.locator("#pending-bar").isVisible()) && (await page.locator("#conflict-count").textContent()).includes("0 个冲突"));
check("放弃后正式布局 main colEnd=4", (await editorState()).layout.areas.find((a) => a.id === "area-main").colEnd === 4);

// 再来一次，这次直接从待处理条应用回退。
await dragHandle(mainColSpan, 200, 0, { steps: 16 });
await waitFor(() => page.locator("#pending-bar").isVisible().catch(() => false), { timeout: 6000, label: "第二次跨度拖拽进入待处理" });
const applied = await clickIfVisible("#pending-apply-fallback-btn");
check("点击待处理条的应用回退按钮成功", applied);
await waitFor(() => page.locator("#conflict-count").textContent().then((t) => t.includes("0 个冲突")), { label: "待处理回退应用成功" });
const fb2 = await editorState();
check("待处理预览经回退提交为 1 列堆叠", fb2.layout.columns.length === 1 && fb2.pending === false);
await page.locator("#undo-btn").click();
await waitFor(() => page.evaluate(() => window.gridAreaEditor.layout.columns.length === 4), { label: "撤销回退恢复默认多列" });
check("撤销回退后恢复默认 4 列布局", (await editorState()).layout.columns.length === 4);

// ---------- F. 能力不支持 -> 清晰静态方案 ----------
section("F. 浏览器不支持 Grid 的静态回退方案");
await page.locator("#capability-mode").selectOption("force-grid-unsupported");
await waitFor(() => page.locator("#static-fallback").isVisible(), { label: "静态方案显示" });
check("静态方案区块可见", await page.locator("#static-fallback").isVisible());
check("可视化工作区隐藏", await page.locator("#editor-workspace").isHidden());
check("能力徽标切换为 static", await page.locator("#capability-badge").getAttribute("data-capability") === "static");
check("静态原因说明非空（含能力/模拟）", (await page.locator("#static-reason").textContent()).length > 5);
check("静态区域卡片 5 张且带稳定 data-area-id", await page.locator("#static-regions .static-region-card").count() === 5 &&
  await page.locator('#static-regions .static-region-card[data-area-id="area-main"]').count() === 1);
const mainCard = await page.locator('#static-regions .static-region-card[data-area-id="area-main"]').textContent();
check("静态卡片给出位置与跨度（跨 2 列 × 1 行）", mainCard.includes("列线 2–4") && mainCard.includes("跨 2 列 × 1 行"), mainCard.replace(/\s+/g, " ").slice(0, 160));
check("轨道表 7 行（4 列 + 3 行）", await page.locator("#static-tracks tbody tr").count() === 7);
const staticCss = await page.locator("#static-css").textContent();
check("静态 CSS 含 grid-template 与区域规则", /grid-template-columns:\s*200px 168px 200px 168px;/.test(staticCss) && staticCss.includes(".area-main"));
await page.locator("#static-back-btn").click();
await waitFor(() => page.locator("#editor-workspace").isVisible(), { label: "返回编辑器" });
check("返回后可视化编辑器恢复", await page.locator("#static-fallback").isHidden() && await page.locator("#grid-canvas .grid-area").count() === 5);
check("能力选择回到 auto", await page.locator("#capability-mode").inputValue() === "auto");

// ---------- G. Grid 区域隐藏/恢复 → 暂存选择 → Go 流程轮次 ----------
section("G. 区域恢复可见后先暂存选择，再进入新一轮（Go 代理）");
await page.reload({ waitUntil: "networkidle" });
await waitFor(() => page.locator("#grid-canvas .grid-area").count().then((n) => n === 5), { label: "重载" });
await page.locator('#area-list button[data-area-id="area-aside"]').click();
await waitFor(() => page.locator('#grid-canvas .grid-area.is-selected').getAttribute("data-area-id").then((v) => v === "area-aside"), { label: "选中辅助栏" });

await page.locator("#toggle-grid-visibility-btn").click();
await sleep(150);
check("隐藏后画布滚动区隐藏", await page.locator("#stage-scroll").isHidden());
check("隐藏占位提示可见且含恢复按钮", await page.locator("#grid-hidden-placeholder").isVisible() && await page.locator("#restore-grid-btn").isVisible());
check("切换按钮文案变为恢复 Grid 区域", (await page.locator("#toggle-grid-visibility-btn").textContent()).includes("恢复 Grid 区域"));

await page.locator("#restore-grid-btn").click();
await sleep(200);
check("恢复后画布可见、占位隐藏", await page.locator("#stage-scroll").isVisible() && await page.locator("#grid-hidden-placeholder").isHidden());
check("恢复后立即暂存当前选择（has-stash=true）", await page.locator("#selection-stash").getAttribute("data-has-stash") === "true");
check("暂存内容为 aside / area-aside", (await page.locator("#stash-area-name").textContent()).trim() === "aside" && (await page.locator("#stash-area-id").textContent()).includes("area-aside"));

await page.locator("#load-round-btn").click();
await waitFor(() => page.locator("#flow-round-label").textContent().then((t) => t.includes("第 1 轮 · 经典五区")), { label: "第 1 轮载入" });
check("载入后状态为 ok", (await page.locator("#flow-status-dot").getAttribute("data-status")) === "ok");
check("流程元数据面板含 requestId", (await page.locator("#flow-meta").textContent()).includes("requestId: req-"));
check("载入前暂存原因记录为 after-restore-before-round", (await page.locator("#stash-meta").textContent()).includes("after-restore-before-round"));
check("第 1 轮后按稳定身份恢复选择 area-aside", await page.locator('#grid-canvas .grid-area.is-selected').getAttribute("data-area-id") === "area-aside");

const logTexts = await page.locator("#flow-log li").allTextContents();
const idxStash = logTexts.findIndex((t) => t.includes("after-restore-before-round"));
const idxRequest = logTexts.findIndex((t) => t.includes("GET /api/grid-flow/round?round=1"));
const idxSuccess = logTexts.findIndex((t) => t.includes("新一轮数据进入 Grid 区域：经典五区"));
check("日志顺序：暂存选择 → 代理请求 → 数据进入", idxStash >= 0 && idxRequest > idxStash && idxSuccess > idxRequest,
  `stash=${idxStash} request=${idxRequest} success=${idxSuccess}`);

await page.locator("#load-round-btn").click();
await waitFor(() => page.locator("#flow-round-label").textContent().then((t) => t.includes("第 2 轮 · 侧栏控制台")), { label: "第 2 轮载入" });
check("第 2 轮为 4 区域（topbar/nav/panel-a/panel-b）", await page.locator("#grid-canvas .grid-area").count() === 4 &&
  (await page.locator("#css-code").textContent()).includes("area-topbar"));
check("暂存身份在新轮次不存在时回退选择首个区域 topbar", await page.locator('#grid-canvas .grid-area.is-selected').getAttribute("data-area-id") === "area-topbar");
check("日志记录选择回退", (await page.locator("#flow-log").textContent()).includes("不存在"));

// ---------- H. Go 代理失败响应在流程中的 UI 呈现与重试 ----------
section("H. Go 代理失败响应（元数据保留 / 布局不被覆盖 / 可重试）");
await page.locator("#fail-mode").selectOption("bad-gateway");
await page.locator("#set-failure-btn").click();
await waitFor(() => page.locator("#failure-mode-label").textContent().then((t) => t.includes("bad-gateway")), { label: "故障开关生效" });

await page.locator("#load-round-btn").click();
await waitFor(() => page.locator("#flow-error").isVisible(), { label: "失败响应面板出现" });
check("失败错误码展示", (await page.locator("#flow-error-code").textContent()).trim() === "GRID_FLOW_UPSTREAM_BAD_GATEWAY");
check("失败中文 message 展示", (await page.locator("#flow-error-message").textContent()).includes("502"));
const errorMeta = await page.locator("#flow-error-meta").textContent();
check("失败元数据保留 requestId/流程/轮次/HTTP/可重试",
  errorMeta.includes("请求 ID：req-") && errorMeta.includes("grid-region-flow") && errorMeta.includes("轮次：3") &&
  errorMeta.includes("HTTP 状态：502") && errorMeta.includes("可重试：是"), errorMeta.replace(/\n/g, " | "));
check("失败状态点为 error", await page.locator("#flow-status-dot").getAttribute("data-status") === "error");
check("失败时正式布局保持第 2 轮 4 区域不被覆盖", await page.locator("#grid-canvas .grid-area").count() === 4 &&
  (await page.locator("#css-code").textContent()).includes("area-nav"));
check("流程日志记录失败码", (await page.locator("#flow-log").textContent()).includes("GRID_FLOW_UPSTREAM_BAD_GATEWAY"));

const metaBeforeRetry = await page.locator("#flow-error-meta").textContent();
await page.locator("#retry-round-btn").click();
await waitFor(() => page.locator("#flow-error-meta").textContent().then((t) =>
  t.includes("请求 ID：req-") && t !== metaBeforeRetry), { label: "重试返回新的失败响应" });
check("重试在故障未清除时仍返回失败且保留元数据",
  await page.locator("#flow-error").isVisible() &&
  (await page.locator("#flow-error-code").textContent()).trim() === "GRID_FLOW_UPSTREAM_BAD_GATEWAY");

await page.locator("#clear-failure-btn").click();
await waitFor(() => page.locator("#failure-mode-label").textContent().then((t) => t.includes("none")), { label: "故障清除" });
await page.locator("#retry-round-btn").click();
await waitFor(() => page.locator("#flow-error").isHidden().then((hidden) => hidden && page.locator("#flow-round-label").textContent().then((t) => t.includes("第 3 轮 · 仪表盘网格"))), { label: "重试成功载入第 3 轮" });
check("清除故障后重试成功：第 3 轮 5 区域", await page.locator("#grid-canvas .grid-area").count() === 5);
check("第 3 轮布局无冲突", (await page.locator("#conflict-count").textContent()).includes("0 个冲突"));

// ---------- I. 控制台健康与收尾 ----------
section("I. 浏览器控制台健康");
await sleep(300);
check("无未捕获 pageerror", pageErrors.length === 0, pageErrors.join(" | "));
check("无业务 JS console error（注入的 502 网络日志除外）", consoleErrors.length === 0, consoleErrors.slice(0, 5).join(" | "));
check("浏览器观测到 Go 代理注入的失败响应（502 资源日志 ≥2）", expectedNetworkFailures.length >= 2, `count=${expectedNetworkFailures.length}`);

await browser.close();

console.log(`\n========================================`);
console.log(`Grid Area Editor E2E: ${passes} passed, ${failures} failed`);
console.log(`BASE=${BASE}`);
console.log(`========================================`);
process.exit(failures === 0 ? 0 : 1);

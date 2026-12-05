/* Playwright end-to-end smoke for the density console.
 * Usage: node scripts/smoke.cjs [baseUrl]
 * Resolves playwright from the project or the shared /home/hj/pwtest install.
 */
"use strict";

const fs = require("fs");
const path = require("path");

let chromium;
try {
  ({ chromium } = require("playwright"));
} catch (_) {
  ({ chromium } = require("/home/hj/pwtest/node_modules/playwright"));
}

const BASE = process.env.BASE_URL || process.argv[2] || "http://127.0.0.1:18047";
const CHROME = process.env.PLAYWRIGHT_CHROME ||
  "/home/hj/.cache/ms-playwright/chromium-1255/chrome-linux64/chrome";
const MIN_TARGET = 44;
const failures = [];
const checks = [];

function check(name, cond, detail) {
  checks.push({ name, ok: !!cond, detail: detail || "" });
  console.log(`${cond ? "PASS" : "FAIL"}  ${name}${detail ? "  — " + detail : ""}`);
  if (!cond) failures.push(name + (detail ? " (" + detail + ")" : ""));
}

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

async function apiFetch(page, method, url, body) {
  return page.evaluate(async ({ method, url, body }) => {
    const resp = await fetch(url, {
      method,
      headers: body ? { "Content-Type": "application/json" } : {},
      body: body ? JSON.stringify(body) : undefined,
    });
    const text = await resp.text();
    let json = null;
    try { json = text ? JSON.parse(text) : null; } catch (_) { json = { raw: text }; }
    return { status: resp.status, json };
  }, { method, url, body });
}

async function setRange(page, id, value) {
  await page.locator("#" + id).evaluate((el, v) => {
    el.value = String(v);
    el.dispatchEvent(new Event("input", { bubbles: true }));
  }, value);
  await sleep(700); // let the debounced custom submit settle
}

async function touchTargetAudit(page, label) {
  const result = await page.evaluate((min) => {
    const out = [];
    let total = 0;
    const nodes = document.querySelectorAll(
      'button, [role="checkbox"], [role="switch"], a[href], input, select'
    );
    for (const el of nodes) {
      if (el.closest("[hidden]")) continue;
      const rect = el.getBoundingClientRect();
      if (rect.width === 0 && rect.height === 0) continue;
      // The custom switch checkbox is visually replaced by its 44px label.
      if (el.id === "feed-toggle") continue;
      const cs = getComputedStyle(el);
      if (cs.visibility === "hidden" || cs.display === "none") continue;
      total++;
      if (rect.width < min - 0.5 || rect.height < min - 0.5) {
        out.push({ tag: el.tagName, id: el.id, cls: el.className && el.className.baseVal !== undefined ? el.className.baseVal : String(el.className), w: Math.round(rect.width * 10) / 10, h: Math.round(rect.height * 10) / 10 });
      }
    }
    return { bad: out, total };
  }, MIN_TARGET);
  check(label + "：所有可见交互元素命中盒 ≥ " + MIN_TARGET + "px", result.bad.length === 0,
    result.bad.length ? JSON.stringify(result.bad.slice(0, 8)) : result.total + " interactive elements audited");
  return result.bad;
}

async function scrollAnchorRowToTop(page, rowId, offset) {
  await page.evaluate(({ rowId, offset }) => {
    const sc = document.querySelector("#item-list");
    const el = sc.querySelector('.row[data-id="' + rowId + '"]');
    const sr = sc.getBoundingClientRect();
    const er = el.getBoundingClientRect();
    sc.scrollTop += (er.top - sr.top) - offset;
  }, { rowId, offset });
  await sleep(60);
}

async function scenarioInitialAndTargets(page) {
  const mode = await page.evaluate(() => document.getElementById("app").dataset.density);
  check("初始密度为标准档", mode === "standard", "data-density=" + mode);
  const rowCount = await page.locator("#item-list .row[data-id]").count();
  check("列表渲染 ≥ 40 行", rowCount >= 40, "rows=" + rowCount);
  const rowHeight = await page.evaluate(() =>
    getComputedStyle(document.getElementById("app")).getPropertyValue("--row-h").trim());
  check("标准档行高令牌为 48px", rowHeight === "48px", rowHeight);
  await touchTargetAudit(page, "标准档");
}

async function scenarioPreserveAcrossDensity(page) {
  // Select T-1003 and expand T-1005.
  await page.locator('.row[data-id="T-1003"] .row-check').click();
  await page.waitForFunction(() => window.__DC.getState().selected.includes("T-1003"));
  check("选择 T-1003 生效", await page.locator('.row[data-id="T-1003"]').evaluate((el) => el.classList.contains("is-selected")));
  check("选择计数条出现", await page.locator("#bulk-bar").isVisible());

  await page.locator('.row[data-id="T-1005"] .expand-btn').click();
  await page.waitForFunction(() => window.__DC.getState().expanded.includes("T-1005"));
  const detailVisible = await page.locator('#detail-T-1005').isVisible();
  const ariaExpanded = await page.locator('.row[data-id="T-1005"] .expand-btn').getAttribute("aria-expanded");
  check("展开 T-1005 明细可见", detailVisible && ariaExpanded === "true");

  // Place T-1020 at the top of the scroll viewport and remember its anchor.
  await scrollAnchorRowToTop(page, "T-1020", 4);
  const before = await page.evaluate(() => window.__DC.captureAnchor());
  check("滚动锚点识别为 T-1020", before.id === "T-1020", JSON.stringify(before));

  // Switch to compact.
  await page.locator('.preset-btn[data-preset="compact"]').click();
  await page.waitForFunction(() => window.__DC.getState().mode === "compact");
  await sleep(250);
  const compactRowH = await page.evaluate(() =>
    getComputedStyle(document.getElementById("app")).getPropertyValue("--row-h").trim());
  check("紧凑档行高令牌为 40px", compactRowH === "40px", compactRowH);
  check("紧凑档预设按钮 aria-pressed", await page.locator('.preset-btn[data-preset="compact"]').getAttribute("aria-pressed") === "true");

  const stCompact = await page.evaluate(() => window.__DC.getState());
  check("紧凑切换后选择仍保留 T-1003", stCompact.selected.includes("T-1003"), JSON.stringify(stCompact.selected));
  check("紧凑切换后展开项仍保留 T-1005", stCompact.expanded.includes("T-1005"), JSON.stringify(stCompact.expanded));
  check("紧凑切换后展开明细仍可见", await page.locator('#detail-T-1005').isVisible());
  check("紧凑切换后选中行样式仍在", await page.locator('.row[data-id="T-1003"]').evaluate((el) => el.classList.contains("is-selected")));
  check("批量操作条仍显示 1 项", (await page.locator("#selected-count").textContent()) === "1");

  const afterCompact = await page.evaluate(() => window.__DC.captureAnchor());
  const anchorDelta = Math.abs((afterCompact.offset || 0) - (before.offset || 0));
  check("紧凑切换后滚动锚点不跳离 T-1020", afterCompact.id === before.id && anchorDelta <= 4,
    `before=${before.id}@${before.offset.toFixed(1)} after=${afterCompact.id}@${(afterCompact.offset || 0).toFixed(1)} delta=${anchorDelta.toFixed(1)}`);
  await touchTargetAudit(page, "紧凑档");

  // Cycle through relaxed and back to standard, re-checking the anchor each time.
  for (const preset of ["relaxed", "standard"]) {
    const snapBefore = await page.evaluate(() => window.__DC.captureAnchor());
    await page.locator('.preset-btn[data-preset="' + preset + '"]').click();
    await page.waitForFunction((p) => window.__DC.getState().mode === p, preset);
    await sleep(200);
    const snapAfter = await page.evaluate(() => window.__DC.captureAnchor());
    const delta = Math.abs((snapAfter.offset || 0) - (snapBefore.offset || 0));
    check(`切换到${preset}后锚点稳定`, snapAfter.id === snapBefore.id && delta <= 4,
      `${snapBefore.id} -> ${snapAfter.id} delta=${delta.toFixed(1)}`);
    const st = await page.evaluate(() => window.__DC.getState());
    check(`切换到${preset}后选择/展开保持`, st.selected.includes("T-1003") && st.expanded.includes("T-1005"));
  }
}

async function scenarioCustomSeparationAndReset(page) {
  await setRange(page, "slider-rowHeight", 42);
  await setRange(page, "slider-spacing", 10);
  await setRange(page, "slider-iconSize", 17);
  await setRange(page, "slider-fontSize", 13.5);
  await page.waitForFunction(() => window.__DC.getState().mode === "custom");
  check("拖动滑块进入自定义档", await page.locator("#app").getAttribute("data-density") === "custom");
  check("自定义面板激活态", await page.locator("#custom-panel").getAttribute("data-active") === "true");
  const badgeVisible = await page.locator("#custom-badge").isVisible();
  const badgeText = (await page.locator("#custom-badge").textContent()) || "";
  check("自定义徽标可见且显示尺寸", badgeVisible && badgeText.includes("42"), badgeText.trim());
  const badgeColor = await page.locator("#custom-badge").evaluate((el) => getComputedStyle(el).backgroundColor);
  check("自定义徽标使用区别于预设的紫色", badgeColor.replace(/\s/g, "") === "rgb(124,58,237)", badgeColor);

  const customStored = await page.evaluate(() => JSON.parse(localStorage.getItem("density-console:custom:v1") || "null"));
  const presetStored = await page.evaluate(() => JSON.parse(localStorage.getItem("density-console:preset:v1") || "null"));
  check("自定义尺寸独立记录", customStored && customStored.tokens && customStored.tokens.rowHeight === 42, JSON.stringify(customStored));
  check("预设来源记录独立存在且为 standard", presetStored && presetStored.preset === "standard", JSON.stringify(presetStored));

  // Wait for the debounced custom change to be applied server-side.
  await page.waitForFunction(async () => {
    const r = await fetch("/api/density/state");
    const d = await r.json();
    return d.custom && d.custom.tokens && d.custom.tokens.rowHeight === 42;
  }, null, { timeout: 8000 });
  check("服务端独立保存 custom 记录", true);

  // Reset preset source only: custom must survive.
  await page.locator("#reset-preset").click();
  await page.waitForFunction(() => window.__DC.getState().mode === "standard");
  await sleep(300);
  const customAfterPresetReset = await page.evaluate(() => localStorage.getItem("density-console:custom:v1"));
  const presetAfterReset = await page.evaluate(() => JSON.parse(localStorage.getItem("density-console:preset:v1") || "null"));
  check("重置档位后自定义记录仍在", !!customAfterPresetReset && customAfterPresetReset.includes('"rowHeight":42'));
  check("重置档位后预设回到 standard", presetAfterReset && presetAfterReset.preset === "standard");
  check("重置档位后自定义徽标仍可恢复", await page.locator("#custom-badge").isVisible());
  const serverCustomSurvives = await apiFetch(page, "GET", "/api/density/state");
  check("服务端自定义记录未被预设重置清除", !!(serverCustomSurvives.json.custom && serverCustomSurvives.json.custom.tokens.rowHeight === 42));

  // Reset custom source only: preset record untouched.
  await page.locator("#reset-custom").click();
  await sleep(500);
  const customAfterCustomReset = await page.evaluate(() => localStorage.getItem("density-console:custom:v1"));
  const presetAfterCustomReset = await page.evaluate(() => JSON.parse(localStorage.getItem("density-console:preset:v1") || "null"));
  check("清除自定义后 custom 存储为空", customAfterCustomReset === null, String(customAfterCustomReset));
  check("清除自定义后预设记录仍为 standard", presetAfterCustomReset && presetAfterCustomReset.preset === "standard");
  check("清除自定义后徽标隐藏", !(await page.locator("#custom-badge").isVisible()));
  const serverAfterCustomReset = await apiFetch(page, "GET", "/api/density/state");
  check("服务端 custom 记录已清除", serverAfterCustomReset.json.custom == null);
}

async function scenarioAsyncInsertAnchor(page) {
  await scrollAnchorRowToTop(page, "T-1025", 4);
  const before = await page.evaluate(() => window.__DC.captureAnchor());
  check("插入前锚点为 T-1025", before.id === "T-1025", JSON.stringify(before));

  const beforeCount = await page.locator("#item-list .row[data-id]").count();
  await page.locator("#insert-btn").click();
  await page.waitForFunction((n) => document.querySelectorAll('#item-list .row[data-id]').length >= n + 3, beforeCount, { timeout: 8000 });
  await sleep(450); // allow double-rAF anchor correction
  const after = await page.evaluate(() => window.__DC.captureAnchor());
  const delta = Math.abs((after.offset || 0) - (before.offset || 0));
  check("异步插入后锚点不跳离 T-1025", after.id === before.id && delta <= 4,
    `before=${before.id}@${before.offset.toFixed(1)} after=${after.id}@${(after.offset || 0).toFixed(1)} delta=${delta.toFixed(1)}`);
  const anchorVisible = await page.locator('.row[data-id="T-1025"]').isVisible();
  check("锚点行 T-1025 仍在视口", anchorVisible);
  const newRows = await page.locator('#item-list .row[data-id^="T-20"]').count();
  check("新插入的后台工单行存在", newRows >= 3, "newRows=" + newRows);

  // Background feed toggle inserts periodically with the same anchor safety.
  await scrollAnchorRowToTop(page, "T-1030", 4);
  const feedBefore = await page.evaluate(() => window.__DC.captureAnchor());
  await page.locator("label.feed-switch").click();
  await page.waitForFunction(() => window.__DC.getState().feed === true);
  await sleep(3100);
  await page.locator("label.feed-switch").click();
  await page.waitForFunction(() => window.__DC.getState().feed === false);
  const feedAfter = await page.evaluate(() => window.__DC.captureAnchor());
  const feedDelta = Math.abs((feedAfter.offset || 0) - (feedBefore.offset || 0));
  check("后台同步定时插入后锚点稳定", feedAfter.id === feedBefore.id && feedDelta <= 6,
    `${feedBefore.id} -> ${feedAfter.id} delta=${feedDelta.toFixed(1)}`);
}

async function scenarioQueueRecovery(page) {
  await page.locator("#regulator-open").click();
  await page.waitForSelector("#regulator-drawer:not([hidden])");
  check("调节器抽屉可打开", await page.locator("#regulator-drawer").isVisible());
  const depCount = await page.locator("#dep-list .dep-toggle").count();
  check("依赖开关列出 3 个依赖", depCount === 3, "depCount=" + depCount);

  // Simulate missing custom-store dependency from the diagnostics UI.
  await page.locator('.dep-toggle[data-dep="custom-store"]').click();
  await page.waitForFunction(() => {
    const btn = document.querySelector('.dep-toggle[data-dep="custom-store"]');
    return btn && btn.getAttribute("aria-checked") === "false";
  });
  const depOff = await page.locator('.dep-toggle[data-dep="custom-store"]').getAttribute("aria-checked");
  check("custom-store 依赖可标记为缺失", depOff === "false", "aria-checked=" + depOff);

  // Submit a custom adjustment that requires the missing dependency.
  const queued = await apiFetch(page, "POST", "/api/density/changes", {
    kind: "custom",
    tokens: { rowHeight: 44, spacing: 11, iconSize: 18, fontSize: 14 },
    requires: ["custom-store"],
  });
  check("依赖缺失时接口返回 202 待定", queued.status === 202 && queued.json.status === "pending" && queued.json.retryable === true,
    "status=" + queued.status);
  const queueId = queued.json.queueId;
  await page.evaluate(() => window.__DC.refreshQueue());
  await page.waitForSelector('#queue-items .queue-item[data-status="pending"] [data-retry-id]', { timeout: 5000 });
  check("队列面板渲染待定条目与重试按钮", await page.locator(`[data-retry-id="${queueId}"]`).isVisible());
  check("顶栏队列徽标计数", (await page.locator("#queue-badge").textContent()) === "1");

  // Retry while dependency still missing -> stays pending.
  await page.locator(`[data-retry-id="${queueId}"]`).click();
  await sleep(600);
  const stillPending = await apiFetch(page, "GET", "/api/density/queue");
  check("依赖未恢复时本地重试仍保留待定",
    stillPending.json.items.some((q) => q.id === queueId && q.status === "pending" && q.attempts >= 1));

  // Restore the dependency and retry from the UI.
  await page.locator('.dep-toggle[data-dep="custom-store"]').click();
  await page.waitForFunction(() => {
    const btn = document.querySelector('.dep-toggle[data-dep="custom-store"]');
    return btn && btn.getAttribute("aria-checked") === "true";
  });
  await page.locator(`[data-retry-id="${queueId}"]`).click();
  await page.waitForFunction((id) => !window.__DC.getState().queue.some((q) => q.id === id), queueId, { timeout: 5000 });
  check("依赖恢复后 UI 重试使条目生效并出队", true);

  // Recovery ordering: a newer pending modification blocks restoring an old revision.
  const base = await apiFetch(page, "POST", "/api/density/changes", { kind: "preset", preset: "relaxed" });
  const oldRev = base.json.revision;
  await apiFetch(page, "POST", "/api/density/dependencies", { name: "smoke-dep", ready: false });
  const blocker = await apiFetch(page, "POST", "/api/density/changes", {
    kind: "apply", preset: "compact", requires: ["smoke-dep"],
  });
  check("构造较新待定修改", blocker.status === 202 && blocker.json.status === "pending");

  const blocked = await apiFetch(page, "POST", "/api/density/recover", { restoreRevision: oldRev });
  check("恢复旧版被 409 拦截", blocked.status === 409 && blocked.json.code === "newer_changes_unprocessed",
    "status=" + blocked.status + " code=" + blocked.json.code);
  check("拦截响应给出 blockedBy", Array.isArray(blocked.json.blockedBy) && blocked.json.blockedBy.includes(blocker.json.changeId));

  // The drawer recovery button renders the blocked report.
  await page.locator("#recover-rev").evaluate((el, v) => { el.value = String(v); }, oldRev);
  await page.locator("#recover-run").click();
  await page.waitForSelector("#recover-report.is-blocked", { timeout: 5000 });
  const reportText = await page.locator("#recover-report").textContent();
  check("抽屉恢复报告展示拦截原因", reportText.includes("newer_changes_unprocessed") && reportText.includes(blocker.json.changeId));

  // Process the newer modification, then recovery may restore the old snapshot.
  await apiFetch(page, "POST", "/api/density/dependencies", { name: "smoke-dep", ready: true });
  const recovered = await apiFetch(page, "POST", "/api/density/recover", { restoreRevision: oldRev });
  check("较新修改处理后恢复成功", recovered.status === 200 && recovered.json.restored === true && recovered.json.newRevision > oldRev,
    "status=" + recovered.status + " restored=" + recovered.json.restored);
  check("恢复后状态回到旧档令牌", recovered.json.state && recovered.json.state.active === "relaxed");
  await page.evaluate(() => window.__DC.refreshQueue());
  await page.locator("#drawer-close").click();
  await page.waitForFunction(() => document.getElementById("regulator-drawer").hidden === true);
  check("抽屉可关闭并归还焦点", await page.locator("#regulator-open").evaluate((el) => document.activeElement === el));
}

async function scenarioKeyboardFocus(page) {
  await page.locator('.preset-btn[data-preset="relaxed"]').focus();
  await page.keyboard.press("Enter");
  await page.waitForFunction(() => window.__DC.getState().mode === "relaxed");
  const activePreset = await page.evaluate(() => document.activeElement && document.activeElement.dataset && document.activeElement.dataset.preset);
  check("键盘切换密度后焦点留在档位控件", activePreset === "relaxed", "active=" + activePreset);
  await page.locator('.preset-btn[data-preset="standard"]').click();
  await page.waitForFunction(() => window.__DC.getState().mode === "standard");
}

async function run() {
  const browser = await chromium.launch({
    headless: true,
    executablePath: fs.existsSync(CHROME) ? CHROME : undefined,
    args: ["--no-sandbox", "--disable-dev-shm-usage"],
  });
  const context = await browser.newContext({ viewport: { width: 1440, height: 960 } });
  const page = await context.newPage();
  const pageErrors = [];
  page.on("pageerror", (err) => pageErrors.push(String(err)));
  page.on("console", (msg) => {
    if (msg.type() !== "error") return;
    const text = msg.text();
    // Negative-path checks intentionally trigger HTTP 409/404 responses; the
    // browser logs those resource failures as console errors. Uncaught page
    // exceptions are captured separately via pageerror.
    if (/Failed to load resource/i.test(text)) return;
    pageErrors.push("console.error: " + text);
  });

  await page.goto(BASE + "/", { waitUntil: "networkidle" });
  await page.waitForSelector("#item-list .row[data-id]", { timeout: 10000 });
  await page.waitForFunction(() => window.__DC && window.__DC.getState().items >= 40, null, { timeout: 8000 });
  await sleep(300);

  await scenarioInitialAndTargets(page);
  await scenarioPreserveAcrossDensity(page);
  await scenarioCustomSeparationAndReset(page);
  await scenarioAsyncInsertAnchor(page);
  await scenarioQueueRecovery(page);
  await scenarioKeyboardFocus(page);

  await page.screenshot({ path: "/tmp/density-smoke.png", fullPage: false });
  check("无前端 JS 错误", pageErrors.length === 0, pageErrors.slice(0, 3).join(" | "));

  await browser.close();
  console.log("\n==== smoke summary: " + checks.filter((c) => c.ok).length + "/" + checks.length + " passed ====");
  if (failures.length) {
    console.error("FAILED:\n - " + failures.join("\n - "));
    process.exitCode = 1;
  }
}

run().catch((err) => { console.error("smoke crashed:", err); process.exit(1); });

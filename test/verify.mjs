// End-to-end verification for the container-query card orchestrator.
// Runs against a server that serves web/ and the Go mock API (same origin).
//
//   BASE=http://127.0.0.1:18043 node test/verify.mjs
//
// The check list mirrors the task acceptance contract: no global breakpoints,
// container-width layout modes, stable identity across layout/density/target
// switches, late media/font re-measurement, stale-generation isolation and
// locked per-target snapshots.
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
      if (existsSync(candidate)) {
        return require(candidate).chromium;
      }
    }
    throw new Error("playwright not found");
  }
}

const CHROME_CANDIDATES = [
  "/home/hj/.cache/ms-playwright/chromium-1255/chrome-linux64/chrome",
  "/home/hj/.cache/ms-playwright/chromium-1234/chrome-linux64/chrome",
  "/home/hj/.cache/puppeteer/chrome/linux-157.0.8103.50/chrome-linux64/chrome",
];

const BASE = process.env.BASE || "http://127.0.0.1:18041";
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
page.on("pageerror", (error) => pageErrors.push(String(error && error.message ? error.message : error)));
page.on("console", (message) => {
  if (message.type() === "error") consoleErrors.push(message.text());
});

async function state() {
  return page.evaluate(() => window.cardOrchestrators.primary.getState());
}
async function setOuterWidth(value) {
  await page.evaluate((width) => {
    const range = document.getElementById("width-range");
    range.value = String(width);
    range.dispatchEvent(new Event("input", { bubbles: true }));
    range.dispatchEvent(new Event("change", { bubbles: true }));
  }, value);
}
async function gridTrackCount(gridSelector) {
  return page.evaluate((selector) => {
    const grid = document.querySelector(selector);
    const columns = getComputedStyle(grid).gridTemplateColumns;
    return columns.split(" ").filter((part) => part && part !== "none").length;
  }, gridSelector);
}

try {
  await page.goto(`${BASE}/`, { waitUntil: "networkidle" });
  await waitFor(() => page.locator('#card-grid .card[data-card-id]').count().then((n) => n === 12), {
    label: "primary 12 cards",
  });
  await waitFor(() => page.evaluate(() => Boolean(window.cardOrchestrator)), { label: "orchestrator hook" });

  // ---------- 基线：无全局断点 / 双层编排 / Go 不携带选择 ----------
  section("基线与容器契约");
  const cssText = await (await fetch(`${BASE}/styles.css`)).text();
  check("CSS 不包含任何 @media 全局断点", !cssText.includes("@media"));
  check("CSS 使用 @container 容器查询", cssText.includes("@container"));

  const primaryIds = await page.locator('#card-grid[data-card-grid="primary"] .card[data-card-id]')
    .evaluateAll((els) => els.map((el) => el.dataset.cardId));
  check("主编排器渲染 12 张稳定卡片", primaryIds.length === 12, `count=${primaryIds.length}`);
  check("主卡片身份为 projects-card-01..12",
    JSON.stringify(primaryIds) === JSON.stringify(Array.from({ length: 12 }, (_, i) => `projects-card-${String(i + 1).padStart(2, "0")}`)),
    primaryIds.join(","));

  const secondaryCount = await page.locator('#secondary-grid .card[data-card-id]').count();
  check("内层独立编排器渲染 6 张卡片", secondaryCount === 6, `count=${secondaryCount}`);

  await waitFor(() => page.evaluate(() => window.cardOrchestrators.secondary.getState().layout === "compact"),
    { label: "secondary compact" });
  const secondaryState = await page.evaluate(() => window.cardOrchestrators.secondary.getState());
  check("侧栏内层容器独立进入紧凑布局", secondaryState.layout === "compact" && secondaryState.columns === 1,
    `layout=${secondaryState.layout} width=${secondaryState.containerWidth}`);

  await waitFor(() => state().then((s) => s.layout === "standard" && s.columns === 2), { label: "initial standard" });
  const initial = await state();
  const initialTracks = await gridTrackCount('[data-card-grid="primary"]');
  check("初始 960px 外层经多层内边距后为标准两列",
    initial.layout === "standard" && initial.columns === 2 && initialTracks === 2 &&
    initial.containerWidth >= 560 && initial.containerWidth < 920,
    `gridWidth=${initial.containerWidth} tracks=${initialTracks}`);
  check("宽度滑块初始值为 960", await page.inputValue("#width-range") === "960");

  const cardsResponse = await (await fetch(`${BASE}/api/container-cards?target=projects`)).json();
  check("Go 响应不携带页面选择", cardsResponse.selection === null && cardsResponse.cards.length === 12,
    `selection=${String(cardsResponse.selection)}`);
  const targetsResponse = await (await fetch(`${BASE}/api/container-cards/targets`)).json();
  check("Go targets 响应同样不含选择", targetsResponse.selection === null && targetsResponse.targets.length === 3);
  check("编排器记录计数显示 12", (await page.textContent("#record-count")).trim() === "12",
    `record-count=${(await page.textContent("#record-count")).trim()}`);
  const targetSummary = (await page.textContent("#target-summary")) ?? "";
  check("编排器摘要由 Go 目标描述填充", !targetSummary.includes("正在请求") && targetSummary.includes("12"),
    targetSummary.trim().slice(0, 80));

  // ---------- 宽度跨阈值：多列 -> 选择/焦点身份 -> 锚点恢复 ----------
  section("宽度跨阈值与身份保持");
  await setOuterWidth(1080);
  await waitFor(() => state().then((s) => s.layout === "multi" && s.columns === 3), { label: "multi layout" });
  const multiState = await state();
  const multiTracks = await gridTrackCount('[data-card-grid="primary"]');
  check("宽容器切换到多列 3 轨道", multiState.layout === "multi" && multiTracks === 3,
    `width=${multiState.containerWidth} tracks=${multiTracks}`);

  await page.locator('#card-grid .card[data-card-id="projects-card-07"]').click();
  await waitFor(() => page.evaluate(() => {
    const p = window.cardOrchestrators.primary;
    return p.selectedId === "projects-card-07" &&
      document.activeElement?.closest?.("[data-card-id]")?.dataset.cardId === "projects-card-07";
  }), { label: "card-07 selected and focused" });
  check("点击后选择与焦点映射同一卡片", await page.evaluate(() => {
    const p = window.cardOrchestrators.primary;
    return p.selectedId === "projects-card-07" &&
      document.activeElement?.closest?.("[data-card-id]")?.dataset.cardId === p.selectedId;
  }));

  // 把 card-07 滚到滚动视口顶部附近，使其成为最近可见锚点。
  const anchorSetup = await page.evaluate(() => {
    const scroller = document.getElementById("card-scroll");
    const card = document.querySelector('[data-card-id="projects-card-07"]');
    const sc = scroller.getBoundingClientRect();
    const cr = card.getBoundingClientRect();
    scroller.scrollTop += cr.top - sc.top - 24;
    const snapshot = window.cardOrchestrators.primary.captureAnchor();
    const after = card.getBoundingClientRect();
    return { anchorId: snapshot?.id, delta: after.top - scroller.getBoundingClientRect().top };
  });
  check("多列下已把 card-07 置于锚点位置", anchorSetup.anchorId === "projects-card-07",
    `anchor=${anchorSetup.anchorId} delta=${Math.round(anchorSetup.delta)}`);

  await setOuterWidth(380);
  await waitFor(() => state().then((s) => s.layout === "compact" && s.columns === 1), { label: "compact layout" });
  await sleep(450); // 等待 3 帧锚点沉降与图片/字体重测
  const compactState = await state();
  const compactTracks = await gridTrackCount('[data-card-grid="primary"]');
  check("多列转紧凑后恢复同一最近可见锚点", compactState.lastAnchorId === "projects-card-07",
    `anchor=${compactState.lastAnchorId}`);

  const anchorOffsetAfter = await page.evaluate(() => {
    const scroller = document.getElementById("card-scroll");
    const card = document.querySelector('[data-card-id="projects-card-07"]');
    return card.getBoundingClientRect().top - scroller.getBoundingClientRect().top;
  });
  check("锚点相对视口偏移保持稳定", Math.abs(anchorOffsetAfter - anchorSetup.delta) <= 10,
    `before=${Math.round(anchorSetup.delta)} after=${Math.round(anchorOffsetAfter)}`);
  check("紧凑布局为 1 列", compactState.layout === "compact" && compactTracks === 1, `tracks=${compactTracks}`);

  const afterSwitch = await page.evaluate(() => ({
    selected: window.cardOrchestrators.primary.selectedId,
    focused: document.activeElement?.closest?.("[data-card-id]")?.dataset.cardId ?? null,
    ariaSelected: document.querySelector('[data-card-id="projects-card-07"]')?.getAttribute("aria-selected"),
  }));
  check("布局切换后业务选择不变", afterSwitch.selected === "projects-card-07", `selected=${afterSwitch.selected}`);
  check("布局切换后键盘焦点仍对应同一卡片", afterSwitch.focused === "projects-card-07" && afterSwitch.ariaSelected === "true",
    `focused=${afterSwitch.focused} aria=${afterSwitch.ariaSelected}`);

  // ---------- 密度与键盘身份 ----------
  section("密度与键盘身份");
  await page.locator('#density-control [data-density="dense"]').click();
  await waitFor(() => page.evaluate(() => document.getElementById("primary-orchestrator").dataset.density === "dense"),
    { label: "dense density" });
  const densitySelection = await page.evaluate(() => window.cardOrchestrators.primary.selectedId);
  check("密度切换不改变业务选择", densitySelection === "projects-card-07", `selected=${densitySelection}`);

  await page.locator("#restore-selected-focus").click();
  await waitFor(() => page.evaluate(() => document.activeElement?.closest?.("[data-card-id]")?.dataset.cardId === "projects-card-07"),
    { label: "focus restored by id" });
  check("显式恢复焦点按稳定 ID 映射", await page.evaluate(() =>
    document.activeElement?.closest?.("[data-card-id]")?.dataset.cardId === "projects-card-07"));

  await page.keyboard.press("ArrowDown");
  await waitFor(() => page.evaluate(() => window.cardOrchestrators.primary.selectedId === "projects-card-08"),
    { label: "arrow down to card-08" });
  const afterDown = await page.evaluate(() => ({
    selected: window.cardOrchestrators.primary.selectedId,
    focused: document.activeElement?.closest?.("[data-card-id]")?.dataset.cardId ?? null,
  }));
  check("紧凑单列 ArrowDown 映射到下一稳定卡片",
    afterDown.selected === "projects-card-08" && afterDown.focused === "projects-card-08", JSON.stringify(afterDown));

  await page.keyboard.press("ArrowUp");
  await waitFor(() => page.evaluate(() => window.cardOrchestrators.primary.selectedId === "projects-card-07"),
    { label: "arrow up back to card-07" });
  const afterUp = await page.evaluate(() => ({
    selected: window.cardOrchestrators.primary.selectedId,
    focused: document.activeElement?.closest?.("[data-card-id]")?.dataset.cardId ?? null,
  }));
  check("ArrowUp 返回同一稳定卡片",
    afterUp.selected === "projects-card-07" && afterUp.focused === "projects-card-07", JSON.stringify(afterUp));

  await setOuterWidth(960);
  await waitFor(() => state().then((s) => s.layout === "standard" && s.columns === 2), { label: "back to standard" });
  await sleep(300);
  const backToStandard = await page.evaluate(() => ({
    selected: window.cardOrchestrators.primary.selectedId,
    focused: document.activeElement?.closest?.("[data-card-id]")?.dataset.cardId ?? null,
    layout: window.cardOrchestrators.primary.layout,
  }));
  check("回到标准两列时选择与焦点仍为 card-07",
    backToStandard.selected === "projects-card-07" && backToStandard.focused === "projects-card-07" && backToStandard.layout === "standard",
    JSON.stringify(backToStandard));

  // ---------- 迟到图片与字体：重测但不跳位、不改选择 ----------
  section("迟到图片与字体重测");
  const heightsBefore = await page.locator('#card-grid .card').evaluateAll((els) =>
    els.map((el) => Math.round(el.getBoundingClientRect().height * 100) / 100));
  const measureBefore = (await state()).measureCount;

  await page.locator("#late-images").click();
  check("迟到图片按钮已激活", await page.locator("#late-images").getAttribute("aria-pressed") === "true");

  // 滚动滚动区域以触发 loading=lazy 的图片，然后等待全部图片完成。
  await page.evaluate(async () => {
    const scroller = document.getElementById("card-scroll");
    for (let y = 0; y <= scroller.scrollHeight + 400; y += 160) {
      scroller.scrollTop = y;
      await new Promise((resolve) => setTimeout(resolve, 50));
    }
    scroller.scrollTop = 0;
  });
  await waitFor(
    () => page.evaluate(() => [...document.querySelectorAll("#card-grid img")].every((img) => img.complete && img.naturalWidth > 0)),
    { timeout: 20000, label: "all late images loaded" },
  );
  await sleep(500); // 等待 image-load 触发的重测与锚点沉降
  const heightsAfter = await page.locator('#card-grid .card').evaluateAll((els) =>
    els.map((el) => Math.round(el.getBoundingClientRect().height * 100) / 100));
  const maxHeightDelta = Math.max(...heightsBefore.map((h, i) => Math.abs(h - (heightsAfter[i] ?? h))));
  check("900ms 迟到图片加载后卡片高度不跳位", maxHeightDelta <= 1.5, `maxDelta=${maxHeightDelta.toFixed(2)}px`);
  const selectionAfterImages = await page.evaluate(() => window.cardOrchestrators.primary.selectedId);
  check("迟到图片不改变选择", selectionAfterImages === "projects-card-07", `selected=${selectionAfterImages}`);

  await page.locator("#late-font").click();
  await waitFor(() => page.evaluate(async (before) => {
    if (document.fonts?.ready) await document.fonts.ready;
    return window.cardOrchestrators.primary.measureCount > before;
  }, measureBefore), { timeout: 8000, label: "font remeasure" });
  const measureAfter = (await state()).measureCount;
  check("字体变化后触发重新测量", measureAfter > measureBefore, `measure ${measureBefore} -> ${measureAfter}`);
  const selectionAfterFont = await page.evaluate(() => ({
    selected: window.cardOrchestrators.primary.selectedId,
    focused: document.activeElement?.closest?.("[data-card-id]")?.dataset.cardId ??
      window.cardOrchestrators.primary.lastFocusedCardId,
  }));
  check("字体重测后选择仍为同一卡片", selectionAfterFont.selected === "projects-card-07",
    JSON.stringify(selectionAfterFont));

  // ---------- 快速切换目标：旧记录锁定、最新代际写入 ----------
  section("快速切换目标与记录锁定");
  await page.locator("#slow-responses").click();
  check("慢响应开关已开启", await page.locator("#slow-responses").getAttribute("aria-pressed") === "true");

  // 同步连发两次真实点击：materials 与 teams 的请求都在 650ms 延迟中。
  await page.evaluate(() => {
    document.querySelector('[data-target="materials"]').click();
    document.querySelector('[data-target="teams"]').click();
  });
  const activeImmediately = await page.evaluate(() => window.__orchestratorApp.activeTarget);
  check("快速连点后活动目标立即为 teams", activeImmediately === "teams", `active=${activeImmediately}`);

  await waitFor(() => page.evaluate(() =>
    window.cardOrchestrators.primary.targetId === "teams" &&
    document.querySelectorAll('#card-grid .card[data-card-id]').length === 12),
    { timeout: 8000, label: "teams rendered" });
  const teamsState = await state();
  check("最新 teams 响应写入当前编排器",
    teamsState.targetId === "teams" && teamsState.cardCount === 12,
    `target=${teamsState.targetId} cards=${teamsState.cardCount}`);

  const materialsLock = await page.evaluate(() => {
    const entry = window.cardRepository.cache.get("materials");
    const response = window.cardRepository.getCached("materials");
    return {
      locked: entry?.locked === true,
      cards: response?.cards?.length ?? 0,
      state: response?.recordLock?.state ?? null,
      immutable: response?.recordLock?.immutable ?? null,
    };
  });
  check("旧目标 materials 既有 12 条记录锁定缓存",
    materialsLock.locked && materialsLock.cards === 12 && materialsLock.state === "snapshot-locked" && materialsLock.immutable === true,
    JSON.stringify(materialsLock));

  await waitFor(() => page.locator('.check-list li[data-check="race"].is-pass').count().then((n) => n === 1),
    { timeout: 8000, label: "race check lit" });
  check("快速切换竞态检查已点亮", true);
  const raceLog = await page.locator("#event-log").textContent();
  check("旧响应晚于最新切换时被代际隔离（日志留痕）",
    raceLog.includes("晚于最新切换") || raceLog.includes("代际"), raceLog.split("\n").slice(-3).join(" | ").slice(-160));

  const teamsDefault = await page.evaluate(() => window.cardOrchestrators.primary.selectedId);
  check("新目标默认业务选择为其首张稳定卡", teamsDefault === "teams-card-01", `selected=${teamsDefault}`);
  const teamsAria = await page.getAttribute('#card-grid [data-card-id="teams-card-01"]', "aria-selected");
  check("teams 首张卡 aria-selected=true", teamsAria === "true", `aria=${teamsAria}`);

  // 切回已锁定的 projects 快照：按目标恢复该目标自己的业务选择 card-07。
  const projectsSnapshotRequest = await page.evaluate(() => window.cardRepository.getCached("projects")?.requestId ?? null);
  await page.locator('[data-target="projects"]').click();
  await waitFor(() => page.evaluate(() =>
    window.cardOrchestrators.primary.targetId === "projects" &&
    window.cardOrchestrators.primary.selectedId === "projects-card-07"),
    { timeout: 8000, label: "projects selection restored" });
  const restored = await page.evaluate(() => ({
    selected: window.cardOrchestrators.primary.selectedId,
    requestId: document.getElementById("request-id").textContent,
    locked: document.getElementById("record-lock").textContent,
    count: document.querySelectorAll('#card-grid .card[data-card-id]').length,
  }));
  check("切回锁定的 projects 快照后恢复该目标选择",
    restored.selected === "projects-card-07" && restored.count === 12, JSON.stringify(restored));
  check("恢复的是锁定快照的同一请求记录", restored.requestId === projectsSnapshotRequest,
    `panel=${restored.requestId} cached=${projectsSnapshotRequest} lock=${restored.locked}`);

  // 视口缩放/尺寸变化回归：容器宽度由滑块固定，选择与焦点不得丢失。
  await page.setViewportSize({ width: 1280, height: 900 });
  await sleep(250);
  await page.setViewportSize({ width: 1920, height: 1080 });
  await sleep(250);
  const zoomResilient = await page.evaluate(() => ({
    selected: window.cardOrchestrators.primary.selectedId,
    layout: window.cardOrchestrators.primary.layout,
  }));
  check("浏览器视口/缩放变化后业务选择保持", zoomResilient.selected === "projects-card-07", JSON.stringify(zoomResilient));

  check("浏览器全程无未捕获异常", pageErrors.length === 0, pageErrors.join(" | ").slice(0, 300));
  if (consoleErrors.length) console.log("  （console error 参考）:", consoleErrors.slice(0, 5).join(" | ").slice(0, 400));
} catch (error) {
  failures += 1;
  console.log("FAIL - 验证脚本异常: " + (error && error.stack ? error.stack : String(error)));
  try {
    await page.screenshot({ path: "/tmp/cco-verify-failure.png", fullPage: true });
  } catch {}
} finally {
  await browser.close();
}

console.log(`\n结果：${passes} 通过，${failures} 失败`);
process.exit(failures === 0 ? 0 : 1);

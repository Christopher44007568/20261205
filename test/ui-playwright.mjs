#!/usr/bin/env node
// Real-browser UI smoke for the inheritance workbench.
// Requires playwright (see scripts/smoke.sh wiring). BASE_URL defaults to
// http://127.0.0.1:18016; PLAYWRIGHT_CHROME may point at a chromium binary.
import assert from "node:assert/strict";
import fs from "node:fs";

const BASE = process.env.BASE_URL || "http://127.0.0.1:18016";
const CHROME = process.env.PLAYWRIGHT_CHROME || "/home/hj/.cache/ms-playwright/chromium-1255/chrome-linux64/chrome";

const { chromium } = await import("playwright");

const browser = await chromium.launch({
  headless: true,
  executablePath: fs.existsSync(CHROME) ? CHROME : undefined,
  args: ["--no-sandbox", "--disable-dev-shm-usage"],
});

// Start from the pristine baseline so repeated runs are deterministic.
await fetch(BASE + "/api/v1/inherit/reset", { method: "POST" }).catch(() => {});

const page = await browser.newPage({ viewport: { width: 1440, height: 1000 } });
page.on("console", (msg) => {
  if (msg.type() === "error") console.log("  [browser console.error]", msg.text().slice(0, 300));
});
page.on("pageerror", (err) => console.log("  [pageerror]", err.message.slice(0, 300)));

let steps = 0;
async function step(name, fn) {
  try {
    await fn();
    steps += 1;
    console.log(`  ✓ ${name}`);
  } catch (err) {
    console.error(`  ✗ ${name}\n    ${err.stack || err.message}`);
    await page.screenshot({ path: "/tmp/uid5-0016-ui-failure.png", fullPage: true }).catch(() => {});
    await browser.close();
    process.exit(1);
  }
}

console.log(`UI Playwright smoke against ${BASE}`);

await step("page loads and health badge turns ok", async () => {
  await page.goto(BASE + "/", { waitUntil: "networkidle" });
  await page.waitForSelector("#health-badge.badge-ok", { timeout: 15000 });
  const title = await page.textContent("h1");
  assert.ok(title.includes("用户语言偏好继承器"));
});

await step("three provenance source cards and two conflict cards render", async () => {
  await page.waitForSelector(".source-card[data-source='anonymous_session']", { timeout: 10000 });
  await page.waitForSelector(".source-card[data-source='device_region']");
  await page.waitForSelector(".source-card[data-source='account']");
  await page.waitForSelector(".conflict-card[data-conflict='cf-locale-zh']");
  await page.waitForSelector(".conflict-card[data-conflict='cf-fallback-en']");
  const rawCodes = await page.$$eval(".source-card .code-line .v", (nodes) => nodes.map((n) => n.textContent));
  assert.ok(rawCodes.includes("zh-TW") && rawCodes.includes("zh-HK") && rawCodes.includes("zh-CN"));
  const writebackDisabled = await page.$eval("#writeback-btn", (b) => b.disabled);
  assert.equal(writebackDisabled, true);
});

await step("scenario switcher renders the variant-conflict contract", async () => {
  await page.click(".scenario-card[data-scenario='variant-conflict']");
  await page.waitForFunction(() => {
    const pre = document.querySelector("#scenario-report pre.contract");
    return pre && pre.textContent.includes('"scenario": "variant-conflict"');
  }, { timeout: 10000 });
  const text = await page.textContent("#scenario-report pre.contract");
  assert.ok(text.includes("regional_variant_conflict"));
  assert.ok(text.includes("zh-HK"));
});

await step("item-by-item conflict confirmation unlocks write-back", async () => {
  await page.click(".conflict-card[data-conflict='cf-locale-zh'] .option[data-value='zh-TW']");
  await page.waitForSelector(".conflict-card[data-conflict='cf-locale-zh'].resolved", { timeout: 10000 });
  const stillBlocked = await page.$eval("#writeback-btn", (b) => b.disabled);
  assert.equal(stillBlocked, true, "fallback conflict still pending");

  await page.click(".conflict-card[data-conflict='cf-fallback-en'] .option[data-value='en-GB']");
  await page.waitForSelector(".conflict-card[data-conflict='cf-fallback-en'].resolved", { timeout: 10000 });
  await page.waitForFunction(() => document.getElementById("writeback-btn")?.disabled === false, { timeout: 10000 });
  const finalPanel = await page.textContent("#final-panel");
  assert.ok(finalPanel.includes("zh-TW"), finalPanel);
  const finalName = await page.textContent("#final-panel .final-code");
  assert.ok(finalName.includes("繁體"), finalName);
});

await step("write-back persists and bumps store version to v2", async () => {
  await page.click("#writeback-btn");
  await page.waitForSelector("#writeback-result .result-banner.ok", { timeout: 10000 });
  const result = await page.textContent("#writeback-result");
  assert.ok(result.includes("zh-TW"));
  assert.ok(result.includes("v1 → v2") || result.includes("1") && result.includes("2"));
  await page.waitForFunction(() => document.getElementById("binding-card").textContent.includes("v2"), { timeout: 5000 });
});

await step("retry binds a new current-version task with rebound message", async () => {
  const before = await page.textContent("#binding-card");
  await page.click("#retry-btn");
  await page.waitForSelector("#binding-card .binding-msg.rebound", { timeout: 10000 });
  await page.waitForFunction(() => {
    const card = document.getElementById("binding-card");
    return card && card.textContent.includes("v2") && !card.textContent.includes("绑定存储版本 v1；");
  }, { timeout: 5000 });
  const after = await page.textContent("#binding-card");
  assert.notEqual(after, before);
  assert.ok(after.includes("当前版本 v2") || after.includes("已基于当前存储版本"), after);
  await page.waitForSelector(".task-row .task-id", { timeout: 5000 });
  const tasks = await page.textContent("#tasks-panel");
  assert.ok(tasks.includes("inheritance_retry"));
});

await step("migration partial failure rolls back and retry succeeds into history", async () => {
  await page.click("[data-action='migrate-inject']");
  await page.waitForSelector("#migration-panel .result-banner.fail", { timeout: 15000 });
  const failText = await page.textContent("#migration-panel");
  assert.ok(failText.includes("rolled_back=true") || failText.includes("回滚"));
  await page.waitForFunction(() => document.getElementById("migrate-retry-btn")?.disabled === false, { timeout: 5000 });
  await page.click("#migrate-retry-btn");
  await page.waitForSelector("#migration-panel .result-banner.ok", { timeout: 15000 });
  const okText = await page.textContent("#migration-panel");
  assert.ok(okText.includes("committed=true"));
  const tasks = await page.textContent("#tasks-panel");
  assert.ok(tasks.includes("历史归档") || tasks.includes("migration_retry"));
});

await step("UI language switch loads local en-US resources", async () => {
  await page.selectOption("#ui-lang", "en-US");
  await page.waitForFunction(() => document.querySelector("h1")?.textContent.includes("User Language Preference Inheritor"), { timeout: 10000 });
  await page.selectOption("#ui-lang", "zh-CN");
  await page.waitForFunction(() => document.querySelector("h1")?.textContent.includes("用户语言偏好继承器"), { timeout: 10000 });
});

await step("reset restores pending conflicts and baseline", async () => {
  await page.click("[data-action='reset']");
  await page.waitForFunction(() => {
    const cards = document.querySelectorAll(".conflict-card");
    const resolved = document.querySelectorAll(".conflict-card.resolved");
    return cards.length === 2 && resolved.length === 0;
  }, { timeout: 15000 });
  const disabled = await page.$eval("#writeback-btn", (b) => b.disabled);
  assert.equal(disabled, true);
});

await page.screenshot({ path: "/tmp/uid5-0016-ui-final.png", fullPage: true });
await browser.close();
console.log(`\nUI PLAYWRIGHT SMOKE PASSED (${steps} steps)`);

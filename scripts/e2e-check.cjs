const assert = require('node:assert/strict');

const playwrightModule = process.env.PLAYWRIGHT_CORE_PATH || 'playwright-core';
const { chromium } = require(playwrightModule);

const baseUrl = process.env.BASE_URL || 'http://127.0.0.1:18010';
const executablePath = process.env.CHROMIUM_PATH ||
  '/home/hj/.cache/ms-playwright/chromium-1255/chrome-linux64/chrome';
const screenshotPath = process.env.SCREENSHOT_PATH || '/tmp/font-fallback-ui.png';

async function main() {
  const browser = await chromium.launch({
    executablePath,
    headless: true,
    args: ['--no-sandbox', '--disable-dev-shm-usage'],
  });
  const page = await browser.newPage({ viewport: { width: 1440, height: 1200 } });
  const pageErrors = [];
  const consoleErrors = [];
  const analyzeRequests = [];

  page.on('pageerror', (error) => pageErrors.push(error.stack || String(error)));
  page.on('console', (message) => {
    if (message.type() === 'error') consoleErrors.push(message.text());
  });
  page.on('request', (request) => {
    if (request.method() === 'POST' && request.url().includes('/api/v1/fallback/analyze')) {
      try {
        analyzeRequests.push(request.postDataJSON());
      } catch {
        analyzeRequests.push(null);
      }
    }
  });

  await page.goto(`${baseUrl}/`, { waitUntil: 'networkidle', timeout: 30000 });
  await page.waitForFunction(() => {
    const pill = document.getElementById('persistence-pill');
    return pill && /已真实落盘并回读/.test(pill.textContent || '');
  }, { timeout: 20000 });
  await page.waitForSelector('.lang-card', { timeout: 10000 });
  await page.waitForFunction(() =>
    Boolean(window.__FONT_FALLBACK__) &&
    Object.keys(window.__FONT_FALLBACK__.getAllResults()).length === 9,
    { timeout: 15000 });

  const cardCount = await page.locator('.lang-card').count();
  assert.equal(cardCount, 9, `expected 9 language cards, got ${cardCount}`);

  const initial = await page.evaluate(() => window.__FONT_FALLBACK__.getAllResults());
  assert.equal(initial['load-failure'].summary.riskLevel, 'coverage_unverified');
  assert.ok(initial['ko'].missingEvidence.some((group) => group.codepoint === 'U+AE00'));
  assert.ok(initial.symbols.missingEvidence.some((group) => group.codepoint === 'U+1F524'));

  const failureCard = page.locator('.lang-card[data-lang-id="load-failure"]');
  assert.ok((await failureCard.textContent()).includes('缺失示例字体'));
  assert.ok((await failureCard.locator('[data-text]').inputValue()).includes('Font fallback context'));
  assert.ok((await page.locator('#cards').textContent()).includes('实际缺字证据'));
  assert.ok((await page.locator('#cards').textContent()).includes('换字体布局变化'));

  const englishCard = page.locator('.lang-card[data-lang-id="en"]');
  await englishCard.locator('[data-font-select]').selectOption('dejavu-mono');
  await page.waitForFunction(() => {
    const result = window.__FONT_FALLBACK__.getResult('en');
    return result?.effectiveCandidateIds?.[0] === 'dejavu-mono' && result.layoutDiff.widthDeltaPercent > 10;
  }, { timeout: 15000 });
  await page.waitForFunction(() =>
    /\+14\.1%/.test(document.querySelector('.lang-card[data-lang-id="en"] [data-region="layout"]')?.textContent || ''),
    { timeout: 10000 });
  assert.ok((await englishCard.locator('[data-text]').inputValue()).includes('quick brown fox'));
  const englishRequest = analyzeRequests.at(-1);
  assert.deepEqual(englishRequest.languageIds, ['en']);
  assert.equal(englishRequest.assignments.en, 'dejavu-mono');
  await page.waitForFunction(() =>
    /浏览器 DOM 实测/.test(document.querySelector('.lang-card[data-lang-id="en"] [data-dom-metric="current"]')?.textContent || ''),
    { timeout: 15000 });

  const chineseCard = page.locator('.lang-card[data-lang-id="zh-Hans"]');
  await chineseCard.locator('[data-text]').fill('保留文本标记 XYZ 字体切换');
  await chineseCard.locator('[data-font-select]').selectOption('dejavu-mono');
  await page.waitForFunction(() =>
    window.__FONT_FALLBACK__.getResult('zh-Hans')?.textUsed === '保留文本标记 XYZ 字体切换',
    { timeout: 15000 });
  assert.equal(await chineseCard.locator('[data-text]').inputValue(), '保留文本标记 XYZ 字体切换');
  const chineseRequest = analyzeRequests.at(-1);
  assert.deepEqual(chineseRequest.languageIds, ['zh-Hans']);
  assert.equal(chineseRequest.textOverrides['zh-Hans'], '保留文本标记 XYZ 字体切换');

  await page.click('#btn-late-demo');
  await page.waitForFunction(() => window.__FONT_FALLBACK__.state.late.length === 1, { timeout: 12000 });
  await page.waitForSelector('#late-list .late-record', { timeout: 10000 });
  await page.screenshot({ path: screenshotPath, fullPage: true });
  const lateText = await page.locator('#late-list').textContent();
  assert.ok(lateText.includes('已真实落盘并回读'));
  assert.ok(lateText.includes('迟到结果'));
  const arabic = await page.evaluate(() => window.__FONT_FALLBACK__.getResult('ar'));
  const lateRecord = await page.evaluate(() => window.__FONT_FALLBACK__.state.late[0]);
  assert.ok(arabic && arabic.languageId === 'ar');
  assert.ok(lateRecord.clientRequestId.includes('late-demo-epoch1'));
  assert.ok(lateRecord.runId);
  const demoRequests = analyzeRequests.filter((request) => request?.clientRequestId?.includes('late-demo'));
  assert.ok(demoRequests.some((request) => request.clientRequestId.includes('late-demo-current')));
  assert.ok(demoRequests.some((request) => request.clientRequestId.includes('late-demo-epoch1')));
  const overflow = await page.evaluate(() => ({
    scrollWidth: document.documentElement.scrollWidth,
    innerWidth: window.innerWidth,
  }));
  assert.ok(overflow.scrollWidth <= overflow.innerWidth + 2, `unexpected horizontal overflow: ${JSON.stringify(overflow)}`);
  console.log('browser console errors:', JSON.stringify(consoleErrors));
  console.log('page errors:', JSON.stringify(pageErrors));

  if (pageErrors.length) {
    throw new Error(`browser page errors:\n${pageErrors.join('\n')}`);
  }
  console.log(JSON.stringify({
    e2e: 'ok',
    cards: cardCount,
    analyzeRequests: analyzeRequests.length,
    lateRunId: lateRecord.runId,
    screenshot: screenshotPath,
    consoleErrors,
  }, null, 2));
  await browser.close();
}

main().catch((error) => {
  console.error('E2E_FAIL', error);
  process.exit(1);
});

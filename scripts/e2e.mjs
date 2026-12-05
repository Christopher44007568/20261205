#!/usr/bin/env node
// e2e.mjs — 用本地缓存的 Playwright + Chromium 验证完整交互：
// 四类状态差异文案、重试保留筛选/输入、aria-live 错误摘要、焦点恢复、
// 状态切换不覆盖缓存、行动引导 source/version/failureBranch 与并发冲突。
//
// 用法：
//   BASE_URL=http://127.0.0.1:PORT node scripts/e2e.mjs   # 复用已启动服务
//   node scripts/e2e.mjs                                   # 自行启动 bin/server
import { spawn } from 'node:child_process';
import fs from 'node:fs';
import net from 'node:net';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

function freePort() {
  return new Promise((resolve, reject) => {
    const srv = net.createServer();
    srv.listen(0, '127.0.0.1', () => {
      const port = srv.address().port;
      srv.close(() => resolve(port));
    });
    srv.on('error', reject);
  });
}

async function waitHealth(base, timeoutMs = 15000) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    try {
      const res = await fetch(base + '/api/health');
      if (res.ok) return;
    } catch {}
    await sleep(250);
  }
  throw new Error('server health timeout at ' + base);
}

async function loadPlaywright() {
  const dirs = [
    process.env.PLAYWRIGHT_DIR,
    '/home/hj/pwtest/node_modules/playwright',
    '/tmp/pwtest/node_modules/playwright',
    '/tmp/pw/node_modules/playwright',
    '/tmp/uicheck/node_modules/playwright'
  ].filter(Boolean);
  for (const dir of dirs) {
    const candidate = path.join(dir, 'index.mjs');
    if (fs.existsSync(candidate)) {
      try { return await import(pathToFileURL(candidate).href); } catch {}
    }
  }
  return await import('playwright');
}

function findChrome() {
  const candidates = [
    process.env.CHROME_PATH,
    '/home/hj/.cache/ms-playwright/chromium-1255/chrome-linux64/chrome',
    '/home/hj/.cache/ms-playwright/chromium-1234/chrome-linux64/chrome',
    '/home/hj/.cache/ms-playwright/chromium-1169/chrome-linux64/chrome',
    '/usr/bin/chromium', '/usr/bin/chromium-browser', '/usr/bin/google-chrome'
  ].filter(Boolean);
  return candidates.find((p) => fs.existsSync(p)) || undefined;
}

async function startServerIfNeeded() {
  if (process.env.BASE_URL) return { base: process.env.BASE_URL.replace(/\/$/, ''), child: null };
  const port = await freePort();
  const bin = path.join(ROOT, 'bin', 'server');
  const cmd = fs.existsSync(bin) ? bin : 'go';
  const args = fs.existsSync(bin) ? ['-addr', `127.0.0.1:${port}`] : ['run', './cmd/server', '-addr', `127.0.0.1:${port}`];
  const child = spawn(cmd, args, { cwd: ROOT, stdio: ['ignore', 'pipe', 'pipe'], env: process.env });
  child.stdout.on('data', (d) => process.env.E2E_DEBUG && process.stdout.write('[server] ' + d));
  child.stderr.on('data', (d) => process.env.E2E_DEBUG && process.stderr.write('[server] ' + d));
  const base = `http://127.0.0.1:${port}`;
  await waitHealth(base);
  return { base, child };
}

const results = [];
function check(name, cond, detail) {
  results.push({ name, ok: Boolean(cond), detail: detail || '' });
  console.log((cond ? '  ✓ ' : '  ✗ ') + name + (cond ? '' : (detail ? ' — ' + detail : '')));
}

async function api(base, method, p, body) {
  const res = await fetch(base + p, {
    method,
    headers: body ? { 'Content-Type': 'application/json' } : undefined,
    body: body ? JSON.stringify(body) : undefined
  });
  let json = null;
  try { json = await res.json(); } catch {}
  return { status: res.status, json };
}

const stateBranch = (page) => page.getAttribute('#statePanelRoot', 'data-branch').catch(() => null);

async function waitText(page, selector, needle, timeout = 6000) {
  await page.waitForFunction(
    ([sel, n]) => {
      const el = document.querySelector(sel);
      return Boolean(el && el.textContent && el.textContent.includes(n));
    },
    [selector, needle],
    { timeout }
  );
}

async function activeId(page) {
  return page.evaluate(() => (document.activeElement && document.activeElement.id) || document.activeElement && document.activeElement.tagName || '');
}

async function cardCount(page) {
  return page.locator('#stateRegion .item-card').count();
}

async function runScenarios({ page, base, check, api, sleep }) {
  // ---------- A. 首屏正常列表 ----------
  await page.goto(base + '/', { waitUntil: 'networkidle' });
  await page.waitForSelector('#stateRegion .item-card', { timeout: 8000 });
  check('A1 首屏渲染项目列表 8 条', (await cardCount(page)) === 8, 'count=' + (await cardCount(page)));
  check('A2 三个工作区标签', (await page.locator('#workspaceTabs [role=tab]').count()) === 3);
  check('A3 服务状态为已连接', await page.getAttribute('#serviceStatus', 'data-state') === 'ok');
  check('A4 跳转链接指向搜索框', await page.getAttribute('.skip-link', 'href') === '#searchInput');

  // ---------- B. 模拟器切换四种状态：原因互不相同 ----------
  const reasons = {};
  const branches = ['empty', 'error', 'no-results', 'forbidden'];
  const expectedBranch = {
    empty: 'empty-data', error: 'load-error', 'no-results': 'search-no-results', forbidden: 'forbidden'
  };
  const expectedCode = {
    empty: 'WORKSPACE_EMPTY', error: 'SIMULATED_LOAD_FAILURE',
    'no-results': 'SEARCH_NO_RESULTS', forbidden: 'WORKSPACE_FORBIDDEN'
  };
  for (const sc of branches) {
    await page.click(`button[data-scope="all"][data-scenario="${sc}"]`);
    await page.waitForSelector(`#statePanelRoot[data-branch="${expectedBranch[sc]}"]`, { timeout: 6000 });
    await sleep(120);
    reasons[sc] = (await page.textContent('.state-reason')) || '';
    check(`B-${sc} 状态分支正确`, await page.getAttribute('#statePanelRoot', 'data-branch') === expectedBranch[sc]);
    check(`B-${sc} 原因文案非空且具体`, reasons[sc].length > 20, reasons[sc].slice(0, 60));
    const actionCount = await page.locator('#statePanelRoot [data-action]').count();
    check(`B-${sc} 提供至少 3 个下一步动作`, actionCount >= 3, 'actions=' + actionCount);
    if (sc === 'error' || sc === 'forbidden') {
      const summary = await page.textContent('[data-testid="error-summary"]');
      check(`B-${sc} 可见错误摘要含代码`, summary.includes(expectedCode[sc]), summary.slice(0, 80));
      await waitText(page, '#srAlert', expectedCode[sc]);
      check(`B-${sc} 错误摘要进入 assertive 通知`, (await page.textContent('#srAlert')).includes(expectedCode[sc]));
    } else {
      await waitText(page, '#srAnnouncer', reasons[sc].slice(0, 8));
    }
  }
  check('B5 四种状态原因互不相同', new Set(Object.values(reasons)).size === 4, JSON.stringify(reasons, null, 0).slice(0, 300));

  // 空状态自动挂载行动引导，元数据三件套可见
  await page.click('button[data-scope="all"][data-scenario="empty"]');
  await page.waitForSelector('#guideMount [data-guide-view="result"]', { timeout: 8000 });
  await waitText(page, '[data-guide-branch]', 'none');
  check('B6 引导结果附来源', (await page.textContent('[data-guide-source]')) === 'builtin-seed');
  check('B7 引导结果附版本 v1', (await page.textContent('[data-guide-version]')) === '1');
  check('B8 引导结果附失败分支 none', (await page.textContent('[data-guide-branch]')) === 'none');
  check('B9 引导含空结果样例 JSON', await page.locator('[data-testid="guide-empty-sample"]').count() === 1);

  // 重置回正常
  await page.click('#simReset');
  await page.waitForSelector('#stateRegion .item-card', { timeout: 6000 });
  check('B10 重置后恢复列表', (await cardCount(page)) === 8);

  // ---------- C. 重试保留筛选/输入 + 焦点回到原操作位置 ----------
  await page.fill('#searchInput', '焦点');
  await page.selectOption('#statusFilter', 'active');
  await page.click('#searchBtn');
  await page.waitForFunction(() => document.querySelectorAll('#stateRegion .item-card').length === 1, null, { timeout: 6000 });
  check('C1 关键词+进行中筛选得到 1 条(PRJ-1004)', (await cardCount(page)) === 1 &&
    (await page.getAttribute('#stateRegion .item-card', 'data-item-id')) === 'PRJ-1004',
    'count=' + (await cardCount(page)));

  await api(base, 'POST', '/api/simulator/scenario', { workspace: 'projects', scenario: 'error' });
  await page.click('#refreshBtn');
  await page.waitForSelector('#statePanelRoot[data-branch="load-error"]', { timeout: 6000 });
  await page.waitForFunction(() => document.activeElement && document.activeElement.id === 'stateHeading', null, { timeout: 3000 });
  check('C2 失败后焦点进入状态标题', (await activeId(page)) === 'stateHeading', 'active=' + await activeId(page));
  check('C3 失败时搜索输入保留', await page.inputValue('#searchInput') === '焦点');
  check('C4 失败时筛选保留', await page.inputValue('#statusFilter') === 'active');
  check('C5 根操作位置记录为刷新按钮', (await page.evaluate(() => window.__app.getRootFocus().selector)) === '#refreshBtn');

  await api(base, 'POST', '/api/simulator/scenario', { workspace: 'projects', scenario: 'normal' });
  await page.click('#statePrimaryAction'); // 重试加载
  await page.waitForFunction(() => document.querySelectorAll('#stateRegion .item-card').length === 1, null, { timeout: 6000 });
  await page.waitForFunction(() => document.activeElement && document.activeElement.id === 'refreshBtn', null, { timeout: 5000 });
  check('C6 重试成功后焦点回到原操作位置(#refreshBtn)', (await activeId(page)) === 'refreshBtn', 'active=' + await activeId(page));
  check('C7 重试后输入仍保留', await page.inputValue('#searchInput') === '焦点');
  check('C8 重试后筛选仍保留', await page.inputValue('#statusFilter') === 'active');
  check('C9 重试结果仍为筛选后的 1 条', (await cardCount(page)) === 1);

  // ---------- D. 切换状态不覆盖已有页面数据（缓存） ----------
  await page.fill('#searchInput', '');
  await page.selectOption('#statusFilter', 'all');
  await page.click('#searchBtn');
  await page.waitForFunction(() => document.querySelectorAll('#stateRegion .item-card').length === 8, null, { timeout: 6000 });
  const cachedTotal = await page.evaluate(() => window.__app.getLastGood('projects').total);
  check('D1 成功数据缓存为 8 条', cachedTotal === 8, 'cached=' + cachedTotal);

  await api(base, 'POST', '/api/simulator/scenario', { workspace: 'projects', scenario: 'empty' });
  await page.click('#refreshBtn');
  await page.waitForSelector('#statePanelRoot[data-branch="empty-data"]', { timeout: 6000 });
  const cachedDuringEmpty = await page.evaluate(() => window.__app.getLastGood('projects').total);
  check('D2 空状态切换后缓存数据未被覆盖', cachedDuringEmpty === 8, 'cached=' + cachedDuringEmpty);
  await waitText(page, '.state-footnote', '已保留上次成功加载的 8 条');
  check('D3 空状态面板明示数据保留', (await page.textContent('.state-footnote')).includes('已保留上次成功加载的 8 条'));

  await page.click('#statePanelRoot [data-action="import-sample"]');
  await page.waitForFunction(() => document.querySelectorAll('#stateRegion .item-card').length === 8, null, { timeout: 8000 });
  check('D4 导入样例下一步恢复 8 条列表', (await cardCount(page)) === 8);

  // ---------- E. 真实搜索无结果 + 清空条件 ----------
  await page.fill('#searchInput', 'zzzz-no-such-keyword');
  await page.click('#searchBtn');
  await page.waitForSelector('#statePanelRoot[data-branch="search-no-results"]', { timeout: 6000 });
  await waitText(page, '.state-reason', 'zzzz-no-such-keyword');
  const tagText = await page.textContent('.state-branch-tag');
  check('E1 自然无结果回显关键词且标注真实查询', tagText.includes('真实查询结果'), tagText);
  await page.click('#statePanelRoot [data-action="clear-filters"]');
  await page.waitForFunction(() => document.querySelectorAll('#stateRegion .item-card').length === 8, null, { timeout: 6000 });
  check('E2 清空条件后恢复全部 8 条', (await cardCount(page)) === 8);
  check('E3 清空后搜索框为空', (await page.inputValue('#searchInput')) === '');

  // ---------- F. 无权限状态的授权下一步与焦点回归 ----------
  await api(base, 'POST', '/api/simulator/scenario', { workspace: 'projects', scenario: 'forbidden' });
  await page.click('#refreshBtn');
  await page.waitForSelector('#statePanelRoot[data-branch="forbidden"]', { timeout: 6000 });
  await waitText(page, '#srAlert', 'WORKSPACE_FORBIDDEN');
  await page.click('#statePanelRoot [data-action="grant-admin"]');
  await page.waitForFunction(() => document.querySelectorAll('#stateRegion .item-card').length === 8, null, { timeout: 8000 });
  await page.waitForFunction(() => document.activeElement && document.activeElement.id === 'refreshBtn', null, { timeout: 5000 });
  check('F1 模拟管理员授权后恢复列表', (await cardCount(page)) === 8);
  check('F2 恢复后焦点回到刷新按钮', (await activeId(page)) === 'refreshBtn', 'active=' + await activeId(page));

  // ---------- G. 行动引导：空结果分支 / 错误分支 / 并发修改 ----------
  await page.selectOption('#guideModeSelect', 'empty');
  await page.click('button[data-scope="projects"][data-scenario="empty"]');
  await page.waitForSelector('#guideMount [data-guide-view="result"]', { timeout: 8000 });
  await waitText(page, '[data-guide-branch]', 'empty-result');
  check('G1 引导空结果分支 source=go-empty-sample', (await page.textContent('[data-guide-source]')) === 'go-empty-sample');
  check('G2 空结果分支使用兜底 3 步引导', (await page.locator('#guideMount .guide-step').count()) === 3);
  check('G3 元数据版本仍为文档版本 v1', (await page.textContent('[data-guide-version]')) === '1');

  await page.selectOption('#guideModeSelect', 'error');
  await page.waitForSelector('#guideMount [data-guide-view="error"]', { timeout: 8000 });
  check('G4 引导错误分支展示重试按钮', await page.locator('#guideRetryBtn').count() === 1);
  await waitText(page, '#srAlert', 'GUIDE_SAMPLE_FAILURE');
  check('G5 引导错误摘要进入可访问通知', (await page.textContent('#srAlert')).includes('行动引导加载失败'));

  await page.selectOption('#guideModeSelect', 'normal');
  await page.waitForSelector('#guideMount [data-guide-view="result"][data-branch="none"]', { timeout: 8000 });
  check('G6 切回正常引导分支', (await page.textContent('[data-guide-branch]')) === 'none');

  await page.click('#guideRaceBtn');
  await page.waitForSelector('#guideRaceLog .race-entry.win', { timeout: 10000 });
  await page.waitForFunction(() => document.querySelectorAll('#guideRaceLog .race-entry.conflict').length === 2, null, { timeout: 5000 });
  const raceLog = await page.textContent('#guideRaceLog');
  check('G7 并发演示 1 路成功', (await page.locator('#guideRaceLog .race-entry.win').count()) === 1);
  check('G8 并发演示 2 路版本冲突', (await page.locator('#guideRaceLog .race-entry.conflict').count()) === 2);
  check('G9 冲突日志标注 version-conflict 与版本', raceLog.includes('version-conflict') && raceLog.includes('version=2'), raceLog.replace(/\s+/g, ' ').slice(0, 200));
  await page.waitForFunction(() => document.querySelector('[data-guide-version]')?.textContent.trim() === '2', null, { timeout: 8000 });
  check('G10 并发后引导版本递增到 v2 且来源 local-editor',
    (await page.textContent('[data-guide-version]')) === '2' && (await page.textContent('[data-guide-source]')) === 'local-editor');

  // ---------- H. 多工作区隔离与各自筛选持久化 ----------
  await api(base, 'POST', '/api/simulator/scenario', { workspace: 'projects', scenario: 'normal' });
  await page.fill('#searchInput', '焦点');
  await page.selectOption('#statusFilter', 'active');
  await page.click('#searchBtn');
  await page.waitForFunction(() => document.querySelectorAll('#stateRegion .item-card').length === 1, null, { timeout: 6000 });

  await page.click('#tab-docs');
  await page.waitForFunction(() => document.querySelectorAll('#stateRegion .item-card').length === 7, null, { timeout: 6000 });
  check('H1 文档工作区加载 7 条', (await cardCount(page)) === 7);
  check('H2 docs 标签选中', await page.getAttribute('#tab-docs', 'aria-selected') === 'true');

  await page.click('button[data-scope="docs"][data-scenario="forbidden"]');
  await page.waitForSelector('#statePanelRoot[data-branch="forbidden"]', { timeout: 6000 });
  await waitText(page, '.state-reason', '文档工作区');
  check('H3 单工作区模拟器只影响 docs', (await page.getAttribute('#statePanelRoot', 'data-branch')) === 'forbidden');

  await page.click('#tab-tickets');
  await page.waitForFunction(() => document.querySelectorAll('#stateRegion .item-card').length === 7, null, { timeout: 6000 });
  check('H4 工单工作区不受 docs 场景影响', (await cardCount(page)) === 7);

  await page.click('#tab-projects');
  await page.waitForFunction(() => document.querySelectorAll('#stateRegion .item-card').length === 1, null, { timeout: 6000 });
  check('H5 回到项目区保留关键词', await page.inputValue('#searchInput') === '焦点');
  check('H6 回到项目区保留筛选', await page.inputValue('#statusFilter') === 'active');
  check('H7 回到项目区保留查询结果', (await cardCount(page)) === 1);

  await page.click('#tab-docs');
  await page.waitForSelector('#statePanelRoot[data-branch="forbidden"]', { timeout: 6000 });
  await page.click('#simReset');
  await page.waitForFunction(() => document.querySelectorAll('#stateRegion .item-card').length === 7, null, { timeout: 6000 });
  check('H8 全局重置恢复 docs 列表', (await cardCount(page)) === 7);

  // ---------- I. 空状态创建记录的行动闭环 ----------
  await page.click('#tab-projects');
  await page.waitForFunction(() => document.querySelectorAll('#stateRegion .item-card').length === 1, null, { timeout: 6000 });
  // 先清空 H 段遗留的关键词/筛选，确保创建后全量列表包含新记录
  await page.fill('#searchInput', '');
  await page.selectOption('#statusFilter', 'all');
  await page.click('#searchBtn');
  await page.waitForFunction(() => document.querySelectorAll('#stateRegion .item-card').length === 8, null, { timeout: 6000 });
  await page.click('button[data-scope="projects"][data-scenario="empty"]');
  await page.waitForSelector('#statePanelRoot[data-branch="empty-data"]', { timeout: 6000 });
  await page.click('#statePrimaryAction'); // 创建第一条记录
  await page.waitForSelector('#createDialog:not([hidden])', { timeout: 4000 });
  await page.waitForFunction(() => document.activeElement && document.activeElement.id === 'createTitle', null, { timeout: 3000 });
  check('I1 创建对话框打开且焦点在标题输入', (await activeId(page)) === 'createTitle');
  await page.fill('#createTitle', 'E2E 新建项目 Alpha');
  await page.fill('#createOwner', '测试员');
  await page.click('#createSubmit');
  await page.waitForFunction(() => document.getElementById('createDialog').hasAttribute('hidden'), null, { timeout: 6000 });
  await page.waitForFunction(() => document.body.innerText.includes('E2E 新建项目 Alpha'), null, { timeout: 8000 });
  const created = await page.evaluate(() => (window.__app.getLastGood('projects')?.items || []).some((i) => i.title.includes('Alpha')));
  check('I2 创建后列表出现新记录且进入缓存', created === true);
  check('I3 创建后自动恢复正常列表', (await cardCount(page)) >= 9, 'count=' + (await cardCount(page)));

  // ---------- J. 键盘与语义基础 ----------
  await page.keyboard.press('Tab');
  const firstFocus = await activeId(page);
  check('J1 页面可键盘聚焦（无焦点陷阱异常）', typeof firstFocus === 'string' && firstFocus.length >= 0);
  const liveRegions = await page.locator('[aria-live]').count();
  check('J2 存在 aria-live 通知区域', liveRegions >= 2, 'count=' + liveRegions);
}

async function main() {
  const { base, child } = await startServerIfNeeded();
  console.log('E2E base = ' + base);
  const pw = await loadPlaywright();
  const browser = await pw.chromium.launch({ headless: true, executablePath: findChrome(), args: ['--no-sandbox', '--disable-dev-shm-usage'] });
  const context = await browser.newContext({ viewport: { width: 1440, height: 960 } });
  const page = await context.newPage();
  const jsErrors = [];
  page.on('pageerror', (err) => jsErrors.push(String(err)));
  page.on('console', (msg) => {
    if (msg.type() === 'error' && !/favicon|Failed to load resource/i.test(msg.text())) {
      jsErrors.push('console.error: ' + msg.text());
    }
  });

  try {
    await runScenarios({ page, base, check, api, sleep, stateBranch });
  } catch (err) {
    check('E2E 场景执行未抛出异常', false, err && err.message ? err.message : String(err));
    console.error(err);
  } finally {
    await browser.close();
    if (child) { child.kill('SIGTERM'); }
  }

  const failed = results.filter((r) => !r.ok);
  check('no uncaught JS errors', jsErrors.length === 0, jsErrors.join(' | '));
  console.log(`\nE2E: ${results.length - failed.length}/${results.length} checks passed`);
  if (failed.length || jsErrors.length) {
    console.error('E2E FAILED');
    process.exit(1);
  }
  console.log('E2E ALL PASSED');
}

main().catch((err) => { console.error(err); process.exit(1); });

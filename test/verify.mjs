// 端到端验证：指针手势冲突协调器（横滑 / 纵滚 / 长按拖拽 / 嵌套协商 /
// 捕获清理 / 取消恢复 / 键盘鼠标等价 / Go 代理重试 / 关闭后回包忽略）。
//
//   node test/verify.mjs                 # 自动启动 go run ./cmd/server
//   BASE=http://127.0.0.1:18040 node test/verify.mjs

import { createRequire } from 'node:module';
import { existsSync } from 'node:fs';
import { spawn } from 'node:child_process';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const require = createRequire(import.meta.url);
const ROOT = join(dirname(fileURLToPath(import.meta.url)), '..');
const BASE = process.env.BASE || 'http://127.0.0.1:18040';
const PORT = new URL(BASE).port || '18040';

async function loadChromium() {
  try {
    const pw = await import('playwright');
    return pw.chromium;
  } catch {
    for (const candidate of ['/home/hj/pwtest/node_modules/playwright', '/home/hj/tmp-diff-e2e/node_modules/playwright']) {
      if (existsSync(candidate)) return require(candidate).chromium;
    }
    throw new Error('playwright not found');
  }
}

const CHROME_CANDIDATES = [
  '/home/hj/.cache/ms-playwright/chromium-1255/chrome-linux64/chrome',
  '/home/hj/.cache/ms-playwright/chromium-1234/chrome-linux64/chrome',
  '/home/hj/.cache/ms-playwright/chromium-1169/chrome-linux64/chrome',
];

let failures = 0;
let passes = 0;
function check(name, cond, extra = '') {
  const ok = Boolean(cond);
  if (ok) passes += 1;
  else failures += 1;
  console.log(`${ok ? 'PASS' : 'FAIL'} - ${name}${extra ? ` :: ${extra}` : ''}`);
}
function section(title) { console.log(`\n[${title}]`); }
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

async function waitFor(fn, { timeout = 10000, label = 'condition' } = {}) {
  const started = Date.now();
  let lastError;
  while (Date.now() - started < timeout) {
    try {
      const value = await fn();
      if (value) return value;
    } catch (error) { lastError = error; }
    await sleep(60);
  }
  throw new Error(`等待超时: ${label}${lastError ? ` (${lastError.message})` : ''}`);
}

async function healthOk() {
  try {
    const response = await fetch(`${BASE}/api/health`);
    return response.ok;
  } catch { return false; }
}

let serverProc = null;
if (!(await healthOk())) {
  console.log(`[verify] ${BASE} 无服务，自动启动 Go 服务器…`);
  serverProc = spawn('go', ['run', './cmd/server', '-addr', `127.0.0.1:${PORT}`], {
    cwd: ROOT, stdio: ['ignore', 'pipe', 'pipe'], detached: true, env: process.env,
  });
  serverProc.stdout.on('data', (chunk) => process.stdout.write(`[go] ${chunk}`));
  serverProc.stderr.on('data', (chunk) => process.stderr.write(`[go] ${chunk}`));
  await waitFor(() => healthOk(), { timeout: 90000, label: 'Go 服务器健康检查' });
}

const chromium = await loadChromium();
const executablePath = CHROME_CANDIDATES.find((p) => existsSync(p));
const browser = await chromium.launch({
  headless: true, executablePath,
  args: ['--no-sandbox', '--disable-setuid-sandbox', '--disable-dev-shm-usage'],
});

const page = await browser.newPage({ viewport: { width: 1680, height: 1050 } });
const pageErrors = [];
const consoleErrors = [];
const requests = [];
page.on('pageerror', (error) => pageErrors.push(String(error && error.message ? error.message : error)));
page.on('console', (message) => {
  if (message.type() === 'error') consoleErrors.push(message.text());
});
page.on('request', (request) => requests.push(request.url()));

async function resetStage() {
  await page.evaluate(() => window.__gestureApp.resetStage());
  await sleep(120);
}

// 用真实鼠标输入驱动 Pointer Events（与触摸走同一协调器路径）。
async function mouseDrag(selector, dx, dy, options = {}) {
  const locator = page.locator(selector).first();
  await locator.scrollIntoViewIfNeeded({ timeout: 5000 }).catch(() => {});
  const box = await locator.boundingBox();
  if (!box) throw new Error(`找不到元素盒: ${selector}`);
  const x = box.x + box.width / 2;
  const y = box.y + box.height / 2;
  await page.mouse.move(x, y);
  await page.mouse.down();
  if (options.hold) await sleep(options.hold);
  await page.mouse.move(x + dx, y + dy, { steps: options.steps ?? 14 });
  await sleep(options.settle ?? 80);
  return { x, y, box };
}
async function mouseUp() {
  await page.mouse.up();
  await sleep(140);
}
async function scrollLeftOf(id) {
  return page.$eval(`[data-region-id="${id}"]`, (el) => el.scrollLeft);
}
async function scrollTopOf(id) {
  return page.$eval(`[data-region-id="${id}"]`, (el) => el.scrollTop);
}

try {
  await page.goto(`${BASE}/`, { waitUntil: 'networkidle' });
  await waitFor(() => page.evaluate(() => Boolean(window.__gestureApp)), { label: '__gestureApp 钩子' });
  await waitFor(() => page.locator('[data-drag-item]').count().then((n) => n === 6), { label: '6 个列表项' });

  // ---------- A. 契约与加载 ----------
  section('A. HTTP 契约与页面结构');
  const health = await (await fetch(`${BASE}/api/health`)).json();
  check('GET /api/health 返回 local-only', health.ok === true && health.mode === 'local-only', JSON.stringify(health));

  const plan = await (await fetch(`${BASE}/api/coordinator/plan`)).json();
  check('协调计划为 5 个步骤且阈值 8/420/10',
    plan.plan.length === 5 && plan.thresholds.moveThresholdPx === 8 &&
    plan.thresholds.longPressMs === 420 && plan.thresholds.longPressSlopPx === 10,
    `steps=${plan.plan?.length}`);
  check('代理契约声明 3 次尝试且不访问外部',
    plan.proxy.maxAttempts === 3 && plan.proxy.external === false);

  const regionsApi = await (await fetch(`${BASE}/api/regions`)).json();
  const domRegionIds = await page.evaluate(() => window.__gestureApp.coordinator.getDebugState().regionIds);
  const apiIds = regionsApi.regions.map((r) => r.id).sort();
  check('Go /api/regions 与 DOM 区域一一对应（9 个）',
    regionsApi.regions.length === 9 && JSON.stringify([...domRegionIds].sort()) === JSON.stringify(apiIds),
    `dom=${domRegionIds.join(',')}`);
  check('页面渲染 6 个嵌套轮播 + 14 个标签',
    await page.locator('[data-gesture-region="h-carousel"]').count() === 6 &&
    await page.locator('#tab-strip .tab').count() === 14);

  const appJs = await (await fetch(`${BASE}/js/app.js`)).text();
  const labJs = await (await fetch(`${BASE}/js/lab.js`)).text();
  const kernelJs = await (await fetch(`${BASE}/js/kernel.js`)).text();
  check('前端 ES 模块由同源服务器提供并完成装配',
    appJs.includes('GestureCoordinator') && appJs.includes('__gestureApp') &&
    labJs.includes('SessionGate') && kernelJs.includes('arbitrateGesture'));

  const externalRequests = requests.filter((url) => /^https?:\/\//.test(url) && !/^https?:\/\/(127\.0\.0\.1|localhost)(:|\/|$)/.test(url));
  check('全程不访问外部服务（请求均为本机回环）', externalRequests.length === 0, externalRequests.slice(0, 3).join(','));
  check('页面加载无未捕获异常', pageErrors.length === 0, pageErrors.join(' | ').slice(0, 300));

  // ---------- B. 横向滑动（标签条 + 嵌套轮播 + 按钮/键盘） ----------
  section('B. 横向滑动与等价操作');
  const tabOverflow = await page.$eval('#tab-strip', (el) => el.scrollWidth > el.clientWidth + 20);
  check('顶部标签条内容可横向溢出', tabOverflow);

  await mouseDrag('#tab-strip [data-tab="security"]', -260, 0);
  const tabScroll = await page.$eval('#tab-strip', (el) => el.scrollLeft);
  await mouseUp();
  check('鼠标横向拖动标签条产生 scrollLeft', tabScroll > 120, `scrollLeft=${Math.round(tabScroll)}`);

  await resetStage();
  await mouseDrag('[data-region-id="h-carousel-1"]', -230, 0);
  const car1Scroll = await scrollLeftOf('h-carousel-1');
  await mouseUp();
  check('轮播内横向拖拽被轮播接管并滚动', car1Scroll > 150, `scrollLeft=${Math.round(car1Scroll)}`);
  const car1Index = await page.textContent('[data-carousel-index="1"]');
  check('轮播指示条随拖拽更新', /^[2-6]\/6$/.test((car1Index || '').trim()), `index=${car1Index}`);

  const car1BeforeButton = await scrollLeftOf('h-carousel-1');
  await page.click('[data-carousel-next="1"]');
  await sleep(650);
  const car1AfterButton = await scrollLeftOf('h-carousel-1');
  check('轮播下一张按钮（鼠标等价）继续滚动', car1AfterButton > car1BeforeButton + 20,
    `${Math.round(car1BeforeButton)} -> ${Math.round(car1AfterButton)}`);

  await page.focus('[data-region-id="h-carousel-3"]');
  await page.keyboard.press('ArrowRight');
  await sleep(650);
  const car3Keyboard = await scrollLeftOf('h-carousel-3');
  check('轮播轨道 ←/→ 键盘等价滑动', car3Keyboard > 40, `scrollLeft=${Math.round(car3Keyboard)}`);
  await page.keyboard.press('Home');
  await sleep(650);
  const car3Home = await scrollLeftOf('h-carousel-3');
  check('轮播 Home 回到起点', car3Home < 5, `scrollLeft=${Math.round(car3Home)}`);

  await page.focus('#tab-strip .tab[data-tab="all"]');
  await page.keyboard.press('ArrowRight');
  const tabFocus1 = await page.evaluate(() => document.activeElement?.dataset?.tab || null);
  const tabSelected1 = await page.getAttribute('#tab-strip .tab.is-selected', 'data-tab');
  check('标签条 → 键 roving 焦点并选中', tabFocus1 === 'design' && tabSelected1 === 'design',
    `focus=${tabFocus1} selected=${tabSelected1}`);
  await page.keyboard.press('End');
  const tabFocusEnd = await page.evaluate(() => document.activeElement?.dataset?.tab || null);
  check('标签条 End 跳到最后一个标签', tabFocusEnd === 'i18n', `focus=${tabFocusEnd}`);
  await page.keyboard.press('Home');
  const tabFocusHome = await page.evaluate(() => document.activeElement?.dataset?.tab || null);
  check('标签条 Home 回到第一个标签', tabFocusHome === 'all', `focus=${tabFocusHome}`);

  // ---------- C. 纵向滚动 + 嵌套方向/层级协商 + 捕获清理 ----------
  section('C. 纵向滚动与嵌套协商');
  await resetStage();
  await mouseDrag('[data-drag-item="task-1"] .item-title', 0, -220);
  const vAfterTitleDrag = await scrollTopOf('vertical-scroller');
  await mouseUp();
  check('列表标题区纵向拖拽由外层纵滚接管', vAfterTitleDrag >= 180, `scrollTop=${Math.round(vAfterTitleDrag)}`);

  await page.mouse.move(700, 600);
  await page.mouse.wheel(0, 320);
  await sleep(250);
  const vAfterWheel = await scrollTopOf('vertical-scroller');
  check('鼠标滚轮（原生等价）可纵向滚动', vAfterWheel > vAfterTitleDrag + 40,
    `${Math.round(vAfterTitleDrag)} -> ${Math.round(vAfterWheel)}`);

  await page.focus('#vertical-scroller');
  const beforePageDown = await scrollTopOf('vertical-scroller');
  await page.keyboard.press('PageDown');
  await sleep(700);
  const afterPageDown = await scrollTopOf('vertical-scroller');
  check('纵向滚动区 PageDown 键盘等价滚动', afterPageDown > beforePageDown + 100,
    `${Math.round(beforePageDown)} -> ${Math.round(afterPageDown)}`);

  await resetStage();
  await mouseDrag('[data-region-id="h-carousel-2"] .h-slide', 0, -180);
  const nestedV = await scrollTopOf('vertical-scroller');
  const nestedCarX = await scrollLeftOf('h-carousel-2');
  const decisionY = await page.evaluate(() => {
    const d = window.__gestureApp.coordinator.getDebugState().decisions;
    return d[d.length - 1];
  });
  await mouseUp();
  check('轮播内纵向位移穿透到外层纵滚（层级+方向）', nestedV >= 120 && nestedCarX === 0,
    `v=${Math.round(nestedV)} carX=${Math.round(nestedCarX)}`);
  check('协商轨迹记录胜者为 vertical-scroller / y',
    decisionY?.ownerId === 'vertical-scroller' && decisionY?.axis === 'y' &&
    decisionY?.reason === 'axis-hierarchy', JSON.stringify(decisionY && { owner: decisionY.ownerId, axis: decisionY.axis }));

  await resetStage();
  await mouseDrag('[data-region-id="h-carousel-2"] .h-slide', -210, 0);
  const nestedCarX2 = await scrollLeftOf('h-carousel-2');
  const nestedV2 = await scrollTopOf('vertical-scroller');
  const decisionX = await page.evaluate(() => {
    const d = window.__gestureApp.coordinator.getDebugState().decisions;
    return d[d.length - 1];
  });
  const routeCounts = await page.evaluate(() => window.__gestureApp.coordinator.getDebugState().dispatchCounts);
  await mouseUp();
  check('轮播内横向位移由最内层轮播接管', nestedCarX2 > 120 && nestedV2 === 0,
    `carX=${Math.round(nestedCarX2)} v=${Math.round(nestedV2)}`);
  check('协商轨迹记录胜者为 h-carousel-2 / x',
    decisionX?.ownerId === 'h-carousel-2' && decisionX?.axis === 'x',
    JSON.stringify(decisionX && { owner: decisionX.ownerId, axis: decisionX.axis }));
  check('同一指针移动只路由给唯一胜者（无双重处理）',
    Object.keys(routeCounts).length === 1 && routeCounts['h-carousel-2'] > 5,
    JSON.stringify(routeCounts));
  const cleanState = await page.evaluate(() => {
    const debug = window.__gestureApp.coordinator.getDebugState();
    return { sessions: debug.activeSessions.length, active: debug.stageActive };
  });
  check('手势结束后会话清空且 capture 状态清理', cleanState.sessions === 0 && cleanState.active === null,
    JSON.stringify(cleanState));

  // ---------- D. 长按拖拽 / 手柄 / 取消恢复 / 键盘等价 ----------
  section('D. 长按拖拽、取消恢复与键盘操作');
  await resetStage();
  const seedOrder = await page.evaluate(() => [...window.__gestureApp.SEED_IDS]);
  await mouseDrag('[data-drag-item="task-3"] .item-title', 0, -260, { hold: 520, steps: 18 });
  const dragDuring = await page.evaluate(() => ({
    draggingId: document.querySelector('.drag-item.is-dragging')?.dataset.id || null,
    placeholder: Boolean(document.querySelector('.drag-placeholder')),
    active: document.querySelector('[data-gesture-stage]').dataset.gestureActive || null,
    grabbed: document.querySelector('.drag-item.is-dragging')?.getAttribute('aria-grabbed'),
  }));
  check('长按 420ms 武装后越阈进入拖拽态',
    dragDuring.draggingId === 'task-3' && dragDuring.placeholder &&
    dragDuring.active === 'drag-list' && dragDuring.grabbed === 'true',
    JSON.stringify(dragDuring));
  await mouseUp();
  await sleep(150);
  const orderAfterLongPress = await page.evaluate(() => window.__gestureApp.getOrder());
  check('长按拖拽提交后顺序改变且为稳定身份排列',
    orderAfterLongPress.join(',') !== seedOrder.join(',') &&
    orderAfterLongPress.indexOf('task-3') < 2 &&
    seedOrder.every((id) => orderAfterLongPress.includes(id)),
    orderAfterLongPress.join(','));
  const dragCleaned = await page.evaluate(() => ({
    dragging: document.querySelectorAll('.drag-item.is-dragging').length,
    placeholder: document.querySelectorAll('.drag-placeholder').length,
    sessions: window.__gestureApp.coordinator.getDebugState().activeSessions.length,
  }));
  check('拖拽提交后拖拽样式与占位符清理',
    dragCleaned.dragging === 0 && dragCleaned.placeholder === 0 && dragCleaned.sessions === 0,
    JSON.stringify(dragCleaned));

  await resetStage();
  await mouseDrag('[data-drag-item="task-1"] [data-drag-handle]', 0, 320, { steps: 18 });
  await mouseUp();
  await sleep(150);
  const orderAfterHandle = await page.evaluate(() => window.__gestureApp.getOrder());
  check('拖拽手柄越过阈值直接接管并下移 task-1',
    orderAfterHandle.indexOf('task-1') >= 1 &&
    seedOrder.every((id) => orderAfterHandle.includes(id)),
    orderAfterHandle.join(','));

  // pointercancel（系统抢占指针）必须恢复原顺序。
  await resetStage();
  await mouseDrag('[data-drag-item="task-2"] .item-title', 0, -220, { hold: 520, steps: 16 });
  const cancelBefore = await page.evaluate(() => ({
    dragging: document.querySelectorAll('.drag-item.is-dragging').length,
    order: window.__gestureApp.getOrder().join(','),
  }));
  await page.dispatchEvent('[data-gesture-stage]', 'pointercancel', { pointerId: 1, bubbles: true, cancelable: true });
  await sleep(120);
  await page.mouse.up().catch(() => {});
  const cancelAfter = await page.evaluate(() => ({
    order: window.__gestureApp.getOrder(),
    dragging: document.querySelectorAll('.drag-item.is-dragging').length,
    placeholder: document.querySelectorAll('.drag-placeholder').length,
  }));
  check('pointercancel 抢占后恢复原始顺序与样式',
    cancelBefore.dragging === 1 && cancelAfter.order.join(',') === seedOrder.join(',') &&
    cancelAfter.dragging === 0 && cancelAfter.placeholder === 0,
    `before=${cancelBefore.order} after=${cancelAfter.order.join(',')}`);

  // Esc（用户取消）同样恢复。
  await resetStage();
  await mouseDrag('[data-drag-item="task-4"] .item-title', 0, -220, { hold: 520, steps: 16 });
  await page.keyboard.press('Escape');
  await sleep(150);
  await page.mouse.up().catch(() => {});
  const orderAfterEsc = await page.evaluate(() => window.__gestureApp.getOrder());
  check('Esc 取消拖拽后恢复原顺序', orderAfterEsc.join(',') === seedOrder.join(','), orderAfterEsc.join(','));

  // 键盘拖拽：空格拾起 -> 方向键移动 -> Enter 提交。
  await resetStage();
  await page.focus('[data-drag-item="task-1"]');
  await page.keyboard.press('Space');
  const kbdBegin = await page.evaluate(() => ({
    cls: document.querySelector('[data-drag-item="task-1"]')?.classList.contains('is-kbd-dragging'),
    grabbed: document.querySelector('[data-drag-item="task-1"]')?.getAttribute('aria-grabbed'),
    active: document.activeElement?.dataset?.id || null,
  }));
  check('聚焦条目按空格进入键盘拖拽', kbdBegin.cls === true && kbdBegin.grabbed === 'true' && kbdBegin.active === 'task-1',
    JSON.stringify(kbdBegin));
  await page.keyboard.press('ArrowDown');
  await page.keyboard.press('ArrowDown');
  const kbdMovedOrder = await page.evaluate(() => window.__gestureApp.getOrder());
  check('键盘 ↓ 两次把 task-1 移到第 3 位且焦点保持',
    kbdMovedOrder[2] === 'task-1' && (await page.evaluate(() => document.activeElement?.dataset?.id)) === 'task-1',
    kbdMovedOrder.join(','));
  await page.keyboard.press('Enter');
  const kbdCommitted = await page.evaluate(() => ({
    cls: document.querySelector('[data-drag-item="task-1"]')?.classList.contains('is-kbd-dragging'),
    grabbed: document.querySelector('[data-drag-item="task-1"]')?.getAttribute('aria-grabbed'),
    order: window.__gestureApp.getOrder(),
  }));
  check('Enter 提交键盘拖拽并清理状态',
    kbdCommitted.cls === false && kbdCommitted.grabbed === 'false' && kbdCommitted.order[2] === 'task-1',
    JSON.stringify(kbdCommitted));

  // 键盘拖拽 Esc 取消恢复。
  await resetStage();
  await page.focus('[data-drag-item="task-3"]');
  await page.keyboard.press('Space');
  await page.keyboard.press('ArrowDown');
  await page.keyboard.press('ArrowDown');
  await page.keyboard.press('Escape');
  await sleep(120);
  const kbdCancelOrder = await page.evaluate(() => window.__gestureApp.getOrder());
  check('键盘拖拽 Esc 恢复原始顺序', kbdCancelOrder.join(',') === seedOrder.join(','), kbdCancelOrder.join(','));

  // Alt+方向键即时换位 + 鼠标按钮等价。
  await resetStage();
  await page.focus('[data-drag-item="task-2"]');
  await page.keyboard.press('Alt+ArrowUp');
  const altOrder = await page.evaluate(() => window.__gestureApp.getOrder());
  check('Alt+↑ 直接换位（键盘等价拖拽）', altOrder[0] === 'task-2' && altOrder[1] === 'task-1', altOrder.join(','));

  await resetStage();
  await page.click('[data-move-down="task-1"]');
  const btnOrder = await page.evaluate(() => window.__gestureApp.getOrder());
  check('“↓ 下移”按钮（鼠标等价）交换前两项', btnOrder[0] === 'task-2' && btnOrder[1] === 'task-1', btnOrder.join(','));
  await page.click('[data-move-up="task-1"]');
  const btnOrderBack = await page.evaluate(() => window.__gestureApp.getOrder());
  check('“↑ 上移”按钮恢复初始顺序', btnOrderBack.join(',') === seedOrder.join(','), btnOrderBack.join(','));

  // roving tabindex：未拾起时方向键移动焦点。
  await resetStage();
  await page.focus('[data-drag-item="task-1"]');
  await page.keyboard.press('ArrowDown');
  const roving = await page.evaluate(() => ({
    active: document.activeElement?.dataset?.id || null,
    tabindex: document.querySelector('[data-drag-item="task-2"]')?.tabIndex,
    firstTabindex: document.querySelector('[data-drag-item="task-1"]')?.tabIndex,
  }));
  check('列表 roving tabindex 随方向键移动', roving.active === 'task-2' && roving.tabindex === 0 && roving.firstTabindex === -1,
    JSON.stringify(roving));

  // ---------- E. Go 代理重试与协调器关闭后的回包门 ----------
  section('E. Go 请求代理：失败重试与关闭后回包忽略');
  const retryDirect = await (await fetch(
    `${BASE}/api/proxy/coordinate?step=direction&token=verify-direct-${Date.now()}&flaky=2`,
  )).json();
  check('代理对前 2 次 503 自动重试并成功（3 尝试 / 2 重试）',
    retryDirect.ok === true && retryDirect.proxy.attempts === 3 && retryDirect.proxy.retried === 2,
    `attempts=${retryDirect.proxy?.attempts}`);

  const failDirectResp = await fetch(
    `${BASE}/api/proxy/coordinate?step=direction&token=verify-fail-${Date.now()}&forceFail=1`,
  );
  const failDirect = await failDirectResp.json();
  check('步骤永久失败时代理重试耗尽返回 502',
    failDirectResp.status === 502 && failDirect.ok === false &&
    failDirect.error === 'proxy_retries_exhausted' && failDirect.proxy.attempts === 3,
    `status=${failDirectResp.status} attempts=${failDirect.proxy?.attempts}`);

  await page.selectOption('[data-fault-flaky]', '1');
  await page.uncheck('[data-fault-force]').catch(() => {});
  await page.selectOption('[data-fault-delay]', '0');
  await page.click('#lab-start');
  await waitFor(() => page.locator('#plan-steps .plan-step[data-status="done"]').count().then((n) => n === 5),
    { timeout: 20000, label: '5 个协调步骤全部完成' });
  const completedState = await page.getAttribute('[data-session-state]', 'data-state');
  const statsText = await page.textContent('[data-proxy-stats]');
  const logText = await page.textContent('[data-coord-log]');
  check('UI 协调计划走代理重试后全部完成',
    completedState === 'completed' && statsText.includes('attempts=2') && logText.includes('代理重试'),
    `state=${completedState}`);

  await page.selectOption('[data-fault-flaky]', '0');
  await page.check('[data-fault-force]');
  await page.click('#lab-start');
  await waitFor(() => page.locator('#plan-steps [data-step-id="direction"][data-status="failed"]').count().then((n) => n === 1),
    { timeout: 20000, label: 'direction 步骤失败' });
  await waitFor(() => page.getAttribute('[data-session-state]', 'data-state').then((s) => s === 'closed'),
    { timeout: 5000, label: '失败后协调器自动关闭' });
  await waitFor(() => page.evaluate(() =>
    document.querySelector('[data-coord-log]').textContent.includes('已忽略协调器关闭后的回包')),
    { timeout: 12000, label: '自动迟到回包被忽略' });
  const stepStatusesAfterFail = await page.evaluate(() =>
    ['capture-begin', 'threshold', 'direction', 'capture-claim', 'cleanup'].map((id) =>
      `${id}:${document.querySelector(`[data-step-id="${id}"]`).dataset.status}`).join(' '));
  const gateAfterAuto = await page.evaluate(() => window.__gestureApp.lab.gate.snapshot());
  check('失败步骤之后的步骤不再执行，协调器处于 closed',
    /capture-begin:done/.test(stepStatusesAfterFail) && /threshold:done/.test(stepStatusesAfterFail) &&
    /direction:failed/.test(stepStatusesAfterFail) && /capture-claim:pending/.test(stepStatusesAfterFail) &&
    gateAfterAuto.closed === true && gateAfterAuto.reason.includes('step-failed'),
    stepStatusesAfterFail);

  await page.click('#lab-late');
  await waitFor(() => page.evaluate(() => window.__gestureApp.lab.gate.snapshot().ignored >= 2),
    { timeout: 8000, label: '手动迟到探针同样被忽略' });
  const ignoreLogCount = await page.locator('.coord-log .log-ignore').count();
  check('关闭后的多个回包均被门控忽略并写入日志', ignoreLogCount >= 2, `ignoreLogLines=${ignoreLogCount}`);

  // 运行中手动关闭：在途请求被中止，且关闭后的回包不写入步骤。
  await page.uncheck('[data-fault-force]').catch(() => {});
  await page.selectOption('[data-fault-delay]', '400');
  const midCloseResult = await page.evaluate(async () => {
    const run = window.__gestureApp.runScenario({ flaky: 0, force: false, delayMs: 400 });
    await new Promise((resolve) => setTimeout(resolve, 260));
    window.__gestureApp.lab.close('verify-mid-close');
    return await run;
  });
  await sleep(1200);
  const doneDuringClose = await page.locator('#plan-steps .plan-step[data-status="done"]').count();
  const gateMid = await page.evaluate(() => window.__gestureApp.lab.gate.snapshot());
  check('运行中关闭协调器会中止本轮且不产生完成步骤',
    midCloseResult?.aborted === true && gateMid.closed === true && doneDuringClose === 0,
    `result=${JSON.stringify(midCloseResult)} done=${doneDuringClose}`);

  await page.selectOption('[data-fault-delay]', '0');
  await page.click('#lab-reset');
  await waitFor(() => page.evaluate(() =>
    document.querySelector('[data-session-state]').textContent.includes('未开启')), { timeout: 5000 });
  const orderAfterLabReset = await page.evaluate(() => window.__gestureApp.getOrder());
  const scrollerReset = await page.$eval('#vertical-scroller', (el) => el.scrollTop);
  check('协调台重置同时恢复舞台顺序与滚动',
    orderAfterLabReset.join(',') === seedOrder.join(',') && scrollerReset === 0,
    `${orderAfterLabReset.join(',')} scrollTop=${scrollerReset}`);

  // ---------- F. 真实触摸（CDP touch）与全局质量门 ----------
  section('F. 真实触摸输入与全局检查');
  const touchPage = await browser.newPage({ viewport: { width: 390, height: 844 }, hasTouch: true });
  const touchErrors = [];
  touchPage.on('pageerror', (error) => touchErrors.push(String(error?.message || error)));
  touchPage.on('console', (message) => {
    if (message.type() === 'error') consoleErrors.push(`[touch] ${message.text()}`);
  });
  touchPage.on('request', (request) => requests.push(request.url()));
  await touchPage.goto(`${BASE}/`, { waitUntil: 'networkidle' });
  await waitFor(() => touchPage.evaluate(() => Boolean(window.__gestureApp)), { label: '触摸页钩子' });
  await touchPage.waitForSelector('[data-region-id="h-carousel-1"] .h-slide');
  const touchTrack = touchPage.locator('[data-region-id="h-carousel-1"]');
  await touchTrack.scrollIntoViewIfNeeded({ timeout: 5000 }).catch(() => {});
  const touchBox = await touchTrack.boundingBox();
  const cdp = await touchPage.context().newCDPSession(touchPage);
  // 从轨道右侧起手、向左滑动有限距离，保证触点始终在视口/轨道内，
  // 避免触点越界触发系统 pointercancel 后的“取消即恢复”。
  const tx = touchBox.x + touchBox.width - 46;
  const ty = touchBox.y + touchBox.height / 2;
  const touchDistance = Math.min(150, touchBox.width - 70);
  const touchStep = touchDistance / 10;
  await cdp.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [{ x: tx, y: ty }] });
  for (let i = 1; i <= 10; i += 1) {
    await cdp.send('Input.dispatchTouchEvent', {
      type: 'touchMove', touchPoints: [{ x: tx - i * touchStep, y: ty }],
    });
    await sleep(18);
  }
  await cdp.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] });
  await sleep(350);
  const touchCarScroll = await touchPage.$eval('[data-region-id="h-carousel-1"]', (el) => el.scrollLeft);
  const touchDecision = await touchPage.evaluate(() => {
    const d = window.__gestureApp.coordinator.getDebugState().decisions;
    return d[d.length - 1]?.ownerId || null;
  });
  check('CDP 真实触摸横滑由轮播接管（pointerType=touch 路径）',
    touchCarScroll > 80 && touchDecision === 'h-carousel-1',
    `scrollLeft=${Math.round(touchCarScroll)} owner=${touchDecision}`);
  check('触摸页无未捕获异常', touchErrors.length === 0, touchErrors.join(' | ').slice(0, 200));
  await touchPage.close();

  const allRequests = requests;
  const external = allRequests.filter((url) => /^https?:\/\//.test(url) && !/^https?:\/\/(127\.0\.0\.1|localhost)(:|\/|$)/.test(url));
  check('桌面+触摸两轮全程无外部服务请求', external.length === 0, external.slice(0, 3).join(','));
  check('桌面页全程无未捕获异常', pageErrors.length === 0, pageErrors.join(' | ').slice(0, 300));
  const expectedFaultNoise = consoleErrors.filter((text) => /502 \(Bad Gateway\)|Failed to load resource[^\n]*502/.test(text));
  const unexpectedConsoleErrors = consoleErrors.filter((text) => !expectedFaultNoise.includes(text));
  check('全程无意外 console error（故障注入的预期 502 噪声已过滤）',
    unexpectedConsoleErrors.length === 0,
    `expected502=${expectedFaultNoise.length} unexpected=${unexpectedConsoleErrors.slice(0, 3).join(' | ').slice(0, 300)}`);

  const a11y = await page.evaluate(() => ({
    tablist: Boolean(document.querySelector('[role="tablist"]')),
    tabSelected: document.querySelector('#tab-strip .tab[aria-selected="true"]')?.dataset.tab || null,
    keyShortcuts: document.querySelector('[data-drag-item]')?.getAttribute('aria-keyshortcuts') || null,
    live: Boolean(document.querySelector('[aria-live="polite"]')),
  }));
  check('ARIA 语义与键盘提示齐全',
    a11y.tablist && a11y.tabSelected === 'all' && a11y.keyShortcuts?.includes('Space') && a11y.live,
    JSON.stringify(a11y));
} catch (error) {
  failures += 1;
  console.log('FAIL - 验证脚本异常: ' + (error?.stack ? error.stack : String(error)));
  try { await page.screenshot({ path: '/tmp/pgc-verify-failure.png', fullPage: true }); } catch { /* noop */ }
} finally {
  await browser.close();
  if (serverProc) {
    try { process.kill(-serverProc.pid, 'SIGTERM'); } catch { try { serverProc.kill('SIGTERM'); } catch { /* noop */ } }
  }
}

console.log(`\n结果：${passes} 通过，${failures} 失败`);
process.exit(failures === 0 ? 0 : 1);

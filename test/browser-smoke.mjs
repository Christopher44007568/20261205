// 轻量 CDP 冒烟测试：验证构建器在真实浏览器中的加载与交互。
// 用法：node test/browser-smoke.mjs <baseUrl>
import assert from 'node:assert/strict';

const base = process.argv[2] || 'http://127.0.0.1:18399';
const version = await (await fetch('http://127.0.0.1:19333/json/version')).json();
let id = 0;
const pending = new Map();

const ws = await new Promise((resolve, reject) => {
  const socket = new WebSocket(version.webSocketDebuggerUrl);
  socket.addEventListener('open', () => resolve(socket));
  socket.addEventListener('error', () => reject(new Error('websocket open failed')));
});

let sessionId = null;
const send = (method, params = {}) => {
  const msgId = ++id;
  const promise = new Promise((resolve, reject) => pending.set(msgId, { resolve, reject }));
  ws.send(JSON.stringify({ id: msgId, method, params, ...(sessionId ? { sessionId } : {}) }));
  return promise;
};

ws.addEventListener('message', (event) => {
  const msg = JSON.parse(event.data);
  if (msg.id && pending.has(msg.id)) {
    const { resolve, reject } = pending.get(msg.id);
    pending.delete(msg.id);
    msg.error ? reject(new Error(msg.error.message)) : resolve(msg.result);
    return;
  }
  if (msg.method === 'Runtime.consoleAPICalled' || msg.method === 'Log.entryAdded') {
    console.log('BROWSER LOG:', JSON.stringify(msg.params).slice(0, 400));
  }
  if (msg.method === 'Page.javascriptDialogOpening') {
    send('Page.handleJavaScriptDialog', { accept: true });
  }
});

const evalJs = async (expression) => {
  const res = await send('Runtime.evaluate', {
    expression, returnByValue: true, awaitPromise: true,
  });
  if (res.exceptionDetails) {
    throw new Error(JSON.stringify(res.exceptionDetails.exception || res.exceptionDetails.text));
  }
  return res.result.value;
};

const created = await send('Target.createTarget', { url: 'about:blank' });
const attached = await send('Target.attachToTarget', {
  targetId: created.targetId, flatten: true,
});
sessionId = attached.sessionId;
await send('Page.enable');
await send('Runtime.enable');
await send('Log.enable').catch(() => {});
await send('Page.navigate', { url: `${base}/` });
await new Promise((r) => setTimeout(r, 1500));

// 1. 页面与初始取样例加载
const title = await evalJs('document.title');
assert.equal(title, 'CSS 媒体特性查询构建器');
const statusText = await evalJs('document.getElementById("sample-status").textContent');
assert.match(statusText, /已载入修订/);

// 2. 添加五类条件并生成查询
await evalJs(`
  (async () => {
    const { addCondition } = await import('/js/core/state.js');
    addCondition('orientation', ':', 'landscape');
    addCondition('prefers-contrast', ':', 'more');
    addCondition('prefers-reduced-motion', ':', 'reduce');
    addCondition('pointer', ':', 'fine');
    addCondition('min-width', '>=', '600px');
  })()
`);
await new Promise((r) => setTimeout(r, 300));
const queryText = await evalJs('document.getElementById("query-preview").textContent');
for (const part of ['orientation: landscape', 'prefers-contrast: more',
  'prefers-reduced-motion: reduce', 'pointer: fine', 'min-width >= 600px']) {
  assert.ok(queryText.includes(part), `查询缺少 ${part}: ${queryText}`);
}

// 3. 保存前后端语法校验
await evalJs('document.getElementById("validate-btn").click()');
await new Promise((r) => setTimeout(r, 500));
const validation = await evalJs('document.getElementById("validation-msg").textContent');
assert.match(validation, /语法校验通过/);

// 4. 模拟方向后矩阵重算（切换到矩阵视图）
await evalJs(`
  (async () => {
    const { patchSimulation } = await import('/js/core/state.js');
    patchSimulation({ pointer: 'coarse' });
    document.querySelector('.tab[data-view="matrix"]').click();
  })()
`);
await new Promise((r) => setTimeout(r, 400));
const hitCount = await evalJs('document.querySelectorAll(".variant.hit").length');
assert.ok(hitCount >= 1, '至少应有一个命中变体');
const hitCombo = await evalJs('document.querySelector(".hit-combo").textContent');
assert.match(hitCombo, /实际命中组合/);

// 5. 确认锁定后拒绝反向改写
await evalJs(`
  (() => {
    const btn = document.querySelector('[data-action="confirm"]');
    console.log('confirm buttons:', document.querySelectorAll('[data-action="confirm"]').length);
    btn.click();
  })()
`);
await new Promise((r) => setTimeout(r, 500));
const debugLock = await evalJs(`
  (async () => {
    const { getState } = await import('/js/core/state.js');
    const st = getState();
    const resp = await fetch('/api/selections?bizId=BIZ-1001').then((r) => r.json());
    return { locked: Object.keys(st.locked), api: resp,
      firstBtn: !!document.querySelector('[data-action="confirm"]') };
  })()
`);
console.log('LOCK DEBUG:', JSON.stringify(debugLock));
const lockedBadge = await evalJs('document.querySelectorAll(".badge.lock").length');
assert.ok(lockedBadge >= 1, '确认后应出现锁定标记');

// 5b. 矩阵反向载入另一变体条件，已确认的选择保持不变
const beforeLock = await evalJs(`
  (async () => {
    const { getState } = await import('/js/core/state.js');
    return JSON.stringify(getState().locked['hero-banner']);
  })()
`);
await evalJs(`document.querySelectorAll('[data-action="load"]')[1].click()`);
await new Promise((r) => setTimeout(r, 400));
const afterLock = await evalJs(`
  (async () => {
    const { getState } = await import('/js/core/state.js');
    return JSON.stringify(getState().locked['hero-banner']);
  })()
`);
assert.equal(beforeLock, afterLock, '反向同步不得改写已确认选择');
const builderQueryChanged = await evalJs(
  `(async () => {
    const { getState } = await import('/js/core/state.js');
    return getState().conditions.length > 0;
  })()`);
assert.ok(builderQueryChanged, '矩阵载入应把变体条件同步到构建器');

// 6. 无记录与接口失败的三态区分（使用确定无记录的新编号）
const empty = await (await fetch(`${base}/api/samples?bizId=BIZ-EMPTY-X`)).json();
assert.equal(empty.error, 'not_found');
const failure = await (await fetch(`${base}/api/samples?bizId=BIZ-ERR-1`)).json();
assert.equal(failure.error, 'upstream_failure');

console.log('BROWSER_SMOKE_OK', { title, hitCount, lockedBadge, queryText });
ws.close();
process.exit(0);

// 轻量 DOM 桩集成测试：在 vm 中加载真实的 web/orientation-core.js 与
// web/app.js，验证页面装配接线（元素引用、样例回放、布局切换、画布测量、
// 步骤/输入保留、控制器实验台调用链）。无浏览器依赖。
// 运行：node --test scripts/verify-page-dom.mjs
import test from 'node:test';
import assert from 'node:assert/strict';
import vm from 'node:vm';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import path from 'node:path';

const scriptDir = path.dirname(fileURLToPath(import.meta.url));
const rootDir = path.join(scriptDir, '..');
const coreSource = readFileSync(path.join(rootDir, 'web', 'orientation-core.js'), 'utf8');
const appSource = readFileSync(path.join(rootDir, 'web', 'app.js'), 'utf8');
const fixture = JSON.parse(readFileSync(
  path.join(rootDir, 'internal', 'orientation', 'testdata', 'samples.json'), 'utf8'));

const wait = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

class FakeElement {
  constructor(tagName) {
    this.tagName = String(tagName || 'div').toUpperCase();
    this.id = '';
    this.className = '';
    this.textContent = '';
    this._innerHTML = '';
    this.children = [];
    this.attributes = {};
    this.dataset = {};
    this.style = {};
    this.listeners = {};
    this.disabled = false;
    this.checked = false;
    this.value = '';
    this.clientWidth = 0;
    this.clientHeight = 0;
    this.offsetWidth = 400;
    this.offsetHeight = 300;
    this.scrollTop = 0;
    this.scrollHeight = 0;
    this.width = 0;
    this.height = 0;
    this.parentNode = null;
    this._rect = null;
  }

  set innerHTML(value) {
    this._innerHTML = String(value);
    this.children = [];
  }
  get innerHTML() { return this._innerHTML; }

  setAttribute(name, value) { this.attributes[name] = String(value); if (name === 'id') this.id = String(value); }
  getAttribute(name) { return this.attributes[name] ?? null; }

  addEventListener(type, handler) {
    (this.listeners[type] ||= []).push(handler);
  }
  dispatch(type, event = {}) {
    for (const handler of this.listeners[type] || []) handler(event);
  }

  appendChild(child) {
    this.children.push(child);
    child.parentNode = this;
    return child;
  }

  getBoundingClientRect() {
    return this._rect || { left: 0, top: 0, width: this.clientWidth || 300, height: this.clientHeight || 200, right: 0, bottom: 0 };
  }

  getContext() {
    if (!this._ctx) {
      this._ctx = new Proxy({}, {
        get(target, prop) {
          if (prop in target) return target[prop];
          return typeof prop === 'string' ? () => {} : undefined;
        },
        set(target, prop, value) { target[prop] = value; return true; }
      });
    }
    return this._ctx;
  }

  _matchesSelector(selector) {
    if (selector.startsWith('.')) return this.className.split(/\s+/).includes(selector.slice(1));
    return this.tagName === selector.toUpperCase();
  }

  querySelectorAll(selector) {
    const out = [];
    const walk = (node) => {
      for (const child of node.children) {
        if (child._matchesSelector(selector)) out.push(child);
        walk(child);
      }
    };
    walk(this);
    return out;
  }

  querySelector(selector) {
    return this.querySelectorAll(selector)[0] || null;
  }
}

function buildEnvironment() {
  const registry = new Map();
  const doc = {
    getElementById(id) {
      if (!registry.has(id)) {
        const element = new FakeElement('div');
        element.id = id;
        if (id === 'demo-canvas') {
          element.tagName = 'CANVAS';
          element.clientWidth = 420;
          element.clientHeight = 260;
        }
        if (id === 'step-indicator') {
          for (const step of [1, 2, 3]) {
            const item = new FakeElement('li');
            item.setAttribute('data-step', String(step));
            item.textContent = `步骤 ${step}`;
            element.appendChild(item);
          }
        }
        registry.set(id, element);
      }
      return registry.get(id);
    },
    createElement(tag) { return new FakeElement(tag); },
  };

  const jsonResponse = (body, status = 200) => ({
    ok: status >= 200 && status < 300,
    status,
    headers: { get: () => 'application/json' },
    text: async () => JSON.stringify(body),
  });

  const fakeFetch = async (url, options = {}) => {
    const path = new URL(url, 'http://local-demo').pathname;
    const method = (options.method || 'GET').toUpperCase();
    if (path === '/api/health') {
      return jsonResponse({ service: 'screen-orientation-response-controller', name: '屏幕方向响应控制器', status: 'ok' });
    }
    if (path === '/api/orientation/samples' && method === 'GET') {
      return jsonResponse({ count: fixture.samples.length, samples: fixture.samples });
    }
    if (path === '/api/orientation/logs' && method === 'GET') {
      return jsonResponse({ count: 0, entries: [] });
    }
    if (path === '/api/orientation/batch' && method === 'POST') {
      return jsonResponse({
        batchId: 'dom-batch-1', inputVersion: 'sha256:' + 'a'.repeat(64),
        results: [{
          recordId: 'rec-portrait-api', ok: true,
          record: { status: 'processed', response: { decision: { direction: 'portrait', source: 'orientation-api', sourceReason: '' } } }
        }],
        archived: [], archiveTotal: 0,
      });
    }
    if (path.startsWith('/api/orientation/decisions/') && path.endsWith('/confirm')) {
      return jsonResponse({
        confirmed: true,
        decision: { recordId: 'rec-portrait-api', inputVersion: 'sha256:' + 'b'.repeat(64), logId: 'log-1',
          response: { direction: 'portrait', source: 'orientation-api' } }
      });
    }
    if (path === '/api/orientation/samples/sample-removal-probe' && method === 'DELETE') {
      return jsonResponse({ removed: true, sampleId: 'sample-removal-probe', logEntry: { id: 'log-remove' } });
    }
    if (path === '/api/orientation/logs/reconstruct') {
      return jsonResponse({
        found: true, recordId: 'rec-error-demo',
        inputVersion: 'sha256:' + 'c'.repeat(64),
        errorCode: 'INVALID_VIEWPORT', errorLocation: 'internal/orientation/classify.go:ValidateObservation',
        sourceSampleId: 'sample-removal-probe', sourceExists: false, entries: []
      });
    }
    if (path === '/api/orientation/reset' && method === 'POST') {
      return jsonResponse({ reset: true, samples: 8 });
    }
    if (path === '/api/orientation/evaluate' && method === 'POST') {
      return jsonResponse({ error: { code: 'INVALID_VIEWPORT', location: 'internal/orientation/classify.go:ValidateObservation' } }, 400);
    }
    return jsonResponse({ error: { code: 'NOT_FOUND' } }, 404);
  };

  const sandbox = {
    console,
    setTimeout, clearTimeout,
    fetch: fakeFetch,
    document: doc,
    screen: { orientation: { type: 'portrait-primary', angle: 0 } },
    innerWidth: 390, innerHeight: 844, devicePixelRatio: 2,
    addEventListener() {},
  };
  sandbox.window = sandbox;
  sandbox.self = sandbox;
  const context = vm.createContext(sandbox);
  return { context, registry, sandbox };
}
test('app.js 启动后完成首次布局并加载受控样例', async () => {
  const { context, registry } = buildEnvironment();
  vm.runInContext(coreSource, context, { filename: 'orientation-core.js' });
  vm.runInContext(appSource, context, { filename: 'app.js' });

  await wait(80);
  const get = (id) => registry.get(id);

  assert.equal(get('controller-status').textContent.includes('控制器已连接'), true);
  assert.equal(get('layout-root').getAttribute('data-direction'), 'portrait');
  assert.match(get('direction-value').textContent, /竖屏/);
  assert.equal(get('source-badge').getAttribute('data-source'), 'orientation-api');
  assert.match(get('canvas-measure').textContent, /测量：CSS 420×260/);

  // 样例芯片由 fetch 夹具渲染
  const chips = get('sample-list').children;
  assert.equal(chips.length, fixture.samples.length);
  assert.ok(chips.some((chip) => chip.dataset.id === 'sample-landscape-api'));
});

test('回放横屏样例：布局类切换、画布按新尺寸测量、来源更新', async () => {
  const { context, registry } = buildEnvironment();
  vm.runInContext(coreSource, context, { filename: 'orientation-core.js' });
  vm.runInContext(appSource, context, { filename: 'app.js' });
  await wait(80);
  const get = (id) => registry.get(id);

  const landscapeChip = get('sample-list').children
    .find((chip) => chip.dataset.id === 'sample-landscape-api');
  assert.ok(landscapeChip, '横屏样例芯片存在');
  landscapeChip.dispatch('click');
  await wait(560); // 等待 420ms 过渡窗口 + 微任务

  assert.equal(get('layout-root').getAttribute('data-direction'), 'landscape');
  assert.match(get('direction-value').textContent, /横屏/);
  assert.equal(get('source-badge').getAttribute('data-source'), 'orientation-api');
  assert.match(get('source-explanation').textContent, /Screen Orientation API/);
  assert.match(get('layout-explanation').textContent, /横屏布局/);

  const canvas = get('demo-canvas');
  // 桩画布 CSS 420x260、DPR 2 => 后备 840x520，证明测量走新布局尺寸
  assert.equal(canvas.width, 840);
  assert.equal(canvas.height, 520);
  assert.match(get('canvas-measure').textContent, /420×260/);
  assert.equal(landscapeChip.dataset.active, 'true');
  const check = landscapeChip.querySelector('.chip-check');
  assert.match(check.textContent, /本地复算一致/);
});

test('旋转/输入过程中步骤与文字保留，步骤指示器更新', async () => {
  const { context, registry } = buildEnvironment();
  vm.runInContext(coreSource, context, { filename: 'orientation-core.js' });
  vm.runInContext(appSource, context, { filename: 'app.js' });
  await wait(80);
  const get = (id) => registry.get(id);

  const noteInput = get('note-input');
  noteInput.value = '旋转后必须保留的说明';
  noteInput.dispatch('input');
  assert.equal(get('note-echo').textContent, '旋转后必须保留的说明');
  assert.match(get('preserved-readout').textContent, /步骤 1 · 输入 10 字/);

  get('btn-step-next').dispatch('click');
  const stepItems = get('step-indicator').children;
  assert.equal(stepItems[1].className, 'active');
  assert.match(get('preserved-readout').textContent, /步骤 2 · 输入 10 字/);

  // 触发一次合成旋转（横屏），过渡结束后保留状态不变
  get('btn-rotate-once').dispatch('click');
  await wait(560);
  assert.equal(get('layout-root').getAttribute('data-direction'), 'landscape');
  assert.equal(get('note-input').value, '旋转后必须保留的说明');
  assert.equal(get('note-echo').textContent, '旋转后必须保留的说明');
  assert.match(get('preserved-readout').textContent, /步骤 2 · 输入 10 字/);
  assert.equal(stepItems[1].className, 'active');
  // 忙锁在过渡结束后释放
  assert.equal(get('layout-root').getAttribute('data-busy'), 'false');
  assert.equal(get('btn-rotate-once').disabled, false);
});

test('控制器实验台按钮驱动批量与溯源还原输出', async () => {
  const { context, registry } = buildEnvironment();
  vm.runInContext(coreSource, context, { filename: 'orientation-core.js' });
  vm.runInContext(appSource, context, { filename: 'app.js' });
  await wait(80);
  const get = (id) => registry.get(id);

  get('lab-batch').dispatch('click');
  await wait(150);
  const output = get('lab-output').textContent;
  assert.match(output, /首次批量处理/);
  assert.match(output, /rec-portrait-api → portrait \/ orientation-api/);
  assert.match(output, /整批输入版本：sha256:/);

  get('lab-error-remove').dispatch('click');
  await wait(250);
  const afterRemoval = get('lab-output').textContent;
  assert.match(afterRemoval, /预期出错/);
  assert.match(afterRemoval, /来源对象已移除/);
  assert.match(afterRemoval, /还原输入版本：sha256:/);
  assert.match(afterRemoval, /classify\.go/);
  assert.match(afterRemoval, /仍存在=false/);
});

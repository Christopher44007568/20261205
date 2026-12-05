const test = require('node:test');
const assert = require('node:assert/strict');
const runnerModule = require('./runner.js');

const viewport = { id: 'narrow', label: '窄屏', width: 375, height: 800 };
const page = { id: 'cards', title: '卡片', path: '/testpages/cards.html', version: 'v1' };
const spec = { pages: [page], viewports: [viewport], zooms: [1.25, 1.5, 2] };

function fakeHost() {
  const children = [];
  const doc = {
    defaultView: {
      setTimeout: () => 1,
      clearTimeout() {},
    },
    createElement() {
      const frame = {
        style: {},
        dataset: {},
        setAttribute() {},
        _loadListeners: [],
        addEventListener(name, cb) {
          if (name === 'load') {
            this._loadListeners.push(cb);
            Promise.resolve().then(() => cb());
          }
        },
        removeEventListener(name, cb) {
          if (name === 'load') {
            this._loadListeners = this._loadListeners.filter((fn) => fn !== cb);
          }
        },
        appendChild() {},
        parentElement: { removeChild() {} },
        contentWindow: {
          setTimeout: () => 1,
          clearTimeout() {},
          requestAnimationFrame: (cb) => {
            Promise.resolve().then(cb);
            return 1;
          },
          cancelAnimationFrame() {},
        },
        contentDocument: {
          documentElement: { style: {} },
          querySelectorAll: () => [],
          createRange: () => ({ selectNodeContents() {}, getBoundingClientRect: () => ({}) }),
          defaultView: {
            innerWidth: 375,
            innerHeight: 800,
            getComputedStyle: () => ({
              whiteSpace: 'normal',
              textOverflow: 'clip',
              overflowX: 'visible',
              overflowY: 'visible',
              height: 'auto',
            }),
          },
          activeElement: null,
        },
      };
      children.push(frame);
      frame.ownerDocument = doc;
      return frame;
    },
  };
  return {
    host: { ownerDocument: doc, appendChild() {} },
    frames: children,
  };
}

function cachedFetch() {
  return async (url) => {
    assert.match(url, /engineVersion=engine-2026/);
    return {
      ok: true,
      status: 200,
      json: async () => ({
        combo: { pageId: 'cards', viewportId: 'narrow' },
        findings: [{ id: 'f_cached' }],
      }),
    };
  };
}

test('buildCombos expands pages × viewports × zooms', () => {
  const combos = runnerModule.buildCombos(spec);
  assert.equal(combos.length, 3);
  assert.deepEqual(
    combos.map((c) => c.zoom),
    [1.25, 1.5, 2]
  );
});

test('matching versions are served from cache and no iframe is created', async () => {
  const { host, frames } = fakeHost();
  const runner = new runnerModule.AuditRunner({ host, fetchImpl: cachedFetch() });
  const events = [];
  const out = await runner.run(spec, {
    onProgress: (e) => events.push(e.type),
  });
  assert.equal(out.canceled, false);
  assert.equal(frames.length, 0, 'cache hits must not mount a sandbox iframe');
  assert.deepEqual(events, ['cache', 'cache', 'cache']);
  assert.ok(out.results.every((r) => r.cache === true));
});

test('stale combos are measured again and posted back', async () => {
  const { host, frames } = fakeHost();
  const calls = [];
  const fetchImpl = async (url, options) => {
    calls.push({ url, method: (options && options.method) || 'GET' });
    if (!options || !options.method) {
      return {
        ok: false,
        status: 409,
        json: async () => ({ error: 'stale' }),
      };
    }
    return {
      ok: true,
      status: 200,
      json: async () => ({ findings: [] }),
    };
  };
  const runner = new runnerModule.AuditRunner({ host, fetchImpl });
  const out = await runner.run(spec, { onProgress() {} });
  await Promise.resolve();
  assert.equal(frames.length, 1, 'one reusable sandbox iframe for all combos');
  assert.equal(calls.filter((c) => c.method === 'POST').length, 3);
  assert.ok(out.results.every((r) => r.cache === false && r.canceled !== true));
  runner.dispose();
});

test('cancellation aborts fetches, marks combos canceled and tears down iframe', async () => {
  const { host, frames } = fakeHost();
  let rejectCurrent = null;
  const runner = new runnerModule.AuditRunner({
    host,
    fetchImpl: async (_url, options) => {
      if (options && options.signal) {
        return new Promise((_resolve, reject) => {
          rejectCurrent = reject;
          options.signal.addEventListener('abort', () => {
            const err = new Error('aborted');
            err.name = 'AbortError';
            reject(err);
          });
        });
      }
      throw new Error('unexpected');
    },
  });
  const runPromise = runner.run(spec, { onProgress() {} });
  await Promise.resolve();
  runner.cancel();
  const out = await runPromise;
  assert.equal(out.canceled, true);
  assert.ok(out.results.every((r) => r.canceled === true));
  runner.dispose();
  assert.equal(frames.length, 0, 'no sandbox iframe should survive cancellation + dispose');
  assert.ok(rejectCurrent, 'the in-flight fetch must have been wired to the abort signal');
});

test('measureDocument returns findings carrying page, viewport and zoom evidence', () => {
  const { host } = fakeHost();
  const frame = host.ownerDocument.createElement();
  const doc = frame.contentDocument;
  const combo = { page, viewport, zoom: 2 };
  const measured = runnerModule.measureDocument(
    require('./engine.js'),
    doc,
    combo,
    { cancelled: false }
  );
  assert.equal(measured.scrollProfile.scrollOk, true);
  assert.match(measured.scrollProfile.scrollNote, /页面级滚动/);
  assert.ok(Array.isArray(measured.findings));
});

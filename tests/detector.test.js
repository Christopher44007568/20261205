import test from 'node:test';
import assert from 'node:assert/strict';

import { FontFlickerDetector } from '../web/js/detector.js';

function fakeElement(box, text) {
  return {
    textContent: text,
    style: {},
    offsetHeight: box.height,
    _rect: box,
    getBoundingClientRect() { return { ...this._rect }; },
  };
}

function makeEnv({ loadFails = null, widthShift = 6, missing = [] } = {}) {
  const calls = { loads: 0, applies: 0, coverage: 0, steps: [], measurements: [] };
  const elements = {
    r1: fakeElement({ left: 0, top: 0, width: 100, height: 20 }, 'hello A'),
    r2: fakeElement({ left: 0, top: 40, width: 140, height: 24 }, '中文标题'),
  };
  const doc = {
    fonts: {
      add() {},
      ready: Promise.resolve(),
    },
    createElement() {
      return {
        width: 0,
        height: 0,
        getContext() {
          return {
            clearRect() {},
            fillText() {},
            measureText: (char) => ({ width: 10 + char.charCodeAt(0) % 7 + widthShift * 0.1 }),
            getImageData: () => ({ data: new Uint8ClampedArray(64 * 64 * 4).fill(0) }),
          };
        },
      };
    },
    defaultView: { getComputedStyle: () => ({ lineHeight: '20px' }) },
  };

  class FakeFontFace {
    constructor(family, source) {
      this.family = family;
      this.source = source;
    }
    async load() {
      calls.loads += 1;
      if (loadFails) {
        const err = new Error('load failed');
        err.name = loadFails;
        throw err;
      }
      return this;
    }
  }

  const api = {
    async postStep(step) { calls.steps.push(step); return { step, deduplicated: false }; },
    async putMeasurement(m) { calls.measurements.push(m); return m; },
    async confirm(id) { return id; },
  };

  const detector = new FontFlickerDetector({
    api,
    doc,
    fontFaceCtor: FakeFontFace,
    setTimeoutFn: (cb) => setTimeout(cb, 10_000),
  });
  // Override canvas-dependent coverage with deterministic results.
  detector.metrics.missingRunes = async () => { calls.coverage += 1; return [...missing]; };
  detector.metrics.inkRatio = () => 0.2;
  detector.metrics.glyphWidths = (text) => [...text].map((_, i) => 10 + i);

  const regions = [
    { id: 'r1', element: elements.r1, text: 'hello A', fallbackFamily: 'serif' },
    { id: 'r2', element: elements.r2, text: '中文标题', fallbackFamily: 'serif' },
  ];
  return { detector, calls, regions, elements };
}

test('full detection records fallback->final layout and separate readability stats', async () => {
  const { detector, calls, regions } = makeEnv();
  const resource = { id: 'f1', family: 'Test Sans', url: '/api/fonts/f1/raw' };
  const result = await detector.detect(resource, { strategy: 'swap', regions, timeoutMs: 200 });
  assert.deepEqual(result.regionIds.sort(), ['r1', 'r2']);
  assert.equal(calls.loads, 1);
  assert.equal(detector.measurements.length, 2);
  for (const m of detector.measurements) {
    assert.equal(m.diagnostic, 'ok');
    assert.ok(m.fallback.box);
    assert.ok(m.final.box);
    assert.ok('maxShift' in m.layout);
    assert.equal(m.readability.sampledChars > 0, true);
  }
});

test('timeout and missing fonts get distinct diagnostics without final snapshots', async () => {
  const timeoutEnv = makeEnv({ loadFails: 'TimeoutError' });
  const timeoutResult = await timeoutEnv.detector.detect(
    { id: 'f2', family: 'Slow', url: '/slow' },
    { strategy: 'block', regions: timeoutEnv.regions, timeoutMs: 50 },
  );
  assert.equal(timeoutResult.loadResult.diagnostic, 'timeout');
  assert.equal(timeoutEnv.detector.measurements[0].diagnostic, 'timeout');
  assert.equal(timeoutEnv.detector.measurements[0].final, null);

  const missingEnv = makeEnv({ loadFails: 'NetworkError' });
  const missingResult = await missingEnv.detector.detect(
    { id: 'f3', family: 'Ghost', url: '/ghost' },
    { strategy: 'swap', regions: missingEnv.regions, timeoutMs: 50 },
  );
  assert.equal(missingResult.loadResult.diagnostic, 'missing-font');
});

test('missing glyphs are reported per region as their own diagnostic', async () => {
  const env = makeEnv();
  env.detector.metrics.missingRunes = async (text) =>
    (text.includes('中') ? ['中', '文'] : []);
  await env.detector.detect(
    { id: 'f4', family: 'Latin Only', url: '/latin' },
    { strategy: 'swap', regions: env.regions, timeoutMs: 100 },
  );
  const r2 = env.detector.measurements.find((m) => m.regionId === 'r2');
  assert.equal(r2.diagnostic, 'missing-glyph');
  assert.equal(r2.readability.missingChars, 2);
  const r1 = env.detector.measurements.find((m) => m.regionId === 'r1');
  assert.equal(r1.diagnostic, 'ok');
});

test('incremental update recomputes only regions intersecting the dirty area', async () => {
  const env = makeEnv();
  const resource = { id: 'f5', family: 'Shift', url: '/shift' };
  await env.detector.detect(resource, { strategy: 'swap', regions: env.regions, timeoutMs: 100 });
  assert.equal(env.calls.measurements.length, 2);

  // Only r2's rectangle is dirty after a filter/layout change.
  const before = env.calls.measurements.length;
  await env.detector.detect(resource, {
    strategy: 'swap',
    regions: env.regions,
    timeoutMs: 100,
    dirtyRects: [{ x: 0, y: 40, width: 200, height: 30 }],
  });
  const newOnes = env.calls.measurements.slice(before);
  assert.deepEqual(newOnes.map((m) => m.regionId), ['r2']);
});

test('an explicit dirty rectangle filters even the first detection', async () => {
  const env = makeEnv();
  const resource = { id: 'f5b', family: 'First', url: '/first' };
  const result = await env.detector.detect(resource, {
    strategy: 'swap',
    regions: env.regions,
    timeoutMs: 100,
    dirtyRects: [{ x: 0, y: 40, width: 200, height: 30 }],
  });
  assert.deepEqual(result.regionIds, ['r2']);
  assert.equal(env.calls.measurements.length, 1);

  // A full run without the filter still covers every region.
  const full = await env.detector.detect(resource, {
    strategy: 'swap',
    regions: env.regions,
    timeoutMs: 100,
  });
  assert.deepEqual(full.regionIds.sort(), ['r1', 'r2']);
});

test('confirmed results are skipped when the strategy switches', async () => {
  const env = makeEnv();
  const resource = { id: 'f6', family: 'Switchable', url: '/switch' };
  await env.detector.detect(resource, { strategy: 'swap', regions: env.regions, timeoutMs: 100 });
  await env.detector.confirm('f6-swap-r1');

  await env.detector.detect(resource, { strategy: 'block', regions: env.regions, timeoutMs: 100 });
  const strategiesPerRegion = env.detector.measurements
    .filter((m) => m.regionId === 'r1')
    .map((m) => m.strategy)
    .sort();
  assert.deepEqual(strategiesPerRegion, ['block', 'swap']);
  const swapR1 = env.detector.measurements.find((m) => m.id === 'f6-swap-r1');
  assert.equal(swapR1.confirmed, true);
});

test('repeated detection of one resource reuses the in-flight timer instead of stacking', async () => {
  const env = makeEnv();
  const gate = Promise.withResolvers();
  env.detector.metrics.missingRunes = () => gate.promise;
  const resource = { id: 'f7', family: 'Concurrent', url: '/c' };
  const first = env.detector.detect(resource, { strategy: 'swap', regions: env.regions, timeoutMs: 500 });
  const second = env.detector.detect(resource, { strategy: 'swap', regions: env.regions, timeoutMs: 500 });
  assert.equal(second, first);
  assert.equal(env.detector.activeTimers.size, 1);
  gate.resolve([]);
  await first;
  await second;
  assert.equal(env.detector.activeTimers.size, 0);
});

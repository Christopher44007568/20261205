// 屏幕方向适配器核心的可重复验证（Node 内置 test runner，无第三方依赖）。
// 运行：node --test scripts/verify-adapter.mjs
import test from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import path from 'node:path';

const require = createRequire(import.meta.url);
const Core = require('../web/orientation-core.js');
const scriptDir = path.dirname(fileURLToPath(import.meta.url));
const fixture = JSON.parse(
  readFileSync(path.join(scriptDir, '..', 'internal', 'orientation', 'testdata', 'samples.json'), 'utf8')
);

test('全部受控样例的本地判定与 Go 控制器期望一致', () => {
  assert.ok(fixture.samples.length >= 7, '受控样例数量应覆盖全部边界');
  for (const sample of fixture.samples) {
    const decision = Core.classifyObservation(sample.observation);
    const expected = sample.expected;
    assert.equal(decision.direction, expected.direction, `${sample.id}: direction`);
    assert.equal(decision.source, expected.source, `${sample.id}: source`);
    assert.equal(decision.sourceReason || '', expected.sourceReason || '', `${sample.id}: sourceReason`);
    assert.equal(decision.layoutMode, expected.layoutMode, `${sample.id}: layoutMode`);
    assert.equal(decision.remeasureTrigger, expected.remeasureTrigger, `${sample.id}: remeasureTrigger`);
    assert.ok(decision.sourceLabel.length > 0, `${sample.id}: sourceLabel 非空`);
  }

  const locked = Core.classifyObservation(fixture.samples.find((s) => s.id === 'sample-rotation-locked').observation);
  assert.match(locked.sourceLabel, /旋转锁定/);
  const unsupported = Core.classifyObservation(
    fixture.samples.find((s) => s.id === 'sample-api-unsupported-landscape').observation
  );
  assert.match(unsupported.sourceLabel, /不支持方向 API/);
});

test('边界分类：方形视口、未知类型、缺 API 信号均有确定降级', () => {
  const square = Core.classifyObservation({
    apiSupported: true, locked: false,
    orientation: { type: 'portrait-primary', angle: 0 },
    viewport: { width: 100, height: 100 }
  });
  assert.equal(square.direction, 'portrait');
  assert.equal(square.source, 'orientation-api');

  const unknownType = Core.classifyObservation({
    apiSupported: true, locked: false,
    orientation: { type: 'mystery-orientation', angle: 0 },
    viewport: { width: 800, height: 400 }
  });
  assert.equal(unknownType.direction, 'landscape');
  assert.equal(unknownType.source, 'size-fallback');
  assert.equal(unknownType.sourceReason, 'size-change');

  const noSignal = Core.classifyObservation({
    apiSupported: true, locked: false,
    orientation: { type: '', angle: 0 },
    viewport: { width: 390, height: 844 }
  });
  assert.equal(noSignal.source, 'size-fallback');
});

test('输入校验返回带位置的错误对象', () => {
  const bad = Core.validateObservation({
    apiSupported: true, orientation: { type: 'portrait-primary' },
    viewport: { width: 0, height: 844 }
  });
  assert.equal(bad.code, 'INVALID_VIEWPORT');
  assert.match(bad.location, /orientation-core\.js/);
  assert.equal(Core.validateObservation({ viewport: { width: 10, height: 10 } }), null);
});

test('旋转期间并发重复触发被忙锁拒绝，步骤与输入保留', async () => {
  const hostEvents = [];
  const host = {
    setBusy(busy, reason) { hostEvents.push(['busy', busy, reason]); },
    measureLayout(decision) {
      return decision.direction === 'landscape'
        ? { metrics: Core.canvasMetrics(844, 390, 2) }
        : { metrics: Core.canvasMetrics(390, 844, 2) };
    },
    applyLayout() {}, renderSource() {}, onSettled() {},
    onDuplicateRejected(info) { hostEvents.push(['reject', info.reason]); }
  };
  const adapter = Core.createAdapter({
    host,
    delayFn: (ms) => new Promise((resolve) => setTimeout(resolve, ms))
  });
  adapter.setStep(2);
  adapter.setNote('旋转中不能丢失的输入');

  const landscapeSample = fixture.samples.find((s) => s.id === 'sample-landscape-api');
  const [first, second] = await Promise.all([
    adapter.requestTransition(landscapeSample.observation, { delayMs: 30 }),
    adapter.requestTransition(landscapeSample.observation, { delayMs: 30 })
  ]);

  assert.equal(first.accepted, true);
  assert.equal(second.accepted, false);
  assert.equal(second.reason, 'rotation-busy');
  assert.equal(adapter.state.droppedDuplicates, 1);
  assert.deepEqual(adapter.getPreserved(), {
    step: 2, note: '旋转中不能丢失的输入', noteLength: 10
  });
  assert.equal(adapter.state.direction, 'landscape');
  assert.equal(adapter.state.measurement.metrics.cssWidth, 844);
  assert.equal(adapter.state.measurement.metrics.backingWidth, 1688);
  assert.ok(hostEvents.some((e) => e[0] === 'reject' && e[1] === 'rotation-busy'));

  // 恢复竖屏后串行触发可再次进行，且使用新的测量值而非旧坐标。
  const portraitSample = fixture.samples.find((s) => s.id === 'sample-portrait-api');
  const again = await adapter.requestTransition(portraitSample.observation, { delayMs: 1 });
  assert.equal(again.accepted, true);
  assert.equal(adapter.state.direction, 'portrait');
  assert.equal(adapter.state.measurement.metrics.cssWidth, 390);
  assert.equal(adapter.getPreserved().step, 2);
  assert.equal(adapter.getPreserved().noteLength, 10);
});

test('坐标映射使用事件时刻的新鲜 rect，旧缓存坐标会得到不同结果', () => {
  const metrics = Core.canvasMetrics(400, 200, 1);
  const staleRect = { left: 0, top: 0, width: 800, height: 400 };
  const freshRect = { left: 20, top: 10, width: 400, height: 200 };
  const clientX = 220;
  const clientY = 110;

  const stalePoint = Core.mapPointerToCanvas(clientX, clientY, staleRect, metrics);
  const freshPoint = Core.mapPointerToCanvas(clientX, clientY, freshRect, metrics);

  assert.notDeepEqual(stalePoint, freshPoint);
  assert.equal(freshPoint.x, 200);
  assert.equal(freshPoint.y, 100);
  assert.equal(freshPoint.nx, 0.5);
  assert.equal(freshPoint.ny, 0.5);
  assert.equal(stalePoint.x, 110);
  assert.equal(stalePoint.y, 55);
});

test('canvasMetrics 按 DPR 计算后备分辨率', () => {
  const metrics = Core.canvasMetrics(390.4, 844.6, 2);
  assert.equal(metrics.backingWidth, 781);
  assert.equal(metrics.backingHeight, 1689);
});

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { isClipped, classifyMetrics, buildAuditItems, summarizeAudit, controlSelector } from '../cmd/server/assets/js/truncation.js';
import { diffCommits, compareEngineResults } from '../cmd/server/assets/js/compare.js';
import { render } from '../cmd/server/assets/js/engine.js';

test('nowrap labels clip on horizontal overflow', () => {
  assert.equal(isClipped({ mode: 'nowrap', scrollWidth: 320, clientWidth: 120, scrollHeight: 20, clientHeight: 20 }), true);
  assert.equal(isClipped({ mode: 'nowrap', scrollWidth: 120, clientWidth: 120, scrollHeight: 20, clientHeight: 20 }), false);
  assert.equal(isClipped({ mode: 'nowrap', scrollWidth: 121, clientWidth: 120, scrollHeight: 20, clientHeight: 20 }), false, '1px tolerance');
});

test('clamped blocks clip on vertical overflow', () => {
  assert.equal(isClipped({ mode: 'clamp', scrollWidth: 300, clientWidth: 300, scrollHeight: 120, clientHeight: 60 }), true);
  assert.equal(isClipped({ mode: 'clamp', scrollWidth: 300, clientWidth: 300, scrollHeight: 60, clientHeight: 60 }), false);
});

test('buildAuditItems keeps only clipped controls sorted by overflow', () => {
  const items = buildAuditItems([
    { id: 'ok', key: 'k.ok', text: '短', found: true, metrics: { mode: 'nowrap', scrollWidth: 10, clientWidth: 100, scrollHeight: 16, clientHeight: 16 } },
    { id: 'big', key: 'k.big', text: '很长的伪译文'.repeat(5), found: true, metrics: { mode: 'nowrap', scrollWidth: 900, clientWidth: 120, scrollHeight: 16, clientHeight: 16 } },
    { id: 'mid', key: 'k.mid', text: '中等', found: true, metrics: { mode: 'nowrap', scrollWidth: 200, clientWidth: 120, scrollHeight: 16, clientHeight: 16 } },
    { id: 'missing', key: 'k.missing', text: 'x', found: false, metrics: { mode: 'nowrap', scrollWidth: 999, clientWidth: 10, scrollHeight: 16, clientHeight: 16 } },
  ]);
  assert.deepEqual(items.map((i) => i.id), ['big', 'mid']);
  assert.equal(items[0].overflowPx, 780);
  const summary = summarizeAudit(items);
  assert.equal(summary.truncatedCount, 2);
  assert.deepEqual(summary.ids, ['big', 'mid']);
});

test('classifyMetrics reports overflow pixels', () => {
  const c = classifyMetrics({ mode: 'clamp', scrollWidth: 100, clientWidth: 100, scrollHeight: 90, clientHeight: 60 });
  assert.equal(c.clipped, true);
  assert.equal(c.overflowPx, 30);
});

test('controlSelector escapes ids', () => {
  assert.equal(controlSelector('save'), '[data-control-id="save"]');
  assert.match(controlSelector('a"b'), /\\"/);
});

test('diffCommits classifies added removed changed unchanged', () => {
  const a = { version: 1, records: [
    { id: 'r1', source: '原文一' }, { id: 'r2', source: '原文二' }, { id: 'r3', source: '保留' },
  ] };
  const b = { version: 2, records: [
    { id: 'r2', source: '原文二改' }, { id: 'r3', source: '保留' }, { id: 'r4', source: '新增' },
  ] };
  const diff = diffCommits(a, b);
  assert.equal(diff.summary.added, 1);
  assert.equal(diff.summary.removed, 1);
  assert.equal(diff.summary.changed, 1);
  assert.equal(diff.summary.unchanged, 1);
  assert.equal(diff.added[0].key, 'r4');
  assert.equal(diff.removed[0].key, 'r1');
  assert.equal(diff.changed[0].key, 'r2');
});

test('engine parity helper accepts identical renders and flags drift', () => {
  const sources = ['保存（Ctrl+S）', '{name} 你好'];
  const local = sources.map((s) => ({ id: s, ...render(s, { ratio: 2 }) }));
  const remote = sources.map((s) => render(s, { ratio: 2 }));
  const ok = compareEngineResults(local, remote);
  assert.equal(ok.inSync, true);
  assert.equal(ok.matched, 2);
  const drifted = compareEngineResults(local, [render(sources[0], { ratio: 3 }), remote[1]]);
  assert.equal(drifted.inSync, false);
  assert.equal(drifted.mismatches.length, 1);
});

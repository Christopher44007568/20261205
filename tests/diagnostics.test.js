import test from 'node:test';
import assert from 'node:assert/strict';

import {
  DIAGNOSTIC,
  affectedRegions,
  classifyLoad,
  diffLayout,
  diffReadability,
  mergeMeasurement,
  pendingWork,
  summarizeRollup,
  uniqueRunKey,
} from '../web/js/diagnostics.js';

test('classifyLoad distinguishes the three failure diagnostics', () => {
  assert.equal(classifyLoad({ loaded: false, errorName: 'NetworkError' }), DIAGNOSTIC.MISSING_FONT);
  assert.equal(classifyLoad({ loaded: false, timedOut: true }), DIAGNOSTIC.TIMEOUT);
  assert.equal(classifyLoad({ loaded: false, errorName: 'TimeoutError' }), DIAGNOSTIC.TIMEOUT);
  assert.equal(classifyLoad({ loaded: true, hasGlyphCoverage: false }), DIAGNOSTIC.MISSING_GLYPH);
  assert.equal(classifyLoad({ loaded: true, hasGlyphCoverage: true }), DIAGNOSTIC.OK);
});

test('diffLayout quantifies geometry displacement independently of readability', () => {
  const before = { x: 0, y: 10, width: 100, height: 20 };
  const after = { x: 4, y: 12, width: 112, height: 22 };
  const stats = diffLayout(before, after, [10, 20, 30], [11, 20, 29]);
  assert.deepEqual(
    { x: stats.deltaX, y: stats.deltaY, w: stats.deltaWidth, h: stats.deltaHeight },
    { x: 4, y: 2, w: 12, h: 2 },
  );
  assert.equal(stats.maxShift, 12);
  assert.equal(stats.shiftedGlyphs, 2);
});

test('diffReadability keeps coverage and ink metrics separate', () => {
  const stats = diffReadability({
    sampledRunes: ['a', 'b', '中', '文'],
    missingRunes: ['中', '文'],
    inkBefore: 0.21,
    inkAfter: 0.13,
  });
  assert.equal(stats.sampledChars, 4);
  assert.equal(stats.missingChars, 2);
  assert.equal(stats.coverageRatio, 0.5);
  assert.equal(stats.inkDelta, -0.08);
  assert.deepEqual(stats.affectedRunes, ['中', '文']);
});

test('affectedRegions returns only regions intersecting dirty rectangles', () => {
  const regions = [
    { id: 'r1', box: { x: 0, y: 0, width: 50, height: 20 } },
    { id: 'r2', box: { x: 100, y: 0, width: 50, height: 20 } },
    { id: 'r3', box: { x: 200, y: 0, width: 50, height: 20 } },
  ];
  const dirty = [{ x: 40, y: 0, width: 80, height: 20 }];
  assert.deepEqual(affectedRegions(regions, dirty).sort(), ['r1', 'r2']);
  assert.deepEqual(affectedRegions(regions, []).sort(), ['r1', 'r2', 'r3']);
});

test('pendingWork skips confirmed triples and honours strategy/region filters', () => {
  const measurements = [
    { resourceId: 'f1', strategy: 'swap', regionId: 'r1', confirmed: true },
    { resourceId: 'f1', strategy: 'swap', regionId: 'r2', confirmed: false },
    { resourceId: 'f2', strategy: 'block', regionId: 'r1', confirmed: false },
  ];
  assert.equal(pendingWork(measurements).length, 2);
  assert.deepEqual(
    pendingWork(measurements, { strategy: 'swap' }),
    [{ resourceId: 'f1', strategy: 'swap', regionId: 'r2' }],
  );
  assert.deepEqual(
    pendingWork(measurements, { regionIds: ['r1'] }).map((item) => item.resourceId),
    ['f2'],
  );
});

test('mergeMeasurement overwrites instead of stacking repeated detection', () => {
  let list = [];
  list = mergeMeasurement(list, { resourceId: 'f1', strategy: 'swap', regionId: 'r1', layout: { maxShift: 1 } });
  list = mergeMeasurement(list, { resourceId: 'f1', strategy: 'swap', regionId: 'r1', layout: { maxShift: 7 } });
  assert.equal(list.length, 1);
  assert.equal(list[0].layout.maxShift, 7);
});

test('summarizeRollup tallies layout and readability changes separately', () => {
  const rollup = summarizeRollup([
    { confirmed: true, diagnostic: 'ok', layout: { maxShift: 6, shiftedGlyphs: 3 }, readability: { missingChars: 0 } },
    { confirmed: false, diagnostic: 'missing-glyph', layout: { maxShift: 0, shiftedGlyphs: 0 }, readability: { missingChars: 4 } },
    { confirmed: false, diagnostic: 'timeout', layout: { maxShift: 0.2, shiftedGlyphs: 0 }, readability: { missingChars: 0 } },
  ]);
  assert.equal(rollup.confirmed, 1);
  assert.equal(rollup.diagnostics['missing-glyph'], 1);
  assert.equal(rollup.diagnostics.timeout, 1);
  assert.equal(rollup.layout.affected, 1);
  assert.equal(rollup.layout.shiftedGlyphs, 3);
  assert.equal(rollup.readability.regionsWithMissing, 1);
  assert.equal(rollup.readability.missingChars, 4);
});

test('uniqueRunKey collapses repeat detection of one resource/strategy', () => {
  assert.equal(uniqueRunKey('f1', 'swap'), uniqueRunKey('f1', 'swap'));
  assert.notEqual(uniqueRunKey('f1', 'swap'), uniqueRunKey('f1', 'block'));
});

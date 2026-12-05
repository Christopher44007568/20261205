import test from 'node:test';
import assert from 'node:assert/strict';

import { analyzeOcclusion, visibleRingArea, clampRectTo, expandRect, ringBand } from '../js/core/geometry.js';

const ring = { width: 3, offset: 2, color: '#1d4ed8' };
const target = { x: 100, y: 100, width: 80, height: 40 };

test('unobstructed ring is fully visible', () => {
  const result = analyzeOcclusion(target, ring, [], []);
  assert.equal(result.ratio, 1);
  assert.equal(result.blockedArea, 0);
  assert.equal(result.clipped, false);
});

test('sibling painted above blocks part of the ring band', () => {
  const { outer } = ringBand(target, ring);
  // A sibling covering the top edge band of the ring.
  const sibling = {
    id: 'overlay',
    rect: { x: outer.x, y: outer.y, width: outer.width, height: ring.width },
    zIndex: 10,
  };
  const result = analyzeOcclusion(target, ring, [sibling], []);
  assert.ok(result.ratio < 1, 'ring should be partially blocked');
  assert.equal(result.blockers[0].id, 'overlay');
  assert.ok(result.blockedArea > 0);
});

test('scroll container clips ring extending beyond viewport area', () => {
  const clip = { x: 110, y: 110, width: 60, height: 20 };
  const full = visibleRingArea(target, ring, []);
  const clipped = visibleRingArea(target, ring, [clip]);
  assert.ok(clipped < full, `clipped=${clipped} full=${full}`);
  const result = analyzeOcclusion(target, ring, [], [clip]);
  assert.equal(result.clipped, true);
  assert.ok(result.ratio < 1);
});

test('fully clipped ring reports zero visibility', () => {
  const clip = { x: 0, y: 0, width: 10, height: 10 };
  const result = analyzeOcclusion(target, ring, [], [clip]);
  assert.equal(result.ratio, 0);
});

test('negative offset still renders an outside band', () => {
  const tight = { width: 2, offset: -2 };
  const band = ringBand(target, tight);
  // Offset -2 sits inside the target; adding width 2 lands on the target edge.
  assert.equal(band.inner.x, target.x + 2);
  assert.equal(band.outer.x, target.x);
  assert.deepEqual(clampRectTo(expandRect(target, 5), { x: 90, y: 90, width: 200, height: 200 }), expandRect(target, 5));
});

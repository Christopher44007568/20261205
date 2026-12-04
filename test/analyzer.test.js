import test from 'node:test';
import assert from 'node:assert/strict';
import { LayerAnalyzer } from '../web/debugger/analyzer.js';
import { buildPaintOrder, isStackingContext } from '../web/debugger/stackutil.js';

function baseNode(id, over = {}) {
  return {
    id,
    parentId: 'root',
    nearestScId: 'root',
    label: id,
    hidden: false,
    position: 'static',
    zIndex: null,
    display: 'block',
    float: 'none',
    opacity: 1,
    isolation: 'auto',
    mixBlendMode: 'normal',
    filter: 'none',
    transform: 'none',
    willChange: 'auto',
    scrollable: false,
    clipsContent: false,
    rect: { x: 0, y: 0, width: 100, height: 100 },
    clipRect: null,
    ...over,
  };
}

function fixture() {
  return [
    { ...baseNode('root'), parentId: null, nearestScId: 'root', rootSc: true },
    baseNode('low', { zIndex: 1, position: 'relative', rect: { x: 0, y: 0, width: 200, height: 200 } }),
    baseNode('high', { zIndex: 10, position: 'absolute', rect: { x: 50, y: 50, width: 100, height: 100 } }),
    baseNode('hiddenLayer', {
      zIndex: 20,
      position: 'absolute',
      hidden: true,
      rect: { x: 60, y: 60, width: 80, height: 80 },
    }),
    baseNode('clipper', {
      isolation: 'isolate',
      clipsContent: true,
      rect: { x: 0, y: 0, width: 120, height: 120 },
      clipRect: { x: 0, y: 0, width: 120, height: 120 },
    }),
    baseNode('clippedChild', {
      parentId: 'clipper',
      nearestScId: 'clipper',
      position: 'absolute',
      zIndex: 2,
      rect: { x: 80, y: 80, width: 100, height: 100 },
    }),
  ];
}

test('paint order places higher z-index above lower within same scope', () => {
  const analyzer = new LayerAnalyzer(fixture());
  const order = analyzer.paintOrder;
  assert.ok(order.indexOf('low') < order.indexOf('high'));
  assert.ok(order.indexOf('high') < order.indexOf('hiddenLayer'));
});

test('occlusion reports actual overlap and coverage ratio', () => {
  const analyzer = new LayerAnalyzer(fixture());
  const { coveredBy } = analyzer.occlusionFor('low');
  const upperIds = coveredBy.map((pair) => pair.upperId);
  assert.deepEqual(upperIds, ['high', 'hiddenLayer']);
  const highPair = coveredBy.find((pair) => pair.upperId === 'high');
  assert.equal(highPair.overlap.width, 100);
  assert.equal(highPair.overlap.height, 100);
});

test('hidden nodes keep relations; view filter only hides them from results', () => {
  const analyzer = new LayerAnalyzer(fixture());
  const all = analyzer.occlusionFor('low', { includeHidden: true });
  const visible = analyzer.occlusionFor('low', { includeHidden: false });
  assert.ok(all.coveredBy.some((pair) => pair.upperId === 'hiddenLayer'));
  assert.ok(!visible.coveredBy.some((pair) => pair.upperId === 'hiddenLayer'));
  assert.ok(analyzer.get('hiddenLayer'), 'hidden descriptor remains in the graph');
});

test('z-index edit only invalidates affected stacking scopes', () => {
  const analyzer = new LayerAnalyzer(fixture());
  const before = analyzer.pairCache.get('low::high');
  const untouchedBefore = analyzer.pairCache.get('clipper::clippedChild');
  const affected = analyzer.applyZIndexChange('low', 30);
  assert.deepEqual(affected, ['root']);
  const after = analyzer.pairCache.get('high::low');
  assert.ok(after, 'pair key follows new paint order');
  const untouchedAfter = analyzer.pairCache.get('clipper::clippedChild');
  assert.equal(untouchedAfter, untouchedBefore, 'unrelated pair object is reused');
  assert.notEqual(after, before);
  assert.ok(analyzer.paintOrder.indexOf('high') < analyzer.paintOrder.indexOf('low'));
});

test('clipping ancestors shrink the effective rect', () => {
  const analyzer = new LayerAnalyzer(fixture());
  const rect = analyzer.effectiveRect('clippedChild');
  assert.deepEqual(rect, { x: 80, y: 80, width: 40, height: 40 });
});

test('ancestor chain marks stacking contexts, clippers and scrollers', () => {
  const nodes = fixture();
  nodes[4] = { ...nodes[4], scrollable: true };
  const analyzer = new LayerAnalyzer(nodes);
  const chain = analyzer.ancestorChain('clippedChild').map((item) => item.id);
  assert.deepEqual(chain, ['clippedChild', 'clipper', 'root']);
  const clipper = analyzer.ancestorChain('clippedChild').find((item) => item.id === 'clipper');
  assert.equal(clipper.clips, true);
  assert.equal(clipper.scrollable, true);
});

test('geometry change re-measures overlap after zoom', () => {
  const analyzer = new LayerAnalyzer(fixture());
  const before = analyzer.occlusionFor('low').coveredBy.length;
  analyzer.get('high').rect = { x: 400, y: 400, width: 10, height: 10 };
  analyzer.geometryChanged();
  const after = analyzer.occlusionFor('low').coveredBy;
  assert.ok(before > 0);
  assert.ok(!after.some((pair) => pair.upperId === 'high' && pair.overlap));
  assert.ok(after.some((pair) => pair.upperId === 'hiddenLayer' && pair.overlap),
    'hidden node relations remain in the graph');
});

test('stacking context detection covers common creators', () => {
  assert.equal(isStackingContext(baseNode('a', { rootSc: true })), true);
  assert.equal(isStackingContext(baseNode('b', { position: 'fixed' })), true);
  assert.equal(isStackingContext(baseNode('c', { position: 'relative', zIndex: 3 })), true);
  assert.equal(isStackingContext(baseNode('d', { opacity: 0.5 })), true);
  assert.equal(isStackingContext(baseNode('e', { transform: 'translateX(1px)' })), true);
  assert.equal(isStackingContext(baseNode('f', { position: 'relative' })), false);
  const order = buildPaintOrder([
    { ...baseNode('root'), parentId: null, rootSc: true },
    baseNode('neg', { position: 'absolute', zIndex: -1 }),
    baseNode('block'),
  ]);
  assert.deepEqual(order, ['root', 'neg', 'block']);
});

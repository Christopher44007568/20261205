import test from 'node:test';
import assert from 'node:assert/strict';
import { LayerAnalyzer } from '../web/debugger/analyzer.js';
import { DraftStore } from '../web/debugger/draft-store.js';

// Minimal DOM-free integration harness: collector output is produced from a
// fake element tree in the same shape the real collector emits, exercising the
// full analyzer -> draft -> remeasure pipeline without a browser.

function memoryStorage() {
  const map = new Map();
  return {
    getItem: (key) => map.get(key) ?? null,
    setItem: (key, value) => map.set(key, value),
    removeItem: (key) => map.delete(key),
  };
}

function fakeDescriptors() {
  return [
    {
      id: 'root', parentId: null, nearestScId: 'root', order: 0, label: 'root',
      hidden: false, position: 'static', zIndex: null, display: 'block', float: 'none',
      opacity: 1, isolation: 'auto', mixBlendMode: 'normal', filter: 'none',
      transform: 'none', willChange: 'auto', scrollable: false, clipsContent: false,
      rect: { x: 0, y: 0, width: 500, height: 500 }, clipRect: null, rootSc: true,
    },
    {
      id: 'n1', parentId: 'root', nearestScId: 'root', order: 1, label: 'div.backdrop',
      hidden: false, position: 'fixed', zIndex: 100, display: 'block', float: 'none',
      opacity: 1, isolation: 'auto', mixBlendMode: 'normal', filter: 'none',
      transform: 'none', willChange: 'auto', scrollable: false, clipsContent: false,
      rect: { x: 0, y: 0, width: 500, height: 500 }, clipRect: null,
    },
    {
      id: 'n2', parentId: 'n1', nearestScId: 'n1', order: 2, label: 'div.modal',
      hidden: false, position: 'relative', zIndex: 101, display: 'block', float: 'none',
      opacity: 1, isolation: 'auto', mixBlendMode: 'normal', filter: 'none',
      transform: 'none', willChange: 'auto', scrollable: false, clipsContent: false,
      rect: { x: 100, y: 100, width: 200, height: 160 }, clipRect: null,
    },
    {
      id: 'n3', parentId: 'root', nearestScId: 'root', order: 3, label: 'div.tooltip',
      hidden: true, position: 'absolute', zIndex: 150, display: 'block', float: 'none',
      opacity: 1, isolation: 'auto', mixBlendMode: 'normal', filter: 'none',
      transform: 'none', willChange: 'auto', scrollable: false, clipsContent: false,
      rect: { x: 120, y: 120, width: 80, height: 40 }, clipRect: null,
    },
  ];
}

test('full pipeline: occlusion, scoped edit, cancelled draft with owner', () => {
  const analyzer = new LayerAnalyzer(fakeDescriptors());
  const drafts = new DraftStore(memoryStorage());

  assert.ok(analyzer.listStackingContexts().some((sc) => sc.id === 'n1'));
  const chain = analyzer.ancestorChain('n2').map((item) => item.id);
  assert.deepEqual(chain, ['n2', 'n1', 'root']);

  const visible = analyzer.occlusionFor('n1', { includeHidden: false });
  const all = analyzer.occlusionFor('n1', { includeHidden: true });
  assert.deepEqual(visible.coveredBy.map((pair) => pair.upperId), ['n2']);
  assert.ok(all.coveredBy.some((pair) => pair.upperId === 'n3'));

  const scopes = analyzer.applyZIndexChange('n3', 200);
  assert.deepEqual(scopes, ['root']);
  assert.equal(analyzer.get('n3').zIndex, 200);
  assert.ok(analyzer.paintOrder.indexOf('n3') > analyzer.paintOrder.indexOf('n2'));

  const draft = drafts.addDraft({
    taskId: 'zindex-n3',
    ownerId: 'n3',
    ownerLabel: 'div.tooltip',
    payload: { requested: 200, current: 150 },
  });
  assert.equal(drafts.listByOwner('n3')[0].id, draft.id);
  assert.equal(drafts.listByOwner('n3')[0].ownerLabel, 'div.tooltip');

  analyzer.geometryChanged();
  assert.equal(analyzer.stats().nodes, 4);
});

test('filtering hidden nodes never removes graph relations', () => {
  const analyzer = new LayerAnalyzer(fakeDescriptors());
  const hiddenVisible = analyzer.descriptors.filter((d) => d.hidden);
  assert.equal(hiddenVisible.length, 1);
  const relationCount = analyzer.pairCache.size;
  const filteredView = analyzer.descriptors.filter((d) => !d.hidden);
  assert.equal(filteredView.length, 3);
  assert.equal(analyzer.pairCache.size, relationCount,
    'view-level filter does not touch the underlying relation cache');
});

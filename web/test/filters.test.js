import test from 'node:test';
import assert from 'node:assert/strict';
import { memoryStorage, makeRecord } from './helpers.js';
import { applyFilters, normalizeFilters, isFilterActive, availableContainers } from '../static/js/filters.js';
import { CAUSES } from '../static/js/causes.js';

function dataset() {
  return [
    makeRecord({ id: 'a', cause: CAUSES.INSERTION, containerId: 'feed', selector: '#banner' }),
    makeRecord({ id: 'b', cause: CAUSES.FONT, containerId: 'header', selector: 'h1.title' }),
    makeRecord({ id: 'c', cause: CAUSES.IMAGE, containerId: 'feed', selector: 'img.cover' }),
  ];
}

test('filtering narrows the view without mutating stored records', () => {
  const storage = memoryStorage();
  storage.saveRecords(dataset());

  const view = applyFilters(storage.getRecords(), normalizeFilters({ causes: [CAUSES.FONT] }));
  assert.deepEqual(view.map((rec) => rec.id), ['b']);
  assert.equal(storage.getRecords().length, 3);

  const feedView = applyFilters(storage.getRecords(), normalizeFilters({ containerId: 'feed' }));
  assert.deepEqual(feedView.map((rec) => rec.id).sort(), ['a', 'c']);

  const textView = applyFilters(storage.getRecords(), normalizeFilters({ selector: 'COVER' }));
  assert.deepEqual(textView.map((rec) => rec.id), ['c']);
});

test('filters can be combined and reset', () => {
  const records = dataset();
  const combined = applyFilters(records, { causes: [CAUSES.IMAGE], containerId: 'feed' });
  assert.deepEqual(combined.map((rec) => rec.id), ['c']);
  assert.equal(isFilterActive({ causes: [CAUSES.IMAGE] }), true);
  assert.equal(isFilterActive(normalizeFilters()), false);
});

test('container options derive from records', () => {
  const containers = availableContainers(dataset());
  assert.deepEqual(containers.map((item) => item.id).sort(), ['feed', 'header']);
});

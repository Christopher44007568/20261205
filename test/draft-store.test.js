import test from 'node:test';
import assert from 'node:assert/strict';
import { DraftStore } from '../web/debugger/draft-store.js';

function memoryStorage() {
  const map = new Map();
  return {
    getItem: (key) => map.get(key) ?? null,
    setItem: (key, value) => map.set(key, value),
    removeItem: (key) => map.delete(key),
  };
}

test('cancelled draft records its owning object', () => {
  const store = new DraftStore(memoryStorage());
  const draft = store.addDraft({
    taskId: 'zindex-n3',
    ownerId: 'n3',
    ownerLabel: 'div.menu',
    kind: 'z-index-change',
    payload: { requested: 99, current: 20 },
  });
  assert.equal(draft.status, 'cancelled');
  assert.equal(draft.ownerId, 'n3');
  assert.equal(draft.ownerLabel, 'div.menu');
  assert.equal(draft.payload.requested, 99);
  assert.deepEqual(store.listByOwner('n3').map((item) => item.id), [draft.id]);
});

test('draft without owning object is rejected', () => {
  const store = new DraftStore(memoryStorage());
  assert.throws(() => store.addDraft({ taskId: 'x' }), /owning object/);
});

test('drafts survive store recreation via injected storage', () => {
  const storage = memoryStorage();
  const first = new DraftStore(storage);
  first.addDraft({ ownerId: 'n7', ownerLabel: 'aside.drawer' });
  const second = new DraftStore(storage);
  assert.equal(second.listByOwner('n7').length, 1);
});

test('remove and clear manage drafts', () => {
  const store = new DraftStore(memoryStorage());
  const draft = store.addDraft({ ownerId: 'n1' });
  assert.equal(store.remove(draft.id), true);
  assert.equal(store.listAll().length, 0);
  store.addDraft({ ownerId: 'n2' });
  store.clear();
  assert.equal(store.listAll().length, 0);
});

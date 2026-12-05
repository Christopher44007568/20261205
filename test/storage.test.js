import test from 'node:test';
import assert from 'node:assert/strict';

function installStorageMock() {
  const map = new Map();
  globalThis.window = {
    localStorage: {
      getItem: (key) => (map.has(key) ? map.get(key) : null),
      setItem: (key, value) => map.set(key, String(value)),
      removeItem: (key) => map.delete(key),
    },
  };
  return map;
}

test('计时器与全屏意图分开保存，互不覆盖', async () => {
  installStorageMock();
  const { createStorage } = await import('../web/js/storage.js');
  const storage = createStorage();

  storage.setTimer({ elapsedMs: 4200, paused: true });
  storage.setFullscreenIntent(false);
  storage.setLastPage(3);
  storage.setNotesOpen(true);

  assert.deepEqual(storage.getTimer(), { elapsedMs: 4200, paused: true });
  assert.equal(storage.getFullscreenIntent(), false);
  assert.equal(storage.getLastPage(), 3);
  assert.equal(storage.getNotesOpen(), true);

  // 只更新全屏意图，计时器快照保持不变。
  storage.setFullscreenIntent(true);
  assert.equal(storage.getFullscreenIntent(), true);
  assert.deepEqual(storage.getTimer(), { elapsedMs: 4200, paused: true });

  // 只更新计时器，全屏意图保持不变。
  storage.setTimer({ elapsedMs: 9000, paused: false });
  assert.equal(storage.getFullscreenIntent(), true);
  assert.deepEqual(storage.getTimer(), { elapsedMs: 9000, paused: false });
  delete globalThis.window;
});

test('localStorage 不可用时降级到内存存储', async () => {
  globalThis.window = {
    localStorage: {
      getItem() { throw new Error('blocked'); },
      setItem() { throw new Error('blocked'); },
      removeItem() { throw new Error('blocked'); },
    },
  };
  const { createStorage } = await import('../web/js/storage.js');
  const storage = createStorage();
  assert.equal(storage.getLastPage(), null);
  storage.setLastPage(2);
  assert.equal(storage.getLastPage(), 2);
  delete globalThis.window;
});

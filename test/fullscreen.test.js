import test from 'node:test';
import assert from 'node:assert/strict';
import { createFullscreenManager } from '../web/js/fullscreen.js';

function createFakeDocument() {
  const listeners = new Map();
  let active = false;
  const element = {};
  const doc = {
    documentElement: element,
    fullscreenElement: null,
    addEventListener(name, fn) {
      listeners.set(name, fn);
    },
    removeEventListener(name) {
      listeners.delete(name);
    },
    emit(name) {
      listeners.get(name)?.();
    },
    exitFullscreen() {
      setActive(false);
      return Promise.resolve();
    },
  };
  element.requestFullscreen = () => {
    setActive(true);
    return Promise.resolve();
  };
  function setActive(value) {
    active = value;
    doc.fullscreenElement = value ? element : null;
    doc.emit('fullscreenchange');
  }
  Object.defineProperty(doc, 'active', { get: () => active, set: setActive });
  return doc;
}

test('按钮、Esc、权限变化都经由 fullscreenchange 同步同一状态', async () => {
  const doc = createFakeDocument();
  const events = [];
  const manager = createFullscreenManager(doc, (active) => events.push(active));

  await manager.enter(); // 来源 1：按钮进入
  assert.equal(manager.isActive(), true);

  // 来源 2：模拟系统 Esc——浏览器退出并派发 fullscreenchange
  doc.active = false;
  assert.equal(manager.isActive(), false);
  assert.deepEqual(events, [true, false]);

  // 来源 3：再次进入后由 exit()（按钮退出/权限变化同路径）派发事件
  await manager.enter();
  await manager.exit();
  assert.equal(manager.isActive(), false);
  assert.deepEqual(events, [true, false, true, false]);
});

test('不支持 Fullscreen API 时显式报错且普通模式不受影响', async () => {
  const doc = { documentElement: {}, addEventListener() {}, removeEventListener() {} };
  const manager = createFullscreenManager(doc, () => {});
  assert.equal(manager.isSupported(), false);
  await assert.rejects(() => manager.enter(), (error) => error.code === 'UNSUPPORTED');
  assert.equal(manager.isActive(), false);
});

test('拒绝授权时抛出 PERMISSION_DENIED，状态仍由事件保持非全屏', async () => {
  const listeners = new Map();
  const element = {
    requestFullscreen: () => Promise.reject(Object.assign(new Error('denied'), {})),
  };
  const doc = {
    documentElement: element,
    fullscreenElement: null,
    addEventListener: (name, fn) => listeners.set(name, fn),
    removeEventListener: () => {},
    exitFullscreen: () => Promise.resolve(),
  };
  const manager = createFullscreenManager(doc, () => {});
  await assert.rejects(
    () => manager.enter(),
    (error) => error.code === 'PERMISSION_DENIED',
  );
  assert.equal(manager.isActive(), false);
});

/* 运行：node web/state.test.js */
const assert = require("node:assert/strict");
const { createStore } = require("./state.js");

function memStorage() {
  const m = new Map();
  return {
    getItem: (k) => (m.has(k) ? m.get(k) : null),
    setItem: (k, v) => m.set(k, String(v)),
    removeItem: (k) => m.delete(k),
  };
}

// 1) 增量校验：改边框只重查依赖边框的组件，不查链接。
{
  const store = createStore({ storage: memStorage() });
  store.init();
  store.setColor("border", "#ff0000");
  assert.deepEqual(store.snapshot().lastChecked.sort(), ["button", "card", "input", "menu"]);
  store.setColor("foreground", "#eeeeee");
  assert.equal(store.snapshot().lastChecked.length, 5); // 前景影响全部组件
}

// 2) 退出预览不写入持久配置。
{
  const storage = memStorage();
  const store = createStore({ storage });
  store.init();
  store.enterPreview();
  store.setColor("foreground", "#123456");
  store.exitPreview();
  assert.equal(storage.getItem("hc-theme-committed"), null); // 从未持久化
  assert.equal(store.snapshot().working.foreground, "#ffffff"); // 临时色被丢弃
}

// 3) 导入失败回滚旧主题。
{
  const store = createStore({ storage: memStorage() });
  store.init();
  store.setColor("foreground", "#aabbcc");
  const before = store.snapshot().working.foreground;
  const bad = store.importTheme("{not json");
  assert.equal(bad.ok, false);
  assert.equal(store.snapshot().working.foreground, before);
  const invalid = store.importTheme('{"foreground":"red-ish","background":"#000","border":"#fff","focusOutline":"#0ff"}');
  assert.equal(invalid.ok, false);
  assert.equal(store.snapshot().working.foreground, before);
  const good = store.importTheme('{"theme":{"foreground":"#fff","background":"#000","border":"#ff0","focusOutline":"#0ff"}}');
  assert.equal(good.ok, true);
  assert.equal(store.snapshot().working.border, "#ff0");
}

// 4) 高对比度模式下焦点/禁用/选中分别出结果，且阈值更严。
{
  const store = createStore({ storage: memStorage() });
  store.init();
  store.setHcMode(true);
  const snap = store.snapshot();
  const states = snap.results.button.map((r) => r.state).sort();
  assert.deepEqual(states, ["disabled", "focus", "normal", "selected"]);
  const focus = snap.results.button.find((r) => r.state === "focus");
  assert.equal(focus.threshold, 4.5); // HC 焦点阈值
}

console.log("state.test.js: all assertions passed");

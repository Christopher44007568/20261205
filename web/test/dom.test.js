import { test } from "node:test";
import assert from "node:assert/strict";
import { renderTranslations, interpolate, createDraftStore } from "../js/dom-i18n.js";

// Minimal DOM element standing in for the browser nodes the renderer touches.
class FakeElement {
  constructor(tag = "div", attrs = {}) {
    this.tagName = tag;
    this.attrs = { ...attrs };
    this.textContent = "";
    this.value = "";
    this.children = [];
    this.listeners = {};
  }

  getAttribute(name) {
    return Object.prototype.hasOwnProperty.call(this.attrs, name) ? this.attrs[name] : null;
  }

  setAttribute(name, value) {
    this.attrs[name] = String(value);
  }

  addEventListener(type, fn) {
    (this.listeners[type] ||= []).push(fn);
  }

  dispatch(type) {
    for (const fn of this.listeners[type] || []) fn();
  }

  querySelectorAll(selector) {
    return collect(this, selector);
  }
}

function collect(root, selector) {
  const attr = selector.startsWith("[") && selector.endsWith("]") ? selector.slice(1, -1) : null;
  const out = [];
  const walk = (el) => {
    for (const child of el.children) {
      if (attr && child.getAttribute(attr) !== null) out.push(child);
      walk(child);
    }
  };
  walk(root);
  return out;
}

test("renderTranslations updates bound text and placeholders only", () => {
  const title = new FakeElement("h2", { "data-i18n": "editor.heading" });
  const save = new FakeElement("button", { "data-i18n": "editor.save" });
  save.textContent = "旧保存";
  const draft = new FakeElement("textarea", { "data-i18n-ph": "common.draftPlaceholder" });
  draft.value = "用户正在输入的草稿，绝不能被切换语言清空";
  const missing = new FakeElement("span", { "data-i18n": "reports.title" });
  missing.textContent = "HTML 默认文案";

  const root = new FakeElement("div");
  root.children = [title, save, draft, missing];

  const stats = renderTranslations(root, {
    "editor.heading": "编辑器标题",
    "editor.save": "保存更改",
    "common.draftPlaceholder": "输入草稿…",
  });

  assert.equal(title.textContent, "编辑器标题");
  assert.equal(save.textContent, "保存更改");
  assert.equal(draft.getAttribute("placeholder"), "输入草稿…");
  // The draft value is untouched by i18n rendering.
  assert.equal(draft.value, "用户正在输入的草稿，绝不能被切换语言清空");
  // Missing key leaves existing content in place instead of blanking/key leak.
  assert.equal(missing.textContent, "HTML 默认文案");
  assert.deepEqual(stats.missing, ["reports.title"]);
});

test("interpolate replaces {n} params and keeps unknown placeholders", () => {
  assert.equal(interpolate("草稿长度：{n} 字符", { n: 42 }), "草稿长度：42 字符");
  assert.equal(interpolate("版本 {version}", {}), "版本 {version}");
});

test("draft store preserves value through set and only clears explicitly", () => {
  const textarea = new FakeElement("textarea");
  const store = createDraftStore(textarea, "test:draft");
  let changes = 0;
  store.bind(() => { changes += 1; });
  textarea.value = "第一段草稿";
  textarea.dispatch("input");
  assert.equal(store.value, "第一段草稿");
  // Simulate a language-switch re-render: the app never calls store.clear().
  renderTranslations(new FakeElement("div"), { "common.x": "y" });
  assert.equal(textarea.value, "第一段草稿");
  store.clear();
  assert.equal(textarea.value, "");
  assert.ok(changes >= 1);
});

import { test } from "node:test";
import assert from "node:assert/strict";
import { mergeProtected, UnmergedStore } from "../js/langpack.js";

test("newer unmerged edits win over fallback baseline", () => {
  const result = mergeProtected(
    { "editor.save": "回退旧保存", "editor.old": "旧回退独有" }, 1,
    null, 0,
    [
      { key: "editor.save", value: "较新未合并：保存草稿", revision: 102 },
      { key: "editor.draft", value: "未合并新键", revision: 101 },
    ],
  );
  assert.equal(result.strings["editor.save"], "较新未合并：保存草稿");
  assert.equal(result.strings["editor.draft"], "未合并新键");
  assert.equal(result.strings["editor.old"], "旧回退独有");
  assert.deepEqual(result.protected, ["editor.draft", "editor.save"]);
});

test("older edits lose to newer server content but newer edits on other keys protected", () => {
  const result = mergeProtected(
    { "editor.save": "回退" }, 1,
    { "editor.save": "服务器最新" }, 3,
    [
      { key: "editor.save", value: "过期本地改法", revision: 2 },
      { key: "editor.note", value: "仍然较新的本地注记", revision: 9 },
    ],
  );
  assert.equal(result.strings["editor.save"], "服务器最新");
  assert.equal(result.strings["editor.note"], "仍然较新的本地注记");
  assert.deepEqual(result.superseded, ["editor.save"]);
  assert.deepEqual(result.protected, ["editor.note"]);
});

test("UnmergedStore revisions increase and clear is explicit", () => {
  const store = new UnmergedStore();
  const e1 = store.add("zh-CN", "editor", "k", "v1");
  const e2 = store.add("zh-CN", "editor", "k", "v2");
  assert.ok(e2.revision > e1.revision);
  assert.equal(store.for("zh-CN", "editor").length, 2);
  store.clear();
  assert.equal(store.for("zh-CN", "editor").length, 0);
});

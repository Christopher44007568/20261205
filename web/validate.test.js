/* 运行：node web/validate.test.js */
const assert = require("node:assert/strict");
const V = require("./validate.js");
const C = require("./color.js");

const theme = {
  foreground: "#ffffff",
  background: "#000000",
  border: "#ffff00",
  focusOutline: "#00ffff",
};

// 焦点/禁用/选中分别出结果
const rows = V.validateComponent(theme, "button", true);
assert.deepEqual(rows.map((r) => r.state), ["normal", "focus", "disabled", "selected"]);
assert.ok(rows.every((r) => r.pass), "默认 HC 主题应全部通过");

// 透明叠加按最终颜色计算：禁用态是 45% 前景叠加，最终色应为合成色
const disabled = V.checkState(theme, "disabled", true);
const expectedFinal = C.toHex(C.composite({ r: 255, g: 255, b: 255, a: 0.45 }, { r: 0, g: 0, b: 0, a: 1 }));
assert.equal(disabled.finalText, expectedFinal);

// 半透明背景也按最终颜色：50% 黑底上半透明白文字
const translucent = {
  foreground: "rgba(255,255,255,0.5)",
  background: "#000000",
  border: "#ffff00",
  focusOutline: "#00ffff",
};
const normal = V.checkState(translucent, "normal", false);
const solid = V.checkState({ ...translucent, foreground: "#808080" }, "normal", false);
assert.ok(Math.abs(normal.ratio - solid.ratio) < 0.02, "半透明前景须按合成色计算");

// 依赖表：改边框不影响链接
assert.deepEqual(V.componentsForColor("border").sort(), ["button", "card", "input", "menu"]);
assert.deepEqual(V.componentsForColor("focusOutline").sort(), ["button", "input", "link", "menu"]);

// HC 阈值更严：4.6:1 普通模式过、HC 不过
const midTheme = { foreground: "#767676", background: "#000000", border: "#ffff00", focusOutline: "#00ffff" };
const n = V.checkState(midTheme, "normal", false);
const h = V.checkState(midTheme, "normal", true);
assert.ok(n.ratio >= 4.5 && n.pass);
assert.ok(h.ratio < 7 && !h.pass);

console.log("validate.test.js: all assertions passed");

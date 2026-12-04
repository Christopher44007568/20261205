/* 运行：node web/color.test.js */
const assert = require("node:assert/strict");
const C = require("./color.js");

// 解析
assert.deepEqual(C.parseColor("#fff"), { r: 255, g: 255, b: 255, a: 1 });
assert.deepEqual(C.parseColor("#00000080").a.toFixed(3), (128 / 255).toFixed(3));
assert.deepEqual(C.parseColor("rgba(10, 20, 30, 0.5)"), { r: 10, g: 20, b: 30, a: 0.5 });
assert.equal(C.parseColor("nope"), null);

// 透明叠加按最终颜色计算：50% 白叠黑 = #808080
const half = C.composite({ r: 255, g: 255, b: 255, a: 0.5 }, { r: 0, g: 0, b: 0, a: 1 });
assert.equal(C.toHex(half), "#808080");

// 多层叠加：底黑 + 50% 红 + 50% 白 = #c08080
const layered = C.flatten([
  { r: 0, g: 0, b: 0, a: 1 },
  { r: 255, g: 0, b: 0, a: 0.5 },
  { r: 255, g: 255, b: 255, a: 0.5 },
]);
assert.equal(C.toHex(layered), "#c08080");

// 对比度：黑白为 21:1；同色为 1:1
const black = C.parseColor("#000");
const white = C.parseColor("#fff");
assert.ok(Math.abs(C.contrastRatio(white, black) - 21) < 0.01);
assert.equal(C.contrastRatio(white, white), 1);

// 透明前景按合成后的最终颜色参与对比度：
// 50% 白叠黑 == 纯 #808080 对黑
const translucentWhite = { r: 255, g: 255, b: 255, a: 0.5 };
const viaComposite = C.contrastRatio(translucentWhite, black);
const viaFinal = C.contrastRatio(C.parseColor("#808080"), black);
assert.ok(Math.abs(viaComposite - viaFinal) < 0.01);

console.log("color.test.js: all assertions passed");

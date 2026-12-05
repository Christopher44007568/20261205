import test from "node:test";
import assert from "node:assert/strict";
import {
  SCHEMA,
  createDefaultLayout,
  analyzeLayout,
  buildFallback,
  buildStackedFallback,
  generateCSS,
  gridTemplateColumnsCSS,
  gridTemplateRowsCSS,
  linePositions,
  spanPixelSize,
  createOverlapDemoLayout,
  createMinSizeDemoLayout,
  detectCapability,
  stashSelection,
  restoreSelectionFromStash,
  isRectangularAreaMap,
} from "../web/layout-core.js";

test("默认布局合法：无冲突且命名区域图完整", () => {
  const layout = createDefaultLayout();
  const analysis = analyzeLayout(layout);
  assert.equal(analysis.valid, true, JSON.stringify(analysis.conflicts, null, 2));
  assert.equal(isRectangularAreaMap(layout), true);
  assert.match(gridTemplateColumnsCSS(layout), /^200px 168px 200px 168px$/);
  assert.match(gridTemplateRowsCSS(layout), /^88px 190px 84px$/);
});

test("generateCSS 同时包含 grid-template 配置与每个区域的线位", () => {
  const css = generateCSS(createDefaultLayout());
  assert.match(css, /grid-template-columns: 200px 168px 200px 168px;/);
  assert.match(css, /grid-template-rows: 88px 190px 84px;/);
  assert.match(css, /gap: 12px;/);
  assert.match(css, /\.area-header \{[\s\S]*grid-column: 1 \/ 5;[\s\S]*grid-row: 1 \/ 2;/);
  assert.match(css, /grid-template-areas:/);
  assert.match(css, /"header header header header"/);
  assert.match(css, /"sidebar main main aside"/);
  assert.match(css, /"footer footer footer footer"/);
  assert.match(css, new RegExp(SCHEMA.replace(/\//g, "\\/")));
});

test("重叠演练被检出：报告具体区域对与单元格", () => {
  const layout = createOverlapDemoLayout();
  const analysis = analyzeLayout(layout);
  assert.equal(analysis.valid, false);
  const overlap = analysis.conflicts.find((c) => c.code === "AREA_OVERLAP");
  assert.ok(overlap, "应有 AREA_OVERLAP 冲突");
  assert.deepEqual(overlap.areaIds.sort(), ["area-aside", "area-main"]);
  assert.ok(overlap.cells.some((cell) => cell.col === 4 && cell.row === 2));
  assert.match(overlap.message, /重叠/);
});

test("重叠回退为单列堆叠且回退配置本身合法", () => {
  const layout = createOverlapDemoLayout();
  const { layout: fallback, strategy, analysis } = buildFallback(layout);
  assert.equal(strategy, "stacked-safe");
  assert.equal(analysis.valid, true, JSON.stringify(analysis.conflicts));
  assert.equal(fallback.columns.length, 1);
  assert.equal(fallback.rows.length, layout.areas.length);
  for (const area of fallback.areas) {
    assert.equal(area.colStart, 1);
    assert.equal(area.colEnd, 2);
  }
  const css = generateCSS(fallback);
  assert.match(css, /grid-template-columns: minmax\(\d+px, 1fr\)/);
  const reanalyze = analyzeLayout(fallback);
  assert.equal(reanalyze.valid, true);
});

test("最小尺寸不足被检出并给出夹紧回退", () => {
  const layout = createMinSizeDemoLayout();
  const analysis = analyzeLayout(layout);
  const trackConflicts = analysis.conflicts.filter((c) => c.code === "TRACK_MIN_SIZE");
  assert.ok(trackConflicts.length >= 2, `应至少两条轨道最小冲突，实际 ${trackConflicts.length}`);
  const col = trackConflicts.find((c) => c.axis === "column");
  assert.equal(col.actual, 48);
  assert.equal(col.minimum, 96);
  assert.equal(col.deficit, 48);
  const areaMin = analysis.conflicts.find((c) => c.code === "AREA_MIN_SIZE");
  assert.ok(areaMin, "应有区域最小尺寸冲突");
  const { layout: fallback, strategy, analysis: recheck } = buildFallback(layout, analysis);
  assert.equal(strategy, "clamp-min");
  assert.equal(recheck.valid, true, JSON.stringify(recheck.conflicts, null, 2));
});

test("越界跨度被检出且堆叠回退可修复", () => {
  const layout = createDefaultLayout();
  layout.areas[0].colEnd = 9;
  const analysis = analyzeLayout(layout);
  assert.ok(analysis.conflicts.some((c) => c.code === "SPAN_OUT_OF_BOUNDS"));
  const fallback = buildStackedFallback(layout);
  assert.equal(analyzeLayout(fallback).valid, true);
});

test("线位几何与跨度像素计算符合固定轨道+gap", () => {
  const layout = createDefaultLayout();
  const colLines = linePositions(layout.columns, layout.gap);
  assert.deepEqual(colLines, [0, 200, 380, 592, 772]);
  assert.equal(spanPixelSize(layout, "column", 1, 5), 772);
  // 跨 2-4 列（col-2 + gap + col-3）= 168 + 12 + 200 = 380
  assert.equal(spanPixelSize(layout, "column", 2, 4), 380);
  const rowLines = linePositions(layout.rows, layout.gap);
  assert.deepEqual(rowLines, [0, 88, 190 + 88 + 12, 84 + 190 + 88 + 24]);
});

test("能力探测：默认环境识别 Grid，强制模式进入静态", () => {
  const browserEnv = {
    CSS: { supports: (property, value) => (property === "display" && value === "grid") || property === "grid-template-areas" },
    PointerEvent: function PointerEvent() {},
  };
  const auto = detectCapability({ env: browserEnv });
  assert.equal(auto.gridSupported, true);
  assert.equal(auto.mode, "grid");
  const forced = detectCapability({ env: browserEnv, forceUnsupported: true });
  assert.equal(forced.gridSupported, false);
  assert.equal(forced.mode, "static");
  assert.ok(forced.reasons.length >= 1);
  const noGridEnv = { CSS: { supports: () => false } };
  const legacy = detectCapability({ env: noGridEnv });
  assert.equal(legacy.gridSupported, false);
  assert.ok(legacy.reasons.some((r) => r.includes("grid")));
});

test("选择暂存与按稳定 id 恢复", () => {
  const layout = createDefaultLayout();
  const stash = stashSelection({ areaId: "area-main", areaName: "main" }, { reason: "region-restored", round: 2 });
  assert.equal(stash.areaId, "area-main");
  assert.equal(stash.reason, "region-restored");
  const restored = restoreSelectionFromStash(stash, layout);
  assert.equal(restored.areaId, "area-main");
  assert.equal(restored.restored, true);
  const gone = restoreSelectionFromStash({ areaId: "ghost" }, layout);
  assert.equal(gone.areaId, "area-header");
  assert.equal(gone.restored, false);
});

test("CSS 序列化对 fr 轨道输出 minmax 保护", () => {
  const layout = createDefaultLayout();
  layout.columns = [{ id: "c1", value: 1, unit: "fr", min: 280 }];
  layout.areas = [layout.areas[0]];
  layout.areas[0].colStart = 1;
  layout.areas[0].colEnd = 2;
  const css = generateCSS(layout);
  assert.match(css, /grid-template-columns: minmax\(280px, 1fr\);/);
});

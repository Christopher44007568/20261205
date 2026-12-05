import test from "node:test";
import assert from "node:assert/strict";
import { normalizeToPixelTracks } from "../web/grid-editor.js";
import { analyzeLayout, generateCSS } from "../web/layout-core.js";

test("fr 轮次布局归一化为全 px 且保持合法", () => {
  const round2 = {
    gap: 16,
    columns: [
      { id: "col-nav", value: 220, unit: "px", min: 160 },
      { id: "col-a", value: 1, unit: "fr", min: 320 },
      { id: "col-b", value: 1, unit: "fr", min: 240 },
    ],
    rows: [
      { id: "row-top", value: 72, unit: "px", min: 56 },
      { id: "row-body", value: 260, unit: "px", min: 180 },
    ],
    areas: [
      { id: "area-topbar", name: "topbar", label: "顶栏", colStart: 1, colEnd: 4, rowStart: 1, rowEnd: 2, minWidth: 560, minHeight: 56 },
      { id: "area-nav", name: "nav", label: "导航", colStart: 1, colEnd: 2, rowStart: 2, rowEnd: 3, minWidth: 160, minHeight: 180 },
      { id: "area-a", name: "panel-a", label: "A", colStart: 2, colEnd: 3, rowStart: 2, rowEnd: 3, minWidth: 320, minHeight: 180 },
      { id: "area-b", name: "panel-b", label: "B", colStart: 3, colEnd: 4, rowStart: 2, rowEnd: 3, minWidth: 240, minHeight: 180 },
    ],
  };
  const normalized = normalizeToPixelTracks(round2);
  assert.ok(normalized.columns.every((t) => t.unit === "px"));
  assert.equal(normalized.columns[1].value, Math.max(320, Math.round((920 - 220 - 16 * 2) / 2)));
  assert.equal(normalized.columns[2].value, normalized.columns[1].value);
  const analysis = analyzeLayout(normalized);
  assert.equal(analysis.valid, true, JSON.stringify(analysis.conflicts, null, 2));
  const css = generateCSS(normalized);
  assert.match(css, /grid-template-columns: 220px \d+px \d+px;/);
});

test("全 px 默认布局归一化保持数值不变", () => {
  const layout = {
    gap: 12,
    columns: [{ id: "c1", value: 100, unit: "px", min: 40 }],
    rows: [{ id: "r1", value: 80, unit: "px", min: 40 }],
    areas: [{ id: "a1", name: "a", label: "A", colStart: 1, colEnd: 2, rowStart: 1, rowEnd: 2, minWidth: 0, minHeight: 0 }],
  };
  const out = normalizeToPixelTracks(layout);
  assert.equal(out.columns[0].value, 100);
  assert.equal(out.rows[0].value, 80);
});

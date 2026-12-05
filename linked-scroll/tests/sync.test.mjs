import test from "node:test";
import assert from "node:assert/strict";

import {
  translateOffset,
  resolveJump,
  nearestCommon,
  locateAnchor,
} from "../web/js/sync.js";

// Mirrors the Go mapping.Table shape for the demo layout.
const table = {
  strategy: "chapter",
  leftHeight: 400,
  rightHeight: 600,
  leftAnchors: [
    { blockId: "L-c1", kind: "chapter", chapter: "L-c1", index: 0, start: 0, height: 52 },
    { blockId: "L-p1", kind: "paragraph", chapter: "L-c1", index: 0, start: 52, height: 84 },
    { blockId: "L-c2", kind: "chapter", chapter: "L-c2", index: 1, start: 136, height: 52 },
    { blockId: "L-p2", kind: "paragraph", chapter: "L-c2", index: 0, start: 188, height: 84 },
  ],
  rightAnchors: [
    { blockId: "R-c1", kind: "chapter", chapter: "R-c1", index: 0, start: 0, height: 52 },
    { blockId: "R-p1", kind: "paragraph", chapter: "R-c1", index: 0, start: 52, height: 84 },
    { blockId: "R-p2", kind: "paragraph", chapter: "R-c1", index: 1, start: 136, height: 84 },
    { blockId: "R-c2", kind: "chapter", chapter: "R-c2", index: 1, start: 220, height: 52 },
    { blockId: "R-p3", kind: "paragraph", chapter: "R-c2", index: 0, start: 272, height: 84 },
  ],
  pairs: [
    { sourceId: "L-c1", targetId: "R-c1", sourceChapter: "L-c1", targetChapter: "R-c1",
      sourceOffset: 0, targetOffset: 0, fallback: false },
    { sourceId: "L-p1", targetId: "R-p1", sourceChapter: "L-c1", targetChapter: "R-c1",
      sourceOffset: 52, targetOffset: 52, fallback: false },
    { sourceId: "L-c2", targetId: "R-c2", sourceChapter: "L-c2", targetChapter: "R-c2",
      sourceOffset: 136, targetOffset: 220, fallback: false },
    { sourceId: "L-p2", targetId: "R-p3", sourceChapter: "L-c2", targetChapter: "R-c2",
      sourceOffset: 188, targetOffset: 272, fallback: true, reason: "kind-mismatch-interpolated" },
  ],
};

test("translateOffset scales by content height ratio", () => {
  const result = translateOffset(table, "left", 200, false);
  assert.equal(Math.round(result.offset), 300);
  assert.equal(result.fallback, true);
  assert.equal(result.reason, "kind-mismatch-interpolated");
});

test("translateOffset returns null while paused", () => {
  assert.equal(translateOffset(table, "left", 200, true), null);
});

test("translateOffset clamps to the top edge", () => {
  const result = translateOffset(table, "left", -10, false);
  assert.equal(result.offset, 0);
});

test("translateOffset works from the right pane too", () => {
  const result = translateOffset(table, "right", 600, false);
  assert.equal(result.offset, 400);
});

test("resolveJump returns a visible target", () => {
  const position = resolveJump(table, "left", "L-p1");
  assert.equal(position.blockId, "R-p1");
  assert.equal(position.fallback, false);
});

test("resolveJump falls back for a collapsed source block", () => {
  const position = resolveJump(table, "left", "missing-block");
  assert.equal(position.fallback, true);
  assert.equal(position.reason, "source-block-collapsed");
  assert.ok(position.blockId, "fallback must still name a visible block");
});

test("nearestCommon stays on a visible anchor", () => {
  const anchor = nearestCommon(table.rightAnchors, table.leftAnchors[2]);
  assert.ok(table.rightAnchors.some((item) => item.blockId === anchor.blockId));
});

test("locateAnchor handles bottom overflow", () => {
  const anchor = locateAnchor(table.leftAnchors, 9999);
  assert.equal(anchor.blockId, "L-p2");
});

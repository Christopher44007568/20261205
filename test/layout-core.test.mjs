import { test } from "node:test";
import assert from "node:assert/strict";
import {
  LAYOUT_POLICY,
  DENSITIES,
  resolveLayout,
  columnsForLayout,
  GenerationGate,
  deepFreeze,
  findNearestVisibleCard,
  computeScrollRestore,
  nextKeyboardCardId,
  sameCardIdentity,
} from "../web/layout-core.js";

test("resolveLayout uses container width thresholds only", () => {
  assert.equal(resolveLayout(0), "compact");
  assert.equal(resolveLayout(360), "compact");
  assert.equal(resolveLayout(559), "compact");
  assert.equal(resolveLayout(560), "standard");
  assert.equal(resolveLayout(919), "standard");
  assert.equal(resolveLayout(920), "multi");
  assert.equal(resolveLayout(1080), "multi");
  assert.equal(resolveLayout(Number.NaN), "compact");
});

test("columns match policy per layout", () => {
  assert.equal(columnsForLayout("compact"), 1);
  assert.equal(columnsForLayout("standard"), 2);
  assert.equal(columnsForLayout("multi"), 3);
  assert.deepEqual(Object.keys(DENSITIES), ["spacious", "comfortable", "dense"]);
  assert.ok(DENSITIES.dense.gap < DENSITIES.comfortable.gap && DENSITIES.comfortable.gap < DENSITIES.spacious.gap);
});

test("GenerationGate rejects late tokens", () => {
  const gate = new GenerationGate();
  const first = gate.next();
  const second = gate.next();
  assert.equal(first + 1, second);
  assert.ok(gate.isCurrent(second));
  assert.ok(gate.stale(first));
  assert.equal(gate.isCurrent(999), false);
});

test("deepFreeze freezes nested records", () => {
  const data = { cards: [{ id: "a", metrics: [{ value: 1 }] }] };
  deepFreeze(data);
  assert.throws(() => { data.cards.push({}); }, TypeError);
  assert.throws(() => { data.cards[0].metrics[0].value = 2; }, TypeError);
});

test("findNearestVisibleCard picks the card closest to the anchor line", () => {
  const viewport = { top: 100, bottom: 700 };
  const rects = [
    { id: "far", top: 500, bottom: 620 },
    { id: "anchor", top: 112, bottom: 260 },
    { id: "above", top: 20, bottom: 90 },
  ];
  const picked = findNearestVisibleCard(rects, viewport, 12);
  assert.equal(picked.id, "anchor");
  assert.equal(findNearestVisibleCard([], viewport), null);
});

test("computeScrollRestore preserves the anchor relative offset", () => {
  const next = computeScrollRestore({
    anchorDeltaTop: 24,
    cardRect: { top: 400 },
    scrollerRect: { top: 100 },
    currentScrollTop: 300,
    maxScrollTop: 5000,
  });
  // current delta = 300; need delta 24 -> scrollTop shifts by +276.
  assert.equal(next, 576);
  const clamped = computeScrollRestore({
    anchorDeltaTop: 0,
    cardRect: { top: 100 },
    scrollerRect: { top: 100 },
    currentScrollTop: 9999,
    maxScrollTop: 120,
  });
  assert.equal(clamped, 120);
});

test("keyboard navigation follows DOM order and column stride", () => {
  const ids = Array.from({ length: 12 }, (_, i) => `card-${String(i + 1).padStart(2, "0")}`);
  assert.equal(nextKeyboardCardId(ids, "card-07", "ArrowDown", 1), "card-08");
  assert.equal(nextKeyboardCardId(ids, "card-08", "ArrowUp", 1), "card-07");
  assert.equal(nextKeyboardCardId(ids, "card-07", "ArrowDown", 3), "card-10");
  assert.equal(nextKeyboardCardId(ids, "card-10", "ArrowUp", 3), "card-07");
  assert.equal(nextKeyboardCardId(ids, "card-01", "ArrowLeft", 2), "card-01");
  assert.equal(nextKeyboardCardId(ids, "card-12", "ArrowRight", 2), "card-12");
  assert.equal(nextKeyboardCardId(ids, "card-05", "Home", 2), "card-01");
  assert.equal(nextKeyboardCardId(ids, "card-05", "End", 2), "card-12");
  assert.equal(nextKeyboardCardId(ids, "card-05", "Unknown", 2), "card-05");
});

test("sameCardIdentity compares stable ids across layouts", () => {
  assert.ok(sameCardIdentity("projects-card-07", "projects-card-07"));
  assert.ok(!sameCardIdentity("projects-card-07", "projects-card-08"));
  assert.ok(!sameCardIdentity(null, "x"));
  assert.equal(LAYOUT_POLICY.columns.multi, 3);
});

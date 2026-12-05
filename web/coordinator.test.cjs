const assert = require("node:assert/strict");
const { buildStickyPlan, CollisionCoordinator } = require("./coordinator.js");

const layers = [
  { id: "banner", priority: 100, baseHeight: 64, replacementHeight: 56, minWidth: 260, fallback: "never" },
  { id: "chapter-head", priority: 80, baseHeight: 112, replacementHeight: 62, minWidth: 700, fallback: "replace" },
  { id: "primary-toolbar", priority: 60, baseHeight: 48, compactHeight: 44, minWidth: 760, fallback: "compact" },
  { id: "secondary-toolbar", priority: 40, baseHeight: 42, replacementHeight: 30, minWidth: 980, fallback: "collapse" }
];

function plan(overrides = {}) {
  return buildStickyPlan({
    source: "main-scroll",
    width: 1200,
    height: 900,
    boundary: false,
    layers,
    ...overrides
  });
}

const wide = plan();
assert.equal(wide.stackHeight, 266);
assert.deepEqual(wide.layers.map((layer) => layer.mode), ["expanded", "expanded", "expanded", "expanded"]);
assert.equal(wide.contentOffset, 278);

for (let index = 1; index < wide.layers.length; index += 1) {
  const previous = wide.layers[index - 1];
  assert.equal(wide.layers[index].top, previous.top + previous.height, "layers must never overlap");
}

const tight = plan({ height: 420 });
assert.ok(tight.stackHeight <= tight.budget, "height pressure must fit the sticky budget");
assert.equal(tight.layers.find((layer) => layer.id === "secondary-toolbar").mode, "collapsed");
assert.equal(tight.layers.find((layer) => layer.id === "chapter-head").mode, "replaced");
assert.equal(tight.layers.find((layer) => layer.id === "banner").mode, "expanded");

const narrow = plan({ width: 620 });
assert.equal(narrow.layers.find((layer) => layer.id === "secondary-toolbar").mode, "collapsed");
assert.equal(narrow.layers.find((layer) => layer.id === "primary-toolbar").mode, "compact");
assert.equal(narrow.layers.find((layer) => layer.id === "chapter-head").mode, "replaced");
assert.equal(narrow.layers.find((layer) => layer.id === "banner").mode, "expanded");

const restored = plan({ width: 1440, height: 900 });
assert.deepEqual(restored.layers.map((layer) => layer.mode), ["expanded", "expanded", "expanded", "expanded"]);

const atTop = plan({ height: 420, boundary: true });
assert.equal(atTop.boundaryRestored, true);
assert.equal(atTop.stackHeight, 266);
assert.deepEqual(atTop.layers.map((layer) => layer.mode), ["expanded", "expanded", "expanded", "expanded"]);

const atBottom = plan({ width: 620, height: 900, boundary: true });
assert.equal(atBottom.layers.find((layer) => layer.id === "secondary-toolbar").mode, "collapsed");
assert.equal(atBottom.layers.find((layer) => layer.id === "chapter-head").mode, "replaced");

const coordinator = new CollisionCoordinator();
const first = coordinator.resolve({ source: "main-scroll", width: 1200, height: 900, layers });
const duplicate = coordinator.resolve({ source: "main-scroll", width: 1200, height: 900, layers });
assert.equal(first, duplicate, "the same source and snapshot must reuse one result");
assert.equal(duplicate.dedupeHits, 1);

const changed = coordinator.resolve({ source: "main-scroll", width: 1200, height: 900, boundary: true, layers });
assert.notEqual(first, changed, "a changed scroll boundary is a distinct snapshot");
const nested = coordinator.resolve({ source: "nested-archive", width: 650, height: 430, layers });
assert.notEqual(nested, changed, "nested scroll sources are calculated independently");
assert.equal(coordinator.results.size, 2);

console.log("coordinator tests: 16 assertions passed");

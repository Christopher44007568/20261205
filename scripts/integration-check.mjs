// End-to-end check: drives the browser-side Loader (web/js/langpack.js) against
// the real Go mock server started by scripts/smoke.sh. Asserts the full
// requirement flow over HTTP: version marking, atomic snapshot, pending/unknown
// states, fault -> local fallback with concrete resource name, retry scope,
// missing-module recovery after mock reset, and cache invalidation on version
// switch.
//
// Usage: BASE_URL=http://127.0.0.1:<port> node scripts/integration-check.mjs

import assert from "node:assert/strict";
import { Loader, STATUS, SOURCE, sourceLabel } from "../web/js/langpack.js";
import { FALLBACK_PACKS } from "../web/js/fallback-data.js";

const BASE_URL = process.env.BASE_URL || "http://127.0.0.1:18099";
const FALLBACK = Object.fromEntries(
  Object.entries(FALLBACK_PACKS).map(([lang, pack]) => [lang, pack.modules]),
);

let passed = 0;
function check(name, fn) {
  try {
    fn();
    passed += 1;
    console.log(`  ok  ${name}`);
  } catch (err) {
    console.error(`FAIL  ${name}\n      ${err.message}`);
    process.exitCode = 1;
  }
}

async function post(path, body) {
  const res = await fetch(BASE_URL + path, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  return res.json();
}

async function getState() {
  const res = await fetch(BASE_URL + "/mock/state");
  return res.json();
}

function makeLoader(onEvent) {
  return new Loader({ baseUrl: BASE_URL, fallback: FALLBACK, onEvent });
}

console.log(`integration against ${BASE_URL}`);

// ---- Phase A: manifest version + happy atomic switch + pending/unknown ----
const eventsA = [];
const loaderA = makeLoader((e) => eventsA.push(e));
const manifest = await loaderA.loadManifest();
check("default manifest is v2 and marks six catalog modules", () => {
  assert.equal(manifest.version, "2026.12.05-v2");
  assert.equal(manifest.modules.length, 6);
});

const snapA = await loaderA.switchLanguage("zh-CN", ["common", "editor", "panel", "legacy", "experimental"]);
check("one pinned manifest version across every module", () => {
  assert.equal(snapA.version, "2026.12.05-v2");
  for (const id of ["common", "editor", "panel"]) {
    assert.equal(snapA.modules[id].version, "2026.12.05-v2");
  }
});
check("server v2 wording is committed atomically for core modules", () => {
  assert.equal(snapA.dict["editor.save"], "保存文稿到云端");
  assert.equal(snapA.dict["panel.heading"], "模块清单概览");
  assert.equal(snapA.report.ready, 3);
  assert.equal(snapA.report.pending, 2);
});
check("unresolved dependency keeps legacy pending without content", () => {
  const legacy = snapA.modules.legacy;
  assert.equal(legacy.status, STATUS.PENDING);
  assert.equal(legacy.code, "DEPENDENCY_UNRESOLVED");
  assert.equal(snapA.dict["legacy.never"], undefined);
});
check("module without source reports empty source and renders 未知", () => {
  const exp = snapA.modules.experimental;
  assert.equal(exp.status, STATUS.PENDING);
  assert.equal(exp.code, "NO_SOURCE");
  assert.equal(exp.source, SOURCE.NONE);
  assert.equal(sourceLabel(exp.source, snapA.dict), "未知");
});
check("commit event is emitted exactly for the atomic swap", () => {
  assert.ok(eventsA.some((e) => e.type === "commit" && e.epoch === snapA.epoch));
});

// ---- Phase B: fail-once editor -> fallback named resource -> retry only it --
await post("/mock/reset");
await post("/mock/control", { faults: [{ resource: "zh-CN/editor", failTimes: 1 }] });

const eventsB = [];
const loaderB = makeLoader((e) => eventsB.push(e)); // fresh cache
await loaderB.loadManifest();
const snapB1 = await loaderB.switchLanguage("zh-CN", ["common", "editor", "panel"]);
check("injected editor failure routes to local fallback", () => {
  const ed = snapB1.modules.editor;
  assert.equal(ed.status, STATUS.DEGRADED);
  assert.equal(ed.source, SOURCE.FALLBACK);
  assert.equal(ed.resource, "langpack/2026.12.05-v2/zh-CN/editor.json");
  assert.equal(snapB1.dict["editor.save"], "保存文稿", "generated v1 baseline fallback wording");
  assert.equal(snapB1.report.degraded, 1);
});

const stateBeforeRetry = await getState();
const recordsBefore = stateBeforeRetry.requests.length;
const snapB2 = await loaderB.retryFailed();
const stateAfterRetry = await getState();
const retryRecords = stateAfterRetry.requests.slice(recordsBefore);
check("user retry requests only the failed editor module", () => {
  assert.equal(retryRecords.length, 1);
  assert.match(retryRecords[0].resource, /\/zh-CN\/editor\.json$/);
  assert.equal(retryRecords[0].outcome, "ok");
  const ed = snapB2.modules.editor;
  assert.equal(ed.status, STATUS.READY);
  assert.equal(ed.source, SOURCE.SERVER);
  assert.equal(ed.keys["editor.save"], "保存文稿到云端");
  assert.equal(ed.attempts, 2);
});
check("server log shows fail then ok for editor (repeatable versioned mock)", () => {
  const editorRecords = stateAfterRetry.requests.filter((r) => r.resource.includes("/zh-CN/editor.json"));
  assert.deepEqual(editorRecords.map((r) => r.outcome), ["fail", "ok"]);
  assert.ok(editorRecords.every((r) => r.path.includes("2026.12.05-v2")));
});

// ---- Phase C: persistent missing panel -> named 404 -> reset -> recover ----
await post("/mock/reset");
await post("/mock/control", { faults: [{ resource: "zh-CN/panel", missing: true }] });

const loaderC = makeLoader();
await loaderC.loadManifest();
const snapC1 = await loaderC.switchLanguage("zh-CN", ["common", "panel"]);
check("persistent missing module falls back and names the concrete resource", () => {
  const panel = snapC1.modules.panel;
  assert.equal(panel.status, STATUS.DEGRADED);
  assert.equal(panel.code, "MODULE_NOT_FOUND");
  assert.equal(panel.resource, "langpack/2026.12.05-v2/zh-CN/panel.json");
  assert.equal(snapC1.dict["panel.heading"], "模块清单概览");
  assert.equal(panel.source, SOURCE.FALLBACK);
});

await post("/mock/reset");
const snapC2 = await loaderC.retryFailed();
check("after mock reset the failed module recovers via retry", () => {
  const panel = snapC2.modules.panel;
  assert.equal(panel.status, STATUS.READY);
  assert.equal(panel.source, SOURCE.SERVER);
  assert.equal(panel.keys["panel.heading"], "模块清单概览");
});

// ---- Phase D: manifest version switch invalidates old cache ---------------
const snapD = await loaderA.switchManifestVersion("2026.12.05-v1", "zh-CN", ["common", "editor"]);
check("switching manifest version pins all modules to v1 wording", () => {
  assert.equal(snapD.version, "2026.12.05-v1");
  assert.equal(snapD.dict["editor.save"], "保存文稿");
  assert.equal(snapD.modules.editor.version, "2026.12.05-v1");
});
check("old v2 cache entries are invalidated after version update", () => {
  assert.deepEqual(loaderA.cache.versions(), ["2026.12.05-v1"]);
  assert.equal(loaderA.cache.get("zh-CN", "common", "2026.12.05-v2"), undefined);
  assert.ok(loaderA.cache.get("zh-CN", "common", "2026.12.05-v1"));
});

// ---- Phase E: language switch keeps draft concept untouched (API surface) -
check("loader exposes independent snapshot and subscription surface", () => {
  assert.equal(typeof loaderA.subscribe, "function");
  assert.equal(typeof loaderA.retryModule, "function");
  assert.equal(loaderA.active.lang, "zh-CN");
});

console.log(`\nintegration checks passed: ${passed}`);
if (process.exitCode) {
  console.error("integration-check failed");
  process.exit(1);
}

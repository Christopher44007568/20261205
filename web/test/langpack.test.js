import { test } from "node:test";
import assert from "node:assert/strict";
import {
  Loader, VersionedCache, UnmergedStore, sourceLabel, statusLabel,
  resolveResource, STATUS, SOURCE, CODE,
} from "../js/langpack.js";

const TEMPLATE = "langpack/{version}/{lang}/{module}.json";
const res = (version, lang, id) => resolveResource(TEMPLATE, version, lang, id);

function pack(version, lang, id, revision, strings) {
  return {
    schema: "langpack-module/v1", resource: res(version, lang, id),
    lang, module: id, manifestVersion: version, revision, strings,
  };
}

function jsonRes(status, data, headers = {}) {
  return { status, data, headers: { "x-langpack-version": data?.manifestVersion ?? "", ...headers } };
}

function errorRes(resource, code, message, status = 500) {
  return { status, data: { ok: false, error: { code, resource, message } }, headers: {} };
}

function testManifest() {
  return {
    schema: "langpack-manifest/v1", version: "v1", defaultLang: "zh-CN",
    languages: [{ code: "zh-CN" }, { code: "en-US" }, { code: "ja-JP" }],
    modules: [
      { id: "common", resource: TEMPLATE },
      { id: "editor", dependsOn: ["common"], resource: TEMPLATE },
      { id: "panel", dependsOn: ["common"], resource: TEMPLATE },
      { id: "ghostdep", dependsOn: ["missing-dep"], resource: TEMPLATE },
      { id: "cycleA", dependsOn: ["cycleB"], resource: TEMPLATE },
      { id: "cycleB", dependsOn: ["cycleA"], resource: TEMPLATE },
      { id: "child-hard", dependsOn: ["parent-hard"], resource: TEMPLATE },
      { id: "parent-hard", resource: TEMPLATE },
      { id: "nosource", resource: "" },
    ],
  };
}

const FALLBACK = {
  "zh-CN": {
    common: { revision: 1, strings: { "common.appName": "本地通用" } },
    editor: { revision: 1, strings: { "editor.save": "回退保存", "editor.title": "回退编辑器" } },
    panel: { revision: 1, strings: { "panel.title": "回退面板" } },
  },
  "en-US": {
    common: { revision: 1, strings: { "common.appName": "Local Common" } },
    editor: { revision: 1, strings: { "editor.save": "Fallback Save" } },
  },
};

function harness(handler, opts = {}) {
  const calls = [];
  const events = [];
  const fetchImpl = async (req) => {
    calls.push(req);
    return handler(req);
  };
  const loader = new Loader({
    baseUrl: "http://mock.local",
    fetchImpl,
    cache: new VersionedCache(),
    fallback: FALLBACK,
    unmerged: new UnmergedStore(),
    now: () => 1700000000000,
    onEvent: (e) => events.push(e),
    ...opts,
  });
  loader.manifest = testManifest();
  return { loader, calls, events };
}

function happyPacks(version, lang) {
  return {
    [res(version, lang, "common")]: pack(version, lang, "common", 1, { "common.appName": `应用-${lang}` }),
    [res(version, lang, "editor")]: pack(version, lang, "editor", 1, { "editor.save": `保存-${lang}` }),
    [res(version, lang, "panel")]: pack(version, lang, "panel", 1, { "panel.title": `面板-${lang}` }),
  };
}

function mapHandler(packs) {
  return async (req) => {
    const p = packs[req.resource];
    if (!p) return errorRes(req.resource, CODE.NOT_FOUND, "not found", 404);
    return jsonRes(200, p);
  };
}

test("happy switch commits complete snapshot and second switch uses cache", async () => {
  const h = harness(mapHandler(happyPacks("v1", "zh-CN")));
  let commits = 0;
  h.loader.subscribe((snap) => {
    commits += 1;
    assert.equal(snap.lang, "zh-CN");
    assert.equal(snap.version, "v1");
  });

  const snap = await h.loader.switchLanguage("zh-CN", ["common", "editor", "panel"]);
  assert.equal(snap.report.ready, 3);
  assert.equal(snap.dict["common.appName"], "应用-zh-CN");
  assert.equal(snap.dict["editor.save"], "保存-zh-CN");
  assert.equal(snap.dict["panel.title"], "面板-zh-CN");
  assert.equal(h.loader.active, snap);
  for (const c of h.calls) assert.match(c.resource, /\/v1\//);

  const snap2 = await h.loader.switchLanguage("zh-CN", ["common", "editor", "panel"]);
  assert.equal(snap2.report.cached, 3);
  assert.equal(h.calls.length, 3, "cached second switch must not fetch");
  assert.equal(commits, 2);
});

test("in-flight switch keeps the previous complete snapshot (no half-old-half-new)", async () => {
  let releaseZhCommon;
  const zhCommonEntered = new Promise((resolve) => {
    globalThis.__zhEntered = resolve;
  });
  const handler = async (req) => {
    if (req.lang === "zh-CN" && req.module === "common") {
      globalThis.__zhEntered();
      await new Promise((resolve) => { releaseZhCommon = resolve; });
    }
    return jsonRes(200, pack("v1", req.lang, req.module, 1, { [`${req.module}.marker`]: `MARKER-${req.lang}` }));
  };
  const h = harness(handler);

  const en = await h.loader.switchLanguage("en-US", ["common"]);
  assert.equal(en.dict["common.marker"], "MARKER-en-US");

  const zhPromise = h.loader.switchLanguage("zh-CN", ["common", "editor"]);
  await zhCommonEntered;

  const active = h.loader.active;
  assert.equal(active.lang, "en-US");
  assert.equal(active.dict["common.marker"], "MARKER-en-US");

  releaseZhCommon();
  const zh = await zhPromise;
  assert.equal(zh.lang, "zh-CN");
  assert.equal(zh.dict["common.marker"], "MARKER-zh-CN");
  assert.equal(zh.modules.editor.status, STATUS.READY);
  assert.equal(h.loader.active.lang, "zh-CN");
});

test("unresolved dependency keeps module pending and never fetches it", async () => {
  const packs = happyPacks("v1", "zh-CN");
  packs[res("v1", "zh-CN", "ghostdep")] = pack("v1", "zh-CN", "ghostdep", 1, { "ghostdep.x": "不应出现" });
  const h = harness(mapHandler(packs));

  const snap = await h.loader.switchLanguage("zh-CN", ["common", "ghostdep"]);
  const g = snap.modules.ghostdep;
  assert.equal(g.status, STATUS.PENDING);
  assert.equal(g.code, CODE.DEP_UNRESOLVED);
  assert.equal(g.source, SOURCE.NONE);
  assert.equal(snap.dict["ghostdep.x"], undefined);
  assert.equal(snap.report.pending, 1);
  assert.ok(!h.calls.some((c) => c.resource.includes("ghostdep") || c.resource.includes("missing-dep")));
  assert.ok(h.events.some((e) => e.type === "module-pending" && e.module === "ghostdep"));
});

test("dependency cycle keeps both modules pending", async () => {
  const h = harness(mapHandler({}));
  const snap = await h.loader.switchLanguage("zh-CN", ["cycleA", "cycleB"]);
  for (const id of ["cycleA", "cycleB"]) {
    assert.equal(snap.modules[id].status, STATUS.PENDING);
    assert.equal(snap.modules[id].code, CODE.DEP_CYCLE);
  }
  assert.ok(!h.calls.some((c) => c.resource.includes("cycle")));
});

test("hard-failed dependency keeps dependent pending", async () => {
  const handler = async (req) => {
    if (req.module === "parent-hard") return errorRes(req.resource, CODE.NOT_FOUND, "parent missing", 404);
    return jsonRes(200, pack("v1", req.lang, req.module, 1, { [`${req.module}.k`]: "x" }));
  };
  const h = harness(handler);
  const snap = await h.loader.switchLanguage("zh-CN", ["parent-hard", "child-hard"]);
  assert.equal(snap.modules["parent-hard"].status, STATUS.FAILED);
  assert.equal(snap.modules["child-hard"].status, STATUS.PENDING);
  assert.equal(snap.modules["child-hard"].code, CODE.DEP_UNRESOLVED);
  assert.ok(!h.calls.some((c) => c.resource.includes("child-hard")));
});

test("module without source shows 未知", async () => {
  const h = harness(mapHandler({}));
  const snap = await h.loader.switchLanguage("zh-CN", ["nosource"]);
  const st = snap.modules.nosource;
  assert.equal(st.status, STATUS.PENDING);
  assert.equal(st.code, CODE.NO_SOURCE);
  assert.equal(sourceLabel(st.source, snap.dict), "未知");
  assert.equal(sourceLabel("", {}), "未知");
  assert.equal(sourceLabel(SOURCE.UNKNOWN, { "common.sourceUnknown": "Unknown" }), "Unknown");
  assert.equal(statusLabel(STATUS.PENDING, snap.dict), "待处理");
});

test("single module failure uses local fallback and records concrete resource", async () => {
  const packs = happyPacks("v1", "zh-CN");
  const editorRes = res("v1", "zh-CN", "editor");
  delete packs[editorRes];
  const handler = async (req) => {
    if (req.resource === editorRes) {
      return errorRes(editorRes, CODE.NOT_FOUND, "语言模块资源不存在", 404);
    }
    return mapHandler(packs)(req);
  };
  const h = harness(handler);
  const snap = await h.loader.switchLanguage("zh-CN", ["common", "editor", "panel"]);
  const ed = snap.modules.editor;
  assert.equal(ed.status, STATUS.DEGRADED);
  assert.equal(ed.source, SOURCE.FALLBACK);
  assert.equal(ed.resource, editorRes);
  assert.equal(snap.dict["editor.save"], "回退保存");
  assert.equal(snap.report.degraded, 1);
  assert.ok(h.events.some((e) => e.type === "module-fallback" && e.module === "editor"));
});

test("user retry fetches only failed modules and upgrades content", async () => {
  let editorCalls = 0;
  const handler = async (req) => {
    if (req.module === "editor" && req.lang === "zh-CN") {
      editorCalls += 1;
      if (editorCalls === 1) return errorRes(req.resource, CODE.FETCH_FAILED, "injected", 500);
      return jsonRes(200, pack("v1", "zh-CN", "editor", 2, { "editor.save": "服务器保存-v2" }));
    }
    return jsonRes(200, pack("v1", req.lang, req.module, 1, { [`${req.module}.k`]: `${req.module}-ok` }));
  };
  const h = harness(handler);
  const snap1 = await h.loader.switchLanguage("zh-CN", ["common", "editor", "panel"]);
  assert.equal(snap1.modules.editor.status, STATUS.DEGRADED);
  const before = h.calls.length;

  const snap2 = await h.loader.retryFailed();
  const newCalls = h.calls.slice(before);
  assert.equal(newCalls.length, 1);
  assert.match(newCalls[0].resource, /\/zh-CN\/editor\.json$/);
  const ed = snap2.modules.editor;
  assert.equal(ed.status, STATUS.READY);
  assert.equal(ed.source, SOURCE.SERVER);
  assert.equal(ed.keys["editor.save"], "服务器保存-v2");
  assert.equal(ed.attempts, 2);
  assert.equal(snap2.dict["editor.save"], "服务器保存-v2");
});

test("persistent failure keeps fallback on repeated retry", async () => {
  const handler = async (req) => {
    if (req.module === "panel") return errorRes(req.resource, CODE.NOT_FOUND, "panel missing", 404);
    return jsonRes(200, pack("v1", req.lang, req.module, 1, { [`${req.module}.k`]: "ok" }));
  };
  const h = harness(handler);
  await h.loader.switchLanguage("zh-CN", ["common", "panel"]);
  const snap2 = await h.loader.retryFailed();
  const panel = snap2.modules.panel;
  assert.equal(panel.status, STATUS.DEGRADED);
  assert.equal(panel.attempts, 2);
  assert.equal(snap2.dict["panel.title"], "回退面板");
});

test("fallback and recovery protect newer unmerged edits", async () => {
  const editorRes = res("v1", "zh-CN", "editor");
  let editorCalls = 0;
  const handler = async (req) => {
    if (req.resource === editorRes) {
      editorCalls += 1;
      if (editorCalls === 1) return errorRes(editorRes, CODE.NOT_FOUND, "missing", 404);
      return jsonRes(200, pack("v1", "zh-CN", "editor", 2, { "editor.save": "服务器保存" }));
    }
    return jsonRes(200, pack("v1", req.lang, req.module, 1, { [`${req.module}.k`]: "ok" }));
  };
  const store = new UnmergedStore();
  store.addEdit("zh-CN", "editor", { key: "editor.save", value: "较新未合并：我的措辞", revision: 100, origin: "user" });
  const h = harness(handler, { unmerged: store });

  const snap1 = await h.loader.switchLanguage("zh-CN", ["common", "editor"]);
  assert.equal(snap1.modules.editor.status, STATUS.DEGRADED);
  assert.equal(snap1.dict["editor.save"], "较新未合并：我的措辞");
  assert.deepEqual(snap1.modules.editor.protectedKeys, ["editor.save"]);

  const snap2 = await h.loader.retryFailed();
  assert.equal(snap2.modules.editor.status, STATUS.READY);
  assert.equal(snap2.dict["editor.save"], "较新未合并：我的措辞");
  assert.equal(store.for("zh-CN", "editor").length, 1, "store retains unmerged content");
});

test("manifest version update invalidates old cache and pins new switch", async () => {
  const v1Res = res("v1", "zh-CN", "common");
  const v2Res = res("v2", "zh-CN", "common");
  const packs = {
    [v1Res]: pack("v1", "zh-CN", "common", 1, { "common.appName": "v1名称" }),
    [v2Res]: pack("v2", "zh-CN", "common", 2, { "common.appName": "v2名称" }),
  };
  const handler = async (req) => {
    if (req.kind === "manifest") {
      const version = req.version || "v2";
      return jsonRes(200, { ...testManifest(), version });
    }
    return mapHandler(packs)(req);
  };
  const h = harness(handler);

  await h.loader.switchLanguage("zh-CN", ["common"]);
  assert.equal(h.loader.cache.size, 1);
  h.loader.cache.set("zh-CN", "common", "v1", packs[v1Res], 1);

  const snap = await h.loader.switchManifestVersion("v2", "zh-CN", ["common"]);
  assert.equal(snap.version, "v2");
  assert.equal(snap.dict["common.appName"], "v2名称");
  assert.equal(h.loader.cache.size, 1);
  assert.equal(h.loader.cache.get("zh-CN", "common", "v1"), undefined);
  assert.ok(h.loader.cache.get("zh-CN", "common", "v2"));
  assert.ok(h.events.some((e) => e.type === "cache-invalidate"));
  assert.ok(h.calls.some((c) => c.resource.includes("/v1/")));
  assert.ok(h.calls.some((c) => c.resource.includes("/v2/")));
});

test("concurrent switches: stale run does not commit over newest", async () => {
  let releaseZh;
  const zhEntered = new Promise((resolve) => { globalThis.__zhEntered2 = resolve; });
  const handler = async (req) => {
    if (req.lang === "zh-CN") {
      globalThis.__zhEntered2();
      await new Promise((resolve) => { releaseZh = resolve; });
    }
    return jsonRes(200, pack("v1", req.lang, req.module, 1, { [`${req.module}.marker`]: `LANG-${req.lang}` }));
  };
  const h = harness(handler);
  const zhPromise = h.loader.switchLanguage("zh-CN", ["common"]);
  await zhEntered;
  const en = await h.loader.switchLanguage("en-US", ["common"]);
  assert.equal(en.lang, "en-US");
  assert.equal(h.loader.active.lang, "en-US");
  releaseZh();
  const zh = await zhPromise;
  assert.equal(zh.lang, "zh-CN");
  assert.equal(h.loader.active.lang, "en-US", "stale zh run must not win");
});

test("version mismatch response routes to fallback", async () => {
  const editorRes = res("v1", "zh-CN", "editor");
  const handler = async (req) => {
    if (req.resource === editorRes) {
      return jsonRes(200, pack("v999", "zh-CN", "editor", 9, { "editor.save": "错版本" }));
    }
    return jsonRes(200, pack("v1", req.lang, req.module, 1, { [`${req.module}.k`]: "ok" }));
  };
  const h = harness(handler);
  const snap = await h.loader.switchLanguage("zh-CN", ["common", "editor"]);
  assert.equal(snap.modules.editor.status, STATUS.DEGRADED);
  assert.equal(snap.modules.editor.code, CODE.VERSION_MISMATCH);
  assert.equal(snap.dict["editor.save"], "回退保存");
});

test("loadModules loads only newly requested modules on demand", async () => {
  const packs = happyPacks("v1", "zh-CN");
  const h = harness(mapHandler(packs));

  const first = await h.loader.switchLanguage("zh-CN", ["common"]);
  assert.equal(first.report.ready, 1);
  assert.equal(h.calls.length, 1);

  const second = await h.loader.loadModules("zh-CN", ["editor"]);
  // common is served from cache; only editor is fetched on demand.
  assert.equal(second.report.cached, 1);
  assert.equal(second.report.ready, 1);
  assert.equal(h.calls.length, 2);
  assert.match(h.calls[1].resource, /\/editor\.json$/);
  assert.equal(second.dict["editor.save"], "保存-zh-CN");

  // Loading the same module again is a cache hit (no new request).
  const third = await h.loader.loadModules("zh-CN", ["panel"]);
  assert.equal(h.calls.length, 3);
  assert.equal(third.report.cached, 2); // common + editor
  assert.equal(third.report.ready, 1); // panel
});

// Dynamic language pack loader — browser/Node isomorphic core.
// Semantic port of internal/langpack (Go); covered by web/test/langpack.test.js.
// No DOM or third-party dependencies: fetch and clock are injectable.

export const STATUS = Object.freeze({
  PENDING: "pending",
  LOADING: "loading",
  READY: "ready",
  CACHED: "cached",
  DEGRADED: "degraded",
  FAILED: "failed",
});

export const SOURCE = Object.freeze({
  SERVER: "server",
  CACHE: "cache",
  FALLBACK: "local-fallback",
  UNKNOWN: "unknown",
  NONE: "",
});

export const CODE = Object.freeze({
  BAD_MANIFEST: "BAD_MANIFEST",
  NOT_FOUND: "MODULE_NOT_FOUND",
  FETCH_FAILED: "MODULE_FETCH_FAILED",
  VERSION_MISMATCH: "VERSION_MISMATCH",
  NO_SOURCE: "NO_SOURCE",
  DEP_UNRESOLVED: "DEPENDENCY_UNRESOLVED",
  DEP_CYCLE: "DEPENDENCY_CYCLE",
  NOT_IN_MANIFEST: "MODULE_NOT_IN_MANIFEST",
});

export const USABLE_STATUSES = new Set([STATUS.READY, STATUS.CACHED, STATUS.DEGRADED]);

export const STATUS_LABELS_ZH = Object.freeze({
  pending: "待处理",
  loading: "加载中",
  ready: "已就绪",
  cached: "缓存命中",
  degraded: "本地回退",
  failed: "失败",
});

export const SOURCE_LABELS_ZH = Object.freeze({
  server: "服务器响应",
  cache: "版本缓存",
  "local-fallback": "本地回退",
  unknown: "未知",
  "": "未知",
});

const STATUS_DICT_KEY = {
  pending: "common.statusPending",
  loading: "common.statusLoading",
  ready: "common.statusReady",
  cached: "common.statusCached",
  degraded: "common.statusDegraded",
  failed: "common.statusFailed",
};

const SOURCE_DICT_KEY = {
  server: "common.sourceServer",
  cache: "common.sourceCache",
  "local-fallback": "common.sourceFallback",
  unknown: "common.sourceUnknown",
  "": "common.sourceUnknown",
};

// Display helpers: pack dictionary wording wins (so English/Japanese switches
// translate the badges); the canonical Chinese fallback guarantees that a
// module without any source always renders 未知.
export function statusLabel(status, dict) {
  const key = STATUS_DICT_KEY[status];
  if (key && dict && Object.prototype.hasOwnProperty.call(dict, key) && dict[key]) {
    return dict[key];
  }
  return STATUS_LABELS_ZH[status] ?? "未知";
}

export function sourceLabel(source, dict) {
  const key = SOURCE_DICT_KEY[source || ""] ?? "common.sourceUnknown";
  if (dict && Object.prototype.hasOwnProperty.call(dict, key) && dict[key]) {
    return dict[key];
  }
  return SOURCE_LABELS_ZH[source || ""] ?? "未知";
}

export function resolveResource(template, version, lang, moduleId) {
  return String(template || "")
    .replaceAll("{version}", version)
    .replaceAll("{lang}", lang)
    .replaceAll("{module}", moduleId)
    .replaceAll("{id}", moduleId);
}

export function joinUrl(baseUrl, resource) {
  return String(baseUrl || "").replace(/\/+$/, "") + "/" + String(resource || "").replace(/^\/+/, "");
}

export function manifestUrl(baseUrl, version) {
  let url = String(baseUrl || "").replace(/\/+$/, "") + "/api/manifest";
  if (version) url += "?version=" + encodeURIComponent(version);
  return url;
}

export class FetchError extends Error {
  constructor(code, resource, message, status = 0) {
    super(message || code);
    this.name = "FetchError";
    this.code = code;
    this.resource = resource;
    this.status = status;
  }
}

// VersionedCache namespaces entries by manifest version.
export class VersionedCache {
  constructor() {
    this.entries = new Map();
    this.hits = 0;
    this.misses = 0;
  }

  static key(version, lang, moduleId) {
    return `${version}\u0000${lang}\u0000${moduleId}`;
  }

  get(lang, moduleId, version) {
    const key = VersionedCache.key(version, lang, moduleId);
    const entry = this.entries.get(key);
    if (entry) {
      this.hits++;
      return entry;
    }
    this.misses++;
    return undefined;
  }

  set(lang, moduleId, version, pack, savedAt) {
    this.entries.set(VersionedCache.key(version, lang, moduleId), {
      lang, moduleId, version, pack, savedAt: savedAt ?? Date.now(),
    });
  }

  invalidateVersion(version) {
    const prefix = version + "\u0000";
    let removed = 0;
    for (const key of [...this.entries.keys()]) {
      if (key.startsWith(prefix)) {
        this.entries.delete(key);
        removed++;
      }
    }
    return removed;
  }

  invalidateAll() {
    this.entries.clear();
  }

  get size() {
    return this.entries.size;
  }

  versions() {
    return [...new Set([...this.entries.values()].map((e) => e.version))].sort();
  }

  stats() {
    return { hits: this.hits, misses: this.misses, entries: this.entries.size };
  }
}

// UnmergedStore keeps newer local edits across fallback/retry recovery.
export class UnmergedStore {
  constructor() {
    this.edits = new Map(); // scope -> LocalEdit[]
    this.nextRev = 100;
  }

  static scope(lang, moduleId) {
    return `${lang}\u0000${moduleId}`;
  }

  add(lang, moduleId, key, value, origin = "user") {
    this.nextRev += 1;
    const edit = { key, value, revision: this.nextRev, origin };
    this.addEdit(lang, moduleId, edit);
    return edit;
  }

  addEdit(lang, moduleId, edit) {
    if (edit.revision > this.nextRev) this.nextRev = edit.revision;
    const scope = UnmergedStore.scope(lang, moduleId);
    if (!this.edits.has(scope)) this.edits.set(scope, []);
    this.edits.get(scope).push({ ...edit });
  }

  for(lang, moduleId) {
    const list = this.edits.get(UnmergedStore.scope(lang, moduleId)) ?? [];
    return [...list].sort((a, b) => a.revision - b.revision);
  }

  all() {
    return Object.fromEntries([...this.edits.entries()].map(([k, v]) => [k, [...v]]));
  }

  clear() {
    this.edits.clear();
  }
}

// mergeProtected is the JS port of langpack.MergeProtected.
export function mergeProtected(base, baseRev, incoming, incomingRev, edits) {
  const merged = { ...(base || {}) };
  const winnerRev = new Map();
  for (const key of Object.keys(base || {})) winnerRev.set(key, baseRev || 0);
  if (incoming) {
    for (const [key, value] of Object.entries(incoming)) {
      if ((incomingRev || 0) >= (winnerRev.get(key) ?? 0)) {
        merged[key] = value;
        winnerRev.set(key, incomingRev || 0);
      }
    }
  }
  const protectedKeys = new Set();
  const superseded = [];
  for (const edit of edits || []) {
    if (edit.revision > (winnerRev.get(edit.key) ?? 0)) {
      merged[edit.key] = edit.value;
      winnerRev.set(edit.key, edit.revision);
      protectedKeys.add(edit.key);
    } else {
      superseded.push(edit.key);
    }
  }
  return {
    strings: merged,
    protected: [...protectedKeys].sort(),
    superseded: [...new Set(superseded)].sort(),
  };
}

export function analyzePlan(manifest, requested) {
  const cycle = new Set();
  const state = new Map(); // 0 unseen, 1 visiting, 2 done
  const stack = [];
  const byId = new Map((manifest.modules || []).map((m) => [m.id, m]));
  const dfs = (id) => {
    if (state.get(id) === 2) return;
    if (state.get(id) === 1) {
      const at = stack.lastIndexOf(id);
      for (let i = at; i < stack.length; i++) cycle.add(stack[i]);
      cycle.add(id);
      return;
    }
    state.set(id, 1);
    stack.push(id);
    const desc = byId.get(id);
    for (const dep of desc?.dependsOn ?? []) dfs(dep);
    stack.pop();
    state.set(id, 2);
  };
  for (const id of requested) dfs(id);
  return { cycle, byId };
}

// httpFetch is the default transport using the global fetch.
export async function httpFetch(req) {
  const res = await fetch(req.url, { headers: { Accept: "application/json" } });
  const text = await res.text();
  let data = null;
  try {
    data = text ? JSON.parse(text) : null;
  } catch {
    data = null;
  }
  const headers = {};
  res.headers.forEach((value, key) => {
    headers[key] = value;
  });
  return { status: res.status, headers, data, rawText: text };
}

function pendingState(lang, moduleId, version) {
  return {
    lang, moduleId, resource: "", version, revision: 0,
    status: STATUS.PENDING, source: SOURCE.NONE,
    code: "", message: "", attempts: 0,
    protectedKeys: [], keys: {}, updatedAt: 0,
  };
}

export class Loader {
  constructor(options = {}) {
    this.baseUrl = (options.baseUrl || "").replace(/\/+$/, "");
    this.fetchImpl = options.fetchImpl || httpFetch;
    this.cache = options.cache || new VersionedCache();
    // fallback shape: { [lang]: { [moduleId]: { revision, strings } } }
    this.fallback = options.fallback || {};
    this.unmerged = options.unmerged || new UnmergedStore();
    this.now = options.now || (() => Date.now());
    this.onEvent = options.onEvent || null;

    this.manifest = null;
    this.epoch = 0;
    this.latestRun = null;
    this.activeSnapshot = null;
    this.listeners = new Map();
    this.listenerSeq = 0;
    this.inflight = new Map();
    this.requested = new Map();
  }

  emit(event) {
    const ev = { time: new Date(this.now()).toISOString(), ...event };
    if (this.onEvent) this.onEvent(ev);
  }

  subscribe(fn) {
    this.listenerSeq += 1;
    const id = this.listenerSeq;
    this.listeners.set(id, fn);
    return () => this.listeners.delete(id);
  }

  get active() {
    return this.activeSnapshot;
  }

  manifestVersion() {
    return this.manifest?.version || "";
  }

  getModuleState(lang, moduleId) {
    return this.activeSnapshot?.modules?.[moduleId] || null;
  }

  async loadManifest(version = "") {
    const req = { url: manifestUrl(this.baseUrl, version), resource: "api/manifest", kind: "manifest", version };
    const res = await this.fetchImpl(req);
    if (res.status >= 400) {
      const e = res.data?.error || {};
      throw new FetchError(e.code || CODE.BAD_MANIFEST, e.resource || "api/manifest", e.message || `HTTP ${res.status}`, res.status);
    }
    const manifest = res.data;
    if (!manifest || typeof manifest !== "object" || !manifest.version) {
      throw new FetchError(CODE.BAD_MANIFEST, "api/manifest", "manifest missing version");
    }
    if (!Array.isArray(manifest.modules) || manifest.modules.length === 0) {
      throw new FetchError(CODE.BAD_MANIFEST, "api/manifest", "manifest has no modules");
    }
    this.manifest = manifest;
    this.emit({ type: "manifest", version: manifest.version, message: `manifest ${manifest.version} loaded with ${manifest.modules.length} modules` });
    return manifest;
  }

  defaultRequested() {
    return (this.manifest?.modules || [])
      .filter((m) => m.required && String(m.resource || "").trim())
      .map((m) => m.id);
  }

  async switchManifestVersion(version, lang, ids) {
    const oldVersion = this.manifest?.version || "";
    const manifest = await this.loadManifest(version);
    if (oldVersion && oldVersion !== manifest.version) {
      const removed = this.cache.invalidateVersion(oldVersion);
      this.emit({
        type: "cache-invalidate", version: oldVersion, code: "VERSION_UPDATED",
        message: `manifest version updated ${oldVersion} -> ${manifest.version}; invalidated ${removed} old cached module(s)`,
      });
    }
    return this.switchLanguage(lang, ids);
  }

  async loadModules(lang, ids) {
    const prev = this.requested.get(lang) || [];
    const union = [...new Set([...prev, ...(ids || [])])];
    return this.switchLanguage(lang, union);
  }

  async switchLanguage(lang, ids) {
    if (!this.manifest) throw new Error("langpack: manifest not loaded; call loadManifest first");
    this.epoch += 1;
    const seq = this.epoch;
    const requested = ids && ids.length ? [...ids] : this.defaultRequested();
    const analysis = analyzePlan(this.manifest, requested);
    const run = {
      id: seq, lang, version: this.manifest.version,
      manifest: this.manifest, nodes: new Map(), cycle: analysis.cycle,
    };
    this.latestRun = run;
    this.requested.set(lang, [...requested]);

    this.emit({
      type: "switch-start", epoch: seq, lang, version: run.version,
      message: `switch to ${lang} pinned at manifest ${run.version} (${requested.length} requested module(s))`,
    });

    await Promise.all(requested.filter(Boolean).map((id) => this.runEnsure(run, id, false)));
    return this.commitRun(run, seq);
  }

  async retryFailed() {
    const run = this.latestRun;
    if (!run) throw new Error("langpack: no load run yet; call switchLanguage first");
    const targets = [...run.nodes.values()]
      .filter((n) => n.state.status === STATUS.DEGRADED || n.state.status === STATUS.FAILED)
      .map((n) => n.id)
      .sort();
    this.emit({
      type: "retry-start", lang: run.lang, version: run.version, module: targets.join(","),
      message: `user retry requests only ${targets.length} failed/degraded module(s): ${targets.join(", ")}`,
    });
    return this.retryTargets(run, targets);
  }

  // retryModule retries exactly one failed/degraded module (per-row button).
  async retryModule(id) {
    const run = this.latestRun;
    if (!run) throw new Error("langpack: no load run yet; call switchLanguage first");
    const node = run.nodes.get(id);
    if (!node || (node.state.status !== STATUS.DEGRADED && node.state.status !== STATUS.FAILED)) {
      return this.activeSnapshot;
    }
    this.emit({
      type: "retry-start", lang: run.lang, version: run.version, module: id,
      message: `user retry requests only module ${id}`,
    });
    return this.retryTargets(run, [id]);
  }

  async retryTargets(run, targets) {
    await Promise.all(targets.map((id) => this.runEnsure(run, id, true)));
    const pending = [...run.nodes.values()]
      .filter((n) => n.state.status === STATUS.PENDING)
      .map((n) => n.id);
    for (const id of pending) {
      await this.runEnsure(run, id, false);
    }
    return this.commitRun(run, run.id);
  }

  runEnsure(run, id, force) {
    let node = run.nodes.get(id);
    if (!node) {
      node = { id, state: pendingState(run.lang, id, run.version), inflight: null };
      run.nodes.set(id, node);
    }
    if (!force && USABLE_STATUSES.has(node.state.status)) return Promise.resolve(node.state);
    if (node.inflight) return node.inflight;
    node.inflight = this.runResolve(run, node, force).finally(() => {
      node.inflight = null;
    });
    return node.inflight;
  }

  markPending(run, node, code, message) {
    const st = node.state;
    st.status = STATUS.PENDING;
    st.source = SOURCE.NONE;
    st.code = code;
    st.message = message;
    st.updatedAt = this.now();
    this.emit({ type: "module-pending", epoch: run.id, lang: run.lang, module: node.id, version: run.version, resource: st.resource, code, message });
    return st;
  }

  mergeEffective(run, id, incoming, incomingRev, hasIncoming) {
    const fb = this.fallback?.[run.lang]?.[id];
    return mergeProtected(
      fb?.strings || {}, fb?.revision || 0,
      hasIncoming ? incoming : null, hasIncoming ? incomingRev || 0 : 0,
      this.unmerged.for(run.lang, id),
    );
  }

  async runResolve(run, node, force) {
    const id = node.id;
    const st = node.state;
    const desc = run.manifest.modules.find((m) => m.id === id) || null;

    if (!desc) {
      return this.markPending(run, node, CODE.NOT_IN_MANIFEST, `模块 ${id} 不在清单 ${run.version} 中，加载保持待处理`);
    }
    const resource = resolveResource(desc.resource, run.version, run.lang, id);
    st.resource = resource;
    st.version = run.version;

    if (run.cycle.has(id)) {
      return this.markPending(run, node, CODE.DEP_CYCLE, `模块 ${id} 处于依赖循环中，未解决的依赖让加载保持待处理`);
    }
    if (!String(desc.resource || "").trim()) {
      st.status = STATUS.PENDING;
      st.source = SOURCE.NONE;
      st.code = CODE.NO_SOURCE;
      st.message = `模块 ${id} 未配置资源来源，显示为未知`;
      st.updatedAt = this.now();
      this.emit({ type: "module-pending", epoch: run.id, lang: run.lang, module: id, version: run.version, code: CODE.NO_SOURCE, message: st.message });
      return st;
    }

    for (const depId of desc.dependsOn || []) {
      if (!run.manifest.modules.some((m) => m.id === depId)) {
        return this.markPending(run, node, CODE.DEP_UNRESOLVED, `依赖模块 ${depId} 未在清单中声明，${id} 的加载保持待处理`);
      }
      const depState = await this.runEnsure(run, depId, false);
      if (!USABLE_STATUSES.has(depState.status)) {
        return this.markPending(run, node, CODE.DEP_UNRESOLVED,
          `依赖 ${depId} 状态为 ${depState.status}（${depState.code}）尚未解决，${id} 保持待处理`);
      }
    }

    if (!force) {
      const entry = this.cache.get(run.lang, id, run.version);
      if (entry?.pack) {
        const merged = this.mergeEffective(run, id, entry.pack.strings, entry.pack.revision, true);
        Object.assign(st, {
          status: STATUS.CACHED, source: SOURCE.CACHE, code: "", message: "",
          revision: entry.pack.revision, keys: merged.strings, protectedKeys: merged.protected,
          updatedAt: this.now(),
        });
        this.emit({ type: "module-cached", epoch: run.id, lang: run.lang, module: id, version: run.version, resource, message: `${id} 命中版本缓存 ${run.version}（${Object.keys(merged.strings).length} 键）` });
        return st;
      }
    }

    st.attempts += 1;
    let pack;
    try {
      pack = await this.fetchModule(run, id, resource);
    } catch (err) {
      return this.settleRemoteFailure(run, node, err);
    }
    if (pack.manifestVersion !== run.version) {
      return this.settleRemoteFailure(run, node, new FetchError(
        CODE.VERSION_MISMATCH, resource,
        `响应版本 ${pack.manifestVersion} 与同一清单版本 ${run.version} 不一致`,
      ));
    }

    this.cache.set(run.lang, id, run.version, pack, this.now());
    const merged = this.mergeEffective(run, id, pack.strings, pack.revision, true);
    Object.assign(st, {
      status: STATUS.READY, source: SOURCE.SERVER, code: "", message: "",
      revision: pack.revision, keys: merged.strings, protectedKeys: merged.protected,
      updatedAt: this.now(),
    });
    this.emit({ type: "module-ready", epoch: run.id, lang: run.lang, module: id, version: run.version, resource, message: `${id} 从 Mock 服务器加载 ${run.version}（revision=${pack.revision}，${Object.keys(merged.strings).length} 键）` });
    return st;
  }

  settleRemoteFailure(run, node, err) {
    const id = node.id;
    const st = node.state;
    const code = err?.code || CODE.FETCH_FAILED;
    const message = err?.message || String(err);
    const fb = this.fallback?.[run.lang]?.[id];
    if (!fb) {
      Object.assign(st, { status: STATUS.FAILED, source: SOURCE.SERVER, code, message, updatedAt: this.now() });
      this.emit({ type: "module-failed", epoch: run.id, lang: run.lang, module: id, version: run.version, resource: st.resource, code, message: `${id} 失败且无本地回退：${message}` });
      return st;
    }
    const merged = mergeProtected(fb.strings || {}, fb.revision || 1, null, 0, this.unmerged.for(run.lang, id));
    Object.assign(st, {
      status: STATUS.DEGRADED, source: SOURCE.FALLBACK, code, message,
      revision: fb.revision || 1, keys: merged.strings, protectedKeys: merged.protected,
      updatedAt: this.now(),
    });
    this.emit({
      type: "module-fallback", epoch: run.id, lang: run.lang, module: id, version: run.version,
      resource: st.resource, code,
      message: `${id} 远端失败（${code}），已先用本地回退资源 ${st.resource}；保护未合并条目 ${merged.protected.length} 条；可单独重试`,
    });
    return st;
  }

  fetchModule(run, id, resource) {
    const key = `${run.version}\u0000${run.lang}\u0000${id}`;
    if (this.inflight.has(key)) return this.inflight.get(key);
    const promise = this.doFetch(run, id, resource).finally(() => this.inflight.delete(key));
    this.inflight.set(key, promise);
    return promise;
  }

  async doFetch(run, id, resource) {
    const req = {
      url: joinUrl(this.baseUrl, resource), resource,
      lang: run.lang, module: id, version: run.version, kind: "module",
    };
    const res = await this.fetchImpl(req);
    if (res.status >= 400) {
      const e = res.data?.error || {};
      throw new FetchError(e.code || CODE.FETCH_FAILED, e.resource || resource, e.message || `HTTP ${res.status}`, res.status);
    }
    const pack = res.data;
    if (!pack || typeof pack !== "object") {
      throw new FetchError(CODE.FETCH_FAILED, resource, "invalid module JSON", res.status);
    }
    if (!pack.resource) pack.resource = resource;
    return pack;
  }

  buildSnapshot(run) {
    const ids = [...run.nodes.keys()].sort();
    const snap = {
      epoch: run.id, lang: run.lang, version: run.version,
      committedAt: new Date(this.now()).toISOString(),
      dict: {}, modules: {},
      report: { ready: 0, cached: 0, degraded: 0, failed: 0, pending: 0, protectedKeys: [] },
    };
    const protectedSet = new Set();
    for (const id of ids) {
      const st = run.nodes.get(id).state;
      const copy = { ...st, keys: { ...(st.keys || {}) }, protectedKeys: [...(st.protectedKeys || [])] };
      snap.modules[id] = copy;
      if (st.status === STATUS.READY) snap.report.ready++;
      else if (st.status === STATUS.CACHED) snap.report.cached++;
      else if (st.status === STATUS.DEGRADED) snap.report.degraded++;
      else if (st.status === STATUS.FAILED) snap.report.failed++;
      else if (st.status === STATUS.PENDING) snap.report.pending++;
      if (USABLE_STATUSES.has(st.status)) {
        Object.assign(snap.dict, copy.keys);
        for (const key of copy.protectedKeys) protectedSet.add(key);
      }
    }
    snap.report.protectedKeys = [...protectedSet].sort();
    return snap;
  }

  commitRun(run, seq) {
    const snap = this.buildSnapshot(run);
    const committed = this.latestRun === run;
    if (committed) {
      this.activeSnapshot = snap;
      for (const fn of [...this.listeners.values()]) {
        try {
          fn(snap);
        } catch (err) {
          console.error("langpack snapshot listener failed", err);
        }
      }
    }
    this.emit({
      type: committed ? "commit" : "commit-superseded", epoch: seq, lang: snap.lang, version: snap.version,
      message: committed
        ? `atomic commit #${seq} for ${snap.lang}@${snap.version}: ${Object.keys(snap.dict).length} keys | ready=${snap.report.ready} cached=${snap.report.cached} fallback=${snap.report.degraded} failed=${snap.report.failed} pending=${snap.report.pending}`
        : "run superseded by a newer switch; its snapshot was not committed",
    });
    return snap;
  }
}

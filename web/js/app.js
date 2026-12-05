// Workbench wiring: creates the Loader against the same-origin Go mock server,
// renders the atomic snapshot into the DOM, drives mock fault controls and the
// protected-unmerged panel, and keeps the page draft independent of switches.

import { Loader, statusLabel, sourceLabel } from "./langpack.js";
import { FALLBACK_PACKS } from "./fallback-data.js";
import { renderTranslations, interpolate, createDraftStore } from "./dom-i18n.js";

const K = {
  draftChars: "common.draftChars",
  protectedBadge: "common.protectedBadge",
  retryOne: "common.retryOne",
  unmergedEmpty: "common.unmergedEmpty",
};

const $ = (id) => document.getElementById(id);

// Generated fallback bundle shape: FALLBACK_PACKS[lang].modules[module].
const fallback = Object.fromEntries(
  Object.entries(FALLBACK_PACKS).map(([lang, pack]) => [lang, pack.modules]),
);

const eventLogEl = $("eventLog");
const noEventsEl = $("noEvents");
const moduleTbody = $("moduleTbody");
const commitInfo = $("commitInfo");
const protectedBar = $("protectedBar");
const unmergedList = $("unmergedList");
const serverLogEl = $("serverLog");
const draftEl = $("draft");
const draftCountEl = $("draftCount");
const langSelect = $("langSelect");
const versionSelect = $("versionSelect");

const loader = new Loader({
  baseUrl: "",
  fallback,
  onEvent: (ev) => appendEvent(ev),
});

let currentLang = "zh-CN";
const requestedIds = ["common", "editor", "panel", "legacy", "experimental"];

const draft = createDraftStore(draftEl, "langpack-loader:draft");
draft.bind((value) => updateDraftCount(value));

function t(key) {
  return loader.active?.dict?.[key] ?? "";
}

function updateDraftCount(value = draft.value) {
  const template = t(K.draftChars) || "草稿长度：{n} 字符";
  draftCountEl.textContent = interpolate(template, { n: value.length });
}

function pad2(n) {
  return String(n).padStart(2, "0");
}

function appendEvent(ev) {
  noEventsEl.classList.add("hidden");
  const li = document.createElement("li");
  li.className = `t-${ev.type}`;
  const date = new Date(ev.time || Date.now());
  const timeEl = document.createElement("span");
  timeEl.className = "ev-time";
  timeEl.textContent = `${pad2(date.getHours())}:${pad2(date.getMinutes())}:${pad2(date.getSeconds())}`;
  const body = document.createElement("span");
  const typeEl = document.createElement("span");
  typeEl.className = "ev-type";
  typeEl.textContent = ev.type;
  body.appendChild(typeEl);
  body.appendChild(document.createTextNode(ev.message || ""));
  li.append(timeEl, body);
  eventLogEl.prepend(li);
  while (eventLogEl.children.length > 60) {
    eventLogEl.removeChild(eventLogEl.lastChild);
  }
}

function renderModuleTable(snap) {
  const dict = snap.dict;
  const order = (loader.manifest?.modules || []).map((m) => m.id);
  const ids = Object.keys(snap.modules).sort((a, b) => {
    const ia = order.indexOf(a);
    const ib = order.indexOf(b);
    return (ia === -1 ? 999 : ia) - (ib === -1 ? 999 : ib) || a.localeCompare(b);
  });
  moduleTbody.replaceChildren();

  for (const id of ids) {
    const st = snap.modules[id];
    const desc = loader.manifest?.modules?.find((m) => m.id === id);
    const tr = document.createElement("tr");

    const tdId = document.createElement("td");
    const idSpan = document.createElement("span");
    idSpan.className = "mod-id";
    idSpan.textContent = id;
    tdId.appendChild(idSpan);
    if (desc?.title) tdId.title = desc.title;
    tr.appendChild(tdId);

    const tdRes = document.createElement("td");
    const resSpan = document.createElement("span");
    resSpan.className = "resource";
    resSpan.textContent = st.resource || "—";
    tdRes.appendChild(resSpan);
    if (st.code) {
      const codeEl = document.createElement("span");
      codeEl.className = "code-text";
      codeEl.textContent = st.code;
      tdRes.appendChild(codeEl);
    }
    tr.appendChild(tdRes);

    const tdVer = document.createElement("td");
    tdVer.className = "ver";
    tdVer.textContent = st.version ? `${st.version}${st.revision ? ` · r${st.revision}` : ""}` : "—";
    tr.appendChild(tdVer);

    const tdStatus = document.createElement("td");
    const badge = document.createElement("span");
    badge.className = `badge ${st.status === "unknown" ? "unknown" : st.status}`;
    badge.textContent = statusLabel(st.status, dict);
    if (st.message) badge.title = st.message;
    tdStatus.appendChild(badge);
    tr.appendChild(tdStatus);

    const tdSource = document.createElement("td");
    const sourceSpan = document.createElement("span");
    sourceSpan.className = "source-text";
    sourceSpan.textContent = sourceLabel(st.source, dict);
    if (st.message) sourceSpan.title = st.message;
    tdSource.appendChild(sourceSpan);
    tr.appendChild(tdSource);

    const tdTries = document.createElement("td");
    tdTries.textContent = String(st.attempts || 0);
    tr.appendChild(tdTries);

    const tdAction = document.createElement("td");
    if (st.status === "degraded" || st.status === "failed") {
      const retryBtn = document.createElement("button");
      retryBtn.type = "button";
      retryBtn.className = "btn small primary";
      retryBtn.dataset.retry = id;
      retryBtn.textContent = dict[K.retryOne] || "重试";
      tdAction.appendChild(retryBtn);
    } else if (st.status === "pending") {
      const pendingMark = document.createElement("span");
      pendingMark.className = "muted";
      pendingMark.textContent = "…";
      pendingMark.title = st.message || "";
      tdAction.appendChild(pendingMark);
    } else {
      tdAction.textContent = "—";
    }
    tr.appendChild(tdAction);
    moduleTbody.appendChild(tr);
  }
}

function renderProtected(snap) {
  const keys = snap.report.protectedKeys || [];
  if (!keys.length) {
    protectedBar.classList.add("hidden");
    protectedBar.textContent = "";
    return;
  }
  protectedBar.classList.remove("hidden");
  const label = interpolate(t(K.protectedBadge) || "已保护 {n} 条较新未合并内容", { n: keys.length });
  protectedBar.textContent = `${label}：${keys.join(", ")}`;
}

function renderUnmerged() {
  unmergedList.replaceChildren();
  const entries = [];
  for (const [scope, edits] of Object.entries(loader.unmerged.all())) {
    const sep = scope.indexOf("\u0000");
    const lang = scope.slice(0, sep);
    const moduleId = scope.slice(sep + 1);
    for (const edit of edits) entries.push({ lang, moduleId, ...edit });
  }
  if (!entries.length) {
    const empty = document.createElement("li");
    empty.className = "unmerged-empty";
    empty.textContent = t(K.unmergedEmpty) || "暂无本地未合并内容";
    unmergedList.appendChild(empty);
    return;
  }
  for (const entry of entries) {
    const li = document.createElement("li");
    const left = document.createElement("span");
    const code = document.createElement("code");
    code.textContent = `${entry.lang}/${entry.moduleId} · ${entry.key} @rev${entry.revision}`;
    left.appendChild(code);
    left.appendChild(document.createTextNode(` — ${entry.value}`));
    const tag = document.createElement("span");
    tag.className = "badge ready";
    tag.textContent = "protected";
    li.append(left, tag);
    unmergedList.appendChild(li);
  }
}

function renderSnapshot(snap) {
  renderTranslations(document, snap.dict);
  updateDraftCount();
  commitInfo.textContent =
    `#${snap.epoch} · ${snap.lang} · ${snap.version} · ` +
    `ready ${snap.report.ready} / cached ${snap.report.cached} / fallback ${snap.report.degraded} / ` +
    `failed ${snap.report.failed} / pending ${snap.report.pending}`;
  renderModuleTable(snap);
  renderProtected(snap);
  renderUnmerged();
  const reportsState = snap.modules.reports;
  $("reportsCard").classList.toggle(
    "hidden",
    !reportsState || !["ready", "cached", "degraded"].includes(reportsState.status),
  );
}

loader.subscribe(renderSnapshot);

async function refreshServerLog() {
  try {
    const res = await fetch("/mock/state");
    const state = await res.json();
    const lines = [
      `# mock state: ${(state.faults || []).length} active fault(s), ${(state.requests || []).length} request record(s)`,
    ];
    for (const fault of state.faults || []) {
      lines.push(
        `FAULT ${fault.resource} missing=${fault.missing} remaining=${fault.remaining}/${fault.failTimes} ` +
          `status=${fault.status || ""} code=${fault.code || ""}`,
      );
    }
    for (const rec of (state.requests || []).slice(-40)) {
      const clock = String(rec.time || "").slice(11, 19);
      lines.push(
        `#${String(rec.seq).padStart(3, "0")} ${clock} ${String(rec.outcome).toUpperCase().padEnd(7)} ` +
          `${rec.status} ${rec.resource}`,
      );
    }
    serverLogEl.textContent = lines.join("\n");
  } catch (err) {
    serverLogEl.textContent = `无法获取 /mock/state：${err.message}`;
  }
}

async function postControl(body) {
  const res = await fetch("/mock/control", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  return res.json();
}

async function postReset() {
  await fetch("/mock/reset", { method: "POST" });
}

async function runSwitch(options = {}) {
  try {
    if (options.fresh) loader.cache.invalidateAll();
    await loader.switchLanguage(currentLang, requestedIds);
    refreshServerLog();
  } catch (err) {
    appendEvent({ type: "local-error", time: new Date().toISOString(), message: `切换失败：${err.message}` });
  }
}

langSelect.addEventListener("change", () => {
  currentLang = langSelect.value;
  runSwitch();
});

versionSelect.addEventListener("change", async () => {
  const version = versionSelect.value;
  try {
    await loader.switchManifestVersion(version, currentLang, requestedIds);
    versionSelect.value = loader.manifest.version;
    refreshServerLog();
  } catch (err) {
    appendEvent({ type: "local-error", time: new Date().toISOString(), message: `版本切换失败：${err.message}` });
  }
});

$("reloadBtn").addEventListener("click", runSwitch);

$("retryAllBtn").addEventListener("click", async (event) => {
  const btn = event.currentTarget;
  btn.disabled = true;
  try {
    await loader.retryFailed();
    refreshServerLog();
  } catch (err) {
    appendEvent({ type: "local-error", time: new Date().toISOString(), message: `重试失败：${err.message}` });
  } finally {
    btn.disabled = false;
  }
});

moduleTbody.addEventListener("click", async (event) => {
  const btn = event.target.closest?.("button[data-retry]");
  if (!btn) return;
  const id = btn.dataset.retry;
  btn.disabled = true;
  try {
    await loader.retryModule(id);
    refreshServerLog();
  } catch (err) {
    appendEvent({ type: "local-error", time: new Date().toISOString(), message: `${id} 重试失败：${err.message}` });
  }
});

$("loadReportsBtn").addEventListener("click", async () => {
  if (!requestedIds.includes("reports")) requestedIds.push("reports");
  await runSwitch();
});

$("faultEditorBtn").addEventListener("click", async () => {
  await postControl({ faults: [{ resource: "zh-CN/editor", failTimes: 1 }] });
  langSelect.value = "zh-CN";
  currentLang = "zh-CN";
  await runSwitch({ fresh: true });
});

$("faultPanelBtn").addEventListener("click", async () => {
  await postControl({ faults: [{ resource: "zh-CN/panel", missing: true }] });
  langSelect.value = "zh-CN";
  currentLang = "zh-CN";
  await runSwitch({ fresh: true });
});

$("mockResetBtn").addEventListener("click", async () => {
  await postReset();
  try {
    await loader.retryFailed();
  } catch {
    // no active run yet
  }
  refreshServerLog();
});

$("refreshServerLogBtn").addEventListener("click", refreshServerLog);

$("addUnmergedBtn").addEventListener("click", async () => {
  const count = loader.unmerged.for(currentLang, "editor").length + 1;
  const edit = loader.unmerged.add(
    currentLang, "editor", "editor.save", `较新未合并译文 #${count}（本地修订）`, "user-draft",
  );
  appendEvent({
    type: "local-unmerged", time: new Date().toISOString(),
    message: `已写入较新未合并内容 ${currentLang}/editor/editor.save @rev${edit.revision}，并按修订号保护合并`,
  });
  await runSwitch();
});

$("discardUnmergedBtn").addEventListener("click", async () => {
  loader.unmerged.clear();
  appendEvent({ type: "local-unmerged", time: new Date().toISOString(), message: "已显式丢弃全部本地未合并内容" });
  await runSwitch();
});

$("clearDraftBtn").addEventListener("click", () => {
  draft.clear();
  updateDraftCount("");
});

$("saveBtn").addEventListener("click", () => {
  appendEvent({
    type: "local-action", time: new Date().toISOString(),
    message: "点击演示“保存”：仅触发反馈，页面草稿与语言包快照均不受影响",
  });
});

async function boot() {
  try {
    const manifest = await loader.loadManifest();
    for (const lang of manifest.languages || []) {
      const option = document.createElement("option");
      option.value = lang.code;
      option.textContent = lang.nativeLabel || lang.label;
      langSelect.appendChild(option);
    }
    const defaultLang = manifest.defaultLang &&
      (manifest.languages || []).some((l) => l.code === manifest.defaultLang)
      ? manifest.defaultLang
      : "zh-CN";
    langSelect.value = defaultLang;
    currentLang = defaultLang;
    versionSelect.value = manifest.version;
    if (versionSelect.value !== manifest.version) {
      const option = document.createElement("option");
      option.value = manifest.version;
      option.textContent = manifest.version;
      versionSelect.appendChild(option);
      versionSelect.value = manifest.version;
    }
    updateDraftCount();
    await runSwitch();
  } catch (err) {
    appendEvent({ type: "local-error", time: new Date().toISOString(), message: `初始化失败：${err.message}（请先启动 Go mock server：go run .）` });
    commitInfo.textContent = "server unreachable";
  }
}

boot();

if (typeof window !== "undefined") {
  window.langpackWorkbench = { loader, runSwitch, refreshServerLog };
}

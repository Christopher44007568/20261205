import { ApiError, createInstance, updateSample } from "./api.js";
import { buildFixtureDocument } from "./render.js";
import { measureLocales, reportTotals } from "./runner.js";
import { WorkbenchSession } from "./session.js";
import { renderApp } from "./ui.js";

const root = document.querySelector("#app");
const session = new WorkbenchSession();
let renderQueued = false;

const ui = {
  state: "loading",
  notice: "",
  noticeKind: "",
  runId: null,
  lastRunId: null,
  samples: [],
  locales: [],
  strings: {},
  selectedSample: null,
  activeLocale: "zh-CN",
  viewport: session.viewport,
  results: session.results,
  busy: false,
  busyLocales: new Set(),
  totals: emptyTotals(),
  editorValue: "",
  editorDirty: false,
  editorOpen: false,
  lastInvalidation: null,
  session,
};

root.addEventListener("click", (event) => {
  const control = event.target.closest("[data-ui]");
  if (!control) return;
  const action = control.dataset.ui;
  if (action === "select-locale") {
    ui.activeLocale = control.dataset.locale;
    render();
  } else if (action === "run-locale") {
    event.stopPropagation();
    ui.activeLocale = control.dataset.locale;
    runLocales([control.dataset.locale]);
  } else if (action === "run-all") {
    runLocales(ui.locales.map((locale) => locale.id));
  } else if (action === "close") {
    closeModule();
  } else if (action === "reenter" || action === "retry") {
    enterModule();
  } else if (action === "apply-sample") {
    applySampleEdit();
  }
});

root.addEventListener("change", (event) => {
  const control = event.target.closest("[data-ui]");
  if (!control) return;
  if (control.dataset.ui === "sample") {
    switchSample(control.value);
  } else if (control.dataset.ui === "width") {
    changeViewport({ width: Number(control.value) });
  } else if (control.dataset.ui === "font-scale") {
    changeViewport({ fontScale: Number(control.value) });
  }
});

root.addEventListener("input", (event) => {
  if (event.target.id !== "sample-editor") return;
  ui.editorValue = event.target.value;
  const changed = ui.editorValue !== ui.selectedSample?.html;
  if (changed !== ui.editorDirty) {
    ui.editorDirty = changed;
    const button = root.querySelector('[data-ui="apply-sample"]');
    const dirty = root.querySelector(".dirty-state");
    if (button) button.disabled = !ui.editorDirty || ui.busy;
    if (dirty) dirty.textContent = ui.editorDirty ? "有未应用修改" : "当前内容已保存";
  }
});

root.addEventListener("toggle", (event) => {
  if (event.target.classList?.contains("editor-panel")) {
    ui.editorOpen = event.target.open;
  }
}, true);

root.addEventListener("keydown", (event) => {
  const card = event.target.closest?.(".locale-card");
  if (card && (event.key === "Enter" || event.key === " ")) {
    event.preventDefault();
    ui.activeLocale = card.dataset.locale;
    render();
  }
});

enterModule();

async function enterModule() {
  session.open();
  ui.runId = session.runId;
  ui.state = "loading";
  ui.notice = "正在创建独立的服务实例…";
  renderNow();
  try {
    const envelope = await createInstance();
    hydrateCatalog(envelope.instance);
    session.selectSample(envelope.instance.sample);
    syncSessionView();
    ui.editorValue = envelope.instance.sample.html;
    ui.editorDirty = false;
    ui.activeLocale = preferredLocale();
    ui.state = "open";
    ui.notice = "已取得新的运行身份；切换样例或修改内容会清空旧证据。";
    ui.noticeKind = "info";
    render();
  } catch (error) {
    ui.state = "error";
    ui.notice = messageOf(error);
    render();
  }
}

function hydrateCatalog(instance) {
  ui.samples = instance.samples;
  ui.locales = instance.locales;
  ui.strings = instance.strings;
  ui.selectedSample = instance.sample;
  ui.runId = session.runId;
}

async function switchSample(sampleId) {
  if (ui.busy || !sampleId || sampleId === ui.selectedSample?.id) return;
  ui.busy = true;
  render();
  try {
    const envelope = await createInstance(sampleId);
    const instance = envelope.instance;
    hydrateCatalog(instance);
    session.selectSample(instance.sample);
    syncSessionView();
    ui.editorValue = instance.sample.html;
    ui.editorDirty = false;
    ui.notice = `已切换到 ${instance.sample.name}，旧测量结果已清理。`;
    ui.noticeKind = "info";
  } catch (error) {
    setError(error);
  } finally {
    ui.busy = false;
    render();
  }
}

function changeViewport(patch) {
  if (ui.busy) return;
  const changed = session.configureViewport({ ...session.viewport, ...patch });
  syncSessionView();
  if (changed) {
    ui.notice = "视口或字体缩放已变化，旧测量证据已清空。";
    ui.noticeKind = "info";
  }
  render();
}

async function applySampleEdit() {
  if (!ui.editorDirty || ui.busy || !ui.selectedSample) return;
  const sample = ui.selectedSample;
  ui.busy = true;
  render();
  try {
    const payload = await updateSample(sample.id, ui.editorValue, sample.revision);
    const updated = payload.sample;
    ui.selectedSample = updated;
    ui.samples = ui.samples.map((item) => item.id === updated.id ? updated : item);
    const cleared = session.markSampleEdited(updated);
    syncSessionView();
    ui.editorDirty = false;
    ui.notice = `样例内容已更新为 r${updated.revision}，${cleared} 条旧测量证据已失效。`;
    ui.noticeKind = "warn";
  } catch (error) {
    setError(error);
  } finally {
    ui.busy = false;
    render();
  }
}

async function runLocales(localeIds) {
  if (ui.busy || !ui.selectedSample || session.state !== "open") return;
  const targetLocales = ui.locales.filter((locale) => localeIds.includes(locale.id));
  if (!targetLocales.length) return;
  const context = captureContext();
  const single = targetLocales.length === 1;
  ui.busy = true;
  ui.busyLocales = new Set(targetLocales.map((locale) => locale.id));
  ui.notice = single
    ? `只复测 ${targetLocales[0].label}，其他语言结果保持不变。`
    : `正在并发请求独立实例并测量 ${targetLocales.length} 种语言…`;
  ui.noticeKind = "info";
  render();

  const { successes, failures } = await measureLocales({
    sampleId: context.sampleId,
    locales: targetLocales,
    viewport: { ...session.viewport },
    runId: context.runId,
    onProgress(progress) {
      ui.notice = `已完成 ${progress.completed}/${progress.total} · ${progress.locale}`;
      updateNoticeOnly();
    },
  });

  ui.busy = false;
  ui.busyLocales = new Set();
  if (!sameContext(context)) {
    ui.notice = "执行期间样例或模块身份已变化，本轮返回结果已丢弃。";
    ui.noticeKind = "warn";
    render();
    return;
  }

  const mismatched = successes.find(({ result }) =>
    result.sampleRevision !== session.sampleRevision ||
    result.sampleHash !== session.sampleHash
  );
  if (mismatched) {
    const cleared = session.invalidate("sample-edited");
    syncSessionView();
    ui.notice = `服务端样例版本在测量期间发生变化，${cleared} 条旧证据已失效，请刷新样例后重测。`;
    ui.noticeKind = "warn";
    render();
    return;
  }

  for (const { locale, result } of successes) {
    session.putResult(locale.id, result);
  }
  syncSessionView();
  if (failures.length) {
    ui.notice = `${successes.length} 个语言已更新；${failures.length} 个失败：${failures.map((item) => item.message).join("；")}`;
    ui.noticeKind = "error";
  } else {
    const refreshed = successes.map((item) => item.locale.label).join("、");
    ui.notice = `${refreshed} 测量完成；${single ? "其他语言结果未改变。" : "全部结果均绑定独立服务实例。"}`;
    ui.noticeKind = "success";
  }
  render();
}

function closeModule() {
  const closedRun = session.close();
  ui.lastRunId = closedRun;
  ui.runId = null;
  ui.state = "closed";
  ui.busy = false;
  ui.busyLocales = new Set();
  syncSessionView();
  renderNow();
}

function captureContext() {
  return {
    runId: session.runId,
    sampleId: session.sampleId,
    sampleRevision: session.sampleRevision,
    sampleHash: session.sampleHash,
    viewport: { ...session.viewport },
  };
}

function sameContext(context) {
  return session.state === "open" &&
    session.runId === context.runId &&
    session.sampleId === context.sampleId &&
    session.sampleRevision === context.sampleRevision &&
    session.sampleHash === context.sampleHash &&
    session.viewport.width === context.viewport.width &&
    session.viewport.height === context.viewport.height &&
    session.viewport.fontScale === context.viewport.fontScale;
}

function syncSessionView() {
  ui.runId = session.runId;
  ui.viewport = session.viewport;
  ui.results = session.results;
  ui.lastInvalidation = session.lastInvalidation;
  ui.totals = reportTotals(session.results.values());
}

function preferredLocale() {
  return ui.locales.find((locale) => locale.id === "de")?.id || ui.locales[0]?.id || "zh-CN";
}

function setError(error) {
  ui.notice = messageOf(error);
  ui.noticeKind = "error";
  if (error instanceof ApiError && error.status >= 500) {
    ui.state = "error";
  }
}

function messageOf(error) {
  return error instanceof Error ? error.message : String(error);
}

function emptyTotals() {
  return { truncation: 0, actionOverlap: 0, unclickable: 0, explainedScroll: 0, warnings: 0 };
}

function updateNoticeOnly() {
  const notice = root.querySelector("#notice");
  if (notice) {
    notice.textContent = ui.notice;
    notice.className = `notice ${ui.noticeKind || ""}`;
  }
}

function render() {
  if (renderQueued) return;
  renderQueued = true;
  queueMicrotask(() => {
    renderQueued = false;
    renderNow();
  });
}

function renderNow() {
  root.innerHTML = renderApp({
    ...ui,
    results: session.results,
    runId: session.runId,
    viewport: session.viewport,
    session,
  });
  setPreviewDocument();
}

function setPreviewDocument() {
  const frame = root.querySelector("#preview-frame");
  if (!frame || !ui.selectedSample) return;
  const currentResult = session.results.get(ui.activeLocale);
  if (currentResult?.fixtureDocument) {
    frame.srcdoc = currentResult.fixtureDocument;
    return;
  }
  frame.srcdoc = buildFixtureDocument({
    sample: ui.selectedSample,
    localeStrings: ui.strings[ui.activeLocale] || {},
    locale: ui.activeLocale,
    fontScale: session.viewport.fontScale,
    height: session.viewport.height,
  });
}

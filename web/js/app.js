import { ApiError, getBootstrap, search, runMerge, triggerStubError } from "./api.js";
import { createStore, draftKey } from "./state.js";
import {
  factorSpecs,
  hideEmptyState,
  hideError,
  renderEmptyState,
  renderExamples,
  renderFactorToggles,
  renderInspector,
  renderLocaleSelect,
  renderMergeLog,
  renderPriorityRail,
  renderResults,
  renderSearchMeta,
  setApiStatus,
  setCompareBadge,
  setLoading,
  setMergeState,
  showInspectorEmpty,
  showToast,
  updateEditor,
  updateError,
  updateSaveStatus,
} from "./view.js";

const refs = {
  form: document.querySelector("#search-form"),
  queryInput: document.querySelector("#query-input"),
  clearQuery: document.querySelector("#clear-query"),
  localeSelect: document.querySelector("#locale-select"),
  examples: document.querySelector("#examples"),
  saveStatus: document.querySelector("#save-status"),
  apiStatus: document.querySelector("#api-status"),
  apiDot: document.querySelector("#api-dot"),
  revisionBadge: document.querySelector("#revision-badge"),
  versionLabel: document.querySelector("#version-label"),
  factorToggles: document.querySelector("#factor-toggles"),
  resetFilters: document.querySelector("#reset-filters"),
  resultCount: document.querySelector("#result-count"),
  compareBadge: document.querySelector("#compare-badge"),
  searchMeta: document.querySelector("#search-meta"),
  resultsList: document.querySelector("#results-list"),
  emptyState: document.querySelector("#empty-state"),
  loadingState: document.querySelector("#loading-state"),
  errorBanner: document.querySelector("#error-banner"),
  retryBtn: document.querySelector("#retry-btn"),
  dismissError: document.querySelector("#dismiss-error"),
  stubErrorBtn: document.querySelector("#stub-error-btn"),
  inspectorTitle: document.querySelector("#inspector-title"),
  inspectorBadges: document.querySelector("#inspector-badge-row"),
  priorityRail: document.querySelector("#priority-rail"),
  inspectorEmpty: document.querySelector("#inspector-empty"),
  inspectorContent: document.querySelector("#inspector-content"),
  matchedValue: document.querySelector("#matched-value"),
  factorSummary: document.querySelector("#factor-summary"),
  normalizationTrace: document.querySelector("#normalization-trace"),
  factorDetailList: document.querySelector("#factor-detail-list"),
  explanationSaved: document.querySelector("#explanation-saved"),
  explanationEditor: document.querySelector("#explanation-editor"),
  draftStatus: document.querySelector("#draft-status"),
  clearDraft: document.querySelector("#clear-draft"),
  mergeState: document.querySelector("#merge-state"),
  mergeObjectBtn: document.querySelector("#merge-object-btn"),
  mergeConditionBtn: document.querySelector("#merge-condition-btn"),
  mergeLog: document.querySelector("#merge-log"),
  footerState: document.querySelector("#footer-state"),
  toast: document.querySelector("#toast"),
  ariaLive: document.querySelector("#aria-live"),
};

const store = createStore(window.localStorage);
let bootstrapData = null;
let currentResponse = null;
let specs = factorSpecs([]);
let searchController = null;
let searchSequence = 0;
let queryTimer = 0;
let saveTimer = 0;
let mergeBusy = false;

function state() {
  return store.snapshot();
}

function selectedResult() {
  if (!currentResponse || !state().selectedId) {
    return null;
  }
  return currentResponse.results.find((result) => result.id === state().selectedId) || null;
}

function announce(message) {
  refs.ariaLive.textContent = "";
  window.requestAnimationFrame(() => {
    refs.ariaLive.textContent = message;
  });
}

function markSaved() {
  window.clearTimeout(saveTimer);
  updateSaveStatus(refs.saveStatus, "已保存", false);
  saveTimer = window.setTimeout(() => {
    updateSaveStatus(refs.saveStatus, "已保存", false);
  }, 900);
}

async function boot() {
  bindEvents();
  store.subscribe(() => {
    markSaved();
    refs.footerState.textContent = "状态已保存于此浏览器";
  });
  renderInitialState();
  try {
    bootstrapData = await getBootstrap();
    specs = factorSpecs(bootstrapData.factors);
    refs.versionLabel.textContent = `v${bootstrapData.version || "1.3"}`;
    renderLocaleSelect(refs.localeSelect, bootstrapData.locales, state().locale);
    if (!refs.localeSelect.value) {
      store.setLocale(bootstrapData.defaultLocale || "fr-FR");
      renderLocaleSelect(refs.localeSelect, bootstrapData.locales, state().locale);
    }
    renderExamples(refs.examples, bootstrapData.examples, chooseExample);
    renderFactorToggles(refs.factorToggles, specs, state().filters, null, toggleFactor);
    renderPriorityRail(refs.priorityRail, specs, null, state().focusFactor, focusFactor);
    setApiStatus(refs.apiStatus, refs.apiDot, refs.revisionBadge, "在线", bootstrapData.recordsRevision);
    refs.queryInput.value = state().query;
    updateClearButton();
    await performSearch({ reason: "initial" });
  } catch (error) {
    showRequestError(error);
    setLoading(refs.loadingState, false);
    renderInitialState();
  }
}

function renderInitialState() {
  const saved = state();
  refs.queryInput.value = saved.query;
  updateClearButton();
  renderLocaleSelect(refs.localeSelect, bootstrapData?.locales, saved.locale);
  renderFactorToggles(refs.factorToggles, specs, saved.filters, null, toggleFactor);
  renderPriorityRail(refs.priorityRail, specs, null, saved.focusFactor, focusFactor);
  renderMergeLog(refs.mergeLog, saved.mergeLog);
  showInspectorEmpty(refs.inspectorEmpty, refs.inspectorContent);
}

function bindEvents() {
  refs.form.addEventListener("submit", (event) => {
    event.preventDefault();
    window.clearTimeout(queryTimer);
    performSearch({ reason: "submit" });
  });
  refs.queryInput.addEventListener("input", () => {
    store.setQuery(refs.queryInput.value);
    updateClearButton();
    window.clearTimeout(queryTimer);
    queryTimer = window.setTimeout(() => performSearch({ reason: "typing" }), 260);
  });
  refs.clearQuery.addEventListener("click", () => {
    refs.queryInput.value = "";
    store.setQuery("");
    updateClearButton();
    refs.queryInput.focus();
    window.clearTimeout(queryTimer);
    performSearch({ reason: "clear" });
  });
  refs.localeSelect.addEventListener("change", () => {
    store.setLocale(refs.localeSelect.value);
    performSearch({ reason: "locale" });
  });
  refs.resetFilters.addEventListener("click", () => {
    const before = currentResponse?.total ?? 0;
    store.resetFilters();
    renderFactorToggles(refs.factorToggles, specs, state().filters, currentResponse?.factorImpact, toggleFactor);
    performSearch({ reason: "filters-reset", beforeTotal: before });
  });
  refs.retryBtn.addEventListener("click", () => {
    hideError(refs.errorBanner);
    performSearch({ reason: "retry" });
  });
  refs.dismissError.addEventListener("click", () => hideError(refs.errorBanner));
  refs.stubErrorBtn.addEventListener("click", () => performSearch({ reason: "stub", simulateError: true }));
  refs.explanationEditor.addEventListener("input", handleEditorInput);
  refs.clearDraft.addEventListener("click", handleClearDraft);
  refs.mergeObjectBtn.addEventListener("click", () => runBackgroundMerge("object"));
  refs.mergeConditionBtn.addEventListener("click", () => runBackgroundMerge("condition"));
  document.addEventListener("keydown", handleKeyboardShortcut);
}

function updateClearButton() {
  refs.clearQuery.hidden = !refs.queryInput.value;
}

function chooseExample(example) {
  refs.queryInput.value = example.query;
  refs.localeSelect.value = example.locale;
  store.setQuery(example.query);
  store.setLocale(example.locale);
  updateClearButton();
  hideError(refs.errorBanner);
  performSearch({ reason: "example" });
}

function toggleFactor(key, enabled) {
  const before = currentResponse?.total ?? 0;
  store.setFilter(key, enabled);
  renderFactorToggles(refs.factorToggles, specs, state().filters, currentResponse?.factorImpact, toggleFactor);
  performSearch({ reason: "factor", factorKey: key, factorEnabled: enabled, beforeTotal: before });
}

function focusFactor(key) {
  store.focusFactor(key);
  renderInspectorPanel();
  renderPriorityRail(refs.priorityRail, specs, selectedResult(), state().focusFactor, focusFactor);
  announce(`解释焦点：${factorLabel(key)}`);
}

function factorLabel(key) {
  return specs.find((spec) => spec.key === key)?.label || key;
}

function handleKeyboardShortcut(event) {
  if (event.key !== "/" || event.metaKey || event.ctrlKey || event.altKey) {
    return;
  }
  const target = event.target;
  if (target instanceof HTMLInputElement || target instanceof HTMLTextAreaElement || target instanceof HTMLSelectElement) {
    return;
  }
  event.preventDefault();
  refs.queryInput.focus();
}

async function performSearch({
  reason = "manual",
  simulateError = false,
  beforeTotal = null,
  factorKey = null,
  factorEnabled = null,
} = {}) {
  const snapshot = state();
  const payload = {
    query: snapshot.query,
    locale: snapshot.locale,
    filters: { ...snapshot.filters },
  };
  searchController?.abort();
  const controller = new AbortController();
  searchController = controller;
  const sequence = ++searchSequence;
  setLoading(refs.loadingState, true);
  updateSaveStatus(refs.saveStatus, "检索中…", true);
  if (!simulateError) {
    hideError(refs.errorBanner);
  }
  try {
    const data = simulateError
      ? await triggerStubError(payload, { signal: controller.signal })
      : await search(payload, { signal: controller.signal });
    if (sequence !== searchSequence) {
      return false;
    }
    applySearchData(data);
    if (reason === "factor" && factorKey) {
      refs.factorToggles.querySelector(`[data-factor="${factorKey}"]`)?.focus({ preventScroll: true });
    }
    if (reason === "factor") {
      showFactorComparison(data, beforeTotal, factorKey, factorEnabled);
    } else if (reason === "filters-reset") {
      const label = beforeTotal !== null ? `${beforeTotal} → ${data.total}` : `${data.total} 条`;
      setCompareBadge(refs.compareBadge, `全部因素开启 ${label}`);
    } else if (!["stub", "merge"].includes(reason)) {
      setCompareBadge(refs.compareBadge, "");
    }
    setApiStatus(refs.apiStatus, refs.apiDot, refs.revisionBadge, "在线", data.recordsRevision);
    hideError(refs.errorBanner);
    updateSaveStatus(refs.saveStatus, "已保存", false);
    announce(`搜索完成，共 ${data.total} 条命中，当前排序已稳定。`);
    return true;
  } catch (error) {
    if (sequence !== searchSequence || (error?.name === "AbortError" && controller.signal.aborted)) {
      return false;
    }
    if (error?.name === "AbortError") {
      return false;
    }
    showRequestError(error);
    return false;
  } finally {
    if (sequence === searchSequence) {
      setLoading(refs.loadingState, false);
    }
  }
}

function applySearchData(data) {
  currentResponse = data;
  refs.resultCount.textContent = String(data.total);
  renderSearchMeta(refs.searchMeta, data, state());
  renderFactorToggles(refs.factorToggles, specs, state().filters, data.factorImpact, toggleFactor);

  const previousSelection = state().selectedId;
  const hasPrevious = Boolean(
    previousSelection && data.results.some((result) => result.id === previousSelection),
  );
  let nextSelection = hasPrevious ? previousSelection : (data.results[0]?.id || null);
  if (nextSelection !== previousSelection) {
    store.select(nextSelection);
  }
  renderResults(refs.resultsList, data.results, nextSelection, specs, selectResult);
  if (data.total === 0) {
    const disabled = Object.entries(state().filters)
      .filter(([, enabled]) => !enabled)
      .map(([key]) => factorLabel(key));
    renderEmptyState(
      refs.emptyState,
      "没有找到命中",
      disabled.length
        ? `被关闭的因素：${disabled.join("、")}。可重新开启或换一个查询。`
        : "换一个词，或尝试快速示例中的重音、词序、前缀与别名场景。",
    );
  } else {
    hideEmptyState(refs.emptyState);
  }
  renderInspectorPanel();
}

function showFactorComparison(data, beforeTotal, key, enabled) {
  if (!key || beforeTotal === null) {
    return;
  }
  const label = factorLabel(key);
  const direction = enabled ? "开启" : "关闭";
  const change = `${beforeTotal} → ${data.total}`;
  setCompareBadge(refs.compareBadge, `${label}${direction} ${change}`);
  if (data.total < beforeTotal) {
    showToast(refs.toast, `${label}${direction}：命中 ${change}，排序仍由稳定 ID 兜底。`, "warn");
  } else if (data.total > beforeTotal) {
    showToast(refs.toast, `${label}${direction}：命中 ${change}。`);
  } else {
    showToast(refs.toast, `${label}${direction}：命中数不变，命中解释已按优先级重算。`);
  }
  announce(`${label}${direction}，命中从 ${beforeTotal} 变为 ${data.total}。`);
}

function selectResult(recordId) {
  store.select(recordId);
  if (currentResponse) {
    renderResults(refs.resultsList, currentResponse.results, recordId, specs, selectResult);
  }
  renderInspectorPanel();
  renderPriorityRail(refs.priorityRail, specs, selectedResult(), state().focusFactor, focusFactor);
  const selected = selectedResult();
  if (selected) {
    announce(`当前解释：${selected.title}`);
  }
  [...refs.resultsList.querySelectorAll("[data-id]")]
    .find((card) => card.dataset.id === recordId)
    ?.focus({ preventScroll: true });
}

function renderInspectorPanel() {
  const snapshot = state();
  const selected = selectedResult();
  renderPriorityRail(refs.priorityRail, specs, selected, snapshot.focusFactor, focusFactor);
  if (!selected) {
    refs.inspectorTitle.textContent = "选择一个命中";
    refs.inspectorBadges.replaceChildren();
    showInspectorEmpty(refs.inspectorEmpty, refs.inspectorContent);
    refs.mergeObjectBtn.disabled = true;
    refs.mergeConditionBtn.disabled = true;
    updateEditor(refs.explanationEditor, refs.draftStatus, refs.clearDraft, "", "");
    if (!mergeBusy) {
      setMergeState(refs.mergeState, "待命", false);
    }
    renderMergeLog(refs.mergeLog, snapshot.mergeLog);
    return;
  }

  refs.inspectorEmpty.hidden = true;
  refs.inspectorContent.hidden = false;
  renderInspector({
    title: refs.inspectorTitle,
    badgeRow: refs.inspectorBadges,
    matchedValue: refs.matchedValue,
    factorSummary: refs.factorSummary,
    trace: refs.normalizationTrace,
    detailList: refs.factorDetailList,
    selected,
    state: snapshot,
    specs,
    focusFactor: snapshot.focusFactor,
    onFocusFactor: focusFactor,
  });
  const key = draftKey(selected.id, snapshot.locale);
  const draft = store.getDraft(selected.id, snapshot.locale);
  updateEditor(refs.explanationEditor, refs.draftStatus, refs.clearDraft, draft, key);
  refs.explanationSaved.textContent = draft.trim() ? "草稿已保存" : "已同步";
  refs.mergeObjectBtn.disabled = mergeBusy;
  refs.mergeConditionBtn.disabled = mergeBusy;
  if (!mergeBusy) {
    const last = snapshot.lastMerge;
    if (!last) {
      setMergeState(refs.mergeState, "待命", false);
    } else {
      setMergeState(refs.mergeState, last.preservedDraft ? "已接收 · 编辑保留" : "已接收", last.preservedDraft);
    }
  }
  renderMergeLog(refs.mergeLog, snapshot.mergeLog);
}

function handleEditorInput() {
  const selected = selectedResult();
  if (!selected) {
    return;
  }
  const snapshot = state();
  const value = refs.explanationEditor.value;
  store.setDraft(selected.id, snapshot.locale, value);
  refs.explanationSaved.textContent = "草稿已保存";
  updateEditor(
    refs.explanationEditor,
    refs.draftStatus,
    refs.clearDraft,
    value,
    draftKey(selected.id, snapshot.locale),
  );
}

function handleClearDraft() {
  const selected = selectedResult();
  if (!selected) {
    return;
  }
  const snapshot = state();
  refs.explanationEditor.value = "";
  store.clearDraft(selected.id, snapshot.locale);
  refs.explanationSaved.textContent = "已同步";
  updateEditor(
    refs.explanationEditor,
    refs.draftStatus,
    refs.clearDraft,
    "",
    draftKey(selected.id, snapshot.locale),
  );
  showToast(refs.toast, "备注草稿已清空，对象原文未改动。");
}

function showRequestError(error) {
  const apiError = error instanceof ApiError
    ? error
    : new ApiError(String(error?.message || error));
  updateError(refs.errorBanner, apiError);
  updateSaveStatus(refs.saveStatus, "已保留当前结果", false);
  if (apiError.code === "network_error" || apiError.code === "local_timeout") {
    setApiStatus(refs.apiStatus, refs.apiDot, refs.revisionBadge, "离线");
  }
  showToast(refs.toast, "请求失败，现有查询、过滤与编辑草稿均未丢失。", "error", 3600);
  announce(`请求失败：${apiError.message}。可点击本地重试。`);
}

async function runBackgroundMerge(kind) {
  const selected = selectedResult();
  const snapshot = state();
  if (!selected || mergeBusy) {
    return;
  }
  mergeBusy = true;
  refs.mergeObjectBtn.disabled = true;
  refs.mergeConditionBtn.disabled = true;
  setMergeState(refs.mergeState, "合并中…", false);
  const draftBefore = store.getDraft(selected.id, snapshot.locale);
  const editorKeyBefore = draftKey(selected.id, snapshot.locale);
  const editorWasFocused = document.activeElement === refs.explanationEditor
    && refs.explanationEditor.dataset.recordKey === editorKeyBefore;
  try {
    const merge = await runMerge(selected.id, snapshot.locale, kind);
    const result = store.applyMerge(merge);
    renderMergeLog(refs.mergeLog, state().mergeLog);
    const searchOK = await performSearch({ reason: "merge" });
    const preserved = Boolean(draftBefore.trim());
    if (preserved) {
      setMergeState(refs.mergeState, "已接收 · 编辑保留", true);
      showToast(
        refs.toast,
        `${kind === "condition" ? "条件" : "对象"}合并已接收；当前解释草稿与光标位置未被覆盖。`,
        "info",
        3600,
      );
    } else {
      setMergeState(refs.mergeState, "已接收", false);
      showToast(refs.toast, `${kind === "condition" ? "条件" : "对象"}合并已接收，对象稳定 ID 未变。`);
    }
    if (searchOK && editorWasFocused) {
      refs.explanationEditor.focus({ preventScroll: true });
    }
    announce(preserved
      ? "后台合并已接收，正在编辑的解释内容已保留。"
      : "后台合并已接收，当前对象稳定标识未变。");
  } catch (error) {
    const apiError = error instanceof ApiError ? error : new ApiError(String(error?.message || error));
    setMergeState(refs.mergeState, "合并失败", false);
    updateError(refs.errorBanner, apiError);
    showToast(refs.toast, "后台合并失败；编辑草稿没有被清除。", "error", 3600);
  } finally {
    mergeBusy = false;
    refs.mergeObjectBtn.disabled = !selectedResult();
    refs.mergeConditionBtn.disabled = !selectedResult();
  }
}

boot();

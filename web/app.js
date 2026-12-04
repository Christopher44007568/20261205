"use strict";

const state = {
  fixtures: [],
  fixture: null,
  session: null,
  report: null,
  baseRevision: 0,
  inflight: null,
  debounceTimer: null,
  ended: false,
};

const $ = (id) => document.getElementById(id);

const els = {
  fixtureSelect: $("fixtureSelect"),
  versionSelect: $("versionSelect"),
  newSessionBtn: $("newSessionBtn"),
  endSessionBtn: $("endSessionBtn"),
  exportBtn: $("exportBtn"),
  sourceInput: $("sourceInput"),
  translationInput: $("translationInput"),
  sourceTokens: $("sourceTokens"),
  translationTokens: $("translationTokens"),
  sourceMeta: $("sourceMeta"),
  translationMeta: $("translationMeta"),
  totalCount: $("totalCount"),
  countVariable: $("countVariable"),
  countTag: $("countTag"),
  countPunct: $("countPunct"),
  statusPanel: $("statusPanel"),
  revisionLabel: $("revisionLabel"),
  requestState: $("requestState"),
  errorBanner: $("errorBanner"),
  issueList: $("issueList"),
  orderList: $("orderList"),
};

async function api(path, options = {}) {
  const config = {
    method: options.method || "GET",
    headers: { "Content-Type": "application/json" },
  };
  if (options.body !== undefined) {
    config.body = JSON.stringify(options.body);
  }
  if (options.signal) {
    config.signal = options.signal;
  }
  const response = await fetch(path, config);
  if (response.status === 204) {
    return null;
  }
  const isJson = (response.headers.get("content-type") || "").includes("application/json");
  const payload = isJson ? await response.json().catch(() => null) : null;
  if (!response.ok) {
    const message = payload && payload.error ? payload.error : `请求失败（HTTP ${response.status}）`;
    const error = new Error(message);
    error.status = response.status;
    error.code = payload && payload.code ? payload.code : "unknown";
    error.sessionEnded = !!(payload && payload.sessionEnded);
    throw error;
  }
  if (!isJson || payload === null) {
    const error = new Error("服务端返回了空响应");
    error.code = "empty_payload";
    throw error;
  }
  return payload;
}

function setRequestState(text, kind) {
  els.requestState.textContent = text || "";
  els.requestState.className = kind ? `request-state ${kind}` : "request-state";
}

function showError(message) {
  if (!message) {
    els.errorBanner.classList.add("hidden");
    els.errorBanner.textContent = "";
    return;
  }
  els.errorBanner.textContent = message;
  els.errorBanner.classList.remove("hidden");
}

function cancelInflight() {
  if (state.inflight) {
    state.inflight.abort();
    state.inflight = null;
  }
}

async function loadFixtures() {
  const payload = await api("/api/fixtures");
  state.fixtures = payload.fixtures;
  els.fixtureSelect.innerHTML = "";
  for (const fixture of state.fixtures) {
    const option = document.createElement("option");
    option.value = fixture.id;
    option.textContent = fixture.title;
    els.fixtureSelect.appendChild(option);
  }
}

function currentFixture() {
  return state.fixtures.find((item) => item.id === els.fixtureSelect.value) || null;
}

function renderVersionOptions(fixture) {
  els.versionSelect.innerHTML = "";
  for (const version of fixture.versions) {
    const option = document.createElement("option");
    option.value = version.version;
    option.textContent = version.label;
    els.versionSelect.appendChild(option);
  }
}

async function createSession() {
  cancelInflight();
  showError("");
  const fixture = currentFixture();
  if (!fixture) {
    return;
  }
  state.fixture = fixture;
  renderVersionOptions(fixture);
  setRequestState("正在创建会话…", "inflight");
  try {
    const payload = await api("/api/sessions", {
      method: "POST",
      body: { fixtureId: fixture.id, version: els.versionSelect.value },
    });
    applySessionPayload(payload);
    state.ended = false;
    syncButtons();
    setRequestState("会话已创建", "ok");
  } catch (error) {
    showError(error.message);
    setRequestState("创建失败", "error");
  }
}

function applySessionPayload(payload) {
  state.session = payload.session;
  state.report = payload.report || null;
  state.baseRevision = payload.session.revision;
  els.sourceInput.value = payload.session.source;
  els.translationInput.value = payload.session.translation;
  els.revisionLabel.textContent = `会话 ${payload.session.id} · 版本号 ${payload.session.revision}${payload.session.ended ? " · 已结束" : ""}`;
  renderReport();
}

async function switchVersion() {
  if (!state.session || state.ended) {
    return;
  }
  cancelInflight();
  showError("");
  setRequestState("切换源文版本，重新映射占位符…", "inflight");
  try {
    const payload = await api(`/api/sessions/${state.session.id}/version`, {
      method: "POST",
      body: { version: els.versionSelect.value },
    });
    applySessionPayload(payload);
    setRequestState("版本已切换，占位符已重新映射", "ok");
  } catch (error) {
    showError(error.message);
    setRequestState("版本切换失败", "error");
  }
}

function scheduleCheck() {
  if (!state.session || state.ended) {
    return;
  }
  clearTimeout(state.debounceTimer);
  state.debounceTimer = setTimeout(runCheck, 400);
}

async function runCheck() {
  if (!state.session || state.ended) {
    return;
  }
  cancelInflight();
  const controller = new AbortController();
  state.inflight = controller;
  setRequestState("检查中…", "inflight");
  showError("");
  try {
    const payload = await api(`/api/sessions/${state.session.id}/check`, {
      method: "POST",
      signal: controller.signal,
      body: {
        source: els.sourceInput.value,
        translation: els.translationInput.value,
        baseRevision: state.baseRevision,
      },
    });
    applySessionPayload(payload);
    setRequestState("检查完成，计数与预览已同步", "ok");
  } catch (error) {
    if (error.name === "AbortError") {
      return;
    }
    if (error.sessionEnded) {
      state.ended = true;
      syncButtons();
    }
    showError(describeCheckError(error));
    setRequestState("检查失败", "error");
  } finally {
    if (state.inflight === controller) {
      state.inflight = null;
    }
  }
}

function describeCheckError(error) {
  if (error.code === "stale_revision") {
    return "请求已过期：检测到更新的修改，本次结果未写入。请稍后重试。";
  }
  if (error.code === "session_ended") {
    return "会话已结束，不能重新写入状态。";
  }
  if (error.code === "empty_payload") {
    return "服务端返回空数据，请确认异常流程备选数据或稍后重试。";
  }
  return error.message;
}

function renderReport() {
  const report = state.report;
  if (!report) {
    return;
  }
  const counts = report.counts || {};
  els.totalCount.textContent = String(report.total);
  const totalBox = els.totalCount.parentElement;
  totalBox.classList.toggle("clean", report.total === 0);
  totalBox.classList.toggle("dirty", report.total > 0);
  els.countVariable.textContent = `变量 ${counts.variable || 0}`;
  els.countTag.textContent = `标签 ${counts.tag || 0}`;
  els.countPunct.textContent = `标点 ${counts.punct || 0}`;

  renderTokenMap(els.sourceTokens, report.sourceTokens);
  renderTokenMap(els.translationTokens, report.translationTokens);
  els.sourceMeta.textContent = `${report.sourceTokens.length} 个占位符`;
  els.translationMeta.textContent = `${report.translationTokens.length} 个占位符`;

  renderIssues(report.issues || []);
  renderOrderChanges(report.orderChanges || []);
}

function renderTokenMap(container, tokens) {
  container.innerHTML = "";
  if (tokens.length === 0) {
    const hint = document.createElement("span");
    hint.className = "empty-hint";
    hint.textContent = "未识别到占位符";
    container.appendChild(hint);
    return;
  }
  for (const token of tokens) {
    const badge = document.createElement("span");
    badge.className = `token-badge token-${token.kind}`;
    const id = document.createElement("span");
    id.className = "token-id";
    id.textContent = token.id;
    const raw = document.createElement("span");
    raw.textContent = token.raw;
    badge.append(id, raw);
    badge.title = `${token.kind} · 第 ${token.line} 行第 ${token.column} 列`;
    container.appendChild(badge);
  }
}

const categoryClass = {
  variable: "variable",
  tag: "tag",
  punct: "punct",
};

const categoryLabel = {
  variable: "变量",
  tag: "标签层级",
  punct: "标点占位符",
};

function renderIssues(issues) {
  els.issueList.innerHTML = "";
  if (issues.length === 0) {
    const hint = document.createElement("p");
    hint.className = "empty-hint";
    hint.textContent = "未发现问题，占位符语义一致。";
    els.issueList.appendChild(hint);
    return;
  }
  for (const issue of issues) {
    const card = document.createElement("div");
    card.className = `issue-card ${categoryClass[issue.category] || ""}`;

    const title = document.createElement("div");
    title.className = "issue-title";
    title.textContent = `${categoryLabel[issue.category] || issue.category} · ${issue.code}`;

    const message = document.createElement("div");
    message.className = "issue-message";
    message.textContent = issue.message;

    const loc = document.createElement("div");
    loc.className = "issue-loc";
    let locationText = `${issue.side === "source" ? "源文" : "译文"} · 第 ${issue.line} 行第 ${issue.column} 列`;
    if (issue.refLine) {
      locationText += ` · 关联位置 第 ${issue.refLine} 行第 ${issue.refColumn} 列`;
    }
    loc.textContent = locationText;

    const preview = document.createElement("div");
    preview.className = "issue-preview";
    preview.textContent = issue.preview || "";

    card.append(title, message, loc, preview);
    card.addEventListener("click", () => focusIssue(issue));
    els.issueList.appendChild(card);
  }
}

function focusIssue(issue) {
  const target = issue.side === "source" ? els.sourceInput : els.translationInput;
  target.focus();
  if (typeof issue.start === "number" && typeof issue.end === "number") {
    target.setSelectionRange(issue.start, issue.end);
    const rect = target.getBoundingClientRect();
    target.scrollTop = Math.max(0, target.scrollTop - rect.height / 2);
  }
}

function renderOrderChanges(changes) {
  els.orderList.innerHTML = "";
  if (changes.length === 0) {
    const hint = document.createElement("p");
    hint.className = "empty-hint";
    hint.textContent = "无顺序变化。";
    els.orderList.appendChild(hint);
    return;
  }
  for (const change of changes) {
    const item = document.createElement("div");
    item.className = "order-item";
    item.textContent = change.message;
    els.orderList.appendChild(item);
  }
}

function syncButtons() {
  const active = !!state.session && !state.ended;
  els.endSessionBtn.disabled = !state.session || state.ended;
  els.exportBtn.disabled = !state.session;
  els.sourceInput.readOnly = state.ended;
  els.translationInput.readOnly = state.ended;
  els.versionSelect.disabled = !active;
  if (state.ended && state.session) {
    els.revisionLabel.textContent = `会话 ${state.session.id} · 已结束（状态只读）`;
  }
}

async function endSession() {
  if (!state.session) {
    return;
  }
  cancelInflight();
  try {
    const payload = await api(`/api/sessions/${state.session.id}/end`, { method: "POST" });
    state.session = payload.session;
    state.ended = true;
    showError("");
    setRequestState("会话已结束，后续写请求将被服务端拒绝", "ok");
    els.revisionLabel.textContent = `会话 ${state.session.id} · 已结束（状态只读）`;
    syncButtons();
  } catch (error) {
    showError(error.message);
  }
}

async function exportTranslation() {
  if (!state.session) {
    return;
  }
  // 直接下载服务端保存的译文原文，缺失变量不会被自动补齐。
  const response = await fetch(`/api/sessions/${state.session.id}/export`);
  if (!response.ok) {
    showError(`导出失败（HTTP ${response.status}）`);
    return;
  }
  const blob = await response.blob();
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = "translation.txt";
  document.body.appendChild(link);
  link.click();
  link.remove();
  URL.revokeObjectURL(url);
}

function bindEvents() {
  els.fixtureSelect.addEventListener("change", createSession);
  els.versionSelect.addEventListener("change", switchVersion);
  els.newSessionBtn.addEventListener("click", createSession);
  els.endSessionBtn.addEventListener("click", endSession);
  els.exportBtn.addEventListener("click", exportTranslation);
  els.sourceInput.addEventListener("input", scheduleCheck);
  els.translationInput.addEventListener("input", scheduleCheck);
}

async function init() {
  bindEvents();
  try {
    await loadFixtures();
    await createSession();
  } catch (error) {
    showError(`初始化失败：${error.message}`);
  }
}

init();

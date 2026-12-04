"use strict";

const state = {
  forms: [],
  formId: null,
  analysis: null,
  view: null,
  epoch: null,
  formDef: null,
  callbackResults: [],
};

const $ = (id) => document.getElementById(id);

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const text = await res.text();
  const body = text ? JSON.parse(text) : {};
  return { ok: res.ok, status: res.status, body };
}

function esc(value) {
  return String(value ?? "").replace(/[&<>"']/g, (ch) =>
    ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[ch]));
}

async function loadForms() {
  const { body } = await api("/api/forms");
  state.forms = body.forms || [];
  const select = $("form-select");
  select.innerHTML = state.forms
    .map((f) => `<option value="${esc(f.id)}">${esc(f.title)} (${esc(f.id)})</option>`)
    .join("");
  state.formId = select.value || null;
  select.onchange = () => {
    state.formId = select.value;
    resetView();
  };
}

function resetView() {
  state.analysis = null;
  state.view = null;
  state.epoch = null;
  state.formDef = null;
  $("analysis-status").textContent = "未分析";
  $("analysis-status").className = "badge";
  $("diagnostics").innerHTML = "";
  $("graph-edges").innerHTML = "";
  $("unreachable-static").innerHTML = "";
  $("unreachable-runtime").innerHTML = "";
  $("fields").innerHTML = "";
  $("step-bar").innerHTML = "";
  $("history").innerHTML = "";
}

async function analyze() {
  if (!state.formId) return;
  const { body } = await api(`/api/forms/${encodeURIComponent(state.formId)}/analysis`);
  state.analysis = body.analysis;
  renderAnalysis();
  renderStaticUnreachable();
  renderGraph();
}

function renderAnalysis() {
  const a = state.analysis;
  const badge = $("analysis-status");
  badge.textContent = a.blocking ? "阻断：禁止模拟" : "通过：可以模拟";
  badge.className = "badge " + (a.blocking ? "err" : "ok");
  $("diagnostics").innerHTML = (a.diagnostics || [])
    .map((d) => `<li><span class="tag ${esc(d.level)}">${esc(d.code)}</span>
      <span>${esc(d.message)}</span></li>`)
    .join("") || `<li class="muted">无诊断</li>`;
}

function renderGraph() {
  const edges = state.analysis.dependencyEdges || [];
  $("graph-edges").innerHTML = edges
    .map((e) => `<li><code>${esc(e.from)}</code> →
      <code>${esc(e.to)}</code><span class="muted">[${esc(e.kind)}${e.ruleId ? ":" + esc(e.ruleId) : ""}]</span></li>`)
    .join("") || `<li class="muted">无边</li>`;
}

function renderStaticUnreachable() {
  const items = state.analysis.unreachable || [];
  $("unreachable-static").innerHTML = items
    .map((u) => `<li><span class="tag warning">${esc(u.kind)}</span>
      <code>${esc(u.id)}</code><span class="muted">${esc(u.reason)}</span></li>`)
    .join("") || `<li class="muted">无永久不可达项</li>`;
}

function renderSteps() {
  if (!state.view) return;
  const steps = state.view.steps;
  $("step-bar").innerHTML = steps
    .map((s) => `<button class="step ${s.reachable ? "" : "unreachable"}
      ${state.view.currentStepId === s.id ? "current" : ""}" data-step="${esc(s.id)}">
      ${esc(s.id)}${s.jumpTo ? ` ⇒ ${esc(s.jumpTo)}` : ""}</button>`)
    .join("");
  document.querySelectorAll(".step").forEach((btn) => {
    btn.onclick = () => goToStep(btn.dataset.step);
  });
  const current = steps.find((s) => s.id === state.view.currentStepId);
  $("jump-info").textContent = current && current.firedJumpRule
    ? `当前步骤命中跳转规则 ${current.firedJumpRule} → ${current.jumpTo}`
    : "当前步骤无命中跳转";
}

async function goToStep(stepId) {
  const { ok, body } = await api(`/api/sessions/${encodeURIComponent(state.formId)}/steps/${encodeURIComponent(stepId)}`, {
    method: "POST",
  });
  if (ok) {
    state.view = body.view;
    renderAll();
  } else {
    alert(body.error || "步骤不可达");
  }
}

function fieldDef(id) {
  return (state.formDef?.fields || []).find((f) => f.id === id);
}

function renderFields() {
  if (!state.view) return;
  const container = $("fields");
  container.innerHTML = state.view.fields
    .map((f) => {
      const def = fieldDef(f.id) || {};
      const focusCls = state.view.focusFieldId === f.id ? "focused" : "";
      const hideCls = f.visible ? "" : "hidden-field";
      const input = renderInput(def, f);
      const errors = (f.errors || []).map((e) => `<div class="field-error">${esc(e)}</div>`).join("");
      return `<div class="field ${focusCls} ${hideCls}" data-field="${esc(f.id)}">
        <div class="field-head">
          <label>${esc(def.label || f.id)} ${f.required ? '<span class="req">*</span>' : ""}</label>
          <span class="muted small">${f.visible ? "可见" : "隐藏"}</span>
        </div>
        ${input}
        <div class="field-meta">
          ${esc(f.id)} · ${esc(def.type || "")}
          <button class="secondary small" data-restore="${esc(f.id)}">恢复原值</button>
        </div>
        ${errors}
      </div>`;
    })
    .join("");

  container.querySelectorAll("[data-field]").forEach((card) => {
    const id = card.dataset.field;
    const input = card.querySelector("input,select");
    input.addEventListener("focus", () => setFocus(id));
    input.addEventListener("change", () => submitValue(id, input));
  });
  container.querySelectorAll("[data-restore]").forEach((btn) => {
    btn.onclick = () => restoreField(btn.dataset.restore);
  });

  const recomputed = state.view.recomputed || [];
  const badge = $("recomputed-badge");
  if (recomputed.length) {
    badge.textContent = "本次重算字段：" + recomputed.join(", ");
    badge.classList.remove("hidden");
  } else {
    badge.classList.add("hidden");
  }
}

function renderInput(def, f) {
  const value = f.value ?? "";
  if (def.type === "bool") {
    return `<input type="checkbox" ${value ? "checked" : ""} data-bool />`;
  }
  if (def.type === "select") {
    return `<select>${(def.options || [])
      .map((o) => `<option value="${esc(o)}" ${o === value ? "selected" : ""}>${esc(o)}</option>`)
      .join("")}</select>`;
  }
  if (def.type === "number") {
    return `<input type="number" value="${esc(value)}" />`;
  }
  return `<input type="text" value="${esc(value)}" />`;
}

function readInput(input) {
  if (input.dataset.bool !== undefined) return input.checked;
  if (input.type === "number") return input.value === "" ? null : Number(input.value);
  return input.value;
}

async function submitValue(id, input) {
  const value = readInput(input);
  const { ok, body } = await api(
    `/api/sessions/${encodeURIComponent(state.formId)}/fields/${encodeURIComponent(id)}/value`,
    { method: "POST", body: JSON.stringify({ value }) });
  if (!ok) return alert(body.error);
  state.view = body.view;
  renderAll();
}

async function restoreField(id) {
  const { ok, body } = await api(
    `/api/sessions/${encodeURIComponent(state.formId)}/fields/${encodeURIComponent(id)}/restore`,
    { method: "POST" });
  if (!ok) return alert(body.error);
  state.view = body.view;
  renderAll();
}

async function setFocus(id) {
  const { ok, body } = await api(
    `/api/sessions/${encodeURIComponent(state.formId)}/focus`,
    { method: "POST", body: JSON.stringify({ fieldId: id }) });
  if (ok) {
    state.view = body.view;
    renderFields();
    renderHistory();
  }
}

function renderRuntimeUnreachable() {
  const items = state.view?.unreachableNow || [];
  $("unreachable-runtime").innerHTML = items
    .map((u) => `<li><span class="tag warning">${esc(u.kind)}</span>
      <code>${esc(u.id)}</code><span class="muted">${esc(u.reason)}</span></li>`)
    .join("") || `<li class="muted">当前无运行时不可达项</li>`;
}

function renderHistory() {
  const history = state.view?.history || [];
  $("history").innerHTML = history
    .map((h) => `<li><span class="muted">#${h.seq}</span>
      <code>${esc(h.fieldId)}</code>
      <span>${esc(JSON.stringify(h.from))} → ${esc(JSON.stringify(h.to))}</span>
      ${h.restore ? '<span class="tag warning">恢复</span>' : ""}</li>`)
    .join("") || `<li class="muted">尚无修改</li>`;
}

async function openSession() {
  if (!state.formId) return;
  const { ok, body } = await api(`/api/sessions/${encodeURIComponent(state.formId)}/open`, {
    method: "POST",
  });
  if (!ok) {
    await analyze();
    return alert("模拟被阻断：" + (body.error || "静态分析未通过"));
  }
  state.view = body.view;
  state.epoch = body.epoch;
  const form = await api(`/api/forms/${encodeURIComponent(state.formId)}`);
  state.formDef = form.body.form;
  state.analysis = body.analysis;
  renderAnalysis();
  renderGraph();
  renderStaticUnreachable();
  renderAll();
}

async function closeSession() {
  const { ok, body } = await api(`/api/sessions/${encodeURIComponent(state.formId)}/close`, {
    method: "POST",
  });
  if (!ok) return alert(body.error);
  alert("已保存快照，可重新进入验证历史与专注位置保留。");
}

async function reopenSession() {
  await closeSession();
  await openSession();
}

async function sendCallback(stale) {
  const epoch = stale ? (state.epoch ?? 1) - 1 : state.epoch;
  const { body } = await api(`/api/sessions/${encodeURIComponent(state.formId)}/callbacks`, {
    method: "POST",
    body: JSON.stringify({
      callbackId: "cb-" + Date.now(),
      epoch,
      payload: stale ? "过期回调" : "当前回调",
    }),
  });
  state.callbackResults.unshift(body);
  $("callback-results").innerHTML = state.callbackResults
    .map((r) => `<li>${r.stale ? '<span class="tag warning">过期</span>' : '<span class="tag">有效</span>'}
      <span>applied=${String(r.applied)}${r.audit ? " · " + esc(r.audit.outcome) : ""}</span></li>`)
    .join("");
}

async function runTestBatch() {
  if (!state.formId) return;
  const requests = [
    { seq: 1, action: "open", formId: state.formId },
    { seq: 2, action: "edit", formId: state.formId, fieldId: "attend", value: true, delayMs: 12 },
    { seq: 3, action: "restore", formId: state.formId, fieldId: "attend" },
    { seq: 4, action: "view", formId: state.formId },
    { seq: 5, action: "close", formId: state.formId },
  ];
  const { body } = await api("/api/test-runs", {
    method: "POST",
    body: JSON.stringify(requests),
  });
  $("testrun-output").textContent = JSON.stringify(body, null, 2);
}

async function deleteForm() {
  if (!state.formId || !confirm("确认删除该源对象？删除结果将持久化。")) return;
  const { ok, body } = await api(`/api/forms/${encodeURIComponent(state.formId)}`, {
    method: "DELETE",
    body: JSON.stringify({ reason: "用户在界面删除" }),
  });
  $("delete-result").textContent = ok
    ? `已保存删除结果：${JSON.stringify(body.tombstone)}`
    : "删除失败：" + (body.error || "");
  await loadForms();
  resetView();
}

function renderAll() {
  renderSteps();
  renderFields();
  renderRuntimeUnreachable();
  renderHistory();
}

function wire() {
  $("btn-analyze").onclick = analyze;
  $("btn-open").onclick = openSession;
  $("btn-close").onclick = closeSession;
  $("btn-reopen").onclick = reopenSession;
  $("btn-delete").onclick = deleteForm;
  $("btn-callback-live").onclick = () => sendCallback(false);
  $("btn-callback-stale").onclick = () => sendCallback(true);
  $("btn-testrun").onclick = runTestBatch;
}

loadForms().then(wire);

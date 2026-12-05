"use strict";

const state = {
  languages: [],
  language: "",
  versions: [],
  version: null,
  matrix: null,
  view: "matrix",
  // The two diagnostic queues keep independent drafts so the user can handle
  // missing categories and duplicate rules separately.
  drafts: { missing: {}, duplicate: {} },
  resolved: new Set(),
  inFlight: null,
  // Token of the latest requested refresh; stale responses are discarded.
  refreshToken: 0,
};

const $ = (id) => document.getElementById(id);
const escapeHTML = (s) =>
  String(s ?? "").replace(/[&<>"']/g, (c) =>
    ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const payload = await res.json();
  if (payload.schemaVersion && payload.schemaVersion !== "1.0.0") {
    setStatus(`警告：接口版本 ${payload.schemaVersion} 与界面不匹配`);
  }
  if (!res.ok) throw new Error(payload.error || `HTTP ${res.status}`);
  return payload;
}

function setStatus(text) {
  $("sync-status").textContent = text || "";
}

async function loadLanguages() {
  const payload = await api("/api/v1/languages");
  state.languages = payload.languages;
  const select = $("language-select");
  select.innerHTML = "";
  for (const lang of state.languages) {
    const option = document.createElement("option");
    option.value = lang.tag;
	option.textContent = `${lang.tag} — ${lang.name}`;
    select.appendChild(option);
  }
}

async function loadVersions(tag) {
  const payload = await api(`/api/v1/matrix/${encodeURIComponent(tag)}/versions`);
  state.versions = payload.versions;
  const select = $("version-select");
  select.innerHTML = "";
  for (const version of state.versions) {
    const option = document.createElement("option");
    option.value = String(version);
    option.textContent = `v${version}`;
    select.appendChild(option);
  }
  state.version = state.versions[state.versions.length - 1] ?? null;
  select.value = String(state.version);
}

// switchLanguage regenerates the whole candidate set for the new language and
// resets the per-language drafts and resolved set.
async function switchLanguage(tag) {
  setStatus(`正在生成 ${tag} 的候选样例…`);
  state.language = tag;
  state.drafts = { missing: {}, duplicate: {} };
  state.resolved = new Set();
  await loadVersions(tag);
  await loadMatrix(tag, state.version);
  setStatus(`已生成 ${tag} 候选样例（v${state.version}）`);
}

async function loadMatrix(tag, version) {
  const suffix = version ? `?version=${version}` : "";
  const payload = await api(`/api/v1/matrix/${encodeURIComponent(tag)}${suffix}`);
  state.matrix = payload;
  state.resolved = new Set(
    payload.matrix.diagnostics.filter((d) => d.resolved).map((d) => d.id));
  renderAll();
}

function renderAll() {
  renderSummary();
  renderMatrix();
  renderDiagnostics();
  renderBadge();
}

function renderSummary() {
  const m = state.matrix?.matrix;
  if (!m) return;
  const groups = [
    ["zero", "零值"], ["negative", "负值"], ["decimal", "小数"],
    ["large", "极大值"], ["in_range", "范围内"],
  ];
  const cards = groups.map(([key, label]) =>
    `<div class="card"><div class="num">${m.groupSummary[key] ?? 0}</div>
       <div class="label">${label}</div></div>`).join("");
  const multi = m.rows.filter((r) => r.multiMatched).length;
  const fallback = m.rows.filter((r) => r.fallbackOther).length;
  $("summary-cards").innerHTML = cards +
    `<div class="card"><div class="num">${m.missingCategories.length}</div>
       <div class="label">缺失类别</div></div>
     <div class="card"><div class="num">${multi}</div>
       <div class="label">多数命中</div></div>
     <div class="card"><div class="num">${fallback}</div>
       <div class="label">other 兜底</div></div>`;
}

function renderMatrix() {
  const m = state.matrix?.matrix;
  const tbody = $("matrix-tbody");
  if (!m) { tbody.innerHTML = ""; return; }
  tbody.innerHTML = m.rows.map((row) => {
    const c = row.candidate;
    const hits = row.hits.length
      ? row.hits.map((h) =>
          `<div class="hit-line"><span class="cat">${escapeHTML(h.category)}</span>
             <span class="priority">P${h.priority}</span>
             <span class="mono muted">${escapeHTML(h.ruleSource)}</span></div>`).join("")
      : `<span class="cat cat-fallback">other (隐式兜底)</span>`;
    const flags = [];
    if (row.multiMatched) {
      flags.push(`<span class="multi-flag">多数命中 → 采用 P${row.hits[0].priority}
        ${escapeHTML(row.hits[0].category)}</span>`);
    }
    if (row.fallbackOther) {
      flags.push(`<span class="fallback-flag">无显式规则命中</span>`);
    }
    const operands = `n=${c.operands.n} i=${c.operands.i} f=${c.operands.f}
      t=${c.operands.t} v=${c.operands.v} w=${c.operands.w}`;
    return `<tr class="clickable" data-row="${escapeHTML(c.id)}" tabindex="0">
      <td><span class="group-pill group-${c.group}">${escapeHTML(c.group)}</span>
        <div class="muted" style="font-size:11px;margin-top:3px">${escapeHTML(c.formatNote || "")}</div></td>
      <td class="mono">${escapeHTML(c.input)}</td>
      <td class="mono muted" style="font-size:12px">${escapeHTML(operands)}</td>
      <td><span class="cat">${escapeHTML(row.effectiveCategory)}</span></td>
      <td>${hits}</td>
      <td>${flags.join(" ")}</td>
    </tr>`;
  }).join("");

  tbody.querySelectorAll("tr[data-row]").forEach((tr) => {
    tr.addEventListener("click", () => openDetail(tr.dataset.row));
  });
}

function renderBadge() {
  const m = state.matrix?.matrix;
  const open = m ? m.diagnostics.filter((d) => !state.resolved.has(d.id)).length : 0;
  $("diag-count-badge").textContent = String(open);
}

function renderDiagnostics() {
  const m = state.matrix?.matrix;
  if (!m) return;
  renderQueue("missing-list", "missing",
    m.diagnostics.filter((d) => d.type === "missing_category"));
  renderQueue("duplicate-list", "duplicate",
    m.diagnostics.filter((d) => d.type === "duplicate_rule"));
}

function renderQueue(listId, queue, items) {
  const list = $(listId);
  list.innerHTML = items.length ? items.map((d) => {
    const resolved = state.resolved.has(d.id);
    const draft = state.drafts[queue][d.id] ?? "";
    const evidence = d.evidence ? renderEvidence(d.evidence) : "";
    return `<li class="diag-item severity-${d.severity} ${resolved ? "resolved" : ""}"
        data-diag="${escapeHTML(d.id)}" data-queue="${queue}">
      <div class="diag-title">${escapeHTML(d.title)}</div>
      <div class="diag-detail">
        <span class="mono">${escapeHTML(d.id)}</span><br />${escapeHTML(d.detail)}
      </div>
      ${evidence}
      <div class="diag-actions">
        <input type="text" class="diag-note" data-diag="${escapeHTML(d.id)}"
          data-queue="${queue}" value="${escapeHTML(draft)}"
          placeholder="处理备注（草稿，刷新不丢失）" ${resolved ? "disabled" : ""} />
        ${resolved
          ? `<span class="resolved-tag">已处理</span>`
          : `<button type="button" class="resolve-btn" data-diag="${escapeHTML(d.id)}"
              data-queue="${queue}">标记处理</button>`}
      </div>
    </li>`;
  }).join("") : `<li class="muted">该队列无待处理项</li>`;

  // Re-bind without rebuilding the whole list so focus and in-progress typing
  // survive background refreshes.
  list.querySelectorAll(".diag-note").forEach((input) => {
    input.addEventListener("input", (event) => {
      const { queue, diag } = event.target.dataset;
      state.drafts[queue][diag] = event.target.value;
    });
  });
  list.querySelectorAll(".resolve-btn").forEach((button) => {
    button.addEventListener("click", () =>
      resolveDiagnostic(button.dataset.queue, button.dataset.diag));
  });
}

function renderEvidence(hits) {
  const rows = hits.map((h) =>
    `<tr><td><span class="priority">P${h.priority}</span></td>
     <td>${escapeHTML(h.category)}</td>
     <td class="mono">${escapeHTML(h.ruleSource)}</td></tr>`).join("");
  return `<div class="evidence"><strong>命中规则（按优先级）</strong>
    <table><thead><tr><th>优先级</th><th>类别</th><th>规则</th></tr></thead>
    <tbody>${rows}</tbody></table></div>`;
}

// resolveDiagnostic sends an idempotency key. A retried request with the same
// key is answered as a duplicate by the server and never applies twice.
async function resolveDiagnostic(queue, diagnosticId) {
  const button = document.querySelector(
    `.resolve-btn[data-diag="${CSS.escape(diagnosticId)}"]`);
  if (button) button.disabled = true;
  const idempotencyKey = `${state.language}:${diagnosticId}:v${state.version}`;
  try {
    const result = await api(
      `/api/v1/diagnostics/${encodeURIComponent(state.language)}/resolve`, {
        method: "POST",
        body: JSON.stringify({ diagnosticId, idempotencyKey }),
      });
    if (result.duplicate) setStatus("检测到重试：服务端确认幂等，未重复生效");
    state.resolved.add(diagnosticId);
    renderDiagnostics();
    renderBadge();
  } catch (err) {
    setStatus(`处理失败：${err.message}（可重试，不会重复生效）`);
    if (button) button.disabled = false;
  }
}

function openDetail(rowId) {
  const row = state.matrix.matrix.rows.find((r) => r.candidate.id === rowId);
  if (!row) return;
  const c = row.candidate;
  const blocks = row.hits.length ? row.hits.map((h) => {
    const traces = h.match.traces.map((t) =>
      `<tr><td class="mono">${escapeHTML(t.source)}</td>
       <td class="mono">${escapeHTML(t.actualValue)}</td>
       <td class="${t.passed ? "pass" : "fail"}">${t.passed ? "通过" : "不通过"}</td></tr>`
    ).join("");
    return `<h3><span class="priority">P${h.priority}</span>
        ${escapeHTML(h.category)} <span class="mono muted">${escapeHTML(h.ruleSource)}</span></h3>
      <table class="trace-table">
        <thead><tr><th>关系</th><th>实际值</th><th>结果</th></tr></thead>
        <tbody>${traces}</tbody></table>`;
  }).join("") : `<p class="muted">没有任何显式规则命中，落入隐式 other 兜底。</p>`;
  $("detail-body").innerHTML =
    `<p><strong>输入：</strong><span class="mono">${escapeHTML(c.input)}</span>
       （${escapeHTML(c.group)} / ${escapeHTML(c.formatNote || "")}）</p>
     <p class="mono muted">${escapeHTML(JSON.stringify(c.operands))}</p>${blocks}`;
  $("row-detail").showModal();
}

// Background refresh regenerates the matrix in a new version while preserving
// selection drafts, resolved state and the currently focused control.
async function backgroundRefresh() {
  if (state.inFlight) return;
  const token = ++state.refreshToken;
  const active = document.activeElement;
  const focusKey = active
    ? { tag: active.dataset.diag || active.id || "", queue: active.dataset.queue || "" }
    : null;
  const button = $("refresh-btn");
  button.disabled = true;
  setStatus("后台刷新中…草稿与焦点已保留");
  state.inFlight = "refresh";
  try {
    const refreshed = await api(
      `/api/v1/refresh/${encodeURIComponent(state.language)}`, { method: "POST" });
    if (token !== state.refreshToken) return; // a newer switch superseded this
    await loadVersions(state.language);
    state.version = refreshed.version;
    $("version-select").value = String(state.version);
    state.matrix = refreshed;
    for (const d of refreshed.matrix.diagnostics) {
      if (d.resolved) state.resolved.add(d.id);
    }
    renderAll();
    setStatus(`刷新完成：新版本 v${refreshed.version}，草稿与焦点已恢复`);
    restoreFocus(focusKey);
  } catch (err) {
    if (token === state.refreshToken) setStatus(`刷新失败：${err.message}`);
  } finally {
    if (token === state.refreshToken) {
      state.inFlight = null;
      button.disabled = false;
    }
  }
}

function restoreFocus(focusKey) {
  if (!focusKey || !focusKey.tag) return;
  const selector = focusKey.queue
    ? `.diag-note[data-diag="${CSS.escape(focusKey.tag)}"]`
    : `#${CSS.escape(focusKey.tag)}`;
  const target = document.querySelector(selector);
  if (target) {
    target.focus();
    // Place the caret at the end of a draft input instead of selecting all.
    if (target.setSelectionRange) {
      const end = target.value.length;
      target.setSelectionRange(end, end);
    }
  }
}

function switchView(view) {
  state.view = view;
  document.querySelectorAll(".tab").forEach((tab) => {
    const active = tab.dataset.view === view;
    tab.classList.toggle("active", active);
    tab.setAttribute("aria-selected", String(active));
  });
  $("view-matrix").classList.toggle("hidden", view !== "matrix");
  $("view-diagnostics").classList.toggle("hidden", view !== "diagnostics");
}

function bindEvents() {
  $("language-select").addEventListener("change", (event) =>
    switchLanguage(event.target.value));
  $("version-select").addEventListener("change", async (event) => {
    state.version = Number(event.target.value);
    await loadMatrix(state.language, state.version);
    setStatus(`已切换到 v${state.version}`);
  });
  $("refresh-btn").addEventListener("click", backgroundRefresh);
  document.querySelectorAll(".tab").forEach((tab) =>
    tab.addEventListener("click", () => switchView(tab.dataset.view)));
  $("detail-close").addEventListener("click", () => $("row-detail").close());
}

(async function init() {
  bindEvents();
  try {
    await loadLanguages();
    await switchLanguage(state.languages[0]?.tag || "en");
  } catch (err) {
    setStatus(`初始化失败：${err.message}`);
  }
})();

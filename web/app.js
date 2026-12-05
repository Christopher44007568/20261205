"use strict";

const state = {
  scenarios: [],
  activeScenario: "",
  documents: [],
  records: [],
  languages: [],
  docTypes: [],
  selectedDocumentId: "",
  lastPreview: null,
};

const $ = (id) => document.getElementById(id);

async function api(path, options = {}) {
  const response = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const payload = await response.json().catch(() => ({}));
  if (!response.ok) {
    const error = new Error(payload.message || `HTTP ${response.status}`);
    error.status = response.status;
    error.payload = payload;
    throw error;
  }
  return payload;
}

function toast(message, kind = "") {
  const element = $("toast");
  element.textContent = message;
  element.className = `toast ${kind}`;
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => element.classList.add("hidden"), 3200);
}

function esc(value) {
  return String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

async function loadScenarios() {
  const data = await api("/api/scenarios");
  state.scenarios = data.scenarios;
  state.activeScenario = data.active;
  const select = $("scenario-select");
  select.innerHTML = state.scenarios
    .map((s) => `<option value="${esc(s.id)}">${esc(s.name)}</option>`)
    .join("");
  select.value = state.activeScenario;
  renderScenarioMeta();
}

function renderScenarioMeta() {
  const current = state.scenarios.find((s) => s.id === state.activeScenario);
  $("scenario-desc").textContent = current ? current.description : "";
}

async function loadReferenceData() {
  const data = await api("/api/reference-data");
  state.languages = data.languages;
  state.docTypes = data.docTypes;
  $("input-language").innerHTML = state.languages
    .map((l) => `<option value="${esc(l.code)}">${esc(l.code)} — ${esc(l.label)}</option>`)
    .join("");
  $("input-doctype").innerHTML = state.docTypes
    .map((t) => `<option value="${esc(t.id)}">${esc(t.id)} (${esc(t.ext)})</option>`)
    .join("");
}

function bindEvents() {
  $("scenario-select").addEventListener("change", async (event) => {
    try {
      await api("/api/scenarios/active", {
        method: "POST",
        body: JSON.stringify({ scenarioId: event.target.value }),
      });
      state.activeScenario = event.target.value;
      state.selectedDocumentId = "";
      state.lastPreview = null;
      $("preview-box").classList.add("hidden");
      renderScenarioMeta();
      await refreshAll();
      toast(`已切换场景：${event.target.value}`);
    } catch (error) {
      toast(`场景切换失败：${error.message}`, "error");
    }
  });

  // Filters only change the display range; the server keeps every document.
  $("filter-status").addEventListener("change", loadDocuments);
  $("filter-synced").addEventListener("change", loadDocuments);

  $("btn-preview").addEventListener("click", previewName);
  $("btn-download").addEventListener("click", () => download());

  // Language/type changes update the next planned name only; stored records
  // are never rewritten.
  $("input-language").addEventListener("change", () => {
    state.lastPreview = null;
  });
  $("input-doctype").addEventListener("change", () => {
    state.lastPreview = null;
  });
}

async function loadSyncStats() {
  const data = await api(
    `/api/sync-stats?scenarioId=${encodeURIComponent(state.activeScenario)}`
  );
  const stats = data.stats;
  $("sync-stats").innerHTML = `
    <span class="stat">文档总数 <strong>${stats.total}</strong></span>
    <span class="stat ok">已同步 <strong>${stats.synced}</strong></span>
    <span class="stat warn">待审草稿 <strong>${stats.pendingDraft}</strong></span>
    <span class="stat">草稿误入同步 <strong>${stats.draftsIncludedInSynced}</strong>
      <span class="muted">（恒为 0）</span></span>`;
}

document.addEventListener("DOMContentLoaded", async () => {
  try {
    await Promise.all([loadScenarios(), loadReferenceData()]);
    await refreshAll();
    bindEvents();
  } catch (error) {
    toast(`初始化失败：${error.message}`, "error");
  }
});

async function refreshAll() {
  await Promise.all([loadDocuments(), loadRecords(), loadSyncStats()]);
}

function statusLabel(status) {
  return {
    published: "已发布",
    pending_draft: "待审草稿",
    archived: "已归档",
  }[status] || status;
}

async function loadDocuments() {
  const params = new URLSearchParams({ scenarioId: state.activeScenario });
  const status = $("filter-status").value;
  const synced = $("filter-synced").value;
  if (status) params.set("status", status);
  if (synced) params.set("synced", synced);

  const data = await api(`/api/documents?${params.toString()}`);
  state.documents = data.documents;
  if (!state.documents.some((d) => d.id === state.selectedDocumentId)) {
    state.selectedDocumentId = state.documents[0]?.id || "";
  }
  renderDocuments();
  syncGeneratorInputs();
}

function renderDocuments() {
  const tbody = $("documents-table").querySelector("tbody");
  if (state.documents.length === 0) {
    tbody.innerHTML = `<tr><td colspan="8" class="muted">当前筛选条件下没有文档。</td></tr>`;
    return;
  }
  tbody.innerHTML = state.documents
    .map((doc) => {
      const selected = doc.id === state.selectedDocumentId;
      const syncBadge = doc.synced
        ? `<span class="badge synced">已同步</span>`
        : `<span class="badge not-synced">未同步</span>`;
      const draftNote =
        doc.status === "pending_draft"
          ? `<div class="muted">待审草稿不计入已同步</div>`
          : "";
      return `
      <tr${selected ? ' style="background:#f1f4fa"' : ""}>
        <td>${esc(doc.id)}</td>
        <td>${esc(doc.title)}${draftNote}</td>
        <td>${esc(doc.languageCode)}</td>
        <td>${esc(doc.docTypeId)}</td>
        <td>${esc(doc.version)}</td>
        <td><span class="badge ${esc(doc.status)}">${esc(statusLabel(doc.status))}</span></td>
        <td>${syncBadge}</td>
        <td><button class="link" data-select="${esc(doc.id)}">${
        selected ? "已选择" : "选择"
      }</button></td>
      </tr>`;
    })
    .join("");

  tbody.querySelectorAll("button[data-select]").forEach((button) => {
    button.addEventListener("click", () => {
      state.selectedDocumentId = button.dataset.select;
      state.lastPreview = null;
      $("preview-box").classList.add("hidden");
      renderDocuments();
      syncGeneratorInputs();
    });
  });
}

function selectedDocument() {
  return state.documents.find((d) => d.id === state.selectedDocumentId);
}

function syncGeneratorInputs() {
  const doc = selectedDocument();
  if (!doc) return;
  $("input-language").value = doc.languageCode;
  $("input-doctype").value = doc.docTypeId;
  if (!$("input-date").value) {
    $("input-date").value = new Date().toISOString().slice(0, 10).replaceAll("-", "");
  }
}

function buildRequestBody(extra = {}) {
  return {
    scenarioId: state.activeScenario,
    documentId: state.selectedDocumentId,
    languageCode: $("input-language").value,
    docTypeId: $("input-doctype").value,
    platform: $("input-platform").value,
    date: $("input-date").value.trim(),
    ...extra,
  };
}

async function previewName() {
  const doc = selectedDocument();
  if (!doc) {
    toast("请先选择一个文档。", "error");
    return;
  }
  try {
    const data = await api("/api/filenames/preview", {
      method: "POST",
      body: JSON.stringify(buildRequestBody()),
    });
    state.lastPreview = data;
    renderPreview(data);
  } catch (error) {
    toast(`预览失败：${error.message}`, "error");
  }
}

function renderPreview(data) {
  $("preview-box").classList.remove("hidden");
  $("preview-name").textContent = data.plannedFileName;
  $("preview-seq").textContent = `第 ${data.sequence} 次`;

  const warnings = data.warnings || [];
  $("preview-warnings").innerHTML = warnings.length
    ? `<strong>清理动作：</strong><span class="warning-chips">${warnings
        .map((w) => `<span class="chip">${esc(w)}</span>`)
        .join("")}</span>`
    : `<span class="muted">未触发任何清理动作，名称天然合法。</span>`;

  const conflictBox = $("conflict-box");
  if (data.nameAlreadyTaken && data.conflict) {
    conflictBox.classList.remove("hidden");
    $("conflict-record").textContent = data.conflict.existingRecordId;
    $("conflict-candidates").innerHTML = data.conflict.candidates
      .map(
        (name) =>
          `<li><code>${esc(name)}</code> <button class="link" data-candidate="${esc(
            name
          )}">使用该候选名下载</button></li>`
      )
      .join("");
    conflictBox.querySelectorAll("button[data-candidate]").forEach((button) => {
      button.addEventListener("click", () => download(button.dataset.candidate));
    });
  } else {
    conflictBox.classList.add("hidden");
  }
}

async function download(forcedName) {
  const doc = selectedDocument();
  if (!doc) {
    toast("请先选择一个文档。", "error");
    return;
  }
  const body = buildRequestBody();
  if (forcedName) body.fileName = forcedName;
  try {
    const data = await api("/api/downloads", {
      method: "POST",
      body: JSON.stringify(body),
    });
    toast(`已写入不可变记录 ${data.record.id}：${data.record.fileName}`, "success");
    state.lastPreview = null;
    $("preview-box").classList.add("hidden");
    await refreshAll();
  } catch (error) {
    if (error.status === 409 && error.payload.conflict) {
      renderPreview({
        ...(state.lastPreview || {}),
        nameAlreadyTaken: true,
        conflict: error.payload.conflict,
      });
      toast("文件名冲突：请选择替代候选，系统不会静默覆盖。", "error");
    } else {
      toast(`下载失败：${error.message}`, "error");
    }
  }
}

async function loadRecords() {
  const data = await api(
    `/api/records?scenarioId=${encodeURIComponent(state.activeScenario)}`
  );
  state.records = data.records;
  const tbody = $("records-table").querySelector("tbody");
  if (state.records.length === 0) {
    tbody.innerHTML = `<tr><td colspan="10" class="muted">暂无下载记录。</td></tr>`;
    return;
  }
  tbody.innerHTML = state.records
    .map(
      (r) => `
      <tr>
        <td>${esc(r.id)}</td>
        <td>${esc(r.documentId)}</td>
        <td>${esc(r.languageCode)}</td>
        <td>${esc(r.docTypeId)}</td>
        <td>${esc(r.version)}</td>
        <td>${esc(r.date)}</td>
        <td>${esc(r.sequence)}</td>
        <td>${esc(r.platform)}</td>
        <td><code>${esc(r.fileName)}</code></td>
        <td><span class="warning-chips">${(r.warnings || [])
          .map((w) => `<span class="chip">${esc(w)}</span>`)
          .join("")}</span></td>
      </tr>`
    )
    .join("");
}

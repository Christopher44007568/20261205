"use strict";

const state = {
  proxy: null,
  languages: [],
  documents: {},
  concepts: [],
  links: [],
  validation: null,
  activeLanguage: "zh",
  currentConcept: "overview",
  currentSectionId: "",
  linkFilter: "all",
  repairLinkId: "",
  pendingDeleteId: "",
  confirmAction: null,
  initialLegacyLink: null,
  loading: true,
  publishedAt: "",
  dirty: true,
};

const el = {
  proxyChip: document.getElementById("proxy-chip"),
  proxyLabel: document.getElementById("proxy-label"),
  proxyMeta: document.getElementById("proxy-meta"),
  languageSwitch: document.getElementById("language-switch"),
  languageList: document.getElementById("language-list"),
  outline: document.getElementById("outline"),
  outlineCount: document.getElementById("outline-count"),
  currentTitle: document.getElementById("current-title"),
  currentConcept: document.getElementById("current-concept"),
  docLangLabel: document.getElementById("doc-lang-label"),
  docStatus: document.getElementById("doc-status"),
  docScroll: document.getElementById("doc-scroll"),
  docSheet: document.getElementById("doc-sheet"),
  healthStatus: document.getElementById("health-status"),
  resolvedCount: document.getElementById("resolved-count"),
  pendingCount: document.getElementById("pending-count"),
  danglingCount: document.getElementById("dangling-count"),
  barResolved: document.getElementById("bar-resolved"),
  barPending: document.getElementById("bar-pending"),
  barDangling: document.getElementById("bar-dangling"),
  linkCount: document.getElementById("link-count"),
  linkList: document.getElementById("link-list"),
  issuePanel: document.getElementById("issue-panel"),
  issueCount: document.getElementById("issue-count"),
  issueList: document.getElementById("issue-list"),
  publishCount: document.getElementById("publish-count"),
  publishDot: document.getElementById("publish-dot"),
  publishTitle: document.getElementById("publish-title"),
  publishMessage: document.getElementById("publish-message"),
  publishButton: document.getElementById("publish-button"),
  publishPanelButton: document.getElementById("publish-panel-button"),
  toast: document.getElementById("toast"),
  previewDialog: document.getElementById("preview-dialog"),
  previewCurrent: document.getElementById("preview-current"),
  previewGrid: document.getElementById("preview-grid"),
  repairDialog: document.getElementById("repair-dialog"),
  repairSource: document.getElementById("repair-source"),
  repairConcept: document.getElementById("repair-concept"),
  repairSubmit: document.getElementById("repair-submit"),
  publishDialog: document.getElementById("publish-dialog"),
  publishDialogTitle: document.getElementById("publish-dialog-title"),
  publishDialogBody: document.getElementById("publish-dialog-body"),
  confirmDialog: document.getElementById("confirm-dialog"),
  confirmTitle: document.getElementById("confirm-title"),
  confirmMessage: document.getElementById("confirm-message"),
  confirmSubmit: document.getElementById("confirm-submit"),
};

const sectionSuggestions = {
  overview: "overview",
  quickstart: "quickstart",
  configuration: "configuration",
  authentication: "authentication",
  deployment: "deployment",
  troubleshooting: "troubleshooting",
  backup: "backup-restore",
  release: "release-notes",
};

function escapeHTML(value) {
  return String(value ?? "").replace(/[&<>"']/g, (character) => ({
    "&": "&amp;",
    "<": "&lt;",
    ">": "&gt;",
    '"': "&quot;",
    "'": "&#39;",
  })[character]);
}

function activeDocument() {
  return state.documents[state.activeLanguage] || { language: state.activeLanguage, sections: [] };
}

function languageMeta(code) {
  return state.languages.find((language) => language.code === code) || { code, label: code, native: code };
}

function sectionForConcept(code, conceptId) {
  const document = state.documents[code];
  if (!document) return null;
  return document.sections.find((section) => section.conceptId === conceptId) || null;
}

function sectionById(sectionId) {
  for (const document of Object.values(state.documents)) {
    const section = document.sections.find((item) => item.id === sectionId);
    if (section) return { ...section, language: document.language };
  }
  return null;
}

function sectionKey(section) {
  const parts = section.id.split("-");
  return parts[parts.length - 1];
}

function suggestedConcept(section) {
  return sectionSuggestions[sectionKey(section)] || "concept-" + sectionKey(section);
}

function getSectionIssues(section, document) {
  const issues = [];
  const conceptId = (section.conceptId || "").trim();
  if (!conceptId) {
    issues.push({ type: "missing", message: "缺少概念 ID，发布将被阻止。" });
    return issues;
  }
  const duplicates = document.sections.filter((item) => item.conceptId === conceptId);
  if (duplicates.length > 1) {
    issues.push({
      type: "duplicate",
      message: `概念 ID「${conceptId}」在本语言中重复 ${duplicates.length} 次，发布将被阻止。`,
    });
  }
  return issues;
}

function linkCounts() {
  const counts = { resolved: 0, pending: 0, dangling: 0 };
  for (const link of state.links) {
    if (counts[link.status] !== undefined) counts[link.status] += 1;
  }
  return counts;
}

function currentSection() {
  const document = activeDocument();
  return document.sections.find((section) => section.id === state.currentSectionId)
    || document.sections.find((section) => section.conceptId === state.currentConcept)
    || document.sections[0]
    || null;
}

function applySnapshot(snapshot, preserveConcept = true) {
  const previousConcept = state.currentConcept;
  state.languages = snapshot.languages || state.languages;
  state.documents = snapshot.documents || {};
  state.concepts = snapshot.concepts || [];
  state.links = snapshot.links || [];
  state.validation = snapshot.validation || null;
  state.activeLanguage = snapshot.activeLanguage || state.activeLanguage;
  state.publishedAt = snapshot.publishedAt || "";
  state.dirty = snapshot.dirty !== false;
  if (preserveConcept && previousConcept) {
    state.currentConcept = previousConcept;
  }
}

function applyPayload(payload) {
  state.languages = payload.languages || [];
  state.documents = payload.documents || {};
  state.concepts = payload.concepts || [];
  state.links = payload.links || [];
  state.validation = payload.validation || null;
  state.activeLanguage = payload.activeLanguage || state.activeLanguage;
  state.dirty = true;
}

async function apiFetch(path, options = {}) {
  const response = await fetch(path, {
    headers: { "Content-Type": "application/json", ...(options.headers || {}) },
    ...options,
  });
  let body = null;
  try {
    body = await response.json();
  } catch (error) {
    body = { status: "error", message: "响应不是有效的 JSON" };
  }
  if (!response.ok) {
    const error = new Error(body.message || "请求失败");
    error.body = body;
    error.status = response.status;
    throw error;
  }
  return body;
}

function showToast(message, kind = "") {
  el.toast.textContent = message;
  el.toast.className = "toast show " + kind;
  clearTimeout(showToast.timer);
  showToast.timer = setTimeout(() => {
    el.toast.className = "toast " + kind;
  }, 3600);
}

function renderAll(options = {}) {
  renderLanguages();
  renderOutline();
  renderDocument();
  renderHealth();
  renderLinks();
  renderValidation();
  renderPublishState();
  renderProxy();
  updateReadingState();
  if (options.scrollToConcept) {
    requestAnimationFrame(() => scrollToConcept(options.scrollToConcept, options.notify));
  }
}

function parseRoute() {
  const parts = window.location.pathname.split("/").filter(Boolean);
  if (parts[0] !== "docs") return { language: "zh", link: null };
  const language = ["zh", "en", "ja"].includes(parts[1]) ? parts[1] : "zh";
  const routePath = "/" + parts.join("/");
  return { language, routePath };
}

function renderProxy() {
  if (!state.proxy) {
    el.proxyChip.className = "proxy-chip loading";
    el.proxyLabel.textContent = "连接代理";
    el.proxyMeta.textContent = "—";
    return;
  }
  const ok = state.proxy.status === "ok" && state.proxy.renderable;
  el.proxyChip.className = "proxy-chip " + (ok ? "ok" : "error");
  el.proxyLabel.textContent = ok ? "代理正常" : "代理异常";
  el.proxyMeta.textContent = ok
    ? `${state.proxy.statusCode} · ${state.proxy.latencyMs}ms`
    : String(state.proxy.statusCode || "ERR");
  el.proxyChip.title = `${state.proxy.message} · ${state.proxy.source} · ${state.proxy.requestId}`;
}

function documentIssueCount(document) {
  let count = 0;
  const definitions = new Map();
  for (const section of document.sections) {
    const conceptId = (section.conceptId || "").trim();
    if (!conceptId) {
      count += 1;
      continue;
    }
    definitions.set(conceptId, (definitions.get(conceptId) || 0) + 1);
  }
  for (const amount of definitions.values()) {
    if (amount > 1) count += amount;
  }
  return count;
}

function renderLanguages() {
  el.languageSwitch.innerHTML = state.languages
    .map((language) => `
      <button class="language-tab ${language.code === state.activeLanguage ? "active" : ""}"
        data-language="${escapeHTML(language.code)}" role="tab"
        aria-selected="${language.code === state.activeLanguage}" type="button">
        ${escapeHTML(language.native)}
      </button>`)
    .join("");

  el.languageList.innerHTML = state.languages
    .map((language) => {
      const document = state.documents[language.code] || { sections: [] };
      const issues = documentIssueCount(document);
      const healthy = issues === 0 && document.sections.length > 0;
      return `
        <button class="language-row ${language.code === state.activeLanguage ? "active" : ""}"
          data-language="${escapeHTML(language.code)}" type="button">
          <span class="language-code">${escapeHTML(language.code)}</span>
          <span class="language-copy">
            <strong>${escapeHTML(language.label)}</strong>
            <span>${document.sections.length} 个章节 · ${healthy ? "映射完整" : `${issues} 项结构问题`}</span>
          </span>
          <span class="language-health">
            <span class="status-dot" style="background:${healthy ? "var(--teal)" : "var(--red)"}"></span>
            ${healthy ? "OK" : "CHECK"}
          </span>
        </button>`;
    })
    .join("");

  const meta = languageMeta(state.activeLanguage);
  el.docLangLabel.textContent = meta.label;
}

function renderOutline() {
  const document = activeDocument();
  el.outlineCount.textContent = `${document.sections.length}`;
  if (!document.sections.length) {
    el.outline.innerHTML = '<div class="empty-state">此语言版本暂无章节</div>';
    return;
  }
  el.outline.innerHTML = document.sections
    .map((section, index) => {
      const issues = getSectionIssues(section, document);
      const isCurrent = section.conceptId
        ? section.conceptId === state.currentConcept
        : section.id === state.currentSectionId;
      return `
        <button class="outline-item ${isCurrent ? "active" : ""}" data-section-target="${escapeHTML(section.id)}" type="button">
          <span class="outline-index">${String(index + 1).padStart(2, "0")}</span>
          <span class="outline-copy">
            <span class="outline-title">${escapeHTML(section.title)}</span>
            <span class="outline-concept">${escapeHTML(section.conceptId || "NO CONCEPT ID")}</span>
          </span>
          ${issues.length ? '<span class="outline-warning">!</span>' : ""}
        </button>`;
    })
    .join("");
}

function renderHealth() {
  const counts = linkCounts();
  const total = state.links.length || 1;
  el.resolvedCount.textContent = counts.resolved;
  el.pendingCount.textContent = counts.pending;
  el.danglingCount.textContent = counts.dangling;
  el.barResolved.style.width = `${(counts.resolved / total) * 100}%`;
  el.barPending.style.width = `${(counts.pending / total) * 100}%`;
  el.barDangling.style.width = `${(counts.dangling / total) * 100}%`;

  const blocked = (state.validation?.issueCount || 0) > 0;
  el.healthStatus.className = "health-pill " + (blocked ? "blocked" : "ok");
  el.healthStatus.textContent = blocked ? "发布已阻止" : "健康";
  el.docStatus.className = "doc-status " + (blocked ? "blocked" : "ok");
  el.docStatus.textContent = blocked ? `${state.validation.issueCount} 项阻塞` : "概念映射完整";
}

function renderPublishState() {
  const issues = state.validation?.issueCount || 0;
  const published = Boolean(state.publishedAt) && !state.dirty;
  el.publishCount.textContent = issues > 0 ? issues : published ? "✓" : "0";
  el.publishButton.disabled = state.loading;
  el.publishPanelButton.disabled = state.loading;

  el.publishDot.className = "status-dot " + (published ? "ok" : issues > 0 ? "blocked" : "");
  el.publishTitle.textContent = published ? "版本已发布" : issues > 0 ? `${issues} 项阻塞发布` : "可以发布";
  el.publishMessage.textContent = published
    ? `发布位置按 ${state.concepts.length} 个概念映射`
    : issues > 0
      ? "修复重复或缺失的概念 ID 后才能发布"
      : "概念映射通过，可生成稳定锚点";
  el.publishPanelButton.textContent = published ? "重新发布校验" : "运行发布校验";
}

function renderDocument() {
  const document = activeDocument();
  const meta = languageMeta(state.activeLanguage);
  if (state.loading) {
    el.docSheet.innerHTML = `
      <div class="loading-state">
        <span class="spinner"></span>
        <p>正在通过 Go 请求代理读取模拟载荷…</p>
      </div>`;
    return;
  }
  if (!document.sections.length) {
    el.docSheet.innerHTML = `
      <div class="error-state">
        <strong>此语言版本没有可渲染章节</strong>
        <p>请检查代理载荷或恢复模拟数据。</p>
      </div>`;
    return;
  }

  const sections = document.sections.map((section, index) => {
    const issues = getSectionIssues(section, document);
    const issue = issues[0];
    const isCurrent = section.conceptId
      ? section.conceptId === state.currentConcept
      : section.id === state.currentSectionId;
    const tagClass = !section.conceptId ? "missing" : issue?.type === "duplicate" ? "duplicate" : "";
    const conceptLabel = section.conceptId || "NO CONCEPT ID";
    return `
      <section class="concept-section ${isCurrent ? "current" : ""} ${issues.length ? "has-issue" : ""}"
        id="${escapeHTML(section.anchor)}" data-section-id="${escapeHTML(section.id)}"
        data-concept-id="${escapeHTML(section.conceptId || "")}" aria-labelledby="title-${escapeHTML(section.id)}">
        <div class="section-topline">
          <span class="section-index">${String(index + 1).padStart(2, "0")}</span>
          <span class="concept-tag ${tagClass}" title="${escapeHTML(section.conceptId ? "稳定概念 ID" : "概念 ID 缺失")}">
            ${escapeHTML(conceptLabel)}
          </span>
          <div class="section-actions">
            <button class="anchor-button" data-action="copy-anchor" data-anchor="${escapeHTML(section.anchor)}"
              title="复制页内锚点" type="button">#${escapeHTML(section.anchor.replace("concept-", ""))}</button>
            <button class="icon-button" data-action="delete-section" data-section-id="${escapeHTML(section.id)}"
              title="删除章节" type="button">×</button>
          </div>
        </div>
        <div class="section-title-row" data-title-row="${escapeHTML(section.id)}">
          <h2 class="section-title" id="title-${escapeHTML(section.id)}">${escapeHTML(section.title)}</h2>
          <button class="title-edit-button" data-action="edit-title" data-section-id="${escapeHTML(section.id)}"
            title="编辑标题不会改变锚点" type="button">改标题</button>
        </div>
        <p class="title-independent-note">ANCHOR · #${escapeHTML(section.anchor)} · 与标题文本无关</p>
        ${issue ? `
          <div class="section-issue" data-issue-for="${escapeHTML(section.id)}">
            <div class="section-issue-top">
              <span class="issue-badge ${issue.type === "duplicate" ? "warn" : ""}">
                ${issue.type === "duplicate" ? "ID 重复" : "ID 缺失"}
              </span>
              <button class="section-issue-fix" data-action="fix-id" data-section-id="${escapeHTML(section.id)}" type="button">
                修复概念 ID
              </button>
            </div>
            <p>${escapeHTML(issue.message)}</p>
          </div>` : ""}
        <div class="section-body">${section.html}</div>
      </section>`;
  }).join("");

  el.docSheet.innerHTML = `
    <div class="doc-cover">
      <span class="doc-cover-tag">${escapeHTML(meta.label)} · MOCK EDITION</span>
      <h2>${escapeHTML(meta.label)}文档</h2>
      <p>章节标题保持本地化；下方所有公开锚点由稳定概念 ID 生成。切换语言时，阅读位置按概念而不是标题恢复。</p>
      <div class="cover-meta">
        <span>${document.sections.length} chapters</span>
        <span>${state.concepts.length} concepts</span>
        <span>${state.links.length} legacy links</span>
        <span>${state.validation?.valid ? "ready to publish" : `${state.validation?.issueCount || 0} blocked`}</span>
      </div>
    </div>
    ${sections}`;
}

function updateReadingState() {
  const section = currentSection();
  if (!section) {
    el.currentTitle.textContent = "等待章节选择";
    el.currentConcept.textContent = "—";
    return;
  }
  if (section.conceptId) {
    state.currentConcept = section.conceptId;
  }
  state.currentSectionId = section.id;
  el.currentTitle.textContent = section.title;
  el.currentConcept.textContent = section.conceptId ? `#${section.anchor}` : "未分配概念 ID";

  el.docSheet.querySelectorAll(".concept-section").forEach((node) => {
    node.classList.toggle("current", node.dataset.sectionId === section.id);
  });
  el.outline.querySelectorAll(".outline-item").forEach((node) => {
    const target = sectionById(node.dataset.sectionTarget);
    const active = target?.conceptId
      ? target.conceptId === state.currentConcept
      : node.dataset.sectionTarget === state.currentSectionId;
    node.classList.toggle("active", active);
  });
}

function trackReading() {
  if (!el.docSheet.querySelector(".concept-section")) return;
  const viewport = el.docScroll.getBoundingClientRect();
  const sections = Array.from(el.docSheet.querySelectorAll(".concept-section"));
  let chosen = sections[0];
  for (const section of sections) {
    if (section.getBoundingClientRect().top - viewport.top <= 110) {
      chosen = section;
    } else {
      break;
    }
  }
  if (el.docScroll.scrollTop + el.docScroll.clientHeight >= el.docScroll.scrollHeight - 4) {
    chosen = sections[sections.length - 1];
  }
  state.currentSectionId = chosen.dataset.sectionId;
  if (chosen.dataset.conceptId) {
    state.currentConcept = chosen.dataset.conceptId;
  }
  updateReadingState();
}

function scrollToConcept(conceptId, notify = false) {
  const section = sectionForConcept(state.activeLanguage, conceptId);
  if (!section) {
    showToast(`概念 ${conceptId} 在 ${languageMeta(state.activeLanguage).label} 中不可用`, "error");
    return false;
  }
  const node = el.docSheet.querySelector(`[data-section-id="${CSS.escape(section.id)}"]`);
  if (!node) return false;
  scrollSectionIntoView(section.id);
  state.currentConcept = conceptId;
  state.currentSectionId = section.id;
  updateReadingState();
  if (notify) {
    showToast(`已按概念 ${conceptId} 定位到「${section.title}」`, "ok");
  }
  return true;
}

function scrollSectionIntoView(sectionId, behavior = "smooth") {
  const node = el.docSheet.querySelector(`[data-section-id="${CSS.escape(sectionId)}"]`);
  if (!node) return;
  const viewport = el.docScroll.getBoundingClientRect();
  const delta = node.getBoundingClientRect().top - viewport.top;
  el.docScroll.scrollTo({ top: el.docScroll.scrollTop + delta - 8, behavior });
}

function renderLinks() {
  const counts = linkCounts();
  el.linkCount.textContent = `${state.links.length}`;
  document.querySelectorAll("#link-filters .filter-chip").forEach((button) => {
    button.classList.toggle("active", button.dataset.filter === state.linkFilter);
    if (button.dataset.filter === "dangling") button.textContent = `悬空 ${counts.dangling}`;
    if (button.dataset.filter === "pending") button.textContent = `待处理 ${counts.pending}`;
    if (button.dataset.filter === "all") button.textContent = `全部 ${state.links.length}`;
  });

  const visible = state.links.filter((link) => state.linkFilter === "all" || link.status === state.linkFilter);
  if (!visible.length) {
    el.linkList.innerHTML = `<div class="empty-state">当前筛选下没有旧链接</div>`;
    return;
  }
  el.linkList.innerHTML = visible.map((link) => {
    const statusLabels = { resolved: "已解析", pending: "待处理", dangling: "悬空" };
    const canRepair = link.status !== "resolved";
    return `
      <div class="link-card ${escapeHTML(link.status)}" data-link-id="${escapeHTML(link.id)}">
        <div class="link-card-row">
          <span class="status-dot" style="background:${link.status === "resolved" ? "var(--teal)" : link.status === "pending" ? "var(--amber)" : "var(--red)"}"></span>
          <code>#${escapeHTML(link.oldAnchor)}</code>
          <span class="link-status ${escapeHTML(link.status)}">${statusLabels[link.status] || link.status}</span>
        </div>
        <span class="link-source">${escapeHTML(link.source)} · ${escapeHTML(link.language.toUpperCase())}</span>
        <div class="link-target">
          <span>目标</span>
          <code>${escapeHTML(link.targetConcept || "未映射")}</code>
          ${canRepair ? `<button class="link-repair" data-action="repair-link" data-link-id="${escapeHTML(link.id)}" type="button">${link.status === "dangling" ? "修复来源" : "重新映射"}</button>` : ""}
        </div>
        ${link.note ? `<p class="link-card-note">${escapeHTML(link.note)}</p>` : ""}
      </div>`;
  }).join("");
}

function renderValidation() {
  const validation = state.validation;
  if (!validation) {
    el.issueList.innerHTML = '<div class="empty-state">等待校验结果</div>';
    return;
  }
  const issues = validation.issues || [];
  el.issueCount.textContent = issues.length ? `${issues.length} 项` : "通过";
  if (!issues.length) {
    el.issueList.innerHTML = `
      <div class="validation-ok">
        <span class="status-dot" style="background:var(--teal)"></span>
        所有语言版本概念 ID 唯一且完整，可以发布。
      </div>`;
    return;
  }
  el.issueList.innerHTML = issues.map((issue, index) => {
    const canFix = issue.code === "missing-concept-id" || issue.code === "duplicate-concept-id";
    const section = issue.sectionId ? sectionById(issue.sectionId) : null;
    return `
      <div class="issue-item">
        <span class="status-dot"></span>
        <div class="issue-item-copy">
          <strong>${escapeHTML(issue.message)}</strong>
          <span>${escapeHTML(issue.code)} ${issue.language ? `· ${escapeHTML(issue.language.toUpperCase())}` : ""}</span>
          ${section ? `<span>章节：<code>${escapeHTML(section.title)}</code></span>` : ""}
        </div>
        ${canFix && issue.sectionId ? `<button class="issue-fix" data-action="fix-id" data-section-id="${escapeHTML(issue.sectionId)}" type="button">修复 ID</button>` : ""}
        ${!canFix && issue.sectionId ? `<button class="issue-fix" data-action="locate-section" data-section-id="${escapeHTML(issue.sectionId)}" type="button">定位</button>` : ""}
      </div>`;
  }).join("");
}

function switchLanguage(code, options = {}) {
  if (!state.documents[code]) {
    showToast(`语言版本 ${code} 不可用`, "error");
    return;
  }
  if (code === state.activeLanguage && !options.force) return;

  const conceptId = state.currentConcept;
  const target = sectionForConcept(code, conceptId);
  state.activeLanguage = code;
  state.currentSectionId = target?.id || "";
  renderAll();

  const meta = languageMeta(code);
  if (!target) {
    el.docScroll.scrollTop = 0;
    updateReadingState();
    showToast(`概念 ${conceptId} 在${meta.label}版本中不存在，未回退到相近标题`, "error");
    return;
  }

  requestAnimationFrame(() => {
    scrollToConcept(conceptId, true);
    window.history.replaceState({}, "", `/docs/${code}/${target.anchor}`);
  });
}

function startTitleEdit(sectionId) {
  const section = sectionById(sectionId);
  const row = el.docSheet.querySelector(`[data-title-row="${CSS.escape(sectionId)}"]`);
  if (!section || !row) return;
  row.innerHTML = `
    <div class="title-editor">
      <input class="title-input" id="title-edit-${escapeHTML(sectionId)}" value="${escapeHTML(section.title)}"
        aria-label="章节标题" maxlength="160">
      <button class="button button-primary" data-action="save-title" data-section-id="${escapeHTML(sectionId)}" type="button">保存</button>
      <button class="button button-ghost" data-action="cancel-title" type="button">取消</button>
    </div>`;
  const input = row.querySelector(".title-input");
  input.focus();
  input.select();
}

async function saveTitle(sectionId) {
  const input = el.docSheet.querySelector(`#title-edit-${CSS.escape(sectionId)}`);
  const value = input?.value.trim();
  if (!value) {
    showToast("标题不能为空", "error");
    return;
  }
  try {
    const result = await apiFetch(`/api/sections/${encodeURIComponent(sectionId)}`, {
      method: "PATCH",
      body: JSON.stringify({ title: value }),
    });
    applySnapshot(result.snapshot);
    renderAll();
    showToast(`标题已更新；锚点 ${sectionById(sectionId)?.anchor || ""} 保持不变`, "ok");
  } catch (error) {
    showToast(error.message, "error");
  }
}

function showIdFix(sectionId, originElement) {
  const section = sectionById(sectionId);
  if (!section) return;
  const row = el.docSheet.querySelector(`[data-section-id="${CSS.escape(sectionId)}"]`);
  if (!row) return;
  const existing = row.querySelector(".id-fix-panel");
  if (existing) {
    existing.remove();
    return;
  }

  const issueBox = row.querySelector(`[data-issue-for="${CSS.escape(sectionId)}"]`);
  const suggestion = suggestedConcept(section);
  const panel = document.createElement("div");
  panel.className = "id-fix-panel";
  panel.innerHTML = `
    <input class="concept-input" id="concept-edit-${escapeHTML(sectionId)}"
      value="${escapeHTML(suggestion)}" aria-label="新的概念 ID" spellcheck="false">
    <button class="button button-primary" data-action="save-id" data-section-id="${escapeHTML(sectionId)}" type="button">保存 ID</button>
    <button class="button button-ghost" data-action="cancel-id" type="button">取消</button>`;
  (issueBox || row.querySelector(".title-independent-note")).insertAdjacentElement("afterend", panel);
  const input = panel.querySelector(".concept-input");
  input.focus();
  input.select();
  originElement?.setAttribute("aria-expanded", "true");
}

async function saveConceptID(sectionId) {
  const input = el.docSheet.querySelector(`#concept-edit-${CSS.escape(sectionId)}`);
  const value = input?.value.trim();
  if (!value) {
    showToast("概念 ID 不能为空", "error");
    return;
  }
  if (!/^[a-z0-9_-]+$/.test(value)) {
    showToast("概念 ID 仅允许小写字母、数字、连字符和下划线", "error");
    return;
  }
  try {
    const result = await apiFetch(`/api/sections/${encodeURIComponent(sectionId)}`, {
      method: "PATCH",
      body: JSON.stringify({ conceptId: value }),
    });
    const section = sectionById(sectionId);
    if (section && section.language === state.activeLanguage) {
      state.currentSectionId = sectionId;
      state.currentConcept = value;
    }
    applySnapshot(result.snapshot);
    renderAll();
    showToast(`概念 ID 已设为 ${value}；标题仍为「${sectionById(sectionId)?.title || ""}」`, "ok");
  } catch (error) {
    showToast(error.message, "error");
  }
}

async function copyAnchor(anchor) {
  const section = activeDocument().sections.find((item) => item.anchor === anchor);
  const url = `${window.location.origin}/docs/${state.activeLanguage}/${escapeURI(anchor)}`;
  try {
    await navigator.clipboard.writeText(url);
    showToast(`已复制 ${section?.title || anchor} 的稳定链接`, "ok");
  } catch (error) {
    showToast(url, "");
  }
}

function escapeURI(value) {
  return encodeURIComponent(value).replace(/%2F/gi, "/");
}

function openDialog(dialog) {
  if (!dialog) return;
  if (typeof dialog.showModal === "function") {
    dialog.showModal();
  } else {
    dialog.setAttribute("open", "");
  }
}

function closeDialog(dialog) {
  if (!dialog) return;
  if (typeof dialog.close === "function") {
    dialog.close();
  } else {
    dialog.removeAttribute("open");
  }
}

function openPreview() {
  const conceptId = state.currentConcept;
  const current = state.documents[state.activeLanguage]?.sections.find((section) => section.conceptId === conceptId);
  el.previewCurrent.innerHTML = `
    <p class="overline">CURRENT READING POSITION</p>
    <strong>${escapeHTML(current?.title || "当前章节未映射")}</strong>
    <code>${conceptId ? "#" + escapeHTML(conceptForAnchor(conceptId)) : "NO CONCEPT ID"}</code>`;
  el.previewGrid.innerHTML = state.languages.map((language) => {
    const section = sectionForConcept(language.code, conceptId);
    return `
      <div class="preview-card ${language.code === state.activeLanguage ? "current" : ""} ${section ? "" : "unavailable"}">
        <span class="language-code">${escapeHTML(language.code)}</span>
        <h3>${escapeHTML(section?.title || "概念不可用")}</h3>
        <code>${section ? "#" + escapeHTML(section.anchor) : "no equivalent section"}</code>
        ${section
          ? `<button class="button ${language.code === state.activeLanguage ? "button-primary" : "button-ghost"}"
              data-preview-language="${escapeHTML(language.code)}" type="button">
              ${language.code === state.activeLanguage ? "当前语言" : "在此定位"}
            </button>`
          : `<p class="preview-warning">不会按相近标题回退</p>`}
      </div>`;
  }).join("");
  openDialog(el.previewDialog);
}

function conceptForAnchor(conceptId) {
  return "concept-" + conceptId.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "");
}

function openRepair(linkId) {
  const link = state.links.find((item) => item.id === linkId);
  if (!link) return;
  state.repairLinkId = linkId;
  const document = state.documents[link.language] || { sections: [] };
  const unique = [];
  const seen = new Set();
  for (const section of document.sections) {
    if (!section.conceptId || seen.has(section.conceptId)) continue;
    seen.add(section.conceptId);
    unique.push(section);
  }
  el.repairSource.innerHTML = `
    <div class="repair-source-row"><span>旧锚点</span><code>#${escapeHTML(link.oldAnchor)}</code></div>
    <div class="repair-source-row"><span>完整路径</span><code>${escapeHTML(link.fullPath)}</code></div>
    <div class="repair-source-row"><span>链接来源</span><strong>${escapeHTML(link.source)}</strong></div>
    <div class="repair-source-row"><span>来源语言</span><code>${escapeHTML(link.language.toUpperCase())}</code></div>`;
  el.repairConcept.innerHTML = unique.map((section) => `
    <option value="${escapeHTML(section.conceptId)}" ${section.conceptId === link.targetConcept ? "selected" : ""}>
      ${escapeHTML(section.title)} · ${escapeHTML(section.conceptId)}
    </option>`).join("");
  if (!unique.length) {
    el.repairConcept.innerHTML = '<option value="">当前语言没有可用概念</option>';
  }
  openDialog(el.repairDialog);
}

async function submitRepair() {
  const linkId = state.repairLinkId;
  const conceptId = el.repairConcept.value;
  if (!linkId || !conceptId) {
    showToast("请选择有效的目标概念", "error");
    return;
  }
  el.repairSubmit.disabled = true;
  try {
    const readingLanguage = state.activeLanguage;
    const result = await apiFetch(`/api/links/${encodeURIComponent(linkId)}/repair`, {
      method: "POST",
      body: JSON.stringify({ conceptId }),
    });
    applySnapshot(result.snapshot);
    state.activeLanguage = readingLanguage;
    closeDialog(el.repairDialog);
    state.repairLinkId = "";
    renderAll();
    showToast("旧链接已修复；原始 URL 与来源保持不变", "ok");
  } catch (error) {
    showToast(error.message, "error");
  } finally {
    el.repairSubmit.disabled = false;
  }
}

function openConfirm({ title, message, confirmLabel = "确认", onConfirm }) {
  state.confirmAction = onConfirm;
  el.confirmTitle.textContent = title;
  el.confirmMessage.textContent = message;
  el.confirmSubmit.textContent = confirmLabel;
  openDialog(el.confirmDialog);
}

async function runConfirmAction() {
  if (!state.confirmAction) return;
  const action = state.confirmAction;
  state.confirmAction = null;
  el.confirmSubmit.disabled = true;
  try {
    await action();
  } finally {
    el.confirmSubmit.disabled = false;
    closeDialog(el.confirmDialog);
  }
}

function requestDelete(sectionId) {
  const section = sectionById(sectionId);
  if (!section) return;
  const targetLinks = state.links.filter((link) => link.language === section.language
    && link.targetConcept === section.conceptId);
  openConfirm({
    title: `删除「${section.title}」？`,
    message: targetLinks.length
      ? `此章节有 ${targetLinks.length} 条旧链接指向概念 ${section.conceptId}。删除后这些链接将进入待处理，系统不会自动匹配标题相近的章节。`
      : "删除后该章节将从当前语言版本移除。概念锚点不会转嫁给其他相近标题。",
    confirmLabel: "删除章节",
    onConfirm: async () => {
      const document = activeDocument();
      const index = document.sections.findIndex((item) => item.id === sectionId);
      try {
        const result = await apiFetch(`/api/sections/${encodeURIComponent(sectionId)}`, { method: "DELETE" });
        const updated = result.snapshot.documents[state.activeLanguage]?.sections || [];
        const next = updated[Math.min(index, updated.length - 1)];
        state.currentConcept = next?.conceptId || "overview";
        state.currentSectionId = "";
        applySnapshot(result.snapshot, false);
        if (result.affectedLinks?.length) state.linkFilter = "pending";
        renderAll({ scrollToConcept: next?.conceptId });
        showToast(result.message, result.affectedLinks?.length ? "error" : "");
      } catch (error) {
        showToast(error.message, "error");
      }
    },
  });
}

function requestReset() {
  openConfirm({
    title: "重置模拟数据？",
    message: "所有链接修复、标题修改和章节删除都会撤销，恢复到初始模拟载荷。",
    confirmLabel: "重置数据",
    onConfirm: async () => {
      try {
        const result = await apiFetch("/api/reset", { method: "POST" });
        state.currentConcept = "overview";
        state.currentSectionId = "";
        state.linkFilter = "all";
        applySnapshot(result.snapshot, false);
        renderAll({ scrollToConcept: "overview" });
        showToast(result.message, "ok");
      } catch (error) {
        showToast(error.message, "error");
      }
    },
  });
}

async function runPublish() {
  el.publishButton.disabled = true;
  el.publishPanelButton.disabled = true;
  try {
    const result = await apiFetch("/api/publish", { method: "POST" });
    showPublishResult(result);
    const snapshot = await apiFetch(`/api/state?lang=${encodeURIComponent(state.activeLanguage)}`);
    applySnapshot(snapshot);
    renderAll();
  } catch (error) {
    if (error.body?.status === "blocked") {
      showPublishResult(error.body);
    } else {
      showToast(error.message, "error");
    }
  } finally {
    el.publishButton.disabled = false;
    el.publishPanelButton.disabled = false;
  }
}

function showPublishResult(result) {
  const blocked = result.status === "blocked";
  el.publishDialogTitle.textContent = blocked ? "发布已阻止" : "发布完成";
  if (blocked) {
    el.publishDialogBody.innerHTML = `
      <div class="publish-summary blocked">
        <p class="overline">RELEASE GATE · BLOCKED</p>
        <h3>${escapeHTML(result.message)}</h3>
        <p>重复或缺失的概念 ID 必须修复后才能生成跨语言概念清单。</p>
      </div>
      <div class="publish-issue-list">
        ${result.issues.map((issue, index) => `
          <div class="publish-issue">
            <span class="publish-issue-index">${String(index + 1).padStart(2, "0")}</span>
            <div class="publish-issue-copy">
              <strong>${escapeHTML(issue.message)}</strong>
              <span>${escapeHTML(issue.code)}${issue.conceptId ? ` · <code>${escapeHTML(issue.conceptId)}</code>` : ""}</span>
            </div>
            ${issue.sectionId ? `<button class="issue-fix" data-action="fix-id" data-section-id="${escapeHTML(issue.sectionId)}" type="button">去修复</button>` : ""}
          </div>`).join("")}
      </div>`;
  } else {
    el.publishDialogBody.innerHTML = `
      <div class="publish-summary ok">
        <p class="overline">RELEASE GATE · PASSED</p>
        <h3>${escapeHTML(result.message)}</h3>
        <p>所有语言版本的章节已按概念 ID 绑定到同一条稳定锚点链。</p>
      </div>
      <div class="publish-manifest">
        ${result.manifest.map((entry) => {
          const [conceptId, anchor] = entry.split(" -> ");
          return `<div class="manifest-row"><strong>${escapeHTML(conceptId)}</strong><span>→</span><code>#${escapeHTML(anchor)}</code></div>`;
        }).join("")}
      </div>
      <p class="published-stamp">PUBLISHED · ${escapeHTML(result.publishedAt || "")}</p>`;
  }
  openDialog(el.publishDialog);
}

function locateSection(sectionId) {
  const section = sectionById(sectionId);
  if (!section) return;
  if (section.language !== state.activeLanguage) {
    state.currentConcept = section.conceptId || state.currentConcept;
    switchLanguage(section.language, { force: true });
    setTimeout(() => {
      scrollSectionIntoView(sectionId);
    }, 180);
  } else {
    scrollSectionIntoView(sectionId);
  }
}

function handleClick(event) {
  const close = event.target.closest("[data-close]");
  if (close) {
    const dialog = document.getElementById(close.dataset.close);
    closeDialog(dialog);
    if (dialog === el.confirmDialog) state.confirmAction = null;
    return;
  }

  if (event.target.closest("#publish-button, #publish-panel-button")) {
    runPublish();
    return;
  }
  if (event.target.closest("#preview-button")) {
    openPreview();
    return;
  }
  if (event.target.closest("#reset-button")) {
    requestReset();
    return;
  }
  if (event.target.closest("#repair-submit")) {
    submitRepair();
    return;
  }
  if (event.target.closest("#confirm-submit")) {
    runConfirmAction();
    return;
  }

  const previewLanguage = event.target.closest("[data-preview-language]");
  if (previewLanguage) {
    closeDialog(el.previewDialog);
    switchLanguage(previewLanguage.dataset.previewLanguage, { force: false });
    return;
  }

  const languageButton = event.target.closest("[data-language]");
  if (languageButton) {
    switchLanguage(languageButton.dataset.language);
    return;
  }

  const filter = event.target.closest("#link-filters .filter-chip");
  if (filter) {
    state.linkFilter = filter.dataset.filter;
    renderLinks();
    return;
  }

  const outlineItem = event.target.closest("[data-section-target]");
  if (outlineItem) {
    const section = sectionById(outlineItem.dataset.sectionTarget);
    if (section) {
      scrollSectionIntoView(section.id);
      state.currentSectionId = section.id;
      if (section.conceptId) state.currentConcept = section.conceptId;
      updateReadingState();
    }
    return;
  }

  const actionTarget = event.target.closest("[data-action]");
  if (!actionTarget) return;
  const action = actionTarget.dataset.action;

  if (action === "copy-anchor") {
    copyAnchor(actionTarget.dataset.anchor);
  } else if (action === "delete-section") {
    requestDelete(actionTarget.dataset.sectionId);
  } else if (action === "edit-title") {
    startTitleEdit(actionTarget.dataset.sectionId);
  } else if (action === "save-title") {
    saveTitle(actionTarget.dataset.sectionId);
  } else if (action === "cancel-title") {
    renderDocument();
    updateReadingState();
  } else if (action === "fix-id") {
    const section = sectionById(actionTarget.dataset.sectionId);
    closeDialog(el.publishDialog);
    if (section && section.language !== state.activeLanguage) {
      state.currentConcept = section.conceptId || state.currentConcept;
      switchLanguage(section.language, { force: true });
      setTimeout(() => showIdFix(actionTarget.dataset.sectionId, actionTarget), 220);
    } else {
      showIdFix(actionTarget.dataset.sectionId, actionTarget);
    }
  } else if (action === "save-id") {
    saveConceptID(actionTarget.dataset.sectionId);
  } else if (action === "cancel-id") {
    actionTarget.closest(".id-fix-panel")?.remove();
  } else if (action === "repair-link") {
    openRepair(actionTarget.dataset.linkId);
  } else if (action === "locate-section") {
    closeDialog(el.publishDialog);
    locateSection(actionTarget.dataset.sectionId);
  }
}

function handleKeydown(event) {
  if (event.key === "Escape" && event.target.matches(".id-fix-panel .concept-input")) {
    event.target.closest(".id-fix-panel")?.remove();
    return;
  }
  if (event.key === "Escape" && event.target.matches(".title-input")) {
    renderDocument();
    updateReadingState();
    return;
  }
  if (event.key !== "Enter") return;
  if (event.target.matches(".title-input")) {
    event.preventDefault();
    const sectionId = event.target.closest(".title-editor")?.querySelector("[data-action='save-title']")?.dataset.sectionId;
    if (sectionId) saveTitle(sectionId);
  }
  if (event.target.matches(".id-fix-panel .concept-input")) {
    event.preventDefault();
    const sectionId = event.target.closest(".id-fix-panel")?.querySelector("[data-action='save-id']")?.dataset.sectionId;
    if (sectionId) saveConceptID(sectionId);
  }
}

function setupScrollTracking() {
  let scheduled = false;
  el.docScroll.addEventListener("scroll", () => {
    if (scheduled) return;
    scheduled = true;
    requestAnimationFrame(() => {
      scheduled = false;
      trackReading();
    });
  }, { passive: true });
  window.addEventListener("resize", trackReading, { passive: true });
}

function renderFatal(message, detail) {
  state.loading = false;
  el.docSheet.innerHTML = `
    <div class="error-state">
      <strong>${escapeHTML(message)}</strong>
      <p>Go 请求代理没有返回可直接渲染的模拟载荷。</p>
      <code>${escapeHTML(detail || "proxy_unavailable")}</code>
      <button class="button button-ghost" id="retry-button" type="button">重新加载</button>
    </div>`;
  el.docStatus.className = "doc-status blocked";
  el.docStatus.textContent = "载荷不可用";
  el.proxyChip.className = "proxy-chip error";
  el.proxyLabel.textContent = "代理异常";
  el.proxyMeta.textContent = "ERR";
}

async function init() {
  const route = parseRoute();
  state.activeLanguage = route.language;
  setupScrollTracking();
  document.addEventListener("click", handleClick);
  document.addEventListener("keydown", handleKeydown);

  try {
    const response = await fetch(`/api/proxy/documents?lang=${encodeURIComponent(route.language)}`);
    const body = await response.json();
    state.proxy = body;
    if (!response.ok || !body.renderable || !body.payload) {
      throw new Error(body.message || "模拟载荷不可渲染");
    }
    applyPayload(body.payload);
    state.loading = false;

    const document = activeDocument();
    const firstSection = document.sections[0] || null;
    let initialConcept = firstSection?.conceptId || "overview";
    let initialSectionId = firstSection?.id || "";
    let legacyLink = null;

    if (route.routePath) {
      legacyLink = state.links.find((link) => link.fullPath === route.routePath) || null;
    }
    if (legacyLink?.targetConcept) {
      const target = sectionForConcept(state.activeLanguage, legacyLink.targetConcept);
      if (target) {
        initialConcept = target.conceptId;
        initialSectionId = target.id;
      }
    } else if (route.routePath) {
      const anchor = route.routePath.split("/").pop();
      const target = document.sections.find((section) => section.anchor === anchor
        || section.conceptId === anchor.replace("concept-", ""));
      if (target) {
        initialConcept = target.conceptId || initialConcept;
        initialSectionId = target.id;
      }
    }

    state.currentConcept = initialConcept;
    state.currentSectionId = initialSectionId;
    if (legacyLink && legacyLink.status !== "resolved") state.linkFilter = "dangling";
    renderAll(route.routePath ? { scrollToConcept: initialConcept } : {});

    if (legacyLink) {
      if (legacyLink.status === "resolved") {
        const target = sectionForConcept(state.activeLanguage, legacyLink.targetConcept);
        showToast(`旧链接 ${legacyLink.fullPath} 已按概念 ${legacyLink.targetConcept} 定位到「${target?.title || ""}」`, "ok");
      } else {
        showToast(`旧链接 ${legacyLink.fullPath} ${legacyLink.status === "dangling" ? "悬空" : "待处理"}，请选择概念修复`, "error");
        setTimeout(() => openRepair(legacyLink.id), 420);
      }
    }
  } catch (error) {
    if (!state.proxy) {
      state.proxy = {
        status: "error",
        statusCode: 502,
        message: error.message,
        source: "go-request-proxy",
        requestId: "unavailable",
        renderable: false,
      };
    }
    renderProxy();
    renderFatal("代理状态异常", error.message);
    showToast("无法加载模拟载荷：" + error.message, "error");
  }
}

document.addEventListener("click", (event) => {
  if (event.target.closest("#retry-button")) window.location.reload();
});

init();

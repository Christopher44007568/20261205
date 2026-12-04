"use strict";

// 全局状态：draft 是用户工作草稿，lastReport 是最近一次成功校验的报告。
// 二者严格分开：校验失败只更新错误横幅，绝不覆盖 draft，也不渲染混合结果。
const state = {
  base: { name: "", language: "", content: "" },
  packages: [],
  lastReport: null,
};

const el = (id) => document.getElementById(id);

function languageFromName(name) {
  const match = /([A-Za-z]{2,3})(?:[-_][A-Za-z0-9]+)?\.json$/i.exec(name);
  return match ? match[1].toLowerCase() : "";
}

function readFile(file) {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result || ""));
    reader.onerror = () => reject(reader.error || new Error("读取文件失败"));
    reader.readAsText(file);
  });
}

async function handleBaseFile(event) {
  const file = event.target.files[0];
  if (!file) return;
  state.base = {
    name: file.name,
    language: languageFromName(file.name),
    content: await readFile(file),
  };
  el("baseContent").value = state.base.content;
  el("baseMeta").textContent = `${state.base.name}（语言: ${state.base.language || "未知"}）`;
  await saveDraft();
}

async function handlePackageFiles(event) {
  const files = Array.from(event.target.files || []);
  for (const file of files) {
    state.packages.push({
      name: file.name,
      language: languageFromName(file.name),
      content: await readFile(file),
    });
  }
  el("pkgMeta").textContent =
    `已选择 ${state.packages.length} 个资源包：` +
    state.packages.map((p) => p.name).join(", ");
  await saveDraft();
}

function handleBaseTextarea() {
  state.base.content = el("baseContent").value;
  if (!state.base.name) state.base.name = "manual-base.json";
  return saveDraft();
}

// saveDraft 只通过显式草稿接口持久化；校验接口不会调用它。
async function saveDraft() {
  const payload = {
    baseName: state.base.name,
    base: state.base.content,
    packages: state.packages.map((p) => ({
      name: p.name,
      language: p.language,
      content: p.content,
    })),
  };
  try {
    const res = await fetch("/api/drafts", {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload),
    });
    if (!res.ok) throw new Error(`草稿保存失败: HTTP ${res.status}`);
    el("draftState").textContent = "草稿已保存 " + new Date().toLocaleTimeString();
  } catch (err) {
    // 草稿保存失败不影响校验本身，但必须显式告知，不能静默。
    el("draftState").textContent = "草稿保存失败：" + err.message;
  }
}

async function loadDraft() {
  try {
    const res = await fetch("/api/drafts");
    if (res.status === 404) return;
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    const draft = await res.json();
    state.base = {
      name: draft.data.baseName || "",
      language: languageFromName(draft.data.baseName || ""),
      content: draft.data.base || "",
    };
    state.packages = (draft.data.packages || []).map((p) => ({ ...p }));
    el("baseContent").value = state.base.content;
    el("baseMeta").textContent = state.base.name
      ? `已恢复草稿：${state.base.name}`
      : "已恢复草稿";
    el("pkgMeta").textContent =
      `草稿中 ${state.packages.length} 个资源包：` +
      state.packages.map((p) => p.name).join(", ");
  } catch (err) {
    showError("恢复草稿失败：" + err.message);
  }
}

async function clearDraft() {
  state.base = { name: "", language: "", content: "" };
  state.packages = [];
  state.lastReport = null;
  el("baseFile").value = "";
  el("pkgFiles").value = "";
  el("baseContent").value = "";
  el("baseMeta").textContent = "尚未选择基准包";
  el("pkgMeta").textContent = "尚未选择资源包";
  el("results").innerHTML =
    '<p class="empty-hint">选择基准包和至少一个资源包后点击“运行校验”。</p>';
  el("overall").hidden = true;
  hideBanners();
  await fetch("/api/drafts", { method: "DELETE" });
  el("draftState").textContent = "草稿已清空";
}

function showError(message) {
  const banner = el("globalError");
  banner.textContent = message;
  banner.hidden = false;
  el("globalStatus").hidden = true;
}

function showStatus(message) {
  const banner = el("globalStatus");
  banner.textContent = message;
  banner.hidden = false;
  el("globalError").hidden = true;
}

function hideBanners() {
  el("globalError").hidden = true;
  el("globalStatus").hidden = true;
}

function buildCompareRequest() {
  return {
    baseName: state.base.name || "base.json",
    base: {
      name: state.base.name || "base.json",
      language: state.base.language || "",
      content: state.base.content,
    },
    packages: state.packages.map((p) => ({ ...p })),
  };
}

// runValidate 执行完整校验。HTTP/请求级失败必须显示错误并停止渲染，
// 绝不把失败画成成功；包级语法错误在报告内隔离展示。
async function runValidate() {
  hideBanners();
  if (!state.base.content.trim()) {
    showError("请先选择或粘贴基准语言资源包。");
    return;
  }
  if (state.packages.length === 0) {
    showError("请至少选择一个待校验资源包。");
    return;
  }

  el("runBtn").disabled = true;
  el("runBtn").textContent = "校验中…";
  try {
    const res = await fetch("/api/validate", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(buildCompareRequest()),
    });
    const body = await res.json().catch(() => null);
    if (!res.ok || !body || body.ok === false) {
      const message = body && body.message ? body.message : `请求失败: HTTP ${res.status}`;
      showError("校验执行失败：" + message);
      // 失败时保留上次结果区但加错误横幅，不输出无法辨认的混合结果。
      return;
    }
    state.lastReport = body;
    renderReport(body);
    if (body.summary.parseFailed > 0) {
      showStatus(`有 ${body.summary.parseFailed} 个资源包存在语法错误，已单独隔离，其他包正常比较。`);
    }
  } catch (err) {
    showError("校验执行失败：" + err.message);
  } finally {
    el("runBtn").disabled = false;
    el("runBtn").textContent = "运行校验";
  }
}

// recheckPackage 只重新校验单个资源包。服务端只重算该包，
// 前端也只替换该卡片与总体汇总，其他卡片保持不动。
async function recheckPackage(index) {
  const card = document.querySelector(`[data-pkg-index="${index}"]`);
  const button = card ? card.querySelector(".recheck-btn") : null;
  if (button) {
    button.disabled = true;
    button.textContent = "重新校验中…";
  }
  try {
    const res = await fetch("/api/recheck", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        baseName: state.base.name || "base.json",
        base: {
          name: state.base.name || "base.json",
          language: state.base.language || "",
          content: state.base.content,
        },
        package: { ...state.packages[index] },
      }),
    });
    const body = await res.json().catch(() => null);
    if (!res.ok || !body || body.ok === false) {
      const message = body && body.message ? body.message : `HTTP ${res.status}`;
      showError(`资源包 ${state.packages[index].name} 重新校验失败：${message}`);
      return;
    }
    state.lastReport.packages[index] = body;
    state.lastReport.summary = rebuildSummary(state.lastReport.packages);
    renderReport(state.lastReport);
  } catch (err) {
    showError("重新校验失败：" + err.message);
  } finally {
    if (button) {
      button.disabled = false;
      button.textContent = "重新校验此包";
    }
  }
}

function rebuildSummary(packages) {
  const summary = {
    packages: packages.length,
    parseFailed: 0,
    missingKeys: 0,
    extraKeys: 0,
    renames: 0,
    variableDiffs: 0,
    pluralDiffs: 0,
    packagesClean: 0,
  };
  for (const pkg of packages) {
    if (pkg.parseError || !pkg.summary.parsedOk) summary.parseFailed++;
    if (!pkg.summary.hasAnyIssue && !pkg.parseError) summary.packagesClean++;
    summary.missingKeys += pkg.summary.missingKeys || 0;
    summary.extraKeys += pkg.summary.extraKeys || 0;
    summary.renames += pkg.summary.renames || 0;
    summary.variableDiffs += pkg.summary.variableDiffs || 0;
    summary.pluralDiffs += pkg.summary.pluralDiffs || 0;
  }
  return summary;
}

function escapeHtml(value) {
  return String(value)
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;")
    .replace(/'/g, "&#39;");
}

function renderReport(report) {
  renderOverall(report.summary);
  const container = el("results");
  container.innerHTML = "";
  report.packages.forEach((pkg, index) => {
    container.appendChild(renderPackageCard(pkg, index));
  });
}

function renderOverall(summary) {
  const overall = el("overall");
  overall.hidden = false;
  const chips = [
    ["资源包", summary.packages],
    ["语法失败", summary.parseFailed],
    ["缺失键", summary.missingKeys],
    ["多余键", summary.extraKeys],
    ["重命名", summary.renames],
    ["变量差异", summary.variableDiffs],
    ["复数差异", summary.pluralDiffs],
    ["干净包", summary.packagesClean],
  ];
  overall.innerHTML = chips
    .map(([label, value]) => `<span class="chip">${label} <strong>${value}</strong></span>`)
    .join("");
}

function renderPackageCard(pkg, index) {
  const card = document.createElement("article");
  card.className = "pkg-card";
  card.dataset.pkgIndex = index;

  const failed = Boolean(pkg.parseError);
  if (failed) card.classList.add("failed");
  else if (!pkg.summary.hasAnyIssue) card.classList.add("clean");

  const pill = failed
    ? '<span class="status-pill error">解析失败（已隔离）</span>'
    : pkg.summary.hasAnyIssue
      ? '<span class="status-pill warn">存在差异</span>'
      : '<span class="status-pill ok">通过</span>';

  const head = document.createElement("div");
  head.className = "pkg-head";
  head.innerHTML =
    `<div><span class="pkg-name">${escapeHtml(pkg.packageName)}</span>` +
    `<span class="pkg-lang">语言: ${escapeHtml(pkg.language || "未知")}</span></div>` +
    `<div>${pill} ` +
    `<button type="button" class="ghost small recheck-btn">重新校验此包</button></div>`;
  head.querySelector(".recheck-btn").addEventListener("click", () => recheckPackage(index));
  card.appendChild(head);

  if (failed) {
    const errBox = document.createElement("div");
    errBox.className = "parse-error";
    const offset = pkg.parseError.offset ? `\n字节偏移: ${pkg.parseError.offset}` : "";
    errBox.textContent = `该资源包存在语法错误，已隔离，不影响其他资源包：\n${pkg.parseError.message}${offset}`;
    card.appendChild(errBox);
    return card;
  }

  card.appendChild(renderRenameSection(pkg.renames));
  card.appendChild(renderKeySection("缺失键（基准有、该包没有）", pkg.missingKeys, "missing"));
  card.appendChild(renderKeySection("多余键（该包有、基准没有）", pkg.extraKeys, "extra"));
  card.appendChild(renderVariableSection(pkg.variableDiffs));
  card.appendChild(renderPluralSection(pkg.pluralDiffs));

  if (!pkg.summary.hasAnyIssue) {
    const ok = document.createElement("p");
    ok.className = "no-issues";
    ok.textContent = "未发现缺失、多余、重命名、变量或复数分类问题。";
    card.appendChild(ok);
  }
  return card;
}

function section(title, count, innerHtml) {
  const wrap = document.createElement("div");
  wrap.className = "section";
  wrap.innerHTML =
    `<h3>${escapeHtml(title)} <span class="count-badge">${count}</span></h3>` +
    (count > 0 ? `<ul>${innerHtml}</ul>` : '<p class="no-issues">无</p>');
  return wrap;
}

// 重命名分区与缺失/多余分区严格分开，避免把改名误报成删除+新增。
function renderRenameSection(renames) {
  const html = renames
    .map(
      (r) =>
        `<li><span class="tag-missing">${escapeHtml(r.oldKey)}</span>` +
        `<span class="rename-arrow">→</span><span class="tag-extra">${escapeHtml(r.newKey)}</span>` +
        ` <small>（相同值：${escapeHtml(r.value)}）</small></li>`,
    )
    .join("");
  return section("重命名键（旧键 → 新键，值一致）", renames.length, html);
}

function renderKeySection(title, keys, kind) {
  const cls = kind === "missing" ? "tag-missing" : "tag-extra";
  const html = keys.map((k) => `<li class="${cls}">${escapeHtml(k)}</li>`).join("");
  return section(title, keys.length, html);
}

function renderVariableSection(diffs) {
  const html = diffs
    .map((d) => {
      const parts = [];
      if (d.missing.length) parts.push(`缺少变量 <span class="tag-missing">${d.missing.map(escapeHtml).join(", ")}</span>`);
      if (d.extra.length) parts.push(`多余变量 <span class="tag-extra">${d.extra.map(escapeHtml).join(", ")}</span>`);
      return `<li><strong>${escapeHtml(d.key)}</strong>：${parts.join("；")}` +
        `<br><small>基准变量: [${d.baseVars.map(escapeHtml).join(", ")}] · ` +
        `该包变量: [${d.pkgVars.map(escapeHtml).join(", ")}]</small></li>`;
    })
    .join("");
  return section("变量差异（同键变量集合不一致）", diffs.length, html);
}

// 复数分类差异只展示，不提供自动字符串替换修复。
function renderPluralSection(diffs) {
  const html = diffs
    .map((d) => {
      const parts = [];
      if (d.missingTags.length) parts.push(`缺少分类 <span class="tag-missing">${d.missingTags.map(escapeHtml).join(", ")}</span>`);
      if (d.extraTags.length) parts.push(`多余分类 <span class="tag-extra">${d.extraTags.map(escapeHtml).join(", ")}</span>`);
      if (d.ruleViolated) {
        parts.push(`违反该语言允许的分类集合 [${(d.ruleTags || []).map(escapeHtml).join(", ")}]`);
      }
      return `<li><strong>${escapeHtml(d.key)}</strong>（参数 ${escapeHtml(d.argName)}）：${parts.join("；")}` +
        `<br><small>基准分类: [${d.expectedTags.map(escapeHtml).join(", ")}] · ` +
        `实际分类: [${d.actualTags.map(escapeHtml).join(", ")}]（仅报告，不自动修复）</small></li>`;
    })
    .join("");
  return section("复数分类差异（plural / selectordinal）", diffs.length, html);
}

function init() {
  el("baseFile").addEventListener("change", handleBaseFile);
  el("pkgFiles").addEventListener("change", handlePackageFiles);
  el("baseContent").addEventListener("change", handleBaseTextarea);
  el("runBtn").addEventListener("click", runValidate);
  el("clearBtn").addEventListener("click", clearDraft);
  loadDraft();
}

document.addEventListener("DOMContentLoaded", init);

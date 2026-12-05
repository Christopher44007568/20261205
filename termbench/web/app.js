"use strict";

const state = {
  groups: [],
  selectedId: null,
  detail: null,
  meta: { domains: [], languages: [], statuses: [] },
  sampleScenario: "",
  sampleBizId: "",
  steps: [],
};

const $ = (sel) => document.querySelector(sel);

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json" },
    ...options,
  });
  const payload = await res.json().catch(() => ({}));
  if (!res.ok) {
    const err = new Error(payload.error || `请求失败 (${res.status})`);
    err.status = res.status;
    err.failedStep = payload.failedStep || "";
    throw err;
  }
  return payload;
}

function toast(msg, isError = false) {
  const el = $("#toast");
  el.textContent = msg;
  el.className = isError ? "toast error" : "toast";
  clearTimeout(toast._timer);
  toast._timer = setTimeout(() => el.classList.add("hidden"), 4200);
}

const STATUS_LABEL = {
  pending: "待裁决",
  decided: "已裁决",
  review: "待复核",
  withdrawn: "已撤回",
  failed: "流程失败",
};

const ADOPTION_LABEL = {
  pending: "待模块采纳",
  applied: "已采纳",
  reverted: "已恢复旧译法",
  superseded: "模块已更新·待复核",
};

function esc(value) {
  return String(value ?? "").replace(/[&<>"']/g, (ch) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[ch]));
}

function fillSelect(id, values, labels = {}) {
  const sel = $(id);
  const current = sel.value;
  sel.querySelectorAll("option:not([value=''])").forEach((o) => o.remove());
  values.forEach((v) => {
    const opt = document.createElement("option");
    opt.value = v;
    opt.textContent = labels[v] || v;
    sel.appendChild(opt);
  });
  sel.value = values.includes(current) ? current : "";
}

async function loadMeta() {
  state.meta = await api("/api/meta");
  fillSelect("#filter-domain", state.meta.domains || []);
  fillSelect("#filter-language", state.meta.languages || []);
}

async function loadGroups() {
  const params = new URLSearchParams();
  ["domain", "language", "status", "keyword"].forEach((key) => {
    const el = $(`#filter-${key}`);
    if (el && el.value) params.set(key, el.value);
  });
  const data = await api(`/api/conflicts?${params.toString()}`);
  state.groups = data.items || [];
  renderList();
}

function renderList() {
  const host = $("#conflict-list");
  if (!state.groups.length) {
    host.innerHTML = `<div class="empty-hint">没有匹配的术语冲突。</div>`;
    return;
  }
  host.innerHTML = state.groups.map((g) => `
    <article class="conflict-card ${g.concept.id === state.selectedId ? "active" : ""}"
             data-id="${esc(g.concept.id)}">
      <div class="row1">
        <span class="term">${esc(g.concept.sourceTerm)}</span>
        <span class="badge ${esc(g.status)}">${esc(STATUS_LABEL[g.status] || g.status)}</span>
      </div>
      <div class="meta">
        ${esc(g.concept.domain)} · ${esc(g.concept.language)} ·
        ${g.moduleCount} 个模块定义 · ${g.candidateCount} 个候选译法
      </div>
      ${g.reviewModules && g.reviewModules.length
        ? `<div class="meta" style="color:var(--warn)">待复核模块：${esc(g.reviewModules.join("、"))}</div>`
        : ""}
      ${g.chosenTranslation ? `<div class="meta">裁决译法：<strong>${esc(g.chosenTranslation)}</strong></div>` : ""}
    </article>
  `).join("");
  host.querySelectorAll(".conflict-card").forEach((card) => {
    card.addEventListener("click", () => selectConcept(card.dataset.id));
  });
}

async function selectConcept(id) {
  state.selectedId = id;
  state.sampleScenario = "";
  state.sampleBizId = "";
  renderList();
  try {
    state.detail = await api(`/api/concepts/${encodeURIComponent(id)}`);
    renderDetail();
  } catch (err) {
    $("#detail-pane").innerHTML =
      `<div class="error-banner">加载详情失败：${esc(err.message)}</div>`;
  }
}

function renderDetail() {
  const d = state.detail;
  const arb = d.arbitration;
  const status = arb ? arb.status : "pending";
  const host = $("#detail-pane");
  host.innerHTML = `
    <div class="detail-head">
      <div>
        <h2>${esc(d.concept.sourceTerm)}
          <span class="badge ${esc(status)}">${esc(STATUS_LABEL[status] || status)}</span>
        </h2>
        <div class="note">
          概念 ID：${esc(d.concept.id)} · 领域：${esc(d.concept.domain)} ·
          语言：${esc(d.concept.language)}
        </div>
        <div class="note">${esc(d.concept.note)}</div>
      </div>
    </div>
    <div id="action-error"></div>
    ${renderArbitrationBox(d)}
    <h3>各模块术语定义（并列展示，互不覆盖）</h3>
    <div class="grid-2">${d.moduleTerms.map(renderTermCard).join("")}</div>
    <h3>候选译法（保留领域 / 语境 / 证据）</h3>
    <div class="grid-2">${d.candidates.map((c) => renderCandidateCard(c, arb)).join("")}</div>
    <h3>模块采纳情况（裁决不会静默生效）</h3>
    ${renderAdoptions(d)}
    <h3>业务样例（按业务标识，可切换场景）</h3>
    <div id="sample-area"></div>
    <h3>操作流水（撤回后理由与操作者仍保留）</h3>
    <ul class="history-list">
      ${(d.history || []).map((h) => `
        <li>
          <strong>${esc(h.action)}</strong> · ${esc(h.operator || "系统")}
          ${h.reason ? `· 理由：${esc(h.reason)}` : ""}
          <div>${esc(h.detail || "")}</div>
          <span class="when">${esc(h.createdAt)}</span>
        </li>`).join("") || `<li class="empty-hint">暂无流水</li>`}
    </ul>`;
  bindDetailEvents();
  renderSamples(d.samples || []);
}

function renderTermCard(term) {
  return `
    <div class="card">
      <div class="module">${esc(term.module)} <span class="badge pending">v${term.version}</span></div>
      <div class="def">${esc(term.definition)}</div>
      <div class="kv">
        领域：${esc(term.domain)} · 语言：${esc(term.language)}<br />
        现行译法：<strong>${esc(term.currentTranslation)}</strong><br />
        更新时间：${esc(term.updatedAt)}
      </div>
    </div>`;
}

function renderCandidateCard(cand, arb) {
  const chosen = arb && arb.chosenCandidateId === cand.id;
  return `
    <div class="card ${chosen ? "selected" : ""}">
      <div class="module">
        <label>
          <input type="radio" name="candidate" value="${esc(cand.id)}"
            ${chosen ? "checked" : ""} />
          ${esc(cand.translation)}
        </label>
        ${chosen ? '<span class="badge decided">裁决采用</span>' : ""}
      </div>
      <span class="cand-context">语境：${esc(cand.context)}</span>
      <div class="kv">领域：${esc(cand.domain)} · 来源模块：${esc(cand.sourceModule)}</div>
      <div class="cand-evidence">证据：${esc(cand.evidence)}</div>
      <div class="cand-evidence">提交人：${esc(cand.createdBy)} · ${esc(cand.createdAt)}</div>
    </div>`;
}

function renderArbitrationBox(d) {
  const arb = d.arbitration;
  if (!arb) {
    return `
      <div class="arb-box">
        <strong>尚未裁决</strong>
        <div class="kv" style="margin:6px 0">选择候选译法，填写操作者与理由后提交裁决。</div>
        ${decideForm("")}
      </div>`;
  }
  if (arb.status === "failed") {
    return `
      <div class="arb-box failed">
        <strong>裁决流程失败（未产生有效结果）</strong>
        <div class="kv" style="margin:6px 0">
          失败步骤：<span class="step">${esc(arb.failedStep)}</span><br />
          失败详情：${esc(arb.failureDetail)}
        </div>
        <div class="kv">原操作者：${esc(arb.operator)} · 原理由：${esc(arb.reason)}</div>
        ${decideForm("失败后可修正并重新发起裁决")}
      </div>`;
  }
  if (arb.status === "withdrawn") {
    return `
      <div class="arb-box withdrawn">
        <strong>裁决已撤回，模块已恢复各自旧译法</strong>
        <div class="kv" style="margin:6px 0">
          原采用译法：${esc(arb.chosenTranslation)} · 原操作者：${esc(arb.operator)}<br />
          原理由：${esc(arb.reason)} · 版本：v${arb.version} · ${esc(arb.updatedAt)}
        </div>
        ${decideForm("撤回后可重新裁决")}
      </div>`;
  }
  const review = arb.status === "review";
  return `
    <div class="arb-box ${review ? "review" : ""}">
      <strong>${review ? "模块更新，裁决待复核" : "裁决生效中"}</strong>
      <div class="kv" style="margin:6px 0">
        采用译法：<strong>${esc(arb.chosenTranslation)}</strong>
        （候选 ${esc(arb.chosenCandidateId)}）<br />
        操作者：${esc(arb.operator)} · 理由：${esc(arb.reason)} ·
        版本 v${arb.version} · ${esc(arb.updatedAt)}
      </div>
      <div class="form-row">
        <input id="withdraw-operator" placeholder="撤回操作者" />
        <input id="withdraw-reason" placeholder="撤回理由" />
        <button class="danger" id="btn-withdraw" type="button">撤回裁决</button>
      </div>
    </div>`;
}

function decideForm(hint) {
  return `
    <div class="kv" style="margin:6px 0">${esc(hint)}</div>
    <div class="form-row">
      <input id="decide-operator" placeholder="操作者，如 alice" />
      <input id="decide-reason" placeholder="裁决理由（必填）" />
      <select id="decide-failstep">
        <option value="">正常执行（不注入故障）</option>
        ${state.steps.map((s) => `<option value="${esc(s)}">在步骤 ${esc(s)} 注入失败</option>`).join("")}
      </select>
      <button id="btn-decide" type="button">提交裁决</button>
    </div>`;
}

function renderAdoptions(d) {
  if (!d.adoptions || !d.adoptions.length) {
    return `<div class="kv" style="margin-bottom:8px">裁决后这里会出现各模块的待采纳单。</div>`;
  }
  return `
    <table>
      <thead><tr><th>模块</th><th>状态</th><th>裁决译法</th><th>模块旧译法</th><th>操作</th></tr></thead>
      <tbody>
        ${d.adoptions.map((ad) => `
          <tr>
            <td>${esc(ad.module)}</td>
            <td><span class="badge ${ad.status === "applied" ? "decided" : ad.status === "superseded" ? "review" : "pending"}">
              ${esc(ADOPTION_LABEL[ad.status] || ad.status)}</span></td>
            <td>${esc(ad.appliedTranslation || "")}</td>
            <td>${esc(ad.previousTranslation || "—")}</td>
            <td>
              ${ad.status === "pending" || ad.status === "superseded"
                ? `<button class="secondary" data-adopt="${esc(ad.module)}" type="button">
                     ${ad.status === "superseded" ? "复核并采纳" : "模块采纳"}
                   </button>`
                : "—"}
            </td>
          </tr>`).join("")}
      </tbody>
    </table>`;
}

function renderSamples(samples) {
  const area = $("#sample-area");
  if (!area) return;
  const scenarios = [...new Set(samples.map((s) => s.scenario))];
  const visible = state.sampleScenario
    ? samples.filter((s) => s.scenario === state.sampleScenario)
    : samples;
  area.innerHTML = `
    <div class="form-row">
      <input id="sample-bizid" value="${esc(state.sampleBizId || "")}"
             placeholder="输入业务标识，如 BIZ-1001" />
      <button class="secondary" id="btn-query-samples" type="button">按业务标识查询样例</button>
    </div>
    <div class="sample-tabs">
      <button class="${!state.sampleScenario ? "active" : ""}" data-scenario="" type="button">全部场景</button>
      ${scenarios.map((sc) =>
        `<button class="${state.sampleScenario === sc ? "active" : ""}" data-scenario="${esc(sc)}" type="button">${esc(sc)}</button>`
      ).join("")}
    </div>
    <table>
      <thead><tr><th>业务标识</th><th>场景</th><th>原文样例</th><th>语境提示</th><th>时间</th></tr></thead>
      <tbody>
        ${visible.map((s) => `
          <tr>
            <td>${esc(s.bizId)}</td><td>${esc(s.scenario)}</td>
            <td>${esc(s.sourceText)}</td><td>${esc(s.contextHint)}</td>
            <td>${esc(s.occurredAt)}</td>
          </tr>`).join("") || `<tr><td colspan="5">该业务标识下暂无样例</td></tr>`}
      </tbody>
    </table>`;
  area.querySelectorAll("button[data-scenario]").forEach((btn) => {
    btn.addEventListener("click", () => {
      state.sampleScenario = btn.dataset.scenario;
      if (state.sampleBizId) {
        querySamples();
      } else {
        renderSamples(samples);
      }
    });
  });
  $("#btn-query-samples").addEventListener("click", () => {
    state.sampleBizId = $("#sample-bizid").value.trim();
    querySamples();
  });
}

async function querySamples() {
  if (!state.sampleBizId) {
    toast("请输入业务标识", true);
    return;
  }
  try {
    const params = new URLSearchParams({ bizId: state.sampleBizId });
    if (state.sampleScenario) params.set("scenario", state.sampleScenario);
    const data = await api(`/api/samples?${params.toString()}`);
    state.detail.samples = data.items || [];
    renderSamples(state.detail.samples);
  } catch (err) {
    toast(err.message, true);
  }
}

function showActionError(err) {
  const host = $("#action-error");
  if (!host) return;
  const step = err.failedStep
    ? `失败步骤 <span class="step">${esc(err.failedStep)}</span>：`
    : "";
  host.innerHTML = `<div class="error-banner">${step}${esc(err.message)}<br/>
    该流程未作为完整结果保存，模块译法未被改写。</div>`;
}

function clearActionError() {
  const host = $("#action-error");
  if (host) host.innerHTML = "";
}

function bindDetailEvents() {
  const decideBtn = $("#btn-decide");
  if (decideBtn) {
    decideBtn.addEventListener("click", async () => {
      const candidate = document.querySelector('input[name="candidate"]:checked');
      const operator = $("#decide-operator").value.trim();
      const reason = $("#decide-reason").value.trim();
      const failStep = $("#decide-failstep").value;
      if (!candidate) return toast("请先选择一个候选译法", true);
      if (!operator || !reason) return toast("操作者和裁决理由必填", true);
      decideBtn.disabled = true;
      try {
        const data = await api(`/api/concepts/${encodeURIComponent(state.selectedId)}/decide`, {
          method: "POST",
          body: JSON.stringify({
            candidateId: candidate.value, operator, reason,
            failStep: failStep || undefined,
          }),
        });
        state.steps = data.steps || state.steps;
        renderPipeline();
        toast("裁决已生效，等待各模块显式采纳");
        await Promise.all([loadGroups(), selectConcept(state.selectedId)]);
      } catch (err) {
        showActionError(err);
        toast(err.message, true);
        await Promise.all([loadGroups(), selectConcept(state.selectedId)]);
      } finally {
        decideBtn.disabled = false;
      }
    });
  }

  const withdrawBtn = $("#btn-withdraw");
  if (withdrawBtn) {
    withdrawBtn.addEventListener("click", async () => {
      const operator = $("#withdraw-operator").value.trim();
      const reason = $("#withdraw-reason").value.trim();
      if (!operator || !reason) return toast("撤回操作者和理由必填", true);
      try {
        await api(`/api/concepts/${encodeURIComponent(state.selectedId)}/withdraw`, {
          method: "POST",
          body: JSON.stringify({ operator, reason }),
        });
        toast("裁决已撤回，模块恢复旧译法，历史理由保留");
        await Promise.all([loadGroups(), selectConcept(state.selectedId)]);
      } catch (err) {
        showActionError(err);
      }
    });
  }

  document.querySelectorAll("button[data-adopt]").forEach((btn) => {
    btn.addEventListener("click", async () => {
      const operator = window.prompt(`请输入代表模块「${btn.dataset.adopt}」确认采纳的操作者`);
      if (!operator) return;
      try {
        await api(`/api/concepts/${encodeURIComponent(state.selectedId)}/adoptions`, {
          method: "POST",
          body: JSON.stringify({ module: btn.dataset.adopt, operator }),
        });
        toast(`模块「${btn.dataset.adopt}」已显式采纳裁决译法`);
        await Promise.all([loadGroups(), selectConcept(state.selectedId)]);
      } catch (err) {
        showActionError(err);
      }
    });
  });
}

function renderPipeline() {
  $("#pipeline").innerHTML = (state.steps || []).map(
    (step, i) => `<span class="step">${i + 1}. ${esc(step)}</span>`
  ).join("");
}

function bindGlobalEvents() {
  ["#filter-domain", "#filter-language", "#filter-status", "#filter-keyword"].forEach((sel) => {
    $(sel).addEventListener("change", loadGroups);
  });
  $("#filter-keyword").addEventListener("keydown", (e) => {
    if (e.key === "Enter") loadGroups();
  });
  $("#btn-refresh").addEventListener("click", async () => {
    await loadMeta();
    await loadGroups();
    if (state.selectedId) await selectConcept(state.selectedId);
    toast("已刷新");
  });
}

async function init() {
  bindGlobalEvents();
  try {
    const health = await api("/api/health");
    if (health.status !== "ok") throw new Error("服务健康检查异常");
    await loadMeta();
    state.steps = state.meta.pipelineSteps || [];
    renderPipeline();
    await loadGroups();
  } catch (err) {
    toast(`初始化失败：${err.message}`, true);
  }
}

init();

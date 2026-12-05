import * as Mirror from './negotiate.js';

const $ = (id) => document.getElementById(id);
const esc = (value) => String(value ?? '').replace(/[&<>"']/g, (ch) => ({
  '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
}[ch]));
const shortSha = (sha) => String(sha || '').slice(0, 7);
const fmtQ = (q) => (typeof q === 'number' ? String(Math.round(q * 1000) / 1000) : esc(q));

const SCENARIOS = {
  default: {
    text: 'zh-Hant-TW;q=0.9, zh;q=0.1, zh;q=0.9, en;q=0.8, ja-JP;q=bad, fr-CA;q=0.6',
    available: ['zh-CN', 'zh-TW', 'zh-HK', 'zh-Hant', 'zh', 'en-US', 'en-GB', 'en', 'fr-FR', 'fr-CA', 'fr', 'de-DE'],
  },
  region: {
    text: 'zh-Hant-TW;q=0.9, fr-CA;q=0.8, en;q=0.7',
    available: ['zh-Hant', 'zh', 'fr', 'en'],
  },
  normalize: {
    text: 'zh-CN;q=0.9, zh;q=0.1, zh;q=0.9, en;q=bad, fr;q=2.4, en;q=0.8',
    available: ['zh-CN', 'zh', 'en-US', 'en'],
  },
};

const state = {
  text: SCENARIOS.default.text,
  available: [...SCENARIOS.default.available],
  version: 'v2',
  override: '',
  fault: false,
  faultMode: '500',
  catalog: null,
  versions: Mirror.VERSIONS,
  levelLabels: {},
  activePreset: null,
  compareChecked: {},
  lastView: null,
  refreshTimer: null,
  degraded: false,
};

function requestBody() {
  return {
    preferencesText: state.text,
    available: state.available,
    version: state.version,
    override: state.override,
  };
}

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { 'Content-Type': 'application/json' },
    ...options,
  });
  let body = null;
  try { body = await res.json(); } catch { body = null; }
  return { ok: res.ok, status: res.status, body };
}

function setServiceStatus(kind, text) {
  $('serviceDot').className = 'dot' + (kind ? ' ' + kind : '');
  $('serviceText').textContent = text;
}

function debounce(fn, wait) {
  let timer = null;
  return (...args) => {
    clearTimeout(timer);
    timer = setTimeout(() => fn(...args), wait);
  };
}

function renderCatalog() {
  const cat = state.catalog;
  const presetRow = $('presetRow');
  presetRow.innerHTML = '';
  const presets = cat ? cat.presets : Mirror.PRESET_SETS;
  const labels = cat ? cat.presetLabels : {
    standard: '标准中英', 'zh-en': '中英地区变体', eastasia: '东亚语言',
    europe: '欧洲语言', all: '全部内置语言', minimal: '极简（仅 en-US）',
  };
  for (const [key, label] of Object.entries(labels)) {
    const chip = document.createElement('button');
    chip.type = 'button';
    chip.className = 'preset-chip' + (state.activePreset === key ? ' active' : '');
    chip.dataset.preset = key;
    chip.textContent = label;
    chip.title = (presets[key] || []).join(', ');
    chip.addEventListener('click', () => applyPreset(key));
    presetRow.appendChild(chip);
  }

  const grid = $('catalogGrid');
  grid.innerHTML = '';
  const order = cat ? cat.catalogOrder : Mirror.CATALOG_ORDER;
  const names = cat ? cat.labels : Mirror.CATALOG_LABELS;
  for (const tag of order) {
    const item = document.createElement('label');
    item.className = 'catalog-item' + (state.available.includes(tag) ? ' checked' : '');
    item.innerHTML = `<input type="checkbox" ${state.available.includes(tag) ? 'checked' : ''} data-tag="${esc(tag)}">
      <span class="tag">${esc(tag)}</span><span class="nm">${esc(names[tag] || tag)}</span>`;
    grid.appendChild(item);
  }
  renderAvailableChips();
  renderOverrideOptions();
}

function renderAvailableChips() {
  const row = $('availableChips');
  row.innerHTML = '';
  for (const tag of state.available) {
    const chip = document.createElement('span');
    chip.className = 'tag-chip';
    chip.innerHTML = `<span>${esc(tag)}</span><button type="button" data-remove="${esc(tag)}" aria-label="移除 ${esc(tag)}">✕</button>`;
    row.appendChild(chip);
  }
}

function renderOverrideOptions() {
  const select = $('overrideSelect');
  const current = state.override;
  select.innerHTML = '<option value="">自动协商（不使用覆盖）</option>';
  for (const tag of state.available) {
    const opt = document.createElement('option');
    opt.value = tag;
    opt.textContent = `${tag} · ${Mirror.label(tag)}`;
    select.appendChild(opt);
  }
  select.value = state.available.includes(current) ? current : '';
}

function renderVersionCards() {
  const list = $('versionList');
  list.innerHTML = '';
  for (const v of state.versions) {
    const card = document.createElement('button');
    card.type = 'button';
    card.className = 'version-card' + (state.version === v.id ? ' active' : '');
    card.setAttribute('role', 'radio');
    card.setAttribute('aria-checked', state.version === v.id ? 'true' : 'false');
    card.dataset.version = v.id;
    card.innerHTML = `<span class="radio"></span>
      <span><span class="v-title">${esc(v.label)}</span><span class="v-rev">${esc(v.revision || '')}</span>
      <div class="v-desc">${esc(v.description || profileDesc(v.profile))}</div></span>`;
    list.appendChild(card);
  }
}

function profileDesc(profile) {
  return {
    legacy: 'v1 基线：q 降序，精确命中后直接回退主语言；无效权重静默按 1，重复保留首次。',
    region: '并行改动 A：地区/脚本多级回退链，zh-Hant-TW → zh-Hant → zh 逐级尝试。',
    normalize: '并行改动 B：先规范化列表，无效权重安全处理并告警，重复语言合并保留最高 q。',
    combined: '合并版（当前默认）：完整规范化 + 多级变体链；手动覆盖始终优先。',
  }[profile] || '';
}

function syncPresetActive() {
  const preset = state.catalog ? state.catalog.presets : Mirror.PRESET_SETS;
  let active = null;
  for (const [key, tags] of Object.entries(preset)) {
    if (tags.length === state.available.length && tags.every((t) => state.available.includes(t))) {
      active = key;
      break;
    }
  }
  state.activePreset = active;
  document.querySelectorAll('.preset-chip').forEach((chip) => {
    chip.classList.toggle('active', chip.dataset.preset === active);
  });
}
function applyPreset(key) {
  const preset = state.catalog ? state.catalog.presets : Mirror.PRESET_SETS;
  state.available = [...(preset[key] || [])];
  state.activePreset = key;
  state.override = '';
  $('overrideSelect').value = '';
  renderCatalog();
  updateOverrideState();
  runNegotiate();
}

function setAvailable(tags) {
  state.available = [...new Set(tags.map((t) => Mirror.parseTag(t).string()).filter(Boolean))];
  syncPresetActive();
  renderCatalog();
  updateOverrideState();
  runNegotiate();
}

function updateOverrideState() {
  const box = $('overrideState');
  if (state.override) {
    box.className = 'override-state manual';
    box.innerHTML = `<span class="pill">手动覆盖生效：${esc(state.override)} · ${esc(Mirror.label(state.override))}</span>
      <div class="hint" style="margin-top:6px">覆盖优先于浏览器自动偏好；点击「撤销覆盖」恢复自动协商。</div>`;
  } else {
    box.className = 'override-state auto';
    box.innerHTML = '<span class="pill">当前为自动协商（未覆盖）</span>';
  }
}

function showFaultBanner(kind, html) {
  const banner = $('faultBanner');
  banner.className = 'fault-banner ' + kind;
  banner.innerHTML = html;
}

function clearFaultBanner() {
  const banner = $('faultBanner');
  banner.className = 'fault-banner hidden';
  banner.innerHTML = '';
}

async function runNegotiate() {
  const payload = requestBody();
  if (state.fault) payload.fault = state.faultMode;
  let result = null;
  let networkFailed = false;
  try {
    const resp = await api('/api/negotiate', { method: 'POST', body: JSON.stringify(payload) });
    if (!resp.ok || !resp.body?.ok) {
      const err = resp.body?.error || {};
      showFaultBanner('err',
        `<strong>Go 服务返回失败响应 HTTP ${resp.status}</strong>
         <div>错误码：<code>${esc(err.code || 'UNKNOWN')}</code> · 版本：<code>${esc(err.version || state.version)}</code> · 可重试：${err.retryable ? '是' : '否'}</div>
         <div>${esc(err.message || '协商失败')}</div>
         <pre>${esc(JSON.stringify(resp.body, null, 2))}</pre>`);
      setServiceStatus('ok', 'Go 服务已连接（返回失败响应）');
      return;
    }
    result = resp.body.data;
    state.degraded = false;
    setServiceStatus('ok', 'Go 服务已连接 · 结果来自 Go 引擎');
    clearFaultBanner();
  } catch (cause) {
    networkFailed = true;
    state.degraded = true;
    setServiceStatus('err', 'Go 服务不可达 · 浏览器镜像模式');
    showFaultBanner('err',
      `<strong>无法连接 Go 本地 HTTP 服务</strong><div>${esc(cause.message || cause)}</div>
       <div>已改用浏览器内 JS 镜像完成协商（非 Go 失败响应）。请先运行 <code>go run ./cmd/server</code>。</div>`);
    result = Mirror.negotiate(payload);
  }
  renderResult(result);
  renderParity(result, payload);
}

function renderParity(goResult, payload) {
  const badge = $('mirrorParity');
  let mirror;
  try {
    mirror = Mirror.negotiate(payload);
  } catch {
    badge.className = 'badge parity';
    badge.textContent = '镜像核对不可用';
    return;
  }
  const goChain = (goResult.trace || []).filter((s) => s.selected).map((s) => s.candidate).join('>');
  const jsChain = (mirror.trace || []).filter((s) => s.selected).map((s) => s.candidate).join('>');
  if (mirror.selected === goResult.selected && goChain === jsChain) {
    badge.className = 'badge parity match';
    badge.textContent = 'JS 镜像核对一致 ✓';
  } else {
    badge.className = 'badge parity mismatch';
    badge.textContent = `镜像差异：Go=${goResult.selected || '∅'} JS=${mirror.selected || '∅'}`;
  }
}

function renderResult(r) {
  $('resVersion').textContent = `${r.versionLabel || r.version} · ${r.version}`;
  const source = $('resSource');
  source.className = 'badge source ' + (r.source === 'manual_override' ? 'manual_override' : 'auto');
  source.textContent = r.source === 'manual_override' ? '手动覆盖优先' : '浏览器自动协商';
  $('resSelected').textContent = r.selected || '（无可用选中语言）';
  $('resName').textContent = r.selectedName || '';
  $('resMeta').innerHTML =
    `<span>档案：<b>${esc(r.profile)}</b></span>` +
    `<span>轨迹步数：<b>${(r.trace || []).length}</b></span>` +
    `<span>自动协商结果：<b>${esc(r.autoSelected || '—')}</b></span>` +
    (r.override ? `<span>覆盖标记：<b>${esc(r.override)}</b></span>` : '');
  const warnings = $('resWarnings');
  warnings.innerHTML = (r.warnings || [])
    .map((w) => `<div class="warn-item">⚠ ${esc(w)}</div>`).join('');
  renderReport(r);
  renderTrace(r);
}

function renderReport(r) {
  const body = $('reportBody');
  const summary = $('reportSummary');
  const report = r.report;
  if (!report) {
    summary.textContent = '当前版本使用 v1 兼容解析';
    body.innerHTML = `<p class="report-note">版本 <code>${esc(r.version)}</code> 沿用基线解析：缺失权重按 q=1；
      不可解析权重静默按 q=1；越界权重原样参与排序；重复规范标签保留首次出现。
      切换到 <b>v2-normalize</b> 或 <b>v2</b> 可查看无效权重修复与重复合并报告。</p>`;
    return;
  }
  summary.textContent = `输入 ${report.inputEntries} 条 → 有效 ${report.effectiveEntries} 条`;
  const fixes = report.weightFixes || [];
  const dups = report.duplicates || [];
  let html = `<div class="report-stats">
    <div class="stat"><div class="num">${report.inputEntries}</div><div class="lbl">输入条目</div></div>
    <div class="stat"><div class="num">${report.effectiveEntries}</div><div class="lbl">规范化后有效</div></div>
    <div class="stat"><div class="num">${fixes.length}</div><div class="lbl">权重处理</div></div>
    <div class="stat"><div class="num">${dups.length}</div><div class="lbl">重复合并组</div></div>
  </div>`;
  if (fixes.length) {
    html += '<div class="sub-h">无效 / 越界 / 过精权重安全处理</div><div class="table-wrap"><table class="mini-table"><thead><tr>' +
      '<th>偏好原文</th><th>原始权重</th><th>动作</th><th>处理后 q</th><th>说明</th></tr></thead><tbody>';
    for (const f of fixes) {
      html += `<tr><td><code>${esc(f.raw)}</code></td><td>${esc(f.original)}</td>
        <td><span class="action-tag ${esc(f.action)}">${actionLabel(f.action)}</span></td>
        <td>${fmtQ(f.q)}</td><td class="reason-cell">${esc(f.detail)}</td></tr>`;
    }
    html += '</tbody></table></div>';
  }
  if (dups.length) {
    html += '<div class="sub-h">重复语言合并（保留最高 q 并保留来源）</div><div class="table-wrap"><table class="mini-table"><thead><tr>' +
      '<th>规范标签</th><th>策略</th><th>保留 q</th><th>合并次数</th><th>被合并的原文</th></tr></thead><tbody>';
    for (const d of dups) {
      html += `<tr><td><code>${esc(d.tag)}</code></td><td>${esc(d.strategy)}</td><td>${fmtQ(d.keptQ)}</td>
        <td>${d.count}</td><td class="reason-cell">${(d.dropped || []).map((x) => `<code>${esc(x)}</code>`).join(' ') || '—'}</td></tr>`;
    }
    html += '</tbody></table></div>';
  }
  for (const note of report.notes || []) {
    html += `<div class="report-note">${esc(note)}</div>`;
  }
  body.innerHTML = html;
}

function actionLabel(action) {
  return { defaulted: '默认 q=1', clamped: '钳制 [0,1]', rounded: '精度 rounding', excluded: '排除 q=0' }[action] || action;
}

const LEVEL_TEXT = {
  exact: '精确', region: '地区变体回退', script: '脚本回退', primary: '主语言', wildcard: '通配', default: '本地默认',
};

function renderTrace(r) {
  const trace = r.trace || [];
  const selectedStep = trace.find((s) => s.selected);
  const chainViz = $('chainViz');
  if (selectedStep && selectedStep.prefIndex !== undefined && selectedStep.level !== 'default') {
    const group = trace.filter((s) => s.prefIndex === selectedStep.prefIndex);
    chainViz.innerHTML = group.map((s, i) => {
      const node = `<span class="chain-node ${s.selected ? 'hit' : 'miss'}">
        <span class="ctag">${esc(s.candidate)}</span><span class="clvl">${esc(LEVEL_TEXT[s.level] || s.level)}</span></span>`;
      return (i > 0 ? '<span class="chain-arrow">→</span>' : '') + node;
    }).join('');
  } else if (selectedStep) {
    chainViz.innerHTML = `<span class="chain-node hit"><span class="ctag">${esc(selectedStep.candidate)}</span>
      <span class="clvl">本地默认兜底</span></span>`;
  } else {
    chainViz.innerHTML = '<span class="muted">没有可展示的回退链（可用集合为空）。</span>';
  }

  const tbody = $('traceBody');
  tbody.innerHTML = trace.map((s, i) => {
    const resultCell = s.selected
      ? '<span class="match-yes">✓ 命中并选中</span>'
      : s.matched ? '<span class="match-yes">命中</span>'
      : `<span class="match-no">未命中</span> <span class="reason-cell">${esc(s.reason || '')}</span>`;
    return `<tr class="${s.selected ? 'selected-row' : ''}">
      <td>${i + 1}</td>
      <td><code>${esc(s.raw || '—')}</code></td>
      <td>${s.q === undefined ? '—' : fmtQ(s.q)}</td>
      <td><code>${esc(s.candidate)}</code></td>
      <td><span class="lvl-badge lvl-${esc(s.level)}" title="${esc(state.levelLabels[s.level] || '')}">${esc(LEVEL_TEXT[s.level] || s.level)}</span></td>
      <td>${resultCell}</td></tr>`;
  }).join('');
}
async function startRefresh() {
  const btn = $('refreshBtn');
  btn.disabled = true;
  $('refreshProgress').classList.remove('hidden');
  $('matrixBody').innerHTML = '<p class="loading">后台刷新任务已提交，正在并行跑过四个版本…</p>';
  let resp;
  try {
    resp = await api('/api/refresh', { method: 'POST', body: JSON.stringify(requestBody()) });
  } catch (cause) {
    btn.disabled = false;
    $('matrixBody').innerHTML = `<div class="matrix-note conflict">无法连接 Go 服务启动后台刷新：${esc(cause.message || cause)}</div>`;
    return;
  }
  if (!resp.ok || !resp.body?.ok) {
    btn.disabled = false;
    $('matrixBody').innerHTML = `<div class="matrix-note conflict">后台刷新启动失败：${esc(resp.body?.error?.message || resp.status)}</div>`;
    return;
  }
  const jobId = resp.body.data.jobId;
  if (state.refreshTimer) clearInterval(state.refreshTimer);
  const poll = async () => {
    try {
      const jr = await api(`/api/refresh/jobs/${encodeURIComponent(jobId)}`);
      if (!jr.ok || !jr.body?.ok) return;
      const job = jr.body.data;
      renderProgress(job);
      if (job.status === 'done') {
        clearInterval(state.refreshTimer);
        state.refreshTimer = null;
        btn.disabled = false;
        state.lastView = job;
        renderMatrix(job);
      } else if (job.status === 'failed') {
        clearInterval(state.refreshTimer);
        state.refreshTimer = null;
        btn.disabled = false;
        $('matrixBody').innerHTML = `<div class="matrix-note conflict">后台刷新失败：${esc(job.error?.message || '未知错误')}</div>`;
      }
    } catch (cause) {
      clearInterval(state.refreshTimer);
      state.refreshTimer = null;
      btn.disabled = false;
      $('matrixBody').innerHTML = `<div class="matrix-note conflict">刷新轮询中断：${esc(cause.message || cause)}</div>`;
    }
  };
  poll();
  state.refreshTimer = setInterval(poll, 350);
}

function renderProgress(job) {
  $('progressFill').style.width = `${job.progress || 0}%`;
  $('stepList').innerHTML = (job.steps || []).map((s, i) => {
    const mark = s.status === 'done' ? '✓' : s.status === 'running' ? '●' : i + 1;
    return `<li class="${esc(s.status)}"><span class="step-mark">${mark}</span>
      <span><b>${esc(s.label || s.version)}</b> — ${esc(s.message || '')}</span></li>`;
  }).join('');
}

function renderMatrix(job) {
  const m = job.matrix;
  if (!m) {
    $('matrixBody').innerHTML = '<p class="muted">刷新完成但缺少冲突矩阵数据。</p>';
    return;
  }
  const noteClass = m.conflict ? 'conflict' : 'ok';
  let html = `<div class="matrix-note ${noteClass}">${esc(m.summary)}</div>`;
  html += '<div class="table-wrap"><table class="matrix-table"><thead><tr>' +
    '<th class="ver-head">版本（按版本区分）</th><th>最终选择</th><th>命中层级 / 候选</th>' +
    '<th>规范化</th><th>轨迹</th><th>核查</th></tr></thead><tbody>';
  m.outcomes.forEach((o, i) => {
    const rowClass = m.conflict ? 'conflict-row' : 'agreement-row';
    html += `<tr class="${rowClass}">
      <td><b>${esc(o.versionLabel)}</b><br><span class="hint">${esc(o.version)} · ${esc(o.revision)}${o.current ? ' · 当前默认' : ''}</span></td>
      <td class="sel-cell">${esc(o.selected || '∅')}<div class="hint">${esc(o.selectedName || '')}</div></td>
      <td><span class="lvl-badge lvl-${esc(o.winningLevel || 'default')}">${esc(LEVEL_TEXT[o.winningLevel] || o.winningLevel || '—')}</span>
        <div><code>${esc(o.winningCandidate || '—')}</code></div></td>
      <td>${o.hasReport ? '已规范化' : 'v1 兼容解析'}</td>
      <td>${o.traceCount} 步</td>
      <td><button class="btn small" type="button" data-matrix-detail="${i}">查看轨迹</button></td>
    </tr>`;
    html += `<tr class="matrix-detail" id="matrix-detail-${i}"><td colspan="6"><pre>${esc(formatTrace(job.results?.[i]))}</pre></td></tr>`;
  });
  html += '</tbody></table></div>';
  const divergences = (m.pairs || []).filter((p) => p.divergent);
  if (divergences.length) {
    html += '<div class="sub-h">两两版本比对（冲突可核查）</div><div class="tag-chip-row">';
    for (const p of divergences) {
      html += `<span class="tag-chip" style="background:var(--conflict-soft);border-color:#f3c98b;color:var(--conflict)">
        ${esc(p.a)} vs ${esc(p.b)}：${esc(p.kind === 'selection' ? '选择不同' : '层级不同')}</span>`;
    }
    html += '</div>';
  }
  $('matrixBody').innerHTML = html;
  $('matrixBody').querySelectorAll('[data-matrix-detail]').forEach((btn) => {
    btn.addEventListener('click', () => {
      const row = $(`matrix-detail-${btn.dataset.matrixDetail}`);
      row.classList.toggle('open');
      btn.textContent = row.classList.contains('open') ? '收起轨迹' : '查看轨迹';
    });
  });
}

function formatTrace(result) {
  if (!result) return '';
  const lines = [`# ${result.versionLabel} (${result.version}) profile=${result.profile}`,
    `# selected=${result.selected} source=${result.source} auto=${result.autoSelected || ''}`];
  (result.trace || []).forEach((s, i) => {
    lines.push(`${String(i + 1).padStart(2, ' ')}. [${s.level}] ${s.raw || ''} q=${s.q ?? ''} -> ${s.candidate} ${s.selected ? '✓ SELECTED' : s.matched ? 'matched' : 'miss'} | ${s.reason || ''}`);
  });
  if (result.report) {
    lines.push(`# report: input=${result.report.inputEntries} effective=${result.report.effectiveEntries} fixes=${result.report.weightFixes?.length || 0} duplicates=${result.report.duplicates?.length || 0}`);
  }
  (result.warnings || []).forEach((w) => lines.push(`# warning: ${w}`));
  return lines.join('\n');
}
async function loadGitOverview() {
  const body = $('gitBody');
  body.innerHTML = '<div class="loading">读取 Git 场景…</div>';
  let resp;
  try {
    resp = await api('/api/git/overview');
  } catch (cause) {
    body.innerHTML = `<div class="matrix-note conflict">Git 版本核查不可用：${esc(cause.message || cause)}。
      引擎版本结果与冲突并列仍可使用。</div>`;
    return null;
  }
  if (!resp.ok || !resp.body?.ok) {
    body.innerHTML = `<div class="matrix-note conflict">Git 版本核查不可用：${esc(resp.body?.error?.message || resp.status)}。
      引擎版本结果与冲突并列仍可使用。</div>`;
    return null;
  }
  state.gitOverview = resp.body.data;
  renderGitOverview(state.gitOverview);
  return state.gitOverview;
}

function renderGitOverview(ov) {
  const body = $('gitBody');
  if (!ov.available) {
    body.innerHTML = `<p class="muted">${esc(ov.message || 'Git 仓库不可用')}</p>`;
    return;
  }
  const baseSha = ov.baseline?.sha || '3d9d462';
  let html = `<div class="git-head">
    <div>仓库：<code>${esc(ov.root)}</code></div>
    <div class="git-ref-line">HEAD：${esc(shortSha(ov.head?.sha))} ${esc(ov.head?.subject || '')}</div>
    <div>场景：基线 <code>${esc(shortSha(baseSha))}</code> 之后有 <b>两处同时改动</b>（A 地区变体链 / B 权重规范化）；
      恢复旧版本前必须逐项比对后续提交。</div>
  </div><div class="commit-grid">`;

  html += commitCard({
    cls: 'base', title: 'v1 基线语言协商引擎', sha: ov.baseline?.sha, ref: '3d9d462',
    subject: ov.baseline?.subject, meta: `${ov.baseline?.author || ''} · ${ov.baseline?.date || ''}`,
    files: ['internal/negotiate/{types,tag,parse,catalog,fallback,engine}.go'],
    actions: `<button class="btn small" type="button" data-compare-base="${esc(baseSha)}" data-compare-head="${esc(baseSha)}">查看基线</button>`,
  });

  for (const ch of ov.changes || []) {
    const key = ch.tip?.sha || ch.branch;
    const checked = !!state.compareChecked[key];
    html += `<div class="commit-card ${ch.id === 'A' ? 'change-a' : 'change-b'}">
      <div class="cc-title">并行改动 ${ch.id} · ${esc(ch.title)}</div>
      <div class="cc-sha">${esc(ch.branch)} → ${esc(shortSha(ch.tip?.sha))} ${checked ? '· <span style="color:#067647">已比对 ✓</span>' : ''}</div>
      <div class="cc-meta">${esc(ch.tip?.subject || '')}<br>${esc(ch.tip?.author || '')} · ${esc(ch.tip?.date || '')}</div>
      <div class="cc-files">${(ch.files || []).map((f) => `${esc(f.path)} <span style="color:#067647">+${f.added}</span>/<span style="color:#b42318">-${f.removed}</span>`).join('<br>')}</div>
      <div class="cc-actions">
        <button class="btn small primary" type="button" data-compare-base="${esc(baseSha)}" data-compare-head="${esc(ch.tip?.sha || ch.branch)}" data-mark="${esc(key)}">比对后续提交 ${ch.id}</button>
        <button class="btn small ghost" type="button" data-run-version="${ch.id === 'A' ? 'v2-region' : 'v2-normalize'}">在模拟器中查看此版本</button>
      </div>
    </div>`;
  }

  if (ov.restore) {
    html += `<div class="commit-card restore">
      <div class="cc-title">旧版本恢复分支（核查台产物）</div>
      <div class="cc-sha">${esc(ov.restore.branch)} → ${esc(shortSha(ov.restore.commit?.sha))}</div>
      <div class="cc-meta">${esc(ov.restore.commit?.subject || '')}</div>
      <div class="cc-files">恢复目标 ${esc(ov.restore.target)}；已记录比对提交 ${(ov.restore.compared || []).join(', ')}</div>
      <div class="cc-actions"><button class="btn small" type="button" data-compare-base="${esc(baseSha)}" data-compare-head="${esc(ov.restore.commit?.sha || ov.restore.branch)}">查看恢复提交</button></div>
    </div>`;
  }
  html += '</div>';

  const tips = (ov.changes || []).map((ch) => ch.tip?.sha).filter(Boolean);
  const allChecked = tips.length === 2 && tips.every((sha) => state.compareChecked[sha]);
  html += `<div class="gate-box ${allChecked ? 'ready' : ''}" id="restoreGate">
    <div class="gate-status">恢复闸门：${allChecked ? '两处后续提交均已比对，可以恢复旧版本' : '需先打开并逐项比对 A、B 两个后续提交'}</div>
    <div class="tag-chip-row" style="margin-bottom:10px">
      ${tips.map((sha, i) => `<label class="compare-check ${state.compareChecked[sha] ? 'checked' : ''}" style="flex:1;min-width:220px">
        <input type="checkbox" ${state.compareChecked[sha] ? 'checked' : ''} disabled>
        <span>改动 ${i === 0 ? 'A' : 'B'} <code>${esc(shortSha(sha))}</code> ${state.compareChecked[sha] ? '— 已比对确认' : '— 待比对'}</span></label>`).join('')}
    </div>
    <button class="btn warn" id="restoreBtn" type="button" ${allChecked ? '' : 'disabled'}>恢复语言协商旧版本 v1（隔离工作树）</button>
    <div id="restoreResult"></div>
  </div>`;
  body.innerHTML = html;

  body.querySelectorAll('[data-compare-base]').forEach((btn) => {
    btn.addEventListener('click', () => openCompare(btn.dataset.compareBase, btn.dataset.compareHead, btn.dataset.mark || null));
  });
  body.querySelectorAll('[data-run-version]').forEach((btn) => {
    btn.addEventListener('click', () => {
      state.version = btn.dataset.runVersion;
      renderVersionCards();
      runNegotiate();
      document.querySelector('.results').scrollIntoView({ behavior: 'smooth', block: 'start' });
    });
  });
  const restoreBtn = $('restoreBtn');
  if (restoreBtn) restoreBtn.addEventListener('click', restoreOldVersion);
}

function commitCard(c) {
  return `<div class="commit-card ${c.cls}">
    <div class="cc-title">${esc(c.title)}</div>
    <div class="cc-sha">${esc(c.ref)} → ${esc(shortSha(c.sha))}</div>
    <div class="cc-meta">${esc(c.subject || '')}<br>${esc(c.meta || '')}</div>
    <div class="cc-files">${(c.files || []).join('<br>')}</div>
    <div class="cc-actions">${c.actions || ''}</div></div>`;
}

async function openCompare(base, head, markKey) {
  const modal = $('diffModal');
  $('diffTitle').textContent = `提交比对 ${shortSha(base)} → ${shortSha(head)}`;
  $('diffBody').innerHTML = '<div class="loading">加载 diff…</div>';
  $('diffFooter').innerHTML = '<button class="btn ghost" data-close="1" type="button">关闭</button>';
  modal.classList.remove('hidden');
  let resp;
  try {
    resp = await api(`/api/git/compare?base=${encodeURIComponent(base)}&head=${encodeURIComponent(head)}`);
  } catch (cause) {
    $('diffBody').innerHTML = `<div class="matrix-note conflict">比对请求失败：${esc(cause.message || cause)}</div>`;
    return;
  }
  if (!resp.ok || !resp.body?.ok) {
    $('diffBody').innerHTML = `<div class="matrix-note conflict">比对失败：${esc(resp.body?.error?.message || resp.status)}</div>`;
    return;
  }
  const cmp = resp.body.data;
  let html = `<div class="diff-stat"><span>${esc(cmp.head.subject || '')}</span>
    <span class="add">+${cmp.insertions}</span><span class="del">-${cmp.deletions}</span></div>`;
  html += '<div class="tag-chip-row" style="margin-bottom:10px">' +
    (cmp.files || []).map((f) => `<span class="tag-chip" style="background:#f8f9fd;border-color:var(--line);color:var(--ink)">${esc(f.status)} ${esc(f.path)} +${f.added}/-${f.removed}</span>`).join('') + '</div>';
  html += `<pre class="diff-pre">${colorDiff(cmp.diff)}</pre>`;
  $('diffBody').innerHTML = html;
  if (markKey) {
    $('diffFooter').innerHTML = `
      <label class="compare-check" style="border:none;padding:0"><input type="checkbox" id="diffConfirm">
        <span>我已逐项审阅该提交的全部改动（${esc(shortSha(markKey))}）</span></label>
      <button class="btn primary" id="diffMark" type="button">确认已比对并解锁恢复</button>`;
    $('diffMark').addEventListener('click', () => {
      if (!$('diffConfirm').checked) {
        $('diffConfirm').closest('label').style.borderColor = 'var(--danger)';
        return;
      }
      state.compareChecked[markKey] = true;
      modal.classList.add('hidden');
      if (state.gitOverview) renderGitOverview(state.gitOverview);
    });
  }
}

function colorDiff(diff) {
  return String(diff).split('\n').map((rawLine) => {
    const line = esc(rawLine);
    if (rawLine.startsWith('@@')) return `<span class="d-hunk">${line}</span>`;
    if (rawLine.startsWith('+') && !rawLine.startsWith('+++')) return `<span class="d-add">${line}</span>`;
    if (rawLine.startsWith('-') && !rawLine.startsWith('---')) return `<span class="d-del">${line}</span>`;
    return line;
  }).join('\n');
}

async function restoreOldVersion() {
  const ov = state.gitOverview;
  const tips = (ov?.changes || []).map((ch) => ch.tip?.sha).filter(Boolean);
  if (tips.length !== 2 || !tips.every((sha) => state.compareChecked[sha])) {
    showFaultBanner('err', '<strong>恢复被闸门拦截</strong><div>请先在版本核查台逐项比对 A、B 两个后续提交。</div>');
    return;
  }
  const resultBox = $('restoreResult');
  if (resultBox) resultBox.innerHTML = '<div class="loading">正在隔离工作树中恢复 v1 旧版本…</div>';
  let resp;
  try {
    resp = await api('/api/git/restore', {
      method: 'POST',
      body: JSON.stringify({ target: '3d9d462', compared: tips, note: '浏览器版本核查台触发' }),
    });
  } catch (cause) {
    if (resultBox) resultBox.innerHTML = `<div class="matrix-note conflict">恢复请求失败：${esc(cause.message || cause)}</div>`;
    return;
  }
  if (!resp.ok || !resp.body?.ok) {
    if (resultBox) resultBox.innerHTML = `<div class="matrix-note conflict">恢复失败：${esc(resp.body?.error?.message || resp.status)}
      ${resp.body?.data?.missing?.length ? '<br>未比对：' + resp.body.data.missing.map((m) => esc(m.sha)).join(', ') : ''}</div>`;
    return;
  }
  const r = resp.body.data;
  const successHtml = `<div class="restore-result">
      <b>旧版本已在隔离工作树恢复（主工作树未改动）</b>
      <code>分支：${esc(r.branch)}</code>
      <code>工作树：${esc(r.worktreePath)}</code>
      <code>恢复目标：${esc(r.targetShort)} · 核查提交：${esc(shortSha(r.markerCommit))}</code>
      <code>核查清单：${esc(r.checklistPath)}</code></div>`;
  await loadGitOverview();
  const newBox = $('restoreResult');
  if (newBox) newBox.innerHTML = successHtml;
  startRefresh();
  $('refreshBtn')?.closest('.card')?.scrollIntoView({ behavior: 'smooth', block: 'start' });
}

function bindEvents() {
  $('prefText').value = state.text;
  $('prefText').addEventListener('input', debounce((e) => {
    state.text = e.target.value;
    $('prefHint').textContent = `已输入 ${state.text.length} 字符；停顿后自动重新协商`;
    runNegotiate();
  }, 300));
  document.querySelectorAll('[data-scenario]').forEach((btn) => {
    btn.addEventListener('click', () => {
      const sc = SCENARIOS[btn.dataset.scenario];
      state.text = sc.text;
      state.available = [...sc.available];
      state.override = '';
      $('prefText').value = state.text;
      $('overrideSelect').value = '';
      syncPresetActive();
      renderCatalog();
      updateOverrideState();
      runNegotiate();
    });
  });
  $('clearPref').addEventListener('click', () => {
    state.text = '';
    $('prefText').value = '';
    runNegotiate();
  });
  $('addCustom').addEventListener('click', addCustomTag);
  $('customTag').addEventListener('keydown', (e) => { if (e.key === 'Enter') addCustomTag(); });
  $('catalogGrid').addEventListener('change', (e) => {
    const tag = e.target.dataset?.tag;
    if (!tag) return;
    if (e.target.checked) state.available.push(tag);
    else state.available = state.available.filter((t) => t !== tag);
    syncPresetActive();
    renderCatalog();
    runNegotiate();
  });
  $('availableChips').addEventListener('click', (e) => {
    const tag = e.target.closest('[data-remove]')?.dataset.remove;
    if (!tag) return;
    state.available = state.available.filter((t) => t !== tag);
    if (state.override === tag) { state.override = ''; }
    syncPresetActive();
    renderCatalog();
    updateOverrideState();
    runNegotiate();
  });
  $('versionList').addEventListener('click', (e) => {
    const card = e.target.closest('.version-card');
    if (!card) return;
    state.version = card.dataset.version;
    renderVersionCards();
    runNegotiate();
  });
  $('applyOverride').addEventListener('click', () => {
    state.override = $('overrideSelect').value;
    updateOverrideState();
    runNegotiate();
  });
  $('revokeOverride').addEventListener('click', () => {
    state.override = '';
    $('overrideSelect').value = '';
    updateOverrideState();
    runNegotiate();
  });
  $('faultEnabled').addEventListener('change', (e) => { state.fault = e.target.checked; });
  $('faultMode').addEventListener('change', (e) => { state.faultMode = e.target.value; });
  $('retryBtn').addEventListener('click', () => runNegotiate());
  $('faultOffRetry').addEventListener('click', () => {
    state.fault = false;
    $('faultEnabled').checked = false;
    runNegotiate();
  });
  $('refreshBtn').addEventListener('click', startRefresh);
  $('gitReload').addEventListener('click', loadGitOverview);
  $('diffClose').addEventListener('click', () => $('diffModal').classList.add('hidden'));
  $('diffModal').addEventListener('click', (e) => {
    if (e.target.dataset.close === '1') $('diffModal').classList.add('hidden');
  });
  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') $('diffModal').classList.add('hidden');
  });
}

function addCustomTag() {
  const input = $('customTag');
  const canonical = Mirror.parseTag(input.value).string();
  if (!canonical) {
    input.focus();
    return;
  }
  if (!state.available.includes(canonical)) state.available.push(canonical);
  input.value = '';
  syncPresetActive();
  renderCatalog();
  runNegotiate();
}

async function init() {
  bindEvents();
  renderVersionCards();
  updateOverrideState();
  try {
    const catResp = await api('/api/catalog');
    if (catResp.ok && catResp.body?.ok) {
      state.catalog = catResp.body.data;
      state.levelLabels = state.catalog.levelLabels || {};
    }
    const verResp = await api('/api/versions');
    if (verResp.ok && verResp.body?.ok && Array.isArray(verResp.body.data?.versions)) {
      state.versions = verResp.body.data.versions;
    }
  } catch { /* mirror constants remain available */ }
  renderCatalog();
  renderVersionCards();
  const health = await api('/api/health').catch(() => null);
  if (health?.ok && health.body?.ok) {
    setServiceStatus('ok', 'Go 服务已连接');
  } else {
    setServiceStatus('err', 'Go 服务未连接（镜像模式）');
  }
  runNegotiate();
  loadGitOverview();
}

init();

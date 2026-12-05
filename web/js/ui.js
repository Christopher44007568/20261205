import { escapeHTML } from "./render.js";

const TYPE_LABELS = {
  truncation: "文本截断",
  "action-overlap": "可操作区域重叠",
  "action-unclickable": "按钮不可点击",
};

export function renderApp(view) {
  if (view.state === "loading") {
    return `<div class="boot-screen">
      <div class="boot-mark">溢出</div>
      <h1>正在载入本地组件与语言资源</h1>
      <p>${escapeHTML(view.notice || "准备隔离测量画布…")}</p>
    </div>`;
  }
  if (view.state === "closed") {
    return `<div class="closed-screen">
      <div class="closed-card">
        <span class="eyebrow">MODULE CLOSED</span>
        <h1>界面文案溢出压力测试模块已关闭</h1>
        <p>再次进入会建立全新的运行身份，不复用上一轮的测量结果。</p>
        ${view.lastRunId ? `<code class="identity">上一轮 ${escapeHTML(view.lastRunId)}</code>` : ""}
        <button class="button primary" data-ui="reenter">重新进入压力测试</button>
      </div>
    </div>`;
  }
  if (view.state === "error") {
    return `<div class="boot-screen error-screen">
      <div class="boot-mark">!</div>
      <h1>压力测试台无法启动</h1>
      <p>${escapeHTML(view.notice)}</p>
      <button class="button" data-ui="retry">重试</button>
    </div>`;
  }
  return renderWorkspace(view);
}

function renderWorkspace(view) {
  const sample = view.selectedSample;
  if (!sample) return `<div class="boot-screen"><p>样例目录为空。</p></div>`;
  const activeResult = view.results.get(view.activeLocale);
  const totals = view.totals;
  return `
  <div class="shell">
    <header class="topbar">
      <div class="brand">
        <span class="brand-mark">溢</span>
        <div>
          <p class="eyebrow">UI COPY STRESS LAB</p>
          <h1>界面文案溢出压力测试台</h1>
        </div>
      </div>
      <div class="top-actions">
        <span class="run-chip" title="当前模块运行身份">
          运行 <code>${escapeHTML(shortID(view.runId))}</code>
        </span>
        <button class="icon-button" data-ui="close" title="关闭模块">关闭</button>
      </div>
    </header>

    <main class="workspace">
      <aside class="sidebar">
        <section class="panel">
          <div class="panel-head">
            <h2>本地组件样例</h2>
            <span class="revision">r${sample.revision}</span>
          </div>
          ${renderSamplePicker(view)}
          <p class="sample-description">${escapeHTML(sample.description)}</p>
          <div class="viewport-grid">
            <label>视口宽度
              <select id="width-select" data-ui="width">
                ${[320, 360, 390, 480].map((width) =>
                  `<option value="${width}" ${view.viewport.width === width ? "selected" : ""}>${width}px</option>`,
                ).join("")}
              </select>
            </label>
            <label>字体缩放
              <select data-ui="font-scale">
                ${[1, 1.5, 2].map((scale) =>
                  `<option value="${scale}" ${view.viewport.fontScale === scale ? "selected" : ""}>${Math.round(scale * 100)}%</option>`,
                ).join("")}
              </select>
            </label>
          </div>
          <div class="viewport-note ${view.viewport.width === 320 && view.viewport.fontScale === 2 ? "is-target" : ""}">
            ${view.viewport.width === 320 && view.viewport.fontScale === 2
              ? "当前为 320px / 200% 目标压力条件"
              : "可切换到 320px / 200% 目标压力条件"}
          </div>
          <button class="button primary wide" data-ui="run-all" ${view.busy ? "disabled" : ""}>
            ${view.busy ? "正在测量…" : "重测全部语言"}
          </button>
        </section>

        <section class="panel">
          <div class="panel-head">
            <h2>语言结果</h2>
            <span class="meta">${view.results.size}/${view.locales.length} 已测</span>
          </div>
          <div class="locale-list">
            ${view.locales.map((locale) => renderLocaleCard(view, locale)).join("")}
          </div>
        </section>

        <section class="panel evidence-policy">
          <div class="panel-head">
            <h2>证据规则</h2>
            <span class="meta">measurement first</span>
          </div>
          <p>所有警告都展示实测矩形、尺寸差或命中栈。可滚动区域只记说明，不误报为截断。</p>
          ${view.lastInvalidation ? `<p class="invalidation">已清空 ${view.lastInvalidation.cleared} 条旧结果（${invalidationLabel(view.lastInvalidation.reason)}）</p>` : ""}
        </section>

        <details class="panel editor-panel" ${view.editorOpen ? "open" : ""}>
          <summary>编辑样例 HTML <span class="meta">内容变更即失效</span></summary>
          <textarea id="sample-editor" spellcheck="false" aria-label="样例 HTML">${escapeHTML(view.editorValue)}</textarea>
          <div class="editor-actions">
            <span class="dirty-state">${view.editorDirty ? "有未应用修改" : "当前内容已保存"}</span>
            <button class="button" data-ui="apply-sample" ${view.editorDirty && !view.busy ? "" : "disabled"}>应用修改</button>
          </div>
        </details>
      </aside>

      <section class="stage">
        <div class="stage-head">
          <div>
            <p class="eyebrow">ISOLATED FIXTURE</p>
            <h2>${escapeHTML(localizedLabel(view, view.activeLocale))} · ${escapeHTML(sample.name)}</h2>
          </div>
          <div class="instance-pill">
            ${activeResult
              ? `服务实例 <code>${escapeHTML(activeResult.serviceInstanceId)}</code>`
              : "尚未取得该语言的服务实例"}
          </div>
        </div>

        <div class="summary-strip">
          ${summaryCard("截断", totals.truncation, "danger")}
          ${summaryCard("区域重叠", totals.actionOverlap, "amber")}
          ${summaryCard("不可点击", totals.unclickable, "violet")}
          ${summaryCard("滚动说明", totals.explainedScroll, "info")}
        </div>

        <div class="stage-content">
          <div class="preview-column">
            <div class="preview-label">
              <span>320px 隔离画布</span>
              <span>${Math.round(view.viewport.fontScale * 100)}% 字体</span>
            </div>
            <div class="device-shell" style="width:${view.viewport.width + 20}px">
              <div class="device-bar"></div>
              <iframe id="preview-frame" class="preview-frame"
                width="${view.viewport.width}" height="${view.viewport.height}"
                title="当前语言组件预览"></iframe>
            </div>
            <p class="preview-caption">预览与测量均来自服务端返回的独立实例；预览内容不是注入到组件中的检测逻辑。</p>
          </div>
          <div class="result-column">
            ${renderDetail(view, activeResult)}
          </div>
        </div>
      </section>
    </main>
    <div id="notice" class="notice ${view.noticeKind || ""}" role="status">${escapeHTML(view.notice || "")}</div>
  </div>`;
}

function renderSamplePicker(view) {
  return `<label class="field-label" for="sample-select">选择样例</label>
    <select id="sample-select" data-ui="sample" ${view.busy ? "disabled" : ""}>
      ${view.samples.map((sample) => `
        <option value="${escapeHTML(sample.id)}" ${sample.id === view.selectedSample.id ? "selected" : ""}>
          ${escapeHTML(sample.name)}
        </option>`).join("")}
    </select>`;
}

function renderLocaleCard(view, locale) {
  const result = view.results.get(locale.id);
  const active = view.activeLocale === locale.id;
  const busy = view.busyLocales.has(locale.id);
  const summary = result?.summary;
  return `<div class="locale-card ${active ? "active" : ""}" data-ui="select-locale" data-locale="${escapeHTML(locale.id)}" role="button" tabindex="0">
    <div class="locale-main">
      <span class="locale-name">${escapeHTML(locale.label)}</span>
      <span class="locale-tag">${escapeHTML(locale.tag)}</span>
    </div>
    <div class="locale-counts">
      ${result
        ? `<span class="${summary.truncation ? "bad" : "good"}">截 ${summary.truncation}</span>
           <span class="${summary.actionOverlap ? "bad" : "good"}">叠 ${summary.actionOverlap}</span>
           <span class="${summary.unclickable ? "bad" : "good"}">点 ${summary.unclickable}</span>`
        : `<span class="muted">未测量</span>`}
    </div>
    <div class="locale-footer">
      <span>${result ? `实例 ${escapeHTML(shortID(result.serviceInstanceId, 10))}` : escapeHTML(locale.reading)}</span>
      <button class="mini-button" data-ui="run-locale" data-locale="${escapeHTML(locale.id)}" ${view.busy ? "disabled" : ""}>
        ${busy ? "测量中…" : "只复测"}
      </button>
    </div>
  </div>`;
}

function renderDetail(view, result) {
  if (!result) {
    return `<div class="empty-detail">
      <span class="empty-number">01</span>
      <h2>这个语言还没有测量结果</h2>
      <p>点击左侧“只复测”只更新该语言；其他语言已有结果会保持原样。</p>
      <button class="button primary" data-ui="run-locale" data-locale="${escapeHTML(view.activeLocale)}">
        测量 ${escapeHTML(localizedLabel(view, view.activeLocale))}
      </button>
    </div>`;
  }
  const current = view.session.isEvidenceCurrent(result);
  const warningFindings = result.findings;
  return `<div class="detail-head">
    <div>
      <span class="status-badge ${current ? "fresh" : "stale"}">${current ? "测量证据有效" : "测量证据已过期"}</span>
      <p class="meta">${escapeHTML(result.checkedAt)} · 服务实例 ${escapeHTML(result.serviceInstanceId)}</p>
    </div>
    <button class="button" data-ui="run-locale" data-locale="${escapeHTML(result.locale)}" ${view.busy ? "disabled" : ""}>复测此语言</button>
  </div>
  <div class="evidence-overview">
    <span>扫描 ${result.checkedTextBlocks} 个文本块 / ${result.checkedActions} 个操作点</span>
    <span>${result.summary.warnings} 条警告均有测量证据</span>
  </div>
  ${warningFindings.length
    ? `<div class="finding-list">${warningFindings.map((finding) => renderFinding(finding, result)).join("")}</div>`
    : `<div class="clean-result"><span>✓</span><div><h3>未发现截断、重叠或不可点击</h3><p>该语言在当前视口下通过测量。</p></div></div>`}
  ${result.notes.length
    ? `<section class="note-section">
        <h3>说明而非误报</h3>
        ${result.notes.map((note) => renderNote(note)).join("")}
      </section>`
    : ""}`;
}

function renderFinding(finding, result) {
  const label = TYPE_LABELS[finding.type] || finding.type;
  const evidence = finding.evidence;
  const measures = evidence?.measurements || [];
  return `<article class="finding ${finding.type}">
    <div class="finding-top">
      <span class="finding-type">${escapeHTML(label)}</span>
      <span class="finding-locale">${escapeHTML(result.locale)}</span>
    </div>
    <h3>${escapeHTML(finding.title)}</h3>
    <p>${escapeHTML(finding.message)}</p>
    ${evidence
      ? `<div class="evidence-box">
          <div class="evidence-title">MEASUREMENT EVIDENCE</div>
          ${evidence.measurements
            ? `<ul>${evidence.measurements.map((item) => `<li>${escapeHTML(item)}</li>`).join("")}</ul>`
            : `<pre>${escapeHTML(JSON.stringify(evidence, null, 2))}</pre>`}
          ${evidence.rect || evidence.actionRect || evidence.rectA
            ? `<code>${escapeHTML(rectDigest(evidence))}</code>`
            : ""}
        </div>`
      : ""}
    ${measures.length ? "" : `<span class="missing-evidence">证据缺失</span>`}
  </article>`;
}

function renderNote(note) {
  const evidence = note.evidence || {};
  return `<article class="scroll-note">
    <span class="note-icon">↕</span>
    <div>
      <h4>${note.type === "scroll-explained" ? "真实滚动说明" : "未裁剪溢出"}</h4>
      <p>${escapeHTML(note.message)}</p>
      ${evidence.measurements
        ? `<ul>${evidence.measurements.map((item) => `<li>${escapeHTML(item)}</li>`).join("")}</ul>`
        : ""}
    </div>
  </article>`;
}

function summaryCard(label, count, tone) {
  return `<div class="summary-card ${tone}">
    <span class="summary-value">${count}</span>
    <span class="summary-label">${label}</span>
  </div>`;
}

function rectDigest(evidence) {
  const rect = evidence.rect || evidence.actionRect || evidence.rectA;
  const intersection = evidence.intersection
    ? ` ∩ ${evidence.intersection.width}×${evidence.intersection.height}`
    : "";
  return `${rect.left},${rect.top} · ${rect.width}×${rect.height}${intersection}`;
}

function localizedLabel(view, localeID) {
  return view.locales.find((locale) => locale.id === localeID)?.label || localeID;
}

function invalidationLabel(reason) {
  return {
    "sample-switched": "切换样例",
    "viewport-changed": "视口参数变化",
    "sample-edited": "样例内容修改",
    "run-error": "执行失败",
  }[reason] || reason;
}

function shortID(value, length = 12) {
  const text = String(value || "");
  return text.length > length ? text.slice(0, length) : text;
}

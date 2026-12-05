import { escapeHTML, riskMeta, shortHash, summarizeTotals } from './core.js';

export function fontOptions(fonts, selectedId) {
  return fonts.map((font) => {
    const selected = font.id === selectedId ? ' selected' : '';
    const suffix = font.role === 'broken-fixture' ? '（加载失败夹具）' : '';
    return `<option value="${escapeHTML(font.id)}"${selected}>${escapeHTML(font.name)}${suffix} · ${escapeHTML(font.id)}</option>`;
  }).join('');
}

export function cardShell(language, fonts) {
  const defaultPrimary = language.candidateIds[0] ?? '';
  return `
  <article class="lang-card" data-lang-id="${escapeHTML(language.id)}">
    <header class="card-head">
      <div class="card-title">
        <h2>${escapeHTML(language.label)} <span class="native-label">${escapeHTML(language.nativeLabel)}</span></h2>
        <p class="card-subtitle">${escapeHTML(language.script)} · <span data-card-status>等待 Go 数据服务结果</span></p>
      </div>
      <div class="card-controls">
        <label class="select-field">
          <span>替换首选字体</span>
          <select data-font-select aria-label="替换 ${escapeHTML(language.label)} 的首选字体">
            ${fontOptions(fonts, defaultPrimary)}
          </select>
        </label>
        <button type="button" class="btn btn-secondary btn-sm" data-action="recheck-language">重算该语言</button>
        <button type="button" class="btn btn-ghost btn-sm" data-action="reset-language">恢复清单</button>
      </div>
    </header>

    <section class="input-context">
      <label for="text-${escapeHTML(language.id)}">测试字符串上下文（切换字体不会清空）</label>
      <textarea id="text-${escapeHTML(language.id)}" data-text rows="2" spellcheck="false">${escapeHTML(language.text)}</textarea>
    </section>

    <div class="card-grid">
      <section class="panel candidate-panel" aria-labelledby="candidate-title-${escapeHTML(language.id)}">
        <h3 id="candidate-title-${escapeHTML(language.id)}">字体候选 <span class="section-hint">清单顺序 / 实际承接</span></h3>
        <div data-region="candidates"><div class="loading-box">正在读取字体目录与 cmap…</div></div>
      </section>
      <section class="panel evidence-panel" aria-labelledby="evidence-title-${escapeHTML(language.id)}">
        <h3 id="evidence-title-${escapeHTML(language.id)}">实际缺字证据 <span class="section-hint">二进制表实测</span></h3>
        <div data-region="evidence"><div class="loading-box">正在生成逐字符证据…</div></div>
      </section>
      <section class="panel layout-panel" aria-labelledby="layout-title-${escapeHTML(language.id)}">
        <h3 id="layout-title-${escapeHTML(language.id)}">换字体布局变化 <span class="section-hint">Go 度量 + DOM 实测</span></h3>
        <div data-region="layout"><div class="loading-box">正在计算 advance 宽度与换行…</div></div>
      </section>
    </div>
  </article>`;
}

export function renderSummary(languages, latestProof) {
  const totals = summarizeTotals(languages);
  const cards = [
    { label: '已检查语言', value: totals.languages, tone: 'neutral' },
    { label: '实测缺字字符位', value: totals.missingRunes, tone: totals.missingRunes ? 'error' : 'ok' },
    { label: '后续候选承接', value: totals.fallbackRunes, tone: totals.fallbackRunes ? 'warn' : 'ok' },
    { label: '无法确认字符位', value: totals.unverifiedRunes, tone: totals.unverifiedRunes ? 'unknown' : 'ok' },
    { label: '候选加载失败', value: totals.loadFailures, tone: totals.loadFailures ? 'warn' : 'ok' },
    { label: '落盘运行', value: latestProof ? '已回读' : '等待', tone: latestProof ? 'ok' : 'warn' },
  ];
  return cards.map((card) => `
    <div class="summary-card summary-${card.tone}">
      <span class="summary-value">${escapeHTML(String(card.value))}</span>
      <span class="summary-label">${escapeHTML(card.label)}</span>
    </div>`).join('');
}

export function renderLateRecords(records) {
  if (!records.length) {
    return '<div class="empty-state">暂无迟到结果。可点击“演练迟到结果”观察 1.8 秒旧请求与当前请求的世代守卫。</div>';
  }
  return records.map((record) => {
    const meta = riskMeta(record.riskLevel);
    return `
    <article class="late-record">
      <div class="late-record-head">
        <span class="chip chip-ok">已真实落盘并回读</span>
        <span class="chip chip-unknown">迟到结果</span>
        <strong>${escapeHTML(record.languageLabel || record.languageId)}</strong>
        <span class="chip ${meta.className}">${escapeHTML(meta.label)}</span>
        <time>${escapeHTML(new Date(record.receivedAt).toLocaleTimeString('zh-CN'))}</time>
      </div>
      <div class="late-record-meta">
        <code>run=${escapeHTML(record.runId)}</code>
        <code>sha256=${escapeHTML(shortHash(record.sha256))}</code>
        <code>request=${escapeHTML(record.clientRequestId)}</code>
        <a href="/api/v1/runs/${encodeURIComponent(record.runId)}" target="_blank" rel="noreferrer">查看落盘 JSON</a>
      </div>
      <p class="late-note">${escapeHTML(record.note || '迟到响应未覆盖当前语言卡片；其结构化结果已持久化到运行台账。')}</p>
    </article>`;
  }).join('');
}

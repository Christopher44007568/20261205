import { escapeHTML, shortHash } from './core.js';

export function candidateUsage(result) {
  const usage = new Map();
  for (const glyph of result.glyphs ?? []) {
    if (glyph.resolved?.fontId) {
      usage.set(glyph.resolved.fontId, (usage.get(glyph.resolved.fontId) ?? 0) + 1);
    }
  }
  return usage;
}

export function renderCandidates(result) {
  const usage = candidateUsage(result);
  const chainText = result.effectiveCandidateIds?.map((id) => escapeHTML(id)).join(' → ') ?? '';
  const rows = (result.candidates ?? []).map((candidate) => {
    const used = usage.get(candidate.fontId) ?? 0;
    const scripts = candidate.declaredScripts?.length
      ? candidate.declaredScripts.map((script) => `<span class="tag tag-declared">${escapeHTML(script)}</span>`).join('')
      : '<span class="muted">清单未声明</span>';
    if (!candidate.loaded) {
      return `
      <li class="candidate-row candidate-broken">
        <div class="candidate-row-head">
          <span class="position-badge">#${candidate.position + 1}</span>
          <div class="candidate-name-block">
            <strong>${escapeHTML(candidate.name)}</strong>
            <code>${escapeHTML(candidate.fontId)} · ${escapeHTML(candidate.file)}</code>
          </div>
          <span class="chip chip-error">加载失败</span>
        </div>
        <div class="script-tags">${scripts}</div>
        <p class="error-text">${escapeHTML(candidate.loadError || '字体文件无法加载')}</p>
        <p class="context-preserved">原字体名称、文件路径和测试字符串上下文均保留；覆盖状态为无法确认，不按名称猜测。</p>
      </li>`;
    }
    return `
    <li class="candidate-row candidate-ok">
      <div class="candidate-row-head">
        <span class="position-badge">#${candidate.position + 1}</span>
        <div class="candidate-name-block">
          <strong>${escapeHTML(candidate.name)}</strong>
          <code>${escapeHTML(candidate.fontId)} · ${escapeHTML(candidate.file)}</code>
        </div>
        <span class="chip chip-ok">cmap 已解析</span>
      </div>
      <div class="script-tags">${scripts}<span class="tag tag-usage">实测承接 ${used} 字符位</span></div>
      <div class="candidate-meta">
        <span>内部家族：${escapeHTML(candidate.actualFamily || '未解析')}</span>
        <span>UPM：${candidate.unitsPerEm || '—'}</span>
        <span>sha256：${escapeHTML(shortHash(candidate.sha256))}</span>
      </div>
    </li>`;
  }).join('');

  return `
  <div class="chain-line" title="当前有效候选顺序">有效链：${chainText}</div>
  <ol class="candidate-list">${rows}</ol>
  <p class="panel-footnote">“清单声明脚本”来自 manifest；是否覆盖字符由 Go 解析字体 cmap 后给出证据。</p>`;
}

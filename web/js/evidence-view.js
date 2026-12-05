import { escapeHTML, riskMeta } from './core.js';

function checkChip(check) {
  if (!check.readable) return '<span class="chip chip-unknown">未验证</span>';
  if (check.evidence?.covered) return '<span class="chip chip-ok">有有效字形</span>';
  if (check.evidence?.found) return '<span class="chip chip-error">映射到 .notdef/越界</span>';
  return '<span class="chip chip-error">cmap 无映射</span>';
}

function checkRow(check) {
  const evidence = check.evidence ?? {};
  const glyph = evidence.glyphId !== undefined ? ` glyph=${evidence.glyphId}` : '';
  const table = evidence.format ? ` fmt=${evidence.format} p=${evidence.platformId}/${evidence.encodingId}` : '';
  const detail = check.readable ? evidence.detail : check.error;
  return `
  <li class="check-row">
    <div class="check-head">
      <span class="check-font">${escapeHTML(check.fontName || check.fontId)}</span>
      ${checkChip(check)}
      <code>${escapeHTML(check.fontId)}${escapeHTML(table)}${escapeHTML(glyph)}</code>
    </div>
    <div class="check-detail">${escapeHTML(detail || '无额外证据')}</div>
  </li>`;
}

function groupTable(groups, kind) {
  if (!groups.length) return '';
  const title = kind === 'missing' ? '已确认缺字分组' : '无法确认分组（不猜测）';
  const rowClass = kind === 'missing' ? 'row-missing' : 'row-unverified';
  return `
  <div class="evidence-group-block">
    <h4>${title} <span class="count-badge">${groups.length}</span></h4>
    <div class="table-scroll">
      <table class="evidence-table">
        <thead><tr><th>字符</th><th>码位</th><th>脚本</th><th>出现位置</th><th>候选链实测</th></tr></thead>
        <tbody>
          ${groups.map((group) => `
            <tr class="${rowClass}">
              <td class="glyph-cell" aria-label="字符 ${escapeHTML(group.char)}">${escapeHTML(group.char)}</td>
              <td><code>${escapeHTML(group.codepoint)}</code></td>
              <td>${escapeHTML(group.script)}</td>
              <td><span class="position-list">${group.positions.map((p) => p + 1).join(', ')}</span><br><small>共 ${group.occurrences} 次</small></td>
              <td><ul class="check-list">${(group.checks ?? []).map(checkRow).join('')}</ul></td>
            </tr>`).join('')}
        </tbody>
      </table>
    </div>
  </div>`;
}

function fallbackList(result) {
  const items = result.fallbackEvidence ?? [];
  if (!items.length) return '';
  const shown = items.slice(0, 24);
  const rows = shown.map((glyph) => `
    <li>
      <span class="mini-glyph">${escapeHTML(glyph.char)}</span>
      <code>${escapeHTML(glyph.codepoint)}</code>
      <span>→ ${escapeHTML(glyph.resolved?.fontName || glyph.resolved?.fontId || '未知字体')}</span>
      <span class="muted">glyph ${glyph.resolved?.glyphId ?? '—'}</span>
    </li>`).join('');
  const more = items.length > shown.length ? `<p class="muted">另有 ${items.length - shown.length} 个字符位，完整记录在落盘 JSON 的 glyphs 字段。</p>` : '';
  return `
  <details class="fallback-details">
    <summary>后续候选实际承接证据（${items.length} 字符位）</summary>
    <ul class="fallback-list">${rows}</ul>${more}
  </details>`;
}

function allGlyphDetails(result) {
  const glyphs = result.glyphs ?? [];
  return `
  <details class="all-glyph-details">
    <summary>逐字符 cmap 记录（${glyphs.length}）</summary>
    <div class="table-scroll">
      <table class="glyph-table">
        <thead><tr><th>#</th><th>字符</th><th>码位</th><th>状态</th><th>实际字体</th><th>glyph</th></tr></thead>
        <tbody>
          ${glyphs.map((glyph) => `
            <tr>
              <td>${glyph.index + 1}</td>
              <td class="glyph-cell">${escapeHTML(glyph.char)}</td>
              <td><code>${escapeHTML(glyph.codepoint)}</code></td>
              <td><span class="chip chip-${glyph.status === 'covered' ? 'ok' : glyph.status === 'fallback' ? 'warn' : glyph.status === 'missing' ? 'error' : 'unknown'}">${escapeHTML(glyph.status)}</span></td>
              <td>${escapeHTML(glyph.resolved?.fontName || '—')}</td>
              <td>${glyph.resolved?.glyphId ?? '—'}</td>
            </tr>`).join('')}
        </tbody>
      </table>
    </div>
  </details>`;
}

export function renderEvidence(result) {
  const meta = riskMeta(result.summary?.riskLevel);
  const reasons = (result.summary?.reasons ?? []).map((reason) => `<li>${escapeHTML(reason)}</li>`).join('');
  const hasEvidence = result.missingEvidence?.length || result.unverifiedEvidence?.length;
  return `
  <div class="risk-banner ${meta.className}">
    <div><strong>${escapeHTML(result.summary?.riskLabel || meta.label)}</strong><span>${escapeHTML(result.summary?.coverageStatus || '')}</span></div>
    <div class="risk-counts">
      <span>缺字 <b>${result.summary?.missingRunes ?? 0}</b></span>
      <span>回退 <b>${result.summary?.fallbackRunes ?? 0}</b></span>
      <span>未确认 <b>${result.summary?.unverifiedRunes ?? 0}</b></span>
    </div>
  </div>
  <ul class="reason-list">${reasons}</ul>
  ${groupTable(result.missingEvidence ?? [], 'missing')}
  ${groupTable(result.unverifiedEvidence ?? [], 'unverified')}
  ${!hasEvidence ? '<div class="ok-state">所有已加载候选均给出可解析 cmap 证据；没有已确认缺字分组。</div>' : ''}
  ${fallbackList(result)}
  ${allGlyphDetails(result)}`;
}

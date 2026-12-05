import { escapeHTML, formatSigned } from './core.js';
import { fontStack } from './browser-layout.js';

function chainNames(result, ids) {
  const byId = new Map((result.candidates ?? []).map((candidate) => [candidate.fontId, candidate.name]));
  return (ids ?? []).map((id) => byId.get(id) || id).join(' → ');
}

function metricColumn(title, report) {
  return `
  <div class="metric-column">
    <h4>${escapeHTML(title)}</h4>
    <dl class="metric-list">
      <div><dt>advance 总宽</dt><dd>${report.advanceWidthPx} px</dd></div>
      <div><dt>预估行数</dt><dd>${report.estimatedLines}</dd></div>
      <div><dt>预估高度</dt><dd>${report.estimatedHeightPx} px</dd></div>
      <div><dt>CSS 行高</dt><dd>${report.lineHeightPx} px</dd></div>
      <div><dt>自然行高</dt><dd>${report.naturalLineHeightEm} em</dd></div>
      <div><dt>估算 advance</dt><dd>${report.estimatedAdvanceRunes} 字符</dd></div>
    </dl>
  </div>`;
}

function sampleBlock(kind, title, ids, report, text, result) {
  const stack = fontStack(ids);
  return `
  <figure class="layout-sample-figure">
    <figcaption>${escapeHTML(title)}<span class="chain-caption">${escapeHTML(chainNames(result, ids))}</span></figcaption>
    <div class="layout-sample ${kind === 'current' ? 'layout-sample-current' : ''}"
         data-measure="${kind}"
         style='font-family: ${stack}; font-size: ${report.fontSizePx}px; line-height: ${report.lineHeight};'>${escapeHTML(text)}</div>
    <div class="dom-metric" data-dom-metric="${kind}">等待浏览器字体与布局测量…</div>
  </figure>`;
}

export function renderLayout(result) {
  const diff = result.layoutDiff ?? {};
  const deltaClass = diff.linesChanged || diff.widthChanged ? 'diff-changed' : 'diff-same';
  const baseline = result.baselineLayout ?? {};
  const current = result.currentLayout ?? {};
  const projectedLines = (current.lines ?? []).map((line) => `
    <li><code>${line.widthPx}px</code><span>${escapeHTML(line.text)}</span></li>`).join('');
  return `
  <div class="layout-diff-banner ${deltaClass}">
    <strong>${escapeHTML(diff.summary || '布局差异计算中')}</strong>
    <div class="diff-chips">
      <span class="diff-chip">宽度 ${formatSigned(diff.widthDeltaPx)} px（${formatSigned(diff.widthDeltaPercent)}%）</span>
      <span class="diff-chip">行数 ${formatSigned(diff.linesDelta, 0)}</span>
      <span class="diff-chip">高度 ${formatSigned(diff.heightDeltaPx)} px</span>
    </div>
  </div>
  <div class="metric-grid">
    ${metricColumn('清单基线', baseline)}
    ${metricColumn('当前替换', current)}
  </div>
  <div class="layout-compare">
    ${sampleBlock('baseline', '基线渲染', result.baselineCandidateIds, baseline, result.textUsed, result)}
    ${sampleBlock('current', '替换后渲染', result.effectiveCandidateIds, current, result.textUsed, result)}
  </div>
  <details class="projection-details">
    <summary>Go hmtx 换行投影（容器 ${current.containerWidthPx}px）</summary>
    <ul class="projected-lines">${projectedLines || '<li>无投影行</li>'}</ul>
  </details>
  <p class="panel-footnote">两个样例都保留同一测试字符串；即使字体缺字，文本节点也不会被删除，浏览器会按候选栈继续回退。</p>`;
}

import test from 'node:test';
import assert from 'node:assert/strict';
import { cardShell, renderLateRecords } from './render.js';
import { renderCandidates } from './candidate-view.js';
import { renderEvidence } from './evidence-view.js';
import { renderLayout } from './layout-view.js';

const fonts = [
  { id: 'dejavu-sans', name: 'DejaVu Sans', family: 'DejaVu Sans', file: 'DejaVuSans.ttf', format: 'ttf', role: 'sans', declaredScripts: ['latin'] },
  { id: 'missing-demo', name: '缺失示例字体（加载失败保留条目）', family: 'Missing', file: 'missing.ttf', format: 'ttf', role: 'broken-fixture', declaredScripts: ['zh'] },
];

const language = {
  id: 'zh-Hans', label: '简体中文', nativeLabel: '简体中文', script: 'Han',
  text: '字体回退检查 <script>保持文本</script>', candidateIds: ['dejavu-sans'],
};

test('card shell keeps editable text context and all font choices', () => {
  const html = cardShell(language, fonts);
  assert.match(html, /<textarea[^>]*data-text/);
  assert.ok(html.includes('字体回退检查 &lt;script&gt;保持文本&lt;/script&gt;'));
  assert.ok(html.includes('缺失示例字体（加载失败保留条目）'));
  assert.ok(html.includes('data-font-select'));
  assert.ok(html.includes('data-action="reset-language"'));
});

test('candidate view separates manifest metadata from observed loading state', () => {
  const html = renderCandidates({
    effectiveCandidateIds: ['missing-demo', 'dejavu-sans'],
    candidates: [
      { position: 0, fontId: 'missing-demo', name: fonts[1].name, file: 'missing.ttf', resolvedPath: '/data/fonts/missing.ttf', loaded: false, loadError: 'open missing.ttf: no such file', declaredScripts: ['zh'] },
      { position: 1, fontId: 'dejavu-sans', name: 'DejaVu Sans', file: 'DejaVuSans.ttf', resolvedPath: '/data/fonts/DejaVuSans.ttf', loaded: true, actualFamily: 'DejaVu Sans', unitsPerEm: 2048, sha256: 'abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789', declaredScripts: ['latin'] },
    ],
    glyphs: [{ resolved: { fontId: 'dejavu-sans' } }],
  });
  assert.ok(html.includes('加载失败'));
  assert.ok(html.includes('原字体名称、文件路径和测试字符串上下文均保留'));
  assert.ok(html.includes('实测承接 1 字符位'));
  assert.ok(html.includes('cmap 已解析'));
});

test('evidence view renders observable missing and unverified proof', () => {
  const html = renderEvidence({
    summary: { riskLevel: 'missing_glyph', riskLabel: '存在实测缺字', coverageStatus: 'verified-missing', missingRunes: 1, fallbackRunes: 0, unverifiedRunes: 1, reasons: ['reason one'] },
    missingEvidence: [{
      status: 'missing', char: '🔤', codepoint: 'U+1F524', script: 'Emoji/Pictographic', occurrences: 1, positions: [0],
      checks: [{ fontId: 'dejavu-sans', fontName: 'DejaVu Sans', readable: true, evidence: { covered: false, format: 12, platformId: 3, encodingId: 10, glyphId: 0, detail: 'no mapping' } }],
    }],
    unverifiedEvidence: [{
      status: 'unverified', char: '中', codepoint: 'U+4E2D', script: 'Han', occurrences: 1, positions: [1],
      checks: [{ fontId: 'missing-demo', fontName: '缺失示例字体', readable: false, error: 'file absent', evidence: { detail: 'cannot verify' } }],
    }],
    fallbackEvidence: [], glyphs: [],
  });
  assert.ok(html.includes('U+1F524'));
  assert.ok(html.includes('no mapping'));
  assert.ok(html.includes('file absent'));
  assert.ok(html.includes('无法确认分组（不猜测）'));
});

test('layout view keeps same text in baseline and replacement samples', () => {
  const text = 'Aa 中文字体宽度测试';
  const html = renderLayout({
    textUsed: text,
    baselineCandidateIds: ['dejavu-sans'],
    effectiveCandidateIds: ['dejavu-mono', 'dejavu-sans'],
    candidates: [
      { fontId: 'dejavu-sans', name: 'DejaVu Sans' },
      { fontId: 'dejavu-mono', name: 'DejaVu Sans Mono' },
    ],
    layoutDiff: { summary: '宽度变化 +10.0 px', widthDeltaPx: 10, widthDeltaPercent: 5, linesDelta: 0, heightDeltaPx: 0 },
    baselineLayout: { fontSizePx: 18, containerWidthPx: 520, lineHeight: 1.5, lineHeightPx: 27, advanceWidthPx: 100, estimatedLines: 1, estimatedHeightPx: 27, naturalLineHeightEm: 1.2, estimatedAdvanceRunes: 0, lines: [] },
    currentLayout: { fontSizePx: 18, containerWidthPx: 520, lineHeight: 1.5, lineHeightPx: 27, advanceWidthPx: 110, estimatedLines: 1, estimatedHeightPx: 27, naturalLineHeightEm: 1.2, estimatedAdvanceRunes: 0, lines: [] },
  });
  assert.equal((html.match(new RegExp(text, 'g')) ?? []).length, 2);
  assert.ok(html.includes('data-measure="baseline"'));
  assert.ok(html.includes('data-measure="current"'));
  assert.ok(html.includes('宽度变化 +10.0 px'));
});

test('late records expose persisted artifact link and note', () => {
  const html = renderLateRecords([{
    runId: 'ffr-1', languageId: 'ar', languageLabel: '阿拉伯语', riskLevel: 'fallback_required',
    sha256: 'abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789',
    clientRequestId: 'late-1', receivedAt: '2026-12-05T00:00:00.000Z', note: '迟到结果已归档',
  }]);
  assert.ok(html.includes('/api/v1/runs/ffr-1'));
  assert.ok(html.includes('已真实落盘并回读'));
  assert.ok(html.includes('迟到结果已归档'));
});

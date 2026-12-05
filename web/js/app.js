// Editor controller. One module load = one editor transaction; all listeners
// go through EditorSession and are reclaimed on teardown.

import { api } from './core/api.js';
import { analyzeScene } from './core/analysis.js';
import { clonePolicy, parseImport, SCENARIOS, validatePolicy } from './core/policy.js';
import { EditorSession } from './core/session.js';
import { measureScene, forcedColorsActive } from './dom/measure.js';
import { clearPreviewStyles, renderPreviewStyles } from './dom/ring.js';
import { bindControls } from './dom/controls.js';
import { renderReport, renderThemes, setBanner, setStatus, renderIssues } from './dom/report.js';

const state = {
  applied: null,
  draft: null,
  scenario: 'keyboard',
  forced: forcedColorsActive(),
  session: null,
  destroyed: false,
  open: false,
};

async function boot() {
  if (state.open) return;
  state.open = true;
  state.destroyed = false;
  setBanner('正在连接本地 Go 请求处理器…');
  await api.health();
  const [policyBody, themeBody] = await Promise.all([api.getPolicy(), api.themes()]);
  state.applied = policyBody.policy;
  state.draft = clonePolicy(state.applied);
  renderThemes(themeBody.themes);

  state.session = new EditorSession();
  bindControls({
    session: state.session,
    state,
    onDraftChange: handleDraftChange,
    onScenarioChange: handleScenarioChange,
    onForcedToggle: handleForcedToggle,
    onSystemForcedChange: handleSystemForcedChange,
    onApply: handleApply,
    onReset: handleReset,
    onImport: handleImport,
    onExport: handleExport,
    onClose: closeSession,
  });

  setBanner(
    `编辑事务已开启（监听器计数 0 → ${state.session.listenerCount}）。草稿仅用于预览，生产主题只读。`
  );
  document.getElementById('close-session-btn').hidden = false;
  document.getElementById('reopen-session-btn').hidden = true;
  refresh();
}

function refresh() {
  renderPreviewStyles(state.draft, state.scenario, state.forced);
  const elements = measureScene(document);
  const report = analyzeScene({
    elements,
    policy: state.draft,
    scenario: state.scenario,
    forcedColorsActive: state.forced,
  });
  renderReport(report);
}

function handleDraftChange(nextDraft) {
  state.draft = nextDraft;
  // Immediate local preview; no network write and no production-theme change.
  refresh();
  const issues = validatePolicy(state.draft);
  renderIssues(issues);
  setStatus(issues.length ? '草稿存在校验问题，仍可预览但不能应用。' : '草稿已实时预览，尚未写入本地策略。', issues.length ? 'info' : 'ok');
}

function handleScenarioChange(scenario) {
  state.scenario = scenario;
  refresh();
}

function handleForcedToggle(forced) {
  state.forced = forced;
  refresh();
}

// System high-contrast setting change: recompute with the real media state.
function handleSystemForcedChange(event) {
  state.forced = event.matches;
  document.getElementById('forced-toggle').checked = event.matches;
  setStatus(`检测到系统高对比度设置变化（forced-colors: ${event.matches ? 'active' : 'none'}），已重新计算。`, 'info');
  refresh();
}

async function handleApply() {
  const issues = validatePolicy(state.draft);
  if (issues.length) {
    renderIssues(issues);
    setStatus('应用被拒绝：请先修复草稿中的校验问题。', 'error');
    return;
  }
  try {
    const body = await api.putPolicy(state.draft);
    state.applied = body.policy;
    state.draft = clonePolicy(body.policy);
    setStatus('策略已应用到本地存储（生产主题文件未改动）。', 'ok');
    refresh();
  } catch (err) {
    setStatus(`${err.message}；旧策略保持不变。`, 'error');
    renderIssues(err.issues || []);
    rollbackDraftToApplied();
  }
}

async function handleReset() {
  try {
    const body = await api.resetPolicy();
    state.applied = body.policy;
    state.draft = clonePolicy(body.policy);
    setStatus('已恢复启动时策略。', 'ok');
    refresh();
  } catch (err) {
    setStatus(err.message, 'error');
  }
}

async function handleImport(text) {
  // Client-side gate: never send a document we know is invalid.
  const parsed = parseImport(text);
  if (!parsed.ok) {
    renderIssues(parsed.issues);
    setStatus('导入失败：文档校验未通过，当前策略保持不变。', 'error');
    return;
  }
  try {
    const body = await api.importPolicy(text);
    state.applied = body.policy;
    state.draft = clonePolicy(body.policy);
    renderIssues([]);
    setStatus('策略已原子导入并完整应用。', 'ok');
    refresh();
  } catch (err) {
    // Server-side failure also guarantees the old strategy stays in effect.
    setStatus(`${err.message}`, 'error');
    renderIssues(err.issues || []);
    rollbackDraftToApplied();
  }
}

async function handleExport() {
  await navigator.clipboard.writeText(JSON.stringify(state.draft, null, 2));
  setStatus('当前草稿 JSON 已复制到剪贴板。', 'ok');
}

function rollbackDraftToApplied() {
  state.draft = clonePolicy(state.applied);
  refresh();
}

function teardown() {
  if (state.destroyed) return;
  state.destroyed = true;
  const reclaimed = state.session ? state.session.destroy() : 0;
  clearPreviewStyles();
  setBanner(`编辑事务已结束，已回收 ${reclaimed} 个监听器。可安全关闭或重新进入。`);
}

function closeSession() {
  teardown();
  state.open = false;
  state.session = null;
  document.getElementById('close-session-btn').hidden = true;
  document.getElementById('reopen-session-btn').hidden = false;
  setStatus('编辑事务已结束；重新进入将开启全新事务并重新绑定监听器。', 'info');
}

async function reopenSession() {
  await boot();
  setStatus('已重新进入：新事务开始，旧监听器此前已全部回收。', 'ok');
}

// Re-entering the editor after close starts a brand-new transaction.
window.addEventListener('pagehide', teardown);
// Reopen is bound directly on the element (not the session) so it survives
// teardown and can start the next transaction.
document.getElementById('reopen-session-btn').addEventListener('click', reopenSession);
window.fvEditor = { teardown, getState: () => ({ ...state }), boot, SCENARIOS };

boot().catch((err) => {
  setStatus(`初始化失败：${err.message}`, 'error');
});

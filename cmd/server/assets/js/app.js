// Application controller: state wiring, layout audit loop and user flows.

import {
  createInitialState, setRatio, setPseudoEnabled, clearPseudo,
  importOldData, replayStaging, clearStaging, markCommitted,
  applyServerVersion, setCommits, setParity, setStability,
  exportPayload, stabilityCheck,
} from './state.js';
import { SEED_ENTRIES } from './seed.js';
import { api, ApiError } from './client.js';
import { defaultStorage, loadState, saveState } from './storage.js';
import { renderCatalog, renderAudit, toast, locateControl } from './render.js';
import { buildMockLayout, updateLayoutLabels, collectMeasurements, applyTruncatedMarkers } from './layout.js';
import { buildAuditItems } from './truncation.js';
import { compareEngineResults, diffCommits } from './compare.js';
import {
  renderStaging, renderVersionChrome, fillCompareSelects,
  renderCommitList, renderCompareDiff, clearCompareDiff,
} from './panels.js';
import { render as engineRender } from './engine.js';

const stack = document.getElementById('toastStack');
const driver = defaultStorage();
const loaded = loadState(driver);

let state = createInitialState({ entries: SEED_ENTRIES });
if (loaded.ok && loaded.value) {
  state = createInitialState({
    entries: SEED_ENTRIES,
    ratio: loaded.value.ratio,
    pseudoEnabled: loaded.value.pseudoEnabled,
    staging: loaded.value.staging,
  });
}
let lastAuditItems = [];
let auditFrame = 0;
let saveTimer = 0;

function persist() {
  window.clearTimeout(saveTimer);
  saveTimer = window.setTimeout(() => saveState(driver, state), 150);
}

function apply(next, { save = true } = {}) {
  state = next;
  if (save) persist();
}

function syncControls() {
  document.getElementById('pseudoToggle').checked = state.pseudoEnabled;
  const range = document.getElementById('ratioRange');
  range.value = String(state.ratio);
  document.getElementById('ratioOut').textContent = `${state.ratio.toFixed(2)}×`;
  document.querySelectorAll('.seg-btn').forEach((btn) => {
    btn.setAttribute('aria-pressed', String(Math.abs(Number(btn.dataset.ratio) - state.ratio) < 1e-9));
  });
  document.getElementById('truncFilter').checked = state.ui.truncationFilterOnly;
  document.body.classList.toggle('filter-truncated', state.ui.truncationFilterOnly);
}

function renderAll() {
  const ids = new Set(lastAuditItems.map((i) => i.id));
  renderCatalog(document.getElementById('catalogList'), state, ids);
  renderStaging(state);
  renderVersionChrome(state, state.serverVersion !== null || state._online === true);
  fillCompareSelects(state);
  renderCommitList(state, (v) => runCompare(String(v), document.getElementById('compareB').value || String(v)));
}

function scheduleAudit() {
  window.cancelAnimationFrame(auditFrame);
  auditFrame = window.requestAnimationFrame(runAudit);
}

function runAudit() {
  const controls = collectMeasurements(state);
  lastAuditItems = buildAuditItems(controls);
  const ids = new Set(lastAuditItems.map((i) => i.id));
  applyTruncatedMarkers(ids);
  renderAudit(
    document.getElementById('auditList'),
    document.getElementById('auditEmpty'),
    document.getElementById('truncCount'),
    lastAuditItems,
  );
  renderCatalog(document.getElementById('catalogList'), state, ids);
}

function refreshLayoutAndAudit() {
  updateLayoutLabels(state);
  syncControls();
  renderAll();
  scheduleAudit();
}

// ---------- Server bootstrap ----------
async function bootstrapServer() {
  try {
    const [versionRes, catalogRes, commitsRes] = await Promise.all([
      api.version(), api.catalog(), api.listCommits(),
    ]);
    const v = versionRes.envelope.data;
    const entries = catalogRes.envelope.data.entries;
    const commits = commitsRes.envelope.data.commits;
    state = applyServerVersion({ ...state, entries }, v);
    state = setCommits(state, commits, versionRes.envelope.dataVersion);
    state._online = true;
    buildMockLayout(state);
    syncControls();
    renderAll();
    renderVersionChrome(state, true);
    scheduleAudit();
    if (loaded.corrupt) toast(stack, '本地暂存数据损坏，已隔离并重置；服务数据正常。', 'warn', 5000);
  } catch (err) {
    state._online = false;
    renderVersionChrome(state, false);
    toast(stack, `Go 数据服务不可用（${err.message}），已使用内置种子；版本比较与提交不可用。`, 'warn', 6000);
  }
}

// ---------- Ratio / mode controls ----------
document.getElementById('pseudoToggle').addEventListener('change', (e) => {
  apply(setPseudoEnabled(state, e.target.checked));
  refreshLayoutAndAudit();
});

document.getElementById('ratioSeg').addEventListener('click', (e) => {
  const btn = e.target.closest('.seg-btn');
  if (!btn) return;
  apply(setRatio(state, Number(btn.dataset.ratio)));
  refreshLayoutAndAudit();
});

document.getElementById('ratioRange').addEventListener('input', (e) => {
  apply(setRatio(state, Number(e.target.value)));
  refreshLayoutAndAudit();
});

document.getElementById('clearBtn').addEventListener('click', () => {
  apply(clearPseudo(state));
  refreshLayoutAndAudit();
  toast(stack, '已清理伪本地化：全部字符串恢复原文，布局回到原始状态。', 'ok');
});

document.getElementById('stabilityBtn').addEventListener('click', () => {
  const result = stabilityCheck(state);
  apply(setStability(state, result));
  if (result.ok) {
    toast(stack, `稳定性自检通过：${result.checked} 次重复生成结果全部一致，占位符无重复无丢失。`, 'ok', 5200);
  } else {
    toast(stack, `稳定性自检发现 ${result.mismatches.length} 处不一致。`, 'error', 5200);
  }
});

document.getElementById('truncFilter').addEventListener('change', (e) => {
  apply({ ...state, ui: { ...state.ui, truncationFilterOnly: e.target.checked } });
  document.body.classList.toggle('filter-truncated', e.target.checked);
  const ids = new Set(lastAuditItems.map((i) => i.id));
  renderCatalog(document.getElementById('catalogList'), state, ids);
});

// ---------- Truncation locate ----------
document.getElementById('auditList').addEventListener('click', (e) => {
  const btn = e.target.closest('[data-locate]');
  if (!btn) return;
  const id = btn.dataset.locate;
  if (!locateControl(id)) toast(stack, `未找到控件 ${id}`, 'error');
});

// ---------- Import / replay / export / clear staging ----------
const importFile = document.getElementById('importFile');
document.getElementById('importBtn').addEventListener('click', () => importFile.click());
importFile.addEventListener('change', async () => {
  const file = importFile.files?.[0];
  if (!file) return;
  try {
    const text = await file.text();
    const result = importOldData(state, text);
    apply(result.state);
    renderStaging(state);
    toast(stack, result.report.ok ? `已导入 ${result.report.imported} 条到本地暂存（不会自动提交）` : '导入失败：未识别的数据', result.report.ok ? 'ok' : 'error', 5000);
  } catch (err) {
    toast(stack, `导入失败：${err.message}`, 'error');
  } finally {
    importFile.value = '';
  }
});

document.getElementById('replayBtn').addEventListener('click', () => {
  if (state.staging.length === 0) {
    toast(stack, '暂无暂存记录可重放，请先导入旧数据。', 'warn');
    return;
  }
  const result = replayStaging(state);
  apply(result.state);
  renderStaging(state);
  toast(stack, `重放完成：${result.report.replayed} 条，确定性稳定 ${result.report.stable} 条；仍为本地暂存。`, 'ok', 5000);
});

document.getElementById('exportBtn').addEventListener('click', () => {
  const payload = exportPayload(state);
  const blob = new Blob([JSON.stringify(payload, null, 2)], { type: 'application/json' });
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = `pseudoloc-preview-export-${new Date().toISOString().slice(0, 19).replace(/[:T]/g, '-')}.json`;
  document.body.appendChild(a);
  a.click();
  a.remove();
  URL.revokeObjectURL(url);
  toast(stack, '已导出当前预览数据（含本地暂存标记）。', 'ok');
});

document.getElementById('clearStagingBtn').addEventListener('click', () => {
  apply(clearStaging(state));
  renderStaging(state);
  toast(stack, '已清空浏览器本地暂存；数据服务中的最终提交不受影响。', 'ok');
});

// ---------- Explicit final submission ----------
const commitBtn = document.getElementById('commitBtn');
commitBtn.addEventListener('click', async () => {
  if (state.staging.length === 0) {
    toast(stack, '没有可提交的暂存记录。', 'warn');
    return;
  }
  commitBtn.disabled = true;
  try {
    const payload = {
      baseDataVersion: state.dataVersion,
      note: `页面显式提交 ${new Date().toLocaleString('zh-CN', { hour12: false })}`,
      ratio: state.ratio,
      pseudoEnabled: state.pseudoEnabled,
      records: state.staging.map((r) => ({
        id: r.id, key: r.key, source: r.source, context: r.context,
        origin: r.origin, claimedVersion: r.claimedCommitVersion ?? undefined,
      })),
    };
    const { envelope } = await api.createCommit(payload);
    const commit = envelope.data.commit;
    let next = markCommitted(state, commit.version, payload.note);
    const [versionRes, commitsRes] = await Promise.all([api.version(), api.listCommits()]);
    next = applyServerVersion(next, versionRes.envelope.data);
    next = setCommits(next, commitsRes.envelope.data.commits, versionRes.envelope.dataVersion);
    apply(next);
    renderStaging(state);
    renderVersionChrome(state, true);
    fillCompareSelects(state);
    renderCommitList(state, (v) => runCompare(String(v), document.getElementById('compareB').value || String(v)));
    toast(stack, `提交成功：数据服务已保存最终版本 v${commit.version}（响应 dataVersion=${envelope.dataVersion}）。`, 'ok', 5200);
  } catch (err) {
    if (err instanceof ApiError && err.code === 'version_conflict') {
      const current = err.details?.currentDataVersion ?? '?';
      toast(stack, `版本冲突：服务端当前为 v${current}，本地基准 v${state.dataVersion} 已过期；已刷新版本列表，请重新提交。`, 'error', 6000);
      try {
        const [versionRes, commitsRes] = await Promise.all([api.version(), api.listCommits()]);
        apply(setCommits(applyServerVersion(state, versionRes.envelope.data), commitsRes.envelope.data.commits, versionRes.envelope.dataVersion));
        renderVersionChrome(state, true);
        fillCompareSelects(state);
        renderCommitList(state, (v) => runCompare(String(v), document.getElementById('compareB').value || String(v)));
        renderStaging(state);
      } catch { /* keep the conflict toast */ }
    } else {
      toast(stack, `提交失败：${err.message}（本地暂存保持不变）`, 'error', 5200);
    }
  } finally {
    commitBtn.disabled = state.staging.length === 0;
  }
});

// ---------- Client/Server engine parity ----------
document.getElementById('parityBtn').addEventListener('click', async () => {
  const btn = document.getElementById('parityBtn');
  btn.disabled = true;
  try {
    const ratio = state.ratio;
    const localResults = state.entries.map((e) => engineRender(e.source, { ratio }));
    const { envelope } = await api.previewBatch(
      state.entries.map((e) => ({ id: e.id, source: e.source, ratio })),
      ratio,
    );
    const parity = compareEngineResults(localResults, envelope.data.results);
    apply(setParity(state, parity));
    renderVersionChrome(state, true);
    toast(stack, parity.inSync
      ? `引擎比对通过：浏览器与 Go 服务端 ${parity.matched}/${parity.total} 条伪译文逐字一致（响应版本 ${envelope.version}）。`
      : `引擎比对发现 ${parity.mismatches.length} 条不一致。`, parity.inSync ? 'ok' : 'error', 5200);
  } catch (err) {
    toast(stack, `引擎比对失败：${err.message}`, 'error');
  } finally {
    btn.disabled = false;
  }
});

// ---------- Version comparison ----------
async function runCompare(aVersion, bVersion) {
  const a = aVersion || document.getElementById('compareA').value;
  const b = bVersion || document.getElementById('compareB').value;
  if (!a || !b) { toast(stack, '请先选择两个已提交版本。', 'warn'); return; }
  try {
    const [ra, rb] = await Promise.all([api.getCommit(a), api.getCommit(b)]);
    const diff = diffCommits(ra.envelope.data.commit, rb.envelope.data.commit);
    renderCompareDiff(diff);
  } catch (err) {
    clearCompareDiff();
    toast(stack, `版本比较失败：${err.message}`, 'error');
  }
}
document.getElementById('compareBtn').addEventListener('click', () => runCompare());
document.getElementById('commitList').addEventListener('click', (e) => {
  const btn = e.target.closest('[data-commit-view]');
  if (btn) runCompare(document.getElementById('compareA').value || btn.dataset.commitView, btn.dataset.commitView);
});

// ---------- Layout measurement lifecycle ----------
if (typeof ResizeObserver !== 'undefined') {
  const observer = new ResizeObserver(() => scheduleAudit());
  observer.observe(document.getElementById('mockWindow'));
}
window.addEventListener('resize', scheduleAudit);
if (document.fonts?.ready) document.fonts.ready.then(scheduleAudit).catch(() => {});

// ---------- First paint ----------
buildMockLayout(state);
syncControls();
renderAll();
scheduleAudit();
window.setTimeout(scheduleAudit, 350);
bootstrapServer();

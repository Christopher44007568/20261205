// NRPA bootstrap: wires the Go versioned mock API, the epoch-guarded
// animator, the modal stack controller and the visualization panels.

import { NRPA_VERSION } from './version.js';
import { ReturnPathAnimator, buildLateFailurePlan as demoPlan } from './animator-core.js';
import { nrpaApi, createRemoteExecutor, createLocalMockExecutor } from './api-client.js';
import { ReturnPathController } from './modal.js';
import {
  renderGraph,
  renderHistoryList,
  updateHistoryCursor,
  renderHistoryDetail,
  renderLedger,
  renderReconcile,
  renderServerStatus,
  renderVersionBadge,
} from './viz.js';
import { showToast } from './markers.js';
import { selectedRecord, reconcileLedgers } from './path-model.js';
import { captureFocusSource, resolveReturnTarget } from './focus.js';

const $ = (id) => document.getElementById(id);

async function main() {
  const toastRegion = $('toast-region');
  const notify = (message, tone = 'info', options) => showToast(toastRegion, message, tone, options);

  const graphEl = $('path-graph');
  const historyListEl = $('history-list');
  const historyDetailEl = $('history-detail');
  const browseBtn = $('btn-history-browse');
  const ledgerEls = {
    batchId: $('ledger-batch-id'),
    countOk: $('count-ok'),
    countFail: $('count-fail'),
    countPending: $('count-pending'),
    succeeded: $('ledger-succeeded'),
    failed: $('ledger-failed'),
    pending: $('ledger-pending'),
    retry: $('btn-retry-failed'),
  };
  const reconcileStatus = $('reconcile-status');
  const reconcileDetail = $('reconcile-detail');

  // --- Probe the Go mock API; fall back to the local mirror executor. ---
  let apiMode = 'local';
  let serverEnvelope = null;
  try {
    const probe = await nrpaApi.version();
    apiMode = 'remote';
    serverEnvelope = probe.envelope;
  } catch {
    apiMode = 'local';
  }
  const executor = apiMode === 'remote'
    ? createRemoteExecutor({ onTransportError: () => renderServerStatus($('server-status'), $('server-status-text'), 'error', '连接中断') })
    : createLocalMockExecutor();

  const animator = new ReturnPathAnimator({ executor });

  const controller = new ReturnPathController({
    animator,
    notify,
    isFaultInjected: () => $('chk-fault-inject').checked,
    onChange: renderAll,
  });

  // --- Rendering ---
  let lastHistorySig = '';
  function renderAll() {
    renderGraph(graphEl, controller.getTree());
    const state = controller.state;
    const sig = state.records.map((r) => `${r.id}:${r.validity}`).join('|');
    if (sig !== lastHistorySig) {
      renderHistoryList(historyListEl, state);
      lastHistorySig = sig;
    } else {
      updateHistoryCursor(historyListEl, state);
    }
    renderHistoryDetail(historyDetailEl, selectedRecord(state));
    browseBtn.setAttribute('aria-pressed', String(state.browseMode));
    browseBtn.textContent = state.browseMode ? '方向键浏览：开' : '方向键浏览：关';
  }

  function renderLedgerPanel() {
    renderLedger(ledgerEls, animator.snapshot());
  }

  // --- Version / server status chrome ---
  renderVersionBadge(
    $('nrpa-version-badge'),
    NRPA_VERSION,
    apiMode === 'remote' ? 'Go mock' : 'local mock',
  );
  if (apiMode === 'remote') {
    renderServerStatus($('server-status'), $('server-status-text'), 'ok',
      `Go v${serverEnvelope?.version ?? NRPA_VERSION.serviceVersion}`);
  } else {
    renderServerStatus($('server-status'), $('server-status-text'), 'error', '本地模拟');
    notify('未检测到 Go mock API（请运行 `go run ./cmd/server`）；已启用同版本本地模拟执行器', 'warn', { duration: 6000 });
  }

  // --- Ledger subscriptions: register plan with Go, auto-reconcile when settled ---
  let reconcileTimer = null;
  animator.subscribe((event) => {
    renderLedgerPanel();
    if (event.type === 'batch-created' && apiMode === 'remote') {
      const batch = animator.batches.get(event.batchId);
      if (batch) {
        const branches = batch.order.map((bid) => batch.branches.get(bid).spec);
        nrpaApi.createBatch({ id: batch.id, epoch: batch.epoch, trigger: batch.trigger, branches })
          .catch(() => { /* per-branch resolve still records the ledger */ });
      }
    }
    if (event.type === 'batch-updated') {
      clearTimeout(reconcileTimer);
      reconcileTimer = setTimeout(() => {
        const snap = animator.snapshot();
        if (snap && snap.pendingIds.length === 0) void reconcileActive();
      }, 300);
    }
    if (event.type === 'reset') renderLedger(ledgerEls, null);
  });

  async function reconcileActive() {
    const snap = animator.snapshot();
    if (!snap) {
      renderReconcile(reconcileStatus, reconcileDetail, null);
      return;
    }
    if (apiMode !== 'remote') {
      renderReconcile(reconcileStatus, reconcileDetail, null, { state: 'error' });
      return;
    }
    renderReconcile(reconcileStatus, reconcileDetail, null, { state: 'checking' });
    try {
      const { envelope } = await nrpaApi.getBatch(snap.id);
      const serverBatch = envelope.data?.batch;
    const result = reconcileLedgers(snap, serverBatch);
      result.checkedBranches = snap.branches.length;
      renderReconcile(reconcileStatus, reconcileDetail, result, { serverVersion: envelope.responseVersion });
    } catch {
      renderReconcile(reconcileStatus, reconcileDetail, null, { state: 'error' });
    }
  }

  // --- Click delegation for declarative actions ---
  document.addEventListener('click', (event) => {
    const actionEl = event.target.closest?.('[data-action]');
    if (actionEl) controller.handleActionEl(actionEl);
  });

  // Backdrop click dismisses the top layer as a cancel.
  document.addEventListener('click', (event) => {
    const overlay = event.target.closest?.('.modal-overlay');
    if (overlay && event.target === overlay && !overlay.hidden) {
      const layerId = overlay.dataset.layerId;
      if (controller.stack.some((layer) => layer.id === layerId)) controller.closeLayer(layerId, 'cancel');
    }
  });

  // History item click selects and moves keyboard context to the list region.
  historyListEl.addEventListener('click', (event) => {
    const item = event.target.closest?.('.history-item');
    if (!item) return;
    const seq = Number(item.dataset.seq);
    const index = controller.state.records.findIndex((rec) => rec.seq === seq);
    if (index >= 0) {
      controller.historySelect(index);
      historyListEl.focus({ preventScroll: true });
    }
  });

  // --- Dock controls ---
  browseBtn.addEventListener('click', () => controller.setBrowseMode(!controller.browseMode));
  $('btn-retry-failed').addEventListener('click', () => {
    const result = animator.retryFailed();
    renderLedgerPanel();
    if (result.retried.length === 0) notify('当前没有失败分支需要补做', 'info');
    else notify(`重试已启动：仅补做 ${result.retried.length} 个失败分支（${result.retried.join('、')}），成功项不重跑`, 'ok', { duration: 4600 });
  });
  $('btn-run-demo').addEventListener('click', runDemoBatch);
  $('btn-reconcile').addEventListener('click', () => void reconcileActive());
  $('btn-mutate-root').addEventListener('click', () => controller.mutateRootContent());
  $('btn-restore-root').addEventListener('click', () => controller.restoreRootContent());
  $('btn-mutate-member').addEventListener('click', () => controller.mutateMemberRow());
  $('btn-close-all').addEventListener('click', () => controller.closeAll());
  $('btn-reset').addEventListener('click', () => {
    controller.resetDemo();
    renderLedger(ledgerEls, null);
    renderReconcile(reconcileStatus, reconcileDetail, null);
  });
  $('btn-dock-toggle').addEventListener('click', () => {
    const willClose = document.body.dataset.dock !== 'closed';
    document.body.dataset.dock = willClose ? 'closed' : 'open';
    const toggle = $('btn-dock-toggle');
    toggle.setAttribute('aria-expanded', String(!willClose));
    toggle.textContent = willClose ? '+' : '−';
    toggle.setAttribute('aria-label', willClose ? '展开路径面板' : '折叠路径面板');
  });
  $('btn-notify').addEventListener('click', () => notify('这是一条来自工作台工具的通知；它的按钮也是可被记录的焦点来源。', 'info'));

  let demoCounter = 0;
  function runDemoBatch() {
    demoCounter += 1;
    animator.beginEpoch();
    const plan = demoPlan({ batchId: `batch-demo-${Date.now().toString(36)}-${demoCounter}` });
    animator.runBatch(plan);
    renderLedgerPanel();
    notify('演示批次启动：source-mark 成功、target-link 迟到约 2.2s、ancestor-check 失败；用“重试失败分支”只补做失败项', 'info', { duration: 6200 });
  }

  // --- Keyboard: arrow history browsing never moves page focus ---
  document.addEventListener('keydown', (event) => {
    if (event.key === 'Escape') {
      if (controller.browseMode) {
        controller.setBrowseMode(false);
        return;
      }
      if (controller.stack.length > 0) {
        event.preventDefault();
        controller.cancelTop();
      }
      return;
    }
    if (['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown'].includes(event.key)) {
      const inHistory = Boolean(event.target.closest?.('#history-list'));
      if (controller.browseMode || inHistory) {
        event.preventDefault();
        const delta = event.key === 'ArrowLeft' || event.key === 'ArrowUp' ? -1 : 1;
        controller.historyMove(delta);
      }
    }
  });

  // --- Initial paint ---
  renderAll();
  renderLedger(ledgerEls, null);
  renderReconcile(reconcileStatus, reconcileDetail, null);
  notify('组件就绪：点击项目卡片的“打开…”按钮，观察来源标记、返回目标与路径历史', 'ok', { duration: 5200 });

  // --- Stable automation / inspection hook ---
  window.__NRPA__ = {
    version: NRPA_VERSION,
    apiMode: () => apiMode,
    state: () => ({
      apiMode,
      cursor: controller.state.cursor,
      browseMode: controller.browseMode,
      contentVersion: controller.contentVersion,
      records: controller.state.records.map((rec) => ({
        id: rec.id, seq: rec.seq, kind: rec.kind, layerId: rec.layerId,
        pageId: rec.pageId, validity: rec.validity, batchId: rec.batchId, epoch: rec.epoch,
        sourceLabel: rec.source?.label ?? null, sourceKey: rec.source?.key ?? null,
        targetLabel: rec.returnTarget?.label ?? null, targetKey: rec.returnTarget?.key ?? null,
        resolution: rec.resolution ?? null,
      })),
      stack: controller.stack.map((layer) => ({
        id: layer.id, depth: layer.depth, pageId: layer.pageId,
        openerLabel: layer.opener.label, openerKey: layer.opener.key,
        openerValidity: layer.openerValidity, openerAncestorLabel: layer.openerAncestorLabel,
      })),
    }),
    history: {
      move: (delta) => controller.historyMove(delta),
      select: (index) => controller.historySelect(index),
      cursor: () => controller.state.cursor,
    },
    setBrowse: (on) => controller.setBrowseMode(Boolean(on)),
    stack: {
      open: (layerId) => controller.openLayer(layerId),
      switchPage: (layerId, pageId) => controller.switchPage(layerId, pageId),
      close: (layerId, reason) => controller.closeLayer(layerId, reason ?? 'close'),
      cancelTop: () => controller.cancelTop(),
      closeAll: () => controller.closeAll(),
    },
    content: {
      mutateRoot: () => controller.mutateRootContent(),
      restoreRoot: () => controller.restoreRootContent(),
      mutateMember: () => controller.mutateMemberRow(),
      reset: () => controller.resetDemo(),
    },
    animator: {
      snapshot: (id) => animator.snapshot(id),
      batches: () => animator.listBatches(),
      retryFailed: (id) => animator.retryFailed(id),
      runDemo: () => runDemoBatch(),
      epoch: () => animator.guard.current(),
      isCurrentEpoch: (token) => animator.guard.isCurrent(token),
    },
    reconcile: () => reconcileActive(),
    focus: { capture: () => captureFocusSource(), resolve: (target) => resolveReturnTarget(target) },
    controller,
    animatorInstance: animator,
  };

  // Expose for quick console inspection.
  console.info('[NRPA] 嵌套返回路径可视化 ready', NRPA_VERSION, `api=${apiMode}`);
}

main().catch((err) => {
  console.error('[NRPA] bootstrap failed', err);
  const region = document.querySelector('[data-toast-region]');
  if (region) showToast(region, `组件初始化失败：${err.message}`, 'error', { duration: 10000 });
});

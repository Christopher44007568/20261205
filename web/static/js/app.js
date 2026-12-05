// Observatory orchestration: collection, version guard, sessions, pins,
// reports, proxy import and recovery. Rendering lives in ui.js.
import { Storage } from './storage.js';
import { Collector } from './collector.js';
import { applyFilters, normalizeFilters } from './filters.js';
import { verifyBeforeRun, acknowledge } from './version.js';
import { createSession, saveSession, attachRecord, compareSessions, getSession } from './sessions.js';
import { addPin, removePin, restorePins } from './pins.js';
import { publishReport, removeReport, reportEvidence, listReports } from './reports.js';
import { fetchSamples, fetchVersion, importSamples } from './samples.js';
import { CAUSES } from './causes.js';
import { createUI } from './ui.js';

const storage = new Storage();

const state = {
  collector: null,
  session: null,
  beforeSessionId: storage.read('lso:before-session', ''),
  afterSessionId: storage.read('lso:after-session', ''),
  filters: storage.getFilters(),
  selected: new Set(),
  pendingRun: null,
  schemaVersion: storage.getVersionState().schemaVersion || '1.0.0',
};

const ui = createUI({
  onStart: startCollection,
  onStop: stopCollection,
  onRerun: requestRerun,
  onSetBefore: () => assignBaseline('before'),
  onSetAfter: () => assignBaseline('after'),
  onApplyFilters,
  onResetFilters,
  onPinSelected: pinSelected,
  onRemovePin: unpin,
  onReport: makeReport,
  onRemoveReport: deleteReport,
  onClear: clearRecords,
  onFetchSamples: loadSamples,
  onCompare: runComparison,
  onDemo: triggerDemo,
  onModalConfirm: confirmModal,
  onModalCancel: cancelModal,
});

function currentConditions() {
  return {
    selector: ui.getTargetSelector(),
    containerId: '',
    causes: state.filters.causes,
    url: location.href,
    seed: 42,
  };
}

function startCollection() {
  const decision = verifyBeforeRun(storage.getVersionState(), {
    schemaVersion: state.schemaVersion,
    conditions: currentConditions(),
  });
  if (!decision.canRun) {
    state.pendingRun = { type: 'start' };
    ui.showVersionBanner(decision);
    return;
  }
  beginSession('live');
}

function beginSession(label) {
  if (state.collector) stopCollection();
  const conditions = currentConditions();
  const decision = verifyBeforeRun(storage.getVersionState(), {
    schemaVersion: state.schemaVersion,
    conditions,
  });
  storage.saveVersionState({
    schemaVersion: state.schemaVersion,
    fingerprint: decision.fingerprint,
    observedAt: decision.checkedAt,
  });

  state.session = saveSession(
    storage,
    createSession({ label, baseline: label, version: state.schemaVersion, fingerprint: decision.fingerprint }),
  );
  state.collector = new Collector({
    storage,
    sessionId: state.session.id,
    version: state.schemaVersion,
  });
  state.collector.onRecord = (record) => {
    attachRecord(storage, state.session.id, record.id);
    renderAll();
  };
  state.collector.start();
  ui.setCollectorState(true, state.session);
  renderAll();
}

function stopCollection() {
  if (state.collector) state.collector.stop();
  state.collector = null;
  ui.setCollectorState(false, state.session);
}

function requestRerun() {
  const decision = verifyBeforeRun(storage.getVersionState(), {
    schemaVersion: state.schemaVersion,
    conditions: currentConditions(),
  });
  if (!decision.canRun) {
    state.pendingRun = { type: 'rerun' };
    ui.showVersionBanner(decision);
    return;
  }
  stopCollection();
  beginSession('rerun');
}

function assignBaseline(kind) {
  if (!state.session) {
    ui.flash('请先开始一次采集会话');
    return;
  }
  const key = kind === 'before' ? 'beforeSessionId' : 'afterSessionId';
  state[key] = state.session.id;
  storage.write(`lso:${kind}-session`, state.session.id);
  ui.flash(`当前会话已设为「${kind === 'before' ? '修改前' : '修改后'}」基线`);
  renderAll();
}

function onApplyFiltersInput(filters) {
  state.filters = normalizeFilters(filters);
  storage.saveFilters(state.filters);
  renderAll();
}

function onApplyFilters() {
  onApplyFiltersInput(ui.readFilters());
}

function onResetFilters() {
  state.filters = normalizeFilters();
  storage.saveFilters(state.filters);
  ui.syncFilterControls(state.filters);
  renderAll();
}

function pinSelected() {
  const records = visibleRecords().filter((rec) => state.selected.has(rec.id));
  if (records.length === 0) {
    ui.flash('请先勾选要固定的记录');
    return;
  }
  for (const rec of records) {
    addPin(storage, {
      selector: rec.selector,
      containerId: rec.containerId,
      cause: rec.cause,
      label: `${rec.selector} (${rec.cause})`,
    });
  }
  state.selected.clear();
  renderAll();
}

function unpin(pinId) {
  removePin(storage, pinId);
  renderAll();
}

function makeReport() {
  const ids = [...state.selected];
  const result = publishReport(storage, {
    title: `报告 ${new Date().toLocaleString()}`,
    recordIds: ids.length > 0 ? ids : visibleRecords().map((rec) => rec.id),
  });
  if (!result.published) {
    ui.flash('没有可用的证据记录');
    return;
  }
  state.selected.clear();
  ui.flash(`报告已生成，${result.report.evidenceIds.length} 条证据受保护`);
  renderAll();
}

function deleteReport(reportId) {
  removeReport(storage, reportId);
  renderAll();
}

function clearRecords() {
  const result = storage.clearRecords();
  if (result.removed === 0 && result.kept.length > 0) {
    ui.flash(`所有记录仍被报告引用，已保留 ${result.kept.length} 条证据`);
  } else if (result.kept.length > 0) {
    ui.flash(`已清理 ${result.removed} 条；${result.kept.length} 条被报告引用而保留`);
  } else {
    ui.flash(`已清理 ${result.removed} 条记录`);
  }
  state.selected.clear();
  renderAll();
}

async function loadSamples() {
  try {
    const versionInfo = await fetchVersion({});
    state.schemaVersion = versionInfo.schemaVersion || state.schemaVersion;
    const payload = await fetchSamples(storage, { seed: 42, count: 12 });
    const result = importSamples(storage, payload);
    const sampleSession = saveSession(
      storage,
      createSession({
        label: `代理样例 seed=${payload.metadata.seed}`,
        baseline: 'sample',
        version: payload.metadata.schemaVersion,
        fingerprint: `proxy-${payload.metadata.checksum.slice(0, 12)}`,
      }),
    );
    for (const record of result.records) {
      attachRecord(storage, sampleSession.id, record.id);
    }
    ui.flash(`已从 Go 代理导入 ${result.imported} 条样例（checksum ${result.metadata.checksum.slice(0, 8)}…）`);
    renderAll();
  } catch (error) {
    ui.flash(`代理导入失败: ${error.message}`);
  }
}

function runComparison() {
  if (!state.beforeSessionId || !state.afterSessionId) {
    ui.flash('需要先指定修改前和修改后会话');
    return;
  }
  const result = compareSessions(
    storage,
    state.beforeSessionId,
    state.afterSessionId,
    storage.getPins(),
  );
  ui.renderComparison(result, {
    before: getSession(storage, state.beforeSessionId),
    after: getSession(storage, state.afterSessionId),
  });
}

function visibleRecords() {
  return applyFilters(storage.getRecords(), state.filters);
}

function renderAll() {
  const records = storage.getRecords();
  const visible = applyFilters(records, state.filters);
  ui.renderRecords(visible, {
    selected: state.selected,
    pins: storage.getPins(),
    protectedIds: storage.referencedIds(),
    onToggle: (id, checked) => {
      if (checked) state.selected.add(id);
      else state.selected.delete(id);
    },
  });
  ui.renderPins(storage.getPins());
  ui.renderReports(listReports(storage), (report) => reportEvidence(storage, report));
  ui.renderContainers(records, state.filters);
  ui.setCounts(records.length, visible.length);
  ui.setSchemaVersion(state.schemaVersion);
}

function triggerDemo(kind) {
  if (!state.collector) {
    ui.flash('请先开始采集，再触发演示位移');
    return;
  }
  ui.runDemo(kind, state.collector);
}

function confirmModal() {
  const decision = verifyBeforeRun(storage.getVersionState(), {
    schemaVersion: state.schemaVersion,
    conditions: currentConditions(),
  });
  storage.saveVersionState(acknowledge(decision));
  ui.hideVersionBanner();
  ui.hideModal();
  const pending = state.pendingRun;
  state.pendingRun = null;
  if (pending && pending.type === 'rerun') beginSession('rerun');
  else beginSession('live');
}

function cancelModal() {
  state.pendingRun = null;
  ui.hideModal();
}

function recover() {
  // Recovery restores the filter view and re-binds pins; it never alters the
  // collected record log. Collection itself stays off until the user starts.
  state.filters = normalizeFilters(storage.getFilters());
  ui.syncFilterControls(state.filters);
  const { restored, missing } = restorePins(storage);
  if (missing.length > 0) ui.flash(`恢复时 ${missing.length} 个固定元素在当前 DOM 中缺失`);
  if (restored.length > 0) ui.flash(`已恢复 ${restored.length} 个固定元素绑定`);
  renderAll();
}

// Expose minimal hooks for debugging and the demo harness.
window.__lso = {
  storage,
  state,
  renderAll,
  fingerprint: () => fingerprint(currentConditions()),
};

recover();

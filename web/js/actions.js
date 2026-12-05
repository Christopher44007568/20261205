import { api } from './api.js';
import { esc as escapeHtml } from './format.js';
import {
  applyStatePayload, beginOp, finishOp, keyOf, notify, resetLocal,
  setConfirmation, setExecution, setLegacy, setPlan, setSample, setStep, state, toast,
} from './store.js';
import { renderMapGrid } from './render-wizard.js';

let validationTimer = null;

function wait(ms) {
  return new Promise((resolve) => setTimeout(resolve, Math.max(0, ms)));
}

function cssEscape(value) {
  if (window.CSS && typeof window.CSS.escape === 'function') return window.CSS.escape(String(value));
  return String(value).replace(/["\\]/g, '\\$&');
}

function setText(id, value) {
  const el = document.getElementById(id);
  if (el) el.textContent = String(value);
}

export function overridesArray() {
  return Object.entries(state.overrides).flatMap(([key, value]) => {
    const next = String(value ?? '').trim();
    if (!next) return [];
    const [kind, ...idParts] = key.split('/');
    return [{ kind, id: idParts.join('/'), new: next }];
  });
}

export async function refreshState({ silent = false } = {}) {
  try {
    const payload = await api.state();
    state.serviceOK = true;
    state.ready = true;
    applyStatePayload(payload, 'state');
    return payload;
  } catch (err) {
    state.serviceOK = false;
    state.ready = true;
    notify('state');
    if (!silent) toast(`读取迁移状态失败：${err.message}`, 'error');
    return null;
  }
}

export function goStep(step) {
  if (state.execution.status === 'running' && step !== 3) {
    toast('原子事务进行中，请等待本批完成或回滚。', 'warn');
    return;
  }
  if (step === 2) {
    setStep(2);
    if (!state.plan) ensurePlan();
    return;
  }
  if (step === 3) {
    if (state.snapshot?.phase === 'migrated') {
      setStep(state.execution.status === 'committed' ? 3 : 4);
      return;
    }
    if (state.execution.status === 'idle' && !state.plan?.ready) {
      toast('请先在映射预检中补齐所有无法自动迁移的项目。', 'warn');
      setStep(2);
      if (!state.plan) ensurePlan();
      return;
    }
    setStep(3);
    return;
  }
  if (step === 4) {
    if (state.snapshot?.phase !== 'migrated' && !state.lastCommitted && !state.confirmation) {
      toast('尚未执行迁移，不能进入确认阶段。', 'warn');
      return;
    }
  }
  setStep(step);
}

export async function ensurePlan() {
  const seq = beginOp('preflight', '生成映射预览');
  state.busy = true;
  notify('plan');
  try {
    const plan = await api.plan(overridesArray());
    if (!finishOp(seq, {
      status: 'preflight', revision: plan.revision,
      message: `预检完成：${plan.counts.total} 项，${plan.unresolved.length} 项待指定`,
    })) return;
    state.busy = false;
    setPlan(plan);
    setStep(2);
    if (plan.unresolved.length) {
      toast(`预检完成：${plan.unresolved.length} 项无法自动迁移，已在执行前列出。`, 'warn');
    }
  } catch (err) {
    finishOp(seq, { status: 'invalid', message: err.message });
    state.busy = false;
    notify('plan');
    toast(`预检失败：${err.message}`, 'error');
  }
}

export function setManualOverride(kind, id, value) {
  state.overrides[keyOf(kind, id)] = value;
  state.manualTouched[keyOf(kind, id)] = true;
  scheduleValidation();
}

export function applySuggestion(kind, id, suggestion) {
  state.overrides[keyOf(kind, id)] = suggestion;
  state.manualTouched[keyOf(kind, id)] = true;
  const input = document.querySelector(`input[data-manual-kind="${cssEscape(kind)}"][data-manual-id="${cssEscape(id)}"]`);
  if (input) {
    input.value = suggestion;
    input.focus();
  }
  scheduleValidation();
}

export function setInjectFailure(value) {
  state.execution.injectFailure = Boolean(value);
}

function scheduleValidation() {
  state.validationSeq += 1;
  const seq = state.validationSeq;
  if (validationTimer) clearTimeout(validationTimer);
  validationTimer = setTimeout(async () => {
    try {
      const plan = await api.plan(overridesArray());
      if (seq !== state.validationSeq) return;
      setPlan(plan, 'validation');
      updateManualUI();
    } catch (err) {
      if (seq !== state.validationSeq) return;
      toast(`映射校验失败：${err.message}`, 'error');
    }
  }, 240);
}

export function updateManualUI() {
  const plan = state.plan;
  if (!plan) return;
  const migrated = state.snapshot?.phase === 'migrated';
  const grid = document.getElementById('plan-map-grid');
  if (grid) grid.innerHTML = renderMapGrid(plan, state.snapshot?.phase === 'migrated');

  const manualItems = plan.categories.flatMap((category) => category.items).filter((item) => !item.auto);
  const resolved = manualItems.filter((item) => item.resolved).length;
  setText('manual-progress-count', `${resolved}/${manualItems.length}`);
  const progress = document.getElementById('manual-progress-count');
  if (progress) progress.classList.toggle('is-ready', resolved === manualItems.length);
  const headNote = document.getElementById('manual-head-note');
  if (headNote) {
    headNote.textContent = migrated
      ? '迁移已提交，人工清单只读。'
      : plan.ready
        ? '所有人工项都已指定，可执行原子迁移。'
        : '先指定目标代码；这些项目不会自动写入。';
  }

  for (const item of manualItems) {
    const input = document.querySelector(`input[data-manual-id="${cssEscape(item.id)}"]`);
    if (input) input.classList.toggle('is-invalid', Boolean(item.issue));
    const resultBox = document.querySelector(`[data-manual-result="${cssEscape(item.id)}"]`);
    if (resultBox) {
      resultBox.innerHTML = item.issue
        ? `<span class="issue">${escapeHtml(item.issue)}</span>`
        : item.resolved
          ? `<span class="ready-line"><span class="dot green"></span>已解析 <code class="code-chip new">${escapeHtml(item.target)}</code></span>`
          : `<span class="status-line"><span class="dot amber"></span>等待指定新代码</span>`;
    }
  }

  const execute = document.querySelector('[data-action="execute"]');
  if (execute) execute.disabled = !plan.ready || state.busy || migrated;
  const hint = document.getElementById('execute-hint');
  if (hint) {
    hint.textContent = migrated
      ? '迁移已提交；如需重新演示，请在确认页重置本地演示。'
      : plan.ready
      ? '将一次性写入 4 类映射；成功后才切换旧入口。'
      : plan.issues?.length
        ? '请修正非法输入后再执行。'
        : '请先补齐所有无法自动迁移的项目，并修正非法输入。';
  }
  const banner = document.getElementById('preflight-callout');
  if (banner) {
    const problem = (plan.unresolved?.length || 0) + (plan.issues?.length || 0);
    banner.className = `callout ${migrated ? 'ok' : problem ? 'warn' : 'ok'}`;
    const strong = banner.querySelector('strong');
    const copy = banner.querySelector('p');
    if (strong) {
      strong.textContent = migrated
        ? '新代码已生效 · 映射清单只读'
        : problem
        ? `执行前检查：${plan.unresolved.length} 项无法自动迁移${plan.issues.length ? `，${plan.issues.length} 个输入需修正` : ''}`
        : '全部映射已就绪，可以原子执行';
    }
    if (copy) copy.textContent = migrated
      ? '本次迁移已经提交，旧入口处于只读迁移提示状态，不能再次执行。'
      : problem
      ? '无法迁移项已在下方单独列出。全部指定有效新代码前，事务不会启动。'
      : '四类映射均已解析，执行时将作为单一事务整体提交。';
  }
}

export async function executeMigration({ retry = false, forceFailure = false } = {}) {
  if (state.execution.status === 'running' || state.busy) return;
  if (!state.plan?.ready) {
    toast('预检尚未就绪，无法启动原子事务。', 'warn');
    setStep(2);
    if (!state.plan) ensurePlan();
    return;
  }
  const attempt = retry ? (state.execution.attempt || 1) + 1 : 1;
  const baseRevision = retry
    ? (state.execution.baseRevision ?? state.snapshot?.revision ?? 0)
    : (state.snapshot?.revision ?? 0);
  const runId = `ui-${Date.now().toString(36)}-a${attempt}`;
  const injectFailure = forceFailure || state.execution.injectFailure;
  const seq = beginOp(retry ? 'retry' : 'execute', retry ? '重试失败项' : '执行原子迁移');
  state.busy = true;
  setExecution({
    status: 'running', result: null, failed: [], attempt, runId,
    baseRevision, injectFailure,
  });
  setStep(3);
  const started = Date.now();

  try {
    const result = await api.execute({
      run_id: runId, base_revision: baseRevision, attempt,
      overrides: overridesArray(), inject_failure: injectFailure,
    });
    await wait(520 - (Date.now() - started));
    if (seq !== state.opSeq) {
      finishOp(seq, {
        status: 'stale', revision: result.revision,
        message: '迟到的执行响应，未应用到当前确认',
      });
      await refreshState({ silent: true });
      return;
    }
    const payload = await api.state();
    if (seq !== state.opSeq) {
      finishOp(seq, {
        status: 'stale', revision: payload?.revision,
        message: '迟到的执行响应，未应用到当前确认',
      });
      await refreshState({ silent: true });
      return;
    }
    state.serviceOK = true;
    state.plan = {
      ...(state.plan || {}), revision: payload.revision, phase: payload.phase,
      categories: payload.categories, counts: payload.counts,
      unresolved: [], issues: [], ready: true,
    };
    state.lastCommitted = { runId: result.run_id, revision: result.revision };
    state.busy = false;
    applyStatePayload(payload, 'state');
    setExecution({
      status: 'committed', result, failed: [], attempt,
      runId: result.run_id, baseRevision, injectFailure,
    });
    finishOp(seq, {
      status: 'committed', revision: result.revision, message: result.message,
    });
    toast('全部映射已原子提交，新代码已生效。');
  } catch (err) {
    await wait(420 - (Date.now() - started));
    state.busy = false;
    if (err.code === 'partial_failure' && err.data) {
      const data = err.data;
      const failed = data.failed_items || err.details?.failed_items || [];
      setExecution({
        status: 'rolled_back', result: data, failed, attempt,
        runId: data.run_id || runId, baseRevision, injectFailure,
      });
      finishOp(seq, {
        status: 'rolled_back', revision: data.revision, message: data.message,
      });
      toast('部分映射失败，整批已回滚；失败项已进入单独清单。', 'warn');
      return;
    }
    if (err.code === 'stale_revision') {
      finishOp(seq, {
        status: 'stale', revision: state.snapshot?.revision,
        message: '迟到或并发的执行响应已被服务器拒绝',
      });
      const payload = await refreshState({ silent: true });
      if (payload?.phase === 'migrated') {
        setExecution({
          status: 'committed', result: null, failed: [], attempt,
          runId: state.lastCommitted?.runId || runId, baseRevision, injectFailure,
        });
        setStep(state.confirmation?.confirmed ? 4 : 3);
      } else {
        setExecution({
          status: 'idle', result: null, failed: [], attempt: 0,
          runId: null, baseRevision, injectFailure,
        });
      }
      toast('该执行响应已过期，没有写入任何状态。', 'warn');
      return;
    }
    setExecution({
      status: 'idle', result: null, failed: [], attempt: 0,
      runId: null, baseRevision, injectFailure: state.execution.injectFailure,
    });
    finishOp(seq, { status: 'invalid', message: err.message });
    if (err.code === 'unresolved_items' || err.code === 'invalid_mapping') {
      setStep(2);
      try {
        const plan = await api.plan(overridesArray());
        setPlan(plan);
      } catch {
        /* keep the previous plan and toast below */
      }
    }
    toast(`迁移未启动：${err.message}`, 'error');
  }
}

export async function confirmMigration() {
  const result = state.execution.result || {};
  const runId = result.run_id || state.lastCommitted?.runId || state.execution.runId ||
    state.snapshot?.migrated_run_id;
  const revision = state.snapshot?.revision ?? result.revision;
  if (!runId || state.snapshot?.phase !== 'migrated') {
    toast('请先成功执行一次原子迁移，再进行确认。', 'warn');
    return;
  }
  const seq = beginOp('confirm', '确认迁移结果');
  try {
    const data = await api.confirm({ run_id: runId, revision });
    const applied = finishOp(seq, {
      status: 'confirmed', revision, message: '确认已锁定，迟到响应不能覆盖',
    });
    const incoming = data.confirmation || {};
    if (state.confirmation?.confirmed && state.confirmation.confirmed_run_id !== incoming.confirmed_run_id) {
      await refreshState({ silent: true });
      toast('已有确认结果保持不变；迟到的其他运行不能覆盖。', 'warn');
      return;
    }
    if (!applied && !incoming.confirmed) return;
    applyStatePayload(data.state, 'state');
    setConfirmation({ ...incoming, confirmed_at: data.state?.confirmed_at });
    state.lastCommitted = { runId, revision };
    setStep(4);
    toast('迁移结果已确认；旧入口现在只提供迁移提示。');
  } catch (err) {
    finishOp(seq, { status: 'stale', revision, message: err.message });
    if (err.code === 'confirmation_locked' || err.code === 'stale_confirmation') {
      await refreshState({ silent: true });
      toast('迟到的确认未覆盖已完成结果。', 'warn');
      return;
    }
    toast(`确认失败：${err.message}`, 'error');
  }
}

export async function cancelMigration() {
  const seq = beginOp('cancel', '取消迁移');
  try {
    const data = await api.cancel({ run_id: `cancel-${Date.now().toString(36)}` });
    if (!finishOp(seq, {
      status: 'canceled', revision: data.cancel.revision, message: data.cancel.message,
    })) return;
    applyStatePayload(data.state, 'state');
    state.overrides = {};
    state.manualTouched = {};
    state.plan = null;
    setExecution({
      status: 'idle', result: null, failed: [], attempt: 0,
      runId: null, baseRevision: data.cancel.revision,
    });
    setStep(1);
    toast(data.cancel.message, 'warn');
  } catch (err) {
    finishOp(seq, { status: 'invalid', message: err.message });
    if (err.code === 'already_migrated') {
      await refreshState({ silent: true });
      setStep(state.confirmation?.confirmed ? 4 : 3);
      toast('迁移事务已经提交，不能取消；旧入口已锁定。', 'warn');
      return;
    }
    toast(`取消失败：${err.message}`, 'error');
  }
}

export async function resetDemo() {
  const seq = beginOp('reset', '重置本地演示');
  try {
    const payload = await api.reset();
    if (!finishOp(seq, { status: 'canceled', revision: payload.revision, message: '演示已恢复到旧代码基线' })) return;
    resetLocal();
    state.plan = null;
    state.overrides = {};
    state.manualTouched = {};
    applyStatePayload(payload, 'state');
    setStep(1);
    toast('本地演示已重置：旧代码、资源与偏好恢复为基线。');
    fetchSample(false);
  } catch (err) {
    finishOp(seq, { status: 'invalid', message: err.message });
    toast(`重置失败：${err.message}`, 'error');
  }
}

export async function rescan() {
  const seq = beginOp('scan', '重新扫描旧代码');
  try {
    const payload = await api.state();
    if (!finishOp(seq, {
      status: 'preflight', revision: payload.revision,
      message: `扫描完成：${payload.counts?.total ?? 0} 项旧值`,
    })) return;
    state.serviceOK = true;
    state.plan = null;
    state.overrides = {};
    state.manualTouched = {};
    applyStatePayload(payload, 'state');
    setStep(1);
    toast('扫描完成，四个类别保持独立。');
  } catch (err) {
    finishOp(seq, { status: 'invalid', message: err.message });
    toast(`扫描失败：${err.message}`, 'error');
  }
}

export async function openLegacyEntry() {
  try {
    const data = await api.legacyRead('language-settings');
    state.serviceOK = true;
    setLegacy(data);
    if (data.blocked) {
      showModal({
        kicker: 'LEGACY ENTRY GUARD',
        title: '旧入口已锁定',
        body: `<p>${escapeHtml(data.prompt)}</p><code>blocked: true · revision ${escapeHtml(data.revision)}</code><p class="small muted">响应中没有旧 locale、资源内容或混合偏好。</p>`,
        primary: '知道了',
        extra: '<button class="btn btn-ghost" type="button" data-action="legacy-write">尝试旧写入（应被拒绝）</button>',
      });
      return;
    }
    showModal({
      kicker: 'LEGACY ENTRY',
      title: '旧入口仍按旧代码读写',
      body: `<p>${escapeHtml(data.prompt)}</p><code>locale=${escapeHtml(data.old_locale)} · region=${escapeHtml(data.old_region)}</code><p>新代码生效后，此入口只会返回迁移提示。</p>`,
      primary: '知道了',
      extra: '<button class="btn btn-ghost" type="button" data-action="legacy-write">模拟旧入口写入</button>',
    });
  } catch (err) {
    toast(`读取旧入口失败：${err.message}`, 'error');
  }
}

export async function writeLegacyEntry() {
  try {
    const data = await api.legacyWrite('language-settings');
    setLegacy(data);
    closeModal();
    toast('旧入口写入成功（仅旧代码阶段可写）。');
  } catch (err) {
    const details = err.details || {};
    if (err.code === 'migration_required' || details.blocked) {
      setLegacy({
        entry: details.entry || 'language-settings', blocked: true,
        phase: 'migrated', revision: details.revision ?? state.snapshot?.revision,
        prompt: details.prompt || err.message,
      });
      closeModal();
      toast('旧入口写入被拒绝：语言代码已迁移，只提供迁移提示。', 'warn');
      return;
    }
    toast(`旧入口写入失败：${err.message}`, 'error');
  }
}

export async function fetchSample(showToast = false) {
  const previous = state.sample?.signature || null;
  try {
    let payload;
    let matches = null;
    if (previous) {
      const retry = await api.sampleRetry({
        attempt: 1, scenario: 'fault-once', previous_signature: previous,
      });
      payload = retry.sample;
      matches = Boolean(retry.matches_previous);
    } else {
      payload = await api.sample(1, 'fault-once');
    }
    setSample(payload, { matchesPrevious: matches, previousSignature: previous });
    if (showToast) {
      toast(matches === true
        ? '样例外接口重试成功：签名与上次一致，可在本地反复重试。'
        : '样例外接口已返回固定模拟值。');
    }
  } catch (err) {
    toast(`样例接口失败：${err.message}`, 'error');
  }
}

export async function runEchoDrill() {
  if (state.echoBusy) {
    toast('迟到响应演练仍在进行中，请稍候。', 'warn');
    return;
  }
  state.echoBusy = true;
  notify('sample');
  const seq = beginOp('echo', '演练迟到迁移响应');
  toast('已发起 1.6 秒延迟的迁移状态响应；它只会进入历史。');
  try {
    const data = await api.echo(1600, 'late-response-drill');
    state.echoBusy = false;
    finishOp(seq, {
      status: 'stale', revision: data.state?.revision,
      message: '迟到的迁移响应已返回',
    });
    const top = state.history[0];
    if (top && top.seq === seq) {
      top.stale = true;
      top.status = 'stale';
      top.note = state.confirmation?.confirmed
        ? '迟到响应已归档，未覆盖已完成确认'
        : '迟到响应已归档，未覆盖当前主状态';
    }
    notify('history');
    notify('sample');
    toast(state.confirmation?.confirmed
      ? '迟到响应已归档，没有覆盖已完成确认。'
      : '迟到响应已归档，没有覆盖当前主状态。', 'warn');
  } catch (err) {
    state.echoBusy = false;
    finishOp(seq, { status: 'invalid', message: err.message });
    notify('sample');
    toast(`迟到响应演练失败：${err.message}`, 'error');
  }
}

export function showModal({ kicker = '迁移提示', title = '', body = '', primary = '知道了', extra = '' }) {
  const modal = document.getElementById('modal');
  if (!modal) return;
  setText('modal-kicker', kicker);
  setText('modal-title', title);
  const bodyEl = document.getElementById('modal-body');
  if (bodyEl) bodyEl.innerHTML = `${body}${extra ? `<div class="actions" style="margin-top:.7rem">${extra}</div>` : ''}`;
  const primaryBtn = document.getElementById('modal-primary');
  if (primaryBtn) {
    primaryBtn.textContent = primary;
    primaryBtn.onclick = closeModal;
  }
  modal.hidden = false;
  document.body.style.overflow = 'hidden';
}

export function closeModal() {
  const modal = document.getElementById('modal');
  if (modal) modal.hidden = true;
  document.body.style.overflow = '';
}

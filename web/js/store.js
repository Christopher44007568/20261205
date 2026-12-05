const listeners = new Set();
let toastTimer = null;

export const state = {
  ready: false,
  serviceOK: false,
  step: 1,
  snapshot: null,
  plan: null,
  counts: null,
  overrides: {},
  manualTouched: {},
  validationSeq: 0,
  execution: {
    status: 'idle', result: null, failed: [], attempt: 0,
    runId: null, baseRevision: 0, injectFailure: false,
  },
  confirmation: null,
  confirmedRunId: null,
  lastCommitted: null,
  legacy: null,
  history: [],
  opSeq: 0,
  currentOp: null,
  sample: null,
  sampleFetches: 0,
  sampleSignature: null,
  echoBusy: false,
  busy: false,
  toast: null,
  serverRuns: [],
};

export function subscribe(fn) {
  listeners.add(fn);
  return () => listeners.delete(fn);
}

export function notify(reason = '') {
  for (const fn of listeners) fn(reason);
}

export function keyOf(kind, id) {
  return `${kind}/${id}`;
}

export function applyStatePayload(payload, reason = 'state') {
  if (!payload) return;
  state.snapshot = payload;
  state.counts = payload.counts || state.counts;
  state.legacy = payload.legacy_entry || state.legacy;
  state.serverRuns = payload.history || state.serverRuns;
  state.confirmedRunId = payload.confirmed_run_id || null;
  if (payload.phase === 'migrated' && payload.migrated_run_id) {
    state.lastCommitted = { runId: payload.migrated_run_id, revision: payload.revision };
  }
  state.confirmation = payload.confirmed ? {
    confirmed: true,
    confirmed_run_id: payload.confirmed_run_id,
    revision: payload.revision,
    confirmed_at: payload.confirmed_at,
  } : state.confirmation;
  notify(reason);
}

export function setPlan(plan, reason = 'plan') {
  state.plan = plan;
  if (plan?.counts) state.counts = plan.counts;
  notify(reason);
}

export function setStep(step) {
  state.step = Math.max(1, Math.min(4, step));
  notify('step');
}

export function beginOp(action, label) {
  state.opSeq += 1;
  const seq = state.opSeq;
  for (const item of state.history) {
    if (item.current) {
      item.current = false;
      item.archived = true;
      if (item.status === 'pending') {
        item.status = 'archived';
        item.note = '新操作已开始，旧响应转入历史';
      }
    }
  }
  if (state.currentOp?.status === 'pending') {
    state.currentOp.current = false;
    state.currentOp.archived = true;
    state.currentOp.status = 'archived';
    state.currentOp.note = '新操作已开始，旧响应转入历史';
    state.history.unshift(state.currentOp);
  }
  state.currentOp = {
    seq, action, label, startedAt: new Date().toISOString(),
    status: 'pending', current: true, stale: false, note: '',
  };
  notify('history');
  return seq;
}

export function finishOp(seq, record) {
  const finished = {
    seq,
    ...record,
    finishedAt: new Date().toISOString(),
    stale: false,
    current: seq === state.opSeq,
  };
  if (seq !== state.opSeq) {
    finished.current = false;
    finished.status = 'stale';
    finished.stale = true;
    finished.note = '迟到响应已归档，未覆盖当前已完成的结果';
    state.history.unshift(finished);
    notify('history');
    return false;
  }
  if (state.currentOp) {
    finished.action = state.currentOp.action;
    finished.label = state.currentOp.label;
    finished.startedAt = state.currentOp.startedAt;
  }
  for (const item of state.history) item.current = false;
  state.history.unshift(finished);
  state.currentOp = null;
  notify('history');
  return true;
}

export function pushHistory(record) {
  for (const item of state.history) item.current = false;
  state.history.unshift({ current: false, stale: false, ...record });
  notify('history');
}

export function setExecution(patch, reason = 'execution') {
  state.execution = { ...state.execution, ...patch };
  notify(reason);
}

export function setConfirmation(confirmation) {
  state.confirmation = confirmation;
  state.confirmedRunId = confirmation?.confirmed_run_id || null;
  notify('confirmation');
}

export function setLegacy(legacy, reason = 'legacy') {
  state.legacy = legacy;
  notify(reason);
}

export function setSample(sample, meta = {}) {
  state.sample = sample;
  state.sampleFetches += 1;
  if (sample?.signature) state.sampleSignature = sample.signature;
  state.sampleMeta = meta;
  notify('sample');
}

export function toast(message, type = 'info') {
  state.toast = { message, type, at: new Date().toISOString() };
  notify('toast');
  if (toastTimer) clearTimeout(toastTimer);
  toastTimer = setTimeout(() => {
    state.toast = null;
    notify('toast');
  }, 4200);
}

export function resetLocal() {
  state.step = 1;
  state.overrides = {};
  state.manualTouched = {};
  state.validationSeq = 0;
  state.execution = {
    status: 'idle', result: null, failed: [], attempt: 0,
    runId: null, baseRevision: 0, injectFailure: false,
  };
  state.confirmation = null;
  state.confirmedRunId = null;
  state.lastCommitted = null;
  state.legacy = null;
  state.history = [];
  state.opSeq = 0;
  state.currentOp = null;
  state.echoBusy = false;
  notify('reset');
}

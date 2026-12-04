// 应用状态：构建器视图与矩阵视图共享同一份条件，保证双向同步。

import {
  buildQueryText, createCondition, dedupeConditions, findConflicts,
} from './match.js';

const listeners = new Set();

const state = {
  bizId: 'BIZ-1001',
  sample: null,
  sampleStatus: 'idle', // idle | loading | ok | empty | failure
  statusMessage: '',
  lastResponse: null,
  history: [],
  // 构建器条件（两个视图共享）
  conditions: [],
  mediaType: 'all',
  // 环境
  realEnv: null,
  simulation: null,
  support: {},
  // 已确认选择：componentId -> selection，确认后不被视图同步反向改写
  locked: {},
  // 保存前语法校验结果
  validation: { status: 'idle', message: '', canonical: '' },
};

export function getState() {
  return state;
}

export function subscribe(fn) {
  listeners.add(fn);
  return () => listeners.delete(fn);
}

export function notify(reason) {
  for (const fn of listeners) fn(reason);
}

export function setBizId(bizId) {
  state.bizId = bizId;
  notify('bizId');
}

export function setSampleResult(result) {
  // 旧响应转入历史：已有样例被新响应替换时归档。
  if (state.sample && result.kind === 'ok' &&
      state.sample.revision !== result.sample.revision) {
    state.history.unshift({ ...state.sample, archivedAt: new Date().toISOString() });
  }
  state.sampleStatus = result.kind;
  state.statusMessage = result.message || '';
  state.sample = result.kind === 'ok' ? result.sample : state.sample;
  state.lastResponse = { at: new Date().toISOString(), ...result };
  notify('sample');
}

export function setHistory(history) {
  state.history = history;
  notify('history');
}

export function setEnv({ realEnv, simulation, support }) {
  if (realEnv) state.realEnv = realEnv;
  if (simulation) state.simulation = simulation;
  if (support) state.support = support;
  notify('env');
}

export function patchSimulation(patch) {
  Object.assign(state.simulation, patch);
  // 用户启用方向或指针模拟后重算组件版本（notify 触发重新渲染/匹配）。
  notify('simulation');
}

export function resetSimulation() {
  for (const key of Object.keys(state.simulation)) state.simulation[key] = null;
  notify('simulation');
}

export function addCondition(feature, op, value) {
  state.conditions.push(createCondition(feature, op, value));
  state.conditions = dedupeConditions(state.conditions);
  notify('conditions');
}

export function updateCondition(id, patch) {
  const c = state.conditions.find((item) => item.id === id);
  if (!c) return;
  Object.assign(c, patch);
  state.conditions = dedupeConditions(state.conditions);
  notify('conditions');
}

export function removeCondition(id) {
  state.conditions = state.conditions.filter((c) => c.id !== id);
  notify('conditions');
}

// 第二视图（矩阵）回写条件：已确认的查询选择不能被反向改写。
export function replaceConditions(next) {
  state.conditions = dedupeConditions(next);
  notify('conditions');
}

export function currentQueryText() {
  return buildQueryText(state.conditions, state.mediaType);
}

export function currentConflicts() {
  return findConflicts(state.conditions);
}

export function setValidation(validation) {
  state.validation = validation;
  notify('validation');
}

export function lockSelection(componentId, selection) {
  state.locked[componentId] = selection;
  notify('locked');
}

export function unlockSelection(componentId) {
  delete state.locked[componentId];
  notify('locked');
}

export function loadLocked(selections) {
  state.locked = {};
  for (const sel of selections) state.locked[sel.componentId] = sel;
  notify('locked');
}

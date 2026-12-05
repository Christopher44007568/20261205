import { createRequestGuard, hasPersistedProof, verifyRunRecord } from './core.js';
import { fetchRunRecord } from './api.js';
import { renderSummary, renderLateRecords } from './render.js';

export const els = {
  serviceVersion: document.getElementById('service-version'),
  persistencePill: document.getElementById('persistence-pill'),
  versionPill: document.getElementById('version-pill'),
  loadContext: document.getElementById('load-context'),
  summary: document.getElementById('summary'),
  notice: document.getElementById('notice'),
  cards: document.getElementById('cards'),
  lateList: document.getElementById('late-list'),
  lateCount: document.getElementById('late-count'),
  btnReload: document.getElementById('btn-reload'),
  btnLateDemo: document.getElementById('btn-late-demo'),
  btnClearLate: document.getElementById('btn-clear-late'),
};

export const guard = createRequestGuard();

export const state = {
  bundle: null,
  results: new Map(),
  drafts: new Map(),
  overrides: new Map(),
  late: [],
  latestProof: null,
  manifestCacheKey: 'font-fallback-manifest-v1',
};

let noticeTimer = null;

export function setNotice(message, tone = 'info', timeoutMs = 6000) {
  if (!els.notice) return;
  els.notice.hidden = false;
  els.notice.className = `notice notice-${tone}`;
  els.notice.textContent = message;
  if (noticeTimer) clearTimeout(noticeTimer);
  if (timeoutMs > 0) {
    noticeTimer = setTimeout(() => {
      els.notice.hidden = true;
    }, timeoutMs);
  }
}

export function cardEl(languageId) {
  return els.cards.querySelector(`.lang-card[data-lang-id="${languageId}"]`);
}

export function renderSummaryOnly() {
  if (!els.summary) return;
  els.summary.innerHTML = renderSummary([...state.results.values()], state.latestProof);
}

export function renderLate() {
  if (!els.lateList || !els.lateCount) return;
  els.lateList.innerHTML = renderLateRecords(state.late);
  els.lateCount.textContent = String(state.late.length);
}

export function setPersistencePill(proof, runId) {
  if (!els.persistencePill) return;
  if (proof?.persisted && proof.readBack) {
    els.persistencePill.textContent = `已真实落盘并回读 · ${runId || proof.runId}`;
    els.persistencePill.className = 'pill pill-ok';
  } else {
    els.persistencePill.textContent = '落盘证明缺失';
    els.persistencePill.className = 'pill pill-error';
  }
}

export async function confirmPersistence(envelope) {
  if (!hasPersistedProof(envelope)) {
    throw new Error('响应缺少持久化证明（persisted/readBack/runId/sha256），不能显示完成');
  }
  const record = await fetchRunRecord(envelope.persistence.runId);
  if (!verifyRunRecord(record, envelope.persistence)) {
    throw new Error(`运行记录 ${envelope.persistence.runId} 回读校验失败`);
  }
  return record;
}

export function readCachedManifest() {
  try {
    const raw = localStorage.getItem(state.manifestCacheKey);
    return raw ? JSON.parse(raw) : null;
  } catch {
    return null;
  }
}

export function writeCachedManifest(bundle) {
  try {
    localStorage.setItem(state.manifestCacheKey, JSON.stringify(bundle));
  } catch {
    // 缓存只是加载失败时的上下文兜底；隐私模式或配额不足不影响主流程。
  }
}

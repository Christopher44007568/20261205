// History drawer. Opening it never touches the in-progress selection; the
// drawer is a separate panel driven by the same shared store.

import { formatLongDate } from './dateutil.js';
import { t } from './i18n.js';
import { api } from './api.js';
import { applySelection } from './form.js';
import {
  getState,
  setHistory,
  setNotice,
  subscribe,
  toggleHistory,
} from './state.js';

const root = () => document.getElementById('history-drawer');

export async function refreshHistory() {
  const state = getState();
  const result = await api.history(state.ownerId);
  if (result.ok) setHistory(result.payload.records || []);
}

// Legacy replay. The backend refuses to restore unfinished content unless
// the embedded owner matches the current user; on refusal we only show the
// localized denial notice and keep the current selection untouched.
export async function replayLegacy(operation) {
  const state = getState();
  const result = await api.importLegacy(state.ownerId, operation);
  if (!result.ok) {
    setNotice(result.payload.code === 'OWNER_MISMATCH'
      ? t(state.locale, 'importDenied')
      : t(state.locale, 'serverError'));
    return null;
  }
  applySelection(result.payload.draft);
  setNotice(t(state.locale, 'importRestored'));
  return result.payload.draft;
}

function renderHistory() {
  const state = getState();
  const el = root();
  if (!el) return;
  el.classList.toggle('is-open', state.historyOpen);
  el.setAttribute('aria-hidden', String(!state.historyOpen));

  const rows = state.history.length === 0
    ? `<p class="dlr-empty">${t(state.locale, 'emptyHistory')}</p>`
    : state.history.map((r) => `
      <li class="dlr-history-item" data-record='${JSON.stringify(r).replaceAll("'", "&#39;")}'>
        <span class="dlr-history-dates">
          ${formatLongDate(r.startDate, state.locale, r.timezone)} →
          ${formatLongDate(r.endDate, state.locale, r.timezone)}
        </span>
        <span class="dlr-history-tz">${r.timezone}</span>
        <span class="dlr-history-utc">${r.startUtc} → ${r.endUtc}</span>
      </li>`).join('');

  el.innerHTML = `
    <div class="dlr-drawer-head">
      <h2>${t(state.locale, 'history')}</h2>
      <button type="button" id="history-close">${t(state.locale, 'closeHistory')}</button>
    </div>
    <ul class="dlr-history-list">${rows}</ul>`;
}

function onClick(event) {
  if (event.target.id === 'history-close') {
    toggleHistory(false);
    return;
  }
  const item = event.target.closest('.dlr-history-item');
  if (item) {
    // Replaying a completed record loads it into the editor; the drawer
    // stays open so the current operation can continue side by side.
    applySelection(JSON.parse(item.dataset.record));
  }
}

export function mountHistory() {
  root().addEventListener('click', onClick);
  document.getElementById('history-open').addEventListener('click', async () => {
    toggleHistory(true);
    await refreshHistory();
  });
  subscribe(renderHistory);
}

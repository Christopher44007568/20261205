// Form view: editable localized inputs, timezone/locale switches, derived UTC
// boundary readout and the guarded submit action.

import { formatLongDate } from './dateutil.js';
import { explainValidation, t } from './i18n.js';
import { api } from './api.js';
import {
  boundaries,
  getState,
  setField,
  setLocale,
  setNotice,
  setRange,
  setTimezone,
  snapshotForAPI,
  subscribe,
  validationResult,
} from './state.js';

export const TIMEZONES = [
  'UTC',
  'Asia/Shanghai',
  'Asia/Tokyo',
  'Europe/London',
  'America/New_York',
  'America/Los_Angeles',
];

const root = () => document.getElementById('form-view');

// Dynamic content is patched in place so typing never rebuilds (and blurs)
// the inputs; the static shell is built once in mountForm.
function renderForm() {
  const state = getState();
  const el = root();
  if (!el) return;
  const check = validationResult();
  const bounds = boundaries();

  setValueIfDifferent('start-input', state.startISO);
  setValueIfDifferent('end-input', state.endISO);
  setValueIfDifferent('tz-select', state.timezone);
  setValueIfDifferent('locale-select', state.locale);

  const endInput = document.getElementById('end-input');
  const hasEndError = check.fields.some((f) => f.field === 'endDate');
  endInput.classList.toggle('has-error', hasEndError);

  document.getElementById('local-summary').textContent = localSummary(state);
  document.getElementById('utc-summary').textContent = bounds
    ? `${bounds.startUtc} → ${bounds.endUtc}` : '—';
  document.getElementById('form-error').textContent = check.valid
    ? '' : explainValidation(state.locale, check.fields);
  document.getElementById('submit-btn').disabled = !check.valid;
  document.getElementById('form-notice').textContent = state.notice;
}

function setValueIfDifferent(id, value) {
  const node = document.getElementById(id);
  if (node && node.value !== value) node.value = value;
}

function localSummary(state) {
  if (!state.startISO && !state.endISO) return '—';
  const start = formatLongDate(state.startISO, state.locale, state.timezone) || '…';
  const end = formatLongDate(state.endISO, state.locale, state.timezone) || '…';
  return `${start} → ${end}`;
}

async function onSubmit() {
  const state = getState();
  const check = validationResult();
  // Defense in depth: keep the invalid input on screen and never send it.
  if (!check.valid) {
    setNotice(t(state.locale, 'queryBlocked'));
    return;
  }
  const result = await api.query(state.ownerId, snapshotForAPI());
  if (!result.ok) {
    setNotice(explainValidation(state.locale, result.payload.fields));
    return;
  }
  setNotice(`${t(state.locale, 'boundaryLabel')}: ${result.payload.boundary.startUtc} → ${result.payload.boundary.endUtc}`);
}

async function onSaveDraft() {
  const state = getState();
  const result = await api.saveDraft(state.ownerId, {
    startDate: state.startISO,
    endDate: state.endISO,
    timezone: state.timezone,
    locale: state.locale,
  });
  if (result.ok) setNotice(t(state.locale, 'draftSaved'));
}

function onChange(event) {
  const field = event.target.dataset.field;
  if (field) setField(field, event.target.value);
  if (event.target.id === 'tz-select') setTimezone(event.target.value);
  if (event.target.id === 'locale-select') setLocale(event.target.value);
}

function onClick(event) {
  if (event.target.id === 'submit-btn') onSubmit();
  if (event.target.id === 'draft-btn') onSaveDraft();
}

export function mountForm() {
  buildShell();
  const el = root();
  el.addEventListener('change', onChange);
  el.addEventListener('click', onClick);
  subscribe(renderForm);
  renderForm();
}

// Static structure; labels/button text are refreshed on locale changes via
// the chrome renderer and on each update below.
function buildShell() {
  const state = getState();
  const el = root();
  el.innerHTML = `
    <div class="dlr-field">
      <label for="start-input" id="start-label">${t(state.locale, 'startLabel')}</label>
      <input id="start-input" type="date" data-field="startDate" autocomplete="off">
    </div>
    <div class="dlr-field">
      <label for="end-input" id="end-label">${t(state.locale, 'endLabel')}</label>
      <input id="end-input" type="date" data-field="endDate" autocomplete="off">
    </div>
    <div class="dlr-field">
      <label for="tz-select" id="tz-label">${t(state.locale, 'timezoneLabel')}</label>
      <select id="tz-select">
        ${TIMEZONES.map((tz) => `<option value="${tz}">${tz}</option>`).join('')}
      </select>
    </div>
    <div class="dlr-field">
      <label for="locale-select" id="locale-label">${t(state.locale, 'localeLabel')}</label>
      <select id="locale-select">
        ${['en-US', 'zh-CN', 'ja-JP'].map((tag) => `<option value="${tag}">${tag}</option>`).join('')}
      </select>
    </div>
    <div class="dlr-readout" aria-live="polite">
      <strong id="local-label">${t(state.locale, 'localLabel')}</strong>
      <span id="local-summary"></span>
      <strong id="boundary-label">${t(state.locale, 'boundaryLabel')}</strong>
      <span class="dlr-utc" id="utc-summary"></span>
    </div>
    <p class="dlr-error" id="form-error" role="alert"></p>
    <div class="dlr-actions">
      <button type="button" id="submit-btn">${t(state.locale, 'submit')}</button>
      <button type="button" id="draft-btn">${t(state.locale, 'saveDraft')}</button>
    </div>
    <p class="dlr-notice" id="form-notice" aria-live="polite"></p>`;

  // Keep chrome text in sync when the display language changes.
  subscribe(() => {
    const current = getState();
    document.getElementById('start-label').textContent = t(current.locale, 'startLabel');
    document.getElementById('end-label').textContent = t(current.locale, 'endLabel');
    document.getElementById('tz-label').textContent = t(current.locale, 'timezoneLabel');
    document.getElementById('locale-label').textContent = t(current.locale, 'localeLabel');
    document.getElementById('local-label').textContent = t(current.locale, 'localLabel');
    document.getElementById('boundary-label').textContent = t(current.locale, 'boundaryLabel');
    document.getElementById('submit-btn').textContent = t(current.locale, 'submit');
    document.getElementById('draft-btn').textContent = t(current.locale, 'saveDraft');
  });
}

// Used by history replay and legacy import: values are pushed through the
// same shared-store path as manual picks.
export function applySelection(range) {
  setRange(range.startDate || '', range.endDate || '');
  if (range.timezone) setTimezone(range.timezone);
  if (range.locale) setLocale(range.locale);
}

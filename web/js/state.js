// Shared application state. Every view subscribes to the same store, so the
// calendar and form stay in sync and the history drawer can open without
// disturbing the in-progress selection.

import {
  endBoundaryUTC,
  isEndBeforeStart,
  parseISO,
  startBoundaryUTC,
} from './dateutil.js';

const listeners = new Set();

// selectedISO holds the localized calendar dates and is NEVER reset by a
// timezone or locale change; only the derived UTC boundaries are recomputed.
const state = {
  ownerId: loadOwner(),
  locale: 'zh-CN',
  timezone: 'Asia/Shanghai',
  startISO: '',
  endISO: '',
  focusISO: '', // keyboard focus date, kept inside the visible month
  leftMonth: null, // {y, m} for the first calendar
  rightMonth: null, // second calendar, always one month later
  notice: '', // transient status line
  history: [],
  historyOpen: false,
};

function loadOwner() {
  try {
    let id = localStorage.getItem('daterange.ownerId');
    if (!id) {
      id = `u-${Math.random().toString(36).slice(2, 10)}`;
      localStorage.setItem('daterange.ownerId', id);
    }
    return id;
  } catch {
    return 'u-anonymous';
  }
}

export function getState() {
  return state;
}

export function subscribe(fn) {
  listeners.add(fn);
  return () => listeners.delete(fn);
}

export function notify() {
  for (const fn of listeners) fn(state);
}

export function validationResult() {
  const fields = [];
  if (!state.startISO) {
    fields.push({ field: 'startDate', code: 'MISSING_FIELD' });
  } else if (!parseISO(state.startISO)) {
    fields.push({ field: 'startDate', code: 'INVALID_DATE' });
  }
  if (!state.endISO) {
    fields.push({ field: 'endDate', code: 'MISSING_FIELD' });
  } else if (!parseISO(state.endISO)) {
    fields.push({ field: 'endDate', code: 'INVALID_DATE' });
  }
  if (isEndBeforeStart(state.startISO, state.endISO)) {
    fields.push({ field: 'endDate', code: 'END_BEFORE_START' });
  }
  return { valid: fields.length === 0, fields };
}

// Absolute boundaries are derived from the localized dates and the current
// timezone. Switching timezone only reruns this derivation.
export function boundaries() {
  if (!parseISO(state.startISO) || !parseISO(state.endISO)) return null;
  return {
    startUtc: startBoundaryUTC(state.startISO, state.timezone),
    endUtc: endBoundaryUTC(state.endISO, state.timezone),
  };
}

export function ensureMonths() {
  if (!state.leftMonth) {
    const base = parseISO(state.startISO) || todayParts();
    state.leftMonth = { y: base.y, m: base.m };
    state.rightMonth = shiftMonth(state.leftMonth, 1);
  }
}

function shiftMonth(month, delta) {
  const total = month.y * 12 + (month.m - 1) + delta;
  return { y: Math.floor(total / 12), m: (total % 12) + 1 };
}

function todayParts() {
  const now = new Date();
  return { y: now.getFullYear(), m: now.getMonth() + 1, d: now.getDate() };
}

export function setRange(startISO, endISO) {
  state.startISO = startISO || '';
  state.endISO = endISO || '';
  if (state.startISO && parseISO(state.startISO)) {
    const parts = parseISO(state.startISO);
    state.leftMonth = { y: parts.y, m: parts.m };
    state.rightMonth = shiftMonth(state.leftMonth, 1);
    state.focusISO = state.startISO;
  }
  state.notice = '';
  notify();
}

// Picking on the calendar: first click starts, second click completes the
// range (normalized so start <= end). Re-clicking starts a fresh range.
export function pickDate(iso) {
  if (!state.startISO || (state.startISO && state.endISO)) {
    setRange(iso, '');
    return;
  }
  if (iso < state.startISO) {
    setRange(iso, state.startISO);
  } else {
    state.endISO = iso;
    state.focusISO = iso;
    state.notice = '';
    notify();
  }
}

// The invalid input stays visible; we only mark the problem and block submit.
export function setField(field, value) {
  if (field === 'startDate') state.startISO = value;
  if (field === 'endDate') state.endISO = value;
  state.notice = '';
  notify();
}

// Recompute boundaries only: the localized calendar values are preserved.
export function setTimezone(timezone) {
  if (state.timezone === timezone) return;
  state.timezone = timezone;
  notify();
}

export function setLocale(locale) {
  state.locale = locale;
  notify();
}

export function shiftVisibleMonth(delta) {
  ensureMonths();
  state.leftMonth = shiftMonth(state.leftMonth, delta);
  state.rightMonth = shiftMonth(state.rightMonth, delta);
  keepFocusInVisibleMonth();
  notify();
}

// Keyboard navigation. Moving past a month boundary slides both calendars so
// the focused date always belongs to the currently visible month.
export function moveFocus(deltaDays) {
  ensureMonths();
  const base = parseISO(state.focusISO) || parseISO(state.startISO) || todayParts();
  const utc = Date.UTC(base.y, base.m - 1, base.d) + deltaDays * 86400000;
  const next = new Date(utc);
  const parts = { y: next.getUTCFullYear(), m: next.getUTCMonth() + 1, d: next.getUTCDate() };
  const iso = `${parts.y}-${String(parts.m).padStart(2, '0')}-${String(parts.d).padStart(2, '0')}`;
  state.focusISO = iso;

  const inLeft = parts.y === state.leftMonth.y && parts.m === state.leftMonth.m;
  const inRight = parts.y === state.rightMonth.y && parts.m === state.rightMonth.m;
  if (!inLeft && !inRight) {
    state.leftMonth = { y: parts.y, m: parts.m };
    state.rightMonth = shiftMonth(state.leftMonth, 1);
  }
  notify();
  return iso;
}

function keepFocusInVisibleMonth() {
  const focus = parseISO(state.focusISO);
  if (!focus) return;
  const inLeft = focus.y === state.leftMonth.y && focus.m === state.leftMonth.m;
  const inRight = focus.y === state.rightMonth.y && focus.m === state.rightMonth.m;
  if (!inLeft && !inRight) {
    state.focusISO = `${state.leftMonth.y}-${String(state.leftMonth.m).padStart(2, '0')}-01`;
  }
}

export function setNotice(message) {
  state.notice = message;
  notify();
}

export function setHistory(records) {
  state.history = records;
  notify();
}

export function toggleHistory(open) {
  state.historyOpen = typeof open === 'boolean' ? open : !state.historyOpen;
  notify();
}

export function snapshotForAPI() {
  return {
    startDate: state.startISO,
    endDate: state.endISO,
    timezone: state.timezone,
    locale: state.locale,
  };
}

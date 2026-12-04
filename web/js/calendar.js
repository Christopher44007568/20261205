// Dual-month calendar. Focus always lives on a cell inside one of the two
// visible months; arrow-key navigation past a boundary slides the months.

import {
  buildMonthGrid,
  localeFirstDay,
  monthTitle,
  weekdayHeaders,
} from './dateutil.js';
import {
  getState,
  ensureMonths,
  moveFocus,
  pickDate,
  shiftVisibleMonth,
  subscribe,
} from './state.js';
import { t } from './i18n.js';

const root = () => document.getElementById('calendar-view');

function cellClass(cell, state) {
  const classes = ['dlr-cell'];
  if (!cell.inMonth) classes.push('is-outside');
  if (cell.iso === state.startISO) classes.push('is-start');
  if (cell.iso === state.endISO) classes.push('is-end');
  if (state.startISO && state.endISO &&
      cell.iso > state.startISO && cell.iso < state.endISO) {
    classes.push('is-in-range');
  }
  if (cell.iso === state.focusISO) classes.push('is-focused');
  return classes.join(' ');
}

function renderMonth(container, month, state) {
  const firstDay = localeFirstDay(state.locale);
  const grid = buildMonthGrid(month.y, month.m, firstDay);
  const headings = weekdayHeaders(state.locale, firstDay);

  container.innerHTML = `
    <div class="dlr-month-title">${monthTitle(month.y, month.m, state.locale)}</div>
    <div class="dlr-weekrow">
      ${headings.map((h) => `<span class="dlr-weekday">${h}</span>`).join('')}
    </div>
    <div class="dlr-grid">
      ${grid.map((cell) => `
        <button type="button" class="${cellClass(cell, state)}"
                data-iso="${cell.iso}"
                ${cell.iso === state.focusISO ? 'data-focused="1"' : ''}>
          ${cell.d}
        </button>`).join('')}
    </div>`;
}

export function renderCalendar() {
  const state = getState();
  const el = root();
  if (!el) return;
  const hadFocus = el.contains(document.activeElement);

  el.innerHTML = `
    <div class="dlr-calendar-toolbar">
      <button type="button" class="dlr-nav" data-nav="-1" aria-label="previous months">‹</button>
      <button type="button" class="dlr-nav" data-nav="1" aria-label="next months">›</button>
    </div>
    <div class="dlr-panels">
      <div class="dlr-panel" data-panel="left"></div>
      <div class="dlr-panel" data-panel="right"></div>
    </div>
    <p class="dlr-hint">${t(state.locale, 'keyboardHint')}</p>`;

  renderMonth(el.querySelector('[data-panel="left"]'), state.leftMonth, state);
  renderMonth(el.querySelector('[data-panel="right"]'), state.rightMonth, state);

  // Only reclaim focus when the user was actually operating the calendar;
  // otherwise rerenders (e.g. typing in the form) must not steal focus.
  if (hadFocus) {
    const focused = el.querySelector('[data-focused="1"]');
    if (focused) focused.focus();
  }
}

function onClick(event) {
  const nav = event.target.closest('[data-nav]');
  if (nav) {
    shiftVisibleMonth(Number(nav.dataset.nav));
    return;
  }
  const cell = event.target.closest('[data-iso]');
  if (cell) pickDate(cell.dataset.iso);
}

// Keyboard: arrows move one day (rows wrap at week boundaries), Home/End jump
// to week ends, PageUp/PageDown change month, Enter selects the focus date.
function onKeydown(event) {
  if (!root()?.contains(event.target)) return;
  const deltas = {
    ArrowLeft: -1, ArrowRight: 1, ArrowUp: -7, ArrowDown: 7,
  };
  if (event.key in deltas) {
    event.preventDefault();
    moveFocus(deltas[event.key]);
  } else if (event.key === 'PageUp') {
    event.preventDefault();
    shiftVisibleMonth(-1);
  } else if (event.key === 'PageDown') {
    event.preventDefault();
    shiftVisibleMonth(1);
  } else if (event.key === 'Enter' || event.key === ' ') {
    const focused = document.activeElement?.closest('[data-iso]');
    if (focused) {
      event.preventDefault();
      pickDate(focused.dataset.iso);
    }
  }
}

export function mountCalendar() {
  const el = root();
  el.addEventListener('click', onClick);
  el.addEventListener('keydown', onKeydown);
  ensureMonths();
  subscribe(renderCalendar);
  renderCalendar();
}

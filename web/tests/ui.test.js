import test from 'node:test';
import assert from 'node:assert/strict';

// Minimal DOM stub: just enough surface for the calendar/form/history
// components to render and dispatch events without a real browser.
let elements;

class StubElement {
  constructor(id = '') {
    this.id = id;
    this.innerHTML = '';
    this.textContent = '';
    this.className = '';
    this.classList = {
      classes: new Set(),
      toggle(name, force) {
        if (force === undefined) force = !this.classes.has(name);
        if (force) this.classes.add(name); else this.classes.delete(name);
      },
      contains(name) { return this.classes.has(name); },
    };
    this.dataset = {};
    this.attributes = {};
    this.listeners = {};
  }
  addEventListener(type, fn) { (this.listeners[type] ||= []).push(fn); }
  dispatch(type, event = {}) {
    for (const fn of this.listeners[type] || []) fn({ ...event, target: event.target || this, preventDefault() {} });
  }
  setAttribute(k, v) { this.attributes[k] = v; }
  querySelector(selector) {
    const key = `${this.id}::${selector}`;
    if (!elements.has(key)) elements.set(key, new StubElement(key));
    return elements.get(key);
  }
  closest() { return null; }
  contains() { return false; }
  focus() {}
}

function stubDocument() {
  elements = new Map();
  globalThis.document = {
    title: '',
    readyState: 'complete',
    getElementById(id) {
      if (!elements.has(id)) elements.set(id, new StubElement(id));
      return elements.get(id);
    },
    activeElement: null,
    addEventListener() {},
  };
  globalThis.localStorage = {
    store: {},
    getItem(k) { return this.store[k] ?? null; },
    setItem(k, v) { this.store[k] = v; },
  };
}

test('calendar and form render from shared state and react to timezone change', async () => {
  stubDocument();
  const state = await import('../js/state.js');
  const calendar = await import('../js/calendar.js');
  const form = await import('../js/form.js');

  calendar.mountCalendar();
  form.mountForm();
  state.setRange('2026-03-28', '2026-04-05');

  const leftPanel = document.getElementById('calendar-view::[data-panel="left"]');
  assert.match(leftPanel.innerHTML, /2026/);
  assert.equal(document.getElementById('start-input').value, '2026-03-28');
  assert.equal(document.getElementById('end-input').value, '2026-04-05');
  assert.match(document.getElementById('utc-summary').textContent, /2026-03-27T16:00:00/);

  state.setTimezone('America/New_York');
  assert.match(document.getElementById('utc-summary').textContent, /2026-03-28T04:00:00/);
  assert.equal(document.getElementById('start-input').value, '2026-03-28'); // retained
});

test('submit stays disabled while end is earlier than start', async () => {
  stubDocument();
  const state = await import('../js/state.js');
  const form = await import('../js/form.js');
  form.mountForm();
  state.setRange('2026-04-05', '2026-03-28');
  assert.equal(document.getElementById('submit-btn').disabled, true);
  assert.equal(document.getElementById('end-input').classList.contains('has-error'), true);
  assert.equal(document.getElementById('end-input').value, '2026-03-28'); // kept on screen
});

test('history drawer opens without clearing the current selection', async () => {
  stubDocument();
  const state = await import('../js/state.js');
  const history = await import('../js/history.js');
  history.mountHistory();
  state.setRange('2026-03-28', '2026-04-05');

  state.toggleHistory(true);
  const drawer = document.getElementById('history-drawer');
  assert.equal(drawer.classList.contains('is-open'), true);
  assert.deepEqual(
    [state.getState().startISO, state.getState().endISO],
    ['2026-03-28', '2026-04-05'],
  );
});

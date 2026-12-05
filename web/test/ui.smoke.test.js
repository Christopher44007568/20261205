import test from 'node:test';
import assert from 'node:assert/strict';

// Minimal DOM shim: enough surface for ui.js to render without a browser.
class El {
  constructor(tag = 'div') {
    this.tagName = tag.toUpperCase();
    this.children = [];
    this.attributes = {};
    this.listeners = {};
    this._html = '';
    this.style = {};
    this.classList = {
      _set: new Set(),
      add: (c) => this.classList._set.add(c),
      remove: (c) => this.classList._set.delete(c),
      has: (c) => this.classList._set.has(c),
    };
    this.value = '';
    this.textContent = '';
    this.dataset = {};
  }
  set innerHTML(value) { this._html = value; this.children = []; }
  get innerHTML() { return this._html; }
  appendChild(child) { this.children.push(child); return child; }
  append(...nodes) { this.children.push(...nodes); }
  addEventListener(type, fn) { (this.listeners[type] ||= []).push(fn); }
  dispatch(type, event = {}) { (this.listeners[type] || []).forEach((fn) => fn(event)); }
  querySelectorAll(selector) {
    if (selector === 'input:checked') return this.children.filter((child) => child.checked);
    return this.children;
  }
  querySelector() { return this.children[0] || (this._html ? this : null); }
  setAttribute(key, value) { this.attributes[key] = value; }
  remove() {}
}

const ids = [
  'btn-start', 'btn-stop', 'btn-rerun', 'btn-before', 'btn-after', 'target-selector',
  'btn-fetch-samples', 'btn-compare', 'version-banner', 'cause-filters', 'container-filter',
  'selector-filter', 'session-filter', 'btn-apply-filters', 'btn-reset-filters', 'filter-count',
  'record-tbody', 'record-count', 'btn-pin-selected', 'btn-report', 'btn-clear', 'pin-list',
  'compare-tbody', 'compare-meta', 'report-list', 'modal', 'modal-title', 'modal-body',
  'modal-confirm', 'modal-cancel', 'collector-state', 'session-label', 'schema-version', 'stage',
];

const registry = new Map(ids.map((id) => [id, new El()]));
global.document = {
  getElementById: (id) => registry.get(id),
  createElement: (tag) => new El(tag),
  createTextNode: (text) => ({ textContent: text }),
  querySelectorAll: () => [],
};

const { createUI } = await import('../static/js/ui.js');

test('ui renders records, pins, reports and comparison rows', async () => {
  const noop = () => {};
  const ui = createUI({
    onStart: noop, onStop: noop, onRerun: noop, onSetBefore: noop, onSetAfter: noop,
    onApplyFilters: noop, onResetFilters: noop, onPinSelected: noop, onRemovePin: noop,
    onReport: noop, onRemoveReport: noop, onClear: noop, onFetchSamples: noop,
    onCompare: noop, onDemo: noop, onModalConfirm: noop, onModalCancel: noop,
  });

  ui.renderRecords(
    [
      { id: 'r1', occurredAt: new Date().toISOString(), cause: 'font-swap', targetId: '#t', selector: '#t', containerId: 'feed', containerPath: 'main#feed', deltaX: 0, deltaY: 9, score: 0.02 },
    ],
    { selected: new Set(), pins: [], protectedIds: new Set(['r1']), onToggle: noop },
  );
  const rendered = registry.get('record-tbody').children.map((row) => row.innerHTML).join('');
  assert.match(rendered, /font-swap/);

  ui.renderPins([{ id: 'p1', label: '#t (font-swap)', selector: '#t', cause: 'font-swap' }]);
  assert.match(registry.get('pin-list').children.map((li) => li.innerHTML).join(''), /font-swap/);

  ui.renderReports(
    [{ id: 'rep1', title: '报告', evidenceIds: ['r1'] }],
    () => [{ id: 'r1' }],
  );
  assert.match(registry.get('report-list').children.map((li) => li.innerHTML).join(''), /证据 1\/1/);

  ui.renderComparison(
    {
      beforeId: 'b', afterId: 'a', pinnedOnly: true,
      rows: [{ selector: '#t', cause: 'font-swap', containerId: 'feed', beforeCount: 2, afterCount: 1, beforeScore: 0.3, afterScore: 0.1, scoreDelta: -0.2, status: 'improved' }],
    },
    { before: { label: 'before' }, after: { label: 'after' } },
  );
  assert.match(registry.get('compare-tbody').children.map((tr) => tr.innerHTML).join(''), /改善/);
  assert.match(registry.get('compare-meta').textContent, /仅固定元素同类场景/);
});

test('version banner surfaces drift and modal toggles', () => {
  const ui = createUI(new Proxy({}, { get: () => () => {} }));
  ui.showVersionBanner({ schemaVersion: '2.0.0', fingerprint: 'fp-x', schemaChanged: true, conditionsChanged: false });
  assert.equal(registry.get('version-banner').classList.has('hidden'), false);
  assert.equal(registry.get('modal').classList.has('hidden'), false);
  ui.hideModal();
  assert.equal(registry.get('modal').classList.has('hidden'), true);
});

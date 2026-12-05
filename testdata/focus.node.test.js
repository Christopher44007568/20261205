import { test } from 'node:test';
import assert from 'node:assert/strict';
import { describeElement, targetFromSource } from '../cmd/server/assets/js/focus.js';
import { classifyTarget } from '../cmd/server/assets/js/path-model.js';

function makeEl(overrides = {}, parent = null) {
  const attrs = new Map(Object.entries(overrides.attrs ?? {}));
  const el = {
    tagName: (overrides.tag ?? 'BUTTON').toUpperCase(),
    id: overrides.id ?? '',
    textContent: overrides.text ?? '',
    value: overrides.value ?? '',
    placeholder: overrides.placeholder ?? '',
    title: overrides.title ?? '',
    alt: overrides.alt ?? '',
    disabled: false,
    isConnected: true,
    parentElement: parent,
    ownerDocument: overrides.ownerDocument ?? undefined,
    getAttribute(name) { return attrs.has(name) ? attrs.get(name) : null; },
    hasAttribute(name) { return attrs.has(name); },
  };
  return el;
}

test('describeElement prefers aria-label and stable data-focus-key', () => {
  const parent = makeEl({ tag: 'SECTION', id: 'projects-section', attrs: { 'data-focus-key': 'region-projects' } });
  const btn = makeEl({
    id: 'trigger-alpha',
    text: '打开「极光看板」',
    attrs: { 'data-focus-key': 'trigger-open-alpha', 'data-control-id': 'card-alpha-open' },
  }, parent);
  const desc = describeElement(btn);
  assert.equal(desc.key, 'trigger-open-alpha');
  assert.equal(desc.keyKind, 'data-focus-key');
  assert.equal(desc.label, '打开「极光看板」');
  assert.match(desc.selector, /data-focus-key/);
  assert.equal(desc.ancestorChain[1].key, 'region-projects');
  assert.equal(desc.ancestorChain[0].key, 'trigger-open-alpha');
});

test('describeElement falls back to id then control id and accessible text', () => {
  const byId = makeEl({ id: 'btn-close', text: '关闭' });
  assert.equal(describeElement(byId).key, 'btn-close');
  assert.equal(describeElement(byId).keyKind, 'id');

  const byControl = makeEl({ attrs: { 'data-control-id': 'row-member-7-edit' }, text: '编辑成员' });
  const desc = describeElement(byControl);
  assert.equal(desc.key, 'row-member-7-edit');
  assert.equal(desc.keyKind, 'data-control-id');
  assert.equal(desc.label, '编辑成员');
});

test('aria-label wins over text content', () => {
  const el = makeEl({ text: '很长的按钮文字', attrs: { 'aria-label': '取消' } });
  assert.equal(describeElement(el).label, '取消');
});

test('targetFromSource keeps ancestor chain for later fallback', () => {
  const list = makeEl({ tag: 'UL', id: 'project-list', attrs: { 'data-focus-key': 'region-project-list' } });
  const card = makeEl({ tag: 'LI', attrs: { 'data-focus-key': 'card-alpha' } }, list);
  const btn = makeEl({ attrs: { 'data-focus-key': 'trigger-open-alpha' }, text: '打开' }, card);
  const target = targetFromSource(describeElement(btn));
  assert.equal(target.key, 'trigger-open-alpha');
  assert.ok(target.ancestorChain.length >= 3);
  assert.equal(target.ancestorChain[2].key, 'region-project-list');
});

test('classifyTarget resolves exact valid target', () => {
  const target = {
    key: 'trigger-open-alpha', keyKind: 'data-focus-key', label: '打开',
    ancestorChain: [{ key: 'trigger-open-alpha', keyKind: 'data-focus-key' }, { key: 'region-project-list', keyKind: 'data-focus-key' }],
  };
  const live = makeEl({ attrs: { 'data-focus-key': 'trigger-open-alpha' } });
  const registry = new Map([['trigger-open-alpha', live], ['region-project-list', makeEl()]]);
  const lookup = (desc) => registry.get(desc.key) ?? null;
  const result = classifyTarget(target, lookup);
  assert.equal(result.status, 'valid');
  assert.equal(result.node, live);
});

test('classifyTarget highlights nearest legal ancestor after content removal', () => {
  const listEl = makeEl({ tag: 'UL', attrs: { 'data-focus-key': 'region-project-list' } });
  const target = {
    key: 'trigger-open-alpha', keyKind: 'data-focus-key', label: '打开极光',
    ancestorChain: [
      { key: 'trigger-open-alpha', keyKind: 'data-focus-key', label: '打开极光' },
      { key: 'card-alpha', keyKind: 'data-focus-key', label: 'Alpha 卡片' },
      { key: 'region-project-list', keyKind: 'data-focus-key', label: '项目列表' },
      { key: 'region-projects', keyKind: 'data-focus-key', label: '项目区' },
    ],
  };
  // The trigger and its card were removed by content change; list survives.
  const registry = new Map([
    ['region-project-list', listEl],
    ['region-projects', makeEl()],
  ]);
  const lookup = (desc) => registry.get(desc.key) ?? null;
  const result = classifyTarget(target, lookup, (node) => node.isConnected !== false);
  assert.equal(result.status, 'ancestor');
  assert.equal(result.ancestor.key, 'region-project-list');
  assert.equal(result.distance, 2);
  assert.equal(result.node, listEl);
});

test('classifyTarget reports missing when no ancestor survives', () => {
  const target = {
    key: 'gone', keyKind: 'id',
    ancestorChain: [{ key: 'gone' }, { key: 'gone-parent' }],
  };
  const result = classifyTarget(target, () => null);
  assert.equal(result.status, 'missing');
});

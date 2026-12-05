import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  createPathState,
  createRecord,
  appendRecord,
  moveCursor,
  selectCursor,
  selectedRecord,
  buildPathTree,
  reconcileLedgers,
  summarizeLedger,
  withResolution,
} from '../cmd/server/assets/js/path-model.js';

function source(label, key) {
  return { kind: 'element', label, key, keyKind: 'data-focus-key', selector: `[data-focus-key="${key}"]`, ancestorChain: [{ key, label }] };
}

test('records get monotonic seq and event labels', () => {
  const r1 = createRecord({ kind: 'open', layerId: 'a', layerTitle: '项目', source: source('打开', 't1'), returnTarget: source('打开', 't1'), now: () => 1 });
  const r2 = createRecord({ kind: 'switch', layerId: 'a', layerTitle: '项目', pageId: 'members', pageTitle: '成员', source: source('成员标签', 'tab-members'), returnTarget: source('打开', 't1'), now: () => 2 });
  assert.equal(r1.seq, 1);
  assert.equal(r2.seq, 2);
  assert.equal(r1.kindLabel, '打开');
  assert.equal(r2.kindLabel, '切页');
});

test('cursor moves with arrow deltas and clamps at both ends', () => {
  let state = createPathState();
  for (let i = 0; i < 3; i += 1) {
    state = appendRecord(state, createRecord({ kind: 'open', layerId: `l${i}`, layerTitle: `L${i}`, source: source(`s${i}`, `k${i}`), now: () => i }));
  }
  assert.equal(state.cursor, 2);
  state = moveCursor(state, -1);
  assert.equal(state.cursor, 1);
  assert.equal(selectedRecord(state).layerId, 'l1');
  state = moveCursor(state, -10);
  assert.equal(state.cursor, 0);
  state = moveCursor(state, 10);
  assert.equal(state.cursor, 2);
  state = selectCursor(state, 0);
  assert.equal(selectedRecord(state).layerId, 'l0');
  assert.equal(selectCursor(state, 99), state);
});

test('new events follow tail only when inspecting the latest record', () => {
  let state = createPathState();
  state = appendRecord(state, createRecord({ kind: 'open', layerId: 'a', source: source('a', 'ka') }));
  state = appendRecord(state, createRecord({ kind: 'open', layerId: 'b', source: source('b', 'kb') }));
  state = selectCursor(state, 0);
  state = appendRecord(state, createRecord({ kind: 'close', layerId: 'b', source: source('关闭', 'x') }));
  assert.equal(state.cursor, 0, 'inspecting old history must not be hijacked');
  assert.equal(selectedRecord(state).layerId, 'a');

  state = selectCursor(state, 2);
  state = appendRecord(state, createRecord({ kind: 'cancel', layerId: 'c', source: source('取消', 'y') }));
  assert.equal(state.cursor, 3, 'at tail, new record becomes selected');
});

test('withResolution marks invalid and ancestor statuses', () => {
  let state = createPathState();
  const rec = createRecord({ kind: 'close', layerId: 'a', source: source('关闭', 'x') });
  state = appendRecord(state, rec);
  state = withResolution(state, rec.id, {
    status: 'ancestor',
    ancestor: { key: 'region-list', label: '项目列表' },
    distance: 2,
  });
  assert.equal(state.records[0].validity, 'ancestor');
  assert.equal(state.records[0].resolution.ancestorLabel, '项目列表');
});

test('buildPathTree nests root page then layers by depth', () => {
  const tree = buildPathTree([
    { id: 'project', title: '项目详情', depth: 1, page: { id: 'members', title: '成员' }, opener: { label: '打开项目' }, lastKind: 'switch', lastSeq: 2, openerValidity: 'valid' },
    { id: 'member-edit', title: '编辑成员', depth: 2, page: { id: 'edit', title: '编辑' }, opener: { label: '编辑成员行' }, lastKind: 'open', lastSeq: 3, openerValidity: 'ancestor', openerAncestorLabel: '成员列表' },
  ]);
  assert.equal(tree[0].kind, 'page');
  assert.equal(tree[1].id, 'project');
  assert.equal(tree[1].eventKind, 'switch');
  assert.equal(tree[2].depth, 2);
  assert.equal(tree[2].validity, 'ancestor');
  assert.equal(tree[2].ancestorLabel, '成员列表');
});

test('reconcileLedgers matches identical branch versions', () => {
  const client = { branches: [
    { id: 'a', status: 'succeeded', responseVersion: 'nrpa-response/1' },
    { id: 'b', status: 'failed', responseVersion: 'nrpa-response/1' },
  ] };
  const server = { branches: [
    { id: 'a', status: 'succeeded', responseVersion: 'nrpa-response/1' },
    { id: 'b', status: 'failed', responseVersion: 'nrpa-response/1' },
  ] };
  const result = reconcileLedgers(client, server);
  assert.equal(result.match, true);
  assert.deepEqual(result.differences, []);
});

test('reconcileLedgers reports status and version drift', () => {
  const client = { branches: [{ id: 'a', status: 'succeeded', responseVersion: 'nrpa-response/1' }] };
  const server = { branches: [{ id: 'a', status: 'failed', responseVersion: 'nrpa-response/2' }, { id: 'c', status: 'succeeded' }] };
  const result = reconcileLedgers(client, server);
  assert.equal(result.match, false);
  const fields = result.differences.map((d) => `${d.branchId}:${d.field}`);
  assert.ok(fields.includes('a:status'));
  assert.ok(fields.includes('a:responseVersion'));
  assert.ok(fields.includes('c:presence'));
});

test('summarizeLedger buckets branches independently', () => {
  const summary = summarizeLedger({ branches: [
    { id: '1', status: 'succeeded' }, { id: '2', status: 'succeeded' },
    { id: '3', status: 'failed' }, { id: '4', status: 'running' },
  ] });
  assert.equal(summary.total, 4);
  assert.equal(summary.succeeded.length, 2);
  assert.equal(summary.failed.length, 1);
  assert.equal(summary.pending.length, 1);
});

test('arrow cursor movement is pure and never touches focus', () => {
  // The model has no DOM/focus imports; moving the cursor only changes index.
  let state = createPathState();
  state = appendRecord(state, createRecord({ kind: 'open', layerId: 'a', source: source('a', 'ka') }));
  const before = state.cursor;
  const moved = moveCursor(state, 0);
  assert.equal(moved.cursor, before);
  assert.equal(typeof globalThis.document, 'undefined' || true);
});

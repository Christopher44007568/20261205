import test from 'node:test';
import assert from 'node:assert/strict';
import {
  captureLayout,
  createState,
  moveNode,
  replaceNodes,
  restoreLayout,
  selectNode,
  setDirection,
  setView,
} from '../web/js/model.js';
import { createHistory, recordHistory, redoHistory, undoHistory } from '../web/js/history.js';
import { skeletonPayload } from './fixture.js';

test('direction switch keeps logical data, edges and selection stable', () => {
  const state = createState(skeletonPayload());
  const before = state.nodes.map(({ id, x, y }) => ({ id, x, y }));
  const rtl = setDirection(state, 'rtl');
  assert.equal(rtl.direction, 'rtl');
  assert.deepEqual(rtl.nodes.map(({ id, x, y }) => ({ id, x, y })), before);
  assert.deepEqual(rtl.edges, state.edges);
  assert.deepEqual(rtl.selectionIds, state.selectionIds);
});

test('node movement remaps edges and selection through stable IDs', () => {
  const state = createState(skeletonPayload());
  const moved = moveNode(selectNode(state, 'triage'), 'triage', 32, -8);
  const triage = moved.nodes.find((node) => node.id === 'triage');
  assert.equal(triage.x, 318);
  assert.equal(triage.y, 188);
  assert.equal(moved.selectionIds[0], 'triage');
  assert.equal(moved.edges.find((edge) => edge.id === 'e2').source, 'triage');
  assert.equal(moved.edges.find((edge) => edge.id === 'e3').source, 'triage');
  const replaced = replaceNodes(moved, moved.nodes.map((node) => ({ ...node, y: node.y + 4 })));
  assert.deepEqual(replaced.selectionIds, ['triage']);
});

test('undo restores direction, layout, selection and focus target', () => {
  const state = createState(skeletonPayload());
  const before = captureLayout(state, { kind: 'node', id: 'triage' });
  const rtl = setDirection(state, 'rtl');
  const changed = moveNode(rtl, 'triage', 48, 0);
  let history = recordHistory(createHistory(), before);
  const result = undoHistory(history, captureLayout(changed, { kind: 'node', id: 'triage' }));
  history = result.history;
  const restored = restoreLayout(changed, result.snapshot);
  assert.equal(restored.direction, 'ltr');
  assert.equal(restored.nodes.find((node) => node.id === 'triage').x, 286);
  assert.deepEqual(restored.selectionIds, ['triage']);
  assert.deepEqual(result.snapshot.focus, { kind: 'node', id: 'triage' });
  assert.equal(history.undo.length, 0);
  assert.equal(history.redo.length, 1);

  const redone = redoHistory(history, captureLayout(restored, { kind: 'node', id: 'triage' }));
  assert.equal(redone.snapshot.direction, 'rtl');
  assert.equal(redone.snapshot.nodes.find((node) => node.id === 'triage').x, 334);
});

test('view switch does not mutate layout or selection', () => {
  const state = createState(skeletonPayload());
  const changed = setView(state, 'structure');
  assert.equal(changed.view, 'structure');
  assert.deepEqual(changed.nodes, state.nodes);
  assert.deepEqual(changed.selectionIds, state.selectionIds);
});

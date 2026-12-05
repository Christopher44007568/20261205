import test from 'node:test';
import assert from 'node:assert/strict';
import { createState, moveNode, selectNode } from '../web/js/model.js';
import { confirmView, syncViews } from '../web/js/sync.js';
import { skeletonPayload } from './fixture.js';

test('sync keeps the most recently confirmed conclusion and archives the old one', () => {
  let state = selectNode(createState(skeletonPayload()), 'triage');
  state = confirmView(state, 'canvas', { now: 1000, focus: { kind: 'node', id: 'triage' } });
  const canvasLayout = state.confirmations.canvas.layout.nodes.find((node) => node.id === 'triage');
  state = moveNode(state, 'triage', 24, 0);
  state = confirmView(state, 'structure', { now: 2000, focus: { kind: 'node', id: 'triage' } });
  const result = syncViews(state, { now: 3000 });

  assert.equal(result.ok, true);
  assert.equal(result.winner.view, 'structure');
  assert.equal(result.state.direction, 'ltr');
  assert.equal(result.state.nodes.find((node) => node.id === 'triage').x, 310);
  assert.equal(result.state.confirmations.canvas, null);
  assert.equal(result.state.confirmations.structure.revision, state.revision);
  assert.equal(result.state.archive.length, 1);
  assert.equal(result.state.archive[0].view, 'canvas');
  assert.equal(result.state.archive[0].layout.nodes.find((node) => node.id === 'triage').x, canvasLayout.x);
});

test('reconfirming a view archives the older result in that view only', () => {
  let state = createState(skeletonPayload());
  state = confirmView(state, 'canvas', { now: 1000 });
  assert.equal(state.archive.length, 0);
  state = moveNode(state, 'triage', 16, 0);
  state = confirmView(state, 'canvas', { now: 2000 });
  assert.equal(state.archive.length, 1);
  assert.equal(state.archive[0].view, 'canvas');
  assert.equal(state.archive[0].revision, 1);
  assert.equal(state.confirmations.canvas.revision, state.revision);
  assert.equal(state.confirmations.structure, null);
});

test('latest confirmation timestamp wins even when another view has a higher revision', () => {
  let state = createState(skeletonPayload());
  state = confirmView(state, 'canvas', { now: 1000 });
  state = moveNode(state, 'triage', 24, 0);
  state = confirmView(state, 'canvas', { now: 1100 });
  state = confirmView(state, 'structure', { now: 2500 });
  const result = syncViews(state, { now: 3000 });
  assert.equal(result.winner.view, 'structure');
  assert.equal(result.state.confirmations.canvas, null);
  assert.equal(result.state.archive.at(0).view, 'canvas');
});

test('sync refuses to choose a conclusion until both views are confirmed', () => {
  let state = createState(skeletonPayload());
  state = confirmView(state, 'canvas', { now: 1000 });
  const result = syncViews(state, { now: 2000 });
  assert.equal(result.ok, false);
  assert.equal(result.reason, 'both-views-must-be-confirmed');
});

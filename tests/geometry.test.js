import test from 'node:test';
import assert from 'node:assert/strict';
import {
  edgeGeometry,
  pointerDeltaToLogical,
  visualRect,
  visualX,
} from '../web/js/geometry.js';
import { createState, moveNode } from '../web/js/model.js';
import { skeletonPayload } from './fixture.js';

const canvas = { width: 960, height: 600 };
const node = { id: 'n', x: 100, y: 40, width: 180, height: 90 };

test('visual position mirrors around the inline axis in RTL', () => {
  assert.equal(visualX(node, canvas.width, 'ltr'), 100);
  assert.equal(visualX(node, canvas.width, 'rtl'), 680);
  assert.deepEqual(visualRect(node, canvas, 'rtl'), { x: 680, y: 40, width: 180, height: 90 });
});

test('pointer movement converts to logical movement separately from icons and menus', () => {
  assert.deepEqual(pointerDeltaToLogical(64, 12, 'ltr'), { x: 64, y: 12 });
  assert.deepEqual(pointerDeltaToLogical(64, 12, 'rtl'), { x: -64, y: 12 });
});

test('dragging a node to logical right in RTL moves its model x forward', () => {
  const state = createState(skeletonPayload());
  const rtl = { ...state, direction: 'rtl' };
  const before = visualX(rtl.nodes.find((item) => item.id === 'triage'), canvas.width, 'rtl');
  const logical = pointerDeltaToLogical(-48, 0, 'rtl');
  const moved = moveNode(rtl, 'triage', logical.x, logical.y);
  const triage = moved.nodes.find((item) => item.id === 'triage');
  const after = visualX(triage, canvas.width, 'rtl');
  assert.equal(triage.x, 334);
  assert.equal(after - before, -48);
  assert.deepEqual(moved.selectionIds, ['triage']);
  assert.deepEqual(moved.edges, state.edges);
});

test('edge arrow geometry follows logical source to target in both directions', () => {
  const state = createState(skeletonPayload());
  const intake = state.nodes.find((item) => item.id === 'intake');
  const triage = state.nodes.find((item) => item.id === 'triage');
  const ltr = edgeGeometry(intake, triage, canvas, 'ltr');
  const rtl = edgeGeometry(intake, triage, canvas, 'rtl');
  assert.ok(ltr.targetPoint.x > ltr.sourcePoint.x);
  assert.ok(rtl.targetPoint.x < rtl.sourcePoint.x);
});

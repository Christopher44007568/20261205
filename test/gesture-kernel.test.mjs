import { test } from 'node:test';
import assert from 'node:assert/strict';

import {
  GESTURE_CONFIG,
  dominantAxis,
  negotiatePan,
  arbitrateGesture,
  moveItemById,
  moveItemByDelta,
  computeDropIndex,
  SessionGate,
} from '../web/js/kernel.js';

const carousel = { id: 'h-carousel-1', type: 'h-carousel', panX: true, panY: false, drag: false };
const tabs = { id: 'tab-strip', type: 'h-tabs', panX: true, panY: false, drag: false };
const dragList = { id: 'drag-list', type: 'drag-list', panX: false, panY: false, drag: true };
const vScroll = { id: 'vertical-scroller', type: 'v-scroll', panX: false, panY: true, drag: false };

test('阈值常量与任务契约一致', () => {
  assert.equal(GESTURE_CONFIG.moveThresholdPx, 8);
  assert.equal(GESTURE_CONFIG.longPressMs, 420);
  assert.equal(GESTURE_CONFIG.longPressSlopPx, 10);
});

test('dominantAxis：未达阈值不接管，越阈后按主导轴判定', () => {
  assert.equal(dominantAxis(3, 4), null);
  assert.equal(dominantAxis(7, 7), null);
  assert.equal(dominantAxis(12, 2), 'x');
  assert.equal(dominantAxis(-2, -14), 'y');
  assert.equal(dominantAxis(10, 10), 'x'); // 等幅时水平优先
});

test('negotiatePan：最内层支持该轴的区域获胜', () => {
  const chain = [carousel, dragList, vScroll];
  assert.equal(negotiatePan(chain, 'x').id, 'h-carousel-1');
  assert.equal(negotiatePan(chain, 'y').id, 'vertical-scroller');
  assert.equal(negotiatePan([dragList], 'y'), null);
  assert.equal(negotiatePan([vScroll], 'x'), null);
  assert.equal(negotiatePan([tabs, vScroll], 'x').id, 'tab-strip');
});

test('arbitrateGesture：嵌套轮播内横向滑动归轮播', () => {
  const decision = arbitrateGesture({
    axis: 'x', longPressArmed: false, fromHandle: false,
    pressItemId: 'task-2', candidates: [carousel, dragList, vScroll],
  });
  assert.equal(decision.mode, 'pan');
  assert.equal(decision.ownerId, 'h-carousel-1');
  assert.equal(decision.reason, 'axis-hierarchy');
  assert.deepEqual(decision.trace.map((t) => t.id), ['h-carousel-1', 'drag-list', 'vertical-scroller']);
});

test('arbitrateGesture：轮播内纵向位移穿透到外层纵滚', () => {
  const decision = arbitrateGesture({
    axis: 'y', candidates: [carousel, dragList, vScroll], pressItemId: 'task-2',
  });
  assert.equal(decision.mode, 'pan');
  assert.equal(decision.ownerId, 'vertical-scroller');
});

test('arbitrateGesture：条目本体纵向越阈由外层滚动接管而非拖拽', () => {
  const decision = arbitrateGesture({
    axis: 'y', candidates: [dragList, vScroll], pressItemId: 'task-1',
  });
  assert.equal(decision.ownerId, 'vertical-scroller');
  assert.equal(decision.mode, 'pan');
});

test('arbitrateGesture：长按武装后拖拽列表接管', () => {
  const decision = arbitrateGesture({
    axis: 'y', longPressArmed: true, candidates: [dragList, vScroll], pressItemId: 'task-3',
  });
  assert.equal(decision.mode, 'drag');
  assert.equal(decision.ownerId, 'drag-list');
  assert.equal(decision.reason, 'long-press');
});

test('arbitrateGesture：拖拽手柄越阈立即走拖拽', () => {
  const decision = arbitrateGesture({
    axis: 'y', fromHandle: true, candidates: [dragList, vScroll], pressItemId: 'task-4',
  });
  assert.equal(decision.mode, 'drag');
  assert.equal(decision.ownerId, 'drag-list');
  assert.equal(decision.reason, 'drag-handle');
});

test('arbitrateGesture：无能力区域时不接管', () => {
  const decision = arbitrateGesture({ axis: 'x', candidates: [vScroll], pressItemId: null });
  assert.equal(decision.mode, null);
  assert.equal(decision.ownerId, null);
  assert.equal(decision.reason, 'no-capable-region');
});

test('reorder 纯函数：稳定身份移动与增量移动', () => {
  const ids = ['task-1', 'task-2', 'task-3', 'task-4'];
  assert.deepEqual(moveItemById(ids, 'task-3', 0), ['task-3', 'task-1', 'task-2', 'task-4']);
  assert.deepEqual(moveItemById(ids, 'task-1', 3), ['task-2', 'task-3', 'task-4', 'task-1']);
  assert.deepEqual(moveItemByDelta(ids, 'task-2', -1), ['task-2', 'task-1', 'task-3', 'task-4']);
  assert.deepEqual(moveItemByDelta(ids, 'task-1', -5), ['task-1', 'task-2', 'task-3', 'task-4']);
  assert.deepEqual(moveItemByDelta(ids, 'missing', 1), ids);
});

test('computeDropIndex：按中点计算插入位置', () => {
  const rects = [
    { id: 'a', mid: 100 }, { id: 'b', mid: 200 }, { id: 'c', mid: 300 },
  ];
  assert.equal(computeDropIndex(rects, 50), 0);
  assert.equal(computeDropIndex(rects, 150), 1);
  assert.equal(computeDropIndex(rects, 250), 2);
  assert.equal(computeDropIndex(rects, 400), 3);
});

test('SessionGate：开启、接收、关闭后忽略、新代际恢复', () => {
  const gate = new SessionGate();
  assert.equal(gate.closed, true);
  assert.equal(gate.accept(0), false); // 未开启的初始代际

  const run1 = gate.open('start');
  assert.equal(run1, 1);
  assert.equal(gate.accept(run1), true);
  assert.equal(gate.accept(999), false); // 过期代际

  gate.close('step-failed:direction');
  assert.equal(gate.accept(run1), false); // 关闭后的回包必须忽略
  assert.equal(gate.snapshot().ignored >= 2, true);

  const run2 = gate.open('restart');
  assert.equal(run2, 2);
  assert.equal(gate.closed, false);
  assert.equal(gate.accept(run2), true);
  assert.equal(gate.accept(run1), false); // 旧 runId 永不复活
});

import test from 'node:test';
import assert from 'node:assert/strict';
import { createTimerState, formatTime, hydrate, pause, resume, snapshot, tick } from '../web/js/timer.js';

test('运行中按时间差累加', () => {
  const state = createTimerState(1000);
  tick(state, 3500);
  assert.equal(state.elapsedMs, 2500);
});

test('暂停冻结累计时间，恢复后继续', () => {
  const state = createTimerState(0);
  tick(state, 1000);
  pause(state, 1000);
  tick(state, 5000); // 暂停期间不增加
  assert.equal(state.elapsedMs, 1000);
  assert.equal(state.paused, true);
  resume(state, 5000);
  tick(state, 7500);
  assert.equal(state.elapsedMs, 3500);
  assert.equal(state.paused, false);
});

test('hydrate 恢复暂停态且不把离线时间计入', () => {
  const restored = hydrate({ elapsedMs: 9000, paused: true }, 100000);
  assert.equal(restored.elapsedMs, 9000);
  assert.equal(restored.paused, true);
  assert.equal(restored.pausedAt, 100000);
  tick(restored, 120000);
  assert.equal(restored.elapsedMs, 9000);
});

test('snapshot 与 formatTime 输出稳定', () => {
  const state = createTimerState(0);
  tick(state, 125000);
  assert.equal(formatTime(state.elapsedMs), '02:05');
  const snap = snapshot(state);
  assert.equal(snap.elapsedMs, 125000);
  assert.equal(snap.paused, false);
});

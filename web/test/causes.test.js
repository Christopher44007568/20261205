import test from 'node:test';
import assert from 'node:assert/strict';
import { classifyCause, recordSignal, rectDelta, summarize, CAUSES } from '../static/js/causes.js';

test('classifyCause picks the most recent in-window signal', () => {
  const signals = [];
  recordSignal(signals, CAUSES.INSERTION, 100);
  recordSignal(signals, CAUSES.FONT, 400);
  assert.equal(classifyCause(500, signals, 9000), CAUSES.FONT);
  assert.equal(classifyCause(200, signals, 9000), CAUSES.INSERTION);
});

test('classifyCause falls back to unknown outside the window', () => {
  const signals = [];
  recordSignal(signals, CAUSES.IMAGE, 100);
  assert.equal(classifyCause(5000, signals, 9000), CAUSES.UNKNOWN);
});

test('recordSignal prunes stale entries', () => {
  const signals = [];
  recordSignal(signals, CAUSES.FONT, 0);
  recordSignal(signals, CAUSES.IMAGE, 2000);
  assert.equal(signals.length, 1);
  assert.equal(signals[0].cause, CAUSES.IMAGE);
});

test('rectDelta reports movement and rounds values', () => {
  const delta = rectDelta({ left: 1.004, top: 10 }, { left: 1.004, top: 33.333 });
  assert.equal(delta.deltaX, 0);
  assert.equal(delta.deltaY, 23.33);
  assert.equal(delta.moved, true);
});

test('summarize groups by selector and cause', () => {
  const rows = summarize([
    { selector: '#a', cause: CAUSES.FONT, containerId: 'h', score: 0.1, deltaX: 0, deltaY: 2 },
    { selector: '#a', cause: CAUSES.FONT, containerId: 'h', score: 0.2, deltaX: 0, deltaY: 3 },
    { selector: '#a', cause: CAUSES.IMAGE, containerId: 'h', score: 0.5, deltaX: 0, deltaY: 9 },
  ]);
  assert.equal(rows.length, 2);
  const font = rows.find((row) => row.cause === CAUSES.FONT);
  assert.equal(font.count, 2);
  assert.equal(font.totalScore, 0.3);
});

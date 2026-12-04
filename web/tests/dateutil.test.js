import test from 'node:test';
import assert from 'node:assert/strict';

import {
  addDays,
  addMonths,
  buildMonthGrid,
  endBoundaryUTC,
  formatLongDate,
  isEndBeforeStart,
  localeFirstDay,
  parseISO,
  startBoundaryUTC,
  toISO,
} from '../js/dateutil.js';

test('parses and validates yyyy-MM-dd', () => {
  assert.deepEqual(parseISO('2028-02-29'), { y: 2028, m: 2, d: 29 });
  assert.equal(parseISO('2026-02-29'), null);
  assert.equal(parseISO('2026-13-01'), null);
  assert.equal(parseISO('2026-02-30'), null);
  assert.equal(parseISO('10/03/2026'), null);
});

test('UTC boundaries match the Go backend', () => {
  assert.equal(startBoundaryUTC('2026-03-10', 'Asia/Shanghai'), '2026-03-09T16:00:00.000Z');
  assert.equal(endBoundaryUTC('2026-03-12', 'Asia/Shanghai'), '2026-03-12T16:00:00.000Z');
  assert.equal(startBoundaryUTC('2026-03-08', 'America/New_York'), '2026-03-08T05:00:00.000Z');
  assert.equal(startBoundaryUTC('2026-03-10', 'America/Los_Angeles'), '2026-03-10T07:00:00.000Z');
});

test('switching timezone shifts boundaries while the local date stays fixed', () => {
  const shanghai = startBoundaryUTC('2026-03-10', 'Asia/Shanghai');
  const london = startBoundaryUTC('2026-03-10', 'Europe/London');
  assert.notEqual(shanghai, london);
  assert.equal(london, '2026-03-10T00:00:00.000Z');
});

test('cross-month arithmetic wraps year correctly', () => {
  assert.deepEqual(addMonths(2026, 12, 1), { y: 2027, m: 1 });
  assert.deepEqual(addMonths(2026, 1, -1), { y: 2025, m: 12 });
  assert.deepEqual(addDays({ y: 2026, m: 3, d: 31 }, 1), { y: 2026, m: 4, d: 1 });
  assert.equal(toISO(2026, 4, 1), '2026-04-01');
});

test('month grid always spans six weeks and pads around month edges', () => {
  const grid = buildMonthGrid(2026, 3, 1);
  assert.equal(grid.length, 42);
  assert.equal(grid[0].iso, '2026-02-23');
  assert.equal(grid.at(-1).iso, '2026-04-05');
});

test('end before start detection treats equal dates as valid', () => {
  assert.equal(isEndBeforeStart('2026-03-10', '2026-03-09'), true);
  assert.equal(isEndBeforeStart('2026-03-10', '2026-03-10'), false);
  assert.equal(isEndBeforeStart('2026-03-10', '2026-03-11'), false);
});

test('first weekday and long date formatting follow the locale', () => {
  assert.equal(localeFirstDay('en-US'), 0);
  assert.equal(localeFirstDay('zh-CN'), 1);
  const zh = formatLongDate('2026-03-10', 'zh-CN', 'Asia/Shanghai');
  assert.match(zh, /2026年3月10日/);
  const ja = formatLongDate('2026-03-10', 'ja-JP', 'Asia/Tokyo');
  assert.match(ja, /2026年3月10日/);
});

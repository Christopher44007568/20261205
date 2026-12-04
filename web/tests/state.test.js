import test from 'node:test';
import assert from 'node:assert/strict';

// Each test gets a fresh module graph so the singleton state never leaks.
async function freshState() {
  const url = new URL('../js/state.js', import.meta.url);
  const mod = await import(`${url.href}?v=${Date.now()}-${Math.random()}`);
  return mod;
}

test('timezone switch keeps localized dates and only shifts boundaries', async () => {
  const s = await freshState();
  s.setRange('2026-03-28', '2026-04-05');
  const before = s.boundaries();

  s.setTimezone('America/New_York');
  const state = s.getState();
  assert.equal(state.startISO, '2026-03-28');
  assert.equal(state.endISO, '2026-04-05');

  const after = s.boundaries();
  assert.notEqual(before.startUtc, after.startUtc);
  assert.equal(after.startUtc, '2026-03-28T04:00:00.000Z');
});

test('invalid end date is retained and validation blocks submit', async () => {
  const s = await freshState();
  s.setRange('2026-03-12', '2026-03-10');
  const check = s.validationResult();
  assert.equal(check.valid, false);
  assert.ok(check.fields.some((f) => f.code === 'END_BEFORE_START'));
  // Inputs remain visible instead of being cleared.
  assert.equal(s.getState().endISO, '2026-03-10');
});

test('keyboard navigation across a month boundary keeps focus month visible', async () => {
  const s = await freshState();
  s.setRange('2026-03-31', '2026-04-02');
  // First step stays inside the visible pair (April is the right panel).
  assert.equal(s.moveFocus(1), '2026-04-01');
  assert.deepEqual(s.getState().leftMonth, { y: 2026, m: 3 });

  // Walking out of both visible panels slides the pair onto the focus month.
  for (let i = 0; i < 30; i += 1) s.moveFocus(1);
  const state = s.getState();
  assert.equal(state.focusISO, '2026-05-01');
  assert.deepEqual(state.leftMonth, { y: 2026, m: 5 });
  assert.deepEqual(state.rightMonth, { y: 2026, m: 6 });

  // Moving back one day lands in April and the pair follows.
  s.moveFocus(-1);
  assert.deepEqual(s.getState().leftMonth, { y: 2026, m: 4 });
});

test('page-level month shift keeps focus inside the visible months', async () => {
  const s = await freshState();
  s.setRange('2026-03-10', '2026-03-12');
  s.shiftVisibleMonth(2);
  const state = s.getState();
  assert.deepEqual(state.leftMonth, { y: 2026, m: 5 });
  // Focus could not remain in March; it is pinned to the new visible month.
  assert.equal(state.focusISO, '2026-05-01');
});

test('picking normalizes reversed clicks into start <= end', async () => {
  const s = await freshState();
  s.pickDate('2026-04-05');
  s.pickDate('2026-03-28');
  const state = s.getState();
  assert.equal(state.startISO, '2026-03-28');
  assert.equal(state.endISO, '2026-04-05');
  assert.equal(s.validationResult().valid, true);
});

test('subscribers receive every mutation', async () => {
  const s = await freshState();
  let calls = 0;
  s.subscribe(() => { calls += 1; });
  s.setTimezone('UTC');
  s.setLocale('en-US');
  s.setField('endDate', '2026-03-10');
  assert.ok(calls >= 3);
});

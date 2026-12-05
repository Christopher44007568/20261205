import test from 'node:test';
import assert from 'node:assert/strict';

import { EditorSession } from '../js/core/session.js';

test('destroy removes every registered listener once', () => {
  const target = new EventTarget();
  const session = new EditorSession();
  let calls = 0;
  const handler = () => calls += 1;
  session.on(target, 'focusin', handler);
  session.on(target, 'focusout', handler);
  target.dispatchEvent(new Event('focusin'));
  assert.equal(calls, 1);

  const reclaimed = session.destroy();
  assert.equal(reclaimed, 2);
  target.dispatchEvent(new Event('focusin'));
  target.dispatchEvent(new Event('focusout'));
  assert.equal(calls, 1, 'listeners must not fire after transaction ends');

  // Second destroy is a no-op (no double-removal, no throw).
  assert.equal(session.destroy(), 0);
  assert.throws(() => session.on(target, 'click', handler), /already ended/);
});

test('media query change handlers are reclaimed', () => {
  const queryList = new EventTarget();
  const session = new EditorSession();
  let changes = 0;
  session.trackMedia(queryList, () => changes += 1);
  queryList.dispatchEvent(new Event('change'));
  assert.equal(changes, 1);
  session.destroy();
  queryList.dispatchEvent(new Event('change'));
  assert.equal(changes, 1);
});

test('reopening starts a fresh independent transaction', () => {
  const target = new EventTarget();
  const first = new EditorSession();
  first.on(target, 'focusin', () => {});
  first.destroy();
  const second = new EditorSession();
  let secondCalls = 0;
  second.on(target, 'focusin', () => secondCalls += 1);
  target.dispatchEvent(new Event('focusin'));
  assert.equal(secondCalls, 1);
  second.destroy();
});

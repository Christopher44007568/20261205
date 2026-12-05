import test from 'node:test';
import assert from 'node:assert/strict';
import { memoryStorage, makeRecord } from './helpers.js';
import { createSession, saveSession, attachRecord, compareSessions } from '../static/js/sessions.js';
import { addPin } from '../static/js/pins.js';
import { CAUSES } from '../static/js/causes.js';

function seedSession(storage, baseline, records) {
  const session = saveSession(
    storage,
    createSession({ label: baseline, baseline, version: '1.0.0', fingerprint: 'fp-1' }),
  );
  for (const rec of records) {
    storage.appendRecord(rec);
    attachRecord(storage, session.id, rec.id);
  }
  return session.id;
}

test('before and after sessions use independent baselines and diff by cause', () => {
  const storage = memoryStorage();
  const beforeId = seedSession(storage, 'before', [
    makeRecord({ id: 'b1', selector: '#banner', cause: CAUSES.INSERTION, score: 0.2 }),
  ]);
  const afterId = seedSession(storage, 'after', [
    makeRecord({ id: 'a1', selector: '#banner', cause: CAUSES.INSERTION, score: 0.05 }),
  ]);

  const result = compareSessions(storage, beforeId, afterId);
  const row = result.rows.find((item) => item.selector === '#banner');
  assert.equal(row.status, 'improved');
  assert.equal(row.scoreDelta, -0.15);
});

test('pinned element is compared only for the same cause scenario', () => {
  const storage = memoryStorage();
  addPin(storage, { selector: '#banner', cause: CAUSES.INSERTION });
  const beforeId = seedSession(storage, 'before', [
    makeRecord({ id: 'b1', selector: '#banner', cause: CAUSES.INSERTION, score: 0.3 }),
    makeRecord({ id: 'b2', selector: '#banner', cause: CAUSES.FONT, score: 0.4 }),
  ]);
  const afterId = seedSession(storage, 'after', [
    makeRecord({ id: 'a1', selector: '#banner', cause: CAUSES.INSERTION, score: 0.1 }),
    makeRecord({ id: 'a2', selector: '#banner', cause: CAUSES.FONT, score: 0.9 }),
  ]);

  const result = compareSessions(storage, beforeId, afterId, storage.getPins());
  assert.equal(result.pinnedOnly, true);
  assert.equal(result.rows.length, 1);
  assert.equal(result.rows[0].cause, CAUSES.INSERTION);
  assert.equal(result.rows[0].status, 'improved');
});

test('new and resolved shifts are labelled', () => {
  const storage = memoryStorage();
  const beforeId = seedSession(storage, 'before', [
    makeRecord({ id: 'b1', selector: '#old', cause: CAUSES.IMAGE, score: 0.2 }),
  ]);
  const afterId = seedSession(storage, 'after', [
    makeRecord({ id: 'a1', selector: '#new', cause: CAUSES.IMAGE, score: 0.1 }),
  ]);
  const result = compareSessions(storage, beforeId, afterId);
  const statuses = Object.fromEntries(result.rows.map((row) => [row.selector, row.status]));
  assert.equal(statuses['#old'], 'resolved');
  assert.equal(statuses['#new'], 'new');
});

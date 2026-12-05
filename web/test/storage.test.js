import test from 'node:test';
import assert from 'node:assert/strict';
import { memoryStorage, makeRecord } from './helpers.js';
import { publishReport, removeReport } from '../static/js/reports.js';

test('clearRecords keeps evidence still referenced by a report', () => {
  const storage = memoryStorage();
  const protectedRec = makeRecord({ id: 'rec-protected' });
  const freeRec = makeRecord({ id: 'rec-free' });
  storage.saveRecords([protectedRec, freeRec]);

  publishReport(storage, { title: 'r', recordIds: ['rec-protected'] });
  const result = storage.clearRecords();

  assert.equal(result.removed, 1);
  const remaining = storage.getRecords().map((rec) => rec.id);
  assert.deepEqual(remaining, ['rec-protected']);
  assert.ok(result.protectedIds.includes('rec-protected'));
});

test('deleting a single referenced record is blocked', () => {
  const storage = memoryStorage();
  const rec = makeRecord({ id: 'rec-locked' });
  storage.saveRecords([rec]);
  publishReport(storage, { recordIds: ['rec-locked'] });

  const outcome = storage.deleteRecord('rec-locked');
  assert.equal(outcome.deleted, false);
  assert.equal(outcome.reason, 'referenced');
  assert.equal(storage.getRecords().length, 1);
});

test('removing the report releases evidence so cleanup can proceed', () => {
  const storage = memoryStorage();
  const rec = makeRecord({ id: 'rec-x' });
  storage.saveRecords([rec]);
  const { report } = publishReport(storage, { recordIds: ['rec-x'] });

  removeReport(storage, report.id);
  const outcome = storage.deleteRecord('rec-x');
  assert.equal(outcome.deleted, true);
  assert.equal(storage.getRecords().length, 0);
});

test('report with no surviving evidence is not published', () => {
  const storage = memoryStorage();
  const outcome = publishReport(storage, { recordIds: ['ghost'] });
  assert.equal(outcome.published, false);
  assert.equal(outcome.reason, 'no-evidence');
});

import test from 'node:test';
import assert from 'node:assert/strict';
import { memoryStorage, makeRecord } from './helpers.js';
import { addPin, removePin, matchingPins, isPinned, restorePins } from '../static/js/pins.js';
import { CAUSES } from '../static/js/causes.js';

test('duplicate selector+cause pins are rejected', () => {
  const storage = memoryStorage();
  const first = addPin(storage, { selector: '#banner', cause: CAUSES.INSERTION });
  assert.equal(first.added, true);
  const second = addPin(storage, { selector: '#banner', cause: CAUSES.INSERTION });
  assert.equal(second.added, false);
  assert.equal(second.reason, 'duplicate');
});

test('a cause-specific pin never matches another scenario', () => {
  const storage = memoryStorage();
  addPin(storage, { selector: '#banner', cause: CAUSES.INSERTION });
  const fontShift = makeRecord({ selector: '#banner', cause: CAUSES.FONT });
  const insertShift = makeRecord({ selector: '#banner', cause: CAUSES.INSERTION });
  assert.equal(isPinned(storage.getPins(), fontShift), false);
  assert.equal(isPinned(storage.getPins(), insertShift), true);
  assert.equal(matchingPins(storage.getPins(), insertShift).length, 1);
});

test('removePin clears the stored pin', () => {
  const storage = memoryStorage();
  const { pin } = addPin(storage, { selector: '#hero' });
  removePin(storage, pin.id);
  assert.equal(storage.getPins().length, 0);
});

test('restore without a DOM reports every pin as missing', () => {
  const storage = memoryStorage();
  addPin(storage, { selector: '#banner' });
  const result = restorePins(storage, null);
  assert.deepEqual(result.missing, ['#banner']);
  assert.equal(result.restored.length, 0);
});

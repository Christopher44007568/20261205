import test from 'node:test';
import assert from 'node:assert/strict';
import { memoryStorage } from './helpers.js';
import { importSamples, importHistory } from '../static/js/samples.js';

function payload() {
  return {
    metadata: {
      schemaVersion: '1.0.0',
      generator: 'go-proxy-sample-generator',
      seed: 42,
      count: 2,
      checksum: 'abc',
      causes: ['discrete-insertion', 'font-swap', 'image-size-change', 'unknown'],
    },
    servedAt: '2026-12-05T10:00:00Z',
    source: 'go-proxy',
    records: [
      { id: 's1', selector: '#a', cause: 'font-swap', containerId: 'header', score: 0.1 },
      { id: 's2', selector: '#b', cause: 'image-size-change', containerId: 'gallery', score: 0.2 },
    ],
  };
}

test('importSamples appends records and retains proxy metadata', () => {
  const storage = memoryStorage();
  const result = importSamples(storage, payload());
  assert.equal(result.imported, 2);
  assert.equal(result.metadata.checksum, 'abc');
  assert.equal(storage.getRecords().length, 2);

  const history = importHistory(storage);
  assert.equal(history.length, 1);
  assert.equal(history[0].servedAt, '2026-12-05T10:00:00Z');
  assert.deepEqual(history[0].recordIds, ['s1', 's2']);
});

test('import does not remove previously collected evidence', () => {
  const storage = memoryStorage();
  storage.appendRecord({ id: 'live-1', selector: '#live' });
  importSamples(storage, payload());
  assert.deepEqual(storage.getRecords().map((rec) => rec.id), ['live-1', 's1', 's2']);
});

test('malformed payload is rejected', () => {
  const storage = memoryStorage();
  assert.throws(() => importSamples(storage, { records: [] }), /metadata/);
});

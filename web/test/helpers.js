import { Storage } from '../static/js/storage.js';

export function memoryStorage() {
  const map = new Map();
  const backend = {
    getItem: (key) => (map.has(key) ? map.get(key) : null),
    setItem: (key, value) => map.set(key, String(value)),
    removeItem: (key) => map.delete(key),
  };
  return new Storage(backend);
}

let seq = 0;

export function makeRecord(overrides = {}) {
  seq += 1;
  return {
    id: overrides.id || `rec-${seq}`,
    sessionId: overrides.sessionId || 'sess-1',
    version: '1.0.0',
    occurredAt: new Date(1000 + seq).toISOString(),
    cause: overrides.cause || 'discrete-insertion',
    targetId: `target-${seq}`,
    targetTag: 'div',
    selector: overrides.selector || `#el-${seq}`,
    containerId: overrides.containerId || 'feed',
    containerPath: 'main > section#feed',
    fromX: 0,
    fromY: 10,
    toX: 0,
    toY: 30,
    deltaX: overrides.deltaX || 0,
    deltaY: overrides.deltaY || 20,
    score: overrides.score || 0.05,
    hadRecentInput: false,
    source: 'test',
    ...overrides,
  };
}

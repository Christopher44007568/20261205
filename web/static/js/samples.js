// Proxy integration. The Go service returns page-consumable sample records
// plus metadata; import keeps that metadata so version checks and checksums
// remain available during recovery and before/after comparison.
import { KEYS } from './storage.js';

export async function fetchSamples(storage, { base = '', seed = 42, count = 12, fetchImpl = fetch } = {}) {
  const url = `${base}/api/samples?seed=${encodeURIComponent(seed)}&count=${encodeURIComponent(count)}`;
  const response = await fetchImpl(url);
  if (!response.ok) {
    throw new Error(`sample proxy responded ${response.status}`);
  }
  const payload = await response.json();
  return payload;
}

export async function fetchVersion({ base = '', fetchImpl = fetch } = {}) {
  const response = await fetchImpl(`${base}/api/version`);
  if (!response.ok) throw new Error(`version endpoint responded ${response.status}`);
  return response.json();
}

// importSamples validates the contract, persists transport metadata and
// appends records without touching unrelated collected evidence.
export function importSamples(storage, payload) {
  if (!payload || !Array.isArray(payload.records) || !payload.metadata) {
    throw new Error('sample payload missing records or metadata');
  }
  const importedAt = Date.now();
  const records = payload.records.map((rec) => ({
    ...rec,
    importedAt,
    source: rec.source || 'go-proxy-sample',
  }));
  const merged = storage.getRecords().concat(records);
  storage.saveRecords(merged);

  const metaLog = storage.read(KEYS.records + ':imports', []);
  metaLog.push({
    importedAt,
    servedAt: payload.servedAt || null,
    source: payload.source || 'go-proxy',
    metadata: payload.metadata,
    recordIds: records.map((rec) => rec.id),
  });
  storage.write(KEYS.records + ':imports', metaLog);

  return { imported: records.length, metadata: payload.metadata, records };
}

export function importHistory(storage) {
  return storage.read(KEYS.records + ':imports', []);
}

// Persistence layer. Filtering never mutates stored records; reports hold
// references to evidence records and prevent their deletion.
const PREFIX = 'lso:';

const KEYS = Object.freeze({
  records: `${PREFIX}records`,
  reports: `${PREFIX}reports`,
  pins: `${PREFIX}pins`,
  filters: `${PREFIX}filters`,
  sessions: `${PREFIX}sessions`,
  version: `${PREFIX}version`,
  refs: `${PREFIX}refs`,
});

function memoryBackend() {
  const map = new Map();
  return {
    getItem: (key) => (map.has(key) ? map.get(key) : null),
    setItem: (key, value) => map.set(key, String(value)),
    removeItem: (key) => map.delete(key),
  };
}

function resolveBackend() {
  try {
    if (typeof localStorage !== 'undefined') {
      const probe = `${PREFIX}probe`;
      localStorage.setItem(probe, '1');
      localStorage.removeItem(probe);
      return localStorage;
    }
  } catch {
    // Storage may be disabled (private mode, blocked cookies): fall back to
    // an in-memory backend so collection still works for the current tab.
  }
  return memoryBackend();
}

export class Storage {
  constructor(backend = resolveBackend()) {
    this.backend = backend;
  }

  read(key, fallback) {
    try {
      const raw = this.backend.getItem(key);
      return raw === null ? fallback : JSON.parse(raw);
    } catch {
      return fallback;
    }
  }

  write(key, value) {
    this.backend.setItem(key, JSON.stringify(value));
    return value;
  }

  getRecords() {
    return this.read(KEYS.records, []);
  }

  saveRecords(records) {
    return this.write(KEYS.records, records);
  }

  appendRecord(record) {
    const records = this.getRecords();
    records.push(record);
    this.saveRecords(records);
    return record;
  }

  getRefs() {
    return this.read(KEYS.refs, {});
  }

  addRefs(reportId, recordIds) {
    const refs = this.getRefs();
    refs[reportId] = [...new Set(recordIds)];
    this.write(KEYS.refs, refs);
  }

  removeRefs(reportId) {
    const refs = this.getRefs();
    delete refs[reportId];
    this.write(KEYS.refs, refs);
  }

  referencedIds() {
    const refs = this.getRefs();
    const ids = new Set();
    for (const list of Object.values(refs)) {
      for (const id of list) ids.add(id);
    }
    return ids;
  }

  // clearRecords deletes only unreferenced evidence. Referenced records are
  // retained and returned so callers can surface the protected evidence.
  clearRecords() {
    const protectedIds = this.referencedIds();
    const current = this.getRecords();
    const kept = current.filter((rec) => protectedIds.has(rec.id));
    const removed = current.length - kept.length;
    this.saveRecords(kept);
    return { removed, kept, protectedIds: [...protectedIds] };
  }

  deleteRecord(id) {
    if (this.referencedIds().has(id)) {
      const rec = this.getRecords().find((item) => item.id === id);
      return { deleted: false, reason: 'referenced', record: rec || null };
    }
    this.saveRecords(this.getRecords().filter((rec) => rec.id !== id));
    return { deleted: true };
  }

  getReports() {
    return this.read(KEYS.reports, []);
  }

  saveReport(report) {
    const reports = this.getReports().filter((item) => item.id !== report.id);
    reports.push(report);
    this.write(KEYS.reports, reports);
    this.addRefs(report.id, report.evidenceIds || []);
    return report;
  }

  deleteReport(id) {
    this.write(KEYS.reports, this.getReports().filter((item) => item.id !== id));
    this.removeRefs(id);
  }

  getPins() {
    return this.read(KEYS.pins, []);
  }

  savePins(pins) {
    return this.write(KEYS.pins, pins);
  }

  getFilters() {
    return this.read(KEYS.filters, { causes: [], containerId: '', selector: '', sessionId: '' });
  }

  saveFilters(filters) {
    return this.write(KEYS.filters, filters);
  }

  getSessions() {
    return this.read(KEYS.sessions, {});
  }

  saveSessions(sessions) {
    return this.write(KEYS.sessions, sessions);
  }

  getVersionState() {
    return this.read(KEYS.version, { schemaVersion: '', observedAt: 0 });
  }

  saveVersionState(state) {
    return this.write(KEYS.version, state);
  }
}

export { KEYS, PREFIX };

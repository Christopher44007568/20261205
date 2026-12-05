// Session management for before/after testing. Each session keeps its own
// baseline; pinned elements only match the same cause scenario.
import { summarize } from './causes.js';

export function createSession({ label, baseline, version, fingerprint: fp, now = Date.now() }) {
  return {
    id: `sess-${now.toString(36)}-${Math.random().toString(36).slice(2, 8)}`,
    label,
    baseline: baseline || 'before',
    version,
    fingerprint: fp,
    startedAt: now,
    recordIds: [],
  };
}

// saveSession upserts a session into the storage sessions map.
export function saveSession(storage, session) {
  const sessions = storage.getSessions();
  sessions[session.id] = session;
  storage.saveSessions(sessions);
  return session;
}

export function getSession(storage, sessionId) {
  return storage.getSessions()[sessionId] || null;
}

// attachRecord links a collected record to its session.
export function attachRecord(storage, sessionId, recordId) {
  const sessions = storage.getSessions();
  const session = sessions[sessionId];
  if (!session) return null;
  if (!session.recordIds.includes(recordId)) session.recordIds.push(recordId);
  storage.saveSessions(sessions);
  return session;
}

function recordsOf(storage, sessionId) {
  const session = getSession(storage, sessionId);
  if (!session) return [];
  const ids = new Set(session.recordIds);
  return storage.getRecords().filter((rec) => ids.has(rec.id));
}

// compareSessions joins before/after summaries on selector+cause. When pins
// are supplied, only pinned selectors participate, and matches still require
// the identical cause (same-class scenario comparison).
export function compareSessions(storage, beforeId, afterId, pins = []) {
  const beforeRecords = recordsOf(storage, beforeId);
  const afterRecords = recordsOf(storage, afterId);
  const pinnedSelectors = new Set(pins.map((pin) => pin.selector).filter(Boolean));
  const pinnedCausesBySelector = new Map();
  for (const pin of pins) {
    if (!pin.cause) continue;
    const causes = pinnedCausesBySelector.get(pin.selector) || new Set();
    causes.add(pin.cause);
    pinnedCausesBySelector.set(pin.selector, causes);
  }

  const pinAllows = (row) => {
    if (pinnedSelectors.size === 0) return true;
    if (!pinnedSelectors.has(row.selector)) return false;
    const causes = pinnedCausesBySelector.get(row.selector);
    return !causes || causes.has(row.cause);
  };

  const beforeRows = summarize(beforeRecords).filter(
    pinAllows,
  );
  const afterRows = summarize(afterRecords).filter(
    pinAllows,
  );

  const index = new Map(afterRows.map((row) => [`${row.selector} ${row.cause}`, row]));
  const rows = beforeRows.map((before) => {
    const after = index.get(`${before.selector} ${before.cause}`) || null;
    return diffRow(before, after);
  });

  // Surface regressions/new shifts in the after session that have no before
  // counterpart, still restricted to pinned selectors when pins exist.
  const beforeKeys = new Set(beforeRows.map((row) => `${row.selector} ${row.cause}`));
  for (const after of afterRows) {
    const key = `${after.selector} ${after.cause}`;
    if (!beforeKeys.has(key)) rows.push(diffRow(null, after));
  }

  return {
    beforeId,
    afterId,
    pinnedOnly: pinnedSelectors.size > 0,
    rows,
  };
}

function diffRow(before, after) {
  const base = before || after;
  const beforeScore = before ? before.totalScore : 0;
  const afterScore = after ? after.totalScore : 0;
  return {
    selector: base.selector,
    cause: base.cause,
    containerId: base.containerId,
    beforeCount: before ? before.count : 0,
    afterCount: after ? after.count : 0,
    beforeScore: round(beforeScore),
    afterScore: round(afterScore),
    scoreDelta: round(afterScore - beforeScore),
    status: !before ? 'new' : !after ? 'resolved' : afterScore < beforeScore ? 'improved' : afterScore > beforeScore ? 'regressed' : 'unchanged',
  };
}

function round(value) {
  return Math.round(value * 1000) / 1000;
}

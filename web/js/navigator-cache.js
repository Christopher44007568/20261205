// Per-operation scratch cache for the selectable tree-table navigator.
//
// The cache only memoizes transient data needed while one user action is in
// flight (row lookups, keyboard intent, pending payloads). It is never a
// submission channel and never the source of truth: the Go service owns the
// committed data. Every operation must end by clearing its own cache entry,
// whether the call succeeded or failed.
export class NavigatorCache {
  constructor() {
    this.entries = new Map();
  }

  begin(operationId, payload) {
    this.entries.set(operationId, {
      id: operationId,
      startedAt: Date.now(),
      payload,
      rows: [],
      settled: false,
    });
    return this.entries.get(operationId);
  }

  get(operationId) {
    return this.entries.get(operationId);
  }

  rememberRows(operationId, rows) {
    const entry = this.entries.get(operationId);
    if (entry) {
      entry.rows = rows.slice();
    }
  }

  // finish is called from a finally block. `outcome` is recorded for
  // diagnostics, but cleanup is identical on success and failure.
  finish(operationId, outcome, error) {
    const entry = this.entries.get(operationId);
    if (!entry) {
      return null;
    }
    const result = {
      id: entry.id,
      outcome,
      error: error ? String(error) : null,
      durationMs: Date.now() - entry.startedAt,
    };
    this.entries.delete(operationId);
    return result;
  }

  get size() {
    return this.entries.size;
  }

  clear() {
    this.entries.clear();
  }
}

// runOperation wraps one navigator call so the cache entry is guaranteed to
// be removed on resolve AND reject. The returned promise rejects with the
// original error after cleanup, so callers still handle failures normally.
export async function runOperation(cache, operationId, payload, task) {
  cache.begin(operationId, payload);
  try {
    const value = await task(cache.get(operationId));
    cache.finish(operationId, "success");
    return value;
  } catch (err) {
    cache.finish(operationId, "failure", err);
    throw err;
  }
}

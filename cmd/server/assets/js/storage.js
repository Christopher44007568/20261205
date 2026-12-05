// Local persistence for preview settings and staging records. Corrupt
// payloads are quarantined instead of breaking the page.

export const STORAGE_KEY = 'pseudoloc.preview.state.v2';
export const QUARANTINE_KEY = 'pseudoloc.preview.quarantine.v1';

export function memoryStorage() {
  const map = new Map();
  return {
    getItem: (key) => (map.has(key) ? map.get(key) : null),
    setItem: (key, value) => map.set(key, String(value)),
    removeItem: (key) => map.delete(key),
  };
}

export function defaultStorage() {
  try {
    if (typeof globalThis !== 'undefined' && globalThis.localStorage) {
      return globalThis.localStorage;
    }
  } catch {
    // Access can throw in hardened contexts; fall back to memory.
  }
  return memoryStorage();
}

export function persistableState(state) {
  return {
    schemaVersion: state.schemaVersion,
    ratio: state.ratio,
    pseudoEnabled: state.pseudoEnabled,
    staging: state.staging,
  };
}

export function saveState(driver, state) {
  try {
    driver.setItem(STORAGE_KEY, JSON.stringify(persistableState(state)));
    return true;
  } catch {
    return false;
  }
}

// Returns { ok: true, value } or { ok: false, corrupt: true, raw }.
export function loadState(driver) {
  let raw = null;
  try {
    raw = driver.getItem(STORAGE_KEY);
  } catch {
    return { ok: false, corrupt: true, raw: null };
  }
  if (!raw) return { ok: true, value: null };
  try {
    const parsed = JSON.parse(raw);
    if (!parsed || typeof parsed !== 'object' || !Array.isArray(parsed.staging)) {
      throw new Error('bad envelope');
    }
    const staging = parsed.staging
      .filter((r) => r && typeof r.source === 'string')
      .map((r) => ({
        id: String(r.id ?? `stg_${r.source}`),
        source: r.source,
        key: r.key ?? '',
        context: r.context ?? '',
        origin: r.origin ?? 'import',
        stage: 'staging',
        committed: Boolean(r.committed),
        committedVersion: r.committedVersion ?? null,
        claimedCommitVersion: r.claimedCommitVersion ?? null,
        schemaVersion: r.schemaVersion ?? 2,
        importedAt: r.importedAt ?? new Date().toISOString(),
        replayCount: Number(r.replayCount ?? 0),
        lastReplayAt: r.lastReplayAt ?? null,
      }));
    return {
      ok: true,
      value: {
        ratio: Number.isFinite(Number(parsed.ratio)) ? Number(parsed.ratio) : 1.5,
        pseudoEnabled: parsed.pseudoEnabled !== false,
        staging,
      },
    };
  } catch {
    try {
      driver.setItem(QUARANTINE_KEY, raw);
    } catch {
      // Quarantine is best-effort.
    }
    return { ok: false, corrupt: true, raw };
  }
}

// Pure comparison of two committed preview snapshots for the version panel.

function recordKey(record) {
  return record.id || `${record.key || ''}::${record.source}`;
}

// Diff two commit payloads (each {version, ratio, records}).
export function diffCommits(a, b) {
  const aRecords = a?.records ?? [];
  const bRecords = b?.records ?? [];
  const aMap = new Map(aRecords.map((r) => [recordKey(r), r]));
  const bMap = new Map(bRecords.map((r) => [recordKey(r), r]));
  const added = [];
  const removed = [];
  const changed = [];
  for (const [key, r] of bMap) {
    const old = aMap.get(key);
    if (!old) {
      added.push({ key, source: r.source });
    } else if (old.source !== r.source) {
      changed.push({ key, from: old.source, to: r.source });
    }
  }
  for (const [key, r] of aMap) {
    if (!bMap.has(key)) removed.push({ key, source: r.source });
  }
  return {
    fromVersion: a?.version ?? null,
    toVersion: b?.version ?? null,
    added,
    removed,
    changed,
    unchanged: bRecords.length - added.length - changed.length,
    summary: {
      added: added.length,
      removed: removed.length,
      changed: changed.length,
      unchanged: Math.max(0, bRecords.length - added.length - changed.length),
    },
  };
}

// Client engine vs Go service engine parity for a batch of sources.
export function compareEngineResults(localResults, serverResults) {
  const mismatches = [];
  const n = Math.min(localResults.length, serverResults.length);
  for (let i = 0; i < n; i += 1) {
    const local = localResults[i];
    const remote = serverResults[i];
    if (!remote || local.text !== remote.text || local.fingerprint !== remote.fingerprint) {
      mismatches.push({ index: i, id: local.id || remote?.id || '', source: local.source });
    }
  }
  return {
    total: Math.max(localResults.length, serverResults.length),
    matched: n - mismatches.length,
    mismatches,
    inSync: mismatches.length === 0 && localResults.length === serverResults.length,
  };
}

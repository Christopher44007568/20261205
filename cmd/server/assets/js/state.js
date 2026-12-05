// Preview UI state machine.
//
// Critical invariant: data imported from or replayed from old preview data
// enters LOCAL STAGING only. Records always carry committed=false until the
// user performs an explicit commit against the Go data service; even old
// payloads that claim "committed/submitted/version=N" are downgraded to
// staging and the claim is kept only as informational provenance.

import { render, fingerprint, RATIOS } from './engine.js';

export const SCHEMA_VERSION = 2;
export const STAGE_STAGING = 'staging';
export const EXPORT_FORMAT = 'pseudoloc-preview-export';
export const UI_MAX_RATIO = 8;

// The preview UI offers presets/slider up to 8x; the engine itself accepts a
// wider safety range for the data service.
export function clampUiRatio(ratio) {
  const r = Number(ratio);
  if (!Number.isFinite(r) || r < 1) return 1;
  return Math.min(UI_MAX_RATIO, r);
}

export function createInitialState(overrides = {}) {
  return {
    schemaVersion: SCHEMA_VERSION,
    pseudoEnabled: true,
    ratio: 1.5,
    entries: [],
    staging: [],
    commits: [],
    dataVersion: 0,
    serverVersion: null,
    engineVersion: null,
    parity: null,
    stability: null,
    report: null,
    corruptStorage: false,
    ui: { truncationFilterOnly: false, compareA: '', compareB: '' },
    ...overrides,
  };
}

export function setRatio(state, ratio) {
  return { ...state, ratio: clampUiRatio(ratio) };
}

export function setPseudoEnabled(state, enabled) {
  return { ...state, pseudoEnabled: Boolean(enabled) };
}

// Clearing pseudo-localization returns every label to its original source
// and removes the pseudo layout treatment; ratio is retained for next use.
export function clearPseudo(state) {
  return { ...state, pseudoEnabled: false };
}

let recordSeq = 0;

export function makeStagingRecord(input) {
  const source = String(input.source ?? '');
  recordSeq += 1;
  return {
    id: `stg_${fingerprint(source)}_${Date.now().toString(36)}_${recordSeq}`,
    source,
    key: input.key ?? '',
    context: input.context ?? '',
    origin: input.origin ?? 'import',
    stage: STAGE_STAGING,
    committed: false,
    committedVersion: null,
    claimedCommitVersion: input.claimedVersion ?? null,
    schemaVersion: input.schemaVersion ?? SCHEMA_VERSION,
    importedAt: new Date().toISOString(),
    replayCount: 0,
    lastReplayAt: null,
  };
}

function extractSource(item) {
  if (typeof item === 'string') return item;
  if (item && typeof item === 'object') {
    for (const key of ['source', 'text', 'value', 'string', 'message', 'src', 'label']) {
      if (typeof item[key] === 'string' && item[key].trim() !== '') return item[key];
    }
  }
  return null;
}

function extractClaim(item) {
  if (!item || typeof item !== 'object') return null;
  if (item.committed === true || item.submitted === true || item.status === 'committed' || item.stage === 'committed') {
    const v = Number(item.version ?? item.committedVersion ?? item.dataVersion);
    return Number.isFinite(v) && v > 0 ? v : null;
  }
  return null;
}

// Collect candidate records from any known old/new envelope shape.
export function collectImportItems(raw) {
  let data = raw;
  if (typeof raw === 'string') data = JSON.parse(raw);
  if (Array.isArray(data)) return { items: data, format: 'array', schemaVersion: null };
  if (data && typeof data === 'object') {
    if (data.format === EXPORT_FORMAT) {
      const items = data.staging ?? data.records ?? data.items ?? [];
      return { items, format: EXPORT_FORMAT, schemaVersion: Number(data.schemaVersion) || SCHEMA_VERSION };
    }
    for (const key of ['staging', 'records', 'strings', 'items', 'entries', 'data']) {
      if (Array.isArray(data[key])) {
        return { items: data[key], format: `legacy:${key}`, schemaVersion: Number(data.version) || null };
      }
    }
    if (extractSource(data)) return { items: [data], format: 'single', schemaVersion: Number(data.version) || null };
  }
  throw new Error('未识别的旧数据结构');
}

// Import old preview data into local staging. It never touches the server
// commit store and never promotes imported claims to final submission.
export function importOldData(state, raw) {
  let collected;
  try {
    collected = collectImportItems(raw);
  } catch (err) {
    return {
      state,
      report: { ok: false, imported: 0, skipped: 0, downgradedClaims: 0, format: null, warnings: [err.message || 'JSON 解析失败'] },
    };
  }
  const records = [];
  let skipped = 0;
  let downgradedClaims = 0;
  const warnings = [];
  for (const item of collected.items) {
    const source = extractSource(item);
    if (source === null) {
      skipped += 1;
      continue;
    }
    const claim = extractClaim(item);
    if (claim !== null) downgradedClaims += 1;
    records.push(makeStagingRecord({
      source,
      key: typeof item === 'object' ? (item.key ?? item.id ?? '') : '',
      context: typeof item === 'object' ? (item.context ?? '') : '',
      origin: 'import',
      claimedVersion: claim,
      schemaVersion: collected.schemaVersion,
    }));
  }
  if (records.length === 0) {
    warnings.push('没有可导入的有效字符串');
  }
  if (downgradedClaims > 0) {
    warnings.push(`${downgradedClaims} 条旧数据声称已提交；导入后仅为本地暂存，需显式提交才进入数据服务版本历史。`);
  }
  const report = {
    ok: records.length > 0,
    imported: records.length,
    skipped,
    downgradedClaims,
    format: collected.format,
    warnings,
    at: new Date().toISOString(),
  };
  return { state: { ...state, staging: [...state.staging, ...records], report }, report };
}

// Replay staging through the current deterministic engine. Replay only
// refreshes preview artifacts and counts; it never commits anything.
export function replayStaging(state) {
  const at = new Date().toISOString();
  let stable = 0;
  const previews = state.staging.map((rec) => {
    const first = render(rec.source, { ratio: state.ratio });
    const second = render(rec.source, { ratio: state.ratio });
    const isStable = first.text === second.text;
    if (isStable) stable += 1;
    return { id: rec.id, fingerprint: first.fingerprint, text: first.text, stable: isStable };
  });
  const staging = state.staging.map((rec) => ({ ...rec, replayCount: rec.replayCount + 1, lastReplayAt: at }));
  const report = {
    ok: true,
    replayed: staging.length,
    stable,
    unstable: staging.length - stable,
    ratio: state.ratio,
    at,
  };
  return { state: { ...state, staging, report }, report, previews };
}

export function clearStaging(state) {
  return { ...state, staging: [], report: null };
}

// Mark local records as committed after the Go service accepts the commit.
export function markCommitted(state, dataVersion, note) {
  return {
    ...state,
    dataVersion,
    staging: state.staging.map((rec) => ({ ...rec, committed: true, committedVersion: dataVersion })),
    report: {
      ok: true,
      committed: state.staging.length,
      dataVersion,
      note: note ?? '',
      at: new Date().toISOString(),
      warnings: [],
    },
  };
}

export function applyServerVersion(state, versionInfo) {
  return {
    ...state,
    serverVersion: versionInfo.serverVersion ?? state.serverVersion,
    engineVersion: versionInfo.engineVersion ?? state.engineVersion,
    dataVersion: versionInfo.dataVersion ?? state.dataVersion,
    commits: versionInfo.commits ?? state.commits,
  };
}

export function setCommits(state, commits, dataVersion) {
  return { ...state, commits, dataVersion: dataVersion ?? state.dataVersion };
}

export function setParity(state, parity) {
  return { ...state, parity };
}

export function setStability(state, stability) {
  return { ...state, stability };
}

// Build the export envelope for the current local preview data.
export function exportPayload(state) {
  return {
    format: EXPORT_FORMAT,
    schemaVersion: SCHEMA_VERSION,
    app: 'pseudo-localization-preview',
    exportedAt: new Date().toISOString(),
    settings: { ratio: state.ratio, pseudoEnabled: state.pseudoEnabled },
    staging: state.staging.map((r) => ({
      id: r.id,
      key: r.key,
      context: r.context,
      source: r.source,
      origin: r.origin,
      stage: r.stage,
      committed: r.committed,
      committedVersion: r.committedVersion,
      claimedCommitVersion: r.claimedCommitVersion,
      importedAt: r.importedAt,
    })),
  };
}

// Run the stability self-check over catalog + staging at every preset ratio.
export function stabilityCheck(state) {
  const sources = [
    ...state.entries.map((e) => e.source),
    ...state.staging.map((r) => r.source),
  ];
  let checked = 0;
  const mismatches = [];
  for (const source of sources) {
    for (const ratio of RATIOS) {
      const a = render(source, { ratio });
      const b = render(source, { ratio });
      checked += 1;
      if (a.text !== b.text || a.fingerprint !== b.fingerprint) {
        mismatches.push({ source, ratio });
      }
    }
  }
  return { ok: mismatches.length === 0, checked, mismatches, at: new Date().toISOString() };
}

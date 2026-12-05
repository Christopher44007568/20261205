export const REQUEST_VERSION = 'font-fallback-request/1';
export const RESPONSE_VERSION = 'font-fallback-response/1';
export const API_VERSION = 'v1';
export const LAYOUT_OPTIONS = {
  fontSizePx: 18,
  containerWidthPx: 494,
  lineHeight: 1.5,
};

export function codepointLabel(codePoint) {
  const value = Number(codePoint);
  if (!Number.isFinite(value) || value < 0) return 'U+????';
  const hex = value.toString(16).toUpperCase();
  return `U+${hex.padStart(value <= 0xffff ? 4 : 0, '0')}`;
}

export function createRequestGuard() {
  const epochs = new Map();
  return {
    begin(scope) {
      const next = (epochs.get(scope) ?? 0) + 1;
      epochs.set(scope, next);
      return { scope, epoch: next, requestId: `${scope}-${next}-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}` };
    },
    isCurrent(token) {
      return Boolean(token) && epochs.get(token.scope) === token.epoch;
    },
    currentEpoch(scope) {
      return epochs.get(scope) ?? 0;
    },
  };
}

export function buildAnalyzeBody({
  languageIds = [],
  assignments = {},
  textOverrides = {},
  options = LAYOUT_OPTIONS,
  delayMs = 0,
  clientRequestId,
  manifestVersion = '',
} = {}) {
  const body = {
    requestVersion: REQUEST_VERSION,
    manifestVersion,
    clientRequestId: clientRequestId ?? `ffc-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}`,
    languageIds: [...languageIds],
    assignments: { ...assignments },
    textOverrides: { ...textOverrides },
    options: { ...options },
  };
  if (delayMs > 0) body.delayMs = delayMs;
  return body;
}

export function hasPersistedProof(envelope) {
  const proof = envelope?.persistence ?? envelope?.data?.persistence;
  return Boolean(
    envelope?.ok === true &&
    proof?.persisted === true &&
    proof?.readBack === true &&
    typeof proof?.runId === 'string' &&
    proof.runId.length > 0 &&
    typeof proof?.sha256 === 'string' &&
    proof.sha256.length >= 16,
  );
}

export function verifyRunRecord(record, proof) {
  return Boolean(
    record &&
    record.runId === proof.runId &&
    record.proof?.runId === proof.runId &&
    record.proof?.persisted === true &&
    record.proof?.readBack === true,
  );
}

export const RISK_META = {
  covered: { label: '证据覆盖', className: 'risk-ok' },
  fallback_required: { label: '需要候选回退', className: 'risk-warn' },
  missing_glyph: { label: '存在实测缺字', className: 'risk-error' },
  coverage_unverified: { label: '覆盖无法确认', className: 'risk-unknown' },
  candidate_load_warning: { label: '候选加载告警', className: 'risk-warn' },
};

export function riskMeta(level) {
  return RISK_META[level] ?? { label: level || '未知状态', className: 'risk-unknown' };
}

export function summarizeTotals(languages) {
  const totals = {
    languages: languages.length,
    totalRunes: 0,
    coveredRunes: 0,
    fallbackRunes: 0,
    missingRunes: 0,
    unverifiedRunes: 0,
    distinctMissing: 0,
    distinctUnverified: 0,
    loadFailures: 0,
  };
  for (const language of languages) {
    const summary = language.summary ?? {};
    totals.totalRunes += summary.totalRunes ?? 0;
    totals.coveredRunes += summary.coveredRunes ?? 0;
    totals.fallbackRunes += summary.fallbackRunes ?? 0;
    totals.missingRunes += summary.missingRunes ?? 0;
    totals.unverifiedRunes += summary.unverifiedRunes ?? 0;
    totals.distinctMissing += summary.distinctMissing ?? 0;
    totals.distinctUnverified += summary.distinctUnverified ?? 0;
    totals.loadFailures += (language.candidates ?? []).filter((candidate) => !candidate.loaded).length;
  }
  return totals;
}

export function escapeHTML(value) {
  return String(value ?? '')
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;')
    .replaceAll("'", '&#39;');
}

export function shortHash(hash) {
  return typeof hash === 'string' && hash.length > 12 ? `${hash.slice(0, 12)}…` : hash || '—';
}

export function formatSigned(value, digits = 1) {
  const number = Number(value) || 0;
  const text = number.toFixed(digits);
  return number > 0 ? `+${text}` : text;
}

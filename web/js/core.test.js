import test from 'node:test';
import assert from 'node:assert/strict';
import {
  buildAnalyzeBody,
  codepointLabel,
  createRequestGuard,
  escapeHTML,
  hasPersistedProof,
  summarizeTotals,
  verifyRunRecord,
} from './core.js';

test('codepoint labels support BMP and supplementary planes', () => {
  assert.equal(codepointLabel(0x4e2d), 'U+4E2D');
  assert.equal(codepointLabel(0x1f524), 'U+1F524');
});

test('request guard rejects late epochs per language scope', () => {
  const guard = createRequestGuard();
  const firstAr = guard.begin('ar');
  const currentAr = guard.begin('ar');
  const zh = guard.begin('zh-Hans');
  assert.equal(firstAr.epoch, 1);
  assert.equal(currentAr.epoch, 2);
  assert.equal(zh.epoch, 1);
  assert.equal(guard.isCurrent(firstAr), false);
  assert.equal(guard.isCurrent(currentAr), true);
  assert.equal(guard.isCurrent(zh), true);
});

test('analyze body uses request version and partial scope', () => {
  const body = buildAnalyzeBody({
    languageIds: ['ko'],
    assignments: { ko: 'droid-fallback' },
    textOverrides: { ko: '한글' },
    delayMs: 120,
    clientRequestId: 'req-1',
  });
  assert.equal(body.requestVersion, 'font-fallback-request/1');
  assert.deepEqual(body.languageIds, ['ko']);
  assert.equal(body.assignments.ko, 'droid-fallback');
  assert.equal(body.textOverrides.ko, '한글');
  assert.equal(body.delayMs, 120);
});

test('persistence gate requires proof and matching run record', () => {
  const proof = {
    persisted: true,
    readBack: true,
    runId: 'ffr-1',
    sha256: '0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef',
  };
  assert.equal(hasPersistedProof({ ok: true, persistence: proof }), true);
  assert.equal(hasPersistedProof({ ok: true, persistence: { ...proof, readBack: false } }), false);
  assert.equal(hasPersistedProof({ ok: false, persistence: proof }), false);
  assert.equal(verifyRunRecord({ runId: 'ffr-1', proof }, proof), true);
  assert.equal(verifyRunRecord({ runId: 'ffr-2', proof }, proof), false);
});

test('summary totals aggregate evidence without guessing', () => {
  const totals = summarizeTotals([
    { summary: { totalRunes: 10, coveredRunes: 8, fallbackRunes: 1, missingRunes: 1, unverifiedRunes: 0, distinctMissing: 1, distinctUnverified: 0 }, candidates: [{ loaded: true }, { loaded: false }] },
    { summary: { totalRunes: 4, coveredRunes: 2, fallbackRunes: 0, missingRunes: 0, unverifiedRunes: 2, distinctMissing: 0, distinctUnverified: 1 }, candidates: [{ loaded: false }] },
  ]);
  assert.deepEqual(totals, {
    languages: 2,
    totalRunes: 14,
    coveredRunes: 10,
    fallbackRunes: 1,
    missingRunes: 1,
    unverifiedRunes: 2,
    distinctMissing: 1,
    distinctUnverified: 1,
    loadFailures: 2,
  });
});

test('escapeHTML preserves context safely', () => {
  assert.equal(escapeHTML('<b> & "x"'), '&lt;b&gt; &amp; &quot;x&quot;');
});

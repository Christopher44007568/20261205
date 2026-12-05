import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  parseTag, chainLeveled, simpleChain, normalizePreferences, negotiate,
} from '../web/negotiate.js';

test('leveled chain walks region then script then primary', () => {
  const chain = chainLeveled(parseTag('zh-Hant-TW')).map((c) => c.tag);
  assert.deepEqual(chain, ['zh-Hant-TW', 'zh-Hant', 'zh']);
  const fr = chainLeveled(parseTag('fr-CA')).map((c) => c.tag);
  assert.deepEqual(fr, ['fr-CA', 'fr']);
  assert.deepEqual(simpleChain(parseTag('zh-TW')).map((c) => c.tag), ['zh-TW', 'zh']);
});

test('four profiles diverge on zh-Hant-TW scenario', () => {
  const req = {
    preferencesText: 'zh-Hant-TW;q=0.9, fr-CA;q=0.8, en;q=0.7',
    available: ['zh-Hant', 'zh', 'fr', 'en'],
  };
  assert.equal(negotiate({ ...req, version: 'v1' }).selected, 'zh');
  assert.equal(negotiate({ ...req, version: 'v2-region' }).selected, 'zh-Hant');
  assert.equal(negotiate({ ...req, version: 'v2-normalize' }).selected, 'zh');
  assert.equal(negotiate({ ...req, version: 'v2' }).selected, 'zh-Hant');
});

test('normalization fixes invalid/out-of-range weights and merges duplicates', () => {
  const norm = normalizePreferences('zh-CN;q=0.9, zh;q=0.1, zh;q=0.9, en;q=bad, fr;q=2.4');
  assert.equal(norm.report.inputEntries, 5);
  assert.equal(norm.report.effectiveEntries, 4);
  const actions = new Set(norm.report.weightFixes.map((f) => f.action));
  assert.ok(actions.has('defaulted'));
  assert.ok(actions.has('clamped'));
  const zh = norm.report.duplicates.find((d) => d.tag === 'zh');
  assert.ok(zh && zh.count === 2 && zh.keptQ === 0.9 && zh.strategy === 'max_q');
});

test('manual override wins and empty override restores auto', () => {
  const req = {
    preferencesText: 'zh-CN;q=0.9,en;q=0.8',
    available: ['zh-CN', 'en-US', 'fr-FR'],
    version: 'v2',
  };
  const manual = negotiate({ ...req, override: 'fr-FR' });
  assert.equal(manual.source, 'manual_override');
  assert.equal(manual.selected, 'fr-FR');
  assert.equal(manual.autoSelected, 'zh-CN');
  const auto = negotiate({ ...req });
  assert.equal(auto.source, 'auto');
  assert.equal(auto.selected, 'zh-CN');
});

test('override outside available set is rejected with warning', () => {
  const res = negotiate({
    preferencesText: 'en', available: ['en'], version: 'v2', override: 'de-DE',
  });
  assert.equal(res.source, 'auto');
  assert.equal(res.selected, 'en');
  assert.ok(res.warnings.some((w) => w.includes('de-DE')));
});

test('empty available set warns and selects nothing', () => {
  const res = negotiate({ preferencesText: 'en', available: [], version: 'v2' });
  assert.equal(res.selected, '');
  assert.ok(res.warnings.length > 0);
});

test('switching available set changes final result', () => {
  const req = { preferencesText: 'zh-TW;q=0.9,en;q=0.8', version: 'v2-region' };
  assert.equal(negotiate({ ...req, available: ['zh', 'en'] }).selected, 'zh');
  assert.equal(negotiate({ ...req, available: ['zh-TW', 'en'] }).selected, 'zh-TW');
});

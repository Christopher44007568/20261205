import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  createInitialState, setRatio, setPseudoEnabled, clearPseudo,
  importOldData, replayStaging, markCommitted, exportPayload,
  stabilityCheck, clearStaging,
} from '../cmd/server/assets/js/state.js';
import { loadState, saveState, memoryStorage, STORAGE_KEY } from '../cmd/server/assets/js/storage.js';

test('ratio and mode changes only adjust view state', () => {
  let s = createInitialState({ entries: [{ id: 'a', source: '保存（Ctrl+S）' }] });
  const before = s.staging;
  s = setRatio(s, 3);
  assert.equal(s.ratio, 3);
  s = setRatio(s, 99);
  assert.equal(s.ratio, 8, 'ratio clamps to max preset');
  s = setPseudoEnabled(s, false);
  assert.equal(s.pseudoEnabled, false);
  s = clearPseudo(s);
  assert.equal(s.pseudoEnabled, false);
  assert.equal(s.staging, before);
  assert.deepEqual(s.entries.map((e) => e.id), ['a']);
});

test('importing legacy v0 data lands in local staging and never claims commit', () => {
  const state = createInitialState();
  const oldData = {
    version: 0,
    exportedAt: '2026-01-01T00:00:00Z',
    strings: [
      { id: 'old-1', text: '旧界面字符串 {name}', status: 'committed', committed: true, version: 7 },
      { id: 'old-2', value: '另一条旧文案 Ctrl+S' },
      '纯字符串记录 https://example.com',
      { id: 'bad' },
      null,
    ],
  };
  const { state: next, report } = importOldData(state, JSON.stringify(oldData));
  assert.equal(report.ok, true);
  assert.equal(report.imported, 3);
  assert.equal(report.skipped, 2);
  assert.equal(report.downgradedClaims, 1);
  assert.equal(next.staging.length, 3);
  for (const rec of next.staging) {
    assert.equal(rec.stage, 'staging');
    assert.equal(rec.committed, false, 'imported record must not be committed');
    assert.equal(rec.committedVersion, null);
    assert.equal(rec.origin, 'import');
  }
  const claimed = next.staging.find((r) => r.source.includes('{name}'));
  assert.equal(claimed.claimedCommitVersion, 7, 'old claim retained as provenance only');
  // The server-side data version is untouched by import.
  assert.equal(next.dataVersion, 0);
});

test('importing our own export resets committed flags to staging', () => {
  let state = createInitialState();
  const { state: imported, report } = importOldData(state, {
    format: 'pseudoloc-preview-export',
    schemaVersion: 2,
    staging: [
      { id: 'stg_x', source: '导出的文案', committed: true, committedVersion: 3, stage: 'committed' },
    ],
  });
  assert.equal(imported.staging[0].committed, false);
  assert.equal(imported.staging[0].stage, 'staging');
  assert.equal(imported.staging[0].claimedCommitVersion, 3, 'old commit claim is kept as provenance');
  assert.equal(report.downgradedClaims, 1);
});

test('unrecognized or corrupt import returns error report without changing state', () => {
  const state = createInitialState();
  const bad = importOldData(state, '{not json');
  assert.equal(bad.report.ok, false);
  assert.equal(bad.state.staging.length, 0);
  const weird = importOldData(state, { nothing: true });
  assert.equal(weird.report.ok, false);
  assert.equal(weird.state.staging.length, 0);
});

test('replay recomputes deterministically and stays staging', () => {
  let state = createInitialState({ ratio: 2 });
  const imported = importOldData(state, { items: [{ source: '重复预览的中文原文 {user}' }] });
  state = imported.state;
  const replay = replayStaging(state);
  assert.equal(replay.report.replayed, 1);
  assert.equal(replay.report.stable, 1);
  assert.equal(replay.state.staging[0].replayCount, 1);
  assert.equal(replay.state.staging[0].committed, false);
  const again = replayStaging(replay.state);
  assert.equal(again.state.staging[0].replayCount, 2);
  assert.equal(again.previews[0].text, replay.previews[0].text);
});

test('only explicit markCommitted promotes records and bumps data version', () => {
  let state = createInitialState({ dataVersion: 0 });
  state = importOldData(state, ['待提交文案']).state;
  assert.equal(state.staging[0].committed, false);
  state = markCommitted(state, 1, '首次提交');
  assert.equal(state.dataVersion, 1);
  assert.equal(state.staging[0].committed, true);
  assert.equal(state.staging[0].committedVersion, 1);
  assert.equal(state.report.committed, 1);
});

test('export round-trips through import as staging', () => {
  let state = createInitialState({ ratio: 2.5, pseudoEnabled: true });
  state = importOldData(state, ['导出再导入的句子（Ctrl+S）']).state;
  state = markCommitted(state, 4, 'whatever');
  const payload = exportPayload(state);
  assert.equal(payload.format, 'pseudoloc-preview-export');
  assert.equal(payload.settings.ratio, 2.5);
  const reimported = importOldData(createInitialState(), payload);
  assert.equal(reimported.state.staging.length, 1);
  assert.equal(reimported.state.staging[0].committed, false);
  assert.equal(reimported.state.staging[0].source, '导出再导入的句子（Ctrl+S）');
  assert.equal(reimported.report.downgradedClaims, 1);
});

test('stability check covers entries and staging at every ratio', () => {
  const state = createInitialState({
    entries: [{ id: 'e1', source: '稳定原文 {name} Ctrl+S' }],
    staging: [{ id: 's1', source: '暂存原文' }],
  });
  const result = stabilityCheck(state);
  assert.equal(result.ok, true);
  assert.ok(result.checked >= 14); // 2 sources x 7 ratios
  assert.equal(result.mismatches.length, 0);
});

test('clearStaging empties local records', () => {
  let state = importOldData(createInitialState(), ['a', 'b']).state;
  assert.equal(state.staging.length, 2);
  state = clearStaging(state);
  assert.equal(state.staging.length, 0);
});

test('localStorage driver round-trips staging and quarantines corruption', () => {
  const driver = memoryStorage();
  const state = createInitialState({ ratio: 3, pseudoEnabled: false });
  const imported = importOldData(state, ['持久化文案 {x}']).state;
  assert.equal(saveState(driver, imported), true);
  const loaded = loadState(driver);
  assert.equal(loaded.ok, true);
  assert.equal(loaded.value.ratio, 3);
  assert.equal(loaded.value.pseudoEnabled, false);
  assert.equal(loaded.value.staging.length, 1);
  assert.equal(loaded.value.staging[0].source, '持久化文案 {x}');

  driver.setItem(STORAGE_KEY, '{broken json');
  const corrupt = loadState(driver);
  assert.equal(corrupt.ok, false);
  assert.equal(corrupt.corrupt, true);
});

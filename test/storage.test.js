import test from 'node:test';
import assert from 'node:assert/strict';

import { SnapshotRepository } from '../web/js/storage.js';
import { buildTamperedSample, buildTruncatedSample } from '../web/js/samples.js';
import { memoryStorage, sampleState, sampleMeta } from './helpers.js';

test('saves and re-reads snapshots with parsed state attached', async () => {
	const repo = new SnapshotRepository(memoryStorage());
	const entry = await repo.saveSnapshot(sampleState(), sampleMeta());

	const entries = await repo.listSnapshotsAsync();
	assert.equal(entries.length, 1);
	assert.equal(entries[0].id, entry.id);
	assert.equal(entries[0].corrupt, false);
	assert.equal(entries[0].parsed.state.route, '/orders');
	assert.equal(entries[0].parsed.meta.tabId, 'tab-test');
});

test('quarantines tampered imports instead of restoring a usable page', async () => {
	const storage = memoryStorage();
	const repo = new SnapshotRepository(storage);
	const raw = await buildTamperedSample(sampleMeta());
	const entry = await repo.importRaw(raw);

	assert.equal(entry.corrupt, true);
	assert.match(entry.corruptReason, /checksum-mismatch/);

	const entries = await repo.listSnapshotsAsync();
	assert.equal(entries.length, 1);
	assert.equal(entries[0].corrupt, true);
	assert.equal(entries[0].parsed, null);

	// The quarantined entry remains removable but can never produce state.
	repo.deleteSnapshot(entry.id);
	assert.equal((await repo.listSnapshotsAsync()).length, 0);
});

test('quarantines truncated JSON with invalid-json reason', async () => {
	const repo = new SnapshotRepository(memoryStorage());
	const entry = await repo.importRaw(buildTruncatedSample());
	assert.equal(entry.corrupt, true);
	assert.match(entry.corruptReason, /invalid-json/);
});

test('survives an unreadable index without throwing into callers', async () => {
	const storage = memoryStorage();
	storage.setItem('history-snapshot-differ:v1:index', '{not-json');
	const repo = new SnapshotRepository(storage);

	const entries = await repo.listSnapshotsAsync();
	assert.deepEqual(entries, []);

	await repo.saveSnapshot(sampleState(), sampleMeta());
	assert.equal((await repo.listSnapshotsAsync()).length, 1);
});

test('clear removes every snapshot but keeps the storage handle usable', async () => {
	const repo = new SnapshotRepository(memoryStorage());
	await repo.saveSnapshot(sampleState(), sampleMeta());
	repo.clear();
	assert.deepEqual(await repo.listSnapshotsAsync(), []);
});

import test from 'node:test';
import assert from 'node:assert/strict';

import {
	serializeSnapshot,
	parseSnapshot,
	CorruptSnapshotError,
	CURRENT_VERSION,
	buildEnvelopeAtVersion,
} from '../web/js/codec.js';
import { stableStringify, sha256Hex } from '../web/js/util.js';
import { sampleState, sampleMeta } from './helpers.js';

test('round-trips a current-version snapshot and keeps all sections', async () => {
	const state = sampleState();
	const text = await serializeSnapshot(state, sampleMeta());
	const parsed = await parseSnapshot(text);

	assert.equal(parsed.version, CURRENT_VERSION);
	assert.equal(parsed.migratedFrom, null);
	assert.deepEqual(parsed.state, {
		...state,
		expanded: [...state.expanded].sort(),
	});
	assert.equal(parsed.meta.id, 'snap-test-1');
});

test('migrates v1 collapsedIds into the v3 expanded array', async () => {
	const envelope = {
		format: 'history-snapshot',
		version: 1,
		checksum: '',
		payload: {
			state: {
				route: '/customers',
				query: { page: '2' },
				filters: { keyword: 'acme' },
				collapsedIds: ['panel-orders', 'panel-reports'],
				data: { 'note-legacy': { id: 'note-legacy' } },
				dataVersion: 1,
			},
			meta: sampleMeta(),
		},
	};
	envelope.checksum = await sha256Hex(stableStringify(envelope.payload));

	const parsed = await parseSnapshot(JSON.stringify(envelope));
	assert.equal(parsed.version, 1);
	assert.equal(parsed.migratedFrom, 1);
	assert.deepEqual(parsed.state.expanded, []);
	assert.deepEqual(parsed.state.localData, { 'note-legacy': { id: 'note-legacy' } });
	assert.equal(parsed.state.route, '/customers');
});

test('migrates v2 expanded map and data bag to v3 shape', async () => {
	const envelope = await buildEnvelopeAtVersion(2,
		{
			route: '/reports',
			query: { range: '30d' },
			filters: { status: ['closed'] },
			expanded: { 'panel-reports': true, 'panel-orders': false },
			data: { 'note-v2': { id: 'note-v2' } },
			dataVersion: 2,
		},
		sampleMeta(),
	);

	const parsed = await parseSnapshot(JSON.stringify(envelope));
	assert.equal(parsed.migratedFrom, 2);
	assert.deepEqual(parsed.state.expanded, ['panel-reports']);
	assert.deepEqual(parsed.state.localData, { 'note-v2': { id: 'note-v2' } });
});

test('rejects tampered payload with checksum mismatch and never returns state', async () => {
	const text = await serializeSnapshot(sampleState(), sampleMeta());
	const envelope = JSON.parse(text);
	envelope.payload.state.route = '/tampered';

	await assert.rejects(
		() => parseSnapshot(JSON.stringify(envelope)),
		(err) => err instanceof CorruptSnapshotError && err.reason === 'checksum-mismatch',
	);
});

test('rejects truncated / invalid JSON as corrupt', async () => {
	await assert.rejects(
		() => parseSnapshot('{"format":"history-snapshot",'),
		(err) => err instanceof CorruptSnapshotError && err.reason === 'invalid-json',
	);
});

test('rejects unknown formats and unsupported versions', async () => {
	const badFormat = { format: 'something-else', version: 3, checksum: 'x', payload: {} };
	await assert.rejects(() => parseSnapshot(JSON.stringify(badFormat)),
		(err) => err.reason === 'unknown-format');

	const badVersion = { format: 'history-snapshot', version: 99, checksum: 'x', payload: {} };
	await assert.rejects(() => parseSnapshot(JSON.stringify(badVersion)),
		(err) => err.reason === 'unsupported-version');
});

test('rejects structurally invalid state even with a valid checksum', async () => {
	const payload = {
		state: { route: 'no-leading-slash', query: {}, filters: {}, expanded: [], localData: {}, dataVersion: 0 },
		meta: sampleMeta(),
	};
	const envelope = {
		format: 'history-snapshot',
		version: CURRENT_VERSION,
		checksum: await sha256Hex(stableStringify(payload)),
		payload,
	};
	await assert.rejects(() => parseSnapshot(JSON.stringify(envelope)),
		(err) => err instanceof CorruptSnapshotError && err.code === 'CORRUPT_SNAPSHOT');
});

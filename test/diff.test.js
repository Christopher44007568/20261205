import test from 'node:test';
import assert from 'node:assert/strict';

import { diffStates } from '../web/js/diff.js';
import { sampleState } from './helpers.js';

function parsed(state, overrides = {}) {
	return {
		state,
		meta: { id: 'x', origin: 'o', tabId: 't', label: 'L', createdAt: '2026-12-05T08:00:00.000Z' },
		...overrides,
	};
}

test('reports no changes for identical states', () => {
	const state = sampleState();
	const diff = diffStates(state, sampleState());
	assert.equal(diff.summary.hasChanges, false);
	assert.deepEqual(Object.values(diff.summary.counts), [0, 0, 0, 0, 0]);
});

test('detects route changes independently', () => {
	const diff = diffStates(sampleState(), sampleState({ route: '/reports' }));
	assert.equal(diff.route.changed, true);
	assert.equal(diff.route.base, '/orders');
	assert.equal(diff.route.target, '/reports');
	assert.equal(diff.query.changed, false);
});

test('classifies query params as added, removed and changed', () => {
	const base = sampleState({ query: { keep: '1', change: 'old', drop: 'x' }, filters: {} });
	const target = sampleState({ query: { keep: '1', change: 'new', add: 'y' }, filters: {} });
	const diff = diffStates(base, target);

	assert.deepEqual(diff.query.added, [{ key: 'add', value: 'y' }]);
	assert.deepEqual(diff.query.removed, [{ key: 'drop', value: 'x' }]);
	assert.deepEqual(diff.query.changes, [{ key: 'change', from: 'old', to: 'new' }]);
	assert.equal(diff.query.unchangedCount, 1);
});

test('tracks expanded component ids as a set diff', () => {
	const base = sampleState({ expanded: ['panel-orders', 'panel-customers'] });
	const target = sampleState({ expanded: ['panel-orders', 'panel-reports'] });
	const diff = diffStates(base, target);

	assert.deepEqual(diff.expanded.added, ['panel-reports']);
	assert.deepEqual(diff.expanded.removed, ['panel-customers']);
	assert.equal(diff.expanded.unchangedCount, 1);
});

test('separates local data key changes from data version direction', () => {
	const base = sampleState({
		localData: { a: 1, b: 2 },
		dataVersion: 5,
	});
	const target = sampleState({
		localData: { b: 2, c: 3 },
		dataVersion: 2,
	});
	const diff = diffStates(base, target);

	assert.equal(diff.localData.dataVersion.targetIsOlder, true);
	assert.equal(diff.localData.dataVersion.targetIsNewer, false);
	assert.deepEqual(diff.localData.keys.added, [{ key: 'c', value: 3 }]);
	assert.deepEqual(diff.localData.keys.removed, [{ key: 'a', value: 1 }]);
	assert.equal(diff.localData.changed, true);
});

test('filter array values are compared structurally', () => {
	const base = sampleState({ filters: { status: ['open'], keyword: '' } });
	const target = sampleState({ filters: { status: ['open', 'closed'], keyword: '' } });
	const diff = diffStates(base, target);
	assert.equal(diff.filters.changes.length, 1);
	assert.deepEqual(diff.filters.changes[0].to, ['open', 'closed']);
});

import test from 'node:test';
import assert from 'node:assert/strict';

import { planRestore, applyRestore } from '../web/js/restore.js';
import { sampleState, sampleMeta } from './helpers.js';

function snapshotEntry(state, overrides = {}) {
	return {
		state,
		meta: sampleMeta(overrides),
	};
}

test('restores only the selected sections and leaves others untouched', () => {
	const current = sampleState({ route: '/reports', filters: { keyword: 'current' } });
	const snapshot = snapshotEntry(sampleState({ route: '/orders', filters: { keyword: 'snapshot' } }));

	const plan = planRestore(current, snapshot, ['route']);
	assert.equal(plan.sections.route.changed, true);
	assert.equal(plan.hasAnyChange, true);

	const next = applyRestore(current, snapshot, plan);
	assert.equal(next.route, '/orders');
	assert.deepEqual(next.filters, { keyword: 'current' });
	assert.deepEqual(next.query, current.query);
});

test('local data merge fills missing keys but preserves newer business data', () => {
	const current = sampleState({
		localData: { 'note-2': { id: 'note-2', text: 'newer local note' } },
		dataVersion: 9,
	});

	const snapshot = snapshotEntry(sampleState({
		localData: {
			'note-1': { id: 'note-1', text: 'from snapshot' },
			'note-2': { id: 'note-2', text: 'stale snapshot note' },
		},
		dataVersion: 3,
	}));

	const plan = planRestore(current, snapshot, ['localData']);
	assert.deepEqual(plan.sections.localData.mergedKeys, ['note-1']);
	assert.deepEqual(plan.sections.localData.preservedKeys, ['note-2']);
	assert.ok(plan.warnings.some((warning) => warning.level === 'warning'));

	const next = applyRestore(current, snapshot, plan);
	assert.deepEqual(next.localData['note-1'], { id: 'note-1', text: 'from snapshot' });
	assert.deepEqual(next.localData['note-2'], { id: 'note-2', text: 'newer local note' });
	assert.equal(next.dataVersion, 9, 'data version must not roll backwards');
});

test('newer snapshot advances the data version but still never deletes local keys', () => {
	const current = sampleState({ localData: { fresh: { id: 'fresh' } }, dataVersion: 1 });
	const snapshot = snapshotEntry(sampleState({ localData: { fresh: { id: 'fresh' }, old: { id: 'old' } }, dataVersion: 4 }));

	const plan = planRestore(current, snapshot, ['localData']);
	const next = applyRestore(current, snapshot, plan);

	assert.deepEqual(next.localData.fresh, { id: 'fresh' });
	assert.deepEqual(next.localData.old, { id: 'old' });
	assert.equal(next.dataVersion, 4);
});

test('rejects unknown restore sections', () => {
	const current = sampleState();
	const snapshot = snapshotEntry(sampleState());
	assert.throws(() => planRestore(current, snapshot, ['passwords']), /unknown restore section/);
});

test('expanded restore replaces the full set when selected', () => {
	const current = sampleState({ expanded: ['panel-orders'] });
	const snapshot = snapshotEntry(sampleState({ expanded: ['panel-reports', 'panel-customers'] }));

	const plan = planRestore(current, snapshot, ['expanded']);
	const next = applyRestore(current, snapshot, plan);
	assert.deepEqual(next.expanded.sort(), ['panel-customers', 'panel-reports']);
	assert.equal(next.route, current.route);
});

// DOM-level integration test using jsdom (provided via NODE_PATH at runtime).
// Run with: NODE_PATH=/tmp/npmprobe/node_modules node --test test/browser-dom.test.js

import test from 'node:test';
import assert from 'node:assert/strict';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const { JSDOM } = require('jsdom');

import { AppState } from '../web/js/app-state.js';
import { SnapshotRepository } from '../web/js/storage.js';
import { diffSnapshots } from '../web/js/diff.js';
import { planRestore, applyRestore } from '../web/js/restore.js';
import { renderSnapshotList, bindSnapshotList } from '../web/js/ui/snapshot-list.js';
import { renderDiffView } from '../web/js/ui/diff-view.js';
import { renderRestorePanel, bindRestorePanel } from '../web/js/ui/restore-view.js';
import { renderLivePanel, bindLivePanel } from '../web/js/ui/live-panel.js';
import { buildTamperedSample, buildLegacyV1Sample } from '../web/js/samples.js';
import { memoryStorage, sampleMeta } from './helpers.js';

function makeDom() {
	const dom = new JSDOM('<!DOCTYPE html><body><div id="host"></div></body>', { url: 'http://localhost/' });
	return dom;
}

test('live panel renders and mutates every state section', () => {
	const dom = makeDom();
	const container = dom.window.document.querySelector('#host');
	const storage = memoryStorage();
	const app = new AppState('tab-dom', storage);

	renderLivePanel(container, app, 'tab-dom');
	bindLivePanel(container, app);

	container.querySelector('[data-control="route"]').value = '/reports';
	container.querySelector('[data-control="route"]').dispatchEvent(new dom.window.Event('change', { bubbles: true }));
	assert.equal(app.state.route, '/reports');

	container.querySelector('[data-control="expanded"][value="panel-reports"]').checked = true;
	container.querySelector('[data-control="expanded"][value="panel-reports"]')
		.dispatchEvent(new dom.window.Event('change', { bubbles: true }));
	assert.ok(app.state.expanded.includes('panel-reports'));

	const noteInput = container.querySelector('[data-control="note-text"]');
	noteInput.value = '后产生的业务数据';
	container.querySelector('[data-control="note-add"]').click();
	const versionBefore = app.state.dataVersion;
	assert.equal(versionBefore, 2);
	assert.ok(Object.values(app.state.localData).some((note) => note.text === '后产生的业务数据'));
});

test('snapshot list labels origin/tab and quarantines a tampered entry', async () => {
	const dom = makeDom();
	const container = dom.window.document.querySelector('#host');
	const repo = new SnapshotRepository(memoryStorage());

	await repo.saveSnapshot({
		route: '/orders', query: {}, filters: {}, expanded: [], localData: {}, dataVersion: 1,
	}, { ...sampleMeta(), id: 'good-1', label: '正常快照', origin: 'manual-capture', tabId: 'tab-alpha' });

	await repo.importRaw(await buildTamperedSample(sampleMeta({ id: 'bad-1' })));
	const entries = await repo.listSnapshotsAsync();

	const picks = [];
	const actions = [];
	bindSnapshotList(container, {
		onPick: (side, id) => picks.push([side, id]),
		onAction: (action, id) => actions.push([action, id]),
	});
	renderSnapshotList(container, entries, { a: null, b: null });

	const goodRadio = container.querySelector('.snapshot:not(.snapshot-corrupt) input[name="pick-a"]');
	goodRadio.checked = true;
	goodRadio.dispatchEvent(new dom.window.Event('change', { bubbles: true }));
	assert.deepEqual(picks[0], ['a', 'good-1']);

	container.querySelector('.snapshot:not(.snapshot-corrupt) [data-action="delete"]').click();
	assert.deepEqual(actions[0], ['delete', 'good-1']);

	const articles = container.querySelectorAll('.snapshot');
	assert.equal(articles.length, 2);
	assert.ok(container.querySelector('.snapshot-corrupt .badge-corrupt').textContent.includes('不可恢复'));
	assert.ok(container.textContent.includes('manual-capture'));
	assert.ok(container.textContent.includes('tab-alpha'));

	const corruptArticle = container.querySelector('.snapshot-corrupt');
	assert.equal(corruptArticle.querySelectorAll('input[type="radio"]').length, 0,
		'corrupt snapshots cannot be picked for comparison');
});

test('diff view renders one row per changed section for two tabs', async () => {
	const dom = makeDom();
	const container = dom.window.document.querySelector('#host');
	const repo = new SnapshotRepository(memoryStorage());

	const entryA = await repo.saveSnapshot({
		route: '/orders', query: { page: '1' }, filters: { status: ['open'] },
		expanded: ['panel-orders'], localData: { a: 1 }, dataVersion: 1,
	}, { ...sampleMeta(), id: 'a1', origin: 'tab-a', tabId: 'tab-a', label: 'A 标签页' });
	const entryB = await repo.saveSnapshot({
		route: '/reports', query: { page: '2' }, filters: { status: ['closed'] },
		expanded: ['panel-reports'], localData: { b: 2 }, dataVersion: 2,
	}, { ...sampleMeta(), id: 'b1', origin: 'tab-b', tabId: 'tab-b', label: 'B 标签页' });

	const entries = await repo.listSnapshotsAsync();
	const parsedA = entries.find((entry) => entry.id === entryA.id).parsed;
	const parsedB = entries.find((entry) => entry.id === entryB.id).parsed;
	renderDiffView(container, diffSnapshots(parsedA, parsedB));

	assert.ok(container.textContent.includes('tab-a'));
	assert.ok(container.textContent.includes('tab-b'));
	assert.equal(container.querySelectorAll('.diff-section.has-change').length, 5);
	assert.ok(container.textContent.includes('有差异'));
});

test('restore panel previews the plan and applying it preserves newer data', async () => {
	const dom = makeDom();
	const container = dom.window.document.querySelector('#host');
	const repo = new SnapshotRepository(memoryStorage());
	const app = new AppState('tab-live', memoryStorage());

	app.addLocalNote('当前较新的备注');
	const current = app.snapshot();

	const saved = await repo.saveSnapshot({
		route: '/customers',
		query: { from: 'snapshot' },
		filters: { keyword: 'snapshot' },
		expanded: ['panel-customers'],
		localData: { 'note-legacy': { id: 'note-legacy', text: '快照独有' } },
		dataVersion: 1,
	}, { ...sampleMeta(), id: 'snap-old' });
	const snapshot = (await repo.listSnapshotsAsync()).find((entry) => entry.id === saved.id);

	let appliedPlan = null;
	renderRestorePanel(container, snapshot, current, {
		onPreview: (selected) => {
			appliedPlan = planRestore(current, snapshot.parsed, selected);
			return appliedPlan;
		},
		onApply: () => {},
		onCancel: () => {},
	});
	bindRestorePanel(container);

	container.querySelector('[data-action="preview"]').click();
	assert.ok(container.textContent.includes('恢复计划'));
	assert.ok(container.textContent.includes('不会回退'));

	// localData is opt-in: explicitly select every section for this check.
	container.querySelectorAll('.restore-option input').forEach((checkbox) => {
		checkbox.checked = true;
	});
	container.querySelector('[data-action="preview"]').click();

	const next = applyRestore(current, snapshot.parsed, appliedPlan);
	assert.equal(next.route, '/customers');
	assert.ok(Object.values(next.localData).some((note) => note.text === '当前较新的备注'),
		'business data created after the snapshot must survive');
	assert.ok(next.localData['note-legacy'], 'missing snapshot-only key is filled in');
	assert.equal(next.dataVersion, current.dataVersion, 'version never rolls back');
});

test('legacy v1 import is migrated and still comparable', async () => {
	const repo = new SnapshotRepository(memoryStorage());
	const raw = await buildLegacyV1Sample(sampleMeta({ id: 'legacy-1' }));
	const entry = await repo.importRaw(raw);

	assert.equal(entry.corrupt, false);
	const parsed = (await repo.listSnapshotsAsync())[0].parsed;
	assert.equal(parsed.migratedFrom, 1);
	assert.equal(parsed.state.route, '/customers');
	assert.deepEqual(parsed.state.expanded, []);
	assert.ok(parsed.state.localData['note-legacy']);
});

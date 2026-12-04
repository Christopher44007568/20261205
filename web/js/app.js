import { AppState } from './app-state.js';
import { SnapshotRepository } from './storage.js';
import { SimulatorClient } from './simulator-client.js';
import { diffSnapshots } from './diff.js';
import { planRestore, applyRestore } from './restore.js';
import { renderSnapshotList, bindSnapshotList } from './ui/snapshot-list.js';
import { renderDiffView } from './ui/diff-view.js';
import { renderRestorePanel, bindRestorePanel } from './ui/restore-view.js';
import { renderLivePanel, bindLivePanel } from './ui/live-panel.js';
import { renderSimulatorPanel, bindSimulatorPanel } from './ui/simulator-panel.js';
import { buildLegacyV1Sample, buildLegacyV2Sample, buildTamperedSample, buildTruncatedSample } from './samples.js';
import { shortId } from './util.js';

class SnapshotApp {
	constructor() {
		this.repo = new SnapshotRepository(localStorage);
		this.client = new SimulatorClient({});
		this.appState = new AppState(this.client.tabId, localStorage);
		this.selection = { a: null, b: null };
		this.comparison = null;
		this.pendingPlan = null;
		this.pendingSnapshot = null;

		this.refs = {
			live: document.querySelector('#live-panel'),
			list: document.querySelector('#snapshot-list'),
			diff: document.querySelector('#diff-view'),
			restore: document.querySelector('#restore-panel'),
			simulator: document.querySelector('#simulator-panel'),
			status: document.querySelector('#app-status'),
		};
	}

	start() {
		this.appState.subscribe(() => this.renderLive());
		this.bindToolbar();
		bindLivePanel(this.refs.live, this.appState);
		bindSimulatorPanel(this.refs.simulator, this.client);
		bindRestorePanel(this.refs.restore);
		bindSnapshotList(this.refs.list, {
			onPick: (side, id) => {
				this.selection[side] = id;
				this.repo.listSnapshotsAsync().then((entries) => this.renderDiff(entries));
			},
			onAction: (action, id) => {
				this.repo.listSnapshotsAsync().then((entries) => this.handleListAction(action, id, entries));
			},
		});
		renderSimulatorPanel(this.refs.simulator, this.client, this.client.tabId);
		this.renderAll();
	}

	bindToolbar() {
		document.querySelector('[data-action="capture"]').addEventListener('click', async () => {
			await this.repo.saveSnapshot(this.appState.snapshot(), {
				origin: 'manual-capture',
				tabId: this.client.tabId,
				label: `标签页 ${this.client.tabId.slice(-4)} · ${new Date().toLocaleTimeString()}`,
			});
			this.flash('快照已保存（仅本浏览器）');
			this.renderList();
		});

		document.querySelector('[data-action="import-v1"]').addEventListener('click', () =>
			this.importSample(() => buildLegacyV1Sample(this.sampleMeta('v1 旧版快照'))));
		document.querySelector('[data-action="import-v2"]').addEventListener('click', () =>
			this.importSample(() => buildLegacyV2Sample(this.sampleMeta('v2 旧版快照'))));
		document.querySelector('[data-action="import-tampered"]').addEventListener('click', () =>
			this.importSample(() => buildTamperedSample(this.sampleMeta('被篡改的快照'))));
		document.querySelector('[data-action="import-truncated"]').addEventListener('click', () =>
			this.importSample(async () => buildTruncatedSample()));
		document.querySelector('[data-action="clear-all"]').addEventListener('click', () => {
			this.repo.clear();
			this.selection = { a: null, b: null };
			this.comparison = null;
			this.renderAll();
		});
	}

	sampleMeta(label) {
		return {
			id: shortId('snap'),
			origin: 'sample-import',
			tabId: this.client.tabId,
			label,
			createdAt: new Date().toISOString(),
		};
	}

	async importSample(builder) {
		const raw = await builder();
		await this.repo.importRaw(raw, { origin: 'sample-import', tabId: this.client.tabId });
		this.flash('导入完成：有效快照已迁移，损坏快照已隔离且不可恢复');
		this.renderList();
	}

	async renderList() {
		const entries = await this.repo.listSnapshotsAsync();
		renderSnapshotList(this.refs.list, entries, this.selection);
	}

	async renderDiff(entries) {
		const entryA = entries.find((entry) => entry.id === this.selection.a);
		const entryB = entries.find((entry) => entry.id === this.selection.b);
		if (!entryA || !entryB || entryA.corrupt || entryB.corrupt) {
			this.comparison = null;
			renderDiffView(this.refs.diff, null);
			return;
		}
		this.comparison = diffSnapshots(entryA.parsed, entryB.parsed);
		renderDiffView(this.refs.diff, this.comparison);
	}

	async handleListAction(action, id, entries) {
		const entry = entries.find((item) => item.id === id);
		if (action === 'delete') {
			this.repo.deleteSnapshot(id);
			if (this.selection.a === id || this.selection.b === id) {
				this.selection = { a: null, b: null };
			}
			this.renderAll();
			return;
		}
		if (action === 'export') {
			this.exportEntry(entry);
			return;
		}
		if (action === 'restore' && !entry.corrupt) {
			this.openRestore(entry);
		}
	}

	exportEntry(entry) {
		const blob = new Blob([entry.serialized], { type: 'application/json' });
		const url = URL.createObjectURL(blob);
		const link = document.createElement('a');
		link.href = url;
		link.download = `${entry.meta.id}.snapshot.json`;
		link.click();
		URL.revokeObjectURL(url);
		this.flash('快照已导出，可在另一个标签页通过浏览器存储共存并排核对');
	}

	openRestore(entry) {
		this.pendingSnapshot = entry;
		this.pendingPlan = null;
		renderRestorePanel(this.refs.restore, entry, this.appState.snapshot(), {
			onPreview: (selected) => {
				this.pendingPlan = planRestore(this.appState.snapshot(), entry.parsed, selected);
				return this.pendingPlan;
			},
			onApply: () => {
				if (!this.pendingPlan) {
					this.flash('请先预览差异再恢复');
					return;
				}
				const next = applyRestore(this.appState.snapshot(), entry.parsed, this.pendingPlan);
				this.appState.replaceState(next, { section: 'restore' });
				this.flash('部分恢复已按计划应用，较新的业务数据未被覆盖');
				this.pendingPlan = null;
				this.renderAll();
			},
			onCancel: () => {
				this.pendingPlan = null;
				this.pendingSnapshot = null;
				this.refs.restore.innerHTML = '<p class="muted">已取消恢复，当前页面状态未改变。</p>';
			},
		});
		this.refs.restore.scrollIntoView({ behavior: 'smooth' });
	}

	renderLive() {
		renderLivePanel(this.refs.live, this.appState, this.client.tabId);
	}

	async renderAll() {
		this.renderLive();
		const entries = await this.repo.listSnapshotsAsync();
		renderSnapshotList(this.refs.list, entries, this.selection);
		await this.renderDiff(entries);
	}

	flash(message) {
		this.refs.status.textContent = message;
		this.refs.status.classList.add('visible');
		clearTimeout(this.flashTimer);
		this.flashTimer = setTimeout(() => this.refs.status.classList.remove('visible'), 3500);
	}
}

document.addEventListener('DOMContentLoaded', () => {
	new SnapshotApp().start();
});

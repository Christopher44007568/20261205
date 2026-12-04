// Snapshot list with per-tab origin labels, corruption quarantine and
// A/B selectors for side-by-side comparison.

import { formatClock } from '../util.js';
import { escapeHtml } from './escape.js';

export function renderSnapshotList(container, entries, selection, handlers) {
	if (entries.length === 0) {
		container.innerHTML = '<p class="muted">还没有快照。所有快照仅保存在本浏览器 localStorage。</p>';
		return;
	}

	container.innerHTML = entries.map((entry) => {
		if (entry.corrupt) {
			return `
				<article class="snapshot snapshot-corrupt" data-id="${escapeHtml(entry.id)}">
					<header>
						<strong>${escapeHtml(entry.meta.label)}</strong>
						<span class="badge badge-corrupt">损坏 · 不可恢复</span>
					</header>
					<p class="muted">原因：${escapeHtml(entry.corruptReason ?? 'unknown')}</p>
					<p class="muted">来源 ${escapeHtml(entry.meta.origin)} · 标签页 ${escapeHtml(entry.meta.tabId)}</p>
					<div class="snapshot-actions">
						<button type="button" data-action="delete">删除损坏条目</button>
					</div>
				</article>`;
		}

		const parsed = entry.parsed;
		const migrated = parsed.migratedFrom
			? `<span class="badge badge-migrated">v${parsed.migratedFrom}→v3</span>`
			: `<span class="badge badge-version">v${parsed.version}</span>`;
		return `
			<article class="snapshot" data-id="${escapeHtml(entry.id)}">
				<header>
					<strong>${escapeHtml(entry.meta.label)}</strong>
					${migrated}
				</header>
				<p class="muted">
					来源 <code>${escapeHtml(entry.meta.origin)}</code> ·
					标签页 <code>${escapeHtml(entry.meta.tabId)}</code>
				</p>
				<p class="muted">${escapeHtml(formatClock(entry.meta.createdAt))} ·
					路由 <code>${escapeHtml(parsed.state.route)}</code> ·
					数据版本 ${parsed.state.dataVersion}</p>
				<div class="snapshot-actions">
					<label class="pick">A
						<input type="radio" name="pick-a" value="${escapeHtml(entry.id)}"
							${selection.a === entry.id ? 'checked' : ''}>
					</label>
					<label class="pick">B
						<input type="radio" name="pick-b" value="${escapeHtml(entry.id)}"
							${selection.b === entry.id ? 'checked' : ''}>
					</label>
					<button type="button" data-action="restore">部分恢复</button>
					<button type="button" data-action="export">导出</button>
					<button type="button" data-action="delete">删除</button>
				</div>
			</article>`;
	}).join('');

}

// Bind once per container; innerHTML re-renders keep these delegated handlers.
export function bindSnapshotList(container, handlers) {
	container.addEventListener('change', (event) => {
		const article = event.target.closest('.snapshot');
		if (!article || !event.target.name) return;
		const side = event.target.name === 'pick-a' ? 'a'
			: event.target.name === 'pick-b' ? 'b' : null;
		if (side) handlers.onPick(side, article.dataset.id);
	});

	container.addEventListener('click', (event) => {
		const button = event.target.closest('button[data-action]');
		if (!button) return;
		const article = event.target.closest('.snapshot');
		if (article) handlers.onAction(button.dataset.action, article.dataset.id);
	});
}

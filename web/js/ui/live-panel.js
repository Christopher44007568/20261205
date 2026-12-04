// Controls for the live application state used to build snapshots.

import { ROUTES } from '../app-state.js';
import { escapeHtml } from './escape.js';

export function renderLivePanel(container, app, tabId) {
	const state = app.snapshot();
	const notes = Object.values(state.localData);

	container.innerHTML = `
		<div class="live-head">
			<h3>当前页面状态</h3>
			<span class="badge badge-version">标签页 ${escapeHtml(tabId)}</span>
		</div>
		<p class="muted">数据版本 <strong>${state.dataVersion}</strong> · 路由 <code>${escapeHtml(state.route)}</code></p>

		<label>路由
			<select data-control="route">
				${ROUTES.map((route) => `<option ${route === state.route ? 'selected' : ''}>${route}</option>`).join('')}
			</select>
		</label>

		<fieldset>
			<legend>查询参数</legend>
			${Object.entries(state.query).map(([key, value]) => `
				<div class="kv-row">
					<code>${escapeHtml(key)}</code>
					<input data-control="query" data-key="${escapeHtml(key)}" value="${escapeHtml(value)}">
					<button type="button" data-control="query-remove" data-key="${escapeHtml(key)}">删除</button>
				</div>`).join('')}
			<div class="kv-row">
				<input data-control="query-new-key" placeholder="新参数名">
				<input data-control="query-new-value" placeholder="值">
				<button type="button" data-control="query-add">添加参数</button>
			</div>
		</fieldset>

		<fieldset>
			<legend>本地筛选</legend>
			${['open', 'pending', 'closed'].map((status) => `
				<label class="inline">
					<input type="checkbox" data-control="filter-status" value="${status}"
						${(state.filters.status ?? []).includes(status) ? 'checked' : ''}>
					${status}
				</label>`).join('')}
			<input data-control="filter-keyword" placeholder="关键字" value="${escapeHtml(state.filters.keyword ?? '')}">
		</fieldset>

		<fieldset>
			<legend>组件展开状态</legend>
			${['panel-orders', 'panel-customers', 'panel-reports'].map((id) => `
				<label class="inline">
					<input type="checkbox" data-control="expanded" value="${id}"
						${state.expanded.includes(id) ? 'checked' : ''}>
					${id}
				</label>`).join('')}
		</fieldset>

		<fieldset>
			<legend>本地业务数据（恢复时不会被旧快照覆盖）</legend>
			<ul class="note-list">
				${notes.map((note) => `
					<li><code>${escapeHtml(note.id)}</code> ${escapeHtml(note.text)}
						<button type="button" data-control="note-remove" data-key="${escapeHtml(note.id)}">删除</button>
					</li>`).join('')}
			</ul>
			<div class="kv-row">
				<input data-control="note-text" placeholder="新增业务备注">
				<button type="button" data-control="note-add">新增（版本 +1）</button>
			</div>
		</fieldset>
	`;

}

// Delegated once per container: re-renders replace innerHTML only, so no
// duplicate listeners accumulate across state changes.
export function bindLivePanel(container, app) {
	container.addEventListener('change', (event) => {
		const control = event.target.dataset.control;
		if (control === 'route') app.setRoute(event.target.value);
		if (control === 'query') app.setQueryParam(event.target.dataset.key, event.target.value);
		if (control === 'filter-status') app.toggleFilterStatus(event.target.value);
		if (control === 'expanded') app.toggleExpanded(event.target.value);
	});

	container.addEventListener('input', (event) => {
		if (event.target.dataset.control === 'filter-keyword') {
			app.setFilterKeyword(event.target.value);
		}
	});

	container.addEventListener('click', (event) => {
		const control = event.target.dataset.control;
		if (control === 'query-remove') app.removeQueryParam(event.target.dataset.key);
		if (control === 'query-add') {
			const key = container.querySelector('[data-control="query-new-key"]').value.trim();
			const value = container.querySelector('[data-control="query-new-value"]').value;
			if (key) app.setQueryParam(key, value);
		}
		if (control === 'note-remove') app.removeLocalNote(event.target.dataset.key);
		if (control === 'note-add') {
			const input = container.querySelector('[data-control="note-text"]');
			if (input.value.trim()) {
				app.addLocalNote(input.value.trim());
				input.value = '';
			}
		}
	});
}

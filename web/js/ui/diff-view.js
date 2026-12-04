// Side-by-side diff rendering for two snapshots.

import { formatClock } from '../util.js';
import { escapeHtml } from './escape.js';

export function renderDiffView(container, comparison) {
	if (!comparison) {
		container.innerHTML = '<p class="muted">选择两个快照（损坏快照不可参与比较）后在此并排核对。</p>';
		return;
	}

	const { base, target, state } = comparison;
	container.innerHTML = `
		<div class="diff-meta">
			${metaCard('基准 (A)', base)}
			<div class="diff-arrow">⇄</div>
			${metaCard('对照 (B)', target)}
		</div>
		${renderRoute(state.route)}
		${renderMapSection('query', '查询参数', state.query)}
		${renderMapSection('filters', '本地筛选', state.filters)}
		${renderExpanded(state.expanded)}
		${renderLocalData(state.localData)}
	`;
}

function metaCard(title, meta) {
	return `<div class="diff-card">
		<h4>${title}</h4>
		<div><strong>${escapeHtml(meta.label)}</strong></div>
		<div class="muted">来源: ${escapeHtml(meta.origin)} · 标签页: ${escapeHtml(meta.tabId)}</div>
		<div class="muted">${escapeHtml(formatClock(meta.createdAt))}</div>
	</div>`;
}

function renderRoute(route) {
	return sectionBlock('路由', route.changed, `
		<div class="diff-grid">
			${cell('A', route.base, route.changed ? 'cell-old' : '')}
			${cell('B', route.target, route.changed ? 'cell-new' : '')}
		</div>`);
}

function renderMapSection(key, title, section) {
	const rows = [];
	for (const item of section.removed) {
		rows.push(rowHtml('−', 'tag-removed', item.key, formatValue(item.value), ''));
	}
	for (const item of section.added) {
		rows.push(rowHtml('+', 'tag-added', item.key, '', formatValue(item.value)));
	}
	for (const item of section.changes) {
		rows.push(rowHtml('≠', 'tag-changed', item.key, formatValue(item.from), formatValue(item.to)));
	}
	const body = rows.length
		? rows.join('')
		: `<p class="muted">无差异（${section.unchangedCount} 项一致）</p>`;
	return sectionBlock(title, section.changed, body);
}

function renderExpanded(section) {
	const rows = [];
	for (const id of section.removed) rows.push(rowHtml('−', 'tag-removed', id, '展开', '折叠/移除'));
	for (const id of section.added) rows.push(rowHtml('+', 'tag-added', id, '折叠/移除', '展开'));
	const body = rows.length ? rows.join('') : `<p class="muted">无差异（${section.unchangedCount} 个组件一致）</p>`;
	return sectionBlock('组件展开状态', section.changed, body);
}

function renderLocalData(section) {
	const version = section.dataVersion;
	let versionClass = '';
	let versionNote = '版本一致';
	if (version.targetIsNewer) {
		versionClass = 'cell-new';
		versionNote = 'B 版本更新';
	} else if (version.targetIsOlder) {
		versionClass = 'cell-old';
		versionNote = 'B 版本较旧，恢复时不会覆盖当前业务数据';
	}
	const versionRow = `
		<div class="diff-grid ${versionClass}">
			${cell('A 数据版本', version.base)}
			${cell('B 数据版本', `${version.target}（${versionNote}）`)}
		</div>`;
	const keyRows = renderKeyRows(section.keys);
	return sectionBlock('本地业务数据', section.changed, `${versionRow}
		<h4>数据 key 差异</h4>${keyRows}`);
}

function renderKeyRows(section) {
	const rows = [];
	for (const item of section.removed) {
		rows.push(rowHtml('−', 'tag-removed', item.key, formatValue(item.value), ''));
	}
	for (const item of section.added) {
		rows.push(rowHtml('+', 'tag-added', item.key, '', formatValue(item.value)));
	}
	for (const item of section.changes) {
		rows.push(rowHtml('≠', 'tag-changed', item.key, formatValue(item.from), formatValue(item.to)));
	}
	return rows.length ? rows.join('') : '<p class="muted">数据 key 无差异</p>';
}

function sectionBlock(title, changed, body) {
	return `<section class="diff-section ${changed ? 'has-change' : ''}">
		<h3>${title} ${changed ? '<span class="badge badge-diff">有差异</span>' : '<span class="badge badge-same">一致</span>'}</h3>
		${body}
	</section>`;
}

function rowHtml(symbol, tagClass, key, oldValue, newValue) {
	return `<div class="diff-row">
		<span class="tag ${tagClass}">${symbol}</span>
		<code class="row-key">${escapeHtml(key)}</code>
		<span class="row-old">${oldValue === '' ? '∅' : escapeHtml(oldValue)}</span>
		<span class="row-arrow">→</span>
		<span class="row-new">${newValue === '' ? '∅' : escapeHtml(newValue)}</span>
	</div>`;
}

function cell(label, value, extraClass = '') {
	return `<div class="cell ${extraClass}"><span class="cell-label">${escapeHtml(label)}</span><code>${escapeHtml(String(value))}</code></div>`;
}

function formatValue(value) {
	return typeof value === 'string' ? value : JSON.stringify(value);
}


// Selective restore UI: pick sections, preview the plan, then apply.

import { SECTIONS } from '../diff.js';
import { escapeHtml } from './escape.js';

const SECTION_LABELS = {
	route: '路由',
	query: '查询参数',
	filters: '本地筛选',
	expanded: '组件展开',
	localData: '本地业务数据',
};

export function renderRestorePanel(container, snapshot, currentState, handlers) {
	if (!snapshot || snapshot.corrupt) {
		container.innerHTML = '<p class="muted">损坏的快照不能恢复；请先删除或重新导入。</p>';
		return;
	}
	container._restoreHandlers = handlers;

	container.innerHTML = `
		<h3>部分恢复：${escapeHtml(snapshot.meta.label)}</h3>
		<p class="muted">来源 ${escapeHtml(snapshot.meta.origin)} · 标签页 ${escapeHtml(snapshot.meta.tabId)}</p>
		<fieldset class="restore-sections">
			<legend>选择要恢复的部分（先显示差异，确认后才应用）</legend>
			${SECTIONS.map((section) => `
				<label class="restore-option">
					<input type="checkbox" value="${section}" ${section === 'localData' ? '' : 'checked'}>
					<span>${SECTION_LABELS[section]}</span>
				</label>`).join('')}
		</fieldset>
		<div class="restore-actions">
			<button type="button" data-action="preview">预览差异</button>
			<button type="button" data-action="apply" class="primary" disabled>确认恢复</button>
			<button type="button" data-action="cancel">取消</button>
		</div>
		<div class="restore-plan" hidden></div>
	`;

}

export function bindRestorePanel(container) {
	container.addEventListener('click', (event) => {
		const handlers = container._restoreHandlers;
		const action = event.target.dataset.action;
		if (!handlers || !action) return;
		if (action === 'preview') {
			const selected = [...container.querySelectorAll('input:checked')].map((input) => input.value);
			const plan = handlers.onPreview(selected);
			const planBox = container.querySelector('.restore-plan');
			renderPlan(planBox, plan);
			container.querySelector('[data-action="apply"]').disabled = !plan.hasAnyChange;
		}
		if (action === 'apply') handlers.onApply();
		if (action === 'cancel') handlers.onCancel();
	});
}

function renderPlan(box, plan) {
	box.hidden = false;
	const warnings = plan.warnings.map((warning) =>
		`<li class="warning-${warning.level}">${escapeHtml(warning.message)}</li>`).join('');
	const sectionRows = plan.selected.map((section) => {
		const detail = plan.sections[section];
		if (section === 'localData') {
			return `<li>${SECTION_LABELS[section]}：将补回 ${detail.mergedKeys.length} 个缺失 key，保留 ${detail.preservedKeys.length} 个较新 key</li>`;
		}
		return `<li>${SECTION_LABELS[section]}：${detail.changed ? '将被替换为快照值' : '与当前一致，无变化'}</li>`;
	}).join('');

	box.innerHTML = `
		<h4>恢复计划</h4>
		<ul>${sectionRows}</ul>
		${warnings ? `<ul class="restore-warnings">${warnings}</ul>` : ''}
		<p class="muted">数据版本：当前 ${plan.dataVersion.current} → 不会回退到低于该值（快照为 ${plan.dataVersion.snapshot}）。</p>
	`;
}

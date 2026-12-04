// Panel exercising the Go simulator: origin-labeled requests with local
// retry, plus the server-side ledger view.

import { escapeHtml } from './escape.js';
import { formatClock } from '../util.js';

export function renderSimulatorPanel(container, client, tabId) {
	container.innerHTML = `
		<h3>Go 数据模拟器 · 请求来源与本地重试</h3>
		<p class="muted">当前标签页 <code>${escapeHtml(tabId)}</code>。前 N-1 次请求返回 503，客户端在本地自动重试；每次尝试都由 Go 服务记录到 JSONL 账本。</p>
		<div class="kv-row">
			<label>请求来源 <input data-control="origin" value="manual-demo"></label>
			<label>失败次数阈值 <input data-control="fail-until" type="number" min="1" max="5" value="2" style="width:5rem"></label>
			<button type="button" data-action="send" class="primary">发送（本地自动重试）</button>
			<button type="button" data-action="refresh">刷新服务器账本</button>
			<button type="button" data-action="clear-local">清空本地记录</button>
		</div>
		<div class="sim-result muted">尚未发送请求。</div>
		<div class="sim-columns">
			<div>
				<h4>本地尝试记录（浏览器）</h4>
				<ul data-role="local-log" class="attempt-log"></ul>
			</div>
			<div>
				<h4>服务器来源账本（Go / JSONL）</h4>
				<ul data-role="server-log" class="attempt-log"></ul>
			</div>
		</div>
	`;

	const resultBox = container.querySelector('.sim-result');

	refreshLogs(container, client);
}

export function bindSimulatorPanel(container, client) {
	container.addEventListener('click', async (event) => {
		const action = event.target.dataset.action;
		if (!action) return;
		const resultBox = container.querySelector('.sim-result');
		if (action === 'send') {
			const origin = container.querySelector('[data-control="origin"]').value || 'manual-demo';
			const failUntil = Number(container.querySelector('[data-control="fail-until"]').value) || 2;
			resultBox.textContent = '请求进行中，正在本地重试…';
			const outcome = await client.fetchWithRetry(origin, { failUntil });
			resultBox.textContent = outcome.ok
				? `成功：第 ${outcome.attempt} 次尝试通过，请求 ID ${outcome.requestId}`
				: `失败：已重试 ${outcome.attempt} 次仍未成功（${outcome.error}）`;
			resultBox.classList.toggle('error', !outcome.ok);
			refreshLogs(container, client);
		}
		if (action === 'refresh') refreshLogs(container, client);
		if (action === 'clear-local') {
			client.clearLocalAttempts();
			refreshLogs(container, client);
		}
	});
}

async function refreshLogs(container, client) {
	const localBox = container.querySelector('[data-role="local-log"]');
	const serverBox = container.querySelector('[data-role="server-log"]');

	localBox.innerHTML = client.localAttempts().slice().reverse().map((entry) => `
		<li class="attempt attempt-${escapeHtml(entry.result)}">
			<span class="tag">${entry.attempt}</span>
			<code>${escapeHtml(entry.origin)}</code>
			<span class="muted">${escapeHtml(formatClock(entry.at))}</span>
			<em>${escapeHtml(entry.result)}</em>
		</li>`).join('') || '<li class="muted">无本地记录</li>';

	try {
		const ledger = await client.listServerRequests();
		serverBox.innerHTML = ledger.records.slice().reverse().map((rec) => `
			<li class="attempt attempt-${escapeHtml(rec.result)}">
				<code>${escapeHtml(rec.origin)}</code>
				<span class="muted">tab ${escapeHtml(rec.tabId)} · 尝试 ${rec.attempt}/${rec.failUntil}</span>
				<em>${escapeHtml(rec.result)} · HTTP ${rec.status}</em>
			</li>`).join('') || '<li class="muted">服务器账本为空</li>';
	} catch (err) {
		serverBox.innerHTML = `<li class="muted">无法连接模拟器：${escapeHtml(err.message)}（页面其余功能仍可用）</li>`;
	}
}

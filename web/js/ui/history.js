// 修订历史抽屉：展示后端修订与被替换的旧响应。

import { getState } from '../core/state.js';

export function renderHistory() {
  const { history, lastResponse } = getState();
  const root = document.getElementById('history-content');
  const local = history.map((item) => `
    <div class="revision-item">
      <strong>本地归档：修订 ${item.revision}</strong>
      <div class="hint">业务编号 ${item.bizId}，发布于 ${new Date(item.publishedAt).toLocaleString()}</div>
      <div class="hint">归档时间 ${item.archivedAt ? new Date(item.archivedAt).toLocaleString() : '—'}</div>
      <div>组件数量：${item.components ? item.components.length : 0}</div>
    </div>`).join('');

  const last = lastResponse
    ? `<div class="revision-item">
         <strong>最近一次取样例响应</strong>
         <div class="hint">时间 ${new Date(lastResponse.at).toLocaleString()}</div>
         <div>结果类型：${lastResponse.kind}</div>
         ${lastResponse.message ? `<div class="hint">${lastResponse.message}</div>` : ''}
       </div>`
    : '';

  root.innerHTML = (last || '<p class="hint">暂无响应记录。</p>') +
    (local || '<p class="hint">暂无被替换的旧响应。</p>');
}

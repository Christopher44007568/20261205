// 构建器底部：查询预览、冲突提示、保存前语法校验。

import { validateQuery } from '../core/api.js';
import { currentConflicts, currentQueryText, getState, setValidation } from '../core/state.js';
import { conditionText } from '../core/match.js';

export function renderQueryPanel() {
  const query = currentQueryText();
  const conflicts = currentConflicts();
  const { conditions, support, validation } = getState();

  document.getElementById('query-preview').textContent = query || '// 尚未选择任何条件';

  const banner = document.getElementById('conflict-banner');
  const unsupported = conditions.filter((c) => c.enabled && support[c.feature] === false);
  if (conflicts.length > 0) {
    banner.className = 'banner conflict';
    banner.classList.remove('hidden');
    banner.innerHTML = `<strong>检测到条件冲突：</strong><br>` +
      conflicts.map((c) =>
        `· ${c.reason}（${conditionText(c.a)} ⚔ ${conditionText(c.b)}）；矩阵中将展示实际命中的条件组合`).join('<br>');
  } else if (unsupported.length > 0) {
    banner.className = 'banner conflict';
    banner.classList.remove('hidden');
    banner.innerHTML = `<strong>浏览器不支持的特性，已标出回退：</strong><br>` +
      unsupported.map((c) => `· ${conditionText(c)} —— 匹配时跳过该条件并使用回退版本`).join('<br>');
  } else {
    banner.className = 'banner conflict hidden';
    banner.textContent = '';
  }

  const msg = document.getElementById('validation-msg');
  msg.className = 'banner';
  if (validation.status === 'ok') {
    msg.classList.add('success');
    msg.textContent = `语法校验通过，规范形式：${validation.canonical}`;
  } else if (validation.status === 'error') {
    msg.classList.add('error');
    msg.textContent = `语法校验失败：${validation.message}`;
  } else {
    msg.textContent = '保存前必须通过后端最终语法校验。';
  }

  document.getElementById('save-btn').disabled = !query || validation.status !== 'ok';
}

export async function runValidation() {
  const query = currentQueryText();
  if (!query) {
    setValidation({ status: 'error', message: '查询为空，无法校验', canonical: '' });
    return;
  }
  const res = await validateQuery(query);
  if (res.ok) {
    setValidation({ status: 'ok', message: '', canonical: res.body.canonical });
  } else {
    setValidation({ status: 'error', message: res.body.message || '语法错误', canonical: '' });
  }
}

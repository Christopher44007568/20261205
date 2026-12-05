export function esc(value) {
  return String(value ?? '')
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;')
    .replaceAll("'", '&#39;');
}

export function fmtTime(value) {
  if (!value) return '—';
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return '—';
  return date.toLocaleTimeString('zh-CN', { hour12: false, hour: '2-digit', minute: '2-digit', second: '2-digit' });
}

export const KIND_META = {
  locale: { short: 'LOC', name: '旧 locale 标识', tone: 'locale' },
  region: { short: 'REG', name: '地区别名', tone: 'region' },
  resource: { short: 'FIL', name: '资源文件名', tone: 'resource' },
  preference: { short: 'PREF', name: '已保存偏好', tone: 'preference' },
};

export function kindMeta(kind) {
  return KIND_META[kind] || { short: 'MIG', name: kind || '映射', tone: 'misc' };
}

export function categoryCounts(category) {
  const items = category?.items || [];
  const auto = items.filter((item) => item.auto).length;
  const manual = items.length - auto;
  const unresolved = items.filter((item) => !item.resolved).length;
  return { total: items.length, auto, manual, unresolved };
}

export function computeCounts(categories = []) {
  const counts = { total: 0, auto: 0, manual: 0, unresolved: 0 };
  for (const category of categories) {
    for (const item of category.items || []) {
      counts.total += 1;
      if (item.auto) counts.auto += 1;
      else counts.manual += 1;
      if (!item.resolved) counts.unresolved += 1;
    }
  }
  return counts;
}

export function allCategories(snapshot, plan) {
  return plan?.categories || snapshot?.categories || [];
}

export function codeChip(value, variant = '') {
  const text = value || '—';
  const cls = ['code-chip', variant].filter(Boolean).join(' ');
  return `<code class="${cls}">${esc(text)}</code>`;
}

export function targetChip(item, { migrated = false } = {}) {
  if (migrated && item.target) return codeChip(item.target, 'new');
  if (!item.target) return `<code class="code-chip warn">需指定</code>`;
  if (item.issue) return `<code class="code-chip warn">${esc(item.target)}</code>`;
  return codeChip(item.target, 'new');
}

export function mappingHtml(item, { migrated = false } = {}) {
  return `<span class="mapping">${codeChip(item.old, 'old')}<span class="arrow" aria-hidden="true">→</span>${targetChip(item, { migrated })}</span>`;
}

export function kindChip(kind) {
  return `<span class="chip muted">${esc(kindMeta(kind).short)}</span>`;
}

export function statusChip(kind, text) {
  return `<span class="chip ${kind}">${esc(text)}</span>`;
}

export function statusLabel(status) {
  const map = {
    pending: '进行中', committed: '已提交', rolled_back: '已回滚',
    archived: '已归档', stale: '迟到已归档', confirmed: '确认锁定',
    canceled: '已取消', blocked: '被阻止', invalid: '非法映射',
    superseded: '被新操作归档', preflight: '预检完成',
  };
  return map[status] || status || '记录';
}

export function statusIcon(status) {
  if (status === 'committed' || status === 'confirmed') return '✓';
  if (status === 'rolled_back' || status === 'invalid' || status === 'blocked') return '!';
  if (status === 'stale' || status === 'archived' || status === 'superseded') return '↺';
  if (status === 'canceled') return '×';
  return '·';
}

export function historyTone(status) {
  if (status === 'committed' || status === 'confirmed') return 'ok';
  if (status === 'rolled_back' || status === 'invalid' || status === 'blocked') return 'bad';
  if (status === 'stale' || status === 'archived' || status === 'superseded') return 'stale';
  return '';
}

export function shortRunId(runId) {
  if (!runId) return '—';
  return runId.length > 14 ? `${runId.slice(0, 10)}…` : runId;
}

export function phaseLabel(phase) {
  return phase === 'migrated' ? '新代码已生效' : '旧代码运行中';
}

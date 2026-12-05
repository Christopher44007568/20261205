// Renderers for the local staging panel and the version/comparison panel.

import { el } from './render.js';
import { diffCommits } from './compare.js';

const ORIGIN_LABEL = { import: '导入', replay: '重放', manual: '手动' };

export function renderStaging(state) {
  const list = document.getElementById('stagingList');
  const badge = document.getElementById('stagingBadge');
  const report = document.getElementById('importReport');
  const commitBtn = document.getElementById('commitBtn');
  const commitBase = document.getElementById('commitBase');
  list.replaceChildren();

  const pending = state.staging.filter((r) => !r.committed).length;
  if (state.staging.length === 0) {
    list.appendChild(el('li', { class: 'stg-item', text: '暂无暂存数据。可导入旧版预览 JSON，或在下方显式提交。' }));
  }
  for (const rec of state.staging) {
    const head = el('div', { class: 'stg-head' }, [
      el('span', { class: 'tag', text: ORIGIN_LABEL[rec.origin] || rec.origin }),
      rec.committed
        ? el('span', { class: 'badge badge-committed', text: `已提交 v${rec.committedVersion ?? '?'}` })
        : el('span', { class: 'badge badge-staging', text: '本地暂存 · 未提交' }),
    ]);
    const source = el('div', { class: 'stg-source', text: rec.source });
    const metaParts = [
      el('span', { class: 'stg-meta', text: rec.id.slice(0, 22) }),
      el('span', { class: 'stg-meta', text: `重放 ${rec.replayCount} 次` }),
    ];
    if (rec.claimedCommitVersion) {
      metaParts.push(el('span', {
        class: 'stg-meta',
        title: '旧数据自带的提交声明不会被采信',
        text: `旧声明 v${rec.claimedCommitVersion} 已降级为暂存`,
      }));
    }
    const meta = el('div', { class: 'stg-head', style: 'margin-bottom:0' }, metaParts);
    list.appendChild(el('li', { class: 'stg-item' }, [head, source, meta]));
  }

  if (badge) {
    if (state.staging.length === 0) {
      badge.textContent = '本地暂存 · 空';
      badge.className = 'badge badge-staging';
    } else if (pending > 0) {
      badge.textContent = `本地暂存 · ${pending} 条未提交`;
      badge.className = 'badge badge-staging';
    } else {
      badge.textContent = `已提交 · 数据 v${state.dataVersion}`;
      badge.className = 'badge badge-committed';
    }
  }

  if (report && state.report) {
    report.hidden = false;
    report.className = `import-report ${state.report.ok ? 'ok' : 'error'}`;
    const lines = [];
    if (typeof state.report.imported === 'number') {
      lines.push(`导入 ${state.report.imported} 条，跳过 ${state.report.skipped ?? 0} 条，来源格式：${state.report.format ?? '未知'}。`);
    } else if (state.report.committed !== undefined) {
      lines.push(`已提交 ${state.report.committed} 条记录，数据服务版本 v${state.report.dataVersion}。`);
    } else if (state.report.replayed !== undefined) {
      lines.push(`重放 ${state.report.replayed} 条，稳定 ${state.report.stable} 条，不一致 ${state.report.unstable} 条（比例 ${state.report.ratio}×）。`);
    } else if (state.report.checked !== undefined) {
      lines.push(`稳定性自检：${state.report.ok ? '全部通过' : '存在不一致'}，共比对 ${state.report.checked} 次生成。`);
    }
    if (Array.isArray(state.report.warnings)) {
      for (const w of state.report.warnings) lines.push(w);
    }
    report.replaceChildren();
    report.appendChild(el('div', { text: lines[0] || '操作完成' }));
    if (lines.length > 1) {
      const ul = el('ul');
      for (const line of lines.slice(1)) ul.appendChild(el('li', { text: line }));
      report.appendChild(ul);
    }
  } else if (report) {
    report.hidden = true;
    report.replaceChildren();
  }

  if (commitBtn) commitBtn.disabled = state.staging.length === 0;
  if (commitBase) commitBase.textContent = `基准数据版本：v${state.dataVersion}（冲突时需刷新后重试）`;
}

export function renderVersionChrome(state, online) {
  const badge = document.getElementById('versionBadge');
  const svcVersion = document.getElementById('svcVersion');
  const meta = document.getElementById('versionMeta');
  if (badge) badge.classList.toggle('online', online);
  if (badge) badge.classList.toggle('offline', !online);
  if (svcVersion) {
    svcVersion.textContent = state.serverVersion
      ? `pseudoloc-preview v${state.serverVersion} · 数据 v${state.dataVersion}`
      : online ? '数据服务已连接' : '数据服务不可用 · 内置种子';
  }
  if (meta) {
    const rows = [
      ['服务', 'pseudoloc-preview'],
      ['响应版本', state.serverVersion ? `v${state.serverVersion} (api ${state.apiVersion ?? 'v1'})` : '未知'],
      ['浏览器引擎', state.engineVersion ?? 'pseudo-engine-js/1.0.0'],
      ['数据版本', `v${state.dataVersion}`],
      ['提交历史', `${state.commits.length} 个版本`],
    ];
    meta.replaceChildren();
    for (const [k, v] of rows) {
      meta.appendChild(el('dt', { text: k }));
      meta.appendChild(el('dd', { text: v }));
    }
  }
  const parity = document.getElementById('parityResult');
  if (parity && state.parity) {
    parity.textContent = state.parity.inSync
      ? `✓ 客户端与 Go 服务端 ${state.parity.matched}/${state.parity.total} 条完全一致`
      : `✗ ${state.parity.matched}/${state.parity.total} 条一致，${state.parity.mismatches.length} 条不一致`;
    parity.className = `parity-result ${state.parity.inSync ? 'ok' : 'bad'}`;
  }
}

export function fillCompareSelects(state) {
  const a = document.getElementById('compareA');
  const b = document.getElementById('compareB');
  if (!a || !b) return;
  const versions = state.commits.map((c) => c.version);
  const currentA = state.ui.compareA || String(versions[versions.length - 2] ?? versions[0] ?? '');
  const currentB = state.ui.compareB || String(versions[versions.length - 1] ?? versions[0] ?? '');
  for (const [select, current] of [[a, currentA], [b, currentB]]) {
    select.replaceChildren();
    for (const v of versions) {
      select.appendChild(el('option', { value: String(v), text: `v${v}` }));
    }
    if (versions.includes(Number(current))) select.value = current;
  }
}

export function renderCommitList(state, onView) {
  const list = document.getElementById('commitList');
  if (!list) return;
  list.replaceChildren();
  if (state.commits.length === 0) {
    list.appendChild(el('li', { class: 'commit-item', text: '尚无最终提交；导入的数据始终停留在本地暂存。' }));
    return;
  }
  for (const c of state.commits) {
    const btn = el('button', { type: 'button', text: `v${c.version}`, 'data-commit-view': c.version });
    btn.addEventListener('click', () => onView?.(c.version));
    const time = c.committedAt ? new Date(c.committedAt).toLocaleString('zh-CN', { hour12: false }) : '';
    list.appendChild(el('li', { class: 'commit-item' }, [
      btn,
      document.createTextNode(` ${c.recordCount} 条 · ${Number(c.ratio || 1).toFixed(2)}× · ${c.note || '无备注'} · ${time}`),
    ]));
  }
}

export function renderCompareDiff(diff) {
  const box = document.getElementById('compareDiff');
  if (!box) return;
  box.hidden = false;
  box.replaceChildren();
  box.appendChild(el('div', {
    text: `v${diff.fromVersion} → v${diff.toVersion}：新增 ${diff.summary.added}，删除 ${diff.summary.removed}，修改 ${diff.summary.changed}，不变 ${diff.summary.unchanged}`,
    style: 'font-weight:700;margin-bottom:6px',
  }));
  for (const item of diff.added) box.appendChild(el('div', { class: 'diff-line diff-add', text: `＋ 新增 ${item.key}: ${item.source}` }));
  for (const item of diff.removed) box.appendChild(el('div', { class: 'diff-line diff-remove', text: `－ 删除 ${item.key}: ${item.source}` }));
  for (const item of diff.changed) box.appendChild(el('div', { class: 'diff-line diff-change', text: `≠ 修改 ${item.key}: ${item.from} → ${item.to}` }));
  if (diff.added.length + diff.removed.length + diff.changed.length === 0) {
    box.appendChild(el('div', { text: '两个版本的记录内容完全一致。' }));
  }
}

export function clearCompareDiff() {
  const box = document.getElementById('compareDiff');
  if (box) { box.hidden = true; box.replaceChildren(); }
}

export { diffCommits };

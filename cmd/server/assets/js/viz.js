// DOM renderers for the path graph, history browser, branch ledger and
// reconciliation panel. All dynamic text goes through textContent.

import { EVENT_META, branchLabel } from './version.js';
import { summarizeLedger } from './path-model.js';

export function h(tag, attrs = {}, children = []) {
  const node = document.createElement(tag);
  for (const [key, value] of Object.entries(attrs)) {
    if (value === null || value === undefined || value === false) continue;
    if (key === 'class') node.className = value;
    else if (key === 'text') node.textContent = value;
    else if (key === 'html') node.innerHTML = value;
    else if (key.startsWith('data-')) node.setAttribute(key, String(value));
    else if (key === 'aria') {
      for (const [ak, av] of Object.entries(value)) node.setAttribute(`aria-${ak}`, String(av));
    } else {
      node.setAttribute(key, String(value));
    }
  }
  for (const child of [].concat(children)) {
    if (child === null || child === undefined || child === false) continue;
    node.appendChild(typeof child === 'string' ? document.createTextNode(child) : child);
  }
  return node;
}

export function renderGraph(container, tree, { flashRecordSeq = null } = {}) {
  container.replaceChildren();
  if (!tree.length || tree.every((row) => row.kind === 'page' && !row.layers)) {
    // tree always contains the root page row; show empty state only when no layer rows.
  }
  const layerRows = tree.filter((row) => row.kind === 'layer');
  if (layerRows.length === 0) {
    container.appendChild(h('div', { class: 'graph-empty', 'data-graph-empty': 'true',
      text: '尚未打开弹层。点击页面中的项目按钮，这里会画出 页面 → 弹层 的返回路径。' }));
    return;
  }
  tree.forEach((row, index) => {
    if (row.kind === 'page') {
      container.appendChild(h('div', {
        class: 'graph-node', 'data-node-kind': 'page', style: `--depth:0`,
      }, [
        h('div', { class: 'graph-node-head' }, [
          h('span', { class: 'graph-node-title', text: row.title }),
          h('span', { class: 'graph-badge kind-open', text: '起点' }),
        ]),
        h('div', { class: 'graph-node-sub', text: row.subtitle }),
      ]));
      return;
    }
    const depth = row.depth ?? 1;
    const edge = h('div', {
      class: `graph-edge${row.recordSeq === flashRecordSeq ? ' flash' : ''}`,
      'data-graph-edge': row.id,
      style: `--depth:${depth - 1}`,
    }, [
      h('span', { class: `graph-badge kind-${row.eventKind || 'open'}`, text: EVENT_META[row.eventKind]?.label ?? '打开' }),
      h('span', { class: 'graph-edge-label', text: `来源 → ${row.title} 的返回点：${row.openerLabel}` }),
    ]);
    container.appendChild(edge);

    const validityBadge = row.validity === 'invalid'
      ? h('span', { class: 'graph-badge status-invalid', 'data-validity-badge': 'invalid', text: '返回点已失效' })
      : row.validity === 'ancestor'
        ? h('span', { class: 'graph-badge status-ancestor', 'data-validity-badge': 'ancestor', text: `最近祖先：${row.ancestorLabel || '?'}` })
        : h('span', { class: 'graph-badge', style: 'background:#dcfce7;color:#047857', text: '返回点有效' });
    const node = h('div', {
      class: 'graph-node',
      'data-node-kind': 'layer',
      'data-layer-node': row.id,
      'data-validity': row.validity || 'valid',
      style: `--depth:${depth}`,
    }, [
      h('div', { class: 'graph-node-head' }, [
        h('span', { class: 'graph-node-title', text: row.title }),
        validityBadge,
      ]),
      h('div', { class: 'graph-node-sub', text: `${row.subtitle || ''} · 返回目标：${row.openerLabel}` }),
    ]);
    container.appendChild(node);
    if (index === tree.length - 1) { /* last row */ }
  });
}

export function renderHistoryList(listEl, state) {
  const { records, cursor } = state;
  const prevActive = listEl.getAttribute('aria-activedescendant');
  listEl.replaceChildren();
  if (records.length === 0) {
    listEl.appendChild(h('div', { class: 'ledger-empty', text: '暂无历史记录' }));
    listEl.removeAttribute('aria-activedescendant');
    return;
  }
  records.forEach((rec, index) => {
    const selected = index === cursor;
    const item = h('div', {
      class: 'history-item',
      role: 'option',
      id: `hist-item-${rec.seq}`,
      'data-record-id': rec.id,
      'data-seq': String(rec.seq),
      'data-cursor': selected ? 'true' : 'false',
      'data-validity': rec.validity === 'pending' ? 'valid' : rec.validity,
      'aria-selected': selected ? 'true' : 'false',
      tabindex: '-1',
    }, [
      h('span', { class: 'hist-seq', text: `#${rec.seq}` }),
      h('div', { class: 'hist-main' }, [
        h('div', { class: 'hist-title' }, [
          h('span', { class: `hist-tag kind-${rec.kind}`, text: rec.kindLabel }),
          document.createTextNode(`${rec.layerTitle}${rec.pageTitle ? ` · ${rec.pageTitle}` : ''}`),
        ]),
        h('div', { class: 'hist-sub', text: `来源：${rec.source?.label ?? '?'} → 返回：${rec.returnTarget?.label ?? '?'}` }),
      ]),
      validityChip(rec),
    ]);
    listEl.appendChild(item);
  });
  const current = cursor >= 0 ? `hist-item-${records[cursor].seq}` : null;
  if (current) listEl.setAttribute('aria-activedescendant', current);
  else listEl.removeAttribute('aria-activedescendant');
  // Keep the cursor item visible inside the scroll container without moving
  // focus: scrollIntoView on the option is allowed (it does not focus).
  if (current && prevActive !== current) {
    const active = document.getElementById(current);
    active?.scrollIntoView({ block: 'nearest' });
  }
}

function validityChip(rec) {
  const status = rec.validity;
  if (status === 'invalid') {
    return h('span', { class: 'hist-validity invalid', 'data-hist-validity': 'invalid', text: '失效' });
  }
  if (status === 'ancestor') {
    return h('span', { class: 'hist-validity ancestor', 'data-hist-validity': 'ancestor',
      text: `祖先·${rec.resolution?.ancestorLabel || ''}` });
  }
  return h('span', { class: 'hist-validity valid', 'data-hist-validity': 'valid', text: '有效' });
}

// Move the cursor without rebuilding items (so arrow browsing never disturbs
// focus or scroll position beyond the nearest-item visibility adjustment).
export function updateHistoryCursor(listEl, state) {
  const { records, cursor } = state;
  listEl.querySelectorAll('.history-item').forEach((item) => {
    const seq = Number(item.dataset.seq);
    const index = records.findIndex((r) => r.seq === seq);
    const selected = index === cursor;
    item.dataset.cursor = selected ? 'true' : 'false';
    item.setAttribute('aria-selected', selected ? 'true' : 'false');
  });
  if (cursor >= 0 && records[cursor]) {
    const id = `hist-item-${records[cursor].seq}`;
    listEl.setAttribute('aria-activedescendant', id);
    document.getElementById(id)?.scrollIntoView({ block: 'nearest' });
  } else {
    listEl.removeAttribute('aria-activedescendant');
  }
}

export function renderHistoryDetail(detailEl, rec) {
  detailEl.replaceChildren();
  if (!rec) {
    detailEl.appendChild(h('p', { class: 'muted', text: '尚无记录。打开任意弹窗后，这里会显示每次事件的实际焦点来源与返回目标。' }));
    return;
  }
  const dl = h('dl', {});
  const row = (term, ...nodes) => {
    dl.appendChild(h('dt', { text: term }));
    dl.appendChild(h('dd', {}, nodes));
  };
  row('事件', h('span', { class: `hist-tag kind-${rec.kind}`, text: `${rec.kindLabel} #${rec.seq}` }),
    document.createTextNode(` · 批次 ${rec.batchId ?? '—'} · 世代 ${rec.epoch}`));
  row('弹层/页面', document.createTextNode(`${rec.layerTitle}${rec.pageTitle ? ` / ${rec.pageTitle}` : ''}`));
  row('实际焦点来源',
    h('span', { class: 'detail-chip src', 'data-detail-source': 'true',
      text: `${rec.source?.tag?.toUpperCase() || '?'} · ${rec.source?.label ?? '未知'}` }),
    h('br'),
    h('span', { class: 'detail-chip', text: rec.source?.selector || '无稳定选择器' }),
    rec.source?.key ? h('span', { class: 'detail-chip', text: `key=${rec.source.key}` }) : null);
  row('焦点去向', rec.destination
    ? h('span', { class: 'detail-chip', text: rec.destination.label || rec.destination.selector || '—' })
    : document.createTextNode('—'));
  row('返回目标',
    h('span', { class: `detail-chip ${rec.validity === 'valid' ? 'tgt' : ''}`, 'data-detail-target': 'true',
      text: `${rec.returnTarget?.tag?.toUpperCase?.() || ''} · ${rec.returnTarget?.label ?? '—'}` }),
    h('br'),
    h('span', { class: 'detail-chip', text: rec.returnTarget?.selector || '无稳定选择器' }));
  const validityText = rec.validity === 'valid'
    ? '返回点仍存在，关闭后直接恢复焦点。'
    : rec.validity === 'ancestor'
      ? `原返回点已随内容变化移除；高亮并指向最近合法祖先「${rec.resolution?.ancestorLabel ?? '?'}」（距离 ${rec.resolution?.distance ?? '?'} 层），不跳页面顶部。`
      : rec.validity === 'invalid'
        ? '返回点与所有祖先均失效。'
        : '等待解析…';
  row('有效性判定', document.createTextNode(validityText));
  detailEl.appendChild(dl);
}

export function renderLedger(els, snapshot) {
  const { succeeded, failed, pending, total } = summarizeLedger(snapshot);
  els.batchId.textContent = snapshot ? snapshot.id : '无批次';
  els.countOk.textContent = String(succeeded.length);
  els.countFail.textContent = String(failed.length);
  els.countPending.textContent = String(pending.length);
  renderBranchList(els.succeeded, succeeded, 'ok');
  renderBranchList(els.failed, failed, 'fail');
  renderBranchList(els.pending, pending, 'pending');
  els.retry.disabled = failed.length === 0;
  els.retry.dataset.failedCount = String(failed.length);
  if (total === 0) {
    els.batchId.textContent = '无批次';
  }
}

function renderBranchList(ul, branches, tone) {
  ul.replaceChildren();
  if (branches.length === 0) {
    ul.appendChild(h('li', { class: 'ledger-empty', text: tone === 'fail' ? '没有失败分支' : tone === 'ok' ? '尚无成功项' : '无待处理分支' }));
    return;
  }
  for (const branch of branches) {
    const li = h('li', {
      class: 'ledger-item',
      'data-branch-id': branch.id,
      'data-branch-status': branch.status,
    }, [
      h('span', { class: 'li-dot', 'aria-hidden': 'true' }),
      h('span', { class: 'li-label', text: branch.label || branchLabel(branch.id) }),
      branch.responseVersion ? h('span', { class: 'li-ver', title: '响应版本', text: branch.responseVersion }) : null,
    ]);
    if (branch.status === 'failed' && branch.error?.message) {
      li.appendChild(h('span', { class: 'li-err', text: `${branch.error.code || 'error'}：${branch.error.message}` }));
    }
    if (branch.attempts > 1) {
      li.appendChild(h('span', { class: 'li-ver', text: `尝试 ${branch.attempts}` }));
    }
    ul.appendChild(li);
  }
}

export function renderReconcile(statusEl, detailEl, result, { serverVersion = null, state = 'idle' } = {}) {
  detailEl.replaceChildren();
  if (state === 'checking') {
    statusEl.className = 'reconcile-status checking';
    statusEl.textContent = '正在与 Go 服务端台账对账…';
    return;
  }
  if (state === 'error') {
    statusEl.className = 'reconcile-status mismatch';
    statusEl.textContent = '对账失败：Go mock API 不可达（当前使用本地模拟执行器）';
    detailEl.appendChild(h('span', { class: 'reconcile-diff', text: '启动方式：go run ./cmd/server 后访问 http://127.0.0.1:19058/' }));
    return;
  }
  if (!result) {
    statusEl.className = 'reconcile-status';
    statusEl.textContent = '尚未对账';
    return;
  }
  if (result.match) {
    statusEl.className = 'reconcile-status match';
    statusEl.textContent = `对账一致：${result.checkedBranches ?? 0} 个分支的状态与响应版本均与 Go 服务端相同${serverVersion ? `（${serverVersion}）` : ''}`;
  } else {
    statusEl.className = 'reconcile-status mismatch';
    statusEl.textContent = `对账发现 ${result.differences.length} 处差异`;
    for (const diff of result.differences) {
      detailEl.appendChild(h('span', {
        class: 'reconcile-diff',
        text: `${diff.branchId || 'batch'} · ${diff.field}: client=${JSON.stringify(diff.client)} server=${JSON.stringify(diff.server)}`,
      }));
    }
  }
}

export function renderServerStatus(el, textEl, state, text) {
  el.dataset.state = state;
  textEl.textContent = text;
}

export function renderVersionBadge(el, info, extra = '') {
  el.textContent = `${info.animator || info.service} v${info.animatorVersion || info.serviceVersion} · ${info.responseVersion}${extra ? ` · ${extra}` : ''}`;
  el.title = `service=${info.service}\nserviceVersion=${info.serviceVersion}\napi=${info.apiVersion}\nresponse=${info.responseVersion}${extra ? `\nmode=${extra}` : ''}`;
}

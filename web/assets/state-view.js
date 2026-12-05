/* state-view.js — 四个页面状态的统一渲染器。
 * 每种分支都渲染：图标、状态标题、差异化原因、错误摘要（失败分支）、
 * 分支专属的下一步动作列表，以及数据缓存保留说明。
 * 所有动态文本经 escapeHtml，避免本地样例/用户输入注入 HTML。
 */
(function () {
  'use strict';

  function escapeHtml(value) {
    return String(value == null ? '' : value)
      .replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;').replace(/'/g, '&#39;');
  }

  // 内联 SVG 图标（currentColor 描边），不依赖系统 emoji 字体。
  const ICON_PATHS = {
    empty: '<path d="M22 12h-6l-2 3h-4l-2-3H2"/><path d="M5.45 5.11 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.45-6.89A2 2 0 0 0 16.76 4H7.24a2 2 0 0 0-1.79 1.11z"/>',
    alert: '<path d="M10.29 3.86 1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/><line x1="12" y1="9" x2="12" y2="13"/><line x1="12" y1="17" x2="12.01" y2="17"/>',
    search: '<circle cx="11" cy="11" r="8"/><line x1="21" y1="21" x2="16.65" y2="16.65"/>',
    lock: '<rect x="3" y="11" width="18" height="11" rx="2" ry="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/>',
    compass: '<circle cx="12" cy="12" r="10"/><polygon points="16.24 7.76 14.12 14.12 7.76 16.24 9.88 9.88 16.24 7.76"/>',
    sliders: '<line x1="4" y1="21" x2="4" y2="14"/><line x1="4" y1="10" x2="4" y2="3"/><line x1="12" y1="21" x2="12" y2="12"/><line x1="12" y1="8" x2="12" y2="3"/><line x1="20" y1="21" x2="20" y2="16"/><line x1="20" y1="12" x2="20" y2="3"/><line x1="1" y1="14" x2="7" y2="14"/><line x1="9" y1="8" x2="15" y2="8"/><line x1="17" y1="16" x2="23" y2="16"/>',
    folder: '<path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/>',
    doc: '<path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/><line x1="16" y1="13" x2="8" y2="13"/><line x1="16" y1="17" x2="8" y2="17"/>',
    ticket: '<path d="M3 8a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2v2a2 2 0 0 0 0 4v2a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-2a2 2 0 0 0 0-4z"/><line x1="13" y1="6" x2="13" y2="18" stroke-dasharray="2 2"/>'
  };

  const BRANCH_ICON = {
    'empty-data': 'empty',
    'load-error': 'alert',
    'search-no-results': 'search',
    'forbidden': 'lock'
  };

  function icon(name, size) {
    const body = ICON_PATHS[name] || ICON_PATHS.empty;
    const px = size || 24;
    return '<svg class="svg-icon" width="' + px + '" height="' + px + '" viewBox="0 0 24 24" fill="none" ' +
      'stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" ' +
      'aria-hidden="true" focusable="false">' + body + '</svg>';
  }

  const BRANCH_META = {
    'empty-data': { icon: '📭', cls: 'state-empty', tag: 'branch=empty-data' },
    'load-error': { icon: '⚠️', cls: 'state-error', tag: 'branch=load-error' },
    'search-no-results': { icon: '🔍', cls: 'state-no-results', tag: 'branch=search-no-results' },
    'forbidden': { icon: '🔒', cls: 'state-forbidden', tag: 'branch=forbidden' }
  };

  function setBusy(region, busy) {
    region.setAttribute('aria-busy', busy ? 'true' : 'false');
  }

  function renderLoading(region, options) {
    options = options || {};
    setBusy(region, true);
    const label = escapeHtml(options.label || '正在加载工作区数据…');
    const skeletons = [0, 1, 2].map(function (_, i) {
      return '<div class="skeleton-card" aria-hidden="true">' +
        '<div class="sk-line w' + [60, 40, 80][i] + '"></div>' +
        '<div class="sk-line w80"></div>' +
        '<div class="sk-line w30"></div></div>';
    }).join('');
    region.innerHTML =
      '<div class="loading-panel" data-view="loading">' +
        '<div class="loading-head"><span class="spinner" aria-hidden="true"></span>' +
        '<span role="status">' + label + '</span></div>' +
        skeletons +
        '<span class="sr-only" role="status">加载中，当前筛选与输入保持不变</span>' +
      '</div>';
  }

  function statusBadgeClass(item) {
    return 'badge badge-status-' + String(item.status || '').replace(/[^a-zA-Z0-9_-]/g, '');
  }

  function initials(name) {
    return String(name || '?').slice(0, 1);
  }

  function renderList(region, payload) {
    setBusy(region, false);
    const items = payload.items || [];
    const cards = items.map(function (item, index) {
      const tags = (item.tags || []).map(function (tag) {
        return '<span class="tag">#' + escapeHtml(tag) + '</span>';
      }).join('');
      return '<li class="item-card" style="animation-delay:' + Math.min(index * 40, 320) + 'ms" data-item-id="' + escapeHtml(item.id) + '">' +
        '<div class="item-top">' +
          '<span class="item-title">' + escapeHtml(item.title) + '</span>' +
          '<span class="item-id">' + escapeHtml(item.id) + '</span>' +
          '<span class="' + statusBadgeClass(item) + '">' + escapeHtml(item.statusLabel || item.status || '') + '</span>' +
        '</div>' +
        (item.summary ? '<p class="item-summary">' + escapeHtml(item.summary) + '</p>' : '') +
        '<div class="item-foot">' +
          '<span class="item-owner"><span class="avatar" aria-hidden="true">' + escapeHtml(initials(item.owner)) + '</span>' +
          escapeHtml(item.owner || '未指派') + '</span>' +
          '<span>更新于 ' + escapeHtml(item.updatedAt || '—') + '</span>' +
          (tags ? '<span style="display:inline-flex;gap:6px;flex-wrap:wrap">' + tags + '</span>' : '') +
        '</div>' +
      '</li>';
    }).join('');
    region.innerHTML =
      '<div class="list-view" data-view="list">' +
        '<ul class="item-list" aria-label="' + escapeHtml((payload.workspace && payload.workspace.name) || '工作区') + '记录列表">' +
          cards +
        '</ul>' +
      '</div>';
  }

  /* renderState 渲染四类（外加任意错误分支）统一状态面板。
   * model: {
   *   branch, title, reason, code, message, summaryRows,
   *   nextSteps: [{action,label,hint}], injected, query,
   *   lastGoodCount, guideMount: true/false
   * }
   * 主行动按钮带 id="statePrimaryAction"，便于焦点与自动化定位。 */
  function renderState(region, model) {
    setBusy(region, false);
    const meta = BRANCH_META[model.branch] || { icon: '📄', cls: 'state-empty', tag: 'branch=' + model.branch };
    const steps = (model.nextSteps || []).map(function (step, index) {
      const primary = index === 0;
      const btnId = primary ? ' id="statePrimaryAction"' : '';
      const btnClass = 'btn ' + (primary ? 'btn-primary' : 'btn-secondary');
      return '<li class="next-action-item">' +
        '<button type="button" class="' + btnClass + '"' + btnId +
        ' data-action="' + escapeHtml(step.action) + '" data-action-index="' + index + '">' +
        escapeHtml(step.label || step.action) + '</button>' +
        '<span class="action-hint">' + escapeHtml(step.hint || '') + '</span>' +
      '</li>';
    }).join('');

    const showErrorSummary = model.code && (model.branch === 'load-error' || model.branch === 'forbidden');
    const summaryRows = model.summaryRows || [];
    const rowsHtml = summaryRows.map(function (row) {
      return '<dt>' + escapeHtml(row[0]) + '</dt><dd>' + escapeHtml(row[1]) + '</dd>';
    }).join('');

    const queryText = model.query && (model.query.q || (model.query.status && model.query.status !== 'all'))
      ? '当前查询：关键词「' + escapeHtml(model.query.q || '') + '」· 筛选「' + escapeHtml(model.query.status || 'all') + '」（已保留）'
      : '当前没有关键词或筛选条件（重试仍会保留输入）';

    const cacheLine = model.lastGoodCount > 0
      ? '已保留上次成功加载的 ' + model.lastGoodCount + ' 条页面数据；切换模拟状态不会覆盖它。'
      : '本次会话还没有成功加载过数据；恢复正常场景后将自动拉取。';

    region.innerHTML =
      '<div class="state-panel ' + meta.cls + '" data-view="state" data-branch="' + escapeHtml(model.branch) + '" role="region" aria-labelledby="stateHeading" id="statePanelRoot">' +
        '<div class="state-icon" aria-hidden="true">' + icon(BRANCH_ICON[model.branch] || 'empty', 38) + '</div>' +
        '<h2 class="state-title" id="stateHeading" tabindex="-1">' + escapeHtml(model.title || '当前状态') + '</h2>' +
        '<p class="state-reason">' + escapeHtml(model.reason || '') + '</p>' +
        '<span class="state-branch-tag">' + escapeHtml(meta.tag) + (model.injected ? ' · 模拟器注入' : ' · 真实查询结果') + '</span>' +
        (showErrorSummary ?
          '<div class="error-summary" data-testid="error-summary" aria-label="错误摘要">' +
            '<h3>错误摘要</h3>' +
            '<dl>' + rowsHtml + '</dl>' +
          '</div>' : '') +
        (steps ? '<ul class="next-actions" aria-label="建议的下一步操作">' + steps + '</ul>' : '') +
        '<div class="action-feedback" data-action-feedback role="status" hidden></div>' +
        (model.guideMount ? '<div id="guideMount" class="guide-mount" data-testid="guide-mount"></div>' : '') +
        '<p class="state-footnote">' + escapeHtml(queryText) + '<br>' + escapeHtml(cacheLine) + '</p>' +
      '</div>';
    return document.getElementById('statePanelRoot');
  }

  function showActionFeedback(region, text) {
    const box = region.querySelector('[data-action-feedback]');
    if (!box) return;
    box.textContent = text;
    box.hidden = false;
  }

  window.StateView = {
    escapeHtml: escapeHtml,
    icon: icon,
    renderLoading: renderLoading,
    renderList: renderList,
    renderState: renderState,
    showActionFeedback: showActionFeedback,
    BRANCH_META: BRANCH_META
  };
})();

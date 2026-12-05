/* app.js — 多工作区统一状态中心主控制器。
 * 职责：工作区标签、筛选/搜索、查询编排（重试保留查询快照）、
 * 统一状态渲染、模拟器面板联动、新建对话框、焦点与通告集成。
 */
(function () {
  'use strict';

  const announcer = new window.LocalA11y.Announcer(
    document.getElementById('srAnnouncer'), document.getElementById('srAlert'));
  const focusKeeper = new window.LocalA11y.FocusKeeper();

  const els = {
    tabs: document.getElementById('workspaceTabs'),
    panel: document.getElementById('workspacePanel'),
    form: document.getElementById('queryForm'),
    search: document.getElementById('searchInput'),
    filter: document.getElementById('statusFilter'),
    searchBtn: document.getElementById('searchBtn'),
    refreshBtn: document.getElementById('refreshBtn'),
    region: document.getElementById('stateRegion'),
    resultCount: document.getElementById('resultCount'),
    cacheInfo: document.getElementById('cacheInfo'),
    serviceStatus: document.getElementById('serviceStatus'),
    simPanel: document.getElementById('simulatorPanel'),
    simPerWs: document.getElementById('simPerWs'),
    simReset: document.getElementById('simReset'),
    simRevision: document.getElementById('simRevision'),
    guideModeSelect: document.getElementById('guideModeSelect'),
    dialog: document.getElementById('createDialog'),
    dialogTitle: document.getElementById('createDialogTitle'),
    createForm: document.getElementById('createForm'),
    createTitle: document.getElementById('createTitle'),
    createOwner: document.getElementById('createOwner'),
    createSummary: document.getElementById('createSummary'),
    createStatus: document.getElementById('createStatus'),
    createFormError: document.getElementById('createFormError'),
    createSubmit: document.getElementById('createSubmit')
  };

  const ICONS = { projects: '📁', docs: '📄', tickets: '🎫' };

  const app = {
    workspaces: [],
    wsMap: {},
    currentId: 'projects',
    ws: {},
    currentModel: null,
    rootFocusDirty: false,
    guideController: null,
    dialogOpener: null,
    simSnapshot: null,
    ready: false
  };

  function wsState(id) {
    if (!app.ws[id]) {
      app.ws[id] = { q: '', status: 'all', lastGood: null, lastGoodAt: null, seq: 0 };
    }
    return app.ws[id];
  }

  async function fetchJSON(path, options) {
    const res = await fetch(path, options || {});
    let body = null;
    try { body = await res.json(); } catch (e) { body = null; }
    return { status: res.status, ok: res.ok, body: body };
  }

  function postJSON(path, payload) {
    return fetchJSON(path, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload || {})
    });
  }

  function setServiceStatus(ok, text) {
    els.serviceStatus.dataset.state = ok ? 'ok' : 'down';
    els.serviceStatus.textContent = text || (ok ? '本地服务已连接 · ' + location.host : '本地服务不可达');
  }

  async function loadWorkspaces() {
    const res = await fetchJSON('/api/workspaces');
    if (!res.ok || !res.body) throw new Error('workspaces load failed');
    app.workspaces = res.body.workspaces || [];
    app.workspaces.forEach(function (ws) { app.wsMap[ws.id] = ws; });
    els.tabs.innerHTML = app.workspaces.map(function (ws) {
      const selected = ws.id === app.currentId;
      return '<button type="button" role="tab" id="tab-' + ws.id + '" class="ws-tab" data-ws="' + ws.id + '"' +
        ' aria-controls="workspacePanel" aria-selected="' + selected + '" tabindex="' + (selected ? 0 : -1) + '">' +
        '<span class="tab-icon" aria-hidden="true">' + (ICONS[ws.id] || '🗂') + '</span>' +
        '<span>' + window.StateView.escapeHtml(ws.name) + '</span>' +
        '<span class="tab-count" data-tab-count="' + ws.id + '">' + ws.itemCount + '</span>' +
      '</button>';
    }).join('');
    const tabIcons = { projects: 'folder', docs: 'doc', tickets: 'ticket' };
    Array.from(els.tabs.querySelectorAll('.tab-icon')).forEach(function (span) {
      const tab = span.closest('[data-ws]');
      span.innerHTML = window.StateView.icon(tabIcons[tab && tab.dataset.ws] || 'folder', 16);
    });
  }

  function renderSimPerWorkspace() {
    const scenarioButtons = function (scope, prefix) {
      const opts = [
        ['normal', '正常'], ['empty', '空数据'], ['error', '失败'],
        ['no-results', '无结果'], ['forbidden', '无权限']
      ];
      return '<div class="segmented" role="group" aria-label="' + prefix + '场景切换">' +
        opts.map(function (o) {
          return '<button type="button" class="seg-btn" data-scope="' + scope + '" data-scenario="' + o[0] +
            '" aria-pressed="false">' + o[1] + '</button>';
        }).join('') + '</div>';
    };
    els.simPerWs.innerHTML = app.workspaces.map(function (ws) {
      return '<div class="sim-per-row" data-sim-ws="' + ws.id + '">' +
        '<span class="sim-per-name">' + window.StateView.escapeHtml(ws.shortName || ws.name) + '</span>' +
        scenarioButtons(ws.id, ws.name) +
      '</div>';
    }).join('');
  }

  function populateFilterOptions(ws) {
    els.filter.innerHTML = (ws.statusOptions || []).map(function (opt) {
      return '<option value="' + window.StateView.escapeHtml(opt.value) + '">' +
        window.StateView.escapeHtml(opt.label) + '</option>';
    }).join('');
    els.createStatus.innerHTML = (ws.statusOptions || []).filter(function (o) { return o.value !== 'all'; })
      .map(function (opt) {
        return '<option value="' + window.StateView.escapeHtml(opt.value) + '">' +
        window.StateView.escapeHtml(opt.label) + '</option>';
      }).join('');
    els.search.placeholder = ws.searchPlaceholder || '搜索…';
    els.panel.setAttribute('aria-labelledby', 'tab-' + ws.id);
  }

  function switchWorkspace(id, options) {
    options = options || {};
    if (!app.wsMap[id]) id = app.workspaces[0] && app.workspaces[0].id;
    app.currentId = id;
    const ws = app.wsMap[id];
    Array.from(els.tabs.querySelectorAll('[role="tab"]')).forEach(function (tab) {
      const selected = tab.dataset.ws === id;
      tab.setAttribute('aria-selected', String(selected));
      tab.tabIndex = selected ? 0 : -1;
    });
    populateFilterOptions(ws);
    const st = wsState(id);
    els.search.value = st.q;
    els.filter.value = st.status;
    if (!Array.from(els.filter.options).some(function (o) { return o.value === st.status; })) {
      st.status = 'all';
      els.filter.value = 'all';
    }
    updateCacheInfo(st);
    runQuery({ trigger: options.trigger || null });
  }

  function updateCacheInfo(st) {
    if (st.lastGood) {
      const t = st.lastGoodAt ? st.lastGoodAt.toLocaleTimeString('zh-CN', { hour12: false }) : '';
      els.cacheInfo.textContent = '缓存：上次成功 ' + st.lastGood.total + ' 条 · 数据版本 v' + st.lastGood.version + (t ? ' · ' + t : '');
      els.cacheInfo.title = '状态切换只改变响应分支，不会覆盖这份最近成功数据';
    } else {
      els.cacheInfo.textContent = '缓存：暂无成功加载的数据';
      els.cacheInfo.title = '';
    }
  }

  function fallbackNextSteps(branch) {
    const copy = {
      'load-error': [
        { action: 'retry', label: '重试加载', hint: '保留当前关键词与筛选条件' },
        { action: 'recover-service', label: '模拟恢复本地服务', hint: '模拟器切回正常场景后重新加载' },
        { action: 'open-simulator', label: '打开模拟器控制台', hint: '检查当前故障场景' }
      ],
      'forbidden': [
        { action: 'request-access', label: '申请访问权限', hint: '提交本地模拟授权申请' },
        { action: 'grant-admin', label: '模拟管理员授权后重试', hint: '切回正常场景并恢复焦点' },
        { action: 'switch-workspace', label: '切换到其他工作区', hint: '继续浏览有权限的空间' }
      ],
      'search-no-results': [
        { action: 'clear-filters', label: '清空搜索与筛选', hint: '清除条件并重新加载全部数据' },
        { action: 'focus-search', label: '修改搜索关键词', hint: '焦点回到搜索输入框' },
        { action: 'retry', label: '按当前条件重试', hint: '不改变输入重新查询' }
      ],
      'empty-data': [
        { action: 'create-item', label: '创建第一条记录', hint: '提交后立即出现数据' },
        { action: 'open-guide', label: '查看空状态行动引导', hint: 'Go 服务返回来源/版本/分支' },
        { action: 'import-sample', label: '导入本地示例数据', hint: '写入内置样例并恢复列表' }
      ]
    };
    return copy[branch] || copy['load-error'];
  }

  function resolveModel(res, q) {
    const body = res.body || {};
    if (!res.ok || body.ok === false) {
      const e = body.error || {};
      const branch = e.failureBranch || (res.status === 403 ? 'forbidden' : 'load-error');
      return {
        branch: branch,
        title: branch === 'forbidden' ? '没有访问权限' : '数据加载失败',
        reason: e.reason || e.message || '本地服务请求失败。',
        code: e.code || ('HTTP_' + res.status),
        summaryRows: [
          ['HTTP 状态', String(res.status)],
          ['错误代码', e.code || '—'],
          ['失败分支', branch]
        ],
        nextSteps: e.nextSteps && e.nextSteps.length ? e.nextSteps : fallbackNextSteps(branch),
        injected: Boolean(e.details && e.details.injected) || /模拟器/.test(e.message || ''),
        query: q
      };
    }
    if (body.notice && body.notice.branch && body.notice.branch !== 'none') {
      const n = body.notice;
      return {
        branch: n.branch,
        title: n.title || (n.branch === 'empty-data' ? '暂无数据' : '没有搜索结果'),
        reason: n.reason || '',
        code: n.code || n.branch,
        summaryRows: [['状态分支', n.branch], ['来源', body.source || 'local']],
        nextSteps: n.nextSteps && n.nextSteps.length ? n.nextSteps : fallbackNextSteps(n.branch),
        injected: Boolean(n.injected),
        query: q
      };
    }
    if (Array.isArray(body.items) && body.items.length === 0) {
      const branch = q.Active ? 'search-no-results' : 'empty-data';
      return {
        branch: branch, title: branch === 'empty-data' ? '暂无数据' : '没有搜索结果',
        reason: '当前查询没有返回记录。', code: branch.toUpperCase(),
        summaryRows: [['状态分支', branch]], nextSteps: fallbackNextSteps(branch),
        injected: false, query: q
      };
    }
    return { branch: 'none', body: body };
  }

  async function runQuery(options) {
    options = options || {};
    const id = app.currentId;
    const st = wsState(id);
    const q = { q: els.search.value.trim(), status: els.filter.value || 'all' };
    if (options.query) Object.assign(q, options.query);
    if (q.status === '') q.status = 'all';
    st.q = q.q;
    st.status = q.status;
    st.seq += 1;
    const seq = st.seq;
    if (options.trigger) focusKeeper.capture(options.trigger);

    window.StateView.renderLoading(els.region, {
      label: options.retry ? '正在保留当前筛选与输入，重新加载…' : '正在加载「' + (app.wsMap[id] && app.wsMap[id].name || id) + '」…'
    });
    els.region.setAttribute('aria-busy', 'true');

    let res;
    try {
      const url = '/api/workspaces/' + encodeURIComponent(id) + '/items?q=' +
        encodeURIComponent(q.q) + '&status=' + encodeURIComponent(q.status);
      res = await fetchJSON(url);
    } catch (err) {
      if (seq !== st.seq) return;
      const model = {
        branch: 'load-error', title: '数据加载失败',
        reason: '无法连接 Go 本地 HTTP 服务（' + (err && err.message ? err.message : 'network error') + '）。请确认服务仍在运行，然后重试。',
        code: 'NETWORK_ERROR',
        summaryRows: [['错误代码', 'NETWORK_ERROR'], ['失败分支', 'load-error']],
        nextSteps: fallbackNextSteps('load-error'), injected: false, query: q
      };
      renderStateModel(model, st, options);
      setServiceStatus(false);
      return;
    }
    if (seq !== st.seq) return;
    setServiceStatus(true);

    const model = resolveModel(res, q);
    app.currentModel = model;
    if (model.branch === 'none') {
      st.lastGood = model.body;
      st.lastGoodAt = new Date();
      updateCacheInfo(st);
      window.StateView.renderList(els.region, model.body);
      els.resultCount.textContent = '共 ' + model.body.total + ' 条记录' +
        (q.q ? ' · 关键词「' + q.q + '」' : '') + (q.status !== 'all' ? ' · 筛选 ' + q.status : '');
      const tabCount = els.tabs.querySelector('[data-tab-count="' + id + '"]');
      if (tabCount && model.body.workspace) tabCount.textContent = model.body.workspace.itemCount;
      if (app.rootFocusDirty) {
        focusKeeper.restore();
        app.rootFocusDirty = false;
      }
      announcer.announce('已加载 ' + model.body.total + ' 条记录。');
    } else {
      renderStateModel(model, st, options);
    }
  }

  function renderStateModel(model, st, options) {
    const viewModel = Object.assign({}, model, {
      lastGoodCount: st.lastGood ? st.lastGood.total : 0,
      guideMount: model.branch === 'empty-data'
    });
    window.StateView.renderState(els.region, viewModel);
    app.rootFocusDirty = true;
    app.guideController = null;

    const heading = document.getElementById('stateHeading');
    focusKeeper.focus(heading);

    if (model.branch === 'load-error' || model.branch === 'forbidden') {
      announcer.errorSummary({
        title: model.title, code: model.code, reason: model.reason,
        next: (model.nextSteps[0] && model.nextSteps[0].label) || '重试',
        preserved: true
      });
    } else {
      announcer.announce(model.title + '。' + model.reason, { assertive: false });
    }

    if (model.branch === 'empty-data') {
      const mount = document.getElementById('guideMount');
      if (mount) {
        app.guideController = window.GuidePanel.mount(mount, app.currentId, {
          announcer: announcer,
          onGuideAction: handleGuideAction
        });
      }
    }
    updateCacheInfo(st);
  }

  async function syncSimulator() {
    const res = await fetchJSON('/api/simulator');
    if (!res.ok || !res.body) return null;
    app.simSnapshot = res.body.simulator;
    const snap = app.simSnapshot;
    Array.from(els.simPanel.querySelectorAll('button[data-scenario]')).forEach(function (btn) {
      const scope = btn.dataset.scope;
      const sc = btn.dataset.scenario;
      let pressed = false;
      if (scope === 'all') {
        pressed = Object.keys(snap.scenarios).length > 0 &&
          Object.values(snap.scenarios).every(function (v) { return v === sc; });
      } else {
        pressed = snap.scenarios[scope] === sc;
      }
      btn.setAttribute('aria-pressed', String(pressed));
    });
    els.guideModeSelect.value = snap.guideMode || 'normal';
    els.simRevision.textContent = '模拟器版本 v' + snap.revision + ' · ' + (snap.lastChange || '初始化') +
      ' · ' + new Date(snap.updatedAt).toLocaleTimeString('zh-CN', { hour12: false });
    return snap;
  }

  async function setScenario(workspaceId, scenario, actor) {
    const res = await postJSON('/api/simulator/scenario', {
      workspace: workspaceId, scenario: scenario, actor: actor || 'app-action'
    });
    await syncSimulator();
    return res;
  }

  function init() {
    bindEvents();
    loadWorkspaces().then(function () {
      renderSimPerWorkspace();
      return syncSimulator();
    }).then(function () {
      switchWorkspace('projects', { initial: true });
      setServiceStatus(true);
      app.ready = true;
      window.__app = exposedHandle();
    }).catch(function (err) {
      setServiceStatus(false, '本地服务连接失败');
      window.__app = exposedHandle();
      console.error('init failed', err);
    });
  }

  function exposedHandle() {
    return {
      version: '1.0.0',
      ready: app.ready,
      get currentWs() { return app.currentId; },
      getLastGood: function (id) { return wsState(id || app.currentId).lastGood; },
      getRootFocus: function () { return focusKeeper.describeRoot(); },
      getActiveElement: function () { return document.activeElement ? (document.activeElement.id || document.activeElement.tagName) : null; },
      runQuery: function (opts) { return runQuery(opts || {}); },
      switchWorkspace: function (id) { return switchWorkspace(id); },
      setScenario: setScenario,
      syncSimulator: syncSimulator,
      announcer: announcer,
      focusKeeper: focusKeeper,
      app: app
    };
  }

  // ---------------- 事件绑定与动作处理 ----------------

  function bindEvents() {
    els.form.addEventListener('submit', function (event) {
      event.preventDefault();
      focusKeeper.capture(document.activeElement);
      runQuery({});
    });

    els.refreshBtn.addEventListener('click', function () {
      focusKeeper.capture(els.refreshBtn);
      runQuery({ trigger: els.refreshBtn });
    });

    els.filter.addEventListener('change', function () {
      focusKeeper.capture(els.filter);
      runQuery({ trigger: els.filter });
    });

    els.tabs.addEventListener('click', function (event) {
      const tab = event.target.closest('[role="tab"][data-ws]');
      if (!tab) return;
      switchWorkspace(tab.dataset.ws, { trigger: tab });
    });

    els.tabs.addEventListener('keydown', function (event) {
      const tabs = Array.from(els.tabs.querySelectorAll('[role="tab"]'));
      const current = document.activeElement;
      const index = tabs.indexOf(current);
      if (index < 0) return;
      let next = null;
      if (event.key === 'ArrowRight') next = tabs[(index + 1) % tabs.length];
      if (event.key === 'ArrowLeft') next = tabs[(index - 1 + tabs.length) % tabs.length];
      if (event.key === 'Home') next = tabs[0];
      if (event.key === 'End') next = tabs[tabs.length - 1];
      if (next) {
        event.preventDefault();
        focusKeeper.focus(next);
        switchWorkspace(next.dataset.ws, { trigger: next });
      }
    });

    els.region.addEventListener('click', function (event) {
      const btn = event.target.closest('button[data-action]');
      if (!btn || !els.region.contains(btn)) return;
      handleStateAction(btn.dataset.action, btn);
    });

    els.simPanel.addEventListener('click', function (event) {
      const btn = event.target.closest('button[data-scenario]');
      if (!btn) return;
      handleSimulatorScenario(btn);
    });

    els.guideModeSelect.addEventListener('change', function () {
      postJSON('/api/simulator/guide-mode', { mode: els.guideModeSelect.value, actor: 'guide-mode-select' })
        .then(syncSimulator)
        .then(function () {
          if (app.guideController) app.guideController.refresh();
        })
        .catch(function () { announcer.announce('引导样例分支切换失败：无法连接本地服务', { assertive: true }); });
    });

    els.simReset.addEventListener('click', function () {
      focusKeeper.capture(els.simReset);
      postJSON('/api/simulator/reset', { actor: 'reset-button' })
        .then(syncSimulator)
        .then(function () {
          if (app.guideController) app.guideController.refresh();
          runQuery({ trigger: els.simReset });
        });
    });

    els.dialog.addEventListener('click', function (event) {
      if (event.target.closest('[data-close-dialog]')) closeCreateDialog();
    });
    document.addEventListener('keydown', function (event) {
      if (event.key === 'Escape' && !els.dialog.hidden) closeCreateDialog();
    });
    els.createForm.addEventListener('submit', handleCreateSubmit);
  }

  async function handleSimulatorScenario(btn) {
    const scope = btn.dataset.scope;
    const scenario = btn.dataset.scenario;
    focusKeeper.capture(btn);
    try {
      await postJSON('/api/simulator/scenario', {
        workspace: scope === 'all' ? 'all' : scope,
        scenario: scenario,
        actor: 'simulator-panel'
      });
      await syncSimulator();
      if (scope === 'all' || scope === app.currentId) {
        runQuery({ trigger: btn });
      } else {
        const ws = app.wsMap[scope];
        announcer.announce('已把「' + (ws && ws.name || scope) + '」切换为「' + scenario + '」场景，切换到该工作区时生效。');
      }
    } catch (err) {
      announcer.announce('模拟器切换失败：' + (err && err.message || err), { assertive: true });
    }
  }

  async function handleStateAction(action, btn) {
    const id = app.currentId;
    switch (action) {
      case 'retry':
        runQuery({ retry: true });
        break;

      case 'clear-filters': {
        els.search.value = '';
        els.filter.value = 'all';
        wsState(id).q = '';
        wsState(id).status = 'all';
        if (app.currentModel && app.currentModel.injected && app.currentModel.branch === 'search-no-results') {
          await setScenario(id, 'normal', 'clear-filters');
        }
        focusKeeper.focus(els.search);
        runQuery({});
        break;
      }

      case 'focus-search':
        focusKeeper.focus(els.search);
        els.search.select();
        break;

      case 'create-item':
        openCreateDialog();
        break;

      case 'open-guide': {
        const mount = document.getElementById('guideMount');
        if (mount) {
          mount.scrollIntoView({ behavior: 'smooth', block: 'center' });
          const heading = mount.querySelector('h3');
          focusKeeper.focus(heading);
        }
        break;
      }

      case 'import-sample': {
        if (btn) btn.disabled = true;
        try {
          const res = await postJSON('/api/workspaces/' + encodeURIComponent(id) + '/import-sample');
          if (!res.ok) throw new Error((res.body && res.body.error && res.body.error.message) || '导入失败');
          await setScenario(id, 'normal', 'import-sample');
          window.StateView.showActionFeedback(els.region, res.body.message || '示例数据已导入');
          announcer.announce(res.body.message || '示例数据已导入。');
          runQuery({});
        } catch (err) {
          announcer.errorSummary({ title: '导入示例数据失败', code: 'IMPORT_FAILED', reason: String(err.message), next: '重试导入' });
          if (btn) btn.disabled = false;
        }
        break;
      }

      case 'recover-service':
        await setScenario(id, 'normal', 'recover-service');
        announcer.announce('本地服务场景已恢复为正常，正在重新加载并保留当前筛选。');
        runQuery({});
        break;

      case 'request-access': {
        if (btn) { btn.disabled = true; btn.textContent = '申请已提交'; }
        try {
          const res = await postJSON('/api/workspaces/' + encodeURIComponent(id) + '/access-requests', { actor: 'web-user' });
          const message = (res.body && res.body.message) || '权限申请已提交（本地模拟）。';
          window.StateView.showActionFeedback(els.region, message);
          announcer.announce(message, { assertive: true });
        } catch (err) {
          announcer.announce('权限申请提交失败：' + (err && err.message || err), { assertive: true });
          if (btn) { btn.disabled = false; btn.textContent = '申请访问权限'; }
        }
        break;
      }

      case 'grant-admin':
        await setScenario(id, 'normal', 'admin-grant');
        announcer.announce('已模拟管理员授权，「' + (app.wsMap[id] && app.wsMap[id].name) + '」恢复访问，焦点将回到原操作位置。');
        runQuery({});
        break;

      case 'switch-workspace': {
        const other = app.workspaces.find(function (w) { return w.id !== id; });
        if (other) switchWorkspace(other.id, { trigger: document.getElementById('tab-' + other.id) });
        break;
      }

      default:
        announcer.announce('未知操作：' + action);
    }
  }

  function handleGuideAction(action) {
    if (action === 'create-item') { openCreateDialog(); return; }
    if (action === 'import-sample') { handleStateAction('import-sample', null); return; }
    if (action === 'clear-filters') { handleStateAction('clear-filters', null); return; }
    if (action === 'retry-guide') { if (app.guideController) app.guideController.refresh(); return; }
    if (action === 'open-simulator') {
      els.simPanel.scrollIntoView({ behavior: 'smooth', block: 'start' });
      const first = els.simPanel.querySelector('button[data-scenario="normal"]');
      focusKeeper.focus(first);
    }
  }

  function openCreateDialog() {
    app.dialogOpener = document.activeElement;
    const ws = app.wsMap[app.currentId];
    els.dialogTitle.textContent = '创建第一条' + (ws && ws.shortName || '记录');
    if (!els.createStatus.options.length) populateFilterOptions(ws);
    els.createForm.reset();
    els.createFormError.hidden = true;
    els.createFormError.textContent = '';
    els.dialog.hidden = false;
    focusKeeper.focus(els.createTitle);
  }

  function closeCreateDialog() {
    els.dialog.hidden = true;
    if (app.dialogOpener && app.dialogOpener.isConnected) {
      focusKeeper.focus(app.dialogOpener);
    }
  }

  function showCreateError(message) {
    els.createFormError.textContent = message;
    els.createFormError.hidden = false;
  }

  async function handleCreateSubmit(event) {
    event.preventDefault();
    const title = els.createTitle.value.trim();
    if (!title) {
      showCreateError('标题不能为空，请填写后再提交。');
      focusKeeper.focus(els.createTitle);
      return;
    }
    els.createSubmit.disabled = true;
    try {
      const res = await postJSON('/api/workspaces/' + encodeURIComponent(app.currentId) + '/items', {
        title: title,
        owner: els.createOwner.value.trim(),
        summary: els.createSummary.value.trim(),
        status: els.createStatus.value
      });
      if (!res.ok || !res.body || !res.body.item) {
        showCreateError((res.body && res.body.error && res.body.error.message) || '创建失败，请稍后重试。');
        return;
      }
      await setScenario(app.currentId, 'normal', 'create-item');
      closeCreateDialog();
      announcer.announce('已创建记录 ' + res.body.item.id + '，列表正在刷新。');
      runQuery({});
    } catch (err) {
      showCreateError('网络错误：' + (err && err.message || err));
    } finally {
      els.createSubmit.disabled = false;
    }
  }

  init();
})();

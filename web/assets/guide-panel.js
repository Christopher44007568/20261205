/* guide-panel.js — 空状态行动引导器前端。
 * 消费 Go 服务 /api/action-guide：结果始终展示 source / version /
 * failureBranch；提供“并发修改 ×3”演示，直观呈现乐观版本冲突分支。
 */
(function () {
  'use strict';

  const esc = window.StateView.escapeHtml;
  let current = null;

  function api(url, options) {
    return fetch(url, Object.assign({ headers: { 'Content-Type': 'application/json' } }, options || {}))
      .then(function (res) {
        return res.json().catch(function () { return null; }).then(function (body) {
          return { ok: res.ok, status: res.status, body: body };
        });
      });
  }

  function branchClass(branch) {
    return 'meta-chip branch-' + String(branch || 'none').replace(/[^a-z-]/g, '');
  }

  function metadataChips(result) {
    return '<span class="guide-meta">' +
      '<span class="meta-chip" data-guide-field="source">来源 <b data-guide-source>' + esc(result.source) + '</b></span>' +
      '<span class="meta-chip" data-guide-field="version">版本 <b data-guide-version>' + esc(result.version) + '</b></span>' +
      '<span class="' + branchClass(result.failureBranch) + '" data-guide-field="failureBranch">失败分支 <b data-guide-branch>' + esc(result.failureBranch) + '</b></span>' +
      '</span>';
  }

  function renderLoading(root) {
    root.innerHTML =
      '<div class="guide-panel" data-guide-view="loading">' +
        '<div class="guide-head"><h3>🧭 空状态行动引导</h3>' + metadataChips({ source: '…', version: '…', failureBranch: '…' }) + '</div>' +
        '<div class="guide-body"><div class="guide-loading"><span class="spinner" aria-hidden="true"></span>正在从 Go 本地服务获取引导与空结果样例…</div></div>' +
      '</div>';
  }

  function renderError(root, result, deps) {
    const err = (result && result.error) || {};
    root.innerHTML =
      '<div class="guide-panel" data-guide-view="error" data-branch="service-error">' +
        '<div class="guide-head"><h3>🧭 空状态行动引导</h3>' + metadataChips(result || {}) + '</div>' +
        '<div class="guide-body">' +
          '<div class="guide-inline-error" role="alert">' +
            '<strong>' + esc(err.code || 'GUIDE_ERROR') + '</strong>：' + esc(err.message || '引导服务返回错误') +
            '<div style="margin-top:6px">' + esc(err.reason || '') + '</div>' +
            '<button type="button" class="btn btn-primary btn-sm" data-guide-action="retry-guide" id="guideRetryBtn">重新获取引导</button>' +
          '</div>' +
        '</div>' +
      '</div>';
    if (deps && deps.announcer) {
      deps.announcer.errorSummary({
        title: '行动引导加载失败', code: err.code, reason: err.reason,
        next: '重新获取引导'
      });
    }
  }

  function renderResult(root, result, deps) {
    const doc = result.guide || {};
    const steps = (doc.steps || []).map(function (step, i) {
      return '<li class="guide-step">' +
        '<span class="guide-step-num" aria-hidden="true">' + (i + 1) + '</span>' +
        '<div class="guide-step-main">' +
          '<div class="guide-step-title">' + esc(step.title) + '</div>' +
          '<div class="guide-step-desc">' + esc(step.description || '') + '</div>' +
        '</div>' +
        '<button type="button" class="btn btn-' + (step.primary ? 'primary' : 'secondary') + ' btn-sm" ' +
          'data-guide-action="' + esc(step.action || '') + '" data-guide-step-id="' + esc(step.id || '') + '">' +
          esc(step.primary ? '执行' : '操作') + '</button>' +
      '</li>';
    }).join('');

    let sampleJson = '';
    if (result.emptySample) {
      sampleJson = '<details class="guide-sample">' +
        '<summary>查看 Go 服务提供的空结果样例（emptySample JSON）</summary>' +
        '<pre data-testid="guide-empty-sample">' + esc(JSON.stringify(result.emptySample, null, 2)) + '</pre>' +
      '</details>';
    }

    const branchNotice = result.failureBranch === 'empty-result'
      ? '<p class="guide-summary" style="color:var(--noresult);font-weight:700">样例源反馈空结果，已切换到 empty-result 兜底引导分支。</p>'
      : (result.failureBranch === 'version-conflict'
        ? '<p class="guide-summary" style="color:var(--forbidden);font-weight:700">检测到并发修改版本冲突（version-conflict），请基于最新版本合并。</p>'
        : '');

    root.innerHTML =
      '<div class="guide-panel" data-guide-view="result" data-branch="' + esc(result.failureBranch) + '">' +
        '<div class="guide-head">' +
          '<h3>🧭 ' + esc(doc.title || '空状态行动引导') + '</h3>' +
          metadataChips(result) +
        '</div>' +
        '<div class="guide-body">' +
          '<p class="guide-summary">' + esc(doc.summary || '') + '</p>' +
          branchNotice +
          '<ul class="guide-steps">' + steps + '</ul>' +
          sampleJson +
          '<div class="guide-controls">' +
            '<button type="button" class="btn btn-secondary btn-sm" id="guideRefreshBtn">重新获取引导</button>' +
            '<button type="button" class="btn btn-primary btn-sm" id="guideRaceBtn">模拟并发修改（3 路同版本）</button>' +
            '<span class="sim-hint" style="align-self:center">相同 expectedVersion 并发提交，仅 1 路成功</span>' +
          '</div>' +
          '<div class="race-log" id="guideRaceLog" data-testid="guide-race-log" aria-live="polite"></div>' +
        '</div>' +
      '</div>';

    const raceLog = root.querySelector('#guideRaceLog');
    if (raceLog) raceLog.innerHTML = '';
  }

  function mount(root, workspaceId, deps) {
    const controller = {
      root: root, workspaceId: workspaceId, deps: deps || {}, lastResult: null,
      refresh: function () { return loadGuide(controller); },
      race: function () { return runRace(controller); }
    };
    const decorateHeads = function () {
      root.querySelectorAll('.guide-head h3').forEach(function (h3) {
        if (h3.querySelector('.svg-icon')) return;
        const text = h3.textContent.replace(/^[\s\u{1F000}-\u{1FAFF}\u2600-\u27BF\uFE0F\u2190-\u21FF]+/u, '').trim();
        h3.innerHTML = window.StateView.icon('compass', 17) + '<span>' + esc(text || '空状态行动引导') + '</span>';
      });
    };
    const observer = new MutationObserver(decorateHeads);
    observer.observe(root, { childList: true, subtree: true });
    decorateHeads();
    root.addEventListener('click', function (event) {
      const actionBtn = event.target.closest('[data-guide-action]');
      if (actionBtn && root.contains(actionBtn)) {
        const action = actionBtn.getAttribute('data-guide-action');
        if (action === 'retry-guide') { controller.refresh(); return; }
        const stepId = actionBtn.getAttribute('data-guide-step-id');
        const step = (controller.lastResult && controller.lastResult.guide && controller.lastResult.guide.steps || [])
          .find(function (s) { return s.id === stepId; });
        if (controller.deps.onGuideAction) controller.deps.onGuideAction(action, step || { id: stepId });
        return;
      }
      if (event.target.closest('#guideRefreshBtn')) { controller.refresh(); return; }
      if (event.target.closest('#guideRaceBtn')) { controller.race(); return; }
    });
    current = controller;
    loadGuide(controller);
    return controller;
  }

  function loadGuide(controller) {
    renderLoading(controller.root);
    return api('/api/action-guide?workspace=' + encodeURIComponent(controller.workspaceId))
      .then(function (res) {
        const body = res.body || {};
        controller.lastResult = body;
        if (!res.ok || body.ok === false) {
          renderError(controller.root, body, controller.deps);
          return body;
        }
        renderResult(controller.root, body, controller.deps);
        if (controller.deps.onLoaded) controller.deps.onLoaded(body);
        return body;
      })
      .catch(function (err) {
        renderError(controller.root, {
          ok: false, source: 'network', version: 0, failureBranch: 'service-error',
          error: { code: 'GUIDE_NETWORK_ERROR', message: '无法连接 Go 本地服务', reason: String(err && err.message || err), nextAction: 'retry-guide' }
        }, controller.deps);
      });
  }

  function raceEntryHtml(index, outcome) {
    const body = outcome.body || {};
    const branch = body.failureBranch || 'unknown';
    const win = outcome.ok && body.ok !== false && branch === 'none';
    const cls = win ? 'win' : 'conflict';
    const code = body.error ? body.error.code : (win ? 'COMMITTED' : 'FAILED');
    return '<div class="race-entry ' + cls + '" data-race-index="' + index + '">' +
      '<span>#' + index + '</span>' +
      '<span>source=<b>' + esc(body.source || '?') + '</b></span>' +
      '<span>version=<b>' + esc(body.version ?? '?') + '</b></span>' +
      '<span class="race-branch">branch=' + esc(branch) + '</span>' +
      '<span>' + esc(code) + '</span>' +
      '</div>';
  }

  function runRace(controller) {
    const raceBtn = controller.root.querySelector('#guideRaceBtn');
    const log = controller.root.querySelector('#guideRaceLog');
    if (raceBtn) raceBtn.disabled = true;
    if (log) log.innerHTML = '<div class="race-entry">正在读取当前版本并并发提交 3 路修改…</div>';

    return api('/api/action-guide?workspace=' + encodeURIComponent(controller.workspaceId))
      .then(function (res) {
        const currentDoc = (res.body && res.body.guide) || { steps: [] };
        const expected = currentDoc.version || 1;
        const requests = [1, 2, 3].map(function (i) {
          const marker = {
            id: 'race-marker-' + Date.now() + '-' + i,
            title: '并发演示步骤 ' + i,
            description: '来自并发修改演示（actor=race-' + i + '，expectedVersion=' + expected + '）',
            action: 'create-item', primary: i === 1
          };
          const steps = (currentDoc.steps || []).concat([marker]);
          return api('/api/action-guide/modify', {
            method: 'POST',
            body: JSON.stringify({
              workspaceId: controller.workspaceId,
              expectedVersion: expected,
              actor: 'race-' + i,
              note: '并发修改演示第 ' + i + ' 路',
              title: currentDoc.title || '空状态行动引导',
              summary: currentDoc.summary || '',
              steps: steps
            })
          });
        });
        return Promise.all(requests).then(function (outcomes) {
          const entriesHtml = outcomes.map(function (o, i) { return raceEntryHtml(i + 1, o); }).join('');
          if (log) log.innerHTML = entriesHtml;
          const wins = outcomes.filter(function (o) { return o.ok && o.body && o.body.failureBranch === 'none'; }).length;
          const conflicts = outcomes.filter(function (o) { return o.body && o.body.failureBranch === 'version-conflict'; }).length;
          if (controller.deps.announcer) {
            controller.deps.announcer.announce(
              '并发修改演示完成：' + wins + ' 路提交成功，' + conflicts + ' 路因版本冲突被拒绝，结果均附带来源、版本与失败分支。',
              { assertive: conflicts > 0 }
            );
          }
          return loadGuide(controller).then(function () {
            // loadGuide 会整体重渲染面板，需把并发结果日志回填到新日志容器。
            const newLog = controller.root.querySelector('#guideRaceLog');
            if (newLog) newLog.innerHTML = entriesHtml;
            if (raceBtn) raceBtn.disabled = false;
          });
        });
      })
      .catch(function (err) {
        if (log) log.innerHTML = '<div class="race-entry conflict">并发演示失败：' + esc(String(err && err.message || err)) + '</div>';
        if (raceBtn) raceBtn.disabled = false;
      });
  }

  window.GuidePanel = {
    mount: mount,
    get current() { return current; }
  };
})();

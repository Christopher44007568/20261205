/* Dashboard controller: wires the audit runner to the DOM and owns the
 * finding navigation, filtering and page-editing flows. */
(function () {
  'use strict';

  const engine = window.ZoomAuditEngine;
  const { AuditRunner } = window.ZoomAuditRunner;
  const api = '/api/v1';

  const state = {
    config: null,
    pages: [],
    findings: [],
    selectedPageId: null,
    selectedViewports: new Set(),
    selectedZooms: new Set(),
    running: false,
    runner: null,
    // Navigation context for the preview frame. Keeping these values means
    // jumping between findings never resets the current zoom.
    preview: { pageId: null, viewportId: null, zoom: null, selector: null },
    previewListeners: [],
  };

  const $ = (sel) => document.querySelector(sel);

  async function getJSON(path, options) {
    const res = await fetch(api + path, options);
    if (!res.ok) {
      let msg = 'HTTP ' + res.status;
      try {
        const body = await res.json();
        msg = body.error || msg;
      } catch (_e) {
        /* keep default message */
      }
      throw new Error(msg);
    }
    return res.json();
  }

  function postJSON(path, body) {
    return getJSON(path, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    });
  }

  async function init() {
    state.config = await getJSON('/config');
    $('#engine-badge').textContent = state.config.engineVersion;
    state.config.viewports.forEach((v) => state.selectedViewports.add(v.id));
    state.config.zooms.forEach((z) => state.selectedZooms.add(z));
    buildMatrixPickers();
    buildFilterOptions();
    await refreshPages();
    await refreshFindings();
    bindUI();
    logLine('已加载 ' + state.pages.length + ' 个本地测试页面', 'ok');
  }

  function buildMatrixPickers() {
    const viewBox = $('#viewport-pickers');
    state.config.viewports.forEach((v) => {
      viewBox.appendChild(checkbox('viewport-' + v.id, v.label, true, () => {
        toggleSet(state.selectedViewports, v.id);
      }));
    });
    const zoomBox = $('#zoom-pickers');
    state.config.zooms.forEach((z) => {
      zoomBox.appendChild(
        checkbox('zoom-' + z, Math.round(z * 100) + '%', true, () => {
          toggleSet(state.selectedZooms, z);
        })
      );
    });
  }

  function buildFilterOptions() {
    const kindSelect = $('#filter-kind');
    Object.entries(engine.KIND_LABEL).forEach(([value, label]) => {
      const opt = document.createElement('option');
      opt.value = value;
      opt.textContent = label;
      kindSelect.appendChild(opt);
    });
    const viewportSelect = $('#filter-viewport');
    state.config.viewports.forEach((v) => {
      const opt = document.createElement('option');
      opt.value = v.id;
      opt.textContent = v.label;
      viewportSelect.appendChild(opt);
    });
  }

  function checkbox(id, label, checked, onChange) {
    const wrap = document.createElement('label');
    const input = document.createElement('input');
    input.type = 'checkbox';
    input.id = id;
    input.checked = checked;
    input.addEventListener('change', onChange);
    wrap.appendChild(input);
    wrap.appendChild(document.createTextNode(label));
    return wrap;
  }

  function toggleSet(set, value) {
    if (set.has(value)) set.delete(value);
    else set.add(value);
  }

  async function refreshPages() {
    state.pages = await getJSON('/pages');
    if (!state.selectedPageId && state.pages[0]) state.selectedPageId = state.pages[0].id;
    renderPageList();
    await loadEditorPage();
  }

  function renderPageList() {
    const list = $('#page-list');
    list.innerHTML = '';
    state.pages.forEach((page) => {
      const li = document.createElement('li');
      if (page.id === state.selectedPageId) li.classList.add('active');
      const title = document.createElement('div');
      title.className = 'page-title';
      title.innerHTML = '<strong></strong><small></small>';
      title.querySelector('strong').textContent = page.title;
      title.querySelector('small').textContent =
        page.path + ' · v' + page.version.slice(0, 7);
      li.appendChild(title);
      li.addEventListener('click', () => {
        state.selectedPageId = page.id;
        renderPageList();
        loadEditorPage();
      });
      list.appendChild(li);
    });
  }

  async function loadEditorPage() {
    if (!state.selectedPageId) return;
    const detail = await getJSON('/pages/' + state.selectedPageId);
    $('#page-editor').value = detail.html;
    $('#editor-meta').textContent =
      '版本 ' + detail.record.version.slice(0, 7) + ' · ' + detail.record.size + ' 字节';
  }

  async function refreshFindings() {
    state.findings = await getJSON('/findings');
    renderFindings();
  }

  function renderFindings() {
    const kind = $('#filter-kind').value;
    const viewport = $('#filter-viewport').value;
    const status = $('#filter-status').value;
    const filtered = state.findings.filter((f) => {
      if (kind && f.kind !== kind) return false;
      if (viewport && f.viewportId !== viewport) return false;
      if (status && f.status !== status) return false;
      return true;
    });
    const openCount = state.findings.filter((f) => f.status === 'open').length;
    $('#finding-summary').textContent =
      '共 ' + state.findings.length + ' 条，未解决 ' + openCount +
      ' 条；当前筛选显示 ' + filtered.length + ' 条';

    const list = $('#finding-list');
    list.innerHTML = '';
    filtered.forEach((finding) => list.appendChild(renderFindingCard(finding)));
  }

  function renderFindingCard(finding) {
    const li = document.createElement('li');
    li.className = 'kind-' + finding.kind + ' ' + finding.status;
    li.dataset.findingId = finding.id;

    const head = document.createElement('div');
    head.className = 'finding-head';
    const name = document.createElement('span');
    name.textContent = engine.KIND_LABEL[finding.kind] || finding.kind;
    const pill = document.createElement('span');
    pill.className = 'pill ' + finding.status;
    pill.textContent = finding.status === 'open' ? '未解决' : '已解决';
    head.append(name, pill);

    const meta = document.createElement('div');
    meta.className = 'finding-meta';
    const page = state.pages.find((p) => p.id === finding.pageId);
    const viewport = labelForViewport(finding.viewportId);
    meta.textContent =
      (page ? page.title : finding.pageId) + ' · ' + viewport +
      ' · ' + Math.round(finding.zoom * 100) + '% · ' + finding.element.tagName;

    const message = document.createElement('div');
    message.textContent = finding.message;

    const evidence = document.createElement('div');
    evidence.className = 'finding-evidence';
    evidence.textContent = formatEvidence(finding);

    const actions = document.createElement('div');
    actions.className = 'finding-actions';
    const jumpBtn = document.createElement('button');
    jumpBtn.type = 'button';
    jumpBtn.textContent = '跳转元素（保持缩放）';
    jumpBtn.addEventListener('click', (event) => {
      event.stopPropagation();
      jumpToFinding(finding);
    });
    const toggleBtn = document.createElement('button');
    toggleBtn.type = 'button';
    toggleBtn.textContent = finding.status === 'open' ? '标记已解决' : '重新打开';
    toggleBtn.addEventListener('click', async (event) => {
      event.stopPropagation();
      const next = finding.status === 'open' ? 'resolved' : 'open';
      await getJSON('/findings/' + finding.id, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ status: next }),
      });
      await refreshFindings();
    });
    actions.append(jumpBtn, toggleBtn);

    li.append(head, meta, message, evidence, actions);
    li.addEventListener('click', () => jumpToFinding(finding));
    return li;
  }

  function labelForViewport(id) {
    const found = state.config.viewports.find((v) => v.id === id);
    return found ? found.label : id;
  }

  function formatEvidence(finding) {
    const values = Object.entries(finding.evidence.values)
      .map(([k, v]) => k + '=' + v)
      .join(', ');
    return [
      '指标: ' + finding.evidence.metric,
      '阈值: ' + finding.evidence.threshold,
      '测量: ' + values,
      '选择器: ' + finding.element.selector,
      finding.evidence.note ? '说明: ' + finding.evidence.note : '',
    ].filter(Boolean).join('\n');
  }

  function logLine(text, cls) {
    const li = document.createElement('li');
    li.className = cls || '';
    li.textContent = new Date().toLocaleTimeString() + '  ' + text;
    $('#run-log').prepend(li);
  }

  window.__zoomAuditState = state;
  window.__zoomAuditInit = init;
  window.__zoomAuditAPI = { getJSON, postJSON, renderFindings, logLine };

  function bindUI() {
    $('#btn-run').addEventListener('click', runAudit);
    $('#btn-cancel').addEventListener('click', cancelAudit);
    $('#btn-save-page').addEventListener('click', saveEditedPage);
    $('#btn-cleanup').addEventListener('click', cleanupRecords);
    ['#filter-kind', '#filter-viewport', '#filter-status'].forEach((sel) => {
      $(sel).addEventListener('change', renderFindings);
    });
    window.addEventListener('beforeunload', () => {
      if (state.runner) state.runner.dispose();
      detachPreviewListeners();
    });
  }

  function selectedMatrix() {
    const viewports = state.config.viewports.filter((v) =>
      state.selectedViewports.has(v.id)
    );
    const zooms = state.config.zooms.filter((z) => state.selectedZooms.has(z));
    return { viewports, zooms };
  }

  async function runAudit() {
    if (state.running) return;
    const { viewports, zooms } = selectedMatrix();
    if (!viewports.length || !zooms.length) {
      logLine('请至少选择一个视口和一个缩放比例', 'warn');
      return;
    }
    state.running = true;
    setRunButtons(true);
    const host = document.body;
    const runner = new AuditRunner({ host, fetchImpl: fetch.bind(window), apiBase: api });
    state.runner = runner;

    const total = state.pages.length * viewports.length * zooms.length;
    let done = 0;
    let cacheHits = 0;
    updateProgress(0, total);
    logLine('开始审计：' + state.pages.length + ' 个页面 × ' +
      viewports.length + ' 个视口 × ' + zooms.length + ' 个缩放，共 ' + total + ' 个组合');

    try {
      const out = await runner.run(
        { pages: state.pages, viewports, zooms },
        {
          onProgress: (event) => {
            done += 1;
            updateProgress(done, total);
            const comboLabel = comboText(event.combo);
            if (event.type === 'cache') {
              cacheHits += 1;
              logLine(comboLabel + ' 版本命中缓存，跳过测量', 'ok');
            } else if (event.type === 'canceled') {
              logLine(comboLabel + ' 已取消', 'cancel');
            } else {
              logLine(comboLabel + ' 测量完成，发现 ' + event.findingCount + ' 个问题');
            }
          },
        }
      );
      if (out.canceled) {
        logLine('任务被用户取消，临时 iframe、定时器与监听已全部释放', 'cancel');
      } else {
        logLine('审计完成：' + (total - cacheHits) + ' 个组合实测，' +
          cacheHits + ' 个组合使用缓存', 'ok');
      }
    } catch (err) {
      logLine('审计失败：' + err.message, 'warn');
    } finally {
      runner.dispose();
      state.runner = null;
      state.running = false;
      setRunButtons(false);
      await refreshFindings();
    }
  }

  function cancelAudit() {
    if (state.runner) state.runner.cancel();
    logLine('收到取消请求，正在中止进行中的请求与测量…', 'cancel');
  }

  function setRunButtons(running) {
    $('#btn-run').disabled = running;
    $('#btn-cancel').disabled = !running;
  }

  function updateProgress(done, total) {
    const pct = total ? Math.round((done / total) * 100) : 0;
    $('#progress-bar').style.width = pct + '%';
    $('#progress-text').textContent = done + ' / ' + total + ' 组合（' + pct + '%）';
  }

  function comboText(combo) {
    const viewport = combo.viewport.label || combo.viewport.id;
    return '[' + combo.page.id + ' · ' + viewport + ' · ' +
      Math.round(combo.zoom * 100) + '%]';
  }

  async function saveEditedPage() {
    const pageId = state.selectedPageId;
    if (!pageId) return;
    const html = $('#page-editor').value;
    const updated = await getJSON('/pages/' + pageId, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ html }),
    });
    logLine('页面 ' + pageId + ' 已保存，新版本 ' + updated.version.slice(0, 7) +
      '；下次审计只会重跑该页面的组合', 'ok');
    await refreshPages();
  }

  async function cleanupRecords() {
    try {
      const out = await postJSON('/cleanup', {});
      logLine('清理完成，删除 ' + out.removed + ' 条已解决记录', 'ok');
    } catch (err) {
      logLine('清理被阻止：' + err.message, 'warn');
      window.alert(err.message + '\n\n未解决项及其组合记录会被完整保留。');
    }
    await refreshFindings();
  }

  // jumpToFinding restores the exact page/viewport/zoom of the finding. The
  // zoom lives on the iframe document, so re-rendering another finding at a
  // different zoom does not disturb the user's current preview zoom until the
  // target finding actually requires another zoom.
  async function jumpToFinding(finding) {
    const page = state.pages.find((p) => p.id === finding.pageId);
    const viewport = state.config.viewports.find((v) => v.id === finding.viewportId);
    if (!page || !viewport) return;
    detachPreviewListeners();

    const frame = $('#preview-frame');
    frame.dataset.zoom = String(finding.zoom);
    frame.dataset.viewportWidth = String(viewport.width);
    frame.dataset.viewportHeight = String(viewport.height);
    frame.style.width = viewport.width + 'px';
    frame.style.height = viewport.height + 'px';

    state.preview = {
      pageId: finding.pageId,
      viewportId: finding.viewportId,
      zoom: finding.zoom,
      selector: finding.element.selector,
    };
    $('#preview-context').textContent =
      page.title + ' · ' + viewport.label + ' · ' + Math.round(finding.zoom * 100) +
      '% · ' + finding.element.selector;

    const loaded = once(frame, 'load');
    frame.src = page.path;
    await loaded;
    applyPreviewZoom(frame, finding.zoom);
    await frameAnimation(frame.contentWindow);
    highlightTarget(frame, finding.element.selector);
    logLine('跳转到 ' + comboText({ page, viewport, zoom: finding.zoom }) +
      ' 的 ' + (engine.KIND_LABEL[finding.kind] || finding.kind), 'ok');
  }

  function applyPreviewZoom(frame, zoom) {
    const doc = frame.contentDocument;
    doc.documentElement.style.zoom = String(zoom);
    // Re-apply after layout settles; some pages reset inline styles on load.
    const win = frame.contentWindow;
    const timer = win.setTimeout(() => {
      if (frame.contentDocument) {
        frame.contentDocument.documentElement.style.zoom = String(zoom);
      }
    }, 120);
    state.previewListeners.push(() => win.clearTimeout(timer));
  }

  function highlightTarget(frame, selector) {
    const doc = frame.contentDocument;
    let target = null;
    try {
      target = doc.querySelector(selector);
    } catch (_e) {
      target = null;
    }
    const guard = $('#focus-guard');
    if (!target) {
      guard.hidden = true;
      logLine('选择器在当前页面版本中已不存在，可能页面已修改', 'warn');
      return;
    }
    target.scrollIntoView({ block: 'center', inline: 'center' });
    const rect = target.getBoundingClientRect();
    // The iframe element itself keeps viewport CSS size; getBoundingClientRect
    // inside the zoomed document already reports scaled geometry, so no extra
    // zoom multiplication is needed here.
    const frameLeft = frame.offsetLeft;
    const frameTop = frame.offsetTop;
    guard.hidden = false;
    guard.style.left = frameLeft + rect.left + 'px';
    guard.style.top = frameTop + rect.top + 'px';
    guard.style.width = rect.width + 'px';
    guard.style.height = rect.height + 'px';

    const originalOutline = target.style.outline;
    target.style.outline = '3px solid #ffb020';
    const win = frame.contentWindow;
    const timer = win.setTimeout(() => {
      target.style.outline = originalOutline;
      guard.hidden = true;
    }, 2600);
    state.previewListeners.push(() => win.clearTimeout(timer));
  }

  function once(element, eventName) {
    return new Promise((resolve) => {
      function handler() {
        element.removeEventListener(eventName, handler);
        resolve();
      }
      element.addEventListener(eventName, handler);
      state.previewListeners.push(() =>
        element.removeEventListener(eventName, handler)
      );
    });
  }

  function frameAnimation(win) {
    return new Promise((resolve) => {
      const raf = win.requestAnimationFrame(() => resolve());
      state.previewListeners.push(() => win.cancelAnimationFrame(raf));
    });
  }

  // detachPreviewListeners clears every handle created for the previous
  // preview (load listeners, timers, animation frames) so navigating between
  // findings or cancelling an audit never leaks listeners.
  function detachPreviewListeners() {
    state.previewListeners.forEach((dispose) => {
      try {
        dispose();
      } catch (_e) {
        /* dispose must not throw */
      }
    });
    state.previewListeners = [];
  }

  init().catch((err) => {
    console.error(err);
    document.body.insertAdjacentHTML(
      'afterbegin',
      '<p style="color:#d92d20;padding:12px">初始化失败：' + err.message + '</p>'
    );
  });
})();

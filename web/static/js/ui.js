// DOM rendering and event binding. This module holds no domain state; it
// invokes callbacks supplied by app.js and renders the data it is given.
import { ALL_CAUSES, CAUSE_LABELS, CAUSES } from './causes.js';

export function createUI(handlers) {
  const $ = (id) => document.getElementById(id);
  const els = {
    start: $('btn-start'), stop: $('btn-stop'), rerun: $('btn-rerun'),
    before: $('btn-before'), after: $('btn-after'),
    target: $('target-selector'), fetchSamples: $('btn-fetch-samples'), compare: $('btn-compare'),
    versionBanner: $('version-banner'), causeFilters: $('cause-filters'),
    containerFilter: $('container-filter'), selectorFilter: $('selector-filter'),
    sessionFilter: $('session-filter'), applyFilters: $('btn-apply-filters'),
    resetFilters: $('btn-reset-filters'), filterCount: $('filter-count'),
    recordTbody: $('record-tbody'), recordCount: $('record-count'),
    pinSelected: $('btn-pin-selected'), report: $('btn-report'), clear: $('btn-clear'),
    pinList: $('pin-list'), compareTbody: $('compare-tbody'), compareMeta: $('compare-meta'),
    reportList: $('report-list'), modal: $('modal'), modalTitle: $('modal-title'),
    modalBody: $('modal-body'), modalConfirm: $('modal-confirm'), modalCancel: $('modal-cancel'),
    collectorState: $('collector-state'), sessionLabel: $('session-label'),
    schemaVersion: $('schema-version'), stage: $('stage'),
  };

  buildCauseCheckboxes();
  bind(handlers);

  function buildCauseCheckboxes() {
    els.causeFilters.innerHTML = '';
    for (const cause of ALL_CAUSES) {
      const label = document.createElement('label');
      const input = document.createElement('input');
      input.type = 'checkbox';
      input.value = cause;
      input.dataset.cause = cause;
      label.append(input, document.createTextNode(CAUSE_LABELS[cause]));
      els.causeFilters.appendChild(label);
    }
  }

  function bind(h) {
    els.start.addEventListener('click', h.onStart);
    els.stop.addEventListener('click', h.onStop);
    els.rerun.addEventListener('click', h.onRerun);
    els.before.addEventListener('click', h.onSetBefore);
    els.after.addEventListener('click', h.onSetAfter);
    els.fetchSamples.addEventListener('click', h.onFetchSamples);
    els.compare.addEventListener('click', h.onCompare);
    els.applyFilters.addEventListener('click', h.onApplyFilters);
    els.resetFilters.addEventListener('click', h.onResetFilters);
    els.pinSelected.addEventListener('click', h.onPinSelected);
    els.report.addEventListener('click', h.onReport);
    els.clear.addEventListener('click', h.onClear);
    els.modalConfirm.addEventListener('click', h.onModalConfirm);
    els.modalCancel.addEventListener('click', h.onModalCancel);
    document.querySelectorAll('[data-demo]').forEach((button) => {
      button.addEventListener('click', () => h.onDemo(button.dataset.demo));
    });
  }

  return {
    getTargetSelector: () => els.target.value.trim(),
    readFilters: () => ({
      causes: [...els.causeFilters.querySelectorAll('input:checked')].map((input) => input.value),
      containerId: els.containerFilter.value,
      selector: els.selectorFilter.value,
      sessionId: els.sessionFilter.value,
    }),
    syncFilterControls(filters) {
      els.causeFilters.querySelectorAll('input').forEach((input) => {
        input.checked = filters.causes.includes(input.value);
      });
      els.selectorFilter.value = filters.selector || '';
      els.sessionFilter.value = filters.sessionId || '';
      if (filters.containerId) els.containerFilter.value = filters.containerId;
    },
    renderContainers(records, activeFilters) {
      const seen = new Map();
      for (const rec of records) {
        if (rec.containerId) seen.set(rec.containerId, rec.containerPath || rec.containerId);
      }
      const desired = activeFilters.containerId || '';
      els.containerFilter.innerHTML = '<option value="">全部容器</option>';
      for (const [id, path] of seen) {
        const option = document.createElement('option');
        option.value = id;
        option.textContent = path;
        els.containerFilter.appendChild(option);
      }
      els.containerFilter.value = seen.has(desired) ? desired : '';
    },
    renderRecords(records, options) {
      els.recordTbody.innerHTML = '';
      for (const rec of records) {
        const tr = document.createElement('tr');
        const protectedMark = options.protectedIds.has(rec.id) ? ' 🔒' : '';
        const pinned = options.pins.some(
          (pin) => pin.selector === rec.selector && (!pin.cause || pin.cause === rec.cause),
        );
        tr.innerHTML = `
          <td><input type="checkbox" data-id="${rec.id}" ${options.selected.has(rec.id) ? 'checked' : ''}></td>
          <td>${new Date(rec.occurredAt).toLocaleTimeString()}</td>
          <td><span class="cause cause-${rec.cause}">${CAUSE_LABELS[rec.cause] || rec.cause}</span></td>
          <td title="${rec.selector}">${rec.targetId}${protectedMark}</td>
          <td title="${rec.containerPath}">${rec.containerId}</td>
          <td>${rec.deltaX}</td><td>${rec.deltaY}</td><td>${rec.score}</td>
          <td>${pinned ? '📌' : ''}</td>`;
        tr.querySelector('input').addEventListener('change', (event) => {
          options.onToggle(rec.id, event.target.checked);
        });
        els.recordTbody.appendChild(tr);
      }
    },
    renderPins(pins) {
      els.pinList.innerHTML = '';
      if (pins.length === 0) {
        els.pinList.innerHTML = '<li class="muted">尚未固定元素</li>';
        return;
      }
      for (const pin of pins) {
        const li = document.createElement('li');
        li.innerHTML = `<span>📌 ${pin.label}</span>`;
        const button = document.createElement('button');
        button.textContent = '取消固定';
        button.addEventListener('click', () => handlers.onRemovePin(pin.id));
        li.appendChild(button);
        els.pinList.appendChild(li);
      }
    },
    renderReports(reports, evidenceOf) {
      els.reportList.innerHTML = '';
      if (reports.length === 0) {
        els.reportList.innerHTML = '<li class="muted">暂无报告</li>';
        return;
      }
      for (const report of reports) {
        const evidence = evidenceOf(report);
        const li = document.createElement('li');
        li.innerHTML = `<span>${report.title} · 证据 ${evidence.length}/${report.evidenceIds.length} 条 🔒</span>`;
        const button = document.createElement('button');
        button.textContent = '删除报告';
        button.addEventListener('click', () => handlers.onRemoveReport(report.id));
        li.appendChild(button);
        els.reportList.appendChild(li);
      }
    },
    renderComparison(result, sessions) {
      els.compareMeta.textContent = sessions.before && sessions.after
        ? `前: ${sessions.before.label} (${result.beforeId.slice(-6)}) → 后: ${sessions.after.label} (${result.afterId.slice(-6)})${result.pinnedOnly ? ' · 仅固定元素同类场景' : ''}`
        : '会话信息缺失';
      els.compareTbody.innerHTML = '';
      const labels = {
        improved: '改善', regressed: '恶化', unchanged: '持平', new: '新增', resolved: '已消除',
      };
      for (const row of result.rows) {
        const tr = document.createElement('tr');
        tr.innerHTML = `
          <td title="${row.selector}">${row.selector}</td>
          <td><span class="cause cause-${row.cause}">${CAUSE_LABELS[row.cause] || row.cause}</span></td>
          <td>${row.beforeCount}</td><td>${row.afterCount}</td>
          <td>${row.beforeScore}</td><td>${row.afterScore}</td>
          <td class="status-${row.status}">${row.scoreDelta > 0 ? '+' : ''}${row.scoreDelta}</td>
          <td class="status-${row.status}">${labels[row.status] || row.status}</td>`;
        els.compareTbody.appendChild(tr);
      }
    },
    setCounts(total, visible) {
      els.recordCount.textContent = `共 ${total} 条`;
      els.filterCount.textContent = visible === total ? '' : `展示 ${visible} / ${total}（筛选不影响采集）`;
    },
    setSchemaVersion(version) {
      els.schemaVersion.textContent = `schema: ${version}`;
    },
    setCollectorState(running, session) {
      els.collectorState.textContent = `采集中: ${running ? '开' : '关'}`;
      els.collectorState.className = `state state-${running ? 'on' : 'off'}`;
      els.start.disabled = running;
      els.stop.disabled = !running;
      els.sessionLabel.textContent = session ? `会话: ${session.id.slice(-6)}` : '会话: -';
    },
    showVersionBanner(decision) {
      const reasons = [];
      if (decision.schemaChanged) reasons.push('schema 版本变化');
      if (decision.conditionsChanged) reasons.push('目标/条件变化');
      els.versionBanner.textContent = `检测到${reasons.join('、')}，重新执行前需确认版本未变化。`;
      els.versionBanner.classList.remove('hidden');
      els.modalTitle.textContent = '版本确认';
      els.modalBody.textContent = `当前 schema=${decision.schemaVersion}，指纹=${decision.fingerprint}。确认以新版本作为基线继续吗？`;
      els.modal.classList.remove('hidden');
    },
    hideVersionBanner() {
      els.versionBanner.classList.add('hidden');
    },
    hideModal() {
      els.modal.classList.add('hidden');
    },
    flash(message) {
      els.versionBanner.textContent = message;
      els.versionBanner.classList.remove('hidden');
      setTimeout(() => {
        if (els.versionBanner.textContent === message) els.versionBanner.classList.add('hidden');
      }, 3200);
    },
    runDemo(kind, collector) {
      const stage = els.stage;
      stage.classList.remove('font-changed', 'img-changed');
      if (kind === 'insertion') {
        collector.injectSignal(CAUSES.INSERTION);
        const card = document.createElement('article');
        card.className = 'card inserted';
        card.textContent = '异步插入的新卡片';
        document.getElementById('feed').prepend(card);
      } else if (kind === 'font') {
        collector.injectSignal(CAUSES.FONT);
        stage.classList.add('font-changed');
      } else if (kind === 'image') {
        collector.injectSignal(CAUSES.IMAGE);
        stage.classList.add('img-changed');
      } else {
        const banner = document.getElementById('banner');
        banner.style.transform = 'translateY(24px)';
        setTimeout(() => { banner.style.transform = ''; }, 600);
      }
    },
  };
}

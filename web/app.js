/*
 * app.js — 本地演示页装配层
 * 把 orientation-core 的状态机接到页面的控制区 / 画布 / 文字说明，
 * 并驱动 Go「屏幕方向响应控制器」的样例、批量、归档与日志还原实验台。
 * 适配器只服务于本页面，不对外提供通用 SDK。
 */
(function () {
  'use strict';

  var Core = window.OrientationCore;

  function $(id) { return document.getElementById(id); }
  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text != null) node.textContent = text;
    return node;
  }
  function shortHash(hash) {
    if (hash && hash.indexOf('sha256:') === 0) {
      return 'sha256:' + hash.slice(7, 19) + '…';
    }
    return hash || '—';
  }

  // ---- DOM 引用 ----
  var root = $('layout-root');
  var controllerStatus = $('controller-status');
  var sourceBadge = $('source-badge');
  var directionValue = $('direction-value');
  var transitionValue = $('transition-value');
  var sourceReason = $('source-reason');
  var sampleList = $('sample-list');
  var simApiUnsupported = $('sim-api-unsupported');
  var simLocked = $('sim-locked');
  var btnRotateOnce = $('btn-rotate-once');
  var btnRemeasure = $('btn-remeasure');
  var stepIndicator = $('step-indicator');
  var noteInput = $('note-input');
  var btnStepPrev = $('btn-step-prev');
  var btnStepNext = $('btn-step-next');
  var preservedReadout = $('preserved-readout');
  var noteEcho = $('note-echo');
  var canvas = $('demo-canvas');
  var rotateOverlay = $('rotate-overlay');
  var canvasMeasure = $('canvas-measure');
  var btnClearMarks = $('btn-clear-marks');
  var layoutExplanation = $('layout-explanation');
  var sourceExplanation = $('source-explanation');
  var sourceBasis = $('source-basis');
  var labOutput = $('lab-output');
  var logTbody = $('log-tbody');
  var labBatchBtn = $('lab-batch');
  var labConfirmBtn = $('lab-confirm');
  var labBatchAgainBtn = $('lab-batch-again');
  var labErrorRemoveBtn = $('lab-error-remove');
  var labReconstructBtn = $('lab-reconstruct');
  var labLogsBtn = $('lab-logs');
  var labResetBtn = $('lab-reset');

  // ---- 页面状态：旋转期间不重置 step / note / marks ----
  var samples = [];
  var activeSampleId = null;
  var marks = []; // 标注点以归一化坐标 {nx, ny} 持久化，重绘时按新测量换算
  var currentMetrics = null;
  var step = 1;
  var note = '';
  var resizeTimer = null;
  var labLines = [];

  // ---- 画布：新鲜测量 + 重绘 ----
  function measureCanvas() {
    var dpr = window.devicePixelRatio || 1;
    var rect = canvas.getBoundingClientRect();
    var cssWidth = canvas.clientWidth || rect.width;
    var cssHeight = canvas.clientHeight || rect.height;
    var metrics = Core.canvasMetrics(cssWidth, cssHeight, dpr);
    if (canvas.width !== metrics.backingWidth || canvas.height !== metrics.backingHeight) {
      canvas.width = metrics.backingWidth;
      canvas.height = metrics.backingHeight;
    }
    currentMetrics = metrics;
    canvasMeasure.textContent =
      '测量：CSS ' + Math.round(metrics.cssWidth) + '×' + Math.round(metrics.cssHeight) +
      ' · DPR ' + metrics.dpr +
      ' · 后备 ' + metrics.backingWidth + '×' + metrics.backingHeight +
      ' · rect ' + Math.round(rect.width) + '×' + Math.round(rect.height);
    drawCanvas();
    return { metrics: metrics, rect: rect };
  }

  function drawCanvas() {
    var metrics = currentMetrics;
    if (!metrics) return;
    var ctx = canvas.getContext('2d');
    ctx.setTransform(metrics.dpr, 0, 0, metrics.dpr, 0, 0);
    ctx.clearRect(0, 0, metrics.cssWidth, metrics.cssHeight);

    ctx.fillStyle = '#fbfcff';
    ctx.fillRect(0, 0, metrics.cssWidth, metrics.cssHeight);

    ctx.strokeStyle = '#e6ebf6';
    ctx.lineWidth = 1;
    var grid = 28;
    ctx.beginPath();
    for (var x = 0; x <= metrics.cssWidth; x += grid) {
      ctx.moveTo(x + 0.5, 0);
      ctx.lineTo(x + 0.5, metrics.cssHeight);
    }
    for (var y = 0; y <= metrics.cssHeight; y += grid) {
      ctx.moveTo(0, y + 0.5);
      ctx.lineTo(metrics.cssWidth, y + 0.5);
    }
    ctx.stroke();

    ctx.fillStyle = '#98a2b3';
    ctx.font = '12px ui-monospace, Menlo, Consolas, monospace';
    ctx.fillText(
      metrics.cssWidth >= metrics.cssHeight ? 'LANDSCAPE · 画布主区' : 'PORTRAIT · 画布中部',
      10, 18
    );

    marks.forEach(function (point, index) {
      var px = point.nx * metrics.cssWidth;
      var py = point.ny * metrics.cssHeight;
      ctx.beginPath();
      ctx.arc(px, py, 8, 0, Math.PI * 2);
      ctx.fillStyle = 'rgba(47,84,235,0.16)';
      ctx.fill();
      ctx.beginPath();
      ctx.arc(px, py, 3.4, 0, Math.PI * 2);
      ctx.fillStyle = '#2f54eb';
      ctx.fill();
      ctx.fillStyle = '#1d39c4';
      ctx.fillText(String(index + 1), px + 9, py - 7);
    });
  }

  canvas.addEventListener('pointerdown', function (event) {
    // 每次点击都取新鲜 rect 与当前度量；绝不复用旋转/锁定前缓存的坐标。
    var rect = canvas.getBoundingClientRect();
    var metrics = currentMetrics ||
      Core.canvasMetrics(rect.width, rect.height, window.devicePixelRatio || 1);
    var point = Core.mapPointerToCanvas(event.clientX, event.clientY, rect, metrics);
    if (!point) return;
    marks.push({ nx: point.nx, ny: point.ny });
    if (marks.length > 60) marks.shift();
    drawCanvas();
  });

  btnClearMarks.addEventListener('click', function () {
    marks = [];
    drawCanvas();
  });
  // ---- 决策渲染与忙锁 ----
  var REGION_LAYOUT_TEXT = {
    'portrait-stack': '竖屏布局：控制区在顶部通栏，画布位于中部，文字说明在底部通栏，三区纵向堆叠；画布按实测宽度重新设置后备尺寸。',
    'landscape-split': '横屏布局：控制区与文字说明组成左侧栏（控制区在上、说明在下），画布占据右侧主区域并按实测尺寸重排。'
  };

  function updatePreservedReadout(preserved) {
    preservedReadout.textContent =
      '步骤 ' + preserved.step + ' · 输入 ' + preserved.noteLength + ' 字（切换前后保留）';
  }

  function renderStepIndicator() {
    var items = stepIndicator.querySelectorAll('li');
    Array.prototype.forEach.call(items, function (li) {
      var number = Number(li.getAttribute('data-step'));
      li.className = number === step ? 'active' : (number < step ? 'done' : '');
    });
  }

  function renderDecision(decision) {
    root.setAttribute('data-direction', decision.direction);
    directionValue.textContent =
      decision.direction === 'landscape' ? '横屏 landscape' : '竖屏 portrait';
    sourceBadge.textContent = decision.sourceLabel;
    sourceBadge.setAttribute('data-source', decision.source);
    sourceReason.textContent = decision.basis;
    sourceExplanation.textContent = decision.sourceLabel;
    sourceBasis.textContent =
      '判定依据：' + decision.basis +
      ' ｜ 布局模式：' + decision.layoutMode +
      ' ｜ 重测触发：' + decision.remeasureTrigger;
    layoutExplanation.textContent = REGION_LAYOUT_TEXT[decision.layoutMode] || '';
    updatePreservedReadout(adapter.getPreserved());
  }

  function setBusyUI(busy) {
    root.setAttribute('data-busy', busy ? 'true' : 'false');
    transitionValue.textContent = busy ? '旋转切换中 · 重复操作已锁定' : '空闲';
    rotateOverlay.hidden = !busy;
    btnRotateOnce.disabled = busy;
    btnRemeasure.disabled = busy;
    btnStepPrev.disabled = busy;
    btnStepNext.disabled = busy;
    Array.prototype.forEach.call(sampleList.querySelectorAll('.sample-chip'), function (chip) {
      chip.disabled = busy;
    });
  }

  var adapter = Core.createAdapter({
    host: {
      setBusy: setBusyUI,
      measureLayout: function (decision) {
        // 先切换布局类并强制回流，再测量新布局下的画布尺寸——
        // 保证恢复方向后使用的是新坐标，而不是锁定期间的旧测量。
        if (decision && decision.direction) {
          root.setAttribute('data-direction', decision.direction);
        }
        void root.offsetWidth;
        return measureCanvas();
      },
      applyLayout: function (decision) {
        renderDecision(decision);
        drawCanvas();
      },
      renderSource: function (decision) {
        renderDecision(decision);
      },
      onSettled: function (decision, measurement, preserved) {
        updatePreservedReadout(preserved);
        drawCanvas();
      },
      onDuplicateRejected: function (info) {
        transitionValue.textContent = '已忽略旋转期间的重复触发（seq ' + info.seq + '）';
      }
    }
  });
  adapter.setStep(step);
  adapter.setNote(note);
  renderStepIndicator();

  // ---- 步骤与输入：仅更新状态，绝不因旋转重建表单 ----
  btnStepPrev.addEventListener('click', function () {
    step = Math.max(1, step - 1);
    adapter.setStep(step);
    renderStepIndicator();
    updatePreservedReadout(adapter.getPreserved());
  });
  btnStepNext.addEventListener('click', function () {
    step = Math.min(3, step + 1);
    adapter.setStep(step);
    renderStepIndicator();
    updatePreservedReadout(adapter.getPreserved());
  });
  noteInput.addEventListener('input', function () {
    note = noteInput.value;
    adapter.setNote(note);
    noteEcho.textContent = note || '（暂无输入）';
    updatePreservedReadout(adapter.getPreserved());
  });

  // ---- 真实环境观测 + 降级模拟开关 ----
  function buildLiveObservation() {
    var orientation = window.screen && window.screen.orientation;
    var apiAvailable = !simApiUnsupported.checked &&
      !!(orientation && typeof orientation.type === 'string' && orientation.type);
    return {
      apiSupported: apiAvailable,
      locked: simLocked.checked,
      orientation: orientation
        ? { type: orientation.type || '', angle: orientation.angle || 0 }
        : { type: '', angle: 0 },
      viewport: { width: window.innerWidth, height: window.innerHeight },
      sizeChanged: true
    };
  }

  function runLiveTransition(delayMs) {
    return adapter.requestTransition(buildLiveObservation(), {
      delayMs: delayMs === undefined ? Core.TRANSITION_MS : delayMs
    });
  }

  simApiUnsupported.addEventListener('change', function () { runLiveTransition(); });
  simLocked.addEventListener('change', function () { runLiveTransition(); });

  window.addEventListener('orientationchange', function () {
    setTimeout(function () { runLiveTransition(Core.TRANSITION_MS); }, 80);
  });
  window.addEventListener('resize', function () {
    clearTimeout(resizeTimer);
    resizeTimer = setTimeout(handleResize, 120);
  });

  function handleResize() {
    var observation = buildLiveObservation();
    var decision = Core.classifyObservation(observation);
    var current = adapter.state.decision;
    if (!current || decision.direction !== current.direction || decision.source !== current.source) {
      adapter.requestTransition(observation, { delayMs: 120 });
    } else {
      adapter.remeasure();
    }
  }

  function flipOrientationType(type) {
    var flips = {
      'portrait-primary': { type: 'landscape-primary', angle: 90 },
      'portrait-secondary': { type: 'landscape-secondary', angle: 270 },
      'landscape-primary': { type: 'portrait-primary', angle: 0 },
      'landscape-secondary': { type: 'portrait-secondary', angle: 180 }
    };
    return flips[type] || null;
  }

  btnRotateOnce.addEventListener('click', function () {
    var observation = buildLiveObservation();
    var flipped = {
      apiSupported: observation.apiSupported,
      locked: observation.locked,
      viewport: { width: observation.viewport.height, height: observation.viewport.width },
      orientation: { type: observation.orientation.type, angle: observation.orientation.angle },
      sizeChanged: true
    };
    if (observation.apiSupported && !observation.locked) {
      var next = flipOrientationType(observation.orientation.type);
      if (next) flipped.orientation = next;
    }
    activeSampleId = null;
    markActiveChip(null);
    adapter.requestTransition(flipped, { delayMs: Core.TRANSITION_MS });
  });

  btnRemeasure.addEventListener('click', function () {
    adapter.remeasure();
  });

  // ---- 受控样例：从 Go 控制器加载并本地复算交叉校验 ----
  function markActiveChip(id) {
    Array.prototype.forEach.call(sampleList.querySelectorAll('.sample-chip'), function (chip) {
      chip.dataset.active = chip.dataset.id === id ? 'true' : 'false';
    });
  }

  function renderSampleChips() {
    sampleList.innerHTML = '';
    if (!samples.length) {
      sampleList.appendChild(el('span', 'muted', '暂无受控样例（控制器未连接？）'));
      return;
    }
    samples.forEach(function (sample) {
      var chip = el('button', 'sample-chip');
      chip.type = 'button';
      chip.dataset.id = sample.id;
      chip.appendChild(el('span', 'chip-name', sample.name));
      var expected = sample.expected || {};
      chip.appendChild(el('span', 'chip-meta',
        expected.direction + ' · ' + expected.source +
        (expected.sourceReason ? ' / ' + expected.sourceReason : '') +
        ' · ' + shortHash(sample.inputVersion)));
      chip.appendChild(el('span', 'chip-check', '待回放校验'));
      chip.addEventListener('click', function () { replaySample(sample, chip); });
      sampleList.appendChild(chip);
    });
  }

  function replaySample(sample, chip) {
    activeSampleId = sample.id;
    markActiveChip(sample.id);
    adapter.requestTransition(sample.observation, { delayMs: Core.TRANSITION_MS }).then(function (result) {
      if (!result.accepted) return;
      var local = Core.classifyObservation(sample.observation);
      var expected = sample.expected || {};
      var consistent = local.direction === expected.direction &&
        local.source === expected.source &&
        (local.sourceReason || '') === (expected.sourceReason || '') &&
        local.layoutMode === expected.layoutMode;
      var check = chip ? chip.querySelector('.chip-check') : null;
      if (check) {
        check.textContent = consistent ? '本地复算一致 ✓' : '本地复算不一致 ✗';
        check.style.color = consistent ? 'var(--ok)' : 'var(--err)';
      }
      if (!consistent) {
        labLog('⚠ 样例 ' + sample.id + ' 本地复算与控制器期望不一致');
      }
    });
  }

  function fetchSamples() {
    return apiJSON('/api/orientation/samples').then(function (data) {
      samples = data.samples || [];
      renderSampleChips();
      return samples;
    });
  }
  // ---- 控制器实验台：HTTP 辅助与日志渲染 ----
  function apiJSON(path, options) {
    options = options || {};
    var headers = Object.assign({ 'Accept': 'application/json' }, options.headers || {});
    return fetch(path, Object.assign({}, options, { headers: headers })).then(function (response) {
      return response.text().then(function (text) {
        var data = null;
        try { data = text ? JSON.parse(text) : null; } catch (parseErr) { data = { raw: text }; }
        if (!response.ok) {
          var error = new Error('HTTP ' + response.status + ' ' + path);
          error.status = response.status;
          error.data = data;
          throw error;
        }
        return data;
      });
    });
  }

  function escapeHtml(value) {
    return String(value == null ? '' : value).replace(/[&<>"']/g, function (ch) {
      return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[ch];
    });
  }

  function labLog(message) {
    var stamp = new Date().toLocaleTimeString('zh-CN', { hour12: false });
    labLines.push('[' + stamp + '] ' + message);
    if (labLines.length > 200) labLines.shift();
    labOutput.textContent = labLines.join('\n');
    labOutput.scrollTop = labOutput.scrollHeight;
  }

  function renderLogs(entries) {
    logTbody.innerHTML = '';
    if (!entries || !entries.length) {
      logTbody.innerHTML = '<tr><td colspan="5" class="muted">暂无日志</td></tr>';
      return;
    }
    entries.slice(-12).reverse().forEach(function (entry) {
      var row = document.createElement('tr');
      var locationCell = entry.errorLocation
        ? '<div class="log-loc">' + escapeHtml(entry.errorLocation) + '</div>' : '';
      var statusCell =
        '<span class="log-tag ' + escapeHtml(entry.status) + '">' + escapeHtml(entry.status) + '</span>' +
        (entry.errorCode ? ' <span class="mono">' + escapeHtml(entry.errorCode) + '</span>' : '') +
        locationCell;
      row.innerHTML =
        '<td class="mono">' + entry.seq + '</td>' +
        '<td>' + escapeHtml(entry.action) + '</td>' +
        '<td class="mono">' + escapeHtml(entry.recordId || '—') + '</td>' +
        '<td class="hash">' + escapeHtml(shortHash(entry.inputVersion)) + '</td>' +
        '<td>' + statusCell + '</td>';
      logTbody.appendChild(row);
    });
  }

  function refreshLogs() {
    return apiJSON('/api/orientation/logs').then(function (data) {
      renderLogs(data.entries || []);
    }).catch(function (error) {
      labLog('操作日志加载失败：' + error.message);
    });
  }

  // ---- 批量记录（固定记录 ID，便于重复验证归档与确认不可推翻） ----
  var BATCH_SCENARIOS = [
    { recordId: 'rec-portrait-api', sampleId: 'sample-portrait-api' },
    { recordId: 'rec-landscape-api', sampleId: 'sample-landscape-api' },
    { recordId: 'rec-rotation-locked', sampleId: 'sample-rotation-locked' },
    { recordId: 'rec-api-unsupported', sampleId: 'sample-api-unsupported-landscape' }
  ];

  function observationForSample(sampleId) {
    var sample = samples.filter(function (item) { return item.id === sampleId; })[0];
    return sample ? sample.observation : null;
  }

  function buildBatchPayload(batchId) {
    return {
      batchId: batchId,
      records: BATCH_SCENARIOS.map(function (item) {
        return { recordId: item.recordId, observation: observationForSample(item.sampleId) };
      }).filter(function (record) { return !!record.observation; })
    };
  }

  function labBatch(title) {
    var batchId = 'ui-batch-' + Date.now();
    labLog('=== ' + title + '（' + batchId + '）===');
    return apiJSON('/api/orientation/batch', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(buildBatchPayload(batchId))
    }).then(function (data) {
      labLog('整批输入版本：' + data.inputVersion);
      data.results.forEach(function (item) {
        if (item.blocked && item.confirmedDecision) {
          labLog('· ' + item.recordId + '：新变更被已确认决定拦截，确认版本 ' +
            shortHash(item.confirmedDecision.inputVersion) + ' 保持不变');
        } else if (item.ok && item.record && item.record.response) {
          var decision = item.record.response.decision;
          labLog('· ' + item.recordId + ' → ' + decision.direction + ' / ' + decision.source +
            (decision.sourceReason ? ' / ' + decision.sourceReason : '') +
            '（记录状态 ' + item.record.status + '）');
        } else {
          labLog('· ' + item.recordId + '：记录出错 ' +
            (item.error ? item.error.code + ' @ ' + item.error.location : 'unknown'));
        }
      });
      if (data.archived && data.archived.length) {
        data.archived.forEach(function (archive) {
          labLog('📦 旧结果已归档 ' + archive.id + '（' + archive.reason +
            '，' + archive.records.length + ' 条：' +
            archive.records.map(function (record) { return record.id; }).join(', ') + '）');
        });
      } else {
        labLog('本次没有被替换的旧结果（归档总数 ' + data.archiveTotal + '）');
      }
      return refreshLogs();
    }).catch(function (error) {
      labLog('批量处理失败：' + error.message);
    });
  }

  function doReconstruct() {
    return apiJSON('/api/orientation/logs/reconstruct?recordId=rec-error-demo')
      .then(function (recon) {
        labLog('=== 日志还原 rec-error-demo（来源对象已移除）===');
        labLog('found=' + recon.found + '，关联日志 ' + (recon.entries ? recon.entries.length : 0) + ' 条');
        labLog('还原输入版本：' + (recon.inputVersion || '（缺失）'));
        labLog('还原出错位置：' + (recon.errorLocation || '（无错误记录）') +
          (recon.errorCode ? ' [' + recon.errorCode + ' / 字段 ' + recon.errorField + ']' : ''));
        labLog('来源对象：' + (recon.sourceSampleId || '—') +
          '，目录中仍存在=' + recon.sourceExists);
        return refreshLogs();
      }).catch(function (error) {
        labLog('日志还原失败：' + error.message);
      });
  }

  labBatchBtn.addEventListener('click', function () { labBatch('首次批量处理 4 条记录'); });
  labBatchAgainBtn.addEventListener('click', function () { labBatch('再次批量：验证旧结果归档与确认不可推翻'); });
  labConfirmBtn.addEventListener('click', function () {
    apiJSON('/api/orientation/decisions/rec-portrait-api/confirm', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ note: 'UI 实验台确认' })
    }).then(function (data) {
      var decision = data.decision;
      labLog('=== 确认决定已冻结 ===');
      labLog('rec-portrait-api：' + decision.response.direction + ' / ' + decision.response.source +
        '，输入版本 ' + decision.inputVersion + '，审计日志 ' + decision.logId);
      return refreshLogs();
    }).catch(function (error) {
      labLog('确认失败：' + error.message + '（请先执行首次批量处理）');
    });
  });

  labErrorRemoveBtn.addEventListener('click', function () {
    labLog('=== 制造出错记录，然后移除来源样例 ===');
    var badObservation = {
      sampleId: 'sample-removal-probe',
      apiSupported: true,
      locked: false,
      orientation: { type: 'portrait-primary', angle: 0 },
      viewport: { width: 0, height: 844 },
      sizeChanged: false
    };
    apiJSON('/api/orientation/evaluate', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ recordId: 'rec-error-demo', observation: badObservation })
    }).then(function () {
      labLog('意外：非法视口输入被控制器接受');
    }).catch(function (error) {
      var fieldError = error.data && error.data.error ? error.data.error : null;
      labLog('预期出错：' + (fieldError
        ? fieldError.code + ' @ ' + fieldError.location + '（字段 ' + fieldError.field + '）'
        : error.message));
      return apiJSON('/api/orientation/samples/sample-removal-probe', { method: 'DELETE' })
        .then(function (removed) {
          labLog('来源对象已移除：' + removed.sampleId + '（移除日志 ' + removed.logEntry.id + '）');
          return doReconstruct();
        });
    }).then(function () {
      return refreshLogs();
    }).catch(function (error) {
      labLog('出错/移除流程异常：' + error.message);
    });
  });

  labReconstructBtn.addEventListener('click', function () { doReconstruct(); });
  labLogsBtn.addEventListener('click', function () {
    refreshLogs();
    labLog('已刷新操作日志列表');
  });
  labResetBtn.addEventListener('click', function () {
    apiJSON('/api/orientation/reset', { method: 'POST' }).then(function (data) {
      labLines = [];
      labLog('控制器已重置：恢复 ' + data.samples + ' 个受控样例；记录、归档、决定与日志已清空。');
      return fetchSamples();
    }).then(function () {
      return refreshLogs();
    }).catch(function (error) {
      labLog('重置失败：' + error.message);
    });
  });

  // ---- 启动 ----
  function init() {
    labLog('本地演示页已加载：方向适配器仅作用于本页面。');
    apiJSON('/api/health').then(function (health) {
      controllerStatus.textContent = '控制器已连接 · ' + health.name;
      controllerStatus.className = 'pill pill-ok';
    }).catch(function () {
      controllerStatus.textContent = '控制器未连接（本地适配器仍可独立演示）';
      controllerStatus.className = 'pill pill-err';
    });
    fetchSamples().catch(function (error) {
      sampleList.innerHTML = '';
      sampleList.appendChild(el('span', 'muted',
        '受控样例加载失败：' + error.message + '（请运行 bash scripts/verify.sh 或 go run ./cmd/orientation-controller）'));
    });
    refreshLogs().catch(function () {});
    adapter.requestTransition(buildLiveObservation(), { delayMs: 0 });
  }

  init();
})();

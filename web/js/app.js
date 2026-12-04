// UI controller for the font-flicker detector.

import { ApiClient } from './api-client.js';
import { FontFlickerDetector } from './detector.js';
import { STRATEGIES, summarizeRollup } from './diagnostics.js';

const api = new ApiClient();
const detector = new FontFlickerDetector({ api });

const state = {
  strategy: 'swap',
  sim: '',
  dirtyOnly: false,
  selectedRegion: '',
  resources: [],
};

const REGION_DEFS = [
  { id: 'region-latin', selector: '#region-latin', text: 'The quick brown fox jumps', fallbackFamily: 'serif' },
  { id: 'region-cjk', selector: '#region-cjk', text: '中文字体闪烁检测样例', fallbackFamily: 'serif' },
  { id: 'region-mixed', selector: '#region-mixed', text: 'Mixed 混排 Layout 位移', fallbackFamily: 'monospace' },
];

const SCENARIOS = [
  { id: '', label: '正常加载' },
  { id: 'missing', label: '字体缺失 (404)' },
  { id: 'timeout', label: '加载超时' },
  { id: 'jitter', label: '超时后重发' },
];

function buildResource(fontId, family, sim) {
  const params = sim ? `?sim=${encodeURIComponent(sim)}` : '';
  return {
    id: `${fontId}-${sim || 'ok'}`,
    family,
    url: `/api/fonts/${fontId}/raw${params}`,
    format: 'truetype',
  };
}

function regionElements() {
  return REGION_DEFS.map((def) => ({
    ...def,
    element: document.querySelector(def.selector),
  }));
}

function dirtyRectsForSelection(regions) {
  if (!state.dirtyOnly) return null;
  const target = regions.find((region) => region.id === state.selectedRegion);
  if (!target) return null;
  const rect = target.element.getBoundingClientRect();
  return [{ x: rect.left, y: rect.top, width: rect.width, height: rect.height }];
}

async function runDetection() {
  setStatus('running', '检测进行中…');
  const fontId = document.querySelector('#font-choice').value;
  const family = document.querySelector('#font-choice option:checked').dataset.family;
  const resource = buildResource(fontId, family, state.sim);

  await api.createResource(resource).catch((error) => {
    if (error.status !== 409) throw error;
  });

  const regions = regionElements();
  try {
    const result = await detector.detect(resource, {
      strategy: state.strategy,
      regions,
      timeoutMs: Number(document.querySelector('#timeout-ms').value),
      dirtyRects: dirtyRectsForSelection(regions),
    });
    renderResults(result);
    setStatus('ok', `检测完成：重算区域 ${result.regionIds.join(', ') || '无（均已确认）'}`);
  } catch (error) {
    setStatus('error', `检测失败：${error.message}`);
  }
}

function renderResults() {
  const tbody = document.querySelector('#measurements tbody');
  tbody.innerHTML = '';
  for (const measurement of detector.measurements) {
    const tr = document.createElement('tr');
    tr.innerHTML = `
      <td>${measurement.regionId}</td>
      <td>${measurement.strategy}</td>
      <td><span class="diag diag-${measurement.diagnostic}">${diagnosticLabel(measurement.diagnostic)}</span></td>
      <td class="num">${measurement.layout.maxShift}</td>
      <td class="num">${measurement.layout.shiftedGlyphs}</td>
      <td class="num">${measurement.readability.missingChars}</td>
      <td class="num">${measurement.readability.inkDelta}</td>
      <td>${measurement.confirmed ? '✅ 已确认' : '<button data-confirm="' + measurement.id + '">确认</button>'}</td>
    `;
    tbody.appendChild(tr);
  }
  const rollup = summarizeRollup(detector.measurements);
  document.querySelector('#rollup').textContent = JSON.stringify(rollup, null, 2);
  document.querySelectorAll('[data-confirm]').forEach((button) => {
    button.addEventListener('click', async () => {
      await detector.confirm(button.dataset.confirm);
      renderResults();
    });
  });
}

function diagnosticLabel(code) {
  return {
    ok: '正常',
    'missing-font': '字体缺失',
    timeout: '加载超时',
    'missing-glyph': '字符缺字',
  }[code] || code;
}

function setStatus(kind, message) {
  const el = document.querySelector('#status');
  el.className = `status ${kind}`;
  el.textContent = message;
}

async function loadSteps() {
  const payload = await api.listSteps();
  const tbody = document.querySelector('#steps tbody');
  tbody.innerHTML = '';
  for (const step of payload.steps) {
    const tr = document.createElement('tr');
    tr.innerHTML = `
      <td>${step.runId}</td>
      <td>${step.stepKey}</td>
      <td><span class="diag ${step.status === 'success' ? 'diag-ok' : 'diag-timeout'}">${step.status}</span></td>
      <td class="num">${step.attempt}</td>
      <td class="num">${step.durationMs}</td>
      <td>${step.errorCode || '—'}</td>
    `;
    tbody.appendChild(tr);
  }
}

async function runRetryEndpoint() {
  const token = document.querySelector('#retry-token').value || `token-${Date.now()}`;
  const timeoutMs = Number(document.querySelector('#retry-timeout').value);
  setStatus('running', '调用 Go 超时重发端点…');
  try {
    const first = await api.timeoutRetry({ token, timeoutMs }).catch((error) => ({ timedOut: error }));
    const second = await api.timeoutRetry({ token, timeoutMs });
    document.querySelector('#retry-output').textContent = JSON.stringify({
      firstAttempt: first.timedOut ? { diagnostic: 'timeout', message: first.timedOut.message } : first,
      resend: second,
    }, null, 2);
    setStatus('ok', '首次超时，带相同 token 重发成功');
  } catch (error) {
    setStatus('error', `重发端点失败：${error.message}`);
  }
}

async function softDeleteFont() {
  const fontId = document.querySelector('#font-choice').value;
  const family = document.querySelector('#font-choice option:checked').dataset.family;
  const resource = buildResource(fontId, family, state.sim);
  try {
    await api.deleteResource(resource.id);
    setStatus('ok', `字体 ${resource.id} 已软删除；历史测量记录保留，可在下方核对`);
  } catch (error) {
    setStatus('error', `删除失败：${error.message}`);
  }
  await refreshDeletedResources();
}

async function refreshDeletedResources() {
  const payload = await api.listResources(true);
  const deleted = payload.resources.filter((resource) => !resource.active);
  document.querySelector('#deleted-output').textContent = JSON.stringify(deleted, null, 2);
}

function bindControls() {
  const strategySelect = document.querySelector('#strategy');
  STRATEGIES.forEach((value) => {
    const option = document.createElement('option');
    option.value = value;
    option.textContent = value;
    strategySelect.appendChild(option);
  });
  strategySelect.addEventListener('change', () => {
    state.strategy = strategySelect.value;
  });

  const simSelect = document.querySelector('#simulation');
  SCENARIOS.forEach((scenario) => {
    const option = document.createElement('option');
    option.value = scenario.id;
    option.textContent = scenario.label;
    simSelect.appendChild(option);
  });
  simSelect.addEventListener('change', () => { state.sim = simSelect.value; });

  REGION_DEFS.forEach((def) => {
    const option = document.createElement('option');
    option.value = def.id;
    option.textContent = def.id;
    document.querySelector('#region-filter').appendChild(option);
  });
  document.querySelector('#region-filter').addEventListener('change', (event) => {
    state.selectedRegion = event.target.value;
  });
  document.querySelector('#incremental-toggle').addEventListener('change', (event) => {
    state.dirtyOnly = event.target.checked;
  });

  document.querySelector('#run-detection').addEventListener('click', runDetection);
  document.querySelector('#load-steps').addEventListener('click', loadSteps);
  document.querySelector('#run-retry-endpoint').addEventListener('click', runRetryEndpoint);
  document.querySelector('#delete-font').addEventListener('click', softDeleteFont);
}

async function bootstrap() {
  bindControls();
  try {
    const payload = await api.listMeasurements();
    detector.hydrate(payload.measurements);
    renderResults();
  } catch (error) {
    setStatus('error', `装载历史记录失败：${error.message}`);
  }
  await refreshDeletedResources();
}

bootstrap();

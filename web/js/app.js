// 应用装配：取样例、视图切换、订阅式重渲染。

import { detectAllSupport, readRealEnv, createSimulation } from './core/env.js';
import {
  fetchHistory, fetchSample, listSelections,
} from './core/api.js';
import {
  getState, loadLocked, setBizId, setEnv, setHistory, setSampleResult,
  subscribe,
} from './core/state.js';
import { renderConditions } from './ui/conditions.js';
import { renderSimulation } from './ui/simulation.js';
import { renderQueryPanel, runValidation } from './ui/builder.js';
import { renderMatrix } from './ui/matrix.js';
import { renderHistory } from './ui/history.js';

function renderStatusPill() {
  const pill = document.getElementById('sample-status');
  const { sampleStatus, statusMessage, sample } = getState();
  const map = {
    idle: ['', ''],
    loading: ['loading', '取样例中…'],
    ok: ['ok', `已载入修订 #${sample?.revision ?? ''}`],
    empty: ['empty', `无记录：${statusMessage}`],
    failure: ['failure', `接口失败：${statusMessage}`],
  };
  const [cls, text] = map[sampleStatus] || ['', ''];
  pill.className = `status-pill ${cls}`;
  pill.textContent = text;
}

function renderAll() {
  renderStatusPill();
  renderConditions();
  renderSimulation();
  renderQueryPanel();
  renderMatrix();
  renderHistory();
}

async function loadSample() {
  const state = getState();
  state.sampleStatus = 'loading';
  renderStatusPill();
  const result = await fetchSample(state.bizId);
  setSampleResult(result);
  const history = await fetchHistory(state.bizId);
  setHistory(history);
  const selections = await listSelections(state.bizId);
  loadLocked(selections);
}

function bindEvents() {
  const input = document.getElementById('biz-input');
  input.addEventListener('change', () => setBizId(input.value.trim()));
  document.getElementById('load-btn').addEventListener('click', loadSample);
  document.getElementById('validate-btn').addEventListener('click', runValidation);
  document.getElementById('save-btn').addEventListener('click', async () => {
    // 保存前验证最终查询语法；通过后跳到矩阵选择要锁定的组件版本。
    await runValidation();
    if (getState().validation.status !== 'ok') {
      alert('语法校验未通过，无法保存，请修正条件后重试。');
      return;
    }
    document.querySelector('.tab[data-view="matrix"]').click();
  });

  document.querySelectorAll('.tab').forEach((tab) => {
    tab.addEventListener('click', () => {
      document.querySelectorAll('.tab').forEach((t) => t.classList.remove('active'));
      document.querySelectorAll('.view').forEach((v) => v.classList.remove('active'));
      tab.classList.add('active');
      document.getElementById(`view-${tab.dataset.view}`).classList.add('active');
      renderAll();
    });
  });

  const drawer = document.getElementById('history-drawer');
  document.getElementById('history-btn').addEventListener('click', () => {
    renderHistory();
    drawer.classList.remove('hidden');
  });
  document.getElementById('history-close').addEventListener('click', () => drawer.classList.add('hidden'));

  // 真实环境变化（旋转屏幕、窗口缩放）时同样重算。
  window.addEventListener('resize', () => {
    getState().realEnv = readRealEnv();
    renderAll();
  });
  window.addEventListener('orientationchange', () => setTimeout(renderAll, 120));
}

function bootstrap() {
  setEnv({
    realEnv: readRealEnv(),
    simulation: createSimulation(),
    support: detectAllSupport(),
  });
  bindEvents();
  subscribe(renderAll);
  renderAll();
  loadSample();
}

bootstrap();

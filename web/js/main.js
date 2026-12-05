import { renderInterface } from './render-shell.js';
import { renderWizard } from './render-wizard.js';
import { subscribe, state } from './store.js';
import {
  applySuggestion, cancelMigration, closeModal, confirmMigration,
  executeMigration, fetchSample, goStep, openLegacyEntry, refreshState,
  rescan, resetDemo, runEchoDrill, setInjectFailure, setManualOverride,
  showModal, writeLegacyEntry,
} from './actions.js';

const SKIP_WIZARD = new Set(['toast', 'history', 'sample', 'validation', 'legacy', 'service']);

function renderAll(reason = 'state') {
  renderInterface(state);
  if (!SKIP_WIZARD.has(reason)) renderWizard(state);
}

function bindStepRail() {
  for (const button of document.querySelectorAll('.step')) {
    button.addEventListener('click', () => goStep(Number(button.dataset.step)));
  }
}

function bindDelegatedActions() {
  const root = document.getElementById('wizard-body');
  root?.addEventListener('click', (event) => {
    const button = event.target.closest('[data-action]');
    if (!button) return;
    const action = button.dataset.action;
    if (action === 'rescan') rescan();
    else if (action === 'to-preview') goStep(2);
    else if (action === 'back-scan') goStep(1);
    else if (action === 'back-preview') goStep(2);
    else if (action === 'execute') executeMigration();
    else if (action === 'execute-fail') executeMigration({ forceFailure: true });
    else if (action === 'retry') executeMigration({ retry: true });
    else if (action === 'cancel') cancelMigration();
    else if (action === 'confirm') confirmMigration();
    else if (action === 'legacy-view') openLegacyEntry();
    else if (action === 'legacy-write') writeLegacyEntry();
    else if (action === 'reset') resetDemo();
    else if (action === 'use-suggestion') {
      applySuggestion(button.dataset.manualKind, button.dataset.manualId, button.dataset.suggestion);
    }
  });

  root?.addEventListener('input', (event) => {
    const input = event.target.closest('.manual-input');
    if (!input) return;
    setManualOverride(input.dataset.manualKind, input.dataset.manualId, input.value);
  });

  root?.addEventListener('change', (event) => {
    if (event.target.id === 'inject-failure') setInjectFailure(event.target.checked);
  });
}

function bindRail() {
  document.getElementById('guard-btn')?.addEventListener('click', openLegacyEntry);
  document.getElementById('sample-btn')?.addEventListener('click', () => fetchSample(true));
  document.getElementById('sample-echo-btn')?.addEventListener('click', runEchoDrill);
}

function bindModal() {
  document.getElementById('modal-close')?.addEventListener('click', closeModal);
  const backdrop = document.getElementById('modal');
  backdrop?.addEventListener('click', (event) => {
    if (event.target === backdrop) closeModal();
  });
  document.addEventListener('keydown', (event) => {
    if (event.key === 'Escape') closeModal();
  });
  document.getElementById('modal-body')?.addEventListener('click', (event) => {
    const button = event.target.closest('[data-action="legacy-write"]');
    if (button) writeLegacyEntry();
  });
}

async function bootstrap() {
  bindStepRail();
  bindDelegatedActions();
  bindRail();
  bindModal();
  subscribe(renderAll);
  renderAll('state');
  await refreshState({ silent: true });
  renderAll('state');
  fetchSample(false);
  if (!state.serviceOK) {
    showModal({
      kicker: 'LOCAL SERVICE',
      title: '本地 Go 服务未连接',
      body: '<p>请确认服务已启动：</p><code>go run . -addr 127.0.0.1:18023</code><p>页面会继续重试读取迁移状态。</p>',
      primary: '知道了',
    });
  }
}

bootstrap();

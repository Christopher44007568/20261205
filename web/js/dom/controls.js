// DOM bindings for the editor form. Every listener is registered through the
// active EditorSession so teardown reclaims them all.

import { clonePolicy, SCENARIOS } from '../core/policy.js';

const numberFields = new Set(['width', 'offset', 'opacity', 'contrastMin']);

export function bindControls({
  session,
  state,
  onDraftChange,
  onScenarioChange,
  onForcedToggle,
  onSystemForcedChange,
  onApply,
  onReset,
  onImport,
  onExport,
  onClose,
}) {
  syncForm(state.draft, state.scenario);

  session.on(document.getElementById('policy-name'), 'input', (event) => {
    const draft = clonePolicy(state.draft);
    draft.name = event.target.value;
    onDraftChange(draft);
  });

  for (const field of document.querySelectorAll('[data-ring-field]')) {
    const key = field.dataset.ringField;
    session.on(field, 'input', () => {
      const draft = clonePolicy(state.draft);
      const ring = draft[state.scenario];
      ring[key] = numberFields.has(key) ? Number(field.value) : field.value;
      onDraftChange(draft);
      updateOutputs(state.scenario, draft);
    });
  }

  for (const button of document.querySelectorAll('.scenario-btn')) {
    session.on(button, 'click', () => {
      const scenario = button.dataset.scenario;
      if (!SCENARIOS.includes(scenario)) return;
      for (const other of document.querySelectorAll('.scenario-btn')) {
        other.setAttribute('aria-pressed', String(other === button));
      }
      syncForm(state.draft, scenario);
      onScenarioChange(scenario);
    });
  }

  const forcedToggle = document.getElementById('forced-toggle');
  forcedToggle.checked = state.forced;
  session.on(forcedToggle, 'change', () => onForcedToggle(forcedToggle.checked));

  // Track the real OS setting; change events fire only while the session lives.
  const forcedQuery = window.matchMedia('(forced-colors: active)');
  session.trackMedia(forcedQuery, onSystemForcedChange);

  session.on(document.getElementById('apply-btn'), 'click', onApply);
  session.on(document.getElementById('reset-btn'), 'click', onReset);
  session.on(document.getElementById('import-btn'), 'click', () => {
    onImport(document.getElementById('import-text').value);
  });
  session.on(document.getElementById('copy-export-btn'), 'click', onExport);
  session.on(document.getElementById('close-session-btn'), 'click', onClose);

  // Keep nested/custom controls genuinely operable: chip responds to keyboard.
  const chip = document.getElementById('custom-chip');
  session.on(chip, 'keydown', (event) => {
    if (event.key === 'Enter' || event.key === ' ') {
      event.preventDefault();
      chip.classList.toggle('activated');
      chip.textContent = chip.classList.contains('activated')
        ? '自定义 chip 已激活 ✓'
        : '自定义 chip（Enter/Space 触发）';
    }
  });
  session.on(chip, 'click', () => chip.focus());

  // Recompute after scroll because clipping and occlusion geometry change.
  const scrollBox = document.getElementById('scroll-box');
  session.on(scrollBox, 'scroll', () => onScenarioChange(state.scenario));
}

function syncForm(policy, scenario) {
  document.getElementById('policy-name').value = policy.name;
  const ring = policy[scenario];
  for (const field of document.querySelectorAll('[data-ring-field]')) {
    field.value = ring[field.dataset.ringField];
  }
  document.getElementById('ring-color-text').textContent = ring.color;
  updateOutputs(scenario, policy);
}

function updateOutputs(scenario, policy) {
  const ring = policy[scenario];
  for (const output of document.querySelectorAll('[data-ring-output]')) {
    output.textContent = ring[output.dataset.ringOutput];
  }
  const colorText = document.getElementById('ring-color-text');
  if (colorText) colorText.textContent = ring.color;
}

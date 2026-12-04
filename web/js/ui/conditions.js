// 条件编辑器：五类特性条件的增删改。

import { FEATURES } from '../core/match.js';
import {
  addCondition, getState, removeCondition, updateCondition,
} from '../core/state.js';

const el = () => document.getElementById('condition-editor');

function featureOptions() {
  return Object.entries(FEATURES)
    .map(([name, def]) => `<option value="${name}">${def.label} (${name})</option>`)
    .join('');
}

export function renderConditions() {
  const { conditions, support } = getState();
  const rows = conditions.map((c) => {
    const unsupported = support[c.feature] === false;
    const def = FEATURES[c.feature];
    const valCell = def.kind === 'enum'
      ? `<select data-role="value">${def.values
          .map((v) => `<option value="${v}" ${v === c.value ? 'selected' : ''}>${v}</option>`)
          .join('')}</select>`
      : `<select data-role="op">
          ${[':', '>=', '<=', '>', '<'].map((op) =>
            `<option value="${op}" ${op === c.op ? 'selected' : ''}>${op}</option>`).join('')}
        </select>
        <input data-role="value" type="text" value="${c.value}" placeholder="600px" />`;
    return `
      <div class="condition-row" data-id="${c.id}">
        <div>
          <select data-role="feature">
            ${Object.entries(FEATURES).map(([name, d]) =>
              `<option value="${name}" ${name === c.feature ? 'selected' : ''}>${d.label}</option>`).join('')}
          </select>
          <span class="support-tag ${unsupported ? 'no' : 'yes'}">
            ${unsupported ? '不支持·回退' : '支持'}
          </span>
        </div>
        ${valCell}
        <button data-role="remove">删除</button>
      </div>`;
  }).join('');

  el().innerHTML = `
    ${rows}
    <div class="add-row">
      <select data-role="new-feature">${featureOptions()}</select>
      <button data-role="add">添加条件</button>
    </div>`;

  el().querySelector('[data-role="add"]').addEventListener('click', () => {
    const feature = el().querySelector('[data-role="new-feature"]').value;
    const def = FEATURES[feature];
    const op = def.kind === 'enum' ? ':' : '>=';
    const value = def.kind === 'enum' ? def.values[0] : '600px';
    addCondition(feature, op, value);
  });

  el().querySelectorAll('.condition-row').forEach((row) => {
    const id = row.dataset.id;
    const condition = conditions.find((c) => c.id === id);
    row.querySelector('[data-role="feature"]').addEventListener('change', (e) => {
      const feature = e.target.value;
      const def = FEATURES[feature];
      updateCondition(id, {
        feature,
        op: def.kind === 'enum' ? ':' : '>=',
        value: def.kind === 'enum' ? def.values[0] : condition.value || '600px',
      });
    });
    row.querySelector('[data-role="value"]').addEventListener('change', (e) => {
      updateCondition(id, { value: e.target.value.trim() });
    });
    const opInput = row.querySelector('[data-role="op"]');
    if (opInput) opInput.addEventListener('change', (e) => updateCondition(id, { op: e.target.value }));
    row.querySelector('[data-role="remove"]').addEventListener('click', () => removeCondition(id));
  });
}

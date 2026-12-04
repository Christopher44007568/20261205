// 组件版本矩阵：实时展示每个变体在当前生效环境下的命中状态。

import { conditionText, evaluateQuery, parseVariantQuery } from '../core/match.js';
import { effectiveEnv } from '../core/env.js';
import {
  confirmSelection, releaseSelection,
} from '../core/api.js';
import {
  currentQueryText, getState, lockSelection, replaceConditions, unlockSelection,
} from '../core/state.js';

function describeHit(orResults) {
  // 冲突条件下展示“实际命中组合”：列出每个 OR 分支里真正命中的条件。
  return orResults.map((r, idx) => {
    const head = orResults.length > 1 ? `分支${idx + 1}：` : '';
    if (r.hits.length === 0 && r.unsupported.length === 0) {
      return `${head}无条件命中（空查询即基础版本）`;
    }
    const hitText = r.hits.map((c) => conditionText(c)).join(' AND ') || '—';
    const missText = r.misses.map((c) => conditionText(c)).join(' AND ');
    const unsupText = r.unsupported.map((c) => conditionText(c)).join(' AND ');
    return `${head}命中 [${hitText}]`
      + (missText ? `；未命中 [${missText}]` : '')
      + (unsupText ? `；不支持待回退 [${unsupText}]` : '');
  }).join(' ｜ ');
}

async function onConfirm(component, variant) {
  const { bizId } = getState();
  const query = variant.query || currentQueryText();
  if (!query) {
    alert('该变体是无条件的基础版本，没有可保存的媒体查询，请在构建器中先组合条件。');
    return;
  }
  const result = await confirmSelection({
    bizId, componentId: component.id, query, label: variant.label,
  });
  if (result.ok) {
    lockSelection(component.id, result.selection);
  } else if (result.status === 409) {
    alert(`该组件的选择已确认锁定，不能反向改写。\n${result.message}\n如需更改请先解锁。`);
  } else {
    alert(`保存失败：${result.message}`);
  }
}

async function onRelease(componentId) {
  const { bizId } = getState();
  const res = await releaseSelection(bizId, componentId);
  if (res.ok) unlockSelection(componentId);
}

function loadVariantIntoBuilder(variant) {
  // 矩阵 -> 构建器反向同步；已确认锁定的查询不会被这里改写（锁定独立存储）。
  const { or } = parseVariantQuery(variant.query);
  const first = or[0] || [];
  replaceConditions(first.map((c) => ({ ...c, enabled: true })));
}

export function renderMatrix() {
  const { sample, realEnv, simulation, support, locked } = getState();
  const root = document.getElementById('component-matrix');
  if (!sample) {
    root.innerHTML = '<p class="hint">尚未载入样例，请先在顶部输入业务编号并取样例。</p>';
    renderLocked();
    return;
  }
  const env = effectiveEnv(realEnv, simulation);

  root.innerHTML = sample.components.map((component) => {
    const lock = locked[component.id];
    const variants = component.variants.map((variant) => {
      const result = variant.query
        ? evaluateQuery(variant.query, env, support)
        : { fullHit: true, fallback: false, orResults: [{ hits: [], misses: [], unsupported: [] }] };
      const cls = result.fullHit ? 'hit' : result.fallback ? 'fallback' : 'partial';
      const badge = result.fullHit ? '命中' : result.fallback ? '回退' : '未命中';
      // 已确认选择按组件锁定：该组件下展示锁标记，不要求查询文本逐字相等。
      const isLocked = !!lock;
      return `
        <div class="variant ${cls} ${isLocked ? 'locked' : ''}">
          <div>
            <strong>${variant.label}</strong>
            ${isLocked ? '<span class="badge lock">已确认锁定</span>' : ''}
            <div><code>${variant.query || '（基础版本，无条件）'}</code></div>
            <div class="hit-combo">实际命中组合：${describeHit(result.orResults)}</div>
          </div>
          <div class="actions" style="margin:0">
            <span class="badge ${cls}">${badge}</span>
            <button data-action="load" data-variant="${variant.id}">载入构建器</button>
            <button class="primary" data-action="confirm" data-variant="${variant.id}">确认</button>
          </div>
        </div>`;
    }).join('');
    return `
      <div class="component-card">
        <h3>${component.name} <code>${component.id}</code>
          ${lock ? `<button data-action="release" data-component="${component.id}">解锁已确认选择</button>` : ''}
        </h3>
        ${variants}
      </div>`;
  }).join('');

  root.querySelectorAll('[data-action="load"]').forEach((btn) => {
    btn.addEventListener('click', () => {
      const variant = findVariant(btn.dataset.variant);
      if (variant) loadVariantIntoBuilder(variant);
    });
  });
  root.querySelectorAll('[data-action="confirm"]').forEach((btn) => {
    btn.addEventListener('click', () => {
      const found = findComponentVariant(btn.dataset.variant);
      if (found) onConfirm(found.component, found.variant);
    });
  });
  root.querySelectorAll('[data-action="release"]').forEach((btn) => {
    btn.addEventListener('click', () => onRelease(btn.dataset.component));
  });
  renderLocked();
}

function findVariant(variantId) {
  const found = findComponentVariant(variantId);
  return found ? found.variant : null;
}

function findComponentVariant(variantId) {
  const { sample } = getState();
  for (const component of sample.components) {
    const variant = component.variants.find((v) => v.id === variantId);
    if (variant) return { component, variant };
  }
  return null;
}

export function renderLocked() {
  const { locked } = getState();
  const root = document.getElementById('locked-list');
  const items = Object.values(locked);
  if (items.length === 0) {
    root.innerHTML = '<p class="hint">暂无已确认选择。确认后的选择会被锁定，矩阵反向同步不会改写它。</p>';
    return;
  }
  root.innerHTML = items.map((sel) => `
    <div class="revision-item">
      <strong>${sel.label}</strong>
      <div><code>${sel.query}</code></div>
      <div class="hint">组件 ${sel.componentId}，确认于 ${new Date(sel.confirmedAt).toLocaleString()}</div>
    </div>`).join('');
}

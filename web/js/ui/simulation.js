// 模拟面板：覆盖方向、指针、悬停与宽度，并展示特性支持情况。

import { getState, patchSimulation, resetSimulation } from '../core/state.js';
import { FEATURES } from '../core/match.js';

export function renderSimulation() {
  const { simulation, support, realEnv } = getState();
  const panel = document.getElementById('simulation-panel');

  const simField = (key, label, options, unit) => `
    <div class="sim-card">
      <h3>${label}
        <span class="support-tag ${support[key] === false ? 'no' : 'yes'}">
          ${support[key] === false ? '浏览器不支持·回退' : '浏览器支持'}
        </span>
      </h3>
      <label>真实环境：${realEnv ? realEnv[key] ?? '—' : '—'}${unit ? ` ${unit}` : ''}</label>
      <label>模拟值（留空 = 跟随真实环境）
        ${options
          ? `<select data-sim="${key}">
               <option value="">跟随真实环境</option>
               ${options.map((o) => `<option value="${o}" ${simulation[key] === o ? 'selected' : ''}>${o}</option>`).join('')}
             </select>`
          : `<input data-sim="${key}" type="number" placeholder="如 375"
               value="${simulation[key] ?? ''}" />`}
      </label>
    </div>`;

  panel.innerHTML = `
    <div class="sim-grid">
      ${simField('orientation', '方向 orientation', FEATURES.orientation.values)}
      ${simField('pointer', '指针 pointer', FEATURES.pointer.values)}
      ${simField('any-pointer', '任意指针 any-pointer', FEATURES['any-pointer'].values)}
      ${simField('hover', '悬停 hover', FEATURES.hover.values)}
      ${simField('widthPx', '视口宽度', null, 'px')}
    </div>
    <div class="actions">
      <button data-role="reset-sim">清除全部模拟</button>
    </div>`;

  panel.querySelectorAll('[data-sim]').forEach((input) => {
    input.addEventListener('change', () => {
      const key = input.dataset.sim;
      const raw = input.value;
      const value = key === 'widthPx' ? (raw === '' ? null : Number(raw)) : raw;
      // 用户启用方向或指针模拟后，状态更新触发组件版本重算。
      patchSimulation({ [key]: value });
    });
  });
  panel.querySelector('[data-role="reset-sim"]').addEventListener('click', resetSimulation);
}

import {
  allCategories, categoryCounts, codeChip, computeCounts, esc, kindChip,
  kindMeta, mappingHtml, targetChip,
} from './format.js';
import { renderStep3, renderStep4 } from './render-execution.js';

const STEP_META = {
  1: {
    kicker: 'STEP 01 · INVENTORY', title: '扫描遗留语言代码',
    subtitle: '先确认旧 locale、地区别名、资源文件名与偏好四类来源的规模与可映射程度。',
  },
  2: {
    kicker: 'STEP 02 · PREFLIGHT', title: '映射预检与人工清单',
    subtitle: '四类目标独立映射。无法自动迁移的项目必须先在这里逐项指定新代码。',
  },
  3: {
    kicker: 'STEP 03 · ATOMIC TRANSACTION', title: '原子执行迁移',
    subtitle: '全部映射校验通过后才写入；任一失败会整批回滚，不留下新旧代码混用。',
  },
  4: {
    kicker: 'STEP 04 · CONFIRM & GUARD', title: '确认并锁定旧入口',
    subtitle: '确认新代码生效，并检查旧入口已切换为仅迁移提示的只读界面。',
  },
};

export function renderWizard(state) {
  const meta = STEP_META[state.step] || STEP_META[1];
  setText('wizard-kicker', meta.kicker);
  setText('wizard-title', meta.title);
  setText('wizard-subtitle', meta.subtitle);

  const badge = document.getElementById('wizard-badge');
  if (badge) {
    badge.className = 'wizard-badge';
    if (state.step === 2) {
      const pending = state.counts?.unresolved || 0;
      badge.textContent = pending > 0 ? `${pending} 项待指定` : '可执行';
      if (pending > 0) badge.classList.add('is-warn');
      else badge.classList.add('is-ok');
    } else if (state.step === 3) {
      const map = {
        idle: '待执行', running: '事务进行中', rolled_back: '已回滚', committed: '已提交',
      };
      badge.textContent = map[state.execution.status] || '待执行';
      if (state.execution.status === 'rolled_back') badge.classList.add('is-warn');
      if (state.execution.status === 'committed') badge.classList.add('is-ok');
    } else if (state.step === 4) {
      badge.textContent = state.confirmation?.confirmed ? '已确认' : '待确认';
      if (state.confirmation?.confirmed) badge.classList.add('is-ok');
    } else {
      badge.textContent = state.snapshot?.phase === 'migrated' ? '已迁移' : '只读';
      if (state.snapshot?.phase === 'migrated') badge.classList.add('is-ok');
    }
  }

  const body = document.getElementById('wizard-body');
  if (!body) return;
  if (state.step === 1) body.innerHTML = renderStep1(state);
  else if (state.step === 2) body.innerHTML = renderStep2(state);
  else if (state.step === 3) body.innerHTML = renderStep3(state);
  else body.innerHTML = renderStep4(state);

  const foot = document.getElementById('wizard-foot-note');
  if (foot) {
    const notes = {
      1: '扫描不会写入资源或偏好。revision 保持原值。',
      2: '预检只读；未全部指定或存在非法映射时，执行按钮保持禁用。',
      3: '原子事务：任一映射失败则整批回滚，revision 与旧偏好保持不变。',
      4: '确认后旧入口只返回迁移提示；迟到的迁移响应只进入历史，不覆盖确认。',
    };
    foot.textContent = notes[state.step];
  }
}

function renderStep1(state) {
  const categories = allCategories(state.snapshot, state.plan);
  const counts = state.counts || computeCounts(categories);
  if (!categories.length) {
    return `<div class="callout info"><span class="callout-icon">…</span><div class="callout-copy"><strong>正在读取本地迁移清单</strong><p>Go 服务会返回固定的样例数据。</p></div></div>`;
  }
  const migrated = state.snapshot?.phase === 'migrated';
  return `
    <div class="callout ${migrated ? 'ok' : 'info'}">
      <span class="callout-icon">${migrated ? '✓' : 'IA'}</span>
      <div class="callout-copy">
        <strong>${migrated ? '新代码已生效，清单保留用于审计' : `扫描完成 · revision ${esc(state.snapshot?.revision ?? 0)}`}</strong>
        <p>共 ${counts.total} 条记录，分属 ${categories.length} 个独立类别。自动映射 ${counts.auto} 项，${counts.unresolved} 项无法自动迁移。</p>
      </div>
    </div>
    <div class="category-grid">
      ${categories.map((category) => categoryCard(category, migrated)).join('')}
    </div>
    <div class="callout info">
      <span class="callout-icon">⇄</span>
      <div class="callout-copy">
        <strong>四类映射彼此独立</strong>
        <p>旧 locale 标识、地区别名、资源文件名与已保存偏好分别生成目标值。执行前不会改动任何文件或偏好。</p>
      </div>
    </div>
    <div class="actions actions-between">
      <button class="btn btn-ghost" type="button" data-action="rescan">重新扫描</button>
      <button class="btn btn-primary" type="button" data-action="to-preview"${migrated ? ' disabled' : ''}>
        生成映射预览 <span aria-hidden="true">→</span>
      </button>
    </div>`;
}

function categoryCard(category, migrated) {
  const counts = categoryCounts(category);
  const autoPct = counts.total ? Math.round((counts.auto / counts.total) * 100) : 0;
  const barStyle = counts.manual
    ? `background: linear-gradient(90deg, var(--teal) 0 ${autoPct}%, var(--amber) ${autoPct}% 100%)`
    : 'background: linear-gradient(90deg, var(--teal), #52a98c)';
  return `
    <article class="category-card">
      <div class="category-head">
        <div class="category-title">
          <span class="category-icon">${esc(kindMeta(category.kind).short)}</span>
          <div><h4>${esc(category.title)}</h4><p>${esc(category.description)}</p></div>
        </div>
        <div class="category-count">${counts.total}<small>条记录</small></div>
      </div>
      <div class="category-bar"><span style="width:100%;${barStyle}"></span></div>
      <div class="category-preview">
        ${(category.items || []).slice(0, 3).map((item) => `
          <div class="preview-row">
            <span class="label">${esc(item.label)}</span>
            <span class="mapping">${codeChip(item.old, 'old')}<span class="arrow">→</span>${targetChip(item, { migrated })}</span>
          </div>`).join('')}
      </div>
      <div class="category-foot">
        <span class="chip auto">自动 ${counts.auto}</span>
        <span class="chip ${counts.unresolved ? 'manual' : 'ok'}">${counts.unresolved ? `需指定 ${counts.unresolved}` : '已就绪'}</span>
        ${migrated ? '<span class="chip ok">已生效</span>' : ''}
      </div>
    </article>`;
}

function renderStep2(state) {
  const plan = state.plan;
  if (!plan) {
    return `<div class="callout info"><span class="callout-icon">…</span><div class="callout-copy"><strong>正在生成映射预览</strong><p>预检只读，不会写入旧资源或用户偏好。</p></div></div>`;
  }
  const unresolved = plan.unresolved || [];
  const issues = plan.issues || [];
  const migrated = state.snapshot?.phase === 'migrated';
  const manualItems = plan.categories.flatMap((category) => category.items).filter((item) => !item.auto);
  const ready = plan.ready && !state.busy && !migrated;
  return `
    <div class="callout ${migrated ? 'ok' : unresolved.length || issues.length ? 'warn' : 'ok'}" id="preflight-callout">
      <span class="callout-icon">${migrated ? '✓' : unresolved.length || issues.length ? '!' : '✓'}</span>
      <div class="callout-copy">
        <strong>${migrated ? '新代码已生效 · 映射清单只读' : unresolved.length || issues.length ? `执行前检查：${unresolved.length} 项无法自动迁移${issues.length ? `，${issues.length} 个输入需修正` : ''}` : '全部映射已就绪，可以原子执行'}</strong>
        <p>${migrated
          ? '本次迁移已经提交，旧入口处于只读迁移提示状态，不能再次执行。'
          : unresolved.length || issues.length
          ? '无法迁移项已在下方单独列出。全部指定有效新代码前，事务不会启动。'
          : '四类映射均已解析，执行时将作为单一事务整体提交。'}</p>
      </div>
    </div>
    <section>
      <div class="map-grid" id="plan-map-grid">${renderMapGrid(plan, migrated)}</div>
    </section>
    <section class="manual-panel" id="manual-panel">
      <div class="manual-head">
        <div>
          <h3>无法自动迁移 · 执行前清单</h3>
          <p id="manual-head-note">${unresolved.length ? '先指定目标代码；这些项目不会自动写入。' : '所有人工项都已指定，可执行原子迁移。'}</p>
        </div>
        <div class="manual-progress">
          <strong id="manual-progress-count">${manualItems.filter((item) => item.resolved).length}/${manualItems.length}</strong>
          <span>已指定</span>
        </div>
      </div>
      <div class="manual-list">
        ${manualItems.map((item) => manualRow(item, state)).join('')}
      </div>
    </section>
    <div class="execution-options">
      <label class="toggle">
        <input type="checkbox" id="inject-failure" ${state.execution.injectFailure ? 'checked' : ''}>
        <span>注入一次模拟失败 <small>（验证整批回滚，第 2 次重试可成功）</small></span>
      </label>
      <span class="status-line"><span class="dot ${ready ? 'green' : 'amber'}"></span>${migrated ? '已迁移 · 只读' : ready ? '事务已就绪' : '等待人工指定'}</span>
    </div>
    <div class="actions actions-between">
      ${migrated ? '<span class="small muted">新代码已生效，取消与执行入口均已关闭。</span>' : '<button class="btn btn-danger" type="button" data-action="cancel">取消迁移</button>'}
      <div class="actions">
        <button class="btn btn-ghost" type="button" data-action="back-scan">返回扫描</button>
        ${migrated
          ? `<button class="btn btn-primary" type="button" data-action="confirm">${state.confirmation?.confirmed ? '查看确认结果' : '确认迁移结果'}</button>`
          : `<button class="btn btn-ghost" type="button" data-action="execute-fail"${ready ? '' : ' disabled'} title="首次执行注入 2 项模拟失败，验证整批回滚">演练失败回滚</button>
             <button class="btn btn-primary" type="button" data-action="execute"${ready ? '' : ' disabled'}>
               执行原子迁移 <span aria-hidden="true">→</span>
             </button>`}
      </div>
    </div>
    <p class="small muted" id="execute-hint">${migrated ? '迁移已提交；如需重新演示，请在确认页重置本地演示。' : ready ? '将一次性写入 4 类映射；成功后才切换旧入口。' : '请先补齐所有无法自动迁移的项目，并修正非法输入。'}</p>`;
}

export function renderMapGrid(plan, migrated = false) {
  return plan.categories.map((category) => {
    const counts = categoryCounts(category);
    return `
      <article class="map-card">
        <div class="map-card-head">
          <h4>${esc(category.title)}</h4>
          <span class="counts"><span class="chip auto">自动 ${counts.auto}</span><span class="chip ${counts.unresolved ? 'manual' : 'ok'}">${counts.unresolved ? `待定 ${counts.unresolved}` : '完整'}</span></span>
        </div>
        <div class="map-list">
          ${category.items.map((item) => `
            <div class="map-row">
              <div class="map-row-main">
                <span class="map-row-label">${esc(item.label)}</span>
                <span class="map-row-context">${esc(item.context || kindMeta(item.kind).name)}</span>
              </div>
              <div class="map-row-map">${mappingHtml(item, { migrated })}</div>
            </div>`).join('')}
        </div>
      </article>`;
  }).join('');
}

function manualRow(item, state) {
  const key = `${item.kind}/${item.id}`;
  const value = state.overrides[key] ?? (item.resolved ? item.target : '');
  const invalid = Boolean(item.issue);
  return `
    <div class="manual-row" data-manual-row="${esc(item.id)}">
      <div class="manual-item">
        <div class="manual-item-head">
          ${kindChip(item.kind)}
          <strong>${esc(item.label)}</strong>
        </div>
        <p>${esc(item.reason || '自动映射已完成。')}</p>
        <div class="manual-current">${codeChip(item.old, 'old')}<span class="arrow">→</span><span class="small muted">目标待指定</span></div>
      </div>
      <div class="manual-input-wrap">
        <label for="manual-${esc(item.id)}">新代码 / 新文件名</label>
        <div class="manual-input-row">
          <input class="manual-input${invalid ? ' is-invalid' : ''}" id="manual-${esc(item.id)}"
            data-manual-kind="${esc(item.kind)}" data-manual-id="${esc(item.id)}"
            value="${esc(value)}" placeholder="${esc(item.suggestion || '输入新代码')}" spellcheck="false"${state.snapshot?.phase === 'migrated' ? ' disabled' : ''}>
          ${item.suggestion && state.snapshot?.phase !== 'migrated' ? `<button class="btn btn-sm btn-ghost" type="button" data-action="use-suggestion"
            data-manual-kind="${esc(item.kind)}" data-manual-id="${esc(item.id)}" data-suggestion="${esc(item.suggestion)}">建议</button>` : ''}
        </div>
        <div class="manual-suggestion">建议值 <code>${esc(item.suggestion || '无自动建议')}</code></div>
      </div>
      <div class="manual-result" data-manual-result="${esc(item.id)}">
        ${invalid
          ? `<span class="issue">${esc(item.issue)}</span>`
          : item.resolved
            ? `<span class="ready-line"><span class="dot green"></span>已解析 ${codeChip(item.target, 'new')}</span>`
            : `<span class="status-line"><span class="dot amber"></span>等待指定新代码</span>`}
      </div>
    </div>`;
}

function setText(id, value) {
  const el = document.getElementById(id);
  if (el) el.textContent = value;
}

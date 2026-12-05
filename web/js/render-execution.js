import {
  allCategories, categoryCounts, codeChip, computeCounts, esc, fmtTime,
  kindChip, kindMeta, statusChip,
} from './format.js';

export function renderStep3(state) {
  const exec = state.execution;
  if (exec.status === 'idle') return renderIdle(state);
  if (exec.status === 'running') return renderRunning(state);
  if (exec.status === 'rolled_back') return renderRolledBack(state);
  if (exec.status === 'committed') return renderCommitted(state);
  return renderIdle(state);
}

function renderIdle(state) {
  const plan = state.plan;
  const categories = allCategories(state.snapshot, plan);
  const counts = plan?.counts || computeCounts(categories);
  const ready = Boolean(plan?.ready);
  return `
    <div class="callout ${ready ? 'info' : 'warn'}">
      <span class="callout-icon">${ready ? 'TX' : '!'}</span>
      <div class="callout-copy">
        <strong>${ready ? '事务已就绪，等待执行' : '还不能执行原子迁移'}</strong>
        <p>${ready ? `将一次性提交 ${counts.total} 项映射。全部成功后才切换新代码与旧入口。` : '仍有无法自动迁移的项目或非法输入，请返回预检处理。'}</p>
      </div>
    </div>
    ${mappingSummary(categories)}
    ${transactionTimeline({ status: 'idle', revision: state.snapshot?.revision ?? 0, counts, categories })}
    <div class="actions actions-between">
      <button class="btn btn-ghost" type="button" data-action="back-preview">返回预检</button>
      <button class="btn btn-primary" type="button" data-action="execute"${ready ? '' : ' disabled'}>开始原子迁移</button>
    </div>`;
}

function renderRunning(state) {
  const counts = state.counts || computeCounts(allCategories(state.snapshot, state.plan));
  return `
    <div class="execution-shell">
      <div class="exec-status-card running">
        <div class="exec-status-head">
          <div>
            <p class="wizard-kicker">TRANSACTION IN FLIGHT</p>
            <h3>正在执行原子迁移</h3>
            <p>读取旧值、校验四类映射并准备一次性提交；此期间不写入任何中间状态。</p>
          </div>
          <span class="exec-seal"><span class="spinner"></span></span>
        </div>
        <div class="exec-meta-row">
          ${statusChip('muted', `revision ${state.snapshot?.revision ?? 0}`)}
          ${statusChip('muted', `${counts.total} 项映射`)}
          ${statusChip('muted', `attempt ${state.execution.attempt || 1}`)}
        </div>
      </div>
      ${transactionTimeline({ status: 'running', revision: state.snapshot?.revision ?? 0, counts, categories: allCategories(state.snapshot, state.plan) })}
      <div class="callout info"><span class="callout-icon">⌛</span><div class="callout-copy"><strong>请保持当前页面</strong><p>事务完成前不会启用旧入口，也不会写入混合代码。</p></div></div>
    </div>`;
}

function renderRolledBack(state) {
  const exec = state.execution;
  const failed = exec.failed || [];
  const result = exec.result || {};
  const counts = state.counts || computeCounts(allCategories(state.snapshot, state.plan));
  return `
    <div class="execution-shell">
      <div class="exec-status-card rolledback">
        <div class="exec-status-head">
          <div>
            <p class="wizard-kicker">TRANSACTION ROLLED BACK</p>
            <h3>部分映射失败 · 整批已回滚</h3>
            <p>${esc(result.message || '写入前发生错误，事务已撤销。')}</p>
          </div>
          <span class="exec-seal">↺</span>
        </div>
        <div class="exec-meta-row">
          ${statusChip('error', 'committed: false')}
          ${statusChip('muted', `revision ${result.revision ?? state.snapshot?.revision ?? 0} 未变化`)}
          ${statusChip('muted', `attempt ${result.attempt || exec.attempt || 1}`)}
        </div>
      </div>
      ${transactionTimeline({ status: 'rolled_back', revision: state.snapshot?.revision ?? 0, counts, categories: allCategories(state.snapshot, state.plan), failedCount: failed.length })}
      <div class="failure-list">
        <div class="failure-head">
          <strong>失败项清单 · 单独留档</strong>
          <span class="chip error">${failed.length} 项可重试</span>
        </div>
        ${failed.map((item) => `
          <div class="failure-row">
            <div>
              <strong>${esc(item.label)}</strong>
              <span>${esc(item.reason)}</span>
            </div>
            <div class="mapping">
              ${kindChip(item.kind)}${codeChip(item.old, 'old')}<span class="arrow">→</span>${codeChip(item.target, 'new')}${statusChip('ok', '可重试')}
            </div>
          </div>`).join('')}
      </div>
      <div class="callout ok">
        <span class="callout-icon">✓</span>
        <div class="callout-copy">
          <strong>没有留下半迁移状态</strong>
          <p>资源文件、用户偏好与旧代码均保持 revision ${result.revision ?? state.snapshot?.revision ?? 0} 的原样；失败项只在单独清单中出现。</p>
        </div>
      </div>
      <div class="actions actions-between">
        <div class="actions">
          <button class="btn btn-ghost" type="button" data-action="back-preview">返回预检修改</button>
          <button class="btn btn-danger" type="button" data-action="cancel">取消迁移</button>
        </div>
        <button class="btn btn-primary" type="button" data-action="retry">重试失败项 · attempt ${(result.attempt || exec.attempt || 1) + 1}</button>
      </div>
    </div>`;
}

function renderCommitted(state) {
  const exec = state.execution;
  const result = exec.result || {};
  const categories = allCategories(state.snapshot, state.plan);
  const counts = state.counts || computeCounts(categories);
  return `
    <div class="execution-shell">
      <div class="exec-status-card committed">
        <div class="exec-status-head">
          <div>
            <p class="wizard-kicker">TRANSACTION COMMITTED</p>
            <h3>全部映射已原子提交</h3>
            <p>${esc(result.message || `全部 ${counts.total} 项已写入 revision ${result.revision ?? 0}。`)}</p>
          </div>
          <span class="exec-seal">✓</span>
        </div>
        <div class="exec-meta-row">
          ${statusChip('ok', `revision ${result.revision ?? state.snapshot?.revision ?? 0}`)}
          ${statusChip('ok', '新代码已生效')}
          ${statusChip('muted', `run ${esc(result.run_id || state.execution.runId || '—')}`)}
        </div>
      </div>
      ${mappingSummary(categories)}
      ${transactionTimeline({ status: 'committed', revision: result.revision ?? state.snapshot?.revision ?? 0, counts, categories })}
      <div class="callout ok">
        <span class="callout-icon">✓</span>
        <div class="callout-copy">
          <strong>没有新旧代码混用</strong>
          <p>四类目标已作为一个完整快照提交。旧入口现在只返回迁移提示，不再读写旧资源。</p>
        </div>
      </div>
      <div class="actions actions-between">
        <button class="btn btn-ghost" type="button" data-action="legacy-view">检查旧入口</button>
        <button class="btn btn-primary" type="button" data-action="confirm">确认迁移结果 <span aria-hidden="true">→</span></button>
      </div>
    </div>`;
}

export function renderStep4(state) {
  const confirmed = Boolean(state.confirmation?.confirmed);
  const categories = allCategories(state.snapshot, state.plan);
  const counts = state.counts || computeCounts(categories);
  const confirmation = state.confirmation || {};
  const runId = confirmation.confirmed_run_id || state.lastCommitted?.runId || '—';
  if (!confirmed) {
    return `
      <div class="callout info"><span class="callout-icon">04</span><div class="callout-copy"><strong>新代码已生效，等待最终确认</strong><p>确认操作会锁定 run id；之后迟到的迁移响应只能进入历史。</p></div></div>
      ${mappingSummary(categories)}
      <div class="guard-box">
        <div class="guard-box-head"><span class="dot"></span>旧入口已切换为迁移提示</div>
        <p>确认前也可以查看旧入口守卫，它不会返回旧 locale 或混合资源。</p>
        <code>GET /api/v1/legacy/entry → migration_required</code>
      </div>
      <div class="actions actions-between">
        <button class="btn btn-ghost" type="button" data-action="legacy-view">查看旧入口</button>
        <button class="btn btn-primary" type="button" data-action="confirm">确认迁移结果</button>
      </div>`;
  }
  return `
    <div class="confirm-hero">
      <span class="confirm-seal">✓</span>
      <div>
        <h3>迁移已完成并确认</h3>
        <p>新代码、资源文件名与用户偏好均已生效；旧入口只提供迁移提示。</p>
      </div>
      <div class="meta">
        revision ${esc(confirmation.revision ?? state.snapshot?.revision ?? 0)}<br>
        ${esc(fmtTime(confirmation.confirmed_at || new Date().toISOString()))}<br>
        ${esc(runId)}
      </div>
    </div>
    ${mappingSummary(categories)}
    <div class="final-grid">
      <article class="final-panel">
        <h4>旧入口守卫</h4>
        <p><code>GET /api/v1/legacy/entry</code> 只返回 <code>migration_required</code> 提示，不包含旧 locale、资源内容或偏好，避免读写混合资源。</p>
      </article>
      <article class="final-panel">
        <h4>迟到响应保护</h4>
        <p>响应按运行序号归档。确认后到达的旧运行响应会标记为“迟到已归档”，不能覆盖 <code>${esc(runId)}</code> 的确认结果。</p>
      </article>
    </div>
    <div class="guard-box">
      <div class="guard-box-head"><span class="dot"></span>旧入口当前提示</div>
      <p>“语言代码已迁移到新代码。旧入口不再读写旧资源，请改用新版语言设置。”</p>
      <code>migration_required · revision ${esc(confirmation.revision ?? state.snapshot?.revision ?? 0)}</code>
    </div>
    <div class="actions actions-between">
      <button class="btn btn-ghost" type="button" data-action="legacy-view">查看迁移提示</button>
      <button class="btn btn-ghost" type="button" data-action="reset">重置本地演示</button>
    </div>`;
}

function mappingSummary(categories) {
  return `<div class="mapping-summary">
    ${categories.map((category) => {
      const counts = categoryCounts(category);
      return `<div class="summary-tile ${counts.manual ? 'has-manual' : ''}">
        <span>${esc(kindMeta(category.kind).short)} · ${esc(category.title)}</span>
        <strong>${counts.total}</strong>
        <em>${counts.unresolved ? `待定 ${counts.unresolved}` : '全部就绪'}</em>
      </div>`;
    }).join('')}
  </div>`;
}

function transactionTimeline({ status, revision, counts, categories = [], failedCount = 0 }) {
  const done = status === 'committed';
  const failed = status === 'rolled_back';
  const active = status === 'running';
  const row = (tone, title, detail, right) => `
    <div class="txn-row ${tone}">
      <span class="txn-icon">${tone === 'done' ? '✓' : tone === 'failed' ? '!' : tone === 'pending' && active ? '<span class="spinner"></span>' : '·'}</span>
      <div><strong>${esc(title)}</strong><small>${esc(detail)}</small></div>
      <code>${esc(right)}</code>
    </div>`;
  const resourceCount = countsByKind(categories);
  return `
    <div class="txn-card">
      <div class="txn-head"><strong>原子事务日志</strong><span>ALL OR NOTHING</span></div>
      <div class="txn-list">
        ${row('done', '读取迁移基线', `revision ${revision} · 4 类来源快照`, 'done')}
        ${row('done', '校验映射目标', `${counts.total} 项 · 人工项已解析`, 'done')}
        ${row(failed ? 'failed' : done ? 'done' : 'pending', '准备资源文件名', `${resourceCount.resource} 个资源文件`, failed ? `failed ${failedCount}` : done ? 'done' : 'pending')}
        ${row(failed ? 'failed' : done ? 'done' : 'pending', '写入用户偏好', `${resourceCount.preference} 条已保存偏好`, failed ? 'failed' : done ? 'done' : 'pending')}
        ${row(failed ? 'pending' : done ? 'done' : 'pending', '原子提交新代码', failed ? 'rollback · 未提交' : done ? `revision ${revision} · committed` : 'pending', failed ? 'skipped' : done ? 'done' : 'wait')}
      </div>
    </div>`;
}

function countsByKind(categories) {
  const out = { locale: 0, region: 0, resource: 0, preference: 0 };
  for (const category of categories) out[category.kind] = categoryCounts(category).total;
  return out;
}

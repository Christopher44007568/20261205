import {
  allCategories, computeCounts, esc, fmtTime, historyTone,
  statusIcon, statusLabel,
} from './format.js';

export function renderInterface(state) {
  renderHeader(state);
  renderStepRail(state);
  renderGuard(state);
  renderHistory(state);
  renderSample(state);
  renderToast(state);
}

function renderHeader(state) {
  const categories = allCategories(state.snapshot, state.plan);
  const counts = state.counts || computeCounts(categories);
  const phase = state.snapshot?.phase || 'legacy';
  const revision = state.snapshot?.revision ?? 0;

  const serviceDot = document.getElementById('service-dot');
  const serviceText = document.getElementById('service-text');
  if (state.serviceOK) {
    serviceDot?.classList.remove('is-error');
    if (serviceText) serviceText.textContent = '本地 Go 服务 · 已连接';
  } else if (state.ready) {
    serviceDot?.classList.add('is-error');
    if (serviceText) serviceText.textContent = '本地 Go 服务不可达';
  }

  setText('header-revision', revision);
  setText('foot-revision', revision);
  setText('hero-total', counts.total || '—');
  setText('hero-auto', counts.auto || '—');
  setText('hero-manual', counts.unresolved);
  setText('hero-manual-foot', counts.unresolved > 0 ? '执行前必须处理' : '已全部指定');
  setText('hero-revision', revision);

  const phasePill = document.getElementById('phase-pill');
  if (phasePill) {
    phasePill.textContent = phase === 'migrated' ? '新代码已生效' : '旧代码运行中';
    phasePill.classList.toggle('is-migrated', phase === 'migrated');
  }

  const heroPhase = document.getElementById('hero-phase');
  if (heroPhase) {
    heroPhase.textContent = phase === 'migrated' ? '已迁移' : ['扫描', '预检', '执行', '确认'][state.step - 1];
  }
}

function renderStepRail(state) {
  const counts = state.counts || computeCounts(allCategories(state.snapshot, state.plan));
  const steps = [...document.querySelectorAll('.step')];
  for (const step of steps) {
    const n = Number(step.dataset.step);
    step.classList.toggle('is-active', state.step === n);
    step.classList.toggle('is-done', n < state.step || (state.confirmation?.confirmed && n <= 4));
  }
  setText('step-count-1', counts.total || '—');
  const pending = counts.unresolved || 0;
  setText('step-count-2', pending > 0 ? pending : '✓');
  document.getElementById('step-count-2')?.classList.toggle('warn', pending > 0);

  const execution = state.execution;
  let step3 = '—';
  if (execution.status === 'running') step3 = '…';
  else if (execution.status === 'rolled_back') step3 = execution.failed?.length ? `!${execution.failed.length}` : '!';
  else if (execution.status === 'committed') step3 = '✓';
  setText('step-count-3', step3);

  let step4 = '—';
  if (state.confirmation?.confirmed) step4 = '✓';
  else if (execution.status === 'committed') step4 = '待';
  setText('step-count-4', step4);
}

function renderGuard(state) {
  const migrated = state.snapshot?.phase === 'migrated' || state.legacy?.blocked;
  document.getElementById('guard-card')?.classList.toggle('is-locked', migrated);
  const guardState = document.getElementById('guard-state');
  const guardText = document.getElementById('guard-text');
  const guardDetail = document.getElementById('guard-detail');
  const guardBtn = document.getElementById('guard-btn');
  const guardDot = document.getElementById('guard-dot');

  if (guardState) {
    guardState.classList.toggle('is-locked', migrated);
    guardState.innerHTML = `<span class="status-dot${migrated ? '' : ''}" id="guard-dot"></span>${migrated ? '旧入口已锁定' : '旧入口可读写'}`;
  }
  if (guardDot) guardDot.classList.remove('is-error');
  if (guardText) {
    guardText.textContent = migrated
      ? '新代码已生效：旧入口只提供迁移提示，不再读取或写入任何旧资源与混合偏好。'
      : '新代码生效后，旧入口只返回迁移提示，不再读取或写入混合资源。';
  }
  if (guardDetail) {
    guardDetail.innerHTML = migrated
      ? `<span class="prompt-label">当前响应</span><code>migration_required · revision ${esc(state.snapshot?.revision ?? 0)}</code>`
      : `<span class="prompt-label">当前</span><code>locale=${esc(state.legacy?.old_locale || 'iw')} · region=${esc(state.legacy?.old_region || 'UK')}</code>`;
  }
  if (guardBtn) guardBtn.textContent = migrated ? '查看迁移提示' : '打开旧入口';
}

function renderHistory(state) {
  const entries = [];
  if (state.currentOp) entries.push({ ...state.currentOp, status: 'pending', current: true });
  entries.push(...state.history);
  const count = entries.length;
  setText('history-count', count);

  const list = document.getElementById('history-list');
  const empty = document.getElementById('history-empty');
  if (!list) return;
  if (empty) empty.hidden = count > 0;

  list.innerHTML = entries.slice(0, 9).map((item) => {
    const status = item.status || 'recorded';
    const tone = item.stale ? 'stale' : historyTone(status);
    const currentTag = item.current && status === 'pending' ? '<span class="stale-tag">当前</span>' : '';
    const staleTag = item.stale ? '<span class="stale-tag">迟到</span>' : '';
    const archivedTag = item.archived && !item.stale ? '<span class="stale-tag">已归档</span>' : '';
    const note = item.note || item.message || '';
    const rev = Number.isFinite(Number(item.revision)) ? `rev ${item.revision}` : '';
    const time = fmtTime(item.finishedAt || item.startedAt);
    return `
      <div class="history-item">
        <span class="h-icon ${tone}">${status === 'pending' ? '<span class="spinner"></span>' : statusIcon(status)}</span>
        <div>
          <strong>${esc(item.label || statusLabel(status))}${currentTag}${staleTag}${archivedTag}</strong>
          <small>${esc(statusLabel(status))}${note ? ` · ${esc(note)}` : ''}</small>
        </div>
        <span class="h-meta">${esc(time)}<br>${esc(rev)}<br>${esc(item.seq ? `#${item.seq}` : '')}</span>
      </div>`;
  }).join('');
}

function renderSample(state) {
  const sample = state.sample;
  setText('sample-total', sample?.counts?.total ?? '—');
  setText('sample-manual', sample?.counts?.manual ?? '—');
  setText('sample-failures', sample?.failure_ids?.length ? sample.failure_ids.join(' · ') : 'none');
  setText('sample-attempt', sample?.attempt ?? 1);
  const signature = document.getElementById('sample-signature');
  if (signature) signature.textContent = sample?.signature || '····';

  const note = document.getElementById('sample-note');
  if (!note) return;
  if (state.echoBusy) {
    note.textContent = '迟到响应演练进行中：约 1.6 秒后返回，并只进入历史。';
    return;
  }
  if (!sample) {
    note.textContent = '等待首次获取…';
    return;
  }
  const meta = state.sampleMeta || {};
  if (meta.matchesPrevious === true) {
    note.textContent = `第 ${state.sampleFetches} 次获取 · 签名与上次一致，可预测。`;
  } else if (meta.matchesPrevious === false) {
    note.textContent = `第 ${state.sampleFetches} 次获取 · 新签名 ${sample.signature}。`;
  } else {
    note.textContent = `第 ${state.sampleFetches} 次获取 · 固定种子 ${sample.seed}。`;
  }
}

function renderToast(state) {
  const toast = document.getElementById('toast');
  if (!toast) return;
  if (!state.toast) {
    toast.hidden = true;
    return;
  }
  toast.hidden = false;
  toast.textContent = state.toast.message;
  toast.className = `toast${state.toast.type === 'warn' ? ' is-warn' : ''}${state.toast.type === 'error' ? ' is-error' : ''}`;
}

function setText(id, value) {
  const el = document.getElementById(id);
  if (el) el.textContent = String(value);
}

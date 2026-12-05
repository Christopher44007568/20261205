import { canRetry } from './run-state.js';
import { runSummary } from './fullscreen-run.js';

const STATUS_LABEL = Object.freeze({
  pending: '待执行',
  running: '执行中',
  success: '成功',
  failed: '失败',
});

export function renderResultPanel(run, els) {
  const summary = runSummary(run);
  els.resultSummary.textContent = summary.text;
  els.resultSummary.className = `result-summary ${summary.status}`;

  els.resultSteps.innerHTML = '';
  run.steps.forEach((step, index) => {
    const li = document.createElement('li');
    const badge = document.createElement('span');
    badge.className = `step-status ${step.status}`;
    badge.textContent = STATUS_LABEL[step.status] || step.status;
    const label = document.createElement('span');
    label.textContent = `${index + 1}. ${step.label}`;
    li.append(badge, label);

    if (step.detail || step.error) {
      const detail = document.createElement('div');
      detail.className = 'step-detail';
      if (step.error) {
        detail.textContent = `错误：${step.error}${step.detail ? ` · ${step.detail}` : ''}`;
      } else {
        detail.textContent = `详情：${step.detail}`;
      }
      li.append(detail);
    }
    els.resultSteps.append(li);
  });

  els.retryBtn.disabled = !canRetry(run);
}

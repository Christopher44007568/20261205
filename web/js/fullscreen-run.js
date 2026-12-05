import {
  RUN_STATUS,
  STEP_STATUS,
  beginAttempt,
  canRetry,
  createRun,
  getStep,
  markFailed,
  markRunning,
  markSuccess,
  resetRun,
  retryableSteps,
  summarize,
} from './run-state.js';

export const FULLSCREEN_STEP_DEFS = Object.freeze([
  { id: 'capability', label: '检查浏览器全屏能力与权限' },
  { id: 'request', label: '请求进入全屏' },
  { id: 'sync', label: '同步全屏意图到接口桩并保留元数据' },
]);

export function createFullscreenRun() {
  return createRun(FULLSCREEN_STEP_DEFS);
}

export function resetFullscreenRun() {
  return resetRun(FULLSCREEN_STEP_DEFS);
}

// 执行整轮或重试。重试时仅遍历失败/未完成步骤，已成功步骤保持不变。
export async function executeFullscreenRun(run, deps) {
  const targets = canRetry(run)
    ? retryableSteps(run)
    : run.steps.filter((step) => step.status !== STEP_STATUS.SUCCESS);
  beginAttempt(run);

  for (const target of targets) {
    const step = getStep(run, target.id);
    if (!step || step.status === STEP_STATUS.SUCCESS) continue;
    markRunning(run, step.id);
    deps.onChange(run);
    try {
      const detail = await deps.executeStep(step.id);
      markSuccess(run, step.id, detail);
    } catch (error) {
      markFailed(run, step.id, error.code || 'ERROR', error.message || String(error));
      deps.onChange(run);
      // 能力或授权失败时，后续步骤没有执行前提，保留为待重试状态。
      break;
    }
    deps.onChange(run);
  }
  return run;
}

export function runSummary(run) {
  const counts = summarize(run);
  let text;
  switch (run.status) {
    case RUN_STATUS.SUCCESS:
      text = `全部成功（${counts.succeeded}/${counts.total}）`;
      break;
    case RUN_STATUS.FAILED:
      text = `存在失败：成功 ${counts.succeeded}/${counts.total}，失败 ${counts.failed}，重试只补失败步骤`;
      break;
    case RUN_STATUS.RUNNING:
      text = `执行中（${counts.succeeded}/${counts.total} 已完成）`;
      break;
    default:
      text = '尚未执行';
  }
  return { text, status: run.status, counts };
}


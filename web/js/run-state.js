// 全屏演示分步状态机。
// 关键约束：成功与失败不能混成一个状态——每个步骤独立记录，
// 整体汇总只在全部成功时才是“成功”，存在失败时明确标“失败”。

export const STEP_STATUS = Object.freeze({
  PENDING: 'pending',
  RUNNING: 'running',
  SUCCESS: 'success',
  FAILED: 'failed',
});

export const RUN_STATUS = Object.freeze({
  IDLE: 'idle',
  RUNNING: 'running',
  SUCCESS: 'success',
  FAILED: 'failed',
});

export function createStep(id, label) {
  return { id, label, status: STEP_STATUS.PENDING, error: null, detail: null };
}

export function createRun(stepDefs) {
  return {
    status: RUN_STATUS.IDLE,
    steps: stepDefs.map((def) => createStep(def.id, def.label)),
    attempts: 0,
    seenFailure: false,
  };
}

export function getStep(run, id) {
  return run.steps.find((step) => step.id === id) || null;
}

export function markRunning(run, id) {
  const step = getStep(run, id);
  if (step) step.status = STEP_STATUS.RUNNING;
  run.status = RUN_STATUS.RUNNING;
  return run;
}

export function markSuccess(run, id, detail = null) {
  const step = getStep(run, id);
  if (!step) return run;
  step.status = STEP_STATUS.SUCCESS;
  step.error = null;
  step.detail = detail;
  recomputeRunStatus(run);
  return run;
}

export function markFailed(run, id, error, detail = null) {
  const step = getStep(run, id);
  if (!step) return run;
  step.status = STEP_STATUS.FAILED;
  step.error = error;
  step.detail = detail;
  run.seenFailure = true;
  run.status = RUN_STATUS.FAILED;
  return run;
}

function recomputeRunStatus(run) {
  const anyRunning = run.steps.some((step) => step.status === STEP_STATUS.RUNNING);
  if (anyRunning) {
    run.status = RUN_STATUS.RUNNING;
    return;
  }
  const anyFailed = run.steps.some((step) => step.status === STEP_STATUS.FAILED);
  if (anyFailed) {
    run.status = RUN_STATUS.FAILED;
    return;
  }
  const allDone = run.steps.every((step) => step.status === STEP_STATUS.SUCCESS);
  if (allDone) {
    run.status = RUN_STATUS.SUCCESS;
    run.seenFailure = false;
    return;
  }
  // 曾经失败过且当前没有步骤在跑，保持“失败”语义，避免把成功/失败混成 idle。
  run.status = run.seenFailure ? RUN_STATUS.FAILED : RUN_STATUS.IDLE;
}

// 重试只补失败步骤：已成功的步骤原样保留，pending/failed 的步骤重新执行。
export function retryableSteps(run) {
  return run.steps.filter(
    (step) => step.status === STEP_STATUS.FAILED || step.status === STEP_STATUS.PENDING,
  );
}

export function canRetry(run) {
  return run.status === RUN_STATUS.FAILED && retryableSteps(run).length > 0;
}

export function beginAttempt(run) {
  run.attempts += 1;
  return run;
}

export function resetRun(stepDefs) {
  return createRun(stepDefs);
}

export function summarize(run) {
  const total = run.steps.length;
  const succeeded = run.steps.filter(
    (step) => step.status === STEP_STATUS.SUCCESS,
  ).length;
  const failed = run.steps.filter((step) => step.status === STEP_STATUS.FAILED).length;
  return { total, succeeded, failed, remaining: total - succeeded };
}

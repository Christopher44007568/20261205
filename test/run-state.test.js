import test from 'node:test';
import assert from 'node:assert/strict';
import {
  RUN_STATUS,
  STEP_STATUS,
  canRetry,
  createRun,
  markFailed,
  markRunning,
  markSuccess,
  retryableSteps,
} from '../web/js/run-state.js';
import {
  FULLSCREEN_STEP_DEFS,
  createFullscreenRun,
  executeFullscreenRun,
} from '../web/js/fullscreen-run.js';

test('成功与失败保持为独立步骤状态，不混成一个状态', () => {
  const run = createRun(FULLSCREEN_STEP_DEFS);
  markRunning(run, 'capability');
  markSuccess(run, 'capability', 'ok');
  markRunning(run, 'request');
  markFailed(run, 'request', 'PERMISSION_DENIED', '用户拒绝');

  assert.equal(run.status, RUN_STATUS.FAILED);
  assert.equal(run.steps[0].status, STEP_STATUS.SUCCESS);
  assert.equal(run.steps[1].status, STEP_STATUS.FAILED);
  assert.equal(run.steps[2].status, STEP_STATUS.PENDING);
  assert.equal(canRetry(run), true);
  assert.deepEqual(
    retryableSteps(run).map((step) => step.id),
    ['request', 'sync'],
  );
});

test('重试只补失败步骤，成功步骤不被重新执行', async () => {
  const run = createFullscreenRun();
  const executed = [];
  const deps = {
    onChange() {},
    async executeStep(id) {
      executed.push(id);
      if (id === 'request') {
        const error = new Error('denied');
        error.code = 'PERMISSION_DENIED';
        throw error;
      }
      return `done-${id}`;
    },
  };

  await executeFullscreenRun(run, deps);
  assert.deepEqual(executed, ['capability', 'request']);
  assert.equal(run.status, RUN_STATUS.FAILED);

  // 第二次执行只应包含失败步骤；capability 已成功，不再执行。
  await executeFullscreenRun(run, {
    ...deps,
    async executeStep(id) {
      executed.push(`retry:${id}`);
      return `retry-done-${id}`;
    },
  });
  assert.ok(executed.includes('retry:request'));
  assert.ok(!executed.includes('retry:capability'));
  assert.equal(run.status, RUN_STATUS.SUCCESS);
  assert.equal(canRetry(run), false);
});

test('全部步骤成功时整体才是成功', () => {
  const run = createFullscreenRun();
  for (const def of FULLSCREEN_STEP_DEFS) {
    markSuccess(run, def.id);
  }
  assert.equal(run.status, RUN_STATUS.SUCCESS);
  assert.equal(canRetry(run), false);
});

test('重试期间出现新失败时整体保持失败，不掉回 idle', async () => {
  const run = createFullscreenRun();
  const failOnce = {
    onChange() {},
    async executeStep(id) {
      if (id === 'request') {
        const error = new Error('denied');
        error.code = 'PERMISSION_DENIED';
        throw error;
      }
      return 'ok';
    },
  };
  await executeFullscreenRun(run, failOnce);
  assert.equal(run.status, RUN_STATUS.FAILED);

  // 模拟 capability 之后被重置为 pending 的极端情况：重跑仍失败时
  // 必须继续呈现失败，而不是和成功步骤混成“未执行”。
  run.steps[0].status = STEP_STATUS.PENDING;
  await executeFullscreenRun(run, failOnce);
  assert.equal(run.status, RUN_STATUS.FAILED);
  assert.equal(canRetry(run), true);
});

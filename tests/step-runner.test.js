import test from 'node:test';
import assert from 'node:assert/strict';

import { StepRunner, StepTimeoutError } from '../web/js/step-runner.js';

function makeClock() {
  let current = 1_000;
  return {
    now: () => current,
    advance(ms) { current += ms; },
  };
}

test('successful steps are executed once and retried calls are no-ops', async () => {
  const clock = makeClock();
  const persisted = [];
  const runner = new StepRunner({
    runId: 'run-1',
    resourceId: 'f1',
    now: clock.now,
    sink: async (record) => { persisted.push(record); },
  });
  let calls = 0;
  const fn = async () => { calls += 1; return 'ok'; };

  const first = await runner.run('load', fn, { timeoutMs: 50 });
  const second = await runner.run('load', fn, { timeoutMs: 50 });
  assert.equal(calls, 1);
  assert.equal(first.status, 'success');
  assert.equal(second.deduplicated, true);
  assert.equal(persisted.length, 1);
});

test('failure is recorded, then retry records success without losing either trace', async () => {
  const clock = makeClock();
  const persisted = [];
  const runner = new StepRunner({
    runId: 'run-2',
    resourceId: 'f1',
    now: clock.now,
    sink: async (record) => { persisted.push(record); },
  });
  let attempt = 0;
  const flaky = async () => {
    attempt += 1;
    clock.advance(10);
    if (attempt === 1) {
      const err = new Error('boom');
      err.code = 'missing-font';
      throw err;
    }
    return 'recovered';
  };

  await assert.rejects(() => runner.run('probe', flaky, { timeoutMs: 100 }), /boom/);
  const retry = await runner.run('probe', flaky, { timeoutMs: 100 });
  assert.equal(retry.status, 'success');
  assert.equal(retry.attempt, 2);

  const trace = runner.trace();
  assert.equal(trace.length, 2);
  assert.equal(trace[0].status, 'failure');
  assert.equal(trace[0].errorCode, 'missing-font');
  assert.equal(trace[1].status, 'success');
  assert.equal(persisted.length, 2);
});

test('a step exceeding its timeout is classified with the timeout diagnostic', async () => {
  const runner = new StepRunner({ runId: 'run-3', resourceId: 'f1' });
  await assert.rejects(
    () => runner.run('slow', () => new Promise(() => {}), { timeoutMs: 25 }),
    (error) => error instanceof StepTimeoutError && error.timeoutMs === 25,
  );
  const [trace] = runner.trace();
  assert.equal(trace.status, 'failure');
  assert.equal(trace.errorCode, 'timeout');
  assert.ok(trace.durationMs >= 20, `duration should reflect the wait, got ${trace.durationMs}`);
});

test('built-in retry recovers and never duplicates successful work', async () => {
  const clock = makeClock();
  let calls = 0;
  const runner = new StepRunner({ runId: 'run-4', resourceId: 'f1', now: clock.now });
  const flaky = async () => {
    calls += 1;
    if (calls < 2) {
      const err = new Error('transient');
      err.code = 'missing-font';
      throw err;
    }
    return 'fine';
  };
  const result = await runner.run('network', flaky, { timeoutMs: 100, retries: 1 });
  assert.equal(result.status, 'success');
  assert.equal(calls, 2);
  const trace = runner.trace();
  assert.equal(trace[0].status, 'failure');
  assert.equal(trace[1].status, 'success');

  // Further invocations must not execute anything.
  await runner.run('network', flaky, { timeoutMs: 100, retries: 1 });
  assert.equal(calls, 2);
});

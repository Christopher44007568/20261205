import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  EpochGuard,
  ReturnPathAnimator,
  buildEventPlan,
  buildLateFailurePlan,
} from '../cmd/server/assets/js/animator-core.js';

function deferred() {
  let resolve;
  let reject;
  const promise = new Promise((res, rej) => { resolve = res; reject = rej; });
  return { promise, resolve, reject };
}

function recordingExecutor(handlers) {
  const calls = [];
  const executor = async (spec, ctx) => {
    calls.push({ branchId: ctx.branchId, attempt: ctx.attempt, spec });
    const handler = handlers[ctx.branchId];
    if (handler) return handler(spec, ctx);
    return { ok: true, responseVersion: 'nrpa-response/1', seq: calls.length, source: 'test' };
  };
  return { executor, calls };
}

test('EpochGuard invalidates stale animation commits', () => {
  const guard = new EpochGuard();
  const token1 = guard.next();
  let applied = 0;
  guard.commitIfCurrent(token1, () => { applied += 1; });
  assert.equal(applied, 1);
  const token2 = guard.next();
  const stale = guard.commitIfCurrent(token1, () => { applied += 10; });
  assert.equal(stale, null);
  assert.equal(applied, 1, 'stale animation end must not apply');
  guard.commitIfCurrent(token2, () => { applied += 1; });
  assert.equal(applied, 2);
  assert.equal(guard.isCurrent(token2), true);
});

test('runBatch records every branch success with response version', async () => {
  const { executor } = recordingExecutor({});
  const animator = new ReturnPathAnimator({ executor, now: () => 1000 });
  const plan = buildEventPlan({ batchId: 'b1' });
  const snap = animator.runBatch(plan);
  assert.equal(snap.branches.length, 3);
  await Promise.resolve();
  await new Promise((r) => setTimeout(r, 10));
  const final = animator.snapshot('b1');
  assert.deepEqual(final.succeededIds.sort(), ['ancestor-check', 'source-mark', 'target-link']);
  assert.equal(final.failedIds.length, 0);
  assert.ok(final.branches.every((b) => b.responseVersion === 'nrpa-response/1'));
});

test('success and failure items are kept in separate collections', async () => {
  const { executor } = recordingExecutor({
    'source-mark': () => ({ ok: true, responseVersion: 'nrpa-response/1', seq: 1 }),
    'target-link': () => ({ ok: false, responseVersion: 'nrpa-response/1', error: { code: 'boom', message: 'link failed' } }),
    'ancestor-check': () => ({ ok: true, responseVersion: 'nrpa-response/1', seq: 3 }),
  });
  const animator = new ReturnPathAnimator({ executor });
  animator.runBatch({ id: 'mix', branches: [
    { id: 'source-mark' }, { id: 'target-link' }, { id: 'ancestor-check' },
  ] });
  await new Promise((r) => setTimeout(r, 10));
  const snap = animator.snapshot('mix');
  assert.deepEqual(snap.succeededIds.sort(), ['ancestor-check', 'source-mark']);
  assert.deepEqual(snap.failedIds, ['target-link']);
  const failed = snap.branches.find((b) => b.id === 'target-link');
  assert.equal(failed.error.code, 'boom');
  assert.equal(failed.result, null);
  const ok = snap.branches.find((b) => b.id === 'source-mark');
  assert.equal(ok.error, null);
  assert.equal(ok.result.responseVersion, 'nrpa-response/1');
});

test('late result after new epoch is still preserved but commit is stale', async () => {
  const late = deferred();
  const { executor, calls } = recordingExecutor({
    'slow-branch': () => late.promise,
    'fast-branch': () => ({ ok: true, responseVersion: 'nrpa-response/1' }),
  });
  const guard = new EpochGuard();
  const animator = new ReturnPathAnimator({ executor, guard });
  const epochAtStart = guard.next();
  animator.runBatch({ id: 'late', epoch: epochAtStart, branches: [{ id: 'slow-branch' }, { id: 'fast-branch' }] });
  await new Promise((r) => setTimeout(r, 5));
  assert.equal(animator.snapshot('late').branches.find((b) => b.id === 'fast-branch').status, 'succeeded');

  // User performs a new operation while the slow branch is still in flight.
  const newEpoch = guard.next();
  assert.equal(guard.isCurrent(epochAtStart), false);

  // The late result arrives.
  late.resolve({ ok: true, responseVersion: 'nrpa-response/1', seq: 99 });
  await new Promise((r) => setTimeout(r, 10));

  const snap = animator.snapshot('late');
  const slow = snap.branches.find((b) => b.id === 'slow-branch');
  assert.equal(slow.status, 'succeeded', 'late success must be retained');
  assert.equal(slow.responseVersion, 'nrpa-response/1');
  assert.equal(slow.settledEpoch, epochAtStart);
  // The stale visual commit must not apply under the new epoch.
  let applied = false;
  guard.commitIfCurrent(epochAtStart, () => { applied = true; });
  assert.equal(applied, false);
  assert.equal(guard.isCurrent(newEpoch), true);
  assert.equal(calls.length, 2);
});

test('late failure is retained as failed and retry only re-runs failed branch', async () => {
  const lateFail = deferred();
  const { executor, calls } = recordingExecutor({
    'good': () => ({ ok: true, responseVersion: 'nrpa-response/1' }),
    'late-bad': (_spec, ctx) => (ctx.attempt === 1
      ? lateFail.promise
      : Promise.resolve({ ok: true, responseVersion: 'nrpa-response/1', seq: 7 })),
  });
  const animator = new ReturnPathAnimator({ executor });
  animator.runBatch({ id: 'retry-case', branches: [{ id: 'good' }, { id: 'late-bad' }] });
  await new Promise((r) => setTimeout(r, 5));
  lateFail.resolve({ ok: false, error: { code: 'late_fail', message: 'arrived late' } });
  await new Promise((r) => setTimeout(r, 10));

  let snap = animator.snapshot('retry-case');
  assert.deepEqual(snap.succeededIds, ['good']);
  assert.deepEqual(snap.failedIds, ['late-bad']);

  // Retry re-invokes only the failed branch; the executor now succeeds.
  const retryResult = animator.retryFailed('retry-case');
  assert.deepEqual(retryResult.retried, ['late-bad']);
  await new Promise((r) => setTimeout(r, 10));
  snap = animator.snapshot('retry-case');
  assert.deepEqual(snap.succeededIds.sort(), ['good', 'late-bad']);
  assert.equal(snap.failedIds.length, 0);

  const branchCalls = calls.filter((c) => c.branchId === 'late-bad');
  const goodCalls = calls.filter((c) => c.branchId === 'good');
  assert.equal(branchCalls.length, 2, 'failed branch ran initially + once on retry');
  assert.equal(goodCalls.length, 1, 'successful branch is never re-run');
  assert.equal(branchCalls[1].attempt, 2);

  // Retry with no failures is a no-op.
  const second = animator.retryFailed('retry-case');
  assert.deepEqual(second.retried, []);
  assert.equal(calls.length, 3);
});

test('retry after mixed outcomes only补做失败分支 even with multiple failures', async () => {
  const executor = async (spec, ctx) => {
    if ((spec.id === 'f1' || spec.id === 'f2') && ctx.attempt === 1) {
      return { ok: false, error: { code: 'x' } };
    }
    return { ok: true, responseVersion: 'nrpa-response/1' };
  };
  const animator = new ReturnPathAnimator({ executor });
  animator.runBatch({ id: 'multi', branches: [{ id: 's1' }, { id: 'f1' }, { id: 'f2' }] });
  await new Promise((r) => setTimeout(r, 10));
  const retried = animator.retryFailed('multi');
  assert.deepEqual(retried.retried.sort(), ['f1', 'f2']);
  await new Promise((r) => setTimeout(r, 10));
  const snap = animator.snapshot('multi');
  assert.equal(snap.failedIds.length, 0);
  assert.equal(snap.succeededIds.length, 3);
});

test('executor throw becomes a failed branch and is retryable', async () => {
  let shouldThrow = true;
  const executor = async () => {
    if (shouldThrow) throw new Error('network down');
    return { ok: true, responseVersion: 'nrpa-response/1' };
  };
  const animator = new ReturnPathAnimator({ executor });
  animator.runBatch({ id: 'throw', branches: [{ id: 'boom' }] });
  await new Promise((r) => setTimeout(r, 10));
  assert.equal(animator.snapshot('throw').failedIds[0], 'boom');
  shouldThrow = false;
  animator.retryFailed('throw');
  await new Promise((r) => setTimeout(r, 10));
  assert.deepEqual(animator.snapshot('throw').succeededIds, ['boom']);
});

test('subscribers receive settle events with late flag', async () => {
  const events = [];
  const late = deferred();
  const animator = new ReturnPathAnimator({
    executor: (spec) => (spec.id === 'late' ? late.promise : Promise.resolve({ ok: true })),
  });
  animator.subscribe((e) => events.push(e));
  const guardEpoch = animator.beginEpoch();
  animator.runBatch({ id: 'evt', epoch: guardEpoch, branches: [{ id: 'late' }] });
  await new Promise((r) => setTimeout(r, 5));
  animator.beginEpoch(); // newer user operation
  late.resolve({ ok: true });
  await new Promise((r) => setTimeout(r, 10));
  const settled = events.filter((e) => e.type === 'branch-settled');
  assert.equal(settled.length, 1);
  assert.equal(settled[0].late, true);
});

test('demo plans contain the expected branch shapes', () => {
  const plan = buildEventPlan({ batchId: 'p' });
  assert.equal(plan.branches.length, 3);
  const demo = buildLateFailurePlan({ batchId: 'demo' });
  const failing = demo.branches.find((b) => b.fail);
  const slow = demo.branches.find((b) => b.delayMs >= 2000);
  assert.ok(failing && slow, 'demo plan must include failure and late branch');
});

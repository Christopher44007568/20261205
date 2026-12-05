// Framework-free Nested Return Path Animator state machine.
//
// Guarantees implemented here and exercised by Node tests:
//  - every branch settles independently; success and failure items are kept
//    in separate collections and never overwrite each other;
//  - late results (settling after an epoch change / newer user action) are
//    still merged into the ledger, while visual commit is epoch-guarded;
//  - retry re-runs ONLY branches currently failed; succeeded branches are
//    never requested again;
//  - an epoch token invalidates stale animation-end commits so a finishing
//    animation cannot override a newer user operation.

export class EpochGuard {
  constructor(initial = 0) {
    this.epoch = initial;
  }

  next() {
    this.epoch += 1;
    return this.epoch;
  }

  current() {
    return this.epoch;
  }

  isCurrent(token) {
    return Number(token) === this.epoch;
  }

  // Run commit only when the token still matches the latest operation.
  // Returns the commit result or null when stale.
  commitIfCurrent(token, commit) {
    if (!this.isCurrent(token)) return null;
    return commit();
  }
}

function defaultNow() {
  return typeof performance !== 'undefined' && performance.now ? performance.now() : Date.now();
}

export class ReturnPathAnimator {
  // executeBranch(spec, ctx) must resolve to an outcome:
  //   { ok: true, responseVersion, seq?, source? }
  //   { ok: false, error: { code, message } }
  // or throw. It may be async and resolve late.
  constructor(options = {}) {
    const executeBranch = options.executeBranch ?? options.executor;
    const now = options.now ?? defaultNow;
    const guard = options.guard ?? new EpochGuard();
    if (typeof executeBranch !== 'function') {
      throw new Error('ReturnPathAnimator requires an executeBranch function');
    }
    this.executeBranch = executeBranch;
    this.now = now;
    this.guard = guard;
    this.batches = new Map();
    this.listeners = new Set();
    this.activeBatchId = null;
  }

  subscribe(fn) {
    this.listeners.add(fn);
    return () => this.listeners.delete(fn);
  }

  emit(event) {
    for (const fn of this.listeners) {
      try { fn(event); } catch { /* listener errors must not break animation */ }
    }
  }

  // Begin a new operation generation. Any in-flight animation whose commit
  // carries the previous epoch becomes stale.
  beginEpoch() {
    return this.guard.next();
  }

  isCurrentEpoch(token) {
    return this.guard.isCurrent(token);
  }

  createBatch(spec) {
    const id = spec.id || `batch-${this.batches.size + 1}-${this.now()}`;
    const epoch = Number.isInteger(spec.epoch) ? spec.epoch : this.guard.current();
    const batch = {
      id,
      epoch,
      trigger: spec.trigger || '',
      createdAt: this.now(),
      branches: new Map(),
      order: [],
    };
    for (const branch of spec.branches ?? []) {
      const id2 = branch.id;
      batch.branches.set(id2, {
        id: id2,
        label: branch.label || id2,
        kind: branch.kind || 'path-animation',
        status: 'pending',
        attempts: 0,
        spec: { ...branch },
        result: null,
        error: null,
        responseVersion: null,
        receivedAt: null,
        settledEpoch: null,
      });
      batch.order.push(id2);
    }
    this.batches.set(id, batch);
    this.activeBatchId = id;
    this.emit({ type: 'batch-created', batchId: id });
    return this.snapshot(id);
  }

  // Run every branch in a batch concurrently. Branches never block each other.
  runBatch(spec) {
    this.createBatch(spec);
    const batchId = spec.id || this.activeBatchId;
    this.runBranches(batchId, (spec.branches ?? []).map((b) => b.id));
    return this.snapshot(batchId);
  }

  runBranches(batchId, branchIds) {
    const batch = this.batches.get(batchId);
    if (!batch) throw new Error(`unknown batch ${batchId}`);
    const promises = branchIds.map((branchId) => this.runBranch(batchId, branchId));
    return Promise.all(promises);
  }

  async runBranch(batchId, branchId) {
    const batch = this.batches.get(batchId);
    const branch = batch?.branches.get(branchId);
    if (!branch) throw new Error(`unknown branch ${batchId}/${branchId}`);
    branch.status = 'running';
    branch.attempts += 1;
    this.emit({ type: 'branch-running', batchId, branchId });
    try {
      const outcome = await this.executeBranch(branch.spec, {
        batchId,
        branchId,
        epoch: batch.epoch,
        attempt: branch.attempts,
      });
      this.settle(batchId, branchId, outcome);
    } catch (err) {
      this.settle(batchId, branchId, {
        ok: false,
        error: { code: 'executor_threw', message: err?.message || String(err) },
      });
    }
    return this.snapshotBranch(batchId, branchId);
  }

  // Merge a settlement. This is the single entry point for results, including
  // late ones: success and failure are stored in distinct branch records and
  // both remain visible. Epoch is recorded but never discards the result.
  settle(batchId, branchId, outcome) {
    const batch = this.batches.get(batchId);
    const branch = batch?.branches.get(branchId);
    if (!branch) return null;
    branch.receivedAt = this.now();
    branch.settledEpoch = batch.epoch;
    if (outcome?.ok) {
      branch.status = 'succeeded';
      branch.result = outcome;
      branch.error = null;
      branch.responseVersion = outcome.responseVersion ?? null;
    } else {
      branch.status = 'failed';
      branch.result = null;
      branch.error = outcome?.error ?? { code: 'branch_failed', message: '分支失败' };
      branch.responseVersion = outcome?.responseVersion ?? null;
    }
    this.emit({ type: 'branch-settled', batchId, branchId, status: branch.status, late: !this.guard.isCurrent(batch.epoch) });
    this.emit({ type: 'batch-updated', batchId });
    return this.snapshotBranch(batchId, branchId);
  }

  // Retry only failed branches of a batch. Returns the retried ids so callers
  // (and tests) can prove succeeded branches were not re-run.
  retryFailed(batchId = this.activeBatchId) {
    const batch = this.batches.get(batchId);
    if (!batch) return { batchId, retried: [] };
    const failedIds = batch.order.filter((id) => batch.branches.get(id).status === 'failed');
    if (failedIds.length === 0) return { batchId, retried: [] };
    // A retry is a new operation generation for the batch's visual commit.
    batch.epoch = this.guard.next();
    this.emit({ type: 'retry-started', batchId, branchIds: failedIds });
    for (const id of failedIds) {
      const branch = batch.branches.get(id);
      branch.status = 'pending';
      branch.error = null;
      this.runBranch(batchId, id);
    }
    return { batchId, retried: failedIds };
  }

  failedBranchIds(batchId = this.activeBatchId) {
    const batch = this.batches.get(batchId);
    return batch ? batch.order.filter((id) => batch.branches.get(id).status === 'failed') : [];
  }

  snapshotBranch(batchId, branchId) {
    const branch = this.batches.get(batchId)?.branches.get(branchId);
    return branch ? serializeBranch(branch) : null;
  }

  snapshot(batchId = this.activeBatchId) {
    const batch = this.batches.get(batchId);
    if (!batch) return null;
    const branches = batch.order.map((id) => serializeBranch(batch.branches.get(id)));
    return {
      id: batch.id,
      epoch: batch.epoch,
      trigger: batch.trigger,
      createdAt: batch.createdAt,
      branches,
      succeededIds: branches.filter((b) => b.status === 'succeeded').map((b) => b.id),
      failedIds: branches.filter((b) => b.status === 'failed').map((b) => b.id),
      pendingIds: branches.filter((b) => b.status === 'pending' || b.status === 'running').map((b) => b.id),
    };
  }

  listBatches() {
    return [...this.batches.keys()].map((id) => this.snapshot(id));
  }

  // Clear all batch ledgers (demo reset). The epoch guard is intentionally
  // not rewound so stale timers from before the reset stay invalid.
  reset() {
    this.batches.clear();
    this.activeBatchId = null;
    this.emit({ type: 'reset' });
  }
}

function serializeBranch(branch) {
  return {
    id: branch.id,
    label: branch.label,
    kind: branch.kind,
    status: branch.status,
    attempts: branch.attempts,
    responseVersion: branch.responseVersion,
    result: branch.result ? structuredCloneSafe(branch.result) : null,
    error: branch.error ? { ...branch.error } : null,
    receivedAt: branch.receivedAt,
    settledEpoch: branch.settledEpoch,
  };
}

function structuredCloneSafe(value) {
  if (typeof structuredClone === 'function') {
    try { return structuredClone(value); } catch { /* fall through */ }
  }
  return JSON.parse(JSON.stringify(value));
}

// Build the standard three-branch animation plan for a path event.
export function buildEventPlan({ batchId, trigger, faultInject = false, lateLink = false } = {}) {
  return {
    id: batchId,
    trigger,
    branches: [
      { id: 'source-mark', label: '焦点来源标记', kind: 'source', delayMs: 90 },
      {
        id: 'target-link',
        label: '返回路径连线',
        kind: 'link',
        delayMs: lateLink ? 1800 : 260,
        fail: faultInject,
      },
      { id: 'ancestor-check', label: '失效点与最近祖先校验', kind: 'ancestor', delayMs: 160 },
    ],
  };
}

// Demo plan that deterministically produces one late success and one failure,
// so the preserve-separately + retry-only-failed behavior is observable.
export function buildLateFailurePlan({ batchId, trigger } = {}) {
  return {
    id: batchId,
    trigger: trigger || 'late-failure-demo',
    branches: [
      { id: 'source-mark', label: '焦点来源标记', kind: 'source', delayMs: 120 },
      { id: 'target-link', label: '返回路径连线（迟到结果）', kind: 'link', delayMs: 2200 },
      { id: 'ancestor-check', label: '失效点与最近祖先校验（失败分支）', kind: 'ancestor', delayMs: 200, fail: true,
        errorCode: 'nrpa_branch_failed', message: '祖先校验分支超时（mock 故障）' },
    ],
  };
}

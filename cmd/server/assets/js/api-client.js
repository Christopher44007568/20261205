// Fetch client for the Go Nested Return Path Animator mock API.
// Every response is a versioned envelope; failures become ApiError and are
// never rendered as success.

import { NRPA_VERSION } from './version.js';

export class NrpaApiError extends Error {
  constructor(message, { status = 0, code = 'network_error', details = null, envelope = null } = {}) {
    super(message);
    this.name = 'NrpaApiError';
    this.status = status;
    this.code = code;
    this.details = details;
    this.envelope = envelope;
  }
}

async function request(path, options = {}) {
  let response;
  try {
    response = await fetch(path, {
      headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
      ...options,
    });
  } catch (err) {
    throw new NrpaApiError(`无法连接嵌套返回路径动画器 API：${err.message}`, { code: 'network_error' });
  }
  let envelope = null;
  const raw = await response.text();
  try { envelope = raw ? JSON.parse(raw) : null; } catch { envelope = null; }
  const versionHeaders = {
    service: response.headers.get('X-NRPA-Service'),
    version: response.headers.get('X-NRPA-Version'),
    apiVersion: response.headers.get('X-NRPA-API-Version'),
    responseVersion: response.headers.get('X-NRPA-Response-Version'),
    responseSeq: response.headers.get('X-NRPA-Response-Seq'),
    requestId: response.headers.get('X-NRPA-Request-Id'),
  };
  if (!response.ok || !envelope || envelope.ok === false) {
    const errBody = envelope?.error ?? {};
    throw new NrpaApiError(errBody.message || `API 请求失败（HTTP ${response.status}）`, {
      status: response.status,
      code: errBody.code || `http_${response.status}`,
      details: errBody.details || null,
      envelope,
    });
  }
  return { envelope, headers: versionHeaders };
}

export const nrpaApi = {
  version() {
    return request('/api/nrpa/version');
  },

  health() {
    return request('/api/health');
  },

  createBatch(plan) {
    return request('/api/nrpa/batches', {
      method: 'POST',
      body: JSON.stringify({
        batchId: plan.id,
        epoch: plan.epoch ?? 0,
        trigger: plan.trigger ?? '',
        branches: (plan.branches ?? []).map((b) => ({
          id: b.id, label: b.label, kind: b.kind,
          delayMs: b.delayMs ?? 0, fail: Boolean(b.fail),
        })),
      }),
    });
  },

  resolveBranch({ batchId, branchId, delayMs = 0, fail = false, errorCode, message, details, epoch, attempt = 1 }) {
    return request('/api/nrpa/branches/resolve', {
      method: 'POST',
      body: JSON.stringify({ batchId, branchId, delayMs, fail, errorCode, message, details, epoch, attempt }),
    });
  },

  getBatch(batchId) {
    return request(`/api/nrpa/batches/${encodeURIComponent(batchId)}`);
  },

  listBatches() {
    return request('/api/nrpa/batches');
  },
};

// Build an executor for ReturnPathAnimator that talks to the Go mock API.
// Each branch call is independent so delays produce genuine late results.
export function createRemoteExecutor({ onTransportError } = {}) {
  let remoteSeq = 0;
  return async function executeBranch(spec, ctx = {}) {
    // Mock fault injection is a first-attempt simulation; a retry of the
    // same failed branch is a fresh attempt and succeeds.
    const injectFailure = Boolean(spec.fail) && (ctx.attempt ?? 1) === 1;
    try {
      const { envelope, headers } = await nrpaApi.resolveBranch({
        batchId: ctx.batchId,
        branchId: ctx.branchId,
        delayMs: spec.delayMs ?? 0,
        fail: injectFailure,
        attempt: ctx.attempt ?? 1,
        errorCode: spec.errorCode,
        message: spec.message,
        epoch: ctx.epoch,
      });
      const branch = envelope.data?.branch ?? {};
      remoteSeq += 1;
      if (branch.status === 'failed') {
        return {
          ok: false,
          responseVersion: branch.responseVersion || envelope.responseVersion || NRPA_VERSION.responseVersion,
          seq: branch.responseSeq || envelope.responseSeq || remoteSeq,
          source: 'go-mock',
          error: { code: branch.errorCode || 'nrpa_branch_failed', message: branch.errorMessage || spec.message || '分支失败' },
          serverBatch: envelope.data?.batch ?? null,
          headers,
        };
      }
      return {
        ok: true,
        responseVersion: branch.responseVersion || envelope.responseVersion || NRPA_VERSION.responseVersion,
        seq: branch.responseSeq || envelope.responseSeq || remoteSeq,
        source: 'go-mock',
        branch,
        serverBatch: envelope.data?.batch ?? null,
        headers,
      };
    } catch (err) {
      onTransportError?.(err);
      // Transport-level failure is itself a failed branch; retry will call
      // the server again (and only this branch).
      return {
        ok: false,
        responseVersion: NRPA_VERSION.responseVersion,
        source: 'remote-error',
        error: { code: err.code || 'network_error', message: err.message },
      };
    }
  };
}

// Local fallback executor used when the Go server is not reachable (e.g.
// opening the built assets via file://). It mirrors the mock semantics and
// stamps the same response version so the ledger shape stays identical.
export function createLocalMockExecutor() {
  let seq = 0;
  return function executeBranch(spec, ctx = {}) {
    const delay = Math.min(Number(spec.delayMs) || 0, 2600);
    return new Promise((resolve) => {
      setTimeout(() => {
        seq += 1;
        const injectFailure = Boolean(spec.fail) && (ctx.attempt ?? 1) === 1;
        if (injectFailure) {
          resolve({
            ok: false,
            responseVersion: NRPA_VERSION.responseVersion,
            seq,
            source: 'local-fallback',
            error: { code: spec.errorCode || 'nrpa_branch_failed', message: spec.message || '本地模拟分支失败' },
          });
        } else {
          resolve({
            ok: true,
            responseVersion: NRPA_VERSION.responseVersion,
            seq,
            source: 'local-fallback',
            branch: { id: spec.id, status: 'succeeded', responseVersion: NRPA_VERSION.responseVersion, responseSeq: seq },
          });
        }
      }, delay);
    });
  };
}

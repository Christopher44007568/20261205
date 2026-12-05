import test from 'node:test';
import assert from 'node:assert/strict';
import { ApiError, createApiClient } from '../web/js/api.js';

function jsonResponse(status, body) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

test('成功响应保留接口桩元数据', async () => {
  const originalFetch = globalThis.fetch;
  globalThis.fetch = async () => jsonResponse(200, {
    ok: true,
    mode: 'success',
    data: { mode: 'success' },
    metadata: { mode: 'success', requestId: 'r1', serverTime: 't1', latencyMs: 3, path: '/api/stub/mode' },
  });
  try {
    const api = createApiClient('', 1000);
    const payload = await api.getMode();
    assert.equal(payload.metadata.requestId, 'r1');
    assert.equal(payload.metadata.mode, 'success');
  } finally {
    globalThis.fetch = originalFetch;
  }
});

test('离线错误归一化为 ApiError 且携带元数据', async () => {
  const originalFetch = globalThis.fetch;
  globalThis.fetch = async () => jsonResponse(503, {
    ok: false,
    mode: 'offline',
    error: { code: 'OFFLINE', message: '接口已切换到离线模式' },
    metadata: { mode: 'offline', requestId: 'r2', serverTime: 't2', latencyMs: 0, path: '/api/session' },
  });
  try {
    const api = createApiClient('', 1000);
    await assert.rejects(
      () => api.getSession(),
      (error) => error instanceof ApiError && error.code === 'OFFLINE' && error.metadata.requestId === 'r2',
    );
  } finally {
    globalThis.fetch = originalFetch;
  }
});

test('超时由 AbortController 归一化为 CLIENT_TIMEOUT', async () => {
  const originalFetch = globalThis.fetch;
  globalThis.fetch = (_url, init) => new Promise((_resolve, reject) => {
    init.signal.addEventListener('abort', () => {
      const error = new Error('aborted');
      error.name = 'AbortError';
      reject(error);
    });
  });
  try {
    const api = createApiClient('', 50);
    await assert.rejects(
      () => api.getSession(),
      (error) => error instanceof ApiError && error.code === 'CLIENT_TIMEOUT',
    );
  } finally {
    globalThis.fetch = originalFetch;
  }
});

test('网络层失败归一化为 NETWORK_OFFLINE', async () => {
  const originalFetch = globalThis.fetch;
  globalThis.fetch = async () => {
    throw new TypeError('Failed to fetch');
  };
  try {
    const api = createApiClient('', 1000);
    await assert.rejects(
      () => api.health(),
      (error) => error instanceof ApiError && error.code === 'NETWORK_OFFLINE',
    );
  } finally {
    globalThis.fetch = originalFetch;
  }
});

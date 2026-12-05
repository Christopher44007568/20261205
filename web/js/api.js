const API_ROOT =
  globalThis.__MIGRATION_API_ROOT__ ??
  globalThis.process?.env?.MIGRATION_URL ??
  '';

export class ApiError extends Error {
  constructor(message, { status = 0, code = 'network_error', retryable = true, details = null, data = null } = {}) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
    this.retryable = retryable;
    this.details = details;
    this.data = data;
  }
}

async function request(method, path, body) {
  let response;
  try {
    response = await fetch(`${API_ROOT}${path}`, {
      method,
      headers: body === undefined ? { Accept: 'application/json' } : {
        Accept: 'application/json', 'Content-Type': 'application/json',
      },
      body: body === undefined ? undefined : JSON.stringify(body),
      cache: 'no-store',
    });
  } catch (cause) {
    throw new ApiError('本地 Go 服务不可达，请确认进程仍在运行。', {
      code: 'network_error', retryable: true,
    });
  }
  let payload = null;
  try {
    payload = await response.json();
  } catch {
    payload = null;
  }
  if (!response.ok || payload?.error) {
    const err = payload?.error || {};
    throw new ApiError(err.message || `请求失败（HTTP ${response.status}）`, {
      status: response.status,
      code: err.code || 'http_error',
      retryable: Boolean(err.retryable),
      details: err.details || null,
      data: payload?.data ?? null,
    });
  }
  return payload?.data ?? payload;
}

export const api = {
  health: () => request('GET', '/api/health'),
  state: () => request('GET', '/api/v1/migration/state'),
  plan: (overrides = []) => request('POST', '/api/v1/migration/plan', { overrides }),
  execute: (body) => request('POST', '/api/v1/migration/execute', body),
  confirm: (body) => request('POST', '/api/v1/migration/confirm', body),
  cancel: (body = {}) => request('POST', '/api/v1/migration/cancel', body),
  reset: () => request('POST', '/api/v1/migration/reset', {}),
  sample: (attempt = 1, scenario = 'fault-once') =>
    request('GET', `/api/v1/migration/sample?attempt=${attempt}&scenario=${encodeURIComponent(scenario)}`),
  sampleRetry: (body) => request('POST', '/api/v1/migration/sample/retry', body),
  echo: (delayMs = 1600, label = 'late-response') =>
    request('GET', `/api/v1/migration/echo?delay_ms=${delayMs}&label=${encodeURIComponent(label)}`),
  legacyRead: (entry = 'language-settings') =>
    request('GET', `/api/v1/legacy/entry?entry=${encodeURIComponent(entry)}`),
  legacyWrite: (entry = 'language-settings') =>
    request('POST', '/api/v1/legacy/entry', { entry }),
};

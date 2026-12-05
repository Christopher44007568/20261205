// Fetch client for the versioned Go data service. Every response is an
// envelope carrying service/version/dataVersion; failures become ApiError
// with an explicit code so the UI never renders a failed request as success.

export class ApiError extends Error {
  constructor(code, message, status, details) {
    super(message);
    this.name = 'ApiError';
    this.code = code || 'http_error';
    this.status = status || 0;
    this.details = details || null;
  }
}

async function request(path, options = {}) {
  const res = await fetch(path, {
    ...options,
    headers: { 'Content-Type': 'application/json', ...(options.headers || {}) },
  });
  let envelope = null;
  try {
    envelope = await res.json();
  } catch {
    envelope = null;
  }
  if (!res.ok || !envelope || envelope.ok === false) {
    const bodyError = envelope?.error || {};
    throw new ApiError(
      bodyError.code || `http_${res.status}`,
      bodyError.message || `数据服务请求失败（HTTP ${res.status}）`,
      res.status,
      bodyError.details || null,
    );
  }
  return { envelope, headers: res.headers };
}

export const api = {
  version: () => request('/api/version'),
  health: () => request('/api/health'),
  catalog: () => request('/api/catalog'),
  previewBatch: (items, ratio) =>
    request('/api/pseudo/preview', { method: 'POST', body: JSON.stringify({ ratio, items }) }),
  listCommits: () => request('/api/commits'),
  getCommit: (version) => request(`/api/commits/${encodeURIComponent(version)}`),
  createCommit: (payload) => request('/api/commits', { method: 'POST', body: JSON.stringify(payload) }),
};

export function headerVersion(headers, name) {
  return headers?.get?.(name) ?? null;
}
